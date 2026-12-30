package agentsim

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// packageReplyTimeout là thời gian Agent chịu im lặng từ Gateway trong lúc tải gói: chờ
// đầu phản hồi, và chờ nhận ra kết nối đã chết giữa chừng.
const packageReplyTimeout = 30 * time.Second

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
		// Byte ghi ra đĩa phải đúng như Gateway gửi: không xin nén rồi tự giải nén.
		DisableCompression: true,
		// Gateway nhận request mà không trả lời trong hạn này thì coi như hỏng.
		ResponseHeaderTimeout: packageReplyTimeout,
		// Gateway mất hẳn giữa lúc tải (máy tắt, mạng đứt) thì không có gói TCP nào báo
		// về. Im quá SendPingTimeout thì hỏi lại; không đáp trong PingTimeout thì đóng kết
		// nối, để tải tiếp thay vì chờ hết hạn của cả lần tải.
		HTTP2: &http.HTTP2Config{SendPingTimeout: packageReplyTimeout / 2, PingTimeout: packageReplyTimeout / 2},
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
		// Hạn cho cả một request. Gói lab nhỏ; tệp lớn trên đường chậm hết hạn thì
		// lần sau tải tiếp từ phần đã có, nên hạn chỉ chặn treo vô hạn.
		Timeout: 5 * time.Minute,
		// Hợp đồng không có chuyển hướng: trả nguyên phản hồi 3xx để nó thành lỗi, thay vì
		// đi tải ở một địa chỉ khác.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// PackageURL dựng URL tải gói trên cổng agent.
//
// Tham số:
//   - cfg: địa chỉ Gateway.
//   - ref: tệp cần tải (loại gói, phiên bản, tên tệp).
//
// Trả URL https theo hợp đồng packagecontract.
func PackageURL(cfg Config, ref packagecontract.Ref) string {
	return "https://" + cfg.GatewayAddr + ref.URLPath()
}

// PartialFile trả tên của tệp đang tải dở, nằm cạnh tệp đích: ".<tên>.part". Tên tệp
// trong gói không bao giờ bắt đầu bằng dấu chấm (06.20 mục 4.2), nên tên này không đè lên
// tệp nào của gói. Lần tải sau thấy nó thì tải tiếp từ cuối tệp bằng Range (04.3 mục 9.5
// bước 7).
//
// name: tên tệp trong gói.
func PartialFile(name string) string { return "." + name + ".part" }

// ErrPackageInvalid: server đưa một gói mà Agent không được dùng: chữ ký số sai, không
// phải gói được giao, hoặc tệp sai mã băm, kể cả sau lần tải lại mà 06.20 mục 4.3 cho
// phép. Thử tiếp cũng vô ích; Agent giữ bản đang chạy và báo lỗi. Kiểm bằng errors.Is;
// errors.AsType[*packagecontract.RejectError] cho biết lý do cụ thể.
var ErrPackageInvalid = errors.New("gói cập nhật không dùng được")

// ErrPackageNotFound: Gateway không có gói hay tệp này. Gói vừa bị xoá, bị khoá, hoặc
// phiên bản chưa từng được nhập. Kiểm bằng errors.Is.
var ErrPackageNotFound = errors.New("không có gói này trên Gateway")

// PackageUnavailableError: lần tải dừng vì mạng hay Gateway, không phải vì gói. Phần đã
// tải còn trên đĩa, gọi lại FetchPackage là tải tiếp. Kiểm bằng
// errors.AsType[*PackageUnavailableError].
type PackageUnavailableError struct {
	// RetryAfter: thời gian Gateway bảo chờ (header Retry-After của 503); 0 khi không có.
	RetryAfter time.Duration
	// Err: nguyên nhân, để ghi log.
	Err error
}

// Error trả nguyên nhân kèm lời nhắc là thử lại được.
func (e *PackageUnavailableError) Error() string {
	return "tạm thời chưa tải được gói: " + e.Err.Error()
}

// Unwrap cho errors.Is và errors.As nhìn vào nguyên nhân.
func (e *PackageUnavailableError) Unwrap() error { return e.Err }

// PackageRequest là một gói server giao cho Agent, cùng chỗ để nó.
type PackageRequest struct {
	// Kind: loại gói được giao, một trong packagecontract.ServedKinds. Gói ký đúng nhưng
	// thuộc loại khác bị từ chối.
	Kind packagecontract.Kind
	// Version: phiên bản được giao. Chữ ký số đúng trên một phiên bản khác vẫn bị từ chối,
	// nên server bị chiếm cũng không lừa được Agent cài một bản cũ có lỗ hổng dưới tên mới.
	Version packagecontract.Version
	// ContentID: mã nội dung server giao kèm (SHA-256 của manifest). Rỗng thì không so:
	// lệnh fetch-package chỉ được cho phiên bản.
	ContentID []byte
	// Keys: khoá công khai có sẵn trong Agent. Thiếu khoá cho Kind thì mọi gói đều sai chữ
	// ký số.
	Keys packagecontract.TrustedKeys
	// Dir: thư mục riêng cho đúng gói này; chưa có thì được tạo. Tệp của gói đã nằm sẵn ở
	// đây và đúng mã băm thì không tải lại, nên phía gọi chép trước được các tệp không đổi
	// từ bản cũ (06.20 mục 4.3 bước 4).
	Dir string
	// Admit: gọi khi package.manifest đã đúng mà chưa tải tệp nào, với số byte còn phải tải. Lỗi của nó dừng lần tải và được
	// trả nguyên. Việc tự nâng cấp đo chỗ trống ở đây; nil thì tải luôn.
	Admit func(missing int64, manifest packagecontract.Manifest) error
}

// FetchedPackage là kết quả tải gói.
type FetchedPackage struct {
	// Package: thông tin gói đã kiểm chữ ký số. Các tệp nằm ở PackageRequest.Dir.
	Package packagecontract.Package
	// Downloaded: số byte nội dung nhận qua mạng, không tính package.manifest. Có giá trị
	// cả khi trả lỗi, để phía gọi biết lần tải có tiến thêm không.
	Downloaded int64
	// Resumed: số byte dùng lại từ tệp tải dở của lần trước, kể cả khi phần đó về sau hoá
	// ra sai và phải bỏ.
	Resumed int64
	// Files: số tệp chưa có sẵn trong PackageRequest.Dir nên phải hỏi Gateway. Đổi 2 tệp trong 100 thì là 2.
	Files int
}

// FetchPackage tải và kiểm một gói theo hợp đồng của mọi Agent ở 06.20 mục 4.3, một lượt:
// không chờ, không thử lại khi mạng hỏng. DownloadPackage bọc thêm phần đó.
//
//  1. Tải package.manifest từ đầu, kiểm chữ ký số, loại, phiên bản và mã nội dung. Sai thì
//     tải lại một lần. Chưa đúng thì chưa ghi gì ra đĩa.
//  2. Tải từng tệp, tiếp từ phần đã có, và so mã băm trước khi đặt tên thật cho tệp. Sai
//     thì xoá, tải lại từ đầu một lần.
//  3. Ghi package.manifest vào Dir sau cùng: có tệp này nghĩa là gói đã đủ và đúng.
//
// Tham số:
//   - ctx: huỷ thì dừng; phần đã tải còn trên đĩa cho lần sau.
//   - cfg: địa chỉ, tên và CA của Gateway, HTTP proxy nếu có.
//   - id:  định danh đã đăng ký; chứng chỉ của nó dùng để tải.
//   - req: gói được giao, khoá để kiểm và thư mục đích.
//
// Trả gói đã kiểm. Lỗi:
//   - ErrPackageInvalid: gói không dùng được; không tệp sai nào còn mang tên thật.
//   - ErrPackageNotFound: Gateway trả 404.
//   - *PackageUnavailableError: mạng đứt, Gateway bận hay lỗi 5xx; gọi lại được.
//   - ErrCertRevoked: chứng chỉ đã bị thu hồi, Agent dừng hẳn.
//   - lỗi của req.Admit; chưa tệp nào được tải.
//   - lỗi khác: cấu hình sai, đĩa lỗi, hay Gateway trả một mã ngoài hợp đồng.
func FetchPackage(ctx context.Context, cfg Config, id Identity, req PackageRequest) (FetchedPackage, error) {
	if !slices.Contains(packagecontract.ServedKinds(), req.Kind) {
		return FetchedPackage{}, fmt.Errorf("loại gói %q không tải được từ Gateway", req.Kind)
	}
	if cfg.ProxyURL != "" {
		// Kiểm trước: PackageClient chỉ báo được cấu hình sai dưới dạng một lỗi mạng, và
		// phía gọi sẽ thử lại vô ích.
		if _, err := httpProxyAddr(cfg.ProxyURL); err != nil {
			return FetchedPackage{}, err
		}
	}
	cert := id.TLSCertificate()
	// Một client cho cả gói: các tệp đi chung một kết nối, không bắt tay TLS lại.
	client := PackageClient(cfg, &cert)
	defer client.CloseIdleConnections()
	fetch := packageFetch{cfg: cfg, client: client, req: req}
	err := fetch.run(ctx)
	return fetch.got, err
}

// packageFetch là một lượt FetchPackage đang chạy.
type packageFetch struct {
	cfg    Config
	client *http.Client
	req    PackageRequest
	root   *os.Root       // PackageRequest.Dir; mọi tệp mở qua đây nên không ghi ra ngoài được.
	got    FetchedPackage // Kết quả tới lúc này; hai bộ đếm tăng dần trong lúc tải.
}

// run chạy ba bước của FetchPackage. Trả lỗi như FetchPackage.
func (p *packageFetch) run(ctx context.Context) error {
	pkg, err := p.fetchManifest(ctx)
	if err != nil {
		return err
	}
	p.got.Package = pkg
	encoded, err := pkg.Header.Encode()
	if err != nil {
		return fmt.Errorf("mã hoá phần đầu của gói: %w", err)
	}

	// 0o700: chỉ tiến trình Agent được đọc ghi gói chưa kiểm xong, như thư mục dữ liệu của
	// agent thật (04.2).
	if err := os.MkdirAll(p.req.Dir, 0o700); err != nil {
		return fmt.Errorf("tạo thư mục tải: %w", err)
	}
	if p.root, err = os.OpenRoot(p.req.Dir); err != nil {
		return fmt.Errorf("mở thư mục tải: %w", err)
	}
	defer func() { _ = p.root.Close() }() // Chỉ là tay cầm thư mục; các tệp đã đóng và báo lỗi riêng.

	// Dấu "gói đã đủ" của lần trước không còn đúng cho tới khi mọi tệp được kiểm lại.
	if err := p.remove(packagecontract.ManifestFileName); err != nil {
		return err
	}
	if p.req.Admit != nil {
		missing, err := p.missing(pkg.Manifest)
		if err == nil {
			err = p.req.Admit(missing, pkg.Manifest)
		}
		if err != nil {
			return err
		}
	}
	for _, file := range pkg.Manifest.Files {
		if err := p.fetchFile(ctx, file); err != nil {
			return err
		}
	}
	// Ghi qua tệp tạm rồi đổi tên: bị giết giữa chừng thì không để lại một nửa manifest.
	partial := PartialFile(packagecontract.ManifestFileName)
	if err := p.write(partial, 0, bytes.NewReader(encoded)); err != nil {
		return err
	}
	return p.rename(partial, packagecontract.ManifestFileName)
}

// missing đếm số byte nội dung chưa có trên đĩa, theo cỡ tệp chứ không theo mã băm: chỉ để đo chỗ trống. Trả lỗi của đĩa.
func (p *packageFetch) missing(manifest packagecontract.Manifest) (int64, error) {
	var total int64
	for _, file := range manifest.Files {
		var have int64
		for _, name := range []string{file.Name, PartialFile(file.Name)} { // Đã đủ, hoặc đang tải dở.
			info, err := p.root.Lstat(name)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return 0, fmt.Errorf("xem tệp đã tải: %w", err)
			}
			if err == nil {
				have = max(have, info.Size())
			}
		}
		total += max(0, file.Size-have)
	}
	return total, nil
}

// fetchManifest tải và kiểm package.manifest (mục 4.3 bước 1 và 2). Sai thì tải lại đúng
// một lần: tệp này có thể vừa được server thay trong lúc Agent đọc.
//
// Trả gói đã kiểm chữ ký số; ErrPackageInvalid khi cả hai lần đều sai; lỗi của get khi
// không tải được.
func (p *packageFetch) fetchManifest(ctx context.Context) (packagecontract.Package, error) {
	var rejected error
	for range 2 {
		data, err := p.readManifest(ctx)
		if err != nil {
			return packagecontract.Package{}, err
		}
		pkg, err := p.verify(data)
		if err == nil {
			return pkg, nil
		}
		rejected = err
	}
	return packagecontract.Package{}, fmt.Errorf("%w: %w", ErrPackageInvalid, rejected)
}

// readManifest tải package.manifest, luôn từ đầu và không dùng Range: đây là tệp duy nhất
// của một phiên bản có thể đổi, khi gói được thêm chữ ký số (06.20 mục 6.3).
//
// Trả nội dung tệp, chưa kiểm; lỗi của get, hoặc PackageUnavailableError khi đứt giữa chừng.
func (p *packageFetch) readManifest(ctx context.Context) ([]byte, error) {
	resp, err := p.get(ctx, packagecontract.ManifestFileName, 0, time.Time{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	// Đọc hơn trần một byte: tệp quá dài chắc chắn thừa byte sau phần đầu nên ParseHeader
	// từ chối, mà Agent không phải giữ cả tệp trong bộ nhớ.
	data, err := io.ReadAll(io.LimitReader(networkReader{resp.Body}, int64(packagecontract.MaxHeaderBytes)+1))
	if err != nil {
		return nil, fmt.Errorf("đọc %s: %w", packagecontract.ManifestFileName, err)
	}
	return data, nil
}

// verify kiểm chữ ký số rồi so gói với gói được giao. Tên tệp cũng được kiểm ở đây, vì
// Header.Verify xét mọi luật của manifest (mục 4.3 bước 3).
//
// data: nội dung package.manifest vừa tải, chưa tin.
//
// Trả gói đã kiểm; RejectError khi không dùng được.
func (p *packageFetch) verify(data []byte) (packagecontract.Package, error) {
	header, err := packagecontract.ParseHeader(data)
	if err != nil {
		return packagecontract.Package{}, err
	}
	pkg, err := header.Verify(p.req.Keys)
	if err != nil {
		return packagecontract.Package{}, err
	}
	if pkg.Manifest.Kind != p.req.Kind {
		return packagecontract.Package{}, wrongPackage("kind", string(pkg.Manifest.Kind), string(p.req.Kind))
	}
	if pkg.Manifest.Version != p.req.Version {
		return packagecontract.Package{}, wrongPackage("version", pkg.Manifest.Version.String(), p.req.Version.String())
	}
	if id := header.ContentID(); len(p.req.ContentID) > 0 && !bytes.Equal(id[:], p.req.ContentID) {
		return packagecontract.Package{}, wrongPackage("", hex.EncodeToString(id[:]), hex.EncodeToString(p.req.ContentID))
	}
	return pkg, nil
}

// wrongPackage dựng lỗi "gói ký đúng nhưng không phải gói được giao".
//
// field: trường lệch trong manifest; rỗng khi lệch mã nội dung. got, want: giá trị trong
// gói và giá trị được giao.
func wrongPackage(field, got, want string) *packagecontract.RejectError {
	return &packagecontract.RejectError{
		Reason: packagecontract.ReasonManifest, Detail: field,
		Message: fmt.Sprintf("gói tải về là %s, server giao %s", got, want),
	}
}

// fetchFile đưa một tệp của gói vào thư mục đích, đã đúng mã băm (mục 4.3 bước 5).
//
// file: tệp trong manifest đã kiểm chữ ký số.
//
// Trả nil khi tệp đã nằm đúng chỗ; ErrPackageInvalid khi tải lại từ đầu vẫn sai; lỗi khác
// như FetchPackage.
func (p *packageFetch) fetchFile(ctx context.Context, file packagecontract.File) error {
	// Đã có từ lần trước, hoặc phía gọi chép sẵn từ bản cũ.
	switch err := p.check(file.Name, file); {
	case err == nil:
		return nil
	case isRejected(err): // Không để một tệp sai mang tên thật trong lúc tải bản đúng.
		if err := p.remove(file.Name); err != nil {
			return err
		}
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	p.got.Files++
	var rejected error
	for range 2 {
		err := p.download(ctx, file)
		if err == nil {
			// Chỉ tệp đã đúng mã băm mới được mang tên thật.
			return p.rename(PartialFile(file.Name), file.Name)
		}
		if !isRejected(err) {
			return err
		}
		// Bỏ phần đã có: lần hai tải từ byte đầu tiên.
		rejected = err
		if err := p.remove(PartialFile(file.Name)); err != nil {
			return err
		}
	}
	return fmt.Errorf("%w: %w", ErrPackageInvalid, rejected)
}

// download tải phần còn thiếu của một tệp vào tệp tải dở rồi so mã băm của cả tệp.
//
// Trả nil khi tệp tải dở đã đủ và đúng; RejectError khi nội dung sai, để fetchFile tải lại
// từ đầu; lỗi khác như FetchPackage.
func (p *packageFetch) download(ctx context.Context, file packagecontract.File) error {
	partial := PartialFile(file.Name)
	var have int64
	switch info, err := p.root.Lstat(partial); {
	case err == nil:
		have = info.Size()
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("xem tệp tải dở: %w", err)
	}
	if have < file.Size {
		if err := p.receive(ctx, file, have); err != nil {
			return err
		}
	} else {
		// Đủ byte rồi thì không hỏi mạng nữa: lần trước bị giết ngay trước khi đổi tên. Dài
		// hơn manifest thì phần kiểm dưới đây từ chối.
		p.got.Resumed += have
	}
	return p.check(partial, file)
}

// receive tải các byte từ have tới hết tệp và nối vào tệp tải dở.
//
// Tham số:
//   - file: tệp cần tải.
//   - have: số byte đã có trong tệp tải dở; 0 là tải từ đầu.
//
// Trả nil khi Gateway đã gửi hết; RejectError khi Gateway không có đoạn được hỏi, tức tệp ở
// đó không dài như manifest ghi; lỗi khác như FetchPackage. Đứt giữa chừng thì phần đã nhận
// vẫn ở tệp tải dở.
func (p *packageFetch) receive(ctx context.Context, file packagecontract.File, have int64) error {
	resp, err := p.get(ctx, file.Name, have, p.got.Package.Manifest.ReleasedAt)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
		have = 0 // Gateway gửi cả tệp: lần tải đầu, hoặc If-Range không khớp.
	case http.StatusPartialContent:
		// Đoạn gửi về phải bắt đầu đúng ở byte đang thiếu, không thì nối sai chỗ.
		if start, ok := contentRangeStart(resp.Header.Get("Content-Range")); !ok || start != have {
			return shortFile(file, have)
		}
	default: // 416.
		return shortFile(file, have)
	}
	p.got.Resumed += have
	// Nhận nhiều nhất hơn cỡ trong manifest một byte: một phản hồi dài vô tận không làm đầy
	// đĩa, mà phần kiểm vẫn thấy là thừa.
	body := &countingReader{r: io.LimitReader(networkReader{resp.Body}, file.Size-have+1)}
	err = p.write(PartialFile(file.Name), have, body)
	p.got.Downloaded += body.n
	return err
}

// shortFile dựng lỗi "Gateway không có phần còn lại của tệp".
//
// file: tệp đang tải. have: số byte đã có, cũng là chỗ Agent hỏi tiếp.
func shortFile(file packagecontract.File, have int64) *packagecontract.RejectError {
	return &packagecontract.RejectError{
		Reason: packagecontract.ReasonSizeMismatch, Detail: file.Name,
		Message: fmt.Sprintf("Gateway không gửi được tệp %q từ byte %d", file.Name, have),
	}
}

// get gửi một GET tới Gateway và đổi các mã trả của hợp đồng thành lỗi.
//
// Tham số:
//   - file:       tên tệp trong gói.
//   - from:       byte đầu tiên cần lấy; 0 là cả tệp, không gửi Range.
//   - releasedAt: giờ phát hành đã ký, gửi trong If-Range; chỉ dùng khi from khác 0. Kho đặt
//     giờ sửa của tệp bằng giờ này (06.20 mục 4.3), nên tệp ở kho không phải của manifest
//     này thì Gateway gửi lại cả tệp. Lấy từ manifest nên Agent bị giết giữa chừng vẫn còn
//     đúng giá trị để gửi, không phải lưu Last-Modified riêng. If-Range không nói gì về phần
//     đã có trên đĩa; phần đó sai thì mã băm của cả tệp lộ ra ở download.
//
// Trả phản hồi 200, hoặc 206 hay 416 khi from khác 0; phía gọi phải đóng thân. Lỗi:
// PackageUnavailableError, ErrPackageNotFound, ErrCertRevoked, hoặc lỗi thường với mã khác.
func (p *packageFetch) get(ctx context.Context, file string, from int64, releasedAt time.Time) (*http.Response, error) {
	ref := packagecontract.Ref{Kind: p.req.Kind, Version: p.req.Version, File: file}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, PackageURL(p.cfg, ref), nil)
	if err != nil {
		return nil, fmt.Errorf("tạo yêu cầu tải %s: %w", ref.URLPath(), err)
	}
	if from > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", from))
		req.Header.Set("If-Range", releasedAt.UTC().Format(http.TimeFormat))
	}
	resp, err := p.client.Do(req)
	if err != nil {
		// Lỗi của http.Client đã kèm phương thức và URL.
		return nil, &PackageUnavailableError{Err: err}
	}
	switch resp.StatusCode {
	case http.StatusOK:
		return resp, nil
	case http.StatusPartialContent, http.StatusRequestedRangeNotSatisfiable:
		if from > 0 {
			return resp, nil
		}
	}
	_ = resp.Body.Close() // Chỉ cần mã trả; đã có lỗi để trả.
	failed := fmt.Errorf("tải %s: Gateway trả %s", ref.URLPath(), resp.Status)
	switch {
	case resp.StatusCode == packagecontract.StatusCertRevoked:
		return nil, fmt.Errorf("tải %s: %w", ref.URLPath(), ErrCertRevoked)
	case resp.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("tải %s: %w", ref.URLPath(), ErrPackageNotFound)
	case resp.StatusCode >= http.StatusInternalServerError: // Gồm packagecontract.StatusBusy.
		return nil, &PackageUnavailableError{RetryAfter: retryAfterHeader(resp.Header), Err: failed}
	}
	return nil, failed
}

// retryAfterHeader đọc header Retry-After dạng số giây, là dạng duy nhất Gateway gửi. Trả 0
// khi không có hoặc không đọc được.
func retryAfterHeader(header http.Header) time.Duration {
	// 32 bit: số giây lớn nhất đổi sang time.Duration vẫn không tràn.
	seconds, err := strconv.ParseUint(header.Get("Retry-After"), 10, 32)
	if err != nil {
		return 0
	}
	return time.Duration(seconds) * time.Second // #nosec G115 -- tối đa 2^32-1
}

// contentRangeStart đọc byte đầu tiên trong header Content-Range của 206, ví dụ
// "bytes 100-199/4096" cho 100. Trả ok = false khi sai khuôn dạng.
func contentRangeStart(v string) (start int64, ok bool) {
	rest, found := strings.CutPrefix(v, "bytes ")
	first, _, dash := strings.Cut(rest, "-")
	start, err := strconv.ParseInt(first, 10, 64)
	return start, found && dash && err == nil
}

// networkReader đọc thân phản hồi và đánh dấu lỗi đọc là lỗi mạng, để phân biệt với lỗi ghi
// đĩa khi io.Copy chỉ trả một lỗi chung.
type networkReader struct{ r io.Reader }

// Read đọc như r; lỗi khác io.EOF thành PackageUnavailableError.
func (n networkReader) Read(b []byte) (int, error) {
	count, err := n.r.Read(b)
	// Đứt giữa chừng là io.ErrUnexpectedEOF hoặc lỗi kết nối; io.EOF nghĩa là đã nhận hết.
	if err != nil && !errors.Is(err, io.EOF) {
		err = &PackageUnavailableError{Err: fmt.Errorf("kết nối đứt giữa lúc tải: %w", err)}
	}
	return count, err
}

// countingReader đếm số byte đã đọc qua nó.
type countingReader struct {
	r io.Reader
	n int64 // Số byte đã đọc.
}

// Read đọc như r và cộng vào n.
func (c *countingReader) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	return n, err
}

// check so một tệp trong thư mục đích với manifest.
//
// name: tên trên đĩa, là tên thật hoặc tên tải dở. file: cỡ và mã băm phải đúng.
//
// Trả nil khi đúng; RejectError khi sai; lỗi bọc fs.ErrNotExist khi chưa có tệp; lỗi khác
// khi đĩa lỗi.
func (p *packageFetch) check(name string, file packagecontract.File) error {
	f, err := p.root.Open(name)
	if err != nil {
		return fmt.Errorf("mở tệp đã tải: %w", err)
	}
	defer func() { _ = f.Close() }() // Chỉ đọc.
	return file.CheckContent(f)
}

// write ghi data vào tệp name từ byte offset và đưa xuống đĩa.
//
// Tham số:
//   - name:   tệp tải dở.
//   - offset: số byte giữ lại ở đầu tệp; 0 thì ghi lại từ đầu.
//   - data:   nguồn đọc; byte đã đọc được trước khi nó lỗi vẫn được ghi.
//
// Trả lỗi của data nguyên vẹn, hoặc lỗi ghi đĩa.
func (p *packageFetch) write(name string, offset int64, data io.Reader) error {
	flags := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	if offset == 0 {
		flags |= os.O_TRUNC
	}
	f, err := p.root.OpenFile(name, flags, 0o600)
	if err != nil {
		return fmt.Errorf("mở tệp tải dở: %w", err)
	}
	_, copyErr := io.Copy(f, data)
	// Sync trước khi đổi tên: mất điện không được để lại một tệp mang tên thật mà rỗng.
	if err := errors.Join(copyErr, f.Sync(), f.Close()); err != nil {
		return fmt.Errorf("ghi %s: %w", name, err)
	}
	return nil
}

// rename đặt tên thật cho một tệp đã kiểm, đè lên tệp cũ cùng tên. Trả lỗi của đĩa.
func (p *packageFetch) rename(from, to string) error {
	if err := p.root.Rename(from, to); err != nil {
		return fmt.Errorf("đổi tên tệp đã tải: %w", err)
	}
	return nil
}

// remove xoá một tệp; không có sẵn thì cũng là xong. Trả lỗi của đĩa.
func (p *packageFetch) remove(name string) error {
	if err := p.root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("xoá tệp cũ: %w", err)
	}
	return nil
}

// isRejected báo lỗi có phải do nội dung gói sai không, khác với lỗi mạng hay đĩa.
func isRejected(err error) bool {
	_, rejected := errors.AsType[*packagecontract.RejectError](err)
	return rejected
}

// DownloadPackage gọi FetchPackage tới khi xong, chờ theo lịch thử lại Q34 mỗi khi mạng hay
// Gateway hỏng, nên Gateway khởi động lại giữa lúc tải thì Agent tải tiếp phần còn lại.
//
// Tham số như FetchPackage; ctx phải có hạn, vì Gateway hỏng hẳn thì vòng này không tự dừng.
//
// Trả gói đã kiểm, với hai bộ đếm cộng dồn mọi lần thử. Lỗi như FetchPackage;
// PackageUnavailableError chỉ ra ngoài khi ctx đã hết, kèm nguyên nhân của lần thử cuối.
func DownloadPackage(ctx context.Context, cfg Config, id Identity, req PackageRequest) (FetchedPackage, error) {
	var downloaded, resumed int64
	schedule := newRetrySchedule(cfg.random())
	for {
		got, err := FetchPackage(ctx, cfg, id, req)
		downloaded, resumed = downloaded+got.Downloaded, resumed+got.Resumed
		progressed := got.Downloaded > 0
		got.Downloaded, got.Resumed = downloaded, resumed
		unavailable, retry := errors.AsType[*PackageUnavailableError](err)
		if !retry || ctx.Err() != nil {
			return got, err
		}
		if progressed {
			schedule.succeeded() // Đã nhận thêm byte: Gateway vẫn sống, chờ lại từ bước đầu.
		}
		step := schedule.failed(unavailable.RetryAfter)
		cfg.logger().WarnContext(ctx, "tải gói bị đứt, sẽ tải tiếp", "err", err, "wait", step.Wait, "degraded", step.Degraded)
		woke, waitErr := waitRetry(ctx, cfg.clock(), cfg.NetworkUp, nil, cfg.random(), step, unavailable.RetryAfter)
		if waitErr != nil {
			return got, fmt.Errorf("thôi tải gói: %w; lỗi cuối: %w", waitErr, err)
		}
		if woke {
			schedule.succeeded()
		}
	}
}
