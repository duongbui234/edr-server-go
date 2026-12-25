package integration

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// groupTreeLab chạy phần quản trị của Agent Management trên một database riêng. Mọi nhóm nằm chung một cây và
// một khoá, nên bài sửa policy ở nhóm gốc hay thử hai trần nhóm trên database dùng chung sẽ phá bài khác.
type groupTreeLab struct {
	t          *testing.T
	name       string  // Tên database riêng.
	super      *sql.DB // Quyền superuser, chỉ để dựng dữ liệu và đọc lại.
	runtime    *sql.DB // Kết nối của "dịch vụ" Agent Management.
	identities string  // Thư mục danh tính mTLS nội bộ.
	ca         *agentmanagement.CA
	treeClient // Tiến trình Agent Management thứ nhất.
}

// treeClient là hai kết nối bằng danh tính API Gateway tới một tiến trình Agent Management.
type treeClient struct {
	policy am.AgentPolicyServiceClient
	admin  am.AgentAdministrationServiceClient
}

// startGroupTreeLab dựng database đã migration, chỉ có nhóm gốc, và một tiến trình Agent Management.
func startGroupTreeLab(t *testing.T) *groupTreeLab {
	t.Helper()
	server, err := postgres.Open(t.Context(), engineDSN(t, "postgres", "postgres"))
	require.NoError(t, err)
	defer func() { _ = server.Close() }()
	name := "tree_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = server.ExecContext(t.Context(), "CREATE DATABASE "+name+" OWNER agent_management_migration")
	require.NoError(t, err)
	open := func(role string) *sql.DB {
		db, err := postgres.Open(t.Context(), engineDSN(t, name, role))
		require.NoError(t, err)
		t.Cleanup(func() { _ = db.Close() })
		return db
	}
	super := open("postgres")
	_, err = super.ExecContext(t.Context(), "GRANT USAGE ON SCHEMA public TO agent_management_runtime, agent_management_restore")
	require.NoError(t, err)
	require.NoError(t, agentmanagement.Migrate(t.Context(), open("agent_management_migration")))

	identities := t.TempDir()
	require.NoError(t, agentmanagement.ProvisionInternalCA(t.TempDir(), identities, time.Now()))
	ca, err := agentmanagement.InitCA(t.TempDir(), time.Now())
	require.NoError(t, err)
	l := &groupTreeLab{t: t, name: name, super: super, runtime: open("agent_management_runtime"), identities: identities, ca: ca}
	l.treeClient = l.process()
	return l
}

// process chạy thêm một tiến trình Agent Management trên cùng database. Hai tiến trình không chung hàng chờ
// trong bộ nhớ, nên chỉ còn khoá của PostgreSQL giữ thứ tự.
func (l *groupTreeLab) process() treeClient {
	l.t.Helper()
	srv := agentmanagement.NewGRPCServer(l.runtime, l.ca, loadInternalIdentity(l.t, l.identities, mtls.AgentManagement), agentmanagement.ServerOptions{
		AgentCertTTL: time.Hour, Log: slog.New(slog.DiscardHandler),
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(l.t, err)
	go func() { _ = srv.Serve(listener) }()
	l.t.Cleanup(srv.Stop)
	return l.dial(listener.Addr().String())
}

// dial mở kết nối bằng danh tính API Gateway tới Agent Management ở address.
func (l *groupTreeLab) dial(address string) treeClient {
	l.t.Helper()
	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(credentials.NewTLS(
		loadInternalIdentity(l.t, l.identities, mtls.APIGateway).ClientTLS(mtls.AgentManagement))))
	require.NoError(l.t, err)
	l.t.Cleanup(func() { _ = conn.Close() })
	return treeClient{policy: am.NewAgentPolicyServiceClient(conn), admin: am.NewAgentAdministrationServiceClient(conn)}
}

// exec chạy một câu dựng dữ liệu bằng quyền superuser.
func (l *groupTreeLab) exec(query string, args ...any) {
	l.t.Helper()
	_, err := l.super.ExecContext(l.t.Context(), query, args...)
	require.NoError(l.t, err)
}

// count đọc một số nguyên bằng quyền superuser.
func (l *groupTreeLab) count(query string, args ...any) int {
	l.t.Helper()
	return countRows(l.t, l.super, query, args...)
}

// group tạo nhóm name dưới parent (rỗng là nhóm gốc) như Administrator bấm Tạo nhóm. Trả ID.
func (l *groupTreeLab) group(name, parent string) string {
	l.t.Helper()
	out, err := l.admin.CreateAgentGroup(l.t.Context(), &am.CreateAgentGroupRequest{Actor: commandActor("administrator"), Name: name, ParentId: parent})
	require.NoError(l.t, err)
	return out.GetGroup().GetGroupId()
}

// chain tạo một nhánh thẳng dưới nhóm gốc, mỗi tên một tầng. Trả ID theo thứ tự từ trên xuống.
func (l *groupTreeLab) chain(names ...string) []string {
	l.t.Helper()
	ids, parent := make([]string, 0, len(names)), ""
	for _, name := range names {
		parent = l.group(name, parent)
		ids = append(ids, parent)
	}
	return ids
}

// machineIn là một bản cài dựng sẵn trong một nhóm.
type machineIn struct {
	lifecycle string        // Rỗng là active.
	opened    time.Duration // Phiên hiện hành mở cách đây bao lâu; 0 là chưa mở phiên nào.
	offline   bool          // Phiên đã ngắt.
	report    string        // Báo cáo gần nhất: unsupported, applied, failed hoặc rỗng là có khai mà chưa áp.
}

// machines thêm n bản cài như m vào nhóm group. Ghi thẳng PostgreSQL và bỏ khoá ngoại tới token, vì đăng
// ký thật vài chục Agent mất nhiều giây mà không thử thêm gì cho cây nhóm. Báo cáo applied và failed trỏ
// tới policy đích đang có của nhóm. Trả ID các bản cài.
func (l *groupTreeLab) machines(group string, n int, m machineIn) []string {
	l.t.Helper()
	if m.lifecycle == "" {
		m.lifecycle = "active"
	}
	ids := make([]string, n)
	tx, err := l.super.BeginTx(l.t.Context(), nil)
	require.NoError(l.t, err)
	defer func() { _ = tx.Rollback() }()
	run := func(query string, args ...any) {
		l.t.Helper()
		_, err := tx.ExecContext(l.t.Context(), query, args...)
		require.NoError(l.t, err, query)
	}
	run(`SET LOCAL session_replication_role = replica`)
	for i := range ids {
		id, serial := uuid.NewString(), "a"+strings.ReplaceAll(uuid.NewString(), "-", "")
		ids[i] = id
		run(`INSERT INTO machine VALUES ($1, $1::uuid::text, 'verified')`, id) // Một bản cài một Máy: dùng chung ID cho gọn.
		run(`INSERT INTO agent (agent_id, install_id, public_key_sha256, group_id, enrolled_with_token_id, machine_guid, hostname,
		                        os_version, agent_version, enroll_response, machine_id, lifecycle)
		     VALUES ($1, gen_random_uuid(), decode(repeat('00', 32), 'hex'), $2, gen_random_uuid(), $1::uuid::text, 'KT', 'w', '1', '', $1, $3::agent_lifecycle)`,
			id, group, m.lifecycle)
		if m.opened == 0 {
			continue
		}
		run(`INSERT INTO agent_certificate (serial_hex, agent_id, not_before, not_after)
		     VALUES ($1, $2, now() - interval '1 day', now() + interval '1 year')`, serial, id)
		run(`INSERT INTO agent_session (session_id, agent_id, certificate_serial_hex, gateway_service, gateway_instance_id, opened_at, last_seen_at,
		                                ended_at, ended_reason)
		     VALUES (gen_random_uuid(), $1, $2, 'agent-gateway', 'g', now() - make_interval(secs => $3), now(),
		             CASE WHEN $4 THEN now() END, CASE WHEN $4 THEN 'disconnected' END)`, id, serial, m.opened.Seconds(), m.offline)
		run(`INSERT INTO agent_policy (agent_id, section, supported, applied_digest, failed_digest, failure, reported_at)
		     SELECT $1, 'scan_schedule', $3 <> 'unsupported', CASE WHEN $3 = 'applied' THEN digest END,
		            CASE WHEN $3 = 'failed' THEN digest END, CASE WHEN $3 = 'failed' THEN 'storage' END, now()
		     FROM agent_group_policy_target WHERE group_id = $2`, id, group, m.report)
	}
	require.NoError(l.t, tx.Commit())
	return ids
}

// token thêm một token đăng ký vào group: used trên max lượt, hết hạn sau expires, đã thu hồi hay chưa.
func (l *groupTreeLab) token(group string, used, limit int, expires time.Duration, revoked bool) {
	l.t.Helper()
	l.exec(`INSERT INTO enrollment_token (token_id, token_hash, group_id, max_uses, used_count, expires_at, created_by, revoked_at)
	        VALUES (gen_random_uuid(), sha256(gen_random_uuid()::text::bytea), $1, $2, $3, now() + make_interval(secs => $4), 'test', CASE WHEN $5 THEN now() END)`,
		group, limit, used, expires.Seconds(), revoked)
}

// Ba lịch dùng trong các bài; khác nhau ở cả ba trường để nhầm nguồn là thấy ngay. Hàm trả bản mới vì
// message protobuf không chép được bằng phép gán.
func weekdayScan() *am.ScanSchedule {
	return &am.ScanSchedule{Mode: "quick", IsoDays: []uint32{1, 2, 3, 4, 5}, MinuteOfDay: 750}
}
func sundayScan() *am.ScanSchedule {
	return &am.ScanSchedule{Mode: "full", IsoDays: []uint32{7}, MinuteOfDay: 120}
}
func noScan() *am.ScanSchedule { return &am.ScanSchedule{Mode: "off"} }

// save lưu policy của group như Administrator đã xem phiên bản version và chấp nhận mọi nhóm bị mất giá trị.
// Trả phản hồi của lần lưu.
func (l *groupTreeLab) save(group string, version int32, value *am.ScanSchedule, locked bool) *am.SaveGroupPolicyResponse {
	l.t.Helper()
	req := &am.SaveGroupPolicyRequest{
		Actor: commandActor("administrator"), GroupId: group, ExpectedVersion: version, DryRun: true,
		ScanSchedule: &am.ScanScheduleSetting{Value: value, Locked: locked},
	}
	preview, err := l.policy.SaveGroupPolicy(l.t.Context(), req)
	require.NoError(l.t, err)
	req.DryRun, req.ConfirmedLosses = false, preview.GetImpact().GetLossesDigest()
	out, err := l.policy.SaveGroupPolicy(l.t.Context(), req)
	require.NoError(l.t, err)
	return out
}

// get đọc policy của group bằng tài khoản có phạm vi toàn bộ.
func (l *groupTreeLab) get(group string) *am.GetGroupPolicyResponse {
	l.t.Helper()
	out, err := l.policy.GetGroupPolicy(l.t.Context(), &am.GetGroupPolicyRequest{Actor: commandActor("read_only"), GroupId: group})
	require.NoError(l.t, err)
	return out
}

// tree đọc cây bằng quyền của actor, trả nhóm theo ID.
func (l *groupTreeLab) tree(actor *am.AdminActor) (map[string]*am.GroupNode, []*am.AgentGroup) {
	l.t.Helper()
	out, err := l.policy.GetGroupTree(l.t.Context(), &am.GetGroupTreeRequest{Actor: actor})
	require.NoError(l.t, err)
	nodes := map[string]*am.GroupNode{}
	for _, node := range out.GetGroups() {
		nodes[node.GetGroup().GetGroupId()] = node
	}
	require.Len(l.t, nodes, len(out.GetGroups()), "mỗi nhóm một lần")
	return nodes, out.GetDeleted()
}

// treeAudits đọc các dòng kiểm toán về nhóm và policy của một người, theo thứ tự ghi không chắc chắn trong
// cùng giây nên xếp theo hành động rồi đối tượng.
func (l *groupTreeLab) treeAudits(actor *am.AdminActor) []commandAudit {
	l.t.Helper()
	rows, err := l.super.QueryContext(l.t.Context(), `
		SELECT action, COALESCE(object_id, ''), outcome, COALESCE(reason_code, ''), COALESCE(details::text, '')
		FROM audit_events WHERE actor_id = $1 AND object_type = 'agent_group' ORDER BY action, object_id`, actor.GetUserId())
	require.NoError(l.t, err)
	defer func() { _ = rows.Close() }()
	var out []commandAudit
	for rows.Next() {
		var a commandAudit
		require.NoError(l.t, rows.Scan(&a.Action, &a.ObjectID, &a.Outcome, &a.Reason, &a.Details))
		out = append(out, a)
	}
	require.NoError(l.t, rows.Err())
	return out
}

// requireAudit kiểm người actor có đúng một dòng kiểm toán, với hành động, đối tượng, mã lỗi (rỗng là thành
// công) và details cho trước. details rỗng là dòng không có phần này.
func (l *groupTreeLab) requireAudit(actor *am.AdminActor, action, objectID, reason, details string) {
	l.t.Helper()
	audits := l.treeAudits(actor)
	require.Len(l.t, audits, 1)
	got := audits[0]
	want := commandAudit{Action: action, ObjectID: objectID, Outcome: "success", Reason: reason, Details: got.Details}
	if reason != "" {
		want.Outcome = "failure"
	}
	require.Equal(l.t, want, got)
	if details == "" {
		require.Empty(l.t, got.Details)
		return
	}
	require.JSONEq(l.t, details, got.Details)
}

// snapshot chụp mọi bảng mà thao tác cây và policy có thể đổi, trừ kiểm toán. Hai bản chụp giống nhau
// nghĩa là không gì đổi.
func (l *groupTreeLab) snapshot() string {
	l.t.Helper()
	var out strings.Builder
	for _, table := range []string{"agent_group", "agent_group_policy", "agent_group_policy_target", "agent"} {
		var rows string
		require.NoError(l.t, l.super.QueryRowContext(l.t.Context(),
			`SELECT COALESCE(string_agg(to_jsonb(x)::text, E'\n' ORDER BY to_jsonb(x)::text), '') FROM `+table+` x`).Scan(&rows)) // #nosec G202 -- Tên bảng là hằng ở trên.
		_, _ = fmt.Fprintf(&out, "== %s\n%s\n", table, rows)
	}
	return out.String()
}

// blockAudit làm PostgreSQL từ chối mọi dòng kiểm toán mới, như kho kiểm toán hỏng. Trả hàm gỡ.
func (l *groupTreeLab) blockAudit() func() {
	l.t.Helper()
	l.exec(`ALTER TABLE audit_events ADD CONSTRAINT test_no_audit CHECK (false) NOT VALID`)
	return func() { l.exec(`ALTER TABLE audit_events DROP CONSTRAINT test_no_audit`) }
}

// requireSoundTree tính lại cả cây và policy đích bằng một câu SQL viết độc lập với mã Go, rồi so với các
// dòng đã lưu. Nội dung so bằng lịch đã giải mã, nên không phụ thuộc cách mã Go tuần tự hoá.
func (l *groupTreeLab) requireSoundTree() {
	l.t.Helper()
	var bad string
	require.NoError(l.t, l.super.QueryRowContext(l.t.Context(), `
		WITH RECURSIVE own AS (
			SELECT g.group_id, g.parent_id, p.scan_mode, p.scan_days, p.scan_minute, COALESCE(p.scan_locked, false) AS locked
			FROM agent_group g LEFT JOIN agent_group_policy p ON p.group_id = g.group_id AND p.version = g.policy_version
			WHERE g.deleted_at IS NULL
		), walk AS ( -- Đi từ nhóm gốc xuống; dirty là nhóm dưới khoá mà còn giá trị hay khoá riêng.
			SELECT group_id, 1 AS depth, CASE WHEN scan_mode IS NOT NULL THEN group_id END AS source, CASE WHEN locked THEN group_id END AS lock, false AS dirty
			FROM own WHERE parent_id IS NULL
			UNION ALL
			SELECT o.group_id, w.depth + 1,
			       CASE WHEN w.lock IS NULL AND o.scan_mode IS NOT NULL THEN o.group_id ELSE w.source END,
			       COALESCE(w.lock, CASE WHEN o.locked THEN o.group_id END),
			       w.lock IS NOT NULL AND (o.scan_mode IS NOT NULL OR o.locked)
			FROM own o JOIN walk w ON o.parent_id = w.group_id
		), problem AS (
			SELECT 'không nối tới gốc: ' || group_id AS what FROM own WHERE group_id NOT IN (SELECT group_id FROM walk)
			UNION ALL SELECT 'quá 5 tầng: ' || group_id FROM walk WHERE depth > 5
			UNION ALL SELECT 'còn giá trị dưới khoá: ' || group_id FROM walk WHERE dirty
			UNION ALL SELECT 'thừa hoặc thiếu policy đích: ' || COALESCE(own.group_id, t.group_id)
			          FROM own FULL JOIN agent_group_policy_target t USING (group_id) WHERE t.group_id IS NULL OR own.group_id IS NULL
			UNION ALL SELECT 'sai nguồn hoặc nhóm khoá: ' || w.group_id FROM walk w JOIN agent_group_policy_target t USING (group_id)
			          WHERE t.source_group_id IS DISTINCT FROM w.source OR t.locked_by IS DISTINCT FROM w.lock
			-- Hai nhóm cùng nguồn phải cùng nội dung; không nguồn hay "không quét" phải rỗng, lịch thật thì không rỗng.
			UNION ALL SELECT 'sai nội dung: ' || w.group_id FROM walk w JOIN agent_group_policy_target t USING (group_id)
			          LEFT JOIN own s ON s.group_id = w.source LEFT JOIN agent_group_policy_target st ON st.group_id = w.source
			          WHERE (octet_length(t.content) > 0) <> COALESCE(s.scan_mode IN ('quick', 'full'), false)
			             OR w.source IS NOT NULL AND t.content <> st.content
			UNION ALL SELECT 'Máy nằm trong nhóm đã xoá: ' || agent_id FROM agent a JOIN agent_group g USING (group_id)
			          WHERE g.deleted_at IS NOT NULL AND a.lifecycle IN ('active', 'lost')
		)
		SELECT COALESCE(string_agg(what, E'\n'), '') FROM problem`).Scan(&bad))
	require.Empty(l.t, bad)
	// Nội dung ở nhóm nguồn là đúng lịch đã lưu.
	rows, err := l.super.QueryContext(l.t.Context(), `
		SELECT g.group_id, p.scan_mode, to_json(p.scan_days), p.scan_minute, t.content
		FROM agent_group g JOIN agent_group_policy p ON p.group_id = g.group_id AND p.version = g.policy_version
		JOIN agent_group_policy_target t ON t.group_id = g.group_id
		WHERE g.deleted_at IS NULL AND p.scan_mode IN ('quick', 'full')`)
	require.NoError(l.t, err)
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, mode string
		var days, content []byte
		var minute uint32
		require.NoError(l.t, rows.Scan(&id, &mode, &days, &minute, &content))
		want, got := &uplink.ScanScheduleV1{Mode: uplink.ScanMode_SCAN_MODE_QUICK, MinuteOfDay: minute}, &uplink.ScanScheduleV1{}
		if mode == "full" {
			want.Mode = uplink.ScanMode_SCAN_MODE_FULL
		}
		require.NoError(l.t, json.Unmarshal(days, &want.IsoDays))
		require.NoError(l.t, proto.Unmarshal(content, got))
		require.True(l.t, proto.Equal(want, got), "%s: %v khác %v", id, want, got)
	}
	require.NoError(l.t, rows.Err())
}

// rootGroup là nhóm gốc mà migration tạo sẵn.
const rootGroup = contract.RootGroupID
