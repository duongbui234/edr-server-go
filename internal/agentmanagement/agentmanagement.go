// Package agentmanagement là service Agent Management (04.3 mục 8.1).
//
// Agent Management sở hữu danh tính agent: token đăng ký, agent, chứng chỉ,
// CA nội bộ, danh sách thu hồi (04.3 mục 9.2, 9.7). Ở Phase 0 service phục
// vụ Enroll cho Agent Gateway qua gRPC nội bộ (LLD 06.11) và có các lệnh con
// khởi tạo CA và tạo token đăng ký (cli.go).
package agentmanagement

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"

	"github.com/duongbui234/edr-server-go/internal/contract/agentcommandcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/auditcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// migrationFiles nhúng các tệp SQL vào binary, để image không cần mang thư
// mục migration riêng và phiên bản schema luôn khớp phiên bản code.
//
//go:embed migrations/*.sql
var migrationFiles embed.FS

// Config là cấu hình của Agent Management: phần chung (config.Base) cộng
// biến riêng. Khung chạy (app.Run) đọc struct này trước khi mở cổng nào.
type Config struct {
	config.Base
	UpgradeConfig
	// DatabaseURL: chuỗi kết nối tới database edr_agent_management bằng role
	// agent_management_runtime. Bắt buộc: thiếu thì service không khởi động.
	DatabaseURL string `env:"EDR_AGENT_MANAGEMENT_DATABASE_URL,required"`
	// CADir: thư mục chứa ca.key và ca.crt, tạo bằng lệnh con "ca init".
	// Trong lab là volume chỉ Agent Management mount. Bắt buộc: thiếu CA thì
	// không ký được chứng chỉ agent nào.
	CADir string `env:"EDR_AGENT_MANAGEMENT_CA_DIR,required"`
	// GRPCAddr: địa chỉ gRPC mTLS cho các Gateway. Chỉ mở trong mạng nội
	// bộ của Compose, không công bố ra ngoài (spec Phase 0, "Kiến trúc và ranh giới").
	GRPCAddr string `env:"EDR_AGENT_MANAGEMENT_GRPC_ADDR" envDefault:":8080"`
	// InternalTLSCAFile: chứng chỉ Internal CA để xác minh Gateway qua gRPC.
	// InternalTLSCertFile và InternalTLSKeyFile: danh tính mTLS của tiến trình.
	// Ba tệp do ca provision-internal cấp, thiếu một tệp thì dừng khởi động.
	InternalTLSCAFile   string `env:"EDR_AGENT_MANAGEMENT_INTERNAL_TLS_CA_FILE,required"`
	InternalTLSCertFile string `env:"EDR_AGENT_MANAGEMENT_INTERNAL_TLS_CERT_FILE,required"`
	InternalTLSKeyFile  string `env:"EDR_AGENT_MANAGEMENT_INTERNAL_TLS_KEY_FILE,required"`
	// AgentCertTTL: hạn chứng chỉ agent, mặc định 10 năm (87600h, 04.3 mục 9.7).
	AgentCertTTL time.Duration `env:"EDR_AGENT_MANAGEMENT_AGENT_CERT_TTL" envDefault:"87600h"`
	// LostAfter: thời gian offline trước khi báo mất liên lạc lâu, mặc định 30 ngày.
	LostAfter time.Duration `env:"EDR_AGENT_MANAGEMENT_LOST_AFTER" envDefault:"720h"`
	// UninstallKeyDir chứa khoá AES-256 riêng của Agent Management, mount
	// chỉ đọc. UninstallKeyVersion chọn tệp khoá dùng cho lần ghi mới.
	UninstallKeyDir     string `env:"EDR_AGENT_MANAGEMENT_UNINSTALL_KEY_DIR,required"`
	UninstallKeyVersion string `env:"EDR_AGENT_MANAGEMENT_UNINSTALL_KEY_VERSION" envDefault:"v1"`
	// KafkaBrokers là các địa chỉ Redpanda (phân cách bằng dấu phẩy). Worker
	// gửi cảnh báo đã commit lên alert, đọc agent.status và agent.cmdresult.
	KafkaBrokers []string `env:"EDR_AGENT_MANAGEMENT_KAFKA_BROKERS,required" envSeparator:","`
	// ContentJitter: Agent chờ ngẫu nhiên từ 0 tới giá trị này rồi mới tải bộ nhận diện (06.20 mục 35). Ngắn hơn của gói
	// Agent vì phần phải tải nhỏ, và bản sửa bộ nhận diện cần tới Máy sớm. Lệnh rút không chờ khoảng này.
	ContentJitter time.Duration `env:"EDR_AGENT_MANAGEMENT_CONTENT_JITTER" envDefault:"5m"`
}

// UpgradeConfig là phần cấu hình của việc nâng cấp Agent mà cả service lẫn lệnh quản trị đọc: lệnh nào ghi cây nhóm
// cũng ghi khoảng chờ này vào nội dung phiên bản đích, nên hai bên phải đọc cùng một giá trị.
type UpgradeConfig struct {
	// UpgradeJitter: Agent chờ ngẫu nhiên từ 0 tới giá trị này rồi mới tải gói, để cả tổ chức không tải cùng lúc (06.21
	// mục 17). Đổi thì lần khởi động kế tiếp ghi lại nội dung của mọi nhóm có đích.
	UpgradeJitter time.Duration `env:"EDR_AGENT_MANAGEMENT_UPGRADE_JITTER" envDefault:"30m"`
}

// maxUpgradeJitter là giá trị lớn nhất của EDR_AGENT_MANAGEMENT_UPGRADE_JITTER (06.21 mục 17).
const maxUpgradeJitter = 24 * time.Hour

// maxContentJitter là giá trị lớn nhất của EDR_AGENT_MANAGEMENT_CONTENT_JITTER (06.20 mục 35).
const maxContentJitter = 24 * time.Hour

// check trả lỗi khi khoảng chờ âm hoặc quá maxUpgradeJitter. 0 hợp lệ: Agent tải ngay.
func (c UpgradeConfig) check() error {
	if c.UpgradeJitter < 0 || c.UpgradeJitter > maxUpgradeJitter {
		return errors.New("EDR_AGENT_MANAGEMENT_UPGRADE_JITTER phải nằm trong khoảng 0 tới 24h")
	}
	return nil
}

// Migrate chạy các migration nhúng trong binary lên db bằng role migration.
// Lệnh migrate gọi trước khi phục vụ, với ctx huỷ khi phải dừng. Bài kiểm
// thử tích hợp cũng dùng hàm này để dựng database thật.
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
// Trình tự: kiểm cấu hình → đọc danh tính mTLS → mở PostgreSQL bằng role
// runtime → mở Agent CA → dựng producer cảnh báo, consumer agent.status và
// consumer agent.cmdresult → đăng ký các bộ đếm và số đo (giờ quan sát bị từ
// chối, quan sát bị bỏ, tin agent.status sai dạng, chặng Agent, bằng chứng thu
// hồi khẩn cấp, phiên không nhận ra, phạm vi chặn, hàng chờ kiểm toán, đường
// lệnh, đường policy, bộ nhận diện, tệp cách ly, gỡ Agent) → tự sửa cây nhóm và policy đích
// (lỗi thì chỉ ghi log) → mở cổng gRPC nội bộ → chạy các vòng nền (gửi cảnh báo,
// gửi bản sao kiểm toán lên topic audit, đọc agent.status, đọc kết quả lệnh, đọc
// báo cáo quét, tệp cách ly và tin gỡ, chỉnh ngoại lệ tệp theo kết quả lệnh, tính
// Máy im lặng khi nâng cấp, báo policy đổi, đếm Máy theo trạng thái policy và bộ
// nhận diện, đếm bí mật mã gỡ chờ giao, phục hồi bằng chứng thu hồi, xoá lịch sử
// policy quá hạn, gửi cảnh báo lớp bảo vệ, quét Máy đang tắt lớp bảo vệ rồi im
// lặng) → đăng ký
// kiểm tra "postgres" cho /readyz → báo sẵn sàng → chờ tín hiệu dừng → dừng
// gRPC (chờ lời gọi đang chạy xong) → đóng consumer, producer và database.
// Compose chạy xong lệnh migrate trước khi khởi động tiến trình phục vụ.
//
// Tham số:
//   - ctx:       huỷ khi service phải dừng.
//   - rt:        logger, health, metric do khung chạy cấp.
//   - cfg:       cấu hình đã đọc.
//   - kafkaOpts: TLS và danh tính SCRAM của Redpanda do lệnh chạy service nạp.
//
// Trả lỗi khi EDR_AGENT_MANAGEMENT_LOST_AFTER không dương, EDR_AGENT_MANAGEMENT_UPGRADE_JITTER hay
// EDR_AGENT_MANAGEMENT_CONTENT_JITTER ngoài khoảng, không đọc được danh tính mTLS, không mở được database hay CA, cấu hình
// Kafka sai, một bộ đếm hay số đo không đăng ký được vào registry (trùng tên), không mở được cổng gRPC, hoặc gRPC dừng bất
// thường.
func Run(ctx context.Context, rt *app.Runtime, cfg Config, kafkaOpts ...kgo.Opt) error {
	// Kiểm đúng như thông báo: 0 cũng không phải khoảng dương, và nếu cho qua
	// thì NewGRPCServer âm thầm thay bằng 30 ngày.
	if cfg.LostAfter <= 0 {
		return errors.New("EDR_AGENT_MANAGEMENT_LOST_AFTER phải là một khoảng thời gian dương")
	}
	if err := cfg.check(); err != nil {
		return err
	}
	if cfg.ContentJitter < 0 || cfg.ContentJitter > maxContentJitter {
		return errors.New("EDR_AGENT_MANAGEMENT_CONTENT_JITTER phải nằm trong khoảng 0 tới 24h")
	}
	identity, err := mtls.Load(cfg.InternalTLSCAFile, cfg.InternalTLSCertFile, cfg.InternalTLSKeyFile, mtls.AgentManagement)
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
	ca, err := LoadCA(cfg.CADir)
	if err != nil {
		return fmt.Errorf("mở CA (chạy \"edr-agent-management ca init\" trước): %w", err)
	}

	secrets, err := LoadUninstallSecrets(cfg.UninstallKeyDir, cfg.UninstallKeyVersion)
	if err != nil {
		return err
	}
	producer, err := kgo.NewClient(append([]kgo.Opt{
		kgo.SeedBrokers(cfg.KafkaBrokers...),     // Broker tìm leader của topic alert đã tạo.
		kgo.RequiredAcks(kgo.AllISRAcks()),       // Đợi xác nhận của mọi bản sao đồng bộ.
		kgo.AllowIdempotentProduceCancellation(), // Huỷ khi dừng, outbox giữ ID để gửi lại.
	}, kafkaOpts...)...)
	if err != nil {
		return fmt.Errorf("cấu hình gửi cảnh báo: %w", err)
	}
	defer producer.Close()
	consumer, err := NewStatusConsumer(cfg.KafkaBrokers, agentpresencecontract.Topic, kafkaOpts...)
	if err != nil {
		return fmt.Errorf("cấu hình đọc trạng thái Agent: %w", err)
	}
	defer consumer.Close()
	rejected := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "edr_agent_management_invalid_observation_times_total", // Đếm chung cho Hello và bản tin trạng thái.
		Help: "Number of missing or invalid agent observation timestamps.",
	})
	if err := rt.Metrics.Register(rejected); err != nil {
		return fmt.Errorf("đăng ký bộ đếm giờ quan sát Agent: %w", err)
	}
	skipped := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "edr_agent_management_skipped_observations_total", // Quan sát agent.status bỏ sau lỗi dữ liệu hoặc hết hạn thử lại.
		Help: "Number of agent presence observations skipped after a permanent database error or exhausted retries.",
	})
	if err := rt.Metrics.Register(skipped); err != nil {
		return fmt.Errorf("đăng ký bộ đếm quan sát Agent bị bỏ: %w", err)
	}
	unsendable := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "edr_agent_management_unsendable_alerts_total", // Dòng outbox cảnh báo bị bỏ qua vì không dựng được bản tin.
		Help: "Number of alert outbox rows skipped because no message could be built from them.",
	})
	if err := rt.Metrics.Register(unsendable); err != nil {
		return fmt.Errorf("đăng ký bộ đếm cảnh báo không gửi được: %w", err)
	}
	// Tin agent.status bị bỏ vì sai header, protobuf hay key (06.1 Q19).
	invalidStatus := NewStatusRecordErrors()
	if err := rt.Metrics.Register(invalidStatus); err != nil {
		return fmt.Errorf("đăng ký bộ đếm tin agent.status sai dạng: %w", err)
	}
	// Chặng Agent của tình trạng thu thập: Prometheus scrape cổng quản trị,
	// Event Search đọc lại theo nhóm (LLD 9.1 mục 5.2).
	if err := rt.Metrics.Register(NewAgentStageCollector(db, time.Now, rt.Log)); err != nil {
		return fmt.Errorf("đăng ký số đo chặng Agent: %w", err)
	}
	evidence := newRevocationEvidenceCounter()
	if err := rt.Metrics.Register(evidence); err != nil {
		return fmt.Errorf("đăng ký bộ đếm bằng chứng thu hồi khẩn cấp: %w", err)
	}
	unrecognized := NewUnrecognizedSessions()
	if err := rt.Metrics.Register(unrecognized); err != nil {
		return fmt.Errorf("đăng ký bộ đếm phiên không nhận ra: %w", err)
	}
	// Số khoảng đang chặn sau khôi phục và tuổi khoảng lâu nhất (06.1 Q50
	// bước 5; LLD 9.1 mục 5.2), đọc bảng chặn mỗi lần scrape.
	if err := rt.Metrics.Register(NewReceiveHoldCollector(db, rt.Log)); err != nil {
		return fmt.Errorf("đăng ký số đo phạm vi chặn: %w", err)
	}
	recorder := audit.New(mtls.AgentManagement, rt.Log, rt.Metrics)
	// Bản sao kiểm toán đi lên topic audit để Identity & Access gom (06.23 mục
	// 8.4). Dùng chung producer: cùng yêu cầu xác nhận và huỷ được khi dừng.
	auditCopies, err := audit.NewSender(db, producer, auditcontract.NewRecord, auditcontract.NewWatermark(mtls.AgentManagement), rt.Log, rt.Metrics)
	if err != nil {
		return err
	}
	// Kết quả lệnh do Gateway ghi lên agent.cmdresult (LLD 9.3 mục 6.4).
	commandMetrics, err := NewCommandMetrics(rt.Metrics)
	if err != nil {
		return err
	}
	policyMetrics, err := NewPolicyMetrics(rt.Metrics)
	if err != nil {
		return err
	}
	upgradeMetrics, err := NewUpgradeMetrics(rt.Metrics)
	if err != nil {
		return err
	}
	contentMetrics, err := NewContentMetrics(rt.Metrics)
	if err != nil {
		return err
	}
	quarantineMetrics, err := NewQuarantineMetrics(rt.Metrics)
	if err != nil {
		return err
	}
	uninstallMetrics, err := NewUninstallMetrics(rt.Metrics)
	if err != nil {
		return err
	}
	protectionMetrics, err := NewProtectionMetrics(rt.Metrics)
	if err != nil {
		return err
	}
	// Báo Agent Gateway sau khi sửa policy hoặc chuyển Máy (LLD 9.3 mục 19 bước 2).
	policyNotices := NewPolicyNotices(db, producer, time.Now, rt.Log)
	commandConsumer := CommandConsumerOptions{
		Brokers: cfg.KafkaBrokers, // Cùng Redpanda với agent.status.
		Kafka:   kafkaOpts,        // TLS và danh tính SCRAM của service.
		// Consumer dừng song song với gRPC và cũng phải xong trong hạn dừng. Phần
		// này dương với mọi EDR_SHUTDOWN_TIMEOUT dương.
		LeaveTimeout: cfg.ShutdownTimeout - cfg.DrainTimeout(),
		Now:          time.Now, // Đồng hồ ghi vào các mốc của lệnh.
		Log:          rt.Log,
		Metrics:      commandMetrics,
	}
	// Topic do provision.sh tạo và phân quyền; tên group cố định, có trong ACL.
	commandConsumer.Topic, commandConsumer.Group = agentcommandcontract.ResultTopic, agentcommandcontract.ResultGroup
	commandResults, err := NewCommandResultConsumer(db, commandConsumer)
	if err != nil {
		return err
	}
	commandConsumer.Topic, commandConsumer.Group = rawcontract.ScanTopic, agentcommandcontract.ScanGroup
	commandConsumer.Quarantine = quarantineMetrics // Consumer này còn giữ danh sách tệp cách ly (LLD 9.4 mục 5).
	// Và áp tin gỡ Agent, có kiểm toán (LLD 9.7 mục 5.2).
	commandConsumer.Audit, commandConsumer.Uninstalls = recorder, uninstallMetrics
	lastScans, err := NewLastScanConsumer(db, commandConsumer)
	if err != nil {
		return err
	}

	// Trước khi mở cổng, để lời gọi đầu tiên đã thấy cây đúng (LLD 9.3 mục 20.2).
	if err := RepairGroupTree(ctx, db, recorder, cfg.UpgradeJitter); err != nil {
		rt.Log.WarnContext(ctx, "chưa tự sửa được cây nhóm và policy đích, lần khởi động sau làm lại", "err", err)
	}
	// Khôi phục bằng command restored của bản cũ thì chưa có khoá: làm nốt trước khi mở cổng (06.21 mục 10.1). Giao dịch riêng, vì
	// chung giao dịch thì bước này lỗi sẽ huỷ luôn việc sửa cây, mà việc đó chỉ được làm lại ở lần khởi động sau.
	if err := CompleteRestoreLock(ctx, db, recorder); err != nil {
		rt.Log.WarnContext(ctx, "chưa khoá được việc nâng cấp sau khi khôi phục, vòng quét làm lại", "err", err)
	}

	// Cũng trước khi mở cổng và trước mọi bên đọc: database dựng lại từ bản sao mà chưa ai chạy command restored thì một bản đã bị
	// bỏ hay quay lại có thể được giao tiếp (06.20 mục 27.3). Không kiểm được thì không chạy, để không giao nhầm.
	if _, err := CheckRestoredContent(ctx, db, recorder, rt.Log, contentMetrics); err != nil {
		return fmt.Errorf("kiểm bản database cho phần bộ nhận diện: %w", err)
	}

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("mở cổng gRPC nội bộ %s: %w", cfg.GRPCAddr, err)
	}
	gatewayContact := NewGatewayContact(time.Now)
	srv := NewGRPCServer(db, ca, identity, ServerOptions{
		Downlink:             producer,          // Cùng kết nối Kafka, dùng TryProduce cho gợi ý sau commit.
		AgentCertTTL:         cfg.AgentCertTTL,  // Hạn chứng chỉ cấp cho Agent lúc Enroll.
		LostAfter:            cfg.LostAfter,     // Ngưỡng offline để báo mất liên lạc lâu.
		UpgradeJitter:        cfg.UpgradeJitter, // Khoảng chờ ghi vào nội dung phiên bản đích.
		Log:                  rt.Log,            // Logger của tiến trình.
		Audit:                recorder,          // Mỗi lần ghi lỗi báo metric chung.
		UninstallSecrets:     secrets,           // Bộ mã hoá bí mật mới trước khi ghi Agent.
		RejectedObservations: rejected,          // Đếm giờ Hello không dùng được.
		RevocationEvidence:   evidence,          // Báo thiếu bằng chứng hoặc phải dùng dự phòng.
		UnrecognizedSessions: unrecognized,      // Tăng là database vừa lùi về bản cũ hoặc đồng hồ máy chủ sai.
		CommandMetrics:       commandMetrics,    // Cùng bộ số đo với các consumer.
		PolicyNotices:        policyNotices,     // Vòng phát chạy cùng các worker dưới đây.
		PolicyMetrics:        policyMetrics,     // Cùng bộ số đo với vòng đếm Máy.
		UpgradeMetrics:       upgradeMetrics,    // Kết quả nâng cấp và báo cáo sai khuôn.
		ContentJitter:        cfg.ContentJitter, // Khoảng chờ ghi vào nội dung mỗi lần phát hành bộ nhận diện.
		ContentMetrics:       contentMetrics,    // Cùng bộ số đo với consumer agent.status và vòng đếm Máy.
		GatewayContact:       gatewayContact,    // Vòng quét nâng cấp đọc, để biết Gateway còn hỏi được.
	})
	defer srv.Stop()
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	workerCtx, stopWorker := context.WithCancel(ctx)
	var workers sync.WaitGroup
	workers.Go(func() {
		runAgentAlertPublisher(workerCtx, db, producer, rt.Log, unsendable)
	})
	// Cảnh báo lớp bảo vệ: vòng gửi, và vòng quét Máy đang tắt rồi im lặng (LLD 9.4 mục 20.1 và 22.4).
	workers.Go(func() {
		RunProtectionAlertPublisher(workerCtx, db, producer, rt.Log, unsendable, protectionMetrics)
	})
	workers.Go(func() { NewProtectionSweeper(db, nil, rt.Log, protectionMetrics).Run(workerCtx) })
	workers.Go(func() {
		RunStatusConsumer(workerCtx, db, consumer, time.Now, rejected, skipped, invalidStatus, contentMetrics, protectionMetrics, rt.Log)
	})
	workers.Go(func() { lastScans.Run(workerCtx) })
	workers.Go(func() { NewCommandSweeper(db, time.Now, rt.Log, commandMetrics, commandResults).Run(workerCtx) })
	workers.Go(func() {
		NewQuarantineSweeper(db, time.Now, rt.Log, quarantineMetrics, policyNotices).Run(workerCtx)
	})
	workers.Go(func() {
		NewUpgradeSweeper(db, time.Now, rt.Log, upgradeMetrics, gatewayContact, recorder, producer, policyNotices).Run(workerCtx)
	})
	workers.Go(func() { runPolicyHistoryPurge(workerCtx, db, rt.Log) })
	workers.Go(func() {
		commandResults.Run(workerCtx) // Bản tin đang áp dở lúc huỷ được đọc lại ở lần chạy sau.
	})
	workers.Go(func() { NewPolicyCounter(db, time.Now, rt.Log, policyMetrics).Run(workerCtx) })
	workers.Go(func() { NewContentCounter(db, rt.Log, contentMetrics).Run(workerCtx) })
	workers.Go(func() { // Lượt quét đưa bản đang thử ra mọi Máy (06.20 mục 26.4).
		NewContentSweeper(db, time.Now, rt.Log, contentMetrics, recorder, policyNotices, cfg.ContentJitter).Run(workerCtx)
	})
	workers.Go(func() { // Cảnh báo giữ lại và nhắc nhập bộ nhận diện (06.20 mục 30).
		NewContentAlertPublisher(db, producer, rt.Log, unsendable).Run(workerCtx)
	})
	workers.Go(func() { NewSecretRotationCounter(db, time.Now, rt.Log, uninstallMetrics).Run(workerCtx) })
	workers.Go(func() {
		policyNotices.Run(workerCtx) // Bỏ ngay phần chưa phát khi huỷ, nên không kéo dài quá trình tắt.
	})
	workers.Go(func() {
		runRevocationAuditRecovery(workerCtx, db, recorder)
	})
	workers.Go(func() {
		auditCopies.Run(workerCtx) // Dừng ngay khi huỷ; dòng chưa gửi ở lại trong database.
	})
	defer func() {
		stopWorker()
		workers.Wait()
	}()

	observeCtx, stopObserve := context.WithCancel(ctx)
	defer stopObserve()
	identity.ObserveExpiry(observeCtx, rt.Log, rt.Metrics)
	rt.Health.Add("postgres", db.PingContext)
	rt.Health.MarkReady()
	rt.Log.Info("Agent Management sẵn sàng", "grpc_addr", ln.Addr().String())

	select {
	case err := <-serveErr:
		// Serve chỉ trả về trước khi bị dừng khi cổng lỗi.
		return fmt.Errorf("gRPC nội bộ dừng bất thường: %w", err)
	case <-ctx.Done():
	}
	stopGRPC(srv, cfg.DrainTimeout())
	if err := <-serveErr; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return fmt.Errorf("gRPC nội bộ: %w", err)
	}
	return nil
}

// stopGRPC dừng gRPC server êm: không nhận lời gọi mới, chờ lời gọi đang
// chạy xong (Enroll có hạn 5 giây ở Gateway). Quá hạn thì cắt hẳn, để tổng
// thời gian dừng vẫn trong EDR_SHUTDOWN_TIMEOUT.
//
// Tham số:
//   - srv:   gRPC server nội bộ đang chạy.
//   - drain: thời gian chờ lời gọi đang chạy (config.Base.DrainTimeout, 10
//     giây với EDR_SHUTDOWN_TIMEOUT mặc định 15 giây).
func stopGRPC(srv *grpc.Server, drain time.Duration) {
	done := make(chan struct{})
	go func() {
		srv.GracefulStop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(drain):
		srv.Stop()
	}
}
