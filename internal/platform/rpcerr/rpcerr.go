// Package rpcerr tạo và đọc lỗi gRPC có lý do máy đọc được, theo Google
// AIP-193: mỗi lỗi mang gRPC status code (cho thư viện gRPC, bộ chia tải biết
// loại lỗi) và một google.rpc.ErrorInfo{reason, domain} (cho phía gọi biết
// phải làm gì). Phía gọi rẽ nhánh theo reason, không theo thông điệp chữ, vì
// thông điệp có thể đổi giữa các bản.
//
// Gói nằm trong nền tảng chung vì cả bên trả lỗi (Agent Management, Agent
// Gateway) lẫn bên đọc lỗi (agent giả lập) đều cần, mà các container không
// được import code của nhau (ADR 0001). Gói không biết reason cụ thể nào;
// tên reason nằm trong hợp đồng (enum *ErrorReason của từng package proto).
package rpcerr

import (
	"errors"
	"strings"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails" // kiểu ErrorInfo, RetryInfo chuẩn của Google
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/protoadapt"           // kiểu message mà status.WithDetails nhận
	"google.golang.org/protobuf/reflect/protoreflect" // đọc tên giá trị enum của hợp đồng
	"google.golang.org/protobuf/types/known/durationpb"
)

// EnumReason đổi một giá trị enum *ErrorReason của hợp đồng thành chuỗi
// reason: tên giá trị bỏ tiền tố của enum, ví dụ
// ENROLL_ERROR_REASON_TOKEN_INVALID → "TOKEN_INVALID" (06.11). Lấy tên từ code
// sinh thay vì gõ chuỗi tay, để đổi tên trong .proto thì code đổi theo.
//
// Tiền tố là tên của giá trị số 0 bỏ đuôi "UNSPECIFIED": quy tắc STANDARD của
// buf lint buộc mọi enum có giá trị 0 tên <TIỀN_TỐ>_UNSPECIFIED, và mọi giá
// trị khác cùng tiền tố đó.
//
// Tham số:
//   - e: giá trị enum, ví dụ enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_TOKEN_INVALID.
//
// Trả tên đã bỏ tiền tố; enum không theo quy tắc trên thì trả nguyên tên.
func EnumReason(e protoreflect.Enum) string {
	values := e.Descriptor().Values()
	name := string(values.ByNumber(e.Number()).Name())
	if zero := values.ByNumber(0); zero != nil {
		prefix := strings.TrimSuffix(string(zero.Name()), "UNSPECIFIED")
		name = strings.TrimPrefix(name, prefix)
	}
	return name
}

// New tạo lỗi gRPC kèm ErrorInfo.
//
// Tham số:
//   - code:   gRPC status code, ví dụ codes.PermissionDenied.
//   - domain: miền của reason, ví dụ "enroll.edr"; hai miền khác nhau có thể
//     dùng cùng tên reason mà không lẫn.
//   - reason: tên lý do, chữ hoa có gạch dưới, ví dụ "TOKEN_INVALID".
//   - msg:    thông điệp cho người đọc log; không chứa bí mật (token, khoá).
//
// Trả lỗi dùng được làm kết quả của handler gRPC.
func New(code codes.Code, domain, reason, msg string) error {
	return build(code, msg, &errdetails.ErrorInfo{Reason: reason, Domain: domain})
}

// NewRetry giống New, thêm google.rpc.RetryInfo để báo phía gọi chờ ít nhất
// retryAfter rồi mới thử lại (dùng cho lỗi tạm thời như SERVER_UNAVAILABLE,
// RATE_LIMITED).
//
// Tham số: như New, cộng
//   - retryAfter: thời gian chờ tối thiểu trước khi thử lại.
func NewRetry(code codes.Code, domain, reason, msg string, retryAfter time.Duration) error {
	return build(code, msg,
		&errdetails.ErrorInfo{Reason: reason, Domain: domain},
		&errdetails.RetryInfo{RetryDelay: durationpb.New(retryAfter)},
	)
}

// NewMetadata giống New, thêm các con số hay tên mà phía gọi cần để nói rõ lý do cho người dùng, ví dụ số
// Máy còn trong một nhóm không xoá được.
//
// Tham số: như New, cộng
//   - metadata: ErrorInfo.metadata; không chứa bí mật.
func NewMetadata(code codes.Code, domain, reason, msg string, metadata map[string]string) error {
	return build(code, msg, &errdetails.ErrorInfo{Reason: reason, Domain: domain, Metadata: metadata})
}

// build gắn các detail vào status. WithDetails chỉ lỗi khi detail không tuần
// tự hoá được, điều không xảy ra với ErrorInfo và RetryInfo; nếu có thì vẫn
// trả status không detail thay vì làm mất lỗi gốc.
//
// Tham số:
//   - code, msg: như New.
//   - details:   các message detail (ErrorInfo, RetryInfo) gắn vào status.
func build(code codes.Code, msg string, details ...protoadapt.MessageV1) error {
	st := status.New(code, msg)
	if withDetails, err := st.WithDetails(details...); err == nil {
		st = withDetails
	}
	return st.Err()
}

// Reason đọc reason trong ErrorInfo của lỗi gRPC.
//
// Tham số:
//   - err: lỗi trả về từ một lời gọi gRPC (có thể đã bọc bằng fmt.Errorf %w).
//
// Trả chuỗi rỗng khi err không phải lỗi gRPC hoặc không có ErrorInfo.
func Reason(err error) string { return infoOf(err).GetReason() }

// Metadata đọc các con số hay tên mà NewMetadata đã gắn vào lỗi gRPC.
//
// Tham số:
//   - err: như Reason.
//
// Trả nil khi err không mang metadata nào.
func Metadata(err error) map[string]string { return infoOf(err).GetMetadata() }

// infoOf trả ErrorInfo đầu tiên của lỗi gRPC err; nil khi không có, lúc đó các hàm Get của nó trả giá trị rỗng.
func infoOf(err error) *errdetails.ErrorInfo {
	st, ok := statusOf(err)
	if !ok {
		return nil
	}
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			return info
		}
	}
	return nil
}

// RetryAfter đọc thời gian chờ trong RetryInfo của lỗi gRPC.
//
// Tham số:
//   - err: lỗi trả về từ một lời gọi gRPC (có thể đã bọc bằng fmt.Errorf %w).
//
// Trả 0 khi err không phải lỗi gRPC hoặc không có RetryInfo.
func RetryAfter(err error) time.Duration {
	st, ok := statusOf(err)
	if !ok {
		return 0
	}
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.RetryInfo); ok {
			return info.GetRetryDelay().AsDuration()
		}
	}
	return 0
}

// statusOf lấy gRPC status từ err, kể cả khi err đã bị bọc (status.FromError
// chỉ nhận lỗi bọc từ grpc-go 1.55 trở đi; tự gỡ bằng errors.As cho chắc).
//
// Tham số:
//   - err: lỗi cần đọc; nil thì trả false.
//
// Trả status và true; false khi không lớp nào trong err mang gRPC status.
func statusOf(err error) (*status.Status, bool) {
	if err == nil {
		return nil, false
	}
	var withStatus interface{ GRPCStatus() *status.Status }
	if errors.As(err, &withStatus) {
		return withStatus.GRPCStatus(), true
	}
	return nil, false
}
