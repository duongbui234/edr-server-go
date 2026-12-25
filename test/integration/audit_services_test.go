// Ca thử Detection engine và Event Search chạy thật gửi bản sao kiểm toán của
// chính mình lên topic audit (06.23 mục 8.1). Agent Management kiểm trong
// audit_sender_test.go, Alert Management trong gói alertmanagement, edr-dlq
// trong audit_dlq_test.go.
package integration

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/detectionengine"
	"github.com/duongbui234/edr-server-go/internal/eventsearch"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/health"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// TestDetectionEngineSendsAuditCopies: engine thật gửi bản ghi nó tự ghi lúc
// khởi động (tạo luật Tình trạng phát hiện) bằng producer của topic alert.
func TestDetectionEngineSendsAuditCopies(t *testing.T) {
	t.Parallel()
	lab := newEngineLab(t, requireEventSink(t).store)
	lab.start(t)
	var id uuid.UUID
	require.Eventually(t, func() bool {
		return lab.db.QueryRowContext(t.Context(),
			`SELECT id FROM audit_events ORDER BY occurred_at, id LIMIT 1`).Scan(&id) == nil
	}, time.Minute, 100*time.Millisecond, "engine chưa ghi kiểm toán lúc khởi động")

	read := readAuditTopic(t, eventBrokers[0]) // Topic dùng chung: chỉ chờ đúng ID của ca này.
	deadline := time.Now().Add(time.Minute)
	for {
		message := read(time.Until(deadline))
		require.NotNil(t, message, "bản ghi của Detection engine không lên topic audit")
		if string(message.Key) == id.String() {
			break
		}
	}
	readAuditMarks(t, eventBrokers[0], detectionengine.Name)(30 * time.Second)
}

// TestEventSearchRunSendsAuditCopies: Redpanda không tới được thì dịch vụ vẫn
// sẵn sàng và dừng êm, bản sao nằm chờ; tới được thì gửi cả dòng đã chờ.
func TestEventSearchRunSendsAuditCopies(t *testing.T) {
	t.Parallel()
	owner, runtimeURL := startEventSearchAuditDB(t)
	identities := t.TempDir()
	require.NoError(t, agentmanagement.ProvisionInternalCA(t.TempDir(), identities, time.Now()))
	mine := filepath.Join(identities, mtls.EventSearch)
	cfg := eventsearch.Config{
		Base:             config.Base{ShutdownTimeout: 15 * time.Second}, // Hạn dừng mặc định khi chạy thật.
		GRPCAddr:         "127.0.0.1:0",                                  // Không ai gọi cổng này trong ca thử.
		InternalCAFile:   filepath.Join(mine, "ca.crt"),
		InternalCertFile: filepath.Join(mine, "tls.crt"),
		InternalKeyFile:  filepath.Join(mine, "tls.key"),
		// Cặp gọi Agent Management của worker xuất tệp. Không có việc nào nên không gọi.
		InternalClientCertFile: filepath.Join(mine, mtls.ClientPairDir, "tls.crt"),
		InternalClientKeyFile:  filepath.Join(mine, mtls.ClientPairDir, "tls.key"),
		AgentManagementAddr:    "127.0.0.1:1",
		ExportMaxRows:          100_000,
		ExportMaxBytes:         1 << 30,
		ExportTTL:              24 * time.Hour,
		// Kho không được gọi lúc khởi động; CA chỉ cần đọc được.
		ClickHouseURL:      "https://127.0.0.1:1",
		ClickHousePassword: "không dùng",
		ClickHouseCAFile:   filepath.Join(mine, "ca.crt"),
		MaxClockSkew:       5 * time.Second,
		AuditEnabled:       true,
		DatabaseURL:        runtimeURL,
		KafkaBrokers:       []string{"127.0.0.1:1"}, // Redpanda không tới được.
	}

	stop := runEventSearch(t, cfg)
	stop()
	require.Equal(t, 2, queuedRows(t, owner), "audit.enable và audit.disable nằm chờ")

	broker := enrollmentAlertBroker(t)
	createAuditTopic(t, broker)
	cfg.KafkaBrokers = []string{broker}
	stop = runEventSearch(t, cfg)
	actions := map[string]int{}
	for _, record := range auditIDsOnTopic(t, broker, 3) {
		require.Equal(t, eventsearch.Name, record.Service)
		actions[record.Action]++
	}
	require.Equal(t, map[string]int{"audit.enable": 2, "audit.disable": 1}, actions)
	readAuditMarks(t, broker, eventsearch.Name)(30 * time.Second)
	stop()
}

// startEventSearchAuditDB dựng PostgreSQL riêng với database kiểm toán của
// Event Search đã migrate. Trả pool chủ bảng và chuỗi kết nối role chạy.
func startEventSearchAuditDB(t *testing.T) (owner *sql.DB, runtimeURL string) {
	t.Helper()
	pg, err := tcpostgres.Run(t.Context(), "postgres:16.16-alpine", tcpostgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, pg)
	require.NoError(t, err)
	dsn, err := pg.ConnectionString(t.Context(), "sslmode=disable")
	require.NoError(t, err)
	owner = openTestDB(t, dsn)
	_, err = owner.ExecContext(t.Context(), `CREATE ROLE event_search_runtime LOGIN PASSWORD 'role-test'`)
	require.NoError(t, err)
	require.NoError(t, eventsearch.Migrate(t.Context(), owner))
	target, err := url.Parse(dsn)
	require.NoError(t, err)
	target.User = url.UserPassword("event_search_runtime", "role-test")
	return owner, target.String()
}

// runEventSearch chạy cả dịch vụ và chờ /readyz trả 200. Trả hàm dừng, đòi
// dịch vụ dừng không lỗi trong EDR_SHUTDOWN_TIMEOUT.
func runEventSearch(t *testing.T, cfg eventsearch.Config) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	t.Cleanup(cancel)
	rt := &app.Runtime{Log: slog.New(slog.NewTextHandler(t.Output(), nil)), Health: health.New(), Metrics: prometheus.NewRegistry()}
	done := make(chan error, 1)
	go func() { done <- eventsearch.Run(ctx, rt, cfg) }()
	require.Eventually(t, func() bool {
		response := httptest.NewRecorder()
		rt.Health.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		return response.Code == http.StatusOK
	}, 30*time.Second, 100*time.Millisecond, "Event Search không sẵn sàng")
	return func() {
		t.Helper()
		cancel()
		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(cfg.ShutdownTimeout):
			t.Fatal("Event Search không dừng trong EDR_SHUTDOWN_TIMEOUT")
		}
	}
}
