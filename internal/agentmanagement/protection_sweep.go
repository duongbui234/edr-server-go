package agentmanagement

// Vòng quét mỗi phút của phần lớp bảo vệ:
//
//   - tìm Máy đang tắt hoặc lỗi rồi im lặng cho tới khi đủ 15 phút (LLD 9.4 mục 20.1, Q40);
//   - đếm số đo ở mục 26;
//   - mỗi giờ dọn dòng cũ (mục 23).

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
)

const (
	// protectionSweepEvery: nhịp của vòng quét.
	protectionSweepEvery = time.Minute
	// protectionSweepTimeout: hạn của một lượt. Thiếu nó thì PostgreSQL treo giữ vòng quét mãi, và số đo đứng yên.
	protectionSweepTimeout = 30 * time.Second
	// protectionSweepGap: hai lượt liền nhau cách quá khoảng này theo giờ PostgreSQL thì tiến trình vừa treo, database vừa
	// dừng, hoặc đồng hồ vừa nhảy.
	protectionSweepGap = 2 * time.Minute
	// protectionSteady: đường Status về phải thông liền chừng này thì mới xét Máy im lặng. Agent Management hay Redpanda
	// vừa dừng thì mọi Máy đều im lặng mà không Máy nào có lỗi.
	protectionSteady = 5 * time.Minute
	// protectionSweepLimit: số Máy nhiều nhất một lượt đưa vào cảnh báo.
	protectionSweepLimit = 1000
	// protectionPurgeEvery: nhịp dọn dòng cũ.
	protectionPurgeEvery = time.Hour
)

// protectionHeard báo có Máy nào của tổ chức gửi Status trong 3 phút quanh giờ $1 không. Cận trên chặn các giờ nhận ghi lúc
// đồng hồ chạy nhanh.
const protectionHeard = `
SELECT EXISTS (SELECT 1 FROM agent_status_report
  WHERE received_at > $1::timestamptz - interval '3 minutes' AND received_at <= $1::timestamptz + interval '3 minutes')`

// protectionSilent là câu ở LLD 9.4 mục 20.1, chép nguyên. $1 giờ PostgreSQL.
const protectionSilent = `
SELECT p.agent_id, p.state, p.reason FROM agent a JOIN agent_protection p USING (agent_id)
WHERE p.counted AND (p.sure OR p.away_ms > 0) -- Chưa chắc thì bỏ qua: Máy tắt nguồn bình thường cũng có thể gửi một tin "bị tắt" lúc dừng.
  AND p.alerted_at IS NULL AND p.state IN ('off', 'error') AND a.lifecycle IN ('active', 'lost')
  AND p.reported_at <= $1::timestamptz - interval '3 minutes' AND p.bad_ms + p.away_ms + extract(epoch FROM $1::timestamptz - p.reported_at) * 1000 >= 900000
ORDER BY p.reported_at LIMIT 1
FOR NO KEY UPDATE OF a, p SKIP LOCKED -- Đang có Status của Máy này: bỏ qua, lượt sau xét lại. Khoá cả p để đọc đúng bản mới nhất của nó.`

// protectionCounts đếm Máy cho số đo, bằng phép nối ở LLD 9.4 mục 24. $1 giờ, $2 ngưỡng im lặng, $3 ngưỡng mất liên lạc
// (giây). silent là Máy đang nối, từng báo, mà Status cuối đã quá ngưỡng im lặng.
const protectionCounts = machinePresenceClock + `
SELECT count(*) FILTER (WHERE protection.state = 'off'),
       count(*) FILTER (WHERE protection.state = 'error'),
       count(*) FILTER (WHERE protection.state = 'unknown' AND state.connection = 'online' AND NOT p.blank)
FROM agent a` + machineConnectionJoin + protectionJoin + `
WHERE a.lifecycle IN ('active', 'lost')`

// protectionPurges là ba câu dọn ở LLD 9.4 mục 23, theo thứ tự chạy. $1 giờ PostgreSQL. Mỗi câu nhiều nhất 1.000 dòng, để
// không giữ khoá lâu.
var protectionPurges = []string{
	// Cảnh báo đã gửi quá 30 ngày. Lịch sử lâu hơn nằm ở trang Cảnh báo.
	`DELETE FROM agent_protection_alert WHERE occurrence_id IN (
	   SELECT occurrence_id FROM agent_protection_alert WHERE published_at < $1::timestamptz - interval '30 days' LIMIT 1000)`,
	// Đợt không còn dòng nào. Đợt và dòng đầu của nó được ghi trong cùng một câu, nên đợt còn mở không bao giờ rỗng.
	`DELETE FROM agent_protection_burst WHERE burst_id IN (
	   SELECT b.burst_id FROM agent_protection_burst b
	   WHERE b.started_at < $1::timestamptz AND NOT EXISTS (SELECT 1 FROM agent_protection_alert r WHERE r.burst_id = b.burst_id) LIMIT 1000)`,
	// Trạng thái của bản cài đã kết thúc (huỷ đăng ký, gỡ, bị thay).
	`DELETE FROM agent_protection WHERE agent_id IN (
	   SELECT p.agent_id FROM agent_protection p JOIN agent a USING (agent_id)
	   WHERE a.lifecycle NOT IN ('active', 'lost') AND p.reported_at < $1::timestamptz LIMIT 1000)`,
}

// ProtectionSweeper chạy vòng quét. Nhiều bản Agent Management chạy song song được: mỗi bản tự nhớ đường đã thông từ lúc
// nào, và SKIP LOCKED tách các Máy.
type ProtectionSweeper struct {
	db *sql.DB
	// clock trả giờ PostgreSQL: mọi giờ mà vòng quét so đều là giờ đó.
	clock   func(context.Context) (time.Time, error)
	log     *slog.Logger
	metrics *ProtectionMetrics // nil thì không đo.

	since  time.Time // Đường Status về đã thông liền từ lúc này.
	last   time.Time // Giờ của lượt trước; zero khi chưa có lượt nào.
	purged time.Time // Giờ của lần dọn trước.
}

// NewProtectionSweeper dựng vòng quét. Lượt đầu chỉ ghi mốc: tiến trình vừa chạy thì chưa biết đường đã thông bao lâu.
//
// Tham số:
//   - db:      pool role runtime.
//   - clock:   giờ PostgreSQL; nil thì hỏi database (clock_timestamp). Bài thử đưa giờ của mình vào để không phải đợi.
//   - log:     log vận hành.
//   - metrics: số đo của phần lớp bảo vệ; nil thì không đo.
func NewProtectionSweeper(db *sql.DB, clock func(context.Context) (time.Time, error), log *slog.Logger,
	metrics *ProtectionMetrics) *ProtectionSweeper {
	if clock == nil {
		clock = func(ctx context.Context) (time.Time, error) {
			var now time.Time
			err := db.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now)
			return now, err
		}
	}
	return &ProtectionSweeper{db: db, clock: clock, log: log, metrics: metrics}
}

// Run chạy một lượt ngay rồi mỗi phút một lượt, cho tới khi ctx huỷ. Lượt lỗi chỉ ghi log; lượt sau làm lại.
func (s *ProtectionSweeper) Run(ctx context.Context) {
	ticker := time.NewTicker(protectionSweepEvery)
	defer ticker.Stop()
	for {
		if err := s.Sweep(ctx); err != nil && ctx.Err() == nil {
			s.log.ErrorContext(ctx, "chưa quét xong lớp bảo vệ", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Sweep chạy một lượt: xét Máy im lặng, đếm số đo, rồi dọn nếu đã tới giờ. Chỉ một goroutine gọi.
//
// Trả lỗi database; phần làm được trước lỗi đã commit, và lượt sau làm nốt.
func (s *ProtectionSweeper) Sweep(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, protectionSweepTimeout)
	defer cancel()
	now, err := s.clock(ctx)
	if err != nil {
		return fmt.Errorf("đọc giờ PostgreSQL: %w", err)
	}
	// Ba phần độc lập: phần này lỗi thì phần kia vẫn chạy.
	return errors.Join(s.silent(ctx, now), s.measure(ctx, now), s.purge(ctx, now))
}

// silent đưa vào cảnh báo các Máy đang tắt hoặc lỗi rồi im lặng cho tới khi đủ 15 phút, nhưng chỉ khi đường Status về đã
// thông liền 5 phút. Mốc đó được đặt lại khi: tiến trình vừa chạy; hai lượt cách nhau quá 2 phút; đồng hồ lùi; hoặc không
// Máy nào của tổ chức có Status trong 3 phút gần nhất.
func (s *ProtectionSweeper) silent(ctx context.Context, now time.Time) error {
	var heard bool
	if err := s.db.QueryRowContext(ctx, protectionHeard, now).Scan(&heard); err != nil {
		return fmt.Errorf("xem đường Status còn thông không: %w", err)
	}
	open := heard && !s.last.IsZero() && !now.Before(s.last) && now.Sub(s.last) <= protectionSweepGap
	s.last = now
	if !open {
		s.since = now
	}
	held := now.Sub(s.since) < protectionSteady
	s.metrics.sweepHeld(held)
	if held {
		return nil
	}
	for range protectionSweepLimit {
		found, err := s.raiseSilent(ctx, now)
		if err != nil || !found {
			return err
		}
	}
	return nil
}

// raiseSilent đưa một Máy im lặng vào cảnh báo, trong một giao dịch riêng. Trả false khi không còn Máy nào.
func (s *ProtectionSweeper) raiseSilent(ctx context.Context, now time.Time) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("mở giao dịch quét Máy im lặng: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	due := protectionDue{at: now} // lastedMs để trống: không ai biết Máy đã tắt thật bao lâu.
	err = tx.QueryRowContext(ctx, protectionSilent, now).Scan(&due.agentID, &due.state, &due.reason)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("tìm Máy im lặng đang tắt: %w", err)
	}
	if err := raiseProtectionAlert(ctx, tx, due); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit cảnh báo Máy im lặng: %w", err)
	}
	return true, nil
}

// measure đặt số đo số Máy theo trạng thái và tuổi của cảnh báo chưa gửi lâu nhất. Không đăng ký số đo thì không hỏi.
func (s *ProtectionSweeper) measure(ctx context.Context, now time.Time) error {
	if s.metrics == nil {
		return nil
	}
	var off, failed, silent int64
	err := s.db.QueryRowContext(ctx, protectionCounts, now, agentpresencecontract.SilenceTimeout.Seconds(),
		agentpresencecontract.SilenceTimeout.Seconds(), // Ngưỡng mất liên lạc: câu đếm không dùng, chỉ cần một giá trị.
	).Scan(&off, &failed, &silent)
	if err != nil {
		return fmt.Errorf("đếm Máy theo lớp bảo vệ: %w", err)
	}
	s.metrics.count(off, failed, silent)
	var age float64 // 0 khi không còn gì chờ.
	if err := s.db.QueryRowContext(ctx, `
		SELECT greatest(coalesce(extract(epoch FROM $1::timestamptz - min(created_at)), 0), 0)
		FROM agent_protection_alert WHERE published_at IS NULL`, now).Scan(&age); err != nil {
		return fmt.Errorf("đo cảnh báo lớp bảo vệ chưa gửi: %w", err)
	}
	s.metrics.unsentAge(age)
	return nil
}

// purge chạy ba câu dọn, mỗi giờ một lần.
func (s *ProtectionSweeper) purge(ctx context.Context, now time.Time) error {
	if !s.purged.IsZero() && now.Sub(s.purged).Abs() < protectionPurgeEvery {
		return nil
	}
	for _, query := range protectionPurges {
		if _, err := s.db.ExecContext(ctx, query, now); err != nil {
			return fmt.Errorf("dọn dữ liệu lớp bảo vệ: %w", err)
		}
	}
	s.purged = now
	return nil
}
