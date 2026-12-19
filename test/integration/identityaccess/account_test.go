package identityaccess_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
)

// breakAudit làm mọi lần ghi audit_events thất bại bằng quyền owner, để kiểm
// thao tác bị huỷ (hoặc vẫn giữ, với khoá đăng nhập sai) khi nơi ghi kiểm toán
// lỗi. Hàm trả về hàm gỡ ràng buộc; bên gọi phải gọi trước khi kiểm tiếp.
func (c adminTestConsole) breakAudit(t *testing.T) func() {
	t.Helper()
	if _, err := c.owner.ExecContext(t.Context(),
		"ALTER TABLE audit_events ADD CONSTRAINT test_audit_failure CHECK (false) NOT VALID"); err != nil {
		t.Fatal(err)
	}
	return func() {
		if _, err := c.owner.ExecContext(t.Context(), "ALTER TABLE audit_events DROP CONSTRAINT test_audit_failure"); err != nil {
			t.Fatal(err)
		}
	}
}

// auditCount đếm bằng chứng thành công của action do actor thực hiện trên object.
func (c adminTestConsole) auditCount(t *testing.T, action, actor, object string) int {
	t.Helper()
	var n int
	if err := c.owner.QueryRowContext(t.Context(), `
		SELECT count(*) FROM audit_events
		WHERE action = $1 AND actor_id = $2 AND object_id = $3 AND outcome = 'success'
	`, action, actor, object).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestUserAdminHTTPS (ticket 10) đi qua HTTPS, Gateway, IAM và PostgreSQL.
// Sau từng thao tác quản trị, cookie cũ của người bị tác động hết hiệu lực ở
// yêu cầu kế tiếp; mở khoá không hồi sinh phiên cũ; mật khẩu đặt lại chỉ mở
// phiên hạn chế; tài khoản đã xoá không đăng nhập được nhưng audit vẫn giữ ID.
func TestUserAdminHTTPS(t *testing.T) {
	c := startAdminTestConsole(t)
	admin := c.login(t, "primary", "primary-password")
	analyst := c.createActiveUser(t, admin, "analyst", "soc_analyst")
	user := "/users/" + analyst.userID

	// Vai trò khác Administrator và yêu cầu thiếu CSRF đều bị chặn trước IAM.
	c.expect(t, analyst, http.MethodGet, "/users", "", http.StatusForbidden, "FORBIDDEN")
	c.expect(t, analyst, http.MethodPost, "/users/"+admin.userID+"/lock", "", http.StatusForbidden, "FORBIDDEN")
	c.expect(t, adminTestSession{cookie: admin.cookie}, http.MethodPost, user+"/lock", "", http.StatusForbidden, "CSRF_INVALID")
	c.expect(t, admin, http.MethodPut, user+"/role", `{"role":"owner"}`, http.StatusBadRequest, "INVALID_REQUEST")
	c.expect(t, admin, http.MethodPost, "/users/00000000-0000-4000-8000-000000000000/lock", "", http.StatusNotFound, "NOT_FOUND")

	// Lỗi ghi kiểm toán huỷ thay đổi: không khoá, không tạo tài khoản, mật
	// khẩu cũ vẫn dùng được và phiên analyst còn nguyên.
	restore := c.breakAudit(t)
	c.expect(t, admin, http.MethodPost, user+"/lock", "", http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")
	c.expect(t, admin, http.MethodPost, "/users",
		`{"username":"audit-down","role":"read_only","temporary_password":"temporary-password"}`,
		http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")
	c.expect(t, analyst, http.MethodPost, "/auth/password/change",
		`{"current_password":"permanent-password","new_password":"never-saved-password"}`,
		http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")
	restore()
	c.expect(t, analyst, http.MethodGet, "/auth/session", "", http.StatusOK, "")
	c.expect(t, adminTestSession{}, http.MethodPost, "/auth/login",
		`{"username":"audit-down","password":"temporary-password"}`, http.StatusUnauthorized, "LOGIN_DENIED")
	c.expect(t, adminTestSession{}, http.MethodPost, "/auth/login",
		`{"username":"analyst","password":"never-saved-password"}`, http.StatusUnauthorized, "LOGIN_DENIED")
	// Thân yêu cầu tự khai vai trò không nâng quyền khi đổi mật khẩu.
	c.expect(t, analyst, http.MethodPost, "/auth/password/change",
		`{"current_password":"permanent-password","new_password":"x-password-123","role":"administrator"}`,
		http.StatusBadRequest, "INVALID_REQUEST")

	// Mỗi thao tác kết thúc phiên đang mở của người bị tác động.
	c.expect(t, admin, http.MethodPut, user+"/role", `{"role":"read_only"}`, http.StatusNoContent, "")
	c.expect(t, analyst, http.MethodGet, "/auth/session", "", http.StatusUnauthorized, "SESSION_INVALID")
	analyst = c.login(t, "analyst", "permanent-password")
	c.expect(t, admin, http.MethodPost, user+"/sessions/revoke", "", http.StatusNoContent, "")
	c.expect(t, analyst, http.MethodGet, "/auth/session", "", http.StatusUnauthorized, "SESSION_INVALID")

	// Khoá rồi mở khoá: phiên cũ vẫn chết, phải đăng nhập lại.
	analyst = c.login(t, "analyst", "permanent-password")
	c.expect(t, admin, http.MethodPost, user+"/lock", "", http.StatusNoContent, "")
	c.expect(t, analyst, http.MethodGet, "/auth/session", "", http.StatusUnauthorized, "SESSION_INVALID")
	c.expect(t, adminTestSession{}, http.MethodPost, "/auth/login",
		`{"username":"analyst","password":"permanent-password"}`, http.StatusUnauthorized, "LOGIN_DENIED")
	c.expect(t, admin, http.MethodPost, user+"/unlock", "", http.StatusNoContent, "")
	c.expect(t, analyst, http.MethodGet, "/auth/session", "", http.StatusUnauthorized, "SESSION_INVALID")
	analyst = c.login(t, "analyst", "permanent-password")

	// Đặt lại mật khẩu: phiên cũ chết, mật khẩu cũ hết dùng, mật khẩu tạm chỉ
	// mở phiên hạn chế cho tới khi đổi.
	c.expect(t, admin, http.MethodPost, user+"/password/reset", `{"temporary_password":"short"}`,
		http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	c.expect(t, admin, http.MethodPost, user+"/password/reset", `{"temporary_password":"reset-password-1"}`, http.StatusNoContent, "")
	c.expect(t, analyst, http.MethodGet, "/auth/session", "", http.StatusUnauthorized, "SESSION_INVALID")
	c.expect(t, adminTestSession{}, http.MethodPost, "/auth/login",
		`{"username":"analyst","password":"permanent-password"}`, http.StatusUnauthorized, "LOGIN_DENIED")
	restricted := c.login(t, "analyst", "reset-password-1")
	c.expect(t, restricted, http.MethodGet, "/auth/session", "", http.StatusForbidden, "PASSWORD_CHANGE_REQUIRED")
	c.expect(t, restricted, http.MethodPost, "/auth/password/change",
		`{"current_password":"reset-password-1","new_password":"permanent-password-2"}`, http.StatusNoContent, "")
	analyst = c.login(t, "analyst", "permanent-password-2")

	// Xoá mềm: phiên chết, không đăng nhập lại được, danh sách vẫn giữ tên.
	c.expect(t, admin, http.MethodDelete, user, "", http.StatusNoContent, "")
	c.expect(t, analyst, http.MethodGet, "/auth/session", "", http.StatusUnauthorized, "SESSION_INVALID")
	c.expect(t, adminTestSession{}, http.MethodPost, "/auth/login",
		`{"username":"analyst","password":"permanent-password-2"}`, http.StatusUnauthorized, "LOGIN_DENIED")
	c.expect(t, admin, http.MethodPost, user+"/unlock", "", http.StatusNotFound, "NOT_FOUND")
	list := c.expect(t, admin, http.MethodGet, "/users", "", http.StatusOK, "")
	var users struct {
		Items []struct {
			UserID    string     `json:"user_id"`
			Username  string     `json:"username"`
			DeletedAt *time.Time `json:"deleted_at"`
		} `json:"items"`
	}
	if err := json.Unmarshal(list.body, &users); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, u := range users.Items {
		found = found || (u.UserID == analyst.userID && u.Username == "analyst" && u.DeletedAt != nil)
	}
	if !found {
		t.Fatal("danh sách không còn tài khoản đã xoá")
	}

	// Mỗi thao tác thành công có đúng một bằng chứng với đúng người và đối tượng.
	for action, want := range map[string]int{
		"users.set_role": 1, "users.revoke_sessions": 1, "users.lock": 1, "users.unlock": 1,
		"users.reset_password": 1, "users.delete": 1,
	} {
		if got := c.auditCount(t, action, admin.userID, analyst.userID); got != want {
			t.Fatalf("audit %s = %d, muốn %d", action, got, want)
		}
	}
}

// TestLoginLockoutHTTPS (ticket 11) kiểm khoá tạm với cấu hình lab bằng đồng
// hồ điều khiển được: trước ngưỡng, tại lần sai thứ 5, trong và sau 15 phút.
// Lần đúng trước ngưỡng ngắt chuỗi; lỗi audit không làm mất bộ đếm và khoá;
// Administrator cuối cùng cũng bị khoá tạm.
func TestLoginLockoutHTTPS(t *testing.T) {
	start := time.Now().UTC().Truncate(time.Second)
	var offset atomic.Int64
	c := startAdminTestConsoleWithClock(t, func() time.Time { return start.Add(time.Duration(offset.Load())) })
	wrong := `{"username":"primary","password":"wrong-password"}`
	right := `{"username":"primary","password":"primary-password"}`
	deny := func() {
		c.expect(t, adminTestSession{}, http.MethodPost, "/auth/login", wrong, http.StatusUnauthorized, "LOGIN_DENIED")
	}

	// Bốn lần sai rồi một lần đúng: chuỗi bị ngắt, bốn lần sai kế tiếp chưa khoá.
	for range 4 {
		deny()
	}
	c.login(t, "primary", "primary-password")
	for range 4 {
		deny()
	}
	c.login(t, "primary", "primary-password")

	// Lần sai thứ 5 khoá, kể cả khi audit đang lỗi.
	for range 4 {
		deny()
	}
	restore := c.breakAudit(t)
	deny()
	restore()
	var lockedUntil time.Time
	if err := c.owner.QueryRowContext(t.Context(),
		`SELECT locked_until FROM iam_users WHERE username = 'primary'`).Scan(&lockedUntil); err != nil {
		t.Fatal(err)
	}
	if !lockedUntil.Equal(start.Add(15 * time.Minute)) {
		t.Fatalf("locked_until = %v, muốn %v", lockedUntil, start.Add(15*time.Minute))
	}

	// Trong 15 phút: mật khẩu đúng vẫn bị từ chối với cùng thông báo chung.
	offset.Store(int64(15*time.Minute - time.Second))
	c.expect(t, adminTestSession{}, http.MethodPost, "/auth/login", right, http.StatusUnauthorized, "LOGIN_DENIED")
	offset.Store(int64(15 * time.Minute))
	c.login(t, "primary", "primary-password")

	var outbox int
	if err := c.owner.QueryRowContext(t.Context(), `SELECT count(*) FROM iam_alert_outbox`).Scan(&outbox); err != nil {
		t.Fatal(err)
	}
	if outbox != 1 {
		t.Fatalf("số dòng chờ gửi cảnh báo = %d, muốn 1", outbox)
	}
}

// TestSecurityPolicyHTTPS (ticket 12) đọc, sửa cấu hình và kiểm hiệu lực của
// cấu hình mới với mật khẩu, IP quản trị và hạn phiên.
func TestSecurityPolicyHTTPS(t *testing.T) {
	start := time.Now().UTC().Truncate(time.Second)
	var offset atomic.Int64
	c := startAdminTestConsoleWithClock(t, func() time.Time { return start.Add(time.Duration(offset.Load())) })
	admin := c.login(t, "primary", "primary-password")
	analyst := c.createActiveUser(t, admin, "analyst", "soc_analyst")

	read := func() map[string]any {
		t.Helper()
		got := c.expect(t, admin, http.MethodGet, "/security-policy", "", http.StatusOK, "")
		var policy map[string]any
		if err := json.Unmarshal(got.body, &policy); err != nil {
			t.Fatal(err)
		}
		return policy
	}
	write := func(policy map[string]any, changes map[string]any) string {
		t.Helper()
		next := map[string]any{}
		for k, v := range policy {
			next[k] = v
		}
		for k, v := range changes {
			next[k] = v
		}
		body, err := json.Marshal(next)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}

	policy := read()
	if policy["version"] != float64(1) || policy["failed_login_limit"] != float64(5) {
		t.Fatalf("cấu hình lab ban đầu: %v", policy)
	}
	c.expect(t, analyst, http.MethodGet, "/security-policy", "", http.StatusForbidden, "FORBIDDEN")
	c.expect(t, analyst, http.MethodPut, "/security-policy", write(policy, nil), http.StatusForbidden, "FORBIDDEN")
	c.expect(t, admin, http.MethodPut, "/security-policy", write(policy, map[string]any{"min_password_length": 8}),
		http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	c.expect(t, admin, http.MethodPut, "/security-policy", write(policy, map[string]any{"allowed_admin_cidrs": []string{"not-a-cidr"}}),
		http.StatusUnprocessableEntity, "VALIDATION_FAILED")

	// Danh sách IP mới loại IP thật của người sửa (127.0.0.1) bị từ chối, kể
	// cả khi yêu cầu tự khai IP khác qua header.
	excluded := write(policy, map[string]any{"allowed_admin_cidrs": []string{"10.0.0.0/8"}})
	got, err := c.call(t.Context(), admin, http.MethodPut, "/security-policy", excluded)
	if err != nil || got.status != http.StatusConflict || got.code != "CALLER_IP_EXCLUDED" {
		t.Fatalf("CIDR loại người sửa: %d %q %v", got.status, got.code, err)
	}
	spoofed := excludedWithForwardedFor(t, c, admin, excluded)
	if spoofed.status != http.StatusConflict || spoofed.code != "CALLER_IP_EXCLUDED" {
		t.Fatalf("CIDR loại người sửa với X-Forwarded-For giả: %d %q", spoofed.status, spoofed.code)
	}

	// Lỗi ghi kiểm toán giữ cấu hình cũ.
	restore := c.breakAudit(t)
	c.expect(t, admin, http.MethodPut, "/security-policy", write(policy, map[string]any{"min_password_length": 14}),
		http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")
	restore()
	if read()["version"] != float64(1) {
		t.Fatal("audit lỗi vẫn đổi cấu hình")
	}

	// Cấu hình mới: mật khẩu ≥ 14 ký tự có chữ số, hạn không hoạt động 10 phút.
	c.expect(t, admin, http.MethodPut, "/security-policy", write(policy, map[string]any{
		"min_password_length": 14, "require_digit": true, "idle_timeout_seconds": 600,
	}), http.StatusOK, "")
	c.expect(t, admin, http.MethodPut, "/security-policy", write(policy, nil), http.StatusConflict, "POLICY_VERSION_CONFLICT")
	if got := read(); got["version"] != float64(2) || got["min_password_length"] != float64(14) || got["require_digit"] != true {
		t.Fatalf("cấu hình sau khi ghi: %v", got)
	}
	if c.auditCount(t, "security_policy.write", admin.userID, "security_policy") != 1 {
		t.Fatal("thiếu audit ghi cấu hình")
	}

	// Mật khẩu theo chính sách mới.
	c.expect(t, analyst, http.MethodPost, "/auth/password/change",
		`{"current_password":"permanent-password","new_password":"short-pass-12"}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	c.expect(t, analyst, http.MethodPost, "/auth/password/change",
		`{"current_password":"permanent-password","new_password":"no-digits-in-this-one"}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	c.expect(t, analyst, http.MethodPost, "/auth/password/change",
		`{"current_password":"permanent-password","new_password":"long-password-2027"}`, http.StatusNoContent, "")

	// Hạn không hoạt động mới áp cho phiên đang mở: 10 phút thay vì 30.
	c.expect(t, admin, http.MethodPost, "/auth/session/activity", "", http.StatusNoContent, "")
	offset.Store(int64(10 * time.Minute))
	c.expect(t, admin, http.MethodGet, "/auth/session", "", http.StatusUnauthorized, "SESSION_INVALID")

	// Ngưỡng sai 2 lần, khoá 60 giây, tối đa 1 phiên mỗi tài khoản.
	admin = c.login(t, "primary", "primary-password")
	policy = read()
	c.expect(t, admin, http.MethodPut, "/security-policy", write(policy, map[string]any{
		"failed_login_limit": 2, "temporary_lock_seconds": 60, "max_concurrent_sessions": 1,
	}), http.StatusOK, "")
	wrong := `{"username":"analyst","password":"wrong-password"}`
	right := `{"username":"analyst","password":"long-password-2027"}`
	c.expect(t, adminTestSession{}, http.MethodPost, "/auth/login", wrong, http.StatusUnauthorized, "LOGIN_DENIED")
	c.expect(t, adminTestSession{}, http.MethodPost, "/auth/login", wrong, http.StatusUnauthorized, "LOGIN_DENIED")
	c.expect(t, adminTestSession{}, http.MethodPost, "/auth/login", right, http.StatusUnauthorized, "LOGIN_DENIED")
	offset.Add(int64(time.Minute))
	c.login(t, "analyst", "long-password-2027")
	c.expect(t, adminTestSession{}, http.MethodPost, "/auth/login", right, http.StatusUnauthorized, "LOGIN_DENIED")

	// Thu hẹp danh sách IP: phiên mở từ IP bị loại kết thúc ngay, đăng nhập
	// mới từ IP đó bị từ chối; phiên của người sửa (127.0.0.1) còn dùng được.
	// Gọi Login gRPC trực tiếp vì máy chủ HTTPS thử chỉ nghe trên 127.0.0.1.
	// admin vẫn là phiên duy nhất của primary (giới hạn 1 phiên).
	if _, err := c.rpc.Login(t.Context(), &iam.LoginRequest{
		Username: "analyst", Password: "long-password-2027", Ip: "127.0.0.2", RequestId: uuid.NewString(),
	}); err == nil {
		t.Fatal("đủ 1 phiên vẫn cấp thêm phiên")
	}
	c.expect(t, admin, http.MethodPost, "/users/"+analyst.userID+"/sessions/revoke", "", http.StatusNoContent, "")
	other, err := c.rpc.Login(t.Context(), &iam.LoginRequest{
		Username: "analyst", Password: "long-password-2027", Ip: "127.0.0.2", RequestId: uuid.NewString(),
	})
	if err != nil {
		t.Fatal(err)
	}
	policy = read()
	c.expect(t, admin, http.MethodPut, "/security-policy", write(policy, map[string]any{
		"allowed_admin_cidrs": []string{"127.0.0.1/32"},
	}), http.StatusOK, "")
	checked, err := c.rpc.Check(t.Context(), &iam.CheckRequest{Session: &iam.SessionRequest{
		SessionToken: other.GetSessionToken(), Ip: "127.0.0.2", Method: http.MethodGet,
		RouteTemplate: "/api/v1/auth/session", RequestId: uuid.NewString(),
	}})
	if err != nil || checked.GetDecision() != iam.CheckDecision_CHECK_DECISION_SESSION_INVALID {
		t.Fatalf("phiên từ IP bị loại vẫn dùng được: %v %v", checked, err)
	}
	if _, err := c.rpc.Login(t.Context(), &iam.LoginRequest{
		Username: "analyst", Password: "long-password-2027", Ip: "127.0.0.2", RequestId: uuid.NewString(),
	}); err == nil {
		t.Fatal("đăng nhập từ IP bị loại vẫn thành công")
	}
	c.expect(t, admin, http.MethodGet, "/auth/session", "", http.StatusOK, "")
}

// excludedWithForwardedFor gửi PUT cấu hình kèm X-Forwarded-For và X-Real-IP
// tự khai một IP nằm trong danh sách mới. Gateway phải bỏ qua các header này.
func excludedWithForwardedFor(t *testing.T, c adminTestConsole, s adminTestSession, body string) adminTestResponse {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, c.http.URL+"/api/v1/security-policy", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", adminTestOrigin)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", "10.1.2.3")
	req.Header.Set("X-Real-IP", "10.1.2.3")
	req.AddCookie(s.cookie)
	req.Header.Set("X-CSRF-Token", s.csrf)
	resp, err := c.http.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var failure struct{ Code string }
	if err := json.NewDecoder(resp.Body).Decode(&failure); err != nil {
		t.Fatal(err)
	}
	return adminTestResponse{status: resp.StatusCode, code: failure.Code}
}
