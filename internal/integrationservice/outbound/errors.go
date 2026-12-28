package outbound

import (
	"crypto/x509"
	"errors"
	"net"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
)

// Error là lỗi của một lần nối ra ngoài, kèm mã ở mục 4.3 của LLD 06.22. Chỉ mã đi ra
// ngoài dịch vụ; Err có thể chứa địa chỉ và tên trong chứng chỉ nên chỉ ghi log.
type Error struct {
	Code string // Một hằng contract.Code….
	Err  error  // Chi tiết cho log.
}

// Error trả mã kèm chi tiết.
func (e *Error) Error() string { return e.Code + ": " + e.Err.Error() }

// Unwrap trả lỗi gốc, để errors.Is nhận ra context.Canceled.
func (e *Error) Unwrap() error { return e.Err }

// Code trả mã của lỗi nối ra ngoài. Lỗi không mang mã tính là CONNECTION_LOST, vì chỉ
// phần đọc, ghi trên kết nối đã mở trả lỗi trần.
func Code(err error) string {
	var coded *Error
	if errors.As(err, &coded) {
		return coded.Code
	}
	return contract.CodeConnectionLost
}

// dialError đổi lỗi của bước nối TCP (chưa bắt tay TLS) sang mã. allowed cho biết đã
// có ít nhất một địa chỉ được chính sách cho nối: khi một tên trả nhiều IP, lỗi đầu
// tiên có thể là "bị chặn" trong khi các IP còn lại được thử và không nối được.
func dialError(err error, allowed bool) *Error {
	var dns *net.DNSError
	var coded *Error
	switch {
	case errors.As(err, &dns):
		return &Error{Code: contract.CodeDNSFailed, Err: err}
	case !allowed && errors.As(err, &coded): // Chính sách chặn mọi địa chỉ đã thử.
		return &Error{Code: coded.Code, Err: err}
	default:
		return &Error{Code: contract.CodeConnectFailed, Err: err}
	}
}

// handshakeError đổi lỗi bắt tay TLS sang mã.
//
// Tham số:
//   - err:       lỗi của HandshakeContext.
//   - asked:     máy chủ đã hỏi chứng chỉ phía EDR.
//   - presented: EDR có chứng chỉ để trình.
func handshakeError(err error, asked, presented bool) *Error {
	var unknown x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var invalid x509.CertificateInvalidError
	var timeout net.Error
	code := contract.CodeTLSHandshakeFailed
	switch {
	case errors.As(err, &unknown):
		code = contract.CodeTLSUnknownCA
	case errors.As(err, &hostname):
		code = contract.CodeTLSHostnameMismatch
	case errors.As(err, &invalid):
		code = contract.CodeTLSCertInvalid
		if invalid.Reason == x509.Expired { // Cả chưa tới hạn lẫn đã hết hạn.
			code = contract.CodeTLSCertExpired
		}
	case isAlert(err) && asked:
		code = clientCertCode(presented)
	case errors.As(err, &timeout) && timeout.Timeout():
		code = contract.CodeConnectFailed // Quá hạn 10 giây.
	}
	return &Error{Code: code, Err: err}
}

// HandshakeError đổi lỗi của một lần bắt tay TLS mà người gọi tự chạy (STARTTLS) sang mã
// của mục 4.3. Phiên đó không có chứng chỉ phía EDR.
func HandshakeError(err error) *Error { return handshakeError(err, false, false) }

// IsTLSAlert cho biết err là cảnh báo TLS do máy chủ gửi. TLS 1.3 có thể từ chối máy khách
// sau khi bắt tay đã xong ở phía này, nên người dùng DialTLS gặp nó ở lần đọc đầu.
func IsTLSAlert(err error) bool { return isAlert(err) }

// isAlert cho biết err là cảnh báo TLS do máy chủ gửi (crypto/tls bọc nó trong
// net.OpError với Op "remote error").
func isAlert(err error) bool {
	var op *net.OpError
	return errors.As(err, &op) && op.Op == "remote error"
}

// clientCertCode phân biệt "máy chủ đòi mà EDR không có" với "máy chủ không nhận".
func clientCertCode(presented bool) string {
	if presented {
		return contract.CodeTLSClientCertRejected
	}
	return contract.CodeTLSClientCertRequired
}
