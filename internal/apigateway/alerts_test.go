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
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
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

// machineClient giả Agent Management cho bộ lọc theo Máy và cho IP kết nối: ghi
// lại yêu cầu cuối và trả câu trả lời đặt sẵn.
type machineClient struct {
	am.AgentAdministrationServiceClient                              // Nhúng để các RPC khác vẫn thoả interface.
	machine                             *am.GetMachineResponse       // Hồ sơ Máy trả về.
	err                                 error                        // Lỗi trả thay cho hồ sơ, nếu có.
	get                                 *am.GetMachineRequest        // Yêu cầu gần nhất; nil là Gateway chưa hỏi.
	ips                                 *am.GetConnectionIpsResponse // IP trả cho GetConnectionIps.
	askedIPs                            *am.GetConnectionIpsRequest  // Yêu cầu IP gần nhất; nil là Gateway chưa hỏi.
	list                                *am.ListMachinesRequest      // Yêu cầu danh sách gần nhất; nil là Gateway chưa hỏi.
	page                                *am.ListMachinesResponse     // Trang trả cho ListMachines.
}

// GetConnectionIps lưu yêu cầu rồi trả ips và err đã đặt.
func (c *machineClient) GetConnectionIps(_ context.Context, in *am.GetConnectionIpsRequest, _ ...grpc.CallOption) (*am.GetConnectionIpsResponse, error) {
	c.askedIPs = in
	return c.ips, c.err
}

// GetMachine lưu yêu cầu rồi trả machine và err đã đặt.
func (c *machineClient) GetMachine(_ context.Context, in *am.GetMachineRequest, _ ...grpc.CallOption) (*am.GetMachineResponse, error) {
	c.get = in
	return c.machine, c.err
}

// alertGateway dựng Gateway với Identity & Access giả cho phép action và Alert
// Management giả, rồi trả hàm gọi GET. client nil là chưa cấu hình Alert Management.
// admin là Agent Management giả cho bộ lọc theo Máy; không truyền là chưa cấu hình.
func alertGateway(t *testing.T, action string, client alertsv1.AlertManagementServiceClient, admin ...am.AgentAdministrationServiceClient) func(path string) *httptest.ResponseRecorder {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	auth := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "read_only", action: action}
	var machines am.AgentAdministrationServiceClient
	if len(admin) > 0 {
		machines = admin[0]
	}
	handler, err := apigateway.NewHandler(auth, machines, "https://console.test", dist, apigateway.WithAlertManagement(client))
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
	"status":"in_progress","status_seq":2,"events_after_close":null,"still_active":false,"agent_count":0,"latest_hostname":"",
	"account_name":""`

// TestListAlertsJSON kiểm danh sách qua HTTP: bộ lọc và trang được chuyển đúng, danh
// tính lấy từ phiên đã kiểm, và khuôn JSON mà Web Console đọc.
func TestListAlertsJSON(t *testing.T) {
	// Cảnh báo đã chạm trần rồi mới đóng: số lần không tăng nữa nhưng bản tin vẫn tới.
	closed := proto.CloneOf(sampleAlert)
	closed.Status, closed.EventsAfterClose, closed.StillActive = alertsv1.AlertStatus_ALERT_STATUS_RESOLVED, proto.Uint64(0), true
	client := &alertClient{page: &alertsv1.ListAlertsResponse{Alerts: []*alertsv1.Alert{sampleAlert, closed}, NextCursor: "trang-2"}}
	get := alertGateway(t, "alerts.read", client)

	w := get("/api/v1/alerts?status=new,in_progress&limit=20&cursor=trang-1")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	closedJSON := strings.NewReplacer(`"in_progress"`, `"resolved"`, `"events_after_close":null`, `"events_after_close":0`,
		`"still_active":false`, `"still_active":true`).Replace(sampleJSON)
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

// TestListAlertsPassesFilters kiểm mọi tham số lọc của 06.19 mục 6.2 tới Alert
// Management đúng trường, đúng giá trị.
func TestListAlertsPassesFilters(t *testing.T) {
	client := &alertClient{page: &alertsv1.ListAlertsResponse{}}
	get := alertGateway(t, "alerts.read", client)

	w := get("/api/v1/alerts?status=resolved&severity=4,5&source=rule,ioc&still_active=true" +
		"&rule_id=95cc45e3-2ee4-4615-ab55-058b2a4f2654&group_id=fa20ef1f-b339-4a30-a6bf-674c8416b2e2" +
		"&time_basis=event&from=2026-12-21T09:00:00%2B07:00&to=2026-12-22T00:00:00.000Z&q=KT+01%25")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.True(t, proto.Equal(&alertsv1.AlertFilter{
		Statuses:    []alertsv1.AlertStatus{alertsv1.AlertStatus_ALERT_STATUS_RESOLVED},
		SeverityIds: []uint32{4, 5},
		Sources:     []alertsv1.AlertSource{alertsv1.AlertSource_ALERT_SOURCE_RULE, alertsv1.AlertSource_ALERT_SOURCE_IOC},
		StillActive: true,
		RuleId:      "95cc45e3-2ee4-4615-ab55-058b2a4f2654",
		GroupId:     "fa20ef1f-b339-4a30-a6bf-674c8416b2e2",
		ByEventTime: true,
		From:        timestamppb.New(time.Date(2026, 12, 21, 2, 0, 0, 0, time.UTC)),
		To:          timestamppb.New(time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)),
		Query:       "KT 01%",
	}, client.list.GetFilter()), client.list.GetFilter())

	w = get("/api/v1/alerts?still_active=false&time_basis=received")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.True(t, proto.Equal(&alertsv1.AlertFilter{}, client.list.GetFilter()), client.list.GetFilter())
}

// TestListAlertsByMachine kiểm bộ lọc theo Máy: Gateway hỏi Agent Management các
// bản cài trong phạm vi người xem rồi lọc theo đủ số đó, và không gọi Alert
// Management với danh sách rỗng, vì rỗng nghĩa là không lọc.
func TestListAlertsByMachine(t *testing.T) {
	const machineID = "c0c9a2f6-5b0e-4a55-9d1a-1d3b8a0f9e21"
	const path = "/api/v1/alerts?machine_id=" + machineID
	const empty = `{"items":[],"next_cursor":null}`
	installed := &am.GetMachineResponse{Installations: []*am.MachineInstallation{
		{AgentId: "6f1c2a1e-6f0b-4f55-8a53-0d7c1f6e2b11"}, // Bản cài đang dùng.
		{AgentId: "0c6f2b7d-9a51-4e3e-b0c4-5f2d8e1a7c33"}, // Bản cài trước khi cài lại Agent.
	}}

	t.Run("mọi bản cài của Máy, theo quyền của người xem", func(t *testing.T) {
		client := &alertClient{page: &alertsv1.ListAlertsResponse{Alerts: []*alertsv1.Alert{sampleAlert}}}
		admin := &machineClient{machine: installed}
		w := alertGateway(t, "alerts.read", client, admin)(path)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), sampleID)
		require.Equal(t, machineID, admin.get.GetMachineId())
		require.Equal(t, []string{"fa20ef1f-b339-4a30-a6bf-674c8416b2e2"}, admin.get.GetActor().GetGroupIds())
		require.Equal(t, []string{"6f1c2a1e-6f0b-4f55-8a53-0d7c1f6e2b11", "0c6f2b7d-9a51-4e3e-b0c4-5f2d8e1a7c33"},
			client.list.GetFilter().GetAgentIds())
	})

	// Máy không có, ngoài phạm vi hay chưa có bản cài nào đều cho cùng một trang rỗng.
	for _, tt := range []struct {
		name  string
		admin *machineClient
	}{
		{"Máy ngoài phạm vi", &machineClient{err: rpcerr.New(codes.PermissionDenied, "agent-management.edr", "FORBIDDEN", "bí mật")}},
		{"không có Máy", &machineClient{err: rpcerr.New(codes.NotFound, "agent-management.edr", "NOT_FOUND", "bí mật")}},
		{"không có bản cài nào", &machineClient{machine: &am.GetMachineResponse{}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &alertClient{page: &alertsv1.ListAlertsResponse{Alerts: []*alertsv1.Alert{sampleAlert}}}
			w := alertGateway(t, "alerts.read", client, tt.admin)(path)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			require.JSONEq(t, empty, w.Body.String())
			require.Nil(t, client.list)
		})
	}

	// Chưa hỏi được thì báo lỗi: trang rỗng sẽ khiến người xem tưởng Máy không có cảnh báo.
	for _, tt := range []struct {
		name  string
		admin []am.AgentAdministrationServiceClient
	}{
		{"Agent Management dừng", []am.AgentAdministrationServiceClient{&machineClient{err: status.Error(codes.Unavailable, "bí mật")}}},
		{"từ chối vì lý do khác", []am.AgentAdministrationServiceClient{&machineClient{err: status.Error(codes.PermissionDenied, "bí mật")}}},
		{"chưa cấu hình Agent Management", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &alertClient{page: &alertsv1.ListAlertsResponse{}}
			w := alertGateway(t, "alerts.read", client, tt.admin...)(path)
			require.Equal(t, http.StatusServiceUnavailable, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), `"code":"TEMPORARILY_UNAVAILABLE"`)
			require.NotContains(t, w.Body.String(), "bí mật")
			require.Nil(t, client.list)
		})
	}
}

// TestGetAlertJSON kiểm khuôn JSON của trang chi tiết, gồm chỗ chưa biết nhóm hay
// tên Máy và bản tin chỉ báo còn tiếp diễn.
func TestGetAlertJSON(t *testing.T) {
	seen := timestamppb.New(time.Date(2026, 12, 23, 2, 30, 0, 0, time.UTC))
	client := &alertClient{detail: &alertsv1.GetAlertResponse{
		Alert: sampleAlert, Description: "Sai mật khẩu năm lần", AgentsOutsideScope: true,
		Ioc:         &alertsv1.AlertIoc{Kind: "ip", Value: "203.0.113.9", Lists: []string{"Nguồn A"}},
		Agents:      []*alertsv1.AlertAgent{{AgentId: "6f1c2a1e-6f0b-4f55-8a53-0d7c1f6e2b11", LastSeenAt: seen}},
		Observables: []*alertsv1.AlertObservable{{Name: "src_endpoint.ip", TypeId: 2, Value: "198.51.100.7"}},
		Events: []*alertsv1.AlertEvent{
			{EventId: "aa11", AgentId: "6f1c2a1e-6f0b-4f55-8a53-0d7c1f6e2b11", Time: seen, ExpiresAt: seen, DispositionId: proto.Uint32(3)},
			{EventId: "bb22", AgentId: "6f1c2a1e-6f0b-4f55-8a53-0d7c1f6e2b11", Time: seen, ExpiresAt: seen},
		},
		Pulses: []*alertsv1.AlertPulse{{ReceivedAt: seen}, {ReceivedAt: seen, EventCount: 1000}},
		History: []*alertsv1.AlertStatusChange{{
			From: alertsv1.AlertStatus_ALERT_STATUS_NEW, To: alertsv1.AlertStatus_ALERT_STATUS_IN_PROGRESS,
			Reason: "đang xem", ChangedBy: "an", ChangedAt: seen,
		}},
	}}
	w := alertGateway(t, "alerts.read", client)("/api/v1/alerts/" + sampleID)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{`+sampleJSON+`,"description":"Sai mật khẩu năm lần","agents_outside_scope":true,
		"ioc":{"kind":"ip","value":"203.0.113.9","lists":["Nguồn A"]},
		"agents":[{"agent_id":"6f1c2a1e-6f0b-4f55-8a53-0d7c1f6e2b11","group_id":"","hostname":"","last_seen_at":"2026-12-23T02:30:00.000Z","connection_ip":null}],
		"observables":[{"name":"src_endpoint.ip","type_id":2,"value":"198.51.100.7"}],
		"events":[{"event_id":"aa11","agent_id":"6f1c2a1e-6f0b-4f55-8a53-0d7c1f6e2b11","time":"2026-12-23T02:30:00.000Z","expires_at":"2026-12-23T02:30:00.000Z","disposition_id":3},
			{"event_id":"bb22","agent_id":"6f1c2a1e-6f0b-4f55-8a53-0d7c1f6e2b11","time":"2026-12-23T02:30:00.000Z","expires_at":"2026-12-23T02:30:00.000Z","disposition_id":null}],
		"pulses":[{"received_at":"2026-12-23T02:30:00.000Z","event_count":0},{"received_at":"2026-12-23T02:30:00.000Z","event_count":1000}],
		"history":[{"from":"new","to":"in_progress","reason":"đang xem","changed_by":"an","changed_at":"2026-12-23T02:30:00.000Z"}]}`,
		w.Body.String())
	require.Equal(t, sampleID, client.get.GetAlertId())
	require.Equal(t, "read_only", client.get.GetActor().GetRole())
}

// TestGetAlertConnectionIPs kiểm cột IP kết nối của chi tiết cảnh báo (06.1 "IP
// kết nối của Máy"): một lời gọi cho mọi bản cài, chuỗi rỗng khi chưa biết, null
// khi không hỏi được Agent Management. Hồ sơ vẫn mở trong cả ba trường hợp.
func TestGetAlertConnectionIPs(t *testing.T) {
	const known, unknown = "6f1c2a1e-6f0b-4f55-8a53-0d7c1f6e2b11", "9a2d4c7e-1b3f-4e8a-b6c5-2f0e8d7a9c14"
	detail := &alertsv1.GetAlertResponse{
		Alert: sampleAlert,
		// Bản cài đầu đổi nhóm giữa cửa sổ nên có hai dòng.
		Agents: []*alertsv1.AlertAgent{{AgentId: known, GroupId: "a"}, {AgentId: known, GroupId: "b"}, {AgentId: unknown}},
	}
	for _, tc := range []struct {
		name  string
		admin *machineClient
		want  []any // connection_ip của từng dòng bản cài.
	}{
		{"đọc được", &machineClient{ips: &am.GetConnectionIpsResponse{Items: []*am.ConnectionIp{{AgentId: known, Ip: "198.51.100.7"}}}},
			[]any{"198.51.100.7", "198.51.100.7", ""}},
		{"Agent Management dừng", &machineClient{err: status.Error(codes.Unavailable, "bí mật")}, []any{nil, nil, nil}},
		{"Agent Management bản cũ", &machineClient{err: status.Error(codes.Unimplemented, "")}, []any{nil, nil, nil}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := alertGateway(t, "alerts.read", &alertClient{detail: detail}, tc.admin)("/api/v1/alerts/" + sampleID)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			var body struct {
				Agents []map[string]any `json:"agents"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			got := make([]any, 0, len(body.Agents))
			for _, agent := range body.Agents {
				got = append(got, agent["connection_ip"])
			}
			require.Equal(t, tc.want, got)
			require.Equal(t, []string{known, unknown}, tc.admin.askedIPs.GetAgentIds(), "mỗi bản cài hỏi một lần")
			require.Equal(t, "read_only", tc.admin.askedIPs.GetActor().GetRole(), "Agent Management lọc theo phạm vi người xem")
			require.NotContains(t, w.Body.String(), "bí mật")
		})
	}
}

// TestGetAlertWithoutMachinesAsksNothing kiểm cảnh báo không gắn Máy nào (ví dụ
// khoá tài khoản) không gọi Agent Management.
func TestGetAlertWithoutMachinesAsksNothing(t *testing.T) {
	admin := &machineClient{}
	w := alertGateway(t, "alerts.read", &alertClient{detail: &alertsv1.GetAlertResponse{Alert: sampleAlert}}, admin)("/api/v1/alerts/" + sampleID)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Nil(t, admin.askedIPs)
	require.Contains(t, w.Body.String(), `"ioc":null`, "cảnh báo không phải của IoC")
}

// TestGetMachineConnectionIP kiểm chi tiết Máy mang IP kết nối, null khi chưa biết.
func TestGetMachineConnectionIP(t *testing.T) {
	for _, tc := range []struct {
		name, ip string
		want     any
	}{{"đã biết", "2001:db8::7", "2001:db8::7"}, {"chưa biết", "", nil}} {
		t.Run(tc.name, func(t *testing.T) {
			admin := &machineClient{machine: &am.GetMachineResponse{Machine: &am.Machine{}, ConnectionIp: tc.ip}}
			w := alertGateway(t, "machines.read", nil, admin)("/api/v1/machines/6f1c2a1e-6f0b-4f55-8a53-0d7c1f6e2b11")
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			var body map[string]any
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			require.Contains(t, body, "connection_ip")
			require.Equal(t, tc.want, body["connection_ip"])
		})
	}
}

// TestAlertRoutesRefuseBadInput kiểm tham số lạ, lặp, rỗng hay sai kiểu bị trả 400
// ngay ở Gateway: bỏ qua một bộ lọc gõ sai sẽ cho người xem một danh sách khác thứ
// họ tưởng.
func TestAlertRoutesRefuseBadInput(t *testing.T) {
	client := &alertClient{page: &alertsv1.ListAlertsResponse{}}
	get := alertGateway(t, "alerts.read", client)
	for _, path := range []string{
		"/api/v1/alerts?status=", "/api/v1/alerts?status=open", "/api/v1/alerts?status=new,", "/api/v1/alerts?status=new,new",
		"/api/v1/alerts?status=new&status=resolved", "/api/v1/alerts?risk_score=40", "/api/v1/alerts?limit=0",
		"/api/v1/alerts?severity=1", "/api/v1/alerts?severity=6", "/api/v1/alerts?severity=high", "/api/v1/alerts?severity=3,3",
		"/api/v1/alerts?source=agent", "/api/v1/alerts?source=rule,rule", "/api/v1/alerts?still_active=1",
		"/api/v1/alerts?rule_id=T1110", "/api/v1/alerts?rule_id=00000000-0000-0000-0000-000000000000",
		"/api/v1/alerts?group_id=ke-toan", "/api/v1/alerts?machine_id=KT-01", "/api/v1/alerts?agent_id=6f1c2a1e-6f0b-4f55-8a53-0d7c1f6e2b11",
		"/api/v1/alerts?time_basis=created", "/api/v1/alerts?from=2026-12-21", "/api/v1/alerts?to=2026-12-21T00:00:00.000001Z",
		"/api/v1/alerts?q=", "/api/v1/alerts?q=%ff%fe", "/api/v1/alerts?q=ab&q=cd",
		"/api/v1/alerts?limit=-1", "/api/v1/alerts?limit=nhiều", "/api/v1/alerts?cursor=", "/api/v1/alerts?%zz",
		"/api/v1/alerts/" + strings.ToUpper(sampleID), "/api/v1/alerts/123", "/api/v1/alerts/" + sampleID + "?format=stix",
		"/api/v1/alerts?still_active=", "/api/v1/alerts/summary?status=new",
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
		require.Equal(t, http.StatusServiceUnavailable, get("/api/v1/alerts/summary").Code)
	})
	t.Run("Identity & Access cấp hành động khác", func(t *testing.T) {
		client := &alertClient{page: &alertsv1.ListAlertsResponse{}}
		require.Equal(t, http.StatusServiceUnavailable, alertGateway(t, "events.read", client)("/api/v1/alerts").Code)
		require.Nil(t, client.list)
	})
}
