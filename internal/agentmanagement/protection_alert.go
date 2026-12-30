package agentmanagement

// Cảnh báo về lớp bảo vệ (LLD 9.4 mục 22): ghi quyết định vào bảng chờ gửi agent_protection_alert, và dựng câu chữ của nó.
// Quyết định tới từ hai nơi: một Status làm đợt đủ giờ (protection.go), và vòng quét Máy im lặng (protection_sweep.go).
// Việc gửi ở protection_outbox.go.

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// protectionDue là một bản cài vừa phải cảnh báo.
type protectionDue struct {
	agentID string    // Bản cài.
	at      time.Time // Lúc đủ giờ: giờ nhận của Status làm đủ giờ, hoặc giờ của vòng quét khi Máy im lặng.
	state   string    // off hoặc error: trạng thái của quãng làm đủ giờ.
	reason  string    // Lý do của quãng đó.
	// lastedMs: đã tắt hoặc lỗi bao lâu. Không có khi Máy im lặng: số đã cộng có thể gồm cả lúc Máy không nối, nên cảnh báo
	// không nêu số phút nào.
	lastedMs sql.NullInt64
}

// protectionAlertAlone ghi một cảnh báo riêng của một bản cài và đánh dấu đợt đã cảnh báo, để đợt này không báo lần hai.
// Nhóm và tên Máy được chép ngay lúc này, vì đó là điều quyết định ai được xem cảnh báo. Cảnh báo riêng tự nó là một lô
// (batch_id), nên vòng gửi lấy được ngay. Ép kiểu từng tham số: trong danh sách SELECT, PostgreSQL không suy kiểu tham số
// từ cột đích của INSERT.
const protectionAlertAlone = `
WITH marked AS (
  UPDATE agent_protection SET alerted_at = $2::timestamptz WHERE agent_id = $1
)
INSERT INTO agent_protection_alert (agent_id, machine_id, group_id, hostname, state, reason, bad_ms, occurred_at, batch_id)
SELECT agent_id, machine_id, group_id, hostname, $3::text, $4::text, $5::bigint, $2::timestamptz, gen_random_uuid()
FROM agent WHERE agent_id = $1`

// raiseProtectionAlert ghi cảnh báo cho due trong giao dịch tx của quyết định: hoặc cả dấu "đã cảnh báo" lẫn dòng chờ gửi,
// hoặc không gì cả. Bên gọi phải đang khoá dòng agent của bản cài.
//
// Trả lỗi khi ghi hỏng hoặc không có hồ sơ Agent; bên gọi phải rollback cả giao dịch, nếu không đợt bị đánh dấu mà không
// ai được báo.
func raiseProtectionAlert(ctx context.Context, tx *sql.Tx, due protectionDue) error {
	res, err := tx.ExecContext(ctx, protectionAlertAlone, due.agentID, due.at, due.state, due.reason, due.lastedMs)
	if err != nil {
		return fmt.Errorf("ghi cảnh báo lớp bảo vệ: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("đếm dòng cảnh báo lớp bảo vệ: %w", err)
	} else if n != 1 {
		return fmt.Errorf("không thấy hồ sơ Agent %s để ghi cảnh báo lớp bảo vệ", due.agentID)
	}
	return nil
}

// protectionReasonTexts là chữ của cột reason trong mô tả cảnh báo, cùng chữ với trang Máy (web/console/src/machines).
var protectionReasonTexts = map[string]string{
	"turned_off":      "tắt trong phần cài đặt",
	"service_stopped": "dịch vụ quét dừng",
	"engine":          "công cụ quét báo lỗi",
	"no_content":      "chưa có bộ nhận diện nào dùng được",
	"driver":          "driver không nạp được",
	"other":           "không rõ lý do",
}

// protectionText dựng phần riêng của mô tả cho một cảnh báo riêng (LLD 9.4 mục 22.2). Chỉ dùng các giá trị cố định của
// server: lời Agent tự viết (cột detail) không bao giờ vào đây, vì mô tả đi tiếp ra email và SIEM.
//
// Tham số:
//   - state:    off hoặc error.
//   - reason:   giá trị của cột reason.
//   - lastedMs: đã bao lâu; không có khi Máy im lặng.
//
// Trả câu dữ kiện, và câu việc cần làm khi khác câu mặc định của luật (rỗng là dùng câu mặc định).
func protectionText(state, reason string, lastedMs sql.NullInt64) (facts, action string) {
	head := "Bị tắt"
	if state == protectionError {
		head = "Lỗi"
	}
	why, known := protectionReasonTexts[reason]
	if !known {
		why = protectionReasonTexts[protectionReasonOther] // Dòng do bản mới hơn ghi, rồi lùi phiên bản.
	}
	if !lastedMs.Valid {
		return fmt.Sprintf("%s: %s. Agent báo vậy rồi mất liên lạc.", head, why),
			alertcontract.ProtectionOffAction + " Hỏi người đang giữ Máy."
	}
	return fmt.Sprintf("%s: %s. Đã %s không được bảo vệ.", head, why, protectionLasted(lastedMs.Int64)), ""
}

// protectionLasted viết một khoảng cho câu dữ kiện: dưới hai giờ thì theo phút, từ đó theo giờ. Làm tròn xuống, để câu
// không nói quá điều server đã đếm.
func protectionLasted(ms int64) string {
	minutes := time.Duration(ms) * time.Millisecond / time.Minute
	if minutes < 120 {
		return fmt.Sprintf("%d phút", minutes)
	}
	return fmt.Sprintf("%d giờ", minutes/60)
}
