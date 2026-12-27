package integrationservice_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// siemBody dựng thân PUT /integrations/siem như trang Tích hợp gửi. extra ghi đè hay
// thêm trường; giá trị nil là bỏ hẳn trường đó khỏi thân.
func siemBody(t *testing.T, version uint64, port uint16, extra map[string]any) string {
	t.Helper()
	body := map[string]any{
		"version": version, "host": "localhost", "port": port, "min_severity": 3, "enabled": false,
	}
	for name, value := range extra {
		if value == nil {
			delete(body, name)
			continue
		}
		body[name] = value
	}
	data, err := json.Marshal(body)
	require.NoError(t, err)
	return string(data)
}

// restError là thân lỗi chung của API Gateway.
type restError struct {
	Code   string            `json:"code"`   // Mã máy đọc được.
	Fields map[string]string `json:"fields"` // Ô sai → mã, chỉ có ở 422.
}

// decodeError đọc thân lỗi và đòi đúng mã HTTP.
func decodeError(t *testing.T, out reply, status int) restError {
	t.Helper()
	require.Equal(t, status, out.status, out.body)
	var body restError
	require.NoError(t, json.Unmarshal([]byte(out.body), &body), out.body)
	return body
}

// TestSIEMConfigOverRESTAndSendTest đi hết đường của Administrator trên trang Tích hợp:
// đọc khi chưa khai, lưu kèm CA và chứng chỉ phía EDR, đọc lại, gửi bản thử.
func TestSIEMConfigOverRESTAndSendTest(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	c := startConsole(t, s.client)
	admin := c.login(t, "primary", "permanent-password")

	empty := c.call(t, admin, http.MethodGet, "/integrations/siem", "")
	require.Equal(t, http.StatusOK, empty.status, empty.body)
	// Đây là hợp đồng với web/console/src/integrations/contracts.ts.
	require.JSONEq(t, `{"version":0,"host":"","port":0,"min_severity":0,"enabled":false,"ca":[],
		"client_certificate":null,"secret_readable":true}`, empty.body)

	missing := c.call(t, admin, http.MethodPost, "/integrations/siem/test", "")
	require.Equal(t, "SIEM_NOT_CONFIGURED", decodeError(t, missing, http.StatusConflict).Code)

	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	saved := c.call(t, admin, http.MethodPut, "/integrations/siem", siemBody(t, 0, receiver.Port, map[string]any{
		"ca_pem":             string(s.ca.PEM),
		"client_certificate": map[string]any{"remove": false, "cert_pem": string(s.edr.CertPEM), "key_pem": string(s.edr.KeyPEM)},
	}))
	require.Equal(t, http.StatusOK, saved.status, saved.body)
	require.JSONEq(t, `{"version":1}`, saved.body)

	read := c.call(t, admin, http.MethodGet, "/integrations/siem", "")
	require.Equal(t, http.StatusOK, read.status, read.body)
	require.NotContains(t, read.body, "PRIVATE KEY")
	require.NotContains(t, read.body, "BEGIN", "không trả lại PEM nào, chỉ tên và hạn")
	var config struct {
		Version           uint64 `json:"version"`
		Host              string `json:"host"`
		CA                []struct{ Subject, NotAfter string }
		ClientCertificate *struct {
			Subject  string `json:"subject"`
			NotAfter string `json:"not_after"`
		} `json:"client_certificate"`
		SecretReadable bool `json:"secret_readable"`
	}
	require.NoError(t, json.Unmarshal([]byte(read.body), &config))
	require.EqualValues(t, 1, config.Version)
	require.Equal(t, "localhost", config.Host)
	require.Len(t, config.CA, 1)
	require.Equal(t, "CN=Lab Org CA", config.CA[0].Subject)
	require.NotNil(t, config.ClientCertificate)
	require.Equal(t, "CN=edr-client", config.ClientCertificate.Subject)
	require.NotEmpty(t, config.ClientCertificate.NotAfter)
	require.True(t, config.SecretReadable)

	tested := c.call(t, admin, http.MethodPost, "/integrations/siem/test", "")
	require.Equal(t, http.StatusOK, tested.status, tested.body)
	var result struct {
		Written   bool   `json:"written"`
		Code      string `json:"code"`
		ErrorCode string `json:"error_code"`
	}
	require.NoError(t, json.Unmarshal([]byte(tested.body), &result))
	require.True(t, result.Written, tested.body)
	require.Empty(t, result.ErrorCode)
	require.Contains(t, result.Code, "EDR-TEST-")
	require.Len(t, receiver.Frames(), 1)
	require.Contains(t, receiver.Frames()[0], result.Code)
}

// TestSIEMConfigRESTRefusals: ô sai, bản cũ và thân lạ đi ra đúng mã HTTP, và phản hồi
// không lặp lại thứ người dùng đã dán.
func TestSIEMConfigRESTRefusals(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	c := startConsole(t, s.client)
	admin := c.login(t, "primary", "permanent-password")

	// Dán khoá riêng vào ô CA: lỗi chỉ đúng ô, và khoá không quay lại trong phản hồi.
	pasted := c.call(t, admin, http.MethodPut, "/integrations/siem",
		siemBody(t, 0, 6514, map[string]any{"ca_pem": string(s.edr.KeyPEM)}))
	invalid := decodeError(t, pasted, http.StatusUnprocessableEntity)
	require.Equal(t, "VALIDATION_FAILED", invalid.Code)
	require.Equal(t, map[string]string{"ca_pem": "NOT_CERTIFICATE"}, invalid.Fields)
	require.NotContains(t, pasted.body, "PRIVATE KEY")

	// Số ngoài miền của uint16: là lỗi của ô, không phải thân hỏng.
	wide := c.call(t, admin, http.MethodPut, "/integrations/siem",
		strings.Replace(siemBody(t, 0, 6514, nil), `"port":6514`, `"port":70000`, 1))
	require.Equal(t, map[string]string{"port": "OUT_OF_RANGE"}, decodeError(t, wide, http.StatusUnprocessableEntity).Fields)

	first := c.call(t, admin, http.MethodPut, "/integrations/siem", siemBody(t, 0, 6514, nil))
	require.Equal(t, http.StatusOK, first.status, first.body)
	stale := c.call(t, admin, http.MethodPut, "/integrations/siem", siemBody(t, 0, 6515, nil))
	require.Equal(t, "INTEGRATION_VERSION_CONFLICT", decodeError(t, stale, http.StatusConflict).Code)

	for name, body := range map[string]string{
		"thiếu version": siemBody(t, 1, 6514, map[string]any{"version": nil}),
		"thiếu enabled": siemBody(t, 1, 6514, map[string]any{"enabled": nil}),
		"trường lạ":     siemBody(t, 1, 6514, map[string]any{"ca": "x"}),
		// API không có ô nào tắt kiểm chứng chỉ; lời xin như vậy bị từ chối cả thân.
		"tắt kiểm chứng chỉ": siemBody(t, 1, 6514, map[string]any{"insecure_skip_verify": true}),
		"port là chữ":        siemBody(t, 1, 6514, map[string]any{"port": "6514"}),
		"khoá không chữ":     siemBody(t, 1, 6514, map[string]any{"client_certificate": map[string]any{"key_pem": 7}}),
		"không phải JSON":    "{",
		"quá trần thân":      siemBody(t, 1, 6514, map[string]any{"ca_pem": strings.Repeat("a", 300<<10)}),
	} {
		out := c.call(t, admin, http.MethodPut, "/integrations/siem", body)
		require.Equal(t, "INVALID_REQUEST", decodeError(t, out, http.StatusBadRequest).Code, name)
	}
	for _, path := range []string{"/integrations/siem?x=1", "/integrations/siem/test?x=1"} {
		method := http.MethodGet
		if strings.Contains(path, "test") {
			method = http.MethodPost
		}
		require.Equal(t, http.StatusBadRequest, c.call(t, admin, method, path, "").status, path)
	}
	// Không lời nào ở trên đổi được cấu hình.
	require.EqualValues(t, 1, s.stored().GetVersion())
	require.EqualValues(t, 6514, s.stored().GetPort())
}

// TestOnlyAdministratorReachesSIEMRoutes: SOC Analyst và Read-only gọi thẳng API xem,
// ghi và gửi thử đều bị 403, Identity & Access ghi access_denied, và cấu hình không đổi
// (tiêu chí của phiếu 04, 06.22 mục 10).
func TestOnlyAdministratorReachesSIEMRoutes(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	c := startConsole(t, s.client)
	admin := c.login(t, "primary", "permanent-password")
	routes := []struct{ method, path, body string }{
		{http.MethodGet, "/integrations/siem", ""},
		{http.MethodPut, "/integrations/siem", siemBody(t, 0, 6514, nil)},
		{http.MethodPost, "/integrations/siem/test", ""},
	}
	for _, who := range []account{
		c.createUser(t, admin, "phan-tich", auth.RoleSOCAnalyst),
		c.createUser(t, admin, "chi-xem", auth.RoleReadOnly),
	} {
		for _, route := range routes {
			out := c.call(t, who, route.method, route.path, route.body)
			require.Equal(t, "FORBIDDEN", decodeError(t, out, http.StatusForbidden).Code, "%s %s", route.method, route.path)
		}
	}
	require.Zero(t, s.stored().GetVersion(), "không ai được ghi")
	require.Empty(t, s.audits(t), "Integration Service không nhận lời gọi nào")
	// Hai tài khoản × ba tuyến: mỗi lần từ chối có một bản ghi ở Identity & Access.
	require.Equal(t, 6, c.denied(t, "integrations.write"))
}

// TestSIEMRoutesNeedCSRFAndService: thiếu token CSRF thì lời ghi bị từ chối; Gateway
// chưa có client thì tuyến trả 503.
func TestSIEMRoutesNeedCSRFAndService(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	c := startConsole(t, l.client(t, mtls.APIGateway))
	admin := c.login(t, "primary", "permanent-password")
	forged := account{cookie: admin.cookie, csrf: ""}
	require.Equal(t, http.StatusForbidden, c.call(t, forged, http.MethodPut, "/integrations/siem", siemBody(t, 0, 6514, nil)).status)
	require.Equal(t, http.StatusForbidden, c.call(t, forged, http.MethodPost, "/integrations/siem/test", "").status)

	off := startConsole(t, nil)
	operator := off.login(t, "primary", "permanent-password")
	for _, route := range []struct{ method, path, body string }{
		{http.MethodGet, "/integrations/siem", ""},
		{http.MethodPut, "/integrations/siem", siemBody(t, 0, 6514, nil)},
		{http.MethodPost, "/integrations/siem/test", ""},
	} {
		out := off.call(t, operator, route.method, route.path, route.body)
		require.Equal(t, http.StatusServiceUnavailable, out.status, "%s %s: %s", route.method, route.path, out.body)
	}
}
