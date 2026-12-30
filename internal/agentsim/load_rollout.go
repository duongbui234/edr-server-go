package agentsim

// Phần bộ nhận diện của bài thử tải "content" (ticket 16 Phase 6; 06.20 mục 24): mỗi Agent của bài nhận nội dung qua policy,
// tải qua Agent Gateway, xin phép, nạp và báo trong Status, bằng đúng contentAgent mà lệnh session dùng.
//
// Hai chỗ khác Agent thật, cả hai vì 100 Máy giả chung một đĩa (hai bản 300 MB mỗi Máy là 60 GB):
//   - Tệp của bản cũ được hard link từ một thư mục mẫu thay vì tải qua mạng. Bên tải vẫn băm lại từng tệp và chỉ tải phần thiếu.
//   - Tệp không đổi từ bản cũ sang bản mới được hard link thay vì chép (contentDisk.linkUnchanged).
// Byte đi qua Gateway của bản mới là thật; thời gian chép gần 300 MB trên đĩa của từng Máy thì bài này không đo.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// LoadRollout là cấu hình bộ nhận diện của bài thử tải.
type LoadRollout struct {
	// Keys: khoá công khai kiểm chữ ký số của gói, như khoá có sẵn trong Agent.
	Keys packagecontract.TrustedKeys
	// SeedVersion, SeedDir: phiên bản mà các tệp đã nằm sẵn trong SeedDir. Lượt tải đúng phiên bản đó chỉ còn tải manifest.
	SeedVersion, SeedDir string
	// LoadTime: công cụ quét giả nạp một gói trong bao lâu.
	LoadTime time.Duration
}

// contentRow là một sự kiện bộ nhận diện của một Agent, một dòng của content.csv.
type contentRow struct {
	agent int          // Chỉ số Agent.
	at    time.Time    // Lúc xảy ra, theo đồng hồ của bài.
	event ContentEvent // Tải, xin phép, lỗi hay đổi bản đang chạy.
}

// openContent dựng bộ nhận diện và bên nhận policy cho Agent a, gắn vào a.cfg. Phía gọi đóng bằng a.cfg.content.close().
//
// Tham số:
//   - ctx:     cho lần mở sổ.
//   - a:       Agent đã đăng ký; a.cfg đã có địa chỉ Gateway.
//   - rollout: khoá, thư mục mẫu và thời gian nạp.
//   - clock:   đồng hồ của bài thử.
//
// Trả lỗi khi không mở được thư mục bộ nhận diện cạnh tệp trạng thái.
func (r *loadRun) openContent(ctx context.Context, a *loadAgent, rollout LoadRollout, clock Clock) error {
	a.cfg.Content = &ContentSupport{
		Keys:     rollout.Keys,     // Thiếu thì mọi gói thành PACKAGE_INVALID.
		LoadTime: rollout.LoadTime, // Công cụ quét giả.
		OnContent: func(e ContentEvent) { // Số đo của bài: mốc nạp xong, số tệp và byte tải.
			r.mu.Lock()
			defer r.mu.Unlock()
			r.contents = append(r.contents, contentRow{agent: a.index, at: clock.Now(), event: e})
		},
		fetch: rollout.fetch, // Tệp của bản cũ lấy từ thư mục mẫu.
		// Tệp không đổi: link thay vì chép, xem chú thích đầu tệp.
		adjustDisk: func(d *contentDisk) { d.linkUnchanged = true },
	}
	content, err := newContentAgent(ctx, a.cfg, a.id, a.st)
	if err != nil {
		return err
	}
	a.cfg.content = content // newPolicyAgent đọc trường này để khai mục CONTENT.
	a.cfg.Policy = &PolicySupport{}
	a.cfg.policy = newPolicyAgent(a.cfg, a.st, newMachineTime(clock, a.cfg.Policy), nil)
	return nil
}

// fetch là FetchPackage, thêm việc đặt sẵn tệp mẫu vào thư mục đang dựng khi gói là SeedVersion. Trả lỗi của đĩa hoặc của
// FetchPackage.
func (l LoadRollout) fetch(ctx context.Context, cfg Config, id Identity, req PackageRequest) (FetchedPackage, error) {
	if req.Version.String() == l.SeedVersion {
		if err := linkFiles(l.SeedDir, req.Dir); err != nil {
			return FetchedPackage{}, fmt.Errorf("đặt tệp mẫu: %w", err)
		}
	}
	return FetchPackage(ctx, cfg, id, req)
}

// linkFiles hard link mọi tệp trong from vào thư mục to, tạo to nếu chưa có. Tệp đã có thì giữ. Trả lỗi của đĩa.
func linkFiles(from, to string) error {
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(to, 0o700); err != nil {
		return err
	}
	for _, entry := range entries {
		err := os.Link(filepath.Join(from, entry.Name()), filepath.Join(to, entry.Name()))
		if err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
	}
	return nil
}

// startContent chạy bộ nhận diện của mọi Agent có nó. Agent chết vì gói thì ghi vào Agent đó.
//
// Trả hàm dừng và chờ mọi goroutine thoát; gọi nhiều lần được. Không Agent nào có bộ nhận diện thì hàm không làm gì.
func startContent(ctx context.Context, agents []*loadAgent) (stop func()) {
	runCtx, cancel := context.WithCancel(ctx)
	var running sync.WaitGroup
	for _, a := range agents {
		if content := a.cfg.content; content != nil {
			running.Go(func() {
				if err := content.run(runCtx); err != nil {
					a.fail(fmt.Errorf("bộ nhận diện: %w", err))
				}
			})
		}
	}
	return func() {
		cancel()
		running.Wait()
	}
}

// writeContentEvents ghi content.csv vào dir. busy là 1 khi lượt tải bị trả 503 kèm Retry-After. Trả lỗi ghi tệp.
func writeContentEvents(dir string, rows []contentRow) error {
	out := [][]string{{"agent", "at_ms", "action", "version", "files", "bytes", "busy", "error"}}
	for _, r := range rows {
		var failure, busy string
		busy = "0"
		if r.event.Err != nil {
			failure = r.event.Err.Error()
			if unavailable, ok := errors.AsType[*PackageUnavailableError](r.event.Err); ok && unavailable.RetryAfter > 0 {
				busy = "1"
			}
		}
		if r.event.Action == ContentFailed {
			failure = enumWord(r.event.Failure, "CONTENT_FAILURE_") + ": " + r.event.Detail
		}
		out = append(out, []string{
			strconv.Itoa(r.agent), strconv.FormatInt(r.at.UnixMilli(), 10), string(r.event.Action), r.event.Version,
			strconv.Itoa(r.event.Files), strconv.FormatInt(r.event.Downloaded, 10), busy, failure,
		})
	}
	return writeCSV(filepath.Join(dir, "content.csv"), out)
}
