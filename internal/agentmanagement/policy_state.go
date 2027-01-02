package agentmanagement

import (
	"fmt"
	"slices"
	"strings"

	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// policySource nói policy đích của một mục nằm ở đâu, bằng các mảnh SQL. Đây là định nghĩa duy nhất; đường gửi policy
// dựng câu từ sendSources, mọi trang đếm trạng thái dựng từ policySources, nên không nơi nào quên một mục.
//
// Hai danh sách khác nhau ở đúng phiên bản Agent đích: nó được gửi như mọi mục, nhưng không tính vào trạng thái policy
// chung, vì tiến độ nâng cấp là chuyện khác với "Agent đã nhận đích" (06.21 mục 4.3).
type policySource struct {
	section   string // Tên mục trong agent_policy.
	alias     string // Phần đuôi của hai bí danh bảng: t_<alias> là policy đích, p_<alias> là báo cáo của Agent.
	join      string // Phép nối bảng policy đích vào bản cài a; a có agent_id, group_id.
	digest    string // SHA-256 của nội dung; NULL khi nhóm thiếu dòng, tức server chưa biết Agent phải dùng gì.
	changedAt string // Lúc nội dung đổi gần nhất; NULL khi thiếu dòng.
	overLimit string // true khi nhóm vượt trần nên dòng còn là bản cũ (LLD 9.4 mục 4.4).
	content   string // Nội dung; NULL với hai danh sách, vì nó nằm ở agent_policy_content.
}

// policySources là bốn mục của một Máy tính vào trạng thái áp dụng (LLD 9.4 mục 4.3), theo thứ tự hiện trên trang.
var policySources = []policySource{
	{
		section: contract.PolicySectionScanSchedule, alias: "schedule",
		join:   `LEFT JOIN agent_group_policy_target t_schedule ON t_schedule.group_id = a.group_id AND t_schedule.section = 'scan_schedule'`,
		digest: `t_schedule.digest`, changedAt: `t_schedule.changed_at`, overLimit: `false`, content: `t_schedule.content`,
	},
	listSource(contract.PolicySectionScanExclusions, "exclusions"),
	listSource(contract.PolicySectionAppBlocks, "blocks"),
	{
		// Bản cài chưa từng có ngoại lệ thì không có dòng, và được coi là danh sách trống chứ không bỏ qua: sau khi khôi
		// phục database về trước ngoại lệ đầu tiên, Agent còn giữ ngoại lệ mà không ai thấy.
		section: contract.PolicySectionFileExceptions, alias: "exceptions",
		join:   `LEFT JOIN agent_exception_target t_exceptions ON t_exceptions.agent_id = a.agent_id`,
		digest: `COALESCE(t_exceptions.digest, sha256(''))`, changedAt: `COALESCE(t_exceptions.changed_at, a.enrolled_at)`,
		overLimit: `false`, content: `COALESCE(t_exceptions.content, '')`,
	},
}

// listSource là policySource của một danh sách đặt theo nhóm.
func listSource(section, alias string) policySource {
	table := "t_" + alias
	return policySource{
		section: section, alias: alias,
		join:   `LEFT JOIN agent_group_list_target ` + table + ` ON ` + table + `.group_id = a.group_id AND ` + table + `.section = '` + section + `'`,
		digest: table + `.digest`, changedAt: table + `.changed_at`, overLimit: `COALESCE(` + table + `.over_limit, false)`, content: `NULL::bytea`,
	}
}

// sendSources là mọi mục server gửi xuống Agent: bốn mục trên, phiên bản Agent đích và bộ nhận diện mã độc.
var sendSources = append(slices.Clone(policySources), policySource{
	// Nội dung khác nhau theo từng bản cài, ghép bởi agentVersionJoin; a cần thêm enrolled_at, group_changed_at.
	section: contract.PolicySectionAgentVersion, alias: "version",
	join: agentVersionJoin,
	// Agent khai mục này mà bản đang chạy không phải ba số thì không so được, nên không gửi (06.21 mục 4.3).
	digest:    `CASE WHEN a.agent_version ~ ` + versionPattern + ` THEN sha256(vw.content) END`,
	changedAt: `NULL::timestamptz`, overLimit: `false`, content: `vw.content`,
}, policySource{
	// Do việc phát hành quyết, không đặt trong policy của nhóm. Luôn có nội dung: không có bản nào để giao thì vẫn gửi các lệnh rút.
	section: contract.PolicySectionContent, alias: "content",
	join:      contentTargetJoin,
	digest:    `sha256(cwant.content)`,
	changedAt: `NULL::timestamptz`, overLimit: `false`, content: `cwant.content`,
})

// eachSource ghép một mảnh SQL của từng mục tính trạng thái, cách nhau bằng sep.
func eachSource(sep string, part func(policySource) string) string {
	return joinSources(policySources, sep, part)
}

// joinSources ghép một mảnh SQL của từng mục trong sources, cách nhau bằng sep.
func joinSources(sources []policySource, sep string, part func(policySource) string) string {
	parts := make([]string, len(sources))
	for i, source := range sources {
		parts[i] = part(source)
	}
	return strings.Join(parts, sep)
}

// targetsOf nối mỗi bản cài a (bảng agent, đứng trước nó, có thêm enrolled_at) với policy đích ở mọi mục trong sources,
// mỗi mục một dòng, và báo cáo gần nhất của Agent về mục đó. Cho ra:
//   - pt: section, digest, changed_at, over_limit, content, nghĩa như policySource;
//   - ap: dòng agent_policy, mọi cột NULL khi Agent chưa từng khai mục.
func targetsOf(sources []policySource) string {
	return joinSources(sources, "", func(s policySource) string { return "\n\t" + s.join }) + `
	CROSS JOIN LATERAL (VALUES ` + joinSources(sources, ", ", func(s policySource) string {
		return `('` + s.section + `'::text, ` + s.digest + `, ` + s.changedAt + `, ` + s.overLimit + `, ` + s.content + `)`
	}) + `) AS pt(section, digest, changed_at, over_limit, content)
	LEFT JOIN agent_policy ap ON ap.agent_id = a.agent_id AND ap.section = pt.section`
}

// policyTargets là targetsOf trên bốn mục tính trạng thái: ngăn chi tiết Máy, thời gian áp và số mục lỗi.
var policyTargets = targetsOf(policySources)

// sendTargets là targetsOf trên mọi mục gửi được: mở phiên, đối chiếu phiên và lấy policy.
var sendTargets = targetsOf(sendSources)

// sectionState là biểu thức SQL cho trạng thái áp dụng của một mục (contract.Policy*); câu dùng nó cần s là phiên hiện
// hành của Agent. Xét từ trên xuống:
//   - nhóm thiếu dòng hoặc vượt trần: Máy chưa theo policy thật, nên không được nói là đã áp;
//   - Agent chưa hỗ trợ một danh sách đang trống thì không có gì để theo (Đ8). Lịch quét giữ cách tính của Đợt 2.
//
// Tham số là biểu thức SQL: section là tên mục, digest và overLimit như ở policySource, report là bí danh của dòng
// agent_policy.
func sectionState(section, digest, overLimit, report string) string {
	return `CASE
		WHEN s.session_id IS NULL OR ` + digest + ` IS NULL OR ` + overLimit + ` THEN 'pending'
		WHEN ` + report + `.supported AND ` + report + `.applied_digest = ` + digest + ` THEN 'applied'
		WHEN NOT COALESCE(` + report + `.supported, false) THEN
			CASE WHEN ` + section + ` <> 'scan_schedule' AND ` + digest + ` = sha256('') THEN 'applied' ELSE 'unsupported' END
		WHEN ` + report + `.failed_digest = ` + digest + ` THEN 'failed'
		ELSE 'pending' END`
}

// policySectionState là sectionState trên các dòng của policyTargets.
var policySectionState = sectionState("pt.section", "pt.digest", "pt.over_limit", "ap")

// machinePolicyJoin tính trạng thái áp dụng policy của từng Máy (LLD 9.3 mục 21, LLD 9.4 mục 4.3). Dùng chung cho danh
// sách và chi tiết Máy, trang Nhóm và số đo, để ba nơi không đếm khác nhau. Trạng thái không lưu ở đâu: đổi policy
// xong là câu này trả kết quả đúng ngay.
//
// Nối sau machineConnectionJoin, nên cần sẵn: a là agent (có group_id, group_changed_at, enrolled_at), s là phiên hiện
// hành, state.connection. Cho ra ps.policy_state (contract.Policy*), là mục xấu nhất trong bốn mục, và pl.policy_slow.
//
// waiting_since là mốc của mục chờ lâu nhất. Lấy mục mới nhất thì Máy kẹt mà mục khác vừa đổi sẽ không bao giờ bị tính
// là chậm.
//
// Mỗi mục là một phép nối phẳng thay vì gộp các dòng của policyTargets: gộp thì PostgreSQL phải lặp từng Máy, và với
// 10.000 Máy nó còn dịch câu sang mã máy trước khi chạy, có lần mất 5 giây cho một trang.
var machinePolicyJoin = eachSource("", func(s policySource) string {
	return "\n\t" + s.join + "\n\tLEFT JOIN agent_policy p_" + s.alias + ` ON p_` + s.alias + `.agent_id = a.agent_id AND p_` + s.alias + `.section = '` + s.section + `'`
}) + `
	CROSS JOIN LATERAL (SELECT ` + eachSource(", ", func(s policySource) string {
	return sectionState(`'`+s.section+`'`, s.digest, s.overLimit, "p_"+s.alias) + ` AS ` + s.alias
}) + `) AS section_state
	CROSS JOIN LATERAL (
		SELECT CASE WHEN 'failed' IN (` + everyState + `) THEN 'failed'
		            WHEN 'pending' IN (` + everyState + `) THEN 'pending'
		            WHEN 'unsupported' IN (` + everyState + `) THEN 'unsupported'
		            ELSE 'applied' END AS policy_state,
		       LEAST(` + eachSource(", ", func(s policySource) string { // LEAST bỏ qua NULL.
	return `CASE WHEN section_state.` + s.alias + ` = 'pending' THEN ` + s.changedAt + ` END`
}) + `) AS waiting_since
	) AS ps
	CROSS JOIN LATERAL (SELECT ` + policySlow("ps.policy_state", "ps.waiting_since") + ` AS policy_slow) AS pl`

// everyState liệt kê trạng thái của bốn mục trong machinePolicyJoin.
var everyState = eachSource(", ", func(s policySource) string { return "section_state." + s.alias })

// policySlow là biểu thức SQL "chậm": đang chờ và online liền contract.PolicySlowAfter từ mốc muộn nhất trong ba mốc mà
// vẫn chưa áp. Bốn mốc giờ đều do PostgreSQL ghi nên so thẳng được, không cần dung sai.
//
// Tham số:
//   - policyState: cột giữ trạng thái áp dụng, của cả Máy hoặc của một mục.
//   - since:       cột giữ lúc policy đích đổi; NULL khi thiếu dòng, khi đó chỉ tính theo hai mốc kia.
func policySlow(policyState, since string) string {
	return `COALESCE(` + policyState + ` = 'pending' AND state.connection = 'online'
		AND statement_timestamp() > GREATEST(` + since + `, a.group_changed_at, s.opened_at) + ` + policySlowAfter + `, false)`
}

// policySlowAfter là contract.PolicySlowAfter viết thành interval của PostgreSQL.
var policySlowAfter = fmt.Sprintf(`interval '%d seconds'`, int(contract.PolicySlowAfter.Seconds()))
