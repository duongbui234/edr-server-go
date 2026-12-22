package detectionengine

import (
	"context"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// horizonScrapeTimeout là hạn hỏi kho trong một lần scrape, ngắn hơn
// scrape_timeout 5 giây của Prometheus để scrape không treo khi kho chậm.
const horizonScrapeTimeout = 2 * time.Second

// horizonCollector xuất edr_detection_horizon_lag_seconds: giờ kho trừ mốc đọc an
// toàn (LLD 06.16 mục 4.1). Hỏi kho mỗi lần scrape thay vì lấy số của vòng quét,
// vì số này phải có cả khi chưa bật luật nào.
//
// Cảnh báo: max(edr_detection_horizon_lag_seconds) > 30. Một INSERT đang treo giữ
// mốc đứng yên, và mọi luật dừng theo.
type horizonCollector struct {
	horizon func(context.Context) (eventread.Horizon, error) // Store.Horizon.
	log     *slog.Logger                                     // Báo lỗi đọc.
	lag     *prometheus.Desc                                 // Mô tả số đo.
}

// newHorizonCollector tạo collector hỏi mốc bằng horizon và báo lỗi qua log. Run
// đăng ký nó vào registry của tiến trình.
func newHorizonCollector(horizon func(context.Context) (eventread.Horizon, error), log *slog.Logger) *horizonCollector {
	return &horizonCollector{horizon: horizon, log: log, lag: prometheus.NewDesc("edr_detection_horizon_lag_seconds",
		"Event store clock minus the safe read horizon.", nil, nil)}
}

// Describe gửi mô tả số đo cho registry.
func (c *horizonCollector) Describe(ch chan<- *prometheus.Desc) { ch <- c.lag }

// Collect hỏi mốc rồi gửi độ chậm. Không hỏi được kho thì không gửi số nào: gửi 0
// sẽ tắt nhầm cảnh báo đang bật.
func (c *horizonCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), horizonScrapeTimeout)
	defer cancel()
	h, err := c.horizon(ctx)
	if err != nil {
		c.log.WarnContext(ctx, "không đọc được mốc đọc an toàn", "err", err)
		return
	}
	// Hai giờ cùng lấy từ đồng hồ kho nên hiệu số không bao giờ âm.
	ch <- prometheus.MustNewConstMetric(c.lag, prometheus.GaugeValue, h.StoreNow.Sub(h.Safe).Seconds())
}
