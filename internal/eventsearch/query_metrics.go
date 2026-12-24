package eventsearch

// Số đo của các lượt đọc kho (LLD 9.9 mục 12): mỗi loại lượt đọc mất bao lâu và bao nhiêu
// lượt trả kết quả thiếu vì hết giờ. Người vận hành nhìn hai số này để biết người trực có
// đang phải chờ lâu hay không.

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Loại lượt đọc kho, giá trị của nhãn kind.
const (
	querySearch = "search" // Tìm danh sách, kể cả mở một nhóm của bảng đếm.
	queryStats  = "stats"  // Đếm bằng stats count by.
	queryTree   = "tree"   // Dựng cây tiến trình.
	queryExport = "export" // Một lô đọc của việc xuất tệp.
)

// queryMetrics giữ hai số đo của các lượt đọc.
type queryMetrics struct {
	seconds    *prometheus.HistogramVec // Thời gian đọc kho.
	incomplete *prometheus.CounterVec   // Lượt trả về khi chưa đọc hết.
}

// newQueryMetrics tạo hai số đo, chưa đăng ký vào registry nào.
func newQueryMetrics() queryMetrics {
	m := queryMetrics{
		seconds: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "edr_event_search_query_seconds",
			Help:    "Time spent reading the event store, by kind of read.",
			Buckets: prometheus.ExponentialBuckets(0.05, 2, 12), // 50 ms tới khoảng 100 giây, qua hạn 30 giây của một lượt.
		}, []string{"kind"}),
		incomplete: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_event_search_incomplete_total",
			Help: "Results returned before the whole range was read, by kind of read.",
		}, []string{"kind"}),
	}
	// Chỉ tìm và cây trả được kết quả thiếu. Tạo sẵn số 0 để rate() tính được từ lượt đầu.
	for _, kind := range []string{querySearch, queryTree} {
		m.incomplete.WithLabelValues(kind)
	}
	return m
}

// observe ghi thời gian của một lượt đọc loại kind bắt đầu lúc start, kể cả lượt lỗi.
func (m queryMetrics) observe(kind string, start time.Time) {
	m.seconds.WithLabelValues(kind).Observe(time.Since(start).Seconds())
}

// Describe gửi mô tả các số đo cho registry.
func (m queryMetrics) Describe(ch chan<- *prometheus.Desc) {
	m.seconds.Describe(ch)
	m.incomplete.Describe(ch)
}

// Collect gửi giá trị hiện tại khi Prometheus scrape.
func (m queryMetrics) Collect(ch chan<- prometheus.Metric) {
	m.seconds.Collect(ch)
	m.incomplete.Collect(ch)
}

// QueryCollector trả số đo của các lượt đọc để đăng ký vào registry của tiến trình.
func (s *Server) QueryCollector() prometheus.Collector { return s.metrics }
