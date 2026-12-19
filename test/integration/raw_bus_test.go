package integration

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// receivedSkew: dung sai giữa đồng hồ của test và clock_timestamp() của
// PostgreSQL (container khác tiến trình) khi so giờ nhận lần đầu trong
// envelope với giờ test quan sát.
const receivedSkew = 5 * time.Second

// KT-05 chạy hai lần với cùng tệp trạng thái (ticket 02): mỗi lần một lô ba
// bản ghi, Gateway ghi đúng một envelope cho mỗi lô lên agent.events.raw
// trước khi trả Ack. Lần hai gửi tiếp từ số sau mốc (4–6), không gửi lại
// 1–3. Envelope mang key và agent_id từ chứng chỉ, epoch của hàng đợi, nhóm
// và tên Máy lúc nhận, giờ nhận lần đầu, và byte từng phần tử như Agent gửi.
func TestKT05BatchesAreOnRawTopicBeforeAck(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	path := filepath.Join(t.TempDir(), "agent.db")
	before := time.Now()
	first := runKT05WithStateFile(t, l.simConfig(l.createToken(t, 1)), path)
	require.Equal(t, agentsim.FlushResult{Batches: 1, Acked: 3, AckedSeq: 3}, first.Flush)
	second := runKT05WithStateFile(t, l.simConfig(""), path)
	require.EqualValues(t, 3, second.Received, "HelloResult lần hai phải báo mốc 3")
	require.Equal(t, agentsim.FlushResult{Batches: 1, Acked: 3, AckedSeq: 6}, second.Flush)
	after := time.Now()

	envelopes := rawEnvelopes(t, first.AgentID)
	require.Len(t, envelopes, 2, "mỗi lô một envelope, không bản sao")
	items, err := agentsim.KT05Records(kt05Seed)
	require.NoError(t, err)
	st, err := agentsim.OpenState(context.Background(), path)
	require.NoError(t, err)
	defer func() { _ = st.Close() }()
	// Đã đăng ký nên EnsureEnrolled chỉ đọc lại danh tính trong tệp.
	id, _, err := agentsim.EnsureEnrolled(context.Background(), l.simConfig(""), st)
	require.NoError(t, err)
	epoch := queueEpochOf(t, st)
	// Nhóm của Máy theo Agent Management; mở phiên ở cuối test nên không
	// ảnh hưởng phần đã gửi.
	opened, err := l.asGateway(t, "probe", id, epoch).open()
	require.NoError(t, err)

	for i, envelope := range envelopes {
		requireEnvelope(t, envelope, first.AgentID, opened.GetGroupId(), "KT-05", epoch, int64(1+3*i), items)
		receivedAt := time.UnixMilli(envelope.GetFirstReceivedTimeUnixMs())
		require.WithinRange(t, receivedAt, before.Add(-receivedSkew), after.Add(receivedSkew), "giờ nhận lần đầu của envelope %d", i)
	}
	require.Less(t, envelopes[0].GetFirstReceivedTimeUnixMs(), envelopes[1].GetFirstReceivedTimeUnixMs()+1,
		"lô sau không thể có giờ nhận trước lô đầu")
}

// requireEnvelope kiểm một envelope trên agent.events.raw khớp phần Agent đã
// gửi: định danh, epoch, nhóm, tên Máy, khoảng số và byte từng phần tử.
//
// Tham số:
//   - t:         test đang chạy.
//   - envelope:  envelope đọc từ broker.
//   - agentID:   Agent của chứng chỉ, cũng là agent_id mong đợi.
//   - groupID:   nhóm lúc giữ chỗ.
//   - hostname:  tên Máy lúc giữ chỗ.
//   - epoch:     queue_epoch của hàng đợi đã gửi.
//   - firstSeq:  số đầu mong đợi của khoảng.
//   - elements:  byte gốc từng phần tử, theo thứ tự; count = len(elements).
func requireEnvelope(t *testing.T, envelope *rawv1.RawUplinkBatch, agentID, groupID, hostname string, epoch []byte, firstSeq int64, elements [][]byte) {
	t.Helper()
	require.Equal(t, agentID, envelope.GetAgentId())
	require.Equal(t, groupID, envelope.GetGroupId())
	require.Equal(t, hostname, envelope.GetHostname())
	require.Equal(t, epoch, envelope.GetQueueEpoch())
	batch := envelope.GetBatch()
	require.Equal(t, uplink.Stream_STREAM_TELEMETRY, batch.GetStream())
	require.EqualValues(t, uplinkcontract.TelemetryPayloadV1, batch.GetPayloadVersion())
	require.Equal(t, firstSeq, batch.GetFirstSeq(), "first_seq")
	require.EqualValues(t, len(elements), batch.GetCount(), "count")
	got, err := uplinkcontract.SplitElements(batch.GetPayload())
	require.NoError(t, err)
	require.Equal(t, elements, got, "byte và thứ tự phần tử phải giữ nguyên")
}

// Broker hết hạn chờ rồi Agent chia lô lại (06.1 "Trình tự ghi lô" bước 5;
// kế hoạch việc 2.1 "Chia lại lô khi gửi bù"). Lô 42–44 nhận RETRY_LATER
// kèm thời gian chờ, không có gì lên bus và chỗ giữ còn nguyên: lần gửi lại
// 42–43 mang giờ nhận của lần giữ chỗ đầu. Sau khi Máy đổi nhóm và tên, lô
// 44–50 thành hai envelope: 44 với nhóm, tên và giờ nhận cũ, 45–50 với
// thông tin mới. Đọc lại từ Redpanda thật.
func TestBrokerTimeoutKeepsReservationAndResendSplitsByFirstReceivedInfo(t *testing.T) {
	t.Parallel()
	writer := &controlledWriter{}
	l := startLabWith(t, labOptions{rawWriter: writer.wrap})
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	session := openSession(t, l, id, st)
	items := telemetryItems(t, 1, 50)
	span := func(first, last int64) [][]byte { return items[first-1 : last] }

	requireAck(t, sendBatch(t, session, 1, span(1, 41)), 41)
	writer.once(failBeforeBroker)
	reject := sendBatch(t, session, 42, span(42, 44)).GetReject()
	require.Equal(t, uplink.RejectCode_REJECT_CODE_RETRY_LATER, reject.GetCode(), "broker hết hạn chờ")
	require.EqualValues(t, 42, reject.GetFirstSeq())
	require.Positive(t, reject.GetRetryAfterMs(), "RETRY_LATER phải kèm thời gian chờ")
	require.Len(t, rawEnvelopes(t, id.AgentID), 1, "lô chưa được broker nhận thì không có trên bus")

	requireAck(t, sendBatch(t, session, 42, span(42, 43)), 43)
	oldGroup, newGroup := moveMachine(t, l, id, st, " KT-06 ")
	requireAck(t, sendBatch(t, session, 44, span(44, 50)), 50)

	envelopes := rawEnvelopes(t, id.AgentID)
	require.Len(t, envelopes, 4)
	epoch := queueEpochOf(t, st)
	requireEnvelope(t, envelopes[1], id.AgentID, oldGroup, "KT-05", epoch, 42, span(42, 43))
	requireEnvelope(t, envelopes[2], id.AgentID, oldGroup, "KT-05", epoch, 44, span(44, 44))
	requireEnvelope(t, envelopes[3], id.AgentID, newGroup, "KT-06", epoch, 45, span(45, 50))
	first := envelopes[1].GetFirstReceivedTimeUnixMs()
	require.Equal(t, first, envelopes[2].GetFirstReceivedTimeUnixMs(), "44 giữ giờ nhận của lần giữ chỗ 42–44")
	require.GreaterOrEqual(t, envelopes[3].GetFirstReceivedTimeUnixMs(), first)
}

// telemetryItems sinh bản ghi TelemetryItemV1 đăng nhập (đã mã hoá, xác
// định theo số) cho các số first..last, để test gửi được lô dài như ví dụ
// 42–50 của 06.1 mà không phụ thuộc kịch bản KT-05 ba bản ghi.
//
// Tham số:
//   - t:           test đang chạy.
//   - first, last: khoảng số; phần tử i của kết quả dành cho số first + i.
//
// Trả byte từng bản ghi; mỗi số một nội dung khác nhau.
func telemetryItems(t *testing.T, first, last int64) [][]byte {
	t.Helper()
	out := make([][]byte, 0, last-first+1)
	for seq := first; seq <= last; seq++ {
		item, err := proto.MarshalOptions{Deterministic: true}.Marshal(&uplink.TelemetryItemV1{
			EventTimeUnixMs: time.Date(2026, time.December, 1, 8, 0, 0, 0, time.UTC).UnixMilli() + seq*1000,
			Body: &uplink.TelemetryItemV1_Authentication{Authentication: &uplink.AuthenticationV1{
				Operation: uplink.AuthenticationV1_OPERATION_LOGON,
				Outcome:   uplink.AuthenticationV1_OUTCOME_FAILURE,
				Account:   fmt.Sprintf(`KT05\user%d`, seq), // Khác nhau theo số để fingerprint khác nhau.
			}},
		})
		require.NoError(t, err)
		out = append(out, item)
	}
	return out
}

// sendBatch gửi một lô telemetry first..first+len(items)-1 trên phiên đang
// mở và chờ trả lời.
//
// Tham số:
//   - t:       test đang chạy.
//   - session: phiên agent giả lập đã nhận HelloResult.
//   - first:   first_seq của lô.
//   - items:   byte từng bản ghi.
//
// Trả frame Gateway trả (Ack hoặc Reject); test dừng khi phiên lỗi.
func sendBatch(t *testing.T, session *agentsim.Session, first int64, items [][]byte) *uplink.GatewayFrame {
	t.Helper()
	reply, err := session.Send(batchFrame(first, uint32(len(items)), mustPayload(t, items))) // #nosec G115 -- vài chục bản ghi
	require.NoError(t, err)
	return reply
}

// requireAck kiểm reply là Ack của luồng telemetry với mốc want.
func requireAck(t *testing.T, reply *uplink.GatewayFrame, want int64) {
	t.Helper()
	ack := reply.GetAck()
	require.NotNil(t, ack, "trả %v, mong đợi Ack %d", reply, want)
	require.Equal(t, uplink.Stream_STREAM_TELEMETRY, ack.GetReceived().GetStream())
	require.Equal(t, want, ack.GetReceived().GetAckedSeq())
}

// moveMachine chuyển Máy của id sang một nhóm mới và đổi tên Máy thành
// hostname, như Admin chuyển nhóm và Agent báo tên mới. Status chưa cập nhật
// tên (ticket 16) nên test sửa hồ sơ bằng role migration, như ticket 01.
//
// Tham số:
//   - t:        test đang chạy.
//   - l:        lab đích.
//   - id, st:   định danh và trạng thái của Máy.
//   - hostname: tên mới, có thể có khoảng trắng hai đầu như hồ sơ cũ.
//
// Trả nhóm cũ và nhóm mới (UUID dạng chuỗi), làm giá trị mong đợi cho
// envelope. Không đụng phiên đang mở của Máy.
func moveMachine(t *testing.T, l *lab, id agentsim.Identity, st *agentsim.State, hostname string) (string, string) {
	t.Helper()
	ctx := context.Background()
	var oldGroup string
	require.NoError(t, managementOwnerDB.QueryRowContext(ctx,
		`SELECT group_id::text FROM agent WHERE agent_id = $1`, id.AgentID).Scan(&oldGroup))
	newGroup := uuid.New()
	_, err := managementOwnerDB.ExecContext(ctx, `INSERT INTO agent_group (group_id, name) VALUES ($1, $2)`, newGroup, newGroup.String())
	require.NoError(t, err)
	_, err = managementOwnerDB.ExecContext(ctx, `UPDATE agent SET group_id = $2, hostname = $3 WHERE agent_id = $1`, id.AgentID, newGroup, hostname)
	require.NoError(t, err)
	return oldGroup, newGroup.String()
}

// Chỉ một phần lên bus (06.1 "Trình tự ghi lô" bước 3 và 5; kế hoạch Q10):
// sau ví dụ 42–44, broker xác nhận envelope 44 nhưng hết hạn chờ với 45–50.
// Agent nhận RETRY_LATER, mốc vẫn là 43 (gửi lại 42–43 nhận Ack 43). Lần gửi
// lại 44–50 tạo bản sao của 44 cùng khoảng số, epoch, nhóm, tên Máy, giờ nhận
// và byte, nên cùng ID sự kiện; 45–50 chỉ có một bản.
func TestPartialBusWriteKeepsCursorAndResendDuplicatesWrittenPart(t *testing.T) {
	t.Parallel()
	writer := &controlledWriter{}
	l := startLabWith(t, labOptions{rawWriter: writer.wrap})
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	session := openSession(t, l, id, st)
	items := telemetryItems(t, 1, 50)
	span := func(first, last int64) [][]byte { return items[first-1 : last] }
	requireAck(t, sendBatch(t, session, 1, span(1, 41)), 41)
	writer.once(failBeforeBroker)
	require.Equal(t, uplink.RejectCode_REJECT_CODE_RETRY_LATER, sendBatch(t, session, 42, span(42, 44)).GetReject().GetCode())
	requireAck(t, sendBatch(t, session, 42, span(42, 43)), 43)
	oldGroup, newGroup := moveMachine(t, l, id, st, "KT-06")

	writer.once(writeFirstThenFail)
	reject := sendBatch(t, session, 44, span(44, 50)).GetReject()
	require.Equal(t, uplink.RejectCode_REJECT_CODE_RETRY_LATER, reject.GetCode(), "chỉ một phần lên bus thì chưa Ack")
	require.Positive(t, reject.GetRetryAfterMs())
	requireAck(t, sendBatch(t, session, 42, span(42, 43)), 43)
	requireAck(t, sendBatch(t, session, 44, span(44, 50)), 50)

	envelopes := rawEnvelopes(t, id.AgentID)
	require.Len(t, envelopes, 5)
	epoch := queueEpochOf(t, st)
	requireEnvelope(t, envelopes[2], id.AgentID, oldGroup, "KT-05", epoch, 44, span(44, 44))
	require.True(t, proto.Equal(envelopes[2], envelopes[3]), "bản sao của 44 phải giống hệt bản đầu: %v, %v", envelopes[2], envelopes[3])
	requireEnvelope(t, envelopes[4], id.AgentID, newGroup, "KT-06", epoch, 45, span(45, 50))
}

// Mất phản hồi CommitUplink sau khi mốc đã lưu (kế hoạch mục 4, "Mất Ack sau
// khi lưu mốc"; 06.1 bước 4): Agent Management commit 44 nhưng Gateway không
// nhận được trả lời, nên đóng phiên SERVER_UNAVAILABLE kèm thời gian chờ
// thay vì đoán. Agent nối lại với 42–50 trong hàng đợi: HelloResult báo 44,
// Agent chỉ gửi 45–50. 42–44 chỉ có một bản trên bus. Gửi lại riêng 42–44
// nhận Ack với mốc hiện tại và không ghi thêm gì lên bus.
func TestLostCommitReplyClosesSessionAndAgentSendsOnlyUnconfirmed(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	items := telemetryItems(t, 1, 50)
	enqueueTelemetry(t, st, items[0:41])
	first := openSession(t, l, id, st)
	flushed, err := first.Flush(context.Background())
	require.NoError(t, err)
	require.EqualValues(t, 41, flushed.AckedSeq)
	first.Close()

	// Gateway thứ hai dùng kết nối tới Agent Management làm mất đúng một
	// phản hồi CommitUplink; lời gọi vẫn chạy thật ở Agent Management.
	lost := &lostReplyConn{ClientConnInterface: l.agentManagement, method: am.AgentManagementService_CommitUplink_FullMethodName}
	opts := l.gatewayOptions
	opts.AgentManagement = lost
	opts.InstanceID = "test-" + t.Name() + "-mat-phan-hoi" // Tiến trình Gateway khác.
	addr, _ := serveLabGateway(t, opts)
	sim := l.simConfig("")
	sim.GatewayAddr = addr

	enqueueTelemetry(t, st, items[41:44])
	lost.armed.Store(true)
	ctx, cancel := context.WithTimeout(context.Background(), sessionTimeout)
	defer cancel()
	second, err := agentsim.OpenSession(ctx, sim, id, st)
	require.NoError(t, err)
	defer second.Close()
	_, err = second.Flush(ctx)
	var closed *agentsim.SessionClosedError
	require.ErrorAs(t, err, &closed, "mất phản hồi commit phải đóng phiên")
	require.Equal(t, uplink.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE, closed.Reason)
	require.Positive(t, closed.RetryAfter)
	require.False(t, lost.armed.Load(), "Gateway chưa gọi CommitUplink")
	second.Close()

	enqueueTelemetry(t, st, items[44:50])
	third := openSession(t, l, id, st)
	received, ok := agentsim.ReceivedOf(third.Hello, uplink.Stream_STREAM_TELEMETRY)
	require.True(t, ok)
	require.EqualValues(t, 44, received, "HelloResult phải báo mốc đã commit")
	flushed, err = third.Flush(context.Background())
	require.NoError(t, err)
	require.Equal(t, agentsim.FlushResult{Batches: 1, Acked: 6, AckedSeq: 50}, flushed, "chỉ gửi 45–50")

	envelopes := rawEnvelopes(t, id.AgentID)
	require.Len(t, envelopes, 3)
	epoch := queueEpochOf(t, st)
	group := envelopes[0].GetGroupId()
	requireEnvelope(t, envelopes[1], id.AgentID, group, "KT-05", epoch, 42, items[41:44])
	requireEnvelope(t, envelopes[2], id.AgentID, group, "KT-05", epoch, 45, items[44:50])

	requireAck(t, sendBatch(t, third, 42, items[41:44]), 50)
	require.Len(t, rawEnvelopes(t, id.AgentID), 3, "lô đã nhận trọn không được ghi lại lên bus")
}

// lostReplyConn bọc kết nối gRPC của Gateway tới Agent Management (trường
// Options.AgentManagement sẵn có, không phải seam mới). Khi armed, lời gọi
// method kế tiếp vẫn chạy thật ở Agent Management nhưng Gateway nhận
// UNAVAILABLE, như mạng mất phản hồi sau khi giao dịch đã commit.
type lostReplyConn struct {
	grpc.ClientConnInterface             // Kết nối thật; NewStream đi thẳng qua.
	method                   string      // Tên đầy đủ của RPC bị mất phản hồi.
	armed                    atomic.Bool // true: làm mất phản hồi của lần gọi kế tiếp.
}

// Invoke gọi RPC thật rồi, nếu đúng method và đang armed, bỏ kết quả và trả
// UNAVAILABLE (chỉ một lần). Trả lỗi thật của RPC khi nó lỗi.
func (c *lostReplyConn) Invoke(ctx context.Context, method string, args, reply any, opts ...grpc.CallOption) error {
	err := c.ClientConnInterface.Invoke(ctx, method, args, reply, opts...)
	if err == nil && method == c.method && c.armed.CompareAndSwap(true, false) {
		return status.Error(codes.Unavailable, "mất phản hồi (giả lập trong test)")
	}
	return err
}

// enqueueTelemetry xếp items vào hàng đợi telemetry của máy giả lập, nhận
// số tiếp theo của hàng đợi.
func enqueueTelemetry(t *testing.T, st *agentsim.State, items [][]byte) {
	t.Helper()
	_, _, err := st.Enqueue(context.Background(), uplink.Stream_STREAM_TELEMETRY, items)
	require.NoError(t, err)
}

// errGatewayCrashed: kết quả bộ ghi trả cho phiên của Gateway vừa bị cắt,
// để chắc chắn tiến trình "đã chết" không bao giờ tới bước CommitUplink.
var errGatewayCrashed = errors.New("tiến trình Gateway đã dừng (giả lập trong test)")

// Gateway dừng sau khi broker nhận, trước khi lưu mốc (kế hoạch mục 4;
// 06.1 ca "Timeout sau khi broker đã ghi và trước khi xác nhận mốc"):
// Redpanda đã có 42–44, Gateway bị cắt. Gateway khởi động lại, Agent thấy
// mốc 41 và gửi 42–50. 42–44 có hai bản vật lý giống hệt (cùng epoch, nhóm,
// tên Máy, giờ nhận và byte, nên cùng ID), 45–50 một bản: dải 42–50 có
// đúng chín bản ghi logic.
func TestGatewayCrashAfterBrokerAckResendKeepsFirstReceivedInfo(t *testing.T) {
	t.Parallel()
	writer := &controlledWriter{}
	l := startLabWith(t, labOptions{rawWriter: writer.wrap})
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	items := telemetryItems(t, 1, 50)
	enqueueTelemetry(t, st, items[0:41])
	first := openSession(t, l, id, st)
	flushed, err := first.Flush(context.Background())
	require.NoError(t, err)
	require.EqualValues(t, 41, flushed.AckedSeq)
	first.Close()

	enqueueTelemetry(t, st, items[41:44])
	written, release := make(chan struct{}), make(chan struct{})
	writer.once(pauseAfterBroker(written, release, errGatewayCrashed))
	second := openSession(t, l, id, st)
	flushDone := make(chan error, 1)
	go func() {
		_, err := second.Flush(context.Background())
		flushDone <- err
	}()
	waitClosed(t, written, "broker chưa nhận lô 42–44")
	l.crashGateway()
	close(release)
	require.Error(t, <-flushDone, "Agent không được nhận Ack từ Gateway đã dừng")
	second.Close()

	// Gateway khởi động lại: tiến trình mới, bộ ghi thật.
	opts := l.gatewayOptions
	opts.RawWriter = l.rawWriter
	opts.InstanceID = "test-" + t.Name() + "-khoi-dong-lai"
	addr, _ := serveLabGateway(t, opts)
	enqueueTelemetry(t, st, items[44:50])
	sim := l.simConfig("")
	sim.GatewayAddr = addr
	ctx, cancel := context.WithTimeout(context.Background(), sessionTimeout)
	defer cancel()
	third, err := agentsim.OpenSession(ctx, sim, id, st)
	require.NoError(t, err)
	defer third.Close()
	received, ok := agentsim.ReceivedOf(third.Hello, uplink.Stream_STREAM_TELEMETRY)
	require.True(t, ok)
	require.EqualValues(t, 41, received, "mốc chưa được lưu trước khi Gateway dừng")
	flushed, err = third.Flush(ctx)
	require.NoError(t, err)
	require.Equal(t, agentsim.FlushResult{Batches: 1, Acked: 9, AckedSeq: 50}, flushed)

	copies := recordsBySeq(t, rawEnvelopes(t, id.AgentID))
	for seq := int64(42); seq <= 44; seq++ {
		require.Len(t, copies[seq], 2, "số %d: bản trước khi Gateway dừng và bản gửi lại", seq)
		require.Equal(t, copies[seq][0], copies[seq][1], "số %d: bản sao phải giữ nhóm, tên Máy, giờ nhận và byte", seq)
		require.Equal(t, items[seq-1], copies[seq][0].element)
	}
	for seq := int64(45); seq <= 50; seq++ {
		require.Len(t, copies[seq], 1, "số %d", seq)
		require.Equal(t, items[seq-1], copies[seq][0].element)
	}
	logical := 0
	for seq := int64(42); seq <= 50; seq++ {
		if len(copies[seq]) > 0 {
			logical++
		}
	}
	require.Equal(t, 9, logical, "dải 42–50 có chín bản ghi logic")
}

// Phiên bị thay thế không xác nhận được lô dù lô đã lên bus (spec nhu cầu 4;
// 06.1 ca "hai phiên cùng danh tính"; ADR 0010). Gateway A giữ chỗ 1–3, broker
// xác nhận; trước khi A commit, Agent mở phiên mới qua Gateway B. A nhận
// REPLACED và đóng phiên với lý do đó, mốc không tiến theo A: B gửi lại 1–3,
// ghi thêm một bản giống hệt lên bus rồi mới nhận Ack 3.
func TestReplacedSessionCannotAckAfterBrokerAck(t *testing.T) {
	t.Parallel()
	writer := &controlledWriter{}
	l := startLabWith(t, labOptions{rawWriter: writer.wrap})
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	items := telemetryItems(t, 1, 3)
	enqueueTelemetry(t, st, items)
	written, release := make(chan struct{}), make(chan struct{})
	writer.once(pauseAfterBroker(written, release, nil)) // Thả ra thì A đi tiếp tới CommitUplink.
	a := openSession(t, l, id, st)
	flushDone := make(chan error, 1)
	go func() {
		_, err := a.Flush(context.Background())
		flushDone <- err
	}()
	waitClosed(t, written, "broker chưa nhận lô của phiên A")

	opts := l.gatewayOptions
	opts.RawWriter = l.rawWriter
	opts.InstanceID = "test-" + t.Name() + "-b"
	addr, _ := serveLabGateway(t, opts)
	sim := l.simConfig("")
	sim.GatewayAddr = addr
	ctx, cancel := context.WithTimeout(context.Background(), sessionTimeout)
	defer cancel()
	b, err := agentsim.OpenSession(ctx, sim, id, st)
	require.NoError(t, err)
	defer b.Close()
	close(release)
	var closed *agentsim.SessionClosedError
	require.ErrorAs(t, <-flushDone, &closed)
	require.Equal(t, uplink.CloseReason_CLOSE_REASON_REPLACED, closed.Reason)

	flushed, err := b.Flush(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 3, flushed.AckedSeq)
	envelopes := rawEnvelopes(t, id.AgentID)
	require.Len(t, envelopes, 2, "B phải ghi lại 1–3: mốc không tiến theo phiên A")
	require.True(t, proto.Equal(envelopes[0], envelopes[1]), "bản ghi lại giữ nhóm, tên Máy và giờ nhận của lần giữ chỗ đầu")
}

// busRecord là một bản ghi nguồn đọc lại từ một envelope trên bus: những gì
// quyết định ID sự kiện (06.4 mục 2) cùng nhóm, tên Máy, giờ nhận và byte.
type busRecord struct {
	agentID    string // Key và agent_id của envelope.
	epoch      string // queue_epoch dạng hex.
	stream     uplink.Stream
	groupID    string
	hostname   string
	receivedAt int64  // first_received_time_unix_ms.
	element    []byte // Byte gốc của phần tử.
}

// recordsBySeq tách các envelope thành bản ghi theo số (first_seq + vị trí),
// giữ mọi bản vật lý của cùng số theo thứ tự offset.
//
// Tham số:
//   - t:         test đang chạy; payload không tách được làm test dừng.
//   - envelopes: envelope của một Agent và một luồng, đọc từ broker.
//
// Trả map số → các bản vật lý của số đó.
func recordsBySeq(t *testing.T, envelopes []*rawv1.RawUplinkBatch) map[int64][]busRecord {
	t.Helper()
	out := make(map[int64][]busRecord)
	for _, envelope := range envelopes {
		elements, err := uplinkcontract.SplitElements(envelope.GetBatch().GetPayload())
		require.NoError(t, err)
		require.Len(t, elements, int(envelope.GetBatch().GetCount()))
		for i, element := range elements {
			seq := envelope.GetBatch().GetFirstSeq() + int64(i)
			out[seq] = append(out[seq], busRecord{
				agentID: envelope.GetAgentId(), epoch: fmt.Sprintf("%x", envelope.GetQueueEpoch()),
				stream: envelope.GetBatch().GetStream(), groupID: envelope.GetGroupId(), hostname: envelope.GetHostname(),
				receivedAt: envelope.GetFirstReceivedTimeUnixMs(), element: element,
			})
		}
	}
	return out
}

// waitClosed chờ kênh ch đóng, tối đa 10 giây; quá hạn thì dừng test với
// thông báo what.
func waitClosed(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(10 * time.Second):
		t.Fatal(what)
	}
}
