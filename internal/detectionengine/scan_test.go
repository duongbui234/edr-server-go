package detectionengine

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

// laneTurns chạy runLane với các kết quả lượt cho trước rồi trả giờ bắt đầu của
// từng lượt, tính từ lượt đầu. Hết danh sách thì vòng được dừng.
func laneTurns(t *testing.T, results ...pace) []time.Duration {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	var (
		start = time.Now()
		at    []time.Duration
	)
	runLane(ctx, func(context.Context) pace {
		at = append(at, time.Since(start))
		if len(at) == len(results) {
			stop() // Vòng phải thấy tín hiệu này rồi trả về; không trả thì synctest báo bế tắc.
		}
		return results[len(at)-1]
	})
	return at
}

// TestLaneKeepsReadingWhileWorkRemains kiểm vòng quét làm tiếp ngay khi còn việc và
// chỉ nghỉ một nhịp ngắn khi hết: đọc bù 2 giờ có 24 lát, chờ giữa các lát thì
// cảnh báo tới muộn thêm từng ấy lần chờ.
func TestLaneKeepsReadingWhileWorkRemains(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		at := laneTurns(t, next, next, next, rest, next, rest)
		require.Zero(t, at[3], "còn việc thì không chờ")
		require.Equal(t, idleWait, at[4], "hết việc thì nghỉ một nhịp")
		require.Equal(t, idleWait, at[5])
		require.LessOrEqual(t, idleWait, time.Second/2, "luật tức thời đến hạn mỗi giây, nghỉ lâu hơn thì trễ")
	})
}

// TestLaneBacksOffWhileStoresAreDown kiểm khi hạ tầng lỗi, vòng chờ 1, 2, 4… tới
// 30 giây (LLD 06.16 mục 6.3), ngắn hơn tối đa một nửa vì jitter, và về lại 1 giây
// chỉ sau một lượt chạy được.
func TestLaneBacksOffWhileStoresAreDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		at := laneTurns(t, down, down, down, down, down, down, down, rest, down, next, down, next)
		for i, longest := range []time.Duration{1, 2, 4, 8, 16, 30, 30} {
			longest *= time.Second
			gap := at[i+1] - at[i]
			require.LessOrEqual(t, gap, longest, "lần chờ %d", i+1)
			require.GreaterOrEqual(t, gap, longest/2, "lần chờ %d", i+1)
		}
		require.GreaterOrEqual(t, at[9]-at[8], 15*time.Second, "không có việc đến hạn chưa chứng minh kho đã sống lại")
		require.LessOrEqual(t, at[11]-at[10], time.Second, "một lượt chạy được thì tính lại từ đầu")
	})
}

// TestSharedGoroutineTakesTurns kiểm goroutine dùng chung cho hai loại việc (quét bù và
// chạy thử): cả hai còn việc thì luân phiên, để một lượt thử 7 ngày không giữ quét bù
// đứng chờ và ngược lại; một loại hết việc thì loại kia chạy liền; kho đang lỗi thì không
// hỏi thêm loại thứ hai, vì nó đọc cùng kho.
func TestSharedGoroutineTakesTurns(t *testing.T) {
	for _, tc := range []struct {
		name              string
		backfill, preview pace     // Kết quả mỗi lần loại việc đó được hỏi.
		ran               []string // Những loại được hỏi qua hai lượt liền.
		want              pace     // Kết quả của lượt thứ hai.
	}{
		{name: "cả hai còn việc thì luân phiên", backfill: next, preview: next, ran: []string{"quét bù", "chạy thử"}, want: next},
		{name: "quét bù hết việc thì chạy thử chạy liền", backfill: rest, preview: next, ran: []string{"quét bù", "chạy thử", "quét bù", "chạy thử"}, want: next},
		{name: "chạy thử hết việc thì quét bù chạy liền", backfill: next, preview: rest, ran: []string{"quét bù", "chạy thử", "quét bù"}, want: next},
		{name: "cả hai hết việc thì nghỉ", backfill: rest, preview: rest, ran: []string{"quét bù", "chạy thử", "quét bù", "chạy thử"}, want: rest},
		{name: "kho lỗi thì không hỏi loại còn lại", backfill: down, preview: down, ran: []string{"quét bù", "chạy thử"}, want: down},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var ran []string
			kind := func(name string, result pace) func(context.Context) pace {
				return func(context.Context) pace {
					ran = append(ran, name)
					return result
				}
			}
			turn := takeTurns(kind("quét bù", tc.backfill), kind("chạy thử", tc.preview))
			turn(t.Context())
			require.Equal(t, tc.want, turn(t.Context()))
			require.Equal(t, tc.ran, ran)
		})
	}
}
