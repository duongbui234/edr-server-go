package updateservice

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// packageState là cột package.state (06.20 mục 7.1).
type packageState string

const (
	stateAvailable packageState = "available" // Đủ tệp và có khoá đang tin: Agent tải được.
	stateMissing   packageState = "missing"   // Dòng còn mà tệp trong kho thiếu.
	stateLocked    packageState = "locked"    // Khoá ký đã bị gỡ khỏi server.
	stateRemoving  packageState = "removing"  // Đang xoá, chờ bên đang dùng gói trả lời.
)

// storedPackage là một dòng của bảng package, đủ cho trang Gói cập nhật. Các cột về việc
// dùng gói và về Detection engine được đọc thêm khi có phần ghi chúng.
type storedPackage struct {
	ID               uuid.UUID            // Mã của lần nhập.
	Kind             packagecontract.Kind // Loại gói.
	Name             string               // Tên gói luật; rỗng ở hai loại kia.
	Title            string               // Tên gói luật cho người đọc.
	Version          string               // Ba số.
	MinServerVersion string               // Phiên bản server tối thiểu, để hiện.
	ReleasedAt       time.Time            // Giờ phát hành trong manifest.
	FileCount        uint32               // Số tệp.
	TotalBytes       uint64               // Tổng cỡ các tệp.
	ManifestSHA256   []byte               // Mã nội dung, 32 byte.
	KeyIDs           textArray            // Mã khoá của các chữ ký số đã kiểm đúng.
	ImportedByName   string               // Người nhập, tên lúc đó.
	ImportedAt       time.Time            // Giờ vào kho.
	State            packageState         // Tình trạng trong kho.
}

// Packages là phần kho nằm trong PostgreSQL: kho đang có gói nào, tình trạng của chúng, và
// các lượt tải lên (uploads.go).
// Tệp của gói nằm ở gói store.
type Packages struct {
	db *sql.DB // Role runtime: đọc, thêm, sửa bảng package; không xoá được dòng nào.
}

// NewPackages dựng Packages trên db, pool bằng role update_service_runtime.
func NewPackages(db *sql.DB) *Packages { return &Packages{db: db} }

// list trả mọi gói chưa xoá: theo loại, tên, rồi phiên bản mới trước. Số gói có trần nhỏ
// (10 gói Agent, 5 bộ nhận diện, 100 gói luật) nên không phân trang. Trả lỗi của
// PostgreSQL; kho trống thì trả danh sách rỗng, không lỗi.
func (p *Packages) list(ctx context.Context) ([]storedPackage, error) {
	// So phiên bản theo từng số: so theo chữ thì 1.10.0 đứng dưới 1.9.0. CHECK của bảng bảo
	// đảm version luôn là ba số nên phép đổi sang int không lỗi.
	rows, err := p.db.QueryContext(ctx, `
		SELECT package_id, kind, name, title, version, min_server_version, released_at,
		       file_count, total_bytes, manifest_sha256, to_json(key_ids), imported_by_name, imported_at, state
		FROM package
		WHERE state <> 'removed'
		ORDER BY kind, name, string_to_array(version, '.')::int[] DESC`)
	if err != nil {
		return nil, fmt.Errorf("đọc bảng package: %w", err)
	}
	defer func() { _ = rows.Close() }() // Lỗi đọc đã có rows.Err bên dưới.
	var out []storedPackage
	for rows.Next() {
		var row storedPackage
		if err := rows.Scan(&row.ID, &row.Kind, &row.Name, &row.Title, &row.Version, &row.MinServerVersion, &row.ReleasedAt,
			&row.FileCount, &row.TotalBytes, &row.ManifestSHA256, &row.KeyIDs, &row.ImportedByName, &row.ImportedAt, &row.State); err != nil {
			return nil, fmt.Errorf("đọc một dòng của bảng package: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc bảng package: %w", err)
	}
	return out, nil
}

// textArray đọc một cột text[] đã được câu SQL đổi bằng to_json. database/sql không tự đổi
// mảng PostgreSQL sang slice.
type textArray []string

// Scan nhận JSON từ driver, dạng chữ hoặc byte. Trả lỗi khi cột không phải mảng chữ.
func (a *textArray) Scan(src any) error {
	switch raw := src.(type) {
	case []byte:
		return json.Unmarshal(raw, (*[]string)(a))
	case string:
		return json.Unmarshal([]byte(raw), (*[]string)(a))
	default:
		return fmt.Errorf("mảng chữ từ PostgreSQL có kiểu %T", src)
	}
}
