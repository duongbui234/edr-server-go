package dlq

import (
	"context"
	"database/sql"
	"embed"
	"io/fs"

	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// migrationFiles giữ schema database kiểm toán của công cụ DLQ, cùng phiên
// bản với binary edr-dlq.
//
//go:embed migrations/*.sql
var migrationFiles embed.FS

// Migrate nâng schema database edr_dlq (bảng kiểm toán phát lại) bằng pool
// của role dlq_migration. Lệnh "edr-dlq migrate" gọi hàm này trước khi người
// vận hành dùng lệnh phát lại; công cụ khi phát lại chỉ dùng role runtime
// (ADR 0009). Chạy lại an toàn: phiên bản đã có được goose bỏ qua.
//
// Tham số:
//   - ctx: huỷ khi nhận tín hiệu dừng.
//   - db:  pool kết nối bằng role migration, chủ database edr_dlq.
//
// Trả lỗi khi không đọc được bộ SQL nhúng hoặc một migration lỗi.
func Migrate(ctx context.Context, db *sql.DB) error {
	migrations, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return err
	}
	return postgres.Migrate(ctx, db, migrations)
}
