package integrationservice_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
	"github.com/duongbui234/edr-server-go/internal/platform/secretbox"
)

// siemLab là một Integration Service trên kho riêng, kèm CA và chứng chỉ của một SIEM.
type siemLab struct {
	*lab
	t      *testing.T
	client integrationv1.IntegrationServiceClient
	ca     *tlstest.CA  // CA nội bộ của SIEM.
	server tlstest.Leaf // Chứng chỉ máy chủ, tên "localhost".
	edr    tlstest.Leaf // Chứng chỉ phía EDR do cùng CA cấp.
}

// newSIEMLab dựng dịch vụ cùng CA thử. edits đi thẳng vào l.client.
func newSIEMLab(t *testing.T, edits ...func(*integrationservice.ServerOptions)) *siemLab {
	t.Helper()
	l := newLab(t)
	ca := tlstest.NewCA(t, "Lab Org CA")
	return &siemLab{
		lab: l, t: t, client: l.client(t, mtls.APIGateway, edits...), ca: ca,
		server: ca.Issue(t, "siem", []string{"localhost"}),
		edr:    ca.Issue(t, "edr-client", nil),
	}
}

// config là yêu cầu lưu hợp lệ trỏ tới port, tin CA thử, chưa có chứng chỉ phía EDR.
func (s *siemLab) config(version uint64, port uint16) *integrationv1.SaveSiemConfigRequest {
	ca := string(s.ca.PEM)
	return &integrationv1.SaveSiemConfigRequest{
		Actor: actor(auth.RoleAdministrator), Version: version,
		Host: "localhost", Port: uint32(port), MinSeverity: 3, CaPem: &ca,
	}
}

// withClient thêm chứng chỉ và khoá phía EDR vào yêu cầu lưu.
func (s *siemLab) withClient(req *integrationv1.SaveSiemConfigRequest) *integrationv1.SaveSiemConfigRequest {
	req.ClientCertificate = &integrationv1.ClientCertificate{
		CertPem: string(s.edr.CertPEM),
		KeyPem:  append([]byte(nil), s.edr.KeyPEM...), // Bản sao: phía gọi có thể xoá sau khi gửi.
	}
	return req
}

// save lưu và đòi thành công, trả version mới.
func (s *siemLab) save(req *integrationv1.SaveSiemConfigRequest) uint64 {
	s.t.Helper()
	out, err := s.client.SaveSiemConfig(s.t.Context(), req)
	require.NoError(s.t, err)
	return out.GetVersion()
}

// stored đọc cấu hình qua API như trang Tích hợp.
func (s *siemLab) stored() *integrationv1.GetSiemConfigResponse {
	s.t.Helper()
	out, err := s.client.GetSiemConfig(s.t.Context(), &integrationv1.GetSiemConfigRequest{Actor: actor(auth.RoleAdministrator)})
	require.NoError(s.t, err)
	return out
}

// send bấm "gửi bản thử" và đòi RPC trả lời được.
func (s *siemLab) send() *integrationv1.TestSiemResponse {
	s.t.Helper()
	out, err := s.client.TestSiem(s.t.Context(), &integrationv1.TestSiemRequest{Actor: actor(auth.RoleAdministrator)})
	require.NoError(s.t, err)
	return out
}

// state đọc tình trạng SIEM mà mọi vai trò thấy.
func (s *siemLab) state() integrationv1.ConnectionState {
	s.t.Helper()
	out, err := s.client.GetOverview(s.t.Context(), &integrationv1.GetOverviewRequest{Actor: actor(auth.RoleReadOnly)})
	require.NoError(s.t, err)
	return out.GetSiem().GetState()
}

// refused đòi lời lưu bị từ chối vì trường sai và trả bảng trường → mã lỗi.
func refused(t *testing.T, err error) map[string]string {
	t.Helper()
	require.Equal(t, codes.InvalidArgument, status.Code(err), "%v", err)
	require.Equal(t, contract.ReasonValidationFailed, rpcerr.Reason(err))
	fields := map[string]string{}
	for _, detail := range status.Convert(err).Details() {
		if bad, ok := detail.(*errdetails.BadRequest); ok {
			for _, violation := range bad.GetFieldViolations() {
				fields[violation.GetField()] = violation.GetReason()
			}
		}
	}
	return fields
}

// auditRow là phần của một bản ghi kiểm toán mà test xem.
type auditRow struct {
	Action, Outcome, Reason string
	Details                 map[string]any
}

// audits trả các bản ghi kiểm toán theo thứ tự ghi.
func (l *lab) audits(t *testing.T) []auditRow {
	t.Helper()
	rows, err := l.admin.QueryContext(t.Context(), `SELECT a.action, a.outcome, COALESCE(a.reason_code, ''), COALESCE(a.details, '{}')
		FROM audit_events a JOIN audit_outbox o ON o.audit_id = a.id ORDER BY o.queued_at, o.audit_id`)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var out []auditRow
	for rows.Next() {
		var row auditRow
		var details []byte
		require.NoError(t, rows.Scan(&row.Action, &row.Outcome, &row.Reason, &details))
		require.NoError(t, json.Unmarshal(details, &row.Details))
		out = append(out, row)
	}
	require.NoError(t, rows.Err())
	return out
}

// dump trả mọi thứ đã nằm trong database dưới dạng chữ, để tìm bí mật.
func (l *lab) dump(t *testing.T) string {
	t.Helper()
	var all strings.Builder
	for _, query := range []string{
		`SELECT to_jsonb(c)::text FROM siem_config c`,
		`SELECT to_jsonb(s)::text FROM ioc_source s`,
		`SELECT to_jsonb(s)::text FROM ioc_source_state s`,
		`SELECT to_jsonb(a)::text FROM audit_events a`,
		`SELECT record::text FROM audit_outbox`,
	} {
		rows, err := l.admin.QueryContext(t.Context(), query)
		require.NoError(t, err)
		for rows.Next() {
			var line string
			require.NoError(t, rows.Scan(&line))
			all.WriteString(line + "\n")
		}
		require.NoError(t, rows.Err())
		require.NoError(t, rows.Close())
	}
	return all.String()
}

// TestSaveThenReadConfig: lần lưu đầu dùng version 0; đọc lại thấy tên và hạn của
// chứng chỉ, không thấy khoá; tình trạng chuyển từ "chưa khai" sang "đang tắt".
func TestSaveThenReadConfig(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	require.Zero(t, s.stored().GetVersion(), "chưa khai")
	require.EqualValues(t, 1, s.save(s.withClient(s.config(0, 6514))))

	got := s.stored()
	require.EqualValues(t, 1, got.GetVersion())
	require.Equal(t, "localhost", got.GetHost())
	require.EqualValues(t, 6514, got.GetPort())
	require.EqualValues(t, 3, got.GetMinSeverity())
	require.False(t, got.GetEnabled())
	require.Len(t, got.GetCa(), 1)
	require.Equal(t, "CN=Lab Org CA", got.GetCa()[0].GetSubject())
	require.True(t, got.GetCa()[0].GetNotAfter().AsTime().After(time.Now()))
	require.Equal(t, "CN=edr-client", got.GetClientCertificate().GetSubject())
	require.True(t, got.GetSecretReadable())
	require.Equal(t, integrationv1.ConnectionState_CONNECTION_STATE_DISABLED, s.state())

	body, err := protojson.Marshal(got)
	require.NoError(t, err)
	require.NotContains(t, string(body), "PRIVATE KEY")
	require.NotContains(t, s.dump(t), "PRIVATE KEY", "khoá trong database phải ở dạng đã mã hoá")

	rows := s.audits(t)
	require.Len(t, rows, 1)
	require.Equal(t, contract.ActionSIEMSave, rows[0].Action)
	require.Equal(t, "success", rows[0].Outcome)
	require.Equal(t, "localhost", rows[0].Details["host"])
	require.EqualValues(t, 6514, rows[0].Details["port"])
	require.ElementsMatch(t, []any{"host", "port", "min_severity", "ca", "client_certificate"}, rows[0].Details["changed"])
	require.Len(t, rows[0].Details["ca_sha256"], 64)
	require.Len(t, rows[0].Details["client_certificate_sha256"], 64)
}

// TestSendTestReachesTheSIEM: bản thử tới bộ nhận mang đúng mã, và có hai bản ghi kiểm
// toán: ý định trước khi nối và kết quả.
func TestSendTestReachesTheSIEM(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.save(s.config(0, receiver.Port))

	got := s.send()
	require.True(t, got.GetWritten())
	require.Empty(t, got.GetErrorCode())
	require.Regexp(t, regexp.MustCompile(`^EDR-TEST-[0-9A-Z]{8}$`), got.GetCode())
	frames := receiver.Frames()
	require.Len(t, frames, 1)
	require.Contains(t, frames[0], "externalId="+got.GetCode())
	require.Contains(t, frames[0], " edr-server edr-server - test - CEF:0|")

	rows := s.audits(t)[1:] // Dòng đầu là lần lưu.
	require.Len(t, rows, 2)
	require.Equal(t, contract.ActionSIEMTest, rows[0].Action)
	require.Equal(t, "success", rows[0].Outcome)
	require.Equal(t, got.GetCode(), rows[0].Details["code"])
	require.Equal(t, "localhost", rows[0].Details["host"])
	require.Equal(t, contract.ActionSIEMTestResult, rows[1].Action)
	require.Equal(t, "success", rows[1].Outcome)
	require.Equal(t, got.GetCode(), rows[1].Details["code"])
}

// TestSendTestWithClientCertificate: SIEM đòi chứng chỉ phía EDR. Thiếu thì bị từ chối
// kèm lý do; nạp rồi thì gửi được và SIEM thấy đúng chứng chỉ đó.
func TestSendTestWithClientCertificate(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	config := serverTLS(s.server)
	config.ClientAuth, config.ClientCAs = requireClientCert, s.ca.Pool()
	receiver := tlstest.NewReceiver(t, config, tlstest.CloseCleanly)
	version := s.save(s.config(0, receiver.Port))

	got := s.send()
	require.False(t, got.GetWritten())
	require.Equal(t, contract.CodeTLSClientCertRequired, got.GetErrorCode())
	require.Empty(t, got.GetCode(), "không ghi được thì không có mã để tìm")
	last := s.audits(t)
	require.Equal(t, "failure", last[len(last)-1].Outcome)
	require.Equal(t, strings.ToLower(contract.CodeTLSClientCertRequired), last[len(last)-1].Reason)

	s.save(s.withClient(s.config(version, receiver.Port)))
	got = s.send()
	require.True(t, got.GetWritten(), got.GetErrorCode())
	require.Equal(t, []string{"edr-client"}, receiver.Peers()[len(receiver.Peers())-1:])
}

// TestSecretStaysWhenOtherFieldsChange: sửa trường không phải đích mà không nạp lại thì
// chứng chỉ và khoá giữ nguyên, vẫn dùng được.
func TestSecretStaysWhenOtherFieldsChange(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	config := serverTLS(s.server)
	config.ClientAuth, config.ClientCAs = requireClientCert, s.ca.Pool()
	receiver := tlstest.NewReceiver(t, config, tlstest.CloseCleanly)
	version := s.save(s.withClient(s.config(0, receiver.Port)))

	next := s.config(version, receiver.Port)
	next.MinSeverity, next.CaPem = 5, nil // CA vắng là giữ CA đã lưu.
	s.save(next)

	got := s.stored()
	require.EqualValues(t, 5, got.GetMinSeverity())
	require.Len(t, got.GetCa(), 1)
	require.NotNil(t, got.ClientCertificate)
	require.True(t, s.send().GetWritten())
}

// TestChangingDestinationRequiresReloadingSecret (06.22 Đ1): đổi địa chỉ, cổng hoặc CA
// mà giữ khoá cũ thì bị từ chối, nên người chiếm một tài khoản Administrator không trỏ
// được khoá đã lưu sang máy của họ.
func TestChangingDestinationRequiresReloadingSecret(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	version := s.save(s.withClient(s.config(0, 6514)))
	otherCA := string(tlstest.NewCA(t, "CA khác").PEM)
	system := ""
	changes := map[string]func(*integrationv1.SaveSiemConfigRequest){
		"đổi địa chỉ":        func(r *integrationv1.SaveSiemConfigRequest) { r.Host = "siem.example" },
		"đổi cổng":           func(r *integrationv1.SaveSiemConfigRequest) { r.Port = 1514 },
		"đổi CA":             func(r *integrationv1.SaveSiemConfigRequest) { r.CaPem = &otherCA },
		"chuyển CA hệ thống": func(r *integrationv1.SaveSiemConfigRequest) { r.CaPem = &system },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			req := s.config(version, 6514)
			change(req)
			_, err := s.client.SaveSiemConfig(t.Context(), req)
			require.Equal(t, map[string]string{"client_certificate": contract.FieldSecretRequired}, refused(t, err))
		})
	}
	got := s.stored()
	require.EqualValues(t, version, got.GetVersion(), "lần bị từ chối không đổi gì")
	require.Equal(t, "localhost", got.GetHost())
	rows := s.audits(t)
	require.Equal(t, "secret_required", rows[len(rows)-1].Reason)

	// Bỏ chứng chỉ phía EDR, hoặc nạp lại, thì đổi đích được.
	remove := s.config(version, 1514)
	remove.ClientCertificate = &integrationv1.ClientCertificate{Remove: true}
	version = s.save(remove)
	require.Nil(t, s.stored().ClientCertificate)
	version = s.save(s.withClient(s.config(version, 6514)))
	s.save(s.withClient(s.config(version, 1514)))
}

// TestEditingDestinationInDatabaseDoesNotMoveSecret: bản mã bị buộc vào đích bằng AAD,
// nên sửa thẳng host trong database cũng không gửi được khoá sang đích mới.
func TestEditingDestinationInDatabaseDoesNotMoveSecret(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.save(s.withClient(s.config(0, 6514)))
	_, err := s.admin.ExecContext(t.Context(), `UPDATE siem_config SET port = $1`, int(receiver.Port))
	require.NoError(t, err)

	got := s.send()
	require.False(t, got.GetWritten())
	require.Equal(t, contract.CodeSecretUnreadable, got.GetErrorCode())
	require.Zero(t, receiver.Accepted(), "không nối khi không mở được khoá")
	require.False(t, s.stored().GetSecretReadable())
}

// TestSaveRefusesBadFields: mỗi ô sai cho đúng ô và đúng mã, và không gì được lưu.
func TestSaveRefusesBadFields(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	ca, edr := string(s.ca.PEM), s.ca.Issue(t, "edr", nil)
	stranger := s.ca.Issue(t, "stranger", nil)
	expired := s.ca.Issue(t, "old", nil, tlstest.Expired())
	encrypted := "-----BEGIN ENCRYPTED PRIVATE KEY-----\nAAAA\n-----END ENCRYPTED PRIVATE KEY-----\n"
	bundle := string(edr.CertPEM) + string(edr.KeyPEM) // Tệp gộp chứng chỉ và khoá.
	pointer := func(value string) *string { return &value }
	client := func(cert, key string) *integrationv1.ClientCertificate {
		return &integrationv1.ClientCertificate{CertPem: cert, KeyPem: []byte(key)}
	}
	tests := []struct {
		name string                                       // Tên ca.
		edit func(r *integrationv1.SaveSiemConfigRequest) // Làm hỏng một yêu cầu hợp lệ.
		want map[string]string                            // Ô và mã mong đợi.
	}{
		{"thiếu địa chỉ", func(r *integrationv1.SaveSiemConfigRequest) { r.Host = "" }, map[string]string{"host": contract.FieldRequired}},
		{"có lược đồ", func(r *integrationv1.SaveSiemConfigRequest) { r.Host = "https://siem.lab" }, map[string]string{"host": contract.FieldInvalid}},
		{"có cổng", func(r *integrationv1.SaveSiemConfigRequest) { r.Host = "siem.lab:6514" }, map[string]string{"host": contract.FieldInvalid}},
		{"có dấu cách", func(r *integrationv1.SaveSiemConfigRequest) { r.Host = "siem lab" }, map[string]string{"host": contract.FieldInvalid}},
		{"IPv6 có vùng", func(r *integrationv1.SaveSiemConfigRequest) { r.Host = "::1%lo" }, map[string]string{"host": contract.FieldInvalid}},
		{"IPv4 lồng có vùng", func(r *integrationv1.SaveSiemConfigRequest) { r.Host = "::ffff:127.0.0.1%lo" }, map[string]string{"host": contract.FieldInvalid}},
		{"ngoặc vuông", func(r *integrationv1.SaveSiemConfigRequest) { r.Host = "[fd00::5]" }, map[string]string{"host": contract.FieldInvalid}},
		{"IPv4 sai", func(r *integrationv1.SaveSiemConfigRequest) { r.Host = "999.999.999.999" }, map[string]string{"host": contract.FieldInvalid}},
		{"tên quá dài", func(r *integrationv1.SaveSiemConfigRequest) { r.Host = strings.Repeat("a.", 127) + "a" }, map[string]string{"host": contract.FieldInvalid}},
		{"khoá dán vào ô địa chỉ", func(r *integrationv1.SaveSiemConfigRequest) { r.Host = string(edr.KeyPEM) }, map[string]string{"host": contract.FieldInvalid}},
		{"cổng 0", func(r *integrationv1.SaveSiemConfigRequest) { r.Port = 0 }, map[string]string{"port": contract.FieldOutOfRange}},
		{"cổng quá lớn", func(r *integrationv1.SaveSiemConfigRequest) { r.Port = 65536 }, map[string]string{"port": contract.FieldOutOfRange}},
		{"mức quá thấp", func(r *integrationv1.SaveSiemConfigRequest) { r.MinSeverity = 1 }, map[string]string{"min_severity": contract.FieldOutOfRange}},
		{"mức quá cao", func(r *integrationv1.SaveSiemConfigRequest) { r.MinSeverity = 6 }, map[string]string{"min_severity": contract.FieldOutOfRange}},
		{"CA không phải PEM", func(r *integrationv1.SaveSiemConfigRequest) { r.CaPem = pointer("không phải PEM") }, map[string]string{"ca_pem": contract.FieldNotCertificate}},
		{"CA kèm chữ thừa", func(r *integrationv1.SaveSiemConfigRequest) { r.CaPem = pointer("subject=Lab\n" + ca) }, map[string]string{"ca_pem": contract.FieldNotCertificate}},
		{"khối hỏng trước khối tốt", func(r *integrationv1.SaveSiemConfigRequest) {
			r.CaPem = pointer("-----BEGIN CERTIFICATE-----\n!!!\n" + ca)
		}, map[string]string{"ca_pem": contract.FieldNotCertificate}},
		{"tệp gộp dán vào ô CA", func(r *integrationv1.SaveSiemConfigRequest) { r.CaPem = pointer(ca + string(edr.KeyPEM)) }, map[string]string{"ca_pem": contract.FieldNotCertificate}},
		{"ô CA không có chứng chỉ CA", func(r *integrationv1.SaveSiemConfigRequest) { r.CaPem = pointer(string(s.server.CertPEM)) }, map[string]string{"ca_pem": contract.FieldNotCA}},
		{"CA quá lớn", func(r *integrationv1.SaveSiemConfigRequest) { r.CaPem = pointer(strings.Repeat(ca, 200)) }, map[string]string{"ca_pem": contract.FieldTooLarge}},
		{"tệp gộp dán vào ô chứng chỉ", func(r *integrationv1.SaveSiemConfigRequest) { r.ClientCertificate = client(bundle, string(edr.KeyPEM)) }, map[string]string{"client_certificate.cert_pem": contract.FieldNotCertificate}},
		{"thiếu khoá", func(r *integrationv1.SaveSiemConfigRequest) { r.ClientCertificate = client(string(edr.CertPEM), "") }, map[string]string{"client_certificate.key_pem": contract.FieldRequired}},
		{"thiếu chứng chỉ", func(r *integrationv1.SaveSiemConfigRequest) { r.ClientCertificate = client("", string(edr.KeyPEM)) }, map[string]string{"client_certificate.cert_pem": contract.FieldRequired}},
		{"ô khoá là chứng chỉ", func(r *integrationv1.SaveSiemConfigRequest) {
			r.ClientCertificate = client(string(edr.CertPEM), string(edr.CertPEM))
		}, map[string]string{"client_certificate.key_pem": contract.FieldNotPrivateKey}},
		{"hai khoá", func(r *integrationv1.SaveSiemConfigRequest) {
			r.ClientCertificate = client(string(edr.CertPEM), string(edr.KeyPEM)+string(edr.KeyPEM))
		}, map[string]string{"client_certificate.key_pem": contract.FieldNotPrivateKey}},
		{"khoá còn mật khẩu", func(r *integrationv1.SaveSiemConfigRequest) {
			r.ClientCertificate = client(string(edr.CertPEM), encrypted)
		}, map[string]string{"client_certificate.key_pem": contract.FieldKeyEncrypted}},
		{"khoá không khớp", func(r *integrationv1.SaveSiemConfigRequest) {
			r.ClientCertificate = client(string(edr.CertPEM), string(stranger.KeyPEM))
		}, map[string]string{"client_certificate.key_pem": contract.FieldKeyMismatch}},
		{"chứng chỉ hết hạn", func(r *integrationv1.SaveSiemConfigRequest) {
			r.ClientCertificate = client(string(expired.CertPEM), string(expired.KeyPEM))
		}, map[string]string{"client_certificate.cert_pem": contract.FieldCertExpired}},
		{"bỏ mà vẫn gửi nội dung", func(r *integrationv1.SaveSiemConfigRequest) {
			r.ClientCertificate = client(string(edr.CertPEM), string(edr.KeyPEM))
			r.ClientCertificate.Remove = true
		}, map[string]string{"client_certificate": contract.FieldInvalid}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := s.config(0, 6514)
			tt.edit(req)
			_, err := s.client.SaveSiemConfig(t.Context(), req)
			require.Equal(t, tt.want, refused(t, err))
			require.NotContains(t, status.Convert(err).Proto().String(), "BEGIN")
		})
	}
	require.Zero(t, s.stored().GetVersion())
	require.NotContains(t, s.dump(t), "PRIVATE KEY")
}

// TestSecondSaveOnStaleVersionIsRefused: hai Administrator mở cùng một bản; người lưu
// sau bị từ chối và không ghi đè.
func TestSecondSaveOnStaleVersionIsRefused(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	version := s.save(s.config(0, 6514))
	first := s.config(version, 6514)
	first.MinSeverity = 4
	s.save(first)

	for _, stale := range []uint64{version, 0, version + 9} {
		second := s.config(stale, 6514)
		second.MinSeverity = 2
		_, err := s.client.SaveSiemConfig(t.Context(), second)
		require.Equal(t, codes.Aborted, status.Code(err), "version %d", stale)
		require.Equal(t, contract.ReasonVersionConflict, rpcerr.Reason(err))
	}
	require.EqualValues(t, 4, s.stored().GetMinSeverity())
	rows := s.audits(t)
	require.Equal(t, "failure", rows[len(rows)-1].Outcome)
	require.Equal(t, "version_conflict", rows[len(rows)-1].Reason)
}

// TestConcurrentSavesOnOneVersionOnlyOneWins: nhiều lời lưu chạy thật sự song song trên
// cùng version; khoá dòng cho đúng một lời thắng, kể cả lần lưu đầu chưa có dòng nào.
func TestConcurrentSavesOnOneVersionOnlyOneWins(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	for _, version := range []uint64{0, 1} {
		const savers = 6
		results := make(chan error, savers)
		for range savers {
			req := s.config(version, 6514)
			go func() {
				_, err := s.client.SaveSiemConfig(context.Background(), req)
				results <- err
			}()
		}
		won := 0
		for range savers {
			err := <-results
			if err == nil {
				won++
				continue
			}
			require.Equal(t, codes.Aborted, status.Code(err), "%v", err)
		}
		require.Equal(t, 1, won, "version %d", version)
	}
	require.EqualValues(t, 2, s.stored().GetVersion())
}

// TestAuditFailureLeavesConfigUnchanged: cấu hình và bản ghi kiểm toán đi cùng một giao
// dịch, nên không ghi được kiểm toán thì cấu hình không đổi.
func TestAuditFailureLeavesConfigUnchanged(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	version := s.save(s.config(0, 6514))
	_, err := s.admin.ExecContext(t.Context(), `REVOKE INSERT ON audit_events FROM integration_service_runtime`)
	require.NoError(t, err)

	next := s.config(version, 6514)
	next.MinSeverity = 5
	_, err = s.client.SaveSiemConfig(t.Context(), next)
	require.Equal(t, codes.Unavailable, status.Code(err))
	_, err = s.client.SaveSiemConfig(t.Context(), s.config(77, 6514)) // Lần bị từ chối cũng không ghi được.
	require.Equal(t, codes.Aborted, status.Code(err), "vẫn từ chối dù không ghi được kiểm toán")
	got := s.stored()
	require.EqualValues(t, version, got.GetVersion())
	require.EqualValues(t, 3, got.GetMinSeverity())
}

// TestOnlyAdministratorReadsAndWritesConfig: dịch vụ tự kiểm vai trò, phòng khi Gateway
// hay Identity & Access cho lọt.
func TestOnlyAdministratorReadsAndWritesConfig(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	s.save(s.config(0, 6514))
	for _, role := range []string{auth.RoleSOCAnalyst, auth.RoleReadOnly, ""} {
		req := s.config(1, 6514)
		req.Actor = actor(role)
		_, err := s.client.SaveSiemConfig(t.Context(), req)
		require.Equal(t, codes.PermissionDenied, status.Code(err), role)
		_, err = s.client.GetSiemConfig(t.Context(), &integrationv1.GetSiemConfigRequest{Actor: actor(role)})
		require.Equal(t, codes.PermissionDenied, status.Code(err), role)
		_, err = s.client.TestSiem(t.Context(), &integrationv1.TestSiemRequest{Actor: actor(role)})
		require.Equal(t, codes.PermissionDenied, status.Code(err), role)
	}
	require.EqualValues(t, 1, s.stored().GetVersion())
}

// TestAGroupLimitedAdministratorCannotSteerWhereAlertsGo: SIEM nhận cảnh báo của mọi nhóm,
// nên người chỉ được cấp vài nhóm mà đổi được đích thì đọc được cảnh báo của nhóm khác. Cấu
// hình đòi phạm vi toàn bộ, cùng luật với groups.write (LLD 9.3 Đ13).
func TestAGroupLimitedAdministratorCannotSteerWhereAlertsGo(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	s.save(s.config(0, 6514))
	limited := actor(auth.RoleAdministrator)
	limited.AllGroups, limited.GroupIds = false, []string{uuid.NewString()}

	req := s.config(1, 7000)
	req.Actor = limited
	_, err := s.client.SaveSiemConfig(t.Context(), req)
	require.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
	_, err = s.client.GetSiemConfig(t.Context(), &integrationv1.GetSiemConfigRequest{Actor: limited})
	require.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
	_, err = s.client.TestSiem(t.Context(), &integrationv1.TestSiemRequest{Actor: limited})
	require.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
	_, err = s.client.StartSiemResend(t.Context(), &integrationv1.StartSiemResendRequest{Actor: limited})
	require.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
	_, err = s.client.CancelSiemResend(t.Context(), &integrationv1.CancelSiemResendRequest{Actor: limited})
	require.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)

	require.EqualValues(t, 6514, s.stored().GetPort())
	// Xem tình trạng thì vẫn được: trang Tích hợp không mang dữ liệu của Máy nào.
	_, err = s.client.GetOverview(t.Context(), &integrationv1.GetOverviewRequest{Actor: limited})
	require.NoError(t, err)
}

// TestTestNeedsSavedConfig: chưa khai thì không có gì để gửi tới.
func TestTestNeedsSavedConfig(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	_, err := s.client.TestSiem(t.Context(), &integrationv1.TestSiemRequest{Actor: actor(auth.RoleAdministrator)})
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	require.Equal(t, contract.ReasonSIEMNotConfigured, rpcerr.Reason(err))
}

// TestTestIsNotSentWithoutAudit: ý định gửi được ghi trước khi nối; không ghi được thì
// không có kết nối nào tới đích.
func TestTestIsNotSentWithoutAudit(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.save(s.config(0, receiver.Port))
	_, err := s.admin.ExecContext(t.Context(), `REVOKE INSERT ON audit_events FROM integration_service_runtime`)
	require.NoError(t, err)

	_, err = s.client.TestSiem(t.Context(), &integrationv1.TestSiemRequest{Actor: actor(auth.RoleAdministrator)})
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.Zero(t, receiver.Accepted())
}

// TestCancelledTestStillLeavesATrace: người gọi huỷ giữa chừng thì ý định và kết quả
// vẫn nằm trong kiểm toán.
func TestCancelledTestStillLeavesATrace(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.NeverClose) // Giữ lời gọi đứng ở bước chờ đóng.
	s.save(s.config(0, receiver.Port))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := s.client.TestSiem(ctx, &integrationv1.TestSiemRequest{Actor: actor(auth.RoleAdministrator)})
		done <- err
	}()
	require.Eventually(t, func() bool { return len(receiver.Frames()) == 1 }, waitLimit, 10*time.Millisecond)
	cancel()
	require.Equal(t, codes.Canceled, status.Code(<-done))

	require.Eventually(t, func() bool { return len(s.audits(t)) == 3 }, waitLimit, 20*time.Millisecond)
	rows := s.audits(t)
	require.Equal(t, contract.ActionSIEMTest, rows[1].Action)
	require.Equal(t, contract.ActionSIEMTestResult, rows[2].Action)
	require.Equal(t, "failure", rows[2].Outcome)
}

// TestLostKeyFile: volume khoá bị xoá thì dịch vụ vẫn trả lời, Console được báo phải
// nhập lại, và nạp lại là dùng được.
func TestLostKeyFile(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	version := s.save(s.withClient(s.config(0, receiver.Port)))
	keyFile := filepath.Join(s.keyDir, "v1")

	// Tệp khoá bị mất hẳn.
	require.NoError(t, os.Remove(keyFile))
	require.Equal(t, integrationv1.ConnectionState_CONNECTION_STATE_SECRET_REQUIRED, s.state())
	require.False(t, s.stored().GetSecretReadable())
	require.Equal(t, contract.CodeSecretUnreadable, s.send().GetErrorCode())
	require.Zero(t, receiver.Accepted())
	_, err := s.client.SaveSiemConfig(t.Context(), s.withClient(s.config(version, receiver.Port)))
	require.Equal(t, codes.Unavailable, status.Code(err), "chưa có tệp khoá thì không lưu được bí mật")

	// Job integration-key-init tạo khoá mới: bản mã cũ vẫn không mở được, nạp lại thì dùng được.
	require.NoError(t, secretbox.Init(s.keyDir, "v1"))
	require.Equal(t, integrationv1.ConnectionState_CONNECTION_STATE_SECRET_REQUIRED, s.state())
	s.save(s.withClient(s.config(version, receiver.Port)))
	require.Equal(t, integrationv1.ConnectionState_CONNECTION_STATE_DISABLED, s.state())
	require.True(t, s.send().GetWritten())
}

// TestPrivateKeyNeverLeaves: sau một vòng lưu, gửi và bị từ chối, khoá riêng không nằm
// trong log, database (gồm kiểm toán và hàng chờ lên bus), hay phản hồi.
func TestPrivateKeyNeverLeaves(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	config := serverTLS(s.server)
	config.ClientAuth, config.ClientCAs = requireClientCert, s.ca.Pool()
	receiver := tlstest.NewReceiver(t, config, tlstest.CloseCleanly)
	version := s.save(s.withClient(s.config(0, receiver.Port)))
	s.send()
	_, moved := s.client.SaveSiemConfig(t.Context(), s.config(version, 1514)) // Bị từ chối vì Đ1.
	require.Error(t, moved)
	bad := s.withClient(s.config(version, receiver.Port))
	bad.Host = "khong hop le"
	_, invalid := s.client.SaveSiemConfig(t.Context(), bad)
	require.Error(t, invalid)
	require.NoError(t, os.Remove(filepath.Join(s.keyDir, "v1")))
	response := s.send() // Nhánh lỗi mở khoá, có ghi log.

	// Một đoạn giữa thân base64 của khoá: đủ nhận ra khoá ở bất cứ dạng chữ nào.
	lines := strings.Split(strings.TrimSpace(string(s.edr.KeyPEM)), "\n")
	secret := lines[1][:40]
	for name, where := range map[string]string{
		"log": s.logs.String(), "database": s.dump(t), "lỗi": moved.Error() + invalid.Error(), "phản hồi": response.String() + s.stored().String(),
	} {
		require.NotContains(t, where, secret, name)
		require.NotContains(t, where, "PRIVATE KEY", name)
	}
	require.NotEmpty(t, s.logs.String(), "log được thu để tìm")
}

// Kiểm tại chỗ dịch: Server là cổng gRPC đầy đủ.
var _ integrationv1.IntegrationServiceServer = (*integrationservice.Server)(nil)
