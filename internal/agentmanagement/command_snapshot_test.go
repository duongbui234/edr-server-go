package agentmanagement

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// snapshotCreated là giờ tạo lệnh của mọi ca trong tệp này; các mốc khác tính từ nó.
var snapshotCreated = time.Date(2026, 12, 25, 14, 35, 10, 0, time.UTC)

// at trả mốc cách giờ tạo lệnh d, dạng cột cho phép NULL.
func at(d time.Duration) sql.NullTime {
	return sql.NullTime{Time: snapshotCreated.Add(d), Valid: true}
}

// text và number dựng cột có giá trị, để khối mong đợi gọn hơn.
func text(value string) sql.NullString { return sql.NullString{String: value, Valid: true} }
func number(value int64) sql.NullInt64 { return sql.NullInt64{Int64: value, Valid: true} }

// openStates là bốn trạng thái chưa kết thúc theo LLD 9.3 mục 4.
var openStates = map[string]bool{"pending": true, "sent": true, "received": true, "running": true}

// commandIn dựng một lệnh đang ở state. Lệnh đã kết thúc có giờ kết thúc, như
// CHECK của bảng agent_command buộc.
func commandIn(state string) commandRecord {
	record := commandRecord{state: state, createdAt: snapshotCreated, lastActivityAt: snapshotCreated}
	if !openStates[state] {
		record.endedAt = at(time.Hour)
	}
	return record
}

// TestCommandRecordApplyStates kiểm mọi cặp trạng thái đang có × trạng thái
// Agent báo, theo bảng 5.1 và quy tắc 1–3 ở mục 5.2 của LLD 9.3. Bảng mong đợi
// chép từ tài liệu, không suy từ mã.
func TestCommandRecordApplyStates(t *testing.T) {
	reports := []string{"received", "running", "succeeded", "failed", "interrupted"}
	for from, want := range map[string][]string{
		"pending":  {"received", "running", "succeeded", "failed", "interrupted"},
		"sent":     {"received", "running", "succeeded", "failed", "interrupted"},
		"received": {"received", "running", "succeeded", "failed", "interrupted"},
		"running":  {"running", "running", "succeeded", "failed", "interrupted"}, // Không đi lùi.
		// Kết quả thật đầu tiên thắng.
		"succeeded":   {"succeeded", "succeeded", "succeeded", "succeeded", "succeeded"},
		"failed":      {"failed", "failed", "failed", "failed", "failed"},
		"interrupted": {"interrupted", "interrupted", "interrupted", "interrupted", "interrupted"},
		// Kết luận của server: chỉ kết quả thật mới thay được.
		"expired":   {"expired", "expired", "succeeded", "failed", "interrupted"},
		"cancelled": {"cancelled", "cancelled", "succeeded", "failed", "interrupted"},
		"unknown":   {"unknown", "unknown", "succeeded", "failed", "interrupted"},
	} {
		for i, report := range reports {
			t.Run(from+" nhận "+report, func(t *testing.T) {
				now := snapshotCreated.Add(2 * time.Hour)
				snapshot := commandSnapshot{state: report, receivedAt: now.Add(-time.Second)}
				got, _ := commandIn(from).apply(snapshot, now)
				require.Equal(t, want[i], got.state)
				// Sai chỗ này thì CHECK của bảng từ chối cả bản ghi.
				require.Equal(t, !openStates[got.state], got.endedAt.Valid, "giờ kết thúc")

				// Áp lại cùng bản ghi chỉ được đổi giờ của tin cuối.
				again, _ := got.apply(snapshot, now.Add(time.Minute))
				again.lastActivityAt = got.lastActivityAt
				require.Equal(t, got, again)
			})
		}
	}
}

// TestCommandRecordApplyResultIsFinal: lệnh đã có kết quả thật thì bản ghi sau
// không đổi cột nào, kể cả giờ của tin cuối (quy tắc 1).
func TestCommandRecordApplyResultIsFinal(t *testing.T) {
	for _, state := range []string{"succeeded", "failed", "interrupted"} {
		t.Run(state, func(t *testing.T) {
			before := commandIn(state)
			before.numFiles = number(48213)
			got, changed := before.apply(commandSnapshot{
				state: "succeeded", receivedAt: snapshotCreated.Add(time.Minute), startedAt: snapshotCreated.Add(time.Second), numFiles: number(1),
			}, snapshotCreated.Add(2*time.Hour))
			require.False(t, changed)
			require.Equal(t, before, got)
		})
	}
}

// TestCommandRecordApplyTimes kiểm từng quy tắc về giờ (quy tắc 4–6 ở mục 5.2).
func TestCommandRecordApplyTimes(t *testing.T) {
	const minute = time.Minute
	now := snapshotCreated.Add(10 * minute)
	for _, tc := range []struct {
		name   string
		before commandRecord
		report commandSnapshot
		want   commandRecord
	}{
		{
			name:   "bản ghi đầu đặt giờ nhận theo giờ giữ chỗ",
			before: commandIn("sent"),
			report: commandSnapshot{state: "running", receivedAt: snapshotCreated.Add(3 * minute), startedAt: snapshotCreated.Add(2 * minute)},
			want:   commandRecord{state: "running", receivedAt: at(3 * minute), startedAt: at(2 * minute)},
		},
		{
			name:   "bản ghi sau giữ giờ nhận cũ",
			before: commandRecord{state: "received", createdAt: snapshotCreated, receivedAt: at(1 * minute)},
			report: commandSnapshot{state: "running", receivedAt: snapshotCreated.Add(3 * minute), startedAt: snapshotCreated.Add(2 * minute)},
			want:   commandRecord{state: "running", receivedAt: at(1 * minute), startedAt: at(2 * minute)},
		},
		{
			name:   "giờ giữ chỗ do PostgreSQL ghi nhanh hơn thì kẹp về giờ hiện tại",
			before: commandIn("sent"),
			report: commandSnapshot{state: "received", receivedAt: now.Add(minute)},
			want:   commandRecord{state: "received", receivedAt: at(10 * minute)},
		},
		{
			name:   "giờ giữ chỗ trước giờ tạo thì kẹp về giờ tạo",
			before: commandIn("sent"),
			report: commandSnapshot{state: "received", receivedAt: snapshotCreated.Add(-minute)},
			want:   commandRecord{state: "received", receivedAt: at(0)},
		},
		{
			name:   "đồng hồ Máy lệch một ngày: kẹp giữa giờ tạo và giờ nhận của bản ghi",
			before: commandIn("running"),
			report: commandSnapshot{state: "succeeded", receivedAt: snapshotCreated.Add(8 * minute),
				startedAt: snapshotCreated.Add(-24 * time.Hour), finishedAt: snapshotCreated.Add(24 * time.Hour)},
			want: commandRecord{state: "succeeded", receivedAt: at(8 * minute), startedAt: at(0), finishedAt: at(8 * minute), endedAt: at(10 * minute)},
		},
		{
			name:   "Đã nhận tới muộn không xoá giờ bắt đầu",
			before: commandRecord{state: "running", createdAt: snapshotCreated, receivedAt: at(1 * minute), startedAt: at(2 * minute)},
			report: commandSnapshot{state: "received", receivedAt: snapshotCreated.Add(3 * minute)},
			want:   commandRecord{state: "running", receivedAt: at(1 * minute), startedAt: at(2 * minute)},
		},
		{
			name:   "Không rõ kết quả chỉ nhận các mốc giờ",
			before: commandRecord{state: "unknown", createdAt: snapshotCreated, endedAt: at(5 * minute), reason: text("agent_replaced")},
			report: commandSnapshot{state: "running", receivedAt: snapshotCreated.Add(8 * minute), startedAt: snapshotCreated.Add(7 * minute)},
			want: commandRecord{state: "unknown", receivedAt: at(8 * minute), startedAt: at(7 * minute), endedAt: at(5 * minute),
				reason: text("agent_replaced")},
		},
		{
			name:   "đang chờ lần quét theo lịch: Đã nhận kèm lý do",
			before: commandIn("sent"),
			report: commandSnapshot{state: "received", receivedAt: snapshotCreated.Add(3 * minute), reason: text("waiting_scan")},
			want:   commandRecord{state: "received", receivedAt: at(3 * minute), reason: text("waiting_scan")},
		},
		{
			name:   "thôi chờ lịch mà chưa quét: ảnh chụp sau không có lý do thì xoá",
			before: commandRecord{state: "received", createdAt: snapshotCreated, receivedAt: at(1 * minute), reason: text("waiting_scan")},
			report: commandSnapshot{state: "received", receivedAt: snapshotCreated.Add(3 * minute)},
			want:   commandRecord{state: "received", receivedAt: at(1 * minute)},
		},
		{
			name:   "sang Đang chạy thì xoá lý do chờ",
			before: commandRecord{state: "received", createdAt: snapshotCreated, receivedAt: at(1 * minute), reason: text("waiting_scan")},
			report: commandSnapshot{state: "running", receivedAt: snapshotCreated.Add(3 * minute), startedAt: snapshotCreated.Add(2 * minute)},
			want:   commandRecord{state: "running", receivedAt: at(1 * minute), startedAt: at(2 * minute)},
		},
		{
			name:   "Đã nhận kèm lý do chờ tới muộn không gắn lý do vào lệnh Đang chạy",
			before: commandRecord{state: "running", createdAt: snapshotCreated, receivedAt: at(1 * minute), startedAt: at(2 * minute)},
			report: commandSnapshot{state: "received", receivedAt: snapshotCreated.Add(3 * minute), reason: text("waiting_scan")},
			want:   commandRecord{state: "running", receivedAt: at(1 * minute), startedAt: at(2 * minute)},
		},
		{
			name:   "Không rõ kết quả giữ lý do của server khi Agent báo đang chờ",
			before: commandRecord{state: "unknown", createdAt: snapshotCreated, endedAt: at(5 * minute), reason: text("agent_replaced")},
			report: commandSnapshot{state: "received", receivedAt: snapshotCreated.Add(8 * minute), reason: text("waiting_scan")},
			want:   commandRecord{state: "unknown", receivedAt: at(8 * minute), endedAt: at(5 * minute), reason: text("agent_replaced")},
		},
		{
			name:   "kết quả thật thay kết luận của server: giờ kết thúc mới, lý do theo Agent",
			before: commandRecord{state: "unknown", createdAt: snapshotCreated, endedAt: at(5 * minute), reason: text("agent_replaced")},
			report: commandSnapshot{state: "succeeded", receivedAt: snapshotCreated.Add(8 * minute), startedAt: snapshotCreated.Add(1 * minute),
				finishedAt: snapshotCreated.Add(7 * minute), scanID: text("S-1"), numFiles: number(0), numDetections: number(0)},
			want: commandRecord{state: "succeeded", receivedAt: at(8 * minute), startedAt: at(1 * minute), finishedAt: at(7 * minute),
				endedAt: at(10 * minute), scanID: text("S-1"), numFiles: number(0), numDetections: number(0)},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, changed := tc.before.apply(tc.report, now)
			require.True(t, changed)
			tc.want.createdAt, tc.want.lastActivityAt = snapshotCreated, now // Mọi bản ghi được áp đều dời giờ của tin cuối.
			require.Equal(t, tc.want, got)
		})
	}
}

// TestCommandRecordApplyAnyOrder: dãy có một kết quả thật thì mọi thứ tự, kể cả
// có bản trùng, ra cùng trạng thái, số liệu và giờ quét (mục 5.2).
func TestCommandRecordApplyAnyOrder(t *testing.T) {
	received := func(d time.Duration) time.Time { return snapshotCreated.Add(d) }
	reports := []commandSnapshot{
		{state: "received", receivedAt: received(1 * time.Second), reason: text("waiting_scan")},
		{state: "running", receivedAt: received(2 * time.Second), startedAt: received(1500 * time.Millisecond)},
		{state: "running", receivedAt: received(2 * time.Second), startedAt: received(1500 * time.Millisecond)}, // Bản trùng.
		{state: "succeeded", receivedAt: received(time.Minute), startedAt: received(1500 * time.Millisecond), finishedAt: received(59 * time.Second),
			scanID: text("S-20261225-0001"), numFiles: number(48213), numDetections: number(1)},
	}
	orders := 0
	var visit func(done commandRecord, rest []commandSnapshot)
	visit = func(done commandRecord, rest []commandSnapshot) {
		if len(rest) == 0 {
			orders++
			require.Equal(t, "succeeded", done.state)
			require.Equal(t, number(48213), done.numFiles)
			require.Equal(t, number(1), done.numDetections)
			require.Equal(t, text("S-20261225-0001"), done.scanID)
			require.Equal(t, at(1500*time.Millisecond), done.startedAt)
			require.Equal(t, at(59*time.Second), done.finishedAt)
			require.False(t, done.reason.Valid, "lý do chờ lịch không sót lại ở lệnh đã xong")
			return
		}
		for i := range rest {
			next, _ := done.apply(rest[i], snapshotCreated.Add(time.Hour))
			others := append(append([]commandSnapshot{}, rest[:i]...), rest[i+1:]...)
			visit(next, others)
		}
	}
	visit(commandIn("sent"), reports)
	require.Equal(t, 24, orders, "đủ 4! thứ tự")
}

// snapshotID là mã lệnh hợp lệ dùng trong các ca làm sạch.
const snapshotID = "c1a7e0d2-3b54-4f1e-9c86-5a2b7d9e4f10"

// TestReadCommandSnapshotCleansAgentData: dữ liệu Agent gửi không tin được, nên
// chỗ hỏng bị bỏ hay cắt mà trạng thái và số tệp vẫn được áp (mục 5.2).
func TestReadCommandSnapshotCleansAgentData(t *testing.T) {
	received := time.Date(2026, 12, 25, 14, 41, 52, 0, time.UTC)
	scan := func(id string) *uplink.CommandResultItemV1 {
		return &uplink.CommandResultItemV1{
			CommandId: snapshotID, State: uplink.CommandState_COMMAND_STATE_SUCCEEDED,
			Result: &uplink.CommandResultItemV1_Scan{Scan: &uplink.ScanCommandResult{ScanId: id, NumFiles: 48213, NumDetections: 1}},
		}
	}
	failed := func(reason uplink.CommandResultReason, detail []byte) *uplink.CommandResultItemV1 {
		return &uplink.CommandResultItemV1{CommandId: snapshotID, State: uplink.CommandState_COMMAND_STATE_FAILED, Reason: reason, Detail: detail}
	}
	base := commandSnapshot{commandID: uuid.MustParse(snapshotID), receivedAt: received}
	with := func(edit func(*commandSnapshot)) commandSnapshot { out := base; edit(&out); return out }
	succeeded := func(id sql.NullString) commandSnapshot {
		return with(func(s *commandSnapshot) {
			s.state, s.scanID, s.numFiles, s.numDetections = "succeeded", id, number(48213), number(1)
		})
	}
	failure := func(reason string, detail sql.NullString) commandSnapshot {
		return with(func(s *commandSnapshot) { s.state, s.reason, s.detail = "failed", text(reason), detail })
	}
	const scanEngine = uplink.CommandResultReason_COMMAND_RESULT_REASON_SCAN_ENGINE
	for _, tc := range []struct {
		name string
		item *uplink.CommandResultItemV1
		want commandSnapshot
	}{
		{"kết quả quét đủ", scan("S-20261225-0001"), succeeded(text("S-20261225-0001"))},
		{"scan_id rỗng coi như vắng", scan(""), succeeded(sql.NullString{})},
		{"scan_id 128 ký tự còn nhận", scan(strings.Repeat("a", 128)), succeeded(text(strings.Repeat("a", 128)))},
		{"scan_id 129 ký tự coi như vắng", scan(strings.Repeat("a", 129)), succeeded(sql.NullString{})},
		{"scan_id 200 KiB coi như vắng", scan(strings.Repeat("a", 200<<10)), succeeded(sql.NullString{})},
		{"scan_id có ký tự điều khiển coi như vắng", scan("S-1\n"), succeeded(sql.NullString{})},
		{"scan_id ngoài ASCII coi như vắng", scan("quét-1"), succeeded(sql.NullString{})},
		{"thay byte sai UTF-8, bỏ ký tự điều khiển", failed(scanEngine, []byte("l\x00ỗi\xff bộ\r\n quét\u0085")), failure("scan_engine", text("lỗi� bộ quét"))},
		{"cắt còn 1.000 ký tự, không cắt giữa ký tự", failed(scanEngine, []byte(strings.Repeat("ế", 5000))), failure("scan_engine", text(strings.Repeat("ế", 1000)))},
		{"chỉ có ký tự điều khiển thì coi như vắng", failed(scanEngine, []byte("\x00\x01")), failure("scan_engine", sql.NullString{})},
		{"lý do số lạ lưu other", failed(99, nil), failure("other", sql.NullString{})},
		{"Lỗi mà thiếu lý do lưu other", failed(0, nil), failure("other", sql.NullString{})},
		{"khôi phục: mục không còn", failed(uplink.CommandResultReason_COMMAND_RESULT_REASON_ITEM_NOT_FOUND, nil), failure("item_not_found", sql.NullString{})},
		{"khôi phục: chỗ cũ đã có tệp", failed(uplink.CommandResultReason_COMMAND_RESULT_REASON_PATH_OCCUPIED, nil), failure("path_occupied", sql.NullString{})},
		{"khôi phục: nội dung khác", failed(uplink.CommandResultReason_COMMAND_RESULT_REASON_CONTENT_MISMATCH, nil), failure("content_mismatch", sql.NullString{})},
		{"khôi phục: thiếu ngoại lệ", failed(uplink.CommandResultReason_COMMAND_RESULT_REASON_EXCEPTION_MISSING, nil), failure("exception_missing", sql.NullString{})},
		{"khôi phục: không ghi được", failed(uplink.CommandResultReason_COMMAND_RESULT_REASON_STORAGE, nil), failure("storage", sql.NullString{})},
		{"khôi phục: thư mục cũ dẫn tới chỗ khác", failed(uplink.CommandResultReason_COMMAND_RESULT_REASON_PATH_CHANGED, nil), failure("path_changed", sql.NullString{})},
		{"lý do UNSUPPORTED", failed(uplink.CommandResultReason_COMMAND_RESULT_REASON_UNSUPPORTED, nil), failure("unsupported", sql.NullString{})},
		{
			"Bị gián đoạn vì quá hạn trước khi chạy",
			&uplink.CommandResultItemV1{CommandId: snapshotID, State: uplink.CommandState_COMMAND_STATE_INTERRUPTED,
				Reason: uplink.CommandResultReason_COMMAND_RESULT_REASON_EXPIRED_BEFORE_START},
			with(func(s *commandSnapshot) { s.state, s.reason = "interrupted", text("expired_before_start") }),
		},
		{
			"Bị gián đoạn vì Agent dừng, có hai mốc giờ",
			&uplink.CommandResultItemV1{CommandId: snapshotID, State: uplink.CommandState_COMMAND_STATE_INTERRUPTED,
				Reason:          uplink.CommandResultReason_COMMAND_RESULT_REASON_AGENT_STOPPED,
				StartedAtUnixMs: received.Add(-time.Minute).UnixMilli(), FinishedAtUnixMs: received.Add(-time.Second).UnixMilli()},
			with(func(s *commandSnapshot) {
				s.state, s.reason = "interrupted", text("agent_stopped")
				s.startedAt, s.finishedAt = received.Add(-time.Minute), received.Add(-time.Second)
			}),
		},
		{
			// Lý do, chi tiết, giờ xong và số tệp chỉ có nghĩa ở trạng thái cuối.
			"Đang chạy bỏ các trường của kết quả",
			&uplink.CommandResultItemV1{CommandId: snapshotID, State: uplink.CommandState_COMMAND_STATE_RUNNING,
				StartedAtUnixMs: received.Add(-time.Minute).UnixMilli(), FinishedAtUnixMs: received.UnixMilli(), Reason: scanEngine, Detail: []byte("x"),
				Result: &uplink.CommandResultItemV1_Scan{Scan: &uplink.ScanCommandResult{ScanId: "S-1", NumFiles: 5}}},
			with(func(s *commandSnapshot) { s.state, s.startedAt = "running", received.Add(-time.Minute) }),
		},
		{
			"Đã nhận, giờ âm coi như chưa có",
			&uplink.CommandResultItemV1{CommandId: snapshotID, State: uplink.CommandState_COMMAND_STATE_RECEIVED, StartedAtUnixMs: -5},
			with(func(s *commandSnapshot) { s.state = "received" }),
		},
		{
			"Đã nhận, đang chờ lần quét theo lịch",
			&uplink.CommandResultItemV1{CommandId: snapshotID, State: uplink.CommandState_COMMAND_STATE_RECEIVED,
				Reason: uplink.CommandResultReason_COMMAND_RESULT_REASON_WAITING_SCAN},
			with(func(s *commandSnapshot) { s.state, s.reason = "received", text("waiting_scan") }),
		},
		{
			// Lý do chờ chỉ có nghĩa khi lệnh chưa chạy; Agent gửi kèm trạng thái khác là sai khuôn.
			"Đang chạy kèm lý do chờ thì bỏ lý do",
			&uplink.CommandResultItemV1{CommandId: snapshotID, State: uplink.CommandState_COMMAND_STATE_RUNNING,
				Reason: uplink.CommandResultReason_COMMAND_RESULT_REASON_WAITING_SCAN},
			with(func(s *commandSnapshot) { s.state = "running" }),
		},
		{
			"Đã nhận kèm lý do khác thì bỏ lý do",
			&uplink.CommandResultItemV1{CommandId: snapshotID, State: uplink.CommandState_COMMAND_STATE_RECEIVED, Reason: scanEngine},
			with(func(s *commandSnapshot) { s.state = "received" }),
		},
		{"Lỗi kèm lý do chờ lưu other", failed(uplink.CommandResultReason_COMMAND_RESULT_REASON_WAITING_SCAN, nil), failure("other", sql.NullString{})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := readCommandSnapshot(&am.AgentCommandResult{ReceivedAtUnixMs: received.UnixMilli(), Result: tc.item})
			require.True(t, ok)
			require.Equal(t, tc.want, got)
		})
	}
}

// TestReadCommandSnapshotRejectsInvalidItem: thiếu mã lệnh đúng dạng hay trạng
// thái đã biết thì không có gì để áp; bên gọi đếm là invalid.
func TestReadCommandSnapshotRejectsInvalidItem(t *testing.T) {
	const received = uplink.CommandState_COMMAND_STATE_RECEIVED
	for name, item := range map[string]*uplink.CommandResultItemV1{
		"mã lệnh rỗng":           {State: received},
		"mã lệnh không là UUID":  {CommandId: "1; DROP TABLE agent", State: received},
		"mã lệnh dạng urn":       {CommandId: "urn:uuid:" + snapshotID, State: received},
		"mã lệnh toàn số 0":      {CommandId: uuid.Nil.String(), State: received},
		"trạng thái UNSPECIFIED": {CommandId: snapshotID},
		"trạng thái số lạ":       {CommandId: snapshotID, State: 77},
	} {
		t.Run(name, func(t *testing.T) {
			_, ok := readCommandSnapshot(&am.AgentCommandResult{ReceivedAtUnixMs: 1, Result: item})
			require.False(t, ok)
		})
	}
}
