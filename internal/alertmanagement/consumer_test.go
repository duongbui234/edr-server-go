package alertmanagement

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
)

// newTestConsumer trả vòng đọc không nối đi đâu, để kiểm phần không cần kho.
func newTestConsumer(t *testing.T) *Consumer {
	t.Helper()
	c, err := NewConsumer(nil, ConsumerOptions{
		Brokers: []string{"127.0.0.1:1"}, Topic: "alert", Group: Group,
		Now: time.Now, Log: slog.New(slog.DiscardHandler), Metrics: prometheus.NewRegistry(),
	})
	require.NoError(t, err)
	return c
}

// TestNewConsumerRejectsBadConfig kiểm cấu hình sai lộ ra lúc khởi động.
func TestNewConsumerRejectsBadConfig(t *testing.T) {
	good := ConsumerOptions{Brokers: []string{"127.0.0.1:1"}, Topic: "alert", Group: Group}
	for name, edit := range map[string]func(*ConsumerOptions){
		"thiếu broker":              func(o *ConsumerOptions) { o.Brokers = nil },
		"thiếu topic":               func(o *ConsumerOptions) { o.Topic = "" },
		"thiếu group":               func(o *ConsumerOptions) { o.Group = "" },
		"tuỳ chọn Kafka mâu thuẫn":  func(o *ConsumerOptions) { o.Kafka = []kgo.Opt{kgo.FetchMaxBytes(1), kgo.BrokerMaxReadBytes(0)} },
		"địa chỉ broker không đúng": func(o *ConsumerOptions) { o.Brokers = []string{"redpanda:cổng"} },
	} {
		t.Run(name, func(t *testing.T) {
			opts := good
			opts.Metrics = prometheus.NewRegistry()
			edit(&opts)
			_, err := NewConsumer(nil, opts)
			require.Error(t, err)
		})
	}
}

// TestChooseStart là bảng ở 06.19 mục 3.4.
func TestChooseStart(t *testing.T) {
	for _, tt := range []struct {
		name          string
		group, stored int64 // Vị trí ở Redpanda (âm: không có) và ở PostgreSQL.
		want          int64
	}{
		{"bình thường", 500, 500, 500},
		{"dừng trước khi báo offset", 500, 501, 500},
		{"PostgreSQL vừa khôi phục từ bản sao cũ", 500, 320, 320},
		{"topic hoặc group bị tạo lại", -2, 500, fromBeginning},
		{"database mới, group cũ", 500, 0, fromBeginning},
		{"chạy lần đầu", -2, 0, fromBeginning},
		{"group đứng ở đầu topic", 0, 7, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, chooseStart(tt.group, tt.stored))
		})
	}
}

// TestRetryBacksOffWithoutGivingUp kiểm nhịp chờ 1, 2, 4… tới 30 giây, không bao
// giờ tự bỏ cuộc, và /readyz chỉ báo lỗi khi đã kẹt quá một phút.
func TestRetryBacksOffWithoutGivingUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newTestConsumer(t)
		started := time.Now()
		var at []time.Duration // Giờ của từng lần thử, tính từ lúc bắt đầu.
		var unready []bool     // /readyz có báo lỗi ở lần thử đó không.
		err := c.retry(t.Context(), taskRecord, func(context.Context) error {
			at = append(at, time.Since(started))
			unready = append(unready, c.Check(t.Context()) != nil)
			if len(at) == 9 {
				return nil
			}
			return errors.New("PostgreSQL dừng")
		})
		require.NoError(t, err)
		s := time.Second
		require.Equal(t, []time.Duration{0, s, 3 * s, 7 * s, 15 * s, 31 * s, 61 * s, 91 * s, 121 * s}, at)
		require.Equal(t, []bool{false, false, false, false, false, false, true, true, true}, unready)
		require.NoError(t, c.Check(t.Context()), "xong việc thì hết báo lỗi")
	})
}

// TestRetryStops kiểm ba trường hợp phải thoát ngay: dịch vụ dừng, vị trí đọc bị
// đổi ở nơi khác, và một lần thử bị treo không được giữ vòng lặp mãi.
func TestRetryStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newTestConsumer(t)
		require.ErrorIs(t, c.retry(t.Context(), taskRecord, func(context.Context) error { return ErrPositionMoved }), ErrPositionMoved)

		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		started := time.Now()
		require.ErrorIs(t, c.retry(ctx, taskRecord, func(context.Context) error { return errors.New("lỗi") }), context.DeadlineExceeded)
		require.Equal(t, 10*time.Second, time.Since(started))

		started = time.Now()
		tries := 0
		require.NoError(t, c.retry(t.Context(), taskRecord, func(ctx context.Context) error {
			if tries++; tries == 1 {
				<-ctx.Done() // Kết nối treo: chỉ hạn của lần thử mới ngắt được.
				return ctx.Err()
			}
			return nil
		}))
		require.Equal(t, attemptTimeout+firstRetryDelay, time.Since(started))
	})
}
