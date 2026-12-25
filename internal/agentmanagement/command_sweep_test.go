package agentmanagement

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestSweeperWaitsUntilServiceIsSteady: lúc service ngừng hoặc không đọc được kết
// quả thì không tính là Agent im lặng; phải chạy liền một giờ mới được xét (LLD
// 9.3 mục 5.3).
func TestSweeperWaitsUntilServiceIsSteady(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 12, 25, 14, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		now      time.Time
		readFail time.Time // Lần đọc agent.cmdresult hỏng gần nhất.
		want     bool
	}{
		"vừa mở lại":                {now: started.Add(59 * time.Minute)},
		"chạy đủ một giờ":           {now: started.Add(time.Hour), want: true},
		"Redpanda hỏng gần đây":     {now: started.Add(30 * time.Hour), readFail: started.Add(29*time.Hour + 30*time.Minute)},
		"Redpanda hỏng đã lâu":      {now: started.Add(30 * time.Hour), readFail: started.Add(28 * time.Hour), want: true},
		"lần hỏng trước khi mở lại": {now: started.Add(time.Hour), readFail: started.Add(-time.Minute), want: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := &CommandSweeper{steadySince: started, readFailedAt: func() time.Time { return tc.readFail }}
			require.Equal(t, tc.want, s.steady(tc.now))
		})
	}
}
