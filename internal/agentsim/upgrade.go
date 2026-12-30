package agentsim

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"slices"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// Tệp này làm việc tự nâng cấp trong lúc Agent chạy (06.21 mục 7.1, 8.2, 8.3): nhận đích, hỏi server, tải, cài, rồi xin
// khởi động lại. Quyết định thuần nằm ở upgrade_decide.go, khuôn đĩa ở upgrade_disk.go, bộ khởi động ở upgrade_boot.go.

const (
	// upgradeReplyTimeout: hạn chờ UpgradeAck. Quá hạn thì coi như chưa được phép.
	upgradeReplyTimeout = 30 * time.Second
	// installPermit: giấy phép cài sống bao lâu, tính cả lúc Máy ngủ. Quá hạn thì phiên bản có thể đã bị ngừng.
	installPermit = 10 * time.Minute
	// upgradeTick: nhịp xem lại lịch, để đồng hồ Máy vừa đổi hay Máy vừa thức dậy được nhận ra sớm.
	upgradeTick = time.Minute
	// scanWaitLimit: chờ lần quét theo lệnh tối đa chừng này rồi vẫn xin cài.
	scanWaitLimit = 24 * time.Hour
	// downloadRetryBase, downloadRetryCap: chờ giữa hai lần tải hỏng vì mạng, gấp đôi mỗi lần.
	downloadRetryBase = 5 * time.Second
	downloadRetryCap  = 5 * time.Minute
)

// askAgainAfter: chờ bao lâu trước khi hỏi lại sau lần thứ 1, 2, 3 trở đi không được phép (mục 7.1).
var askAgainAfter = []time.Duration{time.Minute, 2 * time.Minute, 5 * time.Minute}

// errNoSpace: đĩa không đủ chỗ cho gói, ngăn trống và hàng đợi gửi. Bản cập nhật không được chiếm chỗ của sự kiện.
var errNoSpace = errors.New("đĩa không đủ chỗ cho bản cập nhật")

// UpgradeSupport bật việc tự nâng cấp của máy giả lập (Config.Upgrade).
type UpgradeSupport struct {
	// Program: chương trình trong ngăn đang dùng, do StartProgram trả. Bắt buộc.
	Program *Program
	// Keys: khoá công khai có sẵn trong Agent. Thiếu khoá thì mọi gói đều thành PACKAGE_INVALID.
	Keys packagecontract.TrustedKeys
	// FreeBytes trả số byte còn ghi được ở thư mục dir. nil thì hỏi hệ tệp thật.
	FreeBytes func(dir string) (int64, error)
	// Step được gọi ở từng mốc của lần cài. Lỗi của nó dừng Agent ngay tại đó, như Máy mất điện.
	Step func(UpgradeStep) error
	// OnUpgrade nhận từng lần hỏi server và từng lượt tải, để in ra ngoài.
	OnUpgrade func(UpgradeEvent)

	// fetch thay FetchPackage trong bài thử; nil thì tải thật.
	fetch func(context.Context, Config, Identity, PackageRequest) (FetchedPackage, error)
}

// UpgradeStep là một mốc trong lúc cài bản mới.
type UpgradeStep string

const (
	UpgradePermitted UpgradeStep = "permitted" // Được phép cài và đã ghi tệp tiến độ; ngăn trống chưa bị đụng tới.
	UpgradeInstalled UpgradeStep = "installed" // Đã cài xong ngăn trống, active chưa đổi: chết ở đây thì vẫn chạy bản cũ.
)

// UpgradeEvent là một lần hỏi server, hoặc một lượt tải khi Answer rỗng.
type UpgradeEvent struct {
	Version string                // Phiên bản đang nói tới.
	State   uplinkv1.UpgradeState // Trạng thái đã báo, hoặc DOWNLOADING với một lượt tải.
	Failure uplinkv1.UpgradeFailure
	Detail  string
	Answer  string // proceed, refused, none (không có trả lời trong hạn); rỗng với lượt tải.
	// Downloaded, Resumed, Err: kết quả của lượt tải.
	Downloaded, Resumed int64
	Err                 error
}

// Các giá trị của UpgradeEvent.Answer.
const (
	answerProceed = "proceed"
	answerRefused = "refused"
	answerNone    = "none"
)

// upgrader giữ việc tự nâng cấp của một Agent. Sống theo Hold, qua nhiều phiên. Một goroutine (run) hỏi, tải và cài; phiên và
// bên nhận policy gọi các hàm còn lại từ goroutine của chúng. mu giữ mọi trường dưới nó và không bao giờ được giữ trong lúc
// gửi mạng: Session.Close chờ lần gửi đang dở rồi mới gọi closed.
type upgrader struct {
	support *UpgradeSupport
	program *Program
	cfg     Config   // Đường tới cổng agent, để tải gói.
	id      Identity // Chứng chỉ dùng để tải.
	st      *State   // Hàng đợi gửi (đo chỗ phải chừa) và sổ lệnh (có đang quét theo lệnh không).
	clock   Clock
	random  func() float64
	log     *slog.Logger
	changed chan struct{} // Đánh thức run. Sức chứa 1: nhiều tín hiệu dồn lại chỉ cần xét một lần.

	mu       sync.Mutex
	progress upgradeProgress
	unsaved  bool                      // progress chưa xuống được đĩa; còn vậy thì không bắt đầu việc gì mới.
	purge    bool                      // Còn phải dọn gói đã tải của các phiên bản khác.
	notices  []*uplinkv1.UpgradeStatus // Tin chưa được server trả lời, cũ trước mới sau.
	link     *upgradeLink              // Phiên đang mở và nhận báo cáo nâng cấp; nil thì không hỏi được ai.
	inHello  *uplinkv1.UpgradeStatus   // Việc đã kể trong Hello của phiên đang mở.
	refusals int                       // Số lần liên tiếp không được phép.
	askAt    time.Time                 // Chưa hỏi lại trước giờ này; giá trị không là hỏi được ngay.
	// job tăng mỗi khi việc đang làm bị bỏ hoặc phải xin lại từ đầu. run nhớ giá trị lúc bắt đầu; khác đi thì câu trả lời
	// hay gói vừa có là của việc cũ.
	job       int
	permitted bool                     // Đã được phép tải trong phiên này.
	ready     *packagecontract.Package // Gói đã tải đủ và đúng; nil khi chưa xong.
	readyAt   time.Time                // Lúc tải xong, để giới hạn thời gian chờ quét.
	stopWork  context.CancelFunc       // Dừng lượt tải đang chạy; nil khi không tải.

	// Ba điều kiện chốt ngăn mới, tính từ lúc tiến trình này bắt đầu (mục 8.4).
	greeted  bool // Đã nhận HelloResult.
	accepts  bool // Server của phiên gần nhất nhận báo cáo nâng cấp.
	reported bool // Đã báo áp một AgentVersionV1 nhận trong tiến trình này.
	received bool // Đã ghi được một AgentVersionV1 trong tiến trình này.
}

// newUpgrader nạp tệp tiến độ và làm nốt việc mà lần chạy trước bỏ dở.
//
// Tham số:
//   - cfg: Upgrade khác nil; đường tới cổng agent, đồng hồ, số ngẫu nhiên và log.
//   - id:  định danh đã đăng ký.
//   - st:  trạng thái của Máy.
//
// Trả bên nâng cấp đã sẵn sàng; phía gọi chạy run. Tệp tiến độ hỏng thì ghi log và bắt đầu lại từ đầu: Hello khai chuỗi băm
// rỗng nên server gửi lại đích.
func newUpgrader(ctx context.Context, cfg Config, id Identity, st *State) *upgrader {
	u := &upgrader{
		support: cfg.Upgrade, program: cfg.Upgrade.Program, cfg: cfg, id: id, st: st, clock: cfg.clock(), random: cfg.random(),
		log: cfg.logger(), changed: make(chan struct{}, 1), purge: true,
	}
	var loaded upgradeProgress
	found, err := u.program.disk.read(progressFile, &loaded)
	if err == nil && loaded.Content != nil {
		_, err = parseAgentVersion(loaded.Content)
	}
	if err != nil {
		u.log.WarnContext(ctx, "không đọc được tiến độ nâng cấp, bắt đầu lại từ đầu", "err", err)
		loaded = upgradeProgress{}
	}
	u.progress = loaded
	next := loaded
	running := u.program.Version.String()
	if task := next.Task; !u.program.OnTrial() && next.installing() {
		switch {
		case task.Version == running: // Đã chốt ngăn mà chưa kịp xoá việc.
			next.Task, next.Schedule = nil, nil
		case task.InstallAttempts >= maxInstallAttempts:
			next = next.failed(task.Version, task.RetryAt, uplinkv1.UpgradeFailure_UPGRADE_FAILURE_INSTALL,
				fmt.Sprintf("cài dở %d lần", task.InstallAttempts))
		default: // Vẫn ở ngăn cũ: giấy phép cài chết theo tiến trình, phải hỏi lại từ đầu.
			next = next.moved(task.Version, task.RetryAt, uplinkv1.UpgradeState_UPGRADE_STATE_DOWNLOADING)
		}
	}
	if task := next.Task; u.program.OnTrial() && task != nil && task.Version != running {
		u.log.WarnContext(ctx, "chương trình trong ngăn mới khai phiên bản khác với gói đã cài, không chốt ngăn", "running", running, "installed", task.Version)
	}
	next, u.notices = next.decide(u.program.Version, u.program.OnTrial(), u.clock.Now(), u.random)
	if found || next.Content != nil { // Máy chưa từng nhận đích thì chưa cần có tệp.
		u.put(ctx, next)
	}
	return u
}

// put đổi tiến độ và ghi xuống đĩa; ghi không được thì giữ trong bộ nhớ, settle ghi lại sau. Gọi khi đang giữ mu.
func (u *upgrader) put(ctx context.Context, next upgradeProgress) {
	u.progress = next
	err := u.program.disk.write(progressFile, next)
	u.unsaved = err != nil
	if err != nil {
		u.log.WarnContext(ctx, "chưa ghi được tiến độ nâng cấp", "err", err)
	}
}

// begin ghi một bước sắp làm. Trả false khi không ghi được: bước đó không được bắt đầu, và phiên bản thành lỗi STORAGE. Gọi
// khi đang giữ mu.
func (u *upgrader) begin(ctx context.Context, next upgradeProgress) bool {
	if err := u.program.disk.write(progressFile, next); err != nil {
		u.fail(ctx, uplinkv1.UpgradeFailure_UPGRADE_FAILURE_STORAGE, fmt.Errorf("ghi tiến độ nâng cấp: %w", err))
		return false
	}
	u.progress, u.unsaved = next, false
	return true
}

// fail bỏ phiên bản đang có lịch và báo server. Bản đang chạy không bị đụng tới. Gọi khi đang giữ mu và đang có lịch.
func (u *upgrader) fail(ctx context.Context, failure uplinkv1.UpgradeFailure, cause error) {
	s := u.progress.Schedule
	u.log.WarnContext(ctx, "bỏ bản cập nhật", "version", s.Version, "failure", failure, "err", cause)
	u.drop(ctx, s.Version, s.RetryAt, failure, cause)
}

// drop ghi version vào danh sách đã lỗi và xếp tin báo. Gọi khi đang giữ mu.
func (u *upgrader) drop(ctx context.Context, version string, retryAt int64, failure uplinkv1.UpgradeFailure, cause error) {
	u.restart()
	u.purge = true // Mọi lỗi đều xoá phần đã tải; settle dọn trước rồi mới ghi lại, để đĩa đầy có chỗ cho tệp tiến độ.
	u.put(ctx, u.progress.failed(version, retryAt, failure, cause.Error()))
	u.announce(u.progress.Task.status())
}

// announce xếp một tin báo; tin cũ về cùng phiên bản bị thay. Gọi khi đang giữ mu.
func (u *upgrader) announce(status *uplinkv1.UpgradeStatus) {
	u.notices = slices.DeleteFunc(u.notices, func(old *uplinkv1.UpgradeStatus) bool { return old.GetVersion() == status.GetVersion() })
	u.notices = append(u.notices, status)
	if extra := len(u.notices) - maxFailedVersions; extra > 0 {
		u.notices = u.notices[extra:] // Mất mạng lâu mà server đổi đích liên tục: Hello kế tiếp vẫn nói đúng việc gần nhất.
	}
}

// restart bỏ giấy phép và gói của việc đang làm, và dừng lượt tải. Gọi khi đang giữ mu.
func (u *upgrader) restart() {
	u.job++
	u.permitted, u.ready = false, nil
	if u.stopWork != nil {
		u.stopWork()
	}
}

// askNow bỏ thời gian chờ hỏi lại: vừa có nội dung mới hoặc phiên mới. Gọi khi đang giữ mu.
func (u *upgrader) askNow() { u.refusals, u.askAt = 0, time.Time{} }

// wake đánh thức run. Không bao giờ chờ.
func (u *upgrader) wake() {
	select {
	case u.changed <- struct{}{}:
	default: // Đã có tín hiệu chưa đọc.
	}
}

// section là cách Agent xử lý mục phiên bản Agent của policy. Nội dung nằm trong tệp tiến độ chứ không trong SQLite, vì nó phải
// được ghi cùng một lần với seen_at và lịch.
func (u *upgrader) section() policySection {
	return policySection{store: u.store, digest: u.digest, reported: u.policyReported}
}

// digest trả SHA-256 của nội dung đã ghi xuống đĩa; nil khi chưa có, hoặc khi đang chạy thử mà chưa nhận nội dung nào: server
// thấy lệch nên gửi, và bản mới chứng tỏ được là nó còn nhận được đích (mục 8.4 điều 4).
func (u *upgrader) digest() []byte {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.progress.Content == nil || (u.program.OnTrial() && !u.received) {
		return nil
	}
	sum := sha256.Sum256(u.progress.Content)
	return sum[:]
}

// store ghi nội dung mới cùng kết quả xét nó, trong một lần ghi tệp.
//
// Tham số:
//   - content:      AgentVersionV1 đã đúng chuỗi băm.
//   - beforeCommit: chạy ngay trước khi ghi; lỗi của nó bỏ lần ghi.
//
// Trả lỗi đánh dấu errInvalidContent khi sai khuôn, lỗi của beforeCommit, hoặc lỗi đĩa. Lỗi đĩa còn làm phiên bản đó thành
// FAILED với STORAGE, vì Agent không được bắt đầu việc mà nó không nhớ được.
func (u *upgrader) store(ctx context.Context, content []byte, beforeCommit func() error) error {
	target, err := parseAgentVersion(content)
	if err != nil {
		return fmt.Errorf("%w: %w", errInvalidContent, err)
	}
	defer u.wake()
	u.mu.Lock()
	defer u.mu.Unlock()
	next, notices := u.progress.receive(content, target).decide(u.program.Version, u.program.OnTrial(), u.clock.Now(), u.random)
	if err := beforeCommit(); err != nil {
		return err
	}
	if err := u.program.disk.write(progressFile, next); err != nil {
		if s := next.Schedule; s != nil {
			u.log.WarnContext(ctx, "bỏ bản cập nhật vì không ghi được tiến độ", "version", s.Version, "err", err)
			u.drop(ctx, s.Version, s.RetryAt, uplinkv1.UpgradeFailure_UPGRADE_FAILURE_STORAGE, err)
		}
		return err
	}
	if !sameAttempt(u.progress.Schedule, next.Schedule) || !bytes.Equal(u.progress.target().GetManifestSha256(), target.GetManifestSha256()) {
		u.restart()
	}
	u.progress, u.unsaved, u.purge, u.received = next, false, true, true
	for _, status := range notices {
		u.announce(status)
	}
	u.askNow()
	return nil
}

// sameAttempt cho biết hai lịch là của cùng một lần thử, dù giờ bắt đầu khác nhau.
func sameAttempt(a, b *upgradeSchedule) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Version == b.Version && a.RetryAt == b.RetryAt
}

// policyReported ghi rằng server đã được báo mục phiên bản Agent vừa áp xong; một điều kiện để chốt ngăn mới.
func (u *upgrader) policyReported() {
	u.mu.Lock()
	u.reported = u.received
	u.mu.Unlock()
	u.wake()
}

// hello trả việc gần nhất cho Hello.upgrade; nil khi không có gì để kể.
func (u *upgrader) hello() *uplinkv1.UpgradeStatus {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.inHello = nil
	if u.progress.Task != nil {
		u.inHello = u.progress.Task.status()
	}
	return u.inHello
}

// opened nối phiên vừa mở vào. Chạy trên goroutine đọc frame, trước mọi frame tới sau HelloResult.
func (u *upgrader) opened(link *upgradeLink, hello *uplinkv1.HelloResult) {
	u.mu.Lock()
	u.greeted, u.accepts, u.link = true, hello.GetAcceptsUpgradeReport(), nil
	if u.accepts {
		u.link = link
	}
	u.restart() // Phiên mới thì hỏi lại từ đầu, kể cả khi đang tải dở. Phần đã tải còn trên đĩa.
	u.askNow()
	// Hello đã kể việc gần nhất, và server tự đưa mọi việc không được kể về "Đang chờ".
	u.notices = slices.DeleteFunc(u.notices, func(status *uplinkv1.UpgradeStatus) bool {
		return status.GetState() == uplinkv1.UpgradeState_UPGRADE_STATE_WAITING ||
			(status.GetVersion() == u.inHello.GetVersion() && status.GetState() == u.inHello.GetState())
	})
	u.mu.Unlock()
	u.wake()
}

// closed tháo phiên vừa đóng: dừng tải và bỏ giấy phép tải.
func (u *upgrader) closed(link *upgradeLink) {
	u.mu.Lock()
	if u.link == link {
		u.link = nil
		u.restart()
	}
	u.mu.Unlock()
	u.wake()
}

// upgradeLink là đường hỏi server của một phiên.
type upgradeLink struct {
	frames func(*uplinkv1.AgentFrame) error // Session.send.
	// acks: trả lời của server, do goroutine đọc frame đặt vào. Chỗ chứa đủ cho vài trả lời tới muộn của các câu hỏi trước.
	acks chan *uplinkv1.UpgradeAck
	done chan struct{} // Đóng khi phiên đang đóng, để ask thôi chờ.
	seq  uint32        // Số của câu hỏi gần nhất; chỉ run dùng.

	mu    sync.Mutex // Giữ trong lúc gửi, để close không chạy giữa chừng: grpc-go cấm Send song song với CloseSend.
	ended bool
}

// newUpgradeLink dựng đường hỏi của một phiên sắp mở. send là hàm gửi frame của phiên đó.
func newUpgradeLink(send func(*uplinkv1.AgentFrame) error) *upgradeLink {
	return &upgradeLink{frames: send, acks: make(chan *uplinkv1.UpgradeAck, 4), done: make(chan struct{})}
}

// ack nhận một UpgradeAck. Chạy trên goroutine đọc frame nên không chờ; đầy thì bỏ, và câu hỏi hết hạn như khi mạng mất tin.
func (l *upgradeLink) ack(ack *uplinkv1.UpgradeAck) {
	select {
	case l.acks <- ack:
	default:
	}
}

// close chờ lần gửi đang dở rồi cấm gửi tiếp. Gọi một lần, trước CloseSend của phiên.
func (l *upgradeLink) close() {
	close(l.done)
	l.mu.Lock()
	l.ended = true
	l.mu.Unlock()
}

// report gửi một UpgradeReport với số kế tiếp. Trả số đó; lỗi khi phiên đã đóng.
func (l *upgradeLink) report(status *uplinkv1.UpgradeStatus) (uint32, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ended {
		return 0, errStreamEndedWithoutClose
	}
	l.seq++
	return l.seq, l.frames(&uplinkv1.AgentFrame{Body: &uplinkv1.AgentFrame_UpgradeReport{
		UpgradeReport: &uplinkv1.UpgradeReport{Seq: l.seq, Status: status},
	}})
}

// ask gửi status và chờ trả lời của đúng tin đó.
//
// Trả answerProceed hoặc answerRefused; answerNone khi hết hạn, phiên đóng hoặc ctx bị huỷ.
func (u *upgrader) ask(ctx context.Context, link *upgradeLink, status *uplinkv1.UpgradeStatus) string {
	answer := answerNone
	seq, err := link.report(status)
	timeout := u.clock.After(upgradeReplyTimeout)
	for waiting := err == nil; waiting; {
		select {
		case ack := <-link.acks:
			if ack.GetSeq() != seq {
				continue // Trả lời muộn của câu hỏi trước, đã coi là không được phép.
			}
			answer, waiting = answerRefused, false
			if ack.GetProceed() {
				answer = answerProceed
			}
		case <-timeout:
			waiting = false
		case <-link.done:
			waiting = false
		case <-ctx.Done():
			waiting = false
		}
	}
	u.event(UpgradeEvent{
		Version: status.GetVersion(), State: status.GetState(), Failure: status.GetFailure(), Detail: string(status.GetDetail()), Answer: answer,
	})
	return answer
}

// event gọi UpgradeSupport.OnUpgrade nếu có.
func (u *upgrader) event(e UpgradeEvent) {
	if u.support.OnUpgrade != nil {
		u.support.OnUpgrade(e)
	}
}

// upgradeMove là việc kế tiếp của run, chọn dưới mu rồi làm khi không giữ mu.
type upgradeMove struct {
	do   upgradeAction
	wait time.Duration // Với moveIdle: xét lại sau tối đa chừng này.
	link *upgradeLink  // Phiên để hỏi.
	job  int           // Giá trị của upgrader.job lúc chọn việc.
	// status: tin phải gửi, với moveTell và hai câu xin phép.
	status *uplinkv1.UpgradeStatus
}

// upgradeAction là loại việc của một upgradeMove.
type upgradeAction int

const (
	moveIdle     upgradeAction = iota // Chưa có gì để làm.
	moveTell                          // Báo một tin.
	moveAsk                           // Xin tải.
	moveDownload                      // Tải gói.
	moveInstall                       // Xin cài, rồi cài.
)

// run hỏi, tải và cài tới khi ctx bị huỷ.
//
// Trả nil khi ctx bị huỷ; ErrRestartToUpgrade khi đã chuyển ngăn và phải khởi động lại; lỗi của UpgradeSupport.Step.
func (u *upgrader) run(ctx context.Context) error {
	for ctx.Err() == nil {
		switch move := u.plan(ctx); move.do {
		case moveIdle:
			select {
			case <-ctx.Done():
			case <-u.changed:
			case <-u.clock.After(move.wait):
			}
		case moveTell:
			u.tell(ctx, move)
		case moveAsk:
			u.askDownload(ctx, move)
		case moveDownload:
			u.download(ctx, move)
		case moveInstall:
			if err := u.askInstall(ctx, move); err != nil {
				return err
			}
			u.cfg.content.releaseRestart() // Chưa khởi động lại: bộ nhận diện được nạp tiếp.
		}
	}
	return nil
}

// plan làm nốt việc trên đĩa rồi chọn việc kế tiếp.
func (u *upgrader) plan(ctx context.Context) upgradeMove {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.settle(ctx)
	now := u.clock.Now()
	idle := func(wait time.Duration) upgradeMove { return upgradeMove{do: moveIdle, wait: min(wait, upgradeTick)} }
	if u.link == nil {
		return idle(upgradeTick) // Không có ai để hỏi. opened đánh thức.
	}
	blocked := u.askAt.Sub(now) // Dương nghĩa là vừa bị từ chối, chưa được hỏi lại.
	if len(u.notices) > 0 {
		if blocked > 0 {
			return idle(blocked)
		}
		return upgradeMove{do: moveTell, link: u.link, job: u.job, status: u.notices[0]}
	}
	if u.progress.Schedule == nil || u.unsaved || u.program.OnTrial() || u.progress.installing() {
		return idle(upgradeTick)
	}
	downloading := u.progress.Task.about(u.progress.Schedule.Version, u.progress.Schedule.RetryAt) &&
		u.progress.Task.State == uplinkv1.UpgradeState_UPGRADE_STATE_DOWNLOADING
	if !u.permitted && !downloading {
		if s, moved := u.progress.Schedule.review(now, u.askAt, jitterOf(u.progress.target()), u.random); moved {
			next := u.progress
			next.Schedule = &s
			if !u.begin(ctx, next) {
				return idle(0) // Vừa thành lỗi: vòng sau báo.
			}
		}
	}
	s := u.progress.Schedule
	move := upgradeMove{link: u.link, job: u.job, status: &uplinkv1.UpgradeStatus{
		Version: s.Version, RetryAtUnixMs: s.RetryAt, State: uplinkv1.UpgradeState_UPGRADE_STATE_DOWNLOADING,
	}}
	if u.permitted && u.ready == nil {
		move.do = moveDownload
		return move
	}
	wait := blocked
	if !u.permitted && !downloading { // Đang tải dở thì phiên mới hỏi lại ngay, không theo lịch nữa.
		wait = max(wait, time.UnixMilli(s.StartAt).Sub(now))
	}
	if wait > 0 {
		return idle(wait)
	}
	if !u.permitted {
		move.do = moveAsk
		return move
	}
	scanning, err := u.st.scanningByCommand(ctx)
	if err != nil {
		u.log.WarnContext(ctx, "chưa biết có đang quét theo lệnh không, chưa cài", "err", err)
	}
	if (scanning || err != nil) && now.Sub(u.readyAt) < scanWaitLimit {
		return idle(upgradeTick) // Lần quét bị ngắt không tự chạy lại. Quét xong thì wake được gọi.
	}
	if !u.cfg.content.claimRestart() {
		return idle(upgradeTick) // Đang nạp bộ nhận diện, hoặc nó vừa đổi chưa tới một phút. Nạp xong thì wake được gọi.
	}
	move.do, move.status.State = moveInstall, uplinkv1.UpgradeState_UPGRADE_STATE_RESTARTING
	return move
}

// settle chốt ngăn mới khi đủ điều kiện, dọn gói thừa, rồi ghi lại tiến độ còn nợ. Gọi khi đang giữ mu, trên goroutine của
// run: lúc này không có lượt tải nào đang ghi vào thư mục bị dọn.
func (u *upgrader) settle(ctx context.Context) {
	u.commitTrial(ctx)
	if u.purge && !u.program.OnTrial() && !u.progress.installing() {
		u.purge = false
		// Không đặt đích thì giữ phần đã tải, để dùng tiếp khi phiên bản được chạy lại.
		if keep := u.progress.target().GetVersion(); keep != "" {
			if u.progress.Schedule == nil { // Đã chạy bản này, đã lỗi, hoặc không được hạ.
				keep = ""
			}
			if err := u.program.disk.keepDownloads(keep); err != nil {
				u.log.WarnContext(ctx, "chưa dọn được gói đã tải", "err", err)
			}
		}
	}
	if u.unsaved {
		u.put(ctx, u.progress)
	}
}

// commitTrial chốt ngăn đang chạy thử (mục 8.4, bốn điều đầu): đúng phiên bản vừa cài, có HelloResult (mở được phiên thì đã đọc
// được danh tính và hàng đợi), và đã báo áp một đích nhận trong lúc chạy thử. Điều cuối bỏ qua khi server không nhận báo cáo
// nâng cấp, vì server đó không gửi đích. Gọi khi đang giữ mu.
//
// TODO(ticket 12): thêm điều 5, ở trong phiên đủ 10 phút, cùng phần quay về bản cũ.
func (u *upgrader) commitTrial(ctx context.Context) {
	task := u.progress.Task
	switch {
	case !u.program.OnTrial() || !u.greeted || (u.accepts && !u.reported):
		return
	case task != nil && task.Version != u.program.Version.String():
		return // Gói dán nhầm số: bộ khởi động phải quay về, không được chốt.
	}
	// Bộ khởi động bỏ mã trước, Agent xoá việc sau: mất điện ở giữa thì newUpgrader xoá nốt.
	if err := u.program.commit(); err != nil {
		u.log.WarnContext(ctx, "chưa chốt được ngăn mới", "err", err)
		return
	}
	u.log.InfoContext(ctx, "đã chốt bản mới", "version", u.program.Version.String(), "slot", u.program.Slot())
	u.cfg.content.trialKept(ctx)
	next := u.progress
	next.Task, next.Schedule = nil, nil
	next, notices := next.decide(u.program.Version, false, u.clock.Now(), u.random)
	u.purge = true
	u.put(ctx, next)
	for _, status := range notices {
		u.announce(status)
	}
}

// refused hẹn giờ hỏi lại sau một lần không được phép. Gọi khi đang giữ mu.
func (u *upgrader) refused() {
	u.askAt = u.clock.Now().Add(askAgainAfter[min(u.refusals, len(askAgainAfter)-1)])
	u.refusals++
}

// tell báo một tin. Server trả lời là xong, dù proceed luôn sai với loại tin này.
func (u *upgrader) tell(ctx context.Context, move upgradeMove) {
	answer := u.ask(ctx, move.link, move.status)
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.link != move.link {
		return // Phiên đã đổi: opened đã xếp lại các tin còn phải báo.
	}
	if answer == answerNone {
		u.refused()
		return
	}
	u.askNow()
	u.notices = slices.DeleteFunc(u.notices, func(status *uplinkv1.UpgradeStatus) bool { return status == move.status })
}

// askDownload xin tải. Được phép thì ghi trạng thái xuống đĩa; vòng sau của run bắt đầu tải.
func (u *upgrader) askDownload(ctx context.Context, move upgradeMove) {
	answer := u.ask(ctx, move.link, move.status)
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.job != move.job {
		return // Đích hay phiên đã đổi trong lúc chờ.
	}
	if answer != answerProceed {
		u.notPermitted(ctx, answer)
		return
	}
	s := u.progress.Schedule
	if u.begin(ctx, u.progress.moved(s.Version, s.RetryAt, uplinkv1.UpgradeState_UPGRADE_STATE_DOWNLOADING)) {
		u.askNow()
		u.permitted = true
	}
}

// notPermitted ghi một lần xin không được. Server từ chối thì nó đã ghi "Đang chờ", nên Agent cũng nhớ như vậy; không có trả
// lời thì không biết server đã ghi gì, giữ nguyên. Gọi khi đang giữ mu và đang có lịch.
func (u *upgrader) notPermitted(ctx context.Context, answer string) {
	u.refused()
	s := u.progress.Schedule
	if answer == answerRefused && u.progress.Task.about(s.Version, s.RetryAt) {
		u.put(ctx, u.progress.moved(s.Version, s.RetryAt, uplinkv1.UpgradeState_UPGRADE_STATE_WAITING))
	}
}

// download tải gói tới khi xong, hỏng hẳn, hoặc việc bị bỏ (mục 8.3 bước 1 đến 3). Mạng và Gateway hỏng thì thử lại mãi: các lỗi
// đó không bao giờ thành FAILED.
func (u *upgrader) download(ctx context.Context, move upgradeMove) {
	work, stop := context.WithCancel(ctx)
	defer stop()
	u.mu.Lock()
	if u.job != move.job {
		u.mu.Unlock()
		return
	}
	u.stopWork = stop
	target := u.progress.target()
	u.mu.Unlock()

	request, err := u.request(work, target)
	failure := uplinkv1.UpgradeFailure_UPGRADE_FAILURE_STORAGE
	var got FetchedPackage
	for wait := downloadRetryBase; err == nil; {
		got, err = u.fetch(work, request)
		if work.Err() != nil {
			break
		}
		u.event(UpgradeEvent{Version: target.GetVersion(), State: move.status.GetState(), Downloaded: got.Downloaded, Resumed: got.Resumed, Err: err})
		if err == nil {
			break
		}
		if errors.Is(err, ErrPackageInvalid) {
			failure = uplinkv1.UpgradeFailure_UPGRADE_FAILURE_PACKAGE_INVALID
			break
		}
		if storageError(err) {
			break
		}
		if got.Downloaded > 0 {
			wait = downloadRetryBase // Gateway vẫn sống: chờ lại từ bước đầu.
		}
		pause := jittered(wait, u.random())
		if unavailable, ok := errors.AsType[*PackageUnavailableError](err); ok && unavailable.RetryAfter > 0 {
			pause = unavailable.RetryAfter // Server đang xếp lượt: chờ đúng số nó bảo, không nhân đôi.
		} else {
			wait = min(2*wait, downloadRetryCap)
		}
		u.log.WarnContext(ctx, "chưa tải được bản cập nhật, sẽ tải tiếp", "version", target.GetVersion(), "wait", pause, "err", err)
		err = nil
		select {
		case <-work.Done():
		case <-u.clock.After(pause):
		}
	}

	u.mu.Lock()
	defer u.mu.Unlock()
	u.stopWork = nil
	if u.job != move.job || work.Err() != nil {
		return // Phiên đóng, đích đổi hoặc Agent đang dừng; phần đã tải còn trên đĩa.
	}
	if err != nil {
		u.fail(ctx, failure, err)
		return
	}
	u.ready, u.readyAt = &got.Package, u.clock.Now()
}

// fetch chạy một lượt tải, bằng FetchPackage hoặc hàm thay của bài thử.
func (u *upgrader) fetch(ctx context.Context, request PackageRequest) (FetchedPackage, error) {
	if u.support.fetch != nil {
		return u.support.fetch(ctx, u.cfg, u.id, request)
	}
	return FetchPackage(ctx, u.cfg, u.id, request)
}

// request dựng yêu cầu tải gói của target. Trả lỗi khi phiên bản sai khuôn, điều parseAgentVersion đã loại.
func (u *upgrader) request(ctx context.Context, target *uplinkv1.AgentVersionV1) (PackageRequest, error) {
	version, err := packagecontract.ParseVersion(target.GetVersion())
	if err != nil {
		return PackageRequest{}, err
	}
	return PackageRequest{
		Kind: packagecontract.KindAgent, Version: version,
		ContentID: target.GetManifestSha256(), // Server giao đúng nội dung này; gói khác cùng số bị từ chối.
		Keys:      u.support.Keys,
		Dir:       u.program.disk.downloadDir(target.GetVersion()), // Riêng cho từng phiên bản, giữ qua các lần khởi động.
		Admit: func(missing int64, manifest packagecontract.Manifest) error {
			return u.admit(ctx, missing, manifest)
		},
	}, nil
}

// admit kiểm chỗ trống trước khi tải tệp đầu tiên: phần chưa tải, cộng ngăn trống, cộng phần hàng đợi gửi còn có thể lớn thêm.
//
// Tham số:
//   - missing:  số byte còn phải tải.
//   - manifest: gói đã kiểm chữ ký số.
//
// Trả errNoSpace khi thiếu chỗ; lỗi khi không đo được chỗ trống hay hàng đợi.
func (u *upgrader) admit(ctx context.Context, missing int64, manifest packagecontract.Manifest) error {
	usage, err := u.st.QueueUsage(ctx)
	if err != nil {
		return err
	}
	freeBytes := u.support.FreeBytes
	if freeBytes == nil {
		freeBytes = diskFreeBytes
	}
	free, err := freeBytes(u.program.disk.dir)
	if err != nil {
		return err
	}
	need := missing + manifest.ContentSize() + max(0, usage.LimitBytes-usage.PayloadBytes)
	if free < need {
		return fmt.Errorf("%w: cần %d byte, còn %d byte", errNoSpace, need, free)
	}
	return nil
}

// diskFreeBytes trả số byte tiến trình thường còn ghi được ở hệ tệp chứa dir. Trả lỗi khi không hỏi được.
func diskFreeBytes(dir string) (int64, error) {
	var stat unix.Statfs_t
	if err := unix.Statfs(dir, &stat); err != nil {
		return 0, &fs.PathError{Op: "statfs", Path: dir, Err: err}
	}
	block := uint64(stat.Bsize) // #nosec G115 -- cỡ khối do kernel trả luôn dương
	if block != 0 && stat.Bavail > math.MaxInt64/block {
		return math.MaxInt64, nil // Hệ tệp ảo báo "vô hạn".
	}
	return int64(stat.Bavail * block), nil // #nosec G115 -- vừa so với MaxInt64
}

// storageError cho biết một lượt tải hỏng vì đĩa của Máy chứ không vì mạng.
func storageError(err error) bool {
	if _, network := errors.AsType[*PackageUnavailableError](err); network {
		return false // Lỗi mạng cũng có thể bọc lỗi của hệ điều hành.
	}
	_, path := errors.AsType[*fs.PathError](err)
	_, link := errors.AsType[*os.LinkError](err)
	return path || link || errors.Is(err, errNoSpace)
}

// askInstall xin cài, rồi cài và chuyển ngăn (mục 8.3 bước 4, 5). Từ lúc được phép thì làm tới cùng, không xét policy nữa.
//
// Trả ErrRestartToUpgrade khi đã chuyển ngăn; lỗi của UpgradeSupport.Step; nil khi chưa cài được, run xét tiếp.
func (u *upgrader) askInstall(ctx context.Context, move upgradeMove) error {
	answer := u.ask(ctx, move.link, move.status)
	// Giờ tường, không phải giờ đơn điệu: giờ đơn điệu của Linux đứng yên trong lúc Máy ngủ.
	granted := u.clock.Now().Round(0)
	u.mu.Lock()
	if u.job != move.job {
		u.mu.Unlock()
		return nil
	}
	if answer != answerProceed {
		u.notPermitted(ctx, answer)
		u.mu.Unlock()
		return nil
	}
	s, pkg := *u.progress.Schedule, *u.ready
	next := u.progress.moved(s.Version, s.RetryAt, uplinkv1.UpgradeState_UPGRADE_STATE_RESTARTING)
	next.Task.InstallAttempts++
	next.Task.TrialID = newTrialID()
	begun := u.begin(ctx, next)
	u.mu.Unlock()
	if !begun {
		return nil
	}
	if err := u.step(UpgradePermitted); err != nil {
		return err
	}
	if err := u.program.install(u.program.disk.downloadDir(s.Version), pkg); err != nil {
		u.mu.Lock()
		defer u.mu.Unlock()
		u.fail(ctx, uplinkv1.UpgradeFailure_UPGRADE_FAILURE_INSTALL, err)
		u.reconsider(ctx)
		return nil
	}
	if err := u.step(UpgradeInstalled); err != nil {
		return err
	}
	if age := u.clock.Now().Round(0).Sub(granted); age < 0 || age > installPermit {
		// Giờ lùi thì không biết đã qua bao lâu: coi như hết hạn.
		u.log.WarnContext(ctx, "giấy phép cài đã hết hạn, hỏi lại server", "version", s.Version, "age", age)
		u.mu.Lock()
		defer u.mu.Unlock()
		expired := u.progress.moved(s.Version, s.RetryAt, uplinkv1.UpgradeState_UPGRADE_STATE_DOWNLOADING)
		expired.Task.InstallAttempts-- // Lần này không phải cài dở.
		u.put(ctx, expired)
		u.reconsider(ctx)
		return nil
	}
	if err := u.program.switchSlot(next.Task.TrialID); err != nil {
		u.mu.Lock()
		defer u.mu.Unlock()
		u.fail(ctx, uplinkv1.UpgradeFailure_UPGRADE_FAILURE_INSTALL, err)
		u.reconsider(ctx)
		return nil
	}
	return ErrRestartToUpgrade
}

// reconsider xét lại nội dung sau một lần cài không thành: trong lúc cài, nội dung mới chỉ được cất đi. Gọi khi đang giữ mu.
func (u *upgrader) reconsider(ctx context.Context) {
	u.restart()
	u.purge = true
	next, notices := u.progress.decide(u.program.Version, u.program.OnTrial(), u.clock.Now(), u.random)
	u.put(ctx, next)
	for _, status := range notices {
		u.announce(status)
	}
}

// step gọi UpgradeSupport.Step nếu có và trả lỗi của nó.
func (u *upgrader) step(at UpgradeStep) error {
	if u.support.Step == nil {
		return nil
	}
	return u.support.Step(at)
}
