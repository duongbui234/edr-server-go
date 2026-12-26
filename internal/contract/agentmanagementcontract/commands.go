package agentmanagementcontract

import "time"

// Đường dẫn và hành động của lệnh gửi xuống Agent (LLD 9.3 mục 6.5, 8), dùng
// chung giữa API Gateway và Identity & Access.
const (
	CommandsPath      = "/api/v1/commands"             // Tạo lệnh và danh sách lệnh.
	CommandPath       = CommandsPath + "/{command_id}" // Chi tiết một lệnh.
	CancelCommandPath = CommandPath + "/cancel"        // Huỷ lệnh chưa gửi.

	CommandsReadAction  = "commands.read"  // Xem lệnh: cả ba vai trò (Q8, Đ1).
	CommandsWriteAction = "commands.write" // Ra lệnh, huỷ: Administrator và SOC Analyst.
)

// Reason riêng của lệnh trong domain agentmanagement.edr. API Gateway chuyển
// thành mã lỗi HTTP cùng tên (LLD 9.3 mục 6.5).
const (
	CommandTooManyTargets = "COMMAND_TOO_MANY_TARGETS" // Quá MaxCommandTargets bản cài; không tạo lệnh nào.
	CommandBatchConflict  = "COMMAND_BATCH_CONFLICT"   // batch_id đã dùng cho yêu cầu khác nội dung hoặc khác người.
	CommandAlreadySent    = "COMMAND_ALREADY_SENT"     // Huỷ không kịp: lệnh đã giao cho Gateway.
	CommandEnded          = "COMMAND_ENDED"            // Huỷ một lệnh đã kết thúc theo cách khác.
)

// Giới hạn của một yêu cầu tạo lệnh (Q13, Q25; LLD 9.3 mục 11).
const (
	MaxCommandTargets      = 100                // Số bản cài tối đa một yêu cầu.
	MinCommandTTL          = time.Hour          // Hạn ngắn nhất.
	MaxCommandTTL          = 7 * 24 * time.Hour // Hạn dài nhất.
	MaxSupportedCommands   = 32                 // Số loại lệnh tối đa lưu cho một Agent; khớp CHECK của migration 00024.
	MaxCommandDetailRunes  = 1000               // Số ký tự giữ lại của lời giải thích Agent gửi; khớp CHECK của migration 00024.
	MaxCommandScanIDLength = 128                // Độ dài tối đa của mã lần quét; khớp CHECK của migration 00024.
	MaxFetchedCommands     = 20                 // Số lệnh tối đa một lần Agent Gateway lấy (LLD 9.4 mục 6.1).
)

// Loại lệnh và kiểu quét, dạng chữ trong PostgreSQL và API.
const (
	CommandKindScan    = "scan"
	CommandKindRestore = "restore" // Khôi phục một tệp cách ly (LLD 9.4 mục 6).
	ScanModeQuick      = "quick"
	ScanModeFull       = "full"
)

// Mười trạng thái của lệnh (LLD 9.3 mục 5.1).
const (
	CommandPending     = "pending"     // Chờ gửi.
	CommandSent        = "sent"        // Đã giao cho Gateway, chưa có xác nhận.
	CommandReceived    = "received"    // Agent đã ghi mã lệnh xuống đĩa.
	CommandRunning     = "running"     // Agent đang làm.
	CommandSucceeded   = "succeeded"   // Agent báo xong.
	CommandFailed      = "failed"      // Agent báo lỗi.
	CommandInterrupted = "interrupted" // Agent dừng dở hoặc quá hạn trước khi chạy.
	CommandExpired     = "expired"     // Server kết luận: quá hạn mà chưa gửi.
	CommandCancelled   = "cancelled"   // Người dùng huỷ, hoặc hệ thống huỷ khi Agent kết thúc.
	CommandUnknown     = "unknown"     // Server thôi chờ kết quả.
)

// CommandStates trả mười trạng thái theo thứ tự vòng đời. Mỗi lần gọi trả một
// slice mới, để bên gọi sửa slice của mình không ảnh hưởng nơi khác.
func CommandStates() []string {
	return []string{
		CommandPending, CommandSent, CommandReceived, CommandRunning,
		CommandSucceeded, CommandFailed, CommandInterrupted,
		CommandExpired, CommandCancelled, CommandUnknown,
	}
}

// Kết quả của từng bản cài trong yêu cầu tạo lệnh (LLD 9.3 mục 4.2).
const (
	TargetCreated     = "created"     // Đã tạo lệnh mới.
	TargetExisting    = "existing"    // Đang có lệnh quét chưa kết thúc; trả lệnh đó.
	TargetUnsupported = "unsupported" // Agent chưa khai nhận lệnh quét.
	// TargetAgentEnded: bản cài không nhận lệnh được nữa. Kèm ended_reason: replaced,
	// unenrolled, uninstalled (trùng tên vòng đời agent_lifecycle trong PostgreSQL),
	// certificate_revoked hoặc certificate_expired.
	TargetAgentEnded = "agent_ended"
	TargetOutOfScope = "out_of_scope" // Không có, hoặc ngoài phạm vi nhóm; không nói rõ trường hợp nào.
)

// Lý do lưu ở cột reason của lệnh. Nhóm đầu do Agent báo: tên giá trị của
// CommandResultReason bỏ tiền tố, viết thường. Nhóm sau do server kết luận khi
// lệnh thành CommandUnknown vì Agent không báo kết quả được nữa.
const (
	CommandReasonUnsupported        = "unsupported"
	CommandReasonScanEngine         = "scan_engine"
	CommandReasonAgentStopped       = "agent_stopped"
	CommandReasonExpiredBeforeStart = "expired_before_start"
	CommandReasonOther              = "other" // Agent báo số lạ, hoặc Lỗi mà không nêu lý do.
	// CommandReasonWaitingScan đi cùng CommandReceived: lệnh đang chờ lần quét theo lịch chạy xong (LLD 9.3
	// mục 23.1). Lệnh rời Đã nhận thì lý do này bị xoá, nên nó không bao giờ có ở lệnh đã kết thúc.
	CommandReasonWaitingScan = "waiting_scan"
	// Sáu lý do của lệnh khôi phục tệp (LLD 9.4 mục 7).
	CommandReasonItemNotFound     = "item_not_found"    // Mục không còn trong khu cách ly.
	CommandReasonPathOccupied     = "path_occupied"     // Chỗ cũ đã có tệp khác.
	CommandReasonContentMismatch  = "content_mismatch"  // Tệp đang giữ khác mã băm trong lệnh.
	CommandReasonExceptionMissing = "exception_missing" // Tệp không có trong danh sách ngoại lệ Agent đang dùng.
	CommandReasonStorage          = "storage"           // Không ghi được tệp về chỗ cũ.
	CommandReasonPathChanged      = "path_changed"      // Thư mục cũ nay dẫn tới chỗ khác.

	CommandReasonAgentReplaced      = "agent_replaced"
	CommandReasonCertificateRevoked = "certificate_revoked"
	CommandReasonDatabaseRestored   = "database_restored"
	CommandReasonAgentUnenrolled    = "agent_unenrolled"  // Bản cài bị huỷ đăng ký (LLD 9.7 mục 3.2).
	CommandReasonAgentUninstalled   = "agent_uninstalled" // Agent báo đã gỡ (LLD 9.7 mục 5.2).

	// CommandCancelledByUser là cancel_reason khi người dùng bấm huỷ. Lệnh tự
	// huỷ dùng một trong năm lý do ngay trên.
	CommandCancelledByUser = "user"
)

// Nguồn của lần quét gần nhất trên trang Máy (LLD 9.3 mục 6.2).
const (
	ScanSourceUnknown  = "unknown"  // Agent bản cũ, hoặc Agent tự quét.
	ScanSourceCommand  = "command"  // Lệnh từ Console.
	ScanSourceSchedule = "schedule" // Lịch trong policy (Đợt 2).
)

// Hành động và loại đối tượng của lệnh trong bản ghi kiểm toán (LLD 9.3 mục 8).
const (
	AuditCommandObject      = "agent_command"
	AuditCommandCreate      = "agent_command.create"
	AuditCommandCancel      = "agent_command.cancel"
	AuditCommandRead        = "agent_command.read"         // Chỉ ghi khi bị từ chối.
	AuditCommandRestoreKeep = "agent_command.restore_keep" // Người vận hành chọn gửi tiếp lệnh sau khôi phục.
	AuditReasonOutOfScope   = "OUT_OF_SCOPE"
)
