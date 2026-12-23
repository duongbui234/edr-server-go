package ledger

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// at trả giờ cách 09:00 ngày 20/12/2026 một khoảng d.
func at(d time.Duration) time.Time { return time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC).Add(d) }

// horizonAt trả mốc an toàn safe trên một kho giữ luồng lâu nhất 90 ngày.
func horizonAt(safe time.Time) eventread.Horizon {
	return eventread.Horizon{Safe: safe, StoreNow: safe.Add(2 * time.Second), ShortestRetention: 7 * 24 * time.Hour, LongestRetention: 90 * 24 * time.Hour}
}

// TestLiveSlice kiểm lát của luật đang chạy: không vượt mốc an toàn, không vượt độ
// dài cho phép, kết thúc ở giây chẵn.
func TestLiveSlice(t *testing.T) {
	tests := []struct {
		name string
		from time.Duration // Mốc của luật.
		safe time.Duration
		to   time.Duration
		full bool // Có chạy tiếp ngay không.
	}{
		{"tới mốc an toàn, bỏ phần lẻ của giây", 0, 90*time.Second + 999*time.Millisecond, 90 * time.Second, false},
		{"dài nhất 5 phút", 0, 2 * time.Hour, 5 * time.Minute, true},
		{"vừa đúng 5 phút", 0, 5 * time.Minute, 5 * time.Minute, true},
		{"chưa có gì mới", 0, 0, 0, false},
		{"mốc an toàn chưa qua giây kế tiếp", 0, 900 * time.Millisecond, 0, false},
		{"mốc lẻ, mốc an toàn cùng giây đó", 300 * time.Millisecond, 900 * time.Millisecond, 300 * time.Millisecond, false},
		{"mốc lẻ, lát dài hết mức", 300 * time.Millisecond, time.Hour, 5 * time.Minute, true},
		{"mốc an toàn lùi dưới 1 giây", 0, -time.Second, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lot := &Lot{from: at(tt.from), length: 5 * time.Minute, since: at(-time.Hour)}
			s, err := lot.Slice(horizonAt(at(tt.safe)))
			require.NoError(t, err)
			require.Equal(t, eventread.Slice{From: at(tt.from), To: at(tt.to), Until: at(tt.to), Since: at(-time.Hour)}, s)
			require.Equal(t, tt.full, lot.full(s))
		})
	}
	lot := &Lot{from: at(0), length: 5 * time.Minute}
	_, err := lot.Slice(horizonAt(at(-time.Second - time.Millisecond)))
	require.ErrorIs(t, err, ErrStoreClockBack)
	// Mốc của lô vẫn dưới mốc an toàn, nhưng một luật khác có mốc cao hơn.
	lot = &Lot{from: at(0), top: at(time.Minute), length: 5 * time.Minute}
	_, err = lot.Slice(horizonAt(at(30 * time.Second)))
	require.ErrorIs(t, err, ErrStoreClockBack)
}

// TestGapSlice kiểm lát của khoảng trống: dừng ở cuối khoảng, và khoảng vừa gỡ chặn
// mang theo phạm vi cùng cận ngữ cảnh của nó.
func TestGapSlice(t *testing.T) {
	var released eventread.Holds
	require.NoError(t, json.Unmarshal([]byte(`[{"agent_id":"0195f2a0-0000-7000-8000-000000000005","stream":1,"queue_epoch":"","first_seq":1,"last_seq":10}]`), &released))
	day := 24 * time.Hour
	tests := []struct {
		name string
		lot  Lot
		want eventread.Slice
	}{
		{"khoảng lỗi", Lot{reason: "failed", from: at(0), to: at(time.Hour), length: 6 * time.Hour},
			eventread.Slice{From: at(0), To: at(time.Hour), Until: at(time.Hour), Since: at(0)}},
		{"khoảng dài hơn một lát", Lot{reason: "failed", from: at(0), to: at(day), length: 6 * time.Hour},
			eventread.Slice{From: at(0), To: at(6 * time.Hour), Until: at(6 * time.Hour), Since: at(0)}},
		{"khoảng lỗi quá hạn lưu vẫn quét từ đầu", Lot{reason: "failed", from: at(-200 * day), to: at(0), length: 6 * time.Hour},
			eventread.Slice{From: at(-200 * day), To: at(-200*day + 6*time.Hour), Until: at(-200*day + 6*time.Hour), Since: at(-200 * day)}},
		{"vừa gỡ chặn", Lot{reason: "released", only: released, contextTo: at(day), from: at(0), to: at(day), length: 6 * time.Hour},
			eventread.Slice{From: at(0), To: at(6 * time.Hour), Until: at(day), Since: at(0), Only: released}},
		{"vừa gỡ chặn, luật bật từ lâu: nhảy qua phần kho không còn giữ",
			Lot{reason: "released", only: released, contextTo: at(0), from: at(-200 * day), to: at(0), length: 6 * time.Hour},
			eventread.Slice{From: at(-90*day + 2*time.Second), To: at(-90*day + 2*time.Second + 6*time.Hour), Until: at(0), Since: at(-90*day + 2*time.Second), Only: released}},
		{"vừa gỡ chặn, cả khoảng đã quá hạn lưu",
			Lot{reason: "released", only: released, contextTo: at(-100 * day), from: at(-200 * day), to: at(-100 * day), length: 6 * time.Hour},
			eventread.Slice{From: at(-100 * day), To: at(-100 * day), Until: at(-100 * day), Since: at(-100 * day), Only: released}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.lot.gap = true
			s, err := tt.lot.Slice(horizonAt(at(0)))
			require.NoError(t, err)
			require.Equal(t, tt.want, s)
		})
	}
}
