// Package postgres mở kết nối PostgreSQL và chạy migration cho một service.
//
// Mỗi service có database riêng, với role migration và role runtime tách
// nhau (ADR 0002, ADR 0009).
package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // đăng ký driver "pgx" cho database/sql
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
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

// OpenFromEnv lấy DSN ở biến name do service đặt và mở database. ctx giới
// hạn lần ping đầu. Bên gọi đóng pool nhận được; thiếu biến hoặc kết nối
// thất bại thì trả lỗi.
func OpenFromEnv(ctx context.Context, name string) (*sql.DB, error) {
	dsn := os.Getenv(name)
	if dsn == "" {
		return nil, fmt.Errorf("thiếu biến môi trường %s", name)
	}
	return Open(ctx, dsn)
}

// RunMigrationCommand chạy lệnh migrate, với ctx nhận tín hiệu dừng, DSN ở
// envName và hàm migrate đọc bộ SQL nhúng của service. Bước này dùng role
// migration và không mở cổng. Lỗi kết nối hay migration được trả cho CLI.
func RunMigrationCommand(ctx context.Context, envName string, migrate func(context.Context, *sql.DB) error) error {
	db, err := OpenFromEnv(ctx, envName)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	return migrate(ctx, db)
}

// Migrate chạy mọi migration chưa chạy, theo thứ tự số phiên bản.
//
// Migration là tệp SQL đánh số (00001_….sql) nhúng trong binary của service.
// goose ghi các phiên bản đã chạy vào bảng goose_db_version, nên chạy lại
// lệnh migrate là an toàn: phiên bản đã có thì bỏ qua.
//
// Tham số:
//   - ctx:        huỷ thì dừng giữa chừng; migration đang chạy dở được goose
//     bọc trong transaction nên không để lại nửa vời.
//   - db:         kết nối của service (role của service phải là chủ database).
//   - migrations: thư mục migration, thường là embed.FS đã Sub về thư mục SQL.
//
// Lỗi khi một migration lỗi; các migration trước đó đã chạy vẫn giữ.
func Migrate(ctx context.Context, db *sql.DB, migrations fs.FS) error {
	// Một lần migrate giữ lock theo kết nối, để hai job không cùng áp dụng
	// một phiên bản khi người vận hành chạy lại song song.
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return fmt.Errorf("tạo khoá migration: %w", err)
	}
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations, goose.WithSessionLocker(locker))
	if err != nil {
		return fmt.Errorf("tạo bộ chạy migration: %w", err)
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("chạy migration: %w", err)
	}
	return nil
}
