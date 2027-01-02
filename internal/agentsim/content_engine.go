package agentsim

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Tệp này đóng vai công cụ quét (06.20 mục 24.5): mỗi gói lab mang tệp behavior.json nói gói đó làm công cụ quét hay Agent cư xử
// thế nào, để một bản hỏng là một gói ký thật chứ không phải công tắc.

// ErrContentCrashed: Agent chết đột ngột vì bộ nhận diện, như Windows sập. Bọc ErrProgramDied nên không ai ghi dấu dừng sạch;
// RunPrograms khởi động lại như Windows bật lại dịch vụ.
var ErrContentCrashed = fmt.Errorf("bộ nhận diện làm Agent chết: %w", ErrProgramDied)

const (
	// earlyCrashAfter, lateCrashAfter: các gói early_crash và late_crash làm Agent chết bao lâu sau mỗi lần nạp xong hay khởi động.
	earlyCrashAfter = 30 * time.Second
	lateCrashAfter  = 90 * time.Second
)

// contentBehavior là cách một gói lab cư xử.
type contentBehavior string

const (
	contentBehaves     contentBehavior = "ok"           // Chạy bình thường.
	contentRefused     contentBehavior = "engine"       // Công cụ quét từ chối nạp.
	contentHangs       contentBehavior = "hang"         // Nạp không bao giờ xong.
	contentCrashes1st  contentBehavior = "crash"        // Agent chết ngay khi nạp.
	contentCrashEarly  contentBehavior = "early_crash"  // Agent chết trong phút đầu sau khi nạp xong, và sau mỗi lần khởi động.
	contentCrashLate   contentBehavior = "late_crash"   // Agent chết một phút rưỡi sau khi nạp xong, và sau mỗi lần khởi động.
	contentCrashOnce   contentBehavior = "crash_once"   // Như late_crash nhưng chỉ một lần, rồi chạy bình thường.
	contentSilent      contentBehavior = "silent"       // Báo đã nạp rồi thôi nối server.
	contentSilentEarly contentBehavior = "silent_early" // Thôi nối server trước khi kịp báo.
	contentQuarantines contentBehavior = "quarantine"   // Cách ly một số tệp ngay sau khi nạp; viết "quarantine:N".
)

// maxPlayedQuarantines: số tệp tối đa một gói lab cách ly, để gõ nhầm một số không làm đầy hàng đợi.
const maxPlayedQuarantines = 1000

// contentPlay là vai của một gói lab.
type contentPlay struct {
	behavior    contentBehavior
	quarantines int // Số tệp phải cách ly, với contentQuarantines.
}

// parseContentPlay đọc giá trị behavior của gói lab; rỗng là ok. Trả lỗi khi không có vai nào như vậy.
func parseContentPlay(text string) (contentPlay, error) {
	name, count, counted := strings.Cut(text, ":")
	play := contentPlay{behavior: contentBehavior(name)}
	switch play.behavior {
	case "":
		play.behavior = contentBehaves
	case contentBehaves, contentRefused, contentHangs, contentCrashes1st, contentCrashEarly, contentCrashLate, contentCrashOnce,
		contentSilent, contentSilentEarly:
	case contentQuarantines:
		n, err := strconv.Atoi(count)
		if err != nil || n < 1 || n > maxPlayedQuarantines {
			return contentPlay{}, fmt.Errorf("behavior %q: cần quarantine:N với N từ 1 đến %d", text, maxPlayedQuarantines)
		}
		play.quarantines = n
		return play, nil
	default:
		return contentPlay{}, fmt.Errorf("behavior %q không có", text)
	}
	if counted {
		return contentPlay{}, fmt.Errorf("behavior %q: chỉ quarantine có số đi kèm", text)
	}
	return play, nil
}

// play băm lại gói ref như công cụ quét mở nó, rồi đọc vai của gói. Gói không có behavior.json thì chạy như ok. Trả lỗi khi gói
// không còn trọn hoặc vai viết sai: công cụ quét không mở được gói như vậy.
func (d *contentDisk) play(ref contentRef) (contentPlay, error) {
	if _, _, err := d.open(ref); err != nil {
		return contentPlay{}, err
	}
	data, err := d.root.ReadFile(filepath.Join(ref.dir(), behaviorFile))
	if errors.Is(err, fs.ErrNotExist) {
		return contentPlay{behavior: contentBehaves}, nil
	}
	if err != nil {
		return contentPlay{}, err
	}
	var file struct {
		Behavior string `json:"behavior"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return contentPlay{}, fmt.Errorf("%s sai khuôn: %w", behaviorFile, err)
	}
	return parseContentPlay(file.Behavior)
}

// crashAfter trả gói làm Agent chết bao lâu sau khi nạp xong hay khởi động.
//
// crashed là số lần Máy đã chết vì gói này, theo sổ. Trả false khi gói không làm Agent chết.
func (p contentPlay) crashAfter(crashed int) (time.Duration, bool) {
	switch p.behavior {
	case contentCrashEarly:
		return earlyCrashAfter, true
	case contentCrashLate:
		return lateCrashAfter, true
	case contentCrashOnce:
		return lateCrashAfter, crashed == 0
	}
	return 0, false
}

// errEngineTimeout: quá loadLimit mà công cụ quét chưa nhận gói.
var errEngineTimeout = fmt.Errorf("công cụ quét chưa nạp xong sau %d phút", int(loadLimit/time.Minute))

// engineLoad bảo công cụ quét nạp gói ref và chờ kết quả, tối đa loadLimit. Hạn đo bằng đồng hồ đơn điệu, vốn đứng yên lúc Máy
// ngủ: gập máy giữa lúc nạp thì mở ra nạp tiếp, không phải là công cụ quét treo.
//
// Trả vai của gói khi nạp được; ErrContentCrashed khi Agent chết giữa lúc nạp; lỗi của ctx khi Agent được bảo dừng; lỗi khác là
// vì sao công cụ quét không nhận gói.
func (c *contentAgent) engineLoad(ctx context.Context, ref contentRef) (contentPlay, error) {
	limit := c.clock.After(loadLimit)
	play, err := c.disk.play(ref)
	if err != nil {
		return contentPlay{}, err
	}
	switch play.behavior {
	case contentRefused:
		return contentPlay{}, errors.New("công cụ quét từ chối tệp mẫu")
	case contentCrashes1st:
		return contentPlay{}, ErrContentCrashed
	}
	var done <-chan time.Time // nil với gói hang: không bao giờ xong.
	if play.behavior != contentHangs {
		done = c.clock.After(c.support.LoadTime)
	}
	select {
	case <-ctx.Done():
		return contentPlay{}, ctx.Err()
	case <-limit:
		return contentPlay{}, errEngineTimeout
	case <-done:
		return play, nil
	}
}

// quarantineSample đặt một tệp mang mẫu detection vào path trên đĩa giả rồi cách ly nó ngay, như bộ nhận diện vừa nạp nhận nhầm
// một tệp có sẵn trên Máy. Trả lỗi khi đọc, ghi tệp trạng thái lỗi.
func (g *fileGuard) quarantineSample(ctx context.Context, path, detection string) error {
	if _, err := g.st.PutFile(ctx, DiskFile{Path: path, Content: []byte(path), Detection: detection}); err != nil {
		return err
	}
	node, err := resolvePath(ctx, g.st.db, path)
	if err != nil {
		return err
	}
	_, _, err = g.isolate(ctx, node.id, detection)
	return err
}
