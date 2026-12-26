package agentmanagementcontract

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCleanLifecycleReason(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, raw, want string
		ok              bool
	}{
		{"cắt khoảng trắng hai đầu", "  thanh lý, biên bản 12 \t", "thanh lý, biên bản 12", true},
		{"đúng 500 ký tự có dấu", strings.Repeat("ư", 500), strings.Repeat("ư", 500), true},
		{"501 ký tự", strings.Repeat("ư", 501), "", false},
		{"rỗng", "", "", false},
		{"chỉ có khoảng trắng", " \u00a0\t", "", false},
		{"xuống dòng", "a\nb", "", false},
		{"ngắt dòng Unicode", "a\u2028b", "", false},
		{"ký tự điều khiển", "a\x00b", "", false},
		{"UTF-8 hỏng", "a\xff", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := CleanLifecycleReason(tt.raw)
			require.Equal(t, tt.ok, ok)
			require.Equal(t, tt.want, got)
		})
	}
}
