package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// Các mốc thời gian phía server của một lệnh (LLD 9.3 mục 5.3, 4.1, 11).
const (
	// commandSweepEvery: nhịp tìm lệnh quá hạn hoặc im lặng.
	commandSweepEvery = 30 * time.Second
	// commandSilence: Agent không có tin quá khoảng này thì server thôi chờ (Q11).
	commandSilence = 24 * time.Hour
	// commandMaxOpen: trần từ lúc Agent xác nhận, dù Agent vẫn báo tin (Đ10).
	// Thiếu nó, một bộ quét treo giữ chỗ của Máy mãi.
	commandMaxOpen = 7 * 24 * time.Hour
	// commandSteady: service phải chạy liền chừng này mới được xét im lặng. Agent
	// không báo được trong lúc service ngừng, nên lúc đó không phải lỗi của Agent.
	commandSteady = time.Hour
	// commandRetention: hạn lưu lệnh và đợt lệnh, tính từ lúc tạo (Đ7).
	commandRetention = 365 * 24 * time.Hour
	// commandPurgeEvery: nhịp xoá lệnh quá hạn lưu.
	commandPurgeEvery = time.Hour
	// commandSweepBatch: số dòng một giao dịch, để không giữ khoá lâu.
	commandSweepBatch = 500
)

// CommandSweeper kết thúc lệnh mà không ai kết thúc: quá hạn khi chưa gửi, Agent
// im lặng, hoặc mở quá lâu. Nó cũng xoá lệnh quá hạn lưu. Nhiều bản Agent
// Management chạy song song được, vì mỗi câu bỏ qua dòng bản khác đang giữ.
type CommandSweeper struct {
	db      *sql.DB
	now     func() time.Time // Đồng hồ Agent Management, cùng đồng hồ đặt hạn lệnh.
	log     *slog.Logger
	metrics *CommandMetrics
	// failedAt trả lần gần nhất consumer agent.cmdresult không đọc được Redpanda
	// hoặc không áp được kết quả; giờ 0 khi chưa từng hỏng.
	failedAt func() time.Time
	// steadySince: từ lúc này các lượt quét đều chạy được. Chỉ Run và Sweep dùng.
	steadySince time.Time
}

// NewCommandSweeper dựng bộ dọn lệnh; mốc hoạt động liền bắt đầu từ bây giờ.
//
// Tham số:
//   - db:      pool role runtime.
//   - now:     đồng hồ Agent Management.
//   - log:     log vận hành.
//   - metrics: số đo của đường lệnh.
//   - results: consumer agent.cmdresult, để biết lúc nào kết quả không đọc được.
//     Lỗi của consumer khác không tính, để một quyền đọc thiếu ở chỗ khác không
//     làm lệnh kẹt.
func NewCommandSweeper(db *sql.DB, now func() time.Time, log *slog.Logger, metrics *CommandMetrics, results *CommandConsumer) *CommandSweeper {
	return &CommandSweeper{db: db, now: now, log: log, metrics: metrics, failedAt: results.lastFailure, steadySince: now()}
}

// Run quét theo nhịp tới khi ctx bị huỷ. Lỗi chỉ ghi log; lượt sau làm lại.
func (s *CommandSweeper) Run(ctx context.Context) {
	var purgedAt time.Time
	for ctx.Err() == nil {
		if err := s.Sweep(ctx); err != nil && ctx.Err() == nil {
			s.log.WarnContext(ctx, "chưa quét được hạn của lệnh", "err", err)
		}
		if now := s.now(); now.Sub(purgedAt) >= commandPurgeEvery || now.Before(purgedAt) {
			purgedAt = now
			if err := s.Purge(ctx); err != nil && ctx.Err() == nil {
				s.log.WarnContext(ctx, "chưa xoá được lệnh quá hạn lưu", "err", err)
			}
		}
		_ = sleepContext(ctx, commandSweepEvery) // Lỗi duy nhất là ctx bị huỷ, điều kiện vòng lặp đã kiểm.
	}
}

// Sweep chạy một lượt: Chờ gửi quá hạn thành Hết hạn, rồi lệnh Agent không báo
// tin thành Không rõ kết quả (mục 5.3), rồi cập nhật số lệnh còn mở.
//
// Trả lỗi khi PostgreSQL không chạy được câu nào đó; khi đó mốc hoạt động liền
// bắt đầu lại.
func (s *CommandSweeper) Sweep(ctx context.Context) error {
	now := s.now()
	if now.Before(s.steadySince) {
		s.steadySince = now // Đồng hồ lùi: đếm lại, không để mốc nằm ở tương lai.
	}
	err := s.sweep(ctx, now)
	if err != nil {
		s.steadySince = now
	}
	return err
}

// sweep là thân của Sweep với một giờ now cố định cho cả lượt.
func (s *CommandSweeper) sweep(ctx context.Context, now time.Time) error {
	if err := s.finish(ctx, contract.CommandExpired, `
		SELECT command_id FROM agent_command WHERE state = 'pending' AND expires_at <= $1
		ORDER BY expires_at LIMIT $2 FOR UPDATE SKIP LOCKED`, now, commandSweepBatch); err != nil {
		return fmt.Errorf("lệnh quá hạn: %w", err)
	}
	if s.steady(now) {
		// Đã gửi mà còn hạn thì vẫn chờ, vì sẽ được gửi lại (Đ5).
		if err := s.finish(ctx, contract.CommandUnknown, `
			SELECT command_id FROM agent_command
			WHERE (state = 'sent' AND expires_at <= $1 AND last_activity_at <= $3)
			   OR (state IN ('received', 'running') AND (last_activity_at <= $3 OR received_at <= $4))
			ORDER BY last_activity_at LIMIT $2 FOR UPDATE SKIP LOCKED`,
			now, commandSweepBatch, now.Add(-commandSilence), now.Add(-commandMaxOpen)); err != nil {
			return fmt.Errorf("lệnh im lặng: %w", err)
		}
	}
	return s.countOpen(ctx)
}

// steady cho biết service đã nhận được tin của Agent liền commandSteady tới now:
// tiến trình đang chạy, PostgreSQL trả lời, và kết quả lệnh đọc và áp được.
func (s *CommandSweeper) steady(now time.Time) bool {
	since := s.steadySince
	if failed := s.failedAt(); failed.After(since) {
		since = failed
	}
	return now.Sub(since) >= commandSteady
}

// finish chuyển mọi lệnh do câu due chọn sang state, từng lô một giao dịch. Xoá luôn
// reason: lệnh đang chờ lịch (waiting_scan) mà Agent im lặng thì khi thành Không rõ kết
// quả, trang không được còn ghi là đang chờ.
//
// Tham số:
//   - state: trạng thái kết thúc.
//   - due:   câu SELECT command_id có khoá dòng; $1 là giờ của lượt quét, $2 là
//     số dòng một lô.
//   - args:  tham số của due, theo thứ tự.
func (s *CommandSweeper) finish(ctx context.Context, state, due string, args ...any) error {
	for {
		result, err := s.db.ExecContext(ctx, `
			WITH due AS (`+due+`)
			UPDATE agent_command c SET state = '`+state+`', ended_at = $1, reason = NULL
			FROM due WHERE c.command_id = due.command_id`, args...)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		s.metrics.countEnded(state, int(n))
		if n < commandSweepBatch {
			return nil
		}
	}
}

// countOpen cập nhật số đo lệnh chưa kết thúc theo từng trạng thái.
func (s *CommandSweeper) countOpen(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `
		SELECT state, count(*) FROM agent_command
		WHERE `+openState+` GROUP BY state`)
	if err != nil {
		return fmt.Errorf("đếm lệnh chưa kết thúc: %w", err)
	}
	open := map[string]int{}
	for rows.Next() {
		var (
			state string
			n     int
		)
		if err = rows.Scan(&state, &n); err != nil {
			break
		}
		open[state] = n
	}
	if err := errors.Join(err, rows.Err(), rows.Close()); err != nil {
		return fmt.Errorf("đếm lệnh chưa kết thúc: %w", err)
	}
	s.metrics.setOpen(open)
	return nil
}

// Purge xoá lệnh đã kết thúc và đợt lệnh tạo quá commandRetention. Lệnh chưa kết
// thúc được giữ, dù cũ tới đâu. Trả lỗi khi PostgreSQL lỗi; phần đã xoá giữ
// nguyên và lượt sau làm tiếp.
func (s *CommandSweeper) Purge(ctx context.Context) error {
	cutoff := s.now().Add(-commandRetention)
	for _, query := range []string{
		`DELETE FROM agent_command WHERE command_id IN (
			SELECT command_id FROM agent_command WHERE created_at < $1 AND ended_at IS NOT NULL
			ORDER BY created_at LIMIT $2 FOR UPDATE SKIP LOCKED)`,
		`DELETE FROM agent_command_batch WHERE batch_id IN (
			SELECT batch_id FROM agent_command_batch WHERE created_at < $1
			ORDER BY created_at LIMIT $2 FOR UPDATE SKIP LOCKED)`,
	} {
		for {
			result, err := s.db.ExecContext(ctx, query, cutoff, commandSweepBatch)
			if err != nil {
				return fmt.Errorf("xoá lệnh quá hạn lưu: %w", err)
			}
			if n, err := result.RowsAffected(); err != nil {
				return err
			} else if n < commandSweepBatch {
				break
			}
		}
	}
	return nil
}
