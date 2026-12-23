package detectionengine

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// errNoHolds là lỗi của Agent Management không trả lời.
var errNoHolds = errors.New("không gọi được Agent Management")

// TestHoldsWatchReportsAfterFiveMinutes kiểm chỉ báo khi không lấy được phạm vi bị chặn
// liên tục quá 5 phút, kể cả khi không lượt quét nào hỏi; lấy được thì thôi báo, và
// chuỗi lỗi sau tính lại từ đầu.
func TestHoldsWatchReportsAfterFiveMinutes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		var (
			down           atomic.Bool
			asked, reports atomic.Int64
		)
		down.Store(true)
		watch := &holdsWatch{now: time.Now}
		fetch := watch.wrap(func(context.Context) (eventread.Holds, error) {
			asked.Add(1)
			if down.Load() {
				return eventread.Holds{}, errNoHolds
			}
			return eventread.Holds{}, nil
		})
		done := make(chan struct{})
		go func() {
			defer close(done)
			runHoldsWatch(ctx, watch, fetch, func(context.Context) error { reports.Add(1); return nil },
				slog.New(slog.NewTextHandler(io.Discard, nil)))
		}()
		sleep := func(d time.Duration) {
			time.Sleep(d)
			synctest.Wait()
		}

		sleep(holdsAlertAfter - time.Second)
		require.Positive(t, asked.Load(), "không lượt quét nào hỏi thì vòng tự hỏi")
		require.Zero(t, reports.Load(), "chưa quá 5 phút")
		sleep(time.Minute)
		require.Positive(t, reports.Load())

		down.Store(false)
		sleep(2 * holdsProbeIdle)
		seen := reports.Load()
		sleep(time.Hour)
		require.Equal(t, seen, reports.Load(), "lấy được rồi thì không báo nữa")

		down.Store(true)
		sleep(holdsAlertAfter - time.Second)
		require.Equal(t, seen, reports.Load(), "chuỗi lỗi mới phải đủ 5 phút")
		stop()
		<-done // Vòng không dừng thì synctest báo bế tắc.
	})
}

// TestHoldsWatchIgnoresCancelledCalls kiểm lời gọi bị huỷ vì dịch vụ đang dừng hay bên
// gọi bỏ đi không tính là Agent Management lỗi.
func TestHoldsWatchIgnoresCancelledCalls(t *testing.T) {
	now := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	watch := &holdsWatch{now: func() time.Time { return now }}
	fetch := watch.wrap(func(context.Context) (eventread.Holds, error) { return eventread.Holds{}, errNoHolds })
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := fetch(cancelled)
	require.ErrorIs(t, err, errNoHolds, "kết quả của lời gọi giữ nguyên")
	now = now.Add(time.Hour)
	require.False(t, watch.down())

	_, err = fetch(t.Context())
	require.ErrorIs(t, err, errNoHolds)
	now = now.Add(holdsAlertAfter + time.Second)
	require.True(t, watch.down())
}
