package integration

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
)

// policyCase là một Máy dựng sẵn: các khoảng thời gian là tuổi của từng mốc, 0 là không có mốc đó.
type policyCase struct {
	name    string
	opened  time.Duration // Mở phiên; 0 là chưa từng mở.
	silent  time.Duration // Tin gần nhất của Agent; quá 180 giây là offline.
	changed time.Duration // Policy đích đổi.
	moved   time.Duration // Chuyển nhóm.
	report  string        // applied, failed, other (đang dùng bản khác), none (không khai mục nào).
	state   string        // Trạng thái phải hiện.
	slow    bool
}

// policyCases là mọi trạng thái áp dụng cùng các ca quanh mốc 5 phút (LLD 9.3 mục 21, 29).
var policyCases = []policyCase{
	{"online 4 phút chưa áp", time.Hour, 0, 4 * time.Minute, 0, "other", "pending", false},
	{"online 6 phút chưa áp", time.Hour, 0, 6 * time.Minute, 0, "other", "pending", true},
	{"Máy tắt", time.Hour, 10 * time.Minute, 30 * time.Minute, 0, "other", "pending", false},
	{"vừa chuyển nhóm", time.Hour, 0, 30 * time.Minute, time.Minute, "other", "pending", false},
	{"chuyển nhóm 6 phút", time.Hour, 0, 30 * time.Minute, 6 * time.Minute, "other", "pending", true},
	{"vừa mở phiên", time.Minute, 0, 30 * time.Minute, 0, "other", "pending", false},
	{"mở phiên 6 phút", 6 * time.Minute, 0, 30 * time.Minute, 0, "other", "pending", true},
	{"đã áp", time.Hour, 0, 30 * time.Minute, 0, "applied", "applied", false},
	{"áp không được", time.Hour, 0, 30 * time.Minute, 0, "failed", "failed", false},
	{"chưa hỗ trợ", time.Hour, 0, 30 * time.Minute, 0, "none", "unsupported", false},
	{"chưa mở phiên", 0, 0, 30 * time.Minute, 0, "none", "pending", false},
}

// seatPolicyCases dựng mỗi ca một Máy trong nhóm riêng dưới parent. Trả ID bản cài theo tên ca.
func (l *policyLab) seatPolicyCases(t *testing.T, parent string) map[string]string {
	t.Helper()
	ids, _ := l.scanAgents(t, len(policyCases))
	out := map[string]string{}
	for i, tc := range policyCases {
		group := newPolicyGroup(t, parent)
		setPolicy(t, group, "bản 1")
		execOwner(t, `UPDATE agent_group_policy_target SET changed_at = now() - make_interval(secs => $2) WHERE group_id = $1`, group, tc.changed.Seconds())
		execOwner(t, `UPDATE agent SET group_id = $2, group_changed_at = now() - NULLIF(make_interval(secs => $3), interval '0') WHERE agent_id = $1`,
			ids[i], group, tc.moved.Seconds())
		if tc.opened != 0 {
			seatAgents(t, ids[i:i+1], tc.opened, tc.silent)
		}
		var applied, failed, failure any
		switch tc.report {
		case "applied":
			applied = digestOf("bản 1")
		case "failed":
			applied, failed, failure = digestOf("bản 0"), digestOf("bản 1"), "engine"
		case "other":
			applied = digestOf("bản 0")
		}
		if tc.report != "none" {
			execOwner(t, `INSERT INTO agent_policy (agent_id, section, supported, applied_digest, failed_digest, failure, reported_at)
				VALUES ($1, 'scan_schedule', true, $2, $3, $4, now() - interval '1 hour')`, ids[i], applied, failed, failure)
		}
		out[tc.name] = ids[i]
	}
	return out
}

// listAgents đọc mọi trang của một bộ lọc, mỗi trang limit Máy. Trả các bản cài, mỗi bản cài đúng một lần.
func (l *policyLab) listAgents(t *testing.T, req *am.ListMachinesRequest) map[string]*am.Machine {
	t.Helper()
	if req.Actor == nil {
		req.Actor = commandActor("read_only")
	}
	out := map[string]*am.Machine{}
	for {
		page, err := l.admin.ListMachines(t.Context(), req)
		require.NoError(t, err)
		for _, machine := range page.GetItems() {
			require.NotContains(t, out, machine.GetAgentId(), "trang sau lặp lại Máy của trang trước")
			out[machine.GetAgentId()] = machine
		}
		if req.Cursor = page.GetNextCursor(); req.Cursor == "" {
			return out
		}
	}
}

// TestMachinesShowAndFilterPolicyState: danh sách Máy ghi đúng trạng thái áp dụng và dấu chậm, lọc được theo cả
// hai cùng các bộ lọc đang có, và số Máy của từng bộ lọc khớp nhau (ticket 16, 18).
func TestMachinesShowAndFilterPolicyState(t *testing.T) {
	t.Parallel()
	l := startPolicyLab(t)
	parent := newPolicyGroup(t, "")
	ids := l.seatPolicyCases(t, parent)

	all := l.listAgents(t, &am.ListMachinesRequest{GroupId: parent, Limit: 100})
	require.Len(t, all, len(policyCases))
	for _, tc := range policyCases {
		machine := all[ids[tc.name]]
		require.Equal(t, tc.state, machine.GetPolicyState(), tc.name)
		require.Equal(t, tc.slow, machine.GetPolicySlow(), tc.name)
		detail, err := l.admin.GetMachine(t.Context(), &am.GetMachineRequest{Actor: commandActor("read_only"), MachineId: machine.GetMachineId()})
		require.NoError(t, err)
		require.Equal(t, tc.state, detail.GetPolicy()[0].GetState(), tc.name)
		require.Equal(t, tc.slow, detail.GetPolicy()[0].GetSlow(), tc.name)
		require.Equal(t, tc.report == "failed", detail.GetPolicy()[0].GetFailure() == "engine", tc.name)
	}

	requireFilter := func(req *am.ListMachinesRequest, want func(policyCase) bool) {
		t.Helper()
		req.GroupId = parent
		var names []string
		got := l.listAgents(t, req)
		for name, id := range ids {
			if got[id] != nil {
				names = append(names, name)
			}
		}
		require.Len(t, names, len(got))
		var expected []string
		for _, tc := range policyCases {
			if want(tc) {
				expected = append(expected, tc.name)
			}
		}
		require.ElementsMatch(t, expected, names)
	}
	for _, state := range []string{"applied", "pending", "failed", "unsupported"} {
		requireFilter(&am.ListMachinesRequest{PolicyState: state, Limit: 2}, func(tc policyCase) bool { return tc.state == state })
	}
	requireFilter(&am.ListMachinesRequest{PolicySlow: true, Limit: 1}, func(tc policyCase) bool { return tc.slow })
	requireFilter(&am.ListMachinesRequest{PolicyState: "pending", PolicySlow: true}, func(tc policyCase) bool { return tc.slow })
	requireFilter(&am.ListMachinesRequest{PolicyState: "applied", PolicySlow: true}, func(policyCase) bool { return false })
	requireFilter(&am.ListMachinesRequest{PolicyState: "pending", Connection: "offline"}, func(tc policyCase) bool { return tc.name == "Máy tắt" })

	// Cursor gắn với cả hai bộ lọc mới: đổi bộ lọc giữa chừng thì phải tải lại từ đầu.
	first, err := l.admin.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: commandActor("read_only"), GroupId: parent, PolicyState: "pending", Limit: 1})
	require.NoError(t, err)
	require.NotEmpty(t, first.GetNextCursor())
	for _, req := range []*am.ListMachinesRequest{
		{GroupId: parent, Limit: 1}, {GroupId: parent, PolicyState: "pending", PolicySlow: true, Limit: 1}, {PolicyState: "pending", Limit: 1},
	} {
		req.Actor, req.Cursor = commandActor("read_only"), first.GetNextCursor()
		_, err = l.admin.ListMachines(t.Context(), req)
		requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST")
	}
	_, err = l.admin.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: commandActor("read_only"), PolicyState: "slow"})
	requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST")

	// Máy chỉ còn lịch sử: không có trạng thái policy.
	gone := all[ids["đã áp"]]
	execOwner(t, `UPDATE agent SET lifecycle = 'uninstalled' WHERE agent_id = $1`, gone.GetAgentId())
	detail, err := l.admin.GetMachine(t.Context(), &am.GetMachineRequest{Actor: commandActor("read_only"), MachineId: gone.GetMachineId()})
	require.NoError(t, err)
	require.Empty(t, detail.GetPolicy())
	require.Empty(t, detail.GetMachine().GetPolicyState())
}

// TestMachinesFilterByParentGroup: chọn một nhóm là chọn nhóm đó và mọi nhóm bên dưới, trong phạm vi của người xem
// (LLD 9.3 mục 23.4).
func TestMachinesFilterByParentGroup(t *testing.T) {
	t.Parallel()
	l := startPolicyLab(t)
	const root = "00000000-0000-4000-8000-000000000001"
	top := newPolicyGroup(t, "")
	middle, deleted, forgotten := newPolicyGroup(t, top), newPolicyGroup(t, top), newPolicyGroup(t, top)
	leaf, beside := newPolicyGroup(t, middle), newPolicyGroup(t, "")
	groups := []string{top, middle, leaf, deleted, forgotten, beside}
	ids, _ := l.scanAgents(t, len(groups))
	at := map[string]string{} // Bản cài theo nhóm.
	for i, group := range groups {
		execOwner(t, `UPDATE agent SET group_id = $2 WHERE agent_id = $1`, ids[i], group)
		at[group] = ids[i]
	}
	// Nhóm đã xoá mà còn Máy chỉ có khi bản cũ của dịch vụ cấp token vào đó (mục 20.2).
	execOwner(t, `UPDATE agent_group SET deleted_at = now() - interval '459 days' WHERE group_id = $1`, deleted)
	execOwner(t, `UPDATE agent_group SET deleted_at = now() - interval '461 days' WHERE group_id = $1`, forgotten)

	require200 := func(actor *am.AdminActor, group string, want ...string) {
		t.Helper()
		got := l.listAgents(t, &am.ListMachinesRequest{Actor: actor, GroupId: group, Limit: 2})
		require.Len(t, got, len(want))
		for _, member := range want {
			require.Contains(t, got, at[member])
		}
	}
	everything := commandActor("administrator")
	require200(everything, top, top, middle, leaf, deleted)
	require200(everything, middle, middle, leaf)
	require200(everything, leaf, leaf)

	// Người được cấp nhóm trên cùng và nhóm cháu mà không có nhóm giữa: thấy đúng hai nhóm đó (Đ13).
	require200(commandActor("soc_analyst", top, leaf), top, top, leaf)
	require200(commandActor("soc_analyst", top), top, top)
	_, err := l.admin.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: commandActor("soc_analyst", leaf), GroupId: middle})
	require.Equal(t, codes.PermissionDenied, status.Code(err))

	// Nhóm gốc là không lọc theo nhóm: thấy cả Máy của nhóm đã mất tên. Phạm vi của người xem vẫn áp dụng.
	require200(commandActor("read_only", root, beside, leaf, forgotten), root, beside, leaf, forgotten)
	var machineID string
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `SELECT machine_id FROM agent WHERE agent_id = $1`, at[beside]).Scan(&machineID))
	require.Len(t, l.listAgents(t, &am.ListMachinesRequest{GroupId: root, Q: machineID}), 1)
	require.Empty(t, l.listAgents(t, &am.ListMachinesRequest{GroupId: top, Q: machineID}))

	// Dữ liệu hỏng có vòng: vẫn trả lời.
	execOwner(t, `UPDATE agent_group SET parent_id = $2 WHERE group_id = $1`, top, leaf)
	require200(everything, middle, middle, leaf, top, deleted)
	execOwner(t, `UPDATE agent_group SET parent_id = $2 WHERE group_id = $1`, top, root)
}

// TestMachinePagingSurvivesMoves: Máy cuối trang vừa bị chuyển sang nhóm ngoài phạm vi người xem thì trang sau vẫn
// tải được, và không lộ gì của nhóm đó.
func TestMachinePagingSurvivesMoves(t *testing.T) {
	t.Parallel()
	l := startPolicyLab(t)
	mine, theirs := newPolicyGroup(t, ""), newPolicyGroup(t, "")
	ids, _ := l.scanAgents(t, 3)
	for _, id := range ids {
		execOwner(t, `UPDATE agent SET group_id = $2 WHERE agent_id = $1`, id, mine)
	}
	viewer := commandActor("soc_analyst", mine)
	first, err := l.admin.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: viewer, Limit: 1})
	require.NoError(t, err)
	moved := first.GetItems()[0].GetAgentId()
	execOwner(t, `UPDATE agent SET group_id = $2 WHERE agent_id = $1`, moved, theirs)
	rest, err := l.admin.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: viewer, Limit: 10, Cursor: first.GetNextCursor()})
	require.NoError(t, err)
	got := []string{moved}
	for _, machine := range rest.GetItems() {
		got = append(got, machine.GetAgentId())
	}
	require.ElementsMatch(t, ids, got)
}

// TestMachinesFilterOutsideScopeLeavesEvidence: lọc theo một nhóm ngoài phạm vi bị từ chối kèm một dòng kiểm toán, như
// ba trang Lệnh, Cảnh báo và Sự kiện (LLD 9.3 mục 25); không ghi được dòng đó thì báo lỗi.
func TestMachinesFilterOutsideScopeLeavesEvidence(t *testing.T) {
	t.Parallel()
	l := startPolicyLab(t)
	mine, theirs := newPolicyGroup(t, ""), newPolicyGroup(t, "")
	viewer := commandActor("read_only", mine)
	list := func(actor *am.AdminActor, group string) error {
		_, err := l.admin.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: actor, GroupId: group})
		return err
	}
	require.NoError(t, list(viewer, mine))
	requireCommandError(t, list(viewer, theirs), codes.PermissionDenied, "FORBIDDEN")
	var audits string
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
		SELECT string_agg(action || ' ' || object_type || ' ' || object_id || ' ' || outcome || ' ' || reason_code, ', ')
		FROM audit_events WHERE actor_id = $1`, viewer.GetUserId()).Scan(&audits))
	require.Equal(t, "agent_group.read agent_group "+theirs+" failure FORBIDDEN", audits)

	blocked := commandActor("read_only", mine)
	blockCommandAudit(t, blocked)
	requireCommandError(t, list(blocked, theirs), codes.Unavailable, "SERVICE_UNAVAILABLE")
}

// TestPolicyCounterMatchesMachineList: số đo dùng đúng phép tính của trang Máy, có đủ bốn chuỗi, và đổi theo lượt
// đếm. Chạy trên database riêng, vì số đo đếm mọi Máy.
func TestPolicyCounterMatchesMachineList(t *testing.T) {
	t.Parallel()
	private := startSweepLab(t, time.Now())
	registry := prometheus.NewRegistry()
	metrics, err := agentmanagement.NewPolicyMetrics(registry)
	require.NoError(t, err)
	counter := agentmanagement.NewPolicyCounter(private.runtime, time.Now, slog.New(slog.DiscardHandler), metrics)
	gauges := func() map[string]float64 {
		t.Helper()
		require.NoError(t, counter.Count(t.Context()))
		families, err := registry.Gather()
		require.NoError(t, err)
		out := map[string]float64{}
		for _, family := range families {
			switch family.GetName() {
			case "edr_agent_policy_agents":
				for _, metric := range family.GetMetric() {
					out[metric.GetLabel()[0].GetValue()] = metric.GetGauge().GetValue()
				}
			case "edr_agent_policy_failed_sections":
				for _, metric := range family.GetMetric() {
					out["lỗi ở "+metric.GetLabel()[0].GetValue()] = metric.GetGauge().GetValue()
				}
			case "edr_agent_policy_slow_agents":
				out["slow"] = family.GetMetric()[0].GetGauge().GetValue()
			}
		}
		return out
	}
	// want ghép số Máy theo trạng thái với số Máy lỗi của từng mục; mục không nêu là 0, vì đủ bốn chuỗi luôn có mặt.
	want := func(states, failed map[string]float64) map[string]float64 {
		for _, section := range []string{"scan_schedule", "scan_exclusions", "app_blocks", "file_exceptions"} {
			states["lỗi ở "+section] = failed[section]
		}
		return states
	}
	require.Equal(t, want(map[string]float64{"applied": 0, "pending": 0, "failed": 0, "unsupported": 0, "slow": 0}, nil), gauges())

	// Bảy Máy: 1 đã áp, 1 lỗi, 2 chưa hỗ trợ, 3 đang chờ trong đó 1 chậm và 1 chưa mở phiên.
	tx, err := private.super.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	group := uuid.NewString()
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := tx.ExecContext(t.Context(), query, args...)
		require.NoError(t, err, query)
	}
	exec(`SET LOCAL session_replication_role = replica`) // Bỏ khoá ngoại tới token: bài này không cần đăng ký.
	exec(`INSERT INTO agent_group (group_id, name) VALUES ($1, 'đếm')`, group)
	exec(`INSERT INTO agent_group_policy_target (group_id, section, content, changed_at) VALUES ($1, 'scan_schedule', $2, now() - interval '1 hour')`, group, []byte("bản 1"))
	exec(`INSERT INTO agent_group_list_target (group_id, section, digest, entries) VALUES ($1, 'scan_exclusions', sha256(''), 0), ($1, 'app_blocks', sha256(''), 0)`, group)
	for _, machine := range []struct {
		opened    string // Tuổi phiên; rỗng là chưa mở.
		supported bool
		applied   string
		failed    bool
	}{
		{"1 hour", true, "bản 1", false}, {"1 hour", true, "bản 0", true}, {"1 hour", false, "", false}, {"1 hour", false, "", false},
		{"1 hour", true, "bản 0", false}, {"1 minute", true, "bản 0", false}, {"", false, "", false},
	} {
		id := uuid.NewString()
		exec(`INSERT INTO machine VALUES ($1, $1::uuid::text, 'verified')`, id)
		exec(`INSERT INTO agent (agent_id, install_id, public_key_sha256, group_id, enrolled_with_token_id, machine_guid, hostname,
		                         os_version, agent_version, enroll_response, machine_id)
		      VALUES ($1, gen_random_uuid(), decode(repeat('00', 32), 'hex'), $2, gen_random_uuid(), 'g', 'KT', 'w', '1', '', $1)`, id, group)
		if machine.opened == "" {
			continue
		}
		serial := "a" + strings.ReplaceAll(id, "-", "")
		exec(`INSERT INTO agent_certificate (serial_hex, agent_id, not_before, not_after) VALUES ($1, $2, now() - interval '1 day', now() + interval '1 day')`, serial, id)
		exec(`INSERT INTO agent_session (session_id, agent_id, certificate_serial_hex, gateway_service, gateway_instance_id, opened_at, last_seen_at)
		      VALUES (gen_random_uuid(), $1, $2, 'agent-gateway', 'g', now() - $3::interval, now())`, id, serial, machine.opened)
		var failed, failure any
		if machine.failed {
			failed, failure = digestOf("bản 1"), "engine"
		}
		if machine.supported {
			exec(`INSERT INTO agent_policy (agent_id, section, supported, applied_digest, failed_digest, failure, reported_at)
			      VALUES ($1, 'scan_schedule', true, $2, $3, $4, now())`, id, digestOf(machine.applied), failed, failure)
		}
	}
	require.NoError(t, tx.Commit())
	require.Equal(t, want(map[string]float64{"applied": 1, "pending": 3, "failed": 1, "unsupported": 2, "slow": 1}, map[string]float64{"scan_schedule": 1}), gauges())

	// Nhóm có thêm danh sách chặn. Máy đang Đã áp dụng báo lỗi ở đúng mục đó và ở ngoại lệ tệp: một Máy, hai mục lỗi.
	_, err = private.super.ExecContext(t.Context(), `INSERT INTO agent_policy_content (digest, content) VALUES (sha256('chặn'), 'chặn')`)
	require.NoError(t, err)
	_, err = private.super.ExecContext(t.Context(), `UPDATE agent_group_list_target SET digest = sha256('chặn'), entries = 1 WHERE group_id = $1 AND section = 'app_blocks'`, group)
	require.NoError(t, err)
	_, err = private.super.ExecContext(t.Context(), `
		INSERT INTO agent_policy (agent_id, section, supported, failed_digest, failure, reported_at)
		SELECT p.agent_id, f.section, true, f.digest, 'storage', now()
		FROM agent_policy p CROSS JOIN (VALUES ('app_blocks', sha256('chặn')), ('file_exceptions', sha256(''))) AS f(section, digest)
		WHERE p.section = 'scan_schedule' AND p.applied_digest = sha256($1)`, []byte("bản 1"))
	require.NoError(t, err)
	require.Equal(t, want(map[string]float64{"applied": 0, "pending": 3, "failed": 2, "unsupported": 2, "slow": 1},
		map[string]float64{"scan_schedule": 1, "app_blocks": 1, "file_exceptions": 1}), gauges())
}
