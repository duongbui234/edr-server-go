// Lệnh edr-integration-service chạy container Integration Service (06.22) hoặc một
// lệnh con của người vận hành (xem integrationservice.Command).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/storetls"
)

// main chạy lệnh con nếu có; nếu không thì giao cho khung chạy chung: app.Main đọc
// cấu hình vào cfg, mở cổng quản trị, rồi gọi integrationservice.Run. Lệnh con lỗi
// thì thoát với mã 1.
func main() {
	if args := os.Args[1:]; integrationservice.IsCommand(args) {
		// Lệnh con cũng dừng được bằng Ctrl+C hay docker stop.
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err := integrationservice.Command(ctx, args)
		stop()
		if err != nil {
			fmt.Fprintln(os.Stderr, "edr-integration-service:", err)
			os.Exit(1)
		}
		return
	}

	var cfg integrationservice.Config
	app.Main(integrationservice.Name, &cfg, func(ctx context.Context, rt *app.Runtime) error {
		// TLS và danh tính SCRAM của tài khoản bus integration-service. Thiếu một biến
		// EDR_KAFKA_* thì dừng ngay, không nối không mật khẩu.
		kafkaOpts, err := storetls.KafkaOptionsFromEnv()
		if err != nil {
			return err
		}
		return integrationservice.Run(ctx, rt, cfg, kafkaOpts...)
	})
}
