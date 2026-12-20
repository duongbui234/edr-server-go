package integration

import (
	"testing"

	"github.com/stretchr/testify/require"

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
