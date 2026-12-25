package agentsim

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Tệp này giữ phần SQLite của policy và lịch quét (LLD 9.3 mục 24). Mỗi hàm là một giao dịch.
// Tệp trạng thái chỉ có một kết nối nên các giao dịch chạy lần lượt: lịch không thể đổi giữa lúc
// tickSchedule đọc và ghi.

// policyDigests đọc chuỗi băm của mọi mục đang dùng. Mục chưa áp bản nào thì không có trong map.
// Trả lỗi khi đọc tệp lỗi.
func (s *State) policyDigests(ctx context.Context) (map[uplinkv1.PolicySection][]byte, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT section, digest FROM policy_section`)
	if err != nil {
		return nil, fmt.Errorf("đọc policy đang dùng: %w", err)
	}
	defer func() { _ = rows.Close() }() // Lỗi đọc dở đã có ở rows.Err.
	out := map[uplinkv1.PolicySection][]byte{}
	for rows.Next() {
		var (
			section int32
			digest  []byte
		)
		if err := rows.Scan(&section, &digest); err != nil {
			return nil, fmt.Errorf("đọc policy đang dùng: %w", err)
		}
		out[uplinkv1.PolicySection(section)] = digest
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc policy đang dùng: %w", err)
	}
	return out, nil
}

// savePolicySection thay nội dung một mục trong một giao dịch: hoặc trọn bản mới, hoặc trọn bản cũ.
//
// Tham số:
//   - ctx:          huỷ thì bỏ giao dịch.
//   - content:      mục, chuỗi băm và nội dung đã kiểm.
//   - extra:        phần ghi riêng của mục, cùng giao dịch (lịch quét ghi kỳ đã xử lý).
//   - beforeCommit: chạy khi đã ghi hết mà chưa commit; lỗi của nó bỏ cả giao dịch.
//
// Trả lỗi của extra, beforeCommit hoặc của tệp; khi đó mục giữ bản cũ.
func (s *State) savePolicySection(ctx context.Context, content *uplinkv1.PolicySectionContent,
	extra func(context.Context, *sql.Tx) error, beforeCommit func() error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch policy: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Sau Commit thì không làm gì.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO policy_section (section, digest, content) VALUES (?, ?, ?)
		ON CONFLICT (section) DO UPDATE SET digest = excluded.digest, content = excluded.content`,
		int32(content.GetSection()), content.GetDigest(), notNil(content.GetContent())); err != nil {
		return fmt.Errorf("ghi nội dung policy: %w", err)
	}
	if err := extra(ctx, tx); err != nil {
		return err
	}
	if err := beforeCommit(); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit policy: %w", err)
	}
	return nil
}

// notNil đổi slice nil thành slice rỗng: driver SQLite ghi nil thành NULL, mà cột không nhận NULL.
func notNil(b []byte) []byte { return append([]byte{}, b...) }

// writePeriod ghi kỳ đã xử lý trong giao dịch tx. Trả lỗi khi ghi tệp lỗi.
func writePeriod(ctx context.Context, tx *sql.Tx, p scanPeriod) error {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO scan_period (id, day, starts, done) VALUES (1, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET day = excluded.day, starts = excluded.starts, done = excluded.done`,
		int64(p.day), p.starts, p.done); err != nil {
		return fmt.Errorf("ghi kỳ quét: %w", err)
	}
	return nil
}

// scheduleTick là kết quả một lần xét lịch, đã ghi xuống đĩa.
type scheduleTick struct {
	mode   uplinkv1.ScanMode // Kiểu quét của lịch đang dùng.
	before scanPeriod        // Kỳ trước lần xét.
	period scanPeriod        // Kỳ sau lần xét.
	start  bool              // Phải quét kỳ period ngay bây giờ.
}

// tickSchedule xét lịch một lần (scanPeriod.advance) và ghi kết quả trong cùng giao dịch, nên khi
// nó trả start = true thì đĩa đã nhớ là kỳ này bắt đầu quét.
//
// Tham số:
//   - ctx:          huỷ thì bỏ giao dịch.
//   - now, trusted: giờ dùng để xét, từ machineTime.scheduleNow.
//   - idle:         bộ quét đang rảnh.
//
// Trả lỗi khi đọc, ghi tệp lỗi (đĩa đầy) hoặc nội dung đang lưu không đọc được. Lỗi thì không
// được quét: Agent chết giữa chừng sẽ không biết là đã quét dở.
func (s *State) tickSchedule(ctx context.Context, now time.Time, trusted, idle bool) (scheduleTick, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return scheduleTick{}, fmt.Errorf("mở giao dịch lịch quét: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Sau Commit thì không làm gì.
	var (
		tick    scheduleTick
		content []byte
	)
	err = tx.QueryRowContext(ctx, `
		SELECT s.content, p.day, p.starts, p.done
		FROM policy_section s JOIN scan_period p ON p.id = 1 WHERE s.section = ?`,
		int32(uplinkv1.PolicySection_POLICY_SECTION_SCAN_SCHEDULE)).
		Scan(&content, &tick.before.day, &tick.before.starts, &tick.before.done)
	if errors.Is(err, sql.ErrNoRows) {
		return scheduleTick{}, nil // Chưa nhận lịch lần nào.
	}
	if err != nil {
		return scheduleTick{}, fmt.Errorf("đọc lịch quét: %w", err)
	}
	schedule, err := parseSchedule(content)
	if err != nil {
		return scheduleTick{}, fmt.Errorf("lịch quét đang lưu: %w", err)
	}
	if schedule != nil {
		tick.mode = schedule.mode
	}
	tick.period, tick.start = tick.before.advance(schedule, now, trusted, idle)
	if tick.period == tick.before {
		return tick, nil // Phần lớn các lần xét: không có gì để ghi.
	}
	if err := writePeriod(ctx, tx, tick.period); err != nil {
		return scheduleTick{}, err
	}
	if err := tx.Commit(); err != nil {
		return scheduleTick{}, fmt.Errorf("commit kỳ quét: %w", err)
	}
	return tick, nil
}

// finishPeriod ghi lần quét của kỳ day đã xong, cùng báo cáo của nó.
//
// Tham số:
//   - day:    kỳ vừa quét. Đĩa đã sang kỳ khác (lần quét kéo dài qua kỳ sau, hoặc lịch vừa đổi)
//     thì kỳ mới giữ nguyên, kể cả khi nó cùng ngày: kỳ đang chờ thì chưa bắt đầu lần nào.
//   - report: ScanItemV1 đã mã hoá; nil khi lần quét không ra kết quả.
//
// Trả lỗi khi ghi tệp lỗi; phía gọi giữ kết quả trong bộ nhớ và gọi lại.
func (s *State) finishPeriod(ctx context.Context, day localDay, report []byte) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch kỳ quét: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Sau Commit thì không làm gì.
	if _, err := tx.ExecContext(ctx, `UPDATE scan_period SET done = 1 WHERE day = ? AND starts > 0`, int64(day)); err != nil {
		return fmt.Errorf("ghi kỳ quét đã xong: %w", err)
	}
	if report != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO owed_scan_report (item) VALUES (?)`, report); err != nil {
			return fmt.Errorf("ghi báo cáo quét: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit kỳ quét đã xong: %w", err)
	}
	return nil
}

// queueOwedScanReports chuyển các báo cáo còn nợ vào hàng đợi luồng SCAN, cũ trước. Hàng đợi đầy thì
// thôi, lần gọi sau thử lại. Trả lỗi khi đọc, ghi tệp lỗi.
func (s *State) queueOwedScanReports(ctx context.Context) error {
	for {
		moved, err := s.queueOwedScanReport(ctx)
		if err != nil || !moved {
			return err
		}
		s.wakeSender()
	}
}

// queueOwedScanReport chuyển một báo cáo; xoá khỏi bảng nợ và vào hàng đợi trong cùng giao dịch, nên
// báo cáo không mất và không gửi hai lần. Trả false khi không còn báo cáo nào hoặc hàng đợi đầy.
func (s *State) queueOwedScanReport(ctx context.Context) (moved bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("mở giao dịch báo cáo quét: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Sau Commit thì không làm gì.
	var (
		ordinal int64
		item    []byte
	)
	err = tx.QueryRowContext(ctx, `SELECT ordinal, item FROM owed_scan_report ORDER BY ordinal LIMIT 1`).Scan(&ordinal, &item)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("đọc báo cáo quét còn nợ: %w", err)
	}
	if _, _, err := s.enqueueTx(ctx, tx, uplinkv1.Stream_STREAM_SCAN, [][]byte{item}, int64(elementPayloadSize(item))); err != nil {
		var full *QueueFullError
		if errors.As(err, &full) {
			return false, nil
		}
		return false, fmt.Errorf("xếp báo cáo quét: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM owed_scan_report WHERE ordinal = ?`, ordinal); err != nil {
		return false, fmt.Errorf("bỏ báo cáo quét đã xếp: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit báo cáo quét: %w", err)
	}
	return true, nil
}
