package agentmanagement

import (
	"fmt"

	"github.com/prometheus/client_golang/prometheus"
)

// QuarantineMetrics là số đo của danh sách tệp cách ly (LLD 9.4 mục 12). Nhãn chỉ có lý do trong tập cố định, không có
// Agent hay mã mục.
type QuarantineMetrics struct {
	// skipped đếm mục hoặc phần bản kê bị bỏ. Tăng liên tục là có Agent lỗi, bị chiếm quyền, hoặc giữ quá nhiều tệp:
	//   sum by (reason) (rate(edr_agent_quarantine_skipped_total[15m]))
	skipped *prometheus.CounterVec
	// stale là số Agent online phải gửi bản kê mà bản kê đủ gần nhất quá inventoryStaleAfter; QuarantineSweeper cập
	// nhật. Lớn hơn 0 kéo dài nghĩa là danh sách của các Máy đó không còn tự sửa.
	stale prometheus.Gauge
}

// NewQuarantineMetrics tạo số đo và đăng ký vào registry của tiến trình. Trả lỗi khi một tên đã đăng ký.
func NewQuarantineMetrics(registry prometheus.Registerer) (*QuarantineMetrics, error) {
	m := &QuarantineMetrics{
		skipped: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_agent_quarantine_skipped_total",
			Help: "Number of quarantine items or inventory parts dropped from agent reports, by reason.",
		}, []string{"reason"}),
		stale: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "edr_agent_quarantine_stale_inventory",
			Help: "Number of online agents whose last complete quarantine inventory is older than 48 hours.",
		}),
	}
	// Tạo sẵn chuỗi 0 để cảnh báo "tăng trong 5 phút" thấy chuỗi từ lúc khởi động.
	for _, reason := range []string{quarantineSkipItemID, quarantineSkipFileName, quarantineSkipInventory, quarantineSkipLimit, quarantineSkipRejected} {
		m.skipped.WithLabelValues(reason)
	}
	for _, collector := range []prometheus.Collector{m.skipped, m.stale} {
		if err := registry.Register(collector); err != nil {
			return nil, fmt.Errorf("đăng ký số đo tệp cách ly: %w", err)
		}
	}
	return m, nil
}

// skip cộng một mục hoặc phần bị bỏ vì reason. m nil thì bỏ qua: bài thử chỉ cần lần quét gần nhất không dựng số đo này.
func (m *QuarantineMetrics) skip(reason string) {
	if m != nil {
		m.skipped.WithLabelValues(reason).Inc()
	}
}

// setStale ghi số Agent có bản kê quá cũ của lượt đếm vừa xong.
func (m *QuarantineMetrics) setStale(n int) {
	m.stale.Set(float64(n))
}
