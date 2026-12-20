package integration

import (
	"context"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// Hàng đợi đầy (spec Phase 2, ticket 15; 06.1 ca "Hàng đợi đầy"): mốc 41,
// Agent bỏ 42–1000 rồi gửi GapNotice 42–1000 qua Gateway thật. Khai từ 50,
// khai sai số lượng hay thiếu lý do nhận INVALID_GAP kèm số cần nhận 42 và
// không đổi gì. Khai đúng nhận Ack 1000; chi tiết Máy có đúng một khoảng
// loại 1 (959 bản ghi, lý do QUEUE_FULL); lần nhận sự kiện cuối không đổi vì
// khai báo khoảng; lô từ 1001 đi tiếp. Trên agent.events.raw chỉ có 1–41 và
// 1001: khai báo khoảng không phát sự kiện giả lên bus. Khai lại cùng khoảng
// sau đó nhận INVALID_GAP kèm số cần nhận mới.
func TestGapNoticeMovesCursorPastDroppedRecords(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	session := openSession(t, l, id, st)
	items := telemetryItems(t, 1, 1001)
	requireAck(t, sendBatch(t, session, 1, items[0:41]), 41)
	lastEvent := l.machineInstallation(t, id.AgentID).GetLastEventReceivedAt()
	require.NotNil(t, lastEvent, "lô 1–41 đặt lần nhận sự kiện cuối")

	for _, bad := range []*uplink.GapNotice{
		gapNotice(50, 1000, 951, uplink.GapReason_GAP_REASON_QUEUE_FULL),  // Không bắt đầu ở mốc + 1.
		gapNotice(42, 1000, 958, uplink.GapReason_GAP_REASON_QUEUE_FULL),  // Số lượng không khớp khoảng.
		gapNotice(42, 1000, 959, uplink.GapReason_GAP_REASON_UNSPECIFIED), // Thiếu lý do.
		gapNotice(42, 41, 0, uplink.GapReason_GAP_REASON_QUEUE_FULL),      // Số cuối trước số đầu.
	} {
		requireGapReject(t, sendGapNotice(t, session, bad), bad.GetFirstSeq(), 42)
	}
	require.Empty(t, l.receiveGaps(t, id.AgentID), "khai sai không ghi khoảng")

	requireAck(t, sendGapNotice(t, session, gapNotice(42, 1000, 959, uplink.GapReason_GAP_REASON_QUEUE_FULL)), 1000)
	installation := l.machineInstallation(t, id.AgentID)
	gap := findGap(t, installation.GetReceiveGaps(), telemetry, am.ReceiveGapKind_RECEIVE_GAP_KIND_AGENT_DROPPED)
	require.Len(t, installation.GetReceiveGaps(), 1)
	require.Equal(t, queueEpochOf(t, st), gap.GetQueueEpoch())
	require.EqualValues(t, 42, gap.GetFirstSeq())
	require.EqualValues(t, 1000, gap.GetLastSeq())
	require.EqualValues(t, 959, gap.GetDroppedRecords())
	require.Equal(t, uplink.GapReason_GAP_REASON_QUEUE_FULL, gap.GetAgentReason())
	require.NotEmpty(t, gap.GetSessionId(), "khoảng gắn phiên đã khai")
	require.NotNil(t, gap.GetRecordedAt())
	require.True(t, installation.GetLastEventReceivedAt().AsTime().Equal(lastEvent.AsTime()),
		"khai báo khoảng không đổi lần nhận sự kiện cuối: trước %v, sau %v", lastEvent.AsTime(), installation.GetLastEventReceivedAt().AsTime())

	requireAck(t, sendBatch(t, session, 1001, items[1000:1001]), 1001)
	require.True(t, l.machineInstallation(t, id.AgentID).GetLastEventReceivedAt().AsTime().After(lastEvent.AsTime()),
		"lô 1001 dời lần nhận sự kiện cuối")
	want := seqRange(1, 41)
	want[1001] = 1
	require.Equal(t, want, telemetrySeqsOnBus(t, id.AgentID, queueEpochOf(t, st)), "42–1000 không lên bus")

	// Khoảng đã ghi: khai lại thì mốc đã ở 1001, server chờ 1002.
	requireGapReject(t, sendGapNotice(t, session, gapNotice(42, 1000, 959, uplink.GapReason_GAP_REASON_QUEUE_FULL)), 42, 1002)
	require.Len(t, l.receiveGaps(t, id.AgentID), 1, "khai lại không ghi thêm khoảng")
}

// Khai báo khoảng chỉ xoá chỗ giữ trong khoảng (06.1 "Khai báo khoảng đã
// bỏ" bước 2). Lô 42–50 giữ chỗ rồi broker hết hạn chờ; Agent khai đã bỏ
// 42–45 và nhận Ack 45. Chỗ giữ 42–45 biến mất, 46–50 còn nguyên: sau khi Máy
// đổi nhóm và tên, gửi lại 46–50 vẫn mang nhóm, tên và giờ nhận của lần giữ
// chỗ đầu. 42–45 không bao giờ lên bus.
func TestGapNoticeDropsOnlyHoldsInsideRange(t *testing.T) {
	t.Parallel()
	writer := &controlledWriter{}
	l := startLabWith(t, labOptions{rawWriter: writer.wrap})
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	session := openSession(t, l, id, st)
	items := telemetryItems(t, 1, 50)
	span := func(first, last int64) [][]byte { return items[first-1 : last] }
	requireAck(t, sendBatch(t, session, 1, span(1, 41)), 41)
	writer.once(failBeforeBroker)
	require.Equal(t, uplink.RejectCode_REJECT_CODE_RETRY_LATER, sendBatch(t, session, 42, span(42, 50)).GetReject().GetCode())
	require.Equal(t, seqList(42, 50), pendingSeqs(t, id.AgentID), "lô hết hạn chờ broker để lại chỗ giữ 42–50")

	requireAck(t, sendGapNotice(t, session, gapNotice(42, 45, 4, uplink.GapReason_GAP_REASON_QUEUE_FULL)), 45)
	require.Equal(t, seqList(46, 50), pendingSeqs(t, id.AgentID), "chỉ chỗ giữ trong khoảng bị xoá")

	oldGroup, _ := moveMachine(t, l, id, st, "KT-06")
	requireAck(t, sendBatch(t, session, 46, span(46, 50)), 50)
	envelopes := rawEnvelopes(t, id.AgentID)
	require.Len(t, envelopes, 2, "1–41 và 46–50; 42–45 không lên bus")
	requireEnvelope(t, envelopes[1], id.AgentID, oldGroup, "KT-05", queueEpochOf(t, st), 46, span(46, 50))
}

// Gateway hết chỗ xử lý (06.1 "Khai báo khoảng đã bỏ" bước 1; ticket 04
// Phase 2): GapNotice lấy chỗ như một lô, nên khi hai lô của Agent khác giữ
// hết hai chỗ, GapNotice nhận ngay RETRY_LATER kèm 1 giây và không ghi gì.
// Khi có chỗ, gửi lại cùng GapNotice trên cùng phiên thì nhận Ack.
func TestGapNoticeWaitsForGatewaySlot(t *testing.T) {
	t.Parallel()
	writer := newBlockingWriter()
	l := startLabWith(t, labOptions{rawWriter: writer.wrap, maxConcurrentBatches: 2})
	token := l.createToken(t, 3)
	t.Cleanup(writer.release) // Test dừng giữa chừng thì không giữ Gateway tới hết hạn ghi.

	// Agent khai báo khoảng chưa gửi lô nào (mốc 0): khoảng đúng bắt đầu ở 1,
	// nên không cần ghi bus trước khi hai Agent kia chiếm chỗ.
	id, st := enrolledAgent(t, l, token)
	session := openSession(t, l, id, st)

	replies := make(chan *uplink.GatewayFrame, 2)
	items := telemetryItems(t, 1, 3)
	for range 2 {
		otherID, otherState := enrolledAgent(t, l, token)
		other := openSession(t, l, otherID, otherState)
		frame := batchFrame(1, uint32(len(items)), mustPayload(t, items)) // #nosec G115 -- 3 bản ghi
		go func() {
			reply, err := other.Send(frame)
			if err != nil {
				reply = nil // Lỗi phiên: kênh nhận nil, kiểm Ack bên dưới báo đỏ.
			}
			replies <- reply
		}()
	}
	writer.waitEntered(t, 2)

	gap := gapNotice(1, 1000, 1000, uplink.GapReason_GAP_REASON_QUEUE_FULL)
	reply := sendGapNotice(t, session, gap)
	requireReject(t, reply, uplink.RejectCode_REJECT_CODE_RETRY_LATER, 1)
	require.EqualValues(t, 1000, reply.GetReject().GetRetryAfterMs(), "quá tải hẹn tối thiểu 1 giây")
	require.Empty(t, l.receiveGaps(t, id.AgentID), "hết chỗ thì chưa gọi Agent Management")

	writer.release()
	for range 2 {
		requireAck(t, <-replies, 3)
	}
	requireAck(t, sendGapNotice(t, session, gap), 1000)
	require.Len(t, l.receiveGaps(t, id.AgentID), 1)
}

// DeclareGap gọi thẳng bằng danh tính Gateway (06.1 "Khai báo khoảng đã
// bỏ" và "Khi hết số"): luồng có mốc MaxInt64 thì không còn số kế tiếp, khai
// báo nào cũng nhận INVALID_GAP kèm expected_seq 0 và mốc không đổi. Epoch
// không còn là hàng đợi của mốc thì RESERVATION_MISMATCH. Phiên đã bị phiên
// khác thay thì PERMISSION_DENIED REPLACED, như ReserveUplink. Không lần gọi
// sai nào ghi khoảng loại 1.
func TestDeclareGapChecksSessionEpochAndExhaustedStream(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	epoch := queueEpochOf(t, st)
	scan := uplink.Stream_STREAM_SCAN
	a := l.asGateway(t, "gateway-a", id, epoch)
	_, err := a.open(&uplink.Cursor{Stream: scan, AckedSeq: math.MaxInt64})
	require.NoError(t, err)

	exhausted := &uplink.GapNotice{Stream: scan, FirstSeq: math.MaxInt64, LastSeq: math.MaxInt64, DroppedRecords: 1, Reason: uplink.GapReason_GAP_REASON_QUEUE_FULL}
	out, err := a.declare(exhausted)
	require.NoError(t, err)
	require.Nil(t, out.GetReceived(), "luồng hết số không nhận khoảng")
	require.Zero(t, out.GetExpectedSeq(), "hết số thì không có số kế tiếp")

	gap := gapNotice(1, 10, 10, uplink.GapReason_GAP_REASON_QUEUE_FULL)
	stale := *a
	stale.epoch = newQueueEpoch() // Cùng phiên nhưng epoch không phải hàng đợi của mốc.
	_, err = stale.declare(gap)
	requireUplinkReason(t, err, codes.FailedPrecondition, am.UplinkErrorReason_UPLINK_ERROR_REASON_RESERVATION_MISMATCH)

	b := l.asGateway(t, "gateway-b", id, epoch)
	_, err = b.open()
	require.NoError(t, err)
	_, err = a.declare(gap)
	requireUplinkReason(t, err, codes.PermissionDenied, am.UplinkErrorReason_UPLINK_ERROR_REASON_REPLACED)
	for _, recorded := range l.receiveGaps(t, id.AgentID) {
		require.NotEqual(t, am.ReceiveGapKind_RECEIVE_GAP_KIND_AGENT_DROPPED, recorded.GetKind(), "lần gọi sai đã ghi khoảng loại 1")
	}

	declared, err := b.declare(gap)
	require.NoError(t, err)
	require.EqualValues(t, 10, declared.GetReceived().GetAckedSeq(), "phiên hiện hành khai được khoảng")
}

// declare gọi DeclareGap cho phiên open đã cấp. Trả kết quả và lỗi gRPC
// nguyên văn.
func (g *gatewayCaller) declare(gap *uplink.GapNotice) (*am.DeclareGapResponse, error) {
	g.t.Helper()
	return g.client.DeclareGap(context.Background(), &am.DeclareGapRequest{
		GatewayInstanceId: g.instance, Session: g.session, QueueEpoch: g.epoch, Gap: gap,
	})
}

// pendingSeqs đọc số của các chỗ giữ (agent_receive_pending) của Agent theo
// thứ tự tăng dần, bằng quyền chủ database của Agent Management. Không có
// RPC nào trả chỗ giữ, nên test đọc thẳng bảng để kiểm phần "chỉ xoá chỗ giữ
// trong khoảng" của 06.1.
func pendingSeqs(t *testing.T, agentID string) []int64 {
	t.Helper()
	rows, err := managementOwnerDB.QueryContext(t.Context(),
		`SELECT record_seq FROM agent_receive_pending WHERE agent_id = $1 ORDER BY record_seq`, agentID)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var seqs []int64
	for rows.Next() {
		var seq int64
		require.NoError(t, rows.Scan(&seq))
		seqs = append(seqs, seq)
	}
	require.NoError(t, rows.Err())
	return seqs
}

// seqList trả các số first..last theo thứ tự, làm giá trị mong đợi.
func seqList(first, last int64) []int64 {
	out := make([]int64, 0, last-first+1)
	for seq := first; seq <= last; seq++ {
		out = append(out, seq)
	}
	return out
}

// gapNotice dựng GapNotice telemetry first..last.
//
// Tham số:
//   - first, last: hai đầu khoảng Agent khai đã bỏ.
//   - dropped:     số bản ghi Agent khai, đúng thì bằng last − first + 1.
//   - reason:      lý do Agent khai.
func gapNotice(first, last int64, dropped uint64, reason uplink.GapReason) *uplink.GapNotice {
	return &uplink.GapNotice{Stream: telemetry, FirstSeq: first, LastSeq: last, DroppedRecords: dropped, Reason: reason}
}

// sendGapNotice gửi gap trên phiên đang mở và chờ trả lời.
//
// Trả frame Gateway trả (Ack hoặc Reject); test dừng khi phiên lỗi.
func sendGapNotice(t *testing.T, session *agentsim.Session, gap *uplink.GapNotice) *uplink.GatewayFrame {
	t.Helper()
	reply, err := session.Send(&uplink.AgentFrame{Body: &uplink.AgentFrame_GapNotice{GapNotice: gap}})
	require.NoError(t, err)
	return reply
}

// requireGapReject kiểm reply là Reject INVALID_GAP của luồng telemetry cho
// khai báo bắt đầu ở first, kèm số server chờ expected.
func requireGapReject(t *testing.T, reply *uplink.GatewayFrame, first, expected int64) {
	t.Helper()
	requireReject(t, reply, uplink.RejectCode_REJECT_CODE_INVALID_GAP, first)
	require.Equal(t, expected, reply.GetReject().GetExpectedSeq(), "số server chờ")
}
