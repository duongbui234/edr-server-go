package integration

import (
	"context"
	"crypto/tls"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// TestAgentPresence đi từ Agent giả lập qua Gateway và Redpanda thật tới
// Agent Management. Cùng bản ghi PostgreSQL phục vụ danh sách và chi tiết.
func TestAgentPresence(t *testing.T) {
	ctx := t.Context()
	broker := enrollmentAlertBroker(t)
	kafka, err := kgo.NewClient(kgo.SeedBrokers(broker), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		agentpresencecontract.Topic: {0: kgo.NewOffset().AtStart()}, // Đọc độc lập với consumer của service.
	}))
	require.NoError(t, err)
	t.Cleanup(kafka.Close)

	l := startLabWith(t, labOptions{statusBrokers: []string{broker}})
	token := l.createToken(t, 1)
	id, state := enrolledAgent(t, l, token)
	var machineID string
	require.NoError(t, sharedDB.QueryRowContext(ctx, `SELECT machine_id FROM agent WHERE agent_id = $1`, id.AgentID).Scan(&machineID))
	l.stopAgentManagement()
	cfg := l.managementConfig
	cfg.KafkaBrokers = []string{broker}
	startEnrollmentAlertService(t, cfg) // Chạy service đầy đủ để consumer thật đọc agent.status.

	identity := loadInternalIdentity(t, l.internalIdentities, mtls.APIGateway)
	conn, err := grpc.NewClient(l.managementConfig.GRPCAddr, grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.AgentManagement))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	client := am.NewAgentAdministrationServiceClient(conn)
	actor := &am.AdminActor{UserId: uuid.NewString(), Role: "administrator", AllGroups: true, Ip: "127.0.0.1"}
	// Chi tiết cho đúng Máy có trạng thái mong đợi và ít nhất giờ quan sát
	// minSeen. Bản gộp tiếp theo có thể đã cập nhật giờ trong lúc test đọc.
	waitDetail := func(connection string, minSeen int64) *am.GetMachineResponse {
		t.Helper()
		var detail *am.GetMachineResponse
		require.EventuallyWithT(t, func(c *assert.CollectT) {
			var err error
			detail, err = client.GetMachine(ctx, &am.GetMachineRequest{Actor: actor, MachineId: machineID})
			require.NoError(c, err)
			require.Equal(c, connection, detail.GetMachine().GetConnection())
			if minSeen != 0 {
				require.GreaterOrEqual(c, detail.GetMachine().GetLastSeenAt().AsTime().UnixMilli(), minSeen)
			}
		}, 12*time.Second, 30*time.Millisecond)
		return detail
	}
	itemsFor := func(connection string) []*am.Machine {
		t.Helper()
		list, err := client.ListMachines(ctx, &am.ListMachinesRequest{
			Actor: actor, Q: machineID, Connection: connection, Lifecycle: "active", // Hai bộ lọc phải khớp cùng lúc.
		})
		require.NoError(t, err)
		return list.GetItems()
	}
	// Chỉ đọc các tin của đúng Agent, bỏ bản gộp cũ đang nằm trong hàng.
	readPresence := func(kind am.AgentPresenceKind, newerThan int64) (*am.AgentPresence, *am.AgentPresenceObservation) {
		t.Helper()
		deadline, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		for {
			fetches := kafka.PollRecords(deadline, 1)
			require.NoError(t, fetches.Err())
			for record := range fetches.RecordsAll() {
				event := &am.AgentPresence{}
				require.NoError(t, proto.Unmarshal(record.Value, event))
				require.Equal(t, event.GetGatewayInstanceId(), string(record.Key))
				for _, obs := range event.GetObservations() {
					if event.GetKind() == kind && obs.GetSession().GetAgentId() == id.AgentID && obs.GetObservedAtUnixMs() > newerThan {
						return event, obs
					}
				}
			}
		}
	}

	waiting := waitDetail("awaiting_first_session", 0)
	require.Nil(t, waiting.GetMachine().GetLastSeenAt())
	require.Nil(t, waiting.GetSessionOpenedAt())
	require.Empty(t, itemsFor("online"))
	// Một hàng đợi cũ của Agent, nghỉ khi A mở phiên bằng hàng đợi của tệp
	// trạng thái; phiên C dưới đây mang lại hàng đợi này.
	retiredEpoch := newQueueEpoch()
	_, err = l.asGateway(t, "gateway-cu", id, retiredEpoch).open()
	require.NoError(t, err)
	enqueueKT05(t, state)
	a := openSession(t, l, id, state)
	require.EqualValues(t, 60, a.Hello.GetHeartbeatIntervalSeconds())
	_, initial := readPresence(am.AgentPresenceKind_AGENT_PRESENCE_KIND_CONNECTED, 0)
	online := waitDetail("online", initial.GetObservedAtUnixMs())
	require.NotNil(t, online.GetSessionOpenedAt())
	require.True(t, proto.Equal(online.GetMachine(), requireSinglePresenceMachine(t, itemsFor("online"))))
	flushed, err := a.Flush(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 3, flushed.AckedSeq)
	received := waitDetail("online", initial.GetObservedAtUnixMs()).GetInstallations()[0].GetLastEventReceivedAt()
	require.NotNil(t, received)
	require.NoError(t, a.Heartbeat())
	_, latest := readPresence(am.AgentPresenceKind_AGENT_PRESENCE_KIND_OBSERVATIONS, initial.GetObservedAtUnixMs())
	require.True(t, proto.Equal(initial.GetSession(), latest.GetSession()))
	afterHeartbeat := waitDetail("online", latest.GetObservedAtUnixMs())
	// Heartbeat làm mới quan sát phiên nhưng không nhận thêm lô sự kiện.
	install := afterHeartbeat.GetInstallations()[0]
	require.GreaterOrEqual(t, install.GetLastSeenAt().AsTime().UnixMilli(), latest.GetObservedAtUnixMs())
	require.Equal(t, received, install.GetLastEventReceivedAt())

	a.Close()
	_, closed := readPresence(am.AgentPresenceKind_AGENT_PRESENCE_KIND_DISCONNECTED, 0)
	require.True(t, proto.Equal(initial.GetSession(), closed.GetSession()))
	offline := waitDetail("offline", latest.GetObservedAtUnixMs())
	require.Equal(t, closed.GetObservedAtUnixMs(), offline.GetMachine().GetLastSeenAt().AsTime().UnixMilli())
	require.Equal(t, "active", offline.GetMachine().GetLifecycle())
	require.True(t, proto.Equal(online.GetSessionOpenedAt(), offline.GetSessionOpenedAt()))
	require.True(t, proto.Equal(offline.GetMachine(), requireSinglePresenceMachine(t, itemsFor("offline"))))
	require.Empty(t, itemsFor("online"))

	reused, enrolled, err := agentsim.EnsureEnrolled(ctx, l.simConfig(""), state)
	require.NoError(t, err)
	require.False(t, enrolled)
	require.Equal(t, id.AgentID, reused.AgentID)
	b := openSession(t, l, reused, state)
	require.EqualValues(t, 3, b.Hello.GetReceived()[0].GetAckedSeq())
	owner, next := readPresence(am.AgentPresenceKind_AGENT_PRESENCE_KIND_CONNECTED, closed.GetObservedAtUnixMs())
	require.NotEqual(t, initial.GetSession().GetSessionId(), next.GetSession().GetSessionId())
	require.Equal(t, 1, l.tokenUses(t, token))

	// Tin ngắt của A và tin nhắm đúng B từ Gateway khác đều bị bỏ. Tin
	// quan sát sau cùng làm mốc để biết consumer đã đọc qua hai tin đó.
	observed := time.Now().UnixMilli()
	for _, event := range []*am.AgentPresence{
		{GatewayInstanceId: owner.GetGatewayInstanceId(), Kind: am.AgentPresenceKind_AGENT_PRESENCE_KIND_DISCONNECTED, Observations: []*am.AgentPresenceObservation{initial}},
		{GatewayInstanceId: "gateway-khac", Kind: am.AgentPresenceKind_AGENT_PRESENCE_KIND_DISCONNECTED, Observations: []*am.AgentPresenceObservation{next}},
		{GatewayInstanceId: owner.GetGatewayInstanceId(), Kind: am.AgentPresenceKind_AGENT_PRESENCE_KIND_OBSERVATIONS, Observations: []*am.AgentPresenceObservation{{Session: next.GetSession(), ObservedAtUnixMs: observed}}},
	} {
		value, err := proto.Marshal(event)
		require.NoError(t, err)
		require.NoError(t, kafka.ProduceSync(ctx, &kgo.Record{Topic: agentpresencecontract.Topic, Key: []byte(event.GetGatewayInstanceId()), Value: value}).FirstErr())
	}
	waitDetail("online", observed)
	b.Close()
	_, closedB := readPresence(am.AgentPresenceKind_AGENT_PRESENCE_KIND_DISCONNECTED, closed.GetObservedAtUnixMs())
	offlineB := waitDetail("offline", closedB.GetObservedAtUnixMs())

	// Phiên C có đúng bản cài nhưng mang hàng đợi đã nghỉ. Từ Phase 2 Agent
	// Management đối chiếu epoch trong giao dịch OpenSession và rollback cả
	// phiên C (06.1 "Mở phiên và đối chiếu mốc"); Gateway đóng
	// QUEUE_EPOCH_RETIRED. Không có phiên C nên không có tin kết nối hay ngắt
	// nào của C.
	agentConn, err := grpc.NewClient(l.gatewayAddr, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
		RootCAs: l.caPool, ServerName: "localhost", MinVersion: tls.VersionTLS13,
		Certificates: []tls.Certificate{id.TLSCertificate()}, // Dùng lại chứng chỉ của A và B.
	})))
	require.NoError(t, err)
	t.Cleanup(func() { _ = agentConn.Close() })
	openCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	stream, err := uplink.NewAgentSessionClient(agentConn).Connect(openCtx)
	require.NoError(t, err)
	require.NoError(t, stream.Send(&uplink.AgentFrame{Body: &uplink.AgentFrame_Hello{Hello: &uplink.Hello{
		InstallId: id.InstallID, MachineGuid: l.storedAgent(t, id.AgentID).machineGUID, QueueEpoch: retiredEpoch,
	}}}))
	frame, err := stream.Recv()
	require.NoError(t, err)
	require.Equal(t, uplink.CloseReason_CLOSE_REASON_QUEUE_EPOCH_RETIRED, frame.GetSessionClosed().GetReason())
	// Máy vẫn offline với giờ mở phiên của B: C không được ghi.
	afterC := waitDetail("offline", closedB.GetObservedAtUnixMs())
	require.True(t, proto.Equal(offlineB.GetSessionOpenedAt(), afterC.GetSessionOpenedAt()), "Hello mang hàng đợi đã nghỉ đã ghi phiên C")
	// Mốc giữ nguyên: phiên sau đúng epoch vẫn nhận mốc 3 trong HelloResult.
	require.EqualValues(t, 3, helloTelemetry(t, l, reused, state))
}

// requireSinglePresenceMachine kiểm chỉ có Máy được chọn trong bộ lọc.
func requireSinglePresenceMachine(t *testing.T, items []*am.Machine) *am.Machine {
	t.Helper()
	require.Len(t, items, 1)
	return items[0]
}
