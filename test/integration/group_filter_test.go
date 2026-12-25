package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/eventsearch"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// agentPolicyClient mở AgentPolicyService của Agent Management đang chạy ở l, bằng danh tính mTLS của API
// Gateway: đúng đường mà bộ lọc Cảnh báo và Sự kiện dùng (LLD 9.3 mục 23.4).
func agentPolicyClient(t *testing.T, l *lab) am.AgentPolicyServiceClient {
	t.Helper()
	identity := loadInternalIdentity(t, l.internalIdentities, mtls.APIGateway)
	conn, err := grpc.NewClient(l.managementConfig.GRPCAddr, grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.AgentManagement))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return am.NewAgentPolicyServiceClient(conn)
}

// filterGroup ghi thẳng một nhóm dưới parent rồi trả ID. Ghi thẳng vì bài cần nhóm đã xoá từ nhiều ngày
// trước, điều không làm được qua RPC.
//
// deletedDays là số ngày đã trôi qua từ lúc xoá; 0 là nhóm đang dùng.
func filterGroup(t *testing.T, parent string, deletedDays int) string {
	t.Helper()
	id := uuid.NewString()
	_, err := managementOwnerDB.ExecContext(t.Context(), `
		INSERT INTO agent_group (group_id, name, parent_id, deleted_at)
		VALUES ($1, $2, $3, CASE WHEN $4::int > 0 THEN now() - make_interval(days => $4::int) END)`, id, "loc-"+id, parent, deletedDays)
	require.NoError(t, err)
	return id
}

// moveFilterGroup đổi nhóm cha của group, như một lần dời nhóm đã commit.
func moveFilterGroup(t *testing.T, group, parent string) {
	t.Helper()
	_, err := managementOwnerDB.ExecContext(t.Context(), `UPDATE agent_group SET parent_id = $2 WHERE group_id = $1`, group, parent)
	require.NoError(t, err)
}

// TestResolveGroupFilter: chọn một nhóm là chọn nhóm đó và mọi nhóm bên dưới trong phạm vi người xem, kể cả
// nhóm xoá trong 460 ngày gần nhất; nhóm gốc là không lọc (LLD 9.3 mục 23.4).
func TestResolveGroupFilter(t *testing.T) {
	t.Parallel()
	client := agentPolicyClient(t, startLab(t))
	root := contract.RootGroupID
	parent := filterGroup(t, root, 0)
	child := filterGroup(t, parent, 0)
	grandchild := filterGroup(t, child, 0)
	deleted := filterGroup(t, parent, 459)
	forgotten := filterGroup(t, parent, 461)
	sibling := filterGroup(t, root, 0)
	// Hai nhóm trỏ vòng vào nhau: dữ liệu hỏng mà ràng buộc của bảng không chặn. Đánh dấu đã xoá để các bài
	// khác đọc cây đang dùng không gặp phải.
	loopA := filterGroup(t, root, 1)
	loopB := filterGroup(t, loopA, 1)
	moveFilterGroup(t, loopA, loopB)
	unknown := uuid.NewString()

	for _, tt := range []struct {
		name       string
		scope      []string // Nhóm được cấp; rỗng là toàn bộ nhóm.
		group      string
		everything bool
		want       []string
	}{
		{name: "nhóm cha gồm mọi tầng bên dưới và nhóm con vừa xoá", group: parent, want: []string{parent, child, grandchild, deleted}},
		{name: "nhóm giữa cây không kéo theo nhóm cha", group: child, want: []string{child, grandchild}},
		{name: "chọn thẳng nhóm đã xoá lâu", group: forgotten, want: []string{forgotten}},
		{name: "nhóm gốc là không lọc", group: root, everything: true},
		{name: "nhóm gốc khi người xem chỉ có nó", scope: []string{root}, group: root, everything: true},
		{name: "chỉ được cấp nhóm cha", scope: []string{parent}, group: parent, want: []string{parent}},
		{name: "được cấp nhóm cha và nhóm cháu", scope: []string{parent, grandchild, sibling}, group: parent, want: []string{parent, grandchild}},
		{name: "nhóm con đã xoá trong phạm vi", scope: []string{parent, deleted, forgotten}, group: parent, want: []string{parent, deleted}},
		{name: "cây hỏng có vòng", group: loopA, want: []string{loopA, loopB}},
		// Nhóm mất sau khi khôi phục database: sự kiện của nó còn, nên vẫn lọc theo đúng ID đó. Trả rỗng ở
		// đây thì bên gọi hiểu là không lọc.
		{name: "nhóm không còn trong database", group: unknown, want: []string{unknown}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, err := client.ResolveGroupFilter(t.Context(), &am.ResolveGroupFilterRequest{Actor: commandActor("read_only", tt.scope...), GroupId: tt.group})
			require.NoError(t, err)
			require.Equal(t, tt.everything, out.GetEverything())
			require.ElementsMatch(t, tt.want, out.GetGroupIds())
			require.True(t, slices.IsSorted(out.GetGroupIds()), "thứ tự cố định để hai lần bung so được với nhau")
		})
	}
}

// TestResolveGroupFilterRefusals: nhóm ngoài phạm vi bị từ chối kèm một dòng kiểm toán, giống lọc lệnh; yêu
// cầu sai khuôn và vai trò lạ không tới được database.
func TestResolveGroupFilterRefusals(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	client := agentPolicyClient(t, l)
	parent := filterGroup(t, contract.RootGroupID, 0)
	child := filterGroup(t, parent, 0)
	resolve := func(actor *am.AdminActor, group string) error {
		out, err := client.ResolveGroupFilter(t.Context(), &am.ResolveGroupFilterRequest{Actor: actor, GroupId: group})
		if err != nil {
			require.Nil(t, out)
		}
		return err
	}

	outside := commandActor("soc_analyst", child)
	requireCommandError(t, resolve(outside, parent), codes.PermissionDenied, "FORBIDDEN")
	requireCommandError(t, resolve(outside, contract.RootGroupID), codes.PermissionDenied, "FORBIDDEN")
	requireCommandError(t, resolve(commandActor("khach"), parent), codes.PermissionDenied, "FORBIDDEN")
	for _, bad := range []string{"", "Kế toán", uuid.Nil.String()} {
		requireCommandError(t, resolve(commandActor("administrator"), bad), codes.InvalidArgument, "INVALID_REQUEST")
	}
	require.NoError(t, resolve(outside, child))

	rows, err := managementOwnerDB.QueryContext(t.Context(), `
		SELECT action || ' ' || object_type || ' ' || object_id || ' ' || outcome || ' ' || reason_code
		FROM audit_events WHERE actor_id = $1`, outside.GetUserId())
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var audits []string
	for rows.Next() {
		var row string
		require.NoError(t, rows.Scan(&row))
		audits = append(audits, row)
	}
	require.NoError(t, rows.Err())
	require.ElementsMatch(t, []string{
		"agent_group.read agent_group " + parent + " failure FORBIDDEN",
		"agent_group.read agent_group " + contract.RootGroupID + " failure FORBIDDEN",
	}, audits, "chỉ ghi lần bị từ chối vì phạm vi")

	blocked := commandActor("read_only", child)
	blockCommandAudit(t, blocked)
	requireCommandError(t, resolve(blocked, parent), codes.Unavailable, "SERVICE_UNAVAILABLE")
}

// groupIdentity giả Identity & Access: mọi phiên là một người có đúng phạm vi đã đặt. Kiểm phiên thật có bài
// riêng; ở đây chỉ cần phạm vi mà Check trả.
type groupIdentity struct {
	iam.IdentityAccessServiceClient          // Nhúng để các RPC khác vẫn thoả interface.
	groups                          []string // Nhóm được cấp; rỗng là toàn bộ nhóm.
	action                          string   // Quyền của tuyến đang gọi; Gateway đòi nó khớp với tuyến.
}

// Check cho phép và trả danh tính cùng phạm vi đã đặt.
func (i *groupIdentity) Check(_ context.Context, in *iam.CheckRequest, _ ...grpc.CallOption) (*iam.CheckResponse, error) {
	return &iam.CheckResponse{Decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, Identity: &iam.CheckedIdentity{
		UserId: "8767b332-a783-46d3-a8b8-1a2755469109", Username: "lan", Role: "soc_analyst",
		Ip:     in.GetSession().GetIp(), // Gateway từ chối danh tính có IP khác yêu cầu.
		Action: i.action, AllGroups: len(i.groups) == 0, GroupIds: i.groups,
	}}, nil
}

// TestConsoleFiltersEventsByGroup đi từ HTTP qua Agent Management và Event Search thật tới ClickHouse: chọn nhóm
// cha thì danh sách, số đếm và tệp xuất có sự kiện của nhóm con trong phạm vi, kể cả nhóm vừa xoá; Agent
// Management dừng thì báo lỗi (LLD 9.3 mục 23.4, 27.2).
func TestConsoleFiltersEventsByGroup(t *testing.T) {
	store := newExportLab(t)
	l := startLab(t)
	parent := filterGroup(t, contract.RootGroupID, 0)
	child := filterGroup(t, parent, 0)
	deleted := filterGroup(t, child, 459)
	forgotten := filterGroup(t, parent, 461)
	names := map[string]string{} // event_id sang tên nhóm của sự kiện.
	for i, group := range []struct{ id, name string }{{parent, "cha"}, {child, "con"}, {deleted, "vừa xoá"}, {forgotten, "xoá lâu"}, {uuid.NewString(), "đã mất"}} {
		row := store.at(t, time.Duration(i+1)*time.Minute, group.name, func(r *scanRow) { r.GroupID = group.id })
		names[row.EventID] = group.name
	}

	listener := bufconn.Listen(1 << 20)
	server := grpc.NewServer()
	es.RegisterEventSearchServiceServer(server, store.srv)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	searchConn, err := grpc.NewClient("passthrough:///event-search",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = searchConn.Close() })
	managementConn, err := apigateway.DialAgentManagement(l.managementConfig.GRPCAddr, loadInternalIdentity(t, l.internalIdentities, mtls.APIGateway), 5*time.Second)
	require.NoError(t, err)
	t.Cleanup(func() { _ = managementConn.Close() })
	dist := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dist, "index.html"), []byte("<!doctype html>"), 0o600))
	identity := &groupIdentity{}
	handler, err := apigateway.NewHandler(identity, am.NewAgentAdministrationServiceClient(managementConn), "https://console.test", dist,
		apigateway.WithAgentPolicies(am.NewAgentPolicyServiceClient(managementConn)), apigateway.WithEventSearch(es.NewEventSearchServiceClient(searchConn)))
	require.NoError(t, err)
	post := func(path, fields, group string) *httptest.ResponseRecorder {
		identity.action = map[string]string{"search": "events.read", "exports": "events.export"}[path]
		if group != "" {
			fields += `,"group_id":"` + group + `"`
		}
		r := httptest.NewRequest(http.MethodPost, "/api/v1/events/"+path, strings.NewReader("{"+fields+"}"))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	actor := func() *am.AdminActor {
		return &am.AdminActor{UserId: "8767b332-a783-46d3-a8b8-1a2755469109", Username: "lan", Role: "soc_analyst", Ip: "127.0.0.1",
			AllGroups: len(identity.groups) == 0, GroupIds: identity.groups}
	}

	for _, tt := range []struct {
		name  string
		scope []string
		group string
		want  []string // Mới nhất trước.
	}{
		{"không lọc", nil, "", []string{"cha", "con", "vừa xoá", "xoá lâu", "đã mất"}},
		{"nhóm gốc", nil, contract.RootGroupID, []string{"cha", "con", "vừa xoá", "xoá lâu", "đã mất"}},
		{"nhóm cha", nil, parent, []string{"cha", "con", "vừa xoá"}},
		{"chỉ được cấp nhóm cha", []string{parent}, parent, []string{"cha"}},
		{"được cấp nhóm cha và nhóm cháu", []string{parent, deleted}, parent, []string{"cha", "vừa xoá"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			identity.groups = tt.scope
			w := post("search", `"query":""`, tt.group)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			var found struct {
				Page struct {
					Items []struct {
						ID string `json:"event_id"`
					} `json:"items"`
				} `json:"page"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &found))
			var got []string
			for _, item := range found.Page.Items {
				got = append(got, names[item.ID])
			}
			require.Equal(t, tt.want, got)

			w = post("search", `"query":"class_uid=1007 | stats count by process.cmd_line"`, tt.group)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), fmt.Sprintf(`"total_events":%d`, len(tt.want)))

			w = post("exports", `"query":"","format":"csv"`, tt.group)
			require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
			var job struct {
				ID      string `json:"job_id"`
				GroupID string `json:"group_id"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &job))
			require.Equal(t, tt.group, job.GroupID)
			require.True(t, store.run(t, eventsearch.ExportOptions{}))
			file, err := store.download(t, actor(), job.ID)
			require.NoError(t, err)
			var exported []string
			for _, row := range csvRows(t, file)[1:] {
				exported = append(exported, row[13])
			}
			require.Equal(t, tt.want, exported)
		})
	}

	identity.groups = []string{parent}
	for path, fields := range map[string]string{"search": `"query":""`, "exports": `"query":"","format":"csv"`} {
		w := post(path, fields, child)
		require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
	}

	identity.groups = nil
	l.stopAgentManagement()
	for path, fields := range map[string]string{"search": `"query":""`, "exports": `"query":"","format":"csv"`} {
		for _, group := range []string{parent, contract.RootGroupID} {
			w := post(path, fields, group)
			require.Equal(t, http.StatusServiceUnavailable, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), "Chưa đọc được cây nhóm")
		}
	}
	w := post("exports", `"query":"","format":"csv"`, "")
	require.Equal(t, http.StatusCreated, w.Code, "không lọc theo nhóm thì vẫn tạo được việc xuất: %s", w.Body.String())
}
