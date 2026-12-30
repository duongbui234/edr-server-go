package agentsim

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// Tệp này là phần "phải làm gì" của việc tự nâng cấp (06.21 mục 8.2 và 10): hàm thuần trên nội dung tệp tiến độ, không đụng
// đĩa, mạng hay đồng hồ. Bên gọi (upgrader) ghi kết quả xuống đĩa rồi mới làm theo.

const (
	// missedStartAfter: giờ bắt đầu đã qua lâu hơn thế mà chưa tải gì nghĩa là Máy vừa tắt hoặc ngủ. Agent chọn giờ khác thay
	// vì tải ngay, để cả văn phòng bật máy lúc 8 giờ không cùng tải một lúc. Cũng là khoảng dài nhất để chọn lại.
	missedStartAfter = 5 * time.Minute
	// maxFailedVersions: số phiên bản đã lỗi Agent nhớ. Đầy thì quên bản lỗi lâu nhất.
	maxFailedVersions = 16
	// maxInstallAttempts: cài dở chừng này lần (tiến trình chết, mất điện) thì thôi.
	maxInstallAttempts = 3
)

// upgradeProgress là nội dung tệp tiến độ. Coi như không đổi được: mọi hàm trả bản mới, để ghi đĩa lỗi thì bản cũ còn nguyên.
// Mọi giờ là mili giây Unix.
type upgradeProgress struct {
	// Content: AgentVersionV1 gần nhất, đúng byte server gửi, để chuỗi băm khai trong Hello khớp. nil khi chưa nhận lần nào;
	// khác với rỗng, là một nội dung không đặt đích.
	Content []byte `json:"content"`
	// SeenAt: decided_at lớn nhất từng thấy, kể cả của nội dung không đặt đích.
	SeenAt int64 `json:"seen_at"`
	// UsedConfirmAt: dấu xác nhận hạ gần nhất đã dùng, để không dùng lại.
	UsedConfirmAt int64 `json:"used_confirm_at"`
	// Schedule: phiên bản sẽ cài và giờ bắt đầu; nil khi không có gì phải cài.
	Schedule *upgradeSchedule `json:"schedule,omitempty"`
	// Failed: các phiên bản đã lỗi, cũ trước mới sau.
	Failed []failedVersion `json:"failed,omitempty"`
	// Task: việc gần nhất, điền vào Hello.upgrade; nil khi không có gì để kể.
	Task *upgradeTask `json:"task,omitempty"`
}

// upgradeSchedule là lịch của một lần nâng cấp.
type upgradeSchedule struct {
	Version string `json:"version"`  // Phiên bản sẽ cài.
	RetryAt int64  `json:"retry_at"` // Lần Thử lại mà lịch này thuộc về; 0 là lần đầu.
	StartAt int64  `json:"start_at"` // Giờ bắt đầu theo đồng hồ của Máy.
}

// failedVersion là một phiên bản Agent không tự thử lại nữa.
type failedVersion struct {
	Version string                  `json:"version"`
	RetryAt int64                   `json:"retry_at"` // Lần thử đã lỗi. Chỉ một lần Thử lại muộn hơn mới mở lại được.
	Failure uplinkv1.UpgradeFailure `json:"failure"`  // Lý do, để báo lại khi server hỏi tới.
	Detail  string                  `json:"detail"`   // Lời giải thích kèm theo.
}

// upgradeTask là việc gần nhất Agent làm với một phiên bản.
type upgradeTask struct {
	Version string                  `json:"version"`
	RetryAt int64                   `json:"retry_at"`
	State   uplinkv1.UpgradeState   `json:"state"`
	Failure uplinkv1.UpgradeFailure `json:"failure,omitempty"` // Chỉ có khi State là FAILED.
	Detail  string                  `json:"detail,omitempty"`
	// InstallAttempts: số lần đã bắt đầu cài mà chưa thấy bản mới chạy.
	InstallAttempts int `json:"install_attempts,omitempty"`
	// TrialAttempts: số lần chạy thử không kết luận được (mục 8.4).
	TrialAttempts int `json:"trial_attempts,omitempty"`
	// TrialID: mã lần chạy thử đang chờ kết luận; khớp với active và sổ chạy thử.
	TrialID string `json:"trial_id,omitempty"`
}

// status đổi việc thành tin gửi server.
func (t upgradeTask) status() *uplinkv1.UpgradeStatus {
	return &uplinkv1.UpgradeStatus{
		Version: t.Version, State: t.State, Failure: t.Failure, RetryAtUnixMs: t.RetryAt,
		Detail: cutRunes(t.Detail, commandDetailRunes),
	}
}

// about cho biết việc này là của đúng lần thử version, retryAt.
func (t *upgradeTask) about(version string, retryAt int64) bool {
	return t != nil && t.Version == version && t.RetryAt == retryAt
}

// parseAgentVersion giải mã và kiểm một AgentVersionV1. Trả lỗi khi sai khuôn; mục policy khi đó báo INVALID_CONTENT.
func parseAgentVersion(content []byte) (*uplinkv1.AgentVersionV1, error) {
	var target uplinkv1.AgentVersionV1
	if err := proto.Unmarshal(content, &target); err != nil {
		return nil, fmt.Errorf("giải mã phiên bản Agent: %w", err)
	}
	if target.GetVersion() == "" {
		return &target, nil
	}
	if _, err := packagecontract.ParseVersion(target.GetVersion()); err != nil {
		return nil, err
	}
	if len(target.GetManifestSha256()) != sha256.Size {
		return nil, errors.New("mã nội dung của gói không đủ 32 byte")
	}
	return &target, nil
}

// target trả nội dung đang có, đã kiểm lúc nhận; giá trị rỗng khi chưa nhận lần nào.
func (p upgradeProgress) target() *uplinkv1.AgentVersionV1 {
	target, err := parseAgentVersion(p.Content)
	if err != nil {
		return &uplinkv1.AgentVersionV1{} // loadProgress đã bỏ nội dung sai, nên không tới đây.
	}
	return target
}

// receive ghi nhận nội dung mới. Việc xét nó là của decide.
//
// Tham số:
//   - content: byte server gửi.
//   - target:  content đã giải mã.
func (p upgradeProgress) receive(content []byte, target *uplinkv1.AgentVersionV1) upgradeProgress {
	if p.Content == nil {
		// Nội dung đầu tiên đã mang dấu xác nhận hạ: dấu có trước khi bản này biết tự nâng cấp. Người cài tay bản đang chạy
		// không muốn nó bị hạ (mục 8.1).
		p.UsedConfirmAt = max(p.UsedConfirmAt, target.GetDowngradeConfirmedAtUnixMs())
	}
	p.Content = notNil(content)
	p.SeenAt = max(p.SeenAt, target.GetDecidedAtUnixMs())
	return p
}

// installing cho biết Agent đã được phép cài và chưa chạy bản mới: khi đó nó làm tới cùng, không xét policy.
func (p upgradeProgress) installing() bool {
	return p.Task != nil && p.Task.State == uplinkv1.UpgradeState_UPGRADE_STATE_RESTARTING
}

// failure tìm lần lỗi đã nhớ của version; nil khi phiên bản chưa lỗi.
func (p upgradeProgress) failure(version string) *failedVersion {
	if i := slices.IndexFunc(p.Failed, func(f failedVersion) bool { return f.Version == version }); i >= 0 {
		return &p.Failed[i]
	}
	return nil
}

// without trả danh sách đã lỗi, bỏ version.
func (p upgradeProgress) without(version string) []failedVersion {
	return slices.DeleteFunc(slices.Clone(p.Failed), func(f failedVersion) bool { return f.Version == version })
}

// moved đổi trạng thái của việc cho version, retryAt; các số đếm của đúng lần thử đó được giữ.
func (p upgradeProgress) moved(version string, retryAt int64, state uplinkv1.UpgradeState) upgradeProgress {
	task := upgradeTask{Version: version, RetryAt: retryAt, State: state}
	if p.Task.about(version, retryAt) {
		task.InstallAttempts, task.TrialAttempts = p.Task.InstallAttempts, p.Task.TrialAttempts
	}
	p.Task = &task
	return p
}

// failed bỏ một phiên bản: ghi vào danh sách đã lỗi và thôi lịch.
//
// Tham số:
//   - version, retryAt: lần thử vừa hỏng.
//   - failure, detail:  lý do và lời giải thích để báo server.
func (p upgradeProgress) failed(version string, retryAt int64, failure uplinkv1.UpgradeFailure, detail string) upgradeProgress {
	p.Failed = append(p.without(version), failedVersion{Version: version, RetryAt: retryAt, Failure: failure, Detail: detail})
	if extra := len(p.Failed) - maxFailedVersions; extra > 0 {
		p.Failed = p.Failed[extra:]
	}
	p.Schedule = nil
	p.Task = &upgradeTask{
		Version: version, RetryAt: retryAt, State: uplinkv1.UpgradeState_UPGRADE_STATE_FAILED, Failure: failure, Detail: detail,
	}
	return p
}

// concluded ghi kết luận của lần chạy thử vừa rồi lên việc đang RESTARTING (mục 8.4 luật 3). Bản cũ gọi khi vừa chạy lại, và mã
// lần chạy thử bị bỏ khỏi việc trong cùng lần ghi, nên một kết luận không bao giờ được tính hai lần.
//
// Tham số sign là kết luận trong sổ. Bản mới chắc chắn hỏng, hoặc lần thứ hai không kết luận được, thì phiên bản vào danh sách
// đã lỗi. Còn lại thì việc về WAITING, giữ lịch và gói đã tải, để xin cài lại.
func (p upgradeProgress) concluded(sign trialSign) upgradeProgress {
	task := *p.Task
	attempts := task.TrialAttempts + 1
	if brokenSigns[sign] || attempts >= maxTrialAttempts {
		return p.failed(task.Version, task.RetryAt, uplinkv1.UpgradeFailure_UPGRADE_FAILURE_START, sign.detail())
	}
	p = p.moved(task.Version, task.RetryAt, uplinkv1.UpgradeState_UPGRADE_STATE_WAITING)
	p.Task.TrialAttempts = attempts
	p.Task.InstallAttempts = 0 // Lần cài đó đã xong; đây chỉ đếm các lần cài dở.
	return p
}

// mayDowngrade cho biết dấu xác nhận trong target còn dùng được (mục 10): chưa dùng lần nào, và không có quyết định nào mới
// hơn nó.
func (p upgradeProgress) mayDowngrade(target *uplinkv1.AgentVersionV1) bool {
	confirmed := target.GetDowngradeConfirmedAtUnixMs()
	return confirmed > p.UsedConfirmAt && confirmed >= p.SeenAt
}

// decide xét nội dung đang có theo mục 8.2. Chạy khi có nội dung mới và mỗi lần Agent khởi động.
//
// Tham số:
//   - running: phiên bản đang chạy.
//   - trial:   bản đang chạy còn chạy thử; khi đó chưa xét gì.
//   - now:     giờ của Máy.
//   - random:  số ngẫu nhiên trong [0, 1), để chọn giờ bắt đầu.
//
// Trả tiến độ mới, và các tin phải báo server theo thứ tự.
func (p upgradeProgress) decide(running packagecontract.Version, trial bool, now time.Time, random func() float64) (upgradeProgress, []*uplinkv1.UpgradeStatus) {
	if trial || p.installing() {
		return p, nil
	}
	if p.Failed != nil {
		p.Failed = p.without(running.String()) // Đang chạy được và đã chốt thì không còn là bản lỗi.
	}
	target := p.target()
	version, retryAt := target.GetVersion(), target.GetRetryAtUnixMs()
	var said []*uplinkv1.UpgradeStatus
	if p.Schedule != nil && p.Schedule.Version != version {
		p = p.moved(p.Schedule.Version, p.Schedule.RetryAt, uplinkv1.UpgradeState_UPGRADE_STATE_WAITING)
		p.Schedule = nil
		said = append(said, p.Task.status())
	}
	if version == "" {
		return p, said
	}
	wanted, err := packagecontract.ParseVersion(version)
	if err != nil {
		return p, said // parseAgentVersion đã kiểm.
	}
	switch order := wanted.Compare(running); {
	case order == 0:
		// Dấu xác nhận coi như đã dùng, để sau này có người cài tay một bản cao hơn thì Agent không tự hạ.
		p.UsedConfirmAt = max(p.UsedConfirmAt, target.GetDowngradeConfirmedAtUnixMs())
		p.Schedule = nil
		if p.Task != nil && p.Task.Version == version {
			p.Task = nil
		}
		return p, said
	case order < 0 && !p.mayDowngrade(target):
		p = p.moved(version, retryAt, uplinkv1.UpgradeState_UPGRADE_STATE_HELD)
		p.Schedule = nil
		return p, append(said, p.Task.status())
	}
	if f := p.failure(version); f != nil && retryAt <= f.RetryAt {
		// Báo lại: server có thể đã mất dòng lỗi, mà không có dòng đó thì trang không cho bấm Thử lại.
		p = p.failed(version, f.RetryAt, f.Failure, f.Detail)
		return p, append(said, p.Task.status())
	}
	if p.Schedule != nil && p.Schedule.RetryAt == retryAt {
		return p, said // Đã có lịch cho đúng lần này: nối lại hay nhận lại policy không đổi giờ.
	}
	start := now // Người vừa bấm Thử lại đang chờ xem, nên lần thử lại không rải.
	if retryAt == 0 {
		start = now.Add(spread(jitterOf(target), random))
	}
	p.Schedule = &upgradeSchedule{Version: version, RetryAt: retryAt, StartAt: start.UnixMilli()}
	if p.Task != nil && p.Task.Version == version {
		state := p.Task.State
		if state != uplinkv1.UpgradeState_UPGRADE_STATE_DOWNLOADING {
			state = uplinkv1.UpgradeState_UPGRADE_STATE_WAITING // Không để Hello còn kể HELD hay FAILED của lần trước.
		}
		p = p.moved(version, retryAt, state)
	}
	return p, said
}

// jitterOf đọc khoảng rải giờ bắt đầu của một nội dung.
func jitterOf(target *uplinkv1.AgentVersionV1) time.Duration {
	return time.Duration(target.GetJitterSeconds()) * time.Second
}

// spread chọn một khoảng ngẫu nhiên trong [0, within).
func spread(within time.Duration, random func() float64) time.Duration {
	return time.Duration(random() * float64(within))
}

// review xem lại giờ bắt đầu của lịch khi chưa tải gì (mục 8.2, hai đoạn cuối).
//
// Tham số:
//   - now:    giờ của Máy.
//   - asked:  lần hỏi kế tiếp đã hẹn; giá trị không khi chưa hỏi. Server từ chối rồi Agent chờ 5 phút không phải là lỡ giờ.
//   - jitter: khoảng rải trong nội dung.
//   - random: số ngẫu nhiên trong [0, 1).
//
// Trả lịch phải dùng, và true khi vừa chọn lại.
func (s upgradeSchedule) review(now, asked time.Time, jitter time.Duration, random func() float64) (upgradeSchedule, bool) {
	start := time.UnixMilli(s.StartAt)
	switch {
	case start.Sub(now) > jitter:
		// Đồng hồ của Máy từng chạy trước rồi được chỉnh về: giữ giờ cũ thì Máy "Đang chờ" hàng tháng.
		start = now.Add(spread(jitter, random))
	case now.Sub(maxTime(start, asked)) > missedStartAfter:
		// Máy vừa tắt hoặc ngủ qua giờ đó. jitter ngắn hơn 5 phút (lab) thì theo jitter.
		start = now.Add(spread(min(missedStartAfter, jitter), random))
	default:
		return s, false
	}
	s.StartAt = start.UnixMilli()
	return s, true
}
