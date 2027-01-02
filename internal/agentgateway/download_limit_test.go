package agentgateway

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract/packagetest"
)

// Các bài ở đây chạy trong synctest nên "5 phút" và "30 giây" là giờ giả. Phần đầu dùng đường
// truyền giả để điều khiển tốc độ của 100 Agent; phần cuối đi qua HTTP/2 và TLS thật của
// NewServer, vì chỉ ở đó mới thấy một lần ghi đang treo có thoát ra được không.

// testVersion và testFile chỉ tệp gói mà mọi bài ở đây tải.
var testVersion = packagecontract.Version{1, 1, 0}

const (
	testAgentPath   = "/pkg/agent/1.1.0/main.bin"
	testContentPath = "/pkg/content/1.1.0/main.bin"
)

// testPackage trả size byte không lặp theo đoạn 32 KiB, để tải nhầm chỗ thì lộ ra.
func testPackage(size int) []byte {
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i ^ i>>8 ^ i>>16) // #nosec G115 -- dữ liệu thử, cắt còn 8 bit là cố ý.
	}
	return data
}

// newLimitedStore dựng kho có một gói Agent và một bộ nhận diện cùng nội dung data, sau cổng tải
// gói cho limit lượt cùng lúc. Trả thêm registry để đọc số đo.
func newLimitedStore(t *testing.T, limit int, data []byte) (*packageStore, *prometheus.Registry) {
	t.Helper()
	s := newPackageStore(t)
	s.revocations.refreshedAt = time.Now().Add(24 * time.Hour) // Bài thử chạy nhiều giờ giả mà không làm mới danh sách.
	s.publish(t, packagecontract.KindAgent, testVersion, data)
	s.publish(t, packagecontract.KindContent, testVersion, data)
	metrics := prometheus.NewRegistry()
	s.packages.downloads = newDownloadLimiter(limit, time.Now, metrics)
	return s, metrics
}

// newLeaf tạo chứng chỉ của một Agent mới.
func newLeaf(t *testing.T) *x509.Certificate {
	t.Helper()
	uri, err := url.Parse(enrollcontract.AgentURIPrefix + uuid.NewString())
	require.NoError(t, err)
	return &x509.Certificate{SerialNumber: big.NewInt(7), URIs: []*url.URL{uri}}
}

// serve chạy handler như net/http làm. Trả true khi handler bỏ dở phản hồi bằng
// http.ErrAbortHandler, tức Agent thấy kết nối đứt.
func (s *packageStore) serve(w http.ResponseWriter, leaf *x509.Certificate, method, target string, from int) (aborted bool) {
	r := httptest.NewRequest(method, target, nil)
	r.TLS = &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{leaf}}}
	if from > 0 {
		r.Header.Set("Range", fmt.Sprintf("bytes=%d-", from))
	}
	defer func() {
		if reason := recover(); reason != nil {
			if reason != http.ErrAbortHandler { //nolint:errorlint // Giá trị panic, không phải chuỗi lỗi.
				panic(reason)
			}
			aborted = true
		}
	}()
	s.handler.ServeHTTP(w, r)
	return false
}

// metric đọc giá trị của một số đo; reason rỗng thì lấy số đo không nhãn.
func metric(t *testing.T, registry *prometheus.Registry, name, reason string) float64 {
	t.Helper()
	families, err := registry.Gather()
	require.NoError(t, err)
	for _, family := range families {
		if family.GetName() != name {
			continue
		}
		for _, m := range family.GetMetric() {
			if reason != "" && m.GetLabel()[0].GetValue() != reason {
				continue
			}
			return m.GetGauge().GetValue() + m.GetCounter().GetValue() // Một trong hai luôn là 0.
		}
	}
	require.Fail(t, "không có số đo", "%s reason=%q", name, reason)
	return 0
}

// running đọc edr_agent_gateway_downloads_running.
func running(t *testing.T, registry *prometheus.Registry) float64 {
	t.Helper()
	return metric(t, registry, "edr_agent_gateway_downloads_running", "")
}

// rejected đọc edr_agent_gateway_downloads_rejected_total của một lý do.
func rejected(t *testing.T, registry *prometheus.Registry, reason string) float64 {
	t.Helper()
	return metric(t, registry, "edr_agent_gateway_downloads_rejected_total", reason)
}

var (
	errAgentLeft   = errors.New("đầu Agent đóng kết nối")
	errGatewayQuit = errors.New("đầu Gateway cắt luồng")
)

// slowLink là đường truyền giả tới một Agent: http.ResponseWriter mà mỗi lần ghi mất perWrite.
type slowLink struct {
	perWrite time.Duration
	header   http.Header
	code     int
	severed  chan struct{} // Đóng khi Gateway cắt bằng SetWriteDeadline.
	cutOnce  sync.Once

	mu       sync.Mutex
	broken   chan struct{} // Đóng khi Agent đứt mạng.
	silent   bool          // Đứt mà Gateway chưa biết: lần ghi treo tới khi Gateway tự cắt.
	accepted []byte        // Byte Agent đã nhận trước khi đứt.
}

func newSlowLink(perWrite time.Duration) *slowLink {
	return &slowLink{perWrite: perWrite, header: make(http.Header), severed: make(chan struct{}), broken: make(chan struct{})}
}

func (l *slowLink) Header() http.Header { return l.header }

func (l *slowLink) WriteHeader(code int) { l.code = code }

// Write mất perWrite rồi mới xong, như một đường truyền chậm; đứt mạng hay bị cắt thì hỏng.
func (l *slowLink) Write(p []byte) (int, error) {
	if l.code == 0 {
		l.code = http.StatusOK
	}
	select {
	case <-l.severed: // Đã bị cắt thì không ghi thêm được gì.
		return 0, errGatewayQuit
	default:
	}
	select {
	case <-time.After(l.perWrite):
	case <-l.broken:
	case <-l.severed:
		return 0, errGatewayQuit
	}
	l.mu.Lock()
	select {
	case <-l.broken:
		silent := l.silent
		l.mu.Unlock()
		if silent {
			<-l.severed
			return 0, errGatewayQuit
		}
		return 0, errAgentLeft
	default:
	}
	defer l.mu.Unlock()
	l.accepted = append(l.accepted, p...)
	return len(p), nil
}

// SetWriteDeadline là cái http.ResponseController gọi. Hạn đã qua làm hỏng lần ghi đang chạy.
func (l *slowLink) SetWriteDeadline(deadline time.Time) error {
	if deadline.Before(time.Now()) {
		l.cutOnce.Do(func() { close(l.severed) })
	}
	return nil
}

// sever làm đứt đường truyền từ phía Agent và trả số byte đã nhận.
func (l *slowLink) sever(silent bool) []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.silent = silent
	close(l.broken)
	return l.accepted
}

// TestDownloadsRefusedWhenAllSlotsAreTaken: hết chỗ thì 503 kèm Retry-After rải trong 10–30
// giây; HEAD và 404 không cần chỗ; có chỗ lại thì tải được ngay.
func TestDownloadsRefusedWhenAllSlotsAreTaken(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := testPackage(64 << 10)
		s, metrics := newLimitedStore(t, 2, data)
		require.Zero(t, rejected(t, metrics, "full")) // Có số 0 trước lần từ chối đầu tiên.
		links := []*slowLink{newSlowLink(time.Hour), newSlowLink(time.Hour)}
		var busy sync.WaitGroup
		for _, link := range links {
			leaf := newLeaf(t)
			busy.Go(func() { s.serve(link, leaf, http.MethodGet, testAgentPath, 0) })
		}
		synctest.Wait()
		require.EqualValues(t, 2, running(t, metrics))

		waits := make(map[int]bool)
		for range 300 {
			w := httptest.NewRecorder()
			s.serve(w, newLeaf(t), http.MethodGet, testAgentPath, 0)
			require.Equal(t, packagecontract.StatusBusy, w.Code)
			seconds, err := strconv.Atoi(w.Header().Get("Retry-After"))
			require.NoError(t, err)
			require.GreaterOrEqual(t, seconds, 10)
			require.LessOrEqual(t, seconds, 30)
			waits[seconds] = true
		}
		// 21 giá trị, 300 lần bốc: ít hơn 15 giá trị nghĩa là không còn ngẫu nhiên.
		require.Greater(t, len(waits), 15, "Agent bị từ chối cùng lúc sẽ quay lại cùng lúc")
		require.EqualValues(t, 300, rejected(t, metrics, "full"))
		require.Zero(t, rejected(t, metrics, "turn_over"))

		head := httptest.NewRecorder()
		s.serve(head, newLeaf(t), http.MethodHead, testAgentPath, 0)
		require.Equal(t, http.StatusOK, head.Code)
		missing := httptest.NewRecorder()
		s.serve(missing, newLeaf(t), http.MethodGet, "/pkg/agent/8.8.8/main.bin", 0)
		require.Equal(t, http.StatusNotFound, missing.Code)
		require.EqualValues(t, 300, rejected(t, metrics, "full"))

		links[0].sever(false) // Một Agent rời đi.
		synctest.Wait()
		require.EqualValues(t, 1, running(t, metrics))
		w := httptest.NewRecorder()
		require.False(t, s.serve(w, newLeaf(t), http.MethodGet, testAgentPath, 0))
		require.Equal(t, http.StatusOK, w.Code)
		require.True(t, bytes.Equal(data, w.Body.Bytes()))

		links[1].sever(false)
		busy.Wait()
		require.Zero(t, running(t, metrics))
	})
}

// TestDownloadReplacesSameAgentAndKind: yêu cầu mới của cùng Agent và cùng loại gói cắt yêu cầu
// cũ và nhận chỗ của nó, kể cả khi đã hết chỗ; loại gói khác là một chỗ riêng.
func TestDownloadReplacesSameAgentAndKind(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, metrics := newLimitedStore(t, 2, testPackage(64<<10))
		leaf := newLeaf(t)
		var serving sync.WaitGroup
		start := func(target string) (*slowLink, *atomic.Bool) {
			link, aborted := newSlowLink(20*time.Second), new(atomic.Bool)
			serving.Go(func() { aborted.Store(s.serve(link, leaf, http.MethodGet, target, 0)) })
			synctest.Wait()
			return link, aborted
		}
		_, firstAborted := start(testAgentPath)
		content, contentAborted := start(testContentPath)
		require.False(t, firstAborted.Load())
		require.EqualValues(t, 2, running(t, metrics)) // Hết chỗ: mỗi loại gói một lượt.

		second, secondAborted := start(testAgentPath)
		require.True(t, firstAborted.Load())
		require.EqualValues(t, 2, running(t, metrics))
		require.Zero(t, rejected(t, metrics, "full"))

		serving.Wait()
		require.False(t, secondAborted.Load())
		require.False(t, contentAborted.Load())
		require.Len(t, second.accepted, 64<<10)
		require.Len(t, content.accepted, 64<<10)
		require.Zero(t, running(t, metrics)) // Lượt cũ trả chỗ một lần, không trừ của lượt mới.
	})
}

// TestDownloadClockBelongsToTheAgent: đồng hồ 5 phút chạy tiếp qua các yêu cầu của cùng Agent và
// chỉ về 0 sau khi nghỉ quá 60 giây, hoặc sau lần từ chối.
func TestDownloadClockBelongsToTheAgent(t *testing.T) {
	const agentID, kind = "agent-1", packagecontract.KindAgent
	// hold giữ chỗ trong d, ghi đều mỗi 20 giây để không chạm hạn 30 giây của một lần ghi.
	hold := func(turn *download, d time.Duration) error {
		for end := time.Now().Add(d); time.Now().Before(end); {
			if err := turn.extend(); err != nil {
				return err
			}
			time.Sleep(min(20*time.Second, time.Until(end)))
		}
		synctest.Wait() // Để timer hết hạn đúng lúc này chạy xong.
		return turn.extend()
	}
	for _, tc := range []struct {
		name string
		rest time.Duration // Nghỉ giữa hai yêu cầu; âm thì yêu cầu sau thay chỗ yêu cầu trước.
		left time.Duration // Yêu cầu thứ hai còn được giữ chỗ bao lâu, sau khi yêu cầu đầu đã giữ 4 phút.
	}{
		{"thay chỗ khi yêu cầu cũ còn chạy", -1, time.Minute},
		{"nối lại ngay", 0, time.Minute},
		{"nối lại sau đúng 60 giây", time.Minute, 0},
		{"nối lại sau 40 giây", 40 * time.Second, 20 * time.Second},
		{"nghỉ quá 60 giây", time.Minute + time.Nanosecond, 5 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				metrics := prometheus.NewRegistry()
				l := newDownloadLimiter(1, time.Now, metrics)
				first := l.acquire(agentID, kind, func() {})
				require.NoError(t, hold(first, 4*time.Minute))
				if tc.rest >= 0 {
					require.NoError(t, first.release())
					time.Sleep(tc.rest)
				}
				var cut atomic.Int32
				second := l.acquire(agentID, kind, func() { cut.Add(1) })
				if tc.left == 0 {
					require.Nil(t, second) // Đồng hồ đã tròn 5 phút ngay lúc xin.
				} else {
					require.NotNil(t, second)
					require.NoError(t, hold(second, tc.left-time.Nanosecond))
					require.Zero(t, cut.Load())
					time.Sleep(time.Nanosecond)
					synctest.Wait()
					require.EqualValues(t, 1, cut.Load())
					require.ErrorIs(t, second.release(), errDownloadTurnOver)
					require.Zero(t, running(t, metrics))
					// Còn chỗ trống mà vẫn bị từ chối một lần: phải xếp hàng lại.
					require.Nil(t, l.acquire(agentID, kind, func() {}))
				}
				require.EqualValues(t, 1, rejected(t, metrics, "turn_over"))
				require.Zero(t, rejected(t, metrics, "full"))

				again := l.acquire(agentID, kind, func() {}) // Đồng hồ về 0.
				require.NotNil(t, again)
				require.NoError(t, hold(again, 5*time.Minute-time.Nanosecond))
				require.NoError(t, again.release())
				require.Zero(t, running(t, metrics))
			})
		})
	}
}

// TestDownloadClocksAreForgotten: bản đồ đồng hồ không giữ mọi Agent từng tải gói.
func TestDownloadClocksAreForgotten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newDownloadLimiter(1, time.Now, nil)
		for i := range 100 {
			require.NoError(t, l.acquire(strconv.Itoa(i), packagecontract.KindAgent, func() {}).release())
		}
		time.Sleep(downloadTurnMemory + time.Second)
		turn := l.acquire("mới", packagecontract.KindAgent, func() {})
		require.Len(t, l.turns, 1)
		require.NoError(t, turn.release())
	})
}

// downloadingAgent là một Agent tải gói tới khi đủ byte, theo 06.21 mục 8.3 bước 2: 503 thì chờ
// đúng Retry-After, đứt thì nối lại, luôn tải tiếp từ phần đã có. Nó nối lại sau một giây,
// nhanh hơn Agent thật, vì đó là trường hợp xấu nhất cho các Agent đang xếp hàng.
type downloadingAgent struct {
	perWrite   time.Duration // Thời gian nhận 32 KiB.
	breakAfter time.Duration // Tự đứt sau mỗi quãng này; 0 thì không.
	silent     bool          // Gateway không biết là đã đứt.
	have       []byte
}

// run tải tới khi đủ want. Mọi lần ghi của Gateway được kiểm là không quá limit lượt cùng lúc.
func (a *downloadingAgent) run(s *packageStore, leaf *x509.Certificate, want []byte, serving *sync.WaitGroup) {
	for len(a.have) < len(want) {
		link, finished := newSlowLink(a.perWrite), make(chan struct{})
		from := len(a.have)
		serving.Go(func() {
			defer close(finished)
			s.serve(link, leaf, http.MethodGet, testAgentPath, from)
		})
		var broken <-chan time.Time // nil: không bao giờ đứt.
		if a.breakAfter > 0 {
			broken = time.After(a.breakAfter)
		}
		select {
		case <-finished:
		case <-broken:
		}
		accepted := link.sever(a.silent)
		if !a.silent {
			<-finished // Đóng tử tế: Gateway biết ngay và trả chỗ.
		}
		if seconds := link.header.Get("Retry-After"); seconds != "" {
			wait, err := time.ParseDuration(seconds + "s")
			if err != nil {
				panic(err)
			}
			time.Sleep(wait)
			continue
		}
		a.have = append(a.have, accepted...)
		time.Sleep(time.Second)
	}
}

// TestSlowAgentsDoNotStarveFastOnes: 32 Agent rất chậm chiếm hết 32 chỗ trước, rồi 68 Agent nhanh
// tới. Agent nhanh xong sau nhiều nhất hai lần đổi lượt, dù Agent chậm có cố giữ chỗ bằng cách
// đứt rồi nối lại; Agent chậm rồi cũng xong.
func TestSlowAgentsDoNotStarveFastOnes(t *testing.T) {
	for _, tc := range []struct {
		name       string
		breakAfter time.Duration
		silent     bool
	}{
		{"giữ một kết nối", 0, false},
		{"đứt mỗi 4 phút, đóng tử tế", 4 * time.Minute, false},
		{"đứt mỗi 4 phút, Gateway chưa biết", 4 * time.Minute, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const slowAgents, fastAgents = 32, 68
				data := testPackage(1 << 20) // 32 lần ghi: Agent chậm cần hơn 15 phút giữ chỗ.
				s, metrics := newLimitedStore(t, slowAgents, data)
				start := time.Now()
				var agents, serving sync.WaitGroup
				var slowest atomic.Int64 // Agent nhanh xong muộn nhất, tính từ start.
				launch := func(agent *downloadingAgent, done func()) {
					leaf := newLeaf(t)
					agents.Go(func() {
						agent.run(s, leaf, data, &serving)
						if !bytes.Equal(data, agent.have) {
							t.Error("nội dung ghép lại từ các đoạn bị sai")
						}
						done()
					})
				}
				for range slowAgents {
					launch(&downloadingAgent{perWrite: 29 * time.Second, breakAfter: tc.breakAfter, silent: tc.silent}, func() {})
				}
				synctest.Wait()
				require.EqualValues(t, slowAgents, running(t, metrics))
				for range fastAgents {
					launch(&downloadingAgent{perWrite: 10 * time.Millisecond}, func() {
						for at := int64(time.Since(start)); ; {
							seen := slowest.Load()
							if at <= seen || slowest.CompareAndSwap(seen, at) {
								return
							}
						}
					})
				}
				agents.Wait()
				serving.Wait()
				// Chỗ trống đầu tiên có ở phút thứ 5, và Agent nhanh hỏi lại sau tối đa 30 giây.
				// Hạn 11 phút cho phép trượt một vòng, để bài thử không phụ thuộc số ngẫu nhiên.
				fast := time.Duration(slowest.Load())
				require.GreaterOrEqual(t, fast, 5*time.Minute) // Agent chậm đã giữ hết chỗ thật.
				require.Less(t, fast, 11*time.Minute)
				require.Greater(t, time.Since(start), 15*time.Minute)
				require.Zero(t, running(t, metrics))
				require.GreaterOrEqual(t, rejected(t, metrics, "turn_over"), float64(slowAgents))
			})
		})
	}
}

// TestStalledDownloadReturnsItsSlot: Agent mất mạng, lần ghi treo. Chỗ được trả sau đúng 30 giây,
// và lần ghi được đánh thức.
func TestStalledDownloadReturnsItsSlot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, metrics := newLimitedStore(t, 1, testPackage(64<<10))
		link := newSlowLink(0)
		link.sever(true)
		aborted := make(chan bool, 1)
		go func() { aborted <- s.serve(link, newLeaf(t), http.MethodGet, testAgentPath, 0) }()
		time.Sleep(downloadWriteTimeout - time.Nanosecond)
		synctest.Wait()
		require.EqualValues(t, 1, running(t, metrics))
		time.Sleep(time.Nanosecond)
		synctest.Wait()
		require.Zero(t, running(t, metrics))
		require.True(t, <-aborted)
	})
}

// panickingLink là đường truyền mà lần ghi đầu tiên panic, thay cho một lỗi lập trình trong lúc gửi.
type panickingLink struct{ *slowLink }

// Write luôn panic.
func (panickingLink) Write([]byte) (int, error) { panic("hỏng giữa chừng") }

// TestPanickingDownloadReturnsItsSlot: handler panic giữa lúc gửi thì net/http vẫn cho Gateway chạy
// tiếp, nên chỗ phải được trả, không thì mỗi lần như vậy mất hẳn một chỗ.
func TestPanickingDownloadReturnsItsSlot(t *testing.T) {
	s, metrics := newLimitedStore(t, 1, testPackage(64<<10))
	require.PanicsWithValue(t, "hỏng giữa chừng", func() {
		s.serve(panickingLink{newSlowLink(0)}, newLeaf(t), http.MethodGet, testAgentPath, 0)
	})
	require.Zero(t, running(t, metrics))
}

// gatedConn là đầu Agent của một kết nối; đóng băng thì nó thôi đọc như một máy vừa mất mạng, và
// Gateway không nhận được tín hiệu nào.
type gatedConn struct {
	net.Conn
	frozen atomic.Bool
	thaw   chan struct{}
}

// Read chờ thaw nếu đang đóng băng.
func (c *gatedConn) Read(p []byte) (int, error) {
	if c.frozen.Load() {
		<-c.thaw
	}
	return c.Conn.Read(p)
}

// startDownloadHarness dựng NewServer thật cho limit lượt tải, có gói Agent nội dung data.
func startDownloadHarness(t *testing.T, limit int, data []byte) *harness {
	t.Helper()
	dir := t.TempDir()
	manifest := packagecontract.Manifest{Kind: packagecontract.KindAgent, Version: testVersion, MinServerVersion: packagecontract.Version{0, 6, 0}, ReleasedAt: testReleasedAt}
	packagetest.NewPublisher(t).Publish(t, dir, manifest, packagetest.Content{Name: "main.bin", Data: data})
	root, err := os.OpenRoot(dir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = root.Close() })
	return startHarness(t, &fakeManagement{}, func(opts *Options) {
		opts.Packages, opts.MaxDownloads = root, limit
		opts.Revocations.loaded, opts.Revocations.refreshedAt = true, time.Now().Add(24*time.Hour)
	})
}

// packageTransport mở một kết nối HTTP/2 của một Agent mới. window là số byte Gateway được gửi
// trước khi Agent đọc; 0 thì theo mặc định của Go, 4 MiB. Trả thêm kết nối thô khi nó đã mở.
func (h *harness) packageTransport(t *testing.T, window int) (*http.Transport, *atomic.Pointer[gatedConn]) {
	t.Helper()
	uri, err := url.Parse(enrollcontract.AgentURIPrefix + uuid.NewString())
	require.NoError(t, err)
	opened := new(atomic.Pointer[gatedConn])
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			RootCAs: h.pool(), ServerName: "gateway", MinVersion: tls.VersionTLS13,
			Certificates: []tls.Certificate{h.issue(t, "agent", uri)},
		},
		ForceAttemptHTTP2: true, // TLSClientConfig riêng làm Transport tắt HTTP/2.
		HTTP2:             &http.HTTP2Config{MaxReceiveBufferPerStream: window, MaxReceiveBufferPerConnection: window},
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			conn, err := h.listener.DialContext(ctx)
			if err != nil {
				return nil, err
			}
			gated := &gatedConn{Conn: conn, thaw: make(chan struct{})}
			opened.Store(gated)
			return gated, nil
		},
	}
	t.Cleanup(transport.CloseIdleConnections)
	return transport, opened
}

// openPackage bắt đầu tải gói Agent; phía gọi đóng Body.
func openPackage(ctx context.Context, t *testing.T, transport *http.Transport) *http.Response {
	t.Helper()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://gateway"+testAgentPath, nil)
	require.NoError(t, err)
	resp, err := transport.RoundTrip(r)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, 2, resp.ProtoMajor)
	return resp
}

// TestReplacedDownloadIsCutOverHTTP2: Agent bỏ dở một lượt tải không đọc nữa rồi mở lượt khác trên
// cùng kết nối. Luồng cũ đứt ngay, luồng mới nhận đủ gói.
func TestReplacedDownloadIsCutOverHTTP2(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := testPackage(1 << 20)
		h := startDownloadHarness(t, 1, data)
		transport, _ := h.packageTransport(t, 64<<10)
		first := openPackage(t.Context(), t, transport)
		synctest.Wait() // Gateway đang treo trong lần ghi, vì Agent không đọc.
		require.EqualValues(t, 1, running(t, h.metrics))

		second := openPackage(t.Context(), t, transport)
		got, err := io.ReadAll(second.Body)
		require.NoError(t, err)
		require.True(t, bytes.Equal(data, got))
		require.NoError(t, second.Body.Close())

		rest, err := io.ReadAll(first.Body)
		require.Error(t, err) // Đứt giữa chừng, không phải hết tệp.
		require.Less(t, len(rest), len(data))
		_ = first.Body.Close() // Luồng đã hỏng, vừa kiểm ở trên.
		synctest.Wait()
		require.Zero(t, running(t, h.metrics))
	})
}

// TestFrozenConnectionIsClosed: Agent mất mạng khi đệm TCP đã đầy, nên cả khung RST_STREAM cũng
// không đi được. Chỗ vẫn được trả sau 30 giây, và Gateway đóng hẳn kết nối thay vì giữ goroutine.
func TestFrozenConnectionIsClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startDownloadHarness(t, 1, testPackage(8<<20))
		transport, opened := h.packageTransport(t, 0)
		resp := openPackage(t.Context(), t, transport)
		synctest.Wait() // Gateway đã gửi 4 MiB và chờ Agent đọc.
		conn := opened.Load()
		conn.frozen.Store(true)
		// Đọc phần đã tới để Gateway được gửi tiếp: nó làm đầy đệm 1 MiB rồi treo.
		_, err := io.CopyN(io.Discard, resp.Body, 3<<20)
		require.NoError(t, err)
		synctest.Wait()
		require.EqualValues(t, 1, running(t, h.metrics))

		time.Sleep(downloadWriteTimeout)
		synctest.Wait()
		require.Zero(t, running(t, h.metrics))
		time.Sleep(10 * time.Second) // TLS còn thử gửi lời chào đóng trong 5 giây.
		_, err = conn.Write([]byte{0})
		require.ErrorIs(t, err, io.ErrClosedPipe) // Đầu kia đã đóng.

		close(conn.thaw)
		_, err = io.Copy(io.Discard, resp.Body)
		require.Error(t, err)
		_ = resp.Body.Close() // Luồng đã hỏng, vừa kiểm ở trên.
	})
}

// TestCancelledDownloadsLeakNothing: 1.000 lượt bị Agent huỷ ở đủ chỗ giữa chừng, lượt nào cũng trả
// chỗ ngay. Kiểm sau từng lượt, vì lượt sau của cùng Agent sẽ thay chỗ và che mất chỗ bị rò.
func TestCancelledDownloadsLeakNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startDownloadHarness(t, 1, testPackage(1<<20))
		transport, _ := h.packageTransport(t, 64<<10)
		for i := range 1000 {
			ctx, cancel := context.WithCancel(t.Context())
			resp := openPackage(ctx, t, transport)
			_, err := io.CopyN(io.Discard, resp.Body, int64(i*997)) // 0 tới gần hết 1 MiB.
			require.NoError(t, err)
			cancel()
			_ = resp.Body.Close() // Đã huỷ: lỗi trả về là chính lần huỷ.
			synctest.Wait()
			require.Zero(t, running(t, h.metrics), "lượt %d", i)
		}
		require.Zero(t, rejected(t, h.metrics, "full"))
	})
}
