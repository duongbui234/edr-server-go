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
		{"một IP", rule, window, "192.0.2.10", "909116c5cb6058f246298cff3151a73d8eb06cdee77c140234462d83ea19282c"},
		{"nhiều trường ghép JSON", rule, window, `["7dcff4ce-3c1a-4a55-8f0b-4a9c2f1f7e11","EICAR-Test-File"]`, "d77b7e245224a37149e68e076e38b7483e3c03d4794936ec3ddc238a69f1038e"},
		{"tiếng Việt và xuống dòng", rule, window, "ủa\nchuyện", "00de9716d0c80c2fb1398f158ca3f56607b389c876e9e0736a53c8e91022d936"},
		{"luật hệ thống", systemRules[KindCloneSuspected].id, window, "7dcff4ce-3c1a-4a55-8f0b-4a9c2f1f7e11", "f47770fefc9cbd3e4450175b68dcf66008e311373a9fa80c30eec5dfdb389d19"},
		{"thực thể rỗng, cửa sổ trước 1970", rule, time.Date(1969, 12, 31, 20, 0, 0, 0, time.UTC), "", "750a9332a0ccc9e1d07b295dd34f484708a1a2810675c46610f9063c0ca045c8"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, NewAlertID(tt.rule, tt.window, tt.entity).String())
		})
	}
}
