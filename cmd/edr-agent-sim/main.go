// Lệnh edr-agent-sim là agent giả lập: đóng vai EDR Agent gọi vào cổng
// agent của Agent Gateway (spec Phase 0, "Agent giả lập"). Là công cụ test,
// không phải service: không có cổng quản trị.
//
// Cấu hình qua biến môi trường (xem internal/agentsim.CLIConfig).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// main chạy lệnh con; lỗi in ra stderr và thoát với mã của agentsim.ExitCode.
func main() {
	// Ctrl+C hay docker stop huỷ lời gọi đang chờ thay vì treo.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := agentsim.Main(ctx, os.Args[1:], os.Stdout)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "edr-agent-sim:", err)
		os.Exit(agentsim.ExitCode(err))
	}
}
