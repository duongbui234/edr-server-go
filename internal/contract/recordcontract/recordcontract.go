// Package recordcontract giữ quy ước chung của các topic mang nhiều loại bản
// tin: hai header Kafka cho biết value là loại gì, phiên bản mấy (06.1 mục
// "Protobuf: trạng thái kết nối Agent", 06.16 mục 8.2). Hợp đồng của từng
// topic dùng gói này để mọi topic hiểu header giống nhau và báo lỗi cùng mã.
package recordcontract

import "github.com/twmb/franz-go/pkg/kgo"

const (
	// HeaderType là tên header ghi loại bản tin, ví dụ "status".
	HeaderType = "edr-type"
	// HeaderVersion là tên header ghi phiên bản của loại đó, ví dụ "1".
	HeaderVersion = "edr-version"
)

// Mã lỗi vĩnh viễn của một bản ghi: đọc lại bao nhiêu lần cũng vẫn lỗi. Đây
// cũng là giá trị nhãn error_code của metric nên tập này phải cố định.
const (
	// ErrorMissingHeader: có một trong hai header, thiếu header kia.
	ErrorMissingHeader = "MISSING_HEADER"
	// ErrorDuplicateHeader: một header xuất hiện quá một lần.
	ErrorDuplicateHeader = "DUPLICATE_HEADER"
	// ErrorUnknownType: topic không có loại bản tin này.
	ErrorUnknownType = "UNKNOWN_TYPE"
	// ErrorUnsupportedVersion: loại đúng nhưng phiên bản chưa biết đọc.
	ErrorUnsupportedVersion = "UNSUPPORTED_VERSION"
	// ErrorInvalidPayload: value không giải mã được hoặc sai khuôn.
	ErrorInvalidPayload = "INVALID_PAYLOAD"
	// ErrorInvalidKey: key không khớp với ID nằm trong value.
	ErrorInvalidKey = "INVALID_KEY"
)

// ErrorCodes trả mọi mã lỗi ở trên, để bên đếm tạo sẵn chuỗi giá trị 0 cho
// từng mã trước khi có lỗi đầu tiên. Mỗi lần gọi trả một slice mới nên bên
// gọi sửa slice của mình không ảnh hưởng gói khác.
func ErrorCodes() []string {
	return []string{
		ErrorMissingHeader, ErrorDuplicateHeader, ErrorUnknownType,
		ErrorUnsupportedVersion, ErrorInvalidPayload, ErrorInvalidKey,
	}
}

// Type là nội dung của hai header.
type Type struct {
	Name    string // Giá trị của edr-type, phân biệt hoa thường.
	Version string // Giá trị của edr-version.
}

// Headers trả hai header để bên phát gắn vào bản ghi Kafka.
func (t Type) Headers() []kgo.RecordHeader {
	return []kgo.RecordHeader{
		{Key: HeaderType, Value: []byte(t.Name)},
		{Key: HeaderVersion, Value: []byte(t.Version)},
	}
}

// ReadType đọc loại bản tin từ header, trước khi giải mã value. Hàm chỉ đọc
// header; bên gọi tự quyết loại và phiên bản nào được nhận.
//
// Tham số:
//   - headers: header của bản ghi Kafka. Header khác, ví dụ header truy vết,
//     được bỏ qua.
//
// Trả ba trường hợp:
//   - found = true: có đủ hai header, giá trị nằm trong Type.
//   - found = false, code rỗng: không có header nào. Đó là bản tin Phase 1.
//   - code khác rỗng: header sai hợp đồng (ErrorMissingHeader hoặc
//     ErrorDuplicateHeader). Bên gọi không được đoán khuôn khác.
func ReadType(headers []kgo.RecordHeader) (t Type, found bool, code string) {
	var hasName, hasVersion bool
	for _, h := range headers {
		switch h.Key {
		case HeaderType:
			if hasName {
				return Type{}, false, ErrorDuplicateHeader
			}
			t.Name, hasName = string(h.Value), true
		case HeaderVersion:
			if hasVersion {
				return Type{}, false, ErrorDuplicateHeader
			}
			t.Version, hasVersion = string(h.Value), true
		}
	}
	switch {
	case !hasName && !hasVersion:
		return Type{}, false, ""
	case !hasName || !hasVersion:
		return Type{}, false, ErrorMissingHeader
	}
	return t, true, ""
}
