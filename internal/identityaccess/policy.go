package identityaccess

import (
	"context"
	"database/sql"
	"net/netip"
	"slices"
	"strings"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// Giới hạn trên của cấu hình. Giới hạn dưới theo OpenAPI 06.23; giới hạn trên
// do người viết đề xuất để chặn giá trị vô nghĩa (chưa chốt với doc 03).
const (
	maxPasswordAgeDays   = 3650   // 10 năm.
	maxPasswordHistory   = 24     // Số hash cũ tối đa được giữ.
	maxFailedLoginLimit  = 100    // Ngưỡng sai liên tiếp tối đa.
	maxLockSeconds       = 86400  // Khoá tạm tối đa một ngày.
	maxConcurrent        = 100    // Phiên đồng thời tối đa của một tài khoản.
	maxTimeoutSeconds    = 604800 // Hạn phiên tối đa bảy ngày.
	maxAllowedAdminCIDRs = 64     // Số dải CIDR tối đa.
)

// policyProto chiếu ảnh cấu hình p sang hợp đồng gRPC.
func policyProto(p policy) *iam.SecurityPolicy {
	return &iam.SecurityPolicy{
		Version: p.version, MinPasswordLength: int32(p.rules.minLength), // #nosec G115 -- CHECK ở DB giới hạn 12..64
		RequireUppercase: p.rules.uppercase, RequireLowercase: p.rules.lowercase,
		RequireDigit: p.rules.digit, RequireSpecialCharacter: p.rules.special,
		MaxPasswordAgeDays:     int32(p.maxAgeDays),      // #nosec G115 -- giới hạn khi ghi
		PasswordHistoryCount:   int32(p.rules.history),   // #nosec G115 -- giới hạn khi ghi
		FailedLoginLimit:       int32(p.failedLimit),     // #nosec G115 -- giới hạn khi ghi
		TemporaryLockSeconds:   int32(p.lockSeconds),     // #nosec G115 -- giới hạn khi ghi
		MaxConcurrentSessions:  int32(p.maxSessions),     // #nosec G115 -- giới hạn khi ghi
		IdleTimeoutSeconds:     int32(p.idleSeconds),     // #nosec G115 -- giới hạn khi ghi
		AbsoluteTimeoutSeconds: int32(p.absoluteSeconds), // #nosec G115 -- giới hạn khi ghi
		AllowedAdminCidrs:      slices.Clone(p.cidrs),
	}
}

// GetSecurityPolicy trả cấu hình hiện hành cùng phiên bản để màn hình sửa
// gửi lại khi ghi.
func (s *AuthServer) GetSecurityPolicy(ctx context.Context, in *iam.GetSecurityPolicyRequest) (*iam.GetSecurityPolicyResponse, error) {
	var out *iam.SecurityPolicy
	err := s.run(ctx, in.GetSession(), operation{action: contract.SecurityPolicyReadAction, locks: readLocks},
		func(_ *sql.Tx, c *caller, _ *audit.Event) error {
			out = policyProto(c.policy)
			return nil
		})
	if err != nil {
		return nil, err
	}
	return &iam.GetSecurityPolicyResponse{Policy: out}, nil
}

// validatePolicy kiểm giới hạn từng trường của in. Trả CIDR đã chuẩn hoá và
// bản đồ lỗi trường (rỗng khi hợp lệ).
func validatePolicy(in *iam.SecurityPolicy) ([]string, map[string]string) {
	fields := map[string]string{}
	check := func(name string, value, low, high int32) {
		if value < low || value > high {
			fields[name] = contract.FieldOutOfRange
		}
	}
	check("min_password_length", in.GetMinPasswordLength(), passwordMin, 64)
	check("max_password_age_days", in.GetMaxPasswordAgeDays(), 0, maxPasswordAgeDays)
	check("password_history_count", in.GetPasswordHistoryCount(), 0, maxPasswordHistory)
	check("failed_login_limit", in.GetFailedLoginLimit(), 1, maxFailedLoginLimit)
	check("temporary_lock_seconds", in.GetTemporaryLockSeconds(), 1, maxLockSeconds)
	check("max_concurrent_sessions", in.GetMaxConcurrentSessions(), 1, maxConcurrent)
	check("idle_timeout_seconds", in.GetIdleTimeoutSeconds(), 1, maxTimeoutSeconds)
	check("absolute_timeout_seconds", in.GetAbsoluteTimeoutSeconds(), 1, maxTimeoutSeconds)
	if n := len(in.GetAllowedAdminCidrs()); n == 0 || n > maxAllowedAdminCIDRs {
		fields["allowed_admin_cidrs"] = contract.FieldOutOfRange
		return nil, fields
	}
	prefixes := make([]netip.Prefix, 0, len(in.GetAllowedAdminCidrs()))
	for _, text := range in.GetAllowedAdminCidrs() {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(text))
		if err != nil {
			fields["allowed_admin_cidrs"] = contract.FieldInvalidCIDR
			return nil, fields
		}
		prefixes = append(prefixes, prefix)
	}
	cidrs, err := orderedAdminCIDRs(prefixes)
	if err != nil {
		fields["allowed_admin_cidrs"] = contract.FieldInvalidCIDR
	}
	return cidrs, fields
}

// UpdateSecurityPolicy ghi cấu hình mới nếu version khớp bản hiện hành và
// danh sách CIDR mới còn chứa IP đã xác thực của người sửa. Trong cùng giao
// dịch: rút ngắn hạn của phiên đang mở theo hạn mới, kết thúc phiên đã quá
// hạn hoặc có IP bị loại. Lỗi audit giữ cấu hình cũ.
func (s *AuthServer) UpdateSecurityPolicy(ctx context.Context, in *iam.UpdateSecurityPolicyRequest) (*iam.UpdateSecurityPolicyResponse, error) {
	next := in.GetPolicy()
	if next == nil {
		return nil, errInvalidRequest
	}
	var out *iam.SecurityPolicy
	err := s.run(ctx, in.GetSession(), operation{
		action: contract.SecurityPolicyWriteAction, locks: adminLocks, audit: true,
		eventType: "security_policy", objectType: "security_policy", objectID: "security_policy",
	}, func(tx *sql.Tx, c *caller, _ *audit.Event) error {
		cidrs, fields := validatePolicy(next)
		if len(fields) > 0 {
			return validationError(fields)
		}
		if next.GetVersion() != c.policy.version {
			return errPolicyConflict
		}
		// IP lấy từ kết nối mà Gateway quan sát, không từ header tự khai.
		updated := c.policy
		updated.cidrs = cidrs
		if !updated.ipAllowed(c.ip) {
			return errCallerIPExcluded
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE iam_security_policy SET version = version + 1,
			  min_password_length = $1, require_uppercase = $2, require_lowercase = $3, require_digit = $4,
			  require_special_character = $5, max_password_age_days = $6, password_history_count = $7,
			  failed_login_limit = $8, temporary_lock_seconds = $9, max_concurrent_sessions = $10,
			  idle_timeout_seconds = $11, absolute_timeout_seconds = $12,
			  allowed_admin_cidrs = string_to_array($13, ',')::cidr[]
			WHERE singleton
		`, next.GetMinPasswordLength(), next.GetRequireUppercase(), next.GetRequireLowercase(), next.GetRequireDigit(),
			next.GetRequireSpecialCharacter(), next.GetMaxPasswordAgeDays(), next.GetPasswordHistoryCount(),
			next.GetFailedLoginLimit(), next.GetTemporaryLockSeconds(), next.GetMaxConcurrentSessions(),
			next.GetIdleTimeoutSeconds(), next.GetAbsoluteTimeoutSeconds(), strings.Join(cidrs, ",")); err != nil {
			return err
		}
		// Hạn mới chỉ rút ngắn mốc đã cấp; mốc tuyệt đối không bao giờ tăng.
		if _, err := tx.ExecContext(ctx, `
			UPDATE iam_sessions SET
			  absolute_deadline = LEAST(absolute_deadline, created_at + make_interval(secs => $1)),
			  -- GREATEST giữ ràng buộc idle_deadline >= last_active_at; phiên như vậy bị kết thúc ngay sau.
			  idle_deadline = GREATEST(last_active_at, LEAST(idle_deadline,
			    last_active_at + make_interval(secs => $2), created_at + make_interval(secs => $1)))
			WHERE ended_at IS NULL
		`, next.GetAbsoluteTimeoutSeconds(), next.GetIdleTimeoutSeconds()); err != nil {
			return err
		}
		now := s.clock()
		if _, err := tx.ExecContext(ctx, `
			UPDATE iam_sessions SET ended_at = $1, end_reason = 'policy_changed'
			WHERE ended_at IS NULL AND (idle_deadline <= $1 OR absolute_deadline <= $1
			  OR NOT (ip <<= ANY(string_to_array($2, ',')::cidr[])))
		`, now, strings.Join(cidrs, ",")); err != nil {
			return err
		}
		p, err := loadPolicy(ctx, tx, "")
		if err != nil {
			return err
		}
		out = policyProto(p)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &iam.UpdateSecurityPolicyResponse{Policy: out}, nil
}
