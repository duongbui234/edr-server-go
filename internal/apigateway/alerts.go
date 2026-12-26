package apigateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	alerts "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	events "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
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
	g.protected(http.MethodGet, alerts.AlertsPath, alerts.AlertsRead, g.withAlerts(g.listAlerts))
	g.protected(http.MethodGet, alerts.AlertSummaryPath, alerts.AlertsRead, g.withAlerts(g.summarizeAlerts)) // Cụ thể hơn AlertPath nên ServeMux chọn nó.
	g.protected(http.MethodPost, alerts.AlertStatusPath, alerts.AlertsWrite, g.withAlerts(g.setAlertStatus))
	g.protected(http.MethodPost, alerts.AlertExportPath, alerts.AlertsExport, g.withAlerts(g.exportAlerts))
	g.protected(http.MethodGet, alerts.AlertPath, alerts.AlertsRead, g.withAlerts(g.getAlert))
	// Hai tuyến đọc nội dung sự kiện nên đòi quyền đọc sự kiện.
	g.protected(http.MethodGet, alerts.AlertEventsPath, events.EventsRead, g.withAlerts(g.getAlertEvents))
	g.protected(http.MethodGet, alerts.AlertMatchesPath, events.EventsRead, g.withAlerts(g.getAlertMatches))
}

// withAlerts chỉ gọi next khi API Gateway đã được gắn client Alert Management; chưa
// gắn thì trả 503. Kiểm lúc có yêu cầu, sau Check, nên người không có quyền vẫn nhận
// 401 hay 403 như thường.
//
// Tham số next là handler của một tuyến cảnh báo, dùng g.alerts mà không kiểm lại.
func (g *gateway) withAlerts(next protectedHandler) protectedHandler {
	return func(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
		if g.alerts == nil {
			writeAuthError(w, session.GetRequestId(), auth.Unavailable)
			return
		}
		next(w, r, session, actor)
	}
}

// listAlerts trả một trang cảnh báo trong phạm vi nhóm của người xem, khớp bộ lọc,
// mới nhận trước. Tham số sai trả 400; lọc theo nhóm ngoài phạm vi trả 403; Alert
// Management, hoặc Agent Management khi lọc theo Máy hay theo nhóm, không trả lời được
// thì trả 503.
//
// Tham số:
//   - session: yêu cầu đã gửi Check, cho ID của yêu cầu trong lỗi.
//   - actor:   danh tính và phạm vi nhóm do Check trả, không lấy gì từ trình duyệt.
func (g *gateway) listAlerts(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	in, machineID, groupID, ok := alertListQuery(r.URL.RawQuery)
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	in.Actor = adminActor(actor)
	// Bung nhóm trước khi hỏi Máy: nhóm ngoài phạm vi phải ra 403 cả khi Máy không có bản cài nào.
	groups, err := g.resolveGroupFilter(r.Context(), in.Actor, groupID)
	if err != nil {
		writeGroupFilterError(w, session.GetRequestId(), err)
		return
	}
	in.Filter.GroupIds = groups
	if machineID != "" {
		// Hỏi lại ở mọi trang: quyền có thể vừa đổi và Máy có thể vừa cài lại Agent.
		installations, err := g.machineAgents(r.Context(), in.Actor, machineID)
		if err != nil {
			writeAuthError(w, session.GetRequestId(), auth.Unavailable)
			return
		}
		if len(installations) == 0 {
			// Không gọi Alert Management: danh sách bản cài rỗng ở đó nghĩa là không lọc.
			writeJSON(w, http.StatusOK, adminPageJSON[alertJSON]{Items: []alertJSON{}})
			return
		}
		in.Filter.AgentIds = installations
	}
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
		Events:             make([]alertEventJSON, 0, len(out.GetEvents())),
		Pulses:             make([]alertPulseJSON, 0, len(out.GetPulses())),
		History:            make([]alertHistoryJSON, 0, len(out.GetHistory())),
	}
	if ioc := out.GetIoc(); ioc != nil { // Cảnh báo không phải của IoC thì giữ null.
		lists := append([]string{}, ioc.GetLists()...) // [] chứ không phải null khi không có tên.
		detail.IoC = &alertIocJSON{Kind: ioc.GetKind(), Value: ioc.GetValue(), Lists: lists}
	}
	for _, h := range out.GetHistory() {
		detail.History = append(detail.History, alertHistoryJSON{
			From: alerts.StatusName(h.GetFrom()), To: alerts.StatusName(h.GetTo()), Reason: h.GetReason(),
			ChangedBy: h.GetChangedBy(), ChangedAt: eventTime(h.GetChangedAt()),
		})
	}
	ips := g.connectionIPs(r.Context(), adminActor(actor), out.GetAgents())
	for _, a := range out.GetAgents() {
		item := alertAgentJSON{
			AgentID: a.GetAgentId(), GroupID: a.GetGroupId(), Hostname: a.GetHostname(), LastSeenAt: eventTime(a.GetLastSeenAt()),
		}
		if ips != nil {
			ip := ips[a.GetAgentId()] // Rỗng khi Agent Management chưa biết IP của bản cài.
			item.ConnectionIP = &ip
		}
		detail.Agents = append(detail.Agents, item)
	}
	for _, o := range out.GetObservables() {
		detail.Observables = append(detail.Observables, alertObservableJSON{Name: o.GetName(), TypeID: o.GetTypeId(), Value: o.GetValue()})
	}
	for _, e := range out.GetEvents() {
		detail.Events = append(detail.Events, alertEventJSON{
			EventID: e.GetEventId(), AgentID: e.GetAgentId(), Time: eventTime(e.GetTime()), ExpiresAt: eventTime(e.GetExpiresAt()),
			DispositionID: e.DispositionId, // nil thành null: chưa biết, khác "chỉ ghi nhận".
		})
	}
	for _, p := range out.GetPulses() {
		detail.Pulses = append(detail.Pulses, alertPulseJSON{ReceivedAt: eventTime(p.GetReceivedAt()), EventCount: p.GetEventCount()})
	}
	writeJSON(w, http.StatusOK, detail)
}

// connectionIPTimeout là hạn hỏi IP kết nối. IP chỉ là thông tin kèm theo, nên
// Agent Management chậm không được làm trang chi tiết cảnh báo đứng theo.
const connectionIPTimeout = 2 * time.Second

// connectionIPs hỏi Agent Management IP kết nối của mọi bản cài trong một cảnh
// báo bằng một lời gọi (06.1 "IP kết nối của Máy"). Agent Management lọc theo
// phạm vi nhóm của actor.
//
// Tham số:
//   - ctx:    hạn và tín hiệu huỷ của yêu cầu HTTP.
//   - actor:  danh tính và phạm vi nhóm do Check trả.
//   - agents: các dòng bản cài của hồ sơ; một bản cài đổi nhóm có hai dòng.
//
// Trả map agent_id tới IP; bản cài không có trong map là chưa biết IP. Trả nil
// khi không hỏi được (chưa cấu hình, lỗi, quá hạn, Agent Management bản cũ), để
// người xem phân biệt "chưa đọc được" với "chưa biết".
func (g *gateway) connectionIPs(ctx context.Context, actor *am.AdminActor, agents []*alertsv1.AlertAgent) map[string]string {
	ids := make([]string, 0, len(agents))
	seen := make(map[string]bool, len(agents))
	for _, a := range agents {
		if !seen[a.GetAgentId()] {
			seen[a.GetAgentId()] = true
			ids = append(ids, a.GetAgentId())
		}
	}
	if g.admin == nil || len(ids) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, connectionIPTimeout)
	defer cancel()
	out, err := g.admin.GetConnectionIps(ctx, &am.GetConnectionIpsRequest{Actor: actor, AgentIds: ids})
	if err != nil {
		return nil
	}
	ips := make(map[string]string, len(out.GetItems()))
	for _, item := range out.GetItems() {
		ips[item.GetAgentId()] = item.GetIp()
	}
	return ips
}

// machineAgents hỏi Agent Management mọi bản cài của một Máy mà người xem được
// thấy, để lọc cảnh báo theo cả những bản cài cũ (06.19 mục 6.2).
//
// Tham số:
//   - ctx:       hạn và tín hiệu huỷ của yêu cầu HTTP.
//   - actor:     danh tính và phạm vi nhóm do Check trả.
//   - machineID: UUID Máy đã kiểm khuôn.
//
// Trả danh sách rỗng khi Máy không có, ngoài phạm vi hoặc chưa có bản cài nào: ba
// trường hợp cho cùng một trang rỗng. Trả lỗi khi chưa hỏi được, để người xem
// không tưởng Máy không có cảnh báo.
func (g *gateway) machineAgents(ctx context.Context, actor *am.AdminActor, machineID string) ([]string, error) {
	if g.admin == nil {
		return nil, errors.New("chưa cấu hình Agent Management")
	}
	out, err := g.admin.GetMachine(ctx, &am.GetMachineRequest{Actor: actor, MachineId: machineID})
	// Chỉ đúng hai cặp mã và lý do này là "người xem không thấy Máy". Lỗi khác,
	// kể cả PERMISSION_DENIED không có lý do, là sự cố triển khai.
	code, reason := status.Code(err), rpcerr.Reason(err)
	if code == codes.PermissionDenied && reason == auth.Forbidden || code == codes.NotFound && reason == auth.NotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var installations []string
	for _, installation := range out.GetInstallations() { // Agent Management chỉ trả bản cài trong phạm vi.
		installations = append(installations, installation.GetAgentId())
	}
	return installations, nil
}

// alertListQuery chuyển query của trình duyệt thành yêu cầu danh sách (06.19 mục
// 6.2). Mọi tham số đều tuỳ chọn:
//
//   - status, severity, source: một hoặc nhiều giá trị cách nhau bằng dấu phẩy, không lặp.
//   - still_active: "true" hoặc "false".
//   - rule_id, group_id, machine_id: UUID dạng 36 ký tự, khác toàn số 0.
//   - time_basis: "received" (mặc định) hoặc "event".
//   - from, to: RFC3339, chính xác tới mili giây.
//   - q: chuỗi tìm, UTF-8. Độ dài do Alert Management kiểm.
//   - limit: cỡ trang, từ 1. Trần do Alert Management kiểm.
//   - cursor: mốc của trang trước, chuyển nguyên vẹn.
//
// Trả yêu cầu, ID Máy và ID nhóm cần lọc (rỗng là không lọc), và false khi có tham số
// lạ, lặp, rỗng hoặc sai giá trị. Hai ID đó chưa nằm trong yêu cầu: Alert Management nhận
// danh sách bản cài và danh sách nhóm mà bên gọi phải hỏi Agent Management.
func alertListQuery(raw string) (in *alertsv1.ListAlertsRequest, machineID, groupID string, ok bool) {
	query, err := url.ParseQuery(raw)
	if err != nil {
		return nil, "", "", false
	}
	filter := &alertsv1.AlertFilter{}
	in = &alertsv1.ListAlertsRequest{Filter: filter}
	for key, values := range query {
		if len(values) != 1 || values[0] == "" {
			return nil, "", "", false
		}
		value, ok := values[0], true
		switch key {
		case "status":
			filter.Statuses, ok = enumList(value, alerts.ParseStatus)
		case "severity":
			filter.SeverityIds, ok = enumList(value, parseSeverity)
		case "source":
			filter.Sources, ok = enumList(value, alerts.ParseSource)
		case "still_active":
			filter.StillActive, ok = value == "true", value == "true" || value == "false"
		case "rule_id":
			filter.RuleId, ok = value, queryUUID(value)
		case "group_id":
			groupID, ok = value, queryUUID(value)
		case "machine_id":
			machineID, ok = value, queryUUID(value)
		case "time_basis":
			filter.ByEventTime, ok = value == "event", value == "event" || value == "received"
		case "from":
			filter.From, ok = queryTime(value)
		case "to":
			filter.To, ok = queryTime(value)
		case "q":
			// Byte sai UTF-8 làm việc mã hoá message gRPC hỏng và thành lỗi 503.
			filter.Query, ok = value, utf8.ValidString(value)
		case "limit":
			n, err := strconv.ParseUint(value, 10, 32)
			in.Limit, ok = uint32(n), err == nil && n != 0
		case "cursor":
			in.Cursor = value
		default:
			ok = false
		}
		if !ok {
			return nil, "", "", false
		}
	}
	return in, machineID, groupID, true
}

// enumList đọc danh sách giá trị cách nhau bằng dấu phẩy. parse trả giá trị zero
// khi tên lạ. Trả false khi có tên lạ, tên rỗng hoặc lặp.
func enumList[T comparable](text string, parse func(string) T) ([]T, bool) {
	var out []T
	var zero T
	for name := range strings.SplitSeq(text, ",") {
		value := parse(name)
		if value == zero || slices.Contains(out, value) {
			return nil, false
		}
		out = append(out, value)
	}
	return out, true
}

// parseSeverity đổi "2" tới "5" (mức độ theo OCSF) sang số. Trả 0 với chuỗi khác,
// kể cả "02".
func parseSeverity(text string) uint32 {
	switch text {
	case "2", "3", "4", "5":
		return uint32(text[0] - '0')
	default:
		return 0
	}
}

// queryUUID kiểm một ID trên địa chỉ: đúng dạng 36 ký tự có gạch nối và khác UUID
// toàn số 0, là giá trị Alert Management hiểu là sai.
func queryUUID(text string) bool {
	id, err := uuid.Parse(text)
	return len(text) == 36 && err == nil && id != uuid.Nil
}

// queryTime đọc một mốc giờ RFC3339. Trả false khi sai khuôn hoặc mịn hơn mili
// giây, độ chính xác mà Web Console gửi và hiển thị.
func queryTime(text string) (*timestamppb.Timestamp, bool) {
	t, err := time.Parse(time.RFC3339Nano, text)
	if err != nil || t.Nanosecond()%int(time.Millisecond) != 0 {
		return nil, false
	}
	return timestamppb.New(t), true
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
	StillActive      bool     `json:"still_active"`       // true: đã xử lý mà còn bản tin mới, kể cả khi số lần không tăng.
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
	Events             []alertEventJSON      `json:"events"`               // Sự kiện mẫu trong phạm vi, theo giờ phát sinh.
	Pulses             []alertPulseJSON      `json:"pulses"`               // Bản tin gần nhất, mới trước.
	History            []alertHistoryJSON    `json:"history"`              // Các lần đổi trạng thái, mới trước.
	IoC                *alertIocJSON         `json:"ioc"`                  // Chỉ dấu đã khớp; null với cảnh báo không phải của IoC.
}

// alertIocJSON là chỉ dấu IoC mà cảnh báo đã khớp.
type alertIocJSON struct {
	Kind  string   `json:"kind"`  // sha256, sha1, md5 hoặc ip.
	Value string   `json:"value"` // Giá trị đã khớp.
	Lists []string `json:"lists"` // Tên các danh sách có nó lúc khớp.
}

// alertEventJSON là một sự kiện mẫu của cảnh báo. Nội dung lấy riêng ở trang Sự kiện.
type alertEventJSON struct {
	EventID       string  `json:"event_id"`       // 64 ký tự hex.
	AgentID       string  `json:"agent_id"`       // Bản cài gửi sự kiện.
	Time          string  `json:"time"`           // Giờ phát sinh theo đồng hồ của Máy.
	ExpiresAt     string  `json:"expires_at"`     // Hạn lưu của sự kiện trong kho.
	DispositionID *uint32 `json:"disposition_id"` // Lớp bảo vệ trên máy đã làm gì; null khi không biết.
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
	// ConnectionIP là IP kết nối gần nhất của bản cài, không phải IP lúc sự kiện
	// xảy ra. Rỗng khi chưa biết; null khi không đọc được từ Agent Management.
	ConnectionIP *string `json:"connection_ip"`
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
		StillActive:      a.GetStillActive(), // Alert Management tính; Gateway không suy ra từ số lần.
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
	case code == codes.FailedPrecondition && reason == alerts.ExportTooLargeReason:
		writeError(w, id, http.StatusUnprocessableEntity, reason, fmt.Sprintf("Tệp xuất quá %d MiB. Hãy chọn ít cảnh báo hơn.", alerts.MaxExportBytes>>20))
	case code == codes.DeadlineExceeded && reason == alerts.TimeoutReason:
		writeError(w, id, http.StatusServiceUnavailable, reason, fmt.Sprintf("Lượt đọc cảnh báo vượt quá %d giây.", int(alerts.QueryTimeout.Seconds())))
	default:
		writeAuthError(w, id, auth.Unavailable)
	}
}
