package agentmanagement

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// machinePresenceClock gắn cùng một mốc và hai ngưỡng cho toàn bộ truy vấn.
const machinePresenceClock = `WITH presence_clock AS (
	SELECT $1::timestamptz AS as_of, make_interval(secs => $2) AS silence,
	       make_interval(secs => $3) AS lost_after
)`

// machineConnectionJoin cấp cùng phép chiếu cho bộ lọc, bảng và ngăn chi tiết.
// Mốc offline lấy lần đầu mất kết nối vì im lặng, ngắt, hết hạn hoặc thu hồi.
// Không đóng phiên khi chỉ quá hạn, để bản gộp hợp lệ còn có thể phục hồi.
const machineConnectionJoin = `
	LEFT JOIN agent_session s ON s.agent_id = a.agent_id AND s.is_current
	LEFT JOIN agent_certificate c ON c.serial_hex = s.certificate_serial_hex
	CROSS JOIN presence_clock
	CROSS JOIN LATERAL (
		SELECT LEAST(s.offline_since, s.ended_at, c.revoked_at, c.not_after,
		             COALESCE(s.last_seen_at, s.opened_at) + presence_clock.silence) AS offline_since
	) AS presence
	CROSS JOIN LATERAL (
		SELECT CASE
		         WHEN s.session_id IS NULL THEN 'awaiting_first_session'
		         WHEN s.ended_at IS NOT NULL OR c.revoked_at IS NOT NULL
		           OR presence_clock.as_of < c.not_before
		           OR presence.offline_since <= presence_clock.as_of THEN 'offline'
		         ELSE 'online'
		       END AS connection,
		       CASE WHEN a.lifecycle = 'active'
		                  AND presence.offline_since + presence_clock.lost_after < presence_clock.as_of THEN 'lost'
		            ELSE a.lifecycle::text END AS lifecycle,
		       s.last_seen_at, s.opened_at AS session_opened_at
	) AS state`

// machineColumns là các trường công khai chung, theo thứ tự scanMachine đọc. Câu
// dùng nó phải nối cả machineConnectionJoin, machinePolicyJoin, upgradeStateJoin, upgradeRetryJoin, contentMachineJoin
// và protectionJoin.
const machineColumns = `m.machine_id, m.identity_status, a.hostname, a.group_id, a.agent_id, a.agent_version,
	state.connection, state.lifecycle, state.last_seen_at, ps.policy_state, pl.policy_slow, ` + machineUpgradeColumns + `, ` +
	machineContentColumns + `, ` + machineProtectionColumns

// machineUpgradeColumns là việc nâng cấp của một Máy (06.21 mục 5.2), theo thứ tự machineUpgradeRow đọc. Trạng thái trên
// trang suy ra từ nhiều thứ, còn dòng tiến độ vu chỉ nói về việc Agent làm. Vì vậy lý do, lời của Agent và giờ đổi chỉ
// lấy khi hai bên nói cùng một trạng thái: Máy từng lên 1.1.0, bị hạ rồi lại chờ 1.1.0 thì không được hiện giờ lên lần trước.
const machineUpgradeColumns = `COALESCE(up.state, ''), COALESCE(vt.target, ''),
	CASE WHEN up.state = 'failed' THEN vu.reason END, CASE WHEN up.state = 'failed' THEN vu.detail END,
	CASE WHEN up.state IN ('waiting', 'downloading') THEN va.blocked END,
	CASE WHEN vu.state = CASE up.state WHEN 'on_target' THEN 'upgraded' WHEN 'higher' THEN 'held' ELSE up.state END THEN vu.changed_at END,
	CASE WHEN up.state = 'higher' THEN vt.downgrade_confirmed_at END, vr.pending AND vc.version IS NOT NULL`

// machineFilter là bộ lọc của một danh sách Máy, đã chuẩn hoá. Cursor gắn với cả
// struct, nên đổi bất kỳ trường nào là phải tải lại từ trang đầu.
type machineFilter struct {
	Q          string // Một phần hostname, hoặc đúng Machine ID.
	Group      string // Nhóm đã chọn, không phải danh sách đã bung: cây đổi không làm "Tải thêm" báo lỗi.
	Connection string // awaiting_first_session, online, offline; rỗng là không lọc.
	Lifecycle  string // Như validMachineFilter; rỗng là mọi Máy còn Agent hiện hành, contract.LifecycleEnded là mọi Máy đã kết thúc.
	Policy     string // Trạng thái áp dụng policy, một trong contract.Policy*; rỗng là không lọc.
	Slow       bool   // Chỉ Máy online quá 5 phút chưa áp policy mới.
	Upgrade    string // Trạng thái nâng cấp, một trong contract.UpgradeStates; rỗng là không lọc.
	Content    string // Trạng thái bộ nhận diện mã độc, một trong contract.ContentStates; rỗng là không lọc.
	Protection string // Lớp bảo vệ: on, off, error, unknown hoặc protectionNotOn; rỗng là không lọc.
}

// currentInstallation chọn Agent hiện hành a của mỗi Máy, nhiều nhất một dòng một Máy nhờ chỉ mục
// agent_one_current_per_machine.
const currentInstallation = `a.lifecycle IN ('active', 'lost')`

// endedInstallation chọn bản cài mới nhất a của mỗi Máy không còn Agent hiện hành, nhiều nhất một dòng một Máy (LLD 9.7 mục 7).
// "Mới nhất" xếp như GetMachine: giờ đăng ký rồi agent_id, để hàng trong danh sách và trang chi tiết là cùng một bản cài. Điều
// kiện đầu trùng với chỉ mục agent_ended.
const endedInstallation = `a.lifecycle IN ('unenrolled', 'uninstalled')
	AND NOT EXISTS (SELECT 1 FROM agent newer WHERE newer.machine_id = a.machine_id
		AND (newer.lifecycle IN ('active', 'lost') OR newer.enrolled_at > a.enrolled_at
			OR newer.enrolled_at = a.enrolled_at AND newer.agent_id < a.agent_id))`

// ended cho biết bộ lọc hỏi các Máy đã huỷ đăng ký hoặc đã gỡ, thay vì các Máy đang quản lý (Đ5).
func (f machineFilter) ended() bool {
	switch f.Lifecycle {
	case contract.LifecycleEnded, "unenrolled", "uninstalled":
		return true
	}
	return false
}

// installation trả điều kiện SQL chọn bản cài đại diện cho mỗi Máy, trên bảng agent đặt tên là a. Danh sách và mốc phân trang
// cùng dùng nó, nên trang sau luôn tiếp đúng danh sách của trang trước.
func (f machineFilter) installation() string {
	if f.ended() {
		return endedInstallation
	}
	return currentInstallation
}

// authorizeMachineRead cho ba vai trò đọc Máy, dùng phạm vi đã kiểm từ actor
// do Gateway chuyển. Vai trò, người dùng, IP hay nhóm sai trả FORBIDDEN.
func authorizeMachineRead(ctx context.Context, actor *am.AdminActor) (adminScope, error) {
	switch actor.GetRole() {
	case iam.RoleAdministrator, iam.RoleSOCAnalyst, iam.RoleReadOnly:
		scope, _, err := authorizeAgentActor(ctx, actor)
		return scope, err
	default:
		return adminScope{}, adminForbidden()
	}
}

// ListMachines đọc một trang và các nhóm được cấp từ cùng snapshot. req
// chứa actor, phân trang và bộ lọc. Lọc theo một nhóm gồm cả các nhóm bên dưới,
// trong phạm vi của người xem (LLD 9.3 mục 23.4); nhóm gốc là không lọc theo nhóm.
// Mặc định chỉ có Máy đang quản lý. lifecycle là ended, unenrolled hoặc uninstalled thì
// trả các Máy đã kết thúc, mỗi Máy một dòng của bản cài mới nhất, với agent_id, connection
// và policy_state rỗng, không có upgrade, content hay protection: Máy không còn Agent hiện hành. Lọc kèm kết nối,
// policy, trạng thái nâng cấp, bộ nhận diện hoặc lớp bảo vệ thì không có Máy nào (LLD 9.7 mục 7, 8.4).
// Sai quyền/đầu vào trả 403/400, lỗi DB trả 503.
func (s *administrationService) ListMachines(ctx context.Context, req *am.ListMachinesRequest) (*am.ListMachinesResponse, error) {
	scope, event, err := authorizeCommand(ctx, req.GetActor(), commandReaders) // Cùng ba vai trò; cần event để ghi lần bị từ chối.
	if err != nil {
		return nil, err
	}
	filter := machineFilter{
		Q: strings.TrimSpace(req.GetQ()), Connection: req.GetConnection(), Lifecycle: req.GetLifecycle(),
		Policy: req.GetPolicyState(), Slow: req.GetPolicySlow(), Upgrade: req.GetUpgradeState(),
		Content: req.GetContentState(), Protection: req.GetProtectionState(),
	}
	limit := req.GetLimit()
	if limit == 0 {
		limit = contract.DefaultAdminLimit
	}
	if limit < 1 || limit > contract.MaxAdminLimit || !utf8.ValidString(filter.Q) || strings.ContainsRune(filter.Q, 0) ||
		!validMachineFilter(filter) {
		return nil, adminInvalid()
	}

	var groupID uuid.NullUUID // Nhóm phải bung; để trống khi không lọc hoặc khi chọn nhóm gốc.
	if req.GetGroupId() != "" {
		id, err := parseMachineID(req.GetGroupId())
		if err != nil {
			return nil, err
		}
		if !scope.contains(id) {
			return nil, refuseGroupRead(ctx, s.audit, s.db, event, id)
		}
		filter.Group = id.String()
		groupID = uuid.NullUUID{UUID: id, Valid: id != rootGroupID}
	}
	// UUID đầy đủ tìm chính xác theo Máy. Chuỗi bất kỳ vẫn tìm theo hostname.
	var searchID uuid.NullUUID
	if id, err := parseMachineID(filter.Q); err == nil {
		searchID = uuid.NullUUID{UUID: id, Valid: true}
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, adminUnavailable()
	}
	defer func() { _ = tx.Rollback() }()
	// Từ lần thứ sáu trên cùng kết nối, PostgreSQL có thể chuyển câu bên dưới sang kế hoạch dùng chung cho mọi bộ lọc. Kế
	// hoạch đó đoán có một Máy nên quét lại cả bảng policy đích cho từng Máy: 10.000 Máy với 1.000 nhóm mất vài giây thay vì
	// 0,1 giây. SET LOCAL chỉ có tác dụng trong giao dịch này.
	if _, err := tx.ExecContext(ctx, `SET LOCAL plan_cache_mode = force_custom_plan`); err != nil {
		return nil, adminUnavailable()
	}
	after, afterHost, err := machinePageStart(ctx, tx, filter, req.GetCursor())
	if err != nil {
		return nil, err
	}
	lifecycle := filter.Lifecycle
	if lifecycle == contract.LifecycleEnded {
		lifecycle = "" // Đã nằm trong điều kiện chọn bản cài; không bản cài nào mang vòng đời tên "ended".
	}

	rows, err := tx.QueryContext(ctx, machinePresenceClock+`
		SELECT `+machineColumns+`, lower(btrim(a.hostname)) AS sort_hostname
		FROM agent a JOIN machine m USING (machine_id)`+machineConnectionJoin+machinePolicyJoin+upgradeStateJoin+upgradeRetryJoin+contentMachineJoin+protectionJoin+`
		WHERE `+filter.installation()+`
		  AND ($4 OR a.group_id = ANY($5::uuid[]))
		  AND ($6::uuid IS NULL OR a.group_id IN (`+groupsUnder(6)+`))
		  AND ($7 = '' OR strpos(lower(btrim(a.hostname)), lower($7)) > 0 OR m.machine_id = $8::uuid)
		  AND ($9 = '' OR NOT $16 AND state.connection = $9)
		  AND ($10 = '' OR state.lifecycle = $10)
		  AND ($11 = '' OR NOT $16 AND ps.policy_state = $11)
		  AND (NOT $12 OR NOT $16 AND pl.policy_slow)
		  AND ($17 = '' OR NOT $16 AND up.state = $17)
		  AND ($18 = '' OR NOT $16 AND cstate.state = $18)
		  AND ($19 = '' OR NOT $16 AND (protection.state = $19 OR $19 = 'not_on' AND protection.state IN ('off', 'error')))
		  AND ($13::text IS NULL OR (lower(btrim(a.hostname)) COLLATE "C", m.machine_id) > ($13, $14))
		ORDER BY lower(btrim(a.hostname)) COLLATE "C", m.machine_id
		LIMIT $15`, s.presenceNow(), agentpresencecontract.SilenceTimeout.Seconds(), s.lostAfter.Seconds(),
		scope.all, scope.groups, groupID, filter.Q, searchID,
		filter.Connection, lifecycle, filter.Policy, filter.Slow, afterHost, after, limit+1, filter.ended(), filter.Upgrade, filter.Content, filter.Protection)
	if err != nil {
		return nil, adminUnavailable()
	}
	defer func() { _ = rows.Close() }()
	out := &am.ListMachinesResponse{}
	var lastHostname string
	for rows.Next() {
		var hostname string
		machine, err := scanMachine(rows, &hostname)
		if err != nil {
			return nil, adminUnavailable()
		}
		if filter.ended() {
			clearLiveState(machine)
		}
		if len(out.Items) == int(limit) {
			last := out.Items[len(out.Items)-1]
			out.NextCursor = nextMachineCursor(last.GetMachineId(), lastHostname, filter)
		} else {
			out.Items = append(out.Items, machine)
			lastHostname = hostname
		}
	}
	if rows.Err() != nil {
		return nil, adminUnavailable()
	}
	out.Groups, err = machineGroups(ctx, tx, scope)
	if err != nil || tx.Commit() != nil {
		return nil, adminUnavailable()
	}
	return out, nil
}

// clearLiveState bỏ mọi thứ chỉ có nghĩa với Agent hiện hành khỏi hàng của một Máy đã kết thúc. Nó không nối vào và không nhận
// policy nữa, nên giá trị tính được chỉ là của phiên cuối và sẽ gây hiểu lầm. agent_id trống để bên gọi không quét hay chuyển nhóm
// một bản cài đã kết thúc; ID của từng bản cài nằm trong lịch sử ở trang chi tiết.
func clearLiveState(machine *am.Machine) {
	machine.AgentId, machine.Connection, machine.PolicyState, machine.PolicySlow = "", "", "", false
	machine.Upgrade = nil    // Đích của nhóm không còn liên quan tới Máy này.
	machine.Content = nil    // Bản đang phát hành cũng vậy.
	machine.Protection = nil // Lời cuối của một bản cài đã kết thúc không nói gì về Máy lúc này.
}

// GetMachine đọc chi tiết theo Machine ID trong req. Nhóm của Agent hiện
// hành, hoặc bản cài mới nhất, quyết định quyền mở; lịch sử kiểm từng nhóm.
// Máy chỉ còn lịch sử thì agent_id và các trạng thái của Agent hiện hành để trống,
// còn lifecycle là của bản cài mới nhất, để trang nói được Máy kết thúc thế nào.
// Cùng snapshot cho cả hai bước. Trả 400/403/404 hoặc 503 theo hợp đồng.
func (s *administrationService) GetMachine(ctx context.Context, req *am.GetMachineRequest) (*am.GetMachineResponse, error) {
	scope, err := authorizeMachineRead(ctx, req.GetActor())
	if err != nil {
		return nil, err
	}
	id, err := parseMachineID(req.GetMachineId())
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, adminUnavailable()
	}
	defer func() { _ = tx.Rollback() }()

	var osVersion, uninstallStatus, connectionIP string
	var current, scannable bool
	var opened sql.NullTime
	machine, err := scanMachine(tx.QueryRowContext(ctx, machinePresenceClock+`
		SELECT `+machineColumns+`, a.os_version, a.lifecycle IN ('active', 'lost'), state.session_opened_at,
		       CASE WHEN a.uninstall_secret_lost_at IS NOT NULL THEN 'needs_attention'
		            WHEN a.uninstall_secret_stored_at IS NOT NULL THEN 'stored'
		            WHEN a.uninstall_secret_supported THEN 'pending_confirmation'
		            ELSE 'unsupported' END,
		       COALESCE(host(a.connection_ip), ''), `+supportsScan+`
		FROM machine m
		JOIN LATERAL (
			SELECT agent_id, group_id, group_changed_at, enrolled_at, hostname, os_version, agent_version, lifecycle, connection_ip,
			       uninstall_secret_supported, uninstall_secret_stored_at, uninstall_secret_lost_at, supported_commands
			FROM agent WHERE machine_id = m.machine_id
			ORDER BY (lifecycle IN ('active', 'lost')) DESC, enrolled_at DESC, agent_id
			LIMIT 1
		) a ON true`+machineConnectionJoin+machinePolicyJoin+upgradeStateJoin+upgradeRetryJoin+contentMachineJoin+protectionJoin+`
		WHERE m.machine_id = $4`, s.presenceNow(), agentpresencecontract.SilenceTimeout.Seconds(), s.lostAfter.Seconds(), id),
		&osVersion, &current, &opened, &uninstallStatus, &connectionIP, &scannable)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, adminNotFound()
	}
	if err != nil {
		return nil, adminUnavailable()
	}
	if !scope.contains(uuid.MustParse(machine.GetGroupId())) {
		return nil, adminForbidden()
	}

	// IP giữ cả khi Máy chỉ còn lịch sử: đó là lần kết nối gần nhất của bản cài cuối.
	out := &am.GetMachineResponse{Machine: machine, OsVersion: osVersion, ConnectionIp: connectionIP}
	if current {
		out.SessionOpenedAt = machineTimestamp(opened)
		// Chỉ công bố trạng thái của Agent hiện hành từ cùng ảnh chụp với chi tiết Máy.
		out.UninstallSecretStatus = uninstallStatus
		// Khả năng khai ở phiên gần nhất; chứng chỉ thu hồi hay hết hạn thì Console
		// tự đọc ở trường chứng chỉ để nêu đúng lý do (LLD 9.3 mục 9).
		out.SupportsScan = scannable
	} else {
		clearLiveState(machine) // Giữ giờ thấy cuối của bản cài mới nhất, như ở danh sách.
	}
	out.Installations, err = machineInstallations(ctx, tx, scope, id)
	if err == nil {
		// Cùng snapshot với lịch sử: khoảng chỉ của bản cài người gọi được xem.
		err = installationGaps(ctx, tx, out.Installations)
	}
	if err == nil {
		err = installationUninstalls(ctx, tx, out.Installations)
	}
	if err == nil && current {
		out.LastScan, err = lastScanOf(ctx, tx, machine.GetAgentId())
	}
	if err == nil && current {
		out.Policy, err = s.machinePolicy(ctx, tx, machine.GetAgentId())
	}
	if err != nil || tx.Commit() != nil {
		return nil, adminUnavailable()
	}
	for _, installation := range out.Installations {
		if installation.GetAgentId() == machine.GetAgentId() {
			out.Certificate = installation.GetCertificate()
			break
		}
	}
	return out, nil
}

// machinePolicy trả trạng thái của từng mục policy trên bản cài hiện hành agentID, theo thứ tự cố định: lịch quét, loại
// trừ quét, chặn ứng dụng, ngoại lệ tệp. Trạng thái chung của Máy là mục xấu nhất trong đó. tx là ảnh chụp của GetMachine.
// Trả lỗi database.
func (s *administrationService) machinePolicy(ctx context.Context, tx *sql.Tx, agentID string) ([]*am.MachinePolicySection, error) {
	rows, err := tx.QueryContext(ctx, machinePresenceClock+`
		SELECT pt.section, section.state, `+policySlow("section.state", "pt.changed_at")+`,
		       COALESCE(ap.failure, ''), COALESCE(ap.detail, ''), ap.reported_at
		FROM agent a`+machineConnectionJoin+policyTargets+`
		CROSS JOIN LATERAL (SELECT `+policySectionState+` AS state) AS section
		WHERE a.agent_id = $4
		ORDER BY array_position(ARRAY['scan_schedule', 'scan_exclusions', 'app_blocks', 'file_exceptions'], pt.section)`,
		s.presenceNow(), agentpresencecontract.SilenceTimeout.Seconds(), s.lostAfter.Seconds(), agentID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []*am.MachinePolicySection
	for rows.Next() {
		item := &am.MachinePolicySection{}
		var failure, detail string
		var reported sql.NullTime
		if err := rows.Scan(&item.Section, &item.State, &item.Slow, &failure, &detail, &reported); err != nil {
			return nil, err
		}
		item.ReportedAt = machineTimestamp(reported)
		// Lỗi của một bản không còn là policy đích thì không nói gì về bản đang chờ.
		if item.GetState() == contract.PolicyFailed {
			item.Failure, item.Detail = failure, detail
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// maxConnectionIPQuery là số bản cài tối đa trong một lời gọi GetConnectionIps,
// bằng số bản cài tối đa của một cảnh báo (alertcontract.MaxAgents).
const maxConnectionIPQuery = alertcontract.MaxAgents

// GetConnectionIps trả IP kết nối của các bản cài trong req, cho chi tiết cảnh
// báo. Cùng quyền đọc Máy với GetMachine. Bản cài ngoài phạm vi nhóm, không tồn
// tại hoặc chưa có IP không có trong kết quả, nên người hỏi không phân biệt
// được ba trường hợp. Lỗi: 403 khi thiếu quyền, 400 khi quá trần hoặc ID sai
// dạng, 503 khi không đọc được PostgreSQL.
func (s *administrationService) GetConnectionIps(ctx context.Context, req *am.GetConnectionIpsRequest) (*am.GetConnectionIpsResponse, error) {
	scope, err := authorizeMachineRead(ctx, req.GetActor())
	if err != nil {
		return nil, err
	}
	if len(req.GetAgentIds()) > maxConnectionIPQuery {
		return nil, adminInvalid()
	}
	ids := make([]string, 0, len(req.GetAgentIds()))
	for _, value := range req.GetAgentIds() {
		id, err := parseMachineID(value) // Cùng dạng UUID với mọi ID nhận từ API.
		if err != nil {
			return nil, err
		}
		ids = append(ids, id.String())
	}
	// Lọc phạm vi ngay trong câu đọc, theo nhóm hiện tại của bản cài như
	// GetMachine.
	rows, err := s.db.QueryContext(ctx, `
		SELECT agent_id, host(connection_ip) FROM agent
		WHERE agent_id = ANY($1::uuid[]) AND connection_ip IS NOT NULL
		  AND ($2 OR group_id = ANY($3::uuid[]))
		ORDER BY agent_id`, ids, scope.all, scope.groups)
	if err != nil {
		return nil, adminUnavailable()
	}
	defer func() { _ = rows.Close() }()
	out := &am.GetConnectionIpsResponse{}
	for rows.Next() {
		item := &am.ConnectionIp{}
		if err := rows.Scan(&item.AgentId, &item.Ip); err != nil {
			return nil, adminUnavailable()
		}
		out.Items = append(out.Items, item)
	}
	if rows.Err() != nil {
		return nil, adminUnavailable()
	}
	return out, nil
}

// parseMachineID nhận UUID dạng API, bao gồm hex viết hoa. Sai dạng hoặc UUID
// rỗng trả INVALID_REQUEST. Agent ID hợp lệ về dạng vẫn phải tra cột machine_id.
func parseMachineID(value string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil || !strings.EqualFold(id.String(), value) {
		return uuid.Nil, adminInvalid()
	}
	return id, nil
}

// validMachineFilter kiểm các giá trị OpenAPI của filter. Chuỗi rỗng nghĩa là
// không lọc chiều tương ứng.
func validMachineFilter(filter machineFilter) bool {
	switch filter.Connection {
	case "", "awaiting_first_session", "online", "offline":
	default:
		return false
	}
	switch filter.Policy {
	case "", contract.PolicyApplied, contract.PolicyPending, contract.PolicyFailed, contract.PolicyUnsupported:
	default:
		return false
	}
	if filter.Upgrade != "" && !slices.Contains(contract.UpgradeStates, filter.Upgrade) {
		return false
	}
	if filter.Content != "" && !slices.Contains(contract.ContentStates, filter.Content) {
		return false
	}
	switch filter.Protection {
	case "", protectionOn, protectionOff, protectionError, protectionUnknown, protectionNotOn:
	default:
		return false
	}
	switch filter.Lifecycle {
	case "", "active", "lost", contract.LifecycleEnded, "unenrolled", "uninstalled", "replaced":
		return true
	default:
		return false
	}
}

// scanMachine đọc phần chung trong hàng SQL. extra là đích cho các cột
// riêng của list hoặc detail. Giữ lỗi gốc để phân biệt hồ sơ thiếu và lỗi DB.
func scanMachine(row interface{ Scan(...any) error }, extra ...any) (*am.Machine, error) {
	var machine am.Machine
	var lastSeen sql.NullTime
	var upgrade machineUpgradeRow
	var content machineContentRow
	var protection machineProtectionRow
	fields := []any{&machine.MachineId, &machine.IdentityStatus, &machine.Hostname, &machine.GroupId,
		&machine.AgentId, &machine.AgentVersion, &machine.Connection, &machine.Lifecycle, &lastSeen,
		&machine.PolicyState, &machine.PolicySlow}
	fields = append(fields, upgrade.fields()...)
	fields = append(fields, content.fields()...)
	fields = append(fields, protection.fields()...)
	if err := row.Scan(append(fields, extra...)...); err != nil {
		return nil, err
	}
	machine.LastSeenAt = machineTimestamp(lastSeen)
	machine.Upgrade = upgrade.proto()
	machine.Content = content.proto()
	machine.Protection = protection.proto()
	return &machine, nil
}

// machineUpgradeRow nhận một dòng machineUpgradeColumns.
type machineUpgradeRow struct {
	state, target           string         // Rỗng cả hai khi nhóm không có đích.
	reason, detail, blocked sql.NullString // NULL khi trạng thái không có phần đó.
	changed, confirmed      sql.NullTime   // Như trên.
	retryable               bool           // Bấm Thử lại thì có tác dụng.
}

// fields trả đích quét, đúng thứ tự machineUpgradeColumns.
func (r *machineUpgradeRow) fields() []any {
	return []any{&r.state, &r.target, &r.reason, &r.detail, &r.blocked, &r.changed, &r.confirmed, &r.retryable}
}

// proto trả việc nâng cấp của Máy theo hợp đồng quản trị; nil khi nhóm không có đích.
func (r *machineUpgradeRow) proto() *am.MachineUpgrade {
	if r.target == "" {
		return nil
	}
	return &am.MachineUpgrade{
		State:   r.state,          // Một trong contract.UpgradeStates.
		Target:  r.target,         // Phiên bản đích của nhóm.
		Reason:  r.reason.String,  // contract.UpgradeReason*, chỉ khi Lỗi.
		Detail:  r.detail.String,  // Lời của Agent, đã làm sạch lúc ghi.
		Blocked: r.blocked.String, // Vì sao server chưa cho tải, chỉ khi Đang chờ hay Đang tải.
		// Vắng khi Agent chưa bắt đầu.
		ChangedAt:            machineTimestamp(r.changed),
		DowngradeConfirmedAt: machineTimestamp(r.confirmed), // Chỉ khi Máy vẫn cao hơn đích.
		Retryable:            r.retryable,                   // Trang hiện nút Thử lại (06.21 mục 9.4).
	}
}

// machineGroups đọc các lựa chọn nhóm theo scope trong snapshot của list.
// Nhóm rỗng vẫn là lựa chọn hợp lệ; lỗi đọc được trả cho handler.
func machineGroups(ctx context.Context, tx *sql.Tx, scope adminScope) ([]*am.AgentGroup, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT `+groupColumns+`
		FROM agent_group g WHERE g.deleted_at IS NULL AND ($1 OR group_id = ANY($2::uuid[]))
		ORDER BY created_at DESC, group_id`, scope.all, scope.groups)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var groups []*am.AgentGroup
	for rows.Next() {
		group, err := scanGroup(rows)
		if err != nil {
			return nil, err
		}
		groups = append(groups, group)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil { // Đóng trước khi đọc tiếp trên cùng giao dịch.
		return nil, err
	}
	return groups, hideParents(ctx, tx, scope, groups)
}

// machineInstallations đọc lịch sử theo machineID trong snapshot tx của
// GetMachine. scope lọc bản cài và liên kết thay thế theo nhóm thực.
// Trả metadata chứng chỉ, hai mốc và lần huỷ đăng ký của từng bản cài, hoặc lỗi
// đọc database.
func machineInstallations(ctx context.Context, tx *sql.Tx, scope adminScope, machineID uuid.UUID) ([]*am.MachineInstallation, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT a.agent_id, a.install_id, a.group_id, a.enrolled_at, a.agent_version, a.lifecycle,
		       COALESCE(replacement.agent_id::text, ''), cert.serial_hex, cert.not_before, cert.not_after, cert.revoked_at,
		       seen.last_seen_at, received.last_event_received_at,
		       u.unenrolled_at, COALESCE(u.unenrolled_by_name, ''), COALESCE(u.reason, '')
		FROM agent a
		LEFT JOIN agent_unenrollment u ON u.agent_id = a.agent_id
		LEFT JOIN agent replacement ON replacement.agent_id = a.replaced_by AND replacement.machine_id = a.machine_id
			AND ($2 OR replacement.group_id = ANY($3::uuid[]))
		LEFT JOIN LATERAL (
			SELECT serial_hex, not_before, not_after, revoked_at FROM agent_certificate
			WHERE agent_id = a.agent_id
			ORDER BY (revoked_at IS NOT NULL), not_before DESC, serial_hex
			LIMIT 1
		) cert ON true
		LEFT JOIN (
			-- Giữ lần thấy cuối của bản cài cũ dù phiên đã thôi là hiện hành.
			SELECT s.agent_id, max(s.last_seen_at) AS last_seen_at
			FROM agent_session s JOIN agent owner USING (agent_id)
			WHERE owner.machine_id = $1 AND ($2 OR owner.group_id = ANY($3::uuid[]))
			GROUP BY s.agent_id
		) seen ON seen.agent_id = a.agent_id
		LEFT JOIN LATERAL (
			-- Chỉ commit lô sự kiện cập nhật cột này. Mốc số thứ tự có thể đổi độc lập.
			SELECT max(last_event_received_at) AS last_event_received_at
			FROM agent_receive_cursor WHERE agent_id = a.agent_id
		) received ON true
		WHERE a.machine_id = $1 AND ($2 OR a.group_id = ANY($3::uuid[]))
		ORDER BY a.enrolled_at DESC, a.agent_id`, machineID, scope.all, scope.groups)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var history []*am.MachineInstallation
	for rows.Next() {
		var install am.MachineInstallation
		var certSerial sql.NullString
		var enrolled, notBefore, notAfter, revoked, seen, received, unenrolled sql.NullTime
		var unenrollment am.AgentUnenrollment
		if err := rows.Scan(&install.AgentId, &install.InstallId, &install.GroupId, &enrolled,
			&install.AgentVersion, &install.Lifecycle, &install.ReplacedBy, &certSerial, &notBefore, &notAfter, &revoked,
			&seen, &received, &unenrolled, &unenrollment.UnenrolledByName, &unenrollment.Reason); err != nil {
			return nil, err
		}
		install.EnrolledAt = machineTimestamp(enrolled)
		install.LastSeenAt = machineTimestamp(seen)
		install.LastEventReceivedAt = machineTimestamp(received)
		if certSerial.Valid {
			install.Certificate = &am.MachineCertificate{
				SerialHex: certSerial.String, NotBefore: machineTimestamp(notBefore),
				NotAfter: machineTimestamp(notAfter), RevokedAt: machineTimestamp(revoked),
			}
		}
		if unenrolled.Valid {
			unenrollment.UnenrolledAt = machineTimestamp(unenrolled)
			install.Unenrollment = &unenrollment
		}
		history = append(history, &install)
	}
	return history, rows.Err()
}

// machineGapLimit: số khoảng mất mới nhất trả cho mỗi bản cài trong chi tiết
// Máy, để một Agent đổi hàng đợi liên tục không làm phản hồi lớn vô hạn. Đề
// xuất của người viết, chưa chốt (LLD 9.1 mục 5.1 chưa ghi giới hạn).
const machineGapLimit = 50

// installationGaps đọc khoảng mất của các bản cài trong lịch sử Máy (06.1
// bảng agent_receive_gap; LLD 9.1 mục 5.1) và gắn vào từng bản cài, mới ghi
// trước, tối đa machineGapLimit khoảng mỗi bản cài.
//
// Tham số:
//   - ctx:           hạn chờ của GetMachine.
//   - tx:            snapshot chỉ đọc của GetMachine.
//   - installations: lịch sử đã lọc theo phạm vi nhóm của người gọi; chỉ
//     bản cài có trong đây được đọc khoảng.
//
// Trả lỗi database; phía gọi trả 503.
func installationGaps(ctx context.Context, tx *sql.Tx, installations []*am.MachineInstallation) error {
	if len(installations) == 0 {
		return nil
	}
	byAgent := make(map[string]*am.MachineInstallation, len(installations))
	agentIDs := make([]string, 0, len(installations))
	for _, installation := range installations {
		byAgent[installation.GetAgentId()] = installation
		agentIDs = append(agentIDs, installation.GetAgentId())
	}
	// row_number theo từng bản cài để giới hạn mỗi bản cài, không giới hạn chung.
	rows, err := tx.QueryContext(ctx, `
		SELECT agent_id, stream, queue_epoch, kind, first_seq, last_seq, dropped_records,
		       agent_reason, session_id, recorded_at
		FROM (
			SELECT g.*, row_number() OVER (PARTITION BY agent_id ORDER BY recorded_at DESC, gap_id DESC) AS n
			FROM agent_receive_gap g WHERE agent_id = ANY($1::uuid[])
		) ranked
		WHERE n <= $2
		ORDER BY agent_id, recorded_at DESC, gap_id DESC`, agentIDs, machineGapLimit)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var agentID string
		var gap am.ReceiveGap
		var stream, kind int16
		var last, dropped sql.NullInt64
		var reason sql.NullInt16
		var recorded sql.NullTime
		if err := rows.Scan(&agentID, &stream, &gap.QueueEpoch, &kind, &gap.FirstSeq, &last, &dropped,
			&reason, &gap.SessionId, &recorded); err != nil {
			return err
		}
		gap.Stream = uplink.Stream(stream)
		gap.Kind = am.ReceiveGapKind(kind) // Cột kind và enum dùng cùng giá trị 1–3.
		gap.LastSeq = last.Int64           // NULL (loại 2) thành 0 = chưa biết.
		gap.DroppedRecords = dropped.Int64 // NULL thành 0 = không biết.
		gap.AgentReason = uplink.GapReason(reason.Int16)
		gap.RecordedAt = machineTimestamp(recorded)
		installation := byAgent[agentID]
		installation.ReceiveGaps = append(installation.ReceiveGaps, &gap)
	}
	return rows.Err()
}

// machineTimestamp giữ mốc vắng mặt là nil khi PostgreSQL trả NULL.
func machineTimestamp(value sql.NullTime) *timestamppb.Timestamp {
	if !value.Valid {
		return nil
	}
	return timestamppb.New(value.Time)
}

// machineCursorKey là dấu của bộ lọc và hostname đã chuẩn hoá, để URL vẫn
// ngắn với dữ liệu hostname cũ. Khóa phụ machine_id được giữ riêng trong cursor.
func machineCursorKey(hostname string, filter machineFilter) [sha256.Size]byte {
	data, _ := json.Marshal([]any{hostname, filter})
	return sha256.Sum256(data)
}

// nextMachineCursor trả cursor mờ lấy từ hàng cuối trang hiện tại.
func nextMachineCursor(machineID, hostname string, filter machineFilter) string {
	id := uuid.MustParse(machineID)
	key := machineCursorKey(hostname, filter)
	return base64.RawURLEncoding.EncodeToString(append(id[:], key[:]...))
}

// machinePageStart khôi phục hostname của Máy cuối trang trước. Máy đó đã đổi tên,
// không còn thuộc loại danh sách đang đọc (hết Agent hiện hành, hoặc đã kết thúc mà vừa
// cài lại), hoặc bộ lọc khác, thì trả 400 và bên gọi tải lại trang đầu. Lỗi DB trả 503.
//
// Không đòi Máy còn trong phạm vi người xem: nó chỉ là chỗ bắt đầu trang sau, và có thể
// vừa bị chuyển nhóm. Dấu trong cursor tính từ hostname nên chỉ người đã thấy Máy này
// mới có, còn mọi dòng của trang sau vẫn được lọc theo phạm vi.
func machinePageStart(ctx context.Context, tx *sql.Tx, filter machineFilter, cursor string) (uuid.UUID, *string, error) {
	if cursor == "" {
		return uuid.Nil, nil, nil
	}
	if len(cursor) != base64.RawURLEncoding.EncodedLen(len(uuid.Nil)+sha256.Size) {
		return uuid.Nil, nil, adminInvalid()
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(cursor)
	if err != nil {
		return uuid.Nil, nil, adminInvalid()
	}
	id := uuid.UUID(raw[:len(uuid.Nil)])
	var hostname string
	err = tx.QueryRowContext(ctx, `
		SELECT lower(btrim(a.hostname)) FROM agent a
		WHERE a.machine_id = $1 AND `+filter.installation(), id).Scan(&hostname)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, nil, adminInvalid()
	}
	if err != nil {
		return uuid.Nil, nil, adminUnavailable()
	}
	if machineCursorKey(hostname, filter) != [sha256.Size]byte(raw[len(uuid.Nil):]) {
		return uuid.Nil, nil, adminInvalid()
	}
	return id, &hostname, nil
}

// lastScanOf đọc lần quét gần nhất của bản cài agentID trong ảnh chụp tx. Trả nil
// khi chưa có báo cáo quét nào; lỗi khi đọc PostgreSQL lỗi.
func lastScanOf(ctx context.Context, tx *sql.Tx, agentID string) (*am.LastScan, error) {
	var (
		finishedAt              sql.NullTime
		numFiles, numDetections uint64
		out                     am.LastScan
	)
	err := tx.QueryRowContext(ctx, `
		SELECT finished_at, num_files, num_detections, source, COALESCE(command_id::text, '')
		FROM agent_last_scan WHERE agent_id = $1`, agentID).
		Scan(&finishedAt, &numFiles, &numDetections, &out.Source, &out.CommandId)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil // Vắng mặt là một câu trả lời hợp lệ: Console ghi "Chưa có báo cáo quét".
	}
	if err != nil {
		return nil, err
	}
	out.FinishedAt, out.NumFiles, out.NumDetections = machineTimestamp(finishedAt), numFiles, numDetections
	return &out, nil
}
