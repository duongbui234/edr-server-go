package alertmanagementcontract

// Phần hợp đồng của việc xuất cảnh báo ra tệp CEF hoặc STIX 2.1 (06.19 mục 7 và 9.2).

const (
	// AlertExportPath: tuyến REST xuất cảnh báo, chuyển sang ExportAlerts.
	AlertExportPath = AlertsPath + "/export"
	// AlertsExport: hành động phân quyền của AlertExportPath. Chỉ Administrator và
	// SOC Analyst được làm: tệp xuất rời khỏi hệ thống nên không mở cho Read-only.
	AlertsExport = "alerts.export"
	// ExportTooLargeReason: tệp dựng ra quá MaxExportBytes (FAILED_PRECONDITION,
	// HTTP 422). Cũng là mã lý do của dòng kiểm toán cho lần đó.
	ExportTooLargeReason = "EXPORT_TOO_LARGE"

	// CEFFormat và STIXFormat: giá trị trường format của thân yêu cầu REST, cũng
	// là giá trị format trong dòng kiểm toán.
	CEFFormat  = "cef"
	STIXFormat = "stix"

	// CEFContentType và STIXContentType: kiểu nội dung của hai khuôn tệp. CEF cần
	// charset vì tên luật và giá trị đối tượng có thể là tiếng Việt.
	CEFContentType  = "text/plain; charset=utf-8"
	STIXContentType = "application/stix+json;version=2.1"

	// MaxExportBatch: số cảnh báo tối đa của một lần xuất.
	MaxExportBatch = 100
	// MaxExportBytes: cỡ tệp tối đa. 100 cảnh báo, mỗi cảnh báo 100 Máy, vẫn
	// nằm dưới mức này ở trường hợp thường.
	MaxExportBytes = 8 << 20
	// MaxExportMessage: trần một message gRPC của riêng ExportAlerts, đặt ở cả hai
	// đầu. Mặc định 4 MiB của gRPC sẽ cắt trước MaxExportBytes với mã lỗi khó hiểu.
	MaxExportMessage = 9 << 20
	// MaxExportBody: cỡ thân yêu cầu REST tối đa. 100 ID dài 64 ký tự đã hơn
	// 6 KiB, sát mức 8 KiB chung của API Gateway.
	MaxExportBody = 32 << 10
)
