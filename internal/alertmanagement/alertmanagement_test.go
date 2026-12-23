package alertmanagement

import (
	"testing"

	"github.com/stretchr/testify/require"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// TestRPCPolicyAllowsAPIGatewayOnEveryMethod đi qua mọi RPC khai trong hợp đồng.
// Bảng quyền từ chối RPC không có tên, nên RPC thêm vào proto mà quên khai ở bảng
// sẽ luôn trả PERMISSION_DENIED khi chạy thật dù handler đúng.
func TestRPCPolicyAllowsAPIGatewayOnEveryMethod(t *testing.T) {
	t.Parallel()
	desc := alertsv1.AlertManagementService_ServiceDesc
	var methods []string
	for _, method := range desc.Methods {
		methods = append(methods, method.MethodName)
	}
	for _, stream := range desc.Streams {
		methods = append(methods, stream.StreamName)
	}
	require.NotEmpty(t, methods)

	policy := rpcPolicy()
	for _, method := range methods {
		require.Equal(t, []string{mtls.APIGateway}, policy["/"+desc.ServiceName+"/"+method], method)
	}
	require.Len(t, policy, len(methods), "bảng quyền không giữ tên RPC đã bỏ khỏi hợp đồng")
}
