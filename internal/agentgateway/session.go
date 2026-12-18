package agentgateway

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Hằng số của phiên (06.1, "Hợp đồng gửi và mở lại phiên").
const (
	// helloTimeout: hạn agent gửi Hello sau khi mở stream. Quá hạn thì đóng,
	// để kết nối mở rồi im lặng không giữ tài nguyên của Gateway.
	helloTimeout = 10 * time.Second
	// missedHeartbeats: số chu kỳ heartbeat Gateway chờ mà không nhận frame
	// nào thì coi agent đã mất và đóng phiên. 3 chu kỳ chịu được một hai
	// heartbeat trễ do mạng mà không đóng nhầm.
	missedHeartbeats = 3
)

// sessionServer hiện thực AgentSession/Connect: phiên mTLS của agent đã
// đăng ký (06.1). Phase 0: Hello → HelloResult, lô → Ack hoặc Reject,
// heartbeat giữ phiên. Chưa ghi Redpanda (việc 2.1), chưa GapNotice, chưa
// đối chiếu mốc, chưa đóng phiên trùng (Phase 2).
type sessionServer struct {
	uplinkv1.UnimplementedAgentSessionServer

	// am: client gRPC nội bộ của Agent Management, để gọi OpenSession.
	am amv1.AgentManagementServiceClient
	// cursors: mốc đã nhận trong database của Gateway.
	cursors *cursorStore
	// heartbeat: chu kỳ heartbeat báo cho agent trong HelloResult; Gateway
	// đóng phiên sau missedHeartbeats chu kỳ không nhận frame nào.
	heartbeat time.Duration
	// openTimeout: hạn chờ Agent Management trả lời OpenSession. Thiếu thì
	// agent treo ở bước mở phiên khi Agent Management treo.
	openTimeout time.Duration
	// instanceID: ID của bản Gateway này, gửi trong OpenSessionRequest.
	instanceID string
	// revocations: danh sách thu hồi trong bộ nhớ; phiên tra lúc mở và đăng
	// ký theo dõi để bị đóng khi chứng chỉ bị thu hồi giữa chừng.
	revocations *RevocationList
	// stopping: đóng khi Gateway bắt đầu dừng; phiên đang mở gửi
	// SessionClosed SERVER_SHUTDOWN rồi kết thúc, để http.Server.Shutdown
	// không phải chờ stream sống lâu tới hết hạn.
	stopping <-chan struct{}
	// log: logger của service.
	log *slog.Logger
}

// errGatewayStopping: Gateway bắt đầu dừng trong lúc phiên chờ frame. Phiên
// gửi SessionClosed SERVER_SHUTDOWN rồi kết thúc (endSession).
var errGatewayStopping = errors.New("cổng agent đang dừng")

// errCertRevoked: chứng chỉ của phiên vừa vào danh sách thu hồi trong lúc
// phiên chờ frame. Phiên gửi SessionClosed CERT_REVOKED rồi kết thúc
// (endSession).
var errCertRevoked = errors.New("chứng chỉ của phiên đã bị thu hồi")

// inbound là một kết quả Recv của stream: frame hoặc lỗi (io.EOF khi agent
// đóng chiều gửi).
type inbound struct {
	frame *uplinkv1.AgentFrame
	err   error
}

// Connect phục vụ một phiên của agent (06.1). Kết nối đã qua requireCertStream
// nên chắc chắn có chứng chỉ do CA nội bộ ký.
//
// Trình tự: lấy agent_id từ chứng chỉ → chờ Hello → OpenSession ở Agent
// Management → tạo hoặc đọc mốc → HelloResult → vòng nhận lô và heartbeat.
//
// Tham số:
//   - stream: stream hai chiều do thư viện gRPC cấp; Context() mang TLS của kết nối.
//
// Trả nil khi phiên kết thúc bình thường (agent đóng, hoặc Gateway đã gửi
// SessionClosed); UNAUTHENTICATED khi chứng chỉ không mang agent_id;
// DEADLINE_EXCEEDED khi agent im quá lâu; lỗi của stream khi mất kết nối.
func (s *sessionServer) Connect(stream uplinkv1.AgentSession_ConnectServer) error {
	ctx := stream.Context()
	chains := verifiedChains(ctx)
	agentID, err := agentIDFromChains(chains)
	if err != nil {
		// Chứng chỉ do CA nội bộ ký nhưng không phải chứng chỉ agent (ví dụ
		// chứng chỉ Gateway): không mở phiên.
		return status.Error(codes.Unauthenticated, "chứng chỉ không mang agent_id")
	}
	// leaf: chứng chỉ của agent; số sê-ri của nó gửi trong OpenSession để
	// Agent Management kiểm chứng chỉ còn hiệu lực.
	leaf := chains[0][0]
	log := s.log.With("agent_id", agentID.String())

	// Một goroutine đọc stream, vì Recv không có hạn chờ. Nó dừng khi
	// handler trả về: thư viện gRPC huỷ ctx, Recv trả lỗi.
	frames := make(chan inbound)
	go func() {
		for {
			f, err := stream.Recv()
			select {
			case frames <- inbound{frame: f, err: err}:
			case <-ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()

	first, err := s.next(ctx, frames, helloTimeout, nil)
	if err != nil || first == nil {
		return endSession(stream, err)
	}
	hello := first.GetHello()
	if hello == nil {
		log.WarnContext(ctx, "frame đầu không phải Hello")
		return closeSession(stream, uplinkv1.CloseReason_CLOSE_REASON_PROTOCOL_ERROR, 0)
	}
	if _, err := uuid.Parse(hello.GetInstallId()); err != nil || len(hello.GetQueueEpoch()) != uplinkcontract.QueueEpochBytes {
		log.WarnContext(ctx, "Hello sai khuôn dạng")
		return closeSession(stream, uplinkv1.CloseReason_CLOSE_REASON_PROTOCOL_ERROR, 0)
	}
	key := queueKey{agentID: agentID, epoch: hello.GetQueueEpoch()}

	// Danh sách trong bộ nhớ đã có chứng chỉ này thì từ chối ngay, không gọi
	// Agent Management. certUnknown thì đi tiếp: OpenSession ở Agent
	// Management vẫn kiểm thu hồi trong database.
	if s.revocations.standing(leaf) == certRevoked {
		log.InfoContext(ctx, "chứng chỉ đã thu hồi mở phiên")
		return closeSession(stream, uplinkv1.CloseReason_CLOSE_REASON_CERT_REVOKED, 0)
	}
	opened, reason := s.openSession(ctx, agentID, leaf, log)
	if reason != uplinkv1.CloseReason_CLOSE_REASON_UNSPECIFIED {
		return closeSession(stream, reason, retryAfterFor(reason))
	}
	log = log.With("session_id", opened.GetSessionId())

	received, err := s.cursors.open(ctx, key)
	switch {
	case errors.Is(err, errEpochChanged):
		log.WarnContext(ctx, "agent đổi queue_epoch; Phase 0 chưa đối chiếu")
		return closeSession(stream, uplinkv1.CloseReason_CLOSE_REASON_PROTOCOL_ERROR, 0)
	case err != nil:
		log.ErrorContext(ctx, "không đọc được mốc", "err", err)
		return closeSession(stream, uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE, unavailableRetryAfterMs)
	}
	if err := stream.Send(&uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_HelloResult{HelloResult: &uplinkv1.HelloResult{
		ServerTimeUnixMs:         time.Now().UnixMilli(),
		HeartbeatIntervalSeconds: uint32(s.heartbeat / time.Second), // #nosec G115 -- chu kỳ cấu hình, vài chục giây
		Received:                 received,
	}}}); err != nil {
		return err
	}
	log.InfoContext(ctx, "mở phiên")
	// Theo dõi thu hồi từ đây tới hết phiên: Admin thu hồi chứng chỉ thì
	// phiên bị đóng trong một chu kỳ hỏi danh sách (RevocationOptions).
	revoked, stopWatch := s.revocations.watch(leaf)
	defer stopWatch()

	for {
		f, err := s.next(ctx, frames, missedHeartbeats*s.heartbeat, revoked)
		if err != nil || f == nil {
			if errors.Is(err, errCertRevoked) {
				log.InfoContext(ctx, "đóng phiên vì chứng chỉ bị thu hồi")
			}
			return endSession(stream, err)
		}
		switch body := f.GetBody().(type) {
		case *uplinkv1.AgentFrame_Heartbeat:
			// Heartbeat chỉ để Gateway biết agent còn sống: next đã đặt lại
			// hạn chờ, Gateway không trả lời. Log ở mức debug để lần theo
			// phiên bị đóng vì im lặng mà không làm đầy log thường.
			log.DebugContext(ctx, "nhận heartbeat")
		case *uplinkv1.AgentFrame_Batch:
			reply, err := s.handleBatch(ctx, key, body.Batch)
			if errors.Is(err, errEpochChanged) {
				log.WarnContext(ctx, "mốc đã đổi epoch giữa phiên")
				return closeSession(stream, uplinkv1.CloseReason_CLOSE_REASON_PROTOCOL_ERROR, 0)
			}
			if err != nil {
				log.ErrorContext(ctx, "không ghi được mốc", "err", err)
			}
			if err := stream.Send(reply); err != nil {
				return err
			}
		default:
			// GapNotice xử lý ở Phase 2 (spec Phase 0, "Out of Scope"); Hello
			// lần hai hay frame rỗng là lỗi phần mềm của agent (06.1).
			log.WarnContext(ctx, "frame không xử lý ở Phase 0", "frame", fmt.Sprintf("%T", body))
			return closeSession(stream, uplinkv1.CloseReason_CLOSE_REASON_PROTOCOL_ERROR, 0)
		}
	}
}

// next chờ frame tiếp theo của agent.
//
// Tham số:
//   - ctx:     context của stream; huỷ khi agent ngắt kết nối.
//   - frames:  kênh của goroutine đọc stream trong Connect.
//   - timeout: hạn chờ frame (Hello, hoặc missedHeartbeats chu kỳ).
//   - revoked: kênh của RevocationList.watch, đóng khi chứng chỉ bị thu
//     hồi; nil khi chờ Hello (chưa theo dõi).
//
// Trả (frame, nil) khi có frame; (nil, nil) khi agent đóng chiều gửi (EOF);
// errGatewayStopping khi Gateway bắt đầu dừng; errCertRevoked khi chứng
// chỉ bị thu hồi; lỗi khác khi stream lỗi hoặc quá hạn.
func (s *sessionServer) next(ctx context.Context, frames <-chan inbound, timeout time.Duration, revoked <-chan struct{}) (*uplinkv1.AgentFrame, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case in := <-frames:
		if errors.Is(in.err, io.EOF) {
			return nil, nil
		}
		return in.frame, in.err
	case <-timer.C:
		return nil, status.Error(codes.DeadlineExceeded, "agent không gửi frame trong hạn")
	case <-s.stopping:
		return nil, errGatewayStopping
	case <-revoked:
		// Kênh nil (lúc chờ Hello) không bao giờ sẵn sàng: nhánh này bị bỏ qua.
		return nil, errCertRevoked
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// openSession gọi OpenSession ở Agent Management (06.11) với agent_id và
// số sê-ri của chứng chỉ kết nối.
//
// Tham số:
//   - ctx:     context của stream.
//   - agentID: lấy từ URI của chứng chỉ.
//   - leaf:    chứng chỉ agent đã xác minh; lấy số sê-ri.
//   - log:     logger đã gắn agent_id.
//
// Trả (kết quả, UNSPECIFIED) khi mở được; (nil, lý do đóng) khi không:
// CERT_REVOKED, UNENROLLED theo ErrorInfo của Agent Management;
// SERVER_UNAVAILABLE với mọi lỗi khác (quá hạn, mất kết nối, lỗi database).
func (s *sessionServer) openSession(ctx context.Context, agentID uuid.UUID, leaf *x509.Certificate, log *slog.Logger) (*amv1.OpenSessionResponse, uplinkv1.CloseReason) {
	callCtx, cancel := context.WithTimeout(ctx, s.openTimeout)
	defer cancel()
	resp, err := s.am.OpenSession(callCtx, &amv1.OpenSessionRequest{
		AgentId: agentID.String(),
		// Cùng cách viết serial_hex Agent Management lưu lúc cấp.
		CertificateSerialHex: certSerialHex(leaf),
		GatewayInstanceId:    s.instanceID,
	})
	if err == nil {
		return resp, uplinkv1.CloseReason_CLOSE_REASON_UNSPECIFIED
	}
	if reason, ok := agentmanagementcontract.OpenSessionReason(err); ok {
		log.InfoContext(ctx, "Agent Management từ chối mở phiên", "reason", reason.String())
		// Hai enum dùng cùng tên (06.11): CERT_REVOKED, UNENROLLED.
		if reason == amv1.OpenSessionErrorReason_OPEN_SESSION_ERROR_REASON_CERT_REVOKED {
			return nil, uplinkv1.CloseReason_CLOSE_REASON_CERT_REVOKED
		}
		return nil, uplinkv1.CloseReason_CLOSE_REASON_UNENROLLED
	}
	log.WarnContext(ctx, "Agent Management không mở được phiên", "err", err)
	return nil, uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE
}

// handleBatch kiểm một lô rồi ghi mốc, theo bước 1, 2, 4 của "Trình tự ghi
// lô" (06.1), phần Phase 0.
//
// Tham số:
//   - ctx: context của stream.
//   - key: agent (từ chứng chỉ, không từ nội dung lô) và queue_epoch của phiên.
//   - b:   lô agent gửi.
//
// Trả frame gửi lại agent: Ack (mốc mới), Reject INVALID_BATCH,
// UNSUPPORTED_VERSION, SEQ_GAP (kèm expected_seq), hoặc RETRY_LATER khi
// database lỗi (kèm lỗi để ghi log). errEpochChanged khi phải đóng phiên.
func (s *sessionServer) handleBatch(ctx context.Context, key queueKey, b *uplinkv1.UplinkBatch) (*uplinkv1.GatewayFrame, error) {
	if code := checkBatch(b); code != uplinkv1.RejectCode_REJECT_CODE_UNSPECIFIED {
		return rejectFrame(b, code, 0, 0), nil
	}
	last := b.GetFirstSeq() + int64(b.GetCount()) - 1
	out, err := s.cursors.advance(ctx, key, b.GetStream(), b.GetFirstSeq(), last)
	switch {
	case errors.Is(err, errEpochChanged):
		return nil, err
	case err != nil:
		return rejectFrame(b, uplinkv1.RejectCode_REJECT_CODE_RETRY_LATER, 0, unavailableRetryAfterMs), err
	case out.gap:
		return rejectFrame(b, uplinkv1.RejectCode_REJECT_CODE_SEQ_GAP, out.expected, 0), nil
	}
	// PHASE 0: Ack ngay sau khi kiểm lô và ghi mốc, CHƯA ghi Redpanda. Cam
	// kết thật (Ack chỉ sau khi broker xác nhận ghi và mốc lưu bền, giữ chỗ
	// quanh lần ghi bus) làm ở việc 2.1 (06.1 "Trình tự ghi lô" bước 2–4;
	// spec Phase 0, "Cổng agent"). Tới lúc đó Ack không hứa dữ liệu đã lưu.
	return &uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_Ack{Ack: &uplinkv1.Ack{
		Received: &uplinkv1.Cursor{Stream: b.GetStream(), AckedSeq: out.acked},
	}}}, nil
}

// checkBatch kiểm khuôn dạng một lô (06.1 "Trình tự ghi lô" bước 1; "Lỗi và
// hành vi reconnect"): luồng, số thứ tự, kiểu payload, giải mã được và count
// khớp số phần tử.
//
// Tham số:
//   - b: lô agent gửi.
//
// Trả UNSPECIFIED khi hợp lệ; UNSUPPORTED_VERSION khi kiểu lô chưa hỗ trợ
// (Phase 0 chỉ có TelemetryBatchV1 trên luồng telemetry); INVALID_BATCH khi
// sai cấu trúc.
func checkBatch(b *uplinkv1.UplinkBatch) uplinkv1.RejectCode {
	// first_seq ≥ 1 và count ≥ 1 (06.1: dãy bắt đầu từ 1); first + count − 1
	// không tràn int64.
	if b.GetFirstSeq() < 1 || b.GetCount() == 0 || b.GetFirstSeq() > math.MaxInt64-int64(b.GetCount()) {
		return uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH
	}
	if b.GetStream() != uplinkv1.Stream_STREAM_TELEMETRY || b.GetPayloadVersion() != uplinkcontract.TelemetryPayloadV1 {
		return uplinkv1.RejectCode_REJECT_CODE_UNSUPPORTED_VERSION
	}
	var payload uplinkv1.TelemetryBatchV1
	if err := proto.Unmarshal(b.GetPayload(), &payload); err != nil {
		return uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH
	}
	if len(payload.GetEvents()) != int(b.GetCount()) {
		return uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH
	}
	for _, e := range payload.GetEvents() {
		// Bản ghi không có body thì không có gì để chuẩn hoá: lỗi của agent.
		if e.GetBody() == nil {
			return uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH
		}
	}
	return uplinkv1.RejectCode_REJECT_CODE_UNSPECIFIED
}

// rejectFrame dựng frame Reject cho lô b. Phiên vẫn mở (06.1).
//
// Tham số:
//   - b:            lô bị từ chối; stream và first_seq được chép sang để
//     agent biết lô nào.
//   - code:         lý do.
//   - expected:     số agent phải gửi tiếp, chỉ với SEQ_GAP; 0 nếu không có.
//   - retryAfterMs: thời gian chờ tối thiểu, chỉ với RETRY_LATER.
//
// Trả frame Reject sẵn để gửi; không lỗi.
func rejectFrame(b *uplinkv1.UplinkBatch, code uplinkv1.RejectCode, expected int64, retryAfterMs uint32) *uplinkv1.GatewayFrame {
	return &uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_Reject{Reject: &uplinkv1.Reject{
		Stream:       b.GetStream(),
		FirstSeq:     b.GetFirstSeq(),
		Code:         code,
		ExpectedSeq:  expected,
		RetryAfterMs: retryAfterMs,
	}}}
}

// closeSession gửi SessionClosed rồi kết thúc phiên (06.1: Gateway gửi frame
// này rồi đóng stream).
//
// Tham số:
//   - stream:       stream của phiên.
//   - reason:       lý do đóng.
//   - retryAfterMs: thời gian chờ trước khi nối lại; 0 khi không áp dụng.
//
// Trả lỗi khi không gửi được frame; nil khi đã gửi.
func closeSession(stream uplinkv1.AgentSession_ConnectServer, reason uplinkv1.CloseReason, retryAfterMs uint32) error {
	return stream.Send(&uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_SessionClosed{
		SessionClosed: &uplinkv1.SessionClosed{Reason: reason, RetryAfterMs: retryAfterMs},
	}})
}

// endSession kết thúc phiên theo kết quả của next.
//
// Tham số:
//   - stream: stream của phiên.
//   - err:    lỗi next trả; nil khi agent đóng chiều gửi.
//
// Trả nil khi agent đóng; với errGatewayStopping thì gửi SessionClosed
// SERVER_SHUTDOWN kèm thời gian chờ (06.1: agent nối lại Gateway khác hoặc
// chờ rồi nối lại), với errCertRevoked thì gửi SessionClosed CERT_REVOKED,
// rồi trả lỗi gửi nếu có; lỗi khác trả nguyên.
func endSession(stream uplinkv1.AgentSession_ConnectServer, err error) error {
	if errors.Is(err, errGatewayStopping) {
		return closeSession(stream, uplinkv1.CloseReason_CLOSE_REASON_SERVER_SHUTDOWN, unavailableRetryAfterMs)
	}
	if errors.Is(err, errCertRevoked) {
		// Không kèm retry_after: agent không nối lại, xử lý như lệnh huỷ
		// đăng ký (04.3 mục 9.7 bước 4).
		return closeSession(stream, uplinkv1.CloseReason_CLOSE_REASON_CERT_REVOKED, 0)
	}
	return err
}

// retryAfterFor trả retry_after_ms cho lý do đóng: chỉ SERVER_UNAVAILABLE có
// thời gian chờ (06.1, "Lỗi và hành vi reconnect"); CERT_REVOKED và
// UNENROLLED thì agent không nối lại.
//
// Tham số:
//   - reason: lý do đóng phiên.
//
// Trả unavailableRetryAfterMs với SERVER_UNAVAILABLE, 0 với lý do khác.
func retryAfterFor(reason uplinkv1.CloseReason) uint32 {
	if reason == uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE {
		return unavailableRetryAfterMs
	}
	return 0
}

// agentIDFromChains lấy agent_id từ URI "urn:edr:agent:<id>" trong SAN của
// chứng chỉ đã xác minh (06.11, "CA nội bộ và hồ sơ chứng chỉ"). Đây là
// nguồn duy nhất của agent_id: nội dung Hello, lô hay đường dẫn tải gói
// không đổi được nó. Phiên (Connect) và tải gói cùng dùng hàm này.
//
// Tham số:
//   - chains: VerifiedChains của kết nối TLS (gRPC: verifiedChains(ctx);
//     HTTP: r.TLS.VerifiedChains); rỗng khi agent không trình chứng chỉ.
//
// Trả agent_id; lỗi khi không có chứng chỉ đã xác minh, chứng chỉ không có
// đúng một URI agent, hoặc phần ID không phải UUID.
func agentIDFromChains(chains [][]*x509.Certificate) (uuid.UUID, error) {
	if len(chains) == 0 || len(chains[0]) == 0 {
		return uuid.UUID{}, errors.New("kết nối không có chứng chỉ đã xác minh")
	}
	leaf := chains[0][0]
	var found []string
	for _, u := range leaf.URIs {
		if s := u.String(); strings.HasPrefix(s, enrollcontract.AgentURIPrefix) {
			found = append(found, strings.TrimPrefix(s, enrollcontract.AgentURIPrefix))
		}
	}
	// Hai URI agent trong một chứng chỉ thì không biết agent nào: từ chối.
	if len(found) != 1 {
		return uuid.UUID{}, errors.New("chứng chỉ không có đúng một URI agent")
	}
	return uuid.Parse(found[0])
}
