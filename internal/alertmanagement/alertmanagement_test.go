package alertmanagement

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// TestRunRejectsShortRetention kiểm hạn lưu dưới 240 giờ bị từ chối lúc khởi
// động: ngắn hơn thời gian sống của bản ghi trên topic thì đọc lại topic sẽ dựng
// lại cảnh báo đã xoá thành cảnh báo mới.
func TestRunRejectsShortRetention(t *testing.T) {
	err := Run(t.Context(), nil, Config{Retention: 240*time.Hour - time.Second})
	require.ErrorContains(t, err, "EDR_ALERT_MANAGEMENT_RETENTION")
}

// TestRunRejectsRetentionPastDeletedGroups kiểm trần 400 ngày của hạn lưu (LLD 9.3 mục 28): cây nhóm
// chỉ nhớ nhóm đã xoá trong 460 ngày, nên giữ cảnh báo quá lâu thì lọc theo nhóm cha sẽ thiếu mà không báo gì.
func TestRunRejectsRetentionPastDeletedGroups(t *testing.T) {
	const day = 24 * time.Hour
	for _, retention := range []time.Duration{401 * day, 400*day + time.Second} {
		err := Run(t.Context(), nil, Config{Retention: retention})
		require.ErrorContains(t, err, "EDR_ALERT_MANAGEMENT_RETENTION")
		require.ErrorContains(t, err, "400 ngày", "người vận hành phải biết đặt lại bao nhiêu")
	}
	// Đúng 400 ngày thì qua bước này và dừng ở bước sau: test không cấp chứng chỉ nội bộ.
	err := Run(t.Context(), nil, Config{Retention: 400 * day})
	require.Error(t, err)
	require.NotContains(t, err.Error(), "EDR_ALERT_MANAGEMENT_RETENTION")
}

// TestCommandRejectsUnknownArguments kiểm gõ sai lệnh thì in cách dùng, không mở
// database và không làm gì.
func TestCommandRejectsUnknownArguments(t *testing.T) {
	require.False(t, IsCommand(nil), "không có tham số là chạy dịch vụ")
	require.False(t, IsCommand([]string{"healthcheck"}), "khung chạy chung xử lý healthcheck")
	for _, args := range [][]string{{"migrate", "x"}, {"rejects"}, {"rejects", "delete"}, {"rejects", "list", "x"}, {"serve"}} {
		require.True(t, IsCommand(args), args)
		var out bytes.Buffer
		require.ErrorContains(t, Command(t.Context(), args, &out), "dùng:", args)
		require.Empty(t, out.String())
	}
}

// TestCommandNeedsDatabaseURL kiểm thiếu chuỗi kết nối thì lỗi nêu đúng tên biến.
func TestCommandNeedsDatabaseURL(t *testing.T) {
	t.Setenv(DatabaseEnv, "")
	for _, args := range [][]string{{"migrate"}, {"rejects", "list"}, {"rejects", "retry"}} {
		require.ErrorContains(t, Command(t.Context(), args, &bytes.Buffer{}), DatabaseEnv, args)
	}
}

// TestRPCPolicyAllowsAPIGatewayOnEveryMethod đi qua mọi RPC khai trong hợp đồng.
// Bảng quyền từ chối RPC không có tên, nên RPC thêm vào proto mà quên khai ở bảng
// sẽ luôn trả PERMISSION_DENIED khi chạy thật dù handler đúng.
func TestRPCPolicyAllowsAPIGatewayOnEveryMethod(t *testing.T) {
	t.Parallel()
	policy := rpcPolicy()
	var total int // Số RPC của mọi service mà cổng này phục vụ.
	for _, desc := range []grpc.ServiceDesc{alertsv1.AlertManagementService_ServiceDesc, alertsv1.EmailRuleService_ServiceDesc} {
		var methods []string
		for _, method := range desc.Methods {
			methods = append(methods, method.MethodName)
		}
		for _, stream := range desc.Streams {
			methods = append(methods, stream.StreamName)
		}
		require.NotEmpty(t, methods)
		for _, method := range methods {
			require.Equal(t, []string{mtls.APIGateway}, policy["/"+desc.ServiceName+"/"+method], method)
		}
		total += len(methods)
	}
	require.Len(t, policy, total, "bảng quyền không giữ tên RPC đã bỏ khỏi hợp đồng")
}
