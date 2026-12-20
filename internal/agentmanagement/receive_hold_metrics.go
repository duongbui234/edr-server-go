package agentmanagement

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// receiveHoldScrapeTimeout là hạn của câu đọc bảng chặn trong một lần scrape,
// ngắn hơn scrape_timeout 5 giây của Prometheus lab để scrape không treo khi
// PostgreSQL chậm.
const receiveHoldScrapeTimeout = 2 * time.Second

// receiveHoldCollector xuất số đo vận hành của phạm vi chặn sau khôi phục
// (06.1 "Mất dữ liệu giữ chỗ sau khôi phục (Q50)" bước 5; LLD 9.1 mục 5.2):
// số khoảng đang chặn và tuổi của khoảng lâu nhất. Khoảng thiếu bằng chứng
// giữ chặn lâu, nên tuổi tăng dần là tín hiệu cần đối soát lại hoặc xử lý tay.
type receiveHoldCollector struct {
	db     *sql.DB          // Pool của tiến trình Agent Management (role runtime, chỉ SELECT bảng chặn).
	log    *slog.Logger     // Báo lỗi đọc; không chứa dữ liệu Agent.
	holds  *prometheus.Desc // Số hàng agent_receive_hold.
	oldest *prometheus.Desc // Giây từ created_at nhỏ nhất tới giờ đọc.
}

// NewReceiveHoldCollector tạo collector đọc bảng chặn mỗi lần Prometheus
// scrape. Run đăng ký nó vào registry của tiến trình.
//
// Tham số:
//   - db:  pool PostgreSQL của Agent Management.
//   - log: log vận hành của tiến trình.
//
// Trả collector có hai gauge không nhãn: edr_agent_management_receive_holds
// và edr_agent_management_receive_hold_oldest_age_seconds (0 khi không có
// khoảng nào).
func NewReceiveHoldCollector(db *sql.DB, log *slog.Logger) prometheus.Collector {
	return &receiveHoldCollector{
		db:  db,
		log: log,
		holds: prometheus.NewDesc("edr_agent_management_receive_holds",
			"Number of receive hold ranges blocking reservations and reads after a PostgreSQL restore.", nil, nil),
		oldest: prometheus.NewDesc("edr_agent_management_receive_hold_oldest_age_seconds",
			"Age of the oldest receive hold range, measured by the PostgreSQL clock; 0 when none.", nil, nil),
	}
}

// Describe gửi hai mô tả số đo cho registry.
func (c *receiveHoldCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.holds
	ch <- c.oldest
}

// Collect đọc số khoảng và tuổi khoảng lâu nhất. Tuổi tính trong PostgreSQL
// (clock_timestamp() trừ created_at, cả hai là đồng hồ của database), không
// trừ chéo với đồng hồ tiến trình. Đọc lỗi thì không gửi số đo nào, để cảnh
// báo dựa trên absent() thấy mất số đo thay vì đọc nhầm số 0, và ghi log.
func (c *receiveHoldCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), receiveHoldScrapeTimeout)
	defer cancel()
	var count int64
	var age float64
	if err := c.db.QueryRowContext(ctx, `
		SELECT count(*), coalesce(extract(epoch FROM clock_timestamp() - min(created_at)), 0)::float8
		FROM agent_receive_hold`).Scan(&count, &age); err != nil {
		c.log.WarnContext(ctx, "không đọc được số đo phạm vi chặn", "error", err)
		return
	}
	ch <- prometheus.MustNewConstMetric(c.holds, prometheus.GaugeValue, float64(count))
	ch <- prometheus.MustNewConstMetric(c.oldest, prometheus.GaugeValue, age)
}
