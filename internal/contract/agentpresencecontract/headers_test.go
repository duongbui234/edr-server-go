package agentpresencecontract

import (
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"
)

// TestClassify kiểm bảng phân loại tin trên agent.status theo hai header của
// 06.1 (Q19): chỉ khi thiếu cả hai mới đọc như tin kết nối Phase 1; thiếu
// một, lặp header, loại hay phiên bản lạ đều là lỗi vĩnh viễn có mã riêng.
// Header không thuộc hợp đồng (ví dụ header truy vết) không ảnh hưởng.
func TestClassify(t *testing.T) {
	header := func(key, value string) kgo.RecordHeader { return kgo.RecordHeader{Key: key, Value: []byte(value)} }
	for _, tt := range []struct {
		name    string
		headers []kgo.RecordHeader
		kind    MessageKind
		code    string
	}{
		{"thiếu cả hai là Phase 1", nil, KindPhase1Presence, ""},
		{"header lạ vẫn là Phase 1", []kgo.RecordHeader{header("traceparent", "00-ab")}, KindPhase1Presence, ""},
		{"presence phiên bản 1", []kgo.RecordHeader{header(HeaderType, "presence"), header(HeaderVersion, "1")}, KindPresence, ""},
		{"status phiên bản 1, thứ tự khác", []kgo.RecordHeader{header(HeaderVersion, "1"), header(HeaderType, "status")}, KindStatus, ""},
		{"chỉ có loại", []kgo.RecordHeader{header(HeaderType, "status")}, KindInvalid, ErrorMissingHeader},
		{"chỉ có phiên bản", []kgo.RecordHeader{header(HeaderVersion, "1")}, KindInvalid, ErrorMissingHeader},
		{"lặp loại", []kgo.RecordHeader{header(HeaderType, "status"), header(HeaderType, "status"), header(HeaderVersion, "1")}, KindInvalid, ErrorDuplicateHeader},
		{"lặp phiên bản", []kgo.RecordHeader{header(HeaderType, "status"), header(HeaderVersion, "1"), header(HeaderVersion, "1")}, KindInvalid, ErrorDuplicateHeader},
		{"loại lạ", []kgo.RecordHeader{header(HeaderType, "command"), header(HeaderVersion, "1")}, KindInvalid, ErrorUnknownType},
		{"loại phân biệt hoa thường", []kgo.RecordHeader{header(HeaderType, "Status"), header(HeaderVersion, "1")}, KindInvalid, ErrorUnknownType},
		{"phiên bản lạ", []kgo.RecordHeader{header(HeaderType, "status"), header(HeaderVersion, "2")}, KindInvalid, ErrorUnsupportedVersion},
		{"phiên bản có khoảng trắng", []kgo.RecordHeader{header(HeaderType, "presence"), header(HeaderVersion, " 1")}, KindInvalid, ErrorUnsupportedVersion},
	} {
		t.Run(tt.name, func(t *testing.T) {
			kind, code := Classify(tt.headers)
			if kind != tt.kind || code != tt.code {
				t.Fatalf("Classify = (%v, %q), muốn (%v, %q)", kind, code, tt.kind, tt.code)
			}
		})
	}
}

// TestProducerHeaders kiểm header bên phát dùng được phân loại đúng loại,
// để Gateway và Agent Management không tự viết lại tên, giá trị header.
func TestProducerHeaders(t *testing.T) {
	if kind, code := Classify(PresenceHeaders()); kind != KindPresence || code != "" {
		t.Fatalf("PresenceHeaders phân loại thành (%v, %q)", kind, code)
	}
	if kind, code := Classify(StatusHeaders()); kind != KindStatus || code != "" {
		t.Fatalf("StatusHeaders phân loại thành (%v, %q)", kind, code)
	}
}
