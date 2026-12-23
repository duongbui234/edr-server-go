// Kiểm việc tải tệp xuất qua HTTPS (06.19 mục 9.2): quyền, CSRF, kiểu nội dung,
// tên tệp và lời báo khi tệp quá cỡ.
package alertmanagement_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// exportBody là thân của POST /alerts/export.
func exportBody(t *testing.T, format string, alerts ...string) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{"alert_ids": alerts, "format": format})
	require.NoError(t, err)
	return string(body)
}

// TestConsoleExportsAlerts đi hết đường tải tệp từ HTTPS. SOC Analyst tải được cả
// hai khuôn với tên tệp do server đặt; Read-only, yêu cầu giả mạo, thân sai và cảnh
// báo ngoài phạm vi bị từ chối.
func TestConsoleExportsAlerts(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.scopeAlerts(t)
	c := l.startConsole(t)
	admin := c.login(t, "primary", "permanent-password")
	analyst := c.createUser(t, admin, "analyst", "soc_analyst")
	groupAnalyst := c.createUser(t, admin, "analyst-a", "soc_analyst", groupA)
	reader := c.createUser(t, admin, "reader", "read_only")
	post := func(who account, body string) reply {
		t.Helper()
		return c.call(t, who, http.MethodPost, "/alerts/export", body)
	}
	code := func(out reply) string {
		t.Helper()
		var body struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		require.NoError(t, json.Unmarshal([]byte(out.body), &body), out.body)
		return body.Code
	}
	one := exportBody(t, "cef", ids(1)...)

	// Ai không được xuất.
	require.Equal(t, http.StatusUnauthorized, post(account{}, one).status)
	forged := analyst
	forged.csrf = strings.Repeat("A", len(analyst.csrf)) // Phiên thật nhưng token CSRF sai, như trang khác gửi hộ.
	out := post(forged, one)
	require.Equal(t, http.StatusForbidden, out.status, out.body)
	out = post(reader, one)
	require.Equal(t, http.StatusForbidden, out.status, out.body)
	var denied int
	require.NoError(t, c.users.QueryRowContext(t.Context(), `SELECT count(*) FROM audit_events
		WHERE event_type = 'access_denied' AND action = 'alerts.export' AND actor_id = $1 AND outcome = 'failure'`, reader.id).Scan(&denied))
	require.Equal(t, 1, denied, "Read-only bị từ chối thì có dòng kiểm toán")

	// Yêu cầu sai khuôn.
	for name, body := range map[string]string{
		"rỗng":            ``,
		"trường lạ":       `{"alert_ids":["` + alertID(1).String() + `"],"format":"cef","actor":"primary"}`,
		"khuôn lạ":        exportBody(t, "csv", ids(1)...),
		"không cảnh báo":  exportBody(t, "cef"),
		"ID sai khuôn":    exportBody(t, "cef", "abc"),
		"trùng":           exportBody(t, "cef", ids(1, 1)...),
		"thân quá 32 KiB": one + strings.Repeat(" ", 32<<10),
		"hai đối tượng":   one + one,
	} {
		out = post(analyst, body)
		require.Equal(t, http.StatusBadRequest, out.status, "%s: %s", name, out.body)
		require.Equal(t, "INVALID_REQUEST", code(out), name)
	}

	out = post(groupAnalyst, exportBody(t, "cef", ids(1, 2)...))
	require.Equal(t, http.StatusNotFound, out.status, out.body)
	require.Equal(t, "ALERT_NOT_FOUND", code(out))

	out = post(analyst, exportBody(t, "cef", ids(2, 1)...))
	require.Equal(t, http.StatusOK, out.status, out.body)
	require.Equal(t, "text/plain; charset=utf-8", out.header.Get("Content-Type"))
	require.Equal(t, "no-store", out.header.Get("Cache-Control"))
	require.Regexp(t, `^attachment; filename="edr-canh-bao-\d{8}-\d{6}\.cef"$`, out.header.Get("Content-Disposition"))
	require.Equal(t, 2, strings.Count(out.body, "CEF:0|EDR Server|"))

	out = post(admin, exportBody(t, "stix", ids(1)...))
	require.Equal(t, http.StatusOK, out.status, out.body)
	require.Equal(t, "application/stix+json;version=2.1", out.header.Get("Content-Type"))
	require.Regexp(t, `^attachment; filename="edr-canh-bao-\d{8}-\d{6}\.stix\.json"$`, out.header.Get("Content-Disposition"))
	require.Contains(t, out.body, `"type":"bundle"`)

	// Tệp quá 8 MiB: nói rõ và đề nghị chọn ít hơn.
	var big []string
	for n := range 100 {
		big = append(big, alertID(100+n).String())
		l.apply(t, newMessage(t, 100+n, nil))
	}
	l.exec(t, `INSERT INTO alert_observable (alert_id, name, type_id, value)
		SELECT a.alert_id, 'user.name', 4, encode(a.alert_id, 'hex') || n || repeat(chr(1), 400)
		FROM alert AS a CROSS JOIN generate_series(1, 50) AS n`)
	out = post(analyst, exportBody(t, "stix", big...))
	require.Equal(t, http.StatusUnprocessableEntity, out.status, out.body[:min(len(out.body), 500)])
	require.Equal(t, "EXPORT_TOO_LARGE", code(out))
	require.Contains(t, out.body, "ít cảnh báo hơn")

	// Một tệp trên 4 MiB vẫn về được: Gateway nới trần nhận của riêng lời gọi này.
	out = post(analyst, exportBody(t, "stix", big[:35]...))
	require.Equal(t, http.StatusOK, out.status, out.body[:min(len(out.body), 500)])
	require.Greater(t, len(out.body), 4<<20)
}
