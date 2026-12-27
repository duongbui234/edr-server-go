package alertmanagementcontract

// Phần hợp đồng của việc đổi trạng thái và đếm cảnh báo (06.19 mục 5 và 9.2).

const (
	// AlertStatusPath: tuyến REST đổi trạng thái một hoặc nhiều cảnh báo, chuyển
	// sang SetAlertStatus. Đổi một hay nhiều đi cùng một tuyến.
	AlertStatusPath = AlertsPath + "/status"
	// AlertSummaryPath: tuyến REST đếm cảnh báo, chuyển sang CountAlerts.
	AlertSummaryPath = AlertsPath + "/summary"
	// AlertsWrite: hành động phân quyền của AlertStatusPath. Chỉ Administrator và
	// SOC Analyst được làm.
	AlertsWrite = "alerts.write"

	// ChangedReason: cảnh báo đã được người khác đổi trạng thái từ lúc người dùng
	// xem (status_seq khác).
	ChangedReason = "ALERT_CHANGED"
	// TransitionReason: bước chuyển không có trong bảng của 06.19 mục 5.1.
	TransitionReason = "ALERT_TRANSITION_INVALID"
	// ViewOnlyReason: cảnh báo toàn cục (tình trạng phát hiện, kết nối SIEM) mà người bị
	// giới hạn nhóm xem được nhưng không đổi trạng thái được (06.19 mục 6.1).
	ViewOnlyReason = "ALERT_VIEW_ONLY"
	// ReasonRequiredReason: chuyển sang Cảnh báo sai mà lý do rỗng
	// (INVALID_ARGUMENT, HTTP 400).
	ReasonRequiredReason = "ALERT_REASON_REQUIRED"
	// NotUpdatedCode: mã của phản hồi REST 409 khi có cảnh báo không đổi được, và
	// mã lý do của dòng kiểm toán cho lần đó.
	NotUpdatedCode = "ALERTS_NOT_UPDATED"

	// MaxStatusBatch: số cảnh báo tối đa của một lần đổi trạng thái.
	MaxStatusBatch = 100
	// MaxReason: số ký tự tối đa của lý do, bằng ràng buộc của bảng lịch sử.
	MaxReason = 500
	// MaxStatusBody: cỡ thân yêu cầu REST tối đa. 100 cảnh báo chưa kể lý do đã
	// hơn 9 KiB, vượt mức 8 KiB chung của API Gateway.
	MaxStatusBody = 32 << 10
	// MaxHistory: số lần đổi trạng thái gần nhất trả về trong hồ sơ, để một cảnh
	// báo bị mở rồi đóng nhiều lần không làm phản hồi phình vô hạn.
	MaxHistory = 200
)
