package agentmanagement

// Vòng quét của phần nâng cấp Agent (06.21 mục 9). Mỗi vòng, lần lượt: làm nốt khoá của một lần khôi phục nếu còn thiếu (mục
// 10.1); tính Máy im lặng, tức Máy đã được phép cài rồi khởi động lại mà không bao giờ báo gì nữa, và chỉ khi chắc rằng lỗi
// không ở phía server; ngừng phiên bản đủ lỗi; gửi cảnh báo của lần ngừng; cập nhật số đo; mỗi ngày một lần thì dọn phần quá hạn.
// Việc này lỗi không chặn việc sau.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

const (
	// upgradeSweepEvery: nhịp của vòng quét.
	upgradeSweepEvery = 15 * time.Second
	// upgradeSweepTimeout: hạn của một vòng. Thiếu nó thì PostgreSQL treo giữ vòng quét mãi, và số đo đứng yên ở giá trị tốt
	// cuối cùng.
	upgradeSweepTimeout = 30 * time.Second
	// upgradeSteady: server phải chạy tốt liền chừng này thì mới bắt đầu tính Máy im lặng (Q38). Bằng thời gian chờ một Máy,
	// nên Máy nào bị tính cũng đã có đủ ngần ấy lúc server sẵn sàng nhận nó.
	upgradeSteady = 30 * time.Minute
	// gatewayContactWithin: Agent Gateway phải vừa hỏi được tiến trình này trong khoảng đó. Gateway hỏi mỗi 10 giây, nên quá
	// 2 phút là đã hỏng nhiều lần liền.
	gatewayContactWithin = 2 * time.Minute
	// upgradeSweepGap: hai vòng liền nhau lệch quá khoảng này theo giờ PostgreSQL thì máy chủ vừa ngủ hoặc đồng hồ vừa nhảy.
	upgradeSweepGap = 2 * time.Minute
	// haltAlertTimeout: hạn gửi một cảnh báo ngừng. Redpanda không nhận được thì dòng ở lại cho vòng sau, thay vì ăn hết hạn
	// của vòng quét và giữ khoá dòng.
	haltAlertTimeout = 5 * time.Second
)

// settleSilentUpgrades kết thúc các lần cài không còn tin gì (06.21 mục 9.1). Mọi giờ ở đây đều do PostgreSQL ghi và so. Trả
// trạng thái mới của từng dòng, để đếm. 500 dòng một vòng; phần còn lại để vòng sau.
const settleSilentUpgrades = `
	UPDATE agent_upgrade u
	SET state = CASE WHEN late.done THEN 'upgraded' ELSE 'failed' END,
	    reason = CASE WHEN late.done THEN NULL ELSE 'silent' END,
	    detail = NULL, -- Không có lời giải thích nào từ Agent.
	    counted = true, -- Server đã cho phép lần này. Chỉ đếm lỗi mà không đếm lần lên được thì một bản tốt bị ngừng nhầm.
	    finished_at = statement_timestamp(), changed_at = statement_timestamp()
	FROM (SELECT q.agent_id, q.version, a.agent_version = q.version AS done -- Bản cài đã khai đúng phiên bản này chưa.
	      FROM agent_upgrade q JOIN agent a ON a.agent_id = q.agent_id
	      WHERE q.state = 'restarting' AND q.reported_at < statement_timestamp() - interval '30 minutes'
	        AND (a.agent_version = q.version -- Đã lên rồi, chỉ là dòng chưa đổi: không phải đợi gì thêm.
	             OR q.reported_at < statement_timestamp() - interval '2 hours' -- Không biết chắc cũng không đợi quá 2 giờ.
	             -- Có Máy khác nối mới vào được: sau lúc Máy này đáng lẽ đang nối lại, và đủ lâu để nó kịp thử.
	             OR q.reported_at + interval '10 minutes' <= (SELECT max(s.opened_at) FROM agent_session s
	               WHERE s.is_current AND s.opened_at <= statement_timestamp() - interval '10 minutes'))
	      ORDER BY q.reported_at LIMIT 500
	      FOR UPDATE OF q SKIP LOCKED) AS late -- Agent đang mở phiên giữ dòng này thì bỏ qua: nó không im lặng.
	WHERE u.agent_id = late.agent_id AND u.version = late.version
	RETURNING u.state`

// GatewayContact nhớ lần gần nhất tiến trình này trả lời được Agent Gateway một câu phải đọc PostgreSQL. Nó cho thấy cả ba bên
// đang chạy, nên vòng quét dùng nó để biết sự im lặng có phải lỗi của server không. Chỉ nói về chính tiến trình này: chạy hai
// bản Agent Management thì bản nào được Gateway hỏi sẽ tính.
type GatewayContact struct {
	now func() time.Time          // Đồng hồ Agent Management, cùng đồng hồ với vòng quét.
	at  atomic.Pointer[time.Time] // nil khi chưa trả lời lần nào. RPC ghi, vòng quét đọc.
}

// NewGatewayContact dựng bộ nhớ đó, chưa có lần trả lời nào. now là đồng hồ Agent Management.
func NewGatewayContact(now func() time.Time) *GatewayContact { return &GatewayContact{now: now} }

// answered ghi rằng vừa trả lời được. c nil thì bỏ qua: server gRPC dựng riêng trong lab không chạy vòng quét.
func (c *GatewayContact) answered() {
	if c != nil {
		now := c.now()
		c.at.Store(&now)
	}
}

// recent báo lần trả lời gần nhất cách now không quá gatewayContactWithin.
func (c *GatewayContact) recent(now time.Time) bool {
	at := c.at.Load()
	return at != nil && now.Sub(*at) <= gatewayContactWithin
}

// silenceWatch đo server đã chạy tốt liền bao lâu. Chỉ một goroutine dùng.
type silenceWatch struct {
	since  time.Time // Vòng xấu gần nhất, hoặc vòng đầu tiên, theo đồng hồ tiến trình.
	stored time.Time // Giờ PostgreSQL ở vòng trước; zero khi chưa có vòng nào.
}

// round tính một vòng quét.
//
// Tham số:
//   - now:      giờ tiến trình.
//   - stored:   giờ PostgreSQL, đọc trong vòng này.
//   - answered: Agent Gateway vừa hỏi được tiến trình này.
//
// Trả thời gian đã chạy tốt liền; 0 khi vòng này xấu hoặc là vòng đầu.
func (w *silenceWatch) round(now, stored time.Time, answered bool) time.Duration {
	good := answered && !w.stored.IsZero() && stored.Sub(w.stored).Abs() <= upgradeSweepGap && !now.Before(w.since)
	w.stored = stored
	if !good {
		w.since = now
	}
	return now.Sub(w.since)
}

// UpgradeSweeper chạy vòng quét của phần nâng cấp Agent. Nhiều bản Agent Management chạy song song được, vì mỗi câu bỏ qua
// dòng bản khác đang giữ, và việc ngừng xếp hàng sau một khoá chung.
type UpgradeSweeper struct {
	db      *sql.DB
	now     func() time.Time // Đồng hồ Agent Management; chỉ đo khoảng cách giữa các vòng, không so với giờ trong database.
	log     *slog.Logger
	metrics *UpgradeMetrics
	contact *GatewayContact
	audit   *audit.Recorder // Kiểm toán của việc ngừng và khoá, cùng giao dịch với chúng.
	alerts  *kgo.Client     // Producer ghi topic alert.raw; nil thì cảnh báo ngừng ở lại trong database.
	notices *PolicyNotices  // Báo Agent của các nhóm vừa bị ngừng; nil thì chúng nhận ở lần đối chiếu 60 giây.
	watch   silenceWatch
	skipped []string  // Các lần ngừng không dựng được cảnh báo, bỏ qua tới khi khởi động lại. Chỉ goroutine của vòng quét dùng.
	purged  time.Time // Lần dọn gần nhất thành công, theo đồng hồ Agent Management; zero khi chưa dọn lần nào.
}

// NewUpgradeSweeper dựng vòng quét; chưa vòng nào chạy nên thời gian chạy tốt bắt đầu từ 0.
//
// Tham số:
//   - db:      pool role runtime.
//   - now:     đồng hồ Agent Management, cùng đồng hồ với contact.
//   - log:     log vận hành.
//   - metrics: số đo của phần nâng cấp.
//   - contact: do server gRPC của cùng tiến trình cập nhật.
//   - recorder: kiểm toán của Agent Management.
//   - alerts:  producer của topic alert.raw.
//   - notices: bộ phát thông báo "policy đổi" đang chạy.
func NewUpgradeSweeper(db *sql.DB, now func() time.Time, log *slog.Logger, metrics *UpgradeMetrics, contact *GatewayContact,
	recorder *audit.Recorder, alerts *kgo.Client, notices *PolicyNotices) *UpgradeSweeper {
	return &UpgradeSweeper{
		db: db, now: now, log: log, metrics: metrics, contact: contact, audit: recorder, alerts: alerts, notices: notices,
		skipped: []string{}, // Khác nil: nil thành NULL trong SQL và "<> ALL(NULL)" không chọn dòng nào.
	}
}

// Run quét theo nhịp tới khi ctx bị huỷ. Lỗi chỉ ghi log; vòng sau làm lại.
func (s *UpgradeSweeper) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := s.Sweep(ctx); err != nil && ctx.Err() == nil {
			s.log.WarnContext(ctx, "chưa quét được các lần nâng cấp Agent", "err", err)
		}
		_ = sleepContext(ctx, upgradeSweepEvery) // Lỗi duy nhất là ctx bị huỷ, điều kiện vòng lặp đã kiểm.
	}
}

// Sweep chạy một vòng. Việc này lỗi không chặn việc sau, trừ một chỗ: chưa làm nốt được khoá của một lần khôi phục thì bỏ việc
// tính Máy im lặng và việc ngừng, vì các số đang đếm là của bản sao (06.21 mục 9). Sửa các mốc giờ nằm ở tương lai chạy trước
// việc tính im lặng, để Máy có mốc sai được tính từ giờ thật (mục 10).
//
// Thời gian server đã chạy tốt liền đếm lại từ đầu khi việc làm nốt khoá hay việc tính Máy im lặng lỗi: lúc PostgreSQL hỏng thì
// Agent cũng không mở phiên được. Lỗi của việc sửa mốc giờ, của việc ngừng, của Redpanda hay của việc dọn không làm vậy, nên một
// lỗi riêng của chúng không giữ Máy hỏng ở "Chờ khởi động lại" mãi. Việc sửa mốc lỗi không nói gì về Agent có nối được server
// không: nó chờ khoá cây, và dòng còn mốc ở tương lai thì việc tính im lặng không chọn, tức lệch về phía không ghi Lỗi.
//
// Trả mọi lỗi của vòng ghép lại.
func (s *UpgradeSweeper) Sweep(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, upgradeSweepTimeout)
	defer cancel()
	now := s.now()
	restored := CompleteRestoreLock(ctx, s.db, s.audit)
	repaired := s.repairClocks(ctx)
	var steady time.Duration
	var silent, halted error
	if restored == nil {
		steady, silent = s.sweepSilent(ctx, now)
	}
	if restored != nil || silent != nil {
		s.watch.since, steady = now, 0
	}
	s.metrics.watching(steady)
	if restored == nil {
		halted = s.halt(ctx)
	}
	return errors.Join(restored, repaired, silent, halted, s.publishHaltAlerts(ctx), s.observe(ctx), s.purge(ctx, now))
}

// repairClocks sửa các mốc nằm quá xa ở tương lai (06.21 mục 10). Chỉ lấy khoá cây nhóm khi thấy có mốc cần sửa, để vòng quét
// 15 giây một lần không xếp hàng cùng người đang sửa policy. Trả lỗi database, gồm cả khi chờ khoá quá hạn; vòng sau làm lại.
func (s *UpgradeSweeper) repairClocks(ctx context.Context) error {
	var needed bool
	if err := s.db.QueryRowContext(ctx, futureTimesExist, upgradeClockSlack.Seconds()).Scan(&needed); err != nil {
		return fmt.Errorf("tìm mốc giờ nằm ở tương lai: %w", err)
	}
	if !needed {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch sửa mốc giờ: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockGroupTree(ctx, tx); err != nil {
		return err
	}
	rows, err := repairFutureTimes(ctx, tx)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit sửa mốc giờ: %w", err)
	}
	if rows > 0 { // Bản khác có thể vừa sửa trong lúc chờ khoá.
		s.log.WarnContext(ctx, "đã sửa mốc giờ nằm ở tương lai; đồng hồ PostgreSQL từng chạy nhanh", "rows", rows)
	}
	return nil
}

// halt ngừng các phiên bản đủ lỗi rồi báo Agent của các nhóm đó. Trả lỗi database hay kiểm toán.
func (s *UpgradeSweeper) halt(ctx context.Context) error {
	groups, versions, err := haltFailingVersions(ctx, s.db, s.audit)
	if err != nil {
		return fmt.Errorf("ngừng phiên bản lỗi: %w", err)
	}
	if len(versions) > 0 {
		s.log.WarnContext(ctx, "đã ngừng phiên bản Agent vì nhiều Máy lỗi", "versions", versions)
		s.notices.groupsChanged(groups)
	}
	return nil
}

// publishHaltAlerts gửi mọi cảnh báo ngừng còn chờ. Trả lỗi database hoặc Redpanda của dòng đầu tiên không gửi được; dòng đó
// được gửi lại ở vòng sau.
func (s *UpgradeSweeper) publishHaltAlerts(ctx context.Context) error {
	if s.alerts == nil {
		return nil
	}
	for {
		attempt, cancel := context.WithTimeout(ctx, haltAlertTimeout)
		sent, err := publishNextHaltAlert(attempt, s.db, s.alerts, s.skipped)
		cancel()
		var bad *alertcontract.UnsendableError
		if errors.As(err, &bad) { // Đọc lại bao nhiêu lần cũng vậy: bỏ qua để dòng sau vẫn đi được.
			s.skipped = append(s.skipped, bad.OccurrenceID.String())
			s.log.ErrorContext(ctx, "bỏ qua cảnh báo ngừng không dựng được bản tin tới khi khởi động lại", "err", err)
			continue
		}
		if err != nil || !sent {
			return err
		}
	}
}

// observe đọc số phiên bản đang ngừng và việc nâng cấp có đang khoá không, cho số đo. Khoá tính cả lần khôi phục chưa khoá được,
// đúng như câu ở mục 4.2 đang chặn. Trả lỗi database.
func (s *UpgradeSweeper) observe(ctx context.Context) error {
	var halted int
	var locked bool
	if err := s.db.QueryRowContext(ctx, `
		SELECT (SELECT count(*) FROM agent_version_halt WHERE resumed_at IS NULL),
		       EXISTS (SELECT 1 FROM agent_upgrade_lock WHERE released_at IS NULL)
		       OR EXISTS (SELECT 1 FROM agent_restore_mark WHERE NOT upgrades_locked)`).Scan(&halted, &locked); err != nil {
		return fmt.Errorf("đọc tình trạng ngừng và khoá: %w", err)
	}
	s.metrics.observe(halted, locked)
	return nil
}

// purge dọn phần quá hạn, mỗi ngày một lần. now là giờ tiến trình lúc bắt đầu vòng; đồng hồ lùi cũng làm dọn ngay, thay vì chờ
// giờ đuổi kịp. Lỗi thì vòng sau thử lại.
func (s *UpgradeSweeper) purge(ctx context.Context, now time.Time) error {
	if !s.purged.IsZero() && now.Sub(s.purged).Abs() < upgradePurgeEvery {
		return nil
	}
	if err := PurgeUpgradeHistory(ctx, s.db); err != nil {
		return err
	}
	s.purged = now
	return nil
}

// sweepSilent là thân của Sweep. now là giờ tiến trình lúc bắt đầu vòng. Trả thời gian server đã chạy tốt liền, hoặc lỗi
// database.
func (s *UpgradeSweeper) sweepSilent(ctx context.Context, now time.Time) (steady time.Duration, err error) {
	var stored time.Time
	if err := s.db.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&stored); err != nil {
		return 0, fmt.Errorf("đọc giờ PostgreSQL: %w", err)
	}
	if steady = s.watch.round(now, stored, s.contact.recent(now)); steady < upgradeSteady {
		return steady, nil
	}
	rows, err := s.db.QueryContext(ctx, settleSilentUpgrades)
	if err != nil {
		return 0, fmt.Errorf("tính Máy im lặng: %w", err)
	}
	defer func() { _ = rows.Close() }()
	settled := map[string]int{} // Theo trạng thái mới của dòng.
	for rows.Next() {
		var state string
		if err := rows.Scan(&state); err != nil {
			return 0, fmt.Errorf("đọc Máy im lặng: %w", err)
		}
		settled[state]++
	}
	if err := rows.Err(); err != nil { // Câu bị huỷ giữa chừng thì không dòng nào đổi, nên chưa được đếm gì.
		return 0, fmt.Errorf("duyệt Máy im lặng: %w", err)
	}
	for state, machines := range settled {
		for range machines {
			s.metrics.finish(state)
		}
	}
	if len(settled) > 0 {
		s.log.InfoContext(ctx, "đã kết thúc các lần nâng cấp không còn tin", "silent", settled[contract.UpgradeFailed], "upgraded", settled[upgradeStoredUpgraded])
	}
	return steady, nil
}
