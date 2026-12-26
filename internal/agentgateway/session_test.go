package agentgateway

import (
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// Agent mà server không nhận ra chỉ được hẹn nối lại sau 5 phút, không nghe lý do nào làm nó xoá danh tính (LLD 9.7
// Đ10). Lý do có bằng chứng thì giữ nguyên, và lỗi hạ tầng vẫn hẹn ngắn như cũ.
func TestOpenSessionRefusalMapsToCloseReason(t *testing.T) {
	denied := func(reason am.OpenSessionErrorReason) error {
		return agentmanagementcontract.OpenSessionError(codes.PermissionDenied, reason, "bản giả từ chối")
	}
	for _, tt := range []struct {
		name  string
		fail  error
		want  uplink.CloseReason
		retry uint32
	}{
		{
			"server không có hồ sơ hoặc chứng chỉ ngoài thời hạn", denied(am.OpenSessionErrorReason_OPEN_SESSION_ERROR_REASON_NOT_RECOGNIZED),
			uplink.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE, 300_000,
		},
		{
			"bản cài đã kết thúc", denied(am.OpenSessionErrorReason_OPEN_SESSION_ERROR_REASON_UNENROLLED),
			uplink.CloseReason_CLOSE_REASON_UNENROLLED, 0,
		},
		{
			"chứng chỉ bị thu hồi khẩn cấp", denied(am.OpenSessionErrorReason_OPEN_SESSION_ERROR_REASON_CERT_REVOKED),
			uplink.CloseReason_CLOSE_REASON_CERT_REVOKED, 0,
		},
		{
			"Agent Management dừng", status.Error(codes.Unavailable, "kho dừng"),
			uplink.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE, 5_000,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := startHarness(t, &fakeManagement{openFail: tt.fail}, nil)
				agent := h.connect(t, "", &uplink.Hello{})
				require.Len(t, agent.frames(), 1, "không có HelloResult")
				require.Equal(t, tt.want, agent.closing().GetReason())
				require.Equal(t, tt.retry, agent.closing().GetRetryAfterMs())
			})
		})
	}
}

// Phiên bản mã gỡ trong Hello tới Agent Management nguyên vẹn và luôn có mặt: vắng nghĩa là Gateway bản cũ và Agent
// Management giữ giá trị đang lưu, nên Agent vừa lùi bản phải ra 0 chứ không ra vắng (LLD 9.7 mục 8.2).
func TestHelloUninstallCodeVersionReachesOpenSession(t *testing.T) {
	for name, version := range map[string]uint32{"Agent bản cũ": 0, "Agent biết kiểm mã": 1, "số ngoài khoảng, Agent Management lọc": 4_000} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := startHarness(t, &fakeManagement{}, nil)
				agent := h.connect(t, "", &uplink.Hello{UninstallCodeVersion: version})
				require.True(t, agent.frames()[0].GetHelloResult().GetAcceptsUninstallEvent(), "Agent chỉ gửi tin gỡ khi thấy cờ này")
				require.Len(t, h.management.opens, 1)
				require.NotNil(t, h.management.opens[0].UninstallCodeVersion)
				require.Equal(t, version, h.management.opens[0].GetUninstallCodeVersion())
			})
		})
	}
}
