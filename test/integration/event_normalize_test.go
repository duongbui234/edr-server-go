package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"google.golang.org/protobuf/proto"

	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Fixture vàng của 06.4 mục 2: lô first_seq = 42, count = 3 của luồng
// TELEMETRY, Agent và epoch cố định. Ba ID là giá trị chép từ 06.4 (nguồn
// độc lập với Event normalize), không tính lại trong test.
const (
	goldenAgentID = "00000000-0000-4000-8000-000000000005"
	goldenEpoch   = "00112233445566778899aabbccddeeff"
)

var goldenEventIDs = map[int64]string{
	42: "cf85d403c0a5ab922c603383154e40a9d9e922e60eb572b4e7cbba43c4681eed",
	43: "976bb1acf991d69883cee1be49237a9e3128c55e53858dfeb25e279829a183b7",
	44: "b7ea2c5ff4cfdbf73346f0dea241eef6175dc45dc3fd5533d1c17e9f66a5a887",
}

// Ba lần đăng nhập thất bại của KT-05 (fixture vàng 42–44) đặt lên
// agent.events.raw trong một envelope. Event normalize tách lô, tính
// record_seq = first_seq + index và ID theo 06.4 mục 2, ánh xạ sang
// Authentication 3002 của OCSF v1.4.0 (06.4 mục 3) và ghi ba bản ghi lên
// events.norm với key agent_id. Nhóm, tên Máy và giờ nhận lấy từ envelope.
func TestEventNormalizeMapsKT05GoldenFixtureToOCSF(t *testing.T) {
	t.Parallel()
	requireEventNormalize(t)
	items, err := agentsim.KT05Records(kt05Seed)
	require.NoError(t, err)
	epoch, err := hex.DecodeString(goldenEpoch)
	require.NoError(t, err)
	group := "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11"
	receivedAt := time.Date(2026, time.December, 1, 8, 30, 0, 123_000_000, time.UTC).UnixMilli()
	envelope := rawEnvelope(goldenAgentID, group, "KT-05", epoch, receivedAt, 42, items)

	normFrom := normTopicEnd(t)
	rawEnd := produceRawEnvelopes(t, envelope)
	events := normalizedEvents(t, goldenAgentID, normFrom, rawEnd)

	require.Len(t, events, 3, "mỗi phần tử của lô thành một sự kiện")
	for seq, id := range goldenEventIDs {
		// Neo eventIDFor (dùng ở các test khác) vào ba ID chép từ 06.4.
		require.Equal(t, id, eventIDFor(goldenAgentID, goldenEpoch, 1, seq))
	}
	for i, event := range events {
		seq := int64(42 + i)
		want := expectedKT05Event(t, items[i], seq, goldenEventIDs[seq], group, "KT-05", goldenEpoch, receivedAt)
		require.Equal(t, goldenAgentID, event.key, "key Kafka của events.norm là agent_id (06.4 mục 1)")
		require.Equal(t, want, event.body, "sự kiện %d", seq)
	}
}

// 06.4 mục 2: record_seq = first_seq + index tính trước khi lọc. Bản ghi 43
// thiếu kết quả đăng nhập không được chuẩn hoá (không gán là thất bại, 06.4
// mục 3) nhưng 42 và 44 vẫn giữ đúng ID của fixture, và envelope vẫn được
// xử lý xong (offset đi qua) chứ không chặn partition. Bản ghi DLQ của 43
// kiểm ở TestEventNormalizeSendsRecord43ToDLQWithOriginalEnvelope.
func TestEventNormalizeNumbersRecordsBeforeFiltering(t *testing.T) {
	t.Parallel()
	requireEventNormalize(t)
	agentID := uuid.NewString()
	items, err := agentsim.KT05Records(kt05Seed)
	require.NoError(t, err)
	var broken uplink.TelemetryItemV1
	require.NoError(t, proto.Unmarshal(items[1], &broken))
	broken.GetAuthentication().Outcome = uplink.AuthenticationV1_OUTCOME_UNSPECIFIED
	items[1], err = proto.MarshalOptions{Deterministic: true}.Marshal(&broken)
	require.NoError(t, err)
	epoch, err := hex.DecodeString(goldenEpoch)
	require.NoError(t, err)
	group := uuid.NewString()
	receivedAt := time.Date(2026, time.December, 1, 8, 30, 0, 0, time.UTC).UnixMilli()

	normFrom := normTopicEnd(t)
	rawEnd := produceRawEnvelopes(t, rawEnvelope(agentID, group, "KT-05", epoch, receivedAt, 42, items))
	events := normalizedEvents(t, agentID, normFrom, rawEnd)

	require.Len(t, events, 2, "43 không lên events.norm")
	seqs := []int64{42, 44}
	for i, event := range events {
		seq := seqs[i]
		require.Equal(t, strconv.FormatInt(seq, 10), event.body.EDR.RecordSeq)
		require.Equal(t, eventIDFor(agentID, goldenEpoch, 1, seq), event.body.EDR.EventID, "ID của %d", seq)
		require.Equal(t, 2, event.body.StatusID, "%d vẫn là đăng nhập thất bại", seq)
	}
}

// Máy đổi nhóm và tên sau khi 44 đã được giữ chỗ (06.4 mục 6; ticket 02):
// Gateway ghi 44 với nhóm, tên và giờ nhận cũ, 45–50 với thông tin mới, hai
// envelope riêng; Gateway chết sau khi broker nhận 44 nên 44 lên bus lần hai.
// Mỗi sự kiện mang đúng nhóm, tên Máy và giờ nhận của envelope chứa nó, và
// bản sao vật lý của 44 có cùng ID với bản đầu.
func TestEventNormalizeKeepsEnvelopeContextPerRecordAcrossGroupChange(t *testing.T) {
	t.Parallel()
	requireEventNormalize(t)
	agentID := uuid.NewString()
	epoch := make([]byte, uplinkcontract.QueueEpochBytes)
	copy(epoch, agentID) // Epoch riêng của test, đủ 16 byte.
	epochHex := hex.EncodeToString(epoch)
	items := telemetryItems(t, 44, 50)
	oldGroup, newGroup := uuid.NewString(), uuid.NewString()
	oldReceived := time.Date(2026, time.December, 1, 23, 59, 59, 900_000_000, time.UTC).UnixMilli()
	newReceived := time.Date(2026, time.December, 2, 0, 0, 1, 0, time.UTC).UnixMilli()
	first := rawEnvelope(agentID, oldGroup, "KT-05", epoch, oldReceived, 44, items[:1])

	normFrom := normTopicEnd(t)
	rawEnd := produceRawEnvelopes(t,
		first,
		rawEnvelope(agentID, newGroup, "KT-06", epoch, newReceived, 45, items[1:]),
		first, // Bản sao vật lý của 44: Gateway ghi lại sau khi chết giữa chừng.
	)
	events := normalizedEvents(t, agentID, normFrom, rawEnd)

	require.Len(t, events, 8, "44, 45–50 và bản sao của 44")
	bySeq := map[string][]edrFields{}
	hostnames := map[string][]string{}
	for _, event := range events {
		edr := event.body.EDR
		bySeq[edr.RecordSeq] = append(bySeq[edr.RecordSeq], edr)
		require.NotNil(t, event.body.Device, "envelope có tên Máy")
		hostnames[edr.RecordSeq] = append(hostnames[edr.RecordSeq], event.body.Device.Hostname)
	}
	require.Len(t, bySeq["44"], 2)
	require.Equal(t, bySeq["44"][0], bySeq["44"][1], "bản sao vật lý của 44 giống hệt bản đầu, kể cả ID")
	require.Equal(t, edrFields{
		EventID:    eventIDFor(agentID, epochHex, 1, 44),
		AgentID:    agentID,
		GroupID:    oldGroup,
		Stream:     "TELEMETRY",
		QueueEpoch: epochHex,
		RecordSeq:  "44",
		ReceivedAt: oldReceived,
	}, bySeq["44"][0], "44 mang nhóm và giờ nhận cũ")
	require.Equal(t, []string{"KT-05", "KT-05"}, hostnames["44"], "44 mang tên Máy cũ")
	for seq := int64(45); seq <= 50; seq++ {
		key := strconv.FormatInt(seq, 10)
		require.Len(t, bySeq[key], 1, "%d", seq)
		require.Equal(t, newGroup, bySeq[key][0].GroupID, "%d mang nhóm mới", seq)
		require.Equal(t, newReceived, bySeq[key][0].ReceivedAt, "%d mang giờ nhận mới", seq)
		require.Equal(t, []string{"KT-06"}, hostnames[key], "%d mang tên Máy mới", seq)
		require.Equal(t, eventIDFor(agentID, epochHex, 1, seq), bySeq[key][0].EventID)
	}
}

// eventIDFor tính ID theo công thức 06.4 mục 2 cho Agent và epoch do test
// sinh, để kiểm các ca ngoài fixture vàng. Công thức đã được neo bằng ba ID
// chép từ 06.4 ở test fixture vàng, nên đây là giá trị đối chiếu độc lập với
// VRL chứ không lặp lại cách VRL tính.
//
// Tham số:
//   - agentID:  UUID chữ thường.
//   - epochHex: queue_epoch hex chữ thường 32 ký tự.
//   - stream:   số luồng theo 06.1 (TELEMETRY = 1).
//   - seq:      record_seq.
//
// Trả SHA-256 hex chữ thường.
func eventIDFor(agentID, epochHex string, stream int, seq int64) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "edr-uplink-v1:%s:%s:%d:%d", agentID, epochHex, stream, seq))
	return hex.EncodeToString(sum[:])
}

// expectedKT05Event dựng sự kiện OCSF mong đợi cho một bản ghi đăng nhập
// thất bại của KT-05 theo bảng ánh xạ 06.4 mục 3. Giá trị nguồn (giờ, tài
// khoản, SID, IP) đọc từ byte bản ghi gửi đi; hằng ánh xạ (3002, 300201, mã
// 4625, kiểu đăng nhập 3 "Network") chép từ 06.4 và từ điển OCSF v1.4.0.
//
// Tham số:
//   - t:          test đang chạy.
//   - item:       byte TelemetryItemV1 đã gửi trong envelope.
//   - seq:        record_seq mong đợi.
//   - eventID:    ID mong đợi (fixture 06.4 hoặc giá trị đã kiểm ở test khác).
//   - group:      nhóm lúc nhận ghi trong envelope.
//   - hostname:   tên Máy ghi trong envelope; rỗng thì không có device.
//   - epochHex:   queue_epoch dạng hex thường.
//   - receivedAt: giờ nhận lần đầu (ms UTC) ghi trong envelope.
//
// Trả sự kiện đã chuẩn hoá mong đợi.
func expectedKT05Event(t *testing.T, item []byte, seq int64, eventID, group, hostname, epochHex string, receivedAt int64) ocsfAuthentication {
	t.Helper()
	var src uplink.TelemetryItemV1
	require.NoError(t, proto.Unmarshal(item, &src))
	auth := src.GetAuthentication()
	want := ocsfAuthentication{
		CategoryUID: 3,      // Identity & Access Management.
		ClassUID:    3002,   // Authentication.
		TypeUID:     300201, // 3002 × 100 + Logon.
		ActivityID:  1,      // Logon.
		StatusID:    2,      // Failure.
		SeverityID:  1,      // Informational: mức cảnh báo SOC do Detection engine quyết.
		Time:        src.GetEventTimeUnixMs(),
		Metadata: ocsfMetadata{
			Version: "1.4.0",
			Product: ocsfProduct{Name: "EDR Agent", VendorName: "EDR Server"},
		},
		User:        ocsfUser{Name: auth.GetAccount(), UID: auth.GetSid()},
		SrcEndpoint: &ocsfEndpoint{IP: auth.GetSourceIp()},
		LogonTypeID: 3,
		LogonType:   "Network",
		EDR: edrFields{
			EventID:        eventID,
			AgentID:        goldenAgentID,
			GroupID:        group,
			Stream:         "TELEMETRY",
			QueueEpoch:     epochHex,
			RecordSeq:      strconv.FormatInt(seq, 10),
			ReceivedAt:     receivedAt,
			WindowsEventID: 4625,
		},
	}
	if hostname != "" {
		want.Device = &ocsfDevice{Hostname: hostname, TypeID: 0}
	}
	return want
}

// ocsfAuthentication là hình dạng JSON của một sự kiện Authentication trên
// events.norm (06.4 mục 3). Test giải mã với DisallowUnknownFields, nên
// trường lạ là test đỏ: hình dạng này là hợp đồng với Event sink.
type ocsfAuthentication struct {
	CategoryUID int           `json:"category_uid"`
	ClassUID    int           `json:"class_uid"`
	TypeUID     int           `json:"type_uid"`
	ActivityID  int           `json:"activity_id"`
	StatusID    int           `json:"status_id"`
	SeverityID  int           `json:"severity_id"`
	Time        int64         `json:"time"`
	Metadata    ocsfMetadata  `json:"metadata"`
	User        ocsfUser      `json:"user"`
	SrcEndpoint *ocsfEndpoint `json:"src_endpoint,omitempty"`
	LogonTypeID int           `json:"logon_type_id,omitempty"`
	LogonType   string        `json:"logon_type,omitempty"`
	Device      *ocsfDevice   `json:"device,omitempty"`
	EDR         edrFields     `json:"edr"`
}

// ocsfMetadata, ocsfProduct, ocsfUser, ocsfEndpoint, ocsfDevice: các đối
// tượng OCSF v1.4.0 mà ánh xạ Authentication dùng.
type ocsfMetadata struct {
	Version string      `json:"version"`
	Product ocsfProduct `json:"product"`
}

type ocsfProduct struct {
	Name       string `json:"name"`
	VendorName string `json:"vendor_name"`
}

type ocsfUser struct {
	Name string `json:"name,omitempty"`
	UID  string `json:"uid,omitempty"`
}

type ocsfEndpoint struct {
	IP string `json:"ip"`
}

type ocsfDevice struct {
	Hostname string `json:"hostname"`
	TypeID   int    `json:"type_id"`
}

// edrFields là metadata nội bộ dưới "edr" (06.4 mục 2 "Nguồn dữ liệu").
type edrFields struct {
	EventID        string `json:"event_id"`
	AgentID        string `json:"agent_id"`
	GroupID        string `json:"group_id"`
	Stream         string `json:"stream"`
	QueueEpoch     string `json:"queue_epoch"`
	RecordSeq      string `json:"record_seq"`
	ReceivedAt     int64  `json:"received_at"`
	WindowsEventID int    `json:"windows_event_id,omitempty"`
}

// normalizedEvent là một bản ghi đọc từ events.norm.
type normalizedEvent struct {
	key    string             // Key Kafka (agent_id).
	offset int64              // Offset trên events.norm.
	body   ocsfAuthentication // JSON đã giải mã.
}

// rawEnvelope dựng một RawUplinkBatch của luồng TELEMETRY như Agent Gateway
// ghi (06.4 mục 2): payload ghép byte gốc từng phần tử theo thứ tự.
//
// Tham số:
//   - agentID, group, hostname: định danh và bối cảnh lúc giữ chỗ.
//   - epoch:                    queue_epoch 16 byte.
//   - receivedAt:               giờ nhận lần đầu, ms UTC.
//   - firstSeq:                 số của phần tử đầu.
//   - items:                    byte TelemetryItemV1 từng phần tử.
//
// Trả envelope; count = len(items).
func rawEnvelope(agentID, group, hostname string, epoch []byte, receivedAt, firstSeq int64, items [][]byte) *rawv1.RawUplinkBatch {
	return &rawv1.RawUplinkBatch{
		AgentId:                 agentID,
		GroupId:                 group,
		FirstReceivedTimeUnixMs: receivedAt,
		QueueEpoch:              epoch,
		Hostname:                hostname,
		Batch: &uplink.UplinkBatch{
			Stream:         uplink.Stream_STREAM_TELEMETRY,
			FirstSeq:       firstSeq,
			Count:          uint32(len(items)), // #nosec G115 -- vài chục phần tử
			PayloadVersion: uplinkcontract.TelemetryPayloadV1,
			Payload:        uplinkcontract.JoinElements(items),
		},
	}
}

// produceRawEnvelopes ghi các envelope lên agent.events.raw theo thứ tự, key
// agent_id, acks=all, như Agent Gateway (đầu vào của seam bus, ticket 05).
//
// Tham số:
//   - t:         test đang chạy; lỗi ghi làm test dừng.
//   - envelopes: envelope cần ghi.
//
// Trả offset kế tiếp sau bản ghi cuối vừa ghi: Event normalize đã commit tới
// offset này nghĩa là đã xử lý xong mọi envelope của lần gọi.
func produceRawEnvelopes(t *testing.T, envelopes ...*rawv1.RawUplinkBatch) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	client, err := kgo.NewClient(kgo.SeedBrokers(eventBrokers...), kgo.RequiredAcks(kgo.AllISRAcks()))
	require.NoError(t, err)
	defer client.Close()
	var end int64
	for _, envelope := range envelopes {
		value, err := proto.Marshal(envelope)
		require.NoError(t, err)
		record := &kgo.Record{Topic: rawcontract.Topic, Key: []byte(envelope.GetAgentId()), Value: value}
		// Ghi từng bản để giữ đúng thứ tự offset như các lần ghi của Gateway.
		produced, err := client.ProduceSync(ctx, record).First()
		require.NoError(t, err)
		end = produced.Offset + 1
	}
	return end
}

// normTopicEnd trả offset kế tiếp sẽ được ghi trên events.norm, để test chỉ
// đọc phần mình tạo ra (gói test dùng chung broker).
func normTopicEnd(t *testing.T) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	client, err := kgo.NewClient(kgo.SeedBrokers(eventBrokers...))
	require.NoError(t, err)
	defer client.Close()
	return topicEnd(t, ctx, client, normcontract.Topic)
}

// normalizedEvents chờ Event normalize xử lý xong agent.events.raw tới rawEnd
// rồi đọc mọi bản ghi key agentID trên events.norm từ offset normFrom.
//
// "Xử lý xong" đọc từ broker: offset consumer group của Event normalize đã
// commit đạt rawEnd. Event normalize bật acknowledgements, nên chỉ commit khi
// mọi sự kiện của envelope đã được Redpanda xác nhận trên events.norm; đọc
// sau đó thấy đủ, không cần chờ theo số lượng đoán trước.
//
// Tham số:
//   - t:        test đang chạy.
//   - agentID:  key cần lọc.
//   - normFrom: offset events.norm lấy trước khi ghi đầu vào.
//   - rawEnd:   kết quả produceRawEnvelopes.
//
// Trả các sự kiện theo thứ tự offset; test dừng khi quá hạn chờ hoặc JSON
// không đúng hình dạng ocsfAuthentication.
func normalizedEvents(t *testing.T, agentID string, normFrom, rawEnd int64) []normalizedEvent {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	client, err := kgo.NewClient(
		kgo.SeedBrokers(eventBrokers...),
		// Đọc thẳng partition, không vào consumer group: test chỉ quan sát.
		kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{normcontract.Topic: {0: kgo.NewOffset().At(normFrom)}}),
	)
	require.NoError(t, err)
	defer client.Close()
	waitNormalizeCommitted(t, ctx, client, rawEnd)
	end := topicEnd(t, ctx, client, normcontract.Topic)
	var out []normalizedEvent
	for next := normFrom; next < end; {
		fetches := client.PollFetches(ctx)
		if err := ctx.Err(); err != nil {
			t.Fatalf("đọc %s tới offset %d: dừng ở %d: %v", normcontract.Topic, end, next, err)
		}
		fetches.EachError(func(topic string, partition int32, err error) {
			t.Fatalf("đọc %s/%d: %v", topic, partition, err)
		})
		fetches.EachRecord(func(r *kgo.Record) {
			next = r.Offset + 1
			if r.Offset >= end || string(r.Key) != agentID {
				return
			}
			decoder := json.NewDecoder(bytes.NewReader(r.Value))
			decoder.DisallowUnknownFields()
			var body ocsfAuthentication
			if err := decoder.Decode(&body); err != nil {
				t.Fatalf("giải mã sự kiện ở offset %d: %v\n%s", r.Offset, err, r.Value)
			}
			out = append(out, normalizedEvent{key: string(r.Key), offset: r.Offset, body: body})
		})
	}
	return out
}

// waitNormalizeCommitted chờ tới khi consumer group của Event normalize đã
// commit offset ≥ rawEnd trên agent.events.raw, hỏi broker mỗi 200 ms.
//
// Tham số:
//   - t:      test đang chạy.
//   - ctx:    hạn chờ.
//   - client: client Kafka đã nối broker của gói test.
//   - rawEnd: offset cần đạt.
func waitNormalizeCommitted(t *testing.T, ctx context.Context, client *kgo.Client, rawEnd int64) {
	t.Helper()
	for {
		committed := normalizeCommitted(t, ctx, client)
		if committed >= rawEnd {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("Event normalize chưa commit tới offset %d của %s (đang ở %d): %v",
				rawEnd, rawcontract.Topic, committed, ctx.Err())
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// normalizeCommitted hỏi broker offset consumer group Event normalize đã
// commit trên partition 0 của agent.events.raw; -1 khi group chưa commit.
func normalizeCommitted(t *testing.T, ctx context.Context, client *kgo.Client) int64 {
	t.Helper()
	request := kmsg.NewPtrOffsetFetchRequest()
	request.Group = normcontract.ConsumerGroup
	topic := kmsg.NewOffsetFetchRequestTopic()
	topic.Topic = rawcontract.Topic
	topic.Partitions = []int32{0}
	request.Topics = append(request.Topics, topic)
	response, err := request.RequestWith(ctx, client)
	if err != nil {
		t.Fatalf("hỏi offset đã commit của group %s: %v", normcontract.ConsumerGroup, err)
	}
	if response.ErrorCode != 0 {
		t.Fatalf("hỏi offset đã commit của group %s: mã lỗi Kafka %d", normcontract.ConsumerGroup, response.ErrorCode)
	}
	for _, got := range response.Topics {
		for _, partition := range got.Partitions {
			if got.Topic == rawcontract.Topic && partition.Partition == 0 {
				return partition.Offset
			}
		}
	}
	return -1
}

// eventNormalize là Event normalize dùng chung của gói test: một container
// image Vector của repo (edr-vector), dựng ở lần đầu một test cần, đọc broker
// dùng chung qua mạng Docker riêng. Test tách dữ liệu theo key agent_id như
// mọi test bus khác.
var eventNormalize struct {
	once     sync.Once               // Chỉ dựng một lần dù nhiều test song song cùng gọi.
	err      error                   // Lỗi dựng; test nào gọi sau cũng thấy cùng lỗi.
	instance *eventNormalizeInstance // Container đang chạy; nil khi chưa dựng.
}

// vectorImage là image edr-vector build một lần cho cả gói test, dùng chung
// cho Event normalize dùng chung và các Event normalize riêng của từng test.
var vectorImage struct {
	once sync.Once // Chỉ build một lần.
	id   string    // ID image vừa build.
	err  error     // Lỗi build; mọi lần gọi sau thấy cùng lỗi.
}

// eventNormalizeInstance là một container Event normalize đang chạy.
type eventNormalizeInstance struct {
	// container: để đọc log và dọn.
	container testcontainers.Container
	// metricsURL: địa chỉ http://host:port/metrics của số đo Event normalize
	// (normcontract.MetricsPort đã ánh xạ ra máy chạy test).
	metricsURL string
}

// requireEventNormalize bảo đảm Event normalize đang chạy cạnh broker dùng
// chung; test dừng khi không dựng được. Trả container đó.
func requireEventNormalize(t *testing.T) *eventNormalizeInstance {
	t.Helper()
	eventNormalize.once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		eventNormalize.instance, eventNormalize.err = startEventNormalize(ctx, sharedEventBus)
	})
	if eventNormalize.err != nil {
		t.Fatalf("dựng Event normalize: %v", eventNormalize.err)
	}
	return eventNormalize.instance
}

// stopEventNormalize dọn container Event normalize nếu đã dựng. TestMain gọi
// sau m.Run, trước khi gỡ broker và mạng chung.
func stopEventNormalize() {
	if eventNormalize.instance != nil {
		_ = testcontainers.TerminateContainer(eventNormalize.instance.container)
	}
}

// startEventNormalize chạy Event normalize bằng image edr-vector của repo
// (build một lần, cùng lệnh với make images, nên descriptor và cấu hình là
// bản đóng gói thật) với cấu hình trong image, broker là listener nội bộ của
// bus. Cổng số đo được ánh xạ ra máy chạy test.
//
// Tham số:
//   - ctx: hạn cho việc build image (lần đầu) và khởi động container.
//   - bus: broker Event normalize đọc và ghi; container nối vào mạng của nó.
//
// Trả container đang chạy; lỗi khi build lỗi (kể cả vector test trong lúc
// build), Vector không khởi động hoặc không đọc được cổng số đo. Bên gọi
// dọn container bằng testcontainers.TerminateContainer.
func startEventNormalize(ctx context.Context, bus eventBus) (*eventNormalizeInstance, error) {
	return startEventNormalizeWithConfig(ctx, bus, "")
}

// startEventNormalizeWithConfig là startEventNormalize với cấu hình Vector
// thay thế, để test dựng lỗi cấu hình (ví dụ source thiếu toạ độ).
//
// Tham số:
//   - ctx:    như startEventNormalize.
//   - bus:    như startEventNormalize.
//   - config: nội dung YAML thay cho event-normalize.yaml trong image; rỗng
//     thì chạy đúng cấu hình đóng gói. Tệp VRL và descriptor vẫn của image.
//
// Trả như startEventNormalize.
func startEventNormalizeWithConfig(ctx context.Context, bus eventBus, config string) (*eventNormalizeInstance, error) {
	return startEventNormalizeWithFiles(ctx, bus, config)
}

// startEventNormalizeWithFiles là startEventNormalizeWithConfig kèm tệp đặt
// thêm vào container trước khi chạy, để test thay cả chương trình VRL (ví dụ
// ticket 07 dựng một ánh xạ lỗi rồi sửa lại).
//
// Tham số:
//   - ctx, bus, config: như startEventNormalizeWithConfig; config phải trỏ
//     tới tệp trong extra khi thay chương trình VRL.
//   - extra:            tệp chép vào container, đặt ngoài /etc/edr/vector để
//     không đè tệp của image.
//
// Trả như startEventNormalize.
func startEventNormalizeWithFiles(ctx context.Context, bus eventBus, config string, extra ...testcontainers.ContainerFile) (*eventNormalizeInstance, error) {
	vectorImage.once.Do(func() {
		vectorImage.id, vectorImage.err = buildVectorImage(ctx)
	})
	if vectorImage.err != nil {
		return nil, vectorImage.err
	}
	configPath := "/etc/edr/vector/event-normalize.yaml"
	files := extra
	if config != "" {
		// Đặt ngoài /etc/edr/vector để không đè tệp của image.
		configPath = "/tmp/event-normalize-test.yaml"
		files = append(files, testcontainers.ContainerFile{
			Reader: strings.NewReader(config), ContainerFilePath: configPath, FileMode: 0o644,
		})
	}
	metricsPort := fmt.Sprintf("%d/tcp", normcontract.MetricsPort)
	container, err := testcontainers.Run(ctx, vectorImage.id,
		network.WithNetworkName(nil, bus.network),
		testcontainers.WithEnv(map[string]string{
			// Cùng biến Compose đặt cho service event-normalize.
			// Broker testcontainers của ca xử lý dữ liệu dùng cổng plaintext riêng.
			"EDR_VECTOR_KAFKA_SECURE": "false",
			"EDR_KAFKA_USER":          "integration-test",
			"EDR_KAFKA_PASSWORD":      "integration-test-not-a-secret",
			// Biến bắt buộc của cấu hình. TLS tắt nên Vector không dùng CA
			// này; trỏ tới kho CA có sẵn của image để giá trị hợp lệ.
			"EDR_KAFKA_CA_FILE":                 "/etc/ssl/certs/ca-certificates.crt",
			"EDR_EVENT_NORMALIZE_KAFKA_BROKERS": bus.internalAddr,
		}),
		testcontainers.WithFiles(files...),
		testcontainers.WithCmd("event-normalize", "--config", configPath),
		// Compose không công bố cổng này; test ánh xạ để đọc số đo từ ngoài.
		testcontainers.WithExposedPorts(metricsPort),
		// Vector in dòng này khi mọi thành phần đã dựng xong và nguồn bắt
		// đầu đọc.
		testcontainers.WithWaitStrategy(wait.ForLog("Vector has started.").WithStartupTimeout(2*time.Minute)),
	)
	if err != nil {
		_ = testcontainers.TerminateContainer(container)
		return nil, fmt.Errorf("chạy Event normalize: %w", err)
	}
	endpoint, err := container.PortEndpoint(ctx, metricsPort, "http")
	if err != nil {
		_ = testcontainers.TerminateContainer(container)
		return nil, fmt.Errorf("đọc cổng số đo của Event normalize: %w", err)
	}
	return &eventNormalizeInstance{container: container, metricsURL: endpoint + "/metrics"}, nil
}

// buildVectorImage chạy docker build target edr-vector của
// deploy/docker/service.Dockerfile với context là gốc repo, như make images.
// Dùng docker CLI vì Dockerfile cần BuildKit (testcontainers build bằng API
// cũ không có BuildKit). Binary Vector lấy từ ảnh ghim trên GHCR (ADR 0012;
// package public, kéo không cần đăng nhập), nên máy chạy test cần mạng tới
// ghcr.io, hoặc đặt EDR_VECTOR_BIN_IMAGE tới ảnh tự build bằng make vector-bin.
//
// Tham số:
//   - ctx: hạn của lần build.
//
// Trả ID image vừa build (không gắn tag, để không ghi đè edr-vector:dev của
// lab đang chạy); lỗi kèm đầu ra của docker khi build hỏng.
func buildVectorImage(ctx context.Context) (string, error) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		return "", err
	}
	idFile := filepath.Join(os.TempDir(), fmt.Sprintf("edr-vector-it-%d.iid", os.Getpid()))
	defer func() { _ = os.Remove(idFile) }()
	cmd := exec.CommandContext(ctx, "docker", "build", // #nosec G204 -- đối số cố định
		"-f", filepath.Join(root, "deploy", "docker", "service.Dockerfile"),
		"--target", "edr-vector", "--iidfile", idFile,
		// Không kèm giá trị: docker lấy EDR_VECTOR_BIN_IMAGE từ môi trường
		// của test khi có (ảnh tự build), không có thì Dockerfile dùng ảnh
		// ghim. Cùng cách với make images và Compose.
		"--build-arg", "EDR_VECTOR_BIN_IMAGE",
		root)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("docker build edr-vector: %w\n%s", err, output)
	}
	id, err := os.ReadFile(idFile) // #nosec G304 -- tệp tạm do chính hàm này đặt tên
	if err != nil {
		return "", fmt.Errorf("đọc ID image edr-vector: %w", err)
	}
	return strings.TrimSpace(string(id)), nil
}
