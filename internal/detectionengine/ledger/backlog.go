package ledger

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// GapKind là một nhóm khoảng trống phát hiện: vì sao có và đang ở đâu (LLD 06.16
// mục 7).
type GapKind struct {
	Reason string // failed, overflow, released…
	State  string // active: đang quét bù, waiting: chờ người quyết, lost: dữ liệu đã hết hạn.
}

// Backlog là phần việc còn tồn của Detection engine tại một thời điểm, cho số đo ở
// LLD 06.16 mục 12. Tính trong PostgreSQL, nên mọi bản Detection engine cho cùng số.
type Backlog struct {
	// Due là giờ kho sớm nhất mà một luật đang chạy đáng lẽ đã đọc tới: mốc của luật
	// cộng một chu kỳ, lấy luật chậm nhất. Rỗng khi không có luật nào đang chạy.
	Due time.Time
	// Gaps đếm khoảng trống chưa xong hoặc đã mất, của luật chưa xoá.
	Gaps map[GapKind]int
	// Waiting là số bản tin chưa được Redpanda xác nhận.
	Waiting int
	// Oldest là tuổi của bản tin chờ lâu nhất. 0 khi không có bản tin nào chờ.
	Oldest time.Duration
	// Iocs đếm giá trị IoC đang hiệu lực theo loại: chưa thu hồi, chưa hết hạn, không bị loại
	// trừ; giá trị ở nhiều danh sách đếm một lần. Loại không có giá trị nào thì vắng.
	Iocs map[string]int
	// Retro là tổng độ dài phần còn phải quét của các việc đối chiếu lùi đang chạy (06.17 mục 10).
	Retro time.Duration
	// RetroTasks là số việc đối chiếu lùi của IoC đang chờ hay chạy (06.17 mục 22, 28). Nguồn kéo hằng giờ phải nối
	// vào việc đang chờ, nên số này tăng mãi là dấu hiệu việc lùi không kịp.
	RetroTasks int
	// Packages đếm gói luật đang giữ theo tình trạng; tình trạng không có gói nào thì vắng.
	Packages map[string]int
	// Untrusted là số gói đang dùng mà không khoá ký nào còn được tin (06.16 mục 27).
	Untrusted int
}

// Backlog đọc phần việc còn tồn. Trả lỗi khi PostgreSQL không trả lời; khi đó không
// số nào dùng được.
func (l *Ledger) Backlog(ctx context.Context) (Backlog, error) {
	var (
		b      = Backlog{Gaps: make(map[GapKind]int), Iocs: make(map[string]int), Packages: make(map[string]int)}
		due    sql.NullTime
		oldest float64 // Giây.
	)
	// Đồng hồ PostgreSQL vừa lùi thì created_at nằm ở tương lai; tuổi âm không có nghĩa nên chặn ở 0.
	if err := l.db.QueryRowContext(ctx, `
		SELECT (SELECT min(t.scan_from + make_interval(secs => v.every_seconds))
		    FROM scan_task t JOIN rule r USING (rule_id) JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version
		    WHERE t.kind = 'live' AND t.state = 'active' AND r.deleted_at IS NULL),
		  count(*), greatest(coalesce(extract(epoch FROM clock_timestamp() - min(created_at)), 0), 0)
		FROM alert_outbox WHERE published_at IS NULL`).Scan(&due, &b.Waiting, &oldest); err != nil {
		return Backlog{}, fmt.Errorf("đọc mốc của luật và outbox: %w", err)
	}
	b.Due, b.Oldest = due.Time, time.Duration(oldest*float64(time.Second))
	if err := each(ctx, l.db, func(rows *sql.Rows) error {
		var (
			kind GapKind
			n    int
		)
		if err := rows.Scan(&kind.Reason, &kind.State, &n); err != nil {
			return err
		}
		b.Gaps[kind] = n
		return nil
	}, `SELECT t.reason, t.state, count(*) FROM scan_task t JOIN rule r USING (rule_id)
		WHERE t.kind = 'gap' AND t.state IN ('active', 'waiting', 'lost') AND r.deleted_at IS NULL GROUP BY t.reason, t.state`); err != nil {
		return Backlog{}, fmt.Errorf("đếm khoảng trống phát hiện: %w", err)
	}
	if err := each(ctx, l.db, func(rows *sql.Rows) error {
		var (
			kind string
			n    int
		)
		if err := rows.Scan(&kind, &n); err != nil {
			return err
		}
		b.Iocs[kind] = n
		return nil
		// Cùng định nghĩa "đang hiệu lực" với câu so danh sách lúc nhập (06.17 mục 3.3).
	}, `SELECT e.kind, count(DISTINCT e.value) FROM ioc_entry AS e
		WHERE e.revoked_at IS NULL AND e.expires_at > now() AND NOT EXISTS (SELECT 1 FROM ioc_exclusion AS x WHERE x.value = e.value)
		GROUP BY e.kind`); err != nil {
		return Backlog{}, fmt.Errorf("đếm IoC đang hiệu lực: %w", err)
	}
	var retro float64 // Giây.
	if err := l.db.QueryRowContext(ctx, `SELECT coalesce(sum(extract(epoch FROM t.scan_to - t.scan_from)), 0)::float8,
		  count(*) FILTER (WHERE t.reason = 'ioc')
		FROM scan_task AS t WHERE t.kind = 'gap' AND t.state = 'active'
		  AND EXISTS (SELECT 1 FROM ioc_retro AS r WHERE r.task_id = t.task_id)`).Scan(&retro, &b.RetroTasks); err != nil {
		return Backlog{}, fmt.Errorf("cộng phần còn lại của đối chiếu lùi: %w", err)
	}
	b.Retro = time.Duration(retro * float64(time.Second))
	if err := each(ctx, l.db, func(rows *sql.Rows) error {
		var (
			state        string
			n, untrusted int
		)
		if err := rows.Scan(&state, &n, &untrusted); err != nil {
			return err
		}
		b.Packages[state] = n
		b.Untrusted += untrusted // Chỉ dòng "applied" khác 0.
		return nil
	}, `SELECT p.state, count(*), count(*) FILTER (WHERE p.state = 'applied' AND NOT p.key_ids && trust.key_ids)
		FROM rule_package p CROSS JOIN rule_package_trust trust GROUP BY p.state`); err != nil {
		return Backlog{}, fmt.Errorf("đếm gói luật: %w", err)
	}
	return b, nil
}
