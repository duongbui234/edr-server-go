package agentsim

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// Tệp này nối việc tự nâng cấp vào lệnh edr-agent-sim: phần nâng cấp của lệnh session, các dòng nó in, và lệnh
// upgrade-state (xem chú thích của Main, mục "Nâng cấp").

// upgradeSupport dựng việc tự nâng cấp cho lệnh session.
//
// Tham số:
//   - ctx:     cho dòng log.
//   - program: chương trình trong ngăn đang dùng.
//   - out:     nơi in mỗi sự kiện một dòng; phải an toàn khi ghi song song.
//
// Trả nil khi EDR_AGENT_SIM_SUPPORTS_UPGRADE tắt. Không đọc được thư mục khoá công khai thì vẫn chạy mà không tin khoá nào:
// mọi gói thành "không qua được kiểm tra", và phiên của Máy không bị ảnh hưởng.
func (env cliEnv) upgradeSupport(ctx context.Context, program *Program, out io.Writer) *UpgradeSupport {
	if !env.cfg.SupportsUpgrade {
		return nil
	}
	keys, err := packagecontract.LoadTrustedKeys(env.cfg.PackageKeysDir)
	if err != nil {
		env.sim.logger().WarnContext(ctx, "không có khoá công khai nào, mọi bản cập nhật sẽ bị từ chối", "err", err)
	}
	return &UpgradeSupport{
		Program: program, Keys: keys,
		// In lỗi thì thôi: mất một dòng cho script không được làm hỏng lần nâng cấp.
		OnUpgrade: func(e UpgradeEvent) { _, _ = io.WriteString(out, upgradeLine(e)) },
	}
}

// upgradeLine là dòng cho một lần hỏi server hoặc một lượt tải. Lời giải thích và lỗi đứng cuối, trong ngoặc kép, vì có dấu
// cách.
func upgradeLine(e UpgradeEvent) string {
	if e.Answer == "" {
		reason := ""
		if e.Err != nil {
			reason = e.Err.Error()
		}
		return fmt.Sprintf("upgrade-download version=%s downloaded=%d resumed=%d err=%q\n", e.Version, e.Downloaded, e.Resumed, reason)
	}
	return fmt.Sprintf("upgrade version=%s state=%s failure=%s answer=%s detail=%q\n",
		e.Version, enumWord(e.State, "UPGRADE_STATE_"), enumWord(e.Failure, "UPGRADE_FAILURE_"), e.Answer, e.Detail)
}

// UpgradeState là những gì Máy nhớ về việc nâng cấp, đọc từ đĩa mà không nối Gateway.
type UpgradeState struct {
	Version   string           `json:"version"`   // Phiên bản trong ngăn đang dùng.
	Slot      string           `json:"slot"`      // "a" hoặc "b"; rỗng khi lệnh session chưa chạy lần nào.
	OnTrial   bool             `json:"on_trial"`  // Ngăn đang dùng chưa được chốt.
	Target    string           `json:"target"`    // Đích gần nhất đã nhận; rỗng khi chưa có hoặc server không đặt.
	Task      *UpgradeRecord   `json:"task"`      // Việc gần nhất; null khi không có gì để kể.
	Failed    []UpgradeRecord  `json:"failed"`    // Các phiên bản không tự thử lại nữa, cũ trước mới sau.
	Downloads map[string]int64 `json:"downloads"` // Số byte đang giữ của mỗi phiên bản đã tải, kể cả phần tải dở.
}

// UpgradeRecord là một phiên bản trong UpgradeState.
type UpgradeRecord struct {
	Version string `json:"version"`
	State   string `json:"state"`   // Như trạng thái server lưu: waiting, downloading, restarting, failed, held.
	Failure string `json:"failure"` // Lý do, hoặc none.
	Detail  string `json:"detail"`
}

// ReadUpgradeState đọc thư mục nâng cấp cạnh stateFile. Không ghi gì, nên chạy được cả khi lệnh session đang chạy.
//
// Tham số:
//   - stateFile: tệp trạng thái của Máy.
//   - first:     phiên bản của ngăn đầu tiên, để trả khi Máy chưa có ngăn nào.
//
// Trả lỗi khi có thư mục mà đọc không được.
func ReadUpgradeState(stateFile string, first packagecontract.Version) (UpgradeState, error) {
	out := UpgradeState{Version: first.String(), Failed: []UpgradeRecord{}, Downloads: map[string]int64{}}
	disk, err := viewUpgradeDisk(stateFile)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return UpgradeState{}, err
	}
	defer disk.close()
	var active activeSlot
	found, err := disk.read(activeFile, &active)
	if err != nil || !found {
		return out, err
	}
	version, _, err := disk.readProgram(active.Slot)
	if err != nil {
		return UpgradeState{}, err
	}
	out.Version, out.Slot, out.OnTrial = version.String(), string(active.Slot), active.TrialID != ""
	var progress upgradeProgress
	if _, err := disk.read(progressFile, &progress); err != nil {
		return UpgradeState{}, err
	}
	out.Target = progress.target().GetVersion()
	if t := progress.Task; t != nil {
		out.Task = &UpgradeRecord{Version: t.Version, State: enumWord(t.State, "UPGRADE_STATE_"), Failure: enumWord(t.Failure, "UPGRADE_FAILURE_"), Detail: t.Detail}
	}
	for _, f := range progress.Failed {
		out.Failed = append(out.Failed, UpgradeRecord{
			Version: f.Version, State: enumWord(uplinkv1.UpgradeState_UPGRADE_STATE_FAILED, "UPGRADE_STATE_"),
			Failure: enumWord(f.Failure, "UPGRADE_FAILURE_"), Detail: f.Detail,
		})
	}
	out.Downloads, err = disk.downloads()
	return out, err
}

// downloads trả số byte đang giữ của từng phiên bản đã tải hoặc đang tải dở. Trả lỗi của đĩa.
func (d *upgradeDisk) downloads() (map[string]int64, error) {
	held := map[string]int64{}
	err := fs.WalkDir(d.root.FS(), downloadsDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		version, _, inside := strings.Cut(strings.TrimPrefix(path, downloadsDir+"/"), "/")
		if entry.IsDir() || !inside {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		held[version] += info.Size()
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) { // Chưa tải gì, hoặc lệnh session vừa dọn trong lúc đang đọc.
		return nil, fmt.Errorf("xem các gói đã tải: %w", err)
	}
	return held, nil
}

// runUpgradeStateCommand là lệnh con upgrade-state: in UpgradeState thành một dòng JSON. Trả lỗi khi đọc đĩa lỗi hay in không
// được.
func runUpgradeStateCommand(_ context.Context, env cliEnv) error {
	state, err := ReadUpgradeState(env.cfg.StateFile, env.first)
	if err != nil {
		return err
	}
	return printJSON(env.stdout, state)
}
