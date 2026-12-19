package apigateway

import (
	"net/http"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// emergencyRevokeCertificate nhận định danh đích từ r và danh tính đã qua
// Check từ session, identity. Gateway từ chối định dạng sai, rồi chỉ trả 204
// vào w sau khi Agent Management xác nhận đã thu hồi đúng đối tượng.
func (g *gateway) emergencyRevokeCertificate(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, identity *iam.CheckedIdentity) {
	machineID, agentID, serial := r.PathValue("machine_id"), r.PathValue("agent_id"), r.PathValue("serial_hex")
	var body struct {
		Reason string `json:"reason"`
	}
	if r.URL.RawQuery != "" || len(machineID) != 36 || uuid.Validate(machineID) != nil ||
		len(agentID) != 36 || uuid.Validate(agentID) != nil || !contract.ValidSerialHex(serial) ||
		!readBody(w, r, &body) || !contract.ValidEmergencyRevokeReason(body.Reason) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	_, err := g.admin.EmergencyRevokeCertificate(r.Context(), &am.EmergencyRevokeCertificateRequest{
		Actor:     adminActor(identity), // Không nhận header danh tính do người dùng gửi.
		MachineId: machineID,            // Chuỗi đích được kiểm lại với Agent và chứng chỉ trong DB.
		AgentId:   agentID,
		SerialHex: serial,
		Reason:    body.Reason,
	})
	if err != nil {
		writeAgentAdministrationError(w, session.GetRequestId(), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
