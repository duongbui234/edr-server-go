package agentgateway

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract/packagetest"
)

// testReleasedAt là giờ phát hành của các gói thử; Last-Modified phải ra đúng giờ này.
var testReleasedAt = time.Date(2027, 1, 11, 2, 0, 0, 0, time.UTC)

// packageStore là một kho gói thử và cổng tải gói đọc nó, không qua mạng.
type packageStore struct {
	dir         string // Gốc của kho, như volume package-store.
	publisher   *packagetest.Publisher
	revocations *RevocationList   // Đã nạp, rỗng; bài về thu hồi sửa thẳng.
	leaf        *x509.Certificate // Chứng chỉ Agent mà mọi request mang.
	packages    *packageHandler   // Phần tải gói sau handler; bài về giới hạn thay bộ đếm của nó.
	handler     http.Handler
}

// newPackageStore dựng kho rỗng và handler thật của cổng agent (routeRequests), để bài thử
// đi qua cả phần chọn tuyến lẫn phần đọc kho.
func newPackageStore(t *testing.T) *packageStore {
	t.Helper()
	uri, err := url.Parse(enrollcontract.AgentURIPrefix + uuid.NewString())
	require.NoError(t, err)
	s := &packageStore{
		dir: t.TempDir(), publisher: packagetest.NewPublisher(t),
		revocations: NewRevocationList(nil, RevocationOptions{MaxStaleness: time.Hour}),
		leaf:        &x509.Certificate{SerialNumber: big.NewInt(7), URIs: []*url.URL{uri}},
	}
	s.revocations.loaded, s.revocations.refreshedAt = true, time.Now()
	root, err := os.OpenRoot(s.dir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = root.Close() })
	s.packages = &packageHandler{
		root: root, revocations: s.revocations, log: slog.New(slog.NewTextHandler(t.Output(), nil)),
		downloads: newDownloadLimiter(32, time.Now, nil), // Mặc định của cấu hình; giới hạn thử ở download_limit_test.go.
	}
	s.handler = routeRequests(grpc.NewServer(), s.packages)
	return s
}

// publish đặt một gói hai tệp vào kho và trả thư mục của nó.
func (s *packageStore) publish(t *testing.T, kind packagecontract.Kind, version packagecontract.Version, data []byte) string {
	t.Helper()
	manifest := packagecontract.Manifest{Kind: kind, Version: version, MinServerVersion: packagecontract.Version{0, 6, 0}, ReleasedAt: testReleasedAt}
	files := []packagetest.Content{{Name: "main.bin", Data: data}, {Name: "notes.txt", Data: []byte("ghi chú")}}
	if kind == packagecontract.KindRules {
		manifest.Name, manifest.Title = "windows-co-ban", "Luật Windows cơ bản"
		files = []packagetest.Content{{Name: packagecontract.RulesFileName, Data: data}}
	}
	_, dir := s.publisher.Publish(t, s.dir, manifest, files...)
	return dir
}

// request dựng một GET mang chứng chỉ Agent. target là đường dẫn đúng như trên dây.
func (s *packageStore) request(target string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, target, nil)
	r.TLS = &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{s.leaf}}}
	return r
}

// get gửi một GET tới handler và trả phản hồi đã ghi.
func (s *packageStore) get(target string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, s.request(target))
	return w
}

// TestPackagesServeBothKinds: gói Agent và bộ nhận diện đều tải được từng tệp, gồm cả phần
// đầu có chữ ký số, với Range, If-Range và HEAD (06.20 mục 9.6).
func TestPackagesServeBothKinds(t *testing.T) {
	s := newPackageStore(t)
	data := bytes.Repeat([]byte("0123456789"), 100)
	for _, tc := range []struct {
		name    string
		kind    packagecontract.Kind
		version packagecontract.Version
		base    string // Phần đường dẫn trước tên tệp, viết tay theo 06.20.
	}{
		{"gói Agent", packagecontract.KindAgent, packagecontract.Version{1, 1, 0}, "/pkg/agent/1.1.0/"},
		{"bộ nhận diện", packagecontract.KindContent, packagecontract.Version{2026, 112, 1}, "/pkg/content/2026.112.1/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := s.publish(t, tc.kind, tc.version, data)

			whole := s.get(tc.base + "main.bin")
			require.Equal(t, http.StatusOK, whole.Code)
			require.Equal(t, data, whole.Body.Bytes())
			require.Equal(t, "application/octet-stream", whole.Header().Get("Content-Type"))
			// Agent dựa vào giá trị này khi tải tiếp, nên nó phải là giờ phát hành đã ký.
			require.Equal(t, testReleasedAt.Format(http.TimeFormat), whole.Header().Get("Last-Modified"))

			manifest, err := os.ReadFile(filepath.Join(dir, packagecontract.ManifestFileName))
			require.NoError(t, err)
			require.Equal(t, manifest, s.get(tc.base+"package.manifest").Body.Bytes())

			ranged := s.request(tc.base + "main.bin")
			ranged.Header.Set("Range", "bytes=990-")
			ranged.Header.Set("If-Range", testReleasedAt.Format(http.TimeFormat))
			w := httptest.NewRecorder()
			s.handler.ServeHTTP(w, ranged)
			require.Equal(t, http.StatusPartialContent, w.Code)
			require.Equal(t, "bytes 990-999/1000", w.Header().Get("Content-Range"))
			require.Equal(t, data[990:], w.Body.Bytes())

			head := s.request(tc.base + "main.bin")
			head.Method = http.MethodHead
			w = httptest.NewRecorder()
			s.handler.ServeHTTP(w, head)
			require.Equal(t, http.StatusOK, w.Code)
			require.Equal(t, "1000", w.Header().Get("Content-Length"))
			require.Empty(t, w.Body.Bytes())
		})
	}
}

// TestPackagesHideTheRestOfTheStore: mọi thứ khác trong kho đều là 404, kể cả khi tệp có
// thật ở đó: gói luật, gói chưa kiểm xong, gói bị khoá, gói đang xoá (06.20 mục 3).
func TestPackagesHideTheRestOfTheStore(t *testing.T) {
	s := newPackageStore(t)
	secret := []byte("không được lộ")
	served := s.publish(t, packagecontract.KindAgent, packagecontract.Version{1, 1, 0}, []byte("gói thật"))
	s.publish(t, packagecontract.KindRules, packagecontract.Version{3, 0, 0}, secret)
	for _, name := range []string{
		".staging/u1/main.bin", ".locked/p1/main.bin", ".trash/p1/main.bin",
		"agent/.staging/main.bin", "agent/1.1.0/.hidden", "agent/1.1.0/thu-muc/main.bin",
		"agent/nhap/main.bin",    // Thư mục có tên không phải phiên bản.
		"rules/3.0.0/rules.json", // Tới được bằng /pkg/content/ nếu đi theo liên kết mềm dưới đây.
		"goc.bin",                // Tệp nằm ngay gốc kho.
	} {
		name = filepath.Join(s.dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(name), 0o700))
		require.NoError(t, os.WriteFile(name, secret, 0o600))
	}
	// Tệp nằm cạnh kho, chỉ tới được bằng cách thoát ra ngoài.
	outside := filepath.Join(t.TempDir(), "ngoai.bin")
	require.NoError(t, os.WriteFile(outside, secret, 0o600))
	// Liên kết mềm trỏ trong và ngoài kho, ở cả tầng phiên bản lẫn tầng tệp.
	require.NoError(t, os.Symlink("../.locked/p1", filepath.Join(s.dir, "agent", "9.9.9")))
	require.NoError(t, os.Symlink("../../.locked/p1/main.bin", filepath.Join(served, "trong.bin")))
	require.NoError(t, os.Symlink(outside, filepath.Join(served, "ngoai.bin")))
	require.NoError(t, os.Symlink("rules", filepath.Join(s.dir, "content"))) // Cả tuyến content trỏ sang gói luật.

	require.Equal(t, http.StatusOK, s.get("/pkg/agent/1.1.0/main.bin").Code) // Kho vẫn phục vụ gói thật.

	for name, target := range map[string]string{
		"gói luật":                         "/pkg/rules/windows-co-ban/3.0.0/rules.json",
		"gói luật, đủ ba đoạn":             "/pkg/rules/windows-co-ban/3.0.0",
		"đang nhận":                        "/pkg/.staging/u1/main.bin",
		"bị khoá":                          "/pkg/.locked/p1/main.bin",
		"đang xoá":                         "/pkg/.trash/p1/main.bin",
		"thư mục chấm trong agent":         "/pkg/agent/.staging/main.bin",
		"lùi ra bằng ..":                   "/pkg/agent/../.locked/p1/main.bin",
		"lùi ra bằng %2e%2e":               "/pkg/agent/%2e%2e/.locked/p1/main.bin",
		"phiên bản là .. đã mã hoá":        "/pkg/agent/%2e%2e%2f.locked%2fp1/main.bin",
		"tên tệp mang đường dẫn":           "/pkg/agent/1.1.0/..%2f..%2f.locked%2fp1%2fmain.bin",
		"tên tệp mang đường dẫn tuyệt đối": "/pkg/agent/1.1.0/%2fetc%2fpasswd",
		"dấu gạch ngược":                   "/pkg/agent/1.1.0/..%5c..%5cgoc.bin",
		"byte 0 trong tên":                 "/pkg/agent/1.1.0/main.bin%00",
		"hai dấu gạch chéo":                "/pkg/agent//1.1.0/main.bin",
		"tệp ẩn":                           "/pkg/agent/1.1.0/.hidden",
		"danh sách thư mục gói":            "/pkg/agent/1.1.0/",
		"danh sách phiên bản":              "/pkg/agent/",
		"thư mục con":                      "/pkg/agent/1.1.0/thu-muc",
		"tệp trong thư mục con":            "/pkg/agent/1.1.0/thu-muc/main.bin",
		"thư mục không phải phiên bản":     "/pkg/agent/nhap/main.bin",
		"cách viết khác của phiên bản":     "/pkg/agent/01.1.0/main.bin",
		"tệp ở gốc kho":                    "/pkg/goc.bin",
		"liên kết mềm tới gói bị khoá":     "/pkg/agent/9.9.9/main.bin",
		"liên kết mềm tới tệp trong kho":   "/pkg/agent/1.1.0/trong.bin",
		"liên kết mềm ra ngoài kho":        "/pkg/agent/1.1.0/ngoai.bin",
		"thư mục content là liên kết mềm":  "/pkg/content/3.0.0/rules.json",
		"tệp không có":                     "/pkg/agent/1.1.0/khong-co.bin",
		"phiên bản không có":               "/pkg/agent/8.8.8/main.bin",
	} {
		t.Run(name, func(t *testing.T) {
			w := s.get(target)
			require.Equal(t, http.StatusNotFound, w.Code, target)
			require.NotContains(t, w.Body.String(), string(secret))
		})
	}
}

// movingWriter chạy move ngay sau khi phần thân đầu tiên được ghi, tức giữa lúc một lần tải
// đang dở.
type movingWriter struct {
	*httptest.ResponseRecorder
	move func()
}

// Write ghi phần thân rồi chạy move đúng một lần.
func (w *movingWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseRecorder.Write(p)
	if w.move != nil {
		w.move()
		w.move = nil
	}
	return n, err
}

// TestPackagesFinishDownloadAfterPackageMovesAway: gói bị khoá hay bị xoá giữa lúc một Agent
// đang tải. Lần tải đang dở nhận đủ byte của đúng bản cũ; lần sau là 404.
func TestPackagesFinishDownloadAfterPackageMovesAway(t *testing.T) {
	s := newPackageStore(t)
	// 1 MiB: dài hơn nhiều so với một lần đọc của ServeContent, nên move chạy giữa chừng.
	data := bytes.Repeat([]byte("0123456789abcdef"), 1<<16)
	dir := s.publish(t, packagecontract.KindAgent, packagecontract.Version{1, 1, 0}, data)

	trash := filepath.Join(s.dir, ".trash", "p1")
	require.NoError(t, os.MkdirAll(filepath.Dir(trash), 0o700))
	w := &movingWriter{ResponseRecorder: httptest.NewRecorder(), move: func() {
		require.NoError(t, os.Rename(dir, trash))
		require.NoError(t, os.RemoveAll(trash))
	}}
	s.handler.ServeHTTP(w, s.request("/pkg/agent/1.1.0/main.bin"))
	require.Nil(t, w.move) // Gói đã bị dời thật giữa lúc tải.
	require.Equal(t, http.StatusOK, w.Code)
	require.True(t, bytes.Equal(data, w.Body.Bytes()))

	require.Equal(t, http.StatusNotFound, s.get("/pkg/agent/1.1.0/main.bin").Code)
}

// TestPackagesCheckCertificateOnEveryRoute: tuyến nào cũng kiểm chứng chỉ trước khi nhìn vào
// kho, nên người không có quyền không dò được gói nào có hay không.
func TestPackagesCheckCertificateOnEveryRoute(t *testing.T) {
	for _, base := range []string{"/pkg/agent/1.1.0/", "/pkg/content/1.1.0/"} {
		for _, file := range []string{"main.bin", "khong-co.bin"} {
			t.Run(base+file, func(t *testing.T) {
				s := newPackageStore(t)
				s.publish(t, packagecontract.KindAgent, packagecontract.Version{1, 1, 0}, []byte("gói"))
				s.publish(t, packagecontract.KindContent, packagecontract.Version{1, 1, 0}, []byte("gói"))

				anonymous := s.request(base + file)
				anonymous.TLS.VerifiedChains = nil // Kết nối TLS không trình chứng chỉ.
				w := httptest.NewRecorder()
				s.handler.ServeHTTP(w, anonymous)
				require.Equal(t, packagecontract.StatusNoAgentCertificate, w.Code)

				s.revocations.loaded = false // Gateway vừa khởi động, chưa biết ai bị thu hồi.
				w = s.get(base + file)
				require.Equal(t, packagecontract.StatusBusy, w.Code)
				require.NotEmpty(t, w.Header().Get("Retry-After"))

				s.revocations.loaded = true
				s.revocations.serials[certSerialHex(s.leaf)] = uplink.CloseReason_CLOSE_REASON_CERT_REVOKED
				require.Equal(t, packagecontract.StatusCertRevoked, s.get(base+file).Code)
			})
		}
	}
}
