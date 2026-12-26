package agentmanagement

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
)

// TestClaimedExpiry: chỉ giờ mà một mã thật có thể mang mới được giữ (LLD 9.7 mục 5.3). Chặn trên là đúng 7 ngày 6 phút sau giờ
// nhận: hạn dài nhất, làm tròn lên phút, cộng độ lệch giờ.
func TestClaimedExpiry(t *testing.T) {
	t.Parallel()
	received := time.Date(2027, time.January, 4, 2, 12, 0, 0, time.UTC)
	farthest := received.Add(7*24*time.Hour + 6*time.Minute)
	for _, tt := range []struct {
		name string
		ms   int64
		kept bool
	}{
		{"mã còn hạn", received.Add(time.Hour).UnixMilli(), true},
		{"mã đã hết hạn từ lâu", received.AddDate(-1, 0, 0).UnixMilli(), true},
		{"xa nhất còn nhận", farthest.UnixMilli(), true},
		{"quá xa một phút", farthest.Add(time.Minute).UnixMilli(), false},
		{"vắng", 0, false},
		{"âm", -60_000, false},
		{"lẻ một mili giây", received.UnixMilli() + 1, false},
		{"lớn nhất", math.MaxInt64 - math.MaxInt64%60_000, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := claimedExpiry(&scanv1.UninstallEvent{CodeExpiresAtUnixMs: tt.ms}, received)
			require.Equal(t, tt.kept, got.Valid)
			if tt.kept {
				require.Equal(t, tt.ms, got.Time.UnixMilli())
			}
		})
	}
}
