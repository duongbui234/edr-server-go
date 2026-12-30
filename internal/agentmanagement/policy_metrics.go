package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
)

// Lý do bỏ một phần của báo cáo policy (LLD 9.3 mục 21). Cũng là nhãn reason của số đo.
const (
	policySkipTooMany   = "too_many_sections" // Phần tử thứ 17 trở đi.
	policySkipSection   = "unknown_section"   // Mục server chưa biết; cũng gặp khi Agent mới hơn server.
	policySkipDuplicate = "duplicate_section" // Mục nói hai lần trong một báo cáo; giữ lần cuối.
	policySkipDigest    = "invalid_digest"    // Chuỗi băm không dài 32 byte, coi như không có.
)

// policyCountEvery là nhịp tính lại số Máy theo trạng thái áp dụng policy.
const policyCountEvery = 30 * time.Second

// policyCountTimeout là hạn của một lượt đếm. Thiếu nó thì một PostgreSQL treo giữ vòng đếm mãi.
const policyCountTimeout = 10 * time.Second

// policyStates là mọi trạng thái áp dụng, để số đo có đủ bốn chuỗi kể cả khi không Máy nào ở trạng thái đó.
var policyStates = []string{contract.PolicyApplied, contract.PolicyPending, contract.PolicyFailed, contract.PolicyUnsupported}

// policySectionLabels là mọi mục tính trạng thái, để edr_agent_policy_failed_sections có đủ bốn chuỗi.
var policySectionLabels = slices.Collect(func(yield func(string) bool) {
	for _, source := range policySources {
		if !yield(source.section) {
			return
		}
	}
})

// PolicyMetrics là số đo của đường policy trong Agent Management (LLD 9.3 mục 28, LLD 9.4 mục 12). Nhãn chỉ có trạng
// thái, mục và lý do trong tập cố định, không có Agent hay nhóm.
type PolicyMetrics struct {
	// agents là số Máy theo trạng thái áp dụng, PolicyCounter cập nhật. Cần xem khi failed lớn hơn 0.
	agents *prometheus.GaugeVec
	// failed là số Máy đang báo lỗi ở từng mục policy. Một Máy lỗi hai mục được đếm ở cả hai. Cần xem khi lớn hơn 0.
	failed *prometheus.GaugeVec
	// slow là số Máy online quá 5 phút chưa áp policy mới. Lớn hơn 0 kéo dài là đường gửi có vấn đề.
	slow prometheus.Gauge
	// apply đo từ mốc muộn nhất trong ba mốc (policy đích đổi, Máy chuyển nhóm, Máy mở phiên) tới lúc nhận báo
	// cáo đã áp, mỗi mục một lần đo. Các mốc đều là giờ PostgreSQL.
	//
	// Mọi Agent áp xong trong 60 giây (Q32):
	//   sum(increase(edr_agent_policy_apply_seconds_bucket{le="60"}[1h])) / sum(increase(edr_agent_policy_apply_seconds_count[1h]))
	apply prometheus.Histogram
	// skipped đếm phần bị bỏ của báo cáo Agent gửi. Tăng liên tục là có Agent lỗi, hoặc mới hơn server.
	skipped *prometheus.CounterVec
}

// NewPolicyMetrics tạo số đo và đăng ký vào registry của tiến trình. Trả lỗi khi một tên đã đăng ký.
func NewPolicyMetrics(registry prometheus.Registerer) (*PolicyMetrics, error) {
	m := &PolicyMetrics{
		agents: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "edr_agent_policy_agents",
			Help: "Number of machines with a current agent, by policy state.",
		}, []string{"state"}),
		failed: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "edr_agent_policy_failed_sections",
			Help: "Number of machines reporting that they could not apply their current policy, by section.",
		}, []string{"section"}),
		slow: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "edr_agent_policy_slow_agents",
			Help: "Number of machines online for more than 5 minutes without having applied their current policy.",
		}),
		apply: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name: "edr_agent_policy_apply_seconds",
			Help: "Time from the latest of policy change, group move and session opening to the report that the policy is applied.",
			// Có mốc đúng 60 giây (ngưỡng Q32) và 90 giây (ngưỡng khi mất thông báo); thiếu thì phần trăm ở hai
			// ngưỡng chỉ là số nội suy.
			Buckets: []float64{0.5, 1, 2, 5, 10, 20, 30, 60, 90, 300, 3600},
		}),
		skipped: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_agent_policy_reports_skipped_total",
			Help: "Number of policy report parts dropped because the agent sent something invalid, by reason.",
		}, []string{"reason"}),
	}
	// Tạo sẵn chuỗi 0 để cảnh báo "tăng trong 5 phút" thấy chuỗi từ lúc khởi động.
	for _, reason := range []string{policySkipTooMany, policySkipSection, policySkipDuplicate, policySkipDigest} {
		m.skipped.WithLabelValues(reason)
	}
	// Các chuỗi của agents và failed chỉ có sau lượt đếm đầu tiên: số 0 giả lúc khởi động sẽ che số Máy đang lỗi.
	for _, collector := range []prometheus.Collector{m.agents, m.failed, m.slow, m.apply, m.skipped} {
		if err := registry.Register(collector); err != nil {
			return nil, fmt.Errorf("đăng ký số đo đường policy: %w", err)
		}
	}
	return m, nil
}

// skip cộng n phần bị bỏ vì reason. m nil thì bỏ qua: server gRPC dựng riêng trong lab không có số đo.
func (m *PolicyMetrics) skip(reason string, n int) {
	if m != nil && n > 0 {
		m.skipped.WithLabelValues(reason).Add(float64(n))
	}
}

// observeApply ghi thời gian một mục đi từ lúc cần áp tới lúc báo đã áp. m nil thì bỏ qua, như skip.
func (m *PolicyMetrics) observeApply(waited time.Duration) {
	if m != nil {
		m.apply.Observe(max(0, waited.Seconds())) // Đồng hồ PostgreSQL vừa lùi thì tính là 0.
	}
}

// PolicyCounter tính lại định kỳ số Máy theo trạng thái áp dụng policy. Dùng đúng phép tính của trang Máy và
// trang Nhóm (machinePolicyJoin), nên ba nơi không ra ba con số khác nhau.
type PolicyCounter struct {
	db      *sql.DB
	now     func() time.Time // Đồng hồ Agent Management, cho phép tính online.
	log     *slog.Logger
	metrics *PolicyMetrics
}

// NewPolicyCounter dựng bộ đếm trên pool role runtime db, với đồng hồ now của Agent Management.
func NewPolicyCounter(db *sql.DB, now func() time.Time, log *slog.Logger, metrics *PolicyMetrics) *PolicyCounter {
	return &PolicyCounter{db: db, now: now, log: log, metrics: metrics}
}

// Run đếm ngay rồi đếm lại theo nhịp tới khi ctx bị huỷ. Lỗi chỉ ghi log và số cũ được giữ; lượt sau làm lại.
func (c *PolicyCounter) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := c.Count(ctx); err != nil && ctx.Err() == nil {
			c.log.WarnContext(ctx, "chưa đếm được Máy theo trạng thái policy", "err", err)
		}
		_ = sleepContext(ctx, policyCountEvery) // Lỗi duy nhất là ctx bị huỷ, điều kiện vòng lặp đã kiểm.
	}
}

// Count chạy một lượt đếm và cập nhật số đo. Chỉ tính bản cài còn vòng đời, như trang Máy. Trả lỗi khi không
// đọc được PostgreSQL; khi đó số đo không đổi.
func (c *PolicyCounter) Count(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, policyCountTimeout)
	defer cancel()
	failed, err := c.failedSections(ctx)
	if err != nil {
		return err
	}
	rows, err := c.db.QueryContext(ctx, machinePresenceClock+`
		SELECT ps.policy_state, count(*), count(*) FILTER (WHERE pl.policy_slow)
		FROM agent a`+machineConnectionJoin+machinePolicyJoin+`
		WHERE a.lifecycle IN ('active', 'lost')
		GROUP BY ps.policy_state`,
		c.now(), agentpresencecontract.SilenceTimeout.Seconds(), 0.0) // Ngưỡng mất liên lạc lâu không đổi việc online.
	if err != nil {
		return fmt.Errorf("đếm Máy theo trạng thái policy: %w", err)
	}
	counts, slow := map[string]int{}, 0
	for rows.Next() {
		var (
			state   string
			n, late int
		)
		if err = rows.Scan(&state, &n, &late); err != nil {
			break
		}
		counts[state] = n
		slow += late
	}
	if err := errors.Join(err, rows.Err(), rows.Close()); err != nil {
		return fmt.Errorf("đếm Máy theo trạng thái policy: %w", err)
	}
	for _, state := range policyStates {
		c.metrics.agents.WithLabelValues(state).Set(float64(counts[state]))
	}
	for _, section := range policySectionLabels {
		c.metrics.failed.WithLabelValues(section).Set(float64(failed[section]))
	}
	c.metrics.slow.Set(float64(slow))
	return nil
}

// failedSections đếm Máy đang báo lỗi với đúng policy đích, theo từng mục. Mục không có Máy nào lỗi thì vắng. Trả lỗi
// database.
func (c *PolicyCounter) failedSections(ctx context.Context) (map[string]int, error) {
	rows, err := c.db.QueryContext(ctx, `
		SELECT pt.section, count(*)
		FROM agent a JOIN agent_session s ON s.agent_id = a.agent_id AND s.is_current`+policyTargets+`
		WHERE a.lifecycle IN ('active', 'lost') AND `+policySectionState+` = $1
		GROUP BY pt.section`, contract.PolicyFailed)
	if err != nil {
		return nil, fmt.Errorf("đếm Máy lỗi theo mục policy: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]int{}
	for rows.Next() {
		var section string
		var n int
		if err := rows.Scan(&section, &n); err != nil {
			return nil, fmt.Errorf("đọc số Máy lỗi của một mục: %w", err)
		}
		out[section] = n
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt số Máy lỗi theo mục policy: %w", err)
	}
	return out, nil
}
