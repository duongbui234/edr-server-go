package detectionengine_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// TestReleasedHoldsBecomeGaps kiểm phần vừa gỡ chặn được ghi thành khoảng trống
// cho mọi luật đã từng chạy, từ lúc bật luật tới mốc hiện tại.
func TestReleasedHoldsBecomeGaps(t *testing.T) {
	l := newLab(t, limits)
	running, paused, deleted, fresh := l.rule(t, spec{}), l.rule(t, spec{}), l.rule(t, spec{}), l.rule(t, spec{})
	now := mark.Add(time.Hour)
	l.exec(t, `UPDATE scan_task SET scan_from = $1 WHERE rule_id <> $2`, now, fresh) // fresh vừa bật, chưa quét gì nên không nợ gì.
	l.exec(t, `UPDATE scan_task SET state = 'stopped' WHERE rule_id = $1`, paused)
	l.exec(t, `UPDATE rule SET deleted_at = now() WHERE rule_id = $1`, deleted)

	require.EqualValues(t, 1, l.sync(t, eventread.Holds{}), "không có gì đổi")
	require.EqualValues(t, 2, l.sync(t, blocked(t, [2]int64{1, 10}, [2]int64{20, 30})), "chặn thêm thì đổi số thứ tự")
	require.Zero(t, l.number(t, `SELECT count(*) FROM scan_task WHERE kind = 'gap'`), "chặn thêm không sinh khoảng trống")

	require.EqualValues(t, 3, l.sync(t, blocked(t, [2]int64{20, 30})))
	for _, id := range []any{running, paused} {
		require.Equal(t, 1, l.number(t, `SELECT count(*) FROM scan_task WHERE rule_id = $1 AND kind = 'gap' AND reason = 'released' AND state = 'active'
			AND scan_from = $2 AND scan_to = $3 AND context_to = $3 AND only_ranges @> '[{"first_seq": 1, "last_seq": 10}]' AND jsonb_array_length(only_ranges) = 1`,
			id, mark, now))
	}
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM scan_task WHERE kind = 'gap'`), "luật đã xoá và luật chưa quét gì thì không có")

	require.EqualValues(t, 3, l.sync(t, blocked(t, [2]int64{20, 30})), "so lại khi không đổi")
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM scan_task WHERE kind = 'gap'`))
}

// TestInstancesSyncingTogetherRecordOneChange kiểm nhiều bản cùng thấy phạm vi đổi
// thì chỉ một bản ghi khoảng trống.
func TestInstancesSyncingTogetherRecordOneChange(t *testing.T) {
	l := newLab(t, limits)
	l.rule(t, spec{})
	l.exec(t, `UPDATE scan_task SET scan_from = scan_from + interval '1 hour'`)
	l.sync(t, blocked(t, [2]int64{1, 10}))
	release := l.lock(t, `SELECT 1 FROM hold_snapshot FOR UPDATE`) // Để cả 8 bản đọc bản cũ, thấy khác, rồi cùng đứng trước khoá.
	errs := make([]error, 8)
	seqs := make([]ledger.HoldSeq, 8)
	var workers sync.WaitGroup
	for w := range errs {
		workers.Go(func() {
			_, seqs[w], errs[w] = l.SyncHolds(t.Context(), func(context.Context) (eventread.Holds, error) { return eventread.Holds{}, nil })
		})
	}
	release(len(errs))
	workers.Wait()
	for w := range errs {
		require.NoError(t, errs[w])
		require.EqualValues(t, 3, seqs[w], "mọi bản đều phải nhận số thứ tự mới nhất")
	}
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM scan_task WHERE kind = 'gap'`))
}

// TestSyncHoldsStoresLatestAnswer kiểm phạm vi được hỏi lại khi đang giữ khoá: bản
// hỏi trước mà ghi sau không được đè phạm vi cũ lên phạm vi mới.
func TestSyncHoldsStoresLatestAnswer(t *testing.T) {
	l := newLab(t, limits)
	old, latest := blocked(t, [2]int64{1, 10}), blocked(t, [2]int64{1, 20})
	answers := []eventread.Holds{old, latest}
	got, seq, err := l.SyncHolds(t.Context(), func(context.Context) (eventread.Holds, error) {
		a := answers[0]
		answers = answers[1:]
		return a, nil
	})
	require.NoError(t, err)
	require.True(t, got.Equal(latest))
	require.EqualValues(t, 2, seq)
	require.EqualValues(t, 2, l.sync(t, latest), "bản đã lưu phải là câu trả lời sau")
}

// TestSyncHoldsFailsClosed kiểm không hỏi được phạm vi thì không có phạm vi nào
// để đọc, và không có gì bị đổi trong kho.
func TestSyncHoldsFailsClosed(t *testing.T) {
	l := newLab(t, limits)
	down := errors.New("Agent Management đang dừng")
	for name, answers := range map[string][]error{"lần hỏi đầu": {down}, "lần hỏi lại": {nil, down}} {
		t.Run(name, func(t *testing.T) {
			_, _, err := l.SyncHolds(t.Context(), func(context.Context) (eventread.Holds, error) {
				err := answers[0]
				answers = answers[1:]
				return blocked(t, [2]int64{1, 10}), err
			})
			require.ErrorIs(t, err, down)
			require.True(t, ledger.Transient(err))
			require.EqualValues(t, 1, l.seq(t))
		})
	}
}
