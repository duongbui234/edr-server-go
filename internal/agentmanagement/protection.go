package agentmanagement

// Phần ghi của tình trạng lớp bảo vệ (LLD 9.4 phần hai, mục 19 tới 21): làm sạch điều Agent báo trong Status rồi cộng dồn
// vào agent_protection, trong cùng giao dịch với applyStatus. Phần đọc cho trang Máy ở protection_read.go.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Trạng thái của cột agent_protection.state. protectionUnknown không lưu vào cột đó: nó nói Status này không mang trường
// lớp bảo vệ, và câu upsert giữ trạng thái đã biết, chỉ bật cờ blank.
const (
	protectionOn      = "on"
	protectionOff     = "off"
	protectionError   = "error"
	protectionUnknown = "unknown"
)

// protectionReasonOther là lý do server ghi khi tắt hoặc lỗi mà không nói vì sao, hoặc nói bằng giá trị server chưa biết.
const protectionReasonOther = "other"

// protectionReasonNoContent là lý do "chưa có bộ nhận diện nào dùng được": công cụ quét không có dấu hiệu nào để nhận ra
// tệp độc. Máy chưa từng bật vì lý do này được đếm riêng, theo mốc 4 giờ (LLD 9.4 mục 18.3).
const protectionReasonNoContent = "no_content"

// protectionReasons đổi enum của hợp đồng sang cột agent_protection.reason. PROTECTION_REASON_UNSPECIFIED không có ở đây:
// nó nghĩa là "không rõ", và câu upsert tự ghi other khi trạng thái là tắt hoặc lỗi.
var protectionReasons = map[uplink.ProtectionReason]string{
	uplink.ProtectionReason_PROTECTION_REASON_TURNED_OFF:      "turned_off",
	uplink.ProtectionReason_PROTECTION_REASON_SERVICE_STOPPED: "service_stopped",
	uplink.ProtectionReason_PROTECTION_REASON_ENGINE:          "engine",
	uplink.ProtectionReason_PROTECTION_REASON_NO_CONTENT:      protectionReasonNoContent,
	uplink.ProtectionReason_PROTECTION_REASON_DRIVER:          "driver",
}

// protectionDetailRunes là trần của lời giải thích, bằng CHECK của cột agent_protection.detail.
const protectionDetailRunes = 1000

// protectionReport là trường protection của một Status sau khi làm sạch, đúng các giá trị mà câu upsert nhận.
type protectionReport struct {
	state  string         // on, off, error hoặc protectionUnknown.
	reason sql.NullString // Theo protectionReasons; NULL khi Agent không nêu.
	detail sql.NullString // Lời của Agent đã làm sạch; NULL khi trống.
}

// cleanProtection đổi trường protection do Agent gửi sang giá trị lưu được (LLD 9.4 mục 21.3). Agent có thể mới hơn server,
// lỗi, hoặc đã bị chiếm quyền, nên không giá trị nào ở đây được làm hỏng giao dịch của Status: PostgreSQL từ chối một giá
// trị là mất cả Status, gồm tên Máy và số đo hàng đợi trong đó.
//
// Tham số:
//   - in: trường protection nguyên văn; nil khi Status không có nó.
//
// Trả báo cáo sạch, và nhãn các phần phải bỏ (protectionIgnored*) để tăng số đo; nil là không bỏ gì.
func cleanProtection(in *uplink.ProtectionStatus) (protectionReport, []string) {
	if in == nil {
		return protectionReport{state: protectionUnknown}, nil // Agent bản cũ, hoặc vừa khởi động nên chưa biết.
	}
	var ignored []string
	out := protectionReport{}
	switch in.GetState() {
	case uplink.ProtectionState_PROTECTION_STATE_ON:
		out.state = protectionOn
	case uplink.ProtectionState_PROTECTION_STATE_OFF:
		out.state = protectionOff
	case uplink.ProtectionState_PROTECTION_STATE_ERROR:
		out.state = protectionError
	default:
		// Giá trị mặc định của proto3, hoặc của một Agent mới hơn: coi như không gửi trường này.
		return protectionReport{state: protectionUnknown}, []string{protectionIgnoredState}
	}
	if reason := in.GetReason(); reason != uplink.ProtectionReason_PROTECTION_REASON_UNSPECIFIED {
		value, known := protectionReasons[reason]
		if !known {
			value = protectionReasonOther
			ignored = append(ignored, protectionIgnoredReason)
		}
		out.reason = sql.NullString{String: value, Valid: true}
	}
	// Bỏ byte không phải UTF-8 trước, rồi cleanText bỏ ký tự điều khiển (gồm NUL mà PostgreSQL từ chối) và cắt.
	out.detail = cleanText(strings.ToValidUTF8(string(in.GetDetail()), ""), protectionDetailRunes)
	return out, ignored
}

// protectionUpsert là câu ở LLD 9.4 mục 20, chép nguyên: sửa câu này thì sửa cả LLD. Tham số: $1 agent_id; $2 trạng thái;
// $3 lý do; $4 lời của Agent; $5 giờ nhận Status; $6 mã phiên đã nhận nó; $7 server có bản nhận diện để giao cho Máy này
// không. Không trả dòng nào nghĩa là Agent chưa từng báo trường này.
const protectionUpsert = `
-- $1 agent_id; $2 trạng thái: on, off, error, hoặc unknown khi Status không có trường này; $3 lý do; $4 lời của Agent;
-- $5 giờ nhận Status; $6 mã phiên đã nhận nó; $7 server có bản nhận diện để giao cho Máy này không (câu thứ hai), chỉ cần hỏi khi lý do là no_content.
-- Dòng agent đã bị giao dịch này khoá, nên hai Status của một Máy không chạy cùng lúc.
WITH heard AS ( -- Phiên đã thật sự nhận lời này. Giờ nhận sớm hơn lúc phiên mở: Status đã giữ chỗ ở phiên trước rồi phiên này mới gửi nốt, nên coi là một phiên riêng.
  SELECT CASE WHEN (SELECT date_trunc('milliseconds', opened_at) FROM agent_session WHERE session_id = $6::uuid) > $5::timestamptz THEN gen_random_uuid() ELSE $6::uuid END AS sid -- Giờ nhận đã cắt về mili giây.
), old AS ( -- Đầu quãng là Status trước, cuối quãng là Status này. Chưa có dòng thì mọi cột của p là NULL.
  SELECT p.*, heard.sid, extract(epoch FROM $5::timestamptz - p.reported_at) * 1000 AS ms, p.session_id = heard.sid AS same,
    p.counted AND NOT p.blank AS bad, -- Đầu quãng nói đang tắt hoặc lỗi.
    $2 IN ('off', 'error') AND ($3 IS DISTINCT FROM 'no_content' OR COALESCE(p.was_on, false)) AS still -- Cuối quãng nói vậy.
  FROM heard LEFT JOIN agent_protection p ON p.agent_id = $1
), gaps AS (
  SELECT *, (CASE
      WHEN ms <= 0 THEN 0 -- Đồng hồ vừa lùi.
      WHEN same THEN LEAST(ms, 180000) -- Máy vẫn nối, chỉ báo thưa. Tối đa 3 phút, để đồng hồ nhảy không thành báo động.
      WHEN bad AND still THEN ms -- Mất kết nối ở giữa, mà cả hai đầu đều nói đang tắt.
      WHEN bad AND NOT sure THEN 0 -- Một lần báo tắt chưa chắc rồi mất kết nối: thường là tắt máy bình thường.
      WHEN ms <= 180000 THEN ms
      ELSE 0 END)::bigint AS gap,
    CASE WHEN same AND bad_from IS NOT NULL AND (still OR $2 = 'unknown') THEN bad_from WHEN still THEN $5::timestamptz END AS from_now,
    COALESCE(bad AND still AND NOT same, false) AS back -- Vừa nối lại mà vẫn nói tắt. Có thể là lời cũ còn nằm trong hàng đợi của Agent.
  FROM old
), facts AS (
  SELECT *, COALESCE(still AND $5::timestamptz - from_now >= interval '45 seconds', false) AS held FROM gaps -- Phiên này nói tắt đủ 45 giây: không phải lời cũ.
), sums AS (
  SELECT *, COALESCE($2 <> 'on' AND (sure OR held OR back AND away_ms > 0), false) AS sure_now, -- Vế cuối: phiên thứ ba liền nhau nói tắt.
    CASE WHEN blank THEN good_ms WHEN state = 'on' THEN good_ms + gap ELSE 0 END AS good, -- Đầu quãng là "chưa biết" thì không cộng cho bên nào.
    bad_ms + CASE WHEN bad AND NOT back THEN gap ELSE 0 END
      + CASE WHEN back OR held AND sure THEN away_ms ELSE 0 END AS bad_sum, -- Phiên sau nữa vẫn nói tắt, hoặc phiên này đã nói đủ 45 giây: quãng tạm giữ là tắt thật.
    missing_ms + CASE WHEN $7 AND same AND NOT blank AND NOT was_on AND reason = 'no_content' AND $3 = 'no_content' THEN gap ELSE 0 END AS missing_sum
  FROM facts
)
INSERT INTO agent_protection AS p (agent_id, state, blank, reason, detail, state_since, was_on, good_ms, bad_ms, missing_ms, bad_from, sure, away_ms, alerted_at, reported_at, session_id)
SELECT $1, CASE WHEN $2 = 'unknown' THEN state ELSE $2 END, $2 = 'unknown', -- Tin trống không xoá trạng thái đã biết.
  CASE WHEN $2 = 'unknown' THEN reason WHEN $2 IN ('off', 'error') THEN COALESCE($3, 'other') END, -- Đang bật mà kèm lý do thì bỏ lý do, không bỏ cả Status.
  CASE WHEN $2 = 'unknown' THEN detail WHEN $2 IN ('off', 'error') THEN left($4, 1000) END,
  CASE WHEN $2 IN ('unknown', state) THEN state_since ELSE $5 END, COALESCE(was_on, false) OR $2 = 'on', COALESCE(good, 0),
  CASE WHEN good >= 300000 THEN 0 ELSE COALESCE(bad_sum, 0) END, CASE WHEN good >= 300000 THEN 0 ELSE COALESCE(missing_sum, 0) END, -- Bật đủ 5 phút: đợt cũ kết thúc.
  from_now, sure_now, CASE WHEN $2 = 'on' OR held THEN 0 WHEN back THEN gap ELSE COALESCE(away_ms, 0) END,
  CASE WHEN good >= 300000 THEN NULL ELSE alerted_at END, $5, sid -- Chỉ đợt đã kết thúc mới được báo lại.
FROM sums WHERE $2 <> 'unknown' OR agent_id IS NOT NULL -- Agent chưa từng báo trường này: không tạo dòng.
ON CONFLICT (agent_id) DO UPDATE SET
  state = EXCLUDED.state, blank = EXCLUDED.blank, reason = EXCLUDED.reason, detail = EXCLUDED.detail, state_since = EXCLUDED.state_since, was_on = EXCLUDED.was_on,
  good_ms = EXCLUDED.good_ms, bad_ms = EXCLUDED.bad_ms, missing_ms = EXCLUDED.missing_ms, bad_from = EXCLUDED.bad_from, sure = EXCLUDED.sure, away_ms = EXCLUDED.away_ms,
  alerted_at = EXCLUDED.alerted_at, reported_at = EXCLUDED.reported_at, session_id = EXCLUDED.session_id
RETURNING alerted_at IS NULL AND (bad_ms >= 900000 OR missing_ms >= 14400000) AS crossed, -- true: phải cảnh báo, kể cả khi Status này đã báo bật lại.
  (SELECT state FROM sums) AS bad_state, (SELECT reason FROM sums) AS bad_reason, -- Trạng thái của quãng làm đủ giờ, để ghi vào cảnh báo.
  CASE WHEN bad_ms >= 900000 THEN bad_ms ELSE missing_ms END AS lasted_ms`

// protectionContentOffered là câu thứ hai ở LLD 9.4 mục 20: lúc này server có bản nhận diện để giao cho Máy này không. Nó
// dùng nguyên contentTargetJoin (06.20 mục 23.2), nên "có bản để giao" ở đây và trong policy gửi cho Máy là một. Chỉ xét gói
// đang có trong danh mục, không xét nội dung policy rỗng hay không: không có bản nào để giao thì nội dung vẫn mang các lệnh
// rút. $1 là agent_id; dòng agent đó đã bị giao dịch của Status khoá, nên câu luôn trả đúng một dòng.
const protectionContentOffered = `
SELECT cc.version IS NOT NULL FROM agent a` + contentTargetJoin + `
WHERE a.agent_id = $1`

// applyProtection cộng dồn lớp bảo vệ của một bản cài theo một Status vừa được áp (LLD 9.4 mục 20). Chạy trong giao dịch
// của applyStatus, sau khi đã khoá dòng agent và ghi agent_status_report, nên hai Status của một Máy không chạy cùng lúc
// và tin trùng hay cũ không tới đây.
//
// Tham số:
//   - tx:      giao dịch của applyStatus.
//   - status:  Status đã qua ValidateStatus; agent_id, session_id và giờ nhận lấy ở đây.
//   - metrics: đếm phần phải bỏ; nil thì không đếm.
//
// Status làm đợt vừa đủ giờ thì ghi luôn cảnh báo trong giao dịch này (mục 22); câu upsert chỉ trả crossed đúng một lần cho
// mỗi đợt. Lỗi database trả nguyên để cả Status được thử lại.
func applyProtection(ctx context.Context, tx *sql.Tx, status *amv1.AgentStatus, metrics *ProtectionMetrics) error {
	report, ignored := cleanProtection(status.GetStatus().GetProtection())
	for _, what := range ignored {
		metrics.ignore(what)
	}
	// $7 của câu cộng dồn: chỉ Status báo "chưa có bộ nhận diện" mới cần hỏi. Không có bản nào để giao (chưa phát hành, hoặc
	// bản duy nhất đang tạm dừng) thì Máy không thể có bản nào, nên quãng đó không được tính vào 4 giờ (LLD 9.4 Đ19).
	offered := false
	if report.reason.String == protectionReasonNoContent {
		if err := tx.QueryRowContext(ctx, protectionContentOffered, status.GetSession().GetAgentId()).Scan(&offered); err != nil {
			return fmt.Errorf("đọc bộ nhận diện server đang giao cho Máy: %w", err)
		}
	}
	var crossed sql.NullBool
	var state, reason sql.NullString
	var lastedMs sql.NullInt64
	// Giờ nhận, không phải giờ đọc: đọc bù tin tồn vẫn cộng đúng.
	received := time.UnixMilli(status.GetReceivedAtUnixMs())
	err := tx.QueryRowContext(ctx, protectionUpsert,
		status.GetSession().GetAgentId(), report.state, report.reason, report.detail, // agent_id đã qua ValidateStatus.
		received,
		status.GetSession().GetSessionId(),
		offered, // $7: server có bản để giao, điều kiện để đếm 4 giờ của Máy chưa từng có bộ nhận diện.
	).Scan(&crossed, &state, &reason, &lastedMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // Agent chưa từng báo trường này: không tạo dòng.
	}
	if err != nil {
		return fmt.Errorf("cộng dồn lớp bảo vệ: %w", err)
	}
	if !crossed.Bool {
		return nil
	}
	// Trạng thái ghi vào cảnh báo là của quãng làm đủ giờ, kể cả khi Status này đã báo bật lại.
	return raiseProtectionAlert(ctx, tx, protectionDue{
		agentID: status.GetSession().GetAgentId(), at: received,
		state: state.String, reason: reason.String, lastedMs: lastedMs,
	})
}

// forgetRestoredProtection quên đợt đang dở của bản sao vừa nạp (LLD 9.4 mục 20), trong giao dịch tx của command restored.
// Đợt đó đã kết thúc từ lâu: hoặc đã cảnh báo rồi, hoặc Máy đã bật lại. Không quên thì vòng quét thấy Máy im lặng mấy giờ
// và báo ngay một việc không còn thật. Máy nối lại mà vẫn tắt thì đếm từ đầu. Máy đang bật và đợt đã có dấu cảnh báo giữ
// nguyên. Trả lỗi database.
func forgetRestoredProtection(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_protection SET blank = true, sure = false, bad_from = NULL, away_ms = 0, bad_ms = 0, missing_ms = 0
		WHERE state IN ('off', 'error') AND alerted_at IS NULL`); err != nil {
		return fmt.Errorf("quên đợt mất lớp bảo vệ dở dang của bản sao: %w", err)
	}
	return nil
}
