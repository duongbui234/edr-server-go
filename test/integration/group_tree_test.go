package integration

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// lockRoot giữ dòng nhóm gốc như một thay đổi cây đang chạy, dùng với inOrder.
const lockRoot = `SELECT 1 FROM agent_group WHERE group_id = $1 FOR UPDATE`

// rename đổi tên group bằng quyền của actor.
func (l *groupTreeLab) rename(actor *am.AdminActor, group, name string, revision int32) (*am.AgentGroup, error) {
	out, err := l.policy.RenameAgentGroup(l.t.Context(), &am.RenameAgentGroupRequest{Actor: actor, GroupId: group, Name: name, ExpectedRevision: revision})
	return out.GetGroup(), err
}

// remove xoá group bằng quyền của actor.
func (l *groupTreeLab) remove(actor *am.AdminActor, group string, revision int32) error {
	_, err := l.policy.DeleteAgentGroup(l.t.Context(), &am.DeleteAgentGroupRequest{Actor: actor, GroupId: group, ExpectedRevision: revision})
	return err
}

// TestGroupTreeCountsMachinesByPolicyState: mỗi nhóm đếm Máy nằm thẳng trong nó theo bốn trạng thái, chậm
// nằm trong Đang chờ; bản cài đã kết thúc không tính (LLD 9.3 mục 21, 23.2).
func TestGroupTreeCountsMachinesByPolicyState(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	parent := l.group("Kế toán", "")
	child := l.group("Kế toán kho", parent)
	l.exec(`UPDATE agent_group_policy_target SET changed_at = now() - interval '1 hour'`)
	l.machines(parent, 2, machineIn{})                                             // Chưa mở phiên: Đang chờ, không chậm.
	l.machines(parent, 3, machineIn{opened: time.Hour, report: "applied"})         //
	l.machines(parent, 1, machineIn{opened: time.Hour, report: "failed"})          //
	l.machines(parent, 4, machineIn{opened: time.Hour, report: "unsupported"})     //
	l.machines(parent, 1, machineIn{opened: 4 * time.Minute})                      // Online chưa đủ 5 phút.
	l.machines(parent, 2, machineIn{opened: 6 * time.Minute})                      // Chậm.
	l.machines(parent, 1, machineIn{opened: time.Hour, offline: true})             // Máy tắt không bị gọi là chậm.
	l.machines(parent, 5, machineIn{lifecycle: "unenrolled", opened: time.Hour})   //
	l.machines(child, 1, machineIn{lifecycle: "lost", opened: 24 * 60 * time.Hour, // Mất liên lạc vẫn là Máy hiện hành.
		offline: true, report: "applied"})

	nodes, deleted := l.tree(commandActor("read_only"))
	require.Empty(t, deleted)
	require.Len(t, nodes, 3)
	counts := func(id string) []uint32 {
		n := nodes[id]
		return []uint32{n.GetMachines(), n.GetApplied(), n.GetPending(), n.GetSlow(), n.GetFailed(), n.GetUnsupported()}
	}
	require.Equal(t, []uint32{14, 3, 6, 2, 1, 4}, counts(parent))
	require.Equal(t, []uint32{1, 1, 0, 0, 0, 0}, counts(child), "không cộng vào nhóm cha")
	require.Equal(t, []uint32{0, 0, 0, 0, 0, 0}, counts(rootGroup))
	require.Equal(t, "Toàn tổ chức", nodes[rootGroup].GetGroup().GetName())
	require.Empty(t, nodes[rootGroup].GetGroup().GetParentId())
	require.Equal(t, rootGroup, nodes[parent].GetGroup().GetParentId())
	require.Equal(t, parent, nodes[child].GetGroup().GetParentId())
	require.EqualValues(t, 1, nodes[child].GetGroup().GetRevision())
	require.NotNil(t, nodes[child].GetGroup().GetCreatedAt())

	// Đổi policy là số đếm đúng ngay: bản đang áp không còn trùng policy đích.
	l.save(parent, 0, weekdayScan(), false)
	nodes, _ = l.tree(commandActor("read_only"))
	require.Equal(t, []uint32{14, 0, 10, 0, 0, 4}, counts(parent), "không Máy nào chậm ngay sau khi đổi")
	require.True(t, nodes[parent].GetHasOwnPolicy())
	require.False(t, nodes[child].GetHasOwnPolicy(), "kế thừa không phải là đặt riêng")
}

// TestGroupTreeFollowsTheViewersScope: phạm vi nhóm không tự gồm nhóm con (Đ13). Nhóm cha ngoài phạm vi
// thì được thay bằng nhóm gần nhất thấy được, và nhóm đã xoá chỉ hiện trong 460 ngày.
func TestGroupTreeFollowsTheViewersScope(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	ids := l.chain("A", "B", "C")
	admin := commandActor("administrator")
	recent, old, hidden := l.group("Kho cũ", ""), l.group("Kho rất cũ", ""), l.group("Kho của người khác", "")
	for _, id := range []string{recent, old, hidden} {
		require.NoError(t, l.remove(admin, id, 1))
	}
	l.exec(`UPDATE agent_group SET deleted_at = now() - interval '459 days' WHERE group_id = $1`, recent)
	l.exec(`UPDATE agent_group SET deleted_at = now() - interval '461 days' WHERE group_id = $1`, old)

	nodes, deleted := l.tree(commandActor("soc_analyst", ids[0], ids[2], recent, old))
	require.Len(t, nodes, 2)
	require.Empty(t, nodes[ids[0]].GetGroup().GetParentId(), "không lộ nhóm gốc")
	require.Equal(t, ids[0], nodes[ids[2]].GetGroup().GetParentId(), "C nằm dưới A khi không thấy B")
	require.Len(t, deleted, 1)
	require.Equal(t, []string{recent, "Kho cũ"}, []string{deleted[0].GetGroupId(), deleted[0].GetName()})
	require.NotNil(t, deleted[0].GetDeletedAt())
	require.Empty(t, deleted[0].GetParentId())

	nodes, _ = l.tree(commandActor("read_only", ids[0]))
	require.Len(t, nodes, 1, "được cấp A thì chưa thấy nhóm con")
	nodes, deleted = l.tree(commandActor("administrator", uuid.NewString()))
	require.Empty(t, nodes)
	require.Empty(t, deleted)
	_, deleted = l.tree(admin)
	require.Len(t, deleted, 2)

	_, err := l.policy.GetGroupTree(t.Context(), &am.GetGroupTreeRequest{Actor: commandActor("operator")})
	requireCommandError(t, err, codes.PermissionDenied, "FORBIDDEN")
}

// TestListGroupsNeedsOneConnection: đọc một trang nhóm rồi tìm nhóm cha của từng dòng chỉ dùng một kết nối
// database. Giữ một mà xin thêm một thì vài lời gọi cùng lúc chờ nhau tới hết hạn, và đăng ký, mở phiên, nhận sự
// kiện cũng đứng theo vì dùng chung pool.
func TestListGroupsNeedsOneConnection(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	groups := l.chain("cha", "con")
	l.runtime.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	// Còn trang sau, và người xem giới hạn nhóm nên phải đọc cây để giấu nhóm cha ngoài phạm vi.
	out, err := l.admin.ListAgentGroups(ctx, &am.ListAgentGroupsRequest{Actor: commandActor("read_only", groups...), Limit: 1})
	require.NoError(t, err)
	require.Len(t, out.GetItems(), 1)
	require.NotEmpty(t, out.GetNextCursor())
}

// TestListMachinesPlansForItsParameters: câu danh sách Máy luôn được lập kế hoạch theo đúng bộ lọc. Mặc định PostgreSQL
// chạy năm lần như vậy rồi có thể đổi sang kế hoạch dùng chung; với 10.000 Máy và 1.000 nhóm, kế hoạch đó quét lại
// bảng policy đích cho từng Máy và trang Máy từ 0,1 giây lên vài giây.
func TestListMachinesPlansForItsParameters(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	l.runtime.SetMaxOpenConns(1) // Để mọi lần gọi và câu hỏi bên dưới dùng cùng một kết nối.
	for range 8 {
		_, err := l.admin.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: commandActor("read_only"), Limit: 1})
		require.NoError(t, err)
	}
	var custom, generic int
	require.NoError(t, l.runtime.QueryRowContext(t.Context(), `
		SELECT sum(custom_plans), sum(generic_plans) FROM pg_prepared_statements
		WHERE statement LIKE '%sort_hostname%' AND statement NOT LIKE '%pg_prepared_statements%'`).Scan(&custom, &generic))
	require.Equal(t, []int{8, 0}, []int{custom, generic})
}

// TestCreateGroupKeepsEvidence: tạo nhóm ghi tên và nhóm cha vào kiểm toán, lần bị từ chối cũng để lại
// dòng thất bại; tầng thứ 6 thì bị từ chối (LLD 9.3 mục 22.1, 25).
func TestCreateGroupKeepsEvidence(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	ids := l.chain("2", "3", "4")
	create := func(actor *am.AdminActor, name, parent string) (*am.CreateAgentGroupResponse, error) {
		return l.admin.CreateAgentGroup(t.Context(), &am.CreateAgentGroupRequest{Actor: actor, Name: name, ParentId: parent})
	}
	actor := commandActor("administrator")
	out, err := create(actor, " 5 ", ids[2])
	require.NoError(t, err)
	fifth := out.GetGroup().GetGroupId()
	l.requireAudit(actor, "agent_group.create", fifth, "", `{"name":"5","parent_id":"`+ids[2]+`"}`)
	l.requireSoundTree()

	for name, tc := range map[string]struct {
		actor        *am.AdminActor
		name, parent string
		code         codes.Code
		reason       string
	}{
		"tầng thứ 6":             {commandActor("administrator"), "6", fifth, codes.FailedPrecondition, "GROUP_TOO_DEEP"},
		"trùng tên ở nhánh khác": {commandActor("administrator"), "4", "", codes.AlreadyExists, "GROUP_NAME_CONFLICT"},
		"không có nhóm cha":      {commandActor("administrator"), "6", uuid.NewString(), codes.NotFound, "NOT_FOUND"},
		"giới hạn nhóm":          {commandActor("administrator", fifth), "6", "", codes.PermissionDenied, "FORBIDDEN"},
		"SOC Analyst":            {commandActor("soc_analyst"), "6", "", codes.PermissionDenied, "FORBIDDEN"},
	} {
		t.Run(name, func(t *testing.T) {
			before := l.snapshot()
			_, err := create(tc.actor, tc.name, tc.parent)
			requireCommandError(t, err, tc.code, tc.reason)
			require.Equal(t, before, l.snapshot())
			l.requireAudit(tc.actor, "agent_group.create", "", tc.reason, "")
		})
	}
}

// TestGroupLimits: chạm 1.000 nhóm đang dùng, hoặc 2.000 nhóm tính cả nhóm xoá trong 460 ngày, thì không
// tạo được nhóm mới; nhóm xoá lâu hơn thôi tính (Đ18).
func TestGroupLimits(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	fill := func(n int, deletedAgo string) {
		l.exec(`WITH new AS (
				INSERT INTO agent_group (group_id, name, deleted_at)
				SELECT gen_random_uuid(), 'đầy ' || gen_random_uuid(), now() - $2::interval FROM generate_series(1, $1) RETURNING group_id, deleted_at)
			INSERT INTO agent_group_policy_target (group_id, section, content) SELECT group_id, 'scan_schedule', '' FROM new WHERE deleted_at IS NULL`, n, deletedAgo)
	}
	create := func(name string) error {
		_, err := l.admin.CreateAgentGroup(t.Context(), &am.CreateAgentGroupRequest{Actor: commandActor("administrator"), Name: name})
		return err
	}
	l.exec(`INSERT INTO agent_group (group_id, name, deleted_at) SELECT gen_random_uuid(), 'cũ', now() - interval '461 days' FROM generate_series(1, 5)`)
	l.exec(`WITH new AS (INSERT INTO agent_group (group_id, name) SELECT gen_random_uuid(), 'đầy ' || n FROM generate_series(1, 998) n RETURNING group_id)
		INSERT INTO agent_group_policy_target (group_id, section, content) SELECT group_id, 'scan_schedule', '' FROM new`)
	require.NoError(t, create("thứ 1.000")) // Nhóm gốc cũng tính.
	requireCommandError(t, create("thứ 1.001"), codes.FailedPrecondition, "GROUP_LIMIT")
	nodes, _ := l.tree(commandActor("administrator"))
	require.Len(t, nodes, contract.MaxLiveGroups, "trả hết cây lớn nhất trong một phản hồi")

	last := l.count(`SELECT count(*) FROM agent_group WHERE deleted_at IS NULL`)
	require.Equal(t, contract.MaxLiveGroups, last)
	var id string
	require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT group_id FROM agent_group WHERE name = 'thứ 1.000'`).Scan(&id))
	require.NoError(t, l.remove(commandActor("administrator"), id, 1))
	fill(1000, "10 days") // 999 đang dùng + 1.001 vừa xoá.
	requireCommandError(t, create("quá 2.000"), codes.FailedPrecondition, "GROUP_LIMIT")
	l.exec(`UPDATE agent_group SET deleted_at = now() - interval '461 days' WHERE group_id = $1`, id)
	require.NoError(t, create("có chỗ lại"))
	_, deleted := l.tree(commandActor("administrator"))
	require.Len(t, deleted, 1000)
}

// TestRenameGroup: đổi tên cả hai phía bỏ khoảng trắng, tăng revision, và người dựa trên dữ liệu cũ bị từ
// chối. Tên của nhóm đã xoá dùng lại được (Đ15).
func TestRenameGroup(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	group, other := l.group("Kế toán", ""), l.group("Nhân sự", "")
	actor := commandActor("administrator")
	out, err := l.rename(actor, group, "  Tài chính ", 1)
	require.NoError(t, err)
	require.Equal(t, []any{"Tài chính", int32(2), rootGroup}, []any{out.GetName(), out.GetRevision(), out.GetParentId()})
	l.requireAudit(actor, "agent_group.rename", group, "", `{"name_before":"Kế toán","name_after":"Tài chính"}`)

	same := commandActor("administrator")
	out, err = l.rename(same, group, "Tài chính", 2)
	require.NoError(t, err)
	require.EqualValues(t, 2, out.GetRevision(), "tên không đổi thì không ghi gì")
	require.Empty(t, l.treeAudits(same))

	for name, tc := range map[string]struct {
		group, name string
		revision    int32
		code        codes.Code
		reason      string
	}{
		"dữ liệu đã cũ":      {group, "Kế toán", 1, codes.FailedPrecondition, "GROUP_CHANGED"},
		"trùng tên":          {group, "Nhân sự", 2, codes.AlreadyExists, "GROUP_NAME_CONFLICT"},
		"trùng tên nhóm gốc": {group, "Toàn tổ chức", 2, codes.AlreadyExists, "GROUP_NAME_CONFLICT"},
		"nhóm gốc":           {rootGroup, "Công ty", 1, codes.FailedPrecondition, "GROUP_ROOT_FIXED"},
		"không có nhóm":      {uuid.Max.String(), "Kế toán", 1, codes.NotFound, "NOT_FOUND"},
	} {
		t.Run(name, func(t *testing.T) {
			actor, before := commandActor("administrator"), l.snapshot()
			_, err := l.rename(actor, tc.group, tc.name, tc.revision)
			requireCommandError(t, err, tc.code, tc.reason)
			require.Equal(t, before, l.snapshot())
			l.requireAudit(actor, "agent_group.rename", tc.group, tc.reason, "")
		})
	}
	for name, bad := range map[string][2]string{
		"tên rỗng": {group, " \t"}, "tên quá dài": {group, strings.Repeat("ế", 201)}, "có byte 0": {group, "a\x00b"}, "ID sai dạng": {"KT", "Kế toán"},
	} {
		_, err := l.rename(commandActor("administrator"), bad[0], bad[1], 2)
		require.Equal(t, codes.InvalidArgument, status.Code(err), name)
	}
	_, err = l.rename(commandActor("administrator"), group, strings.Repeat("ế", 200), 2)
	require.NoError(t, err)

	require.NoError(t, l.remove(commandActor("administrator"), other, 1))
	_, err = l.rename(commandActor("administrator"), group, "Nhân sự", 3)
	require.NoError(t, err, "tên của nhóm đã xoá")
	require.NotEmpty(t, l.group("Kế toán", ""), "tên cũ của nhóm đã đổi tên")
	_, err = l.rename(commandActor("administrator"), other, "Nhân sự cũ", 1)
	requireCommandError(t, err, codes.NotFound, "NOT_FOUND")
}

// TestMoveGroup: dời cả nhánh tính lại policy, và bị từ chối khi tạo vòng, quá sâu hay dựa trên dữ liệu
// cũ (LLD 9.3 mục 22.2).
func TestMoveGroup(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	left := l.chain("A", "B")
	right := l.chain("X", "Y", "Z")
	l.save(right[0], 0, weekdayScan(), false)
	l.machines(left[1], 3, machineIn{opened: time.Hour, report: "applied"})
	l.machines(left[0], 1, machineIn{opened: time.Hour, report: "unsupported"})
	move := func(actor *am.AdminActor, group, parent string, revision int32, dryRun bool) (*am.MoveAgentGroupResponse, error) {
		return l.policy.MoveAgentGroup(t.Context(), &am.MoveAgentGroupRequest{Actor: actor, GroupId: group, NewParentId: parent, ExpectedRevision: revision, DryRun: dryRun})
	}

	actor, before := commandActor("administrator"), l.snapshot()
	preview, err := move(actor, left[0], right[0], 1, true)
	require.NoError(t, err)
	require.Nil(t, preview.GetGroup())
	impact := preview.GetImpact()
	require.Equal(t, []uint32{2, 4, 1}, []uint32{impact.GetGroups(), impact.GetMachines(), impact.GetUnsupportedMachines()})
	require.Empty(t, impact.GetLosses())
	require.Empty(t, impact.GetLossesDigest())
	require.Equal(t, before, l.snapshot(), "xem trước không ghi gì")
	require.Empty(t, l.treeAudits(actor))

	out, err := move(actor, left[0], right[0], 1, false)
	require.NoError(t, err)
	require.Equal(t, []any{right[0], int32(2), "A"}, []any{out.GetGroup().GetParentId(), out.GetGroup().GetRevision(), out.GetGroup().GetName()})
	require.EqualValues(t, 4, out.GetImpact().GetMachines())
	l.requireAudit(actor, "agent_group.move", left[0], "", `{"parent_before":"`+rootGroup+`","parent_after":"`+right[0]+`","groups":2,"machines":4}`)
	l.requireSoundTree()
	require.Equal(t, "X", l.get(left[1]).GetEffective().GetSource().GetName())

	same := commandActor("administrator")
	out, err = move(same, left[0], right[0], 2, false)
	require.NoError(t, err)
	require.EqualValues(t, 2, out.GetGroup().GetRevision(), "đã ở đúng chỗ thì không ghi gì")
	require.Empty(t, l.treeAudits(same))

	for name, tc := range map[string]struct {
		group, parent string
		revision      int32
		code          codes.Code
		reason        string
	}{
		"dữ liệu đã cũ":      {left[0], rootGroup, 1, codes.FailedPrecondition, "GROUP_CHANGED"},
		"vào chính nó":       {right[0], right[0], 1, codes.FailedPrecondition, "GROUP_CYCLE"},
		"vào nhánh của nó":   {right[0], left[1], 1, codes.FailedPrecondition, "GROUP_CYCLE"},
		"nhánh quá sâu":      {left[0], right[2], 2, codes.FailedPrecondition, "GROUP_TOO_DEEP"}, // Gốc, X, Y, Z, A, B.
		"nhóm gốc":           {rootGroup, left[0], 1, codes.FailedPrecondition, "GROUP_ROOT_FIXED"},
		"không có nhóm":      {uuid.Max.String(), rootGroup, 1, codes.NotFound, "NOT_FOUND"},
		"không có nhóm cha":  {left[0], uuid.Max.String(), 2, codes.NotFound, "NOT_FOUND"},
		"thiếu nhóm cha mới": {left[0], "", 2, codes.InvalidArgument, "INVALID_REQUEST"},
	} {
		t.Run(name, func(t *testing.T) {
			actor, before := commandActor("administrator"), l.snapshot()
			for _, dryRun := range []bool{true, false} {
				_, err := move(actor, tc.group, tc.parent, tc.revision, dryRun)
				requireCommandError(t, err, tc.code, tc.reason)
			}
			require.Equal(t, before, l.snapshot())
			if tc.code == codes.InvalidArgument {
				require.Empty(t, l.treeAudits(actor))
				return
			}
			l.requireAudit(actor, "agent_group.move", tc.group, tc.reason, "") // Chỉ lần thật.
		})
	}
	_, err = move(commandActor("administrator"), left[1], right[2], 1, false)
	require.NoError(t, err, "nhóm lá xuống tầng 5 thì vừa đủ")
}

// TestMoveUnderLockedGroup: dời vào dưới nhóm đang khoá thì cả nhánh mất giá trị riêng và khoá riêng, sau
// khi xác nhận đúng danh sách đó (Đ16; LLD 9.3 mục 22.2).
func TestMoveUnderLockedGroup(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	locked := l.group("Khoá", "")
	branch := l.chain("A", "B")
	l.save(locked, 0, sundayScan(), true)
	l.save(branch[0], 0, weekdayScan(), true)
	actor := commandActor("administrator")
	req := &am.MoveAgentGroupRequest{Actor: actor, GroupId: branch[0], NewParentId: locked, ExpectedRevision: 1, DryRun: true}
	preview, err := l.policy.MoveAgentGroup(t.Context(), req)
	require.NoError(t, err)
	require.Len(t, preview.GetImpact().GetLosses(), 1)
	loss := preview.GetImpact().GetLosses()[0]
	require.Equal(t, []any{branch[0], "A", true, "quick"}, []any{loss.GetGroupId(), loss.GetName(), loss.GetScanSchedule().GetLocked(), loss.GetScanSchedule().GetValue().GetMode()})

	req.DryRun = false
	before := l.snapshot()
	_, err = l.policy.MoveAgentGroup(t.Context(), req)
	requireCommandError(t, err, codes.FailedPrecondition, "POLICY_IMPACT_CHANGED")
	require.Equal(t, before, l.snapshot())
	req.Actor, req.ConfirmedLosses = commandActor("administrator"), preview.GetImpact().GetLossesDigest()
	_, err = l.policy.MoveAgentGroup(t.Context(), req)
	require.NoError(t, err)
	l.requireSoundTree()

	audits := l.treeAudits(req.GetActor())
	require.Len(t, audits, 2)
	require.Equal(t, []string{"agent_group.move", "agent_policy.clear"}, []string{audits[0].Action, audits[1].Action})
	require.Equal(t, branch[0], audits[1].ObjectID)
	require.JSONEq(t, `{"lost":{"value":{"mode":"quick","days":[1,2,3,4,5],"time":"12:30"},"locked":true},"locked_by":"`+locked+`"}`, audits[1].Details)
	history, err := l.policy.ListPolicyVersions(t.Context(), &am.ListPolicyVersionsRequest{Actor: actor, GroupId: branch[0]})
	require.NoError(t, err)
	require.Len(t, history.GetItems(), 2)
	require.Equal(t, []string{"group_move", "Khoá"}, []string{history.GetItems()[0].GetOrigin(), history.GetItems()[0].GetCause().GetName()})
}

// TestOpposingMovesKeepTheTree: hai Administrator ở hai tiến trình cùng dời hai nhóm vào dưới nhau. Người
// sau đọc lại cây đã đổi và bị từ chối; cây không bao giờ có vòng (LLD 9.3 mục 20.2).
func TestOpposingMovesKeepTheTree(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	other := l.process()
	for round := range 10 {
		a, b := l.group(fmt.Sprint("a", round), ""), l.group(fmt.Sprint("b", round), "")
		var errs [2]error
		move := func(at int, client treeClient, group, parent string) func() {
			return func() {
				_, errs[at] = client.policy.MoveAgentGroup(t.Context(), &am.MoveAgentGroupRequest{
					Actor: commandActor("administrator"), GroupId: group, NewParentId: parent, ExpectedRevision: 1})
			}
		}
		var running sync.WaitGroup
		running.Go(move(0, l.treeClient, a, b))
		running.Go(move(1, other, b, a))
		running.Wait()
		won, lost := errs[0], errs[1]
		if won != nil {
			won, lost = lost, won
		}
		require.NoError(t, won)
		requireCommandError(t, lost, codes.FailedPrecondition, "GROUP_CYCLE")
		l.requireSoundTree()
	}
}

// TestDeleteGroup: chỉ xoá được nhóm không còn Máy hiện hành, nhóm con và token còn hiệu lực. Nhóm đã xoá
// không để lại policy đích hay lịch riêng (LLD 9.3 mục 22.3).
func TestDeleteGroup(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	group := l.group("Kế toán", "")
	child := l.group("Kế toán kho", group)
	l.save(group, 0, weekdayScan(), false)
	machines := append(l.machines(group, 3, machineIn{}), l.machines(group, 1, machineIn{lifecycle: "lost"})...)
	l.machines(group, 2, machineIn{lifecycle: "unenrolled"})
	l.token(group, 0, 1, time.Hour, false)
	l.token(group, 1, 2, time.Hour, false)
	l.token(group, 2, 2, time.Hour, false)  // Hết lượt.
	l.token(group, 0, 1, -time.Hour, false) // Hết hạn.
	l.token(group, 0, 1, time.Hour, true)   // Đã thu hồi.

	actor, before := commandActor("administrator"), l.snapshot()
	err := l.remove(actor, group, 1)
	requireCommandError(t, err, codes.FailedPrecondition, "GROUP_NOT_EMPTY")
	info, ok := status.Convert(err).Details()[0].(*errdetails.ErrorInfo)
	require.True(t, ok)
	require.Equal(t, map[string]string{"machines": "4", "children": "1", "tokens": "2"}, info.GetMetadata())
	require.Equal(t, before, l.snapshot())
	l.requireAudit(actor, "agent_group.delete", group, "GROUP_NOT_EMPTY", "")
	for name, tc := range map[string]struct {
		group    string
		revision int32
		code     codes.Code
		reason   string
	}{
		"nhóm gốc":      {rootGroup, 1, codes.FailedPrecondition, "GROUP_ROOT_FIXED"},
		"dữ liệu đã cũ": {child, 7, codes.FailedPrecondition, "GROUP_CHANGED"},
		"không có nhóm": {uuid.Max.String(), 1, codes.NotFound, "NOT_FOUND"},
	} {
		t.Run(name, func(t *testing.T) {
			requireCommandError(t, l.remove(commandActor("administrator"), tc.group, tc.revision), tc.code, tc.reason)
		})
	}

	require.NoError(t, l.remove(commandActor("administrator"), child, 1), "nhóm con chưa đặt gì")
	require.Zero(t, l.count(`SELECT count(*) FROM agent_group_policy WHERE group_id = $1`, child), "không có giá trị riêng thì không thêm phiên bản")
	l.exec(`UPDATE agent SET lifecycle = 'unenrolled' WHERE agent_id = ANY($1::uuid[])`, machines)
	l.exec(`UPDATE enrollment_token SET revoked_at = now() WHERE group_id = $1`, group)
	actor = commandActor("administrator")
	require.NoError(t, l.remove(actor, group, 1))
	l.requireAudit(actor, "agent_group.delete", group, "", `{"name":"Kế toán","parent_id":"`+rootGroup+`"}`)
	l.requireSoundTree()
	require.Zero(t, l.count(`SELECT count(*) FROM agent_group_policy_target WHERE group_id = $1`, group))
	require.Equal(t, 1, l.count(`SELECT count(*) FROM agent_group g JOIN agent_group_policy p ON p.group_id = g.group_id AND p.version = g.policy_version
		WHERE g.group_id = $1 AND g.deleted_at IS NOT NULL AND p.version = 2 AND p.origin = 'group_delete' AND p.scan_mode IS NULL AND NOT p.scan_locked`, group))

	requireCommandError(t, l.remove(commandActor("administrator"), group, 1), codes.NotFound, "NOT_FOUND")
	_, err = l.policy.GetGroupPolicy(t.Context(), &am.GetGroupPolicyRequest{Actor: actor, GroupId: group})
	requireCommandError(t, err, codes.NotFound, "NOT_FOUND")
	require.NotEqual(t, group, l.group("Kế toán", ""), "tên dùng lại được, là một nhóm khác (Đ15)")
	groups, err := l.admin.ListAgentGroups(t.Context(), &am.ListAgentGroupsRequest{Actor: actor})
	require.NoError(t, err)
	require.Len(t, groups.GetItems(), 2, "chỉ nhóm gốc và nhóm mới")
}

// TestDeleteWaitsForEnrollment: một lượt đăng ký đang chạy vào nhóm thì bên xoá chờ, rồi đếm thấy Máy mới
// và từ chối, nên không Máy nào nằm trong nhóm đã xoá (LLD 9.3 mục 20.2).
func TestDeleteWaitsForEnrollment(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	group := l.group("Kế toán", "")
	tx, err := l.super.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	var holder int
	require.NoError(t, tx.QueryRowContext(t.Context(), `SELECT pg_backend_pid()`).Scan(&holder))
	_, err = tx.ExecContext(t.Context(), `SET LOCAL session_replication_role = replica`) // Bỏ khoá ngoại tới token.
	require.NoError(t, err)
	_, err = tx.ExecContext(t.Context(), `SELECT 1 FROM agent_group WHERE group_id = $1 AND deleted_at IS NULL FOR KEY SHARE`, group)
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() { done <- l.remove(commandActor("administrator"), group, 1) }()
	require.Eventually(t, func() bool {
		return l.count(`SELECT count(*) FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid))`, holder) == 1
	}, 20*time.Second, 5*time.Millisecond, "bên xoá phải chờ lượt đăng ký")
	id := uuid.NewString()
	_, err = tx.ExecContext(t.Context(), `INSERT INTO machine VALUES ($1, $1::uuid::text, 'verified')`, id)
	require.NoError(t, err)
	_, err = tx.ExecContext(t.Context(), `
		INSERT INTO agent (agent_id, install_id, public_key_sha256, group_id, enrolled_with_token_id, machine_guid, hostname, os_version, agent_version, enroll_response, machine_id)
		VALUES ($1, gen_random_uuid(), decode(repeat('00', 32), 'hex'), $2, gen_random_uuid(), $1::uuid::text, 'KT', 'w', '1', '', $1)`, id, group)
	require.NoError(t, err)
	require.NoError(t, tx.Commit())
	requireCommandError(t, <-done, codes.FailedPrecondition, "GROUP_NOT_EMPTY")
	l.requireSoundTree()
}

// treeWrites là mọi RPC sửa cây và policy, với yêu cầu hợp lệ cho nhóm group ở phiên bản 1. Trả lỗi theo
// tên hành động kiểm toán.
func (l *groupTreeLab) treeWrites(group, parent string) map[string]func(actor *am.AdminActor, dryRun bool) error {
	ctx := l.t.Context()
	return map[string]func(*am.AdminActor, bool) error{
		"agent_group.rename": func(actor *am.AdminActor, _ bool) error {
			_, err := l.rename(actor, group, "Tên mới", 1)
			return err
		},
		"agent_group.delete": func(actor *am.AdminActor, _ bool) error { return l.remove(actor, group, 1) },
		"agent_group.move": func(actor *am.AdminActor, dryRun bool) error {
			_, err := l.policy.MoveAgentGroup(ctx, &am.MoveAgentGroupRequest{Actor: actor, GroupId: group, NewParentId: parent, ExpectedRevision: 1, DryRun: dryRun})
			return err
		},
		"agent_policy.save": func(actor *am.AdminActor, dryRun bool) error {
			_, err := l.policy.SaveGroupPolicy(ctx, &am.SaveGroupPolicyRequest{Actor: actor, GroupId: group, ExpectedVersion: 2,
				ScanSchedule: &am.ScanScheduleSetting{Value: noScan()}, DryRun: dryRun})
			return err
		},
		"agent_policy.restore": func(actor *am.AdminActor, dryRun bool) error {
			_, err := l.policy.RestorePolicyVersion(ctx, &am.RestorePolicyVersionRequest{Actor: actor, GroupId: group, Version: 1, ExpectedVersion: 2, DryRun: dryRun})
			return err
		},
	}
}

// TestTreeEditNeedsFullScopeAdministrator: SOC Analyst, Read-only và Administrator giới hạn nhóm gọi
// thẳng gRPC đều bị từ chối, có kiểm toán, dù nhóm nằm trong phạm vi của họ (Đ12, Đ13).
func TestTreeEditNeedsFullScopeAdministrator(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	group, parent := l.group("Kế toán", ""), l.group("Nhân sự", "")
	l.save(group, 0, weekdayScan(), false)
	l.save(group, 1, sundayScan(), false)
	before := l.snapshot()
	for action, write := range l.treeWrites(group, parent) {
		for name, actor := range map[string]*am.AdminActor{
			"SOC Analyst": commandActor("soc_analyst"), "Read-only": commandActor("read_only"),
			"Administrator giới hạn nhóm": commandActor("administrator", group, parent, rootGroup),
		} {
			t.Run(action+" "+name, func(t *testing.T) {
				requireCommandError(t, write(actor, false), codes.PermissionDenied, "FORBIDDEN")
				l.requireAudit(actor, action, group, "FORBIDDEN", "")
			})
		}
	}
	require.Equal(t, before, l.snapshot())

	// Cả ba vai trò đọc được; nhóm ngoài phạm vi thì bị từ chối và để lại dấu.
	for _, role := range []string{"administrator", "soc_analyst", "read_only"} {
		for name, read := range map[string]func(*am.AdminActor, string) error{
			"policy": func(actor *am.AdminActor, id string) error {
				_, err := l.policy.GetGroupPolicy(t.Context(), &am.GetGroupPolicyRequest{Actor: actor, GroupId: id})
				return err
			},
			"lịch sử": func(actor *am.AdminActor, id string) error {
				_, err := l.policy.ListPolicyVersions(t.Context(), &am.ListPolicyVersionsRequest{Actor: actor, GroupId: id})
				return err
			},
			"một phiên bản": func(actor *am.AdminActor, id string) error {
				_, err := l.policy.GetPolicyVersion(t.Context(), &am.GetPolicyVersionRequest{Actor: actor, GroupId: id, Version: 1})
				return err
			},
		} {
			t.Run(role+" "+name, func(t *testing.T) {
				actor := commandActor(role, group)
				require.NoError(t, read(actor, group))
				require.Empty(t, l.treeAudits(actor))
				requireCommandError(t, read(actor, parent), codes.PermissionDenied, "FORBIDDEN")
				l.requireAudit(actor, "agent_policy.read", parent, "FORBIDDEN", "")
				requireCommandError(t, read(commandActor(role, group), uuid.NewString()), codes.PermissionDenied, "FORBIDDEN")
				requireCommandError(t, read(commandActor(role), "KT"), codes.InvalidArgument, "INVALID_REQUEST")
			})
		}
	}
}

// TestTreeEditNeedsAudit: không ghi được kiểm toán thì không đổi cây, không lưu policy. Lần bị từ chối vì
// lý do khác vẫn bị từ chối như thường (LLD 9.3 mục 25, 27.2).
func TestTreeEditNeedsAudit(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	group, parent := l.group("Kế toán", ""), l.group("Nhân sự", "")
	l.save(group, 0, weekdayScan(), false)
	l.save(group, 1, sundayScan(), false)
	before, restore := l.snapshot(), l.blockAudit()
	writes := l.treeWrites(group, parent)
	for action, write := range writes {
		require.Equal(t, codes.Unavailable, status.Code(write(commandActor("administrator"), false)), action)
		requireCommandError(t, write(commandActor("read_only"), false), codes.PermissionDenied, "FORBIDDEN")
	}
	_, err := l.admin.CreateAgentGroup(t.Context(), &am.CreateAgentGroupRequest{Actor: commandActor("administrator"), Name: "Kho"})
	require.Equal(t, codes.Unavailable, status.Code(err))
	for _, action := range []string{"agent_group.move", "agent_policy.save", "agent_policy.restore"} {
		require.NoError(t, writes[action](commandActor("administrator"), true), "xem trước không cần kiểm toán")
	}
	_, err = l.policy.GetGroupPolicy(t.Context(), &am.GetGroupPolicyRequest{Actor: commandActor("read_only", parent), GroupId: group})
	require.Equal(t, codes.Unavailable, status.Code(err), "xem nhóm ngoài phạm vi mà không ghi được dấu")
	require.Equal(t, before, l.snapshot())
	restore()
	l.requireSoundTree()
	for _, action := range []string{"agent_policy.save", "agent_group.rename"} {
		require.NoError(t, writes[action](commandActor("administrator"), false), "không để lại khoá hay lượt chờ nào")
	}
}

// TestTreeEditGivesUpWaiting: người khác giữ khoá cây quá 5 giây thì trả 503 và không giữ lại lượt chờ.
// Trong lúc đó xem cây và xem trước vẫn chạy, vì chúng không khoá (LLD 9.3 mục 20.2, 20.3).
func TestTreeEditGivesUpWaiting(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	group := l.group("Kế toán", "")
	tx, err := l.super.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(t.Context(), lockRoot, rootGroup)
	require.NoError(t, err)

	var errs [12]error // Nhiều hơn 10 kết nối của pool.
	var running sync.WaitGroup
	for i := range errs {
		running.Go(func() { _, errs[i] = l.rename(commandActor("administrator"), group, fmt.Sprint("tên ", i), 1) })
	}
	require.Eventually(t, func() bool {
		return l.count(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0
	}, 20*time.Second, 5*time.Millisecond)
	require.Equal(t, 1, l.count(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`),
		"một người giữ kết nối, những người khác chờ ngoài pool")
	l.tree(commandActor("read_only"))
	_, err = l.policy.SaveGroupPolicy(t.Context(), &am.SaveGroupPolicyRequest{
		Actor: commandActor("administrator"), GroupId: group, ScanSchedule: &am.ScanScheduleSetting{Value: weekdayScan()}, DryRun: true})
	require.NoError(t, err)
	running.Wait()
	for _, err := range errs {
		require.Equal(t, codes.Unavailable, status.Code(err))
	}
	require.NoError(t, tx.Rollback())
	_, err = l.rename(commandActor("administrator"), group, "Tài chính", 1)
	require.NoError(t, err)
}
