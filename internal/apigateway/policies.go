package apigateway

import (
	"net/http"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	updates "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
)

// WithAgentPolicies gắn client mTLS của đường cây nhóm và policy (LLD 9.3 mục 23), chạy cùng cổng với phần
// quản trị của Agent Management. Không gắn, hoặc gắn nil, thì các tuyến đó trả 503.
func WithAgentPolicies(client am.AgentPolicyServiceClient) Option {
	return func(g *gateway) { g.policies = client }
}

// WithAgentUpgrades gắn client mTLS của đường phiên bản Agent (06.21 mục 12.3), chạy cùng cổng với phần quản trị. Không
// gắn, hoặc gắn nil, thì GET /agent-versions và tuyến Thử lại trả 503.
func WithAgentUpgrades(client am.AgentUpgradeServiceClient) Option {
	return func(g *gateway) { g.upgrades = client }
}

// registerPolicies nối các tuyến cây nhóm và policy (LLD 9.3 mục 23.3) với hành động mà Identity & Access phải
// trả về cho đúng mẫu tuyến đó. GET và POST /agent-groups đã có từ trước, ở registerAgentAdministration.
func (g *gateway) registerPolicies() {
	g.protected(http.MethodGet, contract.AgentGroupTreePath, contract.GroupsReadAction, g.withPolicies(g.getGroupTree))
	g.protected(http.MethodPost, contract.RenameAgentGroupPath, contract.GroupsWriteAction, g.withPolicies(g.renameAgentGroup))
	g.protected(http.MethodPost, contract.MoveAgentGroupPath, contract.GroupsWriteAction, g.withPolicies(g.moveAgentGroup))
	g.protected(http.MethodPost, contract.DeleteAgentGroupPath, contract.GroupsWriteAction, g.withPolicies(g.deleteAgentGroup))
	g.protected(http.MethodGet, contract.GroupPolicyPath, contract.PoliciesReadAction, g.withPolicies(g.getGroupPolicy))
	g.protected(http.MethodPut, contract.GroupPolicyPath, contract.PoliciesWriteAction, g.withPolicies(g.saveGroupPolicy))
	g.protected(http.MethodGet, contract.PolicyVersionsPath, contract.PoliciesReadAction, g.withPolicies(g.listPolicyVersions))
	g.protected(http.MethodGet, contract.PolicyVersionPath, contract.PoliciesReadAction, g.withPolicies(g.getPolicyVersion))
	g.protected(http.MethodPost, contract.RestorePolicyPath, contract.PoliciesWriteAction, g.withPolicies(g.restorePolicyVersion))
	g.protected(http.MethodGet, contract.AgentVersionsPath, updates.PackagesRead, g.withUpgrades(g.listAgentVersions))
	g.protected(http.MethodPost, contract.RetryUpgradePath, contract.RetryUpgradeAction, g.withUpgrades(g.retryUpgrade))
	// Ngừng, Máy lỗi và mở khoá (06.21 mục 12.4). Ghi cần packages.write; phạm vi toàn bộ do Agent Management kiểm.
	g.protected(http.MethodGet, contract.VersionFailuresPath, updates.PackagesRead, g.withUpgrades(g.listVersionFailures))
	g.protected(http.MethodPost, contract.ResumeVersionPath, updates.PackagesWrite, g.withUpgrades(g.resumeAgentVersion))
	g.protected(http.MethodPost, contract.UnlockUpgradesPath, updates.PackagesWrite, g.withUpgrades(g.unlockAgentUpgrades))
}

// withUpgrades như withPolicies, cho các tuyến phiên bản Agent.
func (g *gateway) withUpgrades(handler protectedHandler) protectedHandler {
	return func(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, identity *iam.CheckedIdentity) {
		if g.upgrades == nil {
			writeAuthError(w, session.GetRequestId(), auth.Unavailable)
			return
		}
		handler(w, r, session, identity)
	}
}

// withPolicies chặn handler khi chưa gắn client: trả 503 thay vì gọi qua con trỏ nil.
func (g *gateway) withPolicies(handler protectedHandler) protectedHandler {
	return func(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, identity *iam.CheckedIdentity) {
		if g.policies == nil {
			writeAuthError(w, session.GetRequestId(), auth.Unavailable)
			return
		}
		handler(w, r, session, identity)
	}
}

// groupRefusals là câu trả cho mỗi lý do Agent Management từ chối sửa cây hoặc policy (LLD 9.3 mục 23.3, 9.4 mục 8.4).
// Mọi lý do trong bảng ra HTTP 409 với mã cùng tên; Console tự ghép tên nhóm và con số vào câu của nó.
var groupRefusals = map[string]string{
	contract.GroupChanged:          "Nhóm vừa được người khác sửa.",
	contract.GroupTooDeep:          "Cây nhóm chỉ có tối đa 5 tầng.",
	contract.GroupCycle:            "Không dời được nhóm vào chính nhánh của nó.",
	contract.GroupLimit:            "Đã chạm số nhóm tối đa.",
	contract.GroupRootFixed:        "Không đổi tên, dời hay xoá được nhóm gốc.",
	contract.GroupNotEmpty:         "Nhóm còn Máy, nhóm con hoặc token còn hiệu lực.",
	contract.TrialGroupInUse:       "Nhóm này đang dùng để thử bộ nhận diện. Chọn nhóm thử khác trước.",
	contract.PolicyVersionConflict: "Có người vừa lưu policy của nhóm này.",
	contract.PolicySectionLocked:   "Nhóm phía trên đang khoá mục này.",
	contract.PolicyImpactChanged:   "Danh sách nhóm mất giá trị riêng đã đổi, hãy xác nhận lại.",
	contract.PolicyTooManyEntries:  "Quá số mục loại trừ và chặn được phép.",
	contract.PolicyTooLarge:        "Danh sách loại trừ và chặn của cả cây nhóm quá lớn.",

	contract.AgentVersionUnavailable: "Phiên bản này không còn trong kho gói.",
	contract.AgentVersionHalted:      "Server đang ngừng phiên bản này.",
	contract.DowngradeCountChanged:   "Nhóm vừa có thêm Máy, xem lại trước khi hạ.",
	contract.UpgradeNotFailed:        "Máy không còn lỗi ở phiên bản này.",
	contract.VersionNotHalted:        "Phiên bản này không còn đang ngừng ở lần đang xem.",
	contract.UpgradesNotLocked:       "Khoá này đã được mở, hoặc database vừa được khôi phục thêm lần nữa.",
	contract.UpgradeTargetsChanged:   "Đích vừa được đổi, xem lại trước khi mở.",
}
