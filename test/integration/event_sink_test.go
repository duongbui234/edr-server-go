package integration

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"google.golang.org/protobuf/proto"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/eventstorecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/sinkcontract"
	"github.com/duongbui234/edr-server-go/internal/dlq"
)

// Seam của ticket 08: đầu vào là bản ghi trên events.norm (do Event normalize
// ghi hoặc test ghi thẳng), đầu ra là dòng trong ClickHouse (đọc bằng user
// quản trị thay cho Event Search, ticket 09), bản ghi trên events.norm.dlq và
// offset consumer group edr-event-sink đọc từ broker. Mọi thành phần là bản
// thật: Redpanda v26.3.1, ClickHouse 26.3.77.6 với migration của repo, image
// edr-vector của repo.

// Lô KT-05 (bản ghi 42–44 của fixture 06.4 mục 2) đi qua Event normalize rồi
// Event sink: ba dòng trong edr.events, ID là ID Event normalize đã tính
// (eventIDFor được neo vào ba ID của 06.4 ở
// TestEventNormalizeMapsKT05GoldenFixtureToOCSF), cột lấy từ sự kiện OCSF, raw
// là nguyên byte bản ghi events.norm, hạn lưu 7 ngày tính từ giờ nhận lần
// đầu. Đây là hợp đồng giữa hai chương trình VRL (event-normalize.vrl ghi,
// event-sink.vrl kiểm): một trường Event normalize ghi mà Event sink không
// nhận là test đỏ, không phải bản ghi lặng lẽ vào DLQ.
func TestEventSinkStoresKT05EventsFromEventNormalize(t *testing.T) {
	t.Parallel()
	requireEventNormalize(t)
	shared := requireEventSink(t)
	items, err := agentsim.KT05Records(kt05Seed)
	require.NoError(t, err)
	epoch, err := hex.DecodeString(goldenEpoch)
	require.NoError(t, err)
	// Agent riêng: test golden của Event normalize chạy song song đếm mọi bản
	// ghi của Agent vàng trên events.norm, nên dùng chung Agent là hai test
	// đọc lẫn bản ghi của nhau.
	agentID := uuid.NewString()
	group := "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11"
	// Giờ nhận gần hiện tại: TTL xoá ngay lúc INSERT dòng đã quá hạn (giờ
	// nhận của fixture 06.4 là 2025, đã quá 7 ngày).
	receivedAt := time.Now().UTC().Truncate(time.Millisecond)
	envelope := rawEnvelope(agentID, group, "KT-05", epoch, receivedAt.UnixMilli(), 42, items)

	normFrom := normTopicEnd(t)
	rawEnd := produceRawEnvelopes(t, envelope)
	waitNormalizeProcessed(t, rawEnd)
	normalized := readTopic(t, eventBrokers, normcontract.Topic, agentID, normFrom)
	require.Len(t, normalized, 3, "Event normalize ghi ba sự kiện của lô")
	waitSinkCommitted(t, eventBrokers, normalized[len(normalized)-1].Offset+1)

	rows := shared.store.storedRows(t, agentID)
	require.Len(t, rows, 3, "mỗi sự kiện một dòng, không có bản sao khi không phát lại")
	for i, row := range rows {
		seq := int64(42 + i)
		var src uplink.TelemetryItemV1
		require.NoError(t, proto.Unmarshal(items[i], &src))
		user := src.GetAuthentication().GetAccount()
		ip := "::ffff:" + src.GetAuthentication().GetSourceIp()
		var event ocsfAuthentication
		require.NoError(t, json.Unmarshal(normalized[i].Value, &event))
		require.Equal(t, eventIDFor(agentID, goldenEpoch, 1, seq), row.EventID, "ID theo 06.4 mục 2")
		require.Equal(t, event.EDR.EventID, row.EventID, "đúng ID Event normalize đã ghi")
		require.Equal(t, agentID, row.AgentID)
		require.Equal(t, group, row.GroupID)
		require.Equal(t, "KT-05", row.Hostname)
		require.Equal(t, goldenEpoch, row.QueueEpoch)
		require.Equal(t, seq, row.RecordSeq)
		require.Equal(t, "TELEMETRY", row.Stream)
		require.Equal(t, formatStoreTime(time.UnixMilli(src.GetEventTimeUnixMs())), row.Time, "giờ phát sinh trên Máy")
		require.Equal(t, formatStoreTime(receivedAt), row.ReceivedAt, "giờ nhận lần đầu")
		require.Equal(t, uint32(3002), row.ClassUID)
		require.Equal(t, uint16(1), row.ActivityID)
		require.Equal(t, uint16(2), row.StatusID)
		require.Equal(t, uint8(1), row.SeverityID)
		require.Equal(t, "1.4.0", row.OCSFVersion)
		require.Equal(t, &user, row.UserName)
		require.Equal(t, &ip, row.SrcIP, "IPv4 lưu dạng IPv4-mapped IPv6")
		require.Equal(t, string(normalized[i].Value), row.Raw, "raw là nguyên byte bản ghi events.norm")
		require.Equal(t, formatStoreTime(receivedAt.Add(eventstorecontract.TelemetryRetention)), row.ExpiresAt)
		require.Empty(t, row.IOCIDs)
	}
}

// Bản ghi sai so với 06.4 vào events.norm.dlq với mã lỗi và nguyên byte
// nguồn; bản ghi hợp lệ trước và sau nó vẫn vào kho và offset đi qua cả
// nhóm (partition không bị chặn). Mỗi bản ghi DLQ tăng bộ đếm theo mã.
func TestEventSinkSendsInvalidRecordsToDLQAndStoresTheRest(t *testing.T) {
	t.Parallel()
	shared := requireEventSink(t)
	agentID := uuid.NewString()
	group := uuid.NewString()
	receivedAt := time.Now().UTC().Truncate(time.Millisecond)

	valid1 := sinkTestEvent(agentID, group, 1, receivedAt)
	badID := sinkTestEvent(agentID, group, 2, receivedAt)
	badID.EDR.EventID = eventIDFor(agentID, goldenEpoch, 1, 99) // ID của số khác.
	noTime := sinkTestEvent(agentID, group, 3, receivedAt)
	noTime.Time = 0
	valid4 := sinkTestEvent(agentID, group, 4, receivedAt)
	noTimeRecord := normRecord(t, noTime)
	// Xoá hẳn trường time (Go không bỏ được trường int bằng 0 qua struct).
	var body map[string]any
	require.NoError(t, json.Unmarshal(noTimeRecord.Value, &body))
	delete(body, "time")
	noTimeRecord.Value, _ = json.Marshal(body)
	notJSON := &kgo.Record{Topic: normcontract.Topic, Key: []byte(agentID), Value: []byte("edr-not-json")}

	before := sinkDLQCounters(t, shared.sink)
	dlqFrom := sinkDLQTopicEnd(t, eventBrokers)
	offsets := produceTo(t, eventBrokers,
		normRecord(t, valid1), normRecord(t, badID), noTimeRecord, notJSON, normRecord(t, valid4))
	waitSinkCommitted(t, eventBrokers, offsets[len(offsets)-1]+1)

	rows := shared.store.storedRows(t, agentID)
	require.Len(t, rows, 2, "chỉ hai bản ghi hợp lệ vào kho")
	require.Equal(t, []int64{1, 4}, []int64{rows[0].RecordSeq, rows[1].RecordSeq})

	byAgent := readTopic(t, eventBrokers, sinkcontract.DLQTopic, agentID, dlqFrom)
	require.Len(t, byAgent, 2, "khoá nguồn đã kiểm thì key DLQ là agent_id")
	badIDHeaders := recordHeaders(t, byAgent[0])
	require.Equal(t, normRecord(t, badID).Value, byAgent[0].Value, "DLQ giữ nguyên byte nguồn")
	require.Equal(t, "EVENT_ID_MISMATCH", badIDHeaders[normcontract.HeaderErrorCode])
	require.Equal(t, strconv.FormatInt(offsets[1], 10), badIDHeaders[normcontract.HeaderSourceOffset])
	require.Equal(t, agentID, badIDHeaders[normcontract.HeaderAgentID])
	require.NotContains(t, badIDHeaders, normcontract.HeaderEventID, "ID sai không chép vào header")
	noTimeHeaders := recordHeaders(t, byAgent[1])
	require.Equal(t, noTimeRecord.Value, byAgent[1].Value)
	require.Equal(t, "INVALID_EVENT_FIELD", noTimeHeaders[normcontract.HeaderErrorCode])
	require.Equal(t, noTime.EDR.EventID, noTimeHeaders[normcontract.HeaderEventID])

	coordinates := fmt.Sprintf("%s:0:%d", normcontract.Topic, offsets[3])
	byCoordinates := readTopic(t, eventBrokers, sinkcontract.DLQTopic, coordinates, dlqFrom)
	require.Len(t, byCoordinates, 1, "giá trị không phải JSON: key là toạ độ nguồn")
	require.Equal(t, "edr-not-json", string(byCoordinates[0].Value))
	require.Equal(t, "INVALID_EVENT_JSON", recordHeaders(t, byCoordinates[0])[normcontract.HeaderErrorCode])

	// Test này là test duy nhất ghi bản ghi lỗi lên broker dùng chung, nên
	// mức tăng của từng mã là đúng số bản ghi lỗi vừa ghi.
	require.Eventually(t, func() bool {
		after := sinkDLQCounters(t, shared.sink)
		return after["EVENT_ID_MISMATCH"]-before["EVENT_ID_MISMATCH"] == 1 &&
			after["INVALID_EVENT_FIELD"]-before["INVALID_EVENT_FIELD"] == 1 &&
			after["INVALID_EVENT_JSON"]-before["INVALID_EVENT_JSON"] == 1 &&
			after["INVALID_SOURCE_KEY"] == before["INVALID_SOURCE_KEY"]
	}, 30*time.Second, 500*time.Millisecond, "bộ đếm DLQ tăng đúng theo mã")
	require.ElementsMatch(t, sinkcontract.ErrorCodes, mapKeys(before), "mọi mã có chuỗi từ khi khởi động")

	// Spec phần 2 A1 và quyết định điều phối 20/12/2026: edr-dlq thống kê và
	// xem được events.norm.dlq; phát lại bị từ chối rõ ràng vì chưa chốt đích
	// (06.4 việc mở 12). Thống kê và xem không mở database kiểm toán.
	ctx := t.Context()
	tool := dlqOptions(eventBrokers, "", "cli:sink-dlq-test")
	stats := runDLQ(t, ctx, tool, "stats", "--topic", sinkcontract.DLQTopic)
	for _, code := range []string{"EVENT_ID_MISMATCH", "INVALID_EVENT_FIELD", "INVALID_EVENT_JSON"} {
		require.Contains(t, stats, fmt.Sprintf("source_topic=%s error_code=%s records=1 ", normcontract.Topic, code))
	}
	shown := runDLQ(t, ctx, tool, "show", "--topic", sinkcontract.DLQTopic,
		"--partition", strconv.Itoa(int(byAgent[0].Partition)), "--offset", strconv.FormatInt(byAgent[0].Offset, 10))
	require.Contains(t, shown, "edr-error-code=EVENT_ID_MISMATCH\n")
	require.Contains(t, shown, "value_json="+string(normRecord(t, badID).Value)+"\n", "giá trị JSON in nguyên văn một dòng")
	require.Contains(t, shown, "replay=refused reason=DESTINATION_NOT_ALLOWED")
	bySource := runDLQ(t, ctx, tool, "show", "--topic", sinkcontract.DLQTopic, "--source", coordinates)
	require.Contains(t, bySource, "value_base64="+base64.StdEncoding.EncodeToString([]byte("edr-not-json"))+"\n",
		"giá trị không phải JSON in dạng base64")
	var out bytes.Buffer
	err := dlq.Command(ctx, tool, []string{"replay", "--topic", sinkcontract.DLQTopic,
		"--partition", "0", "--from", "0", "--to", "0", "--dry-run"}, &out)
	require.ErrorContains(t, err, "chưa có đích phát lại")
	require.Empty(t, out.String(), "không in kế hoạch phát lại nào")
}

// Ngắt Event sink (SIGKILL) sau khi INSERT đã vào ClickHouse nhưng trước khi
// offset được commit: Event sink mới cùng consumer group đọc lại từ offset
// đã commit và ghi lại. Số dòng vật lý tăng, số ID logic giữ nguyên (06.4
// mục 5: một bản ghi logic trên mỗi event ID; Q15).
func TestEventSinkReplaysAfterInterruptBeforeCommitKeepingLogicalIDs(t *testing.T) {
	t.Parallel()
	lab := startSinkLab(t, eventStoreOptions{})
	const n = 10
	// Kafka source commit offset đã xác nhận theo chu kỳ (mặc định 5 giây),
	// nên giữa lúc dòng vào kho và lúc commit có một khoảng; giết sink ngay khi
	// thấy đủ dòng thường rơi vào khoảng đó. Lần nào commit kịp trước thì thử
	// lại với bản ghi mới.
	for attempt := 1; ; attempt++ {
		agentID := uuid.NewString()
		receivedAt := time.Now().UTC().Truncate(time.Millisecond)
		records := make([]*kgo.Record, 0, n)
		for seq := int64(1); seq <= n; seq++ {
			records = append(records, normRecord(t, sinkTestEvent(agentID, uuid.NewString(), seq, receivedAt)))
		}
		offsets := produceTo(t, lab.brokers, records...)
		end := offsets[len(offsets)-1] + 1
		lab.store.waitPhysicalRows(t, agentID, n, 60*time.Second)
		killContainer(t, lab.sink.container)
		committed := sinkCommittedNow(t, lab.brokers)
		if committed >= end {
			require.Less(t, attempt, 3, "ba lần liền offset được commit trước khi kịp ngắt")
			lab.sink = lab.startSink(t)
			waitSinkCommitted(t, lab.brokers, end)
			continue
		}
		t.Logf("ngắt sau INSERT: offset đã commit %d, cuối %d", committed, end)

		lab.sink = lab.startSink(t)
		waitSinkCommitted(t, lab.brokers, end)
		physical, logical := lab.store.countRows(t, agentID)
		t.Logf("sau phát lại: %d dòng vật lý, %d ID logic", physical, logical)
		require.Greater(t, physical, n, "phần chưa commit được ghi lại")
		require.Equal(t, n, logical, "số ID logic không đổi")
		return
	}
}

// Lần ghi sau gom bản ghi thành lô khác: lần đầu mỗi bản ghi một INSERT, sau
// khi lùi offset của group về 0 thì Event sink đọc lại cả mười bản ghi một
// lượt. Đo số dòng vật lý, số ID logic và số khối INSERT mỗi lượt (06.4 mục
// 5 "retry chia lô khác"); số đo ghi vào LLD 9.1 mục 4.
func TestEventSinkReplayInDifferentBatchesKeepsLogicalIDs(t *testing.T) {
	t.Parallel()
	lab := startSinkLab(t, eventStoreOptions{})
	const n = 10
	agentID := uuid.NewString()
	receivedAt := time.Now().UTC().Truncate(time.Millisecond)
	var end int64
	for seq := int64(1); seq <= n; seq++ {
		offsets := produceTo(t, lab.brokers, normRecord(t, sinkTestEvent(agentID, uuid.NewString(), seq, receivedAt)))
		end = offsets[0] + 1
		// Chờ dòng vào kho rồi mới ghi bản sau: mỗi bản ghi một khối INSERT.
		lab.store.waitPhysicalRows(t, agentID, int(seq), 60*time.Second)
	}
	waitSinkCommitted(t, lab.brokers, end)
	firstBlocks := lab.store.insertBlocks(t, agentID)

	// Dừng êm (Vector commit offset đã xác nhận khi dừng) rồi lùi offset như
	// thao tác phát lại của vận hành.
	require.NoError(t, testcontainers.TerminateContainer(lab.sink.container))
	resetSinkOffset(t, lab.brokers, 0)
	lab.sink = lab.startSink(t)
	waitSinkCommitted(t, lab.brokers, end)
	lab.store.waitPhysicalRows(t, agentID, 2*n, 60*time.Second)

	physical, logical := lab.store.countRows(t, agentID)
	allBlocks := lab.store.insertBlocks(t, agentID)
	t.Logf("gom lô khác: %d dòng vật lý, %d ID logic; lượt đầu %d khối INSERT, lượt phát lại %d khối",
		physical, logical, firstBlocks, allBlocks-firstBlocks)
	require.Equal(t, n, firstBlocks, "lượt đầu mỗi bản ghi một khối")
	require.Less(t, allBlocks-firstBlocks, n, "lượt phát lại gom nhiều bản ghi vào một khối")
	require.Equal(t, 2*n, physical, "mỗi bản ghi hai dòng vật lý")
	require.Equal(t, n, logical, "số ID logic không đổi")
	// Bản ghi logic theo 06.4 mục 5 bước 4 là lần ghi đầu: nhóm của dòng được
	// chọn là nhóm của lượt đầu (mỗi bản ghi có nhóm riêng nên hai lượt cùng
	// nhóm; kiểm giờ ghi kho của dòng được chọn thuộc lượt đầu).
	firstWrites := lab.store.queryAsAdmin(t, fmt.Sprintf(
		"SELECT countIf(first_ingest = min_ingest) FROM (SELECT event_id, "+
			"argMin(ingest_time, (received_at, ingest_time, ingest_attempt_id)) AS first_ingest, "+
			"min(ingest_time) AS min_ingest FROM edr.events WHERE agent_id = '%s' GROUP BY event_id) FORMAT TSV", agentID))
	require.Equal(t, strconv.Itoa(n), strings.TrimSpace(firstWrites), "lần ghi đầu thắng khi đọc logic")
}

// clickhouseOutageEnv đặt thời gian ClickHouse dừng trong
// TestEventSinkWritesEverythingAfterClickHouseOutage (dạng time.Duration của
// Go, ví dụ "15m" cho ca nghiệm thu đầy đủ của ticket 08). Mặc định
// defaultClickHouseOutage: đủ dài để Event sink thử lại nhiều lần ở trần
// 30 giây, đủ ngắn cho make test.
const clickhouseOutageEnv = "EDR_IT_CLICKHOUSE_OUTAGE"

// defaultClickHouseOutage là thời gian dừng mặc định, hơn hai lần trần chờ
// 30 giây của Vector.
const defaultClickHouseOutage = 75 * time.Second

// ClickHouse dừng rồi trở lại: offset đứng ở bản ghi chưa vào kho trong suốt
// thời gian dừng, không bản ghi nào vào DLQ, và khi ClickHouse trở lại thì
// Event sink ghi đủ mà không cần khởi động lại (LLD 9.1 mục 4 "Thử lại của
// Event sink").
func TestEventSinkWritesEverythingAfterClickHouseOutage(t *testing.T) {
	t.Parallel()
	outage := defaultClickHouseOutage
	if value := os.Getenv(clickhouseOutageEnv); value != "" {
		parsed, err := time.ParseDuration(value)
		require.NoError(t, err, "%s phải là time.Duration", clickhouseOutageEnv)
		outage = parsed
	}
	lab := startSinkLab(t, eventStoreOptions{})
	agentID := uuid.NewString()
	group := uuid.NewString()
	receivedAt := time.Now().UTC().Truncate(time.Millisecond)
	sinkStarted := containerStartedAt(t, lab.sink.container)

	before := produceTo(t, lab.brokers, normRecord(t, sinkTestEvent(agentID, group, 1, receivedAt)))
	waitSinkCommitted(t, lab.brokers, before[0]+1)

	ctx, cancel := context.WithTimeout(t.Context(), outage+5*time.Minute)
	defer cancel()
	require.NoError(t, lab.store.container.Stop(ctx, nil))
	stoppedAt := time.Now()
	records := make([]*kgo.Record, 0, 20)
	for seq := int64(2); seq <= 21; seq++ {
		records = append(records, normRecord(t, sinkTestEvent(agentID, group, seq, receivedAt)))
	}
	offsets := produceTo(t, lab.brokers, records...)
	end := offsets[len(offsets)-1] + 1
	time.Sleep(time.Until(stoppedAt.Add(outage)))
	require.Equal(t, before[0]+1, sinkCommittedNow(t, lab.brokers), "offset không đi qua bản ghi chưa vào kho")
	require.Equal(t, int64(0), sinkDLQTopicEnd(t, lab.brokers), "lỗi của cả đích không đưa bản ghi vào DLQ")

	require.NoError(t, lab.store.container.Start(ctx))
	require.NoError(t, lab.store.refreshEndpoint(ctx))
	restartedAt := time.Now()
	waitSinkCommittedWithin(t, lab.brokers, end, 3*time.Minute)
	t.Logf("ClickHouse dừng %s; Event sink ghi xong %s sau khi ClickHouse trở lại",
		outage, time.Since(restartedAt).Round(time.Second))
	physical, logical := lab.store.countRows(t, agentID)
	require.Equal(t, 21, logical, "đủ mọi bản ghi")
	require.GreaterOrEqual(t, physical, 21)
	require.Equal(t, sinkStarted, containerStartedAt(t, lab.sink.container), "Event sink không khởi động lại")
}

// TestEventSinkRefusesStartupWithoutInsertGrant kiểm tài khoản đúng mật khẩu
// nhưng thiếu quyền INSERT. Startup phải dừng trước khi Vector vào group.
func TestEventSinkRefusesStartupWithoutInsertGrant(t *testing.T) {
	t.Parallel()
	users, err := os.ReadFile(repoPath(t, "deploy", "clickhouse", "users.d", "edr-users.xml"))
	require.NoError(t, err)
	const grant = "<query>GRANT INSERT ON edr.events_raw</query>"
	require.Contains(t, string(users), grant)
	lab := newSinkLab(t, eventStoreOptions{usersXML: strings.Replace(string(users), grant, "", 1)})
	out, err := runVectorPreflight(t.Context(), "event-sink",
		"EDR_EVENT_SINK_KAFKA_BROKERS="+lab.bus.addr,
		"EDR_EVENT_SINK_CLICKHOUSE_ENDPOINT="+lab.store.httpURL,
		"EDR_EVENT_SINK_CLICKHOUSE_PASSWORD="+lab.store.sinkPassword)
	require.Error(t, err)
	require.Contains(t, out, "quyền ghi ClickHouse")
	require.Equal(t, int64(-1), sinkCommittedNow(t, lab.brokers))
}

// Ticket 08 và Spec phần 2 A2: quyền INSERT bị thu hồi khi Event sink đang
// chạy (khác ca thiếu quyền lúc khởi động, preflight chặn). ClickHouse 26.3
// trả HTTP 500 ACCESS_DENIED, Vector coi là lỗi tạm thời và thử lại. Log thử
// lại đã tắt (deploy/vector/start.sh), nên lý do đọc qua số đo HTTP 5xx của
// Event sink. Partition đứng: không dòng nào vào kho, offset không đi qua bản
// ghi chưa vào kho, bản ghi hợp lệ không vào DLQ. Cấp lại quyền thì Event
// sink ghi tiếp từ offset chưa hoàn thành mà không khởi động lại.
func TestEventSinkStallsWhenInsertGrantRevokedAndResumesAfterGrant(t *testing.T) {
	t.Parallel()
	users, err := os.ReadFile(repoPath(t, "deploy", "clickhouse", "users.d", "edr-users.xml"))
	require.NoError(t, err)
	const grant = "<query>GRANT INSERT ON edr.events_raw</query>"
	require.Contains(t, string(users), grant, "users.d cấp INSERT cho Event sink")
	lab := startSinkLab(t, eventStoreOptions{})
	agentID, group := uuid.NewString(), uuid.NewString()
	receivedAt := time.Now().UTC().Truncate(time.Millisecond)
	sinkStarted := containerStartedAt(t, lab.sink.container)
	first := produceTo(t, lab.brokers, normRecord(t, sinkTestEvent(agentID, group, 1, receivedAt)))
	waitSinkCommitted(t, lab.brokers, first[0]+1)

	lab.store.replaceUsers(t, strings.Replace(string(users), grant, "", 1))
	lab.store.waitSinkInsertGrant(t, false)
	errorsBefore := sinkHTTPServerErrors(t, lab.sink)
	records := make([]*kgo.Record, 0, 4)
	for seq := int64(2); seq <= 5; seq++ {
		records = append(records, normRecord(t, sinkTestEvent(agentID, group, seq, receivedAt)))
	}
	offsets := produceTo(t, lab.brokers, records...)
	end := offsets[len(offsets)-1] + 1
	require.Eventually(t, func() bool { return sinkHTTPServerErrors(t, lab.sink) > errorsBefore },
		60*time.Second, 500*time.Millisecond, "Event sink nhận HTTP 5xx khi thiếu quyền")
	// Hơn một chu kỳ commit (5 giây) sau lần từ chối đầu.
	time.Sleep(8 * time.Second)
	physical, _ := lab.store.countRows(t, agentID)
	require.Equal(t, 1, physical, "không dòng mới nào vào kho khi thiếu quyền")
	require.Equal(t, offsets[0], sinkCommittedNow(t, lab.brokers), "offset đứng ở bản ghi đầu chưa vào kho")
	require.Equal(t, int64(0), sinkDLQTopicEnd(t, lab.brokers), "bản ghi hợp lệ không vào DLQ")

	lab.store.replaceUsers(t, string(users))
	waitSinkCommittedWithin(t, lab.brokers, end, 2*time.Minute)
	_, logical := lab.store.countRows(t, agentID)
	require.Equal(t, 5, logical, "đủ mọi bản ghi sau khi cấp lại quyền")
	require.Equal(t, sinkStarted, containerStartedAt(t, lab.sink.container), "Event sink không khởi động lại")
}

// ClickHouse từ chối vì lược đồ đích sai (bảng events_raw không còn, HTTP
// 404): Vector 0.54 không thử lại 4xx mà bỏ request với lỗi trong log. Không
// có bản ghi sau thành công nên offset đứng ở bản ghi đầu chưa vào kho; không
// bản ghi hợp lệ nào vào DLQ. Sửa lược đồ rồi khởi động lại Event sink thì
// đọc tiếp từ offset đó và ghi đủ. Ca có bản ghi sau thành công là Q15
// (TestEventSinkRecoversRecordRejectedByClickHouse).
func TestEventSinkHaltsOnMissingTableAndResumesAfterFix(t *testing.T) {
	t.Parallel()
	lab := startSinkLab(t, eventStoreOptions{})
	agentID := uuid.NewString()
	group := uuid.NewString()
	receivedAt := time.Now().UTC().Truncate(time.Millisecond)
	lab.store.queryAsAdmin(t, "RENAME TABLE edr.events_raw TO edr.events_raw_hidden")

	records := make([]*kgo.Record, 0, 5)
	for seq := int64(1); seq <= 5; seq++ {
		records = append(records, normRecord(t, sinkTestEvent(agentID, group, seq, receivedAt)))
	}
	offsets := produceTo(t, lab.brokers, records...)
	end := offsets[len(offsets)-1] + 1
	// Toạ độ cuối chứng minh finalizer đã đi qua mọi bản bị từ chối trong
	// lô. Mỗi bản cần một cảnh báo riêng, kể cả khi cùng một INSERT lỗi.
	waitContainerLog(t, lab.sink.container, fmt.Sprintf(`"offset":%d`, end-1), 60*time.Second)
	require.Equal(t, len(offsets), strings.Count(containerLogs(t, lab.sink.container), deliveryAlertMessage))
	time.Sleep(8 * time.Second)
	require.Less(t, sinkCommittedNow(t, lab.brokers), offsets[0]+1, "offset không đi qua bản ghi bị từ chối")
	require.Equal(t, int64(0), sinkDLQTopicEnd(t, lab.brokers), "bản ghi hợp lệ không vào DLQ")

	lab.store.queryAsAdmin(t, "RENAME TABLE edr.events_raw_hidden TO edr.events_raw")
	require.NoError(t, testcontainers.TerminateContainer(lab.sink.container))
	lab.sink = lab.startSink(t)
	waitSinkCommitted(t, lab.brokers, end)
	_, logical := lab.store.countRows(t, agentID)
	require.Equal(t, 5, logical, "đọc tiếp từ offset chưa hoàn thành")
}

// TestEventSinkRecoversRecordRejectedByClickHouse kiểm Q35: một INSERT ở
// giữa bị từ chối, cảnh báo có toạ độ, rồi phục hồi bằng lệnh rewind.
func TestEventSinkRecoversRecordRejectedByClickHouse(t *testing.T) {
	t.Parallel()
	lab := newSinkLab(t, eventStoreOptions{})
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
	defer cancel()
	prepareRejectionOffsets(t, ctx, lab.brokers, sinkcontract.ConsumerGroup, normcontract.Topic)
	lab.sink = lab.startSink(t)
	agentID, group := uuid.NewString(), uuid.NewString()
	receivedAt := time.Now().UTC().Truncate(time.Millisecond)

	first := produceTo(t, lab.brokers, normRecord(t, sinkTestEvent(agentID, group, 100, receivedAt)))
	require.Equal(t, []int64{100}, first)
	waitSinkCommitted(t, lab.brokers, 101)

	lab.store.queryAsAdmin(t, "RENAME TABLE edr.events_raw TO edr.events_raw_hidden")
	rejected := sinkTestEvent(agentID, group, 101, receivedAt)
	rejected.User.Name = recoveryPayloadMarker
	require.Equal(t, []int64{101}, produceTo(t, lab.brokers, normRecord(t, rejected)))
	coordinate := rejectionCoordinate(t, lab.sink.container, normcontract.Topic)
	requireDeliveryRejectionMetric(t, lab.sink.metricsURL, "normalized_events")
	lab.store.queryAsAdmin(t, "RENAME TABLE edr.events_raw_hidden TO edr.events_raw")

	require.Equal(t, []int64{102}, produceTo(t, lab.brokers, normRecord(t, sinkTestEvent(agentID, group, 102, receivedAt))))
	waitSinkCommitted(t, lab.brokers, 103)
	lab.store.waitPhysicalRows(t, agentID, 2, 60*time.Second)
	require.NoError(t, testcontainers.TerminateContainer(lab.sink.container))
	rewindFromAlert(t, ctx, lab.brokers, sinkcontract.ConsumerGroup, coordinate)
	lab.sink = lab.startSink(t)
	waitSinkCommitted(t, lab.brokers, 103)
	requireRecoveredEventIDs(t, lab.store, agentID)
}

// ---- Event sink dùng chung và lab riêng ------------------------------------------

// eventSinkShared là kho và Event sink dùng chung của gói test, đọc broker
// dùng chung (cùng events.norm mà Event normalize dùng chung ghi). Dựng ở lần
// đầu một test cần; TestMain dọn qua stopEventSink.
var eventSinkShared struct {
	once  sync.Once          // Chỉ dựng một lần dù nhiều test song song cùng gọi.
	err   error              // Lỗi dựng; test nào gọi sau cũng thấy cùng lỗi.
	store *eventStore        // ClickHouse đã migrate.
	sink  *eventSinkInstance // Container Event sink.
}

// sharedSinkStack là kho và Event sink dùng chung đã dựng.
type sharedSinkStack struct {
	store *eventStore
	sink  *eventSinkInstance
}

// requireEventSink bảo đảm kho và Event sink dùng chung đang chạy cạnh broker
// dùng chung; test dừng khi không dựng được.
func requireEventSink(t *testing.T) sharedSinkStack {
	t.Helper()
	eventSinkShared.once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		users, err := sharedStoreUsers()
		if err != nil {
			eventSinkShared.err = err
			return
		}
		store, err := startEventStoreContainer(ctx, eventStoreOptions{usersXML: users})
		eventSinkShared.store = store
		if err != nil {
			eventSinkShared.err = err
			return
		}
		if output, err := store.migrate(ctx, nil); err != nil {
			eventSinkShared.err = fmt.Errorf("migration kho dùng chung: %w\n%s", err, output)
			return
		}
		eventSinkShared.sink, eventSinkShared.err = startEventSink(ctx, sharedEventBus, store)
	})
	if eventSinkShared.err != nil {
		t.Fatalf("dựng Event sink dùng chung: %v", eventSinkShared.err)
	}
	return sharedSinkStack{store: eventSinkShared.store, sink: eventSinkShared.sink}
}

// sharedStoreUsers là users.d của repo với trần truy vấn đồng thời của edr_detection nới
// rộng. Kho dùng chung phục vụ Detection engine của mọi test chạy song song, nhiều hơn hai
// bản mà trần của repo tính cho (TestStoreQuotaCoversTwoEngines giữ mức đó); không nới thì
// bài hỏng hay không tuỳ số CPU của máy chạy.
//
// Trả lỗi khi không đọc được tệp, hoặc trần trong tệp đã đổi mà hàm này chưa đổi theo.
func sharedStoreUsers() (string, error) {
	content, err := os.ReadFile(filepath.Join("..", "..", "deploy", "clickhouse", "users.d", "edr-users.xml"))
	if err != nil {
		return "", err
	}
	const limit = "<max_concurrent_queries_for_user>14</max_concurrent_queries_for_user>"
	if strings.Count(string(content), limit) != 1 {
		return "", errors.New("edr-users.xml không còn đúng một trần 14 của edr_detection")
	}
	return strings.Replace(string(content), limit, "<max_concurrent_queries_for_user>200</max_concurrent_queries_for_user>", 1), nil
}

// stopEventSink dọn Event sink và kho dùng chung nếu đã dựng. TestMain gọi
// sau m.Run, trước khi gỡ broker và mạng chung.
func stopEventSink() {
	if eventSinkShared.sink != nil {
		_ = testcontainers.TerminateContainer(eventSinkShared.sink.container)
	}
	if eventSinkShared.store != nil {
		_ = testcontainers.TerminateContainer(eventSinkShared.store.container)
	}
}

// sinkLab là broker, kho và Event sink riêng của một test, cho các ca dừng,
// ngắt hay lùi offset của consumer group edr-event-sink mà không đụng test
// khác.
type sinkLab struct {
	bus     eventBus           // Broker riêng; mạng riêng của nó chứa cả kho và sink.
	brokers []string           // Địa chỉ broker cho client trên máy chạy test.
	store   *eventStore        // Kho đã migrate.
	sink    *eventSinkInstance // Event sink đang chạy (đổi khi test khởi động lại).
}

// sinkLabSlots giới hạn số lab Event sink riêng chạy cùng lúc. Mỗi lab là một
// Redpanda, một ClickHouse, một Vector và một mạng Docker; năm lab cùng dựng
// một lúc cạnh các test khác của gói làm Redpanda không kịp lên trong hạn của
// startEventBroker và chiếm nhiều dải địa chỉ Docker.
var sinkLabSlots = make(chan struct{}, 2)

// startSinkLab dựng broker, kho (với storeOpts, mạng là mạng của broker) và
// Event sink riêng; mọi container được dọn khi test kết thúc, sink trước,
// broker và mạng sau cùng.
func startSinkLab(t *testing.T, storeOpts eventStoreOptions) *sinkLab {
	t.Helper()
	lab := newSinkLab(t, storeOpts)
	lab.sink = lab.startSink(t)
	return lab
}

// newSinkLab dựng broker và kho riêng theo storeOpts, chưa vào consumer
// group để test đặt mốc khởi đầu hoặc kiểm điều kiện startup.
func newSinkLab(t *testing.T, storeOpts eventStoreOptions) *sinkLab {
	t.Helper()
	// Giữ một chỗ trong sinkLabSlots suốt test; cleanup đăng ký đầu tiên nên
	// chạy sau cùng, khi mọi container của lab đã dọn.
	sinkLabSlots <- struct{}{}
	t.Cleanup(func() { <-sinkLabSlots })
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
	defer cancel()
	bus, stop, err := startEventBroker(ctx)
	require.NoError(t, err)
	t.Cleanup(stop)
	storeOpts.network = bus.network
	return &sinkLab{bus: bus, brokers: []string{bus.addr}, store: startEventStore(t, storeOpts)}
}

// startSink chạy một Event sink mới trên broker và kho của lab; dọn khi test
// kết thúc.
func (l *sinkLab) startSink(t *testing.T) *eventSinkInstance {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
	defer cancel()
	sink, err := startEventSink(ctx, l.bus, l.store)
	if sink != nil && sink.container != nil {
		t.Cleanup(func() { _ = testcontainers.TerminateContainer(sink.container) })
		// Đăng ký sau nên chạy trước khi dọn: test đỏ thì in log của Event
		// sink (lỗi INSERT, thử lại) để biết vì sao, log không có nội dung bản
		// ghi.
		t.Cleanup(func() {
			if t.Failed() {
				t.Logf("log Event sink %s:\n%s", sink.container.GetContainerID(), logsForCleanup(sink.container))
			}
		})
	}
	require.NoError(t, err)
	return sink
}

// eventSinkInstance là một container Event sink đang chạy.
type eventSinkInstance struct {
	// container: để đọc log, ngắt và dọn.
	container testcontainers.Container
	// metricsURL: http://host:port/metrics của số đo Event sink
	// (sinkcontract.MetricsPort đã ánh xạ ra máy chạy test).
	metricsURL string
}

// startEventSink chạy Event sink bằng image edr-vector của repo (build một
// lần cho cả gói, cùng image với Event normalize) với đúng cấu hình đóng gói,
// các biến môi trường như service event-sink của Compose.
//
// Tham số:
//   - ctx:   hạn cho việc build image (lần đầu) và khởi động container.
//   - bus:   broker Event sink đọc events.norm và ghi events.norm.dlq;
//     container nối vào mạng của nó.
//   - store: kho Event sink ghi, cùng mạng với broker.
//
// Trả container (có thể khác nil dù có lỗi, để bên gọi dọn); lỗi khi build
// hỏng (kể cả vector test lúc build), Vector không khởi động hoặc không đọc
// được cổng số đo.
func startEventSink(ctx context.Context, bus eventBus, store *eventStore) (*eventSinkInstance, error) {
	return startEventSinkWithConfig(ctx, bus, store, "")
}

// startEventSinkWithConfig là startEventSink với cấu hình Vector thay thế, để
// test đổi một tuỳ chọn của event-sink.yaml mà vẫn chạy image đóng gói.
//
// Tham số:
//   - ctx, bus, store: như startEventSink.
//   - config:          nội dung YAML thay cho event-sink.yaml trong image; rỗng
//     thì chạy đúng cấu hình đóng gói.
//
// Trả như startEventSink.
func startEventSinkWithConfig(ctx context.Context, bus eventBus, store *eventStore, config string) (*eventSinkInstance, error) {
	vectorImage.once.Do(func() {
		vectorImage.id, vectorImage.err = buildVectorImage(ctx)
	})
	if vectorImage.err != nil {
		return nil, vectorImage.err
	}
	configPath := "/etc/edr/vector/event-sink.yaml"
	var files []testcontainers.ContainerFile
	if config != "" {
		// Đặt ngoài /etc/edr/vector để không đè tệp của image.
		configPath = "/tmp/event-sink-test.yaml"
		files = append(files, testcontainers.ContainerFile{
			Reader: strings.NewReader(config), ContainerFilePath: configPath, FileMode: 0o644,
		})
	}
	metricsPort := fmt.Sprintf("%d/tcp", sinkcontract.MetricsPort)
	container, err := testcontainers.Run(ctx, vectorImage.id,
		network.WithNetworkName(nil, bus.network),
		testcontainers.WithEnv(map[string]string{
			// Cùng biến Compose đặt cho service event-sink.
			// Broker testcontainers của ca xử lý dữ liệu dùng cổng plaintext riêng.
			"EDR_VECTOR_KAFKA_SECURE": "false",
			"EDR_KAFKA_USER":          "integration-test",
			"EDR_KAFKA_PASSWORD":      "integration-test-not-a-secret",
			// Hai biến CA bắt buộc của cấu hình. Kafka tắt TLS và ClickHouse
			// tạm dùng http, nên Vector không xác minh bằng CA nào; trỏ tới
			// kho CA có sẵn của image để giá trị hợp lệ.
			"EDR_KAFKA_CA_FILE":                  "/etc/ssl/certs/ca-certificates.crt",
			"EDR_CLICKHOUSE_CA_FILE":             "/etc/ssl/certs/ca-certificates.crt",
			"EDR_EVENT_SINK_KAFKA_BROKERS":       bus.internalAddr,
			"EDR_EVENT_SINK_CLICKHOUSE_ENDPOINT": "http://" + store.alias + ":8123",
			"EDR_EVENT_SINK_CLICKHOUSE_PASSWORD": store.sinkPassword,
		}),
		testcontainers.WithFiles(files...),
		testcontainers.WithCmd("event-sink", "--config", configPath),
		// Compose không công bố cổng này; test ánh xạ để đọc số đo từ ngoài.
		testcontainers.WithExposedPorts(metricsPort),
		testcontainers.WithWaitStrategy(wait.ForLog("Vector has started.").WithStartupTimeout(2*time.Minute)),
	)
	if err != nil {
		return &eventSinkInstance{container: container}, fmt.Errorf("chạy Event sink: %w", err)
	}
	endpoint, err := container.PortEndpoint(ctx, metricsPort, "http")
	if err != nil {
		return &eventSinkInstance{container: container}, fmt.Errorf("đọc cổng số đo của Event sink: %w", err)
	}
	return &eventSinkInstance{container: container, metricsURL: endpoint + "/metrics"}, nil
}

// ---- Bản ghi events.norm -------------------------------------------------------------

// sinkTestEvent dựng một sự kiện Authentication hợp lệ như Event normalize
// ghi lên events.norm (06.4 mục 3): luồng TELEMETRY, epoch của fixture, ID
// theo 06.4 mục 2.
//
// Tham số:
//   - agentID, groupID: định danh; test sinh riêng để tách dữ liệu.
//   - seq:              record_seq.
//   - receivedAt:       giờ nhận lần đầu (gần hiện tại, để TTL không xoá ngay).
//
// Trả sự kiện; giờ phát sinh trước giờ nhận một phút.
func sinkTestEvent(agentID, groupID string, seq int64, receivedAt time.Time) ocsfAuthentication {
	return ocsfAuthentication{
		CategoryUID: 3,
		ClassUID:    3002,
		TypeUID:     300201,
		ActivityID:  1,
		StatusID:    2,
		SeverityID:  1,
		Time:        receivedAt.Add(-time.Minute).UnixMilli(),
		Metadata:    ocsfMetadata{Version: "1.4.0", Product: ocsfProduct{Name: "EDR Agent", VendorName: "EDR Server"}},
		User:        ocsfUser{Name: "KT05\\administrator", UID: "S-1-0-0"},
		SrcEndpoint: &ocsfEndpoint{IP: "192.0.2.10"},
		Device:      &ocsfDevice{Hostname: "KT-05"},
		EDR: edrFields{
			EventID:    eventIDFor(agentID, goldenEpoch, 1, seq),
			AgentID:    agentID,
			GroupID:    groupID,
			Stream:     "TELEMETRY",
			QueueEpoch: goldenEpoch,
			RecordSeq:  strconv.FormatInt(seq, 10),
			ReceivedAt: receivedAt.UnixMilli(),
		},
	}
}

// normRecord đóng gói sự kiện thành bản ghi events.norm với key agent_id
// (06.4 mục 1).
func normRecord(t *testing.T, event ocsfAuthentication) *kgo.Record {
	t.Helper()
	value, err := json.Marshal(event)
	require.NoError(t, err)
	return &kgo.Record{Topic: normcontract.Topic, Key: []byte(event.EDR.AgentID), Value: value}
}

// ---- Offset của consumer group edr-event-sink --------------------------------------

// waitSinkCommitted chờ tối đa 90 giây tới khi group Event sink commit offset
// ≥ end trên events.norm. Event sink bật acknowledgements nên commit tới end
// nghĩa là mọi bản ghi trước end đã vào kho hoặc vào DLQ.
func waitSinkCommitted(t *testing.T, brokers []string, end int64) {
	t.Helper()
	waitSinkCommittedWithin(t, brokers, end, 90*time.Second)
}

// waitSinkCommittedWithin là waitSinkCommitted với hạn chờ chọn được.
func waitSinkCommittedWithin(t *testing.T, brokers []string, end int64, timeout time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	require.NoError(t, err)
	defer client.Close()
	for {
		committed := sinkCommitted(t, ctx, client)
		if committed >= end {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("Event sink chưa commit tới offset %d của %s (đang ở %d): %v",
				end, normcontract.Topic, committed, ctx.Err())
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// sinkCommittedNow trả offset group Event sink đã commit trên events.norm lúc
// gọi; -1 khi group chưa commit.
func sinkCommittedNow(t *testing.T, brokers []string) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	require.NoError(t, err)
	defer client.Close()
	return sinkCommitted(t, ctx, client)
}

// sinkCommitted hỏi broker offset group sinkcontract.ConsumerGroup đã commit
// trên partition 0 của events.norm; -1 khi chưa commit.
func sinkCommitted(t *testing.T, ctx context.Context, client *kgo.Client) int64 {
	t.Helper()
	request := kmsg.NewPtrOffsetFetchRequest()
	request.Group = sinkcontract.ConsumerGroup
	topic := kmsg.NewOffsetFetchRequestTopic()
	topic.Topic = normcontract.Topic
	topic.Partitions = []int32{0}
	request.Topics = append(request.Topics, topic)
	response, err := request.RequestWith(ctx, client)
	if err != nil {
		t.Fatalf("hỏi offset đã commit của group %s: %v", sinkcontract.ConsumerGroup, err)
	}
	if response.ErrorCode != 0 {
		t.Fatalf("hỏi offset đã commit của group %s: mã lỗi Kafka %d", sinkcontract.ConsumerGroup, response.ErrorCode)
	}
	for _, got := range response.Topics {
		for _, partition := range got.Partitions {
			if got.Topic == normcontract.Topic && partition.Partition == 0 {
				return partition.Offset
			}
		}
	}
	return -1
}

// resetSinkOffset đặt offset đã commit của group Event sink trên events.norm
// về offset, như thao tác phát lại của vận hành. Gọi khi Event sink đã dừng:
// broker chỉ nhận commit ngoài group (generation -1) khi group không còn
// thành viên, nên hàm thử lại tới khi thành viên cũ rời hẳn.
func resetSinkOffset(t *testing.T, brokers []string, offset int64) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	require.NoError(t, err)
	defer client.Close()
	for {
		request := kmsg.NewPtrOffsetCommitRequest()
		request.Group = sinkcontract.ConsumerGroup
		request.Generation = -1 // Commit ngoài group, không giả làm thành viên.
		topic := kmsg.NewOffsetCommitRequestTopic()
		topic.Topic = normcontract.Topic
		partition := kmsg.NewOffsetCommitRequestTopicPartition()
		partition.Partition = 0
		partition.Offset = offset
		topic.Partitions = append(topic.Partitions, partition)
		request.Topics = append(request.Topics, topic)
		response, err := request.RequestWith(ctx, client)
		code := int16(-1)
		if err == nil && len(response.Topics) == 1 && len(response.Topics[0].Partitions) == 1 {
			code = response.Topics[0].Partitions[0].ErrorCode
		}
		if code == 0 {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("lùi offset group %s: mã lỗi Kafka %d, lỗi %v", sinkcontract.ConsumerGroup, code, err)
		case <-time.After(time.Second):
		}
	}
}

// sinkDLQTopicEnd trả offset kế tiếp sẽ được ghi trên events.norm.dlq.
func sinkDLQTopicEnd(t *testing.T, brokers []string) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	require.NoError(t, err)
	defer client.Close()
	return topicEnd(t, ctx, client, sinkcontract.DLQTopic)
}

// sinkDLQCounters đọc số đo của Event sink và trả giá trị bộ đếm
// sinkcontract.DLQRecordsMetric của events.norm theo mã lỗi. Test dừng khi
// bộ đếm có nhãn khác error_code và source_topic.
func sinkDLQCounters(t *testing.T, sink *eventSinkInstance) map[string]float64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, sink.metricsURL, nil)
	require.NoError(t, err)
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	require.Equal(t, http.StatusOK, response.StatusCode)
	parser := expfmt.NewTextParser(model.UTF8Validation)
	families, err := parser.TextToMetricFamilies(response.Body)
	require.NoError(t, err)
	family, ok := families[sinkcontract.DLQRecordsMetric]
	require.True(t, ok, "Event sink mở bộ đếm %s", sinkcontract.DLQRecordsMetric)
	out := map[string]float64{}
	for _, metric := range family.GetMetric() {
		labels := map[string]string{}
		for _, label := range metric.GetLabel() {
			labels[label.GetName()] = label.GetValue()
		}
		require.ElementsMatch(t, []string{"error_code", "source_topic"}, mapKeys(labels), "chỉ hai nhãn có giới hạn")
		if labels["source_topic"] == normcontract.Topic {
			out[labels["error_code"]] = metric.GetCounter().GetValue()
		}
	}
	return out
}

// ---- Container -------------------------------------------------------------------------

// killContainer gửi SIGKILL cho container: tiến trình chết ngay, không chạy
// bước dừng êm (Vector commit offset khi dừng êm, nên dừng êm không dựng được
// ca "ngắt trước khi commit").
func killContainer(t *testing.T, container testcontainers.Container) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "docker", "kill", "--signal", "KILL", container.GetContainerID()).CombinedOutput() // #nosec G204 -- ID container do testcontainers cấp
	require.NoError(t, err, "docker kill: %s", output)
}

// containerStartedAt trả thời điểm container khởi động lần gần nhất (theo
// Docker), để kiểm container không bị khởi động lại.
func containerStartedAt(t *testing.T, container testcontainers.Container) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	state, err := container.State(ctx)
	require.NoError(t, err)
	require.True(t, state.Running, "container đang chạy")
	return state.StartedAt
}

// logsForCleanup đọc log của container trong t.Cleanup, khi t.Context() đã bị
// huỷ (containerLogs dùng ngữ cảnh đó); lỗi đọc thì trả mô tả lỗi.
func logsForCleanup(container testcontainers.Container) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	reader, err := container.Logs(ctx)
	if err != nil {
		return "không đọc được log: " + err.Error()
	}
	defer func() { _ = reader.Close() }()
	logs, err := io.ReadAll(reader)
	if err != nil {
		return "không đọc được log: " + err.Error()
	}
	return string(logs)
}

// waitContainerLog chờ tới khi log của container chứa text.
func waitContainerLog(t *testing.T, container testcontainers.Container, text string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		logs := containerLogs(t, container)
		if strings.Contains(logs, text) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("log không có %q sau %s:\n%s", text, timeout, logs)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// ---- Đọc kho ------------------------------------------------------------------------------

// refreshEndpoint đọc lại cổng HTTP đã ánh xạ sau khi container khởi động
// lại (Docker cấp cổng host mới).
func (s *eventStore) refreshEndpoint(ctx context.Context) error {
	endpoint, err := s.container.PortEndpoint(ctx, "8123/tcp", "http")
	if err != nil {
		return err
	}
	s.httpURL = endpoint
	return nil
}

// countRows trả số dòng vật lý và số ID logic (event_id khác nhau) của
// agentID trong edr.events.
func (s *eventStore) countRows(t *testing.T, agentID string) (physical, logical int) {
	t.Helper()
	out := s.queryAsAdmin(t, fmt.Sprintf(
		"SELECT count(), uniqExact(event_id) FROM edr.events WHERE agent_id = '%s' FORMAT TSV", agentID))
	_, err := fmt.Sscanf(strings.TrimSpace(out), "%d\t%d", &physical, &logical)
	require.NoError(t, err, out)
	return physical, logical
}

// insertBlocks trả số khối INSERT đã ghi dòng của agentID: materialized
// view đặt cùng ingest_time cho mọi dòng của một khối (06.4 mục 5), nên số
// giá trị ingest_time khác nhau là số khối (hai khối cùng mili giây đếm một).
func (s *eventStore) insertBlocks(t *testing.T, agentID string) int {
	t.Helper()
	out := s.queryAsAdmin(t, fmt.Sprintf(
		"SELECT uniqExact(ingest_time) FROM edr.events WHERE agent_id = '%s' FORMAT TSV", agentID))
	blocks, err := strconv.Atoi(strings.TrimSpace(out))
	require.NoError(t, err, out)
	return blocks
}

// waitPhysicalRows chờ tới khi edr.events có ít nhất want dòng vật lý của
// agentID, hỏi mỗi 50 ms (nhanh, để ca ngắt kịp trước chu kỳ commit).
func (s *eventStore) waitPhysicalRows(t *testing.T, agentID string, want int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		physical, _ := s.countRows(t, agentID)
		if physical >= want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("kho có %d dòng của %s sau %s, cần %d", physical, agentID, timeout, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// replaceUsers thay users.d của kho như người vận hành sửa tệp. ClickHouse tự
// nạp lại users.d khi thời điểm sửa của tệp đổi; CopyToContainer giữ thời
// điểm sửa cũ, nên chạm tệp bằng root để có thời điểm mới.
//
// Tham số:
//   - t:     test đang chạy; lỗi chép hay chạm tệp làm test dừng.
//   - users: nội dung mới của edr-users.xml.
func (s *eventStore) replaceUsers(t *testing.T, users string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	const usersPath = "/etc/clickhouse-server/users.d/edr-users.xml"
	require.NoError(t, s.container.CopyToContainer(ctx, []byte(users), usersPath, 0o644))
	code, _, err := s.container.Exec(ctx, []string{"touch", usersPath}, tcexec.WithUser("0"))
	require.NoError(t, err)
	require.Zero(t, code, "chạm users.d")
}

// waitSinkInsertGrant chờ tới khi ClickHouse đã nạp users.d mới: tài khoản
// Event sink có (want true) hoặc không có (want false) quyền INSERT trên
// edr.events_raw. Đọc bằng SHOW GRANTS của chính tài khoản đó.
func (s *eventStore) waitSinkInsertGrant(t *testing.T, want bool) {
	t.Helper()
	require.Eventually(t, func() bool {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		grants, err := s.query(ctx, eventstorecontract.EventSinkUser, s.sinkPassword, "SHOW GRANTS")
		return err == nil && strings.Contains(grants, "INSERT ON edr.events_raw") == want
	}, 60*time.Second, 500*time.Millisecond, "ClickHouse nạp lại users.d (INSERT = %v)", want)
}

// sinkHTTPServerErrors cộng mọi phản hồi HTTP 5xx Event sink nhận từ
// ClickHouse (vector_http_client_responses_total), số đo Tình trạng thu thập
// dùng cho chuỗi lỗi đích (LLD 9.1 mục 5.2).
func sinkHTTPServerErrors(t *testing.T, sink *eventSinkInstance) float64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, sink.metricsURL, nil)
	require.NoError(t, err)
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	parser := expfmt.NewTextParser(model.UTF8Validation)
	families, err := parser.TextToMetricFamilies(response.Body)
	require.NoError(t, err)
	total := 0.0
	for _, metric := range families["vector_http_client_responses_total"].GetMetric() {
		for _, label := range metric.GetLabel() {
			if label.GetName() == "status" && strings.HasPrefix(label.GetValue(), "5") {
				total += metric.GetCounter().GetValue()
			}
		}
	}
	return total
}
