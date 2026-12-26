package integration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// holdAgent cho Agent giả lập giữ phiên với Gateway thật tới khi server xác nhận nó đã lưu bí mật mã gỡ. Trả kênh nhận lỗi kết
// thúc của Hold, và hàm tắt êm Agent.
func holdAgent(t *testing.T, cfg agentsim.Config, id agentsim.Identity, st *agentsim.State) (done <-chan error, stop func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)
	ended := make(chan error, 1)
	go func() { ended <- agentsim.Hold(ctx, cfg, id, st, func(agentsim.DeliverReport) error { return nil }) }()
	require.Eventually(t, func() bool {
		return countRows(t, managementOwnerDB, `
			SELECT count(*) FROM agent a JOIN agent_session s USING (agent_id)
			WHERE a.agent_id = $1 AND a.uninstall_secret_stored_at IS NOT NULL AND s.is_current AND s.ended_at IS NULL`, id.AgentID) == 1
	}, sessionTimeout, 20*time.Millisecond, "chờ Agent mở phiên và lưu bí mật")
	return ended, func() {
		cancel()
		require.NoError(t, <-ended)
	}
}

// TestUnenrolledAgentCleansUp: huỷ đăng ký qua đúng đường thật, từ Agent Management tới Agent giả lập. Máy đang gửi sự kiện hay
// đang tắt thì đều nghe UNENROLLED, xoá khoá và hàng đợi, giữ bí mật mã gỡ; mã lấy sau đó vẫn gỡ được, và server không coi là đã
// gỡ vì Agent không báo về được nữa (LLD 9.7 mục 13, Đ3).
func TestUnenrolledAgentCleansUp(t *testing.T) {
	t.Parallel()
	l := startUninstallLab(t)
	for _, tc := range []struct {
		name string
		end  func(t *testing.T, cfg agentsim.Config, id agentsim.Identity, st *agentsim.State, unenroll func()) error
	}{
		{"đang gửi sự kiện", func(t *testing.T, cfg agentsim.Config, id agentsim.Identity, st *agentsim.State, unenroll func()) error {
			items, err := agentsim.KT05Records(kt05Seed)
			require.NoError(t, err)
			done, _ := holdAgent(t, cfg, id, st)
			sending, stopped := context.WithCancel(t.Context())
			defer stopped()
			go func() {
				for sending.Err() == nil {
					_, _, _ = st.Enqueue(sending, uplink.Stream_STREAM_TELEMETRY, items) // Hỏng khi Agent đã dọn hàng đợi.
				}
			}()
			require.Eventually(t, func() bool { return len(rawEnvelopes(t, id.AgentID)) > 3 }, sessionTimeout, 20*time.Millisecond)
			unenroll()
			return <-done
		}},
		{"đang tắt", func(t *testing.T, cfg agentsim.Config, id agentsim.Identity, st *agentsim.State, unenroll func()) error {
			_, stop := holdAgent(t, cfg, id, st)
			stop()
			unenroll()
			ctx, cancel := context.WithTimeout(t.Context(), sessionTimeout)
			defer cancel()
			return agentsim.Hold(ctx, cfg, id, st, func(agentsim.DeliverReport) error { return nil })
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			id, st := enrolledAgent(t, l.lab, l.createToken(t, 1))
			cfg := l.simConfig("")
			cfg.SupportsUninstallSecret, cfg.SupportsUninstallCode = true, true
			a := &uninstallAgent{gatewayCaller: &gatewayCaller{id: id}, machineID: machineOf(t, id.AgentID)}

			err := tc.end(t, cfg, id, st, func() {
				_, err := l.lifecycle.UnenrollAgent(t.Context(), unenrollRequest(t, commandActor("administrator"), id.AgentID))
				require.NoError(t, err)
			})
			require.ErrorIs(t, err, agentsim.ErrUnenrolled)

			state, err := st.InstallState(t.Context())
			require.NoError(t, err)
			require.Equal(t, []any{"unenrolled", id.AgentID, false, false}, []any{state.State, state.AgentID, state.HasKey, state.HasCertificate})
			require.Len(t, state.SecretVersions, 1)

			remover, err := agentsim.NewUninstaller(t.Context(), cfg, st)
			require.NoError(t, err)
			require.NoError(t, remover.Authorize(t.Context(), l.issueCode(t, a, time.Hour).GetCode()))
			report, err := remover.Remove(t.Context())
			require.NoError(t, err)
			require.Equal(t, agentsim.UninstallReport{AgentID: id.AgentID, Outcome: agentsim.UninstallNoCertificate}, report)
			stored := readUninstall(t, managementOwnerDB, id.AgentID)
			require.Equal(t, []string{"unenrolled", ""}, []string{stored.Lifecycle, stored.Verdict})
		})
	}
}
