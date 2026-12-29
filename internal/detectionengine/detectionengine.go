// Package detectionengine là container Detection engine (04.3 mục 8.1, LLD
// 06.16): định kỳ chạy các luật phát hiện trên kho sự kiện, ghi kết quả vào sổ
// khớp, rồi gửi cảnh báo lên topic alert. API Gateway đọc luật qua cổng gRPC của
// nó (server.go).
//
// Mỗi tiến trình chạy các goroutine sau, tất cả dừng khi dịch vụ dừng:
//
//	gRPC           trả danh sách luật và tình trạng chạy cho API Gateway (server.go)
//	runLane        2 goroutine quét luật lọc, 1 goroutine quét luật đếm, 1 goroutine
//	               đối chiếu IoC, 1 goroutine chia phiên giữa quét bù và chạy thử:
//	               nhận việc, đọc kho, ghi sổ khớp (scan.go)
//	runPublisher   gửi outbox lên topic alert (outbox.go)
//	runCooldown    chuyển cảnh báo hết cooldown sang outbox (tệp này)
//	runClockWatch  đưa mốc về trước khi đồng hồ kho lùi (tệp này)
//	runCleanup     mỗi giờ dọn dữ liệu cũ (tệp này)
package detectionengine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/auditcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/eventstorecontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
	"github.com/duongbui234/edr-server-go/internal/platform/storetls"
)

const (
	// Name là tên dịch vụ trong SAN của chứng chỉ nội bộ, log và metric.
	Name = mtls.DetectionEngine
	// DatabaseEnv là biến môi trường giữ chuỗi kết nối: role runtime khi chạy dịch
	// vụ, role migration khi chạy lệnh migrate.
	DatabaseEnv = "EDR_DETECTION_ENGINE_DATABASE_URL"

	// clockSkew là dung sai giữa đồng hồ của tiến trình này và của bên ghi hạn lưu
	// sự kiện, cùng mức mặc định với Event Search (06.4 mục 5).
	clockSkew = 5 * time.Second
	// holdsTimeout là hạn của một lần gọi GetUplinkHolds. Sổ khớp gọi nó khi đang
	// giữ khoá mà mọi lần ghi kết quả đều cần, và giao dịch im lặng quá 30 giây bị
	// PostgreSQL huỷ, nên hạn này phải ngắn hơn nhiều.
	holdsTimeout = 5 * time.Second

	// cooldownInterval là chu kỳ tìm cảnh báo hết cooldown (LLD 06.16 mục 8.1).
	cooldownInterval = time.Second
	// cooldownRetry là khoảng chờ sau một lượt lỗi, để log không đầy khi
	// PostgreSQL dừng lâu.
	cooldownRetry = 10 * time.Second
	// cooldownTimeout chặn một lượt treo khi mạng tới PostgreSQL đứt mà không báo lỗi.
	cooldownTimeout = 30 * time.Second

	// cleanupInterval là chu kỳ dọn dữ liệu cũ (LLD 06.16 mục 5).
	cleanupInterval = time.Hour
	// cleanupRetry là khoảng chờ sau một lượt dọn lỗi: đủ lâu để log không đầy khi
	// PostgreSQL dừng, đủ ngắn để một lỗi thoáng qua không làm lỡ cả giờ.
	cleanupRetry = 5 * time.Minute
	// cleanupTimeout chặn một lượt dọn bị treo. Lượt bị cắt giữa chừng thì lượt sau dọn
	// tiếp, vì mỗi lô đã commit riêng.
	cleanupTimeout = 10 * time.Minute

	// clockWatchInterval là nhịp so mốc an toàn với mốc cao nhất của mọi luật khi
	// không lượt quét nào làm việc đó (06.16 mục 4.1). Đồng hồ kho lùi một đoạn ngắn
	// hơn nhịp này rồi đuổi kịp thì không thấy được.
	clockWatchInterval = time.Second
	// clockWatchTimeout chặn một lượt so bị treo ở kho hay ở PostgreSQL.
	clockWatchTimeout = 20 * time.Second

	// forwardRulesTimeout là hạn một lượt tạo luật chuyển thẳng: hỏi kho rồi hai giao dịch ngắn.
	forwardRulesTimeout = 20 * time.Second
)

// StoreConfig là cách nối tới hai kho của Detection engine. Dịch vụ và lệnh seed cùng
// cần phần này.
type StoreConfig struct {
	// DatabaseURL: chuỗi kết nối tới edr_detection_engine bằng role runtime. Bắt buộc.
	DatabaseURL string `env:"EDR_DETECTION_ENGINE_DATABASE_URL,required"`
	// ClickHouseURL: địa chỉ https của kho sự kiện trong mạng data. Bắt buộc.
	ClickHouseURL string `env:"EDR_DETECTION_ENGINE_CLICKHOUSE_URL,required"`
	// ClickHousePassword: mật khẩu tài khoản chỉ đọc edr_detection. Bắt buộc.
	ClickHousePassword string `env:"EDR_DETECTION_ENGINE_CLICKHOUSE_PASSWORD,required"`
	// ClickHouseCAFile: CA mà triển khai dùng để ký chứng chỉ của kho. Bắt buộc.
	ClickHouseCAFile string `env:"EDR_DETECTION_ENGINE_CLICKHOUSE_CA_FILE,required"`
}

// openStore dựng đường đọc kho sự kiện bằng tài khoản edr_detection. Chưa nối tới
// kho.
//
// Trả đường đọc và hàm đóng các kết nối đang rảnh. Lỗi khi địa chỉ không phải https
// hoặc không đọc được CA.
func (c StoreConfig) openStore() (*eventread.Store, func(), error) {
	endpoint, err := storetls.ParseEndpoint(c.ClickHouseURL)
	if err != nil || endpoint.Scheme != "https" {
		// Không in giá trị: người vận hành có thể đã gõ nhầm mật khẩu vào URL.
		return nil, nil, errors.New("EDR_DETECTION_ENGINE_CLICKHOUSE_URL phải là địa chỉ https, không kèm tài khoản hay đường dẫn")
	}
	tlsConfig, err := storetls.ClientConfig(c.ClickHouseCAFile)
	if err != nil {
		return nil, nil, err
	}
	// Transport không khai Proxy nên luôn nối thẳng tới kho, kể cả khi máy có biến
	// HTTPS_PROXY: truy vấn mang mật khẩu không đi qua bên thứ ba.
	transport := &http.Transport{TLSClientConfig: tlsConfig}
	return eventread.NewStore(endpoint, eventstorecontract.DetectionUser, c.ClickHousePassword, &http.Client{
		Transport: transport,
		// Kho trả chuyển hướng thì dừng ở đó, không gửi truy vấn và mật khẩu sang máy khác.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}, clockSkew), transport.CloseIdleConnections, nil
}

// Config là cấu hình của Detection engine (LLD 06.16 mục 12): phần chung cộng
// biến riêng. app.Run đọc struct này trước khi mở cổng nào.
type Config struct {
	config.Base
	StoreConfig
	// AgentManagementAddr: "host:port" gRPC của Agent Management, nơi lấy phạm vi
	// bị chặn sau khôi phục. Bắt buộc.
	AgentManagementAddr string `env:"EDR_DETECTION_ENGINE_AGENT_MANAGEMENT_ADDR,required"`
	// KafkaBrokers: danh sách host:port của Redpanda, phân tách bởi dấu phẩy, nơi gửi
	// topic alert. Bắt buộc. Tên, mật khẩu và CA đọc từ EDR_KAFKA_* chung của mọi
	// dịch vụ.
	KafkaBrokers []string `env:"EDR_DETECTION_ENGINE_KAFKA_BROKERS,required" envSeparator:","`
	// InternalCAFile, InternalCertFile, InternalKeyFile: Internal CA và cặp khoá mà
	// dịch vụ trình ra khi gọi Agent Management, từ volume riêng của nó.
	InternalCAFile   string `env:"EDR_DETECTION_ENGINE_INTERNAL_CA_FILE" envDefault:"/etc/edr/internal-tls/ca.crt"`
	InternalCertFile string `env:"EDR_DETECTION_ENGINE_INTERNAL_CERT_FILE" envDefault:"/etc/edr/internal-tls/tls.crt"`
	InternalKeyFile  string `env:"EDR_DETECTION_ENGINE_INTERNAL_KEY_FILE" envDefault:"/etc/edr/internal-tls/tls.key"`
	// InternalServerCertFile, InternalServerKeyFile: cặp khoá thứ hai, chỉ để nhận
	// lời gọi của API Gateway (06.16 việc mở 12). Một chứng chỉ nội bộ chỉ có một
	// mục đích TLS, nên lộ cặp này không cho ai gọi được Agent Management.
	InternalServerCertFile string `env:"EDR_DETECTION_ENGINE_INTERNAL_SERVER_CERT_FILE" envDefault:"/etc/edr/internal-tls/server/tls.crt"`
	InternalServerKeyFile  string `env:"EDR_DETECTION_ENGINE_INTERNAL_SERVER_KEY_FILE" envDefault:"/etc/edr/internal-tls/server/tls.key"`
	// GRPCAddr: địa chỉ nghe của cổng gRPC mà API Gateway gọi.
	GRPCAddr string `env:"EDR_DETECTION_ENGINE_GRPC_ADDR" envDefault:":8080"`
	// MaxSlice: lát đọc dài nhất của luật đang chạy, tròn giây, từ 1 giây tới 15 phút.
	MaxSlice time.Duration `env:"EDR_DETECTION_ENGINE_MAX_SLICE" envDefault:"5m"`
	// MaxMatches: số sự kiện nhiều nhất một luật được khớp trong một lát. Vượt thì lát
	// được chia nhỏ. Phải dương.
	MaxMatches int `env:"EDR_DETECTION_ENGINE_MAX_MATCHES" envDefault:"5000"`
	// AlertMatches: số kết quả lưu nhiều nhất cho một cảnh báo, ít nhất minAlertMatches.
	AlertMatches int `env:"EDR_DETECTION_ENGINE_ALERT_MATCHES" envDefault:"1000"`
	// DailyMatches: số kết quả một ngày của một luật trước khi sổ khớp hạ trần. Phải dương.
	DailyMatches int `env:"EDR_DETECTION_ENGINE_DAILY_MATCHES" envDefault:"50000"`
	// GroupStart: giờ UTC bắt đầu cửa sổ gộp và ngày phát hiện của trần ngày, dạng
	// HH:MM. Mặc định là 03:00 giờ Việt Nam.
	GroupStart string `env:"EDR_DETECTION_ENGINE_GROUP_START" envDefault:"20:00"`
}

const (
	minSlice = time.Second
	maxSlice = 15 * time.Minute
	// minAlertMatches bằng hai lần ngưỡng đếm lớn nhất (500, LLD 06.16 mục 3.3).
	// Thấp hơn thì một luật đếm có thể đầy trần ngay ở lần khớp đầu tiên.
	minAlertMatches = 1000
	// groupStartFormat là khuôn giờ HH:MM của Go.
	groupStartFormat = "15:04"
)

// limits kiểm các giới hạn và đổi sang tuỳ chọn của sổ khớp. Trả lỗi nêu tên mọi
// biến sai, để người vận hành sửa một lần là đủ. Giá trị sai không được thay bằng
// mặc định: luật sẽ chạy với giới hạn khác điều người vận hành tưởng.
func (c Config) limits() (ledger.Options, error) {
	var errs []error
	if c.MaxSlice < minSlice || c.MaxSlice > maxSlice || c.MaxSlice%time.Second != 0 {
		errs = append(errs, fmt.Errorf("EDR_DETECTION_ENGINE_MAX_SLICE phải tròn giây, từ %v tới %v, đang là %v", minSlice, maxSlice, c.MaxSlice))
	}
	if c.MaxMatches <= 0 {
		errs = append(errs, fmt.Errorf("EDR_DETECTION_ENGINE_MAX_MATCHES phải dương, đang là %d", c.MaxMatches))
	}
	if c.AlertMatches < minAlertMatches {
		errs = append(errs, fmt.Errorf("EDR_DETECTION_ENGINE_ALERT_MATCHES phải từ %d trở lên, đang là %d", minAlertMatches, c.AlertMatches))
	}
	if c.DailyMatches <= 0 {
		errs = append(errs, fmt.Errorf("EDR_DETECTION_ENGINE_DAILY_MATCHES phải dương, đang là %d", c.DailyMatches))
	}
	start, err := time.Parse(groupStartFormat, c.GroupStart)
	// Go nhận cả "3:00". So lại với khuôn để chỉ một cách viết được chấp nhận.
	if err != nil || start.Format(groupStartFormat) != c.GroupStart {
		errs = append(errs, fmt.Errorf("EDR_DETECTION_ENGINE_GROUP_START phải có dạng HH:MM, đang là %q", c.GroupStart))
	}
	return ledger.Options{
		MaxSlice:     c.MaxSlice,
		AlertMatches: c.AlertMatches,
		DailyMatches: c.DailyMatches,
		GroupStart:   time.Duration(start.Hour())*time.Hour + time.Duration(start.Minute())*time.Minute,
	}, errors.Join(errs...)
}

// Run là phần việc của dịch vụ, chạy trong khung app.Run: kiểm cấu hình → nạp
// hai danh tính → mở PostgreSQL, kho sự kiện, Agent Management và Redpanda → đăng
// ký số đo và kiểm tra sẵn sàng → mở cổng gRPC và chạy các vòng quét, gửi outbox,
// gửi bản sao kiểm toán, cooldown và canh đồng hồ kho tới khi có tín hiệu dừng.
//
// Tham số:
//   - ctx:       huỷ khi dịch vụ phải dừng.
//   - rt:        logger, health, registry metric do khung chạy cấp.
//   - cfg:       cấu hình đã đọc.
//   - kafkaOpts: TLS và danh tính Redpanda do lệnh chạy dịch vụ nạp từ EDR_KAFKA_*.
//
// Trả lỗi khi cấu hình sai, không đọc được danh tính hay CA, không mở được
// PostgreSQL hay cổng gRPC, hoặc cổng gRPC dừng bất thường. Kho sự kiện hay Agent Management chưa lên thì dịch vụ vẫn chạy và
// /readyz nêu tên phần còn thiếu. Redpanda chưa lên thì luật vẫn chạy, cảnh báo và
// bản sao kiểm toán nằm chờ trong database.
func Run(ctx context.Context, rt *app.Runtime, cfg Config, kafkaOpts ...kgo.Opt) error {
	limits, err := cfg.limits()
	if err != nil {
		return err
	}
	store, closeStore, err := cfg.openStore()
	if err != nil {
		return err
	}
	defer closeStore()
	id, err := mtls.Load(cfg.InternalCAFile, cfg.InternalCertFile, cfg.InternalKeyFile, Name)
	if err != nil {
		return err
	}
	inbound, err := mtls.Load(cfg.InternalCAFile, cfg.InternalServerCertFile, cfg.InternalServerKeyFile, Name)
	if err != nil {
		return fmt.Errorf("cặp khoá nhận lời gọi (ca provision-internal cấp): %w", err)
	}
	agents, err := id.Dial(cfg.AgentManagementAddr, mtls.AgentManagement)
	if err != nil {
		return fmt.Errorf("EDR_DETECTION_ENGINE_AGENT_MANAGEMENT_ADDR: %w", err)
	}
	defer func() { _ = agents.Close() }() // Dịch vụ sắp thoát, không còn lời gọi nào.

	now := time.Now // Một đồng hồ cho cả lúc chụp phạm vi chặn lẫn lúc xét ảnh chụp đó còn mới.
	// Mọi lần lấy phạm vi đi qua holdsSeen, để thấy lỗi kéo dài (mục 8.3).
	holdsSeen := &holdsWatch{now: now}
	holds := holdsSeen.wrap(fetchHolds(am.NewAgentAdministrationServiceClient(agents), now))

	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			rt.Log.Warn("đóng PostgreSQL", "err", err)
		}
	}()
	book := ledger.New(db, limits)
	producer, err := newProducer(cfg.KafkaBrokers, kafkaOpts...)
	if err != nil {
		return fmt.Errorf("tạo client Redpanda: %w", err)
	}
	defer producer.Close()
	// Bản sao kiểm toán lên topic audit đi bằng chính producer của topic alert
	// (06.23 mục 8).
	auditCopies, err := audit.NewSender(db, producer, auditcontract.NewRecord, auditcontract.NewWatermark(Name), rt.Log, rt.Metrics)
	if err != nil {
		return err
	}

	duration, compact, rejected := newScanDuration(), newCompactCounter(), newRejectedCounter()
	sourceApply, packageApply := newSourceApplyDuration(), newPackageApplyDuration()
	for _, c := range append(book.Collectors(), duration, compact, rejected, sourceApply, packageApply, newStateCollector(store.Horizon, book.Backlog, rt.Log)) {
		if err := rt.Metrics.Register(c); err != nil {
			return fmt.Errorf("đăng ký số đo: %w", err)
		}
	}
	id.ObserveExpiry(ctx, rt.Log, rt.Metrics, inbound) // Cặp nào hết hạn trước thì số đo báo cặp đó.
	// Thiếu một trong ba thì không luật nào chạy được, nên cả ba đều quyết định
	// trạng thái sẵn sàng. Redpanda không nằm trong đó: nó dừng thì luật vẫn chạy, và
	// edr_detection_outbox_oldest_seconds báo cảnh báo đang ứ. Hỏi đúng câu mà vòng
	// quét sẽ hỏi: ping thành công không cho biết tài khoản có quyền đọc mốc hay
	// chứng chỉ có được gọi RPC đó không.
	rt.Health.Add("postgres", db.PingContext)
	rt.Health.Add("event-store", func(ctx context.Context) error {
		_, err := store.Horizon(ctx)
		return err
	})
	rt.Health.Add("agent-management", func(ctx context.Context) error {
		_, err := holds(ctx)
		return err
	})
	var lc net.ListenConfig
	listener, err := lc.Listen(ctx, "tcp", cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("mở cổng gRPC Detection engine: %w", err)
	}
	defer func() { _ = listener.Close() }()         // Serve thường đã đóng; dòng này cho nhánh lỗi trước đó.
	recorder := audit.New(Name, rt.Log, rt.Metrics) // Kiểm toán của các RPC ghi luật; đăng ký số đo lỗi ghi một lần.
	// Thiếu luật này thì mọi cảnh báo về tình trạng phát hiện bị bỏ, nên không chạy tiếp.
	created, err := book.EnsureHealthRule(ctx, recorder)
	if err != nil {
		return err
	}
	if created {
		rt.Log.Info("đã tạo luật Tình trạng phát hiện", "rule_id", ledger.HealthRuleID)
	}
	server := NewGRPCServer(book, store.Horizon, time.Now, inbound, recorder, rt.Log, Timings{SourceApply: sourceApply, PackageApply: packageApply})
	// Cổng gRPC dừng bất thường thì các vòng nền cũng phải dừng để Run trả về được.
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	rt.Health.MarkReady()
	rt.Log.Info("Detection engine sẵn sàng", "max_slice", cfg.MaxSlice.String(), "group_start", cfg.GroupStart, "grpc_addr", listener.Addr().String())

	wake := make(chan struct{}, 1) // Một chỗ là đủ: vòng gửi luôn đọc hết outbox, nên hai tín hiệu liền nhau có nghĩa như một.
	notify := func() {
		select {
		case wake <- struct{}{}:
		default: // Tín hiệu trước chưa được nhận.
		}
	}
	// lane dựng scanner của một làn. kind là giá trị nhãn type của số đo thời gian đọc,
	// nên luật lọc, luật đếm và lượt chạy thử có đường p95 riêng.
	lane := func(which ledger.Lane, kind string) *scanner {
		return &scanner{
			lane: which, book: book, store: store, holds: holds, now: now, limit: cfg.MaxMatches,
			// Lúc dừng, mọi vòng phải xong trong DrainTimeout để còn thời gian đóng các kết
			// nối ở trên trước khi khung chạy báo quá hạn.
			release: min(releaseTimeout, cfg.DrainTimeout()),
			took:    duration.WithLabelValues(kind), wake: notify, log: rt.Log,
			compact: compact.WithLabelValues(kind), // Gọi ngay để nhãn có mặt với 0: lần đọc gọn đầu tiên cũng hiện trong increase().
		}
	}
	filters, counts := lane(ledger.Filters, "filter"), lane(ledger.Counts, "count")
	// Luật "Đối chiếu IoC" có goroutine riêng (06.17 mục 5.1).
	indicators := lane(ledger.Indicators, "ioc")
	// Quét bù và chạy thử đọc dữ liệu cũ bằng lát dài. Chúng có goroutine riêng để không
	// chiếm chỗ của goroutine nào đang chạy luật (mục 9).
	backfills, previews := lane(ledger.Backfill, "backfill"), lane(ledger.Previews, "preview")
	var loops sync.WaitGroup
	for range filterLanes {
		loops.Go(func() { runLane(ctx, filters.turn) })
	}
	for range countLanes {
		loops.Go(func() { runLane(ctx, counts.turn) })
	}
	for range indicatorLanes {
		loops.Go(func() { runLane(ctx, indicators.turn) })
	}
	for range historyLanes {
		turn := takeTurns(backfills.turn, previews.turn) // Mỗi goroutine một phiên riêng.
		loops.Go(func() { runLane(ctx, turn) })
	}
	loops.Go(func() {
		report := reportRejected(ctx, rejected, rt.Log)
		runPublisher(ctx, func(ctx context.Context) (int, error) { return book.Publish(ctx, producer.ProduceSync, report) }, wake, rt.Log)
	})
	// Redpanda chưa lên thì bản sao nằm chờ, như cảnh báo trong outbox.
	loops.Go(func() { auditCopies.Run(ctx) })
	loops.Go(func() {
		runCooldown(ctx, func(ctx context.Context) (int, error) {
			n, err := book.FlushDue(ctx)
			if n > 0 {
				notify()
			}
			return n, err
		}, rt.Log)
	})
	loops.Go(func() {
		runClockWatch(ctx, func(ctx context.Context) (time.Time, bool, error) {
			return book.WatchMarks(ctx, store.Horizon)
		}, rt.Log)
	})
	loops.Go(func() { runHoldsWatch(ctx, holdsSeen, holds, book.ReportHoldsDown, rt.Log) })
	loops.Go(func() {
		runForwardRules(ctx, func(ctx context.Context) (int, error) {
			horizon, err := store.Horizon(ctx) // Mốc đầu của luật: sự kiện ghi kho trước đó không được xét.
			if err != nil {
				return 0, fmt.Errorf("hỏi mốc đọc của kho sự kiện: %w", err)
			}
			return book.EnsureForwardRules(ctx, horizon.Safe, recorder)
		}, rt.Log)
	})
	loops.Go(func() {
		runCleanup(ctx, func(ctx context.Context) (ledger.Swept, error) { return book.Cleanup(ctx, store.Horizon) }, rt.Log)
	})
	loops.Go(func() {
		<-ctx.Done()
		drain(server, cfg.DrainTimeout()) // Chạy song song với các vòng, nên không cộng thêm vào thời gian dừng.
	})
	serveErr := server.Serve(listener) // Chạy tới khi drain dừng server.
	stopping := ctx.Err() != nil       // Phải đọc trước khi tự gọi stop.
	stop()
	loops.Wait() // Mọi vòng dừng theo ctx. Chờ hết rồi mới đóng PostgreSQL và client Redpanda.
	if serveErr != nil && !errors.Is(serveErr, grpc.ErrServerStopped) || !stopping {
		return fmt.Errorf("cổng gRPC Detection engine dừng bất thường: %w", serveErr)
	}
	return nil
}

// drain dừng cổng gRPC: chờ các lời gọi đang chạy xong trong limit, rồi cắt.
// limit là phần dành cho việc này trong EDR_SHUTDOWN_TIMEOUT.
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

// fetchHolds trả hàm lấy phạm vi bị chặn sau khôi phục từ Agent Management. Sổ
// khớp gọi nó trước mỗi lượt đọc kho (LLD 06.16 mục 4.6), /readyz gọi nó để biết
// đường gọi còn thông.
//
// Tham số:
//   - client: client gRPC mTLS, trình danh tính detection-engine.
//   - now:    đồng hồ của tiến trình, để biết ảnh chụp cũ hay mới.
//
// Hàm trả về báo lỗi khi Agent Management không trả lời trong holdsTimeout, từ
// chối, hoặc trả ảnh chụp thiếu. Khi đó không được đọc kho.
func fetchHolds(client am.AgentAdministrationServiceClient, now func() time.Time) ledger.FetchHolds {
	return func(ctx context.Context) (eventread.Holds, error) {
		ctx, cancel := context.WithTimeout(ctx, holdsTimeout)
		defer cancel()
		// Lấy giờ trước khi gọi: phạm vi đổi trong lúc chờ phản hồi thì ảnh chụp bị
		// coi là cũ hơn, không bao giờ mới hơn thực tế.
		takenAt := now()
		resp, err := client.GetUplinkHolds(ctx, &am.GetUplinkHoldsRequest{})
		if err != nil {
			return eventread.Holds{}, fmt.Errorf("lấy phạm vi bị chặn từ Agent Management: %w", err)
		}
		return eventread.NewHolds(resp, takenAt)
	}
}

// runCooldown mỗi giây chuyển các cảnh báo hết cooldown sang outbox, tới khi ctx
// bị huỷ. Lượt lỗi chỉ được ghi log: phần chờ còn nguyên trong PostgreSQL nên lượt
// sau chuyển tiếp.
//
// Tham số:
//   - flush: Ledger.FlushDue. Trả số bản tin đã chuyển, có thể kèm lỗi.
//   - log:   logger của tiến trình.
func runCooldown(ctx context.Context, flush func(context.Context) (int, error), log *slog.Logger) {
	timer := time.NewTimer(0) // Lượt đầu chạy ngay, để cảnh báo tới hạn trong lúc dịch vụ dừng không phải chờ thêm.
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		next := cooldownInterval
		if err := flushOnce(ctx, flush); err != nil && ctx.Err() == nil {
			log.ErrorContext(ctx, "chuyển cảnh báo hết cooldown", "err", err)
			next = cooldownRetry
		}
		timer.Reset(next)
	}
}

// runClockWatch mỗi giây so mốc an toàn của kho với mốc cao nhất của mọi luật, tới
// khi ctx bị huỷ. Lượt quét nào cũng làm việc này khi nhận việc; vòng này dành cho
// lúc không có việc để nhận, ví dụ mọi luật đang tạm dừng hoặc bị một tiến trình đã
// chết giữ. Không có nó thì đồng hồ kho lùi trong lúc đó, rồi đuổi kịp, là các dòng
// ghi trong khoảng ấy không ai xét. Cùng nhịp đó nó xét mốc nào đang chậm so với giờ
// kho, để báo cả khi không lượt quét nào chạy được.
//
// Tham số:
//   - check: Ledger.WatchMarks. Trả mốc an toàn đã đọc và true khi vừa đưa mốc
//     về trước.
//   - log:   logger của tiến trình.
func runClockWatch(ctx context.Context, check func(context.Context) (time.Time, bool, error), log *slog.Logger) {
	timer := time.NewTimer(0) // Lượt đầu chạy ngay: đồng hồ có thể đã lùi trong lúc dịch vụ dừng.
	defer timer.Stop()
	failures := 0 // Số lượt lỗi liên tiếp, quyết định thời gian chờ.
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		turn, cancel := context.WithTimeout(ctx, clockWatchTimeout)
		safe, rewound, err := check(turn)
		cancel()
		next := clockWatchInterval
		switch {
		case err != nil && ctx.Err() != nil: // Dịch vụ đang dừng thì lỗi huỷ là bình thường.
		case err != nil:
			failures++
			next = ledger.Backoff(failures, maxRetryWait) // Kho dừng lâu thì log không đầy.
			log.WarnContext(ctx, "chưa so được mốc với đồng hồ kho, sẽ thử lại", "err", err)
		default:
			failures = 0
			if rewound {
				log.WarnContext(ctx, clockBackMessage, "horizon", safe)
			}
		}
		timer.Reset(next)
	}
}

// runCleanup dọn dữ liệu cũ ngay khi dịch vụ lên rồi mỗi giờ, tới khi ctx bị huỷ (LLD
// 06.16 mục 5). Lượt lỗi chỉ được ghi log và thử lại sau cleanupRetry: phần chưa dọn
// còn nguyên, và không luật nào phụ thuộc vào việc dọn.
//
// Tham số:
//   - sweep: Ledger.Cleanup. Trả số dòng đã đụng, kể cả khi kèm lỗi.
//   - log:   logger của tiến trình.
func runCleanup(ctx context.Context, sweep func(context.Context) (ledger.Swept, error), log *slog.Logger) {
	timer := time.NewTimer(0) // Lượt đầu chạy ngay: dịch vụ khởi động lại mỗi giờ thì vẫn được dọn.
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		turn, cancel := context.WithTimeout(ctx, cleanupTimeout)
		swept, err := sweep(turn)
		cancel()
		if swept != (ledger.Swept{}) {
			log.InfoContext(ctx, "đã dọn dữ liệu cũ", "lost", swept.Lost, "expired", swept.Expired, "matches", swept.Matches,
				"outbox", swept.Outbox, "groups", swept.Groups, "scans", swept.Scans, "days", swept.Days, "iocs", swept.Iocs)
		}
		next := cleanupInterval
		if err != nil && ctx.Err() == nil { // Dịch vụ đang dừng thì lỗi huỷ là bình thường.
			log.WarnContext(ctx, "chưa dọn xong dữ liệu cũ, sẽ thử lại", "err", err)
			next = cleanupRetry
		}
		timer.Reset(next)
	}
}

// runForwardRules tạo hai luật chuyển điều EDR Agent báo lên thành cảnh báo (LLD 06.16
// mục 3.4) rồi thoát. Mốc đầu của luật theo đồng hồ của kho, mà kho có thể chưa lên lúc
// dịch vụ khởi động, nên thử lại tới khi được: thiếu hai luật này thì không phát hiện
// nào của Agent thành cảnh báo. Trong lúc đó các luật khác vẫn chạy.
//
// Tham số:
//   - ensure: hỏi mốc an toàn của kho rồi gọi Ledger.EnsureForwardRules. Trả số luật vừa
//     tạo, có thể kèm lỗi.
//   - log:    logger của tiến trình.
func runForwardRules(ctx context.Context, ensure func(context.Context) (int, error), log *slog.Logger) {
	timer := time.NewTimer(0) // Lượt đầu chạy ngay.
	defer timer.Stop()
	for failures := 1; ; failures++ {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		turn, cancel := context.WithTimeout(ctx, forwardRulesTimeout)
		created, err := ensure(turn)
		cancel()
		if created > 0 {
			log.InfoContext(ctx, "đã tạo luật chuyển thẳng cảnh báo tại máy", "count", created)
		}
		if err == nil || ctx.Err() != nil { // Xong, hoặc dịch vụ đang dừng nên lỗi huỷ là bình thường.
			return
		}
		log.WarnContext(ctx, "chưa tạo được luật chuyển thẳng cảnh báo tại máy, sẽ thử lại", "err", err)
		timer.Reset(ledger.Backoff(failures, maxRetryWait))
	}
}

// flushOnce chạy một lượt flush có hạn cooldownTimeout. Trả lỗi của flush.
func flushOnce(ctx context.Context, flush func(context.Context) (int, error)) error {
	ctx, cancel := context.WithTimeout(ctx, cooldownTimeout)
	defer cancel()
	_, err := flush(ctx)
	return err
}
