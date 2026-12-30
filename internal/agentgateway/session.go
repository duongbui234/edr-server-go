package agentgateway

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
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
// đăng ký (06.1). Xác thực bản cài trước HelloResult, sau đó nhận lô và
// heartbeat. Thay thế phiên hợp lệ được triển khai riêng ở ticket 22.
type sessionServer struct {
	uplinkv1.UnimplementedAgentSessionServer

	// am: client gRPC nội bộ của Agent Management: mở phiên, giữ chỗ và xác
	// nhận lô. Mốc nhận thuộc Agent Management (ADR 0010); Gateway không lưu.
	am amv1.AgentManagementServiceClient
	// commands: client của đường lệnh, cùng kết nối với am; chỉ gọi
	// FetchCommands (deliverCommands).
	commands amv1.AgentCommandServiceClient
	// policies: client của đường policy, cùng kết nối với am; chỉ gọi FetchPolicy
	// và ReportPolicy (deliverPolicy, forwardPolicyReport).
	policies amv1.AgentPolicyServiceClient
	// upgrades: client của đường nâng cấp Agent, cùng kết nối với am; chỉ gọi
	// ReportUpgrade (answerUpgradeReport).
	upgrades amv1.AgentUpgradeServiceClient
	// contents: client của đường phát hành bộ nhận diện, cùng kết nối với am; chỉ gọi RequestContentLoad
	// (answerContentLoad).
	contents amv1.AgentContentServiceClient
	// heartbeat: chu kỳ heartbeat báo cho agent trong HelloResult; Gateway
	// đóng phiên sau missedHeartbeats chu kỳ không nhận frame nào.
	heartbeat time.Duration
	// amTimeout: hạn chờ mỗi lời gọi tới Agent Management của phiên:
	// OpenSession, ReserveUplink, CommitUplink, DeclareGap, FetchCommands,
	// FetchPolicy, ReportPolicy, ReportUpgrade, RequestContentLoad và các RPC mã gỡ (Options.AgentManagementTimeout).
	// Thiếu thì agent treo ở bước mở phiên hay chờ Ack mãi khi Agent Management
	// treo. Riêng đường lệnh và policy quá hạn chỉ ghi log, lần đối chiếu sau hỏi
	// lại (deliverCommands, deliverPolicy).
	amTimeout time.Duration
	// instanceID: ID của bản Gateway này, gửi trong OpenSessionRequest.
	instanceID string
	// presence phát và lưu giờ quan sát theo ID phiên đã được chấp nhận.
	presence *StatusPublisher
	// checks theo dõi hiệu lực của đúng cặp và stream đã mở.
	checks *SessionChecks
	// revocations: danh sách thu hồi trong bộ nhớ; phiên tra lúc mở và đăng
	// ký theo dõi để bị đóng khi chứng chỉ bị thu hồi giữa chừng.
	revocations *RevocationList
	// stopping: đóng khi Gateway bắt đầu dừng; phiên đang mở gửi
	// SessionClosed SERVER_SHUTDOWN rồi kết thúc, để http.Server.Shutdown
	// không phải chờ stream sống lâu tới hết hạn.
	stopping <-chan struct{}
	// raw: bộ ghi envelope lên agent.events.raw; lô chỉ được xác nhận sau
	// khi nó trả nil (06.1 "Trình tự ghi lô" bước 3).
	raw RawBatchWriter
	// statuses: bộ ghi Status lên agent.status (06.1 việc mở 14); nil thì
	// lô STATUS bị từ chối UNSUPPORTED_VERSION như kiểu chưa hỗ trợ.
	statuses StatusWriter
	// commandResults: bộ ghi kết quả lệnh lên agent.cmdresult (LLD 9.3 mục 3);
	// nil thì lô COMMAND_RESULT bị từ chối UNSUPPORTED_VERSION.
	commandResults CommandResultWriter
	// commandResultLimit: trần bản ghi COMMAND_RESULT của từng Agent, dùng chung
	// cho mọi phiên để nối lại không xoá trần.
	commandResultLimit *agentLimiter
	// commandResultThrottled: bộ đếm edr_agent_gateway_command_result_throttled_total,
	// tăng mỗi lô bị trả RETRY_LATER vì quá trần đó.
	commandResultThrottled prometheus.Counter
	// scanLimit, scanThrottled: như hai trường trên, cho luồng SCAN (LLD 9.4 mục 5.4);
	// bộ đếm là edr_agent_gateway_scan_throttled_total.
	scanLimit     *agentLimiter
	scanThrottled prometheus.Counter
	// policyReportLimit: trần PolicyReport của từng Agent, dùng chung cho mọi phiên
	// như commandResultLimit.
	policyReportLimit *agentLimiter
	// policyReportThrottled: bộ đếm edr_agent_gateway_policy_report_throttled_total,
	// tăng mỗi báo cáo bị bỏ vì quá trần đó.
	policyReportThrottled prometheus.Counter
	// upgradeReportLimit, upgradeReportThrottled: như hai trường trên, cho UpgradeReport (06.21 mục 12.2);
	// bộ đếm là edr_agent_gateway_upgrade_report_throttled_total.
	upgradeReportLimit     *agentLimiter
	upgradeReportThrottled prometheus.Counter
	// contentLoadLimit, contentLoadThrottled: như trên, cho ContentLoadRequest (06.20 mục 25.1); bộ đếm là
	// edr_agent_gateway_content_load_throttled_total.
	contentLoadLimit     *agentLimiter
	contentLoadThrottled prometheus.Counter
	// busTimeout: hạn chờ broker xác nhận một lô; quá hạn thì RETRY_LATER.
	busTimeout time.Duration
	// batchSlots: chỗ xử lý lô dùng chung cho mọi phiên, dung lượng bằng
	// Options.MaxConcurrentBatches. handleBatch gửi một giá trị vào khi bắt
	// đầu và lấy ra khi xong; kênh đầy là Gateway quá tải. Thiếu giới hạn này
	// thì một nhóm Máy nối lại đồng loạt chiếm hết kết nối tới Agent
	// Management và broker, làm chậm mọi Máy khác.
	batchSlots chan struct{}
	// contractErrors: bộ đếm edr_agent_gateway_uplink_contract_errors_total,
	// tăng mỗi lần Agent Management từ chối ReserveUplink hay DeclareGap vì
	// yêu cầu trái hợp đồng (lỗi vĩnh viễn). Thiếu thì lệch phiên bản
	// Gateway ↔ Agent Management chỉ thấy qua log.
	contractErrors prometheus.Counter
	// log: logger của service.
	log *slog.Logger
}

// errGatewayStopping: Gateway bắt đầu dừng trong lúc phiên chờ frame. Phiên
// gửi SessionClosed SERVER_SHUTDOWN rồi kết thúc (endSession).
var errGatewayStopping = errors.New("cổng agent đang dừng")

// errFrameTooLarge: Agent gửi frame dài hơn uplinkcontract.MaxFrameBytes
// nhưng trong trần đọc của gRPC (maxFrameReadBytes). Phiên gửi
// SessionClosed PROTOCOL_ERROR rồi kết thúc (endSession; 06.1 bảng "Lỗi và
// hành vi reconnect").
var errFrameTooLarge = errors.New("frame vượt trần nhận của cổng agent")

// inbound là một kết quả Recv của stream: frame hoặc lỗi (io.EOF khi agent
// đóng chiều gửi).
type inbound struct {
	frame      *uplinkv1.AgentFrame
	err        error
	observedAt int64 // Giờ UTC lúc Recv trả về, trước khi chờ handler nhận frame.
}

// read đổi kết quả Recv thành giá trị trả của next.
//
// Trả frame và giờ quan sát; (nil, 0, nil) khi agent đóng chiều gửi (EOF); lỗi
// của stream khi đọc hỏng.
func (in inbound) read() (*uplinkv1.AgentFrame, int64, error) {
	if errors.Is(in.err, io.EOF) {
		return nil, 0, nil
	}
	return in.frame, in.observedAt, in.err
}

// Connect phục vụ một phiên của agent (06.1). Kết nối đã qua requireCertStream
// nên chắc chắn có chứng chỉ do CA nội bộ ký.
//
// Trình tự: lấy agent_id từ chứng chỉ → chờ Hello → OpenSession ở Agent
// Management (trả cả mốc từng luồng) → HelloResult → vòng nhận lô (giữ chỗ và
// xác nhận ở Agent Management), heartbeat, đẩy lệnh khi có (LLD 9.3 mục 3), đẩy
// policy khi lệch và chuyển báo cáo policy (LLD 9.3 mục 19), giao bí mật mã gỡ
// được cấp lại và trả lời báo cáo về nó (LLD 9.7 mục 6.2), hỏi Agent Management
// thay Agent trước khi nâng cấp (06.21 mục 7.1).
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
		// Chứng chỉ do Agent CA ký nhưng không phải chứng chỉ agent (ví dụ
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
			switch {
			case err == nil && proto.Size(f) > uplinkcontract.MaxFrameBytes:
				// Frame đã đọc (trong trần đọc gRPC) nhưng vượt trần hợp đồng:
				// lỗi phần mềm của Agent, đóng phiên PROTOCOL_ERROR. Bỏ frame
				// để không giữ tới 1 MiB trong lúc chờ đóng.
				log.WarnContext(ctx, "frame vượt trần", "bytes", proto.Size(f), "max_bytes", uplinkcontract.MaxFrameBytes)
				f, err = nil, errFrameTooLarge
			case status.Code(err) == codes.ResourceExhausted:
				// Frame vượt cả trần đọc: gRPC đã từ chối trước khi cấp phát
				// và tự ghi status RESOURCE_EXHAUSTED, stream đã kết thúc nên
				// không gửi được SessionClosed. Chỉ ghi log cho người vận hành.
				log.WarnContext(ctx, "frame vượt trần đọc của gRPC", "max_bytes", maxFrameReadBytes, "err", err)
			}
			select {
			case frames <- inbound{frame: f, err: err, observedAt: time.Now().UnixMilli()}:
			case <-ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()

	helloDeadline := time.NewTimer(helloTimeout)
	defer helloDeadline.Stop()
	first, observedAt, err := s.next(ctx, frames, helloDeadline.C, wakeups{})
	if err != nil || first == nil {
		return endSession(stream, err)
	}
	hello := first.GetHello()
	if hello == nil {
		log.WarnContext(ctx, "frame đầu không phải Hello")
		return closeSession(stream, uplinkv1.CloseReason_CLOSE_REASON_PROTOCOL_ERROR, 0)
	}
	// installID: dạng chuẩn của install_id. Agent có thể khai chữ hoa hay ngoặc
	// nhọn, còn bên đọc agent.status và agent.cmdresult bỏ mọi dạng khác chuẩn.
	installID, err := uuid.Parse(hello.GetInstallId())
	if err != nil || len(hello.GetQueueEpoch()) != uplinkcontract.QueueEpochBytes {
		log.WarnContext(ctx, "Hello sai khuôn dạng")
		return closeSession(stream, uplinkv1.CloseReason_CLOSE_REASON_PROTOCOL_ERROR, 0)
	}
	// Mốc Agent báo là đầu vào của đối chiếu mốc ở Agent Management (06.1).
	// Sai khuôn dạng là lỗi phần mềm của Agent: đóng PROTOCOL_ERROR thay vì
	// để Agent Management từ chối và Agent nối lại mãi với SERVER_UNAVAILABLE.
	if _, err := uplinkcontract.ReportedAcks(hello.GetLastSeenAck()); err != nil {
		log.WarnContext(ctx, "Hello sai khuôn dạng", "err", err)
		return closeSession(stream, uplinkv1.CloseReason_CLOSE_REASON_PROTOCOL_ERROR, 0)
	}
	// epoch: hàng đợi của phiên; mọi lô của stream này giữ chỗ theo epoch này.
	epoch := hello.GetQueueEpoch()

	// Danh sách trong bộ nhớ đã có chứng chỉ này thì từ chối ngay, không gọi
	// Agent Management: UNENROLLED khi bản cài đã kết thúc, CERT_REVOKED khi
	// không (LLD 9.7 mục 3.3). Danh sách chưa nạp thì đi tiếp: OpenSession ở
	// Agent Management vẫn kiểm thu hồi trong database.
	if reason := s.revocations.closeReason(leaf); reason != uplinkv1.CloseReason_CLOSE_REASON_UNSPECIFIED {
		log.InfoContext(ctx, "chứng chỉ đã thu hồi mở phiên", "reason", reason.String())
		return closeSession(stream, reason, retryAfterFor(reason))
	}
	opened, refused := s.openSession(ctx, agentID, leaf, hello, observedAt, log)
	if refused != nil {
		return closeSession(stream, refused.GetReason(), refused.GetRetryAfterMs())
	}
	sessionID := opened.GetSessionId()
	log = log.With("session_id", sessionID)
	ref := &amv1.SessionRef{AgentId: agentID.String(), SessionId: sessionID}
	checked, stopCheck := s.checks.watch(ref)
	defer stopCheck()
	revoked, stopWatch := s.revocations.watch(leaf)
	defer stopWatch()
	if s.presence != nil {
		// IP lấy từ kết nối, không từ Hello: Agent không tự khai được địa chỉ của mình.
		s.presence.opened(agentID.String(), sessionID, connectionIP(ctx), observedAt)
		// Lỗi gửi HelloResult hay lỗi giữa phiên cũng phải báo ngắt đúng phiên.
		defer s.presence.closed(sessionID)
	}

	// Nếu OpenSession của A về trễ sau khi B commit, A chưa gửi HelloResult.
	verified := s.checks.check(ctx, []*checkedStream{checked})
	if err := pendingSessionClose(revoked, checked.closed); err != nil {
		return endSession(stream, err)
	}
	if !verified {
		return closeSession(stream, uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE, unavailableRetryAfterMs)
	}

	// Mốc do Agent Management quyết định trong giao dịch OpenSession (ADR
	// 0010); Gateway không giữ bản sao nào của mốc.
	received := opened.GetReceived()
	// secretSession: trạng thái bí mật mã gỡ phiên này đang giữ; nil khi Agent không nhận bí mật.
	var secretSession *uplinkv1.UninstallSecretSession
	var offer *uplinkv1.UninstallSecretOffer
	if hello.GetSupportsUninstallSecret() {
		// Bỏ tín hiệu tới trước lần hỏi này, gồm cả của lần đối chiếu ở trên: lần hỏi đọc sau nên đã
		// thấy đúng thay đổi đó. Để lại thì vòng dưới hỏi và giao cùng bí mật thêm một lần.
		select {
		case <-checked.secrets:
		default:
		}
		var closeReason uplinkv1.CloseReason
		secretSession, offer, closeReason = s.fetchUninstallSecret(ctx, ref, log)
		if closeReason != uplinkv1.CloseReason_CLOSE_REASON_UNSPECIFIED {
			return closeSession(stream, closeReason, retryAfterFor(closeReason))
		}
		if secretSession == nil {
			// Chưa lấy được: phiên vẫn mở để sự kiện không phải chờ đường bí mật.
			secretSession = &uplinkv1.UninstallSecretSession{State: uplinkv1.UninstallSecretState_UNINSTALL_SECRET_STATE_DEFERRED}
		}
	}
	if err := pendingSessionClose(revoked, checked.closed); err != nil {
		if offer != nil {
			clear(offer.Secret)
		}
		return endSession(stream, err)
	}
	if err := stream.Send(&uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_HelloResult{HelloResult: &uplinkv1.HelloResult{
		ServerTimeUnixMs:         time.Now().UnixMilli(),
		HeartbeatIntervalSeconds: uint32(s.heartbeat / time.Second), // #nosec G115 -- chu kỳ cấu hình, vài chục giây
		Received:                 received,
		UninstallSecretSession:   secretSession, // Rỗng giữ hợp đồng của Agent Phase 0.
		// Agent chỉ xếp bản kê cách ly khi thấy trường này, nên lùi Gateway về bản cũ không làm
		// luồng SCAN đứng (LLD 9.4 mục 8.1).
		AcceptsQuarantineInventory: true,
		// Agent đang gỡ chỉ xếp tin gỡ khi thấy trường này: Gateway bản cũ trả INVALID_BATCH cho
		// lô có loại sự kiện nó chưa biết (LLD 9.7 mục 8.1).
		AcceptsUninstallEvent: true,
		// Agent chỉ hỏi về nâng cấp khi thấy trường này. Chép của Agent Management: bản cũ không có
		// ReportUpgrade nên để vắng, và Agent giữ bản đang chạy (06.21 mục 12.5).
		AcceptsUpgradeReport: opened.GetAcceptsUpgradeReport(),
		// Như trên, cho ContentLoadRequest: vắng thì Agent biết server chưa trả lời lời xin nạp, và xử theo mục 25.4 của 06.20.
		AcceptsContentLoad: opened.GetAcceptsContentLoad(),
	}}}); err != nil {
		// Gửi HelloResult lỗi thì offer không bao giờ được truyền: xoá bí mật
		// khỏi bộ nhớ như mọi nhánh thoát khác sau khi đã nhận offer.
		if offer != nil {
			clear(offer.Secret)
		}
		return err
	}
	// wake: những gì đánh thức vòng dưới ngoài frame của Agent. Kênh nil không bao
	// giờ sẵn sàng, nên Agent chưa khai hỗ trợ lệnh hay policy không bao giờ nhận
	// frame Command hay PolicyUpdate, và Agent chưa biết kiểm mã gỡ không bao giờ nhận
	// tin về bí mật giữa phiên. Tín hiệu của lần đối chiếu ở trên và của
	// OpenSession chờ sẵn trong kênh tới đây, nên lệnh và policy luôn đi sau
	// HelloResult và bí mật mã gỡ (LLD 9.3 mục 3, 19).
	wake := wakeups{revoked: revoked, checked: checked.closed}
	if offer != nil {
		if err := s.sendSecretOffer(stream, offer, wake); err != nil {
			return endSession(stream, err)
		}
		offer = nil // Không giữ frame chứa bí mật trong vòng xử lý uplink.
	}
	log.InfoContext(ctx, "mở phiên")

	if acceptsSecretUpdates(hello) {
		wake.secrets = checked.secrets
	}
	// secretRetry: lần hẹn hỏi lại bí mật, đánh thức vòng dưới như một thông báo. Chỉ chạy khi lần hỏi gần nhất
	// không lấy được và Agent nhận được bí mật giữa phiên. Hẹn từng lần một: lần sau chỉ hẹn khi lần trước đã hỏi xong.
	secretRetry := time.AfterFunc(secretRetryAfter, checked.wakeSecret)
	defer secretRetry.Stop()
	if wake.secrets == nil || secretSession.GetState() != uplinkv1.UninstallSecretState_UNINSTALL_SECRET_STATE_DEFERRED {
		secretRetry.Stop()
	}
	if acceptsCommands(hello) {
		wake.commands = checked.commands
		if opened.GetCommandsWaiting() {
			checked.wakeCommands()
		}
	}
	if acceptsPolicy(hello) {
		wake.policies = checked.policies
		if opened.GetPolicyWaiting() {
			checked.wakePolicies()
		}
	}
	// updateSeq: số của PolicyUpdate mới nhất đã đẩy trên stream này, 0 khi chưa đẩy.
	var updateSeq uint32
	// silence: hạn đóng phiên im lặng. Chỉ frame của Agent đặt lại nó, ở cuối
	// vòng dưới. Đánh thức để lấy lệnh, policy hay bí mật thì không: một Agent treo có lệnh
	// đã gửi bị đánh thức mỗi 60 giây, và đặt lại hạn sẽ giữ phiên chết tới hết hạn lệnh.
	silence := time.NewTimer(missedHeartbeats * s.heartbeat)
	defer silence.Stop()
	for {
		f, observedAt, err := s.next(ctx, frames, silence.C, wake)
		if errors.Is(err, errCommandsWaiting) {
			more, err := s.deliverCommands(ctx, stream, ref, log)
			if err != nil {
				return err
			}
			if more {
				checked.wakeCommands() // Lượt sau; frame Agent gửi tới được đọc xen kẽ.
			}
			continue // Không đặt lại silence.
		}
		if errors.Is(err, errPolicyWaiting) {
			if updateSeq, err = s.deliverPolicy(ctx, stream, ref, updateSeq, log); err != nil {
				return err
			}
			continue // Không đặt lại silence.
		}
		if errors.Is(err, errSecretWaiting) {
			secretRetry.Stop() // Lần hỏi này thay cho lần đã hẹn.
			var again bool
			if secretSession, again, err = s.deliverUninstallSecret(ctx, stream, ref, secretSession, wake, log); err != nil {
				return endSession(stream, err)
			}
			if again {
				secretRetry.Reset(secretRetryAfter)
			}
			continue // Không đặt lại silence.
		}
		if err != nil || f == nil {
			var closed sessionCheckClosed
			if errors.As(err, &closed) {
				log.InfoContext(ctx, "đóng phiên vì hết hiệu lực", "reason", uplinkv1.CloseReason(closed).String())
			}
			return endSession(stream, err)
		}
		switch body := f.GetBody().(type) {
		case *uplinkv1.AgentFrame_Heartbeat:
			// Heartbeat chỉ để Gateway biết agent còn sống, Gateway không trả
			// lời. Hạn im lặng được đặt lại bằng silence.Reset ở cuối vòng, nên
			// nhánh này không được continue: phiên khoẻ sẽ bị đóng sau ba chu kỳ.
			// Log ở mức debug để lần theo phiên bị đóng vì im lặng mà không làm
			// đầy log thường.
			if s.presence != nil {
				s.presence.observed(sessionID, observedAt)
			}
			log.DebugContext(ctx, "nhận heartbeat")
		case *uplinkv1.AgentFrame_Batch:
			reply, reason := s.handleBatch(ctx, ref, installID.String(), epoch, body.Batch, observedAt, log)
			if reason != uplinkv1.CloseReason_CLOSE_REASON_UNSPECIFIED {
				return closeSession(stream, reason, retryAfterFor(reason))
			}
			if err := stream.Send(reply); err != nil {
				return err
			}
		case *uplinkv1.AgentFrame_GapNotice:
			// Cùng vòng tuần tự với lô: Agent chỉ có một lô hoặc một GapNotice
			// chờ trả lời mỗi luồng (06.1 "Khai báo khoảng đã bỏ" bước 1).
			reply, reason := s.handleGapNotice(ctx, ref, epoch, body.GapNotice, observedAt, log)
			if reason != uplinkv1.CloseReason_CLOSE_REASON_UNSPECIFIED {
				return closeSession(stream, reason, retryAfterFor(reason))
			}
			if err := stream.Send(reply); err != nil {
				return err
			}
		case *uplinkv1.AgentFrame_UninstallSecretReport:
			// answer: điều Agent cần nghe nếu báo cáo được nhận; nil là báo cáo sai khuôn.
			answer := reportedSecretState(body.UninstallSecretReport)
			// Agent bản cũ chỉ được báo về bí mật mà HelloResult đã nêu. Agent biết kiểm mã thì
			// Agent Management xét: nó coi PROTOCOL_ERROR là lỗi vĩnh viễn và ngừng hẳn, trong khi
			// bí mật có thể vừa được giao ở phiên trước (LLD 9.7 mục 6.2 bước 4).
			if answer == nil || !acceptsSecretUpdates(hello) && secretSession.GetSecretVersion() == 0 {
				return closeSession(stream, uplinkv1.CloseReason_CLOSE_REASON_PROTOCOL_ERROR, 0)
			}
			accepted, reason := s.forwardUninstallReport(ctx, ref, body.UninstallSecretReport, log)
			if reason != uplinkv1.CloseReason_CLOSE_REASON_UNSPECIFIED {
				return closeSession(stream, reason, retryAfterFor(reason))
			}
			// Báo cáo không đổi secretSession: phiên đang ở DEFERRED vẫn phải hỏi lại, vì có thể còn
			// một bí mật khác chờ giao.
			if accepted && acceptsSecretUpdates(hello) {
				if err := sendSecretState(stream, answer); err != nil {
					return err
				}
			}
		case *uplinkv1.AgentFrame_PolicyReport:
			if s.forwardPolicyReport(ctx, ref, body.PolicyReport, updateSeq, log) && acceptsCommands(hello) {
				checked.wakeCommands()
			}
		case *uplinkv1.AgentFrame_UpgradeReport:
			if err := s.answerUpgradeReport(ctx, stream, ref, body.UpgradeReport, log); err != nil {
				return err
			}
		case *uplinkv1.AgentFrame_ContentLoadRequest:
			if err := s.answerContentLoad(ctx, stream, ref, body.ContentLoadRequest, log); err != nil {
				return err
			}
		default:
			// Hello lần hai hay frame rỗng là lỗi phần mềm của agent (06.1).
			log.WarnContext(ctx, "frame không hợp lệ sau Hello", "frame", fmt.Sprintf("%T", body))
			return closeSession(stream, uplinkv1.CloseReason_CLOSE_REASON_PROTOCOL_ERROR, 0)
		}
		silence.Reset(missedHeartbeats * s.heartbeat) // Agent vừa gửi frame: tính lại từ đầu.
	}
}

// wakeups là các tín hiệu đánh thức next ngoài frame của agent. Kênh nil thì next
// bỏ qua tín hiệu đó; lúc chờ Hello thì tất cả đều nil.
type wakeups struct {
	revoked  <-chan uplinkv1.CloseReason // RevocationList.watch: chứng chỉ bị thu hồi, kèm lý do đóng.
	checked  <-chan uplinkv1.CloseReason // Cặp đang giữ đã hết hiệu lực, kèm lý do đóng.
	commands <-chan struct{}             // Có thể có lệnh chờ gửi; nil với Agent chưa khai loại lệnh nào.
	policies <-chan struct{}             // Có thể có policy cần gửi; nil với Agent chưa khai mục nào.
	secrets  <-chan struct{}             // Cần hỏi bí mật mã gỡ; nil với Agent chưa biết kiểm mã gỡ.
}

// next chờ frame tiếp theo của agent.
//
// Tham số:
//   - ctx:      context của stream; huỷ khi agent ngắt kết nối.
//   - frames:   kênh của goroutine đọc stream trong Connect.
//   - expired:  kênh của timer hết hạn chờ frame (Hello, hoặc
//     missedHeartbeats chu kỳ). Phía gọi giữ timer, vì next còn trả về do
//     đánh thức mà không được đặt lại hạn.
//   - wake:     các tín hiệu đánh thức khác; rỗng khi chờ Hello.
//
// Trả frame và giờ quan sát khi có frame, hoặc (nil, 0, nil) khi agent đóng chiều gửi (EOF);
// errCommandsWaiting khi cần lấy lệnh, errPolicyWaiting khi cần lấy policy, errSecretWaiting
// khi cần hỏi bí mật mã gỡ (phiên vẫn mở);
// errGatewayStopping khi Gateway bắt đầu dừng; sessionCheckClosed khi chứng
// chỉ bị thu hồi hoặc phiên hết hiệu lực; lỗi khác khi stream lỗi hoặc quá hạn.
func (s *sessionServer) next(ctx context.Context, frames <-chan inbound, expired <-chan time.Time, wake wakeups) (*uplinkv1.AgentFrame, int64, error) {
	if err := pendingSessionClose(wake.revoked, wake.checked); err != nil {
		return nil, 0, err
	}
	select {
	case in := <-frames:
		return in.read()
	case <-expired:
		// Vòng phiên có thể vừa bận vài giây lấy lệnh, và frame của Agent tới
		// trong lúc đó đang chờ ở frames. Đọc nó trước khi kết luận Agent im lặng.
		select {
		case in := <-frames:
			return in.read()
		default:
			return nil, 0, status.Error(codes.DeadlineExceeded, "agent không gửi frame trong hạn")
		}
	case <-wake.commands:
		return nil, 0, errCommandsWaiting
	case <-wake.policies:
		return nil, 0, errPolicyWaiting
	case <-wake.secrets:
		return nil, 0, errSecretWaiting
	case <-s.stopping:
		return nil, 0, errGatewayStopping
	case reason := <-wake.revoked:
		// Kênh nil (lúc chờ Hello) không bao giờ sẵn sàng: nhánh này bị bỏ qua.
		return nil, 0, sessionCheckClosed(reason)
	case reason := <-wake.checked:
		return nil, 0, sessionCheckClosed(reason)
	case <-ctx.Done():
		return nil, 0, ctx.Err()
	}
}

// openSession gọi Agent Management (06.11) để đối chiếu Hello với hồ sơ
// của chứng chỉ kết nối và lấy mốc từng luồng trước khi trả HelloResult.
//
// Tham số:
//   - ctx:     context của stream.
//   - agentID: lấy từ URI của chứng chỉ.
//   - leaf:    chứng chỉ agent đã xác minh; lấy số sê-ri.
//   - hello:   khai báo bản cài và phiên bản của Agent đã qua kiểm khuôn dạng.
//   - observedAt: giờ UTC tính bằng mili giây lúc nhận Hello hợp lệ.
//   - log:     logger đã gắn agent_id.
//
// Trả (kết quả, nil) khi mở được, kèm mốc năm luồng; (nil, SessionClosed cần gửi)
// khi không: CERT_REVOKED, UNENROLLED, DUPLICATE_SESSION hoặc
// QUEUE_EPOCH_RETIRED theo ErrorInfo; SERVER_UNAVAILABLE hẹn 5 phút khi server
// không nhận ra Agent (NOT_RECOGNIZED); SERVER_UNAVAILABLE hẹn ngắn với mọi lỗi khác
// (quá hạn, mất kết nối, lỗi database) và khi kết quả thiếu mốc.
func (s *sessionServer) openSession(ctx context.Context, agentID uuid.UUID, leaf *x509.Certificate, hello *uplinkv1.Hello, observedAt int64, log *slog.Logger) (*amv1.OpenSessionResponse, *uplinkv1.SessionClosed) {
	refuse := func(reason uplinkv1.CloseReason) *uplinkv1.SessionClosed {
		return &uplinkv1.SessionClosed{Reason: reason, RetryAfterMs: retryAfterFor(reason)}
	}
	callCtx, cancel := context.WithTimeout(ctx, s.amTimeout)
	defer cancel()
	resp, err := s.am.OpenSession(callCtx, &amv1.OpenSessionRequest{
		AgentId:                 agentID.String(),       // Danh tính từ chứng chỉ mTLS.
		CertificateSerialHex:    certSerialHex(leaf),    // Cùng dạng serial_hex lưu lúc cấp.
		GatewayInstanceId:       s.instanceID,           // Tiến trình đang giữ stream.
		InstallId:               hello.GetInstallId(),   // UUID bản cài Agent khai.
		MachineGuid:             hello.GetMachineGuid(), // Giữ cả chuỗi trống để xét Q43.
		AgentVersion:            hello.GetAgentVersion(),
		SupportsUninstallSecret: hello.GetSupportsUninstallSecret(), // Khả năng do chính stream mTLS khai.
		HelloObservedAtUnixMs:   observedAt,                         // Dùng làm lần thấy đầu của phiên.
		QueueEpoch:              hello.GetQueueEpoch(),              // Hàng đợi Agent Management đối chiếu trước khi trả mốc.
		LastSeenAck:             hello.GetLastSeenAck(),             // Mốc Agent báo, đầu vào của đối chiếu mốc (06.1).
		SupportedCommands:       hello.GetSupportedCommands(),       // Chép nguyên; Agent Management bỏ trùng và cắt còn 32 (LLD 9.3 mục 6.3).
		PolicySections:          hello.GetPolicySections(),          // Chép nguyên; Agent Management làm sạch (LLD 9.3 mục 21).
		// Luôn có mặt, kể cả 0: vắng nghĩa là Gateway bản cũ và Agent Management giữ giá trị đang lưu, nên Agent
		// đã lùi về bản không biết kiểm mã vẫn được cấp mã nó không hiểu (LLD 9.7 mục 8.2).
		UninstallCodeVersion: proto.Uint32(hello.GetUninstallCodeVersion()),
		Upgrade:              hello.GetUpgrade(), // Chép nguyên; Agent Management làm sạch (06.21 mục 7.3).
		// Gateway này có chép Hello.upgrade, nên vắng nó nghĩa là Agent không nhớ việc nào. Thiếu cờ thì Agent
		// Management không bao giờ nhận ra Máy đã quên lần cài dở, và Máy đó tải lại sau mỗi lần bật.
		ReadsUpgrade: true,
	})
	if err == nil {
		// Thiếu mốc nào thì HelloResult không đủ để Agent bỏ bản ghi đã nhận:
		// coi như Agent Management chưa sẵn sàng, Agent nối lại sau.
		if len(resp.GetReceived()) != len(uplinkcontract.ReceiveStreams) {
			log.ErrorContext(ctx, "OpenSession không trả đủ mốc", "received", len(resp.GetReceived()))
			return nil, refuse(uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE)
		}
		return resp, nil
	}
	if reason, ok := agentmanagementcontract.OpenSessionReason(err); ok {
		log.InfoContext(ctx, "Agent Management từ chối mở phiên", "reason", reason.String())
		switch reason {
		case amv1.OpenSessionErrorReason_OPEN_SESSION_ERROR_REASON_CERT_REVOKED:
			return nil, refuse(uplinkv1.CloseReason_CLOSE_REASON_CERT_REVOKED)
		case amv1.OpenSessionErrorReason_OPEN_SESSION_ERROR_REASON_UNENROLLED:
			return nil, refuse(uplinkv1.CloseReason_CLOSE_REASON_UNENROLLED)
		case amv1.OpenSessionErrorReason_OPEN_SESSION_ERROR_REASON_DUPLICATE_SESSION:
			return nil, refuse(uplinkv1.CloseReason_CLOSE_REASON_DUPLICATE_SESSION)
		case amv1.OpenSessionErrorReason_OPEN_SESSION_ERROR_REASON_QUEUE_EPOCH_RETIRED:
			// Hàng đợi đã nghỉ (06.1): Agent tạo hàng đợi mới rồi tự chờ theo
			// lịch thử lại có jitter, nên không kèm retry_after_ms.
			return nil, refuse(uplinkv1.CloseReason_CLOSE_REASON_QUEUE_EPOCH_RETIRED)
		case amv1.OpenSessionErrorReason_OPEN_SESSION_ERROR_REASON_NOT_RECOGNIZED:
			// Không phải bằng chứng bản cài đã kết thúc (database vừa lùi về bản sao cũ, đồng hồ
			// máy chủ sai): Agent phải giữ danh tính và hàng đợi, nên chỉ hẹn nối lại, và hẹn
			// lâu hơn lỗi hạ tầng vì chỉ người vận hành sửa được (LLD 9.7 Đ10).
			return nil, &uplinkv1.SessionClosed{
				Reason:       uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE,
				RetryAfterMs: uint32(agentmanagementcontract.NotRecognizedRetry / time.Millisecond), // #nosec G115 -- hằng 5 phút.
			}
		}
	}
	log.WarnContext(ctx, "Agent Management không mở được phiên", "err", err)
	return nil, refuse(uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE)
}

// handleBatch kiểm một lô, giữ chỗ ở Agent Management, ghi các khoảng đã
// giữ chỗ lên bus rồi xác nhận, theo "Trình tự ghi lô" (06.1) bước 1–4. Ghi
// bus nằm ngoài mọi giao dịch PostgreSQL, giữa hai lời gọi Agent Management
// (Q10).
//
// Tham số:
//   - ctx:        context của stream.
//   - ref:        Agent (từ chứng chỉ, không từ nội dung lô) và phiên do
//     OpenSession cấp.
//   - installID:  install_id trong Hello mở phiên, dạng chuẩn; chỉ Status và
//     kết quả lệnh mang theo.
//   - epoch:      queue_epoch của Hello mở phiên.
//   - b:          lô agent gửi.
//   - observedAt: giờ UTC (mili giây) từ Recv; chỉ ghi sau khi kiểm khuôn dạng.
//   - log:        logger đã gắn agent_id và session_id.
//
// Trả (frame, UNSPECIFIED) để gửi lại agent: Ack sau khi broker xác nhận đủ
// mọi khoảng và Agent Management commit, hoặc khi lô đã nhận trọn (không ghi
// bus); Reject INVALID_BATCH, UNSUPPORTED_VERSION, SEQ_GAP (kèm
// expected_seq), SEQ_CONFLICT, hoặc RETRY_LATER (kèm thời gian chờ) khi
// Gateway hết chỗ xử lý lô (1 giây, chưa kiểm hay ghi gì), khi giữ chỗ lỗi
// tạm thời hay broker chưa xác nhận đủ trong hạn (chỗ giữ còn nguyên, mốc
// không đổi), khi Agent vượt trần kết quả lệnh (chờ tới khi đủ chỗ, chưa giữ
// chỗ gì), hoặc khi phần chưa xác nhận giao phạm vi chặn sau khôi phục
// (60 giây, Q50; mốc không đổi). Trả (nil, lý do) khi phải đóng phiên: REPLACED, CERT_REVOKED,
// UNENROLLED theo lỗi của Agent Management; SERVER_UNAVAILABLE khi phiên
// không còn ghi được, khi xác nhận không chắc đã có hiệu lực (Agent đọc lại
// mốc qua HelloResult), hoặc khi kết quả trái hợp đồng.
func (s *sessionServer) handleBatch(ctx context.Context, ref *amv1.SessionRef, installID string, epoch []byte, b *uplinkv1.UplinkBatch, observedAt int64, log *slog.Logger) (*uplinkv1.GatewayFrame, uplinkv1.CloseReason) {
	keep := uplinkv1.CloseReason_CLOSE_REASON_UNSPECIFIED
	// Lấy chỗ trước mọi bước tốn CPU (giải mã payload) hay gọi ra ngoài. Hết
	// chỗ thì trả lời ngay thay vì chờ: vòng frame của phiên quay lại đọc
	// heartbeat, và agent tự chờ theo retry_after_ms (06.1).
	release, ok := s.acquireSlot()
	if !ok {
		log.DebugContext(ctx, "Gateway hết chỗ xử lý lô", "stream", b.GetStream().String(), "first_seq", b.GetFirstSeq())
		return rejectFrame(b, uplinkv1.RejectCode_REJECT_CODE_RETRY_LATER, 0, overloadRetryAfterMs), keep
	}
	defer release() // Trả chỗ khi lô xong, kể cả khi đóng phiên.
	if code := checkBatch(b); code != uplinkv1.RejectCode_REJECT_CODE_UNSPECIFIED {
		return rejectFrame(b, code, 0, 0), keep
	}
	// Không có chỗ ghi thì Gateway này chưa đọc được luồng đó: từ chối như kiểu
	// chưa hỗ trợ trước khi giữ chỗ, để số không bị giữ mà không bao giờ ghi được.
	if !s.hasBusWriter(b.GetStream()) {
		return rejectFrame(b, uplinkv1.RejectCode_REJECT_CODE_UNSUPPORTED_VERSION, 0, 0), keep
	}
	// Byte gốc của từng phần tử, không giải mã rồi mã hoá lại (06.1 bước 1).
	elements, err := uplinkcontract.SplitElements(b.GetPayload())
	if err != nil || len(elements) != int(b.GetCount()) {
		return rejectFrame(b, uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH, 0, 0), keep
	}
	if s.presence != nil {
		s.presence.observed(ref.GetSessionId(), observedAt)
	}
	reachedBus := false // Lô đã tới bước ghi bus chưa; đặt ngay trước khi ghi.
	// Trần của một Agent ở luồng này, sau khi biết lô đúng khuôn dạng và trước khi
	// tốn lời gọi Agent Management (LLD 9.3 mục 6.4, LLD 9.4 mục 5.4). Chỉ hai luồng
	// có trần riêng: consumer của chúng cập nhật từng bản ghi trong PostgreSQL nên đọc
	// chậm hơn Gateway ghi nhiều lần.
	var (
		limit     *agentLimiter
		throttled prometheus.Counter
	)
	switch b.GetStream() {
	case uplinkv1.Stream_STREAM_COMMAND_RESULT:
		limit, throttled = s.commandResultLimit, s.commandResultThrottled
	case uplinkv1.Stream_STREAM_SCAN:
		limit, throttled = s.scanLimit, s.scanThrottled
	}
	if limit != nil {
		if wait := limit.take(ref.GetAgentId(), len(elements)); wait > 0 {
			throttled.Inc()
			// Mức debug: Agent gửi dồn không được làm đầy log; bộ đếm báo cho vận hành.
			log.DebugContext(ctx, "Agent vượt trần của luồng", "stream", b.GetStream().String(), "first_seq", b.GetFirstSeq(), "count", b.GetCount(), "wait", wait)
			return rejectFrame(b, uplinkv1.RejectCode_REJECT_CODE_RETRY_LATER, 0, commandResultRetryAfterMs(wait)), keep
		}
		// Mọi lối ra trước bước ghi bus đều trả lại phần vừa trừ, vì Gateway chưa
		// nhận bản ghi nào. Đã ghi mà broker không xác nhận thì vẫn tính: một phần
		// có thể đã lên bus, và consumer vẫn phải đọc phần đó.
		defer func() {
			if !reachedBus {
				limit.refund(ref.GetAgentId(), len(elements))
			}
		}()
	}
	// Cùng hàm với công cụ đối soát của Agent Management (khớp từng byte).
	fingerprints := uplinkcontract.Fingerprints(b.GetPayloadVersion(), elements)

	reserveCtx, cancelReserve := context.WithTimeout(ctx, s.amTimeout)
	defer cancelReserve()
	reserved, err := s.am.ReserveUplink(reserveCtx, &amv1.ReserveUplinkRequest{
		GatewayInstanceId: s.instanceID,    // Agent Management kiểm tiến trình này giữ phiên.
		Session:           ref,             // Cặp Agent và phiên của stream.
		QueueEpoch:        epoch,           // Hàng đợi của Hello.
		Stream:            b.GetStream(),   // Luồng đã qua checkBatch.
		FirstSeq:          b.GetFirstSeq(), // Số của phần tử đầu.
		Fingerprints:      fingerprints,    // Một fingerprint mỗi số, theo thứ tự.
	})
	if err != nil {
		if held(err) {
			// Phạm vi chặn sau khôi phục (06.1 Q50 bước 2): chưa giữ chỗ hay ghi
			// gì; Agent giữ lô trong hàng đợi và gửi lại sau thời gian chờ.
			log.InfoContext(ctx, "lô nằm trong phạm vi chặn sau khôi phục", "stream", b.GetStream().String(), "first_seq", b.GetFirstSeq())
			return rejectFrame(b, uplinkv1.RejectCode_REJECT_CODE_RETRY_LATER, 0, receiveHeldRetryAfterMs), keep
		}
		if reason, ok := agentmanagementcontract.UplinkReason(err); ok {
			log.InfoContext(ctx, "Agent Management từ chối giữ chỗ", "reason", reason.String())
			return nil, uplinkCloseReason(reason)
		}
		if agentmanagementcontract.UplinkContractViolation(err) {
			// Lỗi vĩnh viễn: gửi lại cùng lô vẫn bị từ chối, nên không trả
			// RETRY_LATER. Đóng phiên kèm thời gian chờ để Agent không gửi lại
			// ngay, và để vận hành thấy lệch phiên bản qua bộ đếm.
			return nil, s.contractError(ctx, log, "giữ chỗ", err)
		}
		// Lỗi hạ tầng (UNAVAILABLE, DEADLINE_EXCEEDED…): giữ chỗ chưa xảy ra
		// hoặc lặp lại được với cùng fingerprint, nên Agent gửi lại lô sau
		// thời gian chờ.
		log.WarnContext(ctx, "không giữ chỗ được lô", "err", err)
		return rejectFrame(b, uplinkv1.RejectCode_REJECT_CODE_RETRY_LATER, 0, unavailableRetryAfterMs), keep
	}
	switch result := reserved.GetResult().(type) {
	case *amv1.ReserveUplinkResponse_Received:
		return ackFrame(result.Received), keep
	case *amv1.ReserveUplinkResponse_ExpectedSeq:
		return rejectFrame(b, uplinkv1.RejectCode_REJECT_CODE_SEQ_GAP, result.ExpectedSeq, 0), keep
	case *amv1.ReserveUplinkResponse_ConflictSeq:
		// Ghi số và luồng để đối soát, không ghi payload (06.1 "Lỗi và hành vi reconnect").
		log.WarnContext(ctx, "số đang giữ chỗ đổi nội dung", "stream", b.GetStream().String(), "seq", result.ConflictSeq)
		return rejectFrame(b, uplinkv1.RejectCode_REJECT_CODE_SEQ_CONFLICT, 0, 0), keep
	case *amv1.ReserveUplinkResponse_Reservation:
		runs := result.Reservation.GetRuns()
		last := b.GetFirstSeq() + int64(b.GetCount()) - 1 // checkBatch đã loại trường hợp tràn.
		if len(runs) == 0 || runs[len(runs)-1].GetLastSeq() != last {
			log.ErrorContext(ctx, "kết quả giữ chỗ trái hợp đồng")
			return nil, uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE
		}
		// write ghi phần đã giữ chỗ lên topic của luồng.
		write, err := s.prepareBusWrite(ref, installID, epoch, b, elements, runs)
		if err != nil {
			log.ErrorContext(ctx, "kết quả giữ chỗ trái hợp đồng", "err", err)
			return nil, uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE
		}
		// Bước 3: ghi mọi khoảng lên bus, ngoài giao dịch PostgreSQL, và chờ
		// broker xác nhận đủ trong hạn riêng của bus.
		reachedBus = true // Từ đây lô tính vào trần của luồng, dù ghi có lỗi.
		writeCtx, cancelWrite := context.WithTimeout(ctx, s.busTimeout)
		err = write(writeCtx)
		cancelWrite()
		if err != nil {
			// Chưa chắc mọi khoảng đã lên bus: không xác nhận, mốc và chỗ giữ
			// giữ nguyên. Agent gửi lại sau thời gian chờ; bản sao trên bus
			// (nếu có) mang cùng định danh, nhóm, tên Máy và giờ nhận.
			log.WarnContext(ctx, "broker chưa xác nhận đủ lô", "stream", b.GetStream().String(), "first_seq", b.GetFirstSeq(), "err", err)
			return rejectFrame(b, uplinkv1.RejectCode_REJECT_CODE_RETRY_LATER, 0, unavailableRetryAfterMs), keep
		}
		// Bước 4: xác nhận phần đã ghi, với hạn riêng (không dùng phần còn
		// lại của hạn giữ chỗ đã bị lần ghi bus tiêu bớt).
		commitCtx, cancelCommit := context.WithTimeout(ctx, s.amTimeout)
		defer cancelCommit()
		from := runs[0].GetFirstSeq()
		committed, err := s.am.CommitUplink(commitCtx, &amv1.CommitUplinkRequest{
			GatewayInstanceId: s.instanceID,                        // Agent Management kiểm tiến trình này vẫn giữ phiên.
			Session:           ref,                                 // Cặp Agent và phiên đã giữ chỗ.
			QueueEpoch:        epoch,                               // Cùng hàng đợi lúc giữ chỗ.
			Stream:            b.GetStream(),                       // Luồng của lô đã giữ chỗ.
			FirstSeq:          from,                                // Số đầu của phần đã giữ chỗ.
			Fingerprints:      fingerprints[from-b.GetFirstSeq():], // Phần đã giữ chỗ tới số cuối.
		})
		if err != nil {
			if held(err) {
				// Agent Management đã rollback, mốc chưa dời: phần đã lên bus
				// bị ẩn khi đọc cho tới khi đối soát (06.1 Q50 bước 2–3).
				log.InfoContext(ctx, "xác nhận nằm trong phạm vi chặn sau khôi phục", "stream", b.GetStream().String(), "first_seq", from)
				return rejectFrame(b, uplinkv1.RejectCode_REJECT_CODE_RETRY_LATER, 0, receiveHeldRetryAfterMs), keep
			}
			// Không biết commit đã có hiệu lực hay chưa: đóng phiên để Agent
			// đọc lại mốc qua HelloResult (06.1 bước 4).
			reason, ok := agentmanagementcontract.UplinkReason(err)
			log.WarnContext(ctx, "không xác nhận được lô", "reason", reason.String(), "err", err)
			if !ok {
				return nil, uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE
			}
			return nil, uplinkCloseReason(reason)
		}
		return ackFrame(committed.GetReceived()), keep
	}
	log.ErrorContext(ctx, "kết quả giữ chỗ rỗng")
	return nil, uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE
}

// handleGapNotice chuyển GapNotice của Agent cho Agent Management (06.1
// "Khai báo khoảng đã bỏ" bước 2–3): hàng đợi tại máy đầy nên Agent đã bỏ
// các bản ghi ngay sau mốc, server ghi khoảng loại 1 và dời mốc qua khoảng
// để luồng không kẹt ở SEQ_GAP. Không ghi gì lên bus: khoảng không phải sự
// kiện.
//
// GapNotice lấy một chỗ xử lý lô của Gateway như một lô: nó cũng giữ kết
// nối tới Agent Management trong một giao dịch khoá mốc, nên tính vào trần
// đồng thời để một nhóm Agent nối lại cùng lúc không vượt qua được trần đó.
//
// Tham số:
//   - ctx:        context của stream.
//   - ref:        Agent (từ chứng chỉ) và phiên do OpenSession cấp.
//   - epoch:      queue_epoch của Hello mở phiên; khoảng thuộc hàng đợi này.
//   - g:          GapNotice Agent gửi.
//   - observedAt: giờ UTC (mili giây) từ Recv, ghi quan sát phiên.
//   - log:        logger đã gắn agent_id và session_id.
//
// Trả (frame, UNSPECIFIED) để gửi lại Agent: Ack với mốc mới khi Agent
// Management đã ghi khoảng; Reject INVALID_GAP kèm số server chờ khi khai báo
// sai (expected_seq 0 khi luồng không có mốc hoặc đã hết số); Reject
// RETRY_LATER kèm 1 giây khi Gateway hết chỗ xử lý (chưa gọi gì), hoặc kèm
// 60 giây khi khoảng giao phạm vi chặn sau khôi phục (Q50; không ghi gì).
// Trả (nil, lý do) khi phải đóng phiên: REPLACED, CERT_REVOKED, UNENROLLED
// theo lỗi của Agent Management; SERVER_UNAVAILABLE với lỗi trái hợp đồng
// (INVALID_ARGUMENT, lỗi vĩnh viễn: ghi log Error và đếm, xem
// contractError) và với lỗi khác, kể cả khi không biết giao dịch đã commit
// hay chưa: gửi lại cùng GapNotice sau khi đã commit sẽ nhận INVALID_GAP,
// nên Agent phải nối lại và đọc mốc qua HelloResult.
func (s *sessionServer) handleGapNotice(ctx context.Context, ref *amv1.SessionRef, epoch []byte, g *uplinkv1.GapNotice, observedAt int64, log *slog.Logger) (*uplinkv1.GatewayFrame, uplinkv1.CloseReason) {
	keep := uplinkv1.CloseReason_CLOSE_REASON_UNSPECIFIED
	// Hết chỗ thì trả lời ngay, như lô; vòng frame quay lại đọc heartbeat.
	release, ok := s.acquireSlot()
	if !ok {
		log.DebugContext(ctx, "Gateway hết chỗ xử lý GapNotice", "stream", g.GetStream().String(), "first_seq", g.GetFirstSeq())
		return gapRejectFrame(g, uplinkv1.RejectCode_REJECT_CODE_RETRY_LATER, 0, overloadRetryAfterMs), keep
	}
	defer release() // Trả chỗ khi xong, kể cả khi đóng phiên.
	// Luồng không có mốc thì không có số kế tiếp để chỉ cho Agent (06.1:
	// INVALID_GAP kèm expected_seq chỉ khi còn số kế tiếp).
	if !slices.Contains(uplinkcontract.ReceiveStreams, g.GetStream()) {
		return gapRejectFrame(g, uplinkv1.RejectCode_REJECT_CODE_INVALID_GAP, 0, 0), keep
	}
	if s.presence != nil {
		s.presence.observed(ref.GetSessionId(), observedAt)
	}
	callCtx, cancel := context.WithTimeout(ctx, s.amTimeout)
	defer cancel()
	declared, err := s.am.DeclareGap(callCtx, &amv1.DeclareGapRequest{
		GatewayInstanceId: s.instanceID, // Agent Management kiểm tiến trình này giữ phiên.
		Session:           ref,          // Cặp Agent và phiên của stream.
		QueueEpoch:        epoch,        // Hàng đợi của Hello, không lấy từ frame.
		Gap:               g,            // Chép nguyên; Agent Management kiểm dưới khoá mốc.
	})
	if err != nil {
		if held(err) {
			// Phạm vi chặn sau khôi phục (06.1 Q50 bước 2): chưa ghi gì, Agent
			// giữ khai báo và gửi lại sau thời gian chờ.
			log.InfoContext(ctx, "khai báo khoảng nằm trong phạm vi chặn sau khôi phục", "stream", g.GetStream().String(), "first_seq", g.GetFirstSeq())
			return gapRejectFrame(g, uplinkv1.RejectCode_REJECT_CODE_RETRY_LATER, 0, receiveHeldRetryAfterMs), keep
		}
		if reason, ok := agentmanagementcontract.UplinkReason(err); ok {
			log.InfoContext(ctx, "Agent Management từ chối khai báo khoảng", "reason", reason.String())
			return nil, uplinkCloseReason(reason)
		}
		if agentmanagementcontract.UplinkContractViolation(err) {
			// Lỗi vĩnh viễn: cùng cách với lô (handleBatch).
			return nil, s.contractError(ctx, log, "khai báo khoảng", err)
		}
		// Lỗi hạ tầng: không biết giao dịch đã commit chưa (xem chú thích hàm).
		log.WarnContext(ctx, "không khai báo được khoảng", "stream", g.GetStream().String(), "first_seq", g.GetFirstSeq(), "err", err)
		return nil, uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE
	}
	switch result := declared.GetResult().(type) {
	case *amv1.DeclareGapResponse_Received:
		// Ghi số, không ghi nội dung: khoảng chỉ có số và lý do.
		log.InfoContext(ctx, "Agent khai báo khoảng đã bỏ", "stream", g.GetStream().String(),
			"first_seq", g.GetFirstSeq(), "last_seq", g.GetLastSeq(), "dropped_records", g.GetDroppedRecords(), "reason", g.GetReason().String())
		return ackFrame(result.Received), keep
	case *amv1.DeclareGapResponse_ExpectedSeq:
		log.InfoContext(ctx, "khai báo khoảng sai", "stream", g.GetStream().String(),
			"first_seq", g.GetFirstSeq(), "last_seq", g.GetLastSeq(), "expected_seq", result.ExpectedSeq)
		return gapRejectFrame(g, uplinkv1.RejectCode_REJECT_CODE_INVALID_GAP, result.ExpectedSeq, 0), keep
	}
	log.ErrorContext(ctx, "kết quả khai báo khoảng rỗng")
	return nil, uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE
}

// acquireSlot lấy một chỗ xử lý lô trong batchSlots mà không chờ: lô và
// GapNotice đều giữ kết nối tới Agent Management (và broker) nên cùng tính
// vào trần MaxConcurrentBatches.
//
// Trả hàm trả chỗ và true khi lấy được (phía gọi defer hàm đó); nil và false
// khi Gateway đã đủ chỗ, phía gọi trả ngay RETRY_LATER kèm 1 giây.
func (s *sessionServer) acquireSlot() (func(), bool) {
	select {
	case s.batchSlots <- struct{}{}:
		return func() { <-s.batchSlots }, true
	default:
		return nil, false
	}
}

// contractError ghi một lần Agent Management từ chối yêu cầu uplink vì trái
// hợp đồng (agentmanagementcontract.UplinkContractViolation): log Error,
// tăng bộ đếm edr_agent_gateway_uplink_contract_errors_total. Lỗi vĩnh viễn
// thì gửi lại cùng lô hay GapNotice cũng không qua, nên phiên bị đóng
// SERVER_UNAVAILABLE kèm thời gian chờ (retryAfterFor) thay vì Reject
// RETRY_LATER: Agent nối lại theo lịch thử lại có jitter, không gửi lại mãi
// trên cùng phiên (CODING_STANDARDS "Thử lại có giới hạn").
//
// Tham số:
//   - ctx:  context của stream.
//   - log:  logger đã gắn agent_id và session_id.
//   - what: bước bị từ chối ("giữ chỗ", "khai báo khoảng"), cho log.
//   - err:  lỗi gRPC Agent Management trả.
//
// Trả CLOSE_REASON_SERVER_UNAVAILABLE để phía gọi đóng phiên.
func (s *sessionServer) contractError(ctx context.Context, log *slog.Logger, what string, err error) uplinkv1.CloseReason {
	log.ErrorContext(ctx, "Agent Management từ chối yêu cầu trái hợp đồng", "step", what, "err", err)
	s.contractErrors.Inc()
	return uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE
}

// gapRejectFrame dựng frame Reject cho GapNotice g. Phiên vẫn mở (06.1).
//
// Tham số:
//   - g:            GapNotice bị từ chối; stream và first_seq được chép sang
//     để Agent biết khai báo nào.
//   - code:         INVALID_GAP hoặc RETRY_LATER.
//   - expected:     số server chờ, chỉ với INVALID_GAP; 0 khi không còn số.
//   - retryAfterMs: thời gian chờ tối thiểu, chỉ với RETRY_LATER.
//
// Trả frame Reject sẵn để gửi; không lỗi.
func gapRejectFrame(g *uplinkv1.GapNotice, code uplinkv1.RejectCode, expected int64, retryAfterMs uint32) *uplinkv1.GatewayFrame {
	return reject(g.GetStream(), g.GetFirstSeq(), code, expected, retryAfterMs)
}

// uplinkCloseReason đổi lý do lỗi của ReserveUplink/CommitUplink/DeclareGap
// thành lý do đóng phiên gửi cho Agent.
//
// Tham số:
//   - reason: UplinkErrorReason đọc từ ErrorInfo.
//
// Trả REPLACED, CERT_REVOKED, UNENROLLED theo đúng lý do; SERVER_UNAVAILABLE
// với SESSION_CLOSED, FORBIDDEN và RESERVATION_MISMATCH, để Agent nối lại và
// đọc mốc qua HelloResult.
func uplinkCloseReason(reason amv1.UplinkErrorReason) uplinkv1.CloseReason {
	switch reason {
	case amv1.UplinkErrorReason_UPLINK_ERROR_REASON_REPLACED:
		return uplinkv1.CloseReason_CLOSE_REASON_REPLACED
	case amv1.UplinkErrorReason_UPLINK_ERROR_REASON_CERT_REVOKED:
		return uplinkv1.CloseReason_CLOSE_REASON_CERT_REVOKED
	case amv1.UplinkErrorReason_UPLINK_ERROR_REASON_UNENROLLED:
		return uplinkv1.CloseReason_CLOSE_REASON_UNENROLLED
	}
	return uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE
}

// held báo lỗi của ReserveUplink, CommitUplink hay DeclareGap là
// RECEIVE_HELD: phần chưa xác nhận giao phạm vi chặn sau khôi phục, Agent
// Management đã rollback và phiên vẫn dùng được (06.1 Q50 bước 2).
//
// Tham số:
//   - err: lỗi gRPC của lời gọi.
//
// Trả true chỉ với RECEIVE_HELD; false với lỗi phiên và lỗi hạ tầng.
func held(err error) bool {
	reason, ok := agentmanagementcontract.UplinkReason(err)
	return ok && reason == amv1.UplinkErrorReason_UPLINK_ERROR_REASON_RECEIVE_HELD
}

// ackFrame dựng frame Ack mang mốc Agent Management trả.
//
// Tham số:
//   - received: mốc của luồng sau khi giữ chỗ hoặc commit.
func ackFrame(received *uplinkv1.Cursor) *uplinkv1.GatewayFrame {
	return &uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_Ack{Ack: &uplinkv1.Ack{Received: received}}}
}

// checkBatch kiểm khuôn dạng một lô (06.1 "Trình tự ghi lô" bước 1; "Lỗi và
// hành vi reconnect"; kế hoạch Q12) theo đúng thứ tự: hai giới hạn lô, số
// thứ tự, kiểu payload, rồi mới giải mã và so count với số phần tử thật.
//
// Tham số:
//   - b: lô agent gửi.
//
// Trả UNSPECIFIED khi hợp lệ; INVALID_BATCH khi vượt giới hạn (kể cả lô có
// kiểu chưa hỗ trợ) hoặc sai cấu trúc; UNSUPPORTED_VERSION khi lô trong giới
// hạn nhưng cặp luồng và phiên bản payload chưa hỗ trợ. Chỉ kiểm cấu trúc
// protobuf; Event normalize kiểm ý nghĩa trường và xử lý lỗi theo từng phần tử.
func checkBatch(b *uplinkv1.UplinkBatch) uplinkv1.RejectCode {
	// Hai giới hạn lab trước mọi bước khác, nhất là trước proto.Unmarshal:
	// lô quá lớn bị từ chối mà Gateway không tốn CPU và bộ nhớ giải mã nó.
	// count lớn hơn trần là sai dù payload có bao nhiêu phần tử; payload dài
	// hơn trần là sai dù count nhỏ (một phần tử khổng lồ).
	if b.GetCount() > uplinkcontract.MaxBatchRecords || len(b.GetPayload()) > uplinkcontract.MaxBatchPayloadBytes {
		return uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH
	}
	// first_seq ≥ 1 và count ≥ 1 (06.1: dãy bắt đầu từ 1); first + count − 1
	// không tràn int64.
	if b.GetFirstSeq() < 1 || b.GetCount() == 0 || b.GetFirstSeq() > math.MaxInt64-int64(b.GetCount()) {
		return uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH
	}
	switch {
	case b.GetStream() == uplinkv1.Stream_STREAM_TELEMETRY && b.GetPayloadVersion() == uplinkcontract.TelemetryPayloadV1:
		var payload uplinkv1.TelemetryBatchV1
		if err := proto.Unmarshal(b.GetPayload(), &payload); err != nil || len(payload.GetEvents()) != int(b.GetCount()) {
			return uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH
		}
		for _, e := range payload.GetEvents() {
			// Giữ quy tắc v1: bản ghi phải có một body đã biết.
			if e.GetBody() == nil {
				return uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH
			}
		}
	case b.GetStream() == uplinkv1.Stream_STREAM_ALERT && b.GetPayloadVersion() == uplinkcontract.AlertPayloadV1:
		var payload uplinkv1.AlertBatchV1
		if err := proto.Unmarshal(b.GetPayload(), &payload); err != nil || len(payload.GetEvents()) != int(b.GetCount()) {
			return uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH
		}
		for _, e := range payload.GetEvents() {
			// Tag finding riêng ngăn phần tử TELEMETRY được nhận nhầm ở luồng này.
			if e.GetFinding() == nil {
				return uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH
			}
		}
	case b.GetStream() == uplinkv1.Stream_STREAM_STATUS && b.GetPayloadVersion() == uplinkcontract.StatusPayloadV1:
		// Status không có body bắt buộc: thiếu tên Máy hay hàng đợi là hợp
		// lệ (Agent chưa đo được), Agent Management xử lý từng trường.
		var payload uplinkv1.StatusBatchV1
		if err := proto.Unmarshal(b.GetPayload(), &payload); err != nil || len(payload.GetEvents()) != int(b.GetCount()) {
			return uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH
		}
	case b.GetStream() == uplinkv1.Stream_STREAM_COMMAND_RESULT && b.GetPayloadVersion() == uplinkcontract.CommandResultPayloadV1:
		// Chỉ kiểm giải mã được và đủ số phần tử. Mã lệnh sai dạng hay trạng thái
		// lạ đi tiếp để Agent Management đếm rồi bỏ qua: từ chối ở đây làm Agent
		// dừng cả luồng (LLD 9.3 mục 6.4).
		var payload uplinkv1.CommandResultBatchV1
		if err := proto.Unmarshal(b.GetPayload(), &payload); err != nil || len(payload.GetResults()) != int(b.GetCount()) {
			return uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH
		}
	case b.GetStream() == uplinkv1.Stream_STREAM_SCAN && b.GetPayloadVersion() == uplinkcontract.ScanPayloadV1:
		// SCAN dùng descriptor riêng, SplitElements vẫn giữ byte từng phần tử.
		var payload scanv1.ScanBatchV1
		if err := proto.Unmarshal(b.GetPayload(), &payload); err != nil || len(payload.GetEvents()) != int(b.GetCount()) {
			return uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH
		}
		for _, e := range payload.GetEvents() {
			// Phần tử có body đi tiếp để Vector kiểm dữ liệu và chọn DLQ.
			if e.GetBody() == nil {
				return uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH
			}
		}
	case b.GetStream() == uplinkv1.Stream_STREAM_SCAN && b.GetPayloadVersion() == uplinkcontract.ScanPayloadV2:
		// Lô bản kê cách ly: cùng khuôn ScanBatchV1 nhưng chỉ chứa bản kê, để mọi sự kiện khác vẫn đi
		// bằng phiên bản 1 mà Gateway bản cũ đọc được.
		var payload scanv1.ScanBatchV1
		if err := proto.Unmarshal(b.GetPayload(), &payload); err != nil || len(payload.GetEvents()) != int(b.GetCount()) {
			return uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH
		}
		for _, e := range payload.GetEvents() {
			if e.GetQuarantineInventory() == nil {
				return uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH
			}
		}
	default:
		return uplinkv1.RejectCode_REJECT_CODE_UNSUPPORTED_VERSION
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
	return reject(b.GetStream(), b.GetFirstSeq(), code, expected, retryAfterMs)
}

// reject dựng frame Reject chung cho lô và GapNotice (rejectFrame,
// gapRejectFrame). Phiên vẫn mở (06.1).
//
// Tham số:
//   - stream:       luồng của lô hay khai báo bị từ chối.
//   - firstSeq:     first_seq của lô hay khai báo, để agent biết frame nào.
//   - code:         lý do.
//   - expected:     số server chờ (SEQ_GAP, INVALID_GAP); 0 nếu không có.
//   - retryAfterMs: thời gian chờ tối thiểu, chỉ với RETRY_LATER.
//
// Trả frame Reject sẵn để gửi; không lỗi.
func reject(stream uplinkv1.Stream, firstSeq int64, code uplinkv1.RejectCode, expected int64, retryAfterMs uint32) *uplinkv1.GatewayFrame {
	return &uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_Reject{Reject: &uplinkv1.Reject{
		Stream:       stream,       // Luồng của frame bị từ chối.
		FirstSeq:     firstSeq,     // Số đầu của frame bị từ chối.
		Code:         code,         // Agent rẽ nhánh theo mã này.
		ExpectedSeq:  expected,     // Số kế tiếp server chờ, nếu có.
		RetryAfterMs: retryAfterMs, // Thời gian chờ trước khi gửi lại.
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
// chờ rồi nối lại), với sessionCheckClosed thì gửi đúng lý do nó mang,
// rồi trả lỗi gửi nếu có; lỗi khác trả nguyên.
func endSession(stream uplinkv1.AgentSession_ConnectServer, err error) error {
	// Lý do từ danh sách thu hồi hay CheckSessions, của đúng stream này. CERT_REVOKED và
	// UNENROLLED không kèm retry_after: Agent không nối lại (LLD 9.7 mục 3.3).
	var closed sessionCheckClosed
	if errors.As(err, &closed) {
		reason := uplinkv1.CloseReason(closed)
		return closeSession(stream, reason, retryAfterFor(reason))
	}

	if errors.Is(err, errGatewayStopping) {
		return closeSession(stream, uplinkv1.CloseReason_CLOSE_REASON_SERVER_SHUTDOWN, unavailableRetryAfterMs)
	}
	if errors.Is(err, errFrameTooLarge) {
		// Lỗi phần mềm của Agent như frame đầu không phải Hello: không kèm
		// retry_after, Agent báo lỗi thay vì nối lại gửi cùng frame.
		return closeSession(stream, uplinkv1.CloseReason_CLOSE_REASON_PROTOCOL_ERROR, 0)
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
