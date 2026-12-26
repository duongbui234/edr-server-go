package integration

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// TestEnrollmentTokenCLI đi qua lệnh của lab với role runtime. Nhóm phải
// được tạo trước, cờ sai bị từ chối và chỉ cấp thành công mới in bí mật.
func TestEnrollmentTokenCLI(t *testing.T) {
	t.Setenv("EDR_AGENT_MANAGEMENT_DATABASE_URL", managementRuntimeDSN)
	group := "CLI " + uuid.NewString()
	var output bytes.Buffer
	issue := []string{"token", "create", "--group", group}
	err := agentmanagement.Command(t.Context(), issue, &output)
	require.Equal(t, codes.NotFound, status.Code(err))
	require.Zero(t, output.Len())
	require.NoError(t, agentmanagement.Command(t.Context(), []string{"group", "create", "--name", group}, &output))
	output.Reset()
	for _, flags := range [][]string{{"--max-uses", "0"}, {"--ttl", "-1m"}} {
		err := agentmanagement.Command(t.Context(), append(issue, flags...), &output)
		require.Equal(t, codes.InvalidArgument, status.Code(err))
		require.Zero(t, output.Len())
	}
	require.NoError(t, agentmanagement.Command(t.Context(), issue, &output))
	secret := strings.TrimSpace(output.String())
	require.True(t, strings.HasPrefix(secret, "edrenr_") && !strings.ContainsRune(secret, '\n'), "CLI phải in đúng một token")
	enrolledAgent(t, startLab(t), secret)
}

// TestEnrollmentTokenAdministration kiểm RPC quản trị từ chứng chỉ Gateway
// và theo dõi token qua một lần đăng ký, thu hồi và mở phiên bằng chứng chỉ đã cấp.
//
// Không song song: CreateAgentGroup tính lại policy đích của cả cây nhóm trong database dùng chung, xem machineMoveGroup.
func TestEnrollmentTokenAdministration(t *testing.T) {
	l := startLab(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	actor := &am.AdminActor{UserId: uuid.NewString(), Role: "administrator", AllGroups: true, Ip: "127.0.0.1"}
	untrusted := am.NewAgentAdministrationServiceClient(l.agentManagement)
	if _, err := untrusted.ListAgentGroups(ctx, &am.ListAgentGroupsRequest{Actor: actor}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("RPC của Agent Gateway: %v", err)
	}

	api := loadInternalIdentity(t, l.internalIdentities, mtls.APIGateway)
	conn, err := grpc.NewClient(l.managementConfig.GRPCAddr, grpc.WithTransportCredentials(credentials.NewTLS(api.ClientTLS(mtls.AgentManagement))))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	client := am.NewAgentAdministrationServiceClient(conn)
	group, err := client.CreateAgentGroup(ctx, &am.CreateAgentGroupRequest{Actor: actor, Name: " Kế toán " + uuid.NewString() + " "})
	if err != nil || !strings.HasPrefix(group.GetGroup().GetName(), "Kế toán ") {
		t.Fatalf("tạo nhóm: %v", err)
	}
	groupID := group.Group.GroupId
	limited := &am.AdminActor{UserId: actor.UserId, Role: actor.Role, GroupIds: []string{uuid.NewString()}, Ip: actor.Ip}
	groups, err := client.ListAgentGroups(ctx, &am.ListAgentGroupsRequest{Actor: limited})
	if err != nil || len(groups.GetItems()) != 0 {
		t.Fatalf("đọc nhóm ngoài phạm vi: số nhóm %d, lỗi %v", len(groups.GetItems()), err)
	}
	input := &am.CreateEnrollmentTokenRequest{Actor: limited, GroupId: groupID, ExpiresAt: timestamppb.New(time.Now().Add(time.Hour)), MaxUses: 2}
	if _, err := client.CreateEnrollmentToken(ctx, input); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("cấp ngoài nhóm: %v", err)
	}
	input.Actor = actor
	created, err := client.CreateEnrollmentToken(ctx, input)
	if err != nil || !strings.HasPrefix(created.GetEnrollmentToken(), "edrenr_") ||
		created.GetToken().GetCreatedBy() != actor.UserId {
		t.Fatalf("cấp token: %v", err)
	}
	identity, state := enrolledAgent(t, l, created.EnrollmentToken)
	list, err := client.ListEnrollmentTokens(ctx, &am.ListEnrollmentTokensRequest{Actor: actor, GroupId: groupID})
	if err != nil || len(list.GetItems()) != 1 || list.Items[0].UsedCount != 1 || list.Items[0].Status != "active" {
		t.Fatalf("danh sách sau đăng ký: %v, lỗi %v", list, err)
	}
	// Không có bộ lọc group_id thì RPC vẫn phải áp phạm vi của người gọi.
	scopedList, err := client.ListEnrollmentTokens(ctx, &am.ListEnrollmentTokensRequest{Actor: limited})
	require.NoError(t, err)
	require.Empty(t, scopedList.GetItems())
	revoke := &am.RevokeEnrollmentTokenRequest{Actor: limited, TokenId: created.Token.TokenId}
	if _, err := client.RevokeEnrollmentToken(ctx, revoke); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("thu hồi ngoài nhóm: %v", err)
	}
	revoke.Actor = actor
	result, err := client.RevokeEnrollmentToken(ctx, revoke)
	if err != nil || result.GetToken().GetStatus() != "revoked" {
		t.Fatalf("thu hồi: %v", err)
	}
	replay, err := client.RevokeEnrollmentToken(ctx, revoke)
	if err != nil || !replay.GetToken().GetRevokedAt().AsTime().Equal(result.Token.RevokedAt.AsTime()) {
		t.Fatalf("gửi lại lệnh thu hồi: %v", err)
	}
	_, _, err = agentsim.EnsureEnrolled(ctx, l.simConfig(created.EnrollmentToken), openState(t))
	wantEnrollError(t, err, codes.PermissionDenied, "TOKEN_INVALID")
	session := openSession(t, l, identity, state)
	session.Close()
}
