package integration

import (
	"context"
	"fmt"
	"path/filepath"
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
	// Ngưỡng Ack của kế hoạch Q33 tính từ lần gửi đầu của lô (quyết định của
	// điều phối, lượt sửa cuối Phase 2). Lô gửi lần đầu ở phiên cũ, chờ hết
	// hạn 1 giây, rồi Agent chờ theo lịch Q34 và gửi lại ở phiên mới: thời
	// gian từ lần gửi đầu phải gồm ít nhất hạn chờ đã mất cộng thời gian của
	// lần gửi cuối, dù giờ gửi đầu nằm ở phiên đã đóng.
	require.GreaterOrEqual(t, telemetry[0].FirstElapsed, cfg.ReplyTimeout+telemetry[0].Elapsed,
		"thời gian từ lần gửi đầu gồm cả hạn chờ của phiên cũ")
	require.False(t, telemetry[0].At.IsZero(), "ghi giờ nhận Ack để tính khoảng cách giữa hai Ack")
}

// Chế độ tải của Agent giả lập (ticket 19 Phase 2, kế hoạch Q33) dùng lại
// đăng ký, mở phiên, hàng đợi và gửi lô. Ba Agent, mỗi Agent một danh tính,
// chứng chỉ và tệp SQLite riêng, phát 10 sự kiện/giây trong 3 giây, gom tối
// đa một giây. Mỗi Agent giữ một phiên suốt bài thử, mọi bản ghi được Ack,
// mỗi lần gom thành một lô (không phải một lô mỗi bản ghi, cũng không dồn
// một lô cuối bài), và trên agent.events.raw mỗi Agent có đúng các số
// 1..bản ghi đã phát, không thiếu, không thừa.
func TestRunLoadSendsEveryAgentOnItsOwnSession(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	cfg := l.simConfig(l.createToken(t, 3))
	cfg.ReplyTimeout = 30 * time.Second
	summary, err := agentsim.RunLoad(ctx, cfg, agentsim.LoadConfig{
		Dir: dir, Agents: 3, FirstIndex: 1, Rate: 10, Window: time.Second,
		Duration: 3 * time.Second, Drain: 30 * time.Second, Seed: 7,
	})
	require.NoError(t, err)
	require.Len(t, summary.Agents, 3)

	ids := map[string]bool{}
	for _, a := range summary.Agents {
		ids[a.AgentID] = true
		require.Empty(t, a.Error, "Agent %d", a.Index)
		require.Equal(t, fmt.Sprintf("LOAD-%03d", a.Index), a.Hostname)
		require.FileExists(t, filepath.Join(dir, fmt.Sprintf("agent-%03d.db", a.Index)), "mỗi Agent một tệp SQLite")
		require.InDelta(t, 30, a.Generated, 3, "10 sự kiện/giây trong 3 giây")
		require.Equal(t, a.Generated, a.AckedSeq, "mọi bản ghi được Ack")
		require.Equal(t, 1, a.Sessions, "một phiên suốt bài thử")
		require.GreaterOrEqual(t, a.Batches, 3, "mỗi lần gom một giây thành một lô")
		require.LessOrEqual(t, a.Batches, 5, "không gửi từng bản ghi một")

		var seqs []int64
		for _, e := range rawEnvelopes(t, a.AgentID) {
			for i := range int64(e.GetBatch().GetCount()) {
				seqs = append(seqs, e.GetBatch().GetFirstSeq()+i)
			}
		}
		want := make([]int64, a.Generated)
		for i := range want {
			want[i] = int64(i) + 1
		}
		require.Equal(t, want, seqs, "bus có đúng 1..%d của Agent %d", a.Generated, a.Index)
	}
	require.Len(t, ids, 3, "mỗi Agent một danh tính")
	for _, name := range []string{"agents.csv", "acks.csv"} {
		require.FileExists(t, filepath.Join(dir, name), "kết quả thô cho load-report")
	}
}
