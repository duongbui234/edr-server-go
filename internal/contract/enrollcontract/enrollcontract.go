// Package enrollcontract giữ phần hợp đồng Enroll (LLD 06.11) mà .proto
// không mô tả được: domain của lỗi, tiền tố token, cách dựng lỗi kèm
// ErrorInfo. Agent Management và Agent Gateway cùng trả lỗi Enroll, mà hai
// container không được import code của nhau (ADR 0001), nên phần chung đặt
// ở đây, cạnh code sinh của hợp đồng (gen/edr/lab/enroll/v1).
//
// Gói chỉ được phụ thuộc code sinh và nền tảng chung, không biết container nào.
package enrollcontract

import (
	"time"

	"google.golang.org/grpc/codes"

	enrollv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Domain là domain trong google.rpc.ErrorInfo của mọi lỗi Enroll (06.11,
// comment của EnrollErrorReason). Agent đọc reason theo domain này.
const Domain = "enroll.edr"

// TokenPrefix đứng đầu mọi token đăng ký: "edrenr_" + base64url không đệm
// của 32 byte ngẫu nhiên (06.11, "Hợp đồng đăng ký"). Tiền tố cố định để
// công cụ quét bí mật (gitleaks) nhận ra token bị lộ trong mã nguồn hay log.
const TokenPrefix = "edrenr_"

// AgentURIPrefix đứng đầu URI trong SAN của chứng chỉ agent:
// "urn:edr:agent:<agent_id>" (06.11, "CA nội bộ và hồ sơ chứng chỉ"). Agent
// Management ghi URI này khi cấp chứng chỉ; Agent Gateway chỉ lấy agent_id từ
// đây, không từ dữ liệu agent tự gửi (06.1), nên agent không mạo danh được
// agent khác.
const AgentURIPrefix = "urn:edr:agent:"

// Các mã token được lưu khi kiểm lại token trong lúc duyệt thay thế.
const (
	TokenInvalid   = "TOKEN_INVALID"
	TokenExpired   = "TOKEN_EXPIRED"
	TokenExhausted = "TOKEN_EXHAUSTED"
)

// IsTokenFailure nhận mã từ quyết định duyệt, trả true nếu mã cho biết
// bản cài cần đăng ký lại bằng token mới.
func IsTokenFailure(reason string) bool {
	switch reason {
	case TokenInvalid, TokenExpired, TokenExhausted:
		return true
	default:
		return false
	}
}

// Error tạo lỗi Enroll: gRPC status kèm ErrorInfo{reason, Domain} (AIP-193).
//
// Tham số:
//   - code:   gRPC status code theo bảng "Mã lỗi và hành vi của agent" của 06.11.
//   - reason: giá trị EnrollErrorReason; tên reason lấy từ code sinh, ví dụ
//     ENROLL_ERROR_REASON_TOKEN_INVALID → "TOKEN_INVALID".
//   - msg:    thông điệp cho log của agent, không chứa bí mật (token, khoá).
//
// Trả lỗi dùng được làm kết quả của handler gRPC.
func Error(code codes.Code, reason enrollv1.EnrollErrorReason, msg string) error {
	return rpcerr.New(code, Domain, rpcerr.EnumReason(reason), msg)
}

// RetryError như Error, kèm google.rpc.RetryInfo báo agent chờ ít nhất
// retryAfter rồi mới thử lại (SERVER_UNAVAILABLE, RATE_LIMITED; 06.11 việc mở 10).
//
// Tham số: như Error, cộng
//   - retryAfter: thời gian chờ tối thiểu trước khi agent thử lại.
func RetryError(code codes.Code, reason enrollv1.EnrollErrorReason, msg string, retryAfter time.Duration) error {
	return rpcerr.NewRetry(code, Domain, rpcerr.EnumReason(reason), msg, retryAfter)
}
