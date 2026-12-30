package detectionenginecontract

import dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"

// Tên ở REST của các giá trị enum trong hợp đồng gói luật (06.16 mục 24.3). Console rẽ nhánh theo các tên này.
const (
	PackagePending  = "pending"  // Chờ người xem trước.
	PackageRejected = "rejected" // Có luật sai, không áp dụng được.
	PackageApplied  = "applied"  // Đang dùng.

	BlockNone       = "none"        // Không bị chặn.
	BlockKeyRemoved = "key_removed" // Không khoá nào của gói còn được tin.
	BlockNotNewer   = "not_newer"   // Đang dùng phiên bản bằng hoặc mới hơn.
	BlockUnknown    = "unknown"     // Lý do mà bản này chưa biết: vẫn là bị chặn.

	ChangeAdded   = "added"   // Luật mới, hoặc từng bị bỏ nay trở lại.
	ChangeChanged = "changed" // Có trong cả hai bản, có gì đó đổi.
	ChangeDropped = "dropped" // Bản mới không có.
)

// PackageStateName đổi tình trạng gói sang tên ở REST. Rỗng khi giá trị không thể có ở một gói đang giữ, hoặc
// Detection engine là bản mới hơn.
func PackageStateName(state dev1.RulePackageState) string {
	switch state {
	case dev1.RulePackageState_RULE_PACKAGE_STATE_PENDING_REVIEW:
		return PackagePending
	case dev1.RulePackageState_RULE_PACKAGE_STATE_REJECTED:
		return PackageRejected
	case dev1.RulePackageState_RULE_PACKAGE_STATE_APPLIED:
		return PackageApplied
	default:
		return ""
	}
}

// PackageBlockName đổi lý do chặn sang tên ở REST. Giá trị lạ thành BlockUnknown chứ không thành BlockNone: hợp đồng
// đòi bên gọi cũ coi nó là bị chặn.
func PackageBlockName(block dev1.RulePackageBlock) string {
	switch block {
	case dev1.RulePackageBlock_RULE_PACKAGE_BLOCK_UNSPECIFIED:
		return BlockNone
	case dev1.RulePackageBlock_RULE_PACKAGE_BLOCK_KEY_REMOVED:
		return BlockKeyRemoved
	case dev1.RulePackageBlock_RULE_PACKAGE_BLOCK_NOT_NEWER:
		return BlockNotNewer
	default:
		return BlockUnknown
	}
}

// ChangeKindName đổi loại thay đổi của một luật sang tên ở REST; rỗng khi giá trị lạ.
func ChangeKindName(kind dev1.RuleChangeKind) string {
	switch kind {
	case dev1.RuleChangeKind_RULE_CHANGE_KIND_ADDED:
		return ChangeAdded
	case dev1.RuleChangeKind_RULE_CHANGE_KIND_CHANGED:
		return ChangeChanged
	case dev1.RuleChangeKind_RULE_CHANGE_KIND_DROPPED:
		return ChangeDropped
	default:
		return ""
	}
}
