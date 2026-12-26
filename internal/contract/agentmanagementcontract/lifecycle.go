package agentmanagementcontract

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Đường dẫn và hành động của huỷ đăng ký, mã gỡ và cấp lại bí mật (LLD 9.7 mục 8.4, 9), dùng chung giữa API Gateway và
// Identity & Access. Cả ba tuyến là POST, có CSRF, chỉ Administrator.
const (
	machineAgentPath          = MachinePath + "/agents/{agent_id}"
	UnenrollAgentPath         = machineAgentPath + "/unenroll"                // Huỷ đăng ký một bản cài.
	UninstallCodesPath        = machineAgentPath + "/uninstall-codes"         // Lấy một mã gỡ.
	RotateUninstallSecretPath = machineAgentPath + "/uninstall-secret/rotate" // #nosec G101 -- đường dẫn tài nguyên của API.

	UnenrollAction       = "agents.unenroll"       // Huỷ đăng ký (Đ11).
	UninstallCodesAction = "uninstall_codes.write" // Lấy mã gỡ và cấp lại bí mật mã gỡ (Đ11).
)

// Reason riêng của phần này trong domain agentmanagement.edr. API Gateway chuyển thành mã lỗi HTTP 409 cùng tên. Dùng
// lại AgentEnded và AgentUnsupported; AgentEnded của cấp lại bí mật và huỷ đăng ký kèm EndedReasonKey trong metadata.
const (
	UninstallSecretNotStored = "UNINSTALL_SECRET_NOT_STORED" // #nosec G101 -- mã lỗi: Agent chưa từng xác nhận đã lưu bí mật.
	UninstallSecretLost      = "UNINSTALL_SECRET_LOST"       // #nosec G101 -- mã lỗi: Agent đã báo mất bí mật.

	// EndedReasonKey là khoá metadata của lỗi AgentEnded, giá trị như ended_reason của TargetAgentEnded: replaced,
	// unenrolled, uninstalled, certificate_revoked, certificate_expired.
	EndedReasonKey = "ended_reason"
)

// LifecycleEnded là giá trị bộ lọc lifecycle của danh sách Máy: Máy không còn Agent hiện hành, bản cài mới nhất đã huỷ
// đăng ký hoặc đã gỡ (Đ5).
const LifecycleEnded = "ended"

// MaxLifecycleReason là số ký tự tối đa của lý do huỷ đăng ký, lấy mã và cấp lại bí mật (Đ2).
const MaxLifecycleReason = 500

// Mốc thời gian của phần này (LLD 9.7 mục 12).
const (
	// UninstallClockSkew là độ lệch cho phép giữa giờ của Máy và giờ server khi xét mã gỡ đã hết hạn (Đ7).
	UninstallClockSkew = 5 * time.Minute
	// SecretOfferRetry: phiên đã được giao một bí mật mới mà chưa báo lưu thì sau khoảng này mới giao lại.
	SecretOfferRetry = time.Hour
	// SecretDoubtClears: sau khôi phục database, bản cài có một phiên dài hơn khoảng này thì hai bên đã đối chiếu xong bí
	// mật, trang thôi cảnh báo mã có thể sai.
	SecretDoubtClears = 10 * time.Minute
	// NotRecognizedRetry là thời gian Gateway hẹn Agent mà server không nhận ra (Đ10).
	NotRecognizedRetry = 5 * time.Minute
)

// Vì sao chưa lấy được mã gỡ của một bản cài (InstallationUninstall.code_availability).
const (
	CodeAvailable   = "available"
	CodeUnsupported = "unsupported" // Agent chưa khai biết kiểm mã.
	CodeNotStored   = "not_stored"  // Agent chưa xác nhận đã lưu bí mật nào.
	CodeLost        = "lost"        // Agent đã báo mất bí mật.
)

// Tình trạng một mã đã cấp (UninstallCodeRecord.status), xét theo đúng thứ tự này.
const (
	CodeSuperseded = "superseded" // Máy đã nhận bí mật mới, mã không còn đúng.
	CodeVoided     = "voided"     // Đã bấm Cấp lại sau lúc cấp mã, Máy chưa nhận bí mật mới.
	CodeExpired    = "expired"
	CodeUsable     = "usable"
)

// Kết luận về mã mà Agent nói đã dùng để gỡ (LLD 9.7 mục 5.3).
const (
	UninstallValid      = "valid"      // Đúng mã đã cấp, còn hạn.
	UninstallExpired    = "expired"    // Mã đã hết hạn lúc server nhận tin.
	UninstallVoided     = "voided"     // Mã cấp trước lần Cấp lại bí mật gần nhất.
	UninstallUnknown    = "unknown"    // Server chưa từng cấp mã này.
	UninstallUnverified = "unverified" // Không có hồ sơ, nhưng database vừa khôi phục nên hồ sơ có thể đã mất (Đ8).
)

// Hành động trong bản ghi kiểm toán (LLD 9.7 mục 9); đối tượng luôn là bản cài. Lúc giao và lúc Agent lưu bí mật vẫn dùng
// agent.uninstall_secret.offer, .stored và .lost.
const (
	AuditUnenroll              = "agent.unenroll"
	AuditUninstallCodeIssue    = "agent.uninstall_code.issue"
	AuditUninstallSecretRotate = "agent.uninstall_secret.rotate" // #nosec G101 -- tên hành động kiểm toán.
	AuditUninstall             = "agent.uninstall"               // Người thực hiện là chính Agent.
)

// CleanLifecycleReason bỏ khoảng trắng hai đầu và kiểm lý do là một dòng 1–500 ký tự, không có ký tự điều khiển. API
// Gateway và Agent Management cùng gọi, để hai bên không lệch nhau về lý do nào hợp lệ.
//
// Trả lý do đã cắt và true; chuỗi rỗng và false khi không hợp lệ.
func CleanLifecycleReason(raw string) (string, bool) {
	reason := strings.TrimSpace(raw)
	if reason == "" || !utf8.ValidString(reason) || utf8.RuneCountInString(reason) > MaxLifecycleReason ||
		strings.ContainsFunc(reason, unicode.IsControl) || strings.ContainsAny(reason, "\u2028\u2029") {
		return "", false
	}
	return reason, true
}
