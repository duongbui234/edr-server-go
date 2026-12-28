package siem

// Kiểm các quy tắc thuần của vòng theo dõi (06.22 mục 8): judge quyết định "hỏng từ lúc nào" và cảnh
// báo, không đụng kho hay mạng, nên mỗi quy tắc thử được bằng đúng một trạng thái.

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// TestJudge thử từng quy tắc đổi tình trạng. Mọi mốc tính lùi từ giờ của lượt (now).
func TestJudge(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	// healthy là dòng tình trạng của một luồng đang nối từ một giờ trước và vừa được SIEM xác nhận.
	healthy := func(edit func(*Health)) Health {
		h := Health{Enabled: true, Connected: true, UpSince: ago(time.Hour), LastCleanCloseAt: ago(5 * time.Second)}
		edit(&h)
		return h
	}
	for _, tt := range []struct {
		name   string
		health Health
		seen   Observation // At do vòng lặp điền.
		want   func(t *testing.T, v Verdict)
	}{
		{
			name:   "kẹt vừa gỡ trên kết nối cũ thì chưa coi là khoẻ",
			health: healthy(func(h *Health) { h.DownSince, h.LastErrorAt = ago(13*time.Minute), ago(20*time.Second) }),
			want: func(t *testing.T, v Verdict) {
				require.Equal(t, ago(13*time.Minute), v.DownSince, "một lô lọt qua không được xoá đợt hỏng")
			},
		},
		{
			name:   "nối liền và đủ 5 phút không lỗi thì xoá đợt hỏng",
			health: healthy(func(h *Health) { h.DownSince, h.LastErrorAt = ago(13*time.Minute), ago(6*time.Minute) }),
			want:   func(t *testing.T, v Verdict) { require.Zero(t, v.DownSince) },
		},
		{
			name:   "còn đang nghi có trục trặc thì chưa xoá đợt hỏng",
			health: healthy(func(h *Health) { h.DownSince, h.LastErrorAt = ago(13*time.Minute), ago(6*time.Minute) }),
			seen:   Observation{Suspect: true},
			want:   func(t *testing.T, v Verdict) { require.Equal(t, ago(13*time.Minute), v.DownSince) },
		},
		{
			// Mốc do máy khác hay đồng hồ vừa bị chỉnh để lại: tính từ giờ này, không chờ nó đuổi kịp.
			name:   "giờ bắt đầu hỏng ở tương lai được kéo về giờ của lượt",
			health: Health{Enabled: true, DownSince: now.Add(24 * time.Hour)},
			want:   func(t *testing.T, v Verdict) { require.Equal(t, now, v.DownSince) },
		},
		{
			// Lượt xem lấy giờ rồi mới hỏi topic; luồng gửi ghi mốc hỏng trong lúc đó. Mốc ấy sau At
			// nhưng trước lúc đọc dòng tình trạng, nên không phải mốc tương lai.
			name:   "mốc luồng gửi vừa ghi trong lúc lượt còn hỏi topic thì giữ nguyên",
			health: Health{Enabled: true, DownSince: now.Add(5 * time.Millisecond)},
			seen:   Observation{Read: now.Add(10 * time.Millisecond)},
			want:   func(t *testing.T, v Verdict) { require.Equal(t, now.Add(5*time.Millisecond), v.DownSince) },
		},
		{
			name:   "không còn bản chờ quá một ngày thì đợt tồn sau được báo lại",
			health: healthy(func(h *Health) { h.AlertedBacklog = true }),
			seen:   Observation{Counted: true, Pending: 1, Oldest: ago(23 * time.Hour)},
			want:   func(t *testing.T, v Verdict) { require.False(t, v.AlertedBacklog) },
		},
		{
			name:   "còn bản chờ hai ngày tuổi thì vẫn là đợt tồn đã báo",
			health: healthy(func(h *Health) { h.AlertedBacklog = true }),
			seen:   Observation{Counted: true, Pending: 1, Oldest: ago(48 * time.Hour)},
			want: func(t *testing.T, v Verdict) {
				require.True(t, v.AlertedBacklog)
				require.NotContains(t, v.Alerts, alertcontract.KindSIEMBacklog)
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			seen := tt.seen
			seen.At = now
			tt.want(t, judge(tt.health, seen))
		})
	}
}

// TestWatcherStalled thử quy tắc "luồng không gửi được". Mỗi ca cho hai lượt xem cách nhau hơn hai phút:
// lượt đầu đặt mốc, lượt sau quyết định.
func TestWatcherStalled(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	later := start.Add(stallAfter + time.Second)
	at := func(offset int64) map[int32]int64 { return map[int32]int64{0: offset} }
	sending := Backlog{Applied: true, Connected: true, Positions: at(5)}
	for _, tt := range []struct {
		name          string
		first, second Backlog
		pending       int64
		want          bool // Lượt sau kết luận là kẹt từ lượt đầu.
	}{
		{"chưa áp lần bật", Backlog{}, Backlog{}, 0, true},
		{"đã áp mà không nối được, không ai báo hỏng", Backlog{Applied: true}, Backlog{Applied: true}, 0, true},
		{"chưa nối nhưng đã tự báo hỏng", Backlog{Applied: true}, Backlog{Applied: true, DownSince: start}, 3, false},
		{"đang nối, còn bản chờ, đứng yên", sending, sending, 3, true},
		{"đang nối, đứng yên, đã có down_since", sending,
			Backlog{Applied: true, Connected: true, Positions: at(5), DownSince: start}, 3, true},
		{"đang nối, còn bản chờ, vị trí tiến", sending, Backlog{Applied: true, Connected: true, Positions: at(9)}, 3, false},
		{"đang nối, không còn gì chờ", sending, sending, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := &watcher{}
			require.Zero(t, w.stalled(tt.first, tt.pending, start), "một lượt chưa đủ để kết luận")
			got := w.stalled(tt.second, tt.pending, later)
			if !tt.want {
				require.Zero(t, got)
				return
			}
			require.Equal(t, start, got)
		})
	}
}
