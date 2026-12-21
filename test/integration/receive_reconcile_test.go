package integration

import (
	"context"
	"crypto/tls"
	"math"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// Các ca của bảng "Mở phiên và đối chiếu mốc" (06.1; spec Phase 2, ticket
// 03). Mỗi ca kiểm mốc Agent Management trả cho HelloResult và khoảng mất đã
// ghi, đọc qua chi tiết Máy của Agent Management (LLD 9.1 mục 5.1).

// Chưa có hàng tiến độ: Agent Management nhận mốc N Agent báo cho epoch của
// Hello. N dương thì ghi khoảng loại 3 từ 1 tới N, gắn phiên vừa mở; N bằng 0
// (báo rõ hay không báo) không tạo khoảng rỗng.
func TestOpenSessionWithoutCursorTakesAgentCursor(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	epoch := queueEpochOf(t, st)
	gw := l.asGateway(t, "gateway-a", id, epoch)

	out, err := gw.open(
		&uplink.Cursor{Stream: uplink.Stream_STREAM_TELEMETRY, AckedSeq: 7},
		&uplink.Cursor{Stream: uplink.Stream_STREAM_ALERT, AckedSeq: 0},
	)
	require.NoError(t, err)
	requireCursors(t, out.GetReceived(), 7, 0, 0, 0, 0)

	gaps := l.receiveGaps(t, id.AgentID)
	require.Len(t, gaps, 1)
	requireGap(t, gaps[0], wantGap{
		stream: telemetry, kind: am.ReceiveGapKind_RECEIVE_GAP_KIND_SERVER_BEHIND,
		epoch: epoch, first: 1, last: 7, session: out.GetSessionId(),
	})
}

// Epoch khác epoch đang lưu: mỗi luồng ghi khoảng loại 2 từ mốc cũ + 1 cho
// epoch cũ (không biết số cuối), xoá chỗ giữ của epoch cũ rồi nhận mốc N của
// epoch mới; N dương thì thêm khoảng loại 3 cho 1–N (Q49). Mốc cũ MaxInt64
// không sinh khoảng loại 2 và không cộng tràn; MaxInt64 − 1 sinh khoảng bắt
// đầu đúng ở MaxInt64. Mở lại cùng epoch mới không ghi thêm khoảng nào.
func TestOpenSessionWithNewQueueEpoch(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	epochA := queueEpochOf(t, st)
	a := l.asGateway(t, "gateway-a", id, epochA)
	_, err := a.open(
		&uplink.Cursor{Stream: uplink.Stream_STREAM_SCAN, AckedSeq: math.MaxInt64},
		&uplink.Cursor{Stream: uplink.Stream_STREAM_STATUS, AckedSeq: math.MaxInt64 - 1},
	)
	require.NoError(t, err)
	prints := fingerprints("epoch-a", 1, 44)
	_, err = a.reserve(telemetry, 1, prints)
	require.NoError(t, err)
	_, err = a.commit(telemetry, 1, prints[:43])
	require.NoError(t, err)
	// 44 còn giữ chỗ cho epoch A khi Agent đổi hàng đợi.

	epochB := newQueueEpoch()
	b := l.asGateway(t, "gateway-b", id, epochB)
	out, err := b.open(&uplink.Cursor{Stream: uplink.Stream_STREAM_ALERT, AckedSeq: 5})
	require.NoError(t, err)
	requireCursors(t, out.GetReceived(), 0, 5, 0, 0, 0)

	session := out.GetSessionId()
	queueRecreated := am.ReceiveGapKind_RECEIVE_GAP_KIND_QUEUE_RECREATED
	serverBehind := am.ReceiveGapKind_RECEIVE_GAP_KIND_SERVER_BEHIND
	gaps := l.receiveGaps(t, id.AgentID)
	require.Len(t, gaps, 7, "hai khoảng loại 3 khi mở bằng A, năm khoảng khi mở bằng B")
	requireGap(t, findGap(t, gaps, telemetry, queueRecreated), wantGap{stream: telemetry, kind: queueRecreated, epoch: epochA, first: 44, session: session})
	requireGap(t, findGap(t, gaps, uplink.Stream_STREAM_ALERT, queueRecreated),
		wantGap{stream: uplink.Stream_STREAM_ALERT, kind: queueRecreated, epoch: epochA, first: 1, session: session})
	requireGap(t, findGap(t, gaps, uplink.Stream_STREAM_ALERT, serverBehind),
		wantGap{stream: uplink.Stream_STREAM_ALERT, kind: serverBehind, epoch: epochB, first: 1, last: 5, session: session})
	requireGap(t, findGap(t, gaps, uplink.Stream_STREAM_STATUS, queueRecreated),
		wantGap{stream: uplink.Stream_STREAM_STATUS, kind: queueRecreated, epoch: epochA, first: math.MaxInt64, session: session})
	requireGap(t, findGap(t, gaps, uplink.Stream_STREAM_COMMAND_RESULT, queueRecreated),
		wantGap{stream: uplink.Stream_STREAM_COMMAND_RESULT, kind: queueRecreated, epoch: epochA, first: 1, session: session})
	// SCAN có mốc cũ MaxInt64: không còn số nào có thể mất sau mốc.
	require.Nil(t, lookupGap(gaps, uplink.Stream_STREAM_SCAN, queueRecreated))

	// Chỗ giữ 44 của A đã bỏ: B giữ chỗ và xác nhận từ 1 với nội dung mới.
	newPrints := fingerprints("epoch-b", 1, 2)
	reserved, err := b.reserve(telemetry, 1, newPrints)
	require.NoError(t, err)
	require.Len(t, reserved.GetReservation().GetRuns(), 1)
	committed, err := b.commit(telemetry, 1, newPrints)
	require.NoError(t, err)
	require.EqualValues(t, 2, committed.GetReceived().GetAckedSeq())

	// Mở lại bằng B với mốc Agent đúng bằng mốc server: không có khoảng mới.
	again, err := l.asGateway(t, "gateway-c", id, epochB).open(
		&uplink.Cursor{Stream: telemetry, AckedSeq: 2},
		&uplink.Cursor{Stream: uplink.Stream_STREAM_ALERT, AckedSeq: 5},
	)
	require.NoError(t, err)
	requireCursors(t, again.GetReceived(), 2, 5, 0, 0, 0)
	require.Len(t, l.receiveGaps(t, id.AgentID), 7)
}

// Cùng epoch: mốc Agent không cao hơn mốc server thì giữ mốc server, không
// ghi khoảng (Agent mất Ack trước đó). Mốc Agent cao hơn thì ghi khoảng loại 3
// từ mốc server + 1 tới N và nhận N; chỉ chỗ giữ tới N được giải phóng, chỗ
// giữ sau N còn nhóm, tên Máy, giờ nhận và nội dung của lần giữ chỗ đầu.
func TestOpenSessionSameQueueEpoch(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	epoch := queueEpochOf(t, st)
	a := l.asGateway(t, "gateway-a", id, epoch)
	_, err := a.open()
	require.NoError(t, err)
	prints := fingerprints("same", 1, 6)
	first, err := a.reserve(telemetry, 1, prints)
	require.NoError(t, err)
	_, err = a.commit(telemetry, 1, prints[:3])
	require.NoError(t, err)

	lower, err := l.asGateway(t, "gateway-b", id, epoch).open(&uplink.Cursor{Stream: telemetry, AckedSeq: 2})
	require.NoError(t, err)
	requireCursors(t, lower.GetReceived(), 3, 0, 0, 0, 0)
	require.Empty(t, l.receiveGaps(t, id.AgentID))

	c := l.asGateway(t, "gateway-c", id, epoch)
	higher, err := c.open(&uplink.Cursor{Stream: telemetry, AckedSeq: 5})
	require.NoError(t, err)
	requireCursors(t, higher.GetReceived(), 5, 0, 0, 0, 0)
	gaps := l.receiveGaps(t, id.AgentID)
	require.Len(t, gaps, 1)
	requireGap(t, gaps[0], wantGap{
		stream: telemetry, kind: am.ReceiveGapKind_RECEIVE_GAP_KIND_SERVER_BEHIND,
		epoch: epoch, first: 4, last: 5, session: higher.GetSessionId(),
	})

	// Chỗ giữ 6 còn nguyên: nội dung khác bị SEQ_CONFLICT, cùng nội dung giữ
	// giờ nhận của lần giữ chỗ đầu.
	conflict, err := c.reserve(telemetry, 6, fingerprints("khac", 6, 6))
	require.NoError(t, err)
	require.EqualValues(t, 6, conflict.GetConflictSeq())
	again, err := c.reserve(telemetry, 4, prints[3:6])
	require.NoError(t, err)
	runs := again.GetReservation().GetRuns()
	require.Len(t, runs, 1)
	require.EqualValues(t, 6, runs[0].GetFirstSeq())
	require.Equal(t, first.GetReservation().GetRuns()[0].GetReceivedAtUnixMs(), runs[0].GetReceivedAtUnixMs())
}

// HelloResult qua Gateway mang mốc Agent Management chọn sau đối chiếu: Agent
// đã nhận Ack 3 cho KT-05, PostgreSQL lùi về mốc 1 (giả lập khôi phục bản sao
// lưu cũ), Agent mở phiên lại thì nhận mốc 3, không kẹt ở SEQ_GAP, và chi
// tiết Máy có khoảng loại 3 cho 2–3 (06.1 ca "Khôi phục PostgreSQL về bản sao
// lưu cũ").
func TestHelloResultAfterServerCursorWentBack(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	enqueueKT05(t, st)
	session := openSession(t, l, id, st)
	flushed, err := session.Flush(t.Context())
	require.NoError(t, err)
	require.EqualValues(t, 3, flushed.AckedSeq)
	session.Close()
	// Dựng tiền điều kiện: mốc server lùi như sau khi khôi phục bản sao lưu.
	_, err = managementOwnerDB.ExecContext(t.Context(),
		`UPDATE agent_receive_cursor SET acked_seq = 1 WHERE agent_id = $1 AND stream = $2`, id.AgentID, int32(telemetry))
	require.NoError(t, err)

	require.EqualValues(t, 3, helloTelemetry(t, l, id, st))
	gaps := l.receiveGaps(t, id.AgentID)
	require.Len(t, gaps, 1)
	got := gaps[0]
	require.Equal(t, am.ReceiveGapKind_RECEIVE_GAP_KIND_SERVER_BEHIND, got.GetKind())
	require.Equal(t, telemetry, got.GetStream())
	require.Equal(t, queueEpochOf(t, st), got.GetQueueEpoch())
	require.EqualValues(t, 2, got.GetFirstSeq())
	require.EqualValues(t, 3, got.GetLastSeq())
}

// Hàng đợi đã nghỉ (06.1, người dùng chốt 19/12/2026): A có mốc 43 và 44 đã
// giữ chỗ cho nhóm cũ; Agent chuyển sang B, Máy chuyển nhóm, rồi bản sao ảnh
// đĩa gửi lại A với mốc 43 và với mốc 30. Cả hai lần nhận QUEUE_EPOCH_RETIRED
// và không gì đổi: phiên B vẫn ghi được, mốc và khoảng mất giữ nguyên, không
// lời gọi nào giữ chỗ được cho A nữa.
func TestOpenSessionRejectsRetiredQueueEpoch(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	epochA := queueEpochOf(t, st)
	a := l.asGateway(t, "gateway-a", id, epochA)
	_, err := a.open()
	require.NoError(t, err)
	printsA := fingerprints("hang-doi-a", 1, 44)
	_, err = a.reserve(telemetry, 1, printsA)
	require.NoError(t, err)
	_, err = a.commit(telemetry, 1, printsA[:43])
	require.NoError(t, err)

	epochB := newQueueEpoch()
	b := l.asGateway(t, "gateway-b", id, epochB)
	_, err = b.open()
	require.NoError(t, err)
	printsB := fingerprints("hang-doi-b", 1, 4)
	_, err = b.reserve(telemetry, 1, printsB[:2])
	require.NoError(t, err)
	_, err = b.commit(telemetry, 1, printsB[:2])
	require.NoError(t, err)
	gapsBefore := l.receiveGaps(t, id.AgentID)
	moveAgentToNewGroup(t, id.AgentID)

	for _, acked := range []int64{43, 30} {
		_, err := l.asGateway(t, "gateway-anh-dia", id, epochA).open(&uplink.Cursor{Stream: telemetry, AckedSeq: acked})
		require.Equal(t, codes.PermissionDenied, status.Code(err), "mốc %d: lỗi %v", acked, err)
		reason, ok := agentmanagementcontract.OpenSessionReason(err)
		require.True(t, ok, "lỗi %v không mang OpenSessionErrorReason", err)
		require.Equal(t, am.OpenSessionErrorReason_OPEN_SESSION_ERROR_REASON_QUEUE_EPOCH_RETIRED, reason)
	}

	// Khoảng mất không đổi, kể cả giờ ghi.
	gapsAfter := l.receiveGaps(t, id.AgentID)
	require.Len(t, gapsAfter, len(gapsBefore))
	for i := range gapsBefore {
		require.True(t, proto.Equal(gapsBefore[i], gapsAfter[i]), "khoảng %d đổi sau khi từ chối A", i)
	}
	// Không giữ chỗ được cho A, kể cả qua phiên đang mở.
	asA := *b
	asA.epoch = epochA
	_, err = asA.reserve(telemetry, 44, printsA[43:44])
	requireUplinkReason(t, err, codes.FailedPrecondition, am.UplinkErrorReason_UPLINK_ERROR_REASON_RESERVATION_MISMATCH)
	// Phiên B vẫn là phiên hiện hành và ghi tiếp được từ mốc 2.
	_, err = b.reserve(telemetry, 3, printsB[2:4])
	require.NoError(t, err)
	committed, err := b.commit(telemetry, 3, printsB[2:4])
	require.NoError(t, err)
	require.EqualValues(t, 4, committed.GetReceived().GetAckedSeq())
	again, err := l.asGateway(t, "gateway-c", id, epochB).open(&uplink.Cursor{Stream: telemetry, AckedSeq: 4})
	require.NoError(t, err)
	requireCursors(t, again.GetReceived(), 4, 0, 0, 0, 0)
	require.Len(t, l.receiveGaps(t, id.AgentID), len(gapsBefore))
}

// Qua Gateway thật: Hello mang hàng đợi đã nghỉ nhận SessionClosed
// QUEUE_EPOCH_RETIRED, không kèm retry_after_ms (Agent tự chờ theo lịch thử
// lại có jitter, 06.1). Hello có last_seen_ack sai khuôn dạng (mốc âm, một
// luồng báo hai lần) bị đóng PROTOCOL_ERROR trước khi tới Agent Management.
func TestGatewayClosesSessionForRetiredOrMalformedHello(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	retired := newQueueEpoch()
	_, err := l.asGateway(t, "gateway-cu", id, retired).open()
	require.NoError(t, err)
	// Agent mở phiên bằng hàng đợi của tệp trạng thái: hàng đợi kia nghỉ.
	openSession(t, l, id, st).Close()

	hello := func(epoch []byte, acks ...*uplink.Cursor) *uplink.Hello {
		return &uplink.Hello{
			InstallId: id.InstallID, MachineGuid: l.storedAgent(t, id.AgentID).machineGUID,
			QueueEpoch: epoch, LastSeenAck: acks,
		}
	}
	closed := rawHello(t, l, id, hello(retired)).GetSessionClosed()
	require.Equal(t, uplink.CloseReason_CLOSE_REASON_QUEUE_EPOCH_RETIRED, closed.GetReason())
	require.Zero(t, closed.GetRetryAfterMs())

	current := queueEpochOf(t, st)
	for name, acks := range map[string][]*uplink.Cursor{
		"mốc âm":      {{Stream: telemetry, AckedSeq: -1}},
		"báo hai lần": {{Stream: telemetry, AckedSeq: 1}, {Stream: telemetry, AckedSeq: 2}},
	} {
		closed := rawHello(t, l, id, hello(current, acks...)).GetSessionClosed()
		require.Equal(t, uplink.CloseReason_CLOSE_REASON_PROTOCOL_ERROR, closed.GetReason(), name)
	}
}

// rawHello mở stream mTLS bằng chứng chỉ của id, gửi Hello h nguyên văn rồi
// trả frame đầu Gateway gửi lại; dùng cho Hello mà agentsim không bao giờ tạo.
func rawHello(t *testing.T, l *lab, id agentsim.Identity, h *uplink.Hello) *uplink.GatewayFrame {
	t.Helper()
	conn, err := grpc.NewClient(l.gatewayAddr, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
		RootCAs: l.caPool, ServerName: "localhost", MinVersion: tls.VersionTLS13,
		Certificates: []tls.Certificate{id.TLSCertificate()},
	})))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), sessionTimeout)
	defer cancel()
	stream, err := uplink.NewAgentSessionClient(conn).Connect(ctx)
	require.NoError(t, err)
	require.NoError(t, stream.Send(&uplink.AgentFrame{Body: &uplink.AgentFrame_Hello{Hello: h}}))
	frame, err := stream.Recv()
	require.NoError(t, err)
	return frame
}

// moveAgentToNewGroup chuyển Agent agentID sang một nhóm mới, như Administrator
// chuyển Máy sang nhóm khác. Dùng role migration và trả ID nhóm mới.
func moveAgentToNewGroup(t *testing.T, agentID string) string {
	t.Helper()
	group := uuid.New()
	_, err := managementOwnerDB.ExecContext(t.Context(), `INSERT INTO agent_group (group_id, name) VALUES ($1, $2)`, group, group.String())
	require.NoError(t, err)
	_, err = managementOwnerDB.ExecContext(t.Context(), `UPDATE agent SET group_id = $2 WHERE agent_id = $1`, agentID, group)
	require.NoError(t, err)
	return group.String()
}

// lookupGap tìm khoảng loại kind của luồng stream trong gaps; nil khi không có.
func lookupGap(gaps []*am.ReceiveGap, stream uplink.Stream, kind am.ReceiveGapKind) *am.ReceiveGap {
	for _, gap := range gaps {
		if gap.GetStream() == stream && gap.GetKind() == kind {
			return gap
		}
	}
	return nil
}

// findGap như lookupGap nhưng dừng test khi không có hoặc có hơn một khoảng.
func findGap(t *testing.T, gaps []*am.ReceiveGap, stream uplink.Stream, kind am.ReceiveGapKind) *am.ReceiveGap {
	t.Helper()
	var found []*am.ReceiveGap
	for _, gap := range gaps {
		if gap.GetStream() == stream && gap.GetKind() == kind {
			found = append(found, gap)
		}
	}
	require.Len(t, found, 1, "khoảng %s của luồng %s", kind, stream)
	return found[0]
}

// wantGap là khoảng mất mong đợi trong chi tiết Máy.
type wantGap struct {
	stream      uplink.Stream     // Luồng có khoảng.
	kind        am.ReceiveGapKind // Loại khoảng.
	epoch       []byte            // Hàng đợi chứa khoảng.
	first, last int64             // Hai đầu khoảng; last 0 là chưa biết.
	session     string            // Phiên mở đã ghi khoảng.
}

// requireGap kiểm got khớp want. Khoảng do mở phiên ghi không có lý do và
// số bản ghi của Agent (chỉ GapNotice loại 1 có).
func requireGap(t *testing.T, got *am.ReceiveGap, want wantGap) {
	t.Helper()
	require.Equal(t, want.stream, got.GetStream(), "luồng")
	require.Equal(t, want.kind, got.GetKind(), "loại")
	require.Equal(t, want.epoch, got.GetQueueEpoch(), "epoch")
	require.Equal(t, want.first, got.GetFirstSeq(), "số đầu")
	require.Equal(t, want.last, got.GetLastSeq(), "số cuối")
	require.Zero(t, got.GetDroppedRecords(), "số bản ghi Agent báo bỏ")
	require.Equal(t, uplink.GapReason_GAP_REASON_UNSPECIFIED, got.GetAgentReason(), "lý do của Agent")
	require.Equal(t, want.session, got.GetSessionId(), "phiên ghi khoảng")
	require.NotNil(t, got.GetRecordedAt(), "giờ ghi")
}

// receiveGaps đọc khoảng mất của bản cài agentID qua chi tiết Máy của Agent
// Management, bằng danh tính API Gateway và quyền Administrator mọi nhóm.
//
// Trả khoảng của đúng bản cài, mới ghi trước; dừng test khi không đọc được.
func (l *lab) receiveGaps(t *testing.T, agentID string) []*am.ReceiveGap {
	t.Helper()
	return l.machineInstallation(t, agentID).GetReceiveGaps()
}

// machineInstallation đọc bản cài bằng GetMachine và quyền Administrator mọi
// nhóm. agentID chọn bản cài thực; không đọc được chi tiết thì dừng test.
func (l *lab) machineInstallation(t *testing.T, agentID string) *am.MachineInstallation {
	t.Helper()
	var machineID string
	// Machine ID chỉ là khoá tra chi tiết; hành vi kiểm qua GetMachine.
	require.NoError(t, sharedDB.QueryRowContext(t.Context(), `SELECT machine_id FROM agent WHERE agent_id = $1`, agentID).Scan(&machineID))
	client, actor := pendingAdmin(t, l)
	detail, err := client.GetMachine(t.Context(), &am.GetMachineRequest{Actor: actor, MachineId: machineID})
	require.NoError(t, err)
	for _, installation := range detail.GetInstallations() {
		if installation.GetAgentId() == agentID {
			return installation
		}
	}
	t.Fatalf("chi tiết Máy không có bản cài %s", agentID)
	return nil
}
