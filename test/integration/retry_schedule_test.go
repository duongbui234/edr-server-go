package integration

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	"github.com/duongbui234/edr-server-go/internal/agentgateway"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// Lịch thử lại Q34 qua Gateway thật, với đồng hồ điều khiển được (ticket 04
// Phase 2). Broker hết hạn chờ 11 lần liên tiếp: Gateway trả RETRY_LATER kèm
// 5 giây, phiên vẫn mở. Simulator gửi lại sau 1, 2, 4… giây nhưng không bao
// giờ dưới 5 giây của server, trần 60 giây; lần thất bại thứ 10 báo suy giảm
// đúng một lần và nghỉ 5 phút; đợt mới bắt đầu lại từ bước đầu. Lần thứ 12
// thành công, mọi bản ghi được Ack và trên bus chỉ có đúng một envelope.
func TestSimulatorRetriesOnQ34ScheduleWhenBrokerTimesOut(t *testing.T) {
	t.Parallel()
	writer := &failingWriter{}
	writer.failures.Store(11)
	l := startLabWith(t, labOptions{rawWriter: writer.wrap})
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	enqueueKT05(t, st)

	clock := newVirtualClock()
	var logs bytes.Buffer
	cfg := l.simConfig("")
	cfg.Clock = clock                          // Không chờ thật; ghi lại từng lần chờ.
	cfg.Random = func() float64 { return 0.5 } // Hệ số jitter đúng 1 để so số chính xác.
	cfg.Log = slog.New(slog.NewJSONHandler(&logs, nil))
	ctx, cancel := context.WithTimeout(t.Context(), sessionTimeout)
	defer cancel()
	report, err := agentsim.Deliver(ctx, cfg, id, st)
	require.NoError(t, err)

	s := time.Second
	require.Equal(t, []time.Duration{5 * s, 5 * s, 5 * s, 8 * s, 16 * s, 32 * s, 60 * s, 60 * s, 60 * s, 5 * time.Minute, 5 * s},
		clock.waits(), "chờ theo lịch Q34, không dưới retry_after_ms 5 giây")
	require.Equal(t, agentsim.DeliverReport{
		Flush:    agentsim.FlushResult{Batches: 12, Acked: 3, AckedSeq: 3},
		Retries:  11,
		Degraded: 1,
	}, report)
	require.Equal(t, 1, countLogLines(t, &logs, "degraded_after_failures"), "báo suy giảm một lần")
	require.Len(t, rawEnvelopes(t, id.AgentID), 1)
}

// failingWriter bọc bộ ghi bus thật: failures lần ghi đầu trả lỗi như broker
// hết hạn chờ mà không ghi gì, các lần sau ghi thật.
type failingWriter struct {
	real     agentgateway.RawBatchWriter // Bộ ghi Kafka thật của lab.
	failures atomic.Int32                // Số lần ghi còn phải trả lỗi.
}

// wrap là hàm cho labOptions.rawWriter: nhớ bộ ghi thật rồi trả chính w.
func (w *failingWriter) wrap(real agentgateway.RawBatchWriter) agentgateway.RawBatchWriter {
	w.real = real
	return w
}

// WriteRawBatches hiện thực agentgateway.RawBatchWriter.
func (w *failingWriter) WriteRawBatches(ctx context.Context, envelopes []*rawv1.RawUplinkBatch) error {
	if w.failures.Add(-1) >= 0 {
		return errBrokerUnavailable
	}
	return w.real.WriteRawBatches(ctx, envelopes)
}

// virtualClock là đồng hồ ảo cho agentsim.Clock: After(d) dời giờ ảo thêm d,
// ghi d lại và trả kênh đã có giá trị, nên simulator không chờ thật mà test
// vẫn đọc được từng lần chờ theo thứ tự.
type virtualClock struct {
	mu     sync.Mutex
	now    time.Time
	waited []time.Duration
}

// newVirtualClock tạo đồng hồ ảo ở một mốc cố định.
func newVirtualClock() *virtualClock {
	return &virtualClock{now: time.Date(2026, time.December, 20, 8, 0, 0, 0, time.UTC)}
}

// Now trả giờ ảo hiện tại.
func (c *virtualClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// After dời giờ ảo thêm d, ghi d, trả kênh đã sẵn giá trị.
func (c *virtualClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	c.waited = append(c.waited, d)
	ch := make(chan time.Time, 1)
	ch <- c.now
	return ch
}

// waits trả bản chép các lần chờ đã ghi, theo thứ tự.
func (c *virtualClock) waits() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.waited...)
}

// countLogLines đếm số dòng log JSON có trường key.
func countLogLines(t *testing.T, logs io.Reader, key string) int {
	t.Helper()
	n := 0
	scanner := bufio.NewScanner(logs)
	for scanner.Scan() {
		var line map[string]any
		require.NoError(t, json.Unmarshal(scanner.Bytes(), &line))
		if _, ok := line[key]; ok {
			n++
		}
	}
	require.NoError(t, scanner.Err())
	return n
}
