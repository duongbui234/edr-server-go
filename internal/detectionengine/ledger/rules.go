package ledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// ErrRuleNotFound báo không có luật với ID đã hỏi, hoặc luật đã xoá.
var ErrRuleNotFound = errors.New("không có luật")

// RuleStatus là một luật cùng tình trạng chạy, cho trang Luật (LLD 06.16 mục
// 10). Khác Rule, là phần của luật mà một lượt quét cần.
type RuleStatus struct {
	ID           uuid.UUID        // ID ổn định qua mọi phiên bản.
	Source       string           // system, vendor hoặc soc.
	Name         string           // Tên hiện ở danh sách và trong cảnh báo.
	Mode         string           // draft, trial, alert hoặc paused.
	ResumeMode   string           // Chế độ trước khi tạm dừng: trial hoặc alert. Rỗng khi luật không tạm dừng.
	Version      uint32           // Phiên bản đang chạy.
	ChangeSeq    int64            // Tăng mỗi lần đổi chế độ hoặc phiên bản.
	Content      RuleContent      // Nội dung của phiên bản đang chạy.
	Scan         *ScanState       // nil: luật Nháp, hoặc luật không quét kho nên không có việc quét.
	MatchesToday uint64           // Số lần khớp trong ngày phát hiện, theo chế độ hiện tại, không gồm quét bù.
	Package      *RulePackageLink // nil: luật không thuộc gói nào.
}

// RulePackageLink là gói mà một luật thuộc về (06.16 mục 24.2). Luật giữ liên hệ này cả sau khi gói bị gỡ.
type RulePackageLink struct {
	Name       string // Tên gói.
	Key        string // Mã luật trong gói.
	Version    string // Số của bản gói cuối cùng chứa luật.
	Present    bool   // Bản đang dùng còn chứa luật.
	KeyRemoved bool   // Gói đang dùng nhưng không khoá nào của nó còn được tin. Luật vẫn chạy.
	// Hệ thống tạm dừng luật và chưa ai đổi từ đó: vì hết chỗ khi Present, vì luật rời gói khi không.
	PausedByPackage bool
}

// RuleContent là nội dung không đổi của một phiên bản luật (bảng rule_version).
type RuleContent struct {
	Query           string   // Truy vấn pipe. Rỗng với luật không quét kho.
	Description     string   // Giải thích cho người xử lý cảnh báo.
	EverySeconds    uint32   // Chu kỳ chạy; 1 là tức thời.
	WindowSeconds   uint32   // Cửa sổ đếm; 0 là luật lọc.
	AlertPerEvent   bool     // Mỗi sự kiện một cảnh báo thay vì gộp theo thực thể.
	EntityFields    []string // Trường tạo nên thực thể; rỗng là bản cài gửi sự kiện.
	GroupSeconds    uint32   // Độ dài cửa sổ gộp.
	CooldownSeconds uint32   // Khoảng cách tối thiểu giữa hai bản tin của một cảnh báo.
	SeverityID      uint32   // 2 tới 5 theo OCSF; 0 là lấy từ sự kiện.
	RiskScore       uint32   // 0 tới 100.
	Attack          []string // Mã MITRE ATT&CK.
}

// ScanState là mốc quét của một luật đang chạy hoặc tạm dừng (việc live của
// bảng scan_task) và số khoảng trống của nó.
type ScanState struct {
	Active    bool      // false: việc đang dừng vì luật tạm dừng.
	ScannedTo time.Time // Đã xét hết sự kiện ghi kho trước giờ này (đồng hồ ClickHouse).
	LastOKAt  time.Time // Lần chạy xong gần nhất (đồng hồ PostgreSQL). Zero: chưa lần nào.
	Failures  uint32    // Số lần lỗi liên tiếp.
	LastError string    // Mã lỗi của lần lỗi gần nhất, rỗng khi lần đọc gần nhất thành công.
	OpenGaps  uint32    // Số khoảng trống chưa quét xong.
	// Số giây ghi kho chưa được xét: tổng các khoảng trống chưa xong, phần chồng nhau
	// tính một lần. Không gồm đoạn người dùng xin quét lại, vì đoạn đó đã xét một lần.
	UnscannedSeconds uint64
}

// RuleVersion là một phiên bản trong lịch sử của luật.
type RuleVersion struct {
	Version   uint32      // Tăng từ 1.
	Content   RuleContent // Không đổi sau khi tạo.
	CreatedBy string      // user_id, hoặc system.
	CreatedAt time.Time   // Giờ tạo.
	// PackageVersion là bản gói đã mang nội dung này tới; rỗng với phiên bản không đến từ gói.
	PackageVersion string
}

// contentColumns là các cột nội dung của một phiên bản (bảng rule_version tên v),
// theo đúng thứ tự mà contentTargets quét.
const contentColumns = `v.query, v.description, v.every_seconds, v.window_seconds, v.group_by = 'event', to_json(v.entity_fields),
  v.group_seconds, v.cooldown_seconds, coalesce(v.severity_id, 0), v.risk_score, to_json(v.attack)`

// contentTargets trả chỗ quét của contentColumns vào c. Hai mảng đến dưới dạng
// JSON vì database/sql không quét được mảng PostgreSQL; bên gọi giải chúng
// bằng decodeArrays sau khi Scan.
func contentTargets(c *RuleContent, fields, attack *[]byte) []any {
	return []any{&c.Query, &c.Description, &c.EverySeconds, &c.WindowSeconds, &c.AlertPerEvent, fields,
		&c.GroupSeconds, &c.CooldownSeconds, &c.SeverityID, &c.RiskScore, attack}
}

// decodeArrays giải hai mảng JSON của contentColumns vào c.
func decodeArrays(c *RuleContent, fields, attack []byte) error {
	if err := json.Unmarshal(fields, &c.EntityFields); err != nil {
		return fmt.Errorf("đọc trường thực thể: %w", err)
	}
	if err := json.Unmarshal(attack, &c.Attack); err != nil {
		return fmt.Errorf("đọc mã ATT&CK: %w", err)
	}
	return nil
}

// rulesSQL đọc luật chưa xoá cùng việc quét, số khớp hôm nay và gói chứa nó. $1: ID
// các luật cần đọc, NULL là mọi luật. $2: các trạng thái của khoảng trống chưa xong.
// $3: giờ bắt đầu ngày phát hiện, vì dayStartSQL đọc đúng tham số thứ ba.
//
// Số khớp lấy theo chế độ hiện tại, luật tạm dừng theo chế độ trước khi dừng.
// Luật Nháp không có việc quét: điều kiện ở JOIN bỏ nó, để trang không hiện tình
// trạng chạy cho luật không chạy.
const rulesSQL = `
SELECT r.rule_id, r.source, r.name, r.mode, coalesce(r.resume_mode, ''), r.version, r.change_seq, ` + contentColumns + `,
  coalesce(t.state, ''), t.scan_from, t.last_ok_at, coalesce(t.failures, 0), coalesce(t.last_error, ''),
  (SELECT count(*) FROM scan_task g WHERE g.rule_id = r.rule_id AND g.kind = 'gap' AND g.state = ANY($2::text[])),
  -- range_agg gộp các đoạn chồng nhau thành một, nên một phút thiếu vì hai lý do vẫn là một phút.
  (SELECT coalesce(floor(sum(extract(epoch FROM upper(part) - lower(part)))), 0)::bigint FROM unnest((
     SELECT range_agg(tstzrange(g.scan_from, g.scan_to)) FROM scan_task g
     WHERE g.rule_id = r.rule_id AND g.kind = 'gap' AND g.state = ANY($2::text[]) AND g.reason NOT IN ('manual', 'ioc'))) AS part),
  -- Người xem được mọi nhóm ($4) lấy số tổng; người khác chỉ cộng các nhóm được cấp ($5), để không đọc
  -- được số của nhóm khác bằng cách thử luật hẹp rồi xem số đếm (06.16 mục 11).
  CASE WHEN $4::boolean THEN coalesce(d.matches, 0)
    ELSE coalesce((SELECT sum(g.matches) FROM rule_day_group g WHERE g.rule_id = r.rule_id AND g.scope = coalesce(r.resume_mode, r.mode)
      AND g.day = ` + dayStartSQL + ` AND g.group_id = ANY($5::uuid[])), 0)::bigint END,
  r.package_name, coalesce(r.package_key, ''), coalesce(r.package_version, ''), r.package_present,
  -- Hệ thống tạm dừng và chưa ai đổi luật từ đó (cùng điều kiện với heldRulesSQL).
  coalesce(r.mode = 'paused' AND r.package_pause_seq = r.change_seq, false),
  -- Chỉ nói "khoá đã gỡ" khi bản đang dùng còn chứa luật; luật đã rời gói thì không còn dựa vào khoá nào.
  coalesce(r.package_present AND NOT used.key_ids && trust.key_ids, false)
FROM rule r
JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version
LEFT JOIN scan_task t ON t.rule_id = r.rule_id AND t.kind = 'live' AND r.mode <> 'draft'
LEFT JOIN rule_day d ON d.rule_id = r.rule_id AND d.scope = coalesce(r.resume_mode, r.mode) AND d.day = ` + dayStartSQL + `
LEFT JOIN rule_package used ON used.name = r.package_name AND used.state = 'applied'
CROSS JOIN rule_package_trust trust
WHERE r.deleted_at IS NULL AND ($1::uuid[] IS NULL OR r.rule_id = ANY($1::uuid[]))
ORDER BY r.name, r.rule_id`

// RuleHistory trả luật id và mọi phiên bản của nó, mới nhất trước. Trả
// ErrRuleNotFound khi không có hoặc đã xoá.
func (l *Ledger) RuleHistory(ctx context.Context, id uuid.UUID, viewer eventread.Scope) (RuleStatus, []RuleVersion, error) {
	found, err := l.rules(ctx, l.db, []uuid.UUID{id}, viewer) // Chỉ đọc đúng luật này.
	if err != nil {
		return RuleStatus{}, nil, err
	}
	if len(found) == 0 {
		return RuleStatus{}, nil, ErrRuleNotFound
	}
	var versions []RuleVersion
	if err := each(ctx, l.db, func(rows *sql.Rows) error {
		var (
			v              RuleVersion
			fields, attack []byte
		)
		targets := append([]any{&v.Version, &v.CreatedBy, &v.CreatedAt, &v.PackageVersion}, contentTargets(&v.Content, &fields, &attack)...)
		if err := rows.Scan(targets...); err != nil {
			return err
		}
		if err := decodeArrays(&v.Content, fields, attack); err != nil {
			return err
		}
		versions = append(versions, v)
		return nil
	}, `SELECT v.version, v.created_by, v.created_at, coalesce(v.package_version, ''), `+contentColumns+
		` FROM rule_version v WHERE v.rule_id = $1 ORDER BY v.version DESC`, id); err != nil {
		return RuleStatus{}, nil, fmt.Errorf("đọc các phiên bản của luật: %w", err)
	}
	return found[0], versions, nil
}

// rules chạy rulesSQL cho các luật only (nil là mọi luật), trên pool hoặc trong một
// giao dịch (q). viewer giới hạn số khớp. Kết quả sắp theo tên.
func (l *Ledger) rules(ctx context.Context, q querier, only []uuid.UUID, viewer eventread.Scope) ([]RuleStatus, error) {
	// Truyền nil trần khi đọc mọi luật, để tham số chắc chắn là NULL chứ không phải mảng rỗng.
	var ids any
	if only != nil {
		list := make([]string, len(only))
		for i, id := range only {
			list[i] = id.String()
		}
		ids = list
	}
	var out []RuleStatus
	if err := each(ctx, q, func(rows *sql.Rows) error {
		var (
			r              RuleStatus
			scan           ScanState
			state          string // Rỗng: luật không có việc quét.
			from, lastOK   sql.NullTime
			fields, attack []byte
			pkg            RulePackageLink
			pkgName        sql.NullString // NULL: luật không thuộc gói.
		)
		targets := append([]any{&r.ID, &r.Source, &r.Name, &r.Mode, &r.ResumeMode, &r.Version, &r.ChangeSeq}, contentTargets(&r.Content, &fields, &attack)...)
		targets = append(targets, &state, &from, &lastOK, &scan.Failures, &scan.LastError, &scan.OpenGaps, &scan.UnscannedSeconds, &r.MatchesToday,
			&pkgName, &pkg.Key, &pkg.Version, &pkg.Present, &pkg.PausedByPackage, &pkg.KeyRemoved)
		if err := rows.Scan(targets...); err != nil {
			return err
		}
		if pkgName.Valid {
			pkg.Name = pkgName.String
			r.Package = &pkg
		}
		if err := decodeArrays(&r.Content, fields, attack); err != nil {
			return err
		}
		if state != "" {
			scan.Active, scan.ScannedTo, scan.LastOKAt = state == "active", from.Time, lastOK.Time
			r.Scan = &scan
		}
		out = append(out, r)
		return nil
	}, rulesSQL, ids, []string{"active", "waiting"}, l.opts.GroupStart.Seconds(), viewer.All, groupIDs(viewer)); err != nil {
		return nil, fmt.Errorf("đọc luật: %w", err)
	}
	return out, nil
}
