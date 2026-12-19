package integration

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	enroll "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// TestEnrollmentApprovalRace cho hai bản cài tranh quyền thay Agent cũ, rồi
// cài lần ba trên cùng Máy. RPC quản trị và Enroll đều qua TLS thật.
func TestEnrollmentApprovalRace(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	admin, actor := pendingAdmin(t, l)
	token := l.createToken(t, 3)
	guid := uuid.NewString()
	initial := pendingEnrollInput(t, token, guid)
	old, err := l.enrollRaw(t, initial)
	require.NoError(t, err)

	candidates := []*enroll.EnrollRequest{pendingEnrollInput(t, token, guid), pendingEnrollInput(t, token, guid)}
	for _, in := range candidates {
		_, err := l.enrollRaw(t, in)
		wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")
	}
	require.Equal(t, 1, l.tokenUses(t, token))
	requests := listApprovalRequests(t, admin, actor, old.GetAgentId())
	require.Len(t, requests, 2)
	limited := proto.CloneOf(actor)
	limited.AllGroups, limited.GroupIds = false, []string{uuid.NewString()}
	_, err = admin.ApproveEnrollmentRequest(t.Context(), approvalRequest(limited, requests[0]))
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	_, err = am.NewAgentAdministrationServiceClient(l.agentManagement).ApproveEnrollmentRequest(t.Context(), approvalRequest(actor, requests[0]))
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	type outcome struct {
		request *am.ApproveEnrollmentRequestRequest
		result  *am.EnrollmentRequest
		err     error
	}
	begin, outcomes := make(chan struct{}), make(chan outcome, 2)
	for _, item := range requests {
		req := approvalRequest(actor, item)
		go func() {
			<-begin
			result, err := admin.ApproveEnrollmentRequest(t.Context(), req)
			outcomes <- outcome{req, result.GetRequest(), err}
		}()
	}
	close(begin)
	winner, loser := <-outcomes, <-outcomes
	if winner.err != nil {
		winner, loser = loser, winner
	}
	require.NoError(t, winner.err)
	wantEnrollError(t, loser.err, codes.FailedPrecondition, "APPROVAL_STALE")
	require.Equal(t, "approved", winner.result.GetStatus())
	require.Equal(t, 2, l.tokenUses(t, token))
	repeated, err := admin.ApproveEnrollmentRequest(t.Context(), winner.request)
	require.NoError(t, err)
	require.True(t, proto.Equal(winner.result, repeated.GetRequest()))

	var issued *enroll.EnrollResponse
	for _, in := range candidates {
		got, err := l.enrollRaw(t, in)
		if in.GetInstallId() != winner.result.GetIncoming().GetInstallId() {
			wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_STALE")
			continue
		}
		require.NoError(t, err)
		require.Equal(t, winner.result.GetIssuedAgentId(), got.GetAgentId())
		require.Empty(t, got.GetUninstallSecret())
		retry, err := l.enrollRaw(t, in)
		require.NoError(t, err)
		require.True(t, proto.Equal(got, retry))
		issued = got
	}
	require.NotNil(t, issued)
	_, err = l.enrollRaw(t, initial)
	wantEnrollError(t, err, codes.FailedPrecondition, "ENROLLMENT_AGENT_TERMINATED")

	third := pendingEnrollInput(t, token, guid)
	_, err = l.enrollRaw(t, third)
	wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")
	requests = listApprovalRequests(t, admin, actor, issued.GetAgentId())
	require.Len(t, requests, 1)
	approved, err := admin.ApproveEnrollmentRequest(t.Context(), approvalRequest(actor, requests[0]))
	require.NoError(t, err)
	last, err := l.enrollRaw(t, third) // Token đã hết lượt sau commit vẫn lấy được chứng chỉ.
	require.NoError(t, err)
	require.Equal(t, approved.GetRequest().GetIssuedAgentId(), last.GetAgentId())
	require.Equal(t, 3, l.tokenUses(t, token))

	machineID := winner.result.GetMachineId()
	detail, err := admin.GetMachine(t.Context(), &am.GetMachineRequest{Actor: actor, MachineId: machineID})
	require.NoError(t, err)
	require.Equal(t, last.GetAgentId(), detail.GetMachine().GetAgentId())
	installations := detail.GetInstallations()
	require.Len(t, installations, 3)
	history := make(map[string]*am.MachineInstallation)
	for _, item := range installations {
		history[item.GetAgentId()] = item
	}
	require.Equal(t, "active", history[last.GetAgentId()].GetLifecycle())
	require.Equal(t, issued.GetAgentId(), history[old.GetAgentId()].GetReplacedBy())
	require.Equal(t, last.GetAgentId(), history[issued.GetAgentId()].GetReplacedBy())
	require.NotNil(t, history[old.GetAgentId()].GetCertificate().GetRevokedAt())
	require.NotNil(t, history[issued.GetAgentId()].GetCertificate().GetRevokedAt())
	require.Nil(t, history[last.GetAgentId()].GetCertificate().GetRevokedAt())
	// Ticket 17 mục 6: bảng Máy (cùng RPC Console dùng) chỉ có một dòng cho
	// KT-05, mang Agent mới nhất; tìm theo Machine ID để không lẫn ca khác.
	rows, err := admin.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: actor, Q: machineID})
	require.NoError(t, err)
	require.Len(t, rows.GetItems(), 1)
	require.Equal(t, machineID, rows.GetItems()[0].GetMachineId())
	require.Equal(t, last.GetAgentId(), rows.GetItems()[0].GetAgentId())
	// PostgreSQL cũng chỉ giữ một Máy cho GUID và ba Agent đều thuộc Máy đó.
	var machines, agentMachines int
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
		SELECT (SELECT count(*) FROM machine WHERE guid_key = $1),
		       (SELECT count(DISTINCT machine_id) FROM agent WHERE agent_id IN ($2, $3, $4))`,
		guid, old.GetAgentId(), issued.GetAgentId(), last.GetAgentId()).Scan(&machines, &agentMachines))
	require.Equal(t, 1, machines)
	require.Equal(t, 1, agentMachines)
	var alerts, occurrenceIDs, audits int
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
		SELECT count(*), count(DISTINCT occurrence_id),
		    (SELECT count(*) FROM audit_events WHERE action = 'enrollment_request.approve'
		        AND object_id IN ($2, $3) AND outcome = 'success')
		FROM agent_alert_outbox WHERE machine_id = $1 AND kind = 'agent.replaced'`,
		machineID, winner.request.GetRequestId(), requests[0].GetRequestId()).Scan(&alerts, &occurrenceIDs, &audits))
	require.Equal(t, 2, alerts)
	require.Equal(t, 2, occurrenceIDs)
	require.Equal(t, 2, audits)
}

// listApprovalRequests chỉ lấy hồ sơ theo Agent mục tiêu của ca thử,
// để các test song song có thể dùng chung PostgreSQL.
func listApprovalRequests(t *testing.T, admin am.AgentAdministrationServiceClient, actor *am.AdminActor, agentID string) []*am.EnrollmentRequest {
	t.Helper()
	out, err := admin.ListEnrollmentRequests(t.Context(), &am.ListEnrollmentRequestsRequest{Actor: actor, Limit: 100})
	require.NoError(t, err)
	var matches []*am.EnrollmentRequest
	for _, item := range out.GetItems() {
		if item.GetPrevious().GetAgentId() == agentID {
			matches = append(matches, item)
		}
	}
	return matches
}

// approvalRequest gửi đúng yêu cầu và Agent Administrator vừa đọc.
func approvalRequest(actor *am.AdminActor, item *am.EnrollmentRequest) *am.ApproveEnrollmentRequestRequest {
	return &am.ApproveEnrollmentRequestRequest{
		Actor: actor, RequestId: item.GetRequestId(), ExpectedAgentId: item.GetPrevious().GetAgentId(),
	}
}

// TestEnrollmentApprovalRechecksValidity thử hồ sơ hết hạn, token bị thu
// hồi, hết hạn và một Máy khác lấy lượt cuối. Agent cũ vẫn hiện hành.
func TestEnrollmentApprovalRechecksValidity(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	admin, actor := pendingAdmin(t, l)
	ctx := t.Context()
	for _, tc := range []struct {
		reason       string     // Mã quyết định của đường quản trị và Enroll.
		enrollCode   codes.Code // Trạng thái gRPC của lần hỏi từ Agent.
		failedStatus string     // Trạng thái hồ sơ được giữ cho lần hỏi.
		failUses     int        // Số lượt đã dùng bởi Máy khác.
	}{
		{"APPROVAL_EXPIRED", codes.FailedPrecondition, "expired", 0},
		{"TOKEN_INVALID", codes.PermissionDenied, "token_unusable", 0},
		{"TOKEN_EXPIRED", codes.PermissionDenied, "token_unusable", 0},
		{"TOKEN_EXHAUSTED", codes.FailedPrecondition, "token_unusable", 1},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			guid := uuid.NewString()
			old, err := l.enrollRaw(t, pendingEnrollInput(t, l.createToken(t, 1), guid))
			require.NoError(t, err)
			token := l.createToken(t, 1)
			in := pendingEnrollInput(t, token, guid)
			_, err = l.enrollRaw(t, in)
			wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")
			items := listApprovalRequests(t, admin, actor, old.GetAgentId())
			require.Len(t, items, 1)
			item := items[0]
			switch tc.reason {
			case "APPROVAL_EXPIRED":
				_, err := managementOwnerDB.ExecContext(ctx, `UPDATE enrollment_request
					SET created_at = clock_timestamp() - interval '25 hours', expires_at = clock_timestamp() - interval '1 hour'
					WHERE request_id = $1`, item.GetRequestId())
				require.NoError(t, err)
			case "TOKEN_INVALID":
				_, err := admin.RevokeEnrollmentToken(ctx, &am.RevokeEnrollmentTokenRequest{Actor: actor, TokenId: item.GetIncoming().GetTokenId()})
				require.NoError(t, err)
			case "TOKEN_EXPIRED":
				_, err := managementOwnerDB.ExecContext(ctx, `UPDATE enrollment_token
					SET expires_at = clock_timestamp() WHERE token_id = $1`, item.GetIncoming().GetTokenId())
				require.NoError(t, err)
			case "TOKEN_EXHAUSTED":
				_, err := l.enrollRaw(t, pendingEnrollInput(t, token, uuid.NewString()))
				require.NoError(t, err)
			}
			for range 2 {
				_, err := admin.ApproveEnrollmentRequest(ctx, approvalRequest(actor, item))
				wantEnrollError(t, err, codes.FailedPrecondition, tc.reason)
			}
			_, err = l.enrollRaw(t, in)
			wantEnrollError(t, err, tc.enrollCode, tc.reason)
			require.Equal(t, tc.failUses, l.tokenUses(t, token))
			state, err := admin.GetEnrollmentRequest(ctx, &am.GetEnrollmentRequestRequest{Actor: actor, RequestId: item.GetRequestId()})
			require.NoError(t, err)
			require.Equal(t, tc.failedStatus, state.GetRequest().GetStatus())
			require.Empty(t, state.GetRequest().GetIssuedAgentId())
			detail, err := admin.GetMachine(ctx, &am.GetMachineRequest{Actor: actor, MachineId: item.GetMachineId()})
			require.NoError(t, err)
			require.Equal(t, old.GetAgentId(), detail.GetMachine().GetAgentId())
			require.Nil(t, detail.GetCertificate().GetRevokedAt())
			require.Len(t, detail.GetInstallations(), 1)
		})
	}
}

// checkEnrollmentApprovalHTTPS gọi REST của Console với bộ IAM/Agent
// Management thật. Khi audit lỗi, Agent cũ vẫn nối được. Sau khi duyệt, cổng
// Agent đóng phiên cũ và chấp nhận chứng chỉ do Enroll trả lại cho bản cài mới.
func checkEnrollmentApprovalHTTPS(t *testing.T, l *lab, admin tokenConsoleSession, limited []tokenConsoleSession,
	call func(tokenConsoleSession, string, string, string, int, string) ([]byte, []*http.Cookie),
) {
	t.Helper()
	old, oldState := enrolledAgent(t, l, l.createToken(t, 1))
	oldSession := openSession(t, l, old, oldState)
	guid := l.storedAgent(t, old.AgentID).machineGUID
	token := l.createToken(t, 1)
	in := pendingEnrollInput(t, token, guid)
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)
	in.CsrDer = enrollCSR(t, "KT-05 cài lại", key)
	_, err = l.enrollRaw(t, in)
	wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")

	const requestsPath = "/enrollment-requests"
	var page struct {
		Items []struct {
			RequestID string `json:"request_id"`
			MachineID string `json:"machine_id"`
			Incoming  struct {
				InstallID string `json:"install_id"`
			}
		}
	}
	data, _ := call(admin, http.MethodGet, requestsPath, "", http.StatusOK, "")
	require.NoError(t, json.Unmarshal(data, &page))
	var requestID, machineID string
	for _, item := range page.Items {
		if item.Incoming.InstallID == in.GetInstallId() {
			requestID, machineID = item.RequestID, item.MachineID
		}
	}
	id, err := uuid.Parse(requestID)
	require.NoError(t, err)
	approve := requestsPath + "/" + id.String() + "/approve"
	body := fmt.Sprintf(`{"expected_agent_id":%q}`, old.AgentID)
	for _, user := range limited {
		call(user, http.MethodGet, requestsPath, "", http.StatusForbidden, "FORBIDDEN")
		call(user, http.MethodPost, approve, body, http.StatusForbidden, "FORBIDDEN")
	}
	call(tokenConsoleSession{cookie: admin.cookie}, http.MethodPost, approve, body, http.StatusForbidden, "CSRF_INVALID")
	call(admin, http.MethodPost, approve, `{}`, http.StatusBadRequest, "INVALID_REQUEST")
	call(admin, http.MethodPost, approve, fmt.Sprintf(`{"expected_agent_id":%q}`, uuid.NewString()), http.StatusConflict, "APPROVAL_STALE")

	// Constraint chỉ chặn audit duyệt của hồ sơ này. UUID đi từ parse ở trên.
	_, err = managementOwnerDB.ExecContext(t.Context(), fmt.Sprintf(`ALTER TABLE audit_events
		ADD CONSTRAINT test_approval_audit_reject CHECK (action <> 'enrollment_request.approve' OR object_id <> '%s') NOT VALID`, id))
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := managementOwnerDB.Exec(`ALTER TABLE audit_events DROP CONSTRAINT IF EXISTS test_approval_audit_reject`)
		require.NoError(t, err)
	})
	call(admin, http.MethodPost, approve, body, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE")
	require.Zero(t, l.tokenUses(t, token))
	after, _ := call(admin, http.MethodGet, requestsPath+"/"+requestID, "", http.StatusOK, "")
	require.Contains(t, string(after), `"status":"pending"`)
	require.NoError(t, oldSession.Heartbeat())
	var alerts int
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
		SELECT count(*) FROM agent_alert_outbox WHERE machine_id = $1 AND kind = 'agent.replaced'`, machineID).Scan(&alerts))
	require.Zero(t, alerts)
	_, err = managementOwnerDB.ExecContext(t.Context(), `ALTER TABLE audit_events DROP CONSTRAINT test_approval_audit_reject`)
	require.NoError(t, err)

	data, _ = call(admin, http.MethodPost, approve, body, http.StatusOK, "")
	var approved struct {
		Status        string
		IssuedAgentID string `json:"issued_agent_id"`
	}
	require.NoError(t, json.Unmarshal(data, &approved))
	require.Equal(t, "approved", approved.Status)
	retry, _ := call(admin, http.MethodPost, approve, body, http.StatusOK, "")
	require.JSONEq(t, string(data), string(retry))
	issued, err := l.enrollRaw(t, in)
	require.NoError(t, err)
	require.Equal(t, approved.IssuedAgentID, issued.GetAgentId())
	require.Equal(t, 1, l.tokenUses(t, token))

	// Chủ động gửi frame để đọc SessionClosed do lần đồng bộ thu hồi phát.
	_, err = oldSession.Send(&uplink.AgentFrame{Body: &uplink.AgentFrame_Heartbeat{Heartbeat: &uplink.Heartbeat{}}})
	require.ErrorIs(t, err, agentsim.ErrCertRevoked)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err = agentsim.OpenSession(ctx, l.simConfig(""), old, oldState)
	require.ErrorIs(t, err, agentsim.ErrCertRevoked)
	next := agentsim.Identity{AgentID: issued.GetAgentId(), InstallID: in.GetInstallId(), CertificateDER: issued.GetCertificateDer(), PrivateKey: key}
	require.NoError(t, ticket19Hello(t, ticket19Dial(t, l, next), next, openState(t), next.InstallID, guid, uplink.CloseReason_CLOSE_REASON_UNSPECIFIED))
}
