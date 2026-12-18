// Lệnh edr-agent-gateway chạy service Agent Gateway (04.3 mục 8.1): cổng
// agent TLS cho Enroll, phiên và tải gói.
//
// Cấu hình qua biến môi trường (xem internal/agentgateway.Config và
// internal/platform/config.Base). Lệnh con "healthcheck" dùng cho
// HEALTHCHECK của image.
package main

import (
	"context"

	"github.com/duongbui234/edr-server-go/internal/agentgateway"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
)

// main giao cho khung chạy chung: app.Main đọc cấu hình vào cfg, mở cổng
// quản trị, rồi gọi agentgateway.Run với cấu hình đã đọc.
func main() {
	var cfg agentgateway.Config
	app.Main("agent-gateway", &cfg, func(ctx context.Context, rt *app.Runtime) error {
		return agentgateway.Run(ctx, rt, cfg)
	})
}
