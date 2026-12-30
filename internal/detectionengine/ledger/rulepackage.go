package ledger

// Các gói luật Detection engine đang giữ (06.16 mục 19, 20): nhận gói từ Update Service, trả tình trạng từng gói, và
// đọc danh sách cho trang Gói luật. Việc tính và áp dụng một gói nằm ở packageplan.go và packageapply.go.
//
// Mọi giao dịch ghi về gói luật khoá dòng duy nhất của rule_package_trust trước, nên nhận, áp dụng và báo tình trạng
// không chạy chồng nhau.

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
)

// Tình trạng một gói mà Update Service hỏi tới. Ba tình trạng của gói đang giữ dùng hằng ở hợp đồng (RulePackagePending…).
const (
	PackageNeeded  = "needed"  // Chưa có nội dung: Update Service phải gửi rules.json.
	PackageRemoved = "removed" // Đã gỡ, hoặc đã có bản mới hơn thay: Update Service xoá tệp.
)

// PackageStates trả ba tình trạng của gói đang giữ, để số đo có đủ đường kể cả khi chưa có gói nào.
func PackageStates() []string {
	return []string{contract.RulePackagePending, contract.RulePackageRejected, contract.RulePackageApplied}
}

var (
	// ErrPackageNotFound báo không giữ gói với lần nhập đó.
	ErrPackageNotFound = errors.New("không có gói luật")
	// ErrPackageChanged báo gói không còn chờ xem trước: đã được áp dụng, hoặc bị từ chối.
	ErrPackageChanged = errors.New("gói luật không còn chờ áp dụng")
)

// PackageRule là một luật trong tệp rules.json, đã kiểm và chuẩn hoá.
type PackageRule struct {
	ID      uuid.UUID   // Tính từ tên gói và mã luật, nên giống nhau qua mọi phiên bản của gói.
	Key     string      // Mã luật do bên phát hành đặt.
	Name    string      // Tên hiện ở trang Luật và trong cảnh báo.
	Content RuleContent // Nội dung của phiên bản luật.
}

// PackageProblem là một chỗ sai của gói. Tên JSON là tên cột rule_package.problems và của phản hồi REST.
type PackageProblem struct {
	RuleKey string `json:"rule_key"` // Mã luật sai; rỗng khi lỗi của cả tệp hoặc luật thiếu mã.
	Code    string `json:"code"`     // Mã lỗi ổn định, ví dụ FIELD_TYPE.
	Detail  string `json:"detail"`   // Trường nào, ở đâu.
}

// PackageRef là một gói luật đang nằm trong kho của Update Service. Bên gọi đã kiểm khuôn mọi trường.
type PackageRef struct {
	ID       uuid.UUID // Lần nhập. Nhập lại cùng tệp là một ID khác.
	Name     string    // Tên gói.
	Version  [3]uint32 // Ba số của phiên bản.
	Manifest []byte    // Mã nội dung: SHA-256 của manifest, 32 byte.
	KeyIDs   []string  // Mã các khoá đã ký gói.
}

// packageRefJSON là khuôn của một PackageRef trong tham số JSON của adoptSQL và statusSQL. Tên là tên cột ở hai câu đó.
type packageRefJSON struct {
	ID       uuid.UUID `json:"package_id"`
	Name     string    `json:"name"`
	Version  [3]uint32 `json:"version"`
	Manifest string    `json:"manifest_sha256"` // Dạng hex: JSON không chứa byte thô được.
	KeyIDs   []string  `json:"key_ids"`
}

// packageRefs đóng gói refs thành tham số JSON. Danh sách rỗng thành null; hai câu SQL chịu được.
func packageRefs(refs []PackageRef) (string, error) {
	var out []packageRefJSON
	for _, ref := range refs {
		// Từng trường như chú thích ở packageRefJSON.
		out = append(out, packageRefJSON{ID: ref.ID, Name: ref.Name, Version: ref.Version, Manifest: hex.EncodeToString(ref.Manifest), KeyIDs: ref.KeyIDs})
	}
	data, err := json.Marshal(out)
	if err != nil {
		return "", fmt.Errorf("đóng gói danh sách gói luật: %w", err)
	}
	return string(data), nil
}

// PackageStatus là tình trạng của một gói Update Service vừa hỏi.
type PackageStatus struct {
	ID           uuid.UUID        // Lần nhập được hỏi.
	State        string           // Một trong ba tình trạng của gói đang giữ, PackageNeeded hoặc PackageRemoved.
	Problems     []PackageProblem // Các luật sai, khi gói bị từ chối.
	ProblemCount uint32           // Tổng số luật sai, trước khi danh sách bị cắt.
}

// lockTrustSQL khoá cửa chung của mọi giao dịch về gói luật, và đọc các khoá đang tin.
const lockTrustSQL = `SELECT to_json(key_ids) FROM rule_package_trust FOR UPDATE`

// saveTrustSQL lưu danh sách khoá đang tin ($1, NULL là rỗng). Giống bản đang có thì không ghi, vì câu này chạy mỗi
// phút.
const saveTrustSQL = `UPDATE rule_package_trust SET key_ids = coalesce($1::text[], '{}')
  WHERE key_ids IS DISTINCT FROM coalesce($1::text[], '{}')`

// adoptSQL cho gói đang giữ nhận mã lần nhập và mã khoá mới nhất. $1: danh sách gói dạng JSON. Nhờ vậy gói được ký thêm
// bằng khoá mới lại áp dụng được. Gói vắng trong danh sách thì không đổi.
const adoptSQL = `
UPDATE rule_package p SET package_id = s.package_id, key_ids = s.key_ids
FROM jsonb_to_recordset(coalesce(NULLIF($1::jsonb, 'null'), '[]')) AS s(package_id uuid, name text, version integer[], manifest_sha256 text, key_ids text[])
WHERE p.name = s.name AND p.version = s.version AND p.manifest_sha256 = decode(s.manifest_sha256, 'hex')
  AND (p.package_id, p.key_ids) IS DISTINCT FROM (s.package_id, s.key_ids)`

// statusSQL trả tình trạng từng gói của danh sách $1. Thứ tự các nhánh WHEN đúng bằng năm bước ở 06.20 mục 8.3; đổi thứ
// tự là xoá nhầm gói.
const statusSQL = `
SELECT s.package_id,
  CASE
    WHEN held.state = 'applied' THEN 'applied'                                        -- Bước 1: đang dùng đúng nội dung này.
    WHEN used.version > s.version AND used.key_ids && trust.key_ids THEN 'removed'     -- Bước 2: đã có bản mới hơn, khoá còn tin.
    WHEN held.state IS NOT NULL THEN held.state                                        -- Bước 3: pending hoặc rejected.
    WHEN gone.package_id IS NOT NULL THEN 'removed'                                    -- Bước 4: lần nhập này đã bị gỡ hay bị thay.
    ELSE 'needed'                                                                      -- Bước 5: chưa có nội dung.
  END AS state,
  coalesce(held.problems, '[]') AS problems, coalesce(held.problem_count, 0) AS problem_count
FROM jsonb_to_recordset(coalesce(NULLIF($1::jsonb, 'null'), '[]')) AS s(package_id uuid, name text, version integer[], manifest_sha256 text)
CROSS JOIN rule_package_trust trust
LEFT JOIN rule_package held ON held.name = s.name AND held.version = s.version AND held.manifest_sha256 = decode(s.manifest_sha256, 'hex')
LEFT JOIN rule_package used ON used.name = s.name AND used.state = 'applied'
LEFT JOIN rule_package_removed gone ON gone.package_id = s.package_id`

// lockTrust khoá dòng rule_package_trust trong tx và trả các mã khoá đang tin.
func lockTrust(ctx context.Context, tx *sql.Tx) ([]string, error) {
	var (
		raw  []byte // key_ids dạng JSON.
		keys []string
	)
	if err := tx.QueryRowContext(ctx, lockTrustSQL).Scan(&raw); err != nil {
		return nil, fmt.Errorf("khoá danh sách khoá gói luật: %w", err)
	}
	if err := json.Unmarshal(raw, &keys); err != nil {
		return nil, fmt.Errorf("đọc danh sách khoá gói luật: %w", err)
	}
	return keys, nil
}

// adoptPackages nhận mã lần nhập và mã khoá mới của refs, rồi trả tình trạng từng gói. Gọi sau lockTrust.
func adoptPackages(ctx context.Context, tx *sql.Tx, refs []PackageRef) ([]PackageStatus, error) {
	list, err := packageRefs(refs)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, adoptSQL, list); err != nil {
		return nil, fmt.Errorf("nhận mã lần nhập của gói luật: %w", err)
	}
	var out []PackageStatus
	if err := each(ctx, tx, func(rows *sql.Rows) error {
		var (
			s        PackageStatus
			problems []byte
		)
		if err := rows.Scan(&s.ID, &s.State, &problems, &s.ProblemCount); err != nil {
			return err
		}
		if err := json.Unmarshal(problems, &s.Problems); err != nil {
			return err
		}
		out = append(out, s)
		return nil
	}, statusSQL, list); err != nil {
		return nil, fmt.Errorf("đọc tình trạng gói luật: %w", err)
	}
	return out, nil
}

// SyncPackages nhận danh sách gói luật trong kho của Update Service và các khoá đang tin, rồi trả tình trạng từng gói
// (06.16 mục 20). Gọi lại bao nhiêu lần cũng cho cùng kết quả.
//
// Tham số:
//   - refs:    mọi gói luật trong kho, không trùng tên và phiên bản. Rỗng được.
//   - trusted: mọi mã khoá gói luật đang tin. Rỗng là không khoá nào, và danh sách rỗng đó vẫn được lưu: đó là lúc
//     khoá cuối cùng bị gỡ vì đã lộ.
//
// Trả lỗi PostgreSQL thì không gì được ghi.
func (l *Ledger) SyncPackages(ctx context.Context, refs []PackageRef, trusted []string) ([]PackageStatus, error) {
	var out []PackageStatus
	err := l.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := lockTrust(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, saveTrustSQL, trusted); err != nil {
			return fmt.Errorf("lưu danh sách khoá gói luật: %w", err)
		}
		var err error
		out, err = adoptPackages(ctx, tx, refs)
		return err
	})
	return out, err
}

// PackageContent là nội dung một gói mà Update Service vừa giao, đã đọc và kiểm.
type PackageContent struct {
	PackageRef                  // Gói nào.
	Title      string           // Tên cho người đọc, trong manifest.
	ReleasedAt time.Time        // Giờ phát hành, trong manifest.
	ImportedBy string           // Tên người nhập; rỗng khi Update Service nhận lại gói từ kho.
	RulesJSON  []byte           // Nguyên tệp rules.json. Chỉ lưu khi không có luật nào sai.
	RuleCount  int              // Số luật trong tệp.
	Problems   []PackageProblem // Các luật sai, đã cắt theo trần của hợp đồng.
	BadRules   int              // Số luật sai. 0: gói vào chờ xem trước; khác 0: gói bị từ chối.
}

// PutPackage lưu nội dung một gói (06.16 mục 20) và trả tình trạng của nó. Chỉ ghi khi tình trạng đang là
// PackageNeeded, nên gửi lại cho cùng kết quả, và lần gửi tới muộn không làm sống lại gói vừa bị gỡ.
//
// Bản bị từ chối cũ hơn của cùng tên bị xoá: không ai dùng được chúng nữa. Lần nhập của chúng được ghi là đã gỡ, không
// thì lượt báo sau Update Service lại giao chúng tới.
//
// Trả lỗi PostgreSQL thì không gì được ghi. SQLSTATE lớp 22 hay 23 nghĩa là gửi lại cũng vô ích.
func (l *Ledger) PutPackage(ctx context.Context, c PackageContent) (PackageStatus, error) {
	var out PackageStatus
	err := l.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := lockTrust(ctx, tx); err != nil {
			return err
		}
		found, err := adoptPackages(ctx, tx, []PackageRef{c.PackageRef})
		if err != nil {
			return err
		}
		if out = found[0]; out.State != PackageNeeded { // Hỏi một gói thì luôn được đúng một dòng.
			return nil
		}
		if _, err := tx.ExecContext(ctx, `
			WITH old AS (DELETE FROM rule_package WHERE name = $1 AND version < $2::integer[] AND state = 'rejected' RETURNING package_id)
			INSERT INTO rule_package_removed (package_id) SELECT package_id FROM old ON CONFLICT DO NOTHING`, c.Name, versionArray(c.Version)); err != nil {
			return fmt.Errorf("xoá các bản bị từ chối cũ hơn: %w", err)
		}
		state, content := contract.RulePackagePending, c.RulesJSON
		if c.BadRules > 0 {
			state, content = contract.RulePackageRejected, nil
		}
		problems, err := json.Marshal(append([]PackageProblem{}, c.Problems...)) // Không bao giờ là null: cột đòi một mảng.
		if err != nil {
			return fmt.Errorf("đóng gói danh sách luật sai: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO rule_package (name, version, manifest_sha256, package_id, key_ids, title, released_at, imported_by_name,
			  state, rules_json, rule_count, problems, problem_count)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
			c.Name, versionArray(c.Version), c.Manifest, c.ID, c.KeyIDs, c.Title, c.ReleasedAt, c.ImportedBy,
			state, content, c.RuleCount, string(problems), c.BadRules); err != nil {
			return fmt.Errorf("lưu gói luật: %w", err)
		}
		out.State, out.Problems, out.ProblemCount = state, c.Problems, uint32(c.BadRules) // #nosec G115 -- tối đa MaxPackageRules.
		return nil
	})
	return out, err
}

// versionArray đổi phiên bản sang mảng PostgreSQL. Dạng mảng thì PostgreSQL so 3.10.0 lớn hơn 3.9.0.
func versionArray(v [3]uint32) []int32 {
	return []int32{int32(v[0]), int32(v[1]), int32(v[2])} // #nosec G115 -- mỗi số tối đa 999.999, kiểm ở bên gọi và ở CHECK.
}
