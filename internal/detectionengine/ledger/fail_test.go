package ledger

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestBackoff kiểm thời gian chờ tăng đôi, có phần ngẫu nhiên, và không bao giờ
// vượt mức mà câu nhận việc coi là đồng hồ lùi.
func TestBackoff(t *testing.T) {
	for failures, full := range map[int]time.Duration{1: time.Second, 2: 2 * time.Second, 5: 16 * time.Second, 9: 256 * time.Second, 10: 5 * time.Minute, 1 << 30: 5 * time.Minute} {
		for range 200 {
			wait := backoff(failures, maxRuleBackoff)
			require.GreaterOrEqual(t, wait, full/2, "lần %d", failures)
			require.Less(t, wait, full, "lần %d", failures)
		}
	}
	require.GreaterOrEqual(t, backoff(1<<30, maxGapBackoff), maxGapBackoff/2)
}
