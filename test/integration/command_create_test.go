package integration

import (
	"encoding/json"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// TestCreateScanCommandsReportsEachTarget: một yêu cầu gồm đủ năm loại bản cài
// nhận đủ năm kết quả theo thứ tự yêu cầu, và mỗi việc có đúng dòng kiểm toán
// (LLD 9.3 mục 4.2, 8).
func TestCreateScanCommandsReportsEachTarget(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	ids, groupID := l.scanAgents(t, 8)
	outside, _ := l.scanAgents(t, 1)
	unknown := uuid.NewString()
	fresh, running, unsupported, replaced, unenrolled, uninstalled, revoked, expired := ids[0], ids[1], ids[2], ids[3], ids[4], ids[5], ids[6], ids[7]
	open := l.createScan(t, running)
	set := func(query string, args ...any) {
		t.Helper()
		_, err := managementOwnerDB.ExecContext(t.Context(), query, args...)
		require.NoError(t, err)
	}
	set(`UPDATE agent SET supported_commands = '{2,900}' WHERE agent_id = $1`, unsupported)
	set(`UPDATE agent SET lifecycle = 'replaced', replaced_by = $2 WHERE agent_id = $1`, replaced, fresh)
	set(`UPDATE agent SET lifecycle = 'unenrolled' WHERE agent_id = $1`, unenrolled)
	set(`UPDATE agent SET lifecycle = 'uninstalled' WHERE agent_id = $1`, uninstalled)
	l.revoke(t, revoked)
	set(`UPDATE agent_certificate SET not_after = now() - interval '1 hour' WHERE agent_id = $1`, expired)

	actor := commandActor("soc_analyst", groupID)
	req := scanRequest(actor, outside[0], fresh, running, unsupported, replaced, unenrolled, uninstalled, revoked, expired, unknown)
	req.ScanMode = uplink.ScanMode_SCAN_MODE_FULL
	req.AlertId = slices.Repeat([]byte{0xab}, 32)
	before := time.Now()
	out, err := l.api.CreateScanCommands(t.Context(), req)
	require.NoError(t, err)

	type target struct{ result, reason string }
	want := []target{
		{"out_of_scope", ""}, {"created", ""}, {"existing", ""}, {"unsupported", ""},
		{"agent_ended", "replaced"}, {"agent_ended", "unenrolled"}, {"agent_ended", "uninstalled"},
		{"agent_ended", "certificate_revoked"}, {"agent_ended", "certificate_expired"}, {"out_of_scope", ""},
	}
	require.Len(t, out.GetTargets(), len(want))
	for i, got := range out.GetTargets() {
		require.Equal(t, req.GetAgentIds()[i], got.GetAgentId(), "đúng thứ tự yêu cầu")
		require.Equal(t, want[i], target{got.GetResult(), got.GetEndedReason()})
		if got.GetResult() == "out_of_scope" {
			require.Empty(t, got.GetHostname(), "không lộ tên Máy của nhóm khác")
			require.Empty(t, got.GetMachineId())
		} else {
			require.NotEmpty(t, got.GetHostname())
			require.NotEmpty(t, got.GetMachineId())
		}
	}
	require.Equal(t, open, out.GetTargets()[2].GetCommandId(), "trả lệnh đang có dù kiểu quét khác")

	created := l.command(t, out.GetTargets()[1].GetCommandId())
	require.Equal(t, "pending", created.GetState())
	require.Equal(t, "scan", created.GetKind())
	require.Equal(t, "full", created.GetScanMode())
	require.Equal(t, "lan", created.GetCreatedByName())
	require.Equal(t, req.GetBatchId(), created.GetBatchId())
	require.Equal(t, req.GetAlertId(), created.GetAlertId())
	require.WithinRange(t, created.GetCreatedAt().AsTime(), before.Add(-time.Second), time.Now().Add(time.Second))
	require.Equal(t, 24*time.Hour, created.GetExpiresAt().AsTime().Sub(created.GetCreatedAt().AsTime()))
	require.Nil(t, created.GetSentAt())
	require.Nil(t, created.NumFiles, "chưa có số tệp khác với 0 tệp")

	audits := commandAudits(t, actor)
	require.Len(t, audits, 2)
	require.Equal(t, "agent_command.create", audits[0].Action)
	require.Equal(t, "success", audits[0].Outcome)
	require.Equal(t, created.GetCommandId(), audits[0].ObjectID)
	require.JSONEq(t, `{"agent_id":"`+fresh+`","scan_mode":"full","batch_id":"`+req.GetBatchId()+`",
		"expires_at":"`+created.GetExpiresAt().AsTime().Format(time.RFC3339)+`",
		"alert_id":"abababababababababababababababababababababababababababababababab"}`, audits[0].Details)
	require.Equal(t, "failure", audits[1].Outcome)
	require.Equal(t, "OUT_OF_SCOPE", audits[1].Reason)
	var denied struct {
		AgentIDs []string `json:"agent_ids"`
	}
	require.NoError(t, json.Unmarshal([]byte(audits[1].Details), &denied))
	require.Equal(t, []string{outside[0], unknown}, denied.AgentIDs)
}

// TestCreateScanCommandsForFullBatch: đúng 100 bản cài, trong đó có bản cũ và bản
// đang quét. Mọi bản hợp lệ đều có lệnh, mỗi lệnh một dòng kiểm toán, và trang Lệnh
// đọc được trọn đợt trong một trang.
func TestCreateScanCommandsForFullBatch(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	ids, groupID := l.scanAgents(t, contract.MaxCommandTargets)
	running, unsupported := ids[10:15], ids[90:]
	for _, id := range running {
		l.createScan(t, id)
	}
	_, err := managementOwnerDB.ExecContext(t.Context(), `UPDATE agent SET supported_commands = '{}' WHERE agent_id = ANY($1::uuid[])`, unsupported)
	require.NoError(t, err)

	actor := commandActor("soc_analyst", groupID)
	req := scanRequest(actor, ids...)
	out, err := l.api.CreateScanCommands(t.Context(), req)
	require.NoError(t, err)
	want := map[string]int{"created": 85, "existing": 5, "unsupported": 10}
	got := map[string]int{}
	for _, target := range out.GetTargets() {
		got[target.GetResult()]++
	}
	require.Equal(t, want, got)
	require.Len(t, commandAudits(t, actor), want["created"])

	page, err := l.api.ListCommands(t.Context(), &am.ListCommandsRequest{Actor: actor, BatchId: req.GetBatchId(), Limit: contract.MaxAdminLimit})
	require.NoError(t, err)
	require.Len(t, page.GetItems(), want["created"])
	require.Empty(t, page.GetNextCursor())
}

// TestCreateScanCommandsRejectsBadRequest: mọi yêu cầu sai khuôn bị từ chối trước
// khi ghi gì; quá trần có mã riêng (LLD 9.3 mục 6.5).
func TestCreateScanCommandsRejectsBadRequest(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	many := make([]string, 300)
	for i := range many {
		many[i] = uuid.NewString()
	}
	one := many[0]
	for _, tc := range []struct {
		name   string
		edit   func(*am.CreateScanCommandsRequest)
		reason string
	}{
		{"101 bản cài", func(r *am.CreateScanCommandsRequest) { r.AgentIds = many[:101] }, "COMMAND_TOO_MANY_TARGETS"},
		{"300 bản cài", func(r *am.CreateScanCommandsRequest) { r.AgentIds = many }, "COMMAND_TOO_MANY_TARGETS"},
		{"không có bản cài", func(r *am.CreateScanCommandsRequest) { r.AgentIds = nil }, "INVALID_REQUEST"},
		{"bản cài trùng nhau", func(r *am.CreateScanCommandsRequest) { r.AgentIds = []string{one, one} }, "INVALID_REQUEST"},
		{"agent_id không là UUID", func(r *am.CreateScanCommandsRequest) { r.AgentIds = []string{"KT-05"} }, "INVALID_REQUEST"},
		{"batch_id rỗng", func(r *am.CreateScanCommandsRequest) { r.BatchId = "" }, "INVALID_REQUEST"},
		{"thiếu kiểu quét", func(r *am.CreateScanCommandsRequest) { r.ScanMode = 0 }, "INVALID_REQUEST"},
		{"hạn dưới 1 giờ", func(r *am.CreateScanCommandsRequest) { r.ExpiresInSeconds = 3599 }, "INVALID_REQUEST"},
		{"hạn trên 7 ngày", func(r *am.CreateScanCommandsRequest) { r.ExpiresInSeconds = 604801 }, "INVALID_REQUEST"},
		{"hạn tràn số khi nhân", func(r *am.CreateScanCommandsRequest) { r.ExpiresInSeconds = 1<<54 + 3600 }, "INVALID_REQUEST"},
		{"alert_id 31 byte", func(r *am.CreateScanCommandsRequest) { r.AlertId = make([]byte, 31) }, "INVALID_REQUEST"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := scanRequest(commandActor("administrator"), one)
			tc.edit(req)
			_, err := l.api.CreateScanCommands(t.Context(), req)
			requireCommandError(t, err, codes.InvalidArgument, tc.reason)
		})
	}
	// Đúng hai biên thì nhận.
	for _, seconds := range []int64{3600, 604800} {
		req := scanRequest(commandActor("administrator"), one)
		req.ExpiresInSeconds = seconds
		_, err := l.api.CreateScanCommands(t.Context(), req)
		require.NoError(t, err)
	}
}

// TestCommandServiceChecksCaller: vai trò được kiểm lại ở Agent Management, và
// mỗi dịch vụ chỉ gọi được RPC của mình (LLD 9.3 mục 6.3, 8).
func TestCommandServiceChecksCaller(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	ids, _ := l.scanAgents(t, 1)
	commandID := l.createScan(t, ids[0])

	reader := commandActor("read_only")
	_, err := l.api.GetCommand(t.Context(), &am.GetCommandRequest{Actor: reader, CommandId: commandID})
	require.NoError(t, err)
	_, err = l.api.ListCommands(t.Context(), &am.ListCommandsRequest{Actor: reader})
	require.NoError(t, err)
	_, err = l.api.CreateScanCommands(t.Context(), scanRequest(reader, ids[0]))
	requireCommandError(t, err, codes.PermissionDenied, "FORBIDDEN")
	_, err = l.api.CancelCommand(t.Context(), &am.CancelCommandRequest{Actor: reader, CommandId: commandID})
	requireCommandError(t, err, codes.PermissionDenied, "FORBIDDEN")

	stranger := commandActor("guest")
	_, err = l.api.GetCommand(t.Context(), &am.GetCommandRequest{Actor: stranger, CommandId: commandID})
	requireCommandError(t, err, codes.PermissionDenied, "FORBIDDEN")
	_, err = l.api.ListCommands(t.Context(), &am.ListCommandsRequest{Actor: stranger})
	requireCommandError(t, err, codes.PermissionDenied, "FORBIDDEN")

	// Huỷ chưa có ở bản này: người có quyền nhận UNIMPLEMENTED và lệnh giữ nguyên.
	_, err = l.api.CancelCommand(t.Context(), &am.CancelCommandRequest{Actor: commandActor("administrator"), CommandId: commandID})
	requireCommandError(t, err, codes.Unimplemented, "")
	require.Equal(t, "pending", l.command(t, commandID).GetState())

	// Bảng quyền theo danh tính mTLS.
	_, err = l.gateway.CreateScanCommands(t.Context(), scanRequest(commandActor("administrator"), ids[0]))
	requireCommandError(t, err, codes.PermissionDenied, "")
	_, err = l.gateway.GetCommand(t.Context(), &am.GetCommandRequest{Actor: reader, CommandId: commandID})
	requireCommandError(t, err, codes.PermissionDenied, "")
	_, err = l.api.FetchCommands(t.Context(), &am.FetchCommandsRequest{})
	requireCommandError(t, err, codes.PermissionDenied, "")
}

// TestCreateScanCommandsReplaysBatch: gửi lại cùng yêu cầu sau lỗi mạng nhận
// đúng câu trả lời cũ, không thêm lệnh hay kiểm toán (LLD 9.3 mục 4.2).
func TestCreateScanCommandsReplaysBatch(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	ids, _ := l.scanAgents(t, 3)
	actor := commandActor("administrator")
	req := scanRequest(actor, ids[0], uuid.NewString(), ids[1])

	// Bốn lần gửi song song: một lần tạo, ba lần chờ rồi đọc kết quả của nó.
	replies := make([]*am.CreateScanCommandsResponse, 4)
	errs := make([]error, len(replies))
	var wait sync.WaitGroup
	for i := range replies {
		wait.Go(func() { replies[i], errs[i] = l.api.CreateScanCommands(t.Context(), req) })
	}
	wait.Wait()
	for i := range replies {
		require.NoError(t, errs[i])
		require.True(t, proto.Equal(replies[0], replies[i]), "lần gửi %d: %v", i, replies[i])
	}
	require.Equal(t, "created", replies[0].GetTargets()[0].GetResult())
	require.Equal(t, 2, countRows(t, managementOwnerDB, `SELECT count(*) FROM agent_command WHERE batch_id = $1`, req.GetBatchId()))
	require.Len(t, commandAudits(t, actor), 3, "hai lệnh và một dòng ngoài phạm vi, không lặp theo lần gửi")

	conflict := func(edit func(*am.CreateScanCommandsRequest)) {
		t.Helper()
		changed := proto.CloneOf(req)
		edit(changed)
		_, err := l.api.CreateScanCommands(t.Context(), changed)
		requireCommandError(t, err, codes.AlreadyExists, "COMMAND_BATCH_CONFLICT")
	}
	conflict(func(r *am.CreateScanCommandsRequest) { r.Actor.UserId = uuid.NewString() })
	conflict(func(r *am.CreateScanCommandsRequest) { r.AgentIds = append(r.AgentIds, ids[2]) })
	conflict(func(r *am.CreateScanCommandsRequest) { r.ScanMode = uplink.ScanMode_SCAN_MODE_FULL })
	conflict(func(r *am.CreateScanCommandsRequest) { r.ExpiresInSeconds = 3600 })
	conflict(func(r *am.CreateScanCommandsRequest) { r.AlertId = make([]byte, 32) })
	require.Len(t, commandAudits(t, actor), 3)
}

// TestCreateScanCommandsConcurrently: hai người bấm cùng lúc cho một Máy chỉ tạo
// một lệnh, và hai yêu cầu chung 50 Máy ngược thứ tự không khoá chéo nhau
// (LLD 9.3 mục 4.2, 4.3).
func TestCreateScanCommandsConcurrently(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	const rounds, machines = 10, 50
	ids, _ := l.scanAgents(t, rounds*machines)
	for round := range rounds {
		forward := ids[round*machines : (round+1)*machines]
		backward := slices.Clone(forward)
		slices.Reverse(backward)
		start := make(chan struct{})
		var wait sync.WaitGroup
		replies := make([]*am.CreateScanCommandsResponse, 2)
		errs := make([]error, 2)
		for i, order := range [][]string{forward, backward} {
			wait.Go(func() {
				<-start
				replies[i], errs[i] = l.api.CreateScanCommands(t.Context(), scanRequest(commandActor("administrator"), order...))
			})
		}
		close(start)
		wait.Wait()
		require.NoError(t, errs[0], "vòng %d", round)
		require.NoError(t, errs[1], "vòng %d", round)
		// Mỗi Máy: một bên tạo, bên kia nhận đúng lệnh đó.
		first := make(map[string]*am.CommandTarget, machines)
		for _, target := range replies[0].GetTargets() {
			first[target.GetAgentId()] = target
		}
		for _, target := range replies[1].GetTargets() {
			other := first[target.GetAgentId()]
			require.Equal(t, other.GetCommandId(), target.GetCommandId())
			require.ElementsMatch(t, []string{"created", "existing"}, []string{other.GetResult(), target.GetResult()})
		}
	}
	require.Equal(t, rounds*machines, countRows(t, managementOwnerDB, `SELECT count(*) FROM agent_command WHERE agent_id = ANY($1::uuid[])`, ids))
}

// TestCreateScanCommandsNeedsAudit: không ghi được kiểm toán thì trả UNAVAILABLE
// và không có lệnh nào; gửi lại cùng đợt sau khi kho lành thì tạo được
// (LLD 9.3 mục 10.1, 10.2).
func TestCreateScanCommandsNeedsAudit(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	ids, _ := l.scanAgents(t, 2)
	actor := commandActor("administrator")
	req := scanRequest(actor, ids...)
	restore := blockCommandAudit(t, actor)
	_, err := l.api.CreateScanCommands(t.Context(), req)
	requireCommandError(t, err, codes.Unavailable, "SERVICE_UNAVAILABLE")
	require.Zero(t, countRows(t, managementOwnerDB, `SELECT count(*) FROM agent_command WHERE agent_id = ANY($1::uuid[])`, ids))
	require.Zero(t, countRows(t, managementOwnerDB, `SELECT count(*) FROM agent_command_batch WHERE batch_id = $1`, req.GetBatchId()))

	restore()
	out, err := l.api.CreateScanCommands(t.Context(), req)
	require.NoError(t, err)
	for _, target := range out.GetTargets() {
		require.Equal(t, "created", target.GetResult())
	}
}

// TestCreateScanCommandsClosesExpired: lệnh quá hạn mà lượt quét chưa tới không
// chặn lệnh mới: Chờ gửi thành Hết hạn, Đã gửi thành Không rõ kết quả (Đ5). Người
// ngoài nhóm không làm lệnh của nhóm khác đổi trạng thái.
func TestCreateScanCommandsClosesExpired(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	ids, groupID := l.scanAgents(t, 2)
	_, otherGroup := l.scanAgents(t, 1)
	pending, sent := l.createScan(t, ids[0]), l.createScan(t, ids[1])
	_, err := managementOwnerDB.ExecContext(t.Context(), `
		UPDATE agent_command SET state = 'sent', sent_at = created_at WHERE command_id = $1`, sent)
	require.NoError(t, err)
	l.clock.forward(25 * time.Hour) // Hạn của hai lệnh là 24 giờ.

	out, err := l.api.CreateScanCommands(t.Context(), scanRequest(commandActor("soc_analyst", otherGroup), ids...))
	require.NoError(t, err)
	for _, target := range out.GetTargets() {
		require.Equal(t, "out_of_scope", target.GetResult())
	}
	require.Equal(t, "pending", l.command(t, pending).GetState())
	require.Equal(t, "sent", l.command(t, sent).GetState())

	out, err = l.api.CreateScanCommands(t.Context(), scanRequest(commandActor("soc_analyst", groupID), ids...))
	require.NoError(t, err)
	for _, target := range out.GetTargets() {
		require.Equal(t, "created", target.GetResult())
	}
	require.Equal(t, "expired", l.command(t, pending).GetState())
	require.NotNil(t, l.command(t, pending).GetEndedAt())
	require.Equal(t, "unknown", l.command(t, sent).GetState())
	require.Empty(t, l.command(t, sent).GetReason())
}
