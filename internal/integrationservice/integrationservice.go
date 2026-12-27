// Package integrationservice là container Integration Service (06.22): nơi duy nhất
// của EDR Server nối ra hệ thống của tổ chức (SIEM; đợt sau là máy chủ thư và nguồn
// IoC). API Gateway gọi nó qua gRPC để đọc tình trạng và sửa cấu hình.
//
// Bản này mới trả tình trạng "chưa khai"; lưu cấu hình, gửi bản thử và gửi cảnh báo
// tới SIEM chưa có.
package integrationservice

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

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

const (
	// Name là tên dịch vụ trong log, metric, kiểm toán, SAN của chứng chỉ nội bộ và
	// tài khoản bus.
	Name = mtls.IntegrationService
	// DatabaseEnv là biến môi trường giữ chuỗi kết nối, dùng cho cả dịch vụ (role
	// runtime) và lệnh migrate (role migration).
	DatabaseEnv = "EDR_INTEGRATION_SERVICE_DATABASE_URL"

	// busCheckTimeout là hạn của lần hỏi Redpanda lúc khởi động.
	busCheckTimeout = 10 * time.Second
)

// Config là cấu hình của Integration Service: phần chung cộng biến riêng. app.Run đọc
// struct này trước khi mở cổng nào.
type Config struct {
	config.Base
	// DatabaseURL: chuỗi kết nối tới edr_integration_service bằng role
	// integration_service_runtime. Bắt buộc.
	DatabaseURL string `env:"EDR_INTEGRATION_SERVICE_DATABASE_URL,required"`
	// KafkaBrokers: địa chỉ Redpanda, cách nhau bằng dấu phẩy. TLS và danh tính đọc
	// từ các biến EDR_KAFKA_* chung. Bản này mới dùng để kiểm tài khoản bus; luồng
	// gửi cảnh báo tới SIEM sẽ đọc topic alert qua đây.
	KafkaBrokers []string `env:"EDR_INTEGRATION_SERVICE_KAFKA_BROKERS,required" envSeparator:","`
	// GRPCAddr: cổng gRPC nội bộ, chỉ API Gateway được gọi.
	GRPCAddr string `env:"EDR_INTEGRATION_SERVICE_GRPC_ADDR" envDefault:":8080"`
	// InternalCAFile, InternalCertFile, InternalKeyFile: CA nội bộ và chứng chỉ server
	// của dịch vụ, lấy từ volume danh tính riêng.
	InternalCAFile   string `env:"EDR_INTEGRATION_SERVICE_INTERNAL_CA_FILE" envDefault:"/etc/edr/internal-tls/ca.crt"`
	InternalCertFile string `env:"EDR_INTEGRATION_SERVICE_INTERNAL_CERT_FILE" envDefault:"/etc/edr/internal-tls/tls.crt"`
	InternalKeyFile  string `env:"EDR_INTEGRATION_SERVICE_INTERNAL_KEY_FILE" envDefault:"/etc/edr/internal-tls/tls.key"`
}

// Run là phần việc của dịch vụ, chạy trong khung app.Run: nạp danh tính mTLS → mở
// PostgreSQL → dựng client Redpanda → mở cổng gRPC → đăng ký kiểm tra sẵn sàng → chạy
// cổng gRPC tới khi có tín hiệu dừng.
//
// Tham số:
//   - ctx:       huỷ khi dịch vụ phải dừng.
//   - rt:        logger, health, registry metric do khung chạy cấp.
//   - cfg:       cấu hình đã đọc.
//   - kafkaOpts: TLS và danh tính SCRAM của tài khoản bus integration-service.
//
// Trả lỗi khi chứng chỉ nội bộ không dùng được, không mở được PostgreSQL hay cổng
// gRPC, hoặc cấu hình Kafka sai. Redpanda chưa tới được không làm dịch vụ thoát; chỉ
// cổng gRPC dừng bất thường mới trả lỗi, để tiến trình được khởi động lại.
func Run(ctx context.Context, rt *app.Runtime, cfg Config, kafkaOpts ...kgo.Opt) error {
	identity, err := mtls.Load(cfg.InternalCAFile, cfg.InternalCertFile, cfg.InternalKeyFile, Name)
	if err != nil {
		return err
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
	// Dựng client không mở kết nối nào; chỉ kiểm cấu hình (địa chỉ, TLS, SCRAM).
	bus, err := kgo.NewClient(append([]kgo.Opt{kgo.SeedBrokers(cfg.KafkaBrokers...)}, kafkaOpts...)...)
	if err != nil {
		return fmt.Errorf("cấu hình Redpanda: %w", err)
	}
	defer bus.Close() // Chạy sau workers.Wait ở dưới, khi không còn ai dùng client.
	var lc net.ListenConfig
	listener, err := lc.Listen(ctx, "tcp", cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("mở cổng gRPC Integration Service: %w", err)
	}
	defer func() { _ = listener.Close() }() // Serve thường đã đóng; dòng này cho nhánh lỗi trước đó.
	server := NewGRPCServer(NewStore(db), identity, rt.Log)

	// Cổng gRPC dừng bất thường thì các việc nền cũng phải dừng để Run trả về được.
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	identity.ObserveExpiry(ctx, rt.Log, rt.Metrics)
	rt.Health.Add("postgres", newStoreReadiness(db.PingContext, time.Now).Check)

	// Các việc nền cùng dừng khi ctx bị huỷ. Chờ tất cả xong rồi mới đóng client và
	// pool ở các defer phía trên.
	var workers sync.WaitGroup
	workers.Go(func() { checkBus(ctx, bus, rt.Log) })
	workers.Go(func() {
		<-ctx.Done()
		drain(server, cfg.DrainTimeout())
	})
	rt.Health.MarkReady()
	rt.Log.Info("Integration Service sẵn sàng", "grpc_addr", listener.Addr().String())

	serveErr := server.Serve(listener) // Chạy tới khi drain dừng server.
	stopping := ctx.Err() != nil       // Phải đọc trước khi tự gọi stop.
	stop()
	workers.Wait()
	if serveErr != nil && !errors.Is(serveErr, grpc.ErrServerStopped) || !stopping {
		return fmt.Errorf("cổng gRPC Integration Service dừng bất thường: %w", serveErr)
	}
	return nil
}

// checkBus hỏi Redpanda một lần lúc khởi động để báo sớm khi tài khoản bus, mật khẩu
// hay CA sai, thay vì đợi tới lúc bật SIEM mới biết. Chỉ ghi log: trang Tích hợp và
// cấu hình không phụ thuộc bus, nên kết quả không đụng tới /readyz.
func checkBus(ctx context.Context, bus *kgo.Client, log *slog.Logger) {
	call, cancel := context.WithTimeout(ctx, busCheckTimeout)
	defer cancel()
	switch err := bus.Ping(call); {
	case err == nil:
		log.InfoContext(ctx, "tài khoản bus dùng được")
	case ctx.Err() == nil: // Dịch vụ đang dừng thì lỗi là do huỷ, không phải do bus.
		log.WarnContext(ctx, "chưa nối được Redpanda bằng tài khoản bus", "err", err)
	}
}

// rpcPolicy là bảng RPC nào được dịch vụ nội bộ nào gọi. Chỉ API Gateway được gọi:
// nó là nơi duy nhất kiểm phiên và quyền của người dùng. RPC mới phải thêm vào bảng
// này, nếu không sẽ bị từ chối; test đơn vị của gói này báo khi thiếu.
func rpcPolicy() mtls.RPCPolicy {
	return mtls.RPCPolicy{
		integrationv1.IntegrationService_GetOverview_FullMethodName:      {mtls.APIGateway}, // Thẻ tình trạng.
		integrationv1.IntegrationService_GetSiemConfig_FullMethodName:    {mtls.APIGateway}, // Đọc cấu hình SIEM.
		integrationv1.IntegrationService_SaveSiemConfig_FullMethodName:   {mtls.APIGateway}, // Lưu, bật, tắt.
		integrationv1.IntegrationService_TestSiem_FullMethodName:         {mtls.APIGateway}, // Gửi bản thử.
		integrationv1.IntegrationService_StartSiemResend_FullMethodName:  {mtls.APIGateway}, // Gửi lại một khoảng.
		integrationv1.IntegrationService_CancelSiemResend_FullMethodName: {mtls.APIGateway}, // Huỷ lần gửi lại.
	}
}

// NewGRPCServer dựng cổng gRPC mTLS của Integration Service. Run và test tích hợp
// cùng dùng hàm này, để test đi qua đúng phép kiểm quyền của bản chạy thật.
//
// Tham số:
//   - store:    kho của dịch vụ, đã chạy migration.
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
	)
	integrationv1.RegisterIntegrationServiceServer(server, NewServer(store, log))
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
