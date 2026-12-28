package integration

import (
	"log/slog"
	"net"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// directoryClients chạy một tiến trình Agent Management trên database của l và trả hai client của
// GroupDirectoryService: một bằng cặp khoá gọi đi của Alert Management (bên được phép), một bằng danh tính API
// Gateway (bên không được phép).
func (l *groupTreeLab) directoryClients() (alerts, gateway am.GroupDirectoryServiceClient) {
	l.t.Helper()
	srv := agentmanagement.NewGRPCServer(l.runtime, l.ca, loadInternalIdentity(l.t, l.identities, mtls.AgentManagement), agentmanagement.ServerOptions{
		AgentCertTTL: time.Hour, // Không dùng trong bài này nhưng server đòi.
		Log:          slog.New(slog.DiscardHandler),
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(l.t, err)
	go func() { _ = srv.Serve(listener) }()
	l.t.Cleanup(srv.Stop)
	dial := func(identity *mtls.Identity) am.GroupDirectoryServiceClient {
		conn, err := grpc.NewClient(listener.Addr().String(),
			grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.AgentManagement))))
		require.NoError(l.t, err)
		l.t.Cleanup(func() { _ = conn.Close() })
		return am.NewGroupDirectoryServiceClient(conn)
	}
	// Alert Management gọi bằng cặp khoá ClientAuth riêng, nằm trong thư mục con "client".
	pair := filepath.Join(mtls.AlertManagement, mtls.ClientPairDir)
	dir := filepath.Join(l.identities, pair)
	caller, err := mtls.Load(filepath.Join(dir, "ca.crt"), filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"), mtls.AlertManagement)
	require.NoError(l.t, err)
	return dial(caller), dial(loadInternalIdentity(l.t, l.identities, mtls.APIGateway))
}

// TestGroupDirectoryReturnsWholeTreeToAlertManagement: Alert Management chép được cả cây, gồm nhóm cha thật và
// nhóm đã xoá; dấu không đổi thì không gửi lại cây; bên khác không gọi được (06.19 mục 20, 22.2).
func TestGroupDirectoryReturnsWholeTreeToAlertManagement(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	alerts, gateway := l.directoryClients()

	finance := l.group("Kế toán", "")
	warehouse := l.group("Kế toán kho", finance)
	gone := l.group("Đã giải thể", finance)
	require.NoError(t, l.remove(commandActor("administrator"), gone, 1))
	old := l.group("Xoá từ lâu", "")
	l.exec(`UPDATE agent_group SET deleted_at = now() - interval '461 days' WHERE group_id = $1`, old)

	_, err := gateway.GetGroupDirectory(t.Context(), &am.GetGroupDirectoryRequest{})
	require.Equal(t, codes.PermissionDenied, status.Code(err), "chỉ Alert Management được đọc cây này: %v", err)

	first, err := alerts.GetGroupDirectory(t.Context(), &am.GetGroupDirectoryRequest{})
	require.NoError(t, err)
	require.False(t, first.GetUnchanged())
	require.Regexp(t, "^[0-9a-f]{64}$", first.GetFingerprint())
	got := map[string]string{}
	for _, g := range first.GetGroups() {
		state := "dùng"
		if g.GetDeleted() {
			state = "xoá"
		}
		got[g.GetGroupId()] = g.GetName() + "|" + g.GetParentId() + "|" + state
	}
	require.Equal(t, map[string]string{
		rootGroup: "Toàn tổ chức||dùng",
		finance:   "Kế toán|" + rootGroup + "|dùng",
		warehouse: "Kế toán kho|" + finance + "|dùng",
		gone:      "Đã giải thể|" + finance + "|xoá", // Vẫn biết nhóm cha thật của nhóm đã xoá.
	}, got, "nhóm xoá quá 460 ngày không còn trong danh sách")
	require.Equal(t, gone, first.GetGroups()[len(first.GetGroups())-1].GetGroupId(), "nhóm đã xoá đứng sau nhóm đang dùng")

	again, err := alerts.GetGroupDirectory(t.Context(), &am.GetGroupDirectoryRequest{KnownFingerprint: first.GetFingerprint()})
	require.NoError(t, err)
	require.True(t, again.GetUnchanged())
	require.Equal(t, first.GetFingerprint(), again.GetFingerprint())
	require.Empty(t, again.GetGroups())

	// Đổi tên, dời và xoá đều làm dấu đổi, nên bản chép được gửi lại.
	_, err = l.rename(commandActor("administrator"), warehouse, "Kho tổng", 1)
	require.NoError(t, err)
	renamed, err := alerts.GetGroupDirectory(t.Context(), &am.GetGroupDirectoryRequest{KnownFingerprint: first.GetFingerprint()})
	require.NoError(t, err)
	require.False(t, renamed.GetUnchanged())
	require.NotEqual(t, first.GetFingerprint(), renamed.GetFingerprint())
	require.NotEmpty(t, renamed.GetGroups())
}

// TestGroupDirectoryKeepsNewestDeletedGroups: quá 10.000 nhóm đã xoá thì giữ những nhóm xoá gần nhất, để một lần
// trả lời không lớn quá trần nhận của Alert Management (06.19 mục 22.2).
func TestGroupDirectoryKeepsNewestDeletedGroups(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	alerts, _ := l.directoryClients()
	// Ghi thẳng: tạo 10.001 nhóm qua RPC mất quá lâu. Nhóm n bị xoá cách đây n giây.
	l.exec(`INSERT INTO agent_group (group_id, name, deleted_at)
		SELECT gen_random_uuid(), 'xoá ' || n, now() - n * interval '1 second' FROM generate_series(1, 10001) n`)

	out, err := alerts.GetGroupDirectory(t.Context(), &am.GetGroupDirectoryRequest{})
	require.NoError(t, err)
	require.Len(t, out.GetGroups(), 1+10000, "nhóm gốc và 10.000 nhóm xoá gần nhất")
	names := make([]string, 0, len(out.GetGroups()))
	for _, g := range out.GetGroups() {
		names = append(names, g.GetName())
	}
	require.Equal(t, "xoá 1", names[1], "xoá gần nhất đứng trước")
	require.False(t, slices.Contains(names, "xoá 10001"), "nhóm xoá lâu nhất bị bỏ")
}
