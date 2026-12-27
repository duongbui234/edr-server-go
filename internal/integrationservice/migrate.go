package integrationservice

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"

	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// migrationFiles nhúng các tệp SQL vào binary, để phiên bản schema luôn khớp
// phiên bản code và image không phải mang thư mục migration riêng.
//
//go:embed migrations/*.sql
var migrationFiles embed.FS

// Migrate chạy các migration chưa chạy lên db bằng role migration. Lệnh con
// "migrate" gọi trước khi dịch vụ khởi động; test tích hợp cũng dùng hàm này.
//
// Tham số:
//   - ctx: huỷ thì dừng; migration đang chạy dở được huỷ trọn.
//   - db:  kết nối bằng role integration_service_migration, là chủ các bảng.
//
// Trả lỗi khi không đọc được tệp nhúng hoặc một migration lỗi.
func Migrate(ctx context.Context, db *sql.DB) error {
	files, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return fmt.Errorf("đọc migration nhúng: %w", err)
	}
	return postgres.Migrate(ctx, db, files)
}
