package agentmanagement

// Vòng quét của phần nâng cấp Agent (06.21 mục 9). Hiện chỉ có việc tính Máy im lặng: Máy đã được phép cài rồi khởi động
// lại mà không bao giờ báo gì nữa. Chỉ server nhận ra được Máy như vậy, và phải chắc rằng lỗi không ở phía server trước đã.

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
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
// dòng bản khác đang giữ.
type UpgradeSweeper struct {
	db      *sql.DB
	now     func() time.Time // Đồng hồ Agent Management; chỉ đo khoảng cách giữa các vòng, không so với giờ trong database.
	log     *slog.Logger
	metrics *UpgradeMetrics
	contact *GatewayContact
	watch   silenceWatch
}

// NewUpgradeSweeper dựng vòng quét; chưa vòng nào chạy nên thời gian chạy tốt bắt đầu từ 0.
//
// Tham số:
//   - db:      pool role runtime.
//   - now:     đồng hồ Agent Management, cùng đồng hồ với contact.
//   - log:     log vận hành.
//   - metrics: số đo của phần nâng cấp.
//   - contact: do server gRPC của cùng tiến trình cập nhật.
func NewUpgradeSweeper(db *sql.DB, now func() time.Time, log *slog.Logger, metrics *UpgradeMetrics, contact *GatewayContact) *UpgradeSweeper {
	return &UpgradeSweeper{db: db, now: now, log: log, metrics: metrics, contact: contact}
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

// Sweep chạy một vòng: xem server có đang chạy tốt không, rồi mới tính Máy im lặng.
//
// Trả lỗi khi PostgreSQL không chạy được câu nào đó; khi đó thời gian chạy tốt đếm lại từ đầu, vì lúc PostgreSQL hỏng thì
// Agent cũng không mở phiên được.
func (s *UpgradeSweeper) Sweep(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, upgradeSweepTimeout)
	defer cancel()
	now := s.now()
	steady, err := s.sweepSilent(ctx, now)
	if err != nil {
		s.watch.since, steady = now, 0
	}
	s.metrics.watching(steady)
	return err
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
