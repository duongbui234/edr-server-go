package agentsim

import (
	"bytes"
	"context"
	"crypto/x509"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract/packagetest"
)

// packageGateway là một Gateway giả chỉ có phần tải gói: đọc một thư mục xếp như kho và trả
// bằng http.ServeContent như Gateway thật. intercept cho từng bài xen lỗi vào.
type packageGateway struct {
	store     string // Gốc của kho giả.
	publisher *packagetest.Publisher
	cfg       Config // Trỏ tới máy chủ giả, đồng hồ không chờ thật.
	clock     *steppingClock

	mu       sync.Mutex
	served   int      // Tổng số request đã nhận.
	requests []string // Các request từ lần gọi asked trước: "<tên tệp>" hoặc "<tên tệp> <Range> <If-Range>".
	// intercept trả true khi đã tự trả lời request; nil thì mọi request đi thẳng tới kho.
	// n là thứ tự của request, từ 0, không bị asked đặt lại. Đặt trước khi gửi request đầu.
	intercept func(w http.ResponseWriter, r *http.Request, n int) bool
}

// packageVersion là phiên bản mà mọi bài ở đây được giao.
var packageVersion = packagecontract.Version{1, 1, 0}

// newPackageGateway chạy Gateway giả trên một cổng TLS thật và dừng nó khi test xong.
func newPackageGateway(t *testing.T) *packageGateway {
	t.Helper()
	g := &packageGateway{store: t.TempDir(), publisher: packagetest.NewPublisher(t), clock: &steppingClock{now: time.Unix(0, 0)}}
	server := httptest.NewUnstartedServer(http.HandlerFunc(g.serve))
	server.EnableHTTP2 = true
	server.Config.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError) // Bài cắt kết nối cố ý làm máy chủ kêu.
	server.StartTLS()
	t.Cleanup(server.Close)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	g.cfg = Config{
		GatewayAddr: server.Listener.Addr().String(), ServerName: "example.com", // Tên trong chứng chỉ của httptest.
		RootCAs: roots, Clock: g.clock, Log: slog.New(slog.NewTextHandler(t.Output(), nil)),
		Random: func() float64 { return 0.5 }, // Jitter bằng 0, để so đúng thời gian chờ.
	}
	return g
}

// serve ghi lại request, cho intercept xen vào, rồi trả tệp trong kho.
func (g *packageGateway) serve(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.URL.Path)
	g.mu.Lock()
	n := g.served
	g.served++
	g.requests = append(g.requests, strings.TrimSpace(name+" "+r.Header.Get("Range")+" "+r.Header.Get("If-Range")))
	intercept := g.intercept
	g.mu.Unlock()
	if intercept != nil && intercept(w, r, n) {
		return
	}
	f, err := os.Open(filepath.Join(g.store, filepath.FromSlash(strings.TrimPrefix(r.URL.Path, "/pkg/")))) // #nosec G304 -- kho tạm của test
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.ServeContent(w, r, "", info.ModTime(), f)
}

// asked trả mọi request đã nhận từ lần gọi trước.
func (g *packageGateway) asked() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	requests := g.requests
	g.requests = nil
	return requests
}

// agentPackage trả manifest của gói được giao; Files do packagetest điền.
func agentPackage() packagecontract.Manifest {
	return packagecontract.Manifest{
		Kind: packagecontract.KindAgent, Version: packageVersion, MinServerVersion: packagecontract.Version{0, 6, 0},
		ReleasedAt: time.Date(2027, 1, 11, 2, 0, 0, 0, time.UTC),
	}
}

// packageFiles trả hai tệp mẫu: main.bin dài size byte và một tệp nhỏ.
func packageFiles(size int) []packagetest.Content {
	return []packagetest.Content{
		{Name: "main.bin", Data: bytes.Repeat([]byte("0123456789abcdef"), size/16)},
		{Name: "notes.txt", Data: []byte("ghi chú")},
	}
}

// request dựng yêu cầu tải gói được giao vào một thư mục chưa có.
func (g *packageGateway) request(t *testing.T) PackageRequest {
	t.Helper()
	return PackageRequest{
		Kind: packagecontract.KindAgent, Version: packageVersion, Keys: g.publisher.Keys(t),
		Dir: filepath.Join(t.TempDir(), "agent", "1.1.0"),
	}
}

// requireInstalled kiểm thư mục đích có đúng các tệp của gói và package.manifest, không dư
// tệp tải dở nào.
func requireInstalled(t *testing.T, req PackageRequest, header packagecontract.Header, files []packagetest.Content) {
	t.Helper()
	manifest, err := header.Encode()
	require.NoError(t, err)
	want := map[string]string{packagecontract.ManifestFileName: string(manifest)}
	for _, file := range files {
		want[file.Name] = string(file.Data)
	}
	require.Equal(t, want, readDir(t, req.Dir))
}

// readDir trả tên và nội dung mọi tệp trong dir; rỗng khi chưa có dir.
func readDir(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if !os.IsNotExist(err) {
		require.NoError(t, err)
	}
	got := map[string]string{}
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join(dir, entry.Name())) // #nosec G304 -- thư mục tạm của test
		require.NoError(t, err)
		got[entry.Name()] = string(data)
	}
	return got
}

// requireRejected kiểm err là "gói không dùng được" với đúng lý do.
func requireRejected(t *testing.T, err error, reason packagecontract.Reason, detail string) {
	t.Helper()
	require.ErrorIs(t, err, ErrPackageInvalid)
	var rejected *packagecontract.RejectError
	require.ErrorAs(t, err, &rejected)
	require.Equal(t, reason, rejected.Reason)
	require.Equal(t, detail, rejected.Detail)
}

// TestFetchPackageDownloadsAndVerifiesEveryFile: gói đúng thì đủ tệp nằm ở thư mục đích; tải
// lại lần nữa chỉ hỏi package.manifest.
func TestFetchPackageDownloadsAndVerifiesEveryFile(t *testing.T) {
	g := newPackageGateway(t)
	files := packageFiles(64 << 10)
	header, _ := g.publisher.Publish(t, g.store, agentPackage(), files...)
	req := g.request(t)
	id := header.ContentID()
	req.ContentID = id[:]

	got, err := FetchPackage(t.Context(), g.cfg, Identity{}, req)
	require.NoError(t, err)
	require.Equal(t, packageVersion, got.Package.Manifest.Version)
	require.Equal(t, got.Package.Manifest.ContentSize(), got.Downloaded)
	require.Zero(t, got.Resumed)
	requireInstalled(t, req, header, files)
	require.Equal(t, []string{"package.manifest", "main.bin", "notes.txt"}, g.asked())

	got, err = FetchPackage(t.Context(), g.cfg, Identity{}, req)
	require.NoError(t, err)
	require.Zero(t, got.Downloaded)
	requireInstalled(t, req, header, files)
	require.Equal(t, []string{"package.manifest"}, g.asked())
}

// TestFetchPackageSkipsFilesCopiedFromTheOldVersion: phía gọi chép trước tệp không đổi từ bản
// cũ thì chỉ tệp khác được tải (06.20 mục 4.3 bước 4). Tệp chép nhầm bản khác vẫn được thay.
func TestFetchPackageSkipsFilesCopiedFromTheOldVersion(t *testing.T) {
	g := newPackageGateway(t)
	files := packageFiles(1 << 10)
	header, _ := g.publisher.Publish(t, g.store, agentPackage(), files...)
	req := g.request(t)
	require.NoError(t, os.MkdirAll(req.Dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(req.Dir, "main.bin"), files[0].Data, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(req.Dir, "notes.txt"), []byte("bản cũ!"), 0o600))

	_, err := FetchPackage(t.Context(), g.cfg, Identity{}, req)
	require.NoError(t, err)
	requireInstalled(t, req, header, files)
	require.Equal(t, []string{"package.manifest", "notes.txt"}, g.asked())
}

// TestFetchPackageRefusesPackagesItWasNotGiven: chữ ký số sai, hoặc ký đúng nhưng không phải
// gói được giao, thì bị từ chối sau đúng một lần tải lại và chưa ghi gì ra đĩa.
func TestFetchPackageRefusesPackagesItWasNotGiven(t *testing.T) {
	files := packageFiles(1 << 10)
	for _, tc := range []struct {
		name string
		// arrange đặt gói vào kho và sửa yêu cầu nếu cần.
		arrange func(t *testing.T, g *packageGateway, req *PackageRequest)
		reason  packagecontract.Reason
		detail  string
	}{
		{"khoá Agent không biết", func(t *testing.T, g *packageGateway, _ *PackageRequest) {
			packagetest.NewPublisher(t).Publish(t, g.store, agentPackage(), files...)
		}, packagecontract.ReasonSignature, ""},
		{"khoá của loại gói khác", func(t *testing.T, g *packageGateway, _ *PackageRequest) {
			header := g.publisher.Sign(t, agentPackage(), packagecontract.KindRules, files...)
			packagetest.Put(t, g.store, agentPackage(), header, files...)
		}, packagecontract.ReasonWrongKey, ""},
		{"manifest bị sửa sau khi ký", func(t *testing.T, g *packageGateway, _ *PackageRequest) {
			header := g.publisher.Sign(t, agentPackage(), packagecontract.KindAgent, files...)
			header.Manifest[len(header.Manifest)-1] ^= 1
			packagetest.Put(t, g.store, agentPackage(), header, files...)
		}, packagecontract.ReasonSignature, ""},
		{"bản cũ hơn dưới tên phiên bản được giao", func(t *testing.T, g *packageGateway, _ *PackageRequest) {
			old := agentPackage()
			old.Version = packagecontract.Version{1, 0, 0}
			header := g.publisher.Sign(t, old, packagecontract.KindAgent, files...)
			packagetest.Put(t, g.store, agentPackage(), header, files...)
		}, packagecontract.ReasonManifest, "version"},
		{"gói loại khác ở tuyến của gói Agent", func(t *testing.T, g *packageGateway, _ *PackageRequest) {
			content := agentPackage()
			content.Kind = packagecontract.KindContent
			header := g.publisher.Sign(t, content, packagecontract.KindContent, files...)
			packagetest.Put(t, g.store, agentPackage(), header, files...)
		}, packagecontract.ReasonManifest, "kind"},
		{"nội dung khác mã server giao", func(t *testing.T, g *packageGateway, req *PackageRequest) {
			g.publisher.Publish(t, g.store, agentPackage(), files...)
			req.ContentID = make([]byte, 32)
		}, packagecontract.ReasonManifest, ""},
		{"không phải gói cập nhật", func(t *testing.T, g *packageGateway, _ *PackageRequest) {
			_, dir := g.publisher.Publish(t, g.store, agentPackage(), files...)
			require.NoError(t, os.WriteFile(filepath.Join(dir, packagecontract.ManifestFileName), []byte("<html>lỗi</html>"), 0o600))
		}, packagecontract.ReasonFormat, ""},
		{"package.manifest dài hơn trần", func(t *testing.T, g *packageGateway, _ *PackageRequest) {
			header, dir := g.publisher.Publish(t, g.store, agentPackage(), files...)
			data, err := header.Encode()
			require.NoError(t, err)
			data = append(data, make([]byte, packagecontract.MaxHeaderBytes)...)
			require.NoError(t, os.WriteFile(filepath.Join(dir, packagecontract.ManifestFileName), data, 0o600))
		}, packagecontract.ReasonFormat, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newPackageGateway(t)
			req := g.request(t)
			tc.arrange(t, g, &req)

			// Qua DownloadPackage: gói sai là lỗi vĩnh viễn nên không được chờ rồi thử tiếp.
			_, err := DownloadPackage(t.Context(), g.cfg, Identity{}, req)
			requireRejected(t, err, tc.reason, tc.detail)
			require.Equal(t, []string{"package.manifest", "package.manifest"}, g.asked())
			require.NoDirExists(t, req.Dir)
			require.Empty(t, g.clock.waited)
		})
	}
}

// TestFetchPackageRetriesManifestOnce: package.manifest đọc trúng lúc server đang thay thì lần
// tải lại lấy được bản đúng.
func TestFetchPackageRetriesManifestOnce(t *testing.T) {
	g := newPackageGateway(t)
	files := packageFiles(1 << 10)
	header, _ := g.publisher.Publish(t, g.store, agentPackage(), files...)
	g.intercept = func(w http.ResponseWriter, _ *http.Request, n int) bool {
		if n == 0 {
			_, _ = io.WriteString(w, "hỏng")
		}
		return n == 0
	}
	req := g.request(t)
	_, err := FetchPackage(t.Context(), g.cfg, Identity{}, req)
	require.NoError(t, err)
	requireInstalled(t, req, header, files)
}

// TestFetchPackageRefusesWrongFileContent: chữ ký số đúng nhưng tệp trong kho bị sửa. Agent
// tải lại từ đầu đúng một lần rồi dừng, và không để tệp sai nào mang tên thật.
func TestFetchPackageRefusesWrongFileContent(t *testing.T) {
	files := packageFiles(1 << 10)
	good := files[0].Data
	for _, tc := range []struct {
		name   string
		data   []byte // Nội dung thật sự nằm trong kho.
		reason packagecontract.Reason
	}{
		{"đổi một byte", append([]byte("X"), good[1:]...), packagecontract.ReasonHashMismatch},
		{"thiếu byte cuối", good[:len(good)-1], packagecontract.ReasonSizeMismatch},
		{"thừa rất nhiều byte", append(bytes.Clone(good), make([]byte, 1<<20)...), packagecontract.ReasonSizeMismatch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newPackageGateway(t)
			_, dir := g.publisher.Publish(t, g.store, agentPackage(), files...)
			require.NoError(t, os.WriteFile(filepath.Join(dir, "main.bin"), tc.data, 0o600))
			req := g.request(t)

			got, err := DownloadPackage(t.Context(), g.cfg, Identity{}, req)
			requireRejected(t, err, tc.reason, "main.bin")
			require.Equal(t, []string{"package.manifest", "main.bin", "main.bin"}, g.asked())
			require.Empty(t, readDir(t, req.Dir))
			require.LessOrEqual(t, got.Downloaded, int64(2*(len(good)+1))) // Không nhận quá cỡ trong manifest.
			require.Empty(t, g.clock.waited)
		})
	}
}

// TestFetchPackageResumesFromPartialFile: kết nối đứt giữa chừng thì phần đã nhận còn lại, và
// lần sau chỉ xin phần thiếu với If-Range là giờ phát hành đã ký.
func TestFetchPackageResumesFromPartialFile(t *testing.T) {
	const have = 48 << 10
	g := newPackageGateway(t)
	files := packageFiles(64 << 10)
	header, _ := g.publisher.Publish(t, g.store, agentPackage(), files...)
	g.intercept = func(w http.ResponseWriter, r *http.Request, n int) bool {
		if n != 1 { // Request 0 là package.manifest, 1 là main.bin.
			return false
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(files[0].Data)))
		_, _ = w.Write(files[0].Data[:have])
		require.NoError(t, http.NewResponseController(w).Flush())
		panic(http.ErrAbortHandler) // Đóng ngang phản hồi, như Gateway bị giết.
	}
	req := g.request(t)

	got, err := FetchPackage(t.Context(), g.cfg, Identity{}, req)
	var unavailable *PackageUnavailableError
	require.ErrorAs(t, err, &unavailable)
	require.Equal(t, int64(have), got.Downloaded)
	// Chưa có package.manifest: gói chưa đủ.
	require.Equal(t, map[string]string{PartialFile("main.bin"): string(files[0].Data[:have])}, readDir(t, req.Dir))
	g.asked()

	got, err = FetchPackage(t.Context(), g.cfg, Identity{}, req)
	require.NoError(t, err)
	require.Equal(t, int64(have), got.Resumed)
	require.Equal(t, got.Package.Manifest.ContentSize()-have, got.Downloaded)
	requireInstalled(t, req, header, files)
	require.Equal(t, []string{"package.manifest", "main.bin bytes=49152- Mon, 11 Jan 2027 02:00:00 GMT", "notes.txt"}, g.asked())
}

// TestFetchPackageRecoversFromUnusablePartialFile: phần tải dở không nối tiếp được thì Agent
// tự tải lại từ đầu, không bao giờ ghép byte của hai bản.
func TestFetchPackageRecoversFromUnusablePartialFile(t *testing.T) {
	files := packageFiles(64 << 10)
	good := files[0].Data
	for _, tc := range []struct {
		name    string
		partial []byte
		touch   bool // Giờ sửa của tệp trong kho khác giờ phát hành.
		asked   []string
		resumed int64
	}{
		{
			name: "tệp trong kho có giờ sửa khác", partial: good[:1000], touch: true,
			// Gateway trả 200 cả tệp ngay ở lần hỏi đó.
			asked: []string{"main.bin bytes=1000- Mon, 11 Jan 2027 02:00:00 GMT"},
		},
		{
			name: "phần đầu là của tệp khác", partial: bytes.Repeat([]byte("x"), 1000), resumed: 1000,
			asked: []string{"main.bin bytes=1000- Mon, 11 Jan 2027 02:00:00 GMT", "main.bin"},
		},
		{name: "dài hơn tệp thật", partial: append(bytes.Clone(good), 'x'), resumed: int64(len(good) + 1), asked: []string{"main.bin"}},
		{name: "đủ byte, chưa kịp đổi tên", partial: good, resumed: int64(len(good))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newPackageGateway(t)
			header, dir := g.publisher.Publish(t, g.store, agentPackage(), files...)
			if tc.touch {
				later := agentPackage().ReleasedAt.Add(time.Hour)
				require.NoError(t, os.Chtimes(filepath.Join(dir, "main.bin"), later, later))
			}
			req := g.request(t)
			require.NoError(t, os.MkdirAll(req.Dir, 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(req.Dir, PartialFile("main.bin")), tc.partial, 0o600))

			got, err := FetchPackage(t.Context(), g.cfg, Identity{}, req)
			require.NoError(t, err)
			require.Equal(t, tc.resumed, got.Resumed)
			requireInstalled(t, req, header, files)
			require.Equal(t, append(append([]string{"package.manifest"}, tc.asked...), "notes.txt"), g.asked())
		})
	}
}

// TestFetchPackageRefusesWrongRange: Gateway trả đoạn khác đoạn được hỏi thì không được nối
// vào; Agent tải lại từ đầu.
func TestFetchPackageRefusesWrongRange(t *testing.T) {
	files := packageFiles(1 << 10)
	for name, reply := range map[string]func(w http.ResponseWriter){
		"206 từ byte khác": func(w http.ResponseWriter) {
			w.Header().Set("Content-Range", "bytes 0-1023/1024")
			w.WriteHeader(http.StatusPartialContent)
		},
		"206 thiếu Content-Range": func(w http.ResponseWriter) { w.WriteHeader(http.StatusPartialContent) },
		"416":                     func(w http.ResponseWriter) { w.WriteHeader(http.StatusRequestedRangeNotSatisfiable) },
	} {
		t.Run(name, func(t *testing.T) {
			g := newPackageGateway(t)
			header, _ := g.publisher.Publish(t, g.store, agentPackage(), files...)
			g.intercept = func(w http.ResponseWriter, r *http.Request, _ int) bool {
				if r.Header.Get("Range") == "" {
					return false
				}
				reply(w)
				return true
			}
			req := g.request(t)
			require.NoError(t, os.MkdirAll(req.Dir, 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(req.Dir, PartialFile("main.bin")), files[0].Data[:100], 0o600))

			got, err := FetchPackage(t.Context(), g.cfg, Identity{}, req)
			require.NoError(t, err)
			require.Zero(t, got.Resumed)
			requireInstalled(t, req, header, files)
		})
	}
}

// TestFetchPackageSeparatesErrorsByWhatToDoNext: mỗi mã trả của Gateway thành đúng loại lỗi
// để phía gọi biết dừng hẳn, báo lỗi, hay chờ rồi thử lại.
func TestFetchPackageSeparatesErrorsByWhatToDoNext(t *testing.T) {
	g := newPackageGateway(t)
	status, header := 0, http.Header{}
	g.intercept = func(w http.ResponseWriter, _ *http.Request, _ int) bool {
		for name, values := range header {
			w.Header()[name] = values
		}
		w.WriteHeader(status)
		return true
	}
	for _, tc := range []struct {
		name       string
		status     int
		header     http.Header
		target     error         // Lỗi mà errors.Is phải nhận ra; nil thì không có.
		retry      bool          // Là PackageUnavailableError.
		retryAfter time.Duration // RetryAfter của nó.
	}{
		{name: "không chứng chỉ", status: http.StatusUnauthorized},
		{name: "đã thu hồi", status: http.StatusForbidden, target: ErrCertRevoked},
		{name: "không có gói", status: http.StatusNotFound, target: ErrPackageNotFound},
		{name: "bận", status: http.StatusServiceUnavailable, header: http.Header{"Retry-After": {"7"}}, retry: true, retryAfter: 7 * time.Second},
		{name: "bận, Retry-After không đọc được", status: http.StatusServiceUnavailable, header: http.Header{"Retry-After": {"-1"}}, retry: true},
		{name: "lỗi máy chủ", status: http.StatusInternalServerError, retry: true},
		// Không đi theo: hợp đồng không có chuyển hướng.
		{name: "chuyển hướng", status: http.StatusFound, header: http.Header{"Location": {"/pkg/content/1.1.0/package.manifest"}}},
		{name: "206 khi không hỏi Range", status: http.StatusPartialContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, header = tc.status, tc.header
			g.asked()
			_, err := FetchPackage(t.Context(), g.cfg, Identity{}, g.request(t))
			require.Error(t, err)
			require.NotErrorIs(t, err, ErrPackageInvalid)
			for _, sentinel := range []error{ErrCertRevoked, ErrPackageNotFound} {
				if sentinel == tc.target { //nolint:errorlint // So đúng biến sentinel của bảng.
					require.ErrorIs(t, err, sentinel)
				} else {
					require.NotErrorIs(t, err, sentinel)
				}
			}
			var unavailable *PackageUnavailableError
			if tc.retry {
				require.ErrorAs(t, err, &unavailable)
				require.Equal(t, tc.retryAfter, unavailable.RetryAfter)
			} else {
				require.NotErrorAs(t, err, &unavailable)
			}
			require.Len(t, g.asked(), 1)
		})
	}
}

// TestFetchPackageChecksRequestBeforeConnecting: loại gói không có tuyến tải và proxy viết
// sai là lỗi cấu hình, không phải lỗi mạng để thử lại.
func TestFetchPackageChecksRequestBeforeConnecting(t *testing.T) {
	g := newPackageGateway(t)
	req := g.request(t)
	req.Kind = packagecontract.KindRules
	_, err := FetchPackage(t.Context(), g.cfg, Identity{}, req)
	require.ErrorContains(t, err, "rules")

	badProxy := g.cfg
	badProxy.ProxyURL = "ftp://proxy"
	_, err = DownloadPackage(t.Context(), badProxy, Identity{}, g.request(t))
	require.ErrorContains(t, err, "EDR_AGENT_SIM_PROXY_URL")
	require.Empty(t, g.asked())
	require.Empty(t, g.clock.waited)
}

// TestDownloadPackageKeepsGoingUntilComplete: Gateway bận rồi đứt nhiều lần; Agent chờ đúng
// lịch, tải tiếp phần còn lại và cuối cùng có gói đúng.
func TestDownloadPackageKeepsGoingUntilComplete(t *testing.T) {
	const chunk = 20 << 10
	g := newPackageGateway(t)
	files := packageFiles(64 << 10)
	header, _ := g.publisher.Publish(t, g.store, agentPackage(), files...)
	g.intercept = func(w http.ResponseWriter, r *http.Request, n int) bool {
		if n < 2 { // Hai lần đầu Gateway chưa nạp xong danh sách thu hồi.
			w.Header().Set("Retry-After", "5")
			w.WriteHeader(http.StatusServiceUnavailable)
			return true
		}
		if filepath.Base(r.URL.Path) != "main.bin" {
			return false
		}
		// Mỗi kết nối chỉ sống được chunk byte.
		from := 0
		if rng := r.Header.Get("Range"); rng != "" {
			var err error
			from, err = strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(rng, "bytes="), "-"))
			require.NoError(t, err)
		}
		rest := files[0].Data[from:]
		if len(rest) <= chunk {
			return false
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(rest)))
		if from > 0 {
			w.Header().Set("Content-Range", "bytes "+strconv.Itoa(from)+"-65535/65536")
			w.WriteHeader(http.StatusPartialContent)
		}
		_, _ = w.Write(rest[:chunk])
		require.NoError(t, http.NewResponseController(w).Flush())
		panic(http.ErrAbortHandler)
	}
	req := g.request(t)

	got, err := DownloadPackage(t.Context(), g.cfg, Identity{}, req)
	require.NoError(t, err)
	requireInstalled(t, req, header, files)
	require.Equal(t, got.Package.Manifest.ContentSize(), got.Downloaded) // Mỗi byte chỉ tải một lần.
	require.Equal(t, int64((1+2+3)*chunk), got.Resumed)
	require.Equal(t, []time.Duration{
		5 * time.Second, 5 * time.Second, // Theo Retry-After, dài hơn lịch của Agent.
		time.Second, time.Second, time.Second, // Lần nào cũng nhận thêm byte nên lịch về bước đầu.
	}, g.clock.waited)
}

// cancelClock huỷ ctx đúng lúc Agent bắt đầu chờ, như hết hạn giữa hai lần thử.
type cancelClock struct {
	steppingClock
	cancel context.CancelFunc
}

// After huỷ ctx và trả một kênh không bao giờ có giá trị.
func (c *cancelClock) After(time.Duration) <-chan time.Time {
	c.cancel()
	return nil
}

// TestDownloadPackageStopsWithContext: Gateway hỏng hẳn thì vòng thử lại dừng theo ctx và lỗi
// vẫn nói lần thử cuối hỏng vì gì.
func TestDownloadPackageStopsWithContext(t *testing.T) {
	g := newPackageGateway(t)
	g.intercept = func(w http.ResponseWriter, _ *http.Request, _ int) bool {
		w.WriteHeader(http.StatusBadGateway)
		return true
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	g.cfg.Clock = &cancelClock{cancel: cancel}

	_, err := DownloadPackage(ctx, g.cfg, Identity{}, g.request(t))
	require.ErrorIs(t, err, context.Canceled)
	require.ErrorContains(t, err, "502")
	require.Len(t, g.asked(), 1)
}

// TestPackageRequestRejectsBadConfiguration: lệnh fetch-package báo biến nào sai trước khi
// đăng ký hay kết nối, và không chạy khi thiếu khoá cho loại gói được giao.
func TestPackageRequestRejectsBadConfiguration(t *testing.T) {
	keys := packagetest.NewPublisher(t).KeysDir()
	good := CLIConfig{PackageKind: "agent", PackageVersion: "1.1.0", PackageKeysDir: keys, DownloadDir: "/tai-ve"}
	req, err := packageRequest(good)
	require.NoError(t, err)
	require.Equal(t, "/tai-ve/agent/1.1.0", req.Dir)
	require.NotEmpty(t, req.Keys.For(packagecontract.KindAgent))

	for _, tc := range []struct {
		name   string
		change func(t *testing.T, cfg *CLIConfig)
		want   string
	}{
		{"loại không tải được", func(_ *testing.T, cfg *CLIConfig) { cfg.PackageKind = "rules" }, "EDR_AGENT_SIM_PACKAGE_KIND"},
		{"chưa đặt phiên bản", func(_ *testing.T, cfg *CLIConfig) { cfg.PackageVersion = "" }, "EDR_AGENT_SIM_PACKAGE_VERSION"},
		{"phiên bản là đường dẫn", func(_ *testing.T, cfg *CLIConfig) { cfg.PackageVersion = "../1.0" }, "EDR_AGENT_SIM_PACKAGE_VERSION"},
		{"không có thư mục khoá", func(_ *testing.T, cfg *CLIConfig) { cfg.PackageKeysDir += "/khong-co" }, "EDR_AGENT_SIM_PACKAGE_KEYS_DIR"},
		{"thư mục khoá rỗng", func(t *testing.T, cfg *CLIConfig) { cfg.PackageKeysDir = t.TempDir() }, "không có khoá công khai nào"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := good
			tc.change(t, &cfg)
			_, err := packageRequest(cfg)
			require.ErrorContains(t, err, tc.want)
		})
	}
}
