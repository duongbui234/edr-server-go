package eventsearch

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
	"github.com/duongbui234/edr-server-go/internal/platform/storetls"
)

// Name là danh tính SAN, Compose, log và kiểm toán của Event Search.
const Name = mtls.EventSearch

// DatabaseEnv dùng DSN của role migration khi migrate, và runtime khi serve.
const DatabaseEnv = "EDR_EVENT_SEARCH_DATABASE_URL"

// Config giữ cổng mTLS, điểm đọc kho, dung sai giờ và thiết lập kiểm toán.
type Config struct {
	config.Base
	// GRPCAddr là cổng riêng chỉ để API Gateway gọi.
	GRPCAddr string `env:"EDR_EVENT_SEARCH_GRPC_ADDR" envDefault:":8080"`
	// InternalCAFile, InternalCertFile, InternalKeyFile lấy từ volume danh tính riêng.
	InternalCAFile   string `env:"EDR_EVENT_SEARCH_INTERNAL_CA_FILE" envDefault:"/etc/edr/internal-tls/ca.crt"`
	InternalCertFile string `env:"EDR_EVENT_SEARCH_INTERNAL_CERT_FILE" envDefault:"/etc/edr/internal-tls/tls.crt"`
	InternalKeyFile  string `env:"EDR_EVENT_SEARCH_INTERNAL_KEY_FILE" envDefault:"/etc/edr/internal-tls/tls.key"`
	// ClickHouseURL nối kho qua mạng data; ClickHousePassword thuộc tài khoản SELECT.
	ClickHouseURL      string `env:"EDR_EVENT_SEARCH_CLICKHOUSE_URL,required"`
	ClickHousePassword string `env:"EDR_EVENT_SEARCH_CLICKHOUSE_PASSWORD,required"`
	// ClickHouseCAFile là CA của kho do triển khai cấp.
	ClickHouseCAFile string `env:"EDR_EVENT_SEARCH_CLICKHOUSE_CA_FILE,required"`
	// MaxClockSkew là dung sai lệch đồng hồ không âm, tính theo mili giây; 0
	// tắt phần bù giờ. Một giá trị dùng cho ba cặp đồng hồ:
	//   - hạn lưu expires_at do Event normalize hoặc Event sink ghi, so với
	//     đồng hồ Event Search (06.4 mục 5);
	//   - giờ đánh giá và mẫu của Prometheus, so với đồng hồ Event Search
	//     (LLD 9.1 mục 5.2);
	//   - giờ nhận Status do Agent Management xuất, so với đồng hồ Event
	//     Search (chặng Agent).
	// Các cặp cần dung sai khác nhau thì phải tách thành nhiều biến.
	MaxClockSkew time.Duration `env:"EDR_EVENT_SEARCH_MAX_CLOCK_SKEW" envDefault:"5s"`
	// PrometheusURL ở mạng data; rỗng nghĩa là chỉ cung cấp truy vấn sự kiện.
	PrometheusURL string `env:"EDR_EVENT_SEARCH_PROMETHEUS_URL"`
	// AuditEnabled bật ghi kiểm toán trước khi trả dữ liệu (mặc định bật).
	AuditEnabled bool `env:"EDR_EVENT_SEARCH_AUDIT_ENABLED" envDefault:"true"`
	// DatabaseURL là DSN của role runtime chỉ INSERT audit_events. Bắt buộc
	// khi AuditEnabled; chỉ được bỏ trống khi tắt kiểm toán. Không khai
	// "required" vì lệnh migrate và cấu hình tắt kiểm toán không cần nó; Run
	// tự kiểm.
	DatabaseURL string `env:"EDR_EVENT_SEARCH_DATABASE_URL"`
}

// Run dùng ctx của app, log/metrics/readiness từ rt và cfg từ môi trường.
// Mở RPC sau khi cấu hình hợp lệ và mốc bật kiểm toán đã commit. Trả lỗi
// khi không chuẩn bị hoặc dừng được dịch vụ trong ngân sách.
func Run(ctx context.Context, rt *app.Runtime, cfg Config) error {
	if cfg.MaxClockSkew < 0 || cfg.MaxClockSkew%time.Millisecond != 0 {
		return errors.New("EDR_EVENT_SEARCH_MAX_CLOCK_SKEW phải không âm và là số nguyên mili giây")
	}
	// DSN rỗng thì pgx lùi về PGHOST, PGUSER hay localhost: báo thiếu biến
	// thay vì nối nhầm database hoặc báo lỗi kết nối khó hiểu.
	if cfg.AuditEnabled && cfg.DatabaseURL == "" {
		return errors.New(DatabaseEnv + " bắt buộc khi EDR_EVENT_SEARCH_AUDIT_ENABLED=true")
	}
	id, err := mtls.Load(cfg.InternalCAFile, cfg.InternalCertFile, cfg.InternalKeyFile, Name)
	if err != nil {
		return err
	}
	var db *sql.DB
	var recorder *audit.Recorder
	if cfg.AuditEnabled {
		db, err = postgres.Open(ctx, cfg.DatabaseURL)
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		recorder = audit.New(Name, rt.Log, rt.Metrics)
		rt.Health.Add("postgres", db.PingContext)
	}
	search, err := NewServer(cfg.ClickHouseURL, cfg.ClickHousePassword, time.Now, cfg.MaxClockSkew, db, recorder)
	if err != nil {
		return err
	}
	// NewServer nhận cả http để test nối thẳng kho; dịch vụ thật thì không.
	if endpoint, err := storetls.ParseEndpoint(cfg.ClickHouseURL); err != nil || endpoint.Scheme != "https" {
		return errors.New("EDR_EVENT_SEARCH_CLICKHOUSE_URL phải dùng https")
	}
	tlsConfig, err := storetls.ClientConfig(cfg.ClickHouseCAFile)
	if err != nil {
		return err
	}
	// Chỉ kết nối trực tiếp tới kho đã xác minh, không chuyển bí mật qua proxy.
	transport := &http.Transport{TLSClientConfig: tlsConfig}
	defer transport.CloseIdleConnections()
	search.http.Transport = transport

	search.collection, err = newCollectionReader(cfg.PrometheusURL, search.http, rt.Metrics)
	if err != nil {
		return fmt.Errorf("địa chỉ Prometheus của Event Search: %w", err)
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("mở cổng gRPC Event Search: %w", err)
	}
	defer func() { _ = ln.Close() }()

	if recorder != nil {
		if err := recorder.Record(ctx, db, auditLifecycle("audit.enable")); err != nil {
			return err
		}
	}
	id.ObserveExpiry(ctx, rt.Log, rt.Metrics)
	// Chỉ API Gateway được gửi danh tính đã kiểm và ảnh chụp phạm vi.
	policy := mtls.RPCPolicy{
		es.EventSearchService_ReadEvents_FullMethodName:     {mtls.APIGateway},
		es.EventSearchService_ReadCollection_FullMethodName: {mtls.APIGateway},
	}
	srv := grpc.NewServer(
		grpc.Creds(credentials.NewTLS(id.ServerTLS(mtls.APIGateway))),
		grpc.UnaryInterceptor(policy.Unary()),
		grpc.StreamInterceptor(policy.Stream()),
	)
	defer srv.Stop()
	es.RegisterEventSearchServiceServer(srv, search)
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	rt.Health.MarkReady()

	select {
	case err := <-done:
		return fmt.Errorf("gRPC Event Search dừng bất thường: %w", err)
	case <-ctx.Done():
	}
	drained := make(chan struct{})
	go func() {
		srv.GracefulStop()
		close(drained)
	}()
	// Như mọi service (CODING_STANDARDS "Ngân sách tắt máy"): 2/3 thời hạn
	// dừng cho lượt đọc đang chạy, phần còn lại cho dòng kiểm toán tắt.
	drain := cfg.DrainTimeout()
	select {
	case <-drained:
	case <-time.After(drain):
		srv.Stop()
	}
	var auditErr error
	if recorder != nil {
		stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout-drain)
		defer cancel()
		auditErr = recorder.Record(stopCtx, db, auditLifecycle("audit.disable"))
	}
	if err := <-done; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return errors.Join(auditErr, err)
	}
	return auditErr
}

// auditLifecycle tạo bằng chứng bật hoặc tắt kiểm toán bằng action của tiến trình.
func auditLifecycle(action string) audit.Event {
	return audit.Event{
		EventType: "audit_lifecycle", ActorType: "system", ActorID: Name,
		Action: action, ObjectType: "audit", ObjectID: Name,
		Outcome: "success", RequestID: uuid.New(),
	}
}
