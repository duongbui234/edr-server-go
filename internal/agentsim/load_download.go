package agentsim

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"time"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// LoadDownload là phần tải gói của bài tải "download" (ticket 11 Phase 6; 06.21 mục 11): giữa lúc phát sự
// kiện, cả nhóm cùng được giao một bản mới và cùng tải.
type LoadDownload struct {
	// Version: phiên bản gói Agent đã nhập vào server trước bài thử.
	Version packagecontract.Version
	// Keys: khoá công khai để kiểm chữ ký số của gói, như khoá có sẵn trong Agent.
	Keys packagecontract.TrustedKeys
	// After: từ lúc bắt đầu phát tới lúc cả nhóm được giao bản mới. Quãng này là nền để so Ack, nên phải
	// đủ dài.
	After time.Duration
	// Spread: mỗi Agent chờ ngẫu nhiên trong khoảng này rồi mới tải, như Update Service hẹn (06.21 mục 6).
	Spread time.Duration
}

// downloadRow là lần tải của một Agent, một dòng của downloads.csv.
type downloadRow struct {
	agent    int       // Chỉ số Agent.
	started  time.Time // Lúc gửi yêu cầu đầu tiên, sau thời gian chờ ngẫu nhiên.
	finished time.Time // Lúc đủ byte và đúng mã băm; rỗng khi chưa xong.
	bytes    int64     // Byte nội dung nhận qua mạng, cộng mọi lượt.
	attempts int       // Số lượt đã thử, kể cả lượt bị từ chối.
	// busy, busyWait: số lần nhận 503 có Retry-After và tổng thời gian đã chờ theo nó.
	busy     int
	busyWait time.Duration
	// broken: số lượt hỏng vì lý do khác, gồm cả lượt bị Gateway cắt giữa chừng.
	broken int
	err    error // Lỗi khiến Agent bỏ cuộc; nil khi tải xong.
}

// download chờ tới lúc cả nhóm được giao bản mới, chờ thêm một khoảng ngẫu nhiên, rồi tải gói tới khi đủ.
// Vòng thử lại theo 06.21 mục 8.3 bước 2, như lúc Agent nâng cấp thật: 503 thì chờ đúng Retry-After; lỗi khác
// thì chờ từ 5 giây, gấp đôi mỗi lần, và về 5 giây khi có thêm byte.
//
// Tham số:
//   - ctx:   hạn của cả bài; hết hạn mà chưa đủ thì dừng.
//   - clock: đồng hồ của bài thử.
//   - start: lúc bắt đầu phát sự kiện; After tính từ đây.
//   - d:     gói và lịch tải.
//
// Trả kết quả của Agent; lỗi nằm trong err của nó, không dừng việc gửi sự kiện.
func (a *loadAgent) download(ctx context.Context, clock Clock, start time.Time, d LoadDownload) downloadRow {
	row := downloadRow{agent: a.index}
	random := a.cfg.random()
	begin := start.Add(d.After).Add(time.Duration(random() * float64(d.Spread)))
	if row.err = sleepUntil(ctx, clock, begin); row.err != nil {
		return row
	}
	stream := packageStream{cfg: a.cfg, id: a.id, files: map[string]*streamedFile{},
		req: PackageRequest{Kind: packagecontract.KindAgent, Version: d.Version, Keys: d.Keys}}
	row.started = clock.Now()
	for wait := downloadRetryBase; ; {
		row.attempts++
		received, err := stream.fetch(ctx)
		row.bytes += received
		if err == nil {
			row.finished = clock.Now()
			return row
		}
		unavailable, retry := errors.AsType[*PackageUnavailableError](err)
		if !retry || ctx.Err() != nil {
			row.err = err
			return row
		}
		if received > 0 {
			wait = downloadRetryBase
		}
		pause := unavailable.RetryAfter
		if pause > 0 {
			row.busy++
			row.busyWait += pause
		} else {
			row.broken++
			pause = jittered(wait, random())
			wait = min(2*wait, downloadRetryCap)
		}
		if waitErr := sleepUntil(ctx, clock, clock.Now().Add(pause)); waitErr != nil {
			row.err = fmt.Errorf("%w; lỗi cuối: %w", waitErr, err)
			return row
		}
	}
}

// sleepUntil chờ tới at. Trả ctx.Err() khi ctx xong trước, nil khi đã tới giờ.
func sleepUntil(ctx context.Context, clock Clock, at time.Time) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-clock.After(at.Sub(clock.Now())):
		return nil
	}
}

// packageStream tải một gói đúng như FetchPackage (cùng client, cùng yêu cầu, cùng cách kiểm) nhưng băm thẳng
// byte nhận được thay vì ghi ra đĩa. Trong lab, đĩa của 100 Agent chính là đĩa của Redpanda và PostgreSQL: 10 GB
// ghi cùng lúc sẽ làm Ack chậm đi vì một lý do không có ở nơi chạy thật.
type packageStream struct {
	cfg   Config                   // Địa chỉ, tên và CA của Gateway.
	id    Identity                 // Chứng chỉ của Agent.
	req   PackageRequest           // Gói được giao; Dir để trống.
	files map[string]*streamedFile // Phần đã có của từng tệp, giữ qua các lượt để tải tiếp.
}

// streamedFile là phần đầu đã nhận của một tệp, thay cho tệp tải dở trên đĩa.
type streamedFile struct {
	sum  hash.Hash // SHA-256 của các byte đã nhận.
	size int64     // Số byte đã nhận.
}

// Write băm b và cộng cỡ, để io.Copy đổ thân phản hồi vào đây. Không bao giờ lỗi.
func (f *streamedFile) Write(b []byte) (int, error) {
	f.size += int64(len(b))
	return f.sum.Write(b)
}

// fetch chạy một lượt: tải và kiểm package.manifest, rồi tải phần còn thiếu của từng tệp bằng Range.
//
// Trả số byte nội dung nhận được trong lượt này, và lỗi như FetchPackage.
func (s *packageStream) fetch(ctx context.Context) (int64, error) {
	cert := s.id.TLSCertificate()
	client := PackageClient(s.cfg, &cert)
	defer client.CloseIdleConnections()
	fetch := packageFetch{cfg: s.cfg, client: client, req: s.req}
	pkg, err := fetch.fetchManifest(ctx)
	if err != nil {
		return 0, err
	}
	var received int64
	for _, file := range pkg.Manifest.Files {
		n, err := s.receive(ctx, &fetch, file, pkg.Manifest.ReleasedAt)
		received += n
		if err != nil {
			return received, err
		}
	}
	return received, nil
}

// receive tải phần còn thiếu của một tệp và so mã băm khi đủ byte.
//
// Tham số:
//   - fetch:      lượt tải đang chạy, cho kết nối và cách đổi mã trả thành lỗi.
//   - file:       tệp trong manifest đã kiểm chữ ký số.
//   - releasedAt: giờ phát hành, gửi trong If-Range.
//
// Trả số byte nhận được. Lỗi mạng và 503 là PackageUnavailableError, phần đã nhận còn nguyên; nội dung sai là
// ErrPackageInvalid.
func (s *packageStream) receive(ctx context.Context, fetch *packageFetch, file packagecontract.File, releasedAt time.Time) (int64, error) {
	have := s.files[file.Name]
	if have == nil {
		have = &streamedFile{sum: sha256.New()}
		s.files[file.Name] = have
	}
	var received int64
	if have.size < file.Size {
		resp, err := fetch.get(ctx, file.Name, have.size, releasedAt)
		if err != nil {
			return 0, err
		}
		defer func() { _ = resp.Body.Close() }() // Chỉ đọc; lỗi đọc đã có ở io.Copy.
		if resp.StatusCode == http.StatusOK {
			have.sum.Reset() // Gateway gửi cả tệp từ đầu.
			have.size = 0
		} else if start, ok := contentRangeStart(resp.Header.Get("Content-Range")); !ok || start != have.size {
			return 0, fmt.Errorf("%w: %w", ErrPackageInvalid, shortFile(file, have.size))
		}
		// Hơn cỡ trong manifest một byte, để thấy phản hồi thừa mà không đọc mãi.
		received, err = io.Copy(have, io.LimitReader(networkReader{resp.Body}, file.Size-have.size+1))
		if err != nil {
			return received, err
		}
	}
	if have.size != file.Size || [sha256.Size]byte(have.sum.Sum(nil)) != file.SHA256 {
		return received, fmt.Errorf("%w: tệp %q nhận %d byte, sai cỡ hoặc sai mã băm", ErrPackageInvalid, file.Name, have.size)
	}
	return received, nil
}
