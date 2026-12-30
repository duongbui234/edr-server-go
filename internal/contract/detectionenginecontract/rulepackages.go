package detectionenginecontract

import (
	"time"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// Gói luật (06.16 mục 16 tới 31): tuyến REST của thẻ Gói luật. Quyền của ba tuyến là packages.read và
// packages.write, khai ở updateservicecontract vì trang Gói cập nhật dùng chung.
const (
	// RulePackagesPath: tuyến REST đọc các gói Detection engine đang giữ (GET), chuyển sang ListRulePackages.
	RulePackagesPath = "/api/v1/rule-packages"
	// RulePackagePreviewPath: tuyến REST tính việc sẽ làm nếu áp dụng gói (GET), chuyển sang PreviewRulePackage.
	RulePackagePreviewPath = RulePackagesPath + "/{package_id}/preview"
	// RulePackageApplyPath: tuyến REST áp dụng đúng bản đã xem trước (POST), chuyển sang ApplyRulePackage.
	RulePackageApplyPath = RulePackagesPath + "/{package_id}/apply"
	// RulePackageRemovePath: tuyến REST gỡ một gói ở tình trạng bất kỳ (POST), chuyển sang RemoveRulePackage.
	RulePackageRemovePath = RulePackagesPath + "/{package_id}/remove"
)

// Mã lỗi của các RPC gói luật, đi trong ErrorInfo rồi tới console.
const (
	// RulePackageNotFoundReason: không giữ lần nhập đó: gói đã bị gỡ, bị thay, hoặc vừa nhập lại nên đổi mã
	// (NOT_FOUND, HTTP 404).
	RulePackageNotFoundReason = "RULE_PACKAGE_NOT_FOUND"
	// RulePackageChangedReason: gói không còn ở tình trạng người dùng thấy, ví dụ vừa có người áp dụng xong (ABORTED,
	// HTTP 409).
	RulePackageChangedReason = "RULE_PACKAGE_CHANGED"
	// RulePackagePreviewStaleReason: luật hoặc gói khác đã đổi từ lúc xem trước, phải xem lại (ABORTED, HTTP 409).
	RulePackagePreviewStaleReason = "RULE_PACKAGE_PREVIEW_STALE"
	// RulePackageKeyRemovedReason: không khoá nào của gói còn được tin (FAILED_PRECONDITION, HTTP 409).
	RulePackageKeyRemovedReason = "RULE_PACKAGE_KEY_REMOVED"
	// RulePackageNotNewerReason: đang dùng một phiên bản bằng hoặc mới hơn (FAILED_PRECONDITION, HTTP 409).
	RulePackageNotNewerReason = "RULE_PACKAGE_NOT_NEWER"
	// RulePackageInvalidReason: bản server này không nhận một luật mà bản trước đã nhận (FAILED_PRECONDITION, HTTP
	// 409). Update Service cũng ghi mã này khi Detection engine không nhận cả gói (06.20 mục 8.3).
	RulePackageInvalidReason = "RULE_PACKAGE_INVALID"
	// RulePackagePreviewBusyReason: người này đang có một lượt xem trước khác (RESOURCE_EXHAUSTED, HTTP 429).
	RulePackagePreviewBusyReason = "RULE_PACKAGE_PREVIEW_BUSY"
)

// Các trần của gói luật. Detection engine áp; Update Service và API Gateway dùng cùng con số khi gọi.
const (
	// MaxPackageRules: số luật nhiều nhất của một gói (Đ6). Nhiều hơn thì áp dụng quá một phút và trang Luật quá nặng.
	MaxPackageRules = 2_000
	// MaxSyncPackages: số gói nhiều nhất một lần SyncRulePackages. Kho chỉ nhận 100 gói luật; phần dư cho gói nhận lại
	// từ kho.
	MaxSyncPackages = 200
	// MaxPackageProblems, MaxPackageProblemBytes và MaxProblemDetail cắt danh sách luật sai của một gói: 20 gói bị từ
	// chối đủ làm phản hồi vượt 4 MiB nếu không cắt (06.20 mục 8.3).
	MaxPackageProblems     = 100
	MaxPackageProblemBytes = 32 << 10
	MaxProblemDetail       = 200
	// MaxReceiveBytes: trần một thông điệp mà cổng gRPC của Detection engine nhận. Phần lớn nhất là rules.json 20 MiB;
	// 1 MiB còn lại cho các trường đi cùng.
	MaxReceiveBytes = 21 << 20
	// MaxRulePackageReply: trần API Gateway nhận ở ListRulePackages và PreviewRulePackage. 100 gói bị từ chối khoảng
	// 3,2 MiB, sát mặc định 4 MiB của gRPC.
	MaxRulePackageReply = 8 << 20
)

// MaxRulesFile là cỡ lớn nhất của tệp rules.json, bằng trần của loại gói luật ở manifest.
func MaxRulesFile() int64 { return packagecontract.MaxContentBytes(packagecontract.KindRules) }

// Hạn của các RPC gói luật. Hai hạn ở API Gateway đều ngắn hơn WriteTimeout 60 giây của cổng HTTP, để người dùng nhận
// câu trả lời thay vì kết nối bị cắt.
const (
	ApplyRulePackageTimeout   = 45 * time.Second // Áp dụng: gói 2.000 luật khoảng 3 giây, phần còn lại cho máy đang bận.
	PreviewRulePackageTimeout = 15 * time.Second // Xem trước, kể cả lúc chờ chỗ đọc tệp.
	RemoveRulePackageTimeout  = 15 * time.Second // Gỡ: tạm dừng tới 2.000 luật trong một giao dịch.
	SyncRulePackagesTimeout   = 5 * time.Second  // Update Service báo danh sách.
	PutRulePackageTimeout     = 30 * time.Second // Update Service giao trọn một tệp.
)

// Tên tình trạng của một gói ở REST, trùng chữ với cột rule_package.state.
const (
	RulePackagePending  = "pending"  // Chờ xem trước.
	RulePackageRejected = "rejected" // Có luật sai.
	RulePackageApplied  = "applied"  // Đang dùng.
)

// rulePackageStates là các tình trạng mà một gói Detection engine đang giữ có thể mang.
var rulePackageStates = map[dev1.RulePackageState]string{
	dev1.RulePackageState_RULE_PACKAGE_STATE_PENDING_REVIEW: RulePackagePending,  // Đã kiểm mọi luật.
	dev1.RulePackageState_RULE_PACKAGE_STATE_REJECTED:       RulePackageRejected, // Không áp dụng được.
	dev1.RulePackageState_RULE_PACKAGE_STATE_APPLIED:        RulePackageApplied,  // Luật của nó đang ở trang Luật.
}

// RulePackageStateName đổi tình trạng gói sang tên ở REST. NEEDED, REMOVED và giá trị lạ trả chuỗi rỗng: gói như vậy
// không nằm trong danh sách Detection engine đang giữ.
func RulePackageStateName(state dev1.RulePackageState) string { return rulePackageStates[state] }

// RulePackageState là chiều ngược lại của RulePackageStateName. Tên lạ trả UNSPECIFIED.
func RulePackageState(name string) dev1.RulePackageState {
	for state, candidate := range rulePackageStates {
		if candidate == name {
			return state
		}
	}
	return dev1.RulePackageState_RULE_PACKAGE_STATE_UNSPECIFIED
}
