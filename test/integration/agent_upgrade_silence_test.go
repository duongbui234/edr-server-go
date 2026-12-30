package integration

// Máy im lặng sau khi được phép cài (06.21 mục 9.1 và 18; phiếu Phase 6 số 12). Đồng hồ tiến trình là giả, nên 30 phút chạy
// tốt chỉ là 120 vòng quét liền nhau; tuổi của báo cáo và của phiên thì lùi bằng SQL, vì hai thứ đó theo giờ PostgreSQL.

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// sweepEvery là nhịp quét của Agent Management.
const sweepEvery = 15 * time.Second

// asks là một lần Agent Gateway hỏi danh sách thu hồi, việc nó làm mỗi 10 giây.
func (l *upgradeLab) asks() {
	l.t.Helper()
	_, err := l.sessions.ListRevokedCertificates(l.t.Context(), &am.ListRevokedCertificatesRequest{})
	require.NoError(l.t, err)
}

// sweeps cho server chạy tốt thêm d theo đồng hồ tiến trình: từng nhịp, Gateway hỏi được rồi vòng quét chạy.
func (l *upgradeLab) sweeps(d time.Duration) {
	l.t.Helper()
	for range int(d / sweepEvery) {
		l.clock.forward(sweepEvery)
		l.asks()
		require.NoError(l.t, l.sweeper.Sweep(l.t.Context()))
	}
}

// steady cho server chạy tốt đủ lâu để được tính Máy im lặng, kể cả khi đây là những vòng đầu tiên.
func (l *upgradeLab) steady() {
	l.t.Helper()
	l.sweeps(30*time.Minute + sweepEvery)
	require.EqualValues(l.t, 1800, l.watched())
}

// watched đọc số đo thời gian server đã chạy tốt liền, giây.
func (l *upgradeLab) watched() float64 {
	l.t.Helper()
	families, err := l.metrics.Gather()
	require.NoError(l.t, err)
	for _, family := range families {
		if family.GetName() == "edr_agent_management_upgrade_silence_watch_seconds" {
			return family.GetMetric()[0].GetGauge().GetValue()
		}
	}
	l.t.Fatal("không có số đo thời gian chạy tốt")
	return 0
}

// installing mở phiên với bản 1.0.0 rồi xin cài 1.1.0, như Agent sắp khởi động lại. Lần được phép đó cách đây ago.
func (l *upgradeLab) installing(ago time.Duration, agents ...*upgradeAgent) {
	l.t.Helper()
	for _, a := range agents {
		a.open("1.0.0", nil)
		require.True(l.t, a.ask("1.1.0", saysRestarting))
	}
	l.allowed(ago, agents...)
}

// allowed đặt lại lần được phép cài của agents là cách đây ago, và phiên cũ của chúng mở ngay trước đó.
func (l *upgradeLab) allowed(ago time.Duration, agents ...*upgradeAgent) {
	l.t.Helper()
	for _, a := range agents {
		l.exec(`UPDATE agent_upgrade SET reported_at = now() - make_interval(secs => $2) WHERE agent_id = $1`, a.id, ago.Seconds())
		l.opened(a, ago+time.Minute)
	}
}

// opened đặt lúc mở phiên hiện hành của a là cách đây ago. Phiên vẫn online.
func (l *upgradeLab) opened(a *upgradeAgent, ago time.Duration) {
	l.t.Helper()
	l.exec(`UPDATE agent_session SET opened_at = now() - make_interval(secs => $2) WHERE agent_id = $1 AND is_current`, a.id, ago.Seconds())
}

// startSilenceLab dựng lab có một nhóm đích 1.1.0. Trả ID nhóm.
func startSilenceLab(t *testing.T) (l *upgradeLab, group string) {
	t.Helper()
	l = startUpgradeLab(t, nil)
	l.publish("1.1.0")
	group = l.group("Kế toán", "")
	l.saveTarget(group, toVersion("1.1.0"))
	return l, group
}

// TestSilentMachineFailsThenIsCorrected (06.21 mục 7.2, 9.1; mục 18, ca 21, 14, 14d; phiếu 12 tiêu chí 5, 8, 9): Máy được phép
// cài rồi im 30 phút trong lúc Máy khác nối mới vào được thì thành Lỗi. Nó nối lại thì kết quả thật thắng, và Máy chỉ tắt giữa
// chừng thì được cài tiếp mà không ai phải bấm.
func TestSilentMachineFailsThenIsCorrected(t *testing.T) {
	t.Parallel()
	l, group := startSilenceLab(t)
	list := l.agents(group, "1.0.0", 7)
	upgraded, broken, resumed, blamed, fresh, busy, witness := list[0], list[1], list[2], list[3], list[4], list[5], list[6]
	l.installing(31*time.Minute, upgraded, broken, resumed, blamed, busy)
	l.installing(20*time.Minute, fresh)
	witness.open("1.0.0", nil)
	l.opened(witness, 11*time.Minute)

	// Agent đang mở phiên thì giữ dòng của nó: vòng quét phải bỏ qua, không chờ.
	hold, err := l.super.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = hold.Rollback() }()
	_, err = hold.ExecContext(t.Context(), `SELECT 1 FROM agent_upgrade WHERE agent_id = $1 FOR UPDATE`, busy.id)
	require.NoError(t, err)
	l.steady()
	require.NoError(t, hold.Rollback())
	for _, a := range []*upgradeAgent{upgraded, broken, resumed, blamed} {
		require.Equal(t, "failed/silent/t", a.row("1.1.0"))
	}
	require.Equal(t, "restarting/-/f", fresh.row("1.1.0"), "chưa đủ 30 phút")
	require.Equal(t, "restarting/-/f", busy.row("1.1.0"))
	require.Empty(t, witness.row("1.1.0"))
	require.EqualValues(t, 4, l.counted("failed"))
	got := upgraded.shown()
	require.Equal(t, []string{contract.UpgradeFailed, contract.UpgradeReasonSilent, ""}, []string{got.GetState(), got.GetReason(), got.GetDetail()})
	require.True(t, got.GetRetryable())

	// Nối lại với bản mới: chỉ là chậm.
	upgraded.open("1.1.0", nil)
	require.Equal(t, "upgraded/-/t", upgraded.row("1.1.0"))
	// Nối lại với bản cũ và kể lý do thật: vẫn là một lần lỗi, không đếm thêm.
	broken.open("1.0.0", &uplink.UpgradeStatus{Version: "1.1.0", State: saysFailed, Failure: uplink.UpgradeFailure_UPGRADE_FAILURE_START, Detail: []byte("thoát mã 3")})
	require.Equal(t, "failed/start_failed/t", broken.row("1.1.0"))
	require.Equal(t, "thoát mã 3", broken.shown().GetDetail())
	require.False(t, broken.ask("1.1.0", saysDownloading), "lỗi thật thì không tự thử lại")
	require.EqualValues(t, 4, l.counted("failed"))
	// Máy tắt giữa chừng, bật lại ở ngăn cũ: hỏi lại và được cài tiếp.
	resumed.open("1.0.0", nil)
	require.Equal(t, "failed/silent/t", resumed.row("1.1.0"))
	require.True(t, resumed.ask("1.1.0", saysRestarting))
	require.Equal(t, "restarting/-/f", resumed.row("1.1.0"))
	resumed.open("1.1.0", nil)
	require.Equal(t, "upgraded/-/t", resumed.row("1.1.0"))
	// Phiên bản đã được Cho chạy tiếp từ lúc đó: các lỗi cũ thôi được đếm, và Máy phải chờ người bấm Thử lại.
	l.exec(`UPDATE agent_upgrade SET counted = false WHERE agent_id = $1`, blamed.id)
	blamed.open("1.0.0", nil)
	require.False(t, blamed.ask("1.1.0", saysRestarting))
	require.False(t, blamed.ask("1.1.0", saysDownloading))
	require.Equal(t, "failed/silent/f", blamed.row("1.1.0"))

	// Phiên bản bị ngừng và phiên đứt rồi nối lại trong lúc cài thì vẫn là đang cài; im luôn sau đó thì vẫn thành Lỗi.
	l.halt("1.1.0")
	fresh.open("1.0.0", &uplink.UpgradeStatus{Version: "1.1.0", State: saysRestarting})
	require.Equal(t, "restarting/-/f", fresh.row("1.1.0"))
	l.sweeps(sweepEvery)
	require.Equal(t, "failed/silent/t", busy.row("1.1.0"), "giao dịch giữ dòng đã xong")
	require.Equal(t, "restarting/-/f", fresh.row("1.1.0"), "lần nối lại tính là có tin")
	l.allowed(31*time.Minute, fresh)
	l.sweeps(sweepEvery)
	require.Equal(t, "failed/silent/t", fresh.row("1.1.0"))
	require.Empty(t, l.errors.String())
}

// TestServerFaultsNeverBlameAMachine (06.21 mục 9.1; mục 18, ca 22; phiếu 12 tiêu chí 9): mỗi khi server có trục trặc, không
// Máy nào bị tính im lặng trước khi server chạy tốt đủ 30 phút mới. Mỗi ca bắt đầu lúc server đã chạy tốt đủ lâu và có một
// Máy im từ ba giờ trước, nên chỉ có trục trặc giữ nó lại. Đồng hồ PostgreSQL nhảy thì thử ở bài của silenceWatch.
func TestServerFaultsNeverBlameAMachine(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		fault func(t *testing.T, l *upgradeLab, silent func()) // silent đặt Máy im lặng vào; gọi đúng một lần.
	}{
		{"Gateway không hỏi trong 35 phút", func(t *testing.T, l *upgradeLab, silent func()) {
			for minute := range 35 {
				for range int(time.Minute / sweepEvery) {
					l.clock.forward(sweepEvery)
					require.NoError(t, l.sweeper.Sweep(t.Context()))
				}
				if minute == 2 { // Hai phút đầu vòng quét chưa biết Gateway đã hỏng, và lúc đó tính Máy im lặng là đúng.
					silent()
				}
			}
		}},
		{"PostgreSQL trả lỗi trong 35 phút", func(t *testing.T, l *upgradeLab, silent func()) {
			silent()
			// Chỉ ngắt role của dịch vụ khỏi database riêng của bài này; superuser của bài thử vẫn vào được.
			l.exec(`REVOKE CONNECT ON DATABASE ` + l.name + ` FROM PUBLIC, agent_management_runtime`)
			l.exec(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = current_database() AND usename = 'agent_management_runtime'`)
			for range int(35 * time.Minute / sweepEvery) {
				l.clock.forward(sweepEvery)
				require.Error(t, l.sweeper.Sweep(t.Context()))
			}
			l.exec(`GRANT CONNECT ON DATABASE ` + l.name + ` TO agent_management_runtime`)
		}},
		{"tiến trình treo 3 phút", func(t *testing.T, l *upgradeLab, silent func()) {
			silent()
			l.clock.forward(3 * time.Minute) // Gateway cũng không hỏi được trong lúc đó.
			require.NoError(t, l.sweeper.Sweep(t.Context()))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, group := startSilenceLab(t)
			a := l.agents(group, "1.0.0", 1)[0]
			l.steady()
			tc.fault(t, l, func() { l.installing(3*time.Hour, a) })
			require.Zero(t, l.watched())
			require.Equal(t, "restarting/-/f", a.row("1.1.0"))
			l.sweeps(30*time.Minute - sweepEvery)
			require.Equal(t, "restarting/-/f", a.row("1.1.0"))
			require.Less(t, l.watched(), 1800.0)
			l.sweeps(sweepEvery)
			require.Equal(t, "failed/silent/t", a.row("1.1.0"))
			require.EqualValues(t, 1, l.counted("failed"))
		})
	}
}

// TestSilenceNeedsProofThatMachinesCanConnect (06.21 mục 9.1; mục 18, ca 22b; phiếu 12 tiêu chí 8, 9): không có Máy nào nối
// mới vào được sau lúc Máy đang cài đáng lẽ phải nối lại thì chưa kết luận, vì có thể lỗi nằm ở đường nối. Quá 2 giờ thì vẫn
// tính, nên bản làm im mọi Máy lúc nửa đêm vẫn bị ghi nhận.
func TestSilenceNeedsProofThatMachinesCanConnect(t *testing.T) {
	t.Parallel()
	l, group := startSilenceLab(t)
	list := l.agents(group, "1.0.0", 30)
	silent, online, late := list[:26], list[26:29], list[29]
	for _, a := range list[26:] {
		a.open("1.0.0", nil)
	}
	failed := func() int {
		return l.count(`SELECT count(*) FROM agent_upgrade WHERE state = 'failed' AND reason = 'silent'`)
	}
	// Chứng chỉ của Gateway hết hạn 40 phút trước: các phiên cũ vẫn online, và có Máy vừa vào được ngay trước lúc đó.
	l.installing(40*time.Minute, silent...)
	for _, a := range online {
		l.opened(a, 5*time.Hour)
	}
	l.opened(late, 38*time.Minute)
	l.steady()
	require.Zero(t, failed())
	// Gateway có chứng chỉ mới. Máy đầu tiên vào được cách đây 9 phút: các Máy khác có thể đang nghỉ giữa hai đợt nối lại.
	l.opened(late, 9*time.Minute)
	l.sweeps(sweepEvery)
	require.Zero(t, failed())

	// Nửa đêm, bản hỏng làm im mọi Máy và không ai mở phiên.
	l.opened(late, 5*time.Hour)
	l.allowed(119*time.Minute, silent...)
	l.sweeps(sweepEvery)
	require.Zero(t, failed())
	l.allowed(121*time.Minute, silent...)
	l.sweeps(sweepEvery)
	require.Equal(t, 26, failed())
	require.EqualValues(t, 26, l.counted("failed"))

	// Đủ bằng chứng thì không đợi tới 2 giờ. 26 Máy lỗi đã làm phiên bản bị ngừng; bài này chỉ bàn việc tính im lặng, nên gỡ cả
	// lần ngừng đó.
	require.Equal(t, 1, l.count(`SELECT count(*) FROM agent_version_halt WHERE resumed_at IS NULL`))
	l.exec(`DELETE FROM agent_upgrade`)
	l.exec(`DELETE FROM agent_version_halt`)
	l.installing(40*time.Minute, silent[0])
	l.opened(late, 11*time.Minute)
	l.sweeps(sweepEvery)
	require.Equal(t, 1, failed())
}

// TestOnlyMachineFailsAfterTwoHours (06.21 mục 18, ca 22b): tổ chức chỉ có một Máy thì không bao giờ có Máy khác làm chứng.
func TestOnlyMachineFailsAfterTwoHours(t *testing.T) {
	t.Parallel()
	l, group := startSilenceLab(t)
	a := l.agents(group, "1.0.0", 1)[0]
	l.installing(110*time.Minute, a)
	l.steady()
	require.Equal(t, "restarting/-/f", a.row("1.1.0"))
	l.allowed(121*time.Minute, a)
	l.sweeps(sweepEvery)
	require.Equal(t, "failed/silent/t", a.row("1.1.0"))
}

// TestMachinesThatRoseDuringARollbackAreNotBlamed (06.21 mục 9.1; mục 18, ca 22a; phiếu 12 tiêu chí 9): Agent Management lùi
// về bản cũ trong lúc nhiều Máy đang cài. Bản cũ chỉ ghi agent_version, không đụng agent_upgrade, nên khi nâng lại các dòng
// vẫn là "restarting" dù Máy đã lên. Vòng quét phải ghi chúng là đã lên và đếm chúng cùng với các Máy lỗi thật.
func TestMachinesThatRoseDuringARollbackAreNotBlamed(t *testing.T) {
	t.Parallel()
	l, group := startSilenceLab(t)
	results := func() string {
		t.Helper()
		var out string
		require.NoError(t, l.super.QueryRowContext(t.Context(), `
			SELECT count(*) FILTER (WHERE state = 'upgraded' AND reason IS NULL) || ' lên, ' || count(*) FILTER (WHERE state = 'failed') || ' lỗi, '
			       || count(*) FILTER (WHERE counted) || ' có đếm' FROM agent_upgrade`).Scan(&out))
		return out
	}
	rose := func(agents []*upgradeAgent) {
		t.Helper()
		for _, a := range agents {
			l.exec(`UPDATE agent SET agent_version = '1.1.0' WHERE agent_id = $1`, a.id)
			l.opened(a, 20*time.Minute)
		}
	}
	six := l.agents(group, "1.0.0", 6)
	l.installing(40*time.Minute, six...)
	rose(six)
	l.steady() // Bản vừa nâng lại chưa biết gì về 30 phút trước đó.
	require.Equal(t, "6 lên, 0 lỗi, 6 có đếm", results())
	require.Equal(t, contract.UpgradeOnTarget, six[0].shown().GetState())

	l.exec(`DELETE FROM agent_upgrade`)
	many := l.agents(group, "1.0.0", 45)
	l.installing(40*time.Minute, many...)
	rose(many[:40])
	l.sweeps(sweepEvery)
	require.Equal(t, "40 lên, 5 lỗi, 45 có đếm", results(), "chỉ đếm Máy lỗi thì tỉ lệ lỗi thành 5 trên 5")
	require.Equal(t, []float64{46, 5}, []float64{l.counted("upgraded"), l.counted("failed")})
}

// TestTwoSweepersCountEachMachineOnce (06.21 mục 9.1): hai bản Agent Management cùng quét thì mỗi Máy im lặng vẫn chỉ thành
// Lỗi và được đếm một lần.
func TestTwoSweepersCountEachMachineOnce(t *testing.T) {
	t.Parallel()
	l, group := startSilenceLab(t)
	other := l.replica()
	for range 121 {
		l.sweeps(sweepEvery)
		require.NoError(t, other.Sweep(t.Context()))
	}
	list := l.agents(group, "1.0.0", 60)
	l.installing(3*time.Hour, list...)
	failures := make([]error, 2)
	var wg sync.WaitGroup
	for i, sweeper := range []*agentmanagement.UpgradeSweeper{l.sweeper, other} {
		wg.Go(func() { failures[i] = sweeper.Sweep(t.Context()) })
	}
	wg.Wait()
	require.NoError(t, errors.Join(failures...))
	l.sweeps(sweepEvery) // Dòng mà cả hai vòng cùng bỏ qua vì bên kia đang giữ.
	require.Equal(t, 60, l.count(`SELECT count(*) FROM agent_upgrade WHERE state = 'failed' AND reason = 'silent' AND counted`))
	require.EqualValues(t, 60, l.counted("failed"))
}
