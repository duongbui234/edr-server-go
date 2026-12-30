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

// haltClient là Agent Management giả của ba tuyến Máy lỗi, cho chạy tiếp và mở khoá.
type haltClient struct {
	am.AgentUpgradeServiceClient                                // Nhúng để các RPC khác vẫn thoả interface.
	lock                         *am.AgentUpgradeLock           // Khoá trả cho ListAgentVersions.
	listed                       *am.ListVersionFailuresRequest // Yêu cầu danh sách gần nhất.
	failures                     *am.ListVersionFailuresResponse
	resumed                      *am.ResumeAgentVersionRequest  // Lần cho chạy tiếp gần nhất; nil là Gateway chưa gọi.
	unlocked                     *am.UnlockAgentUpgradesRequest // Lần mở khoá gần nhất; nil là Gateway chưa gọi.
	err                          error                          // Trả cho ba RPC.
}

func (c *haltClient) ListAgentVersions(context.Context, *am.ListAgentVersionsRequest, ...grpc.CallOption) (*am.ListAgentVersionsResponse, error) {
	return &am.ListAgentVersionsResponse{Lock: c.lock}, nil
}

func (c *haltClient) ListVersionFailures(_ context.Context, in *am.ListVersionFailuresRequest, _ ...grpc.CallOption) (*am.ListVersionFailuresResponse, error) {
	c.listed = in
	return c.failures, c.err
}

func (c *haltClient) ResumeAgentVersion(_ context.Context, in *am.ResumeAgentVersionRequest, _ ...grpc.CallOption) (*am.ResumeAgentVersionResponse, error) {
	c.resumed = in
	return &am.ResumeAgentVersionResponse{}, c.err
}

func (c *haltClient) UnlockAgentUpgrades(_ context.Context, in *am.UnlockAgentUpgradesRequest, _ ...grpc.CallOption) (*am.UnlockAgentUpgradesResponse, error) {
	c.unlocked = in
	return &am.UnlockAgentUpgradesResponse{}, c.err
}

// serveUpgrades gửi một yêu cầu qua Gateway có client, người gọi do auth quyết.
func serveUpgrades(t *testing.T, auth iam.IdentityAccessServiceClient, client *haltClient, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	handler, err := apigateway.NewHandler(auth, nil, "https://console.test", dist, apigateway.WithAgentUpgrades(client))
	require.NoError(t, err)
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

// TestUpgradeLockJSON (06.21 mục 10.1, 12.4): người mở được khoá thấy các đích và chuỗi băm; người khác chỉ thấy khoá và giờ
// khoá. Không nhóm nào có đích thì targets là mảng rỗng, không phải vắng.
func TestUpgradeLockJSON(t *testing.T) {
	auth := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "administrator", action: "packages.read"}
	at := timestamppb.New(time.Date(2026, 12, 30, 14, 5, 0, 0, time.UTC))
	digest := []byte(strings.Repeat("\xab", 32))
	get := func(lock *am.AgentUpgradeLock) string {
		w := serveUpgrades(t, auth, &haltClient{lock: lock}, http.MethodGet, "/api/v1/agent-versions", "")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		return w.Body.String()
	}
	require.JSONEq(t, `{"versions":[],"lock":{"lock_id":"`+sampleGroup+`","locked_at":"2026-12-30T14:05:00Z"}}`,
		get(&am.AgentUpgradeLock{LockId: sampleGroup, LockedAt: at}))
	require.JSONEq(t, `{"versions":[],"lock":{"lock_id":"`+sampleGroup+`","locked_at":"2026-12-30T14:05:00Z","targets":[],
		"targets_digest":"`+strings.Repeat("ab", 32)+`"}}`, get(&am.AgentUpgradeLock{LockId: sampleGroup, LockedAt: at, TargetsDigest: digest}))
	require.JSONEq(t, `{"versions":[],"lock":{"lock_id":"`+sampleGroup+`","locked_at":"2026-12-30T14:05:00Z",
		"targets":[{"version":"1.1.0","groups":[{"group_id":"`+sampleGroup+`","name":"Kế toán","outside_scope":false}],
			"upgrade":38,"downgrade":2,"unseen":4,"failed":9,"blocked":"halted"},
			{"version":"1.0.0","groups":[],"upgrade":0,"downgrade":0,"unseen":0,"failed":0,"blocked":null}],
		"targets_digest":"`+strings.Repeat("ab", 32)+`"}}`, get(&am.AgentUpgradeLock{LockId: sampleGroup, LockedAt: at, TargetsDigest: digest,
		Targets: []*am.UnlockTarget{
			{Version: "1.1.0", Groups: []*am.GroupRef{{GroupId: sampleGroup, Name: "Kế toán"}}, Upgrade: 38, Downgrade: 2, Unseen: 4, Failed: 9, Blocked: "halted"},
			{Version: "1.0.0"},
		}}))
}

// TestVersionFailuresRoute (06.21 mục 12.4): chuyển đúng người xem, phiên bản và phân trang; trả cả số Máy ngoài phạm vi.
func TestVersionFailuresRoute(t *testing.T) {
	const path = "/api/v1/agent-versions/1.1.0/failures"
	auth := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "administrator", action: "packages.read"}
	client := &haltClient{failures: &am.ListVersionFailuresResponse{OutsideScope: 3, NextCursor: "c2", Items: []*am.VersionFailure{
		{
			MachineId: sampleMachineID, AgentId: commandAgent, Hostname: "PC-01", Group: &am.GroupRef{GroupId: sampleGroup, Name: "Kế toán"},
			FromVersion: "1.0.0", Reason: "start_failed", Detail: "thoát mã 3", Retryable: true,
			FailedAt: timestamppb.New(time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)),
		},
		{MachineId: sampleMachineID, AgentId: commandAgent, Reason: "silent", FailedAt: timestamppb.New(time.Date(2026, 12, 30, 7, 0, 0, 0, time.UTC))},
	}}}
	w := serveUpgrades(t, auth, client, http.MethodGet, path+"?limit=20&cursor=c1", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.True(t, proto.Equal(&am.ListVersionFailuresRequest{Actor: policyActor(), Version: "1.1.0", Limit: 20, Cursor: "c1"}, client.listed), client.listed)
	require.JSONEq(t, `{"next_cursor":"c2","outside_scope":3,"items":[
		{"machine_id":"`+sampleMachineID+`","agent_id":"`+commandAgent+`","hostname":"PC-01",
			"group":{"group_id":"`+sampleGroup+`","name":"Kế toán","outside_scope":false},"from_version":"1.0.0","reason":"start_failed",
			"detail":"thoát mã 3","failed_at":"2026-12-30T08:00:00Z","retryable":true},
		{"machine_id":"`+sampleMachineID+`","agent_id":"`+commandAgent+`","hostname":"","group":null,"from_version":null,"reason":"silent",
			"detail":null,"failed_at":"2026-12-30T07:00:00Z","retryable":false}]}`, w.Body.String())

	client = &haltClient{failures: &am.ListVersionFailuresResponse{}}
	require.JSONEq(t, `{"items":[],"next_cursor":null,"outside_scope":0}`, serveUpgrades(t, auth, client, http.MethodGet, path, "").Body.String())
	require.Zero(t, client.listed.GetLimit(), "thiếu limit thì Agent Management dùng mặc định")
	for _, query := range []string{"?limit=0", "?limit=101", "?sort=name", "?cursor=a&cursor=b"} {
		client = &haltClient{}
		requireCommandError(t, serveUpgrades(t, auth, client, http.MethodGet, path+query, ""), http.StatusBadRequest, "INVALID_REQUEST")
		require.Nil(t, client.listed, query)
	}
	client = &haltClient{err: rpcerr.New(codes.InvalidArgument, "agentmanagement.edr", "INVALID_REQUEST", "chi tiết nội bộ")}
	requireCommandError(t, serveUpgrades(t, auth, client, http.MethodGet, path, ""), http.StatusBadRequest, "INVALID_REQUEST")
}

// TestResumeAndUnlockRoutes (06.21 mục 12.4, 13): hai tuyến ghi chuyển đúng người bấm và thân, trả 204; thân sai khuôn dừng ở
// Gateway; mỗi lý do từ chối ra 409 cùng tên; không có quyền hay token CSRF thì không gọi.
func TestResumeAndUnlockRoutes(t *testing.T) {
	const resume, unlock = "/api/v1/agent-versions/1.1.0/resume", "/api/v1/agent-upgrades/unlock"
	const resumeBody = `{"halt_id":"` + sampleGroup + `"}`
	digest := strings.Repeat("ab", 32)
	unlockBody := `{"lock_id":"` + sampleGroup + `","targets_digest":"` + digest + `"}`
	admin := administrator("packages.write")

	client := &haltClient{}
	w := serveUpgrades(t, admin, client, http.MethodPost, resume, resumeBody)
	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	require.True(t, proto.Equal(&am.ResumeAgentVersionRequest{Actor: policyActor(), Version: "1.1.0", HaltId: sampleGroup}, client.resumed), client.resumed)
	w = serveUpgrades(t, admin, client, http.MethodPost, unlock, unlockBody)
	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	require.True(t, proto.Equal(&am.UnlockAgentUpgradesRequest{Actor: policyActor(), LockId: sampleGroup, TargetsDigest: []byte(strings.Repeat("\xab", 32))}, client.unlocked), client.unlocked)

	for name, bad := range map[string]struct{ target, body string }{
		"cho chạy tiếp có trường lạ": {resume, `{"halt_id":"x","force":true}`},
		"cho chạy tiếp thân rỗng":    {resume, ``},
		"mở khoá thiếu chuỗi băm":    {unlock, `{"lock_id":"` + sampleGroup + `"}`},
		"chuỗi băm không phải hex":   {unlock, `{"lock_id":"` + sampleGroup + `","targets_digest":"zz"}`},
		"chuỗi băm ngắn":             {unlock, `{"lock_id":"` + sampleGroup + `","targets_digest":"abab"}`},
		"mở khoá có trường lạ":       {unlock, `{"lock_id":"x","targets_digest":"` + digest + `","force":true}`},
	} {
		t.Run(name, func(t *testing.T) {
			client := &haltClient{}
			requireCommandError(t, serveUpgrades(t, admin, client, http.MethodPost, bad.target, bad.body), http.StatusBadRequest, "INVALID_REQUEST")
			require.Nil(t, client.resumed)
			require.Nil(t, client.unlocked)
		})
	}
	for _, tt := range []struct{ target, body, reason string }{
		{resume, resumeBody, "VERSION_NOT_HALTED"},
		{unlock, unlockBody, "UPGRADES_NOT_LOCKED"},
		{unlock, unlockBody, "UPGRADE_TARGETS_CHANGED"},
	} {
		client := &haltClient{err: rpcerr.New(codes.FailedPrecondition, "agentmanagement.edr", tt.reason, "chi tiết nội bộ")}
		w := serveUpgrades(t, admin, client, http.MethodPost, tt.target, tt.body)
		requireCommandError(t, w, http.StatusConflict, tt.reason)
		require.NotContains(t, w.Body.String(), "nội bộ")
	}
	for _, target := range [][2]string{{resume, resumeBody}, {unlock, unlockBody}} {
		client := &haltClient{}
		denied := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_FORBIDDEN, role: "soc_analyst", action: "packages.write"}
		requireCommandError(t, serveUpgrades(t, denied, client, http.MethodPost, target[0], target[1]), http.StatusForbidden, "FORBIDDEN")
		var asked []string
		requireCommandError(t, serveUpgrades(t, csrfAuth{admin, []byte("token của phiên"), &asked}, client, http.MethodPost, target[0], target[1]),
			http.StatusForbidden, "CSRF_INVALID")
		require.Nil(t, client.resumed)
		require.Nil(t, client.unlocked)
	}
}
