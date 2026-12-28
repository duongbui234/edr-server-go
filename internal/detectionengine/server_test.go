package detectionengine

import (
	"testing"

	"github.com/stretchr/testify/require"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// TestRPCPolicyNamesOneCallerForEveryMethod đi qua mọi RPC khai trong hợp đồng.
// Bảng quyền từ chối RPC không có tên, nên RPC thêm vào proto mà quên khai ở bảng
// sẽ luôn trả PERMISSION_DENIED khi chạy thật dù handler đúng. Integration Service chỉ được gọi hai RPC danh sách của
// nguồn (06.17 mục 25.3): thêm RPC khác cho nó thì một Integration Service bị chiếm nhập hay thu hồi được IoC.
func TestRPCPolicyNamesOneCallerForEveryMethod(t *testing.T) {
	t.Parallel()
	desc := dev1.DetectionEngineService_ServiceDesc
	var methods []string
	for _, method := range desc.Methods {
		methods = append(methods, method.MethodName)
	}
	for _, stream := range desc.Streams {
		methods = append(methods, stream.StreamName)
	}
	require.NotEmpty(t, methods)

	sourceMethods := map[string]bool{"ApplySourceIocList": true, "DeleteSourceIocList": true}
	policy := rpcPolicy()
	for _, method := range methods {
		want := mtls.APIGateway
		if sourceMethods[method] {
			want = mtls.IntegrationService
		}
		require.Equal(t, []string{want}, policy["/"+desc.ServiceName+"/"+method], method)
	}
	require.Len(t, policy, len(methods), "bảng quyền không giữ tên RPC đã bỏ khỏi hợp đồng")
}
