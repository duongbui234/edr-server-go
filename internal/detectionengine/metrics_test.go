package detectionengine

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// TestHorizonLag kiểm số đo bằng giờ kho trừ mốc, và biến mất khi không hỏi được
// kho thay vì về 0.
func TestHorizonLag(t *testing.T) {
	now := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	var failure error
	reg := prometheus.NewRegistry()
	reg.MustRegister(newHorizonCollector(func(ctx context.Context) (eventread.Horizon, error) {
		deadline, ok := ctx.Deadline()
		require.True(t, ok, "kho treo thì scrape không được treo theo")
		require.Less(t, time.Until(deadline), 5*time.Second)
		return eventread.Horizon{StoreNow: now, Safe: now.Add(-42500 * time.Millisecond)}, failure
	}, slog.New(slog.NewTextHandler(io.Discard, nil))))

	families, err := reg.Gather()
	require.NoError(t, err)
	require.Len(t, families, 1)
	require.Equal(t, "edr_detection_horizon_lag_seconds", families[0].GetName())
	require.InDelta(t, 42.5, families[0].GetMetric()[0].GetGauge().GetValue(), 1e-9)

	failure = errors.New("kho không trả lời")
	families, err = reg.Gather()
	require.NoError(t, err)
	require.Empty(t, families)
}
