package apigateway

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestUnquoteBytes: bộ giải chuỗi viết tay (để khoá riêng không đi qua string) phải ra
// đúng byte mà encoding/json sẽ ra, và từ chối thứ nó không nhận.
func TestUnquoteBytes(t *testing.T) {
	for name, raw := range map[string]string{
		"khối PEM":             `"-----BEGIN PRIVATE KEY-----\nAb+/=\n-----END PRIVATE KEY-----\n"`,
		"xuống dòng Windows":   `"a\r\nb\tc"`,
		"gạch chéo, ngoặc kép": `"a\/b\\c\"d"`,
		"rỗng":                 `""`,
		"chữ tiếng Việt":       `"khoá"`,
	} {
		t.Run(name, func(t *testing.T) {
			var want string
			require.NoError(t, json.Unmarshal([]byte(raw), &want))
			got, ok := unquoteBytes([]byte(raw))
			require.True(t, ok)
			require.Equal(t, []byte(want), got)
		})
	}
	for name, raw := range map[string]string{
		"không phải chuỗi": `7`,
		"thoát \\u":        `"\u0041"`,
		"thoát \\b":        `"a\bc"`,
	} {
		t.Run(name, func(t *testing.T) {
			_, ok := unquoteBytes([]byte(raw))
			require.False(t, ok)
		})
	}
}
