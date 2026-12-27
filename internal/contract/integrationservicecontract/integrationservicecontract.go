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

	// SIEMPath: tuyến REST đọc (GET) và lưu (PUT) cấu hình đích SIEM. Chỉ Administrator.
	SIEMPath = IntegrationsPath + "/siem"
	// SIEMTestPath: tuyến REST gửi một bản thử (POST) bằng cấu hình đã lưu.
	SIEMTestPath = SIEMPath + "/test"

	// MaxPEM: trần của mỗi ô PEM (CA, chứng chỉ, khoá) khi lưu, tính bằng byte.
	MaxPEM = 64 << 10
	// MaxSIEMBody: trần thân PUT SIEMPath ở API Gateway, đủ cho ba ô PEM sau khi mã
	// hoá JSON. Trần chung của Gateway (8 KiB) quá nhỏ cho một chuỗi chứng chỉ.
	MaxSIEMBody = 256 << 10
)

// Reason của ErrorInfo trong lỗi Integration Service trả API Gateway.
const (
	ReasonValidationFailed  = "VALIDATION_FAILED"   // Có trường sai; kèm google.rpc.BadRequest.
	ReasonVersionConflict   = "VERSION_CONFLICT"    // Người khác đã lưu sau bản người gọi đang sửa.
	ReasonSIEMNotConfigured = "SIEM_NOT_CONFIGURED" // Gửi bản thử khi chưa khai đích.
)

// Mã lỗi của từng trường trong VALIDATION_FAILED. Trang Tích hợp đổi mỗi mã thành một
// câu tiếng Việt đặt ngay tại ô sai.
const (
	FieldRequired        = "REQUIRED"            // Ô bắt buộc đang trống.
	FieldInvalid         = "INVALID"             // Giá trị sai khuôn.
	FieldOutOfRange      = "OUT_OF_RANGE"        // Số ngoài miền.
	FieldTooLarge        = "TOO_LARGE"           // PEM dài quá MaxPEM.
	FieldNotCertificate  = "NOT_CERTIFICATE"     // Ô chứng chỉ hoặc ô CA có thứ khác khối CERTIFICATE (dán nhầm khoá, chữ thừa).
	FieldNotCA           = "NOT_CA"              // Ô CA không có chứng chỉ CA nào.
	FieldNotPrivateKey   = "NOT_PRIVATE_KEY"     // Ô khoá không đúng một khối khoá riêng.
	FieldKeyEncrypted    = "KEY_ENCRYPTED"       // Khoá riêng còn đặt mật khẩu.
	FieldKeyMismatch     = "KEY_MISMATCH"        // Khoá không khớp chứng chỉ.
	FieldCertExpired     = "CERTIFICATE_EXPIRED" // Chứng chỉ phía EDR hết hạn hoặc chưa tới hạn.
	FieldSecretRequired  = "SECRET_REQUIRED"     // Đổi đích mà giữ khoá cũ: phải nạp lại (06.22 Đ1).
	FieldNotSupportedYet = "NOT_SUPPORTED"       // Bản này chưa làm được việc trường đó yêu cầu.
)

// Mã lỗi của một lần nối ra ngoài (06.22 mục 4.3). Đi trong TestSiemResponse và trong
// tình trạng; Console đổi thành câu tiếng Việt. Không bao giờ kèm chuỗi lỗi gốc: nó
// có thể chứa địa chỉ hay tên trong chứng chỉ.
const (
	CodeDNSFailed             = "DNS_FAILED"
	CodeAddressBlocked        = "ADDRESS_BLOCKED"
	CodePolicyUnready         = "POLICY_UNREADY"
	CodeConnectFailed         = "CONNECT_FAILED"
	CodeTLSUnknownCA          = "TLS_UNKNOWN_CA"
	CodeTLSHostnameMismatch   = "TLS_HOSTNAME_MISMATCH"
	CodeTLSCertExpired        = "TLS_CERT_EXPIRED"
	CodeTLSCertInvalid        = "TLS_CERT_INVALID"
	CodeTLSClientCertRequired = "TLS_CLIENT_CERT_REQUIRED"
	CodeTLSClientCertRejected = "TLS_CLIENT_CERT_REJECTED"
	CodeTLSHandshakeFailed    = "TLS_HANDSHAKE_FAILED"
	CodeConnectionLost        = "CONNECTION_LOST"
	CodePeerNotClosing        = "PEER_NOT_CLOSING"
	CodeSecretUnreadable      = "SECRET_UNREADABLE" // #nosec G101 -- tên một mã lỗi, không phải bí mật.
)

// Hành động ghi kiểm toán của Integration Service (06.22 mục 10).
const (
	ActionSIEMSave       = "integration.siem.save"        // Lưu cấu hình SIEM.
	ActionSIEMTest       = "integration.siem.test"        // Ý định gửi bản thử, ghi trước khi nối.
	ActionSIEMTestResult = "integration.siem.test_result" // Kết quả của bản thử.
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
