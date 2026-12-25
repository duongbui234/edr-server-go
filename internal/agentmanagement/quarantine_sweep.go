package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
)

const (
	// exceptionSweepEvery: nhịp chỉnh ngoại lệ theo trạng thái lệnh, cùng nhịp với lượt quét hạn của lệnh.
	exceptionSweepEvery = 30 * time.Second
	// exceptionSweepBatch: số bản cài tối đa một lượt; phần còn lại để lượt sau.
	exceptionSweepBatch = 500
	// quarantineSweepTimeout: hạn của một lượt, để PostgreSQL treo không giữ mãi một kết nối của pool chung.
	quarantineSweepTimeout = time.Minute
	// quarantinePurgeEvery: nhịp xoá theo hạn lưu.
	quarantinePurgeEvery = time.Hour
	// quarantinePurgeBatch: số dòng một giao dịch, để không giữ khoá lâu.
	quarantinePurgeBatch = 500
	// inventoryStaleAfter: Agent gửi bản kê mỗi 24 giờ, nên quá hai chu kỳ là đường bản kê có vấn đề (LLD 9.4 mục 12).
	inventoryStaleAfter = 48 * time.Hour
)

// QuarantineSweeper giữ ngoại lệ tệp khớp với kết quả của lệnh khôi phục, xoá dữ liệu quá hạn và đếm Agent lâu không gửi bản
// kê (LLD 9.4 mục 6.3, 4.1, 12).
//
// Có năm chỗ kết thúc lệnh: kết quả từ Agent, người dùng huỷ, hết hạn, thu hồi chứng chỉ, khôi phục database; bản cũ cũng kết
// thúc lệnh khi đang lùi. Một vòng quét xét trạng thái cuối thì không sót chỗ nào, và tiến trình chết giữa chừng thì lượt sau
// làm tiếp. Nhiều bản Agent Management chạy song song được, vì mỗi bản cài được khoá trước khi sửa.
type QuarantineSweeper struct {
	db      *sql.DB
	now     func() time.Time // Đồng hồ Agent Management, cho phép tính online.
	log     *slog.Logger
	metrics *QuarantineMetrics
	notices *PolicyNotices // Báo Gateway khi danh sách ngoại lệ đổi; nil thì Agent nhận ở lần đối chiếu 60 giây.
}

// NewQuarantineSweeper dựng vòng quét trên pool role runtime db; bên gọi phải chạy Run.
func NewQuarantineSweeper(db *sql.DB, now func() time.Time, log *slog.Logger, metrics *QuarantineMetrics, notices *PolicyNotices) *QuarantineSweeper {
	return &QuarantineSweeper{db: db, now: now, log: log, metrics: metrics, notices: notices}
}

// Run quét theo nhịp tới khi ctx bị huỷ. Lỗi chỉ ghi log; lượt sau làm lại. Ba việc độc lập nhau: việc này hỏng thì việc kia
// vẫn chạy.
func (s *QuarantineSweeper) Run(ctx context.Context) {
	var purgedAt time.Time
	for ctx.Err() == nil {
		s.step(ctx, "chưa chỉnh được ngoại lệ tệp theo kết quả lệnh", s.Sweep)
		s.step(ctx, "chưa đếm được Agent có bản kê quá cũ", s.CountStale)
		if now := s.now(); now.Sub(purgedAt) >= quarantinePurgeEvery || now.Before(purgedAt) {
			purgedAt = now
			s.step(ctx, "chưa xoá được dữ liệu cách ly quá hạn lưu", s.Purge)
		}
		_ = sleepContext(ctx, exceptionSweepEvery) // Lỗi duy nhất là ctx bị huỷ, điều kiện vòng lặp đã kiểm.
	}
}

// step chạy work với hạn quarantineSweepTimeout và ghi log failure khi nó lỗi mà không phải vì dịch vụ đang dừng.
func (s *QuarantineSweeper) step(ctx context.Context, failure string, work func(context.Context) error) {
	workCtx, cancel := context.WithTimeout(ctx, quarantineSweepTimeout)
	defer cancel()
	if err := work(workCtx); err != nil && ctx.Err() == nil {
		s.log.WarnContext(ctx, failure, "err", err)
	}
}

// Sweep chạy một lượt chỉnh ngoại lệ theo cả hai chiều: gỡ ngoại lệ của lệnh không thành, và bật lại ngoại lệ mà vòng này đã
// gỡ khi lệnh rốt cuộc về Xong. Mỗi bản cài một giao dịch; bản cài đang bị khoá để lượt sau.
//
// Một bản cài hỏng không chặn các bản cài khác. Trả lỗi đầu tiên gặp phải.
func (s *QuarantineSweeper) Sweep(ctx context.Context) error {
	agents, err := s.unsettledAgents(ctx)
	if err != nil {
		return err
	}
	var changed []uuid.UUID
	var failed error // Lỗi đầu tiên; các bản cài sau thường hỏng vì cùng lý do.
	for _, agentID := range agents {
		moved, err := s.settle(ctx, agentID)
		if err != nil && failed == nil {
			failed = err
		}
		if moved {
			changed = append(changed, agentID)
		}
		if ctx.Err() != nil {
			break
		}
	}
	s.notices.Changed(nil, changed)
	return failed
}

// unsettledAgents tìm các bản cài có ngoại lệ lệch với trạng thái lệnh, tối đa exceptionSweepBatch. ended_at do Agent Management
// ghi còn mốc 30 ngày tính bằng giờ PostgreSQL; hai đồng hồ lệch vài phút không đổi gì với một khoảng dài như vậy.
func (s *QuarantineSweeper) unsettledAgents(ctx context.Context) ([]uuid.UUID, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT x.agent_id FROM agent_file_exception x JOIN agent_command c USING (command_id)
		WHERE x.removed_at IS NULL AND c.state IN `+restoreNotDone+`
		UNION -- Chiều ngược lại: lệnh vừa thành Xong trong 30 ngày. Tính từ lúc kết quả tới, vì Máy có thể tắt nhiều tháng rồi mới báo.
		SELECT x.agent_id FROM agent_file_exception x JOIN agent_command c USING (command_id)
		WHERE c.ended_at > statement_timestamp() - interval '30 days' AND x.removed_reason = 'restore_not_done' AND c.state = 'succeeded'
		LIMIT $1`, exceptionSweepBatch)
	if err != nil {
		return nil, fmt.Errorf("tìm ngoại lệ lệch với lệnh: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var agents []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("đọc bản cài có ngoại lệ lệch: %w", err)
		}
		agents = append(agents, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt bản cài có ngoại lệ lệch: %w", err)
	}
	return agents, nil
}

// settle chỉnh mọi ngoại lệ của một bản cài trong một giao dịch rồi tính lại danh sách gửi xuống.
//
// Ngoại lệ người dùng đã gỡ thì không bao giờ được bật lại, dù lệnh về Xong. Trả changed khi danh sách gửi Agent đổi; false
// khi bản cài đang bị khoá. Lỗi là lỗi database.
func (s *QuarantineSweeper) settle(ctx context.Context, agentID uuid.UUID) (changed bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("mở giao dịch chỉnh ngoại lệ: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var locked int
	err = tx.QueryRowContext(ctx, `SELECT 1 FROM agent WHERE agent_id = $1 FOR NO KEY UPDATE SKIP LOCKED`, agentID).Scan(&locked)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("khoá bản cài để chỉnh ngoại lệ: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_file_exception x
		SET removed_at = CASE WHEN c.state = 'succeeded' THEN NULL ELSE statement_timestamp() END,
		    removed_reason = CASE WHEN c.state = 'succeeded' THEN NULL ELSE 'restore_not_done' END
		FROM agent_command c
		WHERE c.command_id = x.command_id AND x.agent_id = $1
		  AND ((x.removed_at IS NULL AND c.state IN `+restoreNotDone+`)
		    OR (x.removed_reason = 'restore_not_done' AND c.state = 'succeeded'))`, agentID); err != nil {
		return false, fmt.Errorf("chỉnh ngoại lệ theo kết quả lệnh: %w", err)
	}
	if changed, err = rebuildExceptions(ctx, tx, agentID); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit chỉnh ngoại lệ: %w", err)
	}
	return changed, nil
}

// CountStale cập nhật số Agent online có khai danh sách ngoại lệ tệp mà bản kê đủ gần nhất quá inventoryStaleAfter. Khai mục đó
// là phải gửi bản kê; không có cờ riêng. Agent chưa từng có bản kê đủ thì tính từ lúc đăng ký, nên Agent vừa nâng cấp hiện
// trong số đo vài giây tới khi bản kê đầu tiên tới.
//
// Trả lỗi khi không đọc được PostgreSQL; khi đó số đo không đổi.
func (s *QuarantineSweeper) CountStale(ctx context.Context) error {
	var stale int
	if err := s.db.QueryRowContext(ctx, machinePresenceClock+`
		SELECT count(*)
		FROM agent a`+machineConnectionJoin+`
		JOIN agent_policy ap ON ap.agent_id = a.agent_id AND ap.section = $4 AND ap.supported
		LEFT JOIN agent_quarantine_inventory i ON i.agent_id = a.agent_id
		WHERE a.lifecycle IN ('active', 'lost') AND state.connection = 'online'
		  AND COALESCE(i.complete_at, a.enrolled_at) < presence_clock.as_of - make_interval(secs => $5)`,
		s.now(), agentpresencecontract.SilenceTimeout.Seconds(), 0.0, // Ngưỡng mất liên lạc lâu không đổi việc online.
		contract.PolicySectionFileExceptions, inventoryStaleAfter.Seconds()).Scan(&stale); err != nil {
		return fmt.Errorf("đếm Agent có bản kê quá cũ: %w", err)
	}
	s.metrics.setStale(stale)
	return nil
}

// Purge xoá dấu của tệp đã rời khu cách ly quá QuarantineGoneRetention và ngoại lệ đã gỡ quá FileExceptionRetention. Tệp đang
// cách ly và ngoại lệ còn hiệu lực không bao giờ tự xoá. Hai mốc giờ đều do PostgreSQL ghi nên so bằng đồng hồ của nó.
//
// Trả lỗi khi PostgreSQL lỗi; phần đã xoá giữ nguyên và lượt sau làm tiếp.
func (s *QuarantineSweeper) Purge(ctx context.Context) error {
	for _, purge := range []struct {
		query string        // Câu xoá một lô; $1 là số giây giữ, $2 là số dòng.
		keep  time.Duration // Hạn lưu.
	}{
		{`DELETE FROM agent_quarantine_item WHERE (agent_id, item_id) IN (
			SELECT agent_id, item_id FROM agent_quarantine_item
			WHERE NOT present AND received_at < statement_timestamp() - make_interval(secs => $1)
			ORDER BY received_at LIMIT $2 FOR UPDATE SKIP LOCKED)`, contract.QuarantineGoneRetention},
		{`DELETE FROM agent_file_exception WHERE command_id IN (
			SELECT command_id FROM agent_file_exception
			WHERE removed_at < statement_timestamp() - make_interval(secs => $1)
			ORDER BY removed_at LIMIT $2 FOR UPDATE SKIP LOCKED)`, contract.FileExceptionRetention},
	} {
		for {
			result, err := s.db.ExecContext(ctx, purge.query, purge.keep.Seconds(), quarantinePurgeBatch)
			if err != nil {
				return fmt.Errorf("xoá dữ liệu cách ly quá hạn lưu: %w", err)
			}
			n, err := result.RowsAffected()
			if err != nil {
				return fmt.Errorf("xoá dữ liệu cách ly quá hạn lưu: %w", err)
			}
			if n < quarantinePurgeBatch {
				break
			}
		}
	}
	return nil
}
