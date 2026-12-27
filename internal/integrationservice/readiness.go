package integrationservice

import (
	"context"
	"sync"
	"time"
)

// unreadableLimit là thời gian PostgreSQL không đọc được mà dịch vụ vẫn còn báo sẵn
// sàng (06.22 mục 13). Một lần PostgreSQL khởi động lại không làm dịch vụ bị cắt việc.
const unreadableLimit = time.Minute

// storeReadiness là kiểm tra "postgres" của /readyz: chỉ báo hỏng khi đã quá
// unreadableLimit kể từ lần ping được gần nhất. /readyz có thể được hỏi song song
// nên phần nhớ giờ có khoá.
type storeReadiness struct {
	ping func(context.Context) error // Hỏi PostgreSQL, là db.PingContext khi chạy thật.
	now  func() time.Time            // Đồng hồ, test tiêm đồng hồ giả.

	mu     sync.Mutex // Khoá lastOK.
	lastOK time.Time  // Lần ping được gần nhất; lúc dựng là lúc vừa mở được kết nối.
}

// newStoreReadiness dựng kiểm tra trên ping và đồng hồ now. Gọi ngay sau khi mở được
// PostgreSQL, vì lúc đó được tính là lần đọc được đầu tiên.
func newStoreReadiness(ping func(context.Context) error, now func() time.Time) *storeReadiness {
	return &storeReadiness{ping: ping, now: now, lastOK: now()}
}

// Check ping PostgreSQL trong hạn của ctx. Trả nil khi ping được, hoặc mới không ping
// được chưa quá unreadableLimit; quá hạn thì trả lỗi của lần ping vừa rồi.
func (r *storeReadiness) Check(ctx context.Context) error {
	err := r.ping(ctx) // Ngoài khoá: ping chậm không chặn lượt kiểm khác.
	r.mu.Lock()
	defer r.mu.Unlock()
	if err == nil {
		r.lastOK = r.now()
		return nil
	}
	if r.now().Sub(r.lastOK) <= unreadableLimit {
		return nil
	}
	return err
}
