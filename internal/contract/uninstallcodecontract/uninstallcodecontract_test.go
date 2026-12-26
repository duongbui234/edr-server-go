package uninstallcodecontract

import (
	"bytes"
	"encoding/base32"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// Ví dụ ở LLD 9.7 mục 4.2, đã đối chiếu với openssl.
const exampleCode = "10G7-0RD7-XVR3-5Z0Y"

var (
	exampleAgent   = uuid.MustParse("3f2b8c1e-5d47-4a90-9c1b-7e6a2d4f8b05")
	exampleExpires = time.Date(2027, time.January, 5, 2, 0, 0, 0, time.UTC)
)

// exampleSecret trả 32 byte 00 01 … 1f của ví dụ.
func exampleSecret() []byte {
	secret := make([]byte, 32)
	for i := range secret {
		secret[i] = byte(i)
	}
	return secret
}

func TestExpiresAtRoundsUpToMinute(t *testing.T) {
	t.Parallel()
	whole := time.Date(2027, 1, 4, 2, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		now  time.Time
		ttl  time.Duration
		want time.Time
	}{
		{"chẵn phút thì giữ nguyên", whole, MinTTL, whole.Add(time.Hour)},
		{"lẻ một nano giây thì lên phút kế tiếp", whole.Add(1), MinTTL, whole.Add(time.Hour + time.Minute)},
		{"lẻ giây với hạn dài nhất", whole.Add(59 * time.Second), MaxTTL, whole.Add(MaxTTL + time.Minute)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, ExpiresAt(tt.now, tt.ttl))
		})
	}
}

func TestNewMatchesWorkedExample(t *testing.T) {
	t.Parallel()
	code, err := New(exampleSecret(), exampleAgent, exampleExpires)
	require.NoError(t, err)
	require.Equal(t, exampleCode, code)
}

func TestNewRejectsUnrepresentableInput(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		secret  []byte
		expires time.Time
	}{
		{"bí mật ngắn", make([]byte, 31), exampleExpires},
		{"lẻ giây", exampleSecret(), exampleExpires.Add(time.Second)},
		{"trước mốc 2026", exampleSecret(), epoch.Add(-time.Minute)},
		{"quá năm 2089", exampleSecret(), epoch.Add((maxMinute + 1) * time.Minute)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New(tt.secret, exampleAgent, tt.expires)
			require.Error(t, err)
		})
	}
	_, err := New(exampleSecret(), exampleAgent, epoch.Add(maxMinute*time.Minute))
	require.NoError(t, err, "phút lớn nhất vẫn ghi được")
}

func TestParseAcceptsHumanVariants(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, typed string }{
		{"đúng như hiện trên trang", exampleCode},
		{"chữ thường, không gạch", "10g70rd7xvr35z0y"},
		{"dấu cách thay gạch", " 10G7 0RD7 XVR3 5Z0Y\n"},
		{"O thay 0, I và l thay 1", "IOG7-ORD7-XVR3-5ZOY"},
		{"l thường thay 1", "l0G7-0RD7-XVR3-5Z0Y"},
		{"gạch dài do ứng dụng nhắn tin đổi", "10G7–0RD7—XVR3‑5Z0Y"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, err := Parse(tt.typed)
			require.NoError(t, err)
			require.True(t, code.Matches(exampleSecret(), exampleAgent))
			require.Equal(t, exampleExpires, code.ExpiresAt())
		})
	}
}

func TestParseRejectsWrongShape(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, typed string
		want        error
	}{
		{"rỗng", "", ErrFormat},
		{"thiếu một ký tự", exampleCode[:len(exampleCode)-1], ErrFormat},
		{"thừa một ký tự", exampleCode + "0", ErrFormat},
		{"chữ U không có trong bảng", "10G7-0RD7-XVR3-5Z0U", ErrFormat},
		{"chữ có dấu", "10G7-0RD7-XVR3-5Z0Ý", ErrFormat},
		{"dán cả đoạn dài", strings.Repeat("-", maxTyped+1), ErrFormat},
		{"phiên bản khác", "20G7-0RD7-XVR3-5Z0Y", ErrVersion},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(tt.typed)
			require.ErrorIs(t, err, tt.want)
		})
	}
}

// Đổi bất kỳ ký tự nào, kể cả phần giờ hết hạn, thì mã phải sai.
func TestMatchesRejectsEverySingleCharacterChange(t *testing.T) {
	t.Parallel()
	plain := strings.ReplaceAll(exampleCode, "-", "")
	for i := 1; i < len(plain); i++ { // Ký tự 0 là phiên bản, Parse đã chặn.
		for _, r := range alphabet {
			if byte(r) == plain[i] {
				continue
			}
			changed := plain[:i] + string(r) + plain[i+1:]
			code, err := Parse(changed)
			require.NoError(t, err)
			require.Falsef(t, code.Matches(exampleSecret(), exampleAgent), "ký tự %d đổi thành %c", i, r)
		}
	}
}

func TestMatchesBindsAgentAndSecret(t *testing.T) {
	t.Parallel()
	code, err := Parse(exampleCode)
	require.NoError(t, err)
	other := exampleAgent
	other[15]++
	require.False(t, code.Matches(exampleSecret(), other), "mã của bản cài khác")
	secret := exampleSecret()
	secret[31] ^= 1
	require.False(t, code.Matches(secret, exampleAgent), "bí mật khác")
	require.False(t, code.Matches(nil, exampleAgent), "chưa có bí mật")
}

// FuzzParse: chuỗi bất kỳ không làm hỏng Parse, và chỉ những cách viết của đúng mã mẫu mới khớp.
func FuzzParse(f *testing.F) {
	for _, seed := range []string{exampleCode, "", "1-O-I-L", "mã gỡ", "10g70rd7xvr35z0y", strings.Repeat("0", 16)} {
		f.Add(seed)
	}
	want, err := base32.NewEncoding(alphabet).DecodeString(strings.ReplaceAll(exampleCode, "-", ""))
	require.NoError(f, err)
	f.Fuzz(func(t *testing.T, typed string) {
		code, err := Parse(typed)
		if err != nil || !code.Matches(exampleSecret(), exampleAgent) {
			return
		}
		digits := appendDigits([]byte{alphabet[Version]}, uint64(code.minute), expiryDigits)
		got, err := base32.NewEncoding(alphabet).DecodeString(string(append(digits, code.tag...)))
		require.NoError(t, err)
		require.True(t, bytes.Equal(want, got), "nhận một mã khác mã mẫu")
	})
}
