// Lệnh edr-agent-management chạy service Agent Management (04.3 mục 8.1).
//
// Cấu hình qua biến môi trường (xem internal/agentmanagement.Config và
// internal/platform/config.Base). Lệnh con:
//   - "healthcheck": dùng cho HEALTHCHECK của image;
//   - "ca init", "ca issue-gateway-cert", "token create": vận hành CA và
//     token đăng ký (internal/agentmanagement.Command).
//   - "migrate": áp dụng lược đồ bằng role migration trước khi chạy service;
//   - "receive-cursor import": chép mốc Phase 1 khi nâng cấp lên Phase 2 (Q14).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/storetls"
)

// main chạy lệnh con nếu có; nếu không thì giao cho khung chạy chung:
// app.Main đọc cấu hình vào cfg, mở cổng quản trị, rồi gọi agentmanagement.Run.
func main() {
	if args := os.Args[1:]; agentmanagement.IsCommand(args) {
		// Lệnh con cũng dừng được bằng Ctrl+C hay docker stop.
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err := agentmanagement.Command(ctx, args, os.Stdout)
		stop()
		if err != nil {
			fmt.Fprintln(os.Stderr, "edr-agent-management:", err)
			os.Exit(1)
		}
		return
	}

	var cfg agentmanagement.Config
	app.Main("agent-management", &cfg, func(ctx context.Context, rt *app.Runtime) error {
		// Service chỉ mở kết nối Kafka khi có CA và danh tính riêng.
		kafkaOpts, err := storetls.KafkaOptionsFromEnv()
		if err != nil {
			return err
		}
		return agentmanagement.Run(ctx, rt, cfg, kafkaOpts...)
	})
}
