package agentmanagement

import (
	"testing"

	"github.com/stretchr/testify/require"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// TestStoredCommandKinds: khả năng Agent khai được bỏ trùng rồi cắt còn 32, để
// một Agent khai quá nhiều vẫn mở được phiên (LLD 9.3 mục 6.3).
func TestStoredCommandKinds(t *testing.T) {
	many := make([]uplink.CommandKind, 0, 80)
	for number := range uplink.CommandKind(40) {
		many = append(many, number+1, number+1) // Mỗi loại khai hai lần.
	}
	first32 := make([]int32, 0, 32)
	for number := range int32(32) {
		first32 = append(first32, number+1)
	}
	for _, tc := range []struct {
		name     string
		declared []uplink.CommandKind
		want     []int32
	}{
		{"Agent bản cũ không khai", nil, []int32{}},
		{"chỉ khai quét", []uplink.CommandKind{1}, []int32{1}},
		{"bỏ số 0 và bản trùng", []uplink.CommandKind{0, 1, 1, 0}, []int32{1}},
		{"giữ số server chưa biết", []uplink.CommandKind{1, 2, 900}, []int32{1, 2, 900}},
		{"khai 40 loại thì giữ 32 loại đầu", many, first32},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, storedCommandKinds(tc.declared))
		})
	}
}
