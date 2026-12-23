package detectionengine_test

// Kiểm đổi chế độ luật (06.16 mục 3.2, 10): Chạy thử, Bật cảnh báo, Tạm dừng và
// chạy lại, qua đúng cổng gRPC mà API Gateway gọi, trên PostgreSQL thật. Kết quả
// quét do test đóng vai vòng quét: nhận việc rồi ghi như bộ lập lịch.

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// setMode đổi chế độ luật id như người dùng who, gửi change_seq đang thấy.
func (a *rulesAPI) setMode(t *testing.T, who *am.AdminActor, rule *dev1.Rule, mode dev1.RuleMode) (*dev1.Rule, error) {
	t.Helper()
	resp, err := a.client.SetRuleMode(t.Context(), &dev1.SetRuleModeRequest{
		Actor:             who,                 // Ai đổi.
		RuleId:            rule.GetRuleId(),    // Luật nào.
		ExpectedChangeSeq: rule.GetChangeSeq(), // Bản mà người đổi đang thấy.
		Mode:              mode,                // Chế độ muốn có.
	})
	return resp.GetRule(), err
}

// draft tạo một luật Nháp của SOC qua API, đúng như console làm.
func (a *rulesAPI) draft(t *testing.T, content *dev1.RuleContent) *dev1.Rule {
	t.Helper()
	resp, err := a.client.CreateRule(t.Context(), &dev1.CreateRuleRequest{Actor: analyst(), Content: content})
	require.NoError(t, err)
	return resp.GetRule()
}

// TestTrialCountsNewEventsWithoutAlerting: Nháp sang Chạy thử (tiêu chí 1 và 3).
// Luật bắt đầu từ mốc an toàn lúc bật, đếm số lần khớp và không tạo cảnh báo.
func TestTrialCountsNewEventsWithoutAlerting(t *testing.T) {
	t.Parallel()
	l := newLab(t, quietDay())
	api := serveRules(t, l)
	draft := api.draft(t, filterRule())
	switched := mark.Add(time.Hour) // Mốc an toàn lúc người dùng bấm chạy thử.
	l.safeAt(switched)

	rule, err := api.setMode(t, analyst(), draft, dev1.RuleMode_RULE_MODE_TRIAL)

	require.NoError(t, err)
	require.Equal(t, dev1.RuleMode_RULE_MODE_TRIAL, rule.GetMode())
	require.Equal(t, int64(2), rule.GetChangeSeq())
	require.Equal(t, switched, rule.GetHealth().GetScannedTo().AsTime(), "chưa xét sự kiện nào trước lúc bật")

	l.safeAt(switched.Add(time.Minute))
	read := l.step(t, ledger.Filters, hit("KT-01", 3601), hit("KT-01", 3602))

	require.Equal(t, switched, read.From.UTC(), "lát đầu bắt đầu đúng lúc bật, không đọc sự kiện cũ")
	got := api.only(t)
	require.Equal(t, uint64(2), got.GetMatchesToday(), "chạy thử đếm số lần khớp")
	require.Zero(t, l.number(t, `SELECT count(*) FROM alert_group`), "chạy thử không tạo cảnh báo")
	require.Zero(t, l.number(t, `SELECT count(*) FROM alert_outbox`))
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM rule_match WHERE scope = 'trial' AND alert_id IS NULL`))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule WHERE trialled_at IS NOT NULL`), "lần đầu vào Chạy thử được ghi lại")
	require.Equal(t, []string{"rule.create success", "rule.trial success"}, l.auditTrail(t))
}

// confirm đổi chế độ như setMode, kèm xác nhận bật luật chưa từng chạy thử.
func (a *rulesAPI) confirm(t *testing.T, who *am.AdminActor, rule *dev1.Rule, mode dev1.RuleMode) (*dev1.Rule, error) {
	t.Helper()
	resp, err := a.client.SetRuleMode(t.Context(), &dev1.SetRuleModeRequest{
		Actor: who, RuleId: rule.GetRuleId(), ExpectedChangeSeq: rule.GetChangeSeq(), Mode: mode,
		ConfirmUntrialled: true, // Người dùng đã đọc câu hỏi và vẫn muốn bật.
	})
	return resp.GetRule(), err
}

// modeOf đọc lại chế độ và change_seq của luật đang có trong kho.
func (a *rulesAPI) modeOf(t *testing.T, rule *dev1.Rule) (dev1.RuleMode, int64) {
	t.Helper()
	resp, err := a.client.GetRule(t.Context(), &dev1.GetRuleRequest{Actor: actor(), RuleId: rule.GetRuleId()})
	require.NoError(t, err)
	return resp.GetRule().GetMode(), resp.GetRule().GetChangeSeq()
}

// refusedWith kiểm lời gọi bị từ chối vì điều kiện nghiệp vụ, đúng reason.
func refusedWith(t *testing.T, err error, reason string) {
	t.Helper()
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)
	require.Equal(t, reason, rpcerr.Reason(err))
}

// TestEnablingAnUntrialledRuleNeedsConfirmation: bật thẳng từ Nháp một luật chưa từng
// chạy thử (tiêu chí 2). Thiếu xác nhận thì bị từ chối và chế độ giữ nguyên; có xác
// nhận thì bật, và kiểm toán ghi rõ là đã bỏ qua bước chạy thử.
func TestEnablingAnUntrialledRuleNeedsConfirmation(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	draft := api.draft(t, filterRule())
	who := analyst()

	_, err := api.setMode(t, who, draft, dev1.RuleMode_RULE_MODE_ALERT)

	refusedWith(t, err, "RULE_NOT_TRIALLED")
	mode, seq := api.modeOf(t, draft)
	require.Equal(t, dev1.RuleMode_RULE_MODE_DRAFT, mode, "chế độ giữ nguyên")
	require.Equal(t, draft.GetChangeSeq(), seq)
	require.Zero(t, l.number(t, `SELECT count(*) FROM scan_task`), "chưa chạy")
	enabled := mark.Add(time.Hour) // Mốc an toàn lúc người dùng xác nhận bật.
	l.safeAt(enabled)

	rule, err := api.confirm(t, who, draft, dev1.RuleMode_RULE_MODE_ALERT)

	require.NoError(t, err)
	require.Equal(t, dev1.RuleMode_RULE_MODE_ALERT, rule.GetMode())
	require.Equal(t, enabled, rule.GetHealth().GetScannedTo().AsTime(), "bật thẳng cũng chỉ xét sự kiện từ lúc bật (tiêu chí 3)")
	require.Equal(t, []string{"rule.create success", "rule.enable failure not_trialled", "rule.enable success"}, l.auditTrail(t))
	require.Equal(t, 1, l.modeAudit(t, who, draft, "rule.enable",
		`{"version_before": 1, "version_after": 1, "mode_before": "draft", "mode_after": "alert", "confirmed_untrialled": true}`))
}

// TestEnablingATrialledRuleAsksNothing: luật đã qua Chạy thử thì bật ngay, và kiểm
// toán không ghi là đã bỏ qua chạy thử.
func TestEnablingATrialledRuleAsksNothing(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	who := analyst()
	trial, err := api.setMode(t, who, api.draft(t, filterRule()), dev1.RuleMode_RULE_MODE_TRIAL)
	require.NoError(t, err)

	// Gửi kèm xác nhận dù không cần: cờ bị bỏ qua, không được vào kiểm toán.
	rule, err := api.confirm(t, who, trial, dev1.RuleMode_RULE_MODE_ALERT)

	require.NoError(t, err)
	require.Equal(t, dev1.RuleMode_RULE_MODE_ALERT, rule.GetMode())
	require.Equal(t, 1, l.modeAudit(t, who, rule, "rule.enable",
		`{"version_before": 1, "version_after": 1, "mode_before": "trial", "mode_after": "alert"}`))
}

// modeAudit đếm dòng kiểm toán của một lần đổi chế độ được làm, đúng người, đúng
// luật và đúng bằng chứng.
func (l *lab) modeAudit(t *testing.T, who *am.AdminActor, rule *dev1.Rule, action, details string) int {
	t.Helper()
	return l.number(t, `SELECT count(*) FROM audit_events WHERE event_type = 'rule_change' AND actor_type = 'user'
		AND actor_id = $1 AND object_type = 'rule' AND object_id = $2 AND action = $3 AND outcome = 'success' AND details = $4::jsonb`,
		who.GetUserId(), rule.GetRuleId(), action, details)
}

// TestSetModeAuditsBothModes: kiểm toán ghi phiên bản và chế độ trước, sau, cùng
// người làm (spec nhu cầu 41).
func TestSetModeAuditsBothModes(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	draft := api.draft(t, filterRule())
	who := analyst()

	_, err := api.setMode(t, who, draft, dev1.RuleMode_RULE_MODE_TRIAL)

	require.NoError(t, err)
	require.Equal(t, 1, l.modeAudit(t, who, draft, "rule.trial",
		`{"version_before": 1, "version_after": 1, "mode_before": "draft", "mode_after": "trial"}`))
}

// running tạo một luật lọc qua API rồi bật cảnh báo lúc mốc an toàn là at.
func (a *rulesAPI) running(t *testing.T, l *lab, at time.Time) *dev1.Rule {
	t.Helper()
	draft := a.draft(t, filterRule())
	l.safeAt(at)
	rule, err := a.confirm(t, analyst(), draft, dev1.RuleMode_RULE_MODE_ALERT)
	require.NoError(t, err)
	return rule
}

// TestPauseThenResumeLeavesAGapForAHuman: tạm dừng rồi chạy lại (tiêu chí 6). Luật
// đứng yên trong lúc dừng; chạy lại thì xét từ lúc đó, và đoạn đã bỏ qua thành một
// khoảng trống chờ người quyết.
func TestPauseThenResumeLeavesAGapForAHuman(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	switched := mark.Add(time.Hour)
	rule := api.running(t, l, switched)
	id := uuid.MustParse(rule.GetRuleId())
	paused := switched.Add(time.Minute)
	l.safeAt(paused)
	l.step(t, ledger.Filters) // Luật chạy được một lượt, mốc tới paused.
	who := analyst()

	rule, err := api.setMode(t, who, rule, dev1.RuleMode_RULE_MODE_PAUSED)

	require.NoError(t, err)
	require.Equal(t, dev1.RuleMode_RULE_MODE_PAUSED, rule.GetMode())
	require.Equal(t, dev1.RuleMode_RULE_MODE_ALERT, rule.GetResumeMode(), "nhớ chế độ trước")
	require.Equal(t, int64(3), rule.GetChangeSeq())
	require.False(t, rule.GetHealth().GetBehind(), "tạm dừng không phải chậm lịch")
	require.Equal(t, "stopped", l.live(t, id).State)
	l.safeAt(paused.Add(3 * time.Hour))
	l.due(t)
	lot, err := l.Claim(t.Context(), ledger.Filters)
	require.NoError(t, err)
	require.Nil(t, lot, "luật tạm dừng không được nhận việc")
	require.Equal(t, paused, l.live(t, id).From, "mốc đứng yên")

	// Chạy lại không hỏi xác nhận, dù luật này chưa từng chạy thử.
	rule, err = api.setMode(t, who, rule, dev1.RuleMode_RULE_MODE_ALERT)

	require.NoError(t, err)
	require.Equal(t, dev1.RuleMode_RULE_MODE_ALERT, rule.GetMode())
	require.Equal(t, dev1.RuleMode_RULE_MODE_UNSPECIFIED, rule.GetResumeMode())
	require.Equal(t, uint32(1), rule.GetHealth().GetOpenGaps())
	gaps := l.tasks(t, id, "gap")
	require.Len(t, gaps, 1)
	require.Equal(t, "paused", gaps[0].Reason)
	require.Equal(t, "waiting", gaps[0].State, "chờ người quyết, không tự quét")
	require.Equal(t, paused, gaps[0].From)
	require.Equal(t, paused.Add(3*time.Hour), gaps[0].To)
	l.due(t)
	lot, err = l.Claim(t.Context(), ledger.Backfill)
	require.NoError(t, err)
	require.Nil(t, lot, "khoảng trống đang chờ thì không ai quét bù")
	l.safeAt(paused.Add(3*time.Hour + time.Minute))
	require.Equal(t, paused.Add(3*time.Hour), l.step(t, ledger.Filters).From.UTC(), "chạy tiếp từ lúc chạy lại")
	require.Equal(t, 1, l.modeAudit(t, who, rule, "rule.pause",
		`{"version_before": 1, "version_after": 1, "mode_before": "alert", "mode_after": "paused"}`))
	require.Equal(t, 1, l.modeAudit(t, who, rule, "rule.enable",
		`{"version_before": 1, "version_after": 1, "mode_before": "paused", "mode_after": "alert"}`))
}

// TestPausingAgainGrowsTheSameGap: tạm dừng và chạy lại hai lần liền mà chưa ai quyết
// khoảng đầu thì vẫn là một khoảng trống, không phải một dòng mỗi lần. Chạy lại khi
// chưa có thời gian nào trôi qua thì không sinh khoảng trống.
func TestPausingAgainGrowsTheSameGap(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	switched := mark.Add(time.Hour)
	rule := api.running(t, l, switched)
	id := uuid.MustParse(rule.GetRuleId())
	toggle := func(mode dev1.RuleMode) {
		var err error
		rule, err = api.setMode(t, analyst(), rule, mode)
		require.NoError(t, err)
	}

	toggle(dev1.RuleMode_RULE_MODE_PAUSED)
	toggle(dev1.RuleMode_RULE_MODE_TRIAL) // Mốc an toàn chưa nhích.
	require.Empty(t, l.tasks(t, id, "gap"))

	for i := range 2 {
		toggle(dev1.RuleMode_RULE_MODE_PAUSED)
		l.safeAt(switched.Add(time.Duration(i+1) * time.Hour))
		toggle(dev1.RuleMode_RULE_MODE_TRIAL)
	}

	gaps := l.tasks(t, id, "gap")
	require.Len(t, gaps, 1)
	require.Equal(t, switched, gaps[0].From)
	require.Equal(t, switched.Add(2*time.Hour), gaps[0].To)
}

// Đổi chế độ đúng lúc luật đang quét (tiêu chí 4). Thứ tự hai việc được dựng bằng tay
// hoặc bằng khoá của PostgreSQL, không bằng thời gian chờ.

// TestSwitchingModeDuringAScanReadsTheSliceAgain: lượt quét đọc bằng chế độ cũ không
// ghi được gì. Mốc giữ nguyên, chế độ mới đọc lại đúng lát đó và đếm mỗi kết quả một lần.
func TestSwitchingModeDuringAScanReadsTheSliceAgain(t *testing.T) {
	t.Parallel()
	l := newLab(t, quietDay())
	api := serveRules(t, l)
	switched := mark.Add(time.Hour)
	l.safeAt(switched)
	rule, err := api.setMode(t, analyst(), api.draft(t, filterRule()), dev1.RuleMode_RULE_MODE_TRIAL)
	require.NoError(t, err)
	id := uuid.MustParse(rule.GetRuleId())
	l.safeAt(switched.Add(time.Minute))
	lot := l.claim(t, ledger.Filters) // Vòng quét đã nhận việc và đang đọc kho.
	slice := l.slice(t, lot)
	found := eventread.Result{Matches: hits("KT-01", 3601, 3603)}

	_, err = api.setMode(t, analyst(), rule, dev1.RuleMode_RULE_MODE_ALERT)
	require.NoError(t, err)
	require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), slice, found))

	require.Zero(t, l.matched(t, id), "kết quả đọc bằng chế độ cũ bị bỏ")
	require.Equal(t, switched, l.live(t, id).From, "mốc giữ nguyên")
	require.False(t, l.live(t, id).Held, "việc được trả ngay")

	read := l.step(t, ledger.Filters, found.Matches...)
	require.Equal(t, switched, read.From.UTC(), "đọc lại đúng lát đó, không mất")
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM rule_match WHERE rule_id = $1 AND scope = 'alert'`, id))
	require.Equal(t, 2, l.matched(t, id), "không đếm lặp ở chế độ nào")
	require.Equal(t, 2, l.sent(t, id))
	require.Equal(t, uint64(2), api.only(t).GetMatchesToday())
}

// TestPauseDuringAScanPutsTheSliceInTheGap: tạm dừng giữa lúc quét. Lát đang đọc không
// được ghi, mốc đứng yên, nên khi chạy lại lát đó nằm trong khoảng trống chờ quét bù.
func TestPauseDuringAScanPutsTheSliceInTheGap(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	switched := mark.Add(time.Hour)
	rule := api.running(t, l, switched)
	id := uuid.MustParse(rule.GetRuleId())
	l.safeAt(switched.Add(time.Minute))
	lot := l.claim(t, ledger.Filters)
	slice := l.slice(t, lot)

	rule, err := api.setMode(t, analyst(), rule, dev1.RuleMode_RULE_MODE_PAUSED)
	require.NoError(t, err)
	require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), slice, eventread.Result{Matches: hits("KT-01", 3601, 3603)}))

	require.Zero(t, l.matched(t, id))
	require.Equal(t, switched, l.live(t, id).From)
	require.Equal(t, "stopped", l.live(t, id).State, "lần trả việc không bật lại việc đã dừng")
	_, err = api.setMode(t, analyst(), rule, dev1.RuleMode_RULE_MODE_ALERT)
	require.NoError(t, err)
	gaps := l.tasks(t, id, "gap")
	require.Len(t, gaps, 1)
	require.Equal(t, switched, gaps[0].From, "khoảng trống bắt đầu từ lát bị bỏ")
}

// TestModeChangeWaitsForAScanBeingWritten: lượt quét đang ghi dở thì yêu cầu đổi chế
// độ phải chờ nó xong, rồi mới đổi. Kết quả ghi trước ở lại sổ của chế độ cũ, mốc đã
// dời, nên chế độ mới không đọc lại lát đó.
func TestModeChangeWaitsForAScanBeingWritten(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	switched := mark.Add(time.Hour)
	l.safeAt(switched)
	rule, err := api.setMode(t, analyst(), api.draft(t, filterRule()), dev1.RuleMode_RULE_MODE_TRIAL)
	require.NoError(t, err)
	id := uuid.MustParse(rule.GetRuleId())
	wrote := switched.Add(time.Minute)
	l.safeAt(wrote)
	lot := l.claim(t, ledger.Filters)
	slice, seq := l.slice(t, lot), l.seq(t)

	// Giữ dòng phạm vi chặn: lần ghi khoá được dòng luật rồi đứng chờ ở đây.
	release := l.lock(t, `SELECT 1 FROM hold_snapshot FOR UPDATE`)
	written, changed := make(chan error, 1), make(chan error, 1)
	go func() {
		written <- l.Commit(t.Context(), lot, seq, slice, eventread.Result{Matches: hits("KT-01", 3601, 3603)})
	}()
	l.waiting(t, 1)
	go func() {
		_, err := api.client.SetRuleMode(t.Context(), &dev1.SetRuleModeRequest{
			Actor: analyst(), RuleId: rule.GetRuleId(), ExpectedChangeSeq: rule.GetChangeSeq(), Mode: dev1.RuleMode_RULE_MODE_ALERT,
		})
		changed <- err
	}()
	release(2) // Cả hai đang đứng chờ: lần đổi chế độ đứng sau lần ghi.

	require.NoError(t, <-written)
	require.NoError(t, <-changed)
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM rule_match WHERE rule_id = $1 AND scope = 'trial'`, id))
	require.Equal(t, 2, l.matched(t, id))
	require.Equal(t, wrote, l.live(t, id).From, "mốc đã dời, không quay lại")
	l.safeAt(wrote.Add(time.Minute))
	require.Equal(t, wrote, l.step(t, ledger.Filters).From.UTC(), "chế độ mới xét tiếp từ đó")
}

// runningRules chèn thẳng n luật đang chạy có cùng cửa sổ và chu kỳ, để dựng tới sát
// trần mà không gọi API hàng trăm lần. Phép đếm trần chỉ đọc rule và rule_version.
func (l *lab) runningRules(t *testing.T, n, window, every int) {
	t.Helper()
	l.exec(t, `WITH added AS (
		INSERT INTO rule (rule_id, source, name, mode, version)
		SELECT gen_random_uuid(), 'soc', 'Luật làm đầy trần', 'trial', 1 FROM generate_series(1, $1)
		RETURNING rule_id)
		INSERT INTO rule_version (rule_id, version, language, query, every_seconds, window_seconds, group_by, group_seconds,
		  cooldown_seconds, severity_id, risk_score, description, created_by)
		SELECT rule_id, 1, 'pipe', 'class_uid=3002', $3, $2, 'entity', 86400, 300, 3, 60, '', 'test' FROM added`, n, window, every)
}

// quickCount là luật đếm có chu kỳ dưới 60 giây.
func quickCount() *dev1.RuleContent {
	content := countingRule()
	content.EverySeconds = 30
	return content
}

// TestRunningRuleCaps: trần số luật đang chạy (tiêu chí 5, 06.16 mục 4.7): 200 luật
// lọc và 50 luật đếm, trong đó 10 luật đếm chu kỳ dưới 60 giây. Luật thứ đúng bằng
// trần còn bật được, luật kế tiếp bị từ chối kèm lý do và giữ nguyên chế độ.
func TestRunningRuleCaps(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name          string
		already       int // Số luật cùng loại đang chạy.
		window, every int // Loại của các luật đó.
		content       func() *dev1.RuleContent
		reason        string // Rỗng: còn chỗ.
	}{
		{"luật lọc thứ 200", 199, 0, 60, filterRule, ""},
		{"luật lọc thứ 201", 200, 0, 60, filterRule, "RULE_LIMIT_FILTER"},
		{"luật đếm thứ 50", 49, 600, 60, countingRule, ""},
		{"luật đếm thứ 51", 50, 600, 60, countingRule, "RULE_LIMIT_COUNTING"},
		{"luật đếm chạy dày thứ 10", 9, 600, 59, quickCount, ""},
		{"luật đếm chạy dày thứ 11", 10, 600, 59, quickCount, "RULE_LIMIT_FREQUENT_COUNTING"},
		{"chu kỳ đúng 60 giây không tính là dày", 10, 600, 5, countingRule, ""},
		{"luật lọc không chiếm chỗ của luật đếm", 200, 0, 60, countingRule, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t, limits)
			l.runningRules(t, tt.already, tt.window, tt.every)
			api := serveRules(t, l)
			draft := api.draft(t, tt.content())

			_, err := api.confirm(t, analyst(), draft, dev1.RuleMode_RULE_MODE_ALERT)

			mode, _ := api.modeOf(t, draft)
			if tt.reason == "" {
				require.NoError(t, err)
				require.Equal(t, dev1.RuleMode_RULE_MODE_ALERT, mode)
				return
			}
			refusedWith(t, err, tt.reason)
			require.Equal(t, dev1.RuleMode_RULE_MODE_DRAFT, mode, "chế độ giữ nguyên")
			require.Contains(t, l.auditTrail(t), "rule.enable failure "+strings.ToLower(strings.TrimPrefix(tt.reason, "RULE_")))
		})
	}
}

// TestPausedRulesLeaveRoom: luật tạm dừng và luật đã xoá không chiếm chỗ, còn chạy
// lại thì phải còn chỗ như bật mới. Đổi giữa Chạy thử và Bật khi đã đầy trần vẫn được,
// vì số luật đang chạy không đổi.
func TestPausedRulesLeaveRoom(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	rule := api.running(t, l, mark.Add(time.Hour))
	l.runningRules(t, 199, 0, 60) // Cùng luật trên là đủ 200.

	rule, err := api.setMode(t, analyst(), rule, dev1.RuleMode_RULE_MODE_TRIAL)
	require.NoError(t, err, "đã đầy trần vẫn đổi được giữa hai chế độ đang chạy")

	rule, err = api.setMode(t, analyst(), rule, dev1.RuleMode_RULE_MODE_PAUSED)
	require.NoError(t, err)
	l.runningRules(t, 1, 0, 60) // Chỗ vừa trống đã có luật khác.
	_, err = api.setMode(t, analyst(), rule, dev1.RuleMode_RULE_MODE_ALERT)
	refusedWith(t, err, "RULE_LIMIT_FILTER")

	l.exec(t, `UPDATE rule SET deleted_at = now() WHERE rule_id = (SELECT rule_id FROM rule WHERE name = 'Luật làm đầy trần' LIMIT 1)`)
	_, err = api.setMode(t, analyst(), rule, dev1.RuleMode_RULE_MODE_ALERT)
	require.NoError(t, err)
}

// TestEditingARunningRuleChecksTheCaps: sửa một luật đang chạy có thể đổi loại hay chu
// kỳ của nó, nên trần cũng được kiểm lúc sửa. Bản sửa không chiếm thêm chỗ thì qua
// được dù trần đã đầy.
func TestEditingARunningRuleChecksTheCaps(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	rule := api.running(t, l, mark.Add(time.Hour))
	id := rule.GetRuleId()
	l.runningRules(t, 10, 600, 30) // Đầy trần luật đếm chạy dày.
	l.runningRules(t, 39, 600, 60)

	_, err := api.edit(t, id, rule.GetChangeSeq(), quickCount())

	refusedWith(t, err, "RULE_LIMIT_FREQUENT_COUNTING")
	require.Len(t, api.detail(t, id).GetVersions(), 1, "bản sửa không được lưu")
	require.Contains(t, l.auditTrail(t), "rule.update failure limit_frequent_counting")

	edited, err := api.edit(t, id, rule.GetChangeSeq(), countingRule())
	require.NoError(t, err, "còn một chỗ trong 50 luật đếm")

	l.runningRules(t, 200, 0, 60) // Đầy trần luật lọc.
	_, err = api.edit(t, id, edited.GetChangeSeq(), filterRule())
	refusedWith(t, err, "RULE_LIMIT_FILTER")

	again := countingRule()
	again.Description = "Sửa mô tả."
	_, err = api.edit(t, id, edited.GetChangeSeq(), again)
	require.NoError(t, err, "vẫn là luật đếm nên không chiếm thêm chỗ, dù 50 chỗ đã đầy")
}

// TestEditingADraftIgnoresTheCaps: luật Nháp và luật tạm dừng không chiếm chỗ, nên
// sửa chúng không bị trần chặn; trần được kiểm lúc bật.
func TestEditingADraftIgnoresTheCaps(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	draft := api.draft(t, filterRule())
	l.runningRules(t, 50, 600, 30)

	_, err := api.edit(t, draft.GetRuleId(), draft.GetChangeSeq(), quickCount())

	require.NoError(t, err)
}

// TestCapsHoldWhenTwoRulesAreEnabledTogether: hai người bật hai luật cùng lúc khi chỉ
// còn một chỗ thì đúng một người được.
func TestCapsHoldWhenTwoRulesAreEnabledTogether(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	l.runningRules(t, 199, 0, 60)
	api := serveRules(t, l)
	drafts := []*dev1.Rule{api.draft(t, filterRule()), api.draft(t, filterRule())}

	// Giữ bảng kiểm toán: người đi trước qua được phép đếm rồi đứng ở bước ghi bằng
	// chứng, chưa commit; người đi sau phải đứng chờ trước phép đếm của mình.
	release := l.lock(t, `LOCK TABLE audit_events IN EXCLUSIVE MODE`)
	results := make(chan error, 2)
	for _, draft := range drafts {
		go func() {
			_, err := api.client.SetRuleMode(t.Context(), &dev1.SetRuleModeRequest{
				Actor: analyst(), RuleId: draft.GetRuleId(), ExpectedChangeSeq: draft.GetChangeSeq(),
				Mode: dev1.RuleMode_RULE_MODE_ALERT, ConfirmUntrialled: true,
			})
			results <- err
		}()
	}
	release(2)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	require.NoError(t, first)
	refusedWith(t, second, "RULE_LIMIT_FILTER")
	require.Equal(t, 200, l.number(t, `SELECT count(*) FROM rule WHERE mode IN ('trial', 'alert')`))
}

// TestSetModeRefusals: mỗi lần bị từ chối trả đúng mã và lý do, giữ nguyên luật, và để
// lại một dòng kiểm toán. Danh tính thiếu hay ID sai khuôn thì không có ai hay không
// có luật nào để ghi.
func TestSetModeRefusals(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	draft := api.draft(t, filterRule())
	alert := api.running(t, l, mark.Add(time.Hour))
	broken := l.rule(t, spec{mode: "draft"}) // Truy vấn hỏng, chèn thẳng vì API không cho lưu.
	l.exec(t, `UPDATE rule_version SET query = 'khong_co_truong=1' WHERE rule_id = $1`, broken)
	system := uuid.New() // Tình trạng phát hiện: không quét kho.
	l.exec(t, `INSERT INTO rule (rule_id, source, name, mode, version) VALUES ($1, 'system', 'Tình trạng phát hiện', 'alert', 1)`, system)
	l.exec(t, `INSERT INTO rule_version (rule_id, version, language, query, every_seconds, window_seconds, group_by, group_seconds,
		cooldown_seconds, severity_id, risk_score, description, created_by) VALUES ($1, 1, 'none', '', 1, 0, 'event', 86400, 300, 3, 40, '', 'system')`, system)
	at := func(id string, seq int64) *dev1.Rule { return &dev1.Rule{RuleId: id, ChangeSeq: seq} }
	stale := &dev1.Rule{RuleId: draft.GetRuleId(), ChangeSeq: draft.GetChangeSeq() + 1}
	viewer := analyst()
	viewer.Role = "read_only"
	const trial, alerting, paused = dev1.RuleMode_RULE_MODE_TRIAL, dev1.RuleMode_RULE_MODE_ALERT, dev1.RuleMode_RULE_MODE_PAUSED

	for name, tt := range map[string]struct {
		who    *am.AdminActor
		rule   *dev1.Rule
		mode   dev1.RuleMode
		code   codes.Code
		reason string // Reason của ErrorInfo; rỗng khi lỗi không mang.
		audit  string // Dòng kiểm toán thêm vào; rỗng khi không ghi.
	}{
		"Read-only":                {viewer, draft, trial, codes.PermissionDenied, "", "rule.trial failure forbidden"},
		"không có luật":            {analyst(), ghost(), trial, codes.NotFound, "RULE_NOT_FOUND", "rule.trial failure rule_not_found"},
		"người khác vừa đổi":       {analyst(), stale, trial, codes.Aborted, "RULE_CHANGED", "rule.trial failure rule_changed"},
		"về Nháp":                  {analyst(), alert, dev1.RuleMode_RULE_MODE_DRAFT, codes.InvalidArgument, "", "rule.set_mode failure mode_invalid"},
		"chế độ không nói":         {analyst(), alert, dev1.RuleMode_RULE_MODE_UNSPECIFIED, codes.InvalidArgument, "", "rule.set_mode failure mode_invalid"},
		"tạm dừng luật Nháp":       {analyst(), draft, paused, codes.FailedPrecondition, "RULE_MODE_NOT_ALLOWED", "rule.pause failure mode_not_allowed"},
		"bật luật đang bật":        {analyst(), alert, alerting, codes.FailedPrecondition, "RULE_MODE_NOT_ALLOWED", "rule.enable failure mode_not_allowed"},
		"luật không quét kho":      {analyst(), at(system.String(), 1), paused, codes.FailedPrecondition, "RULE_MODE_NOT_ALLOWED", "rule.pause failure mode_not_allowed"},
		"truy vấn không dịch được": {analyst(), at(broken.String(), 1), trial, codes.FailedPrecondition, "RULE_NOT_RUNNABLE", "rule.trial failure query_invalid"},
		"ID sai khuôn":             {analyst(), at("abc", 1), trial, codes.InvalidArgument, "", ""},
		"danh tính thiếu địa chỉ":  {&am.AdminActor{UserId: uuid.NewString(), Role: "soc_analyst"}, draft, trial, codes.PermissionDenied, "", ""},
	} {
		before := l.auditTrail(t)

		_, err := api.setMode(t, tt.who, tt.rule, tt.mode)

		require.Equal(t, tt.code, status.Code(err), "%s: %v", name, err)
		require.Equal(t, tt.reason, rpcerr.Reason(err), name)
		added := l.auditTrail(t)[len(before):]
		if tt.audit == "" {
			require.Empty(t, added, name)
		} else {
			require.Equal(t, []string{tt.audit}, added, name)
		}
	}
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM scan_task WHERE rule_id = $1 AND state = 'active'`, alert.GetRuleId()), "luật đang bật không đổi")
	require.Equal(t, 3, l.number(t, `SELECT count(*) FROM rule WHERE (mode, change_seq) IN (('draft', 1), ('alert', 1))`),
		"hai luật Nháp và luật hệ thống giữ nguyên")
}

// TestEnablingNeedsTheStore: bật và chạy lại cần mốc an toàn, nên kho dừng thì trả
// UNAVAILABLE và chế độ giữ nguyên. Tạm dừng và đổi giữa hai chế độ đang chạy không
// cần kho: lúc kho hỏng vẫn phải dừng được một luật ồn.
func TestEnablingNeedsTheStore(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	draft := api.draft(t, filterRule())
	rule := api.running(t, l, mark.Add(time.Hour))
	api.storeErr = errors.New("kho dừng")

	_, err := api.confirm(t, analyst(), draft, dev1.RuleMode_RULE_MODE_ALERT)

	require.Equal(t, codes.Unavailable, status.Code(err), "%v", err)
	mode, _ := api.modeOf(t, draft)
	require.Equal(t, dev1.RuleMode_RULE_MODE_DRAFT, mode)
	require.Contains(t, l.auditTrail(t), "rule.enable failure store_unavailable")

	rule, err = api.setMode(t, analyst(), rule, dev1.RuleMode_RULE_MODE_TRIAL)
	require.NoError(t, err)
	rule, err = api.setMode(t, analyst(), rule, dev1.RuleMode_RULE_MODE_PAUSED)
	require.NoError(t, err)

	_, err = api.setMode(t, analyst(), rule, dev1.RuleMode_RULE_MODE_ALERT)

	require.Equal(t, codes.Unavailable, status.Code(err), "%v", err)
	mode, _ = api.modeOf(t, rule)
	require.Equal(t, dev1.RuleMode_RULE_MODE_PAUSED, mode)
	require.Empty(t, l.tasks(t, uuid.MustParse(rule.GetRuleId()), "gap"), "chưa chạy lại thì chưa có khoảng trống")
}

// TestResumeAfterTheStoreClockStepsBack: chạy lại đúng lúc đồng hồ kho còn chậm hơn
// mốc cũ (06.16 mục 6.4). Mốc của mọi luật được đưa về trước rồi mới tạo khoảng trống
// 'paused', nên phần ghi kho trong lúc đồng hồ lùi nằm trong khoảng trống đó.
func TestResumeAfterTheStoreClockStepsBack(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	switched := mark.Add(time.Hour)
	rule := api.running(t, l, switched)
	id := uuid.MustParse(rule.GetRuleId())
	l.safeAt(switched.Add(time.Minute))
	l.step(t, ledger.Filters)
	rule, err := api.setMode(t, analyst(), rule, dev1.RuleMode_RULE_MODE_PAUSED)
	require.NoError(t, err)
	stepped := switched.Add(30 * time.Second) // Đồng hồ kho lùi 30 giây.
	l.safeAt(stepped)

	_, err = api.setMode(t, analyst(), rule, dev1.RuleMode_RULE_MODE_ALERT)

	require.NoError(t, err)
	require.Equal(t, stepped, l.live(t, id).From)
	gaps := l.tasks(t, id, "gap")
	require.Len(t, gaps, 1)
	require.Equal(t, "paused", gaps[0].Reason)
	require.WithinDuration(t, stepped.Add(-time.Hour), gaps[0].From, time.Second, "lùi ít nhất một giờ")
	require.Equal(t, stepped, gaps[0].To)
}

// ghost là một luật không có trong kho.
func ghost() *dev1.Rule { return &dev1.Rule{RuleId: uuid.NewString(), ChangeSeq: 1} }
