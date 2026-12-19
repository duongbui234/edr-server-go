package integration

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	raw "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	scan "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
)

// TestScanHistoryUplink kiểm bản ghi SCAN đi qua phiên mTLS, mốc chỉ tiến
// sau khi ghi broker và lô gửi lại sau Ack không được ghi lần hai.
func TestScanHistoryUplink(t *testing.T) {
	writer := &controlledWriter{}
	l := startLabWith(t, labOptions{rawWriter: writer.wrap})
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	session := openSession(t, l, id, st)
	payload, err := proto.Marshal(&scan.ScanBatchV1{Events: scanHistoryFixture(time.Now().UnixMilli())})
	require.NoError(t, err)

	send := func(version, count uint32, payload []byte) *uplink.GatewayFrame {
		t.Helper()
		frame := batchFrame(1, count, payload)
		frame.GetBatch().Stream = uplink.Stream_STREAM_SCAN
		frame.GetBatch().PayloadVersion = version
		reply, err := session.Send(frame)
		require.NoError(t, err)
		return reply
	}
	require.Equal(t, uplink.RejectCode_REJECT_CODE_UNSUPPORTED_VERSION, send(2, 3, payload).GetReject().GetCode())
	require.Equal(t, uplink.RejectCode_REJECT_CODE_INVALID_BATCH, send(1, 2, payload).GetReject().GetCode())
	writer.once(failBeforeBroker)
	require.Equal(t, uplink.RejectCode_REJECT_CODE_RETRY_LATER, send(1, 3, payload).GetReject().GetCode())
	require.Empty(t, readTopic(t, eventBrokers, rawcontract.ScanTopic, id.AgentID, 0), "lỗi trước khi ghi không được tạo envelope")
	received := send(1, 3, payload).GetAck().GetReceived()
	require.Equal(t, uplink.Stream_STREAM_SCAN, received.GetStream())
	require.EqualValues(t, 3, received.GetAckedSeq())
	require.EqualValues(t, 3, send(1, 3, payload).GetAck().GetReceived().GetAckedSeq())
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
