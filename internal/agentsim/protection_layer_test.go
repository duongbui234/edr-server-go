package agentsim

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// protectionSent là giá trị mong đợi của trường protection, gọn cho bảng ca thử: nil là trường vắng mặt.
func protectionSent(state uplinkv1.ProtectionState, reason uplinkv1.ProtectionReason) *uplinkv1.ProtectionStatus {
	return &uplinkv1.ProtectionStatus{State: state, Reason: reason}
}

// Trường protection của Status đi theo luật Đ22 của LLD 9.4 mục 21.1: lúc tắt hay ngủ giữ trạng thái trước đó nhiều nhất 5
// phút, vừa thức dậy thì để trống tới khi công cụ quét chạy, và Agent làm sai thì báo ngay (ca 36 và 52).
func TestProtectionStatusKeepsPreviousStateWhileStoppingAndSleeping(t *testing.T) {
	const (
		on      = uplinkv1.ProtectionState_PROTECTION_STATE_ON
		off     = uplinkv1.ProtectionState_PROTECTION_STATE_OFF
		failed  = uplinkv1.ProtectionState_PROTECTION_STATE_ERROR
		none    = uplinkv1.ProtectionReason_PROTECTION_REASON_UNSPECIFIED
		turned  = uplinkv1.ProtectionReason_PROTECTION_REASON_TURNED_OFF
		stopped = uplinkv1.ProtectionReason_PROTECTION_REASON_SERVICE_STOPPED
		engine  = uplinkv1.ProtectionReason_PROTECTION_REASON_ENGINE
	)
	st, err := OpenState(t.Context(), filepath.Join(t.TempDir(), "state.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, st.Close()) })
	clock := newManualClock()
	st.SetClock(clock)
	sent := func(want *uplinkv1.ProtectionStatus, step string) {
		t.Helper()
		got, err := st.protectionStatus(t.Context())
		require.NoError(t, err)
		require.True(t, proto.Equal(want, got), "%s: muốn %v, được %v", step, want, got)
	}

	sent(protectionSent(on, none), "Máy mới đang bật")
	require.NoError(t, st.SetProtection(t.Context(), ProtectionModeOff, "turned_off", "tắt trong cài đặt"))
	sent(&uplinkv1.ProtectionStatus{State: off, Reason: turned, Detail: []byte("tắt trong cài đặt")}, "tắt kèm lời giải thích")
	require.NoError(t, st.SetProtection(t.Context(), ProtectionModeOmit, "", ""))
	sent(nil, "Agent bản cũ")
	require.NoError(t, st.SetProtection(t.Context(), ProtectionModeOn, "", ""))

	require.NoError(t, st.StopProtection(t.Context(), false))
	sent(protectionSent(on, none), "vừa bắt đầu tắt: trạng thái trước đó")
	clock.advance(protectionStopHold - time.Millisecond)
	sent(protectionSent(on, none), "chưa quá 5 phút")
	clock.advance(time.Millisecond)
	sent(protectionSent(failed, stopped), "tắt máy bị huỷ, công cụ quét vẫn dừng: báo đúng trạng thái")

	require.NoError(t, st.StopProtection(t.Context(), true))
	sent(protectionSent(off, stopped), "Agent làm sai: báo bị tắt ngay")

	require.NoError(t, st.WakeProtection(t.Context(), false))
	sent(nil, "vừa thức dậy: để trống")
	clock.advance(engineStartDelay)
	sent(protectionSent(on, none), "công cụ quét đã chạy")

	require.NoError(t, st.WakeProtection(t.Context(), true))
	sent(protectionSent(failed, engine), "Agent làm sai lúc thức dậy")
	clock.advance(engineStartDelay)
	sent(protectionSent(on, none), "công cụ quét đã chạy")

	require.NoError(t, st.StopProtection(t.Context(), false))
	require.NoError(t, st.bootProtection(t.Context()))
	clock.advance(protectionStopHold)
	sent(protectionSent(on, none), "khởi động lại thì không còn dấu dừng")

	require.ErrorContains(t, st.SetProtection(t.Context(), "tat", "", ""), "chọn on, off, error hoặc omit")
	require.ErrorContains(t, st.SetProtection(t.Context(), ProtectionModeOff, "vì sao", ""), "lý do")
}

// Trạng thái đổi thì báo gửi Status ngay, nhưng không dày hơn 10 giây; đổi trong lúc đó vẫn được báo ở nhịp xem sau.
func TestProtectionWatchSignalsChangesAtMostEveryTenSeconds(t *testing.T) {
	st, err := OpenState(t.Context(), filepath.Join(t.TempDir(), "state.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, st.Close()) })
	var watch protectionWatch
	start := time.Date(2026, time.December, 30, 8, 0, 0, 0, time.UTC)
	signalled := func(at time.Duration) bool {
		watch.check(t.Context(), st, start.Add(at))
		select {
		case <-st.statusChanged:
			return true
		default:
			return false
		}
	}

	require.False(t, signalled(0), "lần đọc đầu chỉ để nhớ")
	require.False(t, signalled(time.Second), "không đổi")
	require.NoError(t, st.SetProtection(t.Context(), ProtectionModeOff, "turned_off", ""))
	require.True(t, signalled(2*time.Second))
	require.NoError(t, st.SetProtection(t.Context(), ProtectionModeOn, "", ""))
	require.False(t, signalled(11*time.Second), "mới 9 giây từ lần báo trước")
	require.True(t, signalled(12*time.Second))
	require.False(t, signalled(time.Minute))
}

// sentFrame là một lô mà cổng giả nhận: luồng, số bản ghi và, với Status, trạng thái lớp bảo vệ trong đó.
type sentFrame struct {
	stream     uplinkv1.Stream
	count      uint32
	protection []uplinkv1.ProtectionState
}

// recordingGateway trả kịch bản cổng giả Ack mọi lô và đẩy nó vào frames.
func recordingGateway(t *testing.T, frames chan<- sentFrame) connectScript {
	return func(_ int, stream uplinkv1.AgentSession_ConnectServer) error {
		for {
			b, err := nextBatch(stream)
			if err != nil {
				return err
			}
			frame := sentFrame{stream: b.GetStream(), count: b.GetCount()}
			if b.GetStream() == uplinkv1.Stream_STREAM_STATUS {
				var batch uplinkv1.StatusBatchV1
				if err := proto.Unmarshal(b.GetPayload(), &batch); err != nil {
					t.Error(err) // Không dùng require ở goroutine của cổng giả.
				}
				for _, item := range batch.GetEvents() {
					frame.protection = append(frame.protection, item.GetProtection().GetState())
				}
			}
			frames <- frame
			if err := stream.Send(ackOf(b)); err != nil {
				return err
			}
		}
	}
}

// replayClock là đồng hồ của ca gửi bù: hẹn giờ ngắn của nhịp gửi bù tới ngay và dời giờ đúng chừng đó, còn nhịp xem tệp
// (holdWatchEvery) và hẹn từ replayStatusEvery trở lên (chu kỳ Status) không bao giờ tới. An toàn cho nhiều goroutine.
type replayClock struct {
	mu  sync.Mutex
	now time.Time
}

// Now trả giờ giả lập.
func (c *replayClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// After dời giờ thêm d rồi trả kênh đã sẵn giá trị, trừ hai loại hẹn không bao giờ tới.
func (c *replayClock) After(d time.Duration) <-chan time.Time {
	if d == holdWatchEvery || d >= replayStatusEvery {
		return nil // Kênh nil: select không bao giờ chọn nó.
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	ch := make(chan time.Time, 1)
	ch <- c.now
	return ch
}

// replayStatusEvery: chu kỳ Status của ca gửi bù, ngắn hơn một phút để ca không phải gửi hàng chục nghìn bản ghi.
const replayStatusEvery = 10 * time.Second

// Ca 25 của LLD 9.4: nối lại với hàng đợi dài thì Status đi trước, rồi mỗi chu kỳ một lần giữa các lô sự kiện, và một lần
// nữa khi đã gửi hết.
func TestHoldSendsStatusBeforeAndDuringLongReplay(t *testing.T) {
	const batches = 10                 // Khoảng 26 giây gửi bù ở nhịp 100 bản ghi/giây.
	frames := make(chan sentFrame, 32) // Đủ chỗ cho mọi lô nên cổng giả không chờ test.
	cfg, id, st := sessionAgent(t, recordingGateway(t, frames))
	cfg.Clock = &replayClock{now: time.Date(2026, time.December, 30, 8, 0, 0, 0, time.UTC)}
	cfg.StatusEvery = replayStatusEvery
	enqueueRecords(t, st, batches*256)
	stop, done := startHold(t, cfg, id, st)

	var statusAfter []int // Số lô telemetry đã tới trước mỗi Status.
	telemetry := 0
	for telemetry < batches || len(statusAfter) < 4 {
		switch frame := receive(t, frames); frame.stream {
		case uplinkv1.Stream_STREAM_TELEMETRY:
			telemetry++
		case uplinkv1.Stream_STREAM_STATUS:
			require.Equal(t, []uplinkv1.ProtectionState{uplinkv1.ProtectionState_PROTECTION_STATE_ON}, frame.protection)
			statusAfter = append(statusAfter, telemetry)
		}
	}
	stop()
	require.NoError(t, receive(t, done))

	// Một lô 256 bản ghi giữ nhịp 2,56 giây, nên sau mỗi 4 lô là quá 10 giây và Status chen vào trước lô kế tiếp.
	require.Equal(t, []int{0, 4, 8, batches}, statusAfter)
}

// Trạng thái đổi trong lúc phiên đang rảnh thì Status mới đi ngay, không đợi nhịp một phút (mục 21.1).
func TestHoldSendsStatusWhenProtectionChanges(t *testing.T) {
	frames := make(chan sentFrame, 16)
	cfg, id, st := sessionAgent(t, recordingGateway(t, frames))
	clock := newManualClock()
	cfg.Clock = clock
	stop, done := startHold(t, cfg, id, st)
	require.Equal(t, []uplinkv1.ProtectionState{uplinkv1.ProtectionState_PROTECTION_STATE_ON}, receive(t, frames).protection)

	clock.await(t, holdWatchEvery) // Đã đọc lần đầu, thấy "đang bật".
	require.NoError(t, st.SetProtection(t.Context(), ProtectionModeOff, "turned_off", ""))
	clock.advance(holdWatchEvery)
	require.Equal(t, []uplinkv1.ProtectionState{uplinkv1.ProtectionState_PROTECTION_STATE_OFF}, receive(t, frames).protection)

	stop()
	require.NoError(t, receive(t, done))
}
