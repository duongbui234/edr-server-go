package eventsearchcontract

import "time"

// Xuất tệp chạy nền (LLD 9.9 mục 8 và 10).
const (
	// ExportsPath: POST tạo một lượt xuất, GET trả các lượt của người gọi trong 24 giờ.
	ExportsPath = "/api/v1/events/exports"
	// ExportFilePath: GET tải tệp của một lượt đã xong.
	ExportFilePath = ExportsPath + "/{job_id}/file"
	// EventsExport: hành động phân quyền của cả ba tuyến và hành động kiểm toán lúc tạo.
	// Chỉ Administrator và SOC Analyst có.
	EventsExport = "events.export"
	// EventsExportDownload: hành động kiểm toán của mỗi lần tải.
	EventsExportDownload = "events.export_download"

	// ExportCSV, ExportJSONL là hai định dạng tệp.
	ExportCSV   = "csv"
	ExportJSONL = "jsonl"

	// Trạng thái của một lượt xuất, đúng như cột export_job.state.
	ExportQueued    = "queued"    // Chưa bản nào nhận.
	ExportRunning   = "running"   // Đang đọc, hoặc đang chờ kho hay Agent Management.
	ExportDone      = "done"      // Tệp tải được tới hết hạn.
	ExportFailed    = "failed"    // Hỏng, kèm một reason dưới đây.
	ExportCancelled = "cancelled" // Chủ việc huỷ.

	// MaxExportRows là số sự kiện nhiều nhất của một tệp (Đ4). Thấy nhiều hơn thì việc hỏng,
	// không cắt bớt.
	MaxExportRows = 100_000
	// MaxExportChunk là cỡ lớn nhất của một mảnh nén trong PostgreSQL, đúng ràng buộc của
	// cột export_chunk.data.
	MaxExportChunk = 1 << 20
	// MaxDownloadPart là cỡ lớn nhất của một phần luồng DownloadExport, đã giải nén.
	MaxDownloadPart = 256 << 10
	// ExportTTL là thời gian tệp còn tải được, tính từ lúc việc xong.
	ExportTTL = 24 * time.Hour
	// MaxListedExports là số lượt nhiều nhất của một lần liệt kê.
	MaxListedExports = 100
	// DownloadTimeout là hạn của một lần tải (mục 8.4): 130 MB đi trên đường chậm không
	// kịp hạn ghi chung 60 giây của cổng HTTPS.
	DownloadTimeout = 10 * time.Minute

	// ExportInProgressReason: người gọi còn một lượt chưa xong.
	ExportInProgressReason = "EXPORT_IN_PROGRESS"
	// ExportNotReadyReason: việc chưa xong hoặc không còn tệp để tải.
	ExportNotReadyReason = "EXPORT_NOT_READY"
	// ExportTooLargeReason: khoảng và câu có nhiều hơn MaxExportRows sự kiện.
	ExportTooLargeReason = "EXPORT_TOO_LARGE"
	// ExportFailedReason: lỗi mà thử lại không qua được (câu không dịch được, kho từ chối,
	// dữ liệu hỏng).
	ExportFailedReason = "EXPORT_FAILED"
	// ExportUnavailableReason: việc làm chết bản giữ nó quá nhiều lần.
	ExportUnavailableReason = "EXPORT_UNAVAILABLE"
)
