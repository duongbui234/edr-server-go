package apigateway_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// rulePackagesClient giả phần gói luật của Detection engine: ghi lại yêu cầu cuối, trả câu trả lời đặt sẵn.
type rulePackagesClient struct {
	dev1.RulePackageAdminServiceClient // Nhúng để RPC thêm sau vẫn thoả interface.

	actor   *am.AdminActor                   // Người gọi của yêu cầu gần nhất; nil là Gateway chưa gọi.
	id      string                           // Gói của yêu cầu gần nhất.
	token   string                           // Mã xem trước của lượt áp dụng gần nhất.
	seen    dev1.RulePackageState            // Tình trạng người gỡ gửi ở lượt gỡ gần nhất.
	options int                              // Số tuỳ chọn của lời gọi gần nhất: hai lượt đọc phải nới trần nhận.
	list    []*dev1.RulePackage              // Trả cho ListRulePackages.
	preview *dev1.PreviewRulePackageResponse // Trả cho PreviewRulePackage.
	applied *dev1.RulePackage                // Trả cho ApplyRulePackage.
	err     error                            // Lỗi của mọi RPC, nếu có.
}

func (c *rulePackagesClient) ListRulePackages(_ context.Context, in *dev1.ListRulePackagesRequest, options ...grpc.CallOption) (*dev1.ListRulePackagesResponse, error) {
	c.actor, c.options = in.GetActor(), len(options)
	return &dev1.ListRulePackagesResponse{Packages: c.list}, c.err
}

func (c *rulePackagesClient) PreviewRulePackage(_ context.Context, in *dev1.PreviewRulePackageRequest, options ...grpc.CallOption) (*dev1.PreviewRulePackageResponse, error) {
	c.actor, c.id, c.options = in.GetActor(), in.GetPackageId(), len(options)
	return c.preview, c.err
}

func (c *rulePackagesClient) ApplyRulePackage(_ context.Context, in *dev1.ApplyRulePackageRequest, _ ...grpc.CallOption) (*dev1.ApplyRulePackageResponse, error) {
	c.actor, c.id, c.token = in.GetActor(), in.GetPackageId(), in.GetPreviewToken()
	return &dev1.ApplyRulePackageResponse{Package: c.applied}, c.err
}

func (c *rulePackagesClient) RemoveRulePackage(_ context.Context, in *dev1.RemoveRulePackageRequest, _ ...grpc.CallOption) (*dev1.RemoveRulePackageResponse, error) {
	c.actor, c.id, c.seen = in.GetActor(), in.GetPackageId(), in.GetExpectedState()
	return &dev1.RemoveRulePackageResponse{Paused: 7}, c.err
}

const (
	rulePackagesPath  = "/api/v1/rule-packages"
	rulePackageID     = "8f14e45f-ceea-467f-a0f4-5c3b7e1d2a90" // Gói trong mọi test ở tệp này.
	previewPath       = rulePackagesPath + "/" + rulePackageID + "/preview"
	applyPath         = rulePackagesPath + "/" + rulePackageID + "/apply"
	applyBody         = `{"preview_token":"abc"}`
	removePackagePath = rulePackagesPath + "/" + rulePackageID + "/remove"
	removePackageBody = `{"expected_state":"applied"}`
)

// askRulePackages gửi một yêu cầu bằng danh tính mà Identity & Access giả trả về. client nil là Gateway chưa được cấu
// hình địa chỉ Detection engine; body khác rỗng thì khai là JSON.
func askRulePackages(t *testing.T, auth eventAuth, client dev1.RulePackageAdminServiceClient, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	handler, err := apigateway.NewHandler(auth, nil, "https://console.test", dist, apigateway.WithRulePackages(client))
	require.NoError(t, err)
	var content io.Reader
	if body != "" {
		content = strings.NewReader(body)
	}
	request := httptest.NewRequest(method, path, content)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, request)
	return w
}

// at là một giờ cố định của ngày 30/12/2026.
func at(hour int) *timestamppb.Timestamp {
	return timestamppb.New(time.Date(2026, 12, 30, hour, 0, 0, 0, time.UTC))
}

// TestRulePackagesJSON kiểm khuôn mà thẻ Gói luật của Console đọc (web/console/src/rules/packages/contracts.ts): đủ trường,
// danh sách rỗng là [] chứ không phải null, lý do chặn lạ vẫn là bị chặn, và danh tính lấy từ phiên đã kiểm.
func TestRulePackagesJSON(t *testing.T) {
	client := &rulePackagesClient{list: []*dev1.RulePackage{
		{
			PackageId: rulePackageID, Name: "windows-co-ban", Title: "Luật Windows cơ bản", Version: "3.0.0", ReleasedAt: at(1), ImportedByName: "nhap",
			ReceivedAt: at(2), State: dev1.RulePackageState_RULE_PACKAGE_STATE_APPLIED, RuleCount: 200, Blocked: dev1.RulePackageBlock_RULE_PACKAGE_BLOCK_KEY_REMOVED,
			AppliedAt: at(3), AppliedByName: "quan-tri", RunningCount: 50,
		},
		{
			PackageId: "p2", Name: "windows-co-ban", Version: "3.1.0", State: dev1.RulePackageState_RULE_PACKAGE_STATE_REJECTED, Blocked: 99,
			Problems: []*dev1.RuleProblem{{RuleKey: "luat-1", Code: "QUERY_INVALID", Detail: "cột 5"}}, ProblemCount: 2000,
		},
	}}
	w := askRulePackages(t, packagesReader, client, http.MethodGet, rulePackagesPath, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"packages":[
		{"package_id":"8f14e45f-ceea-467f-a0f4-5c3b7e1d2a90","name":"windows-co-ban","title":"Luật Windows cơ bản","version":"3.0.0",
			"released_at":"2026-12-30T01:00:00.000Z","imported_by_name":"nhap","received_at":"2026-12-30T02:00:00.000Z","state":"applied","rule_count":200,
			"blocked":"key_removed","problems":[],"problem_count":0,"applied_at":"2026-12-30T03:00:00.000Z","applied_by_name":"quan-tri","running_count":50},
		{"package_id":"p2","name":"windows-co-ban","title":"","version":"3.1.0","released_at":null,"imported_by_name":"","received_at":null,"state":"rejected",
			"rule_count":0,"blocked":"unknown","problems":[{"rule_key":"luat-1","code":"QUERY_INVALID","detail":"cột 5"}],"problem_count":2000,
			"applied_at":null,"applied_by_name":"","running_count":0}]}`, w.Body.String())
	require.Equal(t, "read_only", client.actor.GetRole())
	require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.actor.GetUserId())
	require.Equal(t, 1, client.options, "danh sách nhiều gói bị từ chối vượt trần nhận mặc định của gRPC")

	w = askRulePackages(t, packagesReader, &rulePackagesClient{}, http.MethodGet, rulePackagesPath, "")
	require.Equal(t, http.StatusOK, w.Code)
	require.JSONEq(t, `{"packages":[]}`, w.Body.String())
}

// TestPreviewRulePackageJSON kiểm khuôn của bản xem trước: luật mới không có chế độ trước, luật đang nghỉ kèm chế độ sẽ
// trở về, và luật hết chỗ có dấu riêng.
func TestPreviewRulePackageJSON(t *testing.T) {
	client := &rulePackagesClient{preview: &dev1.PreviewRulePackageResponse{
		Package:      &dev1.RulePackage{PackageId: rulePackageID, Name: "windows-co-ban", Version: "3.1.0", State: dev1.RulePackageState_RULE_PACKAGE_STATE_PENDING_REVIEW},
		PreviewToken: "abc", ReplacesVersion: "3.0.0", Unchanged: 7, DropsVersions: []string{"3.0.1"},
		Changes: []*dev1.RuleChange{
			{Kind: dev1.RuleChangeKind_RULE_CHANGE_KIND_ADDED, RuleKey: "a", RuleId: "r1", Name: "Luật A", Counting: true, ModeAfter: dev1.RuleMode_RULE_MODE_DRAFT, NoSlot: true},
			{Kind: dev1.RuleChangeKind_RULE_CHANGE_KIND_CHANGED, RuleKey: "b", RuleId: "r2", Name: "Luật B", ModeBefore: dev1.RuleMode_RULE_MODE_PAUSED,
				ModeRemembered: dev1.RuleMode_RULE_MODE_ALERT, ModeAfter: dev1.RuleMode_RULE_MODE_TRIAL, RestSkipped: true},
			{Kind: dev1.RuleChangeKind_RULE_CHANGE_KIND_DROPPED, RuleKey: "c", RuleId: "r3", Name: "Luật C", ModeBefore: dev1.RuleMode_RULE_MODE_ALERT, ModeAfter: dev1.RuleMode_RULE_MODE_PAUSED},
		},
	}}
	w := askRulePackages(t, packagesReader, client, http.MethodGet, previewPath, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	body := w.Body.String()
	require.JSONEq(t, `{"package":{"package_id":"8f14e45f-ceea-467f-a0f4-5c3b7e1d2a90","name":"windows-co-ban","title":"","version":"3.1.0","released_at":null,
			"imported_by_name":"","received_at":null,"state":"pending","rule_count":0,"blocked":"none","problems":[],"problem_count":0,"applied_at":null,
			"applied_by_name":"","running_count":0},
		"preview_token":"abc","replaces_version":"3.0.0","unchanged":7,"drops_versions":["3.0.1"],"changes":[
			{"kind":"added","rule_key":"a","rule_id":"r1","name":"Luật A","counting":true,"mode_after":"draft","no_slot":true,"rest_skipped":false},
			{"kind":"changed","rule_key":"b","rule_id":"r2","name":"Luật B","counting":false,"mode_before":"paused","mode_after":"trial","no_slot":false,"mode_remembered":"alert","rest_skipped":true},
			{"kind":"dropped","rule_key":"c","rule_id":"r3","name":"Luật C","counting":false,"mode_before":"alert","mode_after":"paused","no_slot":false,"rest_skipped":false}]}`, body)
	require.Equal(t, rulePackageID, client.id)
	require.Equal(t, 1, client.options)

	client.preview = &dev1.PreviewRulePackageResponse{Package: client.preview.GetPackage()}
	body = askRulePackages(t, packagesReader, client, http.MethodGet, previewPath, "").Body.String()
	require.Contains(t, body, `"changes":[]`)
	require.Contains(t, body, `"drops_versions":[]`)
}

// TestApplyRulePackage: mã xem trước đi nguyên vẹn tới Detection engine, và câu trả lời là gói sau khi áp dụng.
func TestApplyRulePackage(t *testing.T) {
	client := &rulePackagesClient{applied: &dev1.RulePackage{PackageId: rulePackageID, State: dev1.RulePackageState_RULE_PACKAGE_STATE_APPLIED, AppliedByName: "quan-tri"}}
	w := askRulePackages(t, packagesImporter, client, http.MethodPost, applyPath, applyBody)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"package":{"package_id":"`+rulePackageID+`"`)
	require.Contains(t, w.Body.String(), `"state":"applied"`)
	require.Equal(t, []string{rulePackageID, "abc", "administrator"}, []string{client.id, client.token, client.actor.GetRole()})
}

// TestRemoveRulePackage: tình trạng người gỡ đang thấy đi nguyên vẹn tới Detection engine, và câu trả lời là số luật
// vừa bị tạm dừng.
func TestRemoveRulePackage(t *testing.T) {
	for name, state := range map[string]dev1.RulePackageState{
		"pending":  dev1.RulePackageState_RULE_PACKAGE_STATE_PENDING_REVIEW,
		"rejected": dev1.RulePackageState_RULE_PACKAGE_STATE_REJECTED,
		"applied":  dev1.RulePackageState_RULE_PACKAGE_STATE_APPLIED,
	} {
		client := &rulePackagesClient{}
		w := askRulePackages(t, packagesImporter, client, http.MethodPost, removePackagePath, `{"expected_state":"`+name+`"}`)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.JSONEq(t, `{"paused":7}`, w.Body.String())
		require.Equal(t, state, client.seen, name)
		require.Equal(t, []string{rulePackageID, "administrator"}, []string{client.id, client.actor.GetRole()})
	}
}

// TestRulePackageErrors: mỗi lỗi của Detection engine ra đúng mã HTTP và mã ổn định để Console rẽ nhánh; lỗi không rõ là
// 503 và không lộ chi tiết.
func TestRulePackageErrors(t *testing.T) {
	const domain = "detection-engine.edr"
	named := func(code codes.Code, reason string) error {
		return rpcerr.New(code, domain, reason, "chi tiết 10.0.0.9")
	}
	pending := &dev1.RulePackage{State: dev1.RulePackageState_RULE_PACKAGE_STATE_PENDING_REVIEW}
	tests := []struct {
		name   string                             // Tên ca.
		client dev1.RulePackageAdminServiceClient // Detection engine giả; nil là chưa cấu hình.
		status int                                // Mã HTTP phải trả.
		code   string                             // Mã ổn định trong thân.
	}{
		{"không có gói", &rulePackagesClient{err: named(codes.NotFound, "RULE_PACKAGE_NOT_FOUND")}, 404, "RULE_PACKAGE_NOT_FOUND"},
		{"gói đã đổi", &rulePackagesClient{err: named(codes.Aborted, "RULE_PACKAGE_CHANGED")}, 409, "RULE_PACKAGE_CHANGED"},
		{"phải xem lại", &rulePackagesClient{err: named(codes.Aborted, "RULE_PACKAGE_PREVIEW_STALE")}, 409, "RULE_PACKAGE_PREVIEW_STALE"},
		{"khoá đã gỡ", &rulePackagesClient{err: named(codes.FailedPrecondition, "RULE_PACKAGE_KEY_REMOVED")}, 409, "RULE_PACKAGE_KEY_REMOVED"},
		{"không mới hơn", &rulePackagesClient{err: named(codes.FailedPrecondition, "RULE_PACKAGE_NOT_NEWER")}, 409, "RULE_PACKAGE_NOT_NEWER"},
		{"bản này không nhận", &rulePackagesClient{err: named(codes.FailedPrecondition, "RULE_PACKAGE_INVALID")}, 409, "RULE_PACKAGE_INVALID"},
		{"đang xem trước", &rulePackagesClient{err: named(codes.ResourceExhausted, "RULE_PACKAGE_PREVIEW_BUSY")}, 429, "RULE_PACKAGE_PREVIEW_BUSY"},
		{"thiếu phạm vi nhóm", &rulePackagesClient{err: named(codes.PermissionDenied, "FORBIDDEN")}, 403, "FORBIDDEN"},
		{"yêu cầu sai", &rulePackagesClient{err: named(codes.InvalidArgument, "")}, 400, "INVALID_REQUEST"},
		{"mTLS từ chối Gateway", &rulePackagesClient{err: status.Error(codes.PermissionDenied, "10.0.0.9")}, 503, "TEMPORARILY_UNAVAILABLE"},
		{"trần của gRPC", &rulePackagesClient{err: status.Error(codes.ResourceExhausted, "10.0.0.9")}, 503, "TEMPORARILY_UNAVAILABLE"},
		{"hết hạn", &rulePackagesClient{err: status.Error(codes.DeadlineExceeded, "10.0.0.9")}, 503, "TEMPORARILY_UNAVAILABLE"},
		{"dịch vụ đã dừng", &rulePackagesClient{err: status.Error(codes.Unavailable, "10.0.0.9")}, 503, "TEMPORARILY_UNAVAILABLE"},
		{"lỗi không có mã gRPC", &rulePackagesClient{err: errors.New("10.0.0.9")}, 503, "TEMPORARILY_UNAVAILABLE"},
		{"chưa cấu hình địa chỉ", nil, 503, "TEMPORARILY_UNAVAILABLE"},
		{"tình trạng gói chưa biết", &rulePackagesClient{list: []*dev1.RulePackage{{State: 99}}, preview: &dev1.PreviewRulePackageResponse{Package: &dev1.RulePackage{State: 99}},
			applied: &dev1.RulePackage{State: 99}}, 503, "TEMPORARILY_UNAVAILABLE"},
		{"loại thay đổi chưa biết", &rulePackagesClient{list: []*dev1.RulePackage{{}}, preview: &dev1.PreviewRulePackageResponse{Package: pending,
			Changes: []*dev1.RuleChange{{Kind: 99, ModeAfter: dev1.RuleMode_RULE_MODE_TRIAL}}}}, 503, "TEMPORARILY_UNAVAILABLE"},
		{"chế độ sau chưa biết", &rulePackagesClient{list: []*dev1.RulePackage{{}}, preview: &dev1.PreviewRulePackageResponse{Package: pending,
			Changes: []*dev1.RuleChange{{Kind: dev1.RuleChangeKind_RULE_CHANGE_KIND_ADDED, ModeAfter: 99}}}}, 503, "TEMPORARILY_UNAVAILABLE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			answers := []*httptest.ResponseRecorder{
				askRulePackages(t, packagesReader, tt.client, http.MethodGet, rulePackagesPath, ""),
				askRulePackages(t, packagesReader, tt.client, http.MethodGet, previewPath, ""),
				askRulePackages(t, packagesImporter, tt.client, http.MethodPost, applyPath, applyBody),
			}
			// Câu trả lời của lần gỡ chỉ là một số, nên các ca "giá trị chưa biết" không áp dụng cho nó.
			if fake, ok := tt.client.(*rulePackagesClient); !ok || fake.err != nil {
				answers = append(answers, askRulePackages(t, packagesImporter, tt.client, http.MethodPost, removePackagePath, removePackageBody))
			}
			for _, w := range answers {
				require.Equal(t, tt.status, w.Code, w.Body.String())
				require.Contains(t, w.Body.String(), `"`+tt.code+`"`)
				require.NotContains(t, w.Body.String(), "10.0.0.9")
			}
		})
	}
}

// TestRulePackageRoutesRefuseBeforeCalling: yêu cầu sai khuôn là 400, thiếu quyền là 403; cả hai không tới Detection engine.
func TestRulePackageRoutesRefuseBeforeCalling(t *testing.T) {
	client := &rulePackagesClient{}
	tests := []struct {
		name               string    // Tên ca.
		auth               eventAuth // Người gọi.
		method, path, body string    // Yêu cầu.
	}{
		{"danh sách có tham số", packagesReader, http.MethodGet, rulePackagesPath + "?name=x", ""},
		{"xem trước có tham số", packagesReader, http.MethodGet, previewPath + "?x=1", ""},
		{"xem trước ID sai", packagesReader, http.MethodGet, rulePackagesPath + "/khong-phai-uuid/preview", ""},
		{"áp dụng ID sai", packagesImporter, http.MethodPost, rulePackagesPath + "/khong-phai-uuid/apply", applyBody},
		{"áp dụng có tham số", packagesImporter, http.MethodPost, applyPath + "?force=1", applyBody},
		{"áp dụng không có thân", packagesImporter, http.MethodPost, applyPath, ""},
		{"áp dụng thân có trường lạ", packagesImporter, http.MethodPost, applyPath, `{"preview_token":"abc","force":true}`},
		{"áp dụng thân quá lớn", packagesImporter, http.MethodPost, applyPath, `{"preview_token":"` + strings.Repeat("a", 9<<10) + `"}`},
		{"gỡ ID sai", packagesImporter, http.MethodPost, rulePackagesPath + "/khong-phai-uuid/remove", removePackageBody},
		{"gỡ có tham số", packagesImporter, http.MethodPost, removePackagePath + "?force=1", removePackageBody},
		{"gỡ không có thân", packagesImporter, http.MethodPost, removePackagePath, ""},
		{"gỡ thiếu tình trạng", packagesImporter, http.MethodPost, removePackagePath, `{}`},
		{"gỡ tình trạng lạ", packagesImporter, http.MethodPost, removePackagePath, `{"expected_state":"needed"}`},
		{"gỡ thân có trường lạ", packagesImporter, http.MethodPost, removePackagePath, `{"expected_state":"applied","force":true}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := askRulePackages(t, tt.auth, client, tt.method, tt.path, tt.body)
			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		})
	}
	// Quyền đọc không mở được tuyến ghi: Check trả hành động khác hành động của tuyến thì coi là lỗi triển khai.
	require.Equal(t, http.StatusServiceUnavailable, askRulePackages(t, packagesReader, client, http.MethodPost, applyPath, applyBody).Code)
	require.Equal(t, http.StatusServiceUnavailable, askRulePackages(t, packagesReader, client, http.MethodPost, removePackagePath, removePackageBody).Code)
	require.Nil(t, client.actor)
}
