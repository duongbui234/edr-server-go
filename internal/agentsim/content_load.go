package agentsim

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// Tệp này tải, xin phép và nạp gói mà contentAgent.want chỉ ra (06.20 mục 24.3, 24.4).

// spoiledRetryAfter: gói hết chỗ hay kiểm không qua thì tải lại sau ít nhất chừng này: đĩa có thể đã dọn, gói có thể đã được nhập
// lại. Khởi động lại thì thử ngay.
const spoiledRetryAfter = time.Hour

// contentMove là việc kế tiếp của work, chọn dưới mu rồi làm khi không giữ mu.
type contentMove struct {
	do   contentMoveKind
	wait time.Duration // Với contentIdle: xét lại sau tối đa chừng này.
	job  int           // contentAgent.job lúc chọn việc.
	want contentWant   // Gói của việc này.
	link *contentLink  // Phiên để hỏi, với contentRequest.
}

// contentMoveKind là loại của một contentMove.
type contentMoveKind int

const (
	contentIdle    contentMoveKind = iota // Chưa có gì để làm.
	contentInspect                        // Xem gói có sẵn trên đĩa không.
	contentFetch                          // Tải gói.
	contentRequest                        // Xin phép rồi nạp.
)

// work tải, xin phép và nạp tới khi ctx bị huỷ.
//
// Trả nil khi ctx bị huỷ; ErrContentCrashed khi gói lab làm Agent chết; lỗi của ContentSupport.Step.
func (c *contentAgent) work(ctx context.Context) error {
	for ctx.Err() == nil {
		switch move := c.plan(ctx); move.do {
		case contentIdle:
			select {
			case <-ctx.Done():
			case <-c.changed:
			case <-c.clock.After(move.wait):
			}
		case contentInspect:
			c.inspect(move)
		case contentFetch:
			c.download(ctx, move)
		case contentRequest:
			if err := c.load(ctx, move); err != nil {
				return err
			}
		}
	}
	return nil
}

// plan dọn gói thừa rồi chọn việc kế tiếp. Chạy trên goroutine của work: lúc này không có lượt tải nào đang ghi vào thư mục bị dọn.
func (c *contentAgent) plan(ctx context.Context) contentMove {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tidy(ctx)
	idle := func(wait time.Duration) contentMove { return contentMove{wait: min(wait, contentTick)} }
	if c.want == nil || c.link == nil || c.trial || c.stopping || c.ledger.Loading != nil {
		return idle(contentTick) // Không có gì phải nạp, hoặc không có ai để hỏi. Ai làm khác đi thì đánh thức.
	}
	move := contentMove{job: c.job, want: *c.want, link: c.link}
	now := c.clock.Now()
	switch {
	case !c.checked:
		move.do = contentInspect
	case !c.complete:
		if c.spoiled == c.want.contentRef && now.Before(c.retryAt) {
			return idle(c.retryAt.Sub(now))
		}
		if wait := c.untilStart(); wait > 0 {
			return idle(wait)
		}
		c.begun = true
		move.do = contentFetch
	case c.ledger.owesReport() || c.yielding: // Chưa báo thì chưa nạp; sắp khởi động lại để nâng cấp thì cũng chưa.
		return idle(contentTick)
	case now.Before(c.askAt):
		return idle(c.askAt.Sub(now))
	default:
		move.do = contentRequest
	}
	return move
}

// untilStart trả còn bao lâu tới giờ bắt đầu tải, 0 khi đã tới. Giờ hẹn đã qua lâu vì Máy tắt hay ngủ thì chọn lại, để cả văn
// phòng bật máy lúc 8 giờ không cùng tải một lúc (06.21 mục 8.2). Gọi khi đang giữ mu và có want.
func (c *contentAgent) untilStart() time.Duration {
	if c.begun {
		return 0
	}
	wall := c.wall()
	c.start, _ = c.start.review(wall, time.Time{}, c.ledger.target().Jitter, c.random)
	return max(0, time.UnixMilli(c.start.StartAt).Sub(wall))
}

// tidy xoá mọi gói trên đĩa trừ R, P, gói đang nạp và gói đang dựng. Gói vừa tải hỏng cũng bị xoá, để nó không chiếm chỗ của hàng
// đợi gửi trong lúc chờ thử lại. Gọi khi đang giữ mu.
func (c *contentAgent) tidy(ctx context.Context) {
	if !c.purge {
		return
	}
	var refs []contentRef
	for _, set := range []*contentSet{c.ledger.Running, c.ledger.Previous} {
		if set != nil {
			refs = append(refs, set.contentRef)
		}
	}
	if c.ledger.Loading != nil {
		refs = append(refs, c.ledger.Loading.contentRef)
	}
	if c.want != nil && c.want.contentRef != c.spoiled {
		refs = append(refs, c.want.contentRef)
	}
	if err := c.disk.keep(refs...); err != nil {
		c.log.WarnContext(ctx, "chưa dọn được bộ nhận diện cũ", "err", err)
		return // Phút sau dọn lại.
	}
	c.purge = false
}

// inspect băm lại gói phải nạp nếu nó còn trên đĩa: đúng thì không phải tải (mục 24.3 bước 2).
func (c *contentAgent) inspect(move contentMove) {
	complete := c.disk.ready(move.want.contentRef, c.support.Keys)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.job == move.job {
		c.checked, c.complete = true, complete
	}
}

// download tải gói tới khi xong, hỏng hẳn, hoặc việc bị bỏ. Phiên đóng cũng là bỏ: phiên sau tải tiếp từ phần đã có.
func (c *contentAgent) download(ctx context.Context, move contentMove) {
	work, stop := context.WithCancel(ctx)
	defer stop()
	c.mu.Lock()
	if c.job != move.job || c.link != move.link {
		c.mu.Unlock()
		return
	}
	c.stopWork, c.spoiled = stop, contentRef{}
	c.mu.Unlock()

	err := c.fetchAll(work, move.want.contentRef)

	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopWork = nil
	if work.Err() != nil || c.stopping || c.want == nil || c.want.contentRef != move.want.contentRef {
		return // Phần đã tải còn trên đĩa.
	}
	if err == nil {
		c.complete = true
		return
	}
	reason := contentStorage
	if errors.Is(err, ErrPackageInvalid) {
		reason = contentInvalid
	}
	c.spoiled, c.retryAt, c.purge = move.want.contentRef, c.clock.Now().Add(spoiledRetryAfter), true
	mark := c.want.Mark
	c.force(ctx, "ghi lần tải hỏng", func(l contentLedger) (contentLedger, bool) {
		return l.failed(move.want.contentRef, mark, reason, err.Error()), false
	})
}

// fetchAll chạy các lượt tải gói ref tới khi đủ. Mạng và Gateway hỏng thì thử lại mãi: các lỗi đó không bao giờ thành một lần lỗi
// của gói.
//
// Trả nil khi gói đã trọn trên đĩa; ErrPackageInvalid; lỗi của ctx; lỗi khác là vì đĩa của Máy.
func (c *contentAgent) fetchAll(ctx context.Context, ref contentRef) error {
	request, err := c.request(ctx, ref)
	if err != nil {
		return err
	}
	for wait := downloadRetryBase; ; {
		got, err := c.fetch(ctx, request)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		c.event(ContentEvent{Action: ContentDownload, Version: ref.Version, Files: got.Files, Downloaded: got.Downloaded, Resumed: got.Resumed, Err: err})
		if err == nil || errors.Is(err, ErrPackageInvalid) || storageError(err) {
			return err
		}
		if got.Downloaded > 0 {
			wait = downloadRetryBase // Gateway vẫn sống: chờ lại từ bước đầu.
		}
		pause := jittered(wait, c.random())
		if unavailable, ok := errors.AsType[*PackageUnavailableError](err); ok && unavailable.RetryAfter > 0 {
			pause = unavailable.RetryAfter // Server đang xếp lượt: chờ đúng số nó bảo, không nhân đôi.
		} else {
			wait = min(2*wait, downloadRetryCap)
		}
		c.log.WarnContext(ctx, "chưa tải được bộ nhận diện, sẽ tải tiếp", "version", ref.Version, "wait", pause, "err", err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-c.clock.After(pause):
		}
	}
}

// fetch chạy một lượt tải, bằng FetchPackage hoặc hàm thay của bài thử.
func (c *contentAgent) fetch(ctx context.Context, request PackageRequest) (FetchedPackage, error) {
	if c.support.fetch != nil {
		return c.support.fetch(ctx, c.cfg, c.id, request)
	}
	return FetchPackage(ctx, c.cfg, c.id, request)
}

// request dựng yêu cầu tải gói ref. Trước khi tải tệp nào thì đo chỗ trống, rồi chép các tệp không đổi từ R và P. Trả lỗi khi ref
// sai khuôn, điều parseContentTarget đã loại.
func (c *contentAgent) request(ctx context.Context, ref contentRef) (PackageRequest, error) {
	version, err := packagecontract.ParseVersion(ref.Version)
	if err != nil {
		return PackageRequest{}, err
	}
	id, err := hex.DecodeString(ref.ID)
	if err != nil {
		return PackageRequest{}, fmt.Errorf("mã nội dung của gói: %w", err)
	}
	return PackageRequest{
		Kind: packagecontract.KindContent, Version: version,
		ContentID: id, // Server giao đúng nội dung này; gói khác cùng số bị từ chối.
		Keys:      c.support.Keys,
		Dir:       c.disk.setDir(ref),
		Admit: func(missing int64, manifest packagecontract.Manifest) error {
			if err := c.admit(ctx, missing); err != nil {
				return err
			}
			c.mu.Lock()
			held := []contentRef{c.ledger.runningRef()}
			if c.ledger.Previous != nil {
				held = append(held, c.ledger.Previous.contentRef)
			}
			c.mu.Unlock()
			return c.disk.copyUnchanged(ctx, ref, manifest, held...)
		},
	}, nil
}

// admit kiểm chỗ trống cho missing byte còn thiếu, chép hay tải đều chiếm chỗ như nhau, cộng phần hàng đợi gửi còn có thể lớn thêm.
// Trả errNoSpace khi thiếu chỗ; lỗi khi không đo được chỗ trống hay hàng đợi.
func (c *contentAgent) admit(ctx context.Context, missing int64) error {
	usage, err := c.st.QueueUsage(ctx)
	if err != nil {
		return err
	}
	freeBytes := c.support.FreeBytes
	if freeBytes == nil {
		freeBytes = diskFreeBytes
	}
	free, err := freeBytes(c.disk.dir)
	if err != nil {
		return err
	}
	if need := missing + max(0, usage.LimitBytes-usage.PayloadBytes); free < need {
		return fmt.Errorf("%w: cần %d byte, còn %d byte", errNoSpace, need, free)
	}
	return nil
}

// load xin phép, rồi bảo công cụ quét nạp gói và ghi kết quả (mục 24.4).
//
// Trả nil khi đã có kết quả hoặc chưa được phép; ErrContentCrashed khi gói lab làm Agent chết; lỗi của ContentSupport.Step.
func (c *contentAgent) load(ctx context.Context, move contentMove) error {
	answer := c.ask(ctx, move)
	granted := c.wall()
	c.mu.Lock()
	if c.job != move.job {
		c.mu.Unlock()
		return nil // Quyết định đã đổi trong lúc chờ: câu trả lời là của quyết định cũ.
	}
	if answer != answerProceed {
		c.refused()
		c.mu.Unlock()
		return nil
	}
	// Dấu lớn nhất trong nội dung lúc được phép, không phải lớn nhất từng thấy: sau khi khôi phục database, Máy nhớ một lệnh rút mà
	// nội dung lúc này không có, và nạp với dấu của lệnh đó thì lệnh hết tác dụng với Máy này.
	largest := c.ledger.target().largestMark()
	c.mu.Unlock()
	if err := c.step(ContentPermitted); err != nil {
		return err
	}
	if !c.beginLoad(ctx, move, granted, largest) {
		return nil
	}
	if err := c.step(ContentLoading); err != nil {
		return err
	}
	play, err := c.engineLoad(ctx, move.want.contentRef)
	if ctx.Err() != nil {
		return nil // Dừng sạch: dấu dừng đã bỏ "lần nạp đang làm".
	}
	if errors.Is(err, ErrContentCrashed) {
		return err
	}
	c.finishLoad(ctx, move.want.contentRef, play, err)
	return nil
}

// beginLoad ghi "lần nạp đang làm" nếu giấy phép còn dùng được. Trả false khi không: phải hỏi lại, hoặc đợi việc khác xong.
//
// Tham số:
//   - granted: lúc nhận giấy phép, theo đồng hồ tính cả lúc Máy ngủ.
//   - largest: dấu lớn nhất trong nội dung lúc đó.
func (c *contentAgent) beginLoad(ctx context.Context, move contentMove, granted time.Time, largest int64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.job != move.job || c.yielding || c.trial || c.stopping {
		return false
	}
	if age := c.wall().Sub(granted); age < 0 || age > loadPermit {
		// Giờ lùi thì không biết đã qua bao lâu: coi như hết hạn.
		c.log.WarnContext(ctx, "giấy phép nạp đã hết hạn, hỏi lại server", "version", move.want.Version, "age", age)
		return false
	}
	if err := c.change(ctx, func(l contentLedger) (contentLedger, bool) {
		return l.permitted(move.want.contentRef, move.want.Mark, largest), false
	}); err != nil {
		c.log.WarnContext(ctx, "chưa ghi được sổ nên chưa nạp", "version", move.want.Version, "err", err)
		c.refused()
		return false
	}
	return true
}

// finishLoad ghi kết quả một lần nạp rồi xét lại: nội dung có thể đã đổi trong lúc công cụ quét đang nạp, và không có tin nào tới
// nữa để nhắc. Đĩa không ghi được thì thử lại mỗi phút: khởi động lại lúc này mà sổ chưa nói tới gói đang chạy thì mất dấu nó.
//
// loadErr là lỗi của engineLoad; nil là đã nạp.
func (c *contentAgent) finishLoad(ctx context.Context, ref contentRef, play contentPlay, loadErr error) {
	for !c.recordLoad(ctx, ref, play, loadErr) {
		select {
		case <-ctx.Done():
			return
		case <-c.clock.After(contentTick):
		}
	}
	if c.settled != nil {
		c.settled()
	}
	if loadErr == nil {
		c.playQuarantines(ctx, ref, play.quarantines)
	}
}

// recordLoad ghi một kết quả nạp xuống đĩa. Trả false khi chưa ghi được; true khi xong, hoặc khi Agent đã được bảo dừng.
func (c *contentAgent) recordLoad(ctx context.Context, ref contentRef, play contentPlay, loadErr error) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopping {
		return true // Dấu dừng đã bỏ lần nạp này; lần bật sau chạy R cũ và xét lại.
	}
	if loadErr != nil {
		c.log.WarnContext(ctx, "công cụ quét không nhận bộ nhận diện", "version", ref.Version, "err", loadErr)
		c.force(ctx, "ghi lần nạp hỏng", func(l contentLedger) (contentLedger, bool) { return l.loadFailed(loadErr.Error()), false })
		return true
	}
	next := c.ledger.loaded()
	if err := c.disk.save(next); err != nil {
		c.log.WarnContext(ctx, "đã nạp mà chưa ghi được sổ, sẽ ghi lại", "version", ref.Version, "err", err)
		return false
	}
	c.nowRunning(ref, play, true)
	c.adopt(ctx, next, contentDecision{Do: contentWait}) // Status nói về bản vừa nạp trước, rồi mới xét lại.
	c.force(ctx, "xét lại sau khi nạp", func(l contentLedger) (contentLedger, bool) { return l, false })
	return true
}

// playQuarantines đóng vai gói lab quarantine:N: đặt count tệp xấu lên đĩa giả rồi cách ly chúng, như một mẫu nhận nhầm. Máy không
// có đĩa giả thì chỉ tăng số tự đếm.
func (c *contentAgent) playQuarantines(ctx context.Context, ref contentRef, count int) {
	if count == 0 {
		return
	}
	c.mu.Lock()
	guard := c.guard
	c.mu.Unlock()
	if guard == nil {
		c.quarantined(ctx, uint32(count)) // #nosec G115 -- parseContentPlay giữ count trong 1 đến maxPlayedQuarantines
		return
	}
	for i := range count {
		if err := guard.quarantineSample(ctx, fmt.Sprintf(`C:\EDRLab\%s\mau-%d.bin`, ref.Version, i+1), "LabContentDetection"); err != nil {
			c.log.WarnContext(ctx, "chưa cách ly được tệp mẫu", "err", err)
			return
		}
	}
}

// refused hẹn giờ hỏi lại sau một lần không được phép. Gọi khi đang giữ mu.
func (c *contentAgent) refused() {
	c.askAt = c.clock.Now().Add(askAgainAfter[min(c.refusals, len(askAgainAfter)-1)])
	c.refusals++
}

// contentLink là đường xin nạp của một phiên.
type contentLink struct {
	frames func(*uplinkv1.AgentFrame) error // Session.send.
	// answers: trả lời của server, do goroutine đọc frame đặt vào. Chỗ chứa đủ cho vài trả lời tới muộn của các câu hỏi trước.
	answers chan *uplinkv1.ContentLoadAnswer
	done    chan struct{} // Đóng khi phiên đang đóng, để ask thôi chờ.
	seq     uint32        // Số của câu hỏi gần nhất; chỉ work dùng.

	mu    sync.Mutex // Giữ trong lúc gửi, để close không chạy giữa chừng: grpc-go cấm Send song song với CloseSend.
	ended bool
}

// newContentLink dựng đường xin nạp của một phiên sắp mở. send là hàm gửi frame của phiên đó.
func newContentLink(send func(*uplinkv1.AgentFrame) error) *contentLink {
	return &contentLink{frames: send, answers: make(chan *uplinkv1.ContentLoadAnswer, 4), done: make(chan struct{})}
}

// answer nhận một ContentLoadAnswer. Chạy trên goroutine đọc frame nên không chờ; đầy thì bỏ, và câu hỏi hết hạn như khi mạng mất
// tin.
func (l *contentLink) answer(answer *uplinkv1.ContentLoadAnswer) {
	select {
	case l.answers <- answer:
	default:
	}
}

// close chờ lần gửi đang dở rồi cấm gửi tiếp. Gọi một lần, trước CloseSend của phiên.
func (l *contentLink) close() {
	close(l.done)
	l.mu.Lock()
	l.ended = true
	l.mu.Unlock()
}

// request gửi một ContentLoadRequest với số kế tiếp. Trả số đó; lỗi khi phiên đã đóng.
func (l *contentLink) request(request *uplinkv1.ContentLoadRequest) (uint32, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ended {
		return 0, errStreamEndedWithoutClose
	}
	l.seq++
	request.Seq = l.seq
	return l.seq, l.frames(&uplinkv1.AgentFrame{Body: &uplinkv1.AgentFrame_ContentLoadRequest{ContentLoadRequest: request}})
}

// ask xin nạp gói của move và chờ trả lời của đúng câu đó.
//
// Trả answerProceed hoặc answerRefused; answerNone khi hết hạn, phiên đóng hoặc ctx bị huỷ.
func (c *contentAgent) ask(ctx context.Context, move contentMove) string {
	c.mu.Lock()
	request := &uplinkv1.ContentLoadRequest{
		Version: move.want.Version, Mark: move.want.Mark, RunId: c.ledger.RunID, NoUsable: c.ledger.noUsable(),
	}
	c.mu.Unlock()
	answer := answerNone
	seq, err := move.link.request(request)
	timeout := c.clock.After(upgradeReplyTimeout)
	for waiting := err == nil; waiting; {
		select {
		case got := <-move.link.answers:
			if got.GetSeq() != seq {
				continue // Trả lời muộn của câu hỏi trước, đã coi là không được phép.
			}
			answer, waiting = answerRefused, false
			if got.GetProceed() {
				answer = answerProceed
			}
		case <-timeout:
			waiting = false
		case <-move.link.done:
			waiting = false
		case <-ctx.Done():
			waiting = false
		}
	}
	c.event(ContentEvent{Action: ContentAsk, Version: move.want.Version, Answer: answer, NoUsable: request.GetNoUsable()})
	return answer
}
