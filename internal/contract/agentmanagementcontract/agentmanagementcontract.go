// Package agentmanagementcontract giữ phần hợp đồng nội bộ Agent Gateway ↔
// Agent Management (LLD 06.11) mà .proto không mô tả được: domain của lỗi
// OpenSession và cách dựng lỗi kèm ErrorInfo; cách viết số sê-ri chứng chỉ
// (serial_hex) trong OpenSessionRequest và RevokedCertificate. Agent
// Management trả lỗi và lưu số sê-ri, Agent Gateway đọc lỗi và so số sê-ri;
// hai container không import code của nhau (ADR 0001).
package agentmanagementcontract

import (
	"math/big"
	"regexp"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Domain là domain trong google.rpc.ErrorInfo của lỗi OpenSession (06.11,
// comment của OpenSessionErrorReason).
const Domain = "agentmanagement.edr"

// serialHexPattern là dạng của SerialHex: hex thường, không số 0 đầu, tối đa
// 40 ký tự = 20 byte, giới hạn của RFC 5280 (cùng CHECK của bảng
// agent_certificate, 06.11 "Lưu trữ").
var serialHexPattern = regexp.MustCompile(`^[1-9a-f][0-9a-f]{0,39}$`)

// SerialHex viết số sê-ri chứng chỉ thành serial_hex: hex thường, không số 0
// đầu (06.11, message RevokedCertificate). Agent Management lưu theo dạng
// này lúc cấp chứng chỉ; Gateway tính lại từ chứng chỉ của kết nối để so với
// danh sách thu hồi. Hai bên viết khác dạng thì so trượt và chứng chỉ đã thu
// hồi vẫn vào được.
//
// Tham số:
//   - serial: số sê-ri của chứng chỉ (x509.Certificate.SerialNumber).
func SerialHex(serial *big.Int) string {
	return serial.Text(16)
}

// ValidSerialHex báo s có đúng dạng SerialHex không, để kiểm số sê-ri người
// vận hành gõ vào trước khi tra database.
//
// Tham số:
//   - s: chuỗi cần kiểm.
func ValidSerialHex(s string) bool {
	return serialHexPattern.MatchString(s)
}

// OpenSessionError tạo lỗi OpenSession: gRPC status kèm ErrorInfo{reason, Domain}.
//
// Tham số:
//   - code:   gRPC status code; 06.11 dùng PERMISSION_DENIED cho mọi lý do.
//   - reason: giá trị OpenSessionErrorReason; Gateway đổi sang CloseReason cùng tên.
//   - msg:    thông điệp cho log, không chứa bí mật.
func OpenSessionError(code codes.Code, reason amv1.OpenSessionErrorReason, msg string) error {
	return rpcerr.New(code, Domain, rpcerr.EnumReason(reason), msg)
}

// OpenSessionReason đọc lý do OpenSession trong lỗi Agent Management trả.
//
// Tham số:
//   - err: lỗi của lời gọi OpenSession.
//
// Trả giá trị enum và true nếu mã gRPC, domain và reason đúng hợp đồng;
// false với lỗi hạ tầng hoặc lý do thuộc RPC khác.
func OpenSessionReason(err error) (amv1.OpenSessionErrorReason, bool) {
	st := status.Convert(err)
	if st.Code() == codes.PermissionDenied {
		for _, detail := range st.Details() {
			info, ok := detail.(*errdetails.ErrorInfo)
			if !ok || info.GetDomain() != Domain {
				continue
			}
			// Tên trên wire bỏ tiền tố enum theo quy ước ErrorInfo của 06.11.
			reason := amv1.OpenSessionErrorReason_value["OPEN_SESSION_ERROR_REASON_"+info.GetReason()]
			if reason != 0 {
				return amv1.OpenSessionErrorReason(reason), true
			}
		}
	}
	return amv1.OpenSessionErrorReason_OPEN_SESSION_ERROR_REASON_UNSPECIFIED, false
}

// QueueEpochChangedReason là reason (domain Domain, mã FAILED_PRECONDITION)
// Agent Management trả khi Hello mang queue_epoch khác epoch đang lưu của
// Agent. Gateway đóng phiên PROTOCOL_ERROR như Phase 1. Chỉ dùng tới ticket
// 03 của Phase 2: ticket đó thay bằng đối chiếu epoch của 06.1 ("Mở phiên và
// đối chiếu mốc": cho epoch cũ nghỉ, ghi khoảng loại 2) và bỏ reason này.
const QueueEpochChangedReason = "QUEUE_EPOCH_CHANGED"

// QueueEpochChanged báo err có phải lỗi QueueEpochChangedReason của
// OpenSession không.
//
// Tham số:
//   - err: lỗi của lời gọi OpenSession.
func QueueEpochChanged(err error) bool {
	return status.Code(err) == codes.FailedPrecondition && errorReason(err) == QueueEpochChangedReason
}

// UplinkError tạo lỗi của ReserveUplink và CommitUplink: gRPC status kèm
// ErrorInfo{reason, Domain} (06.11, enum UplinkErrorReason).
//
// Tham số:
//   - code:   PERMISSION_DENIED cho lỗi phiên, FAILED_PRECONDITION cho
//     RESERVATION_MISMATCH, theo comment của từng giá trị enum.
//   - reason: giá trị UplinkErrorReason.
//   - msg:    thông điệp cho log, không chứa fingerprint hay payload.
func UplinkError(code codes.Code, reason amv1.UplinkErrorReason, msg string) error {
	return rpcerr.New(code, Domain, rpcerr.EnumReason(reason), msg)
}

// UplinkReason đọc lý do trong lỗi ReserveUplink hoặc CommitUplink.
//
// Tham số:
//   - err: lỗi của lời gọi.
//
// Trả giá trị enum và true khi domain và reason thuộc hợp đồng; false với
// lỗi hạ tầng (UNAVAILABLE, DEADLINE_EXCEEDED, INTERNAL…), khi Gateway không
// biết lần gọi đã có hiệu lực hay chưa.
func UplinkReason(err error) (amv1.UplinkErrorReason, bool) {
	reason := amv1.UplinkErrorReason_value["UPLINK_ERROR_REASON_"+errorReason(err)]
	if reason == 0 {
		return amv1.UplinkErrorReason_UPLINK_ERROR_REASON_UNSPECIFIED, false
	}
	return amv1.UplinkErrorReason(reason), true
}

// errorReason trả reason của ErrorInfo thuộc Domain trong err; chuỗi rỗng khi
// err không mang ErrorInfo của Agent Management.
func errorReason(err error) string {
	for _, detail := range status.Convert(err).Details() {
		if info, ok := detail.(*errdetails.ErrorInfo); ok && info.GetDomain() == Domain {
			return info.GetReason()
		}
	}
	return ""
}
