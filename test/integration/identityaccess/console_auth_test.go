package identityaccess_test

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
)

// TestConsoleSessionHTTPS đi qua HTTPS, gRPC và PostgreSQL. Owner chỉ dùng để
// gây lỗi audit và đối chiếu bằng chứng mà role runtime không được phép đọc.
func TestConsoleSessionHTTPS(t *testing.T) {
	start := time.Now().UTC().Truncate(time.Second)
	var offset atomic.Int64
	c := startAdminTestConsoleWithClock(t, func() time.Time {
		return start.Add(time.Duration(offset.Load()))
	})
	ctx := t.Context()
	login := `{"username":"primary","password":"primary-password"}`

	if _, err := c.owner.ExecContext(ctx, "ALTER TABLE audit_events ADD CONSTRAINT test_audit_failure CHECK (false) NOT VALID"); err != nil {
		t.Fatal(err)
	}
	fault := c.expect(t, adminTestSession{}, http.MethodPost, "/auth/login", login, 503, "TEMPORARILY_UNAVAILABLE")
	if fault.cookie != nil {
		t.Fatal("audit lỗi vẫn đặt cookie")
	}
	if _, err := c.owner.ExecContext(ctx, "ALTER TABLE audit_events DROP CONSTRAINT test_audit_failure"); err != nil {
		t.Fatal(err)
	}
	c.expect(t, adminTestSession{}, http.MethodPost, "/auth/login", `{"username":"primary","password":"sai"}`, 401, "LOGIN_DENIED")

	// Bốn giao dịch tranh ba chỗ; kể cả khi audit từng hỏng, đúng ba lượt được cấp.
	type loginResult struct {
		value adminTestResponse
		err   error
	}
	results := make(chan loginResult, 4)
	for range 4 {
		go func() {
			res, err := c.call(ctx, adminTestSession{}, http.MethodPost, "/auth/login", login)
			results <- loginResult{res, err}
		}()
	}
	var sessions []adminTestSession
	for range 4 {
		res := <-results
		if res.err != nil {
			t.Fatal(res.err)
		}
		switch {
		case res.value.status == 200 && res.value.cookie != nil:
			var body struct {
				Username string    `json:"username"`
				CSRF     string    `json:"csrf_token"`
				Idle     time.Time `json:"idle_expires_at"`
				Absolute time.Time `json:"absolute_expires_at"`
			}
			if err := json.Unmarshal(res.value.body, &body); err != nil || body.CSRF == "" || body.Username != "primary" ||
				!body.Idle.Equal(start.Add(30*time.Minute)) || !body.Absolute.Equal(start.Add(12*time.Hour)) {
				t.Fatalf("hạn phiên mặc định: %+v, %v", body, err)
			}
			sessions = append(sessions, adminTestSession{cookie: res.value.cookie, csrf: body.CSRF})
		case res.value.status == 401 && res.value.code == "LOGIN_DENIED":
		default:
			t.Fatalf("login trả %d %q", res.value.status, res.value.code)
		}
	}
	if len(sessions) != 3 {
		t.Fatalf("số phiên cấp đồng thời = %d, muốn 3", len(sessions))
	}

	// Kiểm IAM từ IP khác; header tự khai đã được kiểm riêng tại biên HTTPS.
	token, err := base64.RawURLEncoding.DecodeString(sessions[0].cookie.Value)
	if err != nil {
		t.Fatal(err)
	}
	changedIP, err := c.rpc.Check(ctx, &iam.CheckRequest{Session: &iam.SessionRequest{
		SessionToken: token, Ip: "127.0.0.2", Method: "GET", RouteTemplate: "/api/v1/auth/session", RequestId: uuid.NewString(),
	}})
	if err != nil || changedIP.GetDecision() != iam.CheckDecision_CHECK_DECISION_SESSION_INVALID {
		t.Fatalf("đổi IP vẫn được kiểm qua: %v %v", changedIP, err)
	}

	c.expect(t, adminTestSession{cookie: sessions[0].cookie}, http.MethodPost, "/auth/logout", "", 403, "CSRF_INVALID")
	reloaded := c.expect(t, sessions[0], http.MethodGet, "/auth/session", "", 200, "")
	if !strings.Contains(string(reloaded.body), `"username":"primary"`) {
		t.Fatalf("phiên nạp lại thiếu tên đăng nhập: %s", reloaded.body)
	}
	c.expect(t, sessions[0], http.MethodPost, "/auth/logout", "", 204, "")
	c.expect(t, sessions[0], http.MethodGet, "/auth/session", "", 401, "SESSION_INVALID")
	offset.Store(int64(20 * time.Minute))
	c.expect(t, sessions[1], http.MethodGet, "/auth/session", "", 200, "")
	c.expect(t, sessions[2], http.MethodPost, "/auth/session/activity", "", 204, "")
	offset.Store(int64(30 * time.Minute))
	c.expect(t, sessions[1], http.MethodGet, "/auth/session", "", 401, "SESSION_INVALID")
	c.expect(t, sessions[1], http.MethodPost, "/auth/session/activity", "", 401, "SESSION_INVALID")

	// Hoạt động mỗi 25 phút giữ phiên thứ ba tới ngay trước mốc tuyệt đối.
	for elapsed := 45 * time.Minute; elapsed < 12*time.Hour; elapsed += 25 * time.Minute {
		offset.Store(int64(elapsed))
		c.expect(t, sessions[2], http.MethodPost, "/auth/session/activity", "", 204, "")
	}
	offset.Store(int64(12 * time.Hour))
	c.expect(t, sessions[2], http.MethodGet, "/auth/session", "", 401, "SESSION_INVALID")
	c.expect(t, sessions[2], http.MethodPost, "/auth/session/activity", "", 401, "SESSION_INVALID")

	var loggedIn, loggedOut, denied, expired int
	err = c.owner.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE action = 'auth.login' AND outcome = 'success'),
		count(*) FILTER (WHERE action = 'session.logout' AND outcome = 'success'),
		count(*) FILTER (WHERE reason_code = 'csrf_invalid'),
		count(*) FILTER (WHERE action = 'session.expire') FROM audit_events`).Scan(&loggedIn, &loggedOut, &denied, &expired)
	if err != nil || loggedIn != 3 || loggedOut != 1 || denied != 1 || expired != 2 {
		t.Fatalf("audit login/logout/deny/expire = %d/%d/%d/%d (%v)", loggedIn, loggedOut, denied, expired, err)
	}
}
