package agentsim

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Bước đầu của lịch thử lại Q34 (06.1, "Lỗi và hành vi reconnect"): 1 giây
// ±20% jitter. r là số ngẫu nhiên trong [0, 1); hai đầu và điểm giữa cho
// đúng biên dưới, giá trị gốc và biên trên.
func TestRetiredQueueDelayIsOneSecondWithJitter(t *testing.T) {
	for _, c := range []struct {
		r    float64
		want time.Duration
	}{
		{0, 800 * time.Millisecond},
		{0.5, time.Second},
		{1, 1200 * time.Millisecond},
	} {
		require.Equal(t, c.want, retiredQueueDelay(c.r), "r=%v", c.r)
	}
}
