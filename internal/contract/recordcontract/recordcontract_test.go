package recordcontract

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
)

// TestReadType kiểm cách đọc hai header: có đủ thì trả loại, không có cái nào
// là Phase 1, còn lại là lỗi vĩnh viễn. Header của việc truy vết không ảnh hưởng.
func TestReadType(t *testing.T) {
	name := kgo.RecordHeader{Key: HeaderType, Value: []byte("status")}
	version := kgo.RecordHeader{Key: HeaderVersion, Value: []byte("1")}
	trace := kgo.RecordHeader{Key: "traceparent", Value: []byte("00-ab")}
	for _, tt := range []struct {
		name    string
		headers []kgo.RecordHeader
		want    Type
		found   bool
		code    string
	}{
		{name: "không có header nào", headers: nil},
		{name: "chỉ có header truy vết", headers: []kgo.RecordHeader{trace}},
		{name: "đủ hai header", headers: []kgo.RecordHeader{name, trace, version}, want: Type{Name: "status", Version: "1"}, found: true},
		{name: "đủ hai header, ngược thứ tự", headers: []kgo.RecordHeader{version, name}, want: Type{Name: "status", Version: "1"}, found: true},
		{name: "header rỗng vẫn là có", headers: []kgo.RecordHeader{{Key: HeaderType}, version}, want: Type{Version: "1"}, found: true},
		{name: "thiếu phiên bản", headers: []kgo.RecordHeader{name}, code: ErrorMissingHeader},
		{name: "thiếu loại", headers: []kgo.RecordHeader{version, trace}, code: ErrorMissingHeader},
		{name: "lặp loại", headers: []kgo.RecordHeader{name, name, version}, code: ErrorDuplicateHeader},
		{name: "lặp phiên bản", headers: []kgo.RecordHeader{name, version, version}, code: ErrorDuplicateHeader},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, found, code := ReadType(tt.headers)
			require.Equal(t, tt.want, got)
			require.Equal(t, tt.found, found)
			require.Equal(t, tt.code, code)
		})
	}
}

// TestHeadersReadBack kiểm header do bên phát gắn được đọc lại đúng loại.
func TestHeadersReadBack(t *testing.T) {
	want := Type{Name: "ocsf-2004", Version: "1"}
	got, found, code := ReadType(want.Headers())
	require.Equal(t, want, got)
	require.True(t, found)
	require.Empty(t, code)
}

// TestErrorCodesIsPrivateCopy kiểm sửa slice trả về không làm hỏng danh sách
// mã của gói khác đang dùng.
func TestErrorCodesIsPrivateCopy(t *testing.T) {
	ErrorCodes()[0] = "SỬA"
	require.Equal(t, []string{
		"MISSING_HEADER", "DUPLICATE_HEADER", "UNKNOWN_TYPE",
		"UNSUPPORTED_VERSION", "INVALID_PAYLOAD", "INVALID_KEY",
	}, ErrorCodes())
}
