package integration

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract/packagetest"
)

// Kết nối không chứng chỉ không tải được gói: 401 (06.1, "Một cổng cho đăng
// ký, phiên và tải gói": không chứng chỉ thì chỉ Enroll).
func TestPackageDownloadRequiresCertificate(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	resp := getPackage(t, agentsim.PackageClient(lab.simConfig(""), nil),
		agentsim.PackageURL(lab.simConfig(""), labPackage), "")
	if resp.status != http.StatusUnauthorized {
		t.Fatalf("tải gói không chứng chỉ: %d, mong đợi 401", resp.status)
	}
}

// Có chứng chỉ agent: không Range thì 200 cả tệp; "Range: bytes=100-199" thì
// 206 đúng 100 byte từ byte 100 (điều kiện 5 của việc 0.2).
func TestPackageRangeReturnsRequestedBytes(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	id, _ := enrolledAgent(t, lab, lab.createToken(t, 1))
	cert := id.TLSCertificate()
	client := agentsim.PackageClient(lab.simConfig(""), &cert)
	url := agentsim.PackageURL(lab.simConfig(""), labPackage)

	resp := getPackage(t, client, url, "")
	if resp.status != http.StatusOK || !bytes.Equal(resp.body, lab.packages.bytes) {
		t.Fatalf("tải cả gói: %d, %d byte; mong đợi 200, %d byte giống bản gốc", resp.status, len(resp.body), len(lab.packages.bytes))
	}
	resp = getPackage(t, client, url, "bytes=100-199")
	if resp.status != http.StatusPartialContent || !bytes.Equal(resp.body, lab.packages.bytes[100:200]) {
		t.Fatalf("Range bytes=100-199: %d, %d byte; mong đợi 206 và đúng byte 100–199", resp.status, len(resp.body))
	}
}

// Công cụ không có HTTP/2 vẫn tải được gói qua http/1.1 trên cùng cổng
// (06.1: "tải gói đi h2 hoặc http/1.1").
func TestPackageDownloadOverHTTP1(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	id, _ := enrolledAgent(t, lab, lab.createToken(t, 1))
	cert := id.TLSCertificate()
	client := agentsim.PackageClient(lab.simConfig(""), &cert)
	// Ép http/1.1: chỉ chào "http/1.1" trong ALPN, và TLSNextProto rỗng để
	// Transport không nâng lên h2.
	tr := client.Transport.(*http.Transport).Clone()
	tr.ForceAttemptHTTP2 = false
	tr.TLSClientConfig.NextProtos = []string{"http/1.1"}
	tr.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
	client.Transport = tr

	resp := getPackage(t, client, agentsim.PackageURL(lab.simConfig(""), labPackage), "bytes=100-199")
	if resp.proto != "HTTP/1.1" || resp.status != http.StatusPartialContent || !bytes.Equal(resp.body, lab.packages.bytes[100:200]) {
		t.Fatalf("http/1.1: %s %d, %d byte; mong đợi HTTP/1.1 206 và đúng byte 100–199", resp.proto, resp.status, len(resp.body))
	}
}

// Kết nối bị cắt thật giữa lúc tải: phần đã nhận giữ ở tệp tải dở, lần sau
// agent giả lập tải tiếp từ đó và được gói giống hệt bản gốc.
func TestPackageDownloadResumesAfterInterruption(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	id, _ := enrolledAgent(t, lab, lab.createToken(t, 1))
	checkProxyRange(t, t.Context(), lab, lab.simConfig(""), id)
}

// Gateway bị giết giữa lúc Agent đang tải rồi được khởi động lại ở cùng địa chỉ (06.20 mục
// 14): Agent tự tải tiếp phần còn lại trong cùng một lần gọi, và gói đúng từng byte.
func TestPackageDownloadContinuesAfterGatewayIsKilled(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	id, _ := enrolledAgent(t, lab, lab.createToken(t, 1))
	req := lab.packages.request(t)

	// Proxy giữ lại byte sau 24 KiB đầu, nên Agent chắc chắn đang ở giữa tệp khi Gateway chết.
	proxy := startHoldingProxy(t, lab.gatewayAddr, 24<<10)
	cfg := lab.simConfig("")
	cfg.GatewayAddr = proxy.addr
	clock := gateClock{open: make(chan time.Time)}
	cfg.Clock = clock

	type result struct {
		got agentsim.FetchedPackage
		err error
	}
	done := make(chan result, 1) // Một chỗ, để goroutine thoát cả khi test đã dừng vì lỗi.
	go func() {
		got, err := agentsim.DownloadPackage(t.Context(), cfg, id, req)
		done <- result{got, err}
	}()

	select {
	case <-proxy.held:
	case early := <-done:
		t.Fatalf("lần tải xong trước khi Gateway bị giết: %+v, lỗi %v", early.got, early.err)
	}
	lab.crashGateway()
	proxy.release()
	serveLabGatewayAt(t, lab.gatewayOptions, lab.gatewayAddr)
	close(clock.open) // Chỉ cho Agent thử lại sau khi Gateway mới đã nghe.

	finished := <-done
	require.NoError(t, finished.err)
	require.Positive(t, finished.got.Resumed)
	require.Less(t, finished.got.Resumed, int64(len(lab.packages.bytes)))
	// Không byte nào của tệp phải tải hai lần.
	require.Equal(t, finished.got.Package.Manifest.ContentSize(), finished.got.Downloaded)
	requireLabPackage(t, lab, req)
}

// Phần tải dở là của một bản khác cùng phiên bản: mã băm lộ ra chỗ ghép, và agent giả lập
// tự tải lại từ đầu để được đúng bản mới.
func TestPackageDownloadRestartsWhenPackageChanged(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	id, _ := enrolledAgent(t, lab, lab.createToken(t, 1))
	req := lab.packages.request(t)
	cut := lab.simConfig("")
	cut.GatewayAddr = cuttingProxy(t, lab.gatewayAddr, 24<<10)
	interruptedFetch(t, cut, id, req)

	// Kho thật không cho đổi nội dung của một phiên bản (06.20 Đ4); ở đây đổi bằng tay. Bản
	// mới dài hơn phần đã có nên Range vẫn hợp lệ, và Gateway không biết phần đó là của bản cũ.
	manifest := labManifest()
	manifest.ReleasedAt = manifest.ReleasedAt.Add(time.Hour)
	lab.packages.bytes = bytes.Repeat([]byte("gói mới "), 10<<10)
	lab.packages.publisher.Publish(t, lab.packages.store, manifest, lab.packages.files()...)

	got, err := agentsim.FetchPackage(t.Context(), lab.simConfig(""), id, req)
	require.NoError(t, err)
	require.Greater(t, got.Downloaded, got.Package.Manifest.ContentSize()) // Có một lần tải bị bỏ.
	requireLabPackage(t, lab, req)
}

// Agent giả lập từ chối gói tải qua Gateway thật khi chữ ký số không do khoá nó tin, hoặc khi
// một tệp trong kho bị sửa sau khi ký (06.20 mục 4.3).
func TestAgentRefusesPackageItCannotTrust(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	id, _ := enrolledAgent(t, lab, lab.createToken(t, 1))

	t.Run("chữ ký số của khoá lạ", func(t *testing.T) {
		req := lab.packages.request(t)
		req.Keys = packagetest.NewPublisher(t).Keys(t)
		_, err := agentsim.DownloadPackage(t.Context(), lab.simConfig(""), id, req)
		requirePackageRejected(t, err, packagecontract.ReasonSignature)
	})
	t.Run("tệp sai mã băm", func(t *testing.T) {
		req := lab.packages.request(t)
		tampered := lab.packages.files()
		tampered[0].Data = append([]byte{^tampered[0].Data[0]}, tampered[0].Data[1:]...)
		header := lab.packages.publisher.Sign(t, labManifest(), labPackage.Kind, lab.packages.files()...)
		packagetest.Put(t, lab.packages.store, labManifest(), header, tampered...)
		_, err := agentsim.DownloadPackage(t.Context(), lab.simConfig(""), id, req)
		requirePackageRejected(t, err, packagecontract.ReasonHashMismatch)
		require.NoFileExists(t, filepath.Join(req.Dir, labPackage.File))
	})
}

// Lệnh edr-agent-sim fetch-package chạy trọn đường của người dùng: đọc cấu hình, đăng ký,
// tải, kiểm rồi in một dòng. Không song song vì đặt biến môi trường.
func TestFetchPackageCommand(t *testing.T) {
	lab := startLab(t)
	dir := t.TempDir()
	for name, value := range map[string]string{
		"EDR_AGENT_SIM_GATEWAY_ADDR":     lab.gatewayAddr,
		"EDR_AGENT_SIM_SERVER_NAME":      lab.simConfig("").ServerName,
		"EDR_AGENT_SIM_CA_FILE":          lab.caFile,
		"EDR_AGENT_SIM_STATE_FILE":       filepath.Join(dir, "agent.db"),
		"EDR_AGENT_SIM_ENROLL_TOKEN":     lab.createToken(t, 1),
		"EDR_AGENT_SIM_DOWNLOAD_DIR":     filepath.Join(dir, "downloads"),
		"EDR_AGENT_SIM_PACKAGE_VERSION":  labPackage.Version.String(),
		"EDR_AGENT_SIM_PACKAGE_KEYS_DIR": lab.packages.publisher.KeysDir(),
	} {
		t.Setenv(name, value)
	}
	var out bytes.Buffer
	require.NoError(t, agentsim.Main(t.Context(), []string{"fetch-package"}, &out))

	req := lab.packages.request(t)
	req.Dir = filepath.Join(dir, "downloads", "agent", "1.0.0")
	requireLabPackage(t, lab, req)
	header := lab.packages.publisher.Sign(t, labManifest(), labPackage.Kind, lab.packages.files()...)
	size := len(lab.packages.bytes) + len(lab.packages.files()[1].Data)
	require.Equal(t, fmt.Sprintf("package kind=agent version=1.0.0 content=%x files=2 bytes=%d downloaded=%d resumed=0 dir=%s\n",
		header.ContentID(), size, size, req.Dir), out.String())

	// Khoá của bên phát hành khác: lệnh thất bại và nói rõ vì chữ ký số.
	t.Setenv("EDR_AGENT_SIM_PACKAGE_KEYS_DIR", packagetest.NewPublisher(t).KeysDir())
	out.Reset()
	requirePackageRejected(t, agentsim.Main(t.Context(), []string{"fetch-package"}, &out), packagecontract.ReasonSignature)
	require.Empty(t, out.String())
}

// requirePackageRejected kiểm err là "gói không dùng được" với đúng lý do.
func requirePackageRejected(t *testing.T, err error, reason packagecontract.Reason) {
	t.Helper()
	require.ErrorIs(t, err, agentsim.ErrPackageInvalid)
	var rejected *packagecontract.RejectError
	require.ErrorAs(t, err, &rejected)
	require.Equal(t, reason, rejected.Reason)
}

// Bộ nhận diện đi tuyến /pkg/content/ và được kiểm bằng khoá của loại content (06.20 mục 9.6).
func TestContentPackageHasItsOwnRoute(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	id, _ := enrolledAgent(t, lab, lab.createToken(t, 1))
	manifest := labManifest()
	manifest.Kind, manifest.Version = packagecontract.KindContent, packagecontract.Version{2026, 112, 1}
	lab.packages.publisher.Publish(t, lab.packages.store, manifest, lab.packages.files()...)

	req := lab.packages.request(t)
	req.Kind, req.Version = manifest.Kind, manifest.Version
	got, err := agentsim.FetchPackage(t.Context(), lab.simConfig(""), id, req)
	require.NoError(t, err)
	require.Equal(t, packagecontract.KindContent, got.Package.Manifest.Kind)
	requireLabPackage(t, lab, req)
}

// Qua HTTP/2 và TLS thật, mọi chỗ khác của kho và mọi đường ra ngoài kho đều là 404 (06.20
// mục 3 và 9.6). internal/agentgateway thử nhiều dạng đường dẫn hơn mà không qua mạng.
func TestPackagePathCannotEscapeDirectory(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	id, _ := enrolledAgent(t, lab, lab.createToken(t, 1))
	cert := id.TLSCertificate()
	client := agentsim.PackageClient(lab.simConfig(""), &cert)
	t.Cleanup(client.CloseIdleConnections)
	for _, name := range []string{
		"rules/windows-co-ban/3.0.0/rules.json", ".staging/u1/edr-agent-lab.bin",
		".locked/p1/edr-agent-lab.bin", ".trash/p1/edr-agent-lab.bin", "agent/1.0.0/.hidden",
	} {
		name = filepath.Join(lab.packages.store, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(name), 0o700))
		require.NoError(t, os.WriteFile(name, []byte("không được lộ"), 0o600))
	}

	for _, path := range []string{
		"agent/1.0.0/..%2F..%2F..%2Fsecret.txt", // "/" mã hoá: PathValue giải mã thành "../../../secret.txt"
		"agent/%2e%2e/%2e%2e%2F%2e%2e%2Fsecret.txt",
		"agent/../.locked/p1/edr-agent-lab.bin",
		"agent/1.0.0/.hidden",
		"agent/1.0.0/khong-co.bin",
		"agent/1.0.0/",
		"agent/9.9.9/edr-agent-lab.bin",
		"rules/windows-co-ban/3.0.0/rules.json",
		"rules/3.0.0/rules.json",
		".staging/u1/edr-agent-lab.bin",
		".locked/p1/edr-agent-lab.bin",
		".trash/p1/edr-agent-lab.bin",
	} {
		resp := getPackage(t, client, "https://"+lab.gatewayAddr+"/pkg/"+path, "")
		if resp.status != http.StatusNotFound {
			t.Errorf("GET /pkg/%s: %d (%q), mong đợi 404", path, resp.status, resp.body)
		}
	}
}

// requireLabPackage kiểm thư mục đích của req có đủ các tệp của gói lab, đúng từng byte, kèm
// package.manifest và không dư tệp tải dở nào.
func requireLabPackage(t *testing.T, lab *lab, req agentsim.PackageRequest) {
	t.Helper()
	names := []string{packagecontract.ManifestFileName}
	for _, file := range lab.packages.files() {
		names = append(names, file.Name)
		got, err := os.ReadFile(filepath.Join(req.Dir, file.Name))
		require.NoError(t, err)
		require.True(t, bytes.Equal(file.Data, got), "%s khác bản gốc", file.Name)
	}
	entries, err := os.ReadDir(req.Dir)
	require.NoError(t, err)
	var found []string
	for _, entry := range entries {
		found = append(found, entry.Name())
	}
	require.ElementsMatch(t, names, found)
}

// interruptedFetch cho agent giả lập tải gói lab qua một đường bị cắt sau 24 KiB (tệp chính
// 64 KiB), để lần tải đứt thật giữa chừng.
//
// Tham số:
//   - t:   test đang chạy.
//   - cfg: cấu hình đi qua proxy cắt kết nối.
//   - id:  định danh agent đã đăng ký.
//   - req: gói cần tải; phần đã nhận nằm lại ở req.Dir.
//
// Trả số byte đã có trong tệp tải dở; test dừng nếu lần tải không báo lỗi mạng hoặc tệp tải
// dở rỗng hay đã đủ.
func interruptedFetch(t *testing.T, cfg agentsim.Config, id agentsim.Identity, req agentsim.PackageRequest) int64 {
	t.Helper()
	_, err := agentsim.FetchPackage(t.Context(), cfg, id, req)
	var unavailable *agentsim.PackageUnavailableError
	require.ErrorAs(t, err, &unavailable, "tải qua đường bị cắt phải báo lỗi mạng")
	info, err := os.Stat(filepath.Join(req.Dir, agentsim.PartialFile(labPackage.File)))
	require.NoError(t, err, "không còn tệp tải dở sau khi đứt")
	require.Positive(t, info.Size())
	require.Less(t, info.Size(), int64(64<<10))
	return info.Size()
}

// gateClock là đồng hồ mà mọi lần chờ kết thúc khi open đóng, để test quyết định lúc nào
// Agent được thử lại thay vì chờ thật.
type gateClock struct{ open chan time.Time }

// Now trả giờ thật; bài dùng đồng hồ này không so giờ.
func (gateClock) Now() time.Time { return time.Now() }

// After bỏ qua thời gian chờ và trả kênh open.
func (c gateClock) After(time.Duration) <-chan time.Time { return c.open }

// holdingProxy là proxy TCP đứng giữa Agent và Gateway. Kết nối đầu tiên chuyển đủ limit byte
// về Agent thì đứng yên tới release; mọi kết nối khác chuyển bình thường. Phiên của Agent
// nhận rất ít byte, nên khi phiên và lượt tải cùng đi qua proxy thì limit đủ lớn chọn đúng
// lượt tải.
type holdingProxy struct {
	addr    string        // Địa chỉ Agent nối tới.
	held    chan struct{} // Đóng khi một kết nối đã chuyển đủ limit byte và đang đứng yên.
	release func()        // Cho kết nối đó đóng; gọi nhiều lần không sao.
}

// startHoldingProxy mở holdingProxy tới target. limit tính cả byte bắt tay TLS. Proxy dừng và
// mọi goroutine của nó kết thúc khi test xong.
func startHoldingProxy(t *testing.T, target string, limit int64) *holdingProxy {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	released := make(chan struct{})
	p := &holdingProxy{addr: ln.Addr().String(), held: make(chan struct{}), release: sync.OnceFunc(func() { close(released) })}

	var relays sync.WaitGroup
	var used atomic.Bool // Đã có một kết nối bị giữ; từ đó proxy chỉ còn chuyển byte.
	relay := func(client net.Conn) {
		defer func() { _ = client.Close() }()
		server, err := net.Dial("tcp", target)
		if err != nil {
			return
		}
		defer func() { _ = server.Close() }()
		// Goroutine này dừng khi client đóng: do Agent, hoặc do defer ở trên.
		relays.Go(func() { _, _ = io.Copy(server, client) })
		n, _ := io.CopyN(client, server, limit)
		switch {
		case n < limit: // Một đầu đã đóng.
		case used.CompareAndSwap(false, true):
			close(p.held)
			<-released
		default:
			_, _ = io.Copy(client, server)
		}
	}
	relays.Go(func() {
		for {
			client, err := ln.Accept()
			if err != nil {
				return // Listener đã đóng khi test xong.
			}
			relays.Go(func() { relay(client) })
		}
	})
	t.Cleanup(func() {
		p.release()
		_ = ln.Close()
		relays.Wait()
	})
	return p
}

// cuttingProxy mở một proxy TCP tới target, chuyển nguyên byte hai chiều
// (TLS đi xuyên qua, proxy không giải mã), và đóng kết nối khi chiều server →
// client đã chuyển đủ limit byte: như mạng đứt giữa lúc tải.
//
// Tham số:
//   - t:      test đang chạy; proxy đóng khi test xong.
//   - target: địa chỉ cổng agent thật.
//   - limit:  số byte server → client (cả bắt tay TLS) trước khi cắt.
//
// Trả địa chỉ của proxy.
func cuttingProxy(t *testing.T, target string, limit int64) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			client, err := ln.Accept()
			if err != nil {
				return // listener đã đóng khi test xong
			}
			go func() {
				defer func() { _ = client.Close() }()
				server, err := net.Dial("tcp", target)
				if err != nil {
					return
				}
				defer func() { _ = server.Close() }()
				go func() { _, _ = io.Copy(server, client) }()
				// Hết limit byte thì hàm trả, hai defer đóng cả hai đầu.
				_, _ = io.CopyN(client, server, limit)
			}()
		}
	}()
	return ln.Addr().String()
}

// packageResponse là phản hồi của một GET tải gói.
type packageResponse struct {
	// status: mã HTTP.
	status int
	// proto: giao thức đã dùng ("HTTP/2.0", "HTTP/1.1").
	proto string
	// body: thân phản hồi.
	body []byte
}

// getPackage gửi GET tới url, có thể kèm Range. Đây là request thô của
// test, khác FetchPackage: nó gửi được URL tự dựng (đường dẫn thoát thư
// mục) và Range tuỳ ý.
//
// Tham số:
//   - t:      test đang chạy.
//   - client: HTTP client của agent giả lập (có hoặc không chứng chỉ).
//   - url:    URL đầy đủ, giữ nguyên phần đã mã hoá.
//   - rng:    giá trị header Range; rỗng thì không gửi.
//
// Trả phản hồi; test dừng khi không gửi được hay đọc thân lỗi.
func getPackage(t *testing.T, client *http.Client, url, rng string) packageResponse {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rng != "" {
		req.Header.Set("Range", rng)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return packageResponse{status: resp.StatusCode, proto: resp.Proto, body: body}
}
