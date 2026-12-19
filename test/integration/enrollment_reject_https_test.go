package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
)

// checkEnrollmentRejectHTTPS kiểm ticket 16 mục 5 qua REST của Console:
// Administrator từ chối hồ sơ chờ duyệt bằng HTTPS qua API Gateway, có kiểm
// toán gắn đúng người dùng, lần Enroll sau của bản cài nhận
// APPROVAL_REJECTED, còn SOC Analyst và Read-only nhận 403.
//
// Tham số: l là lab chung của TestEnrollmentTokenHTTPS; admin và limited là
// các phiên Console đã đăng nhập; call gửi yêu cầu như trình duyệt và kiểm
// mã HTTP cùng mã lỗi mong đợi.
func checkEnrollmentRejectHTTPS(t *testing.T, l *lab, admin tokenConsoleSession, limited []tokenConsoleSession,
	call func(tokenConsoleSession, string, string, string, int, string) ([]byte, []*http.Cookie),
) {
	t.Helper()
	guid := uuid.NewString()
	old, err := l.enrollRaw(t, pendingEnrollInput(t, l.createToken(t, 1), guid))
	require.NoError(t, err)
	token := l.createToken(t, 1)
	in := pendingEnrollInput(t, token, guid)
	_, err = l.enrollRaw(t, in)
	wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")

	// Tìm hồ sơ của đúng bản cài qua chính danh sách REST mà Console dùng.
	const requestsPath = "/enrollment-requests"
	var page struct {
		Items []struct {
			RequestID string `json:"request_id"`
			Incoming  struct {
				InstallID string `json:"install_id"`
			}
		}
	}
	data, _ := call(admin, http.MethodGet, requestsPath, "", http.StatusOK, "")
	require.NoError(t, json.Unmarshal(data, &page))
	var requestID string
	for _, item := range page.Items {
		if item.Incoming.InstallID == in.GetInstallId() {
			requestID = item.RequestID
		}
	}
	require.NoError(t, uuid.Validate(requestID), "không thấy hồ sơ chờ duyệt trong danh sách")
	reject := requestsPath + "/" + requestID + "/reject"
	body := fmt.Sprintf(`{"expected_agent_id":%q}`, old.GetAgentId())

	// Người thiếu quyền, thiếu CSRF hay gửi sai đầu vào đều không đổi hồ sơ.
	for _, user := range limited {
		call(user, http.MethodPost, reject, body, http.StatusForbidden, "FORBIDDEN")
	}
	call(tokenConsoleSession{cookie: admin.cookie}, http.MethodPost, reject, body, http.StatusForbidden, "CSRF_INVALID")
	call(admin, http.MethodPost, reject, `{}`, http.StatusBadRequest, "INVALID_REQUEST")
	pending, _ := call(admin, http.MethodGet, requestsPath+"/"+requestID, "", http.StatusOK, "")
	require.Contains(t, string(pending), `"status":"pending"`)

	// Administrator từ chối; gửi lại cùng quyết định trả cùng bản chiếu.
	data, _ = call(admin, http.MethodPost, reject, body, http.StatusOK, "")
	var rejected struct {
		Status    string `json:"status"`
		RequestID string `json:"request_id"`
	}
	require.NoError(t, json.Unmarshal(data, &rejected))
	require.Equal(t, "rejected", rejected.Status)
	require.Equal(t, requestID, rejected.RequestID)
	retry, _ := call(admin, http.MethodPost, reject, body, http.StatusOK, "")
	require.JSONEq(t, string(data), string(retry))

	// Agent hỏi lại bằng đúng bản cài thì dừng với APPROVAL_REJECTED, không
	// mất lượt; Agent cũ vẫn hiện hành với chứng chỉ chưa bị thu hồi.
	_, err = l.enrollRaw(t, in)
	wantEnrollError(t, err, codes.PermissionDenied, "APPROVAL_REJECTED")
	require.Zero(t, l.tokenUses(t, token))
	stored := l.storedAgent(t, old.GetAgentId())
	require.Equal(t, "active", stored.lifecycle)
	require.False(t, stored.revoked)

	// Đúng một bản ghi kiểm toán thành công, gắn với người dùng Console.
	var audits int
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
		SELECT count(*) FROM audit_events
		WHERE action = 'enrollment_request.reject' AND object_id = $1 AND actor_id = $2 AND outcome = 'success'`,
		requestID, admin.ID).Scan(&audits))
	require.Equal(t, 1, audits)
}
