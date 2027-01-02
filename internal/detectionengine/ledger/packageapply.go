package ledger

// Xem trước và áp dụng một gói luật (06.16 mục 21, 22). Việc với từng luật do planPackage tính; file này đọc trạng thái
// cho nó, rồi ghi kết quả của nó trong một giao dịch.
//
// Thứ tự khoá, nối tiếp thứ tự của các giao dịch khác: khoá trần → rule_package_trust → rule → scan_task.

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

var (
	// ErrPackageKeyRemoved báo không khoá nào của gói còn được tin, nên không biết gói có do kẻ giữ khoá lộ làm ra không.
	ErrPackageKeyRemoved = errors.New("khoá ký của gói luật đã bị gỡ")
	// ErrPackageNotNewer báo đang dùng một phiên bản bằng hoặc mới hơn.
	ErrPackageNotNewer = errors.New("đang dùng phiên bản gói luật bằng hoặc mới hơn")
	// ErrPreviewStale báo có luật hoặc gói đã đổi từ lúc xem trước, nên thứ sắp áp dụng không còn là thứ đã xem.
	ErrPreviewStale = errors.New("bản xem trước đã cũ")
)

// ActionPackageApply là hành động kiểm toán của việc áp dụng một gói luật.
const ActionPackageApply = "rule_package.apply"

// Vì sao một gói không áp dụng được lúc này, trùng chữ với trường blocked của REST.
const (
	BlockNone       = "none"        // Không bị chặn.
	BlockKeyRemoved = "key_removed" // Không khoá nào của gói còn được tin.
	BlockNotNewer   = "not_newer"   // Đang dùng một phiên bản bằng hoặc mới hơn, khoá còn tin.
)

// PackageInfo là một gói Detection engine đang giữ, cho trang Gói luật.
type PackageInfo struct {
	ID           uuid.UUID        // Lần nhập hiện tại.
	Name         string           // Tên gói.
	Version      string           // Ba số nối bằng dấu chấm.
	Manifest     string           // Mã nội dung, 64 chữ số hex.
	Title        string           // Tên cho người đọc.
	ReleasedAt   time.Time        // Giờ phát hành.
	ImportedBy   string           // Tên người nhập; rỗng khi Update Service nhận lại gói từ kho.
	ReceivedAt   time.Time        // Lúc Detection engine nhận nội dung.
	State        string           // Một trong ba tình trạng ở hợp đồng.
	RuleCount    uint32           // Số luật trong tệp.
	Problems     []PackageProblem // Các luật sai, khi gói bị từ chối.
	ProblemCount uint32           // Tổng số luật sai.
	AppliedAt    time.Time        // Lúc áp dụng; zero khi gói chưa được áp dụng.
	AppliedBy    string           // Tên người áp dụng.
	Blocked      string           // BlockNone, BlockKeyRemoved hoặc BlockNotNewer.
	Running      uint32           // Số luật của gói đang chạy, khi gói đang dùng.
}

// packagesSQL đọc các gói đang giữ. $1: ID một gói, NULL là mọi gói. Gói đang dùng mà không khoá nào còn tin thì không
// chặn bản khác: không thì một gói giả mang số 999999.0.0 chặn gói thật mãi.
const packagesSQL = `
SELECT p.package_id, p.name, array_to_string(p.version, '.'), encode(p.manifest_sha256, 'hex'), p.title, p.released_at, p.imported_by_name,
  p.received_at, p.state, p.rule_count, p.problems, p.problem_count, p.applied_at, coalesce(p.applied_by_name, ''),
  CASE
    WHEN NOT p.key_ids && trust.key_ids THEN '` + BlockKeyRemoved + `'
    WHEN p.state <> 'applied' AND used.version >= p.version AND used.key_ids && trust.key_ids THEN '` + BlockNotNewer + `'
    ELSE '` + BlockNone + `'
  END,
  CASE WHEN p.state = 'applied' THEN (SELECT count(*) FROM rule r WHERE r.package_name = p.name AND r.mode IN ('trial', 'alert') AND r.deleted_at IS NULL) ELSE 0 END
FROM rule_package p
CROSS JOIN rule_package_trust trust
LEFT JOIN rule_package used ON used.name = p.name AND used.state = 'applied'
WHERE $1::uuid IS NULL OR p.package_id = $1
ORDER BY p.name, p.version DESC, p.manifest_sha256`

// Packages trả mọi gói luật đang giữ, theo tên rồi phiên bản mới trước. Trả lỗi khi PostgreSQL không trả lời.
func (l *Ledger) Packages(ctx context.Context) ([]PackageInfo, error) {
	return readPackages(ctx, l.db, uuid.NullUUID{})
}

// readPackages chạy packagesSQL cho một gói (only hợp lệ) hay mọi gói, trên pool hoặc trong một giao dịch.
func readPackages(ctx context.Context, q querier, only uuid.NullUUID) ([]PackageInfo, error) {
	var out []PackageInfo
	if err := each(ctx, q, func(rows *sql.Rows) error {
		var (
			p        PackageInfo
			problems []byte
			applied  sql.NullTime
		)
		if err := rows.Scan(&p.ID, &p.Name, &p.Version, &p.Manifest, &p.Title, &p.ReleasedAt, &p.ImportedBy, &p.ReceivedAt, &p.State,
			&p.RuleCount, &problems, &p.ProblemCount, &applied, &p.AppliedBy, &p.Blocked, &p.Running); err != nil {
			return err
		}
		if err := json.Unmarshal(problems, &p.Problems); err != nil {
			return err
		}
		p.AppliedAt = applied.Time
		out = append(out, p)
		return nil
	}, packagesSQL, only); err != nil {
		return nil, fmt.Errorf("đọc các gói luật: %w", err)
	}
	return out, nil
}

// pendingPackage đọc gói id trong q và kiểm nó còn chờ xem trước, với đúng nội dung của file.
//
// Trả ErrPackageNotFound khi không giữ gói đó, ErrPackageChanged khi gói không còn chờ, hoặc lỗi PostgreSQL. Gói tìm thấy
// luôn được trả kèm lỗi ErrPackageChanged.
func pendingPackage(ctx context.Context, q querier, file PackageFile) (PackageInfo, error) {
	found, err := readPackages(ctx, q, uuid.NullUUID{UUID: file.ID, Valid: true}) // Valid: chỉ đọc đúng gói này.
	switch {
	case err != nil:
		return PackageInfo{}, err
	case len(found) == 0:
		return PackageInfo{}, ErrPackageNotFound
	case found[0].State != contract.RulePackagePending, found[0].Name != file.Name, found[0].Manifest != file.Manifest:
		// Khác tên hay mã nội dung thì các luật bên gọi vừa đọc không phải của gói này.
		return found[0], ErrPackageChanged
	}
	return found[0], nil
}

// PackageFile là tệp rules.json của một gói đang chờ, để bên gọi đọc thành các luật ngoài giao dịch.
type PackageFile struct {
	ID       uuid.UUID // Lần nhập.
	Name     string    // Tên gói, thành phần của rule_id.
	Manifest string    // Mã nội dung, để lần đọc sau biết vẫn là đúng nội dung này.
	Data     []byte    // Nguyên tệp.
}

// PackageFile đọc tệp của gói id đang chờ xem trước. Trả ErrPackageNotFound, ErrPackageChanged khi gói đã được áp dụng
// hoặc bị từ chối, hoặc lỗi PostgreSQL.
func (l *Ledger) PackageFile(ctx context.Context, id uuid.UUID) (PackageFile, error) {
	out := PackageFile{ID: id}
	var state string
	err := l.db.QueryRowContext(ctx, `SELECT name, encode(manifest_sha256, 'hex'), state, rules_json FROM rule_package WHERE package_id = $1`, id).
		Scan(&out.Name, &out.Manifest, &state, &out.Data)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return PackageFile{}, ErrPackageNotFound
	case err != nil:
		return PackageFile{}, fmt.Errorf("đọc tệp của gói luật: %w", err)
	case state != contract.RulePackagePending:
		return PackageFile{}, ErrPackageChanged
	}
	return out, nil
}

// heldRulesSQL đọc mọi luật có câu truy vấn (06.16 mục 21.1). $1: tên gói; $2: rule_id tính từ các luật trong tệp.
// Luật "Đối chiếu IoC" và luật không quét kho không có câu truy vấn: chúng không chiếm chỗ, và change_seq của luật IoC
// tăng mỗi lần danh sách IoC đổi, nên tính cả chúng thì bản xem trước luôn cũ.
const heldRulesSQL = `
SELECT r.rule_id, r.change_seq, r.mode, coalesce(r.resume_mode, ''),
  r.rule_id = ANY ($2::uuid[]) OR r.package_name IS NOT DISTINCT FROM $1 AS ours,          -- Luật của gói này, còn hay đã bỏ.
  r.package_present,                                                                       -- Có trong phiên bản đang áp dụng.
  coalesce(CASE WHEN r.mode = 'paused' AND r.package_pause_seq = r.change_seq THEN r.package_pause END, '') AS system_paused, -- Lý do hệ thống tạm dừng; rỗng: không phải hệ thống, hoặc SOC đã đụng vào.
  v.window_seconds, v.every_seconds                                                        -- Loại luật, để tính chỗ.
FROM rule r JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version
-- Luật Nháp của gói mà người vận hành giấu khi lùi bản (mục 27) vẫn được tính, nếu không lần áp dụng sau thêm trùng rule_id.
WHERE v.language = 'pipe' AND (r.deleted_at IS NULL OR r.package_name = $1 OR r.rule_id = ANY ($2::uuid[]))
ORDER BY r.rule_id`

// readHeldRules đọc trạng thái mà planPackage cần: mọi luật có câu truy vấn, và nội dung của các luật thuộc gói name.
//
// q phải cho hai câu thấy cùng một thời điểm: giao dịch REPEATABLE READ khi xem trước, hoặc giao dịch đang giữ khoá trần
// khi áp dụng.
func readHeldRules(ctx context.Context, q querier, name string, rules []PackageRule) ([]heldRule, error) {
	ids := make([]string, len(rules))
	for i, r := range rules {
		ids[i] = r.ID.String()
	}
	var (
		out  []heldRule
		ours []string              // Luật của gói, để đọc nội dung.
		at   = map[uuid.UUID]int{} // Vị trí của chúng trong out.
	)
	if err := each(ctx, q, func(rows *sql.Rows) error {
		var h heldRule
		if err := rows.Scan(&h.id, &h.seq, &h.mode, &h.resume, &h.ours, &h.present, &h.paused, &h.shape.window, &h.shape.every); err != nil {
			return err
		}
		if h.ours {
			ours, at[h.id] = append(ours, h.id.String()), len(out)
		}
		out = append(out, h)
		return nil
	}, heldRulesSQL, name, ids); err != nil {
		return nil, fmt.Errorf("đọc trạng thái luật: %w", err)
	}
	if err := each(ctx, q, func(rows *sql.Rows) error {
		var (
			id             uuid.UUID
			key, title     string
			c              RuleContent
			fields, attack []byte
		)
		if err := rows.Scan(append([]any{&id, &key, &title}, contentTargets(&c, &fields, &attack)...)...); err != nil {
			return err
		}
		if err := decodeArrays(&c, fields, attack); err != nil {
			return err
		}
		h := &out[at[id]]
		h.key, h.name, h.content = key, title, c
		return nil
	}, `SELECT r.rule_id, coalesce(r.package_key, ''), r.name, `+contentColumns+`
		FROM rule r JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version WHERE r.rule_id = ANY($1::uuid[])`, ours); err != nil {
		return nil, fmt.Errorf("đọc nội dung luật của gói: %w", err)
	}
	return out, nil
}

// siblings là các phiên bản cùng tên với một gói, kể cả chính nó.
type siblings struct {
	lines    []string // Phiên bản, mã nội dung và tình trạng của từng bản, đi vào mã bản xem trước.
	replaces string   // Phiên bản đang dùng sẽ bị thay; rỗng khi chưa dùng bản nào.
	drops    []string // Các bản nhỏ hơn đang chờ hay bị từ chối, sẽ rời kho cùng lúc.
}

// readSiblings đọc mọi phiên bản đang giữ cùng tên với gói id.
func readSiblings(ctx context.Context, q querier, id uuid.UUID) (siblings, error) {
	var out siblings
	if err := each(ctx, q, func(rows *sql.Rows) error {
		var (
			version, manifest, state string
			older                    bool // Nhỏ hơn gói id.
		)
		if err := rows.Scan(&version, &manifest, &state, &older); err != nil {
			return err
		}
		out.lines = append(out.lines, version+" "+manifest+" "+state)
		switch {
		case state == contract.RulePackageApplied:
			out.replaces = version
		case older:
			out.drops = append(out.drops, version)
		}
		return nil
	}, `SELECT array_to_string(o.version, '.'), encode(o.manifest_sha256, 'hex'), o.state, o.version < p.version
		FROM rule_package p JOIN rule_package o ON o.name = p.name WHERE p.package_id = $1 ORDER BY o.version, o.manifest_sha256`, id); err != nil {
		return siblings{}, fmt.Errorf("đọc các phiên bản của gói luật: %w", err)
	}
	return out, nil
}

// previewToken trả mã của bản xem trước (06.16 mục 21.4): SHA-256 dạng hex của gói, các bản cùng tên và số lần đổi của
// mọi luật có câu truy vấn. Mã không phải bí mật; nó chỉ cho biết có gì đổi từ lúc xem.
func previewToken(p PackageInfo, same siblings, held []heldRule) string {
	lines := append([]string{p.Name, p.Version, p.Manifest}, same.lines...)
	for _, h := range held {
		lines = append(lines, h.id.String()+" "+strconv.FormatInt(h.seq, 10))
	}
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}

// PackageChange là một dòng của bản xem trước.
type PackageChange struct {
	Kind        string    // ChangeAdded, ChangeChanged hoặc ChangeDropped.
	Key         string    // Mã luật trong gói.
	ID          uuid.UUID // Luật đang có, hoặc ID mà luật mới sẽ có.
	Name        string    // Tên trong bản mới; luật bị bỏ thì tên hiện tại.
	Counting    bool      // Luật đếm.
	Before      string    // Chế độ hiện tại; rỗng khi luật chưa có.
	After       string    // Chế độ sau khi áp dụng.
	NoSlot      bool      // Hết chỗ nên vào Nháp, bị tạm dừng, hoặc không chạy lại được.
	Remembered  string    // Chế độ trước lúc tạm dừng, khi Before là paused.
	RestSkipped bool      // Luật chạy lại và đoạn đã nghỉ ghi là đã bỏ qua.
}

// PackagePreview là việc sẽ làm nếu áp dụng gói ngay bây giờ.
type PackagePreview struct {
	Package   PackageInfo     // Gói đang xem.
	Token     string          // Gửi lại khi áp dụng.
	Replaces  string          // Phiên bản đang dùng sẽ bị thay; rỗng khi áp dụng lần đầu.
	Changes   []PackageChange // Theo thứ tự trong gói, rồi tới luật bị bỏ theo mã luật.
	Unchanged uint32          // Số luật trong gói không đổi gì.
	Drops     []string        // Các phiên bản nhỏ hơn đang chờ hay bị từ chối, sẽ rời kho cùng lúc.
}

// changes trả các dòng của bản xem trước, và số luật không đổi.
func (p packagePlan) changes() ([]PackageChange, uint32) {
	var (
		out       []PackageChange
		unchanged uint32
	)
	for _, list := range [][]plannedRule{p.rules, p.dropped} {
		for _, r := range list {
			if r.kind == "" {
				unchanged++
				continue
			}
			// Từng trường như chú thích ở PackageChange.
			out = append(out, PackageChange{
				Kind: r.kind, Key: r.rule.Key, ID: r.rule.ID, Name: r.rule.Name, Counting: !shapeOf(r.rule.Content).filter(),
				Before: r.before, After: r.after, NoSlot: r.noSlot, Remembered: r.remembered, RestSkipped: r.skipRest,
			})
		}
	}
	return out, unchanged
}

// PreviewPackage tính việc sẽ làm nếu áp dụng gói ngay bây giờ (06.16 mục 21). Không ghi gì.
//
// Tham số:
//   - file:  gói vừa đọc bằng PackageFile.
//   - rules: các luật trong tệp, đã kiểm.
//
// Trả ErrPackageNotFound, ErrPackageChanged hoặc lỗi PostgreSQL. Gói bị chặn vẫn xem được; lý do nằm ở Package.Blocked.
func (l *Ledger) PreviewPackage(ctx context.Context, file PackageFile, rules []PackageRule) (PackagePreview, error) {
	// RepeatableRead: luật, nội dung và gói đang dùng thuộc cùng một thời điểm. ReadOnly: chặn nhầm lẫn ghi ở đây.
	tx, err := l.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return PackagePreview{}, fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Giao dịch chỉ đọc nên không có gì để commit.
	info, err := pendingPackage(ctx, tx, file)
	if err != nil {
		return PackagePreview{}, err
	}
	same, err := readSiblings(ctx, tx, file.ID)
	if err != nil {
		return PackagePreview{}, err
	}
	held, err := readHeldRules(ctx, tx, info.Name, rules)
	if err != nil {
		return PackagePreview{}, err
	}
	changes, unchanged := planPackage(rules, held).changes()
	return PackagePreview{
		Package: info, Token: previewToken(info, same, held), Replaces: same.replaces, // Mã tính từ đúng thứ vừa đọc.
		Changes: changes, Unchanged: unchanged, Drops: same.drops,
	}, nil
}

// packageDetails là bằng chứng kiểm toán của một lần áp dụng (06.16 mục 24.3). Luật chỉ đổi nội dung thì tra ở
// rule_version. Mỗi danh sách tối đa 250 phần tử, bằng trần số luật đang chạy.
type packageDetails struct {
	Name      string      `json:"name"`                       // Tên gói.
	Version   string      `json:"version"`                    // Phiên bản vừa áp dụng.
	Replaced  string      `json:"replaced_version,omitempty"` // Phiên bản bị thay; vắng khi áp dụng lần đầu.
	Manifest  string      `json:"manifest_sha256"`            // Mã nội dung, để đối chiếu với tệp của bên phát hành.
	Added     int         `json:"added"`                      // Số luật ở danh sách Thêm.
	Changed   int         `json:"changed"`                    // Số luật ở danh sách Đổi.
	Dropped   int         `json:"dropped"`                    // Số luật ở danh sách Bỏ.
	Unchanged uint32      `json:"unchanged"`                  // Số luật giữ nguyên.
	Started   []uuid.UUID `json:"started"`                    // Luật bắt đầu chạy hoặc chạy lại.
	Paused    []uuid.UUID `json:"paused"`                     // Luật bị hệ thống tạm dừng.
}

// packageEvent dựng dòng kiểm toán của hành động action (ActionPackageApply hoặc ActionPackageRemove) về gói id. id
// bằng uuid.Nil là yêu cầu không mang một ID đọc được.
func (a Author) packageEvent(action string, id uuid.UUID) audit.Event {
	event := a.event(action, id)
	event.ObjectType = "package" // Cùng loại với dòng package.import của Update Service, để tìm một ID thấy cả hai.
	return event
}

// PackageRefused ghi một lần áp dụng hay gỡ bị từ chối bằng giao dịch riêng, như Refused.
//
// Tham số action là hành động bị từ chối, id là gói bị thử, reason là mã cố định, ví dụ "preview_stale". Trả
// audit.ErrWrite khi không ghi được.
func (l *Ledger) PackageRefused(ctx context.Context, rec *audit.Recorder, by Author, action string, id uuid.UUID, reason string) error {
	event := by.packageEvent(action, id)
	event.Outcome, event.ReasonCode = "failure", reason
	return rec.Record(ctx, l.db, event)
}

// ApplyPackage áp dụng đúng bản đã xem trước, tất cả hoặc không gì cả (06.16 mục 22).
//
// Phần nặng (thêm luật mới và nội dung mới) ghi trước khi khoá dòng luật nào, vì từ lúc khoá tới lúc commit gần như mọi
// luật khác ngừng ghi kết quả quét.
//
// Tham số:
//   - rec:     nơi ghi kiểm toán, trong cùng giao dịch.
//   - by:      người áp dụng.
//   - byName:  tên người đó, để hiện trên trang.
//   - token:   mã của bản xem trước người đó vừa đọc.
//   - file:    gói vừa đọc bằng PackageFile.
//   - rules:   các luật trong tệp, đã kiểm.
//   - horizon: như SetMode. Chỉ được gọi khi có luật bắt đầu hay chạy lại.
//
// Trả gói sau khi áp dụng, và true khi vừa phát hiện đồng hồ kho đã lùi. Lỗi là ErrPackageNotFound, ErrPackageChanged,
// ErrPackageKeyRemoved, ErrPackageNotNewer, ErrPreviewStale, ErrHorizonUnknown, audit.ErrWrite hay lỗi PostgreSQL. Lỗi nào
// thì cũng không có gì được lưu.
func (l *Ledger) ApplyPackage(ctx context.Context, rec *audit.Recorder, by Author, byName, token string, file PackageFile, rules []PackageRule,
	horizon func(context.Context) (eventread.Horizon, error)) (PackageInfo, bool, error) {
	var (
		out     PackageInfo
		rewound bool
	)
	err := l.inTx(ctx, func(tx *sql.Tx) error {
		// Bước 2. Từ đây không ai đổi chế độ, sửa luật hay nhận gói được.
		if err := lockCaps(ctx, tx); err != nil {
			return err
		}
		if _, err := lockTrust(ctx, tx); err != nil {
			return err
		}
		// Bước 3.
		info, err := pendingPackage(ctx, tx, file)
		switch {
		case err != nil:
			return err
		case info.Blocked == BlockKeyRemoved:
			return ErrPackageKeyRemoved
		case info.Blocked == BlockNotNewer:
			return ErrPackageNotNewer
		}
		// Bước 4.
		same, err := readSiblings(ctx, tx, file.ID)
		if err != nil {
			return err
		}
		held, err := readHeldRules(ctx, tx, info.Name, rules)
		if err != nil {
			return err
		}
		if previewToken(info, same, held) != token {
			return ErrPreviewStale
		}
		plan := planPackage(rules, held)
		versions, err := plan.insertContents(ctx, tx, by, info.Version)
		if err != nil {
			return err
		}
		// Bước 5 tới 7.
		if rewound, err = l.applyPlan(ctx, tx, plan, versions, info, horizon); err != nil {
			return err
		}
		// Bước 8.
		if err := replacePackage(ctx, tx, file.ID, byName); err != nil {
			return err
		}
		// Bước 9.
		found, err := readPackages(ctx, tx, uuid.NullUUID{UUID: file.ID, Valid: true})
		if err != nil {
			return err
		}
		out = found[0] // Dòng vừa sửa trong chính giao dịch này nên luôn có.
		return recordSuccess(ctx, tx, rec, by.packageEvent(ActionPackageApply, file.ID), plan.details(info, same.replaces))
	})
	if err != nil {
		return PackageInfo{}, false, err // Giao dịch đã huỷ, nên mốc cũng không lùi.
	}
	return out, rewound, nil
}

// details dựng bằng chứng kiểm toán của việc áp dụng kế hoạch p cho gói info, thay phiên bản replaced.
func (p packagePlan) details(info PackageInfo, replaced string) packageDetails {
	// Started, Paused bắt đầu bằng mảng rỗng, để kiểm toán ghi [] thay vì null.
	out := packageDetails{Name: info.Name, Version: info.Version, Replaced: replaced, Manifest: info.Manifest, Started: []uuid.UUID{}, Paused: []uuid.UUID{}}
	for _, list := range [][]plannedRule{p.rules, p.dropped} {
		for _, r := range list {
			switch r.kind {
			case ChangeAdded:
				out.Added++
			case ChangeChanged:
				out.Changed++
			case ChangeDropped:
				out.Dropped++
			default:
				out.Unchanged++
			}
			switch r.action {
			case startAction, resumeAction:
				out.Started = append(out.Started, r.rule.ID)
			case pauseAction:
				out.Paused = append(out.Paused, r.rule.ID)
			case keepMode:
			}
		}
	}
	return out
}

// insertContents thêm các dòng chưa ai đọc tới: luật mới ở chế độ Nháp, và phiên bản của mọi nội dung mới. Không khoá
// dòng luật nào mà lượt quét cần.
//
// Trả phiên bản mới của các luật đã có từ trước; luật mới thì đã trỏ sẵn tới phiên bản 1.
func (p packagePlan) insertContents(ctx context.Context, tx *sql.Tx, by Author, packageVersion string) ([]addedVersion, error) {
	var added, contents []versionedRule
	existed := map[uuid.UUID]bool{}
	for _, r := range p.rules {
		v := versionedRule{ID: r.rule.ID, Name: r.rule.Name, RuleContent: r.rule.Content}
		if !r.exists {
			added = append(added, v)
		}
		if !r.exists || r.newContent {
			contents = append(contents, v)
		}
		existed[r.rule.ID] = r.exists
	}
	if len(added) > 0 {
		data, err := json.Marshal(added)
		if err != nil {
			return nil, fmt.Errorf("đóng gói luật mới: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO rule (rule_id, source, name, mode, version)
			SELECT n.rule_id, 'vendor', n.name, 'draft', 1 FROM jsonb_to_recordset($1::jsonb) AS n(rule_id uuid, name text)`, string(data)); err != nil {
			return nil, fmt.Errorf("thêm luật của gói: %w", err)
		}
	}
	versions, err := insertVersions(ctx, tx, by, packageVersion, contents)
	if err != nil {
		return nil, err
	}
	var out []addedVersion
	for _, v := range versions {
		if existed[v.ID] {
			out = append(out, v)
		}
	}
	return out, nil
}

// applyPlan khoá mọi luật bị đụng tới rồi ghi việc của từng luật (06.16 mục 22 bước 5 tới 7).
//
// Tham số:
//   - versions: phiên bản mới của các luật đã có, do insertContents trả.
//   - info:     gói đang áp dụng.
//   - horizon:  đọc mốc an toàn, chỉ gọi khi có luật bắt đầu hay chạy lại.
//
// Trả true khi vừa đưa mốc của các luật về trước vì đồng hồ kho lùi, ErrHorizonUnknown hoặc lỗi PostgreSQL.
func (l *Ledger) applyPlan(ctx context.Context, tx *sql.Tx, plan packagePlan, versions []addedVersion, info PackageInfo,
	horizon func(context.Context) (eventread.Horizon, error)) (bool, error) {
	var (
		ids, dropped []string                                 // Mọi luật bị đụng tới; riêng các luật bị bỏ.
		pauses       = map[string][]string{}                  // Luật hệ thống đang tạm dừng sau lần này, theo lý do.
		keys         = make([]packageKey, 0, len(plan.rules)) // Mã luật của mọi luật trong tệp.
		starts       bool                                     // Có luật bắt đầu hay chạy lại.
	)
	all := append(append([]plannedRule{}, plan.rules...), plan.dropped...)
	for i, r := range all {
		id := r.rule.ID.String()
		ids = append(ids, id)
		if i < len(plan.rules) {
			keys = append(keys, packageKey{ID: r.rule.ID, Key: r.rule.Key})
		} else {
			dropped = append(dropped, id)
		}
		if r.pause != "" {
			pauses[r.pause] = append(pauses[r.pause], id)
		}
		starts = starts || r.action == startAction || r.action == resumeAction
	}

	// Bước 5. Khoá cả luật chỉ ghi lại package_version: khoá thêm một dòng rule sau khi đã giữ scan_task thì khoá chéo với
	// lần ghi kết quả quét.
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM rule WHERE rule_id = ANY($1::uuid[]) ORDER BY rule_id FOR NO KEY UPDATE`, ids); err != nil {
		return false, fmt.Errorf("khoá các luật của gói: %w", err)
	}
	// Bước 6. Đứng trước bước 7 vì safeMark có thể lùi mốc của mọi luật, tức khoá mọi dòng live.
	var (
		safe    time.Time // Một mốc cho mọi luật, nên chúng vào cùng một lô quét.
		rewound bool
		err     error
	)
	if starts {
		if safe, rewound, err = safeMark(ctx, tx, horizon); err != nil {
			return false, err
		}
		if err := l.reportClockBack(ctx, tx, rewound); err != nil {
			return false, err
		}
	}
	// Bước 7. Một câu theo task_id: khoá dần từng luật thì khoá chéo với rewind và lượt đổi phạm vi chặn. Việc đã đóng thì
	// không khoá, vì lượt dọn xoá chúng không theo thứ tự nào.
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM scan_task WHERE rule_id = ANY($1::uuid[])
		AND (kind = 'live' OR kind = 'gap' AND state IN ('active', 'waiting')) ORDER BY task_id FOR UPDATE`, ids); err != nil {
		return false, fmt.Errorf("khoá việc quét của các luật: %w", err)
	}
	if err := useVersions(ctx, tx, versions); err != nil {
		return false, err
	}
	for _, r := range all { // Tối đa 250 luật đổi chế độ, bằng trần số luật đang chạy.
		switch r.action {
		case startAction:
			err = startRule(ctx, tx, r.rule.ID, r.after, safe)
		case resumeAction:
			rest := "waiting" // Dòng 6: người trực quyết có quét bù đoạn đã nghỉ không.
			if r.skipRest {
				rest = "skipped" // Dòng 7: luật đã nằm ngoài gói, theo ý Administrator.
			}
			err = resumeRule(ctx, tx, r.rule.ID, r.after, rest, safe)
		case pauseAction:
			err = pauseRule(ctx, tx, r.rule.ID)
		case keepMode:
		}
		if err != nil {
			return false, err
		}
	}
	return rewound, linkRules(ctx, tx, info, keys, dropped, pauses)
}

// packageKey nối một luật với mã của nó trong gói. Tên JSON là tên cột trong linkRules.
type packageKey struct {
	ID  uuid.UUID `json:"rule_id"`
	Key string    `json:"key"`
}

// linkRules ghi luật nào thuộc gói nào, và lý do hệ thống tạm dừng. Gọi sau mọi thay đổi khác của các luật, vì
// package_pause_seq phải bằng change_seq cuối cùng.
//
// Tham số:
//   - keys:    mọi luật trong tệp.
//   - dropped: các luật không còn trong tệp.
//   - pauses:  luật hệ thống đang tạm dừng, theo lý do.
//
// deleted_at về NULL để luật Nháp mà người vận hành giấu khi lùi bản tự hiện lại (06.16 mục 27).
func linkRules(ctx context.Context, tx *sql.Tx, info PackageInfo, keys []packageKey, dropped []string, pauses map[string][]string) error {
	data, err := json.Marshal(keys)
	if err != nil {
		return fmt.Errorf("đóng gói mã luật: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE rule r SET package_name = $1, package_version = $2, package_key = n.key, package_present = true, deleted_at = NULL
		FROM jsonb_to_recordset($3::jsonb) AS n(rule_id uuid, key text) WHERE r.rule_id = n.rule_id`, info.Name, info.Version, string(data)); err != nil {
		return fmt.Errorf("gắn luật vào gói: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE rule SET package_present = false, deleted_at = NULL WHERE rule_id = ANY($1::uuid[])`, dropped); err != nil {
		return fmt.Errorf("đánh dấu luật bị bỏ: %w", err)
	}
	for reason, ids := range pauses {
		if _, err := tx.ExecContext(ctx, `UPDATE rule SET package_pause = $2, package_pause_seq = change_seq WHERE rule_id = ANY($1::uuid[])`, ids, reason); err != nil {
			return fmt.Errorf("ghi lý do tạm dừng: %w", err)
		}
	}
	return nil
}

// replacePackage xoá phiên bản đang dùng cũ và mọi bản nhỏ hơn cùng tên với gói id, rồi chuyển gói id thành đang dùng
// (06.16 mục 22 bước 8). Lần nhập của các bản đã xoá được ghi lại, để lượt báo sau Update Service biết mà xoá tệp.
//
// ON CONFLICT: một mã đã gỡ có thể tới lần nữa khi database của Update Service bị lùi.
func replacePackage(ctx context.Context, tx *sql.Tx, id uuid.UUID, byName string) error {
	if _, err := tx.ExecContext(ctx, `
		WITH old AS (
		  DELETE FROM rule_package o USING rule_package p
		  WHERE p.package_id = $1 AND o.name = p.name AND o.package_id <> p.package_id AND (o.state = 'applied' OR o.version < p.version)
		  RETURNING o.package_id)
		INSERT INTO rule_package_removed (package_id) SELECT package_id FROM old ON CONFLICT DO NOTHING`, id); err != nil {
		return fmt.Errorf("xoá các phiên bản cũ của gói luật: %w", err)
	}
	// Nội dung nay nằm ở rule_version nên bỏ tệp. Câu riêng, sau câu xoá: chỉ mục chỉ cho mỗi tên một bản đang dùng.
	if _, err := tx.ExecContext(ctx, `UPDATE rule_package SET state = 'applied', applied_at = clock_timestamp(), applied_by_name = $2, rules_json = NULL
		WHERE package_id = $1`, id, byName); err != nil {
		return fmt.Errorf("chuyển gói luật sang đang dùng: %w", err)
	}
	return nil
}
