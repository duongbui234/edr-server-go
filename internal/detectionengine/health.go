package detectionengine

// Tình huống "không lấy được phạm vi bị chặn quá 5 phút" của luật "Tình trạng phát hiện"
// (06.16 mục 8.3). Năm tình huống còn lại được sổ khớp thấy ngay trong dữ liệu của nó
// (ledger/health.go); riêng tình huống này phải đo theo thời gian ở tiến trình, vì khi
// đó chưa lượt nào đọc kho hay ghi gì.

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

const (
	// holdsAlertAfter là thời gian lỗi liên tục trước khi báo (mục 8.3). Ngắn hơn thì một
	// lần Agent Management khởi động lại cũng thành cảnh báo.
	holdsAlertAfter = 5 * time.Minute
	// holdsProbeIdle: không lượt quét nào hỏi phạm vi trong chừng này thì vòng canh tự
	// hỏi. Không có việc đến hạn thì không ai hỏi, và lỗi sẽ không được thấy.
	holdsProbeIdle = 30 * time.Second
	// holdsWatchInterval là nhịp của vòng canh.
	holdsWatchInterval = 10 * time.Second
)

// holdsWatch nhớ chuỗi lỗi hiện tại của việc lấy phạm vi bị chặn. Nhiều goroutine dùng
// chung được. Chuỗi chỉ ở bộ nhớ: khởi động lại thì tính lại 5 phút.
type holdsWatch struct {
	now func() time.Time // Đồng hồ của tiến trình.

	mu           sync.Mutex // Giữ hai giờ dưới.
	asked        time.Time  // Lần hỏi gần nhất bắt đầu, dù ai hỏi.
	failingSince time.Time  // Lần lỗi đầu tiên của chuỗi lỗi đang chạy. Zero: lần gần nhất thành công.
}

// wrap trả fetch có ghi nhận kết quả vào w. Kết quả và lỗi giữ nguyên. Lời gọi bị huỷ
// (dịch vụ đang dừng, bên gọi bỏ đi) không tính là lỗi; hết hạn thì tính.
func (w *holdsWatch) wrap(fetch ledger.FetchHolds) ledger.FetchHolds {
	return func(ctx context.Context) (eventread.Holds, error) {
		started := w.now()
		holds, err := fetch(ctx)
		w.mu.Lock()
		defer w.mu.Unlock()
		w.asked = started
		switch {
		case err == nil:
			w.failingSince = time.Time{}
		case ctx.Err() == context.Canceled:
		case w.failingSince.IsZero():
			w.failingSince = started
		}
		return holds, err
	}
}

// idle cho biết đã holdsProbeIdle không ai hỏi phạm vi.
func (w *holdsWatch) idle() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.now().Sub(w.asked) >= holdsProbeIdle
}

// down cho biết mọi lần hỏi trong hơn holdsAlertAfter qua đều lỗi.
func (w *holdsWatch) down() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return !w.failingSince.IsZero() && w.now().Sub(w.failingSince) > holdsAlertAfter
}

// runHoldsWatch mỗi holdsWatchInterval xét việc lấy phạm vi bị chặn, tới khi ctx bị huỷ.
//
// Tham số:
//   - watch:  nơi ghi kết quả mọi lần hỏi.
//   - fetch:  hàm lấy phạm vi đã bọc bằng watch.wrap, để lần tự hỏi cũng được ghi.
//   - report: Ledger.ReportHoldsDown. Được gọi mỗi nhịp khi còn lỗi; cooldown 1 giờ nằm
//     trong sổ khớp. Lỗi của nó chỉ được ghi log, nhịp sau thử lại.
//   - log:    logger của tiến trình.
func runHoldsWatch(ctx context.Context, watch *holdsWatch, fetch ledger.FetchHolds, report func(context.Context) error, log *slog.Logger) {
	ticker := time.NewTicker(holdsWatchInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if watch.idle() {
			// Không lượt quét nào đang hỏi nên không ai khác ghi vì sao hỏng. Nhiều nhất một
			// dòng mỗi holdsProbeIdle. Đang dừng thì lời gọi bị huỷ là chuyện thường.
			if _, err := fetch(ctx); err != nil && ctx.Err() == nil {
				log.WarnContext(ctx, "không lấy được phạm vi bị chặn", "err", err)
			}
		}
		if !watch.down() {
			continue
		}
		turn, cancel := context.WithTimeout(ctx, clockWatchTimeout)
		if err := report(turn); err != nil && ctx.Err() == nil {
			log.WarnContext(ctx, "chưa báo được việc không lấy được phạm vi bị chặn, sẽ thử lại", "err", err)
		}
		cancel()
	}
}
