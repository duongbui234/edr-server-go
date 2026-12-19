// Package app là khung chạy chung cho mọi service backend.
//
// Mỗi service chỉ viết phần nghiệp vụ dưới dạng một RunFunc. Package này lo
// phần lặp lại ở mọi service: đọc cấu hình chung, tạo logger, bật trace, tạo
// registry metric, mở cổng quản trị (/healthz, /readyz, /metrics), bắt tín
// hiệu dừng và tắt êm trong hạn. Nhờ vậy mọi service vận hành giống nhau.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/health"
	"github.com/duongbui234/edr-server-go/internal/platform/logging"
	"github.com/duongbui234/edr-server-go/internal/platform/tracing"
)

// Config là struct cấu hình của một service: struct có tag `env` và nhúng
// config.Base (nhờ đó có hàm Shared). Khung chạy đọc toàn bộ struct này từ
// biến môi trường trước khi mở bất cứ cổng nào.
type Config interface {
	// Shared trả phần cấu hình chung (mức log, cổng quản trị, hạn dừng…).
	Shared() config.Base
}

// Runtime là những thứ khung chạy cấp cho service.
type Runtime struct {
	// Log: logger JSON đã gắn tên service.
	Log *slog.Logger
	// Health: nơi service đăng ký kiểm tra phụ thuộc cho /readyz, và báo đã
	// khởi động xong bằng Health.MarkReady(). Chưa báo thì /readyz trả 503.
	Health *health.Checker
	// Metrics: registry Prometheus riêng của service; service đăng ký
	// counter, histogram của mình vào đây. Dùng registry riêng thay vì
	// registry toàn cục để test không bị lẫn metric giữa các lần chạy.
	Metrics *prometheus.Registry

	// adminAddr: địa chỉ thật của cổng quản trị sau khi mở (khi cấu hình
	// cổng 0 thì đây là cổng hệ điều hành chọn).
	adminAddr string
}

// AdminAddr trả địa chỉ thật của cổng quản trị, dạng "127.0.0.1:9090".
func (rt *Runtime) AdminAddr() string { return rt.adminAddr }

// RunFunc là phần việc chính của một service.
//
// Nó mở phụ thuộc (database…), đăng ký kiểm tra vào rt.Health, gọi
// rt.Health.MarkReady(), rồi chạy tới khi ctx bị huỷ (service nhận tín hiệu dừng), lúc đó phải ngừng
// nhận việc mới, xong việc đang làm, đóng kết nối, rồi trả nil. Trả lỗi khi
// không chạy tiếp được (ví dụ không mở được database); khi đó tiến trình thoát
// với mã khác 0 để orchestrator khởi động lại.
type RunFunc func(ctx context.Context, rt *Runtime) error

// Main là hàm main của mọi binary service: chạy Run với context bị huỷ khi
// nhận SIGINT (Ctrl+C) hoặc SIGTERM (docker stop, Kubernetes), rồi thoát với
// mã 0 nếu thành công, 1 nếu lỗi.
//
// Lệnh con "healthcheck" (dùng trong HEALTHCHECK của image distroless, nơi
// không có curl) gọi /readyz của chính tiến trình đang chạy trong container
// và thoát 0 hoặc 1.
//
// Tham số:
//   - name: tên service, ghi vào log, metric và trace.
//   - cfg:  con trỏ tới struct cấu hình của service; Run điền giá trị vào,
//     và run đọc lại qua biến đã truyền (closure ở hàm main của binary).
//   - run:  phần việc của service.
func Main(name string, cfg Config, run RunFunc) {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		// Healthcheck chỉ cần cổng quản trị, nên chỉ đọc phần chung: không
		// đòi các biến riêng (mật khẩu database…) của service.
		var base config.Base
		if err := config.Load(&base); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := Probe(context.Background(), localAddr(base.AdminAddr)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := Run(ctx, name, cfg, run)
	stop()
	if err != nil {
		// Logger của Run có thể chưa tạo được (lỗi cấu hình), nên ghi thẳng stderr.
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		os.Exit(1)
	}
}

// Run dựng khung chạy, gọi run, và tắt êm khi ctx bị huỷ.
//
// Trình tự khởi động:
//  1. Đọc toàn bộ cấu hình của service. Thiếu biến bắt buộc thì dừng ở đây,
//     chưa mở cổng nào.
//  2. Tạo logger, trace, metric; mở cổng quản trị (/readyz trả 503 "starting").
//  3. Gọi run; run gọi rt.Health.MarkReady() khi xong khởi động.
//
// Trình tự dừng:
//  1. ctx bị huỷ → /readyz chuyển 503 ngay (không nhận việc mới).
//  2. Chờ run trả về, tối đa ShutdownTimeout.
//  3. Đóng cổng quản trị, gửi nốt trace.
//
// Tham số:
//   - ctx:  huỷ khi service phải dừng; Main nối nó với tín hiệu hệ điều hành.
//   - name: tên service.
//   - cfg:  con trỏ tới struct cấu hình của service (nhúng config.Base).
//   - run:  phần việc của service.
//
// Trả lỗi khi: cấu hình sai (kể cả EDR_SHUTDOWN_TIMEOUT không dương); không
// bật được trace; không mở được cổng quản trị; run trả lỗi; hoặc run không
// dừng trong hạn ("quá hạn").
func Run(ctx context.Context, name string, cfg Config, run RunFunc) error {
	if err := config.Load(cfg); err != nil {
		return err
	}
	base := cfg.Shared()
	// Hạn drain (2/3) và phần còn lại cho các bước dọn cuối (1/3) đều suy ra
	// từ ShutdownTimeout. Giá trị không dương làm mọi hạn đó bằng 0: service
	// luôn báo quá hạn dừng và producer bỏ tin chưa gửi, nên từ chối ngay.
	if base.ShutdownTimeout <= 0 {
		return fmt.Errorf("EDR_SHUTDOWN_TIMEOUT phải là một khoảng thời gian dương, đang là %v", base.ShutdownTimeout)
	}
	log := logging.New(os.Stderr, name, base.LogLevel)

	shutdownTracing, err := tracing.Setup(ctx, name, base.OTLPEndpoint)
	if err != nil {
		return err
	}

	reg := prometheus.NewRegistry()
	// Metric chuẩn của tiến trình Go: số goroutine, bộ nhớ, GC, CPU, số file mở.
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))

	rt := &Runtime{Log: log, Health: health.New(), Metrics: reg}

	// Cổng quản trị. Handler của Checker tự định tuyến /healthz và /readyz bên
	// trong nó, nên cùng một handler được gắn cho cả hai đường dẫn.
	mux := http.NewServeMux()
	healthHandler := rt.Health.Handler()
	mux.Handle("/healthz", healthHandler)
	mux.Handle("/readyz", healthHandler)
	mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{
		// Registry: nơi ghi metric nội bộ của chính handler /metrics (số lần
		// gọi, lỗi khi gom metric), để lỗi của /metrics cũng đo được.
		Registry: reg,
	}))
	// ListenConfig.Listen nhận ctx: huỷ trước khi mở xong thì dừng ngay.
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", base.AdminAddr)
	if err != nil {
		return fmt.Errorf("mở cổng quản trị %s: %w", base.AdminAddr, err)
	}
	rt.adminAddr = ln.Addr().String()
	admin := &http.Server{
		// Handler: bộ định tuyến của cổng quản trị ở trên.
		Handler: mux,
		// Chặn client mở kết nối rồi gửi header nhỏ giọt để giữ tài nguyên.
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		// ErrServerClosed là kết quả bình thường của admin.Shutdown, không phải lỗi.
		if err := admin.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("cổng quản trị dừng bất thường", "err", err)
		}
	}()
	log.Info("service khởi động", "admin_addr", rt.adminAddr)

	// run chạy trong goroutine riêng để Run vừa chờ run vừa chờ tín hiệu dừng.
	// Kênh có đệm 1: nếu Run đã bỏ chờ vì quá hạn, goroutine vẫn gửi được và kết thúc.
	runDone := make(chan error, 1)
	go func() { runDone <- run(ctx, rt) }()

	var runErr error
	select {
	case runErr = <-runDone:
		// run tự dừng trước khi có tín hiệu: thường là lỗi khởi động.
	case <-ctx.Done():
		log.Info("nhận tín hiệu dừng")
		rt.Health.MarkShuttingDown()
		select {
		case runErr = <-runDone:
		case <-time.After(base.ShutdownTimeout):
			runErr = fmt.Errorf("quá hạn dừng %v: service chưa dừng xong", base.ShutdownTimeout)
		}
	}

	// Dọn dẹp phần của khung chạy với hạn riêng, vì ctx gốc đã bị huỷ.
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := admin.Shutdown(cleanupCtx); err != nil {
		runErr = errors.Join(runErr, fmt.Errorf("đóng cổng quản trị: %w", err))
	}
	if err := shutdownTracing(cleanupCtx); err != nil {
		runErr = errors.Join(runErr, fmt.Errorf("gửi nốt trace: %w", err))
	}
	if runErr != nil {
		log.Error("service dừng với lỗi", "err", runErr)
		return runErr
	}
	log.Info("service đã dừng")
	return nil
}

// Probe gọi /readyz ở addr và trả nil nếu được 200.
// Dùng cho lệnh "healthcheck" và smoke test.
//
// Tham số:
//   - ctx:  huỷ thì bỏ lời gọi; ngoài ra lời gọi có hạn 3 giây.
//   - addr: địa chỉ cổng quản trị, dạng "host:port".
//
// Trả lỗi khi không kết nối được hoặc mã khác 200.
func Probe(ctx context.Context, addr string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/readyz", nil)
	if err != nil {
		return fmt.Errorf("tạo request /readyz: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("gọi /readyz: %w", err)
	}
	// Đọc xong không cần thân; lỗi khi đóng không ảnh hưởng kết quả.
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("/readyz trả %d", resp.StatusCode)
	}
	return nil
}

// localAddr đổi địa chỉ lắng nghe (":9090", "0.0.0.0:9090") thành địa chỉ gọi
// được từ trong cùng container ("127.0.0.1:9090").
//
// Tham số:
//   - listen: giá trị EDR_ADMIN_ADDR.
//
// Trả địa chỉ đã đổi; nếu listen không có dạng "host:port" thì trả nguyên
// listen, để lỗi lộ ra ở bước gọi /readyz với thông điệp rõ ràng.
func localAddr(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return listen
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}
