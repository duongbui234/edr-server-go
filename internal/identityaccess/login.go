package identityaccess

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// account là hàng tài khoản Login đọc trước và sau khi khoá.
type account struct {
	id                uuid.UUID
	username          string // Tên đăng nhập đã lưu, trả kèm phiên cho Console.
	role              string
	hash              string
	credentialVersion int64
	mustChange        bool
	passwordChanged   time.Time
	failedLogins      int
	lockedUntil       sql.NullTime
	manuallyLocked    bool
	deleted           bool
}

// readAccount đọc tài khoản theo username trong q (pool hoặc giao dịch).
// lock là "" khi đọc trước để băm, "FOR UPDATE" khi tuần tự hoá lần thử.
// Trả nil khi không có tài khoản, lỗi khi DB lỗi.
func readAccount(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, username, lock string) (*account, error) {
	a := &account{}
	err := q.QueryRowContext(ctx, `
		SELECT id, username, role, password_hash, credential_version, must_change_password, password_changed_at,
		       failed_logins, locked_until, manually_locked, deleted_at IS NOT NULL
		FROM iam_users WHERE username = $1 `+lock, username,
	).Scan(&a.id, &a.username, &a.role, &a.hash, &a.credentialVersion, &a.mustChange, &a.passwordChanged,
		&a.failedLogins, &a.lockedUntil, &a.manuallyLocked, &a.deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return a, err
}

// loginAttempt gom dữ liệu một lần đăng nhập để tạo bằng chứng.
type loginAttempt struct {
	ip        netip.Addr
	requestID uuid.UUID
	userID    uuid.UUID // Zero nếu tên không khớp tài khoản nào.
}

// event tạo bằng chứng auth.login. Lần thất bại không gán người thực hiện là
// người dùng chỉ dựa vào tên họ gửi (06.23 mục 4): actor là anonymous.
func (a loginAttempt) event(now time.Time, reason string) audit.Event {
	e := audit.Event{
		OccurredAt: now, EventType: "authentication", ActorType: "anonymous", ActorIP: a.ip,
		Action: contract.LoginAction, ObjectType: "user", Outcome: "failure", ReasonCode: reason,
		RequestID: a.requestID,
	}
	if a.userID != uuid.Nil {
		e.ObjectID = a.userID.String()
	}
	if reason == "" {
		e.ActorType, e.ActorID, e.Outcome = "user", a.userID.String(), "success"
	}
	return e
}

// Login xác thực tên, mật khẩu và IP Gateway quan sát, rồi cấp phiên mới.
// Mọi lý do từ chối trả cùng LOGIN_DENIED. Chỉ trả mã phiên sau khi phiên và
// audit đã commit; audit lỗi thì không cấp phiên (503).
func (s *AuthServer) Login(ctx context.Context, in *iam.LoginRequest) (*iam.LoginResponse, error) {
	ip, err := netip.ParseAddr(in.GetIp())
	if err != nil || ip.Zone() != "" || !loginText(in.GetUsername(), contract.MaxUsernameLength) ||
		!loginText(in.GetPassword(), contract.MaxPasswordLength) {
		return nil, errInvalidRequest
	}
	attempt := loginAttempt{ip: ip.Unmap(), requestID: requestUUID(in.GetRequestId())}
	password := []byte(in.GetPassword())
	defer clear(password)

	// Băm trước khi khoá để không giữ khoá hàng tài khoản trong lúc tính Argon2id.
	before, err := readAccount(ctx, s.store.db, in.GetUsername(), "")
	if err != nil {
		return nil, s.loginFailure(ctx, attempt, err)
	}
	var hash string
	if before != nil {
		hash = before.hash
	}
	matched, err := s.verify(ctx, password, hash)
	if err != nil {
		return nil, errUnavailable
	}

	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, errUnavailable
	}
	defer func() { _ = tx.Rollback() }()
	p, err := loadPolicy(ctx, tx, "FOR SHARE")
	if err != nil {
		return nil, s.loginFailure(ctx, attempt, err)
	}
	acc, err := readAccount(ctx, tx, in.GetUsername(), "FOR UPDATE")
	if err != nil {
		return nil, s.loginFailure(ctx, attempt, err)
	}
	if acc != nil {
		attempt.userID = acc.id
		// Hash đã đổi giữa lần đọc trước và lúc khoá: tính lại trên hash hiện hành.
		if before == nil || before.hash != acc.hash || before.credentialVersion != acc.credentialVersion {
			if matched, err = s.verify(ctx, password, acc.hash); err != nil {
				return nil, errUnavailable
			}
		}
	}
	now := s.clock()
	switch {
	case !p.ipAllowed(attempt.ip):
		return nil, s.deny(ctx, tx, attempt, now, "ip_not_allowed")
	case acc == nil || acc.deleted:
		return nil, s.deny(ctx, tx, attempt, now, "invalid_credentials")
	case acc.manuallyLocked:
		return nil, s.deny(ctx, tx, attempt, now, "account_locked")
	case acc.lockedUntil.Valid && now.Before(acc.lockedUntil.Time):
		// Trong hạn khoá: không đếm thêm, không kéo dài hạn khoá.
		return nil, s.deny(ctx, tx, attempt, now, "account_temporarily_locked")
	}
	if acc.lockedUntil.Valid {
		// Hết hạn khoá: chuỗi sai mới đếm lại từ đầu.
		acc.failedLogins = 0
	}
	if !matched {
		return nil, s.recordWrongPassword(ctx, tx, p, acc, attempt, now)
	}
	return s.issueSession(ctx, tx, p, acc, attempt, now)
}

// loginText kiểm giới hạn code point của OpenAPI trước khi băm hoặc truy vấn.
func loginText(text string, maxLength int) bool {
	return text != "" && utf8.ValidString(text) && utf8.RuneCountInString(text) <= maxLength &&
		!strings.ContainsRune(text, 0)
}

// loginFailure báo lỗi hệ thống của Login và trả 503, không lộ thông báo SQL.
func (s *AuthServer) loginFailure(ctx context.Context, attempt loginAttempt, err error) error {
	s.store.log.ErrorContext(ctx, "đăng nhập lỗi hệ thống", "request_id", attempt.requestID, "err_type", errorType(err))
	return errUnavailable
}

// deny đóng tx đang chỉ đọc rồi ghi bằng chứng từ chối bằng giao dịch riêng.
// Trả LOGIN_DENIED cho mọi reason.
func (s *AuthServer) deny(ctx context.Context, tx *sql.Tx, attempt loginAttempt, now time.Time, reason string) error {
	// Đóng giao dịch trước khi ghi để không giữ khoá hàng tài khoản lâu hơn cần.
	_ = tx.Rollback()
	auditCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	_ = s.store.audit.Record(auditCtx, s.store.db, attempt.event(now, reason))
	return errLoginDenied
}

// recordWrongPassword tăng bộ đếm sai của acc. Tới ngưỡng thì đặt hạn khoá,
// kết thúc phiên và thêm dòng outbox cảnh báo trong cùng giao dịch (ADR
// 0005). Audit đi sau savepoint: lỗi audit không làm mất bộ đếm hay khoá.
// Luôn trả LOGIN_DENIED khi commit được; 503 nếu không bảo toàn được cập nhật.
func (s *AuthServer) recordWrongPassword(ctx context.Context, tx *sql.Tx, p policy, acc *account, attempt loginAttempt, now time.Time) error {
	failed := acc.failedLogins + 1
	reason := "invalid_credentials"
	var lockedUntil any // NULL khi chưa tới ngưỡng.
	if failed >= p.failedLimit {
		until := now.Add(time.Duration(p.lockSeconds) * time.Second)
		lockedUntil, failed, reason = until, 0, "account_temporarily_locked"
		if err := endSessions(ctx, tx, acc.id, now, "account_locked"); err != nil {
			return s.loginFailure(ctx, attempt, err)
		}
		if err := enqueueAccountLock(ctx, tx, acc.id, now, until); err != nil {
			return s.loginFailure(ctx, attempt, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE iam_users SET failed_logins = $2, locked_until = $3 WHERE id = $1
	`, acc.id, failed, lockedUntil); err != nil {
		return s.loginFailure(ctx, attempt, err)
	}
	if err := s.writeSavepoint(ctx, tx, attempt.event(now, reason)); err != nil {
		return s.loginFailure(ctx, attempt, err)
	}
	if err := tx.Commit(); err != nil {
		return s.loginFailure(ctx, attempt, err)
	}
	return errLoginDenied
}

// issueSession cấp phiên cho acc đã đúng mật khẩu: ngắt chuỗi sai, đếm phiên
// còn hiệu lực, tạo mã phiên 32 byte và token CSRF độc lập. Đầy phiên thì chỉ
// commit việc ngắt chuỗi sai cùng audit thất bại và trả LOGIN_DENIED.
func (s *AuthServer) issueSession(ctx context.Context, tx *sql.Tx, p policy, acc *account, attempt loginAttempt, now time.Time) (*iam.LoginResponse, error) {
	if _, err := tx.ExecContext(ctx, `
		UPDATE iam_users SET failed_logins = 0, locked_until = NULL WHERE id = $1
	`, acc.id); err != nil {
		return nil, s.loginFailure(ctx, attempt, err)
	}
	var open int
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*) FROM iam_sessions
		WHERE user_id = $1 AND ended_at IS NULL AND idle_deadline > $2 AND absolute_deadline > $2
	`, acc.id, now).Scan(&open); err != nil {
		return nil, s.loginFailure(ctx, attempt, err)
	}
	if open >= p.maxSessions {
		if err := s.writeSavepoint(ctx, tx, attempt.event(now, "session_limit")); err != nil {
			return nil, s.loginFailure(ctx, attempt, err)
		}
		if err := tx.Commit(); err != nil {
			return nil, s.loginFailure(ctx, attempt, err)
		}
		return nil, errLoginDenied
	}
	// Mật khẩu tạm hoặc quá tuổi chỉ mở phiên hạn chế để đổi mật khẩu.
	restricted := acc.mustChange || (p.maxAgeDays > 0 &&
		!now.Before(acc.passwordChanged.AddDate(0, 0, p.maxAgeDays)))
	token, csrf := make([]byte, contract.SecretSize), make([]byte, contract.SecretSize)
	rand.Read(token) // crypto/rand không trả lỗi từ Go 1.24.
	rand.Read(csrf)
	absolute := now.Add(time.Duration(p.absoluteSeconds) * time.Second)
	idle := p.idleDeadline(now, absolute)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO iam_sessions (token_digest, user_id, credential_version, csrf_token, ip, restricted,
			created_at, last_active_at, idle_deadline, absolute_deadline)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7, $8, $9)
	`, digestOf(token), acc.id, acc.credentialVersion, csrf, attempt.ip.String(), restricted, now, idle, absolute); err != nil {
		return nil, s.loginFailure(ctx, attempt, err)
	}
	// Audit thành công không qua savepoint: ghi lỗi thì huỷ cả phiên (06.23 mục 4).
	if err := s.store.audit.Write(ctx, tx, attempt.event(now, "")); err != nil {
		return nil, errUnavailable
	}
	if err := tx.Commit(); err != nil {
		return nil, s.loginFailure(ctx, attempt, err)
	}
	return &iam.LoginResponse{SessionToken: token, Session: &iam.Session{
		UserId: acc.id.String(), Username: acc.username, Role: acc.role, PasswordChangeRequired: restricted, CsrfToken: csrf,
		IdleExpiresAt: timestamppb.New(idle), AbsoluteExpiresAt: timestamppb.New(absolute),
	}}, nil
}
