package agentsim

import (
	"context"
	"time"

	"google.golang.org/protobuf/proto"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
)

// Các giá trị của ScheduleEvent.State.
const (
	scheduleDue       = "due"       // Tới kỳ và đã ghi xuống đĩa.
	scheduleStarted   = "started"   // Bộ quét vừa chạy.
	scheduleFinished  = "finished"  // Quét xong, báo cáo đã lưu.
	scheduleFailed    = "failed"    // Bộ quét lỗi hoặc đứng yên; kỳ này coi như xong.
	scheduleAbandoned = "abandoned" // Bị ngắt hai lần nên bỏ kỳ (Đ19).
)

// stepSchedule xét lịch một lần (LLD 9.3 mục 24 bước 6–11). commandRunner.step gọi sau khi đã xét
// lệnh, nên scan khác nil cả khi một lệnh vừa chiếm lượt.
//
// Tham số:
//   - scan: lần quét đang chạy; nil khi rảnh.
//   - wait: thời gian tối đa tới lần xét kế tiếp mà phần lệnh cần.
//
// Trả lần quét đang chạy sau bước này và wait, rút ngắn để thức dậy đúng đầu phút sau: giờ hẹn
// tính bằng phút, nên kỳ bắt đầu đúng giờ thay vì muộn tới một nhịp.
func (r *commandRunner) stepSchedule(ctx context.Context, scan *activeScan, wait time.Duration) (*activeScan, time.Duration) {
	now, trusted, ok := r.time.scheduleNow()
	if !ok {
		return scan, wait // Vừa khởi động và chưa có phiên; phiên mở thì notify đánh thức.
	}
	wait = min(wait, time.Minute-time.Duration(now.Second())*time.Second-time.Duration(now.Nanosecond()))
	tick, err := r.st.tickSchedule(ctx, now, trusted, scan == nil)
	if err != nil {
		// Chưa ghi được kỳ thì chưa quét, như chưa ghi được RUNNING của lệnh. Nhịp sau thử lại.
		if ctx.Err() == nil {
			r.log.WarnContext(ctx, "chưa xét được lịch quét", "err", err)
		}
		return scan, wait
	}
	if tick.period.day > tick.before.day {
		r.scheduleEvent(scheduledScan{day: tick.period.day, mode: tick.mode}, scheduleDue, "")
	}
	current := scheduledScan{day: tick.period.day, attempt: tick.period.starts, mode: tick.mode}
	switch {
	case tick.start:
		scan = r.launch(ctx, &activeScan{schedule: &current}, tick.mode)
		r.scheduleEvent(current, scheduleStarted, "")
	case tick.period.done && !tick.before.done && tick.period.day == tick.before.day:
		r.log.WarnContext(ctx, "bỏ kỳ quét vì đã bị ngắt hai lần", "kỳ", tick.period.day.String())
		r.scheduleEvent(current, scheduleAbandoned, "")
	}
	return scan, wait
}

// finishSchedule đổi kết quả của bộ quét thành việc phải ghi xuống đĩa (bước 12, 15). Kỳ luôn thành đã
// xong, kể cả khi bộ quét lỗi hay đứng yên: chỉ lần quét bị ngắt vì Agent dừng mới được quét lại. Chỉ
// lần quét trọn vẹn mới có báo cáo.
//
// Trả hàm ghi, dùng lại được tới khi nó trả true.
func (r *commandRunner) finishSchedule(ctx context.Context, scan *activeScan, result scanResult) func(context.Context) bool {
	scan.cancel()
	var (
		report  []byte
		current = *scan.schedule
		state   = scheduleFinished
		scanID  = result.outcome.ScanID
		err     = result.err
	)
	if err == nil && !scan.stalled {
		report, err = proto.Marshal(&scanv1.ScanItemV1{
			EventTimeUnixMs: r.clock.Now().UnixMilli(), // Giờ quét xong theo Máy.
			Body: &scanv1.ScanItemV1_ScanReport{ScanReport: &scanv1.ScanReport{
				ScanId: result.outcome.ScanID, NumFiles: result.outcome.NumFiles, NumDetections: result.outcome.NumDetections,
				Source: scanv1.ScanSource_SCAN_SOURCE_SCHEDULE, // Không có command_id: không lệnh nào gây ra lần quét này.
			}},
		})
	}
	if err != nil || scan.stalled {
		state, scanID, report = scheduleFailed, "", nil
		// Không trang nào hiện lỗi này, nên log của Agent là chỗ duy nhất biết vì sao kỳ không có báo cáo.
		r.log.WarnContext(ctx, "lần quét theo lịch không xong", "kỳ", current.day.String(), "đứng yên", scan.stalled, "err", err)
	}
	return func(ctx context.Context) bool {
		if err := r.st.finishPeriod(ctx, current.day, report); err != nil {
			if ctx.Err() == nil {
				r.log.WarnContext(ctx, "chưa ghi được kỳ quét", "kỳ", current.day.String(), "err", err)
			}
			return false
		}
		r.scheduleEvent(current, state, scanID)
		return true
	}
}

// scheduleEvent báo một bước cho PolicySupport.OnSchedule nếu có.
func (r *commandRunner) scheduleEvent(s scheduledScan, state, scanID string) {
	if r.policy.support.OnSchedule != nil {
		r.policy.support.OnSchedule(ScheduleEvent{Day: s.day.String(), State: state, Attempt: s.attempt, Mode: s.mode, ScanID: scanID})
	}
}
