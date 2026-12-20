// Lệnh edr-identity-access chạy Identity & Access và các lệnh vận hành cục bộ.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/duongbui234/edr-server-go/internal/identityaccess"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/storetls"
)

// main giao lệnh vận hành cho Command, còn service và healthcheck dùng app.Main.
func main() {
	args := os.Args[1:]
	if len(args) > 0 && args[0] != "healthcheck" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err := identityaccess.Command(ctx, args, os.Stdin, os.Stdout, os.Stderr)
		stop()
		if err != nil {
			fmt.Fprintln(os.Stderr, "edr-identity-access:", err)
			os.Exit(1)
		}
		return
	}
	var cfg identityaccess.Config
	app.Main(identityaccess.Name, &cfg, func(ctx context.Context, rt *app.Runtime) error {
		// Bắt buộc CA và danh tính SCRAM riêng (EDR_KAFKA_USER,
		// EDR_KAFKA_PASSWORD, EDR_KAFKA_CA_FILE); thiếu thì service dừng ngay
		// khi khởi động.
		kafkaOpts, err := storetls.KafkaOptionsFromEnv()
		if err != nil {
			return err
		}
		return identityaccess.Run(ctx, rt, cfg, kafkaOpts...)
	})
}
