package apigateway_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// sourceStore giả Event Search: trả đúng các dòng đặt sẵn và ghi lại yêu cầu.
type sourceStore struct {
	es.EventSearchServiceClient
	items []*es.EventItem       // Sự kiện đọc được.
	err   error                 // Lỗi trả thay cho items, nếu có.
	last  *es.ReadEventsRequest // Yêu cầu gần nhất; nil là Gateway chưa đọc kho.
}

// ReadEvents lưu yêu cầu rồi trả items và err đã đặt.
func (c *sourceStore) ReadEvents(_ context.Context, in *es.ReadEventsRequest, _ ...grpc.CallOption) (*es.ReadEventsResponse, error) {
	c.last = in
	if c.err != nil {
		return nil, c.err
	}
	return &es.ReadEventsResponse{Items: c.items}, nil
}

// matchBook giả Detection engine cho ListMatches.
type matchBook struct {
	dev1.DetectionEngineServiceClient
	response *dev1.ListMatchesResponse // Trang trả về.
	err      error                     // Lỗi trả thay cho trang, nếu có.
	last     *dev1.ListMatchesRequest  // Yêu cầu gần nhất; nil là Gateway chưa hỏi.
}

// ListMatches lưu yêu cầu rồi trả response và err đã đặt.
func (c *matchBook) ListMatches(_ context.Context, in *dev1.ListMatchesRequest, _ ...grpc.CallOption) (*dev1.ListMatchesResponse, error) {
	c.last = in
	return c.response, c.err
}

// sourceNow là giờ của Gateway trong các bài này.
var sourceNow = time.Date(2026, 12, 23, 3, 0, 0, 0, time.UTC)

// sourceGateway dựng Gateway với đủ bốn phía giả và trả hàm gọi GET.
func sourceGateway(t *testing.T, alerts alertsv1.AlertManagementServiceClient, store es.EventSearchServiceClient, book dev1.DetectionEngineServiceClient) func(path string) *httptest.ResponseRecorder {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	auth := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "read_only", action: "events.read"}
	holds := &holdClient{response: &am.GetUplinkHoldsResponse{Complete: true}}
	options := []apigateway.Option{apigateway.WithAlertManagement(alerts), apigateway.WithEventSearch(store),
		apigateway.WithClock(func() time.Time { return sourceNow })}
	if book != nil {
		options = append(options, apigateway.WithDetectionEngine(book))
	}
	handler, err := apigateway.NewHandler(auth, holds, "https://console.test", dist, options...)
	require.NoError(t, err)
	return func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}
}

var (
	readableID   = strings.Repeat("a1", 32)
	expiredID    = strings.Repeat("b2", 32)
	unreadableID = strings.Repeat("c3", 32)
	sourceAgent  = "7dcff4ce-88bf-463e-8482-e9bf56ed7af1"
)

// storeItem là một dòng Event Search trả cho sự kiện id phát sinh lúc at.
func storeItem(id string, at time.Time) *es.EventItem {
	return &es.EventItem{EventId: id, AgentId: sourceAgent, Hostname: "KT-05", ClassUid: 1007, StatusId: 1, OcsfVersion: "1.4.0",
		Time: timestamppb.New(at), ReceivedAt: timestamppb.New(at), IngestTime: timestamppb.New(at)}
}

// eventJSONOf là JSON của storeItem(id, 02:00:00).
func eventJSONOf(id string) string {
	return `{"event_id":"` + id + `","agent_id":"` + sourceAgent + `","hostname":"KT-05","class_uid":1007,"status_id":1,
		"ocsf_version":"1.4.0","time":"2026-12-23T02:00:00.000Z","received_at":"2026-12-23T02:00:00.000Z","ingest_time":"2026-12-23T02:00:00.000Z"}`
}

// TestAlertEventsSayWhetherEachCanBeRead: mỗi sự kiện mẫu mang một trong ba tình
// trạng, và nội dung đọc bằng ID kèm giờ phát sinh (06.19 mục 6.4).
func TestAlertEventsSayWhetherEachCanBeRead(t *testing.T) {
	at := time.Date(2026, 12, 23, 2, 0, 0, 0, time.UTC)
	event := func(id string, expires time.Time) *alertsv1.AlertEvent {
		return &alertsv1.AlertEvent{EventId: id, AgentId: sourceAgent, Time: timestamppb.New(at), ExpiresAt: timestamppb.New(expires)}
	}
	first := event(readableID, at.Add(7*24*time.Hour))
	disposition := uint32(3)
	first.DispositionId = &disposition
	client := &alertClient{detail: &alertsv1.GetAlertResponse{Alert: sampleAlert, Events: []*alertsv1.AlertEvent{
		first,
		event(expiredID, sourceNow.Add(-time.Hour)),
		event(unreadableID, sourceNow.Add(time.Hour)),
	}}}
	store := &sourceStore{items: []*es.EventItem{storeItem(readableID, at)}}
	get := sourceGateway(t, client, store, nil)

	w := get("/api/v1/alerts/" + sampleID + "/events")

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"items":[
		{"event_id":"`+readableID+`","agent_id":"`+sourceAgent+`","time":"2026-12-23T02:00:00.000Z","expires_at":"2026-12-30T02:00:00.000Z",
		 "disposition_id":3,"state":"readable","quarantine_item_id":null,"event":`+eventJSONOf(readableID)+`},
		{"event_id":"`+expiredID+`","agent_id":"`+sourceAgent+`","time":"2026-12-23T02:00:00.000Z","expires_at":"2026-12-23T02:00:00.000Z",
		 "disposition_id":null,"state":"expired","quarantine_item_id":null,"event":null},
		{"event_id":"`+unreadableID+`","agent_id":"`+sourceAgent+`","time":"2026-12-23T02:00:00.000Z","expires_at":"2026-12-23T04:00:00.000Z",
		 "disposition_id":null,"state":"unreadable","quarantine_item_id":null,"event":null}]}`, w.Body.String())
	require.Equal(t, sampleID, client.get.GetAlertId(), "kiểm phạm vi cảnh báo trước khi đọc kho")
	refs := store.last.GetRefs().GetItems()
	require.Len(t, refs, 3)
	require.Equal(t, readableID, refs[0].GetEventId())
	require.Equal(t, at, refs[0].GetTime().AsTime())
	require.Equal(t, []string{"fa20ef1f-b339-4a30-a6bf-674c8416b2e2"}, store.last.GetActor().GetGroupIds())
	require.True(t, store.last.GetHolds().GetComplete(), "phạm vi đang chặn đi kèm lượt đọc")

	// Cảnh báo không có sự kiện thì không đọc kho.
	client.detail, store.last = &alertsv1.GetAlertResponse{Alert: sampleAlert}, nil
	w = get("/api/v1/alerts/" + sampleID + "/events")
	require.JSONEq(t, `{"items":[]}`, w.Body.String())
	require.Nil(t, store.last)

	// Ngoài phạm vi: cùng 404 như chi tiết, và không đọc kho.
	client.err = rpcerr.New(codes.NotFound, "alert-management.edr", "ALERT_NOT_FOUND", "không thấy")
	w = get("/api/v1/alerts/" + sampleID + "/events")
	require.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
	require.Nil(t, store.last)

	// Kho hỏng: trả lỗi, không trả danh sách trông như "không có gì".
	client.err, client.detail = nil, &alertsv1.GetAlertResponse{Alert: sampleAlert, Events: []*alertsv1.AlertEvent{first}}
	store.err = status.Error(codes.Unavailable, "kho dừng")
	w = get("/api/v1/alerts/" + sampleID + "/events")
	require.Equal(t, http.StatusServiceUnavailable, w.Code, w.Body.String())

	require.Equal(t, http.StatusBadRequest, get("/api/v1/alerts/abc/events").Code)
	require.Equal(t, http.StatusBadRequest, get("/api/v1/alerts/"+sampleID+"/events?limit=1").Code)
}

// TestAlertEventsCarryTheQuarantineItem: sự kiện mẫu có tệp bị cách ly mang mã mục, ở cả hai tuyến, để trang cảnh
// báo mở được hộp khôi phục (LLD 9.4 mục 8.4, 10). Mã do Agent gửi mà sai khuôn thì coi như không có: Agent
// Management đã bỏ mục đó, nên nút khôi phục chỉ dẫn tới lỗi.
func TestAlertEventsCarryTheQuarantineItem(t *testing.T) {
	at := time.Date(2026, 12, 23, 2, 0, 0, 0, time.UTC)
	for name, tt := range map[string]struct{ stored, want string }{
		"có mã":                  {sampleItem, `"quarantine_item_id":"` + sampleItem + `"`},
		"không có":               {"", `"quarantine_item_id":null`},
		"mã 129 ký tự":           {strings.Repeat("a", 129), `"quarantine_item_id":null`},
		"mã có ký tự xuống dòng": {"a\nb", `"quarantine_item_id":null`},
	} {
		t.Run(name, func(t *testing.T) {
			item := storeItem(readableID, at)
			item.ClassUid, item.QuarantineItemId = 2004, tt.stored
			client := &alertClient{detail: &alertsv1.GetAlertResponse{Alert: sampleAlert, Events: []*alertsv1.AlertEvent{
				{EventId: readableID, AgentId: sourceAgent, Time: timestamppb.New(at), ExpiresAt: timestamppb.New(at.Add(time.Hour))}}}}
			book := &matchBook{response: &dev1.ListMatchesResponse{Matches: []*dev1.Match{{EventId: readableID, AgentId: sourceAgent, EventTime: timestamppb.New(at)}}}}
			get := sourceGateway(t, client, &sourceStore{items: []*es.EventItem{item}}, book)
			for _, route := range []string{"/events", "/matches"} {
				w := get("/api/v1/alerts/" + sampleID + route)
				require.Equal(t, http.StatusOK, w.Code, w.Body.String())
				require.Contains(t, w.Body.String(), tt.want, route)
			}
		})
	}
}

// TestAlertMatchesPageOverEveryEvent: "Xem tất cả" lấy một trang từ sổ khớp rồi
// đọc nội dung cùng cách.
func TestAlertMatchesPageOverEveryEvent(t *testing.T) {
	at := time.Date(2026, 12, 23, 2, 0, 0, 0, time.UTC)
	match := func(id string, expires time.Time) *dev1.Match {
		return &dev1.Match{EventId: id, AgentId: sourceAgent, EventTime: timestamppb.New(at), EventExpiresAt: timestamppb.New(expires)}
	}
	client := &alertClient{detail: &alertsv1.GetAlertResponse{Alert: sampleAlert}}
	store := &sourceStore{items: []*es.EventItem{storeItem(readableID, at)}}
	book := &matchBook{response: &dev1.ListMatchesResponse{
		Matches:    []*dev1.Match{match(readableID, at.Add(7*24*time.Hour)), match(expiredID, sourceNow)},
		NextCursor: "trang-2",
	}}
	get := sourceGateway(t, client, store, book)

	w := get("/api/v1/alerts/" + sampleID + "/matches?cursor=trang-1")

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"items":[
		{"event_id":"`+readableID+`","agent_id":"`+sourceAgent+`","time":"2026-12-23T02:00:00.000Z","expires_at":"2026-12-30T02:00:00.000Z",
		 "disposition_id":null,"state":"readable","quarantine_item_id":null,"event":`+eventJSONOf(readableID)+`},
		{"event_id":"`+expiredID+`","agent_id":"`+sourceAgent+`","time":"2026-12-23T02:00:00.000Z","expires_at":"2026-12-23T03:00:00.000Z",
		 "disposition_id":null,"state":"expired","quarantine_item_id":null,"event":null}],"next_cursor":"trang-2"}`, w.Body.String())
	require.Equal(t, sampleID, client.get.GetAlertId())
	require.Equal(t, sampleID, book.last.GetAlertId())
	require.EqualValues(t, 50, book.last.GetLimit())
	require.Equal(t, "trang-1", book.last.GetCursor())
	require.Len(t, store.last.GetRefs().GetItems(), 2)

	book.response, store.last = &dev1.ListMatchesResponse{}, nil
	w = get("/api/v1/alerts/" + sampleID + "/matches")
	require.JSONEq(t, `{"items":[],"next_cursor":null}`, w.Body.String())
	require.Nil(t, store.last)

	book.err = status.Error(codes.Unavailable, "engine dừng")
	require.Equal(t, http.StatusServiceUnavailable, get("/api/v1/alerts/"+sampleID+"/matches").Code)
	book.err = status.Error(codes.InvalidArgument, "cursor sai")
	require.Equal(t, http.StatusBadRequest, get("/api/v1/alerts/"+sampleID+"/matches?cursor=x").Code)
	require.Equal(t, http.StatusBadRequest, get("/api/v1/alerts/"+sampleID+"/matches?limit=200").Code)

	book.err, client.err = nil, rpcerr.New(codes.NotFound, "alert-management.edr", "ALERT_NOT_FOUND", "không thấy")
	book.last = nil
	require.Equal(t, http.StatusNotFound, get("/api/v1/alerts/"+sampleID+"/matches").Code)
	require.Nil(t, book.last, "ngoài phạm vi thì không hỏi sổ khớp")

	without := sourceGateway(t, &alertClient{detail: &alertsv1.GetAlertResponse{Alert: sampleAlert}}, store, nil)
	require.Equal(t, http.StatusServiceUnavailable, without("/api/v1/alerts/"+sampleID+"/matches").Code)
}

// TestGetEventTakesItsTimeAndListsMatchedRules: chi tiết sự kiện nhận giờ phát
// sinh để kho khỏi tìm cả bảng, và kèm các luật đã khớp.
func TestGetEventTakesItsTimeAndListsMatchedRules(t *testing.T) {
	at := time.Date(2026, 12, 23, 2, 0, 0, 0, time.UTC)
	item := storeItem(readableID, at)
	item.OcsfJson = []byte(`{"class_uid":1007}`)
	store := &sourceStore{items: []*es.EventItem{item}}
	book := &matchBook{response: &dev1.ListMatchesResponse{Matches: []*dev1.Match{
		{RuleId: "896b78b8-0000-4000-8000-000000000001", RuleVersion: 2, RuleName: "Dò mật khẩu", AlertId: sampleID, MatchedAt: timestamppb.New(sourceNow)},
		{RuleId: "896b78b8-0000-4000-8000-000000000002", RuleVersion: 1, RuleName: "Luật thử", MatchedAt: timestamppb.New(sourceNow)},
	}}}
	get := sourceGateway(t, &alertClient{}, store, book)

	w := get("/api/v1/events/" + readableID + "?time=2026-12-23T02:00:00.000Z")

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, at, store.last.GetEventTime().AsTime())
	require.Equal(t, readableID, book.last.GetEventId())
	require.EqualValues(t, 200, book.last.GetLimit(), "không để trang mặc định cắt mất luật đã khớp")
	require.JSONEq(t, `{"event_id":"`+readableID+`","agent_id":"`+sourceAgent+`","hostname":"KT-05","class_uid":1007,"status_id":1,
		"ocsf_version":"1.4.0","time":"2026-12-23T02:00:00.000Z","received_at":"2026-12-23T02:00:00.000Z",
		"ingest_time":"2026-12-23T02:00:00.000Z","ocsf":{"class_uid":1007},"matched_rules":[
		{"rule_id":"896b78b8-0000-4000-8000-000000000001","rule_name":"Dò mật khẩu","rule_version":2,"alert_id":"`+sampleID+`","matched_at":"2026-12-23T03:00:00.000Z"},
		{"rule_id":"896b78b8-0000-4000-8000-000000000002","rule_name":"Luật thử","rule_version":1,"alert_id":null,"matched_at":"2026-12-23T03:00:00.000Z"}]}`, w.Body.String())

	// Không có giờ vẫn đọc được; Detection engine dừng thì nói "chưa đọc được" bằng null.
	book.err = status.Error(codes.Unavailable, "engine dừng")
	w = get("/api/v1/events/" + readableID)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Nil(t, store.last.GetEventTime())
	require.Contains(t, w.Body.String(), `"matched_rules":null`)

	for _, query := range []string{"?time=hôm+qua", "?time=", "?from=2026-12-23T02:00:00Z"} {
		require.Equal(t, http.StatusBadRequest, get("/api/v1/events/"+readableID+query).Code, query)
	}
}
