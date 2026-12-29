package integrationservice

// Số đo của nguồn IoC (LLD 06.22 mục 44.1). Nhãn source là source_id (tối đa 20 nguồn); không nhãn nào mang URL, tên
// nguồn hay giá trị IoC.

import (
	"github.com/prometheus/client_golang/prometheus"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
)

// Giá trị nhãn kind và result của số đo lượt kéo.
const (
	pullKindTest        = "test"        // Kéo thử.
	pullKindIncremental = "incremental" // Kéo phần mới.
	pullKindFull        = "full"        // Kéo toàn bộ.

	pullOK    = "ok"    // Đã giao (hay kéo thử đọc được).
	pullHeld  = "held"  // Đã giao nhưng phần gỡ bị giữ chờ xác nhận.
	pullError = "error" // Hỏng.
)

// IocMetrics là số đo edr_ioc_source_*. Cổng gRPC (kéo thử) và vòng kéo dùng chung một bộ.
type IocMetrics struct {
	pulls       *prometheus.CounterVec   // Lượt kéo theo loại và kết quả.
	pullSeconds *prometheus.HistogramVec // Thời gian đọc nguồn.
	effective   *prometheus.HistogramVec // Từ lúc bắt đầu kéo tới khi Detection engine commit (Q40).
	lastSuccess *prometheus.GaugeVec     // Số giây từ lần giao được gần nhất.
	values      *prometheus.GaugeVec     // Số giá trị theo trạng thái của lần giao gần nhất.
	held        *prometheus.GaugeVec     // 1 khi nguồn đang chờ xác nhận.
	pending     prometheus.Gauge         // Số nguồn đã xoá còn chờ gỡ danh sách.
	// redeliveryFailures đếm lần giao lại hỏng theo mã mục 37.5. Lỗi vĩnh viễn không được thử lại sớm, nên đây là chỗ
	// thấy nó ngoài một dòng log.
	redeliveryFailures *prometheus.CounterVec
}

// NewIocMetrics dựng và đăng ký số đo vào registry; nil thì không đăng ký. Gọi một lần cho một registry.
func NewIocMetrics(registry prometheus.Registerer) *IocMetrics {
	// Một lượt kéo dài nhất 10 phút; ngưỡng Q40 là 5 phút cho 20.000 IoC.
	buckets := []float64{0.5, 1, 2, 5, 10, 30, 60, 120, 300, 600}
	m := &IocMetrics{
		pulls: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_ioc_source_pulls_total", Help: "Số lượt kéo nguồn IoC theo loại và kết quả.",
		}, []string{"kind", "result"}),
		pullSeconds: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "edr_ioc_source_pull_seconds", Help: "Thời gian đọc nguồn IoC của một lượt.", Buckets: buckets,
		}, []string{"kind"}),
		effective: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "edr_ioc_source_effective_seconds", Help: "Từ lúc bắt đầu kéo tới khi Detection engine nhận danh sách.", Buckets: buckets,
		}, []string{"kind"}),
		lastSuccess: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "edr_ioc_source_last_success_age_seconds", Help: "Số giây từ lần giao được gần nhất của một nguồn IoC.",
		}, []string{"source"}),
		values: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "edr_ioc_source_values", Help: "Số giá trị của lần giao gần nhất: accepted, in_list, dropped.",
		}, []string{"source", "state"}),
		held: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "edr_ioc_source_held", Help: "1 khi một phần danh sách của nguồn đang bị giữ chờ xác nhận.",
		}, []string{"source"}),
		pending: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "edr_ioc_source_pending_removals", Help: "Số nguồn IoC đã xoá mà danh sách chưa gỡ khỏi Detection engine.",
		}),
		redeliveryFailures: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_ioc_source_redelivery_failures_total", Help: "Số lần giao lại danh sách của nguồn IoC bị hỏng, theo mã lỗi.",
		}, []string{"reason"}),
	}
	// Tạo sẵn mọi nhãn để bộ đếm hiện số 0 trước sự kiện đầu.
	for _, kind := range []string{pullKindTest, pullKindIncremental, pullKindFull} {
		for _, result := range []string{pullOK, pullError} {
			m.pulls.WithLabelValues(kind, result)
		}
		if kind != pullKindTest {
			m.pulls.WithLabelValues(kind, pullHeld)
		}
	}
	// Các mã thường gặp của lượt giao lại: ba mã vĩnh viễn và mã Detection engine chưa trả lời.
	for _, reason := range []string{contract.CodeIocListNameTaken, contract.CodeIocSourceDeleted,
		contract.CodeDetectionRejected, contract.CodeDetectionUnavailable} {
		m.redeliveryFailures.WithLabelValues(reason)
	}
	if registry != nil {
		registry.MustRegister(m.pulls, m.pullSeconds, m.effective, m.lastSuccess, m.values, m.held, m.pending,
			m.redeliveryFailures)
	}
	return m
}
