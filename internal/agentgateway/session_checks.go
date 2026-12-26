package agentgateway

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
)

// SessionChecks giữ các stream đã mở và hỏi hiệu lực của chúng qua mTLS
// nội bộ. Worker chỉ báo kết quả, còn Connect sở hữu luồng ghi duy nhất.
type SessionChecks struct {
	am         am.AgentManagementServiceClient
	instanceID string
	timeout    time.Duration
	log        *slog.Logger
	mu         sync.Mutex                           // Bảo vệ đăng ký stream và lúc áp dụng kết quả.
	active     map[string]map[string]*checkedStream // Theo Agent rồi ID phiên để đọc tin chỉ nhắm một Agent.
}

type sessionPair struct{ agentID, sessionID string }

type checkedStream struct {
	pair     sessionPair
	closed   chan uplink.CloseReason // Một tín hiệu; worker không gọi stream.Send.
	commands chan struct{}           // Một tín hiệu "có thể có lệnh"; chỉ vòng Connect đọc (wakeCommands).
	policies chan struct{}           // Một tín hiệu "có thể có policy mới"; chỉ vòng Connect đọc (wakePolicies).
	secrets  chan struct{}           // Một tín hiệu "cần hỏi bí mật mã gỡ"; chỉ Connect đọc (wakeSecret).
}

// NewSessionChecks dựng sổ stream của instanceID; conn là đường mTLS tới
// Agent Management, timeout giới hạn từng RPC, log nhận lỗi định kỳ.
func NewSessionChecks(conn grpc.ClientConnInterface, instanceID string, timeout time.Duration, log *slog.Logger) *SessionChecks {
	return &SessionChecks{
		am: am.NewAgentManagementServiceClient(conn), instanceID: instanceID,
		timeout: timeout, log: log, active: make(map[string]map[string]*checkedStream),
	}
}

// NewDownlinkConsumer tạo client đọc agent.downlink từ brokers cho một tiến
// trình Gateway. Mỗi tiến trình cần mọi bản tin, nên client đọc thẳng mọi
// partition, không vào consumer group: group không chia gì và không giữ
// offset nào có ích, chỉ để lại một group mồ côi trong Redpanda sau mỗi lần
// khởi động. Bắt đầu ở cuối topic vì CheckSessions lúc mở kiểm cả thay đổi đã
// commit trước khi đọc bus. Trả lỗi khi cấu hình client sai.
// kafkaOpts truyền cấu hình TLS và danh tính của service gọi.
func NewDownlinkConsumer(brokers []string, kafkaOpts ...kgo.Opt) (*kgo.Client, error) {
	return kgo.NewClient(append([]kgo.Opt{
		kgo.SeedBrokers(brokers...),
		kgo.ConsumeTopics(agentpresencecontract.DownlinkTopic), // Không group: client tự đọc mọi partition.
		kgo.ConsumeResetOffset(kgo.NewOffset().AtEnd()),        // Chỉ đọc bản tin phát sau khi tiến trình mở.
	}, kafkaOpts...)...)
}

// noticeSource là phần của *kgo.Client mà Run dùng để đọc agent.downlink. Tách
// ra để test đưa thông báo vào mà không cần broker.
type noticeSource interface {
	// PollRecords chờ tới khi có bản ghi hoặc ctx huỷ, trả tối đa maxRecords bản ghi.
	PollRecords(ctx context.Context, maxRecords int) kgo.Fetches
}

// Run xử lý tin từ client và chụp toàn bộ phiên theo interval. Hai đường
// độc lập để dù broker ngắt hay có nhiều tin, vòng định kỳ vẫn kiểm phiên.
// Phía gọi huỷ ctx, đợi Run trả rồi đóng client.
func (s *SessionChecks) Run(ctx context.Context, client noticeSource, interval time.Duration, revocations *RevocationList) {
	var worker sync.WaitGroup
	worker.Go(func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.reconcile(ctx, "")
			}
		}
	})
	defer worker.Wait()

	for ctx.Err() == nil {
		fetches := client.PollRecords(ctx, agentpresencecontract.BatchSize)
		if ctx.Err() != nil {
			return
		}
		for _, fetchErr := range fetches.Errors() {
			s.log.WarnContext(ctx, "không đọc được thông báo Agent", "err", fetchErr.Err)
		}
		for record := range fetches.RecordsAll() {
			var notice am.AgentDownlink
			if err := proto.Unmarshal(record.Value, &notice); err != nil || notice.GetAgentId() != string(record.Key) {
				continue
			}
			id, err := uuid.Parse(notice.GetAgentId())
			if err != nil || id == uuid.Nil {
				continue
			}
			switch notice.GetKind() {
			case am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_CERTIFICATE_REVOKED:
				revocations.requestRefresh()
			case am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_SESSION_REPLACED:
			case am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_COMMAND_PENDING:
				s.wakeAgent(id.String(), (*checkedStream).wakeCommands)
				continue // Không đối chiếu phiên: FetchCommands tự kiểm.
			case am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_POLICY_CHANGED:
				s.wakeAgent(id.String(), (*checkedStream).wakePolicies)
				continue // Như trên, FetchPolicy tự kiểm.
			case am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_UNINSTALL_SECRET_CHANGED:
				s.wakeAgent(id.String(), (*checkedStream).wakeSecret)
				continue // Như trên, GetUninstallSecret tự kiểm.
			default:
				continue
			}
			s.reconcile(ctx, id.String())
		}
	}
}

// watch đăng ký đúng cặp do OpenSession trả. Hàm dọn chỉ bỏ tham chiếu mà
// lần đăng ký này tạo, kể cả khi phản hồi đối soát về sau khi đã dọn.
func (s *SessionChecks) watch(ref *am.SessionRef) (*checkedStream, func()) {
	stream := &checkedStream{
		pair:     sessionPair{ref.GetAgentId(), ref.GetSessionId()},
		closed:   make(chan uplink.CloseReason, 1),
		commands: make(chan struct{}, 1), // Đúng một chỗ: nhiều thông báo gộp làm một.
		policies: make(chan struct{}, 1), // Như commands.
		secrets:  make(chan struct{}, 1), // Như commands.
	}
	agentID, sessionID := stream.pair.agentID, stream.pair.sessionID
	s.mu.Lock()
	if s.active[agentID] == nil {
		s.active[agentID] = make(map[string]*checkedStream)
	}
	s.active[agentID][sessionID] = stream
	s.mu.Unlock()
	return stream, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		sessions := s.active[agentID]
		if sessions[sessionID] == stream {
			delete(sessions, sessionID)
			if len(sessions) == 0 {
				delete(s.active, agentID)
			}
		}
	}
}

// snapshot chụp stream của Agent được thông báo hoặc toàn bộ khi agentID
// rỗng. Không giữ khoá qua lúc gọi Agent Management.
func (s *SessionChecks) snapshot(agentID string) []*checkedStream {
	s.mu.Lock()
	defer s.mu.Unlock()
	if agentID != "" {
		return slices.Collect(maps.Values(s.active[agentID]))
	}
	var streams []*checkedStream
	for _, sessions := range s.active {
		streams = slices.AppendSeq(streams, maps.Values(sessions))
	}
	return streams
}

// reconcile kiểm các lô độc lập. Chờ một giây rồi thử lại một lần chỉ với
// các lô lỗi; sau đó để vòng định kỳ hoặc tin mới kích hoạt lần kiểm khác.
func (s *SessionChecks) reconcile(ctx context.Context, agentID string) {
	var failed [][]*checkedStream
	for batch := range slices.Chunk(s.snapshot(agentID), agentpresencecontract.BatchSize) {
		if ctx.Err() != nil {
			return
		}
		if !s.check(ctx, batch) {
			failed = append(failed, batch)
		}
	}
	if len(failed) == 0 {
		return
	}
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
		return
	}
	for _, batch := range failed {
		if ctx.Err() != nil {
			return
		}
		s.check(ctx, batch)
	}
}

// check gửi một lô hữu hạn cho Agent Management. Trả false khi RPC hoặc
// lô kết quả hỏng, giữ nguyên các stream. Chỉ báo đóng khi toàn bộ đáp ứng
// ghép được với đúng lô đã chụp, trong thời hạn của lời gọi. Phiên còn hiện
// hành mà có lệnh chờ, policy cần gửi hay bí mật mã gỡ chờ giao thì được đánh thức
// để lấy, bù cho thông báo bị mất.
func (s *SessionChecks) check(ctx context.Context, streams []*checkedStream) bool {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	req := &am.CheckSessionsRequest{GatewayInstanceId: s.instanceID}
	pending := make(map[sessionPair]*checkedStream, len(streams))
	for _, stream := range streams {
		pending[stream.pair] = stream
		req.Sessions = append(req.Sessions, &am.SessionRef{AgentId: stream.pair.agentID, SessionId: stream.pair.sessionID})
	}
	resp, err := s.am.CheckSessions(ctx, req)
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		s.log.WarnContext(ctx, "không đối chiếu được phiên Agent", "code", status.Code(err).String())
		return false
	}
	reasons := make(map[*checkedStream]uplink.CloseReason)
	// Phiên còn hiện hành và có lệnh gửi được, có policy cần gửi, hoặc có bí mật chờ giao.
	var commands, policies, secrets []*checkedStream
	for _, check := range resp.GetChecks() {
		ref := check.GetSession()
		pair := sessionPair{ref.GetAgentId(), ref.GetSessionId()}
		stream, found := pending[pair]
		reason, valid := checkCloseReason(check.GetStanding())
		if !found || !valid {
			s.log.WarnContext(ctx, "kết quả đối chiếu phiên sai hợp đồng")
			return false
		}
		delete(pending, pair)
		if reason != uplink.CloseReason_CLOSE_REASON_UNSPECIFIED {
			reasons[stream] = reason
			continue // Ba cờ dưới chỉ có nghĩa khi phiên còn hiện hành.
		}
		if check.GetCommandsWaiting() {
			commands = append(commands, stream)
		}
		if check.GetPolicyWaiting() {
			policies = append(policies, stream)
		}
		if check.GetUninstallSecretWaiting() {
			secrets = append(secrets, stream)
		}
	}
	if len(pending) != 0 {
		s.log.WarnContext(ctx, "kết quả đối chiếu thiếu cặp phiên")
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return false
	}
	for _, stream := range commands {
		stream.wakeCommands() // Stream đã đóng thì tín hiệu nằm lại kênh, không ai đọc.
	}
	for _, stream := range policies {
		stream.wakePolicies()
	}
	for _, stream := range secrets {
		stream.wakeSecret()
	}
	for stream, reason := range reasons {
		if s.active[stream.pair.agentID][stream.pair.sessionID] == stream {
			select {
			case stream.closed <- reason:
			default: // Connect đã được báo đóng.
			}
		}
	}
	return true
}

// checkCloseReason đổi trạng thái có thẩm quyền sang lý do gửi cho Agent.
// CURRENT giữ stream, giá trị lạ làm cả lô chưa đối chiếu được.
func checkCloseReason(standing am.SessionStanding) (uplink.CloseReason, bool) {
	switch standing {
	case am.SessionStanding_SESSION_STANDING_CURRENT:
		return uplink.CloseReason_CLOSE_REASON_UNSPECIFIED, true
	case am.SessionStanding_SESSION_STANDING_REPLACED:
		return uplink.CloseReason_CLOSE_REASON_REPLACED, true
	case am.SessionStanding_SESSION_STANDING_CERT_REVOKED:
		return uplink.CloseReason_CLOSE_REASON_CERT_REVOKED, true
	case am.SessionStanding_SESSION_STANDING_UNENROLLED:
		return uplink.CloseReason_CLOSE_REASON_UNENROLLED, true
	case am.SessionStanding_SESSION_STANDING_CLOSED:
		return uplink.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE, true
	default:
		return uplink.CloseReason_CLOSE_REASON_UNSPECIFIED, false
	}
}

// sessionCheckClosed: phiên phải đóng vì chứng chỉ vào danh sách thu hồi, vì lần
// đối chiếu nói nó hết hiệu lực, hoặc vì Agent Management nói vậy khi hỏi bí mật mã gỡ.
// Giá trị là lý do endSession gửi cho Agent.
type sessionCheckClosed uplink.CloseReason

func (sessionCheckClosed) Error() string { return "phiên Agent đã hết hiệu lực" }

// pendingSessionClose đọc tín hiệu của đúng stream trước khi ghi HelloResult,
// ưu tiên bằng chứng chứng chỉ đã thu hồi từ danh sách trong bộ nhớ. Trả
// sessionCheckClosed mang lý do đóng, hoặc nil khi chưa có tín hiệu nào.
func pendingSessionClose(revoked, checked <-chan uplink.CloseReason) error {
	select {
	case reason := <-revoked:
		return sessionCheckClosed(reason)
	default:
	}
	select {
	case reason := <-checked:
		return sessionCheckClosed(reason)
	default:
		return nil
	}
}
