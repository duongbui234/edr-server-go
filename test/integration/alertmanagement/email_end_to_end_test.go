package alertmanagement_test

// Cả đường của một email (06.19 mục 21, 06.22 mục 22): cảnh báo vào Alert Management, khớp
// quy tắc, vòng giao đưa sang Integration Service thật qua mTLS, luồng gửi của nó đưa thư tới
// một máy chủ SMTP do test điều khiển.

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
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
}

// consoleBase là địa chỉ Web Console ghi trong thư.
const consoleBase = "https://console.test"

// newIntegration dựng Integration Service trên một database mới của cùng PostgreSQL, khai và
// bật máy chủ thư giả, rồi chạy luồng gửi.
func newIntegration(t *testing.T) *integrationUnderTest {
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
	db, err := postgres.Open(t.Context(), dsnFor(database, "integration_service_runtime"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	ca := tlstest.NewCA(t, "Lab Org CA")
	mailbox := smtptest.New(t, smtptest.Config{TLS: tlsConfig(ca.Issue(t, "mail", []string{"localhost"}))})
	keyDir := t.TempDir()
	require.NoError(t, secretbox.Init(keyDir, "v1"))
	log := logger(t)

	sender := integrationservice.NewEmailSender(db, integrationservice.EmailSenderOptions{
		Log: log, Now: time.Now, Policy: loopbackOnly{}, SecretKeyDir: keyDir, ConsoleOrigin: consoleBase,
		Metrics: prometheus.NewRegistry(), Poll: 50 * time.Millisecond, Recover: 100 * time.Millisecond,
		StopTimeout: 4 * time.Second,
	})
	ctx, cancel := context.WithCancel(context.Background()) // Không dùng t.Context(): nó bị huỷ trước Cleanup.
	var running sync.WaitGroup
	running.Go(func() { sender.Run(ctx) })
	t.Cleanup(func() { cancel(); running.Wait() })

	dir, load := internalIdentities(t)
	listener := bufconn.Listen(1 << 20)
	server := integrationservice.NewGRPCServer(
		integrationservice.NewStore(db, audit.New(integrationservice.Name, log, prometheus.NewRegistry())),
		load(mtls.IntegrationService), integrationservice.ServerOptions{
			Log: log, SecretKeyDir: keyDir, SecretKeyVersion: "v1", Policy: loopbackOnly{},
			SyslogHostname: "edr-server", Now: time.Now, ConsoleOrigin: consoleBase, EmailQueued: sender.Queued,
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

	caPEM := string(ca.PEM)
	admin := integrationv1.NewEmailAdminServiceClient(dial(filepath.Join(dir, mtls.APIGateway), mtls.APIGateway))
	_, err = admin.SaveSmtpConfig(t.Context(), &integrationv1.SaveSmtpConfigRequest{
		Actor: adminActor(), Host: "localhost", Port: uint32(mailbox.Port),
		TlsMode: integrationv1.SmtpTlsMode_SMTP_TLS_MODE_STARTTLS, CaPem: &caPEM, FromAddress: "edr-server@example.test",
		Enabled: true,
	})
	require.NoError(t, err)
	return &integrationUnderTest{
		delivery: integrationv1.NewEmailDeliveryServiceClient(
			dial(filepath.Join(dir, mtls.AlertManagement, mtls.ClientPairDir), mtls.AlertManagement)),
		mailbox: mailbox,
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
