package agentmanagement

import (
	"database/sql"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// Tệp này giữ phần không đụng database của việc áp kết quả lệnh (LLD 9.3 mục
// 5.2): làm sạch dữ liệu Agent gửi, rồi tính lệnh sau khi áp một ảnh chụp.

// commandSnapshot là ảnh chụp đầy đủ của một lệnh trên Máy, đã làm sạch.
type commandSnapshot struct {
	commandID  uuid.UUID      // Lệnh Agent nói tới; chưa kiểm lệnh có thuộc Agent đó không.
	state      string         // received, running, succeeded, failed hoặc interrupted.
	receivedAt time.Time      // Giờ giữ chỗ bản ghi, do PostgreSQL ghi.
	startedAt  time.Time      // Giờ bắt đầu theo đồng hồ Máy; zero là chưa bắt đầu.
	finishedAt time.Time      // Giờ xong hoặc dừng theo đồng hồ Máy; zero là chưa xong.
	reason     sql.NullString // Mã lý do ở failed và interrupted; ở received chỉ có waiting_scan hoặc NULL.
	detail     sql.NullString // Lời giải thích đã làm sạch; chỉ có ở trạng thái cuối.
	// Ba trường dưới chỉ có ở succeeded của lệnh quét.
	scanID                  sql.NullString // Mã lần quét do Agent cấp.
	numFiles, numDetections sql.NullInt64  // Số tệp đã quét, số phát hiện.
}

// commandRecord là phần của một dòng agent_command mà kết quả Agent đổi được,
// cộng created_at để kẹp giờ. Tên trường trùng tên cột.
type commandRecord struct {
	state          string
	createdAt      time.Time      // Cận dưới của mọi mốc giờ.
	lastActivityAt time.Time      // Mốc tính im lặng 24 giờ.
	receivedAt     sql.NullTime   // Giờ giữ chỗ của bản ghi đầu tiên.
	startedAt      sql.NullTime   // Giờ Máy, đã kẹp.
	finishedAt     sql.NullTime   // Giờ Máy, đã kẹp.
	endedAt        sql.NullTime   // Có giá trị khi và chỉ khi state đã kết thúc (CHECK của bảng).
	scanID         sql.NullString // NULL khi Agent không báo.
	numFiles       sql.NullInt64  // NULL khác với 0 tệp.
	numDetections  sql.NullInt64  // NULL khác với 0 phát hiện.
	reason         sql.NullString // Của Agent, hoặc của server khi lệnh là unknown.
	detail         sql.NullString // Của Agent.
}

// readCommandSnapshot đọc và làm sạch nội dung Agent gửi. Agent có thể đã bị
// chiếm quyền, nên trường hỏng bị bỏ hay cắt, còn trạng thái vẫn được dùng.
//
// Tham số:
//   - result: bản tin đã qua agentcommandcontract.Validate.
//
// Trả ok = false khi thiếu mã lệnh dạng UUID hoặc trạng thái không nằm trong
// CommandState: không biết áp vào đâu, bên gọi đếm là invalid rồi bỏ qua.
func readCommandSnapshot(result *am.AgentCommandResult) (snapshot commandSnapshot, ok bool) {
	item := result.GetResult()
	id, ok := parseCommandID(item.GetCommandId())
	if !ok {
		return commandSnapshot{}, false
	}
	snapshot = commandSnapshot{
		commandID:  id,
		receivedAt: time.UnixMilli(result.GetReceivedAtUnixMs()).UTC(),
		startedAt:  machineTime(item.GetStartedAtUnixMs()),
	}
	switch item.GetState() {
	case uplink.CommandState_COMMAND_STATE_RECEIVED:
		snapshot.state = contract.CommandReceived
		// Lệnh chưa chạy chỉ có một lý do có nghĩa: đang chờ lần quét theo lịch (mục 23.1). Lý do khác
		// đi cùng Đã nhận là sai khuôn nên bỏ, để trang Lệnh không hiện một lỗi chưa xảy ra.
		if item.GetReason() == uplink.CommandResultReason_COMMAND_RESULT_REASON_WAITING_SCAN {
			snapshot.reason = sql.NullString{String: contract.CommandReasonWaitingScan, Valid: true}
		}
		return snapshot, true
	case uplink.CommandState_COMMAND_STATE_RUNNING:
		snapshot.state = contract.CommandRunning
		return snapshot, true
	case uplink.CommandState_COMMAND_STATE_SUCCEEDED:
		snapshot.state = contract.CommandSucceeded
		if scan := item.GetScan(); scan != nil {
			snapshot.scanID = cleanScanID(scan.GetScanId())
			snapshot.numFiles = sql.NullInt64{Int64: int64(scan.GetNumFiles()), Valid: true}
			snapshot.numDetections = sql.NullInt64{Int64: int64(scan.GetNumDetections()), Valid: true}
		}
	case uplink.CommandState_COMMAND_STATE_FAILED:
		snapshot.state = contract.CommandFailed
		snapshot.reason = sql.NullString{String: commandReason(item.GetReason()), Valid: true}
	case uplink.CommandState_COMMAND_STATE_INTERRUPTED:
		snapshot.state = contract.CommandInterrupted
		snapshot.reason = sql.NullString{String: commandReason(item.GetReason()), Valid: true}
	default: // UNSPECIFIED, hoặc số của một bản Agent mới hơn.
		return commandSnapshot{}, false
	}
	snapshot.finishedAt = machineTime(item.GetFinishedAtUnixMs())
	snapshot.detail = cleanDetail(item.GetDetail())
	return snapshot, true
}

// apply tính lệnh sau khi áp một ảnh chụp. Mỗi ảnh chụp là trạng thái đầy đủ,
// không phải một thay đổi, nên bản trùng hay đảo thứ tự vẫn ra cùng trạng thái
// và số liệu cuối.
//
// Tham số:
//   - s:   ảnh chụp đã làm sạch.
//   - now: giờ Agent Management lúc áp, lấy sau khi đã khoá dòng.
//
// Trả lệnh mới và changed = false khi không có gì phải ghi: lệnh đã có kết quả
// thật từ trước.
func (c commandRecord) apply(s commandSnapshot, now time.Time) (next commandRecord, changed bool) {
	if isAgentResult(c.state) {
		return c, false // Quy tắc 1: kết quả thật đầu tiên thắng.
	}
	// Giờ giữ chỗ do PostgreSQL ghi, có thể lệch với đồng hồ ở đây.
	received := clampTime(s.receivedAt, c.createdAt, now)
	if !c.receivedAt.Valid {
		c.receivedAt = sql.NullTime{Time: received, Valid: true}
	}
	c.lastActivityAt = now

	started := clampMachineTime(s.startedAt, c.createdAt, received)
	if !isAgentResult(s.state) {
		// Quy tắc 3: chỉ đi tới. Bước 0 là trạng thái server đã kết luận; giữ
		// nguyên vì mở lại lệnh có thể đụng lệnh mới của cùng Máy.
		if step := commandStep(c.state); step > 0 && commandStep(s.state) > step {
			c.state = s.state
		}
		// Lý do chờ đi theo trạng thái sau khi áp (mục 23.1): còn ở Đã nhận thì chép đúng ảnh chụp, kể cả
		// để trống khi Agent thôi chờ lịch; đã Đang chạy thì xoá. Trạng thái server kết luận giữ lý do của nó.
		switch c.state {
		case contract.CommandReceived:
			c.reason = s.reason
		case contract.CommandRunning:
			c.reason = sql.NullString{}
		}
		if started.Valid { // Bản tin cũ chưa có giờ bắt đầu không được xoá giờ đã biết.
			c.startedAt = started
		}
		return c, true
	}
	// Quy tắc 2 và 6: kết quả thật thắng mọi trạng thái còn lại. Chép cả ảnh chụp,
	// kể cả trường vắng, để không lẫn lý do server đã ghi với kết quả của Agent.
	c.state = s.state
	c.startedAt = started
	c.finishedAt = clampMachineTime(s.finishedAt, c.createdAt, received)
	c.endedAt = sql.NullTime{Time: now, Valid: true}
	c.reason, c.detail = s.reason, s.detail
	c.scanID, c.numFiles, c.numDetections = s.scanID, s.numFiles, s.numDetections
	return c, true
}

// isAgentResult báo state là một trong ba kết quả thật do Agent báo.
func isAgentResult(state string) bool {
	switch state {
	case contract.CommandSucceeded, contract.CommandFailed, contract.CommandInterrupted:
		return true
	}
	return false
}

// commandStep trả thứ tự của một trạng thái chưa kết thúc, từ 1; 0 cho trạng
// thái đã kết thúc.
func commandStep(state string) int {
	switch state {
	case contract.CommandPending:
		return 1
	case contract.CommandSent:
		return 2
	case contract.CommandReceived:
		return 3
	case contract.CommandRunning:
		return 4
	}
	return 0
}

// clampTime kẹp t vào khoảng từ low tới high. low thắng khi khoảng rỗng, tức
// là đồng hồ Agent Management vừa lùi về trước giờ tạo lệnh.
func clampTime(t, low, high time.Time) time.Time {
	if t.After(high) {
		t = high
	}
	if t.Before(low) {
		t = low
	}
	return t
}

// clampMachineTime là clampTime cho giờ của Máy; giờ zero (Agent không báo) ra NULL.
func clampMachineTime(t, low, high time.Time) sql.NullTime {
	if t.IsZero() {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: clampTime(t, low, high), Valid: true}
}

// machineTime đổi mili giây Unix do Agent gửi sang giờ. Trả giờ zero cho 0 (chưa
// có theo hợp đồng) và số âm.
func machineTime(unixMS int64) time.Time {
	if unixMS <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(unixMS).UTC()
}

// parseCommandID đọc mã lệnh dạng 36 ký tự, không phân biệt hoa thường. Trả
// false cho UUID rỗng và các dạng khác mà uuid.Parse còn nhận (urn, ngoặc nhọn).
func parseCommandID(value string) (uuid.UUID, bool) {
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil || !strings.EqualFold(id.String(), value) {
		return uuid.Nil, false
	}
	return id, true
}

// commandReason đổi lý do Agent báo thành mã lưu ở cột reason. Lỗi hay Bị gián
// đoạn luôn phải có lý do, nên số lạ và số 0 thành other (quy tắc 7). WAITING_SCAN
// cũng ra other: nó chỉ có nghĩa ở Đã nhận, và readCommandSnapshot xử lý riêng.
func commandReason(reason uplink.CommandResultReason) string {
	switch reason {
	case uplink.CommandResultReason_COMMAND_RESULT_REASON_UNSUPPORTED:
		return contract.CommandReasonUnsupported
	case uplink.CommandResultReason_COMMAND_RESULT_REASON_SCAN_ENGINE:
		return contract.CommandReasonScanEngine
	case uplink.CommandResultReason_COMMAND_RESULT_REASON_AGENT_STOPPED:
		return contract.CommandReasonAgentStopped
	case uplink.CommandResultReason_COMMAND_RESULT_REASON_EXPIRED_BEFORE_START:
		return contract.CommandReasonExpiredBeforeStart
	// Sáu lý do của lệnh khôi phục tệp (LLD 9.4 mục 7).
	case uplink.CommandResultReason_COMMAND_RESULT_REASON_ITEM_NOT_FOUND:
		return contract.CommandReasonItemNotFound
	case uplink.CommandResultReason_COMMAND_RESULT_REASON_PATH_OCCUPIED:
		return contract.CommandReasonPathOccupied
	case uplink.CommandResultReason_COMMAND_RESULT_REASON_CONTENT_MISMATCH:
		return contract.CommandReasonContentMismatch
	case uplink.CommandResultReason_COMMAND_RESULT_REASON_EXCEPTION_MISSING:
		return contract.CommandReasonExceptionMissing
	case uplink.CommandResultReason_COMMAND_RESULT_REASON_STORAGE:
		return contract.CommandReasonStorage
	case uplink.CommandResultReason_COMMAND_RESULT_REASON_PATH_CHANGED:
		return contract.CommandReasonPathChanged
	default:
		return contract.CommandReasonOther
	}
}

// cleanScanID trả mã lần quét khi nó dài 1–128 ký tự ASCII in được, NULL khi
// sai. Không chặn thì vài chục mã dài 256 KiB làm trang Lệnh của mọi người vượt
// trần 4 MiB của gRPC.
func cleanScanID(id string) sql.NullString {
	if !printableID(id, contract.MaxCommandScanIDLength) {
		return sql.NullString{}
	}
	return sql.NullString{String: id, Valid: true}
}

// printableID báo id dài 1–limit ký tự ASCII in được (từ dấu cách tới dấu ngã).
// Dùng cho mã do Agent tự cấp: mã sai thì bỏ, không sửa, vì sửa có thể biến hai mã
// khác nhau thành một.
func printableID(id string, limit int) bool {
	if id == "" || len(id) > limit {
		return false
	}
	for i := range len(id) {
		if id[i] < ' ' || id[i] > '~' {
			return false
		}
	}
	return true
}

// cleanDetail đổi lời giải thích của Agent thành văn bản lưu được. Trả NULL khi
// không còn gì.
func cleanDetail(raw []byte) sql.NullString {
	return cleanText(string(raw), contract.MaxCommandDetailRunes)
}

// cleanText đổi chữ do Agent gửi thành văn bản lưu được: thay byte không phải
// UTF-8, bỏ ký tự điều khiển (PostgreSQL từ chối byte NUL) và ký tự đổi hướng chữ,
// cắt còn limit ký tự, tính theo ký tự chứ không theo byte như char_length của
// PostgreSQL. Trả NULL khi không còn gì.
//
// Ký tự đổi hướng chữ không hiện ra nhưng đảo thứ tự các chữ quanh nó: trình duyệt
// hiện "hoadon<U+202E>fdp.exe" thành "hoadonexe.pdf", và người trực cho phép một
// chương trình mà tưởng là tệp PDF.
func cleanText(raw string, limit int) sql.NullString {
	var out strings.Builder
	kept := 0 // Số ký tự đã giữ, không phải số byte.
	for _, r := range strings.ToValidUTF8(raw, string(unicode.ReplacementChar)) {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			continue
		}
		if kept == limit {
			break
		}
		out.WriteRune(r)
		kept++
	}
	return sql.NullString{String: out.String(), Valid: out.Len() > 0}
}
