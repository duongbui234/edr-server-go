package apigateway

import (
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// userJSON là toàn bộ trường công khai của một tài khoản trong OpenAPI.
type userJSON struct {
	UserID                 string     `json:"user_id"`
	Username               string     `json:"username"`
	Role                   string     `json:"role"`
	PasswordChangeRequired bool       `json:"password_change_required"`
	CreatedAt              time.Time  `json:"created_at"`
	ManuallyLocked         bool       `json:"manually_locked"`
	LockedUntil            *time.Time `json:"locked_until"`
	DeletedAt              *time.Time `json:"deleted_at"`
}

// listUsers lấy tham số phân trang từ query sau Check. Trả 400 khi sai
// định dạng và 503 khi IAM trả lỗi hệ thống hoặc phản hồi thiếu trường.
func (g *gateway) listUsers(w http.ResponseWriter, r *http.Request, in *iam.SessionRequest, _ *iam.CheckedIdentity) {
	limit, cursor, ok := usersPage(r.URL.RawQuery)
	if !ok {
		writeAuthError(w, in.RequestId, contract.InvalidRequest)
		return
	}
	out, err := g.auth.ListUsers(r.Context(), &iam.ListUsersRequest{Session: in, Limit: limit, Cursor: cursor})
	if err != nil {
		writeRPCError(w, in.RequestId, err)
		return
	}
	items := make([]userJSON, 0, len(out.GetItems()))
	for _, user := range out.GetItems() {
		item, ok := toUserJSON(user)
		if !ok {
			writeAuthError(w, in.RequestId, contract.Unavailable)
			return
		}
		items = append(items, item)
	}
	var nextCursor *string
	if out.GetNextCursor() != "" {
		nextCursor = &out.NextCursor
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nextCursor})
}

// usersPage đọc limit và cursor một lần từ rawQuery. Nếu thiếu limit thì
// dùng mặc định; trả false khi query lỗi hoặc tham số phân trang sai giới hạn.
func usersPage(rawQuery string) (int32, string, bool) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return 0, "", false
	}
	for name := range query {
		if name != "limit" && name != "cursor" {
			return 0, "", false
		}
	}
	limit := int64(contract.DefaultUsersLimit)
	if values, present := query["limit"]; present {
		if len(values) != 1 {
			return 0, "", false
		}
		limit, err = strconv.ParseInt(values[0], 10, 32)
		if err != nil || limit < 1 || limit > contract.MaxUsersLimit {
			return 0, "", false
		}
	}
	if values, present := query["cursor"]; present && (len(values) != 1 || values[0] == "") {
		return 0, "", false
	}
	return int32(limit), query.Get("cursor"), true
}

// createUser chuyển đúng tên, vai trò và mật khẩu tạm từ JSON đã kiểm sang
// IAM. Chỉ trả 201 và thông tin công khai sau khi IAM commit.
func (g *gateway) createUser(w http.ResponseWriter, r *http.Request, in *iam.SessionRequest, _ *iam.CheckedIdentity) {
	var body map[string]string
	if !readBody(w, r, &body) || len(body) != 3 ||
		!validText(body["username"], contract.MaxUsernameLength) || !validRole(body["role"]) ||
		!validText(body["temporary_password"], contract.MaxPasswordLength) {
		writeAuthError(w, in.RequestId, contract.InvalidRequest)
		return
	}
	out, err := g.auth.CreateUser(r.Context(), &iam.CreateUserRequest{
		Session: in, Username: body["username"], Role: body["role"], TemporaryPassword: body["temporary_password"],
	})
	if err != nil {
		writeRPCError(w, in.RequestId, err)
		return
	}
	user, ok := toUserJSON(out.GetUser())
	if !ok {
		writeAuthError(w, in.RequestId, contract.Unavailable)
		return
	}
	writeJSON(w, http.StatusCreated, user)
}

// changeOwnPassword nhận đúng hai mật khẩu; IAM suy ra tài khoản từ phiên.
// Sau khi IAM commit, trả 204 và hết hạn cookie trên trình duyệt.
func (g *gateway) changeOwnPassword(w http.ResponseWriter, r *http.Request, in *iam.SessionRequest, _ *iam.CheckedIdentity) {
	var body map[string]string
	if !readBody(w, r, &body) || len(body) != 2 ||
		!validText(body["current_password"], contract.MaxPasswordLength) ||
		!validText(body["new_password"], contract.MaxPasswordLength) {
		writeAuthError(w, in.RequestId, contract.InvalidRequest)
		return
	}
	_, err := g.auth.ChangeOwnPassword(r.Context(), &iam.ChangeOwnPasswordRequest{
		Session: in, CurrentPassword: body["current_password"], NewPassword: body["new_password"],
	})
	if err != nil {
		writeRPCError(w, in.RequestId, err)
		return
	}
	setSessionCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

// targetUser đọc {user_id} từ đường dẫn đã khớp. Trả false và viết 400 khi
// không phải UUID; khi đó handler dừng trước khi gọi IAM.
func targetUser(w http.ResponseWriter, r *http.Request, in *iam.SessionRequest) (string, bool) {
	id := r.PathValue("user_id")
	if uuid.Validate(id) != nil {
		writeAuthError(w, in.RequestId, contract.InvalidRequest)
		return "", false
	}
	return id, true
}

// emptyBody từ chối thân yêu cầu ở thao tác không nhận dữ liệu, để client gửi
// nhầm trường (ví dụ "role" vào /lock) nhận 400 thay vì bị bỏ qua lặng lẽ.
func emptyBody(w http.ResponseWriter, r *http.Request, in *iam.SessionRequest) bool {
	buf := make([]byte, 1)
	if n, _ := http.MaxBytesReader(w, r.Body, 1).Read(buf); n != 0 {
		writeAuthError(w, in.RequestId, contract.InvalidRequest)
		return false
	}
	return true
}

// userCommand gọi một RPC quản trị không có thân cho tài khoản trong đường dẫn
// và trả 204 sau khi IAM commit. call nhận ID đã kiểm định dạng.
func userCommand(w http.ResponseWriter, r *http.Request, in *iam.SessionRequest, call func(id string) error) {
	id, ok := targetUser(w, r, in)
	if !ok || !emptyBody(w, r, in) {
		return
	}
	if err := call(id); err != nil {
		writeRPCError(w, in.RequestId, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setUserRole đổi vai trò tài khoản; IAM chặn hạ quyền Administrator cuối cùng.
func (g *gateway) setUserRole(w http.ResponseWriter, r *http.Request, in *iam.SessionRequest, _ *iam.CheckedIdentity) {
	id, ok := targetUser(w, r, in)
	if !ok {
		return
	}
	var body map[string]string
	if !readBody(w, r, &body) || len(body) != 1 || !validRole(body["role"]) {
		writeAuthError(w, in.RequestId, contract.InvalidRequest)
		return
	}
	if _, err := g.auth.SetUserRole(r.Context(), &iam.SetUserRoleRequest{Session: in, UserId: id, Role: body["role"]}); err != nil {
		writeRPCError(w, in.RequestId, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// lockUser khoá thủ công tài khoản trong đường dẫn.
func (g *gateway) lockUser(w http.ResponseWriter, r *http.Request, in *iam.SessionRequest, _ *iam.CheckedIdentity) {
	userCommand(w, r, in, func(id string) error {
		_, err := g.auth.LockUser(r.Context(), &iam.LockUserRequest{Session: in, UserId: id})
		return err
	})
}

// unlockUser gỡ khoá thủ công và khoá tạm của tài khoản trong đường dẫn.
func (g *gateway) unlockUser(w http.ResponseWriter, r *http.Request, in *iam.SessionRequest, _ *iam.CheckedIdentity) {
	userCommand(w, r, in, func(id string) error {
		_, err := g.auth.UnlockUser(r.Context(), &iam.UnlockUserRequest{Session: in, UserId: id})
		return err
	})
}

// revokeUserSessions buộc tài khoản trong đường dẫn đăng xuất khỏi mọi phiên.
func (g *gateway) revokeUserSessions(w http.ResponseWriter, r *http.Request, in *iam.SessionRequest, _ *iam.CheckedIdentity) {
	userCommand(w, r, in, func(id string) error {
		_, err := g.auth.RevokeUserSessions(r.Context(), &iam.RevokeUserSessionsRequest{Session: in, UserId: id})
		return err
	})
}

// deleteUser xoá mềm tài khoản trong đường dẫn.
func (g *gateway) deleteUser(w http.ResponseWriter, r *http.Request, in *iam.SessionRequest, _ *iam.CheckedIdentity) {
	userCommand(w, r, in, func(id string) error {
		_, err := g.auth.DeleteUser(r.Context(), &iam.DeleteUserRequest{Session: in, UserId: id})
		return err
	})
}

// resetUserPassword đặt mật khẩu tạm mới cho tài khoản trong đường dẫn.
func (g *gateway) resetUserPassword(w http.ResponseWriter, r *http.Request, in *iam.SessionRequest, _ *iam.CheckedIdentity) {
	id, ok := targetUser(w, r, in)
	if !ok {
		return
	}
	var body map[string]string
	if !readBody(w, r, &body) || len(body) != 1 || !validText(body["temporary_password"], contract.MaxPasswordLength) {
		writeAuthError(w, in.RequestId, contract.InvalidRequest)
		return
	}
	if _, err := g.auth.ResetUserPassword(r.Context(), &iam.ResetUserPasswordRequest{
		Session: in, UserId: id, TemporaryPassword: body["temporary_password"],
	}); err != nil {
		writeRPCError(w, in.RequestId, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// readBody áp media type OpenAPI rồi đọc thân qua bộ giới hạn dùng chung.
func readBody(w http.ResponseWriter, r *http.Request, body any) bool {
	return readBodyWithin(w, r, body, maxBody)
}

// readBodyWithin như readBody nhưng thân tối đa limit byte, cho tuyến có thân lớn hơn mức chung.
func readBodyWithin(w http.ResponseWriter, r *http.Request, body any, limit int64) bool {
	contentType, _, err := mime.ParseMediaType(singleHeader(r, "Content-Type"))
	return err == nil && contentType == "application/json" && readJSONWithin(w, r, body, limit)
}

// toUserJSON chiếu dữ liệu IAM sang đủ trường OpenAPI; mốc tuỳ chọn dùng
// null khi vắng mặt. Trả false nếu IAM gửi ID, vai trò hoặc mốc không hợp lệ.
func toUserJSON(user *iam.User) (userJSON, bool) {
	if uuid.Validate(user.GetUserId()) != nil || !validText(user.GetUsername(), contract.MaxUsernameLength) ||
		!validRole(user.GetRole()) || !user.GetCreatedAt().IsValid() ||
		(user.GetLockedUntil() != nil && !user.GetLockedUntil().IsValid()) ||
		(user.GetDeletedAt() != nil && !user.GetDeletedAt().IsValid()) {
		return userJSON{}, false
	}
	return userJSON{
		UserID: user.UserId, Username: user.Username, Role: user.Role,
		PasswordChangeRequired: user.PasswordChangeRequired, CreatedAt: user.CreatedAt.AsTime(),
		ManuallyLocked: user.ManuallyLocked, LockedUntil: optionalTime(user.LockedUntil), DeletedAt: optionalTime(user.DeletedAt),
	}, true
}

// optionalTime giữ mốc vắng mặt là nil để JSON ghi null.
func optionalTime(timestamp *timestamppb.Timestamp) *time.Time {
	if timestamp == nil {
		return nil
	}
	value := timestamp.AsTime()
	return &value
}
