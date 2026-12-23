package detectionengine_test

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// ids trả ID các luật trong lô. nil khi không có lô.
func ids(lot *ledger.Lot) []uuid.UUID {
	if lot == nil {
		return nil
	}
	var out []uuid.UUID
	for _, r := range lot.Rules {
		out = append(out, r.ID)
	}
	return out
}

// TestClaimGroupsFilterRules kiểm luật lọc cùng mốc đi chung một lô, luật đếm đi
// riêng ở làn của nó, và luật không được chạy thì không ai nhận.
func TestClaimGroupsFilterRules(t *testing.T) {
	l := newLab(t, limits)
	a, b, c := l.rule(t, spec{}), l.rule(t, spec{mode: "trial"}), l.rule(t, spec{fields: []string{"user.name", "src_endpoint.ip"}})
	count := l.rule(t, spec{window: 600, fields: []string{"src_endpoint.ip"}})
	paused, deleted := l.rule(t, spec{}), l.rule(t, spec{})
	l.exec(t, `UPDATE scan_task SET state = 'stopped' WHERE rule_id = $1`, paused)
	l.exec(t, `UPDATE rule SET deleted_at = now() WHERE rule_id = $1`, deleted) // Dòng live còn active: xoá luật vẫn phải thắng.

	lot := l.claim(t, ledger.Filters)
	require.ElementsMatch(t, []uuid.UUID{a, b, c}, ids(lot))
	for _, r := range lot.Rules {
		require.Equal(t, "pipe", r.Language)
		require.Equal(t, "class_uid=3002", r.Query)
		require.Equal(t, 1, r.Version)
		require.Zero(t, r.Window)
		if r.ID == c {
			require.Equal(t, []string{"user.name", "src_endpoint.ip"}, r.EntityFields)
		} else {
			require.Empty(t, r.EntityFields)
		}
	}
	counts := l.claim(t, ledger.Counts)
	require.Equal(t, []uuid.UUID{count}, ids(counts))
	require.Equal(t, 10*time.Minute, counts.Rules[0].Window)

	for _, lane := range []ledger.Lane{ledger.Filters, ledger.Counts, ledger.Backfill} {
		again, err := l.Claim(t.Context(), lane)
		require.NoError(t, err)
		require.Nil(t, again, "việc đang được giữ hoặc không có việc")
	}
}

// TestClaimSeparatesFailingRule kiểm luật đang lỗi chạy một mình, để không kéo
// các luật khác lỗi theo.
func TestClaimSeparatesFailingRule(t *testing.T) {
	l := newLab(t, limits)
	good := []uuid.UUID{l.rule(t, spec{}), l.rule(t, spec{}), l.rule(t, spec{})}
	bad := l.rule(t, spec{})
	l.exec(t, `UPDATE scan_task SET failures = 1 WHERE rule_id = $1`, bad)
	l.due(t)
	var lots [][]uuid.UUID
	for {
		lot, err := l.Claim(t.Context(), ledger.Filters)
		require.NoError(t, err)
		if lot == nil {
			break
		}
		lots = append(lots, ids(lot))
	}
	require.Len(t, lots, 2)
	if len(lots[0]) == 1 {
		lots[0], lots[1] = lots[1], lots[0]
	}
	require.ElementsMatch(t, good, lots[0])
	require.Equal(t, []uuid.UUID{bad}, lots[1])
}

// TestClaimGivesEachTaskToOneInstance kiểm nhiều bản cùng nhận thì không việc nào
// được giao hai lần.
func TestClaimGivesEachTaskToOneInstance(t *testing.T) {
	l := newLab(t, limits)
	const rules = 40
	for i := range rules {
		id := l.rule(t, spec{})
		l.exec(t, `UPDATE scan_task SET scan_from = scan_from + make_interval(secs => $2) WHERE rule_id = $1`, id, i%5) // Năm mốc khác nhau, nên có nhiều lô.
	}
	var (
		mu      sync.Mutex
		claimed = map[uuid.UUID]int{}
		workers sync.WaitGroup
		errs    = make([]error, 8)
	)
	for w := range errs {
		workers.Go(func() {
			for {
				lot, err := l.Claim(t.Context(), ledger.Filters)
				if err != nil || lot == nil {
					errs[w] = err
					return
				}
				mu.Lock()
				for _, r := range lot.Rules {
					claimed[r.ID]++
				}
				mu.Unlock()
			}
		})
	}
	workers.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	// SKIP LOCKED có thể làm một bản không thấy việc trong khoảnh khắc bản khác đang
	// khoá, rồi mọi bản cùng dừng. Phần sót được nhận ở lượt sau, như trong dịch vụ.
	for {
		lot, err := l.Claim(t.Context(), ledger.Filters)
		require.NoError(t, err)
		if lot == nil {
			break
		}
		for _, r := range lot.Rules {
			claimed[r.ID]++
		}
	}
	require.Len(t, claimed, rules)
	for id, n := range claimed {
		require.Equal(t, 1, n, "luật %s", id)
	}
}

// TestClaimSurvivesDatabaseClockStepBack kiểm đồng hồ PostgreSQL lùi 1 giờ không
// làm luật đứng yên: giờ hẹn và hạn giữ nằm xa bất thường thì coi như đã tới.
func TestClaimSurvivesDatabaseClockStepBack(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	l.exec(t, `UPDATE scan_task SET next_run_at = clock_timestamp() + interval '1 hour', claim_id = gen_random_uuid(), claimed_until = clock_timestamp() + interval '1 hour'`)
	lot, err := l.Claim(t.Context(), ledger.Filters)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{id}, ids(lot))

	l.exec(t, `UPDATE scan_task SET next_run_at = clock_timestamp() + interval '30 seconds', claim_id = NULL, claimed_until = NULL`)
	lot, err = l.Claim(t.Context(), ledger.Filters)
	require.NoError(t, err)
	require.Nil(t, lot, "30 giây nằm trong khoảng chờ hợp lệ, nên chưa tới hạn")
}

// TestClaimTakesBackExpiredClaim kiểm việc của một bản đã chết được nhận lại sau
// 2 phút, không sớm hơn.
func TestClaimTakesBackExpiredClaim(t *testing.T) {
	l := newLab(t, limits)
	l.rule(t, spec{})
	l.claim(t, ledger.Filters)
	left := l.number(t, `SELECT extract(epoch FROM claimed_until - clock_timestamp())::int FROM scan_task`)
	require.InDelta(t, 120, left, 5)
	l.exec(t, `UPDATE scan_task SET claimed_until = clock_timestamp() - interval '1 second'`)
	require.NotNil(t, l.claim(t, ledger.Filters))
}

// TestRulesStartedApartJoinOneLot kiểm các luật bật lệch nhau vài phần giây tự
// nhập chung một lô sau một vòng, nhờ mốc được cắt xuống giây chẵn.
func TestRulesStartedApartJoinOneLot(t *testing.T) {
	l := newLab(t, limits)
	const rules = 6
	for i := range rules {
		id := l.rule(t, spec{})
		l.exec(t, `UPDATE scan_task SET scan_from = scan_from + make_interval(secs => $2) WHERE rule_id = $1`, id, float64(i)*0.137)
	}
	l.safeAt(mark.Add(3*time.Second + 400*time.Millisecond))
	for range rules { // Vòng đầu mỗi luật một mốc, nên mỗi luật một lô.
		lot, err := l.Claim(t.Context(), ledger.Filters)
		require.NoError(t, err)
		require.Len(t, lot.Rules, 1)
		s := l.slice(t, lot)
		require.Equal(t, mark.Add(3*time.Second), s.To)
		require.NoError(t, l.Commit(t.Context(), lot, 1, s, eventread.Result{}))
	}
	require.Len(t, l.claim(t, ledger.Filters).Rules, rules)
}

// TestClaimGap kiểm khoảng trống chỉ được nhận khi đang chờ quét và luật đang
// chạy, theo thứ tự đến hạn.
func TestClaimGap(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	gap := func(reason, state string, from int) {
		l.exec(t, `INSERT INTO scan_task (task_id, rule_id, kind, reason, state, scan_from, scan_to, next_run_at)
			VALUES (gen_random_uuid(), $1, 'gap', $2, $3, $4::timestamptz, $4::timestamptz + interval '10 minutes', clock_timestamp() - make_interval(secs => $5))`,
			id, reason, state, mark.Add(time.Duration(from)*time.Second), from)
	}
	gap("overflow", "waiting", 3000)
	gap("paused", "skipped", 2000)
	gap("failed", "active", 1000)
	l.exec(t, `UPDATE rule SET mode = 'paused', resume_mode = 'alert'`)
	lot, err := l.Claim(t.Context(), ledger.Backfill)
	require.NoError(t, err)
	require.Nil(t, lot, "luật đang tạm dừng")

	l.exec(t, `UPDATE rule SET mode = 'alert', resume_mode = NULL`)
	lot, err = l.Claim(t.Context(), ledger.Backfill)
	require.NoError(t, err)
	require.NotNil(t, lot)
	s := l.slice(t, lot)
	require.Equal(t, mark.Add(1000*time.Second), s.From.UTC(), "chỉ khoảng đang active được quét")
	require.Equal(t, 5*time.Minute, s.To.Sub(s.From), "lát đầu của quét bù dài 5 phút")
	lot, err = l.Claim(t.Context(), ledger.Backfill)
	require.NoError(t, err)
	require.Nil(t, lot)
}
