package ledger

// Trần số luật đang chạy (06.16 mục 4.7). Vượt trần thì vòng quét không theo kịp
// lịch và mọi luật cùng trễ, nên lần bật hay lần sửa làm vượt trần bị từ chối.
// Luật đang chạy là luật Chạy thử hoặc Bật, chưa xoá và có quét kho; luật tạm dừng
// không chiếm chỗ.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

const (
	maxRunningFilters  = 200 // Luật lọc đang chạy: đi chung lô nên nhẹ.
	maxRunningCounts   = 50  // Luật đếm đang chạy: mỗi luật một câu truy vấn riêng.
	maxFrequentCounts  = 10  // Trong số luật đếm, số luật chạy dày.
	frequentBelowEvery = 60  // Chu kỳ dưới số giây này là chạy dày.
)

var (
	// ErrFilterLimit báo đã đủ 200 luật lọc đang chạy.
	ErrFilterLimit = errors.New("đã đủ số luật lọc đang chạy")
	// ErrCountingLimit báo đã đủ 50 luật đếm đang chạy.
	ErrCountingLimit = errors.New("đã đủ số luật đếm đang chạy")
	// ErrFrequentCountingLimit báo đã đủ 10 luật đếm đang chạy có chu kỳ dưới 60 giây.
	ErrFrequentCountingLimit = errors.New("đã đủ số luật đếm chạy dày đang chạy")
)

// capsLockSQL bắt mọi lần bật và sửa luật xếp hàng. Không có nó thì hai giao dịch
// cùng đếm thấy còn một chỗ rồi cùng chiếm chỗ đó. Khoá theo giao dịch, tự nhả khi
// commit hay huỷ. Phải lấy trước mọi khoá dòng để không khoá chéo.
const capsLockSQL = `SELECT pg_advisory_xact_lock(hashtext('edr.detection.rule_caps'))`

// lockCaps lấy khoá đếm trần của giao dịch tx. Trả lỗi PostgreSQL.
func lockCaps(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, capsLockSQL); err != nil {
		return fmt.Errorf("khoá trần số luật: %w", err)
	}
	return nil
}

// ruleShape là phần của một phiên bản luật mà trần số luật quan tâm.
type ruleShape struct {
	window uint32 // Cửa sổ đếm tính bằng giây; 0 là luật lọc.
	every  uint32 // Chu kỳ chạy tính bằng giây.
}

// filter cho biết đây là luật lọc.
func (s ruleShape) filter() bool { return s.window == 0 }

// frequent cho biết đây là luật đếm chạy dày.
func (s ruleShape) frequent() bool { return !s.filter() && s.every < frequentBelowEvery }

// checkCaps kiểm luật id còn chỗ để chạy với hình dạng next không. Gọi sau lockCaps.
//
// Tham số:
//   - id:      luật đang bật hoặc sửa; nó không tự đếm mình.
//   - next:    hình dạng sau thay đổi.
//   - holding: hình dạng nó đang chạy, nil khi chưa chạy. Chỗ đang giữ thì không xin
//     lại, nên sửa một luật vẫn là luật đếm không bị chặn dù trần đã đầy.
//
// Trả một trong ba lỗi trần, hoặc lỗi PostgreSQL.
func checkCaps(ctx context.Context, tx *sql.Tx, id uuid.UUID, next ruleShape, holding *ruleShape) error {
	needFilter := next.filter() && (holding == nil || !holding.filter())
	needCounting := !next.filter() && (holding == nil || holding.filter())
	needFrequent := next.frequent() && (holding == nil || !holding.frequent())
	if !needFilter && !needCounting && !needFrequent {
		return nil
	}
	var filters, counting, frequent int // Số luật khác đang chiếm từng loại chỗ.
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*) FILTER (WHERE v.window_seconds = 0),
		  count(*) FILTER (WHERE v.window_seconds > 0),
		  count(*) FILTER (WHERE v.window_seconds > 0 AND v.every_seconds < $2)
		FROM rule r JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version
		WHERE r.deleted_at IS NULL AND r.mode IN ('trial', 'alert') AND v.language <> 'none' AND r.rule_id <> $1`,
		id, frequentBelowEvery).Scan(&filters, &counting, &frequent); err != nil {
		return fmt.Errorf("đếm luật đang chạy: %w", err)
	}
	switch {
	case needFilter && filters >= maxRunningFilters:
		return ErrFilterLimit
	case needCounting && counting >= maxRunningCounts:
		return ErrCountingLimit
	case needFrequent && frequent >= maxFrequentCounts:
		return ErrFrequentCountingLimit
	}
	return nil
}
