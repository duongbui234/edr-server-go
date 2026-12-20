package agentmanagement

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"mime/multipart"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"google.golang.org/protobuf/proto"

	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/eventstorecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/sinkcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// RecoveryOptions là cấu hình của lệnh lập phạm vi chặn (receive-hold
// restore) và lệnh đối soát (receive-hold reconcile) sau khôi phục PostgreSQL
// (06.1 "Mất dữ liệu giữ chỗ sau khôi phục (Q50)"). Lệnh CLI dựng từ biến môi
// trường (recoveryOptionsFromEnv); test tích hợp dựng trực tiếp với kho riêng.
type RecoveryOptions struct {
	// KafkaBrokers: broker Redpanda có topic nguồn và DLQ. Thiếu thì lệnh lỗi:
	// không đọc được kho thì không mở dịch vụ.
	KafkaBrokers []string
	// KafkaOptions: TLS và danh tính SCRAM "restore" (chỉ READ trên năm topic
	// của recoveryTopics, ticket 12), do lệnh CLI nạp bằng
	// storetls.KafkaOptionsFromEnv.
	KafkaOptions []kgo.Opt
	// ClickHouseURL: địa chỉ HTTP(S) của kho sự kiện, ví dụ
	// https://clickhouse:8443. Lệnh CLI chỉ nhận https.
	ClickHouseURL string
	// ClickHousePassword: mật khẩu của danh tính chỉ đọc edr_restore.
	ClickHousePassword string
	// HTTPClient: client HTTP gọi ClickHouse, mang CA của kho; nil dùng
	// http.DefaultClient (chỉ test với kho HTTP).
	HTTPClient *http.Client
	// Actor: actor_id ghi vào kiểm toán, ví dụ "cli:1000".
	Actor string
	// Agents: chỉ đối soát khoảng chặn của các Agent này (cờ --agent của
	// CLI); rỗng là mọi Agent có khoảng chặn. Lệnh lập phạm vi không dùng
	// trường này: nó luôn xét mọi Agent có trong kho.
	Agents []uuid.UUID
	// Log: log vận hành; chỉ chứa Agent, luồng, số và mã lỗi, không chứa nội
	// dung sự kiện. nil dùng slog.Default().
	Log *slog.Logger
}

// recoveryClientID là client ID Kafka của hai lệnh, để broker và log nhận ra
// lần đọc của công cụ phục hồi.
const recoveryClientID = "edr-agent-management-restore"

// busStallTimeout là thời gian tối đa một lần đọc topic chờ broker trả bản
// ghi kế tiếp. Quá hạn thì lệnh dừng với lỗi thay vì treo (thử lại có giới
// hạn, CODING_STANDARDS); người vận hành chạy lại lệnh khi broker về.
const busStallTimeout = 30 * time.Second

// clickhouseTimeout là hạn của một truy vấn ClickHouse phía client, dài hơn
// max_execution_time 30 giây của hồ sơ edr_event_search mà edr_restore dùng.
const clickhouseTimeout = 45 * time.Second

// clickhouseMaxBody giới hạn thân phản hồi một truy vấn, để kho trả bất
// thường không làm tràn bộ nhớ lệnh. 256 MiB đủ cho bản tóm tắt và các khoảng
// chặn của lab.
const clickhouseMaxBody = 256 << 20

// recoveryTopics là năm topic lệnh phục hồi đọc (06.1 Q50 bước 1; 06.4 mục
// 1), cũng là năm topic danh tính "restore" có quyền READ: hai topic nguồn,
// DLQ của Event normalize và DLQ của Event sink. events.norm.dlq giữ 7 ngày,
// lâu hơn 72 giờ của topic nguồn, nên một số Event sink từ chối có thể chỉ
// còn ở đó; thiếu topic này thì cận trên của khoảng chặn thấp hơn số đã nhận
// và một epoch chỉ còn dấu vết ở đó không được ghi vào agent_queue_epoch.
var recoveryTopics = []string{
	rawcontract.Topic, rawcontract.ScanTopic, normcontract.DLQTopic, normcontract.ScanDLQTopic, sinkcontract.DLQTopic,
}

// eventStreams là các luồng có bản ghi trong kho sự kiện, lấy từ hợp đồng
// (rawcontract.EventStreams). STATUS và COMMAND_RESULT không lên bus nên
// không bị chặn.
var eventStreams = rawcontract.EventStreams

// topicStreams cho biết luồng nào được phép có trên mỗi topic: TELEMETRY và
// ALERT trên agent.events.raw và DLQ của nó, SCAN trên agent.scan và DLQ của
// nó, cả ba trên events.norm.dlq vì events.norm gom mọi luồng sự kiện (06.4
// mục 1). Bản ghi mang luồng khác là dữ liệu không đọc được.
var topicStreams = map[string][]uplink.Stream{
	rawcontract.Topic:         {uplink.Stream_STREAM_TELEMETRY, uplink.Stream_STREAM_ALERT},
	normcontract.DLQTopic:     {uplink.Stream_STREAM_TELEMETRY, uplink.Stream_STREAM_ALERT},
	rawcontract.ScanTopic:     {uplink.Stream_STREAM_SCAN},
	normcontract.ScanDLQTopic: {uplink.Stream_STREAM_SCAN},
	sinkcontract.DLQTopic:     rawcontract.EventStreams,
}

// queueEpoch là queue_epoch 16 byte dạng mảng, dùng làm khoá map.
type queueEpoch [uplinkcontract.QueueEpochBytes]byte

// hex trả epoch dạng hex chữ thường, như cột queue_epoch của ClickHouse và
// header edr-queue-epoch của DLQ.
func (e queueEpoch) hex() string { return hex.EncodeToString(e[:]) }

// busEnvelope là một bản ghi đã giải mã và kiểm của topic nguồn hay DLQ.
// Bản ghi events.norm.dlq là một sự kiện đã chuẩn hoá: first bằng last, batch
// và raw là nil vì không còn byte gốc của phần tử (như một dòng ClickHouse).
type busEnvelope struct {
	agent    uuid.UUID             // Agent của key, khớp agent_id trong envelope.
	epoch    queueEpoch            // queue_epoch của envelope.
	group    uuid.UUID             // Nhóm lúc giữ chỗ.
	hostname string                // Tên Máy lúc giữ chỗ; "" là chưa biết.
	received int64                 // Giờ nhận lần đầu, mili giây UTC.
	stream   uplink.Stream         // Luồng của lô.
	first    int64                 // Số đầu của lô.
	last     int64                 // Số cuối của lô, không tràn.
	batch    *uplink.UplinkBatch   // Lô gốc: phiên bản và byte payload để tính fingerprint; nil với events.norm.dlq.
	raw      *rawv1.RawUplinkBatch // Envelope đã giải mã; nil với events.norm.dlq.
}

// busVisitor nhận từng bản ghi khi quét topic. Đúng một trong ba trường hợp:
// envelope hợp lệ (env khác nil); bản ghi của một Agent đã biết mà không đọc
// được (unreadable khác uuid.Nil); bản ghi không gắn được với Agent nào (cả
// hai rỗng).
type busVisitor func(topic string, env *busEnvelope, unreadable uuid.UUID) error

// scanBus đọc thẳng mọi bản ghi còn giữ của các topic, không vào consumer
// group và không commit offset (06.1 Q50 bước 1: danh tính chỉ đọc, đọc
// thẳng partition), rồi gọi visit cho từng bản ghi theo thứ tự offset của
// partition.
//
// Tham số:
//   - ctx:    huỷ thì dừng giữa chừng.
//   - opts:   broker và danh tính Kafka.
//   - topics: các topic cần đọc.
//   - visit:  xử lý một bản ghi; trả lỗi thì dừng và trả lỗi đó.
//
// Trả map topic → đầy đủ (mọi partition còn giữ từ offset 0, chưa bản ghi
// nào hết hạn), dùng khi đối soát cần chứng minh một số chưa từng được nhận.
// Lỗi khi thiếu broker, topic không đọc được (thiếu quyền, không tồn tại),
// broker lỗi hoặc không trả bản ghi kế tiếp trong busStallTimeout: cả kho
// coi như không đọc được.
func scanBus(ctx context.Context, opts RecoveryOptions, topics []string, visit busVisitor) (map[string]bool, error) {
	if len(opts.KafkaBrokers) == 0 {
		return nil, errors.New("thiếu địa chỉ broker Kafka của lệnh phục hồi")
	}
	admin, err := kgo.NewClient(append([]kgo.Opt{
		kgo.SeedBrokers(opts.KafkaBrokers...), // Broker tìm leader của topic.
		kgo.ClientID(recoveryClientID),        // Nhận ra công cụ trong log broker.
	}, opts.KafkaOptions...)...)
	if err != nil {
		return nil, fmt.Errorf("mở client Kafka: %w", err)
	}
	defer admin.Close()
	complete := map[string]bool{}
	consume := map[string]map[int32]kgo.Offset{}
	// end[topic][partition]: offset kế tiếp sẽ ghi lúc bắt đầu quét. Bản ghi
	// mới hơn không cần: khi lập phạm vi dịch vụ đã dừng, còn khi đối soát
	// số trong phạm vi chặn không được ghi thêm.
	end := map[string]map[int32]int64{}
	next := map[string]map[int32]int64{}
	remaining := 0
	for _, topic := range topics {
		ranges, err := partitionOffsets(ctx, admin, topic)
		if err != nil {
			return nil, err
		}
		complete[topic] = true
		end[topic], next[topic] = map[int32]int64{}, map[int32]int64{}
		for partition, bounds := range ranges {
			complete[topic] = complete[topic] && bounds.start == 0
			if bounds.end <= bounds.start {
				continue // Partition rỗng hoặc mọi bản ghi đã hết hạn.
			}
			if consume[topic] == nil {
				consume[topic] = map[int32]kgo.Offset{}
			}
			consume[topic][partition] = kgo.NewOffset().At(bounds.start)
			end[topic][partition], next[topic][partition] = bounds.end, bounds.start
			remaining++
		}
	}
	if remaining == 0 {
		return complete, nil
	}
	reader, err := kgo.NewClient(append([]kgo.Opt{
		kgo.SeedBrokers(opts.KafkaBrokers...),
		kgo.ClientID(recoveryClientID),
		// Đọc thẳng partition tại offset còn giữ sớm nhất: không consumer
		// group, không commit, nên không làm lệch tiến độ của Event normalize.
		kgo.ConsumePartitions(consume),
	}, opts.KafkaOptions...)...)
	if err != nil {
		return nil, fmt.Errorf("mở client đọc Kafka: %w", err)
	}
	defer reader.Close()
	for remaining > 0 {
		pollCtx, cancel := context.WithTimeout(ctx, busStallTimeout)
		fetches := reader.PollFetches(pollCtx)
		// Đọc trạng thái hạn trước cancel: sau cancel, Err luôn khác nil.
		stalled := errors.Is(pollCtx.Err(), context.DeadlineExceeded)
		cancel()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, fetchErr := range fetches.Errors() {
			if errors.Is(fetchErr.Err, context.DeadlineExceeded) {
				continue
			}
			return nil, fmt.Errorf("đọc %s/%d: %w", fetchErr.Topic, fetchErr.Partition, fetchErr.Err)
		}
		progressed := false
		var visitErr error
		fetches.EachRecord(func(record *kgo.Record) {
			want, ok := next[record.Topic][record.Partition]
			if visitErr != nil || !ok || record.Offset < want || record.Offset >= end[record.Topic][record.Partition] {
				return
			}
			progressed = true
			next[record.Topic][record.Partition] = record.Offset + 1
			if record.Offset+1 >= end[record.Topic][record.Partition] {
				remaining--
			}
			env, unreadable := decodeBusRecord(record)
			visitErr = visit(record.Topic, env, unreadable)
		})
		if visitErr != nil {
			return nil, visitErr
		}
		if !progressed && stalled {
			return nil, fmt.Errorf("broker không trả bản ghi kế tiếp trong %s", busStallTimeout)
		}
	}
	return complete, nil
}

// offsetBounds là khoảng offset còn giữ của một partition: [start, end).
type offsetBounds struct {
	start int64 // Offset sớm nhất còn giữ; bản ghi trước đó đã hết hạn.
	end   int64 // High watermark: offset kế tiếp sẽ được ghi.
}

// partitionOffsets hỏi broker các partition của topic và khoảng offset còn
// giữ của từng partition (Metadata rồi ListOffsets -2 và -1).
//
// Tham số:
//   - ctx:    hạn của các lời gọi.
//   - client: client đã nối broker.
//   - topic:  topic cần hỏi.
//
// Trả map partition → khoảng; lỗi khi topic không tồn tại, thiếu quyền,
// không có partition hoặc broker trả lỗi.
func partitionOffsets(ctx context.Context, client *kgo.Client, topic string) (map[int32]offsetBounds, error) {
	metadata := kmsg.NewPtrMetadataRequest()
	requestTopic := kmsg.NewMetadataRequestTopic()
	requestTopic.Topic = kmsg.StringPtr(topic)
	metadata.Topics = append(metadata.Topics, requestTopic)
	described, err := metadata.RequestWith(ctx, client)
	if err != nil {
		return nil, fmt.Errorf("hỏi metadata của %s: %w", topic, err)
	}
	ranges := map[int32]offsetBounds{}
	for _, got := range described.Topics {
		if got.Topic == nil || *got.Topic != topic {
			return nil, fmt.Errorf("metadata thiếu tên topic %s", topic)
		}
		if err := kerr.ErrorForCode(got.ErrorCode); err != nil {
			return nil, fmt.Errorf("topic %s: %w", topic, err)
		}
		for _, partition := range got.Partitions {
			if err := kerr.ErrorForCode(partition.ErrorCode); err != nil {
				return nil, fmt.Errorf("metadata của %s/%d: %w", topic, partition.Partition, err)
			}
			// -1 đánh dấu chưa có phản hồi, để phản hồi thiếu không thành offset 0.
			ranges[partition.Partition] = offsetBounds{start: -1, end: -1}
		}
	}
	if len(ranges) == 0 {
		return nil, fmt.Errorf("topic %s không có partition nào", topic)
	}
	// -2 hỏi offset sớm nhất còn giữ, -1 hỏi offset kế tiếp sẽ ghi.
	for _, timestamp := range []int64{-2, -1} {
		request := kmsg.NewPtrListOffsetsRequest()
		request.ReplicaID = -1 // Client thường, không phải broker sao chép.
		listTopic := kmsg.NewListOffsetsRequestTopic()
		listTopic.Topic = topic
		for partition := range ranges {
			listPartition := kmsg.NewListOffsetsRequestTopicPartition()
			listPartition.Partition = partition
			listPartition.Timestamp = timestamp
			listTopic.Partitions = append(listTopic.Partitions, listPartition)
		}
		request.Topics = append(request.Topics, listTopic)
		listed, err := request.RequestWith(ctx, client)
		if err != nil {
			return nil, fmt.Errorf("hỏi offset của %s: %w", topic, err)
		}
		for _, got := range listed.Topics {
			for _, partition := range got.Partitions {
				if err := kerr.ErrorForCode(partition.ErrorCode); err != nil {
					return nil, fmt.Errorf("hỏi offset của %s/%d: %w", topic, partition.Partition, err)
				}
				bounds, ok := ranges[partition.Partition]
				if got.Topic != topic || !ok || partition.Offset < 0 {
					return nil, fmt.Errorf("ListOffsets không xác nhận được mốc của %s/%d", topic, partition.Partition)
				}
				if timestamp == -2 {
					bounds.start = partition.Offset
				} else {
					bounds.end = partition.Offset
				}
				ranges[partition.Partition] = bounds
			}
		}
	}
	for partition, bounds := range ranges {
		if bounds.start < 0 || bounds.end < bounds.start {
			return nil, fmt.Errorf("không xác định được khoảng offset của %s/%d", topic, partition)
		}
	}
	return ranges, nil
}

// decodeBusRecord gắn một bản ghi với Agent rồi giải mã và kiểm envelope
// RawUplinkBatch của nó (06.4 mục 1–2). Bản ghi DLQ của Event normalize mang
// nguyên byte envelope gốc làm value (normcontract), nên giải mã như bản ghi
// nguồn; bản ghi events.norm.dlq mang byte JSON events.norm và đi
// decodeNormDLQRecord.
//
// Tham số:
//   - record: bản ghi đọc từ topic nguồn hoặc DLQ.
//
// Trả envelope hợp lệ; hoặc Agent của bản ghi không đọc được (key, hoặc
// header edr-agent-id của DLQ, là UUID nhưng envelope hỏng, lệch Agent hay
// sai khoảng số); hoặc cả hai rỗng khi không gắn được với Agent nào, ví dụ
// envelope hỏng trên DLQ mà key là toạ độ nguồn.
func decodeBusRecord(record *kgo.Record) (*busEnvelope, uuid.UUID) {
	agent := recordAgent(record)
	if agent == uuid.Nil {
		return nil, uuid.Nil
	}
	if record.Topic == sinkcontract.DLQTopic {
		return decodeNormDLQRecord(record, agent)
	}
	raw := &rawv1.RawUplinkBatch{}
	if err := proto.Unmarshal(record.Value, raw); err != nil {
		return nil, agent
	}
	batch := raw.GetBatch()
	group := canonicalUUID(raw.GetGroupId())
	first, count := batch.GetFirstSeq(), int64(batch.GetCount())
	// Kiểm như Event normalize kiểm envelope (06.4 mục 2): Agent khớp key,
	// nhóm, epoch 16 byte, luồng thuộc topic, khoảng số không tràn, giờ nhận.
	if canonicalUUID(raw.GetAgentId()) != agent || group == uuid.Nil ||
		len(raw.GetQueueEpoch()) != uplinkcontract.QueueEpochBytes ||
		!slices.Contains(topicStreams[record.Topic], batch.GetStream()) ||
		first < 1 || count < 1 || count-1 > math.MaxInt64-first || raw.GetFirstReceivedTimeUnixMs() <= 0 {
		return nil, agent
	}
	env := &busEnvelope{
		agent: agent, group: group, hostname: raw.GetHostname(), received: raw.GetFirstReceivedTimeUnixMs(),
		stream: batch.GetStream(), first: first, last: first + count - 1, batch: batch, raw: raw,
	}
	copy(env.epoch[:], raw.GetQueueEpoch())
	return env, uuid.Nil
}

// recordAgent trả Agent của một bản ghi topic nguồn hay DLQ: Kafka key khi
// key là UUID chuẩn, ngược lại header edr-agent-id mà DLQ chỉ ghi khi đã kiểm
// được Agent (key DLQ khi đó là toạ độ nguồn). uuid.Nil khi không gắn được.
func recordAgent(record *kgo.Record) uuid.UUID {
	agent := canonicalUUID(string(record.Key))
	if agent == uuid.Nil {
		for _, header := range record.Headers {
			if header.Key == normcontract.HeaderAgentID {
				agent = canonicalUUID(string(header.Value))
			}
		}
	}
	return agent
}

// normDLQEvent là phần của một bản ghi events.norm (06.4 mục 2–3) mà lệnh
// phục hồi cần. Event sink chép nguyên byte events.norm sang events.norm.dlq
// (sinkcontract.DLQTopic), nên đây cũng là value của bản ghi DLQ đó. Trường
// sai kiểu làm json.Unmarshal lỗi, tức bản ghi không đọc được.
type normDLQEvent struct {
	// Device.Hostname: tên Máy lúc giữ chỗ, cột hostname của kho; vắng là
	// chưa biết (""), như event-sink.vrl ghi vào kho.
	Device *struct {
		Hostname string `json:"hostname"`
	} `json:"device"`
	// EDR: khoá nguồn và bối cảnh lúc nhận (06.4 mục 2 "Nguồn dữ liệu").
	EDR struct {
		AgentID    string `json:"agent_id"`    // UUID chữ thường, bằng Kafka key.
		GroupID    string `json:"group_id"`    // Nhóm lúc giữ chỗ.
		QueueEpoch string `json:"queue_epoch"` // Hex chữ thường 32 ký tự.
		Stream     string `json:"stream"`      // Tên enum Stream bỏ tiền tố STREAM_, ví dụ TELEMETRY.
		RecordSeq  string `json:"record_seq"`  // Số thập phân chuẩn, từ 1.
		ReceivedAt int64  `json:"received_at"` // Giờ nhận lần đầu, ms UTC.
	} `json:"edr"`
}

// decodeNormDLQRecord giải mã và kiểm một bản ghi events.norm.dlq đã gắn với
// Agent agent (recordAgent), theo cùng quy tắc khoá nguồn event-sink.vrl
// dùng: Agent khớp, nhóm là UUID, epoch hex chữ thường 16 byte, luồng sự
// kiện, record_seq thập phân chuẩn từ 1, giờ nhận dương.
//
// Tham số:
//   - record: bản ghi đọc từ events.norm.dlq.
//   - agent:  Agent của key hoặc header edr-agent-id.
//
// Trả bản ghi một số (first bằng last, không có byte gốc để tính
// fingerprint); hoặc agent khi value không phải sự kiện đọc được, ví dụ JSON
// hỏng hay khoá nguồn sai dạng.
func decodeNormDLQRecord(record *kgo.Record, agent uuid.UUID) (*busEnvelope, uuid.UUID) {
	var event normDLQEvent
	if err := json.Unmarshal(record.Value, &event); err != nil {
		return nil, agent
	}
	edr := event.EDR
	group := canonicalUUID(edr.GroupID)
	epoch, epochErr := hex.DecodeString(edr.QueueEpoch)
	// Tên luồng của events.norm là tên enum Stream bỏ tiền tố (06.4 mục 2);
	// tên lạ cho 0, không thuộc luồng sự kiện nào.
	stream := uplink.Stream(uplink.Stream_value["STREAM_"+edr.Stream])
	seq, seqErr := strconv.ParseInt(edr.RecordSeq, 10, 64)
	// So lại dạng chuẩn: "042" hay "+42" đọc ra 42 nhưng event-sink.vrl coi là
	// sai dạng, nên ở đây cũng không đọc được.
	if canonicalUUID(edr.AgentID) != agent || group == uuid.Nil ||
		epochErr != nil || len(epoch) != uplinkcontract.QueueEpochBytes || hex.EncodeToString(epoch) != edr.QueueEpoch ||
		!slices.Contains(topicStreams[record.Topic], stream) ||
		seqErr != nil || seq < 1 || strconv.FormatInt(seq, 10) != edr.RecordSeq || edr.ReceivedAt <= 0 {
		return nil, agent
	}
	env := &busEnvelope{agent: agent, group: group, received: edr.ReceivedAt, stream: stream, first: seq, last: seq}
	if event.Device != nil {
		env.hostname = event.Device.Hostname
	}
	copy(env.epoch[:], epoch)
	return env, uuid.Nil
}

// canonicalUUID đọc UUID dạng chuẩn chữ thường 36 ký tự như Gateway ghi; dạng
// khác (chữ hoa, không gạch, rỗng) trả uuid.Nil để không gắn nhầm Agent.
func canonicalUUID(s string) uuid.UUID {
	id, err := uuid.Parse(s)
	if err != nil || id.String() != s {
		return uuid.Nil
	}
	return id
}

// fingerprints tính fingerprint từng phần tử của lô theo cách Gateway tính
// lúc giữ chỗ (06.1 "Trình tự ghi lô" bước 1): SHA-256 trên payload_version
// và byte gốc của phần tử.
//
// Trả fingerprint theo thứ tự số; ok false khi payload không tách được đúng
// count phần tử, hoặc bản ghi đến từ events.norm.dlq (không có lô gốc): khi
// đó không có bằng chứng byte cho bản ghi này.
func (e *busEnvelope) fingerprints() ([][]byte, bool) {
	if e.batch == nil {
		return nil, false
	}
	elements, err := uplinkcontract.SplitElements(e.batch.GetPayload())
	if err != nil || int64(len(elements)) != e.last-e.first+1 {
		return nil, false
	}
	return uplinkcontract.Fingerprints(e.batch.GetPayloadVersion(), elements), true
}

// clickhouseRows gửi một truy vấn chỉ đọc tới kho bằng danh tính edr_restore
// và gọi visit cho từng dòng JSONEachRow. Mọi cột của truy vấn phải là chuỗi
// (toString) để kết quả không phụ thuộc thiết lập trích số 64 bit.
//
// Tham số:
//   - ctx:    huỷ thì dừng; hạn riêng clickhouseTimeout.
//   - opts:   địa chỉ, mật khẩu và client HTTP của kho.
//   - sql:    truy vấn cố định, tham số dạng {tên:Kiểu}.
//   - params: giá trị tham số, gửi trong thân multipart như Event Search.
//   - visit:  xử lý một dòng (tên cột → giá trị); lỗi thì dừng.
//
// Trả lỗi khi thiếu cấu hình, kho từ chối (sai mật khẩu, thiếu quyền), trả mã
// khác 200, thân vượt clickhouseMaxBody hoặc dòng không giải mã được.
func clickhouseRows(ctx context.Context, opts RecoveryOptions, sql string, params map[string]string, visit func(map[string]string) error) error {
	if opts.ClickHouseURL == "" {
		return errors.New("thiếu địa chỉ ClickHouse của lệnh phục hồi")
	}
	base, err := url.Parse(opts.ClickHouseURL)
	if err != nil {
		return fmt.Errorf("địa chỉ ClickHouse: %w", err)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("query", sql); err != nil {
		return err
	}
	for name, value := range params {
		if err := form.WriteField("param_"+name, value); err != nil {
			return err
		}
	}
	if err := form.Close(); err != nil {
		return err
	}
	// wait_end_of_query: ClickHouse chỉ trả 200 sau khi chạy xong cả truy
	// vấn, nên lỗi giữa chừng không bị hiểu là kết quả đủ.
	base.RawQuery = url.Values{"wait_end_of_query": {"1"}}.Encode()
	queryCtx, cancel := context.WithTimeout(ctx, clickhouseTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(queryCtx, http.MethodPost, base.String(), &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.SetBasicAuth(eventstorecontract.RestoreUser, opts.ClickHousePassword)
	client := opts.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("gọi ClickHouse: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		// Không in thân lỗi: có thể lặp lại truy vấn hay giá trị tham số.
		return fmt.Errorf("ClickHouse trả HTTP %d (mã %s)", res.StatusCode, res.Header.Get("X-ClickHouse-Exception-Code"))
	}
	reader := &io.LimitedReader{R: res.Body, N: clickhouseMaxBody + 1}
	decoder := json.NewDecoder(reader)
	for {
		row := map[string]string{}
		if err := decoder.Decode(&row); err != nil {
			if errors.Is(err, io.EOF) && reader.N > 0 {
				return nil
			}
			return errors.New("phản hồi ClickHouse lỗi hoặc vượt giới hạn")
		}
		if err := visit(row); err != nil {
			return err
		}
	}
}

// storeEpoch là một (Agent, epoch) đọc được từ kho, khoá map của bản tóm tắt.
type storeEpoch struct {
	agent uuid.UUID  // Agent của bản ghi (key và agent_id trong envelope).
	epoch queueEpoch // Hàng đợi của bản ghi.
}

// epochSeen tóm tắt một epoch trong ba kho cho lệnh lập phạm vi.
type epochSeen struct {
	firstReceived int64                   // Giờ nhận sớm nhất, mili giây; first_seen_at của epoch thêm vào.
	lastReceived  int64                   // Giờ nhận muộn nhất; chọn epoch chưa xác định.
	maxSeq        map[uplink.Stream]int64 // Số lớn nhất của từng luồng; cận trên của khoảng chặn.
}

// storeSummary là những gì lệnh lập phạm vi cần biết về ba kho.
type storeSummary struct {
	epochs       map[storeEpoch]*epochSeen // Mọi epoch đọc được.
	unreadable   map[uuid.UUID]bool        // Agent có bản ghi không đọc được ở ít nhất một kho.
	unattributed int                       // Bản ghi không gắn được với Agent nào.
}

// observe gộp một quan sát (luồng, số lớn nhất, giờ nhận) vào bản tóm tắt.
func (s *storeSummary) observe(key storeEpoch, stream uplink.Stream, maxSeq, firstReceived, lastReceived int64) {
	seen := s.epochs[key]
	if seen == nil {
		seen = &epochSeen{firstReceived: firstReceived, lastReceived: lastReceived, maxSeq: map[uplink.Stream]int64{}}
		s.epochs[key] = seen
	}
	seen.firstReceived = min(seen.firstReceived, firstReceived)
	seen.lastReceived = max(seen.lastReceived, lastReceived)
	seen.maxSeq[stream] = max(seen.maxSeq[stream], maxSeq)
}

// agents trả mọi Agent có trong bản tóm tắt, sắp theo UUID để mọi lần chạy
// ghi theo cùng thứ tự.
func (s *storeSummary) agents() []uuid.UUID {
	set := map[uuid.UUID]bool{}
	for key := range s.epochs {
		set[key.agent] = true
	}
	for agent := range s.unreadable {
		set[agent] = true
	}
	out := make([]uuid.UUID, 0, len(set))
	for agent := range set {
		out = append(out, agent)
	}
	slices.SortFunc(out, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return out
}

// summarizeStoreSQL gom bảng lịch sử theo Agent, epoch và luồng: số lớn nhất
// và hai mốc giờ nhận. Bảng đầu vào events_raw dùng engine Null nên không giữ
// dòng nào để đọc.
const summarizeStoreSQL = `
SELECT toString(agent_id) AS agent, toString(queue_epoch) AS epoch, toString(toUInt8(stream)) AS stream,
       toString(max(record_seq)) AS max_seq,
       toString(toUnixTimestamp64Milli(min(received_at))) AS first_received,
       toString(toUnixTimestamp64Milli(max(received_at))) AS last_received
FROM ` + eventstorecontract.Database + `.` + eventstorecontract.Table + `
GROUP BY agent_id, queue_epoch, stream
FORMAT JSONEachRow`

// summarizeStores đọc ba kho (topic nguồn, DLQ, ClickHouse) thành bản tóm
// tắt cho lệnh lập phạm vi (06.1 Q50 bước 1).
//
// Tham số:
//   - ctx:  huỷ thì dừng.
//   - opts: cấu hình kho.
//
// Trả bản tóm tắt; lỗi khi một kho không đọc được (cả kho, không phải một
// Agent): khi đó không được mở dịch vụ.
func summarizeStores(ctx context.Context, opts RecoveryOptions) (*storeSummary, error) {
	summary := &storeSummary{epochs: map[storeEpoch]*epochSeen{}, unreadable: map[uuid.UUID]bool{}}
	_, err := scanBus(ctx, opts, recoveryTopics, func(_ string, env *busEnvelope, unreadable uuid.UUID) error {
		switch {
		case env != nil:
			summary.observe(storeEpoch{agent: env.agent, epoch: env.epoch}, env.stream, env.last, env.received, env.received)
		case unreadable != uuid.Nil:
			summary.unreadable[unreadable] = true
		default:
			summary.unattributed++
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("không đọc được Redpanda: %w", err)
	}
	err = clickhouseRows(ctx, opts, summarizeStoreSQL, nil, func(row map[string]string) error {
		agent := canonicalUUID(row["agent"])
		epoch, epochErr := hex.DecodeString(row["epoch"])
		stream, streamErr := strconv.Atoi(row["stream"])
		maxSeq, seqErr := strconv.ParseInt(row["max_seq"], 10, 64)
		first, firstErr := strconv.ParseInt(row["first_received"], 10, 64)
		last, lastErr := strconv.ParseInt(row["last_received"], 10, 64)
		switch {
		case agent == uuid.Nil:
			summary.unattributed++
		case errors.Join(epochErr, streamErr, seqErr, firstErr, lastErr) != nil || len(epoch) != uplinkcontract.QueueEpochBytes ||
			!slices.Contains(eventStreams, uplink.Stream(stream)) || maxSeq < 1: // #nosec G115 -- đã kiểm thuộc eventStreams
			summary.unreadable[agent] = true
		default:
			key := storeEpoch{agent: agent}
			copy(key.epoch[:], epoch)
			summary.observe(key, uplink.Stream(stream), maxSeq, first, last) // #nosec G115 -- 1..3
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("không đọc được ClickHouse: %w", err)
	}
	return summary, nil
}
