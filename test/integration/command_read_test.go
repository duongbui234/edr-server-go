package integration

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// listIDs trả mã lệnh của mọi trang khớp req, theo thứ tự nhận được. between chạy
// sau mỗi trang, để thử thay đổi chen giữa hai trang; nil thì bỏ qua.
func (l *commandLab) listIDs(t *testing.T, req *am.ListCommandsRequest, between func()) []string {
	t.Helper()
	var ids []string
	for {
		out, err := l.api.ListCommands(t.Context(), req)
		require.NoError(t, err)
		for _, item := range out.GetItems() {
			ids = append(ids, item.GetCommandId())
		}
		if out.GetNextCursor() == "" {
			return ids
		}
		req.Cursor = out.GetNextCursor()
		if between != nil {
			between()
		}
	}
}

// TestListCommandsFiltersAndPages: từng bộ lọc trả đúng phần của nó, trang sau
// không lặp hay sót khi có lệnh mới chen vào, và cursor gắn với bộ lọc
// (LLD 9.3 mục 6.3).
func TestListCommandsFiltersAndPages(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	ids, groupID := l.scanAgents(t, 6)
	other, otherGroup := l.scanAgents(t, 1)
	actor := commandActor("administrator")
	alertID := slices.Repeat([]byte{7}, 32)

	// Năm lệnh cách nhau một phút, cũ trước. Lệnh cuối do người khác tạo từ cảnh báo.
	var commands, batches []string
	begin := l.clock.now()
	for i, agentID := range ids[:5] {
		req := scanRequest(actor, agentID)
		if i == 4 {
			req.Actor = commandActor("soc_analyst")
			req.Actor.Username = "minh-" + groupID // Riêng của bài này; mọi bài dùng chung một database.
			req.AlertId = alertID
		}
		out, err := l.api.CreateScanCommands(t.Context(), req)
		require.NoError(t, err)
		commands, batches = append(commands, out.GetTargets()[0].GetCommandId()), append(batches, req.GetBatchId())
		l.clock.forward(time.Minute)
	}
	l.createScan(t, other[0])
	_, err := managementOwnerDB.ExecContext(t.Context(), `UPDATE agent_command SET state = 'sent' WHERE command_id = $1`, commands[1])
	require.NoError(t, err)
	newestFirst := slices.Clone(commands)
	slices.Reverse(newestFirst)

	list := func(edit func(*am.ListCommandsRequest)) []string {
		t.Helper()
		req := &am.ListCommandsRequest{Actor: actor, GroupId: groupID}
		edit(req)
		return l.listIDs(t, req, nil)
	}
	require.Equal(t, newestFirst, list(func(*am.ListCommandsRequest) {}), "mới tạo trước")
	require.Equal(t, commands[1:2], list(func(r *am.ListCommandsRequest) { r.States = []string{"sent", "running"} }))
	require.Equal(t, commands[4:], list(func(r *am.ListCommandsRequest) { r.CreatedByName = "minh-" + groupID }))
	require.Empty(t, list(func(r *am.ListCommandsRequest) { r.CreatedByName = "MINH-" + groupID }), "phân biệt hoa thường")
	require.Equal(t, commands[2:3], list(func(r *am.ListCommandsRequest) { r.BatchId = batches[2] }))
	require.Equal(t, commands[4:], list(func(r *am.ListCommandsRequest) { r.AlertId = alertID }))
	require.Equal(t, commands[3:4], list(func(r *am.ListCommandsRequest) { r.MachineId = l.command(t, commands[3]).GetMachineId() }))
	third := l.command(t, commands[2]).GetCreatedAt()
	require.Equal(t, []string{commands[4], commands[3], commands[2]}, list(func(r *am.ListCommandsRequest) { r.CreatedFrom = third }), "gồm cả mốc đầu")
	require.Equal(t, []string{commands[1], commands[0]}, list(func(r *am.ListCommandsRequest) { r.CreatedTo = third }), "không gồm mốc cuối")
	require.Empty(t, list(func(r *am.ListCommandsRequest) { r.CreatedTo = timestamppb.New(begin.Add(-time.Minute)) }))

	// Mỗi trang hai dòng; giữa hai trang có lệnh mới ở đầu danh sách.
	inserted := 0
	paged := l.listIDs(t, &am.ListCommandsRequest{Actor: actor, GroupId: groupID, Limit: 2}, func() {
		if inserted == 0 {
			l.createScan(t, ids[5])
			inserted++
		}
	})
	require.Equal(t, newestFirst, paged)

	first, err := l.api.ListCommands(t.Context(), &am.ListCommandsRequest{Actor: actor, GroupId: groupID, Limit: 2})
	require.NoError(t, err)
	require.NotEmpty(t, first.GetNextCursor())
	for name, req := range map[string]*am.ListCommandsRequest{
		"cursor của bộ lọc khác":  {GroupId: otherGroup, Cursor: first.GetNextCursor()},
		"cursor không giải mã":    {GroupId: groupID, Cursor: "!!!"},
		"quá 100 dòng một trang":  {Limit: 101},
		"trạng thái lạ":           {States: []string{"done"}},
		"machine_id không là ID":  {MachineId: "KT-05"},
		"alert_id sai độ dài":     {AlertId: []byte{1}},
		"giờ tạo ngoài khoảng":    {CreatedFrom: &timestamppb.Timestamp{Seconds: 1 << 60}},
		"batch_id không là UUID":  {BatchId: "7f3a"},
		"group_id rỗng dạng UUID": {GroupId: uuid.Nil.String()},
		"tên người tạo có byte 0": {CreatedByName: "minh\x00"}, // PostgreSQL không nhận byte 0 trong text.
	} {
		t.Run(name, func(t *testing.T) {
			req.Actor = actor
			_, err := l.api.ListCommands(t.Context(), req)
			requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST")
		})
	}
}

// TestListCommandsCoversSubgroups: lọc theo nhóm cha gồm lệnh của mọi nhóm bên dưới trong phạm vi, theo nhóm
// hiện tại của Máy, và trang sau vẫn chạy khi cây đổi giữa chừng (LLD 9.3 mục 23.4).
func TestListCommandsCoversSubgroups(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	author := "loc-" + uuid.NewString() // Riêng của bài này; mọi bài dùng chung một database.
	// scan tạo một nhóm có một Máy và một lệnh trong nhóm đó, mỗi lệnh cách nhau một phút.
	scan := func() (groupID, commandID string) {
		t.Helper()
		ids, groupID := l.scanAgents(t, 1)
		req := scanRequest(commandActor("administrator"), ids[0])
		req.Actor.Username = author
		out, err := l.api.CreateScanCommands(t.Context(), req)
		require.NoError(t, err)
		l.clock.forward(time.Minute)
		return groupID, out.GetTargets()[0].GetCommandId()
	}
	parent, inParent := scan()
	child, inChild := scan()
	grandchild, inGrandchild := scan()
	deleted, inDeleted := scan()
	forgotten, inForgotten := scan()
	_, inSibling := scan()
	moveFilterGroup(t, child, parent)
	moveFilterGroup(t, grandchild, child)
	for group, days := range map[string]int{deleted: 459, forgotten: 461} {
		moveFilterGroup(t, group, parent)
		// Bản cài trong nhóm đã xoá thì đã kết thúc vòng đời; lệnh cũ của nó còn trong lịch sử.
		_, err := managementOwnerDB.ExecContext(t.Context(), `
			WITH ended AS (UPDATE agent SET lifecycle = 'uninstalled' WHERE group_id = $1)
			UPDATE agent_group SET deleted_at = now() - make_interval(days => $2) WHERE group_id = $1`, group, days)
		require.NoError(t, err)
	}

	list := func(actor *am.AdminActor, group string) []string {
		t.Helper()
		return l.listIDs(t, &am.ListCommandsRequest{Actor: actor, GroupId: group, CreatedByName: author}, nil)
	}
	administrator := commandActor("administrator")
	require.Equal(t, []string{inDeleted, inGrandchild, inChild, inParent}, list(administrator, parent), "nhóm xoá quá 460 ngày thì thôi")
	require.Equal(t, []string{inGrandchild, inChild}, list(administrator, child))
	require.Equal(t, []string{inForgotten}, list(administrator, forgotten), "chọn thẳng nhóm đó")
	everything := []string{inSibling, inForgotten, inDeleted, inGrandchild, inChild, inParent}
	require.Equal(t, everything, list(administrator, ""))
	require.Equal(t, everything, list(administrator, contract.RootGroupID), "nhóm gốc là không lọc")

	// Nhóm con không được cấp thì không lộ qua nhóm cha.
	require.Equal(t, []string{inGrandchild, inParent}, list(commandActor("soc_analyst", parent, grandchild), parent))
	require.Equal(t, []string{inParent}, list(commandActor("read_only", parent), parent))

	// Cây đổi giữa hai trang: trang sau theo cây mới, cursor không hỏng, không dòng nào lặp.
	moved := false
	paged := l.listIDs(t, &am.ListCommandsRequest{Actor: administrator, GroupId: parent, CreatedByName: author, Limit: 1}, func() {
		if !moved {
			moveFilterGroup(t, child, contract.RootGroupID)
			moved = true
		}
	})
	require.Equal(t, []string{inDeleted, inParent}, paged)
}

// TestCommandsStayInGroupScope: người giới hạn nhóm không thấy lệnh ngoài phạm
// vi ở đường nào, và mỗi lần thử để lại một dòng kiểm toán. Lệnh đi theo nhóm
// hiện tại của bản cài (LLD 9.3 mục 8, Đ6).
func TestCommandsStayInGroupScope(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	ids, groupID := l.scanAgents(t, 1)
	_, otherGroup := l.scanAgents(t, 1)
	req := scanRequest(commandActor("administrator"), ids[0])
	req.AlertId = slices.Repeat([]byte{9}, 32)
	out, err := l.api.CreateScanCommands(t.Context(), req)
	require.NoError(t, err)
	commandID := out.GetTargets()[0].GetCommandId()
	machineID := out.GetTargets()[0].GetMachineId()

	inside, outside := commandActor("read_only", groupID), commandActor("read_only", otherGroup)
	_, err = l.api.GetCommand(t.Context(), &am.GetCommandRequest{Actor: inside, CommandId: commandID})
	require.NoError(t, err)
	require.Equal(t, []string{commandID}, l.listIDs(t, &am.ListCommandsRequest{Actor: inside}, nil))
	require.Empty(t, commandAudits(t, inside), "đọc được thì không ghi kiểm toán")

	// Không có và ngoài phạm vi trả giống hệt nhau.
	missing := uuid.NewString()
	for _, id := range []string{commandID, missing} {
		_, err = l.api.GetCommand(t.Context(), &am.GetCommandRequest{Actor: outside, CommandId: id})
		requireCommandError(t, err, codes.NotFound, "NOT_FOUND")
	}
	_, err = l.api.GetCommand(t.Context(), &am.GetCommandRequest{Actor: outside, CommandId: "c1"})
	requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST")
	for _, filter := range []*am.ListCommandsRequest{{}, {MachineId: machineID}, {BatchId: req.GetBatchId()}, {AlertId: req.GetAlertId()}} {
		filter.Actor = outside
		require.Empty(t, l.listIDs(t, filter, nil), "bộ lọc không mở thêm quyền")
	}
	_, err = l.api.ListCommands(t.Context(), &am.ListCommandsRequest{Actor: outside, GroupId: groupID})
	requireCommandError(t, err, codes.PermissionDenied, "FORBIDDEN")

	audits := commandAudits(t, outside)
	require.ElementsMatch(t, []commandAudit{
		{Action: "agent_command.read", ObjectID: commandID, Outcome: "failure", Reason: "NOT_FOUND"},
		{Action: "agent_command.read", ObjectID: missing, Outcome: "failure", Reason: "NOT_FOUND"},
		{Action: "agent_command.read", Outcome: "failure", Reason: "FORBIDDEN", Details: `{"group_id": "` + groupID + `"}`},
	}, audits)

	// Không ghi được kiểm toán của lần từ chối thì trả 503, không trả "không có".
	blocked := commandActor("read_only", otherGroup)
	restore := blockCommandAudit(t, blocked)
	_, err = l.api.GetCommand(t.Context(), &am.GetCommandRequest{Actor: blocked, CommandId: commandID})
	requireCommandError(t, err, codes.Unavailable, "SERVICE_UNAVAILABLE")
	_, err = l.api.ListCommands(t.Context(), &am.ListCommandsRequest{Actor: blocked, GroupId: groupID})
	requireCommandError(t, err, codes.Unavailable, "SERVICE_UNAVAILABLE")
	restore()

	// Chuyển bản cài sang nhóm khác: lệnh cũ đi theo.
	_, err = managementOwnerDB.ExecContext(t.Context(), `UPDATE agent SET group_id = $2 WHERE agent_id = $1`, ids[0], otherGroup)
	require.NoError(t, err)
	_, err = l.api.GetCommand(t.Context(), &am.GetCommandRequest{Actor: inside, CommandId: commandID})
	requireCommandError(t, err, codes.NotFound, "NOT_FOUND")
	moved, err := l.api.GetCommand(t.Context(), &am.GetCommandRequest{Actor: outside, CommandId: commandID})
	require.NoError(t, err)
	require.Equal(t, otherGroup, moved.GetCommand().GetGroupId())
}
