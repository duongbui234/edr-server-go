package agentmanagement

import (
	"fmt"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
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
	// machines đếm Máy theo lớp bảo vệ, mỗi phút một lần: off, error, và silent (đang nối mà ngừng báo).
	//   edr_agent_management_protection_machines{state="off"}
	machines *prometheus.GaugeVec
	// alerts đếm bản tin cảnh báo đã gửi. kind "many" tăng là nhiều Máy cùng mất lớp bảo vệ:
	//   sum by (kind) (increase(edr_agent_management_protection_alerts_total[1h]))
	alerts *prometheus.CounterVec
	// unsent là tuổi của cảnh báo chờ gửi lâu nhất; quá 300 giây là SOC đang không nhận được cảnh báo:
	//   edr_agent_management_protection_alert_unsent_age_seconds > 300
	unsent prometheus.Gauge
	// held bằng 1 khi vòng quét Máy im lặng đang bị giữ vì đường Status về chưa thông liền 5 phút:
	//   min_over_time(edr_agent_management_protection_sweep_held[1h]) == 1
	held prometheus.Gauge
}

// Giá trị nhãn kind của edr_agent_management_protection_alerts_total.
const (
	protectionKindOne  = "one"  // Cảnh báo riêng của một Máy.
	protectionKindMany = "many" // Cảnh báo chung của nhiều Máy.
)

// NewProtectionMetrics tạo số đo và đăng ký vào registry của tiến trình. Trả lỗi khi một tên đã đăng ký.
func NewProtectionMetrics(registry prometheus.Registerer) (*ProtectionMetrics, error) {
	m := &ProtectionMetrics{
		ignored: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_agent_management_protection_ignored_total",
			Help: "Number of protection state or reason values reported by agents that the server does not know.",
		}, []string{"reason"}),
		machines: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "edr_agent_management_protection_machines",
			Help: "Number of current installations whose protection layer is off, failing, or not being reported by a connected agent.",
		}, []string{"state"}),
		alerts: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_agent_management_protection_alerts_total",
			Help: "Number of protection alert messages published.",
		}, []string{"kind"}),
		unsent: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "edr_agent_management_protection_alert_unsent_age_seconds",
			Help: "Age of the oldest protection alert that has not been published yet, or zero.",
		}),
		held: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "edr_agent_management_protection_sweep_held",
			Help: "1 while the silent-machine sweep is held because status reports have not been flowing for five minutes.",
		}),
	}
	// Tạo sẵn chuỗi 0 để cảnh báo "tăng trong 5 phút" thấy chuỗi từ lúc khởi động.
	for _, what := range []string{protectionIgnoredState, protectionIgnoredReason} {
		m.ignored.WithLabelValues(what)
	}
	m.alerts.WithLabelValues(protectionKindOne)
	m.alerts.WithLabelValues(protectionKindMany)
	for _, collector := range []prometheus.Collector{m.ignored, m.machines, m.alerts, m.unsent, m.held} {
		if err := registry.Register(collector); err != nil {
			return nil, fmt.Errorf("đăng ký số đo lớp bảo vệ: %w", err)
		}
	}
	return m, nil
}

// ignore cộng một phần bị bỏ. m nil thì bỏ qua: bài thử không đo. Các hàm dưới cũng vậy.
func (m *ProtectionMetrics) ignore(what string) {
	if m != nil {
		m.ignored.WithLabelValues(what).Inc()
	}
}

// published cộng một bản tin cảnh báo đã gửi, theo loại của hợp đồng cảnh báo.
func (m *ProtectionMetrics) published(kind string) {
	if m == nil {
		return
	}
	switch kind {
	case alertcontract.KindAgentProtectionOff:
		m.alerts.WithLabelValues(protectionKindOne).Inc()
	case alertcontract.KindAgentProtectionOffMany:
		m.alerts.WithLabelValues(protectionKindMany).Inc()
	}
}

// count đặt số Máy theo trạng thái.
func (m *ProtectionMetrics) count(off, failed, silent int64) {
	if m != nil {
		m.machines.WithLabelValues(protectionOff).Set(float64(off))
		m.machines.WithLabelValues(protectionError).Set(float64(failed))
		m.machines.WithLabelValues("silent").Set(float64(silent))
	}
}

// unsentAge đặt tuổi (giây) của cảnh báo chờ gửi lâu nhất.
func (m *ProtectionMetrics) unsentAge(seconds float64) {
	if m != nil {
		m.unsent.Set(seconds)
	}
}

// sweepHeld ghi vòng quét Máy im lặng đang bị giữ hay không.
func (m *ProtectionMetrics) sweepHeld(held bool) {
	if m == nil {
		return
	}
	if held {
		m.held.Set(1)
		return
	}
	m.held.Set(0)
}
