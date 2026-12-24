package eventsearch

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestProjectOCSFKeepsParentCreatedTime: chi tiết sự kiện và tệp JSON xuất ra chỉ giữ trường
// có trong danh sách cho phép. Giờ tạo của tiến trình cha (LLD 9.9 mục 9.1) phải nằm trong
// danh sách; trường lạ của cùng đối tượng vẫn bị bỏ, vì JSON trong kho đến từ Agent.
func TestProjectOCSFKeepsParentCreatedTime(t *testing.T) {
	got, err := projectOCSF(`{"process":{"pid":4100,"parent_process":{"pid":4000,"created_time":1764575700000,"cmd_line":"cmd.exe"}},"actor":{"process":{"pid":4000,"created_time":1}}}`)

	require.NoError(t, err)
	require.JSONEq(t, `{"process":{"pid":4100,"parent_process":{"pid":4000,"created_time":1764575700000}},"actor":{"process":{"pid":4000}}}`, string(got))
}
