package identityaccess

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/protobuf/types/known/timestamppb"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// usersCursor là vị trí khoá (created_at, id) của hàng cuối trang trước.
type usersCursor struct {
	createdAt time.Time
	id        uuid.UUID
}

// encode trả cursor mờ base64url; client chỉ chuyển lại, không đọc nội dung.
func (c usersCursor) encode() string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.createdAt.UTC().Format(time.RFC3339Nano) + "|" + c.id.String()))
}

// decodeUsersCursor đọc lại cursor do encode tạo; sai định dạng thì trả false.
func decodeUsersCursor(text string) (usersCursor, bool) {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(text)
	if err != nil {
		return usersCursor{}, false
	}
	stamp, id, ok := strings.Cut(string(raw), "|")
	if !ok {
		return usersCursor{}, false
	}
	createdAt, err1 := time.Parse(time.RFC3339Nano, stamp)
	parsed, err2 := uuid.Parse(id)
	return usersCursor{createdAt: createdAt, id: parsed}, err1 == nil && err2 == nil
}

// ListUsers trả một trang tài khoản, kể cả tài khoản đã xoá mềm để đối chiếu.
// Không trả mật khẩu hay hash. Cursor sai định dạng trả INVALID_REQUEST.
func (s *AuthServer) ListUsers(ctx context.Context, in *iam.ListUsersRequest) (*iam.ListUsersResponse, error) {
	limit := int(in.GetLimit())
	if limit == 0 {
		limit = contract.DefaultUsersLimit
	}
	if limit < 1 || limit > contract.MaxUsersLimit {
		return nil, errInvalidRequest
	}
	// Cursor rỗng bắt đầu từ đầu; zero time và uuid.Nil nhỏ hơn mọi hàng thật.
	after := usersCursor{createdAt: time.Unix(0, 0)}
	if in.GetCursor() != "" {
		var ok bool
		if after, ok = decodeUsersCursor(in.GetCursor()); !ok {
			return nil, errInvalidRequest
		}
	}
	out := &iam.ListUsersResponse{}
	err := s.run(ctx, in.GetSession(), operation{action: contract.UsersReadAction, locks: readLocks},
		func(tx *sql.Tx, _ *caller, _ *audit.Event) error {
			now := s.clock()
			// Lấy dư một hàng để biết còn trang sau hay không.
			rows, err := tx.QueryContext(ctx, `
				SELECT id, username, role, must_change_password, created_at, manually_locked, locked_until, deleted_at
				FROM iam_users WHERE (created_at, id) > ($1, $2)
				ORDER BY created_at, id LIMIT $3
			`, after.createdAt, after.id, limit+1)
			if err != nil {
				return err
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var (
					id                    uuid.UUID
					createdAt             time.Time
					lockedUntil, deleteAt sql.NullTime
					user                  = &iam.User{}
				)
				if err := rows.Scan(&id, &user.Username, &user.Role, &user.PasswordChangeRequired, &createdAt,
					&user.ManuallyLocked, &lockedUntil, &deleteAt); err != nil {
					return err
				}
				if len(out.Items) == limit {
					last := out.Items[limit-1]
					out.NextCursor = usersCursor{createdAt: last.CreatedAt.AsTime(), id: uuid.MustParse(last.UserId)}.encode()
					break
				}
				user.UserId, user.CreatedAt = id.String(), timestamppb.New(createdAt)
				// Chỉ báo khoá tạm còn hiệu lực; mốc đã qua không còn ý nghĩa với người xem.
				if lockedUntil.Valid && now.Before(lockedUntil.Time) {
					user.LockedUntil = timestamppb.New(lockedUntil.Time)
				}
				if deleteAt.Valid {
					user.DeletedAt = timestamppb.New(deleteAt.Time)
				}
				out.Items = append(out.Items, user)
			}
			return rows.Err()
		})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// validUsername kiểm tên tài khoản: 1–128 code point UTF-8, không có ký tự
// điều khiển và không chỉ gồm khoảng trắng.
func validUsername(name string) bool {
	if !utf8.ValidString(name) || strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > contract.MaxUsernameLength {
		return false
	}
	return !strings.ContainsFunc(name, unicode.IsControl)
}

// CreateUser tạo tài khoản với mật khẩu tạm do Administrator đặt. Tài khoản
// mới phải đổi mật khẩu ở lần đăng nhập đầu. Trả 409 khi tên đã dùng, 422 khi
// mật khẩu không đạt chính sách đang có hiệu lực.
func (s *AuthServer) CreateUser(ctx context.Context, in *iam.CreateUserRequest) (*iam.CreateUserResponse, error) {
	if !validRole(in.GetRole()) {
		return nil, errInvalidRequest
	}
	password := []byte(in.GetTemporaryPassword())
	defer clear(password)
	// Băm trước khi mở giao dịch; chính sách được kiểm lại bên trong.
	hash, err := HashPassword(password)
	if err != nil && !errors.Is(err, ErrInvalidPassword) {
		return nil, errUnavailable
	}
	var created *iam.User
	err = s.run(ctx, in.GetSession(), operation{
		action: contract.UsersCreateAction, locks: readLocks, audit: true, eventType: "user_admin", objectType: "user",
	}, func(tx *sql.Tx, c *caller, event *audit.Event) error {
		fields := map[string]string{}
		if !validUsername(in.GetUsername()) {
			fields["username"] = contract.FieldInvalidUsername
		}
		if code := c.policy.rules.violation(in.GetTemporaryPassword()); code != "" {
			fields["temporary_password"] = code
		}
		if len(fields) > 0 {
			return validationError(fields)
		}
		id, now := uuid.New(), s.clock()
		_, err := tx.ExecContext(ctx, `
			INSERT INTO iam_users (id, username, role, password_hash, password_changed_at, must_change_password, created_at)
			VALUES ($1, $2, $3, $4, $5, true, $5)
		`, id, in.GetUsername(), in.GetRole(), hash, now)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return errNameExists
		}
		if err != nil {
			return err
		}
		event.ObjectID = id.String()
		created = &iam.User{
			UserId: id.String(), Username: in.GetUsername(), Role: in.GetRole(),
			PasswordChangeRequired: true, CreatedAt: timestamppb.New(now),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &iam.CreateUserResponse{User: created}, nil
}

// ChangeOwnPassword đổi mật khẩu của chính người gọi, kể cả trên phiên hạn
// chế. Luôn so mật khẩu hiện tại; thành công thì xoá cờ tạm, tăng thế hệ xác
// thực và kết thúc mọi phiên của tài khoản trong cùng giao dịch.
func (s *AuthServer) ChangeOwnPassword(ctx context.Context, in *iam.ChangeOwnPasswordRequest) (*iam.ChangeOwnPasswordResponse, error) {
	current, next := []byte(in.GetCurrentPassword()), []byte(in.GetNewPassword())
	defer clear(current)
	defer clear(next)
	newHash, err := HashPassword(next)
	if err != nil && !errors.Is(err, ErrInvalidPassword) {
		return nil, errUnavailable
	}
	err = s.run(ctx, in.GetSession(), operation{
		action: contract.ChangePasswordAction, locks: selfLocks, audit: true, eventType: "password", objectType: "user",
	}, func(tx *sql.Tx, c *caller, event *audit.Event) error {
		event.ObjectID = c.userID.String()
		var oldHash string
		var version int64
		if err := tx.QueryRowContext(ctx, `
			SELECT password_hash, credential_version FROM iam_users WHERE id = $1
		`, c.userID).Scan(&oldHash, &version); err != nil {
			return err
		}
		ok, err := s.verify(ctx, current, oldHash)
		if err != nil {
			return err
		}
		if !ok {
			return validationError(map[string]string{"current_password": contract.FieldCurrentPasswordIncorrect})
		}
		if code := c.policy.rules.violation(in.GetNewPassword()); code != "" {
			return validationError(map[string]string{"new_password": code})
		}
		used, err := passwordWasUsed(ctx, tx, c.userID.String(), next, oldHash, c.policy.rules.history)
		if err != nil {
			return err
		}
		if used {
			return validationError(map[string]string{"new_password": contract.FieldPasswordReused})
		}
		return replacePassword(ctx, tx, c.userID.String(), version, oldHash, newHash, false,
			c.policy.rules.history, s.clock(), "password_changed")
	})
	if err != nil {
		return nil, err
	}
	return &iam.ChangeOwnPasswordResponse{}, nil
}

// target là hàng tài khoản đích của thao tác quản trị, đã khoá FOR UPDATE.
type target struct {
	id             uuid.UUID
	role           string
	manuallyLocked bool
	hash           string
	version        int64
}

// lockTarget khoá tài khoản text (UUID từ đường dẫn) trong tx. Trả
// INVALID_REQUEST khi ID sai định dạng, NOT_FOUND khi không có hoặc đã xoá.
func lockTarget(ctx context.Context, tx *sql.Tx, text string) (*target, error) {
	id, err := uuid.Parse(text)
	if err != nil {
		return nil, errInvalidRequest
	}
	t := &target{id: id}
	err = tx.QueryRowContext(ctx, `
		SELECT role, manually_locked, password_hash, credential_version FROM iam_users
		WHERE id = $1 AND deleted_at IS NULL FOR UPDATE
	`, id).Scan(&t.role, &t.manuallyLocked, &t.hash, &t.version)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	return t, err
}

// keepsAdministrator trả LAST_ADMINISTRATOR nếu sau khi t mất quyền quản trị
// không còn Administrator nào chưa xoá và chưa khoá thủ công. Bên gọi đã giữ
// khoá FOR UPDATE trên hàng cấu hình nên hai thao tác không đếm song song.
func keepsAdministrator(ctx context.Context, tx *sql.Tx, t *target) error {
	if t.role != contract.RoleAdministrator || t.manuallyLocked {
		return nil
	}
	var others int
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*) FROM iam_users
		WHERE role = 'administrator' AND deleted_at IS NULL AND NOT manually_locked AND id <> $1
	`, t.id).Scan(&others); err != nil {
		return err
	}
	if others == 0 {
		return errLastAdministrator
	}
	return nil
}

// adminOperation chạy một thao tác quản trị trên tài khoản userID với hành
// động action: kiểm lại phiên dưới khoá cấu hình, khoá tài khoản đích rồi gọi
// apply. Audit ghi người thực hiện, đối tượng và kết quả.
func (s *AuthServer) adminOperation(ctx context.Context, req *iam.SessionRequest, action, userID string,
	apply func(tx *sql.Tx, t *target, now time.Time) error) error {
	return s.run(ctx, req, operation{
		action: action, locks: adminLocks, audit: true, eventType: "user_admin", objectType: "user", objectID: userID,
	}, func(tx *sql.Tx, _ *caller, _ *audit.Event) error {
		t, err := lockTarget(ctx, tx, userID)
		if err != nil {
			return err
		}
		return apply(tx, t, s.clock())
	})
}

// SetUserRole đổi vai trò tài khoản và kết thúc các phiên của nó, để quyền mới
// có hiệu lực ở yêu cầu kế tiếp. Không hạ quyền Administrator cuối cùng.
func (s *AuthServer) SetUserRole(ctx context.Context, in *iam.SetUserRoleRequest) (*iam.SetUserRoleResponse, error) {
	if !validRole(in.GetRole()) {
		return nil, errInvalidRequest
	}
	err := s.adminOperation(ctx, in.GetSession(), contract.UserSetRoleAction, in.GetUserId(),
		func(tx *sql.Tx, t *target, now time.Time) error {
			if in.GetRole() != contract.RoleAdministrator {
				if err := keepsAdministrator(ctx, tx, t); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE iam_users SET role = $2 WHERE id = $1`, t.id, in.GetRole()); err != nil {
				return err
			}
			return endSessions(ctx, tx, t.id, now, "role_changed")
		})
	if err != nil {
		return nil, err
	}
	return &iam.SetUserRoleResponse{}, nil
}

// LockUser khoá thủ công tài khoản và kết thúc các phiên của nó.
func (s *AuthServer) LockUser(ctx context.Context, in *iam.LockUserRequest) (*iam.LockUserResponse, error) {
	err := s.adminOperation(ctx, in.GetSession(), contract.UserLockAction, in.GetUserId(),
		func(tx *sql.Tx, t *target, now time.Time) error {
			if err := keepsAdministrator(ctx, tx, t); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE iam_users SET manually_locked = true WHERE id = $1`, t.id); err != nil {
				return err
			}
			return endSessions(ctx, tx, t.id, now, "account_locked")
		})
	if err != nil {
		return nil, err
	}
	return &iam.LockUserResponse{}, nil
}

// UnlockUser gỡ khoá thủ công và khoá tạm. Không hồi sinh phiên cũ: các phiên
// đã kết thúc lúc khoá giữ nguyên trạng thái.
func (s *AuthServer) UnlockUser(ctx context.Context, in *iam.UnlockUserRequest) (*iam.UnlockUserResponse, error) {
	err := s.adminOperation(ctx, in.GetSession(), contract.UserUnlockAction, in.GetUserId(),
		func(tx *sql.Tx, t *target, _ time.Time) error {
			_, err := tx.ExecContext(ctx, `
				UPDATE iam_users SET manually_locked = false, locked_until = NULL, failed_logins = 0 WHERE id = $1
			`, t.id)
			return err
		})
	if err != nil {
		return nil, err
	}
	return &iam.UnlockUserResponse{}, nil
}

// ResetUserPassword đặt mật khẩu tạm theo chính sách, buộc đổi ở lần đăng
// nhập kế tiếp và kết thúc mọi phiên của tài khoản.
func (s *AuthServer) ResetUserPassword(ctx context.Context, in *iam.ResetUserPasswordRequest) (*iam.ResetUserPasswordResponse, error) {
	password := []byte(in.GetTemporaryPassword())
	defer clear(password)
	newHash, err := HashPassword(password)
	if err != nil && !errors.Is(err, ErrInvalidPassword) {
		return nil, errUnavailable
	}
	err = s.run(ctx, in.GetSession(), operation{
		action: contract.UserResetAction, locks: adminLocks, audit: true, eventType: "user_admin",
		objectType: "user", objectID: in.GetUserId(),
	}, func(tx *sql.Tx, c *caller, _ *audit.Event) error {
		t, err := lockTarget(ctx, tx, in.GetUserId())
		if err != nil {
			return err
		}
		if code := c.policy.rules.violation(in.GetTemporaryPassword()); code != "" {
			return validationError(map[string]string{"temporary_password": code})
		}
		used, err := passwordWasUsed(ctx, tx, t.id.String(), password, t.hash, c.policy.rules.history)
		if err != nil {
			return err
		}
		if used {
			return validationError(map[string]string{"temporary_password": contract.FieldPasswordReused})
		}
		return replacePassword(ctx, tx, t.id.String(), t.version, t.hash, newHash, true,
			c.policy.rules.history, s.clock(), "password_reset")
	})
	if err != nil {
		return nil, err
	}
	return &iam.ResetUserPasswordResponse{}, nil
}

// RevokeUserSessions buộc tài khoản đăng xuất khỏi mọi phiên.
func (s *AuthServer) RevokeUserSessions(ctx context.Context, in *iam.RevokeUserSessionsRequest) (*iam.RevokeUserSessionsResponse, error) {
	err := s.adminOperation(ctx, in.GetSession(), contract.UserRevokeAction, in.GetUserId(),
		func(tx *sql.Tx, t *target, now time.Time) error {
			return endSessions(ctx, tx, t.id, now, "revoked")
		})
	if err != nil {
		return nil, err
	}
	return &iam.RevokeUserSessionsResponse{}, nil
}

// DeleteUser xoá mềm tài khoản: giữ ID và tên để đối chiếu audit, chặn đăng
// nhập và kết thúc phiên. Không xoá Administrator cuối cùng.
func (s *AuthServer) DeleteUser(ctx context.Context, in *iam.DeleteUserRequest) (*iam.DeleteUserResponse, error) {
	err := s.adminOperation(ctx, in.GetSession(), contract.UserDeleteAction, in.GetUserId(),
		func(tx *sql.Tx, t *target, now time.Time) error {
			if err := keepsAdministrator(ctx, tx, t); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE iam_users SET deleted_at = $2 WHERE id = $1`, t.id, now); err != nil {
				return err
			}
			return endSessions(ctx, tx, t.id, now, "account_deleted")
		})
	if err != nil {
		return nil, err
	}
	return &iam.DeleteUserResponse{}, nil
}
