package agentsim

import (
	"context"
	"time"
)

// replayRecordsPerSecond là nhịp gửi bù tối đa của một Agent (kế hoạch Q22;
// 06.1 "Hàng đợi simulator"): khi nối lại sau một thời gian mất kết nối, một
// nhóm Máy cùng gửi hết hàng đợi không được dồn Gateway và broker quá nhịp này.
const replayRecordsPerSecond = 100

// replayPacer giữ nhịp gửi bù của một Agent: trung bình không quá
// replayRecordsPerSecond bản ghi mỗi giây, lô đầu tiên đi ngay. Không an toàn
// cho nhiều goroutine; một vòng gửi (Deliver, hay một phiên) giữ một bộ nhịp.
type replayPacer struct {
	// clock: đồng hồ để đọc giờ và chờ (Config.Clock).
	clock Clock
	// next: mốc sớm nhất được gửi lô kế tiếp; zero khi chưa gửi lô nào.
	next time.Time
}

// newReplayPacer tạo bộ nhịp chưa gửi lô nào.
//
// Tham số:
//   - clock: đồng hồ (Config.Clock); không nil.
func newReplayPacer(clock Clock) *replayPacer {
	return &replayPacer{clock: clock}
}

// reserve chờ tới lượt gửi một lô n bản ghi rồi ghi phần đó vào nhịp: lô kế
// tiếp phải chờ thêm n / replayRecordsPerSecond giây tính từ lúc lô này đi.
// Thời gian chờ Ack của lô trước được trừ vào, nên Ack chậm hơn nhịp thì
// không chờ thêm.
//
// Tham số:
//   - ctx: huỷ thì thôi chờ.
//   - n:   số bản ghi của lô sắp gửi, ≥ 1.
//
// Trả nil khi đã tới lượt; ctx.Err() khi bị huỷ lúc chờ.
func (p *replayPacer) reserve(ctx context.Context, n int) error {
	now := p.clock.Now()
	if wait := p.next.Sub(now); wait > 0 {
		select {
		case now = <-p.clock.After(wait):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	// n bản ghi chiếm n × 10 ms của nhịp, tính từ lúc lô này đi.
	p.next = now.Add(time.Duration(n) * time.Second / replayRecordsPerSecond)
	return nil
}
