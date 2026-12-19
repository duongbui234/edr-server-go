package identityaccess

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"io/fs"
	"net/netip"
	"slices"
	"strings"

	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// migrationFiles giữ schema cùng phiên bản với binary.
//
//go:embed migrations/*.sql
var migrationFiles embed.FS

// Migrate dùng db của role identity_access_migration để nâng schema và tạo hàng
// chính sách mặc định với cidrs do người triển khai đặt. Chạy lại giữ cấu hình
// và mốc khởi tạo hiện tại. Trả lỗi nếu CIDR sai, migration hoặc ghi cấu hình lỗi.
func Migrate(ctx context.Context, db *sql.DB, cidrs []netip.Prefix) error {
	ordered, err := orderedAdminCIDRs(cidrs)
	if err != nil {
		return err
	}
	migrations, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return err
	}
	if err := postgres.Migrate(ctx, db, migrations); err != nil {
		return err
	}
	// Bước migrate hoàn tất sau khi có hàng để admin init khoá. Lần chạy sau
	// seed thất bại có thể thử lại mà không thay chính sách đã lưu.
	_, err = db.ExecContext(ctx, `
		INSERT INTO iam_security_policy (allowed_admin_cidrs)
		VALUES (string_to_array($1, ',')::cidr[]) ON CONFLICT DO NOTHING
	`, strings.Join(ordered, ","))
	return err
}

// orderedAdminCIDRs chuẩn hoá các CIDR từ lúc migrate hoặc sửa chính sách.
// Trả chuỗi theo thứ tự cố định để PostgreSQL lưu, hoặc lỗi với dải sai.
func orderedAdminCIDRs(cidrs []netip.Prefix) ([]string, error) {
	if len(cidrs) == 0 {
		return nil, errors.New("cần khai báo dải CIDR quản trị ban đầu")
	}
	ordered := make([]string, 0, len(cidrs))
	for _, prefix := range cidrs {
		if !prefix.IsValid() || (prefix.Addr().Is4In6() && prefix.Bits() < 96) {
			return nil, errors.New("CIDR quản trị không hợp lệ")
		}
		if prefix.Addr().Is4In6() {
			prefix = netip.PrefixFrom(prefix.Addr().Unmap(), prefix.Bits()-96)
		}
		ordered = append(ordered, prefix.Masked().String())
	}
	slices.Sort(ordered)
	return slices.Compact(ordered), nil
}
