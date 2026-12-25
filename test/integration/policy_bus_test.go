package integration

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
)

// Đường policy qua đủ thành phần thật (LLD 9.3 mục 19): Agent Management với PostgreSQL, thông báo trên Redpanda,
// Agent Gateway. Bài thử chỉ đóng vai Agent. Hai bài chạy tuần tự như các bài khác dựng broker riêng: hàm dựng
// Gateway chỉ chờ danh sách thu hồi 8 giây, chạy chen với nhiều bài nặng thì không kịp.

// policyBus chạy vòng báo policy của Agent Management trên broker.
func policyBus(t *testing.T, broker string) (notices *agentmanagement.PolicyNotices, stop func()) {
	t.Helper()
	producer, err := kgo.NewClient(kgo.SeedBrokers(broker))
	require.NoError(t, err)
	t.Cleanup(producer.Close)
	notices = agentmanagement.NewPolicyNotices(sharedDB, producer, time.Now, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return notices, runUntilStopped(t, notices.Run)
}

// TestPolicyChangeReachesAgentThroughBus đi qua bốn chặng của một Agent: nhận ngay nhờ thông báo; báo cáo của lần
// gửi cũ bị bỏ; tắt qua hai lần đổi thì nối lại nhận thẳng bản mới nhất; mất thông báo thì đối chiếu bù.
func TestPolicyChangeReachesAgentThroughBus(t *testing.T) {
	broker := enrollmentAlertBroker(t)
	l := startPolicyLab(t)
	a := l.newPolicyAgent(t)
	groups := []uuid.UUID{uuid.MustParse(a.group)}
	notices, _ := policyBus(t, broker)
	opts := l.gatewayOptions
	opts.InstanceID = "policy-bus"
	// Nhịp đối chiếu dài hơn bài thử, nên chỉ thông báo đánh thức được phiên.
	gateway := replacementGateway(t, l.lab, opts, broker, time.Hour)
	agent := a.dialRaw(t, gateway, using(""))
	require.Empty(t, agent.ping(t))

	// Gateway đọc từ cuối topic, nên báo lại tới khi nó đã vào đọc.
	setPolicy(t, a.group, "bản 1")
	var update *uplink.PolicyUpdate
	require.Eventually(t, func() bool {
		notices.Changed(groups, nil)
		for _, frame := range agent.ping(t) {
			update = frame.GetPolicyUpdate()
		}
		return update != nil
	}, 12*time.Second, 200*time.Millisecond)
	require.Equal(t, "bản 1", string(update.GetSections()[0].GetContent()))
	// Các thông báo thừa ở trên còn có thể tới; mỗi cái cho thêm một PolicyUpdate cùng nội dung. Trả lời tới khi
	// yên, như Agent thật luôn trả lời từng cái.
	settle := func(content string) uint32 {
		t.Helper()
		require.Eventually(t, func() bool {
			for _, frame := range agent.ping(t) {
				update = frame.GetPolicyUpdate()
			}
			agent.answer(t, update.GetUpdateSeq(), using(content))
			return a.view(t).GetState() == "applied"
		}, 10*time.Second, 50*time.Millisecond)
		return update.GetUpdateSeq()
	}
	first := settle("bản 1")

	setPolicy(t, a.group, "bản 2")
	notices.Changed(nil, []uuid.UUID{uuid.MustParse(a.id.AgentID)}) // Báo theo Agent, như khi vừa chuyển nhóm.
	for update.GetUpdateSeq() <= first || string(update.GetSections()[0].GetContent()) != "bản 2" {
		update = agent.next(t).GetPolicyUpdate()
	}
	// Báo cáo tới muộn của lần gửi trước nói Agent đang dùng bản 1, rồi nói bản 2: cả hai đều bị bỏ.
	agent.answer(t, first, using("bản 1"))
	agent.answer(t, first, using("bản 2"))
	require.Empty(t, agent.ping(t))
	require.Equal(t, "pending", a.view(t).GetState())
	second := settle("bản 2")
	require.Greater(t, second, first)

	// Agent tắt qua hai lần đổi.
	require.NoError(t, agent.stream.CloseSend())
	setPolicy(t, a.group, "bản 3")
	notices.Changed(groups, nil)
	setPolicy(t, a.group, "bản 4")
	notices.Changed(groups, nil)
	agent = a.dialRaw(t, gateway, using("bản 2"))
	update = agent.next(t).GetPolicyUpdate()
	require.Equal(t, "bản 4", string(update.GetSections()[0].GetContent()), "không nhận bản giữa")
	settle("bản 4")

	// Không thông báo nào được phát: Gateway có nhịp đối chiếu ngắn tự tìm ra.
	opts.InstanceID = "policy-reconcile"
	agent = a.dialRaw(t, replacementGateway(t, l.lab, opts, broker, 100*time.Millisecond), using("bản 4"))
	require.Empty(t, agent.ping(t))
	setPolicy(t, a.group, "bản 5")
	update = agent.next(t).GetPolicyUpdate()
	require.Equal(t, "bản 5", string(update.GetSections()[0].GetContent()))
	settle("bản 5")
}

// TestPolicyNoticesGoOnlyToOnlineAgentsAndStopWithService: người lưu không phải chờ dù có 1.000 Agent online; chỉ
// Agent online được báo; dịch vụ tắt giữa lúc đang phát thì thoát ngay, và Agent chưa được báo vẫn thấy ở lần đối
// chiếu (ticket 16).
func TestPolicyNoticesGoOnlyToOnlineAgentsAndStopWithService(t *testing.T) {
	broker := enrollmentAlertBroker(t)
	l := startPolicyLab(t)
	ids, group := l.scanAgents(t, 1000)
	setPolicy(t, group, "bản 1")
	online, offline := ids[:990], ids[990:]
	seatAgents(t, online, time.Hour, 0)
	seatAgents(t, offline, time.Hour, 10*time.Minute) // Im lặng quá 180 giây.
	moved, _ := l.scanAgents(t, 1)
	seatAgents(t, moved, time.Hour, 0)
	execOwner(t, `INSERT INTO agent_policy (agent_id, section, supported, reported_at)
		SELECT unnest($1::uuid[]), 'scan_schedule', true, statement_timestamp()`, ids)

	notices, stop := policyBus(t, broker)
	reader, err := kgo.NewClient(kgo.SeedBrokers(broker), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		agentpresencecontract.DownlinkTopic: {0: kgo.NewOffset().AtStart()}, // Chỉ quan sát, không vào consumer group.
	}))
	require.NoError(t, err)
	t.Cleanup(reader.Close)
	told := map[string]bool{}
	read := func(until func() bool) {
		t.Helper()
		for deadline := time.Now().Add(15 * time.Second); !until(); {
			require.True(t, time.Now().Before(deadline), "chờ thông báo quá lâu, đã có %d", len(told))
			for record := range reader.PollFetches(t.Context()).RecordsAll() {
				notice := &am.AgentDownlink{}
				require.NoError(t, proto.Unmarshal(record.Value, notice))
				require.Equal(t, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_POLICY_CHANGED, notice.GetKind())
				require.Equal(t, string(record.Key), notice.GetAgentId())
				told[notice.GetAgentId()] = true
			}
		}
	}

	start := time.Now()
	notices.Changed([]uuid.UUID{uuid.MustParse(group)}, []uuid.UUID{uuid.MustParse(moved[0])})
	require.Less(t, time.Since(start), 100*time.Millisecond, "không chờ kho hay bus")
	read(func() bool { return len(told) >= 20 })
	require.Contains(t, told, moved[0], "Agent vừa chuyển nhóm được báo trước")
	start = time.Now()
	stop()
	require.Less(t, time.Since(start), time.Second, "không giữ quá trình tắt")
	require.Less(t, len(told), len(online))
	for _, id := range offline {
		require.NotContains(t, told, id)
	}

	// Agent chưa được báo: lần đối chiếu của Gateway thấy ngay.
	missed := online[len(online)-1]
	for _, id := range online {
		if !told[id] {
			missed = id
		}
	}
	var sessionID string
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `SELECT session_id FROM agent_session WHERE agent_id = $1`, missed).Scan(&sessionID))
	checks, err := am.NewAgentManagementServiceClient(l.agentManagement).CheckSessions(t.Context(), &am.CheckSessionsRequest{
		GatewayInstanceId: seatInstance, Sessions: []*am.SessionRef{{AgentId: missed, SessionId: sessionID}},
	})
	require.NoError(t, err)
	require.True(t, checks.GetChecks()[0].GetPolicyWaiting())
}
