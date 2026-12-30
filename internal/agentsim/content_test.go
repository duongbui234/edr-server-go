package agentsim

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract/packagetest"
)

// contentLab là một Máy nhận bộ nhận diện trong giờ giả của synctest: sổ, đĩa và contentAgent thật, còn server, lượt tải và Hold
// thì bài thử đóng vai.
type contentLab struct {
	t         *testing.T
	path      string // Tệp trạng thái, giữ qua các lần khởi động lại.
	publisher *packagetest.Publisher
	packages  map[contentRef]labPackage
	agentID   string        // Danh tính đang dùng; đổi nó rồi bật lại là đăng ký lại.
	jitter    time.Duration // jitter_seconds của mọi nội dung.
	loadTime  time.Duration // Công cụ quét nạp một gói trong bao lâu.
	free      int64         // Số byte trống mà Máy báo.
	trial     bool          // Bật Agent khi bản mới đang chạy thử.
	watch     *trialWatch   // Bên canh lần chạy thử thật, thay cho trial; nil thì theo trial.
	step      func(ContentStep) error
	faults    chan ContentEngineFault
	// write thay cách ghi tệp của sổ; nil thì ghi thẳng, không chờ xuống đĩa thật.
	write func(d *contentDisk, name string, data []byte) error

	st    *State
	agent *contentAgent
	stop  context.CancelCauseFunc
	done  chan error // Kết quả của contentAgent.run.

	mu     sync.Mutex // Giữ phần dưới: các goroutine của Agent ghi, bài thử đọc.
	began  time.Time
	asleep time.Duration // Tổng thời gian Máy đã ngủ hay đồng hồ đã nhảy: chỉ Wall thấy.
	link   *contentLink  // Phiên đang mở; nil khi mất mạng.
	allow  func(*uplinkv1.ContentLoadRequest) bool
	silent bool          // Server không trả lời.
	delay  time.Duration // Trả lời chậm chừng này.
	fetch  func(context.Context, PackageRequest) (FetchedPackage, error)
	asked  []string // Mọi lần xin nạp: "<giờ> <phiên bản> <dấu>", thêm "không còn bản nào" khi no_usable.
	runIDs [][]byte // run_id của từng lần xin.
	tries  []string // Mọi lượt tải: "<giờ> <phiên bản>".
	events []ContentEvent
	told   []*uplinkv1.ContentStatus // Mọi Status server đã nhận.
}

// labPackage là một gói lab đã ký.
type labPackage struct {
	header packagecontract.Header
	files  []packagetest.Content
}

// newContentLab dựng Máy chưa có bộ nhận diện nào, đang có mạng. Gọi trong synctest.
func newContentLab(t *testing.T) *contentLab {
	t.Helper()
	l := prepareContentLab(t)
	l.boot()
	return l
}

// prepareContentLab như newContentLab nhưng chưa bật Agent, để bài thử đặt thêm điều kiện.
func prepareContentLab(t *testing.T) *contentLab {
	t.Helper()
	l := &contentLab{
		t: t, path: filepath.Join(t.TempDir(), "agent.db"), publisher: packagetest.NewPublisher(t), packages: map[contentRef]labPackage{},
		agentID: "agent-1", loadTime: time.Second, free: math.MaxInt64, faults: make(chan ContentEngineFault), began: time.Now(),
	}
	t.Cleanup(func() {
		if l.stop != nil {
			l.shutdown()
		}
	})
	return l
}

// boot bật Agent từ đĩa rồi mở phiên.
func (l *contentLab) boot() {
	l.t.Helper()
	l.bootOffline()
	l.online()
}

// bootOffline bật Agent từ đĩa, chưa có phiên.
func (l *contentLab) bootOffline() {
	l.t.Helper()
	st, err := OpenState(l.t.Context(), l.path)
	require.NoError(l.t, err)
	skipSync(l.t, st)
	cfg := Config{Log: slog.New(slog.DiscardHandler), Random: half, trial: l.watch, Content: &ContentSupport{
		Keys: l.publisher.Keys(l.t), LoadTime: l.loadTime, Step: l.step, EngineFaults: l.faults,
		FreeBytes: func(string) (int64, error) { return l.free, nil },
		Wall: func() time.Time {
			l.mu.Lock()
			defer l.mu.Unlock()
			return time.Now().Round(0).Add(l.asleep)
		},
		OnContent: func(e ContentEvent) {
			l.mu.Lock()
			l.events = append(l.events, e)
			l.mu.Unlock()
		},
		fetch: func(ctx context.Context, _ Config, _ Identity, req PackageRequest) (FetchedPackage, error) {
			l.mu.Lock()
			l.tries = append(l.tries, fmt.Sprintf("%s %s", l.elapsed(), req.Version))
			fetch := l.fetch
			l.mu.Unlock()
			if fetch == nil {
				fetch = l.deliver
			}
			return fetch(ctx, req)
		},
		adjustDisk: func(d *contentDisk) {
			d.writeFile = func(name string, data []byte) error {
				if l.write != nil {
					return l.write(d, name, data)
				}
				return d.root.WriteFile(name, data, 0o600)
			}
		},
	}}
	if cfg.trial == nil && l.trial {
		// Một bên canh không ai chạy: ngăn chưa chốt, và bài thử tự gọi trialKept khi cần.
		cfg.trial = newTrialWatch(&Program{active: activeSlot{TrialID: "lần-1"}}, cfg)
	}
	agent, err := newContentAgent(l.t.Context(), cfg, Identity{AgentID: l.agentID}, st)
	require.NoError(l.t, err)
	ctx, stop := context.WithCancelCause(l.t.Context())
	l.st, l.agent, l.stop, l.done = st, agent, stop, make(chan error, 1)
	done := l.done
	go func() { done <- agent.run(ctx) }()
	go l.report(ctx, agent)
	synctest.Wait()
}

// report đóng vai Hold: gửi Status ngay khi có tin mới và mỗi phút, và server Ack ngay.
func (l *contentLab) report(ctx context.Context, agent *contentAgent) {
	for {
		l.mu.Lock()
		connected := l.link != nil
		l.mu.Unlock()
		if connected && !agent.silent() {
			sent := agent.status()
			l.mu.Lock()
			l.told = append(l.told, sent)
			l.mu.Unlock()
			agent.acked(ctx, sent)
		}
		select {
		case <-ctx.Done():
			return
		case <-agent.changes():
		case <-time.After(holdStatusEvery):
		}
	}
}

// ended chờ Agent dừng rồi đóng mọi thứ nó mở. Trả kết quả của run.
func (l *contentLab) ended() error {
	l.t.Helper()
	err := <-l.done
	l.offline()
	l.stop(ErrProgramDied) // Không ghi dấu dừng sạch thay Agent.
	l.stop = nil
	synctest.Wait()
	l.agent.close()
	require.NoError(l.t, l.st.Close())
	return err
}

// shutdown dừng Agent như khi Máy tắt bình thường.
func (l *contentLab) shutdown() {
	l.t.Helper()
	l.stop(nil)
	require.NoError(l.t, l.ended())
}

// kill giết Agent, như Windows sập hay mất điện.
func (l *contentLab) kill() {
	l.t.Helper()
	l.stop(ErrProgramDied)
	require.NoError(l.t, l.ended())
}

// crashed chờ gói lab làm Agent chết, rồi bật lại.
func (l *contentLab) crashed() {
	l.t.Helper()
	require.ErrorIs(l.t, l.ended(), ErrContentCrashed)
	l.boot()
}

// online mở một phiên với server trả lời được lần xin nạp.
func (l *contentLab) online() { l.open(true) }

// open mở một phiên; accepts là HelloResult.accepts_content_load.
func (l *contentLab) open(accepts bool) {
	link := newContentLink(nil)
	link.frames = func(f *uplinkv1.AgentFrame) error { l.receive(link, f.GetContentLoadRequest()); return nil }
	l.mu.Lock()
	l.link = link
	l.mu.Unlock()
	l.agent.sessionOpened(link, &uplinkv1.HelloResult{AcceptsContentLoad: accepts})
	signal(l.agent.news) // Hold gửi Status ngay khi mở phiên.
	synctest.Wait()
}

// offline đóng phiên đang mở, nếu có.
func (l *contentLab) offline() {
	l.mu.Lock()
	link := l.link
	l.link = nil
	l.mu.Unlock()
	if link == nil {
		return
	}
	link.close()
	l.agent.sessionClosed(link)
	synctest.Wait()
}

// receive đóng vai server: ghi lần xin rồi trả lời theo allow, silent và delay.
func (l *contentLab) receive(link *contentLink, request *uplinkv1.ContentLoadRequest) {
	l.mu.Lock()
	defer l.mu.Unlock()
	line := fmt.Sprintf("%s %s %d", l.elapsed(), request.GetVersion(), request.GetMark())
	if request.GetNoUsable() {
		line += " không còn bản nào"
	}
	l.asked = append(l.asked, line)
	l.runIDs = append(l.runIDs, request.GetRunId())
	if l.silent {
		return
	}
	answer := &uplinkv1.ContentLoadAnswer{Seq: request.GetSeq(), Proceed: l.allow == nil || l.allow(request)}
	if l.delay == 0 {
		link.answer(answer)
		return
	}
	time.AfterFunc(l.delay, func() { link.answer(answer) })
}

// elapsed trả thời gian từ lúc bắt đầu bài thử, tròn giây.
func (l *contentLab) elapsed() time.Duration { return time.Since(l.began).Truncate(time.Second) }

// serve đổi điều kiện giữa lúc Agent đang chạy.
func (l *contentLab) serve(change func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	change()
}

// sleep cho Máy ngủ d: giờ tường chạy tiếp, giờ đơn điệu đứng yên.
func (l *contentLab) sleep(d time.Duration) { l.serve(func() { l.asleep += d }) }

// after để giờ giả trôi d.
func (l *contentLab) after(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

// taken trả nội dung của list rồi xoá nó.
func taken[T any](l *contentLab, list *[]T) []T {
	synctest.Wait()
	l.mu.Lock()
	defer l.mu.Unlock()
	out := *list
	*list = nil
	return out
}

// requests trả các lần xin nạp từ lần gọi trước.
func (l *contentLab) requests() []string { return taken(l, &l.asked) }

// fetches trả các lượt tải từ lần gọi trước.
func (l *contentLab) fetches() []string { return taken(l, &l.tries) }

// failures trả các lần lỗi từ lần gọi trước, dạng "<phiên bản> <lý do>".
func (l *contentLab) failures() []string {
	var out []string
	for _, e := range taken(l, &l.events) {
		if e.Action == ContentFailed {
			out = append(out, e.Version+" "+strings.ToUpper(enumWord(e.Failure, "CONTENT_FAILURE_")))
		}
	}
	return out
}

// lastStatus trả phần bộ nhận diện của Status gần nhất mà server đã nhận.
func (l *contentLab) lastStatus() *uplinkv1.ContentStatus {
	l.t.Helper()
	synctest.Wait()
	l.mu.Lock()
	defer l.mu.Unlock()
	require.NotEmpty(l.t, l.told)
	return l.told[len(l.told)-1]
}

// ledger đọc sổ trên đĩa, như một Agent sắp khởi động.
func (l *contentLab) ledger() contentLedger {
	l.t.Helper()
	synctest.Wait()
	disk, err := viewContentDisk(l.path)
	require.NoError(l.t, err)
	defer disk.close()
	ledger, err := disk.load()
	require.NoError(l.t, err)
	return ledger
}

// running trả phiên bản của R trong sổ trên đĩa.
func (l *contentLab) running() string {
	l.t.Helper()
	return l.ledger().runningRef().Version
}

// held trả phiên bản của các gói còn trên đĩa, theo thứ tự.
func (l *contentLab) held() []string {
	l.t.Helper()
	synctest.Wait()
	entries, err := os.ReadDir(l.path + contentDirSuffix)
	require.NoError(l.t, err)
	var out []string
	for _, entry := range entries {
		if entry.IsDir() {
			version, _, _ := strings.Cut(entry.Name(), "-")
			out = append(out, version)
		}
	}
	return out
}

// publish ký một gói lab. Các tệp thêm vào sau behavior.json; hai gói cùng phiên bản khác behavior là hai gói khác nhau.
func (l *contentLab) publish(version, behavior string, files ...packagetest.Content) contentRef {
	l.t.Helper()
	number, err := packagecontract.ParseVersion(version)
	require.NoError(l.t, err)
	files = append([]packagetest.Content{behaviorContent(fmt.Sprintf(`{"behavior":%q}`, behavior)), {Name: "base.dat", Data: []byte("mẫu chung")}}, files...)
	manifest := agentPackage()
	manifest.Kind, manifest.Version = packagecontract.KindContent, number
	header := l.publisher.Sign(l.t, manifest, packagecontract.KindContent, files...)
	id := header.ContentID()
	ref := contentRef{Version: version, ID: fmt.Sprintf("%x", id)}
	l.packages[ref] = labPackage{header: header, files: files}
	return ref
}

// deliver là một lượt tải thành công: kiểm chỗ trống, rồi đặt các tệp còn thiếu vào thư mục.
func (l *contentLab) deliver(_ context.Context, req PackageRequest) (FetchedPackage, error) {
	pkg, ok := l.packages[contentRef{Version: req.Version.String(), ID: fmt.Sprintf("%x", req.ContentID)}]
	if !ok {
		return FetchedPackage{}, ErrPackageNotFound
	}
	checked, err := pkg.header.Verify(req.Keys)
	if err != nil {
		return FetchedPackage{}, err
	}
	got := FetchedPackage{Package: checked}
	if err := os.MkdirAll(req.Dir, 0o700); err != nil {
		return got, err
	}
	if err := req.Admit(checked.Manifest.ContentSize(), checked.Manifest); err != nil {
		return got, err
	}
	for _, file := range pkg.files {
		if _, err := os.Stat(filepath.Join(req.Dir, file.Name)); err == nil {
			continue
		}
		got.Files++
		got.Downloaded += int64(len(file.Data))
		if err := os.WriteFile(filepath.Join(req.Dir, file.Name), file.Data, 0o600); err != nil {
			return got, err
		}
	}
	data, err := pkg.header.Encode()
	if err != nil {
		return got, err
	}
	return got, os.WriteFile(filepath.Join(req.Dir, packagecontract.ManifestFileName), data, 0o600)
}

// assign giao ref theo dấu mark cùng các lệnh rút, qua đúng hàm mà mục policy dùng. ref rỗng là không giao bản nào.
func (l *contentLab) assign(ref contentRef, mark int64, withdrawals ...contentWithdrawal) {
	l.t.Helper()
	var target uplinkv1.ContentTargetV1
	require.NoError(l.t, proto.Unmarshal(targetOf(l.t, ref, mark, withdrawals...), &target))
	target.JitterSeconds = uint32(l.jitter / time.Second)
	content, err := proto.Marshal(&target)
	require.NoError(l.t, err)
	require.NoError(l.t, l.agent.store(l.t.Context(), content, func() error { return nil }))
	synctest.Wait()
}

// uses giao ref và chờ Máy chạy nó. Gói phải là loại nạp được.
func (l *contentLab) uses(ref contentRef, mark int64) {
	l.t.Helper()
	l.assign(ref, mark)
	l.after(l.loadTime)
	require.Equal(l.t, ref, l.ledger().runningRef())
	l.requests()
	l.fetches()
	l.failures()
}

// refuseAll làm server từ chối mọi lần xin.
func (l *contentLab) refuseAll() {
	l.serve(func() { l.allow = func(*uplinkv1.ContentLoadRequest) bool { return false } })
}

// Máy chưa có bản nào nhận nội dung, tải, xin phép đúng một lần rồi nạp; bản sau thay bản trước mà vẫn giữ bản trước để về, còn
// bản trước nữa rời đĩa (mục 24.3, 24.4).
func TestContentIsLoadedAfterAskingOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		first, second, third := l.publish("1.0.0", "ok"), l.publish("1.1.0", "ok"), l.publish("1.2.0", "ok")
		require.Empty(t, l.lastStatus().GetLoadedVersion())
		require.Nil(t, l.agent.digest(), "chưa có nội dung thì khai chuỗi băm rỗng để server gửi")

		l.assign(first, 100)
		require.Equal(t, []string{"0s 1.0.0 100 không còn bản nào"}, l.requests())
		require.Equal(t, first, l.ledger().Loading.contentRef, "ghi sổ trước khi bảo công cụ quét nạp")
		l.after(l.loadTime)
		require.Equal(t, "1.0.0", l.lastStatus().GetLoadedVersion(), "báo ngay, không chờ hết phút")
		require.Equal(t, int64(100), l.lastStatus().GetActedMark())
		require.NotNil(t, l.agent.digest())

		l.after(time.Hour)
		l.assign(second, 200)
		require.Equal(t, []string{"1h0m1s 1.1.0 200"}, l.requests())
		require.Equal(t, "1.0.0", l.running(), "bản cũ chạy tới khi công cụ quét nhận bản mới")
		l.after(l.loadTime)
		require.Equal(t, "1.1.0", l.running())
		require.Equal(t, []string{"1.0.0", "1.1.0"}, l.held())

		l.uses(third, 300)
		require.Equal(t, []string{"1.1.0", "1.2.0"}, l.held(), "chỉ giữ bản đang chạy và bản trước")
		l.after(24 * time.Hour)
		require.Empty(t, l.requests(), "đã ở bản được giao thì không hỏi gì nữa")
	})
}

// Từ chối và không trả lời đều là chưa được phép: hỏi lại sau 1, 2 rồi mỗi 5 phút, và hỏi ngay khi có phiên hay nội dung mới
// (mục 24.4 bước 2). Server cũ không hiểu câu hỏi thì Agent không tải gì.
func TestContentAsksAgainWhenNotPermitted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		ref := l.publish("1.0.0", "ok")
		l.refuseAll()
		l.assign(ref, 100)
		l.after(13 * time.Minute)
		require.Equal(t, []string{"0s 1.0.0 100 không còn bản nào", "1m0s 1.0.0 100 không còn bản nào",
			"3m0s 1.0.0 100 không còn bản nào", "8m0s 1.0.0 100 không còn bản nào", "13m0s 1.0.0 100 không còn bản nào"}, l.requests())
		require.Len(t, l.fetches(), 1, "gói đã trọn trên đĩa thì không tải lại")
		l.assign(ref, 200)
		require.Len(t, l.requests(), 1, "dấu mới thì hỏi ngay")
		l.offline()
		l.after(time.Hour)
		require.Empty(t, l.requests(), "mất mạng thì không có ai để hỏi")
		l.serve(func() { l.allow, l.silent = nil, true })
		l.online()
		require.Len(t, l.requests(), 1, "phiên mới thì hỏi ngay")
		l.after(89 * time.Second)
		require.Empty(t, l.requests())
		l.after(time.Second)
		require.Len(t, l.requests(), 1, "30 giây chờ trả lời, rồi một phút")

		l.offline()
		next := l.publish("1.1.0", "ok")
		l.open(false)
		l.assign(next, 300)
		l.after(time.Hour)
		require.Empty(t, l.requests())
		require.Empty(t, l.fetches())
	})
}

// Giờ bắt đầu tải trải trong jitter_seconds; 0 là ngay. Máy ngủ qua giờ hẹn thì chọn giờ mới (ca 77).
func TestContentDownloadIsSpread(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		l.uses(l.publish("1.0.0", "ok"), 100)
		l.jitter = 5 * time.Minute
		began := l.elapsed()
		l.assign(l.publish("1.1.0", "ok"), 200)
		l.after(149 * time.Second)
		require.Empty(t, l.fetches())
		l.after(time.Second)
		require.Equal(t, []string{fmt.Sprintf("%s 1.1.0", began+150*time.Second)}, l.fetches(), "số ngẫu nhiên là 0,5 nên bắt đầu ở giữa khoảng")

		l.assign(l.publish("1.2.0", "ok"), 300)
		l.sleep(8 * time.Hour)
		l.after(time.Minute)
		require.Empty(t, l.fetches(), "ngủ dậy thì không tải ngay")
		l.after(150 * time.Second)
		require.Len(t, l.fetches(), 1)
	})
}

// Mạng hỏng và gói chưa có trên Gateway không bao giờ thành lần lỗi: Agent thử tiếp mãi, chờ đúng số server bảo khi có.
func TestContentDownloadKeepsTrying(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		l.serve(func() {
			l.fetch = func(context.Context, PackageRequest) (FetchedPackage, error) {
				return FetchedPackage{}, ErrPackageNotFound
			}
		})
		l.assign(l.publish("1.0.0", "ok"), 100)
		l.after(24 * time.Hour)
		require.Greater(t, len(l.fetches()), 280, "chờ dài nhất 5 phút giữa hai lượt")
		require.Empty(t, l.failures())
		l.serve(func() {
			l.fetch = func(context.Context, PackageRequest) (FetchedPackage, error) {
				return FetchedPackage{}, &PackageUnavailableError{RetryAfter: 40 * time.Second, Err: errors.New("bận")}
			}
		})
		l.after(10 * time.Minute)
		l.fetches()
		l.after(2 * time.Minute)
		require.Len(t, l.fetches(), 3)
		l.serve(func() { l.fetch = nil })
		l.after(41 * time.Second)
		require.Equal(t, "1.0.0", l.running())
	})
}

// Hết chỗ và gói kiểm không qua được báo ngay dù chưa xin nạp lần nào; mỗi giờ thử lại một lần, và chưa báo xong thì chưa nạp gì
// (ca 54, Đ31).
func TestContentDownloadFailuresAreReported(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		l.uses(l.publish("1.0.0", "ok"), 100)
		l.free = 0
		next := l.publish("1.1.0", "ok")
		l.assign(next, 200)
		require.Equal(t, []string{"1.1.0 STORAGE"}, l.failures())
		require.Equal(t, uplinkv1.ContentFailure_CONTENT_FAILURE_STORAGE, l.lastStatus().GetFailure())
		require.Contains(t, string(l.lastStatus().GetDetail()), "đĩa không đủ chỗ")
		require.Equal(t, "1.0.0", l.lastStatus().GetLoadedVersion())
		l.after(24 * time.Hour)
		require.Len(t, l.fetches(), 25, "một lượt mỗi giờ")
		require.Empty(t, l.requests())
		require.Equal(t, []string{"1.0.0"}, l.held(), "phần tải dở không nằm lại chiếm chỗ")

		l.offline()
		l.serve(func() {
			l.fetch = func(context.Context, PackageRequest) (FetchedPackage, error) {
				return FetchedPackage{}, fmt.Errorf("%w: sai chữ ký số", ErrPackageInvalid)
			}
		})
		l.online()
		l.after(time.Hour)
		require.Contains(t, l.failures(), "1.1.0 PACKAGE_INVALID")

		l.free = math.MaxInt64
		l.serve(func() { l.fetch = nil })
		l.after(time.Hour + l.loadTime)
		require.Equal(t, "1.1.0", l.running())
		require.Zero(t, l.lastStatus().GetFailure(), "được phép nạp thì xoá lần lỗi")
	})
}

// Bản mới đổi 2 trong 100 tệp thì chỉ 2 tệp đi qua mạng; tải đứt giữa chừng hay Gateway bị giết thì tải tiếp, và bản đang chạy
// không bị đụng tới (ca 33). Chạy với Gateway giả và FetchPackage thật.
func TestContentDownloadsOnlyChangedFiles(t *testing.T) {
	g := newPackageGateway(t)
	files := func(changed string) []packagetest.Content {
		var out []packagetest.Content
		for i := range 100 {
			data := strings.Repeat(fmt.Sprintf("mẫu %03d ", i), 1000)
			if changed != "" && (i == 7 || i == 42) {
				data += changed
			}
			out = append(out, packagetest.Content{Name: fmt.Sprintf("defs-%03d.dat", i), Data: []byte(data)})
		}
		return out
	}
	store := func(version packagecontract.Version, files []packagetest.Content) contentRef {
		manifest := agentPackage()
		manifest.Kind, manifest.Version = packagecontract.KindContent, version
		header, _ := g.publisher.Publish(t, g.store, manifest, files...)
		id := header.ContentID()
		return contentRef{Version: version.String(), ID: fmt.Sprintf("%x", id)}
	}
	old, next := store(packagecontract.Version{1, 0, 0}, files("")), store(packagecontract.Version{1, 1, 0}, files("đổi"))
	st, err := OpenState(t.Context(), filepath.Join(t.TempDir(), "agent.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, st.Close()) })
	var downloads []ContentEvent
	cfg := g.cfg
	cfg.Content = &ContentSupport{Keys: g.publisher.Keys(t), OnContent: func(e ContentEvent) { downloads = append(downloads, e) }}
	c, err := newContentAgent(t.Context(), cfg, Identity{}, st)
	require.NoError(t, err)
	t.Cleanup(c.close)

	require.NoError(t, c.fetchAll(t.Context(), old))
	require.Equal(t, 100, downloads[0].Files)
	c.ledger.Running = &contentSet{contentRef: old}
	downloads = nil
	g.asked()
	var broken bool
	g.intercept = func(w http.ResponseWriter, r *http.Request, _ int) bool {
		if broken || !strings.HasSuffix(r.URL.Path, "defs-042.dat") {
			return false
		}
		broken = true
		w.Header().Set("Content-Length", "11000")
		_, err := w.Write(files("đổi")[42].Data[:500])
		if err := errors.Join(err, http.NewResponseController(w).Flush()); err != nil {
			t.Error(err)
		}
		panic(http.ErrAbortHandler)
	}
	require.NoError(t, c.fetchAll(t.Context(), next))
	require.Len(t, downloads, 2, "một lượt đứt, một lượt tải tiếp")
	require.Equal(t, 2, downloads[0].Files)
	require.Error(t, downloads[0].Err)
	require.Equal(t, 1, downloads[1].Files)
	require.Equal(t, int64(500), downloads[1].Resumed)
	require.Equal(t, int64(len(files("đổi")[7].Data)+len(files("đổi")[42].Data)), downloads[0].Downloaded+downloads[1].Downloaded)
	for _, ref := range []contentRef{old, next} {
		require.True(t, c.disk.ready(ref, cfg.Content.Keys), ref.Version)
	}

	// Chép chứ không dùng chung tệp: hỏng một tệp của bản mới thì bản cũ còn nguyên.
	require.NoError(t, os.WriteFile(filepath.Join(c.disk.setDir(next), "defs-000.dat"), []byte("hỏng"), 0o600))
	require.False(t, c.disk.ready(next, cfg.Content.Keys))
	require.True(t, c.disk.ready(old, cfg.Content.Keys))
}

// Công cụ quét từ chối hoặc treo quá 10 phút: Máy vẫn chạy bản cũ, sổ hết "lần nạp đang làm", báo ENGINE, và không thử lại bản đó
// cho tới khi có dấu mới. Nâng cấp Agent không bị chặn (ca 110).
func TestContentEngineFailureKeepsTheRunningSet(t *testing.T) {
	for behavior, wait := range map[string]time.Duration{"engine": 0, "hang": loadLimit} {
		t.Run(behavior, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := newContentLab(t)
				l.uses(l.publish("1.0.0", "ok"), 100)
				l.after(time.Hour)
				l.assign(l.publish("1.1.0", behavior), 200)
				if wait > 0 {
					require.False(t, l.agent.claimRestart(), "đang nạp thì chưa được khởi động lại")
					l.after(wait - time.Second)
					require.Empty(t, l.failures())
					require.Equal(t, "1.0.0", l.lastStatus().GetLoadedVersion())
					l.after(time.Second)
				}
				require.Equal(t, []string{"1.1.0 ENGINE"}, l.failures())
				require.Nil(t, l.ledger().Loading)
				require.Equal(t, "1.0.0", l.running())
				require.True(t, l.agent.claimRestart(), "nâng cấp Agent chạy được ngay")
				l.agent.releaseRestart()
				require.Len(t, l.requests(), 1)
				l.after(24 * time.Hour)
				require.Empty(t, l.requests())
				l.assign(slices.Collect(refsOf(l, "1.1.0"))[0], 300)
				require.Len(t, l.requests(), 1, "dấu mới thì được thử lại")
			})
		})
	}
}

// refsOf duyệt các gói lab có phiên bản version.
func refsOf(l *contentLab, version string) func(func(contentRef) bool) {
	return func(yield func(contentRef) bool) {
		for ref := range l.packages {
			if ref.Version == version && !yield(ref) {
				return
			}
		}
	}
}

// Bản làm Agent chết ngay khi nạp, hoặc ít phút sau khi nạp, bị thôi dùng sau đúng ba lần chết; lần nào cũng xin lại với run_id
// mới mà không tải lại, và Status đầu tiên sau khi bật lại đã nói số lần chết (ca 63, 83, 104).
func TestContentThatKillsTheAgentIsLeftAfterThreeDeaths(t *testing.T) {
	t.Run("chết lúc đang nạp", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			l := newContentLab(t)
			l.uses(l.publish("1.0.0", "ok"), 100)
			taken(l, &l.runIDs)
			l.assign(l.publish("1.1.0", "crash"), 200)
			for range 3 {
				require.Equal(t, "1.0.0", l.ledger().runningRef().Version)
				l.crashed()
			}
			l.after(24 * time.Hour)
			require.Len(t, l.requests(), 3)
			ids := taken(l, &l.runIDs)
			require.NotEqual(t, ids[0], ids[1])
			require.NotEqual(t, ids[1], ids[2])
			require.Len(t, l.fetches(), 1, "gói còn trên đĩa thì chỉ băm lại")
			require.Equal(t, []string{"1.1.0 CRASH"}, l.failures())
			require.Equal(t, uplinkv1.ContentFailure_CONTENT_FAILURE_CRASH, l.lastStatus().GetFailure())
			require.Equal(t, int64(200), l.lastStatus().GetFailedMark())
			require.Equal(t, "1.0.0", l.lastStatus().GetLoadedVersion())
		})
	})
	for _, behavior := range []string{"early_crash", "late_crash"} {
		t.Run(behavior, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := newContentLab(t)
				l.uses(l.publish("1.0.0", "ok"), 100)
				l.uses(l.publish("1.1.0", behavior), 200)
				for deaths := range uint32(2) {
					l.crashed()
					require.Equal(t, "1.1.0", l.lastStatus().GetLoadedVersion(), "bật lại thì chạy tiếp bản đó")
					require.Equal(t, deaths+1, l.lastStatus().GetCrashes())
				}
				l.crashed()
				require.Equal(t, "1.0.0", l.lastStatus().GetLoadedVersion())
				require.Zero(t, l.lastStatus().GetCrashes())
				require.Equal(t, "1.1.0", l.lastStatus().GetFailedVersion())
				require.Equal(t, []string{"1.1.0 CRASH"}, l.failures())
				l.after(24 * time.Hour)
				require.Empty(t, l.requests(), "bản đã làm Máy chết ba lần thì không thử lại khi còn bản dùng được")
			})
		})
	}
	t.Run("crash_once", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			l := newContentLab(t)
			l.uses(l.publish("1.0.0", "ok"), 100)
			l.uses(l.publish("1.1.0", "crash_once"), 200)
			l.crashed()
			l.after(9 * time.Hour)
			require.Equal(t, "1.1.0", l.lastStatus().GetLoadedVersion())
			require.Zero(t, l.lastStatus().GetCrashes(), "chạy yên đủ 8 giờ thì xoá")
			require.True(t, l.ledger().Running.Trusted)
		})
	})
}

// Máy chết đúng lúc có người bấm Tạm dừng hoặc Bỏ (ca 104, Đ36): đang nạp dở thì lần xin sau bị từ chối và Máy ở bản cũ; đã đổi
// rồi thì Tạm dừng để yên nó ở bản mới, còn Bỏ thì nối lại là rời.
func TestDeathWhileSomeoneStopsTheRelease(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		l.uses(l.publish("1.0.0", "ok"), 100)
		bad := l.publish("1.1.0", "crash")
		l.assign(bad, 200)
		l.refuseAll()
		l.crashed()
		l.after(time.Hour)
		require.Greater(t, len(l.requests()), 2)
		require.Equal(t, "1.0.0", l.running())
		require.Zero(t, l.lastStatus().GetCrashes(), "lần chết thuộc về bản đang nạp, không phải bản đang chạy")

		l.serve(func() { l.allow = nil })
		l.uses(l.publish("1.2.0", "early_crash"), 300)
		l.crashed()
		l.assign(contentRef{}, 300)
		l.after(20 * time.Second)
		require.Equal(t, "1.2.0", l.running(), "tạm dừng không rút bản đã chạy")
		l.assign(contentRef{}, 400, contentWithdrawal{Above: "1.0.0", Mark: 400})
		require.Equal(t, "1.0.0", l.running())
	})
}

// Mất điện giữa hai lần ghi bất kỳ: bật lại luôn mở được một bộ nhận diện đủ tệp, từ lúc Máy có bản đầu tiên (ca 63).
func TestPowerCutBetweenAnyTwoWritesLeavesAUsableSet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := prepareContentLab(t)
		type image struct {
			dir  string
			must bool // Máy đã từng nạp xong một bản.
		}
		var (
			images []image
			loaded bool
		)
		l.write = func(d *contentDisk, name string, data []byte) error {
			dir := filepath.Join(t.TempDir(), "agent.db")
			if err := os.CopyFS(dir+contentDirSuffix, os.DirFS(d.dir)); err != nil {
				return err
			}
			images = append(images, image{dir: dir, must: loaded})
			return d.root.WriteFile(name, data, 0o600)
		}
		l.boot()
		first := l.publish("1.0.0", "ok")
		l.uses(first, 100)
		loaded = true
		l.uses(l.publish("1.1.0", "ok"), 200)
		l.uses(l.publish("1.2.0", "early_crash"), 300)
		l.crashed()
		l.assign(first, 400, contentWithdrawal{Above: "1.0.0", Mark: 400})
		l.after(l.loadTime)
		l.uses(l.publish("1.3.0", "ok"), 500)
		l.shutdown()
		require.Greater(t, len(images), 15)
		for i, image := range images {
			rebooted := &contentLab{t: t, path: image.dir, publisher: l.publisher, packages: l.packages, agentID: l.agentID, free: math.MaxInt64}
			rebooted.bootOffline()
			ref := rebooted.agent.opened
			require.Equal(t, rebooted.ledger().runningRef(), ref, "lần ghi %d", i)
			if ref != (contentRef{}) {
				require.True(t, rebooted.agent.disk.ready(ref, l.publisher.Keys(t)), "lần ghi %d", i)
			}
			require.False(t, image.must && ref == contentRef{}, "lần ghi %d: Máy mất bộ nhận diện", i)
			rebooted.kill()
		}
	})
}

// Cách chết nào cũng đếm như nhau: mất điện, công cụ quét tự chết khi Agent còn sống. Tắt mở bình thường bao nhiêu lần cũng không
// đếm, kể cả ngay sau khi vừa đổi bản (ca 63, 83, 119).
func TestOnlySuddenDeathsAreCounted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		old, next := l.publish("1.0.0", "ok"), l.publish("1.1.0", "ok")
		l.uses(old, 100)
		// Bản trước đã bị rút: mất bản mới lúc này là mất hết.
		l.assign(next, 300, contentWithdrawal{Above: "0.9.0", Mark: 200})
		l.after(l.loadTime + 10*time.Second)
		for range 10 {
			require.Equal(t, "1.1.0", l.running())
			l.shutdown()
			l.boot()
			l.after(10 * time.Second)
		}
		require.Zero(t, l.lastStatus().GetCrashes())

		next = l.publish("1.2.0", "ok")
		l.uses(next, 400)
		l.after(5 * time.Minute)
		l.kill()
		l.boot()
		require.Equal(t, uint32(1), l.lastStatus().GetCrashes())
		before := l.ledger().RunID
		l.after(20 * time.Minute)
		l.faults <- ContentEngineDied
		require.Equal(t, uint32(2), l.lastStatus().GetCrashes(), "công cụ quét tự chết, Agent vẫn chạy")
		require.NotEqual(t, before, l.ledger().RunID)
		l.after(20 * time.Minute)
		l.faults <- ContentEngineDied
		require.Equal(t, "1.1.0", l.lastStatus().GetLoadedVersion())
		require.Equal(t, []string{"1.2.0 CRASH"}, l.failures())
	})
}

// Được bảo dừng thì ghi dấu dừng sạch trước: công cụ quét bị Windows dừng trước Agent vài giây không phải là một lần chết (ca 134).
func TestStopIsMarkedBeforeTheEngineStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		l.uses(l.publish("1.0.0", "ok"), 100)
		for range 3 {
			l.agent.requestStop(t.Context())
			require.Equal(t, stoppedClean, l.ledger().Stop)
			l.agent.engineFault(t.Context(), ContentEngineDied)
			l.shutdown()
			l.boot()
		}
		require.Zero(t, l.lastStatus().GetCrashes())
		require.Equal(t, "1.0.0", l.running())
	})
}

// Tin được là chạy yên tổng cộng 8 giờ: cộng qua các lần tắt bình thường, không tính lúc Máy ngủ, không theo đồng hồ của Máy
// (ca 121).
func TestContentIsTrustedAfterEightQuietHours(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		l.uses(l.publish("1.0.0", "ok"), 100)
		for range 2 {
			l.after(150 * time.Minute)
			l.sleep(10 * time.Hour) // Cũng là đồng hồ Máy nhảy: giờ tường đi, Agent không chạy thêm phút nào.
			l.shutdown()
			l.boot()
		}
		l.after(179 * time.Minute)
		require.False(t, l.ledger().Running.Trusted)
		l.after(2 * time.Minute)
		require.True(t, l.ledger().Running.Trusted)
		for range 3 {
			l.kill()
			l.boot()
		}
		require.Zero(t, l.lastStatus().GetCrashes())
		require.Equal(t, "1.0.0", l.running())

		l.uses(l.publish("1.1.0", "ok"), 200)
		for range 2 {
			l.kill()
			l.boot()
		}
		l.after(7 * time.Hour)
		l.kill()
		l.boot()
		require.Equal(t, []string{"1.1.0 CRASH"}, l.failures())
		require.Equal(t, "1.0.0", l.running())
	})
}

// Bấm Quay lại: Máy về bản trước đang có trên đĩa ngay, không cần mạng, không cần chỗ trống, không cần gói trên Gateway (ca 127).
func TestWithdrawnContentIsLeftWithoutTheNetwork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		old, bad := l.publish("1.0.0", "ok"), l.publish("1.1.0", "ok")
		l.uses(old, 100)
		l.uses(bad, 200)
		l.free, l.fetch = 0, func(context.Context, PackageRequest) (FetchedPackage, error) {
			return FetchedPackage{}, ErrPackageNotFound
		}
		l.assign(old, 300, contentWithdrawal{Above: "1.0.0", Mark: 300})
		require.Equal(t, "1.0.0", l.running())
		require.Equal(t, int64(300), l.lastStatus().GetActedMark(), "server thấy Máy đã làm theo quyết định mới")
		require.Empty(t, l.requests(), "về bản trước thì không hỏi ai")
		require.Empty(t, l.fetches())
		require.Equal(t, []string{"1.0.0"}, l.held(), "bản xấu rời đĩa")

		// Mạng mất ngay sau khi nhận lệnh, đích là một bản khác chưa có trên đĩa: vẫn rời bản xấu ngay.
		other := l.publish("0.9.0", "ok")
		l.serve(func() { l.fetch, l.free = nil, math.MaxInt64 })
		l.uses(l.publish("1.2.0", "ok"), 400)
		l.assign(other, 500, contentWithdrawal{Above: "1.0.0", Mark: 500})
		l.offline()
		require.Equal(t, "1.0.0", l.running())
	})
}

// Bản vừa quay lại cũng làm chết Máy: không tự về bản đã bị rút, chạy không có bộ nhận diện, và xin lại bản được giao với
// no_usable; được thử lại mà chết một lần nữa là thôi ngay (ca 87). Bản đầu tiên của Máy cũng vậy.
func TestNoContentIsLeftToRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		first, second := l.publish("1.0.0", "early_crash"), l.publish("1.1.0", "ok")
		l.serve(func() { l.loadTime = 0 })
		l.assign(first, 100)
		l.after(time.Second)
		l.crashed()
		l.uses(second, 200)
		l.assign(first, 300, contentWithdrawal{Above: "1.0.0", Mark: 300})
		require.Equal(t, "1.0.0", l.running())
		l.requests()
		l.crashed()
		l.serve(func() { l.allow = func(*uplinkv1.ContentLoadRequest) bool { return false } })
		l.crashed()
		require.Empty(t, l.lastStatus().GetLoadedVersion())
		require.Equal(t, uplinkv1.ContentFailure_CONTENT_FAILURE_CRASH, l.lastStatus().GetFailure())
		l.after(time.Minute)
		asked := l.requests()
		require.NotEmpty(t, asked)
		for _, line := range asked {
			require.Contains(t, line, "1.0.0 300 không còn bản nào")
		}

		l.serve(func() { l.allow = nil }) // Server cho thử lại sau 24 giờ.
		l.after(5*time.Minute + time.Second)
		require.Equal(t, "1.0.0", l.running())
		l.refuseAll()
		l.crashed()
		require.Empty(t, l.lastStatus().GetLoadedVersion(), "chết thêm một lần là thôi ngay")
	})
}

// Bản đã làm Máy chết ba lần: dấu mới thì báo CRASH lại chứ không thử; gói khác cùng phiên bản thì thử (ca 106). Quyết định cũ quay
// lại sau khi khôi phục database không đưa Máy về bản đã rời (ca 94).
func TestCrashedContentIsNotTriedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		l.uses(l.publish("1.0.0", "ok"), 100)
		bad := l.publish("1.1.0", "crash")
		l.assign(bad, 200)
		for range 3 {
			l.crashed()
		}
		l.requests()
		l.failures()
		l.assign(bad, 300)
		require.Equal(t, []string{"1.1.0 CRASH"}, l.failures())
		require.Equal(t, int64(300), l.lastStatus().GetFailedMark())
		l.after(time.Hour)
		require.Empty(t, l.requests())

		fixed := l.publish("1.1.0", "ok")
		l.uses(fixed, 400)

		l.assign(contentRef{}, 500, contentWithdrawal{Above: "1.0.0", Mark: 500})
		require.Equal(t, "1.0.0", l.running())
		l.assign(fixed, 400) // Database quay về lúc chưa có lệnh rút: Máy còn nhớ.
		l.after(time.Hour)
		require.Equal(t, "1.0.0", l.running())
		require.Empty(t, l.requests())
	})
}

// Bản đang chạy và bản trước đều bị rút, bản được giao từng làm Máy chết ba lần: Agent nói no_usable nên server còn cho thử lại,
// thay vì từ chối mãi (ca 138).
func TestMachineWithOnlyWithdrawnContentSaysSo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		bad := l.publish("0.9.0", "crash")
		l.assign(bad, 50)
		l.crashed()
		l.crashed()
		// Máy chưa có bản nào khác nên xin lại ngay bản đó; server chỉ cho 24 giờ một lần.
		l.serve(func() { l.allow = func(r *uplinkv1.ContentLoadRequest) bool { return r.GetVersion() != "0.9.0" } })
		l.crashed()
		l.uses(l.publish("1.0.0", "ok"), 100)
		l.uses(l.publish("1.1.0", "ok"), 200)
		l.assign(bad, 300, contentWithdrawal{Above: "0.9.0", Mark: 300})
		require.Equal(t, "1.1.0", l.running(), "không có bản nào tốt hơn thì vẫn dùng bản đang có")
		require.Equal(t, []string{fmt.Sprintf("%s 0.9.0 300 không còn bản nào", l.elapsed())}, l.requests())
	})
}

// Giấy phép sống 10 phút tính cả lúc Máy ngủ; hạn nạp thì không tính lúc ngủ (ca 133).
func TestSleepingMachineAsksAgainBeforeLoading(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := prepareContentLab(t)
		var steps []ContentStep
		sleepAt := ContentPermitted
		l.step = func(at ContentStep) error {
			steps = append(steps, at)
			if at == sleepAt {
				sleepAt = ""
				l.sleep(8 * time.Hour)
			}
			return nil
		}
		l.boot()
		l.assign(l.publish("1.0.0", "ok"), 100)
		require.Equal(t, []ContentStep{ContentPermitted, ContentPermitted, ContentLoading}, steps, "mở máy ra thì xin lại rồi mới nạp")
		require.Len(t, l.requests(), 2)
		l.after(l.loadTime)
		require.Equal(t, "1.0.0", l.running())

		steps, sleepAt = nil, ContentLoading
		l.after(time.Hour)
		l.assign(l.publish("1.1.0", "ok"), 200)
		l.after(l.loadTime)
		require.Equal(t, "1.1.0", l.running(), "gập máy giữa lúc nạp thì mở ra nạp nốt")
		require.Empty(t, l.failures())
		require.Len(t, l.requests(), 1)
	})
}

// Nội dung đổi giữa lúc công cụ quét đang nạp thì không có tin nào nhắc lại, nên nạp xong Agent tự xét lại (ca 105, 123).
func TestDecisionChangedWhileLoading(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(l *contentLab, loading contentRef)
		want   string // Bản đang chạy sau cùng.
		loads  int    // Số lần được phép nạp, kể cả lần đang nạp dở.
	}{
		"giao bản khác": {func(l *contentLab, _ contentRef) { l.assign(l.publish("1.2.0", "ok"), 300) }, "1.2.0", 2},
		"rút bản đang nạp": {func(l *contentLab, _ contentRef) {
			l.assign(contentRef{}, 300, contentWithdrawal{Above: "1.0.0", Mark: 300})
		}, "1.0.0", 1},
		"bỏ rồi phát hành lại đúng bản đó": {func(l *contentLab, loading contentRef) {
			l.assign(contentRef{}, 300, contentWithdrawal{Above: "1.0.0", Mark: 300})
			l.assign(loading, 400, contentWithdrawal{Above: "1.0.0", Mark: 300})
		}, "1.1.0", 1},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := newContentLab(t)
				l.uses(l.publish("1.0.0", "ok"), 100)
				l.agent.support.LoadTime = time.Minute
				loading := l.publish("1.1.0", "ok")
				l.assign(loading, 200)
				l.after(30 * time.Second)
				tc.change(l, loading)
				require.Equal(t, "1.0.0", l.running(), "đang nạp thì chưa làm gì")
				l.after(2 * time.Minute)
				require.Equal(t, tc.want, l.running())
				require.Len(t, l.requests(), tc.loads)
				require.Empty(t, l.failures())
			})
		})
	}
}

// Câu trả lời của quyết định cũ không cho phép quyết định mới: đang chờ trả lời mà nội dung đổi thì phải xin lại.
func TestLateAnswerDoesNotPermitTheNewDecision(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		l.serve(func() { l.delay = 5 * time.Second })
		ref := l.publish("1.0.0", "ok")
		l.assign(ref, 100)
		l.after(2 * time.Second)
		l.assign(ref, 200)
		l.after(3 * time.Second)
		require.Nil(t, l.ledger().Loading)
		l.after(5*time.Second + l.loadTime)
		require.Equal(t, []string{"0s 1.0.0 100 không còn bản nào", "5s 1.0.0 200 không còn bản nào"}, l.requests())
		require.Equal(t, int64(200), l.lastStatus().GetActedMark())
	})
}

// Máy tắt bình thường 12 lần đúng lúc đang nạp: không lần nào bị tính là chết, run_id không đổi nên server vẫn cho phép (ca 115).
func TestShutdownWhileLoadingChangesNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		l.uses(l.publish("1.0.0", "ok"), 100)
		taken(l, &l.runIDs)
		l.loadTime = time.Minute
		l.shutdown()
		l.boot()
		l.assign(l.publish("1.1.0", "ok"), 200)
		for range 12 {
			require.NotNil(t, l.ledger().Loading)
			l.shutdown()
			require.Nil(t, l.ledger().Loading)
			l.boot()
		}
		ids := taken(l, &l.runIDs)
		require.Len(t, ids, 13)
		require.Len(t, slices.CompactFunc(ids, slices.Equal[[]byte]), 1)
		require.Len(t, l.fetches(), 1)
		l.after(time.Minute)
		require.Equal(t, "1.1.0", l.running())
		require.Zero(t, l.lastStatus().GetCrashes())
	})
}

// Máy có đĩa về trạng thái cũ mỗi lần bật thì lần nào cũng xin với cùng run_id, nên server thấy một quãng chạy chứ không phải tám
// lần chết lặng (ca 86).
func TestMachineWithARevertingDiskAsksWithTheSameRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		l.shutdown()
		image := os.DirFS(l.path + contentDirSuffix)
		saved := t.TempDir()
		require.NoError(t, os.CopyFS(saved, image))
		ref := l.publish("1.0.0", "ok")
		for range 8 {
			require.NoError(t, os.RemoveAll(l.path+contentDirSuffix))
			require.NoError(t, os.CopyFS(l.path+contentDirSuffix, os.DirFS(saved)))
			l.boot()
			l.assign(ref, 100)
			l.after(5 * time.Minute)
			require.Equal(t, "1.0.0", l.running())
			l.kill()
		}
		ids := taken(l, &l.runIDs)
		require.Len(t, ids, 8)
		require.Len(t, slices.CompactFunc(ids, slices.Equal[[]byte]), 1)
		l.stop = nil
	})
}

// Đang chạy thử bản Agent mới thì chỉ nhận nội dung: không đổi bộ nhận diện, không đếm lần chết nào, kể cả khi bộ khởi động đã
// quay về ngăn cũ. Bản Agent được giữ thì làm tiếp (ca 64, 83, 134).
func TestContentStandsStillWhileTheAgentIsOnTrial(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		l.uses(l.publish("1.0.0", "ok"), 100)
		l.shutdown()
		l.trial = true
		for range 3 {
			l.boot()
			l.after(5 * time.Minute)
			l.faults <- ContentEngineDied
			l.kill()
		}
		l.boot()
		require.Zero(t, l.lastStatus().GetCrashes())
		l.assign(l.publish("1.1.0", "ok"), 200)
		l.after(time.Hour)
		require.Empty(t, l.requests())
		require.Empty(t, l.fetches())
		l.kill()
		l.trial = false // Bộ khởi động đã quay về ngăn cũ: lần chết vừa rồi thuộc về bản Agent mới.
		l.refuseAll()
		l.boot()
		require.Zero(t, l.lastStatus().GetCrashes())
		l.shutdown()

		l.trial = true
		l.serve(func() { l.allow = nil })
		l.boot()
		l.requests()
		l.agent.trialKept(t.Context())
		require.Equal(t, stopRunning, l.ledger().Stop)
		l.after(l.loadTime)
		require.Equal(t, "1.1.0", l.running())
		l.trial = false
	})
}

// Bộ nhận diện vừa đổi chưa chạy yên đủ thời gian chạy thử, hoặc đang nạp, thì chưa khởi động lại để nâng cấp Agent; đã nhường
// thì chưa nạp gì cho tới khi bên nâng cấp thôi (ca 64, 94).
func TestAgentUpgradeWaitsForFreshContent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		require.True(t, l.agent.claimRestart(), "chưa có bộ nhận diện thì không có gì phải đợi")
		l.agent.releaseRestart()
		l.assign(l.publish("1.0.0", "ok"), 100)
		require.False(t, l.agent.claimRestart())
		l.after(l.loadTime + 20*time.Second)
		require.False(t, l.agent.claimRestart())
		l.shutdown()
		l.boot()
		require.False(t, l.agent.claimRestart(), "tắt mở máy không làm bản vừa nạp thành cũ")
		l.after(defaultTrialPeriod - time.Minute)
		require.False(t, l.agent.claimRestart(), "chưa chạy yên đủ thời gian chạy thử")
		l.after(2 * time.Minute)
		require.True(t, l.agent.claimRestart(), "không phải đợi đủ 8 giờ")
		l.requests()
		l.assign(l.publish("1.1.0", "ok"), 200)
		l.after(time.Hour)
		require.Empty(t, l.requests())
		l.agent.releaseRestart()
		l.after(l.loadTime)
		require.Equal(t, "1.1.0", l.running())
	})
}

// Đăng ký lại với cùng server thì giữ nguyên sổ; với server có CA gốc khác thì xoá dấu nhưng giữ bộ nhận diện (ca 108).
func TestReenrolledMachineKeepsItsContent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		l.shutdown()
		same, other := [][]byte{[]byte("CA trung gian"), []byte("CA gốc")}, [][]byte{[]byte("CA gốc khác")}
		require.NoError(t, recordContentServer(l.path, "agent-2", same))
		l.agentID = "agent-2"
		l.boot()
		l.uses(l.publish("1.0.0", "ok"), 100)
		l.uses(l.publish("1.1.0", "ok"), 200)

		require.NoError(t, recordContentServer(l.path, "agent-3", same))
		require.Equal(t, int64(200), l.ledger().SeenMark, "lệnh đăng ký chạy khi Agent còn sống: không được đụng vào sổ")
		l.shutdown()
		l.agentID = "agent-3"
		l.boot()
		l.assign(contentRef{}, 250) // Bản đó đang bị tạm dừng nên không được giao nữa.
		l.after(time.Hour)
		require.Equal(t, "1.1.0", l.lastStatus().GetLoadedVersion())
		require.Equal(t, int64(200), l.lastStatus().GetActedMark())
		require.Equal(t, int64(250), l.lastStatus().GetSeenMark())

		l.shutdown()
		require.NoError(t, recordContentServer(l.path, "agent-4", other))
		l.agentID = "agent-4"
		l.boot()
		require.Equal(t, "1.1.0", l.lastStatus().GetLoadedVersion())
		require.Zero(t, l.lastStatus().GetActedMark())
		require.Zero(t, l.lastStatus().GetSeenMark())
		require.Nil(t, l.agent.digest(), "server mới gửi lại nội dung từ đầu")
	})
}

// Các gói silent làm Máy im lặng sau khi báo hoặc trước khi kịp báo, còn quarantine:N báo số tệp đã cách ly (mục 24.5).
func TestLabPackagesPlayTheirPart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		l.uses(l.publish("1.0.0", "quarantine:120"), 100)
		require.Equal(t, uint32(120), l.lastStatus().GetQuarantined())
		l.shutdown()
		l.boot()
		require.Equal(t, uint32(120), l.lastStatus().GetQuarantined(), "sống qua khởi động lại")
		l.uses(l.publish("1.1.0", "ok"), 200)
		require.Zero(t, l.lastStatus().GetQuarantined(), "chỉ nói về bản đang chạy")

		l.uses(l.publish("1.2.0", "silent"), 300)
		require.Equal(t, "1.2.0", l.lastStatus().GetLoadedVersion())
		require.True(t, l.agent.silent())
		l.shutdown()
		l.boot()
		require.True(t, l.agent.silent(), "bật lại vẫn im")
	})
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		l.uses(l.publish("1.0.0", "silent_early"), 100)
		require.True(t, l.agent.silent())
		require.Empty(t, l.lastStatus().GetLoadedVersion(), "server chưa kịp biết")
	})
}

// Công cụ quét báo bộ nhận diện đang chạy bị hỏng, hoặc tệp của nó hỏng lúc bật lại: về bản trước ngay, không đếm tới ba.
func TestBrokenRunningContentIsLeftAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		l.uses(l.publish("1.0.0", "ok"), 100)
		l.uses(l.publish("1.1.0", "ok"), 200)
		l.faults <- ContentEngineRejects
		require.Equal(t, []string{"1.1.0 ENGINE"}, l.failures())
		require.Equal(t, "1.0.0", l.running())

		next := l.publish("1.2.0", "ok")
		l.uses(next, 300)
		l.shutdown()
		require.NoError(t, os.WriteFile(filepath.Join(l.path+contentDirSuffix, next.dir(), "base.dat"), []byte("hỏng"), 0o600))
		l.refuseAll()
		l.boot()
		require.Equal(t, []string{"1.2.0 ENGINE"}, l.failures())
		require.Equal(t, "1.0.0", l.running())
	})
}

// Đĩa hết sạch chỗ đúng lúc nhận lệnh rút: xoá tệp chừa chỗ là đủ để ghi sổ và rời bản xấu; có chỗ lại thì tệp đó được tạo lại
// (ca 136).
func TestFullDiskDoesNotKeepBadContent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := prepareContentLab(t)
		// Sổ, tệp tạm và tệp chừa chỗ được chiếm tối đa chừng này byte. Biến atomic vì goroutine của Agent đọc nó lúc ghi sổ.
		var room atomic.Int64
		room.Store(math.MaxInt64)
		used := func(d *contentDisk) (total int64) {
			for _, name := range []string{ledgerFile, reserveFile, PartialFile(ledgerFile), PartialFile(reserveFile)} {
				if info, err := d.root.Stat(name); err == nil {
					total += info.Size()
				}
			}
			return total
		}
		l.write = func(d *contentDisk, name string, data []byte) error {
			if used(d)+int64(len(data)) > room.Load() {
				return &fs.PathError{Op: "write", Path: name, Err: syscall.ENOSPC}
			}
			return d.root.WriteFile(name, data, 0o600)
		}
		l.boot()
		old := l.publish("1.0.0", "ok")
		l.uses(old, 100)
		l.uses(l.publish("1.1.0", "ok"), 200)
		room.Store(used(l.agent.disk)) // Tới từng byte.
		l.assign(contentRef{}, 300, contentWithdrawal{Above: "1.0.0", Mark: 300})
		require.Equal(t, "1.0.0", l.running())
		_, err := os.Stat(filepath.Join(l.path+contentDirSuffix, reserveFile))
		require.ErrorIs(t, err, fs.ErrNotExist)
		l.after(time.Hour)
		require.Equal(t, "1.0.0", l.lastStatus().GetLoadedVersion())
		room.Store(math.MaxInt64)
		l.after(contentTick)
		info, err := os.Stat(filepath.Join(l.path+contentDirSuffix, reserveFile))
		require.NoError(t, err)
		require.Equal(t, int64(reserveBytes), info.Size())
	})
}

// Đĩa lỗi hẳn: nội dung mới không được nhận, để mục policy báo STORAGE và server gửi lại; nạp xong mà chưa ghi được sổ thì ghi lại
// mỗi phút.
func TestUnwritableLedger(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := prepareContentLab(t)
		var broken atomic.Bool // Đĩa có đang lỗi không; goroutine của Agent đọc nó lúc ghi sổ.
		l.write = func(d *contentDisk, name string, data []byte) error {
			if broken.Load() {
				return &fs.PathError{Op: "write", Path: name, Err: syscall.EIO}
			}
			return d.root.WriteFile(name, data, 0o600)
		}
		l.boot()
		broken.Store(true)
		ref := l.publish("1.0.0", "ok")
		err := l.agent.store(t.Context(), targetOf(t, ref, 100), func() error { return nil })
		require.ErrorIs(t, err, syscall.EIO)
		require.NotErrorIs(t, err, errInvalidContent)
		require.Nil(t, l.agent.digest())
		require.ErrorIs(t, l.agent.store(t.Context(), []byte{0xff}, func() error { return nil }), errInvalidContent)

		broken.Store(false)
		l.assign(ref, 100)
		broken.Store(true)
		l.after(5 * time.Minute)
		require.Empty(t, l.lastStatus().GetLoadedVersion(), "chưa ghi được thì chưa nói là đã nạp")
		require.False(t, l.agent.claimRestart())
		broken.Store(false)
		l.after(contentTick)
		require.Equal(t, "1.0.0", l.lastStatus().GetLoadedVersion())
	})
}
