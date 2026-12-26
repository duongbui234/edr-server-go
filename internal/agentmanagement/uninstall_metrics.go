package agentmanagement

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
)

const (
	// rotationCountEvery là nhịp đếm lại Agent chờ bí mật mới quá lâu.
	rotationCountEvery = 30 * time.Second
	// rotationCountTimeout là hạn của một lượt đếm. Thiếu nó thì một PostgreSQL treo giữ vòng đếm mãi.
	rotationCountTimeout = 10 * time.Second
	// rotationOverdue: Agent đang online thường nhận và lưu xong bí mật mới trong vài giây; mất thông báo thì lần đối chiếu 60
	// giây bù. Quá khoảng này là đường giao có vấn đề, hoặc Máy không lưu được.
	rotationOverdue = 5 * time.Minute
)

// UninstallMetrics là số đo của tin gỡ và cấp lại bí mật mã gỡ (LLD 9.7 mục 12). Nhãn chỉ có kết luận trong tập cố định, không
// có Agent hay Máy.
type UninstallMetrics struct {
	// reports đếm tin gỡ đã áp. Cần xem khi có tin nào không đúng mã:
	//   sum(increase(edr_agent_uninstall_reports_total{verdict=~"expired|voided|unknown"}[1h])) > 0
	reports *prometheus.CounterVec
	// unaudited đếm tin gỡ đã áp mà không ghi được kiểm toán (Đ12). Lớn hơn 0 là phải xem kho kiểm toán ngay.
	unaudited prometheus.Counter
	// waiting là số Agent đang online mà bí mật mới chờ quá rotationOverdue; SecretRotationCounter cập nhật.
	waiting prometheus.Gauge
}

// NewUninstallMetrics tạo số đo và đăng ký vào registry của tiến trình. Trả lỗi khi một tên đã đăng ký.
func NewUninstallMetrics(registry prometheus.Registerer) (*UninstallMetrics, error) {
	m := &UninstallMetrics{
		reports: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_agent_uninstall_reports_total",
			Help: "Number of agent uninstall reports applied, by verdict on the uninstall code used.",
		}, []string{"verdict"}),
		unaudited: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "edr_agent_uninstall_unaudited_total",
			Help: "Number of agent uninstall reports applied without an audit record.",
		}),
		waiting: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "edr_agent_secret_rotations_waiting",
			Help: "Number of online agents that have not stored a rotated uninstall secret within 5 minutes.",
		}),
	}
	// Tạo sẵn chuỗi 0 để cảnh báo "tăng trong một giờ" thấy chuỗi từ lúc khởi động.
	for _, verdict := range []string{contract.UninstallValid, contract.UninstallExpired, contract.UninstallVoided, contract.UninstallUnknown, contract.UninstallUnverified} {
		m.reports.WithLabelValues(verdict)
	}
	for _, collector := range []prometheus.Collector{m.reports, m.unaudited, m.waiting} {
		if err := registry.Register(collector); err != nil {
			return nil, fmt.Errorf("đăng ký số đo gỡ Agent: %w", err)
		}
	}
	return m, nil
}

// applied đếm một tin gỡ vừa áp. Gọi sau khi giao dịch đã commit. m nil thì bỏ qua: bài thử chỉ cần lần quét gần nhất không
// dựng số đo này.
//
// Tham số:
//   - verdict: kết luận về mã, một trong contract.Uninstall*.
//   - audited: false khi tin đã được áp mà thiếu dòng kiểm toán.
func (m *UninstallMetrics) applied(verdict string, audited bool) {
	if m == nil {
		return
	}
	m.reports.WithLabelValues(verdict).Inc()
	if !audited {
		m.unaudited.Inc()
	}
}

// SecretRotationCounter đếm lại định kỳ số Agent đang online mà chưa nhận xong bí mật mã gỡ mới. "Online" là đúng phép tính của
// trang Máy.
type SecretRotationCounter struct {
	db      *sql.DB
	now     func() time.Time // Đồng hồ Agent Management, cho phép tính online.
	log     *slog.Logger
	metrics *UninstallMetrics
}

// NewSecretRotationCounter dựng bộ đếm trên pool role runtime db, với đồng hồ now của Agent Management; bên gọi phải chạy Run.
func NewSecretRotationCounter(db *sql.DB, now func() time.Time, log *slog.Logger, metrics *UninstallMetrics) *SecretRotationCounter {
	return &SecretRotationCounter{db: db, now: now, log: log, metrics: metrics}
}

// Run đếm ngay rồi đếm lại theo nhịp tới khi ctx bị huỷ. Lỗi chỉ ghi log và số cũ được giữ; lượt sau làm lại.
func (c *SecretRotationCounter) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := c.Count(ctx); err != nil && ctx.Err() == nil {
			c.log.WarnContext(ctx, "chưa đếm được Agent chờ bí mật mã gỡ mới", "err", err)
		}
		_ = sleepContext(ctx, rotationCountEvery) // Lỗi duy nhất là ctx bị huỷ, điều kiện vòng lặp đã kiểm.
	}
}

// Count chạy một lượt đếm và cập nhật số đo. Khoảng chờ tính từ mốc muộn hơn giữa lúc bấm Cấp lại và lúc Máy mở phiên: Máy tắt
// ba ngày rồi vừa bật lên thì chưa có gì chậm. Hai mốc và giờ so đều là đồng hồ PostgreSQL.
//
// Trả lỗi khi không đọc được PostgreSQL; khi đó số đo không đổi.
func (c *SecretRotationCounter) Count(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, rotationCountTimeout)
	defer cancel()
	var waiting int
	if err := c.db.QueryRowContext(ctx, machinePresenceClock+`
		SELECT count(*)
		FROM agent_secret_rotation r JOIN agent a USING (agent_id)`+machineConnectionJoin+`
		WHERE a.lifecycle IN ('active', 'lost') AND state.connection = 'online'
		  AND GREATEST(r.requested_at, s.opened_at) <= statement_timestamp() - make_interval(secs => $4)`,
		c.now(), agentpresencecontract.SilenceTimeout.Seconds(), 0.0, // Ngưỡng mất liên lạc lâu không đổi việc online.
		rotationOverdue.Seconds()).Scan(&waiting); err != nil {
		return fmt.Errorf("đếm Agent chờ bí mật mã gỡ mới: %w", err)
	}
	c.metrics.waiting.Set(float64(waiting))
	return nil
}
