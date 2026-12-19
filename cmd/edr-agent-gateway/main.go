// Lệnh edr-agent-gateway chạy service Agent Gateway (04.3 mục 8.1): cổng
// agent TLS cho Enroll, phiên và tải gói.
//
// Cấu hình qua biến môi trường (xem internal/agentgateway.Config và
// internal/platform/config.Base). Lệnh con "healthcheck" dùng cho
// HEALTHCHECK của image, "migrate" áp dụng lược đồ trước khi chạy service.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/duongbui234/edr-server-go/internal/agentgateway"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// main chạy migrate nếu được gọi riêng. Khi phục vụ, app.Main đọc cấu hình,
// mở cổng quản trị rồi gọi agentgateway.Run.
func main() {
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		// Lệnh một lần nhận tín hiệu dừng như tiến trình phục vụ.
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err := postgres.RunMigrationCommand(ctx, "EDR_AGENT_GATEWAY_DATABASE_URL", agentgateway.Migrate)
		stop()
		if err != nil {
			fmt.Fprintln(os.Stderr, "edr-agent-gateway:", err)
			os.Exit(1)
		}
		return
	}
	var cfg agentgateway.Config
	app.Main("agent-gateway", &cfg, func(ctx context.Context, rt *app.Runtime) error {
		return agentgateway.Run(ctx, rt, cfg)
	})
}
