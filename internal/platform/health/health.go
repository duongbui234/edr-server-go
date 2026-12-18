// Package health cung cấp hai endpoint kiểm sức khoẻ cho mọi service:
//
//   - /healthz (liveness): tiến trình còn sống và trả lời được. Luôn 200.
//     Orchestrator (Compose, Kubernetes) dùng để quyết định có khởi động lại
//     tiến trình không, nên không được phụ thuộc database hay service khác.
//   - /readyz (readiness): service sẵn sàng nhận việc chưa. Chạy mọi kiểm tra
//     phụ thuộc mà service đăng ký (ping PostgreSQL, gọi được service khác…).
//     Lỗi thì 503, bộ chia tải tạm không gửi việc tới bản này.
package health

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// CheckFunc kiểm một phụ thuộc. Trả nil nếu phụ thuộc dùng được, trả lỗi
// (thông điệp ngắn, không chứa bí mật) nếu không. Phải tôn trọng ctx: khi ctx
// hết hạn thì dừng và trả lỗi.
type CheckFunc func(ctx context.Context) error

// Checker giữ danh sách kiểm tra và trạng thái đang dừng của một service.
// Dùng chung giữa nhiều goroutine được.
type Checker struct {
	// mu khoá checks, vì service có thể Add trong lúc /readyz đang chạy.
	mu sync.RWMutex
	// checks: tên kiểm tra → hàm kiểm. Tên hiện trong thân /readyz.
	checks map[string]CheckFunc
	// timeout: thời gian tối đa cho cả lượt kiểm của một request /readyz.
	timeout time.Duration
	// ready: true sau khi service báo đã khởi động xong (MarkReady). Trước
	// đó /readyz trả 503 "starting", vì cổng quản trị mở trước khi service
	// kịp kết nối database và đăng ký kiểm tra.
	// atomic.Bool để đọc ghi từ nhiều goroutine mà không cần khoá.
	ready atomic.Bool
	// shuttingDown: true sau khi service bắt đầu dừng; /readyz trả 503 ngay.
	shuttingDown atomic.Bool
}

// Option chỉnh một thuộc tính của Checker khi tạo.
type Option func(*Checker)

// WithCheckTimeout đặt thời gian tối đa cho các kiểm tra của một lượt /readyz.
//
// Tham số:
//   - d: thời gian tối đa; quá hạn thì kiểm tra đang chạy bị coi là lỗi.
func WithCheckTimeout(d time.Duration) Option { return func(c *Checker) { c.timeout = d } }

// New tạo Checker chưa có kiểm tra nào. Mặc định mỗi lượt /readyz được tối
// đa 2 giây, ngắn hơn chu kỳ healthcheck thường gặp (5–10 giây).
//
// Tham số:
//   - opts: các tuỳ chọn như WithCheckTimeout.
func New(opts ...Option) *Checker {
	c := &Checker{checks: map[string]CheckFunc{}, timeout: 2 * time.Second}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Add đăng ký một kiểm tra phụ thuộc cho /readyz.
//
// Tham số:
//   - name: tên ngắn của phụ thuộc, ví dụ "postgres". Trùng tên thì ghi đè.
//   - fn:   hàm kiểm.
func (c *Checker) Add(name string, fn CheckFunc) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.checks[name] = fn
}

// MarkReady báo service đã khởi động xong: đã mở phụ thuộc và đăng ký đủ
// kiểm tra bằng Add. Từ đây /readyz chạy các kiểm tra để quyết định.
// Service gọi một lần, ở cuối bước khởi động.
func (c *Checker) MarkReady() { c.ready.Store(true) }

// MarkShuttingDown báo service đã bắt đầu dừng. Từ đây /readyz luôn trả 503.
// Gọi một lần, ngay khi nhận tín hiệu dừng, trước khi dọn dẹp.
func (c *Checker) MarkShuttingDown() { c.shuttingDown.Store(true) }

// response là thân JSON của /healthz và /readyz.
type response struct {
	// Status: "ok", "starting" (chưa MarkReady), "unavailable" (có kiểm tra
	// lỗi) hoặc "shutting_down".
	Status string `json:"status"`
	// Checks: tên kiểm tra → "ok" hoặc thông điệp lỗi. Bỏ trống ở /healthz.
	Checks map[string]string `json:"checks,omitempty"`
}

// Handler trả http.Handler phục vụ /healthz và /readyz, để gắn vào cổng
// quản trị của service.
func (c *Checker) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		write(w, http.StatusOK, response{Status: "ok"})
	})
	mux.HandleFunc("GET /readyz", c.serveReady)
	return mux
}

// serveReady chạy mọi kiểm tra song song trong hạn c.timeout và trả kết quả.
// 200 khi tất cả đạt; 503 khi service đang dừng, chưa khởi động xong, hoặc
// có kiểm tra lỗi. Kiểm "đang dừng" trước, vì service đang dừng thì không
// cần biết nó từng khởi động xong hay chưa.
//
// Tham số (chuẩn của http.HandlerFunc):
//   - w: nơi ghi phản hồi JSON.
//   - r: request; r.Context() bị huỷ khi client ngắt, kéo theo các kiểm tra.
func (c *Checker) serveReady(w http.ResponseWriter, r *http.Request) {
	if !c.ready.Load() && !c.shuttingDown.Load() {
		write(w, http.StatusServiceUnavailable, response{Status: "starting"})
		return
	}
	if c.shuttingDown.Load() {
		write(w, http.StatusServiceUnavailable, response{Status: "shutting_down"})
		return
	}
	// Chép danh sách rồi nhả khoá ngay, để kiểm tra chậm không giữ khoá.
	c.mu.RLock()
	checks := make(map[string]CheckFunc, len(c.checks))
	for k, v := range c.checks {
		checks[k] = v
	}
	c.mu.RUnlock()

	// Hạn chung cho cả lượt; client ngắt kết nối thì r.Context() cũng huỷ.
	ctx, cancel := context.WithTimeout(r.Context(), c.timeout)
	defer cancel()

	// Chạy song song để tổng thời gian bằng kiểm tra chậm nhất, không phải tổng.
	results := make(map[string]string, len(checks))
	var resMu sync.Mutex
	var wg sync.WaitGroup
	for name, fn := range checks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			msg := "ok"
			if err := runCheck(ctx, fn); err != nil {
				msg = err.Error()
			}
			resMu.Lock()
			results[name] = msg
			resMu.Unlock()
		}()
	}
	wg.Wait()

	status, code := "ok", http.StatusOK
	for _, msg := range results {
		if msg != "ok" {
			status, code = "unavailable", http.StatusServiceUnavailable
			break
		}
	}
	write(w, code, response{Status: status, Checks: results})
}

// runCheck chạy fn nhưng trả về ngay khi ctx hết hạn, kể cả khi fn viết sai
// và không tôn trọng ctx. Goroutine của fn khi đó tự kết thúc sau.
//
// Tham số:
//   - ctx: hạn của lượt /readyz; truyền tiếp cho fn.
//   - fn:  kiểm tra cần chạy.
//
// Trả lỗi của fn, hoặc ctx.Err() (DeadlineExceeded, Canceled) nếu hết hạn trước.
func runCheck(ctx context.Context, fn CheckFunc) error {
	// Kênh có đệm 1 để goroutine của fn không bị kẹt khi không ai đọc nữa.
	done := make(chan error, 1)
	go func() { done <- fn(ctx) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// write ghi thân JSON với mã HTTP cho trước. Đặt Cache-Control để proxy
// không trả kết quả cũ.
//
// Tham số:
//   - w:    nơi ghi phản hồi.
//   - code: mã HTTP (200 hoặc 503).
//   - body: nội dung trả về.
func write(w http.ResponseWriter, code int, body response) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}
