package agentsim

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// errStreamEndedWithoutClose: Gateway kết thúc stream mà không gửi
// SessionClosed (ví dụ tiến trình Gateway bị giết). Deliver coi là lỗi tạm
// thời và nối lại theo lịch Q34.
var errStreamEndedWithoutClose = errors.New("cổng agent đóng stream mà không gửi SessionClosed")

// frameReader là chỗ duy nhất đọc frame của Gateway trong một phiên. Một
// goroutine đọc liên tục, kể cả khi Agent đang chờ Ack hay không gửi gì, rồi
// chuyển từng frame tới nơi đang chờ loại đó. Nhờ vậy một frame server tự gửi
// xuống không bị hiểu nhầm là Ack, và Agent biết phiên đóng ngay lúc đóng.
//
// Loại frame mới chỉ cần thêm một nhánh ở route.
type frameReader struct {
	// stream: stream của phiên; ngoài run không ai gọi Recv trên nó.
	stream uplinkv1.AgentSession_ConnectClient
	// log: nơi ghi frame bị bỏ (Config.Log).
	log *slog.Logger
	// push: nơi nhận các frame server tự gửi xuống.
	push pushHandlers
	// replies: trả lời cho Hello, lô hay GapNotice. Sức chứa 1 vì mỗi lúc
	// Session.Send chỉ chờ một trả lời; nhờ chỗ chứa, run không phải đợi
	// Send đọc.
	replies chan *uplinkv1.GatewayFrame
	// secrets: bí mật mã gỡ và trạng thái của nó, chung một hộp để giữ thứ tự
	// tới. Offer đầu tiên tới ngay sau HelloResult, có thể trước khi OpenSession
	// kịp chờ nó; các frame sau do Session.serveSecrets đọc. Sức chứa secretBacklog.
	secrets chan *uplinkv1.GatewayFrame
	// policies: PolicyUpdate chờ Session.servePolicy áp và trả lời. Không áp
	// ngay trên goroutine đọc vì trả lời phải gọi send. Sức chứa
	// policyBacklog.
	policies chan *uplinkv1.PolicyUpdate
	// ended: đóng khi phiên kết thúc; chỉ đọc err sau khi kênh này đóng.
	ended chan struct{}
	// err: vì sao phiên kết thúc, luôn khác nil khi ended đã đóng.
	err error
	// stopped: đóng khi goroutine đọc đã thoát, để Close chờ nó.
	stopped chan struct{}
}

// pushHandlers là các hàm nhận frame, chạy trên goroutine đọc nên phải về
// nhanh. Trường nil nghĩa là Agent không khai hỗ trợ loại đó.
type pushHandlers struct {
	// hello: nhận HelloResult trước mọi frame tới sau nó, để giờ server đã có
	// khi PolicyUpdate hay Command được xét.
	hello func(*uplinkv1.HelloResult)
	// command: nhận một lệnh; nil thì frame Command bị bỏ.
	command func(context.Context, *uplinkv1.Command)
	// policy: Agent có nhận policy; false thì frame PolicyUpdate bị bỏ.
	policy bool
	// offers: Agent nhận bí mật mã gỡ; false thì UninstallSecretOffer bị bỏ.
	offers bool
	// secretStates: Agent hiểu trạng thái bí mật gửi giữa phiên; false thì
	// UninstallSecretSession bị bỏ, như Agent cuối Đợt 3.
	secretStates bool
	// upgradeAck: nhận trả lời của một UpgradeReport; nil thì bị bỏ. Không đi qua replies vì Agent hỏi việc nâng cấp trong lúc
	// một lô khác đang chờ Ack.
	upgradeAck func(*uplinkv1.UpgradeAck)
	// contentAnswer: nhận trả lời của một ContentLoadRequest; nil thì bị bỏ. Không đi qua replies vì cùng lý do.
	contentAnswer func(*uplinkv1.ContentLoadAnswer)
	// ended: nhận lý do phiên kết thúc, một lần; nil thì không ai cần biết.
	ended func(error)
}

// startFrameReader chạy goroutine đọc của một phiên. Goroutine thoát khi
// Gateway kết thúc stream hoặc context của stream bị huỷ.
//
// Tham số:
//   - stream: stream vừa mở; từ đây chỉ frameReader được gọi Recv.
//   - log:    nơi ghi frame bị bỏ.
//   - push:   nơi nhận các frame server tự gửi xuống.
func startFrameReader(stream uplinkv1.AgentSession_ConnectClient, log *slog.Logger, push pushHandlers) *frameReader {
	r := &frameReader{
		stream:   stream,
		log:      log,
		push:     push,
		replies:  make(chan *uplinkv1.GatewayFrame, 1),
		secrets:  make(chan *uplinkv1.GatewayFrame, secretBacklog),
		policies: make(chan *uplinkv1.PolicyUpdate, policyBacklog),
		ended:    make(chan struct{}),
		stopped:  make(chan struct{}),
	}
	go r.run()
	return r
}

// run đọc và chuyển frame tới khi phiên kết thúc, ghi lý do vào err rồi đóng
// ended.
func (r *frameReader) run() {
	defer close(r.stopped)
	for {
		f, err := r.stream.Recv()
		if err == nil && f.GetSessionClosed() == nil {
			r.route(f)
			continue
		}
		r.err = endReason(f, err)
		if r.push.ended != nil {
			r.push.ended(r.err)
		}
		close(r.ended)
		break
	}
	// SessionClosed là frame cuối, nhưng Gateway còn kết thúc handler sau đó.
	// Đọc tới lúc stream hết để Close không cắt ngang Gateway.
	for {
		if _, err := r.stream.Recv(); err != nil {
			return
		}
	}
}

// endReason đổi lần đọc cuối của phiên thành lý do phiên kết thúc.
//
// Tham số:
//   - f:   frame SessionClosed; nil khi err khác nil.
//   - err: lỗi của Recv; nil khi Gateway đã gửi SessionClosed.
//
// Trả *SessionClosedError với SessionClosed; errStreamEndedWithoutClose khi
// stream hết mà không có frame đó; còn lại là lỗi của stream (status gRPC, ví
// dụ DEADLINE_EXCEEDED khi Gateway đóng phiên im lặng).
func endReason(f *uplinkv1.GatewayFrame, err error) error {
	switch closed := f.GetSessionClosed(); {
	case errors.Is(err, io.EOF):
		return errStreamEndedWithoutClose
	case err != nil:
		return err
	default:
		return &SessionClosedError{
			Reason:     closed.GetReason(),
			RetryAfter: time.Duration(closed.GetRetryAfterMs()) * time.Millisecond,
		}
	}
}

// route chuyển một frame tới nơi chờ loại đó. Chạy trên goroutine đọc nên mỗi
// nhánh phải xong nhanh, và không được gọi send, Send, Flush hay Close của
// phiên: chúng chờ chính goroutine này.
//
// Tham số:
//   - f: frame vừa đọc, không phải SessionClosed.
func (r *frameReader) route(f *uplinkv1.GatewayFrame) {
	switch body := f.GetBody().(type) {
	case *uplinkv1.GatewayFrame_Command:
		if r.push.command == nil {
			r.drop(f)
			return
		}
		r.push.command(r.stream.Context(), body.Command)
	case *uplinkv1.GatewayFrame_PolicyUpdate:
		if !r.push.policy {
			r.drop(f)
			return
		}
		select {
		case r.policies <- body.PolicyUpdate:
		default: // Dồn quá policyBacklog: không chặn goroutine đọc, Ack và lệnh vẫn phải tới.
			r.drop(f)
		}
	case *uplinkv1.GatewayFrame_HelloResult:
		if r.push.hello != nil {
			r.push.hello(body.HelloResult)
		}
		r.put(r.replies, f)
	case *uplinkv1.GatewayFrame_Ack, *uplinkv1.GatewayFrame_Reject:
		r.put(r.replies, f)
	case *uplinkv1.GatewayFrame_UninstallSecretOffer:
		if !r.push.offers {
			r.drop(f)
			return
		}
		r.put(r.secrets, f)
	case *uplinkv1.GatewayFrame_UninstallSecretSession:
		if !r.push.secretStates {
			r.drop(f)
			return
		}
		r.put(r.secrets, f)
	case *uplinkv1.GatewayFrame_UpgradeAck:
		if r.push.upgradeAck == nil {
			r.drop(f)
			return
		}
		r.push.upgradeAck(body.UpgradeAck)
	case *uplinkv1.GatewayFrame_ContentLoadAnswer:
		if r.push.contentAnswer == nil {
			r.drop(f)
			return
		}
		r.push.contentAnswer(body.ContentLoadAnswer)
	default:
		// Loại frame bản này chưa biết: bỏ qua, phiên chạy tiếp.
		r.drop(f)
	}
}

// put đặt f vào box mà không chờ. Hộp đang đầy nghĩa là Gateway gửi nhiều frame
// cùng loại hơn số Agent chờ: frame sau bị bỏ.
func (r *frameReader) put(box chan<- *uplinkv1.GatewayFrame, f *uplinkv1.GatewayFrame) {
	select {
	case box <- f:
	default:
		r.drop(f)
	}
}

// discard bỏ mọi frame còn sót trong box. Send gọi trước mỗi lần gửi để
// một trả lời không ai chờ không bị hiểu là trả lời của lô mới.
func (r *frameReader) discard(box <-chan *uplinkv1.GatewayFrame) {
	for {
		select {
		case f := <-box:
			r.drop(f)
		default:
			return
		}
	}
}

// drop bỏ một frame, chỉ ghi loại của nó vào log. Frame có thể mang bí mật mã
// gỡ nên bí mật được xoá khỏi bộ nhớ trước khi bỏ.
func (r *frameReader) drop(f *uplinkv1.GatewayFrame) {
	clear(f.GetUninstallSecretOffer().GetSecret())
	r.log.WarnContext(r.stream.Context(), "bỏ frame của Gateway mà không ai chờ", "frame", fmt.Sprintf("%T", f.GetBody()))
}

// wait chờ một frame trong box.
//
// Tham số:
//   - box: hộp của loại frame đang chờ (replies hoặc secrets).
//
// Trả frame; hoặc lý do phiên kết thúc (xem run) khi phiên đóng mà hộp rỗng.
func (r *frameReader) wait(box <-chan *uplinkv1.GatewayFrame) (*uplinkv1.GatewayFrame, error) {
	select {
	case f := <-box:
		return f, nil
	case <-r.ended:
	}
	// Frame tới trước lúc đóng vẫn được dùng: Ack ngay trước SessionClosed là
	// Ack thật. select ở trên chọn ngẫu nhiên khi cả hai kênh cùng sẵn sàng.
	select {
	case f := <-box:
		return f, nil
	default:
		return nil, r.err
	}
}

// endedErr trả lý do phiên đã kết thúc; nil khi phiên còn mở.
func (r *frameReader) endedErr() error {
	select {
	case <-r.ended:
		return r.err
	default:
		return nil
	}
}
