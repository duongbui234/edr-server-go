package integration

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
)

// Ca nghiệm thu ticket 06: bản ghi 43 thiếu kết quả đăng nhập. 42 và 44 lên
// events.norm với đúng ID; 43 không bị tính là lần đăng nhập thất bại mà vào
// events.raw.dlq với nguyên byte envelope đọc từ agent.events.raw, toạ độ
// nguồn, index 1, số 43, phiên bản, mã lỗi, giờ phát hiện và thông tin dựng
// lại ID, nhóm, tên Máy, giờ nhận (06.4 mục 3; quyết định 20/12/2026). Byte
// phần tử 43 cắt được từ envelope theo index gốc, đúng byte Agent gửi. Nội
// dung bản ghi không xuất hiện trong log của Event normalize.
func TestEventNormalizeSendsRecord43ToDLQWithOriginalEnvelope(t *testing.T) {
	t.Parallel()
	normalize := requireEventNormalize(t)
	agentID := uuid.NewString()
	// Dấu riêng của test trong tài khoản của 43, để tìm nội dung bản ghi
	// trong log mà không trùng với test khác.
	marker := "dlq-marker-" + strings.ReplaceAll(agentID, "-", "")
	items, err := agentsim.KT05Records(kt05Seed)
	require.NoError(t, err)
	var broken uplink.TelemetryItemV1
	require.NoError(t, proto.Unmarshal(items[1], &broken))
	broken.GetAuthentication().Outcome = uplink.AuthenticationV1_OUTCOME_UNSPECIFIED
	broken.GetAuthentication().Account = marker
	items[1], err = proto.MarshalOptions{Deterministic: true}.Marshal(&broken)
	require.NoError(t, err)
	epoch, err := hex.DecodeString(goldenEpoch)
	require.NoError(t, err)
	group := uuid.NewString()
	receivedAt := time.Date(2026, time.December, 1, 8, 30, 0, 0, time.UTC).UnixMilli()
	envelope := rawEnvelope(agentID, group, "KT-05", epoch, receivedAt, 42, items)
	envelopeBytes, err := proto.Marshal(envelope)
	require.NoError(t, err)

	normFrom, dlqFrom := normTopicEnd(t), dlqTopicEnd(t)
	before := time.Now().UnixMilli()
	rawOffsets := produceRawRecords(t, &kgo.Record{Topic: rawcontract.Topic, Key: []byte(agentID), Value: envelopeBytes})
	events := normalizedEvents(t, agentID, normFrom, rawOffsets[0]+1)
	after := time.Now().UnixMilli()
	dead := deadLetters(t, agentID, dlqFrom)

	require.Len(t, events, 2, "chỉ 42 và 44 lên events.norm: 43 không thành lần đăng nhập thất bại")
	for i, seq := range []int64{42, 44} {
		require.Equal(t, strconv.FormatInt(seq, 10), events[i].body.EDR.RecordSeq)
		require.Equal(t, eventIDFor(agentID, goldenEpoch, 1, seq), events[i].body.EDR.EventID, "ID của %d", seq)
	}
	require.Len(t, dead, 1, "đúng một bản ghi DLQ cho 43")
	record := dead[0]
	require.Equal(t, agentID, string(record.Key), "envelope đã xác thực định danh: key DLQ là agent_id (06.4 mục 3)")
	require.Equal(t, envelopeBytes, record.Value, "giá trị bản ghi DLQ là nguyên byte envelope đọc từ Kafka")
	headers := recordHeaders(t, record)
	detectedAt, err := strconv.ParseInt(headers[normcontract.HeaderDetectedAt], 10, 64)
	require.NoError(t, err, "giờ phát hiện là mili giây thập phân")
	require.GreaterOrEqual(t, detectedAt, before-maxTestClockSkew.Milliseconds(), "giờ phát hiện không trước lúc ghi nguồn")
	require.LessOrEqual(t, detectedAt, after+maxTestClockSkew.Milliseconds(), "giờ phát hiện không sau lúc Event normalize commit")
	delete(headers, normcontract.HeaderDetectedAt)
	require.Equal(t, map[string]string{
		normcontract.HeaderDLQVersion:      normcontract.DLQVersion,
		normcontract.HeaderErrorCode:       "AUTH_STATUS_UNSUPPORTED",
		normcontract.HeaderSourceTopic:     rawcontract.Topic,
		normcontract.HeaderSourcePartition: "0",
		normcontract.HeaderSourceOffset:    strconv.FormatInt(rawOffsets[0], 10),
		normcontract.HeaderAgentID:         agentID,
		normcontract.HeaderGroupID:         group,
		normcontract.HeaderHostname:        "KT-05",
		normcontract.HeaderReceivedAt:      strconv.FormatInt(receivedAt, 10),
		normcontract.HeaderQueueEpoch:      goldenEpoch,
		normcontract.HeaderStream:          "STREAM_TELEMETRY",
		normcontract.HeaderFirstSeq:        "42",
		normcontract.HeaderCount:           "3",
		normcontract.HeaderPayloadVersion:  "1",
		normcontract.HeaderItemIndex:       "1",
		normcontract.HeaderRecordSeq:       "43",
		normcontract.HeaderEventID:         eventIDFor(agentID, goldenEpoch, 1, 43),
	}, headers)
	require.Equal(t, items[1], elementAt(t, record.Value, 1),
		"cắt phần tử index 1 từ envelope trong DLQ ra đúng byte Agent gửi, không mã hoá lại")

	logs := containerLogs(t, normalize.container)
	require.NotContains(t, logs, marker, "Event normalize không ghi nội dung bản ghi vào log")
}

// 06.4 mục 6: bản ghi trên agent.events.raw không giải mã được thành envelope
// vào DLQ với nguyên byte và key "<topic>:<partition>:<offset>" của bản ghi
// nguồn; không có header định danh hay số nào, dù key Kafka nguồn mang một
// agent_id (không gán Agent, không tạo ID giả). Lab có một partition nên ca
// partition 2, offset 101 nằm ở unit test của Vector; ở đây là toạ độ thật
// broker cấp.
func TestEventNormalizeKeepsBrokenEnvelopeBytesInDLQ(t *testing.T) {
	t.Parallel()
	requireEventNormalize(t)
	claimed := uuid.NewString()
	garbage := []byte{0xff, 0xff, 0xff, 0xff, 0x00, 0x01}

	dlqFrom := dlqTopicEnd(t)
	offsets := produceRawRecords(t, &kgo.Record{Topic: rawcontract.Topic, Key: []byte(claimed), Value: garbage})
	waitNormalizeProcessed(t, offsets[0]+1)
	key := fmt.Sprintf("%s:0:%d", rawcontract.Topic, offsets[0])
	dead := deadLetters(t, key, dlqFrom)

	require.Len(t, dead, 1, "một bản ghi DLQ với key là toạ độ nguồn")
	require.Equal(t, garbage, dead[0].Value, "giữ nguyên byte bản ghi nguồn")
	headers := recordHeaders(t, dead[0])
	delete(headers, normcontract.HeaderDetectedAt)
	require.Equal(t, map[string]string{
		normcontract.HeaderDLQVersion:      normcontract.DLQVersion,
		normcontract.HeaderErrorCode:       "INVALID_RAW_ENVELOPE",
		normcontract.HeaderSourceTopic:     rawcontract.Topic,
		normcontract.HeaderSourcePartition: "0",
		normcontract.HeaderSourceOffset:    strconv.FormatInt(offsets[0], 10),
	}, headers, "chỉ toạ độ và mã lỗi, không Agent, nhóm hay số")
	require.Empty(t, deadLetters(t, claimed, dlqFrom), "key Kafka nguồn không thành key DLQ")
}

// LLD 9.1 mục 5.2: bộ đếm DLQ theo mã lỗi có mặt với mọi mã của tập cố định
// ngay từ khi khởi động (giá trị 0 với mã chưa gặp), nhãn chỉ có mã lỗi và
// topic nguồn, và tăng đúng mã của bản ghi vừa vào DLQ. Các test khác chạy
// song song chỉ làm bộ đếm tăng, nên test so mức tăng tối thiểu.
func TestEventNormalizeCountsDLQRecordsByErrorCode(t *testing.T) {
	t.Parallel()
	normalize := requireEventNormalize(t)
	agentID := uuid.NewString()
	before := dlqCounters(t, normalize)
	// INVALID_SCAN_EVENT chỉ sinh ở nguồn agent.scan.
	require.ElementsMatch(t, slices.DeleteFunc(slices.Clone(normcontract.ErrorCodes), func(code string) bool {
		return code == "INVALID_SCAN_EVENT"
	}), mapKeys(before),
		"mọi mã lỗi của tập cố định có chuỗi riêng, không nhãn nào khác")

	epoch, err := hex.DecodeString(goldenEpoch)
	require.NoError(t, err)
	missingTime := &uplink.TelemetryItemV1{Body: &uplink.TelemetryItemV1_Authentication{
		Authentication: &uplink.AuthenticationV1{
			Operation: uplink.AuthenticationV1_OPERATION_LOGON,
			Outcome:   uplink.AuthenticationV1_OUTCOME_FAILURE,
			Account:   "KT05\\guest",
		},
	}}
	item, err := proto.Marshal(missingTime)
	require.NoError(t, err)
	envelope := rawEnvelope(agentID, uuid.NewString(), "KT-05", epoch, time.Now().UnixMilli(), 1, [][]byte{item, item})
	end := produceRawEnvelopes(t, envelope)
	waitNormalizeProcessed(t, end)

	require.Eventually(t, func() bool {
		after := dlqCounters(t, normalize)
		return after["MISSING_EVENT_TIME"] >= before["MISSING_EVENT_TIME"]+2
	}, 30*time.Second, 500*time.Millisecond, "hai phần tử thiếu giờ phát sinh tăng bộ đếm MISSING_EVENT_TIME hai lần")
}

// maxTestClockSkew là dung sai giữa đồng hồ của tiến trình test và đồng hồ
// trong container Event normalize khi so giờ phát hiện (CODING_STANDARDS
// "Dung sai lệch đồng hồ"). Hai bên cùng máy Docker nên một giây là rộng.
const maxTestClockSkew = time.Second

// produceRawRecords ghi các bản ghi lên agent.events.raw theo thứ tự với
// acks=all, như Agent Gateway; bản ghi có thể không phải envelope hợp lệ.
//
// Tham số:
//   - t:       test đang chạy; lỗi ghi làm test dừng.
//   - records: bản ghi cần ghi (Topic phải là agent.events.raw).
//
// Trả offset broker cấp cho từng bản ghi, cùng thứ tự.
func produceRawRecords(t *testing.T, records ...*kgo.Record) []int64 {
	t.Helper()
	return produceTo(t, eventBrokers, records...)
}

// produceTo là produceRawRecords với broker chọn được (test có broker riêng).
func produceTo(t *testing.T, brokers []string, records ...*kgo.Record) []int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.RequiredAcks(kgo.AllISRAcks()))
	require.NoError(t, err)
	defer client.Close()
	offsets := make([]int64, 0, len(records))
	for _, record := range records {
		// Ghi từng bản để giữ đúng thứ tự offset.
		produced, err := client.ProduceSync(ctx, record).First()
		require.NoError(t, err)
		offsets = append(offsets, produced.Offset)
	}
	return offsets
}

// waitNormalizeProcessed chờ consumer group của Event normalize trên broker
// dùng chung commit tới rawEnd, nghĩa là mọi phần của các bản ghi trước rawEnd
// đã tới events.norm hoặc events.raw.dlq.
func waitNormalizeProcessed(t *testing.T, rawEnd int64) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	client, err := kgo.NewClient(kgo.SeedBrokers(eventBrokers...))
	require.NoError(t, err)
	defer client.Close()
	waitNormalizeCommitted(t, ctx, client, rawEnd)
}

// dlqTopicEnd trả offset kế tiếp sẽ được ghi trên events.raw.dlq của broker
// dùng chung, để test chỉ đọc phần mình tạo ra.
func dlqTopicEnd(t *testing.T) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	client, err := kgo.NewClient(kgo.SeedBrokers(eventBrokers...))
	require.NoError(t, err)
	defer client.Close()
	return topicEnd(t, ctx, client, normcontract.DLQTopic)
}

// deadLetters đọc mọi bản ghi key key trên events.raw.dlq của broker dùng
// chung, từ offset from tới cuối topic lúc gọi. Gọi sau khi Event normalize
// đã commit qua bản ghi nguồn: Event normalize chỉ commit khi broker đã ghi
// bản ghi DLQ, nên đọc lúc đó thấy đủ.
//
// Tham số:
//   - t:    test đang chạy.
//   - key:  Kafka key cần lọc (agent_id hoặc toạ độ nguồn).
//   - from: offset events.raw.dlq lấy trước khi ghi đầu vào.
//
// Trả các bản ghi theo thứ tự offset.
func deadLetters(t *testing.T, key string, from int64) []*kgo.Record {
	t.Helper()
	return readTopic(t, eventBrokers, normcontract.DLQTopic, key, from)
}

// readTopic đọc thẳng partition 0 của topic (không vào consumer group: test
// chỉ quan sát) từ offset from tới cuối topic lúc gọi, giữ bản ghi có key
// bằng key.
//
// Tham số:
//   - t:       test đang chạy; lỗi đọc làm test dừng.
//   - brokers: broker cần đọc.
//   - name:    tên topic một partition.
//   - key:     Kafka key cần lọc.
//   - from:    offset bắt đầu.
//
// Trả các bản ghi theo thứ tự offset.
func readTopic(t *testing.T, brokers []string, name, key string, from int64) []*kgo.Record {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{name: {0: kgo.NewOffset().At(from)}}),
	)
	require.NoError(t, err)
	defer client.Close()
	end := topicEnd(t, ctx, client, name)
	var out []*kgo.Record
	for next := from; next < end; {
		fetches := client.PollFetches(ctx)
		if err := ctx.Err(); err != nil {
			t.Fatalf("đọc %s tới offset %d: dừng ở %d: %v", name, end, next, err)
		}
		fetches.EachError(func(topic string, partition int32, err error) {
			t.Fatalf("đọc %s/%d: %v", topic, partition, err)
		})
		fetches.EachRecord(func(r *kgo.Record) {
			next = r.Offset + 1
			if r.Offset < end && string(r.Key) == key {
				out = append(out, r)
			}
		})
	}
	return out
}

// recordHeaders chuyển header Kafka của bản ghi DLQ thành map; test dừng khi
// một tên header lặp lại (định dạng DLQ mỗi tên một lần).
func recordHeaders(t *testing.T, record *kgo.Record) map[string]string {
	t.Helper()
	out := make(map[string]string, len(record.Headers))
	for _, header := range record.Headers {
		_, dup := out[header.Key]
		require.False(t, dup, "header %s lặp lại", header.Key)
		out[header.Key] = string(header.Value)
	}
	return out
}

// elementAt cắt byte gốc của phần tử thứ index trong payload của envelope,
// như công cụ DLQ (ticket 07) làm khi xem và phát lại: payload
// TelemetryBatchV1 là chuỗi trường 1 (events) dạng length-delimited, mỗi
// trường là nguyên byte TelemetryItemV1 Agent gửi (uplinkcontract.JoinElements).
// Đọc thẳng dạng wire nên byte không bị mã hoá lại.
//
// Tham số:
//   - t:        test đang chạy.
//   - envelope: byte RawUplinkBatch trong DLQ.
//   - index:    index gốc của phần tử (header edr-item-index).
//
// Trả byte phần tử; test dừng khi envelope hay payload sai dạng.
func elementAt(t *testing.T, envelope []byte, index int) []byte {
	t.Helper()
	var raw rawv1.RawUplinkBatch
	require.NoError(t, proto.Unmarshal(envelope, &raw))
	payload := raw.GetBatch().GetPayload()
	for i := 0; len(payload) > 0; i++ {
		number, wireType, n := protowire.ConsumeTag(payload)
		require.GreaterOrEqual(t, n, 0, "tag của phần tử %d", i)
		payload = payload[n:]
		require.Equal(t, protowire.Number(1), number, "payload chỉ có trường events")
		require.Equal(t, protowire.BytesType, wireType)
		value, m := protowire.ConsumeBytes(payload)
		require.GreaterOrEqual(t, m, 0, "độ dài của phần tử %d", i)
		payload = payload[m:]
		if i == index {
			return value
		}
	}
	t.Fatalf("payload không có phần tử index %d", index)
	return nil
}

// containerLogs đọc toàn bộ log (stdout và stderr) của container tới lúc gọi.
func containerLogs(t *testing.T, container testcontainers.Container) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	reader, err := container.Logs(ctx)
	require.NoError(t, err)
	defer func() { _ = reader.Close() }()
	logs, err := io.ReadAll(reader)
	require.NoError(t, err)
	return string(logs)
}

// dlqCounters đọc số đo của Event normalize và trả giá trị bộ đếm
// edr_event_normalize_dlq_records_total của topic agent.events.raw theo mã
// lỗi. Test dừng khi bộ đếm có nhãn khác error_code và source_topic.
func dlqCounters(t *testing.T, normalize *eventNormalizeInstance) map[string]float64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, normalize.metricsURL, nil)
	require.NoError(t, err)
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	require.Equal(t, http.StatusOK, response.StatusCode)
	parser := expfmt.NewTextParser(model.UTF8Validation)
	families, err := parser.TextToMetricFamilies(response.Body)
	require.NoError(t, err)
	family, ok := families[normcontract.DLQRecordsMetric]
	require.True(t, ok, "Event normalize mở bộ đếm %s", normcontract.DLQRecordsMetric)
	out := map[string]float64{}
	for _, metric := range family.GetMetric() {
		labels := map[string]string{}
		for _, label := range metric.GetLabel() {
			labels[label.GetName()] = label.GetValue()
		}
		require.ElementsMatch(t, []string{"error_code", "source_topic"}, mapKeys(labels), "chỉ hai nhãn có giới hạn")
		if labels["source_topic"] == rawcontract.Topic {
			out[labels["error_code"]] = metric.GetCounter().GetValue()
		}
	}
	return out
}

// mapKeys trả các khoá của m (thứ tự bất kỳ).
func mapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	return keys
}

// TestEventNormalizeRecoversRecordRejectedByDLQ kiểm Q15 qua một ánh xạ
// sai và DLQ bị bóp kích thước sau startup. Phục hồi dùng đúng offset từ log.
func TestEventNormalizeRecoversRecordRejectedByDLQ(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
	defer cancel()
	lab := startSinkLab(t, eventStoreOptions{})
	prepareRejectionOffsets(t, ctx, lab.brokers, normcontract.ConsumerGroup, rawcontract.Topic)
	normalize := startBrokenMappingNormalize(t, ctx, lab.bus)
	client, err := kgo.NewClient(kgo.SeedBrokers(lab.brokers...))
	require.NoError(t, err)
	defer client.Close()

	agentID, group := uuid.NewString(), uuid.NewString()
	epoch, err := hex.DecodeString(goldenEpoch)
	require.NoError(t, err)
	receivedAt := time.Now().UnixMilli()
	items := telemetryItems(t, 100, 102)
	for i, item := range items {
		var event uplink.TelemetryItemV1
		require.NoError(t, proto.Unmarshal(item, &event))
		if i != 1 {
			event.GetAuthentication().Outcome = uplink.AuthenticationV1_OUTCOME_SUCCESS
		}
		value, err := proto.Marshal(&event)
		require.NoError(t, err)
		items[i] = value
	}
	for i, item := range items {
		if i == 1 {
			// Thu hẹp sau khi startup để thử lỗi đang chạy, không bỏ preflight.
			require.NoError(t, execBroker(ctx, lab.bus.broker, "rpk", "topic", "alter-config", "-X",
				"brokers="+lab.bus.internalAddr, normcontract.DLQTopic, "--set", "max.message.bytes=64"))
		}
		seq := int64(100 + i)
		value, err := proto.Marshal(rawEnvelope(agentID, group, recoveryPayloadMarker, epoch, receivedAt, seq, [][]byte{item}))
		require.NoError(t, err)
		require.Equal(t, []int64{seq}, produceTo(t, lab.brokers,
			&kgo.Record{Topic: rawcontract.Topic, Key: []byte(agentID), Value: value}))
	}
	coordinate := rejectionCoordinate(t, normalize.container, rawcontract.Topic)
	requireDeliveryRejectionMetric(t, normalize.metricsURL, "raw_batches")
	waitNormalizeCommitted(t, ctx, client, 103)
	lab.store.waitPhysicalRows(t, agentID, 2, 60*time.Second)
	require.Zero(t, topicEnd(t, ctx, client, normcontract.DLQTopic))
	require.NoError(t, testcontainers.TerminateContainer(normalize.container))

	require.NoError(t, execBroker(ctx, lab.bus.broker, "rpk", "topic", "alter-config", "-X",
		"brokers="+lab.bus.internalAddr, normcontract.DLQTopic, "--set", "max.message.bytes=2097152"))
	rewindFromAlert(t, ctx, lab.brokers, normcontract.ConsumerGroup, coordinate)
	fixed, err := startEventNormalize(ctx, lab.bus)
	require.NoError(t, err)
	t.Cleanup(func() { _ = testcontainers.TerminateContainer(fixed.container) })
	waitNormalizeCommitted(t, ctx, client, 103)
	waitSinkCommitted(t, lab.brokers, 4)
	requireRecoveredEventIDs(t, lab.store, agentID)
}

// 06.4 mục 3: thiếu toạ độ nguồn thì Event normalize dừng partition trước khi
// xác nhận offset, không ghi DLQ với key đoán. Test chạy Event normalize riêng
// với cấu hình đóng gói trong image, chỉ đổi một dòng: source Kafka không còn
// đặt trường offset (lỗi cấu hình). Bản ghi hợp lệ sau đó vẫn được chuẩn hoá,
// nhưng offset commit không lần nào vượt bản ghi lỗi và DLQ không có bản ghi.
func TestEventNormalizeHaltsPartitionWhenSourceCoordinatesMissing(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
	defer cancel()
	bus, stopBus, err := startEventBrokerWith(ctx, normcontract.DLQMaxMessageBytes)
	require.NoError(t, err)
	t.Cleanup(stopBus)
	shipped, err := os.ReadFile(filepath.Join("..", "..", "deploy", "vector", "event-normalize.yaml"))
	require.NoError(t, err)
	const offsetLine = "    offset_key: offset\n"
	require.Contains(t, string(shipped), "    topics: [agent.events.raw]")
	require.Contains(t, string(shipped), offsetLine)
	// Mục raw_batches đứng trước scan_batches. Chỉ làm lệch trường của
	// source sự kiện thô mà test này nạp bản ghi.
	broken := strings.Replace(string(shipped), offsetLine, "    offset_key: kafka_offset_moved\n", 1)
	normalize, err := startEventNormalizeWithConfig(ctx, bus, broken)
	require.NoError(t, err)
	t.Cleanup(func() { _ = testcontainers.TerminateContainer(normalize.container) })
	brokers := []string{bus.addr}

	agentID := uuid.NewString()
	epoch := make([]byte, 16)
	copy(epoch, agentID)
	items := telemetryItems(t, 1, 2)
	group, receivedAt := uuid.NewString(), time.Now().UnixMilli()
	first, err := proto.Marshal(rawEnvelope(agentID, group, "KT-05", epoch, receivedAt, 1, items[:1]))
	require.NoError(t, err)
	last, err := proto.Marshal(rawEnvelope(agentID, group, "KT-05", epoch, receivedAt, 2, items[1:]))
	require.NoError(t, err)
	offsets := produceTo(t, brokers,
		&kgo.Record{Topic: rawcontract.Topic, Key: []byte(agentID), Value: first},
		&kgo.Record{Topic: rawcontract.Topic, Key: []byte(agentID), Value: []byte{0xff, 0xff}},
		&kgo.Record{Topic: rawcontract.Topic, Key: []byte(agentID), Value: last},
	)
	halted := offsets[1]

	require.Eventually(t, func() bool {
		return len(readTopic(t, brokers, normcontract.Topic, agentID, 0)) == 2
	}, 60*time.Second, 500*time.Millisecond, "hai bản ghi hợp lệ vẫn lên events.norm")
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	require.NoError(t, err)
	defer client.Close()
	// Hai chu kỳ commit 5 giây của Vector: offset không lần nào vượt bản ghi
	// lỗi (commit tới đúng offset của nó là đã xác nhận bản ghi trước).
	for deadline := time.Now().Add(12 * time.Second); time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		committed := normalizeCommitted(t, ctx, client)
		require.LessOrEqual(t, committed, halted, "offset commit %d vượt bản ghi thiếu toạ độ ở offset %d", committed, halted)
	}
	dlqEnd := topicEnd(t, ctx, client, normcontract.DLQTopic)
	require.Zero(t, dlqEnd, "không ghi DLQ khi không dựng được key và toạ độ")
}
