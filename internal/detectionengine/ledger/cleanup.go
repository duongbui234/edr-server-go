package ledger

// Dọn dữ liệu cũ của Detection engine (06.16 mục 5). Hạn của từng bảng tính theo đồng hồ
// PostgreSQL, vì các cột giờ đó do PostgreSQL ghi; riêng khoảng trống chờ quyết tính theo
// đồng hồ kho, vì đoạn của nó là giờ ghi kho. Bằng chứng kiểm toán không bị dọn ở đây:
// role runtime không xoá được nó.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// cleanupBatch là số dòng nhiều nhất một giao dịch dọn (06.16 mục 5), để việc dọn không
// giữ khoá lâu và không sinh một giao dịch khổng lồ sau nhiều ngày dịch vụ dừng.
const cleanupBatch = 5000

// cleanupLockSQL giữ khoá tư vấn của việc dọn tới hết giao dịch. Hai tiến trình cùng dọn
// thì tiến trình sau bỏ lượt, thay vì cùng xoá một lô dòng.
const cleanupLockSQL = `SELECT pg_try_advisory_xact_lock(hashtextextended('edr-detection-cleanup', 0))`

// Swept là số dòng một lượt dọn đã đụng tới.
type Swept struct {
	Lost    int64 // Khoảng trống chờ quyết vừa chuyển thành đã mất.
	Matches int64 // Dòng rule_match đã xoá.
	Outbox  int64 // Dòng alert_outbox đã xoá.
	Groups  int64 // Dòng alert_group đã xoá.
	Scans   int64 // Dòng scan_task đã xoá.
	Days    int64 // Dòng rule_day đã xoá.
}

// lostWaitingSQL chuyển khoảng trống chờ quyết mà cả đoạn đã cũ hơn mọi thời hạn lưu
// thành 'lost' (06.16 mục 7). $1: giờ ghi kho cũ nhất còn có thể còn dữ liệu, $2: số
// dòng nhiều nhất.
const lostWaitingSQL = `
UPDATE scan_task SET state = 'lost', finished_at = clock_timestamp() WHERE task_id IN (
  SELECT task_id FROM scan_task WHERE kind = 'gap' AND state = 'waiting' AND scan_to <= $1 LIMIT $2 FOR UPDATE SKIP LOCKED)
RETURNING rule_id`

// Mỗi câu dưới đây xoá một lô. $1: số dòng nhiều nhất. Chúng chọn theo ctid thay vì FOR
// UPDATE, vì role runtime không có quyền UPDATE trên rule_match.
const (
	// Kết quả chạy thử: 7 ngày sau khi khớp. Đi từ việc quét loại preview để dùng được
	// chỉ mục (rule_id, scope, matched_at); việc quét còn giữ 90 ngày nên còn đó.
	purgePreviewMatchesSQL = `
DELETE FROM rule_match WHERE ctid IN (
  SELECT m.ctid FROM scan_task t JOIN rule_match m ON m.rule_id = t.rule_id AND m.scope = 'preview:' || t.task_id
  WHERE t.kind = 'preview' AND m.matched_at < clock_timestamp() - interval '7 days' LIMIT $1)`

	// Sổ khớp: 1 ngày sau khi sự kiện hết hạn lưu. Sự kiện hết hạn không đọc được nữa
	// nên không thể khớp lại.
	purgeMatchesSQL = `
DELETE FROM rule_match WHERE ctid IN (
  SELECT ctid FROM rule_match WHERE event_expires_at < clock_timestamp() - interval '1 day' LIMIT $1)`

	// Outbox: 7 ngày sau khi Redpanda nhận. Bản tin chưa gửi có published_at NULL nên
	// không bao giờ khớp điều kiện.
	purgeOutboxSQL = `
DELETE FROM alert_outbox WHERE ctid IN (
  SELECT ctid FROM alert_outbox WHERE published_at < clock_timestamp() - interval '7 days' LIMIT $1)`

	// Cảnh báo đang gộp: không còn phần chờ, và cửa sổ gộp đã đóng quá 90 ngày.
	purgeGroupsSQL = `
DELETE FROM alert_group WHERE alert_id IN (
  SELECT g.alert_id FROM alert_group g JOIN rule_version v ON v.rule_id = g.rule_id AND v.version = g.rule_version
  WHERE g.pending_last IS NULL AND g.window_start + make_interval(secs => v.group_seconds) < clock_timestamp() - interval '90 days' LIMIT $1)`

	// Việc quét đã đóng: 90 ngày sau khi xong. Dòng không có finished_at thì tính từ lúc
	// tạo. Mốc của luật ('live') không bao giờ ở ba trạng thái này.
	purgeScansSQL = `
DELETE FROM scan_task WHERE task_id IN (
  SELECT task_id FROM scan_task WHERE state IN ('done', 'skipped', 'lost')
    AND coalesce(finished_at, created_at) < clock_timestamp() - interval '90 days' LIMIT $1)`

	// Số đếm theo ngày: 365 ngày.
	purgeDaysSQL = `
DELETE FROM rule_day WHERE ctid IN (
  SELECT ctid FROM rule_day WHERE day < (clock_timestamp() AT TIME ZONE 'utc')::date - 365 LIMIT $1)`
)

// Cleanup dọn mọi bảng một lượt, mỗi giao dịch nhiều nhất cleanupBatch dòng.
//
// Tham số:
//   - ctx:     huỷ thì dừng giữa chừng; lô đã commit thì giữ nguyên.
//   - horizon: đọc thời hạn lưu của kho (Store.Horizon), để biết khoảng chờ quyết nào đã
//     không còn dữ liệu. Phải tự có hạn ngắn.
//
// Trả số dòng đã đụng, kể cả khi có lỗi. Kho không trả lời thì các bảng vẫn được dọn và
// lỗi của kho được trả ở cuối; lỗi PostgreSQL thì dừng ngay. Lượt sau làm tiếp phần còn
// lại, vì mọi câu chỉ chọn dòng đã quá hạn.
func (l *Ledger) Cleanup(ctx context.Context, horizon func(context.Context) (eventread.Horizon, error)) (Swept, error) {
	var out Swept
	h, horizonErr := horizon(ctx)
	if horizonErr != nil {
		horizonErr = fmt.Errorf("đọc thời hạn lưu của kho: %w", horizonErr)
	}
	// Thứ tự có nghĩa: kết quả chạy thử đi trước việc quét, vì câu chọn nó dựa vào việc
	// quét còn đó.
	steps := []struct {
		name  string
		count *int64   // Cộng số dòng vào đâu.
		batch batchJob // Một lô, trong một giao dịch.
		skip  bool
	}{
		{"khoảng chờ quyết quá hạn lưu", &out.Lost, l.loseWaiting(h.StoreNow.Add(-h.LongestRetention)), horizonErr != nil},
		{"kết quả chạy thử", &out.Matches, purge(purgePreviewMatchesSQL), false},
		{"sổ khớp", &out.Matches, purge(purgeMatchesSQL), false},
		{"outbox", &out.Outbox, purge(purgeOutboxSQL), false},
		{"cảnh báo đang gộp", &out.Groups, purge(purgeGroupsSQL), false},
		{"việc quét", &out.Scans, purge(purgeScansSQL), false},
		{"số đếm theo ngày", &out.Days, purge(purgeDaysSQL), false},
	}
	for _, step := range steps {
		if step.skip {
			continue
		}
		n, err := l.inBatches(ctx, step.batch)
		*step.count += n
		if err != nil {
			return out, errors.Join(horizonErr, fmt.Errorf("dọn %s: %w", step.name, err))
		}
	}
	return out, horizonErr
}

// batchJob dọn nhiều nhất cleanupBatch dòng trong tx. Trả số dòng đã đụng và lỗi
// PostgreSQL.
type batchJob func(ctx context.Context, tx *sql.Tx) (int64, error)

// purge là lô của một câu xoá có đúng một tham số: số dòng nhiều nhất.
func purge(query string) batchJob {
	return func(ctx context.Context, tx *sql.Tx) (int64, error) {
		result, err := tx.ExecContext(ctx, query, cleanupBatch)
		if err != nil {
			return 0, err
		}
		return result.RowsAffected()
	}
}

// loseWaiting là lô chuyển khoảng chờ quyết đã quá hạn lưu thành 'lost'. Đó là dữ liệu
// hết hạn trước khi được quét, nên báo cảnh báo tình trạng cho luật trong cùng giao dịch.
//
// Tham số cutoff: đoạn kết thúc trước giờ ghi kho này không còn dữ liệu ở luồng nào.
func (l *Ledger) loseWaiting(cutoff time.Time) batchJob {
	return func(ctx context.Context, tx *sql.Tx) (int64, error) {
		var found []problem // Một dòng mỗi khoảng; reportHealth gộp các khoảng cùng luật.
		if err := each(ctx, tx, func(rows *sql.Rows) error {
			p := problem{what: ruleExpired}
			if err := rows.Scan(&p.rule); err != nil {
				return err
			}
			found = append(found, p)
			return nil
		}, lostWaitingSQL, cutoff, cleanupBatch); err != nil {
			return 0, err
		}
		return int64(len(found)), l.reportHealth(ctx, tx, found)
	}
}

// inBatches chạy batch, mỗi lô một giao dịch, tới khi một lô không đầy. Tiến trình khác
// đang dọn thì dừng ngay. Trả số dòng đã commit và lỗi PostgreSQL.
func (l *Ledger) inBatches(ctx context.Context, batch batchJob) (int64, error) {
	var total int64
	for {
		var n int64
		if err := l.inTx(ctx, func(tx *sql.Tx) error {
			var mine bool
			if err := tx.QueryRowContext(ctx, cleanupLockSQL).Scan(&mine); err != nil || !mine {
				return err // !mine và không lỗi: bản khác đang dọn, n bằng 0 nên vòng dừng.
			}
			var err error
			n, err = batch(ctx, tx)
			return err
		}); err != nil {
			return total, err
		}
		total += n
		if n < cleanupBatch {
			return total, nil
		}
	}
}
