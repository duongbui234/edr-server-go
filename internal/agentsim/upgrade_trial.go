package agentsim

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Tệp này là phần bộ khởi động canh bản mới trong lúc chạy thử (06.21 mục 8.4): nghe tin bản mới báo, đếm giờ, rồi kết luận
// chốt ngăn mới hay quay về ngăn cũ. trialRun là phần tính thuần; trialWatch gắn nó với đồng hồ, sổ chạy thử và chương trình.

// Các mốc thời gian của lần chạy thử (mục 8.4).
const (
	// defaultTrialPeriod: phải ở trong phiên đủ chừng này thì mới chốt ngăn mới.
	defaultTrialPeriod = 10 * time.Minute
	// readyWithin: sau chừng này kể từ lúc khởi động mà chưa đọc xong danh tính và hàng đợi thì bản mới bị coi là treo.
	readyWithin = 2 * time.Minute
	// sessionWithin: nối TCP được suốt chừng này mà không vào được phiên thì quay về.
	sessionWithin = 10 * time.Minute
	// offlineLimit: Máy bật tổng cộng chừng này mà không ở trong phiên, vì bất kỳ lý do gì, thì quay về.
	offlineLimit = 2 * time.Hour
	// targetGrace: tiến trình này phải ở trong phiên ít nhất chừng này rồi mới kết luận là không nhận được đích. Máy tắt lúc
	// đã đủ gần 10 phút, bật lại thì đích chưa kịp tới mà giờ đã đủ. TrialPeriod ngắn hơn cũng không rút mốc này: nếu rút, bản
	// tốt trên máy chậm bị quay về oan.
	targetGrace = time.Minute
	// maxUncleanStarts: số lần khởi động không có dấu dừng sạch thì bản mới bị coi là hỏng.
	maxUncleanStarts = 3
	// maxTrialAttempts: số lần chạy thử không kết luận được thì coi là hỏng (Đ10).
	maxTrialAttempts = 2
)

// trialSign là dấu hiệu làm bản mới không được chốt, cũng là kết luận ghi trong sổ chạy thử. Rỗng là chưa kết luận.
type trialSign string

const (
	signNone       trialSign = ""
	signUnclean    trialSign = "unclean_starts" // Khởi động 3 lần không có dấu dừng sạch.
	signNotReady   trialSign = "not_ready"      // Không đọc xong danh tính và hàng đợi.
	signVersion    trialSign = "wrong_version"  // Phiên bản tự khai khác bản vừa cài.
	signProtocol   trialSign = "protocol"       // Server nói bản mới sai giao thức.
	signNoSession  trialSign = "no_session"     // Nối TCP được mà không vào được phiên.
	signOffline    trialSign = "offline"        // Không ở trong phiên quá lâu.
	signNoTarget   trialSign = "no_target"      // Không còn nhận được phiên bản đích.
	signUnreadable trialSign = "unreadable"     // Không đọc được chính ngăn vừa cài.
)

// brokenSigns là các dấu hiệu chỉ có thể do bản mới hỏng. Dấu hiệu khác thì từ trên Máy không phân biệt được với server hay
// mạng đang hỏng, nên được chạy thử lại một lần.
var brokenSigns = map[trialSign]bool{
	signUnclean: true, signNotReady: true, signVersion: true, signProtocol: true, signUnreadable: true,
}

// trialDetails là lời giải thích gửi server, để trang Máy nói được bản mới hỏng ở đâu.
var trialDetails = map[trialSign]string{
	signUnclean:    "bản mới tự tắt hoặc làm máy sập 3 lần",
	signNotReady:   "bản mới không đọc xong danh tính và hàng đợi trong 2 phút",
	signVersion:    "bản mới khai phiên bản khác với gói đã cài",
	signProtocol:   "server báo bản mới gửi sai giao thức",
	signNoSession:  "bản mới nối được tới server mà không vào được phiên trong 10 phút",
	signOffline:    "bản mới không ở trong phiên suốt 2 giờ máy bật",
	signNoTarget:   "bản mới không nhận được phiên bản đích",
	signUnreadable: "không đọc được chương trình vừa cài",
}

// detail trả lời giải thích của dấu hiệu. Sổ do một bộ khởi động khác ghi có thể mang dấu hiệu bản này chưa biết.
func (s trialSign) detail() string {
	if detail, known := trialDetails[s]; known {
		return detail
	}
	return fmt.Sprintf("bản mới không được chốt (%s)", string(s))
}

// trialRun là những gì bộ khởi động biết về lần chạy thử, trong một tiến trình. Hàm thuần: mọi phương thức nhận giờ từ ngoài.
type trialRun struct {
	period  time.Duration // Phải ở trong phiên bao lâu; defaultTrialPeriod trừ khi agent-sim rút ngắn.
	started time.Time     // Lúc tiến trình này bắt đầu.
	at      time.Time     // Lần cuối tính giờ.

	ready     bool // Bản mới đã báo đọc xong danh tính và hàng đợi.
	inSession bool // Đang ở trong phiên.
	greeted   bool // Tiến trình này đã nhận HelloResult.
	accepts   bool // Server của phiên gần nhất nhận báo cáo nâng cấp, tức là có gửi đích.
	applied   bool // Đã ghi được và báo đã áp một AgentVersionV1 nhận trong tiến trình này.
	refused   bool // Server nói bản mới sai giao thức.
	dialed    bool // Lần mở phiên đang chạy đã nối được TCP.

	inside    time.Duration // Tổng thời gian trong phiên, cộng cả các lần chạy trước đã dừng sạch.
	insideNow time.Duration // Riêng tiến trình này.
	outside   time.Duration // Thời gian Máy bật mà không ở trong phiên, từ lần rời phiên gần nhất.
	reached   time.Time     // Từ lúc này mọi lần nối TCP đều được mà chưa vào được phiên; giá trị không là chưa có.
}

// newTrialRun bắt đầu một tiến trình của lần chạy thử, tiếp số phút trong sổ. now là lúc tiến trình bắt đầu.
func newTrialRun(log trialLog, period time.Duration, now time.Time) trialRun {
	return trialRun{
		period: period, started: now, at: now,
		inside: time.Duration(log.MinutesInSession) * time.Minute, outside: time.Duration(log.MinutesOutOfSession) * time.Minute,
	}
}

// advance tính giờ tới now. now mang giờ đơn điệu nên Máy ngủ không bị tính là đang bật.
func (r *trialRun) advance(now time.Time) {
	passed := max(0, now.Sub(r.at))
	r.at = now
	if r.inSession {
		r.inside += passed
		r.insideNow += passed
		return
	}
	r.outside += passed
}

// enter ghi nhận HelloResult. accepts là HelloResult.accepts_upgrade_report.
func (r *trialRun) enter(accepts bool) {
	r.inSession, r.greeted, r.accepts, r.outside, r.reached = true, true, accepts, 0, time.Time{}
}

// lose ghi nhận phiên vừa đóng, hoặc lần mở phiên vừa hỏng, vì err. Hai bộ đếm "không ở trong phiên" đã về 0 lúc vào phiên, nên
// rời phiên là đếm lại từ đầu.
func (r *trialRun) lose(err error) {
	closed, _ := errors.AsType[*SessionClosedError](err)
	switch {
	case closed != nil && closed.Reason == uplinkv1.CloseReason_CLOSE_REASON_PROTOCOL_ERROR:
		r.refused = true
	case r.inSession:
		r.inSession = false
	case !r.dialed, closed != nil && (closed.Reason == uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE ||
		closed.Reason == uplinkv1.CloseReason_CLOSE_REASON_SERVER_SHUTDOWN):
		r.reached = time.Time{} // Lỗi ở mạng, hoặc server tự nhận là nó đang bận: không phải bản mới.
	}
}

// reach ghi nhận vừa nối được TCP tới server (hoặc tới proxy và được proxy cho qua).
func (r *trialRun) reach() {
	r.dialed = true
	if r.reached.IsZero() && !r.inSession {
		r.reached = r.at
	}
}

// sign trả dấu hiệu đang đúng, xét dấu hiệu chắc chắn hỏng trước; signNone khi chưa có gì để kết luận.
func (r *trialRun) sign() trialSign {
	switch {
	case r.refused:
		return signProtocol
	case !r.ready && r.at.Sub(r.started) >= readyWithin:
		return signNotReady
	case !r.inSession && !r.reached.IsZero() && r.at.Sub(r.reached) >= sessionWithin:
		return signNoSession
	case !r.inSession && r.outside >= offlineLimit:
		return signOffline
	case r.accepts && !r.applied && r.inside >= r.period && r.insideNow >= targetGrace:
		return signNoTarget
	}
	return signNone
}

// settled cho biết đã đủ năm điều để chốt ngăn mới. Điều 1 (đúng phiên bản) bộ khởi động đã kiểm lúc chọn ngăn.
func (r *trialRun) settled() bool {
	return r.ready && r.greeted && (r.applied || !r.accepts) && r.inside >= r.period && r.sign() == signNone
}

// wait trả bao lâu nữa thì sign hoặc settled có thể đổi chỉ vì giờ trôi. Không quá một phút, để số phút trong sổ không cũ.
func (r *trialRun) wait() time.Duration {
	next := time.Minute
	sooner := func(left time.Duration) {
		if left > 0 {
			next = min(next, left)
		}
	}
	if !r.ready {
		sooner(readyWithin - r.at.Sub(r.started))
	}
	if r.inSession {
		sooner(r.period - r.inside)
		sooner(targetGrace - r.insideNow)
		return next
	}
	sooner(offlineLimit - r.outside)
	if !r.reached.IsZero() {
		sooner(sessionWithin - r.at.Sub(r.reached))
	}
	return next
}

// trialWatch canh một lần chạy thử. Chương trình báo tin qua các phương thức dưới đây, từ goroutine nào cũng được; run kết
// luận. Con trỏ nil là chương trình không chạy thử: khi đó mọi tin đều bị bỏ qua.
type trialWatch struct {
	program *Program
	clock   Clock
	log     *slog.Logger
	changed chan struct{} // Đánh thức run. Sức chứa 1: nhiều tin dồn lại chỉ cần xét một lần.

	mu    sync.Mutex
	state trialRun
	// onSettled: những bên cần biết ngăn vừa được chốt, gọi theo thứ tự đăng ký: bên giữ bộ nhận diện rồi bên nâng cấp.
	onSettled []func()
}

// trialPeriod trả thời gian chạy thử của cấu hình này: TrialPeriod, hoặc defaultTrialPeriod khi để 0.
func (c Config) trialPeriod() time.Duration {
	if c.TrialPeriod <= 0 {
		return defaultTrialPeriod
	}
	return c.TrialPeriod
}

// newTrialWatch bắt đầu canh chương trình đang chạy thử.
//
// Tham số:
//   - program: chương trình của ngăn chưa chốt, do bộ khởi động vừa chọn.
//   - cfg:     TrialPeriod, đồng hồ và log.
func newTrialWatch(program *Program, cfg Config) *trialWatch {
	return &trialWatch{
		program: program, clock: cfg.clock(), log: cfg.logger(), changed: make(chan struct{}, 1),
		state: newTrialRun(program.trial, cfg.trialPeriod(), cfg.clock().Now()),
	}
}

// tell tính giờ tới lúc này, áp một tin lên trạng thái rồi đánh thức run.
func (w *trialWatch) tell(change func(*trialRun)) {
	if w == nil {
		return
	}
	w.mu.Lock()
	w.state.advance(w.clock.Now())
	change(&w.state)
	w.mu.Unlock()
	select {
	case w.changed <- struct{}{}:
	default: // Đã có tín hiệu chưa đọc.
	}
}

// ready báo đã đọc xong danh tính và hàng đợi.
func (w *trialWatch) ready() { w.tell(func(r *trialRun) { r.ready = true }) }

// dialing báo sắp mở một phiên, để lose biết lần này có nối được TCP không.
func (w *trialWatch) dialing() { w.tell(func(r *trialRun) { r.dialed = false }) }

// reached báo vừa nối được TCP.
func (w *trialWatch) reached() { w.tell((*trialRun).reach) }

// entered báo vừa nhận HelloResult; accepts là HelloResult.accepts_upgrade_report.
func (w *trialWatch) entered(accepts bool) { w.tell(func(r *trialRun) { r.enter(accepts) }) }

// lost báo phiên vừa đóng hoặc lần mở phiên vừa hỏng, vì err.
func (w *trialWatch) lost(err error) { w.tell(func(r *trialRun) { r.lose(err) }) }

// applied báo đã ghi được và đã trả lời server về một AgentVersionV1 nhận trong lúc chạy thử.
func (w *trialWatch) applied() { w.tell(func(r *trialRun) { r.applied = true }) }

// active cho biết ngăn đang chạy còn chưa được chốt.
func (w *trialWatch) active() bool { return w != nil && w.program.OnTrial() }

// refused báo server từ chối một lô bằng mã mà gửi lại y hệt không bao giờ qua được.
//
// Trả true khi đang chạy thử: lỗi được tính cho bản mới, và phía gọi không được ghi "luồng đã dừng" vào tệp dùng chung, nếu
// không thì bản cũ quay về cũng không gửi được luồng đó nữa.
func (w *trialWatch) refused() bool {
	if !w.active() {
		return false
	}
	w.tell(func(r *trialRun) { r.refused = true })
	return true
}

// notify thêm một hàm được gọi ngay sau khi ngăn được chốt, từ goroutine của run và không giữ khoá nào của bên canh. Gọi trước
// lần chốt, tức trước khi mở phiên đầu tiên.
func (w *trialWatch) notify(settled func()) {
	if w == nil {
		return
	}
	w.mu.Lock()
	w.onSettled = append(w.onSettled, settled)
	w.mu.Unlock()
}

// run canh tới khi kết luận được hoặc ctx bị huỷ. Đủ điều kiện thì tự chốt ngăn mới.
//
// Trả dấu hiệu buộc phải quay về; signNone khi đã chốt, hoặc khi chương trình dừng mà chưa kết luận được. Quay về là việc của
// phía gọi, sau khi chương trình đã dừng hẳn.
func (w *trialWatch) run(ctx context.Context) trialSign {
	for {
		sign, settled, wait := w.check(ctx)
		if sign != signNone || settled {
			return sign
		}
		if ctx.Err() != nil {
			return signNone // Xét sau check: tin cuối cùng trước lúc dừng, như PROTOCOL_ERROR, vẫn được tính.
		}
		select {
		case <-ctx.Done():
		case <-w.changed:
		case <-w.clock.After(wait):
		}
	}
}

// check xét một lần: ghi số phút vào sổ khi đổi, chốt ngăn khi đủ điều kiện. Trả như run, kèm đã chốt chưa và chờ bao lâu rồi
// xét lại.
func (w *trialWatch) check(ctx context.Context) (sign trialSign, settled bool, wait time.Duration) {
	w.mu.Lock()
	w.state.advance(w.clock.Now())
	state := w.state
	w.mu.Unlock()
	if err := w.program.recordMinutes(state.inside, state.outside); err != nil {
		w.log.WarnContext(ctx, "chưa ghi được số phút vào sổ chạy thử", "err", err)
	}
	if sign := state.sign(); sign != signNone {
		w.log.WarnContext(ctx, "bản mới không được chốt, quay về bản cũ", "version", w.program.Version.String(), "sign", string(sign))
		return sign, false, 0
	}
	if !state.settled() {
		return signNone, false, state.wait()
	}
	if err := w.program.commit(); err != nil {
		w.log.WarnContext(ctx, "chưa chốt được ngăn mới, sẽ thử lại", "err", err)
		return signNone, false, time.Minute
	}
	w.log.InfoContext(ctx, "đã chốt bản mới", "version", w.program.Version.String(), "slot", w.program.Slot())
	w.mu.Lock()
	onSettled := w.onSettled
	w.mu.Unlock()
	for _, settled := range onSettled {
		settled()
	}
	return signNone, true, 0
}
