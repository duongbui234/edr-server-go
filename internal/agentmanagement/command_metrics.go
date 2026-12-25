package agentmanagement

import (
	"fmt"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/duongbui234/edr-server-go/internal/contract/agentcommandcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/recordcontract"
)

// Lý do bỏ một bản ghi mà bên đọc tự xét, ngoài các mã lỗi header và khuôn dạng
// của agentcommandcontract (LLD 9.3 mục 5.2). Cũng là nhãn reason của số đo.
const (
	skipUnknownCommand = "unknown_command" // Database không có lệnh này, ví dụ sau khi khôi phục.
	skipWrongAgent     = "wrong_agent"     // Lệnh thuộc bản cài khác với chứng chỉ đã gửi.
	skipInvalid        = "invalid"         // Mã lệnh hay trạng thái sai khuôn, hoặc PostgreSQL từ chối dữ liệu.
)

// CommandMetrics là số đo của đường lệnh trong Agent Management (LLD 9.3 mục
// 11). Nhãn chỉ có topic và lý do trong tập cố định, không có Agent hay mã lệnh.
type CommandMetrics struct {
	// receive đo từ lúc tạo lệnh tới lúc áp bản ghi đầu tiên, cùng đồng hồ Agent
	// Management. Chỉ tính Agent đang online lúc tạo: Máy tắt thì số giờ chờ
	// không nói gì về đường gửi.
	//
	// p95 không quá 5 giây (Q32):
	//   histogram_quantile(0.95, sum(rate(edr_agent_command_receive_seconds_bucket[1h])) by (le))
	receive prometheus.Histogram
	// skipped đếm bản tin bị bỏ. wrong_agent lớn hơn 0 là phải xem ngay; loại
	// khác thì xem khi tăng liên tục.
	skipped *prometheus.CounterVec
	// retries đếm số lần chờ rồi thử lại vì PostgreSQL chưa ghi được.
	retries *prometheus.CounterVec
	// open là số lệnh chưa kết thúc theo trạng thái, CommandSweeper cập nhật.
	open *prometheus.GaugeVec
	// ended đếm mỗi lần một lệnh vào trạng thái kết thúc; Không rõ kết quả rồi
	// Xong thì đếm cả hai. unknown tăng là có Agent không báo được kết quả.
	ended *prometheus.CounterVec
}

// NewCommandMetrics tạo số đo và đăng ký vào registry của tiến trình. Hai
// consumer của đường lệnh dùng chung một bản, phân biệt bằng nhãn topic.
//
// Trả lỗi khi một tên đã đăng ký.
func NewCommandMetrics(registry prometheus.Registerer) (*CommandMetrics, error) {
	m := &CommandMetrics{
		receive: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name: "edr_agent_command_receive_seconds",
			Help: "Time from creating a command to applying the first record from an agent that was online at creation.",
			// Có mốc đúng 5 giây (ngưỡng p95) và 90 giây (ngưỡng khi mất thông báo);
			// thiếu thì phần trăm ở hai ngưỡng chỉ là số nội suy.
			Buckets: []float64{0.1, 0.25, 0.5, 1, 2, 5, 10, 30, 60, 90, 300, 3600},
		}),
		skipped: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_agent_command_records_skipped_total",
			Help: "Number of records skipped by the command consumers, by topic and reason.",
		}, []string{"topic", "reason"}),
		retries: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_agent_command_consumer_retries_total",
			Help: "Number of times a command consumer waited to retry a PostgreSQL write, by topic.",
		}, []string{"topic"}),
		open: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "edr_agent_command_open",
			Help: "Number of unfinished commands, by state.",
		}, []string{"state"}),
		ended: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_agent_command_ended_total",
			Help: "Number of times a command entered a terminal state, by state.",
		}, []string{"state"}),
	}
	// Tạo sẵn chuỗi 0 để cảnh báo "tăng trong 5 phút" thấy chuỗi từ lúc khởi động.
	for _, reason := range append(agentcommandcontract.ErrorCodes(), skipUnknownCommand, skipWrongAgent, skipInvalid) {
		m.skipped.WithLabelValues(agentcommandcontract.ResultTopic, reason)
	}
	// agent.scan không có header nên chỉ có ba lý do (LLD 9.3 mục 6.4).
	for _, reason := range []string{recordcontract.ErrorInvalidPayload, recordcontract.ErrorInvalidKey, skipInvalid} {
		m.skipped.WithLabelValues(rawcontract.ScanTopic, reason)
	}
	m.retries.WithLabelValues(agentcommandcontract.ResultTopic)
	m.retries.WithLabelValues(rawcontract.ScanTopic)
	for _, state := range contract.CommandStates() {
		if commandOpen(state) {
			m.open.WithLabelValues(state)
		} else {
			m.ended.WithLabelValues(state)
		}
	}
	for _, collector := range []prometheus.Collector{m.receive, m.skipped, m.retries, m.open, m.ended} {
		if err := registry.Register(collector); err != nil {
			return nil, fmt.Errorf("đăng ký số đo đường lệnh: %w", err)
		}
	}
	return m, nil
}

// observeReceive ghi thời gian từ createdAt tới appliedAt, hai mốc cùng đồng hồ
// Agent Management. Đồng hồ vừa lùi thì tính là 0, vì histogram không nhận số âm
// theo nghĩa nào có ích.
func (m *CommandMetrics) observeReceive(createdAt, appliedAt time.Time) {
	m.receive.Observe(max(0, appliedAt.Sub(createdAt).Seconds()))
}

// setOpen ghi số lệnh chưa kết thúc. Trạng thái không có trong open là 0 lệnh.
func (m *CommandMetrics) setOpen(open map[string]int) {
	for _, state := range contract.CommandStates() {
		if commandOpen(state) {
			m.open.WithLabelValues(state).Set(float64(open[state]))
		}
	}
}

// countEnded cộng n lần vào trạng thái kết thúc state. m nil thì bỏ qua: server
// gRPC dựng riêng trong lab không có số đo.
func (m *CommandMetrics) countEnded(state string, n int) {
	if m != nil && n > 0 {
		m.ended.WithLabelValues(state).Add(float64(n))
	}
}

// commandOpen cho biết trạng thái state chưa kết thúc.
func commandOpen(state string) bool {
	switch state {
	case contract.CommandPending, contract.CommandSent, contract.CommandReceived, contract.CommandRunning:
		return true
	}
	return false
}
