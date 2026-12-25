package agentmanagement

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
)

// testCommandConsumer dựng vòng đọc chỉ để thử handle, không có Kafka.
func testCommandConsumer(apply func(context.Context, *kgo.Record) error) *CommandConsumer {
	return &CommandConsumer{
		apply: apply, log: slog.New(slog.DiscardHandler),
		retries: prometheus.NewCounter(prometheus.CounterOpts{Name: "test_retries_total"}),
	}
}

// retriesOf đọc số lần thử lại mà c đã đếm.
func retriesOf(t *testing.T, c *CommandConsumer) float64 {
	t.Helper()
	var metric dto.Metric // Ảnh chụp giá trị hiện tại của bộ đếm.
	require.NoError(t, c.retries.Write(&metric))
	return metric.GetCounter().GetValue()
}

// TestCommandConsumerRetriesUntilStored: PostgreSQL ngừng lâu bao nhiêu thì bản
// tin cũng không bị bỏ; khoảng chờ thưa dần từ 1 tới 30 giây (LLD 9.3 Đ8).
func TestCommandConsumerRetriesUntilStored(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const failures = 200 // Hơn một giờ rưỡi, dài hơn mọi giới hạn thử lại khác của service.
		var tried []time.Time
		c := testCommandConsumer(func(context.Context, *kgo.Record) error {
			tried = append(tried, time.Now())
			if len(tried) <= failures {
				return errors.New("mất kết nối database")
			}
			return nil
		})
		require.NoError(t, c.handle(t.Context(), &kgo.Record{}))
		require.Len(t, tried, failures+1)
		for i, want := range []time.Duration{1, 2, 4, 8, 16, 30, 30, 30} {
			require.Equal(t, want*time.Second, tried[i+1].Sub(tried[i]), "lần chờ %d", i+1)
		}
		require.Equal(t, 30*time.Second, tried[failures].Sub(tried[failures-1]), "trần 30 giây")
		require.InDelta(t, failures, retriesOf(t, c), 0)
	})
}

// TestCommandConsumerBoundsOneAttempt: kết nối treo cũng được tính là một lần
// lỗi, nếu không vòng đọc đứng mãi mà số đo thử lại không tăng.
func TestCommandConsumerBoundsOneAttempt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		c := testCommandConsumer(func(ctx context.Context, _ *kgo.Record) error {
			calls++
			if calls == 1 {
				<-ctx.Done() // Kết nối treo: chỉ hạn của lần thử mới nhả ra.
				return ctx.Err()
			}
			return nil
		})
		start := time.Now()
		require.NoError(t, c.handle(t.Context(), &kgo.Record{}))
		require.Equal(t, 31*time.Second, time.Since(start), "30 giây một lần thử, 1 giây chờ")
		require.InDelta(t, 1, retriesOf(t, c), 0)
	})
}

// TestCommandConsumerStopsWhileRetrying: service dừng giữa lúc chờ thì trả lỗi,
// để bên gọi không đánh dấu offset của bản tin chưa ghi.
func TestCommandConsumerStopsWhileRetrying(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		c := testCommandConsumer(func(context.Context, *kgo.Record) error { return errors.New("mất kết nối database") })
		start := time.Now()
		require.ErrorIs(t, c.handle(ctx, &kgo.Record{}), context.DeadlineExceeded)
		require.Equal(t, 10*time.Second, time.Since(start))
	})
}
