package email

import (
	"errors"
	"fmt"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
)

// Error là lỗi của một phiên SMTP, đã phân loại theo bảng ở 06.22 mục 21.2. Nó không bao giờ
// mang câu trả lời của máy chủ thư: câu đó thường chứa địa chỉ và IP, nên không lưu, không
// hiện và không ghi log.
type Error struct {
	Code  string // Một hằng contract.Code….
	Reply int    // Mã SMTP ba chữ số của máy chủ; 0 khi lỗi không đến từ một câu trả lời.
	// Link là lỗi đường (nối, TLS, chào, đăng nhập, MAIL FROM, đứt trước dấu chấm): mọi
	// thư đều hỏng theo, khác với một người nhận bị từ chối.
	Link      bool
	Permanent bool // Máy chủ từ chối hẳn người nhận hay nội dung: gửi lại cũng vậy.
	Unknown   bool // Dấu chấm kết thúc đã ghi mà không có trả lời rõ: thư có thể đã tới.
	// cause là lỗi mạng hay TLS, để ghi log; nil khi máy chủ trả lời từ chối.
	cause error
}

// Error trả mã kèm mã SMTP hoặc lỗi mạng.
func (e *Error) Error() string {
	switch {
	case e.Reply != 0:
		return fmt.Sprintf("%s: máy chủ trả %d", e.Code, e.Reply)
	case e.cause != nil:
		return e.Code + ": " + e.cause.Error()
	default:
		return e.Code
	}
}

// Unwrap trả lỗi mạng gốc, để errors.Is nhận ra context.Canceled.
func (e *Error) Unwrap() error { return e.cause }

// CodeOf trả mã của lỗi một phiên. Lỗi không mang mã tính là CONNECTION_LOST.
func CodeOf(err error) string {
	var failed *Error
	if errors.As(err, &failed) {
		return failed.Code
	}
	return contract.CodeConnectionLost
}
