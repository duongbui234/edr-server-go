package integration

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/agentcommandcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// startLastScans chạy consumer agent.scan của Agent Management trên broker của
// b. Trả registry chứa số đo.
func (b *resultBus) startLastScans(t *testing.T) *prometheus.Registry {
	t.Helper()
	registry := prometheus.NewRegistry()
	metrics, err := agentmanagement.NewCommandMetrics(registry)
	require.NoError(t, err)
	consumer, err := agentmanagement.NewLastScanConsumer(sharedDB, agentmanagement.CommandConsumerOptions{
		Brokers: []string{b.broker}, Topic: rawcontract.ScanTopic, Group: agentcommandcontract.ScanGroup,
		LeaveTimeout: 5 * time.Second, Now: time.Now, Log: slog.New(slog.DiscardHandler), Metrics: metrics,
		Audit: audit.New(mtls.AgentManagement, slog.New(slog.DiscardHandler), registry), // Ghi tin gỡ; bắt buộc với consumer này.
	})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); consumer.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	return registry
}

// sendScans ghi một lô SCAN như Gateway ghi: không header, key là agent_id.
//
// Tham số:
//   - at:    giờ server giữ chỗ lô.
//   - first: số của phần tử đầu.
func (b *resultBus) sendScans(t *testing.T, agentID string, at time.Time, first int64, items ...*scanv1.ScanItemV1) {
	t.Helper()
	payload, err := proto.Marshal(&scanv1.ScanBatchV1{Events: items})
	require.NoError(t, err)
	value, err := proto.Marshal(&rawv1.RawUplinkBatch{
		AgentId: agentID, GroupId: uuid.NewString(), FirstReceivedTimeUnixMs: at.UnixMilli(), QueueEpoch: newQueueEpoch(),
		Batch: &uplink.UplinkBatch{Stream: uplink.Stream_STREAM_SCAN, FirstSeq: first, Count: uint32(len(items)), PayloadVersion: 1, Payload: payload}, // #nosec G115 -- vài phần tử
	})
	require.NoError(t, err)
	b.sendRawScan(t, agentID, value)
}

// sendRawScan ghi byte tuỳ ý lên agent.scan, để thử lô hỏng.
func (b *resultBus) sendRawScan(t *testing.T, key string, value []byte) {
	t.Helper()
	require.NoError(t, b.kafka.ProduceSync(t.Context(), &kgo.Record{Topic: rawcontract.ScanTopic, Key: []byte(key), Value: value}).FirstErr())
}

// scanItem dựng một báo cáo quét xong lúc at; at bằng 0 nghĩa là Agent không báo giờ.
func scanItem(at time.Time, report *scanv1.ScanReport) *scanv1.ScanItemV1 {
	item := &scanv1.ScanItemV1{Body: &scanv1.ScanItemV1_ScanReport{ScanReport: report}}
	if !at.IsZero() {
		item.EventTimeUnixMs = at.UnixMilli()
	}
	return item
}

// lastScan đọc lần quét gần nhất trên hồ sơ Máy của bản cài agentID.
func (l *commandLab) lastScan(t *testing.T, agentID string) *am.LastScan {
	t.Helper()
	var machineID string
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `SELECT machine_id FROM agent WHERE agent_id = $1`, agentID).Scan(&machineID))
	out, err := l.admin.GetMachine(t.Context(), &am.GetMachineRequest{Actor: commandActor("read_only"), MachineId: machineID})
	require.NoError(t, err)
	return out.GetLastScan()
}

// awaitLastScan chờ lần quét gần nhất có đúng files tệp.
func (l *commandLab) awaitLastScan(t *testing.T, agentID string, files uint64) *am.LastScan {
	t.Helper()
	var got *am.LastScan
	require.Eventually(t, func() bool {
		got = l.lastScan(t, agentID)
		return got.GetNumFiles() == files
	}, 20*time.Second, 50*time.Millisecond)
	return got
}

// TestLastScanKeepsNewestReport: trang Máy luôn hiện báo cáo mới nhất dù bản tin
// trùng, tới muộn, thiếu giờ hay hỏng; Agent bản cũ không báo nguồn vẫn được tính;
// mã lệnh của Máy khác không được dẫn tới (LLD 9.3 mục 6.4).
func TestLastScanKeepsNewestReport(t *testing.T) {
	t.Parallel()
	bus := startResultBus(t)
	createTopic(t, bus.broker, rawcontract.ScanTopic)
	l := startCommandLab(t)
	ids, _ := l.scanAgents(t, 3)
	own, foreign := l.createScan(t, ids[0]), l.createScan(t, ids[1])
	require.Nil(t, l.lastScan(t, ids[0]))

	now := time.Now().UTC().Truncate(time.Millisecond)
	old := &scanv1.ScanReport{ScanId: "S1", NumFiles: 10} // Agent bản cũ: không có nguồn.
	bus.sendScans(t, ids[0], now.Add(-3*time.Hour), 5, scanItem(now.Add(-4*time.Hour), old))
	registry := bus.startLastScans(t) // Chạy sau khi có bản tin: lần đầu phải đọc từ đầu topic.
	first := l.awaitLastScan(t, ids[0], 10)
	require.Equal(t, "unknown", first.GetSource())
	require.Equal(t, now.Add(-4*time.Hour), first.GetFinishedAt().AsTime())

	// Một lô có hai báo cáo và một sự kiện cách ly: báo cáo sau cùng thắng.
	bus.sendScans(t, ids[0], now.Add(-2*time.Hour), 6,
		scanItem(now.Add(-2*time.Hour), &scanv1.ScanReport{ScanId: "S2", NumFiles: 20, Source: scanv1.ScanSource_SCAN_SOURCE_COMMAND, CommandId: foreign}),
		scanItem(now.Add(-2*time.Hour), &scanv1.ScanReport{ScanId: "S3", NumFiles: 30, NumDetections: 2, Source: scanv1.ScanSource_SCAN_SOURCE_COMMAND, CommandId: own}),
		&scanv1.ScanItemV1{EventTimeUnixMs: now.UnixMilli(), Body: &scanv1.ScanItemV1_QuarantineEvent{QuarantineEvent: &scanv1.QuarantineEvent{ItemId: "Q1"}}})
	byCommand := l.awaitLastScan(t, ids[0], 30)
	require.Equal(t, "command", byCommand.GetSource())
	require.Equal(t, own, byCommand.GetCommandId())
	require.EqualValues(t, 2, byCommand.GetNumDetections())

	// Bản muộn, bản trùng và các lô hỏng không đổi gì và không giữ hàng.
	bus.sendScans(t, ids[0], now.Add(-3*time.Hour), 5, scanItem(now, old))
	bus.sendRawScan(t, ids[0], []byte("không phải protobuf"))
	bus.sendScans(t, uuid.NewString(), now, 1, scanItem(now, old)) // Bản cài database không biết.
	bus.sendScans(t, ids[1], now, 1, scanItem(now.Add(time.Hour), &scanv1.ScanReport{ScanId: "S4", NumFiles: 40, Source: scanv1.ScanSource_SCAN_SOURCE_COMMAND, CommandId: own}))
	future := l.awaitLastScan(t, ids[1], 40)
	require.Empty(t, future.GetCommandId(), "lệnh của Máy khác")
	require.Equal(t, now, future.GetFinishedAt().AsTime(), "đồng hồ Máy nhanh thì kẹp về giờ nhận")
	require.EqualValues(t, 30, l.lastScan(t, ids[0]).GetNumFiles())
	require.Equal(t, 1, commandMetric(t, registry, "edr_agent_command_records_skipped_total", "INVALID_PAYLOAD"))
	require.Equal(t, 1, commandMetric(t, registry, "edr_agent_command_records_skipped_total", "invalid"))

	bus.sendScans(t, ids[2], now, 1, scanItem(time.Time{}, &scanv1.ScanReport{ScanId: "S5", NumFiles: 50, Source: scanv1.ScanSource_SCAN_SOURCE_SCHEDULE, CommandId: "không phải UUID"}))
	noTime := l.awaitLastScan(t, ids[2], 50)
	require.Equal(t, "schedule", noTime.GetSource())
	require.Equal(t, now, noTime.GetFinishedAt().AsTime(), "thiếu giờ thì lấy giờ nhận, không phải năm 1970")
}
