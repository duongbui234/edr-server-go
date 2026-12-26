package integration

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Giao bí mật mới cho Agent và nhận xác nhận (LLD 9.7 mục 6), gọi thẳng hợp đồng nội bộ như một Gateway.

// TestOpenSessionKeepsUninstallCodeVersion: phiên bản mã gỡ Agent khai được lưu vào bản cài và vào phiên. Gateway bản cũ không
// chuyển trường này: bản cài giữ giá trị cũ để vẫn lấy được mã, còn phiên coi như chưa biết để bí mật mới chờ Gateway mới
// (LLD 9.7 mục 8.2, 12).
func TestOpenSessionKeepsUninstallCodeVersion(t *testing.T) {
	t.Parallel()
	l := startUninstallLab(t)
	a := l.enrollForUninstall(t)
	version := func(n uint32) *uint32 { return &n }
	for _, tt := range []struct {
		name           string
		sent           *uint32
		agent, session int
	}{
		{"Gateway cũ, chưa từng biết", nil, 0, 0},
		{"Agent biết kiểm mã", version(1), 1, 1},
		{"Gateway cũ giữ giá trị của bản cài", nil, 1, 0},
		{"phiên bản lớn nhất", version(31), 31, 31},
		{"ngoài khoảng coi là 0", version(32), 0, 0},
		{"Agent biết lại", version(1), 1, 1},
		{"Agent lùi bản", version(0), 0, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a.openWith(t, tt.sent)
			var agent, session int
			require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
				SELECT a.uninstall_code_version, s.uninstall_code_version FROM agent a JOIN agent_session s USING (agent_id)
				WHERE a.agent_id = $1 AND s.session_id = $2`, a.id.AgentID, a.session.GetSessionId()).Scan(&agent, &session))
			require.Equal(t, []int{tt.agent, tt.session}, []int{agent, session})
		})
	}
}

// TestUninstallSecretRotationKeepsBothSidesInStep đi qua bảng ở mục 6.1: dừng ở dòng nào thì mã server đưa ra cũng gỡ được, và
// mã cũ hết dùng được khi hai bên đã xong.
func TestUninstallSecretRotationKeepsBothSidesInStep(t *testing.T) {
	t.Parallel()
	l := startUninstallLab(t)
	a := l.enrollForUninstall(t)
	usable := func() string {
		t.Helper()
		code := l.issueCode(t, a, time.Hour).GetCode()
		require.True(t, a.accepts(t, code), "mã server đưa ra phải khớp một bí mật Agent đang giữ")
		return code
	}

	a.connect(t, 1)
	a.requireSecretState(t, secretPending, 1, 0) // Chưa có cái nào được xác nhận.
	require.NoError(t, a.report(reportStored, 1))
	a.requireSecretState(t, secretAcknowledged, 1, 1)
	old := usable()
	require.False(t, a.secretWaiting(t))

	next := l.mustRotate(t, a)
	require.True(t, a.secretWaiting(t), "bù cho thông báo bị mất")
	usable() // Đã bấm Cấp lại, Agent chưa nhận.

	a.requireSecretState(t, secretPending, next, 1)
	require.NotEqual(t, a.secrets[1], a.secrets[next])
	require.False(t, a.secretWaiting(t), "vừa giao thì không giao lại ngay")
	usable() // Agent đã lưu, server chưa biết.
	a.connect(t, 1)
	require.True(t, a.secretWaiting(t), "phiên mới chưa được giao")
	requireCommandError(t, a.report(reportStored, next), codes.FailedPrecondition, "SECRET_NOT_OFFERED")
	first := a.secrets[next]
	a.requireSecretState(t, secretPending, next, 1)
	require.Equal(t, first, a.secrets[next], "giao lại đúng bí mật")

	require.NoError(t, a.report(reportStored, next))
	usable() // Server đã ghi nhận, Agent chưa nghe.
	require.NoError(t, a.report(reportStored, next), "báo lặp là thành công")
	requireCommandError(t, a.report(reportStored, 1), codes.FailedPrecondition, "SECRET_VERSION_MISMATCH") // Báo muộn về bí mật cũ.
	requireCommandError(t, a.report(reportLost, 1), codes.FailedPrecondition, "SECRET_VERSION_MISMATCH")
	a.requireSecretState(t, secretAcknowledged, next, next)
	require.False(t, a.secretWaiting(t))
	requireCommandError(t, a.report(reportStored, next+1), codes.FailedPrecondition, "SECRET_VERSION_MISMATCH")

	delete(a.secrets, 1) // Agent nghe server ghi nhận nên bỏ bí mật cũ.
	require.False(t, a.accepts(t, old), "mã cũ hết dùng được")
	usable()

	// Báo mất rồi cấp lại: xác nhận bí mật mới thì hết "Cần xử lý".
	require.NoError(t, a.report(reportLost, next))
	require.NoError(t, a.report(reportLost, next))
	a.requireSecretState(t, secretLost, next, next)
	again := l.mustRotate(t, a)
	require.Greater(t, again, next)
	a.requireSecretState(t, secretPending, again, next)
	require.NoError(t, a.report(reportLost, next), "Agent còn nhắc bí mật đã báo mất")
	require.NoError(t, a.report(reportStored, again))
	a.requireSecretState(t, secretAcknowledged, again, again)
	usable()
}

// TestUninstallSecretReportAcceptance: Gateway nói với Agent là đã ghi nhận hay đã mất chỉ dựa vào việc báo cáo được nhận, nên OK
// chỉ có nghĩa đúng như vậy (LLD 9.7 mục 6.2 bước 6): đã lưu là phiên bản server đang dùng và chưa bị báo mất, đã mất là đúng
// phiên bản đang dùng. Nhận nhầm một báo cáo thì Agent bỏ bí mật mà server còn dùng.
func TestUninstallSecretReportAcceptance(t *testing.T) {
	t.Parallel()
	l := startUninstallLab(t)
	refused := func(a *uninstallAgent, kind uplink.UninstallSecretReportKind, version uint64, reason string) {
		t.Helper()
		requireCommandError(t, a.report(kind, version), codes.FailedPrecondition, reason)
	}

	a := l.enrollForUninstall(t)
	a.connect(t, 1)
	refused(a, reportStored, 1, "SECRET_NOT_OFFERED")
	refused(a, reportLost, 1, "SECRET_NOT_STORED")
	a.receive(t)
	refused(a, reportStored, 2, "SECRET_VERSION_MISMATCH")
	require.NoError(t, a.report(reportStored, 1))
	require.NoError(t, a.report(reportStored, 1))
	require.NoError(t, a.report(reportLost, 1))
	require.NoError(t, a.report(reportLost, 1))
	refused(a, reportStored, 1, "SECRET_LOST") // Trả OK thì Gateway nói "đã ghi nhận" trong khi server không cấp mã được.
	a.requireSecretState(t, secretLost, 1, 1)

	next := l.mustRotate(t, a)
	refused(a, reportStored, next, "SECRET_NOT_OFFERED")
	a.receive(t)
	refused(a, reportLost, next, "SECRET_NOT_STORED") // Bí mật chờ giao chưa phải là cái server đang dùng.
	refused(a, reportStored, 1, "SECRET_LOST")
	require.NoError(t, a.report(reportLost, 1))
	a.requireSecretState(t, secretPending, next, 1)
	require.NoError(t, a.report(reportStored, next))
	refused(a, reportLost, 1, "SECRET_VERSION_MISMATCH")
	refused(a, reportStored, 1, "SECRET_VERSION_MISMATCH")
	a.requireSecretState(t, secretAcknowledged, next, next)

	// Agent bản cũ không nhận tin trạng thái giữa phiên, nên giữ hành vi trước đây: báo đã lưu sau khi báo mất vẫn là OK.
	legacy := l.enrollForUninstall(t)
	legacy.openWith(t, nil)
	legacy.receive(t)
	require.NoError(t, legacy.report(reportStored, 1))
	require.NoError(t, legacy.report(reportLost, 1))
	require.NoError(t, legacy.report(reportStored, 1))
	legacy.requireSecretState(t, secretLost, 1, 1)
}

// TestUninstallSecretRotationWaitsForCapableSession: phiên không biết kiểm mã, hoặc phiên qua Gateway bản cũ, không bao giờ nhận
// bí mật thay thế, và vẫn thấy trạng thái của bí mật đang dùng như trước (LLD 9.7 mục 8.1).
func TestUninstallSecretRotationWaitsForCapableSession(t *testing.T) {
	t.Parallel()
	l := startUninstallLab(t)
	a := l.readyAgent(t)
	next := l.mustRotate(t, a)
	for _, version := range []*uint32{nil, new(uint32)} {
		a.openWith(t, version)
		a.requireSecretState(t, secretAcknowledged, 1, 1)
		require.False(t, a.secretWaiting(t))
		requireCommandError(t, a.report(reportStored, next), codes.FailedPrecondition, "SECRET_VERSION_MISMATCH")
	}
	a.connect(t, 1)
	a.requireSecretState(t, secretPending, next, 1)
}

// TestUninstallSecretOfferedAtMostHourly: Máy đầy đĩa không lưu được thì chỉ được giao lại sau một giờ, để mỗi phút không thêm
// một dòng kiểm toán (LLD 9.7 mục 6.2 bước 2).
func TestUninstallSecretOfferedAtMostHourly(t *testing.T) {
	t.Parallel()
	l := startUninstallLab(t)
	a := l.readyAgent(t)
	l.mustRotate(t, a)
	a.receive(t)
	require.False(t, a.secretWaiting(t))
	age := func(interval string) {
		execOwner(t, `UPDATE agent_session SET uninstall_secret_offered_at = now() - $2::text::interval WHERE session_id = $1`, a.session.GetSessionId(), interval)
	}
	age("59 minutes")
	require.False(t, a.secretWaiting(t))
	age("61 minutes")
	require.True(t, a.secretWaiting(t))
	a.receive(t)
	require.False(t, a.secretWaiting(t))
}

// TestUninstallSecretRotationNeedsAudit: không ghi được kiểm toán thì không giao bí mật mới, và báo cáo đã lưu không được ghi
// nhận; bí mật vẫn chờ và lần sau làm lại được.
func TestUninstallSecretRotationNeedsAudit(t *testing.T) {
	t.Parallel()
	l := startUninstallLab(t)
	a := l.readyAgent(t)
	next := l.mustRotate(t, a)

	restore := blockAgentAudit(t, managementOwnerDB, a.id.AgentID, "agent.uninstall_secret.offer")
	out, err := a.ask()
	require.Equal(t, "SERVICE_UNAVAILABLE", rpcerr.Reason(err))
	require.Empty(t, out.GetSecret())
	require.True(t, a.secretWaiting(t), "chưa giao thì không được tính là đã giao")
	restore()
	a.receive(t)

	restore = blockAgentAudit(t, managementOwnerDB, a.id.AgentID, "agent.uninstall_secret.stored")
	require.Equal(t, "SERVICE_UNAVAILABLE", rpcerr.Reason(a.report(reportStored, next)))
	restore()
	a.requireSecretState(t, secretPending, next, 1)
	require.NoError(t, a.report(reportStored, next))
	a.requireSecretState(t, secretAcknowledged, next, next)
}

// TestRevocationDropsWaitingSecret: bản cài không nối về được nữa thì bí mật chờ giao bị xoá, còn mã theo bí mật hiện tại vẫn
// lấy được (LLD 9.7 mục 3.2).
func TestRevocationDropsWaitingSecret(t *testing.T) {
	t.Parallel()
	l := startUninstallLab(t)
	a := l.readyAgent(t)
	l.mustRotate(t, a)
	l.revokeEmergency(t, commandActor("administrator"), a.id.AgentID)
	require.Zero(t, countRows(t, managementOwnerDB, `SELECT count(*) FROM agent_secret_rotation WHERE agent_id = $1`, a.id.AgentID))
	require.True(t, a.accepts(t, l.issueCode(t, a, time.Hour).GetCode()))
	_, err := a.ask()
	require.Equal(t, "CERT_REVOKED", rpcerr.Reason(err))
}

// TestRotationAndReportRace: báo cáo đã lưu và lần bấm Cấp lại kế tiếp chạy cùng lúc. Bên nào trước thì bí mật server dùng
// cũng là một bí mật Agent đang giữ.
func TestRotationAndReportRace(t *testing.T) {
	t.Parallel()
	l := startUninstallLab(t)
	const lockAgent = `SELECT 1 FROM agent WHERE agent_id = $1 FOR NO KEY UPDATE`
	for _, reportFirst := range []bool{true, false} {
		a := l.readyAgent(t)
		next := l.mustRotate(t, a)
		a.receive(t)
		var rotated *am.RotateUninstallSecretResponse
		report := func() { require.NoError(t, a.report(reportStored, next)) }
		rotate := func() {
			var err error
			rotated, err = l.rotate(t, a, commandActor("administrator"))
			require.NoError(t, err)
		}
		if reportFirst {
			inOrder(t, lockAgent, a.id.AgentID, report, rotate)
		} else {
			inOrder(t, lockAgent, a.id.AgentID, rotate, report)
		}
		require.Equal(t, !reportFirst, rotated.GetExisting(), "báo xong rồi mới bấm thì là một lần cấp lại mới")
		require.True(t, a.accepts(t, l.issueCode(t, a, time.Hour).GetCode()))
	}
}
