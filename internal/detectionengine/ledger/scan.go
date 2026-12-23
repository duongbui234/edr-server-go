package ledger

// Việc quét có điểm cuối, tức khoảng trống phát hiện và lượt chạy thử, dưới dạng người
// xem đọc (06.16 mục 7 và 10). Chạy thử (preview.go) và khoảng trống (gap.go) dùng chung.

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Scan là một khoảng trống phát hiện hoặc một lượt chạy thử.
type Scan struct {
	ID        uuid.UUID // task_id.
	Rule      uuid.UUID // Luật sở hữu.
	Kind      string    // gap hoặc preview.
	Reason    string    // Lý do của khoảng trống; rỗng với lượt thử.
	State     string    // active, waiting, done, skipped hoặc lost.
	From      time.Time // Đầu phần chưa quét, theo giờ ghi kho.
	To        time.Time // Cuối khoảng.
	RangeFrom time.Time // Đầu khoảng đã chọn của lượt thử. Zero với khoảng trống.
	Matches   uint64    // Số kết quả mới đã ghi.
	Alerts    uint64    // Số cảnh báo dự kiến của lượt thử.
	Partial   bool      // Lượt thử chưa đủ: bị cắt, hoặc bỏ vì lỗi.
	LastError string    // Mã lỗi gần nhất, rỗng khi không lỗi.
	Version   uint32    // Phiên bản được thử. 0 với khoảng trống.
}

// scanColumns là các cột của một Scan (bảng scan_task tên t), theo đúng thứ tự mà
// scanTargets quét.
const scanColumns = `t.task_id, t.rule_id, t.kind, coalesce(t.reason, ''), t.state, t.scan_from, t.scan_to, t.range_from,
  t.matches, t.alerts, t.partial, coalesce(t.last_error, ''), coalesce(t.rule_version, 0)`

// scanTargets trả chỗ quét của scanColumns vào s. range_from là NULL với khoảng trống,
// nên quét vào rangeFrom rồi bên gọi chép sang s.
func scanTargets(s *Scan, rangeFrom *sql.NullTime) []any {
	return []any{&s.ID, &s.Rule, &s.Kind, &s.Reason, &s.State, &s.From, &s.To, rangeFrom,
		&s.Matches, &s.Alerts, &s.Partial, &s.LastError, &s.Version}
}

// readScan đọc việc quét id trong tx, để phản hồi mang đúng trạng thái mà giao dịch vừa
// ghi. Trả lỗi của PostgreSQL, gồm sql.ErrNoRows khi không có dòng đó.
func readScan(ctx context.Context, tx *sql.Tx, id uuid.UUID) (Scan, error) {
	var (
		s         Scan
		rangeFrom sql.NullTime
	)
	if err := tx.QueryRowContext(ctx, `SELECT `+scanColumns+` FROM scan_task t WHERE t.task_id = $1`, id).
		Scan(scanTargets(&s, &rangeFrom)...); err != nil {
		return Scan{}, fmt.Errorf("đọc việc quét: %w", err)
	}
	s.RangeFrom = rangeFrom.Time
	return s, nil
}

// scansSQL đọc việc quét không phải của luật đang chạy: chưa xong trước, rồi mới nhất
// trước. $1: ID một luật, NULL là mọi luật. $2: số dòng nhiều nhất.
const scansSQL = `
SELECT ` + scanColumns + `
FROM scan_task t JOIN rule r USING (rule_id)
WHERE t.kind <> 'live' AND r.deleted_at IS NULL AND ($1::uuid IS NULL OR t.rule_id = $1)
ORDER BY (t.state IN ('active', 'waiting')) DESC, t.created_at DESC, t.task_id
LIMIT $2`

// Scans trả khoảng trống và lượt chạy thử của luật rule, hoặc của mọi luật khi rule
// không hợp lệ (NULL), nhiều nhất maxScans dòng.
//
// Trả thêm true khi còn việc không nằm trong danh sách, để người xem không tưởng đã thấy
// hết. Lỗi là lỗi của PostgreSQL.
func (l *Ledger) Scans(ctx context.Context, rule uuid.NullUUID) ([]Scan, bool, error) {
	var out []Scan
	if err := each(ctx, l.db, func(rows *sql.Rows) error {
		var (
			s         Scan
			rangeFrom sql.NullTime // NULL với khoảng trống.
		)
		if err := rows.Scan(scanTargets(&s, &rangeFrom)...); err != nil {
			return err
		}
		s.RangeFrom = rangeFrom.Time
		out = append(out, s)
		return nil
	}, scansSQL, rule, maxScans+1); err != nil { // Dòng dư chỉ để biết còn việc nữa.
		return nil, false, fmt.Errorf("đọc việc quét: %w", err)
	}
	if len(out) > maxScans {
		return out[:maxScans], true, nil
	}
	return out, false, nil
}
