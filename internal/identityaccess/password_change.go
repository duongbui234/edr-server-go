package identityaccess

import (
	"context"
	"database/sql"
	"time"
	"unicode"
	"unicode/utf8"

	contract "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// passwordRules là phần chính sách áp dụng khi tạo hoặc thay mật khẩu.
type passwordRules struct {
	minLength int
	history   int
	uppercase bool
	lowercase bool
	digit     bool
	special   bool
}

// readPasswordRules đọc chính sách trong giao dịch đã giữ khoá hàng chính sách.
// Trả lỗi SQL nếu ảnh dữ liệu không có cấu hình hợp lệ.
func readPasswordRules(ctx context.Context, tx *sql.Tx) (passwordRules, error) {
	var rules passwordRules
	err := tx.QueryRowContext(ctx, `
		SELECT min_password_length, password_history_count, require_uppercase,
		       require_lowercase, require_digit, require_special_character
		FROM iam_security_policy WHERE singleton
	`).Scan(&rules.minLength, &rules.history, &rules.uppercase, &rules.lowercase, &rules.digit, &rules.special)
	return rules, err
}

// violation so mật khẩu nhập với chính sách đang giữ khoá. Trả mã lỗi cho
// quy tắc đầu tiên không đạt, hoặc chuỗi rỗng khi đạt tất cả quy tắc.
func (r passwordRules) violation(password string) string {
	if !utf8.ValidString(password) || utf8.RuneCountInString(password) > passwordMax {
		return contract.FieldPasswordTooLong
	}
	if utf8.RuneCountInString(password) < r.minLength {
		return contract.FieldPasswordTooShort
	}
	var uppercase, lowercase, digit, special bool
	for _, char := range password {
		uppercase = uppercase || unicode.IsUpper(char)
		lowercase = lowercase || unicode.IsLower(char)
		digit = digit || unicode.IsDigit(char)
		special = special || unicode.IsPunct(char) || unicode.IsSymbol(char)
	}
	switch {
	case r.uppercase && !uppercase:
		return contract.FieldPasswordUppercase
	case r.lowercase && !lowercase:
		return contract.FieldPasswordLowercase
	case r.digit && !digit:
		return contract.FieldPasswordDigit
	case r.special && !special:
		return contract.FieldPasswordSpecial
	default:
		return ""
	}
}

// passwordWasUsed so password ứng viên với currentHash của userID đã khoá
// và tối đa history hash cũ. Khi tắt lịch sử, bỏ qua cả hai phép so sánh.
// Trả lỗi SQL nếu không đọc được lịch sử, để lần thay mật khẩu dừng lại.
func passwordWasUsed(ctx context.Context, tx *sql.Tx, userID string, password []byte, currentHash string, history int) (bool, error) {
	if history == 0 {
		return false, nil
	}
	if VerifyPassword(password, currentHash) {
		return true, nil
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT password_hash FROM iam_password_history WHERE user_id = $1
		ORDER BY credential_version DESC LIMIT $2
	`, userID, history)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var hash string
		if err := rows.Scan(&hash); err != nil {
			return false, err
		}
		if VerifyPassword(password, hash) {
			return true, nil
		}
	}
	return false, rows.Err()
}

// replacePassword lưu oldHash của credentialVersion thay thế vào lịch sử,
// áp newHash cho userID đã khoá và vô hiệu mọi phiên tại giờ now của server.
// temporary điều khiển phiên đầu sau lần đặt lại, history giới hạn hash được
// giữ và reason là mã server dùng để kết thúc phiên. Bên gọi rollback nếu lỗi.
func replacePassword(ctx context.Context, tx *sql.Tx, userID string, credentialVersion int64, oldHash, newHash string, temporary bool, history int, now time.Time, reason string) error {
	if history > 0 {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO iam_password_history (user_id, credential_version, password_hash)
			VALUES ($1, $2, $3)
		`, userID, credentialVersion, oldHash); err != nil {
			return err
		}
	}
	// OFFSET giữ đúng số thế hệ gần nhất, kể cả tài khoản từng tắt lịch sử.
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM iam_password_history WHERE user_id = $1 AND credential_version IN (
			SELECT credential_version FROM iam_password_history WHERE user_id = $1
			ORDER BY credential_version DESC OFFSET $2
		)
	`, userID, history); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE iam_users
		SET password_hash = $2, password_changed_at = $3, must_change_password = $4,
		    credential_version = credential_version + 1
		WHERE id = $1
	`, userID, newHash, now, temporary); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `
		UPDATE iam_sessions SET ended_at = $2, end_reason = $3
		WHERE user_id = $1 AND ended_at IS NULL
	`, userID, now, reason)
	return err
}
