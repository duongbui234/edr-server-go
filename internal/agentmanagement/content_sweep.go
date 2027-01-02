package agentmanagement

// Lượt quét của phần bộ nhận diện (06.20 mục 26.4 và 27.4). Mỗi 15 giây, trong một giao dịch giữ khoá content_rollout: sửa các
// mốc nằm ở tương lai, xem đồng hồ PostgreSQL có nhảy hay dịch vụ có vừa dừng không, cho đồng hồ thử chạy, rồi hỏi bản đang thử
// đã đủ điều kiện ra mọi Máy chưa. Kết luận là một lý do thì giữ bản lại, ghi cảnh báo chờ gửi (content_alert.go). Cuối lượt tính
// phiên bản mới nhất và lời nhắc 7 ngày. Giao dịch nên dịch vụ chết giữa chừng thì chạy lại làm đúng một lần.

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

const (
	contentSweepEvery   = 15 * time.Second // Nhịp của lượt quét.
	contentSweepTimeout = 30 * time.Second // Hạn của một lượt: thiếu nó thì PostgreSQL treo giữ vòng quét mãi.
	// contentClockSlack: đồng hồ PostgreSQL và đồng hồ đơn điệu của tiến trình lệch quá khoảng này giữa hai lượt quét là đồng hồ
	// đã nhảy. Cũng là khoảng không quét đủ để coi là dịch vụ vừa dừng (mục 27.4).
	contentClockSlack = 2 * time.Minute
)

// ContentSweeper chạy lượt quét. Nhiều tiến trình Agent Management chạy song song được: khoá content_rollout xếp chúng lần lượt.
type ContentSweeper struct {
	db      *sql.DB          // Pool role runtime.
	now     func() time.Time // Đồng hồ tiến trình; chỉ đo khoảng cách giữa hai lượt quét, không so với giờ trong database.
	log     *slog.Logger
	metrics *ContentMetrics // nil thì không đo.
	audit   *audit.Recorder // Kiểm toán của việc tự ra, cùng giao dịch với nó.
	notices *PolicyNotices  // Báo mọi Agent sau khi bản mới ra; nil thì chúng nhận ở lần đối chiếu 60 giây.
	jitter  time.Duration   // Khoảng chờ ngẫu nhiên ghi vào nội dung lúc ra mọi Máy.

	// Mốc của lần so đồng hồ gần nhất: giờ tiến trình và giờ PostgreSQL đọc cùng lúc. Zero khi chưa đọc được lần nào. Chỉ
	// goroutine của vòng quét dùng.
	procMark, storedMark time.Time
}

// NewContentSweeper dựng lượt quét. jitter là Config.ContentJitter, như đường bấm nút.
func NewContentSweeper(db *sql.DB, now func() time.Time, log *slog.Logger, metrics *ContentMetrics, recorder *audit.Recorder,
	notices *PolicyNotices, jitter time.Duration) *ContentSweeper {
	return &ContentSweeper{db: db, now: now, log: log, metrics: metrics, audit: recorder, notices: notices, jitter: jitter}
}

// Run lấy mốc đồng hồ ngay lúc khởi động rồi quét mỗi 15 giây tới khi ctx bị huỷ, mỗi giờ dọn một lượt. Lỗi chỉ ghi log: lượt
// sau làm lại.
func (s *ContentSweeper) Run(ctx context.Context) {
	if err := s.MarkClock(ctx); err != nil && ctx.Err() == nil {
		s.log.WarnContext(ctx, "chưa lấy được mốc đồng hồ cho lượt quét bộ nhận diện", "err", err)
	}
	var purged time.Time // Lần dọn gần nhất theo đồng hồ tiến trình; zero là chưa dọn lần nào.
	for ctx.Err() == nil {
		if err := s.Sweep(ctx); err != nil && ctx.Err() == nil {
			s.log.WarnContext(ctx, "chưa quét được việc phát hành bộ nhận diện", "err", err)
		}
		if now := s.now(); purged.IsZero() || now.Sub(purged).Abs() >= contentPurgeEvery {
			if err := s.Purge(ctx); err == nil {
				purged = now
			} else if ctx.Err() == nil {
				s.log.WarnContext(ctx, "chưa dọn được dữ liệu phát hành bộ nhận diện", "err", err) // Lượt sau thử lại.
			}
		}
		_ = sleepContext(ctx, contentSweepEvery) // Lỗi duy nhất là ctx bị huỷ, điều kiện vòng lặp đã kiểm.
	}
}

// MarkClock ghi mốc đầu tiên để so hai đồng hồ. Lấy lúc khởi động chứ không ở lượt quét đầu, nếu không lần nhảy ở giữa bị bỏ
// sót. Trả lỗi database.
func (s *ContentSweeper) MarkClock(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, contentSweepTimeout)
	defer cancel()
	var stored time.Time
	if err := s.db.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&stored); err != nil {
		return fmt.Errorf("đọc giờ PostgreSQL: %w", err)
	}
	s.procMark, s.storedMark = s.now(), stored
	return nil
}

// contentSweepResult là những gì một lượt quét đã làm, để ghi số đo và log sau commit.
type contentSweepResult struct {
	jumped   bool        // Đồng hồ PostgreSQL vừa nhảy.
	unsure   int         // Số Máy thử chưa ổn.
	released string      // Phiên bản vừa tự ra mọi Máy; rỗng khi không.
	groups   []uuid.UUID // Nhóm cần báo nội dung đã đổi.
	held     string      // Lý do bản đang thử vừa bị giữ lại ở lượt này; rỗng khi không.
	isHeld   bool        // Sau lượt này bản đang thử có đang bị giữ không, cho số đo.
}

// Sweep chạy một lượt. Trả lỗi database hay kiểm toán; khi đó không có gì được ghi.
func (s *ContentSweeper) Sweep(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, contentSweepTimeout)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch quét: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.
	state, err := lockContentRollout(ctx, tx)
	if err != nil {
		return err
	}
	proc := s.now() // Đọc cạnh giờ PostgreSQL, để hai quãng trôi so được với nhau.
	result, err := s.sweepTx(ctx, tx, state.now, proc)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit lượt quét: %w", err)
	}
	s.procMark, s.storedMark = proc, state.now // Sau commit: lượt hỏng thì lần sau vẫn thấy lần nhảy.
	s.metrics.swept(result.unsure, result.jumped, result.isHeld)
	if result.jumped {
		s.log.WarnContext(ctx, "đồng hồ PostgreSQL đã nhảy, bản đang thử được tính giờ lại")
	}
	if result.released != "" {
		s.log.InfoContext(ctx, "bộ nhận diện đang thử đã tự ra mọi Máy", "version", result.released)
	}
	if result.held != "" {
		s.log.WarnContext(ctx, "bộ nhận diện đang thử bị giữ lại", "reason", result.held)
	}
	s.notices.groupsChanged(result.groups) // Rỗng khi không có gì đổi. Mất thông báo thì lượt đối chiếu 60 giây bù.
	return nil
}

// sweepTx là thân một lượt quét theo đúng thứ tự của mục 26.4. tx đang giữ khoá content_rollout, now là giờ PostgreSQL đọc sau
// khi có khoá, proc là giờ tiến trình cùng lúc. Trả việc đã làm, hoặc lỗi.
func (s *ContentSweeper) sweepTx(ctx context.Context, tx *sql.Tx, now, proc time.Time) (contentSweepResult, error) {
	var result contentSweepResult
	open, err := readOpenReleases(ctx, tx)
	if err != nil {
		return result, err
	}
	trial, hasTrial := open[contract.ContentStageTrial]
	if hasTrial {
		// Giữ dòng danh mục trước khi đụng Status, đúng thứ tự khoá. Gói đã mất thì câu kết luận tự thấy.
		if _, err := tx.ExecContext(ctx, `SELECT 1 FROM package_catalog WHERE kind = 'content' AND version = $1 FOR SHARE`, trial.version.String()); err != nil {
			return result, fmt.Errorf("giữ gói bộ nhận diện đang thử: %w", err)
		}
	}
	if err := fixFutureContentTimes(ctx, tx, now); err != nil { // Bước 1.
		return result, err
	}
	if result.jumped, err = s.checkContentClock(ctx, tx, now, proc); err != nil { // Bước 2.
		return result, err
	}
	if hasTrial {
		if err := startTrialClock(ctx, tx); err != nil { // Bước 3.
			return result, err
		}
		if err := s.decideTrial(ctx, tx, now, open, &result); err != nil { // Bước 4.
			return result, err
		}
	}
	if err := remindContentImport(ctx, tx, now); err != nil { // Bước 5.
		return result, err
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM content_release WHERE stage = 'trial' AND held_at IS NOT NULL)`).Scan(&result.isHeld); err != nil {
		return result, fmt.Errorf("đọc việc giữ lại cho số đo: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE content_rollout SET last_sweep_at = $1`, now); err != nil { // Bước 6.
		return result, fmt.Errorf("ghi giờ lượt quét: %w", err)
	}
	return result, nil
}

// fixFutureContentTimes sửa các mốc nằm ở tương lai (mục 26.4 bước 1). Trả lỗi database.
func fixFutureContentTimes(ctx context.Context, tx *sql.Tx, now time.Time) error {
	// Giờ nhận nằm ở tương lai là ghi lúc đồng hồ PostgreSQL nhanh. Không biết thật ra Máy báo lúc nào, nên coi như nửa giờ nay
	// chưa nghe gì: để yên, hay kéo về đúng lúc này, thì một Máy đã chết trông như vừa báo. Máy còn sống báo lại trong vài phút.
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_status_report SET content_at = $1::timestamptz - interval '31 minutes',
			content_steady_from = CASE WHEN content_steady_from > $1 THEN $1::timestamptz - interval '31 minutes' ELSE content_steady_from END -- Status kế tiếp cách quá 5 phút nên quãng báo đều tự tính lại.
		WHERE content_at > $1::timestamptz + interval '1 minute'`, now); err != nil {
		return fmt.Errorf("kéo giờ Status ở tương lai về: %w", err)
	}
	// Đồng hồ nhảy tới rồi về ngay giữa hai lượt quét thì mục 27.4 không thấy, mà Máy xin nạp đúng lúc đó trông như "vừa được
	// phép" cả ngày.
	if _, err := tx.ExecContext(ctx, `
		UPDATE content_load SET asked_at = LEAST(asked_at, $1),
			loaded_at = CASE WHEN loaded_at > $1 THEN $1 ELSE loaded_at END,
			written_off_at = CASE WHEN written_off_at > $1 THEN $1 ELSE written_off_at END
		WHERE release_id = (SELECT release_id FROM content_release WHERE stage = 'trial')
		  AND GREATEST(asked_at, loaded_at, written_off_at) > $1::timestamptz + interval '1 minute'`, now); err != nil {
		return fmt.Errorf("kéo giờ xin nạp ở tương lai về: %w", err)
	}
	return nil
}

// checkContentClock xét đồng hồ nhảy và dịch vụ vừa dừng lâu (mục 27.4). Đồng hồ nhảy thì bản đang thử được thử lại từ đầu; dịch
// vụ vừa dừng thì chỉ dời resumed_at, để hai hạn giữ lại được tính lại. Trả true khi đồng hồ đã nhảy, hoặc lỗi database.
func (s *ContentSweeper) checkContentClock(ctx context.Context, tx *sql.Tx, now, proc time.Time) (bool, error) {
	var stopped, ahead bool
	if err := tx.QueryRowContext(ctx, `
		SELECT last_sweep_at < $1::timestamptz - make_interval(secs => $2),
		       EXISTS (SELECT 1 FROM content_release WHERE stage = 'trial' -- Một mốc của bản đang thử nằm quá 5 phút ở tương lai.
		               AND GREATEST(waiting_since, clock_from, held_at, paused_at) > $1::timestamptz + interval '5 minutes')
		FROM content_rollout`, now, contentClockSlack.Seconds()).Scan(&stopped, &ahead); err != nil {
		return false, fmt.Errorf("đọc mốc của lượt quét trước: %w", err)
	}
	jumped := ahead || !s.storedMark.IsZero() && (now.Sub(s.storedMark)-proc.Sub(s.procMark)).Abs() > contentClockSlack
	if !jumped {
		if stopped {
			if _, err := tx.ExecContext(ctx, `UPDATE content_rollout SET resumed_at = $1`, now); err != nil {
				return false, fmt.Errorf("ghi lúc dịch vụ chạy lại: %w", err)
			}
		}
		return false, nil
	}
	for _, query := range []string{
		`UPDATE content_rollout SET resumed_at = $1`,
		// Không biết đã thử thật bao lâu, nên thử lại từ đầu, tính từ lúc có Máy báo đang chạy bản này.
		`UPDATE content_release SET waiting_since = $1, clock_from = NULL WHERE stage = 'trial'`,
		// Mốc ở tương lai thì kéo về lúc này. Không dùng LEAST: nó đổi NULL thành $1.
		`UPDATE content_release SET held_at = CASE WHEN held_at > $1 THEN $1 ELSE held_at END,
			paused_at = CASE WHEN paused_at > $1 THEN $1 ELSE paused_at END,
			released_at = CASE WHEN released_at > $1 THEN $1 ELSE released_at END,
			effective_from = CASE WHEN effective_from > $1 THEN $1 ELSE effective_from END
		WHERE stage <> 'ended'`,
		`UPDATE content_load SET asked_at = $1, loaded_at = CASE WHEN loaded_at IS NOT NULL THEN $1::timestamptz END,
			written_off_at = CASE WHEN written_off_at > $1 THEN $1 ELSE written_off_at END,
			first_asked_at = LEAST(first_asked_at, $1::timestamptz) -- Mốc đếm tệp cách ly chỉ được kéo về, không đẩy tới.
		WHERE release_id = (SELECT release_id FROM content_release WHERE stage = 'trial')`,
	} {
		if _, err := tx.ExecContext(ctx, query, now); err != nil {
			return false, fmt.Errorf("tính giờ lại sau khi đồng hồ nhảy: %w", err)
		}
	}
	return true, nil
}

// startTrialClock cho đồng hồ thử chạy khi đã có Máy thật sự chạy bản đang thử (mục 26.4 bước 3, Q21). Trả lỗi database.
func startTrialClock(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE content_release r SET clock_from = GREATEST(x.first_loaded, r.waiting_since) -- Nạp xong trước lần bấm gần nhất thì tính từ lần bấm.
		FROM (
			SELECT min(GREATEST(l.loaded_at, s.content_steady_from)) AS first_loaded -- Báo đã nạp rồi mất mạng: tính từ lúc báo lại.
			FROM content_release t
			JOIN content_load l ON l.release_id = t.release_id AND l.loaded_at IS NOT NULL
			JOIN agent_status_report s ON s.agent_id = l.agent_id
			WHERE t.stage = 'trial' AND s.content_version = t.version
			  AND s.content_mark >= t.first_mark -- Dấu nhỏ hơn: tin ghi lúc mất mạng, khi Máy còn dùng bản này theo một lần phát hành trước.
			  AND s.content_at >= t.waiting_since -- Status server nhận trước lần bấm thì chưa chứng minh Máy còn chạy bản này.
		) x
		WHERE r.stage = 'trial' AND r.clock_from IS NULL AND x.first_loaded IS NOT NULL
		  AND r.held_at IS NULL AND r.paused_at IS NULL -- Đang bị giữ hay tạm dừng thì đồng hồ thử chưa được chạy.`); err != nil {
		return fmt.Errorf("cho đồng hồ thử chạy: %w", err)
	}
	return nil
}

// contentTrialVerdictSQL là câu kết luận về bản đang thử (mục 26.4). $1 là giờ PostgreSQL đọc sau khi khoá content_rollout. Trả
// một dòng khi có bản đang thử, không bị giữ và không tạm dừng: 'release', một lý do giữ lại, hoặc NULL là chờ tiếp; kèm số Máy
// thử chưa ổn. Một câu lệnh nên mọi vế đọc cùng một ảnh chụp.
const contentTrialVerdictSQL = `
	WITH cur AS (
		SELECT r.*, r.clock_from + make_interval(hours => r.trial_hours) AS deadline FROM content_release r
		WHERE r.stage = 'trial' AND r.held_at IS NULL AND r.paused_at IS NULL
	), f AS (` + contentTrialFactsSQL + `
	), fresh AS (` + contentTrialFreshSQL + `
	)
	SELECT CASE
		-- Máy thử đã thấy một dấu mà database không có: database vừa quay về bản cũ (mục 27.3). Đã thấy, không cần đã làm theo.
		WHEN EXISTS (SELECT 1 FROM agent a` + contentTargetJoin + `
		             JOIN agent_status_report s ON s.agent_id = a.agent_id
		             WHERE s.content_seen > ro.last_mark AND a.lifecycle IN ('active', 'lost')
		               AND (ctg.group_id IS NOT NULL OR EXISTS (SELECT 1 FROM content_load l WHERE l.release_id = ctr.release_id AND l.agent_id = a.agent_id))) THEN 'restored'
		WHEN fresh.failures > 0 THEN 'load_failed'
		WHEN fresh.files > 10 THEN 'quarantine'
		WHEN cur.clock_from IS NULL THEN CASE WHEN $1 >= cur.waiting_since + interval '24 hours'
			AND $1 >= ro.resumed_at + interval '1 hour' THEN 'not_loaded' END -- Dịch vụ vừa chạy lại thì cho Máy một giờ để nối và nạp.
		WHEN $1 < cur.deadline THEN NULL
		WHEN ` + contentTrialReadySQL + ` AND k.version IS NOT NULL THEN 'release'
		WHEN $1 >= GREATEST(cur.deadline, ro.resumed_at, cur.waiting_since) + interval '24 hours'
			THEN CASE WHEN k.version IS NULL THEN 'package_missing' ELSE 'silent' END
	END, f.unsure
	FROM cur CROSS JOIN f CROSS JOIN fresh CROSS JOIN content_rollout ro
	LEFT JOIN package_catalog k ON k.kind = 'content' AND k.version = cur.version AND k.manifest_sha256 = cur.manifest_sha256`

// contentAutoReleaseDetails là audit_events.details của một lần tự ra (mục 31).
type contentAutoReleaseDetails struct {
	Version      string `json:"version"`            // Bản vừa ra.
	ContentID    string `json:"content_id"`         // SHA-256 của manifest, dạng hex.
	TrialGroupID string `json:"trial_group_id"`     // Nhóm đã thử.
	TrialHours   int32  `json:"trial_hours"`        // Số giờ thử đã đặt.
	Loaded       int    `json:"loaded"`             // Số Máy đã nạp.
	Failed       int    `json:"failed"`             // Số Máy nạp lỗi.
	Unsure       int    `json:"unsure"`             // Số Máy còn chưa ổn.
	Replaced     string `json:"replaced,omitempty"` // Bản đang phát hành trước đó.
}

// decideTrial hỏi kết luận: release thì đưa bản đang thử ra mọi Máy, một lý do thì giữ lại, NULL thì chờ. open là các bản đang
// mở trước lượt này. Điền result. Trả lỗi database hay kiểm toán.
func (s *ContentSweeper) decideTrial(ctx context.Context, tx *sql.Tx, now time.Time, open map[string]openRelease, result *contentSweepResult) error {
	var verdict sql.NullString
	err := tx.QueryRowContext(ctx, contentTrialVerdictSQL, now).Scan(&verdict, &result.unsure)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // Đang bị giữ hay tạm dừng.
	}
	if err != nil {
		return fmt.Errorf("hỏi kết luận về bản đang thử: %w", err)
	}
	if !verdict.Valid {
		return nil // Chờ tiếp.
	}
	if verdict.String != "release" {
		return s.holdTrial(ctx, tx, now, open[contract.ContentStageTrial], verdict.String, result)
	}
	trial := open[contract.ContentStageTrial]
	details := contentAutoReleaseDetails{Version: trial.version.String(), ContentID: hex.EncodeToString(trial.manifest), Unsure: result.unsure}
	if released, ok := open[contract.ContentStageReleased]; ok {
		details.Replaced = released.version.String()
	}
	var mark int64
	if err := tx.QueryRowContext(ctx, `
		SELECT r.mark, r.trial_group_id, r.trial_hours,
		       (SELECT count(*) FROM content_load WHERE release_id = r.release_id AND state = 'loaded'),
		       (SELECT count(*) FROM content_load WHERE release_id = r.release_id AND state = 'failed')
		FROM content_release r WHERE r.release_id = $1`, trial.id).
		Scan(&mark, &details.TrialGroupID, &details.TrialHours, &details.Loaded, &details.Failed); err != nil {
		return fmt.Errorf("đọc bản đang thử sắp ra: %w", err)
	}
	// Không cấp dấu mới: đây không phải quyết định của người, và Máy thử đã nạp đúng dấu này (mục 26.5).
	fragment, err := contentFragment(details.Version, trial.manifest, mark, s.jitter)
	if err != nil {
		return err
	}
	step := releaseStep{tx: tx, now: now, version: details.Version, manifest: trial.manifest, mark: mark, fragment: fragment}
	if err := step.vacateReleased(ctx); err != nil {
		return err
	}
	if err := step.promoteTrial(ctx); err != nil {
		return err
	}
	if err := finishContentChange(ctx, tx, now); err != nil {
		return err
	}
	event := operationEvent(audit.Event{ActorType: "system", ActorID: mtls.AgentManagement, RequestID: uuid.New()},
		contract.ContentAutoRelease, auditContentObject, trial.id.String())
	if err := writeAuditDetails(ctx, tx, s.audit, event, details); err != nil {
		return err
	}
	if result.groups, err = liveGroups(ctx, tx); err != nil {
		return err
	}
	result.released = details.Version
	return nil
}
