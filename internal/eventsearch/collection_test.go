package eventsearch

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Kiểm ngưỡng 9.1 bằng đồng hồ cố định, gồm điều kiện thiếu số liệu ưu tiên.
func TestCollectionState(t *testing.T) {
	now := time.Date(2026, 12, 20, 7, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name      string
		sampleAge time.Duration
		wait      time.Duration
		failedFor *time.Duration
		want      string
	}{
		{"59 giây", 0, 59 * time.Second, nil, "normal"},
		{"60 giây", 0, time.Minute, nil, "slow"},
		{"299 giây", 0, 299 * time.Second, nil, "slow"},
		{"300 giây", 0, 5 * time.Minute, nil, "degraded"},
		{"lỗi mới", 0, 0, new(time.Duration(0)), "slow"},
		{"lỗi 30 giây", 0, 0, new(30 * time.Second), "slow"},
		{"lỗi 60 giây", 0, 0, new(time.Minute), "degraded"},
		{"mẫu đúng 90 giây", 90 * time.Second, 0, nil, "normal"},
		{"mẫu quá 90 giây", 90*time.Second + time.Millisecond, 5 * time.Minute, nil, "no_data"},
		{"tương lai đúng dung sai", -5 * time.Second, 0, nil, "normal"},
		{"tương lai quá dung sai", -5*time.Second - time.Millisecond, 0, nil, "no_data"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, collectionState(now, now.Add(-tt.sampleAge), 5*time.Second, tt.wait, tt.failedFor))
		})
	}
}
