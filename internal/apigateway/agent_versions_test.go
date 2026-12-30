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
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// upgradeClient là Agent Management giả của GET /agent-versions và của tuyến Thử lại.
type upgradeClient struct {
	am.AgentUpgradeServiceClient                               // Nhúng để các RPC thêm sau vẫn thoả interface.
	in                           *am.ListAgentVersionsRequest  // Yêu cầu gần nhất; nil là Gateway chưa gọi.
	out                          *am.ListAgentVersionsResponse // Trả cho lời gọi.
	retried                      *am.RetryUpgradeRequest       // Lần Thử lại gần nhất; nil là Gateway chưa gọi.
	err                          error                         // Trả cho lần Thử lại.
}

// RetryUpgrade lưu yêu cầu rồi trả err đã đặt.
func (c *upgradeClient) RetryUpgrade(_ context.Context, in *am.RetryUpgradeRequest, _ ...grpc.CallOption) (*am.RetryUpgradeResponse, error) {
	c.retried = in
	if c.err != nil {
		return nil, c.err
	}
	return &am.RetryUpgradeResponse{}, nil
}

func (c *upgradeClient) ListAgentVersions(_ context.Context, in *am.ListAgentVersionsRequest, _ ...grpc.CallOption) (*am.ListAgentVersionsResponse, error) {
	c.in = in
	return c.out, nil
}

// TestListAgentVersionsJSON: tuyến chuyển đúng người xem, phiên bản đang ngừng mang lần ngừng, và kho trống là mảng
// rỗng. Tham số lạ dừng ở Gateway; chưa gắn client thì 503.
func TestListAgentVersionsJSON(t *testing.T) {
	auth := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "administrator", action: "packages.read"}
	get := func(target string, options ...apigateway.Option) *httptest.ResponseRecorder {
		dist := t.TempDir()
		writeConsoleIndex(t, dist)
		handler, err := apigateway.NewHandler(auth, nil, "https://console.test", dist, options...)
		require.NoError(t, err)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
		return w
	}
	client := &upgradeClient{out: &am.ListAgentVersionsResponse{Versions: []*am.AgentVersionSummary{
		{Version: "1.10.0", Available: true},
		{Version: "1.9.0", Halt: &am.AgentVersionHalt{HaltId: sampleGroup, HaltedAt: timestamppb.New(time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC)), Failed: 5, Tried: 20},
			Groups: 2, RecentFailed: 6, RecentTried: 21, ResumedByName: "lan",
			ResumedAt: timestamppb.New(time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)),
			Counts:    &am.UpgradeCounts{OnTarget: 1, Waiting: 2, Downloading: 3, Restarting: 4, Failed: 5, Higher: 6, Unsupported: 7}},
	}}}

	w := get("/api/v1/agent-versions", apigateway.WithAgentUpgrades(client))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.True(t, proto.Equal(&am.ListAgentVersionsRequest{Actor: policyActor()}, client.in), client.in)
	require.JSONEq(t, `{"versions":[
		{"version":"1.10.0","available":true,"groups":0,"counts":null,"recent_failed":0,"recent_tried":0,"halt":null,
			"resumed_at":null,"resumed_by_name":null},
		{"version":"1.9.0","available":false,"groups":2,"recent_failed":6,"recent_tried":21,
			"counts":{"on_target":1,"waiting":2,"downloading":3,"restarting":4,"failed":5,"higher":6,"unsupported":7},
			"halt":{"halt_id":"`+sampleGroup+`","halted_at":"2026-12-29T08:00:00Z","failed":5,"tried":20},
			"resumed_at":"2026-12-28T09:00:00Z","resumed_by_name":"lan"}]}`, w.Body.String()) // Không khoá thì vắng lock.

	w = get("/api/v1/agent-versions", apigateway.WithAgentUpgrades(&upgradeClient{out: &am.ListAgentVersionsResponse{}}))
	require.JSONEq(t, `{"versions":[]}`, w.Body.String())
	requireCommandError(t, get("/api/v1/agent-versions?limit=1", apigateway.WithAgentUpgrades(client)), http.StatusBadRequest, "INVALID_REQUEST")
	requireCommandError(t, get("/api/v1/agent-versions"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")
}

// TestRetryUpgradeRoute (06.21 mục 12.4; mục 18, ca 33): tuyến Thử lại chuyển đúng Máy, bản cài, phiên bản và người bấm, trả
// 204; yêu cầu sai khuôn dừng ở Gateway; mỗi lý do từ chối ra đúng mã HTTP; và không có quyền hay token CSRF thì không gọi.
func TestRetryUpgradeRoute(t *testing.T) {
	const path, action, body = lifecyclePath + "/retry-upgrade", "agents.retry_upgrade", `{"version":"1.1.0"}`
	do := func(t *testing.T, auth iam.IdentityAccessServiceClient, client *upgradeClient, target, body string) *httptest.ResponseRecorder {
		t.Helper()
		dist := t.TempDir()
		writeConsoleIndex(t, dist)
		var options []apigateway.Option
		if client != nil {
			options = append(options, apigateway.WithAgentUpgrades(client))
		}
		handler, err := apigateway.NewHandler(auth, nil, "https://console.test", dist, options...)
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}

	client := &upgradeClient{}
	w := do(t, administrator(action), client, path, body)
	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	require.Empty(t, w.Body.String())
	want := &am.RetryUpgradeRequest{Actor: policyActor(), MachineId: sampleMachineID, AgentId: commandAgent, Version: "1.1.0"}
	require.True(t, proto.Equal(want, client.retried), client.retried)

	for name, bad := range map[string]struct{ target, body string }{
		"Máy sai dạng":     {"/api/v1/machines/x/agents/" + commandAgent + "/retry-upgrade", body},
		"bản cài sai dạng": {"/api/v1/machines/" + sampleMachineID + "/agents/x/retry-upgrade", body},
		"có query":         {path + "?force=1", body},
		"trường lạ":        {path, `{"version":"1.1.0","force":true}`},
		"thân rỗng":        {path, ``},
		"thân quá dài":     {path, `{"version":"` + strings.Repeat("1", 5000) + `"}`},
	} {
		t.Run(name, func(t *testing.T) {
			client := &upgradeClient{}
			requireCommandError(t, do(t, administrator(action), client, bad.target, bad.body), http.StatusBadRequest, "INVALID_REQUEST")
			require.Nil(t, client.retried)
		})
	}
	for name, tt := range map[string]struct {
		code   codes.Code
		reason string
		status int
		want   string // Mã trong thân phản hồi.
	}{
		"phiên bản sai khuôn": {codes.InvalidArgument, "INVALID_REQUEST", http.StatusBadRequest, "INVALID_REQUEST"},
		"không phải quyền":    {codes.PermissionDenied, "FORBIDDEN", http.StatusForbidden, "FORBIDDEN"},
		"không thấy Máy":      {codes.NotFound, "NOT_FOUND", http.StatusNotFound, "NOT_FOUND"},
		"không còn lỗi":       {codes.FailedPrecondition, "UPGRADE_NOT_FAILED", http.StatusConflict, "UPGRADE_NOT_FAILED"},
		"gói đã xoá":          {codes.FailedPrecondition, "AGENT_VERSION_UNAVAILABLE", http.StatusConflict, "AGENT_VERSION_UNAVAILABLE"},
		"kho lỗi":             {codes.Unavailable, "SERVICE_UNAVAILABLE", http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		"mTLS từ chối":        {codes.PermissionDenied, "", http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
	} {
		t.Run(name, func(t *testing.T) {
			client := &upgradeClient{err: rpcerr.New(tt.code, "agent-management", tt.reason, "chi tiết nội bộ")}
			w := do(t, administrator(action), client, path, body)
			requireCommandError(t, w, tt.status, tt.want)
			require.NotContains(t, w.Body.String(), "nội bộ")
			require.NotContains(t, w.Body.String(), "nhóm", "câu lỗi phải nói về Máy")
		})
	}
	requireCommandError(t, do(t, administrator(action), nil, path, body), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")

	client = &upgradeClient{}
	denied := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_FORBIDDEN, role: "soc_analyst", action: action}
	requireCommandError(t, do(t, denied, client, path, body), http.StatusForbidden, "FORBIDDEN")
	var asked []string
	requireCommandError(t, do(t, csrfAuth{administrator(action), []byte("token của phiên"), &asked}, client, path, body), http.StatusForbidden, "CSRF_INVALID")
	require.Equal(t, []string{"POST /api/v1/machines/{machine_id}/agents/{agent_id}/retry-upgrade"}, asked)
	require.Nil(t, client.retried)
}

// TestSaveGroupPolicyAgentVersion kiểm ba cách đặt phiên bản đích trong thân lưu, cách viết sai dừng ở Gateway, và vắng
// mục là không gửi gì sang Agent Management, tức giữ nguyên.
func TestSaveGroupPolicyAgentVersion(t *testing.T) {
	save := func(section string) (*policyClient, *httptest.ResponseRecorder) {
		client := &policyClient{}
		body := `{"expected_version":0` + section + `}`
		return client, policyDo(t, client, http.MethodPut, policyPath, "policies.write", body)
	}
	for name, tt := range map[string]struct {
		section string
		want    *am.AgentVersionSetting
	}{
		"vắng mục":       {"", nil},
		"kế thừa":        {`,"agent_version":{"mode":"inherit","locked":false}`, &am.AgentVersionSetting{Mode: am.AgentVersionMode_AGENT_VERSION_MODE_INHERIT}},
		"giữ nguyên":     {`,"agent_version":{"mode":"keep","version":null,"locked":true}`, &am.AgentVersionSetting{Mode: am.AgentVersionMode_AGENT_VERSION_MODE_KEEP, Locked: true}},
		"một phiên bản":  {`,"agent_version":{"mode":"version","version":"1.1.0","locked":false}`, &am.AgentVersionSetting{Mode: am.AgentVersionMode_AGENT_VERSION_MODE_VERSION, Version: "1.1.0"}},
		"phiên bản rỗng": {`,"agent_version":{"mode":"version","locked":false}`, &am.AgentVersionSetting{Mode: am.AgentVersionMode_AGENT_VERSION_MODE_VERSION}}, // Agent Management từ chối.
	} {
		t.Run(name, func(t *testing.T) {
			client, w := save(tt.section)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			in, ok := client.in.(*am.SaveGroupPolicyRequest)
			require.True(t, ok)
			require.True(t, proto.Equal(tt.want, in.GetAgentVersion()), in)
		})
	}
	for name, section := range map[string]string{
		"mục là null":  `,"agent_version":null`,
		"thiếu mode":   `,"agent_version":{"locked":false}`,
		"thiếu locked": `,"agent_version":{"mode":"keep"}`,
		"mode lạ":      `,"agent_version":{"mode":"latest","locked":false}`,
		"trường lạ":    `,"agent_version":{"mode":"keep","locked":false,"force":true}`,
		"số Máy âm":    `,"agent_version":{"mode":"version","version":"1.0.0","locked":false},"confirm_downgrade":true,"confirm_downgrade_machines":-1`,
		"số Máy chữ":   `,"agent_version":{"mode":"version","version":"1.0.0","locked":false},"confirm_downgrade":true,"confirm_downgrade_machines":"20"`,
		"xác nhận chữ": `,"agent_version":{"mode":"version","version":"1.0.0","locked":false},"confirm_downgrade":"true"`,
	} {
		t.Run(name, func(t *testing.T) {
			client, w := save(section)
			requireCommandError(t, w, http.StatusBadRequest, "INVALID_REQUEST")
			require.Nil(t, client.in)
		})
	}
}

// TestConfirmDowngradeReachesAgentManagement: ô "Hạ các Máy này" và số Máy người dùng đã thấy đi nguyên sang Agent
// Management ở cả lưu lẫn quay về; vắng là không xác nhận (06.21 mục 6.1). Hai lý do từ chối ra đúng mã HTTP.
func TestConfirmDowngradeReachesAgentManagement(t *testing.T) {
	const section = `"agent_version":{"mode":"version","version":"1.0.0","locked":false}`
	restore := policyPath + "/versions/1/restore"
	for name, tt := range map[string]struct {
		method, path, body string
		confirm            bool
		machines           uint32
	}{
		"lưu không xác nhận":  {http.MethodPut, policyPath, `{"expected_version":1,` + section + `}`, false, 0},
		"lưu có xác nhận":     {http.MethodPut, policyPath, `{"expected_version":1,` + section + `,"confirm_downgrade":true,"confirm_downgrade_machines":20}`, true, 20},
		"quay về không đánh":  {http.MethodPost, restore, `{"expected_version":1,"includes_agent_version":true}`, false, 0},
		"quay về có xác nhận": {http.MethodPost, restore, `{"expected_version":1,"includes_agent_version":true,"confirm_downgrade":true,"confirm_downgrade_machines":7}`, true, 7},
	} {
		t.Run(name, func(t *testing.T) {
			client := &policyClient{}
			w := policyDo(t, client, tt.method, tt.path, "policies.write", tt.body)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			in, ok := client.in.(interface {
				GetConfirmDowngrade() bool
				GetConfirmDowngradeMachines() uint32
			})
			require.True(t, ok)
			require.Equal(t, tt.confirm, in.GetConfirmDowngrade())
			require.Equal(t, tt.machines, in.GetConfirmDowngradeMachines())
		})
	}
	for reason, status := range map[string]struct {
		grpc codes.Code
		http int
	}{
		"CONFIRM_DOWNGRADE_NOT_ALLOWED": {codes.InvalidArgument, http.StatusBadRequest},
		"DOWNGRADE_COUNT_CHANGED":       {codes.FailedPrecondition, http.StatusConflict},
	} {
		t.Run(reason, func(t *testing.T) {
			client := &policyClient{err: rpcerr.New(status.grpc, "agentmanagement.edr", reason, "chi tiết nội bộ")}
			w := policyDo(t, client, http.MethodPut, policyPath, "policies.write", `{"expected_version":1}`)
			requireCommandError(t, w, status.http, reason)
			require.NotContains(t, w.Body.String(), "chi tiết nội bộ")
		})
	}
}

// TestRestorePolicyVersionIncludesAgentVersion: chỉ Console đã cho người dùng xem đích mới được đổi nó; vắng cờ là giữ
// nguyên đích đang đặt (06.21 mục 6.3).
func TestRestorePolicyVersionIncludesAgentVersion(t *testing.T) {
	for body, want := range map[string]bool{
		`{"expected_version":1}`:                               false,
		`{"expected_version":1,"includes_agent_version":true}`: true,
	} {
		client := &policyClient{}
		w := policyDo(t, client, http.MethodPost, policyPath+"/versions/1/restore", "policies.write", body)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		in, ok := client.in.(*am.RestorePolicyVersionRequest)
		require.True(t, ok)
		require.Equal(t, want, in.GetIncludesAgentVersion())
	}
}

// TestAgentVersionPolicyJSON kiểm phiên bản đích ở trang Nhóm, ảnh hưởng của lần lưu, lịch sử và cây nhóm.
func TestAgentVersionPolicyJSON(t *testing.T) {
	version := &am.AgentVersionSetting{Mode: am.AgentVersionMode_AGENT_VERSION_MODE_VERSION, Version: "1.1.0", Locked: true}
	const versionBody = `{"mode":"version","version":"1.1.0","locked":true}`
	keep := &am.AgentVersionSetting{Mode: am.AgentVersionMode_AGENT_VERSION_MODE_KEEP}

	w := policyDo(t, &policyClient{out: &am.GetGroupPolicyResponse{
		AgentVersion: version,
		EffectiveAgentVersion: &am.EffectiveAgentVersion{
			Version: "1.1.0", Source: &am.GroupRef{GroupId: sampleGroup, Name: "Kế toán"}, LockedBy: &am.GroupRef{OutsideScope: true}, Halted: true,
		},
	}}, http.MethodGet, policyPath, "policies.read", "")
	require.Contains(t, w.Body.String(), `"agent_version":`+versionBody)
	require.Contains(t, w.Body.String(), `"effective_agent_version":{"version":"1.1.0","source":{"group_id":"`+sampleGroup+
		`","name":"Kế toán","outside_scope":false},"locked_by":{"group_id":null,"name":null,"outside_scope":true},"available":false,"halted":true}`)

	w = policyDo(t, &policyClient{out: &am.SaveGroupPolicyResponse{Version: 2, Impact: &am.PolicyImpact{
		Upgrade: &am.UpgradeImpact{Upgrade: 38, Downgrade: 2, OnTarget: 1, Unsupported: 3, DownloadBytes: 1_900_000_000, Machines: 44},
		Losses:  []*am.PolicyLoss{{GroupId: sampleGroup, Name: "Kế toán", AgentVersion: keep}},
	}}}, http.MethodPut, policyPath, "policies.write", `{"expected_version":1}`)
	require.Contains(t, w.Body.String(), `"upgrade":{"upgrade":38,"downgrade":2,"on_target":1,"unsupported":3,"download_bytes":1900000000,"machines":44}`)
	require.Contains(t, w.Body.String(), `"agent_version":{"mode":"keep","version":null,"locked":false}`)

	w = policyDo(t, &policyClient{out: &am.GetPolicyVersionResponse{
		Version: &am.PolicyVersion{Version: 2}, AgentVersion: version, PreviousAgentVersion: keep,
	}}, http.MethodGet, policyPath+"/versions/2", "policies.read", "")
	require.Contains(t, w.Body.String(), `"agent_version":`+versionBody)
	require.Contains(t, w.Body.String(), `"previous_agent_version":{"mode":"keep","version":null,"locked":false}`)

	w = policyDo(t, &policyClient{out: &am.GetGroupTreeResponse{Groups: []*am.GroupNode{{
		Group:   &am.AgentGroup{GroupId: sampleGroup, Name: "Kế toán", Revision: 1},
		Upgrade: &am.UpgradeCounts{OnTarget: 1, Waiting: 2, Downloading: 3, Restarting: 4, Failed: 5, Higher: 6, Unsupported: 7},
	}}}}, http.MethodGet, groupsPath+"/tree", "groups.read", "")
	require.Contains(t, w.Body.String(), `"upgrade":{"on_target":1,"waiting":2,"downloading":3,"restarting":4,"failed":5,"higher":6,"unsupported":7}`)

	for reason, message := range map[string]string{"AGENT_VERSION_UNAVAILABLE": "không còn trong kho", "AGENT_VERSION_HALTED": "đang ngừng"} {
		client := &policyClient{err: rpcerr.New(codes.FailedPrecondition, "agentmanagement.edr", reason, "bí mật")}
		w = policyDo(t, client, http.MethodPut, policyPath, "policies.write", `{"expected_version":1}`)
		requireCommandError(t, w, http.StatusConflict, reason)
		require.Contains(t, w.Body.String(), message)
	}
}
