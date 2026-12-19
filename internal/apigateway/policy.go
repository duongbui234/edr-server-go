package apigateway

import (
	"net/http"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// policyJSON là lược đồ SecurityPolicy của OpenAPI 06.23. Con trỏ phân biệt
// trường thiếu với giá trị 0/false: mọi trường đều bắt buộc khi ghi.
type policyJSON struct {
	Version                 *int64    `json:"version"`
	MinPasswordLength       *int32    `json:"min_password_length"`
	RequireUppercase        *bool     `json:"require_uppercase"`
	RequireLowercase        *bool     `json:"require_lowercase"`
	RequireDigit            *bool     `json:"require_digit"`
	RequireSpecialCharacter *bool     `json:"require_special_character"`
	MaxPasswordAgeDays      *int32    `json:"max_password_age_days"`
	PasswordHistoryCount    *int32    `json:"password_history_count"`
	FailedLoginLimit        *int32    `json:"failed_login_limit"`
	TemporaryLockSeconds    *int32    `json:"temporary_lock_seconds"`
	MaxConcurrentSessions   *int32    `json:"max_concurrent_sessions"`
	IdleTimeoutSeconds      *int32    `json:"idle_timeout_seconds"`
	AbsoluteTimeoutSeconds  *int32    `json:"absolute_timeout_seconds"`
	AllowedAdminCIDRs       *[]string `json:"allowed_admin_cidrs"`
}

// complete cho biết thân JSON có đủ mọi trường bắt buộc.
func (p policyJSON) complete() bool {
	return p.Version != nil && p.MinPasswordLength != nil && p.RequireUppercase != nil &&
		p.RequireLowercase != nil && p.RequireDigit != nil && p.RequireSpecialCharacter != nil &&
		p.MaxPasswordAgeDays != nil && p.PasswordHistoryCount != nil && p.FailedLoginLimit != nil &&
		p.TemporaryLockSeconds != nil && p.MaxConcurrentSessions != nil && p.IdleTimeoutSeconds != nil &&
		p.AbsoluteTimeoutSeconds != nil && p.AllowedAdminCIDRs != nil
}

// toProto chuyển thân đã đủ trường sang hợp đồng gRPC; IAM kiểm giới hạn.
func (p policyJSON) toProto() *iam.SecurityPolicy {
	return &iam.SecurityPolicy{
		Version: *p.Version, MinPasswordLength: *p.MinPasswordLength,
		RequireUppercase: *p.RequireUppercase, RequireLowercase: *p.RequireLowercase,
		RequireDigit: *p.RequireDigit, RequireSpecialCharacter: *p.RequireSpecialCharacter,
		MaxPasswordAgeDays: *p.MaxPasswordAgeDays, PasswordHistoryCount: *p.PasswordHistoryCount,
		FailedLoginLimit: *p.FailedLoginLimit, TemporaryLockSeconds: *p.TemporaryLockSeconds,
		MaxConcurrentSessions: *p.MaxConcurrentSessions, IdleTimeoutSeconds: *p.IdleTimeoutSeconds,
		AbsoluteTimeoutSeconds: *p.AbsoluteTimeoutSeconds, AllowedAdminCidrs: *p.AllowedAdminCIDRs,
	}
}

// writePolicy kết xuất cấu hình IAM trả về theo OpenAPI với status code.
// Trả 503 nếu IAM gửi phản hồi thiếu cấu hình.
func writePolicy(w http.ResponseWriter, id string, code int, p *iam.SecurityPolicy) {
	if p == nil || p.GetVersion() < 1 || len(p.GetAllowedAdminCidrs()) == 0 {
		writeAuthError(w, id, contract.Unavailable)
		return
	}
	writeJSON(w, code, map[string]any{
		"version": p.Version, "min_password_length": p.MinPasswordLength,
		"require_uppercase": p.RequireUppercase, "require_lowercase": p.RequireLowercase,
		"require_digit": p.RequireDigit, "require_special_character": p.RequireSpecialCharacter,
		"max_password_age_days": p.MaxPasswordAgeDays, "password_history_count": p.PasswordHistoryCount,
		"failed_login_limit": p.FailedLoginLimit, "temporary_lock_seconds": p.TemporaryLockSeconds,
		"max_concurrent_sessions": p.MaxConcurrentSessions, "idle_timeout_seconds": p.IdleTimeoutSeconds,
		"absolute_timeout_seconds": p.AbsoluteTimeoutSeconds, "allowed_admin_cidrs": p.AllowedAdminCidrs,
	})
}

// getSecurityPolicy trả cấu hình hiện hành cho Administrator.
func (g *gateway) getSecurityPolicy(w http.ResponseWriter, r *http.Request, in *iam.SessionRequest, _ *iam.CheckedIdentity) {
	out, err := g.auth.GetSecurityPolicy(r.Context(), &iam.GetSecurityPolicyRequest{Session: in})
	if err != nil {
		writeRPCError(w, in.RequestId, err)
		return
	}
	writePolicy(w, in.RequestId, http.StatusOK, out.GetPolicy())
}

// updateSecurityPolicy gửi toàn bộ cấu hình kèm version đã đọc. IAM kiểm
// giới hạn, xung đột phiên bản và IP của người sửa (lấy từ kết nối, không từ header).
func (g *gateway) updateSecurityPolicy(w http.ResponseWriter, r *http.Request, in *iam.SessionRequest, _ *iam.CheckedIdentity) {
	var body policyJSON
	if !readBody(w, r, &body) || !body.complete() {
		writeAuthError(w, in.RequestId, contract.InvalidRequest)
		return
	}
	out, err := g.auth.UpdateSecurityPolicy(r.Context(), &iam.UpdateSecurityPolicyRequest{Session: in, Policy: body.toProto()})
	if err != nil {
		writeRPCError(w, in.RequestId, err)
		return
	}
	writePolicy(w, in.RequestId, http.StatusOK, out.GetPolicy())
}
