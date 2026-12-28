package siem

// Số đo của luồng gửi (06.22 mục 13). Nhãn chỉ nhận vài giá trị cố định: không có đích,
// ID cảnh báo hay chuỗi lỗi.

import "github.com/prometheus/client_golang/prometheus"

const (
	// streamMain là nhãn stream của luồng chính; lần gửi lại bằng tay là luồng khác.
	streamMain = "main"

	skippedSeverity = "severity" // Dưới mức độ tối thiểu.
	skippedInvalid  = "invalid"  // Bản tin sai hợp đồng.
	skippedExpired  = "expired"  // Topic đã xoá theo hạn trước khi gửi được.
)

// metrics giữ các số đo của luồng gửi và vòng theo dõi (mục 13); ý nghĩa từng số ở newMetrics.
type metrics struct {
	lines     *prometheus.CounterVec // Dòng đã ghi lên kết nối, theo luồng (chính hay gửi lại).
	connected prometheus.Gauge       // 1 khi đang có kết nối tới SIEM.
	failures  *prometheus.CounterVec // Số lần nối hỏng hoặc đứt, theo mã lỗi.
	skipped   *prometheus.CounterVec // Bản tin không được gửi, theo lý do.
	delay     prometheus.Histogram   // Giây từ lúc bản tin lên topic tới lúc dòng được ghi.
	pending   prometheus.Gauge       // Số bản tin còn chờ gửi, do vòng theo dõi đếm.
	dropped   *prometheus.CounterVec // Cảnh báo hệ thống bị bỏ, theo lý do.
	watched   prometheus.Counter     // Số lượt vòng theo dõi đã chạy; đứng yên là vòng đó treo.
}

// newMetrics đăng ký số đo vào registry của tiến trình.
func newMetrics(registry prometheus.Registerer) *metrics {
	m := &metrics{
		// Số dòng đã ghi lên kết nối, gồm cả dòng gửi lại.
		//   rate(edr_integration_siem_lines_total[5m])
		lines: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_integration_siem_lines_total", Help: "Số dòng cảnh báo đã ghi lên kết nối tới SIEM.",
		}, []string{"stream"}),
		// 1 khi đang có kết nối tới SIEM.
		//   edr_integration_siem_connected == 0
		connected: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "edr_integration_siem_connected", Help: "1 khi đang có kết nối tới SIEM.",
		}),
		// Nối không được, theo mã ở 06.22 mục 4.3.
		//   sum by (code) (rate(edr_integration_siem_connect_failures_total[5m]))
		failures: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_integration_siem_connect_failures_total", Help: "Số lần nối tới SIEM thất bại hoặc kết nối bị đứt.",
		}, []string{"code"}),
		// Bản tin không thành dòng: dưới mức độ, sai hợp đồng, hoặc đã hết hạn lưu.
		//   increase(edr_integration_siem_skipped_total{reason!="severity"}[1h]) > 0
		skipped: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_integration_siem_skipped_total", Help: "Số bản tin cảnh báo không được gửi, theo lý do.",
		}, []string{"reason"}),
		// Từ lúc bản ghi lên topic tới lúc ghi lên kết nối.
		//   histogram_quantile(0.95, rate(edr_integration_siem_send_delay_seconds_bucket[5m]))
		delay: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name: "edr_integration_siem_send_delay_seconds", Help: "Từ giờ trên topic tới lúc ghi lên kết nối.",
			Buckets: []float64{0.1, 0.5, 1, 2, 5, 15, 60, 300, 900, 3600, 21600, 86400},
		}),
		// Số bản tin trên topic chưa xử lý, do vòng theo dõi đếm mỗi lượt. Bằng 0 khi SIEM tắt.
		//   edr_integration_siem_pending_messages > 1000
		pending: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "edr_integration_siem_pending_messages", Help: "Số bản tin cảnh báo đang chờ gửi tới SIEM.",
		}),
		// Cảnh báo hệ thống bị bỏ khỏi hàng chờ: quá 7 ngày, hoặc không dựng được bản tin.
		//   increase(edr_integration_siem_alerts_dropped_total[1h]) > 0
		dropped: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_integration_siem_alerts_dropped_total", Help: "Số cảnh báo hệ thống về SIEM bị bỏ, theo lý do.",
		}, []string{"reason"}),
	}
	// Số lượt theo dõi đã xong. Đứng yên nghĩa là không còn ai canh SIEM.
	//   rate(edr_integration_siem_watch_runs_total[5m]) == 0
	m.watched = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "edr_integration_siem_watch_runs_total", Help: "Số lượt vòng theo dõi SIEM đã chạy trọn.",
	})
	registry.MustRegister(m.lines, m.connected, m.failures, m.skipped, m.delay, m.pending, m.dropped, m.watched)
	return m
}
