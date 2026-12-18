// Package config đọc cấu hình của service từ biến môi trường.
//
// Theo nguyên tắc 12-factor, cấu hình (địa chỉ database, mật khẩu, mức log…)
// nằm ngoài code và ngoài image: cùng một image chạy được ở lab, môi trường
// thử và nhà khách hàng, chỉ khác biến môi trường. Mỗi service khai báo một
// struct cấu hình, nhúng Base cho phần chung, rồi đưa struct đó cho app.Run.
package config

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/caarlos0/env/v11" // đọc biến môi trường vào struct theo tag `env`
)

// Base là phần cấu hình mọi service đều có. Service nhúng Base vào struct
// cấu hình của mình để dùng chung tên biến và giá trị mặc định.
type Base struct {
	// LogLevel: mức log tối thiểu được ghi: debug, info, warn, error (không
	// phân biệt hoa thường). Mặc định info; debug chỉ bật khi điều tra lỗi vì
	// log rất nhiều. Dùng kiểu slog.Level nên giá trị sai (ví dụ "verbose")
	// bị từ chối ngay lúc đọc cấu hình.
	LogLevel slog.Level `env:"EDR_LOG_LEVEL" envDefault:"info"`

	// AdminAddr: địa chỉ cổng quản trị, nơi có /healthz, /readyz, /metrics.
	// Tách khỏi cổng nghiệp vụ để metric và health không lộ ra phía agent.
	// ":9090" = mọi giao diện mạng của container, cổng 9090.
	AdminAddr string `env:"EDR_ADMIN_ADDR" envDefault:":9090"`

	// ShutdownTimeout: thời gian tối đa chờ service dừng êm sau khi nhận
	// tín hiệu dừng. Quá hạn thì thoát với lỗi, để Compose hay Kubernetes
	// không phải chờ vô hạn. Phải nhỏ hơn thời gian chờ của orchestrator
	// (stop_grace_period trong Compose), nếu không service bị kill giữa chừng.
	ShutdownTimeout time.Duration `env:"EDR_SHUTDOWN_TIMEOUT" envDefault:"15s"`

	// OTLPEndpoint: địa chỉ bộ thu trace OpenTelemetry (ví dụ
	// "http://otel-collector:4317"). Rỗng thì tắt trace. Dùng tên biến chuẩn
	// của OpenTelemetry để công cụ vận hành quen thuộc dùng được ngay.
	OTLPEndpoint string `env:"OTEL_EXPORTER_OTLP_ENDPOINT"`
}

// DrainTimeout là thời gian một service được dành để rút cổng nghiệp vụ khi
// dừng: chờ request đang chạy xong, rồi cắt. Bằng 2/3 ShutdownTimeout, phần
// còn lại để đóng database và kết nối khác; nếu service rút hết cả
// ShutdownTimeout thì khung chạy báo "quá hạn" trước khi service kịp dọn.
func (b Base) DrainTimeout() time.Duration { return b.ShutdownTimeout * 2 / 3 }

// Shared trả phần cấu hình chung. Struct nào nhúng Base cũng có hàm này, nhờ
// đó khung chạy (app.Run) lấy được phần chung từ cấu hình riêng của service
// mà không cần biết kiểu cụ thể của nó.
func (b Base) Shared() Base { return b }

// Load đọc biến môi trường vào cfg.
//
// Tham số:
//   - cfg: con trỏ tới struct cấu hình có tag `env`. Biến có ",required"
//     mà không đặt thì Load trả lỗi nêu tên biến.
//
// Trả lỗi khi thiếu biến bắt buộc hoặc giá trị không đổi được sang kiểu của
// field (ví dụ "abc" cho time.Duration, "verbose" cho slog.Level).
func Load(cfg any) error {
	if err := env.Parse(cfg); err != nil {
		return fmt.Errorf("đọc cấu hình: %w", err)
	}
	return nil
}
