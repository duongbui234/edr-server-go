package detectionengine_test

// Kiểm phần ghi của trang Luật (06.16 mục 3.2, 10) qua đúng cổng gRPC mà API Gateway
// gọi, trên PostgreSQL thật. Bảng kiểm toán không có RPC đọc, nên test đọc thẳng.

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/pipe"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// analyst là một SOC Analyst đã qua Check, người được viết luật.
func analyst() *am.AdminActor {
	return &am.AdminActor{UserId: uuid.NewString(), Role: "soc_analyst", Ip: "192.0.2.7", AllGroups: true}
}

// filterRule là nội dung một luật lọc hợp lệ, có đủ mọi trường. Mỗi ca đổi đúng phần
// mà nó kiểm.
func filterRule() *dev1.RuleContent {
	return &dev1.RuleContent{
		Name:            "Tải tệp bằng certutil",                                 // Tên hiện ở danh sách và trong cảnh báo.
		Description:     "Xem dòng lệnh và tiến trình cha.",                      // Giải thích cho người xử lý.
		Query:           `class_uid=1007 process.cmd_line="*certutil*urlcache*"`, // Luật lọc: không có stats.
		EverySeconds:    1,                                                       // Tức thời.
		GroupSeconds:    86400,                                                   // Cửa sổ gộp 1 ngày.
		CooldownSeconds: 300,                                                     // Giãn 5 phút giữa hai lần báo.
		SeverityId:      4,                                                       // Cao.
		RiskScore:       70,                                                      // Điểm rủi ro.
		Attack:          []string{"T1105", "T1059.001"},                          // Một kỹ thuật và một kỹ thuật con.
	}
}

// auditTrail trả các dòng kiểm toán của database test theo thứ tự ghi, mỗi dòng
// "hành động kết-quả mã-lý-do".
func (l *lab) auditTrail(t *testing.T) []string {
	t.Helper()
	rows, err := l.admin.QueryContext(t.Context(), `SELECT action || ' ' || outcome || coalesce(' ' || reason_code, '') FROM audit_events ORDER BY ctid`)
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	var trail []string
	for rows.Next() {
		var line string
		require.NoError(t, rows.Scan(&line))
		trail = append(trail, line)
	}
	require.NoError(t, rows.Err())
	return trail
}

// TestCreateRuleStoresADraft: luật mới của SOC vào chế độ Nháp với phiên bản 1, chưa
// quét gì, và việc tạo nằm trong kiểm toán cùng tên người làm.
func TestCreateRuleStoresADraft(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	who := analyst()

	resp, err := api.client.CreateRule(t.Context(), &dev1.CreateRuleRequest{Actor: who, Content: filterRule()})
	require.NoError(t, err)

	got := resp.GetRule()
	require.Equal(t, "soc", got.GetSource())
	require.Equal(t, dev1.RuleMode_RULE_MODE_DRAFT, got.GetMode())
	require.Equal(t, uint32(1), got.GetVersion())
	require.Equal(t, int64(1), got.GetChangeSeq())
	require.Nil(t, got.GetHealth(), "luật Nháp không chạy")
	require.Equal(t, filterRule().GetQuery(), got.GetContent().GetQuery())

	stored, err := api.client.GetRule(t.Context(), &dev1.GetRuleRequest{Actor: who, RuleId: got.GetRuleId()})
	require.NoError(t, err)
	content := stored.GetRule().GetContent()
	require.Equal(t, "Tải tệp bằng certutil", content.GetName())
	require.Equal(t, "Xem dòng lệnh và tiến trình cha.", content.GetDescription())
	require.Equal(t, uint32(86400), content.GetGroupSeconds())
	require.Equal(t, uint32(300), content.GetCooldownSeconds())
	require.Equal(t, uint32(4), content.GetSeverityId())
	require.Equal(t, uint32(70), content.GetRiskScore())
	require.Equal(t, []string{"T1105", "T1059.001"}, content.GetAttack())
	require.Equal(t, who.GetUserId(), stored.GetVersions()[0].GetCreatedBy())
	require.Zero(t, l.number(t, `SELECT count(*) FROM scan_task`), "Nháp chưa có việc quét")

	require.Equal(t, []string{"rule.create success"}, l.auditTrail(t))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE event_type = 'rule_change' AND actor_type = 'user'
		AND actor_id = $1 AND actor_ip = '192.0.2.7' AND object_type = 'rule' AND object_id = $2
		AND details = '{"version_after": 1, "mode_after": "draft"}'`, who.GetUserId(), got.GetRuleId()))
}

// countingRule là một luật đếm hợp lệ: một tài khoản đăng nhập sai quá 10 lần trong 10 phút.
func countingRule() *dev1.RuleContent {
	return &dev1.RuleContent{
		Name:          "Dò mật khẩu một tài khoản",
		Query:         `class_uid=3002 status_id=2 | stats count by user.name | where count > 10`,
		EverySeconds:  60,    // Luật đếm không chạy tức thời.
		WindowSeconds: 600,   // Cửa sổ đếm 10 phút.
		GroupSeconds:  86400, // Cửa sổ gộp 1 ngày.
		SeverityId:    3,     // Luật đếm phải tự khai mức độ.
		RiskScore:     50,
	}
}

// Luật đếm được lưu với đúng một trường thực thể là trường sau by, và gộp theo thực
// thể, nên câu lưu xong là câu mà engine dịch được.
func TestCreateCountingRuleGroupsByTheCountedField(t *testing.T) {
	t.Parallel()
	api := serveRules(t, newLab(t, limits))

	for name, fields := range map[string][]string{"không gửi trường thực thể": nil, "gửi đúng trường đếm": {"user.name"}} {
		content := countingRule()
		content.EntityFields = fields
		resp, err := api.client.CreateRule(t.Context(), &dev1.CreateRuleRequest{Actor: analyst(), Content: content})
		require.NoError(t, err, name)
		got := resp.GetRule().GetContent()
		require.Equal(t, []string{"user.name"}, got.GetEntityFields(), name)
		require.False(t, got.GetAlertPerEvent(), "%s: gộp theo thực thể", name)
		require.Equal(t, uint32(600), got.GetWindowSeconds(), name)

		query, err := pipe.Parse(got.GetQuery())
		require.NoError(t, err, name)
		_, err = pipe.Compile(query, got.GetEntityFields(), time.Duration(got.GetWindowSeconds())*time.Second)
		require.NoError(t, err, "%s: engine phải dịch được luật đã lưu", name)
	}
}

// refusal đọc lỗi từ chối của CreateRule hay AddRuleVersion: reason, các trường sai
// dạng "trường mã", và các chỗ sai của truy vấn.
func refusal(t *testing.T, err error) (reason string, fields []string, problems []*dev1.QueryProblem) {
	t.Helper()
	require.Equal(t, codes.InvalidArgument, status.Code(err), "%v", err)
	for _, detail := range status.Convert(err).Details() {
		switch d := detail.(type) {
		case *errdetails.BadRequest:
			for _, v := range d.GetFieldViolations() {
				fields = append(fields, v.GetField()+" "+v.GetReason())
			}
		case *dev1.QueryProblem:
			problems = append(problems, d)
		}
	}
	return rpcerr.Reason(err), fields, problems
}

// Trường ngoài miền bị từ chối, không lưu gì, và lần từ chối có trong kiểm toán. Hai
// đầu của mỗi khoảng vẫn được nhận.
func TestCreateRuleChecksEveryField(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	create := func(content *dev1.RuleContent) error {
		_, err := api.client.CreateRule(t.Context(), &dev1.CreateRuleRequest{Actor: analyst(), Content: content})
		return err
	}
	long := strings.Repeat("ạ", 200) // 200 ký tự nhưng 600 byte: trần tính theo ký tự.

	for name, edit := range map[string]func(*dev1.RuleContent){
		"cửa sổ gộp 1 giờ":         func(c *dev1.RuleContent) { c.GroupSeconds = 3600 },
		"cửa sổ gộp 7 ngày":        func(c *dev1.RuleContent) { c.GroupSeconds = 604800 },
		"không chờ giữa hai lần":   func(c *dev1.RuleContent) { c.CooldownSeconds = 0 },
		"chờ 24 giờ":               func(c *dev1.RuleContent) { c.CooldownSeconds = 86400 },
		"tên 200 ký tự có dấu":     func(c *dev1.RuleContent) { c.Name = long },
		"mức độ lấy từ sự kiện":    func(c *dev1.RuleContent) { c.SeverityId = 0 },
		"mỗi sự kiện một cảnh báo": func(c *dev1.RuleContent) { c.AlertPerEvent = true },
		"mô tả nhiều dòng":         func(c *dev1.RuleContent) { c.Description = "Dòng một.\nDòng hai." },
	} {
		content := filterRule()
		edit(content)
		require.NoError(t, create(content), name)
	}
	stored := l.number(t, `SELECT count(*) FROM rule`)

	refused := []struct {
		name  string
		base  func() *dev1.RuleContent
		edit  func(*dev1.RuleContent)
		field string
	}{
		{"cửa sổ gộp dưới 1 giờ", filterRule, func(c *dev1.RuleContent) { c.GroupSeconds = 3599 }, "group_seconds OUT_OF_RANGE"},
		{"cửa sổ gộp trên 7 ngày", filterRule, func(c *dev1.RuleContent) { c.GroupSeconds = 604801 }, "group_seconds OUT_OF_RANGE"},
		{"chờ trên 24 giờ", filterRule, func(c *dev1.RuleContent) { c.CooldownSeconds = 86401 }, "cooldown_seconds OUT_OF_RANGE"},
		{"thiếu tên", filterRule, func(c *dev1.RuleContent) { c.Name = "  " }, "name REQUIRED"},
		{"tên quá dài", filterRule, func(c *dev1.RuleContent) { c.Name = long + "a" }, "name TOO_LONG"},
		{"tên hai dòng", filterRule, func(c *dev1.RuleContent) { c.Name = "a\nb" }, "name INVALID"},
		{"mô tả quá dài", filterRule, func(c *dev1.RuleContent) { c.Description = strings.Repeat("ạ", 2001) }, "description TOO_LONG"},
		{"mô tả có NUL", filterRule, func(c *dev1.RuleContent) { c.Description = "a\x00" }, "description INVALID"},
		{"chu kỳ 0", filterRule, func(c *dev1.RuleContent) { c.EverySeconds = 0 }, "every_seconds OUT_OF_RANGE"},
		{"chu kỳ 4 giây", filterRule, func(c *dev1.RuleContent) { c.EverySeconds = 4 }, "every_seconds OUT_OF_RANGE"},
		{"chu kỳ trên 24 giờ", filterRule, func(c *dev1.RuleContent) { c.EverySeconds = 86401 }, "every_seconds OUT_OF_RANGE"},
		{"mức độ 1", filterRule, func(c *dev1.RuleContent) { c.SeverityId = 1 }, "severity_id OUT_OF_RANGE"},
		{"mức độ 6", filterRule, func(c *dev1.RuleContent) { c.SeverityId = 6 }, "severity_id OUT_OF_RANGE"},
		{"điểm rủi ro 101", filterRule, func(c *dev1.RuleContent) { c.RiskScore = 101 }, "risk_score OUT_OF_RANGE"},
		{"mã ATT&CK sai dạng", filterRule, func(c *dev1.RuleContent) { c.Attack = []string{"t1110"} }, "attack INVALID"},
		{"mã ATT&CK hai lần", filterRule, func(c *dev1.RuleContent) { c.Attack = []string{"T1110", "T1110"} }, "attack DUPLICATE"},
		{"trường thực thể lạ", filterRule, func(c *dev1.RuleContent) { c.EntityFields = []string{"khong.co"} }, "entity_fields UNKNOWN_FIELD"},
		{"trường thực thể hai lần", filterRule, func(c *dev1.RuleContent) { c.EntityFields = []string{"user.name", "user.name"} }, "entity_fields DUPLICATE"},
		{"mỗi sự kiện mà vẫn khai trường gộp", filterRule, func(c *dev1.RuleContent) {
			c.AlertPerEvent, c.EntityFields = true, []string{"user.name"}
		}, "entity_fields NOT_ALLOWED"},
		{"luật lọc có cửa sổ đếm", filterRule, func(c *dev1.RuleContent) { c.WindowSeconds = 60 }, "window_seconds NOT_ALLOWED"},
		{"luật đếm thiếu cửa sổ", countingRule, func(c *dev1.RuleContent) { c.WindowSeconds = 0 }, "window_seconds REQUIRED"},
		{"cửa sổ đếm trên 24 giờ", countingRule, func(c *dev1.RuleContent) { c.WindowSeconds = 86401 }, "window_seconds OUT_OF_RANGE"},
		{"luật đếm chạy tức thời", countingRule, func(c *dev1.RuleContent) { c.EverySeconds = 1 }, "every_seconds TOO_FREQUENT"},
		{"luật đếm thiếu mức độ", countingRule, func(c *dev1.RuleContent) { c.SeverityId = 0 }, "severity_id REQUIRED"},
		{"luật đếm gộp theo từng sự kiện", countingRule, func(c *dev1.RuleContent) { c.AlertPerEvent = true }, "alert_per_event NOT_ALLOWED"},
		{"luật đếm gộp theo trường khác", countingRule, func(c *dev1.RuleContent) { c.EntityFields = []string{"src_endpoint.ip"} }, "entity_fields MUST_BE_COUNT_FIELD"},
	}
	for _, tt := range refused {
		content := tt.base()
		tt.edit(content)
		reason, fields, problems := refusal(t, create(content))
		require.Equal(t, "CONTENT_INVALID", reason, tt.name)
		require.Equal(t, []string{tt.field}, fields, tt.name)
		require.Empty(t, problems, tt.name)
	}
	require.Equal(t, stored, l.number(t, `SELECT count(*) FROM rule`), "lần bị từ chối không lưu gì")
	require.Equal(t, len(refused), l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'rule.create' AND outcome = 'failure' AND reason_code = 'content_invalid'`))

	// Truy vấn quá trần là lỗi của câu truy vấn, nên CheckQuery cũng báo.
	over := filterRule()
	over.Query = `user.name="` + strings.Repeat("a", 8192) + `"`
	reason, _, problems := refusal(t, create(over))
	require.Equal(t, "QUERY_INVALID", reason)
	require.Equal(t, "QUERY_TOO_LONG", problems[0].GetReason())
}

// Câu sai trả từng chỗ sai với vị trí byte trong đúng chuỗi đã gửi, kể cả khi trước đó
// là chữ có dấu, và mọi trường sai khác trong cùng một lần.
func TestCreateRulePointsAtTheWrongPartOfTheQuery(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	content := filterRule()
	content.Query = `user.name="Người dùng" proces.name=a`
	content.GroupSeconds = 1

	_, err := api.client.CreateRule(t.Context(), &dev1.CreateRuleRequest{Actor: analyst(), Content: content})
	reason, fields, problems := refusal(t, err)
	require.Equal(t, "QUERY_INVALID", reason)
	require.Equal(t, []string{"group_seconds OUT_OF_RANGE"}, fields)
	require.Len(t, problems, 1)
	require.Equal(t, "FIELD_UNKNOWN", problems[0].GetReason())
	require.Equal(t, "proces.name", content.GetQuery()[problems[0].GetOffset():][:problems[0].GetLength()])
	require.Contains(t, problems[0].GetMessage(), "không có trường")
	require.Zero(t, l.number(t, `SELECT count(*) FROM rule`))
	require.Equal(t, []string{"rule.create failure query_invalid"}, l.auditTrail(t))

	// CheckQuery chỉ kiểm, không lưu và không ghi kiểm toán.
	checked, err := api.client.CheckQuery(t.Context(), &dev1.CheckQueryRequest{Actor: analyst(), Content: content})
	require.NoError(t, err)
	require.Len(t, checked.GetProblems(), 1)
	require.Equal(t, problems[0].GetOffset(), checked.GetProblems()[0].GetOffset())
	valid, err := api.client.CheckQuery(t.Context(), &dev1.CheckQueryRequest{Actor: analyst(), Content: countingRule()})
	require.NoError(t, err)
	require.Empty(t, valid.GetProblems())
	require.Len(t, l.auditTrail(t), 1)
}

// edit gọi AddRuleVersion thay mặt một SOC Analyst. seq là change_seq người sửa đang thấy.
func (a *rulesAPI) edit(t *testing.T, rule string, seq int64, content *dev1.RuleContent) (*dev1.Rule, error) {
	t.Helper()
	resp, err := a.client.AddRuleVersion(t.Context(), &dev1.AddRuleVersionRequest{
		Actor: analyst(), RuleId: rule, ExpectedChangeSeq: seq, Content: content,
	})
	return resp.GetRule(), err
}

// detail đọc một luật và mọi phiên bản.
func (a *rulesAPI) detail(t *testing.T, rule string) *dev1.GetRuleResponse {
	t.Helper()
	resp, err := a.client.GetRule(t.Context(), &dev1.GetRuleRequest{Actor: actor(), RuleId: rule})
	require.NoError(t, err)
	return resp
}

// Sửa luật đang chạy thêm phiên bản và dùng ngay: lượt kế tiếp đến hạn liền, lỗi của
// phiên bản cũ không còn, phiên bản cũ vẫn xem được, và cảnh báo ghi phiên bản đã khớp.
func TestAddRuleVersionIsUsedAtOnceAndKeepsTheOld(t *testing.T) {
	t.Parallel()
	l := newLab(t, quietDay())
	id := l.rule(t, spec{every: 3600, fields: []string{"src_endpoint.ip"}})
	api := serveRules(t, l)
	l.step(t, ledger.Filters, hit("192.0.2.10", 1)) // Phiên bản 1 khớp, cảnh báo đi ngay.
	lot := l.claim(t, ledger.Filters)
	require.NoError(t, l.Fail(t.Context(), lot, l.slice(t, lot), broken))
	require.Equal(t, 1, l.live(t, id).Failures)

	content := filterRule()
	content.EverySeconds, content.EntityFields = 3600, []string{"src_endpoint.ip"}
	got, err := api.edit(t, id.String(), 1, content)
	require.NoError(t, err)
	require.Equal(t, uint32(2), got.GetVersion())
	require.Equal(t, int64(2), got.GetChangeSeq())
	require.Equal(t, dev1.RuleMode_RULE_MODE_ALERT, got.GetMode(), "sửa luật giữ nguyên chế độ")
	require.Equal(t, content.GetName(), got.GetContent().GetName())
	require.Zero(t, got.GetHealth().GetFailures(), "lỗi thuộc về phiên bản cũ")
	require.Empty(t, got.GetHealth().GetLastError())
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM scan_task WHERE rule_id = $1 AND version_since = scan_from AND scan_from > $2`, id, mark),
		"phiên bản mới tính từ mốc hiện tại")

	versions := api.detail(t, id.String()).GetVersions()
	require.Len(t, versions, 2)
	require.Equal(t, content.GetQuery(), versions[0].GetContent().GetQuery())
	require.Equal(t, "class_uid=3002", versions[1].GetContent().GetQuery())

	next, err := l.Claim(t.Context(), ledger.Filters) // Không chờ chu kỳ một giờ.
	require.NoError(t, err)
	require.NotNil(t, next, "luật vừa sửa đến hạn ngay")
	require.Equal(t, 2, next.Rules[0].Version)
	require.NoError(t, l.Commit(t.Context(), next, l.seq(t), l.slice(t, next), eventread.Result{Matches: hits("192.0.2.10", 2, 3)}))
	l.passCooldown(t)
	messages := l.messages(t, id)
	require.Len(t, messages, 2)
	require.Equal(t, 1, messages[0].RuleVersion)
	require.Equal(t, 2, messages[1].RuleVersion)

	require.Equal(t, []string{"rule.update success"}, l.auditTrail(t))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE object_id = $1
		AND details = '{"version_before": 1, "version_after": 2, "mode_before": "alert", "mode_after": "alert"}'`, id.String()))
}

// Kết quả của một lát đang đọc bằng phiên bản cũ bị bỏ, mốc giữ nguyên, và phiên bản mới
// đọc lại đúng lát đó.
func TestEditDuringAScanDiscardsTheOldResults(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	api := serveRules(t, l)
	lot := l.claim(t, ledger.Filters)
	slice := l.slice(t, lot)

	_, err := api.edit(t, id.String(), 1, filterRule())
	require.NoError(t, err)
	require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), slice, eventread.Result{Matches: hits("192.0.2.10", 0, 3)}))

	require.Zero(t, l.matched(t, id))
	require.Equal(t, mark, l.live(t, id).From)
	require.False(t, l.live(t, id).Held, "việc được trả ngay")
	require.Equal(t, 2, l.claim(t, ledger.Filters).Rules[0].Version)
}

// Người sửa sau nhận xung đột và không đè mất thay đổi của người trước, kể cả khi hai
// lời gọi tới cùng lúc.
func TestAddRuleVersionRefusesAStaleEdit(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	created, err := api.client.CreateRule(t.Context(), &dev1.CreateRuleRequest{Actor: analyst(), Content: filterRule()})
	require.NoError(t, err)
	id := created.GetRule().GetRuleId()

	// Giữ dòng rule để cả hai lời sửa cùng đứng chờ rồi mới được chạy tiếp.
	release := l.lock(t, `SELECT 1 FROM rule FOR UPDATE`)
	results := make(chan error, 2)
	for _, name := range []string{"Người A", "Người B"} {
		content := filterRule()
		content.Name = name
		go func() {
			_, err := api.client.AddRuleVersion(t.Context(), &dev1.AddRuleVersionRequest{
				Actor: analyst(), RuleId: id, ExpectedChangeSeq: 1, Content: content,
			})
			results <- err
		}()
	}
	release(2)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	require.NoError(t, first)
	require.Equal(t, codes.Aborted, status.Code(second), "%v", second)
	require.Equal(t, "RULE_CHANGED", rpcerr.Reason(second))
	require.Len(t, api.detail(t, id).GetVersions(), 2, "chỉ một lần sửa được ghi")
	require.Equal(t, int64(2), api.detail(t, id).GetRule().GetChangeSeq())
	require.ElementsMatch(t, []string{"rule.create success", "rule.update success", "rule.update failure rule_changed"}, l.auditTrail(t))
}

// Luật đi kèm server và gói luật chỉ nhân bản được, không sửa được; luật không còn thì
// báo không tìm thấy.
func TestAddRuleVersionRefusesRulesThatCannotBeEdited(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	for _, source := range []string{"system", "vendor"} {
		id := l.rule(t, spec{source: source})
		_, err := api.edit(t, id.String(), 1, filterRule())
		require.Equal(t, codes.PermissionDenied, status.Code(err), source)
		require.Equal(t, "RULE_NOT_EDITABLE", rpcerr.Reason(err), source)
		require.Len(t, api.detail(t, id.String()).GetVersions(), 1, source)
	}
	deleted := l.rule(t, spec{})
	l.exec(t, `UPDATE rule SET deleted_at = now() WHERE rule_id = $1`, deleted)
	for _, id := range []string{deleted.String(), uuid.NewString()} {
		_, err := api.edit(t, id, 1, filterRule())
		require.Equal(t, codes.NotFound, status.Code(err))
		require.Equal(t, "RULE_NOT_FOUND", rpcerr.Reason(err))
	}
	_, err := api.edit(t, "không phải UUID", 1, filterRule())
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	require.Equal(t, []string{
		"rule.update failure not_editable", "rule.update failure not_editable",
		"rule.update failure rule_not_found", "rule.update failure rule_not_found",
	}, l.auditTrail(t))
}

// Read-only không viết được luật, và mỗi lần thử có trong kiểm toán; Administrator và SOC
// Analyst viết được.
func TestOnlyAdministratorsAndAnalystsWriteRules(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	api := serveRules(t, l)
	reader := actor() // Read-only.

	_, err := api.client.CreateRule(t.Context(), &dev1.CreateRuleRequest{Actor: reader, Content: filterRule()})
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	_, err = api.client.AddRuleVersion(t.Context(), &dev1.AddRuleVersionRequest{
		Actor: reader, RuleId: id.String(), ExpectedChangeSeq: 1, Content: filterRule(),
	})
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	_, err = api.client.CheckQuery(t.Context(), &dev1.CheckQueryRequest{Actor: reader, Content: filterRule()})
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule`))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule_version`))
	require.Equal(t, []string{"rule.create failure forbidden", "rule.update failure forbidden"}, l.auditTrail(t))

	admin := analyst()
	admin.Role = "administrator"
	_, err = api.client.CreateRule(t.Context(), &dev1.CreateRuleRequest{Actor: admin, Content: filterRule()})
	require.NoError(t, err)
}

// Không ghi được kiểm toán thì không lưu gì: không được có thay đổi mà không biết ai làm.
func TestRuleIsNotSavedWithoutItsAuditRecord(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	api := serveRules(t, l)
	l.exec(t, `REVOKE INSERT ON audit_events FROM detection_engine_runtime`)

	_, err := api.client.CreateRule(t.Context(), &dev1.CreateRuleRequest{Actor: analyst(), Content: filterRule()})
	require.Equal(t, codes.Unavailable, status.Code(err), "%v", err)
	_, err = api.edit(t, id.String(), 1, filterRule())
	require.Equal(t, codes.Unavailable, status.Code(err), "%v", err)
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule`))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule_version`))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule WHERE change_seq = 1`))
}
