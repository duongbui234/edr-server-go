package apigateway_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// previewer giả bốn RPC chạy thử của Detection engine: ghi lại yêu cầu cuối và trả câu
// trả lời đặt sẵn.
type previewer struct {
	dev1.DetectionEngineServiceClient                            // Nhúng để các RPC không dùng vẫn thoả interface.
	err                               error                      // Lỗi trả thay cho câu trả lời, nếu có.
	scans                             []*dev1.Scan               // Việc quét ListScans trả về.
	matches                           []*dev1.Match              // Kết quả ListMatches trả về.
	calls                             int                        // Số lần được gọi; 0 là Gateway chặn trước.
	started                           *dev1.StartPreviewRequest  // Yêu cầu chạy thử gần nhất.
	listed                            *dev1.ListScansRequest     // Yêu cầu danh sách gần nhất.
	sampled                           *dev1.ListMatchesRequest   // Yêu cầu kết quả mẫu gần nhất.
	cancelled                         *dev1.CancelPreviewRequest // Yêu cầu huỷ gần nhất.
}

// StartPreview lưu yêu cầu rồi trả một ID lượt cố định.
func (c *previewer) StartPreview(_ context.Context, in *dev1.StartPreviewRequest, _ ...grpc.CallOption) (*dev1.StartPreviewResponse, error) {
	c.calls++
	c.started = in
	return &dev1.StartPreviewResponse{ScanId: scanID}, c.err
}

// ListScans lưu yêu cầu rồi trả scans.
func (c *previewer) ListScans(_ context.Context, in *dev1.ListScansRequest, _ ...grpc.CallOption) (*dev1.ListScansResponse, error) {
	c.calls++
	c.listed = in
	return &dev1.ListScansResponse{Scans: c.scans}, c.err
}

// ListMatches lưu yêu cầu rồi trả matches.
func (c *previewer) ListMatches(_ context.Context, in *dev1.ListMatchesRequest, _ ...grpc.CallOption) (*dev1.ListMatchesResponse, error) {
	c.calls++
	c.sampled = in
	return &dev1.ListMatchesResponse{Matches: c.matches}, c.err
}

// CancelPreview lưu yêu cầu rồi trả err đã đặt.
func (c *previewer) CancelPreview(_ context.Context, in *dev1.CancelPreviewRequest, _ ...grpc.CallOption) (*dev1.CancelPreviewResponse, error) {
	c.calls++
	c.cancelled = in
	return &dev1.CancelPreviewResponse{}, c.err
}

const scanID = "0b8e2b1c-7a39-4f0a-9f2e-6a3d9c1b5e44"

// TestPreviewRoutes: bốn tuyến chạy thử chuyển đúng mọi trường, danh tính và phạm vi
// nhóm lấy từ phiên đã kiểm, và trả đúng khuôn JSON mà Web Console đọc.
func TestPreviewRoutes(t *testing.T) {
	client := &previewer{}

	w := postRules(t, client, "/api/v1/rules/"+ruleID+"/previews", "", `{"days":3,"version":2}`)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.JSONEq(t, `{"scan_id":"`+scanID+`"}`, w.Body.String())
	require.Equal(t, ruleID, client.started.GetRuleId())
	require.Equal(t, uint32(3), client.started.GetDays())
	require.Equal(t, uint32(2), client.started.GetVersion())
	require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.started.GetActor().GetUserId())

	get := ruleGateway(t, iam.CheckDecision_CHECK_DECISION_ALLOWED, client)
	client.scans = []*dev1.Scan{
		{
			ScanId: scanID, RuleId: ruleID, Kind: "preview", State: "active", Matches: 12, Alerts: 4, Partial: true, RuleVersion: 2, Scoped: true,
			RangeFrom: timestamppb.New(time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)),
			From:      timestamppb.New(time.Date(2026, 12, 21, 6, 0, 0, 0, time.UTC)),
			To:        timestamppb.New(time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)),
		},
		{
			ScanId: ruleID, RuleId: ruleID, Kind: "gap", Reason: "failed", State: "waiting", LastError: "TOO_HEAVY",
			AlertOnly: true, Scoped: true, CountsHidden: true,
			From: timestamppb.New(time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)),
			To:   timestamppb.New(time.Date(2026, 12, 22, 1, 0, 0, 0, time.UTC)),
		},
	}
	w = get("/api/v1/rules/" + ruleID + "/scans")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"items":[
		{"scan_id":"`+scanID+`","rule_id":"`+ruleID+`","kind":"preview","reason":"","state":"active","rule_version":2,
		 "range_from":"2026-12-20T00:00:00.000Z","from":"2026-12-21T06:00:00.000Z","to":"2026-12-23T00:00:00.000Z",
		 "matches":12,"alerts":4,"partial":true,"last_error":"","alert_only":false,"scoped":true,"counts_hidden":false},
		{"scan_id":"`+ruleID+`","rule_id":"`+ruleID+`","kind":"gap","reason":"failed","state":"waiting","rule_version":0,
		 "range_from":null,"from":"2026-12-22T00:00:00.000Z","to":"2026-12-22T01:00:00.000Z",
		 "matches":0,"alerts":0,"partial":false,"last_error":"TOO_HEAVY","alert_only":true,"scoped":true,"counts_hidden":true}]}`, w.Body.String())
	require.Equal(t, ruleID, client.listed.GetRuleId())
	require.Equal(t, "read_only", client.listed.GetActor().GetRole(), "Read-only xem được tiến độ")

	client.matches = []*dev1.Match{{
		RuleId: ruleID, RuleVersion: 2, EventId: "ab12", AgentId: "7d1f", Entity: "KT-05",
		EventTime: timestamppb.New(time.Date(2026, 12, 21, 1, 2, 3, 4_000_000, time.UTC)),
		MatchedAt: timestamppb.New(time.Date(2026, 12, 23, 0, 0, 5, 0, time.UTC)),
	}}
	w = get("/api/v1/scans/" + scanID + "/matches")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"items":[{"rule_id":"`+ruleID+`","rule_version":2,"event_id":"ab12","agent_id":"7d1f","entity":"KT-05",
		"event_time":"2026-12-21T01:02:03.004Z","matched_at":"2026-12-23T00:00:05.000Z"}]}`, w.Body.String())
	require.Equal(t, scanID, client.sampled.GetScanId())
	require.Equal(t, uint32(20), client.sampled.GetLimit(), "chỉ cần vài kết quả mẫu")
	require.Equal(t, []string{"fa20ef1f-b339-4a30-a6bf-674c8416b2e2"}, client.sampled.GetActor().GetGroupIds(), "phạm vi nhóm lấy từ phiên")

	client.scans, client.matches = nil, nil
	require.JSONEq(t, `{"items":[]}`, get("/api/v1/rules/"+ruleID+"/scans").Body.String())
	require.JSONEq(t, `{"items":[]}`, get("/api/v1/scans/"+scanID+"/matches").Body.String())

	w = postRules(t, client, "/api/v1/scans/"+scanID+"/cancel", "", "")
	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	require.Equal(t, scanID, client.cancelled.GetScanId())
	require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.cancelled.GetActor().GetUserId())
}

// TestPreviewRouteRefusals: yêu cầu sai khuôn không tới Detection engine; mỗi lý do từ
// chối của nó đi ra thành một mã cố định, thông điệp nội bộ không ra ngoài.
func TestPreviewRouteRefusals(t *testing.T) {
	start := "/api/v1/rules/" + ruleID + "/previews"
	cancel := "/api/v1/scans/" + scanID + "/cancel"
	for _, tt := range []struct{ name, path, body string }{
		{"ID luật sai khuôn", "/api/v1/rules/abc/previews", `{"days":1}`},
		{"trường lạ", start, `{"days":1,"mode":"alert"}`},
		{"số ngày âm", start, `{"days":-1}`},
		{"tham số lạ", start + "?x=1", `{"days":1}`},
		{"ID lượt sai khuôn", "/api/v1/scans/abc/cancel", ""},
		{"huỷ kèm thân", cancel, `{}`},
		{"huỷ kèm tham số", cancel + "?x=1", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &previewer{}
			w := postRules(t, client, tt.path, "", tt.body)
			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), `"code":"INVALID_REQUEST"`)
			require.Zero(t, client.calls)
		})
	}
	for _, path := range []string{
		"/api/v1/rules/abc/scans", "/api/v1/scans/abc/matches",
		"/api/v1/rules/" + ruleID + "/scans?kind=gap", "/api/v1/scans/" + scanID + "/matches?limit=200",
	} {
		client := &previewer{}
		w := ruleGateway(t, iam.CheckDecision_CHECK_DECISION_ALLOWED, client)(path)
		require.Equal(t, http.StatusBadRequest, w.Code, "%s: %s", path, w.Body.String())
		require.Zero(t, client.calls, path)
	}

	domain := "detection-engine.edr"
	for _, tt := range []struct {
		name   string
		path   string
		err    error
		status int
		code   string
	}{
		{"đang có lượt khác", start, rpcerr.New(codes.ResourceExhausted, domain, "PREVIEW_RUNNING", "chi tiết nội bộ"), http.StatusConflict, "PREVIEW_RUNNING"},
		{"truy vấn không chạy được", start, rpcerr.New(codes.FailedPrecondition, domain, "RULE_NOT_RUNNABLE", "chi tiết nội bộ"), http.StatusConflict, "RULE_NOT_RUNNABLE"},
		{"không có luật", start, rpcerr.New(codes.NotFound, domain, "RULE_NOT_FOUND", "chi tiết nội bộ"), http.StatusNotFound, "RULE_NOT_FOUND"},
		{"số ngày ngoài miền", start, status.Error(codes.InvalidArgument, "chi tiết nội bộ"), http.StatusBadRequest, "INVALID_REQUEST"},
		{"không đọc được mốc kho", start, status.Error(codes.Unavailable, "chi tiết nội bộ"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"không có lượt", cancel, rpcerr.New(codes.NotFound, domain, "SCAN_NOT_FOUND", "chi tiết nội bộ"), http.StatusNotFound, "SCAN_NOT_FOUND"},
		{"lượt đã xong", cancel, rpcerr.New(codes.FailedPrecondition, domain, "PREVIEW_NOT_RUNNING", "chi tiết nội bộ"), http.StatusConflict, "PREVIEW_NOT_RUNNING"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := `{"days":1}`
			if tt.path == cancel {
				body = ""
			}
			w := postRules(t, &previewer{err: tt.err}, tt.path, "", body)
			require.Equal(t, tt.status, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), `"code":"`+tt.code+`"`)
			require.NotContains(t, w.Body.String(), "chi tiết nội bộ")
		})
	}
}
