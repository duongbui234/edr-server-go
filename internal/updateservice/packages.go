package updateservice

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
	"github.com/duongbui234/edr-server-go/internal/updateservice/store"
)

// packageState là cột package.state (06.20 mục 7.1).
type packageState string

const (
	stateAvailable packageState = "available" // Đủ tệp và có khoá đang tin: Agent tải được.
	stateMissing   packageState = "missing"   // Dòng còn mà tệp trong kho thiếu.
	stateLocked    packageState = "locked"    // Khoá ký đã bị gỡ khỏi server.
	stateRemoving  packageState = "removing"  // Đang xoá, chờ bên đang dùng gói trả lời.
	stateRemoved   packageState = "removed"   // Đã xoá. Dòng giữ lại để biết phiên bản nào đã dùng cho nội dung nào.
)

// importedBySystem là tên người nhập của gói mà lượt soát nhận lại từ kho.
const importedBySystem = "Hệ thống"

// storedPackage là một dòng của bảng package, đủ cho trang Gói cập nhật.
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
	Review           ruleReview           // Tình trạng ở Detection engine; State rỗng ở hai loại kia.
	Uses             textArray            // Đang được dùng vào việc gì, theo lần báo gần nhất.
	RemoveError      string               // Vì sao lần xoá gần nhất không được; rỗng khi chưa có.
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
		       file_count, total_bytes, manifest_sha256, to_json(key_ids), imported_by_name, imported_at, state,
		       COALESCE(rule_review, ''), rule_problems, rule_problem_count, to_json(uses), COALESCE(remove_error, '')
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
			&row.FileCount, &row.TotalBytes, &row.ManifestSHA256, &row.KeyIDs, &row.ImportedByName, &row.ImportedAt, &row.State,
			&row.Review.State, &row.Review.Problems, &row.Review.Count, &row.Uses, &row.RemoveError); err != nil {
			return nil, fmt.Errorf("đọc một dòng của bảng package: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc bảng package: %w", err)
	}
	return out, nil
}

// livePackage là gói đang sống (chưa removed), phần mà việc nhập và lượt soát cần: nó là gói
// nào, và thư mục của nó phải ở đâu.
type livePackage struct {
	ID             uuid.UUID            // Mã của lần nhập, cũng là tên thư mục trong .locked và .trash.
	Kind           packagecontract.Kind // Loại gói.
	Name           string               // Tên gói luật; rỗng ở hai loại kia.
	Version        string               // Ba số.
	ManifestSHA256 []byte               // Mã nội dung.
	State          packageState         // Tình trạng trong kho.
	Before         packageState         // Tình trạng trở về khi đang removing; rỗng ở tình trạng khác.
	KeyIDs         textArray            // Mã khoá đã kiểm đúng.
}

// home là chỗ Agent tải gói này.
func (l livePackage) home() store.Dir { return store.PackageDir(l.Kind, l.Name, l.Version) }

// condition là tình trạng do lượt soát tính: available, missing hoặc locked. Gói đang xoá vẫn
// được soát, vì nó có thể trở về.
func (l livePackage) condition() packageState {
	if l.State == stateRemoving {
		return l.Before
	}
	return l.State
}

// owns cho biết phần đầu header là của đúng nội dung gói này.
func (l livePackage) owns(header packagecontract.Header) bool {
	id := header.ContentID()
	return bytes.Equal(id[:], l.ManifestSHA256)
}

// liveColumns là các cột scanLive đọc, đúng thứ tự.
const liveColumns = `package_id, kind, name, version, manifest_sha256, state, COALESCE(state_before, ''), to_json(key_ids)`

// scanLive đọc một dòng theo liveColumns. scan là Scan của sql.Row hoặc sql.Rows.
func scanLive(scan func(...any) error) (livePackage, error) {
	var l livePackage
	err := scan(&l.ID, &l.Kind, &l.Name, &l.Version, &l.ManifestSHA256, &l.State, &l.Before, &l.KeyIDs)
	return l, err
}

// live trả mọi gói đang sống, không khoá dòng nào. Trả lỗi của PostgreSQL.
func (p *Packages) live(ctx context.Context) ([]livePackage, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT `+liveColumns+` FROM package WHERE state <> 'removed' ORDER BY imported_at, package_id`)
	if err != nil {
		return nil, fmt.Errorf("đọc các gói đang có: %w", err)
	}
	defer func() { _ = rows.Close() }() // Lỗi đọc đã có rows.Err bên dưới.
	var out []livePackage
	for rows.Next() {
		l, err := scanLive(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("đọc một gói đang có: %w", err)
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc các gói đang có: %w", err)
	}
	return out, nil
}

// findLive tìm gói đang sống theo loại, tên và phiên bản; nil khi không có.
//
// lock giữ khoá dòng tới hết giao dịch: đặt true khi sắp đổi trạng thái của gói.
func findLive(ctx context.Context, tx *sql.Tx, kind packagecontract.Kind, name, version string, lock bool) (*livePackage, error) {
	return oneLive(ctx, tx, lock, `kind = $1 AND name = $2 AND version = $3`, kind, name, version)
}

// lockLive đọc gói id và giữ khoá dòng; nil khi gói đã removed.
func lockLive(ctx context.Context, tx *sql.Tx, id uuid.UUID) (*livePackage, error) {
	return oneLive(ctx, tx, true, `package_id = $1`, id)
}

// lockLiveContent tìm gói đang sống có mã nội dung content và giữ khoá dòng; nil khi không
// có. Mã nội dung gồm cả loại, tên và phiên bản, nên nhiều nhất một gói khớp.
func lockLiveContent(ctx context.Context, tx *sql.Tx, content []byte) (*livePackage, error) {
	return oneLive(ctx, tx, true, `manifest_sha256 = $1`, content)
}

// oneLive đọc gói đang sống khớp điều kiện where, một đoạn SQL viết sẵn trong mã với tham số
// args; nil khi không có. lock giữ khoá dòng tới hết giao dịch. Trả lỗi của PostgreSQL.
func oneLive(ctx context.Context, tx *sql.Tx, lock bool, where string, args ...any) (*livePackage, error) {
	query := `SELECT ` + liveColumns + ` FROM package WHERE state <> 'removed' AND ` + where
	if lock {
		query += ` FOR UPDATE`
	}
	l, err := scanLive(tx.QueryRowContext(ctx, query, args...).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("tìm gói đang có trong kho: %w", err)
	}
	return &l, nil
}

// setCondition ghi tình trạng vừa tính và mã khoá của gói l mà tx đang giữ khoá dòng. Gói
// đang xoá thì vẫn đang xoá, chỉ tình trạng trở về là đổi. Trả lỗi của PostgreSQL.
func setCondition(ctx context.Context, tx *sql.Tx, l livePackage, condition packageState, keys []string) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE package
		SET state = CASE WHEN state = 'removing' THEN state ELSE $2 END,
		    state_before = CASE WHEN state = 'removing' THEN $2 END,
		    key_ids = $3
		WHERE package_id = $1`, l.ID, string(condition), keys); err != nil {
		return fmt.Errorf("ghi tình trạng của gói: %w", err)
	}
	return nil
}

// arrival là một gói sắp có dòng mới trong kho, do nhập hoặc do nhận lại.
type arrival struct {
	ID         uuid.UUID               // Mã mới của lần này.
	Package    packagecontract.Package // Gói đã kiểm, đúng bản đang nằm ở chỗ Agent tải.
	FileName   string                  // Tên tệp người dùng chọn; rỗng khi nhận lại từ kho.
	ImportedBy uuid.NullUUID           // Người nhập; NULL khi nhận lại từ kho.
	ByName     string                  // Tên người đó lúc nhập, hoặc importedBySystem.
	At         time.Time               // Giờ vào kho.
}

// insertPackage thêm dòng của một gói vừa tới chỗ Agent tải, ở tình trạng available. Trả lỗi
// của PostgreSQL, gồm cả khi phiên bản đó đang có gói sống.
func insertPackage(ctx context.Context, tx *sql.Tx, a arrival) error {
	m, id := a.Package.Manifest, a.Package.Header.ContentID()
	var review any // Gói luật bắt đầu ở "chờ giao cho Detection engine"; hai loại kia không có cột này.
	if m.Kind == packagecontract.KindRules {
		review = contract.ReviewWaiting
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO package (package_id, kind, name, title, version, manifest_sha256, key_ids, min_server_version, released_at,
		                     file_count, total_bytes, file_name, imported_by, imported_by_name, imported_at, state, rule_review)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, 'available', $16)`,
		a.ID, m.Kind, m.Name, m.Title, m.Version.String(), id[:], keyNames(a.Package.KeyIDs), m.MinServerVersion.String(), m.ReleasedAt,
		len(m.Files), m.ContentSize(), a.FileName, a.ImportedBy, a.ByName, a.At, review); err != nil {
		return fmt.Errorf("thêm gói vào kho: %w", err)
	}
	return nil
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
