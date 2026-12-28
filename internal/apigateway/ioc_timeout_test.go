package apigateway

// Hạn của lời gọi nội bộ (LLD 06.17 mục 19). Kiểm trong gói vì interceptor của kết nối
// không có cửa nào ra ngoài.

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
)

// Chỉ lượt kiểm hay nhập tệp IoC được 20 giây; mọi RPC khác giữ hạn của kết nối.
func TestRPCTimeoutGivesOnlyIocImportLonger(t *testing.T) {
	require.Equal(t, 20*time.Second, rpcTimeout(dev1.DetectionEngineService_ImportIocList_FullMethodName, ruleRPCTimeout))
	require.Equal(t, ruleRPCTimeout, rpcTimeout(dev1.DetectionEngineService_ListIocLists_FullMethodName, ruleRPCTimeout))
}
