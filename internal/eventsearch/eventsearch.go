package eventsearch

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/auditcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	"github.com/duongbui234/edr-server-go/internal/eventread"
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
	// InternalClientCertFile, InternalClientKeyFile là cặp khoá thứ hai, chỉ để gọi
	// Agent Management từ worker xuất tệp (LLD 9.9 mục 8.1). Chỉ đọc khi bật kiểm toán.
	InternalClientCertFile string `env:"EDR_EVENT_SEARCH_INTERNAL_CLIENT_CERT_FILE" envDefault:"/etc/edr/internal-tls/client/tls.crt"`
	InternalClientKeyFile  string `env:"EDR_EVENT_SEARCH_INTERNAL_CLIENT_KEY_FILE" envDefault:"/etc/edr/internal-tls/client/tls.key"`
	// AgentManagementAddr là "host:port" gRPC của Agent Management, nơi worker xuất tệp
	// lấy phạm vi đang bị chặn. Bắt buộc khi bật kiểm toán, vì xuất tệp cần database đó.
	AgentManagementAddr string `env:"EDR_EVENT_SEARCH_AGENT_MANAGEMENT_ADDR"`
	// ExportMaxRows là số sự kiện nhiều nhất của một tệp xuất, từ 1 tới 100.000; câu có
	// nhiều hơn thì việc hỏng, không cắt bớt (LLD 9.9 mục 8.4).
	ExportMaxRows int `env:"EDR_EVENT_SEARCH_EXPORT_MAX_ROWS" envDefault:"100000"`
	// ExportMaxBytes là trần tổng cỡ sau nén của mọi tệp đang giữ trong PostgreSQL, để
	// xuất tệp không làm đầy ổ của database kiểm toán. Phải dương; mặc định 2 GiB.
	ExportMaxBytes int64 `env:"EDR_EVENT_SEARCH_EXPORT_MAX_BYTES" envDefault:"2147483648"`
	// ExportTTL là thời gian giữ việc xuất và tệp sau khi xong. Phải dương.
	ExportTTL time.Duration `env:"EDR_EVENT_SEARCH_EXPORT_TTL" envDefault:"24h"`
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
	// KafkaBrokers là địa chỉ Redpanda, cách nhau bằng dấu phẩy, nơi gửi bản
	// sao kiểm toán lên topic audit (06.23 mục 8). Bắt buộc khi AuditEnabled;
	// tắt kiểm toán thì không nối Redpanda. TLS và danh tính đọc từ các biến
	// EDR_KAFKA_* chung.
	KafkaBrokers []string `env:"EDR_EVENT_SEARCH_KAFKA_BROKERS" envSeparator:","`
}

// Run dùng ctx của app, log/metrics/readiness từ rt, cfg từ môi trường và
// kafkaOpts là TLS cùng danh tính SCRAM event-search do lệnh chạy nạp. Mở RPC
// sau khi cấu hình hợp lệ và mốc bật kiểm toán đã commit; bật kiểm toán thì
// chạy thêm vòng gửi bản sao lên topic audit. Redpanda không tới được thì dịch
// vụ vẫn sẵn sàng và trả kết quả, bản sao nằm chờ. Trả lỗi khi không chuẩn bị
// hoặc dừng được dịch vụ trong ngân sách.
func Run(ctx context.Context, rt *app.Runtime, cfg Config, kafkaOpts ...kgo.Opt) error {
	if cfg.MaxClockSkew < 0 || cfg.MaxClockSkew%time.Millisecond != 0 {
		return errors.New("EDR_EVENT_SEARCH_MAX_CLOCK_SKEW phải không âm và là số nguyên mili giây")
	}
	// DSN rỗng thì pgx lùi về PGHOST, PGUSER hay localhost: báo thiếu biến
	// thay vì nối nhầm database hoặc báo lỗi kết nối khó hiểu.
	if cfg.AuditEnabled && cfg.DatabaseURL == "" {
		return errors.New(DatabaseEnv + " bắt buộc khi EDR_EVENT_SEARCH_AUDIT_ENABLED=true")
	}
	if cfg.AuditEnabled && len(cfg.KafkaBrokers) == 0 {
		return errors.New("EDR_EVENT_SEARCH_KAFKA_BROKERS bắt buộc khi EDR_EVENT_SEARCH_AUDIT_ENABLED=true")
	}
	if cfg.AuditEnabled && cfg.AgentManagementAddr == "" {
		return errors.New("EDR_EVENT_SEARCH_AGENT_MANAGEMENT_ADDR bắt buộc khi EDR_EVENT_SEARCH_AUDIT_ENABLED=true")
	}
	switch {
	case cfg.ExportMaxRows <= 0 || cfg.ExportMaxRows > contract.MaxExportRows:
		return fmt.Errorf("EDR_EVENT_SEARCH_EXPORT_MAX_ROWS phải từ 1 tới %d", contract.MaxExportRows)
	case cfg.ExportMaxBytes <= 0:
		return errors.New("EDR_EVENT_SEARCH_EXPORT_MAX_BYTES phải dương")
	case cfg.ExportTTL <= 0:
		return errors.New("EDR_EVENT_SEARCH_EXPORT_TTL phải dương")
	}
	id, err := mtls.Load(cfg.InternalCAFile, cfg.InternalCertFile, cfg.InternalKeyFile, Name)
	if err != nil {
		return err
	}
	var db *sql.DB
	var recorder *audit.Recorder
	var auditCopies *audit.Sender // nil khi tắt kiểm toán.
	var holds func(context.Context) (eventread.Holds, error)
	var others []*mtls.Identity // Cặp khoá ngoài id, để số đo báo cặp hết hạn sớm nhất.
	if cfg.AuditEnabled {
		caller, err := mtls.Load(cfg.InternalCAFile, cfg.InternalClientCertFile, cfg.InternalClientKeyFile, Name)
		if err != nil {
			return fmt.Errorf("cặp khoá gọi Agent Management (ca provision-internal cấp): %w", err)
		}
		others = append(others, caller)
		// Chưa nối ngay: Agent Management chưa lên thì tra cứu vẫn chạy, việc xuất chờ.
		agents, err := caller.Dial(cfg.AgentManagementAddr, mtls.AgentManagement)
		if err != nil {
			return fmt.Errorf("EDR_EVENT_SEARCH_AGENT_MANAGEMENT_ADDR: %w", err)
		}
		defer func() { _ = agents.Close() }() // Chạy sau khi worker đã dừng.
		holds = UplinkHolds(am.NewAgentAdministrationServiceClient(agents), time.Now)
		db, err = postgres.Open(ctx, cfg.DatabaseURL)
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		recorder = audit.New(Name, rt.Log, rt.Metrics)
		rt.Health.Add("postgres", db.PingContext)
		// Không đăng ký Redpanda vào /readyz: nó dừng thì tra cứu vẫn chạy, và
		// edr_audit_outbox_oldest_seconds cho thấy bản sao đang ứ.
		producer, err := kgo.NewClient(append([]kgo.Opt{
			kgo.SeedBrokers(cfg.KafkaBrokers...),     // Broker tìm leader của topic audit.
			kgo.RequiredAcks(kgo.AllISRAcks()),       // Chỉ xoá dòng chờ khi mọi bản sao đồng bộ đã ghi.
			kgo.AllowIdempotentProduceCancellation(), // Dừng được khi broker treo; dòng chưa xác nhận gửi lại sau.
		}, kafkaOpts...)...)
		if err != nil {
			return fmt.Errorf("cấu hình gửi kiểm toán: %w", err)
		}
		defer producer.Close() // Chạy sau khi vòng gửi đã dừng (defer đăng ký sau chạy trước).
		auditCopies, err = audit.NewSender(db, producer, auditcontract.NewRecord, auditcontract.NewWatermark(Name), rt.Log, rt.Metrics)
		if err != nil {
			return err
		}
	}
	search, err := NewServer(cfg.ClickHouseURL, cfg.ClickHousePassword, time.Now, cfg.MaxClockSkew, db, recorder)
	if err != nil {
		return err
	}
	// Không bật kiểm toán thì holds là nil: xuất tệp không chạy vì không có database.
	search.ServeExports(ExportConfig{Holds: holds, MaxBytes: cfg.ExportMaxBytes, TTL: cfg.ExportTTL})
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
	id.ObserveExpiry(ctx, rt.Log, rt.Metrics, others...)
	policy := rpcPolicy()
	srv := grpc.NewServer(
		grpc.Creds(credentials.NewTLS(id.ServerTLS(mtls.APIGateway))),
		grpc.UnaryInterceptor(policy.Unary()),
		grpc.StreamInterceptor(policy.Stream()),
	)
	defer srv.Stop()
	es.RegisterEventSearchServiceServer(srv, search)
	if err := rt.Metrics.Register(search.QueryCollector()); err != nil {
		return fmt.Errorf("đăng ký số đo tra cứu: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	if auditCopies != nil {
		// Dừng cả khi gRPC dừng bất thường lúc ctx chưa huỷ; chờ xong rồi mới
		// đóng producer và pool ở các defer phía trên. Dòng audit.disable ghi
		// lúc tắt máy được gửi ở lần khởi động sau.
		sendCtx, stopSending := context.WithCancel(ctx)
		var sending sync.WaitGroup
		defer func() {
			stopSending()
			sending.Wait()
		}()
		sending.Go(func() { auditCopies.Run(sendCtx) })
		// Worker xuất tệp có database khi và chỉ khi có bản sao kiểm toán, nên đi cùng
		// vòng gửi: dừng cùng lúc và được chờ trước khi đóng PostgreSQL.
		if err := rt.Metrics.Register(search.ExportCollector(rt.Log)); err != nil {
			return fmt.Errorf("đăng ký số đo xuất tệp: %w", err)
		}
		exporter := search.NewExporter(ExportOptions{Holds: holds, MaxRows: cfg.ExportMaxRows, Log: rt.Log,
			// Trả việc chạy cùng lúc với phần drain, nên không được dài hơn nó.
			ReleaseTimeout: min(exportRelease, cfg.DrainTimeout())})
		sending.Go(func() { exporter.Run(sendCtx) })
	}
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

// uplinkHoldsTimeout là hạn của một lần gọi GetUplinkHolds, như Detection engine.
const uplinkHoldsTimeout = 5 * time.Second

// UplinkHolds trả hàm lấy phạm vi bị chặn sau khôi phục từ Agent Management, cho worker
// xuất tệp. Lượt tìm thường nhận phạm vi từ API Gateway, nhưng việc chạy nền không có
// lời gọi nào đi kèm.
//
//   - client: client gRPC mTLS trình cặp khoá để gọi của event-search.
//   - now:    đồng hồ của tiến trình, để biết ảnh chụp cũ hay mới.
//
// Hàm trả về báo lỗi khi Agent Management không trả lời trong uplinkHoldsTimeout, từ
// chối, hoặc trả ảnh chụp thiếu; khi đó không được đọc kho.
func UplinkHolds(client am.AgentAdministrationServiceClient, now func() time.Time) func(context.Context) (eventread.Holds, error) {
	return func(ctx context.Context) (eventread.Holds, error) {
		ctx, cancel := context.WithTimeout(ctx, uplinkHoldsTimeout)
		defer cancel()
		// Lấy giờ trước khi gọi: phạm vi đổi trong lúc chờ thì ảnh chụp bị coi là cũ
		// hơn, không bao giờ mới hơn thực tế.
		takenAt := now()
		resp, err := client.GetUplinkHolds(ctx, &am.GetUplinkHoldsRequest{})
		if err != nil {
			return eventread.Holds{}, fmt.Errorf("lấy phạm vi bị chặn từ Agent Management: %w", err)
		}
		return eventread.NewHolds(resp, takenAt)
	}
}

// auditLifecycle tạo bằng chứng bật hoặc tắt kiểm toán bằng action của tiến trình.
func auditLifecycle(action string) audit.Event {
	return audit.Event{
		EventType: "audit_lifecycle", ActorType: "system", ActorID: Name,
		Action: action, ObjectType: "audit", ObjectID: Name,
		Outcome: "success", RequestID: uuid.New(),
	}
}

// rpcPolicy là bên được gọi từng RPC: chỉ API Gateway được gửi danh tính đã kiểm và ảnh
// chụp phạm vi. RPC không có trong bảng bị từ chối.
func rpcPolicy() mtls.RPCPolicy {
	return mtls.RPCPolicy{
		es.EventSearchService_ReadEvents_FullMethodName:       {mtls.APIGateway},
		es.EventSearchService_ReadCollection_FullMethodName:   {mtls.APIGateway},
		es.EventSearchService_SearchEvents_FullMethodName:     {mtls.APIGateway},
		es.EventSearchService_ListSavedQueries_FullMethodName: {mtls.APIGateway},
		es.EventSearchService_SaveQuery_FullMethodName:        {mtls.APIGateway},
		es.EventSearchService_DeleteSavedQuery_FullMethodName: {mtls.APIGateway},
		es.EventSearchService_CreateExport_FullMethodName:     {mtls.APIGateway},
		es.EventSearchService_ListExports_FullMethodName:      {mtls.APIGateway},
		es.EventSearchService_DownloadExport_FullMethodName:   {mtls.APIGateway},
		es.EventSearchService_CancelExport_FullMethodName:     {mtls.APIGateway},
		es.EventSearchService_GetProcessTree_FullMethodName:   {mtls.APIGateway},
	}
}
