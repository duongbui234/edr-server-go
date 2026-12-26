package agentgateway

import (
	"context"
	"crypto/x509"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// leaf trả chứng chỉ của phiên ở dạng đã phân tích.
func (a *agentConn) leaf(t *testing.T) *x509.Certificate {
	t.Helper()
	leaf, err := x509.ParseCertificate(a.cert.Certificate[0])
	require.NoError(t, err)
	return leaf
}

// revoke đưa chứng chỉ của a vào danh sách của Agent Management giả ở thứ tự seq, chưa báo Gateway.
func (h *harness) revoke(t *testing.T, a *agentConn, seq int64, ended bool) {
	t.Helper()
	serial := agentmanagementcontract.SerialHex(a.leaf(t).SerialNumber)
	h.management.set(func(f *fakeManagement) {
		f.revoked = append(f.revoked, &am.RevokedCertificate{SerialHex: serial, RevocationSeq: seq, AgentEnded: ended})
	})
}

// Bản cài đã kết thúc thì Agent nghe UNENROLLED, còn thu hồi khẩn cấp thì nghe CERT_REVOKED (LLD 9.7 mục 3.3). Phiên
// đang mở và phiên mở lại bằng đúng chứng chỉ đó nghe như nhau, và phiên mở lại không tốn lời gọi OpenSession.
func TestRevokedCertificateClosesSessionByAgentState(t *testing.T) {
	for _, tt := range []struct {
		name  string
		ended bool
		want  uplink.CloseReason
	}{
		{"bản cài đã huỷ đăng ký, đã gỡ hoặc bị thay", true, uplink.CloseReason_CLOSE_REASON_UNENROLLED},
		{"thu hồi khẩn cấp, vẫn là Agent hiện hành", false, uplink.CloseReason_CLOSE_REASON_CERT_REVOKED},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := startHarness(t, &fakeManagement{}, nil)
				online := h.connect(t, "", &uplink.Hello{})
				other := h.connect(t, "", &uplink.Hello{})
				h.revoke(t, online, 1, tt.ended)
				require.NoError(t, h.revocations.refresh(t.Context(), false))

				require.False(t, online.open())
				require.Equal(t, tt.want, online.closing().GetReason())
				require.Zero(t, online.closing().GetRetryAfterMs(), "Agent không nối lại")
				require.True(t, other.open())

				again := h.connectWith(t, online.id, online.cert, &uplink.Hello{})
				require.Equal(t, tt.want, again.closing().GetReason())
				require.Len(t, h.management.opens, 2, "chứng chỉ trong danh sách thì không gọi OpenSession")
				require.Equal(t, certRevoked, h.revocations.standing(online.leaf(t)), "tải gói và Enroll không phân biệt hai trường hợp")
			})
		})
	}
}

// Chứng chỉ vào danh sách trong lúc Gateway còn hỏi bí mật mã gỡ thì Agent nhận lý do đóng thay cho HelloResult, và
// không bao giờ nhận bí mật vừa lấy về.
func TestCertificateRevokedWhileOpeningIsNotGreeted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		h := startHarness(t, &fakeManagement{getSecret: func(context.Context) (*am.GetUninstallSecretResponse, error) {
			<-release
			return pendingSecret(1, 0), nil
		}}, nil)
		agent := h.connect(t, "", &uplink.Hello{SupportsUninstallSecret: true})
		h.revoke(t, agent, 1, true)
		require.NoError(t, h.revocations.refresh(t.Context(), false))
		close(release)
		frames := agent.frames()
		require.Len(t, frames, 1)
		require.Equal(t, uplink.CloseReason_CLOSE_REASON_UNENROLLED, frames[0].GetSessionClosed().GetReason())
	})
}

// Huỷ đăng ký sau khi đã thu hồi khẩn cấp không sinh dòng thu hồi mới, nên lần hỏi phần mới không thấy gì. Lần nạp lại
// toàn bộ mới đổi lý do đóng phiên (LLD 9.7 mục 8.2).
func TestFullReloadPicksUpAgentEndedAfterRevocation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{}, nil)
		agent := h.connect(t, "", &uplink.Hello{})
		h.revoke(t, agent, 1, false)
		require.NoError(t, h.revocations.refresh(t.Context(), false))
		h.management.set(func(f *fakeManagement) {
			f.revoked = []*am.RevokedCertificate{{SerialHex: f.revoked[0].GetSerialHex(), RevocationSeq: 1, AgentEnded: true}}
		})
		require.NoError(t, h.revocations.refresh(t.Context(), false))
		require.Equal(t, uplink.CloseReason_CLOSE_REASON_CERT_REVOKED, h.connectWith(t, agent.id, agent.cert, &uplink.Hello{}).closing().GetReason())
		require.NoError(t, h.revocations.refresh(t.Context(), true))
		require.Equal(t, uplink.CloseReason_CLOSE_REASON_UNENROLLED, h.connectWith(t, agent.id, agent.cert, &uplink.Hello{}).closing().GetReason())
	})
}
