package detectionengine_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// broken là lỗi của chính câu truy vấn: đọc lại bao nhiêu lần cũng vậy.
var broken = &eventread.ProgramError{Code: "53"}

// fail nhận một lô của làn, báo lỗi cause cho lát kế tiếp và trả lát đó.
func (l *lab) fail(t *testing.T, lane ledger.Lane, cause error) eventread.Slice {
	t.Helper()
	lot := l.claim(t, lane)
	s := l.slice(t, lot)
	require.NoError(t, l.Fail(t.Context(), lot, s, cause))
	return s
}

// TestInfrastructureErrorIsNotTheRulesFault kiểm kho dừng cả ngày cũng không bỏ
// lát nào và không tính lỗi cho luật.
func TestInfrastructureErrorIsNotTheRulesFault(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	for range 12 {
		l.fail(t, ledger.Filters, errors.New("dial tcp: connection refused"))
	}
	got := l.live(t, id)
	require.Equal(t, task{State: "active", From: mark, To: mark, Slice: 300, Wait: got.Wait}, got)
	require.Empty(t, l.tasks(t, id, "gap"))

	// Lỗi trước khi có lát, ví dụ không hỏi được mốc an toàn.
	require.NoError(t, l.Fail(t.Context(), l.claim(t, ledger.Filters), eventread.Slice{}, context.DeadlineExceeded))
	require.False(t, l.live(t, id).Held)
}

// TestHeavySliceIsHalved kiểm lát quá nặng được chia đôi tới 1 giây rồi mới tính
// là lỗi của luật, và độ dài đó còn nguyên cho lần nhận việc sau.
func TestHeavySliceIsHalved(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	for _, want := range []int{150, 75, 37, 18, 9, 4, 2, 1} {
		l.fail(t, ledger.Filters, eventread.ErrTooHeavy)
		require.Equal(t, want, l.live(t, id).Slice)
		require.Zero(t, l.live(t, id).Failures)
	}
	s := l.fail(t, ledger.Filters, eventread.ErrTooHeavy)
	require.Equal(t, time.Second, s.To.Sub(s.From))
	got := l.live(t, id)
	require.Equal(t, 1, got.Slice)
	require.Equal(t, 1, got.Failures)
	require.Equal(t, "TOO_HEAVY", got.LastError)

	// Đọc gọn mà vẫn quá nặng thì cũng là lỗi của luật, dù lát dài.
	lot := l.claim(t, ledger.Filters)
	s = l.slice(t, lot)
	s.To, s.Compact = s.From.Add(5*time.Minute), true
	require.NoError(t, l.Fail(t.Context(), lot, s, eventread.ErrTooHeavy))
	require.Equal(t, 2, l.live(t, id).Failures)
}

// TestFailingLotIsSplit kiểm cả lô lỗi thì lần sau từng luật chạy riêng: luật tốt
// về lại lô, luật hỏng lộ ra.
func TestFailingLotIsSplit(t *testing.T) {
	l := newLab(t, limits)
	good, bad := l.rule(t, spec{}), l.rule(t, spec{})
	l.fail(t, ledger.Filters, broken)
	for _, id := range []uuid.UUID{good, bad} {
		require.Equal(t, 1, l.live(t, id).Failures)
		require.LessOrEqual(t, l.live(t, id).Wait, time.Duration(0), "chạy riêng ngay")
	}
	l.due(t)
	for range 2 {
		lot, err := l.Claim(t.Context(), ledger.Filters)
		require.NoError(t, err)
		require.Len(t, lot.Rules, 1)
		s := l.slice(t, lot)
		if lot.Rules[0].ID == bad {
			require.NoError(t, l.Fail(t.Context(), lot, s, broken))
			continue
		}
		require.NoError(t, l.Commit(t.Context(), lot, 1, s, eventread.Result{}))
	}
	require.Zero(t, l.live(t, good).Failures)
	require.Equal(t, 2, l.live(t, bad).Failures)
	require.Equal(t, "CLICKHOUSE_53", l.live(t, bad).LastError)
}

// TestRuleIsSkippedAfterTenFailures kiểm một đoạn làm luật lỗi không giữ luật đứng
// yên mãi: sau 10 lần, đoạn đó thành khoảng trống tự quét lại và mốc đi tiếp.
func TestRuleIsSkippedAfterTenFailures(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	for n := 1; n < 10; n++ {
		l.fail(t, ledger.Filters, broken)
		got := l.live(t, id)
		require.Equal(t, n, got.Failures)
		require.Equal(t, mark, got.From)
		full := min(time.Second<<(n-1), 5*time.Minute)
		require.InDelta(t, 0.75*full.Seconds(), got.Wait.Seconds(), 0.25*full.Seconds()+1, "chờ tăng dần, lần %d", n)
	}
	first := l.fail(t, ledger.Filters, broken)
	got := l.live(t, id)
	require.Equal(t, 10, got.Failures)
	require.Equal(t, first.To.UTC(), got.From)
	gaps := l.tasks(t, id, "gap")
	require.Len(t, gaps, 1)
	require.Equal(t, task{State: "active", Reason: "failed", From: mark, To: first.To.UTC(), Slice: 300, Wait: gaps[0].Wait}, gaps[0])

	second := l.fail(t, ledger.Filters, broken) // Vẫn lỗi: nối vào cùng khoảng trống ngay lần đầu.
	gaps = l.tasks(t, id, "gap")
	require.Len(t, gaps, 1)
	require.Equal(t, second.To.UTC(), gaps[0].To)

	// Luật được sửa xong: chạy lại bình thường, khoảng trống tự quét nốt và đủ cảnh báo.
	l.step(t, ledger.Filters, hits("KT-01", 700, 703)...)
	require.Zero(t, l.live(t, id).Failures)
	require.Empty(t, l.live(t, id).LastError)
	l.step(t, ledger.Backfill, hits("KT-01", 10, 14)...)
	l.step(t, ledger.Backfill)
	require.Equal(t, "done", l.tasks(t, id, "gap")[0].State)
	l.passCooldown(t)
	require.Equal(t, 7, l.sent(t, id))
}

// TestGapIsNeverSkipped kiểm quét bù lỗi bao nhiêu lần cũng không bỏ đoạn nào, chỉ
// thử thưa dần tới 1 giờ một lần.
func TestGapIsNeverSkipped(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	l.exec(t, `INSERT INTO scan_task (task_id, rule_id, kind, reason, state, scan_from, scan_to, failures)
		VALUES (gen_random_uuid(), $1, 'gap', 'failed', 'active', $2, $2::timestamptz + interval '1 hour', 40)`, id, mark)
	l.fail(t, ledger.Backfill, broken)
	gaps := l.tasks(t, id, "gap")
	require.Len(t, gaps, 1)
	require.Equal(t, 41, gaps[0].Failures)
	require.Equal(t, mark, gaps[0].From)
	require.InDelta(t, 45, gaps[0].Wait.Minutes(), 16)
	lot, err := l.Claim(t.Context(), ledger.Backfill)
	require.NoError(t, err)
	require.Nil(t, lot, "giờ hẹn dưới 1 giờ là hợp lệ, không phải đồng hồ lùi")
}

// TestInvalidWriteIsTheRulesFault kiểm PostgreSQL từ chối dữ liệu (SQLSTATE lớp 22,
// 23) thì tính lỗi cho luật, nếu không vòng chạy thử lại mãi.
func TestInvalidWriteIsTheRulesFault(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	l.exec(t, `ALTER TABLE rule_match ADD CHECK (entity <> 'x')`)
	lot := l.claim(t, ledger.Filters)
	s := l.slice(t, lot)
	err := l.Commit(t.Context(), lot, 1, s, eventread.Result{Matches: hits("x", 0, 1)})
	require.Error(t, err)
	require.False(t, ledger.Transient(err))
	require.NoError(t, l.Fail(t.Context(), lot, s, err))
	require.Equal(t, 1, l.live(t, id).Failures)
	require.Equal(t, "SQLSTATE_23514", l.live(t, id).LastError)
}

// TestFailAfterRuleChanged kiểm lỗi của nội dung cũ không tính cho nội dung mới.
func TestFailAfterRuleChanged(t *testing.T) {
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	lot := l.claim(t, ledger.Filters)
	l.exec(t, `UPDATE rule SET change_seq = change_seq + 1`)
	require.NoError(t, l.Fail(t.Context(), lot, l.slice(t, lot), broken))
	got := l.live(t, id)
	require.Zero(t, got.Failures)
	require.False(t, got.Held)
}

// TestRewind kiểm đồng hồ kho lùi 30 giây: mọi luật lùi mốc, kể cả luật tạm dừng;
// lượt đang đọc bằng mốc cũ không ghi được; đọc lại không báo lặp.
func TestRewind(t *testing.T) {
	l := newLab(t, limits)
	seen, counting, paused, old := l.rule(t, spec{}), l.rule(t, spec{window: 600}), l.rule(t, spec{}), l.rule(t, spec{})
	l.exec(t, `UPDATE scan_task SET scan_from = $2, live_since = $2 WHERE rule_id = $1`, old, mark.Add(-2*time.Hour))
	l.exec(t, `UPDATE scan_task SET state = 'stopped' WHERE rule_id = ANY($1)`, []uuid.UUID{paused, old})
	l.step(t, ledger.Filters, hits("KT-01", 0, 10)...)
	at := mark.Add(5 * time.Minute)
	l.exec(t, `UPDATE scan_task SET scan_from = $1, live_since = $1 WHERE rule_id = ANY($2)`, at, []uuid.UUID{counting, paused})
	slow := l.claim(t, ledger.Counts)
	slowSlice := l.slice(t, slow)

	l.safeAt(at.Add(-30 * time.Second))
	lot := l.claim(t, ledger.Filters)
	_, err := lot.Slice(l.horizon)
	require.ErrorIs(t, err, ledger.ErrStoreClockBack)
	require.NoError(t, l.Rewind(t.Context(), lot, l.horizon.Safe))

	back := at.Add(-30*time.Second - time.Hour) // Lùi thêm ít nhất một giờ, vì không biết đồng hồ lùi lúc nào.
	for _, id := range []uuid.UUID{seen, counting, paused} {
		require.WithinDuration(t, back, l.live(t, id).From, time.Second)
	}
	require.Equal(t, 3, l.number(t, `SELECT count(*) FROM scan_task WHERE live_since <= scan_from AND rule_id <> $1`, old), "gỡ chặn sau này phải xét cả phần vừa lùi")
	require.Equal(t, mark.Add(-2*time.Hour), l.live(t, old).From, "mốc cũ hơn thì giữ nguyên")
	require.NoError(t, l.Commit(t.Context(), slow, 1, slowSlice, eventread.Result{Matches: hits("KT-01", 50, 60)}))
	require.Zero(t, l.matched(t, counting), "lượt đang đọc bằng mốc cũ bị bỏ")

	from := l.live(t, seen).From
	require.NoError(t, l.Rewind(t.Context(), lot, l.horizon.Safe.Add(-3*time.Hour)))
	require.Equal(t, from, l.live(t, seen).From, "thẻ đã trả thì không lùi lần nữa")
	l.step(t, ledger.Filters, hits("KT-01", 0, 12)...)
	require.Equal(t, 12, l.matched(t, seen))
}
