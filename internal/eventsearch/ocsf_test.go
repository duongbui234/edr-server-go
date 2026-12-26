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

// TestProjectOCSFKeepsProtectionFields: các trường của tệp cách ly, bản kê và lần chạy bị chặn (LLD 9.4 mục 8.2) ra
// tới chi tiết sự kiện và tệp xuất. Trường không có trong danh sách vẫn bị bỏ, kể cả khi nằm trong đối tượng mới,
// vì JSON trong kho đến từ Agent.
func TestProjectOCSFKeepsProtectionFields(t *testing.T) {
	for name, tt := range map[string]struct{ raw, want string }{
		"tệp cách ly": {
			`{"class_uid":7002,"file":{"name":"hoadon.dll","path":"C:\\a.dll","size":0,"hashes":[{"algorithm_id":3,"value":"5e88"}]},"edr":{"item_id":"Q1","detection_type":"LabTrojan","queue_epoch":"00"}}`,
			`{"class_uid":7002,"file":{"name":"hoadon.dll","path":"C:\\a.dll","size":0,"hashes":[{"algorithm_id":3,"value":"5e88"}]},"edr":{"item_id":"Q1","detection_type":"LabTrojan"}}`,
		},
		"bản kê": {
			`{"class_uid":5001,"device":{"uid":"x"},"edr":{"inventory":{"uid":"I1","part":2,"part_count":3,"num_items":0,"items":[{"file_name":"bi-mat.txt"}]}}}`,
			`{"class_uid":5001,"edr":{"inventory":{"uid":"I1","part":2,"part_count":3,"num_items":0}}}`,
		},
		"lần chạy bị chặn": {
			`{"class_uid":1007,"status_id":2,"disposition_id":2,"edr":{"app_block":{"kind":"sha256","value":"5e88","attempts":4,"note":"nội bộ"}}}`,
			`{"class_uid":1007,"status_id":2,"disposition_id":2,"edr":{"app_block":{"kind":"sha256","value":"5e88","attempts":4}}}`,
		},
		"tin gỡ Agent (LLD 9.7 mục 8.5)": {
			`{"class_uid":6002,"activity_id":2,"app":{"name":"EDR Agent","vendor_name":"EDR Server","uid":"nội bộ"},"edr":{"uninstall":{"code_expires_at":1764662400000,"code":"10G7"}}}`,
			`{"class_uid":6002,"activity_id":2,"app":{"name":"EDR Agent","vendor_name":"EDR Server"},"edr":{"uninstall":{"code_expires_at":1764662400000}}}`,
		},
		"sai hình dạng": {`{"edr":{"detection_type":{"a":1},"inventory":"I1","app_block":["x"]}}`, `{"edr":{"app_block":[]}}`},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := projectOCSF(tt.raw)
			require.NoError(t, err)
			require.JSONEq(t, tt.want, string(got))
		})
	}
}
