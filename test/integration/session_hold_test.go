package integration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// Agent giả lập giữ phiên lâu dài với Gateway thật (ticket 02 Phase 4). Bản
// ghi xếp lúc phiên đang im được gửi ngay. Gateway bị giết rồi dựng lại ở cùng
// địa chỉ thì Agent tự nối lại và gửi phần xếp trong lúc đó, bus không thiếu,
// không trùng. Chứng chỉ bị thu hồi lúc Agent không gửi gì thì nó dừng ngay
// với ErrCertRevoked.
func TestHoldKeepsDeliveringAcrossGatewayRestart(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	ready, done := make(chan struct{}), make(chan error, 1)
	go func() {
		done <- agentsim.Hold(ctx, l.simConfig(""), id, st, func(agentsim.DeliverReport) error {
			close(ready)
			return nil
		})
	}()
	select {
	case <-ready:
	case err := <-done:
		t.Fatalf("Hold dừng trước khi mở được phiên: %v", err)
	}
	requireAcked := func(seq int64) {
		t.Helper()
		require.Eventually(t, func() bool {
			progress, err := st.Progress(ctx, uplink.Stream_STREAM_TELEMETRY)
			return err == nil && progress.AckedSeq == seq
		}, sessionTimeout, 20*time.Millisecond, "chờ mốc telemetry %d", seq)
	}

	enqueueKT05(t, st)
	requireAcked(3)

	l.crashGateway()
	enqueueKT05(t, st)
	serveLabGatewayAt(t, l.gatewayOptions, l.gatewayAddr)
	requireAcked(6)

	l.revoke(t, id.AgentID)
	require.ErrorIs(t, <-done, agentsim.ErrCertRevoked)
	var ranges [][2]int64
	for _, e := range rawEnvelopes(t, id.AgentID) {
		first := e.GetBatch().GetFirstSeq()
		ranges = append(ranges, [2]int64{first, first + int64(e.GetBatch().GetCount()) - 1})
	}
	require.Equal(t, [][2]int64{{1, 3}, {4, 6}}, ranges)
}
