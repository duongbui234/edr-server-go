package apigateway_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// contentClient là phần phát hành bộ nhận diện giả của Agent Management: ghi lại yêu cầu gần nhất rồi trả câu đã đặt.
type contentClient struct {
	am.AgentContentServiceClient                                 // Nhúng để các RPC thêm sau vẫn thoả interface.
	in                           proto.Message                   // nil là Gateway chưa gọi.
	rollout                      *am.ContentRollout              // Trả cho tình hình và hai nút.
	releases                     *am.ListContentReleasesResponse // Trả cho lịch sử.
	loads                        *am.ListContentLoadsResponse    // Trả cho danh sách Máy.
	err                          error                           // Khác nil thì mọi lời gọi trả lỗi này.
}

func (c *contentClient) GetContentRollout(_ context.Context, in *am.GetContentRolloutRequest, _ ...grpc.CallOption) (*am.GetContentRolloutResponse, error) {
	c.in = in
	if c.err != nil {
		return nil, c.err
	}
	return &am.GetContentRolloutResponse{Rollout: c.rollout}, nil
}

func (c *contentClient) ListContentReleases(_ context.Context, in *am.ListContentReleasesRequest, _ ...grpc.CallOption) (*am.ListContentReleasesResponse, error) {
	c.in = in
	return c.releases, c.err
}

func (c *contentClient) ListContentLoads(_ context.Context, in *am.ListContentLoadsRequest, _ ...grpc.CallOption) (*am.ListContentLoadsResponse, error) {
	c.in = in
	return c.loads, c.err
}

func (c *contentClient) StartContentRelease(_ context.Context, in *am.StartContentReleaseRequest, _ ...grpc.CallOption) (*am.StartContentReleaseResponse, error) {
	c.in = in
	if c.err != nil {
		return nil, c.err
	}
	return &am.StartContentReleaseResponse{Rollout: c.rollout}, nil
}

func (c *contentClient) ReleaseContentNow(_ context.Context, in *am.ReleaseContentNowRequest, _ ...grpc.CallOption) (*am.ReleaseContentNowResponse, error) {
	c.in = in
	if c.err != nil {
		return nil, c.err
	}
	return &am.ReleaseContentNowResponse{Rollout: c.rollout}, nil
}

func (c *contentClient) ContinueContentTrial(_ context.Context, in *am.ContinueContentTrialRequest, _ ...grpc.CallOption) (*am.ContinueContentTrialResponse, error) {
	c.in = in
	if c.err != nil {
		return nil, c.err
	}
	return &am.ContinueContentTrialResponse{Rollout: c.rollout}, nil
}

func (c *contentClient) DropContentTrial(_ context.Context, in *am.DropContentTrialRequest, _ ...grpc.CallOption) (*am.DropContentTrialResponse, error) {
	c.in = in
	if c.err != nil {
		return nil, c.err
	}
	return &am.DropContentTrialResponse{Rollout: c.rollout}, nil
}

func (c *contentClient) SetContentTrial(_ context.Context, in *am.SetContentTrialRequest, _ ...grpc.CallOption) (*am.SetContentTrialResponse, error) {
	c.in = in
	if c.err != nil {
		return nil, c.err
	}
	return &am.SetContentTrialResponse{Rollout: c.rollout}, nil
}

// contentDo gửi một yêu cầu tới Gateway nối với client, bằng danh tính Administrator được phép làm action. client nil là chưa
// gắn phần phát hành.
func contentDo(t *testing.T, client am.AgentContentServiceClient, method, path, action, body string) *httptest.ResponseRecorder {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	auth := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "administrator", action: action}
	var options []apigateway.Option
	if client != nil {
		options = append(options, apigateway.WithContentRollout(client))
	}
	handler, err := apigateway.NewHandler(auth, nil, "https://console.test", dist, options...)
	require.NoError(t, err)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

const (
	rolloutPath        = "/api/v1/content-rollout"
	releasePath        = rolloutPath + "/release"
	releaseNowPath     = rolloutPath + "/release-now"
	trialPath          = rolloutPath + "/trial"
	releasesPath       = "/api/v1/content-releases"
	sampleRelease      = "4b7e2c19-8d35-4f06-a1c2-9e0d6b3f5a78"
	releaseMachinePath = releasesPath + "/" + sampleRelease + "/machines"
)

// Tình hình mẫu và JSON mà Web Console phải nhận cho nó. Hai phía viết riêng, nên đổi tên trường ở một phía là test hỏng.
var (
	contentAt     = time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	sampleRollout = &am.ContentRollout{
		Revision: 12, TrialHours: 24, TrialGroup: &am.GroupRef{OutsideScope: true},
		TrialGroupMachines: 10, NewestVersion: "3.0.0", NewestImportedAt: timestamppb.New(contentAt), ImportOverdue: true,
		Trial: &am.ContentRelease{
			ReleaseId: sampleRelease, Version: "3.0.0", Origin: "release", Stage: "trial", Available: true,
			StartedAt: timestamppb.New(contentAt), StartedByName: "lan", TrialGroup: &am.GroupRef{GroupId: sampleGroup, Name: "Kế toán"}, TrialHours: 24,
			ClockFrom: timestamppb.New(contentAt.Add(time.Hour)), ReleaseDueAt: timestamppb.New(contentAt.Add(25 * time.Hour)),
			Machines: 5, Loaded: 3, Failed: 1, NotRetrying: 1,
			Silent: 2, WaitingFor: "machines", UnreviewedFailures: 1, UnreviewedFiles: 7, UnreviewedLost: 1, QuarantinedFiles: 7,
		},
		Released: &am.ContentRelease{
			ReleaseId: sampleRelease, Version: "2.0.0", Origin: "release_now", Stage: "released",
			StartedAt: timestamppb.New(contentAt), StartedByName: "lan", Reason: "Mẫu mới đang lan nhanh", ReleasedAt: timestamppb.New(contentAt),
			PausedReason: "manual", PausedAt: timestamppb.New(contentAt.Add(time.Hour)), Bad: true,
		},
	}
)

const sampleRolloutBody = `{"revision":12,"trial_hours":24,"trial_group_machines":10,"newest_version":"3.0.0","newest_imported_at":"2026-12-30T08:00:00Z","import_overdue":true,"trial_group":{"group_id":null,"name":null,"outside_scope":true},"previous":null,
	"trial":{"release_id":"` + sampleRelease + `","version":"3.0.0","origin":"release","stage":"trial","available":true,"started_at":"2026-12-30T08:00:00Z",
		"started_by_name":"lan","reason":null,"trial_group":{"group_id":"` + sampleGroup + `","name":"Kế toán","outside_scope":false},"trial_hours":24,
		"clock_from":"2026-12-30T09:00:00Z","release_due_at":"2026-12-31T09:00:00Z","hold_due_at":null,"held_reason":null,"held_at":null,"paused_reason":null,"paused_at":null,
		"released_at":null,"ended_reason":null,"ended_at":null,"ended_note":null,"bad":false,"machines":5,"loaded":3,"failed":1,"not_retrying":1,
		"silent":2,"waiting_for":"machines","unreviewed_failures":1,"unreviewed_files":7,"unreviewed_lost":1,"quarantined_files":7},
	"released":{"release_id":"` + sampleRelease + `","version":"2.0.0","origin":"release_now","stage":"released","available":false,"started_at":"2026-12-30T08:00:00Z",
		"started_by_name":"lan","reason":"Mẫu mới đang lan nhanh","trial_group":null,"trial_hours":0,"clock_from":null,"release_due_at":null,"hold_due_at":null,
		"held_reason":null,"held_at":null,"paused_reason":"manual","paused_at":"2026-12-30T09:00:00Z","released_at":"2026-12-30T08:00:00Z",
		"ended_reason":null,"ended_at":null,"ended_note":null,"bad":true,"machines":0,"loaded":0,"failed":0,"not_retrying":0,
		"silent":0,"waiting_for":null,"unreviewed_failures":0,"unreviewed_files":0,"unreviewed_lost":0,"quarantined_files":0}}`

// TestContentRolloutJSON: tuyến đọc và hai nút trả cùng một tình hình, đủ mọi trường, và yêu cầu tới Agent Management nguyên
// vẹn (06.20 mục 25.3). Lý do Phát hành ngay được bỏ khoảng trắng hai đầu.
func TestContentRolloutJSON(t *testing.T) {
	client := &contentClient{rollout: sampleRollout}
	for _, tt := range []struct {
		name, method, path, action, body string
		want                             proto.Message
	}{
		{"xem", http.MethodGet, rolloutPath, "packages.read", "", &am.GetContentRolloutRequest{Actor: policyActor()}},
		{"Phát hành", http.MethodPost, releasePath, "packages.write", `{"version":"3.0.0","revision":0}`,
			&am.StartContentReleaseRequest{Actor: policyActor(), Version: "3.0.0"}},
		{"Phát hành bản từng lỗi", http.MethodPost, releasePath, "packages.write", `{"version":"3.0.0","revision":11,"confirm_bad":true}`,
			&am.StartContentReleaseRequest{Actor: policyActor(), Version: "3.0.0", Revision: 11, ConfirmBad: true}},
		{"Phát hành ngay", http.MethodPost, releaseNowPath, "packages.write", `{"version":"3.0.0","revision":11,"reason":"  Mẫu mới đang lan nhanh "}`,
			&am.ReleaseContentNowRequest{Actor: policyActor(), Version: "3.0.0", Revision: 11, Reason: "Mẫu mới đang lan nhanh"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := contentDo(t, client, tt.method, tt.path, tt.action, tt.body)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			require.True(t, proto.Equal(tt.want, client.in), "%v", client.in)
			require.JSONEq(t, sampleRolloutBody, w.Body.String())
		})
	}
	w := contentDo(t, &contentClient{rollout: &am.ContentRollout{TrialHours: 24}}, http.MethodGet, rolloutPath, "packages.read", "")
	require.JSONEq(t, `{"revision":0,"trial":null,"released":null,"previous":null,"trial_group":null,"trial_hours":24,
		"trial_group_machines":0,"newest_version":null,"newest_imported_at":null,"import_overdue":false}`, w.Body.String(), "chưa phát hành lần nào")
}

// TestContentReleaseListsJSON: lịch sử và danh sách Máy phân trang, giữ nguyên bộ lọc, trang rỗng là mảng rỗng, và chỉ có con
// số cho Máy ngoài phạm vi (06.20 mục 25.3; mục 36, ca 73).
func TestContentReleaseListsJSON(t *testing.T) {
	client := &contentClient{
		releases: &am.ListContentReleasesResponse{NextCursor: "sau", Items: []*am.ContentRelease{{
			Version: "1.0.0", Stage: "ended", EndedReason: "replaced", EndedAt: timestamppb.New(contentAt), EndedNote: "Báo nhầm",
		}}},
		loads: &am.ListContentLoadsResponse{NextCursor: "sau", OutsideScope: 3, Items: []*am.ContentLoad{
			{MachineId: sampleMachineID, Hostname: "KT-05", Group: &am.GroupRef{GroupId: sampleGroup, Name: "Kế toán"}, State: "failed",
				Failure: "crash", Detail: "<b>chết ba lần</b>", ChangedAt: timestamppb.New(contentAt), Gone: true, Crashes: 2, QuarantinedFiles: 3},
			{MachineId: sampleMachineID, Hostname: "KT-07", State: "silent", UnsureReason: "silent", ReportedAt: timestamppb.New(contentAt)},
			{MachineId: sampleMachineID, Hostname: "KT-06", State: "loading"},
		}},
	}
	w := contentDo(t, client, http.MethodGet, releasesPath+"?limit=1&cursor=truoc", "packages.read", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.True(t, proto.Equal(&am.ListContentReleasesRequest{Actor: policyActor(), Limit: 1, Cursor: "truoc"}, client.in), "%v", client.in)
	var page struct {
		Items      []map[string]any `json:"items"`
		NextCursor string           `json:"next_cursor"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
	require.Equal(t, "sau", page.NextCursor)
	require.Len(t, page.Items, 1)
	require.Equal(t, "replaced", page.Items[0]["ended_reason"])
	require.Equal(t, "Báo nhầm", page.Items[0]["ended_note"])

	w = contentDo(t, client, http.MethodGet, releaseMachinePath+"?state=failed&limit=2", "packages.read", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.True(t, proto.Equal(&am.ListContentLoadsRequest{Actor: policyActor(), ReleaseId: sampleRelease, State: "failed", Limit: 2}, client.in), "%v", client.in)
	require.JSONEq(t, `{"next_cursor":"sau","outside_scope":3,"items":[
		{"machine_id":"`+sampleMachineID+`","hostname":"KT-05","group":{"group_id":"`+sampleGroup+`","name":"Kế toán","outside_scope":false},
			"state":"failed","failure":"crash","detail":"<b>chết ba lần</b>","changed_at":"2026-12-30T08:00:00Z","gone":true,"crashes":2,"quarantined_files":3,"unsure_reason":null,"reported_at":null},
		{"machine_id":"`+sampleMachineID+`","hostname":"KT-07","group":null,"state":"silent","failure":null,"detail":null,"changed_at":null,"gone":false,"crashes":0,
			"quarantined_files":0,"unsure_reason":"silent","reported_at":"2026-12-30T08:00:00Z"},
		{"machine_id":"`+sampleMachineID+`","hostname":"KT-06","group":null,"state":"loading","failure":null,"detail":null,"changed_at":null,"gone":false,"crashes":0,"quarantined_files":0,"unsure_reason":null,"reported_at":null}]}`,
		w.Body.String())

	empty := &contentClient{releases: &am.ListContentReleasesResponse{}, loads: &am.ListContentLoadsResponse{}}
	require.JSONEq(t, `{"items":[],"next_cursor":null}`, contentDo(t, empty, http.MethodGet, releasesPath, "packages.read", "").Body.String())
	require.JSONEq(t, `{"items":[],"next_cursor":null,"outside_scope":0}`, contentDo(t, empty, http.MethodGet, releaseMachinePath, "packages.read", "").Body.String())
}

// TestContentRequestsStopAtTheGateway: yêu cầu sai khuôn là 400 và không tới Agent Management; lý do Phát hành ngay phải đủ
// 10–500 ký tự; chưa gắn client là 503.
func TestContentRequestsStopAtTheGateway(t *testing.T) {
	const good = `"version":"3.0.0","revision":1`
	client := &contentClient{rollout: sampleRollout}
	for name, tt := range map[string]struct{ method, path, action, body string }{
		"xem kèm tham số lạ":      {http.MethodGet, rolloutPath + "?x=1", "packages.read", ""},
		"lịch sử với limit 0":     {http.MethodGet, releasesPath + "?limit=0", "packages.read", ""},
		"mã phát hành sai khuôn":  {http.MethodGet, releasesPath + "/1/machines", "packages.read", ""},
		"bộ lọc lạ":               {http.MethodGet, releaseMachinePath + "?group=1", "packages.read", ""},
		"thiếu revision":          {http.MethodPost, releasePath, "packages.write", `{"version":"3.0.0"}`},
		"trường lạ":               {http.MethodPost, releasePath, "packages.write", `{` + good + `,"force":true}`},
		"thân rỗng":               {http.MethodPost, releasePath, "packages.write", ""},
		"lý do ở nút Phát hành":   {http.MethodPost, releasePath, "packages.write", `{` + good + `,"reason":"Mẫu mới đang lan nhanh"}`},
		"Phát hành ngay thiếu gì": {http.MethodPost, releaseNowPath, "packages.write", `{"version":"3.0.0","reason":"Mẫu mới đang lan nhanh"}`},
		"không có lý do":          {http.MethodPost, releaseNowPath, "packages.write", `{` + good + `}`},
		"lý do 9 ký tự":           {http.MethodPost, releaseNowPath, "packages.write", `{` + good + `,"reason":"   chín ký t     "}`},
		"lý do 501 ký tự":         {http.MethodPost, releaseNowPath, "packages.write", `{` + good + `,"reason":"` + strings.Repeat("ẩ", 501) + `"}`},
		"thử thiếu revision":      {http.MethodPut, trialPath, "packages.write", `{"group_id":"","hours":4}`},
		"thử thiếu nhóm":          {http.MethodPut, trialPath, "packages.write", `{"hours":4,"revision":1}`},
		"thử với nhóm sai khuôn":  {http.MethodPut, trialPath, "packages.write", `{"group_id":"1","hours":4,"revision":1}`},
	} {
		t.Run(name, func(t *testing.T) {
			client.in = nil
			requireCommandError(t, contentDo(t, client, tt.method, tt.path, tt.action, tt.body), http.StatusBadRequest, "INVALID_REQUEST")
			require.Nil(t, client.in)
		})
	}
	longest := `{` + good + `,"reason":"` + strings.Repeat("ẩ", 500) + `"}`
	require.Equal(t, http.StatusOK, contentDo(t, client, http.MethodPost, releaseNowPath, "packages.write", longest).Code)
	for _, path := range []string{rolloutPath, releasesPath, releaseMachinePath} {
		requireCommandError(t, contentDo(t, nil, http.MethodGet, path, "packages.read", ""), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")
	}
	requireCommandError(t, contentDo(t, &contentClient{}, http.MethodGet, rolloutPath, "packages.read", ""), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")
}

// TestSetContentTrialRoute: nút Chọn nhóm thử chuyển nguyên yêu cầu, trả tình hình mới, và nói rõ thứ không tìm thấy là nhóm.
func TestSetContentTrialRoute(t *testing.T) {
	client := &contentClient{rollout: sampleRollout}
	w := contentDo(t, client, http.MethodPut, trialPath, "packages.write", `{"group_id":"`+sampleGroup+`","hours":72,"revision":12}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, sampleRolloutBody, w.Body.String())
	in, ok := client.in.(*am.SetContentTrialRequest)
	require.True(t, ok)
	require.Equal(t, []any{sampleGroup, uint32(72), int64(12)}, []any{in.GetGroupId(), in.GetHours(), in.GetRevision()})
	missing := &contentClient{err: rpcerr.New(codes.NotFound, "agentmanagement.edr", "NOT_FOUND", "bí mật")}
	w = contentDo(t, missing, http.MethodPut, trialPath, "packages.write", `{"group_id":"","hours":4,"revision":1}`)
	requireCommandError(t, w, http.StatusNotFound, "NOT_FOUND")
	require.Contains(t, w.Body.String(), "Không tìm thấy nhóm")
}

// TestContentRefusals: mỗi lý do từ chối ra đúng mã HTTP và câu của nó, còn lỗi lạ là 503 không lộ chi tiết (06.20 mục 25.3).
func TestContentRefusals(t *testing.T) {
	for _, tt := range []struct {
		code    codes.Code
		reason  string
		status  int
		want    string // Mã trong JSON.
		message string // Một phần của câu người dùng đọc.
	}{
		{codes.FailedPrecondition, "ROLLOUT_CHANGED", http.StatusConflict, "ROLLOUT_CHANGED", "Tình hình vừa đổi, xem lại rồi bấm"},
		{codes.FailedPrecondition, "CONTENT_UNAVAILABLE", http.StatusConflict, "CONTENT_UNAVAILABLE", "không còn trong kho"},
		{codes.FailedPrecondition, "RELEASE_NOT_NEWER", http.StatusConflict, "RELEASE_NOT_NEWER", "không cao hơn"},
		{codes.FailedPrecondition, "RELEASE_MARKED_BAD", http.StatusConflict, "RELEASE_MARKED_BAD", "từng bị đánh dấu lỗi"},
		{codes.FailedPrecondition, "RELEASE_ENDED", http.StatusConflict, "RELEASE_ENDED", "không còn ở trạng thái đó"},
		{codes.FailedPrecondition, "TRIAL_GROUP_GONE", http.StatusConflict, "TRIAL_GROUP_GONE", "vừa bị xoá"},
		{codes.NotFound, "NOT_FOUND", http.StatusNotFound, "NOT_FOUND", "Không tìm thấy lần phát hành"},
		{codes.PermissionDenied, "FORBIDDEN", http.StatusForbidden, "FORBIDDEN", ""},
		{codes.InvalidArgument, "INVALID_REQUEST", http.StatusBadRequest, "INVALID_REQUEST", ""},
		{codes.FailedPrecondition, "LATER_REASON", http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE", ""},
		{codes.Unavailable, "", http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE", ""},
	} {
		t.Run(tt.reason, func(t *testing.T) {
			client := &contentClient{err: rpcerr.New(tt.code, "agentmanagement.edr", tt.reason, "bí mật")}
			w := contentDo(t, client, http.MethodPost, releasePath, "packages.write", `{"version":"3.0.0","revision":1}`)
			requireCommandError(t, w, tt.status, tt.want)
			require.Contains(t, w.Body.String(), tt.message)
			requireCommandError(t, contentDo(t, client, http.MethodGet, releaseMachinePath, "packages.read", ""), tt.status, tt.want)
		})
	}
}

// TestContentTrialDecisionRoutes: hai nút của bản đang thử đi đúng đường dẫn mà Console gọi, chuyển nguyên yêu cầu, và thiếu một
// trong ba số người bấm đã thấy thì không tới Agent Management (06.20 mục 25.3, 26.5).
func TestContentTrialDecisionRoutes(t *testing.T) {
	continuePath, dropPath := releasesPath+"/"+sampleRelease+"/continue", releasesPath+"/"+sampleRelease+"/drop"
	client := &contentClient{rollout: sampleRollout}
	for _, tt := range []struct {
		name, path, body string
		want             proto.Message
	}{
		{"Cho đi tiếp", continuePath, `{"revision":12,"failures_seen":1,"files_seen":7,"lost_seen":0}`,
			&am.ContinueContentTrialRequest{Actor: policyActor(), ReleaseId: sampleRelease, Revision: 12, FailuresSeen: 1, FilesSeen: 7}},
		{"Bỏ, không ghi lời", dropPath, `{"revision":12}`,
			&am.DropContentTrialRequest{Actor: policyActor(), ReleaseId: sampleRelease, Revision: 12}},
		{"Bỏ kèm lời", dropPath, `{"revision":12,"reason":"  Bắt nhầm  "}`,
			&am.DropContentTrialRequest{Actor: policyActor(), ReleaseId: sampleRelease, Revision: 12, Reason: "Bắt nhầm"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := contentDo(t, client, http.MethodPost, tt.path, "packages.write", tt.body)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			require.True(t, proto.Equal(tt.want, client.in), "%v", client.in)
			require.JSONEq(t, sampleRolloutBody, w.Body.String())
		})
	}
	for name, tt := range map[string]struct{ path, body string }{
		"thiếu số lỗi":      {continuePath, `{"revision":1,"files_seen":0,"lost_seen":0}`},
		"thiếu số tệp":      {continuePath, `{"revision":1,"failures_seen":0,"lost_seen":0}`},
		"thiếu số Máy mất":  {continuePath, `{"revision":1,"failures_seen":0,"files_seen":0}`},
		"số âm":             {continuePath, `{"revision":1,"failures_seen":-1,"files_seen":0,"lost_seen":0}`},
		"mã sai khuôn":      {releasesPath + "/1/continue", `{"revision":1,"failures_seen":0,"files_seen":0,"lost_seen":0}`},
		"Bỏ thiếu revision": {dropPath, `{}`},
		"lời dài 501 ký tự": {dropPath, `{"revision":1,"reason":"` + strings.Repeat("ẩ", 501) + `"}`},
		"lời có xuống dòng": {dropPath, `{"revision":1,"reason":"a\nb"}`},
	} {
		t.Run(name, func(t *testing.T) {
			client.in = nil
			requireCommandError(t, contentDo(t, client, http.MethodPost, tt.path, "packages.write", tt.body), http.StatusBadRequest, "INVALID_REQUEST")
			require.Nil(t, client.in)
		})
	}
}

func (c *contentClient) PauseContentRelease(_ context.Context, in *am.PauseContentReleaseRequest, _ ...grpc.CallOption) (*am.PauseContentReleaseResponse, error) {
	c.in = in
	if c.err != nil {
		return nil, c.err
	}
	return &am.PauseContentReleaseResponse{Rollout: c.rollout}, nil
}

func (c *contentClient) ResumeContentRelease(_ context.Context, in *am.ResumeContentReleaseRequest, _ ...grpc.CallOption) (*am.ResumeContentReleaseResponse, error) {
	c.in = in
	if c.err != nil {
		return nil, c.err
	}
	return &am.ResumeContentReleaseResponse{Rollout: c.rollout}, nil
}

func (c *contentClient) ReturnToPreviousContent(_ context.Context, in *am.ReturnToPreviousContentRequest, _ ...grpc.CallOption) (*am.ReturnToPreviousContentResponse, error) {
	c.in = in
	if c.err != nil {
		return nil, c.err
	}
	return &am.ReturnToPreviousContentResponse{Rollout: c.rollout}, nil
}

// TestContentPauseResumeReturnRoutes: ba nút của một bản đã ra Máy đi đúng đường và phương thức mà Console gọi, chuyển nguyên yêu
// cầu; thân sai thì không tới Agent Management (06.20 mục 25.3, 27.2).
func TestContentPauseResumeReturnRoutes(t *testing.T) {
	base := releasesPath + "/" + sampleRelease
	client := &contentClient{rollout: sampleRollout}
	for _, tt := range []struct {
		name, path, body string
		want             proto.Message
	}{
		{"Tạm dừng không gửi revision", base + "/pause", `{}`,
			&am.PauseContentReleaseRequest{Actor: policyActor(), ReleaseId: sampleRelease}},
		{"Chạy tiếp", base + "/resume", `{"revision":12}`,
			&am.ResumeContentReleaseRequest{Actor: policyActor(), ReleaseId: sampleRelease, Revision: 12}},
		{"Quay lại", base + "/return", `{"revision":12,"reason":"  Bắt nhầm phần mềm kế toán  "}`,
			&am.ReturnToPreviousContentRequest{Actor: policyActor(), ReleaseId: sampleRelease, Revision: 12, Reason: "Bắt nhầm phần mềm kế toán"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := contentDo(t, client, http.MethodPost, tt.path, "packages.write", tt.body)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			require.True(t, proto.Equal(tt.want, client.in), "%v", client.in)
			require.JSONEq(t, sampleRolloutBody, w.Body.String())
		})
	}
	for name, tt := range map[string]struct{ path, body string }{
		"Tạm dừng kèm trường lạ": {base + "/pause", `{"revision":1}`},
		"mã sai khuôn":           {releasesPath + "/1/pause", `{}`},
		"Chạy tiếp thiếu":        {base + "/resume", `{}`},
		"Quay lại thiếu":         {base + "/return", `{"reason":"Bắt nhầm phần mềm kế toán"}`},
		"Quay lại không lý do":   {base + "/return", `{"revision":1}`},
		"lý do ngắn":             {base + "/return", `{"revision":1,"reason":"ngắn"}`},
	} {
		t.Run(name, func(t *testing.T) {
			client.in = nil
			requireCommandError(t, contentDo(t, client, http.MethodPost, tt.path, "packages.write", tt.body), http.StatusBadRequest, "INVALID_REQUEST")
			require.Nil(t, client.in)
		})
	}
	refused := &contentClient{err: rpcerr.New(codes.FailedPrecondition, "agentmanagement.edr", "NO_PREVIOUS_CONTENT", "bí mật")}
	w := contentDo(t, refused, http.MethodPost, base+"/return", "packages.write", `{"revision":1,"reason":"Bắt nhầm phần mềm kế toán"}`)
	requireCommandError(t, w, http.StatusConflict, "NO_PREVIOUS_CONTENT")
}
