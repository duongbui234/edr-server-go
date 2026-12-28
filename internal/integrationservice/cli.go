package integrationservice

import (
	"context"
	"errors"

	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
	"github.com/duongbui234/edr-server-go/internal/platform/secretbox"
)

// usage là cách dùng, in khi lệnh sai.
const usage = `dùng:
  edr-integration-service              chạy dịch vụ
  edr-integration-service migrate      nâng schema (role migration)
  edr-integration-service secret-key init  tạo tệp khoá mã hoá bí mật nếu chưa có
  edr-integration-service healthcheck  dùng cho HEALTHCHECK của image`

// secretKeyConfig là hai biến mà lệnh "secret-key init" cần, cùng tên và mặc định với
// Config, để job khoá không phải khai biến database hay bus.
type secretKeyConfig struct {
	Dir     string `env:"EDR_INTEGRATION_SERVICE_SECRET_KEY_DIR" envDefault:"/etc/edr/integration-key"`
	Version string `env:"EDR_INTEGRATION_SERVICE_SECRET_KEY_VERSION" envDefault:"v1"`
}

// IsCommand cho biết args là lệnh con của Command. Không có args, hoặc "healthcheck",
// thì hàm main giao cho khung chạy chung.
func IsCommand(args []string) bool { return len(args) > 0 && args[0] != "healthcheck" }

// Command chạy một lệnh con của người vận hành, trước khi dịch vụ khởi động:
// "migrate" chạy migration bằng role migration; "secret-key init" tạo tệp khoá mã hoá
// bí mật trong volume riêng, không đụng database và không bao giờ thay khoá đã có.
//
// Tham số:
//   - ctx:  huỷ khi nhận tín hiệu dừng.
//   - args: os.Args[1:].
//
// Trả lỗi khi lệnh sai, không mở được database, một migration lỗi, hoặc không tạo
// được tệp khoá (gồm khi tệp đang có không dùng được).
func Command(ctx context.Context, args []string) error {
	switch {
	case len(args) == 1 && args[0] == "migrate":
		return postgres.RunMigrationCommand(ctx, DatabaseEnv, Migrate)
	case len(args) == 2 && args[0] == "secret-key" && args[1] == "init":
		var cfg secretKeyConfig
		if err := config.Load(&cfg); err != nil {
			return err
		}
		return secretbox.Init(cfg.Dir, cfg.Version)
	default:
		return errors.New(usage)
	}
}
