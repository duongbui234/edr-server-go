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
	if g.alerts == nil {
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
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
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusConflict, map[string]any{
			"code": alerts.NotUpdatedCode, "message": "Không cảnh báo nào được đổi trạng thái.",
			"request_id": session.GetRequestId(), "fields": fields,
		})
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

// summarizeAlerts đếm cảnh báo trong phạm vi nhóm của người xem. Chưa nhận tham
// số nào; có tham số thì trả 400 thay vì lặng lẽ đếm rộng hơn điều được hỏi.
// Tham số như listAlerts.
func (g *gateway) summarizeAlerts(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	if g.alerts == nil {
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return
	}
	out, err := g.alerts.CountAlerts(r.Context(), &alertsv1.CountAlertsRequest{Actor: adminActor(actor)})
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
