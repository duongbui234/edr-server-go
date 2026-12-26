package apigateway

// Sự kiện gốc của một cảnh báo (06.19 mục 6.4, 9.2). Gateway ghép ba phía: Alert
// Management cho biết cảnh báo có trong phạm vi người xem và sự kiện mẫu nào,
// Detection engine cho danh sách đủ, Event Search cho nội dung. Gateway không
// lưu gì.

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	alerts "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	rules "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	events "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// Ba tình trạng của một sự kiện trong cảnh báo (06.19 mục 6.4).
const (
	sourceReadable   = "readable"   // Event Search trả được nội dung.
	sourceExpired    = "expired"    // Đã quá hạn lưu: không còn trong kho.
	sourceUnreadable = "unreadable" // Còn hạn mà kho không trả, thường do đang bị chặn sau khôi phục.
)

// expiryTolerance là dung sai giữa đồng hồ Gateway và đồng hồ Event Search khi
// gọi một sự kiện không đọc được là "đã quá hạn lưu". Event Search ẩn dòng sớm
// hơn hạn một khoảng EDR_EVENT_SEARCH_MAX_CLOCK_SKEW (mặc định 5 giây), nên
// thiếu dung sai thì sự kiện vừa hết hạn hiện thành "chưa đọc được".
const expiryTolerance = time.Minute

// alertEventsPage là số sự kiện của một trang "Xem tất cả".
const alertEventsPage = events.MaxEventRefs

// sourceEventJSON là một sự kiện của cảnh báo. Ba trường đầu và hạn lưu có kể cả
// khi không đọc được nội dung.
type sourceEventJSON struct {
	EventID       string  `json:"event_id"`
	AgentID       string  `json:"agent_id"`       // Bản cài gửi sự kiện.
	Time          string  `json:"time"`           // Giờ phát sinh.
	ExpiresAt     string  `json:"expires_at"`     // Hạn lưu trong kho.
	DispositionID *uint32 `json:"disposition_id"` // Lớp bảo vệ trên máy đã làm gì; null khi không biết. "Xem tất cả" luôn null: sổ khớp không lưu (06.19 mục 6.4).
	State         string  `json:"state"`          // readable, expired hoặc unreadable.
	// QuarantineItemID là mục cách ly mà sự kiện nói tới, để mở hộp khôi phục (LLD 9.4 mục 10). null khi sự kiện
	// không nói tới mục nào, Agent bản cũ không gửi, mã sai khuôn, hoặc chưa đọc được sự kiện.
	QuarantineItemID *string    `json:"quarantine_item_id"`
	Event            *eventJSON `json:"event"` // Nội dung tóm tắt; null khi không đọc được.
}

// alertInScope kiểm ID trên đường dẫn và hỏi Alert Management hồ sơ cảnh báo
// theo phạm vi của người xem. Khi không được đọc tiếp thì đã viết lỗi vào w và
// trả false: 400 khi ID sai, 404 khi không có hoặc ngoài phạm vi.
func (g *gateway) alertInScope(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) (*alertsv1.GetAlertResponse, bool) {
	id := r.PathValue("alert_id")
	if !alerts.ValidAlertID(id) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return nil, false
	}
	out, err := g.alerts.GetAlert(r.Context(), &alertsv1.GetAlertRequest{Actor: adminActor(actor), AlertId: id})
	if err != nil {
		writeAlertError(w, session.GetRequestId(), err)
		return nil, false
	}
	return out, true
}

// getAlertEvents trả tối đa 50 sự kiện mẫu của cảnh báo kèm tình trạng đọc của
// từng cái. Kho không đọc được thì trả lỗi như tra cứu sự kiện, không trả danh
// sách thiếu.
func (g *gateway) getAlertEvents(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	detail, ok := g.alertInScope(w, r, session, actor)
	if !ok {
		return
	}
	items := make([]sourceEventJSON, 0, len(detail.GetEvents()))
	refs := make([]*es.EventRef, 0, len(detail.GetEvents()))
	expires := make([]*timestamppb.Timestamp, 0, len(detail.GetEvents()))
	for _, e := range detail.GetEvents() {
		items = append(items, sourceEventJSON{
			EventID: e.GetEventId(), AgentID: e.GetAgentId(), Time: eventTime(e.GetTime()), ExpiresAt: eventTime(e.GetExpiresAt()),
			DispositionID: e.DispositionId, // nil thành null: chưa biết, khác "chỉ ghi nhận".
		})
		// ID kèm giờ phát sinh để Event Search khỏi tìm cả kho.
		refs = append(refs, &es.EventRef{EventId: e.GetEventId(), Time: e.GetTime()})
		expires = append(expires, e.GetExpiresAt())
	}
	if err := g.readSources(r.Context(), actor, items, refs, expires); err != nil {
		writeEventError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Items []sourceEventJSON `json:"items"`
	}{Items: items})
}

// getAlertMatches trả một trang mọi sự kiện của cảnh báo, lấy từ sổ khớp của
// Detection engine. Tham số duy nhất là cursor của trang trước.
func (g *gateway) getAlertMatches(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := session.GetRequestId()
	query, err := url.ParseQuery(r.URL.RawQuery)
	cursor := query.Get("cursor")
	if err != nil || len(query) > 1 || (len(query) == 1 && (len(query["cursor"]) != 1 || cursor == "")) {
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	// Kiểm phạm vi cảnh báo trước: người ngoài phạm vi không được dò sổ khớp.
	if _, ok := g.alertInScope(w, r, session, actor); !ok {
		return
	}
	if g.rules == nil {
		writeAuthError(w, id, auth.Unavailable)
		return
	}
	out, err := g.rules.ListMatches(r.Context(), &dev1.ListMatchesRequest{
		Actor:  adminActor(actor), // Detection engine chỉ trả dòng thuộc phạm vi nhóm này.
		By:     &dev1.ListMatchesRequest_AlertId{AlertId: r.PathValue("alert_id")},
		Limit:  alertEventsPage,
		Cursor: cursor,
	})
	if status.Code(err) == codes.InvalidArgument {
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	if err != nil {
		writeAuthError(w, id, auth.Unavailable)
		return
	}
	items := make([]sourceEventJSON, 0, len(out.GetMatches()))
	refs := make([]*es.EventRef, 0, len(out.GetMatches()))
	expires := make([]*timestamppb.Timestamp, 0, len(out.GetMatches()))
	for _, m := range out.GetMatches() {
		items = append(items, sourceEventJSON{
			EventID: m.GetEventId(), AgentID: m.GetAgentId(), // Sự kiện nào, của bản cài nào.
			Time: eventTime(m.GetEventTime()), ExpiresAt: eventTime(m.GetEventExpiresAt()), // Giờ phát sinh và hạn lưu, có cả khi không đọc được nội dung.
		})
		// Như tuyến sự kiện mẫu: ID kèm giờ phát sinh.
		refs = append(refs, &es.EventRef{EventId: m.GetEventId(), Time: m.GetEventTime()})
		expires = append(expires, m.GetEventExpiresAt())
	}
	if err := g.readSources(r.Context(), actor, items, refs, expires); err != nil {
		writeEventError(w, id, err)
		return
	}
	writeJSON(w, http.StatusOK, adminPageJSON[sourceEventJSON]{Items: items, NextCursor: cursorJSON(out.GetNextCursor())})
}

// readSources đọc nội dung các sự kiện refs bằng một lượt và điền State, Event
// vào items. items, refs và expires cùng thứ tự. Không có sự kiện nào thì không
// chạm kho. Trả lỗi của readEvents.
func (g *gateway) readSources(ctx context.Context, actor *iam.CheckedIdentity, items []sourceEventJSON, refs []*es.EventRef, expires []*timestamppb.Timestamp) error {
	if len(refs) == 0 {
		return nil
	}
	out, err := g.readEvents(ctx, &es.ReadEventsRequest{
		Actor: adminActor(actor), // Event Search kiểm phạm vi nhóm lần nữa trên từng dòng.
		Query: &es.ReadEventsRequest_Refs{Refs: &es.EventRefs{Items: refs}},
	})
	if err != nil {
		return err
	}
	found := make(map[string]*es.EventItem, len(out.GetItems()))
	for _, item := range out.GetItems() {
		found[item.GetEventId()] = item
	}
	deadline := g.now().Add(expiryTolerance)
	for i := range items {
		switch item := found[items[i].EventID]; {
		case item != nil:
			public := publicEvent(item)
			items[i].State, items[i].Event = sourceReadable, &public
			// Agent Management bỏ mục có mã sai khuôn, nên mã như vậy không khôi phục được gì.
			if id := item.GetQuarantineItemId(); validItemID(id) {
				items[i].QuarantineItemID = &id
			}
		case expires[i].IsValid() && !expires[i].AsTime().After(deadline):
			items[i].State = sourceExpired
		default:
			items[i].State = sourceUnreadable
		}
	}
	return nil
}

// matchedRuleJSON là một luật đã khớp sự kiện.
type matchedRuleJSON struct {
	RuleID      string  `json:"rule_id"`      // Để Console mở trang luật.
	RuleName    string  `json:"rule_name"`    // Tên hiện cho người xem.
	RuleVersion uint32  `json:"rule_version"` // Phiên bản lúc khớp.
	AlertID     *string `json:"alert_id"`     // Cảnh báo chứa lần khớp; null khi luật đang Chạy thử.
	MatchedAt   string  `json:"matched_at"`   // Giờ Detection engine ghi lần khớp.
}

// matchedRulesTimeout là hạn hỏi sổ khớp. Danh sách luật chỉ là thông tin kèm
// theo, nên Detection engine chậm không được làm trang sự kiện đứng theo.
const matchedRulesTimeout = 2 * time.Second

// matchedRules trả các luật đã khớp sự kiện event trong phạm vi của actor. Trả
// nil khi không hỏi được, để người xem phân biệt "chưa đọc được" với "không luật
// nào khớp" (danh sách rỗng).
func (g *gateway) matchedRules(ctx context.Context, actor *iam.CheckedIdentity, event string) []matchedRuleJSON {
	if g.rules == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, matchedRulesTimeout)
	defer cancel()
	out, err := g.rules.ListMatches(ctx, &dev1.ListMatchesRequest{
		Actor: adminActor(actor), // Detection engine chỉ trả lần khớp thuộc phạm vi nhóm này.
		By:    &dev1.ListMatchesRequest_EventId{EventId: event},
		// Hỏi đúng trần: bỏ trống thì Detection engine trả 50, ít hơn số luật được bật,
		// và danh sách bị cắt mà người xem không biết.
		Limit: rules.MaxListMatches,
	})
	if err != nil {
		return nil
	}
	matched := make([]matchedRuleJSON, 0, len(out.GetMatches()))
	for _, m := range out.GetMatches() {
		item := matchedRuleJSON{
			RuleID: m.GetRuleId(), RuleName: m.GetRuleName(), // Luật nào, để hiện và mở được.
			RuleVersion: m.GetRuleVersion(), MatchedAt: eventTime(m.GetMatchedAt()), // Bản nào của luật khớp và lúc nào.
		}
		if id := m.GetAlertId(); id != "" { // Rỗng là lần khớp của Chạy thử: không có cảnh báo để mở.
			item.AlertID = &id
		}
		matched = append(matched, item)
	}
	return matched
}

// eventQueryTime đọc tham số time của tuyến chi tiết sự kiện: giờ phát sinh mà
// trang đã biết, để Event Search khỏi tìm ID trong cả bảng. Query rỗng cho
// (nil, true). Trả false khi có tham số khác hoặc giờ sai khuôn.
func eventQueryTime(raw string) (*timestamppb.Timestamp, bool) {
	if raw == "" {
		return nil, true
	}
	query, err := url.ParseQuery(raw)
	if err != nil || len(query) != 1 || len(query["time"]) != 1 {
		return nil, false
	}
	at, err := time.Parse(time.RFC3339Nano, query.Get("time"))
	if err != nil || at.Nanosecond()%int(time.Millisecond) != 0 {
		return nil, false
	}
	return timestamppb.New(at), true
}
