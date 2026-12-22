package alertmanagement

import (
	"context"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// intakeMetrics là các số đo của việc nhận bản tin (06.19 mục 12). Mọi chuỗi có
// sẵn giá trị 0 từ lúc khởi động, để cảnh báo "tăng trong 5 phút" thấy được cả
// lần tăng đầu tiên.
type intakeMetrics struct {
	// messages đếm bản ghi đã xử lý xong theo kết quả (Result).
	//
	// Cảnh báo: increase(edr_alert_messages_total{result="rejected"}[5m]) > 0
	messages *prometheus.CounterVec
	// delay đo từ lúc bản ghi lên topic tới lúc commit. Chỉ đo bản tin được cộng:
	// đọc lại topic sau khôi phục cho hàng loạt bản tin trùng đã cũ, tính vào thì
	// p95 vọt lên dù cảnh báo mới không hề chậm.
	//
	// Cảnh báo: histogram_quantile(0.95, sum by (le) (rate(edr_alert_intake_delay_seconds_bucket[5m]))) > 5
	delay prometheus.Histogram
	// retries đếm lần phải ghi hay đọc lại vì lỗi tạm thời của PostgreSQL.
	//
	// Cảnh báo: rate(edr_alert_intake_retries_total[1m]) > 0 kéo dài 1 phút.
	retries prometheus.Counter
	// gaps đếm lần bắt đầu đọc mà bản ghi cần đọc đã bị topic xoá theo hạn, tức
	// là đã mất cảnh báo.
	//
	// Cảnh báo: increase(edr_alert_position_gap_total[1h]) > 0
	gaps prometheus.Counter
	// moved đếm lần vị trí đọc bị đổi ở nơi khác. Tăng khi khôi phục PostgreSQL
	// hoặc lúc hai bản chuyển giao partition; tăng liên tục là có hai consumer
	// khác group cùng ghi một kho.
	moved prometheus.Counter
}

// newIntakeMetrics tạo các số đo và đăng ký vào reg của tiến trình. Panic khi
// trùng tên, vì đó là lỗi lập trình lộ ra ngay lúc khởi động.
func newIntakeMetrics(reg prometheus.Registerer) *intakeMetrics {
	m := &intakeMetrics{
		messages: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_alert_messages_total",
			Help: "Number of alert topic records processed, by result.",
		}, []string{"result"}),
		delay: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name: "edr_alert_intake_delay_seconds",
			Help: "Time from a message being written to the alert topic until its alert was committed.",
			// Có mốc 5 giây vì đó là ngưỡng cảnh báo. Các mốc lớn cho biết phần
			// xử lý bù sau khi dịch vụ hay PostgreSQL dừng đã chậm bao lâu.
			Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 300, 1800, 7200, 86400},
		}),
		retries: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "edr_alert_intake_retries_total",
			Help: "Number of retried PostgreSQL operations while consuming the alert topic.",
		}),
		gaps: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "edr_alert_position_gap_total",
			Help: "Number of times records expired from the alert topic before they were read.",
		}),
		moved: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "edr_alert_position_moved_total",
			Help: "Number of times the stored alert topic position was changed by another writer.",
		}),
	}
	for _, r := range []Result{Created, Updated, Duplicate, Rejected} {
		m.messages.WithLabelValues(string(r))
	}
	reg.MustRegister(m.messages, m.delay, m.retries, m.gaps, m.moved)
	return m
}

// observe ghi kết quả của một bản ghi vừa commit.
//
// Tham số:
//   - result:   kết quả từ Store.
//   - produced: giờ của bản ghi trên topic, do đồng hồ của bên gửi ghi.
//   - now:      giờ của tiến trình lúc commit.
func (m *intakeMetrics) observe(result Result, produced, now time.Time) {
	m.messages.WithLabelValues(string(result)).Inc()
	if result == Created || result == Updated {
		// Hai mốc thuộc hai máy: đồng hồ bên gửi chạy nhanh hơn thì hiệu số âm.
		// Tính là 0 thay vì đưa số âm vào histogram.
		m.delay.Observe(max(0, now.Sub(produced).Seconds()))
	}
}

// rejectsScrapeTimeout là hạn của câu đếm trong một lần scrape, ngắn hơn
// scrape_timeout 5 giây của Prometheus để scrape không treo khi PostgreSQL chậm.
const rejectsScrapeTimeout = 2 * time.Second

// rejectsCollector xuất edr_alert_rejects_waiting: số bản ghi hỏng chưa xử lý.
// Đọc bảng mỗi lần scrape thay vì đếm trong bộ nhớ, vì lệnh "rejects retry" chạy
// ở tiến trình khác và số này phải đúng sau khi dịch vụ khởi động lại.
//
// Cảnh báo: max(edr_alert_rejects_waiting) > 0. SOC đang thiếu một cảnh báo.
type rejectsCollector struct {
	store   *Store           // Nơi đếm.
	log     *slog.Logger     // Báo lỗi đọc.
	waiting *prometheus.Desc // Mô tả số đo.
}

// newRejectsCollector tạo collector đọc bằng store và báo lỗi qua log. Run đăng
// ký nó vào registry của tiến trình.
func newRejectsCollector(store *Store, log *slog.Logger) *rejectsCollector {
	return &rejectsCollector{store: store, log: log, waiting: prometheus.NewDesc("edr_alert_rejects_waiting",
		"Number of alert topic records waiting in alert_reject.", nil, nil)}
}

// Describe gửi mô tả số đo cho registry.
func (c *rejectsCollector) Describe(ch chan<- *prometheus.Desc) { ch <- c.waiting }

// Collect đếm bản ghi hỏng. Không đọc được kho thì không gửi số nào: gửi 0 sẽ
// tắt nhầm cảnh báo đang bật.
func (c *rejectsCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), rejectsScrapeTimeout)
	defer cancel()
	n, err := c.store.CountRejects(ctx)
	if err != nil {
		c.log.WarnContext(ctx, "không đọc được số bản ghi hỏng", "err", err)
		return
	}
	ch <- prometheus.MustNewConstMetric(c.waiting, prometheus.GaugeValue, float64(n))
}
