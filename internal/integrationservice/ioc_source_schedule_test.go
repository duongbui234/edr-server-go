package integrationservice

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestNextFullAtIsTheNextNightPlusAFixedOffsetPerSource(t *testing.T) {
	zone, err := time.LoadLocation("Asia/Ho_Chi_Minh") // UTC+7.
	require.NoError(t, err)
	early := uuid.MustParse("00000000-0000-4000-8000-000000000001") // Độ lệch 0.
	late := uuid.MustParse("00000e0f-0000-4000-8000-000000000001")  // 0x0e0f = 3599 giây.

	for name, tc := range map[string]struct {
		now  string
		id   uuid.UUID
		want string
	}{
		"ban ngày hẹn đêm mai":              {"2026-12-28T03:00:00Z", early, "2026-12-29T01:00:00+07:00"},
		"trước 01:00 thì hẹn ngay đêm nay":  {"2026-12-27T17:30:00Z", early, "2026-12-28T01:00:00+07:00"},
		"đúng giờ hẹn thì sang đêm sau":     {"2026-12-27T18:00:00Z", early, "2026-12-29T01:00:00+07:00"},
		"nguồn lệch gần một giờ":            {"2026-12-27T18:30:00Z", late, "2026-12-28T01:59:59+07:00"},
		"đã qua giờ của nguồn lệch":         {"2026-12-27T19:00:00Z", late, "2026-12-29T01:59:59+07:00"},
		"qua ranh giới tháng theo giờ vùng": {"2026-12-31T20:00:00Z", early, "2027-01-02T01:00:00+07:00"},
	} {
		t.Run(name, func(t *testing.T) {
			now, err := time.Parse(time.RFC3339, tc.now)
			require.NoError(t, err)
			want, err := time.Parse(time.RFC3339, tc.want)
			require.NoError(t, err)
			require.True(t, want.Equal(nextFullAt(now, zone, tc.id)), "nhận %s", nextFullAt(now, zone, tc.id).In(zone))
		})
	}
}

func TestNextMark(t *testing.T) {
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	const (
		old    = "2026-12-28T08:00:00.000001Z"
		newer  = "2026-12-28T09:00:00.5Z"
		older  = "2026-12-28T07:00:00Z"
		future = "2100-01-01T00:00:00Z"
		capped = "2026-12-28T09:00:00Z" // now − 1 giờ.
	)
	for name, tc := range map[string]struct {
		previous, seen string
		full           bool
		want           string
	}{
		"mốc mới hơn thì dời":                  {old, newer, false, newer},
		"kéo phần mới không lùi mốc":           {old, older, false, old},
		"kéo toàn bộ được lùi mốc":             {old, older, true, older},
		"server không gửi mốc thì giữ":         {old, "", false, old},
		"kéo toàn bộ mà không có mốc cũng giữ": {old, "", true, old},
		"lần đầu": {"", newer, true, newer},
		"mốc đọc không được thì giữ":                 {old, "hôm qua", false, old},
		"mốc dài quá cột thì giữ":                    {old, "2026-12-28T09:00:00." + "000000000000000000000000000000000000000000000000Z", false, old},
		"mốc năm 2100 ghi giờ EDR trừ một giờ":       {old, future, false, capped},
		"mốc năm 2100 ở lần đầu":                     {"", future, true, capped},
		"mốc tương lai dưới năm phút giữ nguyên văn": {old, "2026-12-28T10:05:00Z", false, "2026-12-28T10:05:00Z"},
		"mốc cũ hỏng thì nhận mốc mới":               {"rác", newer, false, newer},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, tc.want, nextMark(tc.previous, tc.seen, now, tc.full))
		})
	}
}

func TestIocRetryDelay(t *testing.T) {
	for name, tc := range map[string]struct {
		failures   int // Số lần hỏng liền TRƯỚC lần này.
		interval   time.Duration
		retryAfter time.Duration
		want       time.Duration
	}{
		"lần hỏng đầu":                         {0, time.Hour, 0, 5 * time.Minute},
		"lần thứ ba":                           {2, time.Hour, 0, 20 * time.Minute},
		"không quá chu kỳ":                     {10, time.Hour, 0, time.Hour},
		"số hỏng rất lớn không tràn":           {1 << 30, 24 * time.Hour, 0, 24 * time.Hour},
		"Retry-After dài hơn giãn dần":         {0, 15 * time.Minute, 30 * time.Minute, 30 * time.Minute},
		"Retry-After bị chặn ở một giờ":        {0, 15 * time.Minute, 24 * time.Hour, time.Hour},
		"Retry-After ngắn hơn thì giãn dần":    {2, time.Hour, time.Second, 20 * time.Minute},
		"Retry-After 3600 khi chu kỳ 900 giây": {0, 900 * time.Second, time.Hour, time.Hour},
		"Retry-After âm như không có":          {0, time.Hour, -time.Second, 5 * time.Minute},
		"giãn dần vượt một giờ vẫn giữ nguyên": {10, 6 * time.Hour, time.Hour, 6 * time.Hour},
		"chu kỳ ngắn nhất, hỏng nhiều":         {5, 15 * time.Minute, 0, 15 * time.Minute},
		"số hỏng âm coi như chưa hỏng lần nào": {-1, time.Hour, 0, 5 * time.Minute},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, tc.want, iocRetryDelay(tc.failures, tc.interval, tc.retryAfter))
		})
	}
}
