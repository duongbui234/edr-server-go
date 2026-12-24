package ledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// FetchHolds lấy phạm vi bị chặn hiện tại từ Agent Management (RPC
// GetUplinkHolds). Phải có hạn chờ riêng, ngắn hơn nhiều so với 30 giây của
// abandonedAfterSQL: SyncHolds gọi nó khi đang giữ khoá mà mọi lần ghi kết quả đều
// cần, và im lặng quá 30 giây thì PostgreSQL huỷ giao dịch.
type FetchHolds func(ctx context.Context) (eventread.Holds, error)

// HoldSeq là số thứ tự của ảnh chụp phạm vi bị chặn, tăng mỗi lần phạm vi đổi.
type HoldSeq int64

// releasedGapsSQL ghi một khoảng trống cho mỗi luật chưa xoá đã từng chạy, kể cả
// luật đang tạm dừng: từ lúc luật rời Nháp tới mốc hiện tại. Luật "Đối chiếu IoC" thì từ 7 ngày
// trước mốc: đối chiếu lùi đã xét cả phần trước khi bật luật, trừ phần lúc đó đang bị chặn
// (06.17 mục 5.1). $1: các khoảng vừa gỡ.
const releasedGapsSQL = `
INSERT INTO scan_task (task_id, rule_id, kind, reason, state, scan_from, scan_to, only_ranges, context_to, alert_only)
SELECT gen_random_uuid(), t.rule_id, 'gap', 'released', 'active',
  CASE WHEN v.language = 'ioc' THEN t.scan_from - interval '7 days' ELSE t.live_since END, t.scan_from, $1::jsonb, t.scan_from,
  coalesce(r.resume_mode, r.mode) = 'alert' -- Luật đang Bật (hoặc tạm dừng từ Bật): phần vừa gỡ phải được báo.
FROM scan_task t JOIN rule r USING (rule_id)
JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version
WHERE t.kind = 'live' AND r.deleted_at IS NULL AND (v.language = 'ioc' OR t.live_since < t.scan_from)
ORDER BY t.task_id`

// SyncHolds lấy phạm vi bị chặn và so với ảnh chụp đang lưu (LLD 06.16 mục 4.6).
// Có khoảng vừa được gỡ thì ghi khoảng trống cho mọi luật, để dữ liệu vừa đọc
// được lại cũng được quét. Gọi trước mỗi lượt đọc kho.
//
// Tham số:
//   - ctx:   hạn của cả lượt, gồm một hoặc hai lần gọi fetch.
//   - fetch: lấy phạm vi hiện tại. Được gọi lần hai khi đang giữ khoá nếu lần
//     đầu thấy khác: hai tiến trình cùng thấy phạm vi đổi thì chỉ bên lấy sau khi
//     có khoá mới được ghi, nên ảnh chụp cũ không đè lên ảnh chụp mới.
//
// Trả phạm vi để mở lượt đọc và số thứ tự để đưa vào Commit. Lỗi thì bên gọi
// không được đọc kho: đọc với phạm vi thiếu là báo động từ dữ liệu phải ẩn.
func (l *Ledger) SyncHolds(ctx context.Context, fetch FetchHolds) (eventread.Holds, HoldSeq, error) {
	now, err := fetch(ctx)
	if err != nil {
		return eventread.Holds{}, 0, fmt.Errorf("lấy phạm vi bị chặn: %w", err)
	}
	stored, seq, err := readHolds(l.db.QueryRowContext(ctx, `SELECT ranges, seq FROM hold_snapshot`))
	if err != nil {
		return eventread.Holds{}, 0, err
	}
	if now.Equal(stored) {
		return now, seq, nil // Trường hợp thường: không khoá gì.
	}
	err = l.inTx(ctx, func(tx *sql.Tx) error {
		// FOR UPDATE chờ mọi lần Commit đang giữ FOR SHARE xong, nên các mốc đọc ở
		// releasedGapsSQL là mốc cuối cùng được ghi bằng phạm vi cũ.
		stored, _, err := readHolds(tx.QueryRowContext(ctx, `SELECT ranges, seq FROM hold_snapshot FOR UPDATE`))
		if err != nil {
			return err
		}
		if now, err = fetch(ctx); err != nil {
			return fmt.Errorf("lấy lại phạm vi bị chặn: %w", err)
		}
		if now.Equal(stored) {
			// Bản khác vừa cập nhật xong. Đọc lại seq vì giá trị ngoài giao dịch đã cũ.
			return tx.QueryRowContext(ctx, `SELECT seq FROM hold_snapshot`).Scan(&seq)
		}
		if gone := stored.Without(now); !gone.Empty() {
			ranges, err := json.Marshal(gone)
			if err != nil {
				return fmt.Errorf("đóng gói phần vừa gỡ chặn: %w", err)
			}
			if _, err := tx.ExecContext(ctx, releasedGapsSQL, string(ranges)); err != nil {
				return fmt.Errorf("ghi khoảng trống vừa gỡ chặn: %w", err)
			}
		}
		ranges, err := json.Marshal(now)
		if err != nil {
			return fmt.Errorf("đóng gói phạm vi bị chặn: %w", err)
		}
		if err := tx.QueryRowContext(ctx, `UPDATE hold_snapshot SET seq = seq + 1, ranges = $1::jsonb, changed_at = now() RETURNING seq`,
			string(ranges)).Scan(&seq); err != nil {
			return fmt.Errorf("lưu phạm vi bị chặn: %w", err)
		}
		return nil
	})
	if err != nil {
		return eventread.Holds{}, 0, err
	}
	return now, seq, nil
}

// readHolds đọc ảnh chụp đang lưu từ row (hai cột ranges, seq). Lỗi khi không có
// dòng, tức là migration chưa chạy, hoặc cột bị hỏng.
func readHolds(row *sql.Row) (eventread.Holds, HoldSeq, error) {
	var (
		data  []byte
		seq   HoldSeq
		holds eventread.Holds
	)
	if err := row.Scan(&data, &seq); err != nil {
		return eventread.Holds{}, 0, fmt.Errorf("đọc phạm vi bị chặn đã lưu: %w", err)
	}
	if err := json.Unmarshal(data, &holds); err != nil {
		return eventread.Holds{}, 0, err
	}
	return holds, seq, nil
}
