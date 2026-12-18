package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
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
	if resp.status != http.StatusOK || !bytes.Equal(resp.body, lab.packageBytes) {
		t.Fatalf("tải cả gói: %d, %d byte; mong đợi 200, %d byte giống bản gốc", resp.status, len(resp.body), len(lab.packageBytes))
	}
	resp = getPackage(t, client, url, "bytes=100-199")
	if resp.status != http.StatusPartialContent || !bytes.Equal(resp.body, lab.packageBytes[100:200]) {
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
	if resp.proto != "HTTP/1.1" || resp.status != http.StatusPartialContent || !bytes.Equal(resp.body, lab.packageBytes[100:200]) {
		t.Fatalf("http/1.1: %s %d, %d byte; mong đợi HTTP/1.1 206 và đúng byte 100–199", resp.proto, resp.status, len(resp.body))
	}
}

// Kết nối bị cắt thật giữa lúc tải: phần đã nhận giữ ở tệp .part, lần sau
// agent giả lập tải tiếp từ đó và được tệp giống hệt bản gốc.
func TestPackageDownloadResumesAfterInterruption(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	id, _ := enrolledAgent(t, lab, lab.createToken(t, 1))
	dest := filepath.Join(t.TempDir(), labPackage.File)

	have := interruptedDownload(t, lab, id, dest)

	res, err := agentsim.DownloadPackage(context.Background(), lab.simConfig(""), id, labPackage, dest)
	if err != nil {
		t.Fatalf("tải tiếp: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256(lab.packageBytes)
	if res.ResumedFrom != have || !bytes.Equal(got, lab.packageBytes) || res.SHA256 != hex.EncodeToString(want[:]) {
		t.Fatalf("tải tiếp: resumed_from=%d, %d byte, giống bản gốc = %v; mong đợi tải tiếp từ %d và giống hệt",
			res.ResumedFrom, len(got), bytes.Equal(got, lab.packageBytes), have)
	}
	if _, err := os.Stat(dest + agentsim.PartialSuffix); !os.IsNotExist(err) {
		t.Fatalf("tệp tải dở còn sau khi tải đủ: %v", err)
	}
}

// Gói trên Gateway đổi giữa hai lần tải: agent giả lập không ghép phần cũ với
// phần của gói mới (If-Range không khớp, Gateway gửi cả tệp), mà tải lại từ
// đầu và được đúng gói mới.
func TestPackageDownloadRestartsWhenPackageChanged(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	id, _ := enrolledAgent(t, lab, lab.createToken(t, 1))
	dest := filepath.Join(t.TempDir(), labPackage.File)

	interruptedDownload(t, lab, id, dest)

	// Gói mới dài hơn phần đã có, để Range vẫn hợp lệ nếu agent bỏ If-Range;
	// thời điểm sửa lùi sau một giờ để Last-Modified chắc chắn khác.
	newPackage := bytes.Repeat([]byte("gói mới "), 10<<10)
	if err := os.WriteFile(lab.packageFile, newPackage, 0o600); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(lab.packageFile, later, later); err != nil {
		t.Fatal(err)
	}

	res, err := agentsim.DownloadPackage(context.Background(), lab.simConfig(""), id, labPackage, dest)
	if err != nil {
		t.Fatalf("tải lại: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if res.ResumedFrom != 0 || !bytes.Equal(got, newPackage) {
		t.Fatalf("gói đổi: resumed_from=%d, %d byte, giống gói mới = %v; mong đợi tải lại từ đầu, đúng gói mới",
			res.ResumedFrom, len(got), bytes.Equal(got, newPackage))
	}
}

// Đường dẫn không thoát ra khỏi thư mục gói (chặn "..", kể cả dạng mã hoá
// URL), không đọc tệp ẩn; tệp không có thì 404.
func TestPackagePathCannotEscapeDirectory(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	id, _ := enrolledAgent(t, lab, lab.createToken(t, 1))
	cert := id.TLSCertificate()
	client := agentsim.PackageClient(lab.simConfig(""), &cert)
	base := "https://" + lab.gatewayAddr + packagecontract.AgentPathPrefix

	for _, path := range []string{
		"1.0.0/..%2F..%2F..%2Fsecret.txt", // "/" mã hoá: PathValue giải mã thành "../../../secret.txt"
		"%2e%2e/%2e%2e%2F%2e%2e%2Fsecret.txt",
		"1.0.0/.hidden",
		"1.0.0/khong-co.bin",
		"9.9.9/edr-agent-lab.bin",
	} {
		resp := getPackage(t, client, base+path, "")
		if resp.status != http.StatusNotFound {
			t.Errorf("GET %s%s: %d (%q), mong đợi 404", packagecontract.AgentPathPrefix, path, resp.status, resp.body)
		}
	}
}

// interruptedDownload cho agent giả lập tải gói lab qua một proxy cắt kết
// nối sau 24 KiB (gói 64 KiB), để lần tải đứt thật giữa chừng.
//
// Tham số:
//   - t:    test đang chạy.
//   - lab:  lab đang chạy.
//   - id:   định danh agent đã đăng ký.
//   - dest: tệp đích; phần đã nhận nằm ở dest+PartialSuffix.
//
// Trả số byte đã có trong tệp .part; test dừng nếu lần tải không lỗi hoặc
// tệp .part rỗng hay đã đủ.
func interruptedDownload(t *testing.T, lab *lab, id agentsim.Identity, dest string) int64 {
	t.Helper()
	cut := lab.simConfig("")
	cut.GatewayAddr = cuttingProxy(t, lab.gatewayAddr, 24<<10)
	if _, err := agentsim.DownloadPackage(context.Background(), cut, id, labPackage, dest); err == nil {
		t.Fatal("tải qua proxy cắt kết nối không lỗi")
	}
	info, err := os.Stat(dest + agentsim.PartialSuffix)
	if err != nil {
		t.Fatalf("không còn tệp tải dở sau khi đứt: %v", err)
	}
	if info.Size() == 0 || info.Size() >= int64(len(lab.packageBytes)) {
		t.Fatalf("tệp tải dở %d byte, mong đợi một phần của %d byte", info.Size(), len(lab.packageBytes))
	}
	return info.Size()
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
// test, khác DownloadPackage: nó gửi được URL tự dựng (đường dẫn thoát thư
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
