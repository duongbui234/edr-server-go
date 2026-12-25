package integration

import (
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
)

// cancel huỷ một lệnh bằng quyền của actor.
func (l *commandLab) cancel(t *testing.T, actor *am.AdminActor, commandID string) (*am.AgentCommand, error) {
	t.Helper()
	out, err := l.api.CancelCommand(t.Context(), &am.CancelCommandRequest{Actor: actor, CommandId: commandID})
	return out.GetCommand(), err
}

// TestCancelCommandBeforeItIsSent: người có quyền ra lệnh huỷ được lệnh Chờ gửi
// của người khác trong nhóm mình, kèm một dòng kiểm toán. Huỷ lần nữa vẫn thành
// công mà không ghi thêm. Mọi trường hợp không huỷ được đều nói rõ vì sao và để
// lại dòng kiểm toán thất bại (LLD 9.3 mục 5.4, 8).
func TestCancelCommandBeforeItIsSent(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	ids, groupID := l.scanAgents(t, 4)
	pending, sent, ended := l.createScan(t, ids[0]), l.createScan(t, ids[1]), l.createScan(t, ids[2])
	for id, state := range map[string]string{sent: "sent", ended: "succeeded"} {
		_, err := managementOwnerDB.ExecContext(t.Context(), `
			UPDATE agent_command SET state = $2, ended_at = CASE WHEN $2 = 'succeeded' THEN now() END WHERE command_id = $1`, id, state)
		require.NoError(t, err)
	}
	analyst := commandActor("soc_analyst", groupID)

	command, err := l.cancel(t, analyst, pending)
	require.NoError(t, err)
	require.Equal(t, "cancelled", command.GetState())
	require.Equal(t, "user", command.GetCancelReason())
	require.Equal(t, "lan", command.GetCancelledByName())
	require.NotNil(t, command.GetEndedAt())
	again, err := l.cancel(t, analyst, pending)
	require.NoError(t, err)
	require.True(t, proto.Equal(command, again), "huỷ lần nữa không đổi hồ sơ")
	audits := commandAudits(t, analyst)
	require.Len(t, audits, 1)
	require.Equal(t, commandAudit{Action: "agent_command.cancel", ObjectID: pending, Outcome: "success", Details: audits[0].Details}, audits[0])

	for name, tc := range map[string]struct {
		actor     *am.AdminActor
		commandID string
		code      codes.Code
		reason    string
	}{
		"đã gửi":             {commandActor("administrator"), sent, codes.FailedPrecondition, "COMMAND_ALREADY_SENT"},
		"đã xong":            {commandActor("administrator"), ended, codes.FailedPrecondition, "COMMAND_ENDED"},
		"không có":           {commandActor("administrator"), uuid.NewString(), codes.NotFound, "NOT_FOUND"},
		"ngoài phạm vi nhóm": {commandActor("soc_analyst", uuid.NewString()), sent, codes.NotFound, "NOT_FOUND"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := l.cancel(t, tc.actor, tc.commandID)
			requireCommandError(t, err, tc.code, tc.reason)
			audits := commandAudits(t, tc.actor)
			require.Len(t, audits, 1)
			require.Equal(t, commandAudit{Action: "agent_command.cancel", ObjectID: tc.commandID, Outcome: "failure", Reason: tc.reason, Details: audits[0].Details}, audits[0])
		})
	}
	_, err = l.cancel(t, commandActor("administrator"), "không phải UUID")
	requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST")
	_, err = l.cancel(t, commandActor("read_only"), sent)
	requireCommandError(t, err, codes.PermissionDenied, "FORBIDDEN")

	// Không ghi được kiểm toán thì không huỷ.
	blocked, kept := commandActor("administrator"), l.createScan(t, ids[3])
	blockCommandAudit(t, blocked)
	_, err = l.cancel(t, blocked, kept)
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.Equal(t, "pending", l.command(t, kept).GetState())
}

// TestCancelRacesFetch: huỷ đúng lúc Gateway lấy lệnh chỉ có hai kết cục: huỷ được
// và Agent không nhận, hoặc báo không kịp và Agent nhận.
func TestCancelRacesFetch(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	id, _ := enrolledAgent(t, l.lab, l.createToken(t, 1))
	g := l.asGateway(t, "gateway-huy", id, newQueueEpoch())
	openScanSession(t, g, scanKind)
	outcomes := map[bool]int{}
	for round := range 60 {
		commandID := l.createScan(t, id.AgentID)
		fetched := make(chan int, 1)
		go func() {
			out, err := l.gateway.FetchCommands(t.Context(), &am.FetchCommandsRequest{GatewayInstanceId: g.instance, Session: g.session})
			if err != nil {
				fetched <- -1
				return
			}
			fetched <- len(out.GetCommands())
		}()
		time.Sleep(time.Duration(round) * 50 * time.Microsecond) // Trải lúc huỷ ra trước, trong và sau lúc lấy lệnh.
		_, err := l.cancel(t, commandActor("administrator"), commandID)
		delivered := <-fetched
		if err == nil {
			require.Zero(t, delivered, "đã huỷ thì Agent không được nhận")
		} else {
			requireCommandError(t, err, codes.FailedPrecondition, "COMMAND_ALREADY_SENT")
			require.Equal(t, 1, delivered)
			// Kết thúc lệnh để vòng sau tạo được lệnh mới.
			_, err := managementOwnerDB.ExecContext(t.Context(), `UPDATE agent_command SET state = 'succeeded', ended_at = now() WHERE command_id = $1`, commandID)
			require.NoError(t, err)
		}
		outcomes[err == nil]++
	}
	t.Logf("huỷ được %d lượt, không kịp %d lượt", outcomes[true], outcomes[false])
	require.NotEmpty(t, outcomes[true])
	require.NotEmpty(t, outcomes[false])
}

// openCommand tạo lệnh cho agentID rồi đặt nó ở state, như Agent đã báo tới đó.
func (l *commandLab) openCommand(t *testing.T, agentID, state string) string {
	t.Helper()
	id := l.createScan(t, agentID)
	_, err := managementOwnerDB.ExecContext(t.Context(), `UPDATE agent_command SET state = $2 WHERE command_id = $1`, id, state)
	require.NoError(t, err)
	return id
}

// revokeEmergency thu hồi khẩn cấp chứng chỉ của agentID như nút trên trang Máy.
func (l *commandLab) revokeEmergency(t *testing.T, actor *am.AdminActor, agentID string) {
	t.Helper()
	req := &am.EmergencyRevokeCertificateRequest{Actor: actor, AgentId: agentID, Reason: "suspected_key_exposure"}
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
		SELECT a.machine_id, c.serial_hex FROM agent a JOIN agent_certificate c USING (agent_id) WHERE a.agent_id = $1`, agentID).
		Scan(&req.MachineId, &req.SerialHex))
	_, err := l.admin.EmergencyRevokeCertificate(t.Context(), req)
	require.NoError(t, err)
}

// requireEnded kiểm lệnh kết thúc đúng cách khi Agent không nhận lệnh được nữa:
// Chờ gửi thành Đã huỷ, còn lại thành Không rõ kết quả, cùng một lý do.
func (l *commandLab) requireEnded(t *testing.T, commandID, was, reason string) {
	t.Helper()
	command := l.command(t, commandID)
	require.NotNil(t, command.GetEndedAt())
	if was == "pending" {
		require.Equal(t, []string{"cancelled", reason, ""}, []string{command.GetState(), command.GetCancelReason(), command.GetReason()}, was)
		require.Empty(t, command.GetCancelledByName(), "hệ thống tự huỷ")
		return
	}
	require.Equal(t, []string{"unknown", "", reason}, []string{command.GetState(), command.GetCancelReason(), command.GetReason()}, was)
}

// TestRevocationEndsOpenCommands: thu hồi khẩn cấp và CLI cert revoke kết thúc mọi
// lệnh chưa xong của bản cài trong cùng giao dịch, kể cả khi kiểm toán hỏng. Bản
// ghi của thu hồi khẩn cấp được ghi bù; CLI trả mã các lệnh thiếu bản ghi để in
// cảnh báo (LLD 9.3 mục 5.4).
func TestRevocationEndsOpenCommands(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	states := []string{"pending", "sent", "received", "running"}
	ids, _ := l.scanAgents(t, 2*len(states)+3)
	next := func() string { id := ids[0]; ids = ids[1:]; return id }
	cli := func(agentID, by string) agentmanagement.Revocation {
		out, err := agentmanagement.RevokeCertificates(t.Context(), sharedDB, agentmanagement.RevokeSpec{AgentID: uuid.MustParse(agentID), RequestedBy: by})
		require.NoError(t, err)
		require.Len(t, out.Certificates, 1)
		return out
	}
	admin, operator := commandActor("administrator"), "cli:"+uuid.NewString()
	for _, state := range states {
		agentID := next()
		commandID := l.openCommand(t, agentID, state)
		l.revokeEmergency(t, admin, agentID)
		l.requireEnded(t, commandID, state, "certificate_revoked")

		agentID = next()
		commandID = l.openCommand(t, agentID, state)
		require.Empty(t, cli(agentID, operator).UnauditedCommands)
		l.requireEnded(t, commandID, state, "certificate_revoked")
	}
	require.Len(t, commandAudits(t, admin), 1, "chỉ lệnh Chờ gửi là bị huỷ")
	require.Len(t, commandAudits(t, &am.AdminActor{UserId: operator}), 1)

	// Kiểm toán hỏng: vẫn thu hồi và kết thúc lệnh.
	blocked, agentID := commandActor("administrator"), next()
	commandID := l.openCommand(t, agentID, "pending")
	restore := blockCommandAudit(t, blocked)
	l.revokeEmergency(t, blocked, agentID)
	l.requireEnded(t, commandID, "pending", "certificate_revoked")
	require.Empty(t, commandAudits(t, blocked))
	restore()
	// Vòng ghi bù chạy trong tiến trình Agent Management đầy đủ.
	l.stopAgentManagement()
	cfg := l.managementConfig
	cfg.KafkaBrokers = []string{startResultBus(t).broker}
	cfg.ShutdownTimeout = 9 * time.Second // Ngắn hơn hạn chờ dừng 10 giây của hàm dựng.
	startObservedManagement(t, cfg, slog.New(slog.DiscardHandler), prometheus.NewRegistry())
	require.Eventually(t, func() bool { return len(commandAudits(t, blocked)) == 1 }, 20*time.Second, 50*time.Millisecond)
	late := commandAudits(t, blocked)[0]
	require.Equal(t, commandAudit{Action: "agent_command.cancel", ObjectID: commandID, Outcome: "success", Details: late.Details}, late)
	require.Contains(t, late.Details, agentID)

	blockedCLI := uuid.NewString() // Dạng UUID để chặn được bằng blockCommandAudit.
	agentID = next()
	commandID = l.openCommand(t, agentID, "pending")
	blockCommandAudit(t, &am.AdminActor{UserId: blockedCLI})
	require.Equal(t, []uuid.UUID{uuid.MustParse(commandID)}, cli(agentID, blockedCLI).UnauditedCommands)
	l.requireEnded(t, commandID, "pending", "certificate_revoked")

	// Bản cài đã thu hồi không nhận lệnh mới.
	out, err := l.api.CreateScanCommands(t.Context(), scanRequest(admin, agentID))
	require.NoError(t, err)
	require.Equal(t, []string{"agent_ended", "certificate_revoked"}, []string{out.GetTargets()[0].GetResult(), out.GetTargets()[0].GetEndedReason()})
}

// TestReplacementEndsOpenCommands: duyệt cài lại kết thúc lệnh của bản cài cũ. Kiểm
// toán hỏng thì việc duyệt bị huỷ cả giao dịch, lệnh giữ nguyên.
func TestReplacementEndsOpenCommands(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	client, actor := pendingAdmin(t, l.lab)
	for _, state := range []string{"pending", "running"} {
		token, guid := l.createToken(t, 2), uuid.NewString()
		old, err := l.enrollRaw(t, pendingEnrollInput(t, token, guid))
		require.NoError(t, err)
		_, err = managementOwnerDB.ExecContext(t.Context(), `UPDATE agent SET supported_commands = '{1}' WHERE agent_id = $1`, old.GetAgentId())
		require.NoError(t, err)
		commandID := l.openCommand(t, old.GetAgentId(), state)
		_, err = l.enrollRaw(t, pendingEnrollInput(t, token, guid))
		wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")
		requests := listApprovalRequests(t, client, actor, old.GetAgentId())
		require.Len(t, requests, 1)

		blocked := proto.CloneOf(actor)
		blocked.UserId = uuid.NewString()
		blockCommandAudit(t, blocked)
		_, err = client.ApproveEnrollmentRequest(t.Context(), approvalRequest(blocked, requests[0]))
		require.Equal(t, codes.Unavailable, status.Code(err))
		require.Equal(t, state, l.command(t, commandID).GetState())

		_, err = client.ApproveEnrollmentRequest(t.Context(), approvalRequest(actor, requests[0]))
		require.NoError(t, err)
		l.requireEnded(t, commandID, state, "agent_replaced")
	}
	require.Len(t, commandAudits(t, actor), 1)
}

// TestCreateRacesRevocation: tạo lệnh đúng lúc Agent bị thu hồi không để lại lệnh
// nào treo cho một Agent không nhận được nữa.
func TestCreateRacesRevocation(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	ids, _ := l.scanAgents(t, 40)
	results := map[string]int{}
	for round, agentID := range ids {
		revoked := make(chan error, 1)
		head := time.Duration(round) * 100 * time.Microsecond // Lượt chẵn nhường tạo lệnh đi trước, lượt lẻ nhường thu hồi.
		go func() {
			if round%2 == 0 {
				time.Sleep(head)
			}
			_, err := agentmanagement.RevokeCertificates(t.Context(), sharedDB, agentmanagement.RevokeSpec{AgentID: uuid.MustParse(agentID), RequestedBy: "cli:0"})
			revoked <- err
		}()
		if round%2 == 1 {
			time.Sleep(head)
		}
		out, err := l.api.CreateScanCommands(t.Context(), scanRequest(commandActor("administrator"), agentID))
		require.NoError(t, err)
		require.NoError(t, <-revoked)
		results[out.GetTargets()[0].GetResult()]++
	}
	require.Len(t, results, 2, "phải thử được cả hai thứ tự: %v", results)
	require.Zero(t, countRows(t, managementOwnerDB, `
		SELECT count(*) FROM agent_command WHERE agent_id = ANY($1::uuid[]) AND ended_at IS NULL`, ids))
}
