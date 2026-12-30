package integration

// Giữ lại bản đang thử bất thường, nút Cho đi tiếp và Bỏ bản này, hai loại cảnh báo, và lượt dọn (06.20 mục 26, 27.1, 30 và 32;
// phiếu Phase 6 số 18). Dùng phòng thử của content_trial_test.go.

import (
	"context"
	"io"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
)

// trial đọc bản đang thử như trang đọc.
func (l *trialLab) trial() *am.ContentRelease {
	l.t.Helper()
	return l.rollout().GetTrial()
}

// requireHeld kiểm bản 2.0.0 vẫn đang thử nhưng bị giữ lại vì reason.
func (l *trialLab) requireHeld(reason string) {
	l.t.Helper()
	require.Equal(l.t, []string{"2.0.0", "1.0.0", ""}, l.stages())
	require.Equal(l.t, reason, l.trial().GetHeldReason())
	require.NotNil(l.t, l.trial().GetHeldAt())
}

// requireNotHeld quét một lượt rồi kiểm bản đang thử không bị giữ.
func (l *trialLab) requireNotHeld(why string) {
	l.t.Helper()
	l.sweep()
	require.Empty(l.t, l.trial().GetHeldReason(), why)
}

// alerts đếm cảnh báo loại kind trong content_alert.
func (l *trialLab) alerts(kind string) int {
	l.t.Helper()
	return l.count(`SELECT count(*) FROM content_alert WHERE kind = $1`, kind)
}

// continueWith bấm Cho đi tiếp với ba số cho trước. Trả lỗi nguyên văn.
func (l *trialLab) continueWith(failures, files, lost uint32) error {
	l.t.Helper()
	_, err := l.content.ContinueContentTrial(l.t.Context(), &am.ContinueContentTrialRequest{
		Actor: commandActor("administrator"), ReleaseId: l.trial().GetReleaseId(), Revision: l.rollout().GetRevision(),
		FailuresSeen: failures, FilesSeen: files, LostSeen: lost,
	})
	return err
}

// continueSeen bấm Cho đi tiếp với đúng ba số trang đang hiện.
func (l *trialLab) continueSeen() {
	l.t.Helper()
	trial := l.trial()
	require.NoError(l.t, l.continueWith(trial.GetUnreviewedFailures(), trial.GetUnreviewedFiles(), trial.GetUnreviewedLost()))
	require.Empty(l.t, l.trial().GetHeldReason())
}

// dropTrial bấm Bỏ bản này ở bản đang thử.
func (l *trialLab) dropTrial(actor *am.AdminActor, reason string) error {
	l.t.Helper()
	_, err := l.content.DropContentTrial(l.t.Context(), &am.DropContentTrialRequest{
		Actor: actor, ReleaseId: l.trial().GetReleaseId(), Revision: l.rollout().GetRevision(), Reason: reason,
	})
	return err
}

// reports là Status của Máy đang chạy 2.0.0 theo dấu đang được giao, đã cách ly quarantined tệp và chết crashes lần.
func (a *contentAgent) reports(quarantined, crashes uint32) *uplink.ContentStatus {
	a.l.t.Helper()
	report := runs("2.0.0", a.target().GetMark())
	report.Quarantined, report.Crashes = quarantined, crashes
	return report
}

// breaks báo Máy đang chạy 1.0.0 vì không dùng được 2.0.0.
func (a *contentAgent) breaks(failure uplink.ContentFailure) {
	a.l.t.Helper()
	var mark int64
	require.NoError(a.l.t, a.l.super.QueryRowContext(a.l.t.Context(), `SELECT mark FROM content_release WHERE stage = 'trial'`).Scan(&mark))
	a.say(failsAt("1.0.0", "2.0.0", mark, failure))
}

// retries xin nạp lại 2.0.0 theo dấu mới rồi báo đang chạy nó.
func (a *contentAgent) retries(runID byte) {
	a.l.t.Helper()
	var mark int64
	require.NoError(a.l.t, a.l.super.QueryRowContext(a.l.t.Context(), `SELECT mark FROM content_release WHERE stage = 'trial'`).Scan(&mark))
	require.True(a.l.t, a.ask("2.0.0", mark, run(runID), false))
	a.say(runs("2.0.0", mark))
}

// resetTrial xoá bản 2.0.0 và mọi dấu vết của nó, để ca sau bắt đầu lại.
func (l *trialLab) resetTrial() {
	l.t.Helper()
	l.exec(`DELETE FROM content_alert`)
	l.exec(`DELETE FROM content_trial_file`)
	l.exec(`DELETE FROM content_load`)
	l.exec(`DELETE FROM content_release WHERE version = '2.0.0'`)
	l.exec(`UPDATE agent_status_report SET content_seen = content_mark`)
}

// Mỗi lý do giữ lại (ca 43–45, 48, 78, 79): giữ đúng lúc, trang nói lý do, một cảnh báo, không Máy nào ngoài các Máy đã nạp
// được giao thêm bản đó.
func TestContentTrialIsHeld(t *testing.T) {
	l := startTrialLab(t)
	cases := []struct {
		name, reason string
		// spoil đưa bản đang thử vừa bấm vào đúng tình huống; nó tự kiểm những bước chưa được giữ.
		spoil func()
	}{
		{"24 giờ chưa Máy nào nạp", contract.ContentHeldNotLoaded, func() {
			require.NoError(t, l.tryStart("2.0.0", false))
			require.WithinDuration(t, time.Now().Add(24*time.Hour), l.trial().GetHoldDueAt().AsTime(), time.Minute, "trang nói hạn này")
			l.elapse(24*time.Hour - time.Minute)
			l.requireNotHeld("chưa đủ 24 giờ")
			l.elapse(2 * time.Minute)
			l.exec(`UPDATE content_rollout SET resumed_at = statement_timestamp()`)
			l.requireNotHeld("dịch vụ vừa chạy lại thì cho Máy một giờ")
			l.exec(`UPDATE content_rollout SET resumed_at = statement_timestamp() - interval '61 minutes'`)
		}},
		{"một Máy nạp lỗi", contract.ContentHeldLoadFailed, func() {
			agents := l.tried("2.0.0", 2)
			agents[0].breaks(brokeEngine)
		}},
		{"lỗi trước khi xin phép", contract.ContentHeldLoadFailed, func() {
			require.NoError(t, l.tryStart("2.0.0", false))
			l.contentAgents(l.trialGroup, 1)[0].breaks(brokePackage)
		}},
		{"11 tệp Agent tự đếm, đường sự kiện kẹt", contract.ContentHeldQuarantine, func() {
			a := l.tried("2.0.0", 1)[0]
			a.say(a.reports(10, 0))
			l.requireNotHeld("10 tệp chưa phải là quá")
			a.say(a.reports(11, 0))
		}},
		{"9 trên 10 Máy chết lặng", contract.ContentHeldSilent, func() {
			agents := l.tried("2.0.0", 10)
			for _, a := range agents[1:] {
				a.quiet(time.Hour)
			}
			l.elapse(4*time.Hour + time.Minute)
			l.requireNotHeld("vừa hết giờ thử thì đợi thêm")
			require.WithinDuration(t, time.Now().Add(24*time.Hour-time.Minute), l.trial().GetHoldDueAt().AsTime(), time.Minute)
			l.elapse(23 * time.Hour)
			l.requireNotHeld("chưa đủ 24 giờ đợi thêm")
			l.elapse(time.Hour)
		}},
		{"gói không còn trong kho", contract.ContentHeldPackageMissing, func() {
			l.tried("2.0.0", 1)
			l.exec(`DELETE FROM package_catalog WHERE version = '2.0.0'`)
			l.elapse(4*time.Hour + time.Minute)
			l.requireNotHeld("vừa hết giờ thử thì đợi nhập lại")
			l.elapse(24 * time.Hour)
		}},
		{"database vừa khôi phục", contract.ContentHeldRestored, func() {
			l.tried("2.0.0", 1)
			l.exec(`UPDATE agent_status_report SET content_seen = (SELECT last_mark + 1 FROM content_rollout)`)
		}},
	}
	for _, c := range cases {
		c.spoil()
		l.sweep()
		l.requireHeld(c.reason)
		l.sweep() // Lượt sau không giữ lại lần nữa.
		require.Equal(t, 1, l.alerts("held"), c.name)
		require.Equal(t, 1.0, l.unlabeled("edr_agent_management_content_held"), c.name)
		require.Equal(t, 1, l.count(`SELECT count(*) FROM audit_events WHERE action = $1 AND actor_type = 'system'
			AND details->>'reason' = $2 AND object_id = $3`, contract.ContentHoldAction, c.reason, l.trial().GetReleaseId()), c.name)
		require.Empty(t, l.trial().GetWaitingFor(), c.name)
		require.Nil(t, l.trial().GetReleaseDueAt(), c.name)
		require.Nil(t, l.trial().GetHoldDueAt(), c.name)
		// Máy ngoài nhóm và Máy thử chưa nạp đều không được giao bản bị giữ, kể cả khi xin bằng dấu của nó.
		var mark int64
		require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT mark FROM content_release WHERE stage = 'trial'`).Scan(&mark))
		for _, group := range []string{l.otherGroup, l.trialGroup} {
			a := l.contentAgents(group, 1)[0]
			require.NotEqual(t, "2.0.0", a.target().GetVersion(), c.name)
			require.False(t, a.ask("2.0.0", mark, run(1), false), c.name)
		}
		l.elapse(100 * time.Hour)
		l.sweep()
		require.Equal(t, []string{"2.0.0", "1.0.0", ""}, l.stages(), "%s: bị giữ thì không tự ra", c.name)
		if c.reason == contract.ContentHeldRestored {
			require.Nil(t, l.trial().GetClockFrom(), "không biết đã thử thật bao lâu")
		}
		l.resetTrial()
		l.exec(`UPDATE agent SET lifecycle = 'unenrolled'`) // Máy của ca này không tính cho ca sau.
		if c.reason == contract.ContentHeldPackageMissing {
			l.stock("2.0.0")
		}
		l.sweep()
		require.Equal(t, 0.0, l.unlabeled("edr_agent_management_content_held"))
	}
	l.requireNoErrors()
}

// Trang của bản bị giữ vẫn đếm đủ Máy đang chạy nó, và nói bao nhiêu Máy sẽ không thử lại vì đã chết hay không trả lời.
func TestHeldContentTrialStillCountsItsMachines(t *testing.T) {
	l := startTrialLab(t)
	agents := l.tried("2.0.0", 4)
	agents[0].breaks(brokeCrash)
	agents[1].breaks(brokeEngine)
	agents[2].say(agents[2].reports(12, 0))
	l.sweep()
	l.requireHeld(contract.ContentHeldLoadFailed)
	trial := l.trial()
	require.Equal(t, []uint32{4, 2, 2, 1, 12, 2, 12, 0}, []uint32{trial.GetMachines(), trial.GetLoaded(), trial.GetFailed(), trial.GetNotRetrying(),
		trial.GetQuarantinedFiles(), trial.GetUnreviewedFailures(), trial.GetUnreviewedFiles(), trial.GetUnreviewedLost()})
	require.EqualValues(t, 4, l.rollout().GetTrialGroupMachines(), "hộp Phát hành ghi số Máy của nhóm thử")
	l.continueSeen()
	trial = l.trial()
	require.EqualValues(t, 1, trial.GetNotRetrying(), "Cho đi tiếp không làm Máy đã chết thử lại")
	require.EqualValues(t, 12, trial.GetQuarantinedFiles())
}

// Mỗi lần giữ một cảnh báo mức Trung bình (ca 70): Redpanda dừng thì gửi bù, gọi lại không gửi trùng, giữ lần hai là cảnh báo
// khác, và cảnh báo không gắn Máy nên mọi tài khoản thấy.
func TestContentHoldRaisesOneAlertEachTime(t *testing.T) {
	l := startTrialLab(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	publisher := func(broker string) *agentmanagement.ContentAlertPublisher {
		client, err := kgo.NewClient(kgo.SeedBrokers(broker))
		require.NoError(t, err)
		t.Cleanup(client.Close)
		return agentmanagement.NewContentAlertPublisher(l.runtime, client, log, prometheus.NewCounter(prometheus.CounterOpts{Name: "x_total", Help: "x"}))
	}
	agents := l.tried("2.0.0", 2)
	agents[0].breaks(brokeEngine)
	l.sweep()
	down, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	require.Error(t, publisher("127.0.0.1:1").Publish(down))
	require.Equal(t, 1, l.count(`SELECT count(*) FROM content_alert WHERE published_at IS NULL`))
	up := publisher(l.broker)
	require.NoError(t, up.Publish(t.Context()))
	require.NoError(t, up.Publish(t.Context()))
	first := alertMessages(t, l.broker, 1)[0]
	require.Equal(t, []any{alertcontract.SeverityMedium, "Bộ nhận diện đang thử bị giữ lại"}, []any{first.Severity, first.Title})
	require.Contains(t, first.EntityValue, "2.0.0 (")
	require.Contains(t, alertcontract.GlobalRuleIDs(), first.RuleID.String())

	l.continueSeen()
	agents[1].breaks(brokeEngine)
	l.sweep()
	l.requireHeld(contract.ContentHeldLoadFailed)
	require.NoError(t, up.Publish(t.Context()))
	require.NotEqual(t, first.OccurrenceID, alertMessages(t, l.broker, 2)[1].OccurrenceID)
}

// Cho đi tiếp chỉ cho qua đúng những gì người bấm đã thấy (ca 46, 97): tình hình xấu đi thì phải xem lại; cho qua rồi thì đúng
// lỗi và đúng tệp đó không giữ lại nữa, còn lỗi mới hay hơn 10 tệp mới thì giữ lại lần nữa.
func TestContinueContentTrialCoversOnlyWhatWasSeen(t *testing.T) {
	l := startTrialLab(t)
	agents := l.tried("2.0.0", 4)
	agents[0].breaks(brokeEngine)
	agents[1].say(agents[1].reports(11, 0))
	l.sweep()
	l.requireHeld(contract.ContentHeldLoadFailed)

	before := l.trial().GetHeldAt().AsTime()
	requireCommandError(t, l.continueWith(0, 11, 0), codes.FailedPrecondition, contract.RolloutChanged) // Chưa thấy lỗi đó.
	requireCommandError(t, l.continueWith(1, 0, 0), codes.FailedPrecondition, contract.RolloutChanged)  // Thêm 11 tệp so với lúc xem.
	require.Equal(t, before, l.trial().GetHeldAt().AsTime())
	require.Zero(t, l.count(`SELECT count(*) FROM content_load WHERE acknowledged OR quarantined_ok > 0`), "bị từ chối thì không ghi nhận gì")
	require.NoError(t, l.continueWith(1, 1, 0)) // Thêm đúng 10 tệp thì không bắt xem lại.
	require.Equal(t, []uint32{0, 0}, []uint32{l.trial().GetUnreviewedFailures(), l.trial().GetUnreviewedFiles()})
	l.requireSoundContent()

	agents[0].breaks(brokeEngine) // Lỗi cũ được báo lại mỗi phút.
	l.requireNotHeld("lỗi đã cho qua")
	agents[1].say(agents[1].reports(21, 0))
	l.requireNotHeld("thêm 10 tệp")
	agents[1].say(agents[1].reports(22, 0))
	l.sweep()
	l.requireHeld(contract.ContentHeldQuarantine)
	require.Equal(t, 2, l.alerts("held"))
	l.continueSeen()

	agents[2].breaks(brokeStorage)
	l.sweep()
	l.requireHeld(contract.ContentHeldLoadFailed)
	require.Equal(t, 3, l.alerts("held"))

	// Lỗi mới đua với lần bấm, 40 lượt: hoặc bị từ chối, hoặc được, mà lỗi mới vẫn chưa ai cho qua.
	for i := range 40 {
		l.exec(`UPDATE content_load SET state = 'loaded', failure = NULL, failed_at = NULL, acknowledged = false WHERE agent_id = $1`, agents[3].id)
		l.exec(`UPDATE content_release SET held_at = statement_timestamp(), held_reason = 'load_failed' WHERE stage = 'trial'`)
		seen := l.trial().GetUnreviewedFailures()
		trial, revision := l.trial().GetReleaseId(), l.rollout().GetRevision()
		done := make(chan error, 1)
		go func() {
			_, err := l.super.ExecContext(t.Context(), `UPDATE content_load SET state = 'failed', failure = 'engine', failed_at = statement_timestamp()
				WHERE agent_id = $1`, agents[3].id)
			done <- err
		}()
		_, err := l.content.ContinueContentTrial(t.Context(), &am.ContinueContentTrialRequest{
			Actor: commandActor("administrator"), ReleaseId: trial, Revision: revision, FailuresSeen: seen})
		require.NoError(t, <-done)
		if err != nil {
			requireCommandError(t, err, codes.FailedPrecondition, contract.RolloutChanged)
		}
		require.Equal(t, 1, l.count(`SELECT count(*) FROM content_load WHERE agent_id = $1 AND NOT acknowledged`, agents[3].id), "lượt %d", i)
	}
}

// Giờ đứng chờ không tính là giờ thử (ca 47, 81): bị giữ 5 giờ khi mới thử 1 giờ thì còn phải thử 3 giờ; mốc giữ nằm ở tương
// lai không làm giờ thử ngắn đi.
func TestContinueContentTrialResumesTheClock(t *testing.T) {
	l := startTrialLab(t)
	a := l.tried("2.0.0", 1)[0]
	a.breaks(brokeEngine)
	l.sweep()
	l.exec(`UPDATE content_release SET clock_from = statement_timestamp() - interval '6 hours', held_at = statement_timestamp() - interval '5 hours' WHERE stage = 'trial'`)
	l.continueSeen()
	require.WithinDuration(t, time.Now().Add(3*time.Hour), l.trial().GetReleaseDueAt().AsTime(), time.Minute)

	l.exec(`UPDATE content_release SET clock_from = statement_timestamp() - interval '1 hour', held_at = statement_timestamp() + interval '1 day',
		held_reason = 'load_failed' WHERE stage = 'trial'`)
	l.continueSeen()
	require.WithinDuration(t, time.Now().Add(3*time.Hour), l.trial().GetReleaseDueAt().AsTime(), time.Minute)
}

// Database vừa về bản cũ mà chưa chạy lệnh nào (ca 102): Cho đi tiếp cấp dấu cao hơn mọi dấu Máy đã thấy nên không bị giữ lại
// vì đúng chuyện đó, và phải thử lại đủ giờ từ đầu.
func TestContinueContentTrialAfterARestore(t *testing.T) {
	l := startTrialLab(t)
	a := l.tried("2.0.0", 1)[0]
	l.elapse(time.Hour)
	l.exec(`UPDATE agent_status_report SET content_seen = (SELECT last_mark + 1000000 FROM content_rollout)`)
	l.sweep()
	l.requireHeld(contract.ContentHeldRestored)
	l.continueSeen()
	l.requireNotHeld("dấu mới lớn hơn mọi dấu Máy đã thấy")
	require.Nil(t, l.trial().GetClockFrom(), "đồng hồ thử chạy lại từ đầu")
	require.WithinDuration(t, time.Now().Add(24*time.Hour), l.trial().GetHoldDueAt().AsTime(), time.Minute)
	a.say(runs("2.0.0", a.target().GetMark()))
	l.sweep()
	require.WithinDuration(t, time.Now().Add(4*time.Hour), l.trial().GetReleaseDueAt().AsTime(), time.Minute)
	require.Equal(t, []string{"2.0.0", "1.0.0", ""}, l.stages())
}

// Ba con số trên trang, kết luận và nút đếm như nhau, kể cả với Máy đã gỡ, cài lại hay rời nhóm (ca 100): bấm một lần với đúng
// ba số đó là được, và danh sách Máy lọc ra đúng các Máy đó.
func TestContinueContentTrialCountsTheSameMachinesAsThePage(t *testing.T) {
	l := startTrialLab(t)
	agents := l.tried("2.0.0", 5)
	agents[0].breaks(brokeEngine)
	l.exec(`UPDATE agent SET lifecycle = 'uninstalled' WHERE agent_id = $1`, agents[0].id)
	agents[1].say(agents[1].reports(11, 0))
	l.exec(`UPDATE agent SET lifecycle = 'unenrolled' WHERE agent_id = $1`, agents[1].id)
	agents[2].quiet(time.Hour)
	l.exec(`UPDATE agent SET group_id = $2 WHERE agent_id = $1`, agents[2].id, l.otherGroup)
	agents[3].breaks(brokeStorage)
	l.sweep()
	trial := l.trial()
	require.Equal(t, []uint32{2, 11, 2}, []uint32{trial.GetUnreviewedFailures(), trial.GetUnreviewedFiles(), trial.GetUnreviewedLost()})

	list := func(state string) []*am.ContentLoad {
		out, err := l.content.ListContentLoads(t.Context(), &am.ListContentLoadsRequest{
			Actor: commandActor("read_only"), ReleaseId: trial.GetReleaseId(), State: state})
		require.NoError(t, err)
		return out.GetItems()
	}
	// Hai Máy đã rời đi khi chưa chứng minh được gì: Máy cách ly 11 tệp chưa báo đều đủ 10 phút, Máy kia đã im cả giờ.
	lost := list(contract.ContentLoadLost)
	require.Len(t, lost, 2)
	var reasons []string
	for _, item := range lost {
		require.Equal(t, []any{true, contract.ContentLoadSilent}, []any{item.GetGone(), item.GetState()})
		require.NotNil(t, item.GetReportedAt())
		reasons = append(reasons, item.GetUnsureReason())
	}
	require.ElementsMatch(t, []string{contract.ContentUnsureSilent, contract.ContentUnsureReconnected}, reasons)
	require.Len(t, list(contract.ContentLoadSilent), int(trial.GetSilent()))
	quarantined := list(contract.ContentLoadQuarantined)
	require.Len(t, quarantined, 1)
	require.EqualValues(t, 11, quarantined[0].GetQuarantinedFiles())
	require.Len(t, list(contract.ContentLoadFailed), 2)
	require.Len(t, list(""), 5)

	l.continueSeen()
	require.Equal(t, []uint32{0, 0, 0}, []uint32{l.trial().GetUnreviewedFailures(), l.trial().GetUnreviewedFiles(), l.trial().GetUnreviewedLost()})
	require.Empty(t, list(contract.ContentLoadLost))
}

// Máy thử chết lặng rồi bị gỡ hay chuyển đi vẫn chặn bản ra, tới khi có người thấy con số đó và bấm Cho đi tiếp (ca 117); Máy đã
// cho qua mà lại báo đang chạy bản này thì được xét lại như Máy thường (ca 118).
func TestContentTrialLostMachinesNeedAPersonToLetThemGo(t *testing.T) {
	l := startTrialLab(t)
	agents := l.tried("2.0.0", 4)
	for _, a := range agents[:2] {
		a.quiet(time.Hour)
		l.exec(`UPDATE agent SET group_id = $2 WHERE agent_id = $1`, a.id, l.otherGroup)
	}
	l.pastDeadline()
	l.requireWaiting("2.0.0", 2)
	l.elapse(24 * time.Hour)
	l.sweep()
	l.requireHeld(contract.ContentHeldSilent)
	require.EqualValues(t, 2, l.trial().GetUnreviewedLost())
	requireCommandError(t, l.continueWith(0, 0, 1), codes.FailedPrecondition, contract.RolloutChanged)
	require.NoError(t, l.continueWith(0, 0, 2))

	// Hai Máy đã cho qua sống lại, chưa báo đều: lại chưa ổn, và hai trên bốn là quá 20%.
	for _, a := range agents[:2] {
		a.say(runs("2.0.0", a.target().GetMark())) // Đang ngoài nhóm thử: nội dung mang bản đang phát hành, Máy không tự lùi.
		l.exec(`UPDATE agent_status_report SET content_version = '2.0.0' WHERE agent_id = $1`, a.id)
	}
	l.sweep()
	require.Equal(t, []string{"2.0.0", "1.0.0", ""}, l.stages())
	require.EqualValues(t, 2, l.trial().GetSilent())
	l.elapse(11 * time.Minute)
	l.sweep()
	l.requireReleased("2.0.0")
}

// Cho đi tiếp không xoá số lần chết (ca 129): Máy đã chết một lần vì bản này vẫn chưa ổn tới khi chạy yên đủ 8 giờ, lúc đó Agent
// báo lại 0.
func TestContinueContentTrialKeepsCrashCounts(t *testing.T) {
	l := startTrialLab(t)
	agents := l.tried("2.0.0", 3)
	for _, a := range agents {
		a.say(a.reports(0, 1))
	}
	l.pastDeadline()
	l.requireWaiting("2.0.0", 3)
	l.elapse(24 * time.Hour)
	l.sweep()
	l.requireHeld(contract.ContentHeldSilent)
	l.continueSeen()
	l.elapse(time.Hour)
	l.sweep()
	require.Equal(t, []string{"2.0.0", "1.0.0", ""}, l.stages(), "Máy chưa chứng minh được gì")
	require.EqualValues(t, 3, l.trial().GetSilent())
	for _, a := range agents {
		a.say(a.reports(0, 0))
	}
	l.sweep()
	l.requireReleased("2.0.0")
}

// Máy đã được cho qua mà hỏng vì lý do khác, hoặc chạy được rồi mới hỏng, thì bản bị giữ lại lần nữa (ca 101, 122).
func TestContentTrialIsHeldAgainAfterNewTrouble(t *testing.T) {
	cases := []struct {
		name string
		// again là việc xảy ra sau khi người bấm đã cho qua lỗi "storage" của a.
		again func(a *contentAgent)
		held  bool
	}{
		{"cùng lỗi, chưa lần nào chạy được", func(a *contentAgent) { a.breaks(brokeStorage) }, false},
		{"lý do khác", func(a *contentAgent) { a.breaks(brokeCrash) }, true},
		{"chạy được rồi hỏng đúng lý do cũ", func(a *contentAgent) {
			a.retries(2)
			a.breaks(brokeStorage)
		}, true},
		{"chạy được rồi chết lặng ba lần", func(a *contentAgent) {
			a.retries(2)
			mark := a.target().GetMark()
			a.say(runs("1.0.0", mark))
			for i := range 3 {
				require.True(a.l.t, a.ask("2.0.0", mark, run(byte(3+i)), false))
			}
			require.False(a.l.t, a.ask("2.0.0", mark, run(9), false))
		}, true},
	}
	l := startTrialLab(t)
	for _, c := range cases {
		a := l.tried("2.0.0", 1)[0]
		a.breaks(brokeStorage)
		l.sweep()
		l.requireHeld(contract.ContentHeldLoadFailed)
		l.continueSeen()
		c.again(a)
		l.sweep()
		if c.held {
			l.requireHeld(contract.ContentHeldLoadFailed)
			require.Equal(t, 2, l.alerts("held"), c.name)
		} else {
			require.Empty(t, l.trial().GetHeldReason(), c.name)
		}
		l.resetTrial()
		l.exec(`UPDATE agent SET lifecycle = 'unenrolled'`)
	}
}

// Hai nút chỉ Administrator phạm vi toàn bộ bấm được, gắn với đúng lần phát hành đang xem và đúng trạng thái (ca 137), và mọi
// lần bấm hay bị từ chối đều vào kiểm toán.
func TestContentTrialDecisionsAreGuardedAndAudited(t *testing.T) {
	l := startTrialLab(t)
	agents := l.tried("2.0.0", 2)
	trial, released := l.trial().GetReleaseId(), l.rollout().GetReleased().GetReleaseId()
	press := func(actor *am.AdminActor, release string, revision int64) (error, error) {
		_, continued := l.content.ContinueContentTrial(t.Context(), &am.ContinueContentTrialRequest{Actor: actor, ReleaseId: release, Revision: revision})
		_, dropped := l.content.DropContentTrial(t.Context(), &am.DropContentTrialRequest{Actor: actor, ReleaseId: release, Revision: revision})
		return continued, dropped
	}
	revision := l.rollout().GetRevision()
	for _, actor := range []*am.AdminActor{commandActor("soc_analyst"), commandActor("read_only"), commandActor("administrator", l.trialGroup)} {
		continued, dropped := press(actor, trial, revision)
		requireCommandError(t, continued, codes.PermissionDenied, iam.Forbidden)
		requireCommandError(t, dropped, codes.PermissionDenied, iam.Forbidden)
		audits := l.contentAudits(actor)
		require.Len(t, audits, 2)
		require.Equal(t, []string{contract.ContentContinueAction, "failure", contract.ContentDropAction, "failure"},
			[]string{audits[0].Action, audits[0].Outcome, audits[1].Action, audits[1].Outcome})
	}
	_, err := l.loads.DropContentTrial(t.Context(), &am.DropContentTrialRequest{Actor: commandActor("administrator"), ReleaseId: trial, Revision: revision})
	require.Equal(t, codes.PermissionDenied, status.Code(err), "Agent Gateway không bấm nút")

	admin := commandActor("administrator")
	continued, dropped := press(admin, trial, revision-1)
	requireCommandError(t, continued, codes.FailedPrecondition, contract.RolloutChanged)
	requireCommandError(t, dropped, codes.FailedPrecondition, contract.RolloutChanged)
	for _, release := range []string{released, uuid.NewString()} {
		continued, dropped = press(admin, release, revision)
		requireCommandError(t, continued, codes.FailedPrecondition, contract.ReleaseEnded)
		requireCommandError(t, dropped, codes.FailedPrecondition, contract.ReleaseEnded)
	}
	_, err = l.content.DropContentTrial(t.Context(), &am.DropContentTrialRequest{
		Actor: admin, ReleaseId: trial, Revision: revision, Reason: string(make([]byte, 501))})
	require.Equal(t, codes.InvalidArgument, status.Code(err))

	// Bản không bị giữ, kể cả đang tạm dừng: Cho đi tiếp không đổi dòng nào.
	agents[0].breaks(brokeEngine)
	for _, pause := range []bool{false, true} {
		if pause {
			l.pause("trial")
		}
		requireCommandError(t, l.continueWith(1, 0, 0), codes.FailedPrecondition, contract.ReleaseEnded)
		require.Zero(t, l.count(`SELECT count(*) FROM content_load WHERE acknowledged`), "cả phần ghi nhận cũng lùi")
	}
	require.Equal(t, 1, l.count(`SELECT count(*) FROM content_release WHERE stage = 'trial' AND paused_at IS NOT NULL`))

	// Không ghi được kiểm toán thì không làm gì.
	restore := l.blockAudit()
	err = l.dropTrial(admin, "")
	restore()
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.Equal(t, []string{"2.0.0", "1.0.0", ""}, l.stages())

	l.hold()
	presser := commandActor("administrator")
	_, err = l.content.ContinueContentTrial(t.Context(), &am.ContinueContentTrialRequest{
		Actor: presser, ReleaseId: trial, Revision: l.rollout().GetRevision(), FailuresSeen: 1})
	require.NoError(t, err)
	audits := l.contentAudits(presser)
	require.Len(t, audits, 1)
	require.Equal(t, []string{contract.ContentContinueAction, trial, "success"}, []string{audits[0].Action, audits[0].ObjectID, audits[0].Outcome})
	require.JSONEq(t, `{"release_id":"`+trial+`","version":"2.0.0","failures":1,"files":0,"lost":0}`, audits[0].Details)
}

// Bỏ bản này (ca 58, 88, 90): bản kết thúc và bị đánh dấu lỗi kèm lời để lại, mọi Máy nhận lệnh rút, Máy thử về bản đang phát
// hành, và phát hành lại phải xác nhận.
func TestDropContentTrial(t *testing.T) {
	l := startTrialLab(t)
	agents := l.tried("2.0.0", 2)
	agents[0].breaks(brokeEngine)
	// Máy vừa được phép nạp đúng lúc bấm Bỏ (ca 57): chưa báo gì, mà vẫn phải rời bản đó.
	late := l.contentAgents(l.trialGroup, 1)[0]
	permitted := late.target().GetMark()
	require.True(t, late.ask("2.0.0", permitted, run(1), false))
	l.sweep()
	actor := commandActor("administrator")
	release := l.trial().GetReleaseId()
	require.NoError(t, l.dropTrial(actor, "  Bắt nhầm phần mềm kế toán "))
	require.Equal(t, []string{"", "1.0.0", ""}, l.stages())
	history, err := l.content.ListContentReleases(t.Context(), &am.ListContentReleasesRequest{Actor: commandActor("read_only")})
	require.NoError(t, err)
	got := history.GetItems()[0]
	require.Equal(t, []any{release, "dropped", true, "Bắt nhầm phần mềm kế toán", ""},
		[]any{got.GetReleaseId(), got.GetEndedReason(), got.GetBad(), got.GetEndedNote(), got.GetHeldReason()})
	require.Equal(t, 1, l.count(`SELECT count(*) FROM content_release WHERE release_id = $1 AND withdraw_above = '1.0.0' AND withdraw_mark > mark`, release))
	for _, a := range append(agents, l.contentAgents(l.otherGroup, 1)...) { // Cả Máy ngoài nhóm: nó có thể từng ở trong đó.
		target := a.target()
		require.Equal(t, "1.0.0", target.GetVersion())
		require.Len(t, target.GetWithdrawals(), 1)
		require.Equal(t, "1.0.0", target.GetWithdrawals()[0].GetAboveVersion())
		require.Greater(t, target.GetWithdrawals()[0].GetMark(), target.GetMark())
	}
	require.Equal(t, contract.ContentWithdrawn, agents[1].shown().GetState(), "tới khi Máy báo đã rời")
	late.say(runs("2.0.0", permitted)) // Nạp xong sau lúc bỏ.
	require.Equal(t, contract.ContentWithdrawn, late.shown().GetState())
	require.Greater(t, late.target().GetWithdrawals()[0].GetMark(), permitted)
	audits := l.contentAudits(actor)
	require.Equal(t, contract.ContentDropAction, audits[len(audits)-1].Action)
	require.Contains(t, audits[len(audits)-1].Details, "Bắt nhầm")
	requireCommandError(t, l.tryStart("2.0.0", false), codes.FailedPrecondition, contract.ReleaseMarkedBad)

	// Chưa phát hành bản nào (ca 88): lệnh rút mọi bản, kể cả với bản đang tạm dừng.
	empty := startContentLab(t, false)
	empty.stock("4.0.0")
	empty.chooseTrial(empty.group("CNTT", ""))
	require.NoError(t, empty.tryStart("4.0.0", false))
	empty.pause("trial")
	_, err = empty.content.DropContentTrial(t.Context(), &am.DropContentTrialRequest{
		Actor: actor, ReleaseId: empty.rollout().GetTrial().GetReleaseId(), Revision: empty.rollout().GetRevision()})
	require.NoError(t, err)
	require.Equal(t, 1, empty.count(`SELECT count(*) FROM content_release WHERE withdraw_above IS NULL AND withdraw_mark IS NOT NULL AND ended_note IS NULL`))
}

// Máy thử đang chạy bản bị bỏ phải rời nó, kể cả Máy đang tắt lúc bấm (ca 57, 114), với Agent giả lập thật.
func TestAgentLeavesADroppedTrial(t *testing.T) {
	m := startContentMachine(t, true)
	v1, v2 := packagecontract.Version{1, 0, 0}, packagecontract.Version{2, 0, 0}
	m.publish(v1, "ok", "mẫu 1")
	m.releaseAll("1.0.0")
	stop := m.run()
	m.requireShown(contract.ContentCurrent, "1.0.0")
	var group string
	require.NoError(t, m.super.QueryRowContext(t.Context(), `SELECT group_id FROM agent_group WHERE name = 'Kế toán'`).Scan(&group))
	m.chooseTrial(group)
	m.publish(v2, "ok", "mẫu 2")
	stop()
	require.NoError(t, m.tryStart("2.0.0", false))
	stop = m.run() // Mở phiên nhận nội dung ngay, không chờ nhịp đối chiếu của Gateway.
	m.requireShown(contract.ContentAhead, "2.0.0")
	stop() // Máy tắt lúc người bấm Bỏ.
	_, err := m.contentLab.content.DropContentTrial(t.Context(), &am.DropContentTrialRequest{
		Actor: commandActor("administrator"), ReleaseId: m.rollout().GetTrial().GetReleaseId(), Revision: m.rollout().GetRevision()})
	require.NoError(t, err)
	m.requireShown(contract.ContentWithdrawn, "2.0.0")
	stop = m.run()
	m.requireShown(contract.ContentCurrent, "1.0.0")
	stop()
}

// Tệp cách ly đếm từ sự kiện (ca 45, 85): chỉ tệp vừa bị cách ly, của Máy thuộc bản đang thử, nhận sau lần cho phép đầu tiên;
// bản kê cũ không tính; sự kiện và số Agent tự đếm không cộng trùng.
func TestContentTrialCountsQuarantineEvents(t *testing.T) {
	l := startTrialLab(t)
	createTopic(t, l.broker, rawcontract.ScanTopic)
	runScanConsumer(t, l.runtime, l.broker, prometheus.NewRegistry(), slog.New(slog.DiscardHandler))
	scan := func(a *contentAgent, at time.Time, first int64, version uint32, items ...*scanv1.ScanItemV1) {
		t.Helper()
		require.NoError(t, l.kafka.ProduceSync(t.Context(), scanBatchRecord(t, a.id, at, first, version, items...)).FirstErr())
	}
	events := func(from, to int) []*scanv1.ScanItemV1 {
		var out []*scanv1.ScanItemV1
		for i := from; i < to; i++ {
			out = append(out, fileEvent(time.Now(), "tep-"+strconv.Itoa(i), isolate))
		}
		return out
	}
	// applied chờ consumer áp xong tới khi Máy a có n dòng tệp cách ly.
	applied := func(a *contentAgent, n int) {
		t.Helper()
		require.Eventually(t, func() bool {
			return l.count(`SELECT count(*) FROM agent_quarantine_item WHERE agent_id = $1`, a.id) == n
		}, time.Minute, 20*time.Millisecond, "%s", l.errors)
	}
	require.NoError(t, l.tryStart("2.0.0", false))
	agents := l.contentAgents(l.trialGroup, 2)
	outsider := l.contentAgents(l.otherGroup, 1)[0]
	scan(agents[0], time.Now().Add(-time.Hour), 1, 1, events(100, 111)...) // Trước lần cho phép đầu tiên: bản cũ bắt.
	applied(agents[0], 11)
	for _, a := range agents {
		a.runTrial()
	}
	scan(outsider, time.Now(), 1, 1, events(0, 11)...)
	applied(outsider, 11)
	var listedItems []*scanv1.QuarantineItemV1
	for i := 200; i < 400; i++ {
		listedItems = append(listedItems, listed(time.Now(), "tep-"+strconv.Itoa(i)))
	}
	scan(agents[1], time.Now(), 1, 2, inventoryItem(time.Now(), splitInventory(listedItems, len(listedItems))[0]))
	applied(agents[1], 200)
	l.requireNotHeld("tệp cũ, tệp của Máy ngoài nhóm và bản kê không tính")
	require.Zero(t, l.trial().GetQuarantinedFiles())

	scan(agents[0], time.Now(), 20, 1, events(0, 10)...)
	applied(agents[0], 21)
	scan(agents[0], time.Now(), 40, 1, events(0, 10)...) // Cùng tệp báo hai lần.
	agents[0].say(agents[0].reports(10, 0))              // Số Agent tự đếm của đúng mười tệp đó.
	l.requireNotHeld("10 tệp")
	require.EqualValues(t, 10, l.trial().GetUnreviewedFiles())
	scan(agents[0], time.Now(), 60, 1, events(10, 11)...)
	applied(agents[0], 22)
	require.Eventually(t, func() bool { return l.trial().GetUnreviewedFiles() == 11 }, time.Minute, 20*time.Millisecond)
	l.sweep()
	l.requireHeld(contract.ContentHeldQuarantine)

	l.continueSeen()
	agents[0].say(agents[0].reports(11, 0)) // Số tự đếm tới muộn của các tệp đã cho qua.
	l.requireNotHeld("đúng các tệp đã xem")
	require.Zero(t, l.trial().GetUnreviewedFiles())
	// Một Máy cách ly hàng nghìn tệp: số dòng ghi cho bản dừng ở trần, cộng tối đa một lô.
	for batch := range 6 {
		scan(agents[1], time.Now(), int64(1000+batch*256), 1, events(1000+batch*256, 1000+(batch+1)*256)...)
	}
	applied(agents[1], 200+6*256)
	require.Less(t, l.count(`SELECT count(*) FROM content_trial_file WHERE NOT acknowledged`), 1000+256)
	require.EqualValues(t, contract.MaxTrialQuarantineFiles, l.trial().GetQuarantinedFiles())
	l.sweep()
	l.requireHeld(contract.ContentHeldQuarantine)
}

// Lời nhắc 7 ngày (ca 69): chỉ tính sau lần nhập đầu tiên, một lần mỗi 7 ngày, chỉ bản cao hơn mới tính là mới.
func TestContentImportReminder(t *testing.T) {
	l := &trialLab{contentLab: startContentLab(t, false)}
	l.sweeper = l.newSweeper()
	// age giả d thời gian đã trôi kể từ lần nhập và lần nhắc.
	age := func(d time.Duration) {
		l.exec(`UPDATE content_rollout SET newest_imported_at = newest_imported_at - make_interval(secs => $1),
			reminded_at = reminded_at - make_interval(secs => $1)`, d.Seconds())
		l.sweep()
	}
	day := 24 * time.Hour
	l.sweep()
	require.Empty(t, l.rollout().GetNewestVersion())
	require.Nil(t, l.rollout().GetNewestImportedAt())
	require.Zero(t, l.alerts("stale"), "chưa nhập lần nào thì không nhắc")

	l.stock("2.0.0")
	l.sweep()
	require.Equal(t, "2.0.0", l.rollout().GetNewestVersion())
	require.False(t, l.rollout().GetImportOverdue())
	age(7*day - time.Hour)
	require.Zero(t, l.alerts("stale"))
	age(2 * time.Hour)
	require.Equal(t, 1, l.alerts("stale"))
	require.True(t, l.rollout().GetImportOverdue())
	l.sweep()
	age(time.Hour)
	age(20 * time.Hour)
	require.Equal(t, 1, l.alerts("stale"), "không nhắc lại mỗi giờ hay mỗi ngày")
	age(6 * day)
	require.Equal(t, 1, l.alerts("stale"), "chưa đủ 7 ngày từ lần nhắc")
	age(day)
	require.Equal(t, 2, l.alerts("stale"))

	l.stock("1.0.0") // Thấp hơn: không tính là mới.
	l.sweep()
	require.True(t, l.rollout().GetImportOverdue())
	l.releaseAll("2.0.0")
	l.exec(`DELETE FROM package_catalog WHERE version = '2.0.0'`) // Gói rời kho không làm mất mốc.
	l.sweep()
	require.Equal(t, "2.0.0", l.rollout().GetNewestVersion())

	// Nhập nhầm rồi gỡ: phiên bản thấp xuống, mốc không lùi.
	l.stock("9999.1.1")
	l.sweep()
	imported := l.rollout().GetNewestImportedAt().AsTime()
	require.False(t, l.rollout().GetImportOverdue())
	l.exec(`DELETE FROM package_catalog WHERE version = '9999.1.1'`)
	l.sweep()
	require.Equal(t, "2.0.0", l.rollout().GetNewestVersion())
	require.Equal(t, imported, l.rollout().GetNewestImportedAt().AsTime())

	// Bản cao nhất bị đánh dấu lỗi thì không còn được tính.
	l.stock("3.0.0")
	l.releaseAll("3.0.0")
	l.withdraw("2.0.0")
	l.sweep()
	require.Equal(t, "2.0.0", l.rollout().GetNewestVersion())

	// Lần nhắc ghi lúc đồng hồ chạy nhanh không chặn các lần sau.
	l.exec(`UPDATE content_rollout SET reminded_at = statement_timestamp() + interval '30 days', newest_imported_at = statement_timestamp() - interval '8 days'`)
	before := l.alerts("stale")
	l.sweep()
	require.Equal(t, before+1, l.alerts("stale"))
}

// Dọn sau 30 ngày (ca 74): dòng theo Máy, theo tệp và cảnh báo đã gửi mất; lần phát hành còn; bản đang phát hành, lần vừa kết
// thúc và cảnh báo chưa gửi không bị đụng.
func TestContentPurge(t *testing.T) {
	l := startTrialLab(t)
	l.tried("2.0.0", 2)
	l.exec(`INSERT INTO content_trial_file SELECT release_id, agent_id, 'q1', now() FROM content_load`)
	l.exec(`INSERT INTO content_alert (kind, version, occurred_at, published_at) VALUES ('held', '2.0.0', now(), now() - interval '31 days'),
		('held', '2.0.0', now(), now() - interval '29 days'), ('stale', '2.0.0', now() - interval '90 days', NULL)`)
	require.NoError(t, l.dropTrial(commandActor("administrator"), ""))
	rows := func() []int {
		return []int{l.count(`SELECT count(*) FROM content_load`), l.count(`SELECT count(*) FROM content_trial_file`),
			l.count(`SELECT count(*) FROM content_alert`), l.count(`SELECT count(*) FROM content_release`)}
	}
	l.exec(`UPDATE content_release SET ended_at = now() - interval '29 days' WHERE stage = 'ended'`)
	require.NoError(t, l.sweeper.Purge(t.Context()))
	require.Equal(t, []int{2, 2, 2, 2}, rows())
	l.exec(`UPDATE content_release SET ended_at = now() - interval '31 days' WHERE stage = 'ended'`)
	require.NoError(t, l.sweeper.Purge(t.Context()))
	require.Equal(t, []int{0, 0, 2, 2}, rows())
}
