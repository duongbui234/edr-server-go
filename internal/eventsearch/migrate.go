package eventsearch

import (
	"context"
	"database/sql"
	"embed"
	"io/fs"

	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// migrations chứa DDL kiểm toán đóng gói trong binary Event Search.
//
//go:embed migrations/*.sql
var migrations embed.FS

// Migrate chạy migration kiểm toán bằng db của role event_search_migration.
// ctx giới hạn lần chạy, trả lỗi nếu không thể cập nhật schema.
func Migrate(ctx context.Context, db *sql.DB) error {
	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return err
	}
	return postgres.Migrate(ctx, db, files)
}
