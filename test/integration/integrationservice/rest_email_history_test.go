package integrationservice_test

// Lịch sử gửi email qua đường thật: HTTPS → Check ở Identity & Access → mTLS tới Integration
// Service → PostgreSQL (06.22 mục 25.3).

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/apigateway"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
)

// restHistoryPage là thân POST /api/v1/email-history/search, theo đúng tên trường mà trang Lịch
// sử email của Console đọc.
type restHistoryPage struct {
	Entries []struct {
		EntryID     int64   `json:"entry_id"`
		CreatedAt   string  `json:"created_at"`
		RuleID      string  `json:"rule_id"`
		RuleName    string  `json:"rule_name"`
		Recipient   string  `json:"recipient"`
		AlertCount  int     `json:"alert_count"`
		Result      string  `json:"result"`
		Notice      bool    `json:"notice"`
		ErrorCode   string  `json:"error_code"`
		FinishedAt  *string `json:"finished_at"`
		TopSeverity int     `json:"top_severity"`
	} `json:"entries"`
	NextPageToken    string `json:"next_page_token"`
	WaitingTruncated bool   `json:"waiting_truncated"`
}

// Administrator toàn bộ nhóm tìm, lật trang, mở một dòng và xem tình trạng theo quy tắc; địa
// chỉ người nhận đi trong thân, không trong URL.
func TestEmailHistoryRoutes(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	c := startConsole(t, e.overview, apigateway.WithEmailAdmin(e.email))
	admin := c.login(t, "primary", "permanent-password")

	search := func(body string) restHistoryPage {
		t.Helper()
		out := c.call(t, admin, http.MethodPost, "/email-history/search", body)
		require.Equal(t, http.StatusOK, out.status, out.body)
		var page restHistoryPage
		require.NoError(t, json.Unmarshal([]byte(out.body), &page), out.body)
		return page
	}
	empty := c.call(t, admin, http.MethodPost, "/email-history/search", `{}`)
	require.Equal(t, http.StatusOK, empty.status, empty.body)
	require.JSONEq(t, `{"entries":[],"next_page_token":"","waiting_truncated":false}`, empty.body)
	require.JSONEq(t, `{"rules":[]}`, c.call(t, admin, http.MethodGet, "/email-history/rule-health", "").body)

	rule := testRule("Kho", "a@example.test", "b@example.test")
	match := e.testMatch(rule, 5, "gấp")
	e.send(t, rule, match)
	e.waitMails(t, 2)
	eventually(t, func() bool { return e.pending(t) == 0 && e.inFlight(t) == 0 }, "hai thư đã đi")

	first := search(`{"page_size":1}`)
	require.Len(t, first.Entries, 1)
	require.NotEmpty(t, first.NextPageToken)
	second := search(fmt.Sprintf(`{"page_size":1,"page_token":%q}`, first.NextPageToken))
	require.Len(t, second.Entries, 1)
	require.Empty(t, second.NextPageToken)
	require.ElementsMatch(t, []string{"a@example.test", "b@example.test"},
		[]string{first.Entries[0].Recipient, second.Entries[0].Recipient})

	only := search(`{"recipient":"b@example.test","rule_id":"` + rule.GetRuleId() + `","result":"sent"}`)
	require.Len(t, only.Entries, 1)
	entry := only.Entries[0]
	require.Equal(t, "b@example.test", entry.Recipient)
	require.Equal(t, "Kho", entry.RuleName)
	require.Equal(t, rule.GetRuleId(), entry.RuleID)
	require.Equal(t, "sent", entry.Result)
	require.Equal(t, 1, entry.AlertCount)
	require.Equal(t, 5, entry.TopSeverity)
	require.NotNil(t, entry.FinishedAt)
	require.NotEmpty(t, entry.CreatedAt)
	require.Empty(t, search(`{"result":"failed"}`).Entries)

	item := c.call(t, admin, http.MethodGet, fmt.Sprintf("/email-history/%d", entry.EntryID), "")
	require.Equal(t, http.StatusOK, item.status, item.body)
	var detail struct {
		Entry struct {
			Recipient string `json:"recipient"`
		} `json:"entry"`
		Alerts []struct {
			AlertID       string   `json:"alert_id"`
			DetectionName string   `json:"detection_name"`
			Hostnames     []string `json:"hostnames"`
			MatchedAt     string   `json:"matched_at"`
		} `json:"alerts"`
		NextPageToken string `json:"next_page_token"`
	}
	require.NoError(t, json.Unmarshal([]byte(item.body), &detail), item.body)
	require.Equal(t, "b@example.test", detail.Entry.Recipient)
	require.Len(t, detail.Alerts, 1)
	require.Equal(t, hex.EncodeToString(match.GetAlertId()), detail.Alerts[0].AlertID)
	require.Equal(t, "gấp", detail.Alerts[0].DetectionName)
	require.Equal(t, []string{"KT-05", "KT-11"}, detail.Alerts[0].Hostnames)
	require.NotEmpty(t, detail.Alerts[0].MatchedAt)
	require.Contains(t, item.body, `"smtp_code":`)

	health := c.call(t, admin, http.MethodGet, "/email-history/rule-health", "")
	require.Equal(t, http.StatusOK, health.status, health.body)
	require.Contains(t, health.body, `"rule_id":"`+rule.GetRuleId()+`","waiting":0,"failed_24h":0,"rejected_recipients_24h":0,"last_sent_at":"`)

	// Lời hỏi sai.
	for name, want := range map[string]struct {
		body   string
		status int
		field  string
	}{
		"kết quả lạ":    {`{"result":"xong"}`, http.StatusUnprocessableEntity, "result"},
		"địa chỉ sai":   {`{"recipient":"truc"}`, http.StatusUnprocessableEntity, "recipient"},
		"mã trang sai":  {`{"page_token":"rác"}`, http.StatusUnprocessableEntity, "page_token"},
		"trường lạ":     {`{"nguoi_nhan":"a@example.test"}`, http.StatusBadRequest, ""},
		"không có thân": {``, http.StatusBadRequest, ""},
	} {
		out := c.call(t, admin, http.MethodPost, "/email-history/search", want.body)
		require.Equal(t, want.status, out.status, "%s: %s", name, out.body)
		require.Contains(t, out.body, want.field, name)
	}
	for path, status := range map[string]int{
		"/email-history/abc":    http.StatusBadRequest,
		"/email-history/0":      http.StatusBadRequest,
		"/email-history/999999": http.StatusNotFound,
		fmt.Sprintf("/email-history/%d?x=1", entry.EntryID):          http.StatusBadRequest,
		fmt.Sprintf("/email-history/%d?page_token=x", entry.EntryID): http.StatusUnprocessableEntity,
		"/email-history/rule-health?x=1":                             http.StatusBadRequest,
	} {
		out := c.call(t, admin, http.MethodGet, path, "")
		require.Equal(t, status, out.status, "%s: %s", path, out.body)
	}
}

// SOC Analyst, Read-only và Administrator bị giới hạn nhóm gọi thẳng API thì nhận 403 và có
// bản ghi kiểm toán: hai vai trò đầu ở Identity & Access, phạm vi nhóm ở Integration Service.
// POST thiếu CSRF cũng bị chặn, và chưa gắn client thì 503.
func TestEmailHistoryRoutesRefuseAndAudit(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{stopped: true})
	c := startConsole(t, e.overview, apigateway.WithEmailAdmin(e.email))
	admin := c.login(t, "primary", "permanent-password")
	analyst := c.createUser(t, admin, "phan-tich", auth.RoleSOCAnalyst)
	reader := c.createUser(t, admin, "chi-xem", auth.RoleReadOnly)
	limited := c.createUser(t, admin, "gioi-han", auth.RoleAdministrator)
	_, err := c.iam.ExecContext(t.Context(), `INSERT INTO iam_user_group_scope (user_id, group_id)
		SELECT id, $1 FROM iam_users WHERE username = 'gioi-han'`, uuid.New())
	require.NoError(t, err)
	before := len(e.audits(t))

	routes := []struct{ method, path, body string }{
		{http.MethodPost, "/email-history/search", `{"recipient":"truc@example.test"}`},
		{http.MethodGet, "/email-history/1", ""},
		{http.MethodGet, "/email-history/rule-health", ""},
	}
	for _, who := range []account{analyst, reader, limited} {
		for _, route := range routes {
			out := c.call(t, who, route.method, route.path, route.body)
			require.Equal(t, "FORBIDDEN", decodeError(t, out, http.StatusForbidden).Code, "%s %s", route.method, route.path)
		}
	}
	require.Equal(t, 6, c.denied(t, contract.EmailRulesWrite))
	written := e.audits(t)[before:]
	require.Len(t, written, 3, "chỉ lời của người bị giới hạn nhóm tới được dịch vụ")
	require.ElementsMatch(t, []string{contract.ActionEmailHistorySearch, contract.ActionEmailHistoryGet, contract.ActionEmailRuleHealth},
		[]string{written[0].Action, written[1].Action, written[2].Action})
	for _, row := range written {
		require.Equal(t, "failure", row.Outcome)
		require.Equal(t, "forbidden", row.Reason)
	}

	forged := account{cookie: admin.cookie, csrf: "gia-mao"}
	require.Equal(t, http.StatusForbidden, c.call(t, forged, http.MethodPost, "/email-history/search", `{}`).status)
	require.Equal(t, http.StatusUnauthorized, c.call(t, account{}, http.MethodPost, "/email-history/search", `{}`).status)

	without := startConsole(t, e.overview)
	out := without.call(t, without.login(t, "primary", "permanent-password"), http.MethodPost, "/email-history/search", `{}`)
	require.Equal(t, http.StatusServiceUnavailable, out.status, out.body)
}
