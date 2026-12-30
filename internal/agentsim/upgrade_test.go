package agentsim

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract/packagetest"
)

// upgradeLab là một Máy tự nâng cấp trong giờ giả của synctest: đĩa, bộ khởi động và upgrader thật, còn server và lượt tải
// thì bài thử đóng vai.
type upgradeLab struct {
	t         *testing.T
	path      string // Tệp trạng thái, giữ qua các lần khởi động lại.
	publisher *packagetest.Publisher
	jitter    uint32 // jitter_seconds của mọi đích.
	free      int64  // Số byte trống mà Máy báo.
	step      func(UpgradeStep) error
	body      string                   // behavior.json của mọi gói; rỗng là một bản chạy tốt.
	plays     programBehavior          // Vai của bản đang chạy thử; rỗng là chạy tốt.
	power     func() error             // upgradeDisk.power; nil thì đĩa ghi như thường.
	trial     time.Duration            // Config.TrialPeriod của các lần khởi động sau; 0 là mặc định.
	target    *uplinkv1.AgentVersionV1 // Nội dung server giao gần nhất.
	keepState bool                     // Dùng một tệp trạng thái cho mọi lần khởi động, khi bài thử không xét tệp đó.

	st      *State
	program *Program
	watch   *trialWatch // Bên canh lần chạy thử; nil khi ngăn đã chốt.
	up      *upgrader   // nil khi bản đang chạy treo hoặc tự tắt trước khi tới phần nâng cấp.
	link    *upgradeLink
	stop    context.CancelFunc
	done    chan error // Kết quả của upgrader.run.

	mu     sync.Mutex // Giữ phần dưới: goroutine của upgrader ghi, bài thử đọc.
	told   []string   // Mọi UpgradeReport tới lúc này: "<phút:giây từ lúc bắt đầu> <trạng thái> <phiên bản>".
	began  time.Time
	allow  func(*uplinkv1.UpgradeStatus) bool // Server có cho phép không; nil thì cho phép mọi lời xin.
	silent bool                               // Server không trả lời.
	delay  time.Duration                      // Trả lời chậm chừng này.
	fetch  func(context.Context, PackageRequest) (FetchedPackage, error)
	tries  []time.Duration // Lúc bắt đầu từng lượt tải.
}

// newUpgradeLab dựng Máy đang chạy 1.0.0. Gọi trong synctest.
func newUpgradeLab(t *testing.T) *upgradeLab {
	t.Helper()
	return newUpgradeLabAt(t, tempState(t))
}

// newUpgradeLabAt như newUpgradeLab, trên tệp trạng thái có sẵn ở path.
func newUpgradeLabAt(t *testing.T, path string) *upgradeLab {
	t.Helper()
	l := &upgradeLab{t: t, path: path, publisher: packagetest.NewPublisher(t), free: math.MaxInt64, began: time.Now()}
	l.boot()
	t.Cleanup(func() {
		if l.stop != nil {
			l.shutdown()
		}
	})
	return l
}

// boot khởi động Agent từ đĩa, chưa có phiên.
func (l *upgradeLab) boot() {
	l.t.Helper()
	require.NoError(l.t, l.tryBoot())
}

// tryBoot như boot, nhưng trả lỗi của bộ khởi động. Khi đó không có gì đang chạy.
func (l *upgradeLab) tryBoot() error {
	l.t.Helper()
	disk, err := openUpgradeDisk(l.path)
	require.NoError(l.t, err)
	disk.power = l.power
	program, err := startProgram(disk, version100)
	if err != nil {
		disk.close()
		return err
	}
	if l.st == nil {
		l.st, err = program.OpenState(l.t.Context(), l.path)
		require.NoError(l.t, err)
		skipSync(l.t, l.st)
	}
	ctx, cancel := context.WithCancel(l.t.Context())
	l.program, l.up, l.watch, l.stop, l.done = program, nil, nil, cancel, make(chan error, 1)
	cfg := Config{
		Log: slog.New(slog.DiscardHandler), Random: half, // Lịch mới nằm giữa khoảng rải, jitter của lần thử lại bằng 0.
		TrialPeriod: l.trial,
		Upgrade: &UpgradeSupport{
			Program: program, Keys: l.publisher.Keys(l.t), Step: l.step,
			FreeBytes: func(string) (int64, error) { return l.free, nil },
			fetch: func(ctx context.Context, _ Config, _ Identity, req PackageRequest) (FetchedPackage, error) {
				l.mu.Lock()
				l.tries = append(l.tries, time.Since(l.began))
				fetch := l.fetch
				l.mu.Unlock()
				if fetch == nil {
					fetch = l.deliver
				}
				return fetch(ctx, req)
			},
		},
	}
	done := l.done
	go func() { done <- program.supervise(ctx, cfg, l.play) }()
	synctest.Wait()
	return nil
}

// play thay Program.play: chạy phần nâng cấp, còn phiên thì bài thử đóng vai qua open và offline.
func (l *upgradeLab) play(ctx context.Context, cfg Config) error {
	l.watch = cfg.trial
	if l.program.OnTrial() {
		switch l.plays {
		case behaviorCrash:
			return ErrProgramDied
		case behaviorHang:
			<-ctx.Done()
			return nil
		}
	}
	cfg.trial.ready()
	l.up = newUpgrader(ctx, cfg, Identity{}, l.st)
	return l.up.run(ctx)
}

// shutdown đóng phiên và dừng Agent như khi Máy tắt bình thường.
func (l *upgradeLab) shutdown() {
	l.t.Helper()
	l.offline()
	l.stop()
	require.NoError(l.t, <-l.done)
	l.stop = nil
	require.NoError(l.t, l.program.Stop())
	l.closeState()
}

// kill dừng Agent như khi Máy mất điện: không có dấu dừng sạch.
func (l *upgradeLab) kill() {
	l.t.Helper()
	l.offline()
	l.stop()
	if err := <-l.done; err != nil {
		l.t.Logf("Agent dừng lúc mất điện: %v", err) // Mất điện lúc nào cũng được, nên kết quả nào cũng đúng.
	}
	l.stop = nil
	l.program.abandon()
	l.closeState()
}

// closeState đóng tệp trạng thái, trừ khi bài thử giữ nó.
func (l *upgradeLab) closeState() {
	l.t.Helper()
	if l.keepState {
		return
	}
	require.NoError(l.t, l.st.Close())
	l.st = nil
}

// reboot tắt rồi bật Máy.
func (l *upgradeLab) reboot() {
	l.t.Helper()
	l.shutdown()
	l.boot()
}

// restarted chờ Agent tự xin khởi động lại, rồi khởi động bản mới.
func (l *upgradeLab) restarted() {
	l.t.Helper()
	l.replaced(ErrRestartToUpgrade)
}

// rolledBack kiểm bộ khởi động vừa quay về bản cũ, rồi khởi động bản đó.
func (l *upgradeLab) rolledBack() {
	l.t.Helper()
	synctest.Wait()
	require.Len(l.t, l.done, 1, "chưa quay về bản cũ")
	l.replaced(ErrRolledBack)
	require.False(l.t, l.program.OnTrial())
}

// replaced chờ chương trình dừng vì want rồi khởi động chương trình của ngăn đang được trỏ tới, như RunPrograms.
func (l *upgradeLab) replaced(want error) {
	l.t.Helper()
	require.ErrorIs(l.t, <-l.done, want)
	l.done <- nil
	l.kill()
	l.boot()
}

// online mở một phiên với server nhận báo cáo nâng cấp. Trả việc mà Hello kể.
func (l *upgradeLab) online() *uplinkv1.UpgradeStatus {
	l.t.Helper()
	return l.open(true)
}

// open mở một phiên; accepts là HelloResult.accepts_upgrade_report.
func (l *upgradeLab) open(accepts bool) *uplinkv1.UpgradeStatus {
	l.t.Helper()
	hello := l.up.hello()
	link := newUpgradeLink(nil)
	link.frames = func(f *uplinkv1.AgentFrame) error { l.receive(link, f.GetUpgradeReport()); return nil }
	l.link = link
	l.watch.dialing()
	l.watch.reached()
	l.watch.entered(accepts) // OpenSession báo theo đúng thứ tự này.
	l.up.opened(link, &uplinkv1.HelloResult{AcceptsUpgradeReport: accepts})
	synctest.Wait()
	return hello
}

// refuse là một lần mở phiên hỏng. tcp cho biết có nối được TCP không; err là lý do.
func (l *upgradeLab) refuse(tcp bool, err error) {
	l.watch.dialing()
	if tcp {
		l.watch.reached()
	}
	l.watch.lost(err)
}

// refusing để server từ chối mọi lần mở phiên trong within, mỗi 30 giây một lần như lịch thử lại, tới khi chương trình bị dừng.
// Tham số tcp, err như refuse. Trả thời gian đã trôi.
func (l *upgradeLab) refusing(within time.Duration, tcp bool, err error) time.Duration {
	l.t.Helper()
	const every = 30 * time.Second
	var passed time.Duration
	for ; passed < within && len(l.done) == 0; passed += every {
		l.refuse(tcp, err)
		l.after(every)
	}
	return passed
}

// accepted giữ bản đang chạy thử trong một phiên bình thường tới khi nó được chốt.
func (l *upgradeLab) accepted() {
	l.t.Helper()
	l.online()
	require.NoError(l.t, l.resend())
	l.after(defaultTrialPeriod)
	require.False(l.t, l.program.OnTrial(), "đủ điều kiện mà chưa chốt")
	require.Nil(l.t, l.progress().Task)
}

// offline đóng phiên đang mở, nếu có.
func (l *upgradeLab) offline() {
	if l.link == nil {
		return
	}
	l.link.close()
	l.up.closed(l.link)
	l.watch.lost(errStreamEndedWithoutClose)
	l.link = nil
	synctest.Wait()
}

// receive đóng vai server: ghi báo cáo rồi trả lời theo allow, silent và delay.
func (l *upgradeLab) receive(link *upgradeLink, report *uplinkv1.UpgradeReport) {
	l.mu.Lock()
	defer l.mu.Unlock()
	status := report.GetStatus()
	line := fmt.Sprintf("%s %s", strings.ToLower(enumWord(status.GetState(), "UPGRADE_STATE_")), status.GetVersion())
	if status.GetFailure() != 0 {
		line += " " + strings.ToLower(enumWord(status.GetFailure(), "UPGRADE_FAILURE_"))
	}
	l.told = append(l.told, fmt.Sprintf("%s %s", time.Since(l.began).Truncate(time.Second), line))
	if l.silent {
		return
	}
	asks := status.GetState() == stateDownloading || status.GetState() == stateRestarting
	ack := &uplinkv1.UpgradeAck{Seq: report.GetSeq(), Proceed: asks && (l.allow == nil || l.allow(status))}
	if l.delay == 0 {
		link.ack(ack)
		return
	}
	time.AfterFunc(l.delay, func() { link.ack(ack) })
}

// serve đổi cách server trả lời, giữa lúc Agent đang chạy.
func (l *upgradeLab) serve(change func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	change()
}

// reports trả các báo cáo từ lần gọi trước.
func (l *upgradeLab) reports() []string {
	synctest.Wait()
	l.mu.Lock()
	defer l.mu.Unlock()
	told := l.told
	l.told = nil
	return told
}

// fetches trả lúc bắt đầu các lượt tải từ lần gọi trước.
func (l *upgradeLab) fetches() []time.Duration {
	synctest.Wait()
	l.mu.Lock()
	defer l.mu.Unlock()
	tries := l.tries
	l.tries = nil
	return tries
}

// after để giờ giả trôi d.
func (l *upgradeLab) after(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

// packageOf dựng gói lab của một phiên bản. Trả phần đầu đã ký và các tệp.
func (l *upgradeLab) packageOf(version packagecontract.Version) (packagecontract.Header, []packagetest.Content) {
	manifest := agentPackage()
	manifest.Version = version
	body := l.body
	if body == "" {
		body = `{"behavior":"ok"}`
	}
	files := []packagetest.Content{behaviorContent(body)}
	return l.publisher.Sign(l.t, manifest, packagecontract.KindAgent, files...), files
}

// deliver là một lượt tải thành công: kiểm chỗ trống rồi đặt đủ tệp vào thư mục.
func (l *upgradeLab) deliver(_ context.Context, req PackageRequest) (FetchedPackage, error) {
	header, files := l.packageOf(req.Version)
	pkg, err := header.Verify(req.Keys)
	if err != nil {
		return FetchedPackage{}, err
	}
	if err := req.Admit(pkg.Manifest.ContentSize(), pkg.Manifest); err != nil {
		return FetchedPackage{}, err
	}
	data, err := header.Encode()
	if err != nil {
		return FetchedPackage{}, err
	}
	if err := os.MkdirAll(req.Dir, 0o700); err != nil {
		return FetchedPackage{}, err
	}
	for _, file := range append(files, packagetest.Content{Name: packagecontract.ManifestFileName, Data: data}) {
		if err := os.WriteFile(filepath.Join(req.Dir, file.Name), file.Data, 0o600); err != nil {
			return FetchedPackage{}, err
		}
	}
	return FetchedPackage{Package: pkg, Downloaded: pkg.Manifest.ContentSize()}, nil
}

// assign giao đích qua policy như server gửi; change sửa thêm trường của nội dung.
func (l *upgradeLab) assign(version packagecontract.Version, change func(*uplinkv1.AgentVersionV1)) error {
	l.t.Helper()
	header, _ := l.packageOf(version)
	id := header.ContentID()
	target := &uplinkv1.AgentVersionV1{Version: version.String(), ManifestSha256: id[:], JitterSeconds: l.jitter, DecidedAtUnixMs: 1}
	if change != nil {
		change(target)
	}
	return l.policy(target)
}

// resend giao lại đích gần nhất, như server làm khi Hello khai chuỗi băm rỗng.
func (l *upgradeLab) resend() error {
	l.t.Helper()
	return l.policy(l.target)
}

// policy giao một nội dung bất kỳ của mục phiên bản Agent, rồi báo là đã áp.
func (l *upgradeLab) policy(target *uplinkv1.AgentVersionV1) error {
	l.t.Helper()
	l.target = target
	content, err := proto.Marshal(target)
	require.NoError(l.t, err)
	if err := l.up.store(l.t.Context(), content, func() error { return nil }); err != nil {
		synctest.Wait()
		return err
	}
	l.up.policyReported()
	synctest.Wait()
	return nil
}

// progress đọc tệp tiến độ trên đĩa.
func (l *upgradeLab) progress() upgradeProgress {
	l.t.Helper()
	return readUpgradeFile[upgradeProgress](l.t, l.path, progressFile)
}

// downloaded trả tên các phiên bản còn phần đã tải.
func (l *upgradeLab) downloaded() []string {
	l.t.Helper()
	entries, err := os.ReadDir(filepath.Join(l.path+upgradeDirSuffix, downloadsDir))
	if !os.IsNotExist(err) {
		require.NoError(l.t, err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// blockProgress làm mọi lần ghi tệp tiến độ lỗi như khi đĩa đầy; blocked = false thì đĩa ghi lại được.
func (l *upgradeLab) blockProgress(blocked bool) {
	l.t.Helper()
	partial := filepath.Join(l.path+upgradeDirSuffix, PartialFile(progressFile))
	if blocked {
		require.NoError(l.t, os.Mkdir(partial, 0o700)) // Một thư mục trùng tên tệp tạm.
		return
	}
	require.NoError(l.t, os.Remove(partial))
}

// Agent hỏi server trước khi tải và trước khi cài, rồi chạy bản mới từ ngăn kia. Bản mới chốt ngăn khi đã nhận và báo áp một
// đích và ở trong phiên đủ 10 phút, và không để lại gói hay việc dở nào.
func TestUpgradeAsksBeforeDownloadAndInstall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newUpgradeLab(t)
		l.jitter = 60
		require.Nil(t, l.online(), "Máy chưa nhận đích nào thì không có gì để kể")
		require.NoError(t, l.assign(version110, nil))
		require.Empty(t, l.reports(), "chưa tới giờ bắt đầu")

		l.after(30 * time.Second)
		require.Equal(t, []string{"30s downloading 1.1.0", "30s restarting 1.1.0"}, l.reports())
		restarting := l.progress().Task
		require.Equal(t, stateRestarting, restarting.State, "ghi xuống đĩa trước khi cài")
		require.Equal(t, 1, restarting.InstallAttempts)
		require.Equal(t, activeSlot{Slot: slotB, Previous: slotA, TrialID: restarting.TrialID}, readUpgradeFile[activeSlot](t, l.path, activeFile))

		l.restarted()
		require.Equal(t, version110, l.program.Version)
		require.Nil(t, l.up.digest(), "đang chạy thử thì khai chuỗi băm rỗng để server gửi lại đích")
		hello := l.online()
		require.Equal(t, stateRestarting, hello.GetState())
		require.NoError(t, l.assign(version110, nil))
		l.after(defaultTrialPeriod - time.Second)
		require.True(t, l.program.OnTrial(), "chưa đủ 10 phút trong phiên thì chưa chốt")
		l.after(time.Second)
		require.False(t, l.program.OnTrial())
		require.NotNil(t, l.up.digest())
		require.Nil(t, l.progress().Task)
		require.Empty(t, l.downloaded())
		l.after(24 * time.Hour)
		require.Empty(t, l.reports(), "đã ở đích thì không hỏi gì nữa")
	})
}

// Server không nhận báo cáo nâng cấp (Gateway hay Agent Management bản cũ): Agent giữ lịch mà không hỏi, không tải. Nối sang
// server mới thì làm tiếp. Bản vừa cài mà gặp server cũ thì được chốt mà không cần nhận đích, vì server đó không bao giờ gửi.
func TestOldServerNeverStartsAnUpgrade(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newUpgradeLab(t)
		l.open(false)
		require.NoError(t, l.assign(version110, nil))
		l.after(24 * time.Hour)
		require.Empty(t, l.reports())
		require.Empty(t, l.fetches())

		l.offline()
		l.online()
		l.restarted()
		l.open(false)
		l.after(defaultTrialPeriod)
		require.False(t, l.program.OnTrial())
	})
}

// Không có trả lời, trả lời muộn hơn 30 giây, và bị từ chối đều là chưa được phép: hỏi lại sau 1, 2, rồi mỗi 5 phút. Nội dung
// mới thì hỏi ngay.
func TestAgentAsksAgainWhenNotPermitted(t *testing.T) {
	// Lần hỏi đầu ở giây 0. Không có trả lời thì 30 giây sau mới biết, nên các lần sau trễ thêm 30 giây mỗi lần.
	silent := []string{"0s downloading 1.1.0", "1m30s downloading 1.1.0", "4m0s downloading 1.1.0", "9m30s downloading 1.1.0", "15m0s downloading 1.1.0"}
	refused := []string{"0s downloading 1.1.0", "1m0s downloading 1.1.0", "3m0s downloading 1.1.0", "8m0s downloading 1.1.0", "13m0s downloading 1.1.0"}
	for name, tc := range map[string]struct {
		server func(*upgradeLab)
		want   []string
	}{
		"không trả lời":    {server: func(l *upgradeLab) { l.silent = true }, want: silent},
		"trả lời quá muộn": {server: func(l *upgradeLab) { l.delay = 31 * time.Second }, want: silent},
		"từ chối":          {server: func(l *upgradeLab) { l.allow = func(*uplinkv1.UpgradeStatus) bool { return false } }, want: refused},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := newUpgradeLab(t)
				tc.server(l)
				l.online()
				require.NoError(t, l.assign(version110, nil))
				l.after(15 * time.Minute)
				require.Equal(t, tc.want, l.reports())
				require.Empty(t, l.fetches(), "chưa được phép thì không tải byte nào")

				l.serve(func() { l.silent, l.delay, l.allow = false, 0, nil })
				l.after(30 * time.Second) // Hết hạn chờ của câu cuối, để câu kế không bị nó giữ lại.
				l.reports()
				require.NoError(t, l.assign(version110, func(v *uplinkv1.AgentVersionV1) { v.DecidedAtUnixMs = 2 }))
				require.Equal(t, []string{"15m30s downloading 1.1.0", "15m30s restarting 1.1.0"}, l.reports(), "nội dung mới thì hỏi ngay")
				l.restarted()
			})
		})
	}
}

// Bị từ chối lúc xin cài thì hỏi lại đúng câu đó; gói không phải tải lần nữa. Trang Máy lúc đó ghi Đang chờ, nên Agent cũng nhớ
// như vậy.
func TestRefusedInstallIsAskedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newUpgradeLab(t)
		l.allow = func(status *uplinkv1.UpgradeStatus) bool { return status.GetState() == stateDownloading }
		l.online()
		require.NoError(t, l.assign(version110, nil))
		require.Equal(t, []string{"0s downloading 1.1.0", "0s restarting 1.1.0"}, l.reports())
		require.Equal(t, stateWaiting, l.progress().Task.State)
		l.serve(func() { l.allow = nil })
		l.after(time.Minute)
		require.Equal(t, []string{"1m0s restarting 1.1.0"}, l.reports())
		require.Len(t, l.fetches(), 1)
		l.restarted()
	})
}

// Ca 10: gửi lại policy, đứt phiên hay khởi động lại ở từng bước đều không đổi giờ bắt đầu và không đưa tiến độ về đầu.
func TestProgressSurvivesReconnects(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newUpgradeLab(t)
		l.jitter = 3600
		l.online()
		require.NoError(t, l.assign(version110, nil))
		scheduled := l.progress().Schedule
		require.Equal(t, l.began.Add(30*time.Minute).UnixMilli(), scheduled.StartAt)
		for _, disturb := range []func(){
			func() { require.NoError(t, l.assign(version110, nil)) },
			func() { l.offline(); l.online() },
			func() { l.reboot(); l.online() },
		} {
			l.after(5 * time.Minute)
			disturb()
			require.Equal(t, scheduled, l.progress().Schedule)
			require.Empty(t, l.reports())
		}

		// Đang tải: lượt tải chỉ dừng khi ctx bị huỷ, như một tệp lớn.
		l.serve(func() {
			l.fetch = func(ctx context.Context, _ PackageRequest) (FetchedPackage, error) {
				<-ctx.Done()
				return FetchedPackage{}, ctx.Err()
			}
		})
		l.after(15 * time.Minute)
		require.Equal(t, []string{"30m0s downloading 1.1.0"}, l.reports())
		require.NoError(t, l.assign(version110, func(v *uplinkv1.AgentVersionV1) { v.JitterSeconds = 7200 }))
		require.Empty(t, l.reports(), "cùng đích thì lượt tải đang chạy không bị ngắt")
		require.Len(t, l.fetches(), 1)
		for _, reconnect := range []func() *uplinkv1.UpgradeStatus{
			func() *uplinkv1.UpgradeStatus { l.offline(); return l.online() },
			func() *uplinkv1.UpgradeStatus { l.reboot(); return l.online() },
		} {
			require.Equal(t, stateDownloading, reconnect().GetState(), "Hello kể là đang tải")
			require.Equal(t, []string{"30m0s downloading 1.1.0"}, l.reports(), "phiên mới thì hỏi lại ngay rồi tải tiếp")
			require.Len(t, l.fetches(), 1)
		}

		// Tải xong mà server chưa cho cài.
		l.serve(func() {
			l.fetch, l.allow = nil, func(status *uplinkv1.UpgradeStatus) bool { return status.GetState() == stateDownloading }
		})
		l.offline()
		l.online()
		require.Equal(t, []string{"30m0s downloading 1.1.0", "30m0s restarting 1.1.0"}, l.reports())
		l.serve(func() { l.allow = nil })
		l.offline()
		l.online()
		l.restarted()
		require.Equal(t, version110, l.program.Version)
	})
}

// Ca 14c: đang tải 1.1.0 thì đích sang 1.2.0 rồi về 1.1.0. Server được báo là bản cũ đã thôi tải, và phần đã tải của bản không
// còn là đích bị xoá.
func TestTargetChangesDuringDownload(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newUpgradeLab(t)
		l.fetch = func(ctx context.Context, req PackageRequest) (FetchedPackage, error) {
			if err := os.MkdirAll(req.Dir, 0o700); err != nil {
				return FetchedPackage{}, err
			}
			<-ctx.Done()
			return FetchedPackage{}, ctx.Err()
		}
		l.online()
		require.NoError(t, l.assign(version110, nil))
		require.Equal(t, []string{"0s downloading 1.1.0"}, l.reports())
		l.jitter = 60
		require.NoError(t, l.assign(version120, nil))
		require.Equal(t, []string{"0s waiting 1.1.0"}, l.reports())
		require.Empty(t, l.downloaded())
		require.NoError(t, l.assign(version110, nil))
		require.Equal(t, []string{"0s waiting 1.2.0"}, l.reports())
		require.Equal(t, stateWaiting, l.progress().Task.State, "chưa tới giờ thì không khai là đang tải")
		l.after(30 * time.Second)
		require.Equal(t, []string{"30s downloading 1.1.0"}, l.reports())

		// Gói đang là đích bị khoá: server bỏ phiên bản khỏi nội dung. Phần đã tải được giữ cho lúc gói có lại.
		require.NoError(t, l.policy(&uplinkv1.AgentVersionV1{DecidedAtUnixMs: 1}))
		require.Equal(t, []string{"30s waiting 1.1.0"}, l.reports())
		require.Equal(t, []string{"1.1.0"}, l.downloaded())
		l.serve(func() { l.fetch = nil })
		require.NoError(t, l.assign(version110, nil))
		l.after(30 * time.Second)
		require.Equal(t, []string{"1m0s downloading 1.1.0", "1m0s restarting 1.1.0"}, l.reports())
		l.restarted()
	})
}

// Ca 14e: giấy phép cài chết theo tiến trình và sau 10 phút. Máy bật lại ở ngăn cũ, hay thức dậy sau ba ngày, thì hỏi lại từ
// đầu; phiên bản đã bị ngừng thì không cài.
func TestInstallPermitExpires(t *testing.T) {
	powerLoss := errors.New("mất điện")
	halted := func(*uplinkv1.UpgradeStatus) bool { return false }
	for name, tc := range map[string]struct {
		at        UpgradeStep
		sleep     time.Duration // Máy ngủ chừng này ở mốc đó; 0 là mất điện.
		after     func(*testing.T, *upgradeLab)
		want      []string
		upgrades  packagecontract.Version // Bản chạy sau đó; giá trị không là vẫn ở 1.0.0.
		attempted int                     // install_attempts còn nhớ sau đó.
	}{
		"mất điện ngay sau khi được phép, phiên bản bị ngừng": {
			at: UpgradePermitted, after: func(_ *testing.T, l *upgradeLab) { l.serve(func() { l.allow = halted }); l.online() },
			want: []string{"0s downloading 1.1.0"}, attempted: 1,
		},
		"mất điện lúc đã cài xong mà chưa chuyển ngăn": {
			at: UpgradeInstalled, after: func(_ *testing.T, l *upgradeLab) { l.online() },
			want: []string{"0s downloading 1.1.0", "0s restarting 1.1.0"}, upgrades: version110,
		},
		"mất điện rồi đích đổi": {
			at: UpgradePermitted, after: func(t *testing.T, l *upgradeLab) {
				l.serve(func() { l.allow = func(status *uplinkv1.UpgradeStatus) bool { return status.GetVersion() == "1.2.0" } })
				l.online()
				require.NoError(t, l.assign(version120, nil))
			},
			want:     []string{"0s downloading 1.1.0", "0s waiting 1.1.0", "0s downloading 1.2.0", "0s restarting 1.2.0"},
			upgrades: version120,
		},
		"ngủ ba ngày giữa lúc cài, phiên bản bị ngừng": {
			at: UpgradeInstalled, sleep: 72 * time.Hour, after: func(_ *testing.T, l *upgradeLab) { l.serve(func() { l.allow = halted }) },
			want: []string{"72h0m0s downloading 1.1.0"},
		},
		"ngủ năm phút thì giấy phép còn dùng được": {
			at: UpgradeInstalled, sleep: 5 * time.Minute, after: func(*testing.T, *upgradeLab) {}, upgrades: version110, attempted: 1,
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := newUpgradeLab(t)
				l.stop()
				require.NoError(t, <-l.done)
				l.done <- nil
				interrupted := false
				l.step = func(at UpgradeStep) error {
					if at != tc.at || interrupted {
						return nil
					}
					interrupted = true
					if tc.sleep == 0 {
						return powerLoss
					}
					time.Sleep(tc.sleep)
					return nil
				}
				l.reboot()
				l.online()
				require.NoError(t, l.assign(version110, nil))
				require.Equal(t, []string{"0s downloading 1.1.0", "0s restarting 1.1.0"}, l.reports())
				require.Equal(t, stateRestarting, l.progress().Task.State)
				if tc.sleep == 0 {
					require.ErrorIs(t, <-l.done, powerLoss)
					l.done <- nil
					l.reboot()
					require.Equal(t, version100, l.program.Version, "active chưa đổi thì vẫn chạy bản cũ")
					require.Equal(t, stateDownloading, l.progress().Task.State)
				}
				tc.after(t, l)
				l.after(tc.sleep)
				require.Equal(t, tc.want, l.reports())
				if tc.attempted > 0 {
					require.Equal(t, tc.attempted, l.progress().Task.InstallAttempts)
				}
				if tc.upgrades != (packagecontract.Version{}) {
					l.restarted()
					require.Equal(t, tc.upgrades, l.program.Version)
				}
			})
		})
	}
}

// Cài dở ba lần thì thôi, và báo lỗi ngay trong Hello.
func TestThreeInterruptedInstallsGiveUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		powerLoss := errors.New("mất điện")
		l := newUpgradeLab(t)
		l.step = func(UpgradeStep) error { return powerLoss }
		l.reboot()
		l.online()
		require.NoError(t, l.assign(version110, nil))
		for range maxInstallAttempts {
			require.ErrorIs(t, <-l.done, powerLoss)
			l.done <- nil
			l.reports()
			l.reboot()
			l.online()
		}
		require.Empty(t, l.reports())
		require.Equal(t, "UPGRADE_FAILURE_INSTALL", l.up.hello().GetFailure().String())
		require.Equal(t, version100, l.program.Version)
		require.Empty(t, l.downloaded())
	})
}

// Ca 12: gói sai hay thiếu chỗ thì báo lỗi một lần, xoá phần đã tải, giữ bản đang chạy và không tự thử lại. Bấm Thử lại thì làm
// ngay.
func TestFailedPackageIsNotRetriedByItself(t *testing.T) {
	for name, tc := range map[string]struct {
		breakIt func(*upgradeLab)
		fix     func(*upgradeLab)
		want    string
	}{
		"gói không qua được kiểm tra": {
			breakIt: func(l *upgradeLab) {
				l.fetch = func(_ context.Context, req PackageRequest) (FetchedPackage, error) {
					return FetchedPackage{}, errors.Join(fmt.Errorf("%w: sai mã băm", ErrPackageInvalid), os.MkdirAll(req.Dir, 0o700))
				}
			},
			fix: func(l *upgradeLab) { l.fetch = nil }, want: "0s failed 1.1.0 package_invalid",
		},
		"thiếu chỗ cho hàng đợi gửi": {
			breakIt: func(l *upgradeLab) { l.free = DefaultQueueLimitBytes }, // Đủ cho hàng đợi đầy, không còn chỗ cho gói.
			fix:     func(l *upgradeLab) { l.free = math.MaxInt64 }, want: "0s failed 1.1.0 storage",
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := newUpgradeLab(t)
				tc.breakIt(l)
				l.online()
				require.NoError(t, l.assign(version110, nil))
				require.Equal(t, []string{"0s downloading 1.1.0", tc.want}, l.reports())
				require.Empty(t, l.downloaded())
				enqueueRecords(t, l.st, 1) // Sự kiện vẫn vào hàng đợi.
				l.after(24 * time.Hour)
				l.reboot()
				require.Equal(t, stateFailed, l.online().GetState(), "Hello kể lỗi, để server mất dòng đó vẫn hiện nút Thử lại")
				require.Empty(t, l.reports())
				require.Len(t, l.fetches(), 1)

				l.serve(func() { tc.fix(l) })
				l.jitter = 3600
				require.NoError(t, l.assign(version110, func(v *uplinkv1.AgentVersionV1) { v.RetryAtUnixMs = 5 }))
				require.Equal(t, []string{"24h0m0s downloading 1.1.0", "24h0m0s restarting 1.1.0"}, l.reports(), "người bấm Thử lại không phải chờ khoảng rải")
				l.restarted()
			})
		})
	}
}

// Ca 12: đĩa đầy đúng lúc ghi tệp tiến độ. Agent không bắt đầu việc mà nó không nhớ được, và ghi lại khi đĩa có chỗ.
func TestUnwritableProgressStopsTheUpgrade(t *testing.T) {
	for name, start := range map[string]func(*testing.T, *upgradeLab){
		"lúc nhận đích": func(t *testing.T, l *upgradeLab) {
			l.blockProgress(true)
			require.Error(t, l.assign(version110, nil))
			require.Equal(t, []string{"0s failed 1.1.0 storage"}, l.reports())
			require.Nil(t, l.up.digest(), "không khai là đã áp thứ không nằm trên đĩa")
		},
		"lúc được phép tải": func(t *testing.T, l *upgradeLab) {
			l.jitter = 60
			require.NoError(t, l.assign(version110, nil))
			l.blockProgress(true)
			l.after(30 * time.Second)
			require.Equal(t, []string{"30s downloading 1.1.0", "30s failed 1.1.0 storage"}, l.reports())
		},
		"lúc được phép cài": func(t *testing.T, l *upgradeLab) {
			l.fetch = func(ctx context.Context, req PackageRequest) (FetchedPackage, error) {
				got, err := l.deliver(ctx, req)
				l.blockProgress(true)
				return got, err
			}
			require.NoError(t, l.assign(version110, nil))
			require.Equal(t, []string{"0s downloading 1.1.0", "0s restarting 1.1.0", "0s failed 1.1.0 storage"}, l.reports())
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := newUpgradeLab(t)
				l.online()
				start(t, l)
				require.Empty(t, l.downloaded())
				l.after(time.Hour)
				require.Empty(t, l.reports(), "không tự thử lại")
				l.blockProgress(false)
				l.after(time.Minute)
				require.Equal(t, failedStorage, l.progress().Task.Failure, "đĩa có chỗ thì lỗi được ghi lại")
				l.reboot()
				require.Equal(t, version100, l.program.Version)
			})
		})
	}
}

// Mạng, 5xx và 404 thì tải tiếp mãi, chờ 5 giây rồi gấp đôi tới 5 phút; nhận thêm được byte thì chờ lại từ đầu. Retry-After thì
// chờ đúng số đó và không làm lần chờ sau dài ra (mục 8.3 bước 2).
func TestDownloadRetriesNetworkErrorsForever(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newUpgradeLab(t)
		down := &PackageUnavailableError{Err: errors.New("mạng đứt")}
		busy := &PackageUnavailableError{RetryAfter: 17 * time.Second, Err: errors.New("hết lượt tải")}
		results := []struct {
			got int64
			err error
		}{{err: down}, {err: fmt.Errorf("tải: %w", ErrPackageNotFound)}, {err: busy}, {err: busy}, {err: down}, {got: 9, err: down}, {err: down}}
		for range 8 {
			results = append(results, struct {
				got int64
				err error
			}{err: down})
		}
		tries := 0
		l.fetch = func(ctx context.Context, req PackageRequest) (FetchedPackage, error) {
			if tries == len(results) {
				return l.deliver(ctx, req)
			}
			result := results[tries]
			tries++
			return FetchedPackage{Downloaded: result.got}, result.err
		}
		l.online()
		require.NoError(t, l.assign(version110, nil))
		l.after(time.Hour)
		require.Equal(t, []string{"0s downloading 1.1.0", "26m24s restarting 1.1.0"}, l.reports(), "không lỗi nào thành FAILED")
		var waits []time.Duration
		at := l.fetches()
		for i := range at[1:] {
			waits = append(waits, at[i+1]-at[i])
		}
		second := time.Second
		require.Equal(t, []time.Duration{
			5 * second, 10 * second, 17 * second, 17 * second, 20 * second, 5 * second, 10 * second,
			20 * second, 40 * second, 80 * second, 160 * second, 300 * second, 300 * second, 300 * second, 300 * second,
		}, waits)
		l.restarted()
	})
}

// Ca 19e: đang quét theo lệnh thì quét xong mới xin cài, vì lần quét bị ngắt không tự chạy lại. Quá 24 giờ thì xin luôn.
func TestInstallWaitsForACommandedScan(t *testing.T) {
	for name, tc := range map[string]struct {
		finish time.Duration // Quét xong sau chừng này; 0 là không bao giờ xong.
		want   string
	}{
		"quét xong":       {finish: 3 * time.Hour, want: "3h0m0s restarting 1.1.0"},
		"quét quá 24 giờ": {want: "24h0m0s restarting 1.1.0"},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := newUpgradeLab(t)
				scan := func(state uplinkv1.CommandState) {
					_, err := l.st.db.ExecContext(t.Context(), `UPDATE command SET state = ?`, int32(state))
					require.NoError(t, err)
				}
				require.NoError(t, l.st.acceptCommand(t.Context(), &uplinkv1.Command{
					CommandId: "0198a000-0000-7000-8000-000000000001", ExpiresAtUnixMs: time.Now().Add(time.Hour).UnixMilli(),
					Body: &uplinkv1.Command_Scan{Scan: &uplinkv1.ScanCommand{Mode: uplinkv1.ScanMode_SCAN_MODE_FULL}},
				}))
				scan(uplinkv1.CommandState_COMMAND_STATE_RUNNING)
				l.online()
				require.NoError(t, l.assign(version110, nil))
				l.after(2 * time.Hour)
				require.Equal(t, []string{"0s downloading 1.1.0"}, l.reports(), "tải xong rồi đợi")
				if tc.finish > 0 {
					l.after(tc.finish - 2*time.Hour)
					scan(uplinkv1.CommandState_COMMAND_STATE_SUCCEEDED)
					l.up.wake() // commandRunner gọi khi đã ghi kết quả.
				} else {
					l.after(23 * time.Hour)
				}
				require.Equal(t, []string{tc.want}, l.reports())
				l.restarted()
			})
		})
	}
}

// Ca 35: nhận đích rồi tắt máy hoặc cho ngủ qua giờ bắt đầu. Bật lại thì bắt đầu trong 5 phút, không phải ngay.
func TestMissedStartIsSpreadAgain(t *testing.T) {
	for name, miss := range map[string]func(*upgradeLab){
		"tắt máy":         func(l *upgradeLab) { l.shutdown(); l.after(14 * time.Hour); l.boot(); l.online() },
		"mất mạng cả đêm": func(l *upgradeLab) { l.offline(); l.after(14 * time.Hour); l.online() },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := newUpgradeLab(t)
				l.jitter = 1800
				l.online()
				require.NoError(t, l.assign(version110, nil))
				miss(l)
				require.Empty(t, l.reports(), "không cùng tải lúc 8 giờ sáng")
				l.after(5 * time.Minute)
				require.Equal(t, []string{"14h2m30s downloading 1.1.0", "14h2m30s restarting 1.1.0"}, l.reports())
				l.restarted()
			})
		})
	}
}

// Đích thấp hơn mà chưa ai xác nhận thì Agent báo HELD và giữ bản đang chạy.
func TestLowerTargetIsHeld(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newUpgradeLab(t)
		l.online()
		require.NoError(t, l.assign(packagecontract.Version{0, 9, 0}, nil))
		require.Equal(t, []string{"0s held 0.9.0"}, l.reports())
		l.after(24 * time.Hour)
		require.Empty(t, l.reports())
		require.Empty(t, l.fetches())
	})
}

// Tệp tiến độ hỏng thì Agent bắt đầu lại từ đầu, vì server gửi lại đích khi thấy chuỗi băm rỗng.
func TestBrokenProgressFileStartsOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newUpgradeLab(t)
		l.jitter = 3600
		l.online()
		require.NoError(t, l.assign(version110, nil))
		l.shutdown()
		require.NoError(t, os.WriteFile(filepath.Join(l.path+upgradeDirSuffix, progressFile), []byte("{"), 0o600))
		l.boot()
		require.Nil(t, l.up.digest())
		require.Nil(t, l.online())
		l.jitter = 0
		require.NoError(t, l.assign(version110, nil))
		l.restarted()
		require.Equal(t, version110, l.program.Version)
	})
}

// Chỗ trống phải đủ cho phần chưa tải, cho ngăn trống và cho hàng đợi gửi đầy tới trần. Phần đã có trên đĩa không tính lại.
func TestFetchAsksForRoomBeforeTheFirstFile(t *testing.T) {
	g := newPackageGateway(t)
	files := packageFiles(1024)
	g.publisher.Publish(t, g.store, agentPackage(), files...)
	req := g.request(t)
	refused := errors.New("không đủ chỗ")
	var asked []int64
	req.Admit = func(missing int64, manifest packagecontract.Manifest) error {
		require.Equal(t, int64(1024+len(files[1].Data)), manifest.ContentSize())
		asked = append(asked, missing)
		return refused
	}
	_, err := FetchPackage(t.Context(), g.cfg, Identity{}, req)
	require.ErrorIs(t, err, refused)
	require.NoError(t, os.WriteFile(filepath.Join(req.Dir, PartialFile("main.bin")), files[0].Data[:1000], 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(req.Dir, "notes.txt"), files[1].Data, 0o600))
	_, err = FetchPackage(t.Context(), g.cfg, Identity{}, req)
	require.ErrorIs(t, err, refused)
	require.Equal(t, []int64{int64(1024 + len(files[1].Data)), 24}, asked)
	require.Equal(t, []string{packagecontract.ManifestFileName, packagecontract.ManifestFileName}, g.asked(), "chưa tải tệp nào")
}

// Lỗi đĩa và lỗi mạng đi hai đường khác nhau, kể cả khi lỗi mạng bọc lỗi của hệ điều hành.
func TestStorageErrorsAreNotNetworkErrors(t *testing.T) {
	disk := &os.PathError{Op: "write", Path: "x", Err: os.ErrPermission}
	require.True(t, storageError(fmt.Errorf("ghi: %w", disk)))
	require.True(t, storageError(&os.LinkError{Op: "rename", Err: os.ErrPermission}))
	require.True(t, storageError(fmt.Errorf("%w: cần 5 byte", errNoSpace)))
	require.False(t, storageError(&PackageUnavailableError{Err: disk}))
	require.False(t, storageError(ErrPackageNotFound))
	free, err := diskFreeBytes(t.TempDir())
	require.NoError(t, err)
	require.Positive(t, free)
	_, err = diskFreeBytes(filepath.Join(t.TempDir(), "không-có"))
	require.True(t, storageError(err))
}
