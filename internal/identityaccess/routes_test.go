package identityaccess

import (
	"testing"

	"github.com/stretchr/testify/require"
	healthv1 "google.golang.org/grpc/health/grpc_health_v1"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	alerts "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	rules "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// TestWhoReadsAlertsAlsoReadsRules: Alert Management cho mọi người xem được cảnh báo thấy
// luôn cảnh báo tình trạng phát hiện, vì ai xem được cảnh báo cũng xem được luật (06.19 mục
// 6.1). Bảng quyền đổi khác đi thì phải xét lại điều đó.
func TestWhoReadsAlertsAlsoReadsRules(t *testing.T) {
	require.Subset(t, actionRoles[rules.RulesRead], actionRoles[alerts.AlertsRead])
}

// TestGatewayPolicyCoversEveryRPC: RPC một phản hồi lẫn RPC stream đều phải có
// trong bảng quyền mTLS; thiếu thì API Gateway bị từ chối khi chạy thật, mà các
// ca thử qua bufconn không thấy.
func TestGatewayPolicyCoversEveryRPC(t *testing.T) {
	policy := gatewayPolicy()
	prefix := "/" + iam.IdentityAccessService_ServiceDesc.ServiceName + "/"
	want := []string{healthv1.Health_Check_FullMethodName}
	for _, method := range iam.IdentityAccessService_ServiceDesc.Methods {
		want = append(want, prefix+method.MethodName)
	}
	require.NotEmpty(t, iam.IdentityAccessService_ServiceDesc.Streams, "ExportAuditRecords là RPC stream")
	for _, stream := range iam.IdentityAccessService_ServiceDesc.Streams {
		want = append(want, prefix+stream.StreamName)
	}
	require.Len(t, policy, len(want))
	for _, rpc := range want {
		require.Equal(t, []string{mtls.APIGateway}, policy[rpc], rpc)
	}
}
