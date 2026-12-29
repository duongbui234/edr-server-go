package apigateway

// Hạn của lời gọi nội bộ (LLD 06.17 mục 19). Kiểm trong gói vì interceptor của kết nối
// không có cửa nào ra ngoài.

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
)

// Chỉ hai RPC mang tệp lớn được 20 giây: nhập tệp IoC và gửi một phần của gói cập nhật (LLD
// 06.20 mục 9.5). Mọi RPC khác giữ hạn của kết nối.
func TestRPCTimeoutGivesOnlyUploadsLonger(t *testing.T) {
	require.Equal(t, 20*time.Second, rpcTimeout(updatev1.PackageAdminService_AppendUpload_FullMethodName, packageRPCTimeout))
	require.Equal(t, packageRPCTimeout, rpcTimeout(updatev1.PackageAdminService_BeginUpload_FullMethodName, packageRPCTimeout))
	require.Equal(t, 20*time.Second, rpcTimeout(dev1.DetectionEngineService_ImportIocList_FullMethodName, ruleRPCTimeout))
	require.Equal(t, ruleRPCTimeout, rpcTimeout(dev1.DetectionEngineService_ListIocLists_FullMethodName, ruleRPCTimeout))
}
