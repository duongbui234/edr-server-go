package agentsim

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Tệp này giữ bảng owed_record: các bản ghi server phải nhận được nhưng chưa chắc đã có chỗ trong hàng đợi (báo cáo
// quét theo lịch, sự kiện cách ly và khôi phục, cảnh báo đi kèm). Bên ghi thêm bản ghi vào bảng trong cùng giao dịch
// với việc đã làm, rồi chuyển sang hàng đợi theo đúng thứ tự khi có chỗ (LLD 9.4 mục 7 bước 3).

// whenRoom chạy enqueue trong một SAVEPOINT của tx, để hàng đợi đầy chỉ bỏ phần xếp hàng chứ không bỏ cả giao dịch.
//
// Trả false khi hàng đợi đầy, lúc đó không có gì của enqueue còn lại; lỗi khác của enqueue hoặc của tệp trả nguyên,
// phía gọi phải bỏ giao dịch.
func whenRoom(ctx context.Context, tx *sql.Tx, enqueue func() error) (bool, error) {
	if _, err := tx.ExecContext(ctx, `SAVEPOINT enqueue`); err != nil {
		return false, fmt.Errorf("đặt mốc xếp hàng: %w", err)
	}
	err := enqueue()
	var full *QueueFullError
	if err != nil && !errors.As(err, &full) {
		return false, err
	}
	if full != nil {
		if _, err := tx.ExecContext(ctx, `ROLLBACK TO enqueue`); err != nil {
			return false, fmt.Errorf("bỏ phần không đủ chỗ: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `RELEASE enqueue`); err != nil {
		return false, fmt.Errorf("bỏ mốc xếp hàng: %w", err)
	}
	return full == nil, nil
}

// oweRecord ghi nợ một bản ghi trong giao dịch của phía gọi.
//
// Tham số:
//   - stream: luồng của bản ghi.
//   - itemID: mục cách ly mà bản ghi nói về; rỗng khi không có. Dòng sổ của mục chưa được bỏ khi còn nợ.
//   - item:   bản ghi đã mã hoá.
//
// Trả lỗi khi ghi tệp lỗi.
func oweRecord(ctx context.Context, tx *sql.Tx, stream uplinkv1.Stream, itemID string, item []byte) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO owed_record (stream, item_id, item) VALUES (?, ?, ?)`, int(stream), itemID, item); err != nil {
		return fmt.Errorf("ghi nợ bản ghi: %w", err)
	}
	return nil
}

// queueOwedRecords chuyển các bản ghi còn nợ vào hàng đợi, cũ trước, và đánh thức vòng gửi. Hàng đợi đầy thì thôi, lần
// gọi sau thử lại. Trả lỗi khi đọc, ghi tệp lỗi.
func (s *State) queueOwedRecords(ctx context.Context) error {
	for {
		moved := false
		err := s.inTx(ctx, "bản ghi còn nợ", func(tx *sql.Tx) (err error) {
			moved, err = s.moveOwedRecord(ctx, tx)
			return err
		})
		if err != nil || !moved {
			return err
		}
		s.wakeSender()
	}
}

// moveOwedRecords là queueOwedRecords trong giao dịch tx của phía gọi. Phía gọi tự đánh thức vòng gửi sau khi commit.
// Trả true khi không còn nợ gì.
func (s *State) moveOwedRecords(ctx context.Context, tx *sql.Tx) (bool, error) {
	for {
		if moved, err := s.moveOwedRecord(ctx, tx); err != nil {
			return false, err
		} else if moved {
			continue
		}
		var left bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM owed_record)`).Scan(&left); err != nil {
			return false, fmt.Errorf("đọc bản ghi còn nợ: %w", err)
		}
		return !left, nil
	}
}

// moveOwedRecord chuyển bản ghi nợ cũ nhất: xoá khỏi bảng nợ và vào hàng đợi trong cùng giao dịch, nên bản ghi không
// mất và không gửi hai lần. Trả false khi không còn bản ghi nào hoặc hàng đợi đầy; lỗi khi đọc, ghi tệp lỗi.
func (s *State) moveOwedRecord(ctx context.Context, tx *sql.Tx) (bool, error) {
	var (
		ordinal int64
		stream  int32
		item    []byte
	)
	err := tx.QueryRowContext(ctx, `SELECT ordinal, stream, item FROM owed_record ORDER BY ordinal LIMIT 1`).Scan(&ordinal, &stream, &item)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("đọc bản ghi còn nợ: %w", err)
	}
	queued, err := whenRoom(ctx, tx, func() error {
		_, _, err := s.enqueueTx(ctx, tx, uplinkv1.Stream(stream), streamVersion, [][]byte{item}, int64(elementPayloadSize(item)))
		return err
	})
	if err != nil || !queued {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM owed_record WHERE ordinal = ?`, ordinal); err != nil {
		return false, fmt.Errorf("bỏ bản ghi đã xếp: %w", err)
	}
	return true, nil
}
