package integration

import (
	"encoding/hex"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
)

// Khôi phục tệp cách ly (LLD 9.4 mục 6.1, 6.2), trên PostgreSQL thật. Bài thử đóng vai API Gateway, Agent Gateway và Agent.

// fetchTurn gọi FetchCommands một lần cho phiên g và trả cả more.
func (l *commandLab) fetchTurn(t *testing.T, g *gatewayCaller) *am.FetchCommandsResponse {
	t.Helper()
	out, err := l.gateway.FetchCommands(t.Context(), &am.FetchCommandsRequest{GatewayInstanceId: g.instance, Session: g.session})
	require.NoError(t, err)
	return out
}

// TestQuarantineRestoreWaitsForException: lệnh khôi phục chỉ gửi được sau khi Agent báo đang dùng đúng danh sách ngoại lệ mới
// nhất, ở cả ba chỗ hỏi lệnh; more không tính lệnh còn chờ, nên Gateway hỏi đúng một lần rồi đợi báo cáo.
func TestQuarantineRestoreWaitsForException(t *testing.T) {
	t.Parallel()
	l := startQuarantineLab(t)
	id, _ := enrolledAgent(t, l.lab, l.createToken(t, 1))
	g := l.asGateway(t, "gateway-khoi-phuc", id, newQueueEpoch())
	openScanSession(t, g, scanKind, restoreKind)
	declareRestore(t, id.AgentID)
	sum := contentHash("hoadon.dll")
	hold(t, id.AgentID, "q-1", sum)

	actor := commandActor("soc_analyst")
	req := restoreRequest(actor, id.AgentID, "q-1")
	req.AlertId = contentHash("cảnh báo")
	out, err := l.files.RestoreQuarantineItem(t.Context(), req)
	require.NoError(t, err)
	require.False(t, out.GetExisting())
	require.Equal(t, []string{hex.EncodeToString(sum)}, allowed(t, id.AgentID), "ngoại lệ có trong danh sách cùng lúc với lệnh")

	command := l.command(t, out.GetCommandId())
	require.Equal(t, []string{"restore", "", "pending", "lan"}, []string{command.GetKind(), command.GetScanMode(), command.GetState(), command.GetCreatedByName()})
	require.Equal(t, 24*time.Hour, command.GetExpiresAt().AsTime().Sub(command.GetCreatedAt().AsTime()))
	require.Equal(t, req.GetAlertId(), command.GetAlertId())
	target := command.GetRestore()
	require.Equal(t, []string{"q-1", "q-1.dll", `C:\KeToan\bin\q-1.dll`}, []string{target.GetItemId(), target.GetFileName(), target.GetPath()})
	require.Equal(t, sum, target.GetSha256())
	audits := quarantineAudits(t, actor)
	require.Len(t, audits, 1)
	require.JSONEq(t, `{"agent_id":"`+id.AgentID+`","item_id":"q-1","sha256":"`+hex.EncodeToString(sum)+`","file_name":"q-1.dll",
		"path":"C:\\KeToan\\bin\\q-1.dll","expires_at":"`+command.GetExpiresAt().AsTime().Format(time.RFC3339)+`","alert_id":"`+hex.EncodeToString(req.GetAlertId())+`"}`, audits[0].Details)
	require.Equal(t, quarantineAudit{"quarantine.restore", "quarantine", out.GetCommandId(), "success", "", audits[0].Details}, audits[0])

	// Agent chưa nhận danh sách mới: không nơi nào coi lệnh là gửi được, dù lệnh quét tạo cùng lúc vẫn đi.
	notYet := func(why string) {
		t.Helper()
		got, _ := waiting(t, g)
		require.False(t, got, why)
		turn := l.fetchTurn(t, g)
		require.Empty(t, turn.GetCommands(), why)
		require.False(t, turn.GetMore(), "%s: hỏi lại ngay cũng không có gì", why)
		require.Equal(t, "pending", l.command(t, out.GetCommandId()).GetState(), why)
	}
	notYet("chưa báo")
	execOwner(t, `UPDATE agent_policy SET applied_digest = NULL, failed_digest = e.digest, failure = 'storage'
		FROM agent_exception_target e WHERE e.agent_id = agent_policy.agent_id AND agent_policy.agent_id = $1 AND section = 'file_exceptions'`, id.AgentID)
	notYet("Agent không ghi được danh sách")
	scan := l.createScan(t, id.AgentID)
	turn := l.fetchTurn(t, g)
	require.Len(t, turn.GetCommands(), 1)
	require.Equal(t, scan, turn.GetCommands()[0].GetCommandId())
	require.False(t, turn.GetMore(), "lệnh khôi phục còn chờ không được tính, nếu không Gateway quay vòng mãi")

	// Agent báo đã dùng danh sách mới. Thông báo agent.downlink có mất thì lần đối chiếu vẫn thấy lệnh.
	applyExceptions(t, id.AgentID)
	got, _ := waiting(t, g)
	require.True(t, got)
	turn = l.fetchTurn(t, g)
	require.Len(t, turn.GetCommands(), 2, "lệnh khôi phục, và lệnh quét chưa có xác nhận được gửi lại")
	frame := turn.GetCommands()[0]
	require.Equal(t, out.GetCommandId(), frame.GetCommandId(), "lệnh chưa gửi đi trước")
	require.Equal(t, "q-1", frame.GetRestore().GetItemId())
	require.Equal(t, sum, frame.GetRestore().GetSha256())
	require.Equal(t, command.GetExpiresAt().AsTime().UnixMilli(), frame.GetExpiresAtUnixMs())
	require.Equal(t, "sent", l.command(t, out.GetCommandId()).GetState())

	// Danh sách đổi tiếp vì một tệp khác: phải chờ báo cáo mới, dù lệnh đầu đã gửi.
	hold(t, id.AgentID, "q-2", contentHash("tệp khác"))
	l.restore(t, id.AgentID, "q-2")
	turn = l.fetchTurn(t, g)
	require.Len(t, turn.GetCommands(), 1)
	require.NotNil(t, turn.GetCommands()[0].GetScan())

	// Agent lùi về bản không biết khôi phục: khai mục ngoại lệ mà không nhận loại lệnh thì cũng không gửi.
	applyExceptions(t, id.AgentID)
	execOwner(t, `UPDATE agent SET supported_commands = '{1}' WHERE agent_id = $1`, id.AgentID)
	for _, command := range l.fetchTurn(t, g).GetCommands() {
		require.Nil(t, command.GetRestore())
	}
}

// TestQuarantineRestoreWithoutReportExpires: Agent không bao giờ báo đã nhận danh sách thì lệnh đứng ở Chờ gửi tới hết hạn, và
// ngoại lệ bị gỡ.
func TestQuarantineRestoreWithoutReportExpires(t *testing.T) {
	t.Parallel()
	l := startQuarantineLab(t)
	ids, _ := l.restoreAgents(t, 1)
	sum := contentHash("tệp chờ")
	hold(t, ids[0], "q-1", sum)
	commandID := l.restore(t, ids[0], "q-1")
	require.NoError(t, l.sweeper.Sweep(t.Context()))
	require.Equal(t, []string{hex.EncodeToString(sum)}, allowed(t, ids[0]), "lệnh còn chờ thì ngoại lệ còn")

	// Quá hạn, chưa lượt quét hạn nào tới: người bấm lại được một lệnh mới, lệnh cũ Hết hạn.
	l.clock.forward(25 * time.Hour)
	second := l.restore(t, ids[0], "q-1")
	require.Equal(t, "expired", l.command(t, commandID).GetState())
	finishCommand(t, second, "expired")
	require.Empty(t, l.exceptions(t, ids[0]), "trang coi là không còn ngay, chưa cần vòng quét")
	l.settle(t, ids[0])
}

// TestQuarantineRestoreInTurns: 45 tệp khôi phục lúc Máy tắt; Máy nối lại thì lệnh đi theo lượt tối đa 20, đủ 45, mỗi lệnh một
// lần (việc mở 3 của LLD 9.3).
func TestQuarantineRestoreInTurns(t *testing.T) {
	t.Parallel()
	const files = 45
	l := startQuarantineLab(t)
	id, _ := enrolledAgent(t, l.lab, l.createToken(t, 1))
	g := l.asGateway(t, "gateway-luot", id, newQueueEpoch())
	openScanSession(t, g, scanKind, restoreKind)
	declareRestore(t, id.AgentID)
	created := map[string]bool{}
	for i := range files {
		item := fmt.Sprintf("q-%02d", i)
		hold(t, id.AgentID, item, contentHash(item))
		created[l.restore(t, id.AgentID, item)] = true
		l.clock.forward(time.Second)
	}
	require.Len(t, allowed(t, id.AgentID), files)
	applyExceptions(t, id.AgentID)

	turns := 0
	var order []string         // Mục của các lệnh gửi lần đầu, theo thứ tự nhận.
	sentIn := map[string]int{} // Lượt gần nhất đã gửi từng mục.
	for more := true; more; turns++ {
		turn := l.fetchTurn(t, g)
		require.LessOrEqual(t, len(turn.GetCommands()), 20)
		resent := false
		for _, command := range turn.GetCommands() {
			item := command.GetRestore().GetItemId()
			require.Equal(t, contentHash(item), command.GetRestore().GetSha256())
			sentIn[item] = turns
			if !created[command.GetCommandId()] {
				resent = true // Lượt cuối còn chỗ thì gửi lại lệnh chưa có xác nhận; Agent bỏ trùng theo mã lệnh.
				continue
			}
			require.False(t, resent, "lệnh chưa gửi đi trước lệnh gửi lại")
			delete(created, command.GetCommandId())
			order = append(order, item)
		}
		more = turn.GetMore()
		l.clock.forward(time.Second)
	}
	require.Equal(t, 3, turns)
	require.Empty(t, created, "đủ 45 lệnh")
	require.IsIncreasing(t, order, "tạo trước gửi trước")
	// Chưa có xác nhận nào: lượt sau gửi lại 20 lệnh lâu chưa gửi nhất, và không báo còn.
	turn := l.fetchTurn(t, g)
	require.Len(t, turn.GetCommands(), 20)
	last := 0
	for _, command := range turn.GetCommands() {
		sent := sentIn[command.GetRestore().GetItemId()]
		require.GreaterOrEqual(t, sent, last)
		require.Less(t, sent, 2, "lượt thứ ba vừa gửi xong nên chưa tới lượt gửi lại")
		last = sent
	}
	require.False(t, turn.GetMore())
}

// TestQuarantineRestoreRefusals: mọi lý do không khôi phục được có mã riêng, để lại một dòng kiểm toán thất bại và không đổi gì.
func TestQuarantineRestoreRefusals(t *testing.T) {
	t.Parallel()
	l := startQuarantineLab(t)
	ids, groupID := l.restoreAgents(t, 7)
	normal, revoked, replaced, noKind, noSection, full, expired := ids[0], ids[1], ids[2], ids[3], ids[4], ids[5], ids[6]
	for _, id := range ids {
		hold(t, id, "q-1", contentHash("một tệp"))
	}
	hold(t, normal, "khong-ma-bam", nil)
	hold(t, normal, "da-roi", contentHash("đã về"))
	execOwner(t, `UPDATE agent_quarantine_item SET present = false WHERE agent_id = $1 AND item_id = 'da-roi'`, normal)
	l.revoke(t, revoked)
	execOwner(t, `UPDATE agent SET lifecycle = 'replaced', replaced_by = $2 WHERE agent_id = $1`, replaced, normal)
	execOwner(t, `UPDATE agent_certificate SET not_after = now() - interval '1 hour' WHERE agent_id = $1`, expired)
	execOwner(t, `UPDATE agent SET supported_commands = '{1}' WHERE agent_id = $1`, noKind)
	execOwner(t, `UPDATE agent_policy SET supported = false WHERE agent_id = $1 AND section = 'file_exceptions'`, noSection)
	// 1.000 ngoại lệ đang hiệu lực, có cả nội dung "tệp 1".
	execOwner(t, `
		INSERT INTO agent_file_exception (command_id, agent_id, item_id, sha256, file_name, created_at, created_by, created_by_name)
		SELECT gen_random_uuid(), $1, 'cu-' || n, sha256(convert_to('tệp ' || n, 'UTF8')), 'cu.dll', now(), gen_random_uuid(), 'lan' FROM generate_series(1, 1000) AS n`, full)
	hold(t, full, "q-trung", contentHash("tệp 1"))

	for _, tc := range []struct {
		name            string
		agentID, itemID string
		groups          []string // Phạm vi của người gọi; rỗng là toàn bộ.
		code            codes.Code
		reason          string
	}{
		{"không có mã băm", normal, "khong-ma-bam", nil, codes.FailedPrecondition, "RESTORE_NO_HASH"},
		{"tệp đã rời khu cách ly", normal, "da-roi", nil, codes.NotFound, "NOT_FOUND"},
		{"chưa từng thấy mục", normal, "q-khac", nil, codes.NotFound, "NOT_FOUND"},
		{"bản cài không có thật", uuid.NewString(), "q-1", nil, codes.NotFound, "NOT_FOUND"},
		{"bản cài ngoài phạm vi", normal, "q-1", []string{uuid.NewString()}, codes.NotFound, "NOT_FOUND"},
		{"chứng chỉ đã thu hồi", revoked, "q-1", nil, codes.FailedPrecondition, "AGENT_ENDED"},
		{"chứng chỉ hết hạn", expired, "q-1", nil, codes.FailedPrecondition, "AGENT_ENDED"},
		{"bản cài đã bị thay", replaced, "q-1", []string{groupID}, codes.FailedPrecondition, "AGENT_ENDED"},
		{"không khai loại lệnh", noKind, "q-1", nil, codes.FailedPrecondition, "AGENT_UNSUPPORTED"},
		{"không khai mục ngoại lệ", noSection, "q-1", nil, codes.FailedPrecondition, "AGENT_UNSUPPORTED"},
		{"ngoại lệ thứ 1.001", full, "q-1", nil, codes.FailedPrecondition, "FILE_EXCEPTION_LIMIT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			actor := commandActor("soc_analyst", tc.groups...)
			req := restoreRequest(actor, tc.agentID, tc.itemID)
			_, err := l.files.RestoreQuarantineItem(t.Context(), req)
			requireCommandError(t, err, tc.code, tc.reason)
			audits := quarantineAudits(t, actor)
			require.Len(t, audits, 1)
			require.JSONEq(t, `{"agent_id":"`+tc.agentID+`","item_id":"`+tc.itemID+`"}`, audits[0].Details)
			require.Equal(t, quarantineAudit{"quarantine.restore", "quarantine", "", "failure", tc.reason, audits[0].Details}, audits[0])
			require.Zero(t, countRows(t, managementOwnerDB, `SELECT count(*) FROM agent_command WHERE agent_id = $1`, tc.agentID))
			require.Zero(t, countRows(t, managementOwnerDB, `SELECT count(*) FROM agent_command_batch WHERE batch_id = $1`, req.GetBatchId()))
			require.Empty(t, allowed(t, tc.agentID))
		})
	}
	// Trang Máy biết trước bản cài nào không khôi phục được để tắt nút.
	for id, want := range map[string]bool{normal: true, full: true, revoked: false, replaced: false, noKind: false, noSection: false, expired: false} {
		page := l.page(t, &am.ListQuarantineItemsRequest{Actor: commandActor("read_only"), AgentId: id})
		require.Equal(t, want, page.GetCanRestore())
		require.NotEmpty(t, page.GetItems(), "bản cài đã kết thúc vẫn xem được")
	}
	// Đang ở đúng trần mà nội dung đã được phép sẵn: không thêm mã nào nên vẫn khôi phục được.
	l.restore(t, full, "q-trung")
	require.Len(t, allowed(t, full), 1000)

	for name, edit := range map[string]func(*am.RestoreQuarantineItemRequest){
		"batch_id không là UUID":  func(r *am.RestoreQuarantineItemRequest) { r.BatchId = "7f3a" },
		"agent_id không là UUID":  func(r *am.RestoreQuarantineItemRequest) { r.AgentId = "KT-05" },
		"thiếu item_id":           func(r *am.RestoreQuarantineItemRequest) { r.ItemId = "" },
		"item_id có ký tự lạ":     func(r *am.RestoreQuarantineItemRequest) { r.ItemId = "q\x00" },
		"hạn dưới 1 giờ":          func(r *am.RestoreQuarantineItemRequest) { r.ExpiresInSeconds = 3599 },
		"hạn trên 7 ngày":         func(r *am.RestoreQuarantineItemRequest) { r.ExpiresInSeconds = 604801 },
		"alert_id không đủ byte":  func(r *am.RestoreQuarantineItemRequest) { r.AlertId = make([]byte, 31) },
		"batch_id rỗng dạng UUID": func(r *am.RestoreQuarantineItemRequest) { r.BatchId = uuid.Nil.String() },
	} {
		t.Run(name, func(t *testing.T) {
			req := restoreRequest(commandActor("administrator"), normal, "q-1")
			edit(req)
			_, err := l.files.RestoreQuarantineItem(t.Context(), req)
			requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST")
		})
	}
}

// TestQuarantineRestoreReplaysAndReusesOpenCommand: gửi lại cùng yêu cầu nhận kết quả cũ; người thứ hai nhận lệnh đang mở; lệnh
// đang mở mà ngoại lệ đã bị gỡ thì ngoại lệ được bật lại (LLD 9.4 mục 6.2 bước 1, 4).
func TestQuarantineRestoreReplaysAndReusesOpenCommand(t *testing.T) {
	t.Parallel()
	l := startQuarantineLab(t)
	ids, _ := l.restoreAgents(t, 1)
	agentID, sum := ids[0], contentHash("hoadon.dll")
	hold(t, agentID, "q-1", sum)
	hold(t, agentID, "q-2", contentHash("khác"))

	actor := commandActor("administrator")
	req := restoreRequest(actor, agentID, "q-1")
	first, err := l.files.RestoreQuarantineItem(t.Context(), req)
	require.NoError(t, err)
	// Tệp đã về chỗ cũ trước khi Console gửi lại: vẫn nhận câu trả lời cũ, không phải "không tìm thấy".
	execOwner(t, `UPDATE agent_quarantine_item SET present = false WHERE agent_id = $1 AND item_id = 'q-1'`, agentID)
	again, err := l.files.RestoreQuarantineItem(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, first.GetCommandId(), again.GetCommandId())
	require.False(t, again.GetExisting())
	require.Len(t, quarantineAudits(t, actor), 1, "gửi lại không ghi thêm")
	execOwner(t, `UPDATE agent_quarantine_item SET present = true WHERE agent_id = $1 AND item_id = 'q-1'`, agentID)

	scanBatch := scanRequest(actor, agentID)
	_, err = l.api.CreateScanCommands(t.Context(), scanBatch)
	require.NoError(t, err)
	for name, edit := range map[string]func(*am.RestoreQuarantineItemRequest){
		"tệp khác":             func(r *am.RestoreQuarantineItemRequest) { r.ItemId = "q-2" },
		"hạn khác":             func(r *am.RestoreQuarantineItemRequest) { r.ExpiresInSeconds = 3600 },
		"người khác":           func(r *am.RestoreQuarantineItemRequest) { r.Actor = commandActor("administrator") },
		"mã của một đợt quét":  func(r *am.RestoreQuarantineItemRequest) { r.BatchId = scanBatch.GetBatchId() },
		"dẫn từ cảnh báo khác": func(r *am.RestoreQuarantineItemRequest) { r.AlertId = make([]byte, 32) },
	} {
		t.Run(name, func(t *testing.T) {
			changed := restoreRequest(actor, agentID, "q-1")
			changed.BatchId = req.GetBatchId()
			edit(changed)
			_, err := l.files.RestoreQuarantineItem(t.Context(), changed)
			requireCommandError(t, err, codes.AlreadyExists, "COMMAND_BATCH_CONFLICT")
		})
	}

	// Người thứ hai bấm cùng tệp: nhận lệnh đang mở, gửi lại cũng vậy, không có dòng kiểm toán vì không gì đổi.
	other := commandActor("soc_analyst")
	second := restoreRequest(other, agentID, "q-1")
	for range 2 {
		out, err := l.files.RestoreQuarantineItem(t.Context(), second)
		require.NoError(t, err)
		require.True(t, out.GetExisting())
		require.Equal(t, first.GetCommandId(), out.GetCommandId())
	}
	require.Empty(t, quarantineAudits(t, other))

	// Lệnh đã giao cho Agent rồi có người gỡ ngoại lệ, sau đó người khác lại muốn có tệp.
	finishCommand(t, first.GetCommandId(), "sent")
	require.NoError(t, l.remove(t, actor, agentID, sum))
	require.Empty(t, allowed(t, agentID))
	out, err := l.files.RestoreQuarantineItem(t.Context(), restoreRequest(other, agentID, "q-1"))
	require.NoError(t, err)
	require.True(t, out.GetExisting())
	require.Equal(t, []string{hex.EncodeToString(sum)}, allowed(t, agentID))
	audits := quarantineAudits(t, other)
	require.Len(t, audits, 1, "cho phép lại một mã đã bị gỡ là một thao tác phải tra được")
	require.Equal(t, first.GetCommandId(), audits[0].ObjectID)
	require.Contains(t, audits[0].Details, `"existing": true`)
}

// TestQuarantineRestoreNeedsAudit: không ghi được kiểm toán thì khôi phục và gỡ trả 503 và không gì đổi (LLD 9.4 mục 11).
func TestQuarantineRestoreNeedsAudit(t *testing.T) {
	t.Parallel()
	l := startQuarantineLab(t)
	ids, _ := l.restoreAgents(t, 1)
	agentID, sum := ids[0], contentHash("một tệp")
	hold(t, agentID, "q-1", sum)
	actor := commandActor("administrator")
	recover := blockCommandAudit(t, actor)
	req := restoreRequest(actor, agentID, "q-1")
	_, err := l.files.RestoreQuarantineItem(t.Context(), req)
	requireCommandError(t, err, codes.Unavailable, "SERVICE_UNAVAILABLE")
	require.Empty(t, allowed(t, agentID))
	require.Zero(t, countRows(t, managementOwnerDB, `SELECT count(*) FROM agent_command WHERE agent_id = $1`, agentID))

	commandID := l.restore(t, agentID, "q-1")
	requireCommandError(t, l.remove(t, actor, agentID, sum), codes.Unavailable, "SERVICE_UNAVAILABLE")
	require.Equal(t, "pending", l.command(t, commandID).GetState())
	require.Equal(t, []string{hex.EncodeToString(sum)}, allowed(t, agentID))
	recover()
	require.NoError(t, l.remove(t, actor, agentID, sum))
	require.Equal(t, "cancelled", l.command(t, commandID).GetState())
}

// TestQuarantineCommandsInCommandList: trang Lệnh chỉ thấy lệnh khôi phục khi hỏi rõ, để API Gateway bản cũ không nhận loại lệnh nó
// không biết (LLD 9.4 mục 8.3).
func TestQuarantineCommandsInCommandList(t *testing.T) {
	t.Parallel()
	l := startQuarantineLab(t)
	ids, groupID := l.restoreAgents(t, 1)
	hold(t, ids[0], "q-1", contentHash("một tệp"))
	scan := l.createScan(t, ids[0])
	l.clock.forward(time.Minute)
	restore := l.restore(t, ids[0], "q-1")
	actor := commandActor("read_only", groupID)
	list := func(kinds ...string) []string {
		t.Helper()
		return l.listIDs(t, &am.ListCommandsRequest{Actor: actor, Kinds: kinds, Limit: 1}, nil)
	}
	require.Equal(t, []string{scan}, list(), "vắng là chỉ lệnh quét")
	require.Equal(t, []string{scan}, list("scan"))
	require.Equal(t, []string{restore}, list("restore"))
	require.Equal(t, []string{restore, scan}, list("scan", "restore", "scan"), "đi qua hai trang, mới tạo trước")
	_, err := l.api.ListCommands(t.Context(), &am.ListCommandsRequest{Actor: actor, Kinds: []string{"isolate"}})
	requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST")
	page, err := l.api.ListCommands(t.Context(), &am.ListCommandsRequest{Actor: actor, Kinds: []string{"scan", "restore"}, Limit: 1})
	require.NoError(t, err)
	_, err = l.api.ListCommands(t.Context(), &am.ListCommandsRequest{Actor: actor, Limit: 1, Cursor: page.GetNextCursor()})
	requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST")

	command := l.command(t, scan)
	require.Nil(t, command.GetRestore())
	require.Equal(t, "quick", command.GetScanMode())
	// Huỷ lệnh khôi phục đi đường huỷ lệnh chung, và ngoại lệ được gỡ.
	cancelled, err := l.cancel(t, commandActor("soc_analyst", groupID), restore)
	require.NoError(t, err)
	require.Equal(t, "cancelled", cancelled.GetState())
	require.Equal(t, "q-1.dll", cancelled.GetRestore().GetFileName())
	l.settle(t, ids[0])
}

// TestQuarantineScopeAndRoles: cả bốn tuyến kiểm lại vai trò và phạm vi nhóm hiện tại; dò bản cài của nhóm khác để lại dấu
// (LLD 9.4 mục 9). Ngoại lệ ở lại khi Máy chuyển nhóm (Q28).
func TestQuarantineScopeAndRoles(t *testing.T) {
	t.Parallel()
	l := startQuarantineLab(t)
	ids, groupID := l.restoreAgents(t, 1)
	_, otherGroup := l.restoreAgents(t, 1)
	agentID, sum := ids[0], contentHash("một tệp")
	hold(t, agentID, "q-1", sum)
	l.restore(t, agentID, "q-1")

	calls := map[string]func(*am.AdminActor, string) error{
		"quarantine.read": func(actor *am.AdminActor, id string) error {
			_, err := l.files.ListQuarantineItems(t.Context(), &am.ListQuarantineItemsRequest{Actor: actor, AgentId: id})
			return err
		},
		"quarantine.read ngoại lệ": func(actor *am.AdminActor, id string) error {
			_, err := l.files.ListFileExceptions(t.Context(), &am.ListFileExceptionsRequest{Actor: actor, AgentId: id})
			return err
		},
		"quarantine.restore": func(actor *am.AdminActor, id string) error {
			_, err := l.files.RestoreQuarantineItem(t.Context(), restoreRequest(actor, id, "q-1"))
			return err
		},
		"file_exception.remove": func(actor *am.AdminActor, id string) error { return l.remove(t, actor, id, sum) },
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			reads := name[:len("quarantine.read")] == "quarantine.read"
			reader := commandActor("read_only", groupID)
			if reads {
				require.NoError(t, call(reader, agentID))
			} else {
				requireCommandError(t, call(reader, agentID), codes.PermissionDenied, "FORBIDDEN")
			}
			requireCommandError(t, call(commandActor("guest"), agentID), codes.PermissionDenied, "FORBIDDEN")
			requireCommandError(t, call(commandActor("administrator"), "KT-05"), codes.InvalidArgument, "INVALID_REQUEST")

			outside := commandActor("soc_analyst", otherGroup)
			requireCommandError(t, call(outside, agentID), codes.NotFound, "NOT_FOUND")
			requireCommandError(t, call(outside, uuid.NewString()), codes.NotFound, "NOT_FOUND")
			audits := quarantineAudits(t, outside)
			require.Len(t, audits, 2, "không có thật và ngoài phạm vi để lại dấu như nhau")
			for _, audit := range audits {
				require.Equal(t, []string{"failure", "NOT_FOUND"}, []string{audit.Outcome, audit.Reason})
			}
			if reads {
				require.Equal(t, "quarantine.read", audits[0].Action)
				blockCommandAudit(t, outside)
				requireCommandError(t, call(outside, agentID), codes.Unavailable, "SERVICE_UNAVAILABLE")
			}
		})
	}
	// Bảng quyền mTLS: Agent Gateway không gọi được tuyến nào của dịch vụ này.
	_, err := am.NewAgentQuarantineServiceClient(l.agentManagement).ListQuarantineItems(t.Context(), &am.ListQuarantineItemsRequest{})
	requireCommandError(t, err, codes.PermissionDenied, "")
	requireCommandError(t, l.remove(t, commandActor("administrator"), agentID, sum[:31]), codes.InvalidArgument, "INVALID_REQUEST")

	require.Equal(t, []string{hex.EncodeToString(sum)}, l.exceptions(t, agentID))
	execOwner(t, `UPDATE agent SET group_id = $2 WHERE agent_id = $1`, agentID, otherGroup)
	require.NoError(t, calls["quarantine.read"](commandActor("read_only", otherGroup), agentID))
	requireCommandError(t, calls["quarantine.read"](commandActor("read_only", groupID), agentID), codes.NotFound, "NOT_FOUND")
	require.Equal(t, []string{hex.EncodeToString(sum)}, l.exceptions(t, agentID), "chuyển nhóm thì ngoại lệ còn")
	require.Equal(t, []string{hex.EncodeToString(sum)}, allowed(t, agentID))
}

// TestQuarantineExceptionPages: mỗi nội dung một dòng, lấy lần khôi phục gần nhất; trang sau không lặp không sót; cursor gắn với
// đúng danh sách và đúng bản cài.
func TestQuarantineExceptionPages(t *testing.T) {
	t.Parallel()
	l := startQuarantineLab(t)
	ids, _ := l.restoreAgents(t, 2)
	var want []string // Mới nhất trước.
	for i := range 5 {
		item := fmt.Sprintf("q-%d", i)
		hold(t, ids[0], item, contentHash(item))
		l.restore(t, ids[0], item)
		l.clock.forward(time.Second)
		want = append([]string{hex.EncodeToString(contentHash(item))}, want...)
	}
	// Tệp thứ sáu có cùng nội dung với tệp đầu: vẫn năm dòng, và dòng đó lên đầu với tên mới.
	hold(t, ids[0], "q-moi", contentHash("q-0"))
	last := l.restore(t, ids[0], "q-moi")
	want = append(want[4:], want[:4]...)

	actor := commandActor("read_only")
	list := func(agentID, cursor string) (*am.ListFileExceptionsResponse, error) {
		return l.files.ListFileExceptions(t.Context(), &am.ListFileExceptionsRequest{Actor: actor, AgentId: agentID, Limit: 2, Cursor: cursor})
	}
	var got []string
	first, err := list(ids[0], "")
	require.NoError(t, err)
	require.Equal(t, []string{"q-moi.dll", last, "pending", "lan"}, []string{
		first.GetItems()[0].GetFileName(), first.GetItems()[0].GetCommandId(), first.GetItems()[0].GetCommandState(), first.GetItems()[0].GetCreatedByName()})
	for page := first; ; {
		for _, item := range page.GetItems() {
			got = append(got, hex.EncodeToString(item.GetSha256()))
		}
		if page.GetNextCursor() == "" {
			break
		}
		page, err = list(ids[0], page.GetNextCursor())
		require.NoError(t, err)
	}
	require.Equal(t, want, got)

	_, err = list(ids[1], first.GetNextCursor())
	requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST")
	_, err = list(ids[0], "!!!")
	requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST")
	_, err = l.files.ListQuarantineItems(t.Context(), &am.ListQuarantineItemsRequest{Actor: actor, AgentId: ids[0], Cursor: first.GetNextCursor()})
	requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST")
	_, err = l.files.ListFileExceptions(t.Context(), &am.ListFileExceptionsRequest{Actor: actor, AgentId: ids[0], Limit: 101})
	requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST")
}
