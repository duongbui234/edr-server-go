package agentmanagement

// Phần đọc của tình trạng lớp bảo vệ (LLD 9.4 mục 21.2 và 24). Mọi nơi đọc "lớp bảo vệ của Máy này ra sao" dùng chung
// protectionJoin: trang Máy, bộ lọc, và sau này dashboard và Máy không đạt (ticket 25, 26). Không chỗ nào đọc thẳng cột
// state của agent_protection, vì cột đó còn giữ cả lời mà server không còn tin.

import (
	"database/sql"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
)

// Giá trị của bộ lọc protection_state ngoài on, off, error, unknown: tắt hoặc lỗi.
const protectionNotOn = "not_on"

// protectionJoin nối sau machineConnectionJoin, chép nguyên LLD 9.4 mục 24 (sửa câu này thì sửa cả LLD). Cần sẵn: a là
// agent, presence_clock và state.connection. Cho ra protection.state: on, off, error hoặc unknown.
const protectionJoin = `
	LEFT JOIN agent_protection p ON p.agent_id = a.agent_id
	CROSS JOIN LATERAL (SELECT CASE
	  WHEN p.agent_id IS NULL OR p.blank THEN 'unknown' -- Agent không báo trường này.
	  WHEN state.connection = 'online' AND p.reported_at NOT BETWEEN presence_clock.as_of - presence_clock.silence
	    AND presence_clock.as_of + presence_clock.silence THEN 'unknown' -- Đang nối mà quá 3 phút không báo: không ai biết lúc này ra sao.
	  WHEN state.connection <> 'online' AND p.counted AND NOT p.sure AND p.away_ms = 0 -- Nói tắt chưa đủ 45 giây rồi mất kết nối: thường là tắt máy.
	    THEN CASE WHEN p.was_on THEN 'on' ELSE 'unknown' END -- Giữ trạng thái trước đó. Từng bật thì trước đó là đang bật.
	  ELSE p.state END AS state -- Máy đã mất kết nối thì giữ trạng thái cuối cùng.
	) AS protection`

// machineProtectionColumns theo đúng thứ tự machineProtectionRow đọc. protection.state là trạng thái hiện; phần còn lại là
// lời cuối Agent có báo.
const machineProtectionColumns = `protection.state, p.state, p.reason, p.detail, p.state_since, p.reported_at`

// machineProtectionRow nhận một dòng machineProtectionColumns. Mọi cột của p là NULL khi Agent chưa từng báo.
type machineProtectionRow struct {
	state     string         // Lúc này: on, off, error hoặc unknown.
	lastState sql.NullString // Lần cuối Agent có báo thì nói gì.
	reason    sql.NullString // Của lastState; NULL khi đang bật.
	detail    sql.NullString // Lời của Agent, đã làm sạch lúc ghi; NULL khi đang bật hay không có.
	since     sql.NullTime   // Giờ nhận Status đầu tiên mang lastState.
	reported  sql.NullTime   // Giờ nhận Status gần nhất.
}

// fields trả đích quét, đúng thứ tự machineProtectionColumns.
func (r *machineProtectionRow) fields() []any {
	return []any{&r.state, &r.lastState, &r.reason, &r.detail, &r.since, &r.reported}
}

// proto trả lớp bảo vệ của Máy theo hợp đồng quản trị. Luôn khác nil: Máy chưa từng báo là state unknown, các trường khác
// trống. Máy chỉ còn lịch sử thì clearLiveState bỏ cả khối.
func (r *machineProtectionRow) proto() *am.MachineProtection {
	return &am.MachineProtection{
		State:      r.state,                      // Cột và bộ lọc cùng đọc giá trị này.
		Reason:     r.reason.String,              // turned_off, service_stopped, engine, no_content, driver hoặc other.
		Detail:     r.detail.String,              // Chữ do Máy gửi: trang chỉ hiện như chữ thường.
		Since:      machineTimestamp(r.since),    // Vắng khi chưa từng báo.
		ReportedAt: machineTimestamp(r.reported), // Để trang nói Agent ngừng báo từ lúc nào.
		LastState:  r.lastState.String,           // Khác State khi không còn tin được lời đó.
	}
}
