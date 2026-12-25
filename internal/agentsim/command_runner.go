package agentsim

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"
	"unicode/utf8"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Các mốc thời gian của lệnh trên Máy (LLD 9.3 mục 7).
const (
	// commandExpirySkew: dung sai khi so hạn. Hạn theo đồng hồ Agent
	// Management, giờ server Agent biết là của Agent Gateway; hai máy lệch nhau
	// vài phút không được làm mất một lệnh còn hạn.
	commandExpirySkew = 5 * time.Minute
	// scanStallAfter: bộ quét không tiến thêm byte hay tệp nào trong khoảng này
	// thì bị dừng (Đ10), nếu không lệnh sau chờ mãi.
	scanStallAfter = time.Hour
	// snapshotRepeat: báo lại lệnh chưa xong sau mỗi khoảng này, để server
	// không coi một lần quét dài là Agent im lặng.
	snapshotRepeat = 6 * time.Hour
	// commandTick: nhịp thử lại việc còn nợ: ghi sổ lỗi, hàng đợi đầy.
	commandTick = time.Minute
	// commandDetailRunes: số ký tự tối đa của lời giải thích.
	commandDetailRunes = 1000
)

// ScanRequest là một lần quét theo lệnh, giao cho bộ quét.
type ScanRequest struct {
	CommandID string            // Lệnh đã gây ra lần quét.
	Mode      uplinkv1.ScanMode // Quét nhanh hay toàn bộ; luôn là giá trị đã biết.
	// Progress báo vừa quét thêm được byte hoặc tệp. Gọi từ goroutine nào cũng
	// được; lâu quá scanStallAfter không gọi thì lần quét bị dừng.
	Progress func()
}

// ScanOutcome là kết quả một lần quét đã xong.
type ScanOutcome struct {
	ScanID        string // Mã lần quét do bộ quét cấp, dùng chung với ScanReport.
	NumFiles      uint32 // Số tệp đã quét.
	NumDetections uint32 // Số phát hiện.
}

// Scanner là bộ quét của máy giả lập. Hàm chạy tới khi xong hoặc ctx bị huỷ
// (Agent dừng, hay bộ quét bị coi là treo), và phải thoát khi ctx bị huỷ: Agent
// chờ nó trước khi dừng. Lỗi trả về thành lý do SCAN_ENGINE.
type Scanner func(ctx context.Context, req ScanRequest) (ScanOutcome, error)

// CommandSupport bật việc nhận lệnh của máy giả lập (Config.Commands).
type CommandSupport struct {
	// Scan: bộ quét; bắt buộc.
	Scan Scanner
	// Woke: mỗi giá trị là một lần Máy vừa thức dậy. Lúc ngủ không tính là bộ
	// quét đứng yên. nil khi Máy không ngủ; không đóng kênh.
	Woke <-chan struct{}
}

// supported trả các loại lệnh khai trong Hello; nil khi c là nil, tức Agent
// bản cũ chưa biết nhận lệnh.
func (c *CommandSupport) supported() []uplinkv1.CommandKind {
	if c == nil {
		return nil
	}
	return []uplinkv1.CommandKind{uplinkv1.CommandKind_COMMAND_KIND_SCAN}
}

// commandRunner làm các lệnh trong sổ, mỗi lúc một lần quét. Một goroutine
// (run) giữ mọi quyết định; bộ quét chạy trên goroutine riêng để lệnh đang chờ
// vẫn được kiểm hạn. Sống qua nhiều phiên: mất mạng không dừng lần quét.
type commandRunner struct {
	support *CommandSupport // Bộ quét và tín hiệu thức dậy.
	st      *State          // Sổ lệnh và hàng đợi.
	clock   Clock           // Đồng hồ của Máy, tiêm vào.
	log     *slog.Logger    // Nơi ghi lỗi tệp và lệnh bị dừng.
	// changed: vừa có lệnh mới hoặc vừa mở phiên. Sức chứa 1: nhiều tín hiệu
	// dồn lại chỉ cần đọc sổ một lần.
	changed chan struct{}
	// server: giờ server biết được ở phiên gần nhất; nil khi từ lúc tiến trình
	// chạy chưa mở được phiên nào.
	server atomic.Pointer[serverClock]
}

// serverClock đổi giờ của Máy sang giờ server: giờ server lúc nhận HelloResult
// cộng thời gian đã trôi. Đồng hồ Máy chỉnh sai không ảnh hưởng vì chỉ lấy
// khoảng trôi.
type serverClock struct {
	server time.Time // Giờ server trong HelloResult.
	local  time.Time // Giờ Máy lúc nhận nó.
}

// newCommandRunner dựng runner từ cấu hình. cfg.Commands phải khác nil.
func newCommandRunner(cfg Config, st *State) *commandRunner {
	return &commandRunner{
		support: cfg.Commands, st: st, clock: cfg.clock(), log: cfg.logger(),
		changed: make(chan struct{}, 1),
	}
}

// notify đánh thức run. Không bao giờ chờ.
func (r *commandRunner) notify() {
	select {
	case r.changed <- struct{}{}:
	default: // Đã có tín hiệu chưa đọc.
	}
}

// accept nhận một frame Command. Chạy trên goroutine đọc frame của phiên nên
// chỉ ghi sổ rồi về. Ghi lỗi thì bỏ frame: server gửi lại sau.
//
// Tham số:
//   - ctx: context của stream.
//   - cmd: lệnh vừa tới.
func (r *commandRunner) accept(ctx context.Context, cmd *uplinkv1.Command) {
	if err := r.st.acceptCommand(ctx, cmd); err != nil {
		r.log.WarnContext(ctx, "chưa nhận được lệnh, chờ server gửi lại", "command_id", cmd.GetCommandId(), "err", err)
		return
	}
	r.notify()
}

// opened ghi giờ server của phiên vừa mở. Lệnh nhận trước khi khởi động lại
// chờ tới lúc này mới kiểm được hạn.
func (r *commandRunner) opened(hello *uplinkv1.HelloResult) {
	r.server.Store(&serverClock{server: time.UnixMilli(hello.GetServerTimeUnixMs()), local: r.clock.Now()})
	r.notify()
}

// untilExpired trả thời gian còn lại tới lúc lệnh c bị coi là quá hạn, gồm
// dung sai; số không dương nghĩa là đã quá hạn. ok = false khi chưa biết giờ
// server.
func (r *commandRunner) untilExpired(c commandRecord) (left time.Duration, ok bool) {
	at := r.server.Load()
	if at == nil {
		return 0, false
	}
	now := at.server.Add(r.clock.Now().Sub(at.local))
	return time.UnixMilli(c.expiresAtMs).Add(commandExpirySkew).Sub(now), true
}

// activeScan là lần quét đang chạy.
type activeScan struct {
	command  commandRecord      // Lệnh ở RUNNING.
	cancel   context.CancelFunc // Dừng bộ quét.
	done     chan scanResult    // Sức chứa 1: bộ quét trả kết quả không phải chờ run.
	progress atomic.Int64       // UnixNano của lần tiến gần nhất, theo đồng hồ Máy.
	stalled  bool               // run đã dừng nó vì đứng yên; chỉ run đọc, ghi.
}

// scanResult là cái bộ quét trả về.
type scanResult struct {
	outcome ScanOutcome // Có nghĩa khi err là nil.
	err     error       // Lỗi của bộ quét, hoặc context.Canceled khi bị dừng.
}

// run làm lệnh tới khi ctx bị huỷ, rồi dừng bộ quét và chờ nó thoát. Lệnh đang
// chạy lúc đó vẫn ở RUNNING trong sổ; lần khởi động sau báo Bị gián đoạn.
func (r *commandRunner) run(ctx context.Context) {
	var (
		scan     *activeScan
		pending  *commandRecord               // Trạng thái cuối chưa ghi được vào sổ (đĩa đầy).
		report   *scanv1.ScanItemV1           // Báo cáo quét đi cùng pending.
		reported = make(map[string]time.Time) // Lần báo gần nhất của lệnh chưa xong.
	)
	defer func() {
		if scan != nil {
			scan.cancel()
			<-scan.done
		}
	}()
	r.retryUntilSaved(ctx, "đánh dấu lệnh bị gián đoạn", r.interruptRunning)
	for ctx.Err() == nil {
		if pending != nil && r.save(ctx, *pending, report) {
			pending, report = nil, nil
		}
		if err := r.st.queueOwedSnapshots(ctx, r.reportFor); err != nil && ctx.Err() == nil {
			r.log.WarnContext(ctx, "chưa xếp được kết quả lệnh", "err", err)
		}
		wait := commandTick
		// Còn trạng thái chưa ghi thì không báo lại trạng thái cũ và không nhận
		// việc mới: sổ đang nói khác với việc đã xảy ra.
		if pending == nil {
			scan, wait = r.step(ctx, scan, reported)
		}
		var (
			done    chan scanResult
			stalled <-chan time.Time
		)
		if scan != nil {
			done = scan.done
		}
		if scan != nil && !scan.stalled {
			stalled = r.clock.After(max(0, scanStallAfter-r.clock.Now().Sub(time.Unix(0, scan.progress.Load()))))
		}
		select {
		case <-ctx.Done():
			return
		case <-r.changed:
		case <-r.clock.After(wait):
		case <-r.support.Woke:
			if scan != nil {
				scan.progress.Store(r.clock.Now().UnixNano())
			}
		case <-stalled:
			// Đọc lại mốc: bộ quét có thể vừa tiến khi hẹn giờ còn chạy.
			if r.clock.Now().Sub(time.Unix(0, scan.progress.Load())) >= scanStallAfter {
				scan.stalled = true
				scan.cancel()
			}
		case result := <-done:
			if ctx.Err() != nil {
				scan.done <- result // Trả lại cho phần dọn ở trên; lệnh để lần chạy sau báo.
				return
			}
			finished := r.finish(scan, result)
			if finished.state == uplinkv1.CommandState_COMMAND_STATE_SUCCEEDED {
				report = r.reportFor(finished)
			}
			pending, scan = &finished, nil
		}
	}
}

// step xét các lệnh chưa xong: kết thúc lệnh quá hạn, bắt đầu lệnh kế tiếp khi
// không có lần quét nào, báo lại lệnh đã lâu không báo.
//
// Tham số:
//   - scan:     lần quét đang chạy; nil khi rảnh.
//   - reported: lần báo gần nhất của từng lệnh; step cập nhật.
//
// Trả lần quét đang chạy sau bước này và thời gian tối đa tới lần xét kế tiếp.
func (r *commandRunner) step(ctx context.Context, scan *activeScan, reported map[string]time.Time) (*activeScan, time.Duration) {
	wait := commandTick
	list, err := r.st.unfinishedCommands(ctx)
	if err != nil {
		if ctx.Err() == nil {
			r.log.WarnContext(ctx, "không đọc được sổ lệnh", "err", err)
		}
		return scan, wait
	}
	open := make(map[string]bool, len(list))
	for _, c := range list {
		open[c.id] = true
		if _, known := reported[c.id]; !known {
			reported[c.id] = r.clock.Now()
		}
		if c.state == uplinkv1.CommandState_COMMAND_STATE_RECEIVED {
			left, known := r.untilExpired(c)
			switch {
			case !known:
				continue // Khởi động lại mà chưa có phiên: chưa biết giờ server.
			case left <= 0:
				r.save(ctx, r.ended(c, uplinkv1.CommandState_COMMAND_STATE_INTERRUPTED,
					uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_EXPIRED_BEFORE_START, ""), nil)
				continue
			}
			if scan == nil {
				scan = r.start(ctx, c)
				if scan != nil {
					reported[c.id] = r.clock.Now()
					continue
				}
			}
			wait = min(wait, left)
		}
		if r.clock.Now().Sub(reported[c.id]) >= snapshotRepeat {
			if err := r.st.requeueSnapshot(ctx, c.id); err != nil {
				r.log.WarnContext(ctx, "chưa báo lại được lệnh", "command_id", c.id, "err", err)
				continue
			}
			reported[c.id] = r.clock.Now()
		}
	}
	for id := range reported {
		if !open[id] {
			delete(reported, id) // Lệnh đã xong: không giữ mốc mãi.
		}
	}
	return scan, wait
}

// start ghi RUNNING rồi chạy bộ quét cho lệnh c (quy tắc 3). Chưa ghi được thì
// chưa quét: Agent chết giữa chừng sẽ không biết là đã quét dở.
//
// Trả lần quét vừa chạy; nil khi không bắt đầu được, gồm cả kiểu quét Agent
// không biết (lệnh thành Lỗi, UNSUPPORTED).
func (r *commandRunner) start(ctx context.Context, c commandRecord) *activeScan {
	if c.mode != uplinkv1.ScanMode_SCAN_MODE_QUICK && c.mode != uplinkv1.ScanMode_SCAN_MODE_FULL {
		r.save(ctx, r.ended(c, uplinkv1.CommandState_COMMAND_STATE_FAILED,
			uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_UNSUPPORTED, fmt.Sprintf("không biết kiểu quét %d", c.mode)), nil)
		return nil
	}
	c.state = uplinkv1.CommandState_COMMAND_STATE_RUNNING
	c.startedAtMs = r.clock.Now().UnixMilli()
	if !r.save(ctx, c, nil) {
		return nil
	}
	scanCtx, cancel := context.WithCancel(ctx)
	scan := &activeScan{command: c, cancel: cancel, done: make(chan scanResult, 1)}
	touch := func() { scan.progress.Store(r.clock.Now().UnixNano()) }
	touch()
	go func() {
		outcome, err := r.support.Scan(scanCtx, ScanRequest{CommandID: c.id, Mode: c.mode, Progress: touch})
		scan.done <- scanResult{outcome: outcome, err: err}
	}()
	return scan
}

// finish đổi kết quả của bộ quét thành trạng thái cuối của lệnh.
func (r *commandRunner) finish(scan *activeScan, result scanResult) commandRecord {
	scan.cancel()
	failed := func(detail string) commandRecord {
		return r.ended(scan.command, uplinkv1.CommandState_COMMAND_STATE_FAILED,
			uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_SCAN_ENGINE, detail)
	}
	switch {
	case scan.stalled:
		return failed(fmt.Sprintf("bộ quét không tiến triển trong %s", scanStallAfter))
	case result.err != nil:
		return failed(result.err.Error())
	}
	c := r.ended(scan.command, uplinkv1.CommandState_COMMAND_STATE_SUCCEEDED,
		uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_UNSPECIFIED, "")
	c.scanID, c.numFiles, c.numDetections = result.outcome.ScanID, result.outcome.NumFiles, result.outcome.NumDetections
	return c
}

// ended trả c ở một trạng thái cuối, với giờ Máy hiện tại và lời giải thích đã
// cắt còn commandDetailRunes ký tự.
func (r *commandRunner) ended(c commandRecord, state uplinkv1.CommandState, reason uplinkv1.CommandResultReason, detail string) commandRecord {
	c.state, c.reason, c.detail = state, reason, cutRunes(detail, commandDetailRunes)
	c.finishedAtMs = r.clock.Now().UnixMilli()
	return c
}

// cutRunes trả limit ký tự đầu của text dạng UTF-8. Không cắt giữa một ký tự.
func cutRunes(text string, limit int) []byte {
	if utf8.RuneCountInString(text) <= limit {
		return []byte(text)
	}
	return []byte(string([]rune(text)[:limit]))
}

// save ghi c vào sổ. Trả false khi chưa ghi được; phía gọi giữ c và thử lại.
func (r *commandRunner) save(ctx context.Context, c commandRecord, report *scanv1.ScanItemV1) bool {
	err := r.st.saveCommand(ctx, c, report)
	if err != nil && ctx.Err() == nil {
		r.log.WarnContext(ctx, "chưa ghi được sổ lệnh", "command_id", c.id, "state", c.state.String(), "err", err)
	}
	return err == nil
}

// interruptRunning báo Bị gián đoạn cho lệnh đang chạy lúc tiến trình trước
// dừng (quy tắc 7). Không chạy lại. Trả lỗi khi đọc hay ghi tệp lỗi.
func (r *commandRunner) interruptRunning(ctx context.Context) error {
	list, err := r.st.unfinishedCommands(ctx)
	for _, c := range list {
		if c.state != uplinkv1.CommandState_COMMAND_STATE_RUNNING {
			continue
		}
		err = errors.Join(err, r.st.saveCommand(ctx, r.ended(c, uplinkv1.CommandState_COMMAND_STATE_INTERRUPTED,
			uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_AGENT_STOPPED, ""), nil))
	}
	return err
}

// retryUntilSaved chạy do tới khi thành công hoặc ctx bị huỷ, mỗi commandTick
// một lần. Đĩa đầy là lỗi tạm: người dùng dọn đĩa thì ghi được.
//
// Tham số:
//   - what: tên việc, để ghi log.
//   - do:   việc cần làm; phải chạy lại được.
func (r *commandRunner) retryUntilSaved(ctx context.Context, what string, do func(context.Context) error) {
	for ctx.Err() == nil {
		err := do(ctx)
		if err == nil || ctx.Err() != nil {
			return
		}
		r.log.WarnContext(ctx, "chưa ghi được sổ lệnh, thử lại", "việc", what, "err", err)
		select {
		case <-ctx.Done():
		case <-r.clock.After(commandTick):
		}
	}
}

// reportFor dựng báo cáo quét của một lệnh đã xong, ghi nguồn là lệnh (Q27).
// Trả nil với lệnh không xong, vì chỉ lần quét trọn vẹn mới có báo cáo.
func (r *commandRunner) reportFor(c commandRecord) *scanv1.ScanItemV1 {
	if c.state != uplinkv1.CommandState_COMMAND_STATE_SUCCEEDED {
		return nil
	}
	return &scanv1.ScanItemV1{
		EventTimeUnixMs: c.finishedAtMs, // Giờ quét xong theo Máy.
		Body: &scanv1.ScanItemV1_ScanReport{ScanReport: &scanv1.ScanReport{
			ScanId: c.scanID, NumFiles: c.numFiles, NumDetections: c.numDetections,
			Source: scanv1.ScanSource_SCAN_SOURCE_COMMAND, CommandId: c.id,
		}},
	}
}
