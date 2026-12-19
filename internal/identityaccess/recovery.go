package identityaccess

import (
	"context"
	"database/sql"
	"errors"
	"net/netip"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

const (
	recoverAccessLost = "access_lost"      // Không còn phiên quản trị dùng được.
	recoverIPBlocked  = "admin_ip_blocked" // Dải IP đang dùng bị loại khỏi chính sách.
)

var (
	errRecoveryReason = errors.New("lý do phải là access_lost hoặc admin_ip_blocked")
	errRecoveryTarget = errors.New("không tìm thấy Administrator còn tồn tại theo ID")
	errRecoveryFailed = errors.New("không thể khôi phục Administrator")
)

// RecoverAdmin khôi phục Administrator id bằng mật khẩu tạm password. Biên CLI
// lấy operatorID từ danh tính OS, reason từ lựa chọn định sẵn và rescueCIDR từ
// tuyến kết nối cần mở lại. Trả lỗi đầu vào, đối tượng, mật khẩu, DB hoặc audit.
func (s *Store) RecoverAdmin(ctx context.Context, id uuid.UUID, password []byte, operatorID, reason string, rescueCIDR netip.Prefix) error {
	if operatorID == "" {
		return errRecoveryFailed
	}
	if reason != recoverAccessLost && reason != recoverIPBlocked {
		return errRecoveryReason
	}
	event := audit.Event{
		EventType:       "admin_recovery", // Kiểm toán đường khôi phục tại chỗ.
		ActorType:       "operator",       // Danh tính OS thay cho phiên Console.
		ActorID:         operatorID,
		Action:          "admin.recover",
		ObjectType:      "user",
		ObjectID:        id.String(),
		Outcome:         "success",
		OperationReason: reason,
		RequestID:       uuid.New(), // Nối lỗi vận hành với bằng chứng của lần gọi.
	}
	err := s.recoverAdmin(ctx, id, password, rescueCIDR, event)
	if err == nil {
		return nil
	}
	event.Outcome = "failure"
	switch {
	case errors.Is(err, errRecoveryTarget):
		event.ReasonCode = "not_found"
	case errors.Is(err, ErrInvalidPassword):
		event.ReasonCode = "invalid_password"
	case errors.Is(err, audit.ErrWrite):
		event.ReasonCode = "audit_write_failed"
	default:
		event.ReasonCode = "recovery_failed"
	}
	auditCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	_ = s.audit.Record(auditCtx, s.db, event)
	return err
}

// recoverAdmin thay mật khẩu, mở khoá, thêm CIDR nếu cần và ghi event trong cùng
// giao dịch. id, password, rescueCIDR và event đến từ yêu cầu đã kiểm của CLI.
func (s *Store) recoverAdmin(ctx context.Context, id uuid.UUID, password []byte, rescueCIDR netip.Prefix, event audit.Event) error {
	newHash, err := HashPassword(password)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return errRecoveryFailed
	}
	defer func() { _ = tx.Rollback() }()
	var version int64
	// Giữ cùng hàng khoá với sửa cấu hình và bảo vệ Administrator cuối cùng.
	if err := tx.QueryRowContext(ctx, "SELECT version FROM iam_security_policy WHERE singleton FOR UPDATE").Scan(&version); err != nil {
		return errRecoveryFailed
	}
	var oldHash string
	var credentialVersion int64
	err = tx.QueryRowContext(ctx, `
		SELECT password_hash, credential_version FROM iam_users
		WHERE id = $1 AND role = 'administrator' AND deleted_at IS NULL FOR UPDATE
	`, id).Scan(&oldHash, &credentialVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return errRecoveryTarget
	}
	if err != nil {
		return errRecoveryFailed
	}
	rules, err := readPasswordRules(ctx, tx)
	if err != nil {
		return errRecoveryFailed
	}
	if rules.violation(string(password)) != "" {
		return ErrInvalidPassword
	}
	used, err := passwordWasUsed(ctx, tx, id.String(), password, oldHash, rules.history)
	if err != nil {
		return errRecoveryFailed
	}
	if used {
		return ErrInvalidPassword
	}
	now := time.Now().UTC()
	if err := replacePassword(ctx, tx, id.String(), credentialVersion, oldHash, newHash, true, rules.history, now, "admin_recovery"); err != nil {
		return errRecoveryFailed
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE iam_users SET manually_locked = false, locked_until = NULL, failed_logins = 0 WHERE id = $1
	`, id); err != nil {
		return errRecoveryFailed
	}
	if rescueCIDR.IsValid() {
		cidrs, err := orderedAdminCIDRs([]netip.Prefix{rescueCIDR})
		if err != nil {
			return err
		}
		// Tăng version để bản chỉnh sửa mở trước lần cứu hộ không ghi đè CIDR mới.
		if _, err := tx.ExecContext(ctx, `
			UPDATE iam_security_policy
			SET version = version + 1, allowed_admin_cidrs = ARRAY(
				SELECT cidr FROM unnest(array_append(allowed_admin_cidrs, $1::cidr)) AS cidr ORDER BY cidr::text
			)
			WHERE singleton AND NOT ($1::cidr <<= ANY(allowed_admin_cidrs))
		`, cidrs[0]); err != nil {
			return errRecoveryFailed
		}
	}
	event.OccurredAt = now
	if err := s.audit.Write(ctx, tx, event); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return errRecoveryFailed
	}
	return nil
}
