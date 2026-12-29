package ledger

// Danh sách IoC (LLD 06.17 mục 3, 5.1): luật hệ thống "Đối chiếu IoC", nhập danh sách
// từ tệp đã đọc, và đọc cho trang IoC.
//
// Mọi thao tác đổi danh sách là một giao dịch mở đầu bằng khoá FOR NO KEY UPDATE trên
// dòng luật "Đối chiếu IoC" và kết thúc bằng tăng rule.change_seq cùng ghi kiểm toán. Nhờ
// vậy các thao tác xếp hàng, lượt quét đang chạy bằng danh sách cũ bị bỏ kết quả rồi đọc
// lại (06.16 mục 6.2), và lỗi ở đâu thì danh sách cũ còn nguyên.

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// IocRuleID là ID cố định của luật "Đối chiếu IoC", để lệnh seed chạy lại không tạo luật
// thứ hai và mọi thao tác danh sách khoá đúng một dòng.
var IocRuleID = uuid.MustParse("b3f1c8a2-6d4e-4f59-8a17-2c9e5d0b6f84")

// Nội dung của luật "Đối chiếu IoC". Người dùng không sửa được vì nguồn là system.
const (
	iocRuleName        = "Đối chiếu IoC"
	iocRuleDescription = "Luật đi kèm server. So mã băm và IP trong sự kiện với các danh sách IoC ở trang IoC, " +
		"mỗi IoC trên mỗi Máy mỗi ngày một cảnh báo. Mở IoC để xem danh sách nào có nó và thu hồi hoặc loại trừ nếu báo nhầm."
	iocGroup    = 24 * time.Hour  // Q36: một cảnh báo mỗi IoC, mỗi Máy, mỗi ngày.
	iocCooldown = 5 * time.Minute // Khớp dồn dập thì nhiều nhất 5 phút một bản tin.
	iocRisk     = 70              // Điểm rủi ro: giá trị đã biết là xấu, đứng cùng luật mẫu nặng.
)

// Hành động kiểm toán của các thao tác danh sách IoC (06.17 mục 7).
const (
	ActionIocImport     = "ioc.import"      // Nhập hoặc thay trọn một danh sách.
	ActionIocRevoke     = "ioc.revoke"      // Thu hồi một giá trị.
	ActionIocExclude    = "ioc.exclude"     // Loại trừ vĩnh viễn một giá trị.
	ActionIocUnexclude  = "ioc.unexclude"   // Bỏ loại trừ.
	ActionIocDeleteList = "ioc.delete_list" // Xoá cả một danh sách.
)

var (
	// ErrIocNotReady báo chưa có luật "Đối chiếu IoC": lệnh seed chưa chạy.
	ErrIocNotReady = errors.New("chưa có luật Đối chiếu IoC")
	// ErrIocListChanged báo revision người nhập đang thấy đã cũ: người khác vừa nhập danh
	// sách này, hoặc tên "mới" đã có người dùng.
	ErrIocListChanged = errors.New("danh sách IoC đã đổi")
	// ErrIocNotFound báo không còn gì để làm với giá trị: trong phạm vi thu hồi không còn dòng
	// nào của nó chưa thu hồi, hoặc nó không nằm trong danh sách loại trừ.
	ErrIocNotFound = errors.New("không có IoC này")
	// ErrIocListNotFound báo không có danh sách mang ID đó.
	ErrIocListNotFound = errors.New("không có danh sách IoC này")
	// ErrIocExcluded báo giá trị đã được loại trừ.
	ErrIocExcluded = errors.New("giá trị IoC đã được loại trừ")
	// ErrIocExclusionLimit báo danh sách loại trừ đã đủ contract.MaxIocExclusions giá trị.
	ErrIocExclusionLimit = errors.New("đã đủ số giá trị loại trừ")
)

// IocLimitError báo lần nhập sẽ làm số IoC đang hiệu lực vượt trần.
type IocLimitError struct {
	Active int // Số đang hiệu lực trước khi nhập.
	Adding int // Số sẽ tăng thêm nếu nhập.
}

// Error nêu cả hai số, để log đọc được mà không cần mở phản hồi.
func (e *IocLimitError) Error() string {
	return fmt.Sprintf("quá trần %d IoC đang hiệu lực: đang có %d, thêm %d", contract.MaxActiveIocs, e.Active, e.Adding)
}

// IocRow là một giá trị đã kiểm và chuẩn hoá, đúng khuôn của bảng ioc_entry.
type IocRow struct {
	Value       string    // Hex thường hoặc IP dạng chuẩn.
	Kind        string    // sha256, sha1, md5 hoặc ip.
	Severity    int       // Mức OCSF 2 tới 5.
	ExpiresAt   time.Time // Sự kiện vào kho sau giờ này không được đối chiếu.
	Description string    // Hiện trong cảnh báo.
}

// IocImport là một lần nhập: nội dung đầy đủ mới của một danh sách.
type IocImport struct {
	List     string   // Tên danh sách, không phân biệt hoa thường.
	File     string   // Tên tệp, để người sau biết đang dùng tệp nào.
	SHA256   [32]byte // Băm nguyên tệp.
	Rows     []IocRow // Ít nhất một dòng, value không trùng.
	Revision int      // Số của danh sách mà người nhập đang thấy; 0 là danh sách mới.
	DryRun   bool     // true: chỉ so, không ghi gì.
	ByName   string   // Tên đăng nhập người nhập.
	// Format là định dạng của tệp, csv hoặc stix, ghi vào kiểm toán.
	Format string
	// Skipped là số chỉ dấu hay giá trị của tệp STIX bị bỏ theo từng mã lý do, ghi vào kiểm
	// toán để sau này biết tệp nói gì mà hệ thống không nhận. nil khi không bỏ gì.
	Skipped map[string]int
}

// IocImported là kết quả một lần nhập, hoặc điều sẽ xảy ra nếu nhập (DryRun).
type IocImported struct {
	Added    int       // Giá trị mới so với bản đang có của danh sách.
	Kept     int       // Giá trị có ở cả hai bản.
	Removed  int       // Giá trị của bản đang có mà tệp không còn.
	Revived  int       // Giá trị đã thu hồi sẽ có hiệu lực lại.
	Excluded int       // Giá trị của tệp đang nằm trong danh sách loại trừ.
	Active   int       // Số giá trị đang hiệu lực trên mọi danh sách sau khi nhập.
	ListID   uuid.UUID // Danh sách. uuid.Nil khi chạy thử một danh sách chưa có.
	ScanID   uuid.UUID // Việc đối chiếu lùi; uuid.Nil khi không có giá trị mới có hiệu lực.
}

// iocImportDetails là bằng chứng kiểm toán của một lần nhập. Nội dung tệp không chép vào
// đây; SHA-256 đủ để đối chiếu với tệp gốc.
type iocImportDetails struct {
	List    string `json:"list"`
	File    string `json:"file"`
	SHA256  string `json:"sha256"`
	Added   int    `json:"added"`
	Kept    int    `json:"kept"`
	Removed int    `json:"removed"`
	Format  string `json:"format"` // csv hoặc stix.
	// Skipped vắng khi không bỏ gì, gồm mọi lần nhập CSV.
	Skipped map[string]int `json:"skipped,omitempty"`
}

// EnsureIocRule tạo luật "Đối chiếu IoC" ở chế độ Bật cảnh báo nếu chưa có. Lệnh seed
// gọi nó. Luật đã có thì giữ nguyên, kể cả khi đang tạm dừng.
//
// Tham số:
//   - from: mốc đầu của luật mới, là mốc an toàn vừa hỏi kho.
//   - rec:  ghi bằng chứng tạo luật trong cùng giao dịch.
//
// Trả true khi vừa tạo, hoặc lỗi của PostgreSQL hay kiểm toán; lỗi thì không có gì được
// ghi.
func (l *Ledger) EnsureIocRule(ctx context.Context, from time.Time, rec *audit.Recorder) (bool, error) {
	created := false
	err := l.inTx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `INSERT INTO rule (rule_id, source, name, mode, version)
			VALUES ($1, 'system', $2, 'alert', 1) ON CONFLICT (rule_id) DO NOTHING`, IocRuleID, iocRuleName)
		if err != nil {
			return fmt.Errorf("tạo luật: %w", err)
		}
		n, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("đếm luật vừa tạo: %w", err)
		}
		if n == 0 {
			return nil
		}
		// language 'ioc' và query rỗng: vòng quét đối chiếu với danh sách, không dịch câu nào.
		// severity_id NULL: mức lấy theo từng IoC. group_by entity với hai trường dưới: một
		// cảnh báo cho mỗi IoC trên mỗi bản cài.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO rule_version (rule_id, version, language, query, every_seconds, window_seconds, group_by, entity_fields,
			  group_seconds, cooldown_seconds, severity_id, risk_score, description, created_by)
			VALUES ($1, 1, 'ioc', '', 1, 0, 'entity', '{edr.ioc,edr.agent_id}', $2, $3, NULL, $4, $5, 'system')`,
			IocRuleID, int64(iocGroup/time.Second), int64(iocCooldown/time.Second), iocRisk, iocRuleDescription); err != nil {
			return fmt.Errorf("tạo phiên bản luật: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO scan_task (task_id, rule_id, kind, state, scan_from, live_since, version_since)
			VALUES ($1, $2, 'live', 'active', $3, $3, $3)`, uuid.New(), IocRuleID, from); err != nil {
			return fmt.Errorf("đặt mốc của luật: %w", err)
		}
		created = true
		return rec.Write(ctx, tx, audit.Event{
			EventType:  "rule_change",      // Cùng loại với các luật server tự tạo khác.
			ActorType:  "system",           // Không người dùng nào làm.
			ActorID:    "detection-engine", // Dịch vụ tạo luật.
			Action:     "rule.seed",        // Tách khỏi luật do người tạo.
			ObjectType: "rule",             // Đối tượng là một luật.
			ObjectID:   IocRuleID.String(), // Luật nào.
			Outcome:    "success",          // Lỗi thì cả giao dịch huỷ.
			RequestID:  uuid.New(),         // Không có yêu cầu từ ngoài.
		})
	})
	return created && err == nil, err
}

// lockIocRule xếp các thao tác danh sách IoC thành hàng, và làm lượt ghi kết quả (FOR
// SHARE trên rule) phải chờ. Trả ErrIocNotReady khi chưa có luật, hoặc lỗi PostgreSQL.
func lockIocRule(ctx context.Context, tx *sql.Tx) error {
	var one int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM rule WHERE rule_id = $1 AND deleted_at IS NULL FOR NO KEY UPDATE`, IocRuleID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrIocNotReady
	}
	if err != nil {
		return fmt.Errorf("khoá luật Đối chiếu IoC: %w", err)
	}
	return nil
}

// bumpIocRule tăng change_seq của luật IoC: lượt quét đã nạp danh sách cũ không ghi được
// và đọc lại lát bằng danh sách mới. Trả lỗi PostgreSQL.
func bumpIocRule(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `UPDATE rule SET change_seq = change_seq + 1 WHERE rule_id = $1`, IocRuleID); err != nil {
		return fmt.Errorf("đánh dấu danh sách IoC đã đổi: %w", err)
	}
	return nil
}

// compareIocSQL so nội dung mới của danh sách $3 với những gì đang có. $1: value[],
// $2: expires_at[] cùng thứ tự. Một giá trị "đang hiệu lực" khi có ít nhất một dòng chưa
// thu hồi, chưa hết hạn và không bị loại trừ (mục 3.3).
const compareIocSQL = `
WITH incoming AS (
  SELECT value, expires_at FROM unnest($1::text[], $2::timestamptz[]) AS i(value, expires_at)),
listed AS (SELECT value FROM ioc_entry WHERE list_id = $3),                       -- Bản đang có của danh sách này.
entries AS (                                                                    -- Mọi dòng đang hiệu lực, mọi danh sách.
  SELECT e.value, e.list_id FROM ioc_entry AS e
  WHERE e.revoked_at IS NULL AND e.expires_at > now()
    AND NOT EXISTS (SELECT 1 FROM ioc_exclusion AS x WHERE x.value = e.value)),
active_now AS (SELECT DISTINCT value FROM entries),
usable AS (                                                                     -- Dòng mới sẽ có hiệu lực.
  SELECT value FROM incoming AS i WHERE i.expires_at > now()
    AND NOT EXISTS (SELECT 1 FROM ioc_exclusion AS x WHERE x.value = i.value)),
active_next AS (SELECT value FROM entries WHERE list_id <> $3 UNION SELECT value FROM usable),
fresh AS (SELECT value FROM usable EXCEPT SELECT value FROM active_now)          -- Mới có hiệu lực: cần đối chiếu lùi.
SELECT
  (SELECT count(*) FROM incoming AS i WHERE NOT EXISTS (SELECT 1 FROM listed AS l WHERE l.value = i.value)),
  (SELECT count(*) FROM incoming JOIN listed USING (value)),
  (SELECT count(*) FROM listed AS l WHERE NOT EXISTS (SELECT 1 FROM incoming AS i WHERE i.value = l.value)),
  (SELECT count(*) FROM fresh AS f WHERE EXISTS (SELECT 1 FROM ioc_entry AS e WHERE e.value = f.value AND e.revoked_at IS NOT NULL)),
  (SELECT count(*) FROM incoming AS i WHERE EXISTS (SELECT 1 FROM ioc_exclusion AS x WHERE x.value = i.value)),
  (SELECT count(*) FROM active_now),
  (SELECT count(*) FROM active_next),
  (SELECT coalesce(to_json(array_agg(value ORDER BY value)), '[]') FROM fresh)`

// retroTaskSQL giao các giá trị mới có hiệu lực cho một việc đối chiếu lùi 7 ngày (06.17 mục 22, Đ52). Khi đã có việc
// lùi đang chờ, chưa chạy lần nào lỗi và chưa ai nhận, thì nối giá trị vào đó và kéo cận cuối tới mốc hiện tại của luật,
// thay vì tạo thêm việc: ba nguồn kéo hằng giờ cộng nhập tệp nếu mỗi lần một việc thì việc lùi chồng nhau, và khoảng
// trống của mọi luật khác phải chờ sau chúng. Chỉ nối vào việc còn quét từ đủ 7 ngày trước mốc, để giá trị mới được
// tìm đủ 7 ngày. Mốc của luật đứng yên vì lượt ghi kết quả cần khoá FOR SHARE trên rule: danh sách mới có hiệu lực từ
// đúng mốc đó. alert_only theo luật đang Bật, hoặc tạm dừng từ lúc đang Bật.
// $1: luật, $2: task_id của việc mới, $3: value[]. Trả task_id của việc nhận giá trị; không dòng nào khi value[] rỗng.
const retroTaskSQL = `
WITH live AS (
  SELECT t.scan_from AS mark, coalesce(r.resume_mode, r.mode) = 'alert' AS alerting
  FROM scan_task AS t JOIN rule AS r USING (rule_id)
  WHERE t.rule_id = $1 AND t.kind = 'live' AND cardinality($3::text[]) > 0),
waiting AS (
  SELECT g.task_id FROM scan_task AS g, live
  WHERE g.rule_id = $1 AND g.kind = 'gap' AND g.reason = 'ioc' AND g.state = 'active' AND g.failures = 0
    AND g.claim_id IS NULL AND g.only_ranges IS NULL AND g.alert_only = live.alerting
    AND g.scan_from <= live.mark - interval '7 days'
  ORDER BY g.created_at DESC, g.task_id LIMIT 1 FOR UPDATE OF g SKIP LOCKED),
grown AS (
  UPDATE scan_task AS t SET scan_to = greatest(t.scan_to, live.mark) FROM waiting, live WHERE t.task_id = waiting.task_id
  RETURNING t.task_id),
made AS (
  INSERT INTO scan_task (task_id, rule_id, kind, reason, state, scan_from, scan_to, alert_only)
  SELECT $2, $1, 'gap', 'ioc', 'active', live.mark - interval '7 days', live.mark, live.alerting
  FROM live WHERE NOT EXISTS (SELECT 1 FROM waiting)
  RETURNING task_id),
task AS (SELECT task_id FROM grown UNION ALL SELECT task_id FROM made),
added AS (
  INSERT INTO ioc_retro (task_id, value) SELECT task.task_id, v FROM task, unnest($3::text[]) AS v
  ON CONFLICT DO NOTHING)
SELECT task_id FROM task`

// addRetro giao values cho việc đối chiếu lùi trong giao dịch đang giữ khoá luật IoC. Trả ID việc nhận chúng, uuid.Nil
// khi values rỗng, hoặc lỗi PostgreSQL.
func addRetro(ctx context.Context, tx *sql.Tx, values []string) (uuid.UUID, error) {
	if len(values) == 0 {
		return uuid.Nil, nil
	}
	var task uuid.UUID
	err := tx.QueryRowContext(ctx, retroTaskSQL, IocRuleID, uuid.New(), values).Scan(&task)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, nil // Luật IoC chưa có lượt quét trực tiếp: không có mốc nào để lùi từ đó.
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("tạo việc đối chiếu lùi: %w", err)
	}
	return task, nil
}

// ImportIocList thay trọn nội dung một danh sách bằng req.Rows, tạo danh sách nếu chưa có,
// và tạo việc đối chiếu lùi cho các giá trị mới có hiệu lực. req.DryRun thì chỉ so.
//
// Tham số:
//   - ctx: huỷ thì không có gì được ghi.
//   - rec: nơi ghi kiểm toán, trong cùng giao dịch.
//   - by:  người nhập.
//   - req: nội dung đã kiểm; bên gọi đã bỏ dòng trùng.
//
// Trả ErrIocNotReady, ErrIocListChanged, *IocLimitError, audit.ErrWrite hoặc lỗi
// PostgreSQL; lỗi nào thì danh sách giữ nguyên.
func (l *Ledger) ImportIocList(ctx context.Context, rec *audit.Recorder, by Author, req IocImport) (IocImported, error) {
	n := len(req.Rows)
	values, kinds, descriptions := make([]string, n), make([]string, n), make([]string, n)
	severities, expires := make([]int16, n), make([]time.Time, n)
	for i, r := range req.Rows {
		values[i], kinds[i], descriptions[i], expires[i] = r.Value, r.Kind, r.Description, r.ExpiresAt
		severities[i] = int16(r.Severity) //nolint:gosec // 2 tới 5, bên gọi đã kiểm và bảng có CHECK.
	}
	var out IocImported
	err := l.inTx(ctx, func(tx *sql.Tx) error {
		out = IocImported{} // Giao dịch chạy lại thì không giữ kết quả của lần trước.
		if err := lockIocRule(ctx, tx); err != nil {
			return err
		}
		var (
			list     uuid.UUID
			revision int
			source   uuid.NullUUID // Nguồn sở hữu danh sách; NULL với danh sách tệp.
		)
		err := tx.QueryRowContext(ctx, `SELECT list_id, revision, source_id FROM ioc_list WHERE lower(name) = lower($1)`, req.List).
			Scan(&list, &revision, &source)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("tìm danh sách IoC: %w", err)
		}
		if source.Valid {
			return ErrIocListFromSource // Nhập đè danh sách của nguồn thì lần giao kế xoá mất phần vừa nhập (Q11).
		}
		if revision != req.Revision {
			return ErrIocListChanged
		}
		var (
			before int
			fresh  []byte // value[] dạng JSON.
		)
		if err := tx.QueryRowContext(ctx, compareIocSQL, values, expires, list).Scan(
			&out.Added, &out.Kept, &out.Removed, &out.Revived, &out.Excluded, &before, &out.Active, &fresh); err != nil {
			return fmt.Errorf("so danh sách IoC: %w", err)
		}
		if out.Active > contract.MaxActiveIocs {
			return &IocLimitError{Active: before, Adding: out.Active - before}
		}
		out.ListID = list
		if req.DryRun {
			return nil
		}
		var added []string
		if err := json.Unmarshal(fresh, &added); err != nil {
			return fmt.Errorf("đọc giá trị mới có hiệu lực: %w", err)
		}
		if list == uuid.Nil {
			out.ListID = uuid.New()
			if _, err := tx.ExecContext(ctx, `INSERT INTO ioc_list (list_id, name, revision, file_name, file_sha256, imported_by, imported_by_name)
				VALUES ($1, $2, 1, $3, $4, $5, $6)`, out.ListID, req.List, req.File, req.SHA256[:], by.UserID, req.ByName); err != nil {
				return fmt.Errorf("tạo danh sách IoC: %w", err)
			}
		} else if _, err := tx.ExecContext(ctx, `UPDATE ioc_list SET revision = revision + 1, file_name = $2, file_sha256 = $3,
			imported_by = $4, imported_by_name = $5, imported_at = now() WHERE list_id = $1`,
			list, req.File, req.SHA256[:], by.UserID, req.ByName); err != nil {
			return fmt.Errorf("cập nhật danh sách IoC: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM ioc_entry WHERE list_id = $1 AND NOT (value = ANY($2::text[]))`, out.ListID, values); err != nil {
			return fmt.Errorf("bỏ IoC không còn trong tệp: %w", err)
		}
		// Dòng đã có giữ added_at; dấu thu hồi bị xoá vì lần nhập này nói giá trị còn đúng.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO ioc_entry (list_id, value, kind, severity_id, description, expires_at)
			SELECT $1, v, k, s, d, e FROM unnest($2::text[], $3::text[], $4::smallint[], $5::text[], $6::timestamptz[]) AS u(v, k, s, d, e)
			ON CONFLICT (list_id, value) DO UPDATE SET kind = EXCLUDED.kind, severity_id = EXCLUDED.severity_id,
			  description = EXCLUDED.description, expires_at = EXCLUDED.expires_at,
			  revoked_at = NULL, revoked_by = NULL, revoke_reason = NULL`,
			out.ListID, values, kinds, severities, descriptions, expires); err != nil {
			return fmt.Errorf("ghi IoC: %w", err)
		}
		if out.ScanID, err = addRetro(ctx, tx, added); err != nil {
			return err
		}
		if err := bumpIocRule(ctx, tx); err != nil {
			return err
		}
		return recordSuccess(ctx, tx, rec, iocEvent(by, ActionIocImport, out.ListID), iocImportDetails{
			List: req.List, File: req.File, SHA256: hex.EncodeToString(req.SHA256[:]),
			Added: out.Added, Kept: out.Kept, Removed: out.Removed,
			Format: req.Format, Skipped: req.Skipped,
		})
	})
	if err != nil {
		return IocImported{}, err
	}
	return out, nil
}

// iocEvent dựng phần chung của một dòng kiểm toán về danh sách list; uuid.Nil là chưa có
// danh sách, ví dụ lần nhập bị từ chối.
func iocEvent(by Author, action string, list uuid.UUID) audit.Event {
	event := by.event(action, list)
	event.EventType, event.ObjectType = "ioc_change", "ioc_list"
	return event
}

// RefusedIoc ghi một thao tác danh sách IoC bị từ chối bằng giao dịch riêng. reason là mã
// cố định, ví dụ "list_changed". Trả audit.ErrWrite khi không ghi được.
func (l *Ledger) RefusedIoc(ctx context.Context, rec *audit.Recorder, by Author, action, reason string) error {
	event := iocEvent(by, action, uuid.Nil)
	if action != ActionIocImport && action != ActionIocDeleteList {
		event.ObjectType = "ioc" // Thu hồi và loại trừ nhắm một giá trị, không phải danh sách.
	}
	event.Outcome, event.ReasonCode = "failure", reason
	return rec.Record(ctx, l.db, event)
}

// iocValueEvent dựng phần chung của một dòng kiểm toán về một giá trị IoC. Đối tượng là giá
// trị, không phải danh sách; thu hồi riêng ở một danh sách nguồn ghi danh sách đó ở phần chi tiết.
func iocValueEvent(by Author, action, value string) audit.Event {
	event := by.event(action, uuid.Nil)
	event.EventType, event.ObjectType, event.ObjectID = "ioc_change", "ioc", value
	return event
}

// iocValueDetails là bằng chứng kiểm toán của một thao tác trên một giá trị.
type iocValueDetails struct {
	Reason         string `json:"reason"`                    // Lý do người làm ghi.
	Lists          int    `json:"lists,omitempty"`           // Số danh sách bị đánh dấu khi thu hồi.
	ListID         string `json:"list_id,omitempty"`         // Danh sách nguồn duy nhất bị đánh dấu; vắng khi thu hồi ở mọi danh sách.
	List           string `json:"list,omitempty"`            // Tên danh sách đó lúc thu hồi: xoá nguồn rồi vẫn đọc được.
	ExcludedReason string `json:"excluded_reason,omitempty"` // Lý do của loại trừ vừa bỏ, để không mất khi dòng bị xoá.
}

// changeIoc chạy work trong khuôn chung của mọi thao tác đổi danh sách: khoá luật "Đối
// chiếu IoC", làm, rồi tăng change_seq. work tự ghi kiểm toán bằng tx. Trả ErrIocNotReady,
// lỗi của work, hoặc lỗi PostgreSQL; lỗi nào thì không có gì được ghi.
func (l *Ledger) changeIoc(ctx context.Context, work func(tx *sql.Tx) error) error {
	return l.inTx(ctx, func(tx *sql.Tx) error {
		if err := lockIocRule(ctx, tx); err != nil {
			return err
		}
		if err := work(tx); err != nil {
			return err
		}
		return bumpIocRule(ctx, tx)
	})
}

// revokeIocSQL thu hồi giá trị $1 (người $2, lý do $3) ở danh sách $4, NULL là mọi danh sách, và nhớ lần thu hồi cho
// từng danh sách nguồn bị đánh dấu. source_version NULL (không xảy ra với danh sách nguồn) thì lấy giờ thu hồi. Trả số
// dòng bị đánh dấu.
const revokeIocSQL = `
WITH hit AS (
  UPDATE ioc_entry AS e SET revoked_at = now(), revoked_by = $2, revoke_reason = $3
  WHERE e.value = $1 AND e.revoked_at IS NULL AND ($4::uuid IS NULL OR e.list_id = $4::uuid)
  RETURNING e.list_id, e.value, e.source_version, e.revoked_at),
memory AS (
  INSERT INTO ioc_source_revocation (list_id, value, revoked_version, revoked_at, revoked_by, revoke_reason)
  SELECT h.list_id, h.value, coalesce(h.source_version, h.revoked_at), h.revoked_at, $2, $3
  FROM hit AS h JOIN ioc_list AS l USING (list_id) WHERE l.source_id IS NOT NULL
  ON CONFLICT (list_id, value) DO UPDATE SET revoked_version = EXCLUDED.revoked_version,
    revoked_at = EXCLUDED.revoked_at, revoked_by = EXCLUDED.revoked_by, revoke_reason = EXCLUDED.revoke_reason)
SELECT count(*) FROM hit`

// RevokeIoc đánh dấu thu hồi value. Phạm vi theo dòng người dùng bấm (06.17 mục 23):
//   - Danh sách của một nguồn: chỉ danh sách đó (Đ53). Một nguồn sai không làm mất giá trị mà SOC tự nhập hay nguồn
//     khác đang phát hành.
//   - Danh sách tệp, hoặc uuid.Nil (bấm từ một cảnh báo): mọi danh sách đang có value (Đ5).
//
// Với danh sách tệp, lần nhập kế tiếp có lại value thì dấu của danh sách đó bị xoá. Với danh sách của nguồn, lần thu hồi
// được nhớ ở ioc_source_revocation kèm phiên bản lúc đó: các lần giao sau giữ nguyên dấu cho tới khi nguồn phát hành
// phiên bản mới hơn (Q10). Không nhớ thì lần giao kế sửa dòng này sẽ xoá dấu thu hồi của SOC.
//
// Tham số:
//   - by, name: người thu hồi và tên đăng nhập lúc này.
//   - list:     danh sách của dòng được bấm, uuid.Nil khi không có.
//   - value:    đã chuẩn hoá.
//   - reason:   đã kiểm, 1 tới 500 ký tự.
//
// Trả số danh sách bị đánh dấu. Trả ErrIocListNotFound khi list không còn, ErrIocNotFound khi trong phạm vi không dòng
// nào còn chưa thu hồi, ErrIocNotReady, audit.ErrWrite hoặc lỗi PostgreSQL.
func (l *Ledger) RevokeIoc(ctx context.Context, rec *audit.Recorder, by Author, name string, list uuid.UUID, value, reason string) (int, error) {
	var lists int64
	err := l.changeIoc(ctx, func(tx *sql.Tx) error {
		details := iocValueDetails{Reason: reason}
		only, listName, err := sourceScope(ctx, tx, list)
		if err != nil {
			return err
		}
		if only.Valid {
			details.ListID, details.List = list.String(), listName
		}
		if err := tx.QueryRowContext(ctx, revokeIocSQL, value, name, reason, only).Scan(&lists); err != nil {
			return fmt.Errorf("thu hồi IoC: %w", err)
		}
		if lists == 0 {
			return ErrIocNotFound
		}
		details.Lists = int(lists)
		return recordSuccess(ctx, tx, rec, iocValueEvent(by, ActionIocRevoke, value), details)
	})
	if err != nil {
		return 0, err
	}
	return int(lists), nil
}

// sourceScope trả phạm vi của một lần thu hồi bấm ở danh sách list: chính list kèm tên khi nó là của một nguồn; NULL
// (mọi danh sách) và tên rỗng khi nó nhập từ tệp hoặc list là uuid.Nil. Hỏi trong giao dịch đã khoá luật, nên danh sách không bị
// xoá giữa câu này và câu thu hồi. Trả ErrIocListNotFound khi không còn list: lặng lẽ mở rộng ra mọi danh sách sẽ tắt
// nhiều hơn điều người dùng vừa đọc trong hộp thoại. Trả lỗi PostgreSQL.
func sourceScope(ctx context.Context, tx *sql.Tx, list uuid.UUID) (uuid.NullUUID, string, error) {
	if list == uuid.Nil {
		return uuid.NullUUID{}, "", nil
	}
	var (
		name   string
		source uuid.NullUUID // NULL với danh sách tệp.
	)
	err := tx.QueryRowContext(ctx, `SELECT name, source_id FROM ioc_list WHERE list_id = $1`, list).Scan(&name, &source)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.NullUUID{}, "", ErrIocListNotFound
	}
	if err != nil {
		return uuid.NullUUID{}, "", fmt.Errorf("tìm danh sách của dòng bị thu hồi: %w", err)
	}
	if !source.Valid {
		return uuid.NullUUID{}, "", nil
	}
	return uuid.NullUUID{UUID: list, Valid: true}, name, nil
}

// IocExclusion là một giá trị không bao giờ được đối chiếu.
type IocExclusion struct {
	Value     string
	Kind      string // sha256, sha1, md5 hoặc ip.
	Reason    string
	CreatedBy string // Tên đăng nhập.
	CreatedAt time.Time
}

// AddIocExclusion loại trừ x.Value: không danh sách nào làm nó có hiệu lực được. Giá trị
// chưa có trong danh sách nào vẫn loại trừ được, để chặn trước lần nhập sau.
//
// Tham số:
//   - by: người loại trừ.
//   - x:  Value, Kind, Reason và CreatedBy đã kiểm; CreatedAt bị bỏ qua.
//
// Trả x với CreatedAt của PostgreSQL. Trả ErrIocExcluded, ErrIocExclusionLimit,
// ErrIocNotReady, audit.ErrWrite hoặc lỗi PostgreSQL.
func (l *Ledger) AddIocExclusion(ctx context.Context, rec *audit.Recorder, by Author, x IocExclusion) (IocExclusion, error) {
	err := l.changeIoc(ctx, func(tx *sql.Tx) error {
		var (
			count int
			known bool
		)
		// Đếm dưới khoá của luật, nên hai người cùng thêm không lọt qua trần.
		if err := tx.QueryRowContext(ctx, `SELECT count(*), coalesce(bool_or(value = $1), false) FROM ioc_exclusion`, x.Value).Scan(&count, &known); err != nil {
			return fmt.Errorf("đếm danh sách loại trừ: %w", err)
		}
		if known {
			return ErrIocExcluded
		}
		if count >= contract.MaxIocExclusions {
			return ErrIocExclusionLimit
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO ioc_exclusion (value, kind, reason, created_by, created_by_name)
			VALUES ($1, $2, $3, $4, $5) RETURNING created_at`, x.Value, x.Kind, x.Reason, by.UserID, x.CreatedBy).Scan(&x.CreatedAt); err != nil {
			return fmt.Errorf("thêm loại trừ: %w", err)
		}
		return recordSuccess(ctx, tx, rec, iocValueEvent(by, ActionIocExclude, x.Value), iocValueDetails{Reason: x.Reason})
	})
	if err != nil {
		return IocExclusion{}, err
	}
	return x, nil
}

// RemoveIocExclusion bỏ loại trừ value. Nhờ vậy value có hiệu lực lại thì tạo việc đối
// chiếu lùi cho nó, như một giá trị mới.
//
// Trả ID việc đối chiếu lùi, uuid.Nil khi không có. Trả ErrIocNotFound khi value không nằm
// trong danh sách loại trừ, ErrIocNotReady, audit.ErrWrite hoặc lỗi PostgreSQL.
func (l *Ledger) RemoveIocExclusion(ctx context.Context, rec *audit.Recorder, by Author, value, reason string) (uuid.UUID, error) {
	var scan uuid.UUID
	err := l.changeIoc(ctx, func(tx *sql.Tx) error {
		scan = uuid.Nil // Giao dịch chạy lại thì không giữ kết quả của lần trước.
		var excluded string
		err := tx.QueryRowContext(ctx, `DELETE FROM ioc_exclusion WHERE value = $1 RETURNING reason`, value).Scan(&excluded)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrIocNotFound
		}
		if err != nil {
			return fmt.Errorf("bỏ loại trừ: %w", err)
		}
		var active bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ioc_entry
			WHERE value = $1 AND revoked_at IS NULL AND expires_at > now())`, value).Scan(&active); err != nil {
			return fmt.Errorf("xem giá trị còn hiệu lực không: %w", err)
		}
		if active {
			if scan, err = addRetro(ctx, tx, []string{value}); err != nil {
				return err
			}
		}
		return recordSuccess(ctx, tx, rec, iocValueEvent(by, ActionIocUnexclude, value),
			iocValueDetails{Reason: reason, ExcludedReason: excluded})
	})
	if err != nil {
		return uuid.Nil, err
	}
	return scan, nil
}

// IocExclusions trả tối đa limit giá trị loại trừ đứng sau after, theo value. after rỗng
// là trang đầu. Trả lỗi PostgreSQL.
func (l *Ledger) IocExclusions(ctx context.Context, after string, limit int) ([]IocExclusion, error) {
	var out []IocExclusion
	err := each(ctx, l.db, func(rows *sql.Rows) error {
		var x IocExclusion
		if err := rows.Scan(&x.Value, &x.Kind, &x.Reason, &x.CreatedBy, &x.CreatedAt); err != nil {
			return err
		}
		out = append(out, x)
		return nil
	}, `SELECT value, kind, reason, created_by_name, created_at FROM ioc_exclusion WHERE value > $1 ORDER BY value LIMIT $2`,
		after, limit)
	if err != nil {
		return nil, fmt.Errorf("đọc danh sách loại trừ: %w", err)
	}
	return out, nil
}

// iocDeleteDetails là bằng chứng kiểm toán của một lần xoá danh sách: đủ để biết đã mất gì.
type iocDeleteDetails struct {
	List    string `json:"list"`
	File    string `json:"file"`
	SHA256  string `json:"sha256"`
	Entries int    `json:"entries"` // Số dòng của danh sách lúc xoá.
	Reason  string `json:"reason"`
}

// DeleteIocList xoá cả danh sách list cùng các dòng của nó (Đ7). Giá trị còn ở danh sách
// khác vẫn có hiệu lực.
//
// Tham số:
//   - revision: số người xoá đang thấy; khác số hiện tại thì người khác vừa nhập lại.
//   - reason:   đã kiểm.
//
// Trả ErrIocListNotFound, ErrIocListChanged, ErrIocNotReady, audit.ErrWrite hoặc lỗi
// PostgreSQL.
func (l *Ledger) DeleteIocList(ctx context.Context, rec *audit.Recorder, by Author, list uuid.UUID, revision int, reason string) error {
	return l.changeIoc(ctx, func(tx *sql.Tx) error {
		var (
			details = iocDeleteDetails{Reason: reason}
			current int
			digest  []byte
			source  uuid.NullUUID // Nguồn sở hữu danh sách; NULL với danh sách tệp.
		)
		err := tx.QueryRowContext(ctx, `SELECT name, revision, file_name, file_sha256,
			(SELECT count(*) FROM ioc_entry AS e WHERE e.list_id = l.list_id), source_id FROM ioc_list AS l WHERE list_id = $1`,
			list).Scan(&details.List, &current, &details.File, &digest, &details.Entries, &source)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrIocListNotFound
		}
		if err != nil {
			return fmt.Errorf("tìm danh sách IoC: %w", err)
		}
		if source.Valid {
			return ErrIocListFromSource // Xoá ở đây thì lần kéo kế tạo lại: xoá nguồn ở trang Tích hợp.
		}
		if current != revision {
			return ErrIocListChanged
		}
		details.SHA256 = hex.EncodeToString(digest)
		// ioc_entry đi theo nhờ ON DELETE CASCADE.
		if _, err := tx.ExecContext(ctx, `DELETE FROM ioc_list WHERE list_id = $1`, list); err != nil {
			return fmt.Errorf("xoá danh sách IoC: %w", err)
		}
		return recordSuccess(ctx, tx, rec, iocEvent(by, ActionIocDeleteList, list), details)
	})
}

// IocList là một danh sách với số giá trị theo tình trạng.
type IocList struct {
	ID         uuid.UUID
	Name       string
	Revision   int
	File       string
	ImportedBy string // Tên đăng nhập.
	ImportedAt time.Time
	Source     uuid.NullUUID // Nguồn tin sở hữu danh sách; NULL với danh sách nhập từ tệp.
	Active     int           // Đang được đối chiếu.
	Expired    int           // Hết hạn.
	Revoked    int           // Đã thu hồi.
	Excluded   int           // Bị loại trừ.
	// Đối chiếu lùi của các giá trị đang có trong danh sách (06.17 mục 8).
	RetroRemaining  time.Duration // Đoạn còn phải tìm của việc lùi chậm nhất; 0 khi không còn việc nào đang chạy.
	RetroIncomplete bool          // Có đoạn lùi quá nhiều kết quả đang chờ người quyết.
}

// IocLists trả mọi danh sách theo tên. Một dòng của danh sách chỉ tính vào một tình trạng,
// theo thứ tự thu hồi, loại trừ, hết hạn, đang hiệu lực. Trả lỗi PostgreSQL.
func (l *Ledger) IocLists(ctx context.Context) ([]IocList, error) {
	var out []IocList
	err := each(ctx, l.db, func(rows *sql.Rows) error {
		var item IocList
		if err := rows.Scan(&item.ID, &item.Name, &item.Revision, &item.File, &item.ImportedBy, &item.ImportedAt, &item.Source,
			&item.Revoked, &item.Excluded, &item.Expired, &item.Active); err != nil {
			return err
		}
		out = append(out, item)
		return nil
	}, `SELECT l.list_id, l.name, l.revision, l.file_name, l.imported_by_name, l.imported_at, l.source_id,
		  count(e.value) FILTER (WHERE e.revoked_at IS NOT NULL),
		  count(e.value) FILTER (WHERE e.revoked_at IS NULL AND x.value IS NOT NULL),
		  count(e.value) FILTER (WHERE e.revoked_at IS NULL AND x.value IS NULL AND e.expires_at <= now()),
		  count(e.value) FILTER (WHERE e.revoked_at IS NULL AND x.value IS NULL AND e.expires_at > now())
		FROM ioc_list AS l
		LEFT JOIN ioc_entry AS e USING (list_id)
		LEFT JOIN ioc_exclusion AS x ON x.value = e.value
		GROUP BY l.list_id ORDER BY lower(l.name)`)
	if err != nil {
		return nil, fmt.Errorf("đọc danh sách IoC: %w", err)
	}
	if err := l.retroProgress(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

// retroProgress điền tiến độ đối chiếu lùi vào lists. Một việc lùi thuộc về mọi danh sách đang
// giữ một giá trị chưa thu hồi của nó: việc ghi theo giá trị, không theo danh sách. Trả lỗi
// PostgreSQL.
func (l *Ledger) retroProgress(ctx context.Context, lists []IocList) error {
	at := make(map[uuid.UUID]int, len(lists)) // Vị trí của từng danh sách trong lists.
	for i, list := range lists {
		at[list.ID] = i
	}
	err := each(ctx, l.db, func(rows *sql.Rows) error {
		var (
			list      uuid.UUID
			remaining float64 // Giây.
			waiting   bool
		)
		if err := rows.Scan(&list, &remaining, &waiting); err != nil {
			return err
		}
		if i, known := at[list]; known { // Danh sách vừa tạo giữa hai câu thì chờ lần đọc sau.
			lists[i].RetroRemaining, lists[i].RetroIncomplete = time.Duration(remaining*float64(time.Second)), waiting
		}
		return nil
	}, `SELECT e.list_id,
		  coalesce(max(extract(epoch FROM g.scan_to - g.scan_from)) FILTER (WHERE g.state = 'active'), 0)::float8,
		  bool_or(g.state = 'waiting')
		FROM scan_task AS g
		JOIN ioc_retro AS r USING (task_id)
		JOIN ioc_entry AS e ON e.value = r.value AND e.revoked_at IS NULL
		WHERE g.rule_id = $1 AND g.kind = 'gap' AND g.state IN ('active', 'waiting')
		GROUP BY e.list_id`, IocRuleID)
	if err != nil {
		return fmt.Errorf("đọc tiến độ đối chiếu lùi: %w", err)
	}
	return nil
}

// IocFilter lọc trang IoC. Trường rỗng là không lọc.
type IocFilter struct {
	List  uuid.UUID // Một danh sách.
	Kind  string    // sha256, sha1, md5 hoặc ip.
	State string    // active, expired, revoked hoặc excluded.
	Query string    // Đúng giá trị hoặc phần đầu của nó.
	Value string    // Đúng một giá trị, để đi từ cảnh báo tới IoC của nó.
	// Viewer là phạm vi nhóm của người xem: không lọc danh sách, chỉ giới hạn "lần khớp gần nhất".
	Viewer eventread.Scope
	// AfterValue và AfterList là khoá của dòng cuối trang trước; rỗng là trang đầu.
	AfterValue string
	AfterList  uuid.UUID
	Limit      int // Số dòng nhiều nhất, bên gọi đã kiểm trong 1 tới 200.
}

// IocEntry là một giá trị trong một danh sách, như trang IoC hiện.
type IocEntry struct {
	List         uuid.UUID
	ListName     string
	Source       uuid.NullUUID // Nguồn giữ danh sách; không Valid khi danh sách nhập từ tệp.
	Value        string
	Kind         string
	Severity     int
	Description  string
	ExpiresAt    time.Time
	AddedAt      time.Time
	State        string    // active, expired, revoked hoặc excluded.
	RevokedBy    string    // Rỗng khi chưa thu hồi.
	RevokeReason string    // Rỗng khi chưa thu hồi.
	RevokedAt    time.Time // Zero khi chưa thu hồi.
	LastMatch    time.Time // Giờ phát sinh của sự kiện khớp mới nhất người xem được thấy; zero khi chưa có.
}

// likeEscape đổi ký tự đại diện của LIKE thành ký tự thường, để ô tìm kiếm không thành mẫu.
var likeEscape = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// IocEntries trả một trang giá trị theo (value, list_id). Trả lỗi PostgreSQL.
func (l *Ledger) IocEntries(ctx context.Context, f IocFilter) ([]IocEntry, error) {
	list := uuid.NullUUID{UUID: f.List, Valid: f.List != uuid.Nil}
	prefix := ""
	if f.Query != "" {
		prefix = likeEscape.Replace(f.Query) + "%"
	}
	var out []IocEntry
	err := each(ctx, l.db, func(rows *sql.Rows) error {
		var (
			item    IocEntry
			revoked sql.NullTime
		)
		if err := rows.Scan(&item.List, &item.ListName, &item.Value, &item.Kind, &item.Severity, &item.Description,
			&item.ExpiresAt, &item.AddedAt, &item.State, &item.RevokedBy, &item.RevokeReason, &revoked, &item.Source); err != nil {
			return err
		}
		item.RevokedAt = revoked.Time
		out = append(out, item)
		return nil
	}, `SELECT e.list_id, l.name, e.value, e.kind, e.severity_id, e.description, e.expires_at, e.added_at, s.state,
		  coalesce(e.revoked_by, ''), coalesce(e.revoke_reason, ''), e.revoked_at, l.source_id
		FROM ioc_entry AS e
		JOIN ioc_list AS l USING (list_id)
		LEFT JOIN ioc_exclusion AS x ON x.value = e.value
		CROSS JOIN LATERAL (SELECT CASE WHEN e.revoked_at IS NOT NULL THEN 'revoked' WHEN x.value IS NOT NULL THEN 'excluded'
		  WHEN e.expires_at <= now() THEN 'expired' ELSE 'active' END AS state) AS s
		WHERE ($1::uuid IS NULL OR e.list_id = $1) AND ($2 = '' OR e.kind = $2) AND ($3 = '' OR s.state = $3)
		  AND ($4 = '' OR e.value LIKE $4) AND (e.value, e.list_id) > ($5, $6::uuid) AND ($8 = '' OR e.value = $8)
		ORDER BY e.value, e.list_id LIMIT $7`,
		list, f.Kind, f.State, prefix, f.AfterValue, f.AfterList, f.Limit, f.Value)
	if err != nil {
		return nil, fmt.Errorf("đọc IoC: %w", err)
	}
	if err := l.lastIocMatches(ctx, out, f.Viewer); err != nil {
		return nil, err
	}
	return out, nil
}

// lastIocMatches điền LastMatch cho entries từ sổ khớp của luật Đối chiếu IoC, nơi scope của một kết quả
// là "alert:<giá trị>" (mục 5.4). Chỉ tính bản cài thuộc nhóm viewer được xem (06.17 mục 7). Sổ giữ dòng
// tới khi sự kiện hết hạn lưu, và một IoC quá ồn chỉ được giữ một phần kết quả, nên đây là lần khớp mới
// nhất còn trong sổ. Trả lỗi PostgreSQL.
func (l *Ledger) lastIocMatches(ctx context.Context, entries []IocEntry, viewer eventread.Scope) error {
	if len(entries) == 0 {
		return nil
	}
	scopes := make([]string, len(entries)) // Giá trị ở nhiều danh sách lặp lại, ANY không đếm lặp.
	for i, e := range entries {
		scopes[i] = "alert:" + e.Value
	}
	last := make(map[string]time.Time)
	if err := each(ctx, l.db, func(rows *sql.Rows) error {
		var (
			scope string
			at    time.Time
		)
		if err := rows.Scan(&scope, &at); err != nil {
			return err
		}
		last[scope] = at
		return nil
	}, `SELECT scope, max(event_time) FROM rule_match
		WHERE rule_id = $1 AND scope = ANY($2) AND ($3 OR group_id = ANY($4::uuid[]))
		GROUP BY scope`, IocRuleID, scopes, viewer.All, groupIDs(viewer)); err != nil {
		return fmt.Errorf("đọc lần khớp gần nhất: %w", err)
	}
	for i := range entries {
		entries[i].LastMatch = last[scopes[i]]
	}
	return nil
}
