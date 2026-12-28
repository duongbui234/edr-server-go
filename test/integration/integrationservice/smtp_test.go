package integrationservice_test

// Cấu hình máy chủ email và thư thử qua gRPC (06.22 mục 21, 25, 26), trên PostgreSQL thật
// và một máy chủ SMTP do test điều khiển.

import (
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"mime"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/email/smtptest"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

const (
	smtpUser     = "edr@corp.test"
	smtpPassword = "Mat-khau-SMTP-rat-bi-mat-7731"
)

// smtpLab là một Integration Service trên kho riêng và một máy chủ thư giả.
type smtpLab struct {
	*lab
	t        *testing.T
	email    integrationv1.EmailAdminServiceClient
	overview integrationv1.IntegrationServiceClient
	ca       *tlstest.CA      // CA nội bộ của máy chủ thư.
	server   *smtptest.Server // Máy chủ thư giả, mặc định STARTTLS với PLAIN.
}

// newSMTPLab dựng máy chủ thư (edit sửa cách nó cư xử, nil là mặc định) và Integration
// Service biết địa chỉ Web Console; edits sửa thêm tuỳ chọn của dịch vụ.
func newSMTPLab(t *testing.T, edit func(*smtptest.Config), edits ...func(*integrationservice.ServerOptions)) *smtpLab {
	t.Helper()
	return newSMTPLabOn(t, newLab(t), edit, edits...)
}

// newSMTPLabOn như newSMTPLab, trên database của l: cho bài cần cả SIEM lẫn email.
func newSMTPLabOn(t *testing.T, l *lab, edit func(*smtptest.Config), edits ...func(*integrationservice.ServerOptions)) *smtpLab {
	t.Helper()
	ca := tlstest.NewCA(t, "Lab Org CA")
	leaf := ca.Issue(t, "mail", []string{"localhost"})
	config := smtptest.Config{TLS: serverTLS(leaf), Mechanisms: []string{"PLAIN", "LOGIN"}, Username: smtpUser, Password: smtpPassword}
	if edit != nil {
		edit(&config)
	}
	options := append([]func(*integrationservice.ServerOptions){
		func(o *integrationservice.ServerOptions) { o.ConsoleOrigin = consoleOrigin },
	}, edits...)
	conn := l.conn(t, mtls.APIGateway, options...)
	return &smtpLab{
		lab: l, t: t, ca: ca, server: smtptest.New(t, config),
		email:    integrationv1.NewEmailAdminServiceClient(conn),
		overview: integrationv1.NewIntegrationServiceClient(conn),
	}
}

// config là lời lưu hợp lệ trỏ vào máy chủ thư giả, đang tắt.
func (s *smtpLab) config(version uint64) *integrationv1.SaveSmtpConfigRequest {
	ca := string(s.ca.PEM)
	return &integrationv1.SaveSmtpConfigRequest{
		Actor: actor(auth.RoleAdministrator), Version: version,
		Host: "localhost", Port: uint32(s.server.Port), TlsMode: integrationv1.SmtpTlsMode_SMTP_TLS_MODE_STARTTLS,
		CaPem: &ca, Username: smtpUser, Password: []byte(smtpPassword), FromAddress: "edr-server@corp.test",
	}
}

// save lưu và đòi thành công, trả version mới.
func (s *smtpLab) save(req *integrationv1.SaveSmtpConfigRequest) uint64 {
	s.t.Helper()
	out, err := s.email.SaveSmtpConfig(s.t.Context(), req)
	require.NoError(s.t, err)
	return out.GetVersion()
}

// stored đọc cấu hình qua API.
func (s *smtpLab) stored() *integrationv1.GetSmtpConfigResponse {
	s.t.Helper()
	out, err := s.email.GetSmtpConfig(s.t.Context(), &integrationv1.GetSmtpConfigRequest{Actor: actor(auth.RoleAdministrator)})
	require.NoError(s.t, err)
	return out
}

// sendTest bấm "gửi thử" và đòi RPC trả lời được.
func (s *smtpLab) sendTest(recipient string) *integrationv1.TestSmtpResponse {
	s.t.Helper()
	out, err := s.email.TestSmtp(s.t.Context(), &integrationv1.TestSmtpRequest{Actor: actor(auth.RoleAdministrator), Recipient: recipient})
	require.NoError(s.t, err)
	return out
}

// smtpStatus đọc tình trạng gửi email mà mọi vai trò thấy.
func (s *smtpLab) smtpStatus() *integrationv1.SmtpStatus {
	s.t.Helper()
	out, err := s.overview.GetOverview(s.t.Context(), &integrationv1.GetOverviewRequest{Actor: actor(auth.RoleReadOnly)})
	require.NoError(s.t, err)
	return out.GetSmtp()
}

// requireNoPassword kiểm mật khẩu, cả dạng base64 và PLAIN, không nằm trong text.
func requireNoPassword(t *testing.T, text, where string) {
	t.Helper()
	require.NotContains(t, text, smtpPassword, where)
	require.NotContains(t, text, base64.StdEncoding.EncodeToString([]byte(smtpPassword)), where)
	require.NotContains(t, text, base64.StdEncoding.EncodeToString([]byte("\x00"+smtpUser+"\x00"+smtpPassword)), where)
}

// Chưa ai khai thì tình trạng là chưa khai, đọc cấu hình trả bản rỗng và gửi thử bị từ chối.
func TestSmtpNotConfigured(t *testing.T) {
	t.Parallel()
	s := newSMTPLab(t, nil)
	require.Equal(t, integrationv1.ConnectionState_CONNECTION_STATE_NOT_CONFIGURED, s.smtpStatus().GetState())
	stored := s.stored()
	require.Zero(t, stored.GetVersion())
	require.True(t, stored.GetSecretReadable())
	require.False(t, stored.GetHasPassword())

	_, err := s.email.TestSmtp(t.Context(), &integrationv1.TestSmtpRequest{Actor: actor(auth.RoleAdministrator), Recipient: "truc@corp.test"})
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)
	require.Equal(t, contract.ReasonSMTPNotConfigured, rpcerr.Reason(err))
	require.Empty(t, s.audits(t))
}

// Lưu rồi đọc lại đúng những gì đã khai; mật khẩu chỉ còn dạng mã hoá, không quay ra qua API,
// kiểm toán hay log.
func TestSaveSmtpConfig(t *testing.T) {
	t.Parallel()
	s := newSMTPLab(t, nil)
	request := s.config(0)
	request.Host, request.FromAddress = "LocalHost", "EDR-Server@Corp.Test"
	request.Enabled = true
	require.EqualValues(t, 1, s.save(request))

	stored := s.stored()
	require.EqualValues(t, 1, stored.GetVersion())
	require.Equal(t, "localhost", stored.GetHost())
	require.EqualValues(t, s.server.Port, stored.GetPort())
	require.Equal(t, integrationv1.SmtpTlsMode_SMTP_TLS_MODE_STARTTLS, stored.GetTlsMode())
	require.Equal(t, smtpUser, stored.GetUsername())
	require.True(t, stored.GetHasPassword())
	require.True(t, stored.GetSecretReadable())
	require.Equal(t, "edr-server@corp.test", stored.GetFromAddress())
	require.True(t, stored.GetEnabled())
	require.Len(t, stored.GetCa(), 1)
	require.Equal(t, "CN=Lab Org CA", stored.GetCa()[0].GetSubject())
	out, err := protojson.Marshal(stored)
	require.NoError(t, err)
	requireNoPassword(t, string(out), "phản hồi GetSmtpConfig")

	var sealed []byte
	require.NoError(t, s.admin.QueryRowContext(t.Context(), "SELECT password_sealed FROM smtp_config").Scan(&sealed))
	require.NotContains(t, string(sealed), smtpPassword)

	rows := s.audits(t)
	require.Len(t, rows, 1)
	require.Equal(t, contract.ActionSMTPSave, rows[0].Action)
	require.Equal(t, "success", rows[0].Outcome)
	require.Equal(t, "localhost", rows[0].Details["host"])
	require.Equal(t, "starttls", rows[0].Details["tls_mode"])
	require.Equal(t, "edr-server@corp.test", rows[0].Details["from_address"])
	require.Equal(t, smtpUser, rows[0].Details["username"])
	require.Equal(t, true, rows[0].Details["enabled"])
	require.Regexp(t, "^[0-9a-f]{64}$", rows[0].Details["ca_sha256"])
	require.Contains(t, rows[0].Details["changed"], "password")
	details, err := json.Marshal(rows[0].Details)
	require.NoError(t, err)
	requireNoPassword(t, string(details), "kiểm toán")
	requireNoPassword(t, s.logs.String(), "log")
}

// Ô nào sai thì lời lưu bị từ chối kèm mã của ô đó và không gì được ghi.
func TestSmtpFieldValidation(t *testing.T) {
	t.Parallel()
	s := newSMTPLab(t, nil)
	cases := []struct {
		name  string
		edit  func(*integrationv1.SaveSmtpConfigRequest)
		field string
		code  string
	}{
		{"thiếu địa chỉ", func(r *integrationv1.SaveSmtpConfigRequest) { r.Host = "" }, "host", contract.FieldRequired},
		{"địa chỉ kèm cổng", func(r *integrationv1.SaveSmtpConfigRequest) { r.Host = "mail.corp.test:587" }, "host", contract.FieldInvalid},
		{"cổng 0", func(r *integrationv1.SaveSmtpConfigRequest) { r.Port = 0 }, "port", contract.FieldOutOfRange},
		{"không chọn TLS", func(r *integrationv1.SaveSmtpConfigRequest) { r.TlsMode = 0 }, "tls_mode", contract.FieldInvalid},
		{"CA không phải chứng chỉ", func(r *integrationv1.SaveSmtpConfigRequest) { ca := "không phải PEM"; r.CaPem = &ca }, "ca_pem", contract.FieldNotCertificate},
		{"người gửi có tên", func(r *integrationv1.SaveSmtpConfigRequest) { r.FromAddress = "EDR <a@corp.test>" }, "from_address", contract.FieldInvalid},
		{"thiếu người gửi", func(r *integrationv1.SaveSmtpConfigRequest) { r.FromAddress = "" }, "from_address", contract.FieldRequired},
		{"tên đăng nhập có xuống dòng", func(r *integrationv1.SaveSmtpConfigRequest) { r.Username = "a\r\nb" }, "username", contract.FieldInvalid},
		{"tên đăng nhập quá dài", func(r *integrationv1.SaveSmtpConfigRequest) { r.Username = strings.Repeat("a", 255) }, "username", contract.FieldTooLarge},
		{"mật khẩu rỗng", func(r *integrationv1.SaveSmtpConfigRequest) { r.Password = []byte{} }, "password", contract.FieldRequired},
		{"mật khẩu có byte 0", func(r *integrationv1.SaveSmtpConfigRequest) { r.Password = []byte("a\x00b") }, "password", contract.FieldInvalid},
		{"mật khẩu quá dài", func(r *integrationv1.SaveSmtpConfigRequest) { r.Password = []byte(strings.Repeat("a", 1025)) }, "password", contract.FieldTooLarge},
		{"mật khẩu mà không có tên", func(r *integrationv1.SaveSmtpConfigRequest) { r.Username = "" }, "password", contract.FieldInvalid},
		{"tên mà không có mật khẩu", func(r *integrationv1.SaveSmtpConfigRequest) { r.Password = nil }, "password", contract.FieldRequired},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			request := s.config(0)
			c.edit(request)
			_, err := s.email.SaveSmtpConfig(t.Context(), request)
			require.Equal(t, c.code, refused(t, err)[c.field], "%v", err)
		})
	}
	require.Zero(t, s.stored().GetVersion())
	for _, row := range s.audits(t) {
		require.Equal(t, "failure", row.Outcome)
		require.Equal(t, "validation_failed", row.Reason)
	}
	requireNoPassword(t, s.logs.String(), "log")
}

// Đổi nơi mật khẩu sẽ tới (host, cổng, CA, tên đăng nhập) thì phải nhập lại mật khẩu (Đ1);
// đổi thứ khác thì giữ. Bỏ tên đăng nhập là bỏ cả mật khẩu.
func TestChangingSmtpDestinationRequiresThePassword(t *testing.T) {
	t.Parallel()
	s := newSMTPLab(t, nil)
	version := s.save(s.config(0))
	keep := func() *integrationv1.SaveSmtpConfigRequest {
		r := s.config(version)
		r.Password, r.CaPem = nil, nil // Vắng: giữ.
		return r
	}
	for name, edit := range map[string]func(*integrationv1.SaveSmtpConfigRequest){
		"host":          func(r *integrationv1.SaveSmtpConfigRequest) { r.Host = "127.0.0.1" },
		"cổng":          func(r *integrationv1.SaveSmtpConfigRequest) { r.Port = 2525 },
		"CA hệ thống":   func(r *integrationv1.SaveSmtpConfigRequest) { empty := ""; r.CaPem = &empty },
		"tên đăng nhập": func(r *integrationv1.SaveSmtpConfigRequest) { r.Username = "khac@corp.test" },
	} {
		request := keep()
		edit(request)
		_, err := s.email.SaveSmtpConfig(t.Context(), request)
		require.Equal(t, contract.FieldSecretRequired, refused(t, err)["password"], "%s: %v", name, err)
	}
	require.EqualValues(t, version, s.stored().GetVersion())
	last := s.audits(t)[len(s.audits(t))-1]
	require.Equal(t, "secret_required", last.Reason)

	request := keep()
	request.TlsMode, request.FromAddress = integrationv1.SmtpTlsMode_SMTP_TLS_MODE_IMPLICIT, "khac@corp.test"
	version = s.save(request)
	require.True(t, s.stored().GetHasPassword())

	request = keep()
	request.Host, request.Password = "127.0.0.1", []byte(smtpPassword)
	version = s.save(request)

	request = keep()
	request.Host, request.Username = "127.0.0.1", ""
	s.save(request)
	stored := s.stored()
	require.Empty(t, stored.GetUsername())
	require.False(t, stored.GetHasPassword())
}

// Người lưu dựa trên bản cũ bị từ chối, cấu hình giữ nguyên.
func TestSmtpVersionConflict(t *testing.T) {
	t.Parallel()
	s := newSMTPLab(t, nil)
	s.save(s.config(0))
	request := s.config(0)
	request.FromAddress = "khac@corp.test"
	_, err := s.email.SaveSmtpConfig(t.Context(), request)
	require.Equal(t, codes.Aborted, status.Code(err), "%v", err)
	require.Equal(t, contract.ReasonVersionConflict, rpcerr.Reason(err))
	require.Equal(t, "edr-server@corp.test", s.stored().GetFromAddress())
}

// Dịch vụ không biết địa chỉ Web Console thì không cho bật: thư sẽ không dựng được liên
// kết. Lưu khi đang tắt thì được.
func TestEnablingSmtpNeedsTheConsoleOrigin(t *testing.T) {
	t.Parallel()
	s := newSMTPLab(t, nil, func(o *integrationservice.ServerOptions) { o.ConsoleOrigin = "" })
	request := s.config(0)
	request.Enabled = true
	_, err := s.email.SaveSmtpConfig(t.Context(), request)
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)
	require.Equal(t, contract.ReasonConsoleOriginRequired, rpcerr.Reason(err))
	require.Zero(t, s.stored().GetVersion())
	require.Equal(t, "console_origin_required", s.audits(t)[0].Reason)

	request = s.config(0)
	s.save(request)
}

// Chỉ Administrator có phạm vi toàn bộ nhóm đọc, sửa và gửi thử được (Đ30).
func TestSmtpNeedsAnUnlimitedAdministrator(t *testing.T) {
	t.Parallel()
	s := newSMTPLab(t, nil)
	s.save(s.config(0))
	limited := actor(auth.RoleAdministrator)
	limited.AllGroups = false
	for name, caller := range map[string]*am.AdminActor{
		"SOC Analyst":                 actor(auth.RoleSOCAnalyst),
		"Read-only":                   actor(auth.RoleReadOnly),
		"Administrator giới hạn nhóm": limited,
	} {
		_, err := s.email.GetSmtpConfig(t.Context(), &integrationv1.GetSmtpConfigRequest{Actor: caller})
		require.Equal(t, codes.PermissionDenied, status.Code(err), "%s: %v", name, err)
		request := s.config(1)
		request.Actor = caller
		_, err = s.email.SaveSmtpConfig(t.Context(), request)
		require.Equal(t, codes.PermissionDenied, status.Code(err), "%s: %v", name, err)
		_, err = s.email.TestSmtp(t.Context(), &integrationv1.TestSmtpRequest{Actor: caller, Recipient: "truc@corp.test"})
		require.Equal(t, codes.PermissionDenied, status.Code(err), "%s: %v", name, err)
		view, err := s.overview.GetOverview(t.Context(), &integrationv1.GetOverviewRequest{Actor: caller})
		require.NoError(t, err, "%s vẫn thấy tình trạng", name)
		require.NotNil(t, view.GetSmtp())
	}
	require.Zero(t, s.server.Sessions())
}

// Gửi thử ở cả hai chế độ TLS, kể cả khi đang tắt: thư mang mã, tới đúng người, và kiểm toán
// có ý định rồi kết quả.
func TestSendSmtpTestMail(t *testing.T) {
	t.Parallel()
	for _, implicit := range []bool{false, true} {
		s := newSMTPLab(t, func(c *smtptest.Config) { c.Implicit = implicit })
		request := s.config(0)
		if implicit {
			request.TlsMode = integrationv1.SmtpTlsMode_SMTP_TLS_MODE_IMPLICIT
		}
		s.save(request)
		out := s.sendTest("Truc.SOC@corp.test")
		require.True(t, out.GetAccepted(), out.GetErrorCode())
		require.Empty(t, out.GetErrorCode())
		require.Regexp(t, regexp.MustCompile(`^EDR-TEST-[0-9A-HJKMNP-TV-Z]{8}$`), out.GetCode())

		messages := s.server.Messages()
		require.Len(t, messages, 1)
		require.True(t, messages[0].TLS)
		require.Equal(t, "edr-server@corp.test", messages[0].From)
		require.Equal(t, []string{"truc.soc@corp.test"}, messages[0].To)
		parsed, err := mail.ReadMessage(strings.NewReader(string(messages[0].Data)))
		require.NoError(t, err)
		subject, err := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
		require.NoError(t, err)
		require.Equal(t, "[EDR] Thư thử "+out.GetCode(), subject)
		require.Contains(t, parsed.Header.Get("Message-ID"), "@console.test>")
		require.True(t, s.server.Received("EHLO console.test"))

		rows := s.audits(t)
		require.Len(t, rows, 3) // Lưu, ý định, kết quả.
		require.Equal(t, contract.ActionSMTPTest, rows[1].Action)
		require.Equal(t, "truc.soc@corp.test", rows[1].Details["recipient"])
		require.Equal(t, "localhost", rows[1].Details["host"])
		require.Equal(t, contract.ActionSMTPTestResult, rows[2].Action)
		require.Equal(t, "success", rows[2].Outcome)
		require.Equal(t, true, rows[2].Details["accepted"])
		requireNoPassword(t, s.logs.String(), "log")
	}
}

// Mỗi chỗ hỏng cho một lý do riêng; RPC vẫn thành công, không có mã thư, và không lời nào
// của máy chủ lọt ra.
func TestSmtpTestMailReportsWhy(t *testing.T) {
	t.Parallel()
	const serverText = "server-noi 10.1.2.3"
	other := tlstest.NewCA(t, "Other CA")
	wrongCA := other.Issue(t, "mail", []string{"localhost"})
	cases := []struct {
		name string
		edit func(*smtptest.Config)
		code string
	}{
		{"sai mật khẩu", func(c *smtptest.Config) { c.Password = "khac" }, contract.CodeAuthFailed},
		{"người gửi bị từ chối", func(c *smtptest.Config) {
			c.Replies = map[smtptest.Step]string{smtptest.Mail: "550 5.1.8 " + serverText}
		}, contract.CodeSenderRejected},
		{"người nhận bị từ chối", func(c *smtptest.Config) {
			c.Replies = map[smtptest.Step]string{smtptest.Rcpt: "550 5.1.1 " + serverText}
		}, contract.CodeRecipientRejected},
		{"không có STARTTLS", func(c *smtptest.Config) { c.NoSTARTTLS = true }, contract.CodeSTARTTLSUnavailable},
		{"CA lạ", func(c *smtptest.Config) {
			c.TLS = &tls.Config{Certificates: []tls.Certificate{wrongCA.TLS}, MinVersion: tls.VersionTLS12}
		}, contract.CodeTLSUnknownCA},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := newSMTPLab(t, c.edit)
			s.save(s.config(0))
			out := s.sendTest("truc@corp.test")
			require.False(t, out.GetAccepted())
			require.Empty(t, out.GetCode())
			require.Equal(t, c.code, out.GetErrorCode())
			require.Empty(t, s.server.Messages())
			result := s.audits(t)[2]
			require.Equal(t, "failure", result.Outcome)
			require.Equal(t, strings.ToLower(c.code), result.Reason)
			require.NotContains(t, s.logs.String(), "server-noi")
			requireNoPassword(t, s.logs.String(), "log")
		})
	}
}

// Chứng chỉ do đúng CA đã khai cấp, nhưng hết hạn hay không mang tên máy đã khai, cũng có lý do riêng qua cả đường
// lưu, gửi thử và kiểm toán (ca bắt buộc "CA sai, tên máy sai, chứng chỉ hết hạn" của spec, lặp lại cho SMTP). Ca CA lạ
// ở bảng phía trên.
func TestSmtpTestMailNamesExpiredAndMisnamedCertificates(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		hosts   []string         // Tên máy ghi trong chứng chỉ máy chủ thư đưa ra.
		options []tlstest.Option // Cách làm hỏng chứng chỉ ngoài tên máy.
		code    string           // Mã lỗi Console nhận để nói đúng lý do.
	}{
		"hết hạn":     {[]string{"localhost"}, []tlstest.Option{tlstest.Expired()}, contract.CodeTLSCertExpired},
		"sai tên máy": {[]string{"mail.other.test"}, nil, contract.CodeTLSHostnameMismatch},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSMTPLab(t, nil)
			s.save(s.config(0))
			// Đổi chứng chỉ sau khi dựng lab vì CA mà cấu hình tin chỉ có sau lúc đó; cấu hình mới áp cho phiên kế tiếp.
			leaf := s.ca.Issue(t, "mail", c.hosts, c.options...)
			s.server.Change(func(config *smtptest.Config) { config.TLS = serverTLS(leaf) })

			out := s.sendTest("truc@corp.test")
			require.False(t, out.GetAccepted())
			require.Equal(t, c.code, out.GetErrorCode())
			require.Empty(t, s.server.Messages(), "bắt tay hỏng thì không có thư nào đi")
			result := s.audits(t)[2]
			require.Equal(t, "failure", result.Outcome)
			require.Equal(t, strings.ToLower(c.code), result.Reason)
			requireNoPassword(t, s.logs.String(), "log")
		})
	}
}

// Địa chỉ bị chặn thì không có kết nối nào, và địa chỉ sai khuôn bị từ chối trước khi nối.
func TestSmtpTestMailRefusesBeforeConnecting(t *testing.T) {
	t.Parallel()
	s := newSMTPLab(t, nil, func(o *integrationservice.ServerOptions) { o.Policy = outbound.FixedPolicy{} })
	s.save(s.config(0))
	out := s.sendTest("truc@corp.test")
	require.Equal(t, contract.CodeAddressBlocked, out.GetErrorCode())
	require.Zero(t, s.server.Sessions())

	for recipient, code := range map[string]string{"": contract.FieldRequired, "không phải địa chỉ": contract.FieldInvalid} {
		_, err := s.email.TestSmtp(t.Context(), &integrationv1.TestSmtpRequest{Actor: actor(auth.RoleAdministrator), Recipient: recipient})
		require.Equal(t, code, refused(t, err)["recipient"])
	}
}

// Đích của mật khẩu (máy chủ, cổng, CA, tên đăng nhập) bị sửa thẳng trong database: mật khẩu không mở được, nên không
// bao giờ đi tới đích khác (06.22 mục 21.3).
func TestSmtpPasswordStaysWithItsTarget(t *testing.T) {
	t.Parallel()
	for _, change := range []string{"host = '127.0.0.1'", "port = port + 1", "ca_pem = NULL", "username = 'khac'"} {
		t.Run(change, func(t *testing.T) {
			t.Parallel()
			s := newSMTPLab(t, nil)
			s.save(s.config(0))
			_, err := s.admin.ExecContext(t.Context(), "UPDATE smtp_config SET "+change)
			require.NoError(t, err)
			require.Equal(t, contract.CodeSecretUnreadable, s.sendTest("truc@corp.test").GetErrorCode())
			require.Zero(t, s.server.Sessions(), "không nối tới đâu cả")
		})
	}
}

// Mất tệp khoá: tình trạng đòi nhập lại mật khẩu, gửi thử báo không mở được, và nhập lại
// là xong khi khoá trở lại.
func TestSmtpUnreadablePassword(t *testing.T) {
	t.Parallel()
	s := newSMTPLab(t, nil)
	request := s.config(0)
	request.Enabled = true
	s.save(request)
	key := filepath.Join(s.keyDir, "v1")
	require.NoError(t, os.Rename(key, key+".bak"))

	require.Equal(t, integrationv1.ConnectionState_CONNECTION_STATE_SECRET_REQUIRED, s.smtpStatus().GetState())
	require.False(t, s.stored().GetSecretReadable())
	require.Equal(t, contract.CodeSecretUnreadable, s.sendTest("truc@corp.test").GetErrorCode())
	require.Zero(t, s.server.Sessions())
	_, err := s.email.SaveSmtpConfig(t.Context(), s.config(1))
	require.Equal(t, codes.Unavailable, status.Code(err), "%v", err)

	require.NoError(t, os.Rename(key+".bak", key))
	require.True(t, s.stored().GetSecretReadable())
}

// changePassword đổi mật khẩu mà máy chủ thư giả chấp nhận.
func changePassword(password string) func(*smtptest.Config) {
	return func(c *smtptest.Config) { c.Password = password }
}
