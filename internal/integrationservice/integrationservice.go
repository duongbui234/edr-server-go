// Package integrationservice là container Integration Service (06.22): nơi duy nhất
// của EDR Server nối ra hệ thống của tổ chức (SIEM; đợt sau là máy chủ thư và nguồn
// IoC). API Gateway gọi nó qua gRPC để đọc tình trạng và sửa cấu hình.
//
// Bản này khai, bật và gửi thử được đích SIEM, gửi mọi cảnh báo tới đó, và gửi lại phần
// SIEM chưa xác nhận sau khi kết nối đứt, ghi khoảng SIEM tắt và gửi lại bằng tay một
// khoảng. Khi việc gửi hỏng quá lâu hay bản tin chờ sắp mất, nó phát cảnh báo hệ thống.
// Với email, bản này khai, bật, gửi thử và thăm dò máy chủ, nhận cảnh báo đã khớp quy tắc từ
// Alert Management và gửi thư cho người nhận, cho xem lịch sử gửi cùng tình trạng theo quy
// tắc, và dọn lịch sử quá 30 ngày.
package integrationservice

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // Image không có /usr/share/zoneinfo: nhúng bảng múi giờ vào tệp chạy.

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	detectionv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/auditcontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
	"github.com/duongbui234/edr-server-go/internal/platform/secretbox"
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
	// siemGroup là consumer group của luồng gửi SIEM, chỉ để xem độ trễ; vị trí thật nằm
	// trong PostgreSQL. Tên cố định: ACL của Redpanda cấp đúng tên này.
	siemGroup = "edr-integration-service-siem-v1"
)

// Config là cấu hình của Integration Service: phần chung cộng biến riêng. app.Run đọc
// struct này trước khi mở cổng nào.
type Config struct {
	config.Base
	// DatabaseURL: chuỗi kết nối tới edr_integration_service bằng role
	// integration_service_runtime. Bắt buộc.
	DatabaseURL string `env:"EDR_INTEGRATION_SERVICE_DATABASE_URL,required"`
	// KafkaBrokers: địa chỉ Redpanda, cách nhau bằng dấu phẩy. TLS và danh tính đọc
	// từ các biến EDR_KAFKA_* chung. Luồng gửi SIEM đọc topic alert qua đây; bản sao
	// kiểm toán gửi lên topic audit.
	KafkaBrokers []string `env:"EDR_INTEGRATION_SERVICE_KAFKA_BROKERS,required" envSeparator:","`
	// GRPCAddr: cổng gRPC nội bộ. API Gateway gọi các RPC cấu hình và tình trạng; Alert
	// Management giao cảnh báo cần gửi email.
	GRPCAddr string `env:"EDR_INTEGRATION_SERVICE_GRPC_ADDR" envDefault:":8080"`
	// InternalCAFile, InternalCertFile, InternalKeyFile: CA nội bộ và chứng chỉ server
	// của dịch vụ, lấy từ volume danh tính riêng.
	InternalCAFile   string `env:"EDR_INTEGRATION_SERVICE_INTERNAL_CA_FILE" envDefault:"/etc/edr/internal-tls/ca.crt"`
	InternalCertFile string `env:"EDR_INTEGRATION_SERVICE_INTERNAL_CERT_FILE" envDefault:"/etc/edr/internal-tls/tls.crt"`
	InternalKeyFile  string `env:"EDR_INTEGRATION_SERVICE_INTERNAL_KEY_FILE" envDefault:"/etc/edr/internal-tls/tls.key"`
	// SecretKeyDir: thư mục tệp khoá 32 byte mã hoá bí mật của kết nối ra ngoài, ở
	// volume riêng ngoài database (Q39). Job "secret-key init" tạo tệp.
	SecretKeyDir string `env:"EDR_INTEGRATION_SERVICE_SECRET_KEY_DIR" envDefault:"/etc/edr/integration-key"`
	// SecretKeyVersion: tên tệp khoá (không kèm .key) dùng cho bí mật lưu mới. Bí mật
	// cũ vẫn mở bằng phiên bản đã ghi cạnh nó.
	SecretKeyVersion string `env:"EDR_INTEGRATION_SERVICE_SECRET_KEY_VERSION" envDefault:"v1"`
	// SyslogHostname: trường HOSTNAME của mọi dòng gửi tới SIEM, để SIEM biết dòng đến
	// từ bản cài nào. 1–255 ký tự ASCII in được, không dấu cách (RFC 5424).
	SyslogHostname string `env:"EDR_INTEGRATION_SERVICE_SYSLOG_HOSTNAME" envDefault:"edr-server"`
	// BlockedCIDRs: dải không được nối tới, thêm vào những gì dịch vụ tự nhận ra (06.22
	// mục 4.2), cách nhau bằng dấu phẩy. Dùng cho địa chỉ khác của máy chủ EDR.
	BlockedCIDRs []string `env:"EDR_INTEGRATION_SERVICE_BLOCKED_CIDRS" envSeparator:","`
	// ConsoleOrigin: địa chỉ Web Console, cùng biến với API Gateway. Tên máy của nó bị chặn
	// nối tới (chính là máy chủ EDR), và là tên EHLO, Message-ID, gốc liên kết trong thư.
	// Rỗng thì bỏ phần chặn đó và không bật được việc gửi email.
	ConsoleOrigin string `env:"EDR_API_GATEWAY_ORIGIN"`
	// DetectionEngineAddr: địa chỉ gRPC của Detection engine, nơi vòng kéo giao danh sách IoC
	// của nguồn (06.22 mục 39.4). Rỗng thì nguồn vẫn khai, kéo thử và bật được, nhưng mọi lượt
	// kéo báo DETECTION_UNAVAILABLE.
	DetectionEngineAddr string `env:"EDR_INTEGRATION_SERVICE_DETECTION_ENGINE_ADDR"`
	// InternalClientCertFile, InternalClientKeyFile: cặp khoá để GỌI Detection engine; cặp ở trên
	// chỉ dùng làm server. Chỉ đọc khi DetectionEngineAddr khác rỗng.
	InternalClientCertFile string `env:"EDR_INTEGRATION_SERVICE_INTERNAL_CLIENT_CERT_FILE" envDefault:"/etc/edr/internal-tls/client/tls.crt"`
	InternalClientKeyFile  string `env:"EDR_INTEGRATION_SERVICE_INTERNAL_CLIENT_KEY_FILE" envDefault:"/etc/edr/internal-tls/client/tls.key"`
	// Timezone: tên múi giờ IANA của giờ ghi trong thư email (06.22 mục 28) và của lượt kéo toàn
	// bộ nguồn IoC lúc 01:00 (mục 39.3). Sai thì không khởi động. Rỗng hay không đặt là Asia/Ho_Chi_Minh.
	Timezone string `env:"EDR_INTEGRATION_SERVICE_TIMEZONE" envDefault:"Asia/Ho_Chi_Minh"`
}

// validate kiểm các biến mà thư viện đọc cấu hình không tự kiểm, trước khi mở gì.
func (cfg Config) validate() error {
	if err := secretbox.Check(cfg.SecretKeyDir, cfg.SecretKeyVersion); err != nil {
		return fmt.Errorf("EDR_INTEGRATION_SERVICE_SECRET_KEY_DIR, _VERSION: %w", err)
	}
	host := cfg.SyslogHostname
	// PRINTUSASCII của RFC 5424 là byte 33–126: dấu cách sẽ làm lệch mọi trường sau nó.
	if len(host) < 1 || len(host) > 255 || strings.ContainsFunc(host, func(r rune) bool { return r < 33 || r > 126 }) {
		return errors.New("EDR_INTEGRATION_SERVICE_SYSLOG_HOSTNAME phải dài 1 tới 255 ký tự ASCII in được, không dấu cách")
	}
	// "Local" là múi giờ của máy chạy, không phải tên IANA: giờ trong thư sẽ đổi theo container.
	if _, err := time.LoadLocation(cfg.Timezone); err != nil || cfg.Timezone == "Local" {
		return fmt.Errorf("EDR_INTEGRATION_SERVICE_TIMEZONE phải là tên múi giờ IANA, ví dụ Asia/Ho_Chi_Minh: %q sai", cfg.Timezone)
	}
	_, err := cfg.addressRules()
	return err
}

// Run là phần việc của dịch vụ, chạy trong khung app.Run: kiểm cấu hình → nạp danh
// tính mTLS và kết nối tới Detection engine → mở PostgreSQL → dựng client Redpanda và vòng gửi kiểm toán → nhận ra mạng
// EDR cho chính sách địa chỉ → mở cổng gRPC → đăng ký kiểm tra sẵn sàng → chạy cổng
// gRPC tới khi có tín hiệu dừng.
//
// Thiếu tệp khoá bí mật không làm dịch vụ thoát (06.22 mục 4.4): trang Tích hợp vẫn
// phải mở được và nói cần làm gì.
//
// Tham số:
//   - ctx:       huỷ khi dịch vụ phải dừng.
//   - rt:        logger, health, registry metric do khung chạy cấp.
//   - cfg:       cấu hình đã đọc.
//   - kafkaOpts: TLS và danh tính SCRAM của tài khoản bus integration-service.
//
// Trả lỗi khi một biến cấu hình sai, chứng chỉ nội bộ không dùng được, không mở được
// PostgreSQL hay cổng gRPC, hoặc cấu hình Kafka sai. Redpanda chưa tới được hay chưa
// nhận ra mạng EDR không làm dịch vụ thoát; chỉ cổng gRPC dừng bất thường mới trả lỗi,
// để tiến trình được khởi động lại.
func Run(ctx context.Context, rt *app.Runtime, cfg Config, kafkaOpts ...kgo.Opt) error {
	if err := cfg.validate(); err != nil {
		return err
	}
	identity, err := mtls.Load(cfg.InternalCAFile, cfg.InternalCertFile, cfg.InternalKeyFile, Name)
	if err != nil {
		return err
	}
	var (
		iocDetection SourceListReceiver // nil khi chưa khai địa chỉ Detection engine.
		others       []*mtls.Identity   // Cặp khoá gọi đi, để số đo báo cặp hết hạn sớm nhất.
	)
	if cfg.DetectionEngineAddr != "" {
		caller, err := mtls.Load(cfg.InternalCAFile, cfg.InternalClientCertFile, cfg.InternalClientKeyFile, Name)
		if err != nil {
			return fmt.Errorf("cặp khoá gọi Detection engine (ca provision-internal cấp): %w", err)
		}
		others = append(others, caller)
		// Chưa nối ngay: Detection engine chưa lên thì phần còn lại của dịch vụ vẫn chạy.
		conn, err := caller.Dial(cfg.DetectionEngineAddr, mtls.DetectionEngine)
		if err != nil {
			return fmt.Errorf("EDR_INTEGRATION_SERVICE_DETECTION_ENGINE_ADDR: %w", err)
		}
		defer func() { _ = conn.Close() }() // Chạy sau khi vòng kéo đã dừng.
		iocDetection = detectionv1.NewDetectionEngineServiceClient(conn)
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
	// Dựng client không mở kết nối nào; chỉ kiểm cấu hình (địa chỉ, TLS, SCRAM). Client
	// này gửi bản sao kiểm toán lên topic audit (06.23 mục 8).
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
	// Một chính sách địa chỉ cho mọi kết nối ra ngoài, cả bản thử lẫn luồng gửi (06.22
	// mục 4.2). Hai đường dùng hai chính sách thì một đường lách được danh sách chặn.
	network, err := cfg.addressRules()
	if err != nil {
		return err
	}
	if network.StoreHosts, err = storeHosts(cfg.DatabaseURL, cfg.KafkaBrokers); err != nil {
		return err
	}
	network.Log = rt.Log
	policy := outbound.NewEDRPolicy(network)
	// Nhận ra ngay để lần bấm đầu tiên không phải chờ và để người vận hành thấy sớm khi
	// hỏng; không được thì mỗi lần nối sau thử lại, còn trang Tích hợp vẫn chạy.
	if err := policy.Prepare(ctx); err != nil {
		rt.Log.Warn("chưa nối ra ngoài được", "err", err)
	}

	var lc net.ListenConfig
	listener, err := lc.Listen(ctx, "tcp", cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("mở cổng gRPC Integration Service: %w", err)
	}
	defer func() { _ = listener.Close() }() // Serve thường đã đóng; dòng này cho nhánh lỗi trước đó.
	// Luồng gửi SIEM dùng client đọc riêng, cùng danh tính bus.
	sendLoop, err := siem.NewLoop(NewSendStore(db, cfg.SecretKeyDir), siem.LoopOptions{
		Brokers:     append([]kgo.Opt{kgo.SeedBrokers(cfg.KafkaBrokers...)}, kafkaOpts...), // Redpanda của EDR.
		Topic:       alertcontract.Topic,                                                   // Bản tin cảnh báo.
		Group:       siemGroup,                                                             // Chỉ để xem độ trễ.
		Hostname:    cfg.SyslogHostname,                                                    // Tên máy trong dòng syslog.
		Dialer:      outbound.NewDialer(policy),                                            // Đường nối ra ngoài.
		Now:         time.Now,                                                              // Đồng hồ thật.
		Log:         rt.Log,                                                                // Logger đã gắn tên dịch vụ.
		Metrics:     rt.Metrics,                                                            // Số đo edr_integration_siem_*.
		StopTimeout: cfg.DrainTimeout(),                                                    // Dừng cùng lúc với cổng gRPC.
	})
	if err != nil {
		return err
	}
	store := NewStore(db, audit.New(Name, rt.Log, rt.Metrics))
	// Múi giờ đã được validate kiểm; lỗi ở đây chỉ là lỗi lập trình.
	zone, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return fmt.Errorf("nạp múi giờ của thư email: %w", err)
	}
	// Luồng gửi email (06.22 mục 22), tách hẳn luồng SIEM.
	emailSender := NewEmailSender(db, EmailSenderOptions{
		Log:           rt.Log,             // Logger đã gắn tên dịch vụ.
		Now:           time.Now,           // Đồng hồ thật.
		Policy:        policy,             // Chung với SIEM.
		SecretKeyDir:  cfg.SecretKeyDir,   // Volume khoá bí mật.
		ConsoleOrigin: cfg.ConsoleOrigin,  // Tên EHLO, Message-ID và liên kết.
		Location:      zone,               // Giờ ghi trong thư (Đ29).
		Metrics:       rt.Metrics,         // Số đo edr_integration_email_*.
		StopTimeout:   cfg.DrainTimeout(), // Dừng cùng lúc với cổng gRPC.
	})
	// Thăm dò máy chủ email và theo dõi việc gửi email (06.22 mục 24).
	emailHealth := NewEmailHealth(store, EmailHealthOptions{
		Log:           rt.Log,            // Logger đã gắn tên dịch vụ.
		Now:           time.Now,          // Đồng hồ thật.
		Policy:        policy,            // Chung với SIEM.
		SecretKeyDir:  cfg.SecretKeyDir,  // Volume khoá bí mật.
		ConsoleOrigin: cfg.ConsoleOrigin, // Tên EHLO.
	})
	// Số đo edr_ioc_source_*, chung cho kéo thử và vòng kéo.
	iocMetrics := NewIocMetrics(rt.Metrics)
	// Vòng kéo nguồn IoC (06.22 mục 39), tách hẳn SIEM và email: nguồn treo không làm chậm hai phần đó.
	iocLoop := NewIocLoop(store, IocLoopOptions{
		Log:          rt.Log,             // Logger đã gắn tên dịch vụ.
		SecretKeyDir: cfg.SecretKeyDir,   // Volume khoá bí mật.
		Policy:       policy,             // Chung với SIEM: chặn mạng và máy chủ EDR.
		Detection:    iocDetection,       // nil: mọi lượt báo DETECTION_UNAVAILABLE.
		Location:     zone,               // Giờ kéo toàn bộ 01:00.
		Now:          time.Now,           // Đồng hồ thật.
		Metrics:      iocMetrics,         // Số đo edr_ioc_source_*.
		StopTimeout:  cfg.DrainTimeout(), // Dừng cùng lúc với cổng gRPC.
	})
	server := NewGRPCServer(store, identity, ServerOptions{
		Lifetime:         ctx,                  // Bị huỷ khi nhận tín hiệu dừng.
		StopTimeout:      cfg.DrainTimeout(),   // Cùng ngân sách với cổng gRPC.
		Log:              rt.Log,               // Logger đã gắn tên dịch vụ.
		SecretKeyDir:     cfg.SecretKeyDir,     // Volume khoá bí mật.
		SecretKeyVersion: cfg.SecretKeyVersion, // Phiên bản khoá cho bí mật mới.
		Policy:           policy,               // Chung với luồng gửi: chặn dải cố định, mạng và máy chủ EDR.
		SyslogHostname:   cfg.SyslogHostname,   // Tên máy trong dòng syslog.
		Now:              time.Now,             // Đồng hồ thật.
		TopicHead: func(ctx context.Context) (siem.Head, error) { // Lúc bật SIEM.
			return siem.ReadHead(ctx, bus, alertcontract.Topic)
		},
		TopicRange: func(ctx context.Context, from time.Time) (siem.Range, error) { // Gửi lại theo giờ.
			return siem.ReadRange(ctx, bus, alertcontract.Topic, from)
		},
		SiemChanged:   sendLoop.Notify,    // Lưu xong thì luồng đọc lại ngay.
		ConsoleOrigin: cfg.ConsoleOrigin,  // Điều kiện để bật email.
		SmtpChanged:   emailHealth.Notify, // Lưu xong thì thăm dò ngay.
		EmailQueued:   emailSender.Queued, // Nhận xong thì gửi ngay.
		IocMetrics:    iocMetrics,         // Đếm lượt kéo thử.
		Detection:     iocDetection,       // Áp bản kéo chờ; nil: trả chưa dùng được.
	})

	// Cổng gRPC dừng bất thường thì các việc nền cũng phải dừng để Run trả về được.
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	identity.ObserveExpiry(ctx, rt.Log, rt.Metrics, others...)
	rt.Health.Add("postgres", newStoreReadiness(db.PingContext, time.Now).Check)

	// Các việc nền cùng dừng khi ctx bị huỷ. Chờ tất cả xong rồi mới đóng client và
	// pool ở các defer phía trên.
	var workers sync.WaitGroup
	workers.Go(func() { checkBus(ctx, bus, rt.Log) })
	// Redpanda chưa lên thì bản sao kiểm toán nằm chờ trong kho, không ảnh hưởng API.
	workers.Go(func() { auditCopies.Run(ctx) })
	// SIEM hay Redpanda hỏng không làm dịch vụ thoát: luồng tự thử lại.
	workers.Go(func() { sendLoop.Run(ctx) })
	// Máy chủ thư hỏng cũng vậy: kết quả chỉ ghi vào tình trạng.
	workers.Go(func() { emailHealth.Run(ctx) })
	// Khi dừng, luồng gửi email chờ lượt đang dở trong phần drain của ngân sách dừng.
	workers.Go(func() { emailSender.Run(ctx) })
	// Khi dừng, lượt kéo đang chạy bị cắt và nhả việc; không tính là hỏng.
	workers.Go(func() { iocLoop.Run(ctx) })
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

// rpcPolicy là bảng RPC nào được dịch vụ nội bộ nào gọi. RPC đụng cấu hình và tình trạng chỉ
// API Gateway được gọi: nó là nơi duy nhất kiểm phiên và quyền của người dùng. Hai RPC giao
// cảnh báo chỉ Alert Management được gọi, vì ai giao được cảnh báo thì gửi được thư cho địa
// chỉ tuỳ ý. RPC mới phải thêm vào bảng này, nếu không sẽ bị từ chối; test đơn vị của gói
// này báo khi thiếu.
func rpcPolicy() mtls.RPCPolicy {
	return mtls.RPCPolicy{
		integrationv1.IntegrationService_GetOverview_FullMethodName:      {mtls.APIGateway}, // Thẻ tình trạng.
		integrationv1.IntegrationService_GetSiemConfig_FullMethodName:    {mtls.APIGateway}, // Đọc cấu hình SIEM.
		integrationv1.IntegrationService_SaveSiemConfig_FullMethodName:   {mtls.APIGateway}, // Lưu, bật, tắt.
		integrationv1.IntegrationService_TestSiem_FullMethodName:         {mtls.APIGateway}, // Gửi bản thử.
		integrationv1.IntegrationService_StartSiemResend_FullMethodName:  {mtls.APIGateway}, // Gửi lại một khoảng.
		integrationv1.IntegrationService_CancelSiemResend_FullMethodName: {mtls.APIGateway}, // Huỷ lần gửi lại.

		integrationv1.EmailAdminService_GetSmtpConfig_FullMethodName:  {mtls.APIGateway}, // Đọc cấu hình máy chủ email.
		integrationv1.EmailAdminService_SaveSmtpConfig_FullMethodName: {mtls.APIGateway}, // Lưu, bật, tắt.
		integrationv1.EmailAdminService_TestSmtp_FullMethodName:       {mtls.APIGateway}, // Gửi thư thử.

		integrationv1.EmailAdminService_SearchEmailHistory_FullMethodName:  {mtls.APIGateway}, // Trang lịch sử.
		integrationv1.EmailAdminService_GetEmailHistoryItem_FullMethodName: {mtls.APIGateway}, // Một dòng lịch sử.
		integrationv1.EmailAdminService_GetEmailRuleHealth_FullMethodName:  {mtls.APIGateway}, // Tình trạng theo quy tắc.

		integrationv1.IocSourceService_ListIocSources_FullMethodName:      {mtls.APIGateway}, // Cấu hình các nguồn IoC.
		integrationv1.IocSourceService_SaveIocSource_FullMethodName:       {mtls.APIGateway}, // Khai và sửa.
		integrationv1.IocSourceService_TestIocSource_FullMethodName:       {mtls.APIGateway}, // Kéo thử.
		integrationv1.IocSourceService_SetIocSourceEnabled_FullMethodName: {mtls.APIGateway}, // Bật, tắt.
		integrationv1.IocSourceService_DeleteIocSource_FullMethodName:     {mtls.APIGateway}, // Xoá; chưa làm.
		integrationv1.IocSourceService_DecideIocPull_FullMethodName:       {mtls.APIGateway}, // Áp hoặc bỏ bản kéo chờ.

		integrationv1.EmailDeliveryService_DeliverEmailMatches_FullMethodName:   {mtls.AlertManagement}, // Giao cảnh báo.
		integrationv1.EmailDeliveryService_ReconcileEmailMatches_FullMethodName: {mtls.AlertManagement}, // Đối soát.
	}
}

// NewGRPCServer dựng cổng gRPC mTLS của Integration Service. Run và test tích hợp
// cùng dùng hàm này, để test đi qua đúng phép kiểm quyền của bản chạy thật.
//
// Tham số:
//   - store:    kho của dịch vụ, đã chạy migration.
//   - identity: chứng chỉ server của dịch vụ và Internal CA, từ mtls.Load.
//   - options:  logger, khoá bí mật, chính sách địa chỉ, đồng hồ.
//
// Trả server chưa lắng nghe; phía gọi gọi Serve và Stop hoặc GracefulStop.
func NewGRPCServer(store *Store, identity *mtls.Identity, options ServerOptions) *grpc.Server {
	policy := rpcPolicy()
	server := grpc.NewServer(
		// Từ chối danh tính khác ngay ở bước bắt tay.
		grpc.Creds(credentials.NewTLS(identity.ServerTLS(mtls.APIGateway, mtls.AlertManagement))),
		grpc.UnaryInterceptor(policy.Unary()),   // Kiểm từng RPC đơn.
		grpc.StreamInterceptor(policy.Stream()), // Chưa có RPC luồng, nhưng thêm vào thì vẫn bị kiểm.
	)
	handlers := NewServer(store, options)
	integrationv1.RegisterIntegrationServiceServer(server, handlers)
	integrationv1.RegisterEmailAdminServiceServer(server, emailAdmin{Server: handlers})       // Cấu hình máy chủ email.
	integrationv1.RegisterEmailDeliveryServiceServer(server, emailDelivery{Server: handlers}) // Cảnh báo cần gửi.
	integrationv1.RegisterIocSourceServiceServer(server, iocSourceAdmin{Server: handlers})    // Nguồn IoC.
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
