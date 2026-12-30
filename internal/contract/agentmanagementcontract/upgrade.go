package agentmanagementcontract

// Trạng thái nâng cấp của một Máy so với phiên bản đích của nhóm (06.21 mục 5.2). Agent Management tính, API Gateway và
// Console dùng lại đúng các chữ này, cả ở phản hồi lẫn ở bộ lọc upgrade_state.
const (
	UpgradeOnTarget    = "on_target"   // Bản đang chạy bằng đích.
	UpgradeWaiting     = "waiting"     // Đang chờ.
	UpgradeDownloading = "downloading" // Đang tải.
	UpgradeRestarting  = "restarting"  // Chờ khởi động lại.
	UpgradeFailed      = "failed"      // Lỗi.
	UpgradeHigher      = "higher"      // Đang chạy bản cao hơn đích, chưa được xác nhận hạ.
	UpgradeUnsupported = "unsupported" // Đã mở phiên mà Agent chưa khai mục phiên bản đích.
)

// UpgradeStates là mọi trạng thái trên, để hai nơi kiểm bộ lọc không giữ hai danh sách.
var UpgradeStates = []string{
	UpgradeOnTarget, UpgradeWaiting, UpgradeDownloading, UpgradeRestarting, UpgradeFailed, UpgradeHigher, UpgradeUnsupported,
}

// Vì sao một lần nâng cấp thành Lỗi: cột reason của agent_upgrade và MachineUpgrade.reason. Trang Máy có chữ tiếng Việt
// cho từng giá trị (06.21 mục 15).
const (
	UpgradeReasonPackageInvalid = "package_invalid" // Gói không qua được kiểm tra trên Máy.
	UpgradeReasonStorage        = "storage"         // Máy hết chỗ hoặc không ghi được đĩa.
	UpgradeReasonInstallFailed  = "install_failed"  // Không cài được vào ngăn trống.
	UpgradeReasonStartFailed    = "start_failed"    // Bản mới không chạy tốt, đã quay về bản cũ.
	UpgradeReasonSilent         = "silent"          // Không nối lại sau khi khởi động lại.
	UpgradeReasonOther          = "other"           // Máy không giữ được bản vừa cài, hoặc Agent báo lỗi mà server chưa biết.
)

// Vì sao server chưa cho Máy tải đích của nó: MachineUpgrade.blocked.
const (
	UpgradeBlockedHalted  = "halted"          // Server đang ngừng phiên bản này.
	UpgradeBlockedPackage = "package_missing" // Gói không còn dùng được trong kho.
)

// Thử lại một Máy đã lỗi (06.21 mục 9.4, 12.4, 13), dùng chung giữa API Gateway và Identity & Access.
const (
	RetryUpgradePath   = machineAgentPath + "/retry-upgrade" // POST, có CSRF.
	RetryUpgradeAction = "agents.retry_upgrade"              // Chỉ Administrator, Máy trong phạm vi.

	// UpgradeNotFailed: Máy không lỗi ở phiên bản đang nói tới, hoặc phiên bản đó không còn là đích. HTTP 409 cùng tên. Gói
	// không còn thì là AgentVersionUnavailable.
	UpgradeNotFailed = "UPGRADE_NOT_FAILED"

	AuditUpgradeRetry = "agent_upgrade.retry" // Hành động trong bản ghi kiểm toán; đối tượng là bản cài.
)
