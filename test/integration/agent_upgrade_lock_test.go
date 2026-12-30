package integration

// Khoá mọi việc nâng cấp Agent sau khi khôi phục database, mở khoá, và dọn phần quá hạn (06.21 mục 9.5, 10.1 và 18; phiếu
// Phase 6 số 13). Đường của "command restored" bản đang chạy có bài ở agent_upgrade_retry_test.go; ở đây dấu khôi phục được
// ghi như lệnh của bản cũ rồi CompleteRestoreLock làm nốt, để mọi bài chạy song song được.

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// oldRestore ghi dấu khôi phục như "command restored" của Agent Management bản cũ: chỉ có dấu, không khoá gì.
func (l *upgradeLab) oldRestore() {
	l.t.Helper()
	l.exec(`INSERT INTO agent_restore_mark (restored_at) VALUES (clock_timestamp())`)
}

// locked khôi phục rồi khoá, như lệnh của bản cũ được bản mới làm nốt.
func (l *upgradeLab) locked() {
	l.t.Helper()
	l.oldRestore()
	require.NoError(l.t, agentmanagement.CompleteRestoreLock(l.t.Context(), l.runtime, l.recorder()))
}

// lockView đọc khoá đang mở như trang Gói cập nhật hiện cho actor; nil là không khoá.
func (l *upgradeLab) lockView(actor *am.AdminActor) *am.AgentUpgradeLock {
	l.t.Helper()
	out, err := l.console.ListAgentVersions(l.t.Context(), &am.ListAgentVersionsRequest{Actor: actor})
	require.NoError(l.t, err)
	return out.GetLock()
}

// unlock bấm Mở khoá trên bản đang xem view bằng quyền của actor.
func (l *upgradeLab) unlock(actor *am.AdminActor, view *am.AgentUpgradeLock) error {
	l.t.Helper()
	_, err := l.console.UnlockAgentUpgrades(l.t.Context(), &am.UnlockAgentUpgradesRequest{
		Actor: actor, LockId: view.GetLockId(), TargetsDigest: view.GetTargetsDigest()})
	return err
}

// gauge đọc một số đo không nhãn của lab.
func (l *upgradeLab) gauge(name string) float64 {
	l.t.Helper()
	families, err := l.metrics.Gather()
	require.NoError(l.t, err)
	for _, family := range families {
		if family.GetName() == name {
			return family.GetMetric()[0].GetGauge().GetValue()
		}
	}
	l.t.Fatalf("không có số đo %s", name)
	return 0
}

// confirmDowngrade ghi dấu xác nhận hạ lên đích của group, như Administrator xác nhận trên trang Nhóm (ticket 14 làm phần đó).
// Nội dung mảnh là trường downgrade_confirmed_at_unix_ms bằng 1: chỉ cần khác rỗng.
func (l *upgradeLab) confirmDowngrade(group string) {
	l.t.Helper()
	l.exec(`UPDATE agent_group_version_target SET downgrade_confirmed_at = clock_timestamp(), downgrade_content = '\x2801'
	        WHERE group_id = $1`, group)
}

// TestRestoredDatabaseStaysLockedUntilUnlocked (06.21 mục 10.1; mục 18, ca 28 và 31i; Q37; phiếu 13 tiêu chí 7, 8, 10): sau
// khôi phục không Máy nào nâng hay hạ, kể cả Máy vừa được Thử lại hay vừa được xác nhận hạ, Máy mới đăng ký, cho tới khi
// Administrator mở khoá. Trong lúc khoá vẫn đặt đích, xác nhận hạ và cho chạy tiếp được. Khoá không được khi kho kiểm toán hỏng,
// nhưng Máy vẫn bị chặn và vòng quét làm lại.
func TestRestoredDatabaseStaysLockedUntilUnlocked(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	l.publish("1.0.0", "1.1.0")
	group := l.group("Kế toán", "")
	l.saveTarget(group, toVersion("1.1.0"))
	list := l.agents(group, "1.0.0", 5)
	idle, failedBefore, retried, busy, away := list[0], list[1], list[2], list[3], list[4]
	higher := l.agents(group, "1.2.0", 1)[0]
	failedBefore.fails("1.1.0")
	retried.fails("1.1.0")
	busy.open("1.0.0", nil)
	require.True(t, busy.ask("1.1.0", saysDownloading))
	l.confirmDowngrade(group)
	higher.open("1.2.0", nil)
	require.True(t, higher.ask("1.1.0", saysDownloading), "trước khi khôi phục, xác nhận hạ dùng được")
	delivery, _ := l.delivery(0)
	require.Equal(t, "1.1.0", delivery.content(idle.id).GetVersion())

	// Lệnh của bản cũ chỉ ghi dấu: chưa có khoá nào để hiện hay mở, nhưng đã không ai được làm gì.
	l.oldRestore()
	idle.open("1.0.0", nil)
	require.False(t, idle.ask("1.1.0", saysDownloading))
	require.Empty(t, delivery.content(idle.id).GetVersion())
	require.Equal(t, contract.UpgradeBlockedRestore, idle.shown().GetBlocked())
	require.Nil(t, l.lockView(commandActor("administrator")))
	requireCommandError(t, l.unlock(commandActor("administrator"), &am.AgentUpgradeLock{LockId: uuid.NewString(), TargetsDigest: make([]byte, 32)}),
		codes.FailedPrecondition, contract.UpgradesNotLocked)

	// Kiểm toán hỏng: chưa khoá được, không đổi gì, Máy vẫn bị chặn, số đo vẫn báo đang khoá.
	unblock := l.blockAudit()
	require.Error(t, agentmanagement.CompleteRestoreLock(t.Context(), l.runtime, l.recorder()))
	require.Error(t, l.sweeper.Sweep(t.Context()))
	require.Zero(t, l.count(`SELECT count(*) FROM agent_upgrade_lock`))
	require.Equal(t, "downloading/-/f", busy.row("1.1.0"))
	require.False(t, idle.ask("1.1.0", saysDownloading))
	require.EqualValues(t, 1, l.gauge("edr_agent_management_agent_upgrades_locked"))
	unblock()
	expected := l.errors.String() // Lỗi ghi kiểm toán vừa gây ra; từ đây không được có thêm lỗi nào.
	require.Contains(t, expected, "không ghi được kiểm toán")

	// Vòng quét làm nốt. Giờ khoá là giờ của lần khôi phục, không phải giờ làm nốt.
	require.NoError(t, l.sweeper.Sweep(t.Context()))
	require.Equal(t, 1, l.count(`SELECT count(*) FROM agent_upgrade_lock l JOIN agent_restore_mark m ON m.restored_at = l.locked_at
	                             WHERE l.released_at IS NULL AND m.upgrades_locked`))
	require.Equal(t, "waiting/-/f", busy.row("1.1.0"))
	require.Equal(t, "failed/storage/f", failedBefore.row("1.1.0"))
	require.Zero(t, l.count(`SELECT count(*) FROM agent_group_version_target WHERE downgrade_confirmed_at IS NOT NULL`))
	require.Equal(t, []string{"system/" + l.lockView(commandActor("read_only")).GetLockId() + "/success/"}, l.auditsOf(contract.AuditUpgradeLock))
	var details string
	require.NoError(t, l.super.QueryRowContext(t.Context(),
		`SELECT details::text FROM audit_events WHERE action = $1`, contract.AuditUpgradeLock).Scan(&details))
	lockID := l.lockView(commandActor("read_only")).GetLockId()
	require.JSONEq(t, fmt.Sprintf(`{"lock_id": %q, "downgrade_confirmations": 1, "returned_to_waiting": 2}`, lockID), details,
		"Máy đang tải và Máy cao hơn đang tải về Đang chờ")
	require.NoError(t, agentmanagement.CompleteRestoreLock(t.Context(), l.runtime, l.recorder()))
	require.Equal(t, lockID, l.lockView(commandActor("read_only")).GetLockId(), "làm lại không thay khoá")

	// Đang khoá: không lần xin nào được, kể cả sau Thử lại, xác nhận hạ lần nữa, hay Máy đăng ký sau lần khôi phục.
	require.False(t, idle.ask("1.1.0", saysDownloading))
	require.NoError(t, retried.retry(t.Context(), commandActor("administrator"), "1.1.0"))
	retried.open("1.0.0", nil)
	require.Empty(t, delivery.content(retried.id).GetVersion())
	require.Zero(t, delivery.content(retried.id).GetRetryAtUnixMs(), "đang khoá thì nội dung chỉ còn lúc quyết định")
	require.False(t, retried.ask("1.1.0", saysDownloading))
	l.confirmDowngrade(group)
	higher.open("1.2.0", nil)
	require.False(t, higher.ask("1.1.0", saysDownloading))
	busy.open("1.0.0", nil)
	enrolled := l.agents(group, "1.0.0", 1)[0]
	enrolled.open("1.0.0", nil)
	require.False(t, enrolled.ask("1.1.0", saysDownloading))
	other := l.group("Kho", "")
	l.saveTarget(other, toVersion("1.0.0")) // Đặt đích vẫn được.

	// Mọi tài khoản thấy đang khoá; chỉ Administrator có phạm vi toàn bộ thấy việc sẽ xảy ra và mở được.
	for _, actor := range []*am.AdminActor{commandActor("administrator", group), commandActor("soc_analyst"), commandActor("read_only", group)} {
		view := l.lockView(actor)
		require.Equal(t, lockID, view.GetLockId(), actor.GetRole())
		require.NotNil(t, view.GetLockedAt())
		require.Empty(t, view.GetTargets())
		require.Empty(t, view.GetTargetsDigest())
	}
	admin := commandActor("administrator")
	view := l.lockView(admin)
	require.Len(t, view.GetTargetsDigest(), 32)
	require.Equal(t, []string{"1.1.0", "1.0.0"}, []string{view.GetTargets()[0].GetVersion(), view.GetTargets()[1].GetVersion()}, "cao nhất trước")
	target := view.GetTargets()[0]
	require.Equal(t, group, target.GetGroups()[0].GetGroupId())
	// Sẽ nâng cấp: idle, retried, busy, enrolled. Sẽ hạ: higher. Chưa nối lại: away và failedBefore. Đã lỗi: failedBefore, nên
	// một Máy có thể nằm ở cả hai số cuối.
	require.Equal(t, []uint32{4, 1, 2, 1}, []uint32{target.GetUpgrade(), target.GetDowngrade(), target.GetUnseen(), target.GetFailed()})
	require.Empty(t, target.GetBlocked())

	// Không phải Administrator toàn bộ, hay yêu cầu sai khuôn, hay khoá khác: không mở.
	for _, actor := range []*am.AdminActor{commandActor("administrator", group), commandActor("soc_analyst"), commandActor("read_only")} {
		requireCommandError(t, l.unlock(actor, view), codes.PermissionDenied, "FORBIDDEN")
	}
	requireCommandError(t, l.unlock(admin, &am.AgentUpgradeLock{LockId: view.GetLockId(), TargetsDigest: view.GetTargetsDigest()[:31]}),
		codes.InvalidArgument, contract.InvalidRequest)
	requireCommandError(t, l.unlock(admin, &am.AgentUpgradeLock{LockId: uuid.NewString(), TargetsDigest: view.GetTargetsDigest()}),
		codes.FailedPrecondition, contract.UpgradesNotLocked)

	// Đích, xác nhận hạ, việc ngừng hay gói đổi sau lúc xem thì phải xem lại.
	changes := []struct {
		name string
		do   func()
	}{
		{"đặt đích khác", func() { l.saveTarget(other, toVersion("1.1.0")) }},
		{"xác nhận hạ", func() { l.confirmDowngrade(other) }},
		{"ngừng phiên bản", func() { l.halt("1.1.0") }},
		{"cho chạy tiếp", func() {
			require.NoError(t, l.resume(admin, "1.1.0", l.openHalt("1.1.0")), "đang khoá vẫn cho chạy tiếp được")
		}},
		{"gói không còn", func() { l.exec(`DELETE FROM package_catalog WHERE version = '1.1.0'`) }},
		{"gói trở lại", func() { l.publish("1.1.0") }},
	}
	for _, change := range changes {
		view = l.lockView(admin)
		change.do()
		requireCommandError(t, l.unlock(admin, view), codes.FailedPrecondition, contract.UpgradeTargetsChanged)
	}
	require.Equal(t, lockID, l.lockView(admin).GetLockId())

	// Máy đổi trạng thái hay được Thử lại thì không phải đổi đích: bản xem trước đó vẫn mở được.
	view = l.lockView(admin)
	require.NoError(t, failedBefore.retry(t.Context(), admin, "1.1.0"))
	away.open("1.0.0", nil)
	require.NoError(t, l.unlock(admin, view))
	require.Nil(t, l.lockView(admin))
	require.NoError(t, l.sweeper.Sweep(t.Context()))
	require.Zero(t, l.gauge("edr_agent_management_agent_upgrades_locked"))
	require.Equal(t, "1.1.0", delivery.content(idle.id).GetVersion())
	require.Empty(t, idle.shown().GetBlocked())
	require.True(t, idle.ask("1.1.0", saysDownloading))
	require.True(t, away.ask("1.1.0", saysDownloading))
	// Lần Thử lại bấm lúc đang khoá giờ mới đi xuống, và Máy được tải.
	retryAt := delivery.content(retried.id).GetRetryAtUnixMs()
	require.NotZero(t, retryAt)
	require.True(t, retried.send(&uplink.UpgradeStatus{Version: "1.1.0", State: saysDownloading, RetryAtUnixMs: retryAt}))
	requireCommandError(t, l.unlock(admin, view), codes.FailedPrecondition, contract.UpgradesNotLocked)

	require.NoError(t, l.super.QueryRowContext(t.Context(),
		`SELECT details::text FROM audit_events WHERE action = $1 AND outcome = 'success'`, contract.AuditUpgradeUnlock).Scan(&details))
	require.Contains(t, details, lockID)
	require.Contains(t, details, `"version": "1.1.0"`)
	var by string
	require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT released_by_name FROM agent_upgrade_lock WHERE lock_id = $1`, lockID).Scan(&by))
	require.Equal(t, "lan", by)
	require.Equal(t, expected, l.errors.String())
}

// TestOnlyOneUnlockOfTheLatestRestoreWorks (06.21 mục 10.1; mục 18, ca 31i; phiếu 13 tiêu chí 9): khôi phục thêm lần nữa thì
// trang mở từ trước không mở được khoá mới; hai người cùng bấm thì chỉ một lần có hiệu lực. Database chưa nhóm nào có đích vẫn
// bị khoá.
func TestOnlyOneUnlockOfTheLatestRestoreWorks(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	admin := commandActor("administrator")

	l.locked()
	old := l.lockView(admin)
	require.NotNil(t, old, "chưa nhóm nào có đích vẫn khoá")
	require.Empty(t, old.GetTargets())
	require.Len(t, old.GetTargetsDigest(), 32)

	l.oldRestore() // Lần khôi phục nữa chưa được khoá: bản đang xem hết dùng được ngay.
	requireCommandError(t, l.unlock(admin, old), codes.FailedPrecondition, contract.UpgradesNotLocked)
	require.NoError(t, agentmanagement.CompleteRestoreLock(t.Context(), l.runtime, l.recorder()))
	fresh := l.lockView(admin)
	require.NotEqual(t, old.GetLockId(), fresh.GetLockId())
	requireCommandError(t, l.unlock(admin, old), codes.FailedPrecondition, contract.UpgradesNotLocked)
	require.NoError(t, l.unlock(admin, fresh))

	const rounds = 15
	for range rounds {
		l.locked()
		view := l.lockView(admin)
		results := make([]error, 2)
		var wg sync.WaitGroup
		for i := range results {
			wg.Go(func() { results[i] = l.unlock(commandActor("administrator"), view) })
		}
		wg.Wait()
		if results[0] != nil {
			results[0], results[1] = results[1], results[0]
		}
		require.NoError(t, results[0])
		requireCommandError(t, results[1], codes.FailedPrecondition, contract.UpgradesNotLocked)
	}
	require.Equal(t, rounds+1, l.count(`SELECT count(*) FROM audit_events WHERE action = $1 AND outcome = 'success'`, contract.AuditUpgradeUnlock))
	require.Zero(t, l.count(`SELECT count(*) FROM agent_upgrade_lock WHERE released_at IS NULL`))
	require.Empty(t, l.errors.String())
}

// TestUpgradeHistoryIsPurged (06.21 mục 9.5; phiếu 13 tiêu chí cuối): quá 365 ngày thì dọn dòng tiến độ của phiên bản không
// còn là đích, lần ngừng đã cho chạy tiếp và khoá đã mở. Lần ngừng đang mở, khoá chưa mở và dòng còn quyết việc Máy có được tải
// lại không thì ở lại. Vòng quét dọn ở vòng đầu rồi mỗi ngày một lần.
func TestUpgradeHistoryIsPurged(t *testing.T) {
	t.Parallel()
	l, group := startSilenceLab(t)
	ids := l.machines(group, 2, machineIn{})
	progress := `INSERT INTO agent_upgrade (agent_id, version, state, reason, finished_at, changed_at)
	             VALUES ($1, $2, 'failed', 'storage', now(), now() - make_interval(days => $3))`
	l.exec(progress, ids[0], "1.1.0", 400) // Còn là đích của nhóm chứa Agent.
	l.exec(progress, ids[0], "1.0.0", 400) // Cũ và không còn là đích: xoá.
	l.exec(progress, ids[1], "1.0.0", 364) // Chưa đủ cũ.
	halt := `INSERT INTO agent_version_halt (version, failed, tried, halted_at, resumed_at, resumed_by, resumed_by_name)
	         VALUES ($1, 5, 5, now() - interval '500 days', now() - make_interval(days => $2), gen_random_uuid(), 'lan')`
	l.exec(halt, "0.8.0", 400)
	l.exec(halt, "0.9.0", 364)
	l.exec(`INSERT INTO agent_version_halt (version, failed, tried, halted_at) VALUES ('0.7.0', 5, 5, now() - interval '500 days')`)
	lock := `INSERT INTO agent_upgrade_lock (locked_at, released_at, released_by, released_by_name)
	         VALUES (now() - interval '500 days', now() - make_interval(days => $1), gen_random_uuid(), 'lan')`
	l.exec(lock, 400)
	l.exec(lock, 364)
	l.exec(`INSERT INTO agent_upgrade_lock (locked_at) VALUES (now() - interval '500 days')`)
	left := func() []int {
		return []int{l.count(`SELECT count(*) FROM agent_upgrade`), l.count(`SELECT count(*) FROM agent_version_halt`),
			l.count(`SELECT count(*) FROM agent_upgrade_lock`)}
	}

	require.NoError(t, l.sweeper.Sweep(t.Context()))
	require.Equal(t, []int{2, 2, 2}, left())
	require.Equal(t, 1, l.count(`SELECT count(*) FROM agent_upgrade WHERE version = '1.1.0'`))

	// Trong ngày không dọn nữa; qua một ngày thì dọn.
	l.exec(progress, ids[1], "0.9.0", 400)
	l.clock.forward(23 * time.Hour)
	require.NoError(t, l.sweeper.Sweep(t.Context()))
	require.Equal(t, []int{3, 2, 2}, left())
	l.clock.forward(time.Hour)
	require.NoError(t, l.sweeper.Sweep(t.Context()))
	require.Equal(t, []int{2, 2, 2}, left())

	// Phiên bản đích trong lịch sử policy đi cùng phiên bản policy của nó (việc mở 6): chỉ bản nhóm đang dùng ở lại.
	l.publish("1.2.0")
	l.saveTarget(group, toVersion("1.2.0"))
	history := func() int {
		return l.count(`SELECT count(*) FROM agent_group_policy_agent_version WHERE group_id = $1`, group)
	}
	require.Equal(t, 2, history())
	l.exec(`UPDATE agent_group_policy SET created_at = now() - interval '366 days'`)
	require.NoError(t, agentmanagement.PurgePolicyHistory(t.Context(), l.runtime))
	require.Equal(t, 1, history())
	require.Equal(t, "1.2.0", l.get(group).GetEffectiveAgentVersion().GetVersion())
	require.Empty(t, l.errors.String())
}
