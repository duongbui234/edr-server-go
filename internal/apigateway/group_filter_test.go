package apigateway_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

const (
	pickedGroup = "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11"
	childGroup  = "7a2e5d1f-0c2b-4a11-8b4e-4c7e9a3e6f1d"
	rootGroup   = "00000000-0000-4000-8000-000000000001"
)

// groupResolver giả phần bung nhóm của Agent Management.
type groupResolver struct {
	am.AgentPolicyServiceClient                                 // Nhúng để các RPC khác vẫn thoả interface.
	out                         *am.ResolveGroupFilterResponse  // Kết quả soạn sẵn.
	err                         error                           // Lỗi trả thay cho out.
	asked                       []*am.ResolveGroupFilterRequest // Mọi yêu cầu đã nhận.
}

// ResolveGroupFilter lưu yêu cầu rồi trả out hoặc err.
func (c *groupResolver) ResolveGroupFilter(_ context.Context, in *am.ResolveGroupFilterRequest, _ ...grpc.CallOption) (*am.ResolveGroupFilterResponse, error) {
	c.asked = append(c.asked, in)
	return c.out, c.err
}

// groupBackends giả ba dịch vụ đứng sau Gateway và giữ bộ lọc nhóm mà dịch vụ đích nhận được.
type groupBackends struct {
	alertsv1.AlertManagementServiceClient
	es.EventSearchServiceClient
	called   bool     // Dịch vụ đích có bị gọi không.
	groupID  string   // Nhóm đã chọn, chỉ Event Search nhận.
	groupIDs []string // Danh sách đã bung.
	legacy   string   // AlertFilter.group_id của API Gateway bản cũ; bản này không gửi.
}

func (b *groupBackends) ListAlerts(_ context.Context, in *alertsv1.ListAlertsRequest, _ ...grpc.CallOption) (*alertsv1.ListAlertsResponse, error) {
	b.called, b.groupIDs, b.legacy = true, in.GetFilter().GetGroupIds(), in.GetFilter().GetGroupId()
	return &alertsv1.ListAlertsResponse{}, nil
}

func (b *groupBackends) CountAlerts(_ context.Context, in *alertsv1.CountAlertsRequest, _ ...grpc.CallOption) (*alertsv1.CountAlertsResponse, error) {
	b.called, b.groupIDs, b.legacy = true, in.GetFilter().GetGroupIds(), in.GetFilter().GetGroupId()
	return &alertsv1.CountAlertsResponse{}, nil
}

func (b *groupBackends) SearchEvents(_ context.Context, in *es.SearchEventsRequest, _ ...grpc.CallOption) (*es.SearchEventsResponse, error) {
	b.called, b.groupID, b.groupIDs = true, in.GetGroupId(), in.GetGroupIds()
	return &es.SearchEventsResponse{Result: &es.SearchEventsResponse_Page{Page: &es.EventPage{Complete: true}}}, nil
}

func (b *groupBackends) CreateExport(_ context.Context, in *es.CreateExportRequest, _ ...grpc.CallOption) (*es.CreateExportResponse, error) {
	b.called, b.groupID, b.groupIDs = true, in.GetGroupId(), in.GetGroupIds()
	job := exportSample("queued", "csv")
	job.GroupId = in.GetGroupId()
	return &es.CreateExportResponse{Job: job}, nil
}

// groupRoute là một tuyến nhận bộ lọc nhóm Máy.
type groupRoute struct {
	name   string
	action string                                         // Quyền mà Identity & Access trả cho tuyến.
	call   func(group string) (method, path, body string) // group rỗng là không có tham số.
	events bool                                           // Event Search nhận cả nhóm đã chọn; Alert Management chỉ nhận danh sách.
	ok     int                                            // Mã HTTP khi thành công.
}

// groupRoutes là đủ các tuyến Cảnh báo và Sự kiện có bộ lọc này (LLD 9.3 mục 23.4).
func groupRoutes() []groupRoute {
	get := func(path string) func(string) (string, string, string) {
		return func(group string) (string, string, string) {
			if group != "" {
				path := path + "?group_id=" + group
				return http.MethodGet, path, ""
			}
			return http.MethodGet, path, ""
		}
	}
	post := func(path, fields string) func(string) (string, string, string) {
		return func(group string) (string, string, string) {
			if group != "" {
				return http.MethodPost, path, `{` + fields + `,"group_id":"` + group + `"}`
			}
			return http.MethodPost, path, `{` + fields + `}`
		}
	}
	return []groupRoute{
		{name: "danh sách cảnh báo", action: "alerts.read", call: get("/api/v1/alerts"), ok: http.StatusOK},
		{name: "đếm cảnh báo", action: "alerts.read", call: get("/api/v1/alerts/summary"), ok: http.StatusOK},
		{name: "tìm sự kiện", action: "events.read", call: post("/api/v1/events/search", `"query":""`), events: true, ok: http.StatusOK},
		{name: "xuất sự kiện", action: "events.export", call: post("/api/v1/events/exports", `"query":"","format":"csv"`), events: true, ok: http.StatusCreated},
	}
}

// send gửi một yêu cầu lọc theo group qua Gateway. resolver nil là chưa cấu hình Agent Management cho cây nhóm.
func (r groupRoute) send(t *testing.T, resolver *groupResolver, group string) (*httptest.ResponseRecorder, *groupBackends) {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	backends := &groupBackends{}
	options := []apigateway.Option{apigateway.WithAlertManagement(backends), apigateway.WithEventSearch(backends)}
	if resolver != nil {
		options = append(options, apigateway.WithAgentPolicies(resolver))
	}
	auth := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "soc_analyst", action: r.action}
	holds := &holdClient{response: &am.GetUplinkHoldsResponse{Complete: true}}
	handler, err := apigateway.NewHandler(auth, holds, "https://console.test", dist, options...)
	require.NoError(t, err)
	method, path, body := r.call(group)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w, backends
}

// TestGroupFilterReachesTheBackends: Gateway bung nhóm bằng danh tính đã kiểm rồi gửi danh sách; chọn nhóm gốc
// là không lọc; không chọn nhóm thì không hỏi Agent Management thêm lần nào.
func TestGroupFilterReachesTheBackends(t *testing.T) {
	for _, route := range groupRoutes() {
		t.Run(route.name, func(t *testing.T) {
			resolver := &groupResolver{out: &am.ResolveGroupFilterResponse{GroupIds: []string{pickedGroup, childGroup}}}
			w, backends := route.send(t, resolver, pickedGroup)
			require.Equal(t, route.ok, w.Code, w.Body.String())
			require.Len(t, resolver.asked, 1)
			require.Equal(t, pickedGroup, resolver.asked[0].GetGroupId())
			require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", resolver.asked[0].GetActor().GetUserId())
			require.Equal(t, []string{"fa20ef1f-b339-4a30-a6bf-674c8416b2e2"}, resolver.asked[0].GetActor().GetGroupIds())
			require.Equal(t, []string{pickedGroup, childGroup}, backends.groupIDs)
			require.Empty(t, backends.legacy)
			if route.events {
				require.Equal(t, pickedGroup, backends.groupID, "Event Search cần nhóm đã chọn cho cursor và kiểm toán")
			}

			w, backends = route.send(t, &groupResolver{out: &am.ResolveGroupFilterResponse{Everything: true}}, rootGroup)
			require.Equal(t, route.ok, w.Code, w.Body.String())
			require.True(t, backends.called)
			require.Empty(t, backends.groupIDs)
			if route.events {
				require.Equal(t, rootGroup, backends.groupID)
			}

			for _, idle := range []*groupResolver{{err: status.Error(codes.Unavailable, "bí mật")}, nil} {
				w, backends = route.send(t, idle, "")
				require.Equal(t, route.ok, w.Code, w.Body.String())
				require.True(t, backends.called, "không lọc theo nhóm thì trang vẫn chạy khi cây nhóm không đọc được")
				require.Empty(t, backends.groupIDs)
				require.Empty(t, backends.groupID)
				if idle != nil {
					require.Empty(t, idle.asked)
				}
			}
		})
	}
}

// TestGroupFilterFailsClosed: không bung được nhóm thì dừng trước khi gọi dịch vụ đích. Gọi mà thiếu bộ lọc
// thì người dùng thấy dữ liệu của mọi nhóm và tưởng đã lọc.
func TestGroupFilterFailsClosed(t *testing.T) {
	unreadable := `"message":"Chưa đọc được cây nhóm.`
	for _, tt := range []struct {
		name     string
		resolver *groupResolver
		group    string
		code     int
		body     []string
	}{
		{"Agent Management dừng", &groupResolver{err: status.Error(codes.Unavailable, "bí mật")}, pickedGroup,
			http.StatusServiceUnavailable, []string{`"code":"TEMPORARILY_UNAVAILABLE"`, unreadable}},
		{"quá hạn", &groupResolver{err: status.Error(codes.DeadlineExceeded, "bí mật")}, pickedGroup,
			http.StatusServiceUnavailable, []string{unreadable}},
		{"Agent Management bản cũ", &groupResolver{err: status.Error(codes.Unimplemented, "bí mật")}, pickedGroup,
			http.StatusServiceUnavailable, []string{unreadable}},
		{"từ chối vì lỗi triển khai", &groupResolver{err: status.Error(codes.PermissionDenied, "bí mật")}, pickedGroup,
			http.StatusServiceUnavailable, []string{unreadable}},
		{"danh sách rỗng mà không phải nhóm gốc", &groupResolver{out: &am.ResolveGroupFilterResponse{}}, pickedGroup,
			http.StatusServiceUnavailable, []string{unreadable}},
		{"chưa cấu hình", nil, pickedGroup, http.StatusServiceUnavailable, []string{unreadable}},
		{"nhóm ngoài phạm vi", &groupResolver{err: rpcerr.New(codes.PermissionDenied, "agent-management.edr", "FORBIDDEN", "bí mật")}, pickedGroup,
			http.StatusForbidden, []string{`"code":"FORBIDDEN"`}},
		{"ID nhóm sai khuôn", &groupResolver{}, "ke-toan", http.StatusBadRequest, []string{`"code":"INVALID_REQUEST"`}},
		{"ID nhóm toàn số 0", &groupResolver{}, "00000000-0000-0000-0000-000000000000", http.StatusBadRequest, []string{`"code":"INVALID_REQUEST"`}},
	} {
		for _, route := range groupRoutes() {
			t.Run(tt.name+"/"+route.name, func(t *testing.T) {
				w, backends := route.send(t, tt.resolver, tt.group)
				require.Equal(t, tt.code, w.Code, w.Body.String())
				for _, part := range tt.body {
					require.Contains(t, w.Body.String(), part)
				}
				require.NotContains(t, w.Body.String(), "bí mật")
				require.False(t, backends.called)
				if tt.code == http.StatusBadRequest {
					require.Empty(t, tt.resolver.asked)
				}
			})
		}
	}
}

// TestExportJSONCarriesTheChosenGroup: trang Tệp xuất cần nhóm đã chọn để ghi tên; việc không lọc thì không có
// trường này.
func TestExportJSONCarriesTheChosenGroup(t *testing.T) {
	export := groupRoutes()[3]
	w, _ := export.send(t, &groupResolver{out: &am.ResolveGroupFilterResponse{GroupIds: []string{pickedGroup}}}, pickedGroup)
	require.Contains(t, w.Body.String(), `"group_id":"`+pickedGroup+`"`)
	w, _ = export.send(t, nil, "")
	require.NotContains(t, w.Body.String(), "group_id")
}

// TestAlertSummaryTakesOnlyTheGroupFilter: số đếm chỉ nhận bộ lọc nhóm; tham số khác trả lỗi thay vì lặng lẽ
// đếm rộng hơn điều được hỏi.
func TestAlertSummaryTakesOnlyTheGroupFilter(t *testing.T) {
	get := alertGateway(t, "alerts.read", &groupBackends{})
	require.Equal(t, http.StatusOK, get("/api/v1/alerts/summary").Code)
	for _, query := range []string{"?status=new", "?group_id=", "?group_id=" + pickedGroup + "&group_id=" + childGroup, "?group_id=" + pickedGroup + "&q=KT"} {
		require.Equal(t, http.StatusBadRequest, get("/api/v1/alerts/summary"+query).Code, query)
	}
}
