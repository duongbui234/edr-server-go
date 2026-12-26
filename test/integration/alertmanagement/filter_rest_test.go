package alertmanagement_test

import (
	"database/sql"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	agents "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// inventory là kho Máy của một test: Agent Management thật trên database riêng.
type inventory struct {
	client   am.AgentAdministrationServiceClient // Client mTLS mang danh tính API Gateway.
	policies am.AgentPolicyServiceClient         // Cùng kết nối, đường cây nhóm.
	admin    *sql.DB                             // Superuser trên database đó, để ghi thẳng Máy, bản cài và nhóm.
	stop     func()                              // Dừng Agent Management, như khi dịch vụ sập.
}

// startInventory dựng Agent Management thật (cổng quản trị mTLS) trên một database
// riêng. Chỉ đường đọc Máy được dùng nên không cần Agent CA.
func startInventory(t *testing.T) inventory {
	t.Helper()
	database := "am_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err := serverDB.ExecContext(t.Context(), "CREATE DATABASE "+database+" TEMPLATE edr_agent_management OWNER agent_management_migration")
	require.NoError(t, err)
	open := func(role string) *sql.DB {
		db, err := postgres.Open(t.Context(), dsnFor(database, role))
		require.NoError(t, err)
		t.Cleanup(func() { _ = db.Close() })
		return db
	}
	require.NoError(t, agentmanagement.Migrate(t.Context(), open("agent_management_migration")))

	_, load := internalIdentities(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := agentmanagement.NewGRPCServer(open("agent_management_runtime"), nil, load(mtls.AgentManagement),
		agentmanagement.ServerOptions{Log: logger(t)})
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient(listener.Addr().String(),
		grpc.WithTransportCredentials(credentials.NewTLS(load(mtls.APIGateway).ClientTLS(mtls.AgentManagement))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return inventory{
		client: am.NewAgentAdministrationServiceClient(conn), policies: am.NewAgentPolicyServiceClient(conn),
		admin: open("postgres"), stop: server.Stop,
	}
}

// machine ghi một Máy với các bản cài cho trước, bản đầu là bản đang dùng và các
// bản sau đã bị nó thay (cài lại Agent). Ghi thẳng database vì luồng đăng ký thật
// đã có test riêng; ở đây chỉ cần lịch sử bản cài của một Máy.
//
// Tham số:
//   - group:    nhóm của mọi bản cài, đã có hoặc chưa.
//   - hostname: tên Máy.
//   - agents:   số thứ tự bản cài như ở agentID, mới nhất trước.
//
// Trả Machine ID.
func (i inventory) machine(t *testing.T, group uuid.UUID, hostname string, agents ...int) uuid.UUID {
	t.Helper()
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := i.admin.ExecContext(t.Context(), query, args...)
		require.NoError(t, err)
	}
	machineID, token := uuid.New(), uuid.New()
	exec("INSERT INTO agent_group (group_id, name) VALUES ($1, $2) ON CONFLICT (group_id) DO NOTHING", group, group.String())
	exec(`INSERT INTO enrollment_token (token_id, token_hash, group_id, max_uses, expires_at, created_by)
		VALUES ($1, sha256($2), $3, 10, now() + interval '1 hour', 'test')`, token, token[:], group)
	exec("INSERT INTO machine (machine_id, guid_key, identity_status) VALUES ($1, $2, 'verified')", machineID, machineID.String())
	var replacement any // Bản cài thay bản đang ghi; nil với bản đang dùng.
	for n, agent := range agents {
		lifecycle := "active"
		if n > 0 {
			lifecycle = "replaced"
		}
		id := agentID(agent)
		exec(`INSERT INTO agent (agent_id, install_id, public_key_sha256, group_id, enrolled_with_token_id, machine_guid,
				hostname, os_version, agent_version, lifecycle, replaced_by, enroll_response, enrolled_at, machine_id)
			VALUES ($1, gen_random_uuid(), sha256($2), $3, $4, $5, $6, '10.0', '0.1', $7, $8, ''::bytea,
				now() - make_interval(days => $9), $10)`,
			id, id[:], group, token, machineID.String(), hostname, lifecycle, replacement, n, machineID)
		replacement = id
	}
	return machineID
}

// group ghi thẳng một nhóm dưới parent. deletedDays là số ngày từ lúc xoá; 0 là nhóm đang dùng.
func (i inventory) group(t *testing.T, id, parent uuid.UUID, deletedDays int) {
	t.Helper()
	_, err := i.admin.ExecContext(t.Context(), `
		INSERT INTO agent_group (group_id, name, parent_id, deleted_at)
		VALUES ($1, $2, $3, CASE WHEN $4::int > 0 THEN now() - make_interval(days => $4::int) END)`, id, id.String(), parent, deletedDays)
	require.NoError(t, err)
}

// TestConsoleFiltersAlertsByParentGroup đi từ HTTPS tới PostgreSQL của cả hai dịch vụ: chọn nhóm cha thì thấy
// cảnh báo của nhóm con trong phạm vi, kể cả nhóm vừa xoá; cây đổi giữa hai trang thì vẫn tải thêm được; Agent
// Management dừng thì báo lỗi chứ không trả thiếu hay trả thừa (LLD 9.3 mục 23.4, 27.2).
func TestConsoleFiltersAlertsByParentGroup(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	root := uuid.MustParse(agents.RootGroupID)
	child, deleted, forgotten, sibling, lost := groupB, uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for n, group := range []uuid.UUID{groupA, child, deleted, forgotten, sibling, lost} {
		l.apply(t, newMessage(t, n+1, func(m *alertcontract.Message) {
			m.Agents = []alertcontract.Agent{{ID: agentID(n + 1), GroupID: group, Hostname: "KT-01", LastSeen: baseDay}}
		}))
	}
	tree := startInventory(t)
	tree.group(t, groupA, root, 0)
	tree.group(t, child, groupA, 0)
	tree.group(t, deleted, child, 459)
	tree.group(t, forgotten, groupA, 461)
	tree.group(t, sibling, root, 0) // lost cố ý không có trong cây: nhóm mất sau khi khôi phục database.
	c := l.startConsole(t, tree)
	admin := c.login(t, "primary", "permanent-password")
	onlyParent := c.createUser(t, admin, "analyst-cha", "soc_analyst", groupA)
	parentAndDeleted := c.createUser(t, admin, "reader-cha", "read_only", groupA, deleted, sibling)
	ids := func(numbers ...int) []string {
		var out []string
		for _, n := range numbers {
			out = append(out, alertID(n).String())
		}
		return out
	}
	by := func(group uuid.UUID) string { return "?group_id=" + group.String() }

	for _, tt := range []struct {
		name  string
		who   account
		query string
		want  []string
	}{
		{"nhóm cha gồm nhóm con và nhóm vừa xoá", admin, by(groupA), ids(3, 2, 1)},
		{"nhóm con", admin, by(child), ids(3, 2)},
		{"nhóm gốc thấy cả nhóm đã mất và nhóm xoá lâu", admin, by(root), ids(6, 5, 4, 3, 2, 1)},
		{"nhóm đã mất vẫn lọc được theo ID", admin, by(lost), ids(6)},
		{"kèm bộ lọc khác", admin, by(groupA) + "&severity=5", nil},
		{"chỉ được cấp nhóm cha", onlyParent, by(groupA), ids(1)},
		{"được cấp nhóm cha và nhóm cháu", parentAndDeleted, by(groupA), ids(3, 1)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			listed, page := c.list(t, tt.who, tt.query)
			require.Equal(t, tt.want, listed)
			require.Nil(t, page.Next)
			if strings.Contains(tt.query, "&") {
				return // Số đếm chỉ nhận bộ lọc nhóm.
			}
			out := c.call(t, tt.who, http.MethodGet, "/alerts/summary"+tt.query, "")
			require.Equal(t, http.StatusOK, out.status, out.body)
			var summary struct {
				Tallies []struct {
					Count int `json:"count"`
				} `json:"tallies"`
			}
			require.NoError(t, json.Unmarshal([]byte(out.body), &summary))
			total := 0
			for _, tally := range summary.Tallies {
				total += tally.Count
			}
			require.Equal(t, len(tt.want), total, "số đếm phải khớp danh sách")
		})
	}

	t.Run("nhóm ngoài phạm vi", func(t *testing.T) {
		for _, path := range []string{"/alerts", "/alerts/summary"} {
			out := c.call(t, onlyParent, http.MethodGet, path+by(child), "")
			require.Equal(t, http.StatusForbidden, out.status, out.body)
		}
		var audits int
		require.NoError(t, tree.admin.QueryRowContext(t.Context(), `
			SELECT count(*) FROM audit_events WHERE actor_id = $1 AND action = 'agent_group.read' AND object_id = $2 AND outcome = 'failure'`,
			onlyParent.id, child.String()).Scan(&audits))
		require.Equal(t, 2, audits)
	})

	t.Run("dời nhóm giữa hai trang", func(t *testing.T) {
		listed, first := c.list(t, admin, by(groupA)+"&limit=1")
		require.Equal(t, ids(3), listed)
		require.NotNil(t, first.Next)
		_, err := tree.admin.ExecContext(t.Context(), "UPDATE agent_group SET parent_id = $2 WHERE group_id = $1", child, root)
		require.NoError(t, err)
		listed, second := c.list(t, admin, by(groupA)+"&limit=1&cursor="+url.QueryEscape(*first.Next))
		require.Equal(t, ids(1), listed, "trang sau theo cây mới, không lặp dòng đã trả")
		require.Nil(t, second.Next)
	})

	t.Run("2.000 nhóm", func(t *testing.T) {
		_, err := tree.admin.ExecContext(t.Context(), `
			INSERT INTO agent_group (group_id, name, parent_id)
			SELECT gen_random_uuid(), 'nhiều ' || n, $1 FROM generate_series(1, $2::int - (SELECT count(*)::int FROM agent_group)) AS n`,
			groupA, agents.MaxKnownGroups)
		require.NoError(t, err)
		listed, _ := c.list(t, admin, by(groupA))
		require.Equal(t, ids(1), listed)
	})

	t.Run("Agent Management dừng", func(t *testing.T) {
		tree.stop()
		for _, path := range []string{"/alerts", "/alerts/summary"} {
			for _, group := range []uuid.UUID{groupA, root} {
				out := c.call(t, admin, http.MethodGet, path+by(group), "")
				require.Equal(t, http.StatusServiceUnavailable, out.status, out.body)
				require.Contains(t, out.body, "Chưa đọc được cây nhóm")
			}
			out := c.call(t, admin, http.MethodGet, path, "")
			require.Equal(t, http.StatusOK, out.status, "không lọc theo nhóm thì trang vẫn chạy: %s", out.body)
		}
	})
}

// TestConsoleFiltersAlerts đi hết đường của bộ lọc từ HTTPS tới PostgreSQL, qua
// Identity & Access, Agent Management và Alert Management thật: lọc theo Máy gồm
// cả bản cài cũ, người chỉ có một nhóm không dò được Máy của nhóm khác, và quyền
// đổi giữa lúc lật trang thì trang sau theo quyền mới.
func TestConsoleFiltersAlerts(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	agent := func(n int, group uuid.UUID, hostname string) alertcontract.Agent {
		return alertcontract.Agent{ID: agentID(n), GroupID: group, Hostname: hostname, LastSeen: baseDay}
	}
	only := func(agents ...alertcontract.Agent) func(*alertcontract.Message) {
		return func(m *alertcontract.Message) { m.Agents = agents }
	}
	l.apply(t,
		newMessage(t, 1, only(agent(1, groupA, "KT-01"))),                              // Bản cài cũ của Máy KT-01.
		newMessage(t, 2, only(agent(5, groupA, "KT-01"))),                              // Bản cài sau khi cài lại.
		newMessage(t, 3, only(agent(2, groupB, "GD-TONG"), agent(9, groupA, "KT-02"))), // Chạm hai nhóm.
		newMessage(t, 4, only(agent(3, groupA, "KT-03"))))
	machines := startInventory(t)
	reinstalled := machines.machine(t, groupA, "KT-01", 5, 1)
	director := machines.machine(t, groupB, "GD-TONG", 2)
	bare := machines.machine(t, groupA, "KT-99") // Máy không còn bản cài nào: hiếm, nhưng không được thành "không lọc".
	c := l.startConsole(t, machines)
	admin := c.login(t, "primary", "permanent-password")
	userA := c.createUser(t, admin, "analyst-a", "soc_analyst", groupA)
	userB := c.createUser(t, admin, "reader-b", "read_only", groupB)
	ids := func(numbers ...int) []string {
		var out []string
		for _, n := range numbers {
			out = append(out, alertID(n).String())
		}
		return out
	}
	byMachine := func(id uuid.UUID) string { return "?machine_id=" + id.String() }

	for _, tt := range []struct {
		name  string
		who   account
		query string
		want  []string
	}{
		{"Máy cài lại Agent hiện cả cảnh báo cũ", admin, byMachine(reinstalled), ids(2, 1)},
		{"người nhóm A lọc Máy của mình", userA, byMachine(reinstalled), ids(2, 1)},
		{"người nhóm A lọc Máy của nhóm B", userA, byMachine(director), nil},
		{"người nhóm B lọc Máy của mình", userB, byMachine(director), ids(3)},
		{"người nhóm B lọc Máy của nhóm A", userB, byMachine(reinstalled), nil},
		{"Máy không tồn tại", admin, byMachine(uuid.New()), nil},
		{"Máy không có bản cài", admin, byMachine(bare), nil},
		{"Máy kết hợp mức độ không khớp", admin, byMachine(reinstalled) + "&severity=5", nil},
		{"người nhóm A tìm tên Máy của nhóm B", userA, "?q=GD-TONG", nil},
		{"người nhóm B tìm tên Máy của mình", userB, "?q=gd-", ids(3)},
		{"người nhóm B tìm tên Máy của nhóm A", userB, "?q=KT-0", nil},
		{"người nhóm A lọc nhóm A", userA, "?group_id=" + groupA.String(), ids(4, 3, 2, 1)},
		{"tìm kèm trạng thái", admin, "?status=new&q=" + url.QueryEscape("đăng nhập"), ids(4, 3, 2, 1)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			listed, page := c.list(t, tt.who, tt.query)
			require.Equal(t, tt.want, listed)
			require.Nil(t, page.Next)
		})
	}

	// Chọn nhóm ngoài phạm vi là yêu cầu bị từ chối, không phải trang rỗng: rỗng sẽ bị hiểu là nhóm đó yên.
	t.Run("người nhóm A lọc nhóm B", func(t *testing.T) {
		out := c.call(t, userA, http.MethodGet, "/alerts?group_id="+groupB.String(), "")
		require.Equal(t, http.StatusForbidden, out.status, out.body)
		require.Contains(t, out.body, `"code":"FORBIDDEN"`)
	})

	t.Run("chuỗi tìm quá ngắn", func(t *testing.T) {
		out := c.call(t, userA, http.MethodGet, "/alerts?q=K", "")
		require.Equal(t, http.StatusBadRequest, out.status, out.body)
		require.Contains(t, out.body, `"code":"INVALID_REQUEST"`)
	})

	t.Run("đổi quyền giữa lúc lật trang", func(t *testing.T) {
		both := c.createUser(t, admin, "analyst-ab", "soc_analyst", groupA, groupB)
		listed, first := c.list(t, both, "?limit=1&q=KT-0")
		require.Equal(t, ids(4), listed)
		require.NotNil(t, first.Next)
		_, err := c.users.ExecContext(t.Context(), "DELETE FROM iam_user_group_scope WHERE user_id = $1 AND group_id = $2", both.id, groupA)
		require.NoError(t, err)
		// Cùng bộ lọc, cùng mốc trang: chỉ còn quyền nhóm B nên tên KT-0x không còn tìm ra gì.
		listed, second := c.list(t, both, "?limit=1&q=KT-0&cursor="+url.QueryEscape(*first.Next))
		require.Empty(t, listed)
		require.Nil(t, second.Next)
		listed, _ = c.list(t, both, "?limit=1&cursor="+url.QueryEscape(*first.Next))
		require.Equal(t, ids(3), listed)
	})
}
