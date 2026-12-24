// Lệnh edr-event-search chạy container đọc kho hoặc migration kiểm toán.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/duongbui234/edr-server-go/internal/eventsearch"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
	"github.com/duongbui234/edr-server-go/internal/platform/storetls"
)

// main giao migrate cho role migration, còn serve và healthcheck vào app.Main.
// Lệnh sai hoặc migration lỗi làm binary thoát khác 0.
func main() {
	args := os.Args[1:]
	if len(args) == 1 && args[0] == "migrate" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := postgres.RunMigrationCommand(ctx, eventsearch.DatabaseEnv, eventsearch.Migrate); err != nil {
			fmt.Fprintln(os.Stderr, "edr-event-search:", err)
			os.Exit(1)
		}
		return
	}
	if len(args) > 0 && (len(args) != 1 || args[0] != "healthcheck") {
		fmt.Fprintln(os.Stderr, "dùng: edr-event-search [migrate|healthcheck]")
		os.Exit(2)
	}
	var cfg eventsearch.Config
	app.Main(eventsearch.Name, &cfg, func(ctx context.Context, rt *app.Runtime) error {
		// Redpanda chỉ dùng để gửi bản sao kiểm toán, nên tắt kiểm toán thì
		// không đòi các biến EDR_KAFKA_*.
		if !cfg.AuditEnabled {
			return eventsearch.Run(ctx, rt, cfg)
		}
		// TLS và danh tính SCRAM của tài khoản bus event-search. Thiếu một biến
		// thì dừng ngay, không nối không mật khẩu.
		kafkaOpts, err := storetls.KafkaOptionsFromEnv()
		if err != nil {
			return err
		}
		return eventsearch.Run(ctx, rt, cfg, kafkaOpts...)
	})
}
