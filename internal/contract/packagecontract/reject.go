package packagecontract

import "fmt"

// Reason là mã nói vì sao một gói bị từ chối (06.20 mục 9.5). Update Service ghi
// mã này vào error_code của lượt nhập và Console đổi nó thành câu cho người
// dùng; công cụ ký in cùng mã. Không đổi chữ của mã đã phát hành.
//
// Ở đây chỉ có các mã mà bản thân gói quyết định. Mã phụ thuộc vào kho, như
// PACKAGE_VERSION_REUSED hay PACKAGE_LIMIT, thuộc về Update Service.
type Reason string

const (
	// ReasonFormat: tệp không phải .edrpkg, hoặc hỏng hay cụt ở phần đầu.
	ReasonFormat Reason = "PACKAGE_FORMAT"
	// ReasonSignature: không khoá nào đang tin đã ký đúng manifest này.
	ReasonSignature Reason = "PACKAGE_SIGNATURE"
	// ReasonWrongKey: chữ ký số đúng, nhưng bằng khoá của loại gói khác.
	ReasonWrongKey Reason = "PACKAGE_WRONG_KEY"
	// ReasonManifest: một trường của manifest sai luật ở mục 4.2. Detail là tên
	// trường.
	ReasonManifest Reason = "PACKAGE_MANIFEST"
	// ReasonSizeMismatch: số byte nội dung không khớp manifest, tệp có thể bị cắt.
	ReasonSizeMismatch Reason = "PACKAGE_SIZE_MISMATCH"
	// ReasonTooLarge: tổng cỡ các tệp vượt trần của loại gói.
	ReasonTooLarge Reason = "PACKAGE_TOO_LARGE"
	// ReasonServerTooOld: gói cần EDR Server mới hơn. Detail là phiên bản cần có.
	ReasonServerTooOld Reason = "PACKAGE_SERVER_TOO_OLD"
	// ReasonHashMismatch: nội dung một tệp không đúng mã băm. Detail là tên tệp.
	ReasonHashMismatch Reason = "PACKAGE_HASH_MISMATCH"
)

// RejectError là lỗi "gói này không dùng được". Nó khác lỗi đọc ghi đĩa: lỗi đĩa
// thì thử lại được, còn RejectError thì thử lại bao nhiêu lần cũng vậy. Bên gọi
// phân biệt bằng errors.AsType[*RejectError](err).
type RejectError struct {
	// Reason: mã từ chối, để máy rẽ nhánh và Console chọn câu.
	Reason Reason
	// Detail: phần thay đổi theo từng gói mà Console ghép vào câu, lưu ở
	// error_detail: tên trường, tên tệp hay phiên bản cần có. Rỗng khi mã đã đủ
	// nghĩa.
	Detail string
	// Message: lời giải thích đầy đủ cho log và cho người chạy công cụ ký.
	Message string
}

// Error trả mã rồi lời giải thích, ví dụ "PACKAGE_FORMAT: tệp bị cắt cụt".
func (e *RejectError) Error() string {
	return string(e.Reason) + ": " + e.Message
}

// reject dựng một RejectError.
//
// reason: mã từ chối. detail: giá trị cho error_detail, rỗng khi không có gì
// thêm. format và args: lời giải thích theo kiểu fmt.Sprintf; chữ đọc từ gói
// phải in bằng %q để ký tự lạ không làm hỏng dòng log.
func reject(reason Reason, detail, format string, args ...any) *RejectError {
	return &RejectError{Reason: reason, Detail: detail, Message: fmt.Sprintf(format, args...)}
}
