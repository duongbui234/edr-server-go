// Package identityaccess sở hữu tài khoản, phiên người dùng và cấu hình bảo mật Web Console.
package identityaccess

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health"
	healthv1 "google.golang.org/grpc/health/grpc_health_v1"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/auditcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// Name là tên service trong log, trace, Compose và SAN nội bộ.
const Name = mtls.IdentityAccess

// Config chứa biến môi trường khung chạy đọc trước khi mở cổng.
type Config struct {
	config.Base
	// DatabaseURL kết nối database edr_identity_access bằng role runtime.
	DatabaseURL string `env:"EDR_IDENTITY_ACCESS_DATABASE_URL,required"`
	// GRPCAddr là cổng mTLS nội bộ mà API Gateway được phép gọi.
	GRPCAddr string `env:"EDR_IDENTITY_ACCESS_GRPC_ADDR" envDefault:":8080"`
	// InternalCAFile chứa CA dùng để kiểm chứng chỉ client API Gateway.
	InternalCAFile string `env:"EDR_IDENTITY_ACCESS_INTERNAL_CA_FILE" envDefault:"/etc/edr/internal-tls/ca.crt"`
	// InternalCertFile chứa chứng chỉ Identity & Access do Internal CA cấp.
	InternalCertFile string `env:"EDR_IDENTITY_ACCESS_INTERNAL_CERT_FILE" envDefault:"/etc/edr/internal-tls/tls.crt"`
	// InternalKeyFile chứa khoá riêng tương ứng, mount chỉ đọc ở runtime.
	InternalKeyFile string `env:"EDR_IDENTITY_ACCESS_INTERNAL_KEY_FILE" envDefault:"/etc/edr/internal-tls/tls.key"`
	// ConsoleOrigin là origin HTTPS của Web Console mà IAM tin cậy.
	ConsoleOrigin string `env:"EDR_IDENTITY_ACCESS_CONSOLE_ORIGIN" envDefault:"https://127.0.0.1"`
	// KafkaBrokers là danh sách host:port của Redpanda, phân tách bởi dấu phẩy,
	// nơi worker outbox gửi cảnh báo khoá tài khoản lên topic alert (ADR 0005).
	KafkaBrokers []string `env:"EDR_IDENTITY_ACCESS_KAFKA_BROKERS,required" envSeparator:","`
	// GroupScopeFixture bật đọc bảng fixture giới hạn nhóm iam_user_group_scope
	// trong Check. Chỉ lab nghiệm thu (lab-events, lab-console) đặt true; mặc
	// định false nên bộ cài sản phẩm không có đường thu hẹp phạm vi qua SQL
	// (quyết định điều phối 20/12/2026, 06.23 việc mở 10).
	GroupScopeFixture bool `env:"EDR_IDENTITY_ACCESS_GROUP_SCOPE_FIXTURE" envDefault:"false"`
}

// Run mở DB, xác thực danh tính nội bộ, ghi mốc bật kiểm toán, chạy vòng gửi
// cảnh báo, bên đọc topic audit và lượt dọn phiên hết hạn rồi mới báo sẵn sàng. ctx do app huỷ khi dừng, rt cấp log/health/metric và cfg đã đọc
// từ môi trường. Trả lỗi nếu DB, mTLS, listener, gRPC hoặc mốc kiểm toán lỗi.
// kafkaOpts chứa TLS và danh tính Redpanda do lệnh chạy service nạp.
func Run(ctx context.Context, rt *app.Runtime, cfg Config, kafkaOpts ...kgo.Opt) error {
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	id, err := mtls.Load(cfg.InternalCAFile, cfg.InternalCertFile, cfg.InternalKeyFile, Name)
	if err != nil {
		return err
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("mở cổng gRPC nội bộ: %w", err)
	}
	defer func() { _ = ln.Close() }()

	recorder := audit.New(Name, rt.Log, rt.Metrics)
	if err := recorder.Record(ctx, db, auditLifecycle("audit.enable")); err != nil {
		return err
	}
	id.ObserveExpiry(ctx, rt.Log, rt.Metrics)
	producer, err := newAlertProducer(cfg.KafkaBrokers, kafkaOpts...)
	if err != nil {
		return fmt.Errorf("cấu hình gửi cảnh báo: %w", err)
	}
	defer producer.Close()
	unsendable := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "edr_identity_access_unsendable_alerts_total", // Dòng outbox cảnh báo bị bỏ qua vì không dựng được bản tin.
		Help: "Number of alert outbox rows skipped because no message could be built from them.",
	})
	if err := rt.Metrics.Register(unsendable); err != nil {
		return fmt.Errorf("đăng ký bộ đếm cảnh báo không gửi được: %w", err)
	}
	// Worker gửi bù chạy tới khi ctx bị huỷ; dòng chưa gửi nằm lại trong DB.
	workerCtx, stopWorker := context.WithCancel(ctx)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		runAlertPublisher(workerCtx, db, producer, rt.Log, unsendable)
	}()
	defer func() {
		stopWorker()
		<-workerDone
	}()

	// Bên đọc topic audit đưa bản sao kiểm toán của service khác vào kho gom
	// (06.23 mục 8.6). Nó dừng cùng lúc gRPC bắt đầu rút, trong cùng hạn.
	intake, err := NewAuditIntake(db, AuditIntakeOptions{
		Brokers:      cfg.KafkaBrokers,           // Cùng Redpanda với topic alert.
		Topic:        auditcontract.Topic,        // Do redpanda-config tạo.
		Group:        auditcontract.ArchiveGroup, // ACL chỉ cho identity-access dùng tên này.
		Kafka:        kafkaOpts,                  // TLS và danh tính SCRAM của service.
		LeaveTimeout: cfg.DrainTimeout(),         // Phần còn lại của hạn dừng dành cho mốc audit.disable.
		Log:          rt.Log,
		Metrics:      rt.Metrics,
		Now:          time.Now, // Cùng đồng hồ với NewAuthServer, nơi xét nơi đang trễ.
	})
	if err != nil {
		return err
	}
	intakeDone := make(chan struct{})
	intakeCtx, stopIntake := context.WithCancel(ctx)
	go func() {
		defer close(intakeDone)
		intake.Run(intakeCtx)
	}()
	defer func() {
		stopIntake() // Thoát sớm vì lỗi cũng phải chờ bên đọc trước khi đóng database.
		<-intakeDone
	}()

	policy := gatewayPolicy()
	srv := grpc.NewServer(
		grpc.Creds(credentials.NewTLS(id.ServerTLS(mtls.APIGateway))),
		grpc.UnaryInterceptor(policy.Unary()),
		grpc.StreamInterceptor(policy.Stream()),
	)
	defer srv.Stop()
	probes := health.NewServer()
	healthv1.RegisterHealthServer(srv, probes)
	var opts []Option
	if cfg.GroupScopeFixture {
		// Ghi log để người vận hành thấy ngay khi cấu hình lab lọt vào môi
		// trường khác: Check sẽ thu hẹp phạm vi theo bảng fixture.
		rt.Log.Warn("đang bật fixture giới hạn nhóm của lab nghiệm thu")
		opts = append(opts, WithGroupScopeFixture())
	}
	auth := NewAuthServer(NewStore(db, recorder), cfg.ConsoleOrigin, opts...)
	iam.RegisterIdentityAccessServiceServer(srv, auth)

	// Lượt dọn đóng phiên bỏ không đã quá hạn (06.23 mục 8.8). Nó dùng chung
	// đồng hồ với Check và dừng cùng ctx; lô đang chạy lúc dừng được rollback.
	sweepTicker := time.NewTicker(SessionSweepEvery)
	defer sweepTicker.Stop()
	sweepDone := make(chan struct{})
	sweepCtx, stopSweep := context.WithCancel(ctx)
	go func() {
		defer close(sweepDone)
		auth.RunSessionSweep(sweepCtx, sweepTicker.C, rt.Log)
	}()
	defer func() {
		stopSweep() // Thoát sớm vì lỗi cũng phải chờ lượt dọn trước khi đóng database.
		<-sweepDone
	}()

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()
	rt.Health.Add("postgres", db.PingContext)
	rt.Health.MarkReady()
	rt.Log.Info("Identity & Access sẵn sàng", "grpc_addr", ln.Addr().String())

	select {
	case err := <-serveErr:
		return fmt.Errorf("gRPC nội bộ dừng bất thường: %w", err)
	case <-ctx.Done():
	}
	probes.Shutdown()
	drained := make(chan struct{})
	go func() {
		srv.GracefulStop()
		close(drained)
	}()
	select {
	case <-drained:
	case <-time.After(cfg.DrainTimeout()):
		srv.Stop()
	}
	<-intakeDone // Đã bị huỷ cùng ctx và tự giới hạn việc rời group.
	<-sweepDone  // Cũng đã bị huỷ cùng ctx; chờ để mốc audit.disable là bản ghi cuối.

	// Chừa phần còn lại của hạn dừng để ghi mốc tắt sau khi hết RPC đang chạy.
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout-cfg.DrainTimeout())
	defer cancel()
	auditErr := recorder.Record(stopCtx, db, auditLifecycle("audit.disable"))
	if err := <-serveErr; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return errors.Join(fmt.Errorf("dừng gRPC nội bộ: %w", err), auditErr)
	}
	return auditErr
}

// auditLifecycle tạo bằng chứng hệ thống với action bật hoặc tắt kiểm toán.
func auditLifecycle(action string) audit.Event {
	return audit.Event{
		EventType:  "audit_lifecycle",
		ActorType:  "system",
		ActorID:    Name, // Danh tính của tiến trình đang bật/tắt hệ thống kiểm toán.
		Action:     action,
		ObjectType: "audit",
		ObjectID:   Name, // Chỉ hệ thống kiểm toán thuộc Identity & Access.
		Outcome:    "success",
		RequestID:  uuid.New(),
	}
}

// gatewayPolicy là bảng quyền mTLS của cổng gRPC: chỉ API Gateway được gọi mọi
// RPC của IdentityAccessService, cả loại stream, và health. RPC không có trong
// bảng bị từ chối.
func gatewayPolicy() mtls.RPCPolicy {
	desc := &iam.IdentityAccessService_ServiceDesc
	policy := mtls.RPCPolicy{healthv1.Health_Check_FullMethodName: {mtls.APIGateway}}
	for _, method := range desc.Methods {
		policy["/"+desc.ServiceName+"/"+method.MethodName] = []string{mtls.APIGateway}
	}
	for _, stream := range desc.Streams {
		policy["/"+desc.ServiceName+"/"+stream.StreamName] = []string{mtls.APIGateway}
	}
	return policy
}
