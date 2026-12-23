package apigateway_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// gapper giả hai RPC xử lý khoảng trống của Detection engine: ghi lại yêu cầu cuối và
// trả một khoảng trống cố định, hoặc lỗi đặt sẵn.
type gapper struct {
	dev1.DetectionEngineServiceClient                          // Nhúng để các RPC không dùng vẫn thoả interface.
	err                               error                    // Lỗi trả thay cho câu trả lời, nếu có.
	calls                             int                      // Số lần được gọi; 0 là Gateway chặn trước.
	resolved                          *dev1.ResolveGapRequest  // Quyết định gần nhất.
	rescanned                         *dev1.StartRescanRequest // Yêu cầu quét lại gần nhất.
}

// gapScan là khoảng trống mà gapper trả.
var gapScan = &dev1.Scan{
	ScanId: scanID, RuleId: ruleID, Kind: "gap", Reason: "manual", State: "active",
	From: timestamppb.New(time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)),
	To:   timestamppb.New(time.Date(2026, 12, 22, 1, 0, 0, 0, time.UTC)),
}

const gapScanJSON = `{"scan_id":"` + scanID + `","rule_id":"` + ruleID + `","kind":"gap","reason":"manual","state":"active",
	"rule_version":0,"range_from":null,"from":"2026-12-22T00:00:00.000Z","to":"2026-12-22T01:00:00.000Z",
	"matches":0,"alerts":0,"partial":false,"last_error":"",
	"alert_only":false,"scoped":false,"counts_hidden":false}`

// seenRange là hai trường đoạn đang thấy trong thân yêu cầu quyết, đúng đoạn của gapScan.
const seenRange = `"from":"2026-12-22T00:00:00.000Z","to":"2026-12-22T01:00:00.000Z"`

// ResolveGap lưu yêu cầu rồi trả gapScan.
func (c *gapper) ResolveGap(_ context.Context, in *dev1.ResolveGapRequest, _ ...grpc.CallOption) (*dev1.ResolveGapResponse, error) {
	c.calls++
	c.resolved = in
	return &dev1.ResolveGapResponse{Scan: gapScan}, c.err
}

// StartRescan lưu yêu cầu rồi trả gapScan.
func (c *gapper) StartRescan(_ context.Context, in *dev1.StartRescanRequest, _ ...grpc.CallOption) (*dev1.StartRescanResponse, error) {
	c.calls++
	c.rescanned = in
	return &dev1.StartRescanResponse{Scan: gapScan}, c.err
}

// TestGapRoutes: hai tuyến xử lý khoảng trống chuyển đúng mọi trường và danh tính của
// phiên, và trả khoảng trống theo khuôn của danh sách.
func TestGapRoutes(t *testing.T) {
	client := &gapper{}

	w := postRules(t, client, "/api/v1/scans/"+scanID+"/resolve", "", `{"scan":false,"note":"Máy đang bảo trì",`+seenRange+`}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, gapScanJSON, w.Body.String())
	require.Equal(t, scanID, client.resolved.GetScanId())
	require.False(t, client.resolved.GetScan())
	require.Equal(t, "Máy đang bảo trì", client.resolved.GetNote())
	require.Equal(t, gapScan.GetFrom().AsTime(), client.resolved.GetFrom().AsTime(), "đoạn người quyết đang thấy đi theo")
	require.Equal(t, gapScan.GetTo().AsTime(), client.resolved.GetTo().AsTime())
	require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.resolved.GetActor().GetUserId())

	w = postRules(t, client, "/api/v1/scans/"+scanID+"/resolve", "", `{"scan":true,`+seenRange+`}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.True(t, client.resolved.GetScan())

	w = postRules(t, client, "/api/v1/rules/"+ruleID+"/rescans", "", `{"from":"2026-12-22T00:00:00Z","to":"2026-12-22T08:00:00.5+07:00"}`)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.JSONEq(t, gapScanJSON, w.Body.String())
	require.Equal(t, ruleID, client.rescanned.GetRuleId())
	require.Equal(t, time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC), client.rescanned.GetFrom().AsTime())
	require.Equal(t, time.Date(2026, 12, 22, 1, 0, 0, 500_000_000, time.UTC), client.rescanned.GetTo().AsTime(), "giờ có múi giờ được đổi về UTC")
	require.Equal(t, "soc_analyst", client.rescanned.GetActor().GetRole())
}

// TestGapRouteRefusals: yêu cầu sai khuôn không tới Detection engine; mỗi lý do từ chối
// của nó đi ra thành một mã cố định, thông điệp nội bộ không ra ngoài.
func TestGapRouteRefusals(t *testing.T) {
	resolve := "/api/v1/scans/" + scanID + "/resolve"
	rescan := "/api/v1/rules/" + ruleID + "/rescans"
	for _, tt := range []struct{ name, path, body string }{
		{"ID khoảng trống sai khuôn", "/api/v1/scans/abc/resolve", `{"scan":true}`},
		// Thiếu scan mà đọc thành false thì một thân rỗng là "bỏ qua": không đoán.
		{"không nói quét hay bỏ", resolve, `{"note":"x",` + seenRange + `}`},
		{"không nói đang thấy đoạn nào", resolve, `{"scan":true}`},
		{"trường lạ khi quyết", resolve, `{"scan":true,"state":"done",` + seenRange + `}`},
		{"tham số lạ", resolve + "?x=1", `{"scan":true}`},
		{"ID luật sai khuôn", "/api/v1/rules/abc/rescans", `{"from":"2026-12-22T00:00:00Z","to":"2026-12-22T01:00:00Z"}`},
		{"giờ sai khuôn", rescan, `{"from":"hôm qua","to":"2026-12-22T01:00:00Z"}`},
		{"thiếu cuối đoạn", rescan, `{"from":"2026-12-22T00:00:00Z"}`},
		{"giờ không có múi", rescan, `{"from":"2026-12-22T00:00:00","to":"2026-12-22T01:00:00"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &gapper{}
			w := postRules(t, client, tt.path, "", tt.body)
			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), `"code":"INVALID_REQUEST"`)
			require.Zero(t, client.calls)
		})
	}

	domain := "detection-engine.edr"
	for _, tt := range []struct {
		name   string
		path   string
		code   codes.Code
		reason string
		status int
	}{
		{"không có khoảng trống", resolve, codes.NotFound, "GAP_NOT_FOUND", http.StatusNotFound},
		{"không còn chờ", resolve, codes.FailedPrecondition, "GAP_NOT_WAITING", http.StatusConflict},
		{"đoạn đã đổi", resolve, codes.FailedPrecondition, "GAP_CHANGED", http.StatusConflict},
		{"thiếu lý do", resolve, codes.InvalidArgument, "GAP_NOTE_REQUIRED", http.StatusBadRequest},
		{"đoạn không dùng được", rescan, codes.InvalidArgument, "RESCAN_RANGE_INVALID", http.StatusBadRequest},
		{"luật không chạy", rescan, codes.FailedPrecondition, "RULE_NOT_RUNNING", http.StatusConflict},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := `{"scan":false,` + seenRange + `}`
			if strings.HasSuffix(tt.path, "rescans") {
				body = `{"from":"2026-12-22T00:00:00Z","to":"2026-12-22T01:00:00Z"}`
			}
			w := postRules(t, &gapper{err: rpcerr.New(tt.code, domain, tt.reason, "chi tiết nội bộ")}, tt.path, "", body)
			require.Equal(t, tt.status, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), `"code":"`+tt.reason+`"`)
			require.NotContains(t, w.Body.String(), "chi tiết nội bộ")
		})
	}
}
