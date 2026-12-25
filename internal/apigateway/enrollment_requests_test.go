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

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// approvalClient giả ApproveEnrollmentRequest của Agent Management, luôn trả err.
type approvalClient struct {
	am.AgentAdministrationServiceClient // Nhúng để các RPC khác vẫn thoả interface.
	err                                 error
}

// ApproveEnrollmentRequest trả lỗi đã đặt.
func (c approvalClient) ApproveEnrollmentRequest(context.Context, *am.ApproveEnrollmentRequestRequest, ...grpc.CallOption) (*am.ApproveEnrollmentRequestResponse, error) {
	return nil, c.err
}

// TestApproveEnrollmentAfterMachineMoved kiểm duyệt cài lại khi Máy vừa được chuyển nhóm trả 409 với mã riêng. Dùng lại
// APPROVAL_STALE thì Console bảo người dùng cài lại từ đầu, trong khi chỉ cần xem lại rồi duyệt lần nữa (LLD 9.3 mục
// 22.4).
func TestApproveEnrollmentAfterMachineMoved(t *testing.T) {
	for _, reason := range []string{"APPROVAL_GROUP_CHANGED", "APPROVAL_STALE"} {
		t.Run(reason, func(t *testing.T) {
			dist := t.TempDir()
			writeConsoleIndex(t, dist)
			auth := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "administrator", action: "enrollment.decide", all: true}
			client := approvalClient{err: rpcerr.New(codes.FailedPrecondition, "agentmanagement.edr", reason, "bí mật")}
			handler, err := apigateway.NewHandler(auth, client, "https://console.test", dist)
			require.NoError(t, err)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/enrollment-requests/"+sampleCommandID+"/approve",
				strings.NewReader(`{"expected_agent_id":"`+commandAgent+`"}`))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			requireCommandError(t, w, http.StatusConflict, reason)
			require.Equal(t, reason == "APPROVAL_GROUP_CHANGED", strings.Contains(w.Body.String(), "rồi duyệt"))
		})
	}
}
