package integration

import (
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	enroll "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// TestReinstallAfterUnenrollNeedsNoApproval: Máy đã huỷ đăng ký cài lại bằng token còn hạn thì vào thẳng nhóm của token đó và
// giữ lịch sử. Máy chỉ bị thu hồi khẩn cấp vẫn phải chờ duyệt, tới khi được huỷ đăng ký (ticket 36, LLD 9.7 mục 3.1, 3.4).
func TestReinstallAfterUnenrollNeedsNoApproval(t *testing.T) {
	t.Parallel()
	l := startUnenrollLab(t)
	guid := uuid.NewString()
	first := pendingEnrollInput(t, l.createToken(t, 1), guid)
	old, err := l.enrollRaw(t, first)
	require.NoError(t, err)
	machineID := machineOf(t, old.GetAgentId())
	l.unenroll(t, old.GetAgentId())
	_, err = l.enrollRaw(t, first)
	wantEnrollError(t, err, codes.FailedPrecondition, "ENROLLMENT_AGENT_TERMINATED")

	admin, actor := pendingAdmin(t, l.lab)
	group, err := admin.CreateAgentGroup(t.Context(), &am.CreateAgentGroupRequest{Actor: actor, Name: "Kinh doanh " + uuid.NewString()})
	require.NoError(t, err)
	token := l.createToken(t, 2)
	execOwner(t, `UPDATE enrollment_token SET group_id = $1 WHERE token_hash = sha256(decode(translate($2, '-_', '+/') || '=', 'base64'))`,
		group.GetGroup().GetGroupId(), token[len("edrenr_"):])
	next, err := l.enrollRaw(t, pendingEnrollInput(t, token, guid))
	require.NoError(t, err, "vào thẳng, không chờ duyệt")
	require.NotEqual(t, old.GetAgentId(), next.GetAgentId())
	require.Equal(t, machineID, machineOf(t, next.GetAgentId()))
	detail, err := admin.GetMachine(t.Context(), &am.GetMachineRequest{Actor: actor, MachineId: machineID})
	require.NoError(t, err)
	require.Equal(t, []string{next.GetAgentId(), group.GetGroup().GetGroupId(), "active"},
		[]string{detail.GetMachine().GetAgentId(), detail.GetMachine().GetGroupId(), detail.GetMachine().GetLifecycle()})
	require.Len(t, detail.GetInstallations(), 2)
	require.Equal(t, []string{old.GetAgentId(), "unenrolled", "", "chuyển phòng Kinh doanh"}, []string{
		detail.GetInstallations()[1].GetAgentId(), detail.GetInstallations()[1].GetLifecycle(),
		detail.GetInstallations()[1].GetReplacedBy(), detail.GetInstallations()[1].GetUnenrollment().GetReason(),
	})

	// Bản cài mới chỉ bị thu hồi khẩn cấp: vẫn là Agent hiện hành nên lần cài sau phải chờ duyệt.
	l.revokeEmergency(t, commandActor("administrator"), next.GetAgentId())
	third := pendingEnrollInput(t, token, guid)
	_, err = l.enrollRaw(t, third)
	wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")
	require.Equal(t, 1, l.tokenUses(t, token))

	// Huỷ đăng ký đóng yêu cầu đang chờ. Bản cài đó nghe APPROVAL_STALE rồi đăng ký mới bằng đúng token cũ và vào thẳng (Đ4).
	require.EqualValues(t, 1, l.unenroll(t, next.GetAgentId()).GetClosedRequests())
	_, err = l.enrollRaw(t, third)
	wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_STALE")
	retried, err := l.enrollRaw(t, pendingEnrollInput(t, token, guid))
	require.NoError(t, err)
	require.Equal(t, machineID, machineOf(t, retried.GetAgentId()))
	require.Equal(t, 2, l.tokenUses(t, token))
}

// TestUnenrollClosesOnlyRequestsForThatInstallation: yêu cầu của Máy khác còn nguyên; yêu cầu đã quá hạn mà chưa ai ghi thì
// thành hết hạn, không thành lỗi thời.
func TestUnenrollClosesOnlyRequestsForThatInstallation(t *testing.T) {
	t.Parallel()
	l := startUnenrollLab(t)
	token := l.createToken(t, 2)
	guids, agents := []string{uuid.NewString(), uuid.NewString()}, make([]string, 2)
	for i, guid := range guids {
		out, err := l.enrollRaw(t, pendingEnrollInput(t, token, guid))
		require.NoError(t, err)
		agents[i] = out.GetAgentId()
	}
	requestOf := func(guid string) string { // Token đã hết lượt nên dùng token khác cho các yêu cầu cài lại.
		in := pendingEnrollInput(t, l.createToken(t, 1), guid)
		_, err := l.enrollRaw(t, in)
		wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")
		return in.GetInstallId()
	}
	late, waiting, other := requestOf(guids[0]), requestOf(guids[0]), requestOf(guids[1])
	execOwner(t, `UPDATE enrollment_request SET created_at = now() - interval '25 hours', expires_at = now() - interval '1 hour' WHERE install_id = $1`, late)

	require.EqualValues(t, 2, l.unenroll(t, agents[0]).GetClosedRequests())
	for installID, want := range map[string]string{late: "expired", waiting: "stale", other: "pending"} {
		require.Equal(t, 1, countRows(t, managementOwnerDB, `
			SELECT count(*) FROM enrollment_request WHERE install_id = $1 AND status = $2 AND (decided_at IS NULL) = ($2 = 'pending')`, installID, want), want)
	}
}

// TestReinstalledAgentSeesNothingOld: bản cài mới không thấy lệnh, ngoại lệ tệp hay bí mật mã gỡ của bản cài cũ (ticket 36).
func TestReinstalledAgentSeesNothingOld(t *testing.T) {
	t.Parallel()
	l := startUnenrollLab(t)
	files := quarantineLabOn(t, l.commandLab)
	id, _ := enrolledAgent(t, l.lab, l.createToken(t, 1))
	g := l.asGateway(t, "gateway-cu", id, newQueueEpoch())
	openScanSession(t, g, scanKind, restoreKind)
	declareRestore(t, id.AgentID)
	hold(t, id.AgentID, "q-1", contentHash("hoadon.dll"))
	restoreID, scanID := files.restore(t, id.AgentID, "q-1"), l.createScan(t, id.AgentID)
	require.Len(t, files.exceptions(t, id.AgentID), 1)

	l.unenroll(t, id.AgentID)
	l.requireEnded(t, restoreID, "pending", "agent_unenrolled")
	l.requireEnded(t, scanID, "pending", "agent_unenrolled")

	again, _ := enrollIdentity(t, l.lab, g.record.machineGUID)
	require.Equal(t, machineOf(t, id.AgentID), machineOf(t, again.AgentID))
	next := l.asGateway(t, "gateway-moi", again, newQueueEpoch())
	require.False(t, openScanSession(t, next, scanKind, restoreKind).GetCommandsWaiting())
	declareRestore(t, again.AgentID)
	commands, err := l.fetch(t, next)
	require.NoError(t, err)
	require.Empty(t, commands)
	require.Empty(t, files.exceptions(t, again.AgentID))
	require.Empty(t, allowed(t, again.AgentID))
	require.Equal(t, 1, countRows(t, managementOwnerDB, `
		SELECT count(*) FROM agent a JOIN agent b ON b.agent_id = $2
		WHERE a.agent_id = $1 AND a.uninstall_secret_enc <> b.uninstall_secret_enc AND b.uninstall_secret_stored_at IS NULL`, id.AgentID, again.AgentID),
		"bản cài mới có bí mật riêng, chưa xác nhận")
	// Lệnh cũ vẫn nằm trong lịch sử của Máy.
	history := &am.ListCommandsRequest{Actor: commandActor("read_only"), MachineId: machineOf(t, again.AgentID), Kinds: []string{"scan", "restore"}}
	require.ElementsMatch(t, []string{restoreID, scanID}, l.listIDs(t, history, nil))
}

// TestUnenrollRacesEnrollment: cài lại đúng lúc đang huỷ đăng ký chỉ có hai kết cục. Huỷ trước thì bản mới vào thẳng; bản
// mới xin duyệt trước thì yêu cầu đó bị đóng. Không Máy nào có hai Agent hiện hành, không yêu cầu nào treo (LLD 9.7 mục 3.1).
func TestUnenrollRacesEnrollment(t *testing.T) {
	t.Parallel()
	l := startUnenrollLab(t)
	const rounds = 50
	token := l.createToken(t, 3*rounds)
	// Gọi thẳng Agent Management như Gateway: cổng Agent giới hạn số lần đăng ký theo IP, mà mọi Agent ở đây cùng một IP.
	gateway := am.NewAgentManagementServiceClient(l.agentManagement)
	enrollOnce := func(in *enroll.EnrollRequest) (string, error) {
		out, err := gateway.Enroll(t.Context(), &am.EnrollRequest{Request: in, PeerIp: "127.0.0.1"})
		return out.GetResponse().GetAgentId(), err
	}
	for round := range rounds {
		guid := uuid.NewString()
		oldID, err := enrollOnce(pendingEnrollInput(t, token, guid))
		require.NoError(t, err)
		in, req := pendingEnrollInput(t, token, guid), unenrollRequest(t, commandActor("administrator"), oldID)
		var (
			newID                 string
			enrollErr, unenrolled error
			out                   *am.UnenrollAgentResponse
		)
		enrollNew := func() { newID, enrollErr = enrollOnce(in) }
		unenroll := func() { out, unenrolled = l.lifecycle.UnenrollAgent(t.Context(), req) }
		// Hai phần ba số lượt cho cả hai cùng xếp hàng ở khoá của Máy theo một thứ tự biết trước, để chắc chắn thử đủ hai thứ
		// tự; số còn lại chạy tự do.
		wantDirect := round%3 == 1
		switch round % 3 {
		case 0:
			var running sync.WaitGroup
			running.Go(enrollNew)
			running.Go(unenroll)
			running.Wait()
			wantDirect = enrollErr == nil
		case 1:
			inOrder(t, lockMachineSQL, req.GetMachineId(), unenroll, enrollNew)
		case 2:
			inOrder(t, lockMachineSQL, req.GetMachineId(), enrollNew, unenroll)
		}
		require.NoError(t, unenrolled)
		require.False(t, out.GetExisting())

		require.Equal(t, wantDirect, enrollErr == nil, "%v", enrollErr)
		current := 1
		if enrollErr != nil { // Bản mới tới trước, xin duyệt, rồi việc huỷ đóng yêu cầu của nó.
			require.Equal(t, "APPROVAL_PENDING", rpcerr.Reason(enrollErr))
			require.EqualValues(t, 1, out.GetClosedRequests())
			_, err = enrollOnce(in)
			wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_STALE")
			current = 0
		} else {
			require.Zero(t, out.GetClosedRequests())
			require.NotEqual(t, oldID, newID)
		}
		require.Equal(t, current, countRows(t, managementOwnerDB, `
			SELECT count(*) FROM agent WHERE machine_id = $1 AND lifecycle IN ('active', 'lost')`, req.GetMachineId()))
		require.Zero(t, countRows(t, managementOwnerDB, `
			SELECT count(*) FROM enrollment_request WHERE machine_id = $1 AND status = 'pending'`, req.GetMachineId()))
		require.Zero(t, countRows(t, managementOwnerDB, `
			SELECT count(*) FROM agent a JOIN agent_certificate c USING (agent_id)
			WHERE a.machine_id = $1 AND a.lifecycle = 'unenrolled' AND c.revoked_at IS NULL`, req.GetMachineId()))
	}
}
