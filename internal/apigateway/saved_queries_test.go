package apigateway_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

const savedID = "0b6c7a2e-5b8e-4f61-9a43-1c2d3e4f5a6b"

// savedSearch giả ba RPC truy vấn đã lưu của Event Search.
type savedSearch struct {
	es.EventSearchServiceClient // Nhúng để các RPC khác vẫn thoả interface.

	listed  *es.ListSavedQueriesRequest
	saved   *es.SaveQueryRequest
	deleted *es.DeleteSavedQueryRequest
	err     error // Lỗi mọi RPC trả thay cho kết quả.
}

// savedSample là một truy vấn của chính người dùng kiểm thử.
func savedSample() *es.SavedQuery {
	return &es.SavedQuery{
		QueryId: savedID, OwnerId: "8767b332-a783-46d3-a8b8-1a2755469109", OwnerName: "an", Name: "Đăng nhập lỗi",
		Query: "status_id = 2", RangeSeconds: 3600, TimeBasis: "event", Version: 3,
		UpdatedAt: timestamppb.New(time.Date(2026, 12, 24, 8, 0, 0, 5_000_000, time.UTC)),
	}
}

func (c *savedSearch) ListSavedQueries(_ context.Context, in *es.ListSavedQueriesRequest, _ ...grpc.CallOption) (*es.ListSavedQueriesResponse, error) {
	c.listed = in
	other := savedSample()
	other.OwnerId, other.OwnerName, other.Shared = "3f0d5a1b-7c2e-4a9d-8b6f-2e1c4d5a6b7c", "binh", true
	return &es.ListSavedQueriesResponse{Items: []*es.SavedQuery{savedSample(), other}, Truncated: true}, c.err
}

func (c *savedSearch) SaveQuery(_ context.Context, in *es.SaveQueryRequest, _ ...grpc.CallOption) (*es.SaveQueryResponse, error) {
	c.saved = in
	return &es.SaveQueryResponse{Saved: savedSample()}, c.err
}

func (c *savedSearch) DeleteSavedQuery(_ context.Context, in *es.DeleteSavedQueryRequest, _ ...grpc.CallOption) (*es.DeleteSavedQueryResponse, error) {
	c.deleted = in
	return &es.DeleteSavedQueryResponse{}, c.err
}

// callSaved dựng Gateway với Identity & Access cho phép action rồi gửi một yêu cầu.
func callSaved(t *testing.T, client es.EventSearchServiceClient, action, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	a := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "soc_analyst", action: action}
	handler, err := apigateway.NewHandler(a, nil, "https://console.test", dist, apigateway.WithEventSearch(client))
	require.NoError(t, err)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

const savedJSON = `{"query_id":"` + savedID + `","owner_name":"an","mine":true,"name":"Đăng nhập lỗi","query":"status_id = 2",
	"range_seconds":3600,"time_basis":"event","shared":false,"version":3,"updated_at":"2026-12-24T08:00:00.005Z"}`

// Danh sách đánh dấu truy vấn của người xem; ba tuyến ghi chuyển đúng mọi trường và lấy
// danh tính từ phiên đã kiểm.
func TestSavedQueryRoutes(t *testing.T) {
	client := &savedSearch{}
	w := callSaved(t, client, "events.read", http.MethodGet, "/api/v1/saved-queries", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	theirs := strings.NewReplacer(`"owner_name":"an","mine":true`, `"owner_name":"binh","mine":false`, `"shared":false`, `"shared":true`).Replace(savedJSON)
	require.JSONEq(t, `{"items":[`+savedJSON+`,`+theirs+`],"truncated":true}`, w.Body.String())
	require.Equal(t, "soc_analyst", client.listed.GetActor().GetRole())

	body := `{"name":"Đăng nhập lỗi","query":"status_id = 2","range_seconds":3600,"time_basis":"event","shared":true}`
	w = callSaved(t, client, "saved_queries.write", http.MethodPost, "/api/v1/saved-queries", body)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.JSONEq(t, savedJSON, w.Body.String())
	require.Empty(t, client.saved.GetQueryId())
	require.Zero(t, client.saved.GetVersion())
	require.Equal(t, "Đăng nhập lỗi", client.saved.GetName())
	require.Equal(t, "status_id = 2", client.saved.GetQuery())
	require.Equal(t, uint32(3600), client.saved.GetRangeSeconds())
	require.Equal(t, "event", client.saved.GetTimeBasis())
	require.True(t, client.saved.GetShared())
	require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.saved.GetActor().GetUserId())

	w = callSaved(t, client, "saved_queries.write", http.MethodPut, "/api/v1/saved-queries/"+savedID,
		`{"version":3,"name":"Mới","query":"status_id = 1","range_seconds":60,"time_basis":"received","shared":false}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, savedID, client.saved.GetQueryId())
	require.Equal(t, uint32(3), client.saved.GetVersion())
	require.Equal(t, "Mới", client.saved.GetName())

	w = callSaved(t, client, "saved_queries.write", http.MethodDelete, "/api/v1/saved-queries/"+savedID+"?version=3", "")
	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	require.Equal(t, savedID, client.deleted.GetQueryId())
	require.Equal(t, uint32(3), client.deleted.GetVersion())
}

// Yêu cầu sai khuôn dừng ở Gateway: không trường lạ, không lưu mới kèm số bản, sửa và
// xoá phải có ID là UUID và số bản.
func TestSavedQueryRoutesRejectMalformedRequests(t *testing.T) {
	body := `{"name":"x","query":"status_id = 2","range_seconds":60,"time_basis":"event","shared":false}`
	for label, request := range map[string][3]string{
		"trường lạ":            {http.MethodPost, "/api/v1/saved-queries", `{"owner_id":"x","name":"x"}`},
		"lưu mới kèm số bản":   {http.MethodPost, "/api/v1/saved-queries", strings.Replace(body, "{", `{"version":1,`, 1)},
		"tham số lạ":           {http.MethodPost, "/api/v1/saved-queries?shared=1", body},
		"ID không phải UUID":   {http.MethodPut, "/api/v1/saved-queries/1", strings.Replace(body, "{", `{"version":1,`, 1)},
		"sửa thiếu số bản":     {http.MethodPut, "/api/v1/saved-queries/" + savedID, body},
		"xoá thiếu số bản":     {http.MethodDelete, "/api/v1/saved-queries/" + savedID, ""},
		"xoá số bản không số":  {http.MethodDelete, "/api/v1/saved-queries/" + savedID + "?version=moi", ""},
		"xoá ID không là UUID": {http.MethodDelete, "/api/v1/saved-queries/1?version=1", ""},
	} {
		client := &savedSearch{}
		w := callSaved(t, client, "saved_queries.write", request[0], request[1], request[2])
		require.Equal(t, http.StatusBadRequest, w.Code, label+": "+w.Body.String())
		require.Nil(t, client.saved, label)
		require.Nil(t, client.deleted, label)
	}
	w := callSaved(t, &savedSearch{}, "events.read", http.MethodGet, "/api/v1/saved-queries?owner=all", "")
	require.Equal(t, http.StatusBadRequest, w.Code)
}

// Mỗi lỗi của Event Search thành một mã HTTP và mã lỗi ổn định mà Console rẽ nhánh theo.
func TestSavedQueryRoutesTranslateErrors(t *testing.T) {
	invalid, err := status.New(codes.InvalidArgument, "sai").WithDetails(
		&errdetails.ErrorInfo{Reason: "EVENT_QUERY_INVALID", Domain: "event-search.edr"},
		&es.QueryProblem{Reason: "FIELD_UNKNOWN", Offset: 0, Length: 3, Message: "không có trường"},
	)
	require.NoError(t, err)
	body := `{"name":"x","query":"abc = 1","range_seconds":60,"time_basis":"event","shared":false}`
	for _, tc := range []struct {
		err  error
		code int
		want string
	}{
		{rpcerr.New(codes.Aborted, "event-search.edr", "SAVED_QUERY_CHANGED", ""), http.StatusConflict, "SAVED_QUERY_CHANGED"},
		{rpcerr.New(codes.AlreadyExists, "event-search.edr", "SAVED_QUERY_NAME_TAKEN", ""), http.StatusConflict, "SAVED_QUERY_NAME_TAKEN"},
		{rpcerr.New(codes.FailedPrecondition, "event-search.edr", "SAVED_QUERY_LIMIT", ""), http.StatusConflict, "SAVED_QUERY_LIMIT"},
		{status.Error(codes.PermissionDenied, ""), http.StatusForbidden, "FORBIDDEN"},
		{status.Error(codes.NotFound, ""), http.StatusNotFound, "NOT_FOUND"},
		{status.Error(codes.InvalidArgument, ""), http.StatusBadRequest, "INVALID_REQUEST"},
		{status.Error(codes.Unavailable, ""), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{invalid.Err(), http.StatusBadRequest, "EVENT_QUERY_INVALID"},
	} {
		w := callSaved(t, &savedSearch{err: tc.err}, "saved_queries.write", http.MethodPost, "/api/v1/saved-queries", body)
		require.Equal(t, tc.code, w.Code, tc.want+": "+w.Body.String())
		require.Contains(t, w.Body.String(), `"`+tc.want+`"`)
	}
	w := callSaved(t, nil, "saved_queries.write", http.MethodPost, "/api/v1/saved-queries", body)
	require.Equal(t, http.StatusServiceUnavailable, w.Code, w.Body.String())
}
