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

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

const emailRuleID = "0b6c7a2e-5b8e-4f61-9a43-1c2d3e4f5a6b"

// emailRules giả bốn RPC quy tắc email của Alert Management.
type emailRules struct {
	alertsv1.EmailRuleServiceClient // Nhúng để thoả interface.

	listed  *alertsv1.ListEmailRulesRequest
	created *alertsv1.CreateEmailRuleRequest
	updated *alertsv1.UpdateEmailRuleRequest
	deleted *alertsv1.DeleteEmailRuleRequest
	err     error // Lỗi mọi RPC trả thay cho kết quả.
}

// emailRuleSample là một quy tắc đã lưu.
func emailRuleSample() *alertsv1.EmailRule {
	return &alertsv1.EmailRule{
		RuleId: emailRuleID, Revision: 3, UpdatedAt: timestamppb.New(time.Date(2026, 12, 28, 8, 0, 0, 5_000_000, time.UTC)),
		Spec: &alertsv1.EmailRuleSpec{
			Name: "Nghiêm trọng", MinSeverity: 5, Sources: []string{"rule", "ioc"},
			Recipients: []string{"soc@example.com"}, DigestMinutes: 1, Enabled: true,
		},
	}
}

const emailRuleBodyJSON = `{"name":"Nghiêm trọng","min_severity":5,"group_id":"","sources":["rule","ioc"],
	"recipients":["soc@example.com"],"digest_minutes":1,"enabled":true`

const emailRuleViewJSON = `{"rule_id":"` + emailRuleID + `",` + `"name":"Nghiêm trọng","min_severity":5,"group_id":"","sources":["rule","ioc"],
	"recipients":["soc@example.com"],"digest_minutes":1,"enabled":true,"revision":3,
	"updated_at":"2026-12-28T08:00:00.005Z","group_name":"","group_deleted":false}`

func (c *emailRules) ListEmailRules(_ context.Context, in *alertsv1.ListEmailRulesRequest, _ ...grpc.CallOption) (*alertsv1.ListEmailRulesResponse, error) {
	c.listed = in
	return &alertsv1.ListEmailRulesResponse{
		Rules: []*alertsv1.EmailRule{emailRuleSample()}, MaxRules: 100, PendingMatches: 2, ChangesPending: true,
		OldestPendingAt: timestamppb.New(time.Date(2026, 12, 28, 7, 0, 0, 0, time.UTC)), UndeliveredMatches: 1,
		ServerTime: timestamppb.New(time.Date(2026, 12, 28, 8, 30, 0, 0, time.UTC)),
	}, c.err
}

func (c *emailRules) CreateEmailRule(_ context.Context, in *alertsv1.CreateEmailRuleRequest, _ ...grpc.CallOption) (*alertsv1.CreateEmailRuleResponse, error) {
	c.created = in
	return &alertsv1.CreateEmailRuleResponse{Rule: emailRuleSample()}, c.err
}

func (c *emailRules) UpdateEmailRule(_ context.Context, in *alertsv1.UpdateEmailRuleRequest, _ ...grpc.CallOption) (*alertsv1.UpdateEmailRuleResponse, error) {
	c.updated = in
	return &alertsv1.UpdateEmailRuleResponse{Rule: emailRuleSample()}, c.err
}

func (c *emailRules) DeleteEmailRule(_ context.Context, in *alertsv1.DeleteEmailRuleRequest, _ ...grpc.CallOption) (*alertsv1.DeleteEmailRuleResponse, error) {
	c.deleted = in
	return &alertsv1.DeleteEmailRuleResponse{}, c.err
}

// callEmailRules dựng Gateway với Identity & Access cho phép email_rules.write rồi gửi một yêu cầu.
func callEmailRules(t *testing.T, client alertsv1.EmailRuleServiceClient, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	a := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "administrator", action: "email_rules.write", all: true}
	handler, err := apigateway.NewHandler(a, nil, "https://console.test", dist, apigateway.WithEmailRules(client))
	require.NoError(t, err)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

// Bốn tuyến chuyển đúng mọi trường, lấy người làm từ phiên đã kiểm và trả JSON đúng khuôn Console đọc.
func TestEmailRuleRoutes(t *testing.T) {
	t.Parallel()
	client := &emailRules{}
	w := callEmailRules(t, client, http.MethodGet, "/api/v1/email-rules", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"rules":[`+emailRuleViewJSON+`],"max_rules":100,"pending_matches":2,
		"oldest_pending_at":"2026-12-28T07:00:00.000Z","group_synced_at":null,"changes_pending":true,
		"undelivered_matches":1,"unevaluated_alerts":0,"server_time":"2026-12-28T08:30:00.000Z"}`, w.Body.String())
	require.True(t, client.listed.GetActor().GetAllGroups())
	require.NotEmpty(t, client.listed.GetRequestId())

	w = callEmailRules(t, client, http.MethodPost, "/api/v1/email-rules", emailRuleBodyJSON+"}")
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.JSONEq(t, emailRuleViewJSON, w.Body.String())
	require.Equal(t, "Nghiêm trọng", client.created.GetSpec().GetName())
	require.EqualValues(t, 5, client.created.GetSpec().GetMinSeverity())
	require.Equal(t, []string{"rule", "ioc"}, client.created.GetSpec().GetSources())
	require.Equal(t, []string{"soc@example.com"}, client.created.GetSpec().GetRecipients())
	require.EqualValues(t, 1, client.created.GetSpec().GetDigestMinutes())
	require.True(t, client.created.GetSpec().GetEnabled())
	require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.created.GetActor().GetUserId())

	w = callEmailRules(t, client, http.MethodPut, "/api/v1/email-rules/"+emailRuleID, emailRuleBodyJSON+`,"revision":3}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, emailRuleID, client.updated.GetRuleId())
	require.EqualValues(t, 3, client.updated.GetRevision())

	w = callEmailRules(t, client, http.MethodDelete, "/api/v1/email-rules/"+emailRuleID+"?revision=3", "")
	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	require.Equal(t, emailRuleID, client.deleted.GetRuleId())
	require.EqualValues(t, 3, client.deleted.GetRevision())
}

// Yêu cầu sai khuôn dừng ở Gateway, trước khi tới Alert Management.
func TestEmailRuleRoutesRejectMalformedRequests(t *testing.T) {
	t.Parallel()
	for name, request := range map[string][3]string{
		"trường lạ":           {http.MethodPost, "/api/v1/email-rules", emailRuleBodyJSON + `,"actor":{}}`},
		"tạo kèm số bản":      {http.MethodPost, "/api/v1/email-rules", emailRuleBodyJSON + `,"revision":1}`},
		"thân quá 8 KiB":      {http.MethodPost, "/api/v1/email-rules", `{"name":"` + strings.Repeat("a", 9<<10) + `"}`},
		"tham số lạ":          {http.MethodGet, "/api/v1/email-rules?all=1", ""},
		"sửa thiếu số bản":    {http.MethodPut, "/api/v1/email-rules/" + emailRuleID, emailRuleBodyJSON + "}"},
		"ID không phải UUID":  {http.MethodPut, "/api/v1/email-rules/1", emailRuleBodyJSON + `,"revision":1}`},
		"xoá thiếu số bản":    {http.MethodDelete, "/api/v1/email-rules/" + emailRuleID, ""},
		"xoá số bản không số": {http.MethodDelete, "/api/v1/email-rules/" + emailRuleID + "?revision=moi", ""},
		"xoá tên tham số cũ":  {http.MethodDelete, "/api/v1/email-rules/" + emailRuleID + "?version=1", ""},
	} {
		t.Run(name, func(t *testing.T) {
			client := &emailRules{}
			w := callEmailRules(t, client, request[0], request[1], request[2])
			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			require.Nil(t, client.listed)
			require.Nil(t, client.created)
			require.Nil(t, client.updated)
			require.Nil(t, client.deleted)
		})
	}
}

// Mỗi quyết định của Alert Management có mã HTTP riêng; lỗi khác là 503 và thông báo gRPC không đi ra.
func TestEmailRuleRoutesMapRefusals(t *testing.T) {
	t.Parallel()
	invalid, err := status.New(codes.InvalidArgument, "nội bộ").WithDetails(
		&errdetails.ErrorInfo{Reason: "VALIDATION_FAILED", Domain: "alert-management.edr"},
		&errdetails.BadRequest{FieldViolations: []*errdetails.BadRequest_FieldViolation{{Field: "recipients.1", Reason: "INVALID"}}},
	)
	require.NoError(t, err)
	refusal := func(code codes.Code, reason string) error {
		return rpcerr.New(code, "alert-management.edr", reason, "chi tiết nội bộ")
	}
	for name, tt := range map[string]struct {
		err  error
		code int
		body string
	}{
		"trường sai":     {invalid.Err(), http.StatusBadRequest, `"fields":{"recipients.1":"INVALID"}`},
		"bản cũ":         {refusal(codes.Aborted, "VERSION_CONFLICT"), http.StatusConflict, `"code":"VERSION_CONFLICT"`},
		"tên trùng":      {refusal(codes.AlreadyExists, "EMAIL_RULE_NAME"), http.StatusConflict, `"code":"EMAIL_RULE_NAME"`},
		"vượt trần":      {refusal(codes.FailedPrecondition, "EMAIL_RULE_LIMIT"), http.StatusConflict, `"code":"EMAIL_RULE_LIMIT"`},
		"nhóm lạ":        {refusal(codes.FailedPrecondition, "GROUP_UNKNOWN"), http.StatusConflict, `"code":"GROUP_UNKNOWN"`},
		"không còn":      {refusal(codes.NotFound, "EMAIL_RULE_NOT_FOUND"), http.StatusNotFound, `"code":"NOT_FOUND"`},
		"bị giới hạn":    {status.Error(codes.PermissionDenied, "x"), http.StatusForbidden, `"code":"FORBIDDEN"`},
		"không gọi được": {status.Error(codes.Unavailable, "chi tiết nội bộ"), http.StatusServiceUnavailable, `"code":"TEMPORARILY_UNAVAILABLE"`},
		"lỗi lạ":         {status.Error(codes.Internal, "chi tiết nội bộ"), http.StatusServiceUnavailable, `"code":"TEMPORARILY_UNAVAILABLE"`},
	} {
		t.Run(name, func(t *testing.T) {
			w := callEmailRules(t, &emailRules{err: tt.err}, http.MethodPost, "/api/v1/email-rules", emailRuleBodyJSON+"}")
			require.Equal(t, tt.code, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), tt.body)
			require.NotContains(t, w.Body.String(), "nội bộ")
		})
	}
}

// Chưa gắn Alert Management thì cả bốn tuyến trả 503.
func TestEmailRuleRoutesWithoutAlertManagement(t *testing.T) {
	t.Parallel()
	for _, request := range [][3]string{
		{http.MethodGet, "/api/v1/email-rules", ""},
		{http.MethodPost, "/api/v1/email-rules", emailRuleBodyJSON + "}"},
		{http.MethodPut, "/api/v1/email-rules/" + emailRuleID, emailRuleBodyJSON + `,"revision":1}`},
		{http.MethodDelete, "/api/v1/email-rules/" + emailRuleID + "?revision=1", ""},
	} {
		w := callEmailRules(t, nil, request[0], request[1], request[2])
		require.Equal(t, http.StatusServiceUnavailable, w.Code, request[1])
	}
}
