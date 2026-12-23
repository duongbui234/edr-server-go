package ledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// PresetRule là một luật lọc có nội dung nằm sẵn trong mã: luật mẫu do lệnh seed tạo,
// hoặc luật đi kèm server do dịch vụ tự tạo (LLD 06.16 mục 3.4).
type PresetRule struct {
	ID           uuid.UUID     // Cố định trong mã, để tạo nhiều lần vẫn chỉ có một luật.
	Name         string        // Tên hiện ở danh sách luật và trong cảnh báo.
	Description  string        // Giải thích cho người xử lý cảnh báo.
	Query        string        // Truy vấn pipe. Bên gọi đã kiểm là dịch được.
	EntityFields []string      // Trường tạo nên thực thể, để gộp. Rỗng: gộp theo bản cài.
	Severity     int           // Mức độ OCSF, 2 tới 5. 0: lấy từ sự kiện khớp.
	RiskScore    int           // Điểm rủi ro, 0 tới 100.
	Attacks      []string      // Mã kỹ thuật MITRE ATT&CK.
	Group        time.Duration // Độ dài cửa sổ gộp.
	Cooldown     time.Duration // Khoảng cách tối thiểu giữa hai bản tin của một cảnh báo.
}

// Seed tạo luật mẫu r ở chế độ Bật cảnh báo, chạy mỗi giây. Luật đã có, kể cả khi đang
// tạm dừng, đã sửa hoặc đã xoá, thì giữ nguyên: chạy lại seed không được bật lại thứ
// người dùng đã tắt.
//
// Luật mang nguồn soc như luật tạo trên console, nên sửa và xoá được; created_by là
// 'system' cho biết không người dùng nào tạo nó. trialled_at để NULL: luật chưa từng
// chạy thử, trang Luật phải nói đúng như vậy.
//
// Tham số và giá trị trả như create.
func (l *Ledger) Seed(ctx context.Context, r PresetRule, from time.Time, rec *audit.Recorder) (bool, error) {
	return l.create(ctx, "soc", r, from, rec)
}

// create ghi luật r cùng phiên bản 1 và việc quét đầu tiên trong một giao dịch, nếu
// chưa có luật mang ID đó.
//
// Tham số:
//   - source: nguồn của luật. "system" làm server từ chối sửa; "soc" cho sửa và xoá.
//   - from:   mốc bắt đầu, là mốc an toàn vừa hỏi kho. Sự kiện ghi kho trước đó không
//     được xét, giống lúc người dùng bật một luật.
//   - rec:    ghi bằng chứng tạo luật trong cùng giao dịch.
//
// Trả true khi vừa tạo, false khi luật đã có. Lỗi của PostgreSQL hoặc của kiểm toán
// thì không có gì được ghi.
func (l *Ledger) create(ctx context.Context, source string, r PresetRule, from time.Time, rec *audit.Recorder) (bool, error) {
	attacks, err := json.Marshal(append([]string{}, r.Attacks...)) // Slice nil phải thành [], không phải null.
	if err != nil {
		return false, fmt.Errorf("đóng gói mã ATT&CK: %w", err)
	}
	fields, err := json.Marshal(append([]string{}, r.EntityFields...))
	if err != nil {
		return false, fmt.Errorf("đóng gói trường thực thể: %w", err)
	}
	created := false
	err = l.inTx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `INSERT INTO rule (rule_id, source, name, mode, version) VALUES ($1, $2, $3, 'alert', 1) ON CONFLICT (rule_id) DO NOTHING`, r.ID, source, r.Name)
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
		// Mức độ 0 thành NULL: sổ khớp lấy mức độ từ từng sự kiện.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO rule_version (rule_id, version, language, query, every_seconds, window_seconds, group_by, entity_fields, group_seconds,
			  cooldown_seconds, severity_id, risk_score, attack, description, created_by)
			VALUES ($1, 1, 'pipe', $2, 1, 0, 'entity', ARRAY(SELECT jsonb_array_elements_text($3::jsonb)), $4, $5, nullif($6::integer, 0), $7,
			  ARRAY(SELECT jsonb_array_elements_text($8::jsonb)), $9, 'system')`,
			r.ID, r.Query, string(fields), int64(r.Group/time.Second), int64(r.Cooldown/time.Second), r.Severity, r.RiskScore, string(attacks), r.Description); err != nil {
			return fmt.Errorf("tạo phiên bản luật: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO scan_task (task_id, rule_id, kind, state, scan_from, live_since, version_since)
			VALUES ($1, $2, 'live', 'active', $3, $3, $3)`, uuid.New(), r.ID, from); err != nil {
			return fmt.Errorf("đặt mốc của luật: %w", err)
		}
		created = true
		return rec.Write(ctx, tx, audit.Event{
			EventType:  "rule_change",      // Loại bằng chứng, để lọc mọi thay đổi luật.
			ActorType:  "system",           // Không người dùng nào làm việc này; thiếu thì không phân biệt được với thao tác trên console.
			ActorID:    "detection-engine", // Dịch vụ đã tạo luật.
			Action:     "rule.seed",        // Tách luật server tự tạo khỏi luật do người tạo.
			ObjectType: "rule",             // Đối tượng bị tác động là một luật.
			ObjectID:   r.ID.String(),      // Luật nào; thiếu thì bằng chứng không nối được với luật.
			Outcome:    "success",          // Lỗi thì cả giao dịch huỷ, nên chỉ ghi được lần thành công.
			RequestID:  uuid.New(),         // Không có yêu cầu từ ngoài, nên tự sinh một ID cho lần ghi.
		})
	})
	return created && err == nil, err
}
