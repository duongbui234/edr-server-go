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

// reads là kho giả cho Lot.Read: ghi lại từng lát được hỏi, lát thường trả
// normal, lát đọc gọn trả compact.
type reads struct {
	asked          []eventread.Slice
	normal         eventread.Result
	normalErr      error
	compact        eventread.Result
	compactFailure error
}

// read đóng vai một lần đọc kho: đúng kiểu hàm mà Lot.Read nhận.
func (r *reads) read(s eventread.Slice) (eventread.Result, error) {
	r.asked = append(r.asked, s)
	if s.Compact {
		return r.compact, r.compactFailure
	}
	return r.normal, r.normalErr
}

// TestOneSecondSliceStillTooHeavyIsReadCompact kiểm bậc cuối của LLD 06.16 mục 4.2:
// lát 1 giây vẫn quá nặng thì cùng lần giữ việc đó đọc gọn cả đoạn còn lại, tối đa
// 5 phút. Kết quả thành cảnh báo "chưa đủ" và đoạn đó thành khoảng trống overflow.
func TestOneSecondSliceStillTooHeavyIsReadCompact(t *testing.T) {
	for _, tt := range []struct {
		name string
		kho  reads // Câu trả lời của lát thường.
	}{
		{"kho không đọc nổi", reads{normalErr: eventread.ErrTooHeavy}},
		{"khớp quá trần của một lát", reads{normal: eventread.Result{TooMany: []int{0}}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t, limits)
			id := l.rule(t, spec{})
			l.exec(t, `UPDATE scan_task SET slice_seconds = 1`)
			kho := tt.kho
			kho.compact = eventread.Result{Matches: hits("KT-01", 0, 5)}

			lot := l.claim(t, ledger.Filters)
			slice, res, err := lot.Read(l.horizon, l.slice(t, lot), kho.read)
			require.NoError(t, err)
			require.Len(t, kho.asked, 2, "một câu thường rồi một câu đọc gọn (mục 6.1)")
			require.Equal(t, time.Second, kho.asked[0].To.Sub(kho.asked[0].From))
			require.Equal(t, kho.asked[1], slice, "lát đem đi ghi là lát đã đọc gọn")
			require.Equal(t, eventread.Slice{From: mark, To: mark.Add(5 * time.Minute), Until: mark.Add(5 * time.Minute), Since: mark, Compact: true},
				inUTC(slice))

			require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), slice, res))
			got := l.messages(t, id)
			require.Len(t, got, 1)
			require.True(t, got[0].Partial, "từ 5 lần trở lên")
			require.Equal(t, int64(5), got[0].Count)
			gaps := l.tasks(t, id, "gap")
			require.Len(t, gaps, 1)
			require.Equal(t, task{State: "waiting", Reason: "overflow", From: mark, To: mark.Add(5 * time.Minute), Slice: 300, Wait: gaps[0].Wait}, gaps[0])
			require.Equal(t, mark.Add(5*time.Minute), l.live(t, id).From)
			require.Zero(t, l.live(t, id).Failures, "đọc gọn được thì không phải luật lỗi")
		})
	}
}

// TestOnlyOneRuleAtOneSecondIsReadCompact kiểm đọc gọn không được dùng sớm: lát
// còn chia được thì chia (đọc gọn bỏ mất kết quả), lô nhiều luật chưa biết luật nào
// nặng thì từng luật chạy riêng trước (mục 6.3), lỗi khác không liên quan độ nặng.
func TestOnlyOneRuleAtOneSecondIsReadCompact(t *testing.T) {
	for _, tt := range []struct {
		name  string
		rules int
		safe  time.Duration // Mốc an toàn, tính từ mốc của luật.
		kho   reads
	}{
		{"lát 2 giây còn chia được", 1, 2 * time.Second, reads{normalErr: eventread.ErrTooHeavy}},
		{"lô hai luật", 2, time.Second, reads{normalErr: eventread.ErrTooHeavy}},
		{"câu truy vấn hỏng", 1, time.Second, reads{normalErr: broken}},
		{"lát đọc bình thường", 1, time.Second, reads{normal: eventread.Result{Matches: hits("KT-01", 0, 1)}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t, limits)
			for range tt.rules {
				l.rule(t, spec{})
			}
			l.safeAt(mark.Add(tt.safe))
			kho := tt.kho

			lot := l.claim(t, ledger.Filters)
			require.Len(t, lot.Rules, tt.rules)
			planned := l.slice(t, lot)
			slice, _, err := lot.Read(l.horizon, planned, kho.read)
			require.Equal(t, tt.kho.normalErr, err)
			require.Len(t, kho.asked, 1)
			require.Equal(t, planned, slice)
		})
	}
}

// readHeavy nhận một lô của làn, đọc lát kế tiếp bằng kho giả mà lát thường luôn
// quá nặng, ghi kết quả của lát đọc gọn và trả lát đó.
func (l *lab) readHeavy(t *testing.T, lane ledger.Lane, matches ...eventread.Match) eventread.Slice {
	t.Helper()
	kho := reads{normalErr: eventread.ErrTooHeavy, compact: eventread.Result{Matches: matches}}
	lot := l.claim(t, lane)
	slice, res, err := lot.Read(l.horizon, l.slice(t, lot), kho.read)
	require.NoError(t, err)
	require.True(t, slice.Compact, "lát đọc gọn")
	require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), slice, res))
	return inUTC(slice)
}

// onCycle cho biết việc đang chạy của luật hẹn ở mốc tròn every giây (chờ chu kỳ),
// thay vì hẹn chạy ngay. So theo mốc tròn nên không phụ thuộc máy chạy nhanh chậm.
func (l *lab) onCycle(t *testing.T, rule uuid.UUID, every int) bool {
	t.Helper()
	return l.number(t, `SELECT (mod(extract(epoch FROM next_run_at), $2) = 0)::int FROM scan_task WHERE rule_id = $1 AND kind = 'live'`, rule, every) == 1
}

// TestCompactReadThatReachesTheSafeMarkWaitsForTheNextCycle kiểm luật đang bị dò
// dồn dập không chiếm trọn goroutine của làn: đọc gọn tới mốc an toàn là hết việc,
// chờ chu kỳ sau; còn phần chưa đọc thì chạy tiếp ngay.
func TestCompactReadThatReachesTheSafeMarkWaitsForTheNextCycle(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{window: 600, fields: []string{"src_endpoint.ip"}})
	l.exec(t, `UPDATE scan_task SET slice_seconds = 1`)

	l.safeAt(mark.Add(5 * time.Second))
	slice := l.readHeavy(t, ledger.Counts, hits("192.0.2.10", 0, 5)...)
	require.Equal(t, mark.Add(5*time.Second), slice.To)
	require.True(t, l.onCycle(t, id, 5), "đã tới mốc an toàn")

	l.safeAt(mark.Add(time.Hour))
	slice = l.readHeavy(t, ledger.Counts, hits("192.0.2.10", 5, 10)...)
	require.Equal(t, 5*time.Minute, slice.To.Sub(slice.From), "đọc gọn dài nhất 5 phút")
	require.False(t, l.onCycle(t, id, 5), "còn phần chưa đọc thì chạy tiếp ngay")
	gaps := l.tasks(t, id, "gap")
	require.Len(t, gaps, 1, "hai lát đọc gọn liền nhau là một khoảng trống")
}

// TestCompactReadsOfOneFloodStayOneGap kiểm một đợt dò chỉ để lại một khoảng trống
// dù Agent gửi theo lô: giữa hai lần đọc gọn có những giây không có sự kiện mới nên
// đọc thường được. Không nối qua các giây đó thì gần như chu kỳ nào cũng thêm một
// dòng, và SOC Analyst phải quyết hàng trăm đoạn cho một cuộc tấn công.
func TestCompactReadsOfOneFloodStayOneGap(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{window: 600, fields: []string{"src_endpoint.ip"}})
	l.exec(t, `UPDATE scan_task SET slice_seconds = 1`)
	l.safeAt(mark.Add(5 * time.Second))
	l.readHeavy(t, ledger.Counts, hits("192.0.2.10", 0, 5)...)

	l.safeAt(mark.Add(10 * time.Second))
	quiet := l.step(t, ledger.Counts) // Giây đầu của chu kỳ sau chưa có lô nào của Agent: đọc thường được.
	require.Equal(t, time.Second, quiet.To.Sub(quiet.From))
	lot := l.claim(t, ledger.Counts)
	require.NoError(t, l.Fail(t.Context(), lot, l.slice(t, lot), eventread.ErrTooHeavy)) // Lát 2 giây: chia đôi.
	l.readHeavy(t, ledger.Counts, hits("192.0.2.10", 5, 10)...)

	gaps := l.tasks(t, id, "gap")
	require.Len(t, gaps, 1, "cùng một đợt dò")
	require.Equal(t, mark, gaps[0].From)
	require.Equal(t, mark.Add(10*time.Second), gaps[0].To)

	// Đợt khác, bắt đầu sau đó hơn 1 phút: khoảng trống riêng.
	later := 10*time.Second + 61*time.Second
	l.exec(t, `UPDATE scan_task SET slice_seconds = 1, scan_from = $1 WHERE kind = 'live'`, mark.Add(later))
	l.safeAt(mark.Add(later + 5*time.Second))
	l.readHeavy(t, ledger.Counts, hits("192.0.2.10", 10, 15)...)
	require.Len(t, l.tasks(t, id, "gap"), 2)
}

// TestRuleThatNeededCompactReadRunsAloneUntilItReadsNormally kiểm luật vừa phải đọc
// gọn không kéo luật khác theo: nó giữ lát 1 giây và đi một mình, dù cùng mốc, tới
// khi đọc thường được thì lát dài lại và nhập lô. Ở chung lô thì lát của cả lô quá
// nặng và luật nào cũng bị tính lỗi, giây này qua giây khác.
func TestRuleThatNeededCompactReadRunsAloneUntilItReadsNormally(t *testing.T) {
	l := newLab(t, limits)
	flooded, quiet := l.rule(t, spec{}), l.rule(t, spec{})
	l.exec(t, `UPDATE scan_task SET state = 'stopped' WHERE rule_id = $1`, quiet)
	// Luật tức thời bám sát mốc an toàn: lát tự nhiên đã ngắn 1 giây dù slice_seconds còn 300.
	l.safeAt(mark.Add(time.Second))
	l.readHeavy(t, ledger.Filters, hits("KT-01", 0, 5)...)
	require.Equal(t, 1, l.live(t, flooded).Slice)
	require.Zero(t, l.live(t, flooded).Failures)

	l.exec(t, `UPDATE scan_task SET state = 'active', scan_from = $2 WHERE rule_id = $1`, quiet, mark.Add(time.Second))
	// lots nhận hết việc đến hạn rồi mới ghi, để việc vừa ghi không bị nhận lại.
	lots := func() [][]uuid.UUID {
		l.due(t)
		var held []*ledger.Lot
		for {
			lot, err := l.Claim(t.Context(), ledger.Filters)
			require.NoError(t, err)
			if lot == nil {
				break
			}
			held = append(held, lot)
		}
		var out [][]uuid.UUID
		for _, lot := range held {
			out = append(out, ids(lot))
			require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), l.slice(t, lot), eventread.Result{}))
		}
		return out
	}
	l.safeAt(mark.Add(2 * time.Second))
	require.ElementsMatch(t, [][]uuid.UUID{{flooded}, {quiet}}, lots(), "cùng mốc nhưng không chung lô")
	require.Equal(t, 2, l.live(t, flooded).Slice, "đọc thường được thì dài lại")

	l.safeAt(mark.Add(3 * time.Second))
	together := lots()
	require.Len(t, together, 1)
	require.ElementsMatch(t, []uuid.UUID{flooded, quiet}, together[0])
}

// TestBackfillTooHeavyAtOneSecondReadsCompactAndGoesOn kiểm quét bù cũng đọc gọn
// (LLD 06.16 mục 7): đoạn đọc gọn thành một khoảng trống overflow mới chờ người
// quyết, phần còn lại quét tiếp tới hết thay vì thử lại mãi ở một giây.
func TestBackfillTooHeavyAtOneSecondReadsCompactAndGoesOn(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	end := mark.Add(12 * time.Minute)
	l.exec(t, `INSERT INTO scan_task (task_id, rule_id, kind, reason, state, scan_from, scan_to, slice_seconds)
		VALUES (gen_random_uuid(), $1, 'gap', 'failed', 'active', $2, $3, 1)`, id, mark, end)

	slice := l.readHeavy(t, ledger.Backfill, hits("KT-01", 0, 5)...)
	require.Equal(t, eventread.Slice{From: mark, To: mark.Add(5 * time.Minute), Until: mark.Add(5 * time.Minute), Since: mark, Compact: true}, slice)
	require.Equal(t, 5, l.sent(t, id))

	for range 20 { // Lát sau đọc thường được, dài dần trở lại.
		if l.tasks(t, id, "gap")[1].State == "done" {
			break
		}
		l.step(t, ledger.Backfill)
	}
	gaps := l.tasks(t, id, "gap")
	require.Len(t, gaps, 2)
	require.Equal(t, task{State: "waiting", Reason: "overflow", From: mark, To: mark.Add(5 * time.Minute), Slice: 300, Wait: gaps[0].Wait}, gaps[0])
	require.Equal(t, "failed", gaps[1].Reason)
	require.Equal(t, "done", gaps[1].State, "quét bù đi tới hết đoạn")
	require.Equal(t, end, gaps[1].From)
}

// TestPreviewTooHeavyAtOneSecondReadsCompactAndGoesOn kiểm lượt chạy thử cũng đọc
// gọn: chỉ bị đánh dấu chưa đủ (mục 7), không bị cắt ở giây đầu quá nặng.
func TestPreviewTooHeavyAtOneSecondReadsCompactAndGoesOn(t *testing.T) {
	l := newLab(t, limits)
	api := serveRules(t, l)
	draft := api.draft(t, filterRule())
	l.safeAt(mark.Add(48 * time.Hour))
	id := api.preview(t, analyst(), draft, 1)
	l.exec(t, `UPDATE scan_task SET slice_seconds = 1 WHERE kind = 'preview'`)

	slice := l.readHeavy(t, ledger.Previews, hits("a", 0, 5)...)
	require.Equal(t, 5*time.Minute, slice.To.Sub(slice.From))
	got := api.scan(t, draft, id)
	require.Equal(t, "active", got.GetState(), "còn phần sau của khoảng thì đọc tiếp")
	require.True(t, got.GetPartial())
	require.Equal(t, uint64(5), got.GetMatches())

	for range 30 {
		if api.scan(t, draft, id).GetState() == "done" {
			break
		}
		l.previewStep(t)
	}
	got = api.scan(t, draft, id)
	require.Equal(t, "done", got.GetState())
	require.True(t, got.GetPartial())
}

// TestCompactReadStillOverTheLimitIsARuleFailure kiểm đọc gọn mà vẫn khớp quá trần,
// ví dụ có quá nhiều thực thể, thì tính một lần lỗi của luật (mục 4.2 và 6.3): giữ
// mốc, không ghi khoảng trống như thể đã đọc.
func TestCompactReadStillOverTheLimitIsARuleFailure(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	l.safeAt(mark.Add(time.Second))
	kho := reads{normalErr: eventread.ErrTooHeavy, compact: eventread.Result{TooMany: []int{0}}}

	lot := l.claim(t, ledger.Filters)
	slice, res, err := lot.Read(l.horizon, l.slice(t, lot), kho.read)
	require.NoError(t, err)
	require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), slice, res))

	got := l.live(t, id)
	require.Equal(t, 1, got.Failures)
	require.Equal(t, "TOO_MANY", got.LastError)
	require.Equal(t, mark, got.From)
	require.Empty(t, l.tasks(t, id, "gap"))
}

// inUTC đưa mọi giờ của lát về UTC, để so được bằng require.Equal: giờ đọc từ
// PostgreSQL mang múi giờ của tiến trình.
func inUTC(s eventread.Slice) eventread.Slice {
	s.From, s.To, s.Until, s.Since = s.From.UTC(), s.To.UTC(), s.Until.UTC(), s.Since.UTC()
	return s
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
