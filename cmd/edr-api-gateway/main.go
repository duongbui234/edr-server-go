// Lệnh edr-api-gateway phục vụ Web Console và API quản trị trên HTTPS.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
)

// main giao lệnh vận hành (tls init) cho Command; service và healthcheck dùng app.Main.
func main() {
	if len(os.Args) > 1 && os.Args[1] != "healthcheck" {
		if err := apigateway.Command(os.Args[1:], os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "edr-api-gateway:", err)
			os.Exit(1)
		}
		return
	}
	var cfg apigateway.Config
	app.Main(apigateway.Name, &cfg, func(ctx context.Context, rt *app.Runtime) error {
		return apigateway.Run(ctx, rt, cfg)
	})
}
