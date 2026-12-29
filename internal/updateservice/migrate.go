package updateservice

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// usage là cách dùng, in khi lệnh sai.
const usage = `dùng:
  edr-update-service              chạy dịch vụ
  edr-update-service migrate      nâng schema (role migration)
  edr-update-service healthcheck  dùng cho HEALTHCHECK của image`

// migrationFiles nhúng các tệp SQL vào binary, để phiên bản schema luôn khớp
// phiên bản code và image không phải mang thư mục migration riêng.
//
//go:embed migrations/*.sql
var migrationFiles embed.FS

// IsCommand cho biết args là lệnh con của Command. Không có args, hoặc "healthcheck",
// thì hàm main giao cho khung chạy chung.
func IsCommand(args []string) bool { return len(args) > 0 && args[0] != "healthcheck" }

// Command chạy một lệnh con trước khi dịch vụ khởi động; hiện chỉ có "migrate", chạy
// migration bằng role migration.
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

// Migrate chạy các migration chưa chạy lên db bằng role migration. Lệnh con
// "migrate" gọi trước khi dịch vụ khởi động; test tích hợp cũng dùng hàm này.
//
// Tham số:
//   - ctx: huỷ thì dừng; migration đang chạy dở được huỷ trọn.
//   - db:  kết nối bằng role update_service_migration, là chủ các bảng.
//
// Trả lỗi khi không đọc được tệp nhúng hoặc một migration lỗi.
func Migrate(ctx context.Context, db *sql.DB) error {
	files, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return fmt.Errorf("đọc migration nhúng: %w", err)
	}
	return postgres.Migrate(ctx, db, files)
}
