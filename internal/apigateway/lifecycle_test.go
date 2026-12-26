package apigateway_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"log"
	"log/slog"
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

// lifecycleClient giả đường vòng đời Agent của Agent Management: ghi lại yêu cầu cuối, trả câu trả lời đặt sẵn.
type lifecycleClient struct {
	in         proto.Message                     // Yêu cầu gần nhất; nil là Gateway chưa gọi.
	unenrolled *am.UnenrollAgentResponse         // Trả cho UnenrollAgent.
	issued     *am.IssueUninstallCodeResponse    // Trả cho IssueUninstallCode.
	rotated    *am.RotateUninstallSecretResponse // Trả cho RotateUninstallSecret.
	err        error                             // Lỗi trả kèm mọi câu trả lời, nếu có.
}

// UnenrollAgent lưu yêu cầu rồi trả unenrolled và err đã đặt.
func (c *lifecycleClient) UnenrollAgent(_ context.Context, in *am.UnenrollAgentRequest, _ ...grpc.CallOption) (*am.UnenrollAgentResponse, error) {
	c.in = in
	return c.unenrolled, c.err
}

// IssueUninstallCode lưu yêu cầu rồi trả issued và err đã đặt.
func (c *lifecycleClient) IssueUninstallCode(_ context.Context, in *am.IssueUninstallCodeRequest, _ ...grpc.CallOption) (*am.IssueUninstallCodeResponse, error) {
	c.in = in
	return c.issued, c.err
}

// RotateUninstallSecret lưu yêu cầu rồi trả rotated và err đã đặt.
func (c *lifecycleClient) RotateUninstallSecret(_ context.Context, in *am.RotateUninstallSecretRequest, _ ...grpc.CallOption) (*am.RotateUninstallSecretResponse, error) {
	c.in = in
	return c.rotated, c.err
}

const (
	lifecyclePath = "/api/v1/machines/" + sampleMachineID + "/agents/" + commandAgent
	// sampleCode là mã ở LLD 9.7 mục 4.2. Nó không được có mặt ở đâu ngoài thân phản hồi 201.
	sampleCode = "10G7-0RD7-XVR3-5Z0Y"
)

var (
	issuedAt  = timestamppb.New(time.Date(2027, 1, 4, 2, 0, 0, 0, time.UTC)) // 09:00 thứ Hai của ví dụ ở LLD 9.7 mục 2.
	expiresAt = timestamppb.New(time.Date(2027, 1, 5, 2, 0, 0, 0, time.UTC))
)

// answering trả một client trả lời đúng hợp đồng cho cả ba thao tác.
func answering() *lifecycleClient {
	return &lifecycleClient{
		unenrolled: &am.UnenrollAgentResponse{
			Unenrollment:   &am.AgentUnenrollment{UnenrolledAt: issuedAt, UnenrolledByName: "hoa", Reason: "chuyển phòng Kinh doanh"},
			ClosedRequests: 1,
		},
		issued: &am.IssueUninstallCodeResponse{Code: sampleCode, Record: &am.UninstallCodeRecord{
			IssuedAt: issuedAt, ExpiresAt: expiresAt, IssuedByName: "hoa", Reason: "thanh lý, biên bản 12", Status: "usable",
		}},
		rotated: &am.RotateUninstallSecretResponse{Rotation: &am.SecretRotation{RequestedAt: issuedAt, RequestedByName: "hoa", Reason: "nghi lộ"}},
	}
}

// lifecycleRoute là một trong ba tuyến của LLD 9.7 mục 8.4 cùng yêu cầu hợp lệ và câu trả lời của nó.
type lifecycleRoute struct {
	name, path, action string
	reason, body       string        // Thân yêu cầu, và lý do nằm trong nó để bài kiểm thay bằng chữ khác.
	want               proto.Message // Yêu cầu gRPC phải tới Agent Management, chưa có actor.
	code               int           // Mã HTTP khi thành công.
	json               string        // Thân khi thành công, chép từ LLD.
}

var lifecycleRoutes = []lifecycleRoute{
	{"huỷ đăng ký", lifecyclePath + "/unenroll", "agents.unenroll", "  chuyển phòng Kinh doanh ", `{"reason":"  chuyển phòng Kinh doanh "}`,
		&am.UnenrollAgentRequest{MachineId: sampleMachineID, AgentId: commandAgent, Reason: "chuyển phòng Kinh doanh"},
		http.StatusOK, `{"unenrolled_at":"2027-01-04T02:00:00Z","unenrolled_by":"hoa","reason":"chuyển phòng Kinh doanh","existing":false,"closed_requests":1}`},
	{"lấy mã gỡ", lifecyclePath + "/uninstall-codes", "uninstall_codes.write", "thanh lý, biên bản 12", `{"reason":"thanh lý, biên bản 12","expires_in_seconds":86400}`,
		&am.IssueUninstallCodeRequest{MachineId: sampleMachineID, AgentId: commandAgent, Reason: "thanh lý, biên bản 12", ExpiresInSeconds: 86400},
		http.StatusCreated, `{"code":"` + sampleCode + `","issued_at":"2027-01-04T02:00:00Z","expires_at":"2027-01-05T02:00:00Z"}`},
	{"cấp lại bí mật", lifecyclePath + "/uninstall-secret/rotate", "uninstall_codes.write", "nghi lộ", `{"reason":"nghi lộ"}`,
		&am.RotateUninstallSecretRequest{MachineId: sampleMachineID, AgentId: commandAgent, Reason: "nghi lộ"},
		http.StatusAccepted, `{"requested_at":"2027-01-04T02:00:00Z","requested_by":"hoa","existing":false}`},
}

// lifecycleDo gửi POST body tới path với quyết định và danh tính do auth trả. client nil là Gateway chưa được gắn đường
// vòng đời Agent.
func lifecycleDo(t *testing.T, auth iam.IdentityAccessServiceClient, client am.AgentLifecycleServiceClient, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	handler, err := apigateway.NewHandler(auth, nil, "https://console.test", dist, apigateway.WithAgentLifecycle(client))
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

// administrator là phiên Administrator được phép làm action.
func administrator(action string) eventAuth {
	return eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "administrator", action: action}
}

// TestLifecycleRoutes kiểm ba tuyến: từng trường tới đúng Agent Management, lý do đã cắt khoảng trắng, danh tính lấy từ phiên
// đã kiểm, và khuôn JSON của LLD 9.7 mục 8.4. Phản hồi nào cũng cấm lưu đệm, vì một trong ba chứa mã.
func TestLifecycleRoutes(t *testing.T) {
	for _, route := range lifecycleRoutes {
		t.Run(route.name, func(t *testing.T) {
			client := answering()
			w := lifecycleDo(t, administrator(route.action), client, route.path, route.body)
			require.Equal(t, route.code, w.Code, w.Body.String())
			require.JSONEq(t, route.json, w.Body.String())
			require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
			want := proto.Clone(route.want)
			want.ProtoReflect().Set(want.ProtoReflect().Descriptor().Fields().ByName("actor"), protoValue(policyActor()))
			require.True(t, proto.Equal(want, client.in), "muốn %v, có %v", want, client.in)
		})
	}
	// Hai người cùng bấm: lần huỷ và lần cấp lại đang có được trả lại, với dấu existing.
	client := answering()
	client.unenrolled.Existing, client.rotated.Existing = true, true
	for _, i := range []int{0, 2} {
		w := lifecycleDo(t, administrator(lifecycleRoutes[i].action), client, lifecycleRoutes[i].path, lifecycleRoutes[i].body)
		require.JSONEq(t, strings.Replace(lifecycleRoutes[i].json, `"existing":false`, `"existing":true`, 1), w.Body.String())
	}
}

// TestLifecycleRoutesRefuseBadInput kiểm yêu cầu sai khuôn dừng ở Gateway với 400, không thao tác nào chạy (LLD 9.7 mục 13,
// Đ2). Đúng ranh giới thì đi tiếp.
func TestLifecycleRoutesRefuseBadInput(t *testing.T) {
	for _, route := range lifecycleRoutes {
		withReason := func(text string) string { return strings.Replace(route.body, route.reason, text, 1) }
		for _, tt := range []struct{ name, path, body string }{
			{"không phải JSON", route.path, "huỷ"},
			{"thân rỗng", route.path, ""},
			{"null", route.path, "null"},
			{"trường lạ", route.path, strings.Replace(route.body, "{", `{"force":true,`, 1)},
			{"người thực hiện tự khai", route.path, strings.Replace(route.body, "{", `{"unenrolled_by":"minh",`, 1)},
			{"thân quá 4 KiB", route.path, route.body + strings.Repeat(" ", 4<<10)},
			{"có tham số trên địa chỉ", route.path + "?dry_run=true", route.body},
			{"Máy sai dạng", strings.Replace(route.path, sampleMachineID, "KT-05", 1), route.body},
			{"bản cài sai dạng", strings.Replace(route.path, commandAgent, "1", 1), route.body},
			{"bản cài toàn số 0", strings.Replace(route.path, commandAgent, "00000000-0000-0000-0000-000000000000", 1), route.body},
			{"thiếu lý do", route.path, strings.Replace(route.body, `"reason"`, `"ly_do"`, 1)},
			{"lý do trống", route.path, withReason("")},
			{"lý do toàn khoảng trắng", route.path, withReason("  ")},
			{"lý do 501 ký tự", route.path, withReason(strings.Repeat("ế", 501))},
			{"lý do có xuống dòng", route.path, withReason(`thanh lý\nbiên bản`)},
			{"lý do có dấu tách dòng", route.path, withReason(`thanh lý\u2028biên bản`)},
			{"lý do có NUL", route.path, withReason(`a\u0000b`)},
		} {
			t.Run(route.name+"/"+tt.name, func(t *testing.T) {
				client := answering()
				requireCommandError(t, lifecycleDo(t, administrator(route.action), client, tt.path, tt.body), http.StatusBadRequest, "INVALID_REQUEST")
				require.Nil(t, client.in)
			})
		}
		t.Run(route.name+"/lý do đúng 500 ký tự có dấu", func(t *testing.T) {
			w := lifecycleDo(t, administrator(route.action), answering(), route.path, withReason(strings.Repeat("ế", 500)))
			require.Equal(t, route.code, w.Code, w.Body.String())
		})
	}

	issue := lifecycleRoutes[1]
	for ttl, code := range map[string]int{
		"3600": http.StatusCreated, "604800": http.StatusCreated, // Đúng 1 giờ và đúng 7 ngày.
		"3540": http.StatusBadRequest, "3599": http.StatusBadRequest, "604801": http.StatusBadRequest, "0": http.StatusBadRequest,
		"-86400": http.StatusBadRequest, "86400.5": http.StatusBadRequest, `"86400"`: http.StatusBadRequest, "null": http.StatusBadRequest,
		"9223372036854775807": http.StatusBadRequest, // Nhân sang nano giây thì tràn; không được lọt vào khoảng.
	} {
		t.Run("hạn "+ttl, func(t *testing.T) {
			w := lifecycleDo(t, administrator(issue.action), answering(), issue.path, strings.Replace(issue.body, "86400", ttl, 1))
			require.Equal(t, code, w.Code, w.Body.String())
		})
	}
}

// csrfAuth giả Identity & Access cho phép CSRF: chỉ cho qua khi Gateway chuyển đúng token, Origin và mẫu tuyến.
type csrfAuth struct {
	eventAuth
	token []byte    // Token của phiên.
	asked *[]string // Mẫu tuyến của các lần Check, để biết Gateway hỏi đúng tuyến.
}

// Check trả CSRF_INVALID khi thiếu hoặc sai token, hoặc sai Origin; còn lại như eventAuth.
func (a csrfAuth) Check(ctx context.Context, in *iam.CheckRequest, opts ...grpc.CallOption) (*iam.CheckResponse, error) {
	s := in.GetSession()
	*a.asked = append(*a.asked, s.GetMethod()+" "+s.GetRouteTemplate())
	if !bytes.Equal(s.GetCsrfToken(), a.token) || s.GetOrigin() != "https://console.test" {
		return &iam.CheckResponse{Decision: iam.CheckDecision_CHECK_DECISION_CSRF_INVALID}, nil
	}
	return a.eventAuth.Check(ctx, in, opts...)
}

// TestLifecycleRoutesNeedPermissionAndCSRF kiểm người không có quyền gọi thẳng cả ba tuyến nhận 403, thiếu CSRF hay sai
// Origin nhận 403, Gateway chưa gắn client trả 503, và Identity & Access cấp hành động khác thì Gateway dừng. Không ca nào
// chạm Agent Management.
func TestLifecycleRoutesNeedPermissionAndCSRF(t *testing.T) {
	token := []byte("32-byte-csrf-token-for-test-only")
	for _, route := range lifecycleRoutes {
		t.Run(route.name, func(t *testing.T) {
			client := answering()
			for _, role := range []string{"soc_analyst", "read_only"} {
				denied := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_FORBIDDEN, role: role, action: route.action}
				requireCommandError(t, lifecycleDo(t, denied, client, route.path, route.body), http.StatusForbidden, "FORBIDDEN")
			}
			requireCommandError(t, lifecycleDo(t, administrator(route.action), nil, route.path, route.body), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")
			requireCommandError(t, lifecycleDo(t, administrator("machines.read"), client, route.path, route.body), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")

			dist := t.TempDir()
			writeConsoleIndex(t, dist)
			var asked []string
			handler, err := apigateway.NewHandler(csrfAuth{administrator(route.action), token, &asked}, nil, "https://console.test", dist, apigateway.WithAgentLifecycle(client))
			require.NoError(t, err)
			send := func(method, origin, csrf string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(method, route.path, strings.NewReader(route.body))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Origin", origin)
				req.Header.Set("X-CSRF-Token", csrf)
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, req)
				return w
			}
			good := base64.RawURLEncoding.EncodeToString(token)
			requireCommandError(t, send(http.MethodPost, "https://console.test", ""), http.StatusForbidden, "CSRF_INVALID")
			requireCommandError(t, send(http.MethodPost, "https://evil.test", good), http.StatusForbidden, "CSRF_INVALID")
			// Không có tuyến GET nào trả lại mã hay đổi trạng thái.
			require.Equal(t, http.StatusNotFound, send(http.MethodGet, "https://console.test", good).Code)
			require.Nil(t, client.in)
			require.Equal(t, route.code, send(http.MethodPost, "https://console.test", good).Code)
			template := "/api/v1/machines/{machine_id}/agents/{agent_id}" + strings.TrimPrefix(route.path, lifecyclePath)
			require.Equal(t, []string{"POST " + template, "POST " + template, "POST " + template}, asked)
		})
	}
}

// TestLifecycleErrorsMapToHTTP kiểm bảng mã lỗi của LLD 9.7 mục 8.4 ở cả ba tuyến, và lời nội bộ không lọt ra ngoài.
func TestLifecycleErrorsMapToHTTP(t *testing.T) {
	const domain = "agentmanagement.edr"
	const internal = "chi tiết nội bộ" // Lời của RPC. Không dùng chữ của requireCommandError, vì hai câu trả cho người dùng có chữ đó.
	refused := func(reason string) error { return rpcerr.New(codes.FailedPrecondition, domain, reason, internal) }
	ended := func(reason string) error {
		return rpcerr.NewMetadata(codes.FailedPrecondition, domain, "AGENT_ENDED", internal, map[string]string{"ended_reason": reason, "khác": internal})
	}
	for _, tt := range []struct {
		name string
		err  error
		code int
		body string
		more string // Phần thân lỗi phải có thêm.
	}{
		{"sai khuôn", rpcerr.New(codes.InvalidArgument, domain, "INVALID_REQUEST", internal), http.StatusBadRequest, "INVALID_REQUEST", ""},
		{"sai vai trò hoặc ngoài phạm vi nhóm", rpcerr.New(codes.PermissionDenied, domain, "FORBIDDEN", internal), http.StatusForbidden, "FORBIDDEN", ""},
		{"không có cặp Máy và bản cài", rpcerr.New(codes.NotFound, domain, "NOT_FOUND", internal), http.StatusNotFound, "NOT_FOUND", ""},
		{"đã bị thay", ended("replaced"), http.StatusConflict, "AGENT_ENDED", `"ended_reason":"replaced"`},
		{"đã huỷ đăng ký", ended("unenrolled"), http.StatusConflict, "AGENT_ENDED", `"ended_reason":"unenrolled"`},
		{"đã gỡ", ended("uninstalled"), http.StatusConflict, "AGENT_ENDED", `"ended_reason":"uninstalled"`},
		{"chứng chỉ bị thu hồi", ended("certificate_revoked"), http.StatusConflict, "AGENT_ENDED", `"ended_reason":"certificate_revoked"`},
		{"chứng chỉ hết hạn", ended("certificate_expired"), http.StatusConflict, "AGENT_ENDED", `"ended_reason":"certificate_expired"`},
		{"đã kết thúc, không nói vì sao", refused("AGENT_ENDED"), http.StatusConflict, "AGENT_ENDED", `"ended_reason":null`},
		{"đã kết thúc, lý do lạ", ended(internal), http.StatusConflict, "AGENT_ENDED", `"ended_reason":null`},
		{"Agent chưa biết kiểm mã", refused("AGENT_UNSUPPORTED"), http.StatusConflict, "AGENT_UNSUPPORTED", ""},
		{"chưa xác nhận bí mật", refused("UNINSTALL_SECRET_NOT_STORED"), http.StatusConflict, "UNINSTALL_SECRET_NOT_STORED", ""},
		{"đã báo mất bí mật", refused("UNINSTALL_SECRET_LOST"), http.StatusConflict, "UNINSTALL_SECRET_LOST", ""},
		{"lý do lạ", refused("LẠ"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE", ""},
		{"kiểm toán không ghi được", rpcerr.New(codes.Unavailable, domain, "SERVICE_UNAVAILABLE", internal), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE", ""},
		{"Agent Management dừng", status.Error(codes.Unavailable, internal), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE", ""},
		{"quá hạn RPC", status.Error(codes.DeadlineExceeded, internal), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE", ""},
		{"mTLS bị từ chối", status.Error(codes.PermissionDenied, internal), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE", ""},
		{"Agent Management bản cũ", status.Error(codes.Unimplemented, internal), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, route := range lifecycleRoutes {
				w := lifecycleDo(t, administrator(route.action), &lifecycleClient{err: tt.err}, route.path, route.body)
				require.Equal(t, tt.code, w.Code, w.Body.String())
				require.Contains(t, w.Body.String(), `"code":"`+tt.body+`"`)
				require.NotContains(t, w.Body.String(), internal)
				require.Contains(t, w.Body.String(), tt.more)
				require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
			}
		})
	}
}

// TestLifecycleIncompleteAnswer kiểm phản hồi thiếu phần chính là sai hợp đồng nên trả 503: Console không được báo đã huỷ, đã
// cấp hay đang chờ khi server không nói vậy.
func TestLifecycleIncompleteAnswer(t *testing.T) {
	for name, client := range map[string]*lifecycleClient{
		"rỗng": {unenrolled: &am.UnenrollAgentResponse{}, issued: &am.IssueUninstallCodeResponse{}, rotated: &am.RotateUninstallSecretResponse{}},
		"thiếu giờ": {
			unenrolled: &am.UnenrollAgentResponse{Unenrollment: &am.AgentUnenrollment{UnenrolledByName: "hoa"}},
			issued:     &am.IssueUninstallCodeResponse{Code: sampleCode, Record: &am.UninstallCodeRecord{IssuedAt: issuedAt}},
			rotated:    &am.RotateUninstallSecretResponse{Rotation: &am.SecretRotation{RequestedByName: "hoa"}},
		},
		"thiếu mã": {
			unenrolled: &am.UnenrollAgentResponse{},
			issued:     &am.IssueUninstallCodeResponse{Record: &am.UninstallCodeRecord{IssuedAt: issuedAt, ExpiresAt: expiresAt}},
			rotated:    &am.RotateUninstallSecretResponse{},
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, route := range lifecycleRoutes {
				w := lifecycleDo(t, administrator(route.action), client, route.path, route.body)
				requireCommandError(t, w, http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")
				require.NotContains(t, w.Body.String(), sampleCode)
			}
		})
	}
}

// TestUninstallCodeNeverLeaks kiểm mã gỡ chỉ có trong thân của phản hồi 201: không vào log của Gateway, không vào header, và
// không vào thông điệp lỗi kể cả khi lỗi của Agent Management lỡ chứa nó. Không chạy song song vì bài này thay logger chung
// của tiến trình.
func TestUninstallCodeNeverLeaks(t *testing.T) {
	var logged bytes.Buffer
	previous, flags := slog.Default(), log.Flags()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() {
		slog.SetDefault(previous)
		log.SetFlags(flags)
	})
	issue := lifecycleRoutes[1]
	w := lifecycleDo(t, administrator(issue.action), answering(), issue.path, issue.body)
	require.Equal(t, http.StatusCreated, w.Code)
	require.Equal(t, 1, strings.Count(w.Body.String(), sampleCode))
	for name, values := range w.Header() {
		require.NotContains(t, strings.Join(values, " "), sampleCode, name)
	}
	for _, code := range []codes.Code{codes.Internal, codes.FailedPrecondition, codes.Unavailable} {
		client := answering() // Trả kèm cả mã lẫn lỗi.
		client.err = rpcerr.NewMetadata(code, "agentmanagement.edr", "AGENT_ENDED", "mã "+sampleCode, map[string]string{"ended_reason": sampleCode})
		w = lifecycleDo(t, administrator(issue.action), client, issue.path, issue.body)
		require.GreaterOrEqual(t, w.Code, 400)
		require.NotContains(t, w.Body.String(), sampleCode)
	}
	require.NotContains(t, logged.String(), sampleCode)
}
