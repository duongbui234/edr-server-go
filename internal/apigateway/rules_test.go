package apigateway_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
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
		Failures:  2, LastError: "QUERY_INVALID", OpenGaps: 1, Behind: true,
	},
}

const sampleRuleJSON = `"rule_id":"6f1c2b7e-0d5a-4e39-9b64-2c8d71a5e301","source":"soc","mode":"alert","version":2,"change_seq":3,"matches_today":7,
	"name":"Tải tệp bằng certutil -urlcache","description":"Xem dòng lệnh.","query":"process.cmd_line=\"*certutil*\"",
	"every_seconds":1,"window_seconds":0,"alert_per_event":false,"entity_fields":[],"group_seconds":86400,"cooldown_seconds":300,
	"severity_id":4,"risk_score":70,"attack":["T1105"],
	"health":{"last_ok_at":null,"scanned_to":"2026-12-23T02:00:00.123Z","failures":2,"last_error":"QUERY_INVALID","open_gaps":1,"behind":true}`

// TestRulesJSON kiểm hai tuyến đọc luật qua HTTP: danh tính lấy từ phiên đã
// kiểm, và khuôn JSON mà Web Console đọc.
func TestRulesJSON(t *testing.T) {
	draft := &dev1.Rule{
		RuleId: ruleID, Source: "system", Mode: dev1.RuleMode_RULE_MODE_DRAFT, Version: 1, ChangeSeq: 1,
		Content: &dev1.RuleContent{Name: "Nháp", EverySeconds: 60, AlertPerEvent: true},
	}
	client := &ruleClient{list: &dev1.ListRulesResponse{Rules: []*dev1.Rule{sampleRule, draft}}}
	get := ruleGateway(t, iam.CheckDecision_CHECK_DECISION_ALLOWED, client)

	w := get("/api/v1/rules")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"items":[{`+sampleRuleJSON+`},{"rule_id":"`+ruleID+`","source":"system","mode":"draft","version":1,"change_seq":1,
		"matches_today":0,"name":"Nháp","description":"","query":"","every_seconds":60,"window_seconds":0,"alert_per_event":true,
		"entity_fields":[],"group_seconds":0,"cooldown_seconds":0,"severity_id":0,"risk_score":0,"attack":[],"health":null}]}`, w.Body.String())
	require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.asked.GetActor().GetUserId())
	require.Equal(t, "read_only", client.asked.GetActor().GetRole())

	client.list = &dev1.ListRulesResponse{}
	require.JSONEq(t, `{"items":[]}`, get("/api/v1/rules").Body.String())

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
