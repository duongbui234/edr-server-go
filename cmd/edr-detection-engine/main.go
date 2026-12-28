// Lệnh edr-detection-engine chạy container Detection engine (04.3 mục 8.1, LLD
// 06.16), migration của nó, lệnh tạo luật mẫu, hoặc lệnh vận hành ioc-source.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/duongbui234/edr-server-go/internal/detectionengine"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
	"github.com/duongbui234/edr-server-go/internal/platform/storetls"
)

// jobs là các lệnh chạy một lần rồi thoát.
var jobs = map[string]func(context.Context) error{
	// migrate tạo bảng, bằng role migration.
	"migrate": func(ctx context.Context) error {
		return postgres.RunMigrationCommand(ctx, detectionengine.DatabaseEnv, detectionengine.Migrate)
	},
	// seed tạo luật mẫu còn thiếu, bằng role runtime và tài khoản đọc kho của dịch vụ.
	"seed": detectionengine.Seed,
}

// main chạy một trong các jobs; không có tham số, hoặc "healthcheck", thì giao cho
// khung chạy chung: app.Main đọc cấu hình vào cfg, mở cổng quản trị rồi gọi
// detectionengine.Run. Lệnh chạy một lần lỗi thì thoát mã 1, gõ sai lệnh thì mã 2.
func main() {
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "ioc-source" { // Lệnh vận hành dọn danh sách mồ côi (06.17 mục 21.7).
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err := detectionengine.IocSourceCommand(ctx, args[1:], os.Stdout)
		stop()
		if err != nil {
			fmt.Fprintln(os.Stderr, "edr-detection-engine:", err)
			if errors.Is(err, detectionengine.ErrIocSourceUsage) {
				os.Exit(2)
			}
			os.Exit(1)
		}
		return
	}
	if len(args) == 1 && jobs[args[0]] != nil {
		// Các lệnh này cũng dừng được bằng Ctrl+C hay docker stop.
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err := jobs[args[0]](ctx)
		stop()
		if err != nil {
			fmt.Fprintln(os.Stderr, "edr-detection-engine:", err)
			os.Exit(1)
		}
		return
	}
	if len(args) > 0 && (len(args) != 1 || args[0] != "healthcheck") {
		fmt.Fprintln(os.Stderr, "dùng: edr-detection-engine [migrate|seed|healthcheck|ioc-source]")
		os.Exit(2)
	}

	var cfg detectionengine.Config
	app.Main(detectionengine.Name, &cfg, func(ctx context.Context, rt *app.Runtime) error {
		// EDR_KAFKA_USER, EDR_KAFKA_PASSWORD, EDR_KAFKA_CA_FILE: thiếu thì dừng ngay, thay
		// vì chạy luật mà không gửi được cảnh báo nào.
		kafkaOpts, err := storetls.KafkaOptionsFromEnv()
		if err != nil {
			return err
		}
		return detectionengine.Run(ctx, rt, cfg, kafkaOpts...)
	})
}
