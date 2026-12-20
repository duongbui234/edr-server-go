package integration

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// queueFullTestLimit: trần hàng đợi của ca thử đầy (06.1 "Hàng đợi
// simulator": thử riêng với 64 KiB).
const queueFullTestLimit = 64 << 10

// Kịch bản hàng đợi đầy của simulator (ticket 15; 06.1 ca "Hàng đợi đầy"):
// trần 64 KiB, mốc 41, Agent bỏ 42–1000 rồi Deliver gửi GapNotice trước, chờ
// Ack, sau đó gửi từ 1001. Server có đúng một khoảng loại 1 42–1000 (959 bản
// ghi, QUEUE_FULL); trên bus chỉ có 1–41 và từ 1001.
func TestSimulatorQueueFullScenario(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	st := openState(t)
	require.NoError(t, st.SetQueueLimit(queueFullTestLimit))
	cfg := l.simConfig(l.createToken(t, 1))
	cfg.Clock = newVirtualClock() // Nhịp 100 bản ghi/giây không chờ thật.

	report, err := agentsim.RunQueueFull(t.Context(), cfg, st)
	require.NoError(t, err)
	require.EqualValues(t, 42, report.GapFirst)
	require.EqualValues(t, 1000, report.GapLast)
	require.Equal(t, agentsim.QueueLevelCritical, report.Usage.Level, "hàng đợi vừa đầy")
	require.Equal(t, 1, report.Flush.Gaps, "một GapNotice")
	require.EqualValues(t, 959, report.Flush.Dropped)
	require.Greater(t, report.Flush.AckedSeq, int64(1000), "gửi tiếp từ 1001")

	requireAgentDroppedGap(t, l, report.AgentID, queueEpochOf(t, st), 42, 1000)
	want := seqRange(1, 41)
	for seq := int64(1001); seq <= report.Flush.AckedSeq; seq++ {
		want[seq] = 1
	}
	require.Equal(t, want, telemetrySeqsOnBus(t, report.AgentID, queueEpochOf(t, st)))
}

// Khởi động lại ngay sau khi bỏ dữ liệu (ticket 15): khoảng ghi cùng giao
// dịch xoá nên tệp mở lại vẫn còn khoảng 42–1000, và lần gửi của tiến trình
// mới khai báo nó trước các bản ghi còn lại.
func TestSimulatorRestartRightAfterDrop(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	path := filepath.Join(t.TempDir(), "agent.db")
	st := openStateAt(t, path)
	cfg := l.simConfig(l.createToken(t, 1))
	cfg.Clock = newVirtualClock()
	id, _, err := agentsim.EnsureEnrolled(t.Context(), cfg, st)
	require.NoError(t, err)
	newest := dropAfterCursor41(t, cfg, id, st)

	require.NoError(t, st.Close()) // Tiến trình bị giết ngay sau khi bỏ.
	st = openStateAt(t, path)
	require.NoError(t, st.SetQueueLimit(queueFullTestLimit))
	report, err := agentsim.Deliver(t.Context(), cfg, id, st)
	require.NoError(t, err)
	require.EqualValues(t, 41, report.Received)
	require.Equal(t, 1, report.Flush.Gaps)
	require.Equal(t, newest, report.Flush.AckedSeq)
	requireAgentDroppedGap(t, l, id.AgentID, queueEpochOf(t, st), 42, 1000)
}

// Khởi động lại ngay sau khi server ghi khoảng (ticket 15): GapNotice tới
// server và được ghi nhưng Agent chưa kịp lưu Ack. Tiến trình mới đọc mốc
// 1000 trong HelloResult, cắt khoảng và gửi thẳng từ 1001: không khai báo
// lần hai, server vẫn chỉ có một khoảng loại 1.
func TestSimulatorRestartRightAfterServerRecordedGap(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	path := filepath.Join(t.TempDir(), "agent.db")
	st := openStateAt(t, path)
	cfg := l.simConfig(l.createToken(t, 1))
	cfg.Clock = newVirtualClock()
	id, _, err := agentsim.EnsureEnrolled(t.Context(), cfg, st)
	require.NoError(t, err)
	newest := dropAfterCursor41(t, cfg, id, st)

	// Gửi tay GapNotice trên phiên thô: Send không lưu Ack vào tệp.
	session := openSession(t, l, id, st)
	requireAck(t, sendGapNotice(t, session, gapNotice(42, 1000, 959, uplink.GapReason_GAP_REASON_QUEUE_FULL)), 1000)
	session.Close()
	require.NoError(t, st.Close())

	st = openStateAt(t, path)
	report, err := agentsim.Deliver(t.Context(), cfg, id, st)
	require.NoError(t, err)
	require.EqualValues(t, 1000, report.Received)
	require.Zero(t, report.Flush.Gaps, "khoảng server đã ghi không khai báo lại")
	require.Equal(t, newest, report.Flush.AckedSeq)
	requireAgentDroppedGap(t, l, id.AgentID, queueEpochOf(t, st), 42, 1000)
}

// Trừ phần server đã xác nhận (ticket 15): server đã nhận 1–41 nhưng Ack bị
// mất nên Agent vẫn giữ chúng, xếp thêm 42–500, rồi hàng đợi đầy bỏ 1–500.
// Khi nối lại, HelloResult báo mốc 41, Agent cắt khoảng còn 42–500 và khai
// báo đúng phần server chưa có (GapNotice từ 1 sẽ bị INVALID_GAP).
func TestSimulatorDeclaresOnlyUnackedPartOfDroppedRange(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	st := openState(t)
	require.NoError(t, st.SetQueueLimit(queueFullTestLimit))
	cfg := l.simConfig(l.createToken(t, 1))
	cfg.Clock = newVirtualClock()
	id, _, err := agentsim.EnsureEnrolled(t.Context(), cfg, st)
	require.NoError(t, err)

	early := queueFullRecords(t, 1, 41)
	_, _, err = st.Enqueue(t.Context(), telemetry, early)
	require.NoError(t, err)
	session := openSession(t, l, id, st)
	requireAck(t, sendBatch(t, session, 1, early), 41) // Ack không vào tệp.
	session.Close()

	_, _, err = st.Enqueue(t.Context(), telemetry, queueFullRecords(t, 42, 500))
	require.NoError(t, err)
	// Hàng đợi có 500 bản ghi; thêm vừa đúng trần thì phải bỏ cả 500.
	m := int64(queueFullTestLimit / recordPayloadBytes(early[0]))
	_, last, err := st.Enqueue(t.Context(), telemetry, queueFullRecords(t, 501, 500+m))
	require.NoError(t, err)
	progress, err := st.Progress(t.Context(), telemetry)
	require.NoError(t, err)
	require.Equal(t, agentsim.StreamProgress{LastSeq: last, GapFirst: 1, GapLast: 500}, progress, "Agent tưởng mốc còn 0 nên bỏ từ 1")

	report, err := agentsim.Deliver(t.Context(), cfg, id, st)
	require.NoError(t, err)
	require.EqualValues(t, 41, report.Received)
	require.Equal(t, 1, report.Flush.Gaps)
	require.EqualValues(t, 459, report.Flush.Dropped, "chỉ khai 42–500, phần sau mốc server")
	require.Equal(t, last, report.Flush.AckedSeq)
	requireAgentDroppedGap(t, l, id.AgentID, queueEpochOf(t, st), 42, 500)
}

// INVALID_GAP kèm số server chờ (06.1 bảng "Lỗi và hành vi reconnect": còn
// số thì sửa khoảng theo expected_seq). Trong phiên, server đã nhận 42–50
// nhưng Ack không tới Agent, rồi hàng đợi đầy bỏ 42–1000. GapNotice 42–1000
// nhận INVALID_GAP kèm 51; Agent coi 50 là mốc server, cắt khoảng còn
// 51–1000, khai báo lại và gửi tiếp từ 1001 trên cùng phiên.
func TestSimulatorCorrectsDroppedRangeFromInvalidGap(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	st := openState(t)
	cfg := l.simConfig(l.createToken(t, 1))
	cfg.Clock = newVirtualClock()
	id, _, err := agentsim.EnsureEnrolled(t.Context(), cfg, st)
	require.NoError(t, err)
	newest := dropAfterCursor41(t, cfg, id, st)

	session, err := agentsim.OpenSession(t.Context(), cfg, id, st)
	require.NoError(t, err)
	t.Cleanup(session.Close)
	requireAck(t, sendBatch(t, session, 42, queueFullRecords(t, 42, 50)), 50) // Send không lưu Ack vào tệp.

	flushed, err := session.Flush(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, flushed.Gaps)
	require.EqualValues(t, 950, flushed.Dropped, "chỉ khai 51–1000")
	require.Equal(t, newest, flushed.AckedSeq)
	requireAgentDroppedGap(t, l, id.AgentID, queueEpochOf(t, st), 51, 1000)
}

// dropAfterCursor41 dựng ca 06.1 trên tệp st của Agent id: trần 64 KiB, gửi
// 1–41 (mốc 41), xếp 42–1000 khi mất kết nối, rồi xếp vừa đủ bản ghi mới để
// hàng đợi bỏ đúng 42–1000.
//
// Trả số cuối đã cấp; test dừng khi bước nào lỗi hay khoảng khác 42–1000.
func dropAfterCursor41(t *testing.T, cfg agentsim.Config, id agentsim.Identity, st *agentsim.State) int64 {
	t.Helper()
	ctx := t.Context()
	require.NoError(t, st.SetQueueLimit(queueFullTestLimit))
	_, _, err := st.Enqueue(ctx, telemetry, queueFullRecords(t, 1, 41))
	require.NoError(t, err)
	sent, err := agentsim.Deliver(ctx, cfg, id, st)
	require.NoError(t, err)
	require.EqualValues(t, 41, sent.Flush.AckedSeq)

	offline := queueFullRecords(t, 42, 1000)
	_, _, err = st.Enqueue(ctx, telemetry, offline)
	require.NoError(t, err)
	// Hàng đợi có 959 bản ghi; thêm vừa đúng trần thì phải bỏ cả 959.
	m := int64(queueFullTestLimit / recordPayloadBytes(offline[0]))
	_, last, err := st.Enqueue(ctx, telemetry, queueFullRecords(t, 1001, 1000+m))
	require.NoError(t, err)
	progress, err := st.Progress(ctx, telemetry)
	require.NoError(t, err)
	require.Equal(t, agentsim.StreamProgress{LastSeq: last, AckedSeq: 41, GapFirst: 42, GapLast: 1000}, progress)
	return last
}

// queueFullRecords sinh bản ghi cùng cỡ của kịch bản hàng đợi đầy cho các
// số first..last (agentsim.QueueFullRecords). Test dừng khi sinh lỗi.
func queueFullRecords(t *testing.T, first, last int64) [][]byte {
	t.Helper()
	items, err := agentsim.QueueFullRecords(first, last)
	require.NoError(t, err)
	return items
}

// recordPayloadBytes: số byte bản ghi item chiếm trong payload lô, tính tay
// theo cách protobuf mã hoá trường bytes: tag 1 byte, độ dài varint 1 byte
// (item ngắn hơn 128 byte) và nội dung.
func recordPayloadBytes(item []byte) int {
	if len(item) >= 128 {
		panic("recordPayloadBytes chỉ tính cho bản ghi ngắn hơn 128 byte")
	}
	return 2 + len(item)
}

// requireAgentDroppedGap kiểm chi tiết Máy có đúng một khoảng loại 1 của
// telemetry: first..last trong hàng đợi epoch, số bản ghi last − first + 1,
// lý do QUEUE_FULL, có phiên và giờ ghi.
func requireAgentDroppedGap(t *testing.T, l *lab, agentID string, epoch []byte, first, last int64) {
	t.Helper()
	gap := findGap(t, l.receiveGaps(t, agentID), telemetry, am.ReceiveGapKind_RECEIVE_GAP_KIND_AGENT_DROPPED)
	require.Equal(t, epoch, gap.GetQueueEpoch(), "epoch")
	require.Equal(t, first, gap.GetFirstSeq(), "số đầu")
	require.Equal(t, last, gap.GetLastSeq(), "số cuối")
	require.EqualValues(t, last-first+1, gap.GetDroppedRecords(), "số bản ghi đã bỏ")
	require.Equal(t, uplink.GapReason_GAP_REASON_QUEUE_FULL, gap.GetAgentReason())
	require.NotEmpty(t, gap.GetSessionId())
	require.NotNil(t, gap.GetRecordedAt())
}
