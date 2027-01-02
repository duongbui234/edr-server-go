package integration

import (
	"context"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
)

// TestStatusConsumerAppliesStatus đi qua seam agent.status (Redpanda thật →
// consumer của Agent Management → PostgreSQL → API quản trị mTLS), 06.1
// "Phân loại trên bus" (Q19) và "Tên Máy cũ và mới" (Q41):
//   - Status mới đổi tên Máy (bỏ khoảng trắng hai đầu); Status thiếu tên giữ
//     tên cũ; tên rỗng lưu rỗng ("Chưa biết").
//   - Lô đã giữ chỗ trước khi đổi tên vẫn mang tên cũ khi gửi lại.
//   - Status trùng số hoặc cũ hơn, của hàng đợi đã nghỉ, của bản cài không
//     còn hiện hành đều bị bỏ.
//   - Tin lỗi header, protobuf hay key bị đếm theo mã lỗi và bỏ qua, không
//     chặn partition.
//   - Tin kết nối Phase 1 (không header) và tin có header presence/1 vẫn áp
//     dụng; Status không làm phiên đã đóng thành online.
//
// Mốc "đã xử lý" là một Agent đánh dấu riêng: tin của nó đi sau các tin cần
// kiểm trên cùng partition, nên khi tên của nó đổi thì các tin trước đã xong.
func TestStatusConsumerAppliesStatus(t *testing.T) {
	ctx := t.Context()
	broker := enrollmentAlertBroker(t)
	l := startLabWith(t, labOptions{statusBrokers: []string{broker}})
	kafka := presenceTestKafka(t, broker)
	client, actor := pendingAdmin(t, l)
	token := l.createToken(t, 2)
	id, _ := enrolledAgent(t, l, token)
	markerID, _ := enrolledAgent(t, l, token)
	machineOf := func(agentID string) string {
		var machineID string
		require.NoError(t, sharedDB.QueryRowContext(ctx, `SELECT machine_id FROM agent WHERE agent_id = $1`, agentID).Scan(&machineID))
		return machineID
	}
	machineID, markerMachineID := machineOf(id.AgentID), machineOf(markerID.AgentID)
	detail := func(machineID string) *am.Machine {
		t.Helper()
		got, err := client.GetMachine(ctx, &am.GetMachineRequest{Actor: actor, MachineId: machineID})
		require.NoError(t, err)
		return got.GetMachine()
	}

	// Gateway giả gọi thẳng Agent Management: mở phiên với hàng đợi E1, giữ
	// chỗ lô telemetry số 1 khi Máy còn tên lúc đăng ký.
	epoch1 := newQueueEpoch()
	g := l.asGateway(t, "gateway-status", id, epoch1)
	_, err := g.open()
	require.NoError(t, err)
	prints := fingerprints("status", 1, 1)
	reserved, err := g.reserve(uplink.Stream_STREAM_TELEMETRY, 1, prints)
	require.NoError(t, err)
	require.Equal(t, "KT-05", reserved.GetReservation().GetRuns()[0].GetHostname())
	marker := l.asGateway(t, "gateway-moc", markerID, newQueueEpoch())
	_, err = marker.open()
	require.NoError(t, err)

	invalid := agentmanagement.NewStatusRecordErrors()
	consumer, err := agentmanagement.NewStatusConsumer([]string{broker}, agentpresencecontract.Topic)
	require.NoError(t, err)
	workerCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		agentmanagement.RunStatusConsumer(workerCtx, sharedDB, consumer, time.Now, nil, nil, invalid, nil, nil, slog.New(slog.DiscardHandler))
	}()
	t.Cleanup(func() { cancel(); <-done; consumer.Close() })

	// status dựng Status của phiên g với số seq; hostname nil là vắng hẳn.
	status := func(g *gatewayCaller, seq int64, hostname *string) *am.AgentStatus {
		return &am.AgentStatus{
			GatewayInstanceId: g.instance, Session: g.session, InstallId: g.id.InstallID, QueueEpoch: g.epoch,
			RecordSeq: seq, ReceivedAtUnixMs: time.Now().UnixMilli(),
			Status: &uplink.StatusV1{Hostname: hostname, Queue: &uplink.StatusQueueV1{PendingRecords: 1}},
		}
	}
	markerSeq := int64(0)
	barrier := func() {
		t.Helper()
		markerSeq++
		name := fmt.Sprintf("MOC-%d", markerSeq)
		publishAgentStatus(t, kafka, markerID.AgentID, agentpresencecontract.StatusHeaders(), status(marker, markerSeq, proto.String(name)))
		require.Eventually(t, func() bool { return detail(markerMachineID).GetHostname() == name }, 10*time.Second, 20*time.Millisecond)
	}
	send := func(s *am.AgentStatus) {
		t.Helper()
		publishAgentStatus(t, kafka, s.GetSession().GetAgentId(), agentpresencecontract.StatusHeaders(), s)
	}

	// Đổi tên: bỏ khoảng trắng hai đầu.
	send(status(g, 1, proto.String("  MAY-01  ")))
	barrier()
	require.Equal(t, "MAY-01", detail(machineID).GetHostname())

	// Gửi lại lô đã giữ chỗ trước khi đổi tên: vẫn mang tên cũ.
	again, err := g.reserve(uplink.Stream_STREAM_TELEMETRY, 1, prints)
	require.NoError(t, err)
	require.Equal(t, "KT-05", again.GetReservation().GetRuns()[0].GetHostname())
	_, err = g.commit(uplink.Stream_STREAM_TELEMETRY, 1, prints)
	require.NoError(t, err)

	// Trùng số, số cũ hơn và Status thiếu tên không đổi tên đã lưu.
	send(status(g, 1, proto.String("TRUNG-SO")))
	send(status(g, 2, nil))
	send(status(g, 1, proto.String("SO-CU")))
	other := status(g, 3, proto.String("BAN-CAI-KHAC"))
	other.InstallId = uuid.NewString() // Bản cài không phải bản hiện hành của Agent.
	send(other)
	barrier()
	require.Equal(t, "MAY-01", detail(machineID).GetHostname())

	// Tin lỗi: thiếu một header, sai phiên bản, loại lạ, header lặp,
	// protobuf hỏng, key khác agent_id. Mỗi tin mang tên mới và số mới, nên
	// áp nhầm thì tên đổi.
	bad := status(g, 10, proto.String("TIN-LOI"))
	header := func(key, value string) kgo.RecordHeader { return kgo.RecordHeader{Key: key, Value: []byte(value)} }
	typeStatus := header(agentpresencecontract.HeaderType, agentpresencecontract.TypeStatus)
	version1 := header(agentpresencecontract.HeaderVersion, agentpresencecontract.Version1)
	publishAgentStatus(t, kafka, id.AgentID, []kgo.RecordHeader{typeStatus}, bad)
	publishAgentStatus(t, kafka, id.AgentID, []kgo.RecordHeader{typeStatus, header(agentpresencecontract.HeaderVersion, "2")}, bad)
	publishAgentStatus(t, kafka, id.AgentID, []kgo.RecordHeader{header(agentpresencecontract.HeaderType, "command"), version1}, bad)
	publishAgentStatus(t, kafka, id.AgentID, []kgo.RecordHeader{typeStatus, typeStatus, version1}, bad)
	publishRaw(t, kafka, id.AgentID, agentpresencecontract.StatusHeaders(), []byte{0xff, 0xff, 0xff})
	publishAgentStatus(t, kafka, markerID.AgentID, agentpresencecontract.StatusHeaders(), bad)
	barrier()
	require.Equal(t, "MAY-01", detail(machineID).GetHostname())
	for _, code := range []string{
		agentpresencecontract.ErrorMissingHeader, agentpresencecontract.ErrorUnsupportedVersion,
		agentpresencecontract.ErrorUnknownType, agentpresencecontract.ErrorDuplicateHeader,
		agentpresencecontract.ErrorInvalidPayload, agentpresencecontract.ErrorInvalidKey,
	} {
		require.InDelta(t, 1, counterValue(t, invalid, code), 0, "bộ đếm %s", code)
	}

	// Tin kết nối có header và tin Phase 1 không header đều áp dụng; Status
	// sau khi phiên đóng chỉ đổi tên, không làm phiên online lại.
	presence := func(headers []kgo.RecordHeader, kind am.AgentPresenceKind, observed time.Time) {
		t.Helper()
		event := &am.AgentPresence{GatewayInstanceId: g.instance, Kind: kind, Observations: []*am.AgentPresenceObservation{
			{Session: g.session, ObservedAtUnixMs: observed.UnixMilli()},
		}}
		value, err := proto.Marshal(event)
		require.NoError(t, err)
		publishRaw(t, kafka, g.instance, headers, value)
	}
	seen := time.Now()
	presence(agentpresencecontract.PresenceHeaders(), am.AgentPresenceKind_AGENT_PRESENCE_KIND_OBSERVATIONS, seen)
	barrier()
	require.Equal(t, "online", detail(machineID).GetConnection())
	require.Equal(t, seen.UnixMilli(), detail(machineID).GetLastSeenAt().AsTime().UnixMilli())
	presence(nil, am.AgentPresenceKind_AGENT_PRESENCE_KIND_DISCONNECTED, seen.Add(time.Millisecond))
	send(status(g, 11, proto.String("SAU-NGAT")))
	presence(nil, am.AgentPresenceKind_AGENT_PRESENCE_KIND_OBSERVATIONS, seen.Add(2*time.Millisecond))
	barrier()
	closed := detail(machineID)
	require.Equal(t, "offline", closed.GetConnection())
	require.Equal(t, "SAU-NGAT", closed.GetHostname())

	// Hàng đợi E2 thay E1: Status của E1 bị bỏ dù số lớn hơn, Status số 1
	// của E2 được áp. Tên rỗng sau khi bỏ khoảng trắng lưu rỗng.
	g2 := l.asGateway(t, "gateway-status-2", id, newQueueEpoch())
	_, err = g2.open()
	require.NoError(t, err)
	send(status(g, 99, proto.String("HANG-DOI-CU")))
	send(status(g2, 1, proto.String("   ")))
	barrier()
	require.Empty(t, detail(machineID).GetHostname())
	for _, code := range agentpresencecontract.ErrorCodes {
		require.LessOrEqual(t, counterValue(t, invalid, code), 1.0, "tin hợp lệ bị đếm lỗi %s", code)
	}
}

// publishAgentStatus ghi một AgentStatus lên agent.status với key và header
// chọn được, như Gateway (hoặc một bên phát sai) sẽ ghi.
//
// Tham số:
//   - t:       test đang chạy.
//   - kafka:   client có quyền ghi agent.status.
//   - key:     key bản ghi; Gateway dùng agent_id.
//   - headers: header bản ghi; nil là không header.
//   - status:  nội dung.
func publishAgentStatus(t *testing.T, kafka *kgo.Client, key string, headers []kgo.RecordHeader, status *am.AgentStatus) {
	t.Helper()
	value, err := proto.Marshal(status)
	require.NoError(t, err)
	publishRaw(t, kafka, key, headers, value)
}

// publishRaw ghi byte value nguyên văn lên agent.status và chờ broker xác
// nhận, để thứ tự trên partition đúng thứ tự gọi.
//
// Tham số:
//   - t:       test đang chạy.
//   - kafka:   client có quyền ghi agent.status.
//   - key:     key bản ghi.
//   - headers: header bản ghi; nil là không header (tin Phase 1).
//   - value:   byte nội dung.
func publishRaw(t *testing.T, kafka *kgo.Client, key string, headers []kgo.RecordHeader, value []byte) {
	t.Helper()
	require.NoError(t, kafka.ProduceSync(t.Context(), &kgo.Record{
		Topic: agentpresencecontract.Topic, Key: []byte(key), Value: value, Headers: headers,
	}).FirstErr())
}

// counterValue đọc giá trị hiện tại của bộ đếm vec với nhãn label.
//
// Tham số:
//   - t:     test đang chạy; lỗi đọc làm test dừng.
//   - vec:   bộ đếm có một nhãn.
//   - label: giá trị nhãn.
//
// Trả giá trị bộ đếm.
func counterValue(t *testing.T, vec *prometheus.CounterVec, label string) float64 {
	t.Helper()
	var metric dto.Metric // Ảnh chụp giá trị hiện tại của bộ đếm.
	require.NoError(t, vec.WithLabelValues(label).Write(&metric))
	return metric.GetCounter().GetValue()
}

// TestAgentStageGauges kiểm số đo chặng Agent (LLD 9.1 mục 5.2) Agent
// Management xuất cho Prometheus: Status mới nhất của mỗi bản cài hiện hành,
// gộp theo nhóm hiện tại của Agent: tổng bản ghi và byte chờ gửi, tuổi bản
// ghi chờ lâu nhất, giờ nhận Status cũ nhất trong nhóm. Tuổi số đo tính từ
// giờ Agent Management nhận Status (received_at), không từ giờ scrape.
// Quyết định người dùng 20/12/2026: Status nhận quá 90 giây trước (cộng dung
// sai lệch giờ 5 giây giữa database và tiến trình) ra khỏi tổng, và gauge
// edr_agent_status_stale_installations đếm số bản cài bị bỏ của từng nhóm.
// Giờ nhận ở tương lai trong dung sai 5 giây được kẹp về now, quá dung sai
// thì bị bỏ.
func TestAgentStageGauges(t *testing.T) {
	ctx := t.Context()
	broker := enrollmentAlertBroker(t)
	l := startLabWith(t, labOptions{statusBrokers: []string{broker}})
	kafka := presenceTestKafka(t, broker)
	client, actor := pendingAdmin(t, l)
	token := l.createToken(t, 4)
	var callers []*gatewayCaller
	for i := range 4 {
		id, _ := enrolledAgent(t, l, token)
		g := l.asGateway(t, fmt.Sprintf("gateway-gauge-%d", i), id, newQueueEpoch())
		_, err := g.open()
		require.NoError(t, err)
		callers = append(callers, g)
	}
	var group1ID string
	require.NoError(t, sharedDB.QueryRowContext(ctx, `SELECT group_id FROM agent WHERE agent_id = $1`, callers[0].id.AgentID).Scan(&group1ID))
	group2ID := moveAgentToNewGroup(t, callers[2].id.AgentID)

	consumer, err := agentmanagement.NewStatusConsumer([]string{broker}, agentpresencecontract.Topic)
	require.NoError(t, err)
	workerCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		agentmanagement.RunStatusConsumer(workerCtx, sharedDB, consumer, time.Now, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler))
	}()
	t.Cleanup(func() { cancel(); <-done; consumer.Close() })

	// Mốc giờ nhận cố định; đồng hồ của bộ thu thập đặt quanh mốc này.
	base := time.Now().Truncate(time.Second)
	queue := func(records, bytes, ageMs uint64) *uplink.StatusQueueV1 {
		return &uplink.StatusQueueV1{PendingRecords: records, PendingPayloadBytes: bytes, OldestPendingAgeMs: ageMs}
	}
	for i, s := range []struct {
		received time.Time
		queue    *uplink.StatusQueueV1
	}{
		{base, queue(3, 300, 2000)},                       // Nhóm 1.
		{base.Add(10 * time.Second), queue(5, 700, 7000)}, // Nhóm 1.
		{base.Add(5 * time.Second), queue(1, 50, 100)},    // Nhóm 2.
		{base.Add(20 * time.Second), nil},                 // Nhóm 1, chưa đo được hàng đợi: không tính.
	} {
		g := callers[i]
		publishAgentStatus(t, kafka, g.id.AgentID, agentpresencecontract.StatusHeaders(), &am.AgentStatus{
			GatewayInstanceId: g.instance, Session: g.session, InstallId: g.id.InstallID, QueueEpoch: g.epoch,
			RecordSeq: 1, ReceivedAtUnixMs: s.received.UnixMilli(),
			Status: &uplink.StatusV1{Hostname: proto.String(fmt.Sprintf("GAUGE-%d", i)), Queue: s.queue},
		})
	}
	// Đợi consumer áp xong cả bốn Status (tên Máy đổi).
	for i, g := range callers {
		var machineID string
		require.NoError(t, sharedDB.QueryRowContext(ctx, `SELECT machine_id FROM agent WHERE agent_id = $1`, g.id.AgentID).Scan(&machineID))
		require.Eventually(t, func() bool {
			got, err := client.GetMachine(ctx, &am.GetMachineRequest{Actor: actor, MachineId: machineID})
			return err == nil && got.GetMachine().GetHostname() == fmt.Sprintf("GAUGE-%d", i)
		}, 10*time.Second, 20*time.Millisecond)
	}

	var now time.Time
	collector := agentmanagement.NewAgentStageCollector(sharedDB, func() time.Time { return now }, slog.New(slog.DiscardHandler))
	registry := prometheus.NewPedanticRegistry()
	require.NoError(t, registry.Register(collector))
	type stage struct{ records, bytes, oldestAge, received, stale float64 }
	gather := func(at time.Time) map[string]stage {
		t.Helper()
		now = at
		families, err := registry.Gather()
		require.NoError(t, err)
		out := map[string]stage{}
		for _, family := range families {
			for _, metric := range family.GetMetric() {
				var group string
				for _, label := range metric.GetLabel() {
					if label.GetName() == "group_id" {
						group = label.GetValue()
					}
				}
				if group != group1ID && group != group2ID {
					continue // Nhóm của test khác dùng chung database.
				}
				s := out[group]
				value := metric.GetGauge().GetValue()
				switch family.GetName() {
				case "edr_agent_status_pending_records":
					s.records = value
				case "edr_agent_status_pending_payload_bytes":
					s.bytes = value
				case "edr_agent_status_oldest_pending_age_seconds":
					s.oldestAge = value
				case "edr_agent_status_received_timestamp_seconds":
					s.received = value
				case "edr_agent_status_stale_installations":
					s.stale = value
				}
				out[group] = s
			}
		}
		return out
	}
	seconds := func(at time.Time) float64 { return float64(at.UnixMilli()) / 1000 }

	// 92 giây sau Status đầu: đồng hồ database có thể chậm hơn tiến trình
	// tới 5 giây, nên Status vẫn tính (cận dưới 90 + 5 giây).
	require.Equal(t, map[string]stage{
		group1ID: {records: 8, bytes: 1000, oldestAge: 7, received: seconds(base)},
		group2ID: {records: 1, bytes: 50, oldestAge: 0.1, received: seconds(base.Add(5 * time.Second))},
	}, gather(base.Add(92*time.Second)))
	// Đúng 95 giây: vẫn tính.
	require.Equal(t, map[string]stage{
		group1ID: {records: 8, bytes: 1000, oldestAge: 7, received: seconds(base)},
		group2ID: {records: 1, bytes: 50, oldestAge: 0.1, received: seconds(base.Add(5 * time.Second))},
	}, gather(base.Add(95*time.Second)))
	// Quá 95 giây một mili giây: Status đầu ra khỏi tổng và được đếm là một
	// bản cài bị bỏ của nhóm 1; nhóm 1 chỉ còn Status thứ hai.
	require.Equal(t, map[string]stage{
		group1ID: {records: 5, bytes: 700, oldestAge: 7, received: seconds(base.Add(10 * time.Second)), stale: 1},
		group2ID: {records: 1, bytes: 50, oldestAge: 0.1, received: seconds(base.Add(5 * time.Second))},
	}, gather(base.Add(95*time.Second+time.Millisecond)))
	// Mọi Status đã quá hạn: không nhóm nào có số đo, nhưng số bản cài bị
	// bỏ vẫn được xuất để Console hiện. Bản cài chưa đo được hàng đợi chưa
	// từng vào tổng nên không được đếm.
	require.Equal(t, map[string]stage{
		group1ID: {stale: 2},
		group2ID: {stale: 1},
	}, gather(base.Add(105*time.Second+time.Millisecond)))
	// Giờ nhận tương lai trong dung sai 5 giây kẹp về now; quá dung sai bị bỏ
	// (đếm ở edr_agent_status_future_receipts, không phải bản cài bị bỏ).
	require.Equal(t, map[string]stage{
		group1ID: {records: 3, bytes: 300, oldestAge: 2, received: seconds(base.Add(-5 * time.Second))},
		group2ID: {},
	}, gather(base.Add(-5*time.Second)))
}
