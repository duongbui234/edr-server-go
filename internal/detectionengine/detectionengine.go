// Package detectionengine là container Detection engine (04.3 mục 8.1, LLD
// 06.16): định kỳ chạy các luật phát hiện trên kho sự kiện, ghi kết quả vào sổ
// khớp, rồi gửi cảnh báo lên topic alert.
//
// Hiện có khung dịch vụ và sổ khớp (gói ledger). Đọc kho theo luật và gửi topic
// là bước 5 của LLD mục 14, nên dịch vụ chưa phát cảnh báo nào.
package detectionengine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/eventstorecontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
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
)

// Config là cấu hình của Detection engine (LLD 06.16 mục 12): phần chung cộng
// biến riêng. app.Run đọc struct này trước khi mở cổng nào.
type Config struct {
	config.Base
	// DatabaseURL: chuỗi kết nối tới edr_detection_engine bằng role runtime. Bắt buộc.
	DatabaseURL string `env:"EDR_DETECTION_ENGINE_DATABASE_URL,required"`
	// ClickHouseURL: địa chỉ https của kho sự kiện trong mạng data. Bắt buộc.
	ClickHouseURL string `env:"EDR_DETECTION_ENGINE_CLICKHOUSE_URL,required"`
	// ClickHousePassword: mật khẩu tài khoản chỉ đọc edr_detection. Bắt buộc.
	ClickHousePassword string `env:"EDR_DETECTION_ENGINE_CLICKHOUSE_PASSWORD,required"`
	// ClickHouseCAFile: CA mà triển khai dùng để ký chứng chỉ của kho. Bắt buộc.
	ClickHouseCAFile string `env:"EDR_DETECTION_ENGINE_CLICKHOUSE_CA_FILE,required"`
	// AgentManagementAddr: "host:port" gRPC của Agent Management, nơi lấy phạm vi
	// bị chặn sau khôi phục. Bắt buộc.
	AgentManagementAddr string `env:"EDR_DETECTION_ENGINE_AGENT_MANAGEMENT_ADDR,required"`
	// InternalCAFile, InternalCertFile, InternalKeyFile: Internal CA và cặp khoá mà
	// dịch vụ trình ra khi gọi Agent Management, từ volume riêng của nó.
	InternalCAFile   string `env:"EDR_DETECTION_ENGINE_INTERNAL_CA_FILE" envDefault:"/etc/edr/internal-tls/ca.crt"`
	InternalCertFile string `env:"EDR_DETECTION_ENGINE_INTERNAL_CERT_FILE" envDefault:"/etc/edr/internal-tls/tls.crt"`
	InternalKeyFile  string `env:"EDR_DETECTION_ENGINE_INTERNAL_KEY_FILE" envDefault:"/etc/edr/internal-tls/tls.key"`
	// MaxSlice: lát đọc dài nhất của luật đang chạy, tròn giây, từ 1 giây tới 15 phút.
	MaxSlice time.Duration `env:"EDR_DETECTION_ENGINE_MAX_SLICE" envDefault:"5m"`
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
// danh tính → mở PostgreSQL, kho sự kiện và Agent Management → đăng ký số đo và
// kiểm tra sẵn sàng → chuyển cảnh báo hết cooldown tới khi có tín hiệu dừng.
//
// Tham số:
//   - ctx: huỷ khi dịch vụ phải dừng.
//   - rt:  logger, health, registry metric do khung chạy cấp.
//   - cfg: cấu hình đã đọc.
//
// Trả lỗi khi cấu hình sai, không đọc được danh tính hay CA, hoặc không mở được
// PostgreSQL. Kho sự kiện hay Agent Management chưa lên thì dịch vụ vẫn chạy và
// /readyz nêu tên phần còn thiếu.
func Run(ctx context.Context, rt *app.Runtime, cfg Config) error {
	limits, err := cfg.limits()
	if err != nil {
		return err
	}
	endpoint, err := storetls.ParseEndpoint(cfg.ClickHouseURL)
	if err != nil || endpoint.Scheme != "https" {
		// Không in giá trị: người vận hành có thể đã gõ nhầm mật khẩu vào URL.
		return errors.New("EDR_DETECTION_ENGINE_CLICKHOUSE_URL phải là địa chỉ https, không kèm tài khoản hay đường dẫn")
	}
	storeTLS, err := storetls.ClientConfig(cfg.ClickHouseCAFile)
	if err != nil {
		return err
	}
	id, err := mtls.Load(cfg.InternalCAFile, cfg.InternalCertFile, cfg.InternalKeyFile, Name)
	if err != nil {
		return err
	}
	agents, err := id.Dial(cfg.AgentManagementAddr, mtls.AgentManagement)
	if err != nil {
		return fmt.Errorf("EDR_DETECTION_ENGINE_AGENT_MANAGEMENT_ADDR: %w", err)
	}
	defer func() { _ = agents.Close() }() // Dịch vụ sắp thoát, không còn lời gọi nào.

	// Transport không khai Proxy nên luôn nối thẳng tới kho, kể cả khi máy có biến
	// HTTPS_PROXY: truy vấn mang mật khẩu không đi qua bên thứ ba.
	transport := &http.Transport{TLSClientConfig: storeTLS}
	defer transport.CloseIdleConnections()
	store := eventread.NewStore(endpoint, eventstorecontract.DetectionUser, cfg.ClickHousePassword, &http.Client{
		Transport: transport,
		// Kho trả chuyển hướng thì dừng ở đó, không gửi truy vấn và mật khẩu sang máy khác.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}, clockSkew)
	holds := fetchHolds(am.NewAgentAdministrationServiceClient(agents), time.Now)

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

	if err := rt.Metrics.Register(newHorizonCollector(store.Horizon, rt.Log)); err != nil {
		return fmt.Errorf("đăng ký số đo mốc đọc: %w", err)
	}
	id.ObserveExpiry(ctx, rt.Log, rt.Metrics)
	// Thiếu một trong ba thì không luật nào chạy được, nên cả ba đều quyết định
	// trạng thái sẵn sàng. Hỏi đúng câu mà vòng quét sẽ hỏi: ping thành công không
	// cho biết tài khoản có quyền đọc mốc hay chứng chỉ có được gọi RPC đó không.
	rt.Health.Add("postgres", db.PingContext)
	rt.Health.Add("event-store", func(ctx context.Context) error {
		_, err := store.Horizon(ctx)
		return err
	})
	rt.Health.Add("agent-management", func(ctx context.Context) error {
		_, err := holds(ctx)
		return err
	})
	rt.Health.MarkReady()
	rt.Log.Info("Detection engine sẵn sàng", "max_slice", cfg.MaxSlice.String(), "group_start", cfg.GroupStart)

	runCooldown(ctx, book.FlushDue, rt.Log)
	return nil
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

// flushOnce chạy một lượt flush có hạn cooldownTimeout. Trả lỗi của flush.
func flushOnce(ctx context.Context, flush func(context.Context) (int, error)) error {
	ctx, cancel := context.WithTimeout(ctx, cooldownTimeout)
	defer cancel()
	_, err := flush(ctx)
	return err
}
