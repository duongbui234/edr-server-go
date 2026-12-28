package integrationservice_test

// Ba tuyến máy chủ email qua HTTPS thật của API Gateway (06.22 mục 25, 26): phân quyền,
// khuôn thân, mã lỗi và việc mật khẩu không quay lại.

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/apigateway"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
)

// smtpBody dựng thân PUT trỏ vào máy chủ thư giả của s.
func smtpBody(t *testing.T, s *smtpLab, edit func(map[string]any)) string {
	t.Helper()
	body := map[string]any{
		"version": 0, "host": "localhost", "port": s.server.Port, "tls_mode": "starttls", "ca_pem": string(s.ca.PEM),
		"username": smtpUser, "password": smtpPassword, "from_address": "edr-server@corp.test", "enabled": false,
	}
	if edit != nil {
		edit(body)
	}
	data, err := json.Marshal(body)
	require.NoError(t, err)
	return string(data)
}

// Administrator khai, đọc lại và gửi thử được; mật khẩu không có trong phản hồi nào.
func TestAdministratorConfiguresAndTestsSmtpOverREST(t *testing.T) {
	t.Parallel()
	s := newSMTPLab(t, nil)
	c := startConsole(t, s.overview, apigateway.WithEmailAdmin(s.email))
	admin := c.login(t, "primary", "permanent-password")

	out := c.call(t, admin, http.MethodGet, "/integrations/smtp", "")
	require.Equal(t, http.StatusOK, out.status, out.body)
	require.JSONEq(t, `{"version":0,"host":"","port":0,"tls_mode":"","ca":[],"username":"","has_password":false,
		"secret_readable":true,"from_address":"","enabled":false}`, out.body)
	out = c.call(t, admin, http.MethodPost, "/integrations/smtp/test", `{"recipient":"truc@corp.test"}`)
	require.Equal(t, http.StatusConflict, out.status, out.body)
	require.Contains(t, out.body, "SMTP_NOT_CONFIGURED")

	out = c.call(t, admin, http.MethodPut, "/integrations/smtp", smtpBody(t, s, nil))
	require.Equal(t, http.StatusOK, out.status, out.body)
	require.JSONEq(t, `{"version":1}`, out.body)

	out = c.call(t, admin, http.MethodGet, "/integrations/smtp", "")
	require.Equal(t, http.StatusOK, out.status, out.body)
	require.Contains(t, out.body, `"tls_mode":"starttls"`)
	require.Contains(t, out.body, `"has_password":true`)
	require.Contains(t, out.body, `"subject":"CN=Lab Org CA"`)
	requireNoPassword(t, out.body, "phản hồi đọc cấu hình")

	out = c.call(t, admin, http.MethodPost, "/integrations/smtp/test", `{"recipient":"truc@corp.test"}`)
	require.Equal(t, http.StatusOK, out.status, out.body)
	var test struct {
		Accepted  bool   `json:"accepted"`
		Code      string `json:"code"`
		ErrorCode string `json:"error_code"`
	}
	require.NoError(t, json.Unmarshal([]byte(out.body), &test))
	require.True(t, test.Accepted, out.body)
	require.Contains(t, test.Code, "EDR-TEST-")
	require.Len(t, s.server.Messages(), 1)
	requireNoPassword(t, s.logs.String(), "log")
}

// Mật khẩu viết bằng chuỗi thoát của JSON tới máy chủ thư đúng từng ký tự.
func TestSmtpPasswordEscapesSurviveTheGateway(t *testing.T) {
	t.Parallel()
	const secret = "a<b>&\"c\\d/đ-😀\t"
	s := newSMTPLab(t, nil)
	s.server.Change(changePassword(secret))
	c := startConsole(t, s.overview, apigateway.WithEmailAdmin(s.email))
	admin := c.login(t, "primary", "permanent-password")
	body := smtpBody(t, s, func(b map[string]any) {
		b["password"] = json.RawMessage(`"a\u003cb\u003E\u0026\"c\\d\/\u0111-\ud83d\ude00\t"`)
	})
	out := c.call(t, admin, http.MethodPut, "/integrations/smtp", body)
	require.Equal(t, http.StatusOK, out.status, out.body)
	out = c.call(t, admin, http.MethodPost, "/integrations/smtp/test", `{"recipient":"truc@corp.test"}`)
	require.Contains(t, out.body, `"accepted":true`, out.body)

	// Nửa cặp surrogate không có ký tự nào: từ chối thay vì lưu một mật khẩu khác.
	out = c.call(t, admin, http.MethodPut, "/integrations/smtp",
		smtpBody(t, s, func(b map[string]any) { b["version"] = 1; b["password"] = json.RawMessage(`"a\ud83d"`) }))
	require.Equal(t, http.StatusBadRequest, out.status, out.body)
}

// Lỗi của dịch vụ đi ra đúng mã HTTP; thân sai khuôn bị Gateway từ chối.
func TestSmtpRESTErrors(t *testing.T) {
	t.Parallel()
	s := newSMTPLab(t, nil)
	c := startConsole(t, s.overview, apigateway.WithEmailAdmin(s.email))
	admin := c.login(t, "primary", "permanent-password")
	require.Equal(t, http.StatusOK, c.call(t, admin, http.MethodPut, "/integrations/smtp", smtpBody(t, s, nil)).status)

	out := c.call(t, admin, http.MethodPut, "/integrations/smtp", smtpBody(t, s, nil))
	require.Equal(t, http.StatusConflict, out.status, out.body)
	require.Contains(t, out.body, "INTEGRATION_VERSION_CONFLICT")

	out = c.call(t, admin, http.MethodPut, "/integrations/smtp",
		smtpBody(t, s, func(b map[string]any) { b["version"] = 1; b["tls_mode"] = "none"; b["from_address"] = "x" }))
	require.Equal(t, http.StatusUnprocessableEntity, out.status, out.body)
	require.Contains(t, out.body, `"tls_mode":"`+contract.FieldInvalid+`"`)
	require.Contains(t, out.body, `"from_address":"`+contract.FieldInvalid+`"`)

	out = c.call(t, admin, http.MethodPost, "/integrations/smtp/test", `{"recipient":""}`)
	require.Equal(t, http.StatusUnprocessableEntity, out.status, out.body)
	require.Contains(t, out.body, `"recipient":"`+contract.FieldRequired+`"`)

	for name, body := range map[string]string{
		"thiếu công tắc":            smtpBody(t, s, func(b map[string]any) { delete(b, "enabled") }),
		"trường lạ":                 smtpBody(t, s, func(b map[string]any) { b["skip_tls_verify"] = true }),
		"sai kiểu":                  smtpBody(t, s, func(b map[string]any) { b["port"] = "587" }),
		"mật khẩu không phải chuỗi": smtpBody(t, s, func(b map[string]any) { b["password"] = 1 }),
		"không phải JSON":           "password=abc",
	} {
		out = c.call(t, admin, http.MethodPut, "/integrations/smtp", body)
		require.Equal(t, http.StatusBadRequest, out.status, "%s: %s", name, out.body)
		requireNoPassword(t, out.body, name)
	}
	require.Equal(t, http.StatusBadRequest, c.call(t, admin, http.MethodGet, "/integrations/smtp?x=1", "").status)
}

// SOC Analyst và Read-only thấy tình trạng nhưng mọi tuyến cấu hình trả 403 kèm kiểm toán;
// chưa gắn client thì 503 (Đ30).
func TestOnlyAdministratorUsesSmtpRoutes(t *testing.T) {
	t.Parallel()
	s := newSMTPLab(t, nil)
	c := startConsole(t, s.overview, apigateway.WithEmailAdmin(s.email))
	admin := c.login(t, "primary", "permanent-password")
	body := smtpBody(t, s, nil)
	for _, who := range []account{
		c.createUser(t, admin, "phan-tich", auth.RoleSOCAnalyst),
		c.createUser(t, admin, "chi-xem", auth.RoleReadOnly),
	} {
		out := c.call(t, who, http.MethodGet, "/integrations", "")
		require.Equal(t, http.StatusOK, out.status, out.body)
		require.Contains(t, out.body, `"smtp":{"state":"not_configured"`)
		require.Equal(t, http.StatusForbidden, c.call(t, who, http.MethodGet, "/integrations/smtp", "").status)
		require.Equal(t, http.StatusForbidden, c.call(t, who, http.MethodPut, "/integrations/smtp", body).status)
		require.Equal(t, http.StatusForbidden, c.call(t, who, http.MethodPost, "/integrations/smtp/test", `{"recipient":"a@corp.test"}`).status)
	}
	require.Equal(t, 6, c.denied(t, contract.IntegrationsWrite))
	require.Zero(t, s.server.Sessions())
	require.Empty(t, s.audits(t))

	without := startConsole(t, s.overview)
	out := without.call(t, without.login(t, "primary", "permanent-password"), http.MethodGet, "/integrations/smtp", "")
	require.Equal(t, http.StatusServiceUnavailable, out.status, out.body)
}

// Bật khi dịch vụ không biết địa chỉ Web Console là 409 với mã riêng, không phải 503.
func TestEnablingSmtpWithoutConsoleOriginIs409(t *testing.T) {
	t.Parallel()
	s := newSMTPLab(t, nil, func(o *integrationservice.ServerOptions) { o.ConsoleOrigin = "" })
	c := startConsole(t, s.overview, apigateway.WithEmailAdmin(s.email))
	admin := c.login(t, "primary", "permanent-password")
	out := c.call(t, admin, http.MethodPut, "/integrations/smtp", smtpBody(t, s, func(b map[string]any) { b["enabled"] = true }))
	require.Equal(t, http.StatusConflict, out.status, out.body)
	require.Contains(t, out.body, "CONSOLE_ORIGIN_REQUIRED")
}
