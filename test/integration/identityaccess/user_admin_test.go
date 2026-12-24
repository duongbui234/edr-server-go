package identityaccess_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/identityaccess"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

const adminTestOrigin = "https://console.test"

type adminTestSession struct {
	userID string
	cookie *http.Cookie
	csrf   string
}

type adminTestResponse struct {
	status int
	code   string
	body   []byte
	cookie *http.Cookie
}

type adminTestConsole struct {
	owner   *sql.DB
	runtime *sql.DB // Role identity_access_runtime, cho các vòng nền chạy như service.
	rpc     iam.IdentityAccessServiceClient
	http    *httptest.Server
}

// startAdminTestConsole dùng HTTP TLS, Gateway và IAM thật. owner chỉ tạo
// điều kiện lỗi và đọc bằng chứng; mọi thao tác tài khoản chạy bằng role runtime.
func startAdminTestConsole(t *testing.T) adminTestConsole {
	t.Helper()
	return startAdminTestConsoleWithClock(t, time.Now)
}

// startAdminTestConsoleWithClock cho phép kiểm mốc hạn phiên bằng giờ giả lập.
func startAdminTestConsoleWithClock(t *testing.T, now func() time.Time) adminTestConsole {
	t.Helper()
	return startAdminTestConsoleWithOptions(t, now)
}

// startAdminTestConsoleWithOptions như startAdminTestConsoleWithClock, thêm
// tuỳ chọn cấu hình của Identity & Access (opts), ví dụ bật fixture giới hạn
// nhóm như lab nghiệm thu đặt. Không có opts là cấu hình mặc định của sản phẩm.
func startAdminTestConsoleWithOptions(t *testing.T, now func() time.Time, opts ...identityaccess.Option) adminTestConsole {
	t.Helper()
	return startAdminTestConsoleSeeded(t, now, nil, opts...)
}

// startAdminTestConsoleSeeded như startAdminTestConsoleWithOptions, chạy seed
// trên database trống trước khi Identity & Access migrate, để dựng dữ liệu của
// một phiên bản cũ. seed nil thì không làm gì.
func startAdminTestConsoleSeeded(t *testing.T, now func() time.Time, seed func(t *testing.T, owner *sql.DB),
	opts ...identityaccess.Option) adminTestConsole {
	t.Helper()
	ctx := t.Context()
	pg, err := tcpostgres.Run(ctx, "postgres:16.16-alpine", tcpostgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, pg)
	if err != nil {
		t.Fatal(err)
	}
	dsn, err := pg.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	owner, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = owner.Close() })
	if _, err := owner.ExecContext(ctx, `CREATE ROLE identity_access_runtime LOGIN PASSWORD 'runtime-test'`); err != nil {
		t.Fatal(err)
	}
	if seed != nil {
		seed(t, owner)
	}
	if err := identityaccess.Migrate(ctx, owner, []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}); err != nil {
		t.Fatal(err)
	}
	runtimeURL, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	runtimeURL.User = url.UserPassword("identity_access_runtime", "runtime-test")
	runtime, err := postgres.Open(ctx, runtimeURL.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close() })
	recorder := audit.New("identity-access", slog.New(slog.NewTextHandler(io.Discard, nil)), prometheus.NewRegistry())
	store := identityaccess.NewStore(runtime, recorder)
	if err := store.InitAdmin(ctx, "primary", []byte("primary-password"), "1000"); err != nil {
		t.Fatal(err)
	}

	// bufconn giữ serialization gRPC thật giữa Gateway và IAM trong cùng tiến trình.
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	iam.RegisterIdentityAccessServiceServer(server, identityaccess.NewAuthServerWithClock(store, adminTestOrigin, now, opts...))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///iam",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	client := iam.NewIdentityAccessServiceClient(conn)
	dist := t.TempDir()
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte("<!doctype html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Đồng hồ của API Gateway tiến một giây mỗi lần đọc, để mỗi lượt đăng nhập
	// rơi vào một giây riêng của ngân sách đăng nhập. Các ca thử gửi nhiều lượt
	// từ cùng 127.0.0.1 nên không bị trần theo IP chặn, và không phụ thuộc giờ thật.
	var gatewaySecond atomic.Int64
	handler, err := apigateway.NewHandler(client, nil, adminTestOrigin, dist,
		apigateway.WithClock(func() time.Time { return time.Unix(gatewaySecond.Add(1), 0) }))
	if err != nil {
		t.Fatal(err)
	}
	https := httptest.NewTLSServer(handler)
	t.Cleanup(https.Close)
	return adminTestConsole{owner: owner, runtime: runtime, rpc: client, http: https}
}

// call gửi cookie như một trình duyệt riêng và đọc lỗi theo hợp đồng HTTPS.
func (c adminTestConsole) call(ctx context.Context, session adminTestSession, method, path, body string) (adminTestResponse, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.http.URL+"/api/v1"+path, strings.NewReader(body))
	if err != nil {
		return adminTestResponse{}, err
	}
	req.Header.Set("Origin", adminTestOrigin)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if session.cookie != nil {
		req.AddCookie(session.cookie)
		req.Header.Set("X-CSRF-Token", session.csrf)
	}
	resp, err := c.http.Client().Do(req)
	if err != nil {
		return adminTestResponse{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return adminTestResponse{}, err
	}
	result := adminTestResponse{status: resp.StatusCode, body: data}
	if cookies := resp.Cookies(); len(cookies) != 0 {
		result.cookie = cookies[0]
	}
	if resp.StatusCode >= 400 {
		var failure struct{ Code string }
		if err := json.Unmarshal(data, &failure); err != nil {
			return adminTestResponse{}, err
		}
		result.code = failure.Code
	}
	return result, nil
}

// expect thực hiện một lời gọi HTTPS và kiểm mã trạng thái, mã lỗi ổn định.
func (c adminTestConsole) expect(t *testing.T, session adminTestSession, method, path, body string, status int, code string) adminTestResponse {
	t.Helper()
	got, err := c.call(t.Context(), session, method, path, body)
	if err != nil || got.status != status || got.code != code {
		t.Fatalf("%s %s: HTTP %d %q, muốn %d %q (lỗi %v)", method, path, got.status, got.code, status, code, err)
	}
	return got
}

// login trả cookie và token CSRF riêng của lần đăng nhập trên HTTPS.
func (c adminTestConsole) login(t *testing.T, username, password string) adminTestSession {
	t.Helper()
	body, err := json.Marshal(map[string]string{"username": username, "password": password})
	if err != nil {
		t.Fatal(err)
	}
	got := c.expect(t, adminTestSession{}, http.MethodPost, "/auth/login", string(body), http.StatusOK, "")
	var session struct {
		UserID string `json:"user_id"`
		CSRF   string `json:"csrf_token"`
	}
	if err := json.Unmarshal(got.body, &session); err != nil || session.UserID == "" || session.CSRF == "" || got.cookie == nil {
		t.Fatalf("phản hồi đăng nhập thiếu phiên: %v", err)
	}
	return adminTestSession{userID: session.UserID, cookie: got.cookie, csrf: session.CSRF}
}

// createActiveUser tạo tài khoản bằng API, đổi mật khẩu tạm và đăng nhập lại.
func (c adminTestConsole) createActiveUser(t *testing.T, admin adminTestSession, username, role string) adminTestSession {
	t.Helper()
	body, err := json.Marshal(map[string]string{
		"username": username, "role": role, "temporary_password": "temporary-password",
	})
	if err != nil {
		t.Fatal(err)
	}
	c.expect(t, admin, http.MethodPost, "/users", string(body), http.StatusCreated, "")
	restricted := c.login(t, username, "temporary-password")
	c.expect(t, restricted, http.MethodPost, "/auth/password/change",
		`{"current_password":"temporary-password","new_password":"permanent-password"}`, http.StatusNoContent, "")
	return c.login(t, username, "permanent-password")
}

// TestLastAdministratorHTTPS để hai Administrator đồng thời khoá nhau.
// Chỉ một lời gọi có thể thành công và người thắng còn phiên để quản trị.
func TestLastAdministratorHTTPS(t *testing.T) {
	c := startAdminTestConsole(t)
	a := c.login(t, "primary", "primary-password")
	b := c.createActiveUser(t, a, "secondary", "administrator")

	start := make(chan struct{})
	results := make(chan adminTestResponse, 2)
	failures := make(chan error, 2)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for _, pair := range [][2]adminTestSession{{a, b}, {b, a}} {
		go func() {
			<-start
			got, err := c.call(ctx, pair[0], http.MethodPost, "/users/"+pair[1].userID+"/lock", "")
			results <- got
			failures <- err
		}()
	}
	close(start)
	successes := 0
	for range 2 {
		got, err := <-results, <-failures
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case got.status == http.StatusNoContent:
			successes++
		case got.status == http.StatusUnauthorized && got.code == "SESSION_INVALID":
		default:
			t.Fatalf("khoá đồng thời: HTTP %d %q", got.status, got.code)
		}
	}
	if successes != 1 {
		t.Fatalf("số lần khoá thành công = %d, muốn 1", successes)
	}

	var actor, target string
	if err := c.owner.QueryRowContext(t.Context(), `
		SELECT actor_id, object_id FROM audit_events WHERE action = 'users.lock' AND outcome = 'success'
	`).Scan(&actor, &target); err != nil {
		t.Fatal(err)
	}
	winner, loser := a, b
	if actor == b.userID {
		winner, loser = b, a
	}
	if actor != winner.userID || target != loser.userID {
		t.Fatal("audit khoá sai người hoặc đối tượng")
	}
	c.expect(t, loser, http.MethodGet, "/auth/session", "", http.StatusUnauthorized, "SESSION_INVALID")
	c.expect(t, winner, http.MethodGet, "/users", "", http.StatusOK, "")
	for _, action := range []struct{ method, suffix, body string }{
		{http.MethodPost, "/lock", ""},
		{http.MethodDelete, "", ""},
		{http.MethodPut, "/role", `{"role":"read_only"}`},
	} {
		c.expect(t, winner, action.method, "/users/"+winner.userID+action.suffix, action.body,
			http.StatusConflict, "LAST_ADMINISTRATOR")
	}
}
