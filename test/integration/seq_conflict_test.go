package integration

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// Bản ghi đang giữ chỗ đổi nội dung khi Agent ghép lô khác (ticket 04 Phase
// 2; kế hoạch Q11; 06.1 ca "Giữ 42–44 rồi gửi lại 44–50 với nội dung 44
// thay đổi"). Lô 42–44 được giữ chỗ nhưng broker hết hạn chờ; Agent gửi lại
// 42–43 và nhận Ack 43. Một bản Agent khác (cùng danh tính, cùng hàng đợi,
// tệp trạng thái chụp ở mốc 41) mang 44 với nội dung khác và ghép lô 44–50.
// Gateway trả SEQ_CONFLICT cho cả lô trước khi ghi bus: mốc vẫn 43, bus
// không thêm gì. Simulator dừng luồng telemetry, giữ 44–50 trong hàng đợi để
// đối soát và không gửi nữa, kể cả sau khi mở lại tệp trạng thái.
func TestChangedReservedRecordStopsStreamWithSeqConflict(t *testing.T) {
	t.Parallel()
	writer := &controlledWriter{}
	l := startLabWith(t, labOptions{rawWriter: writer.wrap})
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "agent.db")
	st := openStateAt(t, path)
	id, _, err := agentsim.EnsureEnrolled(ctx, l.simConfig(l.createToken(t, 1)), st)
	require.NoError(t, err)
	items := telemetryItems(t, 1, 50)
	span := func(first, last int64) [][]byte { return items[first-1 : last] }
	require.EqualValues(t, 41, sendQueued(t, l, id, st, span(1, 41)))
	st, image41 := snapshotState(t, st, path, "anh-41")

	// Giữ chỗ 42–44, broker hết hạn chờ; gửi lại 42–43 nhận Ack 43.
	enqueueTelemetry(t, st, span(42, 44))
	first := openSession(t, l, id, st)
	writer.once(failBeforeBroker)
	_, err = first.Flush(ctx)
	var rejected *agentsim.RejectError
	require.ErrorAs(t, err, &rejected)
	require.Equal(t, uplink.RejectCode_REJECT_CODE_RETRY_LATER, rejected.Reject.GetCode())
	requireAck(t, sendBatch(t, first, 42, span(42, 43)), 43)
	first.Close()
	before := rawEnvelopes(t, id.AgentID)
	require.Len(t, before, 2, "1–41 và 42–43")

	// Bản Agent ở mốc 41 có 44 khác nội dung; HelloResult báo 43 nên nó gửi 44–50.
	changed := openStateAt(t, image41)
	enqueueTelemetry(t, changed, span(42, 43))
	enqueueTelemetry(t, changed, telemetryItems(t, 1044, 1044)) // Nội dung khác cho số 44.
	enqueueTelemetry(t, changed, span(45, 50))
	second := openSession(t, l, id, changed)
	_, err = second.Flush(ctx)
	require.ErrorAs(t, err, &rejected)
	require.Equal(t, uplink.RejectCode_REJECT_CODE_SEQ_CONFLICT, rejected.Reject.GetCode())
	require.EqualValues(t, 44, rejected.Reject.GetFirstSeq())
	require.Len(t, rawEnvelopes(t, id.AgentID), len(before), "cả lô bị từ chối trước khi ghi bus")
	requireAck(t, sendBatch(t, second, 42, span(42, 43)), 43) // Mốc không đổi, phiên vẫn mở.

	// Luồng đã dừng: Flush không gửi gì nữa và dữ liệu còn nguyên để đối soát.
	_, err = second.Flush(ctx)
	requireStreamStopped(t, err, uplink.RejectCode_REJECT_CODE_SEQ_CONFLICT, 44)
	second.Close()
	require.Len(t, rawEnvelopes(t, id.AgentID), len(before))
	require.NoError(t, changed.Close())
	reopened := openStateAt(t, image41)
	progress, err := reopened.Progress(ctx, uplink.Stream_STREAM_TELEMETRY)
	require.NoError(t, err)
	require.Equal(t, agentsim.StreamProgress{LastSeq: 50, AckedSeq: 43, Stopped: uplink.RejectCode_REJECT_CODE_SEQ_CONFLICT, StoppedAtSeq: 44}, progress)
	third := openSession(t, l, id, reopened)
	_, err = third.Flush(ctx)
	requireStreamStopped(t, err, uplink.RejectCode_REJECT_CODE_SEQ_CONFLICT, 44)
}

// sendQueued xếp items vào hàng đợi telemetry, mở phiên, gửi mọi bản ghi
// chưa Ack rồi đóng phiên. Trả mốc telemetry sau khi gửi.
func sendQueued(t *testing.T, l *lab, id agentsim.Identity, st *agentsim.State, items [][]byte) int64 {
	t.Helper()
	enqueueTelemetry(t, st, items)
	session := openSession(t, l, id, st)
	defer session.Close()
	flushed, err := session.Flush(t.Context())
	require.NoError(t, err)
	return flushed.AckedSeq
}

// requireStreamStopped kiểm err báo luồng telemetry đã dừng vì Reject code
// ở lô bắt đầu từ first.
func requireStreamStopped(t *testing.T, err error, code uplink.RejectCode, first int64) {
	t.Helper()
	var stopped *agentsim.StreamStoppedError
	require.True(t, errors.As(err, &stopped), "lỗi %v, mong đợi luồng đã dừng", err)
	require.Equal(t, uplink.Stream_STREAM_TELEMETRY, stopped.Stream)
	require.Equal(t, code, stopped.Code)
	require.Equal(t, first, stopped.FirstSeq)
}
