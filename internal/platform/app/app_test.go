package app_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
)

// startRun chạy app.Run trong goroutine với cổng quản trị ngẫu nhiên.
// run là phần việc của service; hàm chờ tới khi run được gọi rồi trả về
// địa chỉ cổng quản trị, hàm huỷ context (giả lập tín hiệu dừng) và kênh
// nhận kết quả của app.Run.
func startRun(t *testing.T, run app.RunFunc) (addr string, stop context.CancelFunc, result <-chan error) {
	t.Helper()
	// Cổng 0: hệ điều hành chọn cổng trống, để các test chạy song song không đụng nhau.
	t.Setenv("EDR_ADMIN_ADDR", "127.0.0.1:0")
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	started := make(chan string, 1)
	res := make(chan error, 1)
	go func() {
		res <- app.Run(ctx, "test-service", &config.Base{}, func(ctx context.Context, rt *app.Runtime) error {
			started <- rt.AdminAddr()
			return run(ctx, rt)
		})
	}()
	select {
	case addr = <-started:
	case err := <-res:
		t.Fatalf("app.Run dừng trước khi gọi run: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("app.Run không gọi run sau 5 giây")
	}
	return addr, cancel, res
}

// startReady giống startRun cho một service đã khởi động xong: run gọi setup,
// rồi MarkReady, rồi chờ tín hiệu dừng. Hàm chỉ trả về sau MarkReady.
// startRun trả về ngay khi run được gọi, nên test hỏi /readyz lúc đó có thể
// còn nhận 503 "starting" trên máy chậm.
//
// Tham số:
//   - setup: đăng ký kiểm tra phụ thuộc của test vào rt trước khi sẵn sàng.
//
// Trả về như startRun. Test dừng lỗi nếu sau 5 giây vẫn chưa sẵn sàng.
func startReady(t *testing.T, setup func(rt *app.Runtime)) (addr string, stop context.CancelFunc, result <-chan error) {
	t.Helper()
	// marked đóng sau MarkReady, để test biết /readyz đã qua bước "starting".
	marked := make(chan struct{})
	addr, stop, result = startRun(t, func(ctx context.Context, rt *app.Runtime) error {
		setup(rt)
		rt.Health.MarkReady()
		close(marked)
		<-ctx.Done()
		return nil
	})
	select {
	case <-marked:
	case <-time.After(5 * time.Second):
		t.Fatal("service không sẵn sàng sau 5 giây")
	}
	return addr, stop, result
}

// status trả mã HTTP của GET http://addr/path, hoặc 0 nếu không kết nối được.
func status(addr, path string) int {
	resp, err := http.Get("http://" + addr + path)
	if err != nil {
		return 0
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode
}

// waitResult chờ app.Run trả về, tối đa 5 giây.
func waitResult(t *testing.T, res <-chan error) error {
	t.Helper()
	select {
	case err := <-res:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("app.Run không trả về sau 5 giây")
		return nil
	}
}

// Khi chạy, cổng quản trị có /healthz, /readyz và /metrics. Nhận tín hiệu
// dừng thì run được báo qua ctx, app.Run trả nil và đóng cổng quản trị.
func TestRunServesAdminAndStopsOnSignal(t *testing.T) {
	// Không đăng ký kiểm tra phụ thuộc nào: sẵn sàng là /readyz trả 200.
	addr, stop, res := startReady(t, func(*app.Runtime) {})
	for _, p := range []string{"/healthz", "/readyz", "/metrics"} {
		if c := status(addr, p); c != http.StatusOK {
			t.Errorf("GET %s = %d, mong đợi 200", p, c)
		}
	}
	stop()
	if err := waitResult(t, res); err != nil {
		t.Fatalf("app.Run trả lỗi khi dừng êm: %v", err)
	}
	if _, err := net.DialTimeout("tcp", addr, 200*time.Millisecond); err == nil {
		t.Fatal("cổng quản trị vẫn mở sau khi dừng")
	}
}

// Kiểm tra phụ thuộc do service đăng ký quyết định /readyz.
func TestReadyzUsesServiceChecks(t *testing.T) {
	// Đã sẵn sàng rồi mới hỏi, để 503 nhận được là do postgres, không phải do
	// service còn đang khởi động.
	addr, stop, res := startReady(t, func(rt *app.Runtime) {
		rt.Health.Add("postgres", func(context.Context) error { return errors.New("down") })
	})
	if c := status(addr, "/readyz"); c != http.StatusServiceUnavailable {
		t.Errorf("/readyz = %d, mong đợi 503 khi postgres lỗi", c)
	}
	stop()
	_ = waitResult(t, res)
}

// Trong lúc service đang dọn dẹp, /readyz trả 503 để không nhận việc mới,
// còn cổng quản trị vẫn mở cho tới khi run dừng hẳn.
func TestReadyzFailsWhileShuttingDown(t *testing.T) {
	release := make(chan struct{})
	addr, stop, res := startRun(t, func(ctx context.Context, _ *app.Runtime) error {
		<-ctx.Done()
		<-release // giả lập đang dọn dẹp, ví dụ chờ request đang xử lý
		return nil
	})
	stop()
	deadline := time.Now().Add(2 * time.Second)
	for status(addr, "/readyz") != http.StatusServiceUnavailable {
		if time.Now().After(deadline) {
			t.Fatal("/readyz không chuyển sang 503 sau khi nhận tín hiệu dừng")
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(release)
	if err := waitResult(t, res); err != nil {
		t.Fatalf("app.Run: %v", err)
	}
}

// run trả lỗi thì app.Run trả lỗi đó, để tiến trình thoát với mã khác 0.
func TestRunReturnsServiceError(t *testing.T) {
	_, _, res := startRun(t, func(context.Context, *app.Runtime) error {
		return errors.New("không mở được database")
	})
	err := waitResult(t, res)
	if err == nil || !strings.Contains(err.Error(), "không mở được database") {
		t.Fatalf("app.Run = %v, mong đợi lỗi của service", err)
	}
}

// run không chịu dừng thì app.Run bỏ chờ sau EDR_SHUTDOWN_TIMEOUT và trả lỗi
// quá hạn, để tiến trình không treo khi bị yêu cầu dừng.
func TestRunGivesUpAfterShutdownTimeout(t *testing.T) {
	t.Setenv("EDR_SHUTDOWN_TIMEOUT", "100ms")
	hang := make(chan struct{})
	t.Cleanup(func() { close(hang) })
	_, stop, res := startRun(t, func(context.Context, *app.Runtime) error {
		<-hang // bỏ qua ctx: giả lập service viết sai
		return nil
	})
	stop()
	err := waitResult(t, res)
	if err == nil || !strings.Contains(err.Error(), "quá hạn") {
		t.Fatalf("app.Run = %v, mong đợi lỗi quá hạn dừng", err)
	}
}

// Cấu hình sai thì app.Run trả lỗi ngay, không gọi run.
func TestRunRejectsBadConfig(t *testing.T) {
	t.Setenv("EDR_LOG_LEVEL", "verbose")
	called := false
	err := app.Run(context.Background(), "test-service", &config.Base{}, func(context.Context, *app.Runtime) error {
		called = true
		return nil
	})
	if err == nil || called {
		t.Fatalf("app.Run = %v, called = %v; mong đợi lỗi cấu hình và không gọi run", err, called)
	}
}

// EDR_SHUTDOWN_TIMEOUT không dương thì mọi bước tắt máy suy ra từ nó (hạn
// drain, hạn flush producer) bằng 0 và service luôn báo quá hạn dừng, nên
// app.Run từ chối ngay, không gọi run.
func TestRunRejectsNonPositiveShutdownTimeout(t *testing.T) {
	t.Setenv("EDR_ADMIN_ADDR", "127.0.0.1:0")
	for _, timeout := range []string{"0s", "-1s"} {
		t.Setenv("EDR_SHUTDOWN_TIMEOUT", timeout)
		called := false
		err := app.Run(context.Background(), "test-service", &config.Base{}, func(context.Context, *app.Runtime) error {
			called = true
			return nil
		})
		if err == nil || called || !strings.Contains(err.Error(), "EDR_SHUTDOWN_TIMEOUT") {
			t.Fatalf("EDR_SHUTDOWN_TIMEOUT=%s: app.Run = %v, called = %v; muốn lỗi cấu hình và không gọi run", timeout, err, called)
		}
	}
}

// Probe là lệnh healthcheck của image distroless (không có curl): trả nil khi
// /readyz đạt, lỗi khi không đạt.
func TestProbeFollowsReadyz(t *testing.T) {
	// ok đọc từ goroutine của /readyz và ghi từ test, nên dùng atomic để không race.
	var ok atomic.Bool
	ok.Store(true)
	addr, stop, res := startReady(t, func(rt *app.Runtime) {
		rt.Health.Add("dep", func(context.Context) error {
			if ok.Load() {
				return nil
			}
			return errors.New("down")
		})
	})
	if err := app.Probe(context.Background(), addr); err != nil {
		t.Errorf("Probe khi sẵn sàng = %v, mong đợi nil", err)
	}
	ok.Store(false)
	if err := app.Probe(context.Background(), addr); err == nil {
		t.Error("Probe khi phụ thuộc lỗi = nil, mong đợi lỗi")
	}
	stop()
	_ = waitResult(t, res)
}

// Service chưa báo sẵn sàng (đang mở database, chạy migration) thì /readyz trả
// 503, để orchestrator không chuyển việc tới service đang khởi động dở.
func TestReadyzFailsUntilServiceIsReady(t *testing.T) {
	ready := make(chan struct{})
	addr, stop, res := startRun(t, func(ctx context.Context, rt *app.Runtime) error {
		<-ready // giả lập đang mở database
		rt.Health.MarkReady()
		<-ctx.Done()
		return nil
	})
	if c := status(addr, "/readyz"); c != http.StatusServiceUnavailable {
		t.Errorf("/readyz khi đang khởi động = %d, mong đợi 503", c)
	}
	close(ready)
	deadline := time.Now().Add(2 * time.Second)
	for status(addr, "/readyz") != http.StatusOK {
		if time.Now().After(deadline) {
			t.Fatal("/readyz không chuyển sang 200 sau MarkReady")
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	_ = waitResult(t, res)
}

// withDatabase là cấu hình mẫu của một service có biến riêng bắt buộc.
type withDatabase struct {
	config.Base
	DatabaseURL string `env:"EDR_TEST_APP_DATABASE_URL,required"`
}

// Thiếu biến riêng bắt buộc thì service không khởi động: app.Run trả lỗi nêu
// tên biến TRƯỚC khi mở cổng quản trị. Để chứng minh thứ tự, cổng quản trị
// được đặt vào một cổng đang bị chiếm: nếu app.Run mở cổng trước khi đọc cấu
// hình, lỗi sẽ là lỗi mở cổng chứ không phải lỗi thiếu biến.
func TestRunChecksServiceConfigBeforeOpeningAdminPort(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = busy.Close() }()
	t.Setenv("EDR_ADMIN_ADDR", busy.Addr().String())

	called := false
	err = app.Run(context.Background(), "test-service", &withDatabase{}, func(context.Context, *app.Runtime) error {
		called = true
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "EDR_TEST_APP_DATABASE_URL") || called {
		t.Fatalf("app.Run = %v, called = %v; mong đợi lỗi thiếu EDR_TEST_APP_DATABASE_URL và không gọi run", err, called)
	}
}
