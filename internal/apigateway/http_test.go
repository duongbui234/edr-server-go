package apigateway_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
)

type authClient struct {
	iam.IdentityAccessServiceClient
	calls chan string
}

var testExpiry = time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)

func (c authClient) Login(_ context.Context, in *iam.LoginRequest, _ ...grpc.CallOption) (*iam.LoginResponse, error) {
	if in.GetIp() != "127.0.0.1" || uuid.Validate(in.GetRequestId()) != nil {
		return nil, status.Error(codes.Internal, "Gateway không chuyển IP/ID từ kết nối")
	}
	c.calls <- "login"
	return &iam.LoginResponse{
		SessionToken: make([]byte, 32),
		Session: &iam.Session{
			UserId: "8767b332-a783-46d3-a8b8-1a2755469109", Role: "administrator", Username: "admin",
			CsrfToken:     []byte("32-byte-csrf-token-for-test-only"),
			IdleExpiresAt: timestamppb.New(testExpiry), AbsoluteExpiresAt: timestamppb.New(testExpiry.Add(time.Hour)),
		},
	}, nil
}

func (c authClient) Check(_ context.Context, in *iam.CheckRequest, _ ...grpc.CallOption) (*iam.CheckResponse, error) {
	s := in.GetSession()
	c.calls <- "check"
	if s.GetIp() != "127.0.0.1" || s.GetRouteTemplate() != "/api/v1/auth/logout" || s.GetMethod() != "POST" || uuid.Validate(s.GetRequestId()) != nil {
		return nil, status.Error(codes.Internal, "Gateway chuyển sai ngữ cảnh")
	}
	if s.GetOrigin() == "https://unavailable.test" {
		return nil, status.Error(codes.Unavailable, "giả lập lỗi truyền tải")
	}
	if len(s.GetSessionToken()) != 32 {
		return &iam.CheckResponse{Decision: iam.CheckDecision_CHECK_DECISION_SESSION_INVALID}, nil
	}
	if string(s.GetCsrfToken()) != "32-byte-csrf-token-for-test-only" {
		return &iam.CheckResponse{Decision: iam.CheckDecision_CHECK_DECISION_CSRF_INVALID}, nil
	}
	return &iam.CheckResponse{Decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, Identity: &iam.CheckedIdentity{
		UserId: "8767b332-a783-46d3-a8b8-1a2755469109", Role: "administrator",
		AllGroups: true, Ip: "127.0.0.1", Action: "session.logout",
	}}, nil
}

func (c authClient) Logout(_ context.Context, _ *iam.LogoutRequest, _ ...grpc.CallOption) (*iam.LogoutResponse, error) {
	c.calls <- "logout"
	return &iam.LogoutResponse{}, nil
}

// TestConsoleAuthHTTPS kiểm hợp đồng qua kết nối TLS và đối chiếu thứ tự RPC.
func TestConsoleAuthHTTPS(t *testing.T) {
	auth := authClient{calls: make(chan string, 10)}
	_, err := apigateway.NewHandler(auth, nil, "https://console.test", filepath.Join(t.TempDir(), "dist"))
	if err == nil {
		t.Fatal("thiếu index.html vẫn tạo được handler")
	}
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	handler, err := apigateway.NewHandler(auth, nil, "https://console.test", dist)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(handler)
	defer srv.Close()

	// reply giữ phần phản hồi đã đọc xong, để thân luôn được đóng ngay trong do.
	type reply struct {
		StatusCode int
		Header     http.Header
		cookies    []*http.Cookie
		Body       []byte
	}
	do := func(path, origin, csrf string, cookie *http.Cookie, body string) reply {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), "POST", srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", "203.0.113.5")
		req.Header.Set("X-User-Role", "administrator")
		req.Header.Set("X-CSRF-Token", csrf)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return reply{StatusCode: resp.StatusCode, Header: resp.Header, cookies: resp.Cookies(), Body: data}
	}
	expect := func(resp reply, expected int, code string) {
		t.Helper()
		body := resp.Body
		if resp.StatusCode != expected || resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("HTTP %d, body %s, cache %q", resp.StatusCode, body, resp.Header.Get("Cache-Control"))
		}
		if code != "" {
			var out struct {
				Code string `json:"code"`
				ID   string `json:"request_id"`
			}
			if err := json.Unmarshal(body, &out); err != nil || out.Code != code || uuid.Validate(out.ID) != nil {
				t.Fatalf("lỗi OpenAPI: %s", body)
			}
		}
	}
	login := `{"username":"admin","password":"mật-khẩu-thử"}`
	expect(do("/api/v1/auth/login", "https://other.test", "", nil, login), 400, "INVALID_REQUEST")
	expect(do("/api/v1/auth/login", "https://console.test", "", nil, `{"username":"admin","password":"x","role":"admin"}`), 400, "INVALID_REQUEST")
	resp := do("/api/v1/auth/login", "https://console.test", "", nil, login)
	if resp.StatusCode != 200 || len(resp.cookies) != 1 {
		t.Fatalf("login: HTTP %d, cookies %v", resp.StatusCode, resp.cookies)
	}
	cookie := resp.cookies[0]
	if cookie.Name != "__Host-edr_session" || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" || cookie.Domain != "" {
		t.Fatalf("cookie không đúng hợp đồng: %+v", cookie)
	}
	var fields map[string]any
	if err := json.Unmarshal(resp.Body, &fields); err != nil || fields["user_id"] == nil || fields["csrf_token"] == nil || fields["idle_expires_at"] != "2026-12-19T12:00:00Z" || fields["username"] != "admin" || len(fields) != 7 {
		t.Fatalf("phiên không đúng OpenAPI: %+v (%v)", fields, err)
	}
	csrf := base64.RawURLEncoding.EncodeToString([]byte("32-byte-csrf-token-for-test-only"))
	expect(do("/api/v1/auth/%2flogout", "https://console.test", csrf, cookie, ""), 400, "INVALID_REQUEST")
	expect(do("/api/v1/auth/logout", "https://console.test", "", nil, ""), 401, "SESSION_INVALID")
	expect(do("/api/v1/auth/logout", "https://console.test", "", cookie, ""), 403, "CSRF_INVALID")
	expect(do("/api/v1/auth/logout", "https://unavailable.test", csrf, cookie, ""), 503, "TEMPORARILY_UNAVAILABLE")
	resp = do("/api/v1/auth/logout?activity=interactive", "https://console.test", csrf, cookie, "")
	expect(resp, 204, "")
	if cookies := resp.cookies; len(cookies) != 1 || cookies[0].MaxAge >= 0 || cookies[0].Name != cookie.Name {
		t.Fatalf("logout chưa xoá cookie: %v", cookies)
	}
	close(auth.calls)
	var sequence []string
	for call := range auth.calls {
		sequence = append(sequence, call)
	}
	if got := strings.Join(sequence, ","); got != "login,check,check,check,check,logout" {
		t.Fatalf("thứ tự RPC: %s", got)
	}
}
