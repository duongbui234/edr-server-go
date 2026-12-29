package integrationservice_test

// Cảnh báo hệ thống "Nguồn IoC đang hỏng" (06.22 mục 40, ticket 26). Test lùi các mốc giờ trong kho thay vì chờ, rồi
// tự gọi vòng theo dõi.

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/taxiisim"
)

// failingAlerts chạy vòng theo dõi hai lần rồi đếm cảnh báo "đang hỏng" của nguồn tên name đang chờ đưa lên topic.
// Chạy hai lần để thấy cảnh báo không lặp theo nhịp của vòng.
func (p *pullLab) failingAlerts(name string) int {
	p.t.Helper()
	require.NoError(p.t, p.loop.Watch(p.t.Context()))
	require.NoError(p.t, p.loop.Watch(p.t.Context()))
	return p.number(`SELECT count(*) FROM alert_outbox WHERE kind = $1 AND connection = $2`,
		alertcontract.KindIocSourceFailing, "ioc:"+name)
}

// ago đặt một mốc giờ của nguồn về cách đây age. column là tên cột do test viết.
func (p *pullLab) ago(column string, age time.Duration) {
	p.t.Helper()
	p.exec(`UPDATE ioc_source_state SET `+column+` = clock_timestamp() - make_interval(secs => $2) WHERE source_id = $1`,
		p.source, age.Seconds())
}

// Hỏng liền quá 24 giờ thì đúng một cảnh báo mức Trung bình mang tên nguồn; khỏi rồi hỏng lại là một cảnh báo nữa.
func TestIocFailingSourceRaisesOneAlertPerEpisode(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
	p.run()
	require.Zero(t, p.failingAlerts(sourceName), "nguồn khoẻ")

	p.sim.Set(taxiisim.Scenario{Status: http.StatusInternalServerError})
	p.due()
	p.run()
	require.True(t, p.state().failingSince.Valid)
	require.Zero(t, p.failingAlerts(sourceName), "mới hỏng")
	p.ago("failing_since", 23*time.Hour)
	require.Zero(t, p.failingAlerts(sourceName), "chưa đủ 24 giờ")

	p.ago("failing_since", 25*time.Hour)
	require.Equal(t, 1, p.failingAlerts(sourceName))
	// Bản tin dựng từ dòng đó: mức Trung bình, mọi tài khoản xem được.
	message, err := alertcontract.SystemAlert{
		Kind: alertcontract.KindIocSourceFailing, OccurrenceID: uuid.New(), OccurredAt: time.Now(), Connection: "ioc:" + sourceName,
	}.Message()
	require.NoError(t, err)
	require.Equal(t, alertcontract.SeverityMedium, message.Severity)
	require.Contains(t, alertcontract.GlobalRuleIDs(), message.RuleID.String())

	// Kéo được lại: cờ hạ, không thêm cảnh báo.
	p.sim.Set(hashes(time.Now(), 1))
	p.due()
	p.run()
	require.Equal(t, 1, p.failingAlerts(sourceName))
	require.Zero(t, p.number(`SELECT count(*) FROM ioc_source_state WHERE alerted_failing`))
	// Đợt hỏng mới được báo lại.
	p.ago("failing_since", 25*time.Hour)
	require.Equal(t, 2, p.failingAlerts(sourceName))
}

// Nguồn chưa từng kéo được cũng bị báo: hỏng từ lượt đầu, hoặc không được kéo lượt nào.
func TestIocFailingSourceThatNeverPulledIsReported(t *testing.T) {
	t.Parallel()
	t.Run("mọi lượt đều hỏng", func(t *testing.T) {
		t.Parallel()
		p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
		p.sim.Set(taxiisim.Scenario{Status: http.StatusUnauthorized})
		p.run()
		require.False(t, p.state().lastOK.Valid)
		p.ago("failing_since", 25*time.Hour)

		require.Equal(t, 1, p.failingAlerts(sourceName))
	})
	// Vòng kéo kẹt hay không chạy: không có lần hỏng nào được ghi, tính từ lúc bật cộng một chu kỳ (một giờ).
	t.Run("không lượt nào chạy", func(t *testing.T) {
		t.Parallel()
		p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
		p.ago("enabled_at", 24*time.Hour+59*time.Minute)
		require.Zero(t, p.failingAlerts(sourceName))

		p.ago("enabled_at", 25*time.Hour+time.Minute)

		require.Equal(t, 1, p.failingAlerts(sourceName))
	})
}

// Kéo giờ vẫn được mà lượt kéo toàn bộ hỏng quá 48 giờ: việc gỡ IoC cũ đã đứng. Một lượt kéo giờ được sau đó không
// làm cảnh báo lặp lại.
func TestIocFailingSourceWhoseFullPullStoppedIsReported(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
	p.run()
	p.ago("enabled_at", 100*time.Hour)
	p.ago("last_full_ok_at", 47*time.Hour)
	require.Zero(t, p.failingAlerts(sourceName))

	p.ago("last_full_ok_at", 49*time.Hour)
	require.Equal(t, 1, p.failingAlerts(sourceName))

	p.due()
	p.run() // Lượt kéo phần mới.
	require.Equal(t, 1, p.failingAlerts(sourceName))
	require.Equal(t, 1, p.number(`SELECT count(*) FROM ioc_source_state WHERE alerted_failing`), "còn một điều kiện đúng thì giữ cờ")
}

// Kéo vẫn xong mà danh sách không còn IoC nào thì cũng là hỏng. Bật lại thì đợi lượt đầu của đợt mới rồi mới xét.
func TestIocFailingSourceThatYieldsNothingIsReported(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, taxiisim.Scenario{})
	p.run()
	require.Empty(t, p.state().code)
	require.Equal(t, 1, p.failingAlerts(sourceName))

	version, err := p.toggle(p.source, p.config().GetVersion(), false)
	require.NoError(t, err)
	_, err = p.toggle(p.source, version, true)
	require.NoError(t, err)
	require.Equal(t, 1, p.failingAlerts(sourceName), "chưa kéo lượt nào từ lần bật này")
	p.run()
	require.Equal(t, 2, p.failingAlerts(sourceName))
}

// Hai nguồn hỏng là hai cảnh báo.
func TestIocFailingSourcesAreReportedSeparately(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
	other := p.request()
	other.Settings.Name = "Nguồn khác"
	p.enabled(other)
	p.exec(`UPDATE ioc_source_state SET failing_since = clock_timestamp() - interval '25 hours'`)

	require.Equal(t, 1, p.failingAlerts(sourceName))
	require.Equal(t, 1, p.failingAlerts("Nguồn khác"))
}

// Nguồn đang tắt không bị coi là hỏng, dù mọi mốc đã cũ; bật lại thì tính lại từ đầu.
func TestIocDisabledSourceIsNeverReportedFailing(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
	p.run()
	version, err := p.toggle(p.source, p.config().GetVersion(), false)
	require.NoError(t, err)
	for _, column := range []string{"failing_since", "enabled_at", "last_ok_at", "last_full_ok_at"} {
		p.ago(column, 100*time.Hour)
	}
	require.Zero(t, p.failingAlerts(sourceName))

	_, err = p.toggle(p.source, version, true)
	require.NoError(t, err)

	require.Zero(t, p.failingAlerts(sourceName), "lần kéo được cuối đã cũ nhưng nguồn vừa bật lại")
}

// Đồng hồ PostgreSQL bị chỉnh lùi: mốc nằm ở tương lai được kéo về hiện tại để cảnh báo không bị hoãn.
func TestIocFailingWatchPullsFutureTimesBackToNow(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
	p.run()
	for _, column := range []string{"failing_since", "enabled_at", "last_ok_at", "last_full_ok_at"} {
		p.ago(column, -100*time.Hour)
	}

	require.Zero(t, p.failingAlerts(sourceName))

	require.Equal(t, 1, p.number(`SELECT count(*) FROM ioc_source_state WHERE greatest(failing_since, enabled_at, last_ok_at,
		last_full_ok_at) <= clock_timestamp()`))
}

// Sau khôi phục database, các mốc của bản sao lưu không làm mọi nguồn bị báo hỏng ngay; vẫn hỏng thật thì sau một ngày
// có cảnh báo.
func TestIocFailingClocksRestartAfterARestore(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
	p.run()
	for _, column := range []string{"failing_since", "enabled_at", "last_ok_at", "last_full_ok_at"} {
		p.ago(column, 72*time.Hour)
	}

	p.exec(markIocRestored(t))

	require.Zero(t, p.failingAlerts(sourceName))
	p.ago("enabled_at", 26*time.Hour)
	require.Equal(t, 1, p.failingAlerts(sourceName))
}

// Lời tắt đang chạy, chưa commit, thì vòng theo dõi bỏ qua nguồn đó thay vì đọc bản cũ còn đang bật.
func TestIocFailingSourceBeingTurnedOffIsNotReported(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
	p.run()
	p.ago("failing_since", 25*time.Hour)
	tx, err := p.admin.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.
	_, err = tx.ExecContext(t.Context(), `UPDATE ioc_source SET enabled = false WHERE source_id = $1`, p.source)
	require.NoError(t, err)

	require.Zero(t, p.failingAlerts(sourceName))
	require.NoError(t, tx.Commit())
	require.Zero(t, p.failingAlerts(sourceName))
}
