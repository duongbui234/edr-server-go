package agentmanagement

// Phần bộ nhận diện của việc khôi phục database (06.20 mục 27.3). Bản sao mang theo trạng thái của lúc sao lưu, còn mọi quyết
// định sau đó đã mất, nên bản đang thử bị giữ lại và bản đang phát hành bị tạm dừng tới khi một Administrator xem. Chạy từ lệnh
// "command restored", hoặc lúc Agent Management khởi động khi nó thấy bảng đã bị dựng lại mà chưa ai chạy lệnh.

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

// lockRestoredContent giữ bản đang thử và tạm dừng bản đang phát hành của bản sao vừa nạp, trong giao dịch tx. Không đụng
// content_load hay content_trial_file: lỗi, số tệp cách ly và lần xin chưa có kết quả đều là bằng chứng về bản đang thử. Ghi một
// cảnh báo chờ gửi khi bản đang thử mới bị giữ, và kiểm toán cho mỗi việc.
//
// Tham số:
//   - tx:       giao dịch của bên gọi; lỗi thì bên gọi phải rollback.
//   - recorder: kiểm toán; không ghi được thì không đổi gì.
//   - event:    người vận hành chạy lệnh, hoặc chính Agent Management.
//
// Trả lỗi database hay kiểm toán.
func lockRestoredContent(ctx context.Context, tx *sql.Tx, recorder *audit.Recorder, event audit.Event) error {
	state, err := lockContentRollout(ctx, tx)
	if err != nil {
		return err
	}
	now := state.now
	// revision vượt số cũ để trang mở từ trước lúc khôi phục không bấm được; last_mark vượt mọi dấu đã cấp sau bản sao, kể cả
	// khi máy chủ mới chậm hơn một giờ. database_ref nhận bản database này, để lần khởi động sau không làm lại.
	if _, err := tx.ExecContext(ctx, `
		UPDATE content_rollout SET resumed_at = $1,
			database_ref = (SELECT system_identifier FROM pg_control_system()) || '/' || tableoid,
			revision = GREATEST(revision + 1, (extract(epoch FROM $1::timestamptz) * 1000)::bigint),
			last_mark = GREATEST(last_mark, (extract(epoch FROM $1::timestamptz) * 1000)::bigint) + 3600000`, now); err != nil {
		return fmt.Errorf("ghi tình hình phát hành sau khôi phục: %w", err)
	}
	if err := holdRestoredTrial(ctx, tx, recorder, event, now); err != nil {
		return err
	}
	return pauseRestoredRelease(ctx, tx, recorder, event, now)
}

// holdRestoredTrial giữ bản đang thử của bản sao và xoá mốc đồng hồ thử, vì không biết đã thử thật bao lâu: Cho đi tiếp là thử
// lại đủ giờ. Bản đã bị giữ sẵn giữ nguyên lý do và không sinh cảnh báo mới. Trả lỗi database hay kiểm toán.
func holdRestoredTrial(ctx context.Context, tx *sql.Tx, recorder *audit.Recorder, event audit.Event, now time.Time) error {
	var (
		id      uuid.UUID
		version string
		content []byte
		held    bool
	)
	err := tx.QueryRowContext(ctx, `SELECT release_id, version, manifest_sha256, held_at IS NOT NULL FROM content_release WHERE stage = 'trial'`).
		Scan(&id, &version, &content, &held)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("đọc bản đang thử của bản sao: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE content_release SET held_at = COALESCE(held_at, $1), held_reason = COALESCE(held_reason, $2), clock_from = NULL
		WHERE stage = 'trial'`, now, contract.ContentHeldRestored); err != nil {
		return fmt.Errorf("giữ bản đang thử sau khôi phục: %w", err)
	}
	if held {
		return nil // Đã có cảnh báo và kiểm toán từ lần giữ đó.
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO content_alert (kind, version, occurred_at) VALUES ($1, $2, $3)`, contentAlertHeld, version, now); err != nil {
		return fmt.Errorf("ghi cảnh báo giữ lại: %w", err)
	}
	details := contentHoldDetails{Version: version, ContentID: hex.EncodeToString(content), Reason: contract.ContentHeldRestored}
	return writeAuditDetails(ctx, tx, recorder, operationEvent(event, contract.ContentHoldAction, auditContentObject, id.String()), details)
}

// pauseRestoredRelease tạm dừng bản đang phát hành của bản sao: có thể nó đã bị quay lại sau lúc sao lưu. Đang tạm dừng sẵn thì
// giữ nguyên. Trả lỗi database hay kiểm toán.
func pauseRestoredRelease(ctx context.Context, tx *sql.Tx, recorder *audit.Recorder, event audit.Event, now time.Time) error {
	var (
		id      uuid.UUID
		version string
	)
	err := tx.QueryRowContext(ctx, `
		UPDATE content_release SET paused_at = $1, paused_reason = $2 WHERE stage = 'released' AND paused_at IS NULL
		RETURNING release_id, version`, now, contract.ContentPausedRestored).Scan(&id, &version)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("tạm dừng bản đang phát hành sau khôi phục: %w", err)
	}
	details := contentDecisionDetails{ReleaseID: id.String(), Version: version, Stage: contract.ContentStageReleased, Reason: contract.ContentPausedRestored}
	return writeAuditDetails(ctx, tx, recorder, operationEvent(event, contract.ContentPauseAction, auditContentObject, id.String()), details)
}

// CheckRestoredContent tự nhận ra database vừa được dựng lại từ một bản sao mà chưa ai chạy "command restored" (06.20 mục 27.3,
// Đ46): nạp bản sao là xoá bảng rồi tạo lại, nên OID của content_rollout khác số chép trong cột database_ref. Chạy lúc khởi
// động, trước khi mở cổng gRPC, trước bên đọc Kafka và lượt quét. Khôi phục theo thời điểm hay chép ổ đĩa thì mọi số giữ nguyên
// và hàm này không nhận ra được.
//
// Trả true khi vừa giữ lại và tạm dừng; lỗi database hay kiểm toán, khi đó chưa có gì đổi.
func CheckRestoredContent(ctx context.Context, db *sql.DB, recorder *audit.Recorder, log *slog.Logger, metrics *ContentMetrics) (bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("mở giao dịch nhận bản database: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.
	var same bool
	// FOR UPDATE: hai tiến trình khởi động cùng lúc thì tiến trình sau thấy số đã ghi, và không giữ bản lại lần nữa.
	if err := tx.QueryRowContext(ctx, `
		SELECT database_ref = (SELECT system_identifier FROM pg_control_system()) || '/' || tableoid FROM content_rollout FOR UPDATE`).
		Scan(&same); err != nil {
		return false, fmt.Errorf("đọc mã của bản database: %w", err)
	}
	if same {
		return false, nil
	}
	event := audit.Event{ActorType: "system", ActorID: mtls.AgentManagement, RequestID: uuid.New()}
	if err := lockRestoredContent(ctx, tx, recorder, event); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit việc giữ lại sau khôi phục: %w", err)
	}
	metrics.restored()
	log.ErrorContext(ctx, `database vừa được dựng lại từ bản sao mà chưa chạy "command restored": bản đang thử bị giữ, bản đang phát hành `+
		`tạm dừng. Vẫn phải chạy lệnh đó cho các phần còn lại`)
	return true, nil
}
