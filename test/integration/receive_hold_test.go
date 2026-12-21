package integration

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
)

// Phạm vi chặn sau khôi phục khi nhận (06.1 "Mất dữ liệu giữ chỗ sau khôi
// phục (Q50)" bước 2), qua Gateway thật: bản sao có mốc 43 và khoảng chặn
// 44–47 của epoch hiện hành. Lô 44–50 giao khoảng chặn nên nhận RETRY_LATER
// kèm thời gian chờ, không có gì thêm lên bus, phiên vẫn mở và khoảng chặn
// giữ nguyên. Lô đã nhận trọn vẫn nhận Ack của mốc.
func TestReceiveHoldRejectsOverlappingBatch(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	session := openSession(t, l, id, st)
	items := telemetryItems(t, 1, 50)
	span := func(first, last int64) [][]byte { return items[first-1 : last] }
	requireAck(t, sendBatch(t, session, 1, span(1, 43)), 43)
	epoch := queueEpochOf(t, st)
	insertReceiveHold(t, id.AgentID, telemetry, epoch, 44, 47)

	reject := sendBatch(t, session, 44, span(44, 50)).GetReject()
	require.Equal(t, uplink.RejectCode_REJECT_CODE_RETRY_LATER, reject.GetCode(), "lô giao khoảng chặn")
	require.EqualValues(t, 44, reject.GetFirstSeq())
	require.Positive(t, reject.GetRetryAfterMs(), "RETRY_LATER phải kèm thời gian chờ")
	require.Len(t, rawEnvelopes(t, id.AgentID), 1, "lô bị chặn không được ghi bus")
	// Phiên còn mở: lô đã nhận trọn vẫn được trả mốc.
	requireAck(t, sendBatch(t, session, 40, span(40, 43)), 43)
	require.Equal(t, []receiveHold{{stream: telemetry, epoch: epoch, first: 44, last: 47}},
		receiveHolds(t, id.AgentID), "nhận lại không gỡ chặn")
}

// Giữ chỗ và xác nhận kiểm toàn bộ phần chưa xác nhận với khoảng chặn cùng
// Agent, luồng và epoch, hoặc epoch NULL (06.1 Q50 bước 2): giao thì
// FAILED_PRECONDITION RECEIVE_HELD, rollback, mốc và chỗ giữ giữ nguyên.
// Khoảng chặn của epoch khác hay luồng khác không ảnh hưởng; lô bắt đầu sau
// khoảng chặn vẫn nhận SEQ_GAP như thường.
func TestReceiveHoldChecksWholeUnconfirmedPart(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	epoch := queueEpochOf(t, st)
	gw := l.asGateway(t, "gateway-a", id, epoch)
	_, err := gw.open()
	require.NoError(t, err)
	prints := fingerprints("x", 1, 50)
	_, err = gw.reserve(telemetry, 1, prints[0:43])
	require.NoError(t, err)
	_, err = gw.commit(telemetry, 1, prints[0:43])
	require.NoError(t, err)

	insertReceiveHold(t, id.AgentID, telemetry, epoch, 44, 47)
	insertReceiveHold(t, id.AgentID, telemetry, newQueueEpoch(), 1, maxSeq) // Epoch khác: không áp dụng.
	insertReceiveHold(t, id.AgentID, uplink.Stream_STREAM_SCAN, nil, 2, 2)  // NULL: mọi epoch của SCAN.

	// Phần chưa xác nhận 44–45 giao 44–47, dù lô bắt đầu trước mốc.
	_, err = gw.reserve(telemetry, 40, prints[39:45])
	requireUplinkReason(t, err, codes.FailedPrecondition, am.UplinkErrorReason_UPLINK_ERROR_REASON_RECEIVE_HELD)
	// Lô đã nhận trọn không có phần chưa xác nhận: trả mốc.
	done, err := gw.reserve(telemetry, 30, prints[29:43])
	require.NoError(t, err)
	require.EqualValues(t, 43, done.GetReceived().GetAckedSeq())
	// 48–50 không giao khoảng chặn: SEQ_GAP về 44 như thường.
	gap, err := gw.reserve(telemetry, 48, prints[47:50])
	require.NoError(t, err)
	require.EqualValues(t, 44, gap.GetExpectedSeq())

	// Luồng khác vẫn nhận.
	alerts := fingerprints("alert", 1, 3)
	_, err = gw.reserve(uplink.Stream_STREAM_ALERT, 1, alerts)
	require.NoError(t, err)
	committed, err := gw.commit(uplink.Stream_STREAM_ALERT, 1, alerts)
	require.NoError(t, err)
	require.EqualValues(t, 3, committed.GetReceived().GetAckedSeq())

	// SCAN 1–2 giao khoảng NULL ở số 2: giữ chỗ cả lô bị từ chối.
	scans := fingerprints("scan", 1, 3)
	_, err = gw.reserve(uplink.Stream_STREAM_SCAN, 1, scans[0:2])
	requireUplinkReason(t, err, codes.FailedPrecondition, am.UplinkErrorReason_UPLINK_ERROR_REASON_RECEIVE_HELD)
	reserved, err := gw.reserve(uplink.Stream_STREAM_SCAN, 1, scans[0:1])
	require.NoError(t, err)
	require.NotNil(t, reserved.GetReservation())
	_, err = gw.commit(uplink.Stream_STREAM_SCAN, 1, scans[0:1])
	require.NoError(t, err)
	// Xác nhận cũng kiểm khoảng chặn: chỗ giữ 3 có trước, khoảng chặn 3 lập
	// sau (như bản sao mang chỗ giữ cũ), xác nhận 2–3 bị từ chối, mốc giữ 1.
	_, err = managementOwnerDB.ExecContext(t.Context(), `DELETE FROM agent_receive_hold WHERE agent_id = $1 AND stream = 3`, id.AgentID)
	require.NoError(t, err)
	_, err = gw.reserve(uplink.Stream_STREAM_SCAN, 2, scans[1:3])
	require.NoError(t, err)
	insertReceiveHold(t, id.AgentID, uplink.Stream_STREAM_SCAN, nil, 3, 3)
	_, err = gw.commit(uplink.Stream_STREAM_SCAN, 2, scans[1:3])
	requireUplinkReason(t, err, codes.FailedPrecondition, am.UplinkErrorReason_UPLINK_ERROR_REASON_RECEIVE_HELD)
	same, err := gw.reserve(uplink.Stream_STREAM_SCAN, 1, scans[0:1])
	require.NoError(t, err)
	require.EqualValues(t, 1, same.GetReceived().GetAckedSeq(), "xác nhận bị chặn không dời mốc")
}

// Khai báo khoảng đã bỏ cũng kiểm phạm vi chặn (06.1 Q50 bước 2), qua
// Gateway thật: GapNotice 44–50 giao khoảng chặn 44–47 nên nhận RETRY_LATER
// kèm thời gian chờ, không ghi khoảng loại 1, mốc và chỗ giữ giữ nguyên.
// Khai báo không giao khoảng chặn (trên epoch khác) vẫn được nhận.
func TestGapNoticeInsideReceiveHoldIsRetriedLater(t *testing.T) {
	t.Parallel()
	writer := &controlledWriter{}
	l := startLabWith(t, labOptions{rawWriter: writer.wrap})
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	session := openSession(t, l, id, st)
	items := telemetryItems(t, 1, 50)
	requireAck(t, sendBatch(t, session, 1, items[0:43]), 43)
	writer.once(failBeforeBroker)
	require.Equal(t, uplink.RejectCode_REJECT_CODE_RETRY_LATER, sendBatch(t, session, 44, items[43:50]).GetReject().GetCode())
	require.Equal(t, seqList(44, 50), pendingSeqs(t, id.AgentID))
	insertReceiveHold(t, id.AgentID, telemetry, queueEpochOf(t, st), 44, 47)

	reply := sendGapNotice(t, session, gapNotice(44, 50, 7, uplink.GapReason_GAP_REASON_QUEUE_FULL))
	requireReject(t, reply, uplink.RejectCode_REJECT_CODE_RETRY_LATER, 44)
	require.Positive(t, reply.GetReject().GetRetryAfterMs(), "RETRY_LATER phải kèm thời gian chờ")
	require.Equal(t, seqList(44, 50), pendingSeqs(t, id.AgentID), "khai báo bị chặn không xoá chỗ giữ")
	for _, recorded := range l.receiveGaps(t, id.AgentID) {
		require.NotEqual(t, am.ReceiveGapKind_RECEIVE_GAP_KIND_AGENT_DROPPED, recorded.GetKind(), "khai báo bị chặn đã ghi khoảng loại 1")
	}
	// Phiên còn mở; khoảng chặn của SCAN trên epoch khác không chặn telemetry.
	_, err := managementOwnerDB.ExecContext(t.Context(), `
		UPDATE agent_receive_hold SET stream = 3, queue_epoch = $2 WHERE agent_id = $1`, id.AgentID, newQueueEpoch())
	require.NoError(t, err)
	requireAck(t, sendGapNotice(t, session, gapNotice(44, 50, 7, uplink.GapReason_GAP_REASON_QUEUE_FULL)), 50)
}

// maxSeq là số lớn nhất của một luồng (06.1 "Khi hết số"); khoảng chặn mọi
// số của một Agent không đọc được kho kết thúc ở đây.
const maxSeq = int64(^uint64(0) >> 1)

// receiveHold là một hàng agent_receive_hold đọc lại để so trong test.
type receiveHold struct {
	stream      uplink.Stream // Luồng bị chặn.
	epoch       []byte        // queue_epoch; nil là mọi epoch.
	first, last int64         // Hai cận, tính cả hai đầu.
}

// Lệnh CLI "receive-hold restore" (06.1 Q50 bước 1) chỉ chạy khi Agent
// Management đã dừng: còn phiên PostgreSQL của role runtime trong database
// thì lệnh từ chối trước khi đọc kho hay ghi gì. Không song song vì đặt biến
// môi trường của tiến trình test.
func TestReceiveHoldRestoreRefusesWhileServing(t *testing.T) {
	require.True(t, agentmanagement.IsCommand([]string{"receive-hold", "restore"}))
	t.Setenv("EDR_AGENT_MANAGEMENT_DATABASE_URL", managementRestoreURL)
	// Giữ một kết nối runtime như tiến trình Agent Management đang phục vụ.
	conn, err := sharedDB.Conn(t.Context())
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	var out strings.Builder
	err = agentmanagement.Command(t.Context(), []string{"receive-hold", "restore"}, &out)
	require.ErrorContains(t, err, "agent_management_runtime")
	require.Empty(t, out.String())
	require.Error(t, agentmanagement.Command(t.Context(), []string{"receive-hold", "expand"}, &out), "lệnh con không có")
}

// Số đo vận hành của phạm vi chặn (06.1 Q50 bước 5; LLD 9.1 mục 5.2): số
// khoảng đang chặn và tuổi của khoảng lâu nhất, đọc bằng role runtime của
// Agent Management. Tuổi tính bằng đồng hồ PostgreSQL (giờ lập và giờ đọc
// cùng một máy), nên tăng theo thời gian dù không có gì đổi. Không song song:
// các test khác lập khoảng chặn của riêng chúng trong cùng database.
func TestReceiveHoldMetrics(t *testing.T) {
	collector := agentmanagement.NewReceiveHoldCollector(sharedDB, slog.New(slog.DiscardHandler))
	registry := prometheus.NewRegistry()
	require.NoError(t, registry.Register(collector))
	gauges := func() (holds, age float64) {
		t.Helper()
		families, err := registry.Gather()
		require.NoError(t, err)
		values := map[string]float64{}
		for _, family := range families {
			values[family.GetName()] = family.GetMetric()[0].GetGauge().GetValue()
		}
		require.Len(t, values, 2)
		return values["edr_agent_management_receive_holds"], values["edr_agent_management_receive_hold_oldest_age_seconds"]
	}
	holds, age := gauges()
	require.Zero(t, holds)
	require.Zero(t, age, "không có khoảng thì tuổi bằng 0")

	agentID := uuid.NewString()
	insertReceiveHold(t, agentID, telemetry, newQueueEpoch(), 44, 47)
	insertReceiveHold(t, agentID, uplink.Stream_STREAM_SCAN, nil, 1, maxSeq)
	// Khoảng thứ hai lập từ 90 giây trước: tuổi lâu nhất là của nó.
	_, err := managementOwnerDB.ExecContext(t.Context(), `
		UPDATE agent_receive_hold SET created_at = now() - interval '90 seconds'
		WHERE agent_id = $1 AND stream = 3`, agentID)
	require.NoError(t, err)
	holds, age = gauges()
	require.EqualValues(t, 2, holds)
	require.GreaterOrEqual(t, age, 90.0)
	require.Less(t, age, 120.0)
	time.Sleep(1100 * time.Millisecond)
	_, later := gauges()
	require.Greater(t, later, age, "tuổi tăng khi khoảng còn chặn")
}

// insertReceiveHold ghi một khoảng chặn như lệnh phục hồi đã lập, bằng role
// sở hữu schema (runtime chỉ được đọc bảng này). t.Cleanup xoá mọi khoảng
// của Agent để bảng dùng chung không còn hàng của test.
//
// Tham số:
//   - t:           test đang chạy.
//   - agentID:     bản cài bị chặn.
//   - stream:      luồng bị chặn.
//   - epoch:       queue_epoch 16 byte, hoặc nil để chặn mọi epoch.
//   - first, last: hai cận của khoảng.
func insertReceiveHold(t *testing.T, agentID string, stream uplink.Stream, epoch []byte, first, last int64) {
	t.Helper()
	t.Cleanup(func() {
		_, _ = managementOwnerDB.ExecContext(context.Background(), `DELETE FROM agent_receive_hold WHERE agent_id = $1`, agentID)
	})
	_, err := managementOwnerDB.ExecContext(t.Context(), `
		INSERT INTO agent_receive_hold (agent_id, stream, queue_epoch, first_seq, last_seq)
		VALUES ($1, $2, $3, $4, $5)`, agentID, int32(stream), epoch, first, last)
	require.NoError(t, err)
}

// receiveHolds đọc các khoảng chặn của một Agent theo luồng, epoch rồi cận
// dưới, để so với giá trị mong đợi viết tay.
func receiveHolds(t *testing.T, agentID string) []receiveHold {
	t.Helper()
	rows, err := managementOwnerDB.QueryContext(t.Context(), `
		SELECT stream, queue_epoch, first_seq, last_seq FROM agent_receive_hold
		WHERE agent_id = $1 ORDER BY stream, queue_epoch NULLS FIRST, first_seq`, agentID)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var out []receiveHold
	for rows.Next() {
		var h receiveHold
		var stream int32
		require.NoError(t, rows.Scan(&stream, &h.epoch, &h.first, &h.last))
		h.stream = uplink.Stream(stream)
		out = append(out, h)
	}
	require.NoError(t, rows.Err())
	return out
}
