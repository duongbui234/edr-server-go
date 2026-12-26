package agentsim

import (
	"context"
	"crypto/x509"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	enroll "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
)

// enrollGateway là cổng chỉ nhận Enroll: refuse trả lỗi cho lời gọi thứ n, nil thì cấp chứng chỉ với agent_id mới.
func enrollGateway(t *testing.T, refuse func(n int) error) *fakeGateway {
	t.Helper()
	return newFakeGateway(t, func(g *fakeGateway, n int, req *enroll.EnrollRequest) (*enroll.EnrollResponse, error) {
		if err := refuse(n); err != nil {
			return nil, err
		}
		agentID := uuid.NewString()
		cert, err := g.issueAgentCert(req.GetCsrDer(), agentID)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return &enroll.EnrollResponse{AgentId: agentID, CertificateDer: cert}, nil
	})
}

// refusal dựng lỗi Enroll với reason.
func refusal(reason enroll.EnrollErrorReason) error {
	return enrollcontract.Error(codes.FailedPrecondition, reason, "bị từ chối trong bài thử")
}

// Đăng ký lại trên Máy đã có Agent, cho cả bản cài đã kết thúc lẫn bản cài server không nhận ra: install_id và khoá mới,
// cùng Máy. Danh tính và hàng đợi cũ chỉ mất sau khi đã có chứng chỉ mới; bí mật mã gỡ cũ thì vẫn còn.
func TestReenrollReplacesInstallOnlyAfterNewCertificate(t *testing.T) {
	for _, ended := range []bool{true, false} {
		t.Run(map[bool]string{true: "đã huỷ đăng ký", false: "server không nhận ra"}[ended], func(t *testing.T) {
			g := enrollGateway(t, func(n int) error {
				if n == 2 {
					return refusal(enroll.EnrollErrorReason_ENROLL_ERROR_REASON_APPROVAL_REJECTED)
				}
				return nil
			})
			cfg, old, st := agentOf(t, g)
			furnish(t, st, old.AgentID)
			if ended {
				require.NoError(t, st.endInstallation(t.Context(), old.AgentID, unenrolled))
			}
			queued := count(t, st, "queue_record")

			_, err := Reenroll(t.Context(), cfg, st)
			require.ErrorContains(t, err, "bị từ chối")
			got, _, err := EnsureEnrolled(t.Context(), cfg, st)
			if ended {
				require.ErrorIs(t, err, ErrUnenrolled)
			} else {
				require.NoError(t, err, "bị từ chối thì bản cài cũ vẫn nối lại được")
				require.Equal(t, old.CertificateDER, got.CertificateDER)
			}
			require.Equal(t, queued, count(t, st, "queue_record"))

			next, err := Reenroll(t.Context(), cfg, st)
			require.NoError(t, err)
			require.NotEqual(t, old.AgentID, next.AgentID)
			reqs := g.received()
			require.Len(t, reqs, 3)
			require.NotEqual(t, reqs[0].GetInstallId(), reqs[1].GetInstallId())
			require.NotEqual(t, reqs[1].GetInstallId(), reqs[2].GetInstallId(), "bị từ chối hẳn thì ra lệnh lại là yêu cầu mới")
			require.Equal(t, reqs[0].GetHost().GetMachineGuid(), reqs[2].GetHost().GetMachineGuid())
			firstKey, err := csrPublicKey(reqs[0].GetCsrDer())
			require.NoError(t, err)
			nextKey, err := csrPublicKey(reqs[2].GetCsrDer())
			require.NoError(t, err)
			require.NotEqual(t, firstKey, nextKey)

			now, _, err := EnsureEnrolled(t.Context(), cfg, st)
			require.NoError(t, err)
			require.Equal(t, next.AgentID, now.AgentID)
			require.Equal(t, 1, count(t, st, "identity"))
			for _, table := range []string{"queue_record", "stream_progress", "queue", "command"} {
				require.Zero(t, count(t, st, table), table)
			}
			require.Equal(t, []int64{1}, secretVersions(t, st, old.AgentID), "mã của bản cài cũ còn gỡ được tới khi có bí mật mới")
			require.Len(t, quarantined(t, st), 1)
		})
	}
}

// Lệnh đăng ký lại bị ngắt trong lúc chờ thì lần sau gửi tiếp đúng yêu cầu đó; server không thấy hai yêu cầu cho một Máy.
func TestReenrollResumesTheSameRequest(t *testing.T) {
	g := enrollGateway(t, func(n int) error {
		if n == 2 {
			return status.Error(codes.Unavailable, "mất phản hồi")
		}
		return nil
	})
	cfg, _, st := agentOf(t, g)
	_, err := Reenroll(t.Context(), cfg, st)
	require.Equal(t, codes.Unavailable, status.Code(err))
	_, err = Reenroll(t.Context(), cfg, st)
	require.NoError(t, err)
	reqs := g.received()
	require.Equal(t, reqs[1].GetInstallId(), reqs[2].GetInstallId())

	cfg.Token = ""
	_, err = Reenroll(t.Context(), cfg, st)
	require.ErrorIs(t, err, errNoToken)
	require.Len(t, g.received(), 3)
	require.Equal(t, 1, count(t, st, "identity"), "thiếu token thì không để lại bản cài dở")
}

// Yêu cầu bị đóng vì Agent cũ vừa bị huỷ đăng ký: Agent tự đăng ký lại một lần và vào thẳng (Đ4). Lần thứ hai còn bị đóng
// thì dừng, kể cả khi tiến trình chết ngay sau lần tự đăng ký lại đầu tiên.
func TestStaleApprovalRetriesExactlyOnce(t *testing.T) {
	stale := refusal(enroll.EnrollErrorReason_ENROLL_ERROR_REASON_APPROVAL_STALE)
	open := func(t *testing.T, g *fakeGateway) (Config, *State) {
		t.Helper()
		caPEM, err := os.ReadFile(g.caFile)
		require.NoError(t, err)
		roots := x509.NewCertPool()
		require.True(t, roots.AppendCertsFromPEM(caPEM))
		st, err := OpenState(t.Context(), filepath.Join(t.TempDir(), "agent.db"))
		require.NoError(t, err)
		t.Cleanup(func() { _ = st.Close() })
		return Config{GatewayAddr: g.addr, RootCAs: roots, Token: "edrenr_token-test-agentsim", Hostname: "KT-12"}, st
	}
	t.Run("vào thẳng ở lần thứ hai", func(t *testing.T) {
		g := enrollGateway(t, func(n int) error {
			if n == 1 {
				return stale
			}
			return nil
		})
		cfg, st := open(t, g)
		id, enrolled, err := EnsureEnrolled(t.Context(), cfg, st)
		require.NoError(t, err)
		require.True(t, enrolled)
		require.NotEqual(t, g.received()[0].GetInstallId(), id.InstallID)
	})
	t.Run("chết sau khi đã tạo bản cài thứ hai", func(t *testing.T) {
		ctx, kill := context.WithCancel(t.Context())
		g := enrollGateway(t, func(n int) error {
			if n == 2 {
				kill() // Lần tự đăng ký lại chưa có trả lời thì Agent chết.
			}
			return stale
		})
		cfg, st := open(t, g)
		_, _, err := EnsureEnrolled(ctx, cfg, st)
		require.Error(t, err)
		_, _, err = EnsureEnrolled(t.Context(), cfg, st)
		require.True(t, refusedForGood(err), "%v", err)
		reqs := g.received()
		require.Len(t, reqs, 3)
		require.Equal(t, reqs[1].GetInstallId(), reqs[2].GetInstallId(), "không tạo bản cài thứ ba")
	})
	t.Run("lệnh đăng ký lại", func(t *testing.T) {
		g := enrollGateway(t, func(n int) error {
			if n == 1 || n == 4 {
				return nil
			}
			return stale
		})
		cfg, _, st := agentOf(t, g)
		_, err := Reenroll(t.Context(), cfg, st)
		require.True(t, refusedForGood(err), "%v", err)
		require.Len(t, g.received(), 3, "một lần theo lệnh, một lần tự làm")
		_, err = Reenroll(t.Context(), cfg, st)
		require.NoError(t, err)
	})
}
