package alertmanagement_test

// Alert Management và Integration Service chết ở từng bước của đường email (06.22 mục 22.4, dòng 0 tới 4), và
// Integration Service dừng hẳn trong khi Alert Management vẫn nhận cảnh báo. Hai dịch vụ chạy ở tiến trình riêng để
// giết được như kill -9: không defer nào chạy, kết nối PostgreSQL và chỗ trong group Redpanda bị bỏ lại như khi máy
// chết.
//
// Các dòng 5 tới 9 (chết giữa một lượt gửi) nằm ở test/integration/integrationservice/email_process_test.go.

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/alertmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/email/smtptest"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
	"github.com/duongbui234/edr-server-go/internal/platform/secretbox"
)

// processEnv mang cấu hình của một tiến trình dịch vụ, dạng JSON của processConfig. TestMain thấy biến này thì chạy dịch
// vụ thay cho test.
const processEnv = "EDR_TEST_PROCESS"

// processConfig là những gì một tiến trình dịch vụ cần từ test cha.
type processConfig struct {
	Service string // mtls.AlertManagement hoặc mtls.IntegrationService: dịch vụ cần chạy.
	DSN     string // Database của dịch vụ, bằng role runtime.
	CertDir string // Thư mục chứng chỉ nội bộ mà test cha đã cấp; hai tiến trình dùng chung một CA.

	// Của Alert Management.
	Brokers []string      // Redpanda của gói test.
	Topic   string        // Topic riêng của test.
	Group   string        // Consumer group riêng của test.
	Peer    string        // Địa chỉ gRPC của Integration Service.
	Settle  time.Duration // Chờ sau khi giành khoá giao; rất dài thì tiến trình nhận cảnh báo mà không giao.

	// Của Integration Service.
	Listen string        // Địa chỉ gRPC nghe.
	KeyDir string        // Khoá mở mật khẩu SMTP.
	Ahead  time.Duration // Cộng vào giờ thật, cho tiến trình thấy cửa sổ gom đã đóng.
}

// runProcess chạy một dịch vụ cho tới khi bị giết. Trả mã thoát 1 khi không chạy được.
func runProcess(config string) int {
	var c processConfig
	if err := json.Unmarshal([]byte(config), &c); err != nil {
		fmt.Fprintln(os.Stderr, "đọc cấu hình tiến trình dịch vụ:", err)
		return 1
	}
	// Vào đầu ra của test cha, chỉ in khi test hỏng.
	log := slog.New(slog.NewTextHandler(os.Stderr, nil)).With("process", c.Service)
	run := map[string]func(context.Context, *slog.Logger, processConfig) error{
		mtls.AlertManagement:    runAlertManagementProcess,
		mtls.IntegrationService: runIntegrationProcess,
	}[c.Service]
	if run == nil {
		log.Error("không biết dịch vụ")
		return 1
	}
	if err := run(context.Background(), log, c); err != nil {
		log.Error("tiến trình dịch vụ dừng", "err", err)
		return 1
	}
	return 0
}

// runAlertManagementProcess chạy vòng đọc topic alert và vòng giao email, ghép từ đúng các hàm dựng mà
// alertmanagement.Run dùng. Không gọi Run vì nó đọc topic cố định, mà mỗi test cần topic riêng.
func runAlertManagementProcess(ctx context.Context, log *slog.Logger, c processConfig) error {
	db, err := postgres.Open(ctx, c.DSN)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	registry := prometheus.NewRegistry() // Không ai đọc.
	store := alertmanagement.NewStore(db, audit.New(alertmanagement.Name, log, registry),
		alertmanagement.WithLogger(log), alertmanagement.WithMetrics(registry))
	pair := filepath.Join(c.CertDir, mtls.AlertManagement, mtls.ClientPairDir) // Cặp khoá gọi đi của dịch vụ.
	caller, err := mtls.Load(filepath.Join(pair, "ca.crt"), filepath.Join(pair, "tls.crt"), filepath.Join(pair, "tls.key"),
		mtls.AlertManagement)
	if err != nil {
		return err
	}
	conn, err := caller.Dial(c.Peer, mtls.IntegrationService)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	consumer, err := alertmanagement.NewConsumer(store, alertmanagement.ConsumerOptions{
		Brokers: c.Brokers, Topic: c.Topic, Group: c.Group, Now: time.Now, Log: log, Metrics: registry,
		// Tiến trình bị giết còn tên trong group tới khi hết hạn phiên, nên tiến trình sau chờ chừng đó mới được đọc.
		// 6 giây là mức thấp nhất broker nhận; mặc định 45 giây chỉ làm test chậm.
		Kafka: []kgo.Opt{kgo.SessionTimeout(6 * time.Second), kgo.HeartbeatInterval(100 * time.Millisecond)},
	})
	if err != nil {
		return err
	}
	delivery := alertmanagement.NewDelivery(store, alertmanagement.DeliveryOptions{
		Client: integrationv1.NewEmailDeliveryServiceClient(conn), Log: log, Settle: c.Settle, Tick: 50 * time.Millisecond,
	})
	go delivery.Run(ctx)
	consumer.Run(ctx)
	return nil
}

// runIntegrationProcess chạy cổng gRPC và luồng gửi email của Integration Service.
func runIntegrationProcess(ctx context.Context, log *slog.Logger, c processConfig) error {
	db, err := postgres.Open(ctx, c.DSN)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	dir := filepath.Join(c.CertDir, mtls.IntegrationService)
	identity, err := mtls.Load(filepath.Join(dir, "ca.crt"), filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"),
		mtls.IntegrationService)
	if err != nil {
		return err
	}
	now := func() time.Time { return time.Now().Add(c.Ahead) }
	sender := integrationservice.NewEmailSender(db, integrationservice.EmailSenderOptions{
		Log: log, Now: now,
		Policy:        loopbackOnly{},           // Máy chủ thư giả đứng trên loopback.
		SecretKeyDir:  c.KeyDir,                 // Khoá mở mật khẩu SMTP.
		ConsoleOrigin: consoleBase,              // Gốc liên kết trong thư.
		Metrics:       prometheus.NewRegistry(), // Không ai đọc.
		Poll:          50 * time.Millisecond,    // Hỏi việc dày.
		Sweep:         100 * time.Millisecond,   // Quét hạn dày.
		Recover:       100 * time.Millisecond,   // Giành khoá và nhả lượt bỏ dở dày.
	})
	go sender.Run(ctx)
	listener, err := net.Listen("tcp", c.Listen)
	if err != nil {
		return err
	}
	return integrationservice.NewGRPCServer(
		integrationservice.NewStore(db, audit.New(integrationservice.Name, log, prometheus.NewRegistry())), identity,
		integrationservice.ServerOptions{
			Log: log, SecretKeyDir: c.KeyDir, SecretKeyVersion: "v1", Policy: loopbackOnly{},
			SyslogHostname: "edr-server", Now: now, ConsoleOrigin: consoleBase, EmailQueued: sender.Queued,
		}).Serve(listener)
}

// processLab là mailLab cộng phần bền của một Integration Service (database, khoá, máy chủ thư đã khai) và chứng chỉ
// chung cho hai tiến trình. Kho và quy tắc của Alert Management do mailLab dựng; tiến trình dùng cùng database.
type processLab struct {
	*mailLab
	certDir  string     // Chứng chỉ nội bộ của hai dịch vụ.
	peer     string     // Địa chỉ Integration Service, giữ nguyên qua mọi lần chạy lại.
	database string     // Database của Integration Service.
	admin    *sql.DB    // Superuser trên database đó.
	keyDir   string     // Khoá mã hoá bí mật của Integration Service.
	mailbox  mailServer // Máy chủ thư giả, sống suốt test.
}

// newProcessLab dựng processLab với một quy tắc gửi mọi cảnh báo từ luật tới soc@example.test, và máy chủ thư đã khai.
// Chưa tiến trình nào chạy.
func newProcessLab(t *testing.T) *processLab {
	t.Helper()
	p := &processLab{
		mailLab: newMailLab(t), peer: freeAddress(t), database: newIntegrationDatabase(t),
		keyDir: t.TempDir(), mailbox: newMailServer(t),
	}
	p.createTopic(t, 1)
	p.rule(t, func(s *alertsv1.EmailRuleSpec) {
		onlyRules(s) // Cảnh báo hệ thống do việc giết sinh ra không chen vào số thư.
		s.Recipients = []string{"soc@example.test"}
	})
	admin, err := postgres.Open(t.Context(), dsnFor(p.database, "postgres"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })
	p.admin = admin
	require.NoError(t, secretbox.Init(p.keyDir, "v1"))
	p.certDir, _ = internalIdentities(t)

	// Khai máy chủ thư qua một tiến trình Integration Service, bằng danh tính API Gateway như khi chạy thật.
	stop := p.startIntegration(t, 0)
	gateway := filepath.Join(p.certDir, mtls.APIGateway)
	caller, err := mtls.Load(filepath.Join(gateway, "ca.crt"), filepath.Join(gateway, "tls.crt"),
		filepath.Join(gateway, "tls.key"), mtls.APIGateway)
	require.NoError(t, err)
	conn, err := caller.Dial(p.peer, mtls.IntegrationService)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	p.mailbox.configure(t, conn)
	stop()
	return p
}

// startProcess chạy một dịch vụ ở tiến trình riêng và trả hàm giết nó. Test xong thì tự giết.
func startProcess(t *testing.T, c processConfig) (kill func()) {
	t.Helper()
	config, err := json.Marshal(c)
	require.NoError(t, err)
	command := exec.Command(os.Args[0])                               // #nosec G204 -- chính tệp test đang chạy.
	command.Env = append(os.Environ(), processEnv+"="+string(config)) // Biến này làm TestMain chạy dịch vụ.
	command.Stdout, command.Stderr = t.Output(), t.Output()           // Chỉ in khi test hỏng.
	require.NoError(t, command.Start())
	kill = sync.OnceFunc(func() {
		_ = command.Process.Kill() // SIGKILL: không defer nào chạy, không đóng sạch.
		_ = command.Wait()
	})
	t.Cleanup(kill)
	return kill
}

// startAlertManagement chạy tiến trình Alert Management. settle rất dài thì nó chỉ nhận cảnh báo, không giao.
func (p *processLab) startAlertManagement(t *testing.T, settle time.Duration) (kill func()) {
	t.Helper()
	return startProcess(t, processConfig{
		Service: mtls.AlertManagement, DSN: dsnFor(p.lab.database, "alert_management_runtime"), CertDir: p.certDir,
		Brokers: brokers, Topic: p.topic, Group: p.group, Peer: p.peer, Settle: settle,
	})
}

// startIntegration chạy tiến trình Integration Service và chờ cổng gRPC của nó mở.
func (p *processLab) startIntegration(t *testing.T, ahead time.Duration) (kill func()) {
	t.Helper()
	kill = startProcess(t, processConfig{
		Service: mtls.IntegrationService, DSN: dsnFor(p.database, "integration_service_runtime"), CertDir: p.certDir,
		Listen: p.peer, KeyDir: p.keyDir, Ahead: ahead,
	})
	eventually(t, func() bool {
		conn, err := net.DialTimeout("tcp", p.peer, 100*time.Millisecond)
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	}, "Integration Service mở cổng")
	return kill
}

// Settle của tiến trình giao bình thường và của tiến trình không bao giờ giao.
const (
	settleSoon  = 10 * time.Millisecond
	settleNever = time.Hour
)

// publish đưa lên topic một bản tin tạo lúc này của cảnh báo thứ n ở mức severity.
func (p *processLab) publish(t *testing.T, n, severity int) {
	t.Helper()
	p.send(t, newRecord(t, n, func(m *alertcontract.Message) {
		m.CreatedAt = time.Now() // Tiến trình dùng giờ thật: bản tin không được quá 24 giờ.
		m.Severity = severity
	}))
}

// sender trả kết quả một câu SQL trả đúng một số trên database của Integration Service.
func (p *processLab) sender(t *testing.T, query string) int64 {
	t.Helper()
	var n int64
	require.NoError(t, p.admin.QueryRowContext(t.Context(), query).Scan(&n))
	return n
}

// waitSettled chờ tới khi đủ số thư và không còn việc email nào ở cả hai kho: lúc đó không thư nào còn có thể tới thêm.
// Sau đó đòi đúng mỗi cảnh báo trong alerts được gửi một lần và không cảnh báo nào khác.
func (p *processLab) waitSettled(t *testing.T, alerts ...int) {
	t.Helper()
	eventually(t, func() bool {
		return len(mailedAlerts(t, p.mailbox.Server)) >= len(alerts) &&
			p.number(t, "SELECT count(*) FROM email_match WHERE delivery <> 'delivered' OR dirty") == 0 &&
			p.sender(t, "SELECT count(*) FROM email_item WHERE state = 'pending'") == 0 &&
			p.sender(t, "SELECT count(*) FROM email_pair WHERE send_id IS NOT NULL") == 0
	}, "mọi email đã gửi xong")
	var want []string
	for _, n := range alerts {
		want = append(want, alertHex(n))
	}
	require.ElementsMatch(t, want, mailedAlerts(t, p.mailbox.Server), "mỗi cảnh báo đúng một thư")
}

// alertHex trả ID của cảnh báo thứ n như Web Console viết trong địa chỉ.
func alertHex(n int) string {
	id := alertID(n)
	return hex.EncodeToString(id[:])
}

// alertLink bắt ID cảnh báo trong liên kết của thư.
var alertLink = regexp.MustCompile(regexp.QuoteMeta(consoleBase+"/alerts/") + "([0-9a-f]{64})")

// mailedAlerts trả ID của mọi cảnh báo mà các thư đã nhận trỏ tới, mỗi liên kết một phần tử.
func mailedAlerts(t *testing.T, mailbox *smtptest.Server) []string {
	t.Helper()
	var ids []string
	for _, received := range mailbox.Messages() {
		_, body := decodedMail(t, received.Data)
		for _, match := range alertLink.FindAllStringSubmatch(body, -1) {
			ids = append(ids, match[1])
		}
	}
	return ids
}

// pauseFirst làm câu ghi đầu tiên khớp event và condition đứng trong pg_sleep, để test giết tiến trình đúng lúc đó. Chỉ
// câu đầu: sequence không lùi khi giao dịch bị huỷ, nên tiến trình chạy lại không đứng nữa.
//
// Tham số:
//   - db:        superuser trên database cần cài.
//   - role:      role của dịch vụ, cần quyền dùng sequence.
//   - event:     ví dụ "INSERT ON alert".
//   - condition: biểu thức của WHEN, rỗng thì mọi dòng.
func pauseFirst(t *testing.T, db *sql.DB, role, event, condition string) {
	t.Helper()
	if condition != "" {
		condition = "WHEN (" + condition + ")"
	}
	installPause(t, db, role, "CREATE TRIGGER process_test_pause BEFORE "+event+" FOR EACH ROW "+condition)
}

// pauseFirstCommit làm lệnh COMMIT của giao dịch đầu tiên đã thêm dòng vào table đứng trong pg_sleep: trigger hoãn
// chỉ chạy lúc commit. Dùng khi phải biết mọi dòng của giao dịch đó cùng chưa commit; phần nào đã được commit riêng
// trước đó thì còn lại sau khi giết. Cũng không chịu hạn 2 giây của bước xét quy tắc như khi dừng ngay ở câu ghi.
//
// Tham số:
//   - db, role: như pauseFirst.
//   - table:    bảng mà giao dịch cần dừng đã ghi vào.
func pauseFirstCommit(t *testing.T, db *sql.DB, role, table string) {
	t.Helper()
	installPause(t, db, role, "CREATE CONSTRAINT TRIGGER process_test_pause AFTER INSERT ON "+table+
		" DEFERRABLE INITIALLY DEFERRED FOR EACH ROW")
}

// installPause tạo hàm ngủ một lần và trigger gọi nó.
//
// Tham số:
//   - db, role: như pauseFirst.
//   - trigger:  câu CREATE TRIGGER, trừ phần EXECUTE FUNCTION.
func installPause(t *testing.T, db *sql.DB, role, trigger string) {
	t.Helper()
	for _, statement := range []string{
		"CREATE SEQUENCE process_test_pauses",
		"GRANT USAGE ON SEQUENCE process_test_pauses TO " + role,
		`CREATE FUNCTION process_test_pause() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF nextval('process_test_pauses') = 1 THEN PERFORM pg_sleep(60); END IF;
			RETURN NEW;
		END $$`,
		trigger + " EXECUTE FUNCTION process_test_pause()",
	} {
		_, err := db.ExecContext(t.Context(), statement)
		require.NoError(t, err)
	}
}

// killPaused chờ tới khi một câu ghi đứng trong pg_sleep, giết tiến trình, rồi cắt luôn phiên PostgreSQL còn đang ngủ.
// PostgreSQL không tự biết bên gọi đã chết khi đang chạy một câu, nên không cắt thì câu đó chạy tiếp sau khi ngủ xong.
func killPaused(t *testing.T, db *sql.DB, kill func()) {
	t.Helper()
	const sleeping = "FROM pg_stat_activity WHERE datname = current_database() AND wait_event = 'PgSleep'"
	count := func() (n int) {
		require.NoError(t, db.QueryRowContext(t.Context(), "SELECT count(*) "+sleeping).Scan(&n))
		return n
	}
	eventually(t, func() bool { return count() == 1 }, "câu ghi đứng đúng chỗ cần giết")
	kill()
	_, err := db.ExecContext(t.Context(), "SELECT pg_terminate_backend(pid) "+sleeping)
	require.NoError(t, err)
	eventually(t, func() bool { return count() == 0 }, "phiên bị cắt đã thoát")
}

// Giết Alert Management hay Integration Service ở từng bước trước lượt gửi rồi chạy lại: mỗi cảnh báo đúng một thư
// (06.22 mục 22.4, dòng 0 tới 4). Mỗi ca kiểm cả hai kho ngay sau khi giết, để chắc đã giết đúng bước.
func TestKilledBetweenStepsLosesNothing(t *testing.T) {
	t.Parallel()
	for name, run := range map[string]func(*testing.T, *processLab){
		"0: Alert Management, trước khi commit giao dịch nhận": func(t *testing.T, p *processLab) {
			// Dừng ở COMMIT của giao dịch đã ghi email_match: cảnh báo mà được commit riêng trước đó thì còn lại.
			pauseFirstCommit(t, p.lab.admin, "alert_management_runtime", "email_match")
			p.startIntegration(t, 0)
			kill := p.startAlertManagement(t, settleSoon)
			p.publish(t, 1, alertcontract.SeverityCritical)
			killPaused(t, p.lab.admin, kill)
			require.Zero(t, p.number(t, "SELECT (SELECT count(*) FROM alert) + (SELECT count(*) FROM email_match)"))

			p.startAlertManagement(t, settleSoon)
			p.waitSettled(t, 1)
		},
		"1: Alert Management, sau commit, trước khi giao": func(t *testing.T, p *processLab) {
			p.startIntegration(t, 0)
			kill := p.startAlertManagement(t, settleNever)
			p.publish(t, 1, alertcontract.SeverityCritical)
			eventually(t, func() bool { return p.matches(t, "delivery = 'pending'") == 1 }, "cảnh báo đã vào hàng chờ")
			kill()
			require.Zero(t, p.sender(t, "SELECT count(*) FROM email_item"))

			p.startAlertManagement(t, settleSoon)
			p.waitSettled(t, 1)
		},
		"2: Integration Service, trước khi commit DeliverEmailMatches": func(t *testing.T, p *processLab) {
			pauseFirst(t, p.admin, "integration_service_runtime", "INSERT ON email_item", "")
			kill := p.startIntegration(t, 0)
			p.startAlertManagement(t, settleSoon)
			p.publish(t, 1, alertcontract.SeverityCritical)
			killPaused(t, p.admin, kill)
			require.Zero(t, p.sender(t, "SELECT count(*) FROM email_item"))
			require.EqualValues(t, 1, p.matches(t, "delivery = 'pending'"), "bên quy tắc còn giữ")

			p.startIntegration(t, 0)
			p.waitSettled(t, 1)
		},
		"3: Integration Service đã commit, Alert Management chết trước mark_delivered": func(t *testing.T, p *processLab) {
			pauseFirst(t, p.lab.admin, "alert_management_runtime", "UPDATE ON email_match", "NEW.delivery = 'delivered'")
			p.startIntegration(t, 0)
			kill := p.startAlertManagement(t, settleSoon)
			p.publish(t, 1, alertcontract.SeverityCritical)
			killPaused(t, p.lab.admin, kill)
			require.EqualValues(t, 1, p.matches(t, "delivery = 'pending'"), "chưa đánh dấu đã giao")
			require.EqualValues(t, 1, p.sender(t, "SELECT count(*) FROM email_item"), "bên gửi đã có")

			p.startAlertManagement(t, settleSoon)
			p.waitSettled(t, 1)
		},
		"4: cả hai chết khi mục đang đợi hết cửa sổ gom": func(t *testing.T, p *processLab) {
			killSender := p.startIntegration(t, 0)
			kill := p.startAlertManagement(t, settleSoon)
			p.publish(t, 1, alertcontract.SeverityHigh) // Mức Cao đi theo cửa sổ gom; Nghiêm trọng thì đi ngay.
			p.publish(t, 2, alertcontract.SeverityHigh)
			eventually(t, func() bool {
				return p.sender(t, "SELECT count(*) FROM email_item WHERE state = 'pending'") == 2 &&
					p.matches(t, "delivery = 'delivered'") == 2
			}, "hai mục đang chờ cửa sổ gom")
			kill()
			killSender()
			require.Empty(t, p.mailbox.Messages())

			p.startIntegration(t, 2*time.Minute) // Cửa sổ 1 phút của quy tắc đã đóng.
			p.startAlertManagement(t, settleSoon)
			p.waitSettled(t, 1, 2)
			require.Len(t, p.mailbox.Messages(), 1, "hai cảnh báo gom vào một thư")
		},
		"4: cảnh báo tăng mức Nghiêm trọng lúc Alert Management đang chết": func(t *testing.T, p *processLab) {
			p.startIntegration(t, 0)
			kill := p.startAlertManagement(t, settleSoon)
			p.publish(t, 1, alertcontract.SeverityHigh)
			eventually(t, func() bool { return p.matches(t, "delivery = 'delivered'") == 1 }, "đã giao, đang chờ gom")
			kill()
			require.Empty(t, p.mailbox.Messages())
			p.publish(t, 1, alertcontract.SeverityCritical) // Nằm trên topic tới khi Alert Management chạy lại.

			p.startAlertManagement(t, settleSoon)
			p.waitSettled(t, 1)
			subject, _ := decodedMail(t, p.mailbox.Messages()[0].Data)
			require.Contains(t, subject, "Nghiêm trọng", "đi ngay khi tăng mức, không chờ hết cửa sổ gom")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run(t, newProcessLab(t))
		})
	}
}

// Integration Service dừng hẳn trong khi Alert Management vẫn chạy: cảnh báo vẫn được nhận và lưu, email nằm chờ; bật
// lại thì mỗi cảnh báo đúng một thư (ticket 13).
func TestIntegrationServiceStoppedWhileAlertsArrive(t *testing.T) {
	t.Parallel()
	p := newProcessLab(t)
	kill := p.startIntegration(t, 0)
	p.startAlertManagement(t, settleSoon)
	p.publish(t, 1, alertcontract.SeverityCritical)
	p.waitSettled(t, 1)
	kill()

	for n := 2; n <= 4; n++ {
		p.publish(t, n, alertcontract.SeverityCritical)
	}
	p.publish(t, 1, alertcontract.SeverityCritical) // Thêm một lần xảy ra của cảnh báo đã gửi.
	eventually(t, func() bool {
		return p.number(t, "SELECT count(*) FROM alert") == 4 && p.position(t) == 5 &&
			p.number(t, "SELECT count(*) FROM email_link WHERE peer = 'integration-service' AND failing_since IS NOT NULL") == 1
	}, "Alert Management vẫn nhận, và thấy đường giao hỏng")
	require.EqualValues(t, 3, p.matches(t, "delivery = 'pending'"))
	require.Len(t, p.mailbox.Messages(), 1)

	p.startIntegration(t, 0)
	p.waitSettled(t, 1, 2, 3, 4)
}
