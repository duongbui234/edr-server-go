package integration

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
)

// TestConnectionIPComesFromGatewayConnection đi từ Agent giả lập qua Gateway
// và Redpanda thật tới Agent Management: IP kết nối trên chi tiết Máy là địa
// chỉ peer mà Gateway thấy (06.1 "IP kết nối của Máy"). Phần sau tự phát bản
// tin agent.status để kiểm bản tin của Gateway cũ, bản tin lạc phiên và giá
// trị hỏng đều không làm mất hay đổi IP.
func TestConnectionIPComesFromGatewayConnection(t *testing.T) {
	ctx := t.Context()
	broker := enrollmentAlertBroker(t)
	kafka, err := kgo.NewClient(kgo.SeedBrokers(broker), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		agentpresencecontract.Topic: {0: kgo.NewOffset().AtStart()},
	}))
	require.NoError(t, err)
	t.Cleanup(kafka.Close)

	l := startLabWith(t, labOptions{statusBrokers: []string{broker}})
	id, state := enrolledAgent(t, l, l.createToken(t, 1))
	machineID := machineOf(t, id.AgentID)
	l.stopAgentManagement()
	cfg := l.managementConfig
	cfg.KafkaBrokers = []string{broker}
	startEnrollmentAlertService(t, cfg) // Chạy service đầy đủ để consumer thật đọc agent.status.
	client, actor := pendingAdmin(t, l)

	machine := func() *am.GetMachineResponse {
		t.Helper()
		out, err := client.GetMachine(ctx, &am.GetMachineRequest{Actor: actor, MachineId: machineID})
		require.NoError(t, err)
		return out
	}
	// Service vừa khởi động chưa chắc đã mở cổng.
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		out, err := client.GetMachine(ctx, &am.GetMachineRequest{Actor: actor, MachineId: machineID})
		require.NoError(c, err)
		require.Empty(c, out.GetConnectionIp(), "chưa nối lần nào thì chưa biết IP")
	}, 12*time.Second, 50*time.Millisecond)

	openSession(t, l, id, state)
	// Bản tin nối trên agent.status phải mang IP của kết nối.
	var connected *am.AgentPresence
	readCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for connected == nil {
		batch := kafka.PollFetches(readCtx)
		require.NoError(t, batch.Err())
		for _, record := range batch.Records() {
			event := &am.AgentPresence{}
			require.NoError(t, proto.Unmarshal(record.Value, event))
			if event.GetKind() == am.AgentPresenceKind_AGENT_PRESENCE_KIND_CONNECTED &&
				event.GetObservations()[0].GetSession().GetAgentId() == id.AgentID {
				connected = event
			}
		}
	}
	require.Equal(t, "127.0.0.1", connected.GetObservations()[0].GetConnectionIp())
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		require.Equal(c, "127.0.0.1", machine().GetConnectionIp())
	}, 12*time.Second, 30*time.Millisecond)

	// Đường đọc theo lô cho chi tiết cảnh báo: chỉ bản cài có IP và trong phạm vi.
	ips := func(who *am.AdminActor, agentIDs ...string) map[string]string {
		t.Helper()
		out, err := client.GetConnectionIps(ctx, &am.GetConnectionIpsRequest{Actor: who, AgentIds: agentIDs})
		require.NoError(t, err)
		found := map[string]string{}
		for _, item := range out.GetItems() {
			found[item.GetAgentId()] = item.GetIp()
		}
		return found
	}
	require.Equal(t, map[string]string{id.AgentID: "127.0.0.1"}, ips(actor, id.AgentID, uuid.NewString()))
	require.Empty(t, ips(actor))
	outsider := &am.AdminActor{UserId: uuid.NewString(), Role: "soc_analyst", GroupIds: []string{uuid.NewString()}, Ip: "127.0.0.1"}
	require.Empty(t, ips(outsider, id.AgentID), "người ngoài nhóm không được biết IP")
	for _, bad := range [][]string{{"khong-phai-uuid"}, make([]string, 1001)} {
		_, err := client.GetConnectionIps(ctx, &am.GetConnectionIpsRequest{Actor: actor, AgentIds: bad})
		require.Equal(t, codes.InvalidArgument, status.Code(err))
	}

	// Từ đây chỉ test phát agent.status. Lab cho Gateway phát bản gộp mỗi 100 ms
	// kèm 127.0.0.1; để nó chạy tiếp thì IP test vừa đặt bị ghi đè trước khi
	// đọc, và các bước "giữ IP cũ" bên dưới có thể đạt dù server xử lý sai.
	l.stopStatusPublisher()

	// publish phát một bản gộp như Gateway của phiên đang mở, cho phiên
	// sessionID với IP ip, rồi trả giờ quan sát đã ghi trong tin.
	gatewayID := connected.GetGatewayInstanceId()
	current := connected.GetObservations()[0].GetSession()
	publish := func(sessionID, ip string) int64 {
		t.Helper()
		observed := time.Now().UnixMilli()
		value, err := proto.Marshal(&am.AgentPresence{
			GatewayInstanceId: gatewayID,
			Kind:              am.AgentPresenceKind_AGENT_PRESENCE_KIND_OBSERVATIONS,
			Observations: []*am.AgentPresenceObservation{{
				Session:          &am.SessionRef{AgentId: id.AgentID, SessionId: sessionID},
				ObservedAtUnixMs: observed,
				ConnectionIp:     ip,
			}},
		})
		require.NoError(t, err)
		require.NoError(t, kafka.ProduceSync(ctx, &kgo.Record{
			Topic: agentpresencecontract.Topic, Key: []byte(gatewayID), Value: value,
			Headers: agentpresencecontract.PresenceHeaders(),
		}).FirstErr())
		return observed
	}
	// applied chờ tới khi Agent Management áp xong tin có giờ observed. Mọi tin
	// cùng key nên vào cùng partition: tin phát trước đó cũng đã được xử lý.
	applied := func(observed int64) {
		t.Helper()
		require.EventuallyWithT(t, func(c *assert.CollectT) {
			require.GreaterOrEqual(c, machine().GetMachine().GetLastSeenAt().AsTime().UnixMilli(), observed)
		}, 12*time.Second, 30*time.Millisecond)
	}

	applied(publish(current.GetSessionId(), "")) // Gateway bản cũ không có trường này.
	require.Equal(t, "127.0.0.1", machine().GetConnectionIp())
	publish(uuid.NewString(), "203.0.113.9") // Phiên lạ, ví dụ tin của phiên đã bị thay.
	applied(publish(current.GetSessionId(), "khong-phai-ip"))
	require.Equal(t, "127.0.0.1", machine().GetConnectionIp())
	applied(publish(current.GetSessionId(), "2001:db8::7"))
	require.Equal(t, "2001:db8::7", machine().GetConnectionIp())
}
