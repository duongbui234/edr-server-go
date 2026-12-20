package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestClickHouseEndpointNamesTheFailedCondition kiểm mỗi điều kiện của
// EDR_EVENT_SINK_CLICKHOUSE_ENDPOINT có thông báo riêng (CODING_STANDARDS
// "Cấu hình": điều kiện kiểm khớp thông báo lỗi), để người vận hành biết
// phần nào của URL cần sửa.
func TestClickHouseEndpointNamesTheFailedCondition(t *testing.T) {
	for _, tc := range []struct {
		name   string
		raw    string
		secure bool
		want   string // Đoạn phải có trong thông báo lỗi; rỗng là URL hợp lệ.
	}{
		{name: "https khi bật bảo mật", raw: "https://clickhouse:8443", secure: true},
		{name: "http khi tắt bảo mật", raw: "http://clickhouse:8123", secure: false},
		{name: "http khi bật bảo mật", raw: "http://clickhouse:8123", secure: true, want: "phải dùng https khi bật bảo mật"},
		{name: "lược đồ lạ khi tắt bảo mật", raw: "ftp://clickhouse:21", secure: false, want: "phải dùng http hoặc https"},
		{name: "thiếu host", raw: "https:///", secure: true, want: "thiếu host"},
		{name: "có tên người dùng", raw: "https://u@clickhouse:8443", secure: true, want: "không được chứa tên người dùng hay mật khẩu"},
		{name: "có query", raw: "https://clickhouse:8443/?database=edr", secure: true, want: "không được có query hay fragment"},
		{name: "có fragment", raw: "https://clickhouse:8443/#x", secure: true, want: "không được có query hay fragment"},
		{name: "không phân tích được", raw: "https://clickhouse:port", secure: true, want: "không phải URL hợp lệ"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			endpoint, err := clickHouseEndpoint(tc.raw, tc.secure)
			if tc.want == "" {
				require.NoError(t, err)
				require.Equal(t, tc.raw, endpoint.String())
				return
			}
			require.ErrorContains(t, err, "EDR_EVENT_SINK_CLICKHOUSE_ENDPOINT")
			require.ErrorContains(t, err, tc.want)
		})
	}
}
