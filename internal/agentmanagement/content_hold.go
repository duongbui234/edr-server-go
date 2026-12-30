package agentmanagement

// Giữ lại bản đang thử bất thường, lời nhắc 7 ngày, và lượt dọn của phần bộ nhận diện (06.20 mục 26.4, 30 và 32). Cả ba do
// lượt quét (content_sweep.go) gọi; cảnh báo ghi vào content_alert cùng giao dịch, content_alert.go gửi đi.

import (
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/google/uuid"

	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// Loại dòng content_alert (cột kind, CHECK của bảng).
const (
	contentAlertHeld  = "held"  // Bản đang thử bị giữ lại.
	contentAlertStale = "stale" // Quá 7 ngày chưa nhập bản mới.
)

const (
	contentPurgeEvery = time.Hour // Nhịp của lượt dọn (mục 32).
	contentPurgeBatch = 1000      // Số dòng tối đa mỗi bảng trong một lượt dọn, để giao dịch ngắn.
)

// contentHoldDetails là audit_events.details của một lần giữ lại (mục 31).
type contentHoldDetails struct {
	Version   string `json:"version"`    // Bản bị giữ.
	ContentID string `json:"content_id"` // SHA-256 của manifest, dạng hex.
	Reason    string `json:"reason"`     // Một trong contract.ContentHeld*.
	Loaded    int    `json:"loaded"`     // Số Máy đã nạp.
	Failed    int    `json:"failed"`     // Số Máy nạp lỗi.
	Unsure    int    `json:"unsure"`     // Số Máy còn chưa ổn.
}

// holdTrial giữ bản đang thử lại vì reason mà câu kết luận vừa trả: từ nay server không cho thêm Máy nào nạp nó, và chỉ một
// người bấm mới gỡ được. Cùng giao dịch: một cảnh báo chờ gửi và một dòng kiểm toán.
//
// Tham số: tx đang giữ khoá content_rollout; now là giờ PostgreSQL đọc sau khi có khoá; trial là bản đang thử. Điền result.
// Trả lỗi database hay kiểm toán.
func (s *ContentSweeper) holdTrial(ctx context.Context, tx *sql.Tx, now time.Time, trial openRelease, reason string, result *contentSweepResult) error {
	// restored: không biết đã thử thật bao lâu, nên Cho đi tiếp là thử lại từ đầu (mục 27.4). waiting_since thì Cho đi tiếp tự đặt lại.
	if _, err := tx.ExecContext(ctx, `
		UPDATE content_release SET held_at = $1, held_reason = $2, clock_from = CASE WHEN $2 = 'restored' THEN NULL ELSE clock_from END
		WHERE stage = 'trial'`, now, reason); err != nil {
		return fmt.Errorf("giữ bản đang thử lại: %w", err)
	}
	version := trial.version.String()
	if _, err := tx.ExecContext(ctx, `INSERT INTO content_alert (kind, version, occurred_at) VALUES ($1, $2, $3)`, contentAlertHeld, version, now); err != nil {
		return fmt.Errorf("ghi cảnh báo giữ lại: %w", err)
	}
	details := contentHoldDetails{Version: version, ContentID: hex.EncodeToString(trial.manifest), Reason: reason, Unsure: result.unsure}
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*) FILTER (WHERE state = 'loaded'), count(*) FILTER (WHERE state = 'failed')
		FROM content_load WHERE release_id = $1`, trial.id).Scan(&details.Loaded, &details.Failed); err != nil {
		return fmt.Errorf("đếm Máy của bản bị giữ: %w", err)
	}
	if err := finishContentChange(ctx, tx, now); err != nil { // Trang đang mở phải thấy trạng thái mới.
		return err
	}
	event := operationEvent(audit.Event{ActorType: "system", ActorID: mtls.AgentManagement, RequestID: uuid.New()},
		contract.ContentHoldAction, auditContentObject, trial.id.String())
	if err := writeAuditDetails(ctx, tx, s.audit, event, details); err != nil {
		return err
	}
	groups, err := liveGroups(ctx, tx) // Nội dung giao cho Máy thử đổi: chúng được giao lại bản đang phát hành.
	if err != nil {
		return err
	}
	result.groups, result.held = groups, reason
	return nil
}

// remindContentImport tính lại phiên bản cao nhất còn dùng được và ghi một cảnh báo khi quá 7 ngày chưa nhập bản nào cao hơn,
// rồi tối đa mỗi 7 ngày một lần (06.20 mục 30). Chưa nhập lần nào thì không nhắc. tx đang giữ khoá content_rollout, now là giờ
// PostgreSQL. Trả lỗi database.
func remindContentImport(ctx context.Context, tx *sql.Tx, now time.Time) error {
	// Trong danh mục, hoặc từng phát hành mà gói đã rời kho. Lần phát hành gần nhất bị đánh dấu lỗi thì không tính. Mốc nhập chỉ
	// tiến: gỡ một gói nhập nhầm thì phiên bản thấp xuống, nhưng lần nhập gần nhất không lùi; mốc ở tương lai thì kéo về.
	if _, err := tx.ExecContext(ctx, `
		UPDATE content_rollout SET newest_version = c.version,
			newest_imported_at = LEAST($1, CASE WHEN c.version = newest_version THEN newest_imported_at
				ELSE GREATEST(newest_imported_at, c.at) END)
		FROM (SELECT x.version, x.at
		      FROM (SELECT version, imported_at AS at FROM package_catalog WHERE kind = 'content'
		            UNION ALL SELECT version, max(started_at) FROM content_release GROUP BY version) x
		      WHERE NOT EXISTS (SELECT 1 FROM content_release b WHERE b.version = x.version AND b.bad_at IS NOT NULL
		                        AND b.mark = (SELECT max(mark) FROM content_release WHERE version = x.version))
		      ORDER BY string_to_array(x.version, '.')::int[] DESC, x.at LIMIT 1) c`, now); err != nil {
		return fmt.Errorf("tính phiên bản bộ nhận diện mới nhất: %w", err)
	}
	// Vế cuối: đồng hồ vừa được chỉnh lùi, nếu không lần nhắc ghi ở tương lai chặn mọi lần sau.
	if _, err := tx.ExecContext(ctx, `
		WITH due AS (
			UPDATE content_rollout SET reminded_at = $1
			WHERE $1 > newest_imported_at + interval '7 days'
			  AND (reminded_at IS NULL OR reminded_at <= $1::timestamptz - interval '7 days' OR reminded_at > $1::timestamptz + interval '5 minutes')
			RETURNING newest_version
		) INSERT INTO content_alert (kind, version, occurred_at) SELECT $2, newest_version, $1 FROM due`, now, contentAlertStale); err != nil {
		return fmt.Errorf("ghi lời nhắc nhập bộ nhận diện: %w", err)
	}
	return nil
}

// Purge dọn một lượt (06.20 mục 32): dòng theo Máy và theo tệp của lần phát hành đã kết thúc quá 30 ngày, và cảnh báo đã gửi
// quá 30 ngày, mỗi bảng tối đa contentPurgeBatch dòng. Bản ghi của lần phát hành giữ lại; bản đang phát hành chưa kết thúc nên
// không bị đụng. Trả lỗi database.
func (s *ContentSweeper) Purge(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, contentSweepTimeout)
	defer cancel()
	for _, query := range []string{
		`DELETE FROM content_load WHERE (release_id, agent_id) IN (
			SELECT l.release_id, l.agent_id FROM content_release r JOIN content_load l USING (release_id)
			WHERE r.ended_at < statement_timestamp() - interval '30 days' LIMIT $1)`,
		`DELETE FROM content_trial_file WHERE (release_id, agent_id, item_id) IN (
			SELECT f.release_id, f.agent_id, f.item_id FROM content_release r JOIN content_trial_file f USING (release_id)
			WHERE r.ended_at < statement_timestamp() - interval '30 days' LIMIT $1)`,
		`DELETE FROM content_alert WHERE occurrence_id IN (
			SELECT occurrence_id FROM content_alert WHERE published_at < statement_timestamp() - interval '30 days' LIMIT $1)`,
	} {
		if _, err := s.db.ExecContext(ctx, query, contentPurgeBatch); err != nil {
			return fmt.Errorf("dọn dữ liệu phát hành bộ nhận diện: %w", err)
		}
	}
	return nil
}
