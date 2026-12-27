package integrationservice

import (
	"context"
	"errors"

	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// usage là cách dùng, in khi lệnh sai.
const usage = `dùng:
  edr-integration-service              chạy dịch vụ
  edr-integration-service migrate      nâng schema (role migration)
  edr-integration-service healthcheck  dùng cho HEALTHCHECK của image`

// IsCommand cho biết args là lệnh con của Command. Không có args, hoặc "healthcheck",
// thì hàm main giao cho khung chạy chung.
func IsCommand(args []string) bool { return len(args) > 0 && args[0] != "healthcheck" }

// Command chạy một lệnh con của người vận hành. Hiện chỉ có "migrate": chạy migration
// bằng role migration, trước khi dịch vụ khởi động.
//
// Tham số:
//   - ctx:  huỷ khi nhận tín hiệu dừng.
//   - args: os.Args[1:].
//
// Trả lỗi khi lệnh sai, không mở được database hoặc một migration lỗi.
func Command(ctx context.Context, args []string) error {
	if len(args) != 1 || args[0] != "migrate" {
		return errors.New(usage)
	}
	return postgres.RunMigrationCommand(ctx, DatabaseEnv, Migrate)
}
