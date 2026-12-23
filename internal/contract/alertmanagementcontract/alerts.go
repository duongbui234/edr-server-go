// Package alertmanagementcontract giữ tuyến REST, hành động phân quyền, mã lỗi,
// giới hạn và tên giá trị mà API Gateway, Identity & Access và Alert Management
// cùng dùng (06.19 mục 9). Hợp đồng của topic alert nằm ở alertcontract.
package alertmanagementcontract

import (
	"strings"
	"time"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
)

const (
	// AlertsPath: tuyến REST đọc danh sách cảnh báo, chuyển sang ListAlerts.
	AlertsPath = "/api/v1/alerts"
	// AlertPath: tuyến REST đọc hồ sơ một cảnh báo, chuyển sang GetAlert.
	AlertPath = AlertsPath + "/{alert_id}"
	// AlertEventsPath: tuyến REST đọc nội dung các sự kiện mẫu của một cảnh báo.
	// Đòi quyền đọc sự kiện.
	AlertEventsPath = AlertPath + "/events"
	// AlertMatchesPath: tuyến REST đọc mọi sự kiện của một cảnh báo, 50 dòng một
	// trang. Đòi quyền đọc sự kiện.
	AlertMatchesPath = AlertPath + "/matches"
	// AlertsRead: hành động phân quyền của hai tuyến đọc. Cả ba vai trò được làm;
	// phạm vi nhóm do Alert Management áp.
	AlertsRead = "alerts.read"

	// Domain: domain của ErrorInfo trong lỗi Alert Management trả API Gateway.
	Domain = "alert-management.edr"
	// NotFoundReason: cảnh báo không có, đã xoá theo hạn hoặc ngoài phạm vi
	// (NOT_FOUND, HTTP 404). Ba trường hợp dùng chung một mã để người ngoài phạm vi
	// không dò được cảnh báo nào có thật.
	NotFoundReason = "ALERT_NOT_FOUND"
	// PageLimitReason: cỡ trang vượt MaxPage (INVALID_ARGUMENT, HTTP 400).
	PageLimitReason = "ALERT_PAGE_LIMIT"
	// TimeoutReason: câu đọc vượt QueryTimeout (DEADLINE_EXCEEDED, HTTP 503).
	TimeoutReason = "ALERT_QUERY_TIMEOUT"

	// QueryTimeout: hạn của mỗi câu đọc PostgreSQL (06.19 mục 6.2), để một lượt tìm
	// chậm không giữ kết nối của việc nhận cảnh báo.
	QueryTimeout = 5 * time.Second
	// DefaultPage: cỡ trang khi yêu cầu không ghi limit.
	DefaultPage = 50
	// MaxPage: cỡ trang lớn nhất, bằng số cảnh báo tối đa của một lần đổi trạng thái.
	MaxPage = 100
	// MaxAgents: số bản cài tối đa trong hồ sơ một cảnh báo.
	MaxAgents = 1000
	// MaxPulses: số bản tin gần nhất trả về để vẽ nhịp xuất hiện.
	MaxPulses = 200
	// MinQuery, MaxQuery: số ký tự ít nhất và nhiều nhất của chuỗi tìm (06.19 mục
	// 6.2). Một ký tự khớp gần hết kho; chuỗi quá dài chỉ làm câu đọc nặng thêm.
	MinQuery = 2
	MaxQuery = 200
)

// Trạng thái của một cảnh báo (06.19 mục 5.1): giá trị của cột alert.status, cũng là
// tên ở REST.
const (
	StatusNew           = "new"            // Chưa ai nhận.
	StatusInProgress    = "in_progress"    // Đang có người xử lý.
	StatusResolved      = "resolved"       // Đã xử lý.
	StatusFalsePositive = "false_positive" // Cảnh báo sai; đổi sang giá trị này phải kèm lý do.
)

// Open cho biết cảnh báo ở trạng thái status còn chưa đóng: Mới hoặc Đang xử lý.
// Chỉ mục alert_open của PostgreSQL mang đúng điều kiện này. Tên lạ trả false.
func Open(status string) bool { return status == StatusNew || status == StatusInProgress }

// Tên giá trị dùng ở cột database và ở REST. Hai bên cùng tên nên chỉ có một bảng.
var (
	statusByName = map[string]alertsv1.AlertStatus{
		StatusNew:           alertsv1.AlertStatus_ALERT_STATUS_NEW,
		StatusInProgress:    alertsv1.AlertStatus_ALERT_STATUS_IN_PROGRESS,
		StatusResolved:      alertsv1.AlertStatus_ALERT_STATUS_RESOLVED,
		StatusFalsePositive: alertsv1.AlertStatus_ALERT_STATUS_FALSE_POSITIVE,
	}
	sourceByName = map[string]alertsv1.AlertSource{
		"rule":     alertsv1.AlertSource_ALERT_SOURCE_RULE,
		"ioc":      alertsv1.AlertSource_ALERT_SOURCE_IOC,
		"endpoint": alertsv1.AlertSource_ALERT_SOURCE_ENDPOINT,
		"system":   alertsv1.AlertSource_ALERT_SOURCE_SYSTEM,
	}
	statusNames = invert(statusByName) // Chiều ngược lại của statusByName.
	sourceNames = invert(sourceByName) // Chiều ngược lại của sourceByName.
)

// invert đổi bảng tên → giá trị thành bảng giá trị → tên.
func invert[V comparable](byName map[string]V) map[V]string {
	names := make(map[V]string, len(byName))
	for name, value := range byName {
		names[value] = name
	}
	return names
}

// ParseStatus đổi tên trạng thái từ REST hoặc cột alert.status sang enum. Trả
// ALERT_STATUS_UNSPECIFIED khi tên lạ; bên gọi phải từ chối giá trị đó.
func ParseStatus(name string) alertsv1.AlertStatus { return statusByName[name] }

// StatusName đổi trạng thái sang tên ở REST và database. Trả chuỗi rỗng khi giá
// trị là UNSPECIFIED hoặc ngoài enum.
func StatusName(status alertsv1.AlertStatus) string { return statusNames[status] }

// ParseSource đổi giá trị cột alert.source sang enum, UNSPECIFIED khi tên lạ.
func ParseSource(name string) alertsv1.AlertSource { return sourceByName[name] }

// SourceName đổi nơi phát hiện sang tên ở REST, rỗng khi giá trị lạ.
func SourceName(source alertsv1.AlertSource) string { return sourceNames[source] }

// ValidAlertID kiểm ID từ đường dẫn, RPC hoặc cursor: đúng 64 ký tự hex thường,
// là cách viết của alertcontract.AlertID.
func ValidAlertID(id string) bool {
	return len(id) == 64 && !strings.ContainsFunc(id, func(r rune) bool {
		return (r < '0' || r > '9') && (r < 'a' || r > 'f')
	})
}
