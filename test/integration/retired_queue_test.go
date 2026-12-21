package integration

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// Ca ảnh đĩa (spec Phase 2, ticket 03; 06.1 ca "Hàng đợi đã nghỉ"): Agent gửi
// hàng đợi A tới mốc 30 rồi 43, chuyển sang hàng đợi B, Máy đổi nhóm, rồi hai
// bản sao ảnh đĩa cũ mang A với mốc 43 và với mốc 30 nối lại. Cả hai nhận
// QUEUE_EPOCH_RETIRED qua Gateway, không có khoảng hay chỗ giữ mới cho A, và
// simulator bỏ hàng đợi cũ (ghi log số bản ghi bỏ), chờ theo lịch thử lại
// rồi gửi tiếp bằng hàng đợi mới đánh số từ 1.
//
// Trên agent.events.raw (hai ca thử ticket 03 để lại cho ticket có bus):
// bản sao mốc 30 không ghi lại 31–43 của A (mỗi số của A có đúng một lần,
// như trước khi các bản sao nối lại), và envelope mang bản ghi số 1 sau mỗi
// lần đổi hàng đợi mang queue_epoch mới, không phải A.
func TestDiskImageWithRetiredQueue(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "agent.db")
	st := openStateAt(t, path)
	id, _, err := agentsim.EnsureEnrolled(ctx, l.simConfig(l.createToken(t, 1)), st)
	require.NoError(t, err)
	epochA := queueEpochOf(t, st)

	sendRecords(t, l, id, st, 30)
	enqueueRecords(t, st, 13) // 31–43 chưa gửi.
	st, image30 := snapshotState(t, st, path, "anh-30")
	require.EqualValues(t, 43, sendRecords(t, l, id, st, 0))
	enqueueRecords(t, st, 7) // 44–50 chưa gửi.
	st, image43 := snapshotState(t, st, path, "anh-43")

	// Agent chuyển sang hàng đợi B (ví dụ tệp hàng đợi hỏng), gửi hai bản ghi.
	dropped, err := st.NewQueue(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 7, dropped)
	require.EqualValues(t, 2, sendRecords(t, l, id, st, 2))
	epochB := queueEpochOf(t, st)
	// Bản ghi 1–2 của B lên bus dưới epoch B; A trên bus là đúng 1–43, mỗi số
	// một lần, làm mốc so sau khi hai bản sao nối lại.
	require.Equal(t, seqRange(1, 2), telemetrySeqsOnBus(t, id.AgentID, epochB), "hàng đợi B")
	require.Equal(t, seqRange(1, 43), telemetrySeqsOnBus(t, id.AgentID, epochA), "hàng đợi A trước khi bản sao nối lại")
	group := moveAgentToNewGroup(t, id.AgentID)
	gapsOfA := gapsWithEpoch(l.receiveGaps(t, id.AgentID), epochA)
	require.Len(t, gapsOfA, 5, "một khoảng loại 2 mỗi luồng khi A nghỉ")

	// Cùng dữ liệu mTLS: chỉ nhóm hiện tại của bản cài được nhận số khoảng.
	admin, actor := pendingAdmin(t, l)
	actor.Role, actor.AllGroups, actor.GroupIds = "read_only", false, []string{group}
	counts, err := admin.GetReceiveGapCounts(ctx, &am.GetReceiveGapCountsRequest{Actor: actor})
	require.NoError(t, err)
	require.Len(t, counts.GetCounts(), 1)
	count := counts.GetCounts()[0]
	require.EqualValues(t, 2, count.GetKind())
	require.EqualValues(t, 5, count.GetGaps())
	require.EqualValues(t, 5, count.GetUnknownGaps())
	actor.GroupIds = []string{uuid.NewString()}
	counts, err = admin.GetReceiveGapCounts(ctx, &am.GetReceiveGapCountsRequest{Actor: actor})
	require.NoError(t, err)
	require.Empty(t, counts.GetCounts(), "nhóm ngoài phạm vi không thấy khoảng")
	require.EqualValues(t, 44, findGap(t, gapsOfA, telemetry, am.ReceiveGapKind_RECEIVE_GAP_KIND_QUEUE_RECREATED).GetFirstSeq())

	for _, image := range []struct {
		path    string
		dropped int64 // Bản ghi chưa Ack trong ảnh đĩa.
	}{{image43, 7}, {image30, 13}} {
		clone := openStateAt(t, image.path)
		require.Equal(t, epochA, queueEpochOf(t, clone))

		// Gateway đóng phiên của A, không kèm thời gian chờ.
		_, err := agentsim.OpenSession(ctx, l.simConfig(""), id, clone)
		var closed *agentsim.SessionClosedError
		require.True(t, errors.As(err, &closed), "lỗi %v", err)
		require.Equal(t, uplink.CloseReason_CLOSE_REASON_QUEUE_EPOCH_RETIRED, closed.Reason)
		require.Zero(t, closed.RetryAfter)

		// Simulator tạo hàng đợi mới rồi nối lại sau bước đầu của lịch Q34
		// (1 giây, jitter ±20%), đo bằng đồng hồ ảo.
		var logs bytes.Buffer
		clock := newVirtualClock()
		cfg := l.simConfig("")
		cfg.Log = slog.New(slog.NewJSONHandler(&logs, nil))
		cfg.Clock = clock
		session, err := agentsim.Connect(ctx, cfg, id, clone)
		require.NoError(t, err)
		waited := clock.waits()
		require.Len(t, waited, 1)
		require.GreaterOrEqual(t, waited[0], 800*time.Millisecond)
		require.LessOrEqual(t, waited[0], 1200*time.Millisecond)
		require.Equal(t, image.dropped, droppedRecordsLogged(t, &logs))
		requireCursors(t, session.Hello.GetReceived(), 0, 0, 0, 0, 0)
		require.NotEqual(t, epochA, queueEpochOf(t, clone))
		// Hàng đợi mới đánh số từ 1 và được nhận như dữ liệu mới.
		enqueueKT05(t, clone)
		flushed, err := session.Flush(ctx)
		require.NoError(t, err)
		require.Equal(t, agentsim.FlushResult{Batches: 1, Acked: 3, AckedSeq: 3}, flushed)
		session.Close()
		// Envelope mang bản ghi 1–3 của hàng đợi mới mang epoch mới của bản sao.
		require.Equal(t, seqRange(1, 3), telemetrySeqsOnBus(t, id.AgentID, queueEpochOf(t, clone)), "hàng đợi mới của bản sao")
	}
	// Không khoảng mới nào cho A: A chỉ có các khoảng ghi lúc A nghỉ.
	require.Len(t, gapsWithEpoch(l.receiveGaps(t, id.AgentID), epochA), len(gapsOfA))
	// Bản sao mốc 30 còn 31–43 chưa Ack nhưng không ghi lại lên bus: A vẫn
	// đúng 1–43, mỗi số một lần.
	require.Equal(t, seqRange(1, 43), telemetrySeqsOnBus(t, id.AgentID, epochA), "hàng đợi A sau khi bản sao nối lại")
}

// telemetrySeqsOnBus đếm số lần mỗi số thứ tự telemetry của hàng đợi epoch
// xuất hiện trong các envelope của agentID trên agent.events.raw.
//
// Trả map số → số lần; số không có trên bus thì không có khoá.
func telemetrySeqsOnBus(t *testing.T, agentID string, epoch []byte) map[int64]int {
	t.Helper()
	seqs := map[int64]int{}
	for _, envelope := range rawEnvelopes(t, agentID) {
		batch := envelope.GetBatch()
		if !bytes.Equal(envelope.GetQueueEpoch(), epoch) || batch.GetStream() != telemetry {
			continue
		}
		for seq := batch.GetFirstSeq(); seq < batch.GetFirstSeq()+int64(batch.GetCount()); seq++ {
			seqs[seq]++
		}
	}
	return seqs
}

// seqRange trả map mỗi số từ first tới last (gồm hai đầu) xuất hiện đúng một
// lần, để so với telemetrySeqsOnBus.
func seqRange(first, last int64) map[int64]int {
	seqs := make(map[int64]int, last-first+1)
	for seq := first; seq <= last; seq++ {
		seqs[seq] = 1
	}
	return seqs
}

// openStateAt mở tệp trạng thái simulator ở path; t.Cleanup đóng nó.
func openStateAt(t *testing.T, path string) *agentsim.State {
	t.Helper()
	st, err := agentsim.OpenState(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// snapshotState chép tệp trạng thái ở path thành một "ảnh đĩa" cạnh nó, như
// sao lưu toàn bộ ổ đĩa của Máy. Đóng st để SQLite gộp nhật ký vào tệp chính
// trước khi chép, rồi mở lại.
//
// Trả trạng thái đã mở lại ở path và đường dẫn ảnh đĩa.
func snapshotState(t *testing.T, st *agentsim.State, path, name string) (*agentsim.State, string) {
	t.Helper()
	require.NoError(t, st.Close())
	image := filepath.Join(filepath.Dir(path), name+".db")
	for _, suffix := range []string{"", "-wal", "-shm"} {
		data, err := os.ReadFile(path + suffix)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(image+suffix, data, 0o600))
	}
	return openStateAt(t, path), image
}

// enqueueRecords xếp n bản ghi telemetry KT-05 (lặp lại ba bản ghi mẫu) vào
// hàng đợi của st; mỗi bản ghi nhận số tiếp theo của luồng.
func enqueueRecords(t *testing.T, st *agentsim.State, n int) {
	t.Helper()
	sample, err := agentsim.KT05Records(kt05Seed)
	require.NoError(t, err)
	items := make([][]byte, 0, n)
	for i := range n {
		items = append(items, sample[i%len(sample)])
	}
	_, _, err = st.Enqueue(t.Context(), uplink.Stream_STREAM_TELEMETRY, items)
	require.NoError(t, err)
}

// sendRecords xếp thêm n bản ghi rồi mở phiên, gửi mọi bản ghi chưa Ack và
// đóng phiên. Trả mốc telemetry sau khi gửi.
func sendRecords(t *testing.T, l *lab, id agentsim.Identity, st *agentsim.State, n int) int64 {
	t.Helper()
	if n > 0 {
		enqueueRecords(t, st, n)
	}
	session := openSession(t, l, id, st)
	defer session.Close()
	flushed, err := session.Flush(t.Context())
	require.NoError(t, err)
	return flushed.AckedSeq
}

// gapsWithEpoch lọc các khoảng thuộc hàng đợi epoch.
func gapsWithEpoch(gaps []*am.ReceiveGap, epoch []byte) []*am.ReceiveGap {
	var out []*am.ReceiveGap
	for _, gap := range gaps {
		if bytes.Equal(gap.GetQueueEpoch(), epoch) {
			out = append(out, gap)
		}
	}
	return out
}

// droppedRecordsLogged đọc số bản ghi bỏ lại từ đúng một dòng log JSON có
// trường dropped_records mà simulator ghi khi tạo hàng đợi mới.
func droppedRecordsLogged(t *testing.T, logs io.Reader) int64 {
	t.Helper()
	var found []int64
	scanner := bufio.NewScanner(logs)
	for scanner.Scan() {
		var line struct {
			Dropped *int64 `json:"dropped_records"`
		}
		require.NoError(t, json.Unmarshal(scanner.Bytes(), &line))
		if line.Dropped != nil {
			found = append(found, *line.Dropped)
		}
	}
	require.NoError(t, scanner.Err())
	require.Len(t, found, 1, "số dòng log có dropped_records")
	return found[0]
}
