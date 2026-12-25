package agentsim

import (
	"context"
	"crypto/sha256"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// waitingScan là lý do của lệnh phải chờ lần quét theo lịch.
const waitingScan = uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_WAITING_SCAN

// scheduleLab là commandLab có thêm lịch. Giờ giả của synctest bắt đầu lúc 0 giờ và Máy ở múi giờ
// UTC, nên lịch "00:30" tới kỳ sau 30 phút. Lần quét theo lịch hiện trong scanned là mã rỗng.
type scheduleLab struct {
	*commandLab
	eventMu sync.Mutex      // Giữ events, cùng lý do với commandLab.mu.
	events  []ScheduleEvent // Mọi bước quét theo lịch, theo thứ tự; đọc qua seen.
}

// newScheduleLab dựng lab đã mở phiên và nhận lịch hằng ngày lúc clock.
func newScheduleLab(t *testing.T, clock string, scan Scanner) *scheduleLab {
	t.Helper()
	l := &scheduleLab{commandLab: &commandLab{t: t, path: filepath.Join(t.TempDir(), "agent.db"), woke: make(chan struct{}, 1), scan: scan}}
	l.policy = &PolicySupport{
		Zone: func() *time.Location { return time.UTC },
		OnSchedule: func(e ScheduleEvent) {
			l.eventMu.Lock()
			defer l.eventMu.Unlock()
			l.events = append(l.events, e)
		},
	}
	l.start()
	l.online(0)
	l.push(scheduleContent(t, clock, everyDay))
	return l
}

// push giao một lịch như server vừa đẩy xuống; nội dung phải áp được.
func (l *scheduleLab) push(content []byte) {
	l.t.Helper()
	sum := sha256.Sum256(content)
	var report *uplinkv1.PolicyReport
	l.runner.policy.handle(l.t.Context(), &uplinkv1.PolicyUpdate{UpdateSeq: 1, Sections: []*uplinkv1.PolicySectionContent{{
		Section: uplinkv1.PolicySection_POLICY_SECTION_SCAN_SCHEDULE, Digest: sum[:], Content: content,
	}}}, func(r *uplinkv1.PolicyReport) error { report = r; return nil })
	require.Equal(l.t, sum[:], report.GetSections()[0].GetAppliedDigest())
	synctest.Wait()
}

// restart dừng Agent, để giờ trôi off, rồi mở lại và mở phiên.
func (l *scheduleLab) restart(off time.Duration) {
	l.t.Helper()
	l.stop()
	time.Sleep(off)
	l.start()
	l.online(0)
}

// seen trả mọi bước quét theo lịch tới lúc này.
func (l *scheduleLab) seen() []ScheduleEvent {
	l.eventMu.Lock()
	defer l.eventMu.Unlock()
	return slices.Clone(l.events)
}

// steps là seen, chỉ lấy tên bước.
func (l *scheduleLab) steps() []string {
	var out []string
	for _, e := range l.seen() {
		out = append(out, e.State)
	}
	return out
}

// longScan là bộ quét chạy hours giờ, báo tiến triển mỗi mười phút.
func longScan(hours int) Scanner {
	return func(ctx context.Context, req ScanRequest) (ScanOutcome, error) {
		for range hours * 6 {
			select {
			case <-ctx.Done():
				return ScanOutcome{}, ctx.Err()
			case <-time.After(10 * time.Minute):
				req.Progress()
			}
		}
		return ScanOutcome{ScanID: "S-" + req.CommandID, NumFiles: 7}, nil
	}
}

// Tới giờ thì quét đúng một lần và báo cáo ghi nguồn là lịch, không gắn lệnh nào. Hôm sau quét tiếp.
func TestScheduleScansAndReports(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newScheduleLab(t, "00:30", nil)
		defer func() { l.stop() }()
		l.after(30*time.Minute - time.Second)
		require.Empty(t, l.scanned())
		l.after(time.Second)
		require.Equal(t, []string{""}, l.scanned(), "bắt đầu đúng giờ hẹn")
		l.after(time.Hour)
		require.Len(t, l.scanned(), 1)
		reports := l.scanReports()
		require.Len(t, reports, 1)
		require.Equal(t, scanv1.ScanSource_SCAN_SOURCE_SCHEDULE, reports[0].GetSource())
		require.Empty(t, reports[0].GetCommandId())
		require.EqualValues(t, 7, reports[0].GetNumFiles())
		require.Empty(t, l.states(), "lịch không sinh kết quả lệnh nào")
		l.restart(22*time.Hour + 50*time.Minute) // 00:20 hôm sau.
		l.after(10 * time.Minute)
		require.Len(t, l.scanned(), 2)
		require.Equal(t, []string{"due", "started", "finished", "due", "started"}, l.steps())
		require.Equal(t, ScheduleEvent{Day: "2000-01-01", State: "finished", Attempt: 1, Mode: uplinkv1.ScanMode_SCAN_MODE_QUICK, ScanID: "S-"}, l.seen()[2])
	})
}

// Bị ngắt vì Agent dừng: quét lại đúng một lần, bị ngắt nữa thì bỏ kỳ đó, kỳ sau quét như thường (Đ19).
func TestScheduleInterruptedScanRunsOnceMore(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newScheduleLab(t, "00:30", longScan(1))
		defer func() { l.stop() }()
		l.after(time.Hour)
		require.Len(t, l.scanned(), 1)
		l.restart(time.Hour)
		require.Len(t, l.scanned(), 2, "quét lại một lần")
		l.after(30 * time.Minute)
		l.restart(time.Hour)
		l.after(2 * time.Hour)
		require.Len(t, l.scanned(), 2, "bị ngắt lần nữa thì bỏ")
		require.Empty(t, l.scanReports())
		l.restart(time.Minute)
		l.after(10 * time.Minute)
		require.Equal(t, []string{"due", "started", "started", "abandoned"}, l.steps(), "đã bỏ thì lần khởi động sau không xét lại")
		l.restart(18*time.Hour + 30*time.Minute) // 00:11 hôm sau.
		l.after(80 * time.Minute)
		require.Len(t, l.scanned(), 3, "kỳ hôm sau vẫn chạy")
		require.Len(t, l.scanReports(), 1)
	})
}

// Agent dừng khi kỳ còn đang chờ lệnh quét xong: kỳ chưa bắt đầu lần nào nên vẫn được quét, và còn đủ
// lượt quét lại.
func TestSchedulePeriodWaitingForCommandSurvivesRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newScheduleLab(t, "00:30", longScan(3))
		defer func() { l.stop() }()
		id := l.send(24 * time.Hour)
		l.after(time.Hour)
		require.Equal(t, []string{id}, l.scanned())
		require.Equal(t, []string{"due"}, l.steps())
		l.restart(time.Minute)
		require.Equal(t, []string{id, ""}, l.scanned())
		require.Equal(t, 1, l.seen()[1].Attempt)
		l.restart(time.Minute)
		require.Equal(t, []string{id, "", ""}, l.scanned())
	})
}

// Bộ quét đứng yên một giờ, hoặc báo lỗi: kỳ đó coi như xong, không quét lại kể cả sau khi khởi động
// lại, và lệnh sau vẫn chạy được (bước 12).
func TestScheduleFailedScanIsNotRepeated(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newScheduleLab(t, "00:30", func(ctx context.Context, req ScanRequest) (ScanOutcome, error) {
			if req.CommandID == "" {
				<-ctx.Done() // Treo tới khi bị dừng.
				return ScanOutcome{}, ctx.Err()
			}
			return ScanOutcome{ScanID: "S"}, nil
		})
		defer func() { l.stop() }()
		l.after(30*time.Minute + scanStallAfter + time.Second)
		require.Equal(t, []string{"due", "started", "failed"}, l.steps())
		id := l.send(time.Hour)
		require.Equal(t, []string{"", id}, l.scanned())
		l.restart(time.Minute)
		l.after(time.Hour)
		require.Len(t, l.scanned(), 2)
		for _, r := range l.scanReports() {
			require.Equal(t, scanv1.ScanSource_SCAN_SOURCE_COMMAND, r.GetSource(), "lần quét hỏng không có báo cáo")
		}
	})
}

// Lệnh tới khi lịch đang quét: báo Đã nhận kèm lý do chờ, rồi chạy khi lịch xong. Server gửi lại lệnh
// trong lúc chờ thì không báo thêm bản trùng.
func TestCommandWaitsForScheduledScan(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newScheduleLab(t, "00:30", longScan(1))
		defer func() { l.stop() }()
		l.after(40 * time.Minute)
		id := l.send(24 * time.Hour)
		l.resend(id, 24*time.Hour)
		l.after(10 * time.Minute)
		require.Equal(t, []string{""}, l.scanned(), "mỗi lúc một lần quét")
		require.Equal(t, []uplinkv1.CommandState{received, received}, l.states())
		require.Equal(t, waitingScan, l.results()[1].GetReason())

		l.after(100 * time.Minute)
		require.Equal(t, []string{"", id}, l.scanned())
		require.Equal(t, []uplinkv1.CommandState{received, received, running, succeeded}, l.states())
		require.Zero(t, l.results()[2].GetReason(), "đã chạy thì hết lý do chờ")
		require.Zero(t, l.results()[3].GetReason())
		require.Len(t, l.scanReports(), 2)
	})
}

// Lệnh chờ một lệnh khác thì không ghi lý do chờ lịch; lịch tới khi lệnh đang chạy thì chờ, và lệnh thứ
// hai cùng chờ với nó được chạy trước (bước 10).
func TestCommandsRunBeforeWaitingSchedule(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newScheduleLab(t, "00:30", longScan(1))
		defer func() { l.stop() }()
		first := l.send(24 * time.Hour)
		l.after(40 * time.Minute)
		require.Equal(t, []string{"due"}, l.steps())
		second := l.send(24 * time.Hour)
		l.after(150 * time.Minute)
		require.Equal(t, []string{first, second, ""}, l.scanned())
		for _, r := range l.results() {
			require.Zero(t, r.GetReason())
		}
	})
}

// Lệnh thứ hai vẫn phải chờ sau khi lịch xong, vì lệnh trước nó chạy: lý do chờ lịch được rút lại.
func TestCommandStopsWaitingForScheduleWhenAnotherCommandRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newScheduleLab(t, "00:30", longScan(1))
		defer func() { l.stop() }()
		l.after(40 * time.Minute)
		l.send(24 * time.Hour)
		second := l.send(24 * time.Hour)
		reasons := func() (out []uplinkv1.CommandResultReason) {
			for _, r := range l.results() {
				if r.GetCommandId() == second && r.GetState() == received {
					out = append(out, r.GetReason())
				}
			}
			return out
		}
		require.Equal(t, []uplinkv1.CommandResultReason{0, waitingScan}, reasons())
		l.after(time.Hour)
		require.Equal(t, []uplinkv1.CommandResultReason{0, waitingScan, 0}, reasons())
	})
}

// Khởi động khi không có mạng: chờ 10 phút rồi tạm dùng đồng hồ Máy, nên Máy không có mạng vẫn được
// quét bù kỳ đã lỡ. Có phiên trong lúc chờ thì xét ngay.
func TestScheduleWithoutSessionWaitsTenMinutes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newScheduleLab(t, "12:30", nil)
		defer func() { l.stop() }()
		l.stop()
		time.Sleep(3*24*time.Hour + 13*time.Hour) // Lỡ bốn kỳ.
		l.start()
		l.after(scheduleOfflineWait - time.Second)
		require.Empty(t, l.scanned())
		l.after(time.Minute)
		require.Len(t, l.scanned(), 1, "lỡ bốn kỳ chỉ quét một lần")
		require.Equal(t, "2000-01-04", l.seen()[0].Day)

		l.stop()
		time.Sleep(24 * time.Hour)
		l.start()
		l.online(0)
		require.Len(t, l.scanned(), 2, "có giờ server thì không phải chờ 10 phút")
	})
}

// Đồng hồ Windows sai lúc mất mạng rồi nối lại: hết quét dồn, và kỳ kế tiếp theo giờ server vẫn chạy.
func TestScheduleRecoversFromWrongClock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newScheduleLab(t, "00:30", nil)
		defer func() { l.stop() }()
		l.policy.Wall = func() time.Time { return time.Now().AddDate(30, 0, 0) }
		l.stop()
		l.start()
		l.after(12 * time.Minute)
		require.Len(t, l.scanned(), 1, "không có mạng thì chỉ còn đồng hồ Máy để tin")
		l.online(0)
		l.after(17 * time.Minute)
		require.Len(t, l.scanned(), 1, "00:29 theo giờ server")
		l.after(time.Minute)
		require.Len(t, l.scanned(), 2, "ngày ở năm 2030 không làm Máy ngừng quét")
		events := l.seen()
		require.Equal(t, "2000-01-01", events[len(events)-1].Day)
	})
}

// Đổi lịch khi đang quét thì lần quét đó chạy tới hết (bước 13). Nhận lại đúng lịch đang dùng thì kỳ
// quét dở vẫn được quét lại sau khi khởi động lại; lịch mới thì không, và lịch trống thì ngừng hẳn.
func TestScheduleChangeWhileScanning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newScheduleLab(t, "00:30", longScan(2))
		defer func() { l.stop() }()
		l.after(time.Hour)
		l.push(scheduleContent(t, "00:30", everyDay))
		l.push(scheduleContent(t, "00:45", everyDay))
		l.after(2 * time.Hour)
		require.Len(t, l.scanned(), 1)
		require.Len(t, l.scanReports(), 1, "lần quét theo lịch cũ chạy tới hết")

		l.restart(22 * time.Hour) // 01:00 hôm sau, quét kỳ 00:45.
		require.Len(t, l.scanned(), 2)
		l.restart(time.Minute)
		l.push(scheduleContent(t, "00:45", everyDay))
		require.Len(t, l.scanned(), 3, "nhận lại cùng lịch không đặt lại kỳ đang dở")

		l.push(nil)
		l.restart(72 * time.Hour)
		l.after(time.Hour)
		require.Len(t, l.scanned(), 3, "không có lịch thì không quét")
	})
}

// Lần quét theo lịch cũ chạy qua giờ hẹn của lịch mới trong cùng ngày: kỳ mới vẫn được quét, ngay khi lần quét cũ
// xong. Hai kỳ cùng ngày nên dễ bị ghi nhầm là đã xong cùng nhau.
func TestScheduleChangedPeriodWaitsForOldScan(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newScheduleLab(t, "00:30", longScan(3))
		defer func() { l.stop() }()
		l.after(time.Hour)
		l.push(scheduleContent(t, "02:00", everyDay))
		l.after(150 * time.Minute) // 03:30, lần quét cũ vừa xong.
		require.Equal(t, []string{"due", "started", "due", "finished", "started"}, l.steps())
		l.after(4 * time.Hour)
		require.Len(t, l.scanned(), 2)
		require.Len(t, l.scanReports(), 2)
	})
}

// Lệnh có kiểu quét Agent không biết, tới khi lịch đang quét: hết chờ thì báo Lỗi đúng một lần, không quay về Đã nhận.
func TestUnknownScanModeAfterWaitingFailsOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newScheduleLab(t, "00:30", longScan(1))
		defer func() { l.stop() }()
		l.after(40 * time.Minute)
		l.runner.accept(t.Context(), &uplinkv1.Command{
			CommandId: "b6a1f0f4-4f4f-4b52-9d53-0a54e1c3a001", ExpiresAtUnixMs: time.Now().Add(24 * time.Hour).UnixMilli(),
			Body: &uplinkv1.Command_Scan{Scan: &uplinkv1.ScanCommand{Mode: 99}},
		})
		l.after(3 * time.Hour)
		require.Equal(t, []uplinkv1.CommandState{received, received, failed}, l.states())
	})
}

// Hàng đợi đầy khi lệnh còn chờ lịch, và server gửi lại lệnh lúc đó: quét xong thì báo cáo quét vẫn phải tới, vì lần
// xếp trước chưa có báo cáo nào.
func TestWaitingCommandKeepsScanReportWhenQueueFull(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newScheduleLab(t, "00:30", longScan(1))
		defer func() { l.stop() }()
		l.after(40 * time.Minute)
		id := l.send(24 * time.Hour)
		l.after(time.Minute)
		l.ackResults()
		l.fillQueue(DefaultQueueLimitBytes)
		l.resend(id, 24*time.Hour)
		l.after(3 * time.Hour)
		require.Equal(t, []string{"", id}, l.scanned())
		l.fillQueue(-DefaultQueueLimitBytes)
		l.after(time.Hour)
		var commands []string
		for _, report := range l.scanReports() {
			commands = append(commands, report.GetCommandId())
		}
		require.ElementsMatch(t, []string{"", id}, commands)
	})
}

// Đĩa đầy: chưa ghi được kỳ thì chưa quét; quét xong mà chưa ghi được thì giữ kết quả, không quét lại và
// không nhận việc mới tới khi ghi được.
func TestScheduleWaitsForDisk(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newScheduleLab(t, "00:30", nil)
		defer func() { l.stop() }()
		full := func(on bool) {
			query := `DROP TRIGGER disk_full`
			if on {
				query = `CREATE TRIGGER disk_full BEFORE UPDATE ON scan_period BEGIN SELECT RAISE(ABORT, 'đĩa đầy'); END`
			}
			_, err := l.st.db.ExecContext(t.Context(), query)
			require.NoError(t, err)
		}
		full(true)
		l.after(45 * time.Minute)
		require.Empty(t, l.scanned())
		full(false)
		l.after(commandTick)
		require.Len(t, l.scanned(), 1)
		full(true)
		l.after(10 * time.Minute)
		require.Len(t, l.scanned(), 1)
		require.Empty(t, l.scanReports())
		full(false)
		l.after(commandTick)
		require.Len(t, l.scanReports(), 1)
		l.after(time.Hour)
		require.Len(t, l.scanned(), 1)
	})
}

// Hàng đợi đầy lúc quét xong, rồi Agent khởi động lại: báo cáo nằm trên đĩa nên vẫn tới, đúng một lần,
// và kỳ không bị quét lại.
func TestScheduleReportSurvivesFullQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newScheduleLab(t, "00:30", nil)
		defer func() { l.stop() }()
		l.fillQueue(DefaultQueueLimitBytes)
		l.after(time.Hour)
		require.Len(t, l.scanned(), 1)
		require.Empty(t, l.scanReports())
		l.restart(time.Minute)
		require.Empty(t, l.scanReports())
		l.fillQueue(-DefaultQueueLimitBytes)
		l.after(time.Hour)
		require.Len(t, l.scanReports(), 1)
		require.Len(t, l.scanned(), 1)
	})
}
