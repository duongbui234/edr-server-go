package integration

import (
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// groupFilterClient mở AgentPolicyService của Agent Management đang chạy ở l, bằng danh tính mTLS của API
// Gateway: đúng đường mà bộ lọc Cảnh báo và Sự kiện dùng (LLD 9.3 mục 23.4).
func groupFilterClient(t *testing.T, l *lab) am.AgentPolicyServiceClient {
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
// nhóm xoá trong 400 ngày gần nhất; nhóm gốc là không lọc (LLD 9.3 mục 23.4).
func TestResolveGroupFilter(t *testing.T) {
	t.Parallel()
	client := groupFilterClient(t, startLab(t))
	root := contract.RootGroupID
	parent := filterGroup(t, root, 0)
	child := filterGroup(t, parent, 0)
	grandchild := filterGroup(t, child, 0)
	deleted := filterGroup(t, parent, 399)
	forgotten := filterGroup(t, parent, 401)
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
	client := groupFilterClient(t, l)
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
