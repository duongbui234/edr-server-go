// Package identityaccesscontract giữ phần hợp đồng 06.23 mà .proto không diễn
// đạt được: đường dẫn HTTPS, tên cookie, header CSRF, giới hạn độ dài và mã
// lỗi ổn định. API Gateway và Identity & Access cùng import gói này để không
// container nào tự khai báo lại (ADR 0003).
package identityaccesscontract

// Đường dẫn HTTPS của Web Console (OpenAPI 06.23). Gateway đăng ký đúng các
// mẫu này; Identity & Access ánh xạ phương thức + mẫu sang hành động.
const (
	LoginPath             = "/api/v1/auth/login"
	SessionPath           = "/api/v1/auth/session"
	ActivityPath          = "/api/v1/auth/session/activity"
	LogoutPath            = "/api/v1/auth/logout"
	ChangeOwnPasswordPath = "/api/v1/auth/password/change" // #nosec G101 -- đường dẫn API, không phải bí mật
	UsersPath             = "/api/v1/users"
	UserPath              = UsersPath + "/{user_id}"
	UserRolePath          = UserPath + "/role"
	UserLockPath          = UserPath + "/lock"
	UserUnlockPath        = UserPath + "/unlock"
	UserResetPath         = UserPath + "/password/reset"
	UserRevokePath        = UserPath + "/sessions/revoke"
	SecurityPolicyPath    = "/api/v1/security-policy"
	AuditPath             = "/api/v1/audit" // Tra kho gom kiểm toán (06.23 mục 8.7).
	AuditExportPath       = AuditPath + "/export"
)

// Hành động máy chủ của 06.23 mục 1.2. Audit và CheckedIdentity dùng đúng chuỗi này.
const (
	LoginAction               = "auth.login"
	SessionReadAction         = "session.read"
	SessionActivityAction     = "session.activity"
	SessionLogoutAction       = "session.logout"
	ChangePasswordAction      = "password.change_own"
	UsersReadAction           = "users.read"
	UsersCreateAction         = "users.create"
	UserSetRoleAction         = "users.set_role"
	UserLockAction            = "users.lock"
	UserUnlockAction          = "users.unlock"
	UserResetAction           = "users.reset_password"
	UserRevokeAction          = "users.revoke_sessions"
	UserDeleteAction          = "users.delete"
	SecurityPolicyReadAction  = "security_policy.read"
	SecurityPolicyWriteAction = "security_policy.write"
	AuditReadAction           = "audit.read"   // Xem kiểm toán; chỉ Administrator.
	AuditExportAction         = "audit.export" // Xuất kiểm toán ra CSV; chỉ Administrator.
)

// Ba vai trò cố định của Phase 1.
const (
	RoleAdministrator = "administrator"
	RoleSOCAnalyst    = "soc_analyst"
	RoleReadOnly      = "read_only"
)

// Định dạng trên dây giữa trình duyệt, Gateway và Identity & Access.
const (
	SessionCookie     = "__Host-edr_session" // Cookie host-only, Secure, HttpOnly.
	CSRFHeader        = "X-CSRF-Token"       // Token CSRF base64url của phiên.
	RequestIDMetadata = "x-request-id"       // Metadata gRPC mang UUID do Gateway cấp.
	SecretSize        = 32                   // Số byte của mã phiên và token CSRF.
	MaxUsernameLength = 128                  // Code point tối đa của tên tài khoản.
	MaxPasswordLength = 256                  // Code point tối đa của mật khẩu nhận vào.
	DefaultUsersLimit = 25                   // Số tài khoản một trang khi thiếu limit.
	MaxUsersLimit     = 100                  // Trần limit của danh sách tài khoản.
)

// Giới hạn của trang Kiểm toán (06.23 mục 8.7).
const (
	DefaultAuditLimit = 50  // Số dòng một trang khi thiếu limit.
	MaxAuditLimit     = 200 // Trần limit của một trang.
	// MaxAuditFilterLength là số code point tối đa của một trường lọc. ID, tên
	// hành động và toạ độ bản ghi của công cụ DLQ đều ngắn hơn mức này.
	MaxAuditFilterLength = 256
)

// Giới hạn của việc xuất kho gom ra CSV (06.23 mục 8.7). Vượt một trong hai
// trần thì trả EXPORT_TOO_LARGE, không cắt bớt.
const (
	MaxAuditExportRows = 10_000 // Số dòng tối đa của một tệp.
	// MaxAuditExportDetails là tổng cỡ details tối đa của một tệp. Identity &
	// Access và API Gateway giữ cả tệp trong bộ nhớ, mà một dòng đối soát có thể
	// tới khoảng 1 MiB, nên trần số dòng một mình không đủ.
	MaxAuditExportDetails = 64 << 20
	AuditExportBatch      = 500 // Số dòng tối đa một lô của luồng ExportAuditRecords.
)

// ErrorDomain là domain trong google.rpc.ErrorInfo của mọi lỗi Identity & Access.
const ErrorDomain = "auth.edr"

// Mã lỗi ổn định trong JSON {code, message, request_id, fields?} và reason gRPC.
const (
	InvalidRequest        = "INVALID_REQUEST"          // 400: JSON, đường dẫn hoặc tham số sai.
	LoginDenied           = "LOGIN_DENIED"             // 401: từ chối đăng nhập, thông báo chung.
	SessionInvalid        = "SESSION_INVALID"          // 401: thiếu phiên hoặc phiên hết hiệu lực.
	Forbidden             = "FORBIDDEN"                // 403: vai trò không có quyền.
	CSRFInvalid           = "CSRF_INVALID"             // 403: thiếu/sai token CSRF hoặc Origin.
	PasswordChange        = "PASSWORD_CHANGE_REQUIRED" // 403: phiên hạn chế chỉ được đổi mật khẩu.
	NotFound              = "NOT_FOUND"                // 404: tài khoản không tồn tại hoặc đã xoá.
	LastAdministrator     = "LAST_ADMINISTRATOR"       // 409: thao tác làm mất Administrator cuối cùng.
	NameAlreadyExists     = "NAME_ALREADY_EXISTS"      // 409: tên tài khoản đã dùng.
	CallerIPExcluded      = "CALLER_IP_EXCLUDED"       // 409: danh sách CIDR mới loại IP người sửa.
	PolicyVersionConflict = "POLICY_VERSION_CONFLICT"  // 409: cấu hình đã có bản mới hơn.
	ValidationFailed      = "VALIDATION_FAILED"        // 422: dữ liệu nghiệp vụ sai, chi tiết ở fields.
	ExportTooLarge        = "EXPORT_TOO_LARGE"         // 422: bộ lọc khớp quá nhiều để xuất thành một tệp.
	Unavailable           = "TEMPORARILY_UNAVAILABLE"  // 503: chưa xác nhận được quyền hoặc commit.
)

// Mã lỗi trường trong "fields" của VALIDATION_FAILED.
const (
	FieldPasswordTooShort         = "PASSWORD_TOO_SHORT"
	FieldPasswordTooLong          = "PASSWORD_TOO_LONG"
	FieldPasswordUppercase        = "PASSWORD_UPPERCASE_REQUIRED"
	FieldPasswordLowercase        = "PASSWORD_LOWERCASE_REQUIRED"
	FieldPasswordDigit            = "PASSWORD_DIGIT_REQUIRED"
	FieldPasswordSpecial          = "PASSWORD_SPECIAL_REQUIRED"
	FieldPasswordReused           = "PASSWORD_REUSED"
	FieldCurrentPasswordIncorrect = "CURRENT_PASSWORD_INCORRECT"
	FieldInvalidUsername          = "INVALID_USERNAME"
	FieldOutOfRange               = "OUT_OF_RANGE"
	FieldInvalidCIDR              = "INVALID_CIDR"
)
