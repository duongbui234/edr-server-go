package apigateway

import (
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// Các phép chiếu dưới đây giữ đúng tập trường công khai của 06.11 mục 4.
type machineJSON struct {
	MachineID      string     `json:"machine_id"`
	IdentityStatus string     `json:"identity_status"`
	Hostname       string     `json:"hostname"`
	GroupID        string     `json:"group_id"`
	AgentID        *string    `json:"agent_id"`
	AgentVersion   string     `json:"agent_version"`
	Connection     *string    `json:"connection"`
	Lifecycle      *string    `json:"lifecycle"`
	LastSeenAt     *time.Time `json:"last_seen_at"`
}

type machineCertificateJSON struct {
	SerialHex string     `json:"serial_hex"`
	NotBefore time.Time  `json:"not_before"`
	NotAfter  time.Time  `json:"not_after"`
	RevokedAt *time.Time `json:"revoked_at"`
}

type machineInstallationJSON struct {
	AgentID      string                  `json:"agent_id"`
	InstallID    string                  `json:"install_id"`
	GroupID      string                  `json:"group_id"`
	EnrolledAt   time.Time               `json:"enrolled_at"`
	AgentVersion string                  `json:"agent_version"`
	Lifecycle    string                  `json:"lifecycle"`
	ReplacedBy   *string                 `json:"replaced_by"`
	Certificate  *machineCertificateJSON `json:"certificate"`
}

// listMachines nhận query sau Check và chuyển danh tính từ identity. Agent
// Management giới hạn trang và nhóm; lỗi dưới RPC dùng mã HTTP của 06.11.
func (g *gateway) listMachines(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, identity *iam.CheckedIdentity) {
	query, limit, ok := adminListQuery(r, "q", "group_id", "connection", "lifecycle")
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	for _, values := range query {
		if !utf8.ValidString(values[0]) {
			writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
			return
		}
	}
	out, err := g.admin.ListMachines(r.Context(), &am.ListMachinesRequest{
		Actor: adminActor(identity), Limit: limit, Cursor: query.Get("cursor"),
		Q: query.Get("q"), GroupId: query.Get("group_id"),
		Connection: query.Get("connection"), Lifecycle: query.Get("lifecycle"),
	})
	if err != nil {
		writeAgentAdministrationError(w, session.GetRequestId(), err)
		return
	}
	page := struct {
		adminPageJSON[machineJSON]
		Groups []groupJSON `json:"groups"`
	}{
		adminPageJSON: adminPageJSON[machineJSON]{
			Items: make([]machineJSON, 0, len(out.GetItems())), NextCursor: cursorJSON(out.GetNextCursor()),
		},
		Groups: make([]groupJSON, 0, len(out.GetGroups())),
	}
	for _, machine := range out.GetItems() {
		page.Items = append(page.Items, toMachineJSON(machine))
	}
	for _, group := range out.GetGroups() {
		page.Groups = append(page.Groups, toGroupJSON(group))
	}
	writeJSON(w, http.StatusOK, page)
}

// getMachine lấy Machine ID từ mẫu tuyến rồi chuyển identity đã Check. Lỗi
// đầu vào hoặc RPC trả mã HTTP 06.11; JSON phẳng gồm các phần chi tiết công khai.
func (g *gateway) getMachine(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, identity *iam.CheckedIdentity) {
	id := r.PathValue("machine_id")
	if len(id) != 36 || uuid.Validate(id) != nil || r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.admin.GetMachine(r.Context(), &am.GetMachineRequest{Actor: adminActor(identity), MachineId: id})
	if err != nil || out.GetMachine() == nil {
		writeAgentAdministrationError(w, session.GetRequestId(), err)
		return
	}
	detail := struct {
		machineJSON
		OSVersion             string                    `json:"os_version"`
		SessionOpenedAt       *time.Time                `json:"session_opened_at"`
		Certificate           *machineCertificateJSON   `json:"certificate"`
		UninstallSecretStatus *string                   `json:"uninstall_secret_status"`
		Installations         []machineInstallationJSON `json:"installations"`
	}{
		machineJSON: toMachineJSON(out.GetMachine()), OSVersion: out.GetOsVersion(),
		SessionOpenedAt: optionalTime(out.GetSessionOpenedAt()), Certificate: toMachineCertificateJSON(out.GetCertificate()),
		UninstallSecretStatus: optionalMachineText(out.GetUninstallSecretStatus()),
		Installations:         make([]machineInstallationJSON, 0, len(out.GetInstallations())),
	}
	for _, install := range out.GetInstallations() {
		detail.Installations = append(detail.Installations, machineInstallationJSON{
			AgentID: install.GetAgentId(), InstallID: install.GetInstallId(), GroupID: install.GetGroupId(),
			EnrolledAt: install.GetEnrolledAt().AsTime(), AgentVersion: install.GetAgentVersion(), Lifecycle: install.GetLifecycle(),
			ReplacedBy: optionalMachineText(install.GetReplacedBy()), Certificate: toMachineCertificateJSON(install.GetCertificate()),
		})
	}
	writeJSON(w, http.StatusOK, detail)
}

// toMachineJSON chuyển phần chung, giữ các trường Agent vắng mặt là null.
func toMachineJSON(machine *am.Machine) machineJSON {
	return machineJSON{
		MachineID: machine.GetMachineId(), IdentityStatus: machine.GetIdentityStatus(), Hostname: machine.GetHostname(),
		GroupID: machine.GetGroupId(), AgentID: optionalMachineText(machine.GetAgentId()), AgentVersion: machine.GetAgentVersion(),
		Connection: optionalMachineText(machine.GetConnection()), Lifecycle: optionalMachineText(machine.GetLifecycle()),
		LastSeenAt: optionalTime(machine.GetLastSeenAt()),
	}
}

// toMachineCertificateJSON giữ metadata cert, hoặc null nếu chưa có chứng chỉ.
func toMachineCertificateJSON(cert *am.MachineCertificate) *machineCertificateJSON {
	if cert == nil {
		return nil
	}
	return &machineCertificateJSON{
		SerialHex: cert.GetSerialHex(), NotBefore: cert.GetNotBefore().AsTime(),
		NotAfter: cert.GetNotAfter().AsTime(), RevokedAt: optionalTime(cert.GetRevokedAt()),
	}
}

// optionalMachineText chuyển chuỗi vắng mặt của protobuf thành JSON null.
func optionalMachineText(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
