package agentmanagement

import (
	"fmt"

	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// machinePolicyJoin tính trạng thái áp dụng policy của từng Máy (LLD 9.3 mục 21). Dùng chung cho danh sách và
// chi tiết Máy, trang Nhóm và số đo, để ba nơi không đếm khác nhau. Trạng thái không lưu ở đâu: đổi policy
// xong là câu này trả kết quả đúng ngay.
//
// Nối sau machineConnectionJoin, nên cần sẵn: a là agent (có group_id, group_changed_at), s là phiên hiện
// hành, state.connection. Cho ra ps.policy_state (contract.Policy*) và pl.policy_slow.
//
// LEFT JOIN ở cả hai bảng: thiếu dòng policy đích thì Máy hiện Đang chờ, không biến mất khỏi danh sách.
// Bốn mốc giờ của phép tính chậm đều do PostgreSQL ghi nên so thẳng được, không cần dung sai.
//
// Từ Đợt 3 có nhiều mục: khi đó trạng thái chung của Máy là mục xấu nhất.
var machinePolicyJoin = `
	LEFT JOIN agent_group_policy_target pt ON pt.group_id = a.group_id AND pt.section = 'scan_schedule'
	LEFT JOIN agent_policy ap ON ap.agent_id = a.agent_id AND ap.section = 'scan_schedule'
	CROSS JOIN LATERAL (
		SELECT CASE
		         WHEN s.session_id IS NULL THEN 'pending'
		         WHEN NOT COALESCE(ap.supported, false) THEN 'unsupported'
		         WHEN ap.applied_digest = pt.digest THEN 'applied'
		         WHEN ap.failed_digest = pt.digest THEN 'failed'
		         ELSE 'pending'
		       END AS policy_state
	) AS ps
	CROSS JOIN LATERAL (
		SELECT COALESCE(ps.policy_state = 'pending' AND state.connection = 'online'
		         AND statement_timestamp() > GREATEST(pt.changed_at, a.group_changed_at, s.opened_at) + ` + policySlowAfter + `, false) AS policy_slow
	) AS pl`

// policySlowAfter là contract.PolicySlowAfter viết thành interval của PostgreSQL.
var policySlowAfter = fmt.Sprintf(`interval '%d seconds'`, int(contract.PolicySlowAfter.Seconds()))
