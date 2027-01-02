package agentmanagement

import (
	"fmt"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// Lý do bỏ cả một báo cáo nâng cấp (06.21 mục 7.2 dòng đầu). Cũng là nhãn reason của số đo.
const (
	upgradeIgnoredVersion = "invalid_version" // Thiếu phiên bản hoặc không phải ba số.
	upgradeIgnoredState   = "unknown_state"   // Trạng thái rỗng, hoặc của một Agent mới hơn server.
)

// UpgradeMetrics là số đo của việc nâng cấp Agent (06.21 mục 17). Nhãn không bao giờ có phiên bản hay Agent.
type UpgradeMetrics struct {
	// results đếm kết quả của những lần thử server đã cho phép, mỗi lần đổi sang một kết quả một lần. Bản đã lên rồi
	// quay về thì tăng cả hai. Cần xem khi failed tăng nhanh:
	//   increase(edr_agent_management_upgrade_results_total{result="failed"}[1h])
	results *prometheus.CounterVec
	// ignored đếm báo cáo bị bỏ vì sai khuôn. Tăng đều là Agent và server hiểu khác nhau.
	ignored *prometheus.CounterVec
	// watch là thời gian server đã chạy tốt liền, tính bằng giây. Dưới 1.800 suốt một giờ thì chưa tính được Máy im lặng, và
	// Máy hỏng lúc khởi động lại ở mãi "Chờ khởi động lại" (06.21 mục 9.1):
	//   max_over_time(edr_agent_management_upgrade_silence_watch_seconds[1h]) < 1800
	watch prometheus.Gauge
	// halted là số phiên bản Agent đang ngừng, và locked là 1 khi việc nâng cấp đang khoá sau khi khôi phục database (06.21 mục
	// 17). Cả hai đọc ở mỗi vòng quét, nên mọi bản Agent Management ra cùng con số. Cần xem khi khoá lâu:
	//   min_over_time(edr_agent_management_agent_upgrades_locked[1h]) == 1
	halted prometheus.Gauge
	locked prometheus.Gauge
}

// NewUpgradeMetrics tạo số đo và đăng ký vào registry của tiến trình. Trả lỗi khi một tên đã đăng ký.
func NewUpgradeMetrics(registry prometheus.Registerer) (*UpgradeMetrics, error) {
	m := &UpgradeMetrics{
		results: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_agent_management_upgrade_results_total",
			Help: "Number of permitted agent upgrade attempts that ended, by result.",
		}, []string{"result"}),
		ignored: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_agent_management_upgrade_reports_ignored_total",
			Help: "Number of agent upgrade reports dropped because the agent sent something invalid, by reason.",
		}, []string{"reason"}),
		watch: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "edr_agent_management_upgrade_silence_watch_seconds",
			Help: "How long this process has been continuously able to serve agents; silent upgrades are judged from 1800 seconds.",
		}),
		halted: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "edr_agent_management_agent_versions_halted",
			Help: "Number of agent versions the server has stopped sending out because too many machines failed.",
		}),
		locked: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "edr_agent_management_agent_upgrades_locked",
			Help: "1 while every agent upgrade is locked after a database restore, until an administrator unlocks it.",
		}),
	}
	// Tạo sẵn chuỗi 0 để cảnh báo theo mức tăng thấy chuỗi từ lúc khởi động.
	for _, result := range []string{upgradeStoredUpgraded, contract.UpgradeFailed} {
		m.results.WithLabelValues(result)
	}
	for _, reason := range []string{upgradeIgnoredVersion, upgradeIgnoredState} {
		m.ignored.WithLabelValues(reason)
	}
	for _, collector := range []prometheus.Collector{m.results, m.ignored, m.watch, m.halted, m.locked} {
		if err := registry.Register(collector); err != nil {
			return nil, fmt.Errorf("đăng ký số đo nâng cấp Agent: %w", err)
		}
	}
	return m, nil
}

// ignore đếm một báo cáo bị bỏ vì reason. m nil thì bỏ qua: server gRPC dựng riêng trong lab không có số đo.
func (m *UpgradeMetrics) ignore(reason string) {
	if m != nil {
		m.ignored.WithLabelValues(reason).Inc()
	}
}

// finish đếm các kết quả vừa commit; phần tử rỗng là không có kết quả. m nil thì bỏ qua, như ignore.
func (m *UpgradeMetrics) finish(results ...string) {
	if m == nil {
		return
	}
	for _, result := range results {
		if result != "" {
			m.results.WithLabelValues(result).Inc()
		}
	}
}

// observe đặt số phiên bản đang ngừng và việc nâng cấp có đang khoá không, sau mỗi vòng quét. m nil thì bỏ qua, như ignore.
func (m *UpgradeMetrics) observe(halted int, locked bool) {
	if m == nil {
		return
	}
	m.halted.Set(float64(halted))
	if locked {
		m.locked.Set(1)
		return
	}
	m.locked.Set(0)
}

// watching đặt thời gian server đã chạy tốt liền, sau mỗi vòng quét. m nil thì bỏ qua, như ignore.
func (m *UpgradeMetrics) watching(steady time.Duration) {
	if m != nil {
		m.watch.Set(steady.Seconds())
	}
}
