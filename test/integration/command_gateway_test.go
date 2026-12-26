package integration

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/agentcommandcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Phần Agent Gateway của đường lệnh (LLD 9.3 mục 3): phiên mTLS thật ở một đầu,
// Redpanda thật ở đầu kia. FetchCommands được trả lời bởi bản giả.

// TestCommandResultUplinkPublishesCmdresult: kết quả lệnh đi giữ chỗ, ghi
// agent.cmdresult rồi mới Ack. Bản tin mang header command-result/1, key
// agent_id, số gốc, giờ giữ chỗ và nội dung Agent gửi nguyên vẹn, kể cả detail
// không phải UTF-8.
func TestCommandResultUplinkPublishesCmdresult(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	session := openSession(t, l, id, st)
	commandID := uuid.NewString()
	items := []*uplink.CommandResultItemV1{
		{CommandId: commandID, State: uplink.CommandState_COMMAND_STATE_RUNNING, StartedAtUnixMs: 1_700_000_000_000},
		{CommandId: commandID, State: uplink.CommandState_COMMAND_STATE_FAILED, StartedAtUnixMs: 1_700_000_000_000,
			FinishedAtUnixMs: 1_700_000_060_000, Reason: uplink.CommandResultReason_COMMAND_RESULT_REASON_SCAN_ENGINE, Detail: []byte{0xff, 'x'}},
	}
	ack := sendCommandResults(t, session, 1, items).GetAck().GetReceived()
	require.Equal(t, uplink.Stream_STREAM_COMMAND_RESULT, ack.GetStream())
	require.EqualValues(t, 2, ack.GetAckedSeq())

	records := commandResultRecords(t, id.AgentID)
	require.Len(t, records, 2)
	for i, record := range records {
		require.Empty(t, agentcommandcontract.Classify(record.Headers))
		result := &am.AgentCommandResult{}
		require.NoError(t, proto.Unmarshal(record.Value, result))
		require.NoError(t, agentcommandcontract.Validate(result))
		require.Equal(t, id.AgentID, result.GetSession().GetAgentId())
		require.Equal(t, id.InstallID, result.GetInstallId())
		require.Equal(t, queueEpochOf(t, st), result.GetQueueEpoch())
		require.EqualValues(t, i+1, result.GetRecordSeq())
		require.InDelta(t, time.Now().UnixMilli(), result.GetReceivedAtUnixMs(), float64(time.Minute.Milliseconds()))
		require.True(t, proto.Equal(items[i], result.GetResult()), "bản tin %d: %v", i, result)
	}
}

// TestCommandResultFloodIsHeldBackBeforeTheBus: quá 600 bản ghi mỗi phút thì
// Agent nhận RETRY_LATER kèm thời gian chờ, và phần vượt trần không tới bus.
// Mở phiên mới không xoá trần; luồng telemetry và Agent khác vẫn được nhận
// (LLD 9.3 mục 6.4).
func TestCommandResultFloodIsHeldBackBeforeTheBus(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	token := l.createToken(t, 2)
	id, st := enrolledAgent(t, l, token)
	session := openSession(t, l, id, st)
	next := int64(1)
	for _, size := range []int{256, 256, 88} { // Đúng 600 bản ghi.
		reply := sendCommandResults(t, session, next, runningResults(size))
		next += int64(size)
		require.Equal(t, next-1, reply.GetAck().GetReceived().GetAckedSeq(), "trả %v", reply)
	}
	requireThrottled := func(reply *uplink.GatewayFrame) {
		t.Helper()
		reject := reply.GetReject()
		require.Equal(t, uplink.RejectCode_REJECT_CODE_RETRY_LATER, reject.GetCode())
		require.GreaterOrEqual(t, reject.GetRetryAfterMs(), uint32(1000))
		require.LessOrEqual(t, reject.GetRetryAfterMs(), uint32(60_000))
	}
	requireThrottled(sendCommandResults(t, session, next, runningResults(1)))
	requireAck(t, sendBatch(t, session, 1, telemetryItems(t, 1, 3)), 3)
	session.Close()
	// Phiên dựng tay: agent giả lập từ chối mốc của các số nó chưa tự cấp.
	again := silentSession(t, l, id, st)
	require.NoError(t, again.Send(commandResultFrame(t, next, runningResults(1))))
	reply, err := again.Recv()
	require.NoError(t, err)
	requireThrottled(reply)

	other, otherState := enrolledAgent(t, l, token)
	reply = sendCommandResults(t, openSession(t, l, other, otherState), 1, runningResults(1))
	require.EqualValues(t, 1, reply.GetAck().GetReceived().GetAckedSeq(), "trả %v", reply)
	require.Len(t, commandResultRecords(t, id.AgentID), 600)
}

// TestCommandPendingNoticeOnBusDeliversCommand: thông báo COMMAND_PENDING trên
// agent.downlink thật làm Gateway đang giữ Agent lấy lệnh và đẩy frame xuống,
// không qua CheckSessions. Nhịp đối chiếu dài hơn bài thử nên chỉ thông báo
// đánh thức được phiên.
func TestCommandPendingNoticeOnBusDeliversCommand(t *testing.T) {
	broker := enrollmentAlertBroker(t)
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	want := &uplink.Command{CommandId: uuid.NewString(), ExpiresAtUnixMs: time.Now().Add(time.Hour).UnixMilli(),
		Body: &uplink.Command_Scan{Scan: &uplink.ScanCommand{Mode: uplink.ScanMode_SCAN_MODE_FULL}}}
	var checks atomic.Int32
	asked := make(chan *am.FetchCommandsRequest, 64)
	opts := l.gatewayOptions
	opts.InstanceID = "command-notice"
	opts.AgentManagement = checkRPC{invoke: func(_ context.Context, method string, req, out any, err error) error {
		switch method {
		case am.AgentManagementService_CheckSessions_FullMethodName:
			checks.Add(1)
		case am.AgentCommandService_FetchCommands_FullMethodName:
			// Trả lời thay Agent Management, bất kể bản thật nói gì.
			asked <- req.(*am.FetchCommandsRequest)
			proto.Merge(out.(*am.FetchCommandsResponse), &am.FetchCommandsResponse{Commands: []*uplink.Command{want}})
			return nil
		}
		return err
	}}
	stream := silentSession(t, replacementGateway(t, l, opts, broker, time.Hour), id, st, uplink.CommandKind_COMMAND_KIND_SCAN)
	checksAtOpen := checks.Load()

	got := make(chan *uplink.GatewayFrame, 1)
	go func() {
		frame, err := stream.Recv()
		if err != nil {
			frame = nil // Lỗi phiên: bước so bên dưới báo đỏ.
		}
		got <- frame
	}()
	bus, err := kgo.NewClient(kgo.SeedBrokers(broker))
	require.NoError(t, err)
	t.Cleanup(bus.Close)
	notice, err := proto.Marshal(&am.AgentDownlink{AgentId: id.AgentID, Kind: am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_COMMAND_PENDING})
	require.NoError(t, err)
	// Gateway đọc từ cuối topic, nên phát lại tới khi nó đã vào đọc.
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		record := &kgo.Record{Topic: agentpresencecontract.DownlinkTopic, Key: []byte(id.AgentID), Value: notice}
		require.NoError(c, bus.ProduceSync(t.Context(), record).FirstErr())
		require.NotEmpty(c, got)
	}, 12*time.Second, 200*time.Millisecond)
	frame := <-got
	require.True(t, proto.Equal(want, frame.GetCommand()), "trả %v", frame)
	require.Equal(t, checksAtOpen, checks.Load(), "không gọi CheckSessions vì thông báo lệnh")
	request := <-asked
	require.Equal(t, "command-notice", request.GetGatewayInstanceId())
	require.Equal(t, id.AgentID, request.GetSession().GetAgentId())
}

// runningResults dựng n ảnh chụp "đang chạy" của một lệnh mới.
func runningResults(n int) []*uplink.CommandResultItemV1 {
	item := &uplink.CommandResultItemV1{CommandId: uuid.NewString(), State: uplink.CommandState_COMMAND_STATE_RUNNING}
	items := make([]*uplink.CommandResultItemV1, n)
	for i := range items {
		items[i] = item
	}
	return items
}

// commandResultFrame dựng một lô COMMAND_RESULT.
//
// Tham số:
//   - first: số của phần tử đầu.
//   - items: ảnh chụp lệnh, không quá trần một lô.
func commandResultFrame(t *testing.T, first int64, items []*uplink.CommandResultItemV1) *uplink.AgentFrame {
	t.Helper()
	payload, err := proto.Marshal(&uplink.CommandResultBatchV1{Results: items})
	require.NoError(t, err)
	return &uplink.AgentFrame{Body: &uplink.AgentFrame_Batch{Batch: &uplink.UplinkBatch{
		Stream:         uplink.Stream_STREAM_COMMAND_RESULT,
		FirstSeq:       first,
		Count:          uint32(len(items)), // #nosec G115 -- không quá 256
		PayloadVersion: uplinkcontract.CommandResultPayloadV1,
		Payload:        payload,
	}}}
}

// sendCommandResults gửi lô của commandResultFrame trên session rồi chờ trả
// lời. Trả frame Gateway trả (Ack hoặc Reject); test dừng khi phiên lỗi.
func sendCommandResults(t *testing.T, session *agentsim.Session, first int64, items []*uplink.CommandResultItemV1) *uplink.GatewayFrame {
	t.Helper()
	reply, err := session.Send(commandResultFrame(t, first, items))
	require.NoError(t, err)
	return reply
}

// commandResultRecords đọc mọi bản ghi agent.cmdresult có key agentID trên
// Redpanda dùng chung, tới cuối topic lúc gọi. Gateway chỉ Ack sau khi broker
// xác nhận, nên mọi kết quả đã Ack đều có trong danh sách.
func commandResultRecords(t *testing.T, agentID string) []*kgo.Record {
	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(eventBrokers...), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		agentcommandcontract.ResultTopic: {0: kgo.NewOffset().AtStart()}, // Chỉ quan sát, không vào consumer group.
	}))
	require.NoError(t, err)
	defer client.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	var records []*kgo.Record
	end := topicEnd(t, ctx, client, agentcommandcontract.ResultTopic)
	for next := int64(0); next < end; {
		fetches := client.PollFetches(ctx)
		require.NoError(t, ctx.Err(), "chưa đọc hết agent.cmdresult")
		for record := range fetches.RecordsAll() {
			next = record.Offset + 1
			if string(record.Key) == agentID {
				records = append(records, record)
			}
		}
	}
	return records
}
