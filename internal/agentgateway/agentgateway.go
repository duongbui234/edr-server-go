// Package agentgateway là service Agent Gateway (04.3 mục 8.1).
//
// Agent Gateway là cổng duy nhất agent gọi vào: kết thúc TLS, nhận Enroll từ
// kết nối chưa có chứng chỉ và chuyển sang Agent Management, giữ phiên của
// agent đã đăng ký, phục vụ tải gói (06.1, 06.11). Gateway không giữ khoá CA
// và không kiểm token; danh sách chứng chỉ thu hồi lấy từ Agent Management
// và giữ trong bộ nhớ. Ở Phase 0 Gateway có Enroll, phiên (Hello, lô, Ack),
// tải gói và thu hồi chứng chỉ. Từ Phase 2, Gateway ghi mỗi lô đã giữ chỗ lên
// agent.events.raw và chỉ trả Ack khi broker đã xác nhận (06.1 "Trình tự ghi
// lô").
package agentgateway

import (
	"github.com/twmb/franz-go/pkg/kgo"

	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// migrationFiles nhúng migration của Gateway (mốc đã nhận) vào binary.
//
//go:embed migrations/*.sql
var migrationFiles embed.FS

// Config là cấu hình của Agent Gateway: phần chung cộng biến riêng.
type Config struct {
	config.Base
	// ListenAddr: địa chỉ cổng agent (TLS). Cổng duy nhất của lab được công bố ra máy chủ.
	ListenAddr string `env:"EDR_AGENT_GATEWAY_LISTEN_ADDR" envDefault:":8443"`
	// TLSCertFile, TLSKeyFile: chứng chỉ server và khoá của Gateway (PEM), do
	// "edr-agent-management ca issue-gateway-cert" cấp. Bắt buộc.
	TLSCertFile string `env:"EDR_AGENT_GATEWAY_TLS_CERT_FILE,required"`
	TLSKeyFile  string `env:"EDR_AGENT_GATEWAY_TLS_KEY_FILE,required"`
	// ClientCAFile: chứng chỉ Agent CA (PEM), để xác minh chứng chỉ agent.
	// Chỉ chứng chỉ công khai; Gateway không giữ khoá CA. Bắt buộc.
	ClientCAFile string `env:"EDR_AGENT_GATEWAY_CLIENT_CA_FILE,required"`
	// InternalTLSCAFile: chứng chỉ Internal CA để xác minh Agent Management.
	// InternalTLSCertFile và InternalTLSKeyFile: danh tính của Gateway khi
	// gọi RPC. Ba tệp do ca provision-internal cấp, thiếu thì dừng khởi động.
	InternalTLSCAFile   string `env:"EDR_AGENT_GATEWAY_INTERNAL_TLS_CA_FILE,required"`
	InternalTLSCertFile string `env:"EDR_AGENT_GATEWAY_INTERNAL_TLS_CERT_FILE,required"`
	InternalTLSKeyFile  string `env:"EDR_AGENT_GATEWAY_INTERNAL_TLS_KEY_FILE,required"`
	// AgentManagementAddr: địa chỉ gRPC nội bộ của Agent Management, ví dụ
	// "agent-management:8080". Bắt buộc.
	AgentManagementAddr string `env:"EDR_AGENT_GATEWAY_AGENT_MANAGEMENT_ADDR,required"`
	// EnrollTimeout: hạn chung cho phân loại và Enroll (06.11: 5 giây).
	EnrollTimeout time.Duration `env:"EDR_AGENT_GATEWAY_ENROLL_TIMEOUT" envDefault:"5s"`
	// EnrollTotalPerMinute: mọi Enroll trên bản Gateway, kể cả lượt hỏi hồ sơ.
	// Mỗi IP dùng tối đa một nửa con số này, để một IP không làm cạn phần của
	// mọi IP khác.
	EnrollTotalPerMinute int `env:"EDR_AGENT_GATEWAY_ENROLL_TOTAL_PER_MINUTE" envDefault:"600"`
	// EnrollPerIPPerMinute: các Enroll chưa xác nhận là lượt hỏi, trên một IP.
	EnrollPerIPPerMinute int `env:"EDR_AGENT_GATEWAY_ENROLL_PER_IP_PER_MINUTE" envDefault:"60"`
	// HeartbeatInterval: chu kỳ heartbeat báo cho agent trong HelloResult.
	// Ngắn thì Gateway phát hiện agent mất sớm nhưng tốn băng thông của mọi
	// máy; mặc định 60 giây theo 06.1. Tối thiểu 1 giây, vì
	// HelloResult ghi chu kỳ theo giây: ngắn hơn thì agent nhận 0.
	HeartbeatInterval time.Duration `env:"EDR_AGENT_GATEWAY_HEARTBEAT_INTERVAL" envDefault:"60s"`
	// KafkaBrokers: các địa chỉ Redpanda phân cách bằng dấu phẩy, để gửi
	// trạng thái phiên lên agent.status và ghi lô lên agent.events.raw, hai
	// topic đã được tạo trước.
	KafkaBrokers []string `env:"EDR_AGENT_GATEWAY_KAFKA_BROKERS,required" envSeparator:","`
	// BusWriteTimeout: hạn chờ Redpanda xác nhận (acks=all) mọi envelope của
	// một lô trước khi Gateway xác nhận lô với Agent Management (06.1 "Trình
	// tự ghi lô" bước 3). Quá hạn thì Agent nhận RETRY_LATER và giữ lô; chỗ
	// giữ còn nguyên. Ngắn quá thì broker chỉ chậm cũng làm Agent gửi lại và
	// tạo bản sao; dài quá thì một phiên chờ lâu, không đọc heartbeat trong
	// lúc đó. Mặc định 5 giây (đề xuất của người viết, chưa chốt), nhỏ hơn
	// nhiều so với 3 chu kỳ heartbeat. Phải dương.
	BusWriteTimeout time.Duration `env:"EDR_AGENT_GATEWAY_BUS_WRITE_TIMEOUT" envDefault:"5s"`
	// MaxConcurrentBatches: số lô tối đa bản Gateway này xử lý cùng lúc trên
	// mọi phiên (06.1 "Hàng đợi simulator"; kế hoạch Q22: 64). Lô tới khi đã
	// đủ chỗ nhận RETRY_LATER kèm 1 giây; heartbeat và mở phiên vẫn được
	// phục vụ. Lớn quá thì một nhóm Máy nối lại đồng loạt chiếm hết kết nối
	// tới Agent Management và broker; nhỏ quá thì Agent nhận RETRY_LATER cả
	// khi hệ thống còn sức. Phải dương.
	MaxConcurrentBatches int `env:"EDR_AGENT_GATEWAY_MAX_CONCURRENT_BATCHES" envDefault:"64"`
	// AgentManagementTimeout: hạn chờ mỗi lời gọi tới Agent Management của
	// phiên: OpenSession, ReserveUplink, CommitUplink, DeclareGap, đối soát
	// phiên và RPC mã gỡ. Tên biến môi trường giữ từ Phase 1 (khi hạn chỉ
	// dùng cho OpenSession) để cấu hình đã triển khai không đổi nghĩa ngầm.
	// Thiếu hạn thì agent treo ở bước mở phiên hay chờ Ack mãi khi Agent
	// Management treo; quá hạn thì mở phiên nhận SERVER_UNAVAILABLE, lô nhận
	// RETRY_LATER. Phải dương: 0 làm mọi lô nhận RETRY_LATER.
	AgentManagementTimeout time.Duration `env:"EDR_AGENT_GATEWAY_OPEN_SESSION_TIMEOUT" envDefault:"5s"`
	// RevocationPollInterval: chu kỳ hỏi Agent Management phần mới của danh
	// sách thu hồi. Đây là độ trễ tối đa từ lúc thu hồi tới lúc Gateway từ
	// chối chứng chỉ, kể cả đóng phiên đang mở (06.11, "Danh sách thu hồi ở
	// Gateway"; đề xuất lab 10 giây, việc mở 12).
	RevocationPollInterval time.Duration `env:"EDR_AGENT_GATEWAY_REVOCATION_POLL_INTERVAL" envDefault:"10s"`
	// RevocationReloadInterval: chu kỳ nạp lại toàn bộ danh sách thu hồi, bù
	// dòng commit muộn mà lần hỏi phần mới bỏ qua (06.11 việc mở 3).
	RevocationReloadInterval time.Duration `env:"EDR_AGENT_GATEWAY_REVOCATION_RELOAD_INTERVAL" envDefault:"5m"`
	// RevocationMaxStaleness: tuổi tối đa của danh sách thu hồi tính từ lần
	// làm mới thành công gần nhất. Quá tuổi (Agent Management không trả lời)
	// thì /readyz trả 503, tải gói và Enroll mang chứng chỉ trả "thử lại sau",
	// thay vì cho qua chứng chỉ có thể đã bị thu hồi. Phải lớn hơn chu kỳ hỏi.
	RevocationMaxStaleness time.Duration `env:"EDR_AGENT_GATEWAY_REVOCATION_MAX_STALENESS" envDefault:"1m"`
	// RevocationCallTimeout: hạn chờ mỗi lần gọi ListRevokedCertificates.
	// Thiếu thì một lần Agent Management treo làm vòng làm mới dừng mãi.
	RevocationCallTimeout time.Duration `env:"EDR_AGENT_GATEWAY_REVOCATION_CALL_TIMEOUT" envDefault:"5s"`
	// PackageDir: thư mục gói cho GET /pkg/agent/{version}/{file}, xếp theo
	// agent/<version>/<file>; trong lab là thư mục mount chỉ đọc. Bắt buộc:
	// thiếu thì agent không tải được gói cài hay cập nhật (04.3 mục 9.5).
	PackageDir string `env:"EDR_AGENT_GATEWAY_PACKAGE_DIR,required"`
	// InstanceID: tiền tố tuỳ chọn của ID tiến trình Gateway. UUID sinh lúc
	// khởi động giúp lần chạy mới có ID riêng cả khi dùng lại tiền tố.
	InstanceID string `env:"EDR_AGENT_GATEWAY_INSTANCE_ID"`
}

// Migrate chạy các migration nhúng của Gateway lên db. Lệnh migrate gọi
// trước khi phục vụ, bài kiểm thử tích hợp gọi để dựng database thật.
//
// Tham số:
//   - ctx: huỷ thì dừng giữa chừng.
//   - db:  database edr_agent_gateway, role agent_gateway_migration là chủ.
//
// Trả lỗi khi không đọc được migration nhúng hoặc một migration lỗi.
func Migrate(ctx context.Context, db *sql.DB) error {
	migrations, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return fmt.Errorf("đọc migration nhúng: %w", err)
	}
	return postgres.Migrate(ctx, db, migrations)
}

// Run là phần việc của service, chạy trong khung app.Run.
//
// Trình tự: kiểm cấu hình → đọc chứng chỉ và CA → dựng publisher trạng thái
// kết nối và bộ ghi lô lên bus (agent.events.raw, agent.scan, agent.status)
// → mở kết nối gRPC tới Agent Management → nạp danh sách thu hồi → đăng ký
// kiểm tra "agent-management" và danh sách thu hồi cho /readyz → chạy đối
// soát phiên theo agent.downlink → mở cổng agent → báo sẵn sàng → chờ tín
// hiệu dừng → đóng cổng agent (phiên đang mở nhận SERVER_SHUTDOWN, chờ
// request đang chạy) → đóng bộ ghi bus, publisher và kết nối nội bộ. Gateway
// không có database từ Phase 2 (ADR 0010): mốc nhận thuộc Agent Management.
//
// Tham số:
//   - ctx:       huỷ khi service phải dừng.
//   - rt:        logger, health, metric do khung chạy cấp.
//   - cfg:       cấu hình đã đọc.
//   - kafkaOpts: TLS và danh tính SCRAM của Redpanda do lệnh chạy service nạp.
//
// Trả lỗi khi hạn mức Enroll, hạn ghi bus, trần lô đồng thời hay hạn gọi
// Agent Management không dương, chu kỳ heartbeat dưới 1 giây, chu kỳ làm
// mới danh sách thu hồi sai, chứng chỉ hay CA đọc không được, không dựng được
// publisher, bộ ghi bus (NewKafkaBusWriter) hay consumer agent.downlink,
// thư mục gói không mở được, không mở được cổng, hoặc cổng dừng bất thường.
func Run(ctx context.Context, rt *app.Runtime, cfg Config, kafkaOpts ...kgo.Opt) error {
	if cfg.EnrollTotalPerMinute <= 0 || cfg.EnrollPerIPPerMinute <= 0 {
		return errors.New("EDR_AGENT_GATEWAY_ENROLL_TOTAL_PER_MINUTE và EDR_AGENT_GATEWAY_ENROLL_PER_IP_PER_MINUTE phải dương")
	}
	// Hạn 0 hay âm làm mọi lần ghi bus hết hạn ngay: không lô nào được Ack.
	if cfg.BusWriteTimeout <= 0 {
		return fmt.Errorf("EDR_AGENT_GATEWAY_BUS_WRITE_TIMEOUT = %s, phải dương", cfg.BusWriteTimeout)
	}
	// 0 hay âm không có nghĩa "không giới hạn": NewServer sẽ lặng lẽ đổi sang
	// 64, nên báo lỗi cấu hình thay vì chạy với giá trị khác giá trị đã đặt.
	if cfg.MaxConcurrentBatches <= 0 {
		return fmt.Errorf("EDR_AGENT_GATEWAY_MAX_CONCURRENT_BATCHES = %d, phải dương", cfg.MaxConcurrentBatches)
	}
	// Hạn 0 hay âm làm mọi lời gọi tới Agent Management hết hạn ngay: không
	// phiên nào mở được, không lô nào được giữ chỗ.
	if cfg.AgentManagementTimeout <= 0 {
		return fmt.Errorf("EDR_AGENT_GATEWAY_OPEN_SESSION_TIMEOUT = %s, phải dương", cfg.AgentManagementTimeout)
	}
	identity, err := mtls.Load(cfg.InternalTLSCAFile, cfg.InternalTLSCertFile, cfg.InternalTLSKeyFile, mtls.AgentGateway)
	if err != nil {
		return err
	}
	cert, err := tls.LoadX509KeyPair(cfg.TLSCertFile, cfg.TLSKeyFile)
	if err != nil {
		return fmt.Errorf("đọc chứng chỉ Gateway: %w", err)
	}
	caPEM, err := os.ReadFile(cfg.ClientCAFile)
	if err != nil {
		return fmt.Errorf("đọc chứng chỉ CA: %w", err)
	}
	clientCAs := x509.NewCertPool()
	if !clientCAs.AppendCertsFromPEM(caPEM) {
		return fmt.Errorf("%s không có chứng chỉ PEM nào", cfg.ClientCAFile)
	}
	// HelloResult ghi chu kỳ theo giây: dưới 1 giây thì agent nhận 0 trong
	// khi Gateway vẫn đóng phiên theo chu kỳ thật, nên từ chối khởi động.
	if cfg.HeartbeatInterval < time.Second {
		return fmt.Errorf("EDR_AGENT_GATEWAY_HEARTBEAT_INTERVAL = %s, phải ít nhất 1s", cfg.HeartbeatInterval)
	}
	// Chu kỳ 0 hay âm làm time.NewTicker panic; nạp lại toàn bộ thưa hơn
	// lần hỏi phần mới thì mới có nghĩa.
	// tuổi tối đa không lớn hơn chu kỳ hỏi thì danh sách quá hạn ngay giữa
	// hai lần hỏi bình thường, Gateway báo bận liên tục.
	if cfg.RevocationPollInterval <= 0 || cfg.RevocationReloadInterval < cfg.RevocationPollInterval ||
		cfg.RevocationMaxStaleness <= cfg.RevocationPollInterval || cfg.RevocationCallTimeout <= 0 {
		return fmt.Errorf("EDR_AGENT_GATEWAY_REVOCATION_* sai: chu kỳ hỏi %s phải dương, không lớn hơn chu kỳ nạp lại %s và nhỏ hơn tuổi tối đa %s; hạn chờ %s phải dương",
			cfg.RevocationPollInterval, cfg.RevocationReloadInterval, cfg.RevocationMaxStaleness, cfg.RevocationCallTimeout)
	}
	processID, err := uuid.NewRandom()
	if err != nil {
		return fmt.Errorf("sinh ID tiến trình Gateway: %w", err)
	}
	instanceID := processID.String()
	if cfg.InstanceID != "" {
		instanceID = cfg.InstanceID + "-" + instanceID
	}
	publisher, err := NewStatusPublisher(cfg.KafkaBrokers, agentpresencecontract.Topic, instanceID, rt.Log, kafkaOpts...)
	if err != nil {
		return err
	}
	publishCtx, stopPublishing := context.WithCancel(ctx)
	publishingDone := make(chan struct{})
	go func() {
		defer close(publishingDone)
		publisher.Run(publishCtx, agentpresencecontract.Interval)
	}()
	defer func() {
		stopPublishing()
		<-publishingDone
		// Sau Shutdown, giữ một hạn riêng để đẩy tin ngắt đã xếp hàng.
		flushTimeout := min(3*time.Second, cfg.ShutdownTimeout-cfg.DrainTimeout())
		flushCtx, cancel := context.WithTimeout(context.Background(), flushTimeout)
		defer cancel()
		if err := publisher.Close(flushCtx); err != nil {
			rt.Log.Warn("đóng producer trạng thái Agent", "err", err)
		}
	}()

	// Bộ ghi lô lên agent.events.raw. Đóng sau khi cổng agent đã dừng (defer
	// chạy ngược thứ tự, hàm này khai báo trước srv.Shutdown), khi không còn
	// phiên nào đang chờ broker.
	rawWriter, err := NewKafkaBusWriter(cfg.KafkaBrokers, kafkaOpts...)
	if err != nil {
		return err
	}
	defer rawWriter.Close()

	// os.Root giữ thư mục gói mở suốt đời service; mọi lần mở tệp gói đi
	// qua nó nên không thoát ra ngoài thư mục (packageHandler). Thư mục không
	// có thì dừng ngay, thay vì chạy rồi trả 404 cho mọi gói.
	packages, err := os.OpenRoot(cfg.PackageDir)
	if err != nil {
		return fmt.Errorf("mở thư mục gói: %w", err)
	}
	defer func() { _ = packages.Close() }()

	// Kết nối nội bộ xác minh hai đầu bằng Internal CA. grpc.NewClient không kết nối
	// ngay: Agent Management chưa lên thì Gateway vẫn khởi động, /readyz báo 503.
	amConn, err := DialAgentManagement(cfg.AgentManagementAddr, identity)
	if err != nil {
		return fmt.Errorf("tạo kết nối tới Agent Management: %w", err)
	}
	defer func() { _ = amConn.Close() }()
	observeCtx, stopObserve := context.WithCancel(ctx)
	defer stopObserve()
	identity.ObserveExpiry(observeCtx, rt.Log, rt.Metrics)
	rt.Health.Add("agent-management", agentManagementReady(amConn))

	// Danh sách thu hồi: nạp toàn bộ ngay và làm mới định kỳ trong một
	// goroutine. Chưa nạp được lần đầu, hoặc không làm mới được quá
	// RevocationMaxStaleness, thì /readyz báo 503, và tải gói hay Enroll mang
	// chứng chỉ trả "thử lại sau".
	revocations := NewRevocationList(amConn, RevocationOptions{
		PollInterval:   cfg.RevocationPollInterval,
		ReloadInterval: cfg.RevocationReloadInterval,
		MaxStaleness:   cfg.RevocationMaxStaleness,
		CallTimeout:    cfg.RevocationCallTimeout,
		Log:            rt.Log,
	})
	revocationsCtx, stopRevocations := context.WithCancel(ctx)
	revocationsDone := make(chan struct{})
	go func() {
		defer close(revocationsDone)
		revocations.Run(revocationsCtx)
	}()
	// Dừng vòng làm mới trước khi đóng kết nối tới Agent Management (defer
	// chạy ngược thứ tự: hàm này chạy trước amConn.Close).
	defer func() {
		stopRevocations()
		<-revocationsDone
	}()
	rt.Health.Add("revocation-list", revocations.Ready)

	downlink, err := NewDownlinkConsumer(cfg.KafkaBrokers, kafkaOpts...)
	if err != nil {
		return fmt.Errorf("cấu hình đọc thông báo Agent: %w", err)
	}
	checks := NewSessionChecks(amConn, instanceID, cfg.AgentManagementTimeout, rt.Log)
	checkCtx, stopChecks := context.WithCancel(ctx)
	checksDone := make(chan struct{})
	go func() {
		defer close(checksDone)
		checks.Run(checkCtx, downlink, agentpresencecontract.Interval, revocations)
	}()
	defer func() {
		stopChecks()
		<-checksDone
		downlink.Close()
	}()

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("mở cổng agent %s: %w", cfg.ListenAddr, err)
	}
	srv := NewServer(Options{
		ServerCertificate:    cert,
		ClientCAs:            clientCAs,
		AgentManagement:      amConn,
		EnrollTimeout:        cfg.EnrollTimeout,
		EnrollTotalPerMinute: cfg.EnrollTotalPerMinute, // Bảo vệ CPU kiểm chữ ký và truy vấn phân loại.
		EnrollPerIPPerMinute: cfg.EnrollPerIPPerMinute, // Giữ suất đăng ký mới riêng theo IP.
		HeartbeatInterval:    cfg.HeartbeatInterval,
		// Hạn của mọi lời gọi phiên tới Agent Management (mở phiên, giữ chỗ, xác nhận).
		AgentManagementTimeout: cfg.AgentManagementTimeout,
		InstanceID:             instanceID,
		StatusPublisher:        publisher, // Cùng ID với OpenSession để consumer đối chiếu chủ phiên.
		SessionChecks:          checks,    // Cùng sổ stream mà worker downlink đối chiếu.
		Packages:               packages,
		Revocations:            revocations,
		RawWriter:              rawWriter,                // Lô lên bus trước khi Ack.
		StatusWriter:           rawWriter,                // Status lên agent.status, cùng producer acks=all.
		BusWriteTimeout:        cfg.BusWriteTimeout,      // Hạn chờ broker của mỗi lô.
		MaxConcurrentBatches:   cfg.MaxConcurrentBatches, // Trần lô xử lý cùng lúc, quá thì RETRY_LATER.
		// Xuất bộ đếm lỗi trái hợp đồng qua /metrics của service.
		Metrics: rt.Metrics,
		Log:     rt.Log,
	})
	serveErr := make(chan error, 1)
	// Chứng chỉ đã nằm trong srv.TLSConfig nên hai tên tệp để trống.
	go func() { serveErr <- srv.ServeTLS(ln, "", "") }()

	rt.Health.MarkReady()
	rt.Log.Info("Agent Gateway sẵn sàng", "listen_addr", ln.Addr().String())

	select {
	case err := <-serveErr:
		return fmt.Errorf("cổng agent dừng bất thường: %w", err)
	case <-ctx.Done():
	}
	// Hạn riêng vì ctx đã bị huỷ; DrainTimeout chừa thời gian đóng kết nối
	// nội bộ trong EDR_SHUTDOWN_TIMEOUT.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.DrainTimeout())
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("đóng cổng agent: %w", err)
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("cổng agent: %w", err)
	}
	return nil
}

// DialAgentManagement tạo kết nối gRPC nội bộ của Gateway tới Agent
// Management (Run và test integration). Kết nối mTLS kiểm tên đích cố định
// của Agent Management trong SAN. grpc.NewClient không nối ngay: Agent Management chưa
// lên thì Gateway vẫn khởi động, /readyz báo 503.
//
// Tham số:
//   - addr: địa chỉ gRPC nội bộ của Agent Management, "host:port".
//   - identity: cặp khoá riêng của Agent Gateway và Internal CA tin cậy.
//
// Trả kết nối; phía gọi Close khi dừng. Lỗi khi addr sai cú pháp.
func DialAgentManagement(addr string, identity *mtls.Identity) (*grpc.ClientConn, error) {
	return grpc.NewClient(addr,
		grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.AgentManagement))),
		// Không tra service config qua DNS: resolver DNS của gRPC sẽ tra TXT
		// "_grpc_config.agent-management" ở DNS bên ngoài trước khi dùng địa
		// chỉ, nên một gói DNS mất làm Enroll hay mở phiên đầu tiên chờ tới
		// 5 giây. Agent Management không công bố service config
		// (TestInternalClientsDoNotWaitForDNSServiceConfig).
		grpc.WithDisableServiceConfig(),
		grpc.WithConnectParams(grpc.ConnectParams{
			// Backoff nối lại khi mất Agent Management. Mặc định của gRPC
			// tăng tới 120 s: Agent Management đã lên lại mà Gateway còn chờ
			// tới 2 phút mới thử, trong lúc đó không agent nào Enroll hay mở
			// phiên được. Một Gateway chỉ nối một Agent Management, nên thử
			// dày hơn (tối đa khoảng 2 s một lần) không gây tải đáng kể.
			Backoff: backoff.Config{
				// BaseDelay: chờ trước lần thử lại đầu tiên.
				BaseDelay: 500 * time.Millisecond,
				// Multiplier: mỗi lần thất bại tiếp, khoảng chờ nhân lên.
				Multiplier: 1.6,
				// Jitter: lệch ngẫu nhiên ±20 %, để nhiều Gateway không thử
				// cùng một lúc khi Agent Management vừa lên.
				Jitter: 0.2,
				// MaxDelay: trần khoảng chờ (trước jitter); quyết định Gateway
				// phục vụ lại chậm nhất bao lâu sau khi Agent Management lên.
				MaxDelay: 2 * time.Second,
			},
			// MinConnectTimeout: hạn cho một lần nối; Agent Management treo
			// lúc bắt tay thì bỏ lần đó và thử lại theo backoff.
			MinConnectTimeout: 5 * time.Second,
		}),
	)
}

// agentManagementReady tạo kiểm tra cho /readyz: gọi dịch vụ health chuẩn
// grpc.health.v1 của Agent Management và đòi SERVING. Gateway không gọi
// được Agent Management thì không Enroll, không mở phiên cho agent nào được,
// nên chưa sẵn sàng.
//
// Tham số:
//   - conn: kết nối gRPC nội bộ tới Agent Management.
//
// Trả hàm kiểm tra theo kiểu health.Checker.Add nhận.
func agentManagementReady(conn grpc.ClientConnInterface) func(context.Context) error {
	client := healthpb.NewHealthClient(conn)
	return func(ctx context.Context) error {
		resp, err := client.Check(ctx, &healthpb.HealthCheckRequest{})
		if err != nil {
			return err
		}
		if s := resp.GetStatus(); s != healthpb.HealthCheckResponse_SERVING {
			return fmt.Errorf("health của Agent Management báo %s", s)
		}
		return nil
	}
}
