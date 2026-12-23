// Lệnh edr-detection-engine chạy container Detection engine (04.3 mục 8.1, LLD
// 06.16) hoặc migration của nó.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/duongbui234/edr-server-go/internal/detectionengine"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// main chạy "migrate" bằng role migration; không có tham số, hoặc "healthcheck",
// thì giao cho khung chạy chung: app.Main đọc cấu hình vào cfg, mở cổng quản trị
// rồi gọi detectionengine.Run. Migration lỗi thì thoát mã 1, gõ sai lệnh thì mã 2.
func main() {
	args := os.Args[1:]
	if len(args) == 1 && args[0] == "migrate" {
		// Migration cũng dừng được bằng Ctrl+C hay docker stop.
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err := postgres.RunMigrationCommand(ctx, detectionengine.DatabaseEnv, detectionengine.Migrate)
		stop()
		if err != nil {
			fmt.Fprintln(os.Stderr, "edr-detection-engine:", err)
			os.Exit(1)
		}
		return
	}
	if len(args) > 0 && (len(args) != 1 || args[0] != "healthcheck") {
		fmt.Fprintln(os.Stderr, "dùng: edr-detection-engine [migrate|healthcheck]")
		os.Exit(2)
	}

	var cfg detectionengine.Config
	app.Main(detectionengine.Name, &cfg, func(ctx context.Context, rt *app.Runtime) error {
		return detectionengine.Run(ctx, rt, cfg)
	})
}
