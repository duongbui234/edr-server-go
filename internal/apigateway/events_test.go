package apigateway_test

import (
	"context"
	"errors"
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

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Các RPC giả chỉ cấp danh tính và ảnh chụp synthetic cho lượt HTTPS kiểm thử.
//
// eventAuth giả Identity & Access: Check trả đúng quyết định và danh tính
// mà test đặt sẵn, không kiểm phiên thật.
type eventAuth struct {
	iam.IdentityAccessServiceClient                   // Nhúng để các RPC khác (không dùng) vẫn thoả interface.
	decision                        iam.CheckDecision // Quyết định Check trả về (cho phép, từ chối...).
	role                            string            // Vai trò của danh tính đã kiểm.
	action                          string            // Hành động ghi vào danh tính; rỗng là events.read.
	all                             bool              // true: phạm vi mọi nhóm; false: một nhóm kiểm thử cố định.
}

// Check trả danh tính của một người dùng kiểm thử cố định, cùng IP của phiên
// gửi lên, để Gateway chuyển tiếp sang Event Search. Không bao giờ trả lỗi.
func (a eventAuth) Check(_ context.Context, in *iam.CheckRequest, _ ...grpc.CallOption) (*iam.CheckResponse, error) {
	s := in.GetSession()
	action := a.action
	if action == "" {
		action = "events.read"
	}
	var groups []string
	if !a.all {
		groups = []string{"fa20ef1f-b339-4a30-a6bf-674c8416b2e2"} // Nhóm kiểm thử được IAM cấp.
	}
	return &iam.CheckResponse{Decision: a.decision, Identity: &iam.CheckedIdentity{
		UserId: "8767b332-a783-46d3-a8b8-1a2755469109", Role: a.role,
		Ip: s.GetIp(), Action: action,
		AllGroups: a.all, GroupIds: groups,
	}}, nil
}

// holdClient giả Agent Management cho ảnh chụp phạm vi chặn của tuyến đọc.
type holdClient struct {
	am.AgentAdministrationServiceClient                            // Nhúng để các RPC khác vẫn thoả interface.
	response                            *am.GetUplinkHoldsResponse // Ảnh chụp trả về (hoàn tất hay thiếu dấu hoàn tất).
	err                                 error                      // Lỗi trả về thay cho ảnh chụp, nếu có.
	calls                               int                        // Số lần Gateway gọi, để test biết Gateway dừng trước bước này.
}

// GetUplinkHolds đếm lượt gọi rồi trả response và err đã đặt.
func (c *holdClient) GetUplinkHolds(context.Context, *am.GetUplinkHoldsRequest, ...grpc.CallOption) (*am.GetUplinkHoldsResponse, error) {
	c.calls++
	return c.response, c.err
}

// eventClient giả Event Search: ghi lại yêu cầu cuối để test kiểm Gateway
// chuyển đúng actor và ảnh chụp.
type eventClient struct {
	es.EventSearchServiceClient                       // Nhúng để các RPC khác vẫn thoả interface.
	last                        *es.ReadEventsRequest // Yêu cầu ReadEvents gần nhất; nil là Gateway chưa gọi.

	searched  *es.SearchEventsRequest  // Yêu cầu SearchEvents gần nhất.
	found     *es.SearchEventsResponse // Phản hồi SearchEvents soạn sẵn.
	searchErr error                    // Lỗi SearchEvents trả thay cho found.

	treed   *es.GetProcessTreeRequest  // Yêu cầu GetProcessTree gần nhất.
	tree    *es.GetProcessTreeResponse // Cây soạn sẵn.
	treeErr error                      // Lỗi GetProcessTree trả thay cho tree.
}

// GetProcessTree lưu req vào treed rồi trả tree hoặc treeErr.
func (c *eventClient) GetProcessTree(_ context.Context, req *es.GetProcessTreeRequest, _ ...grpc.CallOption) (*es.GetProcessTreeResponse, error) {
	c.treed = req
	return c.tree, c.treeErr
}

// SearchEvents lưu req vào searched rồi trả found hoặc searchErr.
func (c *eventClient) SearchEvents(_ context.Context, req *es.SearchEventsRequest, _ ...grpc.CallOption) (*es.SearchEventsResponse, error) {
	c.searched = req
	return c.found, c.searchErr
}

// ReadEvents lưu req vào last rồi trả một trang rỗng, không lỗi.
func (c *eventClient) ReadEvents(_ context.Context, req *es.ReadEventsRequest, _ ...grpc.CallOption) (*es.ReadEventsResponse, error) {
	c.last = req
	return &es.ReadEventsResponse{}, nil // Kho synthetic trả một trang rỗng.
}

// TestEventReadsRequireFreshCompleteHolds đi qua HTTP để kiểm thứ tự Check,
// GetUplinkHolds và truy vấn kho, gồm phiên bị từ chối và thiếu dấu hoàn tất.
func TestEventReadsRequireFreshCompleteHolds(t *testing.T) {
	for _, role := range []string{"administrator", "soc_analyst", "read_only"} {
		t.Run(role, func(t *testing.T) {
			dist := t.TempDir()
			writeConsoleIndex(t, dist)
			h := &holdClient{response: &am.GetUplinkHoldsResponse{Complete: true}}
			esClient := &eventClient{}
			a := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: role}
			handler, err := apigateway.NewHandler(a, h, "https://console.test", dist, apigateway.WithEventSearch(esClient))
			require.NoError(t, err)
			get := func(path string) *httptest.ResponseRecorder {
				w := httptest.NewRecorder()
				r := httptest.NewRequest(http.MethodGet, path, nil)
				r.Header.Set("X-User-Role", "forged")
				handler.ServeHTTP(w, r)
				return w
			}
			w := get("/api/v1/events?limit=1")
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			require.JSONEq(t, `{"items":[],"next_cursor":null}`, w.Body.String())
			require.Equal(t, role, esClient.last.GetActor().GetRole())
			require.False(t, esClient.last.GetActor().GetAllGroups())
			require.Equal(t, uint32(1), esClient.last.GetFilters().GetLimit())
			require.Equal(t, 1, h.calls)

			esClient.last = nil
			h.response = &am.GetUplinkHoldsResponse{}
			w = get("/api/v1/events?limit=1&cursor=another-page")
			require.Equal(t, http.StatusServiceUnavailable, w.Code, w.Body.String())
			require.NotContains(t, w.Body.String(), "items")
			require.Nil(t, esClient.last)
			require.Equal(t, 2, h.calls)
			h.err = errors.New("lỗi kết nối synthetic")
			w = get("/api/v1/events/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
			require.Equal(t, http.StatusServiceUnavailable, w.Code, w.Body.String())
			require.Equal(t, 3, h.calls)
			require.Nil(t, esClient.last)

			for decision, code := range map[iam.CheckDecision]int{
				iam.CheckDecision_CHECK_DECISION_SESSION_INVALID: http.StatusUnauthorized,
				iam.CheckDecision_CHECK_DECISION_CSRF_INVALID:    http.StatusForbidden,
			} {
				a.decision = decision
				denied, err := apigateway.NewHandler(a, h, "https://console.test", dist, apigateway.WithEventSearch(esClient))
				require.NoError(t, err)
				w = httptest.NewRecorder()
				denied.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/events", nil))
				require.Equal(t, code, w.Code)
				require.Equal(t, 3, h.calls)
				require.Nil(t, esClient.last)
			}
		})
	}
}

// TestEventSearchRoute: tuyến tìm nhận thân JSON tối đa 64 KiB, gắn danh tính đã kiểm và
// ảnh chụp chặn mới, và đổi lỗi câu truy vấn thành 400 kèm vị trí.
func TestEventSearchRoute(t *testing.T) {
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	h := &holdClient{response: &am.GetUplinkHoldsResponse{Complete: true}}
	client := &eventClient{}
	auth := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "read_only"}
	handler, err := apigateway.NewHandler(auth, h, "https://console.test", dist, apigateway.WithEventSearch(client))
	require.NoError(t, err)
	post := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/api/v1/events/search", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(w, r)
		return w
	}

	at := time.Date(2026, 12, 22, 7, 20, 0, 0, time.UTC)
	client.found = &es.SearchEventsResponse{Result: &es.SearchEventsResponse_Page{Page: &es.EventPage{
		Items: []*es.EventItem{{EventId: "e1", AgentId: "a1", Hostname: "KT-05", ClassUid: 1007,
			Time: timestamppb.New(at), ReceivedAt: timestamppb.New(at), IngestTime: timestamppb.New(at)}},
		NextCursor: "c2", SearchedTo: timestamppb.New(at),
	}}}
	w := post(`{"query":"process.name=certutil.exe","from":"2026-12-21T07:20:00.000Z","to":"2026-12-22T07:20:00.000Z",
		"time_basis":"received","agent_id":"7d9f6c1e-2b0a-4e53-9a51-0d0c5e0f7a10","class_uid":1007,"limit":20,"cursor":"c1"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"page":{"items":[{"event_id":"e1","agent_id":"a1","hostname":"KT-05","class_uid":1007,"status_id":0,
		"ocsf_version":"","time":"2026-12-22T07:20:00.000Z","received_at":"2026-12-22T07:20:00.000Z","ingest_time":"2026-12-22T07:20:00.000Z"}],
		"next_cursor":"c2","complete":false,"searched_to":"2026-12-22T07:20:00.000Z"}}`, w.Body.String())
	got := client.searched
	require.Equal(t, "process.name=certutil.exe", got.GetQuery())
	require.Equal(t, at.Add(-24*time.Hour), got.GetFrom().AsTime())
	require.Equal(t, at, got.GetTo().AsTime())
	require.Equal(t, "received", got.GetTimeBasis())
	require.Equal(t, "7d9f6c1e-2b0a-4e53-9a51-0d0c5e0f7a10", got.GetAgentId())
	require.Equal(t, uint32(1007), got.GetClassUid())
	require.Equal(t, uint32(20), got.GetLimit())
	require.Equal(t, "c1", got.GetCursor())
	require.Equal(t, "read_only", got.GetActor().GetRole())
	require.True(t, got.GetHolds().GetComplete())

	// Câu 8.192 ký tự có dấu (hơn 16 KiB) vẫn tới được Event Search.
	long := strings.Repeat("đ", 8192)
	require.Equal(t, http.StatusOK, post(`{"query":"`+long+`"}`).Code)
	require.Equal(t, long, client.searched.GetQuery())
	require.Nil(t, client.searched.GetFrom(), "cận bỏ trống để Event Search chốt")

	client.searched = nil
	for name, body := range map[string]string{
		"trường lạ":       `{"query":"","holds":{}}`,
		"giờ sai khuôn":   `{"from":"hôm qua"}`,
		"giờ dưới mili":   `{"to":"2026-12-22T07:20:00.000001Z"}`,
		"thân quá 64 KiB": `{"query":"` + strings.Repeat("a", 64<<10) + `"}`,
		"không phải JSON": `query=a`,
		"limit âm":        `{"limit":-1}`,
	} {
		require.Equal(t, http.StatusBadRequest, post(body).Code, name)
		require.Nil(t, client.searched, name)
	}

	invalid, err := status.New(codes.InvalidArgument, "câu sai").WithDetails(
		&errdetails.ErrorInfo{Reason: "EVENT_QUERY_INVALID", Domain: "event-search.edr"},
		&es.QueryProblem{Reason: "FIELD_UNKNOWN", Offset: 0, Length: 8, Message: "không có trường"})
	require.NoError(t, err)
	client.searchErr = invalid.Err()
	w = post(`{"query":"khong_co=1"}`)
	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"code":"EVENT_QUERY_INVALID"`)
	require.Contains(t, w.Body.String(), `"problems":[{"reason":"FIELD_UNKNOWN","offset":0,"length":8,"message":"không có trường"}]`)

	for name, tt := range map[string]struct {
		err  error
		code int
		text string
	}{
		"quá 30 ngày":    {rpcerr.New(codes.InvalidArgument, "event-search.edr", "EVENT_TIME_RANGE_LIMIT", "x"), 400, "thu hẹp"},
		"quá hạn":        {status.Error(codes.DeadlineExceeded, "x"), 503, "thu hẹp"},
		"hết lượt riêng": {rpcerr.New(codes.ResourceExhausted, "event-search.edr", "EVENT_USER_QUERY_LIMIT", "x"), 429, "EVENT_USER_QUERY_LIMIT"},
	} {
		client.searchErr = tt.err
		w = post(`{}`)
		require.Equal(t, tt.code, w.Code, name)
		require.Contains(t, w.Body.String(), tt.text, name)
	}

	// Câu có stats: bảng đếm thay cho danh sách; mở một nhóm thì trường và giá trị đi riêng,
	// giá trị vắng là nhóm "không có trường này".
	client.searchErr = nil
	client.found = &es.SearchEventsResponse{Result: &es.SearchEventsResponse_Counts{Counts: &es.EventCounts{
		Field: "process.name", Items: []*es.EventCount{{Value: "certutil.exe", Count: 3}},
		TotalGroups: 1, TotalEvents: 5, Missing: 2,
		From: timestamppb.New(time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)), To: timestamppb.New(time.Date(2026, 12, 24, 10, 0, 0, 5e6, time.UTC)),
	}}}
	w = post(`{"query":"class_uid=1007 | stats count by process.name"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"counts":{"field":"process.name","items":[{"value":"certutil.exe","count":3}],
		"total_groups":1,"total_events":5,"missing":2,"from":"2026-12-23T10:00:00.000Z","to":"2026-12-24T10:00:00.005Z"}}`, w.Body.String())
	require.Nil(t, client.searched.GetGroup())
	day := timestamppb.New(time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC))
	client.found = &es.SearchEventsResponse{Result: &es.SearchEventsResponse_Counts{Counts: &es.EventCounts{Field: "user.name", From: day, To: day}}}
	w = post(`{"query":"class_uid=1007 | stats count by user.name"}`)
	require.JSONEq(t, `{"counts":{"field":"user.name","items":[],"total_groups":0,"total_events":0,"missing":0,
		"from":"2026-12-24T00:00:00.000Z","to":"2026-12-24T00:00:00.000Z"}}`, w.Body.String())
	post(`{"group":{"field":"process.name","value":""}}`)
	require.Equal(t, "process.name", client.searched.GetGroup().GetField())
	require.NotNil(t, client.searched.GetGroup().Value, "giá trị rỗng khác với không có giá trị")
	post(`{"group":{"field":"process.name"}}`)
	require.Nil(t, client.searched.GetGroup().Value)

	client.searchErr = rpcerr.New(codes.InvalidArgument, "event-search.edr", "EVENT_TOO_MANY_GROUPS", "x")
	w = post(`{"query":"class_uid=1007 | stats count by process.cmd_line"}`)
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, w.Body.String(), `"code":"EVENT_TOO_MANY_GROUPS"`)
	require.Contains(t, w.Body.String(), "lọc thêm")

	// Thiếu ảnh chụp chặn thì không gọi kho.
	client.searched, client.searchErr, h.response = nil, nil, &am.GetUplinkHoldsResponse{}
	require.Equal(t, http.StatusServiceUnavailable, post(`{}`).Code)
	require.Nil(t, client.searched)
}

// TestProcessTreeRoute: tuyến cây tiến trình nhận đúng event_time, gắn danh tính đã kiểm và
// ảnh chụp chặn mới, và đổi EVENT_NO_PROCESS thành 400 kèm mã.
func TestProcessTreeRoute(t *testing.T) {
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	h := &holdClient{response: &am.GetUplinkHoldsResponse{Complete: true}}
	client := &eventClient{}
	auth := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "read_only"}
	handler, err := apigateway.NewHandler(auth, h, "https://console.test", dist, apigateway.WithEventSearch(client))
	require.NoError(t, err)
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}
	id := strings.Repeat("a", 64)
	path := "/api/v1/events/" + id + "/process-tree"

	at := time.Date(2026, 12, 22, 7, 20, 0, 0, time.UTC)
	client.tree = &es.GetProcessTreeResponse{
		FocusNodeId: "p40-1", Truncated: true,
		Nodes: []*es.ProcessNode{
			{NodeId: "above-p40-1", Pid: 30},
			{NodeId: "p40-1", ParentNodeId: "above-p40-1", ParentLink: es.ParentLink_PARENT_LINK_MISSING, Pid: 40,
				StartedAt: timestamppb.New(at), Name: "certutil.exe", Path: `C:\c.exe`, CmdLine: "certutil -urlcache", UserName: "an",
				EventId: id, EventTime: timestamppb.New(at)},
			{NodeId: "b41-1", ParentNodeId: "p40-1", ParentLink: es.ParentLink_PARENT_LINK_EXACT, Pid: 41, Name: "psexec.exe", EventId: id, Blocked: true},
		},
	}
	w := get(path + "?event_time=2026-12-22T07:20:00.000Z")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"focus_node_id":"p40-1","truncated":true,"complete":false,"nodes":[
		{"node_id":"above-p40-1","parent_node_id":"","parent_link":"none","pid":30,"started_at":null,"ended_at":null,
		 "name":"","path":"","cmd_line":"","user_name":"","event_id":"","event_time":null,"blocked":false},
		{"node_id":"p40-1","parent_node_id":"above-p40-1","parent_link":"missing","pid":40,"started_at":"2026-12-22T07:20:00.000Z",
		 "ended_at":null,"name":"certutil.exe","path":"C:\\c.exe","cmd_line":"certutil -urlcache","user_name":"an",
		 "event_id":"`+id+`","event_time":"2026-12-22T07:20:00.000Z","blocked":false},
		{"node_id":"b41-1","parent_node_id":"p40-1","parent_link":"exact","pid":41,"started_at":null,"ended_at":null,
		 "name":"psexec.exe","path":"","cmd_line":"","user_name":"","event_id":"`+id+`","event_time":null,"blocked":true}]}`, w.Body.String())
	require.Equal(t, id, client.treed.GetEventId())
	require.Equal(t, at, client.treed.GetEventTime().AsTime())
	require.Equal(t, "read_only", client.treed.GetActor().GetRole())
	require.True(t, client.treed.GetHolds().GetComplete())

	client.treed = nil
	for _, bad := range []string{
		path, path + "?event_time=hom-qua", path + "?event_time=2026-12-22T07:20:00.000000001Z",
		path + "?event_time=2026-12-22T07:20:00.000Z&limit=1", "/api/v1/events/xyz/process-tree?event_time=2026-12-22T07:20:00.000Z",
	} {
		require.Equal(t, http.StatusBadRequest, get(bad).Code, bad)
	}
	require.Nil(t, client.treed)

	client.treeErr = rpcerr.New(codes.InvalidArgument, "event-search.edr", "EVENT_NO_PROCESS", "x")
	w = get(path + "?event_time=2026-12-22T07:20:00.000Z")
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, w.Body.String(), `"code":"EVENT_NO_PROCESS"`)

	// Không xác nhận được phạm vi chặn thì không gọi Event Search.
	client.treed, h.response = nil, &am.GetUplinkHoldsResponse{}
	require.Equal(t, http.StatusServiceUnavailable, get(path+"?event_time=2026-12-22T07:20:00.000Z").Code)
	require.Nil(t, client.treed)
}
