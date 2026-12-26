package apigateway_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

const (
	moveMachinesPath = "/api/v1/machines/move"
	moveFromGroup    = "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11"
	moveToGroup      = "fa20ef1f-b339-4a30-a6bf-674c8416b2e2"
	moveMachinesJSON = `{"target_group_id":"` + moveToGroup + `","machines":[{"agent_id":"` + commandAgent + `","from_group_id":"` + moveFromGroup + `"}]}`
)

// machineMoveClient giả MoveMachines của Agent Management: ghi lại yêu cầu và trả câu trả lời đặt sẵn.
type machineMoveClient struct {
	am.AgentPolicyServiceClient                          // Nhúng để các RPC khác vẫn thoả interface.
	out                         *am.MoveMachinesResponse // Câu trả lời.
	err                         error                    // Lỗi trả kèm, nếu có.
	got                         *am.MoveMachinesRequest  // Yêu cầu gần nhất; nil là Gateway chưa gọi.
}

// MoveMachines lưu yêu cầu rồi trả out và err đã đặt.
func (c *machineMoveClient) MoveMachines(_ context.Context, in *am.MoveMachinesRequest, _ ...grpc.CallOption) (*am.MoveMachinesResponse, error) {
	c.got = in
	return c.out, c.err
}

// moveMachinesDo gửi body tới tuyến chuyển Máy với quyết định của Identity & Access là decision.
func moveMachinesDo(t *testing.T, decision iam.CheckDecision, client am.AgentPolicyServiceClient, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	auth := eventAuth{decision: decision, role: "administrator", action: "machines.move"}
	handler, err := apigateway.NewHandler(auth, nil, "https://console.test", dist, apigateway.WithAgentPolicies(client))
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

// TestMoveMachinesJSON kiểm thân của LLD 9.3 mục 23.3 tới Agent Management đúng từng trường, danh tính lấy từ phiên đã
// kiểm, và năm kết quả ra JSON với giá trị vắng là null.
func TestMoveMachinesJSON(t *testing.T) {
	client := &machineMoveClient{out: &am.MoveMachinesResponse{Items: []*am.MovedMachine{
		{AgentId: commandAgent, Hostname: "KT-05", Result: "moved", GroupId: moveToGroup},
		{AgentId: "a1", Hostname: "KT-06", Result: "unchanged", GroupId: moveToGroup},
		{AgentId: "a2", Hostname: "KT-07", Result: "conflict", GroupId: "g3"},
		{AgentId: "a3", Hostname: "KT-08", Result: "ended", GroupId: moveFromGroup},
		{AgentId: "a4", Result: "out_of_scope"},
	}}}
	w := moveMachinesDo(t, iam.CheckDecision_CHECK_DECISION_ALLOWED, client, moveMachinesPath, moveMachinesJSON)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"items":[
		{"agent_id":"`+commandAgent+`","hostname":"KT-05","result":"moved","group_id":"`+moveToGroup+`"},
		{"agent_id":"a1","hostname":"KT-06","result":"unchanged","group_id":"`+moveToGroup+`"},
		{"agent_id":"a2","hostname":"KT-07","result":"conflict","group_id":"g3"},
		{"agent_id":"a3","hostname":"KT-08","result":"ended","group_id":"`+moveFromGroup+`"},
		{"agent_id":"a4","hostname":null,"result":"out_of_scope","group_id":null}]}`, w.Body.String())
	require.True(t, proto.Equal(&am.MoveMachinesRequest{
		Actor: &am.AdminActor{
			UserId: "8767b332-a783-46d3-a8b8-1a2755469109", Role: "administrator", Ip: "192.0.2.1", GroupIds: []string{moveToGroup},
		},
		TargetGroupId: moveToGroup,
		Items:         []*am.MachineToMove{{AgentId: commandAgent, FromGroupId: moveFromGroup}},
	}, client.got), client.got)
}

// TestMoveMachinesRefusesBadInput kiểm yêu cầu sai khuôn dừng ở Gateway với 400, không chuyển Máy nào. Đúng 100 Máy,
// thân hơn 8 KiB, thì vẫn đi tiếp.
func TestMoveMachinesRefusesBadInput(t *testing.T) {
	replace := func(old, new string) string { return strings.Replace(moveMachinesJSON, old, new, 1) }
	one := moveMachinesJSON[strings.Index(moveMachinesJSON, "[")+1 : strings.Index(moveMachinesJSON, "]")] // Phần tử duy nhất của machines.
	many := func(count int) string {
		items := make([]string, count)
		for i := range items {
			items[i] = strings.Replace(one, commandAgent, fmt.Sprintf("0b9e6c1e-52a0-4c58-8a53-%012x", i), 1)
		}
		return replace(one, strings.Join(items, ","))
	}
	for _, tt := range []struct {
		name, path, body string
	}{
		{"không phải JSON", moveMachinesPath, "chuyển"},
		{"thân rỗng", moveMachinesPath, ""},
		{"null", moveMachinesPath, "null"},
		{"trường lạ", moveMachinesPath, replace(`"machines"`, `"force":true,"machines"`)},
		{"thiếu nhóm đích", moveMachinesPath, replace(`"target_group_id":"`+moveToGroup+`",`, "")},
		{"nhóm đích sai dạng", moveMachinesPath, replace(moveToGroup, "Kế toán")},
		{"không có Máy", moveMachinesPath, replace(one, "")},
		{"thiếu nhóm đang thấy", moveMachinesPath, replace(`,"from_group_id":"`+moveFromGroup+`"`, "")},
		{"ID bản cài sai dạng", moveMachinesPath, replace(commandAgent, "KT-05")},
		{"Máy trùng nhau, khác chữ hoa", moveMachinesPath, replace(one, one+","+strings.Replace(one, commandAgent, strings.ToUpper(commandAgent), 1))},
		{"101 Máy", moveMachinesPath, many(101)},
		{"thân quá 64 KiB", moveMachinesPath, moveMachinesJSON + strings.Repeat(" ", 64<<10)},
		{"có tham số trên địa chỉ", moveMachinesPath + "?dry_run=true", moveMachinesJSON},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &machineMoveClient{}
			w := moveMachinesDo(t, iam.CheckDecision_CHECK_DECISION_ALLOWED, client, tt.path, tt.body)
			requireCommandError(t, w, http.StatusBadRequest, "INVALID_REQUEST")
			require.Nil(t, client.got)
		})
	}

	client := &machineMoveClient{out: &am.MoveMachinesResponse{}}
	require.Greater(t, len(many(100)), 8<<10, "vượt trần thân chung của các tuyến khác")
	w := moveMachinesDo(t, iam.CheckDecision_CHECK_DECISION_ALLOWED, client, moveMachinesPath, many(100))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Len(t, client.got.GetItems(), 100)
}

// TestMoveMachinesErrors kiểm lỗi của Agent Management ra đúng mã của LLD 9.3 mục 23.3, và lời nội bộ không lọt ra.
func TestMoveMachinesErrors(t *testing.T) {
	const domain = "agentmanagement.edr"
	for _, tt := range []struct {
		name string
		err  error
		code int
		body string
	}{
		{"sai khuôn", rpcerr.New(codes.InvalidArgument, domain, "INVALID_REQUEST", "bí mật"), http.StatusBadRequest, "INVALID_REQUEST"},
		{"nhóm đích ngoài phạm vi", rpcerr.New(codes.PermissionDenied, domain, "FORBIDDEN", "bí mật"), http.StatusForbidden, "FORBIDDEN"},
		{"nhóm đích không còn", rpcerr.New(codes.NotFound, domain, "NOT_FOUND", "bí mật"), http.StatusNotFound, "NOT_FOUND"},
		{"kiểm toán không ghi được", rpcerr.New(codes.Unavailable, domain, "SERVICE_UNAVAILABLE", "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"Agent Management dừng", status.Error(codes.Unavailable, "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"mTLS bị từ chối", status.Error(codes.PermissionDenied, "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"Agent Management bản cũ", status.Error(codes.Unimplemented, "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := moveMachinesDo(t, iam.CheckDecision_CHECK_DECISION_ALLOWED, &machineMoveClient{err: tt.err}, moveMachinesPath, moveMachinesJSON)
			requireCommandError(t, w, tt.code, tt.body)
		})
	}
	t.Run("không có quyền", func(t *testing.T) {
		client := &machineMoveClient{}
		w := moveMachinesDo(t, iam.CheckDecision_CHECK_DECISION_FORBIDDEN, client, moveMachinesPath, moveMachinesJSON)
		requireCommandError(t, w, http.StatusForbidden, "FORBIDDEN")
		require.Nil(t, client.got)
	})
	t.Run("chưa gắn đường nhóm", func(t *testing.T) {
		w := moveMachinesDo(t, iam.CheckDecision_CHECK_DECISION_ALLOWED, nil, moveMachinesPath, moveMachinesJSON)
		require.Equal(t, http.StatusServiceUnavailable, w.Code)
	})
}
