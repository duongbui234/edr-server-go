package apigateway

import (
	"context"
	"encoding/json"
	"fmt"
	"mime"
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
	g.protected(http.MethodPost, events.SearchPath, events.EventsRead, g.searchEvents)
	g.protected(http.MethodGet, events.EventPath, events.EventsRead, g.getEvent)
	g.protected(http.MethodGet, events.ProcessTreePath, events.EventsRead, g.getProcessTree)
	g.protected(http.MethodGet, events.LastIngestPath, agents.MachinesReadAction, g.getLastIngest)
	g.registerSavedQueries()
	g.registerExports()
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

// searchBody là thân của tuyến tìm (LLD 9.9 mục 10). Trường bỏ trống hoặc 0 để Event
// Search chốt giá trị mặc định.
type searchBody struct {
	Query     string `json:"query"`      // Câu truy vấn; rỗng là mọi sự kiện trong khoảng.
	From      string `json:"from"`       // Cận dưới, RFC 3339 tới mili giây.
	To        string `json:"to"`         // Cận trên, không gồm.
	TimeBasis string `json:"time_basis"` // event hoặc received.
	AgentID   string `json:"agent_id"`   // Chỉ một bản cài.
	ClassUID  uint32 `json:"class_uid"`  // Chỉ một loại OCSF.
	Limit     uint32 `json:"limit"`      // Số dòng của trang.
	Cursor    string `json:"cursor"`     // next_cursor của trang trước.
	GroupID   string `json:"group_id"`   // Nhóm Máy lúc nhận, gồm nhóm con; rỗng là không lọc. Khác group ở dưới.
	Group     *struct {
		Field string  `json:"field"` // Trường đã đếm.
		Value *string `json:"value"` // Giá trị của nhóm; vắng là "không có trường này".
	} `json:"group"` // Mở một nhóm của bảng đếm.
}

// searchEvents tìm hoặc đếm sự kiện bằng câu truy vấn. Thân tới 64 KiB; actor đến từ Check,
// phạm vi chặn lấy mới cho từng lượt. Câu sai trả 400 EVENT_QUERY_INVALID kèm vị trí; lọc
// theo nhóm ngoài phạm vi trả 403, chưa bung được nhóm trả 503.
func (g *gateway) searchEvents(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := session.GetRequestId()
	var body searchBody
	contentType, _, err := mime.ParseMediaType(singleHeader(r, "Content-Type"))
	if err != nil || contentType != "application/json" || r.URL.RawQuery != "" ||
		!readJSONWithin(w, r, &body, events.MaxSearchBody) {
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	req := &es.SearchEventsRequest{
		Actor: adminActor(actor), // Danh tính và phạm vi từ Check, không nhận từ thân.
		Query: body.Query, TimeBasis: body.TimeBasis, AgentId: body.AgentID,
		ClassUid: body.ClassUID, Limit: body.Limit, Cursor: body.Cursor,
		GroupId: body.GroupID, // Cursor và kiểm toán theo nhóm đã chọn, không theo danh sách bung ở dưới.
	}
	if body.Group != nil {
		req.Group = &es.EventGroup{Field: body.Group.Field, Value: body.Group.Value}
	}
	var fromOK, toOK bool
	req.From, fromOK = bodyTime(body.From)
	req.To, toOK = bodyTime(body.To)
	if !fromOK || !toOK || body.GroupID != "" && !queryUUID(body.GroupID) {
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	if g.events == nil {
		writeAuthError(w, id, auth.Unavailable)
		return
	}
	if req.GroupIds, err = g.resolveGroupFilter(r.Context(), req.Actor, body.GroupID); err != nil {
		writeGroupFilterError(w, id, err)
		return
	}
	if req.Holds, err = g.uplinkHolds(r.Context()); err != nil {
		writeEventError(w, id, err)
		return
	}
	out, err := g.events.SearchEvents(r.Context(), req)
	if err != nil {
		writeEventError(w, id, err)
		return
	}
	if counts := out.GetCounts(); counts != nil {
		writeJSON(w, http.StatusOK, map[string]any{"counts": publicCounts(counts)})
		return
	}
	found := out.GetPage()
	if found == nil {
		writeAuthError(w, id, auth.Unavailable)
		return
	}
	page := searchPageJSON{
		Items:      make([]eventJSON, 0, len(found.GetItems())), // [] chứ không phải null.
		NextCursor: cursorJSON(found.GetNextCursor()),
		Complete:   found.GetComplete(),
		SearchedTo: eventTime(found.GetSearchedTo()),
	}
	for _, item := range found.GetItems() {
		page.Items = append(page.Items, publicEvent(item))
	}
	writeJSON(w, http.StatusOK, map[string]any{"page": page})
}

// eventCountsJSON là bảng đếm của câu có stats.
type eventCountsJSON struct {
	Field       string           `json:"field"`        // Trường sau by.
	Items       []eventCountJSON `json:"items"`        // Tối đa 1.000 nhóm, nhiều nhất trước.
	TotalGroups int64            `json:"total_groups"` // Số nhóm đạt ngưỡng.
	TotalEvents int64            `json:"total_events"` // Số sự kiện khớp điều kiện.
	Missing     int64            `json:"missing"`      // Sự kiện khớp mà không có trường này.
	From        string           `json:"from"`         // Khoảng đã đếm, UTC ba chữ số mili giây.
	To          string           `json:"to"`           // Cận trên, không tính chính nó.
}

// eventCountJSON là một nhóm của bảng đếm.
type eventCountJSON struct {
	Value string `json:"value"` // Giá trị của trường đếm, như nó nằm trong sự kiện.
	Count int64  `json:"count"` // Số sự kiện khác nhau có giá trị đó.
}

// publicCounts chuyển bảng đếm của RPC thành JSON.
func publicCounts(counts *es.EventCounts) eventCountsJSON {
	out := eventCountsJSON{
		Field: counts.GetField(), Items: make([]eventCountJSON, 0, len(counts.GetItems())), // [] chứ không phải null.
		TotalGroups: counts.GetTotalGroups(), TotalEvents: counts.GetTotalEvents(), Missing: counts.GetMissing(),
		From: eventTime(counts.GetFrom()), To: eventTime(counts.GetTo()),
	}
	for _, item := range counts.GetItems() {
		out.Items = append(out.Items, eventCountJSON{Value: item.GetValue(), Count: item.GetCount()})
	}
	return out
}

// searchPageJSON là một trang kết quả tìm.
type searchPageJSON struct {
	Items      []eventJSON `json:"items"`       // Mới nhất trước.
	NextCursor *string     `json:"next_cursor"` // null khi đã tìm hết khoảng.
	Complete   bool        `json:"complete"`    // false: hết giờ trước khi tìm hết.
	SearchedTo string      `json:"searched_to"` // Đã tìm từ cận trên về tới giờ này.
}

// bodyTime đổi một cận của thân JSON; rỗng là không đặt. Trả false khi sai RFC 3339
// hoặc lẻ dưới mili giây.
func bodyTime(value string) (*timestamppb.Timestamp, bool) {
	if value == "" {
		return nil, true
	}
	t, err := time.Parse(time.RFC3339Nano, value)
	if err != nil || t.Nanosecond()%int(time.Millisecond) != 0 {
		return nil, false
	}
	return timestamppb.New(t), true
}

// getEvent nhận ID từ tuyến đã khớp, trả chi tiết JSON chuẩn hoá từ RPC kèm các
// luật đã khớp. Tham số time tuỳ chọn là giờ phát sinh. ID hay giờ sai trả 400;
// không tìm thấy dòng được phép thì trả 404 chung.
func (g *gateway) getEvent(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("event_id")
	at, ok := eventQueryTime(r.URL.RawQuery)
	if !events.ValidEventID(id) || !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.readEvents(r.Context(), &es.ReadEventsRequest{
		Actor:     adminActor(actor),
		Query:     &es.ReadEventsRequest_EventId{EventId: id}, // Kho kiểm quyền bằng nhóm của dòng đã chọn.
		EventTime: at,                                         // Chỉ thu hẹp chỗ tìm, không cấp quyền.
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
	// Chỉ hỏi luật đã khớp sau khi Event Search cho đọc sự kiện.
	writeJSON(w, http.StatusOK, struct {
		eventJSON
		MatchedRules []matchedRuleJSON `json:"matched_rules"` // null: chưa đọc được.
	}{eventJSON: item, MatchedRules: g.matchedRules(r.Context(), actor, id)})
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
	if g.events == nil {
		return nil, status.Error(codes.Unavailable, "chưa cấu hình đường đọc sự kiện")
	}
	holds, err := g.uplinkHolds(ctx)
	if err != nil {
		return nil, err
	}
	req.Holds = holds // Ảnh chụp chỉ sống trong yêu cầu này, kể cả khi rỗng.
	return g.events.ReadEvents(ctx, req)
}

// uplinkHolds lấy ảnh chụp phạm vi chặn cho đúng một lượt đọc kho. Lỗi khi chưa cấu
// hình, không gọi được, ảnh chụp thiếu dấu hoàn tất hoặc quá trần.
func (g *gateway) uplinkHolds(ctx context.Context) (*am.GetUplinkHoldsResponse, error) {
	if g.admin == nil {
		return nil, status.Error(codes.Unavailable, "chưa cấu hình đường đọc sự kiện")
	}
	holds, err := g.admin.GetUplinkHolds(ctx, &am.GetUplinkHoldsRequest{})
	if err != nil || !holds.GetComplete() || len(holds.GetHolds()) > agents.MaxUplinkHolds {
		return nil, status.Error(codes.Unavailable, "không xác nhận được phạm vi chặn")
	}
	return holds, nil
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
	EventID     string          `json:"event_id"`       // ID logic của sự kiện (06.4 mục 2), dùng cho tuyến chi tiết.
	AgentID     string          `json:"agent_id"`       // UUID bản cài gửi sự kiện.
	Hostname    string          `json:"hostname"`       // Tên máy lúc sự kiện phát sinh, do Agent ghi.
	ClassUID    uint32          `json:"class_uid"`      // Loại OCSF; Console đổi sang nhãn tiếng Việt.
	StatusID    uint32          `json:"status_id"`      // Kết quả OCSF.
	OCSFVersion string          `json:"ocsf_version"`   // Phiên bản OCSF của bản ghi.
	Time        string          `json:"time"`           // Giờ phát sinh (đồng hồ máy cài Agent), UTC ba chữ số mili giây.
	ReceivedAt  string          `json:"received_at"`    // Giờ Agent Gateway nhận lô, cùng định dạng.
	IngestTime  string          `json:"ingest_time"`    // Giờ Event sink ghi kho lần đầu, cùng định dạng.
	OCSF        json.RawMessage `json:"ocsf,omitempty"` // OCSF đã chiếu theo danh sách trường; chỉ tuyến chi tiết có, danh sách bỏ trường này.
}

// eventSearchRPCTimeout là hạn của mỗi RPC tới Event Search: ngân sách truy
// vấn QueryTimeout của Event Search cộng một giây cho truyền lỗi và phản
// hồi RPC, để Gateway nhận lỗi quá hạn có lý do của Event Search thay vì tự
// huỷ trước.
const eventSearchRPCTimeout = events.QueryTimeout + time.Second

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
	case code == codes.InvalidArgument && reason == events.QueryInvalidReason:
		writeQueryError(w, id, err)
	case code == codes.InvalidArgument && reason == events.TooManyGroupsReason:
		writeError(w, id, http.StatusBadRequest, reason, fmt.Sprintf("Trường này có hơn %d giá trị khác nhau. Hãy chọn trường ít giá trị hơn hoặc lọc thêm.", events.MaxGroupValues))
	// Thông báo dựng từ hằng của eventsearchcontract, để đổi một giới hạn chỉ
	// sửa một chỗ phía backend.
	case code == codes.InvalidArgument && reason == events.PageLimitReason:
		writeError(w, id, http.StatusBadRequest, reason, fmt.Sprintf("Mỗi trang tối đa %d sự kiện.", events.MaxPage))
	case code == codes.InvalidArgument && reason == events.RangeLimitReason:
		writeError(w, id, http.StatusBadRequest, reason, fmt.Sprintf("Khoảng tra cứu tối đa %d ngày. Hãy thu hẹp khoảng giờ.", int(events.MaxRange.Hours()/24)))
	case code == codes.InvalidArgument && reason == events.EventNoProcessReason:
		writeError(w, id, http.StatusBadRequest, reason, "Sự kiện này không gắn tiến trình nào nên không có cây tiến trình.")
	case code == codes.InvalidArgument:
		writeAuthError(w, id, auth.InvalidRequest)
	case code == codes.NotFound:
		writeError(w, id, http.StatusNotFound, "NOT_FOUND", "Không tìm thấy đối tượng.")
	case code == codes.ResourceExhausted && reason == events.UserLimitReason:
		writeError(w, id, http.StatusTooManyRequests, reason, fmt.Sprintf("Mỗi tài khoản được chạy tối đa %d lượt tra cứu đồng thời.", events.MaxUserQueries))
	case code == codes.ResourceExhausted && reason == events.GlobalLimitReason:
		writeError(w, id, http.StatusTooManyRequests, reason, fmt.Sprintf("Hệ thống đã có %d lượt tra cứu đồng thời.", events.MaxGlobalQueries))
	case code == codes.DeadlineExceeded:
		writeError(w, id, http.StatusServiceUnavailable, events.TimeoutReason, fmt.Sprintf("Lượt tra cứu vượt quá %d giây. Hãy thu hẹp khoảng giờ hoặc chọn thêm loại sự kiện.", int(events.QueryTimeout.Seconds())))
	default:
		writeAuthError(w, id, auth.Unavailable)
	}
}

// writeQueryError trả 400 với chỗ sai của câu truy vấn lấy từ detail của lỗi.
func writeQueryError(w http.ResponseWriter, id string, err error) {
	problems := []queryProblemJSON{}
	for _, detail := range status.Convert(err).Details() {
		if p, ok := detail.(*es.QueryProblem); ok {
			problems = append(problems, publicProblem(p))
		}
	}
	w.Header().Set("Cache-Control", "no-store") // Phản hồi lỗi gắn với một phiên.
	writeJSON(w, http.StatusBadRequest, ruleErrorJSON{
		Code: events.QueryInvalidReason, Message: "Câu truy vấn chưa dùng được.", RequestID: id, Problems: problems,
	})
}
