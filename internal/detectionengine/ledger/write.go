package ledger

// Ghi luật SOC từ trang Luật (06.16 mục 3.2, 6.2, 10): tạo luật Nháp và thêm phiên bản.
// Mỗi thay đổi và bằng chứng kiểm toán của nó nằm trong cùng một giao dịch, nên không
// thể có thay đổi nào mà không biết ai làm.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

var (
	// ErrRuleNotEditable báo luật không phải của SOC. Luật system và vendor chỉ đổi
	// được chế độ; muốn sửa nội dung thì nhân bản thành luật SOC (06.16 mục 3.2).
	ErrRuleNotEditable = errors.New("luật không phải của SOC")
	// ErrRuleChanged báo change_seq đã khác số người sửa đang thấy: người khác vừa đổi
	// luật, ghi tiếp là đè mất thay đổi của họ.
	ErrRuleChanged = errors.New("luật đã được người khác đổi")
)

// Hành động ghi vào cột action của kiểm toán.
const (
	ActionCreate = "rule.create" // Tạo luật SOC.
	ActionUpdate = "rule.update" // Thêm phiên bản.
)

// Author là người làm một thay đổi luật, đã được Identity & Access xác nhận.
type Author struct {
	UserID  uuid.UUID  // Ghi vào rule_version.created_by và kiểm toán.
	IP      netip.Addr // Địa chỉ trình duyệt mà API Gateway thấy, cho kiểm toán.
	Request uuid.UUID  // ID yêu cầu do API Gateway cấp, để nối kiểm toán với log.
	// View là phạm vi nhóm người làm được xem. Số đếm trong phản hồi của lần ghi chỉ
	// tính phần đó, như khi xem. Zero: không nhóm nào.
	View eventread.Scope
}

// auditDetails là phiên bản và chế độ trước, sau thay đổi (06.16 mục 10). Truy vấn nằm
// ở rule_version, không chép vào kiểm toán.
type auditDetails struct {
	VersionBefore uint32 `json:"version_before,omitempty"` // Vắng mặt khi tạo luật.
	VersionAfter  uint32 `json:"version_after"`            // Phiên bản chạy sau thay đổi.
	ModeBefore    string `json:"mode_before,omitempty"`    // Vắng mặt khi tạo luật.
	ModeAfter     string `json:"mode_after"`               // Chế độ sau thay đổi.
	// Chỉ có khi luật được bật mà chưa từng chạy thử, sau khi người dùng xác nhận.
	ConfirmedUntrialled bool `json:"confirmed_untrialled,omitempty"`
}

// event dựng phần chung của một dòng kiểm toán về luật id. id bằng uuid.Nil là chưa có
// luật, ví dụ lần tạo bị từ chối.
func (a Author) event(action string, id uuid.UUID) audit.Event {
	object := ""
	if id != uuid.Nil {
		object = id.String()
	}
	return audit.Event{
		EventType:  "rule_change",     // Nhóm mọi thay đổi luật.
		ActorType:  "user",            // Người dùng Web Console.
		ActorID:    a.UserID.String(), // Ai làm.
		ActorIP:    a.IP,              // Từ đâu.
		Action:     action,            // Tạo hay sửa.
		ObjectType: "rule",            // Đối tượng là một luật.
		ObjectID:   object,            // Luật nào.
		RequestID:  a.Request,         // Yêu cầu nào.
	}
}

// succeeded ghi bằng chứng thay đổi đã làm được bằng tx của chính thay đổi đó.
func (a Author) succeeded(ctx context.Context, tx *sql.Tx, rec *audit.Recorder, action string, id uuid.UUID, details any) error {
	return recordSuccess(ctx, tx, rec, a.event(action, id), details)
}

// recordSuccess hoàn thiện event thành bằng chứng một thay đổi đã làm được (kết quả và
// details) rồi ghi bằng tx. Bên nào cần thêm trường vào dòng kiểm toán, ví dụ lý do
// người làm gõ, thì gọi hàm này thay cho succeeded. Trả lỗi đóng gói JSON hoặc
// audit.ErrWrite.
func recordSuccess(ctx context.Context, tx *sql.Tx, rec *audit.Recorder, event audit.Event, details any) error {
	data, err := json.Marshal(details)
	if err != nil {
		return fmt.Errorf("đóng gói bằng chứng: %w", err)
	}
	event.Outcome, event.Details = "success", data
	return rec.Write(ctx, tx, event)
}

// Refused ghi một lần bị từ chối bằng giao dịch riêng, sau khi thay đổi đã bị huỷ.
//
// Tham số:
//   - rec:    nơi ghi kiểm toán của dịch vụ.
//   - by:     người đã thử.
//   - action: ActionCreate, ActionUpdate hoặc một hành động của ModeAction.
//   - id:     luật bị thử sửa, uuid.Nil khi đang tạo.
//   - reason: mã cố định, ví dụ "forbidden".
//
// Trả audit.ErrWrite khi không ghi được; Recorder đã ghi log và số đo.
func (l *Ledger) Refused(ctx context.Context, rec *audit.Recorder, by Author, action string, id uuid.UUID, reason string) error {
	event := by.event(action, id)
	event.Outcome, event.ReasonCode = "failure", reason
	return rec.Record(ctx, l.db, event)
}

// CreateRule tạo luật SOC ở chế độ Nháp với phiên bản 1. Luật Nháp chưa có việc quét.
//
// Tham số:
//   - rec:  nơi ghi kiểm toán, trong cùng giao dịch.
//   - by:   người tạo.
//   - name: tên luật đã kiểm.
//   - c:    nội dung đã kiểm (checkContent).
//
// Trả luật vừa tạo. Lỗi audit.ErrWrite hoặc lỗi PostgreSQL thì không có gì được lưu.
func (l *Ledger) CreateRule(ctx context.Context, rec *audit.Recorder, by Author, name string, c RuleContent) (RuleStatus, error) {
	id := uuid.New()
	var out RuleStatus
	err := l.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO rule (rule_id, source, name, mode, version) VALUES ($1, 'soc', $2, 'draft', 1)`, id, name); err != nil {
			return fmt.Errorf("tạo luật: %w", err)
		}
		_, err := insertVersions(ctx, tx, by, "", []versionedRule{{ID: id, Name: name, RuleContent: c}})
		if err != nil {
			return err
		}
		if out, err = l.ruleIn(ctx, tx, id, by.View); err != nil {
			return err
		}
		// VersionAfter, ModeAfter vào kiểm toán: luật mới ra đời ở phiên bản và chế độ nào.
		return by.succeeded(ctx, tx, rec, ActionCreate, id, auditDetails{VersionAfter: 1, ModeAfter: out.Mode})
	})
	return out, err
}

// AddVersion thêm phiên bản cho luật SOC id và dùng ngay, giữ nguyên chế độ (06.16 mục
// 3.2, 6.2). Trong cùng giao dịch, việc đang chạy của luật:
//   - đặt version_since bằng mốc hiện tại, để luật đếm coi mọi cửa sổ là chưa trả;
//   - đến hạn ngay, vì chu kỳ cũ có thể còn cả ngày;
//   - xoá số lần lỗi và mã lỗi, vì chúng thuộc về phiên bản cũ.
//
// Khoảng trống đang quét bù của luật cũng đến hạn ngay và xoá số lần lỗi.
//
// Lượt quét đang đọc bằng phiên bản cũ không ghi được gì: change_seq đã đổi.
//
// Tham số:
//   - rec:      nơi ghi kiểm toán, trong cùng giao dịch.
//   - by:       người sửa.
//   - id:       luật cần sửa.
//   - expected: change_seq người sửa đang thấy.
//   - name, c:  tên và nội dung đã kiểm (checkContent).
//
// Trả luật sau khi sửa, hoặc ErrRuleNotFound, ErrRuleNotEditable, ErrRuleChanged,
// một trong ba lỗi trần của caps.go, audit.ErrWrite hay lỗi PostgreSQL. Lỗi nào thì cũng không có gì được lưu.
func (l *Ledger) AddVersion(ctx context.Context, rec *audit.Recorder, by Author, id uuid.UUID, expected int64, name string, c RuleContent) (RuleStatus, error) {
	var out RuleStatus
	err := l.inTx(ctx, func(tx *sql.Tx) error {
		var (
			source, mode string
			current      uint32
			seq          int64
			held         ruleShape // Loại và chu kỳ của phiên bản đang chạy.
		)
		// Sửa một luật đang chạy có thể đổi loại hay chu kỳ, nên trần cũng kiểm ở đây.
		if err := lockCaps(ctx, tx); err != nil {
			return err
		}
		// Khoá dòng luật: người sửa khác phải chờ rồi thấy change_seq mới, và lần ghi kết
		// quả (FOR SHARE) không chen vào giữa. NO KEY để khoá ngoại rule_id vẫn thêm được dòng.
		err := tx.QueryRowContext(ctx, `SELECT r.source, r.mode, r.version, r.change_seq, v.window_seconds, v.every_seconds
			FROM rule r JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version
			WHERE r.rule_id = $1 AND r.deleted_at IS NULL FOR NO KEY UPDATE OF r`, id).
			Scan(&source, &mode, &current, &seq, &held.window, &held.every)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return ErrRuleNotFound
		case err != nil:
			return fmt.Errorf("khoá luật: %w", err)
		case source != "soc":
			return ErrRuleNotEditable
		case seq != expected:
			return ErrRuleChanged
		}
		if mode == "trial" || mode == "alert" { // Luật Nháp và tạm dừng không chiếm chỗ.
			if err := checkCaps(ctx, tx, id, ruleShape{window: c.WindowSeconds, every: c.EverySeconds}, &held); err != nil {
				return err
			}
		}
		added, err := insertVersions(ctx, tx, by, "", []versionedRule{{ID: id, Name: name, RuleContent: c}})
		if err != nil {
			return err
		}
		if err := useVersions(ctx, tx, added); err != nil {
			return err
		}
		if out, err = l.ruleIn(ctx, tx, id, by.View); err != nil {
			return err
		}
		return by.succeeded(ctx, tx, rec, ActionUpdate, id, auditDetails{
			VersionBefore: current, VersionAfter: out.Version, ModeBefore: mode, ModeAfter: out.Mode,
		})
	})
	return out, err
}

// versionedRule là một luật sắp có thêm phiên bản. Tên JSON là tên cột trong insertVersionsSQL; các trường của
// RuleContent giữ tên Go của chúng.
type versionedRule struct {
	ID          uuid.UUID `json:"rule_id"` // Luật nào.
	Name        string    `json:"name"`    // Tên mới của luật. Tên nằm ở bảng rule, không ở phiên bản.
	RuleContent           // Nội dung đã kiểm.
}

// insertVersionsSQL thêm một phiên bản cho mỗi luật của mảng JSON $1, với số kế tiếp của luật đó, rồi trả số vừa dùng.
// $2: người tạo. $3: phiên bản gói mang nội dung tới, NULL khi SOC tạo.
//
// Cách gộp theo nội dung: mỗi sự kiện một cảnh báo là 'event', còn lại 'entity'. NULLIF: mức độ 0 của hợp đồng là "lấy
// từ sự kiện", database ghi NULL.
const insertVersionsSQL = `
WITH added AS (
  INSERT INTO rule_version (rule_id, version, language, query, every_seconds, window_seconds, group_by, entity_fields,
    group_seconds, cooldown_seconds, severity_id, risk_score, attack, description, created_by, package_version)
  SELECT n.rule_id, coalesce((SELECT max(v.version) FROM rule_version v WHERE v.rule_id = n.rule_id), 0) + 1, 'pipe',
    n."Query", n."EverySeconds", n."WindowSeconds", CASE WHEN n."AlertPerEvent" THEN 'event' ELSE 'entity' END,
    coalesce(n."EntityFields", '{}'), n."GroupSeconds", n."CooldownSeconds", NULLIF(n."SeverityID", 0), n."RiskScore",
    coalesce(n."Attack", '{}'), n."Description", $2, $3
  FROM jsonb_to_recordset($1::jsonb) AS n(rule_id uuid, "Query" text, "Description" text, "EverySeconds" integer,
    "WindowSeconds" integer, "AlertPerEvent" boolean, "EntityFields" text[], "GroupSeconds" integer,
    "CooldownSeconds" integer, "SeverityID" integer, "RiskScore" integer, "Attack" text[])
  RETURNING rule_id, version)
SELECT rule_id, version FROM added`

// addedVersion là phiên bản sắp chạy của một luật. Tên JSON là tên cột trong useVersions.
type addedVersion struct {
	ID      uuid.UUID `json:"rule_id"` // Luật nào.
	Name    string    `json:"name"`    // Tên mới.
	Version uint32    `json:"version"` // Số phiên bản vừa thêm.
}

// insertVersions thêm một phiên bản cho mỗi luật trong rules bằng một câu, để gói 2.000 luật không thành 2.000 lượt đi
// về. Không đổi phiên bản đang chạy, nên không lượt quét nào phải chờ; việc đó là của useVersions.
//
// Tham số:
//   - by:             người tạo, ghi vào created_by.
//   - packageVersion: phiên bản gói mang nội dung tới; rỗng khi SOC tạo.
//   - rules:          mỗi luật một nội dung đã kiểm. Dòng rule của chúng đã có. Rỗng thì không làm gì.
//
// Trả số phiên bản vừa thêm của từng luật, hoặc lỗi PostgreSQL.
func insertVersions(ctx context.Context, tx *sql.Tx, by Author, packageVersion string, rules []versionedRule) ([]addedVersion, error) {
	if len(rules) == 0 {
		return nil, nil
	}
	data, err := json.Marshal(rules)
	if err != nil {
		return nil, fmt.Errorf("đóng gói nội dung luật: %w", err)
	}
	names := make(map[uuid.UUID]string, len(rules)) // Câu SQL không trả tên vì bảng phiên bản không có cột đó.
	for _, r := range rules {
		names[r.ID] = r.Name
	}
	var added []addedVersion
	if err := each(ctx, tx, func(rows *sql.Rows) error {
		var v addedVersion
		if err := rows.Scan(&v.ID, &v.Version); err != nil {
			return err
		}
		v.Name = names[v.ID]
		added = append(added, v)
		return nil
	}, insertVersionsSQL, string(data), by.UserID.String(), sql.NullString{String: packageVersion, Valid: packageVersion != ""}); err != nil {
		return nil, fmt.Errorf("tạo phiên bản luật: %w", err)
	}
	return added, nil
}

// useVersions cho các luật dùng ngay phiên bản vừa thêm, và đặt lại việc quét của chúng (06.16 mục 6.2, xem AddVersion).
// Bên gọi đã khoá các dòng rule. Thứ tự khoá rule rồi scan_task, cùng thứ tự với lockLot, nên không khoá chéo.
//
// Trả lỗi PostgreSQL.
func useVersions(ctx context.Context, tx *sql.Tx, versions []addedVersion) error {
	if len(versions) == 0 {
		return nil
	}
	data, err := json.Marshal(versions)
	if err != nil {
		return fmt.Errorf("đóng gói phiên bản luật: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE rule r SET name = n.name, version = n.version, change_seq = r.change_seq + 1
		FROM jsonb_to_recordset($1::jsonb) AS n(rule_id uuid, name text, version integer) WHERE r.rule_id = n.rule_id`, string(data)); err != nil {
		return fmt.Errorf("đổi phiên bản đang chạy: %w", err)
	}
	ids := make([]string, len(versions))
	for i, v := range versions {
		ids[i] = v.ID.String()
	}
	if _, err := tx.ExecContext(ctx, `UPDATE scan_task SET version_since = scan_from, next_run_at = clock_timestamp(),
		failures = 0, last_error = NULL WHERE rule_id = ANY($1::uuid[]) AND kind = 'live'`, ids); err != nil {
		return fmt.Errorf("đặt lại việc quét của luật: %w", err)
	}
	// Khoảng trống đang quét bù dùng phiên bản mới ngay. Khoảng lỗi có thể đang hẹn tới một giờ sau, và người vừa sửa luật
	// lỗi không nên chờ tới lúc đó (mục 7).
	if _, err := tx.ExecContext(ctx, `UPDATE scan_task SET next_run_at = clock_timestamp(), failures = 0, last_error = NULL
		WHERE rule_id = ANY($1::uuid[]) AND kind = 'gap' AND state = 'active'`, ids); err != nil {
		return fmt.Errorf("đặt lại khoảng trống của luật: %w", err)
	}
	return nil
}

// ruleIn đọc luật id trong tx, để phản hồi mang đúng trạng thái mà giao dịch vừa ghi.
// viewer giới hạn số khớp như ở Rules.
func (l *Ledger) ruleIn(ctx context.Context, tx *sql.Tx, id uuid.UUID, viewer eventread.Scope) (RuleStatus, error) {
	// Valid: chỉ đọc đúng luật này.
	found, err := l.rules(ctx, tx, uuid.NullUUID{UUID: id, Valid: true}, viewer)
	if err != nil {
		return RuleStatus{}, err
	}
	if len(found) == 0 {
		return RuleStatus{}, ErrRuleNotFound
	}
	return found[0], nil
}
