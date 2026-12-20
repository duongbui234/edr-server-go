package agentsim

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

// Tín hiệu mạng phục hồi của chế độ tải (kế hoạch Q46). Bộ theo dõi hỏi giao
// diện mạng theo chu kỳ; chỉ lượt hỏi thấy có mạng ngay sau lượt không có
// mạng mới phát tín hiệu, tới mọi Agent đã đăng ký nhận. Agent chưa đọc tín
// hiệu cũ thì không chặn bộ theo dõi và vẫn chỉ giữ một tín hiệu chờ đọc.
func TestNetworkWatcherSignalsEveryAgentWhenNetworkReturns(t *testing.T) {
	states := []bool{true, true, false, false, true, true, false, true}
	polled := 0
	w := newNetworkWatcher(func() bool {
		up := states[polled]
		polled++
		return up
	})
	first, second := w.subscribe(), w.subscribe()

	signals := 0
	for range states {
		w.poll()
		select {
		case <-first:
			signals++
		default:
		}
	}
	require.Equal(t, 2, signals, "hai lần mạng trở lại sau khi mất")
	require.Len(t, second, 1, "Agent chưa đọc chỉ giữ một tín hiệu, bộ theo dõi không bị chặn")
}

// Bộ theo dõi chạy tới khi ctx huỷ; lượt hỏi đầu chỉ ghi nhận trạng thái.
func TestNetworkWatcherRunStopsWithContext(t *testing.T) {
	w := newNetworkWatcher(func() bool { return true })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w.run(ctx, &steppingClock{})
	require.Empty(t, w.subscribe(), "có mạng từ đầu thì không phát tín hiệu")
}
