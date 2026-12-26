package integration

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// unenrollLab là lab đường lệnh cộng AgentLifecycleService bằng danh tính API Gateway (LLD 9.7 mục 3).
type unenrollLab struct {
	*commandLab
	lifecycle am.AgentLifecycleServiceClient
}

func startUnenrollLab(t *testing.T) *unenrollLab {
	t.Helper()
	return unenrollLabOn(t, startCommandLab(t))
}

// unenrollLabOn mở kết nối tới Agent Management đang chạy ở l.
func unenrollLabOn(t *testing.T, l *commandLab) *unenrollLab {
	t.Helper()
	identity := loadInternalIdentity(t, l.internalIdentities, mtls.APIGateway)
	conn, err := grpc.NewClient(l.managementConfig.GRPCAddr, grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.AgentManagement))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return &unenrollLab{commandLab: l, lifecycle: am.NewAgentLifecycleServiceClient(conn)}
}

// unenrollRequest dựng yêu cầu huỷ hợp lệ cho bản cài agentID trên đúng Máy của nó.
func unenrollRequest(t *testing.T, actor *am.AdminActor, agentID string) *am.UnenrollAgentRequest {
	t.Helper()
	return &am.UnenrollAgentRequest{Actor: actor, MachineId: machineOf(t, agentID), AgentId: agentID, Reason: "chuyển phòng Kinh doanh"}
}

// unenroll huỷ đăng ký agentID bằng quyền Administrator. Test dừng khi không huỷ được.
func (l *unenrollLab) unenroll(t *testing.T, agentID string) *am.UnenrollAgentResponse {
	t.Helper()
	out, err := l.lifecycle.UnenrollAgent(t.Context(), unenrollRequest(t, commandActor("administrator"), agentID))
	require.NoError(t, err)
	return out
}

// lockMachineSQL lấy đúng khoá của Máy mà đăng ký, duyệt cài lại, huỷ đăng ký, lấy mã và áp tin gỡ cùng chờ, để inOrder xếp thứ
// tự các bên. $1 là machine_id.
const lockMachineSQL = `SELECT pg_advisory_xact_lock(hashtextextended('machine-id:' || $1::text, 0))`

// waitSecret ghi một bí mật mã gỡ đang chờ giao cho agentID, như Administrator vừa bấm Cấp lại. Nội dung là byte bất kỳ:
// các bài ở đây chỉ xem dòng còn hay mất.
func waitSecret(t *testing.T, agentID string) {
	t.Helper()
	execOwner(t, `
		INSERT INTO agent_secret_rotation (agent_id, secret_version, secret_enc, key_version, reason, requested_at, requested_by, requested_by_name)
		VALUES ($1, 2, '\x00', 'test', 'mã bị lộ', now(), gen_random_uuid(), 'hoa')`, agentID)
}

// waitingSecrets đếm bí mật đang chờ giao của agentID.
func waitingSecrets(t *testing.T, agentID string) int {
	t.Helper()
	return countRows(t, managementOwnerDB, `SELECT count(*) FROM agent_secret_rotation WHERE agent_id = $1`, agentID)
}

// unenrollAudit là một dòng kiểm toán agent.unenroll, phần test cần so.
type unenrollAudit struct{ ObjectType, ObjectID, Outcome, Reason, Details string }

// unenrollAudits đọc các dòng agent.unenroll của một người dùng, cũ trước.
func unenrollAudits(t *testing.T, actor *am.AdminActor) []unenrollAudit {
	t.Helper()
	rows, err := managementOwnerDB.QueryContext(t.Context(), `
		SELECT object_type, COALESCE(object_id, ''), outcome, COALESCE(reason_code, ''), COALESCE(details::text, '')
		FROM audit_events WHERE actor_id = $1 AND action = 'agent.unenroll' ORDER BY occurred_at, id`, actor.GetUserId())
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var out []unenrollAudit
	for rows.Next() {
		var a unenrollAudit
		require.NoError(t, rows.Scan(&a.ObjectType, &a.ObjectID, &a.Outcome, &a.Reason, &a.Details))
		out = append(out, a)
	}
	require.NoError(t, rows.Err())
	return out
}

// unenrollAlerts đếm cảnh báo "Agent đã bị huỷ đăng ký" chờ gửi của agentID.
func unenrollAlerts(t *testing.T, agentID string) int {
	t.Helper()
	return countRows(t, managementOwnerDB, `
		SELECT count(*) FROM agent_alert_outbox o JOIN agent a USING (agent_id)
		WHERE o.agent_id = $1 AND o.kind = 'agent.unenrolled' AND o.machine_id = a.machine_id AND o.group_id = a.group_id AND o.hostname = a.hostname`, agentID)
}

// TestUnenrollEndsInstallation: một lần huỷ làm đủ mọi việc của LLD 9.7 mục 3.2, và gọi lại thì trả đúng lần cũ mà không
// ghi gì thêm.
func TestUnenrollEndsInstallation(t *testing.T) {
	t.Parallel()
	l := startUnenrollLab(t)
	token, guid := l.createToken(t, 3), uuid.NewString()
	old, err := l.enrollRaw(t, pendingEnrollInput(t, token, guid))
	require.NoError(t, err)
	agentID := old.GetAgentId()
	execOwner(t, `UPDATE agent SET supported_commands = '{1}' WHERE agent_id = $1`, agentID)
	commandID := l.createScan(t, agentID)
	waitSecret(t, agentID)
	waiting := pendingEnrollInput(t, token, guid)
	_, err = l.enrollRaw(t, waiting)
	wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")

	actor := commandActor("administrator")
	req := unenrollRequest(t, actor, agentID)
	req.Reason = "  bán cho công ty X, biên bản 12/2027\t"
	const reason = "bán cho công ty X, biên bản 12/2027"
	first, err := l.lifecycle.UnenrollAgent(t.Context(), req)
	require.NoError(t, err)
	require.False(t, first.GetExisting())
	require.EqualValues(t, 1, first.GetClosedRequests())
	require.Equal(t, []string{reason, "lan"}, []string{first.GetUnenrollment().GetReason(), first.GetUnenrollment().GetUnenrolledByName()})
	require.WithinDuration(t, time.Now(), first.GetUnenrollment().GetUnenrolledAt().AsTime(), time.Minute)

	stored := l.storedAgent(t, agentID)
	require.Equal(t, "unenrolled", stored.lifecycle)
	require.True(t, stored.revoked)
	require.Zero(t, waitingSecrets(t, agentID), "không còn giao được nữa")
	l.requireEnded(t, commandID, "pending", "agent_unenrolled")
	require.Equal(t, 1, unenrollAlerts(t, agentID))
	audits := unenrollAudits(t, actor)
	require.Len(t, audits, 1)
	require.Equal(t, unenrollAudit{"agent", agentID, "success", "", audits[0].Details}, audits[0])
	require.JSONEq(t, `{"machine_id":"`+req.GetMachineId()+`","reason":"`+reason+`","cancelled_commands":1,"closed_requests":1}`, audits[0].Details)
	commands := commandAudits(t, actor)
	require.Len(t, commands, 1)
	require.Equal(t, []string{"agent_command.cancel", commandID}, []string{commands[0].Action, commands[0].ObjectID})
	require.JSONEq(t, `{"agent_id":"`+agentID+`","reason":"agent_unenrolled"}`, commands[0].Details)

	// Người khác bấm lại, với lý do khác: vẫn là lần huỷ đầu.
	second := commandActor("administrator")
	second.Username = "hoa"
	repeat := unenrollRequest(t, second, agentID)
	repeat.Reason = "lý do khác"
	again, err := l.lifecycle.UnenrollAgent(t.Context(), repeat)
	require.NoError(t, err)
	require.True(t, again.GetExisting())
	require.EqualValues(t, 1, again.GetClosedRequests(), "mất phản hồi rồi bấm lại vẫn phải biết đã đóng yêu cầu nào")
	require.Equal(t, first.GetUnenrollment().String(), again.GetUnenrollment().String())
	require.Empty(t, unenrollAudits(t, second))
	require.Equal(t, 1, unenrollAlerts(t, agentID))

	// Lịch sử lệnh cũ vẫn tra được theo Máy.
	history := &am.ListCommandsRequest{Actor: commandActor("read_only"), MachineId: req.GetMachineId()}
	require.Equal(t, []string{commandID}, l.listIDs(t, history, nil))
}

// TestUnenrollAfterEmergencyRevocation: bản cài đã bị thu hồi khẩn cấp vẫn huỷ đăng ký được, lần thu hồi cũ giữ nguyên.
func TestUnenrollAfterEmergencyRevocation(t *testing.T) {
	t.Parallel()
	l := startUnenrollLab(t)
	ids, _ := l.scanAgents(t, 1)
	commandID := l.createScan(t, ids[0])
	l.revokeEmergency(t, commandActor("administrator"), ids[0])
	revocation := func() (seq int64, at time.Time) {
		t.Helper()
		require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
			SELECT revocation_seq, revoked_at FROM agent_certificate WHERE agent_id = $1`, ids[0]).Scan(&seq, &at))
		return seq, at
	}
	seq, at := revocation()
	require.Equal(t, "active", l.storedAgent(t, ids[0]).lifecycle, "thu hồi khẩn cấp không kết thúc bản cài")

	require.False(t, l.unenroll(t, ids[0]).GetExisting())
	require.Equal(t, "unenrolled", l.storedAgent(t, ids[0]).lifecycle)
	seqAfter, atAfter := revocation()
	require.Equal(t, seq, seqAfter)
	require.Equal(t, at, atAfter)
	l.requireEnded(t, commandID, "pending", "certificate_revoked")
	require.Equal(t, 1, unenrollAlerts(t, ids[0]))
}

// TestUnenrollRefusals: mỗi lần bị từ chối trả đúng mã, có một dòng kiểm toán thất bại và không đổi gì (LLD 9.7 mục 9).
func TestUnenrollRefusals(t *testing.T) {
	t.Parallel()
	l := startUnenrollLab(t)
	ids, _ := l.scanAgents(t, 5)
	active, replaced, uninstalled, neighbor, forgotten := ids[0], ids[1], ids[2], ids[3], ids[4]
	execOwner(t, `UPDATE agent SET lifecycle = 'unenrolled' WHERE agent_id = $1`, forgotten) // Như sau khi lùi migration 00027 rồi nâng lại.
	execOwner(t, `UPDATE agent SET lifecycle = 'replaced', replaced_by = $2 WHERE agent_id = $1`, replaced, neighbor)
	execOwner(t, `UPDATE agent SET lifecycle = 'uninstalled' WHERE agent_id = $1`, uninstalled)

	for _, tc := range []struct {
		name    string
		agentID string
		edit    func(*am.UnenrollAgentRequest)
		code    codes.Code
		reason  string
		ended   string // ended_reason trong metadata của lỗi.
	}{
		{"SOC Analyst", active, func(r *am.UnenrollAgentRequest) { r.Actor.Role = "soc_analyst" }, codes.PermissionDenied, "FORBIDDEN", ""},
		{"Read-only", active, func(r *am.UnenrollAgentRequest) { r.Actor.Role = "read_only" }, codes.PermissionDenied, "FORBIDDEN", ""},
		{"ngoài phạm vi nhóm", active, func(r *am.UnenrollAgentRequest) {
			r.Actor.AllGroups, r.Actor.GroupIds = false, []string{uuid.NewString()}
		}, codes.PermissionDenied, "FORBIDDEN", ""},
		{"lý do trống", active, func(r *am.UnenrollAgentRequest) { r.Reason = " \t " }, codes.InvalidArgument, "INVALID_REQUEST", ""},
		{"lý do 501 ký tự", active, func(r *am.UnenrollAgentRequest) { r.Reason = strings.Repeat("ộ", 501) }, codes.InvalidArgument, "INVALID_REQUEST", ""},
		{"lý do có xuống dòng", active, func(r *am.UnenrollAgentRequest) { r.Reason = "một\nhai" }, codes.InvalidArgument, "INVALID_REQUEST", ""},
		{"Machine ID sai dạng", active, func(r *am.UnenrollAgentRequest) { r.MachineId = "KT-05" }, codes.InvalidArgument, "INVALID_REQUEST", ""},
		{"bản cài của Máy khác", active, func(r *am.UnenrollAgentRequest) { r.MachineId = machineOf(t, neighbor) }, codes.NotFound, "NOT_FOUND", ""},
		{"đã bị thay thế", replaced, func(*am.UnenrollAgentRequest) {}, codes.FailedPrecondition, "AGENT_ENDED", "replaced"},
		{"đã gỡ", uninstalled, func(*am.UnenrollAgentRequest) {}, codes.FailedPrecondition, "AGENT_ENDED", "uninstalled"},
		{"đã huỷ mà hồ sơ đã mất", forgotten, func(*am.UnenrollAgentRequest) {}, codes.FailedPrecondition, "AGENT_ENDED", "unenrolled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			actor := commandActor("administrator")
			req := unenrollRequest(t, actor, tc.agentID)
			tc.edit(req)
			_, err := l.lifecycle.UnenrollAgent(t.Context(), req)
			requireCommandError(t, err, tc.code, tc.reason)
			require.Equal(t, tc.ended, rpcerr.Metadata(err)["ended_reason"])
			audits := unenrollAudits(t, actor)
			require.Len(t, audits, 1)
			require.Equal(t, []string{"agent", "failure", tc.reason, ""}, []string{audits[0].ObjectType, audits[0].Outcome, audits[0].Reason, audits[0].Details})
			require.Equal(t, tc.agentID, audits[0].ObjectID)
			require.Zero(t, countRows(t, managementOwnerDB, `SELECT count(*) FROM agent_unenrollment WHERE agent_id = $1`, tc.agentID))
			require.Zero(t, unenrollAlerts(t, tc.agentID))
		})
	}
	require.Equal(t, "active", l.storedAgent(t, active).lifecycle)
	require.False(t, l.storedAgent(t, active).revoked)

	// Agent Gateway có danh tính nội bộ hợp lệ nhưng không được huỷ đăng ký.
	_, err := am.NewAgentLifecycleServiceClient(l.agentManagement).UnenrollAgent(t.Context(), unenrollRequest(t, commandActor("administrator"), active))
	requireCommandError(t, err, codes.PermissionDenied, "")

	// Đúng 500 ký tự thì huỷ được.
	longest := unenrollRequest(t, commandActor("administrator"), active)
	longest.Reason = strings.Repeat("ộ", 500)
	_, err = l.lifecycle.UnenrollAgent(t.Context(), longest)
	require.NoError(t, err)
}

// TestUnenrollNeedsAudit: kiểm toán của việc huỷ, hoặc của một lệnh bị huỷ theo, không ghi được thì không có gì đổi và
// người bấm nhận lỗi tạm thời (Q22).
func TestUnenrollNeedsAudit(t *testing.T) {
	t.Parallel()
	l := startUnenrollLab(t)
	for _, tc := range []struct {
		name  string
		block func(t *testing.T, actor *am.AdminActor, commandID string)
	}{
		{"kiểm toán của việc huỷ", func(t *testing.T, actor *am.AdminActor, _ string) { blockCommandAudit(t, actor) }},
		{"kiểm toán của lệnh bị huỷ theo", func(t *testing.T, _ *am.AdminActor, commandID string) {
			// Bản ghi tạo lệnh đã có từ trước, NOT VALID nên chỉ chặn bản ghi mới. commandID là UUID nên ghép vào DDL được.
			execOwner(t, `ALTER TABLE audit_events ADD CONSTRAINT test_unenroll_command CHECK (object_id IS DISTINCT FROM '`+uuid.MustParse(commandID).String()+`') NOT VALID`)
			t.Cleanup(func() {
				_, err := managementOwnerDB.Exec(`ALTER TABLE audit_events DROP CONSTRAINT test_unenroll_command`)
				require.NoError(t, err)
			})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token, guid := l.createToken(t, 2), uuid.NewString()
			old, err := l.enrollRaw(t, pendingEnrollInput(t, token, guid))
			require.NoError(t, err)
			agentID := old.GetAgentId()
			execOwner(t, `UPDATE agent SET supported_commands = '{1}' WHERE agent_id = $1`, agentID)
			commandID := l.createScan(t, agentID)
			waitSecret(t, agentID)
			_, err = l.enrollRaw(t, pendingEnrollInput(t, token, guid))
			wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")

			actor := commandActor("administrator")
			tc.block(t, actor, commandID)
			_, err = l.lifecycle.UnenrollAgent(t.Context(), unenrollRequest(t, actor, agentID))
			requireCommandError(t, err, codes.Unavailable, "SERVICE_UNAVAILABLE")

			stored := l.storedAgent(t, agentID)
			require.Equal(t, "active", stored.lifecycle)
			require.False(t, stored.revoked)
			require.Equal(t, "pending", l.command(t, commandID).GetState())
			require.Equal(t, 1, waitingSecrets(t, agentID))
			require.Zero(t, unenrollAlerts(t, agentID))
			require.Empty(t, unenrollAudits(t, actor))
			require.Equal(t, 1, countRows(t, managementOwnerDB, `
				SELECT count(*) FROM enrollment_request WHERE target_agent_id = $1 AND status = 'pending'`, agentID))
			require.Zero(t, countRows(t, managementOwnerDB, `SELECT count(*) FROM agent_unenrollment WHERE agent_id = $1`, agentID))
		})
	}
}

// TestUnenrollConcurrently: hai người cùng bấm thì cả hai đều thấy thành công, và chỉ có một lần huỷ.
func TestUnenrollConcurrently(t *testing.T) {
	t.Parallel()
	l := startUnenrollLab(t)
	ids, _ := l.scanAgents(t, 1)
	actors := []*am.AdminActor{commandActor("administrator"), commandActor("administrator")}
	outs, errs := make([]*am.UnenrollAgentResponse, 2), make([]error, 2)
	call := func(i int) func() {
		req := unenrollRequest(t, actors[i], ids[0])
		return func() { outs[i], errs[i] = l.lifecycle.UnenrollAgent(t.Context(), req) }
	}
	inOrder(t, lockMachineSQL, machineOf(t, ids[0]), call(0), call(1))
	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	require.False(t, outs[0].GetExisting())
	require.True(t, outs[1].GetExisting())
	require.Equal(t, outs[0].GetUnenrollment().String(), outs[1].GetUnenrollment().String())
	require.Equal(t, 1, unenrollAlerts(t, ids[0]))
	require.Len(t, append(unenrollAudits(t, actors[0]), unenrollAudits(t, actors[1])...), 1)
}

// TestRevocationDropsWaitingSecret: mọi đường thu hồi chứng chỉ đều xoá bí mật mã gỡ đang chờ giao, kể cả khi chứng chỉ đã
// thu hồi từ trước: Agent Management bản cũ thu hồi mà không xoá (LLD 9.7 mục 3.2).
func TestRevocationDropsWaitingSecret(t *testing.T) {
	t.Parallel()
	l := startUnenrollLab(t)
	cli := func(t *testing.T, agentID string) {
		_, err := agentmanagement.RevokeCertificates(t.Context(), sharedDB, agentmanagement.RevokeSpec{AgentID: uuid.MustParse(agentID), RequestedBy: "cli:0"})
		require.NoError(t, err)
	}
	emergency := func(t *testing.T, agentID string) { l.revokeEmergency(t, commandActor("administrator"), agentID) }
	// Kiểm toán hỏng thì thu hồi khẩn cấp chỉ bỏ phần kiểm toán, và phần đó đứng sau việc xoá bí mật chờ.
	unaudited := func(t *testing.T, agentID string) {
		actor := commandActor("administrator")
		blockCommandAudit(t, actor)
		l.revokeEmergency(t, actor, agentID)
	}
	unenroll := func(t *testing.T, agentID string) { l.unenroll(t, agentID) }
	for _, tc := range []struct {
		name    string
		revoke  func(t *testing.T, agentID string)
		revoked bool // Chứng chỉ đã thu hồi trước khi có dòng chờ.
	}{
		{"cert revoke", cli, false}, {"cert revoke lần hai", cli, true},
		{"thu hồi khẩn cấp", emergency, false}, {"thu hồi khẩn cấp lần hai", emergency, true}, {"thu hồi khẩn cấp khi kiểm toán hỏng", unaudited, false},
		{"huỷ đăng ký", unenroll, false}, {"huỷ đăng ký sau thu hồi", unenroll, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ids, _ := l.scanAgents(t, 1)
			if tc.revoked {
				cli(t, ids[0])
			}
			waitSecret(t, ids[0])
			tc.revoke(t, ids[0])
			require.True(t, l.storedAgent(t, ids[0]).revoked)
			require.Zero(t, waitingSecrets(t, ids[0]))
		})
	}

	t.Run("duyệt cài lại", func(t *testing.T) {
		admin, actor := pendingAdmin(t, l.lab)
		token, guid := l.createToken(t, 2), uuid.NewString()
		old, err := l.enrollRaw(t, pendingEnrollInput(t, token, guid))
		require.NoError(t, err)
		waitSecret(t, old.GetAgentId())
		_, err = l.enrollRaw(t, pendingEnrollInput(t, token, guid))
		wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")
		requests := listApprovalRequests(t, admin, actor, old.GetAgentId())
		require.Len(t, requests, 1)
		_, err = admin.ApproveEnrollmentRequest(t.Context(), approvalRequest(actor, requests[0]))
		require.NoError(t, err)
		require.Zero(t, waitingSecrets(t, old.GetAgentId()))
	})
}

// TestUnenrollReachesTheBus chạy cả tiến trình Agent Management: huỷ xong thì có đúng một thông báo thu hồi cho Gateway, một
// cảnh báo mức Thấp gộp theo nhóm, và số đo phiên không nhận ra tăng đúng nhãn (LLD 9.7 mục 3.2, 5.4, 12).
//
// Không song song, xem startObservedManagement.
func TestUnenrollReachesTheBus(t *testing.T) {
	bus := startResultBus(t)
	base := startLab(t)
	id, _ := enrolledAgent(t, base, base.createToken(t, 1))
	base.stopAgentManagement() // Nhường cổng cho tiến trình đầy đủ dưới đây.
	cfg := base.managementConfig
	cfg.KafkaBrokers = []string{bus.broker}
	cfg.ShutdownTimeout = 9 * time.Second // Ngắn hơn hạn chờ dừng 10 giây của hàm dựng.
	registry := prometheus.NewRegistry()
	startObservedManagement(t, cfg, slog.New(slog.DiscardHandler), registry)
	l := unenrollLabOn(t, commandLabOn(t, base, &commandClock{}))
	g := l.asGateway(t, "gateway-huy", id, newQueueEpoch())
	require.Eventually(t, func() bool { // Cổng gRPC vừa mở lại, kết nối cũ cần nối lại.
		_, err := g.open()
		return err == nil
	}, 20*time.Second, 100*time.Millisecond)

	// Mỗi lần mở phiên bị từ chối vì không nhận ra cộng đúng một vào đúng lý do.
	unrecognized := func(reason string) int {
		return commandMetric(t, registry, "edr_agent_unrecognized_sessions_total", reason)
	}
	require.Equal(t, []int{0, 0}, []int{unrecognized("no_record"), unrecognized("out_of_validity")})
	stranger := *g
	stranger.id.AgentID = uuid.NewString()
	_, err := stranger.open()
	require.Error(t, err)
	moveValidity(t, id.AgentID, 6*time.Hour, 10*time.Hour)
	_, err = g.open()
	require.Error(t, err)
	require.Equal(t, []int{1, 1}, []int{unrecognized("no_record"), unrecognized("out_of_validity")})

	l.unenroll(t, id.AgentID)
	l.unenroll(t, id.AgentID) // Bấm lại không phát gì thêm.
	require.Equal(t, []am.AgentDownlinkKind{am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_CERTIFICATE_REVOKED}, downlinkKinds(t, bus.broker, id.AgentID, 1))

	alerts, err := kgo.NewClient(kgo.SeedBrokers(bus.broker), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		alertcontract.Topic: {0: kgo.NewOffset().AtStart()},
	}))
	require.NoError(t, err)
	t.Cleanup(alerts.Close)
	require.Equal(t, 1, awaitUnenrollAlerts(t, alerts, id.AgentID))
	require.Equal(t, 1, countRows(t, managementOwnerDB, `SELECT count(*) FROM agent_alert_outbox WHERE agent_id = $1 AND kind = 'agent.unenrolled'`, id.AgentID))
}

// awaitUnenrollAlerts đọc topic alert tới khi thấy cảnh báo huỷ đăng ký của agentID, kiểm mức độ và cách gộp của nó. Trả số
// cảnh báo đó trong lượt đọc đã thấy.
func awaitUnenrollAlerts(t *testing.T, alerts *kgo.Client, agentID string) (found int) {
	t.Helper()
	require.Eventually(t, func() bool {
		for record := range alerts.PollFetches(t.Context()).RecordsAll() {
			message, err := alertcontract.Decode(record)
			if err != nil || len(message.Agents) != 1 || message.Agents[0].ID.String() != agentID || message.Title != "Agent đã bị huỷ đăng ký" {
				continue
			}
			require.Equal(t, alertcontract.SeverityLow, message.Severity)
			require.Equal(t, []string{"edr.group_id"}, message.EntityFields)
			found++
		}
		return found > 0
	}, 20*time.Second, 50*time.Millisecond)
	return found
}

// moveValidity đặt thời hạn chứng chỉ của agentID thành từ start tới end tính từ bây giờ. Đẩy cả hai về tương lai là điều
// xảy ra với chứng chỉ mới cấp khi đồng hồ PostgreSQL lùi: chứng chỉ chỉ lùi một giờ lúc ký.
func moveValidity(t *testing.T, agentID string, start, end time.Duration) {
	t.Helper()
	execOwner(t, `
		UPDATE agent_certificate SET not_before = now() + make_interval(secs => $2), not_after = now() + make_interval(secs => $3)
		WHERE agent_id = $1`, agentID, start.Seconds(), end.Seconds())
}
