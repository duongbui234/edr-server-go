package integrationservice_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// TestOverviewOfNewInstallSaysSIEMNotConfigured: kho vừa dựng, chưa ai khai SIEM,
// thì cả ba vai trò đều thấy "chưa khai" và không có số liệu gửi nào.
func TestOverviewOfNewInstallSaysSIEMNotConfigured(t *testing.T) {
	t.Parallel()
	client := newLab(t).client(t, mtls.APIGateway)
	for _, role := range []string{auth.RoleAdministrator, auth.RoleSOCAnalyst, auth.RoleReadOnly} {
		got, err := client.GetOverview(t.Context(), &integrationv1.GetOverviewRequest{Actor: actor(role)})
		require.NoError(t, err, role)
		siem := got.GetSiem()
		require.Equal(t, integrationv1.ConnectionState_CONNECTION_STATE_NOT_CONFIGURED, siem.GetState(), role)
		require.Nil(t, siem.GetUpdatedAt(), "chưa có luồng gửi nào để cập nhật")
		require.Nil(t, siem.LastSentAt, role)
		require.Empty(t, siem.GetLastErrorCode(), role)
		require.Zero(t, siem.GetPendingMessages(), role)
		require.Empty(t, siem.GetGaps(), role)
		require.Nil(t, siem.GetResend(), role)
	}
}

// TestOverviewRefusesActorTheGatewayDidNotVerify: service tự kiểm lại người gọi, nên
// yêu cầu thiếu hoặc sai danh tính bị từ chối dù đến từ đúng API Gateway.
func TestOverviewRefusesActorTheGatewayDidNotVerify(t *testing.T) {
	t.Parallel()
	client := newLab(t).client(t, mtls.APIGateway)
	tests := []struct {
		name string                 // Tên ca.
		edit func(a *am.AdminActor) // Làm hỏng một trường của actor hợp lệ; nil nghĩa là không gửi actor.
	}{
		{name: "không có actor"},
		{name: "vai trò lạ", edit: func(a *am.AdminActor) { a.Role = "root" }},
		{name: "không có vai trò", edit: func(a *am.AdminActor) { a.Role = "" }},
		{name: "ID tài khoản sai", edit: func(a *am.AdminActor) { a.UserId = "admin" }},
		{name: "ID tài khoản rỗng", edit: func(a *am.AdminActor) { a.UserId = uuid.Nil.String() }},
		{name: "IP sai", edit: func(a *am.AdminActor) { a.Ip = "localhost" }},
		{name: "IP kèm zone", edit: func(a *am.AdminActor) { a.Ip = "fe80::1%eth0" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var who *am.AdminActor
			if tt.edit != nil {
				who = actor(auth.RoleAdministrator)
				tt.edit(who)
			}
			_, err := client.GetOverview(t.Context(), &integrationv1.GetOverviewRequest{Actor: who})
			require.Equal(t, codes.PermissionDenied, status.Code(err))
		})
	}
}

// TestOnlyAPIGatewayMayCall: một dịch vụ nội bộ khác, có chứng chỉ hợp lệ do cùng
// Internal CA cấp, vẫn không gọi được.
func TestOnlyAPIGatewayMayCall(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	for _, caller := range []string{mtls.AgentGateway, mtls.DetectionEngine} {
		_, err := l.client(t, caller).GetOverview(t.Context(), &integrationv1.GetOverviewRequest{Actor: actor(auth.RoleAdministrator)})
		require.Equal(t, codes.Unavailable, status.Code(err), "%s phải bị từ chối ngay ở bắt tay mTLS", caller)
	}
}

// TestOtherRPCsAreNotImplementedYet: cấu hình, bản thử và gửi lại chưa làm. Chúng trả
// UNIMPLEMENTED, không phải PERMISSION_DENIED, tức bảng quyền RPC đã cho API Gateway đi qua.
func TestOtherRPCsAreNotImplementedYet(t *testing.T) {
	t.Parallel()
	client := newLab(t).client(t, mtls.APIGateway)
	admin := actor(auth.RoleAdministrator)
	calls := map[string]func() error{
		"GetSiemConfig": func() error {
			_, err := client.GetSiemConfig(t.Context(), &integrationv1.GetSiemConfigRequest{Actor: admin})
			return err
		},
		"SaveSiemConfig": func() error {
			_, err := client.SaveSiemConfig(t.Context(), &integrationv1.SaveSiemConfigRequest{Actor: admin})
			return err
		},
		"TestSiem": func() error {
			_, err := client.TestSiem(t.Context(), &integrationv1.TestSiemRequest{Actor: admin})
			return err
		},
		"StartSiemResend": func() error {
			_, err := client.StartSiemResend(t.Context(), &integrationv1.StartSiemResendRequest{Actor: admin})
			return err
		},
		"CancelSiemResend": func() error {
			_, err := client.CancelSiemResend(t.Context(), &integrationv1.CancelSiemResendRequest{Actor: admin})
			return err
		},
	}
	for name, call := range calls {
		require.Equal(t, codes.Unimplemented, status.Code(call()), name)
	}
}

// TestOverviewIsUnavailableWhenStoreCannotBeRead: kho hỏng thì trả UNAVAILABLE để
// Console nói "không lấy được tình trạng", và thông điệp không lộ chi tiết của kho.
func TestOverviewIsUnavailableWhenStoreCannotBeRead(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	client := l.client(t, mtls.APIGateway)
	require.NoError(t, l.runtime.Close()) // Mọi truy vấn từ đây lỗi, như khi PostgreSQL không tới được.
	_, err := client.GetOverview(t.Context(), &integrationv1.GetOverviewRequest{Actor: actor(auth.RoleReadOnly)})
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.NotContains(t, status.Convert(err).Message(), "sql")
}

// TestOverviewDoesNotClaimUnconfiguredWhenConfigExists: chỉ xảy ra khi bản mới hơn đã
// lưu cấu hình rồi bị hạ về bản này. Nói "chưa khai" lúc đó là nói sai.
func TestOverviewDoesNotClaimUnconfiguredWhenConfigExists(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	_, err := l.admin.ExecContext(t.Context(), `INSERT INTO siem_config (version, host, port, min_severity, updated_at, updated_by)
		VALUES (1, 'siem.lab', 6514, 2, now(), gen_random_uuid())`)
	require.NoError(t, err)
	_, err = l.client(t, mtls.APIGateway).GetOverview(t.Context(), &integrationv1.GetOverviewRequest{Actor: actor(auth.RoleAdministrator)})
	require.Equal(t, codes.Unimplemented, status.Code(err))
}
