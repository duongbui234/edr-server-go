package integration

import (
	"context"
	"encoding/json"
	"errors"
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
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// Loại trừ quét và chặn ứng dụng của nhóm (ticket 27, 28; LLD 9.4 mục 4, 13), trên dịch vụ thật và PostgreSQL thật.

// psexecHash là mã băm của chương trình bị cấm trong ví dụ ở LLD 9.4 mục 2.
const psexecHash = "5e884898da28047151d0e56f8dc6292773603d0d6aabbd62a11ef721d1542d88"

// effectiveOf viết danh sách có hiệu lực thành "giá trị @ nhóm nguồn", "?" khi nguồn ngoài phạm vi người xem.
func effectiveOf(list *am.EffectiveList) []string {
	out := []string{}
	for _, item := range list.GetEntries() {
		source := item.GetSource().GetName()
		if item.GetSource().GetOutsideScope() {
			source = "?"
		}
		out = append(out, item.GetEntry().GetValue()+" @ "+source)
	}
	return out
}

// errorMetadata đọc một khoá JSON trong ErrorInfo.metadata của err.
func errorMetadata[T any](t *testing.T, err error, key string) T {
	t.Helper()
	info, ok := status.Convert(err).Details()[0].(*errdetails.ErrorInfo)
	require.True(t, ok)
	var out T
	require.NoError(t, json.Unmarshal([]byte(info.GetMetadata()[key]), &out))
	return out
}

// TestGroupListsAddUp: ví dụ ở LLD 9.4 mục 2. Mục của nhóm gốc cộng với mục của Kế toán, có nguồn và ghi chú; người chỉ
// thấy nhóm con vẫn thấy mục mà không thấy tên nhóm và ghi chú; mỗi lần lưu có đủ bằng chứng kiểm toán.
func TestGroupListsAddUp(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	ids := l.chain("Kế toán", "Kế toán kho")
	group, child := ids[0], ids[1]
	l.save(group, 0, weekdayScan(), false)
	l.machines(group, 38, machineIn{opened: time.Hour, report: "applied"})

	out := l.saveLists(rootGroup, nil, listOf(psexecHash))
	require.Equal(t, []uint32{3, 38, 38}, []uint32{out.GetImpact().GetGroups(), out.GetImpact().GetMachines(), out.GetImpact().GetUnsupportedMachines()})
	req := &am.SaveGroupPolicyRequest{Actor: commandActor("administrator"), GroupId: group, ExpectedVersion: 1, ScanExclusions: &am.PolicyListSetting{Entries: []*am.PolicyEntry{
		{Kind: "folder", Value: "  d:/SaoLuu/ ", Note: " sao lưu đêm làm máy chậm "}}}}
	saved, err := l.confirm(req)
	require.NoError(t, err)
	require.EqualValues(t, 2, saved.GetVersion(), "ba mục đi chung một số phiên bản")
	l.requireAudit(req.GetActor(), "agent_policy.save", group, "", `{"version_before":1,"version_after":2,
		"before":{"value":{"mode":"quick","days":[1,2,3,4,5],"time":"12:30"},"locked":false},"after":{"value":{"mode":"quick","days":[1,2,3,4,5],"time":"12:30"},"locked":false},
		"lists":[{"section":"scan_exclusions","added":1,"removed":0,"added_values":["D:\\SaoLuu"],"locked_before":false,"locked_after":false}],
		"groups":2,"machines":38}`)
	l.requireSoundTree()

	normalized := &am.PolicyListSetting{Entries: []*am.PolicyEntry{{Kind: "folder", Value: `D:\SaoLuu`, Note: "sao lưu đêm làm máy chậm"}}}
	l.requireOwn(group, normalized, nil)
	requireSchedule(t, weekdayScan(), l.get(group).GetScanSchedule().GetValue()) // Vắng mục nào là giữ nguyên mục đó.
	below := l.get(child)
	l.requireOwn(child, nil, nil)
	require.Equal(t, []string{`D:\SaoLuu @ Kế toán`}, effectiveOf(below.GetEffectiveExclusions()))
	require.Equal(t, []string{psexecHash + " @ Toàn tổ chức"}, effectiveOf(below.GetEffectiveBlocks()))
	require.Equal(t, "sao lưu đêm làm máy chậm", below.GetEffectiveExclusions().GetEntries()[0].GetEntry().GetNote())
	require.False(t, below.GetListsOverLimit())

	hidden, err := l.policy.GetGroupPolicy(t.Context(), &am.GetGroupPolicyRequest{Actor: commandActor("soc_analyst", child), GroupId: child})
	require.NoError(t, err)
	require.Equal(t, []string{`D:\SaoLuu @ ?`}, effectiveOf(hidden.GetEffectiveExclusions()))
	for _, list := range []*am.EffectiveList{hidden.GetEffectiveExclusions(), hidden.GetEffectiveBlocks()} {
		require.Empty(t, list.GetEntries()[0].GetEntry().GetNote(), "ghi chú của nhóm ngoài phạm vi")
		require.True(t, proto.Equal(&am.GroupRef{OutsideScope: true}, list.GetEntries()[0].GetSource()))
	}
	nodes, _ := l.tree(commandActor("read_only"))
	require.Equal(t, []bool{true, true, false}, []bool{nodes[rootGroup].GetHasOwnPolicy(), nodes[group].GetHasOwnPolicy(), nodes[child].GetHasOwnPolicy()})

	// Hai nhóm thêm cùng một thư mục thì đếm một lần, giữ mục của nhóm gần gốc hơn.
	l.saveLists(child, listOf(`d:\SAOLUU\`, `C:\KeToan\`), listOf(`C:\Tạm\a.exe`))
	below = l.get(child)
	require.Equal(t, []string{`C:\KeToan @ Kế toán kho`, `D:\SaoLuu @ Kế toán`}, effectiveOf(below.GetEffectiveExclusions()))
	require.Equal(t, []string{`C:\Tạm\a.exe @ Kế toán kho`, psexecHash + " @ Toàn tổ chức"}, effectiveOf(below.GetEffectiveBlocks()))
	l.requireSoundTree()

	// Sửa ghi chú là một phiên bản mới, nhưng Agent không phải nhận lại gì.
	normalized.Entries[0].Note = "khác"
	noted := l.saveLists(group, normalized, nil)
	require.Equal(t, []any{int32(3), uint32(0)}, []any{noted.GetVersion(), noted.GetImpact().GetGroups()})
	require.EqualValues(t, 3, l.saveLists(group, normalized, nil).GetVersion(), "không đổi gì thì không có phiên bản mới")
	l.requireSoundTree()
}

// TestGroupListAuditStaysSmall: bản ghi kiểm toán kể tối đa 100 giá trị mỗi loại; nội dung đủ nằm ở lịch sử (LLD 9.4 mục 9).
func TestGroupListAuditStaysSmall(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	l.saveLists(rootGroup, folders(`C:\a`, 150), nil)
	req := &am.SaveGroupPolicyRequest{Actor: commandActor("administrator"), GroupId: rootGroup, ExpectedVersion: 1, ScanExclusions: lockList(folders(`C:\b`, 120))}
	_, err := l.confirm(req)
	require.NoError(t, err)
	var details struct {
		Lists []struct {
			Section        string
			Added, Removed int
			AddedValues    []string `json:"added_values"`
			RemovedValues  []string `json:"removed_values"`
			LockedBefore   bool     `json:"locked_before"`
			LockedAfter    bool     `json:"locked_after"`
		}
	}
	require.NoError(t, json.Unmarshal([]byte(l.treeAudits(req.GetActor())[0].Details), &details))
	got := details.Lists[0]
	require.Equal(t, []any{"scan_exclusions", 120, 150, 100, 100, false, true}, []any{got.Section, got.Added, got.Removed, len(got.AddedValues), len(got.RemovedValues), got.LockedBefore, got.LockedAfter})
	require.Equal(t, `C:\b\0000`, got.AddedValues[0])
}

// TestGroupListsRefuseBadEntries: một mục sai thì từ chối cả lần lưu, chỉ đúng dòng của cả hai danh sách, và không gì đổi
// (ticket 27, 28; LLD 9.4 mục 3.1).
func TestGroupListsRefuseBadEntries(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	l.saveLists(rootGroup, listOf(`D:\SaoLuu\`), listOf(psexecHash))
	before := l.snapshot()
	exclusions, blocks := listOf(`C:\`, `D:\ok\`, `C:\*\`, `SaoLuu\`), listOf(`psexec.exe`, `C:\Windows\System32\lsass.exe`)
	exclusions.Entries = append(exclusions.Entries, &am.PolicyEntry{Kind: "folder", Value: `D:\khac`})
	for _, dryRun := range []bool{true, false} {
		req := &am.SaveGroupPolicyRequest{Actor: commandActor("administrator"), GroupId: rootGroup, ExpectedVersion: 1, ScanExclusions: exclusions, AppBlocks: blocks, DryRun: dryRun}
		_, err := l.policy.SaveGroupPolicy(t.Context(), req)
		requireCommandError(t, err, codes.InvalidArgument, "POLICY_ENTRY_INVALID")
		require.Equal(t, []contract.PolicyEntryError{
			{Section: "scan_exclusions", Index: 0, Reason: "drive_root"}, {Section: "scan_exclusions", Index: 2, Reason: "wildcard"},
			{Section: "scan_exclusions", Index: 3, Reason: "not_absolute"}, {Section: "scan_exclusions", Index: 4, Reason: "note_required"},
			{Section: "app_blocks", Index: 0, Reason: "not_absolute"}, {Section: "app_blocks", Index: 1, Reason: "protected_file"},
		}, errorMetadata[[]contract.PolicyEntryError](t, err, contract.PolicyErrorEntries))
	}
	// Sai vai trò thì không được biết danh sách sai ở đâu.
	_, err := l.policy.SaveGroupPolicy(t.Context(), &am.SaveGroupPolicyRequest{Actor: commandActor("soc_analyst"), GroupId: rootGroup, ExpectedVersion: 1, ScanExclusions: exclusions})
	requireCommandError(t, err, codes.PermissionDenied, "FORBIDDEN")
	require.Equal(t, before, l.snapshot())
}

// TestGroupListsNeedAudit: kiểm toán không ghi được thì không lưu danh sách nào (LLD 9.4 mục 11).
func TestGroupListsNeedAudit(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	before, restore := l.snapshot(), l.blockAudit()
	_, err := l.tryLists(rootGroup, listOf(`D:\a\`), listOf(psexecHash))
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.Equal(t, before, l.snapshot())
	restore()
	l.saveLists(rootGroup, listOf(`D:\a\`), listOf(psexecHash))
	l.requireSoundTree()
}

// TestGroupListLimit: trần 500 mục tính chung hai danh sách, xét mọi nhóm kể cả nhóm chưa có Máy, cho cả lưu lẫn dời; cả
// cây tối đa 10.000 mục riêng. Bị từ chối thì không gì đổi (Đ2; LLD 9.4 mục 4.2).
func TestGroupListLimit(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	ids := l.chain("Kế toán", "Kế toán kho")
	group, child, other := ids[0], ids[1], l.group("Nhân sự", "")
	l.saveLists(group, folders(`C:\a`, 200), listOf(`C:\a.exe`))
	l.saveLists(child, folders(`C:\b`, 100), nil)
	refuse := func(err error, want ...contract.PolicyOverGroup) {
		t.Helper()
		requireCommandError(t, err, codes.FailedPrecondition, "POLICY_TOO_MANY_ENTRIES")
		require.Equal(t, append([]contract.PolicyOverGroup{}, want...), errorMetadata[[]contract.PolicyOverGroup](t, err, contract.PolicyErrorGroups))
	}

	before := l.snapshot()
	req := &am.SaveGroupPolicyRequest{Actor: commandActor("administrator"), GroupId: rootGroup, AppBlocks: listOf()}
	for i := range 200 {
		req.AppBlocks.Entries = append(req.AppBlocks.Entries, listOf(fmt.Sprintf(`C:\chan\%d.exe`, i)).GetEntries()...)
	}
	over := contract.PolicyOverGroup{GroupID: child, Name: "Kế toán kho", Entries: 501} // 200 + 1 của Kế toán, 100 của chính nó, 200 của gốc.
	req.DryRun = true
	_, err := l.policy.SaveGroupPolicy(t.Context(), req)
	refuse(err, over)
	require.Empty(t, l.treeAudits(req.GetActor()))
	req.DryRun = false
	_, err = l.policy.SaveGroupPolicy(t.Context(), req)
	refuse(err, over)
	l.requireAudit(req.GetActor(), "agent_policy.save", rootGroup, "POLICY_TOO_MANY_ENTRIES", "")
	require.Equal(t, before, l.snapshot())
	req.AppBlocks.Entries = req.AppBlocks.Entries[1:]
	_, err = l.confirm(req)
	require.NoError(t, err, "đúng 500 mục")
	l.requireSoundTree()

	// Dời: Nhân sự một mình thì đủ chỗ, dưới Kế toán kho thì không.
	l.saveLists(other, listOf(`C:\nhansu\`), nil)
	before = l.snapshot()
	move := &am.MoveAgentGroupRequest{Actor: commandActor("administrator"), GroupId: other, NewParentId: child, ExpectedRevision: 1}
	for _, dryRun := range []bool{true, false} {
		move.DryRun = dryRun
		_, err = l.policy.MoveAgentGroup(t.Context(), move)
		refuse(err, contract.PolicyOverGroup{GroupID: other, Name: "Nhân sự", Entries: 501})
	}
	l.requireAudit(move.GetActor(), "agent_group.move", other, "POLICY_TOO_MANY_ENTRIES", "")
	require.Equal(t, before, l.snapshot())
	move.NewParentId = group
	_, err = l.policy.MoveAgentGroup(t.Context(), move)
	require.NoError(t, err)
	l.requireSoundTree()

	// Cả cây: đã có 501 mục riêng. Ghi thẳng cho 38 nhóm rời nhau tới gần 10.000, rồi lưu qua dịch vụ cho vừa đủ và quá một.
	l.exec(`WITH new AS (INSERT INTO agent_group (group_id, name, parent_id, policy_version, list_version)
	                     SELECT gen_random_uuid(), 'rời ' || n, $1, 1, 1 FROM generate_series(1, 38) n RETURNING group_id, name)
	        INSERT INTO agent_group_policy_list (group_id, version, section, entries)
	        SELECT group_id, 1, 'scan_exclusions', (SELECT jsonb_agg(jsonb_build_object('kind', 'folder', 'value', 'E:\' || name || '\' || i, 'note', 'x'))
	                                                FROM generate_series(1, CASE WHEN name = 'rời 38' THEN 1 ELSE 250 END) i) FROM new`, rootGroup)
	own := l.count(`SELECT sum(jsonb_array_length(entries)) FROM agent_group g JOIN agent_group_policy_list p ON p.group_id = g.group_id AND p.version = g.list_version`)
	require.Equal(t, 9752, own) // 250 × 37 + 1 + 501.
	require.NoError(t, agentmanagement.RepairGroupTree(t.Context(), l.runtime, l.recorder(), 0))
	free := l.group("trống", "")
	l.saveLists(free, folders(`F:\a`, 10_000-own), nil)
	before = l.snapshot()
	_, err = l.tryLists(free, folders(`F:\a`, 10_000-own+1), nil)
	refuse(err) // Không nhóm nào vượt 500.
	require.Equal(t, before, l.snapshot())
	l.saveLists(free, folders(`F:\a`, 10_000-own-1), nil)
	l.requireSoundTree()
}

// TestGroupListContentLimit: 490 đường dẫn dài ở nhóm gốc và 999 nhóm con mỗi nhóm thêm 9 mục thì mọi trần đếm đều đạt mà
// phải ghi 1.000 nội dung 500 KiB. Bị từ chối trong hạn 5 giây của API Gateway, không gì đổi (LLD 9.4 mục 4.2).
func TestGroupListContentLimit(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	l.exec(`WITH new AS (INSERT INTO agent_group (group_id, name, parent_id, policy_version, list_version)
	                     SELECT gen_random_uuid(), 'nhóm ' || n, $1, 1, 1 FROM generate_series(1, $2::integer) n RETURNING group_id, name)
	        INSERT INTO agent_group_policy_list (group_id, version, section, entries)
	        SELECT group_id, 1, 'scan_exclusions', (SELECT jsonb_agg(jsonb_build_object('kind', 'folder', 'value', 'E:\' || name || '\' || i, 'note', 'x')) FROM generate_series(1, 9) i) FROM new`,
		rootGroup, contract.MaxLiveGroups-1)
	require.NoError(t, agentmanagement.RepairGroupTree(t.Context(), l.runtime, l.recorder(), 0))
	l.requireSoundTree()
	before := l.snapshot()

	long := listOf()
	for i := range 490 {
		long.Entries = append(long.Entries, &am.PolicyEntry{Kind: "file", Value: fmt.Sprintf(`C:\%03d`, i) + strings.Repeat("a", 1018), Note: "x"})
	}
	save := func(req *am.SaveGroupPolicyRequest) error {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		req.Actor, req.GroupId = commandActor("administrator"), rootGroup
		_, err := l.policy.SaveGroupPolicy(ctx, req)
		return err
	}
	requireCommandError(t, save(&am.SaveGroupPolicyRequest{ScanExclusions: long}), codes.FailedPrecondition, "POLICY_TOO_LARGE")
	require.Equal(t, before, l.snapshot())

	// Cùng danh sách ở mục chặn thì mọi nhóm dùng chung một nội dung, nên lưu được.
	require.NoError(t, save(&am.SaveGroupPolicyRequest{AppBlocks: long}))
	require.Equal(t, contract.MaxLiveGroups, l.count(`SELECT count(*) FROM agent_group_list_target WHERE section = 'app_blocks' AND entries = 490`))
	require.Equal(t, 1, l.count(`SELECT count(DISTINCT digest) FROM agent_group_list_target WHERE section = 'app_blocks'`))
}

// TestLockedListsAreLostAndNotReturned: khoá một danh sách ở nhóm cha thì các nhóm bên dưới mất danh sách đó trong cùng
// giao dịch, sau khi xác nhận; lịch sử còn, và mở khoá không tự trả lại (Q16; LLD 9.4 mục 13).
func TestLockedListsAreLostAndNotReturned(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	first, second := l.group("Kế toán", ""), l.group("Nhân sự", "")
	l.saveLists(rootGroup, nil, listOf(psexecHash))
	l.saveLists(first, nil, listOf(`C:\a.exe`, `C:\b.exe`))
	l.saveLists(second, nil, lockList(listOf(`C:\c.exe`)))

	req := &am.SaveGroupPolicyRequest{Actor: commandActor("administrator"), GroupId: rootGroup, ExpectedVersion: 1, AppBlocks: lockList(listOf(psexecHash)), DryRun: true}
	preview, err := l.policy.SaveGroupPolicy(t.Context(), req)
	require.NoError(t, err)
	losses := map[string]*am.PolicyLoss{}
	for _, loss := range preview.GetImpact().GetLosses() {
		losses[loss.GetName()] = loss
	}
	require.Len(t, losses, 2)
	require.True(t, proto.Equal(&am.PolicyLoss{GroupId: first, Name: "Kế toán", Lists: []*am.PolicyListLoss{{Section: "app_blocks", Entries: 2}}}, losses["Kế toán"]), losses)
	require.True(t, proto.Equal(&am.PolicyLoss{GroupId: second, Name: "Nhân sự", Lists: []*am.PolicyListLoss{{Section: "app_blocks", Entries: 1, Locked: true}}}, losses["Nhân sự"]), losses)

	// Có người đổi một ghi chú sau lúc xem trước: số mục vẫn vậy mà nội dung sẽ mất đã khác, nên phải hỏi lại.
	changed := listOf(`C:\a.exe`, `C:\b.exe`)
	changed.Entries[0].Note = "khác"
	l.saveLists(first, nil, changed)
	before := l.snapshot()
	req.DryRun, req.ConfirmedLosses = false, preview.GetImpact().GetLossesDigest()
	_, err = l.policy.SaveGroupPolicy(t.Context(), req)
	requireCommandError(t, err, codes.FailedPrecondition, "POLICY_IMPACT_CHANGED")
	require.Equal(t, before, l.snapshot())

	req.Actor = commandActor("administrator")
	_, err = l.confirm(req)
	require.NoError(t, err)
	l.requireSoundTree()
	l.requireOwn(first, nil, nil)
	l.requireOwn(second, nil, nil)
	for _, audit := range l.treeAudits(req.GetActor()) {
		if audit.ObjectID == second {
			require.Equal(t, "agent_policy.clear", audit.Action)
			require.JSONEq(t, `{"lost_lists":[{"section":"app_blocks","entries":1,"locked":true}],"locked_by":"`+rootGroup+`"}`, audit.Details)
		}
	}
	require.Len(t, l.treeAudits(req.GetActor()), 3)
	kept, err := l.policy.GetPolicyVersion(t.Context(), &am.GetPolicyVersionRequest{Actor: commandActor("read_only"), GroupId: first, Version: 2})
	require.NoError(t, err)
	require.True(t, proto.Equal(changed, kept.GetAppBlocks()), "lịch sử còn")
	_, err = l.tryLists(first, nil, listOf(`C:\d.exe`))
	requireCommandError(t, err, codes.FailedPrecondition, "POLICY_SECTION_LOCKED")
	l.saveLists(first, listOf(`C:\loaitru\`), nil) // Mục kia không bị khoá.

	l.saveLists(rootGroup, nil, listOf(psexecHash))
	l.requireOwn(first, listOf(`C:\loaitru\`), nil)
	l.requireOwn(second, nil, nil)
	l.saveLists(first, nil, listOf(`C:\d.exe`))
	l.requireSoundTree()
}

// TestLockTakesOnlyItsOwnSection: khoá riêng từng mục trong ba mục khi nhóm con có đủ cả ba thì chỉ mất đúng mục đó; dời
// nhóm làm mất hai mục vì hai nhóm khoá khác nhau thì nguyên nhân là nhóm gần gốc hơn (LLD 9.4 mục 4.2, 13).
func TestLockTakesOnlyItsOwnSection(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	exclusions, blocks := listOf(`C:\a\`, psexecHash), lockList(listOf(`C:\a.exe`))
	fill := func(name, parent string) string {
		t.Helper()
		id := l.group(name, parent)
		_, err := l.confirm(&am.SaveGroupPolicyRequest{Actor: commandActor("administrator"), GroupId: id,
			ScanSchedule: &am.ScanScheduleSetting{Value: weekdayScan(), Locked: true}, ScanExclusions: exclusions, AppBlocks: blocks})
		require.NoError(t, err)
		return id
	}
	for name, tc := range map[string]struct {
		lock               *am.SaveGroupPolicyRequest
		schedule           bool // Lịch còn.
		exclusions, blocks *am.PolicyListSetting
	}{
		"lịch quét":     {&am.SaveGroupPolicyRequest{ScanSchedule: &am.ScanScheduleSetting{Locked: true}}, false, exclusions, blocks},
		"loại trừ quét": {&am.SaveGroupPolicyRequest{ScanExclusions: lockList(listOf())}, true, nil, blocks},
		"chặn ứng dụng": {&am.SaveGroupPolicyRequest{AppBlocks: lockList(listOf())}, true, exclusions, nil},
	} {
		parent := l.group("cha "+name, "")
		child := fill("con "+name, parent)
		tc.lock.Actor, tc.lock.GroupId = commandActor("administrator"), parent
		out, err := l.confirm(tc.lock)
		require.NoError(t, err, name)
		require.Len(t, out.GetImpact().GetLosses(), 1, name)
		loss := out.GetImpact().GetLosses()[0]
		require.Equal(t, tc.schedule, loss.GetScanSchedule() == nil, name)
		require.Len(t, loss.GetLists(), map[bool]int{true: 1, false: 0}[tc.schedule], name)
		l.requireOwn(child, tc.exclusions, tc.blocks)
		require.Equal(t, tc.schedule, l.get(child).GetScanSchedule().GetLocked(), name)
		require.Equal(t, tc.schedule, l.get(child).GetScanSchedule().GetValue() != nil, name)
	}
	l.requireSoundTree()

	top := l.group("khoá chặn", "")
	middle, moved := l.group("khoá lịch", top), fill("bị dời", "")
	l.saveLists(top, nil, lockList(listOf(psexecHash)))
	l.save(middle, 0, sundayScan(), true)
	move := &am.MoveAgentGroupRequest{Actor: commandActor("administrator"), GroupId: moved, NewParentId: middle, ExpectedRevision: 1, DryRun: true}
	preview, err := l.policy.MoveAgentGroup(t.Context(), move)
	require.NoError(t, err)
	move.DryRun, move.ConfirmedLosses = false, preview.GetImpact().GetLossesDigest()
	_, err = l.policy.MoveAgentGroup(t.Context(), move)
	require.NoError(t, err)
	l.requireOwn(moved, exclusions, nil)
	require.False(t, l.get(moved).GetScanSchedule().GetLocked())
	latest := l.history(moved)[0]
	require.Equal(t, []string{"group_move", "khoá chặn"}, []string{latest.GetOrigin(), latest.GetCause().GetName()})
	l.requireSoundTree()
}

// TestGroupListHistory: lịch sử có hai danh sách của phiên bản và của bản trước; quay về một phiên bản đổi cả ba mục; xoá
// nhóm thì không để lại danh sách nào có hiệu lực.
func TestGroupListHistory(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	group := l.group("Kế toán", "")
	l.saveLists(group, listOf(`C:\a\`), listOf(psexecHash))
	l.saveLists(group, lockList(listOf(`C:\a\`, `C:\b\`)), listOf())
	version := func(number int32) *am.GetPolicyVersionResponse {
		t.Helper()
		out, err := l.policy.GetPolicyVersion(t.Context(), &am.GetPolicyVersionRequest{Actor: commandActor("read_only"), GroupId: group, Version: number})
		require.NoError(t, err)
		return out
	}
	second := version(2)
	require.True(t, proto.Equal(lockList(listOf(`C:\a\`, `C:\b\`)), second.GetScanExclusions()))
	require.True(t, proto.Equal(listOf(), second.GetAppBlocks()))
	require.True(t, proto.Equal(listOf(`C:\a\`), second.GetPreviousScanExclusions()))
	require.True(t, proto.Equal(listOf(psexecHash), second.GetPreviousAppBlocks()))
	first := version(1)
	require.NotNil(t, first.GetScanExclusions())
	require.Nil(t, first.GetPreviousScanExclusions(), "không có bản nào trước đó")
	require.Nil(t, first.GetPreviousAppBlocks())

	restore := &am.RestorePolicyVersionRequest{Actor: commandActor("administrator"), GroupId: group, Version: 1, ExpectedVersion: 2}
	out, err := l.policy.RestorePolicyVersion(t.Context(), restore)
	require.NoError(t, err)
	require.EqualValues(t, 3, out.GetVersion())
	l.requireOwn(group, listOf(`C:\a\`), listOf(psexecHash))
	l.requireAudit(restore.GetActor(), "agent_policy.restore", group, "", `{"version_before":2,"version_after":3,"restored_from":1,
		"before":{"value":null,"locked":false},"after":{"value":null,"locked":false},"groups":1,"machines":0,
		"lists":[{"section":"scan_exclusions","added":0,"removed":1,"removed_values":["C:\\b"],"locked_before":true,"locked_after":false},
		         {"section":"app_blocks","added":1,"removed":0,"added_values":["`+psexecHash+`"],"locked_before":false,"locked_after":false}]}`)
	require.Equal(t, l.count(`SELECT 2 * count(*) FROM agent_group_policy`), l.count(`SELECT count(*) FROM agent_group_policy_list`), "mỗi phiên bản đủ hai dòng, kể cả khi trống")
	l.requireSoundTree()

	require.NoError(t, l.remove(commandActor("administrator"), group, 1))
	require.Zero(t, l.count(`SELECT count(*) FROM agent_group_list_target WHERE group_id = $1`, group))
	require.Equal(t, 2, l.count(`SELECT count(*) FROM agent_group g JOIN agent_group_policy_list p ON p.group_id = g.group_id AND p.version = g.list_version
		WHERE g.group_id = $1 AND p.version = 4 AND p.entries = '[]' AND NOT p.locked`, group), "nhóm khôi phục về sau không mang theo danh sách")
	l.requireSoundTree()
}

// TestListPreviewCountsUnsupportedAgents: khi mọi Agent còn bản Đợt 2, xem trước đếm đủ Máy không theo được mục đang đổi,
// không phải Máy không theo được lịch quét. Bỏ hết danh sách thì không có gì để theo (Đ8; LLD 9.4 mục 4.3).
func TestListPreviewCountsUnsupportedAgents(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	group := l.group("Kế toán", "")
	l.machines(group, 5, machineIn{opened: time.Hour, report: "applied"}) // Chỉ khai lịch quét.
	l.machines(group, 2, machineIn{opened: time.Hour, report: "unsupported"})
	l.machines(group, 3, machineIn{})
	modern := l.machines(group, 4, machineIn{opened: time.Hour, report: "applied"})
	l.exec(`INSERT INTO agent_policy (agent_id, section, supported, applied_digest, reported_at)
	        SELECT id, section, true, sha256(''), now() FROM unnest($1::uuid[]) id CROSS JOIN (VALUES ('scan_exclusions'), ('app_blocks')) s(section)`, modern)
	preview := func(req *am.SaveGroupPolicyRequest) []uint32 {
		t.Helper()
		req.Actor, req.GroupId, req.ExpectedVersion, req.DryRun = commandActor("administrator"), group, l.get(group).GetVersion(), true
		out, err := l.policy.SaveGroupPolicy(t.Context(), req)
		require.NoError(t, err)
		return []uint32{out.GetImpact().GetMachines(), out.GetImpact().GetUnsupportedMachines()}
	}
	schedule := &am.ScanScheduleSetting{Value: weekdayScan()}
	require.Equal(t, []uint32{14, 2}, preview(&am.SaveGroupPolicyRequest{ScanSchedule: schedule}))
	require.Equal(t, []uint32{14, 7}, preview(&am.SaveGroupPolicyRequest{AppBlocks: listOf(psexecHash)}))
	require.Equal(t, []uint32{14, 7}, preview(&am.SaveGroupPolicyRequest{ScanSchedule: schedule, ScanExclusions: listOf(`C:\a\`), AppBlocks: listOf(psexecHash)}),
		"một Máy thiếu nhiều mục chỉ đếm một lần")
	l.saveLists(group, nil, listOf(psexecHash))
	require.Equal(t, []uint32{14, 0}, preview(&am.SaveGroupPolicyRequest{AppBlocks: listOf()}))
}

// oldRelease làm đúng các câu ghi của Agent Management Đợt 2, chạy trên lược đồ mới sau khi lùi bản: nó không biết gì về
// hai danh sách.
type oldRelease struct{ *groupTreeLab }

// save lưu "không quét" cho nhóm, như saveVersion của Đợt 2.
func (o oldRelease) save(group string) {
	o.t.Helper()
	o.exec(`WITH saved AS (
	          INSERT INTO agent_group_policy (group_id, version, scan_mode, scan_locked, origin, created_by, created_by_name)
	          SELECT g.group_id, 1 + GREATEST(g.policy_version, (SELECT max(version) FROM agent_group_policy WHERE group_id = g.group_id)), 'off', false, 'save', gen_random_uuid(), 'an'
	          FROM agent_group g WHERE g.group_id = $1 RETURNING group_id, version)
	        UPDATE agent_group g SET policy_version = saved.version FROM saved WHERE g.group_id = saved.group_id`, group)
	o.exec(`UPDATE agent_group_policy_target SET source_group_id = $1 WHERE group_id = $1`, group)
}

// create thêm nhóm dưới parent, chỉ có dòng policy đích của lịch quét. Trả ID.
func (o oldRelease) create(name, parent string) string {
	o.t.Helper()
	id := uuid.NewString()
	o.exec(`INSERT INTO agent_group (group_id, name, parent_id) VALUES ($1, $2, $3)`, id, name, parent)
	o.exec(`INSERT INTO agent_group_policy_target (group_id, section, content, source_group_id, locked_by)
	        SELECT $1, section, content, source_group_id, locked_by FROM agent_group_policy_target WHERE group_id = $2`, id, parent)
	return id
}

// move dời nhóm sang nhóm cha mới. Các nhóm trong bài không đặt lịch nên policy đích của lịch quét không đổi.
func (o oldRelease) move(group, parent string) {
	o.t.Helper()
	o.exec(`UPDATE agent_group SET parent_id = $2, revision = revision + 1 WHERE group_id = $1`, group, parent)
}

// remove xoá nhóm mà để nguyên dòng policy đích của hai danh sách.
func (o oldRelease) remove(group string) {
	o.t.Helper()
	o.exec(`DELETE FROM agent_group_policy_target WHERE group_id = $1`, group)
	o.exec(`UPDATE agent_group SET deleted_at = statement_timestamp() WHERE group_id = $1`, group)
}

// purge xoá mọi phiên bản không phải bản hiện hành, như lượt xoá mỗi giờ khi tất cả đã quá 365 ngày.
func (o oldRelease) purge() {
	o.t.Helper()
	o.exec(`DELETE FROM agent_group_policy WHERE (group_id, version) IN (
	          SELECT p.group_id, p.version FROM agent_group_policy p JOIN agent_group g ON g.group_id = p.group_id
	          WHERE p.version <> g.policy_version OR g.deleted_at IS NOT NULL)`)
}

// TestOldReleaseKeepsLists: Agent Management bản cũ lưu lịch, xoá lịch sử, tạo, dời và xoá nhóm trong lúc lùi bản mà không
// biết hai danh sách. Nâng lại thì danh sách còn nguyên, policy đích được tính lại đúng, lịch sử không báo nhầm mục thêm,
// và quay về phiên bản của bản cũ chỉ đổi lịch (LLD 9.4 mục 4.4).
func TestOldReleaseKeepsLists(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	old := oldRelease{l}
	repair := func() {
		t.Helper()
		require.NoError(t, agentmanagement.RepairGroupTree(t.Context(), l.runtime, l.recorder(), 0))
		l.requireSoundTree()
	}
	group, other := l.group("Kế toán", ""), l.group("Nhân sự", "")
	exclusions, blocks := listOf(`C:\a\`), listOf(psexecHash)
	l.saveLists(group, exclusions, blocks)
	l.saveLists(other, listOf(`C:\nhansu\`), nil)

	// Lưu lịch, trước và sau khi bản mới khởi động.
	old.save(group)
	require.EqualValues(t, 2, l.get(group).GetVersion())
	l.requireOwn(group, exclusions, blocks)
	repair()
	l.requireOwn(group, exclusions, blocks)
	version := func(number int32) *am.GetPolicyVersionResponse {
		t.Helper()
		out, err := l.policy.GetPolicyVersion(t.Context(), &am.GetPolicyVersionRequest{Actor: commandActor("read_only"), GroupId: group, Version: number})
		require.NoError(t, err)
		return out
	}
	require.Nil(t, version(2).GetScanExclusions(), "phiên bản của bản cũ không nói gì về danh sách")
	require.Nil(t, version(2).GetPreviousScanExclusions())
	l.save(group, 2, weekdayScan(), false)
	third := version(3)
	require.True(t, proto.Equal(exclusions, third.GetScanExclusions()), "bản mới chép tiếp danh sách")
	require.True(t, proto.Equal(exclusions, third.GetPreviousScanExclusions()), "so với bản gần nhất CÓ danh sách, nên không có mục nào là mới")
	require.True(t, proto.Equal(blocks, third.GetPreviousAppBlocks()))

	// Quay về phiên bản của bản cũ: chỉ lịch đổi.
	_, err := l.policy.RestorePolicyVersion(t.Context(), &am.RestorePolicyVersionRequest{Actor: commandActor("administrator"), GroupId: group, Version: 2, ExpectedVersion: 3})
	require.NoError(t, err)
	requireSchedule(t, noScan(), l.get(group).GetScanSchedule().GetValue())
	l.requireOwn(group, exclusions, blocks)
	l.requireSoundTree()

	// Bản cũ lưu rồi xoá hết lịch sử, kể cả phiên bản đang giữ danh sách. Lượt dọn của bản mới không được xoá nốt.
	old.save(group)
	old.purge()
	require.Equal(t, 1, l.count(`SELECT count(*) FROM agent_group_policy WHERE group_id = $1`, group))
	require.NoError(t, agentmanagement.PurgePolicyHistory(t.Context(), l.runtime))
	require.Equal(t, 2, l.count(`SELECT count(*) FROM agent_group_policy_list WHERE group_id = $1`, group), "chỉ còn hai dòng hiện hành")
	l.requireOwn(group, exclusions, blocks)
	repair()

	// Tạo và dời nhóm: thiếu dòng thì Máy là Đang chờ, tới khi bản mới khởi động.
	made := old.create("Bản cũ tạo", group)
	machine := l.machines(made, 1, machineIn{opened: time.Hour, report: "applied"})
	require.Len(t, machine, 1)
	state := func(group string) *am.GroupNode {
		t.Helper()
		nodes, _ := l.tree(commandActor("read_only"))
		return nodes[group]
	}
	require.EqualValues(t, 1, state(made).GetPending(), "không được là Đã áp dụng")
	old.move(other, group)
	repair()
	require.EqualValues(t, 1, state(made).GetUnsupported(), "Agent của Máy này chưa biết hai danh sách")
	require.Equal(t, []string{`C:\a @ Kế toán`, `C:\nhansu @ Nhân sự`}, effectiveOf(l.get(other).GetEffectiveExclusions()))

	// Xoá nhóm: bước tự sửa bỏ dòng của nó. Nhóm đã xoá mà lại có Máy thì được khôi phục và không mang danh sách cũ theo.
	old.remove(other)
	repair()
	require.Zero(t, l.count(`SELECT count(*) FROM agent_group_list_target WHERE group_id = $1`, other))
	l.machines(other, 1, machineIn{})
	repair()
	l.requireOwn(other, nil, nil)
	require.False(t, state(other).GetHasOwnPolicy())

	before := l.snapshot()
	repair()
	require.Equal(t, before, l.snapshot(), "cây đang đúng thì không ghi gì")
}

// TestOldReleaseLeavesListsUnderALock: bản cũ dời một nhóm có danh sách vào dưới nhóm đang khoá. Danh sách còn đó mà không
// có hiệu lực; người sửa nhóm khác không bị hỏi về nó; mở khoá thì có hiệu lực trở lại (LLD 9.4 mục 4.4).
func TestOldReleaseLeavesListsUnderALock(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	locking, moved := l.group("Khoá", ""), l.group("Bị dời", "")
	l.saveLists(locking, lockList(listOf(`C:\chung\`)), nil)
	l.saveLists(moved, listOf(`C:\rieng\`), listOf(`C:\a.exe`))
	oldRelease{l}.move(moved, locking)
	require.NoError(t, agentmanagement.RepairGroupTree(t.Context(), l.runtime, l.recorder(), 0))
	l.requireSoundTree()
	l.requireOwn(moved, listOf(`C:\rieng\`), listOf(`C:\a.exe`))
	require.Equal(t, []string{`C:\chung @ Khoá`}, effectiveOf(l.get(moved).GetEffectiveExclusions()))
	require.Equal(t, "Khoá", l.get(moved).GetEffectiveExclusions().GetLockedBy().GetName())

	for _, id := range []string{rootGroup, locking} { // Sửa nhóm khác, và chính nhóm đang khoá.
		out := l.saveLists(id, nil, listOf(psexecHash))
		require.Empty(t, out.GetImpact().GetLosses())
	}
	// Mục khác của nhóm bị dời vẫn sửa được; mục dưới khoá chỉ bỏ hẳn được.
	l.saveLists(moved, nil, listOf(`C:\b.exe`))
	_, err := l.tryLists(moved, listOf(`C:\rieng\`, `C:\them\`), nil)
	requireCommandError(t, err, codes.FailedPrecondition, "POLICY_SECTION_LOCKED")
	l.requireSoundTree()

	l.saveLists(locking, listOf(`C:\chung\`), nil)
	require.Equal(t, []string{`C:\chung @ Khoá`, `C:\rieng @ Bị dời`}, effectiveOf(l.get(moved).GetEffectiveExclusions()))
	l.requireSoundTree()
}

// TestOldReleaseLeavesGroupsOverTheLimit: bản cũ dời hai nhóm 300 mục vào dưới hai nhóm 300 mục. Lúc khởi động, bản mới sửa
// các nhóm khác, giữ policy đích cũ của hai nhóm vượt trần và đánh dấu; Máy ở đó là Đang chờ. Vẫn sửa được nhóm thứ ba, và
// bớt được mục ở nhóm vượt (LLD 9.4 mục 4.4).
func TestOldReleaseLeavesGroupsOverTheLimit(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	var above, below [2]string
	for i := range above {
		above[i], below[i] = l.group(fmt.Sprint("trên ", i), ""), l.group(fmt.Sprint("dưới ", i), "")
		l.saveLists(above[i], folders(fmt.Sprintf(`C:\tren%d`, i), 300), nil)
		l.saveLists(below[i], nil, listOf())
		l.saveLists(below[i], folders(fmt.Sprintf(`C:\duoi%d`, i), 300), nil)
	}
	third := l.group("thứ ba", "")
	machine := l.machines(below[0], 1, machineIn{opened: time.Hour, report: "applied"})
	l.exec(`INSERT INTO agent_policy (agent_id, section, supported, applied_digest, reported_at)
	        SELECT $1, section, true, digest, now() FROM agent_group_list_target WHERE group_id = $2`, machine[0], below[0])
	state := func() []uint32 {
		t.Helper()
		nodes, _ := l.tree(commandActor("read_only"))
		return []uint32{nodes[below[0]].GetApplied(), nodes[below[0]].GetPending()}
	}
	require.Equal(t, []uint32{1, 0}, state())

	old := oldRelease{l}
	old.move(below[0], above[0])
	old.move(below[1], above[1])
	l.exec(`DELETE FROM agent_group_list_target WHERE group_id = $1`, third)
	kept := func() (out string) {
		t.Helper()
		require.NoError(t, l.super.QueryRowContext(t.Context(), `
			SELECT string_agg(section || encode(digest, 'hex') || entries, ' ' ORDER BY group_id, section) FROM agent_group_list_target WHERE group_id = ANY($1::uuid[])`, below[:]).Scan(&out))
		return out
	}
	before := kept()
	require.NoError(t, agentmanagement.RepairGroupTree(t.Context(), l.runtime, l.recorder(), 0))
	l.requireSoundTree() // Nhóm thứ ba đã có lại dòng; hai nhóm vượt trần có dấu.
	require.Equal(t, before, kept(), "giữ nội dung cũ")
	require.Equal(t, 4, l.count(`SELECT count(*) FROM agent_group_list_target WHERE over_limit`))
	require.Equal(t, []uint32{0, 1}, state(), "Agent đang dùng đúng bản cũ, nhưng đó không phải policy thật")
	got := l.get(below[0])
	require.True(t, got.GetListsOverLimit())
	require.Len(t, got.GetEffectiveExclusions().GetEntries(), 600, "trang nói được là 600 mục")
	require.False(t, l.get(above[0]).GetListsOverLimit())

	l.saveLists(third, listOf(`C:\ba\`), nil)
	_, err := l.tryLists(below[0], folders(`C:\duoi0`, 301), nil)
	requireCommandError(t, err, codes.FailedPrecondition, "POLICY_TOO_MANY_ENTRIES")
	_, err = l.admin.CreateAgentGroup(t.Context(), &am.CreateAgentGroupRequest{Actor: commandActor("administrator"), Name: "mới", ParentId: below[0]})
	requireCommandError(t, err, codes.FailedPrecondition, "POLICY_TOO_MANY_ENTRIES")
	l.saveLists(below[0], folders(`C:\duoi0`, 250), nil)
	l.requireSoundTree()
	require.True(t, l.get(below[0]).GetListsOverLimit(), "550 mục, vẫn vượt")
	require.Equal(t, before, kept())
	l.saveLists(below[0], folders(`C:\duoi0`, 200), nil)
	l.requireSoundTree()
	require.False(t, l.get(below[0]).GetListsOverLimit())
	require.Equal(t, 2, l.count(`SELECT count(*) FROM agent_group_list_target WHERE over_limit`), "nhóm kia vẫn vượt")
	require.Equal(t, []uint32{0, 1}, state(), "nay chờ bản mới")

	// Dời nhóm kia ra chỗ vừa thì hết vượt.
	_, err = l.policy.MoveAgentGroup(t.Context(), &am.MoveAgentGroupRequest{Actor: commandActor("administrator"), GroupId: below[1], NewParentId: rootGroup, ExpectedRevision: 2})
	require.NoError(t, err)
	require.Zero(t, l.count(`SELECT count(*) FROM agent_group_list_target WHERE over_limit`))
	l.requireSoundTree()
}

// TestPolicyPurgeDropsOrphanLists: danh sách của phiên bản đã xoá và nội dung không policy đích nào trỏ tới bị dọn; bản
// hiện hành, nội dung đang dùng, nội dung vừa thôi dùng và nội dung rỗng thì không (LLD 9.4 mục 4.1).
func TestPolicyPurgeDropsOrphanLists(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	group, gone := l.group("Kế toán", ""), l.group("Kho cũ", "")
	l.saveLists(group, listOf(`C:\1\`), nil)
	l.saveLists(group, listOf(`C:\2\`), nil)
	l.saveLists(group, listOf(`C:\3\`), nil)
	l.saveLists(gone, listOf(`C:\cu\`), nil)
	require.NoError(t, l.remove(commandActor("administrator"), gone, 1))
	contents := func() int { return l.count(`SELECT count(*) FROM agent_policy_content`) }
	require.Equal(t, 5, contents())
	purge := func() {
		t.Helper()
		require.NoError(t, agentmanagement.PurgePolicyHistory(t.Context(), l.runtime))
	}
	purge()
	require.Equal(t, []int{5, 10}, []int{contents(), l.count(`SELECT count(*) FROM agent_group_policy_list`)}, "chưa quá hạn nào")

	l.exec(`UPDATE agent_policy_content SET used_at = now() - interval '25 hours' WHERE content <> convert_to(E'\n\x04C:\\1', 'UTF8')`)
	purge()
	require.Equal(t, 3, contents(), "còn nội dung rỗng, nội dung đang dùng, và nội dung mới thôi dùng")
	l.exec(`UPDATE agent_group_policy SET created_at = now() - interval '366 days'`)
	purge()
	require.Equal(t, []int{2, 0}, []int{l.count(`SELECT count(*) FROM agent_group_policy_list WHERE group_id = $1 AND version = 3`, group),
		l.count(`SELECT count(*) FROM agent_group_policy_list WHERE group_id = $1 AND version <> 3 OR group_id = $2`, group, gone)})
	l.requireOwn(group, listOf(`C:\3\`), nil)
	l.requireSoundTree()

	// Không còn nhóm nào có danh sách trống thì nội dung rỗng vẫn ở lại.
	l.saveLists(rootGroup, listOf(`C:\goc\`), listOf(psexecHash))
	l.exec(`UPDATE agent_policy_content SET used_at = now() - interval '25 hours'`)
	purge()
	require.Equal(t, []int{1, 4}, []int{l.count(`SELECT count(*) FROM agent_policy_content WHERE content = ''`), contents()}) // Rỗng, hai danh sách loại trừ, một danh sách chặn.
	l.requireSoundTree()
}

// TestPolicyPurgeRacesWithSaves: lượt dọn chạy liên tục trong lúc nội dung cũ được dùng lại. Mọi lần lưu đều thành công và
// không policy đích nào mất nội dung.
func TestPolicyPurgeRacesWithSaves(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	group := l.group("Kế toán", "")
	ctx, stop := context.WithCancel(t.Context())
	var purging sync.WaitGroup
	var purges int
	var failed error
	purging.Go(func() {
		for ctx.Err() == nil {
			_, err := l.super.ExecContext(ctx, `UPDATE agent_policy_content SET used_at = now() - interval '2 days' WHERE used_at > now() - interval '1 day'`)
			if err == nil {
				err = agentmanagement.PurgePolicyHistory(ctx, l.runtime)
			}
			if err != nil && ctx.Err() == nil {
				failed = errors.Join(failed, err)
			}
			purges++
		}
	})
	for i := range 40 {
		l.saveLists(group, listOf(fmt.Sprintf(`C:\%d\`, i%2)), nil)
	}
	stop()
	purging.Wait()
	require.NoError(t, failed)
	require.Greater(t, purges, 10)
	l.requireSoundTree()
}
