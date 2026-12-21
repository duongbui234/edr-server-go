// Package dlq là công cụ dòng lệnh vận hành DLQ của Event normalize (04.3
// mục 11.4 "Topic lỗi", 12.1; 06.4 mục 1 và 3; LLD 9.1 mục 3.1; ticket 07
// Phase 2): thống kê theo nguồn và mã lỗi, xem một bản ghi theo toạ độ, chạy
// thử và phát lại một phạm vi đã chọn có kiểm toán.
//
// Công cụ đọc thẳng partition DLQ, không vào consumer group, không commit
// offset và không xoá gì: bản ghi DLQ giữ tới hạn lưu (7 ngày) kể cả khi đã
// phát lại thành công. Nó chỉ chạy khi người vận hành gọi; không có vòng tự
// phát lại. Không có đường nào từ Web Console tới đây (06.23: không cấp tuyến
// đọc hay phát lại DLQ).
package dlq

import (
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Mã lý do một bản ghi DLQ không phát lại được. Tập cố định: in ra cho người
// vận hành và ghi vào cột reason_code của kiểm toán, không chứa nội dung bản ghi.
const (
	// ReasonUnsupportedVersion: header edr-dlq-version khác phiên bản công cụ
	// đọc được (normcontract.DLQVersion); đọc tiếp có thể hiểu sai bản ghi.
	ReasonUnsupportedVersion = "UNSUPPORTED_DLQ_VERSION"
	// ReasonMalformedHeaders: thiếu header bắt buộc, header lặp, số sai dạng
	// hoặc mã lỗi ngoài tập cố định của Event normalize.
	ReasonMalformedHeaders = "MALFORMED_HEADERS"
	// ReasonDestinationNotAllowed: topic nguồn ghi trong bản ghi không phải
	// đích phát lại được cấp cho topic DLQ này (06.4 mục 1: quyền ghi giới
	// hạn theo đích). Chặn cả vòng ghi ngược vào chính DLQ.
	ReasonDestinationNotAllowed = "DESTINATION_NOT_ALLOWED"
	// ReasonNoIdentity: envelope không giải mã được nên Event normalize không
	// ghi Agent (INVALID_RAW_ENVELOPE). 06.4 mục 3: không đoán Agent hay số,
	// nên không có gì để phát lại; chỉ xem được.
	ReasonNoIdentity = "NO_IDENTITY"
	// ReasonEnvelopeMismatch: header không khớp byte envelope (định danh,
	// nhóm, tên Máy, giờ nhận, khoảng số, index, ID), hoặc envelope có định
	// danh nhưng không giải mã được. Phát lại khi đó có thể mang sai ID hay
	// sai nhóm, nên công cụ từ chối thay vì chọn một bên.
	ReasonEnvelopeMismatch = "ENVELOPE_MISMATCH"
)

// replayDestinations là đích phát lại được cấp cho từng topic DLQ: bản ghi
// chỉ được ghi lại vào đúng topic nguồn của DLQ đó, để Event normalize (đã
// sửa ánh xạ) chuẩn hoá lại (06.4 mục 1: "Công cụ phát lại cần quyền ghi
// riêng giới hạn theo đích được cấp"). agent.scan.dlq → agent.scan thêm ở
// ticket 18.
var replayDestinations = map[string]string{
	normcontract.DLQTopic:     rawcontract.Topic,
	normcontract.ScanDLQTopic: rawcontract.ScanTopic,
}

// NotReplayableError báo một bản ghi DLQ không phát lại được, với mã lý do
// thuộc tập Reason* ở trên. Thông báo không chứa nội dung bản ghi.
type NotReplayableError struct {
	Reason string // Một mã Reason*.
	Detail string // Giải thích ngắn cho người vận hành, không chứa byte bản ghi.
}

// Error trả mã lý do kèm giải thích.
func (e *NotReplayableError) Error() string {
	return e.Reason + ": " + e.Detail
}

// refuse dựng NotReplayableError với mã reason và giải thích theo format.
func refuse(reason, format string, args ...any) error {
	return &NotReplayableError{Reason: reason, Detail: fmt.Sprintf(format, args...)}
}

// Coordinate là toạ độ một bản ghi Kafka: topic, partition, offset. In ra
// dạng "<topic>:<partition>:<offset>", cùng dạng với Kafka key DLQ của
// envelope hỏng (06.4 mục 3), để người vận hành chép qua lại được.
type Coordinate struct {
	Topic     string // Tên topic.
	Partition int32  // Partition trong topic.
	Offset    int64  // Offset trong partition.
}

// String in toạ độ dạng "<topic>:<partition>:<offset>".
func (c Coordinate) String() string {
	return fmt.Sprintf("%s:%d:%d", c.Topic, c.Partition, c.Offset)
}

// ParseCoordinate đọc toạ độ dạng "<topic>:<partition>:<offset>" mà người
// vận hành chép từ cảnh báo, từ key DLQ hay từ String, theo cùng luật với
// header toạ độ nguồn (sourceCoordinate), để show và rewind hiểu một chuỗi
// như nhau.
//
// Tham số:
//   - s: chuỗi toạ độ từ cờ dòng lệnh.
//
// Trả Coordinate; *NotReplayableError ReasonMalformedHeaders khi không đủ ba
// phần, topic rỗng, partition hay offset không phải số nguyên không âm.
func ParseCoordinate(s string) (Coordinate, error) {
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return Coordinate{}, refuse(ReasonMalformedHeaders, "toạ độ phải có dạng <topic>:<partition>:<offset>")
	}
	return sourceCoordinate(map[string]string{
		normcontract.HeaderSourceTopic:     parts[0],
		normcontract.HeaderSourcePartition: parts[1],
		normcontract.HeaderSourceOffset:    parts[2],
	})
}

// Replay là kế hoạch phát lại một bản ghi DLQ: bản ghi Kafka sẽ ghi lên topic
// nguồn và thông tin để in, kiểm toán và đối chiếu.
type Replay struct {
	DLQ         Coordinate // Toạ độ bản ghi DLQ được phát lại.
	Source      Coordinate // Toạ độ bản ghi nguồn Event normalize đã đọc (có thể đã hết hạn).
	ErrorCode   string     // Mã lỗi Event normalize ghi.
	Destination string     // Topic sẽ ghi bản ghi phát lại (topic nguồn được cấp).
	Key         []byte     // Kafka key: agent_id, như Gateway ghi, để giữ thứ tự theo Agent.
	Value       []byte     // Byte RawUplinkBatch sẽ ghi.

	AgentID    string          // Agent của envelope.
	GroupID    string          // Nhóm lúc giữ chỗ, giữ nguyên khi phát lại.
	Hostname   string          // Tên Máy lúc giữ chỗ; rỗng là chưa biết.
	ReceivedAt int64           // Giờ nhận lần đầu, ms UTC, giữ nguyên để không kéo dài hạn lưu.
	QueueEpoch []byte          // queue_epoch 16 byte.
	Stream     uplinkv1.Stream // Luồng của lô.
	FirstSeq   int64           // first_seq của lô phát lại (bằng số gốc khi phát lại một phần tử).
	Count      uint32          // Số phần tử của lô phát lại (1 khi phát lại một phần tử).
	EventID    string          // ID của phần tử phát lại theo 06.4 mục 2; rỗng khi phát lại cả envelope.
	Element    []byte          // Byte gốc của phần tử lỗi cắt từ envelope; nil khi phát lại cả envelope.
}

// Plan dựng kế hoạch phát lại cho một bản ghi đọc từ topic DLQ (06.4 mục 2
// "Định danh khi sửa lỗi" và mục 3 "Lỗi dữ liệu và phát lại").
//
// Lỗi thuộc một phần tử (có header edr-item-index): cắt đúng byte phần tử
// từ payload của envelope gốc theo index gốc, không mã hoá lại (quyết định
// 20/12/2026), rồi dựng envelope mới first_seq = số gốc, count = 1, giữ
// Agent, epoch, luồng, phiên bản, nhóm, tên Máy và giờ nhận của envelope gốc.
// ID tính lại từ envelope mới phải bằng ID Event normalize đã ghi. Lỗi của
// cả envelope (luồng hay phiên bản chưa hỗ trợ, payload hỏng): phát lại
// nguyên byte envelope, vì không phần tử nào của nó đã lên events.norm.
//
// Tham số:
//   - record: bản ghi đọc thẳng từ partition DLQ (topic, partition, offset
//     do broker trả; giá trị là byte envelope gốc; header theo normcontract).
//
// Trả kế hoạch phát lại; *NotReplayableError với mã lý do khi bản ghi không
// được phát lại (phiên bản lạ, header hỏng, đích không được cấp, envelope
// không có định danh, header không khớp envelope).
func Plan(record *kgo.Record) (Replay, error) {
	headers, err := headerMap(record)
	if err != nil {
		return Replay{}, err
	}
	// Topic chỉ đọc (events.norm.dlq) chưa có đích phát lại: báo lý do này
	// trước khi kiểm mã lỗi, vì tập mã của Event sink khác Event normalize.
	if _, granted := replayDestinations[record.Topic]; !granted {
		return Replay{}, refuse(ReasonDestinationNotAllowed, "%s chưa có đích phát lại đã chốt (06.4 việc mở 12)", record.Topic)
	}
	if version := headers[normcontract.HeaderDLQVersion]; version != normcontract.DLQVersion {
		return Replay{}, refuse(ReasonUnsupportedVersion, "edr-dlq-version %q, công cụ đọc phiên bản %s", version, normcontract.DLQVersion)
	}
	errorCode := headers[normcontract.HeaderErrorCode]
	if !slices.Contains(normcontract.ErrorCodes, errorCode) {
		return Replay{}, refuse(ReasonMalformedHeaders, "mã lỗi %q ngoài tập cố định của Event normalize", errorCode)
	}
	source, err := sourceCoordinate(headers)
	if err != nil {
		return Replay{}, err
	}
	destination, granted := replayDestinations[record.Topic]
	if !granted || source.Topic != destination {
		return Replay{}, refuse(ReasonDestinationNotAllowed, "bản ghi của %s có nguồn %s, không phải đích phát lại được cấp", record.Topic, source.Topic)
	}
	agentID, identified := headers[normcontract.HeaderAgentID]
	if !identified {
		return Replay{}, refuse(ReasonNoIdentity, "envelope không có định danh (mã %s); chỉ xem được, không phát lại", errorCode)
	}
	envelope, err := checkedEnvelope(record, headers, agentID)
	if err != nil {
		return Replay{}, err
	}
	batch := envelope.GetBatch()
	replay := Replay{
		DLQ:         Coordinate{Topic: record.Topic, Partition: record.Partition, Offset: record.Offset},
		Source:      source,
		ErrorCode:   errorCode,
		Destination: destination,
		// Key là agent_id như Gateway ghi: Event normalize kiểm key khớp
		// envelope, và mọi bản ghi của một Agent nằm cùng partition.
		Key:        []byte(envelope.GetAgentId()),
		AgentID:    envelope.GetAgentId(),
		GroupID:    envelope.GetGroupId(),
		Hostname:   envelope.GetHostname(),
		ReceivedAt: envelope.GetFirstReceivedTimeUnixMs(),
		QueueEpoch: envelope.GetQueueEpoch(),
		Stream:     batch.GetStream(),
		FirstSeq:   batch.GetFirstSeq(),
		Count:      batch.GetCount(),
	}
	if _, perElement := headers[normcontract.HeaderItemIndex]; !perElement {
		// Lỗi của cả envelope: không phần tử nào đã lên events.norm, phát lại
		// nguyên byte gốc nên ID của mọi phần tử giữ nguyên.
		replay.Value = record.Value
		return replay, nil
	}
	return planElement(replay, envelope, headers)
}

// planElement hoàn tất kế hoạch phát lại một phần tử lỗi: cắt byte phần tử
// theo index gốc, kiểm số và ID trong header, dựng envelope count = 1.
//
// Tham số:
//   - replay:   kế hoạch đã có bối cảnh của envelope gốc (Agent, nhóm…).
//   - envelope: envelope gốc đã giải mã và đã khớp header.
//   - headers:  header của bản ghi DLQ, có nhóm "phần tử".
//
// Trả kế hoạch có Value là envelope mới; *NotReplayableError khi index, số
// hay ID trong header không khớp envelope.
func planElement(replay Replay, envelope *rawv1.RawUplinkBatch, headers map[string]string) (Replay, error) {
	batch := envelope.GetBatch()
	index, err := strconv.Atoi(headers[normcontract.HeaderItemIndex])
	if err != nil || index < 0 {
		return Replay{}, refuse(ReasonMalformedHeaders, "edr-item-index không phải số không âm")
	}
	recordSeq, err := strconv.ParseInt(headers[normcontract.HeaderRecordSeq], 10, 64)
	if err != nil {
		return Replay{}, refuse(ReasonMalformedHeaders, "edr-record-seq không phải số")
	}
	// payload_version và stream đã khớp header; payload chỉ cần đúng khuôn
	// "chuỗi phần tử trường 1" để cắt byte, không cần giải mã phần tử.
	elements, err := uplinkcontract.SplitElements(batch.GetPayload())
	if err != nil || len(elements) != int(batch.GetCount()) || index >= len(elements) {
		return Replay{}, refuse(ReasonEnvelopeMismatch, "không cắt được phần tử index %d từ payload của envelope", index)
	}
	if recordSeq != batch.GetFirstSeq()+int64(index) {
		return Replay{}, refuse(ReasonEnvelopeMismatch, "edr-record-seq %d khác first_seq + index", recordSeq)
	}
	eventID := rawcontract.EventID(envelope.GetAgentId(), envelope.GetQueueEpoch(), int32(batch.GetStream()), recordSeq)
	if headers[normcontract.HeaderEventID] != eventID {
		return Replay{}, refuse(ReasonEnvelopeMismatch, "edr-event-id khác ID tính từ envelope")
	}
	value, err := proto.MarshalOptions{Deterministic: true}.Marshal(&rawv1.RawUplinkBatch{
		AgentId:                 envelope.GetAgentId(),
		GroupId:                 envelope.GetGroupId(),
		FirstReceivedTimeUnixMs: envelope.GetFirstReceivedTimeUnixMs(),
		QueueEpoch:              envelope.GetQueueEpoch(),
		Hostname:                envelope.GetHostname(),
		Batch: &uplinkv1.UplinkBatch{
			Stream: batch.GetStream(),
			// Số gốc của phần tử: Event normalize tính record_seq =
			// first_seq + 0, nên ID của phần tử phát lại không đổi.
			FirstSeq:       recordSeq,
			Count:          1,
			PayloadVersion: batch.GetPayloadVersion(),
			// Bọc lại byte phần tử gốc thành payload một phần tử; byte bên
			// trong giữ nguyên như Agent gửi.
			Payload: uplinkcontract.JoinElements([][]byte{elements[index]}),
		},
	})
	if err != nil {
		return Replay{}, fmt.Errorf("mã hoá envelope phát lại: %w", err)
	}
	replay.Value = value
	replay.FirstSeq = recordSeq
	replay.Count = 1
	replay.EventID = eventID
	replay.Element = elements[index]
	return replay, nil
}

// headerMap chuyển header Kafka của bản ghi DLQ thành map tên → giá trị.
//
// Tham số:
//   - record: bản ghi DLQ.
//
// Trả map; *NotReplayableError ReasonMalformedHeaders khi một tên header lặp
// lại (định dạng DLQ mỗi tên một lần, lặp nghĩa là không biết tin giá trị nào).
func headerMap(record *kgo.Record) (map[string]string, error) {
	headers := make(map[string]string, len(record.Headers))
	for _, header := range record.Headers {
		if _, dup := headers[header.Key]; dup {
			return nil, refuse(ReasonMalformedHeaders, "header %s lặp lại", header.Key)
		}
		headers[header.Key] = string(header.Value)
	}
	return headers, nil
}

// sourceCoordinate đọc toạ độ bản ghi nguồn từ ba header nguồn.
//
// Tham số:
//   - headers: header của bản ghi DLQ.
//
// Trả toạ độ; *NotReplayableError ReasonMalformedHeaders khi thiếu topic
// hoặc partition, offset không phải số không âm.
func sourceCoordinate(headers map[string]string) (Coordinate, error) {
	topic := headers[normcontract.HeaderSourceTopic]
	partition, perr := strconv.ParseInt(headers[normcontract.HeaderSourcePartition], 10, 32)
	offset, oerr := strconv.ParseInt(headers[normcontract.HeaderSourceOffset], 10, 64)
	if topic == "" || perr != nil || oerr != nil || partition < 0 || offset < 0 {
		return Coordinate{}, refuse(ReasonMalformedHeaders, "toạ độ nguồn thiếu hoặc sai dạng")
	}
	return Coordinate{Topic: topic, Partition: int32(partition), Offset: offset}, nil
}

// checkedEnvelope giải mã byte envelope của bản ghi DLQ và đòi mọi header
// "dựng lại" khớp đúng trường tương ứng trong envelope. Byte envelope là
// nguồn khi phát lại (06.4 mục 3); header chỉ là bản chép để đọc nhanh, nên
// lệch nhau nghĩa là bản ghi đã bị sửa hoặc Event normalize lỗi.
//
// Tham số:
//   - record:  bản ghi DLQ (giá trị và key).
//   - headers: header của bản ghi.
//   - agentID: giá trị header edr-agent-id.
//
// Trả envelope đã kiểm; *NotReplayableError ReasonEnvelopeMismatch khi byte
// không giải mã được, Agent không phải UUID chuẩn chữ thường, epoch sai độ
// dài, key hay một header lệch envelope.
func checkedEnvelope(record *kgo.Record, headers map[string]string, agentID string) (*rawv1.RawUplinkBatch, error) {
	var envelope rawv1.RawUplinkBatch
	if err := proto.Unmarshal(record.Value, &envelope); err != nil {
		return nil, refuse(ReasonEnvelopeMismatch, "header có Agent nhưng byte envelope không giải mã được")
	}
	if parsed, err := uuid.Parse(envelope.GetAgentId()); err != nil || parsed.String() != envelope.GetAgentId() {
		return nil, refuse(ReasonEnvelopeMismatch, "agent_id của envelope không phải UUID chuẩn")
	}
	if len(envelope.GetQueueEpoch()) != uplinkcontract.QueueEpochBytes || envelope.GetBatch() == nil {
		return nil, refuse(ReasonEnvelopeMismatch, "envelope thiếu queue_epoch 16 byte hoặc lô")
	}
	batch := envelope.GetBatch()
	// Mỗi cặp: header → giá trị cùng nghĩa đọc từ envelope, viết đúng như
	// event-normalize-dlq.vrl viết (chuỗi gốc, số thập phân, epoch hex
	// thường, tên enum Stream). Tên Máy vắng nghĩa là rỗng.
	want := map[string]string{
		normcontract.HeaderAgentID:        envelope.GetAgentId(),
		normcontract.HeaderGroupID:        envelope.GetGroupId(),
		normcontract.HeaderHostname:       envelope.GetHostname(),
		normcontract.HeaderReceivedAt:     strconv.FormatInt(envelope.GetFirstReceivedTimeUnixMs(), 10),
		normcontract.HeaderQueueEpoch:     hex.EncodeToString(envelope.GetQueueEpoch()),
		normcontract.HeaderStream:         batch.GetStream().String(),
		normcontract.HeaderFirstSeq:       strconv.FormatInt(batch.GetFirstSeq(), 10),
		normcontract.HeaderCount:          strconv.FormatUint(uint64(batch.GetCount()), 10),
		normcontract.HeaderPayloadVersion: strconv.FormatUint(uint64(batch.GetPayloadVersion()), 10),
	}
	for name, value := range want {
		if headers[name] != value {
			return nil, refuse(ReasonEnvelopeMismatch, "header %s khác envelope", name)
		}
	}
	if agentID != envelope.GetAgentId() || string(record.Key) != agentID {
		return nil, refuse(ReasonEnvelopeMismatch, "key hoặc edr-agent-id khác agent_id của envelope")
	}
	return &envelope, nil
}
