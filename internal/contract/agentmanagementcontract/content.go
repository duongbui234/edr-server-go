package agentmanagementcontract

import (
	"strings"
	"unicode/utf8"
)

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
	ContinueContentPath        = ContentReleasesPath + "/{release_id}/continue" // Nút Cho đi tiếp ở bản đang thử bị giữ.
	DropContentPath            = ContentReleasesPath + "/{release_id}/drop"     // Nút Bỏ bản này ở bản đang thử.
	PauseContentPath           = ContentReleasesPath + "/{release_id}/pause"    // Nút Tạm dừng ở bản đang thử hoặc đang phát hành.
	ResumeContentPath          = ContentReleasesPath + "/{release_id}/resume"   // Nút Chạy tiếp ở bản đang tạm dừng.
	ReturnContentPath          = ContentReleasesPath + "/{release_id}/return"   // Nút Quay lại bản trước ở bản đang phát hành.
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
	ContentOriginReturn     = "return"      // Nút Quay lại bản trước.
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

// ContentLoadStates là các giá trị của bộ lọc ListContentLoads.state (06.20 mục 25.2). Ba giá trị đầu là cột content_load.state;
// silent và lost chỉ có Máy của bản đang thử, quarantined là Máy có tệp bị cách ly trong lúc thử.
var ContentLoadStates = []string{ContentLoadLoading, ContentLoadLoaded, ContentLoadFailed, ContentLoadSilent, ContentLoadLost, ContentLoadQuarantined}

// Bộ lọc của ListContentLoads không phải cột content_load.state. ContentLoadSilent còn là ContentLoad.state của một Máy thử chưa ổn.
const (
	ContentLoadSilent      = "silent"      // Máy thử chưa ổn (mục 26.4).
	ContentLoadLost        = "lost"        // Chưa ổn mà đã gỡ, cài lại hay rời nhóm thử, và chưa ai cho qua.
	ContentLoadQuarantined = "quarantined" // Có tệp bị cách ly trong lúc thử.
)

// Vì sao một Máy thử chưa ổn (ContentLoad.unsure_reason), theo thứ tự ưu tiên khi vướng nhiều điều.
const (
	ContentUnsureSilent      = "silent"       // 5 phút nay không có Status, hoặc chưa từng báo.
	ContentUnsureCrashed     = "crashed"      // Đã chết đột ngột vì bản này, chưa chạy yên đủ 8 giờ.
	ContentUnsureNotRunning  = "not_running"  // Được phép nạp mà đang chạy bản khác.
	ContentUnsureReconnected = "reconnected"  // Vừa nối lại, chưa báo đều đủ 10 phút.
	ContentUnsureJustAllowed = "just_allowed" // Vừa được phép hay vừa nạp, chưa đủ 30 phút.
)

// Lý do một bản đang thử bị giữ lại: cột held_reason và ContentRelease.held_reason (06.20 mục 26.4).
const (
	ContentHeldNotLoaded      = "not_loaded"      // Sau 24 giờ chưa Máy thử nào nạp.
	ContentHeldLoadFailed     = "load_failed"     // Có Máy nạp lỗi.
	ContentHeldQuarantine     = "quarantine"      // Quá 10 tệp bị cách ly trong lúc thử.
	ContentHeldSilent         = "silent"          // Đợi thêm 24 giờ sau giờ thử mà chưa đủ Máy thử ổn.
	ContentHeldPackageMissing = "package_missing" // Đợi thêm 24 giờ mà gói vẫn không còn trong kho.
	ContentHeldRestored       = "restored"        // Máy thử đã thấy dấu mà database không có: vừa khôi phục.
)

// Reason của FAILED_PRECONDITION ở các thao tác phát hành; API Gateway trả 409 với đúng mã này.
const (
	RolloutChanged     = "ROLLOUT_CHANGED"     // Tình hình đã đổi từ lúc trang tải: tải lại rồi mới bấm.
	ContentUnavailable = "CONTENT_UNAVAILABLE" // Gói không còn trong kho.
	ReleaseNotNewer    = "RELEASE_NOT_NEWER"   // Không cao hơn bản đang phát hành hoặc bản đang thử.
	ReleaseMarkedBad   = "RELEASE_MARKED_BAD"  // Lần phát hành gần nhất của bản này bị đánh dấu lỗi; bấm lại với confirm_bad.
	TrialGroupGone     = "TRIAL_GROUP_GONE"    // Nhóm thử đã chọn vừa bị xoá.
	TrialGroupInUse    = "TRIAL_GROUP_IN_USE"  // Xoá một nhóm đang là nhóm thử.
	ReleaseEnded       = "RELEASE_ENDED"       // Lần phát hành người bấm đang xem không còn ở trạng thái nhận được nút này.
	NoPreviousContent  = "NO_PREVIOUS_CONTENT" // Quay lại mà không còn bản trước.
)

// Vì sao một bản đang tạm dừng (content_release.paused_reason, có CHECK).
const (
	ContentPausedManual   = "manual"   // Có người bấm Tạm dừng.
	ContentPausedRestored = "restored" // Database vừa được khôi phục (06.20 mục 27.3).
)

// Hành động kiểm toán của phần này (06.20 mục 31).
const (
	ContentReleaseAction    = "content.release"        // Bấm Phát hành.
	ContentReleaseNowAction = "content.release_now"    // Bấm Phát hành ngay.
	ContentTrialAction      = "content.trial_settings" // Chọn nhóm thử và số giờ thử.
	ContentAutoRelease      = "content.auto_release"   // Lượt quét tự đưa bản đang thử ra mọi Máy.
	ContentHoldAction       = "content.hold"           // Lượt quét giữ bản đang thử lại.
	ContentContinueAction   = "content.continue"       // Bấm Cho đi tiếp.
	ContentDropAction       = "content.drop"           // Bấm Bỏ bản này.
	ContentPauseAction      = "content.pause"          // Bấm Tạm dừng, hoặc database vừa khôi phục làm bản đang phát hành tạm dừng.
	ContentResumeAction     = "content.resume"         // Bấm Chạy tiếp.
	ContentReturnAction     = "content.return"         // Bấm Quay lại bản trước.
)

// Giới hạn của phần này. Đều nằm trong mã, không thành biến cấu hình (06.20 mục 35).
const (
	MinContentReason  = 10  // Số ký tự ít nhất của lý do Phát hành ngay và Quay lại; nhiều nhất là MaxLifecycleReason.
	MaxWithdrawals    = 16  // Số lệnh rút tối đa trong nội dung gửi một Agent (06.20 mục 23.3).
	ContentRunIDBytes = 16  // Độ dài ContentLoadRequest.run_id.
	MinTrialHours     = 1   // Số giờ thử ít nhất (Q21); bảng content_rollout cũng chặn.
	MaxTrialHours     = 72  // Số giờ thử nhiều nhất.
	MaxContentNote    = 500 // Số ký tự nhiều nhất của lời để lại khi Bỏ; bảng content_release cũng chặn.
	// MaxTrialQuarantineFiles là trần số tệp chưa ai cho qua ghi cho một bản đang thử, và trần số hiện trên trang (Đ21).
	MaxTrialQuarantineFiles = 1000
)

// CleanContentReason bỏ khoảng trắng hai đầu và kiểm lý do Phát hành ngay hay Quay lại là một dòng 10–500 ký tự, không có ký tự điều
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

// CleanContentNote bỏ khoảng trắng hai đầu và kiểm lời để lại khi Bỏ một bản: rỗng là không ghi, không thì là một dòng tối đa
// MaxContentNote ký tự, không có ký tự điều khiển. API Gateway và Agent Management cùng dùng.
//
// Trả lời đã bỏ khoảng trắng và true; chuỗi rỗng và false khi không hợp lệ.
func CleanContentNote(raw string) (string, bool) {
	if strings.TrimSpace(raw) == "" {
		return "", true
	}
	note, ok := CleanLifecycleReason(raw)
	if !ok || utf8.RuneCountInString(note) > MaxContentNote {
		return "", false
	}
	return note, true
}
