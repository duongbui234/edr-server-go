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
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// policyClient giả đường nhóm và policy của Agent Management: ghi lại yêu cầu cuối, trả câu trả lời đặt sẵn.
type policyClient struct {
	am.AgentPolicyServiceClient               // Nhúng để các RPC của phần khác vẫn thoả interface.
	in                          proto.Message // Yêu cầu gần nhất; nil là Gateway chưa gọi.
	out                         proto.Message // Trả cho RPC được gọi; nil thì trả message rỗng.
	err                         error         // Lỗi trả thay cho out.
}

// policyReply lưu in rồi trả out của client dưới đúng kiểu của RPC.
func policyReply[T proto.Message](c *policyClient, in proto.Message, empty T) (T, error) {
	c.in = in
	if out, ok := c.out.(T); ok {
		return out, c.err
	}
	return empty, c.err
}

func (c *policyClient) GetGroupTree(_ context.Context, in *am.GetGroupTreeRequest, _ ...grpc.CallOption) (*am.GetGroupTreeResponse, error) {
	return policyReply(c, in, &am.GetGroupTreeResponse{})
}
func (c *policyClient) RenameAgentGroup(_ context.Context, in *am.RenameAgentGroupRequest, _ ...grpc.CallOption) (*am.RenameAgentGroupResponse, error) {
	return policyReply(c, in, &am.RenameAgentGroupResponse{})
}
func (c *policyClient) MoveAgentGroup(_ context.Context, in *am.MoveAgentGroupRequest, _ ...grpc.CallOption) (*am.MoveAgentGroupResponse, error) {
	return policyReply(c, in, &am.MoveAgentGroupResponse{})
}
func (c *policyClient) DeleteAgentGroup(_ context.Context, in *am.DeleteAgentGroupRequest, _ ...grpc.CallOption) (*am.DeleteAgentGroupResponse, error) {
	return policyReply(c, in, &am.DeleteAgentGroupResponse{})
}
func (c *policyClient) GetGroupPolicy(_ context.Context, in *am.GetGroupPolicyRequest, _ ...grpc.CallOption) (*am.GetGroupPolicyResponse, error) {
	return policyReply(c, in, &am.GetGroupPolicyResponse{})
}
func (c *policyClient) SaveGroupPolicy(_ context.Context, in *am.SaveGroupPolicyRequest, _ ...grpc.CallOption) (*am.SaveGroupPolicyResponse, error) {
	return policyReply(c, in, &am.SaveGroupPolicyResponse{})
}
func (c *policyClient) ListPolicyVersions(_ context.Context, in *am.ListPolicyVersionsRequest, _ ...grpc.CallOption) (*am.ListPolicyVersionsResponse, error) {
	return policyReply(c, in, &am.ListPolicyVersionsResponse{})
}
func (c *policyClient) GetPolicyVersion(_ context.Context, in *am.GetPolicyVersionRequest, _ ...grpc.CallOption) (*am.GetPolicyVersionResponse, error) {
	return policyReply(c, in, &am.GetPolicyVersionResponse{})
}
func (c *policyClient) RestorePolicyVersion(_ context.Context, in *am.RestorePolicyVersionRequest, _ ...grpc.CallOption) (*am.RestorePolicyVersionResponse, error) {
	return policyReply(c, in, &am.RestorePolicyVersionResponse{})
}

// policyDo gửi một yêu cầu của Administrator mà Identity & Access cho phép làm action. client nil là
// Gateway chưa được gắn đường policy.
func policyDo(t *testing.T, client am.AgentPolicyServiceClient, method, path, action, body string) *httptest.ResponseRecorder {
	t.Helper()
	return policyDoAs(t, eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "administrator", action: action}, client, method, path, body)
}

// policyDoAs như policyDo, với quyết định và danh tính do auth trả.
func policyDoAs(t *testing.T, auth eventAuth, client am.AgentPolicyServiceClient, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	handler, err := apigateway.NewHandler(auth, nil, "https://console.test", dist, apigateway.WithAgentPolicies(client))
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
	groupsPath  = "/api/v1/agent-groups"
	sampleGroup = "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11"
	sampleRoot  = "00000000-0000-4000-8000-000000000001"
	groupPath   = groupsPath + "/" + sampleGroup
	policyPath  = groupPath + "/policy"
)

// policyActor là danh tính mà eventAuth trả, đúng như Gateway phải chuyển sang Agent Management.
func policyActor() *am.AdminActor {
	return &am.AdminActor{UserId: "8767b332-a783-46d3-a8b8-1a2755469109", Role: "administrator", Ip: "192.0.2.1",
		GroupIds: []string{"fa20ef1f-b339-4a30-a6bf-674c8416b2e2"}}
}

// policyRoute là một tuyến cây nhóm hoặc policy cùng yêu cầu hợp lệ của nó.
type policyRoute struct {
	name, method, path, action, body string
	want                             proto.Message // Yêu cầu gRPC phải tới Agent Management, chưa có actor.
}

// policyRoutes là chín tuyến của LLD 9.3 mục 23.3 thuộc trang Nhóm.
var policyRoutes = []policyRoute{
	{"cây", http.MethodGet, groupsPath + "/tree", "groups.read", "", &am.GetGroupTreeRequest{}},
	{"đổi tên", http.MethodPost, groupPath + "/rename", "groups.write", `{"name":"Tài chính","expected_revision":2}`,
		&am.RenameAgentGroupRequest{GroupId: sampleGroup, Name: "Tài chính", ExpectedRevision: 2}},
	{"dời", http.MethodPost, groupPath + "/move", "groups.write", `{"new_parent_id":"` + sampleRoot + `","expected_revision":2,"dry_run":false,"confirmed_losses":"9c1e"}`,
		&am.MoveAgentGroupRequest{GroupId: sampleGroup, NewParentId: sampleRoot, ExpectedRevision: 2, ConfirmedLosses: "9c1e"}},
	{"xoá", http.MethodPost, groupPath + "/delete", "groups.write", `{"expected_revision":2}`,
		&am.DeleteAgentGroupRequest{GroupId: sampleGroup, ExpectedRevision: 2}},
	{"xem policy", http.MethodGet, policyPath, "policies.read", "", &am.GetGroupPolicyRequest{GroupId: sampleGroup}},
	// Đúng mẫu LLD 9.3 mục 23.3.
	{"lưu policy", http.MethodPut, policyPath, "policies.write", `{"expected_version":3,"scan_schedule":{"value":{"mode":"quick","days":[1,2,3,4,5],"time":"12:30"},"locked":false},
		"dry_run":false,"confirmed_losses":null}`, &am.SaveGroupPolicyRequest{GroupId: sampleGroup, ExpectedVersion: 3,
		ScanSchedule: &am.ScanScheduleSetting{Value: &am.ScanSchedule{Mode: "quick", IsoDays: []uint32{1, 2, 3, 4, 5}, MinuteOfDay: 750}}}},
	{"lịch sử", http.MethodGet, policyPath + "/versions?limit=20&before_version=7", "policies.read", "",
		&am.ListPolicyVersionsRequest{GroupId: sampleGroup, Limit: 20, BeforeVersion: 7}},
	{"một phiên bản", http.MethodGet, policyPath + "/versions/3", "policies.read", "", &am.GetPolicyVersionRequest{GroupId: sampleGroup, Version: 3}},
	{"quay về", http.MethodPost, policyPath + "/versions/3/restore", "policies.write", `{"expected_version":5,"dry_run":true}`,
		&am.RestorePolicyVersionRequest{GroupId: sampleGroup, Version: 3, ExpectedVersion: 5, DryRun: true}},
}

// TestPolicyRoutesPassRequests kiểm mỗi tuyến chuyển đúng từng trường, với danh tính lấy từ phiên đã kiểm.
func TestPolicyRoutesPassRequests(t *testing.T) {
	for _, route := range policyRoutes {
		t.Run(route.name, func(t *testing.T) {
			client := &policyClient{}
			w := policyDo(t, client, route.method, route.path, route.action, route.body)
			require.Less(t, w.Code, 300, w.Body.String())
			want := proto.Clone(route.want)
			want.ProtoReflect().Set(want.ProtoReflect().Descriptor().Fields().ByName("actor"), protoValue(policyActor()))
			require.True(t, proto.Equal(want, client.in), "muốn %v, có %v", want, client.in)
		})
	}
}

// TestPolicyErrorsMapToHTTP kiểm từng dòng bảng lỗi của LLD 9.3 mục 23.3 ở mọi tuyến, và lời nội bộ không
// lọt ra ngoài.
func TestPolicyErrorsMapToHTTP(t *testing.T) {
	const domain = "agentmanagement.edr"
	refused := func(reason string) error { return rpcerr.New(codes.FailedPrecondition, domain, reason, "bí mật") }
	for _, tt := range []struct {
		name string
		err  error
		code int
		body string
	}{
		{"sai khuôn", rpcerr.New(codes.InvalidArgument, domain, "INVALID_REQUEST", "bí mật"), http.StatusBadRequest, "INVALID_REQUEST"},
		{"ngoài phạm vi", rpcerr.New(codes.PermissionDenied, domain, "FORBIDDEN", "bí mật"), http.StatusForbidden, "FORBIDDEN"},
		{"không có nhóm", rpcerr.New(codes.NotFound, domain, "NOT_FOUND", "bí mật"), http.StatusNotFound, "NOT_FOUND"},
		{"trùng tên", rpcerr.New(codes.AlreadyExists, domain, "GROUP_NAME_CONFLICT", "bí mật"), http.StatusConflict, "GROUP_NAME_CONFLICT"},
		{"dữ liệu cũ", refused("GROUP_CHANGED"), http.StatusConflict, "GROUP_CHANGED"},
		{"quá sâu", refused("GROUP_TOO_DEEP"), http.StatusConflict, "GROUP_TOO_DEEP"},
		{"vòng", refused("GROUP_CYCLE"), http.StatusConflict, "GROUP_CYCLE"},
		{"quá trần", refused("GROUP_LIMIT"), http.StatusConflict, "GROUP_LIMIT"},
		{"nhóm gốc", refused("GROUP_ROOT_FIXED"), http.StatusConflict, "GROUP_ROOT_FIXED"},
		{"chưa trống", refused("GROUP_NOT_EMPTY"), http.StatusConflict, "GROUP_NOT_EMPTY"},
		{"có người vừa lưu", refused("POLICY_VERSION_CONFLICT"), http.StatusConflict, "POLICY_VERSION_CONFLICT"},
		{"mục bị khoá", refused("POLICY_SECTION_LOCKED"), http.StatusConflict, "POLICY_SECTION_LOCKED"},
		{"chưa xác nhận", refused("POLICY_IMPACT_CHANGED"), http.StatusConflict, "POLICY_IMPACT_CHANGED"},
		{"lý do lạ", refused("LẠ"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"kiểm toán không ghi được", rpcerr.New(codes.Unavailable, domain, "SERVICE_UNAVAILABLE", "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"Agent Management dừng", status.Error(codes.Unavailable, "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"quá hạn RPC", status.Error(codes.DeadlineExceeded, "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"mTLS bị từ chối", status.Error(codes.PermissionDenied, "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"Agent Management bản cũ", status.Error(codes.Unimplemented, "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, route := range policyRoutes {
				w := policyDo(t, &policyClient{err: tt.err}, route.method, route.path, route.action, route.body)
				requireCommandError(t, w, tt.code, tt.body)
			}
		})
	}
}

// TestPolicyRoutesNeedPermissionAndClient kiểm Identity & Access từ chối thì ra 403 mà không gọi Agent Management
// (vai trò nào được làm gì nằm ở TestGroupAndPolicyRoutePermissions), Gateway chưa gắn client trả
// 503, và phương thức lạ không lọt tới Agent Management.
func TestPolicyRoutesNeedPermissionAndClient(t *testing.T) {
	for _, route := range policyRoutes {
		t.Run(route.name, func(t *testing.T) {
			client := &policyClient{}
			denied := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_FORBIDDEN, role: "read_only", action: route.action}
			requireCommandError(t, policyDoAs(t, denied, client, route.method, route.path, route.body), http.StatusForbidden, "FORBIDDEN")
			require.Nil(t, client.in)
			requireCommandError(t, policyDo(t, nil, route.method, route.path, route.action, route.body), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")
			require.GreaterOrEqual(t, policyDo(t, client, http.MethodDelete, route.path, route.action, "").Code, 400)
			require.Nil(t, client.in)
		})
	}
}

// TestGroupNotEmptyCounts kiểm ba con số nằm ngay ở thân lỗi, dạng số; con số không đọc được thì vắng chứ
// không thành 0.
func TestGroupNotEmptyCounts(t *testing.T) {
	remove := func(metadata map[string]string) map[string]any {
		client := &policyClient{err: rpcerr.NewMetadata(codes.FailedPrecondition, "agentmanagement.edr", "GROUP_NOT_EMPTY", "bí mật", metadata)}
		w := policyDo(t, client, http.MethodPost, groupPath+"/delete", "groups.write", `{"expected_revision":1}`)
		requireCommandError(t, w, http.StatusConflict, "GROUP_NOT_EMPTY")
		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		require.NotEmpty(t, body["message"])
		require.NotEmpty(t, body["request_id"])
		delete(body, "message")
		delete(body, "request_id")
		delete(body, "code")
		return body
	}
	require.Equal(t, map[string]any{"machines": 4.0, "children": 1.0, "tokens": 0.0}, remove(map[string]string{"machines": "4", "children": "1", "tokens": "0"}))
	require.Equal(t, map[string]any{"machines": 4.0}, remove(map[string]string{"machines": "4", "children": "nhiều", "lạ": "9"}))
}

// TestGroupTreeJSON kiểm phản hồi mẫu của LLD 9.3 mục 23.3, và cây rỗng là hai mảng rỗng chứ không phải null.
func TestGroupTreeJSON(t *testing.T) {
	client := &policyClient{out: &am.GetGroupTreeResponse{
		Groups: []*am.GroupNode{
			{Group: &am.AgentGroup{GroupId: sampleRoot, Name: "Toàn tổ chức", Revision: 1, CreatedAt: timestamppb.New(time.Date(2026, 12, 25, 7, 0, 0, 0, time.UTC))}},
			{Group: &am.AgentGroup{GroupId: sampleGroup, Name: "Kế toán", ParentId: sampleRoot, Revision: 1, CreatedAt: timestamppb.New(time.Date(2026, 12, 25, 7, 35, 10, 0, time.UTC))},
				Machines: 38, Applied: 31, Pending: 4, Slow: 1, Unsupported: 3, HasOwnPolicy: true},
		},
		Deleted: []*am.AgentGroup{{GroupId: sampleMachineID, Name: "Kho cũ", Revision: 3, DeletedAt: timestamppb.New(time.Date(2026, 12, 20, 2, 0, 0, 0, time.UTC))}},
	}}
	w := policyDo(t, client, http.MethodGet, groupsPath+"/tree", "groups.read", "")
	require.Equal(t, http.StatusOK, w.Code)
	require.JSONEq(t, `{"groups":[
		{"group_id":"`+sampleRoot+`","name":"Toàn tổ chức","parent_id":null,"revision":1,"created_at":"2026-12-25T07:00:00Z","machines":0,
		 "policy":{"applied":0,"pending":0,"slow":0,"failed":0,"unsupported":0},"has_own_policy":false,"upgrade":null},
		{"group_id":"`+sampleGroup+`","name":"Kế toán","parent_id":"`+sampleRoot+`","revision":1,"created_at":"2026-12-25T07:35:10Z","machines":38,
		 "policy":{"applied":31,"pending":4,"slow":1,"failed":0,"unsupported":3},"has_own_policy":true,"upgrade":null}],
		"deleted":[{"group_id":"`+sampleMachineID+`","name":"Kho cũ","deleted_at":"2026-12-20T02:00:00Z"}]}`, w.Body.String())

	w = policyDo(t, &policyClient{}, http.MethodGet, groupsPath+"/tree", "groups.read", "")
	require.JSONEq(t, `{"groups":[],"deleted":[]}`, w.Body.String())
}

// TestGroupEditJSON kiểm phản hồi của đổi tên, dời và xoá; xem trước lần dời thì group là null.
func TestGroupEditJSON(t *testing.T) {
	group := &am.AgentGroup{GroupId: sampleGroup, Name: "Kế toán", ParentId: sampleRoot, Revision: 3, CreatedAt: timestamppb.New(time.Date(2026, 12, 25, 7, 35, 10, 0, time.UTC))}
	groupBody := `{"group_id":"` + sampleGroup + `","name":"Kế toán","parent_id":"` + sampleRoot + `","revision":3,"created_at":"2026-12-25T07:35:10Z"}`
	w := policyDo(t, &policyClient{out: &am.RenameAgentGroupResponse{Group: group}}, http.MethodPost, groupPath+"/rename", "groups.write", `{"name":"Kế toán","expected_revision":2}`)
	require.Equal(t, http.StatusOK, w.Code)
	require.JSONEq(t, `{"group":`+groupBody+`}`, w.Body.String())

	move := `{"new_parent_id":"` + sampleRoot + `","expected_revision":2}`
	w = policyDo(t, &policyClient{out: &am.MoveAgentGroupResponse{Group: group, Impact: &am.PolicyImpact{Groups: 1, Machines: 4}}}, http.MethodPost, groupPath+"/move", "groups.write", move)
	require.Equal(t, http.StatusOK, w.Code)
	require.JSONEq(t, `{"group":`+groupBody+`,"impact":{"groups":1,"machines":4,"unsupported_machines":0,"losses":[],"losses_digest":null,"upgrade":null}}`, w.Body.String())
	w = policyDo(t, &policyClient{out: &am.MoveAgentGroupResponse{Impact: &am.PolicyImpact{}}}, http.MethodPost, groupPath+"/move", "groups.write", move)
	require.JSONEq(t, `{"group":null,"impact":{"groups":0,"machines":0,"unsupported_machines":0,"losses":[],"losses_digest":null,"upgrade":null}}`, w.Body.String())

	w = policyDo(t, &policyClient{}, http.MethodPost, groupPath+"/delete", "groups.write", `{"expected_revision":2}`)
	require.Equal(t, http.StatusNoContent, w.Code)
	require.Empty(t, w.Body.String())
}

// TestGroupRoutesRefuseBadInput kiểm yêu cầu sai khuôn dừng ở Gateway với 400.
func TestGroupRoutesRefuseBadInput(t *testing.T) {
	for _, tt := range []struct{ name, path, body string }{
		{"tên rỗng", groupPath + "/rename", `{"name":" ","expected_revision":1}`},
		{"tên quá dài", groupPath + "/rename", `{"name":"` + strings.Repeat("ế", 201) + `","expected_revision":1}`},
		{"thiếu revision", groupPath + "/rename", `{"name":"Kế toán"}`},
		{"trường lạ", groupPath + "/rename", `{"name":"Kế toán","expected_revision":1,"parent_id":null}`},
		{"tham số trên địa chỉ", groupPath + "/rename?dry_run=true", `{"name":"Kế toán","expected_revision":1}`},
		{"ID nhóm sai dạng", groupsPath + "/KT/rename", `{"name":"Kế toán","expected_revision":1}`},
		{"dời thiếu nhóm cha", groupPath + "/move", `{"expected_revision":1}`},
		{"dời tới ID sai dạng", groupPath + "/move", `{"new_parent_id":"KT","expected_revision":1}`},
		{"dời thiếu revision", groupPath + "/move", `{"new_parent_id":"` + sampleRoot + `"}`},
		{"xoá thiếu thân", groupPath + "/delete", ""},
		{"xoá thiếu revision", groupPath + "/delete", `{}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &policyClient{}
			requireCommandError(t, policyDo(t, client, http.MethodPost, tt.path, "groups.write", tt.body), http.StatusBadRequest, "INVALID_REQUEST")
			require.Nil(t, client.in)
		})
	}
	w := policyDo(t, &policyClient{}, http.MethodGet, groupsPath+"/tree?limit=5", "groups.read", "")
	requireCommandError(t, w, http.StatusBadRequest, "INVALID_REQUEST")
}
