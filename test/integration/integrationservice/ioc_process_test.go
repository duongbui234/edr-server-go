package integrationservice_test

// Integration Service chết giữa một lượt kéo nguồn IoC (ca bắt buộc của spec Phase 5; thứ tự "bản chép → giao → mốc"
// ở 06.22 mục 39). Vòng kéo chạy ở tiến trình riêng để giết được như kill -9; Detection engine và server TAXII giả ở
// lại tiến trình test.

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// iocPullerEnv mang cấu hình của tiến trình kéo, dạng JSON của iocPuller.
const iocPullerEnv = "EDR_TEST_IOC_PULLER"

// iocPuller là những gì tiến trình kéo cần từ test cha.
type iocPuller struct {
	DSN       string // Database Integration Service của test, bằng role runtime.
	KeyDir    string // Thư mục khoá, để mở bí mật đăng nhập của nguồn.
	Certs     string // Thư mục CA nội bộ của test, có cặp chứng chỉ gọi đi của Integration Service.
	Detection string // Địa chỉ cổng gRPC của Detection engine, đang nghe trong tiến trình test.
}

// runIocPuller chạy vòng kéo nguồn IoC cho tới khi bị giết. config là JSON của iocPuller. Trả mã thoát 1 khi không
// khởi động được.
func runIocPuller(config string) int {
	var c iocPuller
	if err := json.Unmarshal([]byte(config), &c); err != nil {
		fmt.Fprintln(os.Stderr, "đọc cấu hình tiến trình kéo:", err)
		return 1
	}
	db, err := postgres.Open(context.Background(), c.DSN)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mở database của tiến trình kéo:", err)
		return 1
	}
	defer func() { _ = db.Close() }()
	// Cặp gọi đi của Integration Service, như tiến trình thật nạp khi khởi động.
	pair := filepath.Join(c.Certs, mtls.IntegrationService, mtls.ClientPairDir)
	identity, err := mtls.Load(filepath.Join(pair, "ca.crt"), filepath.Join(pair, "tls.crt"), filepath.Join(pair, "tls.key"), mtls.IntegrationService)
	if err != nil {
		fmt.Fprintln(os.Stderr, "nạp danh tính của tiến trình kéo:", err)
		return 1
	}
	conn, err := identity.Dial(c.Detection, mtls.DetectionEngine)
	if err != nil {
		fmt.Fprintln(os.Stderr, "tạo kết nối tới Detection engine:", err)
		return 1
	}
	defer func() { _ = conn.Close() }()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil)) // Vào đầu ra của test cha.
	store := integrationservice.NewStore(db, audit.New(integrationservice.Name, log, prometheus.NewRegistry()))
	integrationservice.NewIocLoop(store, integrationservice.IocLoopOptions{
		Log:          log,
		SecretKeyDir: c.KeyDir,
		Policy:       allowLoopback{},                            // Server TAXII giả đứng trên loopback.
		Detection:    dev1.NewDetectionEngineServiceClient(conn), // Thiếu thì kéo được mà không giao được.
		Location:     time.UTC,                                   // Múi giờ của lượt kéo đêm.
		Now:          time.Now,
		Tick:         50 * time.Millisecond, // Test không chờ nhịp 5 giây.
	}).Run(context.Background())
	return 0
}

// startPuller chạy vòng kéo ở tiến trình riêng và trả hàm giết nó. Hàm giết gọi nhiều lần cũng được.
func (p *pullLab) startPuller(t *testing.T) (kill func()) {
	t.Helper()
	config, err := json.Marshal(iocPuller{
		DSN: dsnFor(p.database, "integration_service_runtime"), KeyDir: p.keyDir,
		Certs: p.engine.certs, Detection: p.engine.addr,
	})
	require.NoError(t, err)
	command := exec.Command(os.Args[0])                                 // #nosec G204 -- chính tệp test đang chạy.
	command.Env = append(os.Environ(), iocPullerEnv+"="+string(config)) // Biến này làm TestMain chạy vòng kéo.
	command.Stdout, command.Stderr = t.Output(), t.Output()             // Chỉ in khi test hỏng.
	require.NoError(t, command.Start())
	kill = sync.OnceFunc(func() {
		_ = command.Process.Kill() // SIGKILL: không defer nào chạy, việc đang giữ không được nhả.
		_ = command.Wait()
	})
	t.Cleanup(kill)
	return kill
}

// TestKilledIocPullLosesNothing giết Integration Service ở hai chỗ của một lượt kéo: đang đọc trang thứ hai của server
// TAXII, và lúc Detection engine đã nhận danh sách mà mốc chưa ghi xong. Cả hai lần mốc phải còn nguyên, bản khác chỉ
// nhận việc khi hạn giữ đã hết, và lượt sau đọc lại từ đầu cho ra đúng danh sách.
func TestKilledIocPullLosesNothing(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now(), 1, 2, 3, 4, 5)) // Ba trang, mỗi trang hai chỉ dấu.
	// Server giả giữ mọi trang sau trang đầu cho tới khi bên gọi đóng kết nối.
	reading := make(chan struct{}, 1)
	hold := func(_ http.ResponseWriter, r *http.Request) bool {
		if r.URL.Query().Get("next") == "" {
			return false // Trang đầu đi tiếp tới server giả.
		}
		select {
		case reading <- struct{}{}:
		default:
		}
		<-r.Context().Done()
		return true
	}
	p.fault.Store(&hold)

	// Chỗ giết thứ nhất: đang đọc.
	kill := p.startPuller(t)
	select {
	case <-reading:
	case <-time.After(waitLimit):
		require.FailNow(t, "tiến trình kéo không đọc tới trang thứ hai")
	}
	kill()
	left := p.state()
	require.Empty(t, left.mark, "mốc không được dời khi chưa đọc xong")
	require.True(t, left.claimed, "tiến trình bị giết không nhả được việc")
	require.Empty(t, p.engine.values(sourceName), "đọc dở thì không giao gì")
	p.idle() // Hạn giữ còn thì bản khác không được kéo chồng.
	p.fault.Store(nil)

	// Chỗ giết thứ hai: đã giao, đang ghi mốc. Trigger làm câu ghi mốc đứng lại.
	p.exec(`CREATE FUNCTION ioc_test_sleep() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN PERFORM pg_sleep(60); RETURN NEW; END $$`)
	p.exec(`CREATE TRIGGER ioc_test_sleep BEFORE UPDATE ON ioc_source_state FOR EACH ROW
		WHEN (NEW.added_mark IS DISTINCT FROM OLD.added_mark) EXECUTE FUNCTION ioc_test_sleep()`)
	const sleeping = `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event = 'PgSleep'`
	// expire cho hạn giữ của tiến trình đã chết trôi qua, thay vì chờ 15 phút.
	expire := func() {
		p.exec(`UPDATE ioc_source_state SET claimed_until = clock_timestamp() - interval '1 second' WHERE claim_id IS NOT NULL`)
	}
	expire()
	kill = p.startPuller(t)
	require.Eventually(t, func() bool {
		var n int
		return p.admin.QueryRowContext(t.Context(), sleeping).Scan(&n) == nil && n == 1
	}, waitLimit, 20*time.Millisecond, "tiến trình kéo không tới câu ghi mốc")
	kill()
	// PostgreSQL chỉ thấy bên gọi đã chết khi ngủ xong; cắt phiên đó để giao dịch huỷ ngay, như khi máy chủ nhận ra.
	p.exec(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = current_database() AND wait_event = 'PgSleep'`)
	p.exec(`DROP TRIGGER ioc_test_sleep ON ioc_source_state`)
	require.ElementsMatch(t, shas(1, 2, 3, 4, 5), p.engine.values(sourceName), "Detection engine đã nhận trước khi tiến trình chết")
	left = p.state()
	require.Empty(t, left.mark, "giao xong mà chết thì mốc vẫn chưa dời")
	require.False(t, left.lastOK.Valid)

	// Bản khác nhận việc sau khi hạn giữ hết: đọc lại từ đầu và áp lại không đổi gì.
	expire()
	p.sim.Set(hashes(time.Now(), 1, 2, 3, 4, 5)) // Cùng nội dung; xoá nhật ký yêu cầu để thấy lượt này đọc từ đâu.
	p.run()
	done := p.state()
	require.Empty(t, done.code)
	require.NotEmpty(t, done.mark)
	require.False(t, done.claimed)
	require.Equal(t, 5, done.inList)
	// Mốc trống là kéo toàn bộ: hỏi lại từ đầu hạn sống 90 ngày của chỉ dấu (dư một giờ cho đồng hồ lệch), không phải từ
	// lượt đã chết.
	asked := p.addedAfter()
	require.NotEmpty(t, asked)
	for _, after := range asked {
		require.WithinDuration(t, time.Now().Add(-90*24*time.Hour), after, 2*time.Hour)
	}
	require.ElementsMatch(t, shas(1, 2, 3, 4, 5), p.engine.values(sourceName))
}
