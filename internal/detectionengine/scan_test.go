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
