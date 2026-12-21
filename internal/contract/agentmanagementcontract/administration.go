package agentmanagementcontract

// Đường dẫn và hành động được dùng chung giữa API Gateway và Identity & Access (06.11).
const (
	MachinesPath          = "/api/v1/machines"             // Danh sách Máy trên Web Console.
	MachinePath           = MachinesPath + "/{machine_id}" // Chi tiết Máy theo UUID ổn định.
	MachinesReadAction    = "machines.read"                // Quyền đọc Máy của cả ba vai trò Phase 1.
	RevokeCertificatePath = MachinePath + "/agents/{agent_id}/certificates/{serial_hex}/revoke"
	EmergencyRevokeAction = "certificates.emergency_revoke" // Chỉ Administrator với CSRF hợp lệ.

	AgentGroupsPath              = "/api/v1/agent-groups"
	EnrollmentTokensPath         = "/api/v1/enrollment-tokens" // #nosec G101 -- đường dẫn tài nguyên của API.
	RevokeEnrollmentTokenPath    = EnrollmentTokensPath + "/{token_id}/revoke"
	EnrollmentRequestsPath       = "/api/v1/enrollment-requests"
	EnrollmentRequestPath        = EnrollmentRequestsPath + "/{request_id}"
	ApproveEnrollmentRequestPath = EnrollmentRequestPath + "/approve"
	RejectEnrollmentRequestPath  = EnrollmentRequestPath + "/reject"
	EnrollmentReadAction         = "enrollment.read"   // Chỉ Administrator có quyền đối chiếu hai nhóm.
	EnrollmentDecideAction       = "enrollment.decide" // Quyền quyết định, yêu cầu CSRF với HTTP.
	ApprovalStale                = "APPROVAL_STALE"
	ApprovalExpired              = "APPROVAL_EXPIRED"
	ApprovalRejected             = "APPROVAL_REJECTED"
	ApprovalAlreadyDecided       = "APPROVAL_ALREADY_DECIDED"

	GroupsReadAction  = "groups.read"
	GroupsWriteAction = "groups.write"
	TokensReadAction  = "tokens.read"
	TokensWriteAction = "tokens.write"

	MaxGroupNameLength = 200 // Theo ràng buộc của PostgreSQL và OpenAPI.
	DefaultAdminLimit  = 50
	MaxAdminLimit      = 100

	GroupNameConflict = "GROUP_NAME_CONFLICT"
	// ServiceUnavailable: reason duy nhất của domain agentmanagement.edr cho
	// lỗi tạm thời (UNAVAILABLE): database hay kho tạm không trả lời. Bên
	// gọi được thử lại sau thời gian chờ.
	ServiceUnavailable = "SERVICE_UNAVAILABLE"
)

// ValidEmergencyRevokeReason kiểm mã reason từ yêu cầu quản trị theo 06.23.
// Mã ngoài danh sách trả false, không được ghi thành lý do kiểm toán.
func ValidEmergencyRevokeReason(reason string) bool {
	switch reason {
	case "suspected_key_exposure", "confirmed_key_exposure", "other_security_incident":
		return true
	default:
		return false
	}
}

// TokenStatusFilter kiểm status từ query. Rỗng yêu cầu mọi trạng thái.
func TokenStatusFilter(status string) bool {
	switch status {
	case "", "revoked", "expired", "exhausted", "active":
		return true
	default:
		return false
	}
}
