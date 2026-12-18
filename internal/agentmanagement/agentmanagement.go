// Package agentmanagement là service Agent Management (04.3 mục 8.1).
//
// Agent Management sở hữu danh tính agent: token đăng ký, agent, chứng chỉ,
// CA nội bộ, danh sách thu hồi (04.3 mục 9.2, 9.7). Ở Phase 0 service phục
// vụ Enroll cho Agent Gateway qua gRPC nội bộ (LLD 06.11) và có các lệnh con
// khởi tạo CA và tạo token đăng ký (cli.go).
package agentmanagement

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"time"

	"google.golang.org/grpc"

	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// migrationFiles nhúng các tệp SQL vào binary, để image không cần mang thư
// mục migration riêng và phiên bản schema luôn khớp phiên bản code.
//
//go:embed migrations/*.sql
var migrationFiles embed.FS

// Config là cấu hình của Agent Management: phần chung (config.Base) cộng
// biến riêng. Khung chạy (app.Run) đọc struct này trước khi mở cổng nào.
type Config struct {
	config.Base
	// DatabaseURL: chuỗi kết nối tới database edr_agent_management bằng role
	// agent_management. Bắt buộc: thiếu thì service không khởi động.
	DatabaseURL string `env:"EDR_AGENT_MANAGEMENT_DATABASE_URL,required"`
	// CADir: thư mục chứa ca.key và ca.crt, tạo bằng lệnh con "ca init".
	// Trong lab là volume chỉ Agent Management mount. Bắt buộc: thiếu CA thì
	// không ký được chứng chỉ agent nào.
	CADir string `env:"EDR_AGENT_MANAGEMENT_CA_DIR,required"`
	// GRPCAddr: địa chỉ gRPC nội bộ cho Agent Gateway. Chỉ mở trong mạng nội
	// bộ của Compose, không công bố ra ngoài (spec Phase 0, "Kiến trúc và ranh giới").
	GRPCAddr string `env:"EDR_AGENT_MANAGEMENT_GRPC_ADDR" envDefault:":8080"`
	// AgentCertTTL: hạn chứng chỉ agent, mặc định 10 năm (87600h, 04.3 mục 9.7).
	AgentCertTTL time.Duration `env:"EDR_AGENT_MANAGEMENT_AGENT_CERT_TTL" envDefault:"87600h"`
}

// Migrate chạy các migration nhúng trong binary lên db. Run gọi lúc khởi
// động; test integration gọi để dựng database thật.
//
// Trả lỗi khi không đọc được migration nhúng hoặc một migration lỗi.
func Migrate(ctx context.Context, db *sql.DB) error {
	migrations, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return fmt.Errorf("đọc migration nhúng: %w", err)
	}
	return postgres.Migrate(ctx, db, migrations)
}

// Run là phần việc của service, chạy trong khung app.Run.
//
// Trình tự: mở PostgreSQL → chạy migration → mở CA → mở cổng gRPC nội bộ →
// đăng ký kiểm tra "postgres" cho /readyz → báo sẵn sàng → chờ tín hiệu
// dừng → dừng gRPC (chờ lời gọi đang chạy xong) → đóng database. Trước khi
// báo sẵn sàng, /readyz trả 503, nên orchestrator không coi service đã chạy
// khi migration còn dở.
//
// Tham số:
//   - ctx: huỷ khi service phải dừng.
//   - rt:  logger, health, metric do khung chạy cấp.
//   - cfg: cấu hình đã đọc.
//
// Trả lỗi khi không mở được database, migration lỗi, không mở được CA hay
// cổng gRPC, hoặc gRPC dừng bất thường.
func Run(ctx context.Context, rt *app.Runtime, cfg Config) error {
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			rt.Log.Warn("đóng PostgreSQL", "err", err)
		}
	}()
	if err := Migrate(ctx, db); err != nil {
		return err
	}
	ca, err := LoadCA(cfg.CADir)
	if err != nil {
		return fmt.Errorf("mở CA (chạy \"edr-agent-management ca init\" trước): %w", err)
	}

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("mở cổng gRPC nội bộ %s: %w", cfg.GRPCAddr, err)
	}
	srv := NewGRPCServer(db, ca, ServerOptions{AgentCertTTL: cfg.AgentCertTTL, Log: rt.Log})
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	rt.Health.Add("postgres", db.PingContext)
	rt.Health.MarkReady()
	rt.Log.Info("Agent Management sẵn sàng", "grpc_addr", ln.Addr().String())

	select {
	case err := <-serveErr:
		// Serve chỉ trả về trước khi bị dừng khi cổng lỗi.
		return fmt.Errorf("gRPC nội bộ dừng bất thường: %w", err)
	case <-ctx.Done():
	}
	stopGRPC(srv, cfg.DrainTimeout())
	if err := <-serveErr; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return fmt.Errorf("gRPC nội bộ: %w", err)
	}
	return nil
}

// stopGRPC dừng gRPC server êm: không nhận lời gọi mới, chờ lời gọi đang
// chạy xong (Enroll có hạn 5 giây ở Gateway). Quá hạn thì cắt hẳn, để tổng
// thời gian dừng vẫn trong EDR_SHUTDOWN_TIMEOUT.
//
// Tham số:
//   - srv:   gRPC server nội bộ đang chạy.
//   - drain: thời gian chờ lời gọi đang chạy (config.Base.DrainTimeout, 10
//     giây với EDR_SHUTDOWN_TIMEOUT mặc định 15 giây).
func stopGRPC(srv *grpc.Server, drain time.Duration) {
	done := make(chan struct{})
	go func() {
		srv.GracefulStop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(drain):
		srv.Stop()
	}
}
