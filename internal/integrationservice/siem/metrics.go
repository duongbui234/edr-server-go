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

type metrics struct {
	lines     *prometheus.CounterVec
	connected prometheus.Gauge
	failures  *prometheus.CounterVec
	skipped   *prometheus.CounterVec
	delay     prometheus.Histogram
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
	}
	registry.MustRegister(m.lines, m.connected, m.failures, m.skipped, m.delay)
	return m
}
