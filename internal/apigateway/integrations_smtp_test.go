package apigateway

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestUnquoteSecretDecodesEveryJSONEscape: mật khẩu đọc thành []byte phải đúng từng byte như
// encoding/json đọc, và chuỗi không biểu diễn được thì bị từ chối thay vì bị sửa.
func TestUnquoteSecretDecodesEveryJSONEscape(t *testing.T) {
	for _, tt := range []struct {
		name string // Tên ca.
		raw  string // Chuỗi JSON như trong thân yêu cầu.
		want string // Mật khẩu mong đợi.
		ok   bool   // false: bị từ chối.
	}{
		{"thường", `"mat-khau"`, "mat-khau", true},
		{"rỗng", `""`, "", true},
		{"chuỗi thoát một ký tự", `"\"\\\/\b\f\n\r\t"`, "\"\\/\b\f\n\r\t", true},
		{"mã bốn chữ số, hoa và thường", `"\u003c\u003E\u0111"`, "<>đ", true},
		{"cặp surrogate", `"a\ud83d\ude00b"`, "a\U0001F600b", true},
		{"UTF-8 để nguyên", `"đậm"`, "đậm", true},
		{"nửa cặp ở cuối", `"a\ud83d"`, "", false},
		{"nửa cặp rồi ký tự thường", `"\ud83dabcdefgh"`, "", false},
		{"hai nửa đầu", `"\ud83d\ud83d"`, "", false},
		{"nửa sau đứng trước", `"\ude00\ude00"`, "", false},
		{"không phải chuỗi", `12`, "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := unquoteSecret([]byte(tt.raw))
			require.Equal(t, tt.ok, ok)
			if ok {
				require.NotNil(t, got, "chuỗi rỗng vẫn là có gửi ô password")
				require.Equal(t, tt.want, string(got))
			}
		})
	}
}
