package agentmanagementcontract

import "time"

// Đường dẫn và hành động của cây nhóm và policy (LLD 9.3 mục 23.3, 25), dùng chung
// giữa API Gateway và Identity & Access.
const (
	AgentGroupTreePath   = AgentGroupsPath + "/tree"         // Cả cây trong phạm vi, kèm số Máy và tên nhóm đã xoá.
	AgentGroupPath       = AgentGroupsPath + "/{group_id}"   // Gốc của các tuyến trên một nhóm.
	RenameAgentGroupPath = AgentGroupPath + "/rename"        // Đổi tên.
	MoveAgentGroupPath   = AgentGroupPath + "/move"          // Dời cả nhánh.
	DeleteAgentGroupPath = AgentGroupPath + "/delete"        // Xoá nhóm trống.
	GroupPolicyPath      = AgentGroupPath + "/policy"        // Xem và lưu policy của nhóm.
	PolicyVersionsPath   = GroupPolicyPath + "/versions"     // Lịch sử policy.
	PolicyVersionPath    = PolicyVersionsPath + "/{version}" // Nội dung một phiên bản.
	RestorePolicyPath    = PolicyVersionPath + "/restore"    // Quay về một phiên bản.
	MoveMachinesPath     = MachinesPath + "/move"            // Chuyển Máy sang nhóm khác.
	AgentVersionsPath    = "/api/v1/agent-versions"          // Phiên bản Agent chọn được làm đích (06.21 mục 12.4); quyền packages.read.
	PoliciesReadAction   = "policies.read"                   // Xem policy, lịch sử: cả ba vai trò (Q8, Đ12).
	PoliciesWriteAction  = "policies.write"                  // Sửa, khoá, quay về: chỉ Administrator.
	MachinesMoveAction   = "machines.move"                   // Chuyển Máy: chỉ Administrator.
)

// RootGroupID là nhóm gốc "Toàn tổ chức" (Q3, Q31). ID cố định, do migration 00025 tạo, để nạp một bản
// sao cũ rồi nâng cấp lại vẫn ra đúng nhóm này.
const RootGroupID = "00000000-0000-4000-8000-000000000001"

// Giới hạn của cây nhóm và policy (Q3, Đ18; LLD 9.3 mục 28).
const (
	MaxGroupDepth      = 5                    // Số tầng, tính cả nhóm gốc.
	MaxLiveGroups      = 1000                 // Nhóm đang dùng.
	MaxKnownGroups     = 2000                 // Nhóm đang dùng cộng nhóm xoá trong DeletedGroupMemory.
	DeletedGroupMemory = 460 * 24 * time.Hour // Nhóm xoá lâu hơn thì thôi hiện và thôi tính vào bộ lọc. Dài hơn đời của cảnh báo muộn nhất: 90 ngày sự kiện cộng 365 ngày cảnh báo (LLD 9.3 mục 23.4).
	MaxMovedMachines   = 100                  // Số Máy một lần chuyển.
	PolicyRetention    = 365 * 24 * time.Hour // Hạn lưu lịch sử policy; bản hiện hành giữ mãi.
	PolicySlowAfter    = 5 * time.Minute      // Online quá chừng này mà chưa áp thì là chậm (Q25).
	PolicyRetryFailed  = time.Hour            // Khoảng chờ trước khi gửi lại mục Agent đã báo lỗi.
	MaxPolicySections  = 16                   // Số mục policy đọc từ một Hello hay một báo cáo.
)

// Giới hạn của GetGroupDirectory, RPC trả cả cây nhóm cho dịch vụ khác chép lại (06.19 mục 20, 22.2). Bên trả và
// bên nhận dùng chung hai số này.
const (
	MaxDirectoryDeletedGroups = 10_000   // Số nhóm đã xoá tối đa trong một lần trả, giữ nhóm xoá gần nhất.
	MaxGroupDirectoryBytes    = 16 << 20 // Trần nhận của bên gọi: cây đầy với tên dài nhất vẫn lọt, còn mặc định 4 MiB của gRPC thì không.
)

// Tên các mục policy trong PostgreSQL và API. Ba mục đầu và phiên bản Agent đích đặt theo nhóm; ngoại lệ tệp thuộc
// riêng một bản cài và không nằm trong policy của nhóm nào (LLD 9.4 mục 4.3, 06.21 mục 4).
const (
	PolicySectionScanSchedule   = "scan_schedule"   // Lịch quét; nhóm con kế thừa hoặc ghi đè.
	PolicySectionScanExclusions = "scan_exclusions" // Loại trừ quét; cộng dồn từ nhóm cha xuống.
	PolicySectionAppBlocks      = "app_blocks"      // Chặn ứng dụng; cộng dồn từ nhóm cha xuống.
	PolicySectionFileExceptions = "file_exceptions" // Ngoại lệ tệp của một bản cài.
	// PolicySectionAgentVersion là phiên bản Agent đích; nhóm con kế thừa, ghi đè hoặc giữ nguyên bản đang chạy. Mục này
	// chỉ đi trên đường gửi, không tính vào trạng thái áp dụng policy của Máy (06.21 mục 4.3).
	PolicySectionAgentVersion = "agent_version"
	// PolicySectionContent là bộ nhận diện mã độc Máy phải dùng, do việc phát hành quyết chứ không đặt trong policy của nhóm
	// nào. Cũng chỉ đi trên đường gửi, như mục trên (06.20 mục 23.2).
	PolicySectionContent = "content"
)

// Loại của một mục trong hai danh sách (Q26). Chặn ứng dụng không nhận PolicyEntryFolder.
const (
	PolicyEntryFolder = "folder" // Thư mục, gồm mọi tầng bên dưới.
	PolicyEntryFile   = "file"   // Đúng một đường dẫn tệp.
	PolicyEntrySHA256 = "sha256" // Nội dung tệp, 64 ký tự hex thường.
)

// Giới hạn của hai danh sách (Q26, Đ2; LLD 9.4 mục 4.2).
const (
	MaxPolicyEntries        = 500      // Số mục một nhóm sau khi cộng dồn, tính chung hai danh sách.
	MaxTreePolicyEntries    = 10_000   // Số mục riêng của cả cây nhóm.
	MaxTreePolicyBytes      = 32 << 20 // Tổng nội dung gửi xuống của cả cây, mỗi nội dung khác nhau tính một lần.
	MaxPolicyPathBytes      = 1024     // Độ dài một đường dẫn, byte UTF-8.
	MaxPolicyNoteRunes      = 200      // Độ dài ghi chú, ký tự.
	MaxReportedPolicyErrors = 50       // Số mục sai kể trong một lần từ chối.
	MaxReportedOverGroups   = 20       // Số nhóm vượt trần kể trong một lần từ chối.
)

// Vì sao một mục bị từ chối (LLD 9.4 mục 3.1). Console đổi sang câu nói cách sửa.
const (
	EntryNetworkPath         = "network_path"         // Đường dẫn mạng hoặc đường dẫn thiết bị.
	EntryDriveRoot           = "drive_root"           // Cả ổ đĩa.
	EntryNotAbsolute         = "not_absolute"         // Không bắt đầu bằng ổ đĩa, hoặc chỉ có tên tệp.
	EntryWildcard            = "wildcard"             // Có ký tự đại diện.
	EntryBadCharacter        = "bad_character"        // Có ký tự Windows không cho dùng trong tên.
	EntryBadSegment          = "bad_segment"          // Có thành phần ".", "..", hoặc kết thúc bằng dấu chấm hay dấu cách.
	EntryEnvironmentVariable = "environment_variable" // Có biến như %TEMP%.
	EntryShortName           = "short_name"           // Có tên ngắn 8.3 như PROGRA~1.
	EntryTooLong             = "too_long"             // Quá MaxPolicyPathBytes.
	EntryBadSHA256           = "bad_sha256"           // Không phải 64 ký tự hex.
	EntryEmptyFileHash       = "empty_file_hash"      // Mã băm của tệp rỗng.
	EntryNoteRequired        = "note_required"        // Thiếu ghi chú.
	EntryNoteTooLong         = "note_too_long"        // Quá MaxPolicyNoteRunes.
	EntryNoteBadCharacter    = "note_bad_character"   // Ghi chú có ký tự điều khiển.
	EntryDuplicate           = "duplicate"            // Trùng một mục khác trong cùng danh sách.
	EntryProtectedFile       = "protected_file"       // Chặn tệp Windows cần để khởi động (Đ4).
	EntryBadKind             = "bad_kind"             // Loại lạ, hoặc folder trong chặn ứng dụng.
)

// ScanModeOff nghĩa là nhóm đặt "không quét theo lịch", khác với chưa đặt gì. Hai kiểu quét thật dùng
// chung ScanModeQuick, ScanModeFull với lệnh.
const ScanModeOff = "off"

// Bốn trạng thái áp dụng policy (Q18; LLD 9.3 mục 21).
const (
	PolicyApplied     = "applied"     // Bản đang dùng trùng policy đích.
	PolicyPending     = "pending"     // Chưa nhận, đang áp, hoặc Agent chưa mở phiên nào.
	PolicyFailed      = "failed"      // Agent không áp được đúng policy đích.
	PolicyUnsupported = "unsupported" // Phiên gần nhất không khai mục này.
)

// Lý do Agent không áp được, dạng chữ lưu ở cột failure.
const (
	PolicyFailureInvalidContent = "invalid_content" // Sai băm, không giải mã được, hoặc có giá trị Agent không hiểu.
	PolicyFailureStorage        = "storage"         // Không ghi được xuống đĩa.
	PolicyFailureEngine         = "engine"          // Bộ phận thực thi từ chối.
	PolicyFailureOther          = "other"           // Agent báo lỗi mà không nêu lý do server biết.
)

// Vì sao có một phiên bản policy (cột origin).
const (
	PolicyOriginSave        = "save"         // Administrator lưu, khoá hoặc mở khoá.
	PolicyOriginRestore     = "restore"      // Quay về một phiên bản cũ.
	PolicyOriginParentLock  = "parent_lock"  // Nhóm phía trên khoá nên mất giá trị riêng.
	PolicyOriginGroupMove   = "group_move"   // Dời vào dưới nhóm đang khoá nên mất giá trị riêng.
	PolicyOriginGroupDelete = "group_delete" // Xoá nhóm: bỏ giá trị riêng để khôi phục về sau không mang theo.
)

// Kết quả từng Máy khi chuyển nhóm (LLD 9.3 mục 22.4).
const (
	MoveMoved      = "moved"
	MoveUnchanged  = "unchanged"    // Đã ở nhóm đích.
	MoveConflict   = "conflict"     // Nhóm hiện tại khác nhóm người dùng đang thấy.
	MoveEnded      = "ended"        // Bản cài đã kết thúc vòng đời.
	MoveOutOfScope = "out_of_scope" // Không có, hoặc ngoài phạm vi; không nói rõ trường hợp nào.
)

// Reason của cây nhóm và policy trong domain agentmanagement.edr. API Gateway chuyển thành mã lỗi HTTP
// 409 cùng tên (LLD 9.3 mục 23.3).
const (
	GroupChanged          = "GROUP_CHANGED"           // Nhóm vừa được đổi tên hoặc dời.
	GroupTooDeep          = "GROUP_TOO_DEEP"          // Quá MaxGroupDepth tầng.
	GroupCycle            = "GROUP_CYCLE"             // Dời vào chính nhánh của nó.
	GroupLimit            = "GROUP_LIMIT"             // Chạm MaxLiveGroups hoặc MaxKnownGroups.
	GroupRootFixed        = "GROUP_ROOT_FIXED"        // Đổi tên, dời hoặc xoá nhóm gốc.
	GroupNotEmpty         = "GROUP_NOT_EMPTY"         // Còn Máy, nhóm con hoặc token; metadata có machines, children, tokens.
	PolicyVersionConflict = "POLICY_VERSION_CONFLICT" // Có người vừa lưu.
	PolicySectionLocked   = "POLICY_SECTION_LOCKED"   // Nhóm phía trên đang khoá mục này.
	PolicyImpactChanged   = "POLICY_IMPACT_CHANGED"   // Danh sách nhóm mất giá trị khác bản đã xác nhận.
	ApprovalGroupChanged  = "APPROVAL_GROUP_CHANGED"  // Duyệt cài lại khi Máy vừa được chuyển nhóm.
	PolicyEntryInvalid    = "POLICY_ENTRY_INVALID"    // Có mục sai, HTTP 400; metadata PolicyErrorEntries.
	PolicyTooManyEntries  = "POLICY_TOO_MANY_ENTRIES" // Quá MaxPolicyEntries hoặc MaxTreePolicyEntries; metadata PolicyErrorGroups.
	PolicyTooLarge        = "POLICY_TOO_LARGE"        // Quá MaxTreePolicyBytes.
	// Hai lý do của việc chọn phiên bản Agent đích (06.21 mục 6.1). Chỉ xét khi thiết đặt đổi sang một phiên bản khác.
	AgentVersionUnavailable = "AGENT_VERSION_UNAVAILABLE" // Phiên bản không có trong danh mục gói.
	AgentVersionHalted      = "AGENT_VERSION_HALTED"      // Server đang ngừng phiên bản này.
	// Hai lý do của xác nhận hạ phiên bản (06.21 mục 6.1, 10).
	ConfirmDowngradeNotAllowed = "CONFIRM_DOWNGRADE_NOT_ALLOWED" // Xác nhận hạ mà yêu cầu không chọn một số phiên bản; HTTP 400.
	DowngradeCountChanged      = "DOWNGRADE_COUNT_CHANGED"       // Nhóm nhận đã có thêm Máy so với con số người dùng thấy.
)

// Khoá trong ErrorInfo.metadata của hai lý do từ chối danh sách. Giá trị là chuỗi JSON của []PolicyEntryError
// và []PolicyOverGroup: metadata chỉ nhận chuỗi, còn API Gateway chuyển nguyên vào thân lỗi.
const (
	PolicyErrorEntries = "entries"
	PolicyErrorGroups  = "groups"
)

// PolicyEntryError chỉ một mục sai trong yêu cầu lưu.
type PolicyEntryError struct {
	Section string `json:"section"` // PolicySectionScanExclusions hoặc PolicySectionAppBlocks.
	Index   int    `json:"index"`   // Vị trí trong mảng entries của yêu cầu, từ 0.
	Reason  string `json:"reason"`  // Một trong các hằng Entry*.
}

// PolicyOverGroup là một nhóm sẽ vượt MaxPolicyEntries. Người lưu policy luôn có phạm vi toàn bộ nên tên
// nhóm không lộ ra ngoài phạm vi.
type PolicyOverGroup struct {
	GroupID string `json:"group_id"`
	Name    string `json:"name"`
	Entries int    `json:"entries"` // Số mục sau khi cộng dồn, tính chung hai danh sách.
}
