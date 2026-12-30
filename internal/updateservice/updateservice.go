// Package updateservice là container Update Service (06.20): giữ kho gói cập nhật (gói
// Agent, bộ nhận diện, gói luật) và khoá công khai để kiểm gói. API Gateway gọi nó qua
// gRPC; Agent tải gói thẳng từ Agent Gateway, không qua đây.
//
// Bản này mở kho, đọc khoá công khai, trả danh sách gói cho trang Gói cập nhật, nhập gói, soát
// kho, khoá gói khi gỡ khoá ký, xoá gói, báo danh mục cho Agent Management và giao gói luật cho
// Detection engine.
package updateservice

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/auditcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
	"github.com/duongbui234/edr-server-go/internal/updateservice/store"
)

const (
	// Name là tên dịch vụ trong log, metric, kiểm toán, SAN của chứng chỉ nội bộ và
	// tài khoản bus.
	Name = mtls.UpdateService
	// DatabaseEnv là biến môi trường giữ chuỗi kết nối, dùng cho cả dịch vụ (role
	// runtime) và lệnh migrate (role migration).
	DatabaseEnv = "EDR_UPDATE_SERVICE_DATABASE_URL"

	// busCheckTimeout là hạn của lần hỏi Redpanda lúc khởi động.
	busCheckTimeout = 10 * time.Second
)

// Config là cấu hình của Update Service: phần chung cộng biến riêng (06.20 mục 14).
// app.Run đọc struct này trước khi mở cổng nào.
type Config struct {
	config.Base
	// DatabaseURL: chuỗi kết nối tới edr_update_service bằng role update_service_runtime.
	// Bắt buộc.
	DatabaseURL string `env:"EDR_UPDATE_SERVICE_DATABASE_URL,required"`
	// KafkaBrokers: địa chỉ Redpanda, cách nhau bằng dấu phẩy. TLS và danh tính đọc từ các
	// biến EDR_KAFKA_* chung. Chỉ dùng để gửi bản sao kiểm toán lên topic audit.
	KafkaBrokers []string `env:"EDR_UPDATE_SERVICE_KAFKA_BROKERS,required" envSeparator:","`
	// GRPCAddr: cổng gRPC nội bộ, chỉ API Gateway gọi được.
	GRPCAddr string `env:"EDR_UPDATE_SERVICE_GRPC_ADDR" envDefault:":8080"`
	// InternalCAFile, InternalCertFile, InternalKeyFile: CA nội bộ và chứng chỉ server
	// của dịch vụ, lấy từ volume danh tính riêng.
	InternalCAFile   string `env:"EDR_UPDATE_SERVICE_INTERNAL_CA_FILE" envDefault:"/etc/edr/internal-tls/ca.crt"`
	InternalCertFile string `env:"EDR_UPDATE_SERVICE_INTERNAL_CERT_FILE" envDefault:"/etc/edr/internal-tls/tls.crt"`
	InternalKeyFile  string `env:"EDR_UPDATE_SERVICE_INTERNAL_KEY_FILE" envDefault:"/etc/edr/internal-tls/tls.key"`
	// InternalClientCertFile, InternalClientKeyFile: cặp khoá để GỌI Agent Management và Detection engine;
	// cặp ở trên chỉ dùng làm server.
	InternalClientCertFile string `env:"EDR_UPDATE_SERVICE_INTERNAL_CLIENT_CERT_FILE" envDefault:"/etc/edr/internal-tls/client/tls.crt"`
	InternalClientKeyFile  string `env:"EDR_UPDATE_SERVICE_INTERNAL_CLIENT_KEY_FILE" envDefault:"/etc/edr/internal-tls/client/tls.key"`
	// AgentManagementAddr: địa chỉ gRPC của Agent Management, nơi giữ danh mục phiên bản và quyết gói nào
	// được xoá. Bắt buộc: thiếu nó thì gói nhập vào không bao giờ chọn làm đích được.
	AgentManagementAddr string `env:"EDR_UPDATE_SERVICE_AGENT_MANAGEMENT_ADDR,required"`
	// DetectionEngineAddr: địa chỉ gRPC của Detection engine, nơi kiểm và áp dụng gói luật. Bắt buộc: thiếu
	// nó thì gói luật nhập vào không bao giờ xem trước được.
	DetectionEngineAddr string `env:"EDR_UPDATE_SERVICE_DETECTION_ENGINE_ADDR,required"`
	// StoreDir: gốc của kho gói, là volume package-store. Không ghi được thì không khởi động.
	StoreDir string `env:"EDR_UPDATE_SERVICE_STORE_DIR" envDefault:"/srv/edr/packages"`
	// TrustedKeysDir: thư mục khoá công khai, có ba thư mục con agent, content, rules (mục 5).
	// Đọc một lần lúc khởi động; đổi khoá thì khởi động lại. Không tuyến nào ghi vào đây.
	TrustedKeysDir string `env:"EDR_UPDATE_SERVICE_TRUSTED_KEYS_DIR" envDefault:"/etc/edr/package-keys"`
	// MinFreeBytes: chỗ phải còn trống trên volume sau khi nhập gói; phải dương. Đĩa đầy
	// kéo PostgreSQL và Redpanda cùng máy dừng theo, nên phần gói nào làm chỗ trống xuống dưới
	// mức này thì bị từ chối với PACKAGE_STORE_FULL.
	MinFreeBytes uint64 `env:"EDR_UPDATE_SERVICE_MIN_FREE_BYTES" envDefault:"5368709120"`
}

// validate kiểm các biến mà thư viện đọc cấu hình không tự kiểm, trước khi mở gì. Số âm
// đã bị thư viện từ chối vì trường là số không dấu.
func (cfg Config) validate() error {
	if cfg.MinFreeBytes == 0 {
		return errors.New("EDR_UPDATE_SERVICE_MIN_FREE_BYTES phải lớn hơn 0")
	}
	return nil
}

// Run là phần việc của dịch vụ, chạy trong khung app.Run: kiểm cấu hình → đọc khoá công
// khai → mở kho gói → nạp danh tính mTLS và kết nối tới Agent Management, Detection engine → mở
// PostgreSQL → dựng client Redpanda và vòng gửi kiểm toán → giữ cổng gRPC → đăng ký kiểm tra sẵn
// sàng → tính lại tình trạng các gói → chạy cổng gRPC tới khi có tín hiệu dừng. Lượt nhận dở, thư
// mục cần băm và gói đang xoá được làm nốt sau khi cổng đã mở (06.20 mục 7.4 và 8.4).
//
// Tham số:
//   - ctx:       huỷ khi dịch vụ phải dừng.
//   - rt:        logger, health, registry metric do khung chạy cấp.
//   - cfg:       cấu hình đã đọc.
//   - kafkaOpts: TLS và danh tính SCRAM của tài khoản bus update-service.
//
// Trả lỗi khi một biến cấu hình sai, không có thư mục khoá, kho không ghi được, chứng chỉ
// nội bộ không dùng được, không mở được PostgreSQL hay cổng gRPC, hoặc cấu hình Kafka sai.
// Tệp khoá hỏng, loại gói chưa có khoá, hay Redpanda, Agent Management và Detection engine chưa tới được không làm
// dịch vụ thoát. Sau khi đã chạy, chỉ cổng gRPC dừng bất thường mới trả lỗi, để tiến trình được
// khởi động lại.
func Run(ctx context.Context, rt *app.Runtime, cfg Config, kafkaOpts ...kgo.Opt) error {
	if err := cfg.validate(); err != nil {
		return err
	}
	// Đọc khoá trước mọi thứ khác: thiếu thư mục khoá là lỗi gắn volume, người vận hành cần
	// thấy đúng lỗi đó thay vì lỗi của kho hay database.
	keys, err := packagecontract.LoadTrustedKeys(cfg.TrustedKeysDir)
	if err != nil {
		return fmt.Errorf("EDR_UPDATE_SERVICE_TRUSTED_KEYS_DIR: %w", err)
	}
	logTrustedKeys(ctx, rt.Log, keys)
	files, err := store.Open(cfg.StoreDir)
	if err != nil {
		return fmt.Errorf("EDR_UPDATE_SERVICE_STORE_DIR: %w", err)
	}
	defer func() {
		if err := files.Close(); err != nil {
			rt.Log.Warn("đóng kho gói", "err", err)
		}
	}()
	identity, err := mtls.Load(cfg.InternalCAFile, cfg.InternalCertFile, cfg.InternalKeyFile, Name)
	if err != nil {
		return err
	}
	caller, err := mtls.Load(cfg.InternalCAFile, cfg.InternalClientCertFile, cfg.InternalClientKeyFile, Name)
	if err != nil {
		return fmt.Errorf("cặp khoá gọi Agent Management và Detection engine (ca provision-internal cấp): %w", err)
	}
	// Chưa nối ngay: một bên nhận chưa lên thì trang vẫn mở được và vẫn nhập được gói.
	agentManagement, err := caller.Dial(cfg.AgentManagementAddr, mtls.AgentManagement)
	if err != nil {
		return fmt.Errorf("EDR_UPDATE_SERVICE_AGENT_MANAGEMENT_ADDR: %w", err)
	}
	defer func() { _ = agentManagement.Close() }() // Chạy sau khi vòng báo đã dừng.
	detectionEngine, err := caller.Dial(cfg.DetectionEngineAddr, mtls.DetectionEngine)
	if err != nil {
		return fmt.Errorf("EDR_UPDATE_SERVICE_DETECTION_ENGINE_ADDR: %w", err)
	}
	defer func() { _ = detectionEngine.Close() }() // Như trên.
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			rt.Log.Warn("đóng PostgreSQL", "err", err)
		}
	}()
	// Dựng client không mở kết nối nào; chỉ kiểm cấu hình (địa chỉ, TLS, SCRAM). Client
	// này gửi bản sao kiểm toán lên topic audit (06.23 mục 8), và là việc duy nhất tài khoản
	// bus này được làm.
	bus, err := kgo.NewClient(append([]kgo.Opt{
		kgo.SeedBrokers(cfg.KafkaBrokers...),     // Redpanda của EDR.
		kgo.RequiredAcks(kgo.AllISRAcks()),       // Chỉ xoá dòng chờ khi mọi bản sao đồng bộ đã ghi.
		kgo.AllowIdempotentProduceCancellation(), // Dừng được khi broker treo; dòng chưa xác nhận gửi lại sau.
	}, kafkaOpts...)...)
	if err != nil {
		return fmt.Errorf("cấu hình Redpanda: %w", err)
	}
	defer bus.Close() // Chạy sau workers.Wait ở dưới, khi không còn ai dùng client.
	auditCopies, err := audit.NewSender(db, bus, auditcontract.NewRecord, auditcontract.NewWatermark(Name), rt.Log, rt.Metrics)
	if err != nil {
		return err
	}
	var lc net.ListenConfig
	listener, err := lc.Listen(ctx, "tcp", cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("mở cổng gRPC Update Service: %w", err)
	}
	defer func() { _ = listener.Close() }() // Serve thường đã đóng; dòng này cho nhánh lỗi trước đó.
	packages := NewPackages(db)
	// Hai vòng báo là hai goroutine riêng: một bên nhận dừng không làm bên kia nhận chậm.
	ruleSync := NewRuleSync(packages, dev1.NewRulePackageServiceClient(detectionEngine), RuleSyncOptions{
		Log:     rt.Log,     // Logger đã gắn tên dịch vụ.
		Metrics: rt.Metrics, // Registry của tiến trình.
		Now:     time.Now,   // Đồng hồ thật.
	})
	catalog := NewCatalogSync(packages, am.NewPackageCatalogServiceClient(agentManagement), CatalogSyncOptions{
		Log:     rt.Log,     // Logger đã gắn tên dịch vụ.
		Metrics: rt.Metrics, // Registry của tiến trình.
		Now:     time.Now,   // Đồng hồ thật.
	})
	importer, err := NewImporter(packages, files, ImporterOptions{
		Log:          rt.Log,                                     // Logger đã gắn tên dịch vụ.
		Metrics:      rt.Metrics,                                 // Registry của tiến trình.
		Recorder:     audit.New(Name, rt.Log, rt.Metrics),        // Ghi vào audit_events, trigger xếp bản sao để gửi.
		TrustedKeys:  keys,                                       // Khoá đọc ở trên.
		MinFreeBytes: cfg.MinFreeBytes,                           // Kiểm trước mỗi phần.
		Now:          time.Now,                                   // Đồng hồ thật; test tiêm đồng hồ riêng.
		Changed:      func() { catalog.Wake(); ruleSync.Wake() }, // Đánh thức mọi vòng báo.
	})
	if err != nil {
		return err
	}
	server := NewGRPCServer(packages, files, importer, identity, ServerOptions{
		Log:          rt.Log,           // Logger đã gắn tên dịch vụ.
		TrustedKeys:  keys,             // Khoá đọc ở trên; giữ nguyên tới khi khởi động lại.
		MinFreeBytes: cfg.MinFreeBytes, // Trang so với chỗ trống.
		Rules:        ruleSync,         // Trang cảnh báo khi quá lâu chưa báo được.
		Catalog:      catalog,          // Trang cảnh báo khi quá lâu chưa báo được.
	})
	observeStore(rt.Metrics, files)

	// Cổng gRPC dừng bất thường thì các việc nền cũng phải dừng để Run trả về được.
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	identity.ObserveExpiry(ctx, rt.Log, rt.Metrics, caller) // Báo cặp khoá nào hết hạn sớm nhất.
	rt.Health.Add("postgres", db.PingContext)               // Không đọc được kho thì không phục vụ được gì (mục 13).

	// Các việc nền cùng dừng khi ctx bị huỷ. Chờ tất cả xong rồi mới đóng client và pool ở
	// các defer phía trên.
	var workers sync.WaitGroup
	workers.Go(func() { checkBus(ctx, bus, rt.Log) })
	// Redpanda chưa lên thì bản sao kiểm toán nằm chờ trong database, không ảnh hưởng trang.
	workers.Go(func() { auditCopies.Run(ctx) })
	workers.Go(func() { importer.Run(ctx) })
	workers.Go(func() { ruleSync.Run(ctx, importer) })
	workers.Go(func() { catalog.Run(ctx, importer) })
	workers.Go(func() {
		<-ctx.Done()
		drain(server, cfg.DrainTimeout())
	})
	// Chỉ đọc phần đầu và cỡ tệp nên xong rất nhanh. Chờ để trang không hiện "dùng được" cho gói
	// đã mất tệp trong lúc dịch vụ dừng.
	select {
	case <-importer.Ready():
	case <-ctx.Done(): // Serve ở dưới trả về ngay.
	}
	rt.Health.MarkReady()
	rt.Log.Info("Update Service sẵn sàng", "grpc_addr", listener.Addr().String())

	serveErr := server.Serve(listener) // Chạy tới khi drain dừng server.
	stopping := ctx.Err() != nil       // Phải đọc trước khi tự gọi stop.
	stop()
	workers.Wait()
	if serveErr != nil && !errors.Is(serveErr, grpc.ErrServerStopped) || !stopping {
		return fmt.Errorf("cổng gRPC Update Service dừng bất thường: %w", serveErr)
	}
	return nil
}

// logTrustedKeys ghi lúc khởi động server đang tin khoá nào, để người vận hành đối chiếu
// sau khi đổi khoá (mục 5). Tệp bị bỏ qua và loại chưa có khoá ghi ở mức cảnh báo: dịch vụ
// vẫn chạy nên không ai thấy nếu không đọc log.
//
// keys: kết quả đọc thư mục khoá. Mã khoá và tên tệp không phải bí mật.
func logTrustedKeys(ctx context.Context, log *slog.Logger, keys packagecontract.TrustedKeys) {
	for _, ignored := range keys.Ignored() {
		log.WarnContext(ctx, "không tin tệp khoá công khai", "file", ignored.File, "reason", ignored.Reason)
	}
	for _, kind := range packagecontract.Kinds() {
		ids := keyIDs(keys, kind)
		if len(ids) == 0 {
			log.WarnContext(ctx, "chưa có khoá công khai cho loại gói này", "kind", string(kind))
			continue
		}
		log.InfoContext(ctx, "khoá công khai đang tin", "kind", string(kind), "key_ids", ids)
	}
}

// keyIDs trả các mã khoá đang tin của một loại gói, dạng 16 ký tự hex, theo tên tệp.
func keyIDs(keys packagecontract.TrustedKeys, kind packagecontract.Kind) []string {
	var ids []string
	for _, key := range keys.For(kind) {
		ids = append(ids, key.ID.String())
	}
	return ids
}

// observeStore đăng ký số đo chỗ trống của kho. Prometheus đọc lúc nào thì hỏi hệ tệp lúc
// đó. Dưới 10 GB là cần chú ý (mục 14).
func observeStore(metrics prometheus.Registerer, files *store.Store) {
	metrics.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "edr_update_store_free_bytes",
		Help: "Số byte còn ghi được trên volume kho gói; NaN khi không đọc được.",
	}, func() float64 {
		free, err := files.FreeBytes()
		if err != nil {
			return math.NaN() // Không phải 0: 0 sẽ báo động nhầm là đĩa đầy.
		}
		return float64(free)
	}))
}

// checkBus hỏi Redpanda một lần lúc khởi động để báo sớm khi tài khoản bus, mật khẩu hay
// CA sai. Chỉ ghi log: trang Gói cập nhật không phụ thuộc bus, nên kết quả không đụng tới
// /readyz.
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

// rpcPolicy là bảng RPC nào được dịch vụ nội bộ nào gọi. Chỉ API Gateway: nó là nơi duy
// nhất kiểm phiên và quyền của người dùng (06.20 mục 3). RPC mới phải thêm vào bảng này,
// nếu không sẽ bị từ chối; test đơn vị của gói này báo khi thiếu.
func rpcPolicy() mtls.RPCPolicy {
	return mtls.RPCPolicy{
		updatev1.PackageAdminService_ListPackages_FullMethodName:  {mtls.APIGateway}, // Trang Gói cập nhật.
		updatev1.PackageAdminService_BeginUpload_FullMethodName:   {mtls.APIGateway}, // Mở lượt tải lên.
		updatev1.PackageAdminService_AppendUpload_FullMethodName:  {mtls.APIGateway}, // Gửi một phần của gói.
		updatev1.PackageAdminService_GetUpload_FullMethodName:     {mtls.APIGateway}, // Hỏi tiến độ.
		updatev1.PackageAdminService_CancelUpload_FullMethodName:  {mtls.APIGateway}, // Huỷ lượt đang nhận.
		updatev1.PackageAdminService_RemovePackage_FullMethodName: {mtls.APIGateway}, // Xoá gói.
	}
}

// NewGRPCServer dựng cổng gRPC mTLS của Update Service. Run và test tích hợp cùng dùng hàm
// này, để test đi qua đúng phép kiểm quyền của bản chạy thật.
//
// Tham số:
//   - packages: kho PostgreSQL của dịch vụ, đã chạy migration.
//   - files:    kho tệp đã mở.
//   - importer: phần nhập gói trên hai kho đó. Bên gọi tự chạy importer.Run.
//   - identity: chứng chỉ server của dịch vụ và Internal CA, từ mtls.Load.
//   - options:  logger, khoá đang tin, chỗ phải còn trống.
//
// Trả server chưa lắng nghe; phía gọi gọi Serve và Stop hoặc GracefulStop.
func NewGRPCServer(packages *Packages, files *store.Store, importer *Importer, identity *mtls.Identity, options ServerOptions) *grpc.Server {
	policy := rpcPolicy()
	server := grpc.NewServer(
		grpc.Creds(credentials.NewTLS(identity.ServerTLS(mtls.APIGateway))), // Từ chối danh tính khác ngay ở bước bắt tay.
		grpc.UnaryInterceptor(policy.Unary()),                               // Kiểm từng RPC đơn.
		grpc.StreamInterceptor(policy.Stream()),                             // Chưa có RPC luồng, nhưng thêm vào thì vẫn bị kiểm.
		grpc.MaxRecvMsgSize(contract.MaxMessageBytes),                       // Vừa một phần 4 MiB cộng danh tính người gọi; mặc định của gRPC thiếu chỗ cho phần sau.
	)
	updatev1.RegisterPackageAdminServiceServer(server, newServer(packages, files, importer, options))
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
