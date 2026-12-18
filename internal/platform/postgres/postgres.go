// Package postgres mở kết nối PostgreSQL và chạy migration cho một service.
//
// Mỗi service có database và role riêng (ADR 0002), nên mỗi service gọi Open
// với chuỗi kết nối của chính nó và chạy migration của chính nó.
package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // đăng ký driver "pgx" cho database/sql
	"github.com/pressly/goose/v3"
)

// Open mở pool kết nối tới PostgreSQL và kiểm kết nối được.
//
// Tham số:
//   - ctx: hạn cho lần ping đầu; huỷ thì Open trả lỗi.
//   - dsn: chuỗi kết nối, ví dụ "postgres://user:pass@postgres:5432/db?sslmode=disable".
//     Lấy từ biến môi trường của service, không ghi trong code.
//
// Trả về *sql.DB dùng chung cho cả service (an toàn khi gọi song song).
// Lỗi khi chuỗi kết nối sai hoặc không ping được database.
func Open(ctx context.Context, dsn string) (*sql.DB, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("mở PostgreSQL: %w", err)
	}
	// Giới hạn pool: tránh một service chiếm hết max_connections (mặc định
	// 100) của instance PostgreSQL dùng chung.
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	// Đóng kết nối sau 30 phút để pool tự làm mới khi PostgreSQL chuyển bản
	// chính hoặc đổi cấu hình.
	db.SetConnMaxLifetime(30 * time.Minute)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close() // đã có lỗi ping để trả; lỗi đóng không thêm thông tin
		return nil, fmt.Errorf("ping PostgreSQL: %w", err)
	}
	return db, nil
}

// Migrate chạy mọi migration chưa chạy, theo thứ tự số phiên bản.
//
// Migration là tệp SQL đánh số (00001_….sql) nhúng trong binary của service.
// goose ghi các phiên bản đã chạy vào bảng goose_db_version, nên chạy lại
// Migrate lúc khởi động là an toàn: phiên bản đã có thì bỏ qua.
//
// Tham số:
//   - ctx:        huỷ thì dừng giữa chừng; migration đang chạy dở được goose
//     bọc trong transaction nên không để lại nửa vời.
//   - db:         kết nối của service (role của service phải là chủ database).
//   - migrations: thư mục migration, thường là embed.FS đã Sub về thư mục SQL.
//
// Lỗi khi một migration lỗi; các migration trước đó đã chạy vẫn giữ.
func Migrate(ctx context.Context, db *sql.DB, migrations fs.FS) error {
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations)
	if err != nil {
		return fmt.Errorf("tạo bộ chạy migration: %w", err)
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("chạy migration: %w", err)
	}
	return nil
}
