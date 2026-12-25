package agentsim

import (
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Tệp này giữ phần thuần của lịch quét (LLD 9.3 mục 24 bước 6–14): giờ dùng để xét, tìm kỳ
// gần nhất, và quyết định quét hay thôi. Không đụng đĩa hay goroutine, nên bài thử chạy được
// nhiều tháng giả trong một phần giây. schedule_store.go ghi quyết định xuống đĩa,
// command_runner.go gọi bộ quét.

const (
	// scheduleOfflineWait: từ lúc khởi động mà chưa mở được phiên thì chờ chừng này mới tạm
	// dùng đồng hồ Máy, vì đồng hồ đó có thể sai nhiều ngày.
	scheduleOfflineWait = 10 * time.Minute
	// maxPeriodStarts: số lần tối đa bắt đầu quét cho một kỳ, tức quét lại đúng một lần khi bị
	// ngắt (Đ19). Không có trần thì Máy nào bị chính lần quét làm treo sẽ treo mãi.
	maxPeriodStarts = 2
	// minutesPerDay: phút hợp lệ của giờ hẹn là 0 tới số này trừ một.
	minutesPerDay = 24 * 60
)

// localDay là một ngày địa phương, đếm từ 01/01/1970. Một kỳ quét được nhận ra bằng ngày của
// nó chứ không bằng thời điểm, nên giờ lặp lại lúc đổi giờ mùa hè không sinh thêm kỳ.
type localDay int64

// dayOf trả ngày địa phương của t, theo múi giờ mà t đang mang.
func dayOf(t time.Time) localDay {
	year, month, day := t.Date()
	return localDay(time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Unix() / (24 * 60 * 60))
}

// date trả 0 giờ UTC của ngày đó, chỉ để đọc thứ và in.
func (d localDay) date() time.Time { return time.Unix(int64(d)*24*60*60, 0).UTC() }

// String in ngày dạng "2026-12-29".
func (d localDay) String() string { return d.date().Format(time.DateOnly) }

// scanSchedule là lịch quét đã giải mã và kiểm. Con trỏ nil nghĩa là không quét theo lịch.
type scanSchedule struct {
	mode   uplinkv1.ScanMode // Quét nhanh hoặc toàn bộ.
	days   [7]bool           // Ngày có trong lịch, chỉ số theo time.Weekday (0 là Chủ nhật).
	minute int               // Giờ hẹn, phút trong ngày theo giờ địa phương.
}

// parseSchedule đọc nội dung mục SCAN_SCHEDULE.
//
// Tham số:
//   - content: ScanScheduleV1 đã mã hoá; rỗng là không quét theo lịch.
//
// Trả nil, nil với nội dung rỗng. Trả lỗi khi không giải mã được hoặc có giá trị Agent không
// hiểu; mục policy khi đó báo INVALID_CONTENT và Agent giữ lịch cũ.
func parseSchedule(content []byte) (*scanSchedule, error) {
	if len(content) == 0 {
		return nil, nil // nil là một lịch hợp lệ: nhóm đặt "không quét", hoặc chưa đặt gì.
	}
	var raw uplinkv1.ScanScheduleV1
	if err := proto.Unmarshal(content, &raw); err != nil {
		return nil, fmt.Errorf("giải mã lịch quét: %w", err)
	}
	s := &scanSchedule{mode: raw.GetMode()}
	if !knownScanMode(s.mode) {
		return nil, fmt.Errorf("không biết kiểu quét %d", raw.GetMode())
	}
	if raw.GetMinuteOfDay() >= minutesPerDay {
		return nil, fmt.Errorf("phút trong ngày %d ngoài 0–%d", raw.GetMinuteOfDay(), minutesPerDay-1)
	}
	s.minute = int(raw.GetMinuteOfDay())
	last := uint32(0)
	for _, day := range raw.GetIsoDays() {
		if day <= last || day > 7 { // Hợp đồng buộc tăng dần, không trùng; sai là bên gửi hỏng.
			return nil, fmt.Errorf("ngày trong tuần %v không tăng dần trong 1–7", raw.GetIsoDays())
		}
		s.days[day%7] = true // 7 là Chủ nhật, time.Weekday đánh số 0.
		last = day
	}
	if last == 0 {
		return nil, errors.New("lịch quét không có ngày nào")
	}
	return s, nil
}

// knownScanMode cho biết Agent có quét được kiểu mode không. Lệnh và lịch dùng chung.
func knownScanMode(mode uplinkv1.ScanMode) bool {
	return mode == uplinkv1.ScanMode_SCAN_MODE_QUICK || mode == uplinkv1.ScanMode_SCAN_MODE_FULL
}

// latestDue trả kỳ gần nhất có giờ hẹn không muộn hơn now (bước 7). Lịch luôn có ít nhất một
// ngày nên luôn có kỳ, muộn nhất là bảy ngày trước.
//
// So bằng giờ đọc trên đồng hồ chứ không bằng thời điểm: giờ hẹn 02:30 rơi vào quãng bị bỏ khi
// đổi giờ mùa hè thì 03:00 đã vượt qua nó, và kỳ được chạy lúc đó (bước 14).
//
// Tham số:
//   - now: giờ hiện tại, đã đổi sang múi giờ của Máy.
func (s *scanSchedule) latestDue(now time.Time) localDay {
	day := dayOf(now)
	if now.Hour()*60+now.Minute() < s.minute {
		day-- // Hôm nay chưa tới giờ hẹn.
	}
	for !s.days[day.date().Weekday()] {
		day--
	}
	return day
}

// scanPeriod là "kỳ đã xử lý" gần nhất, phần Agent nhớ trên đĩa.
type scanPeriod struct {
	day    localDay // Ngày của kỳ.
	starts int      // Đã bắt đầu quét mấy lần cho kỳ này.
	done   bool     // Đã xong hoặc đã bỏ; không quét nữa.
}

// startingPeriod trả kỳ ghi cùng một lịch vừa nhận (bước 8, Đ14): kỳ gần nhất đã qua coi như
// xong, nên không quét bù. Lịch nil thì không có kỳ nào; ghi hôm nay cho đủ dòng.
func startingPeriod(s *scanSchedule, now time.Time) scanPeriod {
	if s == nil {
		return scanPeriod{day: dayOf(now), done: true}
	}
	return scanPeriod{day: s.latestDue(now), done: true}
}

// advance là toàn bộ quyết định của một lần xét (bước 7, 9, 10, 11).
//
// Tham số:
//   - s:       lịch đang dùng; nil thì không làm gì.
//   - now:     giờ dùng để xét, ở múi giờ của Máy (machineTime.scheduleNow).
//   - trusted: now là giờ server, không phải đồng hồ Máy.
//   - idle:    bộ quét đang rảnh và không lệnh nào vừa chiếm lượt.
//
// Trả kỳ phải ghi xuống đĩa, và start = true khi phải bắt đầu quét kỳ đó ngay. Phía gọi ghi
// xong mới được quét: starts đã tính cả lần này, để lần khởi động sau biết là đã quét dở.
func (p scanPeriod) advance(s *scanSchedule, now time.Time, trusted, idle bool) (next scanPeriod, start bool) {
	if s == nil {
		return p, false
	}
	if trusted && p.day > dayOf(now)+1 {
		// Đồng hồ Máy đã từng chạy nhanh lúc mất mạng. Không đặt lại thì Máy ngừng quét tới
		// ngày đó. Cách nhau một ngày thì chưa phải: Máy vừa sang múi giờ phía tây.
		return startingPeriod(s, now), false
	}
	if due := s.latestDue(now); due > p.day {
		p = scanPeriod{day: due} // Lỡ nhiều kỳ thì chỉ kỳ gần nhất được quét.
	}
	if p.done || !idle {
		return p, false
	}
	if p.starts >= maxPeriodStarts {
		p.done = true // Bị ngắt cả hai lần: bỏ kỳ này (Đ19).
		return p, false
	}
	p.starts++
	return p, true
}

// serverClock đổi giờ của Máy sang giờ server: giờ server lúc nhận HelloResult cộng thời gian
// đã trôi. Đồng hồ Máy chỉnh sai không ảnh hưởng vì chỉ lấy khoảng trôi.
type serverClock struct {
	server time.Time // Giờ server trong HelloResult.
	local  time.Time // Giờ Máy lúc nhận nó.
}

// machineTime ước lượng giờ server trên Máy, cho hạn của lệnh (mục 7 bước 4) và cho lịch (mục
// 24 bước 6). An toàn cho nhiều goroutine: goroutine đọc frame ghi, bên chạy lệnh và lịch đọc.
type machineTime struct {
	clock  Clock                       // Đồng hồ đo thời gian trôi, tiêm vào.
	policy *PolicySupport              // Đồng hồ Windows và múi giờ; nil thì dùng clock và múi giờ hệ thống.
	bootAt time.Time                   // Lúc tiến trình khởi động, theo clock.
	server atomic.Pointer[serverClock] // nil khi từ lúc khởi động chưa mở được phiên nào.
}

// newMachineTime bắt đầu đếm từ lúc này, như Agent vừa khởi động.
//
// Tham số:
//   - clock:  đồng hồ đo thời gian trôi (Config.Clock).
//   - policy: nơi lấy đồng hồ Windows và múi giờ; nil khi Agent không hỗ trợ policy.
func newMachineTime(clock Clock, policy *PolicySupport) *machineTime {
	return &machineTime{clock: clock, policy: policy, bootAt: clock.Now()}
}

// opened ghi giờ server của phiên vừa mở. Gọi ngay khi đọc được HelloResult, trước mọi frame
// sau nó: PolicyUpdate có thể tới liền theo sau và cần giờ này để biết kỳ nào đã qua.
func (m *machineTime) opened(hello *uplinkv1.HelloResult) {
	m.server.Store(&serverClock{server: time.UnixMilli(hello.GetServerTimeUnixMs()), local: m.clock.Now()})
}

// serverNow trả giờ server ước lượng; known = false khi chưa mở được phiên nào.
func (m *machineTime) serverNow() (now time.Time, known bool) {
	at := m.server.Load()
	if at == nil {
		return time.Time{}, false
	}
	return at.server.Add(m.clock.Now().Sub(at.local)), true
}

// localNow trả giờ hiện tại ở múi giờ của Máy. trusted = true khi đó là giờ server, false khi
// phải lấy đồng hồ Windows.
func (m *machineTime) localNow() (now time.Time, trusted bool) {
	now, trusted = m.serverNow()
	if !trusted {
		now = m.clock.Now()
		if m.policy != nil && m.policy.Wall != nil {
			now = m.policy.Wall()
		}
	}
	zone := time.Local
	if m.policy != nil && m.policy.Zone != nil {
		zone = m.policy.Zone()
	}
	return now.In(zone), trusted
}

// scheduleNow là localNow cho việc xét lịch. ok = false khi chưa được xét: vừa khởi động, chưa
// có phiên, và chưa đủ scheduleOfflineWait.
func (m *machineTime) scheduleNow() (now time.Time, trusted, ok bool) {
	now, trusted = m.localNow()
	return now, trusted, trusted || m.clock.Now().Sub(m.bootAt) >= scheduleOfflineWait
}
