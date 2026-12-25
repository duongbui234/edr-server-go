package agentsim

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"
	_ "time/tzdata" // Múi giờ có trong binary test, không phụ thuộc máy chạy.

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// weekdays và everyDay là các ngày của lịch trong bài thử, 1 là thứ Hai.
var (
	weekdays = []uint32{1, 2, 3, 4, 5}
	everyDay = []uint32{1, 2, 3, 4, 5, 6, 7}
)

// scheduleContent dựng nội dung mục lịch quét như server đẩy xuống.
//
// Tham số:
//   - clock: giờ hẹn "HH:MM".
//   - days:  các ngày trong tuần, tăng dần.
func scheduleContent(t *testing.T, clock string, days []uint32) []byte {
	t.Helper()
	at, err := time.Parse("15:04", clock)
	require.NoError(t, err)
	content, err := proto.MarshalOptions{Deterministic: true}.Marshal(&uplinkv1.ScanScheduleV1{
		Mode: uplinkv1.ScanMode_SCAN_MODE_QUICK, IsoDays: days,
		MinuteOfDay: uint32(at.Hour()*60 + at.Minute()), // #nosec G115 -- dưới 1440.
	})
	require.NoError(t, err)
	return content
}

// scheduleAt là scheduleContent đã đọc thành lịch.
func scheduleAt(t *testing.T, clock string, days []uint32) *scanSchedule {
	t.Helper()
	s, err := parseSchedule(scheduleContent(t, clock, days))
	require.NoError(t, err)
	return s
}

// inZone đọc giờ địa phương "2006-01-02 15:04" ở múi giờ name.
func inZone(t *testing.T, name, value string) time.Time {
	t.Helper()
	zone, err := time.LoadLocation(name)
	require.NoError(t, err)
	at, err := time.ParseInLocation("2006-01-02 15:04", value, zone)
	require.NoError(t, err)
	return at
}

// hanoi và newYork là hai múi giờ của bài thử: một nơi không đổi giờ, một nơi có giờ mùa hè.
const (
	hanoi   = "Asia/Ho_Chi_Minh"
	newYork = "America/New_York"
)

// Nội dung có giá trị Agent không hiểu thì bị từ chối trọn, không đoán: một lịch
// sai ngày còn khó thấy hơn một lịch báo Lỗi.
func TestParseSchedule(t *testing.T) {
	encode := func(s *uplinkv1.ScanScheduleV1) []byte {
		content, err := proto.Marshal(s)
		require.NoError(t, err)
		return content
	}
	off, err := parseSchedule(nil)
	require.NoError(t, err)
	require.Nil(t, off, "nội dung rỗng là không quét theo lịch")

	const quick = uplinkv1.ScanMode_SCAN_MODE_QUICK
	for name, content := range map[string][]byte{
		"không phải Protobuf":   {0xff, 0xff},
		"thiếu kiểu quét":       encode(&uplinkv1.ScanScheduleV1{IsoDays: []uint32{1}}),
		"kiểu quét số lạ":       encode(&uplinkv1.ScanScheduleV1{Mode: 9, IsoDays: []uint32{1}}),
		"không có ngày nào":     encode(&uplinkv1.ScanScheduleV1{Mode: quick, MinuteOfDay: 60}),
		"ngày 0":                encode(&uplinkv1.ScanScheduleV1{Mode: quick, IsoDays: []uint32{0}}),
		"ngày 8":                encode(&uplinkv1.ScanScheduleV1{Mode: quick, IsoDays: []uint32{8}}),
		"ngày trùng":            encode(&uplinkv1.ScanScheduleV1{Mode: quick, IsoDays: []uint32{2, 2}}),
		"phút 1440":             encode(&uplinkv1.ScanScheduleV1{Mode: quick, IsoDays: []uint32{1}, MinuteOfDay: 1440}),
		"phút tràn số nguyên":   encode(&uplinkv1.ScanScheduleV1{Mode: quick, IsoDays: []uint32{1}, MinuteOfDay: 1 << 31}),
		"ngày không theo dãy":   encode(&uplinkv1.ScanScheduleV1{Mode: quick, IsoDays: []uint32{5, 1}}),
		"bị cắt cụt giữa chừng": scheduleContent(t, "12:30", weekdays)[:3],
	} {
		t.Run(name, func(t *testing.T) {
			_, err := parseSchedule(content)
			require.Error(t, err)
		})
	}
}

// Kỳ gần nhất có giờ hẹn không muộn hơn bây giờ (LLD 9.3 mục 24 bước 7). 28/12/2026
// là thứ Hai.
func TestLatestDue(t *testing.T) {
	for _, tt := range []struct {
		name  string
		clock string
		days  []uint32
		now   string
		want  string
	}{
		{"đúng giờ hẹn", "12:30", weekdays, "2026-12-29 12:30", "2026-12-29"},
		{"trước giờ hẹn một phút", "12:30", weekdays, "2026-12-29 12:29", "2026-12-28"},
		{"cuối tuần lấy thứ Sáu", "12:30", weekdays, "2026-12-27 20:00", "2026-12-25"},
		{"một ngày mỗi tuần, chưa tới giờ", "02:00", []uint32{7}, "2026-12-27 01:59", "2026-12-20"},
		{"một ngày mỗi tuần, vừa qua giờ", "02:00", []uint32{7}, "2026-12-27 02:00", "2026-12-27"},
		{"0 giờ 0 phút tính cho ngày mới", "00:00", everyDay, "2027-01-01 00:00", "2027-01-01"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := scheduleAt(t, tt.clock, tt.days).latestDue(inZone(t, hanoi, tt.now))
			require.Equal(t, tt.want, got.String())
		})
	}
}

// Quyết định của một lần xét, theo từng dòng của mục 24 bước 7, 9, 10, 11.
func TestScanPeriodAdvance(t *testing.T) {
	now := inZone(t, hanoi, "2026-12-31 08:10") // Thứ Năm, trước giờ hẹn; kỳ gần nhất là thứ Tư 30/12.
	schedule := scheduleAt(t, "12:30", weekdays)
	day := func(value string) localDay { return dayOf(inZone(t, hanoi, value+" 00:00")) }
	for _, tt := range []struct {
		name    string
		before  scanPeriod
		trusted bool // Đang xét bằng giờ server.
		busy    bool // Đang có lần quét khác, hoặc lệnh vừa chiếm lượt.
		want    scanPeriod
		start   bool
	}{
		{name: "lỡ hai kỳ thì quét một lần, ở kỳ gần nhất", trusted: true,
			before: scanPeriod{day: day("2026-12-28"), starts: 1, done: true},
			want:   scanPeriod{day: day("2026-12-30"), starts: 1}, start: true},
		{name: "kỳ đã xong", trusted: true,
			before: scanPeriod{day: day("2026-12-30"), starts: 1, done: true},
			want:   scanPeriod{day: day("2026-12-30"), starts: 1, done: true}},
		{name: "tới kỳ khi đang bận thì ghi lại và chờ", trusted: true, busy: true,
			before: scanPeriod{day: day("2026-12-28"), starts: 1, done: true},
			want:   scanPeriod{day: day("2026-12-30")}},
		{name: "kỳ còn chờ, chưa bắt đầu, vẫn được quét", trusted: true,
			before: scanPeriod{day: day("2026-12-30")},
			want:   scanPeriod{day: day("2026-12-30"), starts: 1}, start: true},
		{name: "bị ngắt một lần thì quét lại (Đ19)", trusted: true,
			before: scanPeriod{day: day("2026-12-30"), starts: 1},
			want:   scanPeriod{day: day("2026-12-30"), starts: 2}, start: true},
		{name: "bị ngắt hai lần thì bỏ kỳ (Đ19)", trusted: true,
			before: scanPeriod{day: day("2026-12-30"), starts: 2},
			want:   scanPeriod{day: day("2026-12-30"), starts: 2, done: true}},
		{name: "lần quét lại đang chạy thì chưa bỏ kỳ", trusted: true, busy: true,
			before: scanPeriod{day: day("2026-12-30"), starts: 2},
			want:   scanPeriod{day: day("2026-12-30"), starts: 2}},
		{name: "bị ngắt hai lần nhưng đã tới kỳ mới", trusted: true,
			before: scanPeriod{day: day("2026-12-29"), starts: 2},
			want:   scanPeriod{day: day("2026-12-30"), starts: 1}, start: true},
		{name: "ngày đã xử lý ở tương lai xa thì đặt lại, không quét", trusted: true,
			before: scanPeriod{day: day("2030-03-01"), starts: 1, done: true},
			want:   scanPeriod{day: day("2026-12-30"), done: true}},
		{name: "ngày mai thì chưa coi là tương lai: vừa đổi múi giờ", trusted: true,
			before: scanPeriod{day: day("2027-01-01"), starts: 1, done: true},
			want:   scanPeriod{day: day("2027-01-01"), starts: 1, done: true}},
		{name: "không có giờ server thì không đặt lại", trusted: false,
			before: scanPeriod{day: day("2030-03-01"), starts: 1, done: true},
			want:   scanPeriod{day: day("2030-03-01"), starts: 1, done: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, start := tt.before.advance(schedule, now, tt.trusted, !tt.busy)
			require.Equal(t, tt.want, got)
			require.Equal(t, tt.start, start)
		})
	}

	t.Run("không có lịch thì không làm gì", func(t *testing.T) {
		before := scanPeriod{day: day("2026-12-28"), starts: 1}
		got, start := before.advance(nil, now, true, true)
		require.Equal(t, before, got)
		require.False(t, start)
	})
}

// scheduleSim là một Máy xét lịch theo phút, dùng đúng các hàm của sản phẩm (machineTime,
// advance) mà không cần đĩa hay goroutine, nên chạy được hàng nghìn ngày giả.
type scheduleSim struct {
	t        *testing.T
	schedule *scanSchedule
	clock    *simClock
	time     *machineTime  // Dựng lại ở mỗi lần bật Máy, như tiến trình mới.
	bootedAt time.Time     // Giờ thật lúc bật.
	period   scanPeriod    // Phần nằm trên đĩa: còn nguyên khi tắt Máy.
	runs     []scheduleRun // Các lần quét đã chạy.
}

// scheduleRun là một lần quét của scheduleSim.
type scheduleRun struct {
	day localDay  // Kỳ được quét.
	at  time.Time // Giờ thật.
}

// simClock là đồng hồ của Máy mô phỏng. Now là đồng hồ đơn điệu, luôn đúng; wall là đồng hồ
// Windows, lệch theo skew.
type simClock struct {
	now  time.Time
	skew func(time.Time) time.Duration
	zone *time.Location
}

func (c *simClock) Now() time.Time                       { return c.now }
func (c *simClock) After(time.Duration) <-chan time.Time { return nil } // Không ai chờ trong mô phỏng.
func (c *simClock) wall() time.Time                      { return c.now.Add(c.skew(c.now)) }

// simPlan là kịch bản của một Máy mô phỏng.
type simPlan struct {
	clock  string                        // Giờ hẹn.
	zone   string                        // Múi giờ của Máy.
	start  string                        // Giờ địa phương lúc nhận lịch.
	days   int                           // Số ngày chạy.
	step   time.Duration                 // Nhịp xét; 0 là một phút.
	skew   func(time.Time) time.Duration // Đồng hồ Windows lệch bao nhiêu; nil là đúng.
	on     func(time.Time) bool          // Máy có bật không; nil là luôn bật.
	online func(time.Time) bool          // Có mở được phiên không; nil là luôn được.
}

// play chạy kịch bản và trả các lần quét. Máy mở phiên một phút sau khi bật; phiên mở rồi thì
// giữ giờ server tới khi tắt Máy.
func (p simPlan) play(t *testing.T) *scheduleSim {
	t.Helper()
	yes := func(time.Time) bool { return true }
	if p.on == nil {
		p.on = yes
	}
	if p.online == nil {
		p.online = yes
	}
	if p.skew == nil {
		p.skew = func(time.Time) time.Duration { return 0 }
	}
	if p.step == 0 {
		p.step = time.Minute
	}
	start := inZone(t, p.zone, p.start)
	clock := &simClock{now: start, skew: p.skew, zone: start.Location()}
	s := &scheduleSim{t: t, schedule: scheduleAt(t, p.clock, everyDay), clock: clock}
	s.boot()
	s.period = scanPeriod{day: s.schedule.latestDue(start), done: true} // Vừa nhận lịch (Đ14).
	up := true
	for ; clock.now.Before(start.Add(time.Duration(p.days) * 24 * time.Hour)); clock.now = clock.now.Add(p.step) {
		was := up
		if up = p.on(clock.now); !up {
			continue
		}
		if !was {
			s.boot()
		}
		if _, known := s.time.serverNow(); !known && p.online(clock.now) && clock.now.Sub(s.bootedAt) >= time.Minute {
			s.time.opened(&uplinkv1.HelloResult{ServerTimeUnixMs: clock.now.UnixMilli()})
		}
		s.tick()
	}
	return s
}

// boot bật Máy: tiến trình mới chưa biết giờ server.
func (s *scheduleSim) boot() {
	s.bootedAt = s.clock.now
	s.time = newMachineTime(s.clock, &PolicySupport{Wall: s.clock.wall, Zone: func() *time.Location { return s.clock.zone }})
}

// tick là một lần xét. Lần quét của mô phỏng xong ngay.
func (s *scheduleSim) tick() {
	now, trusted, ok := s.time.scheduleNow()
	if !ok {
		return
	}
	next, start := s.period.advance(s.schedule, now, trusted, true)
	if start {
		next.done = true
		s.runs = append(s.runs, scheduleRun{day: next.day, at: s.clock.now})
	}
	s.period = next
}

// requireNoRepeat kiểm không kỳ nào được quét hai lần.
func (s *scheduleSim) requireNoRepeat(t *testing.T) {
	t.Helper()
	seen := map[localDay]time.Time{}
	for _, run := range s.runs {
		require.NotContains(t, seen, run.day, "kỳ %s quét lúc %s và %s", run.day, seen[run.day], run.at)
		seen[run.day] = run.at
	}
}

// longestGap trả khoảng dài nhất giữa hai lần quét liền nhau tính từ giờ after, gồm cả đoạn từ
// after tới lần quét đầu và từ lần quét cuối tới lúc dừng.
func (s *scheduleSim) longestGap(after time.Time) time.Duration {
	last, longest := after, time.Duration(0)
	for _, run := range s.runs {
		if run.at.After(after) {
			longest, last = max(longest, run.at.Sub(last)), run.at
		}
	}
	return max(longest, s.clock.now.Sub(last))
}

// times in giờ địa phương các lần quét, để so với ví dụ trong LLD.
func (s *scheduleSim) times() []string {
	var out []string
	for _, run := range s.runs {
		out = append(out, run.at.In(s.clock.zone).Format("2006-01-02 15:04"))
	}
	return out
}

// Lỡ kỳ, nhận lịch sau giờ hẹn, và hai ngày đổi giờ mùa hè: mỗi ngày nhiều nhất một lần quét.
func TestScheduleDays(t *testing.T) {
	// between trả hàm báo Máy tắt trong [from, to) giờ địa phương.
	offBetween := func(zone, from, to string) func(time.Time) bool {
		a, b := inZone(t, zone, from), inZone(t, zone, to)
		return func(at time.Time) bool { return at.Before(a) || !at.Before(b) }
	}
	for _, tt := range []struct {
		name string
		plan simPlan
		want []string
	}{
		{
			// Ví dụ KT-09 ở mục 18: nhận lịch chiều thứ Hai, tắt qua kỳ thứ Ba và thứ Tư.
			name: "lỡ hai kỳ quét bù một lần",
			plan: simPlan{clock: "12:30", zone: hanoi, start: "2026-12-28 14:32", days: 3,
				on: offBetween(hanoi, "2026-12-28 17:00", "2026-12-31 08:09")},
			want: []string{"2026-12-31 08:10", "2026-12-31 12:30"},
		},
		{
			name: "nhận lịch trước giờ hẹn thì quét ngay hôm đó",
			plan: simPlan{clock: "12:30", zone: hanoi, start: "2026-12-28 12:00", days: 1},
			want: []string{"2026-12-28 12:30"},
		},
		{
			name: "nhận lịch sau giờ hẹn thì chờ hôm sau (Đ14)",
			plan: simPlan{clock: "12:30", zone: hanoi, start: "2026-12-28 12:31", days: 1},
			want: []string{"2026-12-29 12:30"},
		},
		{
			// 08/03/2026 New York nhảy từ 02:00 sang 03:00 nên không có 02:30.
			name: "giờ hẹn không tồn tại thì chạy khi giờ địa phương vượt qua nó",
			plan: simPlan{clock: "02:30", zone: newYork, start: "2026-03-07 12:00", days: 2},
			want: []string{"2026-03-08 03:00", "2026-03-09 02:30"},
		},
		{
			// 01/11/2026 New York lùi từ 02:00 về 01:00 nên có hai lần 01:30.
			name: "giờ hẹn lặp lại thì quét một lần",
			plan: simPlan{clock: "01:30", zone: newYork, start: "2026-10-31 12:00", days: 2},
			want: []string{"2026-11-01 01:30", "2026-11-02 01:30"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := tt.plan.play(t)
			require.Equal(t, tt.want, s.times())
			s.requireNoRepeat(t)
		})
	}
}

// Máy mang đi nơi khác: giờ hẹn theo múi giờ mới, và ngày đã quét không quét lại.
func TestScheduleAcrossZones(t *testing.T) {
	for _, tt := range []struct {
		name     string
		from, to string
		want     []string // Giờ ở múi giờ mới.
	}{
		// Quét 12:30 thứ Hai ở Hà Nội; sang New York thì đồng hồ lùi 12 giờ, kỳ thứ Hai đã xong.
		{"đi về phía tây", hanoi, newYork, []string{"2026-12-28 00:30", "2026-12-29 12:30"}},
		{"đi về phía đông", newYork, hanoi, []string{"2026-12-29 00:30", "2026-12-29 12:30"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			start := inZone(t, tt.from, "2026-12-28 12:00")
			moved := inZone(t, tt.to, "2026-12-28 12:00").Location()
			clock := &simClock{now: start, skew: func(time.Time) time.Duration { return 0 }, zone: start.Location()}
			s := &scheduleSim{t: t, schedule: scheduleAt(t, "12:30", everyDay), clock: clock}
			s.boot()
			s.time.opened(&uplinkv1.HelloResult{ServerTimeUnixMs: start.UnixMilli()})
			s.period = scanPeriod{day: s.schedule.latestDue(start), done: true}
			for ; len(s.runs) < len(tt.want) && clock.now.Before(start.Add(72*time.Hour)); clock.now = clock.now.Add(time.Minute) {
				if clock.now.Sub(start) == time.Hour {
					clock.zone = moved
				}
				s.tick()
			}
			require.Equal(t, tt.want, s.times())
			s.requireNoRepeat(t)
		})
	}
}

// Đồng hồ Windows sai (LLD 9.3 mục 29): có phiên thì không trùng kỳ, và từ lúc có giờ server thì
// không khoảng nào dài hơn một kỳ.
func TestScheduleIgnoresWrongMachineClock(t *testing.T) {
	const zone, from = hanoi, "2026-12-01 00:00"
	day0 := inZone(t, zone, from)
	at := func(days, hours int) time.Time { return day0.Add(time.Duration(days*24+hours) * time.Hour) }
	workday := func(now time.Time) bool { h := now.In(day0.Location()).Hour(); return h >= 8 && h < 18 }
	fast := func(until time.Time) func(time.Time) time.Duration { // Nhanh 20 ngày tới giờ until.
		return func(now time.Time) time.Duration {
			if now.Before(until) {
				return 20 * 24 * time.Hour
			}
			return 0
		}
	}
	const period = 24 * time.Hour
	for _, tt := range []struct {
		name    string
		plan    simPlan
		trusted time.Time // Từ giờ này Máy luôn mở được phiên.
	}{
		{"lùi một ngày khi có phiên", simPlan{days: 30, skew: func(now time.Time) time.Duration {
			if now.After(at(5, 13)) {
				return -24 * time.Hour
			}
			return 0
		}}, day0},
		{"nhảy tới năm 2030 hai giờ rồi chỉnh lại", simPlan{days: 30, skew: func(now time.Time) time.Duration {
			if now.After(at(5, 9)) && now.Before(at(5, 11)) {
				return 1200 * 24 * time.Hour
			}
			return 0
		}}, day0},
		{"nhanh 20 ngày suốt 20 ngày, có phiên", simPlan{days: 60, skew: fast(at(20, 0))}, day0},
		{"nhanh 20 ngày suốt 20 ngày, tắt mỗi đêm", simPlan{days: 60, skew: fast(at(20, 0)), on: workday}, day0},
		{"nhanh 20 ngày, mất mạng 10 ngày từ lúc khởi động rồi nối lại", simPlan{days: 40, on: workday, skew: fast(at(40, 0)),
			online: func(now time.Time) bool { return !now.Before(at(10, 0)) }}, at(10, 8)},
		{"năm 2030 khi mất mạng, chỉnh lại rồi nối lại", simPlan{days: 30, on: workday,
			online: func(now time.Time) bool { return !now.Before(at(10, 0)) },
			skew: func(now time.Time) time.Duration {
				if now.Before(at(9, 0)) {
					return 1200 * 24 * time.Hour
				}
				return 0
			}}, at(10, 8)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.plan.clock, tt.plan.zone, tt.plan.start = "12:30", zone, from
			s := tt.plan.play(t)
			seen := map[localDay]bool{}
			for _, run := range s.runs {
				if !run.at.Before(tt.trusted) { // Lúc mất mạng thì ngày của Máy là ngày sai, không so được.
					require.False(t, seen[run.day], "kỳ %s quét hai lần", run.day)
					seen[run.day] = true
				}
			}
			// Từ lúc có giờ server thì ngày nào cũng quét.
			require.LessOrEqual(t, s.longestGap(tt.trusted), period, "%v", s.times())
		})
	}

	t.Run("mất mạng cả 30 ngày, đồng hồ đúng", func(t *testing.T) {
		s := simPlan{clock: "12:30", zone: zone, start: from, days: 30, on: workday, online: func(time.Time) bool { return false }}.play(t)
		s.requireNoRepeat(t)
		require.Len(t, s.runs, 30, "không có mạng vẫn quét mỗi ngày")
	})
}

// Chưa mở được phiên thì chờ đủ 10 phút mới tạm dùng đồng hồ Máy (mục 24 bước 6). Phiên mở trong
// lúc đó thì dùng giờ server ngay.
func TestScheduleNowWaitsForSession(t *testing.T) {
	boot := inZone(t, hanoi, "2026-12-29 12:00")
	clock := &simClock{now: boot, skew: func(time.Time) time.Duration { return 48 * time.Hour }, zone: boot.Location()}
	m := newMachineTime(clock, &PolicySupport{Wall: clock.wall, Zone: func() *time.Location { return clock.zone }})
	clock.now = boot.Add(10*time.Minute - time.Second)
	_, _, ok := m.scheduleNow()
	require.False(t, ok, "chưa đủ 10 phút")
	clock.now = boot.Add(10 * time.Minute)
	now, trusted, ok := m.scheduleNow()
	require.True(t, ok)
	require.False(t, trusted)
	require.Equal(t, "2026-12-31 12:10", now.Format("2006-01-02 15:04"), "đồng hồ Máy, dù nó sai")

	m.opened(&uplinkv1.HelloResult{ServerTimeUnixMs: clock.now.UnixMilli()})
	clock.now = clock.now.Add(5 * time.Minute)
	now, trusted, ok = m.scheduleNow()
	require.True(t, ok)
	require.True(t, trusted)
	require.Equal(t, "2026-12-29 12:15", now.Format("2006-01-02 15:04"), "giờ server cộng thời gian đã trôi")
}

// 60 kịch bản đồng hồ Windows nhảy ngẫu nhiên tới 9 ngày trên Máy tắt mỗi đêm nhưng ngày nào cũng
// mở được phiên: không trùng kỳ, không hai lần quét cách nhau dưới 12 giờ, không ngày nào bị bỏ.
// Hạt giống cố định nên lần chạy nào cũng ra cùng kịch bản.
func TestScheduleSurvivesRandomClockJumps(t *testing.T) {
	const days = 24
	day0 := inZone(t, hanoi, "2026-12-01 00:00")
	for seed := range uint64(60) {
		t.Run(fmt.Sprintf("hạt giống %d", seed), func(t *testing.T) {
			random := rand.New(rand.NewPCG(9, seed)) // #nosec G404 -- kịch bản thử, cần lặp lại được.
			type jump struct {
				from, to time.Time
				by       time.Duration
			}
			var jumps []jump
			for range 3 {
				from := day0.Add(time.Duration(random.IntN(14*24*60)) * time.Minute)
				jumps = append(jumps, jump{from: from, to: from.Add(time.Duration(1+random.IntN(90)) * time.Hour),
					by: time.Duration(random.IntN(2*9*24*60)-9*24*60) * time.Minute})
			}
			s := simPlan{
				clock: "12:30", zone: hanoi, start: "2026-12-01 00:00", days: days, step: 3 * time.Minute,
				on: func(now time.Time) bool { h := now.In(day0.Location()).Hour(); return h >= 8 && h < 18 },
				skew: func(now time.Time) time.Duration {
					for _, j := range jumps {
						if !now.Before(j.from) && now.Before(j.to) {
							return j.by
						}
					}
					return 0
				},
			}.play(t)
			s.requireNoRepeat(t)
			require.Len(t, s.runs, days)
			for i := 1; i < len(s.runs); i++ {
				require.GreaterOrEqual(t, s.runs[i].at.Sub(s.runs[i-1].at), 12*time.Hour)
			}
		})
	}
}
