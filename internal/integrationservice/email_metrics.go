package integrationservice

// Số đo của việc gửi email (LLD 06.22 mục 28). Không nhãn nào mang địa chỉ, quy tắc hay
// cảnh báo.

import "github.com/prometheus/client_golang/prometheus"

// emailMetrics là số đo edr_integration_email_*.
type emailMetrics struct {
	attempts      *prometheus.CounterVec // Lượt gửi theo kết quả.
	items         *prometheus.CounterVec // Mục đã kết thúc theo trạng thái.
	waiting       prometheus.Gauge       // Thư đang chờ.
	oldest        prometheus.Gauge       // Tuổi của mục đang chờ cũ nhất.
	restarts      prometheus.Counter     // Số lần mất khoá gửi.
	storeRejected prometheus.Counter     // Số lần kho từ chối vĩnh viễn việc ghi một cặp.
	unrecorded    prometheus.Counter     // Số lượt gửi bỏ kết quả vì không ghi được sau số lần thử tối đa.
	latency       prometheus.Histogram   // Từ lúc broker nhận bản tin tới lúc máy chủ thư nhận.
}

// newEmailMetrics dựng và đăng ký số đo vào registry; nil thì không đăng ký. Mọi giá trị
// nhãn được tạo sẵn để bộ đếm hiện số 0 trước sự kiện đầu.
func newEmailMetrics(registry prometheus.Registerer) *emailMetrics {
	m := &emailMetrics{
		attempts: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_integration_email_total",
			Help: "Số lượt gửi email theo kết quả.",
		}, []string{"result"}),
		items: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_integration_email_items_total",
			Help: "Số mục email đã kết thúc theo trạng thái.",
		}, []string{"state"}),
		waiting: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "edr_integration_email_waiting",
			Help: "Số thư đang chờ gửi.",
		}),
		oldest: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "edr_integration_email_oldest_waiting_seconds",
			Help: "Tuổi của mục đang chờ cũ nhất; 0 khi không còn mục nào.",
		}),
		restarts: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "edr_integration_email_sender_restarts_total",
			Help: "Số lần luồng gửi email mất khoá gửi.",
		}),
		storeRejected: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "edr_integration_email_store_rejected_total",
			Help: "Số lần kho từ chối vĩnh viễn việc ghi một cặp gửi email.",
		}),
		unrecorded: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "edr_integration_email_unrecorded_total",
			Help: "Số lượt gửi email bỏ kết quả vì không ghi được vào kho sau số lần thử tối đa.",
		}),
		latency: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "edr_integration_email_latency_seconds",
			Help:    "Từ lúc broker nhận bản tin cảnh báo tới lúc máy chủ thư nhận thư.",
			Buckets: []float64{1, 2, 5, 10, 20, 30, 60, 120, 300, 600, 1800, 3600, 21600, 86400}, // Mục tiêu p95 60 giây; trần là hạn 24 giờ.
		}),
	}
	for _, result := range []emailOutcome{outcomeSent, outcomeRejected, outcomeTemporary, outcomeUnknown} {
		m.attempts.WithLabelValues(string(result))
	}
	for _, state := range []string{"sent", "failed", "too_old", "closed", "removed"} {
		m.items.WithLabelValues(state)
	}
	if registry != nil {
		registry.MustRegister(m.attempts, m.items, m.waiting, m.oldest, m.restarts, m.storeRejected, m.unrecorded, m.latency)
	}
	return m
}

// finished đếm số mục vừa kết thúc theo trạng thái.
func (m *emailMetrics) finished(byState map[string]int) {
	for state, n := range byState {
		m.items.WithLabelValues(state).Add(float64(n))
	}
}
