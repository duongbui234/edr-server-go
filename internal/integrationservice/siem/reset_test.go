package siem

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestPlanReset: kho và topic lệch nhau thì đặt lại gì (06.22 mục 6.2). Mỗi ca một
// partition, trừ khi ghi khác.
func TestPlanReset(t *testing.T) {
	t.Parallel()
	old, fresh := [16]byte{1}, [16]byte{2}
	at := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	written := at.Add(-time.Hour) // first_at của dòng chưa xác nhận.
	lastSent := at.Add(-time.Minute)
	head := func(id [16]byte, start, end int64) Head {
		return Head{TopicID: id, Starts: map[int32]int64{0: start}, Ends: map[int32]int64{0: end}}
	}
	state := func(next int64) State { return State{TopicID: old, Positions: map[int32]int64{0: next}} }
	rows := func(oldest, unconfirmed int64) Window {
		s := Sent{Oldest: oldest, Unconfirmed: unconfirmed}
		if unconfirmed >= 0 {
			s.UnconfirmedAt = written
		}
		return Window{Partitions: map[int32]Sent{0: s}, LastSentAt: lastSent}
	}
	lost := func(from, to int64, since time.Time) *Gap {
		return &Gap{TopicID: old, From: map[int32]int64{0: from}, To: map[int32]int64{0: to}, Since: since}
	}

	for _, c := range []struct {
		name     string
		state    State
		head     Head
		window   Window
		reading  map[int32]int64 // Chỗ đang đọc của phiên; nil là chưa có phiên.
		lastEnds Head            // Lần kiểm trước.
		want     *Reset          // nil: không cần đặt lại gì.
	}{
		{name: "khớp nhau", state: state(20), head: head(old, 0, 20), window: rows(5, 5)},
		{name: "topic mới ghi thêm", state: state(20), head: head(old, 0, 99)},
		{
			name: "topic bị tạo lại: gửi mọi bản của topic mới, ghi phần cũ là mất", state: state(20),
			head: head(fresh, 0, 3), window: rows(8, 12), lastEnds: head(old, 0, 25),
			want: &Reset{TopicID: fresh, Positions: map[int32]int64{0: 0}, Drop: []int32{0}, Gap: lost(12, 25, written), Alert: true},
		},
		{
			name: "topic bị tạo lại khi đã gửi và xác nhận hết", state: state(20), head: head(fresh, 0, 0),
			want: &Reset{TopicID: fresh, Positions: map[int32]int64{0: 0}, Drop: []int32{0}, Gap: lost(20, 20, at), Alert: true},
		},
		{
			name: "topic ngắn lại: đặt thẳng về đầu topic", state: state(20), head: head(old, 2, 15), window: rows(8, 12),
			want: &Reset{TopicID: old, Positions: map[int32]int64{0: 2}, Drop: []int32{0}, Gap: lost(12, 20, written), Alert: true},
		},
		{
			name: "topic ngắn lại, mọi dòng đã xác nhận", state: state(20), head: head(old, 0, 15),
			want: &Reset{TopicID: old, Positions: map[int32]int64{0: 0}, Drop: []int32{0}, Gap: lost(15, 20, at), Alert: true},
		},
		{
			name: "bị cắt mất bản chưa gửi", state: state(5), head: head(old, 9, 30),
			window: Window{LastSentAt: lastSent},
			want: &Reset{TopicID: old, Positions: map[int32]int64{0: 9}, TrimBelow: map[int32]int64{0: 9},
				Gap: lost(5, 9, lastSent), Alert: true, Expired: 4},
		},
		{
			name: "bị cắt mất dòng đã ghi mà chưa xác nhận", state: state(20), head: head(old, 10, 30), window: rows(5, 5),
			want: &Reset{TopicID: old, TrimBelow: map[int32]int64{0: 10}, Gap: lost(5, 10, written), Alert: true},
		},
		{
			name: "chỉ dòng đã xác nhận bị cắt: không phải mất", state: state(20), head: head(old, 10, 30), window: rows(5, -1),
			want: &Reset{TopicID: old, TrimBelow: map[int32]int64{0: 10}},
		},
		{
			name: "đang gửi lại mà bị cắt ngang", state: state(20), head: head(old, 10, 30), window: rows(6, 6),
			reading: map[int32]int64{0: 8},
			want:    &Reset{TopicID: old, TrimBelow: map[int32]int64{0: 10}, Gap: lost(6, 10, written), Alert: true},
		},
		{
			name: "đang gửi, chỉ dòng đã xác nhận bị cắt: để yên", state: state(20), head: head(old, 10, 30),
			window: rows(5, -1), reading: map[int32]int64{0: 20},
		},
		{name: "topic cắt tới chỗ đã gửi, không còn dòng chờ", state: state(20), head: head(old, 20, 30)},
		{
			name: "topic có thêm partition: gửi từ đầu", state: state(20),
			head: Head{TopicID: old, Starts: map[int32]int64{0: 0, 1: 0}, Ends: map[int32]int64{0: 20, 1: 4}},
			want: &Reset{TopicID: old, Positions: map[int32]int64{1: 0}},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, needed := planReset(c.state, c.head, c.window, c.reading, c.lastEnds, at)
			if c.want == nil {
				require.False(t, needed, "%+v", got)
				return
			}
			require.True(t, needed)
			got.Reason = "" // Chỉ để ghi log.
			require.Equal(t, *c.want, got)
		})
	}
}
