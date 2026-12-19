package agentgateway

import (
	"net/netip"
	"testing"
	"time"
)

// TestEnrollWindow kiểm mốc đủ 60 giây. Gọi quá hạn mức trước đó không
// ghi thêm mốc, và lượt thứ hai chỉ ra khỏi cửa sổ vào thời điểm riêng.
func TestEnrollWindow(t *testing.T) {
	start := time.Unix(1000, 0)
	var calls []time.Time
	for _, tc := range []struct {
		at, wait time.Duration
	}{
		{0, 0},
		{time.Second, 0},
		{time.Minute - time.Nanosecond, time.Nanosecond},
		{time.Minute, 0},
		{time.Minute, time.Second},
		{time.Minute + time.Second, 0},
	} {
		var wait time.Duration
		calls, wait = takeEnrollSlot(calls, 2, start.Add(tc.at))
		if wait != tc.wait {
			t.Fatalf("tại %s: thời gian chờ %s, muốn %s", tc.at, wait, tc.wait)
		}
	}
}

// TestEnrollAdmissionChargesSourceBeforeTotal kiểm trần theo IP được trừ trước
// giới hạn tổng: một IP dùng tối đa một nửa ngân sách tổng, nên IP gửi rác
// không làm cạn phần của các IP khác. Lượt bị trần IP chặn không tốn lượt
// tổng; giới hạn tổng vẫn là lớp chặn cuối khi nhiều IP cùng dùng.
func TestEnrollAdmissionChargesSourceBeforeTotal(t *testing.T) {
	now := time.Unix(1000, 0)
	l := enrollLimiter{
		total: 4, perIP: 60, // Trần mỗi IP = 2 lượt của tổng 4.
		ips:    make(map[netip.Addr][]time.Time),
		shares: make(map[netip.Addr][]time.Time),
		now:    func() time.Time { return now },
	}
	a, b, c := netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.2"), netip.MustParseAddr("192.0.2.3")
	for i := range 2 {
		if wait := l.takeAdmission(a); wait != 0 {
			t.Fatalf("lượt %d của IP a bị chặn %s", i+1, wait)
		}
	}
	for range 3 {
		if wait := l.takeAdmission(a); wait <= 0 {
			t.Fatal("IP a vượt trần theo IP vẫn được nhận")
		}
	}
	for i := range 2 {
		if wait := l.takeAdmission(b); wait != 0 {
			t.Fatalf("lượt %d của IP b bị chặn %s sau khi IP a gửi quá trần", i+1, wait)
		}
	}
	if wait := l.takeAdmission(c); wait <= 0 {
		t.Fatal("giới hạn tổng không còn chặn khi đã đủ 4 lượt")
	}
	now = now.Add(time.Minute)
	if wait := l.takeAdmission(a); wait != 0 {
		t.Fatalf("sau một phút IP a vẫn bị chặn %s", wait)
	}
}
