package agentmanagement

// Cảnh báo về lớp bảo vệ (LLD 9.4 mục 22): ghi quyết định vào bảng chờ gửi agent_protection_alert, và dựng câu chữ của nó.
// Quyết định tới từ hai nơi: một Status làm đợt đủ giờ (protection.go), và vòng quét Máy im lặng (protection_sweep.go).
// Việc gửi ở protection_outbox.go.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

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

// protectionBurstLock cho mỗi lúc một bản cài được xét gộp (LLD 9.4 mục 22.1), tới hết giao dịch. Không có khoá này thì hai
// kết nối cùng thấy chưa đủ 21 Máy, hoặc cùng mở một đợt. Lấy sau khi đã khoá dòng agent, và phần giữ khoá không chờ dòng
// agent nào khác ở chế độ xung khắc, nên không khoá chéo được.
const protectionBurstLock = `SELECT pg_advisory_xact_lock(hashtextextended('agent_protection_burst', 0))`

// protectionAlert là câu ở LLD 9.4 mục 22.1, chép nguyên: sửa câu này thì sửa cả LLD. Ghi cảnh báo của một bản cài, quyết
// định nó đứng riêng hay vào một đợt chung, và đánh dấu đợt của Máy đã cảnh báo để không báo lần hai. Nhóm và tên Máy được
// chép ngay lúc này, vì đó là điều quyết định ai được xem cảnh báo. Trả burst_id (NULL là cảnh báo riêng); không trả dòng
// nào nghĩa là không có hồ sơ Agent.
const protectionAlert = `
-- $1 agent_id của Máy phải cảnh báo; $2 giờ nhận của Status đó, không phải giờ hiện tại: lúc đọc bù thì hai giờ cách xa nhau;
-- $3 trạng thái, $4 lý do, $5 số mili giây đã mất lớp bảo vệ, NULL khi Máy im lặng (mục 20.1).
WITH me AS (
  SELECT agent_id, machine_id, group_id, hostname FROM agent WHERE agent_id = $1
), recent AS ( -- Đã có cảnh báo trong một giờ qua. Xa hơn 10 phút ở tương lai là của lúc đồng hồ chạy nhanh.
  SELECT machine_id FROM agent_protection_alert WHERE occurred_at > $2::timestamptz - interval '1 hour' AND occurred_at <= $2::timestamptz + interval '10 minutes'
  LIMIT 300 -- Chỉ cần biết có quá 20 Máy không. Một Máy có vài dòng mỗi giờ là cùng, nên 300 dòng luôn đủ thấy 21 Máy.
), near AS ( -- Chưa cảnh báo nhưng còn không quá 10 phút nữa là tới lượt. Tính trước để 21 Máy tắt cùng lúc ra đúng một cảnh báo.
  SELECT a.machine_id FROM agent_protection p JOIN agent a USING (agent_id)
  WHERE p.alerted_at IS NULL AND p.state IN ('off', 'error') AND a.lifecycle IN ('active', 'lost') AND (
    p.counted AND (p.sure OR p.away_ms > 0 AND p.reported_at <= $2::timestamptz - interval '3 minutes') -- Cùng điều kiện với vòng quét, không thì Máy tắt nguồn tối qua bị đếm vào sáng nay.
      AND (NOT p.blank OR p.reported_at <= $2::timestamptz - interval '3 minutes') -- Đang nối mà không báo trường này thì chưa ai biết nó còn tắt không.
      AND p.bad_ms + p.away_ms + extract(epoch FROM $2::timestamptz - p.reported_at) * 1000 >= 300000
    OR p.missing_ms >= 13800000 AND p.reported_at > $2::timestamptz - interval '3 minutes') -- Thiếu bộ nhận diện từ lúc cài: chỉ đếm lúc còn nối.
  LIMIT 21
), crowd AS ( -- Quá 20 Máy trong một giờ (Q28). Đếm theo Máy: cài lại Agent vẫn là một Máy.
  SELECT count(*) > 20 AS yes FROM (SELECT machine_id FROM recent UNION SELECT machine_id FROM near UNION SELECT machine_id FROM me) m
), joined AS ( -- Đợt đang nhận Máy: mở chưa quá một giờ. Không đủ đông thì không vào, dù đợt vừa mới có.
  SELECT b.burst_id FROM agent_protection_burst b CROSS JOIN crowd
  WHERE crowd.yes AND b.started_at > $2::timestamptz - interval '1 hour' AND b.started_at <= $2::timestamptz + interval '10 minutes'
  ORDER BY b.started_at DESC LIMIT 1
), made AS (
  INSERT INTO agent_protection_burst (started_at) SELECT $2 FROM crowd WHERE yes AND NOT EXISTS (SELECT 1 FROM joined) RETURNING burst_id
), target AS (
  SELECT burst_id FROM joined UNION ALL SELECT burst_id FROM made
), earlier AS ( -- Máy đã có cảnh báo riêng trong giờ qua cũng vào danh sách của cảnh báo chung (Q41).
  INSERT INTO agent_protection_alert (agent_id, machine_id, group_id, hostname, state, reason, bad_ms, burst_id, occurred_at)
  SELECT DISTINCT ON (r.machine_id) r.agent_id, r.machine_id, r.group_id, r.hostname, r.state, r.reason, r.bad_ms, target.burst_id, r.occurred_at -- Giữ giờ của Máy đó. Ghi giờ này thì nó bị đếm thêm một giờ nữa, và kéo Máy lẻ sau đó vào đợt.
  FROM agent_protection_alert r CROSS JOIN target
  WHERE r.burst_id IS NULL AND r.occurred_at > $2::timestamptz - interval '1 hour' AND r.occurred_at <= $2::timestamptz + interval '10 minutes'
    AND r.machine_id <> (SELECT machine_id FROM me)
    AND NOT EXISTS (SELECT 1 FROM agent_protection_alert x WHERE x.burst_id = target.burst_id AND x.machine_id = r.machine_id)
  ORDER BY r.machine_id, r.occurred_at DESC
), marked AS (
  UPDATE agent_protection SET alerted_at = $2 WHERE agent_id = $1
)
INSERT INTO agent_protection_alert (agent_id, machine_id, group_id, hostname, state, reason, bad_ms, burst_id, occurred_at, batch_id)
SELECT me.agent_id, me.machine_id, me.group_id, me.hostname, $3::text, $4::text, $5::bigint, target.burst_id, $2, -- Ép kiểu: PostgreSQL không suy kiểu tham số từ cột đích của INSERT.
       CASE WHEN target.burst_id IS NULL THEN gen_random_uuid() END -- Cảnh báo riêng: tự nó là một lô, gửi ngay.
FROM me LEFT JOIN target ON true
RETURNING burst_id`

// raiseProtectionAlert ghi cảnh báo cho due trong giao dịch tx của quyết định: hoặc cả dấu "đã cảnh báo" lẫn dòng chờ gửi,
// hoặc không gì cả. Bên gọi phải đang khoá dòng agent của bản cài. Khi tổng số Máy trong một giờ quá 20 thì Máy này vào
// đợt chung thay vì có cảnh báo riêng (mục 22.1).
//
// Trả lỗi khi ghi hỏng hoặc không có hồ sơ Agent; bên gọi phải rollback cả giao dịch, nếu không đợt bị đánh dấu mà không
// ai được báo.
func raiseProtectionAlert(ctx context.Context, tx *sql.Tx, due protectionDue) error {
	// Câu riêng, không gộp vào câu dưới: câu dưới phải chụp dữ liệu sau khi đã có khoá, mới thấy những gì bên giữ khoá
	// trước vừa commit.
	if _, err := tx.ExecContext(ctx, protectionBurstLock); err != nil {
		return fmt.Errorf("khoá xét gộp cảnh báo lớp bảo vệ: %w", err)
	}
	var burst uuid.NullUUID // Chỉ để biết câu lệnh đã ghi dòng cảnh báo.
	err := tx.QueryRowContext(ctx, protectionAlert, due.agentID, due.at, due.state, due.reason, due.lastedMs).Scan(&burst)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("không thấy hồ sơ Agent %s để ghi cảnh báo lớp bảo vệ", due.agentID)
	}
	if err != nil {
		return fmt.Errorf("ghi cảnh báo lớp bảo vệ: %w", err)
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

// protectionNoContentAction là câu "việc cần làm" khi lý do là chưa có bộ nhận diện (LLD 9.4 mục 22.2). Câu mặc định của
// luật bảo tìm người đã tắt và xem cảnh báo can thiệp; ở đây việc cần biết là Máy có tải được bộ nhận diện không.
const protectionNoContentAction = "Mở trang Máy, xem phần Bộ nhận diện để biết Máy có tải được không."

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
	facts = fmt.Sprintf("%s: %s. Đã %s không được bảo vệ.", head, why, protectionLasted(lastedMs.Int64))
	if reason == protectionReasonNoContent { // Cả mốc 4 giờ của Máy chưa từng có, lẫn mốc 15 phút của Máy có rồi mất.
		return facts, protectionNoContentAction
	}
	return facts, ""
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

// protectionManyText dựng câu dữ kiện của cảnh báo chung (LLD 9.4 mục 22.2): số Máy của bản tin này, rồi số Máy theo từng
// trạng thái và lý do, đông nhất đứng trước. Đếm theo Máy: một Máy có hai dòng (cài lại, hoặc bật lại rồi tắt tiếp) lấy
// dòng sau cùng. Như cảnh báo riêng, chỉ dùng các giá trị cố định của server, không chép lời Agent.
//
// Tham số:
//   - batch: các dòng của một lô, sắp theo giờ đủ 15 phút; không rỗng.
func protectionManyText(batch []protectionRow) string {
	latest := make(map[uuid.UUID]string, len(batch)) // Máy → cụm chữ của dòng sau cùng.
	for _, r := range batch {
		latest[r.machineID] = protectionManyPart(r.state, r.reason)
	}
	counts := map[string]int{} // Cụm chữ → số Máy.
	for _, part := range latest {
		counts[part]++
	}
	parts := make([]string, 0, len(counts))
	for part := range counts {
		parts = append(parts, part)
	}
	// Đông trước; bằng nhau thì theo chữ, để gửi lại một lô ra đúng câu cũ.
	slices.SortFunc(parts, func(a, b string) int {
		if counts[a] != counts[b] {
			return counts[b] - counts[a]
		}
		return strings.Compare(a, b)
	})
	for i, part := range parts {
		parts[i] = fmt.Sprintf("%d %s", counts[part], part)
	}
	return fmt.Sprintf("Bản tin đầu có %d Máy: %s.", len(latest), strings.Join(parts, ", "))
}

// protectionManyPart là cụm chữ đứng sau số Máy trong câu dữ kiện chung, ví dụ "lỗi vì driver không nạp được" hay "bị tắt
// trong phần cài đặt".
//
// Tham số: state là off hoặc error; reason là giá trị của cột reason.
func protectionManyPart(state, reason string) string {
	head := "bị tắt"
	if state == protectionError {
		head = "lỗi"
	}
	why, known := protectionReasonTexts[reason]
	switch {
	case !known || reason == protectionReasonOther: // "không rõ lý do" không đi sau chữ "vì".
		return head + " " + protectionReasonTexts[protectionReasonOther]
	case state == protectionOff && reason == "turned_off": // "bị tắt trong phần cài đặt", không lặp chữ "tắt".
		return "bị " + why
	default:
		return head + " vì " + why
	}
}
