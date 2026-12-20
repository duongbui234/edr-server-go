package integration

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// Hạn chờ trả lời của Agent (ticket 19 Phase 2, thử tải ngắt mạng). Khi mạng
// đứt mà kết nối TCP không báo lỗi, Agent đã gửi lô sẽ chờ Ack mãi. Agent giả
// lập đặt Config.ReplyTimeout: quá hạn thì coi phiên đã hỏng, đóng phiên và
// nối lại theo lịch Q34, bản ghi chưa Ack vẫn ở hàng đợi.
//
// Ca dựng bằng bộ ghi bus bị chặn: Gateway giữ lô ở bước ghi bus lâu hơn hạn
// chờ 1 giây của Agent (hạn ghi bus của Gateway là 5 giây). Agent bỏ phiên
// đầu, mở phiên mới và gửi lại; khi broker trở lại thì lô được Ack. Agent
// quan sát mỗi Ack hợp lệ qua Config.OnAck, kèm thời gian từ lúc gửi lô.
func TestDeliverReconnectsWhenReplyTimesOut(t *testing.T) {
	t.Parallel()
	writer := newBlockingWriter()
	l := startLabWith(t, labOptions{rawWriter: writer.wrap})
	t.Cleanup(writer.release) // Test dừng giữa chừng thì không giữ Gateway tới hết hạn ghi.
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	_, _, err := st.Enqueue(ctx, uplink.Stream_STREAM_TELEMETRY, telemetryItems(t, 1, 3))
	require.NoError(t, err)

	var (
		mu   sync.Mutex
		acks []agentsim.AckObservation
	)
	cfg := l.simConfig("")
	cfg.ReplyTimeout = time.Second
	cfg.Random = func() float64 { return 0.5 } // Chờ đúng 1 giây trước lần nối lại.
	cfg.OnAck = func(o agentsim.AckObservation) {
		mu.Lock()
		defer mu.Unlock()
		acks = append(acks, o)
	}
	type result struct {
		report agentsim.DeliverReport
		err    error
	}
	done := make(chan result, 1)
	go func() {
		report, err := agentsim.Deliver(ctx, cfg, id, st)
		done <- result{report, err}
	}()

	// Lần ghi đầu bị chặn quá hạn chờ; lần thứ hai là lô gửi lại trên phiên mới.
	writer.waitEntered(t, 2)
	writer.release()
	got := <-done
	require.NoError(t, got.err)
	require.GreaterOrEqual(t, got.report.Sessions, 2, "hết hạn chờ thì mở phiên mới")
	require.GreaterOrEqual(t, got.report.Retries, 1, "lần hết hạn chờ tính là một lần thử lại")
	require.EqualValues(t, 3, got.report.Flush.AckedSeq, "gửi lại trên phiên mới thì nhận đủ")

	mu.Lock()
	defer mu.Unlock()
	// Status gửi sau telemetry cũng có quan sát của luồng STATUS; ca này chỉ xét telemetry.
	var telemetry []agentsim.AckObservation
	for _, o := range acks {
		if o.Stream == uplink.Stream_STREAM_TELEMETRY {
			telemetry = append(telemetry, o)
		}
	}
	require.Len(t, telemetry, 1, "chỉ lô được Ack mới có quan sát; lô hết hạn chờ thì không")
	require.EqualValues(t, 1, telemetry[0].FirstSeq)
	require.Equal(t, 3, telemetry[0].Records)
	require.EqualValues(t, 3, telemetry[0].AckedSeq)
	require.Positive(t, telemetry[0].Elapsed)
	require.Less(t, telemetry[0].Elapsed, cfg.ReplyTimeout, "Ack về trong hạn chờ")
	require.False(t, telemetry[0].At.IsZero(), "ghi giờ nhận Ack để tính khoảng cách giữa hai Ack")
}
