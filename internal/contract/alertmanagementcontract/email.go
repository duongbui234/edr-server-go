package alertmanagementcontract

// Phần quy tắc email (06.19 mục 22). API Gateway và Alert Management dùng chung tuyến REST, giới hạn và mã lỗi.
// Hành động phân quyền email_rules.write khai ở integrationservicecontract.EmailRulesWrite, vì bảng quyền của Đợt 2
// gom ở đó; mã lỗi từng ô (REQUIRED, INVALID, …) cũng dùng chung bộ của gói đó, để Console chỉ có một bảng dịch.
const (
	// EmailRulesPath: tuyến REST đọc (GET) mọi quy tắc và tạo (POST) một quy tắc. Đọc cũng đòi quyền ghi, vì danh sách
	// chứa địa chỉ người nhận (Q13).
	EmailRulesPath = "/api/v1/email-rules"
	// EmailRuleID: tên biến đường dẫn mang ID quy tắc.
	EmailRuleID = "rule_id"
	// EmailRulePath: tuyến REST sửa (PUT) hay xoá (DELETE, kèm ?revision=) một quy tắc.
	EmailRulePath = EmailRulesPath + "/{" + EmailRuleID + "}"

	// MaxEmailRules: số quy tắc chưa xoá tối đa (Đ16). Trần này giữ việc xét quy tắc trong giao dịch nhận đủ nhẹ.
	MaxEmailRules = 100
	// MaxRecipients: số địa chỉ tối đa của một quy tắc, sau khi bỏ trùng (Q8).
	MaxRecipients = 20
	// MaxEmailRuleName: số ký tự tối đa của tên quy tắc; tên đi vào tiêu đề thư.
	MaxEmailRuleName = 100
	// MaxEmailAddress: số byte tối đa của một địa chỉ (06.22 mục 23).
	MaxEmailAddress = 254
	// MinDigestMinutes, MaxDigestMinutes: khoảng của số phút gom (Q7).
	MinDigestMinutes = 1
	MaxDigestMinutes = 5
)

// Reason của ErrorInfo trong lỗi quy tắc email mà Alert Management trả API Gateway. Mã trùng chữ với mã ra REST.
const (
	// ValidationFailedReason: có ô sai (INVALID_ARGUMENT, HTTP 400), kèm google.rpc.BadRequest nêu từng ô.
	ValidationFailedReason = "VALIDATION_FAILED"
	// VersionConflictReason: người khác đã lưu sau bản người gọi đang sửa (ABORTED, HTTP 409).
	VersionConflictReason = "VERSION_CONFLICT"
	// EmailRuleNotFoundReason: quy tắc không có hoặc đã xoá (NOT_FOUND, HTTP 404).
	EmailRuleNotFoundReason = "EMAIL_RULE_NOT_FOUND"
	// EmailRuleNameReason: tên trùng quy tắc khác, không phân biệt hoa thường (ALREADY_EXISTS, HTTP 409).
	EmailRuleNameReason = "EMAIL_RULE_NAME"
	// EmailRuleLimitReason: đã đủ MaxEmailRules quy tắc (FAILED_PRECONDITION, HTTP 409).
	EmailRuleLimitReason = "EMAIL_RULE_LIMIT"
	// GroupUnknownReason: nhóm được chọn không có, đã xoá, hay chưa chép được cây (FAILED_PRECONDITION, HTTP 409).
	GroupUnknownReason = "GROUP_UNKNOWN"
)
