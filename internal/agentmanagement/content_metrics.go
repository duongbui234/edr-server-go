package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// Vì sao một lần xin nạp bị từ chối. Cũng là nhãn reason của edr_agent_management_content_loads_refused_total.
const (
	contentRefusedNoAnswer = "no_answer"   // Quãng chạy thứ tư với cùng quyết định mà chưa quãng nào báo được kết quả.
	contentRefusedNotDue   = "not_due"     // Máy không còn được giao đúng bản và dấu đó, hoặc gói đã hỏng trên Máy này.
	contentRefusedInvalid  = "invalid"     // Phiên bản hay run_id sai khuôn.
	contentIgnoredVersion  = "version"     // Phiên bản trong ContentStatus không phải ba số; phần đó không ghi.
	contentIgnoredFailure  = "failure"     // Lý do lỗi server chưa biết; ghi là other.
	contentIgnoredFuture   = "future_mark" // Dấu lớn hơn mọi dấu có thể có; ghi NULL.
	contentIgnoredNewer    = "newer_mark"  // Máy đã thấy một dấu server chưa từng cấp: database vừa về bản cũ. Vẫn ghi.
)

// contentCountEvery là nhịp đếm Máy theo trạng thái bộ nhận diện, contentCountTimeout là hạn của một lượt đếm: thiếu nó thì một
// PostgreSQL treo giữ vòng đếm mãi.
const (
	contentCountEvery   = time.Minute
	contentCountTimeout = 10 * time.Second
)

// ContentMetrics là số đo của việc phát hành bộ nhận diện (06.20 mục 35). Nhãn chỉ có trạng thái và lý do trong tập cố định,
// không có phiên bản hay Agent.
type ContentMetrics struct {
	// machines là số Máy theo trạng thái, ContentCounter cập nhật. Cần xem khi failed hay withdrawn tăng.
	machines *prometheus.GaugeVec
	// refused đếm lần xin nạp không được phép. no_answer tăng là có Máy chết mỗi lần nạp:
	//   increase(edr_agent_management_content_loads_refused_total{reason="no_answer"}[1h])
	refused *prometheus.CounterVec
	// ignored đếm phần bất thường của ContentStatus. future_mark hay newer_mark tăng là đồng hồ sai, hoặc database vừa khôi phục
	// mà quên chạy "command restored".
	ignored *prometheus.CounterVec
	// unsure là số Máy thử chưa ổn ở lượt quét gần nhất. Trên 20% số Máy đã được phép nạp mà đã hết giờ thử thì bản không tự ra.
	unsure prometheus.Gauge
	// held bằng 1 khi bản đang thử đang bị giữ lại, theo lượt quét gần nhất: cần người vào xem (06.20 mục 35).
	held prometheus.Gauge
	// jumps đếm số lần lượt quét thấy đồng hồ PostgreSQL nhảy; khác 0 thì xem lại NTP của máy chạy PostgreSQL.
	jumps prometheus.Counter
	// restores đếm lần Agent Management tự nhận ra database vừa dựng lại từ bản sao mà chưa ai chạy "command restored". Khác 0
	// thì chạy lệnh đó cho các phần còn lại (06.20 mục 27.3).
	restores prometheus.Counter
	// sweptAt là lúc lượt quét gần nhất thành công (nano giây Unix, giờ tiến trình), ban đầu là lúc khởi động. Số đo tuổi quá 120
	// giây thì không bản nào được tự ra.
	sweptAt atomic.Int64
}

// swept ghi kết quả một lượt quét thành công. m nil thì bỏ qua, như refuse.
func (m *ContentMetrics) swept(unsure int, jumped, held bool) {
	if m == nil {
		return
	}
	m.sweptAt.Store(time.Now().UnixNano())
	m.unsure.Set(float64(unsure))
	m.held.Set(0)
	if held {
		m.held.Set(1)
	}
	if jumped {
		m.jumps.Inc()
	}
}

// restored đếm một lần tự nhận ra bản sao vừa nạp. m nil thì bỏ qua, như refuse.
func (m *ContentMetrics) restored() {
	if m != nil {
		m.restores.Inc()
	}
}

// NewContentMetrics tạo số đo và đăng ký vào registry của tiến trình. Trả lỗi khi một tên đã đăng ký.
func NewContentMetrics(registry prometheus.Registerer) (*ContentMetrics, error) {
	m := &ContentMetrics{
		machines: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "edr_agent_management_content_machines",
			Help: "Number of machines with a current agent, by malware definition state.",
		}, []string{"state"}),
		refused: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_agent_management_content_loads_refused_total",
			Help: "Number of malware definition load requests that were not allowed, by reason.",
		}, []string{"reason"}),
		ignored: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_agent_management_content_reports_ignored_total",
			Help: "Number of unusual parts in malware definition reports from agents, by reason.",
		}, []string{"reason"}),
		unsure: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "edr_agent_management_content_unsure_machines",
			Help: "Number of trial machines that have not yet proven the trial malware definitions work.",
		}),
		held: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "edr_agent_management_content_held",
			Help: "1 while the trial malware definitions are held back and need an administrator.",
		}),
		jumps: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "edr_agent_management_clock_jumps_total",
			Help: "Number of times the database clock was seen to jump against this process's monotonic clock.",
		}),
		restores: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "edr_agent_management_content_restore_detected_total",
			Help: "Number of times a database rebuilt from a backup was noticed at startup without the restore command.",
		}),
	}
	m.sweptAt.Store(time.Now().UnixNano())
	age := prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "edr_agent_management_content_sweep_age_seconds",
		Help: "Seconds since the last successful malware definition sweep.",
	}, func() float64 { return time.Since(time.Unix(0, m.sweptAt.Load())).Seconds() })
	// Tạo sẵn chuỗi 0 để cảnh báo theo mức tăng thấy chuỗi từ lúc khởi động. Chuỗi của machines chỉ có sau lượt đếm đầu tiên: số 0
	// giả sẽ che số Máy đang lỗi.
	for _, reason := range []string{contentRefusedNoAnswer, contentRefusedNotDue, contentRefusedInvalid} {
		m.refused.WithLabelValues(reason)
	}
	for _, reason := range []string{contentIgnoredVersion, contentIgnoredFailure, contentIgnoredFuture, contentIgnoredNewer} {
		m.ignored.WithLabelValues(reason)
	}
	for _, collector := range []prometheus.Collector{m.machines, m.refused, m.ignored, m.unsure, m.held, m.jumps, m.restores, age} {
		if err := registry.Register(collector); err != nil {
			return nil, fmt.Errorf("đăng ký số đo bộ nhận diện: %w", err)
		}
	}
	return m, nil
}

// refuse đếm một lần xin nạp bị từ chối. m nil thì bỏ qua: server gRPC dựng riêng trong lab không có số đo.
func (m *ContentMetrics) refuse(reason string) {
	if m != nil {
		m.refused.WithLabelValues(reason).Inc()
	}
}

// ignore đếm các phần bất thường của một ContentStatus. m nil thì bỏ qua, như refuse.
func (m *ContentMetrics) ignore(reasons ...string) {
	if m == nil {
		return
	}
	for _, reason := range reasons {
		m.ignored.WithLabelValues(reason).Inc()
	}
}

// ContentCounter đếm định kỳ số Máy theo trạng thái bộ nhận diện, bằng đúng phép tính của trang Máy (contentStateJoin).
type ContentCounter struct {
	db      *sql.DB
	log     *slog.Logger
	metrics *ContentMetrics
}

// NewContentCounter dựng bộ đếm trên pool role runtime db.
func NewContentCounter(db *sql.DB, log *slog.Logger, metrics *ContentMetrics) *ContentCounter {
	return &ContentCounter{db: db, log: log, metrics: metrics}
}

// Run đếm ngay rồi đếm lại mỗi phút tới khi ctx bị huỷ. Lỗi chỉ ghi log và số cũ được giữ; lượt sau làm lại.
func (c *ContentCounter) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := c.Count(ctx); err != nil && ctx.Err() == nil {
			c.log.WarnContext(ctx, "chưa đếm được Máy theo trạng thái bộ nhận diện", "err", err)
		}
		_ = sleepContext(ctx, contentCountEvery) // Lỗi duy nhất là ctx bị huỷ, điều kiện vòng lặp đã kiểm.
	}
}

// Count chạy một lượt đếm và cập nhật số đo. Chỉ tính bản cài còn vòng đời, như trang Máy. Trả lỗi khi không đọc được PostgreSQL;
// khi đó số đo không đổi.
func (c *ContentCounter) Count(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, contentCountTimeout)
	defer cancel()
	rows, err := c.db.QueryContext(ctx, `
		SELECT cstate.state, count(*) FROM agent a`+contentTargetJoin+contentStateJoin+`
		WHERE a.lifecycle IN ('active', 'lost') GROUP BY cstate.state`)
	if err != nil {
		return fmt.Errorf("đếm Máy theo trạng thái bộ nhận diện: %w", err)
	}
	counts := map[string]int{}
	for rows.Next() {
		var state string
		var n int
		if err = rows.Scan(&state, &n); err != nil {
			break
		}
		counts[state] = n
	}
	if err := errors.Join(err, rows.Err(), rows.Close()); err != nil {
		return fmt.Errorf("đếm Máy theo trạng thái bộ nhận diện: %w", err)
	}
	for _, state := range contract.ContentStates {
		c.metrics.machines.WithLabelValues(state).Set(float64(counts[state]))
	}
	return nil
}
