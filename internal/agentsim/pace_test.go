package agentsim

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Nhịp gửi bù 100 bản ghi/giây mỗi Agent (kế hoạch Q22): lô đầu đi ngay; lô
// sau chờ tới khi phần đã gửi chia 100 bản ghi/giây đã trôi qua, tính từ lúc
// gửi lô trước. Thời gian chờ Ack được trừ vào, nên Ack chậm hơn nhịp thì lô
// sau đi ngay.
func TestReplayPacerAllowsHundredRecordsPerSecond(t *testing.T) {
	clock := &steppingClock{now: time.Date(2026, time.December, 20, 8, 0, 0, 0, time.UTC)}
	pace := newReplayPacer(clock)
	ctx := context.Background()
	require.NoError(t, pace.reserve(ctx, 256))
	require.NoError(t, pace.reserve(ctx, 256))
	require.NoError(t, pace.reserve(ctx, 1))
	require.Equal(t, []time.Duration{2560 * time.Millisecond, 2560 * time.Millisecond}, clock.waited)

	clock.now = clock.now.Add(3 * time.Second) // Ack của lô một bản ghi về sau 3 giây.
	require.NoError(t, pace.reserve(ctx, 100))
	require.Len(t, clock.waited, 2, "đã quá nhịp thì không chờ thêm")
	clock.now = clock.now.Add(400 * time.Millisecond)
	require.NoError(t, pace.reserve(ctx, 1))
	require.Equal(t, 600*time.Millisecond, clock.waited[2], "100 bản ghi cần 1 giây, đã qua 0,4 giây")
}

// steppingClock là Clock cho unit test: After(d) dời giờ thêm d, ghi d lại và
// trả kênh đã sẵn giá trị, nên phía chờ không chờ thật.
type steppingClock struct {
	now    time.Time
	waited []time.Duration
}

// Now trả giờ hiện tại của đồng hồ.
func (c *steppingClock) Now() time.Time { return c.now }

// After dời giờ thêm d, ghi d, trả kênh đã sẵn giá trị.
func (c *steppingClock) After(d time.Duration) <-chan time.Time {
	c.now = c.now.Add(d)
	c.waited = append(c.waited, d)
	ch := make(chan time.Time, 1)
	ch <- c.now
	return ch
}
