package ledger

// Danh sách luật theo trang cho trang Luật (06.16 mục 24.2): lọc theo gói và theo tên, sắp luật đang lỗi trước rồi
// luật chậm lịch, và đếm cả bộ lọc. Chỉ những luật của trang mới được đọc số khớp và khoảng trống, nên 10.000 luật vẫn
// mở được nhanh.

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// Hạng của một luật trong thứ tự của trang Luật: nhỏ đứng trước.
const (
	RankFailing = 0 // Đang lỗi: lần quét gần nhất lỗi.
	RankBehind  = 1 // Chậm lịch.
	RankOther   = 2 // Chạy đúng lịch, hoặc không quét.
)

// RulePageRequest chọn một trang luật.
type RulePageRequest struct {
	Size         int          // Số luật một trang; 0 là mọi luật, sắp theo tên, như trước khi có phân trang.
	After        *RulePageKey // Khoá của luật cuối trang trước; nil là trang đầu.
	Package      string       // Chỉ luật của gói này; rỗng là không lọc.
	NameContains string       // Đoạn chữ có trong tên luật, không phân biệt hoa thường; rỗng là không lọc.
	// DroppedDrafts liệt kê cả luật Nháp không còn trong gói. Có Package, hay Size bằng 0, thì chúng luôn được liệt kê.
	DroppedDrafts bool
	Now           time.Time     // Giờ kho để xét "chậm lịch". Các trang sau dùng lại giờ của trang đầu.
	Slack         time.Duration // Phần mốc được trễ thêm ngoài một chu kỳ trước khi tính là chậm.
}

// RulePageKey là vị trí của một luật trong thứ tự của trang: hạng, tên rồi ID.
type RulePageKey struct {
	Rank int       // RankFailing, RankBehind hoặc RankOther.
	Name string    // Tên luật.
	ID   uuid.UUID // Phân xử hai luật cùng tên.
}

// RulePage là một trang luật cùng số đếm của cả bộ lọc.
type RulePage struct {
	Rules         []RuleStatus // Luật của trang, đúng thứ tự.
	Next          *RulePageKey // nil: không còn trang nào.
	Total         uint32       // Số luật của bộ lọc.
	Failing       uint32       // Số luật đang lỗi trong đó.
	Behind        uint32       // Số luật chậm lịch trong đó, không gồm luật đã tính là lỗi.
	PackageNames  []string     // Mọi tên gói đang có luật, sắp theo tên.
	DroppedDrafts uint32       // Số luật Nháp không còn trong gói đang bị ẩn.
}

// droppedDraftSQL nhận ra luật Nháp không còn trong gói, trên bảng rule tên r. Áp dụng gói qua nhiều bản để lại nhiều
// luật như vậy, nên trang không liệt kê chúng khi không được hỏi.
const droppedDraftSQL = `r.mode = 'draft' AND r.package_name IS NOT NULL AND NOT r.package_present`

// nameFilterSQL giữ luật có tên chứa tham số %[1]s, không phân biệt hoa thường; tham số rỗng là giữ mọi luật. strpos
// chứ không LIKE, để dấu % và _ người dùng gõ là chữ thường.
const nameFilterSQL = `(%[1]s::text = '' OR strpos(lower(r.name), lower(%[1]s)) > 0)`

// listedSQL chọn các luật của bộ lọc và xếp hạng từng luật. $1: giờ kho. $2: số giây được trễ thêm. $3: tên gói, rỗng
// là không lọc. $4: đoạn chữ trong tên. $5: liệt kê cả luật Nháp không còn trong gói.
//
// Hạng tính giống ruleState của Web Console và cờ behind của cổng gRPC: luật tạm dừng và luật không quét không bao giờ
// là lỗi hay chậm.
var listedSQL = `
WITH listed AS (
  SELECT r.rule_id, r.name,
    CASE
      WHEN r.mode = 'paused' OR t.rule_id IS NULL THEN 2
      WHEN t.failures > 0 OR coalesce(t.last_error, '') <> '' THEN 0
      WHEN t.state = 'active' AND t.scan_from < $1::timestamptz - make_interval(secs => v.every_seconds + $2::double precision) THEN 1
      ELSE 2
    END AS rank
  FROM rule r
  JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version
  LEFT JOIN scan_task t ON t.rule_id = r.rule_id AND t.kind = 'live' AND r.mode <> 'draft'
  WHERE r.deleted_at IS NULL
    AND ($3::text = '' OR r.package_name = $3)
    AND ` + fmt.Sprintf(nameFilterSQL, "$4") + `
    AND ($5::boolean OR NOT (` + droppedDraftSQL + `))
)`

// RulePage trả một trang luật chưa xoá. viewer là phạm vi nhóm người xem: số khớp chỉ tính các nhóm đó. Mọi câu đọc
// cùng một thời điểm của database. Trả lỗi khi PostgreSQL không trả lời; khi đó không phần nào dùng được.
func (l *Ledger) RulePage(ctx context.Context, req RulePageRequest, viewer eventread.Scope) (RulePage, error) {
	// RepeatableRead: số đếm, trang và nội dung luật thuộc cùng một thời điểm. ReadOnly: chặn nhầm lẫn ghi ở đây.
	tx, err := l.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return RulePage{}, fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Giao dịch chỉ đọc nên không có gì để commit.

	withDropped := req.DroppedDrafts || req.Package != "" || req.Size == 0
	// Năm tham số đầu của listedSQL, đúng thứ tự ở chú thích của nó.
	filter := []any{req.Now, req.Slack.Seconds(), req.Package, req.NameContains, withDropped}
	var out RulePage
	if err := tx.QueryRowContext(ctx, listedSQL+`
		SELECT count(*), count(*) FILTER (WHERE rank = 0), count(*) FILTER (WHERE rank = 1) FROM listed`, filter...).
		Scan(&out.Total, &out.Failing, &out.Behind); err != nil {
		return RulePage{}, fmt.Errorf("đếm luật: %w", err)
	}

	var (
		after RulePageKey
		limit any // NULL: không giới hạn.
	)
	if req.After != nil {
		after = *req.After
	}
	if req.Size > 0 {
		limit = req.Size + 1 // Một dòng thừa cho biết còn trang sau.
	}
	var keys []RulePageKey
	if err := each(ctx, tx, func(rows *sql.Rows) error {
		var k RulePageKey
		if err := rows.Scan(&k.ID, &k.Name, &k.Rank); err != nil {
			return err
		}
		keys = append(keys, k)
		return nil
	}, listedSQL+`
		SELECT rule_id, name, rank FROM listed
		WHERE NOT $6::boolean OR (rank, name, rule_id) > ($7::integer, $8::text, $9::uuid)
		ORDER BY CASE WHEN $10::boolean THEN rank ELSE 0 END, name, rule_id
		LIMIT $11`, append(slices.Clone(filter), req.After != nil, after.Rank, after.Name, after.ID, req.Size > 0, limit)...); err != nil {
		return RulePage{}, fmt.Errorf("đọc trang luật: %w", err)
	}
	if req.Size > 0 && len(keys) > req.Size {
		keys = keys[:req.Size]
		out.Next = &keys[len(keys)-1] // Trang sau bắt đầu sau luật cuối của trang này.
	}

	if len(keys) > 0 { // Không có luật thì không hỏi: mảng nil ở rules nghĩa là mọi luật.
		ids := make([]uuid.UUID, len(keys))
		at := make(map[uuid.UUID]int, len(keys)) // Vị trí của từng luật trong trang, vì rules trả theo tên.
		for i, k := range keys {
			ids[i], at[k.ID] = k.ID, i
		}
		found, err := l.rules(ctx, tx, ids, viewer)
		if err != nil {
			return RulePage{}, err
		}
		slices.SortFunc(found, func(a, b RuleStatus) int { return at[a.ID] - at[b.ID] })
		out.Rules = found
	}

	if err := each(ctx, tx, func(rows *sql.Rows) error {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		out.PackageNames = append(out.PackageNames, name)
		return nil
	}, `SELECT DISTINCT package_name FROM rule WHERE package_name IS NOT NULL AND deleted_at IS NULL ORDER BY package_name`); err != nil {
		return RulePage{}, fmt.Errorf("đọc tên các gói có luật: %w", err)
	}
	if !withDropped {
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM rule r WHERE r.deleted_at IS NULL AND `+droppedDraftSQL+
			` AND `+fmt.Sprintf(nameFilterSQL, "$1"), req.NameContains).Scan(&out.DroppedDrafts); err != nil {
			return RulePage{}, fmt.Errorf("đếm luật Nháp không còn trong gói: %w", err)
		}
	}
	return out, nil
}
