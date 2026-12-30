package apigateway

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	updates "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Phát hành bộ nhận diện mã độc trên REST (06.20 mục 25.3). Agent Management quyết mọi việc; Gateway kiểm khuôn của yêu cầu
// và đổi tên trường.

// WithContentRollout gắn client mTLS của phần phát hành bộ nhận diện, chạy cùng cổng với phần quản trị của Agent Management.
// Không gắn, hoặc gắn nil, thì các tuyến này trả 503.
func WithContentRollout(client am.AgentContentServiceClient) Option {
	return func(g *gateway) { g.contents = client }
}

// registerContentRollout nối các tuyến phát hành bộ nhận diện với hành động mà Identity & Access phải trả về cho đúng mẫu
// tuyến đó. Dùng chung hai quyền với kho gói: ai xem được kho thì xem được bản nào đang ra Máy.
func (g *gateway) registerContentRollout() {
	g.protected(http.MethodGet, contract.ContentRolloutPath, updates.PackagesRead, g.withContents(g.getContentRollout))
	g.protected(http.MethodGet, contract.ContentReleasesPath, updates.PackagesRead, g.withContents(g.listContentReleases))
	g.protected(http.MethodGet, contract.ContentReleaseMachinesPath, updates.PackagesRead, g.withContents(g.listContentMachines))
	g.protected(http.MethodPost, contract.ReleaseContentPath, updates.PackagesWrite, g.withContents(g.startContentRelease))
	g.protected(http.MethodPost, contract.ReleaseContentNowPath, updates.PackagesWrite, g.withContents(g.releaseContentNow))
	g.protected(http.MethodPut, contract.ContentTrialPath, updates.PackagesWrite, g.withContents(g.setContentTrial))
	g.protected(http.MethodPost, contract.ContinueContentPath, updates.PackagesWrite, g.withContents(g.continueContentTrial))
	g.protected(http.MethodPost, contract.DropContentPath, updates.PackagesWrite, g.withContents(g.dropContentTrial))
	g.protected(http.MethodPost, contract.PauseContentPath, updates.PackagesWrite, g.withContents(g.pauseContentRelease))
	g.protected(http.MethodPost, contract.ResumeContentPath, updates.PackagesWrite, g.withContents(g.resumeContentRelease))
	g.protected(http.MethodPost, contract.ReturnContentPath, updates.PackagesWrite, g.withContents(g.returnContentRelease))
}

// withContents chặn handler khi chưa gắn client: trả 503 thay vì gọi qua con trỏ nil.
func (g *gateway) withContents(handler protectedHandler) protectedHandler {
	return func(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, identity *iam.CheckedIdentity) {
		if g.contents == nil {
			writeAuthError(w, session.GetRequestId(), auth.Unavailable)
			return
		}
		handler(w, r, session, identity)
	}
}

// contentRolloutJSON là tình hình phát hành hiện tại: thân của GET /content-rollout và phản hồi của hai nút phát hành.
type contentRolloutJSON struct {
	Revision   int64               `json:"revision"`    // Gửi lại ở mọi thao tác ghi, để không quyết trên tình hình đã cũ.
	Trial      *contentReleaseJSON `json:"trial"`       // Đang thử; null khi không có.
	Released   *contentReleaseJSON `json:"released"`    // Đang phát hành; null khi chưa phát hành lần nào.
	Previous   *contentReleaseJSON `json:"previous"`    // Bản trước; null khi chưa có.
	TrialGroup *groupRefJSON       `json:"trial_group"` // Nhóm thử cho lần kế tiếp; null là chưa chọn, nên bản mới ra thẳng mọi Máy.
	TrialHours uint32              `json:"trial_hours"` // Thời gian thử cho lần kế tiếp.

	TrialGroupMachines uint32     `json:"trial_group_machines"` // Số Máy của nhóm thử đã chọn; 0 khi chưa chọn.
	NewestVersion      *string    `json:"newest_version"`       // Phiên bản cao nhất còn dùng được; null khi chưa nhập lần nào.
	NewestImportedAt   *time.Time `json:"newest_imported_at"`   // Lần nhập gần nhất làm phiên bản đó cao lên.
	ImportOverdue      bool       `json:"import_overdue"`       // Đã quá 7 ngày kể từ mốc trên.
}

// contentReleaseJSON là một lần phát hành.
type contentReleaseJSON struct {
	ReleaseID     string        `json:"release_id"`      // Khoá của lần phát hành.
	Version       string        `json:"version"`         // Ba số.
	Origin        string        `json:"origin"`          // release, release_now hoặc return.
	Stage         string        `json:"stage"`           // trial, released, previous hoặc ended.
	Available     bool          `json:"available"`       // Gói còn trong kho; false thì không Máy nào nhận thêm.
	StartedAt     *time.Time    `json:"started_at"`      // Lúc bấm.
	StartedByName string        `json:"started_by_name"` // Người bấm.
	Reason        *string       `json:"reason"`          // Lý do người bấm ghi; null khi bấm Phát hành.
	TrialGroup    *groupRefJSON `json:"trial_group"`     // Nhóm thử lúc bấm; null khi không thử.
	TrialHours    uint32        `json:"trial_hours"`     // Thời gian thử lúc bấm; 0 khi không thử.
	ClockFrom     *time.Time    `json:"clock_from"`      // Mốc tính giờ thử; null khi chưa Máy nào nạp.
	ReleaseDueAt  *time.Time    `json:"release_due_at"`  // Lúc sớm nhất tự ra mọi Máy; null khi đồng hồ chưa chạy hoặc đang đứng.
	HoldDueAt     *time.Time    `json:"hold_due_at"`     // Qua giờ này mà chưa đạt thì bản đang thử bị giữ lại; null khi không chờ.
	HeldReason    *string       `json:"held_reason"`     // Vì sao bị giữ lại; null khi không bị giữ.
	HeldAt        *time.Time    `json:"held_at"`         // Lúc bị giữ lại.
	PausedReason  *string       `json:"paused_reason"`   // manual hoặc restored; null khi không tạm dừng.
	PausedAt      *time.Time    `json:"paused_at"`       // Lúc tạm dừng.
	ReleasedAt    *time.Time    `json:"released_at"`     // Lúc ra mọi Máy; null khi chưa.
	EndedReason   *string       `json:"ended_reason"`    // Vì sao kết thúc; null khi chưa kết thúc.
	EndedAt       *time.Time    `json:"ended_at"`        // Lúc kết thúc.
	EndedNote     *string       `json:"ended_note"`      // Lời người kết thúc để lại.
	Bad           bool          `json:"bad"`             // Bị đánh dấu lỗi: phát hành lại phải xác nhận thêm.
	Machines      uint32        `json:"machines"`        // Số Máy đang được giao bản này.
	Loaded        uint32        `json:"loaded"`          // Trong đó đã báo đang chạy.
	Failed        uint32        `json:"failed"`          // Trong đó báo không nạp được.
	NotRetrying   uint32        `json:"not_retrying"`    // Trong số lỗi: Máy không tự thử lại bản này nữa.
	// Các trường dưới đây chỉ có giá trị với bản đang thử (06.20 mục 26.4).
	Silent             uint32  `json:"silent"`              // Số Máy thử chưa ổn, kể cả Máy đã gỡ, cài lại hay rời nhóm thử.
	WaitingFor         *string `json:"waiting_for"`         // Đủ giờ thử mà chưa ra thì đang chờ: machines hoặc package; null khi không chờ.
	UnreviewedFailures uint32  `json:"unreviewed_failures"` // Số Máy nạp lỗi chưa ai cho qua.
	UnreviewedFiles    uint32  `json:"unreviewed_files"`    // Số tệp bị cách ly chưa ai cho qua.
	UnreviewedLost     uint32  `json:"unreviewed_lost"`     // Số Máy chưa ổn đã gỡ hay rời nhóm mà chưa ai cho qua.
	QuarantinedFiles   uint32  `json:"quarantined_files"`   // Tệp bị cách ly trên Máy thử trong lúc thử; dừng đếm ở 1.000.
}

// contentLoadJSON là một Máy với một lần phát hành.
type contentLoadJSON struct {
	MachineID string        `json:"machine_id"` // Để mở trang Máy.
	Hostname  string        `json:"hostname"`   // Tên Máy.
	Group     *groupRefJSON `json:"group"`      // Nhóm hiện tại.
	State     string        `json:"state"`      // loading, loaded, failed, silent; rỗng khi chỉ có tệp bị cách ly.
	Failure   *string       `json:"failure"`    // Mã lý do; null khi không lỗi.
	Detail    *string       `json:"detail"`     // Lời của Agent; Console phải hiện như văn bản thường.
	ChangedAt *time.Time    `json:"changed_at"` // Lúc nạp, lỗi, hoặc được phép.
	Gone      bool          `json:"gone"`       // Bản cài này đã gỡ, đã được cài lại, hoặc đã rời nhóm thử.
	Crashes   uint32        `json:"crashes"`    // Số lần chết đột ngột với bản này; 0 khi Máy đang chạy bản khác.

	QuarantinedFiles uint32     `json:"quarantined_files"` // Tệp của Máy này bị cách ly trong lúc thử.
	UnsureReason     *string    `json:"unsure_reason"`     // Vì sao Máy thử chưa ổn; null khi state khác silent.
	ReportedAt       *time.Time `json:"reported_at"`       // Lần báo gần nhất, đi cùng unsure_reason; null khi chưa từng báo.
}

// getContentRollout trả tình hình hiện tại cho cả ba vai trò. Tham số truy vấn nào cũng là 400.
//
// Tham số, như mọi handler trong tệp này:
//   - session: yêu cầu đã gửi Check, cho ID của yêu cầu trong lỗi.
//   - actor:   danh tính do Check trả, không lấy gì từ trình duyệt.
func (g *gateway) getContentRollout(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.contents.GetContentRollout(r.Context(), &am.GetContentRolloutRequest{Actor: adminActor(actor)})
	writeContentRollout(w, session, out.GetRollout(), err)
}

// listContentReleases trả một trang các lần phát hành, mới nhất trước. Lỗi: 400 khi limit hay cursor sai.
func (g *gateway) listContentReleases(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	query, limit, ok := adminListQuery(r)
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.contents.ListContentReleases(r.Context(), &am.ListContentReleasesRequest{
		Actor: adminActor(actor), Limit: limit, Cursor: query.Get("cursor"),
	})
	if err != nil {
		writeContentError(w, session.GetRequestId(), err)
		return
	}
	page := adminPageJSON[contentReleaseJSON]{Items: make([]contentReleaseJSON, 0, len(out.GetItems())), NextCursor: cursorJSON(out.GetNextCursor())}
	for _, item := range out.GetItems() {
		page.Items = append(page.Items, *toContentReleaseJSON(item))
	}
	writeJSON(w, http.StatusOK, page)
}

// listContentMachines trả một trang các Máy đã được phép nạp một lần phát hành, chỉ Máy trong phạm vi người xem, kèm số Máy
// ngoài phạm vi. state đi nguyên vẹn: Agent Management biết giá trị nào hợp lệ. Lỗi: 400; 404 khi không có lần phát hành đó.
func (g *gateway) listContentMachines(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("release_id")
	query, limit, ok := adminListQuery(r, "state")
	if !ok || len(id) != 36 || uuid.Validate(id) != nil {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.contents.ListContentLoads(r.Context(), &am.ListContentLoadsRequest{
		Actor: adminActor(actor), ReleaseId: id, State: query.Get("state"), Limit: limit, Cursor: query.Get("cursor"),
	})
	if err != nil {
		writeContentError(w, session.GetRequestId(), err)
		return
	}
	page := struct {
		adminPageJSON[contentLoadJSON]
		OutsideScope uint32 `json:"outside_scope"` // Số Máy cùng loại mà người xem không được thấy tên.
	}{
		adminPageJSON[contentLoadJSON]{Items: make([]contentLoadJSON, 0, len(out.GetItems())), NextCursor: cursorJSON(out.GetNextCursor())},
		out.GetOutsideScope(),
	}
	for _, item := range out.GetItems() {
		page.Items = append(page.Items, contentLoadJSON{
			MachineID: item.GetMachineId(), Hostname: item.GetHostname(), Group: toGroupRefJSON(item.GetGroup()), State: item.GetState(),
			Failure: optionalMachineText(item.GetFailure()), Detail: optionalMachineText(item.GetDetail()),
			ChangedAt: optionalTime(item.GetChangedAt()), Gone: item.GetGone(), Crashes: item.GetCrashes(),
			QuarantinedFiles: item.GetQuarantinedFiles(), UnsureReason: optionalMachineText(item.GetUnsureReason()),
			ReportedAt: optionalTime(item.GetReportedAt()),
		})
	}
	writeJSON(w, http.StatusOK, page)
}

// startContentRelease là nút Phát hành: vào nhóm thử, hoặc ra mọi Máy khi chưa chọn nhóm thử. Trả tình hình mới. Lỗi: 400 khi
// thiếu trường; 409 với các mã ở contentRefusals.
func (g *gateway) startContentRelease(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var in struct {
		Version    string `json:"version"`     // Phiên bản trong kho.
		Revision   *int64 `json:"revision"`    // Tình hình người bấm đang thấy; thiếu thì không biết họ quyết trên cái gì.
		ConfirmBad bool   `json:"confirm_bad"` // Đã đọc cảnh báo "từng bị đánh dấu lỗi"; vắng là chưa.
	}
	if r.URL.RawQuery != "" || !readBody(w, r, &in) || in.Revision == nil {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.contents.StartContentRelease(r.Context(), &am.StartContentReleaseRequest{
		Actor: adminActor(actor), Version: in.Version, Revision: *in.Revision, ConfirmBad: in.ConfirmBad,
	})
	writeContentRollout(w, session, out.GetRollout(), err)
}

// releaseContentNow là nút Phát hành ngay: ra mọi Máy không qua nhóm thử, bắt buộc có lý do 10–500 ký tự. Trả và lỗi như
// startContentRelease.
func (g *gateway) releaseContentNow(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var in struct {
		Version    string `json:"version"`
		Revision   *int64 `json:"revision"`
		Reason     string `json:"reason"` // Vào nhật ký kiểm toán và lịch sử phát hành.
		ConfirmBad bool   `json:"confirm_bad"`
	}
	if r.URL.RawQuery != "" || !readBody(w, r, &in) || in.Revision == nil {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	reason, ok := contract.CleanContentReason(in.Reason)
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.contents.ReleaseContentNow(r.Context(), &am.ReleaseContentNowRequest{
		Actor: adminActor(actor), Version: in.Version, Revision: *in.Revision, Reason: reason, ConfirmBad: in.ConfirmBad,
	})
	writeContentRollout(w, session, out.GetRollout(), err)
}

// setContentTrial chọn nhóm thử và số giờ thử cho lần phát hành kế tiếp. Trả tình hình mới. Lỗi: 400 khi thiếu trường, giờ
// ngoài 1–72 hay chọn nhóm gốc; 404 khi không có nhóm; 409 ROLLOUT_CHANGED khi trang đã cũ.
func (g *gateway) setContentTrial(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var in struct {
		GroupID  *string `json:"group_id"` // Nhóm thử; chuỗi rỗng là không thử. Thiếu trường thì không đoán người bấm muốn gì.
		Hours    uint32  `json:"hours"`    // 1–72; Agent Management kiểm.
		Revision *int64  `json:"revision"` // Như ở hai nút phát hành.
	}
	if r.URL.RawQuery != "" || !readBody(w, r, &in) || in.Revision == nil || in.GroupID == nil ||
		*in.GroupID != "" && (len(*in.GroupID) != 36 || uuid.Validate(*in.GroupID) != nil) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.contents.SetContentTrial(r.Context(), &am.SetContentTrialRequest{
		Actor: adminActor(actor), GroupId: *in.GroupID, Hours: in.Hours, Revision: *in.Revision,
	})
	if status.Code(err) == codes.NotFound && rpcerr.Reason(err) == auth.NotFound { // Thứ không tìm thấy ở đây là nhóm.
		writeError(w, session.GetRequestId(), http.StatusNotFound, auth.NotFound, "Không tìm thấy nhóm.")
		return
	}
	writeContentRollout(w, session, out.GetRollout(), err)
}

// continueContentTrial là nút Cho đi tiếp ở bản đang thử bị giữ lại. Ba số người bấm đang thấy đều bắt buộc: thiếu một số thì
// không biết họ đã xem gì. Trả tình hình mới. Lỗi: 400 khi thiếu trường hay release_id sai khuôn; 409 ROLLOUT_CHANGED khi tình
// hình đã đổi hay xấu hơn, RELEASE_ENDED khi bản đó không còn bị giữ.
func (g *gateway) continueContentTrial(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var in struct {
		Revision     *int64  `json:"revision"`      // Tình hình người bấm đang thấy.
		FailuresSeen *uint32 `json:"failures_seen"` // unreviewed_failures đang hiện.
		FilesSeen    *uint32 `json:"files_seen"`    // unreviewed_files đang hiện.
		LostSeen     *uint32 `json:"lost_seen"`     // unreviewed_lost đang hiện.
	}
	id := r.PathValue("release_id")
	if r.URL.RawQuery != "" || len(id) != 36 || uuid.Validate(id) != nil || !readBody(w, r, &in) ||
		in.Revision == nil || in.FailuresSeen == nil || in.FilesSeen == nil || in.LostSeen == nil {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.contents.ContinueContentTrial(r.Context(), &am.ContinueContentTrialRequest{
		Actor: adminActor(actor), ReleaseId: id, Revision: *in.Revision,
		FailuresSeen: *in.FailuresSeen, FilesSeen: *in.FilesSeen, LostSeen: *in.LostSeen,
	})
	writeContentRollout(w, session, out.GetRollout(), err)
}

// dropContentTrial là nút Bỏ bản này: đánh dấu lỗi bản đang thử và rút nó khỏi Máy thử. reason không bắt buộc, tối đa 500 ký
// tự. Trả tình hình mới. Lỗi: 400 khi thiếu revision, lời sai khuôn hay release_id sai khuôn; 409 như continueContentTrial.
func (g *gateway) dropContentTrial(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var in struct {
		Revision *int64 `json:"revision"` // Tình hình người bấm đang thấy.
		Reason   string `json:"reason"`   // Lời để lại, vào lịch sử phát hành và kiểm toán.
	}
	id := r.PathValue("release_id")
	if r.URL.RawQuery != "" || len(id) != 36 || uuid.Validate(id) != nil || !readBody(w, r, &in) || in.Revision == nil {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	note, ok := contract.CleanContentNote(in.Reason)
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.contents.DropContentTrial(r.Context(), &am.DropContentTrialRequest{
		Actor: adminActor(actor), ReleaseId: id, Revision: *in.Revision, Reason: note,
	})
	writeContentRollout(w, session, out.GetRollout(), err)
}

// pauseContentRelease là nút Tạm dừng. Thân là {} : không nhận revision, vì lúc gấp phải bấm được dù trang đã cũ. Trả tình hình
// mới. Lỗi: 400 khi release_id sai khuôn hay thân có trường lạ; 409 RELEASE_ENDED khi bản đó không còn mở hoặc đã tạm dừng.
func (g *gateway) pauseContentRelease(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var in struct{} // Không trường nào.
	id := r.PathValue("release_id")
	if r.URL.RawQuery != "" || len(id) != 36 || uuid.Validate(id) != nil || !readBody(w, r, &in) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.contents.PauseContentRelease(r.Context(), &am.PauseContentReleaseRequest{Actor: adminActor(actor), ReleaseId: id})
	writeContentRollout(w, session, out.GetRollout(), err)
}

// resumeContentRelease là nút Chạy tiếp ở bản đang tạm dừng. Trả tình hình mới. Lỗi: 400 khi thiếu revision hay release_id sai
// khuôn; 409 ROLLOUT_CHANGED khi trang đã cũ, RELEASE_ENDED khi bản đó không tạm dừng hoặc đang bị giữ.
func (g *gateway) resumeContentRelease(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var in struct {
		Revision *int64 `json:"revision"` // Tình hình người bấm đang thấy.
	}
	id := r.PathValue("release_id")
	if r.URL.RawQuery != "" || len(id) != 36 || uuid.Validate(id) != nil || !readBody(w, r, &in) || in.Revision == nil {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.contents.ResumeContentRelease(r.Context(), &am.ResumeContentReleaseRequest{
		Actor: adminActor(actor), ReleaseId: id, Revision: *in.Revision,
	})
	writeContentRollout(w, session, out.GetRollout(), err)
}

// returnContentRelease là nút Quay lại bản trước ở bản đang phát hành; lý do 10–500 ký tự là bắt buộc. Trả tình hình mới. Lỗi: 400
// khi thiếu trường hay sai khuôn; 409 ROLLOUT_CHANGED, RELEASE_ENDED, NO_PREVIOUS_CONTENT hoặc CONTENT_UNAVAILABLE.
func (g *gateway) returnContentRelease(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var in struct {
		Revision *int64 `json:"revision"` // Tình hình người bấm đang thấy.
		Reason   string `json:"reason"`   // Vào lịch sử phát hành và kiểm toán.
	}
	id := r.PathValue("release_id")
	if r.URL.RawQuery != "" || len(id) != 36 || uuid.Validate(id) != nil || !readBody(w, r, &in) || in.Revision == nil {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	reason, ok := contract.CleanContentReason(in.Reason)
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.contents.ReturnToPreviousContent(r.Context(), &am.ReturnToPreviousContentRequest{
		Actor: adminActor(actor), ReleaseId: id, Revision: *in.Revision, Reason: reason,
	})
	writeContentRollout(w, session, out.GetRollout(), err)
}

// writeContentRollout trả tình hình, hoặc lỗi của lời gọi đã lấy nó. rollout vắng mà không có lỗi là hợp đồng bị phá: 503,
// thay vì một tình hình rỗng trông như "chưa phát hành bản nào".
func writeContentRollout(w http.ResponseWriter, session *iam.SessionRequest, rollout *am.ContentRollout, err error) {
	if err != nil || rollout == nil {
		writeContentError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, contentRolloutJSON{
		Revision: rollout.GetRevision(),
		Trial:    toContentReleaseJSON(rollout.GetTrial()), Released: toContentReleaseJSON(rollout.GetReleased()), Previous: toContentReleaseJSON(rollout.GetPrevious()),
		TrialGroup: toGroupRefJSON(rollout.GetTrialGroup()), TrialHours: rollout.GetTrialHours(),
		TrialGroupMachines: rollout.GetTrialGroupMachines(), NewestVersion: optionalMachineText(rollout.GetNewestVersion()),
		NewestImportedAt: optionalTime(rollout.GetNewestImportedAt()), ImportOverdue: rollout.GetImportOverdue(),
	})
}

// toContentReleaseJSON đổi một lần phát hành sang JSON; nil khi vắng.
func toContentReleaseJSON(in *am.ContentRelease) *contentReleaseJSON {
	if in == nil {
		return nil
	}
	return &contentReleaseJSON{
		ReleaseID: in.GetReleaseId(), Version: in.GetVersion(), Origin: in.GetOrigin(), Stage: in.GetStage(), Available: in.GetAvailable(),
		StartedAt: optionalTime(in.GetStartedAt()), StartedByName: in.GetStartedByName(), Reason: optionalMachineText(in.GetReason()),
		TrialGroup: toGroupRefJSON(in.GetTrialGroup()), TrialHours: in.GetTrialHours(),
		ClockFrom: optionalTime(in.GetClockFrom()), ReleaseDueAt: optionalTime(in.GetReleaseDueAt()), HoldDueAt: optionalTime(in.GetHoldDueAt()),
		HeldReason: optionalMachineText(in.GetHeldReason()), HeldAt: optionalTime(in.GetHeldAt()),
		PausedReason: optionalMachineText(in.GetPausedReason()), PausedAt: optionalTime(in.GetPausedAt()),
		ReleasedAt:  optionalTime(in.GetReleasedAt()),
		EndedReason: optionalMachineText(in.GetEndedReason()), EndedAt: optionalTime(in.GetEndedAt()), EndedNote: optionalMachineText(in.GetEndedNote()),
		Bad: in.GetBad(), Machines: in.GetMachines(), Loaded: in.GetLoaded(), Failed: in.GetFailed(), NotRetrying: in.GetNotRetrying(),
		Silent: in.GetSilent(), WaitingFor: optionalMachineText(in.GetWaitingFor()),
		UnreviewedFailures: in.GetUnreviewedFailures(), UnreviewedFiles: in.GetUnreviewedFiles(), UnreviewedLost: in.GetUnreviewedLost(),
		QuarantinedFiles: in.GetQuarantinedFiles(),
	}
}

// contentRefusals là câu cho người dùng của mỗi lý do Agent Management từ chối phát hành. Mọi lý do trong bảng ra HTTP 409 với
// mã cùng tên; Console rẽ nhánh theo mã chứ không theo câu.
var contentRefusals = map[string]string{
	contract.RolloutChanged:     "Tình hình vừa đổi, xem lại rồi bấm.",
	contract.ContentUnavailable: "Bộ nhận diện này không còn trong kho gói.",
	contract.ReleaseNotNewer:    "Bản này không cao hơn bản đang phát hành hoặc bản đang thử.",
	contract.ReleaseMarkedBad:   "Bản này từng bị đánh dấu lỗi. Xác nhận rồi mới phát hành lại được.",
	contract.TrialGroupGone:     "Nhóm thử đã chọn vừa bị xoá.",
	contract.ReleaseEnded:       "Bản này không còn ở trạng thái đó. Tải lại trang.",
	contract.NoPreviousContent:  "Không còn bản trước để quay lại.",
}

// writeContentError đổi lỗi của Agent Management sang mã HTTP của 06.20 mục 25.3. Mã chưa biết, lỗi kho và hết hạn là 503,
// không lộ chi tiết.
func writeContentError(w http.ResponseWriter, id string, err error) {
	code, reason := status.Code(err), rpcerr.Reason(err)
	switch {
	case code == codes.InvalidArgument && reason == auth.InvalidRequest, code == codes.PermissionDenied && reason == auth.Forbidden:
		writeAuthError(w, id, reason)
	case code == codes.NotFound && reason == auth.NotFound:
		writeError(w, id, http.StatusNotFound, reason, "Không tìm thấy lần phát hành.")
	case code == codes.FailedPrecondition && contentRefusals[reason] != "":
		writeError(w, id, http.StatusConflict, reason, contentRefusals[reason])
	default:
		writeAuthError(w, id, auth.Unavailable)
	}
}
