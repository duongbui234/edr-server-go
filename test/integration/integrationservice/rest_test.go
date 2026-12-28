package integrationservice_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/identityaccess"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

const consoleOrigin = "https://console.test" // Origin mà API Gateway của test chấp nhận.

// console là cổng HTTPS thật của API Gateway, nối Identity & Access thật.
type console struct {
	http *httptest.Server // Cổng HTTPS mà test gọi như trình duyệt.
	iam  *sql.DB          // Database của Identity & Access, mở bằng superuser để đọc kiểm toán.
}

// denied đếm bản ghi access_denied mà Identity & Access đã ghi cho một hành động.
func (c console) denied(t *testing.T, action string) int {
	t.Helper()
	var count int
	require.NoError(t, c.iam.QueryRowContext(t.Context(), `SELECT count(*) FROM audit_events
		WHERE event_type = 'access_denied' AND action = $1 AND outcome = 'failure'`, action).Scan(&count))
	return count
}

// account là một phiên đăng nhập trong test.
type account struct {
	cookie *http.Cookie // Cookie phiên.
	csrf   string       // Token chống CSRF của phiên.
}

// reply là phản hồi HTTP đã đọc hết thân.
type reply struct {
	status int          // Mã HTTP.
	body   string       // Thân phản hồi.
	cookie *http.Cookie // Cookie đầu tiên; chỉ có ở lượt đăng nhập.
}

// startConsole dựng Identity & Access trên một database riêng và API Gateway trên
// HTTPS. integrations là client tới Integration Service; nil nghĩa là Gateway chưa
// được cấu hình địa chỉ của nó. options thêm client hay tuỳ chọn khác của Gateway.
func startConsole(t *testing.T, integrations integrationv1.IntegrationServiceClient, options ...apigateway.Option) console {
	t.Helper()
	database := "iam_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err := serverDB.ExecContext(t.Context(), "CREATE DATABASE "+database+" TEMPLATE edr_identity_access OWNER identity_access_migration")
	require.NoError(t, err)
	open := func(role string) *sql.DB {
		db, err := postgres.Open(t.Context(), dsnFor(database, role))
		require.NoError(t, err)
		t.Cleanup(func() { _ = db.Close() })
		return db
	}
	require.NoError(t, identityaccess.Migrate(t.Context(), open("identity_access_migration"), []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}))
	store := identityaccess.NewStore(open("identity_access_runtime"), audit.New("identity-access", logger(t), prometheus.NewRegistry()))
	require.NoError(t, store.InitAdmin(t.Context(), "primary", []byte("permanent-password"), "1000"))

	listener := bufconn.Listen(1 << 20)
	server := grpc.NewServer()
	// Bật fixture giới hạn nhóm để bài dựng được Administrator chỉ có vài nhóm; bảng rỗng thì mọi
	// tài khoản vẫn có toàn bộ nhóm.
	iam.RegisterIdentityAccessServiceServer(server,
		identityaccess.NewAuthServerWithClock(store, consoleOrigin, time.Now, identityaccess.WithGroupScopeFixture()))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///identity-access",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials())) // Đường tới IAM không phải thứ đang thử.
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	dist := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dist, "index.html"), []byte("<!doctype html>"), 0o600))
	// Đồng hồ tiến một giây mỗi lần đọc, để các lượt đăng nhập của test không bị ngân
	// sách đăng nhập theo giây chặn.
	var second atomic.Int64
	handler, err := apigateway.NewHandler(iam.NewIdentityAccessServiceClient(conn), nil, consoleOrigin, dist,
		append([]apigateway.Option{
			apigateway.WithClock(func() time.Time { return time.Unix(second.Add(1), 0) }),
			apigateway.WithIntegrationService(integrations),
		}, options...)...)
	require.NoError(t, err)
	https := httptest.NewTLSServer(handler)
	t.Cleanup(https.Close)
	return console{http: https, iam: open("postgres")}
}

// call gửi một yêu cầu với phiên đã cho như trình duyệt. body rỗng là không có thân.
func (c console) call(t *testing.T, who account, method, path, body string) reply {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), method, c.http.URL+"/api/v1"+path, strings.NewReader(body))
	require.NoError(t, err)
	request.Header.Set("Origin", consoleOrigin)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if who.cookie != nil {
		request.AddCookie(who.cookie)
		request.Header.Set("X-CSRF-Token", who.csrf)
	}
	response, err := c.http.Client().Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	out := reply{status: response.StatusCode, body: string(data)}
	if cookies := response.Cookies(); len(cookies) > 0 {
		out.cookie = cookies[0]
	}
	return out
}

// login đăng nhập và trả phiên.
func (c console) login(t *testing.T, username, password string) account {
	t.Helper()
	out := c.call(t, account{}, http.MethodPost, "/auth/login", `{"username":"`+username+`","password":"`+password+`"}`)
	require.Equal(t, http.StatusOK, out.status, out.body)
	var session struct {
		CSRF string `json:"csrf_token"`
	}
	require.NoError(t, json.Unmarshal([]byte(out.body), &session))
	return account{cookie: out.cookie, csrf: session.CSRF}
}

// createUser tạo tài khoản qua API, đổi mật khẩu tạm rồi đăng nhập lại.
func (c console) createUser(t *testing.T, admin account, username, role string) account {
	t.Helper()
	out := c.call(t, admin, http.MethodPost, "/users", `{"username":"`+username+`","role":"`+role+`","temporary_password":"temporary-password"}`)
	require.Equal(t, http.StatusCreated, out.status, out.body)
	out = c.call(t, c.login(t, username, "temporary-password"), http.MethodPost, "/auth/password/change",
		`{"current_password":"temporary-password","new_password":"permanent-password"}`)
	require.Equal(t, http.StatusNoContent, out.status, out.body)
	return c.login(t, username, "permanent-password")
}

// notConfigured là thân GET /api/v1/integrations khi chưa ai khai SIEM hay máy chủ email.
// Đây là hợp đồng với trang Tích hợp của Console (web/console/src/integrations/contracts.ts).
// Chưa khai thì smtp không bao giờ "cũ": số chờ được đếm ngay lúc hỏi, và chưa có gì để theo dõi.
const notConfigured = `{"siem":{"state":"not_configured","last_sent_at":null,"last_error_code":"","last_error_at":null,` +
	`"down_since":null,"pending_messages":0,"oldest_pending_at":null,"updated_at":null,"stale":false,"gaps":[],"resend":null},` +
	`"smtp":{"state":"not_configured","last_success_at":null,"last_error_code":"","last_error_at":null,"failing_since":null,` +
	`"waiting_emails":0,"oldest_waiting_at":null,"failed_24h":0,"stale":false,"updated_at":null},"ioc_sources":[]}`

// TestEveryRoleSeesSIEMNotConfigured đi hết đường của trang Tích hợp: HTTPS → Check ở
// Identity & Access → mTLS tới Integration Service → PostgreSQL. Chưa đăng nhập thì 401.
func TestEveryRoleSeesSIEMNotConfigured(t *testing.T) {
	t.Parallel()
	c := startConsole(t, newLab(t).client(t, mtls.APIGateway))
	admin := c.login(t, "primary", "permanent-password")
	for _, who := range []account{
		admin,
		c.createUser(t, admin, "phan-tich", auth.RoleSOCAnalyst),
		c.createUser(t, admin, "chi-xem", auth.RoleReadOnly),
	} {
		out := c.call(t, who, http.MethodGet, "/integrations", "")
		require.Equal(t, http.StatusOK, out.status, out.body)
		require.JSONEq(t, notConfigured, out.body)
	}
	anonymous := c.call(t, account{}, http.MethodGet, "/integrations", "")
	require.Equal(t, http.StatusUnauthorized, anonymous.status, anonymous.body)
	require.NotContains(t, anonymous.body, "siem")
}

// TestIntegrationsReturn503WithoutTheServiceWhileOtherPagesWork: Gateway chưa được cấu
// hình địa chỉ, hoặc Integration Service đã dừng, thì chỉ tuyến tích hợp trả 503.
func TestIntegrationsReturn503WithoutTheServiceWhileOtherPagesWork(t *testing.T) {
	t.Parallel()
	_, load := internalIdentities(t)
	// Kết nối mTLS tới một cổng không ai nghe: giống hệt lúc container đã dừng.
	stopped, err := load(mtls.APIGateway).Dial(freeAddress(t), mtls.IntegrationService)
	require.NoError(t, err)
	t.Cleanup(func() { _ = stopped.Close() })
	for name, client := range map[string]integrationv1.IntegrationServiceClient{
		"chưa cấu hình địa chỉ": nil,
		"dịch vụ đã dừng":       integrationv1.NewIntegrationServiceClient(stopped),
	} {
		c := startConsole(t, client)
		admin := c.login(t, "primary", "permanent-password")
		out := c.call(t, admin, http.MethodGet, "/integrations", "")
		require.Equal(t, http.StatusServiceUnavailable, out.status, "%s: %s", name, out.body)
		require.Contains(t, out.body, "TEMPORARILY_UNAVAILABLE", name)
		other := c.call(t, admin, http.MethodGet, "/users", "")
		require.Equal(t, http.StatusOK, other.status, "%s: %s", name, other.body)
		// Chưa đăng nhập vẫn là 401, không lộ rằng tính năng đang tắt.
		require.Equal(t, http.StatusUnauthorized, c.call(t, account{}, http.MethodGet, "/integrations", "").status, name)
	}
}

// TestEveryRoleSeesSinceWhenTheSIEMHasBeenBroken: cả ba vai trò đọc được từ lúc nào việc gửi
// hỏng, và số liệu có còn được cập nhật không. Luồng gửi ngừng ghi thì trang không được nhận
// số cũ như số mới.
func TestEveryRoleSeesSinceWhenTheSIEMHasBeenBroken(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	s.downSIEM(t)
	s.stop() // Không còn ai ghi nhịp.
	// Đẩy hai mốc về quá khứ thay vì chờ hơn một phút thật.
	s.exec(t, "UPDATE siem_status SET updated_at = now() - interval '2 minutes'")
	s.exec(t, "UPDATE siem_config SET enabled_at = now() - interval '2 minutes'")
	c := startConsole(t, s.client)
	admin := c.login(t, "primary", "permanent-password")

	for _, who := range []account{
		admin,
		c.createUser(t, admin, "phan-tich", auth.RoleSOCAnalyst),
		c.createUser(t, admin, "chi-xem", auth.RoleReadOnly),
	} {
		out := c.call(t, who, http.MethodGet, "/integrations", "")
		require.Equal(t, http.StatusOK, out.status, out.body)
		var body struct {
			SIEM struct {
				DownSince *string `json:"down_since"` // Giờ bắt đầu hỏng; null khi đang ổn.
				Stale     bool    `json:"stale"`      // Số liệu đã cũ.
			} `json:"siem"` // Khoá duy nhất của thân.
		}
		require.NoError(t, json.Unmarshal([]byte(out.body), &body), out.body)
		require.NotNil(t, body.SIEM.DownSince, out.body)
		require.True(t, body.SIEM.Stale, out.body)
	}
}
