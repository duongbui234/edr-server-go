package agentsim

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Tệp này giữ khuôn trên đĩa của việc tự nâng cấp (06.21 mục 8.1). Mọi thứ nằm trong một thư mục cạnh tệp trạng thái:
//
//	agent.db                   danh tính, hàng đợi gửi, mốc đã Ack, sổ lệnh… dùng chung cho mọi phiên bản
//	agent.db-upgrade/
//	  slot-a/, slot-b/         hai ngăn, chỉ chứa tệp chương trình
//	  active                   ngăn đang dùng, và mã lần chạy thử (activeSlot)
//	  trial                    sổ chạy thử, chỉ bộ khởi động ghi (trialLog)
//	  progress                 tiến độ, chỉ Agent ghi (upgradeProgress)
//	  downloads/<phiên bản>/   gói đang tải hoặc đã tải đủ

const (
	upgradeDirSuffix = "-upgrade"      // Nối vào đường dẫn tệp trạng thái, nên mỗi Máy giả lập có một thư mục riêng.
	activeFile       = "active"        // Bộ khởi động đọc tệp này trước tiên.
	trialFile        = "trial"         // Sổ chạy thử.
	progressFile     = "progress"      // Tệp tiến độ.
	downloadsDir     = "downloads"     // Phần đã tải, giữ qua các lần khởi động.
	behaviorFile     = "behavior.json" // Tệp trong gói lab nói chương trình cư xử thế nào (programFile).
)

// slotName là tên một ngăn, đúng như ghi trong tệp active.
type slotName string

const (
	slotA slotName = "a" // Ngăn của lần cài đầu tiên.
	slotB slotName = "b"
)

// dir trả tên thư mục của ngăn.
func (s slotName) dir() string { return "slot-" + string(s) }

// other trả ngăn còn lại, nơi cài bản mới.
func (s slotName) other() slotName {
	if s == slotA {
		return slotB
	}
	return slotA
}

// activeSlot là nội dung tệp active. Previous và TrialID chỉ có trong lúc chạy thử; bỏ hai trường đó là chốt ngăn.
type activeSlot struct {
	Slot     slotName `json:"slot"`               // Ngăn đang dùng.
	Previous slotName `json:"previous,omitempty"` // Ngăn cũ, để quay về khi bản mới hỏng.
	TrialID  string   `json:"trial_id,omitempty"` // Mã lần chạy thử, 16 byte ngẫu nhiên viết hex.
}

// trialLog là sổ chạy thử, chỉ bộ khởi động ghi (mục 8.4). Mọi con số và kết luận trong đó chỉ nói về lần chạy thử TrialID.
type trialLog struct {
	TrialID       string `json:"trial_id"`       // Chép từ active; khác nhau nghĩa là sổ của lần trước.
	UncleanStarts int    `json:"unclean_starts"` // Số lần khởi động mà chưa có dấu dừng sạch.
	// MinutesInSession: số phút ở trong phiên của các lần chạy đã dừng sạch. Lần chạy bị sập thì không được cộng.
	MinutesInSession int `json:"minutes_in_session"`
	// MinutesOutOfSession: số phút Máy bật mà không ở trong phiên, từ lần rời phiên gần nhất. Ghi lại mỗi phút, nên Máy hay
	// mất điện cũng không đếm lại từ đầu.
	MinutesOutOfSession int       `json:"minutes_out_of_session"`
	Verdict             trialSign `json:"verdict"` // Kết luận; rỗng là chưa kết luận.
}

// upgradeDisk đọc và ghi thư mục nâng cấp của một Máy. Mọi đường dẫn mở qua os.Root nên không thoát ra ngoài thư mục.
type upgradeDisk struct {
	dir  string // Đường dẫn thư mục, để giao cho bên tải gói và bên đo chỗ trống.
	root *os.Root
	// power được hỏi trước từng lần đổi đĩa; lỗi của nó bỏ lần đó. Chỉ bài thử đặt, để cắt điện giữa hai lần ghi bất kỳ; khi đó
	// không đẩy gì xuống đĩa thật, vì máy chạy bài thử không mất điện.
	power func() error
}

// powered hỏi power nếu có.
func (d *upgradeDisk) powered() error {
	if d.power == nil {
		return nil
	}
	return d.power()
}

// sync đưa nội dung của f xuống đĩa. Trả lỗi của đĩa.
func (d *upgradeDisk) sync(f *os.File) error {
	if d.power != nil {
		return nil
	}
	return f.Sync()
}

// openUpgradeDisk mở thư mục nâng cấp cạnh stateFile, tạo nếu chưa có. Phía gọi gọi close. Trả lỗi của đĩa.
func openUpgradeDisk(stateFile string) (*upgradeDisk, error) {
	dir := stateFile + upgradeDirSuffix
	// 0o700: chương trình và gói chưa kiểm xong chỉ tiến trình Agent được đụng tới, như tệp trạng thái.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("tạo thư mục nâng cấp: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("mở thư mục nâng cấp: %w", err)
	}
	return &upgradeDisk{dir: dir, root: root}, nil
}

// viewUpgradeDisk mở thư mục nâng cấp cạnh stateFile để đọc, không tạo gì. Phía gọi gọi close. Trả lỗi bọc fs.ErrNotExist khi
// Máy chưa có thư mục đó, hoặc lỗi của đĩa.
func viewUpgradeDisk(stateFile string) (*upgradeDisk, error) {
	dir := stateFile + upgradeDirSuffix
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("mở thư mục nâng cấp: %w", err)
	}
	return &upgradeDisk{dir: dir, root: root}, nil
}

// close đóng tay cầm thư mục. Không còn gì chờ ghi: mọi tệp đã đóng và báo lỗi riêng.
func (d *upgradeDisk) close() { _ = d.root.Close() }

// downloadDir trả đường dẫn thư mục tải của một phiên bản đã kiểm khuôn.
func (d *upgradeDisk) downloadDir(version string) string {
	return filepath.Join(d.dir, downloadsDir, version)
}

// read đọc một trong ba tệp JSON của thư mục.
//
// Tham số:
//   - name: activeFile, trialFile hoặc progressFile.
//   - into: con trỏ nhận nội dung.
//
// Trả found = false khi chưa có tệp; lỗi khi không đọc được hoặc nội dung sai khuôn.
func (d *upgradeDisk) read(name string, into any) (found bool, err error) {
	data, err := d.root.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("đọc tệp %s: %w", name, err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		return false, fmt.Errorf("tệp %s sai khuôn: %w", name, err)
	}
	return true, nil
}

// verdict trả kết luận trong sổ chạy thử cho đúng lần trialID; signNone khi sổ là của lần khác hoặc lần đó chưa có kết luận.
// Trả lỗi khi không đọc được sổ.
func (d *upgradeDisk) verdict(trialID string) (trialSign, error) {
	var log trialLog
	if _, err := d.read(trialFile, &log); err != nil {
		return signNone, err
	}
	if trialID == "" || log.TrialID != trialID {
		return signNone, nil
	}
	return log.Verdict, nil
}

// write thay một tệp JSON trong một bước: mất điện lúc nào cũng còn trọn bản cũ hoặc trọn bản mới.
//
// Tham số:
//   - name:  như read.
//   - value: nội dung mới.
//
// Trả lỗi của đĩa; khi đó tệp cũ còn nguyên.
func (d *upgradeDisk) write(name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("mã hoá tệp %s: %w", name, err)
	}
	partial := PartialFile(name)
	if err := d.writeFile(partial, data); err != nil {
		return fmt.Errorf("ghi tệp %s: %w", name, err)
	}
	if err := d.powered(); err != nil {
		return fmt.Errorf("thay tệp %s: %w", name, err)
	}
	if err := d.root.Rename(partial, name); err != nil {
		return fmt.Errorf("thay tệp %s: %w", name, err)
	}
	return d.syncDir(".")
}

// writeFile ghi trọn data vào name và đưa xuống đĩa trước khi trả về. Trả lỗi của đĩa.
func (d *upgradeDisk) writeFile(name string, data []byte) error {
	if err := d.powered(); err != nil {
		return err
	}
	f, err := d.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	// Sync trước khi đổi tên: thiếu nó thì mất điện có thể để lại một tệp mang tên thật mà rỗng.
	return errors.Join(err, d.sync(f), f.Close())
}

// syncDir đưa các lần tạo và đổi tên trong thư mục name xuống đĩa. Trả lỗi của đĩa.
func (d *upgradeDisk) syncDir(name string) error {
	dir, err := d.root.Open(name)
	if err != nil {
		return fmt.Errorf("mở thư mục nâng cấp: %w", err)
	}
	if err := errors.Join(d.sync(dir), dir.Close()); err != nil {
		return fmt.Errorf("ghi thư mục nâng cấp: %w", err)
	}
	return nil
}

// keepDownloads xoá phần đã tải của mọi phiên bản trừ keep; keep rỗng thì xoá hết. Trả lỗi của đĩa.
func (d *upgradeDisk) keepDownloads(keep string) error {
	entries, err := fs.ReadDir(d.root.FS(), downloadsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("xem các gói đã tải: %w", err)
	}
	for _, entry := range entries {
		if entry.Name() == keep {
			continue
		}
		if err := d.powered(); err != nil {
			return fmt.Errorf("xoá gói đã tải: %w", err)
		}
		if err := d.root.RemoveAll(filepath.Join(downloadsDir, entry.Name())); err != nil {
			return fmt.Errorf("xoá gói đã tải: %w", err)
		}
	}
	return nil
}
