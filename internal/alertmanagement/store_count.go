package alertmanagement

import (
	"context"
	"database/sql"
	"fmt"
)

// Tally là số cảnh báo của một cặp trạng thái và mức độ.
type Tally struct {
	Status   string // Giá trị cột alert.status.
	Severity uint32 // 2 tới 5 theo OCSF.
	Count    uint64 // Số cảnh báo.
}

// Counts là số liệu "tình hình xử lý" (06.19 mục 6.3).
type Counts struct {
	Tallies     []Tally // Chỉ các cặp có ít nhất một cảnh báo.
	StillActive uint64  // Đã xử lý nhưng còn tiếp diễn.
}

// Count đếm cảnh báo trong phạm vi và khớp bộ lọc, theo trạng thái và mức độ, cùng
// số đã xử lý mà còn tiếp diễn. Hai phép đếm đọc cùng một ảnh chụp của kho.
//
// Tham số:
//   - ctx:    hạn và tín hiệu huỷ của lời gọi.
//   - scope:  phạm vi đã kiểm của người gọi.
//   - filter: bộ lọc, zero để đếm mọi cảnh báo trong phạm vi.
//
// Trả ErrQueryTimeout khi một câu đọc quá hạn; lỗi khác là PostgreSQL không đọc
// được.
func (s *Store) Count(ctx context.Context, scope Scope, filter Filter) (Counts, error) {
	where, args := filter.where(scope)
	var out Counts
	err := s.inSnapshot(ctx, func(tx *sql.Tx) error {
		// #nosec G202 -- chỉ ghép hằng của gói này và số thứ tự tham số, không ghép giá trị nào.
		tallies := "SELECT a.status, a.severity_id, count(*) FROM alert AS a WHERE " + where +
			" GROUP BY a.status, a.severity_id ORDER BY a.status, a.severity_id"
		if err := eachRow(ctx, tx, tallies, args, func(rows *sql.Rows) error {
			var t Tally
			if err := rows.Scan(&t.Status, &t.Severity, &t.Count); err != nil {
				return err
			}
			out.Tallies = append(out.Tallies, t)
			return nil
		}); err != nil {
			return fmt.Errorf("theo trạng thái và mức độ: %w", err)
		}
		// Câu riêng để đọc từ chỉ mục một phần alert_still_active, chỉ chứa các
		// cảnh báo còn tiếp diễn, thay vì đọc cả bảng.
		// #nosec G202 -- như câu trên.
		active := "SELECT count(*) FROM alert AS a WHERE " + where + " AND " + stillActive
		return tx.QueryRowContext(ctx, active, args...).Scan(&out.StillActive)
	})
	if err != nil {
		return Counts{}, fmt.Errorf("đếm cảnh báo: %w", err)
	}
	return out, nil
}
