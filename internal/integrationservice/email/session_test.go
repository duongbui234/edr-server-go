package email_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/email"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/email/smtptest"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
)

// anywhere là chính sách cho nối tới mọi địa chỉ, kể cả loopback nơi máy chủ test nghe.
type anywhere struct{}

func (anywhere) Check(netip.Addr) error { return nil }

const (
	user     = "edr@corp.test"
	password = "mat-khau-bi-mat-4821"
)

// message là nội dung tối thiểu của một thư; dòng ".an" kiểm việc đệm dấu chấm.
const message = "Subject: thu\r\n\r\n.an\r\nhet\r\n"

// rig là một máy chủ SMTP thử cùng CA ký chứng chỉ của nó.
type rig struct {
	server *smtptest.Server
	roots  *x509.CertPool
}

// newRig mở máy chủ có chứng chỉ tên localhost; edit sửa cách nó cư xử.
func newRig(t *testing.T, edit func(*smtptest.Config)) rig {
	t.Helper()
	ca := tlstest.NewCA(t, "Lab Org CA")
	leaf := ca.Issue(t, "mail", []string{"localhost"})
	config := smtptest.Config{
		TLS:        &tls.Config{Certificates: []tls.Certificate{leaf.TLS}, MinVersion: tls.VersionTLS12},
		Mechanisms: []string{"PLAIN", "LOGIN"},
		Username:   user,
		Password:   password,
	}
	if edit != nil {
		edit(&config)
	}
	return rig{server: smtptest.New(t, config), roots: ca.Pool()}
}

// settings trả cấu hình phiên trỏ vào máy chủ của rig.
func (r rig) settings(mode string) email.Settings {
	return email.Settings{
		Target:    outbound.Target{Host: "localhost", Port: r.server.Port, RootCAs: r.roots},
		Mode:      mode,
		Username:  user,
		Password:  []byte(password),
		LocalName: "edr.test",
	}
}

// send mở một phiên, gửi message tới một người nhận rồi đóng. Trả lỗi của bước hỏng.
func send(ctx context.Context, settings email.Settings) error {
	session, err := email.Open(ctx, outbound.NewDialer(anywhere{}), settings)
	if err != nil {
		return err
	}
	defer session.Quit()
	return session.Send("gui@corp.test", "truc@corp.test", []byte(message), nil)
}

// requireCode kiểm lỗi là *email.Error mang mã code và trả nó.
func requireCode(t *testing.T, err error, code string) *email.Error {
	t.Helper()
	var failed *email.Error
	require.ErrorAs(t, err, &failed)
	require.Equal(t, code, failed.Code, "lỗi: %v", err)
	return failed
}

// requireNothingSecret kiểm máy chủ chưa nhận tên, mật khẩu, người gửi hay nội dung nào.
func requireNothingSecret(t *testing.T, server *smtptest.Server) {
	t.Helper()
	require.False(t, server.Received("AUTH "), "đã gửi lệnh AUTH: %v", server.Lines())
	require.False(t, server.Received("MAIL FROM"), "đã gửi người gửi: %v", server.Lines())
	require.Empty(t, server.Messages())
}

// Cả hai chế độ TLS và cả hai cơ chế đăng nhập đưa được thư tới máy chủ, sau khi đã mã hoá.
func TestSendDeliversOverEncryptedSession(t *testing.T) {
	cases := []struct {
		name       string
		mode       string
		mechanisms []string
		username   string // "" là không đăng nhập.
		wantAuth   string // Đầu dòng AUTH mong đợi; "" là không có.
	}{
		{"TLS ngay, PLAIN", contract.TLSImplicit, []string{"LOGIN", "PLAIN"}, user, "AUTH PLAIN "},
		{"STARTTLS, chỉ có LOGIN", contract.TLSStartTLS, []string{"LOGIN"}, user, "AUTH LOGIN"},
		{"STARTTLS, không đăng nhập", contract.TLSStartTLS, nil, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, func(config *smtptest.Config) {
				config.Implicit = c.mode == contract.TLSImplicit
				config.Mechanisms, config.Username = c.mechanisms, c.username
			})
			settings := r.settings(c.mode)
			if c.username == "" {
				settings.Username, settings.Password = "", nil
			}
			require.NoError(t, send(t.Context(), settings))

			messages := r.server.Messages()
			require.Len(t, messages, 1)
			require.True(t, messages[0].TLS, "thư đi qua kênh chưa mã hoá")
			require.Equal(t, "gui@corp.test", messages[0].From)
			require.Equal(t, []string{"truc@corp.test"}, messages[0].To)
			require.Equal(t, message, string(messages[0].Data))
			require.True(t, r.server.Received("EHLO edr.test"))
			if c.wantAuth == "" {
				require.False(t, r.server.Received("AUTH "))
				return
			}
			require.True(t, r.server.Received(c.wantAuth), "dòng nhận được: %v", r.server.Lines())
			// Không dòng nào mang tên hay mật khẩu đi trước khi có TLS.
			for _, line := range r.server.Lines() {
				if !line.TLS {
					require.NotContains(t, line.Text, "AUTH")
					require.NotContains(t, line.Text, "MAIL")
				}
			}
		})
	}
}

// Máy chủ không nhận STARTTLS thì bị từ chối: không tên, mật khẩu hay nội dung nào đi rõ.
func TestRefusesServerWithoutSTARTTLS(t *testing.T) {
	cases := []struct {
		name string
		edit func(*smtptest.Config)
	}{
		{"không quảng cáo", func(c *smtptest.Config) { c.NoSTARTTLS = true }},
		{"quảng cáo mà từ chối lệnh", func(c *smtptest.Config) {
			c.Replies = map[smtptest.Step]string{smtptest.StartTLS: "454 4.7.0 TLS not available"}
		}},
		{"máy chủ chỉ biết HELO", func(c *smtptest.Config) {
			c.Replies = map[smtptest.Step]string{smtptest.EHLO: "250 mail.test"}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, c.edit)
			_ = requireCode(t, send(t.Context(), r.settings(contract.TLSStartTLS)), contract.CodeSTARTTLSUnavailable) // Chỉ cần mã.
			requireNothingSecret(t, r.server)
		})
	}
}

// Kẻ đứng giữa chèn câu trả lời rõ ngay sau 220: máy khách không được tin nó là trả lời
// của phiên đã mã hoá, ở đây là danh sách cơ chế lạ. Byte đó hoặc bị bỏ cùng bộ đệm cũ,
// hoặc làm bắt tay hỏng.
func TestIgnoresDataInjectedBeforeHandshake(t *testing.T) {
	r := newRig(t, func(c *smtptest.Config) { c.Inject = "250-mail.test\r\n250 AUTH EXTERNAL\r\n" })
	err := send(t.Context(), r.settings(contract.TLSStartTLS))
	if err != nil {
		_ = requireCode(t, err, contract.CodeTLSHandshakeFailed) // Chỉ cần mã.
		requireNothingSecret(t, r.server)
		return
	}
	require.True(t, r.server.Received("AUTH PLAIN "), "máy khách đã tin trả lời chèn vào: %v", r.server.Lines())
}

// Chứng chỉ sai thì nói đúng vì sao, ở cả hai chế độ, và không có gì đi tiếp.
func TestCertificateFailuresSayWhy(t *testing.T) {
	ca := tlstest.NewCA(t, "Lab Org CA")
	other := tlstest.NewCA(t, "Other CA")
	cases := []struct {
		name string
		leaf tlstest.Leaf
		code string
	}{
		{"CA lạ", other.Issue(t, "mail", []string{"localhost"}), contract.CodeTLSUnknownCA},
		{"sai tên máy", ca.Issue(t, "mail", []string{"mail.other.test"}), contract.CodeTLSHostnameMismatch},
		{"hết hạn", ca.Issue(t, "mail", []string{"localhost"}, tlstest.Expired()), contract.CodeTLSCertExpired},
	}
	for _, c := range cases {
		for _, mode := range []string{contract.TLSImplicit, contract.TLSStartTLS} {
			t.Run(c.name+", "+mode, func(t *testing.T) {
				r := newRig(t, func(config *smtptest.Config) {
					config.Implicit = mode == contract.TLSImplicit
					config.TLS = &tls.Config{Certificates: []tls.Certificate{c.leaf.TLS}, MinVersion: tls.VersionTLS12}
				})
				r.roots = ca.Pool()
				failed := requireCode(t, send(t.Context(), r.settings(mode)), c.code)
				require.True(t, failed.Link)
				requireNothingSecret(t, r.server)
			})
		}
	}
}

// Máy chủ chỉ nêu cơ chế lạ: không gửi mật khẩu và cũng không gửi thư mà không đăng nhập.
func TestUnsupportedMechanismsSendNoPassword(t *testing.T) {
	for _, mechanisms := range [][]string{{"CRAM-MD5", "XOAUTH2"}, nil} {
		r := newRig(t, func(c *smtptest.Config) { c.Mechanisms = mechanisms })
		failed := requireCode(t, send(t.Context(), r.settings(contract.TLSStartTLS)), contract.CodeAuthUnsupported)
		require.True(t, failed.Link)
		requireNothingSecret(t, r.server)
		require.False(t, r.server.Received(base64.StdEncoding.EncodeToString([]byte(password))))
	}
}

// Mỗi chỗ máy chủ từ chối hay mất kết nối cho một mã riêng, kèm phân loại mà luồng gửi
// dùng (06.22 mục 21.2). Không lỗi nào mang câu trả lời của máy chủ.
func TestServerRepliesBecomeCodes(t *testing.T) {
	const secretText = "noi-dung-may-chu 10.9.8.7"
	reply := func(step smtptest.Step, text string) func(*smtptest.Config) {
		return func(c *smtptest.Config) { c.Replies = map[smtptest.Step]string{step: text + " " + secretText} }
	}
	cases := []struct {
		name      string
		edit      func(*smtptest.Config)
		code      string
		reply     int
		link      bool
		permanent bool
		unknown   bool
	}{
		{name: "lời chào từ chối", edit: reply(smtptest.Greeting, "554 5.3.2"), code: contract.CodeSMTPGreetingFailed, reply: 554, link: true},
		{name: "EHLO từ chối", edit: reply(smtptest.EHLO, "421 4.3.2"), code: contract.CodeSMTPGreetingFailed, reply: 421, link: true},
		{name: "sai mật khẩu", edit: func(c *smtptest.Config) { c.Password = "khac" }, code: contract.CodeAuthFailed, reply: 535, link: true},
		{name: "người gửi bị từ chối", edit: reply(smtptest.Mail, "553 5.1.8"), code: contract.CodeSenderRejected, reply: 553, link: true},
		{name: "người nhận bị từ chối", edit: reply(smtptest.Rcpt, "550 5.1.1"), code: contract.CodeRecipientRejected, reply: 550, permanent: true},
		{name: "hộp thư bận", edit: reply(smtptest.Rcpt, "450 4.2.1"), code: contract.CodeSMTPTemporary, reply: 450},
		{name: "quá nhiều người nhận", edit: reply(smtptest.Rcpt, "552 5.5.3"), code: contract.CodeSMTPTemporary, reply: 552},
		{name: "cấm chuyển tiếp", edit: reply(smtptest.Rcpt, "550 5.7.1"), code: contract.CodeRelayDenied, reply: 550},
		{name: "DATA bị từ chối", edit: reply(smtptest.Data, "554 5.5.1"), code: contract.CodeSMTPTemporary, reply: 554},
		{name: "chưa nhận sau dấu chấm", edit: reply(smtptest.Dot, "451 4.3.0"), code: contract.CodeSMTPTemporary, reply: 451},
		{name: "chính sách sau dấu chấm", edit: reply(smtptest.Dot, "550 5.7.26"), code: contract.CodeRelayDenied, reply: 550},
		{name: "nội dung bị từ chối", edit: reply(smtptest.Dot, "554 5.6.0"), code: contract.CodeMessageRejected, reply: 554, permanent: true},
		{name: "đứt trước dấu chấm", edit: func(c *smtptest.Config) { c.Drop = smtptest.Rcpt }, code: contract.CodeConnectionLost, link: true},
		{name: "đứt sau dấu chấm", edit: func(c *smtptest.Config) { c.Drop = smtptest.Dot }, code: contract.CodeConnectionLost, unknown: true},
		{name: "im sau dấu chấm", edit: func(c *smtptest.Config) { c.Hang = smtptest.Dot }, code: contract.CodeConnectionLost, unknown: true},
		{name: "trả lời lạ sau dấu chấm", edit: reply(smtptest.Dot, "hỏng"), code: contract.CodeConnectionLost, unknown: true},
		// Câu không đúng khuôn: textproto đưa nguyên dòng của máy chủ vào lỗi, mà dòng đó có thể mang địa chỉ hay IP.
		{name: "trả lời lạ ở MAIL", edit: reply(smtptest.Mail, "hỏng"), code: contract.CodeConnectionLost, link: true},
		{name: "trả lời lạ ở RCPT", edit: reply(smtptest.Rcpt, "hỏng"), code: contract.CodeConnectionLost, link: true},
		{name: "trả lời lạ ở DATA", edit: reply(smtptest.Data, "hỏng"), code: contract.CodeConnectionLost, link: true},
		{name: "im trước dấu chấm", edit: func(c *smtptest.Config) { c.Hang = smtptest.Mail }, code: contract.CodeConnectionLost, link: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, c.edit)
			settings := r.settings(contract.TLSStartTLS)
			settings.Timeout, settings.ReplyTimeout = 2*time.Second, 300*time.Millisecond

			err := send(t.Context(), settings)
			failed := requireCode(t, err, c.code)
			require.Equal(t, c.reply, failed.Reply, "mã SMTP")
			require.Equal(t, c.link, failed.Link, "lỗi đường")
			require.Equal(t, c.permanent, failed.Permanent, "từ chối hẳn")
			require.Equal(t, c.unknown, failed.Unknown, "không rõ đã tới chưa")
			require.NotContains(t, err.Error(), "noi-dung-may-chu")
			require.NotContains(t, err.Error(), password)
		})
	}
}

// Mốc trước dấu chấm chạy khi nội dung đã ghi vào phiên; nó trả lỗi thì dấu chấm không
// bao giờ đi, nên máy chủ không nhận thư.
func TestBeforeDotCanStopTheMessage(t *testing.T) {
	r := newRig(t, nil)
	session, err := email.Open(t.Context(), outbound.NewDialer(anywhere{}), r.settings(contract.TLSStartTLS))
	require.NoError(t, err)
	stop := errors.New("kho từ chối ghi mốc")
	err = session.Send("gui@corp.test", "truc@corp.test", []byte(message), func() error { return stop })
	require.ErrorIs(t, err, stop)
	session.Quit() // Không được ghi QUIT: ghi lệnh lúc này sẽ đóng luồng DATA và gửi dấu chấm.

	require.Eventually(t, func() bool { return r.server.Received("DATA") }, time.Second, 10*time.Millisecond)
	require.Never(t, func() bool { return len(r.server.Messages()) > 0 || r.server.Received("QUIT") },
		200*time.Millisecond, 20*time.Millisecond)
}

// Lượt thăm dò đi tới MAIL FROM rồi huỷ giao dịch: không người nhận, không nội dung.
func TestCheckSendsNoMessage(t *testing.T) {
	r := newRig(t, nil)
	session, err := email.Open(t.Context(), outbound.NewDialer(anywhere{}), r.settings(contract.TLSStartTLS))
	require.NoError(t, err)
	require.NoError(t, session.Check("gui@corp.test"))
	session.Quit()

	require.True(t, r.server.Received("MAIL FROM:<gui@corp.test>"))
	require.True(t, r.server.Received("RSET"))
	require.False(t, r.server.Received("RCPT"))
	require.Empty(t, r.server.Messages())
}

// Địa chỉ bị chặn thì không có kết nối nào được mở.
func TestBlockedAddressIsNotConnected(t *testing.T) {
	r := newRig(t, nil)
	for _, mode := range []string{contract.TLSImplicit, contract.TLSStartTLS} {
		_, err := email.Open(t.Context(), outbound.NewDialer(outbound.FixedPolicy{}), r.settings(mode))
		require.True(t, requireCode(t, err, contract.CodeAddressBlocked).Link)
	}
	require.Zero(t, r.server.Sessions())
}

// Huỷ ngữ cảnh đóng kết nối, nên một phiên đang chờ máy chủ dừng ngay.
func TestCancelClosesTheSession(t *testing.T) {
	r := newRig(t, func(c *smtptest.Config) { c.Hang = smtptest.Rcpt })
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(200*time.Millisecond, cancel)
	started := time.Now()
	err := send(ctx, r.settings(contract.TLSStartTLS))
	require.ErrorIs(t, err, context.Canceled)
	require.Less(t, time.Since(started), 5*time.Second)
}
