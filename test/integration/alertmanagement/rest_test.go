package alertmanagement_test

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
	"slices"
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

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/identityaccess"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

const consoleOrigin = "https://console.test" // Origin mà API Gateway của test chấp nhận.

// console là cổng HTTPS thật của API Gateway, nối Identity & Access thật và Alert
// Management của lab, để kiểm đúng thứ trình duyệt nhận được.
type console struct {
	http  *httptest.Server // Cổng HTTPS của API Gateway.
	users *sql.DB          // Superuser trên database của Identity & Access, để gán nhóm cho tài khoản.
}

// account là một phiên đăng nhập trong test.
type account struct {
	id     string       // ID tài khoản.
	cookie *http.Cookie // Cookie phiên.
	csrf   string       // Token chống CSRF của phiên.
}

// reply là phản hồi HTTP đã đọc hết thân.
type reply struct {
	status int
	body   string
	cookie *http.Cookie // Cookie đầu tiên; chỉ có ở lượt đăng nhập.
	header http.Header  // Header của phản hồi, cho các tuyến trả tệp tải về.
}

// startConsole dựng Identity & Access trên một database riêng và API Gateway trên
// HTTPS. Phạm vi nhóm bật bằng bảng fixture, đúng cách lab nghiệm thu làm.
// agents là Agent Management cho bộ lọc theo Máy và theo nhóm; không truyền là không có.
func (l *lab) startConsole(t *testing.T, agents ...inventory) console {
	t.Helper()
	var machines am.AgentAdministrationServiceClient
	var policies am.AgentPolicyServiceClient
	if len(agents) > 0 {
		machines, policies = agents[0].client, agents[0].policies
	}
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
	iam.RegisterIdentityAccessServiceServer(server,
		identityaccess.NewAuthServerWithClock(store, consoleOrigin, time.Now, identityaccess.WithGroupScopeFixture()))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///identity-access",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	dist := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dist, "index.html"), []byte("<!doctype html>"), 0o600))
	// Đồng hồ tiến một giây mỗi lần đọc, để các lượt đăng nhập của test không bị
	// ngân sách đăng nhập theo giây chặn.
	var second atomic.Int64
	handler, err := apigateway.NewHandler(iam.NewIdentityAccessServiceClient(conn), machines, consoleOrigin, dist,
		apigateway.WithClock(func() time.Time { return time.Unix(second.Add(1), 0) }),
		apigateway.WithAlertManagement(l.client(t)), apigateway.WithAgentPolicies(policies))
	require.NoError(t, err)
	https := httptest.NewTLSServer(handler)
	t.Cleanup(https.Close)
	return console{http: https, users: open("postgres")}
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
	out := reply{status: response.StatusCode, body: string(data), header: response.Header}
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
		UserID string `json:"user_id"`
		CSRF   string `json:"csrf_token"`
	}
	require.NoError(t, json.Unmarshal([]byte(out.body), &session))
	return account{id: session.UserID, cookie: out.cookie, csrf: session.CSRF}
}

// createUser tạo tài khoản qua API, đổi mật khẩu tạm rồi đăng nhập lại. Có groups
// thì tài khoản chỉ được thấy các nhóm đó.
func (c console) createUser(t *testing.T, admin account, username, role string, groups ...uuid.UUID) account {
	t.Helper()
	out := c.call(t, admin, http.MethodPost, "/users", `{"username":"`+username+`","role":"`+role+`","temporary_password":"temporary-password"}`)
	require.Equal(t, http.StatusCreated, out.status, out.body)
	out = c.call(t, c.login(t, username, "temporary-password"), http.MethodPost, "/auth/password/change",
		`{"current_password":"temporary-password","new_password":"permanent-password"}`)
	require.Equal(t, http.StatusNoContent, out.status, out.body)
	user := c.login(t, username, "permanent-password")
	for _, group := range groups {
		_, err := c.users.ExecContext(t.Context(), "INSERT INTO iam_user_group_scope (user_id, group_id) VALUES ($1, $2)", user.id, group)
		require.NoError(t, err)
	}
	return user
}

// alertPage là phần của trang danh sách mà các bài kiểm đọc.
type alertPage struct {
	Items []struct {
		ID       string `json:"alert_id"`
		Title    string `json:"title"`
		Agents   int    `json:"agent_count"`
		Hostname string `json:"latest_hostname"`
	} `json:"items"`
	Next *string `json:"next_cursor"`
}

// list đọc một trang danh sách và trả ID theo đúng thứ tự cùng cả trang.
func (c console) list(t *testing.T, who account, query string) ([]string, alertPage) {
	t.Helper()
	out := c.call(t, who, http.MethodGet, "/alerts"+query, "")
	require.Equal(t, http.StatusOK, out.status, out.body)
	var page alertPage
	require.NoError(t, json.Unmarshal([]byte(out.body), &page))
	var ids []string
	for _, item := range page.Items {
		ids = append(ids, item.ID)
	}
	return ids, page
}

// TestConsoleAlertsAcrossRolesAndGroups đi hết đường của trang Cảnh báo từ HTTPS
// tới PostgreSQL. Cả ba vai trò xem được danh sách và chi tiết. Người chỉ có một
// nhóm chỉ thấy cảnh báo chạm Máy của nhóm mình: ID biết trước của nhóm khác trả
// 404 giống hệt ID không tồn tại, và không chỗ nào lộ tên Máy hay số Máy bị ẩn.
func TestConsoleAlertsAcrossRolesAndGroups(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	oldFormat := l.scopeAlerts(t)
	ids := []string{alertID(1).String(), alertID(2).String(), alertID(3).String(), alertID(4).String(), oldFormat}
	c := l.startConsole(t)
	admin := c.login(t, "primary", "permanent-password")
	all := []string{ids[4], ids[3], ids[2], ids[1], ids[0]} // Mới nhận trước.

	for _, tt := range []struct {
		name  string
		who   account
		sees  []string
		hosts []string // Tên Máy hiện ở cảnh báo 3, cảnh báo chạm cả hai nhóm.
	}{
		{"Administrator", admin, all, []string{"KT-03", "KT-01"}},
		{"SOC Analyst", c.createUser(t, admin, "analyst", "soc_analyst"), all, []string{"KT-03", "KT-01"}},
		{"Read-only", c.createUser(t, admin, "reader", "read_only"), all, []string{"KT-03", "KT-01"}},
		{"SOC Analyst nhóm A", c.createUser(t, admin, "analyst-a", "soc_analyst", groupA), []string{ids[2], ids[0]}, []string{"KT-01"}},
		{"Read-only nhóm B", c.createUser(t, admin, "reader-b", "read_only", groupB), []string{ids[2], ids[1]}, []string{"KT-03"}},
		{"SOC Analyst nhóm khác", c.createUser(t, admin, "analyst-c", "soc_analyst", uuid.New()), nil, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			listed, page := c.list(t, tt.who, "")
			require.Equal(t, tt.sees, listed)
			require.Nil(t, page.Next)
			missing := c.call(t, tt.who, http.MethodGet, "/alerts/"+alertID(99).String(), "")
			for _, id := range ids {
				out := c.call(t, tt.who, http.MethodGet, "/alerts/"+id, "")
				if slices.Contains(tt.sees, id) {
					require.Equal(t, http.StatusOK, out.status, out.body)
					continue
				}
				require.Equal(t, http.StatusNotFound, out.status, out.body)
				require.Equal(t, withoutRequestID(t, missing.body), withoutRequestID(t, out.body), "ngoài phạm vi giống hệt không tồn tại")
			}
			if tt.hosts == nil {
				return
			}
			shared := page.Items[slices.Index(tt.sees, ids[2])]
			require.Equal(t, len(tt.hosts), shared.Agents)
			require.Equal(t, tt.hosts[0], shared.Hostname)
			var detail struct {
				Agents []struct {
					Hostname string `json:"hostname"`
				} `json:"agents"`
				Outside bool `json:"agents_outside_scope"`
			}
			out := c.call(t, tt.who, http.MethodGet, "/alerts/"+ids[2], "")
			require.NoError(t, json.Unmarshal([]byte(out.body), &detail))
			var hosts []string
			for _, agent := range detail.Agents {
				hosts = append(hosts, agent.Hostname)
			}
			require.Equal(t, tt.hosts, hosts)
			require.Equal(t, len(tt.hosts) == 1, detail.Outside)
		})
	}

	t.Run("chưa đăng nhập", func(t *testing.T) {
		require.Equal(t, http.StatusUnauthorized, c.call(t, account{}, http.MethodGet, "/alerts", "").status)
		require.Equal(t, http.StatusUnauthorized, c.call(t, account{}, http.MethodGet, "/alerts/"+ids[0], "").status)
	})
}

// withoutRequestID bỏ ID của yêu cầu khỏi thân lỗi, để so hai lỗi của hai yêu cầu.
func withoutRequestID(t *testing.T, body string) map[string]any {
	t.Helper()
	var out map[string]any
	require.NoError(t, json.Unmarshal([]byte(body), &out))
	require.NotEmpty(t, out["request_id"])
	delete(out, "request_id")
	return out
}

// TestConsoleListsOpenAlertsPageByPage kiểm bộ lọc "chưa đóng" mà trang mở sẵn và
// việc lật trang qua HTTPS.
func TestConsoleListsOpenAlertsPageByPage(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	for n := 1; n <= 5; n++ {
		l.apply(t, newMessage(t, n, nil))
	}
	l.exec(t, "UPDATE alert SET status = 'in_progress', status_seq = 2, status_changed_at = now() WHERE alert_id = $1", idBytes(4))
	l.close(t, 3, "resolved")
	l.close(t, 1, "false_positive")
	c := l.startConsole(t)
	admin := c.login(t, "primary", "permanent-password")

	const open = "?status=new,in_progress&limit=2"
	first, page := c.list(t, admin, open)
	require.Equal(t, []string{alertID(5).String(), alertID(4).String()}, first)
	require.NotNil(t, page.Next)
	second, page := c.list(t, admin, open+"&cursor="+*page.Next)
	require.Equal(t, []string{alertID(2).String()}, second)
	require.Nil(t, page.Next)

	every, _ := c.list(t, admin, "")
	require.Len(t, every, 5, "không ghi status thì không lọc")
}

// TestConsoleShowsAlertsRebuiltAfterRestore kiểm lời hứa của mục 11 ở đúng chỗ
// người dùng nhìn: khôi phục database về bản sao lưu cũ thì cảnh báo tạo sau bản
// đó được dựng lại từ topic và hiện lại, kèm số lần đúng.
func TestConsoleShowsAlertsRebuiltAfterRestore(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.createTopic(t, 1)
	c := l.startConsole(t)
	admin := c.login(t, "primary", "permanent-password")

	first := l.startConsumer(t, nil)
	l.send(t, newRecord(t, 1, nil))
	l.waitForPosition(t, 1)
	backup := l.dump(t)

	l.send(t, newRecord(t, 2, func(m *alertcontract.Message) { m.Count = 7 }), newRecord(t, 1, nil))
	l.waitForPosition(t, 3)
	before, _ := c.list(t, admin, "")
	require.Equal(t, []string{alertID(1).String(), alertID(2).String()}, before)
	first.stop()

	l.restore(t, backup)
	afterRestore, _ := c.list(t, admin, "")
	require.Equal(t, []string{alertID(1).String()}, afterRestore, "bản sao lưu chưa có cảnh báo 2")
	l.startConsumer(t, nil)
	l.waitForPosition(t, 3)
	rebuilt, _ := c.list(t, admin, "")
	require.Equal(t, before, rebuilt)
	out := c.call(t, admin, http.MethodGet, "/alerts/"+alertID(2).String(), "")
	require.Equal(t, http.StatusOK, out.status, out.body)
	require.Contains(t, out.body, `"event_count":7`)
}
