package integration

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Agent Management quyết định mốc trong HelloResult (ADR 0010): Agent mới
// nhận mốc 0 cho cả năm luồng theo epoch của Hello, qua hợp đồng nội bộ lẫn
// qua Gateway. Mốc Agent báo cao hơn vẫn bị bỏ qua như Phase 1; đối chiếu
// mốc lùi thuộc ticket 03 (06.1 "Mở phiên và đối chiếu mốc").
func TestOpenSessionReturnsReceiveCursors(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	gw := l.asGateway(t, "gateway-a", id, queueEpochOf(t, st))

	out, err := gw.open(&uplink.Cursor{Stream: uplink.Stream_STREAM_TELEMETRY, AckedSeq: 7})
	require.NoError(t, err)
	requireCursors(t, out.GetReceived(), 0, 0, 0, 0, 0)

	session := openSession(t, l, id, st)
	requireCursors(t, session.Hello.GetReceived(), 0, 0, 0, 0, 0)
}

// Mốc trong Ack là mốc Agent Management đã commit: KT-05 nhận Ack 3 qua
// Gateway, rồi một Gateway khác mở phiên cùng hàng đợi và thấy mốc 3 (ADR
// 0010: Gateway không giữ bản sao có quyền quyết định mốc).
func TestAckedCursorIsOwnedByAgentManagement(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	enqueueKT05(t, st)
	session := openSession(t, l, id, st)
	flushed, err := session.Flush(context.Background())
	require.NoError(t, err)
	require.Equal(t, agentsim.FlushResult{Batches: 1, Acked: 3, AckedSeq: 3}, flushed)
	session.Close()

	out, err := l.asGateway(t, "gateway-b", id, queueEpochOf(t, st)).open()
	require.NoError(t, err)
	requireCursors(t, out.GetReceived(), 3, 0, 0, 0, 0)
}

// Gateway chưa nâng cấp không gửi queue_epoch nên không mở được phiên, để
// chỉ Agent Management quyết định mốc sau nâng cấp (ADR 0010, Q14).
func TestOpenSessionRequiresQueueEpoch(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, _ := enrolledAgent(t, l, l.createToken(t, 1))
	_, err := l.asGateway(t, "gateway-cu", id, nil).open()
	require.Equal(t, codes.InvalidArgument, status.Code(err))
}

// telemetry: luồng dùng trong các ca giữ chỗ dưới đây.
const telemetry = uplink.Stream_STREAM_TELEMETRY

// Hai Gateway (06.1 "Trình tự ghi lô" bước 4, ticket 01 mục 6): A giữ chỗ
// 1–3, B mở phiên mới cho cùng Agent, A xác nhận thì nhận REPLACED và mốc
// không dời theo phiên A. B giữ chỗ lại cùng nội dung bắt đầu từ 1 (mốc vẫn
// 0), giữ giờ nhận của lần giữ chỗ đầu, rồi xác nhận được.
func TestReplacedSessionCannotCommit(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	epoch := queueEpochOf(t, st)
	prints := fingerprints("race", 1, 3)

	a := l.asGateway(t, "gateway-a", id, epoch)
	_, err := a.open()
	require.NoError(t, err)
	reservedA, err := a.reserve(telemetry, 1, prints)
	require.NoError(t, err)
	runsA := reservedA.GetReservation().GetRuns()
	require.Len(t, runsA, 1)

	b := l.asGateway(t, "gateway-b", id, epoch)
	opened, err := b.open()
	require.NoError(t, err)
	requireCursors(t, opened.GetReceived(), 0, 0, 0, 0, 0)

	_, err = a.commit(telemetry, 1, prints)
	requireUplinkReason(t, err, codes.PermissionDenied, am.UplinkErrorReason_UPLINK_ERROR_REASON_REPLACED)
	_, err = a.reserve(telemetry, 1, prints)
	requireUplinkReason(t, err, codes.PermissionDenied, am.UplinkErrorReason_UPLINK_ERROR_REASON_REPLACED)

	reservedB, err := b.reserve(telemetry, 1, prints)
	require.NoError(t, err)
	require.Len(t, reservedB.GetReservation().GetRuns(), 1)
	runB := reservedB.GetReservation().GetRuns()[0]
	require.EqualValues(t, 1, runB.GetFirstSeq(), "mốc đã dời theo phiên A")
	require.Equal(t, runsA[0].GetReceivedAtUnixMs(), runB.GetReceivedAtUnixMs(), "gửi lại phải giữ giờ nhận đầu")
	committed, err := b.commit(telemetry, 1, prints)
	require.NoError(t, err)
	require.EqualValues(t, 3, committed.GetReceived().GetAckedSeq())
}

// 06.1 "Trình tự ghi lô" bước 5: giữ 42–44, xác nhận tới 43, Máy đổi nhóm
// và tên, gửi lại 43–50. Kết quả giữ chỗ cho 44 thông tin cũ và 45–50 thông
// tin mới, mỗi phần một khoảng; 43 đã xác nhận nên bị bỏ.
func TestReservationKeepsFirstReceivedInfo(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	gw := l.asGateway(t, "gateway-a", id, queueEpochOf(t, st))
	_, err := gw.open()
	require.NoError(t, err)
	prints := fingerprints("runs", 1, 50)
	span := func(first, last int64) [][]byte { return prints[first-1 : last] }

	_, err = gw.reserve(telemetry, 1, span(1, 41))
	require.NoError(t, err)
	_, err = gw.commit(telemetry, 1, span(1, 41))
	require.NoError(t, err)
	first, err := gw.reserve(telemetry, 42, span(42, 44))
	require.NoError(t, err)
	require.Len(t, first.GetReservation().GetRuns(), 1)
	old := first.GetReservation().GetRuns()[0]
	require.Equal(t, "KT-05", old.GetHostname()) // Tên agent giả lập khai lúc Enroll.
	committed, err := gw.commit(telemetry, 42, span(42, 43))
	require.NoError(t, err)
	require.EqualValues(t, 43, committed.GetReceived().GetAckedSeq())

	// Admin chuyển Máy sang nhóm khác và Agent đổi tên (tên có khoảng trắng
	// hai đầu như hồ sơ cũ có thể có).
	newGroup := uuid.New()
	_, err = managementOwnerDB.ExecContext(context.Background(), `INSERT INTO agent_group (group_id, name) VALUES ($1, $2)`, newGroup, newGroup.String())
	require.NoError(t, err)
	_, err = managementOwnerDB.ExecContext(context.Background(),
		`UPDATE agent SET group_id = $2, hostname = ' PC-MOI ' WHERE agent_id = $1`, id.AgentID, newGroup)
	require.NoError(t, err)

	second, err := gw.reserve(telemetry, 43, span(43, 50))
	require.NoError(t, err)
	runs := second.GetReservation().GetRuns()
	require.Len(t, runs, 2)
	require.EqualValues(t, 44, runs[0].GetFirstSeq())
	require.EqualValues(t, 44, runs[0].GetLastSeq())
	require.Equal(t, old.GetGroupId(), runs[0].GetGroupId())
	require.Equal(t, old.GetHostname(), runs[0].GetHostname())
	require.Equal(t, old.GetReceivedAtUnixMs(), runs[0].GetReceivedAtUnixMs())
	require.EqualValues(t, 45, runs[1].GetFirstSeq())
	require.EqualValues(t, 50, runs[1].GetLastSeq())
	require.Equal(t, newGroup.String(), runs[1].GetGroupId())
	require.Equal(t, "PC-MOI", runs[1].GetHostname())
	require.NotEqual(t, old.GetGroupId(), runs[1].GetGroupId())

	committed, err = gw.commit(telemetry, 44, span(44, 50))
	require.NoError(t, err)
	require.EqualValues(t, 50, committed.GetReceived().GetAckedSeq())
}

// Tên Máy rỗng hoặc chỉ có khoảng trắng (kể cả khoảng trắng Unicode) được
// giữ chỗ là "" để hiện "Chưa biết" (Q41); mỗi lần giữ chỗ dùng một luồng
// riêng để có số mới.
func TestReservationBlankHostname(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	gw := l.asGateway(t, "gateway-a", id, queueEpochOf(t, st))
	_, err := gw.open()
	require.NoError(t, err)
	for stream, hostname := range map[uplink.Stream]string{
		uplink.Stream_STREAM_ALERT: "",
		uplink.Stream_STREAM_SCAN:  " \t\u00a0\u3000 ",
	} {
		_, err := managementOwnerDB.ExecContext(context.Background(), `UPDATE agent SET hostname = $2 WHERE agent_id = $1`, id.AgentID, hostname)
		require.NoError(t, err)
		reserved, err := gw.reserve(stream, 1, fingerprints("blank", 1, 1))
		require.NoError(t, err)
		require.Len(t, reserved.GetReservation().GetRuns(), 1)
		require.Empty(t, reserved.GetReservation().GetRuns()[0].GetHostname(), "tên %q", hostname)
	}
}

// Giữ chỗ và xác nhận theo mốc (06.1 bước 2 và 4): lô bắt đầu sau mốc + 1
// nhận expected_seq; số đang giữ đổi nội dung nhận conflict_seq nhỏ nhất và
// không thêm chỗ giữ nào; xác nhận sai fingerprint hay không nối tiếp mốc
// nhận RESERVATION_MISMATCH với mốc giữ nguyên; lô đã nhận trọn trả mốc.
func TestReserveUplinkGapConflictAndMismatch(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	gw := l.asGateway(t, "gateway-a", id, queueEpochOf(t, st))
	_, err := gw.open()
	require.NoError(t, err)
	prints := fingerprints("x", 1, 5)

	gap, err := gw.reserve(telemetry, 3, prints[2:5])
	require.NoError(t, err)
	require.EqualValues(t, 1, gap.GetExpectedSeq())

	_, err = gw.reserve(telemetry, 1, prints[0:3])
	require.NoError(t, err)
	// Số 1 giữ nguyên nội dung, 2–4 đổi: số nhỏ nhất đang giữ mà đổi là 2.
	changed := append([][]byte{prints[0]}, fingerprints("y", 2, 4)...)
	conflict, err := gw.reserve(telemetry, 1, changed)
	require.NoError(t, err)
	require.EqualValues(t, 2, conflict.GetConflictSeq())
	// Số 4 của lần xung đột không được giữ: giữ 1–5 với nội dung gốc qua.
	all, err := gw.reserve(telemetry, 1, prints)
	require.NoError(t, err)
	require.Len(t, all.GetReservation().GetRuns(), 2) // 1–3 và 4–5 khác giờ nhận.

	_, err = gw.commit(telemetry, 1, fingerprints("y", 1, 5))
	requireUplinkReason(t, err, codes.FailedPrecondition, am.UplinkErrorReason_UPLINK_ERROR_REASON_RESERVATION_MISMATCH)
	_, err = gw.commit(telemetry, 2, prints[1:5]) // Mốc 0: phải bắt đầu từ 1.
	requireUplinkReason(t, err, codes.FailedPrecondition, am.UplinkErrorReason_UPLINK_ERROR_REASON_RESERVATION_MISMATCH)
	committed, err := gw.commit(telemetry, 1, prints[0:3])
	require.NoError(t, err)
	require.EqualValues(t, 3, committed.GetReceived().GetAckedSeq())
	// Phần xác nhận được bắt đầu trước mốc + 1; số đã xác nhận được bỏ qua.
	committed, err = gw.commit(telemetry, 2, prints[1:5])
	require.NoError(t, err)
	require.EqualValues(t, 5, committed.GetReceived().GetAckedSeq())
	_, err = gw.commit(telemetry, 7, fingerprints("x", 7, 8))
	requireUplinkReason(t, err, codes.FailedPrecondition, am.UplinkErrorReason_UPLINK_ERROR_REASON_RESERVATION_MISMATCH)

	done, err := gw.reserve(telemetry, 1, prints[0:3])
	require.NoError(t, err)
	require.EqualValues(t, 5, done.GetReceived().GetAckedSeq())
}

// Chỉ lô sự kiện (TELEMETRY, ALERT, SCAN) ghi giờ nhận sự kiện cuối khi xác
// nhận, lấy từ giờ đã giữ chỗ (06.1 bước 4). Chưa có interface nào đọc giá
// trị này, nên test đọc bảng bằng role migration.
func TestCommitRecordsLastEventTimeForEventStreams(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	gw := l.asGateway(t, "gateway-a", id, queueEpochOf(t, st))
	_, err := gw.open()
	require.NoError(t, err)
	lastEvent := func() sql.NullTime {
		t.Helper()
		var at sql.NullTime
		require.NoError(t, managementOwnerDB.QueryRowContext(context.Background(), `
			SELECT max(last_event_received_at) FROM agent_receive_cursor WHERE agent_id = $1`, id.AgentID).Scan(&at))
		return at
	}

	prints := fingerprints("event", 1, 2)
	_, err = gw.reserve(uplink.Stream_STREAM_STATUS, 1, prints)
	require.NoError(t, err)
	_, err = gw.commit(uplink.Stream_STREAM_STATUS, 1, prints)
	require.NoError(t, err)
	require.False(t, lastEvent().Valid, "luồng STATUS đã ghi giờ nhận sự kiện")

	reserved, err := gw.reserve(telemetry, 1, prints)
	require.NoError(t, err)
	_, err = gw.commit(telemetry, 1, prints)
	require.NoError(t, err)
	at := lastEvent()
	require.True(t, at.Valid)
	require.Equal(t, reserved.GetReservation().GetRuns()[0].GetReceivedAtUnixMs(), at.Time.UnixMilli())
}

// Hành vi Phase 1 giữ tới ticket 03 (spec Phase 2, ticket 01 mục 7): Hello
// mang queue_epoch khác hàng đợi đang lưu thì Agent Management từ chối và
// rollback, không thay phiên đang mở, không đổi mốc; Gateway đóng
// PROTOCOL_ERROR (TestAgentPresence). Mốc Agent báo thấp hơn mốc server
// (mốc lùi) cũng chưa đối chiếu: server trả mốc của mình. Hàng đợi đã nghỉ
// chưa có. Ticket 03 thay các ca này bằng bảng đối chiếu của 06.1.
func TestQueueEpochChangeKeepsPhase1Behaviour(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	epoch := queueEpochOf(t, st)
	a := l.asGateway(t, "gateway-a", id, epoch)
	_, err := a.open()
	require.NoError(t, err)
	prints := fingerprints("epoch", 1, 4)
	_, err = a.reserve(telemetry, 1, prints[0:3])
	require.NoError(t, err)
	_, err = a.commit(telemetry, 1, prints[0:3])
	require.NoError(t, err)

	_, err = l.asGateway(t, "gateway-b", id, newQueueEpoch()).open()
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	require.True(t, agentmanagementcontract.QueueEpochChanged(err), "lỗi %v", err)

	// Phiên A vẫn là phiên hiện hành và ghi tiếp được.
	_, err = a.reserve(telemetry, 4, prints[3:4])
	require.NoError(t, err)
	committed, err := a.commit(telemetry, 4, prints[3:4])
	require.NoError(t, err)
	require.EqualValues(t, 4, committed.GetReceived().GetAckedSeq())

	out, err := l.asGateway(t, "gateway-c", id, epoch).open(&uplink.Cursor{Stream: telemetry, AckedSeq: 1})
	require.NoError(t, err)
	requireCursors(t, out.GetReceived(), 4, 0, 0, 0, 0)
}

// gatewayCaller gọi thẳng hợp đồng nội bộ của Agent Management bằng danh
// tính Agent Gateway, như một tiến trình Gateway riêng. Test dùng nó khi cần
// dừng giữa giữ chỗ và xác nhận, điều Gateway thật chưa cho chen vào trước
// khi có adapter ghi bus (ticket 02).
type gatewayCaller struct {
	t        *testing.T
	client   am.AgentManagementServiceClient
	instance string            // gateway_instance_id, phân biệt hai "Gateway".
	id       agentsim.Identity // Bản cài đã đăng ký.
	record   storedAgent       // Số sê-ri và GUID đã lưu, như Gateway đọc từ chứng chỉ và Hello.
	epoch    []byte            // queue_epoch của Hello.
	session  *am.SessionRef    // Phiên do open cấp; nil trước khi mở.
}

// asGateway dựng gatewayCaller cho bản cài id với ID tiến trình instance và
// queue_epoch epoch (nil để thử Gateway cũ không gửi epoch).
func (l *lab) asGateway(t *testing.T, instance string, id agentsim.Identity, epoch []byte) *gatewayCaller {
	t.Helper()
	return &gatewayCaller{
		t: t, client: am.NewAgentManagementServiceClient(l.agentManagement), instance: instance,
		id: id, record: l.storedAgent(t, id.AgentID), epoch: epoch,
	}
}

// open gọi OpenSession với mốc Agent báo lastSeen, nhớ phiên được cấp.
// Trả kết quả và lỗi gRPC nguyên văn.
func (g *gatewayCaller) open(lastSeen ...*uplink.Cursor) (*am.OpenSessionResponse, error) {
	g.t.Helper()
	out, err := g.client.OpenSession(context.Background(), &am.OpenSessionRequest{
		AgentId: g.id.AgentID, CertificateSerialHex: g.record.serialHex, // Như từ chứng chỉ mTLS.
		GatewayInstanceId: g.instance, InstallId: g.id.InstallID, MachineGuid: g.record.machineGUID,
		QueueEpoch: g.epoch, LastSeenAck: lastSeen,
	})
	if err == nil {
		g.session = &am.SessionRef{AgentId: g.id.AgentID, SessionId: out.GetSessionId()}
	}
	return out, err
}

// reserve gọi ReserveUplink cho phiên open đã cấp, với fingerprint prints
// của các số từ first. Trả kết quả và lỗi gRPC nguyên văn.
func (g *gatewayCaller) reserve(stream uplink.Stream, first int64, prints [][]byte) (*am.ReserveUplinkResponse, error) {
	g.t.Helper()
	return g.client.ReserveUplink(context.Background(), &am.ReserveUplinkRequest{
		GatewayInstanceId: g.instance, Session: g.session, QueueEpoch: g.epoch,
		Stream: stream, FirstSeq: first, Fingerprints: prints,
	})
}

// commit gọi CommitUplink như reserve. Trả kết quả và lỗi gRPC nguyên văn.
func (g *gatewayCaller) commit(stream uplink.Stream, first int64, prints [][]byte) (*am.CommitUplinkResponse, error) {
	g.t.Helper()
	return g.client.CommitUplink(context.Background(), &am.CommitUplinkRequest{
		GatewayInstanceId: g.instance, Session: g.session, QueueEpoch: g.epoch,
		Stream: stream, FirstSeq: first, Fingerprints: prints,
	})
}

// fingerprints tính như Gateway (payload_version 1) fingerprint của phần tử
// giả "tag-số" cho từng số từ first tới last. Cùng tag cho cùng nội dung,
// tag khác cho nội dung khác ở cùng số.
func fingerprints(tag string, first, last int64) [][]byte {
	out := make([][]byte, 0, last-first+1)
	for seq := first; seq <= last; seq++ {
		fp := uplinkcontract.Fingerprint(1, []byte(fmt.Sprintf("%s-%d", tag, seq)))
		out = append(out, fp[:])
	}
	return out
}

// requireUplinkReason kiểm err là lỗi của ReserveUplink hoặc CommitUplink
// mang mã code và lý do want trong ErrorInfo của Agent Management.
func requireUplinkReason(t *testing.T, err error, code codes.Code, want am.UplinkErrorReason) {
	t.Helper()
	require.Equal(t, code, status.Code(err), "lỗi %v", err)
	reason, ok := agentmanagementcontract.UplinkReason(err)
	require.True(t, ok, "lỗi %v không mang UplinkErrorReason", err)
	require.Equal(t, want, reason)
}

// queueEpochOf đọc queue_epoch của máy giả lập st (tạo mới nếu chưa có).
func queueEpochOf(t *testing.T, st *agentsim.State) []byte {
	t.Helper()
	epoch, err := st.QueueEpoch(context.Background())
	require.NoError(t, err)
	require.Len(t, epoch, uplinkcontract.QueueEpochBytes)
	return epoch
}

// newQueueEpoch sinh queue_epoch 16 byte cho lời gọi OpenSession trực tiếp
// của test không gắn với hàng đợi của một máy giả lập.
func newQueueEpoch() []byte {
	epoch := uuid.New()
	return epoch[:]
}

// requireCursors kiểm got là mốc của đủ năm luồng theo thứ tự enum Stream
// (TELEMETRY, ALERT, SCAN, STATUS, COMMAND_RESULT) với giá trị want.
func requireCursors(t *testing.T, got []*uplink.Cursor, want ...int64) {
	t.Helper()
	require.Len(t, got, len(want))
	for i, c := range got {
		require.Equal(t, uplink.Stream(i+1), c.GetStream(), "luồng ở vị trí %d", i)
		require.Equal(t, want[i], c.GetAckedSeq(), fmt.Sprintf("mốc luồng %s", c.GetStream()))
	}
}
