package agentsim

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// PolicyMode chọn vai của máy giả lập khi nhận policy (EDR_AGENT_SIM_POLICY).
type PolicyMode string

const (
	PolicyOn              PolicyMode = "on"                // Áp, báo cáo và quét theo lịch bình thường.
	PolicyOff             PolicyMode = "off"               // Agent bản cũ: không khai mục nào.
	PolicyFailStorage     PolicyMode = "fail-storage"      // Mọi lần áp báo STORAGE, giữ bản cũ.
	PolicyFailEngine      PolicyMode = "fail-engine"       // Mọi lần áp báo ENGINE, giữ bản cũ.
	PolicyCrashBeforeSave PolicyMode = "crash-before-save" // Chết khi đã ghi mà chưa commit: còn bản cũ.
	PolicyCrashAfterSave  PolicyMode = "crash-after-save"  // Chết khi đã commit mà chưa báo: đã là bản mới.
	PolicyLoseReport      PolicyMode = "lose-report"       // Bỏ báo cáo đầu tiên sau mỗi lần khởi động.
	PolicyNoReport        PolicyMode = "no-report"         // Áp nhưng không bao giờ báo, để Máy bị tính là chậm.
)

// policyModes là mọi vai, theo thứ tự in trong thông báo lỗi.
var policyModes = []PolicyMode{PolicyOn, PolicyOff, PolicyFailStorage, PolicyFailEngine,
	PolicyCrashBeforeSave, PolicyCrashAfterSave, PolicyLoseReport, PolicyNoReport}

// UnmarshalText đọc giá trị biến môi trường. Trả lỗi khi không phải một trong các vai, để gõ sai không
// âm thầm thành một Agent bình thường.
func (m *PolicyMode) UnmarshalText(text []byte) error {
	mode := PolicyMode(text)
	if !slices.Contains(policyModes, mode) {
		return fmt.Errorf("vai nhận policy %q không có, chọn một trong %v", text, policyModes)
	}
	*m = mode
	return nil
}

// MachineZone là múi giờ của máy giả lập (EDR_AGENT_SIM_TIMEZONE). Giá trị rỗng là múi giờ hệ thống.
type MachineZone struct{ zone *time.Location }

// UnmarshalText đọc tên IANA ("Asia/Ho_Chi_Minh") hoặc độ lệch so với UTC theo cách viết của
// time.ParseDuration ("7h", "-3h30m", "59390s"). Độ lệch không bị giới hạn trong một ngày: lab dùng nó để
// đưa Máy tới sát giờ hẹn. Trả lỗi khi không đọc được theo cả hai cách.
func (z *MachineZone) UnmarshalText(text []byte) error {
	if offset, err := time.ParseDuration(string(text)); err == nil {
		z.zone = time.FixedZone(string(text), int(offset/time.Second))
		return nil
	}
	zone, err := time.LoadLocation(string(text))
	if err != nil {
		return fmt.Errorf("múi giờ %q không phải tên IANA hay độ lệch như 7h: %w", text, err)
	}
	z.zone = zone
	return nil
}

// location trả múi giờ đã đọc, hoặc múi giờ hệ thống khi biến không được đặt.
func (z MachineZone) location() *time.Location {
	if z.zone == nil {
		return time.Local
	}
	return z.zone
}

// SimulatedPolicy dựng cách nhận policy cho vai mode.
//
// Tham số:
//   - mode: vai của máy.
//   - zone: múi giờ của Máy, cố định suốt lần chạy.
//   - out:  nơi in mỗi sự kiện một dòng cho script đọc (policyLine, scheduleLine); nil thì không in. Được
//     ghi từ nhiều goroutine nên phải an toàn khi ghi song song.
//   - exit: dừng tiến trình ngay, cho hai vai chết giữa lúc áp; không được trả về.
//
// Trả nil với PolicyOff: Config.Policy nil nghĩa là không hỗ trợ.
func SimulatedPolicy(mode PolicyMode, zone *time.Location, out io.Writer, exit func()) *PolicySupport {
	if mode == PolicyOff {
		return nil
	}
	support := &PolicySupport{Zone: func() *time.Location { return zone }}
	fail := func(reason uplinkv1.PolicyFailure) func(uplinkv1.PolicySection) uplinkv1.PolicyFailure {
		return func(uplinkv1.PolicySection) uplinkv1.PolicyFailure { return reason }
	}
	exitAt := func(at PolicyStep) func(PolicyStep) {
		return func(step PolicyStep) {
			if step == at {
				exit()
			}
		}
	}
	switch mode {
	case PolicyFailStorage:
		support.Fail = fail(uplinkv1.PolicyFailure_POLICY_FAILURE_STORAGE)
	case PolicyFailEngine:
		support.Fail = fail(uplinkv1.PolicyFailure_POLICY_FAILURE_ENGINE)
	case PolicyCrashBeforeSave:
		support.Step = exitAt(PolicyWritten)
	case PolicyCrashAfterSave:
		support.Step = exitAt(PolicyCommitted)
	case PolicyLoseReport:
		lost := false // Chỉ goroutine áp policy đọc, ghi; mỗi lúc chỉ có một phiên.
		support.DropReport = func() bool { first := !lost; lost = true; return first }
	case PolicyNoReport:
		support.DropReport = func() bool { return true }
	}
	if out != nil {
		// In lỗi thì thôi: mất một dòng cho script không được làm Agent ngừng áp policy.
		support.OnPolicy = func(e PolicyEvent) { _, _ = io.WriteString(out, policyLine(e)) }
		support.OnSchedule = func(e ScheduleEvent) { _, _ = io.WriteString(out, scheduleLine(e)) }
	}
	return support
}

// policyLine là dòng cho một mục vừa xử lý. digest là chuỗi băm server gửi, dạng hex; failure là none khi
// không lỗi; at là giờ Máy lúc báo cáo đi hoặc bị bỏ. Ba danh sách về tệp bắt đầu bằng "policy-list": script của lab đếm
// các dòng "policy" để biết lịch quét được áp mấy lần.
func policyLine(e PolicyEvent) string {
	kind := "policy-list"
	if e.Section == uplinkv1.PolicySection_POLICY_SECTION_SCAN_SCHEDULE {
		kind = "policy"
	}
	return fmt.Sprintf("%s section=%s digest=%x result=%s failure=%s update_seq=%d reported=%t at=%s\n",
		kind, enumWord(e.Section, "POLICY_SECTION_"), e.Digest, e.Result, enumWord(e.Failure, "POLICY_FAILURE_"),
		e.UpdateSeq, e.Reported, e.At.UTC().Format("2006-01-02T15:04:05.000Z07:00"))
}

// scheduleLine là dòng cho một bước quét theo lịch. day là ngày theo múi giờ của Máy; scan_id rỗng khi
// chưa có kết quả.
func scheduleLine(e ScheduleEvent) string {
	return fmt.Sprintf("schedule day=%s state=%s attempt=%d mode=%s scan_id=%s\n",
		e.Day, e.State, e.Attempt, enumWord(e.Mode, "SCAN_MODE_"), e.ScanID)
}

// policyStateLine dựng dòng của lệnh policy-state. days là các ngày trong tuần, 1 là thứ Hai; day, starts,
// done là kỳ quét gần nhất đã xử lý. Lịch trống thì mode là off, days và time rỗng. Trả lỗi khi đọc tệp lỗi
// hoặc nội dung đang lưu không đọc được.
func (s *State) policyStateLine(ctx context.Context) (string, error) {
	var (
		content, digest []byte
		period          scanPeriod
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT s.content, s.digest, p.day, p.starts, p.done
		FROM policy_section s JOIN scan_period p ON p.id = 1 WHERE s.section = ?`,
		int32(uplinkv1.PolicySection_POLICY_SECTION_SCAN_SCHEDULE)).
		Scan(&content, &digest, &period.day, &period.starts, &period.done)
	if errors.Is(err, sql.ErrNoRows) {
		return "policy-state none", nil
	}
	if err != nil {
		return "", fmt.Errorf("đọc policy trên đĩa: %w", err)
	}
	schedule, err := parseSchedule(content)
	if err != nil {
		return "", fmt.Errorf("lịch quét đang lưu: %w", err)
	}
	mode, days, at := "off", []string{}, ""
	if schedule != nil {
		mode, at = enumWord(schedule.mode, "SCAN_MODE_"), fmt.Sprintf("%02d:%02d", schedule.minute/60, schedule.minute%60)
		for day := 1; day <= 7; day++ {
			if schedule.days[day%7] {
				days = append(days, strconv.Itoa(day))
			}
		}
	}
	return fmt.Sprintf("policy-state section=scan_schedule digest=%x mode=%s days=%s time=%s day=%s starts=%d done=%t",
		digest, mode, strings.Join(days, ","), at, period.day, period.starts, period.done), nil
}

// enumWord đổi một giá trị enum của hợp đồng thành chữ thường không tiền tố, giống tên server lưu;
// UNSPECIFIED thành none.
func enumWord(value fmt.Stringer, prefix string) string {
	word := strings.ToLower(strings.TrimPrefix(value.String(), prefix))
	if word == "unspecified" {
		return "none"
	}
	return word
}
