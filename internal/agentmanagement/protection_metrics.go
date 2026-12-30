package agentmanagement

import (
	"fmt"

	"github.com/prometheus/client_golang/prometheus"
)

// Phần của một báo cáo lớp bảo vệ phải bỏ, là giá trị nhãn reason của edr_agent_management_protection_ignored_total.
const (
	protectionIgnoredState  = "state"  // Trạng thái mà server chưa biết.
	protectionIgnoredReason = "reason" // Lý do mà server chưa biết.
)

// ProtectionMetrics là số đo của tình trạng lớp bảo vệ (LLD 9.4 mục 26). Nhãn chỉ có giá trị trong tập cố định, không có
// Agent hay Máy.
type ProtectionMetrics struct {
	// ignored đếm phần phải bỏ trong điều Agent báo. Tăng là có Agent mới hơn server:
	//   sum by (reason) (rate(edr_agent_management_protection_ignored_total[15m]))
	ignored *prometheus.CounterVec
}

// NewProtectionMetrics tạo số đo và đăng ký vào registry của tiến trình. Trả lỗi khi một tên đã đăng ký.
func NewProtectionMetrics(registry prometheus.Registerer) (*ProtectionMetrics, error) {
	m := &ProtectionMetrics{
		ignored: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_agent_management_protection_ignored_total",
			Help: "Number of protection state or reason values reported by agents that the server does not know.",
		}, []string{"reason"}),
	}
	// Tạo sẵn chuỗi 0 để cảnh báo "tăng trong 5 phút" thấy chuỗi từ lúc khởi động.
	for _, what := range []string{protectionIgnoredState, protectionIgnoredReason} {
		m.ignored.WithLabelValues(what)
	}
	for _, collector := range []prometheus.Collector{m.ignored} {
		if err := registry.Register(collector); err != nil {
			return nil, fmt.Errorf("đăng ký số đo lớp bảo vệ: %w", err)
		}
	}
	return m, nil
}

// ignore cộng một phần bị bỏ. m nil thì bỏ qua: bài thử không đo.
func (m *ProtectionMetrics) ignore(what string) {
	if m != nil {
		m.ignored.WithLabelValues(what).Inc()
	}
}
