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
		if err := insertVersion(ctx, tx, id, 1, by, c); err != nil {
			return err
		}
		var err error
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
		var next uint32
		if err := tx.QueryRowContext(ctx, `SELECT max(version) + 1 FROM rule_version WHERE rule_id = $1`, id).Scan(&next); err != nil {
			return fmt.Errorf("tìm số phiên bản kế tiếp: %w", err)
		}
		if err := insertVersion(ctx, tx, id, next, by, c); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE rule SET name = $2, version = $3, change_seq = change_seq + 1 WHERE rule_id = $1`, id, name, next); err != nil {
			return fmt.Errorf("đổi phiên bản đang chạy: %w", err)
		}
		// Thứ tự khoá rule rồi scan_task, cùng thứ tự với lockLot, nên không khoá chéo.
		if _, err := tx.ExecContext(ctx, `UPDATE scan_task SET version_since = scan_from, next_run_at = clock_timestamp(),
			failures = 0, last_error = NULL WHERE rule_id = $1 AND kind = 'live'`, id); err != nil {
			return fmt.Errorf("đặt lại việc quét của luật: %w", err)
		}
		// Khoảng trống đang quét bù dùng phiên bản mới ngay. Khoảng lỗi có thể đang hẹn tới
		// một giờ sau, và người vừa sửa luật lỗi không nên chờ tới lúc đó (mục 7).
		if _, err := tx.ExecContext(ctx, `UPDATE scan_task SET next_run_at = clock_timestamp(), failures = 0, last_error = NULL
			WHERE rule_id = $1 AND kind = 'gap' AND state = 'active'`, id); err != nil {
			return fmt.Errorf("đặt lại khoảng trống của luật: %w", err)
		}
		if out, err = l.ruleIn(ctx, tx, id, by.View); err != nil {
			return err
		}
		return by.succeeded(ctx, tx, rec, ActionUpdate, id, auditDetails{
			VersionBefore: current, VersionAfter: next, ModeBefore: mode, ModeAfter: out.Mode,
		})
	})
	return out, err
}

// insertVersion thêm phiên bản version của luật id. Cách gộp theo nội dung: mỗi sự kiện
// một cảnh báo là 'event', còn lại 'entity'.
func insertVersion(ctx context.Context, tx *sql.Tx, id uuid.UUID, version uint32, by Author, c RuleContent) error {
	fields, err := json.Marshal(append([]string{}, c.EntityFields...)) // Không bao giờ là null: PostgreSQL không tách được null thành mảng.
	if err != nil {
		return fmt.Errorf("đóng gói trường thực thể: %w", err)
	}
	attack, err := json.Marshal(append([]string{}, c.Attack...))
	if err != nil {
		return fmt.Errorf("đóng gói mã ATT&CK: %w", err)
	}
	groupBy := "entity"
	if c.AlertPerEvent {
		groupBy = "event"
	}
	// NULLIF: mức độ 0 của hợp đồng là "lấy từ sự kiện", database ghi NULL.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO rule_version (rule_id, version, language, query, every_seconds, window_seconds, group_by, entity_fields,
		  group_seconds, cooldown_seconds, severity_id, risk_score, attack, description, created_by)
		VALUES ($1, $2, 'pipe', $3, $4, $5, $6, ARRAY(SELECT jsonb_array_elements_text($7::jsonb)),
		  $8, $9, NULLIF($10::integer, 0), $11, ARRAY(SELECT jsonb_array_elements_text($12::jsonb)), $13, $14)`,
		id, version, c.Query, c.EverySeconds, c.WindowSeconds, groupBy, string(fields),
		c.GroupSeconds, c.CooldownSeconds, c.SeverityID, c.RiskScore, string(attack), c.Description, by.UserID.String()); err != nil {
		return fmt.Errorf("tạo phiên bản luật: %w", err)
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
