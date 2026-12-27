// Package integrationservicecontract giữ tuyến REST, hành động phân quyền và mã lỗi
// mà API Gateway, Identity & Access và Integration Service cùng dùng (06.22 mục 9
// và 10).
package integrationservicecontract

import integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"

const (
	// IntegrationsPath: tuyến REST đọc tình trạng các kết nối ra ngoài, chuyển sang
	// GetOverview. Phản hồi không có địa chỉ hay cấu hình.
	IntegrationsPath = "/api/v1/integrations"

	// IntegrationsRead: hành động phân quyền của IntegrationsPath. Cả ba vai trò được
	// làm; không theo phạm vi nhóm vì một đích SIEM nhận mọi cảnh báo.
	IntegrationsRead = "integrations.read"
	// IntegrationsWrite: hành động phân quyền của việc xem, sửa cấu hình, gửi bản thử,
	// gửi lại và huỷ gửi lại. Chỉ Administrator.
	IntegrationsWrite = "integrations.write"
	// EmailRulesWrite: hành động phân quyền của quy tắc gửi email (Đợt 2). Chỉ
	// Administrator. Khai sẵn để bảng quyền của Identity & Access đủ ngay từ đầu.
	EmailRulesWrite = "email_rules.write"

	// Domain: domain của ErrorInfo trong lỗi Integration Service trả API Gateway.
	Domain = "integration-service.edr"
)

// stateNames là tên tình trạng SIEM ở REST; trang Tích hợp của Console rẽ nhánh theo
// đúng các chuỗi này.
var stateNames = map[integrationv1.ConnectionState]string{
	integrationv1.ConnectionState_CONNECTION_STATE_NOT_CONFIGURED:  "not_configured",  // Chưa khai.
	integrationv1.ConnectionState_CONNECTION_STATE_DISABLED:        "disabled",        // Đang tắt.
	integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED:       "connected",       // Đang gửi.
	integrationv1.ConnectionState_CONNECTION_STATE_RECONNECTING:    "reconnecting",    // Bật nhưng chưa nối được.
	integrationv1.ConnectionState_CONNECTION_STATE_SECRET_REQUIRED: "secret_required", // Phải nạp lại chứng chỉ và khoá.
}

// StateName đổi tình trạng sang tên ở REST. Trả chuỗi rỗng khi giá trị là
// UNSPECIFIED hoặc ngoài enum.
func StateName(state integrationv1.ConnectionState) string { return stateNames[state] }
