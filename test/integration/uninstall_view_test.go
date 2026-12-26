package integration

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
)

// Phần "Huỷ đăng ký và gỡ" của trang Máy: lấy được mã không, mã gần nhất còn dùng được không, đang chờ bí mật mới không
// (LLD 9.7 mục 8.3).

// TestMachineShowsCodeAvailability: trang nói đúng vì sao chưa lấy được mã, cùng thứ tự với lời gọi lấy mã.
func TestMachineShowsCodeAvailability(t *testing.T) {
	t.Parallel()
	l := startUninstallLab(t)
	a := l.enrollForUninstall(t)
	availability := func() string { t.Helper(); return l.uninstallState(t, a).GetCodeAvailability() }
	require.Equal(t, "unsupported", availability())
	a.connect(t, 1)
	require.Equal(t, "not_stored", availability())
	a.receive(t)
	require.NoError(t, a.report(reportStored, 1))
	require.Equal(t, "available", availability())
	require.NoError(t, a.report(reportLost, 1))
	require.Equal(t, "lost", availability())
	a.connect(t, 0)
	require.Equal(t, "unsupported", availability(), "Agent lùi về bản không biết kiểm mã")

	ended := l.readyAgent(t)
	endInstallation(t, ended.id.AgentID, "unenrolled")
	state := l.uninstallState(t, ended)
	require.Equal(t, "available", state.GetCodeAvailability(), "bản cài đã kết thúc vẫn lấy được mã")
	require.Nil(t, state.GetLastCode())
	require.Nil(t, state.GetRotation())
	require.Nil(t, state.GetUninstalledAt())
	require.Empty(t, state.GetVerdict())
}

// TestMachineShowsUninstallCodes: tình trạng của mã gần nhất và số mã còn dùng được qua các lần lấy mã và cấp lại bí mật.
func TestMachineShowsUninstallCodes(t *testing.T) {
	t.Parallel()
	l := startUninstallLab(t)
	a := l.readyAgent(t)
	requireLast := func(record *am.UninstallCodeRecord, status string, usable int32) *am.InstallationUninstall {
		t.Helper()
		state := l.uninstallState(t, a)
		last := state.GetLastCode()
		require.Equal(t, record.GetIssuedAt().AsTime(), last.GetIssuedAt().AsTime())
		require.Equal(t, record.GetExpiresAt().AsTime(), last.GetExpiresAt().AsTime())
		require.Equal(t, []string{"lan", "thanh lý, biên bản 12", status}, []string{last.GetIssuedByName(), last.GetReason(), last.GetStatus()})
		require.Equal(t, usable, state.GetUsableCodes())
		return state
	}
	l.issueCode(t, a, 24*time.Hour)
	second := l.issueCode(t, a, time.Hour).GetRecord()
	require.Nil(t, requireLast(second, "usable", 2).GetLastCode().GetVoidedAt())

	next := l.mustRotate(t, a)
	pressed := readRotation(t, a)
	state := requireLast(second, "voided", 0)
	require.Equal(t, pressed.validFrom, state.GetLastCode().GetVoidedAt().AsTime())
	require.Equal(t, pressed.requested, state.GetRotation().GetRequestedAt().AsTime())
	require.Equal(t, []string{"lan", "nghi lộ mã"}, []string{state.GetRotation().GetRequestedByName(), state.GetRotation().GetReason()})

	third := l.issueCode(t, a, time.Hour).GetRecord() // Lấy trong lúc chờ: tính theo bí mật cũ và vẫn dùng được.
	require.Nil(t, requireLast(third, "usable", 1).GetLastCode().GetVoidedAt())
	a.receive(t)
	require.NoError(t, a.report(reportStored, next))
	state = requireLast(third, "superseded", 0)
	require.Nil(t, state.GetLastCode().GetVoidedAt(), "không ai bấm huỷ mã này")
	require.Nil(t, state.GetRotation())

	fourth := l.issueCode(t, a, time.Hour).GetRecord()
	execOwner(t, `UPDATE agent_uninstall_code SET issued_at = issued_at - interval '2 hours', expires_at = expires_at - interval '2 hours'
		WHERE agent_id = $1 AND issued_at = $2`, a.id.AgentID, fourth.GetIssuedAt().AsTime())
	execOwner(t, `UPDATE agent SET uninstall_codes_valid_from = NULL WHERE agent_id = $1`, a.id.AgentID) // Để mốc huỷ không che mất hạn.
	require.Equal(t, 1, countRows(t, managementOwnerDB, `
		SELECT count(*) FROM agent_uninstall_code c JOIN agent a USING (agent_id) WHERE a.agent_id = $1 AND c.secret_version = a.uninstall_secret_version`, a.id.AgentID))
	execOwner(t, `DELETE FROM agent_uninstall_code c USING agent a WHERE a.agent_id = c.agent_id AND a.agent_id = $1 AND c.secret_version < a.uninstall_secret_version`, a.id.AgentID)
	state = l.uninstallState(t, a)
	require.Equal(t, "expired", state.GetLastCode().GetStatus())
	require.Zero(t, state.GetUsableCodes())
}

// TestMachineShowsRotationOnlyWhileReachable: bản cài không nối về được nữa thì trang không ghi là đang chờ bí mật mới, kể cả
// khi Agent Management bản cũ thu hồi mà để sót dòng chờ.
func TestMachineShowsRotationOnlyWhileReachable(t *testing.T) {
	t.Parallel()
	l := startUninstallLab(t)
	for _, ended := range []string{"unenrolled", "certificate_revoked", "certificate_expired"} {
		a := l.readyAgent(t)
		l.mustRotate(t, a)
		require.NotNil(t, l.uninstallState(t, a).GetRotation())
		switch ended {
		case "unenrolled":
			endInstallation(t, a.id.AgentID, ended) // Bằng SQL nên dòng chờ còn nguyên.
		case "certificate_revoked":
			endInstallation(t, a.id.AgentID, "active")
		case "certificate_expired":
			execOwner(t, `UPDATE agent_certificate SET not_before = now() - interval '2 days', not_after = now() - interval '1 day' WHERE agent_id = $1`, a.id.AgentID)
		}
		require.Equal(t, 1, countRows(t, managementOwnerDB, `SELECT count(*) FROM agent_secret_rotation WHERE agent_id = $1`, a.id.AgentID))
		require.Nil(t, l.uninstallState(t, a).GetRotation(), ended)
	}
}

// TestMachineShowsEachInstallation: mỗi bản cài của một Máy có phần riêng: tin gỡ, mã và số tệp đang cách ly không lẫn nhau.
func TestMachineShowsEachInstallation(t *testing.T) {
	t.Parallel()
	l := startUninstallLab(t)
	old := l.readyAgent(t)
	code := l.issueCode(t, old, time.Hour).GetRecord()
	for _, item := range []string{"a", "b", "c"} {
		hold(t, old.id.AgentID, item, nil)
	}
	execOwner(t, `UPDATE agent_quarantine_item SET present = false WHERE agent_id = $1 AND item_id = 'c'`, old.id.AgentID)
	execOwner(t, `INSERT INTO agent_quarantine_inventory (agent_id, skipped) VALUES ($1, true)`, old.id.AgentID)
	endInstallation(t, old.id.AgentID, "replaced")
	received := time.Now().UTC().Truncate(time.Millisecond)
	usedExpiry := received.Truncate(time.Minute).Add(-24 * time.Hour)
	execOwner(t, `INSERT INTO agent_uninstall (agent_id, received_at, code_expires_at, verdict) VALUES ($1, $2, $3, 'expired')`, old.id.AgentID, received, usedExpiry)
	var current string
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `SELECT replaced_by FROM agent WHERE agent_id = $1`, old.id.AgentID).Scan(&current))
	hold(t, current, "d", nil)

	state := l.uninstallState(t, old)
	require.Equal(t, received, state.GetUninstalledAt().AsTime())
	require.Equal(t, "expired", state.GetVerdict())
	require.Equal(t, usedExpiry, state.GetUsedCodeExpiresAt().AsTime(), "giờ của mã đã dùng, không phải của mã cấp gần nhất")
	require.Equal(t, code.GetIssuedAt().AsTime(), state.GetLastCode().GetIssuedAt().AsTime())
	require.EqualValues(t, 2, state.GetQuarantinedFiles())
	require.True(t, state.GetQuarantineIncomplete())

	state = l.machineInstallation(t, current).GetUninstall()
	require.Equal(t, "unsupported", state.GetCodeAvailability())
	require.Nil(t, state.GetUninstalledAt())
	require.Nil(t, state.GetUsedCodeExpiresAt())
	require.Nil(t, state.GetLastCode())
	require.Zero(t, state.GetUsableCodes())
	require.EqualValues(t, 1, state.GetQuarantinedFiles())
	require.False(t, state.GetQuarantineIncomplete())
}

// TestMachineDoubtsSecretAfterRestore: sau khi khôi phục database, trang nói trước là mã có thể sai, tới khi Máy có một phiên
// dài hơn 10 phút, đủ để hai bên đối chiếu (LLD 9.7 mục 11).
//
// Không song song: dấu khôi phục có hiệu lực với mọi bản cài trong database dùng chung, nên bài này phải xong và dọn dấu trước
// khi các bài song song chạy.
func TestMachineDoubtsSecretAfterRestore(t *testing.T) {
	l := startUninstallLab(t)
	before, revoked, late := l.readyAgent(t), l.readyAgent(t), l.readyAgent(t)
	l.revokeEmergency(t, commandActor("administrator"), revoked.id.AgentID)
	t.Cleanup(func() {
		_, err := managementOwnerDB.Exec(`DELETE FROM agent_restore_mark`)
		require.NoError(t, err)
	})
	restore := func() time.Time {
		t.Helper()
		var at time.Time
		require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `INSERT INTO agent_restore_mark (restored_at) VALUES (clock_timestamp()) RETURNING restored_at`).Scan(&at))
		return at.UTC()
	}
	doubt := func(a *uninstallAgent) *time.Time {
		t.Helper()
		since := l.uninstallState(t, a).GetSecretDoubtfulSince()
		if since == nil {
			return nil
		}
		at := since.AsTime()
		return &at
	}
	require.Nil(t, doubt(before))
	restore()
	mark := restore()
	require.Equal(t, &mark, doubt(before), "lần khôi phục gần nhất")
	require.Nil(t, doubt(revoked), "đã bị thu hồi từ trước lúc sao lưu thì bí mật không thể đổi sau đó")
	l.revokeEmergency(t, commandActor("administrator"), late.id.AgentID)
	require.Equal(t, &mark, doubt(late))
	restore() // Lần này không đụng tới bí mật của late, vì nó đã bị thu hồi; lần trước thì có thể.
	require.Equal(t, &mark, doubt(late), "xét từng lần khôi phục, không chỉ lần mới nhất")
	mark = restore()

	// Kết luận "chưa đối chiếu được" nói lần khôi phục gây ra nó: lần gần nhất trước lúc nhận tin, hoặc lần đầu tiên sau đó khi
	// tin được đọc lại. Khôi phục thêm về sau không đổi giờ này.
	gone, reread := l.readyAgent(t), l.readyAgent(t)
	record := func(a *uninstallAgent, received time.Time) {
		execOwner(t, `INSERT INTO agent_uninstall (agent_id, received_at, code_expires_at, verdict) VALUES ($1, $2, $3, 'unverified')`,
			a.id.AgentID, received, received.Truncate(time.Minute).Add(2*time.Hour))
	}
	record(gone, time.Now())
	record(reread, time.Now())
	require.Equal(t, mark, l.uninstallState(t, gone).GetUnverifiedRestoredAt().AsTime())
	execOwner(t, `UPDATE agent_restore_mark SET restored_at = restored_at + interval '1 hour' WHERE restored_at = $1`, mark)
	execOwner(t, `DELETE FROM agent_restore_mark WHERE restored_at < now()`)
	restored := mark.Add(time.Hour)
	require.Equal(t, restored, l.uninstallState(t, reread).GetUnverifiedRestoredAt().AsTime())
	execOwner(t, `INSERT INTO agent_restore_mark (restored_at) VALUES ($1)`, restored.Add(time.Hour))
	require.Equal(t, restored, l.uninstallState(t, reread).GetUnverifiedRestoredAt().AsTime())
	execOwner(t, `DELETE FROM agent_restore_mark`)
	mark = restore()
	require.Nil(t, doubt(l.readyAgent(t)), "bản cài đăng ký sau lần khôi phục")

	before.connect(t, 1)
	require.Equal(t, &mark, doubt(before), "vừa nối lại, chưa đối chiếu xong")
	lasted := func(d time.Duration) {
		execOwner(t, `UPDATE agent_session SET last_seen_at = opened_at + make_interval(secs => $2) WHERE session_id = $1`, before.session.GetSessionId(), d.Seconds())
	}
	lasted(10 * time.Minute)
	require.Equal(t, &mark, doubt(before))
	lasted(10*time.Minute + time.Second)
	require.Nil(t, doubt(before))
}
