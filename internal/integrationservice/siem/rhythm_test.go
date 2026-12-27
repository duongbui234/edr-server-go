package siem

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestCloseRhythmFollowsHowTheSIEMBehaves: các dòng của bảng ở 06.22 mục 6.3.
func TestCloseRhythmFollowsHowTheSIEMBehaves(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		got  time.Duration
		want time.Duration
	}{
		{"đóng sạch ở nhịp ban đầu", afterCleanClose(45 * time.Second), 45 * time.Second},
		{"đóng sạch khi đang trên 45 giây", afterCleanClose(time.Hour), 45 * time.Second},
		{"đóng sạch khi đang dưới 45 giây", afterCleanClose(5 * time.Second), 10 * time.Second},
		{"cộng 5 giây không vượt 45", afterCleanClose(43 * time.Second), 45 * time.Second},
		{"SIEM không đóng theo: gấp đôi", afterNotClosing(45 * time.Second), 90 * time.Second},
		{"gấp đôi tới trần 60 phút", afterNotClosing(48 * time.Minute), time.Hour},
		{"đã ở trần", afterNotClosing(time.Hour), time.Hour},
		{"đứt: nửa tuổi kết nối", afterBreak(30 * time.Second), 15 * time.Second},
		{"đứt rất sớm: sàn 5 giây", afterBreak(8 * time.Second), 5 * time.Second},
		{"đứt ngay", afterBreak(0), 5 * time.Second},
		{"đứt muộn: trần 45 giây", afterBreak(10 * time.Minute), 45 * time.Second},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, c.want, c.got)
		})
	}
}

// TestReconnectDelayDoublesUpToTheLimit: 1, 2, 4… tới 30 giây, không tràn số sau nhiều lần.
func TestReconnectDelayDoublesUpToTheLimit(t *testing.T) {
	t.Parallel()
	var got []time.Duration
	for failures := range 7 {
		got = append(got, backoffDelay(failures, time.Second, 30*time.Second))
	}
	seconds := func(n ...int) []time.Duration {
		var out []time.Duration
		for _, v := range n {
			out = append(out, time.Duration(v)*time.Second)
		}
		return out
	}
	require.Equal(t, seconds(1, 2, 4, 8, 16, 30, 30), got)
	require.Equal(t, 30*time.Second, backoffDelay(10_000, time.Second, 30*time.Second))
}
