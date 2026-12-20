package apigateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	agents "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	events "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// WithEventSearch gắn client mTLS của kho; khi chưa cấu hình, các tuyến đọc kho trả 503.
func WithEventSearch(client es.EventSearchServiceClient) Option {
	return func(g *gateway) { g.events = client }
}

// registerEventSearch ràng buộc từng tuyến với mẫu và hành động IAM đã đăng ký.
func (g *gateway) registerEventSearch() {
	g.protected(http.MethodGet, events.CollectionPath, events.CollectionRead, g.getCollection)
	g.protected(http.MethodGet, events.EventsPath, events.EventsRead, g.listEvents)
	g.protected(http.MethodGet, events.EventPath, events.EventsRead, g.getEvent)
	g.protected(http.MethodGet, events.LastIngestPath, agents.MachinesReadAction, g.getLastIngest)
}

// listEvents nhận bộ lọc từ URL; actor đến từ Check. Lỗi tham số trả 400,
// hoặc lỗi theo hợp đồng Event Search nếu RPC không thể hoàn thành lượt đọc.
func (g *gateway) listEvents(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	filter, err := eventFilters(r.URL.RawQuery)
	if err != nil {
		writeEventError(w, session.GetRequestId(), err)
		return
	}
	out, err := g.readEvents(r.Context(), &es.ReadEventsRequest{
		Actor: adminActor(actor), // Danh tính và phạm vi từ Check, không nhận từ URL.
		Query: &es.ReadEventsRequest_Filters{Filters: filter},
	})
	if err != nil {
		writeEventError(w, session.GetRequestId(), err)
		return
	}
	page := adminPageJSON[eventJSON]{Items: make([]eventJSON, 0, len(out.GetItems())), NextCursor: cursorJSON(out.GetNextCursor())}
	for _, item := range out.GetItems() {
		page.Items = append(page.Items, publicEvent(item))
	}
	writeJSON(w, http.StatusOK, page)
}

// getEvent nhận ID từ tuyến đã khớp và chỉ trả chi tiết JSON chuẩn hoá từ RPC.
// ID sai trả 400; không tìm thấy dòng được phép thì trả 404 chung.
func (g *gateway) getEvent(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("event_id")
	if !events.ValidEventID(id) || r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.readEvents(r.Context(), &es.ReadEventsRequest{
		Actor: adminActor(actor),
		Query: &es.ReadEventsRequest_EventId{EventId: id}, // Kho kiểm quyền bằng nhóm của dòng đã chọn.
	})
	if err != nil {
		writeEventError(w, session.GetRequestId(), err)
		return
	}
	if len(out.GetItems()) != 1 || !json.Valid(out.GetItems()[0].GetOcsfJson()) {
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return
	}
	item := publicEvent(out.GetItems()[0])
	item.OCSF = out.GetItems()[0].GetOcsfJson() // Chỉ chi tiết mới có nội dung OCSF đã lọc.
	writeJSON(w, http.StatusOK, item)
}

// getLastIngest kiểm bản cài thuộc chi tiết Máy mà actor được phép đọc, rồi
// mới tra kho. Phần dữ liệu kho lỗi riêng; Máy vẫn đọc được qua tuyến của nó.
func (g *gateway) getLastIngest(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	machineID, machineErr := uuid.Parse(r.PathValue("machine_id"))
	agentID, agentErr := uuid.Parse(r.PathValue("agent_id"))
	id := session.GetRequestId()
	if machineErr != nil || agentErr != nil || machineID == uuid.Nil || agentID == uuid.Nil || r.URL.RawQuery != "" {
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	if g.events == nil || g.admin == nil {
		writeAuthError(w, id, auth.Unavailable)
		return
	}
	checked := adminActor(actor)
	machine, err := g.admin.GetMachine(r.Context(), &am.GetMachineRequest{
		Actor: checked, MachineId: machineID.String(), // AM kiểm scope trên Máy và bản cài thực.
	})
	if err != nil || machine.GetMachine() == nil {
		writeAgentAdministrationError(w, id, err)
		return
	}
	if !slices.ContainsFunc(machine.GetInstallations(), func(install *am.MachineInstallation) bool {
		return install.GetAgentId() == agentID.String()
	}) {
		writeEventError(w, id, status.Error(codes.NotFound, "bản cài không có trong Máy"))
		return
	}
	out, err := g.readEvents(r.Context(), &es.ReadEventsRequest{
		Actor: checked,
		Query: &es.ReadEventsRequest_LastIngestAgentId{LastIngestAgentId: agentID.String()},
	})
	if err != nil {
		writeEventError(w, id, err)
		return
	}
	var at *string
	if out.GetLastIngestAt() != nil {
		value := eventTime(out.GetLastIngestAt())
		at = &value
	}
	writeJSON(w, http.StatusOK, struct {
		At *string `json:"last_ingest_at"`
	}{At: at})
}

// readEvents xin ảnh chụp hoàn tất sau Check, rồi chuyển nguyên tập qua mTLS.
// ctx mang ID từ Gateway; lỗi hoặc thiếu ảnh chụp dừng trước khi có dữ liệu.
func (g *gateway) readEvents(ctx context.Context, req *es.ReadEventsRequest) (*es.ReadEventsResponse, error) {
	if g.events == nil || g.admin == nil {
		return nil, status.Error(codes.Unavailable, "chưa cấu hình đường đọc sự kiện")
	}
	holds, err := g.admin.GetUplinkHolds(ctx, &am.GetUplinkHoldsRequest{})
	if err != nil || !holds.GetComplete() || len(holds.GetHolds()) > agents.MaxUplinkHolds {
		return nil, status.Error(codes.Unavailable, "không xác nhận được phạm vi chặn")
	}
	req.Holds = holds // Ảnh chụp chỉ sống trong yêu cầu này, kể cả khi rỗng.
	return g.events.ReadEvents(ctx, req)
}

// eventFilters chuyển query thành bộ lọc RPC; tên lạ, trường lặp, giá trị
// rỗng và kiểu sai trả InvalidArgument. Kho kiểm cửa sổ và cursor theo đồng hồ của nó.
func eventFilters(raw string) (*es.EventFilters, error) {
	filter := &es.EventFilters{}
	query, err := url.ParseQuery(raw)
	invalid := status.Error(codes.InvalidArgument, "tham số tra cứu không hợp lệ")
	if err != nil {
		return nil, invalid
	}
	for key, values := range query {
		if len(values) != 1 || values[0] == "" {
			return nil, invalid
		}
		value := values[0]
		switch key {
		case "agent_id":
			filter.AgentId = value
		case "time_basis":
			filter.TimeBasis = value
		case "cursor":
			filter.Cursor = value
		case "class_uid", "limit":
			n, err := strconv.ParseUint(value, 10, 32)
			if err != nil || n == 0 {
				return nil, invalid
			}
			if key == "class_uid" {
				filter.ClassUid = uint32(n)
			} else {
				filter.Limit = uint32(n)
			}
		case "from", "to":
			t, err := time.Parse(time.RFC3339Nano, value)
			if err != nil || t.Nanosecond()%int(time.Millisecond) != 0 {
				return nil, invalid
			}
			if key == "from" {
				filter.From = timestamppb.New(t)
			} else {
				filter.To = timestamppb.New(t)
			}
		default:
			return nil, invalid
		}
	}
	return filter, nil
}

// eventJSON là các trường công khai chọn từ cùng một dòng logic.
type eventJSON struct {
	EventID     string          `json:"event_id"`
	AgentID     string          `json:"agent_id"`
	Hostname    string          `json:"hostname"`
	ClassUID    uint32          `json:"class_uid"`
	StatusID    uint32          `json:"status_id"`
	OCSFVersion string          `json:"ocsf_version"`
	Time        string          `json:"time"`
	ReceivedAt  string          `json:"received_at"`
	IngestTime  string          `json:"ingest_time"`
	OCSF        json.RawMessage `json:"ocsf,omitempty"`
}

// publicEvent chuyển các cột đã chiếu từ RPC thành JSON, dùng cùng khuôn cho hai tuyến.
func publicEvent(item *es.EventItem) eventJSON {
	return eventJSON{
		EventID: item.GetEventId(), AgentID: item.GetAgentId(), Hostname: item.GetHostname(),
		ClassUID: item.GetClassUid(), StatusID: item.GetStatusId(), OCSFVersion: item.GetOcsfVersion(),
		Time: eventTime(item.GetTime()), ReceivedAt: eventTime(item.GetReceivedAt()), IngestTime: eventTime(item.GetIngestTime()),
	}
}

// eventTime định dạng một mốc RPC theo UTC với đúng ba chữ số mili giây.
func eventTime(ts *timestamppb.Timestamp) string {
	return ts.AsTime().UTC().Format("2006-01-02T15:04:05.000Z")
}

// writeEventError trả mã cố định; thông báo SQL và lý do 404 nội bộ không ra HTTP.
func writeEventError(w http.ResponseWriter, id string, err error) {
	code, reason := status.Code(err), rpcerr.Reason(err)
	switch {
	case code == codes.InvalidArgument && reason == events.PageLimitReason:
		writeError(w, id, http.StatusBadRequest, reason, "Mỗi trang tối đa 200 sự kiện.")
	case code == codes.InvalidArgument && reason == events.RangeLimitReason:
		writeError(w, id, http.StatusBadRequest, reason, "Khoảng tra cứu tối đa 30 ngày.")
	case code == codes.InvalidArgument:
		writeAuthError(w, id, auth.InvalidRequest)
	case code == codes.NotFound:
		writeError(w, id, http.StatusNotFound, "NOT_FOUND", "Không tìm thấy đối tượng.")
	case code == codes.ResourceExhausted && reason == events.UserLimitReason:
		writeError(w, id, http.StatusTooManyRequests, reason, "Mỗi tài khoản được chạy tối đa hai lượt tra cứu đồng thời.")
	case code == codes.ResourceExhausted && reason == events.GlobalLimitReason:
		writeError(w, id, http.StatusTooManyRequests, reason, "Hệ thống đã có tám lượt tra cứu đồng thời.")
	case code == codes.DeadlineExceeded:
		writeError(w, id, http.StatusServiceUnavailable, events.TimeoutReason, "Lượt tra cứu vượt quá 30 giây.")
	default:
		writeAuthError(w, id, auth.Unavailable)
	}
}
