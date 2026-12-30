package integration

// Nhóm thử, đồng hồ thử và lượt quét đưa bản đang thử ra mọi Máy (06.20 mục 26.4, 27.1 và 27.4; phiếu Phase 6 số 17). Máy trong
// các bài này mở phiên, xin nạp và gửi Status qua consumer thật. Thời gian trôi được giả bằng cách lùi các mốc đã ghi.

import (
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// trialLab là phòng thử có sẵn: 1.0.0 đang phát hành, nhóm thử đã chọn có một nhóm con, và một nhóm ngoài.
type trialLab struct {
	*contentLab
	trialGroup, subGroup, otherGroup string
	sweeper                          *agentmanagement.ContentSweeper
	processSkew                      time.Duration // Cộng vào đồng hồ tiến trình của lượt quét, để giả đồng hồ PostgreSQL nhảy.
}

// startTrialLab dựng trialLab. Kho có 1.0.0 (đã ra mọi Máy), 2.0.0 và 3.0.0.
func startTrialLab(t *testing.T) *trialLab {
	t.Helper()
	l := &trialLab{contentLab: startContentLab(t, true)}
	l.stock("1.0.0", "2.0.0", "3.0.0")
	l.releaseAll("1.0.0")
	l.trialGroup = l.group("CNTT", "")
	l.subGroup = l.group("Phòng máy chủ", l.trialGroup)
	l.otherGroup = l.group("Kế toán", "")
	l.chooseTrial(l.trialGroup)
	l.sweeper = l.newSweeper()
	require.NoError(t, l.sweeper.MarkClock(t.Context()))
	return l
}

// newSweeper dựng một lượt quét như một tiến trình Agent Management vừa khởi động.
func (l *trialLab) newSweeper() *agentmanagement.ContentSweeper {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return agentmanagement.NewContentSweeper(l.runtime, func() time.Time { return time.Now().Add(l.processSkew) }, log, l.metrics,
		audit.New(mtls.AgentManagement, log, prometheus.NewRegistry()), nil, contentJitter)
}

// sweep chạy một lượt quét.
func (l *trialLab) sweep() {
	l.t.Helper()
	require.NoError(l.t, l.sweeper.Sweep(l.t.Context()))
}

// elapse giả d thời gian đã trôi trong khi các Máy vẫn báo đều: lùi mọi mốc bắt đầu, giữ nguyên giờ của Status gần nhất.
func (l *trialLab) elapse(d time.Duration) {
	l.t.Helper()
	secs := d.Seconds()
	l.exec(`UPDATE content_release SET waiting_since = waiting_since - make_interval(secs => $1), clock_from = clock_from - make_interval(secs => $1) WHERE stage = 'trial'`, secs)
	l.exec(`UPDATE content_load SET first_asked_at = first_asked_at - make_interval(secs => $1), asked_at = asked_at - make_interval(secs => $1),
	        loaded_at = loaded_at - make_interval(secs => $1), failed_at = failed_at - make_interval(secs => $1)`, secs)
	l.exec(`UPDATE agent_status_report SET content_steady_from = content_steady_from - make_interval(secs => $1)`, secs)
	l.exec(`UPDATE content_rollout SET resumed_at = resumed_at - make_interval(secs => $1)`, secs)
}

// quiet giả việc Máy không gửi gì trong d vừa qua.
func (a *contentAgent) quiet(d time.Duration) {
	a.l.t.Helper()
	a.l.exec(`UPDATE agent_status_report SET content_at = content_at - make_interval(secs => $2) WHERE agent_id = $1`, a.id, d.Seconds())
}

// runTrial xin nạp bản đang được giao rồi báo đang chạy nó.
func (a *contentAgent) runTrial() {
	t := a.l.t
	t.Helper()
	target := a.target()
	require.True(t, a.ask(target.GetVersion(), target.GetMark(), run(1), false))
	a.say(runs(target.GetVersion(), target.GetMark()))
}

// tried bấm Phát hành version rồi tạo n Máy thử đã nạp và đang chạy nó.
func (l *trialLab) tried(version string, n int) []*contentAgent {
	l.t.Helper()
	require.NoError(l.t, l.tryStart(version, false))
	agents := l.contentAgents(l.trialGroup, n)
	for _, a := range agents {
		a.runTrial()
	}
	l.sweep()
	require.NotNil(l.t, l.rollout().GetTrial().GetClockFrom())
	return agents
}

// pastDeadline cho đủ 4 giờ thử trôi qua rồi quét.
func (l *trialLab) pastDeadline() {
	l.t.Helper()
	l.elapse(4*time.Hour + time.Minute)
	l.sweep()
}

// requireWaiting kiểm bản version vẫn đang thử dù đã đủ giờ, và trang nói đang chờ unsure Máy.
func (l *trialLab) requireWaiting(version string, unsure uint32) {
	l.t.Helper()
	require.Equal(l.t, []string{version, "1.0.0", ""}, l.stages())
	trial := l.rollout().GetTrial()
	require.Equal(l.t, contract.ContentWaitingMachines, trial.GetWaitingFor())
	require.Equal(l.t, unsure, trial.GetSilent())
}

// requireReleased kiểm bản version đã ra mọi Máy.
func (l *trialLab) requireReleased(version string) {
	l.t.Helper()
	require.Equal(l.t, []string{"", version, "1.0.0"}, l.stages())
	l.requireSoundContent()
}

// autoReleases đếm bản ghi kiểm toán của việc tự ra.
func (l *trialLab) autoReleases() int {
	l.t.Helper()
	return l.count(`SELECT count(*) FROM audit_events WHERE action = $1 AND actor_type = 'system'`, contract.ContentAutoRelease)
}

// unlabeled đọc một số đo không có nhãn.
func (l *trialLab) unlabeled(name string) float64 {
	l.t.Helper()
	families, err := l.registry.Gather()
	require.NoError(l.t, err)
	for _, family := range families {
		if family.GetName() == name {
			metric := family.GetMetric()[0]
			return metric.GetCounter().GetValue() + metric.GetGauge().GetValue() // Mỗi chuỗi chỉ có một trong hai.
		}
	}
	require.Fail(l.t, "không có số đo", name)
	return 0
}

// Nhóm thử gồm cả nhóm con; Máy ngoài nhóm không nhận bản đang thử. Đủ giờ và đủ Máy khoẻ thì bản tự ra mọi Máy, một lần,
// kèm kiểm toán. Đổi nhóm thử lúc đang thử không đụng tới bản đang thử.
func TestContentTrialReleasesOnItsOwn(t *testing.T) {
	l := startTrialLab(t)
	require.NoError(t, l.tryStart("2.0.0", false))
	inGroup, inSub, outside := l.contentAgents(l.trialGroup, 1)[0], l.contentAgents(l.subGroup, 1)[0], l.contentAgents(l.otherGroup, 1)[0]
	require.Equal(t, "2.0.0", inGroup.target().GetVersion())
	require.Equal(t, "2.0.0", inSub.target().GetVersion())
	require.Equal(t, "1.0.0", outside.target().GetVersion())
	require.False(t, outside.ask("2.0.0", inGroup.target().GetMark(), run(1), false))

	l.sweep()
	require.Nil(t, l.rollout().GetTrial().GetClockFrom(), "chưa Máy nào nạp thì đồng hồ thử chưa chạy")
	inGroup.runTrial()
	inSub.runTrial()
	l.sweep()
	trial := l.rollout().GetTrial()
	require.NotNil(t, trial.GetClockFrom())
	require.Equal(t, trial.GetClockFrom().AsTime().Add(4*time.Hour), trial.GetReleaseDueAt().AsTime())
	require.Empty(t, trial.GetWaitingFor())

	l.chooseTrial(l.otherGroup) // Chỉ cho lần kế tiếp.
	require.Equal(t, l.trialGroup, l.rollout().GetTrial().GetTrialGroup().GetGroupId())
	require.Equal(t, "2.0.0", inSub.target().GetVersion())

	l.elapse(3 * time.Hour)
	l.sweep()
	require.Equal(t, []string{"2.0.0", "1.0.0", ""}, l.stages(), "chưa hết giờ thử")

	before := l.rollout().GetRevision()
	l.elapse(time.Hour + time.Minute)
	l.sweep()
	l.sweep()
	l.requireReleased("2.0.0")
	require.Greater(t, l.rollout().GetRevision(), before)
	require.Equal(t, "2.0.0", outside.target().GetVersion())
	require.Equal(t, uint32(contentJitter/time.Second), outside.target().GetJitterSeconds())
	require.Equal(t, 1, l.autoReleases())
	var details string
	require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT details::text FROM audit_events WHERE action = $1`, contract.ContentAutoRelease).Scan(&details))
	require.Contains(t, details, `"loaded": 2`)
	require.Contains(t, details, `"replaced": "1.0.0"`)
	l.requireNoErrors()
}

// Phát hành ngay chính bản đang thử (ca 99): mọi Máy nạp được, và lịch sử ghi người bấm lần này cùng lý do, không phải người đã
// đưa bản vào nhóm thử. Lý do cũng nằm trong kiểm toán.
func TestContentTrialReleasedNowByAnotherPerson(t *testing.T) {
	l := startTrialLab(t)
	require.NoError(t, l.tryStart("2.0.0", false)) // Do "lan" bấm.
	tester, outside := l.contentAgents(l.trialGroup, 1)[0], l.contentAgents(l.otherGroup, 1)[0]
	actor := commandActor("administrator")
	actor.Username = "minh"
	_, err := l.content.ReleaseContentNow(t.Context(), &am.ReleaseContentNowRequest{
		Actor: actor, Version: "2.0.0", Revision: l.rollout().GetRevision(), Reason: releaseReason})
	require.NoError(t, err)
	l.requireReleased("2.0.0")
	for _, a := range []*contentAgent{tester, outside} {
		require.True(t, a.askTarget(run(1)))
	}
	history, err := l.content.ListContentReleases(t.Context(), &am.ListContentReleasesRequest{Actor: commandActor("read_only")})
	require.NoError(t, err)
	got := history.GetItems()[0]
	require.Equal(t, []string{"2.0.0", contract.ContentOriginReleaseNow, "minh", releaseReason},
		[]string{got.GetVersion(), got.GetOrigin(), got.GetStartedByName(), got.GetReason()})
	audits := l.contentAudits(actor)
	require.Len(t, audits, 1)
	require.Contains(t, audits[0].Details, releaseReason)
}

// Phát hành bản khác khi đang thử thì bản mới thay chỗ và tính giờ lại. Giờ thử chỉ tính từ tin của lần bấm này.
func TestContentTrialClockRestartsAndIgnoresOldNews(t *testing.T) {
	l := startTrialLab(t)
	machine := l.tried("2.0.0", 1)[0]
	require.NoError(t, l.tryStart("3.0.0", false))
	trial := l.rollout().GetTrial()
	require.Equal(t, "3.0.0", trial.GetVersion())
	require.Nil(t, trial.GetClockFrom())
	require.Equal(t, 1, l.count(`SELECT count(*) FROM content_release WHERE version = '2.0.0' AND stage = 'ended' AND ended_reason = 'superseded'`))
	machine.runTrial()

	// Ba loại tin không làm đồng hồ chạy: nhận trước lần bấm, mang dấu trước lần bấm, và lúc bản đang bị giữ hay tạm dừng.
	machine.quiet(time.Minute)
	l.exec(`UPDATE content_release SET waiting_since = (SELECT content_at + interval '1 second' FROM agent_status_report) WHERE stage = 'trial'`)
	l.sweep()
	require.Nil(t, l.rollout().GetTrial().GetClockFrom(), "tin nhận trước lần bấm")
	l.exec(`UPDATE content_release SET waiting_since = waiting_since - interval '1 hour' WHERE stage = 'trial'`)
	l.exec(`UPDATE agent_status_report SET content_mark = content_mark - 1000000`)
	l.sweep()
	require.Nil(t, l.rollout().GetTrial().GetClockFrom(), "tin mang dấu của lần trước")
	machine.say(runs("3.0.0", machine.target().GetMark()))
	for _, press := range []func(){l.hold, func() { l.pause("trial") }} {
		press()
		l.sweep()
		require.Nil(t, l.rollout().GetTrial().GetClockFrom())
		l.elapse(100 * time.Hour)
		l.sweep()
		require.Equal(t, []string{"3.0.0", "1.0.0", ""}, l.stages(), "đang đứng thì không tự ra")
		l.exec(`UPDATE content_release SET held_at = NULL, held_reason = NULL, paused_at = NULL, paused_reason = NULL WHERE stage = 'trial'`)
		l.exec(`UPDATE content_release SET waiting_since = statement_timestamp() - interval '1 hour' WHERE stage = 'trial'`)
	}
	l.sweep()
	trial = l.rollout().GetTrial()
	require.NotNil(t, trial.GetClockFrom())
	require.False(t, trial.GetClockFrom().AsTime().Before(time.Now().Add(-time.Hour-time.Minute)), "không tính quãng trước mốc chờ")
}

// Ngưỡng Q39: ít nhất một Máy thử khoẻ, và số Máy chưa ổn dưới 2 hoặc không quá 20% (ca 130: thiếu thì đứng chờ, đủ thì ra).
func TestContentTrialThreshold(t *testing.T) {
	cases := []struct {
		name            string
		machines, quiet int
		releases        bool
	}{
		{"một Máy khoẻ", 1, 0, true},
		{"một Máy duy nhất chưa ổn", 1, 1, false},
		{"một trong hai chưa ổn", 2, 1, true},
		{"cả hai chưa ổn", 2, 2, false},
		{"hai trong mười là 20%", 10, 2, true},
		{"ba trong mười là 30%", 10, 3, false},
		{"hai trong chín là 22%", 9, 2, false},
	}
	l := startTrialLab(t)
	agents := l.tried("2.0.0", 10)
	release := l.rollout().GetTrial().GetReleaseId()
	l.exec(`CREATE TABLE saved_load AS SELECT * FROM content_load`)
	for _, c := range cases {
		l.exec(`DELETE FROM content_load`)
		ids := make([]string, c.machines)
		for i := range ids {
			ids[i] = agents[i].id
		}
		l.exec(`INSERT INTO content_load SELECT * FROM saved_load WHERE agent_id = ANY($1::uuid[]) AND release_id = $2`, ids, release)
		l.exec(`UPDATE agent_status_report SET content_at = statement_timestamp(), content_steady_from = statement_timestamp() - interval '1 hour'`)
		for _, a := range agents[:c.quiet] {
			a.quiet(6 * time.Minute)
		}
		l.exec(`UPDATE content_release SET clock_from = statement_timestamp() - interval '5 hours' WHERE stage = 'trial'`)
		l.exec(`UPDATE content_load SET asked_at = asked_at - interval '1 hour', loaded_at = loaded_at - interval '1 hour'`)
		trial := l.rollout().GetTrial()
		if !c.releases {
			l.sweep()
			require.Equal(t, []string{"2.0.0", "1.0.0", ""}, l.stages(), c.name)
			require.Equal(t, contract.ContentWaitingMachines, l.rollout().GetTrial().GetWaitingFor(), c.name)
			require.Equal(t, uint32(c.quiet), l.rollout().GetTrial().GetSilent(), c.name)
			continue
		}
		require.Empty(t, trial.GetWaitingFor(), c.name)
		require.Equal(t, uint32(c.quiet), trial.GetSilent(), c.name)
		l.sweep()
		require.Equal(t, []string{"", "2.0.0", "1.0.0"}, l.stages(), c.name)
		l.exec(`UPDATE content_release SET stage = 'trial', released_at = NULL, effective_from = NULL WHERE version = '2.0.0'`)
		l.exec(`UPDATE content_release SET stage = 'released' WHERE version = '1.0.0'`)
	}
}

// Năm điều làm một Máy "chưa ổn", và vài Máy như thế đủ giữ bản lại; hết điều đó thì bản tự ra. Đã đủ giờ thử ở mọi ca.
func TestContentTrialWaitsForUnsureMachines(t *testing.T) {
	cases := []struct {
		name string
		// break_ làm một Máy chưa ổn, mend trả nó về bình thường.
		break_, mend func(*trialLab, *contentAgent)
	}{
		{"chết 23 phút trước khi hết giờ (ca 131)",
			func(_ *trialLab, a *contentAgent) { a.quiet(23 * time.Minute) }, nil},
		{"vừa nối lại, chưa báo đều 10 phút",
			func(l *trialLab, a *contentAgent) {
				l.exec(`UPDATE agent_status_report SET content_steady_from = content_at - interval '9 minutes' WHERE agent_id = $1`, a.id)
			}, nil},
		{"vừa được phép nạp",
			func(l *trialLab, a *contentAgent) {
				l.exec(`UPDATE content_load SET asked_at = statement_timestamp() - interval '29 minutes' WHERE agent_id = $1`, a.id)
			}, nil},
		{"được phép mà chạy bản khác",
			func(_ *trialLab, a *contentAgent) { a.say(runs("1.0.0", a.target().GetMark())) }, nil},
		{"chết đột ngột rồi bật lại (ca 129, 130)",
			func(_ *trialLab, a *contentAgent) {
				report := runs("2.0.0", a.target().GetMark())
				report.Crashes = 1
				a.say(report)
			},
			func(_ *trialLab, a *contentAgent) { a.say(runs("2.0.0", a.target().GetMark())) }},
	}
	l := startTrialLab(t)
	for _, c := range cases {
		agents := l.tried("2.0.0", 3)
		l.elapse(4*time.Hour + time.Minute)
		c.break_(l, agents[0])
		c.break_(l, agents[1])
		l.sweep()
		l.requireWaiting("2.0.0", 2)
		mend := c.mend
		if mend == nil { // Máy báo đều trở lại và các mốc "vừa" đã cũ.
			mend = func(l *trialLab, a *contentAgent) {
				a.say(runs("2.0.0", a.target().GetMark()))
				l.exec(`UPDATE agent_status_report SET content_steady_from = content_at - interval '1 hour' WHERE agent_id = $1`, a.id)
				l.exec(`UPDATE content_load SET asked_at = asked_at - interval '1 hour', loaded_at = loaded_at - interval '1 hour' WHERE agent_id = $1`, a.id)
			}
		}
		mend(l, agents[0])
		mend(l, agents[1])
		l.sweep()
		l.requireReleased("2.0.0")
		// Dọn cho ca sau: bản 2.0.0 lùi khỏi vị trí đang phát hành, và các Máy của ca này bị bỏ.
		l.exec(`DELETE FROM content_load`)
		l.exec(`DELETE FROM content_release WHERE version = '2.0.0'`)
		l.exec(`UPDATE content_release SET stage = 'released' WHERE version = '1.0.0'`)
	}
}

// Lúc mọi thứ chạy lại, tin tốt cũ của một Máy tới trước tin báo lỗi (ca 139): bản không ra ở bước nào cả.
func TestContentTrialOldGoodNewsBeforeFailure(t *testing.T) {
	l := startTrialLab(t)
	agents := l.tried("2.0.0", 3)
	l.elapse(4*time.Hour + time.Minute)
	for _, a := range agents {
		a.quiet(time.Hour) // Gateway hay Redpanda dừng qua lúc hết giờ thử.
	}
	l.sweep()
	l.requireWaiting("2.0.0", 3)
	mark := agents[0].target().GetMark()
	for _, a := range agents { // Tin tốt Máy ghi lúc mất mạng tới trước.
		a.say(runs("2.0.0", mark))
		l.sweep()
		require.Equal(t, []string{"2.0.0", "1.0.0", ""}, l.stages())
	}
	agents[0].say(failsAt("1.0.0", "2.0.0", mark, uplink.ContentFailure_CONTENT_FAILURE_ENGINE))
	l.exec(`UPDATE agent_status_report SET content_steady_from = content_at - interval '1 hour'`)
	l.sweep()
	require.Equal(t, []string{"2.0.0", "1.0.0", ""}, l.stages(), "có Máy nạp lỗi")
	require.Equal(t, uint32(1), l.rollout().GetTrial().GetUnreviewedFailures())
}

// Máy hay rớt mạng không làm bản tốt kẹt (ca 84): rớt thì đứng chờ, báo đều lại 10 phút là ra.
func TestContentTrialFlakyMachine(t *testing.T) {
	l := startTrialLab(t)
	a := l.tried("2.0.0", 1)[0]
	l.elapse(4*time.Hour + time.Minute)
	a.quiet(6 * time.Minute)
	l.sweep()
	l.requireWaiting("2.0.0", 1)
	a.say(runs("2.0.0", a.target().GetMark()))
	l.sweep()
	l.requireWaiting("2.0.0", 1)
	l.elapse(11 * time.Minute)
	l.sweep()
	l.requireReleased("2.0.0")
}

// Gỡ, cài lại hay chuyển nhóm một Máy thử đang im lặng không làm bản ra (ca 49, 117). Máy khoẻ duy nhất đã bị gỡ hay chuyển đi
// thì không còn làm bằng chứng được (ca 124).
func TestContentTrialMachinesThatLeft(t *testing.T) {
	cases := []struct{ name, leave string }{
		{"gỡ", `UPDATE agent SET lifecycle = 'uninstalled' WHERE agent_id = $1`},
		{"cài lại", `UPDATE agent SET lifecycle = 'unenrolled' WHERE agent_id = $1`},
		{"chuyển khỏi nhóm thử", ``},
	}
	l := startTrialLab(t)
	agents := l.tried("2.0.0", 4)
	leave := func(i int, query string) {
		if query == "" {
			l.exec(`UPDATE agent SET group_id = $2 WHERE agent_id = $1`, agents[i].id, l.otherGroup)
			return
		}
		l.exec(query, agents[i].id)
	}
	for i := range cases {
		agents[i].quiet(time.Hour)
		leave(i, cases[i].leave)
	}
	l.pastDeadline()
	l.requireWaiting("2.0.0", 3)
	require.Equal(t, uint32(3), l.rollout().GetTrial().GetUnreviewedLost())

	// Ba Máy đã mất được coi như không còn (đúng điều Cho đi tiếp sẽ ghi), còn một Máy khoẻ: gỡ nó đi thì hết bằng chứng.
	l.exec(`CREATE TABLE healthy AS SELECT * FROM agent WHERE agent_id = $1`, agents[3].id)
	leave(3, cases[0].leave)
	l.exec(`UPDATE content_load SET written_off_at = statement_timestamp() WHERE agent_id <> $1`, agents[3].id)
	l.sweep()
	require.Equal(t, []string{"2.0.0", "1.0.0", ""}, l.stages())
	l.exec(`UPDATE agent SET lifecycle = 'active' WHERE agent_id = $1`, agents[3].id)
	l.sweep()
	l.requireReleased("2.0.0")
}

// Những điều chặn việc tự ra ngay cả khi Máy đều khoẻ và đã đủ giờ: một Máy nạp lỗi, quá 10 tệp bị cách ly, Máy thử đã thấy một
// dấu mà database không có, và gói không còn trong kho. Việc giữ lại và báo người là phiếu 18.
func TestContentTrialBlockers(t *testing.T) {
	l := startTrialLab(t)
	l.tried("2.0.0", 6)
	l.elapse(4*time.Hour + time.Minute)
	blocked := func(name, block, undo string) {
		t.Helper()
		l.exec(block)
		l.sweep()
		require.Equal(t, []string{"2.0.0", "1.0.0", ""}, l.stages(), name)
		l.exec(undo)
	}
	one := `(SELECT agent_id FROM content_load ORDER BY agent_id LIMIT 1)`
	blocked("nạp lỗi", `UPDATE content_load SET state = 'failed', failure = 'engine', failed_at = statement_timestamp() WHERE agent_id = `+one,
		`UPDATE content_load SET state = 'loaded', failure = NULL, failed_at = NULL`)
	blocked("11 tệp bị cách ly", `UPDATE content_load SET quarantined = 11 WHERE agent_id = `+one, `UPDATE content_load SET quarantined = 0`)
	blocked("database về bản cũ", `UPDATE agent_status_report SET content_seen = (SELECT last_mark + 1 FROM content_rollout) WHERE agent_id = `+one,
		`UPDATE agent_status_report SET content_seen = content_mark`)
	l.exec(`CREATE TABLE kept AS SELECT * FROM package_catalog WHERE version = '2.0.0'`)
	l.exec(`DELETE FROM package_catalog WHERE version = '2.0.0'`)
	l.sweep()
	require.Equal(t, []string{"2.0.0", "1.0.0", ""}, l.stages(), "gói mất khỏi kho")
	require.Equal(t, contract.ContentWaitingPackage, l.rollout().GetTrial().GetWaitingFor())
	l.exec(`INSERT INTO package_catalog SELECT * FROM kept`)
	l.exec(`UPDATE content_load SET quarantined = 10 WHERE agent_id = ` + one) // 10 tệp chưa phải là quá.
	l.sweep()
	l.requireReleased("2.0.0")
}

// Agent Management dừng qua lúc hết giờ thử: chạy lại thì chuyển đúng một lần, kể cả khi hai tiến trình cùng chạy lại. Lượt đầu
// sau quãng dừng cũng dời resumed_at.
func TestContentTrialReleasesOnceAfterDowntime(t *testing.T) {
	l := startTrialLab(t)
	l.tried("2.0.0", 2)
	l.elapse(10 * time.Hour)
	l.exec(`UPDATE content_rollout SET last_sweep_at = statement_timestamp() - interval '6 hours'`)
	var wg sync.WaitGroup
	for range 2 {
		sweeper := l.newSweeper()
		wg.Go(func() { _ = sweeper.Sweep(t.Context()) })
	}
	wg.Wait()
	l.requireReleased("2.0.0")
	require.Equal(t, 1, l.autoReleases())
	require.Equal(t, 1, l.count(`SELECT count(*) FROM content_rollout WHERE resumed_at > statement_timestamp() - interval '1 minute'`))
}

// Đồng hồ PostgreSQL nhảy thì bản đang thử được tính giờ lại từ đầu; mốc nằm ở tương lai không được coi là vừa báo (ca 95,
// 125, 128).
func TestContentTrialClockJumps(t *testing.T) {
	l := startTrialLab(t)
	a := l.tried("2.0.0", 1)[0]
	l.elapse(10 * time.Hour)

	l.processSkew = 3 * time.Minute // Tiến trình thấy 3 phút trôi qua, PostgreSQL thì gần như không.
	l.sweep()
	require.Equal(t, []string{"2.0.0", "1.0.0", ""}, l.stages(), "đã thử bao lâu thì không biết nữa")
	require.Equal(t, 1, l.count(`SELECT count(*) FROM content_release WHERE stage = 'trial' AND waiting_since > statement_timestamp() - interval '1 minute'`))
	require.Equal(t, 1.0, l.unlabeled("edr_agent_management_clock_jumps_total"))
	require.Nil(t, l.rollout().GetTrial().GetReleaseDueAt())

	// Một mốc của bản đang thử ở tương lai: cũng là đã nhảy, dù hai đồng hồ trôi như nhau.
	l.exec(`UPDATE content_release SET clock_from = statement_timestamp() + interval '1 day' WHERE stage = 'trial'`)
	l.sweep()
	require.Equal(t, 2.0, l.unlabeled("edr_agent_management_clock_jumps_total"))

	// Tin nhận lúc đồng hồ chạy nhanh bị coi là nửa giờ nay chưa nghe gì, nên không làm đồng hồ thử chạy lẫn không tính là khoẻ.
	l.exec(`UPDATE agent_status_report SET content_at = statement_timestamp() + interval '1 day' WHERE agent_id = $1`, a.id)
	l.exec(`UPDATE content_release SET waiting_since = statement_timestamp() - interval '10 hours', clock_from = statement_timestamp() - interval '10 hours' WHERE stage = 'trial'`)
	l.exec(`UPDATE content_load SET asked_at = asked_at - interval '1 hour', loaded_at = loaded_at - interval '1 hour'`)
	l.sweep()
	l.requireWaiting("2.0.0", 1)
	require.Equal(t, 1, l.count(`SELECT count(*) FROM agent_status_report WHERE agent_id = $1 AND content_at < statement_timestamp() - interval '30 minutes'`, a.id))
}

// Chọn nhóm thử: không được là nhóm gốc, giờ trong 1–72, bấm trên trang cũ bị từ chối, mọi lần đổi và từ chối vào kiểm toán.
func TestSetContentTrial(t *testing.T) {
	l := startContentLab(t, false)
	group := l.group("CNTT", "")
	refused := func(err error, code codes.Code, reason string) {
		t.Helper()
		require.Equal(t, code, status.Code(err), "%v", err)
		if reason != "" {
			require.Equal(t, reason, rpcerr.Reason(err))
		}
	}
	refused(l.setTrial(contract.RootGroupID, 4), codes.InvalidArgument, "")
	refused(l.setTrial(group, 0), codes.InvalidArgument, "")
	refused(l.setTrial(group, 73), codes.InvalidArgument, "")
	refused(l.setTrial("x", 4), codes.InvalidArgument, "")
	refused(l.setTrial(uuid.NewString(), 4), codes.NotFound, "")
	stale := l.rollout().GetRevision()
	require.NoError(t, l.setTrial(group, 1))
	require.NoError(t, l.setTrial(group, 72))
	require.Equal(t, group, l.rollout().GetTrialGroup().GetGroupId())
	require.Equal(t, uint32(72), l.rollout().GetTrialHours())
	actor := commandActor("administrator")
	_, err := l.content.SetContentTrial(t.Context(), &am.SetContentTrialRequest{Actor: actor, Hours: 4, Revision: stale})
	refused(err, codes.FailedPrecondition, contract.RolloutChanged)
	_, err = l.content.SetContentTrial(t.Context(), &am.SetContentTrialRequest{Actor: actor, Hours: 4, Revision: l.rollout().GetRevision()})
	require.NoError(t, err)
	require.Nil(t, l.rollout().GetTrialGroup())
	for _, denied := range []*am.AdminActor{commandActor("soc_analyst"), commandActor("administrator", group)} {
		_, err = l.content.SetContentTrial(t.Context(), &am.SetContentTrialRequest{Actor: denied, Hours: 4, Revision: l.rollout().GetRevision()})
		refused(err, codes.PermissionDenied, "")
	}
	rows, err := l.super.QueryContext(t.Context(), `
		SELECT outcome, details::text FROM audit_events WHERE actor_id = $1 AND action = $2 ORDER BY occurred_at`, actor.GetUserId(), contract.ContentTrialAction)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var got [][2]string
	for rows.Next() {
		var row [2]string
		require.NoError(t, rows.Scan(&row[0], &row[1]))
		got = append(got, row)
	}
	require.NoError(t, rows.Err())
	require.Len(t, got, 2)
	require.Equal(t, "failure", got[0][0])
	require.Equal(t, "success", got[1][0])
	require.JSONEq(t, `{"before":{"trial_group_id":"`+group+`","trial_hours":72},"after":{"trial_hours":4}}`, got[1][1])
}

// Nhóm đang dùng để thử thì không xoá được; bản đã ra mọi Máy thì xoá được. Chọn và xoá cùng lúc thì đúng một bên thắng (ca 37).
func TestContentTrialGroupCannotBeDeleted(t *testing.T) {
	l := startContentLab(t, false)
	l.stock("1.0.0")
	admin := commandActor("administrator")
	remove := func(group string) error {
		var revision int32
		require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT revision FROM agent_group WHERE group_id = $1`, group).Scan(&revision))
		return l.remove(admin, group, revision)
	}
	inUse := func(err error) {
		t.Helper()
		require.Equal(t, contract.TrialGroupInUse, rpcerr.Reason(err), "%v", err)
	}
	group, next := l.group("Đang thử", ""), l.group("Lần sau", "")
	l.chooseTrial(group)
	inUse(remove(group)) // Đang chọn cho lần kế tiếp.
	require.NoError(t, l.tryStart("1.0.0", false))
	l.chooseTrial(next)
	inUse(remove(group)) // Đang thử một bản.
	require.NoError(t, l.tryNow("1.0.0", false))
	require.NoError(t, remove(group))
	l.chooseTrial("")
	require.NoError(t, remove(next))

	for i := range 200 {
		group := l.group("Đua "+uuid.NewString(), "")
		revision := l.rollout().GetRevision()
		var chosen, removed error
		var wg sync.WaitGroup
		wg.Go(func() {
			_, chosen = l.content.SetContentTrial(t.Context(), &am.SetContentTrialRequest{Actor: admin, GroupId: group, Hours: 4, Revision: revision})
		})
		wg.Go(func() { removed = l.remove(admin, group, 1) })
		wg.Wait()
		require.True(t, (chosen == nil) != (removed == nil), "lần %d: chọn %v, xoá %v", i, chosen, removed)
		if chosen == nil {
			inUse(removed)
			l.chooseTrial("")
			require.NoError(t, remove(group))
		} else {
			require.Equal(t, codes.NotFound, status.Code(chosen), "%v", chosen)
		}
	}
}
