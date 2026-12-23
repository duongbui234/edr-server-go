package apigateway_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// alertClient giả Alert Management: ghi lại yêu cầu cuối và trả câu trả lời đặt sẵn.
type alertClient struct {
	alertsv1.AlertManagementServiceClient                              // Nhúng để các RPC khác vẫn thoả interface.
	page                                  *alertsv1.ListAlertsResponse // Trang trả về cho ListAlerts.
	detail                                *alertsv1.GetAlertResponse   // Hồ sơ trả về cho GetAlert.
	err                                   error                        // Lỗi trả thay cho hai câu trả lời trên, nếu có.
	list                                  *alertsv1.ListAlertsRequest  // Yêu cầu danh sách gần nhất; nil là Gateway chưa gọi.
	get                                   *alertsv1.GetAlertRequest    // Yêu cầu chi tiết gần nhất.
}

// ListAlerts lưu yêu cầu rồi trả page và err đã đặt.
func (c *alertClient) ListAlerts(_ context.Context, in *alertsv1.ListAlertsRequest, _ ...grpc.CallOption) (*alertsv1.ListAlertsResponse, error) {
	c.list = in
	return c.page, c.err
}

// GetAlert lưu yêu cầu rồi trả detail và err đã đặt.
func (c *alertClient) GetAlert(_ context.Context, in *alertsv1.GetAlertRequest, _ ...grpc.CallOption) (*alertsv1.GetAlertResponse, error) {
	c.get = in
	return c.detail, c.err
}

// alertGateway dựng Gateway với Identity & Access giả cho phép action và Alert
// Management giả, rồi trả hàm gọi GET. client nil là chưa cấu hình Alert Management.
func alertGateway(t *testing.T, action string, client alertsv1.AlertManagementServiceClient) func(path string) *httptest.ResponseRecorder {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	auth := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "read_only", action: action}
	handler, err := apigateway.NewHandler(auth, nil, "https://console.test", dist, apigateway.WithAlertManagement(client))
	require.NoError(t, err)
	return func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}
}

// Cảnh báo mẫu và JSON mà Web Console phải nhận cho nó. Hai phía viết riêng, nên
// đổi tên trường hay cách ghi giờ ở một phía là test hỏng.
var (
	sampleID    = strings.Repeat("0f", 32)
	sampleAlert = &alertsv1.Alert{
		AlertId: sampleID, Source: alertsv1.AlertSource_ALERT_SOURCE_SYSTEM,
		RuleId: "95cc45e3-2ee4-4615-ab55-058b2a4f2654", RuleVersion: 1, Title: "Tài khoản quản trị bị khoá tạm",
		SeverityId: 3, RiskScore: 40, EntityFields: []string{"user.uid"}, EntityValue: "8767b332-a783-46d3-a8b8-1a2755469109",
		EventCount: 1000, Partial: true, Status: alertsv1.AlertStatus_ALERT_STATUS_IN_PROGRESS, StatusSeq: 2,
		FirstSeenAt:    timestamppb.New(time.Date(2026, 12, 23, 2, 0, 0, 0, time.UTC)),
		LastSeenAt:     timestamppb.New(time.Date(2026, 12, 23, 2, 30, 0, 123_456_789, time.UTC)),
		LastReceivedAt: timestamppb.New(time.Date(2026, 12, 23, 2, 30, 1, 0, time.UTC)),
	}
)

const sampleJSON = `"alert_id":"0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f",
	"source":"system","rule_id":"95cc45e3-2ee4-4615-ab55-058b2a4f2654","rule_version":1,
	"title":"Tài khoản quản trị bị khoá tạm","attack":[],"severity_id":3,"risk_score":40,
	"entity_fields":["user.uid"],"entity_value":"8767b332-a783-46d3-a8b8-1a2755469109",
	"event_count":1000,"partial":true,"first_seen_at":"2026-12-23T02:00:00.000Z",
	"last_seen_at":"2026-12-23T02:30:00.123Z","last_received_at":"2026-12-23T02:30:01.000Z",
	"status":"in_progress","status_seq":2,"events_after_close":null,"agent_count":0,"latest_hostname":"",
	"account_name":""`

// TestListAlertsJSON kiểm danh sách qua HTTP: bộ lọc và trang được chuyển đúng, danh
// tính lấy từ phiên đã kiểm, và khuôn JSON mà Web Console đọc.
func TestListAlertsJSON(t *testing.T) {
	closed := proto.CloneOf(sampleAlert)
	closed.Status, closed.EventsAfterClose = alertsv1.AlertStatus_ALERT_STATUS_RESOLVED, proto.Uint64(0)
	client := &alertClient{page: &alertsv1.ListAlertsResponse{Alerts: []*alertsv1.Alert{sampleAlert, closed}, NextCursor: "trang-2"}}
	get := alertGateway(t, "alerts.read", client)

	w := get("/api/v1/alerts?status=new,in_progress&limit=20&cursor=trang-1")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	closedJSON := strings.NewReplacer(`"in_progress"`, `"resolved"`, `"events_after_close":null`, `"events_after_close":0`).Replace(sampleJSON)
	require.JSONEq(t, `{"items":[{`+sampleJSON+`},{`+closedJSON+`}],"next_cursor":"trang-2"}`, w.Body.String())
	require.Equal(t, []alertsv1.AlertStatus{alertsv1.AlertStatus_ALERT_STATUS_NEW, alertsv1.AlertStatus_ALERT_STATUS_IN_PROGRESS},
		client.list.GetFilter().GetStatuses())
	require.EqualValues(t, 20, client.list.GetLimit())
	require.Equal(t, "trang-1", client.list.GetCursor())
	require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.list.GetActor().GetUserId())
	require.False(t, client.list.GetActor().GetAllGroups())
	require.Equal(t, []string{"fa20ef1f-b339-4a30-a6bf-674c8416b2e2"}, client.list.GetActor().GetGroupIds())

	client.page = &alertsv1.ListAlertsResponse{}
	w = get("/api/v1/alerts")
	require.JSONEq(t, `{"items":[],"next_cursor":null}`, w.Body.String())
	require.Empty(t, client.list.GetFilter().GetStatuses())
}

// TestGetAlertJSON kiểm khuôn JSON của trang chi tiết, gồm chỗ chưa biết nhóm hay
// tên Máy và bản tin chỉ báo còn tiếp diễn.
func TestGetAlertJSON(t *testing.T) {
	seen := timestamppb.New(time.Date(2026, 12, 23, 2, 30, 0, 0, time.UTC))
	client := &alertClient{detail: &alertsv1.GetAlertResponse{
		Alert: sampleAlert, Description: "Sai mật khẩu năm lần", AgentsOutsideScope: true,
		Agents:      []*alertsv1.AlertAgent{{AgentId: "6f1c2a1e-6f0b-4f55-8a53-0d7c1f6e2b11", LastSeenAt: seen}},
		Observables: []*alertsv1.AlertObservable{{Name: "src_endpoint.ip", TypeId: 2, Value: "198.51.100.7"}},
		Pulses:      []*alertsv1.AlertPulse{{ReceivedAt: seen}, {ReceivedAt: seen, EventCount: 1000}},
		History: []*alertsv1.AlertStatusChange{{
			From: alertsv1.AlertStatus_ALERT_STATUS_NEW, To: alertsv1.AlertStatus_ALERT_STATUS_IN_PROGRESS,
			Reason: "đang xem", ChangedBy: "an", ChangedAt: seen,
		}},
	}}
	w := alertGateway(t, "alerts.read", client)("/api/v1/alerts/" + sampleID)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{`+sampleJSON+`,"description":"Sai mật khẩu năm lần","agents_outside_scope":true,
		"agents":[{"agent_id":"6f1c2a1e-6f0b-4f55-8a53-0d7c1f6e2b11","group_id":"","hostname":"","last_seen_at":"2026-12-23T02:30:00.000Z"}],
		"observables":[{"name":"src_endpoint.ip","type_id":2,"value":"198.51.100.7"}],
		"pulses":[{"received_at":"2026-12-23T02:30:00.000Z","event_count":0},{"received_at":"2026-12-23T02:30:00.000Z","event_count":1000}],
		"history":[{"from":"new","to":"in_progress","reason":"đang xem","changed_by":"an","changed_at":"2026-12-23T02:30:00.000Z"}]}`,
		w.Body.String())
	require.Equal(t, sampleID, client.get.GetAlertId())
	require.Equal(t, "read_only", client.get.GetActor().GetRole())
}

// TestAlertRoutesRefuseBadInput kiểm tham số lạ, lặp, rỗng hay sai kiểu bị trả 400
// ngay ở Gateway: bỏ qua một bộ lọc gõ sai sẽ cho người xem một danh sách khác thứ
// họ tưởng.
func TestAlertRoutesRefuseBadInput(t *testing.T) {
	client := &alertClient{page: &alertsv1.ListAlertsResponse{}}
	get := alertGateway(t, "alerts.read", client)
	for _, path := range []string{
		"/api/v1/alerts?status=", "/api/v1/alerts?status=open", "/api/v1/alerts?status=new,", "/api/v1/alerts?status=new,new",
		"/api/v1/alerts?status=new&status=resolved", "/api/v1/alerts?severity=3", "/api/v1/alerts?limit=0",
		"/api/v1/alerts?limit=-1", "/api/v1/alerts?limit=nhiều", "/api/v1/alerts?cursor=", "/api/v1/alerts?%zz",
		"/api/v1/alerts/" + strings.ToUpper(sampleID), "/api/v1/alerts/123", "/api/v1/alerts/" + sampleID + "?format=stix",
		"/api/v1/alerts?still_active=false", "/api/v1/alerts?still_active=", "/api/v1/alerts/summary?status=new",
	} {
		w := get(path)
		require.Equal(t, http.StatusBadRequest, w.Code, path)
		require.Contains(t, w.Body.String(), `"code":"INVALID_REQUEST"`, path)
	}
	require.Nil(t, client.list)
	require.Nil(t, client.get)
}

// TestAlertErrorsMapToHTTP kiểm lỗi của Alert Management ra đúng mã HTTP và mã lỗi
// mà Web Console rẽ nhánh, và chi tiết nội bộ không lọt ra ngoài.
func TestAlertErrorsMapToHTTP(t *testing.T) {
	const domain = "alert-management.edr"
	for _, tt := range []struct {
		name string
		err  error
		code int
		body string
	}{
		{"không có hoặc ngoài phạm vi", rpcerr.New(codes.NotFound, domain, "ALERT_NOT_FOUND", "không thấy cảnh báo bí mật"), http.StatusNotFound, "ALERT_NOT_FOUND"},
		{"trang quá lớn", rpcerr.New(codes.InvalidArgument, domain, "ALERT_PAGE_LIMIT", "bí mật"), http.StatusBadRequest, "ALERT_PAGE_LIMIT"},
		{"bộ lọc sai", rpcerr.New(codes.InvalidArgument, domain, "", "bí mật"), http.StatusBadRequest, "INVALID_REQUEST"},
		{"quá hạn đọc", rpcerr.New(codes.DeadlineExceeded, domain, "ALERT_QUERY_TIMEOUT", "bí mật"), http.StatusServiceUnavailable, "ALERT_QUERY_TIMEOUT"},
		{"hết hạn RPC", status.Error(codes.DeadlineExceeded, "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"PostgreSQL dừng", rpcerr.New(codes.Unavailable, domain, "", "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"danh tính bị từ chối", status.Error(codes.PermissionDenied, "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			get := alertGateway(t, "alerts.read", &alertClient{err: tt.err})
			for _, path := range []string{"/api/v1/alerts", "/api/v1/alerts/" + sampleID} {
				w := get(path)
				require.Equal(t, tt.code, w.Code, w.Body.String())
				require.Contains(t, w.Body.String(), `"code":"`+tt.body+`"`)
				require.NotContains(t, w.Body.String(), "bí mật")
			}
		})
	}

	t.Run("chưa cấu hình Alert Management", func(t *testing.T) {
		get := alertGateway(t, "alerts.read", nil)
		require.Equal(t, http.StatusServiceUnavailable, get("/api/v1/alerts").Code)
		require.Equal(t, http.StatusServiceUnavailable, get("/api/v1/alerts/"+sampleID).Code)
	})
	t.Run("Identity & Access cấp hành động khác", func(t *testing.T) {
		client := &alertClient{page: &alertsv1.ListAlertsResponse{}}
		require.Equal(t, http.StatusServiceUnavailable, alertGateway(t, "events.read", client)("/api/v1/alerts").Code)
		require.Nil(t, client.list)
	})
}
