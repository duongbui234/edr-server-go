package agentmanagementcontract

import "time"

// Đường dẫn và hành động của tệp cách ly và ngoại lệ tệp (LLD 9.4 mục 8.4, 9), dùng chung giữa API Gateway
// và Identity & Access.
const (
	QuarantinePath          = "/api/v1/quarantine"           // Tệp đang cách ly của một bản cài.
	RestoreQuarantinePath   = QuarantinePath + "/restore"    // Tạo lệnh khôi phục và ngoại lệ.
	FileExceptionsPath      = "/api/v1/file-exceptions"      // Ngoại lệ còn hiệu lực của một bản cài.
	RemoveFileExceptionPath = FileExceptionsPath + "/remove" // Gỡ một ngoại lệ.

	QuarantineReadAction  = "quarantine.read"  // Xem tệp cách ly và ngoại lệ: cả ba vai trò (Q8, Đ10).
	QuarantineWriteAction = "quarantine.write" // Khôi phục, gỡ ngoại lệ: Administrator và SOC Analyst.
)

// Reason riêng của khôi phục và ngoại lệ trong domain agentmanagement.edr. API Gateway chuyển thành mã lỗi HTTP
// 409 cùng tên (LLD 9.4 mục 8.4).
const (
	AgentEnded         = "AGENT_ENDED"          // Bản cài đã kết thúc hoặc chứng chỉ bị thu hồi, hết hạn.
	AgentUnsupported   = "AGENT_UNSUPPORTED"    // Agent chưa khai nhận lệnh khôi phục hoặc danh sách ngoại lệ.
	RestoreNoHash      = "RESTORE_NO_HASH"      // Tệp không có mã băm nên không tạo được ngoại lệ (Q20).
	FileExceptionLimit = "FILE_EXCEPTION_LIMIT" // Bản cài đã có MaxFileExceptions ngoại lệ.
)

// Giới hạn của phần tệp cách ly (Đ9; LLD 9.4 mục 5.3, 6.2).
const (
	MaxQuarantineItems      = 10_000               // Tệp đang cách ly được hiện của một bản cài.
	MaxQuarantineRows       = 20_000               // Như trên, cộng dấu của tệp đã rời khu cách ly.
	MaxFileExceptions       = 1_000                // SHA-256 được phép trên một bản cài.
	MaxQuarantineItemID     = 128                  // Độ dài mã mục; khớp CHECK của migration 00026.
	MaxInventoryParts       = 1_000                // Số phần của một bản kê; khớp CHECK của migration 00026.
	QuarantineGoneRetention = 30 * 24 * time.Hour  // Giữ dấu của tệp đã rời khu cách ly, dài hơn mọi đường phát lại.
	FileExceptionRetention  = 365 * 24 * time.Hour // Giữ ngoại lệ đã gỡ.
)

// Vì sao một ngoại lệ bị gỡ (cột removed_reason).
const (
	ExceptionRemovedByUser  = "user"             // Người dùng gỡ; không bao giờ tự bật lại.
	ExceptionRestoreNotDone = "restore_not_done" // Lệnh khôi phục không thành; lệnh về Xong muộn thì bật lại.
)

// Hành động và loại đối tượng trong bản ghi kiểm toán (LLD 9.4 mục 9). Huỷ lệnh kèm theo dùng AuditCommandCancel.
const (
	AuditQuarantineObject    = "quarantine"
	AuditFileExceptionObject = "file_exception"
	AuditQuarantineRestore   = "quarantine.restore"
	AuditQuarantineRead      = "quarantine.read" // Chỉ ghi khi bị từ chối.
	AuditFileExceptionRemove = "file_exception.remove"
)
