package agentmanagement

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
)

const (
	// maxPolicyNotices: số Agent nhiều nhất được báo trong một lượt (LLD 9.3 mục 19 bước 2). Agent còn lại nhận
	// policy ở lần đối chiếu 60 giây.
	maxPolicyNotices = 1000
	// policyNoticeEvery: nhịp phát, 100 Agent mỗi giây. Mỗi thông báo làm Gateway gọi FetchPolicy, tức một giao
	// dịch PostgreSQL; phát dồn 1.000 cái thì chiếm hết kết nối của đường sự kiện.
	policyNoticeEvery = 10 * time.Millisecond
	// policyNoticeTimeout: hạn của câu tìm Agent online. Thiếu nó thì PostgreSQL treo giữ các lượt sau mãi.
	policyNoticeTimeout = 10 * time.Second
)

// PolicyNotices báo Agent Gateway rằng policy đích của một số nhóm đã đổi, hoặc một số Agent vừa chuyển nhóm (LLD
// 9.3 mục 19 bước 2, mục 22.4). Bên sửa gọi groupsChanged hoặc agentsMoved sau commit và không chờ: người dùng
// nhận trả lời ngay, một vòng nền (Run) phát dần. Thông báo chỉ là gợi ý, mất thì lần đối chiếu 60 giây bù.
type PolicyNotices struct {
	log *slog.Logger // Lỗi tìm Agent.
	// online trả các Agent đang online thuộc groups hoặc có trong agents, tối đa maxPolicyNotices, agents trước.
	online func(ctx context.Context, groups, agents []uuid.UUID) ([]uuid.UUID, error)
	// publish phát một thông báo và không chờ broker.
	publish func(ctx context.Context, agentID uuid.UUID)

	mu sync.Mutex // Giữ hai tập dưới.
	// groups, agents: phần chưa phát. Là tập hợp nên các lần sửa dồn dập gộp lại, không lớn hơn số nhóm và số
	// Agent của hệ thống dù vòng nền không kịp chạy.
	groups, agents map[uuid.UUID]struct{}
	wake           chan struct{} // Một chỗ: "có phần mới". Chỉ Run đọc.
}

// NewPolicyNotices dựng bộ phát thông báo policy; bên gọi phải chạy Run, nếu không thì không gì được phát.
//
// Tham số:
//   - db:       pool role runtime, để tìm Agent online.
//   - producer: producer của topic agent.downlink.
//   - now:      đồng hồ Agent Management, cho phép tính online dùng chung với trang Máy.
//   - log:      nhận lỗi tìm Agent và lỗi phát.
func NewPolicyNotices(db *sql.DB, producer *kgo.Client, now func() time.Time, log *slog.Logger) *PolicyNotices {
	return &PolicyNotices{
		log: log,
		online: func(ctx context.Context, groups, agents []uuid.UUID) ([]uuid.UUID, error) {
			return onlineAgents(ctx, db, now(), groups, agents)
		},
		publish: func(ctx context.Context, agentID uuid.UUID) {
			publishAgentDownlink(ctx, producer, log, agentID, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_POLICY_CHANGED)
		},
		groups: map[uuid.UUID]struct{}{}, agents: map[uuid.UUID]struct{}{},
		wake: make(chan struct{}, 1), // Một chỗ là đủ: Run lấy hết phần chưa phát mỗi lần thức.
	}
}

// groupsChanged báo policy đích của các nhóm ids đã đổi. Gọi sau commit.
func (n *PolicyNotices) groupsChanged(ids []uuid.UUID) { n.Changed(ids, nil) }

// agentsMoved báo các Agent ids vừa chuyển sang nhóm khác. Gọi sau commit.
func (n *PolicyNotices) agentsMoved(ids []uuid.UUID) { n.Changed(nil, ids) }

// Changed xếp các nhóm và Agent vào lượt phát kế tiếp rồi trả về ngay; không bao giờ chờ database hay Redpanda.
// An toàn khi n là nil (server gRPC dựng không có Redpanda), khi cả hai danh sách rỗng, và khi Run đã dừng.
func (n *PolicyNotices) Changed(groups, agents []uuid.UUID) {
	if n == nil || len(groups)+len(agents) == 0 {
		return
	}
	n.mu.Lock()
	for _, id := range groups {
		n.groups[id] = struct{}{}
	}
	for _, id := range agents {
		n.agents[id] = struct{}{}
	}
	n.mu.Unlock()
	select {
	case n.wake <- struct{}{}:
	default: // Đã có một tín hiệu chờ sẵn; Run lấy cả phần vừa thêm.
	}
}

// Run phát các thông báo đã xếp tới khi ctx bị huỷ. Dịch vụ dừng thì Run trả về ngay và bỏ phần chưa phát, để
// không giữ quá trình tắt; các Agent đó nhận policy ở lần đối chiếu.
func (n *PolicyNotices) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-n.wake:
			n.deliver(ctx)
		}
	}
}

// deliver phát một lượt cho phần đang xếp, theo nhịp policyNoticeEvery. Phần xếp thêm trong lúc phát thuộc lượt
// sau: Agent đã được báo ở lượt này có thể lấy policy trước lần sửa mới nên phải được báo lại.
func (n *PolicyNotices) deliver(ctx context.Context) {
	n.mu.Lock()
	groups, agents := slices.Collect(maps.Keys(n.groups)), slices.Collect(maps.Keys(n.agents))
	clear(n.groups)
	clear(n.agents)
	n.mu.Unlock()
	queryCtx, cancel := context.WithTimeout(ctx, policyNoticeTimeout)
	ids, err := n.online(queryCtx, groups, agents)
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			n.log.WarnContext(ctx, "không báo được policy đổi, Agent nhận ở lần đối chiếu", "err", err)
		}
		return
	}
	for _, id := range ids {
		n.publish(ctx, id)
		if sleepContext(ctx, policyNoticeEvery) != nil {
			return // Đang tắt: bỏ phần còn lại.
		}
	}
}

// onlineAgents tìm các bản cài đang online thuộc groups, hoặc có trong agents, bằng đúng phép tính online của
// trang Máy.
//
// Tham số:
//   - now:    giờ Agent Management, để xét phiên còn sống.
//   - groups: các nhóm có policy đích đổi.
//   - agents: các bản cài vừa chuyển nhóm; được xếp trước, để một lần sửa nhóm lớn không đẩy chúng ra ngoài trần.
//
// Trả tối đa maxPolicyNotices ID, hoặc lỗi database.
func onlineAgents(ctx context.Context, db *sql.DB, now time.Time, groups, agents []uuid.UUID) ([]uuid.UUID, error) {
	rows, err := db.QueryContext(ctx, machinePresenceClock+`
		SELECT a.agent_id FROM agent a`+machineConnectionJoin+`
		WHERE a.lifecycle IN ('active', 'lost') AND state.connection = 'online'
		  AND (a.group_id = ANY($4::uuid[]) OR a.agent_id = ANY($5::uuid[]))
		ORDER BY a.agent_id = ANY($5::uuid[]) DESC, a.agent_id
		LIMIT $6`, now, agentpresencecontract.SilenceTimeout.Seconds(), 0.0, // Ngưỡng mất liên lạc lâu không đổi việc online.
		uuidStrings(groups), uuidStrings(agents), maxPolicyNotices)
	if err != nil {
		return nil, fmt.Errorf("tìm Agent online cần báo policy: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("đọc Agent cần báo policy: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt Agent cần báo policy: %w", err)
	}
	return ids, nil
}
