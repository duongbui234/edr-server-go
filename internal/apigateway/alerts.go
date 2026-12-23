package apigateway

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	alerts "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// alertRPCTimeout là hạn của mỗi RPC tới Alert Management: hạn của câu đọc cộng
// một giây truyền, để Gateway nhận được lỗi quá hạn có lý do của Alert Management
// thay vì tự huỷ trước.
const alertRPCTimeout = alerts.QueryTimeout + time.Second

// WithAlertManagement gắn client mTLS của Alert Management. Không gắn, hoặc gắn
// nil, thì các tuyến cảnh báo trả 503.
func WithAlertManagement(client alertsv1.AlertManagementServiceClient) Option {
	return func(g *gateway) { g.alerts = client }
}

// registerAlerts nối các tuyến cảnh báo (06.19 mục 9.2) với hành động mà
// Identity & Access phải trả về cho đúng mẫu tuyến đó.
func (g *gateway) registerAlerts() {
	g.protected(http.MethodGet, alerts.AlertsPath, alerts.AlertsRead, g.listAlerts)
	g.protected(http.MethodGet, alerts.AlertSummaryPath, alerts.AlertsRead, g.summarizeAlerts) // Cụ thể hơn AlertPath nên ServeMux chọn nó.
	g.protected(http.MethodPost, alerts.AlertStatusPath, alerts.AlertsWrite, g.setAlertStatus)
	g.protected(http.MethodGet, alerts.AlertPath, alerts.AlertsRead, g.getAlert)
}

// listAlerts trả một trang cảnh báo trong phạm vi nhóm của người xem, mới nhận
// trước. Tham số sai trả 400; Alert Management không trả lời được thì trả 503.
//
// Tham số:
//   - session: yêu cầu đã gửi Check, cho ID của yêu cầu trong lỗi.
//   - actor:   danh tính và phạm vi nhóm do Check trả, không lấy gì từ trình duyệt.
func (g *gateway) listAlerts(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	in, ok := alertListQuery(r.URL.RawQuery)
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	if g.alerts == nil {
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return
	}
	in.Actor = adminActor(actor)
	out, err := g.alerts.ListAlerts(r.Context(), in)
	if err != nil {
		writeAlertError(w, session.GetRequestId(), err)
		return
	}
	page := adminPageJSON[alertJSON]{Items: make([]alertJSON, 0, len(out.GetAlerts())), NextCursor: cursorJSON(out.GetNextCursor())}
	for _, a := range out.GetAlerts() {
		page.Items = append(page.Items, publicAlert(a))
	}
	writeJSON(w, http.StatusOK, page)
}

// getAlert trả hồ sơ một cảnh báo. ID sai khuôn trả 400; không có, đã xoá theo hạn
// hoặc ngoài phạm vi đều trả cùng một lỗi 404. Tham số như listAlerts.
func (g *gateway) getAlert(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("alert_id")
	if !alerts.ValidAlertID(id) || r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	if g.alerts == nil {
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return
	}
	out, err := g.alerts.GetAlert(r.Context(), &alertsv1.GetAlertRequest{Actor: adminActor(actor), AlertId: id})
	if err != nil {
		writeAlertError(w, session.GetRequestId(), err)
		return
	}
	detail := alertDetailJSON{
		alertJSON:          publicAlert(out.GetAlert()),
		Description:        out.GetDescription(),
		Agents:             make([]alertAgentJSON, 0, len(out.GetAgents())), // make thay vì nil để JSON là [] chứ không phải null.
		AgentsOutsideScope: out.GetAgentsOutsideScope(),
		Observables:        make([]alertObservableJSON, 0, len(out.GetObservables())),
		Pulses:             make([]alertPulseJSON, 0, len(out.GetPulses())),
		History:            make([]alertHistoryJSON, 0, len(out.GetHistory())),
	}
	for _, h := range out.GetHistory() {
		detail.History = append(detail.History, alertHistoryJSON{
			From: alerts.StatusName(h.GetFrom()), To: alerts.StatusName(h.GetTo()), Reason: h.GetReason(),
			ChangedBy: h.GetChangedBy(), ChangedAt: eventTime(h.GetChangedAt()),
		})
	}
	for _, a := range out.GetAgents() {
		detail.Agents = append(detail.Agents, alertAgentJSON{
			AgentID: a.GetAgentId(), GroupID: a.GetGroupId(), Hostname: a.GetHostname(), LastSeenAt: eventTime(a.GetLastSeenAt()),
		})
	}
	for _, o := range out.GetObservables() {
		detail.Observables = append(detail.Observables, alertObservableJSON{Name: o.GetName(), TypeID: o.GetTypeId(), Value: o.GetValue()})
	}
	for _, p := range out.GetPulses() {
		detail.Pulses = append(detail.Pulses, alertPulseJSON{ReceivedAt: eventTime(p.GetReceivedAt()), EventCount: p.GetEventCount()})
	}
	writeJSON(w, http.StatusOK, detail)
}

// alertListQuery chuyển query của trình duyệt thành yêu cầu danh sách:
//
//   - status: các trạng thái cách nhau bằng dấu phẩy, không lặp. Thiếu là không lọc.
//   - still_active: chỉ nhận "true", lấy cảnh báo đã xử lý nhưng còn tiếp diễn.
//   - limit:  cỡ trang, từ 1. Trần do Alert Management kiểm.
//   - cursor: mốc của trang trước, chuyển nguyên vẹn.
//
// Trả false khi có tham số lạ, lặp, rỗng hoặc sai kiểu.
func alertListQuery(raw string) (*alertsv1.ListAlertsRequest, bool) {
	query, err := url.ParseQuery(raw)
	if err != nil {
		return nil, false
	}
	in := &alertsv1.ListAlertsRequest{Filter: &alertsv1.AlertFilter{}}
	for key, values := range query {
		if len(values) != 1 || values[0] == "" {
			return nil, false
		}
		switch key {
		case "status":
			for name := range strings.SplitSeq(values[0], ",") {
				status := alerts.ParseStatus(name)
				if status == alertsv1.AlertStatus_ALERT_STATUS_UNSPECIFIED || slices.Contains(in.Filter.Statuses, status) {
					return nil, false
				}
				in.Filter.Statuses = append(in.Filter.Statuses, status)
			}
		case "still_active":
			if values[0] != "true" { // Muốn không lọc thì bỏ tham số; giá trị khác là gõ sai.
				return nil, false
			}
			in.Filter.StillActive = true
		case "limit":
			n, err := strconv.ParseUint(values[0], 10, 32)
			if err != nil || n == 0 {
				return nil, false
			}
			in.Limit = uint32(n)
		case "cursor":
			in.Cursor = values[0]
		default:
			return nil, false
		}
	}
	return in, true
}

// alertJSON là một dòng của danh sách cảnh báo, cũng là phần đầu của chi tiết.
type alertJSON struct {
	AlertID          string   `json:"alert_id"`           // 64 ký tự hex, dùng cho tuyến chi tiết.
	Source           string   `json:"source"`             // rule, ioc, endpoint hoặc system.
	RuleID           string   `json:"rule_id"`            // Luật đã tạo cảnh báo.
	RuleVersion      uint32   `json:"rule_version"`       // Phiên bản cao nhất đã góp vào.
	Title            string   `json:"title"`              // Tên luật.
	Attack           []string `json:"attack"`             // Mã MITRE ATT&CK, có thể rỗng.
	SeverityID       uint32   `json:"severity_id"`        // Mức độ OCSF 2 tới 5; Console đổi sang nhãn tiếng Việt.
	RiskScore        uint32   `json:"risk_score"`         // 0 tới 100.
	EntityFields     []string `json:"entity_fields"`      // Trường dùng để gộp.
	EntityValue      string   `json:"entity_value"`       // Giá trị của các trường đó.
	EventCount       uint64   `json:"event_count"`        // Số lần xuất hiện của cả cảnh báo.
	Partial          bool     `json:"partial"`            // true: số lần chỉ là mức tối thiểu.
	FirstSeenAt      string   `json:"first_seen_at"`      // Giờ phát sinh sớm nhất, UTC ba chữ số mili giây.
	LastSeenAt       string   `json:"last_seen_at"`       // Giờ phát sinh muộn nhất, cùng định dạng.
	LastReceivedAt   string   `json:"last_received_at"`   // Giờ nhận bản tin gần nhất, khoá sắp xếp của danh sách.
	Status           string   `json:"status"`             // new, in_progress, resolved hoặc false_positive.
	StatusSeq        int64    `json:"status_seq"`         // Số thứ tự của trạng thái, để phát hiện hai người cùng sửa.
	EventsAfterClose *uint64  `json:"events_after_close"` // Số lần thêm sau khi đóng; null khi đang mở.
	AgentCount       uint32   `json:"agent_count"`        // Số bản cài trong phạm vi người xem.
	LatestHostname   string   `json:"latest_hostname"`    // Tên Máy thấy gần nhất trong phạm vi; rỗng khi không có hoặc chưa biết.
	AccountName      string   `json:"account_name"`       // Tên đăng nhập khi thực thể là một tài khoản; rỗng khi không phải hoặc chưa biết.
}

// alertDetailJSON là hồ sơ đầy đủ. Các trường của alertJSON nằm cùng cấp trong JSON.
type alertDetailJSON struct {
	alertJSON
	Description        string                `json:"description"`          // Mô tả luật.
	Agents             []alertAgentJSON      `json:"agents"`               // Bản cài trong phạm vi, thấy gần nhất trước.
	AgentsOutsideScope bool                  `json:"agents_outside_scope"` // true: còn Máy mà người xem không có quyền.
	Observables        []alertObservableJSON `json:"observables"`          // Đối tượng tìm được.
	Pulses             []alertPulseJSON      `json:"pulses"`               // Bản tin gần nhất, mới trước.
	History            []alertHistoryJSON    `json:"history"`              // Các lần đổi trạng thái, mới trước.
}

// alertHistoryJSON là một lần đổi trạng thái.
type alertHistoryJSON struct {
	From      string `json:"from"`       // Trạng thái cũ.
	To        string `json:"to"`         // Trạng thái mới.
	Reason    string `json:"reason"`     // Lý do người đổi ghi, có thể rỗng.
	ChangedBy string `json:"changed_by"` // Tên đăng nhập lúc đổi.
	ChangedAt string `json:"changed_at"` // Giờ đổi, UTC ba chữ số mili giây.
}

// alertAgentJSON là một bản cài trong cảnh báo.
type alertAgentJSON struct {
	AgentID    string `json:"agent_id"`     // UUID bản cài.
	GroupID    string `json:"group_id"`     // Nhóm lúc nhận sự kiện; rỗng khi bản tin không ghi.
	Hostname   string `json:"hostname"`     // Tên Máy lúc đó; rỗng khi chưa biết.
	LastSeenAt string `json:"last_seen_at"` // Lần thấy muộn nhất trên bản cài này.
}

// alertObservableJSON là một đối tượng: IP, tài khoản, tệp, hash.
type alertObservableJSON struct {
	Name   string `json:"name"`    // Tên trường OCSF.
	TypeID uint32 `json:"type_id"` // Loại theo OCSF; Console đổi sang nhãn tiếng Việt.
	Value  string `json:"value"`   // Giá trị.
}

// alertPulseJSON là một bản tin đã cộng vào cảnh báo, một điểm của nhịp xuất hiện.
type alertPulseJSON struct {
	ReceivedAt string `json:"received_at"` // Giờ nhận bản tin.
	EventCount uint64 `json:"event_count"` // Số sự kiện mới; 0 khi chỉ báo còn tiếp diễn.
}

// publicAlert chuyển một cảnh báo từ RPC sang JSON, dùng chung cho hai tuyến.
func publicAlert(a *alertsv1.Alert) alertJSON {
	return alertJSON{
		AlertID: a.GetAlertId(), Source: alerts.SourceName(a.GetSource()),
		RuleID: a.GetRuleId(), RuleVersion: a.GetRuleVersion(), Title: a.GetTitle(),
		Attack:     append([]string{}, a.GetAttack()...), // Bắt đầu từ mảng rỗng để JSON là [] khi luật không ghi mã nào.
		SeverityID: a.GetSeverityId(), RiskScore: a.GetRiskScore(),
		EntityFields: append([]string{}, a.GetEntityFields()...), EntityValue: a.GetEntityValue(),
		EventCount: a.GetEventCount(), Partial: a.GetPartial(),
		FirstSeenAt: eventTime(a.GetFirstSeenAt()), LastSeenAt: eventTime(a.GetLastSeenAt()), LastReceivedAt: eventTime(a.GetLastReceivedAt()),
		Status: alerts.StatusName(a.GetStatus()), StatusSeq: a.GetStatusSeq(),
		EventsAfterClose: a.EventsAfterClose, // Con trỏ: vắng mặt khác với 0.
		AgentCount:       a.GetAgentCount(), LatestHostname: a.GetLatestHostname(),
		AccountName: a.GetAccountName(),
	}
}

// writeAlertError đổi lỗi của Alert Management sang lỗi HTTPS với mã cố định; thông
// điệp nội bộ không ra ngoài. PERMISSION_DENIED rơi vào nhánh 503: Check đã cho
// phép, nên bị từ chối ở đây là lỗi triển khai chứ không phải lỗi của người dùng.
func writeAlertError(w http.ResponseWriter, id string, err error) {
	code, reason := status.Code(err), rpcerr.Reason(err)
	switch {
	case code == codes.NotFound:
		writeError(w, id, http.StatusNotFound, alerts.NotFoundReason, "Không tìm thấy cảnh báo.")
	case code == codes.InvalidArgument && reason == alerts.PageLimitReason:
		writeError(w, id, http.StatusBadRequest, reason, fmt.Sprintf("Mỗi trang tối đa %d cảnh báo.", alerts.MaxPage))
	case code == codes.InvalidArgument && reason == alerts.ReasonRequiredReason:
		writeError(w, id, http.StatusBadRequest, reason, "Chọn Cảnh báo sai thì phải ghi lý do.")
	case code == codes.InvalidArgument:
		writeAuthError(w, id, auth.InvalidRequest)
	case code == codes.DeadlineExceeded && reason == alerts.TimeoutReason:
		writeError(w, id, http.StatusServiceUnavailable, reason, fmt.Sprintf("Lượt đọc cảnh báo vượt quá %d giây.", int(alerts.QueryTimeout.Seconds())))
	default:
		writeAuthError(w, id, auth.Unavailable)
	}
}
