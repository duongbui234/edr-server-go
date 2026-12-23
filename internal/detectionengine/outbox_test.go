package detectionengine

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
)

// TestPublisherWakesAtOnce kiểm bản tin vừa ghi được gửi ngay khi có tín hiệu, và
// lỡ tín hiệu thì vẫn được gửi trong một giây (LLD 06.16 mục 9).
func TestPublisherWakesAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		wake := make(chan struct{}, 1)
		var at []time.Duration
		start, done := time.Now(), make(chan struct{})
		go func() {
			defer close(done)
			runPublisher(ctx, func(context.Context) (int, error) { at = append(at, time.Since(start)); return 0, nil }, wake, slog.New(slog.NewTextHandler(io.Discard, nil)))
		}()
		time.Sleep(300 * time.Millisecond)
		wake <- struct{}{}
		time.Sleep(1200 * time.Millisecond)
		stop()
		<-done // Từ đây chỉ test đọc at.
		require.Equal(t, []time.Duration{0, 300 * time.Millisecond, 1300 * time.Millisecond}, at)
	})
}

// TestPublisherDrainsBacklog kiểm sau khi gửi được một lô, vòng gửi tiếp ngay:
// Redpanda vừa sống lại thì hàng chờ phải hết nhanh, không phải mỗi giây một lô.
func TestPublisherDrainsBacklog(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		start, left := time.Now(), 3
		runPublisher(ctx, func(context.Context) (int, error) {
			if left--; left == 0 {
				stop()
			}
			return 20, nil
		}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
		require.Zero(t, time.Since(start))
		require.Zero(t, left, "đã được bảo dừng thì không gửi thêm lô nào")
	})
}

// TestPublisherWaitsWhileBrokerIsDown kiểm Redpanda dừng thì vòng chờ tăng dần, kể
// cả khi luật vẫn khớp và đánh thức liên tục: không chặn tín hiệu thì mỗi lần ghi là
// một lần giữ khoá chờ broker.
func TestPublisherWaitsWhileBrokerIsDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		var out strings.Builder
		wake := make(chan struct{}, 1)
		runs, done := 0, make(chan struct{})
		go func() {
			defer close(done)
			runPublisher(ctx, func(context.Context) (int, error) { runs++; return 0, errors.New("broker không trả lời") }, wake, slog.New(slog.NewTextHandler(&out, nil)))
		}()
		for range 60 {
			select {
			case wake <- struct{}{}:
			default: // Tín hiệu trước còn nằm đó, vòng chưa nhận.
			}
			time.Sleep(time.Second)
		}
		stop()
		<-done
		// Chờ dài nhất: 1, 2, 4, 8, 16, 30 giây, tức 6 lượt trong 60 giây. Jitter rút
		// ngắn tối đa một nửa nên nhiều nhất khoảng gấp đôi.
		require.GreaterOrEqual(t, runs, 6)
		require.LessOrEqual(t, runs, 9)
		require.Equal(t, runs, strings.Count(out.String(), "gửi cảnh báo"), "mỗi lượt lỗi một dòng log")
	})
}

// TestRejectedMessageIsLoggedAndCounted kiểm người vận hành thấy được bản tin bị bỏ
// qua: số đo có mặt từ đầu và tăng theo mã lỗi, log nêu dòng outbox và cảnh báo.
func TestRejectedMessageIsLoggedAndCounted(t *testing.T) {
	counter := newRejectedCounter()
	registry := prometheus.NewRegistry()
	registry.MustRegister(counter)
	counts := func() map[string]float64 {
		families, err := registry.Gather()
		require.NoError(t, err)
		require.Len(t, families, 1)
		require.Equal(t, "edr_detection_outbox_rejected_total", families[0].GetName())
		out := map[string]float64{}
		for _, m := range families[0].GetMetric() {
			out[m.GetLabel()[0].GetValue()] = m.GetCounter().GetValue()
		}
		return out
	}
	require.Equal(t, map[string]float64{"MESSAGE_TOO_LARGE": 0, "INVALID_RECORD": 0}, counts())

	var out strings.Builder
	report := reportRejected(t.Context(), counter, slog.New(slog.NewTextHandler(&out, nil)))
	report(ledger.Rejected{OccurrenceID: "dong-1", Code: "INVALID_RECORD", Err: errors.New("broker chê bản ghi")})
	require.Equal(t, map[string]float64{"MESSAGE_TOO_LARGE": 0, "INVALID_RECORD": 1}, counts())
	require.Contains(t, out.String(), "level=ERROR")
	require.Contains(t, out.String(), "occurrence_id=dong-1")
}
