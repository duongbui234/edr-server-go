package agentgateway

import (
	"net/netip"
	"sync"
	"time"
)

const (
	enrollWindow       = time.Minute // Cửa sổ trượt của cả hai hạn mức lab (06.11).
	defaultEnrollTotal = 600         // Lượt gọi Enroll mỗi phút trên một Gateway.
	defaultEnrollPerIP = 60          // Lượt đăng ký theo IP mỗi phút trên một Gateway.
)

// enrollLimiter giữ các ngân sách Enroll của một bản Gateway, mỗi ngân sách là
// danh sách mốc trong cửa sổ trượt enrollWindow. mu giữ thứ tự mốc ghi.
//   - all: mọi lượt được nhận, tối đa total (lớp chặn cuối, bảo vệ phân loại
//     và Agent Management).
//   - shares: phần của từng IP trong all, tối đa share() mỗi IP, trừ trước all
//     để một IP không làm cạn ngân sách chung của mọi IP khác.
//   - ips: lượt chưa xác nhận là lượt hỏi hồ sơ chờ duyệt, tối đa perIP mỗi IP
//     (Q40), tối đa total mục cho mỗi tiến trình.
type enrollLimiter struct {
	mu             sync.Mutex
	total, perIP   int
	all            []time.Time
	shares         map[netip.Addr][]time.Time
	ips            map[netip.Addr][]time.Time
	lastSweep      time.Time        // Lần dọn ips gần nhất.
	lastShareSweep time.Time        // Lần dọn shares gần nhất.
	now            func() time.Time // Đồng hồ; nil thì dùng time.Now, test truyền đồng hồ giả.
}

// clock trả giờ hiện tại của bộ giới hạn.
func (l *enrollLimiter) clock() time.Time {
	if l.now != nil {
		return l.now()
	}
	return time.Now()
}

// share là trần mỗi IP trong ngân sách chung: một nửa total, tối thiểu 1.
// Một IP gửi rác chỉ dùng được nửa ngân sách, nửa còn lại cho các IP khác.
func (l *enrollLimiter) share() int {
	return max(1, l.total/2)
}

// takeAdmission ghi một lượt vào cổng Agent trước khi phân loại, cho kết nối
// từ ip (địa chỉ Gateway thấy; IP không đọc được dùng chung một phần). Trừ
// trần theo IP trước rồi mới tới ngân sách chung; lượt bị trần IP chặn không
// tốn lượt chung. Áp cho mọi yêu cầu, kể cả lượt hỏi hồ sơ chờ duyệt, vì chưa
// phân loại thì chưa biết đó là lượt hỏi. Trả 0 nếu được nhận, hoặc thời gian
// chờ tới khi một mốc của ngân sách đang chặn ra khỏi cửa sổ.
func (l *enrollLimiter) takeAdmission(ip netip.Addr) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.clock()
	l.sweepShares(now)
	var wait time.Duration
	if l.shares[ip], wait = enrollSlotWait(l.shares[ip], l.share(), now); wait > 0 {
		return wait
	}
	if l.all, wait = enrollSlotWait(l.all, l.total, now); wait > 0 {
		if len(l.shares[ip]) == 0 {
			delete(l.shares, ip) // Không giữ mục rỗng cho IP không được nhận.
		}
		return wait
	}
	l.shares[ip] = append(l.shares[ip], now)
	l.all = append(l.all, now)
	return 0
}

// sweepShares xoá mục của IP mà mốc mới nhất đã ra khỏi cửa sổ, mỗi cửa sổ
// một lần. shares chỉ thêm mục khi lượt được nhận, nên số mục còn sống không
// vượt total; lần dọn này giải phóng mục của IP đã ngừng gửi.
func (l *enrollLimiter) sweepShares(now time.Time) {
	if now.Sub(l.lastShareSweep) < enrollWindow {
		return
	}
	for address, calls := range l.shares {
		if !calls[len(calls)-1].Add(enrollWindow).After(now) {
			delete(l.shares, address)
		}
	}
	l.lastShareSweep = now
}

// takeIP ghi một lượt chưa được xác nhận là đang chờ duyệt. ip là địa chỉ
// kết nối Gateway quan sát. IP không đọc được cùng dùng một ngân sách.
func (l *enrollLimiter) takeIP(ip netip.Addr) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.clock()
	if now.Sub(l.lastSweep) >= enrollWindow || (len(l.ips) >= l.total && len(l.ips[ip]) == 0) {
		var firstExpiry time.Time
		for address, calls := range l.ips {
			expiry := calls[len(calls)-1].Add(enrollWindow)
			if !expiry.After(now) {
				delete(l.ips, address)
			} else if firstExpiry.IsZero() || expiry.Before(firstExpiry) {
				firstExpiry = expiry
			}
		}
		l.lastSweep = now
		if len(l.ips) >= l.total && len(l.ips[ip]) == 0 {
			return firstExpiry.Sub(now)
		}
	}
	var wait time.Duration
	l.ips[ip], wait = takeEnrollSlot(l.ips[ip], l.perIP, now)
	return wait
}

// takeEnrollSlot bỏ mốc đã đủ 60 giây khỏi calls sắp theo thứ tự thời gian
// rồi ghi mốc now nếu còn chỗ dưới limit. Mốc bị từ chối không ghi vào cửa
// sổ. Giới hạn limit luôn dương. Trả calls mới và thời gian chờ (0 khi ghi được).
func takeEnrollSlot(calls []time.Time, limit int, now time.Time) ([]time.Time, time.Duration) {
	calls, wait := enrollSlotWait(calls, limit, now)
	if wait > 0 {
		return calls, wait
	}
	return append(calls, now), 0
}

// enrollSlotWait bỏ mốc đã đủ 60 giây khỏi calls sắp theo thứ tự thời gian
// nhưng không ghi mốc mới, để bên gọi kiểm nhiều ngân sách trước khi ghi vào
// tất cả. Trả calls còn lại và thời gian chờ: 0 nếu còn chỗ dưới limit, hoặc
// tới khi mốc cũ nhất ra khỏi cửa sổ.
func enrollSlotWait(calls []time.Time, limit int, now time.Time) ([]time.Time, time.Duration) {
	cutoff := now.Add(-enrollWindow)
	for len(calls) > 0 && !calls[0].After(cutoff) {
		calls = calls[1:]
	}
	if len(calls) >= limit {
		return calls, calls[0].Add(enrollWindow).Sub(now)
	}
	return calls, 0
}
