package agentmanagement

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
)

// testCommandConsumer dựng vòng đọc với một broker và cách áp bản tin của bài thử.
func testCommandConsumer(t *testing.T, broker string, apply func(context.Context, *kgo.Record) error) *CommandConsumer {
	t.Helper()
	metrics, err := NewCommandMetrics(prometheus.NewRegistry())
	require.NoError(t, err)
	c, err := newCommandConsumer(CommandConsumerOptions{
		Brokers: []string{broker}, Topic: "agent.cmdresult", Group: "thu", LeaveTimeout: time.Second,
		Now: time.Now, Log: slog.New(slog.DiscardHandler), Metrics: metrics,
	}, apply, func(context.Context, bool) {})
	require.NoError(t, err)
	return c
}

// TestConsumerNoticesUnreachableBroker: service mở lên lúc Redpanda dừng. franz-go
// chỉ báo hết hạn chờ, giống hệt lúc topic không có gì mới; coi là yên ắng thì sau 24
// giờ lệnh đang chạy thành Không rõ kết quả dù server không đọc được gì (LLD 9.3 mục
// 5.3).
func TestConsumerNoticesUnreachableBroker(t *testing.T) {
	t.Parallel()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	address := l.Addr().String()
	require.NoError(t, l.Close()) // Không ai nghe ở cổng này nữa.
	c := testCommandConsumer(t, address, func(context.Context, *kgo.Record) error { return nil })
	c.pollWait = 50 * time.Millisecond
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { c.Run(ctx); close(done) }()
	require.Eventually(t, func() bool { return !c.lastFailure().IsZero() }, 10*time.Second, 10*time.Millisecond)
	cancel()
	<-done
}

// TestConsumerStuckOnRecordCountsAsFailure: PostgreSQL không nhận kết quả lệnh nhưng
// vẫn trả lời lượt quét hạn. Kết quả đang nằm chờ, nên đây không phải Agent im lặng.
func TestConsumerStuckOnRecordCountsAsFailure(t *testing.T) {
	t.Parallel()
	attempts := make(chan struct{}, 8)
	c := testCommandConsumer(t, "127.0.0.1:1", func(context.Context, *kgo.Record) error {
		attempts <- struct{}{}
		return errors.New("thiếu quyền ghi")
	})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- c.handle(ctx, &kgo.Record{}) }()
	<-attempts
	require.Eventually(t, func() bool { return !c.lastFailure().IsZero() }, 5*time.Second, time.Millisecond)
	cancel()
	require.ErrorIs(t, <-done, context.Canceled)
}

// TestPollIdleOnlyOnOwnDeadline: hết hạn chờ của chính lượt đọc là yên ắng; lỗi vào
// group vì không nối được broker cũng mang context.DeadlineExceeded bên trong nhưng
// là hỏng.
func TestPollIdleOnlyOnOwnDeadline(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		err  kgo.FetchError
		want bool
	}{
		"hết hạn chờ":           {kgo.FetchError{Err: context.DeadlineExceeded}, true},
		"không vào được group":  {kgo.FetchError{Err: &kgo.ErrGroupSession{Err: fmt.Errorf("dial: %w", context.DeadlineExceeded)}}, false},
		"quá hạn của một topic": {kgo.FetchError{Topic: "agent.cmdresult", Err: context.DeadlineExceeded}, false},
		"lỗi khác":              {kgo.FetchError{Err: errors.New("đứt")}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, pollIdle(tc.err))
		})
	}
}
