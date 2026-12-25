package agentsim

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Tệp này nối phần làm việc với tệp vào lệnh edr-agent-sim: các vai của lệnh session, và các lệnh đặt tệp, chạy chương
// trình, xem đĩa giả và khu cách ly (xem chú thích của Main).

// FileMode chọn vai của máy giả lập về tệp (EDR_AGENT_SIM_FILES).
type FileMode string

const (
	FilesOn          FileMode = "on"           // Đủ loại trừ, chặn ứng dụng, cách ly, bản kê và khôi phục.
	FilesOff         FileMode = "off"          // Agent Đợt 2: không khai ba mục policy và lệnh khôi phục.
	FilesFailRestore FileMode = "fail-restore" // Mọi lần ghi tệp về chỗ cũ báo hết chỗ: lệnh Lỗi, lý do STORAGE.
)

// fileModes là mọi vai, theo thứ tự in trong thông báo lỗi.
var fileModes = []FileMode{FilesOn, FilesOff, FilesFailRestore}

// UnmarshalText đọc giá trị biến môi trường. Trả lỗi khi không phải một trong các vai, để gõ sai không âm thầm thành
// một Agent bình thường.
func (m *FileMode) UnmarshalText(text []byte) error {
	mode := FileMode(text)
	if !slices.Contains(fileModes, mode) {
		return fmt.Errorf("vai về tệp %q không có, chọn một trong %v", text, fileModes)
	}
	*m = mode
	return nil
}

// UnmarshalText đọc tên một mốc (EDR_AGENT_SIM_FILES_CRASH_AT). Trả lỗi khi không có mốc đó.
func (s *FileStep) UnmarshalText(text []byte) error {
	step := FileStep(text)
	if !slices.Contains(fileSteps, step) {
		return fmt.Errorf("mốc %q không có, chọn một trong %v", text, fileSteps)
	}
	*s = step
	return nil
}

// SimulatedFiles dựng phần làm việc với tệp cho vai mode.
//
// Tham số:
//   - mode:    vai của máy.
//   - crashAt: mốc mà tiến trình phải dừng ngay; rỗng thì không dừng.
//   - exit:    dừng tiến trình, không được trả về; chỉ dùng khi có crashAt.
//
// Trả nil với FilesOff: Config.Files nil nghĩa là không hỗ trợ.
func SimulatedFiles(mode FileMode, crashAt FileStep, exit func()) *FileSupport {
	if mode == FilesOff {
		return nil
	}
	support := &FileSupport{}
	if mode == FilesFailRestore {
		support.DiskFull = func() bool { return true }
	}
	if crashAt != "" {
		support.Step = func(step FileStep) {
			if step == crashAt {
				exit()
			}
		}
	}
	return support
}

// PolicyList là một mục policy về tệp trong JSON của lệnh policy-lists.
type PolicyList struct {
	Digest  string   `json:"digest"`            // SHA-256 của bản đang dùng, hex; rỗng khi chưa áp bản nào.
	Folders []string `json:"folders,omitempty"` // Thư mục loại trừ.
	Files   []string `json:"files,omitempty"`   // Tệp loại trừ hoặc tệp bị chặn.
	SHA256  []string `json:"sha256,omitempty"`  // Mã băm, hex.
}

// policyLists đọc ba danh sách đang dùng từ đĩa, khoá là tên mục như server lưu. Trả lỗi khi đọc tệp lỗi.
func (s *State) policyLists(ctx context.Context) (map[string]PolicyList, error) {
	digests, err := s.policyDigests(ctx)
	if err != nil {
		return nil, err
	}
	exclusions, errExclusions := using(ctx, s.db, uplinkv1.PolicySection_POLICY_SECTION_SCAN_EXCLUSIONS, parseExclusions)
	blocks, errBlocks := using(ctx, s.db, uplinkv1.PolicySection_POLICY_SECTION_APP_BLOCKS, parseBlocks)
	exceptions, errExceptions := using(ctx, s.db, uplinkv1.PolicySection_POLICY_SECTION_FILE_EXCEPTIONS, parseExceptions)
	if err := errors.Join(errExclusions, errBlocks, errExceptions); err != nil {
		return nil, err
	}
	out := map[string]PolicyList{}
	add := func(section uplinkv1.PolicySection, folders, files []string, hashes [][]byte) {
		list := PolicyList{Digest: hex.EncodeToString(digests[section]), Folders: folders, Files: files}
		for _, h := range hashes {
			list.SHA256 = append(list.SHA256, hex.EncodeToString(h))
		}
		out[enumWord(section, "POLICY_SECTION_")] = list
	}
	add(uplinkv1.PolicySection_POLICY_SECTION_SCAN_EXCLUSIONS, exclusions.GetFolders(), exclusions.GetFiles(), exclusions.GetSha256())
	add(uplinkv1.PolicySection_POLICY_SECTION_APP_BLOCKS, nil, blocks.GetFiles(), blocks.GetSha256())
	add(uplinkv1.PolicySection_POLICY_SECTION_FILE_EXCEPTIONS, nil, nil, exceptions.GetSha256())
	return out, nil
}

// printJSON in v thành một dòng JSON để script đọc bằng jq. Không đổi <, >, & thành \u: đường dẫn phải so được bằng mắt.
func printJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// filePath trả đường dẫn mà lệnh về tệp phải làm việc với. Trả lỗi khi biến không được đặt.
func (c CLIConfig) filePath() (string, error) {
	if c.FilePath == "" {
		return "", errors.New("thiếu EDR_AGENT_SIM_FILE_PATH")
	}
	return c.FilePath, nil
}

// runDiskPutCommand là lệnh con disk-put: đặt một tệp lên đĩa giả rồi in nó. Trả lỗi khi thiếu đường dẫn, đường dẫn sai,
// hoặc ghi tệp trạng thái lỗi.
func runDiskPutCommand(ctx context.Context, env cliEnv) error {
	path, err := env.cfg.filePath()
	if err != nil {
		return err
	}
	entry, err := env.st.PutFile(ctx, DiskFile{
		Path: path, Content: []byte(env.cfg.FileContent), Detection: env.cfg.FileDetection,
		Owner: env.cfg.FileOwner, ACL: env.cfg.FileACL, Locked: env.cfg.FileLocked,
	})
	if err != nil {
		return err
	}
	return printJSON(env.stdout, entry)
}

// runDiskLinkCommand là lệnh con disk-link: thay một thư mục bằng liên kết tới EDR_AGENT_SIM_LINK_TARGET, như nhân viên
// tráo thư mục cũ. Trả lỗi như runDiskPutCommand, và khi thiếu đích.
func runDiskLinkCommand(ctx context.Context, env cliEnv) error {
	path, err := env.cfg.filePath()
	if err != nil {
		return err
	}
	if env.cfg.LinkTarget == "" {
		return errors.New("thiếu EDR_AGENT_SIM_LINK_TARGET")
	}
	if err := env.st.LinkFolder(ctx, path, env.cfg.LinkTarget); err != nil {
		return err
	}
	return printJSON(env.stdout, DiskEntry{Path: path, Kind: diskLink, Target: env.cfg.LinkTarget})
}

// runDiskRemoveCommand là lệnh con disk-remove: xoá một tệp, liên kết, hoặc thư mục cùng mọi thứ bên trong. In đường dẫn
// đã xoá. Trả lỗi như runDiskPutCommand, và khi không có gì ở đó.
func runDiskRemoveCommand(ctx context.Context, env cliEnv) error {
	path, err := env.cfg.filePath()
	if err != nil {
		return err
	}
	if err := env.st.RemovePath(ctx, path); err != nil {
		return fmt.Errorf("xoá %s: %w", path, err)
	}
	return printJSON(env.stdout, map[string]string{"removed": path})
}

// runDiskListCommand là lệnh con disk-list: in mọi thứ trên đĩa giả thành một mảng. Trả lỗi khi đọc tệp trạng thái lỗi.
func runDiskListCommand(ctx context.Context, env cliEnv) error {
	entries, err := env.st.Disk(ctx)
	if err != nil {
		return err
	}
	return printJSON(env.stdout, entries)
}

// runQuarantineListCommand là lệnh con quarantine-list: in sổ cách ly thành một mảng. Trả lỗi khi đọc tệp trạng thái lỗi.
func runQuarantineListCommand(ctx context.Context, env cliEnv) error {
	items, err := env.st.Quarantine(ctx)
	if err != nil {
		return err
	}
	return printJSON(env.stdout, items)
}

// runPolicyListsCommand là lệnh con policy-lists: in ba danh sách về tệp đang dùng. Trả lỗi khi đọc tệp trạng thái lỗi.
func runPolicyListsCommand(ctx context.Context, env cliEnv) error {
	lists, err := env.st.policyLists(ctx)
	if err != nil {
		return err
	}
	return printJSON(env.stdout, lists)
}

// fileRequestTimeout: thời gian chờ lệnh session trả lời một lần mở hay chạy tệp. Lệnh đó đọc yêu cầu mỗi requestPoll,
// nên quá hạn này là không có lệnh session nào đang chạy.
const fileRequestTimeout = 30 * time.Second

// runOpenFileCommand là lệnh con open-file: mở một tệp để đọc qua lệnh session đang chạy, in kết quả. Trả lỗi như
// runDiskPutCommand, và khi không có lệnh session nào trả lời.
func runOpenFileCommand(ctx context.Context, env cliEnv) error {
	return accessFile(ctx, env, 1, env.st.OpenFile)
}

// runProgramCommand là lệnh con run-program: chạy một chương trình EDR_AGENT_SIM_RUN_TIMES lần liền nhau qua lệnh session
// đang chạy, in mỗi lần một dòng. Lỗi như runOpenFileCommand.
func runProgramCommand(ctx context.Context, env cliEnv) error {
	return accessFile(ctx, env, env.cfg.RunTimes, env.st.RunProgram)
}

// accessFile gọi access times lần với đường dẫn trong cấu hình và in từng kết quả. Trả lỗi khi thiếu đường dẫn, không ai
// trả lời trong fileRequestTimeout, đọc ghi tệp trạng thái lỗi, hoặc in không được.
func accessFile(ctx context.Context, env cliEnv, times int, access func(context.Context, string) (FileAccess, error)) error {
	path, err := env.cfg.filePath()
	if err != nil {
		return err
	}
	for range times {
		waitCtx, cancel := context.WithTimeout(ctx, fileRequestTimeout)
		got, err := access(waitCtx, path)
		cancel()
		if errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("không có lệnh session nào đang chạy trên %s: %w", env.cfg.StateFile, err)
		}
		if err != nil {
			return err
		}
		if err := printJSON(env.stdout, got); err != nil {
			return err
		}
	}
	return nil
}
