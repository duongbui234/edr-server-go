// Lệnh edr-update-service chạy container Update Service (06.20) hoặc một
// lệnh con của người vận hành (xem updateservice.Command).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/storetls"
	"github.com/duongbui234/edr-server-go/internal/updateservice"
)

// main chạy lệnh con nếu có; nếu không thì giao cho khung chạy chung: app.Main đọc
// cấu hình vào cfg, mở cổng quản trị, rồi gọi updateservice.Run. Lệnh con lỗi
// thì thoát với mã 1.
func main() {
	if args := os.Args[1:]; updateservice.IsCommand(args) {
		// Lệnh con cũng dừng được bằng Ctrl+C hay docker stop.
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err := updateservice.Command(ctx, args)
		stop()
		if err != nil {
			fmt.Fprintln(os.Stderr, "edr-update-service:", err)
			os.Exit(1)
		}
		return
	}

	var cfg updateservice.Config
	app.Main(updateservice.Name, &cfg, func(ctx context.Context, rt *app.Runtime) error {
		// TLS và danh tính SCRAM của tài khoản bus update-service. Thiếu một biến
		// EDR_KAFKA_* thì dừng ngay, không nối không mật khẩu.
		kafkaOpts, err := storetls.KafkaOptionsFromEnv()
		if err != nil {
			return err
		}
		return updateservice.Run(ctx, rt, cfg, kafkaOpts...)
	})
}
