package identityaccess

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	contract "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// rpcError tạo lỗi gRPC mang reason ổn định của 06.23 để Gateway rẽ nhánh.
// code là mã gRPC, reason là một mã lỗi trong identityaccesscontract.
func rpcError(code codes.Code, reason string) error {
	return rpcerr.New(code, contract.ErrorDomain, reason, reason)
}

var (
	// errUnavailable báo chưa xác nhận được quyền hoặc chưa commit được thao tác.
	errUnavailable = rpcError(codes.Unavailable, contract.Unavailable)
	// errInvalidRequest báo trường bắt buộc thiếu hoặc sai định dạng.
	errInvalidRequest = rpcError(codes.InvalidArgument, contract.InvalidRequest)
	// errLoginDenied là lỗi chung cho mọi lý do từ chối đăng nhập.
	errLoginDenied = rpcError(codes.Unauthenticated, contract.LoginDenied)
	// errNotFound báo tài khoản đích không tồn tại hoặc đã xoá mềm.
	errNotFound = rpcError(codes.NotFound, contract.NotFound)
	// errLastAdministrator báo thao tác làm mất Administrator cuối cùng.
	errLastAdministrator = rpcError(codes.FailedPrecondition, contract.LastAdministrator)
	// errNameExists báo tên tài khoản đã được dùng, kể cả bởi tài khoản đã xoá.
	errNameExists = rpcError(codes.AlreadyExists, contract.NameAlreadyExists)
	// errCallerIPExcluded báo danh sách CIDR mới loại IP của chính người sửa.
	errCallerIPExcluded = rpcError(codes.FailedPrecondition, contract.CallerIPExcluded)
	// errPolicyConflict báo cấu hình đã có phiên bản mới hơn bản người sửa đọc.
	errPolicyConflict = rpcError(codes.Aborted, contract.PolicyVersionConflict)
	// errExportTooLarge báo bộ lọc khớp quá trần của một tệp xuất kiểm toán.
	errExportTooLarge = rpcError(codes.FailedPrecondition, contract.ExportTooLarge)
	// errUnknownRoute báo Gateway gửi tuyến chưa đăng ký hoặc tuyến khác RPC.
	errUnknownRoute = errors.New("tuyến không có trong bảng hành động")
)

// validationError tạo lỗi VALIDATION_FAILED. fields ánh xạ tên trường JSON
// sang mã lỗi trường; Gateway chép nguyên vào "fields" của phản hồi 422.
func validationError(fields map[string]string) error {
	st := status.New(codes.InvalidArgument, contract.ValidationFailed)
	violations := make([]*errdetails.BadRequest_FieldViolation, 0, len(fields))
	for _, field := range slices.Sorted(maps.Keys(fields)) {
		violations = append(violations, &errdetails.BadRequest_FieldViolation{Field: field, Reason: fields[field]})
	}
	withDetails, err := st.WithDetails(
		&errdetails.ErrorInfo{Reason: contract.ValidationFailed, Domain: contract.ErrorDomain},
		&errdetails.BadRequest{FieldViolations: violations},
	)
	if err != nil {
		return errUnavailable
	}
	return withDetails.Err()
}

// reasonCode đổi lỗi nghiệp vụ thành mã lý do chữ thường trong audit.
// Lỗi không mang reason (lỗi hệ thống) trả "internal_error".
func reasonCode(err error) string {
	if reason := rpcerr.Reason(err); reason != "" {
		return strings.ToLower(reason)
	}
	return "internal_error"
}

// isBusiness cho biết err là quyết định nghiệp vụ đã đăng ký, không phải lỗi hệ thống.
func isBusiness(err error) bool {
	reason := rpcerr.Reason(err)
	return reason != "" && reason != contract.Unavailable
}
