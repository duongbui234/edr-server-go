package integrationservice

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

// Việc ghi của vòng kéo sống tiếp khi service dừng, nhưng chỉ thêm đúng khoảng được cấp: quá khoảng đó thì tiến trình
// lỡ hạn EDR_SHUTDOWN_TIMEOUT.
func TestOutliveGivesAWriteOnlyTheGraceAfterStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		out, cancel := outlive(ctx, time.Minute, 3*time.Second)
		defer cancel()

		stop()
		time.Sleep(3*time.Second - time.Millisecond)
		synctest.Wait()
		require.NoError(t, out.Err(), "còn trong khoảng được thêm")
		time.Sleep(time.Millisecond)
		synctest.Wait()
		require.Error(t, out.Err(), "hết khoảng được thêm")

		// Việc bắt đầu khi service đã đang dừng cũng chỉ có đúng khoảng đó.
		late, done := outlive(ctx, time.Minute, 3*time.Second)
		defer done()
		time.Sleep(3 * time.Second)
		synctest.Wait()
		require.Error(t, late.Err())
	})
}

// Service không dừng thì hạn riêng của việc ghi vẫn giữ nguyên.
func TestOutliveKeepsItsOwnLimitWhileRunning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, cancel := outlive(t.Context(), time.Minute, 3*time.Second)
		defer cancel()

		time.Sleep(time.Minute - time.Millisecond)
		synctest.Wait()
		require.NoError(t, out.Err())
		time.Sleep(time.Millisecond)
		synctest.Wait()
		require.ErrorIs(t, out.Err(), context.DeadlineExceeded)
	})
}
