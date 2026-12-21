package integration

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/identityaccess"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

const tokenConsoleOrigin = "https://console.test"

type tokenConsoleSession struct {
	ID     string `json:"user_id"`
	CSRF   string `json:"csrf_token"`
	cookie *http.Cookie
}

// startTokenConsole nối API Gateway qua mTLS đến IAM và Agent Management
// của lab l. Máy chủ HTTPS trả về dùng chứng chỉ dành riêng cho bài thử t;
// hàm dừng IAM tạo tình huống Check mất kết nối trong cùng fixture.
func startTokenConsole(t *testing.T, l *lab) (*httptest.Server, func()) {
	t.Helper()
	recorder := audit.New("identity-access", slog.New(slog.NewTextHandler(io.Discard, nil)), prometheus.NewRegistry())
	store := identityaccess.NewStore(identityDB, recorder)
	require.NoError(t, store.InitAdmin(t.Context(), "token-admin", []byte("token-admin-test-password"), "1000"))

	identity := loadInternalIdentity(t, l.internalIdentities, mtls.IdentityAccess)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := grpc.NewServer(grpc.Creds(credentials.NewTLS(identity.ServerTLS(mtls.APIGateway))))
	iam.RegisterIdentityAccessServiceServer(server, identityaccess.NewAuthServer(store, tokenConsoleOrigin))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	gateway := loadInternalIdentity(t, l.internalIdentities, mtls.APIGateway)
	authConn, err := apigateway.DialIdentityAccess(listener.Addr().String(), gateway, 5*time.Second)
	require.NoError(t, err)
	t.Cleanup(func() { _ = authConn.Close() })
	managementConn, err := apigateway.DialAgentManagement(l.managementConfig.GRPCAddr, gateway, 5*time.Second)
	require.NoError(t, err)
	t.Cleanup(func() { _ = managementConn.Close() })
	dist := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dist, "index.html"), []byte("<!doctype html>"), 0o600))
	handler, err := apigateway.NewHandler(iam.NewIdentityAccessServiceClient(authConn), am.NewAgentAdministrationServiceClient(managementConn), tokenConsoleOrigin, dist)
	require.NoError(t, err)
	https := httptest.NewTLSServer(handler)
	t.Cleanup(https.Close)
	return https, server.Stop
}

// TestEnrollmentTokenHTTPS kiểm từ cookie và CSRF đến PostgreSQL. Danh
// sách sau khi bị từ chối hoặc lỗi ghi kiểm toán phải giữ nguyên.
func TestEnrollmentTokenHTTPS(t *testing.T) {
	logFile, err := os.Create(filepath.Join(t.TempDir(), "lab.log"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = logFile.Close() })
	log := slog.New(slog.NewTextHandler(logFile, &slog.HandlerOptions{Level: slog.LevelDebug}))
	l := startLabWith(t, labOptions{log: log})
	https, stopIAM := startTokenConsole(t, l)

	// call gửi method, path, body và phiên như trình duyệt. Header tự khai
	// được gắn cả khi vai trò thật khác Administrator để kiểm Gateway bỏ qua.
	call := func(session tokenConsoleSession, method, path, body string, status int, code string) ([]byte, []*http.Cookie) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, https.URL+"/api/v1"+path, strings.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("Origin", tokenConsoleOrigin)
		req.Header.Set("X-User-Role", "administrator")
		req.Header.Set("X-User-Id", "6dd7a286-76db-4046-8f2e-24d55ba74988")
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if session.cookie != nil {
			req.AddCookie(session.cookie)
		}
		req.Header.Set("X-CSRF-Token", session.CSRF)
		resp, err := https.Client().Do(req)
		require.NoError(t, err)
		defer func() { _ = resp.Body.Close() }()
		data, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, status, resp.StatusCode, "%s %s", method, path)
		require.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
		if code != "" {
			var failure struct{ Code string }
			require.NoError(t, json.Unmarshal(data, &failure))
			require.Equal(t, code, failure.Code)
		}
		return data, resp.Cookies()
	}
	login := func(username, password string) tokenConsoleSession {
		t.Helper()
		body, cookies := call(tokenConsoleSession{}, http.MethodPost, "/auth/login", fmt.Sprintf(`{"username":%q,"password":%q}`, username, password), http.StatusOK, "")
		require.Len(t, cookies, 1)
		session := tokenConsoleSession{cookie: cookies[0]}
		require.NoError(t, json.Unmarshal(body, &session))
		require.NotEmpty(t, session.CSRF)
		return session
	}
	admin := login("token-admin", "token-admin-test-password")
	validAdminID, err := uuid.Parse(admin.ID)
	require.NoError(t, err)
	var limited []tokenConsoleSession
	for _, role := range []string{"soc_analyst", "read_only"} {
		call(admin, http.MethodPost, "/users", fmt.Sprintf(`{"username":%q,"role":%q,"temporary_password":"test-temporary-password"}`, role, role), http.StatusCreated, "")
		user := login(role, "test-temporary-password")
		call(user, http.MethodPost, "/auth/password/change", `{"current_password":"test-temporary-password","new_password":"test-permanent-password"}`, http.StatusNoContent, "")
		limited = append(limited, login(role, "test-permanent-password"))
	}

	const groups = "/agent-groups"
	const tokens = "/enrollment-tokens"
	const groupInput = `{"name":" Kế toán "}`
	group, _ := call(admin, http.MethodPost, groups, groupInput, http.StatusCreated, "")
	var createdGroup struct {
		ID   string `json:"group_id"`
		Name string `json:"name"`
	}
	require.NoError(t, json.Unmarshal(group, &createdGroup))
	require.Equal(t, "Kế toán", createdGroup.Name)
	call(admin, http.MethodPost, groups, groupInput, http.StatusConflict, "GROUP_NAME_CONFLICT")
	groupList, _ := call(admin, http.MethodGet, groups, "", http.StatusOK, "")
	require.Contains(t, string(groupList), createdGroup.ID)

	// issueBody gửi UUID đã chọn, giờ hết hạn UTC và số lượt theo hợp đồng.
	issueBody := func(groupID string, expires time.Time, uses int) string {
		return fmt.Sprintf(`{"group_id":%q,"expires_at":%q,"max_uses":%d}`, groupID, expires.UTC().Format(time.RFC3339), uses)
	}
	future := time.Now().Add(time.Hour)
	input := issueBody(createdGroup.ID, future, 1)
	call(admin, http.MethodPost, tokens, issueBody(uuid.NewString(), future, 1), http.StatusNotFound, "NOT_FOUND")
	call(admin, http.MethodPost, tokens, issueBody(createdGroup.ID, time.Now().Add(-time.Hour), 1), http.StatusBadRequest, "INVALID_REQUEST")
	call(admin, http.MethodPost, tokens, issueBody(createdGroup.ID, future, 0), http.StatusBadRequest, "INVALID_REQUEST")

	result, _ := call(admin, http.MethodPost, tokens, input, http.StatusCreated, "")
	var created struct {
		Secret string `json:"enrollment_token"`
		Token  struct {
			ID        string `json:"token_id"`
			CreatedBy string `json:"created_by"`
		} `json:"token"`
	}
	require.NoError(t, json.Unmarshal(result, &created))
	require.True(t, strings.HasPrefix(created.Secret, "edrenr_"), "thiếu bí mật trong phản hồi cấp token")
	require.Equal(t, admin.ID, created.Token.CreatedBy)
	identity, agentState := enrolledAgent(t, l, created.Secret)
	listPath, revokePath := tokens+"?group_id="+createdGroup.ID, tokens+"/"+created.Token.ID+"/revoke"
	baseline, _ := call(admin, http.MethodGet, listPath, "", http.StatusOK, "")
	require.False(t, strings.Contains(string(baseline), created.Secret), "danh sách trả bí mật")
	require.Contains(t, string(baseline), `"used_count":1`)
	require.Contains(t, string(baseline), `"status":"exhausted"`)
	for _, user := range limited {
		call(user, http.MethodGet, listPath, "", http.StatusForbidden, "FORBIDDEN")
		call(user, http.MethodPost, groups, `{"name":"forbidden"}`, http.StatusForbidden, "FORBIDDEN")
		call(user, http.MethodPost, tokens, input, http.StatusForbidden, "FORBIDDEN")
		call(user, http.MethodPost, revokePath, "", http.StatusForbidden, "FORBIDDEN")
	}
	noCSRF := tokenConsoleSession{cookie: admin.cookie}
	call(noCSRF, http.MethodPost, tokens, input, http.StatusForbidden, "CSRF_INVALID")
	call(noCSRF, http.MethodPost, revokePath, "", http.StatusForbidden, "CSRF_INVALID")

	// Chỉ làm lỗi INSERT kiểm toán của Administrator trong ca này. UUID đã
	// được kiểm trước khi gắn vào DDL; ca khác dùng actor khác vẫn chạy được.
	_, err = managementOwnerDB.ExecContext(t.Context(), fmt.Sprintf(`ALTER TABLE audit_events ADD CONSTRAINT test_token_audit_reject CHECK (actor_id <> '%s') NOT VALID`, validAdminID))
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := managementOwnerDB.Exec(`ALTER TABLE audit_events DROP CONSTRAINT IF EXISTS test_token_audit_reject`)
		require.NoError(t, err)
	})
	call(admin, http.MethodPost, tokens, input, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE")
	call(admin, http.MethodPost, revokePath, "", http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE")
	afterFailure, _ := call(admin, http.MethodGet, listPath, "", http.StatusOK, "")
	require.JSONEq(t, string(baseline), string(afterFailure))
	_, err = managementOwnerDB.ExecContext(t.Context(), `ALTER TABLE audit_events DROP CONSTRAINT test_token_audit_reject`)
	require.NoError(t, err)

	revoked, _ := call(admin, http.MethodPost, revokePath, "", http.StatusOK, "")
	require.False(t, strings.Contains(string(revoked), created.Secret), "phản hồi thu hồi trả bí mật")
	require.Contains(t, string(revoked), `"status":"revoked"`)
	openSession(t, l, identity, agentState).Close()
	var actions string
	var secretInAudit bool
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
		SELECT string_agg(action, ',' ORDER BY action), bool_or(strpos(to_jsonb(a)::text, $3) > 0)
		FROM audit_events AS a WHERE actor_id = $1 AND object_id = $2`, admin.ID, created.Token.ID, created.Secret).Scan(&actions, &secretInAudit))
	require.Equal(t, "enrollment_token.create,enrollment_token.revoke", actions)
	require.False(t, secretInAudit, "kiểm toán chứa bí mật")
	logs, err := os.ReadFile(logFile.Name())
	require.NoError(t, err)
	require.True(t, strings.Contains(string(logs), "không ghi được kiểm toán"), "chưa ghi lỗi kiểm toán vào log")
	require.False(t, strings.Contains(string(logs), created.Secret), "log chứa bí mật")

	checkMachinesHTTPS(t, l, createdGroup.ID, append(limited, admin), func(session tokenConsoleSession, path string) []byte {
		data, _ := call(session, http.MethodGet, path, "", http.StatusOK, "")
		return data
	})
	checkEnrollmentApprovalHTTPS(t, l, admin, limited, call)
	// Từ chối qua REST chạy trước ca thu hồi khẩn cấp, vì ca đó dừng IAM.
	checkEnrollmentRejectHTTPS(t, l, admin, limited, call)
	checkEmergencyRevokeHTTPS(t, l, admin, limited, call, stopIAM)
}
