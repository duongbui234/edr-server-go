package agentgateway

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
)

// StatusPublisher giữ các stream đã được chấp nhận và phát quan sát lên
// agent.status. Lỗi bus không chặn mở phiên hoặc nhận lô của Agent.
type StatusPublisher struct {
	client     *kgo.Client
	instanceID string
	log        *slog.Logger
	mu         sync.Mutex
	active     map[string]*amv1.AgentPresenceObservation // Khoá theo ID phiên để hai stream không xoá nhầm nhau.
}

// NewStatusPublisher tạo producer cho broker và topic cấu hình; instanceID
// là ID gửi trong OpenSession. Trả lỗi nếu khuôn dạng cấu hình không hợp lệ.
// kafkaOpts truyền cấu hình TLS và danh tính của service gọi.
func NewStatusPublisher(brokers []string, topic, instanceID string, log *slog.Logger, kafkaOpts ...kgo.Opt) (*StatusPublisher, error) {
	if !agentpresencecontract.ValidGatewayInstanceID(instanceID) || len(brokers) == 0 || topic == "" {
		return nil, fmt.Errorf("cấu hình phát trạng thái Agent thiếu Kafka hoặc ID Gateway hợp lệ")
	}
	client, err := kgo.NewClient(append([]kgo.Opt{
		kgo.SeedBrokers(brokers...), // Tìm leader của topic đã tạo.
		kgo.DefaultProduceTopic(topic),
		kgo.RequiredAcks(kgo.AllISRAcks()),          // Broker xác nhận theo số bản sao đồng bộ.
		kgo.MaxBufferedRecords(4096),                // Giới hạn bộ nhớ nếu bus bị gián đoạn.
		kgo.RecordDeliveryTimeout(15 * time.Second), // Cho lần gửi sau cơ hội khi bus chập chờn.
	}, kafkaOpts...)...)
	if err != nil {
		return nil, fmt.Errorf("cấu hình phát trạng thái Agent: %w", err)
	}
	return &StatusPublisher{client: client, instanceID: instanceID, log: log, active: make(map[string]*amv1.AgentPresenceObservation)}, nil
}

// Run chụp tuần tự mỗi bản gộp theo interval do service hoặc lab đặt, tới
// khi ctx bị huỷ. Mỗi mục giữ giờ đã quan sát khi nhận frame.
func (p *StatusPublisher) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.mu.Lock()
			observations := make([]*amv1.AgentPresenceObservation, 0, len(p.active))
			for _, observation := range p.active {
				observations = append(observations, observation)
			}
			p.mu.Unlock()
			for batch := range slices.Chunk(observations, agentpresencecontract.BatchSize) {
				p.publish(amv1.AgentPresenceKind_AGENT_PRESENCE_KIND_OBSERVATIONS, batch)
			}
		}
	}
}

// Close chờ các bản tin đã xếp hàng trong hạn ctx, rồi đóng Kafka client.
// Trả lỗi nếu phải dừng trước khi hàng gửi rỗng.
func (p *StatusPublisher) Close(ctx context.Context) error {
	err := p.client.Flush(ctx)
	p.client.Close()
	return err
}

// opened giữ đúng cặp do OpenSession chấp nhận, dùng giờ nhận Hello hợp lệ.
// connectionIP là địa chỉ peer của kết nối (connectionIP(ctx)), rỗng khi không
// đọc được; mọi quan sát sau của phiên mang lại giá trị này. Bên gọi phải defer
// closed trước khi đọc mốc hoặc gửi HelloResult.
func (p *StatusPublisher) opened(agentID, sessionID, connectionIP string, observedAt int64) {
	observation := &amv1.AgentPresenceObservation{
		Session:          &amv1.SessionRef{AgentId: agentID, SessionId: sessionID},
		ObservedAtUnixMs: observedAt,
		ConnectionIp:     connectionIP, // Đi cùng cả bản gộp, để bản tin nối bị mất vẫn được bù.
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.publish(amv1.AgentPresenceKind_AGENT_PRESENCE_KIND_CONNECTED, []*amv1.AgentPresenceObservation{observation})
	p.active[sessionID] = observation
}

// observed thay giá trị bằng một bản mới để bản gộp đang gửi vẫn giữ giờ
// lúc được chụp. observedAt lấy từ lúc Recv trả frame hợp lệ của stream.
func (p *StatusPublisher) observed(sessionID string, observedAt int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if previous := p.active[sessionID]; previous != nil && observedAt > previous.GetObservedAtUnixMs() {
		p.active[sessionID] = &amv1.AgentPresenceObservation{
			Session: previous.GetSession(), ObservedAtUnixMs: observedAt,
			ConnectionIp: previous.GetConnectionIp(), // IP của kết nối không đổi trong một phiên.
		}
	}
}

// closed bỏ đúng stream khỏi lần chụp sau và phát ngắt kèm giờ frame cuối.
func (p *StatusPublisher) closed(sessionID string) {
	p.mu.Lock()
	observation := p.active[sessionID]
	delete(p.active, sessionID)
	p.mu.Unlock()
	if observation != nil {
		p.publish(amv1.AgentPresenceKind_AGENT_PRESENCE_KIND_DISCONNECTED, []*amv1.AgentPresenceObservation{observation})
	}
}

// publish xếp loại bản tin và các quan sát vào hàng Kafka hữu hạn. Context
// độc lập với stream để vẫn gửi được khi Agent đã cắt kết nối.
func (p *StatusPublisher) publish(kind amv1.AgentPresenceKind, observations []*amv1.AgentPresenceObservation) {
	event := &amv1.AgentPresence{GatewayInstanceId: p.instanceID, Kind: kind, Observations: observations}
	value, err := proto.Marshal(event)
	if err != nil {
		p.log.Error("mã hoá trạng thái Agent", "kind", kind, "err", err)
		return
	}
	p.client.TryProduce(context.Background(), &kgo.Record{
		Key:   []byte(p.instanceID),
		Value: value,
		// Header loại presence, phiên bản 1 (06.1 Q19): Agent Management
		// tách bản tin này khỏi Status cùng topic. Agent Management đọc được
		// header trước khi Gateway phát chúng, và vẫn coi tin thiếu cả hai
		// header là bản tin kết nối Phase 1.
		Headers: agentpresencecontract.PresenceHeaders(),
	}, func(_ *kgo.Record, err error) {
		if err != nil {
			p.log.Warn("không phát được trạng thái Agent", "kind", kind, "err", err)
		}
	})
}
