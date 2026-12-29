package ledger

// Danh sách IoC của một nguồn tin (06.17 mục 20, 21): nhận trọn nội dung Integration Service giao, so với danh sách
// đang có trong một giao dịch, ghi phần khác và giao việc đối chiếu lùi cho giá trị mới có hiệu lực; và xoá danh sách
// khi nguồn bị xoá. Phần quyết giữ gì, thêm gì, gỡ gì là hàm thuần ở iocplan.go.
//
// Mọi thao tác ở đây mở đầu bằng khoá dòng luật "Đối chiếu IoC" như các thao tác danh sách khác (ioc.go), nên thu hồi,
// loại trừ, nhập tệp và lần giao xếp hàng với nhau.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// Hành động kiểm toán trên danh sách nguồn (06.17 mục 25.3).
const (
	ActionIocSourceApply  = "ioc.source_apply"  // Một lần giao làm đổi thứ được đối chiếu, hay đổi việc có giữ phần gỡ.
	ActionIocSourceDelete = "ioc.source_delete" // Xoá danh sách của một nguồn.
)

// Người làm khi vòng kéo tự giao, không có ai bấm.
const sourceSystemActor = "integration-service"

// Tên ghi vào cột imported_by_name của danh sách nguồn, để trang IoC có chữ mà hiện.
const sourceImporterName = "integration-service"

var (
	// ErrIocListFromSource báo danh sách thuộc một nguồn tin: không nhập đè hay xoá từ trang IoC được (06.17 mục 21.6).
	ErrIocListFromSource = errors.New("danh sách IoC của một nguồn tin")
	// ErrIocSourceDeleted báo nguồn của lần giao đã bị xoá.
	ErrIocSourceDeleted = errors.New("nguồn IoC đã bị xoá")
	// ErrIocListNameTaken báo một danh sách khác đã mang tên nguồn.
	ErrIocListNameTaken = errors.New("đã có danh sách IoC mang tên này")
)

// SystemSourceActor là người làm của một lần giao do vòng kéo: hệ thống, không phải người dùng. request nối bản ghi
// kiểm toán với lượt chạy ở Integration Service.
func SystemSourceActor(request uuid.UUID) audit.Event {
	return audit.Event{ActorType: "system", ActorID: sourceSystemActor, RequestID: request}
}

// UserSourceActor là người làm khi một Administrator xác nhận hay xoá nguồn từ Console.
func UserSourceActor(by Author) audit.Event {
	return audit.Event{ActorType: "user", ActorID: by.UserID.String(), ActorIP: by.IP, RequestID: by.Request}
}

// OperatorSourceActor là người vận hành chạy lệnh ioc-source ở máy chủ; id do tiến trình lấy từ hệ điều hành.
func OperatorSourceActor(id string) audit.Event {
	return audit.Event{ActorType: "operator", ActorID: id, RequestID: uuid.New()}
}

// sourceListEvent điền phần riêng của một thao tác trên danh sách nguồn vào actor.
func sourceListEvent(actor audit.Event, action string, list uuid.UUID) audit.Event {
	actor.EventType, actor.ObjectType, actor.Action = "ioc_change", "ioc_list", action
	if list != uuid.Nil {
		actor.ObjectID = list.String()
	}
	return actor
}

// SourceDelivery là một lần giao đã kiểm xong ở server.
type SourceDelivery struct {
	Source      uuid.UUID   // ID nguồn ở Integration Service.
	Name        string      // Tên nguồn, cũng là tên danh sách.
	Max         int         // Trần khai của nguồn.
	Values      []SourceIoc // Trọn nội dung, value không trùng.
	Accept      int         // accept_removal_up_to.
	RestoreOnly bool        // Lượt giao lại để khôi phục.
}

// SourceApplied là kết quả một lần giao, trả cho Integration Service (06.17 mục 25.1).
type SourceApplied struct {
	ListID      uuid.UUID // Danh sách của nguồn; uuid.Nil khi lượt restore_only rỗng gặp nguồn chưa có danh sách.
	Held        bool      // Danh sách đang bị giữ.
	Current     int       // Giá trị đang đối chiếu trước lần giao.
	WouldRemove int       // Giá trị đang đối chiếu mà lần giao làm mất.
	InList      int       // Giá trị còn hạn của danh sách sau lần giao.
	Added       int       // Dòng mới.
	Removed     int       // Dòng bị xoá.
	Dropped     int       // Giá trị còn hạn không vào được vì hết chỗ.
	ScanID      uuid.UUID // Việc đối chiếu lùi; uuid.Nil khi không có giá trị mới có hiệu lực.
}

// iocSourceDetails là bằng chứng kiểm toán của một lần giao. Không chép giá trị IoC: số đếm đủ để biết đã đổi bao nhiêu.
type iocSourceDetails struct {
	Source      string `json:"source_id"`
	List        string `json:"list"`
	Delivered   int    `json:"delivered"`      // Số giá trị được giao.
	Accept      int    `json:"accept_removal"` // Số đã đồng ý cho mất; 0 với lượt thường.
	RestoreOnly bool   `json:"restore_only,omitempty"`
	Held        bool   `json:"held"`
	Current     int    `json:"current"`
	WouldRemove int    `json:"would_remove"`
	Added       int    `json:"added"`
	Removed     int    `json:"removed"`
	Dropped     int    `json:"dropped"`
}

// Các câu lệnh của một lần giao (06.17 mục 21.5).
const (
	// Dòng đang có của danh sách $1, kèm hai điều kế hoạch cần biết về mỗi dòng.
	sourceRowsSQL = `SELECT e.value, e.kind, e.severity_id, e.description, e.expires_at, e.source_version,
  e.revoked_at IS NOT NULL,
  EXISTS (SELECT 1 FROM ioc_exclusion AS x WHERE x.value = e.value),
  e.expires_at > now()
FROM ioc_entry AS e WHERE e.list_id = $1`

	// Chỗ đã bị chiếm. $1: danh sách của nguồn này. Số đầu là dòng của nguồn khác (cho cap); số sau là |O|, giá trị
	// khác nhau đang được đối chiếu ở danh sách khác.
	sourceTakenSQL = `SELECT
  (SELECT count(*) FROM ioc_entry AS e JOIN ioc_list AS l USING (list_id)
    WHERE l.source_id IS NOT NULL AND e.list_id IS DISTINCT FROM $1 AND e.expires_at > now()),
  (SELECT count(DISTINCT e.value) FROM ioc_entry AS e
    WHERE e.list_id IS DISTINCT FROM $1 AND e.revoked_at IS NULL AND e.expires_at > now()
      AND NOT EXISTS (SELECT 1 FROM ioc_exclusion AS x WHERE x.value = e.value))`

	// Giá trị nào trong $1 đang được đối chiếu, hỏi TRƯỚC khi ghi để biết cái nào là mới. elsewhere: có ở danh sách
	// khác $2.
	sourceMatchedSQL = `SELECT e.value, bool_or(e.list_id IS DISTINCT FROM $2) FROM ioc_entry AS e
WHERE e.value = ANY($1::text[]) AND e.revoked_at IS NULL AND e.expires_at > now()
  AND NOT EXISTS (SELECT 1 FROM ioc_exclusion AS x WHERE x.value = e.value)
GROUP BY e.value`

	// Ghi phần thêm và sửa. Dấu thu hồi lấy từ trí nhớ, nên giá trị từng bị bỏ rồi quay lại vẫn là đã thu hồi.
	sourceUpsertSQL = `INSERT INTO ioc_entry (list_id, value, kind, severity_id, description, expires_at, source_version,
                       revoked_at, revoked_by, revoke_reason)
SELECT $1, i.value, i.kind, i.severity_id, i.description, i.expires_at, i.version,
       m.revoked_at, m.revoked_by, m.revoke_reason
FROM unnest($2::text[], $3::text[], $4::smallint[], $5::text[], $6::timestamptz[], $7::timestamptz[])
       AS i(value, kind, severity_id, description, expires_at, version)
LEFT JOIN ioc_source_revocation AS m ON m.list_id = $1 AND m.value = i.value
ON CONFLICT (list_id, value) DO UPDATE SET
  kind = EXCLUDED.kind, severity_id = EXCLUDED.severity_id, description = EXCLUDED.description,
  expires_at = EXCLUDED.expires_at, source_version = EXCLUDED.source_version,
  revoked_at = EXCLUDED.revoked_at, revoked_by = EXCLUDED.revoked_by, revoke_reason = EXCLUDED.revoke_reason
RETURNING value,
  revoked_at IS NULL AND expires_at > now()
    AND NOT EXISTS (SELECT 1 FROM ioc_exclusion AS x WHERE x.value = ioc_entry.value)`

	// Lần giao bị giữ: dòng để nguyên mà bản giao vẫn nhắc tới. Ghi phiên bản và dấu thu hồi theo trí nhớ, không đụng
	// hạn. $2 giá trị[], $3 phiên bản[].
	sourceTouchSQL = `UPDATE ioc_entry AS e SET source_version = i.version,
  revoked_at = m.revoked_at, revoked_by = m.revoked_by, revoke_reason = m.revoke_reason
FROM unnest($2::text[], $3::timestamptz[]) AS i(value, version)
LEFT JOIN ioc_source_revocation AS m ON m.list_id = $1 AND m.value = i.value
WHERE e.list_id = $1 AND e.value = i.value
  AND (e.source_version IS DISTINCT FROM i.version OR e.revoked_at IS DISTINCT FROM m.revoked_at)
RETURNING e.value,
  e.revoked_at IS NULL AND e.expires_at > now()
    AND NOT EXISTS (SELECT 1 FROM ioc_exclusion AS x WHERE x.value = e.value)`
)

// ApplySourceIocList nhận trọn nội dung của một nguồn (06.17 mục 21.1).
//
// Tham số:
//   - ctx:   huỷ thì không có gì được ghi.
//   - rec:   nơi ghi kiểm toán, trong cùng giao dịch.
//   - actor: người làm (SystemSourceActor hay UserSourceActor).
//   - d:     nội dung đã kiểm; bên gọi đã loại giá trị trùng.
//
// Trả ErrIocNotReady, ErrIocSourceDeleted, ErrIocListNameTaken, audit.ErrWrite hoặc lỗi PostgreSQL; lỗi nào thì danh
// sách giữ nguyên.
func (l *Ledger) ApplySourceIocList(ctx context.Context, rec *audit.Recorder, actor audit.Event, d SourceDelivery) (SourceApplied, error) {
	var out SourceApplied
	err := l.inTx(ctx, func(tx *sql.Tx) error {
		out = SourceApplied{} // Giao dịch chạy lại thì không giữ kết quả của lần trước.
		if err := lockIocRule(ctx, tx); err != nil {
			return err
		}
		var deleted bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ioc_source_tombstone WHERE source_id = $1)`, d.Source).Scan(&deleted); err != nil {
			return fmt.Errorf("xem nguồn đã xoá chưa: %w", err)
		}
		if deleted {
			return ErrIocSourceDeleted
		}
		list, created, renamed, held, err := sourceList(ctx, tx, d)
		if err != nil {
			return err
		}
		if list == uuid.Nil {
			return nil // Lượt restore_only rỗng gặp nguồn chưa có danh sách: không có gì để làm.
		}
		out.ListID = list
		plan, matched, err := planFromStore(ctx, tx, list, held, d)
		if err != nil {
			return err
		}
		out.Held, out.Current, out.WouldRemove = plan.Held, plan.Current, plan.Lost
		out.Added, out.Removed, out.Dropped = plan.Added, len(plan.Delete), plan.Dropped
		fresh, err := writeSourcePlan(ctx, tx, list, plan, matched)
		if err != nil {
			return err
		}
		if out.ScanID, err = addRetro(ctx, tx, fresh); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE ioc_list SET held = $2 WHERE list_id = $1 AND held IS DISTINCT FROM $2`,
			list, plan.Held); err != nil {
			return fmt.Errorf("ghi trạng thái giữ của danh sách: %w", err)
		}
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM ioc_entry WHERE list_id = $1 AND expires_at > now()`, list).Scan(&out.InList); err != nil {
			return fmt.Errorf("đếm giá trị còn hạn của danh sách: %w", err)
		}
		// Không đổi thứ được đối chiếu thì không tăng phiên bản: lượt quét đang chạy không bị bỏ. Phần gỡ bắt đầu hay thôi
		// bị giữ vẫn ghi kiểm toán, dù không dòng nào đổi: đó là lúc một người phải xem nguồn.
		changed := plan.Changed || created || renamed
		if !changed && plan.Held == held {
			return nil
		}
		if changed {
			if !created {
				if _, err := tx.ExecContext(ctx, `UPDATE ioc_list SET revision = revision + 1, imported_at = now() WHERE list_id = $1`, list); err != nil {
					return fmt.Errorf("tăng phiên bản danh sách nguồn: %w", err)
				}
			}
			if err := bumpIocRule(ctx, tx); err != nil {
				return err
			}
		}
		return recordSuccess(ctx, tx, rec, sourceListEvent(actor, ActionIocSourceApply, list), iocSourceDetails{
			Source: d.Source.String(), List: d.Name, Delivered: len(d.Values), Accept: d.Accept, RestoreOnly: d.RestoreOnly,
			Held: out.Held, Current: out.Current, WouldRemove: out.WouldRemove,
			Added: out.Added, Removed: out.Removed, Dropped: out.Dropped,
		})
	})
	if err != nil {
		return SourceApplied{}, err
	}
	return out, nil
}

// sourceList tìm hay tạo danh sách của nguồn d.Source và đổi tên theo tên nguồn (06.17 mục 21.1 bước 3). Trả ID, việc
// vừa tạo, việc vừa đổi tên, và cờ giữ hiện có. Lượt restore_only rỗng không tạo hay đổi tên gì, và trả uuid.Nil khi
// chưa có danh sách: bản chép rỗng không nói được điều gì về nguồn. Trả ErrIocListNameTaken hoặc lỗi PostgreSQL.
func sourceList(ctx context.Context, tx *sql.Tx, d SourceDelivery) (list uuid.UUID, created, renamed, held bool, err error) {
	var name string
	err = tx.QueryRowContext(ctx, `SELECT list_id, name, held FROM ioc_list WHERE source_id = $1`, d.Source).Scan(&list, &name, &held)
	found := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, false, false, false, fmt.Errorf("tìm danh sách của nguồn: %w", err)
	}
	if d.RestoreOnly && len(d.Values) == 0 {
		return list, false, false, held, nil // list là uuid.Nil khi không tìm thấy.
	}
	if found && name == d.Name {
		return list, false, false, held, nil
	}
	var taken bool
	// Khoá luật đã xếp hàng mọi thao tác tạo danh sách, nên câu hỏi này không bị lần khác chen giữa.
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ioc_list WHERE lower(name) = lower($1) AND list_id IS DISTINCT FROM $2)`,
		d.Name, uuid.NullUUID{UUID: list, Valid: found}).Scan(&taken); err != nil {
		return uuid.Nil, false, false, false, fmt.Errorf("xem tên danh sách đã dùng chưa: %w", err)
	}
	if taken {
		return uuid.Nil, false, false, false, ErrIocListNameTaken
	}
	if found {
		if _, err := tx.ExecContext(ctx, `UPDATE ioc_list SET name = $2 WHERE list_id = $1`, list, d.Name); err != nil {
			return uuid.Nil, false, false, false, fmt.Errorf("đổi tên danh sách nguồn: %w", err)
		}
		return list, false, true, held, nil
	}
	list = uuid.New()
	// Cột của tệp điền giá trị giữ chỗ để bản cũ vẫn đọc được khi lùi phiên bản (06.17 mục 20).
	if _, err := tx.ExecContext(ctx, `INSERT INTO ioc_list (list_id, name, revision, file_name, file_sha256, imported_by, imported_by_name, source_id)
		VALUES ($1, $2, 1, '', $3, $4, $5, $6)`, list, d.Name, make([]byte, 32), uuid.Nil, sourceImporterName, d.Source); err != nil {
		return uuid.Nil, false, false, false, fmt.Errorf("tạo danh sách của nguồn: %w", err)
	}
	return list, true, false, false, nil
}

// planFromStore đọc mọi điều kế hoạch cần trong giao dịch, xoá trí nhớ thu hồi của giá trị được phát hành lại và tính
// kế hoạch ghi (06.17 mục 21.1 bước 4 tới 6). Trả kế hoạch và tập giá trị đang được đối chiếu TRƯỚC khi ghi, để biết
// cái nào là mới.
func planFromStore(ctx context.Context, tx *sql.Tx, list uuid.UUID, held bool, d SourceDelivery) (sourcePlan, map[string]bool, error) {
	in := sourcePlanInput{
		Delivered: d.Values, Held: held, RestoreOnly: d.RestoreOnly, Accept: d.Accept,
		Elsewhere: map[string]bool{}, Excluded: map[string]bool{}, Remembered: map[string]bool{},
	}
	if err := tx.QueryRowContext(ctx, `SELECT now()`).Scan(&in.Now); err != nil {
		return sourcePlan{}, nil, fmt.Errorf("đọc giờ của giao dịch: %w", err)
	}
	if err := each(ctx, tx, func(rows *sql.Rows) error {
		var (
			row     sourceRow
			version sql.NullTime
		)
		if err := rows.Scan(&row.Value, &row.Kind, &row.Severity, &row.Description, &row.ExpiresAt, &version,
			&row.Revoked, &row.Excluded, &row.Unexpired); err != nil {
			return err
		}
		row.Version = version.Time // NULL thành zero.
		in.Rows = append(in.Rows, row)
		return nil
	}, sourceRowsSQL, list); err != nil {
		return sourcePlan{}, nil, fmt.Errorf("đọc dòng của danh sách nguồn: %w", err)
	}
	var otherRows int
	if err := tx.QueryRowContext(ctx, sourceTakenSQL, list).Scan(&otherRows, &in.ElsewhereTotal); err != nil {
		return sourcePlan{}, nil, fmt.Errorf("đếm chỗ đã chiếm: %w", err)
	}
	in.Cap = sourceCap(d.Max, otherRows)

	delivered := make([]string, len(d.Values))
	for i, v := range d.Values {
		delivered[i] = v.Value
	}
	all := slices.Clone(delivered)
	for _, row := range in.Rows {
		if row.matched() {
			all = append(all, row.Value)
		}
	}
	matched := map[string]bool{}
	if err := each(ctx, tx, func(rows *sql.Rows) error {
		var (
			value     string
			elsewhere bool
		)
		if err := rows.Scan(&value, &elsewhere); err != nil {
			return err
		}
		matched[value] = true
		if elsewhere {
			in.Elsewhere[value] = true
		}
		return nil
	}, sourceMatchedSQL, all, list); err != nil {
		return sourcePlan{}, nil, fmt.Errorf("đọc giá trị đang được đối chiếu: %w", err)
	}
	if err := each(ctx, tx, func(rows *sql.Rows) error {
		var value string
		if err := rows.Scan(&value); err != nil {
			return err
		}
		in.Excluded[value] = true
		return nil
	}, `SELECT value FROM ioc_exclusion WHERE value = ANY($1::text[])`, delivered); err != nil {
		return sourcePlan{}, nil, fmt.Errorf("đọc loại trừ: %w", err)
	}

	memory := map[string]time.Time{}
	if err := each(ctx, tx, func(rows *sql.Rows) error {
		var (
			value   string
			version time.Time
		)
		if err := rows.Scan(&value, &version); err != nil {
			return err
		}
		memory[value] = version
		return nil
	}, `SELECT value, revoked_version FROM ioc_source_revocation WHERE list_id = $1`, list); err != nil {
		return sourcePlan{}, nil, fmt.Errorf("đọc trí nhớ thu hồi: %w", err)
	}
	forgotten := forgottenRevocations(d.Values, memory, d.RestoreOnly)
	if len(forgotten) > 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM ioc_source_revocation WHERE list_id = $1 AND value = ANY($2::text[])`,
			list, forgotten); err != nil {
			return sourcePlan{}, nil, fmt.Errorf("quên lần thu hồi của giá trị được phát hành lại: %w", err)
		}
		for _, value := range forgotten {
			delete(memory, value)
		}
	}
	for value := range memory {
		in.Remembered[value] = true
	}
	return planSourceApply(in), matched, nil
}

// writeSourcePlan ghi phần xoá, phần thêm sửa và phần chỉ đổi phiên bản của plan vào danh sách list. Trả các giá trị
// MỚI được đối chiếu: dòng vừa ghi đang có hiệu lực mà trước đó (matched) thì không, ở bất kỳ danh sách nào.
func writeSourcePlan(ctx context.Context, tx *sql.Tx, list uuid.UUID, plan sourcePlan, matched map[string]bool) ([]string, error) {
	if len(plan.Delete) > 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM ioc_entry WHERE list_id = $1 AND value = ANY($2::text[])`, list, plan.Delete); err != nil {
			return nil, fmt.Errorf("gỡ giá trị nguồn đã bỏ: %w", err)
		}
	}
	var fresh []string
	collect := func(rows *sql.Rows) error {
		var (
			value  string
			active bool
		)
		if err := rows.Scan(&value, &active); err != nil {
			return err
		}
		if active && !matched[value] {
			fresh = append(fresh, value)
		}
		return nil
	}
	if n := len(plan.Write); n > 0 {
		values, kinds, descriptions := make([]string, n), make([]string, n), make([]string, n)
		severities, expires, versions := make([]int16, n), make([]time.Time, n), make([]time.Time, n)
		for i, v := range plan.Write {
			values[i], kinds[i], descriptions[i] = v.Value, v.Kind, v.Description
			expires[i], versions[i] = v.ExpiresAt, v.Version
			severities[i] = int16(v.Severity) //nolint:gosec // 2 tới 5, server đã kiểm và bảng có CHECK.
		}
		if err := each(ctx, tx, collect, sourceUpsertSQL, list, values, kinds, severities, descriptions, expires, versions); err != nil {
			return nil, fmt.Errorf("ghi giá trị của nguồn: %w", err)
		}
	}
	if n := len(plan.Touch); n > 0 {
		values, versions := make([]string, n), make([]time.Time, n)
		for i, v := range plan.Touch {
			values[i], versions[i] = v.Value, v.Version
		}
		if err := each(ctx, tx, collect, sourceTouchSQL, list, values, versions); err != nil {
			return nil, fmt.Errorf("ghi phiên bản của giá trị đang giữ: %w", err)
		}
	}
	slices.Sort(fresh) // Thứ tự cố định cho việc đối chiếu lùi.
	return fresh, nil
}

// iocSourceDeleteDetails là bằng chứng kiểm toán của việc xoá danh sách nguồn.
type iocSourceDeleteDetails struct {
	Source  string `json:"source_id"`
	List    string `json:"list"`
	Entries int    `json:"entries"` // Số dòng đã xoá.
}

// DeleteSourceIocList xoá danh sách của nguồn source và để lại bia mộ, để lần giao tới muộn của nguồn đã xoá bị từ chối
// (06.17 mục 21.5). Gọi lại không ghi gì.
//
// Tham số:
//   - rec:    nơi ghi kiểm toán.
//   - actor:  người xoá.
//   - source: ID nguồn.
//
// Trả số dòng đã xoá. Trả ErrIocNotReady, audit.ErrWrite hoặc lỗi PostgreSQL.
func (l *Ledger) DeleteSourceIocList(ctx context.Context, rec *audit.Recorder, actor audit.Event, source uuid.UUID) (int, error) {
	removed := 0
	err := l.inTx(ctx, func(tx *sql.Tx) error {
		removed = 0
		if err := lockIocRule(ctx, tx); err != nil {
			return err
		}
		var (
			list uuid.UUID
			name string
		)
		err := tx.QueryRowContext(ctx, `SELECT list_id, name FROM ioc_list WHERE source_id = $1`, source).Scan(&list, &name)
		found := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("tìm danh sách của nguồn: %w", err)
		}
		if found {
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM ioc_entry WHERE list_id = $1`, list).Scan(&removed); err != nil {
				return fmt.Errorf("đếm dòng sắp xoá: %w", err)
			}
		}
		// ioc_entry và trí nhớ thu hồi đi theo nhờ ON DELETE CASCADE.
		if _, err := tx.ExecContext(ctx, `WITH stone AS (INSERT INTO ioc_source_tombstone (source_id) VALUES ($1) ON CONFLICT DO NOTHING)
			DELETE FROM ioc_list WHERE source_id = $1`, source); err != nil {
			return fmt.Errorf("xoá danh sách của nguồn: %w", err)
		}
		if !found {
			return nil // Chưa giao lần nào, hay đã xoá: không có thứ gì được đối chiếu đổi.
		}
		if err := bumpIocRule(ctx, tx); err != nil {
			return err
		}
		return recordSuccess(ctx, tx, rec, sourceListEvent(actor, ActionIocSourceDelete, list),
			iocSourceDeleteDetails{Source: source.String(), List: name, Entries: removed})
	})
	if err != nil {
		return 0, err
	}
	return removed, nil
}

// SourceList là một danh sách nguồn cho lệnh ioc-source list (06.17 mục 21.7).
type SourceList struct {
	Source  uuid.UUID // ID nguồn ở Integration Service; khoá để gỡ danh sách.
	Name    string    // Tên danh sách, là tên nguồn lúc giao gần nhất.
	Entries int       // Số dòng, kể cả hết hạn.
}

// SourceLists trả mọi danh sách nguồn theo tên. Trả lỗi PostgreSQL.
func (l *Ledger) SourceLists(ctx context.Context) ([]SourceList, error) {
	var out []SourceList
	err := each(ctx, l.db, func(rows *sql.Rows) error {
		var item SourceList
		if err := rows.Scan(&item.Source, &item.Name, &item.Entries); err != nil {
			return err
		}
		out = append(out, item)
		return nil
	}, `SELECT l.source_id, l.name, count(e.value) FROM ioc_list AS l LEFT JOIN ioc_entry AS e USING (list_id)
		WHERE l.source_id IS NOT NULL GROUP BY l.list_id ORDER BY lower(l.name)`)
	if err != nil {
		return nil, fmt.Errorf("đọc danh sách của nguồn: %w", err)
	}
	return out, nil
}
