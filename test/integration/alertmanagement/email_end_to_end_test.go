package alertmanagement_test

// Cả đường của một email (06.19 mục 21, 06.22 mục 22): cảnh báo vào Alert Management, khớp
// quy tắc, vòng giao đưa sang Integration Service thật qua mTLS, luồng gửi của nó đưa thư tới
// một máy chủ SMTP do test điều khiển.

import (
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net"
	"net/mail"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/test/bufconn"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/alertmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/email/smtptest"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
	"github.com/duongbui234/edr-server-go/internal/platform/secretbox"
)

// tlsConfig dựng cấu hình TLS của máy chủ thư từ một chứng chỉ.
func tlsConfig(leaf tlstest.Leaf) *tls.Config {
	return &tls.Config{Certificates: []tls.Certificate{leaf.TLS}, MinVersion: tls.VersionTLS12}
}

// loopbackOnly là chính sách địa chỉ của test: máy chủ thư giả đứng trên 127.0.0.1, dải mà
// dịch vụ thật luôn chặn.
type loopbackOnly struct{}

// Check cho mọi địa chỉ.
func (loopbackOnly) Check(netip.Addr) error { return nil }

// integrationUnderTest là một Integration Service thật: kho riêng, cổng gRPC và luồng gửi.
type integrationUnderTest struct {
	delivery integrationv1.EmailDeliveryServiceClient // Gọi bằng chứng chỉ của alert-management.
	mailbox  *smtptest.Server                         // Máy chủ thư nhận thư của nó.
	admin    *sql.DB                                  // Superuser trên database của nó: đọc trạng thái từng email.
}

// consoleBase là địa chỉ Web Console ghi trong thư.
const consoleBase = "https://console.test"

// integrationSetup chỉnh một Integration Service thử. Giá trị zero là chạy theo giờ thật.
type integrationSetup struct {
	now func() time.Time // Đồng hồ của cổng gRPC và luồng gửi; nil là time.Now.
	// ready chạy sau khi máy chủ thư đã khai và trước khi luồng gửi chạy, để test lùi đồng hồ: lúc khai, chứng chỉ CA
	// vừa tạo phải đã có hiệu lực theo đồng hồ đó.
	ready func()
}

// mailServer là một máy chủ thư giả có chứng chỉ do CA riêng cấp.
type mailServer struct {
	*smtptest.Server
	caPEM string // CA mà cấu hình SMTP phải khai.
}

// newMailServer dựng máy chủ thư giả nghe trên 127.0.0.1.
func newMailServer(t *testing.T) mailServer {
	t.Helper()
	ca := tlstest.NewCA(t, "Lab Org CA")
	return mailServer{
		Server: smtptest.New(t, smtptest.Config{TLS: tlsConfig(ca.Issue(t, "mail", []string{"localhost"}))}),
		caPEM:  string(ca.PEM),
	}
}

// configure khai và bật máy chủ thư này trên Integration Service sau conn, bằng danh tính của API Gateway.
func (m mailServer) configure(t *testing.T, conn *grpc.ClientConn) {
	t.Helper()
	_, err := integrationv1.NewEmailAdminServiceClient(conn).SaveSmtpConfig(t.Context(), &integrationv1.SaveSmtpConfigRequest{
		Actor: adminActor(), Host: "localhost", Port: uint32(m.Port),
		TlsMode: integrationv1.SmtpTlsMode_SMTP_TLS_MODE_STARTTLS, CaPem: &m.caPEM, FromAddress: "edr-server@example.test",
		Enabled: true,
	})
	require.NoError(t, err)
}

// newIntegrationDatabase dựng database riêng của một Integration Service trên cùng PostgreSQL và trả tên nó.
func newIntegrationDatabase(t *testing.T) string {
	t.Helper()
	database := "test_is_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	// provision.sh đã tạo database trống của Integration Service; chép nó ra rồi dựng bảng.
	_, err := serverDB.ExecContext(t.Context(),
		"CREATE DATABASE "+database+" TEMPLATE edr_integration_service OWNER integration_service_migration")
	require.NoError(t, err)
	owner, err := postgres.Open(t.Context(), dsnFor(database, "integration_service_migration"))
	require.NoError(t, err)
	require.NoError(t, integrationservice.Migrate(t.Context(), owner))
	require.NoError(t, owner.Close())
	return database
}

// newIntegration dựng Integration Service trên một database mới, khai và bật máy chủ thư giả, rồi chạy luồng gửi. Cả
// hai chạy trong tiến trình test; test giết tiến trình dùng newProcessLab.
func newIntegration(t *testing.T, setup ...integrationSetup) *integrationUnderTest {
	t.Helper()
	var o integrationSetup
	if len(setup) > 0 {
		o = setup[0]
	}
	if o.now == nil {
		o.now = time.Now
	}
	database := newIntegrationDatabase(t)
	db, err := postgres.Open(t.Context(), dsnFor(database, "integration_service_runtime"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	admin, err := postgres.Open(t.Context(), dsnFor(database, "postgres"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })

	mailbox := newMailServer(t)
	keyDir := t.TempDir()
	require.NoError(t, secretbox.Init(keyDir, "v1"))
	log := logger(t)

	sender := integrationservice.NewEmailSender(db, integrationservice.EmailSenderOptions{
		Log: log, Now: o.now, Policy: loopbackOnly{}, SecretKeyDir: keyDir, ConsoleOrigin: consoleBase,
		Metrics: prometheus.NewRegistry(), Poll: 50 * time.Millisecond, Recover: 100 * time.Millisecond,
		StopTimeout: 4 * time.Second,
	})

	dir, load := internalIdentities(t)
	listener := bufconn.Listen(1 << 20)
	server := integrationservice.NewGRPCServer(
		integrationservice.NewStore(db, audit.New(integrationservice.Name, log, prometheus.NewRegistry())),
		load(mtls.IntegrationService), integrationservice.ServerOptions{
			Log: log, SecretKeyDir: keyDir, SecretKeyVersion: "v1", Policy: loopbackOnly{},
			SyslogHostname: "edr-server", Now: o.now, ConsoleOrigin: consoleBase, EmailQueued: sender.Queued,
		})
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	dial := func(certDir, caller string) *grpc.ClientConn {
		identity, err := mtls.Load(filepath.Join(certDir, "ca.crt"), filepath.Join(certDir, "tls.crt"), filepath.Join(certDir, "tls.key"), caller)
		require.NoError(t, err)
		conn, err := grpc.NewClient("passthrough:///integration-service",
			grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
			grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.IntegrationService))))
		require.NoError(t, err)
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}

	mailbox.configure(t, dial(filepath.Join(dir, mtls.APIGateway), mtls.APIGateway))
	if o.ready != nil {
		o.ready()
	}
	ctx, cancel := context.WithCancel(context.Background()) // Không dùng t.Context(): nó bị huỷ trước Cleanup.
	var running sync.WaitGroup
	running.Go(func() { sender.Run(ctx) })
	t.Cleanup(func() { cancel(); running.Wait() })
	return &integrationUnderTest{
		delivery: integrationv1.NewEmailDeliveryServiceClient(
			dial(filepath.Join(dir, mtls.AlertManagement, mtls.ClientPairDir), mtls.AlertManagement)),
		mailbox: mailbox.Server,
		admin:   admin,
	}
}

// decodedMail trả chủ đề và thân đã giải mã của một thư.
func decodedMail(t *testing.T, data []byte) (subject, body string) {
	t.Helper()
	message, err := mail.ReadMessage(strings.NewReader(string(data)))
	require.NoError(t, err)
	subject, err = new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
	require.NoError(t, err)
	decoded, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, message.Body))
	require.NoError(t, err)
	return subject, strings.ReplaceAll(string(decoded), "\r\n", "\n")
}

// Một cảnh báo Nghiêm trọng vào Alert Management thành đúng một thư cho mỗi người nhận của
// quy tắc, với liên kết mở đúng cảnh báo đó; thêm bản tin của cùng cảnh báo không sinh thư
// nữa.
func TestCriticalAlertGoesFromIntakeToTheMailbox(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	l.rule(t, func(s *alertsv1.EmailRuleSpec) {
		onlyRules(s)
		s.Name, s.Recipients = "Kho", []string{"soc@example.test", "truc@example.test"}
	})
	is := newIntegration(t)
	l.runDelivery(t, alertmanagement.DeliveryOptions{Client: is.delivery})

	critical := func(m *alertcontract.Message) { m.Severity = alertcontract.SeverityCritical }
	l.apply(t, l.message(t, 1, critical))
	eventually(t, func() bool { return len(is.mailbox.Messages()) == 2 }, "thư tới hộp thư")
	var alertID []byte
	require.NoError(t, l.admin.QueryRowContext(t.Context(), "SELECT alert_id FROM alert WHERE source = 'rule'").Scan(&alertID))
	var recipients []string
	for _, received := range is.mailbox.Messages() {
		recipients = append(recipients, received.To...)
		subject, body := decodedMail(t, received.Data)
		require.Equal(t, "[EDR] Nghiêm trọng: Đăng nhập sai nhiều lần", subject)
		require.Contains(t, body, "Quy tắc: Kho")
		require.Contains(t, body, "Máy: KT-01")
		require.Contains(t, body, consoleBase+"/alerts/"+hex.EncodeToString(alertID)+"\n")
	}
	require.ElementsMatch(t, []string{"soc@example.test", "truc@example.test"}, recipients)

	l.apply(t, l.message(t, 1, critical))
	l.waitMatches(t, "delivery = 'delivered' AND NOT dirty", 1)
	require.Len(t, is.mailbox.Messages(), 2)
}

// waitSent chờ tới khi Integration Service đã ghi đúng want email ở trạng thái đã gửi và không còn lượt nào đang gửi.
func (is *integrationUnderTest) waitSent(t *testing.T, want int64) {
	t.Helper()
	eventually(t, func() bool {
		return is.number(t, "SELECT count(*) FROM email_item WHERE state = 'sent'") == want &&
			is.number(t, "SELECT count(*) FROM email_pair WHERE send_id IS NOT NULL") == 0
	}, fmt.Sprintf("%d email đã gửi", want))
}

// number trả kết quả một câu SQL trả đúng một số trên database của Integration Service.
func (is *integrationUnderTest) number(t *testing.T, query string) int64 {
	t.Helper()
	var n int64
	require.NoError(t, is.admin.QueryRowContext(t.Context(), query).Scan(&n))
	return n
}

// Cảnh báo Trung bình ở Kho, sau đó lan sang Kế toán, sau đó tăng lên Cao: mỗi quy tắc đúng một email, vào lúc nó khớp
// (spec Phase 5, bảng "Ca bắt buộc"). Đồng hồ của cả hai dịch vụ được tua để cửa sổ gom đóng lại sau mỗi bước.
func TestMediumAlertSpreadingThenRaisedMailsEachRuleOnce(t *testing.T) {
	t.Parallel()
	l, _ := newGroupLab(t)
	l.maintain(t)
	is := newIntegration(t, integrationSetup{now: l.clock.Now})
	rule := func(name, recipient string, edit func(*alertsv1.EmailRuleSpec)) {
		l.rule(t, func(s *alertsv1.EmailRuleSpec) {
			onlyRules(s)
			s.Name, s.Recipients = name, []string{recipient}
			edit(s)
		})
	}
	rule("Kho", "kho@example.test", inGroup(groupB))
	rule("Kế toán", "ketoan@example.test", inGroup(groupA))
	rule("Từ mức Cao", "cao@example.test", func(s *alertsv1.EmailRuleSpec) { s.MinSeverity = alertcontract.SeverityHigh })
	l.runDelivery(t, alertmanagement.DeliveryOptions{Client: is.delivery})

	// arrive ghi một lần xảy ra của cùng cảnh báo trên Máy machine thuộc nhóm group, ở mức severity.
	arrive := func(machine int, group uuid.UUID, severity int) {
		l.apply(t, l.message(t, 1, func(m *alertcontract.Message) {
			m.Severity = severity
			from(machine, group)(m)
		}))
		l.maintain(t)
	}
	// closeWindow chờ Integration Service nhận mục mới rồi tua qua cửa sổ gom 1 phút, và đòi đúng một thư mới tới đúng
	// người nhận, mang đúng mức.
	mails := 0
	closeWindow := func(recipient, severity string) {
		t.Helper()
		eventually(t, func() bool {
			return is.number(t, "SELECT count(*) FROM email_item WHERE state = 'pending'") == 1
		}, "mục của quy tắc vừa khớp đang chờ cửa sổ gom")
		require.Len(t, is.mailbox.Messages(), mails, "chưa hết cửa sổ gom thì chưa gửi")
		l.clock.Advance(2 * time.Minute)
		mails++
		is.waitSent(t, int64(mails))
		require.Len(t, is.mailbox.Messages(), mails)
		last := is.mailbox.Messages()[mails-1]
		require.Equal(t, []string{recipient}, last.To)
		subject, _ := decodedMail(t, last.Data)
		require.Contains(t, subject, severity)
	}

	arrive(2, groupB, alertcontract.SeverityMedium)
	closeWindow("kho@example.test", "Trung bình")

	l.clock.Advance(10 * time.Minute)
	arrive(3, groupA, alertcontract.SeverityMedium)
	closeWindow("ketoan@example.test", "Trung bình")

	l.clock.Advance(10 * time.Minute)
	arrive(4, groupA, alertcontract.SeverityHigh)
	closeWindow("cao@example.test", "Cao")

	// Thêm lần xảy ra ở cả hai nhóm, mức Cao: hai quy tắc theo nhóm không gửi lần nữa vì cảnh báo tăng mức.
	arrive(3, groupA, alertcontract.SeverityHigh)
	arrive(2, groupB, alertcontract.SeverityHigh)
	eventually(t, func() bool { return l.matches(t, "delivery <> 'delivered' OR dirty") == 0 }, "mọi đổi mức đã giao")
	l.clock.Advance(time.Hour)
	is.waitSent(t, 3)
	require.Zero(t, is.number(t, "SELECT count(*) FROM email_item WHERE state <> 'sent'"), "không mục nào chờ thêm")
	require.Len(t, is.mailbox.Messages(), 3)
}

// Khôi phục PostgreSQL của Alert Management về ba ngày trước (spec Phase 5, bảng "Ca bắt buộc"; 06.19 mục 21.2): vị trí
// đọc lùi theo nên bản tin được đọc lại, và không thư nào cho bản tin tạo quá 24 giờ. Đồng hồ của cả hai dịch vụ bắt đầu
// ở ba ngày trước rồi được tua dần tới "bây giờ".
func TestRestoringAlertManagementThreeDaysBackMailsNothingOld(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	l.createTopic(t, 1)
	is := newIntegration(t, integrationSetup{now: l.clock.Now, ready: func() { l.clock.Advance(-72 * time.Hour) }})
	l.rule(t, func(s *alertsv1.EmailRuleSpec) {
		onlyRules(s)
		s.Recipients = []string{"soc@example.test"}
	})
	// publish đưa lên topic một lần xảy ra của cảnh báo thứ n, mức Nghiêm trọng, tạo ở giờ hiện tại của test.
	publish := func(n int) {
		l.send(t, newRecord(t, n, func(m *alertcontract.Message) {
			m.CreatedAt, m.Severity = l.clock.Now(), alertcontract.SeverityCritical
		}))
	}
	// start chạy vòng đọc và vòng giao như một lần bật Alert Management, trả hàm tắt.
	start := func() (stop func()) {
		c := l.startConsumer(t, nil)
		stopDelivery := l.runDelivery(t, alertmanagement.DeliveryOptions{Client: is.delivery})
		return func() { c.stop(); stopDelivery() }
	}

	stop := start()
	publish(1) // 72 giờ trước.
	is.waitSent(t, 1)
	backup := l.dump(t)

	l.clock.Advance(24 * time.Hour)
	publish(2) // 48 giờ trước: đã gửi email trước khi khôi phục.
	is.waitSent(t, 2)
	stop()

	l.clock.Advance(18 * time.Hour)
	publish(3) // 30 giờ trước: chưa ai đọc.
	publish(1) // 30 giờ trước: thêm một lần của cảnh báo đã có trong bản sao lưu.
	l.clock.Advance(29 * time.Hour)
	publish(4) // 1 giờ trước: chưa ai đọc, còn mới.
	l.clock.Advance(time.Hour)

	l.restore(t, backup)
	require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM alert"), "kho đã lùi về ba ngày trước")
	require.Len(t, is.mailbox.Messages(), 2)
	start()
	l.waitForPosition(t, 5)
	eventually(t, func() bool { return l.matches(t, "delivery <> 'delivered' OR dirty") == 0 }, "mọi dòng khớp đã giao")
	is.waitSent(t, 3)

	require.EqualValues(t, 4, l.number(t, "SELECT count(*) FROM alert"), "không mất cảnh báo nào")
	require.ElementsMatch(t, []string{alertHex(1), alertHex(2), alertHex(4)}, mailedAlerts(t, is.mailbox),
		"chỉ cảnh báo 4 có thư mới, và không cảnh báo nào được gửi hai lần")
	require.EqualValues(t, 1, is.number(t, "SELECT count(*) FROM email_item WHERE state = 'too_old'"),
		"cảnh báo 3 chỉ ghi lịch sử bỏ vì quá cũ")
	require.Zero(t, is.number(t, "SELECT count(*) FROM email_item WHERE state = 'pending'"))
}

// Thư của cảnh báo IoC không mang địa chỉ IP, tài khoản, đường dẫn hay mã băm, dù chúng nằm trong tiêu đề, mô tả, giá
// trị thực thể và cả tên luật của cảnh báo (Q9; spec Phase 5, bảng "Ca bắt buộc"). Kiểm cả thư thô lẫn thư đã giải mã.
func TestIoCAlertMailCarriesNoSensitiveValue(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	l.rule(t, func(s *alertsv1.EmailRuleSpec) {
		s.Sources, s.Recipients = []string{"ioc"}, []string{"soc@example.test"}
	})
	is := newIntegration(t)
	l.runDelivery(t, alertmanagement.DeliveryOptions{Client: is.delivery})

	sha := strings.Repeat("ab12", 16)
	secrets := []string{"203.0.113.9", "2001:db8::7", sha, `CORP\an`, "an@corp.test", `C:\Users\an`, "/home/an", "bad.ps1"}
	// ioc dựng cảnh báo IoC mức Nghiêm trọng mang mọi giá trị nhạy cảm; analytic là tên luật, rỗng thì không có.
	ioc := func(analytic string) func(*alertcontract.Message) {
		return func(m *alertcontract.Message) {
			m.Source, m.Severity = alertcontract.SourceIoC, alertcontract.SeverityCritical
			m.Title = "Khớp IoC " + sha + " từ 203.0.113.9"
			m.AnalyticName = analytic
			m.Description = `CORP\an (an@corp.test) chạy C:\Users\an\bad.ps1 và /home/an/x/bad.ps1, nối 2001:db8::7`
			m.EntityFields, m.EntityValue = []string{"file.hashes.value"}, `["`+sha+`"]`
		}
	}
	l.apply(t, l.message(t, 1, ioc("")))
	is.waitSent(t, 1)
	l.apply(t, l.message(t, 2, ioc("Tệp độc "+sha+" tại 203.0.113.9")))
	is.waitSent(t, 2)

	var subjects []string
	for _, received := range is.mailbox.Messages() {
		subject, body := decodedMail(t, received.Data)
		subjects = append(subjects, subject)
		for _, secret := range secrets {
			require.NotContains(t, subject, secret)
			require.NotContains(t, body, secret)
			require.NotContains(t, string(received.Data), secret)
		}
	}
	require.Equal(t, []string{
		"[EDR] Nghiêm trọng: Đối chiếu IoC", // Không có tên luật thì không lấy tiêu đề, vì tiêu đề nêu giá trị IoC.
		"[EDR] Nghiêm trọng: Tệp độc [đã ẩn] tại [đã ẩn]",
	}, subjects)
}
