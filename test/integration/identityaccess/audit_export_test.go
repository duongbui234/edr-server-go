// Ca thử xuất kho gom ra CSV qua HTTPS thật (06.23 mục 8.7, 8.10): khuôn tệp,
// chặn công thức bảng tính, trần số dòng, quyền và ghi kiểm toán trước khi trả.
package identityaccess_test

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// utf8BOM đứng đầu tệp để Excel đọc đúng tiếng Việt.
const utf8BOM = "\ufeff"

// exportColumns là dòng tiêu đề của tệp, cùng tên trường với GET /audit.
var exportColumns = []string{
	"id", "occurred_at", "service", "event_type", "actor_type", "actor_id", "actor_username", "actor_ip",
	"agent_id", "action", "object_type", "object_id", "outcome", "reason_code", "operation_reason",
	"request_id", "details", "received_at",
}

// exportReply là phản hồi của một lượt xuất đã đọc hết thân.
type exportReply struct {
	status int
	header http.Header
}

// exportAudit gọi POST /api/v1/audit/export bằng phiên session với thân body.
// Trả mã, header và toàn bộ thân.
func (c adminTestConsole) exportAudit(t *testing.T, session adminTestSession, body string) (exportReply, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, c.http.URL+"/api/v1/audit/export", strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Origin", adminTestOrigin)
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(session.cookie)
	req.Header.Set("X-CSRF-Token", session.csrf)
	resp, err := c.http.Client().Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return exportReply{status: resp.StatusCode, header: resp.Header}, data
}

// csvRows đọc tệp xuất: đòi BOM và đúng dòng tiêu đề, trả mỗi dòng theo tên cột.
func csvRows(t *testing.T, data []byte) []map[string]string {
	t.Helper()
	text, found := strings.CutPrefix(string(data), utf8BOM)
	require.True(t, found, "tệp phải bắt đầu bằng BOM: %.80q", data)
	lines, err := csv.NewReader(strings.NewReader(text)).ReadAll()
	require.NoError(t, err)
	require.NotEmpty(t, lines)
	require.Equal(t, exportColumns, lines[0])
	rows := make([]map[string]string, 0, len(lines)-1)
	for _, line := range lines[1:] {
		row := map[string]string{}
		for i, column := range exportColumns {
			row[column] = line[i]
		}
		rows = append(rows, row)
	}
	return rows
}

// seedArchive chèn count dòng mang action vào kho gom, mỗi dòng có details dài
// cỡ detailBytes.
func (c adminTestConsole) seedArchive(t *testing.T, action string, count, detailBytes int) {
	t.Helper()
	_, err := c.owner.ExecContext(t.Context(), `
		INSERT INTO audit_archive (id, occurred_at, service, event_type, actor_type, actor_id, action, object_type,
			outcome, request_id, details)
		SELECT gen_random_uuid(), now(), 'agent-management', 'test', 'system', 'test', $1, 'audit', 'success',
			gen_random_uuid(), jsonb_build_object('blob', repeat('x', $3))
		FROM generate_series(1, $2::int)`, action, count, detailBytes)
	require.NoError(t, err)
}

// TestAuditExportWritesFilteredCSV: tệp mang đúng các dòng khớp bộ lọc; ô mở đầu
// bằng ký tự công thức có ' phía trước; lượt xuất được ghi kèm bộ lọc và số dòng.
func TestAuditExportWritesFilteredCSV(t *testing.T) {
	c := startAdminTestConsole(t)
	admin := c.login(t, "primary", "primary-password")
	_, err := c.owner.ExecContext(t.Context(), `
		INSERT INTO audit_archive (id, occurred_at, service, event_type, actor_type, actor_id, action, object_type,
			object_id, outcome, reason_code, operation_reason, request_id, details)
		VALUES (gen_random_uuid(), now(), 'agent-management', E'\tthẻ', 'operator', '+84', 'formula.case', E'\nxuống',
			'=HYPERLINK("http://x","bấm")', 'success', '-2', E'@SUM(1)\nghi chú, "trích"', gen_random_uuid(),
			'{"ghi_chú": "tiếng Việt"}')`)
	require.NoError(t, err)

	resp, data := c.exportAudit(t, admin, `{"action":"formula.case"}`)
	require.Equal(t, http.StatusOK, resp.status, "%s", data)
	require.Equal(t, "text/csv; charset=utf-8", resp.header.Get("Content-Type"))
	require.Equal(t, "no-store", resp.header.Get("Cache-Control"))
	require.Equal(t, "nosniff", resp.header.Get("X-Content-Type-Options"))
	require.Regexp(t, regexp.MustCompile(`^attachment; filename="edr-audit-\d{8}-\d{6}\.csv"$`), resp.header.Get("Content-Disposition"))
	require.True(t, bytes.Contains(data, []byte("\r\n")), "RFC 4180 kết thúc dòng bằng CRLF")
	rows := csvRows(t, data)
	require.Len(t, rows, 1)
	row := rows[0]
	require.Equal(t, `'=HYPERLINK("http://x","bấm")`, row["object_id"])
	require.Equal(t, "'+84", row["actor_id"])
	require.Equal(t, "'-2", row["reason_code"])
	require.Equal(t, "'@SUM(1)\nghi chú, \"trích\"", row["operation_reason"])
	require.Equal(t, "'\tthẻ", row["event_type"])
	require.Equal(t, "'\nxuống", row["object_type"])
	require.Equal(t, "formula.case", row["action"], "ô thường giữ nguyên")
	require.Empty(t, row["actor_ip"], "cột NULL là ô rỗng")
	require.JSONEq(t, `{"ghi_chú": "tiếng Việt"}`, row["details"])

	// Cùng bộ lọc trên trang và trong tệp ra cùng các dòng.
	identity := c.searchAudit(t, admin, url.Values{"service": {"identity-access"}, "outcome": {"success"}, "actor": {"primary"}})
	_, data = c.exportAudit(t, admin, `{"service":"identity-access","outcome":"success","actor":"primary"}`)
	ids := []string{}
	for _, exported := range csvRows(t, data) {
		require.Equal(t, "primary", exported["actor_username"])
		ids = append(ids, exported["id"])
	}
	for _, item := range identity.Items {
		require.Contains(t, ids, item.ID)
	}

	exports := c.searchAudit(t, admin, url.Values{"action": {"audit.export"}})
	require.Len(t, exports.Items, 2)
	// Hai lượt có thể cùng một giây, nên tìm theo bộ lọc chứ không theo thứ tự.
	rowsByAction := map[string]int{}
	for _, item := range exports.Items {
		require.Equal(t, "audit", item.ObjectType)
		require.Equal(t, "success", item.Outcome)
		var evidence struct {
			Action string `json:"action"`
			Rows   int    `json:"rows"`
		}
		require.NoError(t, json.Unmarshal(item.Details, &evidence))
		rowsByAction[evidence.Action] = evidence.Rows
	}
	require.Equal(t, 1, rowsByAction["formula.case"])
	require.Equal(t, len(ids), rowsByAction[""])
}

// TestAuditExportChecksCallerAndRecordsFirst: chỉ Administrator có CSRF được
// xuất; thân sai bị từ chối; không ghi được kiểm toán thì không có tệp.
func TestAuditExportChecksCallerAndRecordsFirst(t *testing.T) {
	c := startAdminTestConsole(t)
	admin := c.login(t, "primary", "primary-password")

	noToken := admin
	noToken.csrf = ""
	c.expect(t, noToken, http.MethodPost, "/audit/export", `{}`, http.StatusForbidden, "CSRF_INVALID")
	for _, body := range []string{``, `[]`, `{"limit":5}`, `{"outcome":"maybe"}`, `{"from":"hôm qua"}`,
		`{"from":"2026-12-24T03:00:00Z","to":"2026-12-24T02:00:00Z"}`, `{"action":"Users Create"}`} {
		c.expect(t, admin, http.MethodPost, "/audit/export", body, http.StatusBadRequest, "INVALID_REQUEST")
	}
	c.expect(t, admin, http.MethodPost, "/audit/export?actor=primary", `{}`, http.StatusBadRequest, "INVALID_REQUEST")

	for _, role := range []string{"soc_analyst", "read_only"} {
		user := c.createActiveUser(t, admin, "u_"+role, role)
		c.expect(t, user, http.MethodPost, "/audit/export", `{}`, http.StatusForbidden, "FORBIDDEN")
	}
	refused := c.searchAudit(t, admin, url.Values{"action": {"audit.export"}, "outcome": {"failure"}})
	reasons := map[string]int{}
	for _, item := range refused.Items {
		reasons[*item.ReasonCode]++
	}
	require.Equal(t, map[string]int{"csrf_invalid": 1, "forbidden": 2}, reasons, "mỗi lần bị từ chối có một bản ghi")

	repair := c.breakAudit(t)
	resp, data := c.exportAudit(t, admin, `{}`)
	require.Equal(t, http.StatusServiceUnavailable, resp.status)
	require.NotContains(t, string(data), "occurred_at")
	require.Empty(t, resp.header.Get("Content-Disposition"))
	repair()
}

// TestAuditExportRefusesTooMuch: quá 10.000 dòng, hoặc bằng chứng quá lớn, thì
// trả 422 và không tệp cắt bớt nào; đúng 10.000 dòng thì ra đủ.
func TestAuditExportRefusesTooMuch(t *testing.T) {
	c := startAdminTestConsole(t)
	admin := c.login(t, "primary", "primary-password")
	c.seedArchive(t, "bulk.row", 10_001, 1)

	c.expect(t, admin, http.MethodPost, "/audit/export", `{"action":"bulk.row"}`, http.StatusUnprocessableEntity, "EXPORT_TOO_LARGE")
	refused := c.searchAudit(t, admin, url.Values{"action": {"audit.export"}})
	require.Len(t, refused.Items, 1)
	require.Equal(t, "failure", refused.Items[0].Outcome)
	require.Equal(t, "export_too_large", *refused.Items[0].ReasonCode)

	_, err := c.owner.ExecContext(t.Context(),
		`DELETE FROM audit_archive WHERE id = (SELECT id FROM audit_archive WHERE action = 'bulk.row' LIMIT 1)`)
	require.NoError(t, err)
	resp, data := c.exportAudit(t, admin, `{"action":"bulk.row"}`)
	require.Equal(t, http.StatusOK, resp.status, "%.200s", data)
	rows := csvRows(t, data)
	require.Len(t, rows, 10_000)
	seen := map[string]bool{}
	for _, row := range rows {
		seen[row["id"]] = true
	}
	require.Len(t, seen, 10_000, "không dòng nào lặp giữa các lô")

	// 70 dòng, mỗi dòng 1 MiB bằng chứng: dưới trần dòng nhưng quá trần cỡ.
	c.seedArchive(t, "bulk.big", 70, 1<<20)
	c.expect(t, admin, http.MethodPost, "/audit/export", `{"action":"bulk.big"}`, http.StatusUnprocessableEntity, "EXPORT_TOO_LARGE")
}
