package detectionengine

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// TestRPCPolicyNamesOneCallerForEveryMethod đi qua mọi RPC khai trong ba hợp đồng của cổng gRPC.
// Bảng quyền từ chối RPC không có tên, nên RPC thêm vào proto mà quên khai ở bảng
// sẽ luôn trả PERMISSION_DENIED khi chạy thật dù handler đúng. Integration Service chỉ được gọi hai RPC danh sách của
// nguồn (06.17 mục 25.3): thêm RPC khác cho nó thì một Integration Service bị chiếm nhập hay thu hồi được IoC. Update
// Service chỉ được giao gói luật, không được áp dụng (06.16 mục 24.3).
func TestRPCPolicyNamesOneCallerForEveryMethod(t *testing.T) {
	t.Parallel()
	sourceMethods := map[string]bool{"ApplySourceIocList": true, "DeleteSourceIocList": true}
	policy := rpcPolicy()
	total := 0
	for _, desc := range []grpc.ServiceDesc{
		dev1.DetectionEngineService_ServiceDesc, dev1.RulePackageService_ServiceDesc, dev1.RulePackageAdminService_ServiceDesc,
	} {
		var methods []string
		for _, method := range desc.Methods {
			methods = append(methods, method.MethodName)
		}
		for _, stream := range desc.Streams {
			methods = append(methods, stream.StreamName)
		}
		require.NotEmpty(t, methods)
		for _, method := range methods {
			want := mtls.APIGateway
			switch {
			case sourceMethods[method]:
				want = mtls.IntegrationService
			case desc.ServiceName == dev1.RulePackageService_ServiceDesc.ServiceName:
				want = mtls.UpdateService
			}
			require.Equal(t, []string{want}, policy["/"+desc.ServiceName+"/"+method], method)
		}
		total += len(methods)
	}
	require.Len(t, policy, total, "bảng quyền không giữ tên RPC đã bỏ khỏi hợp đồng")
}
