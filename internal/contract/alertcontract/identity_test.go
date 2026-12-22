package alertcontract

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestWindowStart kiểm ranh giới 03:00 giờ Việt Nam (20:00 UTC) và cách làm
// tròn xuống với giờ trước 1970, khi Máy sai đồng hồ.
func TestWindowStart(t *testing.T) {
	const day = 24 * time.Hour
	utc := func(value string) time.Time {
		at, err := time.Parse(time.RFC3339Nano, value)
		require.NoError(t, err)
		return at
	}
	for _, tt := range []struct {
		name   string
		at     string
		length time.Duration
		want   string
	}{
		{"02:59 giờ Việt Nam thuộc cửa sổ hôm trước", "2026-12-20T19:59:59.999Z", day, "2026-12-19T20:00:00Z"},
		{"03:00 giờ Việt Nam mở cửa sổ mới", "2026-12-20T20:00:00Z", day, "2026-12-20T20:00:00Z"},
		{"đọc theo giờ Việt Nam vẫn ra cùng cửa sổ", "2026-12-21T03:00:00+07:00", day, "2026-12-20T20:00:00Z"},
		{"cửa sổ 1 giờ", "2026-12-21T03:30:00Z", time.Hour, "2026-12-21T03:00:00Z"},
		{"cửa sổ 7 ngày, ngày đầu", "1970-01-08T20:00:00Z", 7 * day, "1970-01-08T20:00:00Z"},
		{"cửa sổ 7 ngày, ngày cuối", "1970-01-15T19:59:59Z", 7 * day, "1970-01-08T20:00:00Z"},
		{"ngay trước gốc", "1970-01-01T19:59:59Z", day, "1969-12-31T20:00:00Z"},
		{"trước 1970", "1969-12-30T12:00:00Z", day, "1969-12-29T20:00:00Z"},
		{"đúng ranh giới trước 1970", "1969-12-29T20:00:00Z", day, "1969-12-29T20:00:00Z"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, utc(tt.want), WindowStart(utc(tt.at), DefaultGroupStart, tt.length))
		})
	}
}

// TestNewAlertIDVectors so công thức với giá trị tính độc lập bằng Python
// (hashlib). Test này hỏng nghĩa là mọi cảnh báo đang gộp dở sẽ tách làm hai
// sau khi nâng cấp; khi đó phải đổi tiền tố và ghi rõ trong 06.16 mục 8.1.
func TestNewAlertIDVectors(t *testing.T) {
	rule := uuid.MustParse("0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e5f")
	window := time.Date(2026, 12, 20, 20, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name   string
		rule   uuid.UUID
		window time.Time
		entity string
		want   string
	}{
		{"một IP", rule, window, "192.0.2.10", "f8093f336199719061e7e2920b7c03289fb2f9e594a7addbc46949a0dcfb7815"},
		{"nhiều trường ghép JSON", rule, window, `["7dcff4ce-3c1a-4a55-8f0b-4a9c2f1f7e11","EICAR-Test-File"]`, "05b7295d519ea90b879df1406eb7dd41d2d200be2a09ea4d69a6dc7d44c973be"},
		{"tiếng Việt và xuống dòng", rule, window, "ủa\nchuyện", "43242d0acdd0a50929a60d8e2ff4b2dde482f49025ef0ca3005f0610e6376979"},
		{"luật hệ thống", systemRules[KindCloneSuspected].id, window, "7dcff4ce-3c1a-4a55-8f0b-4a9c2f1f7e11", "2b7f5b4f7a0671053194cc7063565c2ae3196f3b3e3553518dc847ccea90b1a9"},
		{"thực thể rỗng, cửa sổ trước 1970", rule, time.Date(1969, 12, 31, 20, 0, 0, 0, time.UTC), "", "449aa9e3d09fb13dc6d62a9aee7ae5ec6c99316129dc8cc6f4f9f0ae8f4993c7"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, NewAlertID(tt.rule, tt.window, tt.entity).String())
		})
	}
}
