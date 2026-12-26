package integration

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// policySaveRequest dựng yêu cầu lưu của một Administrator mới, để kiểm toán của từng lần tách nhau.
func policySaveRequest(group string, version int32, value *am.ScanSchedule, locked bool) *am.SaveGroupPolicyRequest {
	return &am.SaveGroupPolicyRequest{
		Actor: commandActor("administrator"), GroupId: group, ExpectedVersion: version,
		ScanSchedule: &am.ScanScheduleSetting{Value: value, Locked: locked},
	}
}

// requireSchedule kiểm một lịch; want nil là kế thừa hoặc chưa nhóm nào đặt.
func requireSchedule(t *testing.T, want, got *am.ScanSchedule) {
	t.Helper()
	require.True(t, proto.Equal(want, got), "muốn %v, có %v", want, got)
}

// history đọc mọi phiên bản policy của group, mới nhất trước.
func (l *groupTreeLab) history(group string) []*am.PolicyVersion {
	l.t.Helper()
	out, err := l.policy.ListPolicyVersions(l.t.Context(), &am.ListPolicyVersionsRequest{Actor: commandActor("read_only"), GroupId: group})
	require.NoError(l.t, err)
	require.False(l.t, out.GetHasMore())
	return out.GetItems()
}

// TestSaveGroupPolicy: ví dụ ở LLD 9.3 mục 18. Xem trước ra 2 nhóm, 42 Máy, 3 chưa hỗ trợ và không ghi
// gì; có thêm Máy đăng ký sau đó thì vẫn lưu được; lưu xong là có hiệu lực ở cả nhóm con.
func TestSaveGroupPolicy(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	group := l.group("Kế toán", "")
	child, other := l.group("Kế toán kho", group), l.group("Nhân sự", "")
	l.machines(group, 27, machineIn{opened: time.Hour, report: "applied"})
	l.machines(group, 8, machineIn{}) // Chưa mở phiên nào thì chưa biết, không tính là chưa hỗ trợ.
	l.machines(group, 3, machineIn{opened: time.Hour, report: "unsupported"})
	l.machines(child, 4, machineIn{opened: time.Hour, report: "applied"})
	l.machines(child, 2, machineIn{lifecycle: "uninstalled"})
	l.machines(other, 12, machineIn{opened: time.Hour, report: "applied"})
	empty := l.get(group)
	require.Zero(t, empty.GetVersion())
	require.Nil(t, empty.GetSavedAt())
	require.Nil(t, empty.GetScanSchedule().GetValue())
	require.Nil(t, empty.GetEffective().GetValue())
	require.Nil(t, empty.GetEffective().GetSource())

	req, before := policySaveRequest(group, 0, weekdayScan(), false), l.snapshot()
	req.DryRun = true
	preview, err := l.policy.SaveGroupPolicy(t.Context(), req)
	require.NoError(t, err)
	require.True(t, proto.Equal(&am.SaveGroupPolicyResponse{Impact: &am.PolicyImpact{Groups: 2, Machines: 42, UnsupportedMachines: 3}}, preview), preview)
	require.Equal(t, before, l.snapshot())
	require.Empty(t, l.treeAudits(req.GetActor()))

	l.machines(child, 1, machineIn{})
	req.DryRun = false
	saved, err := l.policy.SaveGroupPolicy(t.Context(), req)
	require.NoError(t, err)
	require.EqualValues(t, 1, saved.GetVersion())
	require.EqualValues(t, 43, saved.GetImpact().GetMachines(), "số thật lúc lưu")
	l.requireAudit(req.GetActor(), "agent_policy.save", group, "", `{"version_before":0,"version_after":1,
		"before":{"value":null,"locked":false},"after":{"value":{"mode":"quick","days":[1,2,3,4,5],"time":"12:30"},"locked":false},
		"groups":2,"machines":43}`)
	l.requireSoundTree()

	got := l.get(group)
	require.EqualValues(t, 1, got.GetVersion())
	require.Equal(t, "lan", got.GetSavedByName())
	require.WithinDuration(t, time.Now(), got.GetSavedAt().AsTime(), time.Minute)
	requireSchedule(t, weekdayScan(), got.GetScanSchedule().GetValue())
	below := l.get(child)
	require.Zero(t, below.GetVersion())
	require.Nil(t, below.GetScanSchedule().GetValue(), "nhóm con vẫn là kế thừa")
	requireSchedule(t, weekdayScan(), below.GetEffective().GetValue())
	require.Equal(t, []string{group, "Kế toán"}, []string{below.GetEffective().GetSource().GetGroupId(), below.GetEffective().GetSource().GetName()})
	require.Nil(t, below.GetEffective().GetLockedBy())
	require.Nil(t, l.get(other).GetEffective().GetValue())

	// Người chỉ có nhóm con: thấy lịch, không thấy lịch đến từ đâu.
	hidden, err := l.policy.GetGroupPolicy(t.Context(), &am.GetGroupPolicyRequest{Actor: commandActor("soc_analyst", child), GroupId: child})
	require.NoError(t, err)
	requireSchedule(t, weekdayScan(), hidden.GetEffective().GetValue())
	require.True(t, proto.Equal(&am.GroupRef{OutsideScope: true}, hidden.GetEffective().GetSource()), hidden.GetEffective().GetSource())
}

// TestSaveOverridesAndInherits: lịch riêng thay trọn lịch của nhóm cha, "không quét" khác với chưa đặt
// gì, bỏ lịch riêng thì trở lại kế thừa. Lưu mà không đổi gì thì thành công, không thêm phiên bản và
// không ghi kiểm toán.
func TestSaveOverridesAndInherits(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	ids := l.chain("Kế toán", "Kế toán kho")
	group, child := ids[0], ids[1]
	digest := func(id string) (out string) {
		require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT encode(digest, 'hex') FROM agent_group_policy_target WHERE group_id = $1`, id).Scan(&out))
		return out
	}
	unset := digest(child)
	l.save(rootGroup, 0, sundayScan(), false)
	inherited := digest(child)
	require.NotEqual(t, unset, inherited)

	out := l.save(child, 0, &am.ScanSchedule{Mode: "full", IsoDays: []uint32{5, 1}, MinuteOfDay: 0}, false)
	require.EqualValues(t, 1, out.GetImpact().GetGroups(), "nhóm cha không đổi")
	requireSchedule(t, &am.ScanSchedule{Mode: "full", IsoDays: []uint32{1, 5}}, l.get(child).GetEffective().GetValue()) // Ngày xếp lại tăng dần.
	require.Equal(t, inherited, digest(group))

	l.save(child, 1, noScan(), false)
	requireSchedule(t, noScan(), l.get(child).GetEffective().GetValue())
	require.Equal(t, child, l.get(child).GetEffective().GetSource().GetGroupId())
	require.Equal(t, unset, digest(child), "không quét và chưa đặt gì là một nội dung với Agent")

	l.save(child, 2, nil, false)
	require.Equal(t, inherited, digest(child))
	require.Equal(t, "Toàn tổ chức", l.get(child).GetEffective().GetSource().GetName())
	l.requireSoundTree()

	before := l.snapshot()
	for name, req := range map[string]*am.SaveGroupPolicyRequest{
		"cùng nội dung":     policySaveRequest(rootGroup, 1, sundayScan(), false),
		"vẫn kế thừa":       policySaveRequest(child, 3, nil, false),
		"không gửi mục nào": {Actor: commandActor("administrator"), GroupId: rootGroup, ExpectedVersion: 1},
	} {
		t.Run(name, func(t *testing.T) {
			for _, dryRun := range []bool{true, false} {
				req.DryRun = dryRun
				out, err := l.policy.SaveGroupPolicy(t.Context(), req)
				require.NoError(t, err)
				require.True(t, proto.Equal(&am.SaveGroupPolicyResponse{Version: req.GetExpectedVersion(), Impact: &am.PolicyImpact{}}, out), out)
			}
			require.Empty(t, l.treeAudits(req.GetActor()))
		})
	}
	require.Equal(t, before, l.snapshot())
}

// TestSaveRefusals: phiên bản cũ, lịch sai khuôn và nhóm không còn đều bị từ chối mà không đổi gì.
func TestSaveRefusals(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	group, gone := l.group("Kế toán", ""), l.group("Kho cũ", "")
	require.NoError(t, l.remove(commandActor("administrator"), gone, 1))
	l.save(group, 0, weekdayScan(), false)
	before := l.snapshot()
	for name, tc := range map[string]struct {
		req    *am.SaveGroupPolicyRequest
		code   codes.Code
		reason string
	}{
		"có người vừa lưu": {policySaveRequest(group, 0, sundayScan(), false), codes.FailedPrecondition, "POLICY_VERSION_CONFLICT"},
		"phiên bản lạ":     {policySaveRequest(group, 9, sundayScan(), false), codes.FailedPrecondition, "POLICY_VERSION_CONFLICT"},
		"nhóm đã xoá":      {policySaveRequest(gone, 0, sundayScan(), false), codes.NotFound, "NOT_FOUND"},
		"không có nhóm":    {policySaveRequest(uuid.Max.String(), 0, sundayScan(), false), codes.NotFound, "NOT_FOUND"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := l.policy.SaveGroupPolicy(t.Context(), tc.req)
			requireCommandError(t, err, tc.code, tc.reason)
			l.requireAudit(tc.req.GetActor(), "agent_policy.save", tc.req.GetGroupId(), tc.reason, "")
		})
	}
	for name, value := range map[string]*am.ScanSchedule{
		"kiểu lạ":               {Mode: "deep", IsoDays: []uint32{1}},
		"thiếu kiểu":            {IsoDays: []uint32{1}, MinuteOfDay: 60},
		"thiếu ngày":            {Mode: "quick", MinuteOfDay: 60},
		"ngày 0":                {Mode: "quick", IsoDays: []uint32{0}},
		"ngày 8":                {Mode: "quick", IsoDays: []uint32{8}},
		"ngày lặp":              {Mode: "quick", IsoDays: []uint32{1, 2, 1}},
		"phút 1440":             {Mode: "quick", IsoDays: []uint32{1}, MinuteOfDay: 1440},
		"phút tràn số 16 bit":   {Mode: "quick", IsoDays: []uint32{1}, MinuteOfDay: 65536 + 60},
		"ngày tràn số 16 bit":   {Mode: "quick", IsoDays: []uint32{65537}, MinuteOfDay: 60},
		"không quét mà có ngày": {Mode: "off", IsoDays: []uint32{1}},
		"không quét mà có giờ":  {Mode: "off", MinuteOfDay: 60},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := l.policy.SaveGroupPolicy(t.Context(), policySaveRequest(group, 1, value, false))
			requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST")
		})
	}
	require.Equal(t, before, l.snapshot())
}

// TestConcurrentSavesKeepOne: hai Administrator ở hai tiến trình cùng lưu một nhóm từ cùng phiên bản.
// Người tới khoá trước thắng, người sau nhận POLICY_VERSION_CONFLICT và biết ai vừa lưu.
func TestConcurrentSavesKeepOne(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	group, other := l.group("Kế toán", ""), l.process()
	first, second := policySaveRequest(group, 0, weekdayScan(), false), policySaveRequest(group, 0, sundayScan(), false)
	first.Actor.Username, second.Actor.Username = "hoa", "lan"
	var firstErr, secondErr error
	inOrderOn(t, l.super, lockRoot, rootGroup,
		func() { _, firstErr = l.policy.SaveGroupPolicy(t.Context(), first) },
		func() { _, secondErr = other.policy.SaveGroupPolicy(t.Context(), second) })
	require.NoError(t, firstErr)
	requireCommandError(t, secondErr, codes.FailedPrecondition, "POLICY_VERSION_CONFLICT")
	got := l.get(group)
	require.Equal(t, "hoa", got.GetSavedByName())
	requireSchedule(t, weekdayScan(), got.GetScanSchedule().GetValue())
	require.Len(t, l.history(group), 1)
	l.requireSoundTree()
}

// TestLockTakesPrivateValues: khoá ở nhóm cha liệt kê mọi nhóm bên dưới sẽ mất giá trị hoặc khoá riêng,
// đòi xác nhận đúng danh sách đó, rồi xoá trong cùng giao dịch. Giá trị cũ còn trong lịch sử và không tự
// trở về khi mở khoá (Q16, Đ16).
func TestLockTakesPrivateValues(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	ids := l.chain("Kế toán", "Kế toán kho")
	group, child := ids[0], ids[1]
	third := l.group("Nhân sự", "")
	l.save(rootGroup, 0, sundayScan(), false)
	l.save(group, 0, weekdayScan(), false)
	l.save(child, 0, nil, true) // Chỉ khoá, không đặt giá trị: vẫn là thứ để mất.
	machines := l.machines(group, 2, machineIn{opened: time.Hour, report: "applied"})
	require.Len(t, machines, 2)

	req := policySaveRequest(rootGroup, 1, sundayScan(), true)
	req.DryRun = true
	preview, err := l.policy.SaveGroupPolicy(t.Context(), req)
	require.NoError(t, err)
	impact := preview.GetImpact()
	require.Equal(t, []uint32{2, 2}, []uint32{impact.GetGroups(), impact.GetMachines()})
	lost := map[string]*am.PolicyLoss{}
	for _, loss := range impact.GetLosses() {
		lost[loss.GetName()] = loss
	}
	require.Len(t, lost, 2)
	requireSchedule(t, weekdayScan(), lost["Kế toán"].GetScanSchedule().GetValue())
	require.True(t, lost["Kế toán kho"].GetScanSchedule().GetLocked())
	require.Nil(t, lost["Kế toán kho"].GetScanSchedule().GetValue())
	require.Regexp(t, `^[0-9a-f]{64}$`, impact.GetLossesDigest())

	// Gọi thẳng mà chưa xác nhận, và danh sách đổi sau khi xem: đều phải hỏi lại, không nhóm nào đổi.
	before := l.snapshot()
	unconfirmed := policySaveRequest(rootGroup, 1, sundayScan(), true)
	_, err = l.policy.SaveGroupPolicy(t.Context(), unconfirmed)
	requireCommandError(t, err, codes.FailedPrecondition, "POLICY_IMPACT_CHANGED")
	require.Equal(t, before, l.snapshot())
	l.requireAudit(unconfirmed.GetActor(), "agent_policy.save", rootGroup, "POLICY_IMPACT_CHANGED", "")
	l.save(third, 0, weekdayScan(), false)
	before, req.DryRun, req.ConfirmedLosses = l.snapshot(), false, impact.GetLossesDigest()
	_, err = l.policy.SaveGroupPolicy(t.Context(), req)
	requireCommandError(t, err, codes.FailedPrecondition, "POLICY_IMPACT_CHANGED")
	require.Equal(t, before, l.snapshot())

	req.Actor, req.DryRun = commandActor("administrator"), true
	preview, err = l.policy.SaveGroupPolicy(t.Context(), req)
	require.NoError(t, err)
	req.DryRun, req.ConfirmedLosses = false, preview.GetImpact().GetLossesDigest()
	saved, err := l.policy.SaveGroupPolicy(t.Context(), req)
	require.NoError(t, err)
	require.Len(t, saved.GetImpact().GetLosses(), 3)
	l.requireSoundTree()
	cleared := map[string]string{}
	for _, audit := range l.treeAudits(req.GetActor()) {
		require.Equal(t, "success", audit.Outcome)
		cleared[audit.Action+" "+audit.ObjectID] = audit.Details
	}
	require.Len(t, cleared, 4)
	require.JSONEq(t, `{"lost":{"value":null,"locked":true},"locked_by":"`+rootGroup+`"}`, cleared["agent_policy.clear "+child])
	require.Contains(t, cleared, "agent_policy.clear "+group)
	require.Contains(t, cleared, "agent_policy.clear "+third)
	require.Contains(t, cleared, "agent_policy.save "+rootGroup)
	for _, id := range []string{group, child, third} {
		got := l.get(id)
		require.EqualValues(t, 2, got.GetVersion())
		require.Nil(t, got.GetScanSchedule().GetValue())
		require.False(t, got.GetScanSchedule().GetLocked())
		requireSchedule(t, sundayScan(), got.GetEffective().GetValue())
		require.Equal(t, rootGroup, got.GetEffective().GetLockedBy().GetGroupId())
		history := l.history(id)
		require.Equal(t, []string{"parent_lock", "Toàn tổ chức", "lan"}, []string{history[0].GetOrigin(), history[0].GetCause().GetName(), history[0].GetCreatedByName()})
	}

	// Nhóm con không đặt được gì ở mục đã khoá, kể cả "không quét", chỉ khoá, hay quay về bản cũ.
	for name, refused := range map[string]*am.SaveGroupPolicyRequest{
		"đặt lịch": policySaveRequest(child, 2, weekdayScan(), false), "không quét": policySaveRequest(child, 2, noScan(), false), "chỉ khoá": policySaveRequest(child, 2, nil, true),
	} {
		_, err := l.policy.SaveGroupPolicy(t.Context(), refused)
		requireCommandError(t, err, codes.FailedPrecondition, "POLICY_SECTION_LOCKED")
		l.requireAudit(refused.GetActor(), "agent_policy.save", child, "POLICY_SECTION_LOCKED", "")
		require.NotEmpty(t, name)
	}
	restore := &am.RestorePolicyVersionRequest{Actor: commandActor("administrator"), GroupId: group, Version: 1, ExpectedVersion: 2}
	_, err = l.policy.RestorePolicyVersion(t.Context(), restore)
	requireCommandError(t, err, codes.FailedPrecondition, "POLICY_SECTION_LOCKED")
	l.requireAudit(restore.GetActor(), "agent_policy.restore", group, "POLICY_SECTION_LOCKED", "")

	// Mở khoá: không gì tự trở về, nhưng đặt lại được.
	opened := l.save(rootGroup, 2, sundayScan(), false)
	require.Zero(t, opened.GetImpact().GetGroups(), "mở khoá không đổi lịch của nhóm nào")
	require.False(t, l.get(child).GetScanSchedule().GetLocked(), "khoá riêng không tự trở lại")
	require.Nil(t, l.get(group).GetScanSchedule().GetValue())
	restore.Actor = commandActor("administrator")
	out, err := l.policy.RestorePolicyVersion(t.Context(), restore)
	require.NoError(t, err)
	require.EqualValues(t, 3, out.GetVersion())
	requireSchedule(t, weekdayScan(), l.get(group).GetEffective().GetValue())
	l.requireSoundTree()
}

// TestLockInheritedValue: khoá được cả khi nhóm chưa đặt lịch riêng; các nhóm bên dưới giữ đúng lịch nhóm
// đó đang kế thừa, kể cả khi nhóm gốc đổi lịch thì chúng đổi theo (Đ16).
func TestLockInheritedValue(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	ids := l.chain("Kế toán", "Kế toán kho")
	l.save(rootGroup, 0, sundayScan(), false)
	l.save(ids[1], 0, weekdayScan(), false)
	l.save(ids[0], 0, nil, true)
	got := l.get(ids[1]).GetEffective()
	requireSchedule(t, sundayScan(), got.GetValue())
	require.Equal(t, []string{"Toàn tổ chức", "Kế toán"}, []string{got.GetSource().GetName(), got.GetLockedBy().GetName()})
	require.Equal(t, ids[0], l.get(ids[0]).GetEffective().GetLockedBy().GetGroupId(), "nhóm đang khoá có thể là chính nó")
	require.Len(t, l.history(ids[1]), 2)

	l.save(rootGroup, 1, weekdayScan(), false)
	requireSchedule(t, weekdayScan(), l.get(ids[1]).GetEffective().GetValue())
	l.requireSoundTree()
}

// TestLockRootOfFullTree: khoá lịch ở nhóm gốc của cây lớn nhất, khi mọi nhóm đều đang có lịch riêng và 9 mục loại trừ
// riêng, vẫn xong trong hạn 5 giây mà API Gateway đặt cho mỗi lời gọi. Các mục loại trừ không mất.
func TestLockRootOfFullTree(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	below := contract.MaxLiveGroups - 1
	l.exec(`INSERT INTO agent_group (group_id, name, parent_id) SELECT gen_random_uuid(), 'nhóm ' || n, $1 FROM generate_series(1, $2::integer) n`,
		contract.RootGroupID, below)
	l.exec(`INSERT INTO agent_group_policy (group_id, version, scan_mode, scan_days, scan_minute, origin, created_by, created_by_name)
		SELECT group_id, 1, 'quick', '{1}', 60, 'save', gen_random_uuid(), 'an' FROM agent_group WHERE parent_id IS NOT NULL`)
	l.exec(`INSERT INTO agent_group_policy_list (group_id, version, section, entries)
		SELECT group_id, 1, s, CASE WHEN s = 'app_blocks' THEN '[]' ELSE
		       (SELECT jsonb_agg(jsonb_build_object('kind', 'folder', 'value', 'C:\' || name || '\' || i, 'note', 'x')) FROM generate_series(1, 9) i) END
		FROM agent_group CROSS JOIN unnest(ARRAY['scan_exclusions', 'app_blocks']) s WHERE parent_id IS NOT NULL`)
	l.exec(`UPDATE agent_group SET policy_version = 1, list_version = 1 WHERE parent_id IS NOT NULL`)

	request := policySaveRequest(contract.RootGroupID, 0, weekdayScan(), true)
	request.DryRun = true
	preview, err := l.policy.SaveGroupPolicy(t.Context(), request)
	require.NoError(t, err)
	require.Len(t, preview.GetImpact().GetLosses(), below)

	request.DryRun, request.ConfirmedLosses = false, preview.GetImpact().GetLossesDigest()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err = l.policy.SaveGroupPolicy(ctx, request)
	require.NoError(t, err)
	require.Equal(t, below, l.count(`SELECT count(*) FROM agent_group g JOIN agent_group_policy p
		ON p.group_id = g.group_id AND p.version = g.policy_version
		WHERE p.version = 2 AND p.scan_mode IS NULL AND NOT p.scan_locked AND p.origin = 'parent_lock' AND p.cause_group_id = $1`, contract.RootGroupID))
	require.Equal(t, below, l.count(`SELECT count(*) FROM audit_events WHERE action = 'agent_policy.clear' AND outcome = 'success'`))
	require.Equal(t, below, l.count(`SELECT count(*) FROM agent_group g JOIN agent_group_policy_list p ON p.group_id = g.group_id AND p.version = g.list_version
		WHERE p.version = 2 AND p.section = 'scan_exclusions' AND jsonb_array_length(p.entries) = 9`))
	l.requireSoundTree()
}

// TestPolicyHistoryAndRestore: lịch sử có người, giờ, lý do và nội dung trước sau; quay về tạo phiên bản
// mới, có xem trước, và bị từ chối khi có người vừa lưu hay phiên bản không còn (LLD 9.3 mục 20.3).
func TestPolicyHistoryAndRestore(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	ids := l.chain("Kế toán", "Kế toán kho")
	group, child := ids[0], ids[1]
	l.save(group, 0, weekdayScan(), false)
	l.save(group, 1, sundayScan(), true)
	l.save(group, 2, noScan(), false)
	l.machines(child, 2, machineIn{opened: time.Hour, report: "applied"})

	page := func(limit, before int32) *am.ListPolicyVersionsResponse {
		out, err := l.policy.ListPolicyVersions(t.Context(), &am.ListPolicyVersionsRequest{Actor: commandActor("soc_analyst", group), GroupId: group, Limit: limit, BeforeVersion: before})
		require.NoError(t, err)
		return out
	}
	versions := func(out *am.ListPolicyVersionsResponse) (got []int32) {
		for _, item := range out.GetItems() {
			got = append(got, item.GetVersion())
		}
		return got
	}
	first := page(2, 0)
	require.Equal(t, []int32{3, 2}, versions(first))
	require.True(t, first.GetHasMore())
	rest := page(2, 2)
	require.Equal(t, []int32{1}, versions(rest))
	require.False(t, rest.GetHasMore())
	require.Equal(t, []any{"save", "lan", int32(0)}, []any{rest.GetItems()[0].GetOrigin(), rest.GetItems()[0].GetCreatedByName(), rest.GetItems()[0].GetRestoredFrom()})
	require.NotNil(t, rest.GetItems()[0].GetCreatedAt())
	require.Nil(t, rest.GetItems()[0].GetCause())
	for _, bad := range []*am.ListPolicyVersionsRequest{{Limit: 101}, {Limit: -1}, {BeforeVersion: -1}} {
		bad.Actor, bad.GroupId = commandActor("read_only"), group
		_, err := l.policy.ListPolicyVersions(t.Context(), bad)
		requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST")
	}

	version := func(number int32) (*am.GetPolicyVersionResponse, error) {
		return l.policy.GetPolicyVersion(t.Context(), &am.GetPolicyVersionRequest{Actor: commandActor("read_only"), GroupId: group, Version: number})
	}
	second, err := version(2)
	require.NoError(t, err)
	require.EqualValues(t, 2, second.GetVersion().GetVersion())
	require.True(t, second.GetScanSchedule().GetLocked())
	requireSchedule(t, sundayScan(), second.GetScanSchedule().GetValue())
	requireSchedule(t, weekdayScan(), second.GetPreviousScanSchedule().GetValue())
	oldest, err := version(1)
	require.NoError(t, err)
	require.Nil(t, oldest.GetPreviousScanSchedule(), "chưa có bản nào trước đó")
	_, err = version(9)
	requireCommandError(t, err, codes.NotFound, "NOT_FOUND")
	_, err = version(0)
	requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST")

	restore := func(number, expected int32, dryRun bool) (*am.AdminActor, *am.RestorePolicyVersionResponse, error) {
		actor := commandActor("administrator")
		out, err := l.policy.RestorePolicyVersion(t.Context(), &am.RestorePolicyVersionRequest{Actor: actor, GroupId: group, Version: number, ExpectedVersion: expected, DryRun: dryRun})
		return actor, out, err
	}
	before := l.snapshot()
	actor, out, err := restore(1, 3, true)
	require.NoError(t, err)
	require.True(t, proto.Equal(&am.RestorePolicyVersionResponse{Version: 3, Impact: &am.PolicyImpact{Groups: 2, Machines: 2}}, out), out)
	require.Empty(t, l.treeAudits(actor))
	actor, _, err = restore(1, 2, false)
	requireCommandError(t, err, codes.FailedPrecondition, "POLICY_VERSION_CONFLICT")
	l.requireAudit(actor, "agent_policy.restore", group, "POLICY_VERSION_CONFLICT", "")
	_, _, err = restore(9, 3, false)
	requireCommandError(t, err, codes.NotFound, "NOT_FOUND")
	_, _, err = restore(0, 3, false)
	requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST")
	require.Equal(t, before, l.snapshot())

	actor, out, err = restore(2, 3, false)
	require.NoError(t, err)
	require.EqualValues(t, 4, out.GetVersion())
	l.requireAudit(actor, "agent_policy.restore", group, "", `{"version_before":3,"version_after":4,"restored_from":2,
		"before":{"value":{"mode":"off"},"locked":false},"after":{"value":{"mode":"full","days":[7],"time":"02:00"},"locked":true},"groups":2,"machines":2}`)
	require.True(t, l.get(group).GetScanSchedule().GetLocked(), "quay về gồm cả trạng thái khoá")
	latest := l.history(group)[0]
	require.Equal(t, []any{"restore", int32(2)}, []any{latest.GetOrigin(), latest.GetRestoredFrom()})
	l.requireSoundTree()

	// Quay về bản có nội dung đang dùng thì không có gì để lưu.
	actor, out, err = restore(2, 4, false)
	require.NoError(t, err)
	require.EqualValues(t, 4, out.GetVersion())
	require.Empty(t, l.treeAudits(actor))

	// Nhóm đã khoá nằm ngoài phạm vi người xem thì lịch sử không lộ tên.
	l.save(group, 4, nil, false)
	l.save(child, 0, weekdayScan(), false)
	l.save(group, 5, nil, true)
	hidden, err := l.policy.ListPolicyVersions(t.Context(), &am.ListPolicyVersionsRequest{Actor: commandActor("read_only", child), GroupId: child, Limit: 1})
	require.NoError(t, err)
	require.True(t, hidden.GetHasMore())
	require.True(t, proto.Equal(&am.GroupRef{OutsideScope: true}, hidden.GetItems()[0].GetCause()), hidden.GetItems()[0])
}

// TestPolicyHistoryRetention: phiên bản quá 365 ngày bị xoá, trừ bản hiện hành của nhóm chưa xoá (Đ18).
// Số phiên bản vẫn tăng tiếp sau khi lịch sử bị xoá.
func TestPolicyHistoryRetention(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	kept, gone := l.group("Kế toán", ""), l.group("Kho cũ", "")
	for version, value := range []*am.ScanSchedule{weekdayScan(), sundayScan(), noScan()} {
		l.save(kept, int32(version), value, false) // #nosec G115 -- Ba phần tử.
	}
	l.save(gone, 0, weekdayScan(), false)
	require.NoError(t, l.remove(commandActor("administrator"), gone, 1))
	left := func(group string) int {
		return l.count(`SELECT count(*) FROM agent_group_policy WHERE group_id = $1`, group)
	}

	l.exec(`UPDATE agent_group_policy SET created_at = now() - interval '364 days'`)
	require.NoError(t, agentmanagement.PurgePolicyHistory(t.Context(), l.runtime))
	require.Equal(t, []int{3, 2}, []int{left(kept), left(gone)})
	l.exec(`UPDATE agent_group_policy SET created_at = now() - interval '366 days'`)
	l.exec(`INSERT INTO agent_group_policy (group_id, version, origin, created_at, created_by, created_by_name)
	        SELECT $1, n, 'save', now() - interval '400 days', gen_random_uuid(), 'lan' FROM generate_series(100, 1300) n`, gone) // Quá hai lô 500 dòng.
	require.NoError(t, agentmanagement.PurgePolicyHistory(t.Context(), l.runtime))
	require.Equal(t, []int{1, 0}, []int{left(kept), left(gone)}, "chỉ bản hiện hành của nhóm đang dùng còn lại")

	current, err := l.policy.GetPolicyVersion(t.Context(), &am.GetPolicyVersionRequest{Actor: commandActor("read_only"), GroupId: kept, Version: 3})
	require.NoError(t, err)
	requireSchedule(t, noScan(), current.GetScanSchedule().GetValue())
	require.Nil(t, current.GetPreviousScanSchedule(), "bản trước đã xoá theo hạn")
	_, err = l.policy.RestorePolicyVersion(t.Context(), &am.RestorePolicyVersionRequest{Actor: commandActor("administrator"), GroupId: kept, Version: 1, ExpectedVersion: 3})
	requireCommandError(t, err, codes.NotFound, "NOT_FOUND")
	require.EqualValues(t, 4, l.save(kept, 3, weekdayScan(), false).GetVersion())
	l.requireSoundTree()
}

// TestRandomTreeEditsAgreeWithSQL: nhiều luồng ở hai tiến trình cùng tạo, xoá, dời, lưu, khoá và quay về
// trên một cây, với cả ba mục policy. Câu SQL viết độc lập tính lại toàn bộ policy đích phải ra đúng các dòng đã lưu, và
// không thao tác nào gặp lỗi ngoài các lý do từ chối đã định (LLD 9.3 mục 29, LLD 9.4 mục 13).
//
// Phép chọn là ngẫu nhiên, nên một vòng có thể không lần nào quay về được, hoặc kết thúc khi nhóm gốc đang khoá và cả
// cây chỉ còn danh sách của nó. Bài chạy thêm vòng tới khi mọi thao tác đã thành công và có nhóm được cộng dồn ở một
// lần so với SQL; hết maxRounds vòng mà vẫn thiếu thì mới là lỗi.
func TestRandomTreeEditsAgreeWithSQL(t *testing.T) {
	t.Parallel()
	const workers, edits, maxRounds = 8, 60, 10
	kinds := []string{"tạo", "xoá", "dời", "lưu", "khoá", "quay về"}
	l := startGroupTreeLab(t)
	processes := []treeClient{l.treeClient, l.process()}
	var (
		mu        sync.Mutex
		succeeded = map[string]int{}
		failures  []error
	)
	generators := make([]*rand.Rand, workers) // Mỗi luồng một bộ sinh, dùng tiếp qua các vòng để vòng sau không lặp lại vòng trước.
	for worker := range generators {
		generators[worker] = rand.New(rand.NewPCG(uint64(worker), 14)) // #nosec G115 G404 -- Hạt giống cố định; thứ tự xen kẽ vẫn khác nhau mỗi lần.
	}
	merged := 0   // Số danh sách được cộng dồn, cộng qua các lần so với SQL.
	unlocked := 0 // Số lần chính bài thử lưu nhóm gốc ở đầu vòng thêm; mỗi lần là một phiên bản.
	covered := func() bool {
		return merged > 0 && !slices.ContainsFunc(kinds, func(name string) bool { return succeeded[name] == 0 })
	}
	for round := 0; round < maxRounds && !covered(); round++ {
		if round > 0 {
			// Phép chọn ngẫu nhiên hiếm khi trúng nhóm gốc, nên khoá ở đó có thể còn mãi. Mở khoá để các nhóm dưới lại có
			// danh sách riêng; giá trị đổi theo vòng để lần lưu nào cũng ra phiên bản mới.
			l.saveLists(contract.RootGroupID, listOf(fmt.Sprintf(`C:\vong%d\`, round)), listOf(fmt.Sprintf(`C:\vong%d.exe`, round)))
			unlocked++
		}
		var running sync.WaitGroup
		for worker, rnd := range generators {
			client := processes[worker%len(processes)]
			running.Go(func() {
				for range edits {
					name, err := randomTreeEdit(t, client, rnd)
					mu.Lock()
					switch reason := rpcerr.Reason(err); {
					case err == nil:
						succeeded[name]++
					case status.Code(err) == codes.FailedPrecondition, status.Code(err) == codes.AlreadyExists, reason == "NOT_FOUND":
						// Người khác vừa đổi trước, hoặc phép chọn ngẫu nhiên không hợp lệ.
					default:
						failures = append(failures, fmt.Errorf("%s: %w", name, err))
					}
					mu.Unlock()
				}
			})
		}
		running.Wait() // Mọi luồng đã dừng, nên từ đây tới vòng sau đọc succeeded và failures không cần khoá.
		require.NoError(t, errors.Join(failures...))
		l.requireSoundTree()
		// Nhóm có mục riêng mà policy đích nhiều mục hơn thì chắc chắn có nhóm cha góp thêm.
		merged += l.count(`SELECT count(*) FROM agent_group_list_target t JOIN agent_group g USING (group_id)
			JOIN agent_group_policy_list p ON p.group_id = g.group_id AND p.version = g.list_version AND p.section = t.section
			WHERE p.entries <> '[]' AND t.entries > jsonb_array_length(p.entries)`)
	}
	for _, name := range kinds {
		require.Positive(t, succeeded[name], "bài thử không chạm tới thao tác %s: %v", name, succeeded)
	}
	require.Positive(t, merged, "bài thử phải có nhóm được cộng dồn")
	require.Equal(t, l.count(`SELECT count(*) FROM agent_group_policy WHERE origin IN ('parent_lock', 'group_move')`),
		l.count(`SELECT count(*) FROM audit_events WHERE action = 'agent_policy.clear'`), "mỗi nhóm mất giá trị một dòng kiểm toán")
	require.Equal(t, succeeded["lưu"]+succeeded["khoá"]+succeeded["quay về"]+unlocked,
		l.count(`SELECT count(*) FROM agent_group_policy WHERE origin IN ('save', 'restore')`), "mỗi lần lưu có đổi là một phiên bản")
	require.Equal(t, 2*l.count(`SELECT count(*) FROM agent_group_policy`), l.count(`SELECT count(*) FROM agent_group_policy_list`), "mỗi phiên bản có đủ hai danh sách")
	require.Zero(t, l.count(`SELECT count(*) FROM agent_group WHERE policy_version <> list_version`))
	require.Zero(t, l.count(`SELECT count(*) FROM agent_group_list_target t JOIN agent_group g USING (group_id)
		JOIN agent_group_policy_list p ON p.group_id = g.group_id AND p.version = g.list_version AND p.section = t.section
		WHERE t.locked_by <> t.group_id AND (p.entries <> '[]' OR p.locked)`), "dưới khoá không còn danh sách riêng nào")
}

// randomTreeEdit đọc cây rồi làm một thao tác ngẫu nhiên như một Administrator: xem trước, xác nhận đúng
// danh sách vừa thấy, rồi làm thật. Trả tên thao tác và lỗi; lần lưu không đổi nội dung mang tên "không
// đổi".
func randomTreeEdit(t *testing.T, client treeClient, rnd *rand.Rand) (string, error) {
	actor := commandActor("administrator")
	tree, err := client.policy.GetGroupTree(t.Context(), &am.GetGroupTreeRequest{Actor: actor})
	if err != nil {
		return "đọc cây", err
	}
	pick := func() *am.AgentGroup { return tree.GetGroups()[rnd.IntN(len(tree.GetGroups()))].GetGroup() }
	at := pick()
	kind := rnd.IntN(10)
	if len(tree.GetGroups()) < 15 {
		kind = 0
	}
	switch {
	case kind < 2:
		_, err := client.admin.CreateAgentGroup(t.Context(), &am.CreateAgentGroupRequest{Actor: actor, Name: uuid.NewString(), ParentId: at.GetGroupId()})
		return "tạo", err
	case kind < 3:
		_, err := client.policy.DeleteAgentGroup(t.Context(), &am.DeleteAgentGroupRequest{Actor: actor, GroupId: at.GetGroupId(), ExpectedRevision: at.GetRevision()})
		return "xoá", err
	case kind < 6:
		req := &am.MoveAgentGroupRequest{Actor: actor, GroupId: at.GetGroupId(), NewParentId: pick().GetGroupId(), ExpectedRevision: at.GetRevision(), DryRun: true}
		preview, err := client.policy.MoveAgentGroup(t.Context(), req)
		if err != nil {
			return "dời", err
		}
		req.DryRun, req.ConfirmedLosses = false, preview.GetImpact().GetLossesDigest()
		_, err = client.policy.MoveAgentGroup(t.Context(), req)
		return "dời", err
	}
	current, err := client.policy.GetGroupPolicy(t.Context(), &am.GetGroupPolicyRequest{Actor: actor, GroupId: at.GetGroupId()})
	if err != nil {
		return "đọc policy", err
	}
	named := func(name string, version int32, err error) (string, error) {
		if err == nil && version == current.GetVersion() {
			return "không đổi", nil
		}
		return name, err
	}
	if kind < 7 && current.GetVersion() > 0 {
		req := &am.RestorePolicyVersionRequest{Actor: actor, GroupId: at.GetGroupId(), ExpectedVersion: current.GetVersion(), Version: 1 + rnd.Int32N(current.GetVersion()), DryRun: true}
		preview, err := client.policy.RestorePolicyVersion(t.Context(), req)
		if err != nil {
			return "quay về", err
		}
		req.DryRun, req.ConfirmedLosses = false, preview.GetImpact().GetLossesDigest()
		out, err := client.policy.RestorePolicyVersion(t.Context(), req)
		return named("quay về", out.GetVersion(), err)
	}
	name, locked := "lưu", kind == 9
	if locked {
		name = "khoá"
	}
	req := &am.SaveGroupPolicyRequest{Actor: actor, GroupId: at.GetGroupId(), ExpectedVersion: current.GetVersion(), DryRun: true}
	switch rnd.IntN(3) { // Mỗi lần một mục; hai mục kia vắng nên phải giữ nguyên.
	case 0:
		value := []*am.ScanSchedule{nil, noScan(), weekdayScan(), sundayScan()}[rnd.IntN(4)]
		req.ScanSchedule = &am.ScanScheduleSetting{Value: value, Locked: locked}
	case 1:
		req.ScanExclusions = randomList(rnd, `\`, locked)
	default:
		req.AppBlocks = randomList(rnd, `.exe`, locked)
	}
	preview, err := client.policy.SaveGroupPolicy(t.Context(), req)
	if err != nil {
		return name, err
	}
	req.DryRun, req.ConfirmedLosses = false, preview.GetImpact().GetLossesDigest()
	out, err := client.policy.SaveGroupPolicy(t.Context(), req)
	return named(name, out.GetVersion(), err)
}

// randomList dựng 0–4 mục từ ít giá trị, để các nhóm trùng nhau nhiều, kể cả chỉ khác hoa thường. suffix là "\" cho thư mục.
func randomList(rnd *rand.Rand, suffix string, locked bool) *am.PolicyListSetting {
	var values []string
	for _, i := range rnd.Perm(8)[:rnd.IntN(5)] {
		values = append(values, fmt.Sprintf(`C:\%c%d%s`, "kK"[rnd.IntN(2)], i, suffix))
	}
	out := listOf(values...)
	out.Locked = locked
	return out
}
