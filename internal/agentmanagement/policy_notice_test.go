package agentmanagement

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// noticeRun là một vòng phát thông báo chạy trong synctest, với kho và bus giả. Mỗi nhóm có perGroup Agent online.
type noticeRun struct {
	*PolicyNotices
	perGroup int
	seen     sync.Mutex                // Giữ các trường dưới: vòng nền ghi, bài thử đọc.
	fail     error                     // Lỗi của câu tìm Agent online.
	asked    [][2]int                  // Số nhóm và số Agent của từng lần tìm.
	sent     []uuid.UUID               // Các Agent đã được báo, theo thứ tự.
	at       []time.Duration           // Giờ báo từng Agent, tính từ lúc dựng.
	members  map[uuid.UUID][]uuid.UUID // Agent của từng nhóm, sinh khi hỏi lần đầu.
	stop     func()                    // Dừng vòng và chờ nó thoát; trả về ngay khi vòng đã thoát.
}

// startNotices chạy vòng phát. Gọi trong synctest.Test.
func startNotices(t *testing.T, perGroup int) *noticeRun {
	t.Helper()
	r := &noticeRun{perGroup: perGroup, members: map[uuid.UUID][]uuid.UUID{}}
	start := time.Now()
	r.PolicyNotices = NewPolicyNotices(nil, nil, time.Now, slog.New(slog.DiscardHandler))
	r.online = func(_ context.Context, groups, agents []uuid.UUID) ([]uuid.UUID, error) {
		r.seen.Lock()
		defer r.seen.Unlock()
		r.asked = append(r.asked, [2]int{len(groups), len(agents)})
		out := slices.Clone(agents)
		for _, group := range groups {
			for len(r.members[group]) < r.perGroup {
				r.members[group] = append(r.members[group], uuid.New())
			}
			out = append(out, r.members[group]...)
		}
		return out[:min(len(out), maxPolicyNotices)], r.fail
	}
	r.publish = func(_ context.Context, id uuid.UUID) {
		r.seen.Lock()
		defer r.seen.Unlock()
		r.sent, r.at = append(r.sent, id), append(r.at, time.Since(start))
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); r.Run(ctx) }()
	r.stop = func() { cancel(); <-done }
	t.Cleanup(r.stop)
	return r
}

// told chờ vòng nền đứng yên rồi trả các Agent đã được báo, theo thứ tự.
func (r *noticeRun) told() []uuid.UUID {
	synctest.Wait()
	r.seen.Lock()
	defer r.seen.Unlock()
	return slices.Clone(r.sent)
}

// breakStore đặt lỗi cho các lần tìm Agent online kế tiếp; nil là kho chạy lại.
func (r *noticeRun) breakStore(err error) {
	r.seen.Lock()
	defer r.seen.Unlock()
	r.fail = err
}

// Bên sửa policy không chờ gì; vòng nền báo 1.000 Agent trong 10 giây, 100 Agent mỗi giây (LLD 9.3 mục 19 bước 2).
func TestPolicyNoticesArePacedInBackground(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := startNotices(t, maxPolicyNotices)
		before := time.Now()
		r.groupsChanged([]uuid.UUID{uuid.New()})
		require.Zero(t, time.Since(before), "người lưu nhận trả lời ngay")
		time.Sleep(time.Second)
		require.InDelta(t, 100, len(r.told()), 1)
		time.Sleep(10 * time.Second)
		require.Len(t, r.told(), maxPolicyNotices)
		require.Less(t, r.at[len(r.at)-1], 10*time.Second)
	})
}

// Các lần sửa dồn dập gộp thành một lượt; lần sửa tới trong lúc đang phát có lượt riêng, vì Agent đã được báo ở
// lượt trước có thể đã lấy policy cũ.
func TestPolicyNoticesMergeWhileBusy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := startNotices(t, 100) // Một nhóm phát trong một giây.
		group, other, moved := uuid.New(), uuid.New(), uuid.New()
		r.groupsChanged([]uuid.UUID{group})
		synctest.Wait()
		r.groupsChanged([]uuid.UUID{group, other})
		r.groupsChanged([]uuid.UUID{other})
		r.agentsMoved([]uuid.UUID{moved})
		time.Sleep(5 * time.Second)
		sent := r.told()
		require.Equal(t, [][2]int{{1, 0}, {2, 1}}, r.asked)
		require.Len(t, sent, 301)
		require.Equal(t, moved, sent[100])
	})
}

// Dịch vụ tắt giữa lúc đang phát: vòng thoát ngay và bỏ phần còn lại, không giữ quá trình tắt. Lời gọi tới sau
// đó, từ một RPC còn đang chạy nốt, không treo và không phát gì.
func TestPolicyNoticesStopImmediately(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := startNotices(t, maxPolicyNotices)
		r.groupsChanged([]uuid.UUID{uuid.New()})
		time.Sleep(time.Second)
		before := time.Now()
		r.stop()
		require.Zero(t, time.Since(before))
		sent := len(r.told())
		require.Less(t, sent, 110)
		r.groupsChanged([]uuid.UUID{uuid.New()})
		r.agentsMoved([]uuid.UUID{uuid.New()})
		time.Sleep(time.Minute)
		require.Len(t, r.told(), sent)
	})
}

// Không tìm được Agent online thì bỏ lượt đó, vòng vẫn chạy cho lần sửa sau.
func TestPolicyNoticesSurviveDatabaseError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := startNotices(t, 1)
		r.breakStore(errors.New("kho dừng"))
		r.groupsChanged([]uuid.UUID{uuid.New()})
		require.Empty(t, r.told())
		r.breakStore(nil)
		r.groupsChanged([]uuid.UUID{uuid.New()})
		require.Len(t, r.told(), 1)
	})
}

// Server dựng không có Redpanda dùng PolicyNotices nil; danh sách rỗng không đánh thức vòng nền.
func TestPolicyNoticesIgnoreNothingToDo(t *testing.T) {
	var none *PolicyNotices
	none.groupsChanged([]uuid.UUID{uuid.New()})
	none.agentsMoved([]uuid.UUID{uuid.New()})
	synctest.Test(t, func(t *testing.T) {
		r := startNotices(t, 1)
		r.groupsChanged(nil)
		r.agentsMoved([]uuid.UUID{})
		require.Empty(t, r.told())
		require.Empty(t, r.asked)
	})
}
