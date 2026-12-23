package integration

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentgateway"
)

// Gateway hết chỗ xử lý lô (ticket 04 Phase 2; kế hoạch Q22). Lab đặt trần 2
// lô đồng thời thay cho 64 mặc định để dựng quá tải rẻ. Hai Agent giữ hai
// chỗ (lô của chúng đang chờ broker). Agent thứ ba vẫn mở được phiên
// (HelloResult) và lô của nó nhận ngay RETRY_LATER kèm đúng 1 giây, không
// chờ chỗ trống. Trong lúc quá tải kéo dài hơn ba chu kỳ heartbeat, Gateway
// vẫn đọc heartbeat của Agent thứ ba nên không đóng phiên vì im lặng. Khi hai
// lô kia xong, Agent thứ ba gửi lại trên cùng phiên và nhận Ack.
func TestGatewayOverloadAnswersRetryLaterAndKeepsServingSessions(t *testing.T) {
	t.Parallel()
	writer := newBlockingWriter()
	heartbeat := time.Second // Phiên im lặng 3 giây thì bị đóng.
	l := startLabWith(t, labOptions{
		rawWriter:            writer.wrap, // Giữ hai lô đầu trước broker tới khi test gọi release.
		maxConcurrentBatches: 2,           // Hai lô đang giữ là hết chỗ, lô thứ ba bị hẹn lại.
		heartbeat:            heartbeat,   // Ngắn để ba chu kỳ heartbeat chỉ mất 3 giây.
		// Hai lô bị giữ suốt lúc Agent thứ ba đăng ký rồi thêm 3,5 giây, sát
		// hạn ghi bus 5 giây mặc định: máy chậm thì Gateway hết hạn trước và
		// trả RETRY_LATER thay vì Ack. Đặt bằng hạn sống của phiên, nên hạn
		// ghi bus không bao giờ hết trước chính phiên đang chờ Ack.
		busWriteTimeout: sessionTimeout,
	})
	token := l.createToken(t, 3)
	items := telemetryItems(t, 1, 3)

	t.Cleanup(writer.release) // Test dừng giữa chừng thì không giữ Gateway tới hết hạn ghi.

	// Hai Agent chiếm hai chỗ: lô của chúng dừng ở bước ghi bus. Trả lời được
	// kiểm ở goroutine test, vì require không được gọi từ goroutine khác.
	replies := make(chan *uplink.GatewayFrame, 2)
	for range 2 {
		id, st := enrolledAgent(t, l, token)
		session := openSession(t, l, id, st)
		frame := batchFrame(1, uint32(len(items)), mustPayload(t, items)) // #nosec G115 -- 3 bản ghi
		go func() {
			reply, err := session.Send(frame)
			if err != nil {
				reply = nil // Lỗi phiên: kênh nhận nil, kiểm Ack bên dưới báo đỏ.
			}
			replies <- reply
		}()
	}
	writer.waitEntered(t, 2)

	id, st := enrolledAgent(t, l, token)
	third := openSession(t, l, id, st) // Quản lý phiên vẫn chạy khi hết chỗ.
	reject := sendBatch(t, third, 1, items).GetReject()
	require.Equal(t, uplink.RejectCode_REJECT_CODE_RETRY_LATER, reject.GetCode(), "quá tải")
	require.EqualValues(t, 1000, reject.GetRetryAfterMs(), "quá tải hẹn tối thiểu 1 giây")

	// Quá tải lâu hơn ba chu kỳ heartbeat: phiên thứ ba vẫn sống nhờ heartbeat.
	time.Sleep(3*heartbeat + 500*time.Millisecond)
	writer.release()
	for range 2 {
		requireAck(t, <-replies, 3)
	}
	requireAck(t, sendBatch(t, third, 1, items), 3)
	require.Len(t, rawEnvelopes(t, id.AgentID), 1)
}

// blockingWriter bọc bộ ghi bus thật: mọi lần ghi dừng trước broker tới khi
// test gọi release (hoặc hết hạn ghi của Gateway), để giữ chỗ xử lý lô của
// Gateway trong lúc test kiểm hành vi quá tải.
type blockingWriter struct {
	real    agentgateway.RawBatchWriter // Bộ ghi Kafka thật của lab.
	entered chan struct{}               // Mỗi lần ghi bắt đầu gửi một giá trị.
	gate    chan struct{}               // Đóng thì mọi lần ghi đi tiếp.
	once    sync.Once                   // release gọi nhiều lần cũng chỉ đóng gate một lần.
}

// newBlockingWriter tạo bộ ghi đang chặn.
func newBlockingWriter() *blockingWriter {
	return &blockingWriter{entered: make(chan struct{}, 64), gate: make(chan struct{})}
}

// wrap là hàm cho labOptions.rawWriter: nhớ bộ ghi thật rồi trả chính w.
func (w *blockingWriter) wrap(real agentgateway.RawBatchWriter) agentgateway.RawBatchWriter {
	w.real = real
	return w
}

// WriteRawBatches hiện thực agentgateway.RawBatchWriter: báo đã vào, chờ
// release rồi ghi thật; ctx hết hạn trước thì trả lỗi của ctx.
func (w *blockingWriter) WriteRawBatches(ctx context.Context, envelopes []*rawv1.RawUplinkBatch) error {
	w.entered <- struct{}{}
	select {
	case <-w.gate:
	case <-ctx.Done():
		return ctx.Err()
	}
	return w.real.WriteRawBatches(ctx, envelopes)
}

// waitEntered chờ tới khi đã có n lần ghi dừng ở bộ ghi.
func (w *blockingWriter) waitEntered(t *testing.T, n int) {
	t.Helper()
	for range n {
		select {
		case <-w.entered:
		case <-time.After(10 * time.Second):
			t.Fatalf("Gateway không ghi đủ %d lô lên bus", n)
		}
	}
}

// release cho mọi lần ghi đang chờ và sau này đi thẳng xuống bộ ghi thật.
func (w *blockingWriter) release() {
	w.once.Do(func() { close(w.gate) })
}
