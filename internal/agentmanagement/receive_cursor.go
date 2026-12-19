package agentmanagement

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Trạng thái của agent_queue_epoch.state (06.1, "Tiến độ nhận PostgreSQL").
const (
	// epochCurrent: hàng đợi Agent đang dùng; mỗi Agent tối đa một hàng.
	epochCurrent = 1
)

// errQueueEpochChanged: Hello mang queue_epoch khác epoch đang lưu của Agent.
// Tới ticket 03 của Phase 2, OpenSession giữ hành vi Phase 1 với ca này:
// rollback rồi để Gateway đóng phiên PROTOCOL_ERROR. Ticket 03 thay bằng
// bảng đối chiếu epoch của 06.1.
var errQueueEpochChanged = errors.New("queue_epoch khác epoch đang lưu")

// openReceiveCursors tạo hoặc đọc mốc của cả năm luồng trong giao dịch
// OpenSession (06.1 "Mở phiên và đối chiếu mốc", phần thuộc ticket 01).
// Phía gọi đã khoá hàng agent (FOR NO KEY UPDATE) và kiểm xong danh tính,
// nên hai lần mở phiên cùng Agent không cùng tạo epoch hay mốc.
//
// Hành vi Phase 1 giữ tới ticket 03: Agent chưa có epoch nhận epoch của Hello
// làm hiện hành và mốc 0 cho mọi luồng; mốc Agent báo trong Hello không được
// dùng (ca mốc lùi chưa đối chiếu); epoch khác thì trả errQueueEpochChanged.
//
// Tham số:
//   - ctx:     hạn chờ của OpenSession.
//   - tx:      giao dịch OpenSession; rollback khi hàm trả lỗi.
//   - agentID: Agent từ chứng chỉ mTLS.
//   - epoch:   queue_epoch 16 byte của Hello, đã kiểm độ dài.
//   - now:     clock_timestamp() đọc sau khi khoá Agent; giờ thấy epoch lần đầu.
//
// Trả mốc theo thứ tự uplinkcontract.ReceiveStreams; errQueueEpochChanged; lỗi database.
func openReceiveCursors(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, epoch []byte, now time.Time) ([]*uplink.Cursor, error) {
	// Khoá các hàng epoch theo thứ tự khoá của 06.1 (sau Agent, chứng chỉ),
	// để mọi giao dịch đổi epoch của Agent này xếp hàng như nhau.
	rows, err := tx.QueryContext(ctx, `
		SELECT queue_epoch, state FROM agent_queue_epoch
		WHERE agent_id = $1 ORDER BY queue_epoch FOR UPDATE`, agentID)
	if err != nil {
		return nil, fmt.Errorf("khoá epoch: %w", err)
	}
	var known, current bool
	for rows.Next() {
		var stored []byte
		var state int16
		if err := rows.Scan(&stored, &state); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("đọc epoch: %w", err)
		}
		if bytes.Equal(stored, epoch) {
			known, current = true, state == epochCurrent
		} else if state == epochCurrent {
			// Agent đã có hàng đợi hiện hành khác: Hello mang hàng đợi mới.
			_ = rows.Close()
			return nil, errQueueEpochChanged
		}
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("đọc epoch: %w", err)
	}
	switch {
	case known && !current:
		// Epoch đã nghỉ hoặc chưa xác định: chỉ có từ ticket 03 và 13.
		return nil, errQueueEpochChanged
	case !known:
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO agent_queue_epoch (agent_id, queue_epoch, state, first_seen_at)
			VALUES ($1, $2, $3, $4)`, agentID, epoch, epochCurrent, now); err != nil {
			return nil, fmt.Errorf("lưu epoch mới: %w", err)
		}
	}

	// Tạo mốc còn thiếu với epoch của Hello. ON CONFLICT giữ mốc đã có; hàng
	// đã có được kiểm epoch ngay sau đó.
	for _, stream := range uplinkcontract.ReceiveStreams {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO agent_receive_cursor (agent_id, stream, queue_epoch) VALUES ($1, $2, $3)
			ON CONFLICT (agent_id, stream) DO NOTHING`, agentID, int32(stream), epoch); err != nil {
			return nil, fmt.Errorf("tạo mốc: %w", err)
		}
	}
	rows, err = tx.QueryContext(ctx, `
		SELECT stream, queue_epoch, acked_seq FROM agent_receive_cursor
		WHERE agent_id = $1 ORDER BY stream FOR UPDATE`, agentID)
	if err != nil {
		return nil, fmt.Errorf("khoá mốc: %w", err)
	}
	defer func() { _ = rows.Close() }()
	cursors := make([]*uplink.Cursor, 0, len(uplinkcontract.ReceiveStreams))
	for rows.Next() {
		var stream int16
		var stored []byte
		var acked int64
		if err := rows.Scan(&stream, &stored, &acked); err != nil {
			return nil, fmt.Errorf("đọc mốc: %w", err)
		}
		if !bytes.Equal(stored, epoch) {
			// Mốc của hàng đợi khác dù epoch đang hiện hành: dữ liệu chép
			// lúc nâng cấp lệch với Hello, không trả mốc của hàng đợi khác.
			return nil, errQueueEpochChanged
		}
		cursors = append(cursors, &uplink.Cursor{Stream: uplink.Stream(stream), AckedSeq: acked})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc mốc: %w", err)
	}
	return cursors, nil
}
