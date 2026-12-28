package alertmanagement_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Quy tắc theo nhóm: bản chép cây nhóm, xét nhóm con, xét lại, nhóm không còn và cảnh báo khi không đồng bộ được
// (06.19 mục 19, 20, 21.3, 22.1).

// TestGroupRuleCoversSubgroupsAsTheTreeStands: quy tắc theo nhóm khớp cả nhóm con, kể cả nhóm tạo sau khi lưu quy tắc;
// nhóm bị dời thì xét theo cây lúc nhận bản tin; cảnh báo không gắn Máy hay không rõ nhóm chỉ khớp "Mọi nhóm".
func TestGroupRuleCoversSubgroupsAsTheTreeStands(t *testing.T) {
	t.Parallel()
	l, tree := newGroupLab(t)
	l.maintain(t)
	finance := l.rule(t, inGroup(groupA))
	everyone := l.rule(t, nil)
	require.Equal(t, "Kế toán", finance.GetGroupName())

	child := uuid.New()
	tree.put(child, "Công nợ", groupA)
	l.maintain(t)
	l.apply(t, l.message(t, 1, from(2, child)))
	require.EqualValues(t, 1, l.matched(t, finance, 1), "nhóm con tạo sau khi lưu quy tắc cũng khớp")
	require.EqualValues(t, 1, l.matched(t, everyone, 1))

	l.apply(t, l.message(t, 2, from(3, groupB)))
	l.maintain(t) // Cây mới hơn bản tin: dòng chờ của cảnh báo 2 xong.
	require.Zero(t, l.matched(t, finance, 2))
	tree.put(groupB, "Kho", groupA)
	l.maintain(t)
	require.Zero(t, l.matched(t, finance, 2), "dời nhóm sau đó không xét lại cảnh báo cũ")
	l.apply(t, l.message(t, 3, from(3, groupB)))
	require.EqualValues(t, 1, l.matched(t, finance, 3), "Kho đã nằm dưới Kế toán")
	tree.put(groupB, "Kho", rootGroupID)
	l.maintain(t)
	l.apply(t, l.message(t, 4, from(3, groupB)))
	require.Zero(t, l.matched(t, finance, 4), "Kho đã rời Kế toán")

	// Cảnh báo không gắn Máy, và cảnh báo của bản cũ không ghi nhóm của Máy.
	noMachine := func(m *alertcontract.Message) { m.Source, m.Agents = alertcontract.SourceSystem, nil } // Ví dụ cảnh báo kết nối.
	legacy := l.message(t, 6, from(4, groupA))
	legacy.Agents[0].GroupID = uuid.Nil // Chỉ bản tin khuôn Phase 1 để trống, nên không dựng được bằng Encode.
	l.apply(t, l.message(t, 5, noMachine), legacy)
	for _, n := range []int{5, 6} {
		require.Zero(t, l.matched(t, finance, n), "cảnh báo %d", n)
		require.EqualValues(t, 1, l.matched(t, everyone, n), "cảnh báo %d", n)
		id := alertID(n)
		require.Zero(t, l.number(t, "SELECT count(*) FROM email_recheck WHERE alert_id = $1", id[:]), "không nhóm nào thì không có gì để chờ")
	}
}

// TestWarehouseAlertSpreadingToFinanceMailsEachGroupOnce: cảnh báo Nghiêm trọng bắt đầu ở Kho rồi lan sang Kế toán thì
// quy tắc của mỗi nhóm có đúng một email, vào lúc nó khớp.
func TestWarehouseAlertSpreadingToFinanceMailsEachGroupOnce(t *testing.T) {
	t.Parallel()
	l, _ := newGroupLab(t)
	l.maintain(t)
	critical := func(group uuid.UUID) func(*alertsv1.EmailRuleSpec) {
		return func(s *alertsv1.EmailRuleSpec) {
			s.GroupId, s.MinSeverity = group.String(), alertcontract.SeverityCritical
		}
	}
	warehouse, finance := l.rule(t, critical(groupB)), l.rule(t, critical(groupA))
	l.startDelivery(t)
	spread := func(machine int, group uuid.UUID) alertcontract.Message {
		return l.message(t, 1, func(m *alertcontract.Message) {
			m.Severity = alertcontract.SeverityCritical
			from(machine, group)(m)
		})
	}

	l.apply(t, spread(2, groupB))
	eventually(t, func() bool { return l.sender.match(warehouse, 1) != nil }, "đội Kho được báo ngay")
	l.maintain(t)
	require.Zero(t, l.matched(t, finance, 1), "Kế toán chưa bị")

	l.clock.Advance(10 * time.Minute)
	l.apply(t, spread(3, groupA))
	eventually(t, func() bool { return l.sender.match(finance, 1) != nil }, "đội Kế toán được báo lúc cảnh báo lan tới")
	l.maintain(t)
	l.apply(t, spread(4, groupA), spread(5, groupB))
	require.EqualValues(t, 2, l.matches(t, "true"))
	require.Greater(t, l.sender.match(finance, 1).GetMatchedAt().AsTime().Sub(l.sender.match(warehouse, 1).GetMatchedAt().AsTime()),
		9*time.Minute, "mỗi quy tắc khớp vào lúc của nó")
	require.Contains(t, l.sender.match(finance, 1).GetGroupNames(), "Kế toán")
	l.sender.mu.Lock()
	defer l.sender.mu.Unlock()
	require.Len(t, l.sender.deliveries, 2)
	for key, times := range l.sender.deliveries {
		require.Equal(t, 1, times, "mỗi email đi một lần: %s", key)
	}
}

// TestGroupRuleCatchesUpAfterAgentManagementReturns (Đ13): Agent Management dừng thì cảnh báo vẫn được nhận, quy tắc
// theo nhóm xét trên bản chép gần nhất rồi xét lại sau lần đồng bộ kế. Quy tắc đặt sau lúc nhận không áp ngược (Q34).
func TestGroupRuleCatchesUpAfterAgentManagementReturns(t *testing.T) {
	t.Parallel()
	l, tree := newGroupLab(t)
	l.maintain(t)
	finance := l.rule(t, inGroup(groupA))
	everyone := l.rule(t, nil)
	tree.setDown(true)
	child := uuid.New()
	tree.put(child, "Công nợ", groupA) // Nhóm mà bản chép chưa có.

	l.apply(t, l.message(t, 1, from(2, child)))
	require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM alert"))
	require.EqualValues(t, 1, l.matched(t, everyone, 1), "quy tắc Mọi nhóm không chờ cây")
	require.Zero(t, l.matched(t, finance, 1))
	require.Error(t, l.store.MaintainEmail(t.Context()))
	require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM email_recheck"), "còn chờ cây mới")

	l.apply(t, l.message(t, 2, from(3, groupA)))
	require.EqualValues(t, 1, l.matched(t, finance, 2), "nhóm đã có trong bản chép vẫn xét được")

	later := l.rule(t, inGroup(groupA))
	l.update(t, finance, func(s *alertsv1.EmailRuleSpec) { s.Recipients = []string{"moi@example.com"} })
	tree.setDown(false)
	l.maintain(t)
	require.EqualValues(t, 1, l.matched(t, finance, 1), "sửa người nhận không làm mất dòng chờ")
	require.Zero(t, l.matched(t, later, 1), "quy tắc đặt sau lúc nhận không áp cho bản tin cũ")
	require.Zero(t, l.number(t, "SELECT count(*) FROM email_recheck"))
	require.Zero(t, l.metric(t, "edr_alert_email_recheck_expired_total"))
}

// TestEvaluationFailureWhileAgentManagementIsDown: lần xét đầu lỗi đúng lúc không đồng bộ được cây: quy tắc "Mọi nhóm"
// được xét ở lượt kế, quy tắc theo nhóm vẫn chờ cây mới (Đ17).
func TestEvaluationFailureWhileAgentManagementIsDown(t *testing.T) {
	t.Parallel()
	l, tree := newGroupLab(t)
	l.maintain(t)
	finance := l.rule(t, inGroup(groupA))
	everyone := l.rule(t, nil)
	tree.setDown(true)
	child := uuid.New()
	tree.put(child, "Công nợ", groupA)
	l.exec(t, "ALTER TABLE email_match ADD CONSTRAINT boom CHECK (false) NOT VALID")
	l.apply(t, l.message(t, 1, from(2, child)))
	l.exec(t, "ALTER TABLE email_match DROP CONSTRAINT boom")

	require.Error(t, l.store.MaintainEmail(t.Context()))
	require.EqualValues(t, 1, l.matched(t, everyone, 1))
	require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM email_recheck WHERE NOT from_error"), "còn chờ cây cho quy tắc theo nhóm")

	tree.setDown(false)
	l.maintain(t)
	require.EqualValues(t, 1, l.matched(t, finance, 1))
	require.Zero(t, l.number(t, "SELECT count(*) FROM email_recheck"))
}

// TestGroupRecheckUsesTheOldCopyAfter24Hours: cây không đồng bộ được suốt 24 giờ thì lượt cuối xét quy tắc theo nhóm
// bằng bản chép đang có rồi bỏ dòng, có đếm: bảng chờ không phình mãi.
func TestGroupRecheckUsesTheOldCopyAfter24Hours(t *testing.T) {
	t.Parallel()
	l, tree := newGroupLab(t)
	l.maintain(t)
	finance := l.rule(t, inGroup(groupA))
	tree.setDown(true)
	child := uuid.New()
	tree.put(child, "Công nợ", groupA)
	l.exec(t, "ALTER TABLE email_match ADD CONSTRAINT boom CHECK (false) NOT VALID")
	l.apply(t, l.message(t, 1, from(2, groupA))) // Nhóm có trong bản chép nhưng lần xét lỗi.
	l.exec(t, "ALTER TABLE email_match DROP CONSTRAINT boom")
	l.apply(t, l.message(t, 2, from(3, child))) // Nhóm bản chép chưa có.

	require.Error(t, l.store.MaintainEmail(t.Context()))
	require.Zero(t, l.matches(t, "true"), "chưa quá 24 giờ thì chưa dùng bản cũ cho dòng chờ")
	require.EqualValues(t, 2, l.number(t, "SELECT count(*) FROM email_recheck"))

	l.clock.Advance(25 * time.Hour)
	require.Error(t, l.store.MaintainEmail(t.Context()))
	require.EqualValues(t, 1, l.matched(t, finance, 1), "bản chép cũ đủ để báo cho Kế toán")
	require.Zero(t, l.matched(t, finance, 2))
	require.Zero(t, l.number(t, "SELECT count(*) FROM email_recheck"))
	require.Equal(t, 2, l.metric(t, "edr_alert_email_recheck_expired_total"))
}

// TestGroupRuleNeedsAGroupThatExists: chọn một nhóm chưa có trong bản chép thì đồng bộ ngay một lần rồi mới quyết; giữ
// nguyên nhóm thì không kiểm, nên quy tắc của nhóm đã xoá vẫn tắt, sửa và đổi nhóm được (06.19 mục 22.1).
func TestGroupRuleNeedsAGroupThatExists(t *testing.T) {
	t.Parallel()
	l, tree := newGroupLab(t)
	child := uuid.New()
	tree.put(child, "Công nợ", groupA) // Chưa lần nào đồng bộ.
	rule := l.rule(t, inGroup(child))
	require.Equal(t, "Công nợ", rule.GetGroupName())
	require.False(t, rule.GetGroupDeleted())
	require.NotNil(t, l.list(t).GetGroupSyncedAt())

	requireUnknown := func(err error, why string) {
		t.Helper()
		require.Equal(t, codes.FailedPrecondition, status.Code(err), "%s: %v", why, err)
		require.Equal(t, contract.GroupUnknownReason, rpcerr.Reason(err), why)
	}
	requireUnknown(l.createError(t, inGroup(uuid.New())), "nhóm không có")
	gone := uuid.New()
	tree.put(gone, "Đã giải thể", groupA)
	tree.delete(gone)
	requireUnknown(l.createError(t, inGroup(gone)), "nhóm đã xoá")
	tree.setDown(true)
	late := uuid.New()
	tree.put(late, "Mới", groupA)
	requireUnknown(l.createError(t, inGroup(late)), "không hỏi được cây")
	l.rule(t, inGroup(groupA)) // Nhóm đã chép thì không cần hỏi.
	require.EqualValues(t, 2, l.number(t, "SELECT count(*) FROM email_rule"))

	tree.setDown(false)
	tree.delete(child)
	l.maintain(t)
	current := l.listed(t, rule)
	require.True(t, current.GetGroupDeleted())
	require.Equal(t, rule.GetRevision(), current.GetRevision(), "đánh dấu nhóm mất không làm người đang sửa bị từ chối")
	current = l.update(t, current, func(s *alertsv1.EmailRuleSpec) { s.Enabled = false })
	require.True(t, current.GetGroupDeleted())
	current = l.update(t, current, func(s *alertsv1.EmailRuleSpec) { s.Recipients = []string{"moi@example.com"} })
	require.True(t, current.GetGroupDeleted(), "lưu mà không đổi nhóm thì dấu còn")

	change := func(group uuid.UUID) (*alertsv1.UpdateEmailRuleResponse, error) {
		next := spec(inGroup(group))
		next.Name = current.GetSpec().GetName()
		return l.rules.UpdateEmailRule(t.Context(), &alertsv1.UpdateEmailRuleRequest{
			Actor: adminActor(), RequestId: uuid.NewString(), RuleId: current.GetRuleId(), Revision: current.GetRevision(), Spec: next,
		})
	}
	_, err := change(uuid.New())
	requireUnknown(err, "đổi sang nhóm không có")
	changed, err := change(groupB)
	require.NoError(t, err)
	require.False(t, changed.GetRule().GetGroupDeleted())
	require.Equal(t, "Kho", changed.GetRule().GetGroupName())
	require.EqualValues(t, 1, l.number(t, `SELECT count(*) FROM email_rule
		WHERE rule_id = $1 AND group_gone_at IS NULL AND NOT notice_pending`, rule.GetRuleId()))
	require.EqualValues(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'alert.email_rule.update'
		AND details->'old'->>'group_id' = $1 AND details->'new'->>'group_id' = $2`, child.String(), groupB.String()),
		"kiểm toán ghi nhóm trước và sau")
}

// TestDeletedGroupIsShownAndMailedOnce (Đ15): nhóm của quy tắc bị xoá hay mất thì trang thấy, và người nhận được đúng
// một thư báo cho mỗi lần mất.
func TestDeletedGroupIsShownAndMailedOnce(t *testing.T) {
	t.Parallel()
	l, tree := newGroupLab(t)
	l.maintain(t)
	finance := l.rule(t, inGroup(groupA))
	l.sender.down(codes.Unavailable) // Lần giao đầu hỏng: thư báo phải được giao lại, không sinh thư thứ hai.
	l.startDelivery(t)

	tree.delete(groupA)
	l.maintain(t)
	require.True(t, l.listed(t, finance).GetGroupDeleted())
	l.maintain(t)
	eventually(t, func() bool { return len(l.sender.requests()) > 0 }, "đã thử giao")
	l.sender.answer(nil)
	eventually(t, func() bool { return len(l.sender.notified()) == 1 }, "thư báo tới")
	require.Equal(t, "Kế toán", l.sender.notified()[0].GetGroupName())
	require.Equal(t, finance.GetRuleId(), l.sender.notified()[0].GetRuleId())

	// Quy tắc lưu đúng lúc nhóm vừa bị xoá: cây không đổi nữa nhưng lượt sau vẫn bắt được.
	l.exec(t, "UPDATE email_rule SET group_gone_at = NULL")
	l.maintain(t)
	require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM email_rule WHERE group_gone_at IS NOT NULL"))
	eventually(t, func() bool { return len(l.sender.notified()) == 2 }, "lần mất mới có thư mới")

	// Nhóm quay lại, rồi biến mất khỏi danh sách (Agent Management khôi phục về bản cũ).
	tree.put(groupA, "Kế toán", rootGroupID)
	l.maintain(t)
	require.False(t, l.listed(t, finance).GetGroupDeleted())
	l.apply(t, l.message(t, 1, from(2, groupA)))
	require.EqualValues(t, 1, l.matched(t, finance, 1))
	tree.forget(groupA)
	l.maintain(t)
	require.True(t, l.listed(t, finance).GetGroupDeleted(), "nhóm vắng trong danh sách cũng là không còn")
	eventually(t, func() bool { return len(l.sender.notified()) == 3 }, "thư báo của lần mất này")
	require.NotEqual(t, l.sender.notified()[0].GetNoticeId(), l.sender.notified()[2].GetNoticeId())
	eventually(t, func() bool {
		return l.number(t, "SELECT count(*) FROM email_rule WHERE notice_pending") == 0
	}, "không còn thư chờ")
}

// TestRefusedNoticeIsCounted: thư báo bị bên gửi từ chối được đếm, và vẫn chờ tới khi được dọn.
func TestRefusedNoticeIsCounted(t *testing.T) {
	t.Parallel()
	l, tree := newGroupLab(t)
	l.maintain(t)
	l.rule(t, inGroup(groupA))
	l.sender.answer(func(req *integrationv1.DeliverEmailMatchesRequest) error {
		if len(req.GetNotices()) > 0 {
			return status.Error(codes.InvalidArgument, "mục hỏng")
		}
		return nil
	})
	l.startDelivery(t)
	tree.delete(groupA)
	l.maintain(t)
	eventually(t, func() bool { return l.metric(t, "edr_alert_email_refused_total", "kind=notice") >= 1 }, "đếm thư báo bị từ chối")
	require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM email_rule WHERE notice_pending"))
}

// TestIncompleteTreeIsIgnored: phản hồi đầy đủ mà thiếu nhóm gốc bị bỏ, không đánh dấu mọi nhóm là mất.
func TestIncompleteTreeIsIgnored(t *testing.T) {
	t.Parallel()
	l, tree := newGroupLab(t)
	l.maintain(t)
	finance := l.rule(t, inGroup(groupA))
	synced := l.list(t).GetGroupSyncedAt().AsTime()

	tree.setRootless(true)
	tree.forget(groupA)
	require.Error(t, l.store.MaintainEmail(t.Context()))
	require.False(t, l.listed(t, finance).GetGroupDeleted())
	require.Zero(t, l.number(t, "SELECT count(*) FROM group_node WHERE missing"))
	require.Equal(t, synced, l.list(t).GetGroupSyncedAt().AsTime(), "không tính là đã đồng bộ")
	require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM email_link WHERE peer = 'agent-management' AND failing_since IS NOT NULL"))
}

// TestBrokenGroupSyncRaisesOneAlert (Đ18): đường tới Agent Management hỏng liền 15 phút và đang có quy tắc theo nhóm
// bật thì có đúng một cảnh báo cho mỗi đợt.
func TestBrokenGroupSyncRaisesOneAlert(t *testing.T) {
	t.Parallel()
	l, tree := newGroupLab(t)
	l.maintain(t)
	l.rule(t, func(s *alertsv1.EmailRuleSpec) { s.GroupId, s.Enabled = groupB.String(), false })
	broken := func() { require.Error(t, l.store.MaintainEmail(t.Context())) }
	tree.setDown(true)
	broken()
	l.clock.Advance(20 * time.Minute)
	broken()
	require.Zero(t, l.systemAlerts(t, groupSyncTitle), "không quy tắc theo nhóm nào đang bật")

	l.rule(t, inGroup(groupA))
	broken()
	require.EqualValues(t, 1, l.systemAlerts(t, groupSyncTitle))
	broken()
	require.EqualValues(t, 1, l.systemAlerts(t, groupSyncTitle), "một đợt một cảnh báo")
	require.EqualValues(t, 1, l.number(t, `SELECT count(*) FROM alert
		WHERE rule_id = 'e93559b6-d345-4e92-86d8-295be8501cc7' AND severity_id = 3 AND entity_value = 'agent-management'`))

	tree.setDown(false)
	l.maintain(t)
	l.clock.Advance(6 * time.Minute)
	l.maintain(t) // Khoẻ liền quá 5 phút: cho báo lại.
	tree.setDown(true)
	broken()
	l.clock.Advance(14 * time.Minute)
	broken()
	require.EqualValues(t, 1, l.systemAlerts(t, groupSyncTitle), "chưa đủ 15 phút")
	l.clock.Advance(2 * time.Minute)
	broken()
	require.EqualValues(t, 2, l.systemAlerts(t, groupSyncTitle))
}

// TestMissingAgentManagementAddressRaisesTheAlert: chưa khai địa chỉ Agent Management thì quy tắc theo nhóm chờ, và
// sau 15 phút có cảnh báo, không im lặng.
func TestMissingAgentManagementAddressRaisesTheAlert(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	l.exec(t, "INSERT INTO group_node (group_id, name, deleted) VALUES ($1, 'Kế toán', false)", groupA)
	l.rule(t, inGroup(groupA))
	l.maintain(t)
	l.clock.Advance(16 * time.Minute)
	l.maintain(t)
	require.EqualValues(t, 1, l.systemAlerts(t, groupSyncTitle))
}

// TestLargeGroupTreeIsCopied: cây lớn hơn trần nhận 4 MiB mặc định của gRPC vẫn chép được.
func TestLargeGroupTreeIsCopied(t *testing.T) {
	t.Parallel()
	l, tree := newGroupLab(t)
	name := strings.Repeat("ộ", 200)
	for range 11_000 {
		tree.put(uuid.New(), name, rootGroupID)
	}
	l.maintain(t)
	require.EqualValues(t, 11_003, l.number(t, "SELECT count(*) FROM group_node"))
}
