package alertmanagement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	contract "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// Quy tắc email: tạo, sửa, xoá và đọc (06.19 mục 22.1). Mỗi thay đổi tăng bộ đếm phiên bản và ghi kiểm toán trong
// cùng giao dịch; vòng giao mang ảnh quy tắc mới sang Integration Service.

var (
	// ErrEmailRuleNotFound báo quy tắc không có hoặc đã xoá.
	ErrEmailRuleNotFound = errors.New("không có quy tắc email này")
	// ErrEmailRuleConflict báo revision người gọi gửi đã cũ: người khác lưu trước.
	ErrEmailRuleConflict = errors.New("quy tắc email đã được người khác lưu")
	// ErrEmailRuleName báo tên trùng quy tắc khác, không phân biệt hoa thường.
	ErrEmailRuleName = errors.New("tên quy tắc email đã có")
	// ErrEmailRuleLimit báo đã đủ contract.MaxEmailRules quy tắc.
	ErrEmailRuleLimit = errors.New("đã đủ số quy tắc email")
	// ErrEmailRuleGroup báo nhóm được chọn không có trong cây, đã xoá, hoặc chưa hỏi được.
	ErrEmailRuleGroup = errors.New("nhóm của quy tắc email không dùng được")
)

// EmailRuleSpec là phần người dùng nhập của một quy tắc, đã kiểm ở cổng gRPC.
type EmailRuleSpec struct {
	Name          string        `json:"name"`           // Tên, 1–100 ký tự, một dòng.
	MinSeverity   int16         `json:"min_severity"`   // Mức tối thiểu 2–5.
	GroupID       uuid.NullUUID `json:"group_id"`       // NULL: "Mọi nhóm".
	Sources       []string      `json:"sources"`        // Nguồn cảnh báo, 1–4, không trùng.
	Recipients    []string      `json:"recipients"`     // 1–20 địa chỉ chữ thường, không trùng.
	DigestMinutes int16         `json:"digest_minutes"` // 1–5.
	Enabled       bool          `json:"enabled"`        // false: không xét bản tin mới.
}

// EmailRule là một quy tắc đã lưu.
type EmailRule struct {
	ID           uuid.UUID     // Do Alert Management sinh.
	Spec         EmailRuleSpec // Nội dung.
	Revision     int64         // Gửi lại khi sửa hay xoá.
	UpdatedAt    time.Time     // Lần lưu gần nhất.
	GroupName    string        // Tên nhóm theo bản chép cây; rỗng với "Mọi nhóm".
	GroupDeleted bool          // Nhóm đã xoá hay mất; quy tắc không còn khớp cảnh báo mới.
}

// EmailRuleList là mọi quy tắc chưa xoá kèm tình trạng phần chờ giao, cho trang Quy tắc email.
type EmailRuleList struct {
	Rules          []EmailRule  // Theo tên.
	Pending        int64        // Số dòng khớp bên gửi chưa nhận.
	OldestPending  sql.NullTime // Lúc khớp của dòng chờ cũ nhất.
	GroupSyncedAt  sql.NullTime // Cây nhóm cập nhật lần cuối.
	ChangesPending bool         // Còn thay đổi quy tắc bên gửi chưa nhận.
	Undelivered    int64        // Dòng bị từ chối hẳn hay quá hạn trong 30 ngày qua.
	Unevaluated    int64        // Cảnh báo đang xét quy tắc bị lỗi.
	ReadAt         time.Time    // Giờ service lúc đọc; các mốc trên do cùng đồng hồ này ghi.
}

// Actor là người đang thay đổi quy tắc, đã kiểm ở cổng gRPC, để ghi kiểm toán.
type Actor struct {
	ID      uuid.UUID  // User ID.
	IP      netip.Addr // IP do API Gateway quan sát.
	Request uuid.UUID  // ID yêu cầu HTTP.
}

// Hành động ghi kiểm toán của quy tắc email (06.19 mục 22.3).
const (
	actionEmailRuleList   = "alert.email_rule.list"   // Chỉ ghi khi bị từ chối: đọc thành công không kiểm toán.
	actionEmailRuleCreate = "alert.email_rule.create" // Tạo.
	actionEmailRuleUpdate = "alert.email_rule.update" // Sửa, bật, tắt.
	actionEmailRuleDelete = "alert.email_rule.delete" // Xoá.
)

// emailRuleColumns đọc một quy tắc kèm tên nhóm. Mảng đổi sang JSON vì database/sql không tự đọc mảng PostgreSQL.
const emailRuleColumns = `r.rule_id, r.name, r.min_severity, r.group_id, to_json(r.sources), to_json(r.recipients),
	r.digest_minutes, r.enabled, r.revision, r.updated_at, coalesce(n.name, ''), coalesce(n.deleted OR n.missing, false)`

// scanEmailRule đọc một dòng theo emailRuleColumns.
func scanEmailRule(row interface{ Scan(dest ...any) error }, extra ...any) (EmailRule, error) {
	var r EmailRule
	dest := []any{&r.ID, &r.Spec.Name, &r.Spec.MinSeverity, &r.Spec.GroupID, (*textArray)(&r.Spec.Sources),
		(*textArray)(&r.Spec.Recipients), &r.Spec.DigestMinutes, &r.Spec.Enabled, &r.Revision, &r.UpdatedAt,
		&r.GroupName, &r.GroupDeleted}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		return EmailRule{}, err
	}
	return r, nil
}

// ListEmailRules đọc mọi quy tắc chưa xoá và các số của phần chờ giao. Lỗi là PostgreSQL không đọc được.
func (s *Store) ListEmailRules(ctx context.Context) (EmailRuleList, error) {
	now := s.now()
	out := EmailRuleList{ReadAt: now}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := eachRow(ctx, tx, `SELECT `+emailRuleColumns+`
			FROM email_rule r LEFT JOIN group_node n ON n.group_id = r.group_id
			WHERE r.deleted_at IS NULL ORDER BY lower(r.name), r.rule_id`, nil, func(rows *sql.Rows) error {
			rule, err := scanEmailRule(rows)
			out.Rules = append(out.Rules, rule)
			return err
		}); err != nil {
			return fmt.Errorf("đọc quy tắc email: %w", err)
		}
		return tx.QueryRowContext(ctx, `
			SELECT
			  (SELECT count(*) FROM email_match WHERE delivery = 'pending'),
			  (SELECT min(matched_at) FROM email_match WHERE delivery = 'pending'),
			  (SELECT synced_at FROM group_sync WHERE id = 1),
			  (SELECT version <> delivered_version FROM email_rules_state WHERE id = 1),
			  (SELECT count(*) FROM email_match
			   WHERE delivery IN ('rejected', 'expired') AND matched_at > $1::timestamptz - interval '30 days'),
			  -- Lần xét đầu lỗi (from_error), hay lượt xét lại của dòng đang chờ cây lỗi (attempts > 0).
			  (SELECT count(*) FROM email_recheck WHERE from_error OR attempts > 0)`, now).
			Scan(&out.Pending, &out.OldestPending, &out.GroupSyncedAt, &out.ChangesPending, &out.Undelivered, &out.Unevaluated)
	})
	if err != nil {
		return EmailRuleList{}, fmt.Errorf("đọc trang quy tắc email: %w", err)
	}
	return out, nil
}

// bumpRulesVersion tăng bộ đếm phiên bản và trả số mới. Khoá dòng đó xếp hàng mọi lần lưu, nên hai người tạo cùng
// lúc không vượt trần số quy tắc (06.19 mục 22.1).
func bumpRulesVersion(ctx context.Context, tx *sql.Tx) (int64, error) {
	// -- name: bump_rules_version
	var version int64
	if err := tx.QueryRowContext(ctx,
		`UPDATE email_rules_state SET version = version + 1 WHERE id = 1 RETURNING version`).Scan(&version); err != nil {
		return 0, fmt.Errorf("tăng phiên bản quy tắc: %w", err)
	}
	return version, nil
}

// refreshGroup đồng bộ cây một lần khi nhóm sắp chọn chưa dùng được trong bản chép (06.19 mục 22.1): nhóm vừa tạo ở
// trang Nhóm phải chọn được ngay. Việc quyết có nhận hay không nằm ở requireGroup trong giao dịch lưu.
//
// Tham số:
//   - rule:  quy tắc đang sửa, uuid.Nil khi tạo. Sửa mà giữ nguyên nhóm thì không kiểm nên không hỏi.
//   - group: nhóm được chọn; NULL là "Mọi nhóm".
//
// Trả lỗi khi PostgreSQL không đọc được. Hỏi Agent Management lỗi chỉ được ghi log.
func (s *Store) refreshGroup(ctx context.Context, rule uuid.UUID, group uuid.NullUUID) error {
	if !group.Valid {
		return nil
	}
	var needed bool
	if err := s.db.QueryRowContext(ctx, `
		SELECT NOT EXISTS (SELECT FROM group_node WHERE group_id = $1 AND NOT deleted AND NOT missing)
		  AND NOT EXISTS (SELECT FROM email_rule WHERE rule_id = $2 AND group_id = $1)`, group.UUID, rule).Scan(&needed); err != nil {
		return fmt.Errorf("xem nhóm của quy tắc trong bản chép: %w", err)
	}
	if !needed {
		return nil
	}
	applied, err := s.SyncGroups(ctx)
	if !applied && err == nil && s.directory != nil {
		_, err = s.SyncGroups(ctx) // Lượt định kỳ vừa chen vào; câu trả lời của nó có thể cũ hơn lúc nhóm được tạo.
	}
	if err != nil {
		s.log.WarnContext(ctx, "không đồng bộ được cây nhóm khi lưu quy tắc", "err", err)
	}
	return nil
}

// requireGroup trả ErrEmailRuleGroup khi group không phải một nhóm đang dùng trong bản chép. "Mọi nhóm" luôn được.
func requireGroup(ctx context.Context, tx *sql.Tx, group uuid.NullUUID) error {
	if !group.Valid {
		return nil
	}
	var live bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT FROM group_node WHERE group_id = $1 AND NOT deleted AND NOT missing)`, group.UUID).Scan(&live); err != nil {
		return fmt.Errorf("kiểm nhóm của quy tắc: %w", err)
	}
	if !live {
		return ErrEmailRuleGroup
	}
	return nil
}

// CreateEmailRule tạo một quy tắc và ghi kiểm toán. Trả ErrEmailRuleLimit, ErrEmailRuleName hay ErrEmailRuleGroup khi
// bị từ chối, lỗi khác là PostgreSQL; khi lỗi không ghi gì.
func (s *Store) CreateEmailRule(ctx context.Context, who Actor, spec EmailRuleSpec) (EmailRule, error) {
	if err := s.refreshGroup(ctx, uuid.Nil, spec.GroupID); err != nil {
		return EmailRule{}, err
	}
	id := uuid.New()
	now := s.now()
	var rule EmailRule
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		version, err := bumpRulesVersion(ctx, tx)
		if err != nil {
			return err
		}
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM email_rule WHERE deleted_at IS NULL`).Scan(&count); err != nil {
			return fmt.Errorf("đếm quy tắc: %w", err)
		}
		if count >= contract.MaxEmailRules {
			return ErrEmailRuleLimit
		}
		if err := requireGroup(ctx, tx, spec.GroupID); err != nil {
			return err
		}
		// effective_version là version vừa tăng: quy tắc này không áp cho cảnh báo đang chờ xét lại (Q34).
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO email_rule (rule_id, name, min_severity, group_id, sources, recipients, digest_minutes, enabled,
			  revision, effective_version, created_at, updated_at, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 1, $9, $10, $10, $11)`,
			id, spec.Name, spec.MinSeverity, spec.GroupID, spec.Sources, spec.Recipients, spec.DigestMinutes, spec.Enabled,
			version, now, who.ID); err != nil {
			return ruleWriteError(err)
		}
		if rule, err = readEmailRule(ctx, tx, id); err != nil {
			return err
		}
		return s.auditRule(ctx, tx, who, actionEmailRuleCreate, id, map[string]any{"rule": spec})
	})
	if err != nil {
		return EmailRule{}, err
	}
	s.wakeDelivery()
	return rule, nil
}

// UpdateEmailRule thay nội dung của quy tắc id ở bản revision. Đổi điều kiện khớp (bật, mức, nhóm, nguồn) thì quy tắc
// chỉ áp cho bản tin tới sau (Q34). Trả ErrEmailRuleNotFound, ErrEmailRuleConflict, ErrEmailRuleName,
// ErrEmailRuleGroup (chỉ khi đổi sang nhóm khác) hay lỗi của PostgreSQL; khi lỗi không ghi gì.
func (s *Store) UpdateEmailRule(ctx context.Context, who Actor, id uuid.UUID, revision int64, spec EmailRuleSpec) (EmailRule, error) {
	if err := s.refreshGroup(ctx, id, spec.GroupID); err != nil {
		return EmailRule{}, err
	}
	now := s.now()
	var rule EmailRule
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		version, err := bumpRulesVersion(ctx, tx)
		if err != nil {
			return err
		}
		old, effective, err := lockEmailRule(ctx, tx, id, revision)
		if err != nil {
			return err
		}
		if matchConditionsChanged(old.Spec, spec) {
			effective = version
		}
		groupChanged := old.Spec.GroupID != spec.GroupID
		// Giữ nguyên nhóm thì không kiểm: quy tắc của nhóm đã xoá vẫn tắt và sửa người nhận được.
		if groupChanged {
			if err := requireGroup(ctx, tx, spec.GroupID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE email_rule SET name = $2, min_severity = $3, group_id = $4, sources = $5, recipients = $6,
			  digest_minutes = $7, enabled = $8, revision = revision + 1, effective_version = $9, updated_at = $10,
			  updated_by = $11,
			  -- Đổi sang nhóm khác thì bỏ dấu "nhóm không còn" và thư báo chưa đi; giữ nhóm thì giữ nguyên (mục 20).
			  group_gone_at = CASE WHEN $12 THEN NULL ELSE group_gone_at END,
			  notice_pending = notice_pending AND NOT $12
			WHERE rule_id = $1`,
			id, spec.Name, spec.MinSeverity, spec.GroupID, spec.Sources, spec.Recipients, spec.DigestMinutes, spec.Enabled,
			effective, now, who.ID, groupChanged); err != nil {
			return ruleWriteError(err)
		}
		if rule, err = readEmailRule(ctx, tx, id); err != nil {
			return err
		}
		return s.auditRule(ctx, tx, who, actionEmailRuleUpdate, id, map[string]any{"old": old.Spec, "new": spec})
	})
	if err != nil {
		return EmailRule{}, err
	}
	s.wakeDelivery()
	return rule, nil
}

// DeleteEmailRule đánh dấu xoá quy tắc id ở bản revision; email đã xếp vẫn gửi. Trả ErrEmailRuleNotFound,
// ErrEmailRuleConflict hay lỗi của PostgreSQL.
func (s *Store) DeleteEmailRule(ctx context.Context, who Actor, id uuid.UUID, revision int64) error {
	now := s.now()
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := bumpRulesVersion(ctx, tx); err != nil {
			return err
		}
		old, _, err := lockEmailRule(ctx, tx, id, revision)
		if err != nil {
			return err
		}
		// -- name: delete_rule
		if _, err := tx.ExecContext(ctx, `
			UPDATE email_rule SET deleted_at = $4, enabled = false, notice_pending = false, revision = revision + 1,
			  updated_at = $4, updated_by = $3
			WHERE rule_id = $1 AND revision = $2 AND deleted_at IS NULL`, id, revision, who.ID, now); err != nil {
			return fmt.Errorf("xoá quy tắc email: %w", err)
		}
		return s.auditRule(ctx, tx, who, actionEmailRuleDelete, id, map[string]any{"rule": old.Spec})
	})
	if err != nil {
		return err
	}
	s.wakeDelivery()
	return nil
}

// lockEmailRule khoá dòng quy tắc đang dùng và kiểm người gọi đang sửa đúng bản. Trả quy tắc hiện có và
// effective_version của nó.
func lockEmailRule(ctx context.Context, tx *sql.Tx, id uuid.UUID, revision int64) (EmailRule, int64, error) {
	var effective int64
	rule, err := scanEmailRule(tx.QueryRowContext(ctx, `SELECT `+emailRuleColumns+`, r.effective_version
		FROM email_rule r LEFT JOIN group_node n ON n.group_id = r.group_id
		WHERE r.rule_id = $1 AND r.deleted_at IS NULL FOR UPDATE OF r`, id), &effective)
	if errors.Is(err, sql.ErrNoRows) {
		return EmailRule{}, 0, ErrEmailRuleNotFound
	}
	if err != nil {
		return EmailRule{}, 0, fmt.Errorf("khoá quy tắc email: %w", err)
	}
	if rule.Revision != revision {
		return EmailRule{}, 0, ErrEmailRuleConflict
	}
	return rule, effective, nil
}

// readEmailRule đọc lại quy tắc vừa ghi, để trả đúng giá trị sẽ được commit.
func readEmailRule(ctx context.Context, tx *sql.Tx, id uuid.UUID) (EmailRule, error) {
	rule, err := scanEmailRule(tx.QueryRowContext(ctx, `SELECT `+emailRuleColumns+`
		FROM email_rule r LEFT JOIN group_node n ON n.group_id = r.group_id WHERE r.rule_id = $1`, id))
	if err != nil {
		return EmailRule{}, fmt.Errorf("đọc lại quy tắc email: %w", err)
	}
	return rule, nil
}

// matchConditionsChanged cho biết lần sửa có đổi điều kiện khớp không: bật lại, đổi mức, nhóm hay nguồn. Sửa tên,
// người nhận, phút gom hay tắt thì không, nên dòng đang chờ xét lại vẫn áp quy tắc này.
func matchConditionsChanged(old, next EmailRuleSpec) bool {
	return next.Enabled && !old.Enabled || old.MinSeverity != next.MinSeverity || old.GroupID != next.GroupID ||
		!sameSet(old.Sources, next.Sources)
}

// sameSet cho biết hai danh sách không trùng phần tử có cùng tập giá trị không, bất kể thứ tự.
func sameSet(a, b []string) bool {
	return len(a) == len(b) && !slices.ContainsFunc(a, func(v string) bool { return !slices.Contains(b, v) })
}

// ruleWriteError đổi lỗi trùng tên sang ErrEmailRuleName; lỗi khác giữ nguyên.
func ruleWriteError(err error) error {
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok && pg.Code == "23505" && pg.ConstraintName == "email_rule_name" {
		return ErrEmailRuleName
	}
	return fmt.Errorf("ghi quy tắc email: %w", err)
}

// auditRule ghi trong tx một dòng kiểm toán của một thay đổi quy tắc. details gồm nội dung quy tắc kể cả người nhận
// (06.19 mục 22.3): "ai đã thêm địa chỉ này" phải trả lời được.
func (s *Store) auditRule(ctx context.Context, tx *sql.Tx, who Actor, action string, id uuid.UUID, details map[string]any) error {
	raw, err := json.Marshal(details)
	if err != nil {
		return fmt.Errorf("dựng bằng chứng quy tắc email: %w", err)
	}
	event := ruleEvent(who, action, id)
	event.Details = raw
	return s.recorder.Write(ctx, tx, event)
}

// RecordRuleDenied ghi một lần gọi quy tắc email bị từ chối vì không đủ quyền, bằng giao dịch riêng. id rỗng
// (uuid.Nil) khi việc bị từ chối không nhắm vào một quy tắc. Trả audit.ErrWrite khi không ghi được.
func (s *Store) RecordRuleDenied(ctx context.Context, who Actor, action string, id uuid.UUID) error {
	event := ruleEvent(who, action, id)
	event.Outcome, event.ReasonCode = "failure", "forbidden"
	return s.recorder.Record(ctx, s.db, event)
}

// ruleEvent dựng phần chung của một dòng kiểm toán quy tắc email, mặc định là thành công.
func ruleEvent(who Actor, action string, id uuid.UUID) audit.Event {
	event := audit.Event{
		EventType:  "email_rule",    // Nhóm việc trên quy tắc email.
		ActorType:  "user",          // Chỉ người dùng Web Console thay đổi quy tắc.
		ActorID:    who.ID.String(), // Ai làm.
		ActorIP:    who.IP,          // Từ đâu.
		Action:     action,          // Việc đã làm.
		ObjectType: "email_rule",    // Loại đối tượng.
		Outcome:    "success",       // Giao dịch lỗi thì dòng này cũng bị huỷ.
		RequestID:  who.Request,     // Nối với log của lượt HTTP.
	}
	if id != uuid.Nil {
		event.ObjectID = id.String()
	}
	return event
}
