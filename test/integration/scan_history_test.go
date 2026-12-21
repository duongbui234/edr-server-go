package integration

import (
	"encoding/hex"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	raw "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	scan "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/dlq"
	"github.com/duongbui234/edr-server-go/internal/eventsearch"
)

// TestScanHistoryUplink kiểm bản ghi SCAN đi qua phiên mTLS, mốc chỉ tiến
// sau khi ghi broker và lô gửi lại sau Ack không được ghi lần hai.
func TestScanHistoryUplink(t *testing.T) {
	requireEventNormalize(t)
	stores := requireEventSink(t)
	writer := &controlledWriter{}
	l := startLabWith(t, labOptions{rawWriter: writer.wrap})
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	session := openSession(t, l, id, st)
	payload, err := proto.Marshal(&scan.ScanBatchV1{Events: scanHistoryFixture(time.Now().UnixMilli())})
	require.NoError(t, err)

	send := func(first int64, version, count uint32, payload []byte) *uplink.GatewayFrame {
		t.Helper()
		frame := batchFrame(first, count, payload)
		frame.GetBatch().Stream = uplink.Stream_STREAM_SCAN
		frame.GetBatch().PayloadVersion = version
		reply, err := session.Send(frame)
		require.NoError(t, err)
		return reply
	}
	require.Equal(t, uplink.RejectCode_REJECT_CODE_UNSUPPORTED_VERSION, send(1, 2, 3, payload).GetReject().GetCode())
	require.Equal(t, uplink.RejectCode_REJECT_CODE_INVALID_BATCH, send(1, 1, 2, payload).GetReject().GetCode())
	writer.once(failBeforeBroker)
	require.Equal(t, uplink.RejectCode_REJECT_CODE_RETRY_LATER, send(1, 1, 3, payload).GetReject().GetCode())
	require.Empty(t, readTopic(t, eventBrokers, rawcontract.ScanTopic, id.AgentID, 0), "lỗi trước khi ghi không được tạo envelope")
	received := send(1, 1, 3, payload).GetAck().GetReceived()
	require.Equal(t, uplink.Stream_STREAM_SCAN, received.GetStream())
	require.EqualValues(t, 3, received.GetAckedSeq())
	require.EqualValues(t, 3, send(1, 1, 3, payload).GetAck().GetReceived().GetAckedSeq())
	require.Empty(t, rawEnvelopes(t, id.AgentID), "lô SCAN không đi topic telemetry")
	records := readTopic(t, eventBrokers, rawcontract.ScanTopic, id.AgentID, 0)
	require.Len(t, records, 1)
	var envelope raw.RawUplinkBatch
	require.NoError(t, proto.Unmarshal(records[0].Value, &envelope))
	require.Equal(t, id.AgentID, envelope.GetAgentId())
	require.Equal(t, queueEpochOf(t, st), envelope.GetQueueEpoch())
	require.Equal(t, uplink.Stream_STREAM_SCAN, envelope.GetBatch().GetStream())
	require.EqualValues(t, 1, envelope.GetBatch().GetFirstSeq())
	require.Equal(t, payload, envelope.GetBatch().GetPayload())

	// Tiếp tục từ broker qua hai Vector tới API đọc của Event Search.
	receipt := time.UnixMilli(envelope.GetFirstReceivedTimeUnixMs()).UTC()
	awaitScanHistoryRows(t, eventBrokers, id.AgentID, 3)
	rows := stores.store.storedRows(t, id.AgentID)
	require.Len(t, rows, 3)
	for _, row := range rows {
		require.Equal(t, "SCAN", row.Stream)
		require.Equal(t, receipt.Add(90*24*time.Hour), row.expiresAt(t))
	}
	now := receipt.Add(time.Minute)
	search, err := eventsearch.NewServer(stores.store.httpURL, stores.store.searchPassword, func() time.Time { return now }, 5*time.Second, nil, nil)
	require.NoError(t, err)
	req := scanReadRequest(envelope.GetGroupId())
	for _, want := range []struct {
		class uint32
		json  string
	}{
		{6007, `"scan":{"type_id":0,"uid":"S1"}`},
		{7002, `"file":{"name":"a.txt","type_id":1}`},
		{2004, `"edr":{"tamper_process_id":81,"tamper_type":"synthetic"}`},
	} {
		req.Query = &es.ReadEventsRequest_Filters{Filters: &es.EventFilters{AgentId: id.AgentID, ClassUid: want.class}}
		list, err := search.ReadEvents(t.Context(), req)
		require.NoError(t, err)
		require.Len(t, list.GetItems(), 1)
		req.Query = &es.ReadEventsRequest_EventId{EventId: list.GetItems()[0].GetEventId()}
		detail, err := search.ReadEvents(t.Context(), req)
		require.NoError(t, err)
		require.Len(t, detail.GetItems(), 1)
		require.Contains(t, string(detail.GetItems()[0].GetOcsfJson()), want.json)
	}

	// SCAN đúng khuôn dạng protobuf nhưng thiếu dữ liệu bắt buộc đi DLQ.
	bad := scanHistoryFixture(now.UnixMilli())[:1]
	bad[0].GetScanReport().ScanId = ""
	badPayload, err := proto.Marshal(&scan.ScanBatchV1{Events: bad})
	require.NoError(t, err)
	require.EqualValues(t, 4, send(4, 1, 1, badPayload).GetAck().GetReceived().GetAckedSeq())
	var rejected []*kgo.Record
	require.Eventually(t, func() bool {
		rejected = readTopic(t, eventBrokers, normcontract.ScanDLQTopic, id.AgentID, 0)
		return len(rejected) == 1
	}, 30*time.Second, 200*time.Millisecond)
	require.Empty(t, readTopic(t, eventBrokers, normcontract.DLQTopic, id.AgentID, 0))
	require.Equal(t, "INVALID_SCAN_EVENT", recordHeaders(t, rejected[0])[normcontract.HeaderErrorCode])
	replay, err := dlq.Plan(rejected[0])
	require.NoError(t, err)
	require.Equal(t, rawcontract.ScanTopic, replay.Destination)
	require.EqualValues(t, 4, replay.FirstSeq)
	require.Equal(t, eventIDFor(id.AgentID, hex.EncodeToString(envelope.GetQueueEpoch()), 3, 4), replay.EventID)
	onBus := readTopic(t, eventBrokers, rawcontract.ScanTopic, id.AgentID, 0)
	require.Len(t, onBus, 2)
	require.Equal(t, onBus[1].Value, rejected[0].Value, "DLQ giữ nguyên byte envelope")

}

// scanHistoryFixture trả ba bản ghi tổng hợp, với giờ phát sinh do test cấp.
// Các ID chỉ thuộc lab, nội dung mô tả các kết quả Agent đã quan sát.
func scanHistoryFixture(at int64) []*scan.ScanItemV1 {
	return []*scan.ScanItemV1{
		{EventTimeUnixMs: at, Body: &scan.ScanItemV1_ScanReport{ScanReport: &scan.ScanReport{
			ScanId: "S1", NumFiles: 12, NumDetections: 1,
		}}},
		{EventTimeUnixMs: at, Body: &scan.ScanItemV1_QuarantineEvent{QuarantineEvent: &scan.QuarantineEvent{
			ItemId: "Q1", FileName: "a.txt", OperationId: "Q1-OP1",
			Action: scan.QuarantineEvent_ACTION_ISOLATE, Outcome: scan.QuarantineEvent_OUTCOME_SUCCESS,
		}}},
		{EventTimeUnixMs: at, Body: &scan.ScanItemV1_TamperEvent{TamperEvent: &scan.TamperEvent{
			FindingId: "T1", TamperType: "synthetic", ProcessId: 81,
		}}},
	}
}

// awaitScanHistoryRows dùng key Agent để đợi Vector ghi đúng số bản ghi
// lên topic chuẩn hoá rồi xác nhận đã ghi kho qua offset consumer Event sink.
func awaitScanHistoryRows(t *testing.T, brokers []string, agentID string, want int) {
	t.Helper()
	var records []*kgo.Record
	require.Eventually(t, func() bool {
		records = readTopic(t, brokers, normcontract.Topic, agentID, 0)
		return len(records) == want
	}, 30*time.Second, 200*time.Millisecond)
	waitSinkCommitted(t, brokers, records[len(records)-1].Offset+1)
}

// scanReadRequest mô phỏng Actor chỉ đọc do Gateway cấp cho đúng nhóm và ảnh
// chụp phạm vi chặn đầy đủ do Agent Management trả.
func scanReadRequest(group string) *es.ReadEventsRequest {
	return &es.ReadEventsRequest{
		Actor: &am.AdminActor{UserId: uuid.NewString(), Role: "read_only", Ip: "127.0.0.1", GroupIds: []string{group}},
		Holds: &am.GetUplinkHoldsResponse{Complete: true},
	}
}

// TestScanHistoryRetentionReplay đưa telemetry và lịch sử qua cùng Vector
// và ClickHouse. Đồng hồ đọc đi qua hạn ngay cả khi kho vẫn còn dòng vật lý.
func TestScanHistoryRetentionReplay(t *testing.T) {
	sink := startSinkLab(t, eventStoreOptions{retention: map[string]string{
		"EDR_EVENT_STORE_RETENTION_TELEMETRY_SECONDS": "120",
		"EDR_EVENT_STORE_RETENTION_SCAN_SECONDS":      "300",
	}})
	normalizer, err := startEventNormalize(t.Context(), sink.bus)
	require.NoError(t, err)
	t.Cleanup(func() { _ = testcontainers.TerminateContainer(normalizer.container) })
	agentID, group := uuid.NewString(), uuid.NewString()
	receipt := time.Now().UTC().Truncate(time.Millisecond)
	epoch, err := hex.DecodeString(goldenEpoch)
	require.NoError(t, err)
	telemetry, err := agentsim.KT05Records(kt05Seed)
	require.NoError(t, err)

	normal := rawEnvelope(agentID, group, "SCAN-Lab", epoch, receipt.UnixMilli(), 1, telemetry[:1])
	scanBatch := proto.CloneOf(normal)
	scanBatch.Batch.Stream = uplink.Stream_STREAM_SCAN
	scanBatch.Batch.Count = 3
	scanBatch.Batch.Payload, err = proto.Marshal(&scan.ScanBatchV1{Events: scanHistoryFixture(receipt.UnixMilli())})
	require.NoError(t, err)

	// Ghi lại chính byte envelope nguồn, như phát lại offset (giữ nguyên giờ nhận).
	publish := func(topic string, envelope *raw.RawUplinkBatch) {
		t.Helper()
		data, err := proto.Marshal(envelope)
		require.NoError(t, err)
		produceTo(t, sink.brokers, &kgo.Record{Topic: topic, Key: []byte(agentID), Value: data})
	}
	publish(rawcontract.Topic, normal)
	publish(rawcontract.ScanTopic, scanBatch)
	awaitScanHistoryRows(t, sink.brokers, agentID, 4)
	now := receipt.Add(time.Minute)
	const skew = 5 * time.Second
	search, err := eventsearch.NewServer(sink.store.httpURL, sink.store.searchPassword, func() time.Time { return now }, skew, nil, nil)
	require.NoError(t, err)
	req := scanReadRequest(group)
	readList := func() []*es.EventItem {
		t.Helper()
		req.Query = &es.ReadEventsRequest_Filters{Filters: &es.EventFilters{AgentId: agentID, TimeBasis: "received"}}
		out, err := search.ReadEvents(t.Context(), req)
		require.NoError(t, err)
		return out.GetItems()
	}
	require.Len(t, readList(), 4)
	now = receipt.Add(120*time.Second - skew)
	beforeReplay := readList()
	require.Len(t, beforeReplay, 3, "cùng giờ nhận, telemetry ẩn trước SCAN")

	publish(rawcontract.ScanTopic, scanBatch)
	awaitScanHistoryRows(t, sink.brokers, agentID, 7)
	afterReplay := readList()
	require.Equal(t, beforeReplay, afterReplay, "phát lại trước hạn giữ ID, giờ nhận và lần ghi đầu")

	now = receipt.Add(300*time.Second - skew - time.Millisecond)
	require.Len(t, readList(), 3, "vẫn đọc được sát trước ngưỡng hết hạn")
	// Ticket 18: đọc ngay trước khi dọn vật lý, kể cả bằng ID. Đường đọc theo
	// ID có truy vấn riêng nên kiểm riêng ở cùng mốc sát ngưỡng.
	for _, item := range beforeReplay {
		req.Query = &es.ReadEventsRequest_EventId{EventId: item.GetEventId()}
		out, err := search.ReadEvents(t.Context(), req)
		require.NoError(t, err, "đọc %s bằng ID sát trước ngưỡng hết hạn", item.GetEventId())
		require.Equal(t, item.GetEventId(), out.GetItems()[0].GetEventId())
	}
	now = now.Add(time.Millisecond)
	require.Empty(t, readList(), "tới ngưỡng, lịch sử đã bị ẩn")
	publish(rawcontract.ScanTopic, scanBatch)
	awaitScanHistoryRows(t, sink.brokers, agentID, 10)
	require.Empty(t, readList(), "phát lại sau hạn đọc không làm sống lại sự kiện")
	for _, item := range beforeReplay {
		req.Query = &es.ReadEventsRequest_EventId{EventId: item.GetEventId()}
		out, err := search.ReadEvents(t.Context(), req)
		require.Equal(t, codes.NotFound, status.Code(err))
		require.Nil(t, out)
	}
	// Đối chiếu kho để chứng minh lần đọc đã ẩn dữ liệu trước khi dọn vật lý.
	rows := sink.store.storedRows(t, agentID)
	require.GreaterOrEqual(t, len(rows), 9)
	for _, row := range rows {
		if row.Stream == "SCAN" {
			require.Equal(t, receipt.Add(300*time.Second), row.expiresAt(t))
		}
	}
}
