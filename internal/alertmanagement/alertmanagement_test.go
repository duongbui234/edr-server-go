package alertmanagement

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestRunRejectsShortRetention kiểm hạn lưu dưới 240 giờ bị từ chối lúc khởi
// động: ngắn hơn thời gian sống của bản ghi trên topic thì đọc lại topic sẽ dựng
// lại cảnh báo đã xoá thành cảnh báo mới.
func TestRunRejectsShortRetention(t *testing.T) {
	err := Run(t.Context(), nil, Config{Retention: 240*time.Hour - time.Second})
	require.ErrorContains(t, err, "EDR_ALERT_MANAGEMENT_RETENTION")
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
