package integration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// TestStatusUplinkPublishesAgentStatus đi qua seam uplink (Agent giả lập ↔
// Gateway qua mTLS, quan sát bus): Status của luồng STATUS đi giữ chỗ, ghi
// agent.status rồi xác nhận như lô sự kiện (06.1, Q19). Bản ghi mang header
// status/1, key agent_id, phiên, bản cài, epoch, số gốc và giờ nhận; tin kết
// nối của cùng Gateway mang header presence/1. Ba trường hàng đợi lấy từ
// hàng đợi thật của simulator, tuổi tính bằng đồng hồ tiêm vào.
func TestStatusUplinkPublishesAgentStatus(t *testing.T) {
	ctx := t.Context()
	broker := enrollmentAlertBroker(t)
	l := startLabWith(t, labOptions{statusBrokers: []string{broker}})
	id, state := enrolledAgent(t, l, l.createToken(t, 1))
	clock := newVirtualClock()
	state.SetClock(clock) // Giờ xếp hàng và giờ lập Status cùng đồng hồ ảo.
	enqueueKT05(t, state) // Ba bản ghi telemetry chờ gửi.
	usage, err := state.QueueUsage(ctx)
	require.NoError(t, err)
	<-clock.After(7 * time.Second) // Bản ghi cũ nhất chờ đúng 7 giây.
	epoch, err := state.QueueEpoch(ctx)
	require.NoError(t, err)

	a := openSession(t, l, id, state)
	acked, err := a.ReportStatus(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, acked, "Status đầu tiên của hàng đợi mang số 1")

	connected := readPresenceRecord(t, broker, id.AgentID, am.AgentPresenceKind_AGENT_PRESENCE_KIND_CONNECTED)
	kind, code := agentpresencecontract.Classify(connected.Headers)
	require.Equal(t, agentpresencecontract.KindPresence, kind, code)

	record, status := readAgentStatus(t, broker, id.AgentID, 1)
	require.Equal(t, id.AgentID, string(record.Key))
	kind, code = agentpresencecontract.Classify(record.Headers)
	require.Equal(t, agentpresencecontract.KindStatus, kind, code)
	require.Equal(t, id.AgentID, status.GetSession().GetAgentId())
	require.NotEmpty(t, status.GetSession().GetSessionId())
	require.Equal(t, id.InstallID, status.GetInstallId())
	require.Equal(t, epoch, status.GetQueueEpoch())
	require.NotEmpty(t, status.GetGatewayInstanceId())
	require.InDelta(t, time.Now().UnixMilli(), status.GetReceivedAtUnixMs(), float64(time.Minute.Milliseconds()))
	require.NotNil(t, status.GetStatus().Hostname, "tên Máy phải có mặt, không chỉ là chuỗi rỗng")
	require.Equal(t, "KT-05", status.GetStatus().GetHostname())
	queue := status.GetStatus().GetQueue()
	require.EqualValues(t, 3, queue.GetPendingRecords())
	require.EqualValues(t, usage.PayloadBytes, queue.GetPendingPayloadBytes())
	require.EqualValues(t, 7000, queue.GetOldestPendingAgeMs())
	require.Equal(t, connected.Key, []byte(status.GetGatewayInstanceId()), "cùng Gateway phát tin kết nối và Status")

	// Status không đi qua mốc telemetry: luồng sự kiện vẫn chờ từ số 1.
	received, _ := agentsim.ReceivedOf(a.Hello, uplink.Stream_STREAM_TELEMETRY)
	require.Zero(t, received)
}

// TestGatewayChecksStatusBatch kiểm khuôn dạng lô STATUS ở Gateway (06.1
// "Lỗi và hành vi reconnect"): phiên bản payload lạ là UNSUPPORTED_VERSION,
// count khác số phần tử là INVALID_BATCH, cả hai không giữ chỗ nên số 1 vẫn
// được nhận sau đó. Status không có trường bắt buộc: phần tử rỗng hợp lệ.
func TestGatewayChecksStatusBatch(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	session := openSession(t, l, id, st)
	empty, err := proto.Marshal(&uplink.StatusV1{}) // Chưa biết tên Máy, chưa đo hàng đợi.
	require.NoError(t, err)
	payload := uplinkcontract.JoinElements([][]byte{empty})

	reply := sendStatusBatch(t, session, 1, uplinkcontract.StatusPayloadV1+1, payload)
	require.Equal(t, uplink.RejectCode_REJECT_CODE_UNSUPPORTED_VERSION, reply.GetReject().GetCode(), "trả %v", reply)
	reply = sendStatusBatch(t, session, 2, uplinkcontract.StatusPayloadV1, payload)
	require.Equal(t, uplink.RejectCode_REJECT_CODE_INVALID_BATCH, reply.GetReject().GetCode(), "trả %v", reply)
	reply = sendStatusBatch(t, session, 1, uplinkcontract.StatusPayloadV1, payload)
	require.Equal(t, int64(1), reply.GetAck().GetReceived().GetAckedSeq(), "trả %v", reply)
	require.Equal(t, uplink.Stream_STREAM_STATUS, reply.GetAck().GetReceived().GetStream())
}

// sendStatusBatch gửi một lô STATUS một phần tử dựng tay và chờ trả lời.
//
// Tham số:
//   - t:       test đang chạy.
//   - session: phiên đã nhận HelloResult.
//   - count:   count khai báo, có thể khác số phần tử thật.
//   - version: payload_version.
//   - payload: byte payload gửi nguyên văn.
//
// Trả frame Gateway trả (Ack hoặc Reject); test dừng khi phiên lỗi.
func sendStatusBatch(t *testing.T, session *agentsim.Session, count, version uint32, payload []byte) *uplink.GatewayFrame {
	t.Helper()
	reply, err := session.Send(&uplink.AgentFrame{Body: &uplink.AgentFrame_Batch{Batch: &uplink.UplinkBatch{
		Stream:         uplink.Stream_STREAM_STATUS,
		FirstSeq:       1, // Luồng STATUS mới của phiên.
		Count:          count,
		PayloadVersion: version,
		Payload:        payload,
	}}})
	require.NoError(t, err)
	return reply
}

// readAgentStatus đọc agent.status từ đầu tới khi gặp bản ghi Status của
// agentID mang số seq (đọc độc lập với consumer của service).
//
// Tham số:
//   - t:       test đang chạy.
//   - broker:  Redpanda của test.
//   - agentID: Agent cần tìm, so với nội dung tin.
//   - seq:     số gốc trên luồng STATUS.
//
// Trả bản ghi Kafka và AgentStatus đã giải mã; dừng test sau 10 giây.
func readAgentStatus(t *testing.T, broker, agentID string, seq int64) (*kgo.Record, *am.AgentStatus) {
	t.Helper()
	var status *am.AgentStatus
	record := scanStatusTopic(t, broker, func(r *kgo.Record) bool {
		if kind, _ := agentpresencecontract.Classify(r.Headers); kind != agentpresencecontract.KindStatus {
			return false
		}
		status = &am.AgentStatus{}
		require.NoError(t, proto.Unmarshal(r.Value, status))
		return status.GetSession().GetAgentId() == agentID && status.GetRecordSeq() == seq
	})
	return record, status
}

// readPresenceRecord đọc agent.status từ đầu tới khi gặp tin kết nối loại
// kind của agentID, bất kể header (để test kiểm header của chính bản ghi đó).
//
// Tham số:
//   - t:       test đang chạy.
//   - broker:  Redpanda của test.
//   - agentID: Agent trong quan sát.
//   - kind:    loại tin nối, ngắt hay bản gộp.
//
// Trả bản ghi Kafka; dừng test sau 10 giây.
func readPresenceRecord(t *testing.T, broker, agentID string, kind am.AgentPresenceKind) *kgo.Record {
	t.Helper()
	return scanStatusTopic(t, broker, func(r *kgo.Record) bool {
		if k, _ := agentpresencecontract.Classify(r.Headers); k == agentpresencecontract.KindStatus {
			return false
		}
		event := &am.AgentPresence{}
		if proto.Unmarshal(r.Value, event) != nil || event.GetKind() != kind {
			return false
		}
		for _, obs := range event.GetObservations() {
			if obs.GetSession().GetAgentId() == agentID {
				return true
			}
		}
		return false
	})
}

// scanStatusTopic đọc agent.status của broker từ offset đầu tới khi match
// nhận một bản ghi.
//
// Tham số:
//   - t:      test đang chạy.
//   - broker: Redpanda của test.
//   - match:  trả true cho bản ghi cần tìm.
//
// Trả bản ghi đầu tiên khớp; dừng test sau 10 giây.
func scanStatusTopic(t *testing.T, broker string, match func(*kgo.Record) bool) *kgo.Record {
	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(broker), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		agentpresencecontract.Topic: {0: kgo.NewOffset().AtStart()},
	}))
	require.NoError(t, err)
	defer client.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for {
		fetches := client.PollRecords(ctx, 64)
		require.NoError(t, ctx.Err(), "không thấy bản ghi agent.status cần tìm")
		for record := range fetches.RecordsAll() {
			if match(record) {
				return record
			}
		}
	}
}
