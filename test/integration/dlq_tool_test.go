package integration

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"google.golang.org/protobuf/proto"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/dlq"
)

// Ca nghiệm thu chính của ticket 07 (kế hoạch Phase 2 mục 4 "DLQ"; 06.4 mục 3
// và 6; LLD 9.1 mục 3.1). Event normalize chạy một ánh xạ lỗi (quên kết quả
// FAILURE), nên ba lần đăng nhập thất bại 42–44 của fixture vàng vào DLQ.
// Thời hạn lưu của agent.events.raw được rút ngắn cho tới khi bản gốc hết
// hạn. Người vận hành thống kê, xem bản ghi 43 theo toạ độ, chạy thử (không
// tạo gì trên bus, không ghi kiểm toán), sửa ánh xạ (chạy lại Event
// normalize bằng cấu hình đóng gói) rồi phát lại phạm vi 0–2 của DLQ. Ba sự
// kiện lên events.norm với đúng ID fixture, nhóm, tên Máy và giờ nhận gốc;
// kiểm toán ghi người thực hiện, phạm vi và kết quả; bản ghi DLQ còn nguyên.
func TestDLQToolReplaysAfterMappingFixWhenSourceExpired(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
	defer cancel()
	bus, stopBus, err := startEventBroker(ctx)
	require.NoError(t, err)
	t.Cleanup(stopBus)
	brokers := []string{bus.addr}
	// Cho phép đoạn log ngắn và dọn thường xuyên, để thời hạn lưu rút ngắn
	// có hiệu lực trong vài giây thay vì 10 phút mặc định của Redpanda.
	require.NoError(t, execBroker(ctx, bus.broker, "rpk", "cluster", "config", "set", "-X", "admin.hosts=127.0.0.1:9644",
		"log_segment_ms_min=1000", "log_compaction_interval_ms=500"))

	broken := startBrokenMappingNormalize(t, ctx, bus)
	items, err := agentsim.KT05Records(kt05Seed)
	require.NoError(t, err)
	epoch, err := hex.DecodeString(goldenEpoch)
	require.NoError(t, err)
	group := uuid.NewString()
	receivedAt := time.Date(2026, time.December, 1, 8, 30, 0, 0, time.UTC).UnixMilli()
	value, err := proto.Marshal(rawEnvelope(goldenAgentID, group, "KT-05", epoch, receivedAt, 42, items))
	require.NoError(t, err)
	rawOffset := produceTo(t, brokers, &kgo.Record{Topic: rawcontract.Topic, Key: []byte(goldenAgentID), Value: value})[0]
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	require.NoError(t, err)
	defer client.Close()
	waitNormalizeCommitted(t, ctx, client, rawOffset+1)
	require.NoError(t, testcontainers.TerminateContainer(broken.container))
	require.Equal(t, int64(3), topicEnd(t, ctx, client, normcontract.DLQTopic), "ánh xạ lỗi: 42–44 vào DLQ ở offset 0–2")
	require.Zero(t, topicEnd(t, ctx, client, normcontract.Topic), "ánh xạ lỗi: chưa sự kiện nào lên events.norm")
	expireRawTopic(t, ctx, client, rawOffset+1)

	actor := "cli:test-" + uuid.NewString()
	tool := dlqOptions(brokers, dlqRuntimeURL, actor)

	stats := runDLQ(t, ctx, tool, "stats")
	require.Contains(t, stats, "source_topic=agent.events.raw error_code=AUTH_STATUS_UNSUPPORTED records=3 first=events.raw.dlq:0:0 last=events.raw.dlq:0:2\n")

	shown := runDLQ(t, ctx, tool, "show", "--partition", "0", "--offset", "1")
	require.Contains(t, shown, "edr-record-seq=43\n")
	require.Contains(t, shown, "edr-event-id="+goldenEventIDs[43]+"\n")
	require.Contains(t, shown, "edr-group-id="+group+"\n")
	require.Contains(t, shown, "element_base64="+base64.StdEncoding.EncodeToString(items[1])+"\n",
		"xem theo toạ độ cắt đúng byte phần tử 43 từ envelope trong DLQ")
	bySource := runDLQ(t, ctx, tool, "show", "--source", fmt.Sprintf("%s:0:%d", rawcontract.Topic, rawOffset))
	require.Equal(t, 3, strings.Count(bySource, "dlq=events.raw.dlq:0:"), "ba bản ghi DLQ cùng toạ độ nguồn, khác index")

	rawEnd := topicEnd(t, ctx, client, rawcontract.Topic)
	planned := runDLQ(t, ctx, tool, "replay", "--partition", "0", "--from", "0", "--to", "2", "--dry-run")
	for seq := int64(42); seq <= 44; seq++ {
		require.Contains(t, planned, fmt.Sprintf("record_seq=%d event_id=%s", seq, goldenEventIDs[seq]))
	}
	require.Equal(t, rawEnd, topicEnd(t, ctx, client, rawcontract.Topic), "chạy thử không ghi gì lên topic nguồn")
	require.Empty(t, auditRowsBy(t, actor), "chạy thử không ghi kiểm toán phát lại")

	fixed, err := startEventNormalize(ctx, bus)
	require.NoError(t, err)
	t.Cleanup(func() { _ = testcontainers.TerminateContainer(fixed.container) })
	replayed := runDLQ(t, ctx, tool, "replay", "--partition", "0", "--from", "0", "--to", "2")
	requestID := regexp.MustCompile(`request_id=([0-9a-f-]{36})`).FindStringSubmatch(replayed)
	require.NotNil(t, requestID, "kết quả phát lại in request_id để đối chiếu kiểm toán:\n%s", replayed)
	require.Contains(t, replayed, "replayed=3 skipped=0 failed=0")

	waitNormalizeCommitted(t, ctx, client, topicEnd(t, ctx, client, rawcontract.Topic))
	events := readNormalized(t, brokers, goldenAgentID)
	require.Len(t, events, 3, "ba sự kiện sau khi phát lại")
	for i, seq := range []int64{42, 43, 44} {
		require.Equal(t, expectedKT05Event(t, items[i], seq, goldenEventIDs[seq], group, "KT-05", goldenEpoch, receivedAt), events[i],
			"bản ghi %d giữ ID, nhóm, tên Máy và giờ nhận gốc", seq)
	}

	rows := auditRowsBy(t, actor)
	require.Equal(t, []auditRow{
		{action: "dlq.replay.start", objectType: "dlq_range", objectID: "events.raw.dlq:0:0-2", outcome: "success"},
		{action: "dlq.replay.record", objectType: "dlq_record", objectID: "events.raw.dlq:0:0", outcome: "success"},
		{action: "dlq.replay.record", objectType: "dlq_record", objectID: "events.raw.dlq:0:1", outcome: "success"},
		{action: "dlq.replay.record", objectType: "dlq_record", objectID: "events.raw.dlq:0:2", outcome: "success"},
		{action: "dlq.replay.finish", objectType: "dlq_range", objectID: "events.raw.dlq:0:0-2", outcome: "success"},
	}, withoutRequestID(t, rows, requestID[1]), "kiểm toán: người thực hiện, phạm vi, kết quả")

	require.Equal(t, int64(3), topicEnd(t, ctx, client, normcontract.DLQTopic), "ánh xạ đã sửa: không bản ghi DLQ mới")
	require.Len(t, readTopic(t, brokers, normcontract.DLQTopic, goldenAgentID, 0), 3,
		"bản ghi DLQ giữ tới hạn lưu kể cả khi đã phát lại thành công")
}

// Phát lại một bản ghi mà ánh xạ vẫn chưa sửa: Event normalize đưa nó vào DLQ
// thêm đúng một lần (cùng ID, nhóm, tên Máy, giờ nhận; nguồn là bản ghi phát
// lại), rồi dừng ở đó. Công cụ không tự phát lại bản ghi DLQ mới, nên không
// thành vòng lặp. Bản ghi phát lại trên topic nguồn mang toạ độ DLQ gốc và
// request_id của lần phát lại để đối chiếu với kiểm toán.
func TestDLQToolReplayOfStillFailingRecordDoesNotLoop(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	requireEventNormalize(t)
	agentID, group := uuid.NewString(), uuid.NewString()
	original := failedRecordInDLQ(t, agentID, group)

	tool := dlqOptions(eventBrokers, dlqRuntimeURL, "cli:test-"+uuid.NewString())
	output := runDLQ(t, ctx, tool, "replay", "--partition", "0",
		"--from", strconv.FormatInt(original.Offset, 10), "--to", strconv.FormatInt(original.Offset, 10))
	require.Contains(t, output, "replayed=1 skipped=0 failed=0")
	destination := regexp.MustCompile(`to=agent\.events\.raw:0:(\d+)`).FindStringSubmatch(output)
	require.NotNil(t, destination, "kết quả in toạ độ bản ghi vừa ghi:\n%s", output)
	replayedOffset, err := strconv.ParseInt(destination[1], 10, 64)
	require.NoError(t, err)
	waitNormalizeProcessed(t, replayedOffset+1)

	dead := deadLetters(t, agentID, original.Offset)
	require.Len(t, dead, 2, "bản ghi phát lại vẫn lỗi vào DLQ đúng một lần nữa")
	again := recordHeaders(t, dead[1])
	first := recordHeaders(t, dead[0])
	for _, name := range []string{normcontract.HeaderEventID, normcontract.HeaderRecordSeq, normcontract.HeaderGroupID,
		normcontract.HeaderHostname, normcontract.HeaderReceivedAt, normcontract.HeaderErrorCode} {
		require.Equal(t, first[name], again[name], "header %s giữ nguyên qua phát lại", name)
	}
	require.Equal(t, strconv.FormatInt(replayedOffset, 10), again[normcontract.HeaderSourceOffset])

	replayedRecord := readTopicAt(t, eventBrokers, rawcontract.Topic, replayedOffset)
	headers := recordHeaders(t, replayedRecord)
	require.Equal(t, fmt.Sprintf("%s:0:%d", normcontract.DLQTopic, original.Offset), headers[rawcontract.HeaderReplayOf])
	require.Regexp(t, `^[0-9a-f-]{36}$`, headers[rawcontract.HeaderReplayRequestID])

	// Không ai phát lại tiếp: sau khi Event normalize xử lý hết topic nguồn,
	// DLQ của Agent này vẫn chỉ có hai bản ghi.
	waitNormalizeProcessed(t, rawTopicEndNow(t))
	require.Len(t, deadLetters(t, agentID, original.Offset), 2, "không có vòng tự phát lại")
}

// Kiểm toán là điều kiện trước khi phát lại: không ghi được bằng chứng bắt
// đầu (database kiểm toán không nhận kết nối) thì công cụ báo lỗi và không ghi
// bản ghi nào lên topic nguồn.
func TestDLQToolWritesNothingWhenAuditFails(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	requireEventNormalize(t)
	agentID := uuid.NewString()
	record := failedRecordInDLQ(t, agentID, uuid.NewString())
	wrongPassword := strings.Replace(dlqRuntimeURL, ":test-only-password@", ":wrong-password@", 1)
	require.NotEqual(t, dlqRuntimeURL, wrongPassword)
	rawBefore := rawEnvelopes(t, agentID)

	var stdout bytes.Buffer
	offset := strconv.FormatInt(record.Offset, 10)
	err := dlq.Command(ctx, dlqOptions(eventBrokers, wrongPassword, "cli:test-"+uuid.NewString()), []string{
		"replay", "--partition", "0", "--from", offset, "--to", offset,
	}, &stdout)

	require.ErrorContains(t, err, "database kiểm toán", "không ghi được kiểm toán thì phát lại thất bại")
	require.Len(t, rawEnvelopes(t, agentID), len(rawBefore), "không bản ghi nào được phát lại khi chưa có bằng chứng")
}

// startBrokenMappingNormalize chạy Event normalize với một ánh xạ lỗi dựng từ
// tệp đóng gói: bỏ đúng dòng ánh xạ kết quả FAILURE, nên mọi lần đăng nhập
// thất bại thành AUTH_STATUS_UNSUPPORTED và vào DLQ, như một quy tắc ánh xạ
// cần sửa. Cấu hình đóng gói chỉ đổi đường dẫn chương trình VRL.
func startBrokenMappingNormalize(t *testing.T, ctx context.Context, bus eventBus) *eventNormalizeInstance {
	t.Helper()
	dir := filepath.Join("..", "..", "deploy", "vector")
	program, err := os.ReadFile(filepath.Join(dir, "event-normalize.vrl"))
	require.NoError(t, err)
	const mapping = `    if outcome == "OUTCOME_FAILURE" { status_id = 2 }` + "\n"
	require.Equal(t, 1, strings.Count(string(program), mapping), "chương trình đóng gói ánh xạ FAILURE đúng một lần")
	config, err := os.ReadFile(filepath.Join(dir, "event-normalize.yaml"))
	require.NoError(t, err)
	const programLine = "    file: /etc/edr/vector/event-normalize.vrl\n"
	require.Equal(t, 1, strings.Count(string(config), programLine), "cấu hình đóng gói nạp chương trình chuẩn hoá đúng một lần")
	const brokenPath = "/tmp/event-normalize-broken.vrl"
	instance, err := startEventNormalizeWithFiles(ctx, bus,
		strings.Replace(string(config), programLine, "    file: "+brokenPath+"\n", 1),
		testcontainers.ContainerFile{
			Reader: strings.NewReader(strings.Replace(string(program), mapping, "", 1)), ContainerFilePath: brokenPath, FileMode: 0o644,
		})
	require.NoError(t, err)
	t.Cleanup(func() { _ = testcontainers.TerminateContainer(instance.container) })
	return instance
}

// expireRawTopic rút thời hạn lưu của agent.events.raw xuống một giây cho tới
// khi broker xoá mọi bản ghi trước end (offset đầu còn giữ ≥ end), rồi trả lại
// thời hạn 72 giờ để bản ghi phát lại sau đó không bị xoá theo.
//
// Tham số:
//   - t:      test đang chạy.
//   - ctx:    hạn chờ.
//   - client: client Kafka của broker riêng.
//   - end:    offset kế tiếp sau bản ghi nguồn cần hết hạn.
func expireRawTopic(t *testing.T, ctx context.Context, client *kgo.Client, end int64) {
	t.Helper()
	alterRawTopic(t, ctx, client, map[string]*string{"retention.ms": ptr("1000"), "segment.ms": ptr("1000")})
	require.Eventually(t, func() bool { return rawTopicStart(t, ctx, client) >= end }, 60*time.Second, 200*time.Millisecond,
		"bản ghi nguồn hết hạn")
	alterRawTopic(t, ctx, client, map[string]*string{
		"retention.ms": ptr(strconv.FormatInt(rawcontract.Retention.Milliseconds(), 10)),
		"segment.ms":   nil, // Bỏ giá trị riêng, về mặc định của broker.
	})
}

// alterRawTopic đặt (giá trị khác nil) hoặc xoá (nil) cấu hình của
// agent.events.raw bằng IncrementalAlterConfigs; test dừng khi broker từ chối.
func alterRawTopic(t *testing.T, ctx context.Context, client *kgo.Client, configs map[string]*string) {
	t.Helper()
	request := kmsg.NewPtrIncrementalAlterConfigsRequest()
	resource := kmsg.NewIncrementalAlterConfigsRequestResource()
	resource.ResourceType = kmsg.ConfigResourceTypeTopic
	resource.ResourceName = rawcontract.Topic
	for name, value := range configs {
		config := kmsg.NewIncrementalAlterConfigsRequestResourceConfig()
		config.Name = name
		config.Value = value
		config.Op = kmsg.IncrementalAlterConfigOpSet
		if value == nil {
			config.Op = kmsg.IncrementalAlterConfigOpDelete
		}
		resource.Configs = append(resource.Configs, config)
	}
	request.Resources = append(request.Resources, resource)
	response, err := request.RequestWith(ctx, client)
	require.NoError(t, err)
	for _, got := range response.Resources {
		require.Zero(t, got.ErrorCode, "đổi cấu hình %s: mã lỗi Kafka %d", got.ResourceName, got.ErrorCode)
	}
}

// rawTopicStart hỏi broker offset đầu còn giữ (log start) của partition 0
// trên agent.events.raw.
func rawTopicStart(t *testing.T, ctx context.Context, client *kgo.Client) int64 {
	t.Helper()
	request := kmsg.NewPtrListOffsetsRequest()
	request.ReplicaID = -1
	topic := kmsg.NewListOffsetsRequestTopic()
	topic.Topic = rawcontract.Topic
	partition := kmsg.NewListOffsetsRequestTopicPartition()
	partition.Partition = 0
	partition.Timestamp = -2 // -2: hỏi offset sớm nhất còn giữ.
	topic.Partitions = append(topic.Partitions, partition)
	request.Topics = append(request.Topics, topic)
	response, err := request.RequestWith(ctx, client)
	require.NoError(t, err)
	got := response.Topics[0].Partitions[0]
	require.Zero(t, got.ErrorCode)
	return got.Offset
}

// rawTopicEndNow là rawTopicEnd của broker dùng chung, tự mở client.
func rawTopicEndNow(t *testing.T) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	client, err := kgo.NewClient(kgo.SeedBrokers(eventBrokers...))
	require.NoError(t, err)
	defer client.Close()
	return rawTopicEnd(t, ctx, client)
}

// failedRecordInDLQ ghi lên agent.events.raw của broker dùng chung một
// envelope một phần tử thiếu kết quả đăng nhập (AUTH_STATUS_UNSUPPORTED với
// cấu hình đóng gói), chờ Event normalize xử lý và trả bản ghi DLQ của nó.
//
// Tham số:
//   - t:              test đang chạy.
//   - agentID, group: định danh và nhóm riêng của test (key lọc DLQ).
func failedRecordInDLQ(t *testing.T, agentID, group string) *kgo.Record {
	t.Helper()
	items, err := agentsim.KT05Records(kt05Seed)
	require.NoError(t, err)
	var broken uplink.TelemetryItemV1
	require.NoError(t, proto.Unmarshal(items[0], &broken))
	broken.GetAuthentication().Outcome = uplink.AuthenticationV1_OUTCOME_UNSPECIFIED
	item, err := proto.Marshal(&broken)
	require.NoError(t, err)
	epoch := make([]byte, 16)
	copy(epoch, agentID)
	dlqFrom := dlqTopicEnd(t)
	end := produceRawEnvelopes(t, rawEnvelope(agentID, group, "KT-05", epoch, time.Now().UnixMilli(), 7, [][]byte{item}))
	waitNormalizeProcessed(t, end)
	dead := deadLetters(t, agentID, dlqFrom)
	require.Len(t, dead, 1)
	return dead[0]
}

// readNormalized đọc mọi sự kiện key agentID trên events.norm của brokers từ
// offset 0 tới cuối topic lúc gọi, giải mã như normalizedEvents.
func readNormalized(t *testing.T, brokers []string, agentID string) []ocsfAuthentication {
	t.Helper()
	var out []ocsfAuthentication
	for _, record := range readTopic(t, brokers, normcontract.Topic, agentID, 0) {
		var body ocsfAuthentication
		require.NoError(t, jsonStrict(record.Value, &body), "sự kiện ở offset %d", record.Offset)
		out = append(out, body)
	}
	return out
}

// readTopicAt đọc đúng bản ghi ở offset của partition 0 trên topic name.
func readTopicAt(t *testing.T, brokers []string, name string, offset int64) *kgo.Record {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...),
		kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{name: {0: kgo.NewOffset().At(offset)}}))
	require.NoError(t, err)
	defer client.Close()
	for {
		fetches := client.PollFetches(ctx)
		require.NoError(t, ctx.Err(), "đọc %s:0:%d", name, offset)
		var found *kgo.Record
		fetches.EachRecord(func(r *kgo.Record) {
			if r.Offset == offset {
				found = r
			}
		})
		if found != nil {
			return found
		}
	}
}

// dlqOptions dựng cấu hình một lần chạy công cụ DLQ: broker, database kiểm
// toán (role runtime) và người thực hiện riêng của test, để lọc bằng chứng
// của test này trong database dùng chung.
func dlqOptions(brokers []string, databaseURL, actor string) dlq.Options {
	return dlq.Options{Brokers: brokers, DatabaseURL: databaseURL, Actor: actor, Log: slog.New(slog.DiscardHandler)}
}

// runDLQ chạy một lệnh con của công cụ DLQ và trả stdout; test dừng khi lệnh lỗi.
func runDLQ(t *testing.T, ctx context.Context, opts dlq.Options, args ...string) string {
	t.Helper()
	var stdout bytes.Buffer
	require.NoError(t, dlq.Command(ctx, opts, args, &stdout), "edr-dlq %s:\n%s", strings.Join(args, " "), stdout.String())
	return stdout.String()
}

// auditRow là phần của một dòng kiểm toán mà test so sánh.
type auditRow struct {
	action, objectType, objectID, outcome string
	requestID                             string
}

// auditRowsBy đọc bằng role migration (runtime không được đọc kiểm toán)
// mọi dòng kiểm toán của người thực hiện actor và kiểm các cột chung:
// service edr-dlq, loại operator, không lý do khi thành công. occurred_at chỉ
// tới giây nên không cho thứ tự ghi; kết quả xếp start, record (theo toạ độ),
// finish để so được.
func auditRowsBy(t *testing.T, actor string) []auditRow {
	t.Helper()
	rows, err := dlqOwnerDB.QueryContext(t.Context(), `
		SELECT service, event_type, actor_type, action, object_type, object_id, outcome, coalesce(reason_code, ''), request_id
		FROM audit_events WHERE actor_id = $1
		ORDER BY CASE action WHEN 'dlq.replay.start' THEN 0 WHEN 'dlq.replay.record' THEN 1 ELSE 2 END, object_id`, actor)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var out []auditRow
	for rows.Next() {
		var service, eventType, actorType, reason string
		var row auditRow
		require.NoError(t, rows.Scan(&service, &eventType, &actorType, &row.action, &row.objectType, &row.objectID, &row.outcome, &reason, &row.requestID))
		require.Equal(t, "edr-dlq", service)
		require.Equal(t, "dlq_replay", eventType)
		require.Equal(t, "operator", actorType)
		if row.outcome == "success" {
			require.Empty(t, reason)
		}
		out = append(out, row)
	}
	require.NoError(t, rows.Err())
	return out
}

// withoutRequestID kiểm mọi dòng cùng requestID (một lần phát lại) rồi bỏ
// cột đó để so phần còn lại với giá trị mong đợi.
func withoutRequestID(t *testing.T, rows []auditRow, requestID string) []auditRow {
	t.Helper()
	out := make([]auditRow, 0, len(rows))
	for _, row := range rows {
		require.Equal(t, requestID, row.requestID, "mọi dòng của một lần phát lại cùng request_id")
		row.requestID = ""
		out = append(out, row)
	}
	return out
}

// ptr trả con trỏ tới v (giá trị cấu hình Kafka).
func ptr(v string) *string { return &v }

// jsonStrict giải mã data vào out, từ chối trường lạ như normalizedEvents:
// hình dạng sự kiện trên events.norm là hợp đồng với Event sink.
func jsonStrict(data []byte, out any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(out)
}
