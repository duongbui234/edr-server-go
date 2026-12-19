package agentgateway

import (
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"

	"github.com/duongbui234/edr-server-go/internal/contract/receivecursorcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// ExportReceiveCursors đọc toàn bộ bảng mốc Phase 1 của Gateway và ghi tài
// liệu chép mốc (receivecursorcontract) ra w, bước "chép mốc" của nâng cấp
// Phase 1 lên Phase 2 (Q14, ADR 0010). Người vận hành chạy lệnh này bằng role
// migration của Gateway sau khi đã dừng mọi Gateway cũ và sao lưu; lệnh chỉ
// đọc, bảng cũ giữ nguyên.
//
// Tham số:
//   - ctx: huỷ thì dừng; chưa ghi gì ra w khi đọc dở.
//   - db:  database edr_agent_gateway, kết nối bằng role migration (role
//     runtime đã bị thu quyền trên bảng này từ migration 00003).
//   - w:   stdout của lệnh; nhận đúng một tài liệu JSON.
//
// Trả lỗi database; lỗi khi một hàng còn chỗ giữ pending_* (Phase 0 và 1
// không ghi các cột này, có giá trị nghĩa là dữ liệu lạ cần đối soát tay);
// lỗi ghi ra w.
func ExportReceiveCursors(ctx context.Context, db *sql.DB, w io.Writer) error {
	// Một ảnh chụp nhất quán của cả bảng, chỉ đọc.
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return fmt.Errorf("mở giao dịch đọc mốc: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `
		SELECT agent_id::text, stream, queue_epoch, acked_seq,
		       num_nonnulls(pending_first_seq, pending_last_seq, pending_fingerprint,
		                    pending_group_id, pending_received_at) > 0
		FROM agent_receive_cursor ORDER BY agent_id, stream`)
	if err != nil {
		return fmt.Errorf("đọc bảng mốc cũ: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var cursors []receivecursorcontract.Cursor
	for rows.Next() {
		var c receivecursorcontract.Cursor
		var epoch []byte
		var pending bool
		if err := rows.Scan(&c.AgentID, &c.Stream, &epoch, &c.AckedSeq, &pending); err != nil {
			return fmt.Errorf("đọc bảng mốc cũ: %w", err)
		}
		if pending {
			return fmt.Errorf("luồng %[2]d của Agent %[1]s còn chỗ giữ pending_*: đối soát tay trước khi nâng cấp", c.AgentID, c.Stream)
		}
		c.QueueEpoch = hex.EncodeToString(epoch)
		cursors = append(cursors, c)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("đọc bảng mốc cũ: %w", err)
	}
	return receivecursorcontract.Encode(w, cursors)
}

// ExportCommand chạy lệnh "edr-agent-gateway receive-cursor export": mở
// database bằng DSN trong EDR_AGENT_GATEWAY_DATABASE_URL (job migrate của lab
// đặt role migration) rồi gọi ExportReceiveCursors.
//
// Tham số:
//   - ctx: huỷ khi nhận tín hiệu dừng.
//   - w:   stdout.
//
// Trả lỗi thiếu biến môi trường, lỗi mở database hoặc lỗi của
// ExportReceiveCursors.
func ExportCommand(ctx context.Context, w io.Writer) error {
	db, err := postgres.OpenFromEnv(ctx, "EDR_AGENT_GATEWAY_DATABASE_URL")
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	return ExportReceiveCursors(ctx, db, w)
}
