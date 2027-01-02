package agentsim

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/encoding/protowire"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// SessionClosedError: Gateway đóng phiên bằng SessionClosed (06.1, "Lỗi và
// hành vi reconnect"). Phía gọi đọc Reason để biết nối lại hay dừng.
type SessionClosedError struct {
	// Reason: lý do Gateway gửi.
	Reason uplinkv1.CloseReason
	// RetryAfter: thời gian chờ tối thiểu trước khi nối lại; 0 khi không có.
	RetryAfter time.Duration
}

// Error mô tả lỗi cho log.
func (e *SessionClosedError) Error() string {
	return fmt.Sprintf("cổng agent đóng phiên: %s (chờ %s)", e.Reason, e.RetryAfter)
}

// RejectError: Gateway trả Reject cho một lô (06.1). Phiên vẫn mở.
type RejectError struct {
	// Reject: frame Gateway gửi (mã, expected_seq, retry_after_ms).
	Reject *uplinkv1.Reject
}

// Error mô tả lỗi cho log.
func (e *RejectError) Error() string {
	return fmt.Sprintf("cổng agent từ chối lô %s từ %d: %s (expected_seq=%d)",
		e.Reject.GetStream(), e.Reject.GetFirstSeq(), e.Reject.GetCode(), e.Reject.GetExpectedSeq())
}

// StreamStoppedError: luồng đã dừng để đối soát vì Gateway từ chối một lô
// bằng mã mà gửi lại cùng dữ liệu không bao giờ qua được (06.1 "Lỗi và hành
// vi reconnect"; kế hoạch Q34). Flush không gửi gì; bản ghi chưa Ack còn
// nguyên trong hàng đợi.
type StreamStoppedError struct {
	// Stream: luồng đã dừng.
	Stream uplinkv1.Stream
	// Code: SEQ_CONFLICT, INVALID_BATCH hoặc UNSUPPORTED_VERSION.
	Code uplinkv1.RejectCode
	// FirstSeq: first_seq của lô bị từ chối.
	FirstSeq int64
}

// Error mô tả lỗi cho log, không kèm nội dung bản ghi.
func (e *StreamStoppedError) Error() string {
	return fmt.Sprintf("luồng %s đã dừng để đối soát từ số %d: %s", e.Stream, e.FirstSeq, e.Code)
}

// stopsStream cho biết mã Reject có làm luồng dừng để đối soát không (06.1
// "Lỗi và hành vi reconnect"; kế hoạch Q34): nội dung đổi khi đang giữ chỗ,
// lô sai cấu trúc hay kiểu lô chưa hỗ trợ là lỗi phần mềm của Agent, gửi lại
// y hệt chỉ nhận lại cùng mã. RETRY_LATER (tạm thời) và SEQ_GAP (gửi từ
// expected_seq) không làm dừng.
//
// Tham số:
//   - code: mã trong Reject.
//
// Trả true với SEQ_CONFLICT, INVALID_BATCH, UNSUPPORTED_VERSION.
func stopsStream(code uplinkv1.RejectCode) bool {
	switch code {
	case uplinkv1.RejectCode_REJECT_CODE_SEQ_CONFLICT,
		uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH,
		uplinkv1.RejectCode_REJECT_CODE_UNSUPPORTED_VERSION:
		return true
	}
	return false
}

// heldForNextSession cho biết một lô bị từ chối UNSUPPORTED_VERSION có được giữ
// lại và thử ở phiên sau không, thay vì dừng luồng để đối soát. Đúng với hai loại
// lô mà Gateway bị lùi về bản cũ chưa biết nhận: kết quả lệnh (LLD 9.3 mục 7 quy
// tắc 11) và bản kê cách ly (LLD 9.4 mục 8.1).
//
// Tham số:
//   - stream:  luồng của lô.
//   - version: payload_version của lô; luồng SCAN phiên bản 1 thì mọi Gateway đều
//     nhận, nên bị từ chối vẫn là lỗi phần mềm.
func heldForNextSession(stream uplinkv1.Stream, version uint32) bool {
	return stream == uplinkv1.Stream_STREAM_COMMAND_RESULT ||
		(stream == uplinkv1.Stream_STREAM_SCAN && version == uplinkcontract.ScanPayloadV2)
}

// Session là một phiên AgentSession/Connect đang mở.
type Session struct {
	// conn: kết nối mTLS tới Gateway; Close đóng nó.
	conn *grpc.ClientConn
	// stream: stream hai chiều của Connect.
	stream uplinkv1.AgentSession_ConnectClient
	// cancel: huỷ context của stream khi đóng phiên.
	cancel context.CancelFunc
	// st: trạng thái của máy giả lập, để bỏ bản ghi đã nhận Ack.
	st *State
	// frames: chỗ duy nhất đọc frame của Gateway; nil khi stream chưa mở được.
	frames *frameReader
	// callMu: mỗi lúc chỉ một lời gọi Send chờ trả lời, nên trả lời kế tiếp
	// luôn thuộc về nó.
	callMu sync.Mutex
	// sendMu: grpc-go không cho gọi Send song song trên một stream; vòng
	// heartbeat và Send/Flush cùng gửi nên phải lấy khoá này.
	sendMu sync.Mutex
	// stopHeartbeat: đóng để dừng vòng heartbeat; heartbeatDone đóng khi
	// vòng đã dừng hẳn, để Close không gọi CloseSend lúc vòng còn gửi.
	stopHeartbeat chan struct{}
	heartbeatDone chan struct{}
	// closeOnce: Close gọi lần hai (ví dụ cả defer lẫn t.Cleanup) không đóng
	// kênh stopHeartbeat lần hai (panic).
	closeOnce sync.Once
	// pace: nhịp gửi bù 100 bản ghi/giây (kế hoạch Q22) mà Flush tôn trọng
	// trước mỗi lô. OpenSession tạo bộ nhịp riêng cho phiên; Deliver thay
	// bằng bộ nhịp dùng chung qua các lần nối lại.
	pace *replayPacer
	// firstSends: giờ gửi đầu của lô đang chờ Ack ở mỗi luồng, để
	// AckObservation.FirstElapsed tính từ lần gửi đầu. OpenSession tạo bộ
	// riêng cho phiên; uplinkSender thay bằng bộ dùng chung qua các lần nối
	// lại, như pace, để lần gửi đầu ở phiên cũ vẫn được tính.
	firstSends *firstSendLog
	// hostname: tên Máy ReportStatus gửi trong Status, lấy từ
	// Config.Hostname lúc mở phiên (như HostInfo khi đăng ký).
	hostname string
	// clock: đồng hồ đo thời gian chờ Ack và hạn chờ trả lời (Config.Clock).
	clock Clock
	// replyTimeout: Config.ReplyTimeout; 0 thì chờ trả lời không giới hạn.
	replyTimeout time.Duration
	// onAck: Config.OnAck; nil thì không quan sát.
	onAck func(AckObservation)
	// stopPolicy: Close đóng để dừng goroutine áp policy của phiên; policyDone
	// đóng khi goroutine đó đã thoát. Cả hai nil khi Agent không nhận policy.
	// Close chờ nó thoát trước khi gọi CloseSend, vì grpc-go không cho Send và
	// CloseSend chạy song song; cũng nhờ vậy mà Hello của phiên sau luôn nói
	// đúng bản đang dùng (LLD 9.3 mục 24 bước 3).
	stopPolicy, policyDone chan struct{}
	// desk: báo cáo về bí mật mã gỡ mà phiên còn nợ. OpenSession dùng trước, rồi
	// chỉ goroutine serveSecrets dùng.
	desk *secretDesk
	// stopSecrets, secretsDone: như stopPolicy, policyDone, cho goroutine nhận bí
	// mật mã gỡ giữa phiên. Cả hai nil khi Agent không khai biết kiểm mã.
	stopSecrets, secretsDone chan struct{}
	// upgrades: bên tự nâng cấp và đường hỏi của nó trong phiên này; cả hai nil khi Agent không tự nâng cấp.
	upgrades *upgrader
	upgrade  *upgradeLink
	// content: bên giữ bộ nhận diện và đường xin nạp của nó trong phiên này; cả hai nil khi Agent không nhận bộ nhận diện.
	content     *contentAgent
	contentLink *contentLink
	// trial: Config.trial; nil khi chương trình không chạy thử.
	trial *trialWatch
	// log: Config.Log, cho việc chạy nền của phiên.
	log *slog.Logger
	// held: các luồng Gateway của phiên này không nhận, giữ bản ghi tới phiên sau
	// thay vì dừng để đối soát (heldForNextSession). Chỉ vòng gửi đọc và ghi.
	held map[uplinkv1.Stream]bool
	// beforeTelemetry: việc chen vào ngay trước mỗi lô telemetry, để luồng gấp
	// không chờ hết hàng dồn. nil thì không có. Lỗi của nó dừng lần gửi.
	beforeTelemetry func(context.Context) error
	// Hello: kết quả mở phiên (giờ server, chu kỳ heartbeat, mốc từng luồng).
	Hello *uplinkv1.HelloResult
}

// OpenSession mở phiên mTLS bằng chứng chỉ của agent và gửi Hello (06.1),
// rồi bỏ khỏi hàng đợi các bản ghi tới mốc HelloResult báo.
//
// Tham số:
//   - ctx: sống suốt phiên; huỷ thì phiên đóng.
//   - cfg: địa chỉ Gateway, CA tin cậy và HTTP proxy nếu có.
//   - id:  định danh đã đăng ký (chứng chỉ, khoá, install_id).
//   - st:  trạng thái của máy giả lập (queue_epoch, mốc, hàng đợi).
//
// Trả phiên đã nhận HelloResult; phía gọi gọi Close. Lỗi: *SessionClosedError
// khi Gateway đóng phiên thay vì trả HelloResult; lỗi gRPC hoặc TLS khi
// không kết nối được (chứng chỉ bị từ chối lúc bắt tay hiện ở đây).
func OpenSession(ctx context.Context, cfg Config, id Identity, st *State) (*Session, error) {
	cfg.trial.dialing()
	s, err := openSession(ctx, cfg, id, st)
	if err != nil {
		cfg.trial.lost(err) // Phiên đã mở rồi mới đóng thì goroutine đọc frame báo.
	}
	return s, err
}

// openSession là thân của OpenSession, không báo kết quả cho bên canh lần chạy thử.
func openSession(ctx context.Context, cfg Config, id Identity, st *State) (*Session, error) {
	if id.AgentID == "" {
		return nil, errors.New("máy giả lập chưa đăng ký")
	}
	epoch, err := st.QueueEpoch(ctx)
	if err != nil {
		return nil, err
	}
	acks, err := st.lastAcks(ctx)
	if err != nil {
		return nil, err
	}
	machineGUID, err := st.machineGUID(ctx)
	if err != nil {
		return nil, err
	}
	var policies []*uplinkv1.PolicySectionStatus
	if cfg.policy != nil {
		// Phiên trước đã đóng hẳn nên không còn PolicyUpdate nào đang áp dở.
		if policies, err = cfg.policy.statuses(ctx); err != nil {
			return nil, err
		}
	}
	var upgrade *uplinkv1.UpgradeStatus
	if cfg.upgrader != nil {
		upgrade = cfg.upgrader.hello()
	}
	cert := id.TLSCertificate()
	conn, err := dialGateway(cfg, &cert)
	if err != nil {
		return nil, err
	}
	streamCtx, cancel := context.WithCancel(ctx)
	s := &Session{
		conn: conn, cancel: cancel, st: st, pace: newReplayPacer(cfg.clock()), hostname: cfg.Hostname,
		firstSends:   newFirstSendLog(), // Phiên mở riêng (lệnh send) chỉ đo trong phiên; uplinkSender thay bằng bộ dùng chung.
		clock:        cfg.clock(),       // Đo Ack và hạn chờ bằng cùng đồng hồ với lịch thử lại.
		replyTimeout: cfg.ReplyTimeout,  // Mạng đứt im lặng thì Hello và lô không chờ mãi.
		onAck:        cfg.OnAck,         // Chế độ tải đo thời gian Ack qua đây.
		trial:        cfg.trial,         // Lô bị từ chối vì sai cấu trúc là dấu hiệu bản mới hỏng.
		log:          cfg.logger(),      // Lỗi đĩa khi lưu bí mật giữa phiên không có ai để trả về.
	}
	codeVersion := cfg.uninstallCodeVersion()
	push := pushHandlers{policy: cfg.policy != nil, offers: cfg.SupportsUninstallSecret, secretStates: codeVersion > 0}
	var commands []uplinkv1.CommandKind
	switch {
	case cfg.runner != nil:
		// runner và policy dùng chung một machineTime nên ghi giờ server một lần là đủ.
		push.hello, push.command, commands = cfg.runner.opened, cfg.runner.accept, cfg.supportedCommands()
	case cfg.policy != nil:
		push.hello = cfg.policy.time.opened
	}
	if cfg.upgrader != nil {
		s.upgrades, s.upgrade = cfg.upgrader, newUpgradeLink(s.send)
		push.upgradeAck = s.upgrade.ack
	}
	if cfg.content != nil {
		s.content, s.contentLink = cfg.content, newContentLink(s.send)
		push.contentAnswer = s.contentLink.answer
	}
	if cfg.trial != nil {
		push.ended = cfg.trial.lost
	}
	if first := push.hello; cfg.upgrader != nil || cfg.content != nil || cfg.greeted != nil || cfg.trial != nil {
		push.hello = func(hello *uplinkv1.HelloResult) {
			if first != nil {
				first(hello)
			}
			cfg.trial.entered(hello.GetAcceptsUpgradeReport())
			if s.upgrades != nil {
				s.upgrades.opened(s.upgrade, hello) // Trước mọi PolicyUpdate của phiên, nên đích mới luôn có người để hỏi.
			}
			if s.content != nil {
				s.content.sessionOpened(s.contentLink, hello)
			}
			if cfg.greeted != nil {
				cfg.greeted()
			}
		}
	}
	s.stream, err = uplinkv1.NewAgentSessionClient(conn).Connect(streamCtx)
	var reply *uplinkv1.GatewayFrame
	if err == nil {
		// Đọc trước khi gửi Hello: từ đây mọi frame đi qua một chỗ.
		s.frames = startFrameReader(s.stream, cfg.logger(), push)
		if cfg.policy != nil {
			s.stopPolicy, s.policyDone = make(chan struct{}), make(chan struct{})
			go s.servePolicy(context.WithoutCancel(ctx), cfg.policy)
		}
		// Hello đi qua cùng hạn chờ như lô: mạng đứt đúng lúc mở phiên thì
		// Agent không treo chờ HelloResult.
		reply, err = s.Send(&uplinkv1.AgentFrame{Body: &uplinkv1.AgentFrame_Hello{Hello: &uplinkv1.Hello{
			InstallId:               id.InstallID,
			MachineGuid:             machineGUID,
			AgentVersion:            cfg.version(), // Server so với đích; đây là nơi duy nhất nói "đã lên".
			LastSeenAck:             acks,
			QueueEpoch:              epoch,
			SupportsUninstallSecret: cfg.SupportsUninstallSecret, // Chỉ Agent mới nhận offer.
			SupportedCommands:       commands,                    // Rỗng thì server không gửi lệnh.
			PolicySections:          policies,                    // Mục nào vắng thì server không gửi mục đó.
			UninstallCodeVersion:    codeVersion,                 // 0 thì server không cấp mã gỡ cho Máy này.
			Upgrade:                 upgrade,                     // Việc nâng cấp gần nhất; server bỏ qua khi không có.
		}}})
	}
	if err == nil {
		if s.Hello = reply.GetHelloResult(); s.Hello == nil {
			err = fmt.Errorf("cổng agent trả %T thay vì HelloResult", reply.GetBody())
		}
	}
	for _, c := range s.Hello.GetReceived() {
		if err != nil {
			break
		}
		err = st.ack(ctx, c)
	}
	if err == nil && cfg.SupportsUninstallSecret {
		s.desk = newSecretDesk(&installSecrets{st: st, agentID: id.AgentID}, codeVersion > 0, s.Hello)
		err = s.reconcileUninstallSecret(ctx)
	}
	if err == nil && codeVersion > 0 {
		s.stopSecrets, s.secretsDone = make(chan struct{}), make(chan struct{})
		go s.serveSecrets(context.WithoutCancel(ctx))
	}
	if err != nil {
		s.Close()
		return nil, err
	}
	s.startHeartbeat(time.Duration(s.Hello.GetHeartbeatIntervalSeconds()) * time.Second)
	return s, nil
}

// ReceivedOf đọc mốc của một luồng trong HelloResult: số cuối server đã
// nhận liền mạch, do Agent Management lưu (ADR 0010). Bài thử và lệnh hello
// so mốc qua đây thay vì đọc database.
//
// Tham số:
//   - hello:  HelloResult của phiên (Session.Hello).
//   - stream: luồng cần đọc.
//
// Trả (mốc, true); (0, false) khi HelloResult không có mốc của luồng.
func ReceivedOf(hello *uplinkv1.HelloResult, stream uplinkv1.Stream) (int64, bool) {
	for _, c := range hello.GetReceived() {
		if c.GetStream() == stream {
			return c.GetAckedSeq(), true
		}
	}
	return 0, false
}

// servePolicy áp và trả lời từng PolicyUpdate của phiên, theo thứ tự tới, tới
// khi phiên kết thúc hoặc Close được gọi. Mục đang áp dở lúc đó được làm cho xong; frame còn chờ
// bị bỏ, server gửi lại ở phiên sau vì chuỗi băm trong Hello còn lệch.
//
// Tham số:
//   - ctx:    không huỷ theo phiên, để không bỏ dở giữa một giao dịch.
//   - policy: bên áp policy của Agent.
func (s *Session) servePolicy(ctx context.Context, policy *policyAgent) {
	defer close(s.policyDone)
	for {
		select {
		case <-s.stopPolicy:
			return
		case <-s.frames.ended:
			return
		case update := <-s.frames.policies:
			policy.handle(ctx, update, func(report *uplinkv1.PolicyReport) error {
				return s.send(&uplinkv1.AgentFrame{Body: &uplinkv1.AgentFrame_PolicyReport{PolicyReport: report}})
			})
		}
	}
}

// startHeartbeat chạy vòng gửi Heartbeat theo chu kỳ HelloResult báo (06.1),
// để Gateway không đóng phiên mở lâu mà không có lô nào. Vòng dừng khi
// Close được gọi hoặc lần gửi lỗi (phiên đã hỏng; lần Send/Flush sau báo lỗi).
//
// Tham số:
//   - interval: chu kỳ trong HelloResult; 0 thì không chạy vòng (Gateway
//     không đòi heartbeat).
func (s *Session) startHeartbeat(interval time.Duration) {
	s.stopHeartbeat = make(chan struct{})
	s.heartbeatDone = make(chan struct{})
	if interval <= 0 {
		close(s.heartbeatDone)
		return
	}
	go func() {
		defer close(s.heartbeatDone)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-s.stopHeartbeat:
				return
			case <-ticker.C:
				if err := s.Heartbeat(); err != nil {
					return
				}
			}
		}
	}()
}

// send gửi một frame mà không chờ trả lời, giữ sendMu để không chạy song song
// với vòng heartbeat. Mọi frame của phiên đi qua đây, nên frame không có trả
// lời (Heartbeat, báo cáo bí mật mã gỡ) cũng báo đúng lý do phiên đóng.
//
// Không gọi từ goroutine đọc (frameReader.route): send có thể chờ chính
// goroutine đó.
//
// Tham số:
//   - f: frame gửi đi.
//
// Trả nil khi frame đã giao cho grpc-go. Phiên đã kết thúc thì trả lý do như
// frameReader.err: *SessionClosedError, errStreamEndedWithoutClose hay status
// gRPC. Lỗi khác của stream.Send được bọc nguyên.
func (s *Session) send(f *uplinkv1.AgentFrame) error {
	s.sendMu.Lock()
	err := s.stream.Send(f)
	s.sendMu.Unlock()
	if errors.Is(err, io.EOF) {
		// grpc-go: io.EOF chỉ nghĩa là stream đã kết thúc; lý do thật do
		// goroutine đọc nhận. Nó đọc tới cuối stream nên lần chờ này ngắn.
		<-s.frames.ended
		return s.frames.err
	}
	if err != nil {
		return fmt.Errorf("gửi frame: %w", err)
	}
	return nil
}

// ErrReplyTimeout: Gateway không trả lời trong Config.ReplyTimeout sau khi
// Agent gửi Hello, lô hay GapNotice. Phiên đã bị huỷ; Deliver coi là lỗi tạm
// thời và nối lại theo lịch Q34.
var ErrReplyTimeout = errors.New("cổng agent không trả lời trong hạn chờ")

// Send gửi một frame bất kỳ rồi chờ trả lời: HelloResult, Ack hay Reject. Các
// loại frame khác tới trong lúc chờ đi nơi khác (frameReader). Kịch bản
// thường dùng Flush; test dùng Send để gửi lô sai mà Flush không bao giờ tạo.
//
// Khi Config.ReplyTimeout dương, cả lúc gửi (có thể nghẽn khi mạng đứt và cửa
// sổ gửi của HTTP/2 đã đầy) lẫn lúc chờ trả lời nằm trong hạn đó. Quá hạn thì
// huỷ stream của phiên, nên phiên không dùng được nữa.
//
// Tham số:
//   - f: frame gửi đi.
//
// Trả frame Gateway trả lời; *SessionClosedError khi Gateway đóng phiên;
// ErrReplyTimeout khi quá hạn chờ; lỗi của stream. Phiên đã đóng từ trước thì
// trả ngay lý do đóng.
func (s *Session) Send(f *uplinkv1.AgentFrame) (*uplinkv1.GatewayFrame, error) {
	s.callMu.Lock()
	defer s.callMu.Unlock()
	expired := s.limitReply()
	reply, err := s.sendAndWait(f)
	if expired() {
		// Trả lời về đúng lúc hết hạn cũng bỏ: stream đã bị huỷ.
		return nil, ErrReplyTimeout
	}
	return reply, err
}

// limitReply đặt hạn Config.ReplyTimeout cho một lần chờ Gateway, đo bằng
// Config.Clock. Quá hạn thì huỷ context của stream: Send hay lần chờ frame
// đang chặn trả lỗi ngay, không phải chờ TCP tự bỏ kết nối.
//
// Trả hàm kết thúc lần chờ, phải gọi đúng một lần: nó dừng goroutine canh
// hạn, chờ goroutine đó thoát rồi cho biết đã quá hạn chưa.
func (s *Session) limitReply() (expired func() bool) {
	if s.replyTimeout <= 0 {
		return func() bool { return false }
	}
	timer := s.clock.After(s.replyTimeout)
	timedOut := false // Chỉ đọc sau khi stopped đóng.
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		select {
		case <-timer:
			timedOut = true
			s.cancel()
		case <-done:
		}
	}()
	return func() bool {
		close(done)
		<-stopped
		return timedOut
	}
}

// sendAndWait là thân của Send, không có hạn chờ.
//
// Tham số:
//   - f: frame gửi đi.
//
// Trả frame trả lời hoặc lỗi như Send (trừ ErrReplyTimeout).
func (s *Session) sendAndWait(f *uplinkv1.AgentFrame) (*uplinkv1.GatewayFrame, error) {
	s.frames.discard(s.frames.replies)
	if err := s.send(f); err != nil {
		return nil, err
	}
	return s.frames.wait(s.frames.replies)
}

// Heartbeat gửi một Heartbeat để Gateway biết agent còn sống (06.1). Vòng
// của startHeartbeat gọi theo chu kỳ; test gọi tay khi cần. Gateway không
// trả lời Heartbeat.
//
// Trả lỗi như send, gồm lý do đóng khi phiên đã kết thúc.
func (s *Session) Heartbeat() error {
	return s.send(&uplinkv1.AgentFrame{Body: &uplinkv1.AgentFrame_Heartbeat{Heartbeat: &uplinkv1.Heartbeat{}}})
}

// FlushResult đếm việc một lần Flush đã làm.
type FlushResult struct {
	// Batches: số lô đã gửi.
	Batches int
	// Acked: số bản ghi được Ack lần này (mốc mới − mốc cũ).
	Acked int64
	// AckedSeq: mốc telemetry sau lần Flush.
	AckedSeq int64
	// Gaps: số GapNotice đã được Ack (khoảng đã bỏ khi hàng đợi đầy).
	Gaps int
	// Dropped: số bản ghi các GapNotice đó khai đã bỏ; không tính vào Acked
	// vì server không nhận các bản ghi này.
	Dropped int64
}

// Flush gửi mọi bản ghi telemetry còn trong hàng đợi, mỗi lô trong hai trần
// của hợp đồng (uplinkcontract.MaxBatchRecords bản ghi và
// uplinkcontract.MaxBatchPayloadBytes payload; kế hoạch Q12), chờ Ack của
// từng lô rồi bỏ bản ghi đã nhận trước khi gửi lô sau (06.1, kế hoạch Q22:
// mỗi luồng chỉ một lô chờ Ack), và không gửi nhanh hơn 100 bản ghi/giây
// (nhịp gửi bù, chờ bằng Config.Clock).
//
// Có khoảng đã bỏ khi hàng đợi đầy thì gửi GapNotice của khoảng trước mọi
// lô và chờ Ack của nó (06.1 "Khai báo khoảng đã bỏ"): server chỉ nhận lô
// bắt đầu ngay sau mốc, nên lô gửi trước sẽ bị SEQ_GAP. GapNotice cũng là
// "một lô chờ Ack" của luồng. Khoảng đọc sau khi HelloResult đã cắt phần
// server có, nên chỉ khai phần server chưa xác nhận.
//
// Tham số:
//   - ctx: huỷ thì dừng giữa chừng; bản ghi chưa Ack vẫn ở hàng đợi.
//
// Trả số lô, số bản ghi đã Ack, số GapNotice và số bản ghi đã khai bỏ. Lỗi:
// *StreamStoppedError khi luồng đã dừng để đối soát từ trước (không gửi
// gì); *RejectError khi Gateway từ chối một lô hay GapNotice (dừng ở đó;
// với SEQ_CONFLICT, INVALID_BATCH, UNSUPPORTED_VERSION thì luồng được ghi là
// đã dừng trước khi trả lỗi; INVALID_GAP mà declareGap không sửa được thì
// không ghi dừng, khoảng giữ nguyên cho lần sau); *SessionClosedError; lỗi
// của stream hay tệp trạng thái.
func (s *Session) Flush(ctx context.Context) (FlushResult, error) {
	return s.flushStream(ctx, uplinkv1.Stream_STREAM_TELEMETRY, uplinkcontract.TelemetryPayloadV1)
}

// flushStream là thân của Flush cho một luồng bất kỳ: khai khoảng đã bỏ
// (chỉ telemetry có), rồi gửi từng lô chờ Ack như Flush mô tả. ReportStatus
// dùng nó cho STREAM_STATUS, vì Status cũng đi qua giữ chỗ, ghi bus và xác
// nhận như lô sự kiện (06.1 "Phân loại trên bus").
//
// Tham số:
//   - ctx:            huỷ thì dừng giữa chừng; bản ghi chưa Ack vẫn ở hàng đợi.
//   - stream:         luồng cần gửi.
//   - payloadVersion: payload_version thường của kiểu lô trên luồng đó
//     (uplinkcontract.TelemetryPayloadV1, uplinkcontract.StatusPayloadV1); bản
//     ghi có phiên bản riêng thì lô của nó dùng phiên bản đó.
//
// Trả và lỗi như Flush, với mốc và Ack của chính luồng stream.
func (s *Session) flushStream(ctx context.Context, stream uplinkv1.Stream, payloadVersion uint32) (FlushResult, error) {
	var res FlushResult
	if err := s.st.checkRunning(ctx, stream); err != nil {
		return res, err
	}
	if s.held[stream] {
		return res, nil
	}
	for {
		// Đọc lô trước, khoảng sau: Enqueue chạy song song có thể bỏ bản ghi
		// cũ và ghi khoảng mới giữa hai lần đọc. Khoảng chỉ mất đi khi vòng
		// này lưu Ack, nên lần đọc sau không thấy khoảng nghĩa là lúc đọc lô
		// cũng chưa có, và lô bắt đầu ngay sau mốc. Đọc ngược lại thì lô có
		// thể nhảy qua khoảng chưa khai và bị SEQ_GAP.
		batch, err := s.st.pending(ctx, stream, uplinkcontract.MaxBatchRecords, uplinkcontract.MaxBatchPayloadBytes)
		if err != nil {
			return res, err
		}
		first, items, version := batch.first, batch.items, payloadVersion
		if batch.version != streamVersion {
			version = batch.version
		}
		gap, err := s.st.pendingGap(ctx, stream)
		if err != nil {
			return res, err
		}
		if gap != nil {
			if err := s.declareGap(ctx, gap, &res); err != nil {
				return res, err
			}
			continue // Khoảng đã cắt khỏi tệp; vòng sau gửi lô từ ngay sau khoảng.
		}
		if len(items) == 0 {
			return res, nil
		}
		// Chờ tới lượt theo nhịp gửi bù trước khi gửi; lô đầu đi ngay.
		// Status và kết quả lệnh không phải dữ liệu gửi bù mà là ảnh chụp hiện
		// tại, vài bản ghi một lần, nên không tính vào nhịp 100 bản ghi/giây
		// (kế hoạch Q22).
		if stream != uplinkv1.Stream_STREAM_STATUS && stream != uplinkv1.Stream_STREAM_COMMAND_RESULT {
			if err := s.pace.reserve(ctx, len(items)); err != nil {
				return res, err
			}
		}
		if stream == uplinkv1.Stream_STREAM_TELEMETRY && s.beforeTelemetry != nil {
			if err := s.beforeTelemetry(ctx); err != nil {
				return res, err
			}
		}
		// Giờ ngay trước khi gửi: thời gian Ack tính cả lúc gửi bị nghẽn.
		sentAt := s.clock.Now()
		// Giờ lần gửi đầu của lô cùng số đầu, có thể ở lần gửi trước bị
		// RETRY_LATER hay hết hạn chờ, kể cả ở phiên đã đóng.
		firstAt := s.firstSends.sent(stream, first, sentAt)
		reply, err := s.Send(&uplinkv1.AgentFrame{Body: &uplinkv1.AgentFrame_Batch{Batch: &uplinkv1.UplinkBatch{
			Stream:         stream,
			FirstSeq:       first,
			Count:          uint32(len(items)), // #nosec G115 -- tối đa MaxBatchRecords
			PayloadVersion: version,
			// TelemetryBatchV1 và StatusBatchV1 cùng giữ phần tử ở trường 1,
			// nên một cách ghép dùng được cho cả hai luồng.
			Payload: telemetryPayload(items),
		}}})
		if err != nil {
			return res, err
		}
		res.Batches++
		if r := reply.GetReject(); r != nil {
			unsupported := r.GetCode() == uplinkv1.RejectCode_REJECT_CODE_UNSUPPORTED_VERSION
			if unsupported && (heldForNextSession(stream, version) || (s.trial.active() && stream == uplinkv1.Stream_STREAM_STATUS)) {
				if s.held == nil {
					s.held = map[uplinkv1.Stream]bool{}
				}
				s.held[stream] = true
				return res, nil
			}
			// Ghi dừng trước khi báo lỗi: tiến trình bị giết ngay sau đó thì
			// lần chạy sau vẫn không gửi lại lô lỗi.
			if stopsStream(r.GetCode()) && !s.trial.refused() {
				if err := s.st.stopStream(ctx, stream, r.GetCode(), r.GetFirstSeq()); err != nil {
					return res, err
				}
			}
			return res, &RejectError{Reject: r}
		}
		ack := reply.GetAck()
		if ack == nil || ack.GetReceived().GetStream() != stream {
			return res, fmt.Errorf("cổng agent trả %T thay vì Ack của luồng %s", reply.GetBody(), stream)
		}
		acked := ack.GetReceived().GetAckedSeq()
		// Ack lũy kế: số bản ghi mới nhận là phần mốc vượt qua đầu lô − 1.
		res.Acked += max(0, acked-(first-1))
		res.AckedSeq = acked
		if err := s.st.ack(ctx, ack.GetReceived()); err != nil {
			return res, err
		}
		if s.onAck != nil {
			// Sau khi mốc đã lưu: quan sát chỉ tính lô Agent đã thật sự bỏ
			// khỏi hàng đợi.
			at := s.clock.Now()
			s.onAck(AckObservation{
				Stream: stream, FirstSeq: first, Records: len(items), AckedSeq: acked,
				Elapsed:      at.Sub(sentAt),  // Chỉ lần gửi nhận Ack.
				FirstElapsed: at.Sub(firstAt), // Từ lần gửi đầu: số đo ngưỡng Ack Q33.
				At:           at,
			})
		}
		if acked < first {
			// Ack không tiến: gửi lại sẽ lặp mãi; dừng để người chạy xem.
			return res, fmt.Errorf("mốc Ack %d không tiến qua lô từ %d", acked, first)
		}
	}
}

// declareGap gửi GapNotice gap, chờ trả lời và lưu mốc mới (06.1 "Khai báo
// khoảng đã bỏ" bước 1 và 3). Ack lưu bằng State.ack, vốn xoá luôn khoảng
// tới mốc.
//
// INVALID_GAP kèm expected_seq lớn hơn first_seq nghĩa là server đã nhận
// liền mạch tới expected_seq − 1 (ví dụ Ack của lô trước bị mất), như mốc
// trong HelloResult: lưu mốc đó, khoảng bị cắt bớt, và vòng Flush sau khai
// báo phần còn lại (06.1 "Lỗi và hành vi reconnect": còn số thì sửa khoảng
// theo expected_seq). Mỗi lần sửa làm khoảng ngắn đi nên không lặp mãi.
//
// Tham số:
//   - ctx: huỷ thì bỏ lần ghi tệp.
//   - gap: GapNotice dựng từ khoảng trong tệp.
//   - res: kết quả Flush đang cộng; tăng Gaps, Dropped và đặt AckedSeq khi
//     có Ack; đặt AckedSeq khi sửa theo expected_seq.
//
// Trả nil khi server đã ghi khoảng hoặc khoảng đã được sửa. Lỗi:
// *RejectError khi Gateway từ chối mà không sửa được (RETRY_LATER khi hết
// chỗ xử lý; INVALID_GAP kèm expected_seq 0 khi luồng hết số, hoặc không
// lớn hơn first_seq: server lùi sau mốc Agent đã lưu, lặp lại là lỗi phần
// mềm); *SessionClosedError; lỗi của stream hay tệp (kể cả expected_seq
// vượt số đã cấp); lỗi khi Ack không phải của luồng hay không tiến qua
// khoảng (gửi lại sẽ lặp mãi).
func (s *Session) declareGap(ctx context.Context, gap *uplinkv1.GapNotice, res *FlushResult) error {
	reply, err := s.Send(&uplinkv1.AgentFrame{Body: &uplinkv1.AgentFrame_GapNotice{GapNotice: gap}})
	if err != nil {
		return err
	}
	if r := reply.GetReject(); r != nil {
		if r.GetCode() != uplinkv1.RejectCode_REJECT_CODE_INVALID_GAP || r.GetExpectedSeq() <= gap.GetFirstSeq() {
			return &RejectError{Reject: r}
		}
		received := &uplinkv1.Cursor{Stream: gap.GetStream(), AckedSeq: r.GetExpectedSeq() - 1}
		if err := s.st.ack(ctx, received); err != nil {
			return err
		}
		res.AckedSeq = received.GetAckedSeq()
		return nil
	}
	ack := reply.GetAck()
	if ack == nil || ack.GetReceived().GetStream() != gap.GetStream() {
		return fmt.Errorf("cổng agent trả %T thay vì Ack của khoảng đã bỏ", reply.GetBody())
	}
	if err := s.st.ack(ctx, ack.GetReceived()); err != nil {
		return err
	}
	acked := ack.GetReceived().GetAckedSeq()
	res.AckedSeq = acked
	if acked < gap.GetLastSeq() {
		return fmt.Errorf("mốc Ack %d không tiến qua khoảng đã bỏ %d–%d", acked, gap.GetFirstSeq(), gap.GetLastSeq())
	}
	res.Gaps++
	res.Dropped += int64(gap.GetDroppedRecords()) // #nosec G115 -- khoảng trong tệp, last − first + 1 ≤ MaxInt64
	return nil
}

// Close dừng vòng heartbeat, đóng chiều gửi, chờ Gateway kết thúc stream rồi
// đóng kết nối. Khi Close trả về, phiên không còn goroutine nào. Gọi nhiều
// lần cũng chỉ đóng một lần.
func (s *Session) Close() {
	s.closeOnce.Do(s.close)
}

// close là thân của Close, chạy đúng một lần.
func (s *Session) close() {
	if s.stopHeartbeat != nil {
		close(s.stopHeartbeat)
		<-s.heartbeatDone
	}
	if s.policyDone != nil {
		close(s.stopPolicy)
		<-s.policyDone
	}
	if s.secretsDone != nil {
		close(s.stopSecrets)
		<-s.secretsDone
	}
	if s.upgrades != nil {
		s.upgrade.close()
		s.upgrades.closed(s.upgrade)
	}
	if s.content != nil {
		s.contentLink.close()
		s.content.sessionClosed(s.contentLink)
	}
	if s.frames != nil {
		_ = s.stream.CloseSend()
		// Goroutine đọc thoát ở EOF: Gateway kịp kết thúc handler trước khi
		// kết nối đóng.
		<-s.frames.stopped
		s.frames.discard(s.frames.secrets) // Offer không ai đọc vẫn mang bí mật.
	}
	s.cancel()
	_ = s.conn.Close()
}

// telemetryPayload ghép các TelemetryItemV1 đã mã hoá thành một
// TelemetryBatchV1 mà không giải mã lại: mỗi bản ghi là một phần tử của
// trường 1 (events), byte giữ nguyên như lúc xếp hàng (06.1: agent giữ
// nguyên byte của từng bản ghi tới khi có Ack).
//
// Tham số:
//   - items: bản ghi lấy từ hàng đợi, theo thứ tự số.
//
// Trả byte của TelemetryBatchV1; không lỗi.
func telemetryPayload(items [][]byte) []byte {
	var out []byte
	for _, item := range items {
		// Trường 1, kiểu length-delimited: đúng cách protobuf mã hoá
		// "repeated TelemetryItemV1 events = 1".
		out = protowire.AppendTag(out, 1, protowire.BytesType)
		out = protowire.AppendBytes(out, item)
	}
	return out
}

// elementPayloadSize là số byte một bản ghi chiếm trong payload của lô: tag
// trường 1, độ dài (varint) và byte của bản ghi, đúng như telemetryPayload
// ghép. Cũng là độ dài payload của lô chỉ chứa bản ghi đó (kế hoạch Q47).
//
// Tham số:
//   - item: bản ghi đã mã hoá.
//
// Trả số byte; không lỗi.
func elementPayloadSize(item []byte) int {
	return protowire.SizeTag(1) + protowire.SizeBytes(len(item))
}
