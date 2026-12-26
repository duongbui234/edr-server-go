package integration

import (
	"database/sql"
	"log/slog"
	"os"
	"strings"
	"sync"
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

	// Lệnh vừa tự huỷ vì Agent bị thu hồi: người bấm huỷ đã được điều họ muốn.
	late, auto := commandActor("administrator"), l.createScan(t, ids[2])
	l.revoke(t, ids[2])
	command, err = l.cancel(t, late, auto)
	require.NoError(t, err)
	require.Equal(t, []string{"cancelled", "certificate_revoked"}, []string{command.GetState(), command.GetCancelReason()})
	require.Empty(t, commandAudits(t, late))

	// Không ghi được kiểm toán thì không huỷ.
	blocked, kept := commandActor("administrator"), l.createScan(t, ids[3])
	blockCommandAudit(t, blocked)
	_, err = l.cancel(t, blocked, kept)
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.Equal(t, "pending", l.command(t, kept).GetState())
}

// inOrder chạy first rồi second sao cho cả hai chen nhau thật: một giao dịch giữ sẵn
// dòng do lock chọn, second chỉ bắt đầu khi first đã chờ khoá đó, rồi mới nhả. Thứ tự
// tới khoá quyết định bên nào thắng, nên không phụ thuộc máy nhanh hay chậm.
func inOrder(t *testing.T, lock, id string, first, second func()) {
	t.Helper()
	inOrderOn(t, managementOwnerDB, lock, id, first, second)
}

// inOrderOn như inOrder, trên database db của riêng bài thử.
func inOrderOn(t *testing.T, db *sql.DB, lock, id string, first, second func()) {
	t.Helper()
	tx, err := db.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	var holder int
	require.NoError(t, tx.QueryRowContext(t.Context(), `SELECT pg_backend_pid()`).Scan(&holder))
	_, err = tx.ExecContext(t.Context(), lock, id)
	require.NoError(t, err)
	// awaitWaiting chờ tới khi có n phiên đang đợi holder, trực tiếp hoặc sau phiên khác.
	awaitWaiting := func(n int) {
		require.Eventually(t, func() bool {
			var waiting int
			require.NoError(t, db.QueryRowContext(t.Context(), `
				WITH RECURSIVE behind AS (
					SELECT $1::int AS pid
					UNION
					SELECT a.pid FROM pg_stat_activity a JOIN behind b ON b.pid = ANY(pg_blocking_pids(a.pid)))
				SELECT count(*) - 1 FROM behind`, holder).Scan(&waiting))
			return waiting == n
		}, 20*time.Second, 5*time.Millisecond)
	}
	var running sync.WaitGroup
	running.Go(first)
	awaitWaiting(1)
	running.Go(second)
	awaitWaiting(2)
	require.NoError(t, tx.Commit())
	running.Wait()
}

// TestCancelRacesFetch: huỷ đúng lúc Gateway lấy lệnh chỉ có hai kết cục: huỷ được
// và Agent không nhận, hoặc báo không kịp và Agent nhận.
func TestCancelRacesFetch(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	const lockCommand = `SELECT 1 FROM agent_command WHERE command_id = $1 FOR UPDATE`
	for _, cancelFirst := range []bool{true, false} {
		id, _ := enrolledAgent(t, l.lab, l.createToken(t, 1))
		g := l.asGateway(t, "gateway-huy", id, newQueueEpoch())
		openScanSession(t, g, scanKind)
		commandID := l.createScan(t, id.AgentID)
		var (
			cancelErr, fetchErr error
			fetched             *am.FetchCommandsResponse
		)
		cancel := func() { _, cancelErr = l.cancel(t, commandActor("administrator"), commandID) }
		fetch := func() {
			fetched, fetchErr = l.gateway.FetchCommands(t.Context(), &am.FetchCommandsRequest{GatewayInstanceId: g.instance, Session: g.session})
		}
		if cancelFirst {
			inOrder(t, lockCommand, commandID, cancel, fetch)
			require.NoError(t, cancelErr)
			require.NoError(t, fetchErr)
			require.Empty(t, fetched.GetCommands(), "đã huỷ thì Agent không được nhận")
			require.Equal(t, "cancelled", l.command(t, commandID).GetState())
			continue
		}
		inOrder(t, lockCommand, commandID, fetch, cancel)
		require.NoError(t, fetchErr)
		require.Len(t, fetched.GetCommands(), 1)
		requireCommandError(t, cancelErr, codes.FailedPrecondition, "COMMAND_ALREADY_SENT")
		require.Equal(t, "sent", l.command(t, commandID).GetState())
	}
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
//
// Không song song, xem startObservedManagement.
func TestRevocationEndsOpenCommands(t *testing.T) {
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
	// Vòng ghi bù có thể chạy trước khi cổng gRPC mở.
	require.Eventually(t, func() bool {
		_, err := l.api.GetCommand(t.Context(), &am.GetCommandRequest{Actor: admin, CommandId: commandID})
		return err == nil
	}, 20*time.Second, 50*time.Millisecond)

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
// toán hỏng thì việc duyệt bị huỷ cả giao dịch, lệnh giữ nguyên. Cài lại bằng token của
// nhóm khác thì lệnh của bản cài cũ ở lại nhóm cũ (Đ6).
func TestReplacementEndsOpenCommands(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	client, actor := pendingAdmin(t, l.lab)
	otherGroup := uuid.New()
	_, err := sharedDB.ExecContext(t.Context(), `INSERT INTO agent_group (group_id, name) VALUES ($1::uuid, $1::uuid::text)`, otherGroup)
	require.NoError(t, err)
	otherToken, err := agentmanagement.CreateToken(t.Context(), sharedDB, agentmanagement.TokenSpec{
		Group: otherGroup.String(), MaxUses: 2, TTL: time.Hour, CreatedBy: "test"})
	require.NoError(t, err)
	for _, state := range []string{"pending", "running"} {
		token, guid := l.createToken(t, 1), uuid.NewString()
		old, err := l.enrollRaw(t, pendingEnrollInput(t, token, guid))
		require.NoError(t, err)
		_, err = managementOwnerDB.ExecContext(t.Context(), `UPDATE agent SET supported_commands = '{1}' WHERE agent_id = $1`, old.GetAgentId())
		require.NoError(t, err)
		commandID := l.openCommand(t, old.GetAgentId(), state)
		oldGroup := l.command(t, commandID).GetGroupId()
		_, err = l.enrollRaw(t, pendingEnrollInput(t, otherToken, guid))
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
		require.Equal(t, oldGroup, l.command(t, commandID).GetGroupId())
		outsider := &am.ListCommandsRequest{Actor: commandActor("soc_analyst", otherGroup.String()), MachineId: l.command(t, commandID).GetMachineId()}
		require.Empty(t, l.listIDs(t, outsider, nil), "nhóm mới không thấy lệnh của bản cài cũ")
	}
	require.Len(t, commandAudits(t, actor), 1)
}

// TestCreateRacesRevocation: tạo lệnh đúng lúc Agent bị thu hồi không để lại lệnh
// nào treo cho một Agent không nhận được nữa.
func TestCreateRacesRevocation(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	ids, _ := l.scanAgents(t, 2)
	const lockAgent = `SELECT 1 FROM agent WHERE agent_id = $1 FOR UPDATE`
	for i, createFirst := range []bool{true, false} {
		agentID := ids[i]
		var (
			createErr, revokeErr error
			out                  *am.CreateScanCommandsResponse
		)
		create := func() {
			out, createErr = l.api.CreateScanCommands(t.Context(), scanRequest(commandActor("administrator"), agentID))
		}
		revoke := func() {
			_, revokeErr = agentmanagement.RevokeCertificates(t.Context(), sharedDB, agentmanagement.RevokeSpec{AgentID: uuid.MustParse(agentID), RequestedBy: "cli:0"})
		}
		want := "agent_ended"
		if createFirst {
			want = "created"
			inOrder(t, lockAgent, agentID, create, revoke)
		} else {
			inOrder(t, lockAgent, agentID, revoke, create)
		}
		require.NoError(t, createErr)
		require.NoError(t, revokeErr)
		require.Equal(t, want, out.GetTargets()[0].GetResult())
		if createFirst {
			l.requireEnded(t, out.GetTargets()[0].GetCommandId(), "pending", "certificate_revoked")
		}
	}
	require.Zero(t, countRows(t, managementOwnerDB, `
		SELECT count(*) FROM agent_command WHERE agent_id = ANY($1::uuid[]) AND ended_at IS NULL`, ids))
}

// TestCertRevokeCLIWarnsAboutUnauditedCommands: kiểm toán hỏng thì cert revoke vẫn thu
// hồi, và in mã các lệnh thiếu bản ghi để người vận hành ghi lại bằng tay. Không song
// song vì đặt biến môi trường của tiến trình test.
func TestCertRevokeCLIWarnsAboutUnauditedCommands(t *testing.T) {
	l := startCommandLab(t)
	ids, _ := l.scanAgents(t, 1)
	commandID := l.createScan(t, ids[0])
	// Chỉ chặn bản ghi của lệnh này, không đụng bài thử khác. commandID là UUID nên ghép vào DDL được.
	_, err := managementOwnerDB.ExecContext(t.Context(), `ALTER TABLE audit_events ADD CONSTRAINT test_cert_revoke CHECK (object_id IS DISTINCT FROM '`+commandID+`') NOT VALID`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := managementOwnerDB.Exec(`ALTER TABLE audit_events DROP CONSTRAINT test_cert_revoke`)
		require.NoError(t, err)
	})
	t.Setenv("EDR_AGENT_MANAGEMENT_DATABASE_URL", managementRuntimeDSN)
	warnings, err := os.CreateTemp(t.TempDir(), "stderr")
	require.NoError(t, err)
	stderr := os.Stderr
	os.Stderr = warnings
	var out strings.Builder
	err = agentmanagement.Command(t.Context(), []string{"cert", "revoke", "--agent-id", ids[0]}, &out)
	os.Stderr = stderr
	require.NoError(t, err)
	require.Regexp(t, `^revoked serial=[0-9a-f]+ agent_id=`+ids[0]+` revocation_seq=\d+\n$`, out.String())
	printed, err := os.ReadFile(warnings.Name())
	require.NoError(t, err)
	require.Contains(t, string(printed), commandID)
	require.Equal(t, "cancelled", l.command(t, commandID).GetState())
}
