package detectionengine_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// program trả matches với số thứ tự chương trình là vị trí của luật trong lô.
func program(t *testing.T, lot *ledger.Lot, rule uuid.UUID, matches []eventread.Match) []eventread.Match {
	t.Helper()
	for i, r := range lot.Rules {
		if r.ID == rule {
			for j := range matches {
				matches[j].Program = i
			}
			return matches
		}
	}
	require.FailNow(t, "luật không có trong lô")
	return nil
}

// TestCommitStoresMatchesAlertAndMark kiểm một lần ghi lưu đủ sổ khớp, bản tin và
// mốc mới, và luật Chạy thử không gửi gì.
func TestCommitStoresMatchesAlertAndMark(t *testing.T) {
	l := newLab(t, limits)
	alerting, trial := l.rule(t, spec{fields: []string{"src_endpoint.ip"}}), l.rule(t, spec{mode: "trial"})
	lot := l.claim(t, ledger.Filters)
	s := l.slice(t, lot)
	matches := program(t, lot, alerting, hits("192.0.2.10", 10, 13))
	matches[2].AgentID, matches[2].GroupID, matches[2].Hostname = agentID(2), groupB, "KT-02"
	matches[2].Observables = []alertcontract.Observable{{Name: "user.name", Type: alertcontract.ObservableUser, Value: "admin"}}
	matches = append(matches, program(t, lot, trial, hits("KT-01", 11, 16))...)
	require.NoError(t, l.Commit(t.Context(), lot, 1, s, eventread.Result{Matches: matches, Took: time.Second}))

	require.Equal(t, 3, l.number(t, `SELECT count(*) FROM rule_match WHERE rule_id = $1 AND scope = 'alert' AND alert_id IS NOT NULL AND rule_version = 1 AND entity = '192.0.2.10'`, alerting))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule_match WHERE rule_id = $1 AND agent_id = $2 AND group_id = $3 AND event_time = $4 AND event_expires_at = $4 + interval '7 days'`,
		alerting, agentID(2), groupB, mark.Add(12*time.Second)))
	require.Equal(t, 5, l.number(t, `SELECT count(*) FROM rule_match WHERE rule_id = $1 AND scope = 'trial' AND alert_id IS NULL`, trial))
	require.Equal(t, 3, l.number(t, `SELECT matches FROM rule_day WHERE rule_id = $1 AND scope = 'alert'`, alerting))
	require.Equal(t, 5, l.number(t, `SELECT matches FROM rule_day WHERE rule_id = $1 AND scope = 'trial'`, trial))
	require.Empty(t, l.messages(t, trial), "Chạy thử không gửi cảnh báo")

	window := time.Date(2026, 12, 19, 20, 0, 0, 0, time.UTC) // 03:00 ngày 20/12 giờ Việt Nam.
	got := l.messages(t, alerting)
	require.Len(t, got, 1)
	require.NotZero(t, got[0].OccurrenceID)
	require.WithinDuration(t, time.Now(), got[0].CreatedAt, time.Minute)
	evidence := func(n, agent int, group uuid.UUID) alertcontract.Evidence {
		at := mark.Add(time.Duration(n) * time.Second)
		return alertcontract.Evidence{EventID: eventID(n), AgentID: agentID(agent), GroupID: group, Time: at, ExpiresAt: at.Add(7 * 24 * time.Hour), Disposition: 15}
	}
	require.Equal(t, alertcontract.Message{
		OccurrenceID: got[0].OccurrenceID, CreatedAt: got[0].CreatedAt,
		AlertID: alertcontract.NewAlertID(alerting, window, "192.0.2.10"), Source: alertcontract.SourceRule,
		RuleID: alerting, RuleVersion: 1, Title: "Dò mật khẩu", Description: "Xem IP nguồn.", Attacks: []string{"T1110"}, Severity: 3, RiskScore: 60,
		EntityFields: []string{"src_endpoint.ip"}, EntityValue: "192.0.2.10",
		Count: 3, FirstSeen: mark.Add(10 * time.Second), LastSeen: mark.Add(12 * time.Second),
		Agents: []alertcontract.Agent{
			{ID: agentID(2), GroupID: groupB, Hostname: "KT-02", LastSeen: mark.Add(12 * time.Second)},
			{ID: agentID(1), GroupID: groupA, Hostname: "KT-01", LastSeen: mark.Add(11 * time.Second)},
		},
		Evidence: []alertcontract.Evidence{evidence(10, 1, groupA), evidence(12, 2, groupB), evidence(11, 1, groupA)}, // Mỗi bản cài một sự kiện trước.
		Observables: []alertcontract.Observable{
			{Name: "src_endpoint.ip", Type: alertcontract.ObservableIP, Value: "192.0.2.10"},
			{Name: "user.name", Type: alertcontract.ObservableUser, Value: "admin"},
		},
	}, got[0])

	require.Equal(t, mark, s.From.UTC())
	for _, id := range []uuid.UUID{alerting, trial} {
		task := l.live(t, id)
		require.Equal(t, s.To.UTC(), task.From)
		require.False(t, task.Held)
		require.LessOrEqual(t, task.Wait, time.Duration(0), "lát dài hết mức thì chạy tiếp ngay")
		require.Equal(t, 300, task.Slice, "không vượt lát dài nhất của luật đang chạy")
	}
}

// TestCommitWaitsForNextCycle kiểm luật đã đọc hết thì chờ tới giờ tròn chu kỳ, để
// các luật cùng chu kỳ đến hạn cùng lúc.
func TestCommitWaitsForNextCycle(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{every: 60})
	l.safeAt(mark.Add(90*time.Second + 999*time.Millisecond))
	s := l.step(t, ledger.Filters)
	require.Equal(t, mark.Add(90*time.Second), s.To)
	require.Equal(t, 0, l.number(t, `SELECT extract(epoch FROM next_run_at)::bigint % 60 FROM scan_task`))
	require.InDelta(t, 30, l.live(t, id).Wait.Seconds(), 31, "không quá một chu kỳ")
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM scan_task WHERE next_run_at > clock_timestamp()`))
}

// TestCommitCountsEachEventOnce kiểm đọc lại cùng sự kiện, dù ở lát khác hay ở bản
// khác, không làm tăng số lần.
func TestCommitCountsEachEventOnce(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	l.step(t, ledger.Filters, hits("KT-01", 0, 11)...)
	l.step(t, ledger.Filters, hits("KT-01", 0, 12)...) // 11 sự kiện cũ, 1 mới.
	require.Equal(t, 12, l.matched(t, id))
	require.Equal(t, 12, l.number(t, `SELECT matches FROM rule_day`))
	require.Equal(t, 11, l.sent(t, id), "phần mới chờ cooldown")
	require.Equal(t, 1, l.passCooldown(t))

	got := l.messages(t, id)
	require.Len(t, got, 2)
	require.False(t, got[0].Update)
	require.True(t, got[1].Update, "bản tin sau là cập nhật")
	require.Equal(t, got[0].AlertID, got[1].AlertID)
	require.EqualValues(t, 1, got[1].Count, "chỉ số lần mới, không phải tổng")
	require.Equal(t, mark.Add(11*time.Second), got[1].FirstSeen)
	require.Equal(t, []string{"edr.agent_id"}, got[1].EntityFields, "luật không khai trường gộp")

	l.step(t, ledger.Filters, hits("KT-01", 0, 12)...)
	require.Zero(t, l.passCooldown(t), "không có gì mới thì không có bản tin")
}

// counts trả giá trị các bộ đếm của sổ khớp, theo nhãn của từng dòng.
func (l *lab) counts(t *testing.T) map[string]float64 {
	t.Helper()
	registry := prometheus.NewRegistry()
	registry.MustRegister(l.Collectors()...)
	families, err := registry.Gather()
	require.NoError(t, err)
	out := map[string]float64{}
	for _, f := range families {
		for _, m := range f.GetMetric() {
			out[m.GetLabel()[0].GetValue()] = m.GetCounter().GetValue()
		}
	}
	return out
}

// TestCountersFollowTheLedger kiểm số đo chỉ tính kết quả thật sự mới và đã commit, và
// chỉ tính lỗi cho luật khi luật có lỗi.
func TestCountersFollowTheLedger(t *testing.T) {
	l := newLab(t, limits)
	l.rule(t, spec{})
	// Bộ đếm theo loại IoC cũng có mặt từ đầu; test này không đối chiếu IoC nên chúng đứng ở 0.
	withKinds := func(want map[string]float64) map[string]float64 {
		for _, kind := range ledger.IocKinds() {
			want[kind] = 0
		}
		return want
	}
	require.Equal(t, withKinds(map[string]float64{"alert": 0, "trial": 0}), l.counts(t), "có mặt từ đầu, để lần đầu tăng cũng thấy")
	l.step(t, ledger.Filters, hits("KT-01", 0, 3)...)
	l.step(t, ledger.Filters, hits("KT-01", 0, 5)...) // Ba sự kiện cũ, hai mới.
	require.Equal(t, withKinds(map[string]float64{"alert": 5, "trial": 0}), l.counts(t))

	lot := l.claim(t, ledger.Filters)
	stale := l.slice(t, lot)
	l.exec(t, `UPDATE scan_task SET claim_id = gen_random_uuid()`) // Bản khác đã nhận lại việc.
	require.NoError(t, l.Commit(t.Context(), lot, 1, stale, eventread.Result{Matches: hits("KT-01", 5, 9)}))
	require.Equal(t, withKinds(map[string]float64{"alert": 5, "trial": 0}), l.counts(t), "kết quả bị bỏ thì không đếm")

	l.exec(t, `UPDATE scan_task SET claim_id = NULL, claimed_until = NULL`)
	l.fail(t, ledger.Filters, errors.New("dial tcp: connection refused"))
	l.fail(t, ledger.Filters, eventread.ErrTooHeavy) // Chỉ chia nhỏ lát, chưa phải lỗi của luật.
	require.NotContains(t, l.counts(t), "CLICKHOUSE_53")
	l.fail(t, ledger.Filters, broken)
	require.Equal(t, withKinds(map[string]float64{"alert": 5, "trial": 0, "CLICKHOUSE_53": 1}), l.counts(t))
}

// TestCommitSkipsRowsAnotherInstanceJustStored kiểm hai bản cùng ghi một sự kiện,
// ví dụ quét thường và quét bù: bản tới sau không cộng nó vào cảnh báo lần nữa.
func TestCommitSkipsRowsAnotherInstanceJustStored(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	lot := l.claim(t, ledger.Filters)
	s := l.slice(t, lot)
	event := eventID(1)
	// Dòng này chưa commit nên lúc loại dòng cũ chưa thấy; lúc chèn thì phải chờ nó.
	release := l.lock(t, `INSERT INTO rule_match (rule_id, scope, event_id, rule_version, entity, agent_id, group_id, event_time, event_expires_at)
		VALUES ($1, 'alert', $2, 1, 'KT-01', $3, $4, $5, $5)`, id, event[:], agentID(1), groupA, mark)
	done := make(chan error, 1)
	go func() { done <- l.Commit(t.Context(), lot, 1, s, eventread.Result{Matches: hits("KT-01", 0, 3)}) }()
	release(1)
	require.NoError(t, <-done)
	require.Equal(t, 3, l.matched(t, id))
	require.Equal(t, 2, l.sent(t, id))
	require.Equal(t, 2, l.number(t, `SELECT stored_count FROM alert_group`))
	require.Equal(t, 2, l.number(t, `SELECT matches FROM rule_day`))
}

// TestFailedCommitWritesNothing kiểm lỗi ở bước cuối cùng thì mọi bước trước cũng
// bị bỏ: mốc không dời khi kết quả chưa lưu, và ngược lại.
func TestFailedCommitWritesNothing(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	l.exec(t, `CREATE FUNCTION refuse() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.scan_from <> OLD.scan_from THEN RAISE 'dừng ở bước dời mốc'; END IF; RETURN NEW; END $$`)
	l.exec(t, `CREATE TRIGGER refuse BEFORE UPDATE ON scan_task FOR EACH ROW EXECUTE FUNCTION refuse()`)
	lot := l.claim(t, ledger.Filters)
	s := l.slice(t, lot)
	require.ErrorContains(t, l.Commit(t.Context(), lot, 1, s, eventread.Result{Matches: hits("KT-01", 0, 5)}), "dời mốc")
	require.Zero(t, l.matched(t, id))
	require.Zero(t, l.number(t, `SELECT (SELECT count(*) FROM alert_group) + (SELECT count(*) FROM alert_outbox) + (SELECT count(*) FROM rule_day)`))
	require.Equal(t, mark, l.live(t, id).From)

	l.exec(t, `DROP TRIGGER refuse ON scan_task`)
	require.NoError(t, l.Commit(t.Context(), lot, 1, s, eventread.Result{Matches: hits("KT-01", 0, 5)}), "thẻ vẫn còn nên ghi lại được")
	require.Equal(t, 5, l.sent(t, id))
}

// TestCommitDropsRuleChangedMidway kiểm luật bị sửa trong lúc đọc: chỉ kết quả của
// luật đó bị bỏ, và nó được chạy lại ngay bằng nội dung mới.
func TestCommitDropsRuleChangedMidway(t *testing.T) {
	l := newLab(t, limits)
	kept, changed := l.rule(t, spec{every: 3600}), l.rule(t, spec{every: 3600})
	lot := l.claim(t, ledger.Filters)
	s := l.slice(t, lot)
	l.exec(t, `UPDATE rule SET change_seq = change_seq + 1 WHERE rule_id = $1`, changed)
	matches := append(program(t, lot, kept, hits("KT-01", 0, 4)), program(t, lot, changed, hits("KT-01", 0, 4))...)
	require.NoError(t, l.Commit(t.Context(), lot, 1, s, eventread.Result{Matches: matches}))

	require.Equal(t, 4, l.sent(t, kept))
	require.Zero(t, l.matched(t, changed))
	task := l.live(t, changed)
	require.Equal(t, mark, task.From, "mốc giữ nguyên")
	require.False(t, task.Held, "việc phải được trả, nếu không luật đứng yên 2 phút sau mỗi lần sửa")
	require.LessOrEqual(t, task.Wait, time.Duration(0))
}

// TestCommitAfterLosingClaimWritesNothing kiểm bản giữ việc quá hạn không ghi được
// gì sau khi bản khác đã nhận, và không trả nhầm thẻ của bản đó.
func TestCommitAfterLosingClaimWritesNothing(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	slow := l.claim(t, ledger.Filters)
	s := l.slice(t, slow)
	l.exec(t, `UPDATE scan_task SET claimed_until = clock_timestamp() - interval '1 second'`)
	quick := l.claim(t, ledger.Filters)

	require.NoError(t, l.Commit(t.Context(), slow, 1, s, eventread.Result{Matches: hits("KT-01", 0, 5)}))
	require.NoError(t, l.Fail(t.Context(), slow, s, eventread.ErrTooHeavy))
	require.Zero(t, l.matched(t, id))
	task := l.live(t, id)
	require.True(t, task.Held, "thẻ của bản thứ hai phải còn")
	require.Equal(t, mark, task.From)
	require.Equal(t, 300, task.Slice)

	require.NoError(t, l.Commit(t.Context(), quick, 1, s, eventread.Result{Matches: hits("KT-01", 0, 5)}))
	require.Equal(t, 5, l.sent(t, id))
}

// TestCommitRefusesResultsReadWithOldHolds kiểm kết quả đọc bằng phạm vi chặn cũ
// bị từ chối cả lô. Nhận nó thì mốc nhảy qua phần vừa gỡ và không ai quét nữa.
func TestCommitRefusesResultsReadWithOldHolds(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	seq := l.sync(t, blocked(t, [2]int64{1, 10}))
	lot := l.claim(t, ledger.Filters)
	s := l.slice(t, lot)
	l.sync(t, eventread.Holds{})

	err := l.Commit(t.Context(), lot, seq, s, eventread.Result{Matches: hits("KT-01", 0, 5)})
	require.ErrorIs(t, err, ledger.ErrHoldsChanged)
	require.False(t, ledger.Transient(err))
	require.Zero(t, l.matched(t, id))
	require.NoError(t, l.Fail(t.Context(), lot, s, err))
	task := l.live(t, id)
	require.Equal(t, mark, task.From)
	require.Zero(t, task.Failures, "không phải lỗi của luật")
	require.False(t, task.Held)
	require.LessOrEqual(t, task.Wait, time.Duration(0))
}

// TestCommitHoldsOffChanges kiểm phạm vi chặn và nội dung luật không đổi được giữa
// một lần ghi. Phần vừa gỡ chặn phải tính tới mốc mà lần ghi đó đặt: thiếu khoá
// thì đoạn từ mốc cũ tới mốc mới được đọc bằng phạm vi cũ và không ai quét lại.
func TestCommitHoldsOffChanges(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	l.step(t, ledger.Filters)
	seq := l.sync(t, blocked(t, [2]int64{1, 10}))
	lot := l.claim(t, ledger.Filters)
	s := l.slice(t, lot)
	event := eventID(1)
	// Dòng chưa commit này giữ Commit đứng ở bước ghi sổ khớp, sau khi đã khoá.
	release := l.lock(t, `INSERT INTO rule_match (rule_id, scope, event_id, rule_version, entity, agent_id, group_id, event_time, event_expires_at)
		VALUES ($1, 'alert', $2, 1, 'KT-01', $3, $4, $5, $5)`, id, event[:], agentID(1), groupA, mark)
	var (
		running sync.WaitGroup
		errs    [3]error
	)
	running.Go(func() {
		errs[0] = l.Commit(t.Context(), lot, seq, s, eventread.Result{Matches: hits("KT-01", 1, 2)})
	})
	l.waiting(t, 1)
	running.Go(func() {
		_, _, errs[1] = l.SyncHolds(t.Context(), func(context.Context) (eventread.Holds, error) { return eventread.Holds{}, nil })
	})
	running.Go(func() {
		_, errs[2] = l.runtime.ExecContext(t.Context(), `UPDATE rule SET change_seq = change_seq + 1 WHERE rule_id = $1`, id)
	})
	release(3) // Bên gỡ chặn và bên sửa luật đều phải đứng chờ lần ghi.
	running.Wait()
	require.NoError(t, errors.Join(errs[:]...))
	gaps := l.tasks(t, id, "gap")
	require.Len(t, gaps, 1)
	require.Equal(t, s.To.UTC(), l.live(t, id).From)
	require.Equal(t, s.To.UTC(), gaps[0].To, "khoảng vừa gỡ phải tới mốc mới")
}

// TestAbandonedTransactionReleasesLocks kiểm mọi giao dịch của sổ khớp có hạn im
// lặng, để máy mất điện giữa giao dịch không giữ khoá suốt 2 giờ. Hạn là thiết lập
// của phiên nên bên ngoài không đọc được; một trigger ghi lại giá trị nó thấy.
func TestAbandonedTransactionReleasesLocks(t *testing.T) {
	l := newLab(t, limits)
	l.rule(t, spec{cooldown: 1})
	l.exec(t, `CREATE TABLE seen (source text, idle text)`)
	l.exec(t, `CREATE FUNCTION note() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER AS
		$$ BEGIN INSERT INTO seen VALUES (TG_TABLE_NAME, current_setting('idle_in_transaction_session_timeout')); RETURN NEW; END $$`)
	for _, table := range []string{"rule_match", "hold_snapshot", "alert_group"} {
		l.exec(t, `CREATE TRIGGER note BEFORE INSERT OR UPDATE ON `+table+` FOR EACH ROW EXECUTE FUNCTION note()`)
	}
	l.step(t, ledger.Filters, hit("KT-01", 1))
	l.sync(t, blocked(t, [2]int64{1, 10}))
	require.Equal(t, 3, l.number(t, `SELECT count(DISTINCT source) FROM seen WHERE idle = '30s'`))
	require.Zero(t, l.number(t, `SELECT count(*) FROM seen WHERE idle <> '30s'`))
}

// TestAttackerTextCannotBlockCommit kiểm tên tài khoản hay tên Máy chứa ký tự mà
// PostgreSQL từ chối không làm mất cả lát.
func TestAttackerTextCannotBlockCommit(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{fields: []string{"user.name"}})
	long := strings.Repeat("đ", 3000)
	matches := []eventread.Match{hit("a\x00b", 1), hit("\xff\xfe", 2), hit(long+"1", 3), hit(long+"2", 4), hit("", 5)}
	matches[0].Hostname = "KT\x00\xff"
	matches[0].Observables[0].Value = "x\x00"
	l.step(t, ledger.Filters, matches...)
	require.Equal(t, 5, l.matched(t, id))
	got := l.messages(t, id)
	require.Len(t, got, 5, "hai tên dài chỉ khác nhau ở đuôi vẫn là hai cảnh báo")
	entities := map[alertcontract.AlertID]string{}
	for _, m := range got {
		entities[m.AlertID] = m.EntityValue
	}
	window := time.Date(2026, 12, 19, 20, 0, 0, 0, time.UTC)
	require.Equal(t, "a\uFFFDb", entities[alertcontract.NewAlertID(id, window, "a\x00b")], "ID tính từ giá trị gốc, chỉ phần hiển thị bị thay")
	require.Equal(t, long[:2*alertcontract.MaxEntityValue], entities[alertcontract.NewAlertID(id, window, long+"2")])
}

// TestLimitPerAlert kiểm trần kết quả của một cảnh báo: không lưu thêm, nhưng SOC
// vẫn biết tấn công còn tiếp diễn và Máy nào vừa bị chạm tới.
func TestLimitPerAlert(t *testing.T) {
	opts := limits
	opts.AlertMatches = 30
	l := newLab(t, opts)
	id := l.rule(t, spec{severity: fromEvent})
	l.step(t, ledger.Filters, hits("KT-01", 0, 25)...)
	l.step(t, ledger.Filters, hits("KT-01", 25, 50)...)
	require.Equal(t, 30, l.matched(t, id))
	require.Equal(t, 30, l.number(t, `SELECT stored_count FROM alert_group WHERE partial`))
	l.passCooldown(t)

	late := hits("KT-01", 100, 110)
	late[9].AgentID, late[9].GroupID, late[9].Hostname, late[9].Severity = agentID(2), groupB, "KT-02", 5
	l.step(t, ledger.Filters, late...)
	l.passCooldown(t)
	require.Equal(t, 30, l.matched(t, id))
	got := l.messages(t, id)
	require.Len(t, got, 3)
	require.False(t, got[0].Partial)
	require.True(t, got[1].Partial)
	last := got[2]
	require.Zero(t, last.Count)
	require.True(t, last.Partial)
	require.Equal(t, mark.Add(109*time.Second), last.LastSeen)
	require.Equal(t, last.LastSeen, last.FirstSeen)
	require.Equal(t, 5, last.Severity, "tấn công nặng lên sau khi chạm trần thì SOC phải thấy")
	require.Len(t, last.Agents, 2, "người phụ trách nhóm B phải thấy Máy của mình")
	require.Empty(t, last.Evidence)
	require.Equal(t, 30, l.sent(t, id))
}

// TestOldRowsDoNotUseUpLimit kiểm quét lại một đoạn thì các dòng đã có không chiếm
// chỗ của dòng mới dưới trần.
func TestOldRowsDoNotUseUpLimit(t *testing.T) {
	opts := limits
	opts.AlertMatches = 30
	l := newLab(t, opts)
	id := l.rule(t, spec{})
	l.step(t, ledger.Filters, hits("KT-01", 0, 27)...)
	l.step(t, ledger.Filters, hits("KT-01", 0, 29)...)
	require.Equal(t, 29, l.matched(t, id))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM alert_group WHERE stored_count = 29 AND NOT partial`))
}

// TestDailyLimits kiểm luật quá ồn: hết ngân sách ngày thì thực thể mới vẫn có
// cảnh báo, chạm trần cuối thì cả đoạn thành một khoảng trống nối liền.
func TestDailyLimits(t *testing.T) {
	opts := limits
	opts.DailyMatches = 40
	l := newLab(t, opts)
	id := l.rule(t, spec{})
	l.step(t, ledger.Filters, hits("ồn", 0, 40)...)
	l.step(t, ledger.Filters, append(hits("mới", 100, 125), hits("ồn", 200, 210)...)...)
	require.Equal(t, 20, l.number(t, `SELECT stored_count FROM alert_group WHERE entity = 'mới' AND partial`), "thực thể mới còn 20 chỗ")
	require.Equal(t, 40, l.number(t, `SELECT stored_count FROM alert_group WHERE entity = 'ồn' AND partial`), "thực thể ồn không được thêm")
	require.Empty(t, l.tasks(t, id, "gap"))

	first := l.step(t, ledger.Filters, append(hits("a", 300, 315), hits("b", 400, 415)...)...) // Tới 80 thì hết trần ngày, giữa lát này.
	require.Equal(t, 80, l.matched(t, id))
	l.step(t, ledger.Filters)                                       // Lát không có kết quả nào.
	last := l.step(t, ledger.Filters, hits("mới nữa", 500, 501)...) // Không lưu nữa.
	require.Equal(t, 80, l.matched(t, id))
	gaps := l.tasks(t, id, "gap")
	require.Len(t, gaps, 1, "lát rỗng ở giữa không được làm đứt khoảng trống")
	require.Equal(t, "overflow", gaps[0].Reason)
	require.Equal(t, "waiting", gaps[0].State)
	require.Equal(t, first.From.UTC(), gaps[0].From)
	require.Equal(t, last.To.UTC(), gaps[0].To)
	require.Equal(t, last.To.UTC(), l.live(t, id).From, "mốc vẫn đi tiếp")
}

// TestDailyLimitsResetAtGroupStart kiểm số đếm của trần ngày về 0 đúng giờ bắt đầu
// ngày phát hiện, không phải lúc 00:00 UTC (07:00 giờ Việt Nam).
//
// Ngày được tính theo đồng hồ PostgreSQL nên test không chỉnh được giờ hiện tại.
// Thay vào đó test dời giờ bắt đầu ngày: đặt sau hiện tại 1 giờ thì lần ghi thuộc
// ngày cũ, đặt trước hiện tại 1 giờ thì ngày mới đã sang. Giữa hai lần ghi không có
// nửa đêm UTC nào, nên cách tính theo ngày UTC sẽ giữ nguyên số đếm và test đỏ.
func TestDailyLimitsResetAtGroupStart(t *testing.T) {
	opts := limits
	opts.DailyMatches = 10 // Trần cuối là 20.
	l := newLab(t, opts)
	id := l.rule(t, spec{})
	sinceMidnight := time.Duration(l.number(t, `SELECT extract(epoch FROM (now() AT TIME ZONE 'UTC')::time)::int`)) * time.Second
	startAt := func(start time.Duration) {
		opts.GroupStart = start
		l.Ledger = ledger.New(l.runtime, opts)
	}

	startAt(sinceMidnight + time.Hour) // Như 02:00 giờ Việt Nam: một giờ nữa mới sang ngày.
	l.step(t, ledger.Filters, hits("KT-01", 0, 20)...)
	l.step(t, ledger.Filters, hits("KT-01", 20, 25)...)
	require.Equal(t, 20, l.matched(t, id), "đã hết trần cuối của ngày cũ")

	startAt(sinceMidnight - time.Hour) // Như 04:00 giờ Việt Nam: ngày mới bắt đầu được một giờ.
	l.step(t, ledger.Filters, hits("KT-02", 100, 105)...)
	require.Equal(t, 25, l.matched(t, id), "sang ngày phát hiện mới thì luật lại được lưu")
}

// TestNoisyRuleGivesFullAlertsAgainOnTheNextDay kiểm trần đầu của ngày (20 kết quả
// mỗi cảnh báo khi luật đã ồn) cũng về 0 lúc sang ngày phát hiện mới, không chỉ trần
// cuối. Cách dời giờ bắt đầu ngày như TestDailyLimitsResetAtGroupStart.
func TestNoisyRuleGivesFullAlertsAgainOnTheNextDay(t *testing.T) {
	opts := limits
	opts.DailyMatches = 40
	l := newLab(t, opts)
	id := l.rule(t, spec{})
	sinceMidnight := time.Duration(l.number(t, `SELECT extract(epoch FROM (now() AT TIME ZONE 'UTC')::time)::int`)) * time.Second
	startAt := func(start time.Duration) {
		opts.GroupStart = start
		l.Ledger = ledger.New(l.runtime, opts)
	}
	stored := func(entity string) int {
		return l.number(t, `SELECT stored_count FROM alert_group WHERE rule_id = $1 AND entity = $2`, id, entity)
	}

	startAt(sinceMidnight + time.Hour)
	l.step(t, ledger.Filters, hits("ồn", 0, 40)...)
	l.step(t, ledger.Filters, hits("tối", 100, 125)...)
	require.Equal(t, 20, stored("tối"), "luật đã ồn trong ngày")

	startAt(sinceMidnight - time.Hour)
	l.step(t, ledger.Filters, hits("sáng", 200, 225)...)
	require.Equal(t, 25, stored("sáng"), "ngày mới: cảnh báo lại được lưu đủ")
}

// TestNewMachineStillAlertsAfterFiftyThousandMatches kiểm ở đúng trần mặc định: luật
// đã lưu 50.000 kết quả trong ngày thì Máy bị tấn công sau đó vẫn hiện ra, cả khi nó
// mở cảnh báo mới lẫn khi nó nhập vào cảnh báo đã đầy.
func TestNewMachineStillAlertsAfterFiftyThousandMatches(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	const perAlert = 1000
	for n := 0; n < limits.DailyMatches; n += 5 * perAlert { // 50 cảnh báo đầy, mỗi lát 5.000 kết quả (mức M).
		var found []eventread.Match
		for alert := range 5 {
			first := n + alert*perAlert
			found = append(found, hits(fmt.Sprintf("thực thể %d", first/perAlert), first, first+perAlert)...)
		}
		l.step(t, ledger.Filters, found...)
	}
	require.Equal(t, limits.DailyMatches, l.number(t, `SELECT matches FROM rule_day`))
	l.passCooldown(t)

	fresh := hits("KT-02", 60000, 60025) // Máy mới, cảnh báo mới.
	joining := hit("thực thể 0", 61000)  // Máy mới khác, vào cảnh báo đã đầy 1.000.
	for i := range fresh {
		fresh[i].AgentID, fresh[i].Hostname = agentID(2), "KT-02"
	}
	joining.AgentID, joining.Hostname = agentID(3), "KT-03"
	before := len(l.messages(t, id))
	l.step(t, ledger.Filters, append(fresh, joining)...)
	l.passCooldown(t)

	require.Equal(t, noisyPerAlert, l.number(t, `SELECT stored_count FROM alert_group WHERE entity = 'KT-02' AND partial`))
	var seen []uuid.UUID
	for _, m := range l.messages(t, id)[before:] {
		for _, a := range m.Agents {
			seen = append(seen, a.ID)
		}
	}
	require.ElementsMatch(t, []uuid.UUID{agentID(2), agentID(3)}, seen)
	require.Empty(t, l.tasks(t, id, "gap"), "chưa tới trần cuối nên chưa có khoảng trống")
}

// noisyPerAlert là trần mỗi cảnh báo khi luật đã ồn (LLD 06.16 mục 4.2).
const noisyPerAlert = 20

// TestTrialHasOnlyTheFinalLimit kiểm Chạy thử không bị trần mỗi cảnh báo hay ngân
// sách ngày, vì nó không tạo cảnh báo.
func TestTrialHasOnlyTheFinalLimit(t *testing.T) {
	opts := limits
	opts.AlertMatches, opts.DailyMatches = 10, 20
	l := newLab(t, opts)
	id := l.rule(t, spec{mode: "trial"})
	l.step(t, ledger.Filters, hits("KT-01", 0, 35)...)
	require.Equal(t, 35, l.matched(t, id))
	l.step(t, ledger.Filters, hits("KT-01", 35, 60)...)
	require.Equal(t, 40, l.matched(t, id))
	require.Len(t, l.tasks(t, id, "gap"), 1)
}

// TestCompactSlicesLeaveOneGap kiểm đọc gọn: cảnh báo ghi rõ là chưa đủ, và các lát
// liền nhau nối thành một khoảng trống chờ người quyết.
func TestCompactSlicesLeaveOneGap(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	compact := func(i int) {
		lot := l.claim(t, ledger.Filters)
		s := l.slice(t, lot)
		s.Compact = true
		require.NoError(t, l.Commit(t.Context(), lot, 1, s, eventread.Result{Matches: hits("KT-01", i*5, i*5+5)}))
	}
	for i := range 5 {
		compact(i)
	}
	require.True(t, l.messages(t, id)[0].Partial)
	require.Equal(t, 25, l.matched(t, id))
	gaps := l.tasks(t, id, "gap")
	require.Len(t, gaps, 1)
	require.Equal(t, task{State: "waiting", Reason: "overflow", From: mark, To: mark.Add(25 * time.Minute), Slice: 300, Wait: gaps[0].Wait}, gaps[0])

	l.step(t, ledger.Filters) // Một lát đọc đủ ở giữa.
	compact(5)
	gaps = l.tasks(t, id, "gap")
	require.Len(t, gaps, 2, "không nối qua đoạn đã quét đủ")
	require.Equal(t, mark.Add(25*time.Minute), gaps[0].To)
	require.Equal(t, mark.Add(30*time.Minute), gaps[1].From)
}

// TestTooManyMatchesHalvesOnlyThatRule kiểm luật khớp quá nhiều ở lại và giảm nửa
// lát, các luật khác trong lô vẫn đi tiếp.
func TestTooManyMatchesHalvesOnlyThatRule(t *testing.T) {
	l := newLab(t, limits)
	good, noisy := l.rule(t, spec{}), l.rule(t, spec{})
	lot := l.claim(t, ledger.Filters)
	s := l.slice(t, lot)
	noisyAt := program(t, lot, noisy, hits("KT-01", 0, 1))[0].Program
	require.NoError(t, l.Commit(t.Context(), lot, 1, s, eventread.Result{Matches: program(t, lot, good, hits("KT-01", 0, 3)), TooMany: []int{noisyAt}}))
	require.Equal(t, s.To.UTC(), l.live(t, good).From)
	require.Equal(t, 3, l.sent(t, good))
	task := l.live(t, noisy)
	require.Equal(t, mark, task.From)
	require.Equal(t, 150, task.Slice)
	require.Zero(t, task.Failures)
	require.False(t, task.Held)

	// Lát 1 giây vẫn quá nhiều: hết cách chia, tính là một lần lỗi.
	l.exec(t, `UPDATE scan_task SET slice_seconds = 1 WHERE rule_id = $1`, noisy)
	l.exec(t, `UPDATE scan_task SET state = 'stopped' WHERE rule_id = $1`, good)
	lot = l.claim(t, ledger.Filters)
	require.NoError(t, l.Commit(t.Context(), lot, 1, l.slice(t, lot), eventread.Result{TooMany: []int{0}}))
	task = l.live(t, noisy)
	require.Equal(t, 1, task.Slice)
	require.Equal(t, 1, task.Failures)
	require.Equal(t, "TOO_MANY", task.LastError)
}

// TestQuickReadsGrowSlice kiểm lát tăng đôi trở lại khi kho đọc nhanh, và giữ
// nguyên khi đọc chậm hoặc đọc gọn.
func TestQuickReadsGrowSlice(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	l.exec(t, `UPDATE scan_task SET slice_seconds = 100`)
	for _, step := range []struct {
		took    time.Duration
		compact bool
		want    int
	}{{6 * time.Second, false, 100}, {time.Second, true, 100}, {time.Second, false, 200}, {time.Second, false, 300}} {
		lot := l.claim(t, ledger.Filters)
		s := l.slice(t, lot)
		s.Compact = step.compact
		require.NoError(t, l.Commit(t.Context(), lot, 1, s, eventread.Result{Took: step.took}))
		require.Equal(t, step.want, l.live(t, id).Slice)
	}
}

// TestEmptySliceOnlyReturnsTheTask kiểm lát chưa có gì để đọc: trả việc, hẹn giờ,
// không đổi gì khác. Xoá số lần lỗi ở đây thì luật hỏng quay lại lô sau mỗi nhịp.
func TestEmptySliceOnlyReturnsTheTask(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{every: 60})
	l.exec(t, `UPDATE scan_task SET failures = 3, last_error = 'CLICKHOUSE_53', slice_seconds = 100`)
	l.safeAt(mark.Add(400 * time.Millisecond))
	require.True(t, l.step(t, ledger.Filters).Empty())
	got := l.live(t, id)
	require.Equal(t, task{State: "active", From: mark, To: mark, Slice: 100, Failures: 3, LastError: "CLICKHOUSE_53", Wait: got.Wait}, got)
	require.Positive(t, got.Wait)
}

// TestGapIsScannedToItsEnd kiểm quét bù: dùng chung sổ khớp, có trần riêng, phần
// chưa đủ thành khoảng trống mới mang theo phạm vi vừa gỡ, và chỉ xong khi tới cuối.
func TestGapIsScannedToItsEnd(t *testing.T) {
	opts := limits
	opts.DailyMatches = 20
	l := newLab(t, opts)
	id := l.rule(t, spec{})
	l.step(t, ledger.Filters, hits("KT-01", 0, 3)...)
	l.step(t, ledger.Filters)
	l.step(t, ledger.Filters) // Mốc ở phút 15.
	l.sync(t, blocked(t, [2]int64{1, 10}))
	l.sync(t, eventread.Holds{})
	end := mark.Add(15 * time.Minute)

	lot := l.claim(t, ledger.Backfill)
	s := l.slice(t, lot)
	require.Equal(t, end, s.Until.UTC(), "ngữ cảnh tới mốc lúc gỡ chặn, không phải tới cuối lát")
	require.True(t, s.Only.Equal(blocked(t, [2]int64{1, 10})))
	s.To = s.From.Add(5 * time.Minute)
	matches := append(hits("KT-02", 0, 23), hits("KT-03", 100, 112)...) // 3 dòng đã có, 32 dòng mới.
	require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), s, eventread.Result{Matches: matches}))
	require.Equal(t, 35, l.matched(t, id))
	require.Equal(t, 3, l.number(t, `SELECT matches FROM rule_day`), "quét bù không ăn vào trần ngày của luật")
	require.Equal(t, 32, l.tasks(t, id, "gap")[0].Matches)

	s = l.step(t, ledger.Backfill, hits("KT-04", 200, 220)...) // Tới 40 thì chạm trần riêng.
	require.Equal(t, 43, l.matched(t, id))
	gaps := l.tasks(t, id, "gap")
	require.Len(t, gaps, 2)
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM scan_task WHERE reason = 'overflow' AND state = 'waiting' AND scan_from = $1 AND scan_to = $2
		AND context_to = $3 AND only_ranges = (SELECT only_ranges FROM scan_task WHERE reason = 'released')`, s.From, s.To, end))
	for l.number(t, `SELECT count(*) FROM scan_task WHERE reason = 'released' AND state = 'active'`) > 0 {
		s = l.step(t, ledger.Backfill)
	}
	require.Equal(t, end, s.To.UTC())
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM scan_task WHERE reason = 'released' AND state = 'done' AND finished_at IS NOT NULL AND scan_from = scan_to`))
	l.step(t, ledger.Filters, hits("KT-05", 300, 305)...)
	require.Equal(t, 48, l.matched(t, id), "luật đang chạy vẫn ghi được")
}

// TestGapBeingScannedIsNotExtended kiểm khoảng trống mà một bản đang quét không bị
// kéo dài: bản đó có thể báo xong cả phần nó chưa đọc.
func TestGapBeingScannedIsNotExtended(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	compact := func() {
		lot := l.claim(t, ledger.Filters)
		s := l.slice(t, lot)
		s.Compact = true
		require.NoError(t, l.Commit(t.Context(), lot, 1, s, eventread.Result{}))
	}
	compact()
	l.exec(t, `UPDATE scan_task SET claim_id = gen_random_uuid(), claimed_until = clock_timestamp() + interval '1 minute' WHERE kind = 'gap'`)
	compact()
	compact()
	gaps := l.tasks(t, id, "gap")
	require.Len(t, gaps, 2)
	require.Equal(t, mark.Add(5*time.Minute), gaps[0].To)
	require.Equal(t, mark.Add(15*time.Minute), gaps[1].To, "lát sau nối vào dòng chưa ai giữ")
}

// TestRuntimeRoleCannotRewriteHistory kiểm role của dịch vụ không sửa được thứ đã
// ghi, kể cả khi mã có lỗi hoặc mật khẩu của nó bị lộ.
func TestRuntimeRoleCannotRewriteHistory(t *testing.T) {
	l := newLab(t, limits)
	l.rule(t, spec{})
	l.step(t, ledger.Filters, hits("KT-01", 0, 1)...)
	for _, query := range []string{
		`UPDATE rule_version SET query = 'x'`, `DELETE FROM rule_version`, `DELETE FROM rule`, `UPDATE rule_match SET entity = 'x'`,
		`UPDATE alert_outbox SET payload = 'x'`, `UPDATE audit_events SET action = 'x'`, `DELETE FROM audit_events`, `DROP TABLE rule_match`,
	} {
		_, err := l.runtime.ExecContext(t.Context(), query)
		require.ErrorContains(t, err, "42501", query)
	}
}
