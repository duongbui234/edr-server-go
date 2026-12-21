package dlq

import (
	"encoding/hex"
	"errors"
	"strconv"
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Fixture vàng của 06.4 mục 2 (Agent, epoch, ID của 43 chép từ tài liệu).
const (
	goldenAgentID = "00000000-0000-4000-8000-000000000005"
	goldenEpoch   = "00112233445566778899aabbccddeeff"
	goldenID43    = "7054b2588dd6d1c790d678176c40429e519fb5d41c13f0e7331dd3689aacb5bc"
)

// Bối cảnh lúc giữ chỗ của lô 42–44 trong các test này.
const (
	testGroup      = "4b0f3a52-5f55-4f4e-9d0e-6b8cb2d1e001"
	testHostname   = "KT-05"
	testReceivedAt = int64(1764577800000) // 01/12/2025 08:30:00 UTC, ms.
)

// 06.4 mục 2 "Định danh khi sửa lỗi": phát lại một phần tử dựng envelope
// mới với first_seq bằng số gốc và count = 1, giữ nguyên byte phần tử, Agent,
// epoch, luồng, nhóm, tên Máy và giờ nhận. Byte phần tử là byte Agent gửi
// (quyết định 20/12/2026: cắt từ envelope trong DLQ, không mã hoá lại), và ID
// tính từ envelope mới bằng đúng ID fixture của 43.
func TestPlanCutsFailedElementWithOriginalContext(t *testing.T) {
	items := testItems(t)
	record := dlqRecord(t, envelopeBytes(t, items), elementHeaders(1, 43, goldenID43))

	replay, err := Plan(record)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}

	if replay.Destination != rawcontract.Topic {
		t.Errorf("đích = %q, muốn topic nguồn %q", replay.Destination, rawcontract.Topic)
	}
	if string(replay.Key) != goldenAgentID {
		t.Errorf("key = %q, muốn agent_id như Gateway ghi", replay.Key)
	}
	if replay.EventID != goldenID43 {
		t.Errorf("ID = %s, muốn %s", replay.EventID, goldenID43)
	}
	var got rawv1.RawUplinkBatch
	if err := proto.Unmarshal(replay.Value, &got); err != nil {
		t.Fatalf("giá trị phát lại không phải RawUplinkBatch: %v", err)
	}
	epoch, _ := hex.DecodeString(goldenEpoch)
	if got.GetAgentId() != goldenAgentID || got.GetGroupId() != testGroup || got.GetHostname() != testHostname ||
		got.GetFirstReceivedTimeUnixMs() != testReceivedAt || hex.EncodeToString(got.GetQueueEpoch()) != hex.EncodeToString(epoch) {
		t.Errorf("bối cảnh lúc nhận đổi: %+v", &got)
	}
	batch := got.GetBatch()
	if batch.GetStream() != uplinkv1.Stream_STREAM_TELEMETRY || batch.GetFirstSeq() != 43 || batch.GetCount() != 1 ||
		batch.GetPayloadVersion() != uplinkcontract.TelemetryPayloadV1 {
		t.Errorf("lô phát lại = stream %v, first_seq %d, count %d, version %d; muốn TELEMETRY, 43, 1, 1",
			batch.GetStream(), batch.GetFirstSeq(), batch.GetCount(), batch.GetPayloadVersion())
	}
	elements, err := uplinkcontract.SplitElements(batch.GetPayload())
	if err != nil || len(elements) != 1 || string(elements[0]) != string(items[1]) {
		t.Errorf("payload phát lại không phải đúng byte phần tử 43: %v", err)
	}
}

// Lỗi của cả envelope (luồng hay phiên bản payload chưa có ánh xạ) không có
// phần tử nào đã lên events.norm: phát lại đúng byte envelope gốc, nên mọi
// phần tử giữ số và ID khi Event normalize đã sửa chuẩn hoá lại.
func TestPlanReplaysWholeEnvelopeForEnvelopeLevelError(t *testing.T) {
	original := envelopeBytes(t, testItems(t))
	record := dlqRecord(t, original, identifiedHeaders("UNSUPPORTED_PAYLOAD"))

	replay, err := Plan(record)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}

	if string(replay.Value) != string(original) {
		t.Error("lỗi cả envelope: giá trị phát lại phải là nguyên byte envelope gốc")
	}
	if replay.FirstSeq != 42 || replay.Count != 3 || replay.EventID != "" {
		t.Errorf("first_seq %d, count %d, ID %q; muốn 42, 3 và không ID riêng", replay.FirstSeq, replay.Count, replay.EventID)
	}
}

// 06.4 mục 3: envelope không giải mã được thì DLQ không có Agent hay số
// (key là toạ độ nguồn). Công cụ không đoán Agent nên không phát lại.
func TestPlanRefusesEnvelopeWithoutIdentity(t *testing.T) {
	headers := identifiedHeaders("INVALID_RAW_ENVELOPE")
	for _, name := range []string{
		normcontract.HeaderAgentID, normcontract.HeaderGroupID, normcontract.HeaderHostname, normcontract.HeaderReceivedAt,
		normcontract.HeaderQueueEpoch, normcontract.HeaderStream, normcontract.HeaderFirstSeq, normcontract.HeaderCount,
		normcontract.HeaderPayloadVersion,
	} {
		delete(headers, name)
	}

	_, err := Plan(dlqRecord(t, []byte{0xff, 0xff, 0x00}, headers))

	requireNotReplayable(t, err, ReasonNoIdentity)
}

// Header chỉ là bản chép để đọc nhanh; byte envelope là nguồn khi phát lại.
// Header lệch envelope (ID, nhóm, số) thì phát lại có thể mang sai ID hay sai
// nhóm, nên công cụ từ chối thay vì chọn một bên.
func TestPlanRefusesHeadersThatDisagreeWithEnvelope(t *testing.T) {
	value := envelopeBytes(t, testItems(t))
	for name, change := range map[string]func(map[string]string){
		"ID khác":           func(h map[string]string) { h[normcontract.HeaderEventID] = goldenID43[:63] + "0" },
		"nhóm khác":         func(h map[string]string) { h[normcontract.HeaderGroupID] = "nhóm-khác" },
		"tên Máy khác":      func(h map[string]string) { delete(h, normcontract.HeaderHostname) },
		"số khác index":     func(h map[string]string) { h[normcontract.HeaderRecordSeq] = "44" },
		"index ngoài lô":    func(h map[string]string) { h[normcontract.HeaderItemIndex] = "3" },
		"giờ nhận khác":     func(h map[string]string) { h[normcontract.HeaderReceivedAt] = "1" },
		"epoch khác":        func(h map[string]string) { h[normcontract.HeaderQueueEpoch] = goldenEpoch[:31] + "0" },
		"phiên bản payload": func(h map[string]string) { h[normcontract.HeaderPayloadVersion] = "2" },
	} {
		t.Run(name, func(t *testing.T) {
			headers := elementHeaders(1, 43, goldenID43)
			change(headers)

			_, err := Plan(dlqRecord(t, value, headers))

			requireNotReplayable(t, err, ReasonEnvelopeMismatch)
		})
	}
}

// Bên đọc từ chối phiên bản định dạng DLQ lạ thay vì đọc sai (06.4 mục 3).
func TestPlanRefusesUnknownDLQVersion(t *testing.T) {
	headers := elementHeaders(1, 43, goldenID43)
	headers[normcontract.HeaderDLQVersion] = "2"

	_, err := Plan(dlqRecord(t, envelopeBytes(t, testItems(t)), headers))

	requireNotReplayable(t, err, ReasonUnsupportedVersion)
}

// Quyền ghi của công cụ giới hạn theo đích được cấp (06.4 mục 1): bản ghi
// events.raw.dlq chỉ được ghi lại vào agent.events.raw. Nguồn ghi trong header
// là topic khác (kể cả chính DLQ, vốn sẽ thành vòng) thì từ chối.
func TestPlanRefusesSourceTopicOutsideGrantedDestination(t *testing.T) {
	for _, source := range []string{normcontract.DLQTopic, normcontract.Topic} {
		t.Run(source, func(t *testing.T) {
			headers := elementHeaders(1, 43, goldenID43)
			headers[normcontract.HeaderSourceTopic] = source

			_, err := Plan(dlqRecord(t, envelopeBytes(t, testItems(t)), headers))

			requireNotReplayable(t, err, ReasonDestinationNotAllowed)
		})
	}
}

// testItems dựng ba phần tử TelemetryItemV1 đăng nhập thất bại (42–44) như
// Agent gửi; mỗi phần tử khác tài khoản để byte của chúng khác nhau.
func testItems(t *testing.T) [][]byte {
	t.Helper()
	var items [][]byte
	for i, account := range []string{`KT05\administrator`, `KT05\ketoan01`, `KT05\guest`} {
		item, err := proto.Marshal(&uplinkv1.TelemetryItemV1{
			EventTimeUnixMs: testReceivedAt - int64(10-i)*1000,
			Body: &uplinkv1.TelemetryItemV1_Authentication{Authentication: &uplinkv1.AuthenticationV1{
				Operation: uplinkv1.AuthenticationV1_OPERATION_LOGON,
				Outcome:   uplinkv1.AuthenticationV1_OUTCOME_FAILURE,
				Account:   account,
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, item)
	}
	return items
}

// envelopeBytes dựng byte RawUplinkBatch của lô 42–44 như Gateway ghi lên
// agent.events.raw (Event normalize chép nguyên byte này vào DLQ).
func envelopeBytes(t *testing.T, items [][]byte) []byte {
	t.Helper()
	epoch, err := hex.DecodeString(goldenEpoch)
	if err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(&rawv1.RawUplinkBatch{
		AgentId:                 goldenAgentID,
		GroupId:                 testGroup,
		FirstReceivedTimeUnixMs: testReceivedAt,
		QueueEpoch:              epoch,
		Hostname:                testHostname,
		Batch: &uplinkv1.UplinkBatch{
			Stream:         uplinkv1.Stream_STREAM_TELEMETRY,
			FirstSeq:       42,
			Count:          uint32(len(items)), // #nosec G115 -- ba phần tử
			PayloadVersion: uplinkcontract.TelemetryPayloadV1,
			Payload:        uplinkcontract.JoinElements(items),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return value
}

// identifiedHeaders là header Event normalize ghi cho một envelope đã xác
// thực được định danh (06.4 mục 3), mã lỗi errorCode, nguồn ở offset 12.
func identifiedHeaders(errorCode string) map[string]string {
	return map[string]string{
		normcontract.HeaderDLQVersion:      normcontract.DLQVersion,
		normcontract.HeaderErrorCode:       errorCode,
		normcontract.HeaderSourceTopic:     rawcontract.Topic,
		normcontract.HeaderSourcePartition: "0",
		normcontract.HeaderSourceOffset:    "12",
		normcontract.HeaderDetectedAt:      strconv.FormatInt(testReceivedAt+5000, 10),
		normcontract.HeaderAgentID:         goldenAgentID,
		normcontract.HeaderGroupID:         testGroup,
		normcontract.HeaderHostname:        testHostname,
		normcontract.HeaderReceivedAt:      strconv.FormatInt(testReceivedAt, 10),
		normcontract.HeaderQueueEpoch:      goldenEpoch,
		normcontract.HeaderStream:          "STREAM_TELEMETRY",
		normcontract.HeaderFirstSeq:        "42",
		normcontract.HeaderCount:           "3",
		normcontract.HeaderPayloadVersion:  "1",
	}
}

// elementHeaders là identifiedHeaders của lỗi thuộc phần tử index, số seq,
// ID eventID (lỗi kết quả đăng nhập, như ca bản ghi 43 của ticket 06).
func elementHeaders(index int, seq int64, eventID string) map[string]string {
	headers := identifiedHeaders("AUTH_STATUS_UNSUPPORTED")
	headers[normcontract.HeaderItemIndex] = strconv.Itoa(index)
	headers[normcontract.HeaderRecordSeq] = strconv.FormatInt(seq, 10)
	headers[normcontract.HeaderEventID] = eventID
	return headers
}

// dlqRecord dựng bản ghi Kafka đọc từ events.raw.dlq offset 7 với giá trị
// value và header headers; key là agent_id khi header có Agent, ngược lại là
// toạ độ nguồn (06.4 mục 3).
func dlqRecord(t *testing.T, value []byte, headers map[string]string) *kgo.Record {
	t.Helper()
	key := headers[normcontract.HeaderAgentID]
	if key == "" {
		key = headers[normcontract.HeaderSourceTopic] + ":" + headers[normcontract.HeaderSourcePartition] + ":" + headers[normcontract.HeaderSourceOffset]
	}
	record := &kgo.Record{Topic: normcontract.DLQTopic, Partition: 0, Offset: 7, Key: []byte(key), Value: value}
	for name, v := range headers {
		record.Headers = append(record.Headers, kgo.RecordHeader{Key: name, Value: []byte(v)})
	}
	return record
}

// requireNotReplayable đòi err là ErrNotReplayable với mã lý do reason.
func requireNotReplayable(t *testing.T, err error, reason string) {
	t.Helper()
	var refused *NotReplayableError
	if !errors.As(err, &refused) {
		t.Fatalf("lỗi = %v, muốn NotReplayableError %s", err, reason)
	}
	if refused.Reason != reason {
		t.Fatalf("lý do = %s, muốn %s", refused.Reason, reason)
	}
}

// TestParseCoordinateReadsTheAlertFormat kiểm toạ độ người vận hành chép từ
// cảnh báo hay từ key DLQ được đọc theo cùng luật với header toạ độ nguồn:
// cùng một bản ghi thì show và rewind hiểu như nhau.
func TestParseCoordinateReadsTheAlertFormat(t *testing.T) {
	at, err := ParseCoordinate("agent.events.raw:0:007")
	if err != nil {
		t.Fatalf("ParseCoordinate: %v", err)
	}
	if want := (Coordinate{Topic: "agent.events.raw", Partition: 0, Offset: 7}); at != want {
		t.Fatalf("ParseCoordinate = %+v, muốn %+v", at, want)
	}
	if at.String() != "agent.events.raw:0:7" {
		t.Fatalf("String() = %q", at.String())
	}
	for _, bad := range []string{"", "agent.events.raw:0", "agent.events.raw:0:1:2", ":0:1", "agent.events.raw:-1:1", "agent.events.raw:0:x"} {
		if _, err := ParseCoordinate(bad); err == nil {
			t.Fatalf("ParseCoordinate(%q) phải báo lỗi", bad)
		}
	}
}
