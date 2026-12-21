package integration

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Lệnh protection của Agent giả lập (ticket 20 Phase 2, mốc 2B) gửi một cảnh
// báo tại máy trên luồng ALERT và ba bản ghi lịch sử bảo vệ (ScanReport,
// QuarantineEvent, TamperEvent) trên luồng SCAN qua cùng phiên mTLS với
// telemetry, để lab Compose kiểm hai luồng này tới Web Console qua HTTPS.
// Quan sát qua mốc Agent đã lưu sau Ack và envelope trên agent.events.raw,
// agent.scan (seam 2): ALERT đi topic sự kiện, SCAN đi topic riêng. Chạy lại
// không xếp thêm số nào và không ghi lại lên bus.
func TestProtectionCommandSendsAlertAndScanHistory(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	l := startLab(t)
	st := openState(t)
	cfg := l.simConfig(l.createToken(t, 1))

	sent, err := agentsim.RunProtection(ctx, cfg, st)
	require.NoError(t, err)
	require.EqualValues(t, 1, sent.AlertAckedSeq, "một cảnh báo tại máy")
	require.EqualValues(t, 3, sent.ScanAckedSeq, "ba bản ghi lịch sử bảo vệ")
	require.Len(t, sent.QueueEpoch, uplinkcontract.QueueEpochBytes)

	alerts, scans, err := agentsim.ProtectionRecords()
	require.NoError(t, err)
	envelopes := rawEnvelopes(t, sent.AgentID)
	require.Len(t, envelopes, 1, "chỉ cảnh báo tại máy đi agent.events.raw")
	requireStreamEnvelope(t, envelopes[0], sent.QueueEpoch, uplink.Stream_STREAM_ALERT, uplinkcontract.AlertPayloadV1, alerts)
	onScan := scanEnvelopes(t, sent.AgentID)
	require.Len(t, onScan, 1, "lịch sử bảo vệ đi agent.scan")
	requireStreamEnvelope(t, onScan[0], sent.QueueEpoch, uplink.Stream_STREAM_SCAN, uplinkcontract.ScanPayloadV1, scans)

	again, err := agentsim.RunProtection(ctx, cfg, st)
	require.NoError(t, err)
	require.Equal(t, sent, again, "số đã Ack không được xếp lại")
	require.Len(t, rawEnvelopes(t, sent.AgentID), 1, "không ghi lại cảnh báo")
	require.Len(t, scanEnvelopes(t, sent.AgentID), 1, "không ghi lại lịch sử bảo vệ")
}

// requireStreamEnvelope kiểm một envelope chứa đúng một lô của luồng stream,
// bắt đầu từ số 1, với byte từng phần tử giữ nguyên như Agent xếp hàng.
//
// Tham số:
//   - t:        test đang chạy.
//   - envelope: envelope đọc từ bus.
//   - epoch:    queue_epoch Agent báo sau khi gửi.
//   - stream:   luồng mong đợi (ALERT hoặc SCAN).
//   - version:  payload_version của kiểu lô trên luồng đó.
//   - elements: byte mong đợi của từng phần tử, theo thứ tự số.
func requireStreamEnvelope(t *testing.T, envelope *rawv1.RawUplinkBatch, epoch []byte, stream uplink.Stream, version uint32, elements [][]byte) {
	t.Helper()
	require.Equal(t, epoch, envelope.GetQueueEpoch())
	batch := envelope.GetBatch()
	require.Equal(t, stream, batch.GetStream())
	require.Equal(t, version, batch.GetPayloadVersion())
	require.EqualValues(t, 1, batch.GetFirstSeq())
	require.EqualValues(t, len(elements), batch.GetCount())
	got, err := uplinkcontract.SplitElements(batch.GetPayload())
	require.NoError(t, err)
	require.Equal(t, elements, got)
}

// scanEnvelopes đọc các envelope của Agent agentID trên agent.scan, như
// rawEnvelopes làm với agent.events.raw (đọc thẳng partition, không vào
// consumer group).
//
// Tham số:
//   - t:       test đang chạy; lỗi đọc hay giải mã làm test dừng.
//   - agentID: Agent cần lọc; cũng là key Kafka Gateway đặt.
//
// Trả các envelope của Agent đó theo thứ tự offset.
func scanEnvelopes(t *testing.T, agentID string) []*rawv1.RawUplinkBatch {
	t.Helper()
	records := readTopic(t, eventBrokers, rawcontract.ScanTopic, agentID, 0)
	out := make([]*rawv1.RawUplinkBatch, 0, len(records))
	for _, record := range records {
		envelope := &rawv1.RawUplinkBatch{}
		require.NoError(t, proto.Unmarshal(record.Value, envelope))
		out = append(out, envelope)
	}
	return out
}
