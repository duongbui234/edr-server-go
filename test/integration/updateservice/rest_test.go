package updateservice_test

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
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/identityaccess"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

const consoleOrigin = "https://console.test" // Origin mà API Gateway của test chấp nhận.

// console là cổng HTTPS thật của API Gateway, nối Identity & Access thật.
type console struct {
	http    *httptest.Server // Cổng HTTPS mà test gọi như trình duyệt.
	iam     *sql.DB          // Superuser trên database của Identity & Access: phạm vi nhóm, phiên, kiểm toán.
	stopIAM func()           // Dừng Identity & Access.
	runIAM  func()           // Chạy lại nó trên cùng database.
}

// account là một phiên đăng nhập trong test.
type account struct {
	cookie *http.Cookie // Cookie phiên; nil là chưa đăng nhập.
	csrf   string       // Token chống CSRF của phiên.
}

// reply là phản hồi HTTP đã đọc hết thân.
type reply struct {
	status int          // Mã HTTP.
	body   string       // Thân phản hồi.
	cookie *http.Cookie // Cookie đầu tiên; chỉ có ở lượt đăng nhập.
}

// startConsole dựng Identity & Access trên một database riêng và API Gateway trên HTTPS.
// packages là client tới Update Service; nil nghĩa là Gateway chưa được cấu hình địa chỉ. options
// gắn thêm client của dịch vụ khác.
func startConsole(t *testing.T, packages updatev1.PackageAdminServiceClient, options ...apigateway.Option) console {
	t.Helper()
	database := "iam_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err := serverDB.ExecContext(t.Context(), "CREATE DATABASE "+database+" TEMPLATE edr_identity_access OWNER identity_access_migration")
	require.NoError(t, err)
	require.NoError(t, identityaccess.Migrate(t.Context(), openDB(t, database, "identity_access_migration"),
		[]netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}))
	store := identityaccess.NewStore(openDB(t, database, "identity_access_runtime"), audit.New("identity-access", logger(t), prometheus.NewRegistry()))
	require.NoError(t, store.InitAdmin(t.Context(), "primary", []byte("permanent-password"), "1000"))

	// Bật fixture phạm vi nhóm để thử Administrator chỉ được cấp vài nhóm; không có dòng nào thì
	// mọi tài khoản có toàn bộ nhóm như sản phẩm.
	access := identityaccess.NewAuthServerWithClock(store, consoleOrigin, time.Now, identityaccess.WithGroupScopeFixture())
	var listener atomic.Pointer[bufconn.Listener] // Cổng của lần chạy hiện tại; runIAM thay khi chạy lại.
	var server *grpc.Server
	runIAM := func() {
		opened := bufconn.Listen(1 << 20)
		listener.Store(opened)
		server = grpc.NewServer()
		iam.RegisterIdentityAccessServiceServer(server, access)
		go func(running *grpc.Server) { _ = running.Serve(opened) }(server)
	}
	runIAM()
	stopIAM := func() { server.Stop() } // Đóng luôn cổng, nên lần nối sau bị từ chối.
	t.Cleanup(stopIAM)
	conn, err := grpc.NewClient("passthrough:///identity-access",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.Load().DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials())) // Đường tới IAM không phải thứ đang thử.
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	dist := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dist, "index.html"), []byte("<!doctype html>"), 0o600))
	// Đồng hồ tiến một giây mỗi lần đọc, để các lượt đăng nhập của test không bị ngân sách
	// đăng nhập theo giây chặn.
	var second atomic.Int64
	handler, err := apigateway.NewHandler(iam.NewIdentityAccessServiceClient(conn), nil, consoleOrigin, dist, append(options,
		apigateway.WithClock(func() time.Time { return time.Unix(second.Add(1), 0) }),
		apigateway.WithUpdateService(packages))...)
	require.NoError(t, err)
	https := httptest.NewTLSServer(handler)
	t.Cleanup(https.Close)
	return console{http: https, iam: openDB(t, database, "postgres"), stopIAM: stopIAM, runIAM: runIAM}
}

// call gửi một yêu cầu với phiên đã cho như trình duyệt. body rỗng là không có thân.
func (c console) call(t *testing.T, who account, method, path, body string) reply {
	t.Helper()
	contentType := ""
	if body != "" {
		contentType = "application/json"
	}
	return c.send(t, who, method, path, contentType, strings.NewReader(body))
}

// send như call nhưng nhận kiểu và thân bất kỳ, cho phần gói gửi dạng byte thô. contentType
// rỗng là không khai.
func (c console) send(t *testing.T, who account, method, path, contentType string, body io.Reader) reply {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), method, c.http.URL+"/api/v1"+path, body)
	require.NoError(t, err)
	request.Header.Set("Origin", consoleOrigin)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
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

// TestEveryRoleOpensPackagesPage đi hết đường của trang Gói cập nhật: HTTPS → Check ở
// Identity & Access → mTLS tới Update Service → PostgreSQL. Chưa đăng nhập thì 401. Không
// phương thức nào trên tuyến này ghi được: khoá chỉ vào server qua tệp trên máy chủ.
func TestEveryRoleOpensPackagesPage(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	keyID := l.writeKey(t, "agent/lab.pem")
	c := startConsole(t, l.client(t, mtls.APIGateway))
	admin := c.login(t, "primary", "permanent-password")
	for _, who := range []account{
		admin,
		c.createUser(t, admin, "phan-tich", auth.RoleSOCAnalyst),
		c.createUser(t, admin, "chi-xem", auth.RoleReadOnly),
	} {
		out := c.call(t, who, http.MethodGet, "/packages", "")
		require.Equal(t, http.StatusOK, out.status, out.body)
		var body struct {
			FreeBytes   uint64 `json:"free_bytes"` // Chỗ trống của kho.
			TrustedKeys []struct {
				Kind   string   `json:"kind"`    // Loại gói.
				KeyIDs []string `json:"key_ids"` // Mã khoá đang tin.
			} `json:"trusted_keys"` // Đủ ba loại.
			Packages []json.RawMessage `json:"packages"` // Kho gói.
		}
		require.NoError(t, json.Unmarshal([]byte(out.body), &body), out.body)
		require.Positive(t, body.FreeBytes)
		require.Len(t, body.TrustedKeys, 3)
		require.Equal(t, "agent", body.TrustedKeys[0].Kind)
		require.Equal(t, []string{keyID}, body.TrustedKeys[0].KeyIDs)
		require.NotNil(t, body.Packages, "kho trống là [], không phải null")
		require.Empty(t, body.Packages)
	}
	anonymous := c.call(t, account{}, http.MethodGet, "/packages", "")
	require.Equal(t, http.StatusUnauthorized, anonymous.status, anonymous.body)
	require.NotContains(t, anonymous.body, keyID)
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		out := c.call(t, admin, method, "/packages", `{}`)
		require.Contains(t, []int{http.StatusNotFound, http.StatusMethodNotAllowed}, out.status, "%s: %s", method, out.body)
	}
}

// TestPackagesReturn503WithoutTheServiceWhileOtherPagesWork: Gateway chưa được cấu hình địa
// chỉ, hoặc Update Service đã dừng, thì chỉ trang Gói cập nhật trả 503.
func TestPackagesReturn503WithoutTheServiceWhileOtherPagesWork(t *testing.T) {
	t.Parallel()
	dir := identities(t)
	// Kết nối mTLS tới một cổng không ai nghe: giống hệt lúc container đã dừng.
	stopped, err := loadIdentity(t, filepath.Join(dir, mtls.APIGateway), mtls.APIGateway).Dial(freeAddress(t), mtls.UpdateService)
	require.NoError(t, err)
	t.Cleanup(func() { _ = stopped.Close() })
	for name, client := range map[string]updatev1.PackageAdminServiceClient{
		"chưa cấu hình địa chỉ": nil,
		"dịch vụ đã dừng":       updatev1.NewPackageAdminServiceClient(stopped),
	} {
		t.Run(name, func(t *testing.T) {
			c := startConsole(t, client)
			admin := c.login(t, "primary", "permanent-password")
			out := c.call(t, admin, http.MethodGet, "/packages", "")
			require.Equal(t, http.StatusServiceUnavailable, out.status, out.body)
			require.Contains(t, out.body, "TEMPORARILY_UNAVAILABLE")
			other := c.call(t, admin, http.MethodGet, "/users", "")
			require.Equal(t, http.StatusOK, other.status, other.body)
			// Chưa đăng nhập vẫn là 401, không lộ rằng tính năng đang tắt.
			require.Equal(t, http.StatusUnauthorized, c.call(t, account{}, http.MethodGet, "/packages", "").status)
		})
	}
}
