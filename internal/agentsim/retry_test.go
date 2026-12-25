package agentsim

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Lịch Q34 không jitter (r = 0,5 cho hệ số 1): chờ 1 giây, gấp đôi mỗi lần,
// trần 60 giây; lần thất bại thứ 10 của đợt báo suy giảm và nghỉ 5 phút,
// rồi đợt mới bắt đầu lại từ 1 giây.
func TestRetryScheduleDoublesToCapThenRests(t *testing.T) {
	r := newRetrySchedule(func() float64 { return 0.5 })
	var got []retryStep
	for range 11 {
		got = append(got, r.failed(0))
	}
	s := time.Second
	require.Equal(t, []retryStep{
		{Wait: s}, {Wait: 2 * s}, {Wait: 4 * s}, {Wait: 8 * s}, {Wait: 16 * s},
		{Wait: 32 * s}, {Wait: 60 * s}, {Wait: 60 * s}, {Wait: 60 * s},
		{Wait: 5 * time.Minute, Degraded: true},
		{Wait: s},
	}, got)
}

// Jitter ±20% quanh thời gian gốc; trần 60 giây áp sau jitter nên thời gian
// Agent tự tính không bao giờ vượt 60 giây.
func TestRetryScheduleJitterStaysWithinTwentyPercentAndCap(t *testing.T) {
	for _, c := range []struct {
		r        float64
		failures int
		want     time.Duration
	}{
		{0, 1, 800 * time.Millisecond},
		{0.999999, 1, 1200 * time.Millisecond},
		{0, 3, 3200 * time.Millisecond},
		{1, 3, 4800 * time.Millisecond},
		{0, 7, 48 * time.Second},   // Gốc 64 s kẹp về 60 s trước jitter: 60 s × 0,8.
		{1, 7, 60 * time.Second},   // 60 s × 1,2 = 72 s, kẹp về 60 s sau jitter.
		{0.5, 9, 60 * time.Second}, // Lần thứ 9 vẫn là bước thường.
	} {
		r := newRetrySchedule(func() float64 { return c.r })
		var step retryStep
		for range c.failures {
			step = r.failed(0)
		}
		require.InDelta(t, c.want, step.Wait, float64(time.Millisecond), "r=%v lần %d", c.r, c.failures)
		require.False(t, step.Degraded)
	}
}

// Luôn chờ ít nhất retry_after_ms của server, kể cả với kỳ nghỉ 5 phút; một
// lần thành công đưa lịch về đầu đợt.
func TestRetryScheduleHonoursRetryAfterAndResetsOnSuccess(t *testing.T) {
	r := newRetrySchedule(func() float64 { return 0.5 })
	require.Equal(t, retryStep{Wait: 5 * time.Second}, r.failed(5*time.Second))
	require.Equal(t, retryStep{Wait: 5 * time.Second}, r.failed(5*time.Second))
	require.Equal(t, retryStep{Wait: 4 * time.Second}, r.failed(0))
	r.succeeded()
	require.Equal(t, retryStep{Wait: time.Second}, r.failed(0))
	for range 8 {
		r.failed(0)
	}
	require.Equal(t, retryStep{Wait: 10 * time.Minute, Degraded: true}, r.failed(10*time.Minute))
}

// Không có tín hiệu mạng: chờ đủ thời gian của lịch.
func TestWaitRetryWithoutNetworkSignalWaitsFullTime(t *testing.T) {
	clock := newManualClock()
	done := startWait(t, clock, nil, retryStep{Wait: 5 * time.Minute, Degraded: true}, 0, 0.5)
	require.Equal(t, 5*time.Minute, <-clock.added)
	clock.advance(5*time.Minute - time.Millisecond)
	requireNotDone(t, done)
	clock.advance(time.Millisecond)
	require.Equal(t, waitResult{}, <-done)
}

// Mạng phục hồi ngay khi bắt đầu nghỉ 5 phút (kế hoạch Q46; 06.1 ca thử
// "phục hồi mạng ngay khi bắt đầu nghỉ"): Agent dậy sớm nhưng vẫn chờ jitter
// (bước đầu của lịch, 1 giây ±20%) trước khi nối lại.
func TestWaitRetryNetworkSignalWakesEarlyWithJitter(t *testing.T) {
	for _, c := range []struct {
		r    float64
		want time.Duration
	}{{0, 800 * time.Millisecond}, {0.5, time.Second}, {0.999999, 1200 * time.Millisecond}} {
		clock := newManualClock()
		network := make(chan struct{}, 1)
		done := startWait(t, clock, network, retryStep{Wait: 5 * time.Minute, Degraded: true}, 0, c.r)
		require.Equal(t, 5*time.Minute, <-clock.added)
		network <- struct{}{}
		require.InDelta(t, c.want, <-clock.added, float64(time.Millisecond), "r=%v", c.r)
		clock.advance(c.want - time.Millisecond)
		requireNotDone(t, done)
		clock.advance(time.Millisecond)
		require.Equal(t, waitResult{wokeEarly: true}, <-done)
	}
}

// Tín hiệu mạng không rút ngắn retry_after_ms server yêu cầu, và không kéo
// dài lần chờ đã gần hết.
func TestWaitRetryNetworkSignalKeepsRetryAfterAndDeadline(t *testing.T) {
	// retry_after 3 s, tín hiệu ở giây 0: dậy ở giây 3, không phải 1.
	clock := newManualClock()
	network := make(chan struct{}, 1)
	done := startWait(t, clock, network, retryStep{Wait: 5 * time.Minute, Degraded: true}, 3*time.Second, 0.5)
	require.Equal(t, 5*time.Minute, <-clock.added)
	network <- struct{}{}
	require.Equal(t, 3*time.Second, <-clock.added)
	clock.advance(3 * time.Second)
	require.Equal(t, waitResult{wokeEarly: true}, <-done)

	// Chờ 8 s, tín hiệu ở giây 7,5: jitter 1 s vượt hạn cũ nên dậy đúng giây 8.
	clock = newManualClock()
	network = make(chan struct{}, 1)
	done = startWait(t, clock, network, retryStep{Wait: 8 * time.Second}, 0, 0.5)
	require.Equal(t, 8*time.Second, <-clock.added)
	clock.advance(7500 * time.Millisecond)
	requireNotDone(t, done)
	network <- struct{}{}
	require.Equal(t, 500*time.Millisecond, <-clock.added)
	clock.advance(500 * time.Millisecond)
	require.Equal(t, waitResult{}, <-done)
}

// waitResult là kết quả waitRetry gửi về goroutine test.
type waitResult struct {
	wokeEarly bool
	err       error
}

// startWait chạy waitRetry trong goroutine và trả kênh nhận kết quả.
func startWait(t *testing.T, clock *manualClock, network <-chan struct{}, step retryStep, retryAfter time.Duration, r float64) <-chan waitResult {
	t.Helper()
	done := make(chan waitResult, 1)
	go func() {
		woke, err := waitRetry(context.Background(), clock, network, nil, func() float64 { return r }, step, retryAfter)
		done <- waitResult{wokeEarly: woke, err: err}
	}()
	return done
}

// requireNotDone kiểm waitRetry chưa trả về. Kênh added không còn hẹn giờ mới
// nên chỉ cần nhìn kênh kết quả một lần sau khi nhường lịch chạy.
func requireNotDone(t *testing.T, done <-chan waitResult) {
	t.Helper()
	select {
	case got := <-done:
		t.Fatalf("waitRetry trả về sớm: %+v", got)
	case <-time.After(20 * time.Millisecond):
	}
}

// manualClock là đồng hồ test điều khiển bằng tay: After ghi hẹn giờ và báo
// độ dài qua added; advance dời giờ và bắn các hẹn giờ đã tới hạn.
type manualClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []manualTimer
	added  chan time.Duration
}

// manualTimer là một hẹn giờ của manualClock.
type manualTimer struct {
	at time.Time
	ch chan time.Time
}

// newManualClock tạo đồng hồ ở một mốc cố định.
func newManualClock() *manualClock {
	return &manualClock{now: time.Date(2026, time.December, 20, 8, 0, 0, 0, time.UTC), added: make(chan time.Duration, 16)}
}

// Now trả giờ hiện tại của đồng hồ.
func (c *manualClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// After hẹn giờ sau d và báo d qua added.
func (c *manualClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	ch := make(chan time.Time, 1)
	c.timers = append(c.timers, manualTimer{at: c.now.Add(d), ch: ch})
	c.mu.Unlock()
	c.added <- d
	return ch
}

// await chờ tới khi có người hẹn giờ đúng d, bỏ qua các hẹn giờ khác. Lần hẹn
// đó đã được ghi nên advance ngay sau đây chắc chắn bắn nó.
func (c *manualClock) await(t *testing.T, d time.Duration) {
	t.Helper()
	giveUp := time.After(10 * time.Second) // Giờ thật: mã sai thì test đỏ thay vì treo.
	for {
		select {
		case got := <-c.added:
			if got == d {
				return
			}
		case <-giveUp:
			t.Fatalf("không ai hẹn giờ %s", d)
		}
	}
}

// advance dời giờ thêm d và bắn mọi hẹn giờ đã tới hạn.
func (c *manualClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	kept := c.timers[:0]
	for _, timer := range c.timers {
		if timer.at.After(c.now) {
			kept = append(kept, timer)
			continue
		}
		timer.ch <- c.now
	}
	c.timers = kept
}
