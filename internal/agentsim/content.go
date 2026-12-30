package agentsim

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// Tệp này làm việc với bộ nhận diện trong lúc Agent chạy (06.20 mục 24): nhận nội dung, xét lại mỗi phút, tải, xin phép, nạp, và
// tự về bản cũ. Quyết định thuần nằm ở content_decide.go, sổ ở content_ledger.go, khuôn đĩa ở content_disk.go, vai của gói lab ở
// content_engine.go, còn việc tải, xin phép và nạp ở content_load.go.

const (
	// contentTick: nhịp xét lại, cùng nhịp với Status.
	contentTick = time.Minute
	// loadPermit: giấy phép nạp sống bao lâu, tính cả lúc Máy ngủ. Máy mở ra sáng hôm sau thì bản đó có thể đã bị tạm dừng.
	loadPermit = 10 * time.Minute
	// loadLimit: công cụ quét được nạp trong bao lâu, không tính lúc Máy ngủ.
	loadLimit = 10 * time.Minute
)

// ContentSupport bật việc nhận và nạp bộ nhận diện của máy giả lập (Config.Content).
type ContentSupport struct {
	// Keys: khoá công khai có sẵn trong Agent. Thiếu khoá thì mọi gói đều thành PACKAGE_INVALID.
	Keys packagecontract.TrustedKeys
	// FreeBytes trả số byte còn ghi được ở thư mục dir. nil thì hỏi hệ tệp thật.
	FreeBytes func(dir string) (int64, error)
	// Wall là đồng hồ tính cả lúc Máy ngủ, để đo tuổi giấy phép và giờ bắt đầu tải. nil thì dùng giờ tường của Config.Clock.
	// Config.Clock đo các khoảng còn lại; giờ đơn điệu của nó đứng yên lúc Máy ngủ.
	Wall func() time.Time
	// LoadTime: công cụ quét nạp một gói trong bao lâu.
	LoadTime time.Duration
	// EngineFaults: mỗi giá trị là một lần công cụ quét gặp chuyện trong lúc đang chạy một bộ nhận diện. nil khi nó không bao giờ
	// gặp; không đóng kênh. Hỏng giữa lúc nạp thì gói lab engine và hang đóng vai.
	EngineFaults <-chan ContentEngineFault
	// Step được gọi ở từng mốc của lần nạp. Lỗi của nó dừng Agent ngay tại đó.
	Step func(ContentStep) error
	// OnContent nhận từng lượt tải, lần xin phép, lần lỗi và lần đổi bản đang chạy, để in ra ngoài. Gọi khi đang giữ khoá của
	// phần này nên phải về nhanh.
	OnContent func(ContentEvent)

	// fetch thay FetchPackage trong bài thử; nil thì tải thật.
	fetch func(context.Context, Config, Identity, PackageRequest) (FetchedPackage, error)
	// adjustDisk sửa bên ghi đĩa trong bài thử, để đóng vai đĩa đầy hay mất điện; nil thì ghi thật.
	adjustDisk func(*contentDisk)
}

// ContentStep là một mốc trong lúc nạp một bộ nhận diện.
type ContentStep string

const (
	ContentPermitted ContentStep = "permitted" // Vừa được phép, chưa ghi gì: Máy ngủ ở đây thì phải hỏi lại.
	ContentLoading   ContentStep = "loading"   // Đã ghi "lần nạp đang làm", sắp bảo công cụ quét nạp.
)

// ContentEngineFault là chuyện công cụ quét gặp lúc đang chạy một bộ nhận diện, trong khi Agent còn sống.
type ContentEngineFault string

const (
	ContentEngineDied    ContentEngineFault = "died"    // Công cụ quét tự chết, như khi quét một loại tệp lạ. Đếm như một lần chết.
	ContentEngineRejects ContentEngineFault = "rejects" // Công cụ quét báo bộ nhận diện hỏng: bỏ bản đó ngay.
)

// ContentAction là loại của một ContentEvent.
type ContentAction string

const (
	ContentDownload ContentAction = "download" // Một lượt tải: Files, Downloaded, Resumed, Err.
	ContentAsk      ContentAction = "ask"      // Một lần xin nạp: Answer, NoUsable.
	ContentFailed   ContentAction = "failed"   // Một bản không dùng được: Failure, Detail.
	ContentRunning  ContentAction = "running"  // Bản đang chạy vừa đổi; Version rỗng là không còn bản nào.
	ContentCrashed  ContentAction = "crashed"  // Một lần chết vừa được ghi vào sổ; Version là bản đang chạy.
)

// ContentEvent là một việc vừa xảy ra với bộ nhận diện của Máy.
type ContentEvent struct {
	Action   ContentAction
	Version  string
	Answer   string // proceed, refused hoặc none (không có trả lời trong hạn).
	NoUsable bool   // Máy nói nó không có bản nào dùng được.
	Failure  uplinkv1.ContentFailure
	Detail   string
	// Files: số tệp phải tải qua mạng trong lượt này. Downloaded, Resumed: như FetchedPackage.
	Files               int
	Downloaded, Resumed int64
	Err                 error
}

// contentWant là gói đang phải nạp, và dấu của quyết định giao nó.
type contentWant struct {
	contentRef
	Mark int64
}

// contentAgent giữ bộ nhận diện của một Agent. Sống theo Hold, qua nhiều phiên. Goroutine run tải, xin phép và nạp; goroutine
// watch xét lại mỗi phút; phiên, bên nhận policy và bên nâng cấp Agent gọi các hàm còn lại từ goroutine của chúng.
//
// mu giữ mọi trường dưới nó và không bao giờ được giữ trong lúc gửi mạng hay chờ công cụ quét. Bên nâng cấp gọi vào đây khi đang
// giữ khoá của nó, nên không hàm nào ở đây được gọi upgrader khi đang giữ mu, trừ settled chỉ đặt một tín hiệu.
type contentAgent struct {
	support *ContentSupport
	cfg     Config   // Đường tới cổng agent, để tải gói.
	id      Identity // Chứng chỉ dùng để tải.
	st      *State   // Hàng đợi gửi, để đo chỗ phải chừa.
	clock   Clock    // Các lần chờ, và các khoảng không tính lúc Máy ngủ.
	wall    func() time.Time
	random  func() float64
	log     *slog.Logger
	disk    *contentDisk
	settled func() // Báo bên nâng cấp Agent là lần nạp vừa có kết quả; nil khi Agent không tự nâng cấp.
	// steady: R chưa tin được phải chạy yên chừng này kể từ lần nạp hay lần chết gần nhất thì mới được khởi động lại để nâng cấp
	// Agent. Bằng thời gian chạy thử, nên một R đang làm Agent chết không kịp đổ lỗi cho bản Agent mới.
	steady time.Duration

	// Ba kênh dưới có sức chứa 1: nhiều lần dồn lại chỉ cần xử lý một lần, và bên báo không bao giờ chờ.
	changed chan struct{} // Đánh thức run.
	news    chan struct{} // Status vừa đổi: Hold gửi ngay, không chờ hết phút.
	retime  chan struct{} // R vừa đổi: watch tính lại lúc gói lab làm Agent chết.

	mu       sync.Mutex
	ledger   contentLedger
	trial    bool       // Bản Agent mới đang chạy thử: chỉ nhận nội dung, không đổi bộ nhận diện.
	stopping bool       // Đã ghi dấu dừng sạch: từ đây không gì được ghi vào sổ nữa.
	opened   contentRef // Gói mà công cụ quét đang mở.
	play     contentPlay
	muted    bool         // Gói lab bảo Máy thôi nối server.
	guard    *fileGuard   // Khu cách ly, để gói lab quarantine:N cách ly tệp thật trên đĩa giả; nil thì chỉ đếm.
	link     *contentLink // Phiên đang mở và nhận ContentLoadRequest; nil thì không hỏi được ai.

	want *contentWant // Gói phải nạp; nil khi không có.
	// job tăng mỗi khi want đổi. Bên xin phép nhớ giá trị lúc hỏi; khác đi thì câu trả lời là của quyết định cũ.
	job      int
	start    upgradeSchedule    // Giờ bắt đầu tải của want.
	begun    bool               // Đã tới giờ đó: từ đây không rải nữa.
	checked  bool               // Đã xem gói có sẵn trên đĩa chưa.
	complete bool               // Gói đã trọn trên đĩa và qua mọi phép kiểm.
	stopWork context.CancelFunc // Dừng lượt tải đang chạy; nil khi không tải.
	purge    bool               // Còn phải xoá gói thừa trên đĩa.
	spoiled  contentRef         // Gói vừa tải hỏng; phần đã tải bị xoá.
	retryAt  time.Time          // Chưa tải lại spoiled trước giờ này.
	refusals int                // Số lần liên tiếp không được phép.
	askAt    time.Time          // Chưa hỏi lại trước giờ này; giá trị không là hỏi được ngay.
	yielding bool               // Bên nâng cấp Agent sắp khởi động lại: chưa bắt đầu lần nạp nào.

	runningAt time.Time // Lúc công cụ quét mở R, để gói lab biết khi nào làm Agent chết.
	quietFrom time.Time // Đã cộng giờ chạy yên tới lúc này.
}

// newContentAgent mở sổ, ghi việc Agent vừa khởi động, rồi mở lại bản đang chạy (mục 24.4).
//
// Tham số:
//   - cfg: Content khác nil; đường tới cổng agent, đồng hồ, số ngẫu nhiên và log.
//   - id:  định danh đang dùng, để biết Máy vừa đăng ký lại.
//   - st:  trạng thái của Máy.
//
// Trả bên giữ bộ nhận diện đã sẵn sàng; phía gọi chạy run rồi close. Sổ hỏng thì ghi log và bắt đầu lại như Máy chưa có bộ nhận
// diện. Lỗi khi không mở được thư mục.
func newContentAgent(ctx context.Context, cfg Config, id Identity, st *State) (*contentAgent, error) {
	disk, err := openContentDisk(st.path)
	if err != nil {
		return nil, err
	}
	c := &contentAgent{
		support: cfg.Content, cfg: cfg, id: id, st: st, clock: cfg.clock(), wall: cfg.Content.Wall, random: cfg.random(), log: cfg.logger(), disk: disk,
		changed: make(chan struct{}, 1), news: make(chan struct{}, 1), retime: make(chan struct{}, 1), trial: cfg.trial.active(), purge: true, steady: cfg.trialPeriod(),
	}
	if c.wall == nil {
		// Round(0) bỏ giờ đơn điệu: giờ đơn điệu của Linux đứng yên trong lúc Máy ngủ.
		c.wall = func() time.Time { return c.clock.Now().Round(0) }
	}
	if c.support.adjustDisk != nil {
		c.support.adjustDisk(disk)
	}
	ledger, err := disk.load()
	if err != nil {
		c.log.WarnContext(ctx, "không đọc được sổ bộ nhận diện, bắt đầu lại từ đầu", "err", err)
		ledger = contentLedger{}
	}
	if ledger.AgentID != id.AgentID {
		ledger = ledger.enrolled(id.AgentID, disk.serverOf(id.AgentID))
	}
	if ledger.Previous != nil {
		if _, _, err := disk.manifest(ledger.Previous.contentRef); err != nil {
			c.log.WarnContext(ctx, "bộ nhận diện trước không còn trên đĩa", "version", ledger.Previous.Version, "err", err)
			ledger.Previous = nil
		}
	}
	c.quietFrom = c.clock.Now()
	if err := disk.keepReserve(); err != nil {
		c.log.WarnContext(ctx, "chưa tạo được tệp chừa chỗ", "err", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ledger = ledger
	// Ghi trước khi mở công cụ quét. Không ghi được thì vẫn phải bảo vệ Máy: chạy theo sổ trong bộ nhớ, watch ghi lại sau.
	c.force(ctx, "ghi việc khởi động", func(l contentLedger) (contentLedger, bool) { return l.started(c.trial, newRunID()) })
	cfg.trial.notify(func() { c.trialKept(ctx) }) // Ngăn được chốt thì lần chết lại tính cho bộ nhận diện.
	return c, nil
}

// newRunID sinh mã lần chạy, 16 byte ngẫu nhiên.
func newRunID() []byte {
	id := make([]byte, 16)
	_, _ = rand.Read(id) // crypto/rand không bao giờ trả lỗi từ Go 1.24.
	return id
}

// close đóng tay cầm thư mục. Gọi khi run đã thoát.
func (c *contentAgent) close() { c.disk.close() }

// signal đặt một tín hiệu vào kênh có sức chứa 1. Không bao giờ chờ.
func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default: // Đã có tín hiệu chưa đọc.
	}
}

// contentChange là một sự việc: nhận sổ cũ, trả sổ mới và có phải R vừa hỏng không.
type contentChange func(contentLedger) (contentLedger, bool)

// change ghi một sự việc cùng kết quả xét nó, trong một lần ghi sổ, rồi làm theo. Gọi khi đang giữ mu.
//
// Trả lỗi của đĩa; khi đó chưa có gì đổi, kể cả trong bộ nhớ.
func (c *contentAgent) change(ctx context.Context, event contentChange) error {
	next, decision := c.settle(event)
	if err := c.disk.save(next); err != nil {
		return err
	}
	c.adopt(ctx, next, decision)
	return nil
}

// force như change, nhưng ghi đĩa không được thì vẫn làm theo trong bộ nhớ: dùng cho các sự việc đã xảy ra rồi. watch ghi lại sổ
// mỗi phút. doing nói việc gì, cho dòng log.
func (c *contentAgent) force(ctx context.Context, doing string, event contentChange) {
	next, decision := c.settle(event)
	if err := c.disk.save(next); err != nil {
		c.log.WarnContext(ctx, "chưa ghi được sổ bộ nhận diện, sẽ ghi lại", "doing", doing, "err", err)
	}
	c.adopt(ctx, next, decision)
}

// settle tính sổ mới sau event và việc phải làm. Đang chạy thử bản Agent mới thì chỉ chép nội dung vào sổ (mục 24.4, "Cùng lúc
// với nâng cấp Agent").
func (c *contentAgent) settle(event contentChange) (contentLedger, contentDecision) {
	next, broke := event(c.ledger)
	if c.trial {
		return next.absorb(next.target()), contentDecision{Do: contentKeep}
	}
	return next.settle(broke)
}

// adopt nhận sổ mới, báo cho các bên thấy phần vừa đổi, và mở lại công cụ quét khi R đổi. Gọi khi đang giữ mu.
func (c *contentAgent) adopt(ctx context.Context, next contentLedger, decision contentDecision) {
	before := c.ledger
	c.ledger = next
	if len(before.RunID) > 0 && !bytes.Equal(before.RunID, next.RunID) {
		c.event(ContentEvent{Action: ContentCrashed, Version: before.runningRef().Version})
	}
	if f := next.Failure; f != nil && !f.Reported && (before.Failure == nil || *f != *before.Failure) {
		c.event(ContentEvent{Action: ContentFailed, Version: f.Version, Failure: f.Reason, Detail: f.Detail})
	}
	if before.runningRef() != next.runningRef() {
		c.quietFrom = c.clock.Now()
		c.purge = true
		c.event(ContentEvent{Action: ContentRunning, Version: next.runningRef().Version})
	}
	if !proto.Equal(before.status(), next.status()) {
		signal(c.news)
	}
	c.aim(decision)
	c.open(ctx)
}

// open mở R bằng công cụ quét khi nó chưa mở đúng gói đó: lúc khởi động và sau khi về P. Gói không mở được là R hỏng ngay (dòng
// 2, lý do ENGINE). Đang nạp dở thì công cụ quét còn giữ R cũ, chưa có gì để mở. Gọi khi đang giữ mu.
func (c *contentAgent) open(ctx context.Context) {
	ref := c.ledger.runningRef()
	if c.opened == ref || c.ledger.Loading != nil {
		return
	}
	var play contentPlay
	if ref != (contentRef{}) {
		var err error
		if play, err = c.disk.play(ref); err != nil && !c.trial {
			c.force(ctx, "bỏ bộ nhận diện hỏng", rejectRunning(err.Error())) // Gọi lại open với R khác; dừng vì chỉ có R và P.
			return
		}
	}
	c.nowRunning(ref, play, false)
}

// nowRunning nhớ gói mà công cụ quét vừa mở và vai của nó. Gọi khi đang giữ mu.
//
// loaded là vừa nạp xong, không phải mở lại lúc khởi động hay về P: gói silent vừa nạp thì còn được báo một lần rồi mới im.
func (c *contentAgent) nowRunning(ref contentRef, play contentPlay, loaded bool) {
	c.opened, c.play, c.runningAt = ref, play, c.clock.Now()
	c.muted = play.behavior == contentSilentEarly || (play.behavior == contentSilent && !loaded)
	signal(c.retime)
}

// rejectRunning là sự việc công cụ quét thôi nhận R. Chỉ dùng khi có R.
func rejectRunning(detail string) contentChange {
	return func(l contentLedger) (contentLedger, bool) {
		return l.failed(l.Running.contentRef, l.Running.Mark, contentEngine, detail), true
	}
}

// aim nhớ gói phải nạp theo lần xét vừa rồi. Gói đổi thì bỏ lượt tải đang chạy và chọn giờ bắt đầu mới; chỉ dấu đổi thì giữ phần
// đã tải, nhưng phải xin phép lại vì giấy phép là của quyết định cũ. Gọi khi đang giữ mu.
func (c *contentAgent) aim(decision contentDecision) {
	if decision.Do == contentWait {
		return // Có kết quả thì xét lại.
	}
	var want *contentWant
	target := c.ledger.target()
	if decision.Do == contentLoad {
		want = &contentWant{contentRef: target.contentRef, Mark: target.Mark}
	}
	before := c.want
	if before == want || (before != nil && want != nil && *before == *want) {
		return
	}
	c.want = want
	c.job++
	c.askNow()
	if before == nil || want == nil || before.contentRef != want.contentRef {
		c.begun, c.checked, c.complete, c.purge = false, false, false, true
		c.cancelDownload()
		c.start = upgradeSchedule{StartAt: c.wall().Add(spread(target.Jitter, c.random)).UnixMilli()}
	}
	signal(c.changed)
}

// askNow bỏ thời gian chờ hỏi lại: vừa có nội dung mới hoặc phiên mới. Gọi khi đang giữ mu.
func (c *contentAgent) askNow() { c.refusals, c.askAt = 0, time.Time{} }

// cancelDownload dừng lượt tải đang chạy, nếu có; phần đã tải còn trên đĩa. Gọi khi đang giữ mu.
func (c *contentAgent) cancelDownload() {
	if c.stopWork != nil {
		c.stopWork()
	}
}

// event gọi ContentSupport.OnContent nếu có.
func (c *contentAgent) event(e ContentEvent) {
	if c.support.OnContent != nil {
		c.support.OnContent(e)
	}
}

// step gọi ContentSupport.Step nếu có và trả lỗi của nó.
func (c *contentAgent) step(at ContentStep) error {
	if c.support.Step == nil {
		return nil
	}
	return c.support.Step(at)
}

// section là cách Agent xử lý mục bộ nhận diện của policy. Nội dung nằm trong sổ chứ không trong SQLite, vì nó phải được ghi cùng
// một lần với các lệnh rút và việc về bản trước.
func (c *contentAgent) section() policySection {
	return policySection{store: c.store, digest: c.digest}
}

// digest trả SHA-256 của nội dung đang giữ; nil khi chưa có.
func (c *contentAgent) digest() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ledger.Content == nil {
		return nil
	}
	sum := sha256.Sum256(c.ledger.Content)
	return sum[:]
}

// store ghi nội dung mới cùng kết quả xét nó. R bị rút mà P dùng được thì khi hàm này trả về, Máy đã chạy P.
//
// Tham số:
//   - content:      ContentTargetV1 đã đúng chuỗi băm.
//   - beforeCommit: chạy ngay trước khi ghi; lỗi của nó bỏ lần ghi.
//
// Trả lỗi đánh dấu errInvalidContent khi sai khuôn, lỗi của beforeCommit, hoặc lỗi đĩa; khi đó chưa có gì đổi.
func (c *contentAgent) store(ctx context.Context, content []byte, beforeCommit func() error) error {
	if _, err := parseContentTarget(content); err != nil {
		return fmt.Errorf("%w: %w", errInvalidContent, err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := beforeCommit(); err != nil {
		return err
	}
	if c.stopping {
		return errors.New("đang dừng Agent") // Phiên sau server gửi lại, vì chuỗi băm còn lệch.
	}
	if err := c.change(ctx, func(l contentLedger) (contentLedger, bool) {
		l.Content = notNil(content)
		return l, false
	}); err != nil {
		return err
	}
	c.askNow()
	signal(c.changed)
	return nil
}

// status trả phần bộ nhận diện của Status sắp gửi, đọc từ sổ.
func (c *contentAgent) status() *uplinkv1.ContentStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ledger.status()
}

// acked ghi rằng Status mang sent đã được Ack. Từ đó lần lỗi trong nó coi như đã báo và Agent được xin nạp tiếp. Gói lab silent
// thôi nối server ngay sau khi đã báo là nạp xong.
func (c *contentAgent) acked(ctx context.Context, sent *uplinkv1.ContentStatus) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopping {
		return
	}
	if c.ledger.owesReport() {
		c.force(ctx, "ghi lần lỗi đã báo", func(l contentLedger) (contentLedger, bool) { return l.reported(sent), false })
		signal(c.changed)
	}
	if c.play.behavior == contentSilent && sent.GetLoadedVersion() == c.opened.Version {
		c.muted = true
		signal(c.news)
	}
}

// sessionOpened nối phiên vừa mở vào. Chạy trên goroutine đọc frame, trước mọi frame tới sau HelloResult.
func (c *contentAgent) sessionOpened(link *contentLink, hello *uplinkv1.HelloResult) {
	c.mu.Lock()
	c.link = nil
	if hello.GetAcceptsContentLoad() { // Server cũ không trả lời lần xin nạp, nên không tải gì và không hỏi.
		c.link = link
	}
	c.askNow()
	c.mu.Unlock()
	signal(c.changed)
}

// sessionClosed tháo phiên vừa đóng và dừng lượt tải; phiên sau tải tiếp phần còn lại.
func (c *contentAgent) sessionClosed(link *contentLink) {
	c.mu.Lock()
	if c.link == link {
		c.link = nil
		c.cancelDownload()
	}
	c.mu.Unlock()
	signal(c.changed)
}

// attach nối khu cách ly vào, để gói lab quarantine:N cách ly tệp thật.
func (c *contentAgent) attach(guard *fileGuard) {
	c.mu.Lock()
	c.guard = guard
	c.mu.Unlock()
}

// quarantined cộng count tệp vừa cách ly vào số Agent tự đếm từ lúc nạp R.
func (c *contentAgent) quarantined(ctx context.Context, count uint32) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopping {
		return
	}
	c.force(ctx, "đếm tệp cách ly", func(l contentLedger) (contentLedger, bool) {
		if l.Running != nil {
			l.Quarantined += count
		}
		return l, false
	})
}

// engineFault ghi chuyện công cụ quét vừa gặp trong khi Agent còn chạy (mục 24.4). Bỏ qua ba lúc: đã được bảo dừng, khi đó công
// cụ quét dừng trước Agent là bình thường; đang chạy thử bản Agent mới, khi đó lỗi thuộc về bản Agent; đang nạp, khi đó engineLoad
// nói lần nạp hỏng.
func (c *contentAgent) engineFault(ctx context.Context, fault ContentEngineFault) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopping || c.trial || c.ledger.Loading != nil {
		return
	}
	switch {
	case fault == ContentEngineDied:
		c.quietFrom = c.clock.Now()
		c.force(ctx, "ghi lần chết của công cụ quét", func(l contentLedger) (contentLedger, bool) { return l.died(newRunID()) })
	case fault == ContentEngineRejects && c.ledger.Running != nil:
		c.force(ctx, "bỏ bộ nhận diện hỏng", rejectRunning("công cụ quét thôi nhận bộ nhận diện đang chạy"))
	}
}

// claimRestart hỏi có được khởi động lại để nâng cấp Agent lúc này không, và nếu được thì chưa cho lần nạp nào bắt đầu tới khi
// releaseRestart. Không được khi đang nạp, hoặc R chưa tin được và chưa chạy yên đủ steady: hai thứ đổi cùng lúc thì không biết
// thứ nào làm chết Agent, mà trong lúc chạy thử mọi lần chết tính cho bản Agent mới (06.20 mục 24.4). nil là Agent không có bộ
// nhận diện: luôn được.
func (c *contentAgent) claimRestart() bool {
	if c == nil {
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	// Tính bằng thời gian đã chạy, nên tắt mở máy ngay sau khi nạp không làm bản vừa nạp thành cũ.
	ran := c.ledger.Quiet + c.clock.Now().Sub(c.quietFrom)
	fresh := c.ledger.Running != nil && !c.ledger.Running.Trusted && ran < c.steady
	if c.ledger.Loading != nil || fresh {
		return false
	}
	c.yielding = true
	return true
}

// releaseRestart cho nạp tiếp: bản Agent mới không cài được, nên chưa có gì khởi động lại.
func (c *contentAgent) releaseRestart() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.yielding = false
	c.mu.Unlock()
	signal(c.changed)
}

// trialKept ghi rằng bản Agent mới đã chạy thử xong và được giữ: từ đây lần chết lại tính cho bộ nhận diện, và bộ nhận diện lại
// được đổi. Bên canh lần chạy thử gọi ngay sau khi chốt ngăn.
func (c *contentAgent) trialKept(ctx context.Context) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopping {
		return
	}
	c.trial = false
	c.force(ctx, "ghi bản Agent mới đã được giữ", func(l contentLedger) (contentLedger, bool) { return l.marked(false), false })
	signal(c.changed)
}

// silent cho biết gói lab đang chạy bảo Máy không nối server. nil thì không bao giờ.
func (c *contentAgent) silent() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.muted
}

// changes trả kênh báo Status vừa đổi; nil, tức không bao giờ có tin, khi Agent không có bộ nhận diện.
func (c *contentAgent) changes() <-chan struct{} {
	if c == nil {
		return nil
	}
	return c.news
}

// run giữ bộ nhận diện tới khi ctx bị huỷ hoặc gói lab làm Agent chết. Khi nó trả nil thì dấu dừng sạch đã ở trên đĩa.
//
// Trả nil khi ctx bị huỷ; ErrContentCrashed; lỗi của ContentSupport.Step.
func (c *contentAgent) run(ctx context.Context) error {
	// Dấu dừng sạch phải tới đĩa trước mọi việc dọn dẹp khác, nên không chờ hai goroutine dưới thoát.
	forget := context.AfterFunc(ctx, func() { c.requestStop(ctx) })
	defer forget()
	work, stop := context.WithCancel(ctx)
	defer stop()
	var watching sync.WaitGroup
	var died error
	watching.Go(func() {
		died = c.watch(work)
		stop()
	})
	err := c.work(work)
	stop()
	watching.Wait()
	if err == nil {
		err = died
	}
	if err == nil {
		c.requestStop(ctx)
	}
	return err
}

// requestStop ghi dấu dừng sạch vì Agent được bảo dừng. Agent chết thì không ghi gì: dấu "đang chạy" ở lại là cách lần khởi động
// sau biết.
func (c *contentAgent) requestStop(ctx context.Context) {
	if !errors.Is(context.Cause(ctx), ErrProgramDied) {
		c.stop(ctx)
	}
}

// stop cộng nốt giờ chạy yên và ghi dấu dừng sạch. Từ đây không gì được ghi vào sổ nữa. Gọi nhiều lần được.
func (c *contentAgent) stop(ctx context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopping {
		return
	}
	c.stopping = true
	c.ledger = c.ledger.quiet(c.clock.Now().Sub(c.quietFrom)).stopped()
	if err := c.disk.save(c.ledger); err != nil {
		// Lần bật sau thấy "đang chạy" và đếm thừa một lần chết: chấp nhận, đĩa đầy đúng lúc tắt máy là hiếm.
		c.log.WarnContext(context.WithoutCancel(ctx), "chưa ghi được dấu dừng sạch", "err", err)
	}
}

// watch xét lại mỗi phút, và đóng vai gói lab làm Agent chết. Trả nil khi ctx bị huỷ; ErrContentCrashed khi Agent chết.
func (c *contentAgent) watch(ctx context.Context) error {
	tick := c.clock.After(contentTick)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-c.doom():
			return ErrContentCrashed
		case fault := <-c.support.EngineFaults:
			c.engineFault(ctx, fault)
		case <-c.retime:
		case <-tick:
			c.review(ctx)
			tick = c.clock.After(contentTick)
		}
	}
}

// doom trả kênh báo lúc gói lab đang chạy làm Agent chết; nil khi nó không làm vậy.
func (c *contentAgent) doom() <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ledger.Running == nil {
		return nil
	}
	after, dies := c.play.crashAfter(c.ledger.crashes(c.opened))
	if !dies || c.ledger.Running.Trusted {
		return nil
	}
	return c.clock.After(max(0, c.runningAt.Add(after).Sub(c.clock.Now())))
}

// review là việc mỗi phút: cộng giờ chạy yên, xét lại nội dung đang giữ, ghi lại sổ còn nợ, và tạo lại tệp chừa chỗ khi đĩa đã có
// chỗ.
func (c *contentAgent) review(ctx context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopping {
		return
	}
	now := c.clock.Now()
	if err := c.change(ctx, func(l contentLedger) (contentLedger, bool) {
		return l.marked(c.trial).quiet(now.Sub(c.quietFrom)), false
	}); err != nil {
		c.log.WarnContext(ctx, "chưa ghi được sổ bộ nhận diện, sẽ ghi lại", "doing", "xét lại", "err", err)
		return // Giờ chạy yên chưa cộng: phút sau cộng cả phần này.
	}
	c.quietFrom = now
	if err := c.disk.keepReserve(); err != nil {
		c.log.WarnContext(ctx, "chưa tạo lại được tệp chừa chỗ", "err", err)
	}
	signal(c.changed)
}
