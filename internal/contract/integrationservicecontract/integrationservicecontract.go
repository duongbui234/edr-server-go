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
	// SIEMResendsPath: tuyến REST tạo một lần gửi lại (POST), theo khoảng giờ hoặc theo một
	// khoảng chưa gửi.
	SIEMResendsPath = SIEMPath + "/resends"
	// SIEMResendID là tên biến đường dẫn mang ID lần gửi lại.
	SIEMResendID = "resend_id"
	// SIEMResendCancelPath: tuyến REST huỷ lần gửi lại đang chạy (POST).
	SIEMResendCancelPath = SIEMResendsPath + "/{" + SIEMResendID + "}/cancel"

	// MaxPEM: trần của mỗi ô PEM (CA, chứng chỉ, khoá) khi lưu, tính bằng byte.
	MaxPEM = 64 << 10
	// MaxSIEMBody: trần thân PUT SIEMPath ở API Gateway, đủ cho ba ô PEM sau khi mã
	// hoá JSON. Trần chung của Gateway (8 KiB) quá nhỏ cho một chuỗi chứng chỉ.
	MaxSIEMBody = 256 << 10

	// SMTPPath: tuyến REST đọc (GET) và lưu (PUT) cấu hình máy chủ email. Chỉ Administrator
	// có phạm vi toàn bộ nhóm (06.22 mục 26).
	SMTPPath = IntegrationsPath + "/smtp"
	// SMTPTestPath: tuyến REST gửi một thư thử (POST) bằng cấu hình đã lưu.
	SMTPTestPath = SMTPPath + "/test"
	// MaxSMTPBody: trần thân PUT SMTPPath ở API Gateway, đủ cho một ô CA tối đa MaxPEM sau
	// khi mã hoá JSON.
	MaxSMTPBody = 128 << 10
	// MaxSMTPPassword: trần mật khẩu SMTP, tính bằng byte. Lệnh AUTH tối đa 12.288 byte
	// (RFC 4954), nên trần này còn đủ chỗ cho tên đăng nhập và mã base64.
	MaxSMTPPassword = 1024

	// EmailHistoryPath: gốc các tuyến lịch sử gửi email (06.22 mục 25.3). Mọi tuyến dưới nó đòi
	// EmailRulesWrite và phạm vi toàn bộ nhóm, vì dữ liệu là địa chỉ người nhận của mọi nhóm.
	EmailHistoryPath = "/api/v1/email-history"
	// EmailHistorySearchPath: tuyến tìm lịch sử. Là POST để địa chỉ người nhận không nằm trong
	// URL và log truy cập.
	EmailHistorySearchPath = EmailHistoryPath + "/search"
	// EmailHistoryEntryID là tên biến đường dẫn mang mã một dòng lịch sử.
	EmailHistoryEntryID = "entry_id"
	// EmailHistoryItemPath: tuyến đọc (GET) một dòng kèm các cảnh báo của nó.
	EmailHistoryItemPath = EmailHistoryPath + "/{" + EmailHistoryEntryID + "}"
	// EmailRuleHealthPath: tuyến đọc (GET) tình trạng gửi 24 giờ qua của từng quy tắc.
	EmailRuleHealthPath = EmailHistoryPath + "/rule-health"
	// DefaultEmailHistoryPage và MaxEmailHistoryPage: số dòng đã kết thúc của một trang lịch sử
	// khi người gọi không nói, và nhiều nhất.
	DefaultEmailHistoryPage = 50
	MaxEmailHistoryPage     = 100

	// IocSourcesPath: tuyến REST đọc (GET) cấu hình các nguồn IoC và khai nguồn mới (POST).
	// Cả hai chỉ cho Administrator có phạm vi toàn bộ nhóm (06.22 mục 41.3, 42).
	IocSourcesPath = IntegrationsPath + "/ioc-sources"
	// IocSourceID là tên biến đường dẫn mang ID nguồn.
	IocSourceID = "source_id"
	// IocSourcePath: tuyến REST sửa (PUT) và xoá (DELETE) một nguồn.
	IocSourcePath = IocSourcesPath + "/{" + IocSourceID + "}"
	// IocSourceTestPath: tuyến REST kéo thử (POST) bằng cấu hình đã lưu.
	IocSourceTestPath = IocSourcePath + "/test"
	// IocSourceEnablePath và IocSourceDisablePath: tuyến REST bật và tắt nguồn (POST).
	IocSourceEnablePath  = IocSourcePath + "/enable"
	IocSourceDisablePath = IocSourcePath + "/disable"
	// IocSourcePullPath: tuyến REST áp hoặc bỏ bản kéo đang chờ xác nhận (POST).
	IocSourcePullPath = IocSourcePath + "/pull"
	// MaxIocSourceBody: trần thân POST và PUT của nguồn IoC ở API Gateway, đủ cho một ô CA
	// tối đa MaxPEM sau khi mã hoá JSON.
	MaxIocSourceBody = 128 << 10
	// MaxIocSourceSecret: trần mật khẩu hay token của một nguồn, tính bằng byte. Token dạng
	// JWT dài vài KiB; header dài hơn 8 KiB thì nhiều server web từ chối.
	MaxIocSourceSecret = 4096
	// MaxIocSources: số nguồn IoC tối đa (Đ48).
	MaxIocSources = 20
)

// Reason của ErrorInfo trong lỗi Integration Service trả API Gateway.
const (
	ReasonValidationFailed  = "VALIDATION_FAILED"       // Có trường sai; kèm google.rpc.BadRequest.
	ReasonVersionConflict   = "VERSION_CONFLICT"        // Người khác đã lưu sau bản người gọi đang sửa.
	ReasonSIEMNotConfigured = "SIEM_NOT_CONFIGURED"     // Gửi bản thử khi chưa khai đích.
	ReasonSIEMDisabled      = "SIEM_DISABLED"           // Gửi lại khi SIEM đang tắt hoặc chưa khai.
	ReasonResendRunning     = "SIEM_RESEND_RUNNING"     // Đang có một lần gửi lại: mỗi lúc một lần.
	ReasonResendNotRunning  = "SIEM_RESEND_NOT_RUNNING" // Huỷ một lần đã kết thúc.
	ReasonResendNotFound    = "SIEM_RESEND_NOT_FOUND"   // Không có lần gửi lại mang ID đó.
	ReasonSMTPNotConfigured = "SMTP_NOT_CONFIGURED"     // Gửi thư thử khi chưa khai máy chủ email.
	ReasonEmailNotFound     = "EMAIL_HISTORY_NOT_FOUND" // Không có dòng lịch sử gửi mang mã đó, hay đã bị dọn.
	// ReasonConsoleOriginRequired: bật gửi email khi dịch vụ không biết địa chỉ Web Console
	// (EDR_API_GATEWAY_ORIGIN), nên thư sẽ không dựng được liên kết.
	ReasonConsoleOriginRequired = "CONSOLE_ORIGIN_REQUIRED"

	ReasonIocSourceNotFound  = "IOC_SOURCE_NOT_FOUND"  // Không có nguồn mang ID đó.
	ReasonIocSourceNameTaken = "IOC_SOURCE_NAME_TAKEN" // Tên đã dùng cho nguồn khác.
	ReasonIocSourceLimit     = "IOC_SOURCE_LIMIT"      // Đã đủ MaxIocSources nguồn.
	ReasonIocSourceNotTested = "IOC_SOURCE_NOT_TESTED" // Bật nguồn chưa kéo thử được ở URL hiện tại.
	ReasonIocSourceBusy      = "SOURCE_BUSY"           // Nguồn đang có một lượt chạy giữ.
	ReasonIocPullChanged     = "PULL_CHANGED"          // Bản kéo đang chờ không còn như người bấm đang thấy.
)

// Mã lỗi của từng trường trong VALIDATION_FAILED. Trang Tích hợp đổi mỗi mã thành một
// câu tiếng Việt đặt ngay tại ô sai.
const (
	FieldRequired       = "REQUIRED"            // Ô bắt buộc đang trống.
	FieldInvalid        = "INVALID"             // Giá trị sai khuôn.
	FieldOutOfRange     = "OUT_OF_RANGE"        // Số ngoài miền.
	FieldTooLarge       = "TOO_LARGE"           // PEM dài quá MaxPEM.
	FieldNotCertificate = "NOT_CERTIFICATE"     // Ô chứng chỉ hoặc ô CA có thứ khác khối CERTIFICATE (dán nhầm khoá, chữ thừa).
	FieldNotCA          = "NOT_CA"              // Ô CA không có chứng chỉ CA nào.
	FieldNotPrivateKey  = "NOT_PRIVATE_KEY"     // Ô khoá không đúng một khối khoá riêng.
	FieldKeyEncrypted   = "KEY_ENCRYPTED"       // Khoá riêng còn đặt mật khẩu.
	FieldKeyMismatch    = "KEY_MISMATCH"        // Khoá không khớp chứng chỉ.
	FieldCertExpired    = "CERTIFICATE_EXPIRED" // Chứng chỉ phía EDR hết hạn hoặc chưa tới hạn.
	FieldSecretRequired = "SECRET_REQUIRED"     // Đổi đích mà giữ khoá cũ: phải nạp lại (06.22 Đ1).
	FieldAddressBlocked = "ADDRESS_BLOCKED"     // Địa chỉ của nguồn IoC trỏ vào dải bị chặn.
)

// Trạng thái của một lần gửi lại, ở gRPC và REST (06.22 mục 6.4).
const (
	ResendRunning   = "running"   // Đang gửi, hoặc đang chờ nối lại.
	ResendDone      = "done"      // Mọi dòng của nó đã ghi lên một kết nối đóng sạch.
	ResendCancelled = "cancelled" // Bị huỷ, hoặc dừng vì SIEM tắt hay đổi đích.
	ResendFailed    = "failed"    // Topic không còn đủ bản cần gửi.
)

// Mã vì sao một lần gửi lại dừng trước khi xong. Khi đang thử lại, error_code mang mã lỗi
// kết nối bên dưới.
const (
	CodeSIEMDisabled       = "SIEM_DISABLED"       // Người dùng tắt SIEM.
	CodeDestinationChanged = "DESTINATION_CHANGED" // Người dùng đổi đích hay chứng chỉ.
	CodeRangeExpired       = "RANGE_EXPIRED"       // Topic đã xoá một phần khoảng cần gửi.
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
	// Hai mã do vòng theo dõi ghi (mục 8): kết nối có thể vẫn mở mà cảnh báo không tới SIEM.
	CodeTopicUnreadable = "TOPIC_UNREADABLE" // Không đọc được topic cảnh báo, hoặc bản ghi đang chờ bị hỏng.
	CodeSenderStalled   = "SENDER_STALLED"   // Luồng gửi không ghi nhịp, hoặc còn bản chờ mà không tiến.
)

// Mã lỗi của một phiên SMTP (06.22 mục 21.2), thêm vào các mã nối ở trên. Đi trong
// TestSmtpResponse, trong tình trạng và lịch sử gửi; Console đổi thành câu tiếng Việt. Không
// bao giờ kèm câu trả lời của máy chủ thư: nó thường chứa địa chỉ và IP.
const (
	CodeSTARTTLSUnavailable = "STARTTLS_UNAVAILABLE" // Chế độ STARTTLS mà máy chủ không nhận lệnh đó: không gửi rõ.
	CodeSMTPGreetingFailed  = "SMTP_GREETING_FAILED" // Lời chào hay EHLO không phải 2xx.
	CodeAuthUnsupported     = "AUTH_UNSUPPORTED"     // Máy chủ không nhận PLAIN lẫn LOGIN.
	CodeAuthFailed          = "AUTH_FAILED"          // #nosec G101 -- tên một mã lỗi; máy chủ từ chối tên hay mật khẩu.
	CodeSenderRejected      = "SENDER_REJECTED"      // MAIL FROM bị từ chối.
	CodeSMTPTemporary       = "SMTP_TEMPORARY"       // Máy chủ chưa nhận, thử lại được.
	CodeRelayDenied         = "RELAY_DENIED"         // 5.7.x: máy chủ không cho gửi tới người nhận này.
	CodeRecipientRejected   = "RECIPIENT_REJECTED"   // Người nhận bị từ chối hẳn.
	CodeMessageRejected     = "MESSAGE_REJECTED"     // Nội dung thư bị từ chối hẳn.
)

// Mã ngoài phiên SMTP (06.22 mục 21.2): vì sao một mục email kết thúc mà không được gửi, hay
// (STORE_REJECTED) vì sao một cặp quy tắc và người nhận đang nghỉ. Đi trong lịch sử gửi.
const (
	CodeExpired          = "EXPIRED"           // Chờ quá 24 giờ.
	CodeDeliveryUnknown  = "DELIVERY_UNKNOWN"  // Ba lượt không rõ máy chủ đã nhận chưa.
	CodeAlertClosed      = "ALERT_CLOSED"      // Cảnh báo đã đóng trước khi thư gom đi.
	CodeRecipientRemoved = "RECIPIENT_REMOVED" // Người nhận đã bị gỡ khỏi quy tắc.
	CodeStoreRejected    = "STORE_REJECTED"    // Kho từ chối ghi cặp này.
)

// Mã lỗi của một lượt đọc nguồn IoC (06.22 mục 37.5), thêm vào các mã nối ở trên. Đi trong
// TestIocSourceResponse và trong tình trạng nguồn; Console đổi thành câu tiếng Việt. Không bao
// giờ kèm thân phản hồi của server TAXII: nó do bên ngoài viết.
const (
	CodeSecretRequired          = "SECRET_REQUIRED"            // #nosec G101 -- tên một mã lỗi; không mở được mật khẩu hay token đã lưu.
	CodeTAXIIAuthFailed         = "TAXII_AUTH_FAILED"          // 401: sai tài khoản hoặc token.
	CodeTAXIIForbidden          = "TAXII_FORBIDDEN"            // 403, hoặc collection có can_read = false.
	CodeTAXIICollectionNotFound = "TAXII_COLLECTION_NOT_FOUND" // 404 ở URL collection.
	CodeTAXIINotSupported       = "TAXII_NOT_SUPPORTED"        // 406, sai Content-Type, JSON hay HTTP không đúng khuôn.
	CodeTAXIIRedirect           = "TAXII_REDIRECT"             // 3xx: không theo chuyển hướng nào (Đ41).
	CodeTAXIIRateLimited        = "TAXII_RATE_LIMITED"         // 429: server yêu cầu giãn.
	CodeTAXIIServerError        = "TAXII_SERVER_ERROR"         // 5xx và các mã 4xx khác.
	CodeTAXIITooLarge           = "TAXII_TOO_LARGE"            // Vượt trần byte hay trần số chỉ dấu, giá trị (mục 37.4).
	CodeTAXIIPagination         = "TAXII_PAGINATION"           // Phân trang không kết thúc hay không tiến.
	CodeTAXIITimeout            = "TAXII_TIMEOUT"              // Một yêu cầu hay cả lượt quá hạn.
	// Mã của bước giao cho Detection engine, chỉ vòng kéo ghi.
	CodeDetectionUnavailable = "DETECTION_UNAVAILABLE" // Không giao được: dừng, chậm, hay bản cũ chưa có RPC.
	CodeDetectionRejected    = "DETECTION_REJECTED"    // INVALID_ARGUMENT: lỗi phần mềm ở một trong hai phía.
	CodeIocListNameTaken     = "IOC_LIST_NAME_TAKEN"   // Đã có danh sách IoC khác mang tên nguồn.
	CodeIocSourceDeleted     = "IOC_SOURCE_DELETED"    // Detection engine nhớ nguồn này đã bị xoá.
)

// Cách lên TLS của máy chủ email ở REST và trong kho (cột smtp_config.tls_mode). Không có
// lựa chọn gửi không mã hoá.
const (
	TLSImplicit = "implicit" // TLS ngay từ byte đầu, thường cổng 465.
	TLSStartTLS = "starttls" // Nối rõ rồi bắt buộc STARTTLS, thường cổng 587 hay 25.
)

// Hành động ghi kiểm toán của Integration Service (06.22 mục 10).
const (
	ActionSIEMSave       = "integration.siem.save"        // Lưu cấu hình SIEM.
	ActionSIEMTest       = "integration.siem.test"        // Ý định gửi bản thử, ghi trước khi nối.
	ActionSIEMTestResult = "integration.siem.test_result" // Kết quả của bản thử.
	// ActionSIEMResend ghi cùng giao dịch tạo lần gửi lại, một bản ghi mỗi lần.
	ActionSIEMResend       = "integration.siem.resend"
	ActionSIEMResendCancel = "integration.siem.resend_cancel" // Huỷ một lần gửi lại.
	ActionSMTPSave         = "integration.smtp.save"          // Lưu cấu hình máy chủ email.
	ActionSMTPTest         = "integration.smtp.test"          // Ý định gửi thư thử, ghi trước khi nối.
	ActionSMTPTestResult   = "integration.smtp.test_result"   // Kết quả của thư thử.
	// Ba hành động dưới chỉ ghi khi bị từ chối: đọc thành công không kiểm toán.
	ActionEmailHistorySearch = "integration.email_history.search"      // Tìm lịch sử gửi.
	ActionEmailHistoryGet    = "integration.email_history.get"         // Mở một dòng.
	ActionEmailRuleHealth    = "integration.email_history.rule_health" // Xem tình trạng theo quy tắc.
	// Việc trên nguồn IoC, object_type "ioc_source" (06.22 mục 42). Kéo thử ghi kết quả.
	ActionIocSourceCreate  = "ioc_source.create"  // Khai nguồn mới.
	ActionIocSourceUpdate  = "ioc_source.update"  // Sửa cấu hình.
	ActionIocSourceTest    = "ioc_source.test"    // Kéo thử.
	ActionIocSourceEnable  = "ioc_source.enable"  // Bật.
	ActionIocSourceDisable = "ioc_source.disable" // Tắt.
	ActionIocSourceDelete  = "ioc_source.delete"  // Xoá nguồn cùng danh sách của nó.
	// Quyết định về bản kéo đang chờ xác nhận (06.22 mục 39.5).
	ActionIocSourcePullAccept  = "ioc_source.pull_accept"  // Áp bản kéo: gỡ những IoC nguồn không còn.
	ActionIocSourcePullDiscard = "ioc_source.pull_discard" // Bỏ bản kéo: giữ danh sách cũ.
)

// Cách đăng nhập server TAXII ở REST và trong kho (cột ioc_source.auth_kind).
const (
	IocAuthNone   = "none"   // Không đăng nhập.
	IocAuthBasic  = "basic"  // Header Basic: tên và mật khẩu.
	IocAuthBearer = "bearer" // Header Bearer: token.
)

// iocAuthNames nối enum của gRPC với tên ở REST và trong kho.
var iocAuthNames = map[integrationv1.IocAuthKind]string{
	integrationv1.IocAuthKind_IOC_AUTH_KIND_NONE:   IocAuthNone,
	integrationv1.IocAuthKind_IOC_AUTH_KIND_BASIC:  IocAuthBasic,
	integrationv1.IocAuthKind_IOC_AUTH_KIND_BEARER: IocAuthBearer,
}

// IocAuthName đổi cách đăng nhập ở gRPC sang tên; rỗng khi UNSPECIFIED hay ngoài enum.
func IocAuthName(kind integrationv1.IocAuthKind) string { return iocAuthNames[kind] }

// IocAuthOf là phép ngược của IocAuthName; tên lạ trả UNSPECIFIED, là giá trị mà Integration
// Service từ chối.
func IocAuthOf(name string) integrationv1.IocAuthKind {
	for kind, known := range iocAuthNames {
		if known == name {
			return kind
		}
	}
	return integrationv1.IocAuthKind_IOC_AUTH_KIND_UNSPECIFIED
}

// iocStateNames là tên trạng thái nguồn IoC ở REST (06.22 mục 38.1); trang Tích hợp rẽ nhánh
// theo đúng các chuỗi này.
var iocStateNames = map[integrationv1.IocSourceState]string{
	integrationv1.IocSourceState_IOC_SOURCE_STATE_DECLARED: "declared", // Vừa khai, chưa kéo thử.
	integrationv1.IocSourceState_IOC_SOURCE_STATE_TESTED:   "tested",   // Đã kéo thử, chưa bật.
	integrationv1.IocSourceState_IOC_SOURCE_STATE_ENABLED:  "enabled",  // Đang bật.
	integrationv1.IocSourceState_IOC_SOURCE_STATE_DISABLED: "disabled", // Đang tắt.
}

// IocStateName đổi trạng thái nguồn sang tên ở REST; rỗng khi UNSPECIFIED hay ngoài enum.
func IocStateName(state integrationv1.IocSourceState) string { return iocStateNames[state] }

// Tên kết quả của một dòng lịch sử ở REST và trong kho (06.22 Đ27). Trang Lịch sử email rẽ
// nhánh theo đúng các chuỗi này.
const (
	ResultWaiting           = "waiting"            // Đang chờ gửi.
	ResultSent              = "sent"               // Máy chủ thư đã nhận.
	ResultPossiblyDuplicate = "possibly_duplicate" // Đã gửi, có thể người nhận thấy hai bản.
	ResultFailed            = "failed"             // Không gửi được; lý do ở mã lỗi.
	ResultTooOld            = "too_old"            // Bỏ vì cảnh báo quá cũ lúc tới nơi.
	ResultClosed            = "closed"             // Bỏ vì cảnh báo đã đóng.
	ResultRemoved           = "removed"            // Người nhận đã bị gỡ khỏi quy tắc.
)

// resultNames nối enum của gRPC với tên ở REST.
var resultNames = map[integrationv1.EmailResult]string{
	integrationv1.EmailResult_EMAIL_RESULT_WAITING:            ResultWaiting,
	integrationv1.EmailResult_EMAIL_RESULT_SENT:               ResultSent,
	integrationv1.EmailResult_EMAIL_RESULT_POSSIBLY_DUPLICATE: ResultPossiblyDuplicate,
	integrationv1.EmailResult_EMAIL_RESULT_FAILED:             ResultFailed,
	integrationv1.EmailResult_EMAIL_RESULT_TOO_OLD:            ResultTooOld,
	integrationv1.EmailResult_EMAIL_RESULT_CLOSED:             ResultClosed,
	integrationv1.EmailResult_EMAIL_RESULT_REMOVED:            ResultRemoved,
}

// EmailResultName đổi kết quả ở gRPC sang tên ở REST. Trả chuỗi rỗng khi giá trị là
// UNSPECIFIED hay ngoài enum.
func EmailResultName(result integrationv1.EmailResult) string { return resultNames[result] }

// EmailResultOf là phép ngược của EmailResultName; ok=false khi tên lạ.
func EmailResultOf(name string) (result integrationv1.EmailResult, ok bool) {
	for value, known := range resultNames {
		if known == name {
			return value, true
		}
	}
	return integrationv1.EmailResult_EMAIL_RESULT_UNSPECIFIED, false
}

// TLSModeName đổi cách lên TLS ở gRPC sang tên ở REST và trong kho. Trả chuỗi rỗng khi giá
// trị là UNSPECIFIED hay ngoài enum.
func TLSModeName(mode integrationv1.SmtpTlsMode) string {
	switch mode {
	case integrationv1.SmtpTlsMode_SMTP_TLS_MODE_IMPLICIT:
		return TLSImplicit
	case integrationv1.SmtpTlsMode_SMTP_TLS_MODE_STARTTLS:
		return TLSStartTLS
	default:
		return ""
	}
}

// TLSModeOf là phép ngược của TLSModeName; tên lạ trả UNSPECIFIED, là giá trị mà
// Integration Service từ chối.
func TLSModeOf(name string) integrationv1.SmtpTlsMode {
	switch name {
	case TLSImplicit:
		return integrationv1.SmtpTlsMode_SMTP_TLS_MODE_IMPLICIT
	case TLSStartTLS:
		return integrationv1.SmtpTlsMode_SMTP_TLS_MODE_STARTTLS
	default:
		return integrationv1.SmtpTlsMode_SMTP_TLS_MODE_UNSPECIFIED
	}
}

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
