package integration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Agent giả lập có khu cách ly nối vào Gateway thật (LLD 9.4 mục 8.1): Gateway nói nhận bản kê nên Agent gửi bản kê trống
// ngay sau khi mở phiên, trong lô SCAN payload_version 2. Rồi người dùng mở một tệp xấu: sự kiện cách ly đi lô phiên bản
// 1, cảnh báo mang mã mục cách ly, và Gateway xác nhận cả ba rồi ghi lên bus.
func TestAgentFilesReachBus(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	cfg := l.simConfig("")
	cfg.Commands = &agentsim.CommandSupport{Scan: func(ctx context.Context, req agentsim.ScanRequest) (agentsim.ScanOutcome, error) {
		disk, err := req.Disk(ctx)
		return agentsim.ScanOutcome{ScanID: "S1", NumFiles: disk.Files, NumDetections: disk.Detections}, err
	}}
	cfg.Policy = &agentsim.PolicySupport{}
	cfg.Files = &agentsim.FileSupport{}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- agentsim.Hold(ctx, cfg, id, st, nil) }()
	acked := func(stream uplink.Stream, seq int64) {
		t.Helper()
		require.Eventually(t, func() bool {
			progress, err := st.Progress(ctx, stream)
			return err == nil && progress.AckedSeq == seq
		}, sessionTimeout, 20*time.Millisecond, "chờ mốc %d của luồng %s", seq, stream)
	}
	acked(uplink.Stream_STREAM_SCAN, 1)

	_, err := st.PutFile(ctx, agentsim.DiskFile{Path: `C:\KeToan\bin\hoadon.dll`, Content: []byte("x"), Detection: "LabTrojan"})
	require.NoError(t, err)
	opened, err := st.OpenFile(ctx, `C:\KeToan\bin\hoadon.dll`)
	require.NoError(t, err)
	require.Equal(t, agentsim.AccessQuarantined, opened.Result)
	acked(uplink.Stream_STREAM_SCAN, 2)
	acked(uplink.Stream_STREAM_ALERT, 1)
	cancel()
	require.NoError(t, <-done)

	var scans []*scanv1.ScanItemV1
	for _, e := range append(scanEnvelopes(t, id.AgentID), rawEnvelopes(t, id.AgentID)...) { // SCAN đi topic riêng.
		b := e.GetBatch()
		switch b.GetStream() {
		case uplink.Stream_STREAM_SCAN:
			var batch scanv1.ScanBatchV1
			require.NoError(t, proto.Unmarshal(b.GetPayload(), &batch))
			require.Len(t, batch.GetEvents(), 1)
			version := uint32(uplinkcontract.ScanPayloadV1)
			if batch.GetEvents()[0].GetQuarantineInventory() != nil {
				version = uplinkcontract.ScanPayloadV2
			}
			require.Equal(t, version, b.GetPayloadVersion())
			scans = append(scans, batch.GetEvents()[0])
		case uplink.Stream_STREAM_ALERT:
			var batch uplink.AlertBatchV1
			require.NoError(t, proto.Unmarshal(b.GetPayload(), &batch))
			require.Equal(t, opened.ItemID, batch.GetEvents()[0].GetFinding().GetQuarantineItemId())
		}
	}
	require.Len(t, scans, 2)
	require.NotNil(t, scans[0].GetQuarantineInventory())
	require.Equal(t, opened.ItemID, scans[1].GetQuarantineEvent().GetItemId())
}
