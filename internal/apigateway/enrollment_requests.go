package apigateway

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

type enrollmentInstallationJSON struct {
	InstallID    string    `json:"install_id"`
	Hostname     string    `json:"hostname"`
	OSVersion    string    `json:"os_version"`
	AgentVersion string    `json:"agent_version"`
	Group        groupJSON `json:"group"`
}

type previousEnrollmentJSON struct {
	enrollmentInstallationJSON
	AgentID   string `json:"agent_id"`
	Lifecycle string `json:"lifecycle"`
}

type incomingEnrollmentJSON struct {
	enrollmentInstallationJSON
	TokenID string `json:"token_id"`
}

type enrollmentRequestJSON struct {
	RequestID          string                 `json:"request_id"`
	MachineID          string                 `json:"machine_id"`
	Status             string                 `json:"status"`
	CreatedAt          time.Time              `json:"created_at"`
	ExpiresAt          time.Time              `json:"expires_at"`
	DecidedAt          *time.Time             `json:"decided_at"`
	ConflictReason     string                 `json:"conflict_reason"`
	Previous           previousEnrollmentJSON `json:"previous"`
	Incoming           incomingEnrollmentJSON `json:"incoming"`
	IssuedAgentID      *string                `json:"issued_agent_id"`
	TokenFailureReason *string                `json:"token_failure_reason"`
}

// listEnrollmentRequests chuyển truy vấn đã kiểm và identity từ IAM qua mTLS.
func (g *gateway) listEnrollmentRequests(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, identity *iam.CheckedIdentity) {
	query, limit, ok := adminListQuery(r, "machine_id", "status")
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.admin.ListEnrollmentRequests(r.Context(), &am.ListEnrollmentRequestsRequest{
		Actor: adminActor(identity), Limit: limit, Cursor: query.Get("cursor"),
		MachineId: query.Get("machine_id"), Status: query.Get("status"),
	})
	if err != nil {
		writeAgentAdministrationError(w, session.GetRequestId(), err)
		return
	}
	page := adminPageJSON[enrollmentRequestJSON]{
		Items: make([]enrollmentRequestJSON, 0, len(out.GetItems())), NextCursor: cursorJSON(out.GetNextCursor()),
	}
	for _, item := range out.GetItems() {
		page.Items = append(page.Items, toEnrollmentRequestJSON(item))
	}
	writeJSON(w, http.StatusOK, page)
}

// getEnrollmentRequest đọc đúng request_id từ tuyến, sau khi IAM kiểm quyền.
func (g *gateway) getEnrollmentRequest(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, identity *iam.CheckedIdentity) {
	id := r.PathValue("request_id")
	if uuid.Validate(id) != nil || r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.admin.GetEnrollmentRequest(r.Context(), &am.GetEnrollmentRequestRequest{Actor: adminActor(identity), RequestId: id})
	if err != nil {
		writeAgentAdministrationError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, toEnrollmentRequestJSON(out.GetRequest()))
}

// enrollmentDecisionIDs kiểm ID hồ sơ và Agent mà Administrator vừa xem.
// Trả false khi đường dẫn, query hay body nằm ngoài hợp đồng 06.11.
func enrollmentDecisionIDs(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	var body struct {
		ExpectedAgentID string `json:"expected_agent_id"`
	}
	id := r.PathValue("request_id")
	valid := uuid.Validate(id) == nil && r.URL.RawQuery == "" && readBody(w, r, &body) && uuid.Validate(body.ExpectedAgentID) == nil
	return id, body.ExpectedAgentID, valid
}

// approveEnrollmentRequest chuyển quyết định và actor đã qua IAM tới Agent
// Management. Chỉ trả bản chiếu hồ sơ sau khi quyết định được lưu.
func (g *gateway) approveEnrollmentRequest(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, identity *iam.CheckedIdentity) {
	id, expected, valid := enrollmentDecisionIDs(w, r)
	if !valid {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.admin.ApproveEnrollmentRequest(r.Context(), &am.ApproveEnrollmentRequestRequest{
		Actor:           adminActor(identity), // Vai trò và nhóm đã kiểm qua IAM.
		RequestId:       id,                   // Hồ sơ được chọn trên Console.
		ExpectedAgentId: expected,             // Agent đang được đối chiếu khi gửi.
	})
	if err != nil {
		writeAgentAdministrationError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, toEnrollmentRequestJSON(out.GetRequest()))
}

// rejectEnrollmentRequest nhận expected_agent_id sau khi IAM kiểm CSRF.
func (g *gateway) rejectEnrollmentRequest(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, identity *iam.CheckedIdentity) {
	id, expected, valid := enrollmentDecisionIDs(w, r)
	if !valid {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.admin.RejectEnrollmentRequest(r.Context(), &am.RejectEnrollmentRequestRequest{
		Actor: adminActor(identity), RequestId: id, ExpectedAgentId: expected,
	})
	if err != nil {
		writeAgentAdministrationError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, toEnrollmentRequestJSON(out.GetRequest()))
}

// toEnrollmentRequestJSON chỉ chiếu các trường 06.11. Các kết quả quyết
// định chưa có được gửi null, giờ lấy từ protobuf theo UTC.
func toEnrollmentRequestJSON(item *am.EnrollmentRequest) enrollmentRequestJSON {
	old, incoming := item.GetPrevious(), item.GetIncoming()
	return enrollmentRequestJSON{
		RequestID: item.GetRequestId(), MachineID: item.GetMachineId(), Status: item.GetStatus(),
		CreatedAt: item.GetCreatedAt().AsTime(), ExpiresAt: item.GetExpiresAt().AsTime(), DecidedAt: optionalTime(item.GetDecidedAt()),
		ConflictReason: item.GetConflictReason(), IssuedAgentID: cursorJSON(item.GetIssuedAgentId()),
		TokenFailureReason: cursorJSON(item.GetTokenFailureReason()),
		Previous: previousEnrollmentJSON{
			enrollmentInstallationJSON: enrollmentInstallationJSON{
				InstallID: old.GetInstallId(), Hostname: old.GetHostname(), OSVersion: old.GetOsVersion(),
				AgentVersion: old.GetAgentVersion(), Group: toGroupJSON(old.GetGroup()),
			},
			AgentID: old.GetAgentId(), Lifecycle: old.GetLifecycle(),
		},
		Incoming: incomingEnrollmentJSON{
			enrollmentInstallationJSON: enrollmentInstallationJSON{
				InstallID: incoming.GetInstallId(), Hostname: incoming.GetHostname(), OSVersion: incoming.GetOsVersion(),
				AgentVersion: incoming.GetAgentVersion(), Group: toGroupJSON(incoming.GetGroup()),
			},
			TokenID: incoming.GetTokenId(),
		},
	}
}
