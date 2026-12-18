package health_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/duongbui234/edr-server-go/internal/platform/health"
)

// get gọi handler bằng request GET tới path, trả mã HTTP và thân JSON đã giải mã.
func get(t *testing.T, h http.Handler, path string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("%s trả thân không phải JSON: %q", path, rec.Body.String())
	}
	return rec.Code, body
}

// /healthz chỉ trả lời "tiến trình còn sống": luôn 200, kể cả khi phụ thuộc
// lỗi. Nếu /healthz báo lỗi theo database, Kubernetes sẽ khởi động lại
// service chỉ vì database chậm, làm tình hình tệ hơn.
func TestHealthzIgnoresDependencies(t *testing.T) {
	c := health.New()
	c.Add("postgres", func(context.Context) error { return errors.New("down") })
	code, _ := get(t, c.Handler(), "/healthz")
	if code != http.StatusOK {
		t.Fatalf("/healthz = %d, mong đợi 200", code)
	}
}

// Mọi kiểm tra đạt thì /readyz trả 200.
func TestReadyzOKWhenAllChecksPass(t *testing.T) {
	c := health.New()
	c.Add("postgres", func(context.Context) error { return nil })
	c.MarkReady()
	code, body := get(t, c.Handler(), "/readyz")
	if code != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("/readyz = %d %v, mong đợi 200 ok", code, body)
	}
}

// Một kiểm tra lỗi thì /readyz trả 503 và nêu tên kiểm tra lỗi, để người
// vận hành biết phụ thuộc nào hỏng mà không phải đọc log.
func TestReadyzNamesFailingCheck(t *testing.T) {
	c := health.New()
	c.Add("postgres", func(context.Context) error { return errors.New("connection refused") })
	c.Add("redpanda", func(context.Context) error { return nil })
	c.MarkReady()
	code, body := get(t, c.Handler(), "/readyz")
	if code != http.StatusServiceUnavailable {
		t.Fatalf("/readyz = %d, mong đợi 503", code)
	}
	checks, _ := body["checks"].(map[string]any)
	if checks["postgres"] != "connection refused" || checks["redpanda"] != "ok" {
		t.Fatalf("checks = %v", checks)
	}
}

// Kiểm tra treo không được làm /readyz treo theo: quá hạn thì coi là lỗi.
func TestReadyzTimesOutSlowCheck(t *testing.T) {
	c := health.New(health.WithCheckTimeout(50 * time.Millisecond))
	c.Add("slow", func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() })
	c.MarkReady()
	start := time.Now()
	code, _ := get(t, c.Handler(), "/readyz")
	if code != http.StatusServiceUnavailable {
		t.Fatalf("/readyz = %d, mong đợi 503", code)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("/readyz chờ %v, không cắt theo hạn", time.Since(start))
	}
}

// Khi service bắt đầu dừng, /readyz trả 503 ngay dù phụ thuộc vẫn tốt, để bộ
// chia tải ngừng gửi việc mới trong lúc service dọn dẹp.
func TestReadyzFailsWhileShuttingDown(t *testing.T) {
	c := health.New()
	c.Add("postgres", func(context.Context) error { return nil })
	c.MarkReady()
	c.MarkShuttingDown()
	code, body := get(t, c.Handler(), "/readyz")
	if code != http.StatusServiceUnavailable || body["status"] != "shutting_down" {
		t.Fatalf("/readyz = %d %v, mong đợi 503 shutting_down", code, body)
	}
}

// Service chưa báo sẵn sàng (đang mở kết nối, chạy migration) thì /readyz trả
// 503 "starting", kể cả khi chưa đăng ký kiểm tra nào. Không có cổng này,
// /readyz trả 200 ngay khi cổng quản trị mở, trước khi database được kiểm.
func TestReadyzFailsUntilMarkedReady(t *testing.T) {
	c := health.New()
	code, body := get(t, c.Handler(), "/readyz")
	if code != http.StatusServiceUnavailable || body["status"] != "starting" {
		t.Fatalf("/readyz trước MarkReady = %d %v, mong đợi 503 starting", code, body)
	}
	c.MarkReady()
	if code, _ := get(t, c.Handler(), "/readyz"); code != http.StatusOK {
		t.Fatalf("/readyz sau MarkReady = %d, mong đợi 200", code)
	}
}
