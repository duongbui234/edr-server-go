package agentsim

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// PartialSuffix là đuôi của tệp đang tải dở: gói tải vào "<đích>.part", đủ
// thì mới đổi tên thành "<đích>". Lần tải sau thấy tệp .part thì tải tiếp từ
// cuối tệp bằng Range (04.3 mục 9.5 bước 7), không tải lại từ đầu.
const PartialSuffix = ".part"

// DownloadResult là kết quả một lần tải gói.
type DownloadResult struct {
	// Path: tệp gói đã tải đủ.
	Path string
	// Bytes: kích thước gói.
	Bytes int64
	// ResumedFrom: số byte đã có từ lần tải trước (tệp .part); 0 khi tải từ đầu.
	ResumedFrom int64
	// SHA256: băm của gói (hex), để so với bản gốc. Phase 0 chưa có chữ ký
	// gói; agent thật kiểm chữ ký trước khi cài (04.3 mục 9.5).
	SHA256 string
}

// PackageClient tạo HTTP client gọi cổng agent của Gateway, cùng cổng và
// cùng chứng chỉ với phiên (06.1, "Một cổng cho đăng ký, phiên và tải gói").
//
// Tham số:
//   - cfg:  địa chỉ, tên và CA của Gateway, HTTP proxy nếu có.
//   - cert: chứng chỉ agent (Identity.TLSCertificate); nil thì kết nối không
//     chứng chỉ (Gateway trả 401), dùng để thử.
//
// Trả client; lỗi cấu hình proxy, đường hầm hay TLS hiện khi gửi request.
func PackageClient(cfg Config, cert *tls.Certificate) *http.Client {
	transport := &http.Transport{
		// Tên, CA và chứng chỉ Agent dùng trong TLS tới Gateway sau khi có TCP.
		TLSClientConfig: gatewayTLSConfig(cfg, cert),
		// Gateway nói cả h2 và http/1.1; cho phép h2 dù TLSClientConfig
		// tự đặt (mặc định Transport tắt h2 khi có TLSClientConfig riêng).
		ForceAttemptHTTP2: true,
	}
	if cfg.ProxyURL != "" {
		proxyAddr, err := httpProxyAddr(cfg.ProxyURL)
		// Dùng cùng đường hầm với gRPC. Transport bắt tay TLS sau khi
		// DialContext trả kết nối; proxy lỗi thì lần tải cũng lỗi.
		transport.DialContext = func(ctx context.Context, _, target string) (net.Conn, error) {
			if err != nil {
				return nil, err
			}
			return dialHTTPConnect(ctx, proxyAddr, target)
		}
	}
	return &http.Client{
		Transport: transport,
		// Hạn cho cả một lần tải. Gói lab nhỏ; gói thật lớn hơn nhiều nhưng
		// đứt thì tải tiếp, nên hạn chỉ chặn treo vô hạn.
		Timeout: 5 * time.Minute,
	}
}

// PackageURL dựng URL tải gói trên cổng agent.
//
// Tham số:
//   - cfg: địa chỉ Gateway.
//   - ref: gói cần tải (phiên bản, tên tệp).
//
// Trả URL https theo hợp đồng packagecontract.
func PackageURL(cfg Config, ref packagecontract.Ref) string {
	return "https://" + cfg.GatewayAddr + ref.URLPath()
}

// DownloadPackage tải gói về dest, tải tiếp từ tệp dest+PartialSuffix nếu
// lần trước bị đứt (Range: bytes=<đã có>-). Tải đủ thì đổi tên thành dest.
//
// Phần đã có chỉ được nối tiếp khi gói trên Gateway chưa đổi: thời điểm sửa
// tệp .part được đặt bằng Last-Modified của gói, và lần tải tiếp gửi lại giá
// trị đó trong If-Range. Gói đã đổi thì Gateway bỏ qua Range và gửi cả tệp
// (200), agent ghi lại từ đầu, không ghép byte của hai phiên bản.
//
// Tham số:
//   - ctx:  huỷ thì dừng; phần đã tải còn ở tệp .part cho lần sau.
//   - cfg:  địa chỉ, tên và CA của Gateway, HTTP proxy nếu có.
//   - id:   định danh đã đăng ký; chứng chỉ của nó dùng để tải.
//   - ref:  gói cần tải.
//   - dest: tệp đích.
//
// Trả kết quả; ErrCertRevoked khi chứng chỉ đã bị thu hồi
// (packagecontract.StatusCertRevoked); lỗi "Gateway bận" kèm số giây chờ khi
// Gateway trả StatusBusy; lỗi khi Gateway trả mã khác 200/206/416, Content-Range không
// khớp phần đã có, tệp .part dài hơn gói (đã xoá để lần sau tải lại), mất
// kết nối giữa chừng (phần đã nhận vẫn giữ), hay đọc, ghi tệp lỗi.
func DownloadPackage(ctx context.Context, cfg Config, id Identity, ref packagecontract.Ref, dest string) (DownloadResult, error) {
	part := dest + PartialSuffix
	var have int64
	var partModTime time.Time
	if info, err := os.Stat(part); err == nil {
		have, partModTime = info.Size(), info.ModTime()
	} else if !errors.Is(err, os.ErrNotExist) {
		return DownloadResult{}, fmt.Errorf("đọc tệp tải dở: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, PackageURL(cfg, ref), nil)
	if err != nil {
		return DownloadResult{}, fmt.Errorf("tạo yêu cầu tải gói: %w", err)
	}
	if have > 0 {
		// Chỉ xin phần còn thiếu, từ byte thứ have tới hết tệp…
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
		// …nếu gói vẫn là bản đã tải phần đầu (Last-Modified lưu ở thời
		// điểm sửa tệp .part). Khác thì Gateway trả 200 cả tệp.
		req.Header.Set("If-Range", partModTime.UTC().Format(http.TimeFormat))
	}
	cert := id.TLSCertificate()
	client := PackageClient(cfg, &cert)
	// Hàm tạo client riêng cho lần tải này; đóng kết nối rỗi sau khi đọc.
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return DownloadResult{}, fmt.Errorf("tải gói: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	flags := os.O_WRONLY | os.O_CREATE
	resumedFrom := have
	switch resp.StatusCode {
	case http.StatusOK:
		// Gateway gửi cả tệp (không có phần cũ, hoặc gói đã đổi nên If-Range
		// không khớp): ghi lại từ đầu.
		flags |= os.O_TRUNC
		resumedFrom = 0
	case http.StatusPartialContent:
		// Content-Range phải bắt đầu đúng ở byte have, không thì nối sai chỗ.
		if start, _, ok := parseContentRange(resp.Header.Get("Content-Range")); !ok || start != have {
			return DownloadResult{}, fmt.Errorf("header Content-Range %q không bắt đầu ở byte %d", resp.Header.Get("Content-Range"), have)
		}
		flags |= os.O_APPEND
	case http.StatusRequestedRangeNotSatisfiable:
		// Phần đã có bằng cả tệp: lần trước tải đủ nhưng chưa kịp đổi tên.
		if _, size, ok := parseContentRange(resp.Header.Get("Content-Range")); ok && size == have {
			return finishDownload(part, dest, have, have)
		}
		// Tệp .part dài hơn gói: bỏ phần cũ để lần sau tải lại.
		_ = os.Remove(part)
		return DownloadResult{}, fmt.Errorf("tệp tải dở %d byte không khớp gói trên Gateway; đã xoá, tải lại", have)
	case packagecontract.StatusCertRevoked:
		return DownloadResult{}, fmt.Errorf("tải gói %s: %w", ref.URLPath(), ErrCertRevoked)
	case packagecontract.StatusBusy:
		// Gateway tạm thời không phục vụ được; phần đã tải giữ nguyên ở tệp
		// .part, lần chạy sau tải tiếp.
		return DownloadResult{}, fmt.Errorf("tải gói %s: Gateway bận, thử lại sau %s giây", ref.URLPath(), resp.Header.Get("Retry-After"))
	default:
		return DownloadResult{}, fmt.Errorf("tải gói %s: Gateway trả %s", ref.URLPath(), resp.Status)
	}

	f, err := os.OpenFile(part, flags, 0o600) // #nosec G304 -- đường dẫn do người chạy agent giả lập cấu hình
	if err != nil {
		return DownloadResult{}, fmt.Errorf("mở tệp tải dở: %w", err)
	}
	n, copyErr := io.Copy(f, resp.Body)
	// Sync trước khi đóng: byte đã nhận phải nằm trên đĩa thì lần tải tiếp
	// theo mới tính đúng phần đã có.
	syncErr := f.Sync()
	closeErr := f.Close()
	// Lưu Last-Modified của gói vào thời điểm sửa tệp .part, kể cả khi tải
	// đứt, để lần tải tiếp gửi If-Range. Gateway không gửi Last-Modified thì
	// để mốc 0: If-Range không khớp, lần sau tải lại từ đầu, vẫn an toàn.
	lastModified, err := http.ParseTime(resp.Header.Get("Last-Modified"))
	if err != nil {
		lastModified = time.Unix(0, 0)
	}
	timeErr := os.Chtimes(part, lastModified, lastModified)
	if err := errors.Join(copyErr, syncErr, closeErr, timeErr); err != nil {
		return DownloadResult{}, fmt.Errorf("tải gói đứt sau %d byte (giữ ở %s): %w", resumedFrom+n, part, err)
	}
	return finishDownload(part, dest, resumedFrom+n, resumedFrom)
}

// finishDownload đổi tệp .part thành tệp đích và tính băm.
//
// Tham số:
//   - part, dest:  tệp tải dở và tệp đích.
//   - size:        kích thước gói.
//   - resumedFrom: số byte đã có trước lần tải này.
//
// Trả kết quả; lỗi khi đổi tên hay đọc tệp lỗi.
func finishDownload(part, dest string, size, resumedFrom int64) (DownloadResult, error) {
	if err := os.Rename(part, dest); err != nil {
		return DownloadResult{}, fmt.Errorf("đổi tên gói đã tải: %w", err)
	}
	f, err := os.Open(dest) // #nosec G304 -- đường dẫn do người chạy agent giả lập cấu hình
	if err != nil {
		return DownloadResult{}, fmt.Errorf("đọc gói đã tải: %w", err)
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return DownloadResult{}, fmt.Errorf("băm gói đã tải: %w", err)
	}
	return DownloadResult{Path: dest, Bytes: size, ResumedFrom: resumedFrom, SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}

// parseContentRange đọc header Content-Range của 206 ("bytes 100-199/4096")
// hoặc 416 ("bytes */4096").
//
// Tham số:
//   - v: giá trị header.
//
// Trả byte đầu (-1 với dạng "*"), kích thước cả tệp, và ok = false khi sai
// khuôn dạng hoặc kích thước không biết ("/*").
func parseContentRange(v string) (start, size int64, ok bool) {
	rest, found := strings.CutPrefix(v, "bytes ")
	if !found {
		return 0, 0, false
	}
	rng, total, found := strings.Cut(rest, "/")
	if !found {
		return 0, 0, false
	}
	size, err := strconv.ParseInt(total, 10, 64)
	if err != nil {
		return 0, 0, false
	}
	if rng == "*" {
		return -1, size, true
	}
	first, _, found := strings.Cut(rng, "-")
	if !found {
		return 0, 0, false
	}
	start, err = strconv.ParseInt(first, 10, 64)
	if err != nil {
		return 0, 0, false
	}
	return start, size, true
}
