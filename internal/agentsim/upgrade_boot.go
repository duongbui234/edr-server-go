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
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// Tệp này đóng vai bộ khởi động (06.21 mục 8.4 và 8.5): chọn ngăn, giữ sổ chạy thử, chốt ngăn mới hoặc quay về ngăn cũ. Nó nằm
// ngoài hai ngăn và không đổi khi nâng cấp. Phần canh bản mới trong lúc nó chạy ở upgrade_trial.go.

// DefaultVersion là phiên bản Agent của ngăn đầu tiên khi không ai chọn (EDR_AGENT_SIM_VERSION).
const DefaultVersion = "1.0.0"

// lateFailureAfter là lúc các gói late_crash và late_silent hỏng, tính từ HelloResult đầu tiên.
const lateFailureAfter = time.Minute

// ErrRestartToUpgrade: Agent đã cài xong bản mới và cần khởi động lại để chạy nó. RunPrograms tự xử lý; phía gọi khác không
// bao giờ thấy.
var ErrRestartToUpgrade = errors.New("khởi động lại để chạy bản mới")

// ErrRolledBack: bản mới không được chốt, và active đã trỏ về ngăn cũ. RunPrograms tự xử lý như ErrRestartToUpgrade.
var ErrRolledBack = errors.New("quay về bản cũ")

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
	disk     *upgradeDisk

	mu     sync.Mutex // Giữ phần dưới: bên canh lần chạy thử đổi nó trong lúc bên nâng cấp đọc.
	active activeSlot // Tệp active đúng như trên đĩa; có TrialID là đang chạy thử.
	trial  trialLog   // Sổ chạy thử đúng như trên đĩa; chỉ có nghĩa khi đang chạy thử.
	inside int        // Số phút trong phiên tới lúc này; chỉ vào sổ khi dừng sạch.
}

// Slot trả tên ngăn đang chạy, "a" hoặc "b".
func (p *Program) Slot() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return string(p.active.Slot)
}

// OnTrial cho biết chương trình còn đang chạy thử, tức ngăn chưa được chốt.
func (p *Program) OnTrial() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.active.TrialID != ""
}

// StartProgram đóng vai bộ khởi động lúc dịch vụ bật: đọc active, tạo ngăn đầu tiên nếu Máy chưa có ngăn nào, và mở sổ khi
// đang chạy thử. Sổ nói bản mới đã hỏng thì trỏ active về ngăn cũ và trả chương trình của ngăn đó.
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
	if active.TrialID != "" {
		sign, err := program.openTrial()
		if err != nil {
			return nil, err
		}
		if sign == signNone {
			return program, nil
		}
		if err := program.rollBack(sign); err != nil {
			return nil, err
		}
	}
	program.Version, program.behavior, err = disk.readProgram(program.active.Slot)
	if err != nil {
		return nil, err
	}
	return program, nil
}

// openTrial mở sổ chạy thử rồi đọc chương trình của ngăn mới (mục 8.4 luật 1 và 2).
//
// Trả dấu hiệu buộc phải quay về mà không cần chạy chương trình: sổ đã có kết luận mà active chưa kịp trỏ về, đã đủ ba lần
// khởi động không có dấu dừng sạch, ngăn mới không đọc được, hoặc chương trình khai phiên bản khác với gói. signNone thì
// chương trình đã sẵn sàng để chạy. Lỗi khi không đọc hay ghi được sổ.
func (p *Program) openTrial() (trialSign, error) {
	if _, err := p.disk.read(trialFile, &p.trial); err != nil {
		return signNone, err
	}
	if p.trial.TrialID != p.active.TrialID {
		// Lần chạy thử mới: mọi số và kết luận trong sổ là của lần trước.
		p.trial = trialLog{TrialID: p.active.TrialID}
	}
	p.inside = p.trial.MinutesInSession
	switch {
	case p.trial.Verdict != signNone:
		return p.trial.Verdict, nil
	case p.trial.UncleanStarts >= maxUncleanStarts:
		return signUnclean, nil
	}
	log := p.trial
	log.UncleanStarts++ // Dừng sạch thì Stop trừ lại; tiến trình chết thì số này ở lại.
	if err := p.disk.write(trialFile, log); err != nil {
		return signNone, err
	}
	p.trial = log
	var err error
	if p.Version, p.behavior, err = p.disk.readProgram(p.active.Slot); err != nil {
		return signUnreadable, nil //nolint:nilerr // Ngăn mới hỏng thì về ngăn cũ; trả lỗi thì Máy không còn Agent nào chạy.
	}
	packaged, err := p.disk.packagedVersion(p.active.Slot)
	if err != nil {
		return signUnreadable, nil //nolint:nilerr // Như trên.
	}
	if packaged != p.Version {
		return signVersion, nil
	}
	return signNone, nil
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
	version, err := d.packagedVersion(slot)
	if err != nil {
		return fail(err)
	}
	return version, program.Behavior, nil
}

// packagedVersion đọc phiên bản của gói đã cài vào ngăn slot. Trả lỗi khi ngăn không có gói, như ngăn đầu tiên.
func (d *upgradeDisk) packagedVersion(slot slotName) (packagecontract.Version, error) {
	data, err := d.root.ReadFile(filepath.Join(slot.dir(), packagecontract.ManifestFileName))
	if err != nil {
		return packagecontract.Version{}, err
	}
	header, err := packagecontract.ParseHeader(data)
	if err != nil {
		return packagecontract.Version{}, err
	}
	// Chữ ký số đã kiểm trước lúc cài; bộ khởi động không giữ khoá nào.
	manifest, err := header.UnverifiedManifest()
	if err != nil {
		return packagecontract.Version{}, err
	}
	return manifest.Version, nil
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
// nhà vì vậy không bị tính là bản mới hỏng, và thời gian đã ở trong phiên được cộng tiếp ở lần bật sau. Trả lỗi của đĩa.
func (p *Program) Stop() error {
	defer p.disk.close()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.active.TrialID == "" {
		return nil
	}
	log := p.trial
	log.UncleanStarts--
	log.MinutesInSession = p.inside
	if err := p.disk.write(trialFile, log); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil // Lệnh uninstall vừa xoá thư mục: Agent không còn, sổ cũng không cần nữa.
}

// abandon đóng thư mục mà không ghi dấu dừng sạch, như tiến trình bị giết.
func (p *Program) abandon() { p.disk.close() }

// recordMinutes nhận hai số giờ của bên canh. Số phút ngoài phiên vào sổ ngay khi đổi; số phút trong phiên đợi tới lúc dừng
// sạch, vì lần chạy bị sập không được cộng. Trả lỗi của đĩa; phút sau ghi lại.
func (p *Program) recordMinutes(inside, outside time.Duration) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.inside = int(inside / time.Minute)
	log := p.trial
	log.MinutesOutOfSession = int(outside / time.Minute)
	if log == p.trial {
		return nil
	}
	if err := p.disk.write(trialFile, log); err != nil {
		return err
	}
	p.trial = log
	return nil
}

// commit chốt ngăn đang chạy: bỏ mã lần chạy thử và ngăn cũ khỏi active. Sau bước này không còn quay về được. Trả lỗi của
// đĩa; khi đó chương trình vẫn đang chạy thử.
func (p *Program) commit() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.point(activeSlot{Slot: p.active.Slot})
}

// rollBack ghi kết luận vào sổ rồi trỏ active về ngăn cũ (mục 8.4 luật 2). Thứ tự này là điều kiện để mất điện ở giữa không
// làm mất kết luận: làm ngược lại thì bản cũ không biết gì và cài lại bản hỏng.
//
// Tham số:
//   - sign: dấu hiệu làm bản mới không được chốt. Sổ đã có kết luận thì giữ kết luận đó.
//
// Trả lỗi của đĩa; lần khởi động sau làm nốt.
func (p *Program) rollBack(sign trialSign) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.trial.Verdict == signNone {
		log := p.trial
		log.Verdict = sign
		if err := p.disk.write(trialFile, log); err != nil {
			return err
		}
		p.trial = log
	}
	return p.point(activeSlot{Slot: p.active.Previous})
}

// point ghi active rồi mới nhớ nó. Gọi khi đang giữ mu. Trả lỗi của đĩa.
func (p *Program) point(active activeSlot) error {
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
	slot, disk := slotName(p.Slot()).other(), p.disk
	if err := disk.powered(); err != nil {
		return fmt.Errorf("dọn ngăn trống: %w", err)
	}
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
	if err := d.powered(); err != nil {
		return fmt.Errorf("tạo tệp trong ngăn: %w", err)
	}
	out, err := d.root.OpenFile(filepath.Join(slot.dir(), name), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("tạo tệp trong ngăn: %w", err)
	}
	_, err = io.Copy(out, in)
	if err := errors.Join(err, d.sync(out), out.Close()); err != nil {
		return fmt.Errorf("chép %s vào ngăn: %w", name, err)
	}
	return nil
}

// switchSlot trỏ active sang ngăn vừa cài, kèm mã lần chạy thử và ngăn cũ. Đây là lần ghi cuối trước khi khởi động lại: có nó
// thì lần bật sau chạy bản mới, thiếu nó thì vẫn chạy bản cũ. Trả lỗi của đĩa; khi đó active chưa đổi.
func (p *Program) switchSlot(trialID string) error {
	running := slotName(p.Slot())
	err := p.disk.write(activeFile, activeSlot{Slot: running.other(), Previous: running, TrialID: trialID})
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

// RunPrograms chạy Agent như một dịch vụ có bộ khởi động đứng trước: chọn ngăn, chạy chương trình, và khi vừa cài xong bản mới
// hay vừa quay về bản cũ thì làm lại từ đầu trong cùng tiến trình (mục 8.5). Chương trình chết vì bộ nhận diện
// (ErrContentCrashed) thì được bật lại sau contentRestartDelay, như Windows làm; Agent tự bỏ bản hỏng sau ba lần chết nên không
// lặp mãi. Lần chạy đó không có dấu dừng sạch: đang chạy thử thì nó tính cho bản Agent mới (06.20 mục 24.4).
//
// Tham số:
//   - ctx:              huỷ thì chương trình phải dừng và trả về.
//   - stateFile, first: như StartProgram.
//   - run:              chạy một chương trình tới khi nó dừng, bằng Program.Hold. Mỗi lần gọi phải nạp mọi trạng thái lại từ
//     đĩa: đây là chỗ một tiến trình mới bắt đầu.
//
// Trả lỗi của run hoặc của bộ khởi động. Chương trình tự dừng vì lỗi thì không có dấu dừng sạch; bật lại là việc của phía gọi,
// như Windows bật lại dịch vụ, và đủ ba lần thì lần bật sau chạy bản cũ.
func RunPrograms(ctx context.Context, stateFile string, first packagecontract.Version, run func(context.Context, *Program) error) error {
	for {
		program, err := StartProgram(stateFile, first)
		if err != nil {
			return err
		}
		err = run(ctx, program)
		switch {
		case errors.Is(err, ErrContentCrashed):
			program.abandon()
			select {
			case <-ctx.Done():
				return nil // Máy tắt trong lúc dịch vụ chưa kịp bật lại.
			case <-time.After(contentRestartDelay):
			}
		case errors.Is(err, ErrRolledBack), errors.Is(err, ErrRestartToUpgrade):
			program.abandon() // Không còn gì phải ghi: lần chạy thử đã có kết luận, hoặc chưa bắt đầu.
		case ctx.Err() != nil || orderedToStop(err):
			return errors.Join(err, program.Stop())
		default:
			program.abandon()
			return err
		}
	}
}

// orderedToStop cho biết chương trình dừng vì được bảo dừng, chứ không phải tự hỏng: lệnh gỡ hay đăng ký lại ở tiến trình khác,
// server đóng phiên và không cho nối lại, kết nối hỏng theo cách Agent không tự nối lại, hoặc một luồng đã dừng từ trước khi
// nâng. Server đóng phiên vì sai giao thức thì là lỗi của chương trình.
func orderedToStop(err error) bool {
	if code := status.Code(err); code != codes.OK && code != codes.Unknown {
		return true // Lỗi gRPC: do server hay mạng, và bên canh lần chạy thử tính nó theo thời gian không ở trong phiên.
	}
	if _, stopped := errors.AsType[*StreamStoppedError](err); stopped {
		return true // Luồng dừng trong lúc chạy thử thì không được ghi vào tệp, nên lỗi này có từ trước.
	}
	if closed, ok := errors.AsType[*SessionClosedError](err); ok {
		return closed.Reason != uplinkv1.CloseReason_CLOSE_REASON_PROTOCOL_ERROR
	}
	return err == nil || errors.Is(err, ErrUninstalling) || errors.Is(err, errReenrolledElsewhere) ||
		errors.Is(err, ErrUnenrolled) || errors.Is(err, ErrCertRevoked)
}

// OpenState mở tệp trạng thái cho chương trình này. Đang chạy thử thì không đổi khuôn của tệp (mục 8.1): quay về rồi, bản cũ
// còn phải đọc được danh tính và hàng đợi. Tham số và lỗi như hàm OpenState, thêm errStateLayout khi đang chạy thử mà khuôn
// trên đĩa không phải khuôn bản này ghi được; khi đó gọi HoldUnreadable.
func (p *Program) OpenState(ctx context.Context, path string) (*State, error) {
	return openState(ctx, path, !p.OnTrial())
}

// HoldUnreadable thay Hold khi không mở được tệp trạng thái. Đang chạy thử thì chương trình đứng yên mà không báo đã đọc xong,
// nên bộ khởi động quay về sau readyWithin, như với bản mới bị treo.
//
// Tham số:
//   - ctx:   huỷ thì trả về.
//   - cfg:   như Hold; chỉ dùng đồng hồ và log.
//   - cause: lỗi lúc mở tệp.
//
// Trả ErrRolledBack; nil khi ctx bị huỷ trước đó; cause khi chương trình không chạy thử, vì khi đó không có bản nào để về.
func (p *Program) HoldUnreadable(ctx context.Context, cfg Config, cause error) error {
	if !p.OnTrial() {
		return cause
	}
	cfg.logger().WarnContext(ctx, "bản mới không đọc được tệp trạng thái", "version", p.Version.String(), "err", cause)
	return p.supervise(ctx, cfg, func(ctx context.Context, _ Config) error {
		<-ctx.Done()
		return nil
	})
}

// Hold giữ phiên như hàm Hold, và đóng vai cách cư xử mà gói lab trong ngăn đang dùng khai. Đang chạy thử thì bộ khởi động canh
// nó: đủ điều kiện thì chốt ngăn mới, có dấu hiệu hỏng thì dừng nó và quay về ngăn cũ.
//
// Tham số như Hold; cfg.Version được thay bằng phiên bản của chương trình.
//
// Trả như Hold, thêm ErrRestartToUpgrade khi vừa cài xong bản mới, ErrRolledBack khi vừa quay về bản cũ, ErrProgramDied khi gói
// đóng vai tự tắt, và lỗi của đĩa khi không ghi được lần quay về.
func (p *Program) Hold(ctx context.Context, cfg Config, id Identity, st *State, ready func(DeliverReport) error) error {
	cfg.Version = p.Version.String()
	return p.supervise(ctx, cfg, func(ctx context.Context, cfg Config) error { return p.play(ctx, cfg, id, st, ready) })
}

// supervise chạy play dưới sự canh chừng của bộ khởi động khi ngăn chưa được chốt; ngăn đã chốt thì chạy thẳng.
//
// Tham số:
//   - ctx:  huỷ thì play phải dừng.
//   - cfg:  cấu hình trao cho play, thêm đường báo tin cho bộ khởi động.
//   - play: chương trình. ctx của nó còn bị huỷ khi bản mới không được chốt.
//
// Trả ErrRolledBack khi đã trỏ active về ngăn cũ; lỗi khi không ghi được điều đó; còn lại trả nguyên kết quả của play.
func (p *Program) supervise(ctx context.Context, cfg Config, play func(context.Context, Config) error) error {
	if !p.OnTrial() {
		return play(ctx, cfg)
	}
	running, stop := context.WithCancel(ctx)
	defer stop()
	cfg.trial = newTrialWatch(p, cfg)
	var (
		sign     trialSign
		watching sync.WaitGroup
	)
	watching.Go(func() {
		if sign = cfg.trial.run(running); sign != signNone {
			stop()
		}
	})
	err := play(running, cfg)
	stop()
	watching.Wait()
	if sign == signNone {
		return err
	}
	// Bản mới đã dừng hẳn: từ đây chỉ còn bộ khởi động ghi đĩa.
	if err := p.rollBack(sign); err != nil {
		return fmt.Errorf("quay về bản cũ: %w", err)
	}
	return ErrRolledBack
}

// play chạy chương trình theo cách cư xử của nó. Tham số và kết quả như Hold.
func (p *Program) play(ctx context.Context, cfg Config, id Identity, st *State, ready func(DeliverReport) error) error {
	switch p.behavior {
	case behaviorCrash:
		return ErrProgramDied
	case behaviorHang:
		<-ctx.Done()
		return nil
	}
	if cfg.trial != nil {
		if err := st.readable(ctx); err != nil {
			cfg.logger().WarnContext(ctx, "bản mới không đọc được danh tính hoặc hàng đợi", "version", cfg.Version, "err", err)
			<-ctx.Done() // Không báo đã đọc xong, nên bộ khởi động quay về.
			return nil
		}
		cfg.trial.ready()
	}
	switch p.behavior {
	case behaviorSilent:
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
