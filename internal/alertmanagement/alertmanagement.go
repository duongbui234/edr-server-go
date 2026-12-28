// Package alertmanagement là container Alert Management (04.3 mục 8.1, LLD
// 06.19): đọc topic alert, gộp các bản tin của cùng một cảnh báo vào một hồ sơ
// trong PostgreSQL, giữ lại bản ghi hỏng để xử lý sau, và trả danh sách cùng hồ
// sơ cảnh báo cho API Gateway qua gRPC.
//
// Nó cũng đổi trạng thái và đếm cảnh báo theo yêu cầu từ cùng cổng đó.
//
// Phần email (06.19 mục 16–29): xét quy tắc ngay trong giao dịch nhận, giữ hàng chờ dòng khớp và giao sang Integration
// Service qua gRPC. Quy tắc theo nhóm xét trên bản chép cây nhóm, đồng bộ từ Agent Management mỗi 10 giây.
//
// Xuất cảnh báo (STIX, CEF) chưa có ở đây.
package alertmanagement

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/auditcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

const (
	// Name là tên dịch vụ trong log, metric, kiểm toán và SAN của chứng chỉ nội bộ.
	Name = mtls.AlertManagement
	// DatabaseEnv là biến môi trường giữ chuỗi kết nối, dùng cho cả dịch vụ
	// (role runtime), lệnh migrate (role migration) và lệnh rejects (role runtime).
	DatabaseEnv = "EDR_ALERT_MANAGEMENT_DATABASE_URL"

	// minRetention là hạn lưu ngắn nhất được nhận. Bản ghi sống trên topic tối đa
	// khoảng 8 ngày. Hạn lưu ngắn hơn thì đọc lại topic sẽ dựng lại cảnh báo đã
	// xoá thành cảnh báo mới (06.19 mục 12).
	minRetention = 240 * time.Hour
	// maxRetention là hạn lưu dài nhất được nhận. Agent Management nhớ nhóm đã xoá 460
	// ngày, và cảnh báo có thể sinh ra tới 90 ngày sau khi nhóm bị xoá (quét lại luật trên
	// sự kiện cũ). Giữ cảnh báo quá lâu thì lọc theo nhóm cha thiếu cảnh báo của nhóm con
	// đã xoá mà không báo gì (LLD 9.3 mục 28).
	maxRetention = 400 * 24 * time.Hour
	// purgeInterval là khoảng cách giữa hai lần xoá theo hạn.
	purgeInterval = time.Hour
)

// Config là cấu hình của Alert Management: phần chung cộng biến riêng. app.Run
// đọc struct này trước khi mở cổng nào.
type Config struct {
	config.Base
	// DatabaseURL: chuỗi kết nối tới edr_alert_management bằng role
	// alert_management_runtime. Bắt buộc.
	DatabaseURL string `env:"EDR_ALERT_MANAGEMENT_DATABASE_URL,required"`
	// KafkaBrokers: địa chỉ Redpanda, cách nhau bằng dấu phẩy. TLS và danh tính
	// đọc từ các biến EDR_KAFKA_* chung.
	KafkaBrokers []string `env:"EDR_ALERT_MANAGEMENT_KAFKA_BROKERS,required" envSeparator:","`
	// Retention: hạn lưu cảnh báo tính từ lần nhận bản tin gần nhất. Mặc định 365
	// ngày (04.3 mục 12.2), không được ngắn hơn minRetention hay dài hơn maxRetention.
	Retention time.Duration `env:"EDR_ALERT_MANAGEMENT_RETENTION" envDefault:"8760h"`
	// GRPCAddr: cổng gRPC nội bộ, chỉ API Gateway được gọi.
	GRPCAddr string `env:"EDR_ALERT_MANAGEMENT_GRPC_ADDR" envDefault:":8080"`
	// InternalCAFile, InternalCertFile, InternalKeyFile: CA nội bộ và chứng chỉ
	// server của dịch vụ, lấy từ volume danh tính riêng.
	InternalCAFile   string `env:"EDR_ALERT_MANAGEMENT_INTERNAL_CA_FILE" envDefault:"/etc/edr/internal-tls/ca.crt"`
	InternalCertFile string `env:"EDR_ALERT_MANAGEMENT_INTERNAL_CERT_FILE" envDefault:"/etc/edr/internal-tls/tls.crt"`
	InternalKeyFile  string `env:"EDR_ALERT_MANAGEMENT_INTERNAL_KEY_FILE" envDefault:"/etc/edr/internal-tls/tls.key"`
	// IntegrationServiceAddr: host:port gRPC của Integration Service, nơi nhận dòng khớp quy tắc email. Rỗng: dòng khớp
	// nằm chờ và sau 15 phút có cảnh báo integration.service_unreachable.
	IntegrationServiceAddr string `env:"EDR_ALERT_MANAGEMENT_INTEGRATION_SERVICE_ADDR"`
	// AgentManagementAddr: host:port gRPC của Agent Management, nơi chép cây nhóm cho quy tắc email theo nhóm. Rỗng:
	// quy tắc theo nhóm không đồng bộ được và sau 15 phút có cảnh báo integration.group_sync_failed.
	AgentManagementAddr string `env:"EDR_ALERT_MANAGEMENT_AGENT_MANAGEMENT_ADDR"`
	// InternalClientCertFile, InternalClientKeyFile: cặp khoá để GỌI dịch vụ khác; chứng chỉ ở trên chỉ dùng làm server.
	// `ca provision-internal` cấp. Chỉ đọc khi một trong hai địa chỉ trên được khai.
	InternalClientCertFile string `env:"EDR_ALERT_MANAGEMENT_INTERNAL_CLIENT_CERT_FILE" envDefault:"/etc/edr/internal-tls/client/tls.crt"`
	InternalClientKeyFile  string `env:"EDR_ALERT_MANAGEMENT_INTERNAL_CLIENT_KEY_FILE" envDefault:"/etc/edr/internal-tls/client/tls.key"`
}

// Run là phần việc của dịch vụ, chạy trong khung app.Run: kiểm cấu hình → nạp
// danh tính mTLS → mở PostgreSQL → dựng vòng đọc topic và vòng gửi bản sao kiểm
// toán → mở cổng gRPC → đăng ký số đo và kiểm tra sẵn sàng → chạy vòng đọc, vòng
// gửi, vòng giao email, việc định kỳ của email, việc xoá theo hạn và cổng gRPC tới
// khi có tín hiệu dừng.
//
// Tham số:
//   - ctx:       huỷ khi dịch vụ phải dừng.
//   - rt:        logger, health, registry metric do khung chạy cấp.
//   - cfg:       cấu hình đã đọc.
//   - kafkaOpts: TLS và danh tính SCRAM của tài khoản bus alert-management.
//
// Trả lỗi khi hạn lưu quá ngắn hoặc quá dài, chứng chỉ nội bộ (cả cặp gọi đi khi có địa chỉ
// Integration Service hay Agent Management) không dùng được, địa chỉ đó sai dạng, không mở được
// PostgreSQL hay cổng gRPC, hoặc cấu hình Kafka sai. Sau khi đã khởi động, lỗi của
// Redpanda và PostgreSQL không làm dịch vụ thoát vì vòng đọc tự thử lại; chỉ cổng
// gRPC dừng bất thường mới trả lỗi, để tiến trình được khởi động lại.
func Run(ctx context.Context, rt *app.Runtime, cfg Config, kafkaOpts ...kgo.Opt) error {
	if cfg.Retention < minRetention {
		return fmt.Errorf("EDR_ALERT_MANAGEMENT_RETENTION phải từ %v trở lên, đang là %v", minRetention, cfg.Retention)
	}
	if cfg.Retention > maxRetention {
		return fmt.Errorf("EDR_ALERT_MANAGEMENT_RETENTION không được quá %v (%d ngày), đang là %v: giữ lâu hơn thì lọc theo nhóm cha thiếu cảnh báo của nhóm con đã xoá",
			maxRetention, int(maxRetention.Hours()/24), cfg.Retention)
	}
	identity, err := mtls.Load(cfg.InternalCAFile, cfg.InternalCertFile, cfg.InternalKeyFile, Name)
	if err != nil {
		return err
	}
	var (
		sender integrationv1.EmailDeliveryServiceClient // nil khi chưa khai địa chỉ.
		others []*mtls.Identity                         // Cặp khoá gọi đi, để số đo báo cặp hết hạn sớm nhất.
		caller *mtls.Identity                           // Cặp khoá gọi đi; nil khi không gọi ai.
	)
	if cfg.IntegrationServiceAddr != "" || cfg.AgentManagementAddr != "" {
		if caller, err = mtls.Load(cfg.InternalCAFile, cfg.InternalClientCertFile, cfg.InternalClientKeyFile, Name); err != nil {
			return fmt.Errorf("cặp khoá gọi dịch vụ khác (ca provision-internal cấp): %w", err)
		}
		others = append(others, caller)
	}
	if cfg.IntegrationServiceAddr != "" {
		// Chưa nối ngay: Integration Service chưa lên thì việc nhận cảnh báo vẫn chạy, dòng khớp nằm chờ.
		conn, err := caller.Dial(cfg.IntegrationServiceAddr, mtls.IntegrationService)
		if err != nil {
			return fmt.Errorf("EDR_ALERT_MANAGEMENT_INTEGRATION_SERVICE_ADDR: %w", err)
		}
		defer func() { _ = conn.Close() }() // Chạy sau khi vòng giao đã dừng.
		sender = integrationv1.NewEmailDeliveryServiceClient(conn)
	}
	// options gắn thêm vào Store khi có địa chỉ Agent Management.
	options := []StoreOption{WithLogger(rt.Log), WithMetrics(rt.Metrics)}
	if cfg.AgentManagementAddr != "" {
		// Cũng chưa nối ngay: Agent Management dừng thì quy tắc theo nhóm xét trên bản chép cây đang có (Đ13).
		conn, err := caller.Dial(cfg.AgentManagementAddr, mtls.AgentManagement)
		if err != nil {
			return fmt.Errorf("EDR_ALERT_MANAGEMENT_AGENT_MANAGEMENT_ADDR: %w", err)
		}
		defer func() { _ = conn.Close() }() // Chạy sau khi vòng đồng bộ và cổng gRPC đã dừng.
		options = append(options, WithGroupDirectory(amv1.NewGroupDirectoryServiceClient(conn)))
	}
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			rt.Log.Warn("đóng PostgreSQL", "err", err)
		}
	}()
	store := NewStore(db, audit.New(Name, rt.Log, rt.Metrics), options...)
	consumer, err := NewConsumer(store, ConsumerOptions{
		Brokers: cfg.KafkaBrokers,    // Địa chỉ Redpanda.
		Topic:   alertcontract.Topic, // Topic chung của mọi bên gửi cảnh báo.
		Group:   Group,               // Tên cố định, khớp ACL.
		Kafka:   kafkaOpts,           // TLS và SCRAM.
		Now:     time.Now,            // Đồng hồ thật.
		Log:     rt.Log,              // Logger đã gắn tên dịch vụ.
		Metrics: rt.Metrics,          // Registry mà cổng /metrics xuất ra.
	})
	if err != nil {
		return err
	}
	if err := rt.Metrics.Register(newRejectsCollector(store, rt.Log)); err != nil {
		return fmt.Errorf("đăng ký số đo bản ghi hỏng: %w", err)
	}
	if err := rt.Metrics.Register(newEmailCollector(store, rt.Log)); err != nil {
		return fmt.Errorf("đăng ký số đo hàng chờ email: %w", err)
	}
	// Producer chỉ gửi bản sao kiểm toán lên topic audit (06.23 mục 8); vòng đọc
	// topic alert có client riêng.
	producer, err := kgo.NewClient(append([]kgo.Opt{
		kgo.SeedBrokers(cfg.KafkaBrokers...),     // Cùng Redpanda với vòng đọc.
		kgo.RequiredAcks(kgo.AllISRAcks()),       // Chỉ xoá dòng chờ khi mọi bản sao đồng bộ đã ghi.
		kgo.AllowIdempotentProduceCancellation(), // Dừng được khi broker treo; dòng chưa xác nhận gửi lại sau.
	}, kafkaOpts...)...)
	if err != nil {
		return fmt.Errorf("cấu hình gửi kiểm toán: %w", err)
	}
	defer producer.Close() // Chạy sau workers.Wait ở dưới, khi vòng gửi đã dừng.
	auditCopies, err := audit.NewSender(db, producer, auditcontract.NewRecord, auditcontract.NewWatermark(Name), rt.Log, rt.Metrics)
	if err != nil {
		return err
	}
	var lc net.ListenConfig
	listener, err := lc.Listen(ctx, "tcp", cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("mở cổng gRPC Alert Management: %w", err)
	}
	defer func() { _ = listener.Close() }() // Serve thường đã đóng; dòng này cho nhánh lỗi trước đó.
	server := NewGRPCServer(store, identity, rt.Log)

	// Cổng gRPC dừng bất thường thì các việc nền cũng phải dừng để Run trả về được.
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	identity.ObserveExpiry(ctx, rt.Log, rt.Metrics, others...)
	rt.Health.Add("postgres", db.PingContext)
	rt.Health.Add("alert-intake", consumer.Check) // Bắt cả lỗi mà ping không thấy, ví dụ thiếu quyền.

	// Các việc nền cùng dừng khi ctx bị huỷ. Chờ tất cả xong rồi mới đóng pool ở
	// defer phía trên.
	var workers sync.WaitGroup
	workers.Go(func() { consumer.Run(ctx) })
	// Redpanda chưa lên thì bản sao kiểm toán nằm chờ, không ảnh hưởng sẵn sàng.
	workers.Go(func() { auditCopies.Run(ctx) })
	workers.Go(func() { runRetention(ctx, store, cfg.Retention, rt.Log) })
	// Vòng giao chạy cả khi chưa có địa chỉ: nó còn dọn dòng chờ quá hạn. Integration Service dừng không làm dịch vụ
	// hết sẵn sàng.
	workers.Go(func() { NewDelivery(store, DeliveryOptions{Client: sender, Log: rt.Log}).Run(ctx) })
	workers.Go(func() { store.RunEmailMaintenance(ctx, 0) })
	workers.Go(func() {
		<-ctx.Done()
		drain(server, cfg.DrainTimeout())
	})
	rt.Health.MarkReady()
	rt.Log.Info("Alert Management sẵn sàng", "retention", cfg.Retention.String(), "grpc_addr", listener.Addr().String())

	serveErr := server.Serve(listener) // Chạy tới khi drain dừng server.
	stopping := ctx.Err() != nil       // Phải đọc trước khi tự gọi stop.
	stop()
	workers.Wait()
	if serveErr != nil && !errors.Is(serveErr, grpc.ErrServerStopped) || !stopping {
		return fmt.Errorf("cổng gRPC Alert Management dừng bất thường: %w", serveErr)
	}
	return nil
}

// rpcPolicy là bảng RPC nào được dịch vụ nội bộ nào gọi. Chỉ API Gateway được gọi:
// nó là nơi duy nhất kiểm phiên và gắn phạm vi nhóm vào yêu cầu. RPC mới phải thêm
// vào bảng này, nếu không sẽ bị từ chối; test đơn vị của gói này báo khi thiếu.
func rpcPolicy() mtls.RPCPolicy {
	return mtls.RPCPolicy{
		alertsv1.AlertManagementService_ListAlerts_FullMethodName:     {mtls.APIGateway}, // Danh sách, lọc và tìm.
		alertsv1.AlertManagementService_GetAlert_FullMethodName:       {mtls.APIGateway}, // Hồ sơ một cảnh báo.
		alertsv1.AlertManagementService_CountAlerts_FullMethodName:    {mtls.APIGateway}, // Số đếm đầu trang Cảnh báo.
		alertsv1.AlertManagementService_SetAlertStatus_FullMethodName: {mtls.APIGateway}, // Đổi trạng thái, một hay nhiều cảnh báo.
		alertsv1.AlertManagementService_ExportAlerts_FullMethodName:   {mtls.APIGateway}, // Xuất CEF và STIX.
		// Quy tắc email (06.19 mục 22.1).
		alertsv1.EmailRuleService_ListEmailRules_FullMethodName:  {mtls.APIGateway}, // Đọc: danh sách có địa chỉ người nhận.
		alertsv1.EmailRuleService_CreateEmailRule_FullMethodName: {mtls.APIGateway}, // Tạo.
		alertsv1.EmailRuleService_UpdateEmailRule_FullMethodName: {mtls.APIGateway}, // Sửa, bật, tắt.
		alertsv1.EmailRuleService_DeleteEmailRule_FullMethodName: {mtls.APIGateway}, // Xoá.
	}
}

// NewGRPCServer dựng cổng gRPC mTLS của Alert Management. Run và test tích hợp
// cùng dùng hàm này, để test đi qua đúng phép kiểm quyền của bản chạy thật.
//
// Tham số:
//   - store:    kho cảnh báo, đã chạy migration.
//   - identity: chứng chỉ server của dịch vụ và Internal CA, từ mtls.Load.
//   - log:      logger của tiến trình, ghi chi tiết lỗi kho.
//
// Trả server chưa lắng nghe; phía gọi gọi Serve và Stop hoặc GracefulStop.
func NewGRPCServer(store *Store, identity *mtls.Identity, log *slog.Logger) *grpc.Server {
	policy := rpcPolicy()
	server := grpc.NewServer(
		grpc.Creds(credentials.NewTLS(identity.ServerTLS(mtls.APIGateway))), // Từ chối danh tính khác ngay ở bước bắt tay.
		grpc.UnaryInterceptor(policy.Unary()),                               // Kiểm từng RPC đơn.
		grpc.StreamInterceptor(policy.Stream()),                             // Chưa có RPC luồng, nhưng thêm vào thì vẫn bị kiểm.
		// Tệp xuất là phản hồi lớn nhất; API Gateway đặt cùng trần này ở đầu nhận.
		grpc.MaxSendMsgSize(contract.MaxExportMessage),
	)
	alertsv1.RegisterAlertManagementServiceServer(server, NewServer(store, log))
	alertsv1.RegisterEmailRuleServiceServer(server, NewEmailRuleServer(store, log))
	return server
}

// drain dừng server: chờ các lời gọi đang chạy xong trong limit, rồi cắt. limit là
// phần dành cho việc này trong EDR_SHUTDOWN_TIMEOUT.
func drain(server *grpc.Server, limit time.Duration) {
	done := make(chan struct{})
	go func() {
		server.GracefulStop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(limit):
		server.Stop() // Cũng làm GracefulStop ở trên trả về.
	}
}

// runRetention xoá cảnh báo và bản ghi hỏng quá hạn: một lần lúc khởi động, sau
// đó mỗi purgeInterval, tới khi ctx bị huỷ. Lỗi chỉ được ghi log, vì lần sau xoá
// bù được.
//
// Tham số:
//   - store:     nơi xoá và ghi kiểm toán.
//   - retention: hạn lưu cảnh báo từ cấu hình.
//   - log:       logger của tiến trình.
func runRetention(ctx context.Context, store *Store, retention time.Duration, log *slog.Logger) {
	for {
		var total Purged
		for {
			purged, err := store.Purge(ctx, retention)
			if err != nil {
				if ctx.Err() == nil {
					log.ErrorContext(ctx, "xoá cảnh báo quá hạn", "err", err)
				}
				break
			}
			total.Alerts += purged.Alerts
			total.Rejects += purged.Rejects
			if !purged.more() {
				break
			}
		}
		if total.Alerts > 0 {
			log.InfoContext(ctx, "đã xoá cảnh báo quá hạn lưu", "alerts", total.Alerts)
		}
		if total.Rejects > 0 {
			// Không ai xử lý lại trong 30 ngày: các cảnh báo này đã mất hẳn.
			log.WarnContext(ctx, "đã xoá bản ghi hỏng quá 30 ngày chưa được xử lý lại", "rejects", total.Rejects)
		}
		if wait(ctx, purgeInterval) != nil {
			return
		}
	}
}
