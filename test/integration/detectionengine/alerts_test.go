package detectionengine_test

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// at trả hit phát sinh lúc giờ at thay vì n giây sau mark.
func at(entity string, n int, at time.Time) eventread.Match {
	m := hit(entity, n)
	m.Time = at
	return m
}

// TestAlertWindow kiểm ranh giới cửa sổ gộp ở 03:00 giờ Việt Nam.
func TestAlertWindow(t *testing.T) {
	boundary := time.Date(2026, 12, 20, 20, 0, 0, 0, time.UTC) // 03:00 ngày 21/12 giờ Việt Nam.
	before, after := boundary.Add(-time.Minute), boundary
	tests := []struct {
		name     string
		groupLen int
		steps    [][]eventread.Match
		alerts   int
	}{
		{"hai bên ranh giới, hai lát", 86400, [][]eventread.Match{{at("a", 1, before)}, {at("a", 2, after)}}, 2},
		// Một lát quét bù dài tới 6 giờ, nên cửa sổ tính theo giờ của từng sự kiện: tính theo
		// cả lát thì tấn công hôm qua chỉ làm tăng số lần của cảnh báo hôm nay.
		{"hai bên ranh giới, cùng một lát", 86400, [][]eventread.Match{{at("a", 1, before), at("a", 2, after)}}, 2},
		{"ba cửa sổ 1 giờ trong một lát", 3600, [][]eventread.Match{{at("a", 1, after), at("a", 2, after.Add(time.Hour)), at("a", 3, after.Add(2*time.Hour))}}, 3},
		{"cách nhau gần một ngày trong một cửa sổ", 86400, [][]eventread.Match{{at("a", 1, after)}, {at("a", 2, after.Add(24*time.Hour-time.Minute))}}, 1},
		{"cửa sổ 1 giờ", 3600, [][]eventread.Match{{at("a", 1, after)}, {at("a", 2, after.Add(time.Hour))}}, 2},
		{"hai thực thể", 86400, [][]eventread.Match{{at("a", 1, after), at("b", 2, after)}}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t, limits)
			id := l.rule(t, spec{groupLen: tt.groupLen})
			for _, matches := range tt.steps {
				l.step(t, ledger.Filters, matches...)
			}
			l.passCooldown(t)
			distinct := map[alertcontract.AlertID]bool{}
			for _, m := range l.messages(t, id) {
				distinct[m.AlertID] = true
			}
			require.Len(t, distinct, tt.alerts)
			require.Equal(t, l.matched(t, id), l.sent(t, id))
		})
	}
}

// TestRulePerEvent kiểm luật "mỗi sự kiện một cảnh báo".
func TestRulePerEvent(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{perEvent: true, fields: []string{"user.name"}})
	l.step(t, ledger.Filters, hits("admin", 1, 4)...)
	got := l.messages(t, id)
	require.Len(t, got, 3)
	entities := map[string]bool{}
	for _, m := range got {
		require.Equal(t, []string{"edr.event_id"}, m.EntityFields)
		require.Equal(t, m.Evidence[0].EventID.String(), m.EntityValue)
		entities[m.EntityValue] = true
	}
	require.Len(t, entities, 3)
}

// TestForwardedEndpointAlert kiểm luật đi kèm server chuyển thẳng cảnh báo tại
// máy: nguồn là endpoint và mức độ theo sự kiện.
func TestForwardedEndpointAlert(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{id: ledger.DeviceAlertRuleID, source: "system", severity: fromEvent})
	matches := hits("KT-01", 0, 3)
	matches[0].Severity, matches[1].Severity, matches[2].Severity = 1, 4, 0
	l.step(t, ledger.Filters, matches...)
	got := l.messages(t, id)
	require.Len(t, got, 1)
	require.Equal(t, alertcontract.SourceEndpoint, got[0].Source)
	require.Equal(t, 4, got[0].Severity, "mức cao nhất của các sự kiện mới")
	require.EqualValues(t, 3, got[0].Count)

	// Bản tin sau chỉ nói về phần mới, không mang lại phần đã gửi.
	later := hit("KT-01", 50)
	later.AgentID, later.GroupID, later.Hostname, later.Severity, later.Observables = agentID(2), groupB, "KT-02", 2, nil
	l.step(t, ledger.Filters, later)
	l.passCooldown(t)
	got = l.messages(t, id)
	require.Len(t, got, 2)
	require.Equal(t, 2, got[1].Severity)
	require.Equal(t, []alertcontract.Agent{{ID: agentID(2), GroupID: groupB, Hostname: "KT-02", LastSeen: later.Time}}, got[1].Agents)
	require.Len(t, got[1].Evidence, 1)
	require.Empty(t, got[1].Observables)
	require.Equal(t, later.Time, got[1].FirstSeen)
}

// TestPendingPartAddsUp kiểm phần chờ cooldown cộng qua nhiều lần ghi: giờ, bằng
// chứng của nhiều Máy, bản cài ở nhiều nhóm, và nội dung theo phiên bản mới nhất.
func TestPendingPartAddsUp(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{fields: []string{"src_endpoint.ip"}})
	l.step(t, ledger.Filters, hit("ip", 0))
	l.step(t, ledger.Filters, hits("ip", 100, 130)...) // 30 sự kiện của một Máy, nhiều hơn 20 chỗ làm bằng chứng.
	l.exec(t, `INSERT INTO rule_version SELECT rule_id, 2, language, query, every_seconds, window_seconds, group_by, entity_fields, group_seconds, cooldown_seconds, 5, 90, attack, 'Bản 2.', created_by FROM rule_version`)
	l.exec(t, `UPDATE rule SET version = 2, change_seq = change_seq + 1`)
	var more []eventread.Match
	for n := 2; n < 5; n++ {
		m := hit("ip", 40+n)
		m.AgentID, m.GroupID, m.Hostname = agentID(n), groupB, fmt.Sprintf("KT-0%d", n)
		m.Observables = []alertcontract.Observable{{Name: "user.name", Type: alertcontract.ObservableUser, Value: fmt.Sprint("u", n)}}
		more = append(more, m)
	}
	l.step(t, ledger.Filters, more...)
	require.Len(t, l.messages(t, id), 1, "còn trong cooldown")
	require.Equal(t, 1, l.passCooldown(t))

	got := l.messages(t, id)[1]
	require.EqualValues(t, 33, got.Count)
	require.Equal(t, mark.Add(42*time.Second), got.FirstSeen, "sự kiện tới sau có thể phát sinh sớm hơn")
	require.Equal(t, mark.Add(129*time.Second), got.LastSeen)
	require.Equal(t, 5, got.Severity)
	require.Equal(t, 90, got.RiskScore)
	require.Equal(t, 2, got.RuleVersion)
	require.Equal(t, "Bản 2.", got.Description)
	require.Len(t, got.Agents, 4)
	require.Len(t, got.Observables, 4)
	require.Len(t, got.Evidence, alertcontract.MaxEvidence)
	agents := map[uuid.UUID]bool{}
	for _, e := range got.Evidence {
		agents[e.AgentID] = true
	}
	require.Len(t, agents, 4, "Máy tới sau vẫn phải có một sự kiện làm bằng chứng")
	require.False(t, got.Partial)
}

// TestCooldownIsNotPushedBack kiểm mỗi lần có kết quả mới không làm giờ gửi lùi
// thêm, kể cả khi đồng hồ PostgreSQL vừa lùi 5 giờ. Nếu lùi thêm thì cuộc tấn công
// có kết quả mới mỗi giây sẽ không bao giờ ra bản tin.
func TestCooldownIsNotPushedBack(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	left := func() int {
		return l.number(t, `SELECT extract(epoch FROM send_after - clock_timestamp())::int FROM alert_group`)
	}
	l.step(t, ledger.Filters, hit("a", 0))
	l.step(t, ledger.Filters, hit("a", 1))
	require.InDelta(t, 300, left(), 5)
	n, err := l.FlushDue(t.Context())
	require.NoError(t, err)
	require.Zero(t, n, "chưa hết cooldown")

	// Đồng hồ lùi 5 giờ: giờ gửi gần nhất nằm ở tương lai.
	l.exec(t, `UPDATE alert_group SET last_sent_at = last_sent_at + interval '5 hours', send_after = NULL, pending_count = 0, pending_first = NULL, pending_last = NULL`)
	l.step(t, ledger.Filters, hit("a", 2))
	require.InDelta(t, 300, left(), 5, "chờ đúng một cooldown, không phải 5 giờ")
	l.exec(t, `UPDATE alert_group SET send_after = send_after - interval '200 seconds'`) // 200 giây trôi qua.
	l.step(t, ledger.Filters, hit("a", 3))
	require.InDelta(t, 100, left(), 5, "kết quả mới không được đẩy giờ đã hẹn")

	// Phần đang chờ có giờ hẹn quá xa thì gửi luôn.
	l.exec(t, `UPDATE alert_group SET send_after = send_after + interval '5 hours'`)
	n, err = l.FlushDue(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.EqualValues(t, 2, l.messages(t, id)[1].Count)
}

// TestShorterCooldownAppliesToWaitingPart kiểm người dùng rút ngắn cooldown thì
// phần đang chờ không phải đợi hết cooldown cũ.
func TestShorterCooldownAppliesToWaitingPart(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{cooldown: 86400})
	l.step(t, ledger.Filters, hit("a", 0))
	l.step(t, ledger.Filters, hit("a", 1))
	l.exec(t, `UPDATE rule_version SET cooldown_seconds = 0`)
	l.step(t, ledger.Filters, hit("a", 2))
	require.Equal(t, 3, l.sent(t, id))
}

// TestFlushDueMovesEveryDueAlertOnce kiểm một lượt gửi hết mọi cảnh báo đến hạn,
// kể cả nhiều hơn một lô, và nhiều bản cùng gửi thì mỗi cảnh báo đi một lần.
func TestFlushDueMovesEveryDueAlertOnce(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	const alerts = 250
	var first, second []eventread.Match
	for n := range alerts {
		first, second = append(first, hit(fmt.Sprint("ip", n), n)), append(second, hit(fmt.Sprint("ip", n), 1000+n))
	}
	l.step(t, ledger.Filters, first...)
	l.step(t, ledger.Filters, second...)
	require.Equal(t, alerts, l.sent(t, id))
	require.Equal(t, alerts, l.passCooldown(t))
	require.Equal(t, 2*alerts, l.sent(t, id))

	for n := range second {
		second[n] = hit(fmt.Sprint("ip", n), 2000+n)
	}
	l.step(t, ledger.Filters, second...)
	l.exec(t, `UPDATE alert_group SET send_after = send_after - interval '1 day'`)
	var (
		workers sync.WaitGroup
		moved   [4]int
		errs    [4]error
	)
	for w := range moved {
		workers.Go(func() { moved[w], errs[w] = l.FlushDue(t.Context()) })
	}
	workers.Wait()
	total := 0
	for w := range moved {
		require.NoError(t, errs[w])
		total += moved[w]
	}
	n, err := l.FlushDue(t.Context()) // Bản này bỏ qua dòng bản khác đang khoá, nên có thể còn vài dòng.
	require.NoError(t, err)
	require.Equal(t, alerts, total+n)
	require.Equal(t, 3*alerts, l.sent(t, id))
}

// TestUnsendableAlertDoesNotBlockOthers kiểm một cảnh báo có phần chờ hỏng: nó được
// báo lỗi và giữ lại, còn các cảnh báo khác vẫn đi và luật vẫn chạy.
func TestUnsendableAlertDoesNotBlockOthers(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	l.step(t, ledger.Filters, hit("a", 0), hit("b", 1))
	l.step(t, ledger.Filters, hit("a", 2), hit("b", 3))
	l.exec(t, `UPDATE alert_group SET pending_agents = '{}', send_after = send_after - interval '1 day' WHERE entity = 'a'`)
	l.exec(t, `UPDATE alert_group SET send_after = send_after - interval '1 day' WHERE entity = 'b'`)
	n, err := l.FlushDue(t.Context())
	require.ErrorContains(t, err, "thiếu danh sách bản cài")
	require.Equal(t, 1, n)
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM alert_group WHERE entity = 'a'
		AND send_after BETWEEN clock_timestamp() AND clock_timestamp() + interval '1 minute'`), "thử lại sau một phút, không chờ hết cooldown 5 phút")
	require.Equal(t, 3, l.sent(t, id))
	require.Equal(t, 1, l.number(t, `SELECT pending_count FROM alert_group WHERE entity = 'a' AND send_after > clock_timestamp()`), "phần chờ còn nguyên, thử lại sau")

	l.exec(t, `UPDATE alert_group SET send_after = clock_timestamp() - interval '1 day', pending_agents = '{}' WHERE entity = 'a'`)
	l.step(t, ledger.Filters, hit("a", 4)) // Có thêm bản cài nên gửi được.
	require.Equal(t, 5, l.sent(t, id))
}
