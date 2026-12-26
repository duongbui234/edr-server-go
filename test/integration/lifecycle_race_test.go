package integration

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
)

// TestLifecycleOperationsRace: mọi đường kết thúc hoặc đụng tới một bản cài cùng chạy trên một Máy: huỷ đăng ký, áp tin gỡ, thu
// hồi khẩn cấp, duyệt cài lại, chuyển nhóm, tạo lệnh, lấy mã và cấp lại bí mật. Chúng lấy khoá theo cùng một thứ tự (LLD 9.7 mục
// 3.2) nên không lần nào được chết vì deadlock, và thứ tự nào tới trước thì Máy cũng dừng ở một trạng thái trọn vẹn.
//
// Deadlock không hiện thành lỗi riêng: PostgreSQL huỷ một bên, và lời gọi đó trả UNAVAILABLE.
func TestLifecycleOperationsRace(t *testing.T) {
	t.Parallel()
	l := startUninstallReportLab(t, nil)
	policy, admin := agentPolicyClient(t, l.lab), commandActor("administrator")
	const rounds = 24
	token, to := l.createToken(t, 3*rounds), machineMoveGroup(t)
	// Gọi thẳng Agent Management như Gateway: cổng Agent giới hạn số lần đăng ký theo IP.
	gateway := am.NewAgentManagementServiceClient(l.agentManagement)
	var machines, agents []string
	for range rounds {
		guid := uuid.NewString()
		enrolled, err := gateway.Enroll(t.Context(), &am.EnrollRequest{Request: pendingEnrollInput(t, token, guid), PeerIp: "127.0.0.1"})
		require.NoError(t, err)
		agentID := enrolled.GetResponse().GetAgentId()
		execOwner(t, `UPDATE agent SET supported_commands = '{1}', uninstall_code_version = 1, uninstall_secret_supported = true, uninstall_secret_stored_at = now() WHERE agent_id = $1`, agentID)
		_, err = gateway.Enroll(t.Context(), &am.EnrollRequest{Request: pendingEnrollInput(t, token, guid), PeerIp: "127.0.0.1"})
		require.Equal(t, codes.FailedPrecondition, status.Code(err), "bản cài thứ hai chờ duyệt")
		requests := listApprovalRequests(t, l.admin, admin, agentID)
		require.Len(t, requests, 1)
		machineID, from := machineOf(t, agentID), ""
		revoke := &am.EmergencyRevokeCertificateRequest{Actor: admin, MachineId: machineID, AgentId: agentID, Reason: "suspected_key_exposure"}
		require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
			SELECT a.group_id, c.serial_hex FROM agent a JOIN agent_certificate c USING (agent_id) WHERE a.agent_id = $1`, agentID).Scan(&from, &revoke.SerialHex))
		move := machineMoveRequest(admin, to, from, agentID)

		operations := map[string]func() error{
			"huỷ đăng ký": func() error {
				_, err := l.lifecycle.UnenrollAgent(t.Context(), &am.UnenrollAgentRequest{Actor: admin, MachineId: machineID, AgentId: agentID, Reason: "đua"})
				return err
			},
			"lấy mã": func() error {
				_, err := l.lifecycle.IssueUninstallCode(t.Context(), &am.IssueUninstallCodeRequest{Actor: admin, MachineId: machineID, AgentId: agentID, Reason: "đua", ExpiresInSeconds: 3_600})
				return err
			},
			"cấp lại bí mật": func() error {
				_, err := l.lifecycle.RotateUninstallSecret(t.Context(), &am.RotateUninstallSecretRequest{Actor: admin, MachineId: machineID, AgentId: agentID, Reason: "đua"})
				return err
			},
			"thu hồi khẩn cấp": func() error { _, err := l.admin.EmergencyRevokeCertificate(t.Context(), revoke); return err },
			"duyệt cài lại": func() error {
				_, err := l.admin.ApproveEnrollmentRequest(t.Context(), approvalRequest(admin, requests[0]))
				return err
			},
			"chuyển nhóm": func() error { _, err := policy.MoveMachines(t.Context(), move); return err },
			"tạo lệnh":    func() error { _, err := l.api.CreateScanCommands(t.Context(), scanRequest(admin, agentID)); return err },
			"tin gỡ": func() error {
				l.reports.events(t, agentID, time.Now(), 1, uninstallItem(time.Now(), time.Time{}))
				return nil
			},
		}
		var running sync.WaitGroup
		failed := make(chan string, len(operations))
		for name, run := range operations {
			running.Go(func() {
				if err := run(); err != nil && status.Code(err) != codes.FailedPrecondition {
					failed <- name + ": " + err.Error()
				}
			})
		}
		running.Wait()
		close(failed)
		for failure := range failed {
			t.Error(failure)
		}
		machines, agents = append(machines, machineID), append(agents, agentID)
	}
	l.reports.drain(t)

	count := func(query string, ids []string) int { return countRows(t, managementOwnerDB, query, ids) }
	require.Equal(t, rounds, count(`SELECT count(*) FROM agent_uninstall WHERE agent_id = ANY($1::uuid[])`, agents), "tin gỡ nào cũng được áp")
	require.Equal(t, rounds, count(`SELECT count(*) FROM agent WHERE agent_id = ANY($1::uuid[]) AND lifecycle IN ('uninstalled', 'replaced')`, agents))
	require.Zero(t, count(`SELECT count(*) FROM (SELECT 1 FROM agent WHERE machine_id = ANY($1::uuid[]) AND lifecycle IN ('active', 'lost') GROUP BY machine_id HAVING count(*) > 1) m`, machines))
	require.Zero(t, count(`SELECT count(*) FROM agent_certificate WHERE agent_id = ANY($1::uuid[]) AND revoked_at IS NULL`, agents))
	require.Zero(t, count(`SELECT count(*) FROM agent_command WHERE agent_id = ANY($1::uuid[]) AND state IN ('pending', 'sent', 'received', 'running')`, agents))
	require.Zero(t, count(`SELECT count(*) FROM agent_secret_rotation WHERE agent_id = ANY($1::uuid[])`, agents))
	require.Zero(t, count(`SELECT count(*) FROM enrollment_request WHERE machine_id = ANY($1::uuid[]) AND status = 'pending'`, machines))
}
