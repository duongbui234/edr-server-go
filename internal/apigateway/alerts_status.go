package apigateway

import (
	"mime"
	"net/http"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	alerts "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// alertStatusBody là thân của POST /alerts/status (06.19 mục 9.2). Người đổi
// không nằm ở đây: lấy từ phiên đã kiểm.
type alertStatusBody struct {
	Alerts []struct {
		AlertID   string `json:"alert_id"`   // Cảnh báo cần đổi.
		StatusSeq int64  `json:"status_seq"` // Số thứ tự trạng thái người dùng đang thấy.
	} `json:"alerts"`
	Status string `json:"status"` // Trạng thái mới.
	Reason string `json:"reason"` // Một dòng; bắt buộc khi status là false_positive.
}

// alertChangedJSON là phản hồi khi đổi được: giá trị mới, đúng thứ tự yêu cầu.
type alertChangedJSON struct {
	Alerts []alertJSON `json:"alerts"`
}

// setAlertStatus đổi trạng thái một hoặc nhiều cảnh báo, được cả hoặc không cái
// nào. Check đã kiểm vai trò, Origin và CSRF trước khi tới đây. Thân sai khuôn trả
// 400; có cảnh báo không đổi được trả 409 kèm mã của từng cảnh báo ở fields.
// Tham số như listAlerts.
func (g *gateway) setAlertStatus(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body alertStatusBody
	contentType, _, err := mime.ParseMediaType(singleHeader(r, "Content-Type"))
	if err != nil || contentType != "application/json" || r.URL.RawQuery != "" ||
		!readJSONWithin(w, r, &body, alerts.MaxStatusBody) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	in := &alertsv1.SetAlertStatusRequest{
		Actor:  adminActor(actor),               // Người đổi, từ Check.
		Status: alerts.ParseStatus(body.Status), // Tên lạ thành UNSPECIFIED, Alert Management từ chối.
		Reason: body.Reason,                     // Alert Management cắt khoảng trắng và kiểm khuôn.
	}
	for _, a := range body.Alerts {
		in.Alerts = append(in.Alerts, &alertsv1.AlertRef{AlertId: a.AlertID, StatusSeq: a.StatusSeq})
	}
	out, err := g.alerts.SetAlertStatus(r.Context(), in)
	if err != nil {
		writeAlertError(w, session.GetRequestId(), err)
		return
	}
	if len(out.GetProblems()) > 0 {
		fields := map[string]string{}
		for _, p := range out.GetProblems() {
			fields[p.GetAlertId()] = p.GetReason()
		}
		writeFieldError(w, session.GetRequestId(), http.StatusConflict, alerts.NotUpdatedCode, "Không cảnh báo nào được đổi trạng thái.", fields)
		return
	}
	changed := alertChangedJSON{Alerts: make([]alertJSON, 0, len(out.GetAlerts()))}
	for _, a := range out.GetAlerts() {
		changed.Alerts = append(changed.Alerts, publicAlert(a))
	}
	writeJSON(w, http.StatusOK, changed)
}

// alertSummaryJSON là số liệu "tình hình xử lý" (06.19 mục 6.3).
type alertSummaryJSON struct {
	StillActive uint64           `json:"still_active"` // Đã xử lý nhưng còn tiếp diễn; 0 vẫn có mặt.
	Tallies     []alertTallyJSON `json:"tallies"`      // Chỉ các cặp có ít nhất một cảnh báo.
}

// alertTallyJSON là một ô của bảng đếm.
type alertTallyJSON struct {
	Status     string `json:"status"`      // Hàng.
	SeverityID uint32 `json:"severity_id"` // Cột, mức độ OCSF.
	Count      uint64 `json:"count"`       // Số cảnh báo.
}

// summarizeAlerts đếm cảnh báo trong phạm vi nhóm của người xem. Chỉ nhận group_id, cùng
// nghĩa với danh sách; tham số khác thì trả 400 thay vì lặng lẽ đếm rộng hơn điều được
// hỏi. Lỗi khi lọc theo nhóm và tham số như listAlerts.
func (g *gateway) summarizeAlerts(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	query, ok := singleValues(r, "group_id")
	groupID := query.Get("group_id")
	if !ok || groupID != "" && !queryUUID(groupID) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	in := &alertsv1.CountAlertsRequest{Actor: adminActor(actor), Filter: &alertsv1.AlertFilter{}}
	groups, err := g.resolveGroupFilter(r.Context(), in.Actor, groupID)
	if err != nil {
		writeGroupFilterError(w, session.GetRequestId(), err)
		return
	}
	in.Filter.GroupIds = groups
	out, err := g.alerts.CountAlerts(r.Context(), in)
	if err != nil {
		writeAlertError(w, session.GetRequestId(), err)
		return
	}
	summary := alertSummaryJSON{StillActive: out.GetStillActive(), Tallies: make([]alertTallyJSON, 0, len(out.GetTallies()))}
	for _, t := range out.GetTallies() {
		summary.Tallies = append(summary.Tallies, alertTallyJSON{
			Status: alerts.StatusName(t.GetStatus()), SeverityID: t.GetSeverityId(), Count: t.GetCount(),
		})
	}
	writeJSON(w, http.StatusOK, summary)
}
