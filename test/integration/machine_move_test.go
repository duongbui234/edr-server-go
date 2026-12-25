package integration

import (
	"encoding/json"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/eventsearch"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// machineMoveAPI mở kết nối gọi MoveMachines bằng danh tính API Gateway.
func machineMoveAPI(t *testing.T, l *lab) am.AgentPolicyServiceClient {
	t.Helper()
	identity := loadInternalIdentity(t, l.internalIdentities, mtls.APIGateway)
	conn, err := grpc.NewClient(l.managementConfig.GRPCAddr, grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.AgentManagement))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return am.NewAgentPolicyServiceClient(conn)
}

// machineMoveGroup tạo một nhóm trống ngay dưới nhóm gốc. Ghi thẳng PostgreSQL vì tạo nhóm qua API khoá cả cây,
// làm các bài chạy song song phải chờ nhau. Trả ID.
func machineMoveGroup(t *testing.T) string {
	t.Helper()
	id := uuid.NewString()
	_, err := managementOwnerDB.ExecContext(t.Context(), `INSERT INTO agent_group (group_id, name) VALUES ($1, $2)`, id, "nhom-"+id)
	require.NoError(t, err)
	return id
}

// machineMoveRequest dựng yêu cầu chuyển agentIDs từ nhóm from sang nhóm to.
func machineMoveRequest(actor *am.AdminActor, to, from string, agentIDs ...string) *am.MoveMachinesRequest {
	req := &am.MoveMachinesRequest{Actor: actor, TargetGroupId: to}
	for _, id := range agentIDs {
		req.Items = append(req.Items, &am.MachineToMove{AgentId: id, FromGroupId: from})
	}
	return req
}

// machineMoveResults rút kết quả của từng Máy, theo thứ tự trả về.
func machineMoveResults(out *am.MoveMachinesResponse) []string {
	results := make([]string, 0, len(out.GetItems()))
	for _, item := range out.GetItems() {
		results = append(results, item.GetResult())
	}
	return results
}

// machineMoveAudits đọc các dòng machine.move của một người dùng, thành công trước.
func machineMoveAudits(t *testing.T, actor *am.AdminActor) []commandAudit {
	t.Helper()
	rows, err := managementOwnerDB.QueryContext(t.Context(), `
		SELECT action, COALESCE(object_type || '/' || object_id, object_type), outcome, COALESCE(reason_code, ''), COALESCE(details::text, '')
		FROM audit_events WHERE actor_id = $1 AND action = 'machine.move' ORDER BY outcome DESC, object_id`, actor.GetUserId())
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var out []commandAudit
	for rows.Next() {
		var a commandAudit
		require.NoError(t, rows.Scan(&a.Action, &a.ObjectID, &a.Outcome, &a.Reason, &a.Details))
		out = append(out, a)
	}
	require.NoError(t, rows.Err())
	return out
}

// agentsInGroup đếm bản cài hiện hành đang nằm trong group.
func agentsInGroup(t *testing.T, group string) int {
	t.Helper()
	return countRows(t, managementOwnerDB, `SELECT count(*) FROM agent WHERE group_id = $1 AND lifecycle IN ('active', 'lost')`, group)
}

// TestMoveMachinesReportsEachMachine: một yêu cầu gồm đủ năm loại Máy nhận đủ năm kết quả theo thứ tự yêu cầu,
// chỉ Máy "moved" đổi nhóm, và gửi lại không thêm kiểm toán (LLD 9.3 mục 22.4, 25).
func TestMoveMachinesReportsEachMachine(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	api := machineMoveAPI(t, l.lab)
	ids, from := l.scanAgents(t, 4)
	outside, outsideGroup := l.scanAgents(t, 1)
	to, unknown := machineMoveGroup(t), uuid.NewString()
	fresh, there, taken, ended := ids[0], ids[1], ids[2], ids[3]
	for query, id := range map[string]string{
		`UPDATE agent SET group_id = $2 WHERE agent_id = $1`:                               there,
		`UPDATE agent SET lifecycle = 'unenrolled' WHERE agent_id = $1 AND group_id <> $2`: ended,
	} {
		_, err := managementOwnerDB.ExecContext(t.Context(), query, id, to)
		require.NoError(t, err)
	}

	actor := commandActor("administrator", from, to)
	req := machineMoveRequest(actor, to, from, outside[0], fresh, there, taken, ended, unknown)
	req.Items[0].FromGroupId = outsideGroup
	req.Items[3].FromGroupId = uuid.NewString() // Người dùng còn thấy nhóm từ trước lần chuyển của người khác.
	before := time.Now()
	out, err := api.MoveMachines(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, []string{"out_of_scope", "moved", "unchanged", "conflict", "ended", "out_of_scope"}, machineMoveResults(out))
	groups := []string{"", to, to, from, from, ""} // Nhóm sau thao tác; Máy ngoài phạm vi không nói nhóm.
	for i, item := range out.GetItems() {
		require.Equal(t, req.GetItems()[i].GetAgentId(), item.GetAgentId(), "đúng thứ tự yêu cầu")
		require.Equal(t, groups[i], item.GetGroupId())
		require.Equal(t, item.GetResult() == "out_of_scope", item.GetHostname() == "", "chỉ giấu tên Máy ngoài phạm vi")
	}

	stored := func(id string) (group string, changed *time.Time) {
		t.Helper()
		require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `SELECT group_id, group_changed_at FROM agent WHERE agent_id = $1`, id).Scan(&group, &changed))
		return group, changed
	}
	group, changed := stored(fresh)
	require.Equal(t, to, group)
	require.NotNil(t, changed, "mốc để tính Máy chậm")
	require.WithinRange(t, *changed, before.Add(-5*time.Second), time.Now().Add(5*time.Second))
	for id, want := range map[string]string{outside[0]: outsideGroup, there: to, taken: from, ended: from} {
		group, changed := stored(id)
		require.Equal(t, want, group)
		require.Nil(t, changed)
	}

	var machineID string
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `SELECT machine_id FROM agent WHERE agent_id = $1`, fresh).Scan(&machineID))
	audits := machineMoveAudits(t, actor)
	require.Len(t, audits, 2, "một dòng cho Máy đã chuyển, một dòng cho các Máy ngoài phạm vi")
	require.Equal(t, commandAudit{Action: "machine.move", ObjectID: "machine/" + machineID, Outcome: "success", Details: audits[0].Details}, audits[0])
	require.JSONEq(t, `{"agent_id":"`+fresh+`","from_group_id":"`+from+`","to_group_id":"`+to+`"}`, audits[0].Details)
	require.Equal(t, commandAudit{Action: "machine.move", ObjectID: "machine", Outcome: "failure", Reason: "OUT_OF_SCOPE", Details: audits[1].Details}, audits[1])
	denied, err := json.Marshal([]string{outside[0], unknown})
	require.NoError(t, err)
	require.JSONEq(t, `{"agent_ids":`+string(denied)+`,"to_group_id":"`+to+`"}`, audits[1].Details)

	// Mất phản hồi rồi gửi lại y nguyên: Máy đã chuyển ở lần trước không chuyển thêm lần nào.
	again, err := api.MoveMachines(t.Context(), machineMoveRequest(actor, to, from, fresh, there))
	require.NoError(t, err)
	require.Equal(t, []string{"unchanged", "unchanged"}, machineMoveResults(again))
	require.Len(t, machineMoveAudits(t, actor), 2)
	_, second := stored(fresh)
	require.Equal(t, changed, second)
}

// TestMoveMachinesNeedsBothGroups: người chỉ có nhóm mới không kéo được Máy của nhóm khác về, người chỉ có nhóm cũ
// không đẩy được Máy sang nhóm mình không quản (Đ13). Hai vai trò còn lại và nhóm đích ngoài phạm vi để lại
// kiểm toán.
func TestMoveMachinesNeedsBothGroups(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	api := machineMoveAPI(t, l.lab)
	ids, from := l.scanAgents(t, 1)
	to := machineMoveGroup(t)

	onlyNew := commandActor("administrator", to)
	out, err := api.MoveMachines(t.Context(), machineMoveRequest(onlyNew, to, from, ids[0]))
	require.NoError(t, err)
	require.Equal(t, []string{"out_of_scope"}, machineMoveResults(out))
	require.Empty(t, out.GetItems()[0].GetHostname())
	require.Empty(t, out.GetItems()[0].GetGroupId())

	for _, actor := range []*am.AdminActor{commandActor("administrator", from), commandActor("soc_analyst"), commandActor("read_only")} {
		_, err := api.MoveMachines(t.Context(), machineMoveRequest(actor, to, from, ids[0]))
		requireCommandError(t, err, codes.PermissionDenied, "FORBIDDEN")
		audits := machineMoveAudits(t, actor)
		require.Len(t, audits, 1)
		require.Equal(t, []string{"failure", "FORBIDDEN"}, []string{audits[0].Outcome, audits[0].Reason})
		require.JSONEq(t, `{"to_group_id":"`+to+`"}`, audits[0].Details)
	}
	// Agent Gateway không được gọi: bảng quyền theo danh tính mTLS.
	_, err = am.NewAgentPolicyServiceClient(l.agentManagement).MoveMachines(t.Context(), machineMoveRequest(commandActor("administrator"), to, from, ids[0]))
	requireCommandError(t, err, codes.PermissionDenied, "")
	require.Zero(t, agentsInGroup(t, to))
}

// TestMoveMachinesRejectsBadRequest: yêu cầu sai khuôn và nhóm đích không còn dùng bị từ chối, không Máy nào chuyển.
func TestMoveMachinesRejectsBadRequest(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	api := machineMoveAPI(t, l.lab)
	ids, from := l.scanAgents(t, 1)
	to, deleted := machineMoveGroup(t), machineMoveGroup(t)
	_, err := managementOwnerDB.ExecContext(t.Context(), `UPDATE agent_group SET deleted_at = now() WHERE group_id = $1`, deleted)
	require.NoError(t, err)
	many := make([]string, contract.MaxMovedMachines+1)
	for i := range many {
		many[i] = uuid.NewString()
	}
	for _, tc := range []struct {
		name   string
		edit   func(*am.MoveMachinesRequest)
		code   codes.Code
		reason string
	}{
		{"101 Máy", func(r *am.MoveMachinesRequest) { r.Items = machineMoveRequest(nil, to, from, many...).GetItems() }, codes.InvalidArgument, "INVALID_REQUEST"},
		{"không có Máy", func(r *am.MoveMachinesRequest) { r.Items = nil }, codes.InvalidArgument, "INVALID_REQUEST"},
		{"Máy trùng nhau", func(r *am.MoveMachinesRequest) { r.Items = append(r.Items, r.Items[0]) }, codes.InvalidArgument, "INVALID_REQUEST"},
		{"agent_id sai dạng", func(r *am.MoveMachinesRequest) { r.Items[0].AgentId = "KT-05" }, codes.InvalidArgument, "INVALID_REQUEST"},
		{"thiếu nhóm đang thấy", func(r *am.MoveMachinesRequest) { r.Items[0].FromGroupId = "" }, codes.InvalidArgument, "INVALID_REQUEST"},
		{"thiếu nhóm đích", func(r *am.MoveMachinesRequest) { r.TargetGroupId = "" }, codes.InvalidArgument, "INVALID_REQUEST"},
		{"nhóm đích không có", func(r *am.MoveMachinesRequest) { r.TargetGroupId = uuid.NewString() }, codes.NotFound, "NOT_FOUND"},
		{"nhóm đích đã xoá", func(r *am.MoveMachinesRequest) { r.TargetGroupId = deleted }, codes.NotFound, "NOT_FOUND"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := machineMoveRequest(commandActor("administrator"), to, from, ids[0])
			tc.edit(req)
			_, err := api.MoveMachines(t.Context(), req)
			requireCommandError(t, err, tc.code, tc.reason)
		})
	}
	require.Equal(t, 1, agentsInGroup(t, from))

	// Đúng trần thì nhận; bản cài không có thật vẫn có kết quả của nó.
	out, err := api.MoveMachines(t.Context(), machineMoveRequest(commandActor("administrator"), to, from, append(many[2:], ids[0])...))
	require.NoError(t, err)
	require.Len(t, out.GetItems(), contract.MaxMovedMachines)
	require.Equal(t, "moved", out.GetItems()[contract.MaxMovedMachines-1].GetResult())
	require.Equal(t, 1, agentsInGroup(t, to))
}

// TestMoveMachinesNeedsAudit: không ghi được kiểm toán thì trả UNAVAILABLE và không Máy nào chuyển; kho lành thì gửi
// lại được (LLD 9.3 mục 22.4, 27.2).
func TestMoveMachinesNeedsAudit(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	api := machineMoveAPI(t, l.lab)
	ids, from := l.scanAgents(t, 2)
	to, actor := machineMoveGroup(t), commandActor("administrator")
	restore := blockCommandAudit(t, actor)
	_, err := api.MoveMachines(t.Context(), machineMoveRequest(actor, to, from, ids...))
	requireCommandError(t, err, codes.Unavailable, "SERVICE_UNAVAILABLE")
	require.Equal(t, 2, agentsInGroup(t, from))
	require.Zero(t, countRows(t, managementOwnerDB, `SELECT count(*) FROM agent WHERE group_id = $1 AND group_changed_at IS NOT NULL`, from))

	restore()
	out, err := api.MoveMachines(t.Context(), machineMoveRequest(actor, to, from, ids...))
	require.NoError(t, err)
	require.Equal(t, []string{"moved", "moved"}, machineMoveResults(out))
	require.Len(t, machineMoveAudits(t, actor), 2)
}

// TestMoveMachinesKeepsReservedGroup: bản ghi đã giữ chỗ trước lúc chuyển giữ nhóm cũ kể cả khi gửi lại, bản ghi giữ
// chỗ sau đó mang nhóm mới, và Agent không phải mở lại phiên (LLD 9.3 mục 22.4).
//
// Người chỉ có nhóm mới xem được Máy cùng sự kiện mới, còn sự kiện cũ thì như không tồn tại.
func TestMoveMachinesKeepsReservedGroup(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	gateway := l.asGateway(t, "gateway-chuyen-nhom", id, queueEpochOf(t, st))
	_, err := gateway.open()
	require.NoError(t, err)
	prints := fingerprints("chuyen-nhom", 1, 4)
	reserved, err := gateway.reserve(telemetry, 1, prints[:2])
	require.NoError(t, err)
	old := reserved.GetReservation().GetRuns()
	require.Len(t, old, 1)
	from, to := old[0].GetGroupId(), machineMoveGroup(t)

	moved, err := machineMoveAPI(t, l).MoveMachines(t.Context(), machineMoveRequest(commandActor("administrator"), to, from, id.AgentID))
	require.NoError(t, err)
	require.Equal(t, []string{"moved"}, machineMoveResults(moved))

	for range 2 { // Lần hai là Gateway gửi lại cả lô vì chưa nhận được trả lời.
		reserved, err = gateway.reserve(telemetry, 1, prints)
		require.NoError(t, err)
		runs := reserved.GetReservation().GetRuns()
		require.Len(t, runs, 2)
		require.True(t, proto.Equal(old[0], runs[0]), "hai bản ghi đầu giữ nhóm và giờ nhận cũ: %v", runs[0])
		require.Equal(t, to, runs[1].GetGroupId())
		require.EqualValues(t, 3, runs[1].GetFirstSeq())
	}
	committed, err := gateway.commit(telemetry, 1, prints)
	require.NoError(t, err)
	require.EqualValues(t, 4, committed.GetReceived().GetAckedSeq())

	// Sự kiện vào kho với đúng nhóm Agent Management đã chụp ở trên.
	now := time.Now().UTC().Truncate(time.Millisecond)
	store := startEventStore(t, eventStoreOptions{})
	before := testStoreRow(id.AgentID, from, 1, 1, now.Add(-time.Hour))
	after := testStoreRow(id.AgentID, to, 1, 3, now.Add(-time.Minute))
	store.insertAsSink(t, before, after)
	events, err := eventsearch.NewServer(store.httpURL, store.searchPassword, func() time.Time { return now }, 5*time.Second, nil, nil)
	require.NoError(t, err)

	analyst := commandActor("soc_analyst", to)
	admin, _ := pendingAdmin(t, l)
	machines, err := admin.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: analyst})
	require.NoError(t, err)
	require.Len(t, machines.GetItems(), 1)
	require.Equal(t, id.AgentID, machines.GetItems()[0].GetAgentId())
	_, err = admin.GetMachine(t.Context(), &am.GetMachineRequest{Actor: analyst, MachineId: machines.GetItems()[0].GetMachineId()})
	require.NoError(t, err)

	holds := &am.GetUplinkHoldsResponse{Complete: true}
	list, err := events.ReadEvents(t.Context(), &es.ReadEventsRequest{Actor: analyst, Holds: holds,
		Query: &es.ReadEventsRequest_Filters{Filters: &es.EventFilters{AgentId: id.AgentID}}})
	require.NoError(t, err)
	require.Len(t, list.GetItems(), 1)
	require.Equal(t, after.EventID, list.GetItems()[0].GetEventId())
	_, err = events.ReadEvents(t.Context(), &es.ReadEventsRequest{Actor: analyst, Holds: holds, Query: &es.ReadEventsRequest_EventId{EventId: before.EventID}})
	require.Error(t, err, "biết ID cũng không mở được sự kiện của nhóm cũ")
}

// TestMoveMachinesKeepsPendingCommand: lệnh đang chờ đi theo Máy, không bị huỷ, và vẫn được gửi trong phiên đang mở
// (Đ6).
func TestMoveMachinesKeepsPendingCommand(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	id, st := enrolledAgent(t, l.lab, l.createToken(t, 1))
	gateway := l.asGateway(t, "gateway-chuyen-nhom", id, queueEpochOf(t, st))
	openScanSession(t, gateway, scanKind)
	commandID := l.createScan(t, id.AgentID)
	from, to := l.command(t, commandID).GetGroupId(), machineMoveGroup(t)
	moved, err := machineMoveAPI(t, l.lab).MoveMachines(t.Context(), machineMoveRequest(commandActor("administrator"), to, from, id.AgentID))
	require.NoError(t, err)
	require.Equal(t, []string{"moved"}, machineMoveResults(moved))

	seen, err := l.api.GetCommand(t.Context(), &am.GetCommandRequest{Actor: commandActor("read_only", to), CommandId: commandID})
	require.NoError(t, err)
	require.Equal(t, "pending", seen.GetCommand().GetState())
	commands, err := l.fetch(t, gateway)
	require.NoError(t, err)
	require.Len(t, commands, 1)
	require.Equal(t, commandID, commands[0].GetCommandId())
}

// TestMoveMachinesConcurrentlyWithCommands: hai người chuyển cùng 50 Máy ngược thứ tự nhau, cùng lúc với người ra lệnh
// quét chúng, không bên nào khoá chéo bên nào. Mỗi Máy chỉ được chuyển một lần (LLD 9.3 mục 20.2).
func TestMoveMachinesConcurrentlyWithCommands(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	api := machineMoveAPI(t, l.lab)
	const rounds, machines = 10, 50
	ids, from := l.scanAgents(t, machines)
	backward := slices.Clone(ids)
	slices.Reverse(backward)
	for round := range rounds {
		to := machineMoveGroup(t)
		start := make(chan struct{})
		var wait sync.WaitGroup
		moves, errs := make([]*am.MoveMachinesResponse, 2), make([]error, 3)
		for i, order := range [][]string{ids, backward} {
			wait.Go(func() {
				<-start
				moves[i], errs[i] = api.MoveMachines(t.Context(), machineMoveRequest(commandActor("administrator"), to, from, order...))
			})
		}
		wait.Go(func() {
			<-start
			_, errs[2] = l.api.CreateScanCommands(t.Context(), scanRequest(commandActor("administrator"), backward...))
		})
		close(start)
		wait.Wait()
		for i, err := range errs {
			require.NoError(t, err, "vòng %d, luồng %d", round, i)
		}
		// Bên tới trước chuyển hết, bên tới sau thấy mọi Máy đã ở nhóm đích.
		results := append(machineMoveResults(moves[0]), machineMoveResults(moves[1])...)
		slices.Sort(results)
		require.Equal(t, append(slices.Repeat([]string{"moved"}, machines), slices.Repeat([]string{"unchanged"}, machines)...), results)
		from = to
	}
	require.Equal(t, machines, agentsInGroup(t, from))
}
