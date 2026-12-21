package agentmanagement

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// epochState là giá trị cột agent_queue_epoch.state. Kiểu riêng để không
// nhầm với loại khoảng mất hay mã luồng cùng kiểu int16.
type epochState int16

// Trạng thái của agent_queue_epoch.state (06.1, "Tiến độ nhận PostgreSQL").
const (
	// epochCurrent: hàng đợi Agent đang dùng; mỗi Agent tối đa một hàng.
	epochCurrent epochState = 1
	// epochRetired: hàng đợi đã bị thay; Hello mang epoch này bị từ chối, để
	// bản sao ảnh đĩa cũ không giữ chỗ lại các số đã nhận.
	epochRetired epochState = 2
	// epochUndetermined: epoch mới nhất thấy trong kho sau khôi phục
	// PostgreSQL (ticket 13); Hello mang epoch này thì nó thành hiện hành.
	epochUndetermined epochState = 3
)

// Loại khoảng mất, cột agent_receive_gap.kind (06.1). Dùng thẳng enum
// ReceiveGapKind mà chi tiết Máy và GetReceiveGapCounts trả, để giá trị lưu
// và giá trị trả chỉ có một nguồn.
const (
	// gapAgentDropped: Agent khai báo đã bỏ bằng GapNotice (DeclareGap); chỉ
	// loại này có lý do và số bản ghi của Agent.
	gapAgentDropped = am.ReceiveGapKind_RECEIVE_GAP_KIND_AGENT_DROPPED
	// gapQueueRecreated: Agent đổi queue_epoch; hàng đợi cũ dừng ở số chưa biết.
	gapQueueRecreated = am.ReceiveGapKind_RECEIVE_GAP_KIND_QUEUE_RECREATED
	// gapServerBehind: mốc server thấp hơn mốc Agent báo; phần giữa cần đối soát.
	gapServerBehind = am.ReceiveGapKind_RECEIVE_GAP_KIND_SERVER_BEHIND
)

// errQueueEpochRetired: queue_epoch của Hello thuộc hàng đợi đã nghỉ. Phía
// gọi rollback cả giao dịch OpenSession và trả QUEUE_EPOCH_RETIRED (06.1 "Mở
// phiên và đối chiếu mốc").
var errQueueEpochRetired = errors.New("queue_epoch thuộc hàng đợi đã nghỉ")

// lockEpochStates khoá mọi hàng agent_queue_epoch của Agent theo thứ tự
// queue_epoch (bước khoá epoch trong "Thứ tự khoá" của 06.1, sau hàng agent
// và chứng chỉ, trước mốc) và trả trạng thái từng epoch. Mọi giao dịch đổi
// epoch, mốc hay chỗ giữ của Agent (OpenSession, giữ chỗ, xác nhận, chép mốc,
// lập phạm vi chặn, đối soát) khoá qua hàm này, nên thứ tự khoá chỉ có một
// nơi định nghĩa và hai giao dịch không thể khoá ngược thứ tự nhau.
//
// Tham số:
//   - ctx:   hạn chờ của lời gọi.
//   - tx:    giao dịch của bên gọi, đã khoá hàng agent nếu luồng cần.
//   - agent: Agent cần khoá.
//
// Trả map epoch → trạng thái (rỗng khi Agent chưa có hàng đợi nào); lỗi
// database hoặc khi một hàng có queue_epoch khác 16 byte (CHECK của bảng đã
// chặn, nên đây là dữ liệu hỏng).
func lockEpochStates(ctx context.Context, tx *sql.Tx, agent uuid.UUID) (map[queueEpoch]epochState, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT queue_epoch, state FROM agent_queue_epoch
		WHERE agent_id = $1 ORDER BY queue_epoch FOR UPDATE`, agent)
	if err != nil {
		return nil, fmt.Errorf("khoá epoch: %w", err)
	}
	defer func() { _ = rows.Close() }()
	states := map[queueEpoch]epochState{}
	for rows.Next() {
		var stored []byte
		var state epochState
		if err := rows.Scan(&stored, &state); err != nil {
			return nil, fmt.Errorf("đọc epoch: %w", err)
		}
		if len(stored) != uplinkcontract.QueueEpochBytes {
			return nil, fmt.Errorf("đọc epoch: queue_epoch dài %d byte", len(stored))
		}
		states[queueEpoch(stored)] = state
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc epoch: %w", err)
	}
	return states, nil
}

// admitQueueEpoch khoá mọi hàng đợi đã thấy của Agent rồi nhận epoch của Hello
// làm hiện hành, bước đầu của "Mở phiên và đối chiếu mốc" (06.1). Chạy sau khi
// đã kiểm danh tính và trước khi thay phiên, để epoch đã nghỉ bị từ chối khi
// phiên đang mở còn nguyên.
//
// Epoch mới thì thêm hàng hiện hành; epoch chưa xác định sau khôi phục thì
// chuyển thành hiện hành. Cả hai trường hợp đều cho mọi epoch hiện hành hoặc
// chưa xác định khác của Agent nghỉ trước trong cùng giao dịch, vì chỉ mục
// agent_queue_epoch_current chỉ cho một hàng hiện hành mỗi Agent.
//
// Tham số:
//   - ctx:     hạn chờ của OpenSession.
//   - tx:      giao dịch OpenSession; phía gọi đã khoá hàng agent và chứng chỉ.
//   - agentID: Agent từ chứng chỉ mTLS.
//   - epoch:   queue_epoch 16 byte của Hello, đã kiểm độ dài.
//   - now:     clock_timestamp() đọc sau khi khoá Agent; giờ thấy và giờ nghỉ.
//
// Trả nil khi epoch đã là hiện hành; errQueueEpochRetired khi epoch đã nghỉ
// (chưa ghi gì); lỗi database.
func admitQueueEpoch(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, epoch []byte, now time.Time) error {
	// Khoá các hàng epoch theo thứ tự khoá của 06.1 (sau Agent, chứng chỉ),
	// để mọi giao dịch đổi epoch của Agent này xếp hàng như nhau.
	states, err := lockEpochStates(ctx, tx, agentID)
	if err != nil {
		return err
	}
	state := states[queueEpoch(epoch)] // Trạng thái đang lưu của epoch Hello; 0 khi chưa thấy.
	switch state {
	case epochCurrent:
		return nil
	case epochRetired:
		return errQueueEpochRetired
	}
	// Nghỉ hàng cũ trước khi đặt hàng của Hello hiện hành, để không lúc nào
	// Agent có hai hàng hiện hành (chỉ mục duy nhất từ chối ngay câu lệnh).
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_queue_epoch SET state = $3, retired_at = $4
		WHERE agent_id = $1 AND queue_epoch <> $2 AND state IN ($5, $6)`,
		agentID, epoch, epochRetired, now, epochCurrent, epochUndetermined); err != nil {
		return fmt.Errorf("nghỉ epoch cũ: %w", err)
	}
	if state == epochUndetermined {
		_, err = tx.ExecContext(ctx, `
			UPDATE agent_queue_epoch SET state = $3 WHERE agent_id = $1 AND queue_epoch = $2`,
			agentID, epoch, epochCurrent)
	} else {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO agent_queue_epoch (agent_id, queue_epoch, state, first_seen_at)
			VALUES ($1, $2, $3, $4)`, agentID, epoch, epochCurrent, now)
	}
	if err != nil {
		return fmt.Errorf("đặt epoch hiện hành: %w", err)
	}
	return nil
}

// storedCursor là một hàng agent_receive_cursor đọc dưới khoá.
type storedCursor struct {
	epoch []byte // Hàng đợi mà mốc đang thuộc về.
	acked int64  // Số liên tục cuối server đã nhận.
}

// reconcileReceiveCursors đối chiếu mốc từng luồng với epoch và mốc Agent báo
// trong Hello theo bảng "Mở phiên và đối chiếu mốc" (06.1), sau khi
// admitQueueEpoch đã nhận epoch và phiên mới đã được lưu (khoảng mất gắn
// phiên này). Với mỗi luồng, N là mốc Agent báo:
//   - chưa có hàng tiến độ: tạo mốc N cho epoch của Hello; N dương thì ghi
//     khoảng loại 3 cho 1–N;
//   - mốc thuộc epoch khác: ghi khoảng loại 2 từ mốc cũ + 1 cho epoch cũ (trừ
//     khi mốc cũ là MaxInt64, không còn số nào sau nó), xoá chỗ giữ của epoch
//     cũ, rồi áp ca trên cho epoch mới, kể cả khi N dương (Q49);
//   - cùng epoch, N cao hơn mốc server: ghi khoảng loại 3 từ mốc + 1 tới N,
//     nhận mốc N và xoá chỗ giữ tới N;
//   - cùng epoch, N không cao hơn: giữ mốc server, kể cả khi Agent mất Ack.
//
// Phạm vi bị chặn sau khôi phục (ticket 13) giữ nguyên. Giờ nhận sự kiện cuối
// không đổi vì khoảng mất.
//
// Tham số:
//   - ctx:       hạn chờ của OpenSession.
//   - tx:        giao dịch OpenSession, đã khoá Agent và epoch.
//   - agentID:   Agent từ chứng chỉ mTLS.
//   - sessionID: phiên vừa lưu trong cùng giao dịch; mọi khoảng ghi ở đây gắn nó.
//   - epoch:     queue_epoch của Hello, đã là hiện hành.
//   - reported:  mốc Agent báo theo luồng (uplinkcontract.ReportedAcks).
//   - now:       clock_timestamp() sau khi khoá Agent; giờ ghi khoảng.
//
// Trả mốc sau đối chiếu theo thứ tự uplinkcontract.ReceiveStreams; lỗi database.
func reconcileReceiveCursors(ctx context.Context, tx *sql.Tx, agentID, sessionID uuid.UUID, epoch []byte,
	reported map[uplink.Stream]int64, now time.Time) ([]*uplink.Cursor, error) {
	stored, err := lockReceiveCursors(ctx, tx, agentID)
	if err != nil {
		return nil, err
	}
	gap := func(stream uplink.Stream, gapEpoch []byte, kind am.ReceiveGapKind, first int64, last sql.NullInt64) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO agent_receive_gap (agent_id, stream, queue_epoch, kind, first_seq, last_seq, session_id, recorded_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			agentID, int32(stream), gapEpoch, int16(kind), first, last, sessionID, now) // #nosec G115 -- ReceiveGapKind chỉ có 1–3 (06.1), vừa cột smallint
		if err != nil {
			return fmt.Errorf("ghi khoảng mất loại %d: %w", kind, err)
		}
		return nil
	}
	cursors := make([]*uplink.Cursor, 0, len(uplinkcontract.ReceiveStreams))
	for _, stream := range uplinkcontract.ReceiveStreams {
		n := reported[stream]
		row, ok := stored[stream]
		switch {
		case ok && !bytes.Equal(row.epoch, epoch):
			// So trước khi cộng 1: mốc MaxInt64 không còn số nào sau nó, nên
			// không có khoảng loại 2 và không cộng tràn.
			if row.acked < math.MaxInt64 {
				if err := gap(stream, row.epoch, gapQueueRecreated, row.acked+1, sql.NullInt64{}); err != nil {
					return nil, err
				}
			}
			// Chỗ giữ của epoch cũ phải đi trước khi mốc đổi epoch: khoá ngoại
			// từ agent_receive_pending trỏ vào (agent, luồng, epoch) của mốc.
			if _, err := tx.ExecContext(ctx, `
				DELETE FROM agent_receive_pending WHERE agent_id = $1 AND stream = $2 AND queue_epoch = $3`,
				agentID, int32(stream), row.epoch); err != nil {
				return nil, fmt.Errorf("xoá chỗ giữ của epoch cũ: %w", err)
			}
			if _, err := tx.ExecContext(ctx, `
				UPDATE agent_receive_cursor SET queue_epoch = $3, acked_seq = $4 WHERE agent_id = $1 AND stream = $2`,
				agentID, int32(stream), epoch, n); err != nil {
				return nil, fmt.Errorf("đổi epoch của mốc: %w", err)
			}
			if n > 0 {
				if err := gap(stream, epoch, gapServerBehind, 1, sql.NullInt64{Int64: n, Valid: true}); err != nil {
					return nil, err
				}
			}
		case ok && n > row.acked:
			// Ack chỉ gửi sau commit, nên mốc Agent cao hơn nghĩa là server đã
			// lùi (ví dụ khôi phục PostgreSQL): nhận mốc Agent, ghi khoảng cần
			// đối soát vì số trong đó có thể vẫn còn trong kho.
			if err := gap(stream, epoch, gapServerBehind, row.acked+1, sql.NullInt64{Int64: n, Valid: true}); err != nil {
				return nil, err
			}
			// Chỉ giải phóng phần Agent đã xác nhận đến N; chỗ giữ sau N vẫn
			// giữ nhóm, tên Máy và giờ nhận lần đầu cho lần gửi lại.
			if _, err := tx.ExecContext(ctx, `
				DELETE FROM agent_receive_pending
				WHERE agent_id = $1 AND stream = $2 AND queue_epoch = $3 AND record_seq <= $4`,
				agentID, int32(stream), epoch, n); err != nil {
				return nil, fmt.Errorf("xoá chỗ giữ tới mốc Agent: %w", err)
			}
			if _, err := tx.ExecContext(ctx, `
				UPDATE agent_receive_cursor SET acked_seq = $3 WHERE agent_id = $1 AND stream = $2`,
				agentID, int32(stream), n); err != nil {
				return nil, fmt.Errorf("nhận mốc Agent: %w", err)
			}
		case ok:
			// Mốc Agent không cao hơn: giữ mốc server. Agent mất Ack trước đó
			// sẽ bỏ bản ghi tới mốc này khi đọc HelloResult.
			n = row.acked
		default:
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO agent_receive_cursor (agent_id, stream, queue_epoch, acked_seq) VALUES ($1, $2, $3, $4)`,
				agentID, int32(stream), epoch, n); err != nil {
				return nil, fmt.Errorf("tạo mốc: %w", err)
			}
			if n > 0 {
				// Agent báo đã xoá 1–N mà server không có dòng tiến độ nào:
				// mất dòng tiến độ (khôi phục), phần đó cần đối soát.
				if err := gap(stream, epoch, gapServerBehind, 1, sql.NullInt64{Int64: n, Valid: true}); err != nil {
					return nil, err
				}
			}
		}
		cursors = append(cursors, &uplink.Cursor{Stream: stream, AckedSeq: n})
	}
	return cursors, nil
}

// lockReceiveCursors khoá và đọc mốc hiện có của mọi luồng của Agent, theo
// thứ tự luồng như mọi giao dịch khoá mốc khác.
//
// Tham số:
//   - ctx:     hạn chờ của OpenSession.
//   - tx:      giao dịch OpenSession.
//   - agentID: Agent cần đọc.
//
// Trả map luồng → mốc của các luồng đã có hàng; lỗi database.
func lockReceiveCursors(ctx context.Context, tx *sql.Tx, agentID uuid.UUID) (map[uplink.Stream]storedCursor, error) {
	return readReceiveCursors(ctx, tx, agentID, true)
}

// readReceiveCursors đọc mốc của mọi luồng của Agent theo thứ tự luồng: một
// câu SELECT dùng chung cho OpenSession (khoá) và công cụ phục hồi (không
// khoá vì đã giữ khoá epoch trước, mọi giao dịch đổi mốc cũng khoá epoch
// trước, nên đọc vẫn ổn định tới hết giao dịch).
//
// Tham số:
//   - ctx:     hạn chờ của lời gọi.
//   - tx:      giao dịch của bên gọi.
//   - agentID: Agent cần đọc.
//   - lock:    true thêm FOR UPDATE (bước khoá mốc của 06.1).
//
// Trả map luồng → mốc của các luồng đã có hàng; lỗi database.
func readReceiveCursors(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, lock bool) (map[uplink.Stream]storedCursor, error) {
	query := `SELECT stream, queue_epoch, acked_seq FROM agent_receive_cursor
		WHERE agent_id = $1 ORDER BY stream`
	if lock {
		query += ` FOR UPDATE`
	}
	rows, err := tx.QueryContext(ctx, query, agentID)
	if err != nil {
		return nil, fmt.Errorf("khoá mốc: %w", err)
	}
	defer func() { _ = rows.Close() }()
	stored := make(map[uplink.Stream]storedCursor, len(uplinkcontract.ReceiveStreams))
	for rows.Next() {
		var stream int16
		var row storedCursor
		if err := rows.Scan(&stream, &row.epoch, &row.acked); err != nil {
			return nil, fmt.Errorf("đọc mốc: %w", err)
		}
		stored[uplink.Stream(stream)] = row
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc mốc: %w", err)
	}
	return stored, nil
}
