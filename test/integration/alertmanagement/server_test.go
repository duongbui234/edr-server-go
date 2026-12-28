package alertmanagement_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/alertmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// client mở cổng gRPC của Alert Management trên kho của test và trả client của service cảnh báo.
func (l *lab) client(t *testing.T) alertsv1.AlertManagementServiceClient {
	t.Helper()
	return alertsv1.NewAlertManagementServiceClient(l.conn(t))
}

// conn mở cổng gRPC của Alert Management trên kho của test và trả kết nối tới nó.
// Server dựng bằng đúng hàm của dịch vụ và client trình chứng chỉ API
// Gateway, nên mọi lời gọi đi qua mTLS và bảng quyền RPC như chạy thật; bufconn chỉ
// thay đường mạng.
func (l *lab) conn(t *testing.T) *grpc.ClientConn {
	t.Helper()
	_, load := internalIdentities(t)
	listener := bufconn.Listen(1 << 20)
	server := alertmanagement.NewGRPCServer(l.store, load(mtls.AlertManagement), logger(t))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///alert-management",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(credentials.NewTLS(load(mtls.APIGateway).ClientTLS(mtls.AlertManagement))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// everyGroup là người xem có toàn bộ nhóm, như mọi tài khoản ở bản 01/04.
func everyGroup() *am.AdminActor {
	return &am.AdminActor{UserId: uuid.NewString(), Role: "soc_analyst", Ip: "192.0.2.7", AllGroups: true}
}

// alertNumbers đổi danh sách cảnh báo trả về thành số thứ tự đã dùng ở newMessage.
func alertNumbers(alerts []*alertsv1.Alert) []int {
	numbers := map[string]int{}
	for n := range 100 {
		numbers[alertID(n).String()] = n
	}
	out := []int{}
	for _, a := range alerts {
		out = append(out, numbers[a.GetAlertId()])
	}
	return out
}

// TestListAlertsNewestReceivedFirst kiểm danh sách sắp theo giờ nhận, không theo
// giờ phát sinh: Máy sai đồng hồ năm 2031 không được đứng đầu mãi, còn cảnh báo cũ
// vừa có bản tin mới phải lên đầu.
func TestListAlertsNewestReceivedFirst(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	future := time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC)
	l.apply(t,
		newMessage(t, 1, nil),
		newMessage(t, 2, func(m *alertcontract.Message) { m.FirstSeen, m.LastSeen = future, future }),
		newMessage(t, 3, nil),
		newMessage(t, 1, func(m *alertcontract.Message) {
			m.Count, m.Partial = 4, true
			m.LastSeen = baseDay.Add(time.Minute)
			m.Agents = []alertcontract.Agent{
				{ID: agentID(1), GroupID: groupA, Hostname: "KT-01", LastSeen: baseDay},
				{ID: agentID(2), GroupID: groupB, Hostname: "KT-02", LastSeen: baseDay.Add(time.Minute)},
			}
		}))

	page, err := l.client(t).ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: everyGroup()})
	require.NoError(t, err)
	require.Equal(t, []int{1, 3, 2}, alertNumbers(page.GetAlerts()))
	require.Empty(t, page.GetNextCursor())

	first := page.GetAlerts()[0]
	require.Equal(t, alertsv1.AlertSource_ALERT_SOURCE_RULE, first.GetSource())
	require.Equal(t, ruleID.String(), first.GetRuleId())
	require.EqualValues(t, 1, first.GetRuleVersion())
	require.Equal(t, "Đăng nhập sai nhiều lần", first.GetTitle())
	require.Equal(t, []string{"T1110"}, first.GetAttack())
	require.EqualValues(t, 3, first.GetSeverityId())
	require.EqualValues(t, 40, first.GetRiskScore())
	require.Equal(t, []string{"src_endpoint.ip"}, first.GetEntityFields())
	require.Equal(t, "198.51.100.1", first.GetEntityValue())
	require.EqualValues(t, 5, first.GetEventCount())
	require.True(t, first.GetPartial())
	require.Equal(t, baseDay, first.GetFirstSeenAt().AsTime())
	require.Equal(t, baseDay.Add(time.Minute), first.GetLastSeenAt().AsTime())
	require.WithinDuration(t, time.Now(), first.GetLastReceivedAt().AsTime(), time.Minute)
	require.Equal(t, alertsv1.AlertStatus_ALERT_STATUS_NEW, first.GetStatus())
	require.EqualValues(t, 1, first.GetStatusSeq())
	require.Nil(t, first.EventsAfterClose, "cảnh báo đang mở không có số lần sau khi đóng")
	require.EqualValues(t, 2, first.GetAgentCount())
	require.Equal(t, "KT-02", first.GetLatestHostname(), "Máy thấy gần nhất")
}

// TestListAlertsPages kiểm lật trang không sót và không lặp, kể cả khi nhiều cảnh
// báo có cùng giờ nhận tới từng micro giây, và khi một cảnh báo nhảy lên đầu giữa
// hai lần lật.
func TestListAlertsPages(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	for n := range 7 {
		l.apply(t, newMessage(t, n, nil))
	}
	// Ba cảnh báo cùng giờ nằm vắt qua ranh giới trang: thứ tự phải do alert_id quyết.
	l.exec(t, "UPDATE alert SET last_received_at = '2026-12-21 03:00:00.123456+00' WHERE alert_id = ANY ($1)",
		[][]byte{idBytes(2), idBytes(3), idBytes(4)})
	client := l.client(t)
	all, err := client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: everyGroup()})
	require.NoError(t, err)
	want := alertNumbers(all.GetAlerts())
	require.Len(t, want, 7)
	require.ElementsMatch(t, []int{2, 3, 4}, want[4:], "ba cảnh báo cũ nhất")

	var got []int
	cursor := ""
	for range 4 { // 2 + 2 + 2 + 1.
		page, err := client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: everyGroup(), Limit: 2, Cursor: cursor})
		require.NoError(t, err)
		got = append(got, alertNumbers(page.GetAlerts())...)
		if cursor = page.GetNextCursor(); cursor == "" {
			break
		}
		if len(got) == 2 {
			l.apply(t, newMessage(t, want[1], nil)) // Dòng đã xem có bản tin mới: lên đầu, không hiện lại ở trang sau.
		}
	}
	require.Equal(t, want, got)
	require.Empty(t, cursor, "trang cuối không có mốc")
}

// idBytes trả alert_id dạng byte của cảnh báo thứ n, để viết câu SQL chuẩn bị dữ liệu.
func idBytes(n int) []byte { id := alertID(n); return id[:] }

// close đặt cảnh báo thứ n sang trạng thái đã đóng như khi SOC đóng nó lúc này.
// Việc đổi trạng thái qua API thuộc phần khác nên ở đây ghi thẳng database.
func (l *lab) close(t *testing.T, n int, status string) {
	t.Helper()
	l.exec(t, `UPDATE alert SET status = $2, status_seq = status_seq + 1, status_changed_at = now(),
		events_at_close = event_count, messages_at_close = message_count WHERE alert_id = $1`, idBytes(n), status)
}

// TestListAlertsFiltersStatus kiểm bộ lọc trạng thái mà trang Cảnh báo mở sẵn, và
// số lần thêm sau khi đóng của cảnh báo còn tiếp diễn.
func TestListAlertsFiltersStatus(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	for n := 1; n <= 4; n++ {
		l.apply(t, newMessage(t, n, nil))
	}
	l.exec(t, "UPDATE alert SET status = 'in_progress', status_seq = 2, status_changed_at = now() WHERE alert_id = $1", idBytes(2))
	l.close(t, 3, "resolved")
	l.close(t, 4, "false_positive")
	l.apply(t, newMessage(t, 3, func(m *alertcontract.Message) { m.Count = 6 }))

	client := l.client(t)
	list := func(statuses ...alertsv1.AlertStatus) []*alertsv1.Alert {
		t.Helper()
		page, err := client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{
			Actor: everyGroup(), Filter: &alertsv1.AlertFilter{Statuses: statuses},
		})
		require.NoError(t, err)
		return page.GetAlerts()
	}
	const (
		isNew, inProgress = alertsv1.AlertStatus_ALERT_STATUS_NEW, alertsv1.AlertStatus_ALERT_STATUS_IN_PROGRESS
		resolved, wrong   = alertsv1.AlertStatus_ALERT_STATUS_RESOLVED, alertsv1.AlertStatus_ALERT_STATUS_FALSE_POSITIVE
	)
	require.Equal(t, []int{2, 1}, alertNumbers(list(isNew, inProgress)), "chưa đóng")
	require.Equal(t, []int{3, 4, 2, 1}, alertNumbers(list()), "không lọc")
	require.Equal(t, []int{3, 2}, alertNumbers(list(inProgress, resolved)))
	closed := list(resolved, wrong)
	require.Equal(t, []int{3, 4}, alertNumbers(closed))
	require.Equal(t, resolved, closed[0].GetStatus())
	require.EqualValues(t, 6, closed[0].GetEventsAfterClose())
	require.NotNil(t, closed[1].EventsAfterClose)
	require.Zero(t, closed[1].GetEventsAfterClose())
}

// badFilter đặt filter vào yêu cầu, cho bảng các yêu cầu sai.
func badFilter(filter *alertsv1.AlertFilter) func(*alertsv1.ListAlertsRequest) {
	return func(r *alertsv1.ListAlertsRequest) { r.Filter = filter }
}

// TestListAlertsRefusesBadRequests kiểm yêu cầu thiếu danh tính, sai bộ lọc hay
// sai mốc trang bị từ chối thay vì trả một danh sách rộng hơn hoặc thiếu.
func TestListAlertsRefusesBadRequests(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	client := l.client(t)
	cursor := func(json string) string { return base64.RawURLEncoding.EncodeToString([]byte(json)) }
	id := alertID(1).String()
	for _, tt := range []struct {
		name   string
		edit   func(*alertsv1.ListAlertsRequest)
		code   codes.Code
		reason string
	}{
		{"thiếu actor", func(r *alertsv1.ListAlertsRequest) { r.Actor = nil }, codes.PermissionDenied, ""},
		{"vai trò lạ", func(r *alertsv1.ListAlertsRequest) { r.Actor.Role = "auditor" }, codes.PermissionDenied, ""},
		{"thiếu người dùng", func(r *alertsv1.ListAlertsRequest) { r.Actor.UserId = "" }, codes.PermissionDenied, ""},
		{"thiếu IP", func(r *alertsv1.ListAlertsRequest) { r.Actor.Ip = "" }, codes.PermissionDenied, ""},
		{"toàn bộ nhóm kèm danh sách nhóm", func(r *alertsv1.ListAlertsRequest) { r.Actor.GroupIds = []string{groupA.String()} }, codes.PermissionDenied, ""},
		{"ID nhóm sai", func(r *alertsv1.ListAlertsRequest) {
			r.Actor.AllGroups, r.Actor.GroupIds = false, []string{groupA.String(), "kế toán"}
		}, codes.PermissionDenied, ""},
		{"trạng thái không rõ", func(r *alertsv1.ListAlertsRequest) {
			r.Filter = &alertsv1.AlertFilter{Statuses: []alertsv1.AlertStatus{alertsv1.AlertStatus_ALERT_STATUS_UNSPECIFIED}}
		}, codes.InvalidArgument, ""},
		{"trạng thái ngoài hợp đồng", func(r *alertsv1.ListAlertsRequest) {
			r.Filter = &alertsv1.AlertFilter{Statuses: []alertsv1.AlertStatus{99}}
		}, codes.InvalidArgument, ""},
		{"mức độ ngoài OCSF", badFilter(&alertsv1.AlertFilter{SeverityIds: []uint32{6}}), codes.InvalidArgument, ""},
		{"mức thông tin", badFilter(&alertsv1.AlertFilter{SeverityIds: []uint32{1}}), codes.InvalidArgument, ""},
		{"nguồn không rõ", badFilter(&alertsv1.AlertFilter{Sources: []alertsv1.AlertSource{alertsv1.AlertSource_ALERT_SOURCE_UNSPECIFIED}}), codes.InvalidArgument, ""},
		{"ID luật sai", badFilter(&alertsv1.AlertFilter{RuleId: "T1110"}), codes.InvalidArgument, ""},
		{"ID nhóm lọc sai", badFilter(&alertsv1.AlertFilter{GroupId: "kế toán"}), codes.InvalidArgument, ""},
		{"ID bản cài rỗng", badFilter(&alertsv1.AlertFilter{AgentIds: []string{""}}), codes.InvalidArgument, ""},
		{"ID bản cài toàn số 0", badFilter(&alertsv1.AlertFilter{AgentIds: []string{uuid.Nil.String()}}), codes.InvalidArgument, ""},
		{"giờ ngoài miền", badFilter(&alertsv1.AlertFilter{From: &timestamppb.Timestamp{Seconds: 1 << 60}}), codes.InvalidArgument, ""},
		{"khoảng giờ ngược", badFilter(&alertsv1.AlertFilter{From: timestamppb.New(baseDay), To: timestamppb.New(baseDay)}), codes.InvalidArgument, ""},
		{"chuỗi tìm một ký tự", badFilter(&alertsv1.AlertFilter{Query: "đ"}), codes.InvalidArgument, ""},
		{"chuỗi tìm quá dài", badFilter(&alertsv1.AlertFilter{Query: strings.Repeat("a", 201)}), codes.InvalidArgument, ""},
		{"chuỗi tìm có byte 0", badFilter(&alertsv1.AlertFilter{Query: "ab\x00"}), codes.InvalidArgument, ""},
		{"trang quá lớn", func(r *alertsv1.ListAlertsRequest) { r.Limit = 101 }, codes.InvalidArgument, "ALERT_PAGE_LIMIT"},
		{"mốc trang không phải base64", func(r *alertsv1.ListAlertsRequest) { r.Cursor = "trang 2" }, codes.InvalidArgument, ""},
		{"mốc trang không phải JSON", func(r *alertsv1.ListAlertsRequest) { r.Cursor = cursor("trang 2") }, codes.InvalidArgument, ""},
		{"mốc trang thiếu ID", func(r *alertsv1.ListAlertsRequest) { r.Cursor = cursor(`{"t":1797757200000000}`) }, codes.InvalidArgument, ""},
		{"mốc trang thiếu giờ", func(r *alertsv1.ListAlertsRequest) { r.Cursor = cursor(`{"id":"` + id + `"}`) }, codes.InvalidArgument, ""},
		{"mốc trang quá dài", func(r *alertsv1.ListAlertsRequest) { r.Cursor = strings.Repeat("A", 5000) }, codes.InvalidArgument, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			request := &alertsv1.ListAlertsRequest{Actor: everyGroup()}
			tt.edit(request)
			page, err := client.ListAlerts(t.Context(), request)
			require.Equal(t, tt.code, status.Code(err), err)
			require.Equal(t, tt.reason, rpcerr.Reason(err))
			require.Nil(t, page)
		})
	}
}

// inGroups là người xem chỉ có các nhóm đã cho.
func inGroups(groups ...uuid.UUID) *am.AdminActor {
	actor := &am.AdminActor{UserId: uuid.NewString(), Role: "soc_analyst", Ip: "192.0.2.7"}
	for _, group := range groups {
		actor.GroupIds = append(actor.GroupIds, group.String())
	}
	return actor
}

// scopeAlerts ghi năm cảnh báo khác nhau về phạm vi:
//
//	1: Máy của nhóm A.      2: Máy của nhóm B.
//	3: một Máy nhóm A (thấy trước) và một Máy nhóm B (thấy sau).
//	4: không gắn Máy nào.   5: bản tin khuôn Phase 1, không ghi nhóm.
//
// Trả ID của cảnh báo 5, vì ID của khuôn cũ do Decode tính.
func (l *lab) scopeAlerts(t *testing.T) string {
	t.Helper()
	agent := func(n int, group uuid.UUID, seen time.Time) alertcontract.Agent {
		return alertcontract.Agent{ID: agentID(n), GroupID: group, Hostname: fmt.Sprintf("KT-%02d", n), LastSeen: seen}
	}
	only := func(agents ...alertcontract.Agent) func(*alertcontract.Message) {
		return func(m *alertcontract.Message) { m.Agents, m.LastSeen = agents, baseDay.Add(time.Hour) }
	}
	occurrence := uuid.New()
	old, err := alertcontract.Decode(&kgo.Record{Key: []byte(occurrence.String()), Value: fmt.Appendf(nil,
		`{"occurrence_id":%q,"machine_id":%q,"agent_id":%q,"kind":"agent.clone_suspected","occurred_at":%q}`,
		occurrence, uuid.New(), agentID(5), baseDay.Format(time.RFC3339Nano))})
	require.NoError(t, err)
	l.apply(t,
		newMessage(t, 1, only(agent(1, groupA, baseDay))),
		newMessage(t, 2, only(agent(2, groupB, baseDay))),
		newMessage(t, 3, only(agent(1, groupA, baseDay), agent(3, groupB, baseDay.Add(time.Hour)))),
		newMessage(t, 4, func(m *alertcontract.Message) { m.Source, m.Agents = alertcontract.SourceSystem, nil }),
		old)
	return old.AlertID.String()
}

// TestReadStaysInsideGroupScope là ranh giới bảo mật của trang Cảnh báo: người chỉ
// có một nhóm không thấy, không đếm được và không suy ra được cảnh báo hay Máy của
// nhóm khác, kể cả khi biết ID.
func TestReadStaysInsideGroupScope(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	oldFormat := l.scopeAlerts(t)
	client := l.client(t)
	ids := []string{alertID(1).String(), alertID(2).String(), alertID(3).String(), alertID(4).String(), oldFormat}

	for _, tt := range []struct {
		name  string
		actor *am.AdminActor
		sees  []string // Đúng thứ tự danh sách: mới nhận trước.
	}{
		{"toàn bộ nhóm", everyGroup(), []string{ids[4], ids[3], ids[2], ids[1], ids[0]}},
		{"nhóm A", inGroups(groupA), []string{ids[2], ids[0]}},
		{"nhóm B", inGroups(groupB), []string{ids[2], ids[1]}},
		{"cả hai nhóm", inGroups(groupA, groupB), []string{ids[2], ids[1], ids[0]}},
		{"nhóm khác", inGroups(uuid.New()), nil},
		{"không nhóm nào", inGroups(), nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			page, err := client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: tt.actor})
			require.NoError(t, err)
			var listed []string
			for _, a := range page.GetAlerts() {
				listed = append(listed, a.GetAlertId())
			}
			require.Equal(t, tt.sees, listed)
			require.Empty(t, page.GetNextCursor(), "không được lộ còn cảnh báo ngoài phạm vi")
			if len(tt.sees) > 1 {
				// Trang vừa khít số cảnh báo thấy được: mốc trang sau sẽ lộ là còn dòng bị ẩn.
				page, err = client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: tt.actor, Limit: uint32(len(tt.sees))})
				require.NoError(t, err)
				require.Empty(t, page.GetNextCursor())
			}
			for _, id := range ids {
				detail, err := client.GetAlert(t.Context(), &alertsv1.GetAlertRequest{Actor: tt.actor, AlertId: id})
				if slices.Contains(tt.sees, id) {
					require.NoError(t, err)
					require.Equal(t, id, detail.GetAlert().GetAlertId())
					continue
				}
				require.Equal(t, codes.NotFound, status.Code(err))
				require.Equal(t, "ALERT_NOT_FOUND", rpcerr.Reason(err))
				require.Nil(t, detail)
			}
		})
	}

	t.Run("cảnh báo chạm hai nhóm chỉ hiện Máy trong phạm vi", func(t *testing.T) {
		for _, tt := range []struct {
			actor *am.AdminActor
			hosts []string
			hides bool // Có báo "còn Máy ngoài phạm vi" không.
		}{
			{inGroups(groupA), []string{"KT-01"}, true},
			{inGroups(groupB), []string{"KT-03"}, true},
			{inGroups(groupA, groupB), []string{"KT-03", "KT-01"}, false},
			{everyGroup(), []string{"KT-03", "KT-01"}, false},
		} {
			page, err := client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: tt.actor})
			require.NoError(t, err)
			row := page.GetAlerts()[slices.IndexFunc(page.GetAlerts(), func(a *alertsv1.Alert) bool { return a.GetAlertId() == ids[2] })]
			detail, err := client.GetAlert(t.Context(), &alertsv1.GetAlertRequest{Actor: tt.actor, AlertId: ids[2]})
			require.NoError(t, err)
			require.True(t, proto.Equal(row, detail.GetAlert()), "phần tóm tắt của chi tiết giống dòng danh sách")
			require.EqualValues(t, len(tt.hosts), row.GetAgentCount())
			require.Equal(t, tt.hosts[0], row.GetLatestHostname())
			var hosts []string
			for _, a := range detail.GetAgents() {
				hosts = append(hosts, a.GetHostname())
			}
			require.Equal(t, tt.hosts, hosts)
			require.Equal(t, tt.hides, detail.GetAgentsOutsideScope())
		}
	})

	t.Run("mốc trang không mang theo quyền", func(t *testing.T) {
		page, err := client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: everyGroup(), Limit: 1})
		require.NoError(t, err)
		page, err = client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: inGroups(groupA), Cursor: page.GetNextCursor()})
		require.NoError(t, err)
		require.Equal(t, []int{3, 1}, alertNumbers(page.GetAlerts()))
	})
}

// TestGetAlertReturnsWholeRecord kiểm mọi phần của trang chi tiết: mô tả, Máy theo
// lần thấy gần nhất, đối tượng và nhịp xuất hiện.
func TestGetAlertReturnsWholeRecord(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.apply(t,
		newMessage(t, 1, func(m *alertcontract.Message) {
			m.Count, m.Description = 10, "Có người dò mật khẩu"
			m.Observables = []alertcontract.Observable{
				{Name: "user.name", Type: alertcontract.ObservableUser, Value: "admin"},
				{Name: "src_endpoint.ip", Type: alertcontract.ObservableIP, Value: "198.51.100.1"},
			}
		}),
		newMessage(t, 1, func(m *alertcontract.Message) {
			m.Count, m.Partial = 0, true // Còn tiếp diễn nhưng đã chạm trần.
			m.LastSeen = baseDay.Add(2 * time.Hour)
			m.Agents = []alertcontract.Agent{
				{ID: agentID(1), GroupID: groupB, Hostname: "KT-01-MOI", LastSeen: baseDay.Add(time.Hour)}, // Đổi nhóm và đổi tên giữa cửa sổ.
				{ID: agentID(2), GroupID: groupA, LastSeen: baseDay.Add(2 * time.Hour)},
			}
		}))

	out, err := l.client(t).GetAlert(t.Context(), &alertsv1.GetAlertRequest{Actor: everyGroup(), AlertId: alertID(1).String()})
	require.NoError(t, err)
	require.EqualValues(t, 10, out.GetAlert().GetEventCount())
	require.True(t, out.GetAlert().GetPartial())
	require.Equal(t, "Có người dò mật khẩu", out.GetDescription())

	require.EqualValues(t, 2, out.GetAlert().GetAgentCount())
	require.Len(t, out.GetAgents(), 2, "một bản cài đổi nhóm vẫn là một dòng")
	require.Equal(t, agentID(2).String(), out.GetAgents()[0].GetAgentId())
	require.Empty(t, out.GetAgents()[0].GetHostname())
	require.Equal(t, groupA.String(), out.GetAgents()[0].GetGroupId())
	require.Equal(t, baseDay.Add(2*time.Hour), out.GetAgents()[0].GetLastSeenAt().AsTime())
	require.Equal(t, agentID(1).String(), out.GetAgents()[1].GetAgentId())
	require.Equal(t, "KT-01-MOI", out.GetAgents()[1].GetHostname())
	require.Equal(t, groupB.String(), out.GetAgents()[1].GetGroupId())

	require.Len(t, out.GetObservables(), 2)
	require.Equal(t, "198.51.100.1", out.GetObservables()[0].GetValue(), "sắp theo loại: IP trước tài khoản")
	require.EqualValues(t, 2, out.GetObservables()[0].GetTypeId())
	require.Equal(t, "user.name", out.GetObservables()[1].GetName())

	require.Len(t, out.GetPulses(), 2)
	require.Zero(t, out.GetPulses()[0].GetEventCount(), "mới nhận trước")
	require.EqualValues(t, 10, out.GetPulses()[1].GetEventCount())
	require.Equal(t, out.GetAlert().GetLastReceivedAt().AsTime(), out.GetPulses()[0].GetReceivedAt().AsTime())
}

// TestGetAlertLimitsLongLists kiểm cảnh báo lớn nhất vẫn trả được: 1.000 Máy thấy
// gần nhất, 200 bản tin gần nhất, và tổng số thật để trang nói là còn nữa.
func TestGetAlertLimitsLongLists(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.apply(t, newMessage(t, 1, nil))
	l.exec(t, `INSERT INTO alert_agent (alert_id, agent_id, group_id, hostname, last_seen_at)
		SELECT $1, gen_random_uuid(), $2, repeat('M', 255), $3::timestamptz + make_interval(secs => n) FROM generate_series(1, 1200) AS n`,
		idBytes(1), groupA, baseDay)
	l.exec(t, `INSERT INTO alert_occurrence (occurrence_id, alert_id, event_count, received_at)
		SELECT gen_random_uuid(), $1, n, now() + make_interval(secs => n) FROM generate_series(1, 300) AS n`, idBytes(1))

	out, err := l.client(t).GetAlert(t.Context(), &alertsv1.GetAlertRequest{Actor: everyGroup(), AlertId: alertID(1).String()})
	require.NoError(t, err)
	require.EqualValues(t, 1201, out.GetAlert().GetAgentCount())
	require.Len(t, out.GetAgents(), 1000)
	require.Equal(t, baseDay.Add(1200*time.Second), out.GetAgents()[0].GetLastSeenAt().AsTime())
	require.Len(t, out.GetPulses(), 200)
	require.EqualValues(t, 300, out.GetPulses()[0].GetEventCount())
	require.EqualValues(t, 101, out.GetPulses()[199].GetEventCount())
}

// TestGetAlertRecordsMisses kiểm người dò cảnh báo của nhóm khác để lại dấu: mỗi
// lần mở không thấy ghi một dòng kiểm toán, và không ghi được thì không trả lời.
func TestGetAlertRecordsMisses(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.apply(t, newMessage(t, 1, nil))
	client := l.client(t)
	request := uuid.New() // ID yêu cầu do API Gateway cấp.
	ctx := metadata.AppendToOutgoingContext(t.Context(), "x-request-id", request.String())
	who := inGroups(groupB)
	rows := func(where string) int64 {
		t.Helper()
		return l.number(t, `SELECT count(*) FROM audit_events WHERE service = 'alert-management' AND event_type = 'alert_read'
			AND action = 'alert.read' AND actor_type = 'user' AND object_type = 'alert' AND outcome = 'failure'
			AND reason_code = 'ALERT_NOT_FOUND' AND `+where)
	}

	outside, missing := alertID(1).String(), alertID(2).String()
	for _, id := range []string{outside, missing} {
		_, err := client.GetAlert(ctx, &alertsv1.GetAlertRequest{Actor: who, AlertId: id})
		require.Equal(t, "ALERT_NOT_FOUND", rpcerr.Reason(err))
		require.EqualValues(t, 1, rows(fmt.Sprintf("actor_id = '%s' AND host(actor_ip) = '192.0.2.7' AND request_id = '%s' AND object_id = '%s'",
			who.GetUserId(), request, id)))
	}

	// Đọc được, đọc danh sách và ID sai khuôn không ghi kiểm toán.
	_, err := client.GetAlert(ctx, &alertsv1.GetAlertRequest{Actor: everyGroup(), AlertId: outside})
	require.NoError(t, err)
	_, err = client.ListAlerts(ctx, &alertsv1.ListAlertsRequest{Actor: who})
	require.NoError(t, err)
	for _, id := range []string{"", "abc", strings.ToUpper(outside), outside + "0"} {
		_, err = client.GetAlert(ctx, &alertsv1.GetAlertRequest{Actor: who, AlertId: id})
		require.Equal(t, codes.InvalidArgument, status.Code(err), id)
	}
	_, err = client.GetAlert(ctx, &alertsv1.GetAlertRequest{AlertId: outside})
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.EqualValues(t, 2, l.number(t, "SELECT count(*) FROM audit_events"))

	l.exec(t, "REVOKE INSERT ON audit_events FROM alert_management_runtime")
	_, err = client.GetAlert(ctx, &alertsv1.GetAlertRequest{Actor: who, AlertId: missing})
	require.Equal(t, codes.Unavailable, status.Code(err), "không ghi được dấu vết thì không trả lời là có hay không")
}

// TestReadGivesUpAfterFiveSeconds kiểm câu đọc bị kẹt được PostgreSQL huỷ sau 5
// giây với mã riêng, để một lượt đọc chậm không giữ mãi kết nối của việc nhận.
func TestReadGivesUpAfterFiveSeconds(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	client := l.client(t)
	lock, err := l.admin.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = lock.Rollback() }() // Mở khoá khi test xong.
	_, err = lock.ExecContext(t.Context(), "LOCK TABLE alert IN ACCESS EXCLUSIVE MODE")
	require.NoError(t, err)

	started := time.Now()
	_, err = client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: everyGroup()})
	require.Equal(t, codes.DeadlineExceeded, status.Code(err), err)
	require.Equal(t, "ALERT_QUERY_TIMEOUT", rpcerr.Reason(err))
	require.InDelta(t, 5, time.Since(started).Seconds(), 3)
}

// TestGetAlertReturnsSampleEventsInScope kiểm chi tiết cảnh báo cho biết lớp bảo vệ
// trên máy đã làm gì với từng sự kiện mẫu, không biết thì để trống, và người chỉ có
// một nhóm không thấy sự kiện của nhóm khác.
func TestGetAlertReturnsSampleEventsInScope(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	quarantined := alertcontract.Evidence{
		EventID: alertcontract.EventID{1}, AgentID: agentID(1), GroupID: groupA,
		Time: baseDay.Add(time.Minute), ExpiresAt: baseDay.AddDate(0, 1, 0), Disposition: 3,
	}
	unknown := alertcontract.Evidence{
		EventID: alertcontract.EventID{2}, AgentID: agentID(2), GroupID: groupB,
		Time: baseDay, ExpiresAt: baseDay.AddDate(0, 3, 0),
	}
	l.apply(t, newMessage(t, 1, func(m *alertcontract.Message) {
		m.Source, m.Count, m.LastSeen = alertcontract.SourceEndpoint, 2, quarantined.Time
		m.Agents = []alertcontract.Agent{
			{ID: agentID(1), GroupID: groupA, Hostname: "KT-01", LastSeen: quarantined.Time},
			{ID: agentID(2), GroupID: groupB, Hostname: "KT-02", LastSeen: unknown.Time},
		}
		m.Evidence = []alertcontract.Evidence{quarantined, unknown}
	}))
	client := l.client(t)
	events := func(actor *am.AdminActor) []*alertsv1.AlertEvent {
		t.Helper()
		out, err := client.GetAlert(t.Context(), &alertsv1.GetAlertRequest{Actor: actor, AlertId: alertID(1).String()})
		require.NoError(t, err)
		return out.GetEvents()
	}

	all := events(everyGroup())
	require.Len(t, all, 2)
	require.Equal(t, unknown.EventID.String(), all[0].GetEventId(), "theo giờ phát sinh")
	require.Nil(t, all[0].DispositionId, "không có thông tin thì không được đoán")
	require.Equal(t, quarantined.EventID.String(), all[1].GetEventId())
	require.Equal(t, agentID(1).String(), all[1].GetAgentId())
	require.Equal(t, quarantined.Time, all[1].GetTime().AsTime())
	require.Equal(t, quarantined.ExpiresAt, all[1].GetExpiresAt().AsTime())
	require.EqualValues(t, 3, all[1].GetDispositionId())

	own := events(inGroups(groupA))
	require.Len(t, own, 1)
	require.Equal(t, quarantined.EventID.String(), own[0].GetEventId())
}

// TestAlertDetailNamesTheIndicator: cảnh báo IoC giữ loại, giá trị và tên các danh sách từ bản tin, để trang chi
// tiết nói được IoC thuộc danh sách nào kể cả khi IoC đã bị xoá sau đó (06.17 mục 6). Bản tin sau của cùng cảnh
// báo có thể mang danh sách khác, vì người ta nhập thêm giữa chừng: hồ sơ giữ hợp của chúng, tối đa 5 tên,
// tên tới trước được giữ.
func TestAlertDetailNamesTheIndicator(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	ioc := func(lists ...string) func(*alertcontract.Message) {
		return func(m *alertcontract.Message) {
			m.Source, m.IoC = alertcontract.SourceIoC, &alertcontract.Indicator{Kind: "ip", Value: "203.0.113.9", Lists: lists}
		}
	}
	l.apply(t,
		newMessage(t, 1, ioc("Chiến dịch X", "Nguồn A")),
		newMessage(t, 1, ioc("Nguồn B", "Nguồn A")),
		newMessage(t, 2, nil))
	client := l.client(t)
	detail := func(n int) *alertsv1.GetAlertResponse {
		t.Helper()
		found, err := client.GetAlert(t.Context(), &alertsv1.GetAlertRequest{Actor: everyGroup(), AlertId: alertID(n).String()})
		require.NoError(t, err)
		return found
	}

	indicator := detail(1).GetIoc()
	require.Equal(t, "ip", indicator.GetKind())
	require.Equal(t, "203.0.113.9", indicator.GetValue())
	require.Equal(t, []string{"Chiến dịch X", "Nguồn A", "Nguồn B"}, indicator.GetLists())
	require.Nil(t, detail(2).GetIoc(), "cảnh báo của luật thường không có chỉ dấu")

	l.apply(t, newMessage(t, 1, ioc("C", "D", "E", "F")))
	require.Equal(t, []string{"Chiến dịch X", "Nguồn A", "Nguồn B", "C", "D"}, detail(1).GetIoc().GetLists())
}
