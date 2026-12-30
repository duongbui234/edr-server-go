package agentsim

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// Tệp này đóng vai bộ khởi động (06.21 mục 8.4 và 8.5): chọn ngăn, giữ sổ chạy thử, chốt ngăn. Nó nằm ngoài hai ngăn và
// không đổi khi nâng cấp. Phần quay về ngăn cũ thêm vào đây, không đổi khuôn tệp nào.

// DefaultVersion là phiên bản Agent của ngăn đầu tiên khi không ai chọn (EDR_AGENT_SIM_VERSION).
const DefaultVersion = "1.0.0"

// lateFailureAfter là lúc các gói late_crash và late_silent hỏng, tính từ HelloResult đầu tiên.
const lateFailureAfter = time.Minute

// ErrRestartToUpgrade: Agent đã cài xong bản mới và cần khởi động lại để chạy nó. RunPrograms tự xử lý; phía gọi khác không
// bao giờ thấy.
var ErrRestartToUpgrade = errors.New("khởi động lại để chạy bản mới")

// ErrProgramDied: chương trình trong ngăn đang dùng tự tắt, như gói lab crash hay late_crash.
var ErrProgramDied = errors.New("chương trình trong ngăn tự tắt")

// programBehavior là cách một chương trình của gói lab cư xử, để bản lỗi là một gói ký thật chứ không phải công tắc.
type programBehavior string

const (
	behaviorOK         programBehavior = "ok"          // Chạy bình thường.
	behaviorCrash      programBehavior = "crash"       // Tắt mỗi lần khởi động.
	behaviorHang       programBehavior = "hang"        // Không bao giờ đọc xong danh tính và hàng đợi.
	behaviorLateCrash  programBehavior = "late_crash"  // Tắt một phút sau HelloResult.
	behaviorSilent     programBehavior = "silent"      // Chạy mà không bao giờ nối server.
	behaviorLateSilent programBehavior = "late_silent" // Một phút sau HelloResult thì bỏ phiên và không nối lại.
	behaviorNoUpgrade  programBehavior = "no_upgrade"  // Chạy tốt nhưng không khai mục phiên bản Agent.
)

// programBehaviors là mọi cách cư xử, để từ chối gói lab gõ sai ngay lúc cài.
var programBehaviors = []programBehavior{behaviorOK, behaviorCrash, behaviorHang, behaviorLateCrash,
	behaviorSilent, behaviorLateSilent, behaviorNoUpgrade}

// programFile là nội dung behavior.json trong một ngăn. Gói không có tệp này thì chạy như ok.
type programFile struct {
	Behavior programBehavior `json:"behavior"`          // Rỗng là ok.
	Version  string          `json:"version,omitempty"` // Phiên bản chương trình tự khai; rỗng thì lấy trong package.manifest.
}

// Program là chương trình Agent trong ngăn đang dùng, do StartProgram trả. Phía gọi gọi Stop hoặc abandon khi nó dừng.
type Program struct {
	// Version: phiên bản chương trình tự khai, gửi trong Enroll và Hello.
	Version  packagecontract.Version
	behavior programBehavior
	active   activeSlot // Tệp active đúng như trên đĩa; có TrialID là đang chạy thử.
	disk     *upgradeDisk
}

// Slot trả tên ngăn đang chạy, "a" hoặc "b".
func (p *Program) Slot() string { return string(p.active.Slot) }

// OnTrial cho biết chương trình còn đang chạy thử, tức ngăn chưa được chốt.
func (p *Program) OnTrial() bool { return p.active.TrialID != "" }

// StartProgram đóng vai bộ khởi động lúc dịch vụ bật: đọc active, tạo ngăn đầu tiên nếu Máy chưa có ngăn nào, và mở sổ khi
// đang chạy thử.
//
// Tham số:
//   - stateFile: tệp trạng thái của Máy; hai ngăn nằm cạnh nó.
//   - first:     phiên bản của ngăn đầu tiên. Máy đã có ngăn thì không dùng tới.
//
// Trả chương trình phải chạy; lỗi khi không đọc hay ghi được đĩa, hoặc ngăn không có chương trình.
func StartProgram(stateFile string, first packagecontract.Version) (*Program, error) {
	disk, err := openUpgradeDisk(stateFile)
	if err != nil {
		return nil, err
	}
	program, err := startProgram(disk, first)
	if err != nil {
		disk.close()
		return nil, fmt.Errorf("bộ khởi động: %w", err)
	}
	return program, nil
}

// startProgram là thân của StartProgram, trên thư mục đã mở.
func startProgram(disk *upgradeDisk, first packagecontract.Version) (*Program, error) {
	var active activeSlot
	found, err := disk.read(activeFile, &active)
	if err != nil {
		return nil, err
	}
	if !found {
		// Ghi ngăn trước, active sau: mất điện ở giữa thì lần sau tạo lại từ đầu.
		active = activeSlot{Slot: slotA}
		if err := disk.createFirstSlot(first); err != nil {
			return nil, err
		}
		if err := disk.write(activeFile, active); err != nil {
			return nil, err
		}
	}
	program := &Program{active: active, disk: disk}
	if program.Version, program.behavior, err = disk.readProgram(active.Slot); err != nil {
		return nil, err
	}
	if program.OnTrial() {
		var log trialLog
		if _, err := disk.read(trialFile, &log); err != nil {
			return nil, err
		}
		if log.TrialID != active.TrialID {
			// Lần chạy thử mới: mọi số và kết luận trong sổ là của lần trước.
			log = trialLog{TrialID: active.TrialID}
		}
		log.UncleanStarts++ // Dừng sạch thì Stop trừ lại; tiến trình chết thì số này ở lại.
		if err := disk.write(trialFile, log); err != nil {
			return nil, err
		}
	}
	return program, nil
}

// createFirstSlot đặt chương trình phiên bản version vào ngăn a, như bộ cài làm trên Máy mới. Trả lỗi của đĩa.
func (d *upgradeDisk) createFirstSlot(version packagecontract.Version) error {
	data, err := json.Marshal(programFile{Behavior: behaviorOK, Version: version.String()})
	if err != nil {
		return fmt.Errorf("mã hoá %s: %w", behaviorFile, err)
	}
	if err := d.root.MkdirAll(slotA.dir(), 0o700); err != nil {
		return fmt.Errorf("tạo ngăn đầu tiên: %w", err)
	}
	if err := d.writeFile(filepath.Join(slotA.dir(), behaviorFile), data); err != nil {
		return fmt.Errorf("ghi ngăn đầu tiên: %w", err)
	}
	return d.syncDir(slotA.dir())
}

// readProgram đọc phiên bản và cách cư xử của chương trình trong ngăn slot. Trả lỗi khi ngăn không nói được mình là phiên bản
// nào, hoặc behavior.json sai.
func (d *upgradeDisk) readProgram(slot slotName) (packagecontract.Version, programBehavior, error) {
	fail := func(err error) (packagecontract.Version, programBehavior, error) {
		return packagecontract.Version{}, "", fmt.Errorf("chương trình trong ngăn %s: %w", slot, err)
	}
	var program programFile
	if _, err := d.read(filepath.Join(slot.dir(), behaviorFile), &program); err != nil {
		return fail(err)
	}
	if program.Behavior == "" {
		program.Behavior = behaviorOK
	}
	if !slices.Contains(programBehaviors, program.Behavior) {
		return fail(fmt.Errorf("%s có behavior %q, chọn một trong %v", behaviorFile, program.Behavior, programBehaviors))
	}
	if program.Version != "" {
		version, err := packagecontract.ParseVersion(program.Version)
		if err != nil {
			return fail(fmt.Errorf("%s: %w", behaviorFile, err))
		}
		return version, program.Behavior, nil
	}
	data, err := d.root.ReadFile(filepath.Join(slot.dir(), packagecontract.ManifestFileName))
	if err != nil {
		return fail(err)
	}
	header, err := packagecontract.ParseHeader(data)
	if err != nil {
		return fail(err)
	}
	// Chữ ký số đã kiểm trước lúc cài; bộ khởi động không giữ khoá nào.
	manifest, err := header.UnverifiedManifest()
	if err != nil {
		return fail(err)
	}
	return manifest.Version, program.Behavior, nil
}

// InstalledVersion đọc phiên bản Agent trên Máy mà không ghi gì, cho các lệnh mở phiên một lần (enroll, kt05, hello…): chúng
// phải khai đúng bản đang cài, không thì server tưởng đĩa của Máy vừa bị trả về bản cũ.
//
// Tham số:
//   - stateFile, first: như StartProgram.
//
// Trả first khi Máy chưa có ngăn nào; lỗi khi có ngăn mà đọc không được.
func InstalledVersion(stateFile string, first packagecontract.Version) (packagecontract.Version, error) {
	disk, err := viewUpgradeDisk(stateFile)
	if errors.Is(err, fs.ErrNotExist) {
		return first, nil
	}
	if err != nil {
		return packagecontract.Version{}, err
	}
	defer disk.close()
	var active activeSlot
	found, err := disk.read(activeFile, &active)
	if err != nil || !found {
		return first, err
	}
	version, _, err := disk.readProgram(active.Slot)
	return version, err
}

// Stop ghi dấu dừng sạch rồi đóng thư mục: dịch vụ được yêu cầu dừng, hoặc Windows tắt bình thường. Laptop tắt nhiều lần ở
// nhà vì vậy không bị tính là bản mới hỏng. Trả lỗi của đĩa.
func (p *Program) Stop() error {
	defer p.disk.close()
	if !p.OnTrial() {
		return nil
	}
	var log trialLog
	if _, err := p.disk.read(trialFile, &log); err != nil {
		return err
	}
	if log.TrialID != p.active.TrialID || log.UncleanStarts == 0 {
		return nil
	}
	log.UncleanStarts--
	if err := p.disk.write(trialFile, log); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil // Lệnh uninstall vừa xoá thư mục: Agent không còn, sổ cũng không cần nữa.
}

// abandon đóng thư mục mà không ghi dấu dừng sạch, như tiến trình bị giết.
func (p *Program) abandon() { p.disk.close() }

// commit chốt ngăn đang chạy: bỏ mã lần chạy thử và ngăn cũ khỏi active. Sau bước này không còn quay về được. Trả lỗi của
// đĩa; khi đó chương trình vẫn đang chạy thử.
func (p *Program) commit() error {
	active := activeSlot{Slot: p.active.Slot}
	if err := p.disk.write(activeFile, active); err != nil {
		return err
	}
	p.active = active
	return nil
}

// newTrialID sinh mã cho một lần chạy thử. Phải là số ngẫu nhiên, không phải số thứ tự: số thứ tự về 1 sau khi chốt nên sổ của
// lần trước có thể khớp nhầm với lần này (mục 8.4).
func newTrialID() string {
	id := make([]byte, 16)
	_, _ = rand.Read(id) // crypto/rand không bao giờ trả lỗi từ Go 1.24.
	return hex.EncodeToString(id)
}

// install chép gói đã kiểm vào ngăn trống, thay mọi thứ đang có ở đó (mục 8.3 bước 5). Ngăn đang chạy không bị đụng tới.
//
// Tham số:
//   - from: thư mục tải của gói, đã qua FetchPackage.
//   - pkg:  gói đã kiểm chữ ký số, cho biết phải có những tệp nào.
//
// Trả lỗi khi chép không được, bản chép sai mã băm, hoặc gói không có chương trình chạy được.
func (p *Program) install(from string, pkg packagecontract.Package) error {
	slot, disk := p.active.Slot.other(), p.disk
	if err := disk.root.RemoveAll(slot.dir()); err != nil {
		return fmt.Errorf("dọn ngăn trống: %w", err)
	}
	if err := disk.root.MkdirAll(slot.dir(), 0o700); err != nil {
		return fmt.Errorf("tạo ngăn trống: %w", err)
	}
	source, err := os.OpenRoot(from)
	if err != nil {
		return fmt.Errorf("mở gói đã tải: %w", err)
	}
	defer func() { _ = source.Close() }() // Chỉ đọc.
	for _, file := range pkg.Manifest.Files {
		if err := disk.copyIn(source, slot, file.Name); err != nil {
			return err
		}
		// Kiểm chính bản sẽ chạy: đĩa hỏng lúc chép thì lộ ra ở đây, không phải sau khi khởi động lại.
		installed, err := disk.root.Open(filepath.Join(slot.dir(), file.Name))
		if err != nil {
			return fmt.Errorf("mở tệp vừa cài: %w", err)
		}
		if err := errors.Join(file.CheckContent(installed), installed.Close()); err != nil {
			return fmt.Errorf("tệp vừa cài: %w", err)
		}
	}
	if err := disk.copyIn(source, slot, packagecontract.ManifestFileName); err != nil {
		return err
	}
	if err := disk.syncDir(slot.dir()); err != nil {
		return err
	}
	_, _, err = disk.readProgram(slot)
	return err
}

// copyIn chép tệp name từ gói đã tải vào ngăn slot và đưa xuống đĩa. Trả lỗi của đĩa.
func (d *upgradeDisk) copyIn(source *os.Root, slot slotName, name string) error {
	in, err := source.Open(name)
	if err != nil {
		return fmt.Errorf("mở tệp đã tải: %w", err)
	}
	defer func() { _ = in.Close() }() // Chỉ đọc.
	out, err := d.root.OpenFile(filepath.Join(slot.dir(), name), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("tạo tệp trong ngăn: %w", err)
	}
	_, err = io.Copy(out, in)
	if err := errors.Join(err, out.Sync(), out.Close()); err != nil {
		return fmt.Errorf("chép %s vào ngăn: %w", name, err)
	}
	return nil
}

// switchSlot trỏ active sang ngăn vừa cài, kèm mã lần chạy thử và ngăn cũ. Đây là lần ghi cuối trước khi khởi động lại: có nó
// thì lần bật sau chạy bản mới, thiếu nó thì vẫn chạy bản cũ. Trả lỗi của đĩa; khi đó active chưa đổi.
func (p *Program) switchSlot(trialID string) error {
	err := p.disk.write(activeFile, activeSlot{Slot: p.active.Slot.other(), Previous: p.active.Slot, TrialID: trialID})
	if err == nil {
		return nil
	}
	var active activeSlot
	if _, readErr := p.disk.read(activeFile, &active); readErr == nil && active.TrialID == trialID {
		return nil // Tệp đã đổi tên, chỉ lần đưa thư mục xuống đĩa lỗi: lần bật sau chạy bản mới, nên phải coi là đã chuyển.
	}
	return err
}

// contentRestartDelay: Windows chờ chừng này rồi bật lại dịch vụ vừa chết vì bộ nhận diện.
const contentRestartDelay = 5 * time.Second

// RunPrograms chạy Agent như một dịch vụ có bộ khởi động đứng trước: chọn ngăn, chạy chương trình, và khi chương trình báo
// ErrRestartToUpgrade thì làm lại từ đầu trong cùng tiến trình (mục 8.5). Chương trình chết vì bộ nhận diện (ErrContentCrashed)
// thì được bật lại sau contentRestartDelay, như Windows làm; Agent tự bỏ bản hỏng sau ba lần chết nên không lặp mãi.
//
// Tham số:
//   - ctx:              huỷ thì chương trình phải dừng và trả về.
//   - stateFile, first: như StartProgram.
//   - run:              chạy một chương trình tới khi nó dừng. Mỗi lần gọi phải nạp mọi trạng thái lại từ đĩa: đây là chỗ
//     một tiến trình mới bắt đầu.
//
// Trả lỗi của run hoặc của bộ khởi động.
func RunPrograms(ctx context.Context, stateFile string, first packagecontract.Version, run func(context.Context, *Program) error) error {
	for {
		program, err := StartProgram(stateFile, first)
		if err != nil {
			return err
		}
		err = run(ctx, program)
		if errors.Is(err, ErrContentCrashed) {
			program.abandon()
			select {
			case <-ctx.Done():
				return nil // Máy tắt trong lúc dịch vụ chưa kịp bật lại.
			case <-time.After(contentRestartDelay):
			}
			continue
		}
		if errors.Is(err, ErrProgramDied) {
			program.abandon()
			return err
		}
		if stopErr := program.Stop(); !errors.Is(err, ErrRestartToUpgrade) {
			return errors.Join(err, stopErr)
		}
	}
}

// Hold giữ phiên như hàm Hold, và đóng vai cách cư xử mà gói lab trong ngăn đang dùng khai.
//
// Tham số như Hold; cfg.Version được thay bằng phiên bản của chương trình.
//
// Trả như Hold, thêm ErrRestartToUpgrade khi vừa cài xong bản mới, và ErrProgramDied khi gói đóng vai tự tắt.
func (p *Program) Hold(ctx context.Context, cfg Config, id Identity, st *State, ready func(DeliverReport) error) error {
	cfg.Version, cfg.onTrial = p.Version.String(), p.OnTrial()
	switch p.behavior {
	case behaviorCrash:
		return ErrProgramDied
	case behaviorHang, behaviorSilent:
		<-ctx.Done()
		return nil
	case behaviorNoUpgrade:
		cfg.Upgrade = nil
	case behaviorLateCrash, behaviorLateSilent:
		return p.holdUntilLateFailure(ctx, cfg, id, st, ready)
	}
	return Hold(ctx, cfg, id, st, ready)
}

// holdUntilLateFailure chạy bình thường tới lateFailureAfter sau HelloResult đầu tiên, rồi tắt (late_crash) hoặc bỏ phiên và
// đứng yên tới khi được bảo dừng (late_silent). Tham số và kết quả như Program.Hold.
func (p *Program) holdUntilLateFailure(ctx context.Context, cfg Config, id Identity, st *State, ready func(DeliverReport) error) error {
	running, fail := context.WithCancelCause(ctx)
	defer fail(nil)
	greeted := make(chan struct{}, 1) // Sức chứa 1: chỉ HelloResult đầu tiên có nghĩa, và bên báo không được chờ.
	cfg.greeted = func() {
		select {
		case greeted <- struct{}{}:
		default: // Đã có lần trước.
		}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case <-running.Done():
			return
		case <-greeted:
		}
		select {
		case <-running.Done():
		case <-cfg.clock().After(lateFailureAfter):
			fail(ErrProgramDied)
		}
	}()
	err := Hold(running, cfg, id, st, ready)
	died := errors.Is(context.Cause(running), ErrProgramDied)
	fail(nil)
	<-done
	if !died {
		return err
	}
	if p.behavior == behaviorLateCrash {
		return ErrProgramDied
	}
	<-ctx.Done()
	return nil
}
