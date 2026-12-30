package agentsim

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// Tệp này nối bộ nhận diện vào lệnh edr-agent-sim: phần của lệnh session, các dòng nó in, và lệnh content-state (xem chú thích của
// Main, mục "Bộ nhận diện").

// contentSupport dựng việc nhận và nạp bộ nhận diện cho lệnh session.
//
// Tham số:
//   - ctx: cho dòng log.
//   - out: nơi in mỗi sự kiện một dòng; phải an toàn khi ghi song song.
//
// Trả nil khi EDR_AGENT_SIM_SUPPORTS_CONTENT tắt. Không đọc được thư mục khoá công khai thì vẫn chạy mà không tin khoá nào: mọi gói
// thành PACKAGE_INVALID, và phiên của Máy không bị ảnh hưởng.
func (env cliEnv) contentSupport(ctx context.Context, out io.Writer) *ContentSupport {
	if !env.cfg.SupportsContent {
		return nil
	}
	keys, err := packagecontract.LoadTrustedKeys(env.cfg.PackageKeysDir)
	if err != nil {
		env.sim.logger().WarnContext(ctx, "không có khoá công khai nào, mọi bộ nhận diện sẽ bị từ chối", "err", err)
	}
	return &ContentSupport{
		Keys: keys, LoadTime: env.cfg.ContentLoadTime,
		// In lỗi thì thôi: mất một dòng cho script không được làm hỏng lần nạp.
		OnContent: func(e ContentEvent) { _, _ = io.WriteString(out, contentLine(e)) },
	}
}

// contentLine là dòng cho một ContentEvent. Lời giải thích và lỗi đứng cuối, trong ngoặc kép, vì có dấu cách.
func contentLine(e ContentEvent) string {
	line := fmt.Sprintf("content-%s version=%s", e.Action, e.Version)
	switch e.Action {
	case ContentDownload:
		reason := ""
		if e.Err != nil {
			reason = e.Err.Error()
		}
		line += fmt.Sprintf(" files=%d downloaded=%d resumed=%d err=%q", e.Files, e.Downloaded, e.Resumed, reason)
	case ContentAsk:
		line += fmt.Sprintf(" answer=%s no_usable=%t", e.Answer, e.NoUsable)
	case ContentFailed:
		line += fmt.Sprintf(" failure=%s detail=%q", enumWord(e.Failure, "CONTENT_FAILURE_"), e.Detail)
	}
	return line + "\n"
}

// ContentState là những gì Máy nhớ về bộ nhận diện, đọc từ sổ trên đĩa mà không nối Gateway.
type ContentState struct {
	Loaded      string           `json:"loaded"`      // Bản đang chạy; rỗng là không có.
	Previous    string           `json:"previous"`    // Bản để tự về; rỗng là không có.
	Assigned    string           `json:"assigned"`    // Bản được giao gần nhất; rỗng là không có.
	Loading     string           `json:"loading"`     // Bản đang nạp dở; rỗng là không có.
	ActedMark   int64            `json:"acted_mark"`  // Dấu của bản đang chạy.
	SeenMark    int64            `json:"seen_mark"`   // Dấu lớn nhất từng thấy.
	Trusted     bool             `json:"trusted"`     // Bản đang chạy đã chạy yên đủ 8 giờ.
	Crashes     int              `json:"crashes"`     // Số lần Máy chết vì bản đang chạy.
	Quarantined uint32           `json:"quarantined"` // Số tệp đã cách ly từ lúc nạp bản đang chạy.
	Failed      string           `json:"failed"`      // Bản không dùng được gần nhất; rỗng là không có.
	Failure     string           `json:"failure"`     // Lý do, hoặc none.
	Detail      string           `json:"detail"`      // Lời giải thích của lần lỗi đó.
	Stop        string           `json:"stop"`        // Lần chạy gần nhất dừng thế nào: clean, running (còn chạy hoặc vừa chết), trial.
	Held        map[string]int64 `json:"held"`        // Số byte của từng gói trên đĩa, theo phiên bản, kể cả gói đang tải.
}

// ReadContentState đọc thư mục bộ nhận diện cạnh stateFile. Không ghi gì, nên chạy được cả khi lệnh session đang chạy. Trả lỗi khi
// có thư mục mà đọc không được.
func ReadContentState(stateFile string) (ContentState, error) {
	out := ContentState{Failure: "none", Stop: string(stoppedClean), Held: map[string]int64{}}
	disk, err := viewContentDisk(stateFile)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return ContentState{}, err
	}
	defer disk.close()
	ledger, err := disk.load()
	if err != nil {
		return ContentState{}, err
	}
	if running := ledger.Running; running != nil {
		out.Loaded, out.ActedMark, out.Trusted, out.Crashes = running.Version, running.Mark, running.Trusted, ledger.crashes(running.contentRef)
	}
	if ledger.Previous != nil {
		out.Previous = ledger.Previous.Version
	}
	if ledger.Loading != nil {
		out.Loading = ledger.Loading.Version
	}
	if f := ledger.Failure; f != nil {
		out.Failed, out.Failure, out.Detail = f.Version, enumWord(f.Reason, "CONTENT_FAILURE_"), f.Detail
	}
	if ledger.Stop != "" {
		out.Stop = string(ledger.Stop)
	}
	out.Assigned, out.SeenMark, out.Quarantined = ledger.target().Version, ledger.SeenMark, ledger.Quarantined
	out.Held, err = disk.held()
	return out, err
}

// held trả số byte của từng gói trên đĩa, theo phiên bản. Trả lỗi của đĩa.
func (d *contentDisk) held() (map[string]int64, error) {
	held := map[string]int64{}
	err := fs.WalkDir(d.root.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if dir := filepath.Dir(path); !entry.IsDir() && dir != "." {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			version, _, _ := strings.Cut(dir, "-") // Ngược với contentRef.dir.
			held[version] += info.Size()
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) { // Lệnh session vừa dọn trong lúc đang đọc thì trả phần đã thấy.
		return nil, fmt.Errorf("xem các bộ nhận diện trên đĩa: %w", err)
	}
	return held, nil
}

// runContentStateCommand là lệnh con content-state: in ContentState thành một dòng JSON. Trả lỗi khi đọc đĩa lỗi hay in không được.
func runContentStateCommand(_ context.Context, env cliEnv) error {
	state, err := ReadContentState(env.cfg.StateFile)
	if err != nil {
		return err
	}
	return printJSON(env.stdout, state)
}
