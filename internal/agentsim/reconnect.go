package agentsim

import (
	"context"
	"errors"
	"slices"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Connect mở phiên như OpenSession và tự xử lý lý do đóng phiên mà Agent sửa
// được tại chỗ: QUEUE_EPOCH_RETIRED (06.1, "Hàng đợi đã nghỉ"). Server báo
// hàng đợi của Hello đã nghỉ, thường vì Máy khôi phục ảnh đĩa cũ sau khi
// Agent đã chuyển sang hàng đợi khác. Agent không gửi lại hàng đợi đó: bỏ các
// bản ghi chưa Ack, tạo hàng đợi mới đánh số từ 1, ghi log số bản ghi bỏ
// lại, chờ bước đầu của lịch thử lại Q34 (1 giây ±20%, không dưới
// retry_after_ms) rồi nối lại một lần. Deliver dùng cùng cách xử lý nhưng
// tiếp tục theo lịch Q34 đầy đủ.
//
// Tham số giống OpenSession:
//   - ctx: sống suốt phiên; huỷ trong lúc chờ thì Connect trả ctx.Err().
//   - cfg: địa chỉ Gateway, CA, proxy; cfg.Log nhận dòng log bỏ hàng đợi;
//     cfg.Clock, cfg.Random, cfg.NetworkUp điều khiển lần chờ.
//   - id:  định danh đã đăng ký.
//   - st:  trạng thái máy giả lập; NewQueue thay hàng đợi trong đó.
//
// Trả phiên đã nhận HelloResult. Lỗi: mọi lỗi khác của OpenSession trả
// nguyên (kể cả *SessionClosedError với lý do khác, để phía gọi quyết định);
// lỗi SQLite khi tạo hàng đợi mới; ctx.Err() khi bị huỷ lúc chờ; lỗi của
// lần nối lại (nếu server lại báo QUEUE_EPOCH_RETIRED với hàng đợi vừa tạo
// thì có lỗi phía server, Connect không thử tiếp).
func Connect(ctx context.Context, cfg Config, id Identity, st *State) (*Session, error) {
	session, err := OpenSession(ctx, cfg, id, st)
	closed, retired := retiredQueue(err)
	if !retired {
		return session, err
	}
	if err := replaceRetiredQueue(ctx, cfg, id, st); err != nil {
		return nil, err
	}
	schedule := newRetrySchedule(cfg.random())
	step := schedule.failed(closed.RetryAfter)
	if _, err := waitRetry(ctx, cfg.clock(), cfg.NetworkUp, nil, cfg.random(), step, closed.RetryAfter); err != nil {
		return nil, err
	}
	return OpenSession(ctx, cfg, id, st)
}

// retiredQueue cho biết err có phải Gateway báo hàng đợi đã nghỉ không.
//
// Tham số:
//   - err: lỗi của OpenSession.
//
// Trả (lỗi đóng phiên, true) với SessionClosed QUEUE_EPOCH_RETIRED;
// (nil, false) với mọi lỗi khác và nil.
func retiredQueue(err error) (*SessionClosedError, bool) {
	var closed *SessionClosedError
	if errors.As(err, &closed) && closed.Reason == uplinkv1.CloseReason_CLOSE_REASON_QUEUE_EPOCH_RETIRED {
		return closed, true
	}
	return nil, false
}

// replaceRetiredQueue bỏ hàng đợi đã nghỉ, tạo hàng đợi mới và ghi log số
// bản ghi bỏ lại (06.1 "Simulator nhận QUEUE_EPOCH_RETIRED").
//
// Tham số:
//   - ctx: huỷ thì bỏ giao dịch; hàng đợi cũ giữ nguyên.
//   - cfg: cfg.Log nhận dòng log.
//   - id:  định danh, để gắn agent_id vào log.
//   - st:  trạng thái máy giả lập.
//
// Trả lỗi SQLite của NewQueue.
func replaceRetiredQueue(ctx context.Context, cfg Config, id Identity, st *State) error {
	dropped, err := st.NewQueue(ctx)
	if err != nil {
		return err
	}
	// Số bản ghi bỏ lại là dữ liệu mất hẳn: server đã ghi khoảng loại 2
	// (QUEUE_RECREATED) cho hàng đợi này khi nó nghỉ, còn log này cho người
	// vận hành Máy biết phía agent mất bao nhiêu.
	cfg.logger().WarnContext(ctx, "server báo hàng đợi đã nghỉ; bỏ hàng đợi cũ, tạo hàng đợi mới",
		"agent_id", id.AgentID, "dropped_records", dropped)
	return nil
}

// DeliverReport là kết quả một lần Deliver.
type DeliverReport struct {
	// Received: mốc telemetry server báo trong HelloResult của phiên đầu tiên
	// mở được, trước khi gửi; cho thấy server đã lưu bao nhiêu từ trước.
	Received int64
	// Flush: cộng dồn mọi phiên: số lô đã gửi (kể cả lô bị RETRY_LATER), số
	// bản ghi được Ack, số GapNotice được Ack và số bản ghi chúng khai bỏ,
	// mốc telemetry cuối cùng.
	Flush FlushResult
	// Retries: số lần thất bại tạm thời đã chờ theo lịch Q34 rồi thử lại.
	Retries int
	// Degraded: số lần báo suy giảm (đủ 10 lần thất bại trong một đợt).
	Degraded int
	// Sessions: số phiên đã mở được (nhận HelloResult). Lớn hơn 1 nghĩa là
	// Agent đã nối lại; chế độ tải báo con số này như số lần nối lại + 1.
	Sessions int
}

// Deliver gửi hết bản ghi telemetry đang chờ, như vòng gửi của EDR Agent: mở
// phiên (xử lý hàng đợi đã nghỉ như Connect), gửi từng lô theo nhịp gửi bù,
// rồi gửi một Status (Session.ReportStatus) với tên Máy và hàng đợi sau khi
// gửi (Gateway từ chối Status bằng mã dừng luồng thì chỉ ghi log). Với lỗi
// tạm thời thì chờ theo lịch Q34 rồi thử lại, mãi tới khi hàng đợi rỗng và
// Status đã gửi, gặp lỗi vĩnh viễn hoặc ctx bị huỷ (kế hoạch Q34, Q46).
//
// Lỗi tạm thời: Reject RETRY_LATER (gửi lại trên cùng phiên); SessionClosed
// SERVER_UNAVAILABLE hoặc SERVER_SHUTDOWN, QUEUE_EPOCH_RETIRED (tạo hàng
// đợi mới), lỗi kết nối gRPC, Gateway kết thúc stream không báo lý do, quá
// hạn chờ trả lời (Config.ReplyTimeout) (nối lại phiên mới). Mỗi lần chờ
// không dưới retry_after_ms server gửi kèm. Phiên đóng trong lúc chờ gửi lại
// thì làm theo lý do đóng ngay: dừng, hoặc tính một lần thất bại mới rồi chờ
// nối lại. Lần thất bại thứ 10 liên tiếp của một đợt ghi log suy giảm (trường
// degraded_after_failures) rồi nghỉ 5 phút.
// Lô được Ack hoặc tín hiệu mạng phục hồi đưa lịch về đầu đợt.
//
// Tham số:
//   - ctx: giới hạn thời gian của cả lần gửi; huỷ thì dừng, bản ghi chưa Ack
//     vẫn ở hàng đợi cho lần sau.
//   - cfg: địa chỉ Gateway, CA, proxy; cfg.Clock, cfg.Random, cfg.NetworkUp
//     cho lịch thử lại và nhịp gửi bù; cfg.Log cho log hàng đợi mới và suy giảm.
//   - id:  định danh đã đăng ký.
//   - st:  trạng thái máy giả lập.
//
// Trả báo cáo (vẫn có số đã làm khi lỗi). Lỗi vĩnh viễn trả nguyên:
// *SessionClosedError với REPLACED, DUPLICATE_SESSION, CERT_REVOKED,
// UNENROLLED, PROTOCOL_ERROR; *RejectError với SEQ_GAP, INVALID_GAP hoặc mã
// làm luồng dừng (SEQ_CONFLICT, INVALID_BATCH, UNSUPPORTED_VERSION);
// *StreamStoppedError;
// lỗi tệp trạng thái; ctx.Err() khi bị huỷ.
func Deliver(ctx context.Context, cfg Config, id Identity, st *State) (DeliverReport, error) {
	sender := newUplinkSender(cfg, id, st)
	defer sender.close()
	if err := sender.send(ctx, true); err != nil {
		return sender.report, err
	}
	return sender.total(ctx)
}

// uplinkSender là vòng gửi của một Agent, giữ phiên, lịch thử lại Q34 và
// nhịp gửi bù qua nhiều lần gửi. Deliver dùng một lần rồi đóng; chế độ tải
// (RunLoad) giữ một uplinkSender suốt bài thử để mỗi lần gom (tối đa một
// giây) gửi trên cùng phiên, như Agent thật giữ phiên mở, thay vì bắt tay
// TLS lại mỗi giây. Không an toàn cho nhiều goroutine.
type uplinkSender struct {
	// cfg, id, st: cấu hình nối Gateway, định danh và tệp trạng thái của Agent.
	cfg Config
	id  Identity
	st  *State
	// session: phiên đang mở; nil khi chưa mở hoặc vừa hỏng và chờ nối lại.
	session *Session
	// opened: đã có HelloResult đầu tiên để điền report.Received.
	opened bool
	// schedule: lịch thử lại Q34, giữ qua các lần send để một đợt thất bại
	// kéo dài qua nhiều lần gom vẫn đếm đúng tới lần thứ 10.
	schedule *retrySchedule
	// pace: nhịp gửi bù dùng chung qua các phiên, để nối lại không mở thêm
	// hạn mức 100 bản ghi/giây.
	pace *replayPacer
	// firstSends: giờ gửi đầu của lô đang chờ Ack, dùng chung qua các phiên
	// như pace, để lô gửi lại ở phiên mới vẫn đo Ack từ lần gửi ở phiên cũ.
	firstSends *firstSendLog
	// report: số đã làm cộng dồn qua mọi lần send.
	report DeliverReport
	// extra: các luồng sự kiện gửi thêm sau telemetry trên cùng phiên, theo
	// thứ tự (RunProtection và Hold đặt protectionStreams). nil với Deliver và chế độ
	// tải: chỉ gửi telemetry như trước. Số của các luồng này không cộng vào
	// report.Flush (báo cáo telemetry); phía gọi đọc mốc qua State.Progress.
	extra []payloadStream
	// resultsAfter: chưa gửi lại kết quả lệnh trước giờ này, theo hẹn của
	// Gateway (RETRY_LATER). Giờ 0 là không có hẹn.
	resultsAfter time.Time
	// statusWanted: phía gọi đã từng đòi Status (Deliver, Hold); false thì không chen Status nào vào việc gửi sự kiện.
	statusWanted bool
	// statusOwed: phiên vừa mở lại và chưa có Status nào; lần send này gửi một cái, kể cả khi phía gọi không đòi.
	statusOwed bool
	// lastStatus: giờ Status gần nhất được Ack trên phiên đang mở; giờ 0 khi phiên chưa gửi.
	lastStatus time.Time
}

// payloadStream là một luồng sự kiện cùng payload_version của kiểu lô trên
// luồng đó (uplinkcontract.AlertPayloadV1, ScanPayloadV1), để vòng gửi biết
// ghép lô kiểu nào cho Gateway.
type payloadStream struct {
	// stream: luồng có mốc nhận riêng ở Agent Management.
	stream uplinkv1.Stream
	// version: payload_version Gateway dùng để chọn kiểu lô (06.1).
	version uint32
}

// protectionStreams: hai luồng ngoài telemetry mà Agent giả lập có bản ghi để
// gửi: cảnh báo tại máy trước, lịch sử bảo vệ sau.
var protectionStreams = []payloadStream{
	{stream: uplinkv1.Stream_STREAM_ALERT, version: uplinkcontract.AlertPayloadV1},
	{stream: uplinkv1.Stream_STREAM_SCAN, version: uplinkcontract.ScanPayloadV1},
}

// holdStreams: các luồng Hold gửi sau telemetry: như protectionStreams, thêm
// kết quả lệnh. Có luồng kết quả lệnh thì nó còn được chen trước mỗi lô telemetry
// (LLD 9.3 mục 7 quy tắc 12).
var holdStreams = append(slices.Clone(protectionStreams),
	payloadStream{stream: uplinkv1.Stream_STREAM_COMMAND_RESULT, version: uplinkcontract.CommandResultPayloadV1})

// isCommandResults cho biết p là luồng kết quả lệnh.
func isCommandResults(p payloadStream) bool {
	return p.stream == uplinkv1.Stream_STREAM_COMMAND_RESULT
}

// flushResults gửi các kết quả lệnh đang chờ. Gateway đã hẹn gửi lại (RETRY_LATER) mà
// chưa tới giờ thì không gửi, và trả lại chính lời hẹn đó với phần thời gian còn
// lại. Trả và lỗi như Session.Flush.
func (u *uplinkSender) flushResults(ctx context.Context) (FlushResult, error) {
	if left := u.resultsAfter.Sub(u.cfg.clock().Now()); left > 0 {
		return FlushResult{}, &RejectError{Reject: &uplinkv1.Reject{
			Stream: uplinkv1.Stream_STREAM_COMMAND_RESULT, Code: uplinkv1.RejectCode_REJECT_CODE_RETRY_LATER,
			RetryAfterMs: uint32(left.Milliseconds()), // #nosec G115 -- không vượt lời hẹn 32 bit của Gateway
		}}
	}
	res, err := u.session.flushStream(ctx, uplinkv1.Stream_STREAM_COMMAND_RESULT, uplinkcontract.CommandResultPayloadV1)
	if wait, action := classifyDeliverError(ctx, err); err != nil && action == deliverResend {
		u.resultsAfter = u.cfg.clock().Now().Add(wait)
	}
	return res, err
}

// sendResultsFirst là Session.beforeTelemetry của Hold: Máy vừa nối lại có thể còn
// dồn telemetry nhiều phút, mà server chờ biết Agent đã nhận lệnh trong vài giây.
// Kết quả bị hẹn gửi lại thì telemetry vẫn đi; lỗi khác trả nguyên.
func (u *uplinkSender) sendResultsFirst(ctx context.Context) error {
	_, err := u.flushResults(ctx)
	if _, action := classifyDeliverError(ctx, err); err != nil && action != deliverResend {
		return err
	}
	return nil
}

// newUplinkSender tạo vòng gửi chưa mở phiên.
//
// Tham số:
//   - cfg: cấu hình nối Gateway; cfg.Clock, cfg.Random cho lịch và nhịp.
//   - id:  định danh đã đăng ký.
//   - st:  tệp trạng thái của Agent.
func newUplinkSender(cfg Config, id Identity, st *State) *uplinkSender {
	return &uplinkSender{
		cfg: cfg, id: id, st: st, schedule: newRetrySchedule(cfg.random()), pace: newReplayPacer(cfg.clock()),
		firstSends: newFirstSendLog(), // Sống suốt vòng gửi, qua mọi lần nối lại.
	}
}

// close đóng phiên đang mở, nếu có. Gọi nhiều lần không sao.
func (u *uplinkSender) close() {
	if u.session != nil {
		u.session.Close()
		u.session = nil
	}
}

// total trả số đã làm cộng dồn. Mốc cuối đọc từ tiến độ đã lưu: gồm cả mốc
// HelloResult báo khi lần Flush cuối không còn gì để gửi. Lỗi khi đọc tệp
// trạng thái lỗi.
func (u *uplinkSender) total(ctx context.Context) (DeliverReport, error) {
	progress, err := u.st.Progress(ctx, uplinkv1.Stream_STREAM_TELEMETRY)
	u.report.Flush.AckedSeq = progress.AckedSeq
	return u.report, err
}

// send gửi hết bản ghi telemetry đang chờ trên phiên đang mở (mở phiên mới
// nếu cần), rồi các luồng trong u.extra, rồi một Status khi withStatus hay khi
// phiên vừa mở lại, theo đúng cách xử lý lỗi Deliver mô tả. Telemetry dài hơn
// một lô thì Status đi trước và chen lại mỗi chu kỳ (beforeTelemetry). Phiên còn mở sau khi send trả nil, để
// lần send sau dùng tiếp.
//
// Tham số:
//   - ctx:        huỷ thì dừng giữa chừng; bản ghi chưa Ack vẫn ở hàng đợi.
//   - withStatus: gửi thêm một Status sau khi hàng đợi sự kiện rỗng.
//
// Trả nil khi hàng đợi telemetry và các luồng thêm đều rỗng (và Status đã
// gửi nếu được yêu cầu); lỗi vĩnh viễn như Deliver; ctx.Err() khi bị huỷ.
func (u *uplinkSender) send(ctx context.Context, withStatus bool) error {
	// notBefore: mốc sớm nhất được thử lại theo retry_after_ms đã nhận. Lần
	// chờ dừng giữa chừng vì phiên đóng thì phần còn lại chuyển sang lần chờ
	// nối lại (06.1 "Hàng đợi simulator": luôn chờ đủ retry_after_ms).
	var notBefore time.Time
	u.statusWanted = u.statusWanted || withStatus
	for {
		var err error
		if u.session == nil {
			u.session, err = OpenSession(ctx, u.cfg, u.id, u.st)
			if closed, retired := retiredQueue(err); retired {
				if err := replaceRetiredQueue(ctx, u.cfg, u.id, u.st); err != nil {
					return err
				}
				err = closed // Chờ theo lịch rồi mở phiên với hàng đợi mới.
			}
			if err == nil {
				u.session.pace = u.pace
				u.session.firstSends = u.firstSends
				u.session.beforeTelemetry = u.beforeTelemetry
				u.statusOwed, u.lastStatus = u.statusWanted, time.Time{}
				u.report.Sessions++
				if !u.opened {
					u.opened = true
					u.report.Received, _ = ReceivedOf(u.session.Hello, uplinkv1.Stream_STREAM_TELEMETRY)
				}
			}
		} else {
			// Phiên có thể đã đóng từ lần send trước, lúc không gửi gì. Hàng
			// đợi rỗng thì Flush không chạm tới stream nên phải hỏi ở đây.
			err = u.session.frames.endedErr()
		}
		if err == nil {
			var flushed FlushResult
			flushed, err = u.session.Flush(ctx)
			u.report.Flush.Batches += flushed.Batches
			u.report.Flush.Acked += flushed.Acked
			u.report.Flush.Gaps += flushed.Gaps
			u.report.Flush.Dropped += flushed.Dropped
			if flushed.Acked > 0 || flushed.Gaps > 0 {
				u.schedule.succeeded() // Server nhận được dữ liệu hay khoảng: đợt thất bại kết thúc.
			}
			// Các luồng thêm chỉ gửi khi telemetry đã rỗng: lỗi ở telemetry
			// thì thử lại cả vòng, luồng thêm chờ tới vòng sau như Status.
			for _, more := range u.extra {
				if err != nil {
					break
				}
				var sent FlushResult
				if isCommandResults(more) {
					sent, err = u.flushResults(ctx)
				} else {
					sent, err = u.session.flushStream(ctx, more.stream, more.version)
				}
				if sent.Acked > 0 {
					u.schedule.succeeded()
				}
			}
			if err == nil && (withStatus || u.statusOwed) {
				// Sau khi sự kiện đi hết, để số đo hàng đợi phản ánh lúc đã gửi xong và
				// xếp Status không phải bỏ telemetry nào khi hàng đợi gần đầy (06.1 "Hàng
				// đợi simulator").
				err = u.reportStatus(ctx)
			}
			if err == nil {
				return nil
			}
		}
		retryAfter, action := classifyDeliverError(ctx, err)
		var ended <-chan struct{} // Phiên còn mở trong lúc chờ; nil khi phải nối lại.
		switch action {
		case deliverStop:
			return err
		case deliverReconnect:
			u.close()
		case deliverResend:
			// Phiên vẫn mở (06.1: Reject không đóng phiên); gửi lại trên nó.
			// Nó đóng giữa lúc chờ thì về đầu vòng để làm theo lý do đóng.
			ended = u.session.frames.ended
		}
		now := u.cfg.clock().Now()
		retryAfter = max(retryAfter, notBefore.Sub(now))
		notBefore = now.Add(retryAfter)
		u.report.Retries++
		step := u.schedule.failed(retryAfter)
		if step.Degraded {
			u.report.Degraded++
			u.cfg.logger().WarnContext(ctx, "gửi dữ liệu suy giảm: thất bại liên tiếp, nghỉ trước đợt thử mới",
				"agent_id", u.id.AgentID, "degraded_after_failures", retryRoundAttempts, "rest", step.Wait, "err", err)
		}
		woke, err := waitRetry(ctx, u.cfg.clock(), u.cfg.NetworkUp, ended, u.cfg.random(), step, retryAfter)
		if err != nil {
			return err
		}
		if woke {
			u.schedule.succeeded() // Mạng vừa phục hồi: thử lại như đầu đợt mới.
		}
	}
}

// deliverAction là việc Deliver làm sau một lỗi.
type deliverAction int

const (
	// deliverStop: lỗi vĩnh viễn, trả lỗi cho phía gọi.
	deliverStop deliverAction = iota
	// deliverResend: lỗi tạm thời của một lô, phiên vẫn mở; chờ rồi gửi lại.
	deliverResend
	// deliverReconnect: phiên đã hỏng hoặc chưa mở được; chờ rồi mở phiên mới.
	deliverReconnect
)

// classifyDeliverError phân loại lỗi của OpenSession hoặc Flush cho Deliver
// (06.1 "Lỗi và hành vi reconnect"), tách lỗi tạm thời khỏi lỗi vĩnh viễn.
//
// Tham số:
//   - ctx: context của Deliver; đã huỷ thì mọi lỗi là vĩnh viễn.
//   - err: lỗi khác nil.
//
// Trả retry_after server gửi kèm (0 khi không có) và việc phải làm.
func classifyDeliverError(ctx context.Context, err error) (time.Duration, deliverAction) {
	if ctx.Err() != nil {
		return 0, deliverStop
	}
	var rejected *RejectError
	if errors.As(err, &rejected) {
		if rejected.Reject.GetCode() == uplinkv1.RejectCode_REJECT_CODE_RETRY_LATER {
			return time.Duration(rejected.Reject.GetRetryAfterMs()) * time.Millisecond, deliverResend
		}
		return 0, deliverStop
	}
	var closed *SessionClosedError
	if errors.As(err, &closed) {
		switch closed.Reason {
		case uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE,
			uplinkv1.CloseReason_CLOSE_REASON_SERVER_SHUTDOWN,
			uplinkv1.CloseReason_CLOSE_REASON_QUEUE_EPOCH_RETIRED:
			return closed.RetryAfter, deliverReconnect
		}
		return 0, deliverStop
	}
	// Stream kết thúc không báo lý do, hoặc Gateway im lặng quá hạn chờ
	// (mạng đứt mà TCP chưa báo lỗi): phiên đã hỏng, mở phiên mới.
	if errors.Is(err, errStreamEndedWithoutClose) || errors.Is(err, ErrReplyTimeout) {
		return 0, deliverReconnect
	}
	// Lỗi gRPC của kết nối: Gateway không tới được, kết nối đứt, Gateway
	// đóng phiên im lặng (DEADLINE_EXCEEDED) hay đang quá tải.
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded, codes.Aborted, codes.ResourceExhausted:
		return 0, deliverReconnect
	}
	return 0, deliverStop
}
