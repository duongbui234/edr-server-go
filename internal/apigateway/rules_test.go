package apigateway_test

import (
	"cmp"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// ruleClient giả Detection engine: ghi lại yêu cầu cuối và trả câu trả lời đặt sẵn.
type ruleClient struct {
	dev1.DetectionEngineServiceClient                         // Nhúng để RPC thêm sau vẫn thoả interface.
	list                              *dev1.ListRulesResponse // Danh sách trả về.
	detail                            *dev1.GetRuleResponse   // Chi tiết trả về.
	err                               error                   // Lỗi trả thay cho hai câu trả lời trên, nếu có.
	asked                             *dev1.ListRulesRequest  // Yêu cầu danh sách gần nhất; nil là Gateway chưa gọi.
	got                               *dev1.GetRuleRequest    // Yêu cầu chi tiết gần nhất.
}

// ListRules lưu yêu cầu rồi trả list và err đã đặt.
func (c *ruleClient) ListRules(_ context.Context, in *dev1.ListRulesRequest, _ ...grpc.CallOption) (*dev1.ListRulesResponse, error) {
	c.asked = in
	return c.list, c.err
}

// GetRule lưu yêu cầu rồi trả detail và err đã đặt.
func (c *ruleClient) GetRule(_ context.Context, in *dev1.GetRuleRequest, _ ...grpc.CallOption) (*dev1.GetRuleResponse, error) {
	c.got = in
	return c.detail, c.err
}

// ruleGateway dựng Gateway với Identity & Access giả cho phép rules.read và
// Detection engine giả, rồi trả hàm gọi GET. client nil là chưa cấu hình.
func ruleGateway(t *testing.T, decision iam.CheckDecision, client dev1.DetectionEngineServiceClient) func(path string) *httptest.ResponseRecorder {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	auth := eventAuth{decision: decision, role: "read_only", action: "rules.read"}
	handler, err := apigateway.NewHandler(auth, nil, "https://console.test", dist, apigateway.WithDetectionEngine(client))
	require.NoError(t, err)
	return func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}
}

const ruleID = "6f1c2b7e-0d5a-4e39-9b64-2c8d71a5e301"

// Luật mẫu và JSON mà Web Console phải nhận cho nó. Hai phía viết riêng, nên
// đổi tên trường hay cách ghi giờ ở một phía là test hỏng.
var sampleRule = &dev1.Rule{
	RuleId: ruleID, Source: "soc", Mode: dev1.RuleMode_RULE_MODE_ALERT, Version: 2, ChangeSeq: 3, MatchesToday: 7,
	Content: &dev1.RuleContent{
		Name: "Tải tệp bằng certutil -urlcache", Description: "Xem dòng lệnh.", Query: `process.cmd_line="*certutil*"`,
		EverySeconds: 1, GroupSeconds: 86400, CooldownSeconds: 300, SeverityId: 4, RiskScore: 70, Attack: []string{"T1105"},
	},
	Health: &dev1.RuleHealth{
		ScannedTo: timestamppb.New(time.Date(2026, 12, 23, 2, 0, 0, 123_456_789, time.UTC)),
		Failures:  2, LastError: "QUERY_INVALID", OpenGaps: 1, Behind: true, UnscannedSeconds: 10800,
	},
}

const sampleRuleJSON = `"rule_id":"6f1c2b7e-0d5a-4e39-9b64-2c8d71a5e301","source":"soc","mode":"alert","version":2,"change_seq":3,"matches_today":7,
	"name":"Tải tệp bằng certutil -urlcache","description":"Xem dòng lệnh.","query":"process.cmd_line=\"*certutil*\"",
	"every_seconds":1,"window_seconds":0,"alert_per_event":false,"entity_fields":[],"group_seconds":86400,"cooldown_seconds":300,
	"severity_id":4,"risk_score":70,"attack":["T1105"],
	"health":{"last_ok_at":null,"scanned_to":"2026-12-23T02:00:00.123Z","failures":2,"last_error":"QUERY_INVALID","open_gaps":1,"unscanned_seconds":10800,"behind":true}`

// TestRulesJSON kiểm hai tuyến đọc luật qua HTTP: danh tính lấy từ phiên đã
// kiểm, và khuôn JSON mà Web Console đọc.
func TestRulesJSON(t *testing.T) {
	draft := &dev1.Rule{
		RuleId: ruleID, Source: "system", Mode: dev1.RuleMode_RULE_MODE_DRAFT, Version: 1, ChangeSeq: 1,
		Content: &dev1.RuleContent{Name: "Nháp", EverySeconds: 60, AlertPerEvent: true},
	}
	client := &ruleClient{list: &dev1.ListRulesResponse{Rules: []*dev1.Rule{sampleRule, draft}, NextPageToken: "mốc", Total: 201, Failing: 2, Behind: 3,
		PackageNames: []string{"windows-co-ban"}, DroppedDrafts: 4}}
	get := ruleGateway(t, iam.CheckDecision_CHECK_DECISION_ALLOWED, client)

	w := get("/api/v1/rules")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"items":[{`+sampleRuleJSON+`},{"rule_id":"`+ruleID+`","source":"system","mode":"draft","version":1,"change_seq":1,
		"matches_today":0,"name":"Nháp","description":"","query":"","every_seconds":60,"window_seconds":0,"alert_per_event":true,
		"entity_fields":[],"group_seconds":0,"cooldown_seconds":0,"severity_id":0,"risk_score":0,"attack":[],"health":null}],
		"next_page_token":"mốc","total":201,"failing":2,"behind":3,"package_names":["windows-co-ban"],"dropped_drafts":4}`, w.Body.String())
	require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.asked.GetActor().GetUserId())
	require.Equal(t, "read_only", client.asked.GetActor().GetRole())
	require.Equal(t, uint32(100), client.asked.GetPageSize(), "Gateway luôn đọc theo trang")

	client.list = &dev1.ListRulesResponse{}
	require.JSONEq(t, `{"items":[],"next_page_token":"","total":0,"failing":0,"behind":0,"package_names":[],"dropped_drafts":0}`, get("/api/v1/rules").Body.String())

	client.detail = &dev1.GetRuleResponse{Rule: sampleRule, Versions: []*dev1.RuleVersion{{
		Version: 1, CreatedBy: "system", CreatedAt: timestamppb.New(time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)),
		Content: &dev1.RuleContent{Name: "Tải tệp bằng certutil -urlcache", Query: "class_uid=1007", EverySeconds: 1},
	}}}
	w = get("/api/v1/rules/" + ruleID)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{`+sampleRuleJSON+`,"versions":[{"version":1,"created_by":"system","created_at":"2026-12-20T09:00:00.000Z",
		"name":"Tải tệp bằng certutil -urlcache","description":"","query":"class_uid=1007","every_seconds":1,"window_seconds":0,
		"alert_per_event":false,"entity_fields":[],"group_seconds":0,"cooldown_seconds":0,"severity_id":0,"risk_score":0,"attack":[]}]}`, w.Body.String())
	require.Equal(t, ruleID, client.got.GetRuleId())
}

// TestRulesPackageLink kiểm luật trong gói mang đủ trường gói, và phiên bản ghi bản gói đã mang nó tới.
func TestRulesPackageLink(t *testing.T) {
	packaged := &dev1.Rule{
		RuleId: ruleID, Source: "vendor", Mode: dev1.RuleMode_RULE_MODE_PAUSED, ResumeMode: dev1.RuleMode_RULE_MODE_TRIAL, Version: 1, ChangeSeq: 4,
		Content: &dev1.RuleContent{Name: "Luật gói"},
		Package: &dev1.RulePackageLink{Name: "windows-co-ban", RuleKey: "certutil", Version: "3.0.0", Present: true, KeyRemoved: true, PausedByPackage: true},
	}
	client := &ruleClient{detail: &dev1.GetRuleResponse{Rule: packaged, Versions: []*dev1.RuleVersion{{Version: 1, PackageVersion: "3.0.0", Content: packaged.Content}}}}
	body := ruleGateway(t, iam.CheckDecision_CHECK_DECISION_ALLOWED, client)("/api/v1/rules/" + ruleID).Body.String()
	require.Contains(t, body, `"package":{"name":"windows-co-ban","rule_key":"certutil","version":"3.0.0","present":true,"key_removed":true,"paused_by_package":true}`)
	require.Contains(t, body, `"package_version":"3.0.0"`)
}

// TestRulesFilters: bộ lọc của trang Luật đi tới Detection engine; tham số lạ, viết hai lần hay sai giá trị là 400 và
// không tới Detection engine.
func TestRulesFilters(t *testing.T) {
	client := &ruleClient{list: &dev1.ListRulesResponse{}}
	get := ruleGateway(t, iam.CheckDecision_CHECK_DECISION_ALLOWED, client)
	query := url.Values{"package": {"windows-co-ban"}, "name": {"Đăng nhập 100%"}, "dropped_drafts": {"true"}, "page_token": {"abc"}}
	require.Equal(t, http.StatusOK, get("/api/v1/rules?"+query.Encode()).Code)
	require.True(t, proto.Equal(&dev1.ListRulesRequest{Actor: client.asked.GetActor(), PageSize: 100, PageToken: "abc", PackageName: "windows-co-ban",
		NameContains: "Đăng nhập 100%", WithDroppedDrafts: true}, client.asked), "%v", client.asked)
	require.Equal(t, http.StatusOK, get("/api/v1/rules?package=&name=&dropped_drafts=false&page_token=").Code)
	require.True(t, proto.Equal(&dev1.ListRulesRequest{Actor: client.asked.GetActor(), PageSize: 100}, client.asked), "%v", client.asked)

	client.asked = nil
	for name, raw := range map[string]string{
		"tham số lạ":       "mode=alert",
		"hai lần":          "name=a&name=b",
		"tên gói sai":      "package=G%C3%B3i",
		"tên quá dài":      "name=" + strings.Repeat("a", 201),
		"byte 0":           "name=a%00",
		"không phải UTF-8": "name=%ff",
		"mã hoá hỏng":      "name=%zz",
		"cờ sai":           "dropped_drafts=1",
		"mốc quá dài":      "page_token=" + strings.Repeat("a", 4097),
		"cỡ trang":         "page_size=500",
	} {
		require.Equal(t, http.StatusBadRequest, get("/api/v1/rules?"+raw).Code, name)
	}
	require.Nil(t, client.asked)
}

// TestRulesErrors kiểm mỗi lỗi đổi sang đúng mã HTTP, và thông điệp nội bộ không
// ra ngoài.
func TestRulesErrors(t *testing.T) {
	for _, tt := range []struct {
		name     string
		decision iam.CheckDecision
		client   dev1.DetectionEngineServiceClient
		path     string
		status   int
		code     string
	}{
		{"không có quyền", iam.CheckDecision_CHECK_DECISION_FORBIDDEN, &ruleClient{}, "/api/v1/rules", http.StatusForbidden, "FORBIDDEN"},
		{"hết phiên", iam.CheckDecision_CHECK_DECISION_SESSION_INVALID, &ruleClient{}, "/api/v1/rules/" + ruleID, http.StatusUnauthorized, "SESSION_INVALID"},
		{"chưa cấu hình", iam.CheckDecision_CHECK_DECISION_ALLOWED, nil, "/api/v1/rules", http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"ID sai khuôn", iam.CheckDecision_CHECK_DECISION_ALLOWED, &ruleClient{}, "/api/v1/rules/abc", http.StatusBadRequest, "INVALID_REQUEST"},
		{"tham số lạ", iam.CheckDecision_CHECK_DECISION_ALLOWED, &ruleClient{}, "/api/v1/rules?mode=alert", http.StatusBadRequest, "INVALID_REQUEST"},
		{
			"không có luật", iam.CheckDecision_CHECK_DECISION_ALLOWED,
			&ruleClient{err: rpcerr.New(codes.NotFound, "detection-engine.edr", "RULE_NOT_FOUND", "chi tiết nội bộ")},
			"/api/v1/rules/" + ruleID, http.StatusNotFound, "RULE_NOT_FOUND",
		},
		{
			"dịch vụ dừng", iam.CheckDecision_CHECK_DECISION_ALLOWED,
			&ruleClient{err: status.Error(codes.Unavailable, "chi tiết nội bộ")}, "/api/v1/rules", http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE",
		},
		{
			"bị từ chối ở đường nội bộ", iam.CheckDecision_CHECK_DECISION_ALLOWED,
			&ruleClient{err: status.Error(codes.PermissionDenied, "chi tiết nội bộ")}, "/api/v1/rules", http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := ruleGateway(t, tt.decision, tt.client)(tt.path)
			require.Equal(t, tt.status, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), `"code":"`+tt.code+`"`)
			require.NotContains(t, w.Body.String(), "chi tiết nội bộ")
		})
	}
}

// ruleWriter giả ba RPC ghi của Detection engine: ghi lại yêu cầu cuối và trả câu trả lời
// đặt sẵn.
type ruleWriter struct {
	dev1.DetectionEngineServiceClient                             // Nhúng để các RPC không dùng vẫn thoả interface.
	err                               error                       // Lỗi trả thay cho câu trả lời, nếu có.
	problems                          []*dev1.QueryProblem        // Chỗ sai CheckQuery trả về.
	calls                             int                         // Số lần được gọi; 0 là Gateway chặn trước.
	created                           *dev1.CreateRuleRequest     // Yêu cầu tạo gần nhất.
	edited                            *dev1.AddRuleVersionRequest // Yêu cầu sửa gần nhất.
	checked                           *dev1.CheckQueryRequest     // Yêu cầu kiểm gần nhất.
	moved                             *dev1.SetRuleModeRequest    // Yêu cầu đổi chế độ gần nhất.
}

// CreateRule lưu yêu cầu rồi trả sampleRule.
func (c *ruleWriter) CreateRule(_ context.Context, in *dev1.CreateRuleRequest, _ ...grpc.CallOption) (*dev1.CreateRuleResponse, error) {
	c.calls++
	c.created = in
	return &dev1.CreateRuleResponse{Rule: sampleRule}, c.err
}

// AddRuleVersion lưu yêu cầu rồi trả sampleRule.
func (c *ruleWriter) AddRuleVersion(_ context.Context, in *dev1.AddRuleVersionRequest, _ ...grpc.CallOption) (*dev1.AddRuleVersionResponse, error) {
	c.calls++
	c.edited = in
	return &dev1.AddRuleVersionResponse{Rule: sampleRule}, c.err
}

// CheckQuery lưu yêu cầu rồi trả problems.
func (c *ruleWriter) CheckQuery(_ context.Context, in *dev1.CheckQueryRequest, _ ...grpc.CallOption) (*dev1.CheckQueryResponse, error) {
	c.calls++
	c.checked = in
	return &dev1.CheckQueryResponse{Problems: c.problems}, c.err
}

// postRules dựng Gateway cho phép rules.write rồi gửi một POST. contentType rỗng là
// application/json.
func postRules(t *testing.T, client dev1.DetectionEngineServiceClient, path, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	auth := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "soc_analyst", action: "rules.write"}
	handler, err := apigateway.NewHandler(auth, nil, "https://console.test", dist, apigateway.WithDetectionEngine(client))
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", cmp.Or(contentType, "application/json"))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

// ruleBody là thân mà Web Console gửi cho một luật, viết tay để đổi tên trường ở một
// phía thì test hỏng.
const ruleBody = `"name":"Tải tệp","description":"Xem.","query":"class_uid=1007","every_seconds":5,"window_seconds":60,
	"alert_per_event":true,"entity_fields":["user.name"],"group_seconds":3600,"cooldown_seconds":60,"severity_id":2,"risk_score":9,"attack":["T1105"]`

// TestRuleWritesPassContentAndIdentity: ba tuyến ghi chuyển đúng mọi trường, danh tính
// lấy từ phiên đã kiểm, và trả luật hoặc chỗ sai.
func TestRuleWritesPassContentAndIdentity(t *testing.T) {
	client := &ruleWriter{}
	want := &dev1.RuleContent{
		Name: "Tải tệp", Description: "Xem.", Query: "class_uid=1007", EverySeconds: 5, WindowSeconds: 60, AlertPerEvent: true,
		EntityFields: []string{"user.name"}, GroupSeconds: 3600, CooldownSeconds: 60, SeverityId: 2, RiskScore: 9, Attack: []string{"T1105"},
	}

	w := postRules(t, client, "/api/v1/rules", "", `{`+ruleBody+`}`)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.JSONEq(t, `{`+sampleRuleJSON+`}`, w.Body.String())
	require.True(t, proto.Equal(want, client.created.GetContent()), "%v", client.created.GetContent())
	require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.created.GetActor().GetUserId())

	w = postRules(t, client, "/api/v1/rules/"+ruleID+"/versions", "application/json; charset=utf-8", `{"change_seq":3,`+ruleBody+`}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, ruleID, client.edited.GetRuleId())
	require.Equal(t, int64(3), client.edited.GetExpectedChangeSeq())
	require.True(t, proto.Equal(want, client.edited.GetContent()), "%v", client.edited.GetContent())

	w = postRules(t, client, "/api/v1/rules/check", "", `{`+ruleBody+`}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"problems":[]}`, w.Body.String())
	require.True(t, proto.Equal(want, client.checked.GetContent()))

	client.problems = []*dev1.QueryProblem{{Reason: "FIELD_UNKNOWN", Offset: 12, Length: 5, Message: "không có trường"}}
	w = postRules(t, client, "/api/v1/rules/check", "", `{`+ruleBody+`}`)
	require.JSONEq(t, `{"problems":[{"reason":"FIELD_UNKNOWN","offset":12,"length":5,"message":"không có trường"}]}`, w.Body.String())
}

// TestRuleWriteErrors: thân sai khuôn không tới Detection engine; lỗi của Detection
// engine đổi sang mã HTTP cố định, thông điệp nội bộ không ra ngoài.
func TestRuleWriteErrors(t *testing.T) {
	edit := "/api/v1/rules/" + ruleID + "/versions"
	for _, tt := range []struct{ name, path, contentType, body string }{
		{"không phải JSON", "/api/v1/rules", "text/plain", `{}`},
		{"trường lạ", "/api/v1/rules", "", `{"mode":"alert"}`},
		{"thân quá trần", "/api/v1/rules", "", `{"description":"` + strings.Repeat("a", 70_000) + `"}`},
		{"tham số lạ", "/api/v1/rules/check?x=1", "", `{}`},
		{"ID sai khuôn", "/api/v1/rules/abc/versions", "", `{}`},
		{"số âm", edit, "", `{"every_seconds":-1}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &ruleWriter{}
			w := postRules(t, client, tt.path, tt.contentType, tt.body)
			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), `"code":"INVALID_REQUEST"`)
			require.Zero(t, client.calls)
		})
	}

	invalid, err := status.New(codes.InvalidArgument, "chi tiết nội bộ").WithDetails(
		&errdetails.ErrorInfo{Reason: "QUERY_INVALID", Domain: "detection-engine.edr"},
		&errdetails.BadRequest{FieldViolations: []*errdetails.BadRequest_FieldViolation{{Field: "group_seconds", Reason: "OUT_OF_RANGE"}}},
		&dev1.QueryProblem{Reason: "VALUE_INVALID", Offset: 10, Length: 3, Message: "trường này cần một số nguyên"},
	)
	require.NoError(t, err)
	w := postRules(t, &ruleWriter{err: invalid.Err()}, edit, "", `{}`)
	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"code":"QUERY_INVALID"`)
	require.Contains(t, w.Body.String(), `"fields":{"group_seconds":"OUT_OF_RANGE"}`)
	require.Contains(t, w.Body.String(), `"problems":[{"reason":"VALUE_INVALID","offset":10,"length":3,"message":"trường này cần một số nguyên"}]`)
	require.NotContains(t, w.Body.String(), "chi tiết nội bộ")

	domain := "detection-engine.edr"
	for _, tt := range []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"người khác vừa sửa", rpcerr.New(codes.Aborted, domain, "RULE_CHANGED", "chi tiết nội bộ"), http.StatusConflict, "RULE_CHANGED"},
		{"luật đi kèm", rpcerr.New(codes.PermissionDenied, domain, "RULE_NOT_EDITABLE", "chi tiết nội bộ"), http.StatusForbidden, "RULE_NOT_EDITABLE"},
		{"không có luật", rpcerr.New(codes.NotFound, domain, "RULE_NOT_FOUND", "chi tiết nội bộ"), http.StatusNotFound, "RULE_NOT_FOUND"},
		{"bị từ chối ở đường nội bộ", status.Error(codes.PermissionDenied, "chi tiết nội bộ"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"dịch vụ dừng", status.Error(codes.Unavailable, "chi tiết nội bộ"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := postRules(t, &ruleWriter{err: tt.err}, edit, "", `{}`)
			require.Equal(t, tt.status, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), `"code":"`+tt.code+`"`)
			require.NotContains(t, w.Body.String(), "chi tiết nội bộ")
		})
	}
}

// SetRuleMode lưu yêu cầu rồi trả sampleRule.
func (c *ruleWriter) SetRuleMode(_ context.Context, in *dev1.SetRuleModeRequest, _ ...grpc.CallOption) (*dev1.SetRuleModeResponse, error) {
	c.calls++
	c.moved = in
	return &dev1.SetRuleModeResponse{Rule: sampleRule}, c.err
}

// TestRuleModeRoute: tuyến đổi chế độ chuyển đúng luật, số lần đổi, chế độ, xác nhận
// và danh tính, rồi trả luật sau khi đổi.
func TestRuleModeRoute(t *testing.T) {
	client := &ruleWriter{}
	path := "/api/v1/rules/" + ruleID + "/mode"

	w := postRules(t, client, path, "", `{"change_seq":3,"mode":"alert","confirm_untrialled":true}`)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{`+sampleRuleJSON+`}`, w.Body.String())
	require.Equal(t, ruleID, client.moved.GetRuleId())
	require.Equal(t, int64(3), client.moved.GetExpectedChangeSeq())
	require.Equal(t, dev1.RuleMode_RULE_MODE_ALERT, client.moved.GetMode())
	require.True(t, client.moved.GetConfirmUntrialled())
	require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.moved.GetActor().GetUserId())

	w = postRules(t, client, path, "", `{"change_seq":4,"mode":"paused"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, dev1.RuleMode_RULE_MODE_PAUSED, client.moved.GetMode())
	require.False(t, client.moved.GetConfirmUntrialled(), "không gửi là chưa xác nhận")

	for name, tt := range map[string]struct{ path, body string }{
		"ID sai khuôn": {"/api/v1/rules/abc/mode", `{}`},
		"trường lạ":    {path, `{"mode":"trial","query":"x"}`},
	} {
		silent := &ruleWriter{}
		w = postRules(t, silent, tt.path, "", tt.body)
		require.Equal(t, http.StatusBadRequest, w.Code, "%s: %s", name, w.Body.String())
		require.Zero(t, silent.calls, name)
	}
}

// TestRuleModeRefusals: mỗi lý do từ chối của Detection engine đi ra thành 409 với mã
// cố định để console rẽ nhánh, và một câu nói được vì sao. Sửa luật làm vượt trần
// cũng đi đường này.
func TestRuleModeRefusals(t *testing.T) {
	for _, reason := range []string{
		"RULE_NOT_TRIALLED", "RULE_MODE_NOT_ALLOWED", "RULE_NOT_RUNNABLE",
		"RULE_LIMIT_FILTER", "RULE_LIMIT_COUNTING", "RULE_LIMIT_FREQUENT_COUNTING",
	} {
		for _, path := range []string{"/api/v1/rules/" + ruleID + "/mode", "/api/v1/rules/" + ruleID + "/versions"} {
			err := rpcerr.New(codes.FailedPrecondition, "detection-engine.edr", reason, "chi tiết nội bộ")

			w := postRules(t, &ruleWriter{err: err}, path, "", `{}`)

			require.Equal(t, http.StatusConflict, w.Code, "%s: %s", reason, w.Body.String())
			require.Contains(t, w.Body.String(), `"code":"`+reason+`"`)
			require.NotContains(t, w.Body.String(), "chi tiết nội bộ")
		}
	}
	// FAILED_PRECONDITION không kèm lý do biết trước vẫn là 503 như mọi lỗi lạ.
	err := status.Error(codes.FailedPrecondition, "chi tiết nội bộ")
	w := postRules(t, &ruleWriter{err: err}, "/api/v1/rules/"+ruleID+"/mode", "", `{}`)
	require.Equal(t, http.StatusServiceUnavailable, w.Code, w.Body.String())
}

// TestPausedRuleSaysWhereItResumes: luật tạm dừng cho console biết chế độ trước.
func TestPausedRuleSaysWhereItResumes(t *testing.T) {
	paused := &dev1.Rule{
		RuleId: ruleID, Source: "soc", Mode: dev1.RuleMode_RULE_MODE_PAUSED, ResumeMode: dev1.RuleMode_RULE_MODE_TRIAL,
		Version: 1, ChangeSeq: 2, Content: &dev1.RuleContent{Name: "Dừng", EverySeconds: 60},
	}
	get := ruleGateway(t, iam.CheckDecision_CHECK_DECISION_ALLOWED, &ruleClient{list: &dev1.ListRulesResponse{Rules: []*dev1.Rule{paused}}})

	w := get("/api/v1/rules")

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"resume_mode":"trial"`)
}
