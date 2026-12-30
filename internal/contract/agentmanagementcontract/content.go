package agentmanagementcontract

import "unicode/utf8"

// Phát hành bộ nhận diện mã độc (06.20 mục 20 trở đi). Agent Management quyết và ghi, API Gateway và Console dùng lại đúng
// các chữ, đường dẫn và mã lỗi ở đây.

// Đường dẫn REST của phần này (06.20 mục 25.3). Đọc cần quyền packages.read, ghi cần packages.write.
const (
	ContentRolloutPath         = "/api/v1/content-rollout"                      // Tình hình phát hành hiện tại.
	ReleaseContentPath         = ContentRolloutPath + "/release"                // Nút Phát hành.
	ReleaseContentNowPath      = ContentRolloutPath + "/release-now"            // Nút Phát hành ngay.
	ContentTrialPath           = ContentRolloutPath + "/trial"                  // Chọn nhóm thử và số giờ thử.
	ContentReleasesPath        = "/api/v1/content-releases"                     // Mọi lần phát hành, mới nhất trước.
	ContentReleaseMachinesPath = ContentReleasesPath + "/{release_id}/machines" // Máy đã được phép nạp một lần phát hành.
)

// Trạng thái bộ nhận diện của một Máy so với bản đang phát hành (06.20 mục 28): MachineContent.state, bộ lọc content_state và
// nhãn state của edr_agent_management_content_machines.
const (
	ContentNone        = "none"        // Chưa phát hành bộ nhận diện nào, nên không có gì để so.
	ContentCurrent     = "current"     // Đang dùng bản đang phát hành.
	ContentAhead       = "ahead"       // Cao hơn bản đang phát hành mà không ai bảo rời.
	ContentBehind      = "behind"      // Bản cũ.
	ContentWithdrawn   = "withdrawn"   // Đang dùng bản đã bị rút: còn một lệnh rút mà Máy chưa làm theo.
	ContentFailed      = "failed"      // Không nạp được bản mới, vẫn dùng bản cũ.
	ContentUnsupported = "unsupported" // Agent chưa hỗ trợ.
	ContentUnknown     = "unknown"     // Agent hỗ trợ, hoặc chưa mở phiên nào từ lúc nâng server, mà chưa báo gì.
)

// ContentStates là mọi trạng thái trên, để các nơi kiểm bộ lọc không giữ nhiều danh sách.
var ContentStates = []string{
	ContentNone, ContentCurrent, ContentAhead, ContentBehind, ContentWithdrawn, ContentFailed, ContentUnsupported, ContentUnknown,
}

// Một lần phát hành đang ở đâu: cột stage của content_release và ContentRelease.stage (06.20 mục 22).
const (
	ContentStageTrial    = "trial"    // Đang thử, kể cả đang bị giữ lại.
	ContentStageReleased = "released" // Đang phát hành cho mọi Máy.
	ContentStagePrevious = "previous" // Bản trước, để quay lại.
	ContentStageEnded    = "ended"    // Đã kết thúc.
)

// Nút đã sinh ra một lần phát hành: cột origin và ContentRelease.origin.
const (
	ContentOriginRelease    = "release"     // Nút Phát hành.
	ContentOriginReleaseNow = "release_now" // Nút Phát hành ngay, bỏ qua nhóm thử.
)

// Vì sao một bộ nhận diện không dùng được trên một Máy: cột failure của content_load, ContentLoad.failure và
// MachineContent.failure. Trang có chữ tiếng Việt cho từng giá trị (06.20 mục 33).
const (
	ContentFailurePackageInvalid = "package_invalid" // Sai chữ ký số, sai mã băm hoặc không đúng gói server giao.
	ContentFailureStorage        = "storage"         // Máy hết chỗ hoặc không ghi được đĩa.
	ContentFailureEngine         = "engine"          // Công cụ quét từ chối tệp mẫu hoặc nạp quá lâu.
	ContentFailureCrash          = "crash"           // Máy, Agent hay công cụ quét chết đột ngột ba lần vì gói này.
	ContentFailureNoAnswer       = "no_answer"       // Server tự ghi: ba quãng chạy liền xin nạp rồi không báo được gì.
	ContentFailureOther          = "other"           // Lý do của một Agent mới hơn server.
)

// Trạng thái của một Máy với một lần phát hành: ContentLoad.state và bộ lọc state của danh sách Máy (06.20 mục 25.2).
const (
	ContentLoadLoading = "loading" // Đã được phép, chưa báo kết quả.
	ContentLoadLoaded  = "loaded"  // Đã báo đang chạy.
	ContentLoadFailed  = "failed"  // Đã báo không dùng được.
)

// Đủ giờ thử mà bản chưa ra mọi Máy thì đang chờ gì: ContentRelease.waiting_for (06.20 mục 25.2).
const (
	ContentWaitingMachines = "machines" // Chưa đủ Máy thử ổn (mục 26.4).
	ContentWaitingPackage  = "package"  // Gói không còn trong kho đúng nội dung đang thử.
)

// ContentLoadStates là mọi giá trị nhận được ở bộ lọc state. Máy chưa ổn, Máy đã rời nhóm thử và Máy có tệp bị cách ly
// chỉ có nghĩa với bản đang thử bị giữ lại, nên việc giữ lại bản bất thường (phiếu Phase 6 số 18) thêm chúng vào đây.
var ContentLoadStates = []string{ContentLoadLoading, ContentLoadLoaded, ContentLoadFailed}

// Reason của FAILED_PRECONDITION ở các thao tác phát hành; API Gateway trả 409 với đúng mã này.
const (
	RolloutChanged     = "ROLLOUT_CHANGED"     // Tình hình đã đổi từ lúc trang tải: tải lại rồi mới bấm.
	ContentUnavailable = "CONTENT_UNAVAILABLE" // Gói không còn trong kho.
	ReleaseNotNewer    = "RELEASE_NOT_NEWER"   // Không cao hơn bản đang phát hành hoặc bản đang thử.
	ReleaseMarkedBad   = "RELEASE_MARKED_BAD"  // Lần phát hành gần nhất của bản này bị đánh dấu lỗi; bấm lại với confirm_bad.
	TrialGroupGone     = "TRIAL_GROUP_GONE"    // Nhóm thử đã chọn vừa bị xoá.
	TrialGroupInUse    = "TRIAL_GROUP_IN_USE"  // Xoá một nhóm đang là nhóm thử.
)

// Hành động kiểm toán của phần này (06.20 mục 31).
const (
	ContentReleaseAction    = "content.release"        // Bấm Phát hành.
	ContentReleaseNowAction = "content.release_now"    // Bấm Phát hành ngay.
	ContentTrialAction      = "content.trial_settings" // Chọn nhóm thử và số giờ thử.
	ContentAutoRelease      = "content.auto_release"   // Lượt quét tự đưa bản đang thử ra mọi Máy.
)

// Giới hạn của phần này. Đều nằm trong mã, không thành biến cấu hình (06.20 mục 35).
const (
	MinContentReason  = 10 // Số ký tự ít nhất của lý do Phát hành ngay; nhiều nhất là MaxLifecycleReason.
	MaxWithdrawals    = 16 // Số lệnh rút tối đa trong nội dung gửi một Agent (06.20 mục 23.3).
	ContentRunIDBytes = 16 // Độ dài ContentLoadRequest.run_id.
	MinTrialHours     = 1  // Số giờ thử ít nhất (Q21); bảng content_rollout cũng chặn.
	MaxTrialHours     = 72 // Số giờ thử nhiều nhất.
)

// CleanContentReason bỏ khoảng trắng hai đầu và kiểm lý do Phát hành ngay là một dòng 10–500 ký tự, không có ký tự điều
// khiển. API Gateway và Agent Management cùng dùng.
//
// Trả lý do đã bỏ khoảng trắng và true; chuỗi rỗng và false khi không hợp lệ.
func CleanContentReason(raw string) (string, bool) {
	reason, ok := CleanLifecycleReason(raw)
	if !ok || utf8.RuneCountInString(reason) < MinContentReason {
		return "", false
	}
	return reason, true
}
