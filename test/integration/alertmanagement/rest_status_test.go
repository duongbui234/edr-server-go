// Kiểm tuyến đổi trạng thái và đếm cảnh báo qua HTTPS thật (06.19 mục 9.2).
package alertmanagement_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// statusBody dựng thân yêu cầu đổi trạng thái; seq là số thứ tự trạng thái đang
// thấy của mọi cảnh báo trong ids.
func statusBody(status, reason string, seq int64, ids ...string) string {
	var alerts []string
	for _, id := range ids {
		alerts = append(alerts, fmt.Sprintf(`{"alert_id":%q,"status_seq":%d}`, id, seq))
	}
	quoted, _ := json.Marshal(reason) // Mã hoá một chuỗi không lỗi.
	return fmt.Sprintf(`{"alerts":[%s],"status":%q,"reason":%s}`, strings.Join(alerts, ","), status, quoted)
}

// TestConsoleChangesAlertStatus đi hết đường ghi từ HTTPS: Check với quyền và CSRF,
// phạm vi, giao dịch, rồi đọc lại lịch sử. Người đổi ghi bằng tên đăng nhập do
// Identity & Access trả, không lấy gì từ trình duyệt.
func TestConsoleChangesAlertStatus(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	var ids []string
	for n := range 100 {
		l.apply(t, newMessage(t, n, nil))
		ids = append(ids, alertID(n).String())
	}
	c := l.startConsole(t)
	admin := c.login(t, "primary", "permanent-password")
	analyst := c.createUser(t, admin, "analyst", "soc_analyst")
	reader := c.createUser(t, admin, "reader", "read_only")
	post := func(who account, body string) reply {
		t.Helper()
		return c.call(t, who, http.MethodPost, "/alerts/status", body)
	}
	code := func(out reply) string {
		t.Helper()
		var body struct {
			Code string `json:"code"`
		}
		require.NoError(t, json.Unmarshal([]byte(out.body), &body), out.body)
		return body.Code
	}
	untouched := func() {
		t.Helper()
		require.Zero(t, l.number(t, "SELECT count(*) FROM alert WHERE status <> 'new'"))
	}
	one := statusBody("in_progress", "", 1, ids[1])

	// Ai không được ghi.
	require.Equal(t, http.StatusUnauthorized, post(account{}, one).status)
	forged := analyst
	forged.csrf = strings.Repeat("A", len(analyst.csrf)) // Phiên thật nhưng token CSRF sai, như trang khác gửi hộ.
	out := post(forged, one)
	require.Equal(t, http.StatusForbidden, out.status, out.body)
	out = post(reader, one)
	require.Equal(t, http.StatusForbidden, out.status, out.body)
	untouched()
	var denied int
	require.NoError(t, c.users.QueryRowContext(t.Context(), `SELECT count(*) FROM audit_events
		WHERE event_type = 'access_denied' AND action = 'alerts.write' AND actor_id = $1 AND outcome = 'failure'`, reader.id).Scan(&denied))
	require.Equal(t, 1, denied, "Read-only bị từ chối thì có dòng kiểm toán")

	// Yêu cầu sai khuôn.
	for name, body := range map[string]string{
		"rỗng":            ``,
		"trường lạ":       `{"alerts":[{"alert_id":"` + ids[1] + `","status_seq":1}],"status":"resolved","actor":"primary"}`,
		"trạng thái lạ":   statusBody("closed", "", 1, ids[1]),
		"về Mới":          statusBody("new", "", 1, ids[1]),
		"không cảnh báo":  statusBody("resolved", "", 1),
		"ID sai khuôn":    statusBody("resolved", "", 1, "abc"),
		"lý do hai dòng":  statusBody("resolved", "một\nhai", 1, ids[1]),
		"thân quá 32 KiB": statusBody("resolved", "", 1, ids[1]) + strings.Repeat(" ", 32<<10),
		"hai đối tượng":   one + one,
		"101 cảnh báo":    statusBody("resolved", "", 1, append([]string{alertID(100).String()}, ids...)...),
	} {
		out = post(analyst, body)
		require.Equal(t, http.StatusBadRequest, out.status, "%s: %s", name, out.body)
		require.Equal(t, "INVALID_REQUEST", code(out), name)
	}
	out = post(analyst, statusBody("false_positive", " \t ", 1, ids[1]))
	require.Equal(t, http.StatusBadRequest, out.status, out.body)
	require.Equal(t, "ALERT_REASON_REQUIRED", code(out))
	untouched()

	// SOC Analyst đổi được, và lịch sử ghi tên đăng nhập.
	out = post(analyst, one)
	require.Equal(t, http.StatusOK, out.status, out.body)
	var changed struct {
		Alerts []struct {
			ID     string `json:"alert_id"`
			Status string `json:"status"`
			Seq    int64  `json:"status_seq"`
		} `json:"alerts"`
	}
	require.NoError(t, json.Unmarshal([]byte(out.body), &changed))
	require.Len(t, changed.Alerts, 1)
	require.Equal(t, "in_progress", changed.Alerts[0].Status)
	require.EqualValues(t, 2, changed.Alerts[0].Seq)

	detail := c.call(t, reader, http.MethodGet, "/alerts/"+ids[1], "")
	require.Equal(t, http.StatusOK, detail.status, detail.body)
	var record struct {
		History []struct {
			From      string `json:"from"`
			To        string `json:"to"`
			Reason    string `json:"reason"`
			ChangedBy string `json:"changed_by"`
			ChangedAt string `json:"changed_at"`
		} `json:"history"`
	}
	require.NoError(t, json.Unmarshal([]byte(detail.body), &record))
	require.Len(t, record.History, 1)
	require.Equal(t, "new", record.History[0].From)
	require.Equal(t, "in_progress", record.History[0].To)
	require.Equal(t, "analyst", record.History[0].ChangedBy)
	at, err := time.Parse(time.RFC3339Nano, record.History[0].ChangedAt)
	require.NoError(t, err)
	require.WithinDuration(t, time.Now(), at, time.Minute)

	// Người thứ hai còn đang nhìn bản cũ.
	out = post(admin, one)
	require.Equal(t, http.StatusConflict, out.status, out.body)
	var conflict struct {
		Code   string            `json:"code"`
		Fields map[string]string `json:"fields"`
	}
	require.NoError(t, json.Unmarshal([]byte(out.body), &conflict))
	require.Equal(t, "ALERTS_NOT_UPDATED", conflict.Code)
	require.Equal(t, map[string]string{ids[1]: "ALERT_CHANGED"}, conflict.Fields)

	// Đếm và lọc cảnh báo đã xử lý còn tiếp diễn.
	summary := func() (uint64, string) {
		t.Helper()
		out := c.call(t, reader, http.MethodGet, "/alerts/summary", "")
		require.Equal(t, http.StatusOK, out.status, out.body)
		var body struct {
			StillActive uint64 `json:"still_active"`
		}
		require.NoError(t, json.Unmarshal([]byte(out.body), &body))
		return body.StillActive, out.body
	}
	active, body := summary()
	require.Zero(t, active)
	require.Contains(t, body, `"still_active":0`, "số 0 vẫn phải có mặt")
	require.Contains(t, body, `{"status":"new","severity_id":3,"count":99}`)
	out = post(analyst, statusBody("resolved", "", 1, ids[2], ids[3]))
	require.Equal(t, http.StatusOK, out.status, out.body)
	l.apply(t, newMessage(t, 2, nil))
	active, _ = summary()
	require.EqualValues(t, 1, active)
	listed, _ := c.list(t, reader, "?still_active=true")
	require.Equal(t, []string{ids[2]}, listed)
	for _, query := range []string{"/alerts/summary?status=new", "/alerts?still_active=false", "/alerts?still_active=1"} {
		out = c.call(t, reader, http.MethodGet, query, "")
		require.Equal(t, http.StatusBadRequest, out.status, "%s: %s", query, out.body)
	}

	// Đủ 100 cảnh báo với lý do dài nhất, viết toàn bằng \u như một client JSON khác.
	// Mở lại hai cảnh báo đã xử lý trước: Đã xử lý không đi thẳng sang Cảnh báo sai.
	out = post(admin, statusBody("in_progress", "", 2, ids[2], ids[3]))
	require.Equal(t, http.StatusOK, out.status, out.body)
	var refs []string
	for n, id := range ids {
		seq := 1
		switch n {
		case 1:
			seq = 2
		case 2, 3:
			seq = 3
		}
		refs = append(refs, fmt.Sprintf(`{"alert_id":%q,"status_seq":%d}`, id, seq))
	}
	longest := `{"alerts":[` + strings.Join(refs, ",") + `],"status":"false_positive","reason":"` + strings.Repeat(`\u1ea1`, 500) + `"}`
	require.Greater(t, len(longest), 8<<10, "vượt mức 8 KiB chung của API Gateway")
	out = post(analyst, longest)
	require.Equal(t, http.StatusOK, out.status, out.body)
	require.NoError(t, json.Unmarshal([]byte(out.body), &changed))
	require.Len(t, changed.Alerts, 100)
}

// TestConsoleShowsAccountName kiểm JSON của cảnh báo khoá tài khoản mang tên đăng
// nhập cạnh ID tài khoản.
func TestConsoleShowsAccountName(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	id, user := uuid.New(), uuid.New()
	m, err := alertcontract.Decode(&kgo.Record{Topic: alertcontract.Topic, Key: []byte(id.String()), Value: fmt.Appendf(nil,
		`{"occurrence_id":%q,"user_id":%q,"username":"an.ke-toan","kind":"account_temporarily_locked","occurred_at":%q}`,
		id, user, baseDay.Format(time.RFC3339Nano))})
	require.NoError(t, err)
	l.apply(t, m)
	c := l.startConsole(t)
	admin := c.login(t, "primary", "permanent-password")

	for _, path := range []string{"/alerts", "/alerts/" + m.AlertID.String()} {
		out := c.call(t, admin, http.MethodGet, path, "")
		require.Equal(t, http.StatusOK, out.status, out.body)
		require.Contains(t, out.body, `"account_name":"an.ke-toan"`)
		require.Contains(t, out.body, `"entity_value":"`+user.String()+`"`)
	}
}
