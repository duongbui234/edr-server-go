// Lệnh edr-alert-management chạy container Alert Management (04.3 mục 8.1, LLD
// 06.19) hoặc một lệnh con của người vận hành (xem alertmanagement.Command).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/duongbui234/edr-server-go/internal/alertmanagement"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/storetls"
)

// main chạy lệnh con nếu có; nếu không thì giao cho khung chạy chung: app.Main
// đọc cấu hình vào cfg, mở cổng quản trị, rồi gọi alertmanagement.Run. Lệnh con
// lỗi thì thoát với mã 1.
func main() {
	if args := os.Args[1:]; alertmanagement.IsCommand(args) {
		// Lệnh con cũng dừng được bằng Ctrl+C hay docker stop.
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err := alertmanagement.Command(ctx, args, os.Stdout)
		stop()
		if err != nil {
			fmt.Fprintln(os.Stderr, "edr-alert-management:", err)
			os.Exit(1)
		}
		return
	}

	var cfg alertmanagement.Config
	app.Main(alertmanagement.Name, &cfg, func(ctx context.Context, rt *app.Runtime) error {
		// TLS và danh tính SCRAM của tài khoản bus alert-management. Thiếu một
		// biến EDR_KAFKA_* thì dừng ngay, không nối không mật khẩu.
		kafkaOpts, err := storetls.KafkaOptionsFromEnv()
		if err != nil {
			return err
		}
		return alertmanagement.Run(ctx, rt, cfg, kafkaOpts...)
	})
}
