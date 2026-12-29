package updateservice

// Phần chung của các vòng báo cho bên nhận gói (06.20 mục 8.4): nhịp báo, và đã bao lâu chưa báo được.

import (
	"context"
	"database/sql"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	// syncInterval là nhịp báo khi không có gì thay đổi.
	syncInterval = 60 * time.Second
	// overdueAfter: quá thời gian này chưa báo được thì trang hiện cảnh báo.
	overdueAfter = 5 * time.Minute
)

// syncedAt trả giờ của lần báo được gần nhất cho receiver, để hiện trên trang; Valid là false khi chưa lần
// nào. Trả lỗi của PostgreSQL.
func (p *Packages) syncedAt(ctx context.Context, receiver string) (sql.Null[time.Time], error) {
	var at sql.Null[time.Time]
	if err := p.db.QueryRowContext(ctx, `SELECT synced_at FROM package_sync WHERE receiver = $1`, receiver).Scan(&at); err != nil {
		return at, fmt.Errorf("đọc giờ báo gần nhất: %w", err)
	}
	return at, nil
}

// syncAge nhớ lần báo được gần nhất cho một bên nhận trong tiến trình này. Mốc nằm trong bộ nhớ chứ không
// lấy từ package_sync: time.Time của tiến trình mang cả đồng hồ đơn điệu, nên người vận hành chỉnh giờ máy
// không làm cảnh báo hiện sai.
type syncAge struct {
	now  func() time.Time          // Đồng hồ.
	last atomic.Pointer[time.Time] // Lần báo được gần nhất; lúc đầu là giờ khởi động.
}

// newSyncAge bắt đầu tính từ bây giờ, và đăng ký số đo cho bên nhận receiver.
func newSyncAge(metrics prometheus.Registerer, receiver string, now func() time.Time) *syncAge {
	a := &syncAge{now: now}
	a.reset()
	// edr_update_sync_age_seconds > 300: bên nhận dừng, hoặc hai dịch vụ lệch bản. Gói mới nhập chưa tới
	// được bên đó.
	metrics.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Name:        "edr_update_sync_age_seconds",
		Help:        "Số giây từ lần gần nhất báo được danh sách gói cho bên nhận, hoặc từ lúc khởi động.",
		ConstLabels: prometheus.Labels{"receiver": receiver},
	}, func() float64 { return a.get().Seconds() }))
	return a
}

// reset ghi rằng vừa báo được.
func (a *syncAge) reset() {
	now := a.now()
	a.last.Store(&now)
}

// get trả thời gian từ lần báo được gần nhất.
func (a *syncAge) get() time.Duration { return a.now().Sub(*a.last.Load()) }
