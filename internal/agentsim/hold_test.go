package agentsim

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// holdBatch là một lô cổng giả đã nhận.
type holdBatch struct {
	session int             // Phiên thứ mấy của Agent, đếm từ 1.
	stream  uplinkv1.Stream // Luồng của lô.
	first   int64           // Số đầu lô.
	count   uint32          // Số bản ghi trong lô.
}

// recordTo trả hàm ghi từng lô của phiên n vào batches, cho ackUntil.
func recordTo(batches chan<- holdBatch, n int) func(*uplinkv1.UplinkBatch) {
	return func(b *uplinkv1.UplinkBatch) {
		batches <- holdBatch{session: n, stream: b.GetStream(), first: b.GetFirstSeq(), count: b.GetCount()}
	}
}

// startHold chạy Hold trong goroutine. Trả hàm dừng và kênh nhận kết quả.
func startHold(t *testing.T, cfg Config, id Identity, st *State) (stop context.CancelFunc, done <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	result := make(chan error, 1)
	go func() { result <- Hold(ctx, cfg, id, st, nil) }()
	return cancel, result
}

// receive chờ một giá trị trên ch, tối đa 10 giây giờ thật để mã sai làm test
// đỏ thay vì treo.
func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(10 * time.Second):
		t.Fatal("chờ quá 10 giây")
		panic("không tới đây")
	}
}

// requireNoAgentGoroutines kiểm mã của gói agentsim không để lại goroutine
// nào. Nhận ra goroutine theo tệp tạo ra nó, bỏ qua goroutine do test tạo.
// Hỏi lại vài lần vì một goroutine vừa xong việc vẫn còn trong danh sách một
// lúc rất ngắn.
func requireNoAgentGoroutines(t *testing.T) {
	t.Helper()
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		buf := make([]byte, 1<<20)
		buf = buf[:runtime.Stack(buf, true)]
		for _, stack := range strings.Split(string(buf), "\n\n") {
			_, created, _ := strings.Cut(stack, "\ncreated by ")
			if strings.Contains(created, "/internal/agentsim/") && !strings.Contains(created, "_test.go:") {
				assert.Fail(c, "còn goroutine đang chạy", stack)
			}
		}
	}, 2*time.Second, time.Millisecond)
}

// Agent giữ một phiên dài: gửi ngay bản ghi của mọi luồng vừa xếp vào hàng
// đợi mà không cần ai gọi, chờ đúng thời gian server yêu cầu khi Gateway dừng
// có kế hoạch, rồi mở phiên mới và gửi tiếp phần xếp trong lúc mất kết nối.
// Dừng thì trả nil và không để lại goroutine.
func TestHoldKeepsSendingAcrossReconnect(t *testing.T) {
	batches, shutdown := make(chan holdBatch, 16), make(chan struct{})
	cfg, id, st := sessionAgent(t, func(n int, stream uplinkv1.AgentSession_ConnectServer) error {
		stop := shutdown
		if n > 1 {
			stop = nil // Phiên sau không bị đóng nữa.
		}
		if err := ackUntil(stream, stop, recordTo(batches, n)); err != nil {
			return err
		}
		return stream.Send(closedFrame(uplinkv1.CloseReason_CLOSE_REASON_SERVER_SHUTDOWN, 5*time.Second))
	})
	clock := newManualClock()
	cfg.Clock = clock
	stop, done := startHold(t, cfg, id, st)
	status, telemetry, alert := uplinkv1.Stream_STREAM_STATUS, uplinkv1.Stream_STREAM_TELEMETRY, uplinkv1.Stream_STREAM_ALERT
	require.Equal(t, holdBatch{1, status, 1, 1}, receive(t, batches), "mở phiên thì báo trạng thái")

	_, _, err := st.Enqueue(t.Context(), alert, [][]byte{{1}})
	require.NoError(t, err)
	require.Equal(t, holdBatch{1, alert, 1, 1}, receive(t, batches))
	clock.advance(time.Second) // Qua nhịp gửi bù của lô trước.
	enqueueRecords(t, st, 2)
	require.Equal(t, holdBatch{1, telemetry, 1, 2}, receive(t, batches))

	close(shutdown)
	clock.await(t, 5*time.Second)
	enqueueRecords(t, st, 1)
	clock.advance(5 * time.Second)
	require.Equal(t, holdBatch{2, telemetry, 3, 1}, receive(t, batches), "gửi phần xếp lúc mất kết nối")
	require.Equal(t, holdBatch{2, status, 2, 1}, receive(t, batches), "báo trạng thái đúng một lần sau khi nối lại")

	stop()
	require.NoError(t, receive(t, done))
	requireNoAgentGoroutines(t)
}

// Agent bị bảo dừng đúng lúc đang đọc số để báo "đã gửi hết hàng đợi": coi là dừng êm, không phải lỗi. Lỗi thật khi đọc
// tệp trạng thái và lỗi của phía gọi thì vẫn phải trả ra.
func TestAnnounceReadyTreatsStopAsClean(t *testing.T) {
	refused := errors.New("phía gọi không nhận")
	for name, tc := range map[string]struct {
		stopped bool  // Agent đã bị bảo dừng trước khi đọc.
		broken  bool  // Tệp trạng thái không đọc được.
		answer  error // Câu trả lời của phía gọi.
		calls   int   // Số lần phía gọi được báo.
		check   func(*testing.T, error)
	}{
		"đang chạy thì báo một lần":     {calls: 1, check: func(t *testing.T, err error) { require.NoError(t, err) }},
		"bị bảo dừng thì không báo gì":  {stopped: true, check: func(t *testing.T, err error) { require.NoError(t, err) }},
		"phía gọi từ chối":              {answer: refused, calls: 1, check: func(t *testing.T, err error) { require.ErrorIs(t, err, refused) }},
		"tệp trạng thái không đọc được": {broken: true, check: func(t *testing.T, err error) { require.Error(t, err) }},
	} {
		t.Run(name, func(t *testing.T) {
			cfg, id, st := sessionAgent(t, func(int, uplinkv1.AgentSession_ConnectServer) error { return nil })
			sender := newUplinkSender(cfg, id, st)
			defer sender.close()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.stopped {
				cancel()
			}
			if tc.broken {
				require.NoError(t, st.Close())
			}
			calls := 0
			err := announceReady(ctx, sender, func(DeliverReport) error { calls++; return tc.answer })
			tc.check(t, err)
			require.Equal(t, tc.calls, calls)
		})
	}
}

// Gateway đóng phiên lúc Agent không gửi gì, với lý do Agent không được nối
// lại: Hold trả đúng lý do ngay, không mở phiên thứ hai. Đồng hồ của Agent
// đứng yên nên chỉ frame đóng phiên đánh thức được nó. CERT_REVOKED và UNENROLLED
// còn được ghi vào tệp trạng thái, để lần chạy sau dừng mà không gọi Gateway.
func TestHoldStopsWhenIdleSessionIsClosedForGood(t *testing.T) {
	for _, reason := range []uplinkv1.CloseReason{
		uplinkv1.CloseReason_CLOSE_REASON_REPLACED,
		uplinkv1.CloseReason_CLOSE_REASON_DUPLICATE_SESSION,
		uplinkv1.CloseReason_CLOSE_REASON_CERT_REVOKED,
		uplinkv1.CloseReason_CLOSE_REASON_UNENROLLED,
		uplinkv1.CloseReason_CLOSE_REASON_PROTOCOL_ERROR,
	} {
		t.Run(reason.String(), func(t *testing.T) {
			batches, closing := make(chan holdBatch, 16), make(chan struct{})
			cfg, id, st := sessionAgent(t, func(n int, stream uplinkv1.AgentSession_ConnectServer) error {
				if err := ackUntil(stream, closing, recordTo(batches, n)); err != nil {
					return err
				}
				return stream.Send(closedFrame(reason, 0))
			})
			clock := newManualClock()
			cfg.Clock = clock
			_, done := startHold(t, cfg, id, st)
			receive(t, batches)
			clock.await(t, holdStatusEvery) // Agent đã vào trạng thái chờ.

			close(closing)
			var closed *SessionClosedError
			require.ErrorAs(t, receive(t, done), &closed)
			require.Equal(t, reason, closed.Reason)
			require.Empty(t, batches, "không mở phiên thứ hai")
			_, _, err := EnsureEnrolled(t.Context(), cfg, st)
			require.Equal(t, endedErrors[reason], err)
		})
	}
}

// Gateway đóng phiên ngay sau khi gửi bí mật mã gỡ, trước khi Agent báo đã
// lưu (Gateway khởi động lại đúng lúc Agent mở phiên đầu). Lần gửi báo cáo khi
// đó chỉ nhận io.EOF của grpc-go; Agent vẫn phải làm theo lý do đóng thật.
func TestHoldFollowsCloseReasonAfterSecretOffer(t *testing.T) {
	for _, tt := range []struct {
		name   string
		reason uplinkv1.CloseReason
		want   error // Lỗi Hold trả; nil khi Agent phải mở phiên thứ hai.
	}{
		{name: "được nối lại", reason: uplinkv1.CloseReason_CLOSE_REASON_SERVER_SHUTDOWN},
		{name: "bị thu hồi", reason: uplinkv1.CloseReason_CLOSE_REASON_CERT_REVOKED, want: ErrCertRevoked},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sessions := make(chan int, 16)
			cfg, id, st := sessionAgent(t, func(n int, stream uplinkv1.AgentSession_ConnectServer) error {
				sessions <- n
				if err := stream.Send(secretOffer()); err != nil {
					return err
				}
				if n > 1 {
					return ackUntil(stream, nil, func(*uplinkv1.UplinkBatch) {})
				}
				return stream.Send(closedFrame(tt.reason, time.Millisecond))
			})
			cfg.SupportsUninstallSecret = true
			clock := newManualClock()
			cfg.Clock = clock
			stop, done := startHold(t, cfg, id, st)
			require.Equal(t, 1, receive(t, sessions))

			if tt.want != nil {
				require.ErrorIs(t, receive(t, done), tt.want)
				_, _, err := EnsureEnrolled(t.Context(), cfg, st)
				require.ErrorIs(t, err, tt.want, "lần chạy sau dừng ngay")
				return
			}
			clock.await(t, time.Second) // Bước đầu của lịch Q34.
			clock.advance(time.Second)
			require.Equal(t, 2, receive(t, sessions))
			stop()
			require.NoError(t, receive(t, done))
		})
	}
}

// Gateway đóng phiên trong lúc Agent chờ gửi lại lô bị RETRY_LATER. Phiên vẫn
// mở suốt lần chờ đó nên Agent phải biết ngay: lý do không được nối lại thì
// dừng dù đồng hồ đứng yên; lý do được nối lại thì vẫn chờ đủ thời gian server
// yêu cầu ở lần từ chối (06.1 "Luôn chờ đủ retry_after_ms").
func TestHoldNoticesCloseWhileWaitingToResend(t *testing.T) {
	const retryAfter = 60 * time.Second
	// start chạy Hold tới lúc Agent chờ gửi lại Status bị từ chối. Trả đồng
	// hồ, kênh lô cổng đã nhận, hàm đóng phiên 1 với lý do reason, hàm dừng
	// Hold và kênh kết quả của nó.
	start := func(t *testing.T, reason uplinkv1.CloseReason) (*manualClock, <-chan holdBatch, func(), func(), <-chan error) {
		t.Helper()
		batches, closing := make(chan holdBatch, 16), make(chan struct{})
		cfg, id, st := sessionAgent(t, func(n int, stream uplinkv1.AgentSession_ConnectServer) error {
			if n > 1 {
				return ackUntil(stream, nil, recordTo(batches, n))
			}
			b, err := nextBatch(stream)
			if err != nil {
				return err
			}
			recordTo(batches, n)(b)
			if err := stream.Send(rejectOf(b, uplinkv1.RejectCode_REJECT_CODE_RETRY_LATER, retryAfter)); err != nil {
				return err
			}
			select {
			case <-closing:
			case <-stream.Context().Done(): // Test hỏng giữa chừng: không treo cổng giả.
			}
			return stream.Send(closedFrame(reason, 5*time.Second))
		})
		clock := newManualClock()
		cfg.Clock = clock
		stop, done := startHold(t, cfg, id, st)
		require.Equal(t, holdBatch{1, uplinkv1.Stream_STREAM_STATUS, 1, 1}, receive(t, batches))
		clock.await(t, retryAfter)
		return clock, batches, func() { close(closing) }, stop, done
	}

	t.Run("không được nối lại", func(t *testing.T) {
		_, batches, closeSession, _, done := start(t, uplinkv1.CloseReason_CLOSE_REASON_CERT_REVOKED)
		closeSession()
		require.ErrorIs(t, receive(t, done), ErrCertRevoked)
		require.Empty(t, batches, "không mở phiên thứ hai")
	})
	t.Run("được nối lại", func(t *testing.T) {
		clock, batches, closeSession, stop, done := start(t, uplinkv1.CloseReason_CLOSE_REASON_SERVER_SHUTDOWN)
		clock.advance(10 * time.Second)
		closeSession()
		clock.await(t, 50*time.Second) // Phần còn lại của 60 giây, không phải 5 giây của lần đóng.
		clock.advance(50 * time.Second)
		// Status cũ đi một mình, rồi ngay sau đó một Status mới: mỗi lúc nhiều nhất một Status chờ Ack (LLD 9.4 mục 21.1).
		require.Equal(t, holdBatch{2, uplinkv1.Stream_STREAM_STATUS, 1, 1}, receive(t, batches))
		require.Equal(t, holdBatch{2, uplinkv1.Stream_STREAM_STATUS, 2, 1}, receive(t, batches))
		stop()
		require.NoError(t, receive(t, done))
	})
}

// Mạng đứt im lặng lúc Agent không có dữ liệu: Status theo chu kỳ không được
// trả lời trong hạn (đo bằng đồng hồ tiêm vào) thì Agent bỏ phiên và nối lại.
// Frame khác tới trong lúc chờ không phải trả lời nên không kéo dài hạn.
func TestHoldReconnectsWhenStatusGetsNoReply(t *testing.T) {
	const replyTimeout = 30 * time.Second
	batches := make(chan holdBatch, 16)
	cfg, id, st := sessionAgent(t, func(n int, stream uplinkv1.AgentSession_ConnectServer) error {
		record, answered := recordTo(batches, n), false
		for {
			b, err := nextBatch(stream)
			if err != nil {
				return err
			}
			reply := ackOf(b)
			if n == 1 && answered {
				reply = futureFrame() // Từ lô thứ hai của phiên đầu: không còn Ack.
			}
			answered = true
			record(b)
			if err := stream.Send(reply); err != nil {
				return err
			}
		}
	})
	clock := newManualClock()
	cfg.Clock, cfg.ReplyTimeout = clock, replyTimeout
	stop, done := startHold(t, cfg, id, st)
	status := uplinkv1.Stream_STREAM_STATUS
	require.Equal(t, holdBatch{1, status, 1, 1}, receive(t, batches))

	clock.await(t, holdStatusEvery)
	clock.advance(holdStatusEvery)
	require.Equal(t, holdBatch{1, status, 2, 1}, receive(t, batches))
	clock.await(t, replyTimeout)
	clock.advance(replyTimeout)
	clock.await(t, time.Second) // Bước đầu của lịch Q34.
	clock.advance(time.Second)
	require.Equal(t, holdBatch{2, status, 2, 1}, receive(t, batches), "gửi nốt Status cũ")
	require.Equal(t, holdBatch{2, status, 3, 1}, receive(t, batches), "rồi một Status mới")

	stop()
	require.NoError(t, receive(t, done))
}

// Bản ghi mới vào hàng đợi đầy trong lúc Hold đang gửi: Agent bỏ telemetry cũ
// đúng lúc vòng gửi đọc hàng đợi. Mỗi số vẫn tới cổng đúng một lần theo thứ tự,
// hoặc trong một lô, hoặc trong GapNotice khai trước lô kế tiếp. Lô gửi trước
// khi khai khoảng thì cổng thấy đứt số và trả SEQ_GAP như Gateway thật.
func TestHoldDeclaresGapBeforeBatchWhileQueueOverflows(t *testing.T) {
	const (
		rounds = 20 // Mỗi số lần đọc chen giữa dưới đây chạy hai lần.
		full   = 5  // Số bản ghi vừa đầy hàng đợi.
	)
	received := make(chan int64, 16) // Số cuối cổng đã nhận, sau mỗi lần trả lời.
	cfg, id, st := sessionAgent(t, func(_ int, stream uplinkv1.AgentSession_ConnectServer) error {
		next := int64(1) // Số telemetry cổng đang chờ.
		for {
			f, err := stream.Recv()
			if err != nil {
				return err
			}
			var reply *uplinkv1.GatewayFrame
			b, gap := f.GetBatch(), f.GetGapNotice()
			switch {
			case b.GetStream() == uplinkv1.Stream_STREAM_STATUS:
				reply = ackOf(b)
			case b != nil && b.GetFirstSeq() == next:
				next += int64(b.GetCount())
				reply = ackOf(b)
			case b != nil:
				reply = rejectOf(b, uplinkv1.RejectCode_REJECT_CODE_SEQ_GAP, 0)
			case gap.GetFirstSeq() == next:
				next = gap.GetLastSeq() + 1
				reply = ackOf(&uplinkv1.UplinkBatch{Stream: gap.GetStream(), FirstSeq: next})
			default:
				return fmt.Errorf("frame ngoài dự kiến: %v", f)
			}
			if err := stream.Send(reply); err != nil {
				return err
			}
			received <- next - 1
		}
	})
	item := bytes.Repeat([]byte{7}, 100) // 102 byte trong lô.
	require.NoError(t, st.SetQueueLimit(full*102))
	cfg.Clock = &unpacedClock{}
	stop, done := startHold(t, cfg, id, st)
	for round := range rounds {
		_, _, err := st.Enqueue(t.Context(), uplinkv1.Stream_STREAM_TELEMETRY, slices.Repeat([][]byte{item}, full))
		require.NoError(t, err) // Hàng đợi đầy, Hold bắt đầu gửi.
		// Tệp chỉ có một kết nối nên mỗi lần đọc ở đây xen vào giữa hai lần
		// đọc của Hold. Đổi số lần đọc để bản ghi kế tiếp tới ở mọi thời điểm.
		for range round % 10 {
			_, err := st.QueuedRecords(t.Context(), uplinkv1.Stream_STREAM_TELEMETRY)
			require.NoError(t, err)
		}
		_, last, err := st.Enqueue(t.Context(), uplinkv1.Stream_STREAM_TELEMETRY, [][]byte{item})
		require.NoError(t, err)
		for got := int64(0); got != last; {
			select {
			case got = <-received:
			case err := <-done:
				require.FailNow(t, "Hold dừng giữa chừng", "lượt %d: %v", round, err)
			}
		}
	}
	stop()
	require.NoError(t, receive(t, done))
}

// TestHoldReportsCommandsBeforeBacklog: Máy vừa nối lại còn dồn nhiều telemetry mà
// server gửi lệnh. Kết quả lệnh đi trước lô telemetry kế tiếp, không chờ cả hàng dồn:
// nếu chờ, Console hiện Đã gửi nhiều phút dù Agent đã quét (Q32). Gateway hẹn gửi lại
// kết quả lệnh thì telemetry vẫn đi, và Agent chờ đủ hẹn mới gửi lại kết quả.
func TestHoldReportsCommandsBeforeBacklog(t *testing.T) {
	batches := make(chan holdBatch, 16)
	var throttled atomic.Bool
	cfg, id, st := sessionAgent(t, func(n int, stream uplinkv1.AgentSession_ConnectServer) error {
		record := recordTo(batches, n)
		for {
			f, err := stream.Recv()
			if err != nil {
				return err
			}
			b := f.GetBatch()
			if b == nil {
				continue // Heartbeat.
			}
			record(b)
			reply := ackOf(b)
			if b.GetStream() == uplinkv1.Stream_STREAM_COMMAND_RESULT && throttled.Load() {
				reply = rejectOf(b, uplinkv1.RejectCode_REJECT_CODE_RETRY_LATER, 20*time.Second)
			}
			if err := stream.Send(reply); err != nil {
				return err
			}
		}
	})
	clock := newManualClock()
	cfg.Clock = clock
	telemetry, results := uplinkv1.Stream_STREAM_TELEMETRY, uplinkv1.Stream_STREAM_COMMAND_RESULT
	report := func() {
		t.Helper()
		_, _, err := st.Enqueue(t.Context(), results, [][]byte{{1}})
		require.NoError(t, err)
	}
	enqueueRecords(t, st, 4*uplinkcontract.MaxBatchRecords) // Bốn lô, lô sau chờ nhịp 100 bản ghi/giây.
	report()
	stop, done := startHold(t, cfg, id, st)
	require.Equal(t, holdBatch{1, results, 1, 1}, receive(t, batches), "có sẵn kết quả thì gửi trước")
	// Hàng đợi dài hơn một lô: Status đi trước phần gửi bù (LLD 9.4 mục 21.1).
	require.Equal(t, holdBatch{1, uplinkv1.Stream_STREAM_STATUS, 1, 1}, receive(t, batches))
	require.Equal(t, holdBatch{1, telemetry, 1, 256}, receive(t, batches))

	pace := 2560 * time.Millisecond // Nhịp của một lô 256 bản ghi.
	clock.await(t, pace)
	report() // Agent vừa nhận lệnh trong lúc đang gửi bù.
	clock.advance(pace)
	require.Equal(t, holdBatch{1, results, 2, 1}, receive(t, batches), "chen vào giữa hai lô telemetry")
	require.Equal(t, holdBatch{1, telemetry, 257, 256}, receive(t, batches))

	throttled.Store(true)
	clock.await(t, pace)
	report()
	clock.advance(pace)
	require.Equal(t, holdBatch{1, results, 3, 1}, receive(t, batches))
	require.Equal(t, holdBatch{1, telemetry, 513, 256}, receive(t, batches), "kết quả bị hẹn lại không chặn telemetry")
	clock.await(t, pace)
	clock.advance(pace)
	require.Equal(t, holdBatch{1, telemetry, 769, 256}, receive(t, batches), "chưa đủ hẹn thì chưa gửi lại kết quả")
	throttled.Store(false)
	clock.await(t, 20*time.Second-pace) // Phần còn lại của hẹn.
	clock.advance(20*time.Second - pace)
	require.Equal(t, holdBatch{1, results, 3, 1}, receive(t, batches))
	stop()
	require.NoError(t, receive(t, done))
}

// unpacedClock là đồng hồ của ca thử không muốn chờ nhịp gửi bù: mỗi lần hỏi
// đã qua thêm một giờ nên lô kế tiếp luôn tới lượt. Hẹn giờ không bao giờ tới.
// Chỉ goroutine của Hold dùng nó.
type unpacedClock struct{ hours int }

// Now trả giờ muộn hơn lần hỏi trước một giờ.
func (c *unpacedClock) Now() time.Time {
	c.hours++
	return time.Unix(0, 0).Add(time.Duration(c.hours) * time.Hour)
}

// After trả kênh không bao giờ có giá trị.
func (c *unpacedClock) After(time.Duration) <-chan time.Time { return nil }

// Gateway không nhận Status (UNSUPPORTED_VERSION: bản Gateway chưa đọc được):
// luồng STATUS dừng để đối soát. Tới chu kỳ sau Agent không xếp thêm Status
// nào nữa, vì không ai gửi hay xoá chúng; dữ liệu sự kiện vẫn đi tiếp.
func TestHoldStopsQueueingStatusOnceRefused(t *testing.T) {
	batches := make(chan holdBatch, 16)
	cfg, id, st := sessionAgent(t, func(n int, stream uplinkv1.AgentSession_ConnectServer) error {
		for {
			b, err := nextBatch(stream)
			if err != nil {
				return err
			}
			recordTo(batches, n)(b)
			reply := ackOf(b)
			if b.GetStream() == uplinkv1.Stream_STREAM_STATUS {
				reply = rejectOf(b, uplinkv1.RejectCode_REJECT_CODE_UNSUPPORTED_VERSION, 0)
			}
			if err := stream.Send(reply); err != nil {
				return err
			}
		}
	})
	clock := newManualClock()
	cfg.Clock = clock
	stop, done := startHold(t, cfg, id, st)
	require.Equal(t, holdBatch{1, uplinkv1.Stream_STREAM_STATUS, 1, 1}, receive(t, batches))
	for range 2 {
		clock.await(t, holdStatusEvery)
		clock.advance(holdStatusEvery)
	}
	clock.await(t, holdStatusEvery) // Hai chu kỳ đã xử lý xong.

	queued, err := st.QueuedRecords(t.Context(), uplinkv1.Stream_STREAM_STATUS)
	require.NoError(t, err)
	require.Equal(t, int64(1), queued, "chỉ còn Status bị từ chối, giữ để đối soát")
	enqueueRecords(t, st, 1)
	require.Equal(t, holdBatch{1, uplinkv1.Stream_STREAM_TELEMETRY, 1, 1}, receive(t, batches))
	stop()
	require.NoError(t, receive(t, done))
}

// Dừng tiến trình ở bất kỳ lúc nào cũng không để lại goroutine: đang chờ Ack
// có hạn, hay đang chờ tới giờ nối lại.
func TestHoldStopsCleanlyWhileWaiting(t *testing.T) {
	for _, tt := range []struct {
		name   string
		script connectScript // Vai Gateway sau khi nhận lô đầu.
		wait   time.Duration // Lần hẹn giờ cho biết Agent đã tới đúng chỗ chờ.
	}{
		{
			name:   "chờ Ack",
			script: func(_ int, stream uplinkv1.AgentSession_ConnectServer) error { <-stream.Context().Done(); return nil },
			wait:   30 * time.Second,
		},
		{
			name: "chờ nối lại",
			script: func(_ int, stream uplinkv1.AgentSession_ConnectServer) error {
				return stream.Send(closedFrame(uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE, 5*time.Second))
			},
			wait: 5 * time.Second,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			received := make(chan struct{}, 1)
			cfg, id, st := sessionAgent(t, func(n int, stream uplinkv1.AgentSession_ConnectServer) error {
				if _, err := nextBatch(stream); err != nil {
					return err
				}
				received <- struct{}{}
				return tt.script(n, stream)
			})
			clock := newManualClock()
			cfg.Clock, cfg.ReplyTimeout = clock, 30*time.Second
			stop, done := startHold(t, cfg, id, st)
			receive(t, received)
			clock.await(t, tt.wait)

			stop()
			require.NoError(t, receive(t, done))
			requireNoAgentGoroutines(t)
		})
	}
}

// Lệnh session giữ phiên bằng Hold: in một dòng khi hàng đợi còn sót từ lần
// chạy trước đã được Ack (lab đọc dòng này), chạy tiếp, và kết thúc không lỗi
// khi nhận tín hiệu dừng.
func TestSessionCommandReportsThenHolds(t *testing.T) {
	batches := make(chan holdBatch, 16)
	g := newSessionGateway(t, func(n int, stream uplinkv1.AgentSession_ConnectServer) error {
		return ackUntil(stream, nil, recordTo(batches, n))
	})
	statePath := filepath.Join(t.TempDir(), "agent.db")
	setSimEnv(t, g, statePath)
	t.Setenv("EDR_AGENT_SIM_SUPPORTS_UNINSTALL_SECRET", "false") // Cổng giả của ca này không gửi bí mật.
	st, err := OpenState(t.Context(), statePath)
	require.NoError(t, err)
	enqueueRecords(t, st, 3)
	require.NoError(t, st.Close())

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	stdout, printed := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- Main(ctx, []string{cmdSession}, printed) }()
	lines := bufio.NewReader(stdout)
	for _, want := range []string{`^program version=1\.0\.0 slot=a trial=false\n$`, `^session agent_id=[0-9a-f-]{36} acked=3 acked_seq=3\n$`} {
		line, err := lines.ReadString('\n')
		require.NoError(t, err)
		require.Regexp(t, want, line)
	}
	require.Empty(t, done, "in xong vẫn giữ phiên")

	stop()
	require.NoError(t, receive(t, done))
}
