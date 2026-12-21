package integration

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// Lệnh kt05-plan của lab (ticket 14 Phase 2) chạy ca "Mất Ack sau khi lưu
// mốc" của kế hoạch mục 4 trên dải nghiệm thu: gửi 1–41, gửi 42–44 rồi bỏ Ack
// sau khi server đã lưu mốc 44, xếp thêm 45–50. Lần chạy sau đọc mốc 44 qua
// HelloResult và chỉ gửi 45–50; bus có đúng ba envelope, 42–44 không bị ghi
// lại. Quan sát qua HelloResult và envelope trên agent.events.raw (seam 2).
func TestPlanLostAckResendsOnlyUnconfirmed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	l := startLab(t)
	st := openState(t)
	cfg := l.simConfig(l.createToken(t, 1))

	sent, err := agentsim.RunPlan(ctx, cfg, st, 41, false)
	require.NoError(t, err)
	require.EqualValues(t, 41, sent.Flush.AckedSeq)

	dropped, err := agentsim.RunPlan(ctx, cfg, st, 44, true)
	require.NoError(t, err)
	require.Equal(t, agentsim.PlanReport{
		AgentID: sent.AgentID, QueueEpoch: sent.QueueEpoch, Received: 41,
		Flush: agentsim.FlushResult{Batches: 1, AckedSeq: 41}, AckDropped: 44,
	}, dropped, "server lưu mốc 44 nhưng Agent không nhận Ack")
	progress, err := st.Progress(ctx, uplink.Stream_STREAM_TELEMETRY)
	require.NoError(t, err)
	require.EqualValues(t, 41, progress.AckedSeq, "Agent giữ mốc cũ")
	require.EqualValues(t, 44, progress.LastSeq, "42–44 còn trong hàng đợi")

	resent, err := agentsim.RunPlan(ctx, cfg, st, 50, false)
	require.NoError(t, err)
	require.EqualValues(t, 44, resent.Received, "HelloResult báo mốc đã lưu")
	require.Equal(t, agentsim.FlushResult{Batches: 1, Acked: 6, AckedSeq: 50}, resent.Flush, "chỉ gửi 45–50")

	envelopes := rawEnvelopes(t, sent.AgentID)
	require.Len(t, envelopes, 3, "1–41, 42–44 và 45–50, không ghi lại 42–44")
	group := envelopes[0].GetGroupId()
	requireEnvelope(t, envelopes[1], sent.AgentID, group, "KT-05", sent.QueueEpoch, 42, planRecords(t, 42, 44))
	requireEnvelope(t, envelopes[2], sent.AgentID, group, "KT-05", sent.QueueEpoch, 45, planRecords(t, 45, 50))
}

// planRecords trả byte các bản ghi first..last của dải nghiệm thu
// (agentsim.PlanRecord), làm giá trị mong đợi cho envelope.
//
// Tham số:
//   - t:           test đang chạy.
//   - first, last: khoảng số, gồm cả hai đầu.
func planRecords(t *testing.T, first, last int64) [][]byte {
	t.Helper()
	out := make([][]byte, 0, last-first+1)
	for seq := first; seq <= last; seq++ {
		item, err := agentsim.PlanRecord(seq)
		require.NoError(t, err)
		out = append(out, item)
	}
	return out
}
