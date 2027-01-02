// Package detectionenginecontract giữ tuyến REST, hành động phân quyền, mã lỗi
// và tên giá trị mà API Gateway, Identity & Access và Detection engine cùng
// dùng cho trang Luật (06.16 mục 10).
package detectionenginecontract

import dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"

const (
	// RulesPath: tuyến REST đọc danh sách luật, chuyển sang ListRules.
	RulesPath = "/api/v1/rules"
	// RulePath: tuyến REST đọc một luật và mọi phiên bản, chuyển sang GetRule.
	RulePath = RulesPath + "/{rule_id}"
	// RulesRead: hành động phân quyền của hai tuyến đọc. Cả ba vai trò được làm.
	RulesRead = "rules.read"
	// RulesCheckPath: tuyến REST kiểm một luật đang soạn, chuyển sang CheckQuery.
	RulesCheckPath = RulesPath + "/check"
	// RuleVersionsPath: tuyến REST thêm phiên bản cho một luật, chuyển sang
	// AddRuleVersion. Tạo luật là POST vào RulesPath.
	RuleVersionsPath = RulePath + "/versions"
	// RuleModePath: tuyến REST đổi chế độ một luật, chuyển sang SetRuleMode.
	RuleModePath = RulePath + "/mode"
	// RulePreviewsPath: tuyến REST tạo một lượt chạy thử trên dữ liệu cũ của một luật,
	// chuyển sang StartPreview.
	RulePreviewsPath = RulePath + "/previews"
	// RuleScansPath: tuyến REST đọc lượt chạy thử và khoảng trống của một luật, chuyển
	// sang ListScans.
	RuleScansPath = RulePath + "/scans"
	// ScanMatchesPath: tuyến REST đọc vài kết quả mẫu của một lượt chạy thử, chuyển
	// sang ListMatches.
	ScanMatchesPath = "/api/v1/scans/{scan_id}/matches"
	// ScanCancelPath: tuyến REST huỷ một lượt chạy thử đang chạy, chuyển sang
	// CancelPreview.
	ScanCancelPath = "/api/v1/scans/{scan_id}/cancel"
	// ScanResolvePath: tuyến REST quyết quét bù hay bỏ qua một khoảng trống đang chờ,
	// chuyển sang ResolveGap.
	ScanResolvePath = "/api/v1/scans/{scan_id}/resolve"
	// RuleRescansPath: tuyến REST yêu cầu quét lại một đoạn đã qua của một luật, chuyển
	// sang StartRescan.
	RuleRescansPath = RulePath + "/rescans"
	// RulesWrite: hành động phân quyền của các tuyến ghi. Chỉ Administrator và SOC
	// Analyst.
	RulesWrite = "rules.write"
	// MaxRuleBody: trần byte của thân yêu cầu ghi luật. Truy vấn 8.192 ký tự và mô tả
	// 2.000 ký tự tiếng Việt, dạng JSON, còn cách trần này xa.
	MaxRuleBody = 64 << 10
	// RulesPageSize: số luật một trang của trang Luật, cũng là số lớn nhất ListRules nhận ở page_size (06.16 mục
	// 24.2). API Gateway luôn hỏi đúng con số này.
	RulesPageSize = 100
	// MaxRuleNameFilter: số ký tự nhiều nhất của ô tìm theo tên.
	MaxRuleNameFilter = 200
	// MaxRulePageToken: trần byte của page_token. Token chứa tên của luật cuối trang, nên dài nhất chừng 2 KiB.
	MaxRulePageToken = 4 << 10

	// Domain: domain của ErrorInfo trong lỗi Detection engine trả API Gateway.
	Domain = "detection-engine.edr"
	// NotFoundReason: không có luật, hoặc luật đã xoá (NOT_FOUND, HTTP 404).
	NotFoundReason = "RULE_NOT_FOUND"
	// QueryInvalidReason: câu truy vấn sai; mỗi chỗ sai là một detail QueryProblem
	// (INVALID_ARGUMENT, HTTP 400).
	QueryInvalidReason = "QUERY_INVALID"
	// ContentInvalidReason: trường ngoài miền, nêu trong detail BadRequest
	// (INVALID_ARGUMENT, HTTP 400).
	ContentInvalidReason = "CONTENT_INVALID"
	// NotEditableReason: luật system hoặc vendor, chỉ nhân bản được (PERMISSION_DENIED,
	// HTTP 403).
	NotEditableReason = "RULE_NOT_EDITABLE"
	// ChangedReason: người khác vừa đổi luật (ABORTED, HTTP 409).
	ChangedReason = "RULE_CHANGED"
	// NotTrialledReason: bật cảnh báo một luật Nháp chưa từng chạy thử mà chưa xác
	// nhận (FAILED_PRECONDITION, HTTP 409). Console hỏi lại rồi gửi kèm xác nhận.
	NotTrialledReason = "RULE_NOT_TRIALLED"
	// ModeNotAllowedReason: bước đổi chế độ không được làm (FAILED_PRECONDITION,
	// HTTP 409).
	ModeNotAllowedReason = "RULE_MODE_NOT_ALLOWED"
	// NotRunnableReason: truy vấn của luật không dịch được nên không bật được
	// (FAILED_PRECONDITION, HTTP 409).
	NotRunnableReason = "RULE_NOT_RUNNABLE"
	// FilterLimitReason: đã đủ số luật lọc đang chạy (FAILED_PRECONDITION, HTTP 409).
	FilterLimitReason = "RULE_LIMIT_FILTER"
	// CountingLimitReason: đã đủ số luật đếm đang chạy (FAILED_PRECONDITION, HTTP 409).
	CountingLimitReason = "RULE_LIMIT_COUNTING"
	// FrequentCountingLimitReason: đã đủ số luật đếm đang chạy có chu kỳ dưới 60 giây
	// (FAILED_PRECONDITION, HTTP 409).
	FrequentCountingLimitReason = "RULE_LIMIT_FREQUENT_COUNTING"

	// PreviewRunningReason: luật đang có một lượt chạy thử chưa xong (RESOURCE_EXHAUSTED,
	// HTTP 409).
	PreviewRunningReason = "PREVIEW_RUNNING"
	// ScanNotFoundReason: không có lượt chạy thử đó (NOT_FOUND, HTTP 404).
	ScanNotFoundReason = "SCAN_NOT_FOUND"
	// PreviewNotRunningReason: lượt chạy thử đã xong hoặc đã huỷ (FAILED_PRECONDITION,
	// HTTP 409).
	PreviewNotRunningReason = "PREVIEW_NOT_RUNNING"
	// MaxPreviewDays: số ngày dữ liệu cũ nhiều nhất của một lượt chạy thử (06.16 mục 3.2).
	MaxPreviewDays = 7

	// GapNotFoundReason: không có khoảng trống đó (NOT_FOUND, HTTP 404).
	GapNotFoundReason = "GAP_NOT_FOUND"
	// GapNotWaitingReason: khoảng trống không chờ người quyết, ví dụ người khác vừa
	// quyết (FAILED_PRECONDITION, HTTP 409).
	GapNotWaitingReason = "GAP_NOT_WAITING"
	// GapChangedReason: đoạn của khoảng trống không còn như người quyết đang thấy, ví dụ
	// nó dài thêm khi đợt dò chưa dứt (FAILED_PRECONDITION, HTTP 409).
	GapChangedReason = "GAP_CHANGED"
	// GapNoteRequiredReason: bỏ qua khoảng trống mà không ghi lý do (INVALID_ARGUMENT,
	// HTTP 400).
	GapNoteRequiredReason = "GAP_NOTE_REQUIRED"
	// RescanRangeInvalidReason: đoạn quét lại rỗng, luật chưa xét tới, hoặc cũ hơn mọi
	// thời hạn lưu (INVALID_ARGUMENT, HTTP 400).
	RescanRangeInvalidReason = "RESCAN_RANGE_INVALID"
	// RuleNotRunningReason: luật Nháp hoặc đang tạm dừng nên không quét lại được
	// (FAILED_PRECONDITION, HTTP 409).
	RuleNotRunningReason = "RULE_NOT_RUNNING"
	// MaxGapNote: số ký tự nhiều nhất của lý do khi quyết một khoảng trống.
	MaxGapNote = 500
)

// Trang IoC (06.17 mục 7). Tuyến REST, hành động phân quyền, trần và mã lỗi.
const (
	// IocListsPath: tuyến REST đọc các danh sách IoC, chuyển sang ListIocLists.
	IocListsPath = "/api/v1/ioc/lists"
	// IocEntriesPath: tuyến REST đọc một trang IoC, chuyển sang ListIocEntries.
	IocEntriesPath = "/api/v1/ioc/entries"
	// IocImportsPath: tuyến REST kiểm hoặc nhập một tệp CSV hay STIX, chuyển sang
	// ImportIocList.
	IocImportsPath = "/api/v1/ioc/imports"
	// IocRead: hành động phân quyền của các tuyến đọc. Cả ba vai trò được làm.
	IocRead = "ioc.read"
	// IocWrite: hành động phân quyền của các tuyến ghi. Chỉ Administrator và SOC
	// Analyst (Q37).
	IocWrite = "ioc.write"
	// MaxIocFile: cỡ tệp CSV lớn nhất. Vừa giới hạn 4 MiB mặc định của một thông điệp
	// gRPC, cộng các trường còn lại.
	MaxIocFile = 3 << 20
	// MaxStixFile: cỡ tệp STIX lớn nhất (06.17 mục 19, Đ49): 10.000 chỉ dấu chừng 5 đến
	// 15 MB. Server gRPC của Detection engine phải nhận thông điệp lớn hơn con số này.
	MaxStixFile = 16 << 20
	// MaxIocPage là số dòng nhiều nhất của một trang IoC, DefaultIocPage là số khi
	// bên gọi không nói.
	MaxIocPage     = 200
	DefaultIocPage = 50
	// MaxIocListName và MaxIocFileName là số ký tự nhiều nhất của tên danh sách và
	// tên tệp, bằng CHECK của bảng ioc_list.
	MaxIocListName = 100
	MaxIocFileName = 255

	// IocListChangedReason: người khác vừa nhập danh sách này (ABORTED, HTTP 409).
	IocListChangedReason = "IOC_LIST_CHANGED"
	// IocImportBusyReason: bản Detection engine đang đọc một tệp STIX khác, thử lại sau
	// (RESOURCE_EXHAUSTED, HTTP 429).
	IocImportBusyReason = "IOC_IMPORT_BUSY"
	// IocFileInvalidReason: tệp có dòng sai; API Gateway trả kèm danh sách lỗi (HTTP 422).
	IocFileInvalidReason = "IOC_FILE_INVALID"
	// IocLimitReason: nhập xong thì quá MaxActiveIocs giá trị đang hiệu lực
	// (FAILED_PRECONDITION, HTTP 409). ErrorInfo kèm metadata "active" và "adding".
	IocLimitReason = "IOC_LIMIT"
	// IocNotReadyReason: chưa có luật "Đối chiếu IoC" vì lệnh seed chưa chạy
	// (UNAVAILABLE, HTTP 503).
	IocNotReadyReason = "IOC_NOT_READY"
	// IocNotFoundReason: không còn gì để làm với giá trị này: trong phạm vi thu hồi (một
	// danh sách của nguồn, hoặc mọi danh sách) không còn dòng nào của nó chưa thu hồi, hoặc
	// nó không nằm trong danh sách loại trừ (NOT_FOUND, HTTP 404).
	IocNotFoundReason = "IOC_NOT_FOUND"
	// IocListNotFoundReason: không có danh sách đó (NOT_FOUND, HTTP 404).
	IocListNotFoundReason = "IOC_LIST_NOT_FOUND"
	// IocAlreadyExcludedReason: giá trị đã nằm trong danh sách loại trừ
	// (ALREADY_EXISTS, HTTP 409).
	IocAlreadyExcludedReason = "IOC_ALREADY_EXCLUDED"
	// IocExclusionLimitReason: đã đủ MaxIocExclusions loại trừ (FAILED_PRECONDITION,
	// HTTP 409).
	IocExclusionLimitReason = "IOC_EXCLUSION_LIMIT"
	// IocListFromSourceReason: danh sách do một nguồn tin giao, không nhập đè hay xoá từ trang IoC được
	// (FAILED_PRECONDITION, HTTP 409). Muốn bỏ thì xoá nguồn ở trang Tích hợp.
	IocListFromSourceReason = "IOC_LIST_FROM_SOURCE"
	// IocSourceDeletedReason: nguồn của lần giao đã bị xoá (FAILED_PRECONDITION). Chỉ Integration Service nhận.
	IocSourceDeletedReason = "IOC_SOURCE_DELETED"
	// IocListNameTakenReason: một danh sách khác đã mang tên nguồn (ALREADY_EXISTS). Chỉ Integration Service nhận.
	IocListNameTakenReason = "IOC_LIST_NAME_TAKEN"

	// IocRevokePath: tuyến REST thu hồi một giá trị, chuyển sang RevokeIoc.
	IocRevokePath = "/api/v1/ioc/revoke"
	// IocExclusionsPath: tuyến REST đọc (GET) và thêm (POST) loại trừ, chuyển sang
	// ListIocExclusions và AddIocExclusion.
	IocExclusionsPath = "/api/v1/ioc/exclusions"
	// IocExclusionPath: tuyến REST bỏ loại trừ một giá trị, chuyển sang
	// RemoveIocExclusion.
	IocExclusionPath = IocExclusionsPath + "/{value}"
	// IocListPath: tuyến REST xoá một danh sách, chuyển sang DeleteIocList.
	IocListPath = IocListsPath + "/{list_id}"
	// MaxIocReason: số ký tự nhiều nhất của lý do thu hồi, loại trừ, xoá, bằng CHECK
	// của bảng.
	MaxIocReason = 500
	// MaxIocExclusions: số giá trị nhiều nhất của danh sách loại trừ (06.17 mục 7).
	MaxIocExclusions = 10_000
)

// Tên tình trạng của một IoC: giá trị ở REST và ở câu truy vấn của Detection engine.
var iocStateByName = map[string]dev1.IocState{
	"active":   dev1.IocState_IOC_STATE_ACTIVE,   // Đang được đối chiếu.
	"expired":  dev1.IocState_IOC_STATE_EXPIRED,  // Hết hạn.
	"revoked":  dev1.IocState_IOC_STATE_REVOKED,  // Đã thu hồi.
	"excluded": dev1.IocState_IOC_STATE_EXCLUDED, // Bị loại trừ.
}

// IocState đổi tên tình trạng thành giá trị của hợp đồng gRPC. Tên lạ hoặc rỗng trả
// IOC_STATE_UNSPECIFIED.
func IocState(name string) dev1.IocState { return iocStateByName[name] }

// IocStateName là chiều ngược lại của IocState. Giá trị lạ, gồm UNSPECIFIED, trả chuỗi
// rỗng.
func IocStateName(state dev1.IocState) string {
	for name, value := range iocStateByName {
		if value == state {
			return name
		}
	}
	return ""
}

// MaxActiveIocs là số giá trị IoC đang hiệu lực nhiều nhất trên mọi danh sách (06.17 mục
// 3.2, Q35). Detection engine áp; API Gateway nói đúng con số đó khi từ chối.
const MaxActiveIocs = 50_000

// Trần của một lần giao danh sách nguồn (06.17 mục 21, 25). Integration Service và Detection engine cùng áp, nên hằng
// nằm ở đây: hai bên lệch nhau thì lần giao nào cũng bị từ chối.
const (
	MaxSourceIocs      = 40_000  // Dòng chưa hết hạn của mọi danh sách nguồn cộng lại (Đ54).
	MaxSourceDelivery  = 100_000 // Giá trị nhiều nhất của một lần giao, cũng là trần giữ ở bản chép (06.22 mục 39.4).
	SourceIocChunkSize = 2_000   // Giá trị nhiều nhất của một chunk; vừa giới hạn 4 MiB của một thông điệp gRPC.
	MinSourceCap       = 1       // Trần khai nhỏ nhất của một nguồn, bằng CHECK của cột ioc_source.max_iocs (06.22 mục 36).
	// MaxIocDescription là số ký tự nhiều nhất của mô tả một IoC, bằng CHECK của bảng ioc_entry.
	MaxIocDescription = 500
)

// Trần số luật đang chạy (06.16 mục 4.7). Detection engine áp khi bật hay sửa luật; API
// Gateway nói đúng con số đó cho người dùng khi từ chối, nên hai bên dùng chung hằng này.
const (
	MaxRunningFilters    = 200 // Luật lọc đang chạy: đi chung lô nên nhẹ.
	MaxRunningCounts     = 50  // Luật đếm đang chạy: mỗi luật một câu truy vấn riêng.
	MaxFrequentCounts    = 10  // Trong số luật đếm, số luật chạy dày.
	FrequentBelowSeconds = 60  // Luật đếm có chu kỳ dưới số giây này là chạy dày.
)

// MaxListMatches là số lần khớp nhiều nhất một lượt ListMatches trả (06.16 mục 10).
// Detection engine từ chối limit lớn hơn; API Gateway hỏi đúng con số này khi cần
// đủ mọi luật đã khớp một sự kiện.
const MaxListMatches = 200

// Tên chế độ luật: giá trị của cột rule.mode, cũng là tên ở REST.
var modeByName = map[string]dev1.RuleMode{
	"draft":  dev1.RuleMode_RULE_MODE_DRAFT,  // Nháp: không chạy.
	"trial":  dev1.RuleMode_RULE_MODE_TRIAL,  // Chạy thử: ghi kết quả khớp, không tạo cảnh báo.
	"alert":  dev1.RuleMode_RULE_MODE_ALERT,  // Bật cảnh báo.
	"paused": dev1.RuleMode_RULE_MODE_PAUSED, // Tạm dừng, nhớ chế độ trước.
}

// Mode đổi tên chế độ ở database và REST thành giá trị của hợp đồng gRPC. Tên
// lạ trả RULE_MODE_UNSPECIFIED.
func Mode(name string) dev1.RuleMode { return modeByName[name] }

// ModeName là chiều ngược lại của Mode. Giá trị lạ, gồm UNSPECIFIED, trả chuỗi
// rỗng.
func ModeName(mode dev1.RuleMode) string {
	for name, value := range modeByName {
		if value == mode {
			return name
		}
	}
	return ""
}
