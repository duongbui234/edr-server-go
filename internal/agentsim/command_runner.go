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

// ScanRequest là một lần quét theo lệnh hoặc theo lịch, giao cho bộ quét.
type ScanRequest struct {
	CommandID string            // Lệnh đã gây ra lần quét; rỗng khi quét theo lịch.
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

// commandRunner làm các lệnh trong sổ và chạy lịch quét, mỗi lúc một lần quét.
// Một goroutine (run) giữ mọi quyết định; bộ quét chạy trên goroutine riêng để
// lệnh đang chờ vẫn được kiểm hạn. Sống qua nhiều phiên: mất mạng không dừng
// lần quét.
type commandRunner struct {
	support *CommandSupport // Bộ quét và tín hiệu thức dậy.
	st      *State          // Sổ lệnh và hàng đợi.
	clock   Clock           // Đồng hồ của Máy, tiêm vào.
	log     *slog.Logger    // Nơi ghi lỗi tệp và lệnh bị dừng.
	// changed: vừa có lệnh mới hoặc vừa mở phiên. Sức chứa 1: nhiều tín hiệu
	// dồn lại chỉ cần đọc sổ một lần.
	changed chan struct{}
	time    *machineTime // Giờ server ước lượng: hạn của lệnh và giờ xét lịch.
	// policy: bên nhận policy, cho biết Agent có chạy lịch không; nil thì chỉ
	// làm lệnh.
	policy *policyAgent
}

// newCommandRunner dựng runner từ cấu hình, kèm bên nhận policy khi có
// cfg.Policy. cfg.Commands phải khác nil.
func newCommandRunner(cfg Config, st *State) *commandRunner {
	r := &commandRunner{
		support: cfg.Commands, st: st, clock: cfg.clock(), log: cfg.logger(),
		changed: make(chan struct{}, 1), time: newMachineTime(cfg.clock(), cfg.Policy),
	}
	if cfg.Policy != nil {
		r.policy = newPolicyAgent(cfg, st, r.time, r.notify)
	}
	return r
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
	r.time.opened(hello)
	r.notify()
}

// untilExpired trả thời gian còn lại tới lúc lệnh c bị coi là quá hạn, gồm
// dung sai; số không dương nghĩa là đã quá hạn. ok = false khi chưa biết giờ
// server.
func (r *commandRunner) untilExpired(c commandRecord) (left time.Duration, ok bool) {
	now, known := r.time.serverNow()
	return time.UnixMilli(c.expiresAtMs).Add(commandExpirySkew).Sub(now), known
}

// activeScan là lần quét đang chạy, theo lệnh hoặc theo lịch.
type activeScan struct {
	command  commandRecord      // Lệnh ở RUNNING; để trống khi quét theo lịch.
	schedule *scheduledScan     // Kỳ đang quét; nil khi quét theo lệnh.
	cancel   context.CancelFunc // Dừng bộ quét.
	done     chan scanResult    // Sức chứa 1: bộ quét trả kết quả không phải chờ run.
	progress atomic.Int64       // UnixNano của lần tiến gần nhất, theo đồng hồ Máy.
	stalled  bool               // run đã dừng nó vì đứng yên; chỉ run đọc, ghi.
}

// scheduledScan là một lần quét theo lịch.
type scheduledScan struct {
	day     localDay          // Kỳ được quét.
	attempt int               // Lần bắt đầu thứ mấy của kỳ.
	mode    uplinkv1.ScanMode // Kiểu quét lúc bắt đầu; lịch đổi giữa chừng không đổi lần quét này.
}

// scanResult là cái bộ quét trả về.
type scanResult struct {
	outcome ScanOutcome // Có nghĩa khi err là nil.
	err     error       // Lỗi của bộ quét, hoặc context.Canceled khi bị dừng.
}

// run làm lệnh và chạy lịch tới khi ctx bị huỷ, rồi dừng bộ quét và chờ nó
// thoát. Lệnh đang chạy lúc đó vẫn ở RUNNING trong sổ; lần khởi động sau báo
// Bị gián đoạn. Kỳ quét đang chạy lúc đó vẫn là chưa xong; lần khởi động sau
// quét lại một lần (Đ19).
func (r *commandRunner) run(ctx context.Context) {
	var (
		scan *activeScan
		// unsaved ghi kết quả của lần quét vừa xong xuống đĩa, trả false khi chưa
		// ghi được (đĩa đầy); nil khi không còn gì phải ghi.
		unsaved  func(context.Context) bool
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
		if unsaved != nil && unsaved(ctx) {
			unsaved = nil
		}
		if err := errors.Join(r.st.queueOwedSnapshots(ctx, r.reportFor), r.st.queueOwedScanReports(ctx)); err != nil && ctx.Err() == nil {
			r.log.WarnContext(ctx, "chưa xếp được kết quả quét", "err", err)
		}
		wait := commandTick
		// Còn kết quả chưa ghi thì không báo lại trạng thái cũ và không nhận
		// việc mới: đĩa đang nói khác với việc đã xảy ra.
		if unsaved == nil {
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
				scan.done <- result // Trả lại cho phần dọn ở trên; lần chạy sau xử lý lệnh và kỳ quét dở.
				return
			}
			if scan.schedule != nil {
				unsaved = r.finishSchedule(ctx, scan, result)
			} else {
				finished := r.finish(scan, result)
				report := r.reportFor(finished)
				unsaved = func(ctx context.Context) bool { return r.save(ctx, finished, report) }
			}
			scan = nil
		}
	}
}

// step xét các lệnh chưa xong: kết thúc lệnh quá hạn, bắt đầu lệnh kế tiếp khi
// không có lần quét nào, báo lệnh phải chờ lịch, báo lại lệnh đã lâu không báo.
// Xét lệnh xong mới xét lịch, nên lệnh và lịch cùng chờ thì lệnh chạy trước
// (mục 24 bước 10).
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
			wait = min(wait, left)
			if scan == nil {
				// start đã ghi sổ trạng thái mới, hoặc chưa ghi được và nhịp sau thử lại. Bản c ở đây đã cũ, ghi
				// tiếp nó thì lệnh vừa Lỗi lại quay về Đã nhận.
				if scan = r.start(ctx, c); scan != nil {
					reported[c.id] = r.clock.Now()
				}
				continue
			}
			if reason := waitingReason(scan); c.reason != reason {
				c.reason = reason
				if r.save(ctx, c, nil) {
					reported[c.id] = r.clock.Now()
				}
				continue
			}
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
	if r.policy != nil {
		return r.stepSchedule(ctx, scan, wait)
	}
	return scan, wait
}

// waitingReason trả lý do đi cùng Đã nhận của một lệnh đang chờ lượt: chờ lần
// quét theo lịch thì nói ra, vì người trực không thấy lịch đó ở trang Lệnh. Chờ
// một lệnh khác thì không cần: lệnh kia nằm ngay trong danh sách.
func waitingReason(scan *activeScan) uplinkv1.CommandResultReason {
	if scan != nil && scan.schedule != nil {
		return uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_WAITING_SCAN
	}
	return uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_UNSPECIFIED
}

// start ghi RUNNING rồi chạy bộ quét cho lệnh c (quy tắc 3). Chưa ghi được thì
// chưa quét: Agent chết giữa chừng sẽ không biết là đã quét dở.
//
// Trả lần quét vừa chạy; nil khi không bắt đầu được, gồm cả kiểu quét Agent
// không biết (lệnh thành Lỗi, UNSUPPORTED).
func (r *commandRunner) start(ctx context.Context, c commandRecord) *activeScan {
	if !knownScanMode(c.mode) {
		r.save(ctx, r.ended(c, uplinkv1.CommandState_COMMAND_STATE_FAILED,
			uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_UNSUPPORTED, fmt.Sprintf("không biết kiểu quét %d", c.mode)), nil)
		return nil
	}
	c.state = uplinkv1.CommandState_COMMAND_STATE_RUNNING
	c.reason = uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_UNSPECIFIED // Hết chờ lịch.
	c.startedAtMs = r.clock.Now().UnixMilli()
	if !r.save(ctx, c, nil) {
		return nil
	}
	return r.launch(ctx, &activeScan{command: c}, c.mode)
}

// launch chạy bộ quét trên goroutine riêng cho scan, vốn đã được ghi xuống đĩa
// là đang chạy. Goroutine thoát khi bộ quét trả về; run chờ nó qua scan.done.
//
// Tham số:
//   - ctx:  sống theo runner; huỷ thì bộ quét phải dừng.
//   - scan: lần quét, mới có phần lệnh hoặc kỳ.
//   - mode: kiểu quét.
//
// Trả chính scan với đủ kênh và hàm dừng.
func (r *commandRunner) launch(ctx context.Context, scan *activeScan, mode uplinkv1.ScanMode) *activeScan {
	scanCtx, cancel := context.WithCancel(ctx)
	scan.cancel, scan.done = cancel, make(chan scanResult, 1)
	touch := func() { scan.progress.Store(r.clock.Now().UnixNano()) }
	touch()
	go func() {
		outcome, err := r.support.Scan(scanCtx, ScanRequest{CommandID: scan.command.id, Mode: mode, Progress: touch})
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
