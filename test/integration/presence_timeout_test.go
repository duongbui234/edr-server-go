package integration

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
)

// TestPresenceTimeoutLateObservation đưa bản gộp trễ vào Redpanda rồi đọc
// qua gRPC quản trị mTLS. Quan sát cuối trong lô làm mốc đã xử lý tin trước.
func TestPresenceTimeoutLateObservation(t *testing.T) {
	ctx := t.Context()
	broker := enrollmentAlertBroker(t)
	var clock atomic.Int64
	clock.Store(time.Now().UnixMilli())
	now := func() time.Time { return time.UnixMilli(clock.Load()) }
	l := startLabWith(t, labOptions{statusBrokers: []string{broker}, presenceNow: now})
	kafka := presenceTestKafka(t, broker)

	token := l.createToken(t, 3)
	id, state := enrolledAgent(t, l, token)
	markerID, markerState := enrolledAgent(t, l, token)
	waitingID, _ := enrolledAgent(t, l, token)
	var machineID, markerMachineID, waitingMachineID string
	require.NoError(t, sharedDB.QueryRowContext(ctx, `SELECT machine_id FROM agent WHERE agent_id = $1`, id.AgentID).Scan(&machineID))
	require.NoError(t, sharedDB.QueryRowContext(ctx, `SELECT machine_id FROM agent WHERE agent_id = $1`, markerID.AgentID).Scan(&markerMachineID))
	require.NoError(t, sharedDB.QueryRowContext(ctx, `SELECT machine_id FROM agent WHERE agent_id = $1`, waitingID.AgentID).Scan(&waitingMachineID))
	client, actor := pendingAdmin(t, l)

	detail := func(id string) *am.Machine {
		t.Helper()
		result, err := client.GetMachine(ctx, &am.GetMachineRequest{Actor: actor, MachineId: id})
		require.NoError(t, err)
		return result.GetMachine()
	}

	require.Equal(t, "awaiting_first_session", detail(machineID).GetConnection())
	openSession(t, l, id, state)
	owner, initial := readPresenceConnected(t, kafka, id.AgentID)
	openSession(t, l, markerID, markerState)
	_, marker := readPresenceConnected(t, kafka, markerID.AgentID)
	base := time.UnixMilli(initial.GetObservedAtUnixMs())
	l.crashGateway()
	consumer, err := agentmanagement.NewStatusConsumer([]string{broker}, agentpresencecontract.Topic)
	require.NoError(t, err)
	workerCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		agentmanagement.RunStatusConsumer(workerCtx, sharedDB, consumer, now, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler))
	}()
	t.Cleanup(func() { cancel(); <-done; consumer.Close() })

	send := func(kind am.AgentPresenceKind, pair *am.SessionRef, observed time.Time) {
		t.Helper()
		publishTestPresence(t, kafka, owner, kind, pair, observed)
	}

	barrier := func() {
		t.Helper()
		// Cùng partition như tin cần kiểm. Dùng giờ riêng tăng dần để
		// xác nhận consumer đã xử lý hết các tin gửi trước trong ca này.
		stamp := now()
		send(am.AgentPresenceKind_AGENT_PRESENCE_KIND_OBSERVATIONS, marker.GetSession(), stamp)
		require.Eventually(t, func() bool {
			result, err := client.GetMachine(ctx, &am.GetMachineRequest{Actor: actor, MachineId: markerMachineID})
			return err == nil && result.GetMachine().GetLastSeenAt().AsTime().Equal(stamp)
		}, 10*time.Second, 20*time.Millisecond)
		clock.Add(1)
	}
	seen := func(at time.Time) {
		t.Helper()
		require.Equal(t, at.UnixMilli(), detail(machineID).GetLastSeenAt().AsTime().UnixMilli())
	}
	check := func(at time.Time, connection, lifecycle string) {
		t.Helper()
		clock.Store(at.UnixMilli())
		machine := detail(machineID)
		require.Equal(t, connection, machine.GetConnection())
		require.Equal(t, lifecycle, machine.GetLifecycle())
		items, err := client.ListMachines(ctx, &am.ListMachinesRequest{Actor: actor, Q: machineID, Connection: connection, Lifecycle: lifecycle})
		require.NoError(t, err)
		require.True(t, proto.Equal(machine, requireSinglePresenceMachine(t, items.GetItems())))
		if lifecycle == "lost" {
			active, err := client.ListMachines(ctx, &am.ListMachinesRequest{Actor: actor, Q: machineID, Lifecycle: "active"})
			require.NoError(t, err)
			require.Empty(t, active.GetItems())
		}
	}
	check(base.Add(180*time.Second-time.Millisecond), "online", "active")
	check(base.Add(180*time.Second), "offline", "active")
	require.Equal(t, "awaiting_first_session", detail(waitingMachineID).GetConnection())

	// Bằng 180 giây tuổi thì không thay được lần thấy đầu dù mới hơn.
	clock.Store(base.Add(190 * time.Second).UnixMilli())
	send(am.AgentPresenceKind_AGENT_PRESENCE_KIND_OBSERVATIONS, initial.GetSession(), base.Add(10*time.Second))
	barrier()
	seen(base)

	// Chỉ bản gộp mới có thể khôi phục phiên đã quá hạn.
	late := base.Add(170 * time.Second)
	send(am.AgentPresenceKind_AGENT_PRESENCE_KIND_CONNECTED, initial.GetSession(), late)
	barrier()
	seen(base)

	send(am.AgentPresenceKind_AGENT_PRESENCE_KIND_OBSERVATIONS, initial.GetSession(), late)
	barrier()
	seen(late)
	check(now(), "online", "active")
	send(am.AgentPresenceKind_AGENT_PRESENCE_KIND_OBSERVATIONS, initial.GetSession(), late)
	send(am.AgentPresenceKind_AGENT_PRESENCE_KIND_OBSERVATIONS, initial.GetSession(), late.Add(-time.Millisecond))
	// Giờ tương lai quá dung sai lệch đồng hồ 5 giây (maxObservationSkew) bị
	// bỏ; giờ tương lai trong dung sai sẽ được kẹp về now và dời lần thấy.
	send(am.AgentPresenceKind_AGENT_PRESENCE_KIND_OBSERVATIONS, initial.GetSession(), now().Add(6*time.Second))
	barrier()
	seen(late)

	// Mốc mất liên lạc được đếm từ lúc offline, kể cả khi không ai đọc đúng hôm đó.
	lostAt := late.Add(180*time.Second + 30*24*time.Hour)
	check(lostAt, "offline", "active")
	check(lostAt.Add(time.Millisecond), "offline", "lost")
	require.Equal(t, "awaiting_first_session", detail(waitingMachineID).GetConnection())

	// Ngắt đúng cặp có thể mang giờ thấy mới, nhưng không dời mốc offline
	// đã tính do im lặng. Các quan sát sau đó không được mở lại cặp đã đóng.
	closedSeen := now().Add(-time.Second)
	send(am.AgentPresenceKind_AGENT_PRESENCE_KIND_DISCONNECTED, initial.GetSession(), closedSeen)
	barrier()
	seen(closedSeen)
	check(now(), "offline", "lost")
	send(am.AgentPresenceKind_AGENT_PRESENCE_KIND_OBSERVATIONS, initial.GetSession(), now())
	barrier()
	seen(closedSeen)
	check(now(), "offline", "lost")
}

// TestPresenceConfiguredLostReconnect dùng Run với ngưỡng riêng. Gateway
// mở lại qua mTLS, rồi các quan sát trễ của cặp đã thay hoặc thu hồi bị bỏ.
func TestPresenceConfiguredLostReconnect(t *testing.T) {
	broker := enrollmentAlertBroker(t)
	kafka := presenceTestKafka(t, broker)
	l := startLabWith(t, labOptions{statusBrokers: []string{broker}})
	token := l.createToken(t, 2)
	id, state := enrolledAgent(t, l, token)
	markerID, markerState := enrolledAgent(t, l, token)
	var machineID, markerMachineID string
	require.NoError(t, sharedDB.QueryRowContext(t.Context(), `SELECT machine_id FROM agent WHERE agent_id = $1`, id.AgentID).Scan(&machineID))
	require.NoError(t, sharedDB.QueryRowContext(t.Context(), `SELECT machine_id FROM agent WHERE agent_id = $1`, markerID.AgentID).Scan(&markerMachineID))
	l.stopAgentManagement()
	cfg := l.managementConfig
	cfg.KafkaBrokers = []string{broker}
	cfg.LostAfter = time.Millisecond
	startEnrollmentAlertService(t, cfg)
	client, actor := pendingAdmin(t, l)
	read := func(machineID string) *am.Machine {
		out, _ := client.GetMachine(t.Context(), &am.GetMachineRequest{Actor: actor, MachineId: machineID})
		return out.GetMachine()
	}
	wait := func(connection, lifecycle string) {
		t.Helper()
		require.Eventually(t, func() bool {
			machine := read(machineID)
			return machine.GetConnection() == connection && machine.GetLifecycle() == lifecycle
		}, 10*time.Second, 20*time.Millisecond)
	}
	wait("awaiting_first_session", "active")
	openSession(t, l, markerID, markerState)
	owner, marker := readPresenceConnected(t, kafka, markerID.AgentID)

	a := openSession(t, l, id, state)
	_, first := readPresenceConnected(t, kafka, id.AgentID)
	a.Close()
	wait("offline", "lost")

	openSession(t, l, id, state)
	_, replaced := readPresenceConnected(t, kafka, id.AgentID)
	wait("online", "active")
	require.NotEqual(t, first.GetSession().GetSessionId(), replaced.GetSession().GetSessionId())
	openSession(t, l, id, state)
	_, current := readPresenceConnected(t, kafka, id.AgentID)
	require.NotEqual(t, replaced.GetSession().GetSessionId(), current.GetSession().GetSessionId())
	currentSeen := time.UnixMilli(current.GetObservedAtUnixMs())
	observations := am.AgentPresenceKind_AGENT_PRESENCE_KIND_OBSERVATIONS
	// Gửi dấu mốc mới hơn sau mỗi tin cần kiểm để chờ đúng consumer.
	barrier := func(stamp time.Time) {
		t.Helper()
		publishTestPresence(t, kafka, owner, observations, marker.GetSession(), stamp)
		require.Eventually(t, func() bool {
			return read(markerMachineID).GetLastSeenAt().AsTime().Equal(stamp)
		}, 10*time.Second, 20*time.Millisecond)
	}
	stamp := currentSeen.Add(time.Millisecond)
	require.Eventually(t, func() bool { return !time.Now().Before(stamp) }, time.Second, time.Millisecond)
	publishTestPresence(t, kafka, owner, observations, replaced.GetSession(), stamp)
	publishTestPresence(t, kafka, "gateway-khac", observations, current.GetSession(), stamp)
	barrier(stamp)
	require.Equal(t, "online", read(machineID).GetConnection())
	require.Equal(t, currentSeen.UnixMilli(), read(machineID).GetLastSeenAt().AsTime().UnixMilli())

	l.revoke(t, id.AgentID)
	afterRevoke := time.Now().Truncate(time.Millisecond)
	require.Greater(t, afterRevoke.UnixMilli(), stamp.UnixMilli())
	publishTestPresence(t, kafka, owner, observations, current.GetSession(), afterRevoke)
	barrier(afterRevoke)
	require.Equal(t, "offline", read(machineID).GetConnection())
	require.Equal(t, currentSeen.UnixMilli(), read(machineID).GetLastSeenAt().AsTime().UnixMilli())
}

// presenceTestKafka mở luồng đọc riêng để lấy cặp do Gateway đã phát. Offset
// của consumer Agent Management không bị dịch chuyển khi bài thử đọc.
func presenceTestKafka(t *testing.T, broker string) *kgo.Client {
	t.Helper()
	kafka, err := kgo.NewClient(kgo.SeedBrokers(broker), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		agentpresencecontract.Topic: {0: kgo.NewOffset().AtStart()},
	}))
	require.NoError(t, err)
	t.Cleanup(kafka.Close)
	return kafka
}

// readPresenceConnected đọc đến tin nối của Agent được chỉ định và trả cặp
// cùng ID Gateway lấy từ bản tin thật. Quá hạn hoặc tin sai làm test dừng.
func readPresenceConnected(t *testing.T, kafka *kgo.Client, agentID string) (string, *am.AgentPresenceObservation) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	for {
		fetches := kafka.PollRecords(ctx, 1)
		require.NoError(t, fetches.Err())
		for record := range fetches.RecordsAll() {
			event := &am.AgentPresence{}
			require.NoError(t, proto.Unmarshal(record.Value, event))
			if event.GetKind() == am.AgentPresenceKind_AGENT_PRESENCE_KIND_CONNECTED {
				obs := event.GetObservations()[0]
				if obs.GetSession().GetAgentId() == agentID {
					require.Equal(t, event.GetGatewayInstanceId(), string(record.Key))
					return event.GetGatewayInstanceId(), obs
				}
			}
		}
	}
}

// publishTestPresence đưa quan sát mô phỏng độ trễ hoặc phát lại vào topic
// thật. Agent Management vẫn phải xác minh cặp, nguồn và thời điểm.
func publishTestPresence(t *testing.T, kafka *kgo.Client, gateway string, kind am.AgentPresenceKind, pair *am.SessionRef, observed time.Time) {
	t.Helper()
	event := &am.AgentPresence{GatewayInstanceId: gateway, Kind: kind, Observations: []*am.AgentPresenceObservation{
		{Session: pair, ObservedAtUnixMs: observed.UnixMilli()},
	}}
	value, err := proto.Marshal(event)
	require.NoError(t, err)
	require.NoError(t, kafka.ProduceSync(t.Context(), &kgo.Record{Topic: agentpresencecontract.Topic, Key: []byte(gateway), Value: value}).FirstErr())
}
