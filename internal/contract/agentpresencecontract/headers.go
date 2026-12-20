package agentpresencecontract

import "github.com/twmb/franz-go/pkg/kgo"

// Hai header Kafka phân loại tin trên agent.status trước khi giải mã (06.1
// mục "Protobuf: trạng thái kết nối Agent", Q19; việc mở 14, đề xuất chưa
// chốt). Tên header so khớp chính xác như Kafka; giá trị là ASCII phân biệt
// hoa thường.
const (
	// HeaderType: loại bản tin protobuf trong value.
	HeaderType = "edr-type"
	// HeaderVersion: phiên bản của loại đó.
	HeaderVersion = "edr-version"
	// TypePresence: value là AgentPresence, key là ID Gateway.
	TypePresence = "presence"
	// TypeStatus: value là AgentStatus, key là agent_id.
	TypeStatus = "status"
	// Version1: phiên bản đầu của cả hai loại.
	Version1 = "1"
)

// MessageKind là loại tin Agent Management đọc được từ header của một bản
// ghi agent.status.
type MessageKind int

const (
	// KindInvalid: header sai hợp đồng; bỏ bản ghi kèm mã lỗi.
	KindInvalid MessageKind = iota
	// KindPhase1Presence: thiếu cả hai header, tin kết nối do Gateway Phase 1
	// phát; đọc bằng bộ giải mã và kiểm tra AgentPresence như Phase 1.
	KindPhase1Presence
	// KindPresence: edr-type=presence, edr-version=1.
	KindPresence
	// KindStatus: edr-type=status, edr-version=1.
	KindStatus
)

// Mã lỗi vĩnh viễn của một bản ghi agent.status, cũng là giá trị nhãn
// error_code của bộ đếm bản ghi bị bỏ. Tập cố định nên nhãn có giới hạn.
const (
	// ErrorMissingHeader: có một trong hai header, thiếu header kia.
	ErrorMissingHeader = "MISSING_HEADER"
	// ErrorDuplicateHeader: một header xuất hiện quá một lần.
	ErrorDuplicateHeader = "DUPLICATE_HEADER"
	// ErrorUnknownType: edr-type không phải presence hay status.
	ErrorUnknownType = "UNKNOWN_TYPE"
	// ErrorUnsupportedVersion: edr-version khác phiên bản đã biết của loại.
	ErrorUnsupportedVersion = "UNSUPPORTED_VERSION"
	// ErrorInvalidPayload: value không giải mã được hoặc sai khuôn dạng.
	ErrorInvalidPayload = "INVALID_PAYLOAD"
	// ErrorInvalidKey: key không khớp nguồn (ID Gateway hoặc agent_id).
	ErrorInvalidKey = "INVALID_KEY"
)

// ErrorCodes liệt kê mọi mã lỗi để bên đếm tạo sẵn chuỗi 0 cho từng mã.
var ErrorCodes = []string{
	ErrorMissingHeader, ErrorDuplicateHeader, ErrorUnknownType,
	ErrorUnsupportedVersion, ErrorInvalidPayload, ErrorInvalidKey,
}

// Classify đọc hai header phân loại của một bản ghi agent.status. Không thử
// bộ giải mã khác khi header sai: lỗi là vĩnh viễn (06.1, Q19).
//
// Tham số:
//   - headers: header của bản ghi Kafka; header ngoài hợp đồng bị bỏ qua.
//
// Trả loại tin và "" khi hợp lệ; KindInvalid và một mã Error* khi thiếu một
// header, lặp header, loại lạ (kể cả khác hoa thường) hoặc phiên bản lạ.
func Classify(headers []kgo.RecordHeader) (MessageKind, string) {
	var (
		kind, version   string
		hasKind, hasVer bool
	)
	for _, h := range headers {
		switch h.Key {
		case HeaderType:
			if hasKind {
				return KindInvalid, ErrorDuplicateHeader
			}
			kind, hasKind = string(h.Value), true
		case HeaderVersion:
			if hasVer {
				return KindInvalid, ErrorDuplicateHeader
			}
			version, hasVer = string(h.Value), true
		}
	}
	switch {
	case !hasKind && !hasVer:
		return KindPhase1Presence, ""
	case !hasKind || !hasVer:
		return KindInvalid, ErrorMissingHeader
	}
	var out MessageKind
	switch kind {
	case TypePresence:
		out = KindPresence
	case TypeStatus:
		out = KindStatus
	default:
		return KindInvalid, ErrorUnknownType
	}
	if version != Version1 {
		return KindInvalid, ErrorUnsupportedVersion
	}
	return out, ""
}

// PresenceHeaders là header Gateway gắn vào mọi AgentPresence từ Phase 2.
// Agent Management Phase 1 bỏ qua header nên vẫn đọc được tin này.
func PresenceHeaders() []kgo.RecordHeader {
	return []kgo.RecordHeader{{Key: HeaderType, Value: []byte(TypePresence)}, {Key: HeaderVersion, Value: []byte(Version1)}}
}

// StatusHeaders là header Gateway gắn vào mỗi AgentStatus. Chỉ phát sau khi
// mọi Agent Management đã nâng lên bản đọc được header (nâng bên đọc trước).
func StatusHeaders() []kgo.RecordHeader {
	return []kgo.RecordHeader{{Key: HeaderType, Value: []byte(TypeStatus)}, {Key: HeaderVersion, Value: []byte(Version1)}}
}
