package identityaccess

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

var (
	// ErrAlreadyInitialized báo đã có lần admin init commit.
	ErrAlreadyInitialized = errors.New("đã khởi tạo Administrator đầu tiên")
	// ErrInvalidUsername báo tên không hợp lệ để lưu vào PostgreSQL.
	ErrInvalidUsername = errors.New("tên tài khoản phải có từ 1 đến 128 ký tự UTF-8")
	// ErrBootstrap báo lỗi hệ thống; chi tiết SQL có thể đính kèm dữ liệu bí mật.
	ErrBootstrap = errors.New("không khởi tạo được Administrator")
)

// Store giữ pool runtime và bộ ghi kiểm toán của Identity & Access.
type Store struct {
	db    *sql.DB
	audit *audit.Recorder
	log   *slog.Logger // Log vận hành của tiến trình, lấy từ recorder.
}

// NewStore dùng db đã mở với role runtime và recorder dùng chung của tiến trình.
func NewStore(db *sql.DB, recorder *audit.Recorder) *Store {
	return &Store{db: db, audit: recorder, log: recorder.Logger()}
}

// InitAdmin tạo Administrator đầu tiên bằng username và password do người
// triển khai nhập. operatorID lấy từ danh tính OS của tiến trình. Lỗi nghiệp
// vụ ghi bằng chứng riêng sau rollback; lỗi ghi audit huỷ toàn bộ thay đổi.
func (s *Store) InitAdmin(ctx context.Context, username string, password []byte, operatorID string) error {
	event := audit.Event{
		EventType:  "admin_bootstrap", // Loại kiểm toán của khởi tạo tại chỗ.
		ActorType:  "operator",        // Người vận hành chạy lệnh ở máy chủ.
		ActorID:    operatorID,
		Action:     "admin.init",
		ObjectType: "user",
		Outcome:    "success",
		RequestID:  uuid.New(), // Cùng ID cho bằng chứng và log lỗi của lần gọi này.
	}
	err := s.initAdmin(ctx, username, password, event)
	if err == nil {
		return nil
	}
	event.Outcome = "failure"
	switch {
	case errors.Is(err, ErrAlreadyInitialized):
		event.ReasonCode = "already_initialized"
	case errors.Is(err, ErrInvalidUsername):
		event.ReasonCode = "invalid_username"
	case errors.Is(err, ErrInvalidPassword):
		event.ReasonCode = "invalid_password"
	case errors.Is(err, audit.ErrWrite):
		event.ReasonCode = "audit_write_failed"
	default:
		event.ReasonCode = "bootstrap_failed"
	}
	// Giao dịch chính đã đóng. Giữ lần ghi bằng chứng có thời hạn riêng khi
	// yêu cầu gốc bị huỷ, và giữ nguyên lỗi khiến lệnh thất bại.
	auditCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	_ = s.audit.Record(auditCtx, s.db, event) // Recorder đã báo qua log và metric nếu ghi lỗi.
	return err
}

// initAdmin thực hiện giao dịch khởi tạo với dữ liệu và event của InitAdmin.
// Trả lỗi xác thực đầu vào, đã khởi tạo, lỗi audit hoặc lỗi hệ thống đã ẩn SQL.
func (s *Store) initAdmin(ctx context.Context, username string, password []byte, event audit.Event) error {
	if !utf8.ValidString(username) || strings.ContainsRune(username, 0) ||
		strings.TrimSpace(username) == "" || utf8.RuneCountInString(username) > 128 {
		return ErrInvalidUsername
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrBootstrap
	}
	defer func() { _ = tx.Rollback() }()
	var initialized bool
	// Cùng hàng khoá cho mọi lần init và thao tác bảo vệ Administrator cuối.
	if err := tx.QueryRowContext(ctx, `
		SELECT initialized_at IS NOT NULL FROM iam_security_policy WHERE singleton FOR UPDATE
	`).Scan(&initialized); err != nil {
		return ErrBootstrap
	}
	if initialized {
		return ErrAlreadyInitialized
	}

	id, now := uuid.New(), time.Now().UTC()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO iam_users (id, username, role, password_hash, password_changed_at, must_change_password, created_at)
		VALUES ($1, $2, 'administrator', $3, $4, false, $4)
	`, id, username, hash, now); err != nil {
		return ErrBootstrap
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE iam_security_policy SET initialized_at = $1 WHERE singleton
	`, now); err != nil {
		return ErrBootstrap
	}
	event.ObjectID = id.String()
	event.OccurredAt = now
	if err := s.audit.Write(ctx, tx, event); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return ErrBootstrap
	}
	return nil
}
