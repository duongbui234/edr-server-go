package alertmanagement_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	agents "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// search gọi ListAlerts của viewer với một bộ lọc và trả số thứ tự các cảnh báo
// của trang đầu, mới nhận trước.
func search(t *testing.T, client alertsv1.AlertManagementServiceClient, viewer *am.AdminActor, filter *alertsv1.AlertFilter) []int {
	t.Helper()
	page, err := client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: viewer, Filter: filter})
	require.NoError(t, err)
	return alertNumbers(page.GetAlerts())
}

// filterAlerts chuẩn bị bốn cảnh báo khác nhau ở mọi thứ mà bộ lọc nhìn vào. Áp
// theo thứ tự 1, 2, 3, 4 nên danh sách không lọc là 4, 3, 2, 1.
//
//   - 1: luật chung, mức trung bình, nguồn luật, bản cài 1 của nhóm A, phát sinh ngày gốc.
//   - 2: nguồn IoC, mức cao, bản cài 2 của nhóm B, phát sinh sau một ngày.
//   - 3: nguồn hệ thống, luật riêng, không gắn Máy nào, phát sinh trước một ngày.
//   - 4: mức nghiêm trọng, đã xử lý nhưng còn tiếp diễn, bản cài 1 (A) và 3 (B),
//     phát sinh từ ngày gốc kéo tới hai ngày sau.
func (l *lab) filterAlerts(t *testing.T) (otherRule uuid.UUID) {
	t.Helper()
	otherRule = uuid.MustParse("0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e60")
	day := 24 * time.Hour
	agent := func(n int, group uuid.UUID, hostname string) alertcontract.Agent {
		return alertcontract.Agent{ID: agentID(n), GroupID: group, Hostname: hostname, LastSeen: baseDay}
	}
	l.apply(t,
		newMessage(t, 1, nil),
		newMessage(t, 2, func(m *alertcontract.Message) {
			m.Source, m.Severity = alertcontract.SourceIoC, alertcontract.SeverityHigh
			m.FirstSeen, m.LastSeen = baseDay.Add(day), baseDay.Add(day)
			m.Agents = []alertcontract.Agent{agent(2, groupB, "KT-02")}
		}),
		newMessage(t, 3, func(m *alertcontract.Message) {
			m.Source, m.RuleID = alertcontract.SourceSystem, otherRule
			m.FirstSeen, m.LastSeen = baseDay.Add(-day), baseDay.Add(-day)
			m.Agents = nil
		}),
		newMessage(t, 4, func(m *alertcontract.Message) {
			m.Severity = alertcontract.SeverityCritical
			m.Agents = []alertcontract.Agent{agent(1, groupA, "KT-01"), agent(3, groupB, "KT-03")}
		}))
	l.close(t, 4, "resolved")
	l.apply(t, newMessage(t, 4, func(m *alertcontract.Message) {
		m.Severity = alertcontract.SeverityCritical
		m.LastSeen = baseDay.Add(2 * day)
		m.Agents = []alertcontract.Agent{agent(1, groupA, "KT-01")}
	}))
	return otherRule
}

// TestListAlertsFilters kiểm từng bộ lọc của 06.19 mục 6.2 và vài cách kết hợp,
// đúng như SOC Analyst thu hẹp danh sách tới việc của mình.
func TestListAlertsFilters(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	otherRule := l.filterAlerts(t)
	client := l.client(t)
	const day = 24 * time.Hour
	at := func(d time.Duration) *timestamppb.Timestamp { return timestamppb.New(baseDay.Add(d)) }

	tests := []struct {
		name   string
		filter *alertsv1.AlertFilter
		want   []int
	}{
		{"không lọc", &alertsv1.AlertFilter{}, []int{4, 3, 2, 1}},
		{"một mức độ", &alertsv1.AlertFilter{SeverityIds: []uint32{4}}, []int{2}},
		{"hai mức độ", &alertsv1.AlertFilter{SeverityIds: []uint32{4, 5}}, []int{4, 2}},
		{"nguồn IoC", &alertsv1.AlertFilter{Sources: []alertsv1.AlertSource{alertsv1.AlertSource_ALERT_SOURCE_IOC}}, []int{2}},
		{"hai nguồn", &alertsv1.AlertFilter{Sources: []alertsv1.AlertSource{
			alertsv1.AlertSource_ALERT_SOURCE_IOC, alertsv1.AlertSource_ALERT_SOURCE_SYSTEM}}, []int{3, 2}},
		{"còn tiếp diễn", &alertsv1.AlertFilter{StillActive: true}, []int{4}},
		{"một luật", &alertsv1.AlertFilter{RuleId: otherRule.String()}, []int{3}},
		{"một bản cài", &alertsv1.AlertFilter{AgentIds: []string{agentID(2).String()}}, []int{2}},
		{"mọi bản cài của một Máy", &alertsv1.AlertFilter{AgentIds: []string{agentID(1).String(), agentID(3).String()}}, []int{4, 1}},
		{"một nhóm, API Gateway bản cũ", &alertsv1.AlertFilter{GroupId: groupB.String()}, []int{4, 2}},
		{"một nhóm", &alertsv1.AlertFilter{GroupIds: []string{groupB.String()}}, []int{4, 2}},
		{"nhiều nhóm", &alertsv1.AlertFilter{GroupIds: []string{groupA.String(), groupB.String()}}, []int{4, 2, 1}},
		{"nhóm không có cảnh báo nào", &alertsv1.AlertFilter{GroupIds: []string{uuid.NewString()}}, []int{}},
		{"group_ids thay group_id", &alertsv1.AlertFilter{GroupId: groupA.String(), GroupIds: []string{groupB.String()}}, []int{4, 2}},
		{"giờ phát sinh, cận dưới đóng", &alertsv1.AlertFilter{ByEventTime: true, From: at(day)}, []int{4, 2}},
		{"giờ phát sinh, cận trên mở", &alertsv1.AlertFilter{ByEventTime: true, To: at(0)}, []int{3}},
		{"giờ phát sinh giao một phần", &alertsv1.AlertFilter{ByEventTime: true, From: at(day + time.Hour), To: at(3 * day)}, []int{4}},
		{"nhiều bộ lọc cùng lúc", &alertsv1.AlertFilter{
			Statuses: []alertsv1.AlertStatus{alertsv1.AlertStatus_ALERT_STATUS_NEW},
			Sources:  []alertsv1.AlertSource{alertsv1.AlertSource_ALERT_SOURCE_IOC, alertsv1.AlertSource_ALERT_SOURCE_RULE},
			GroupId:  groupA.String(),
		}, []int{1}},
		{"không còn gì khớp", &alertsv1.AlertFilter{SeverityIds: []uint32{2}}, []int{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, search(t, client, everyGroup(), tt.filter))
		})
	}
}

// TestListAlertsFiltersReceivedTime kiểm lọc theo giờ nhận: cảnh báo khớp khi có
// bản tin tới trong khoảng, kể cả khi nó được tạo trước khoảng đó.
func TestListAlertsFiltersReceivedTime(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	for n := 1; n <= 3; n++ {
		l.apply(t, newMessage(t, n, nil))
	}
	hour := func(h int) time.Time { return time.Date(2026, 12, 1, h, 0, 0, 0, time.UTC) }
	// Giờ nhận do PostgreSQL đặt nên test ghi lại thẳng: cảnh báo n nhận từ giờ đầu tới giờ cuối.
	for n, span := range map[int][2]int{1: {1, 2}, 2: {3, 8}, 3: {9, 9}} {
		l.exec(t, "UPDATE alert SET created_at = $2, last_received_at = $3 WHERE alert_id = $1", idBytes(n), hour(span[0]), hour(span[1]))
	}
	client := l.client(t)
	at := func(h int) *timestamppb.Timestamp { return timestamppb.New(hour(h)) }

	tests := []struct {
		name   string
		filter *alertsv1.AlertFilter
		want   []int
	}{
		{"từ một giờ", &alertsv1.AlertFilter{From: at(8)}, []int{3, 2}},
		{"cận trên mở", &alertsv1.AlertFilter{To: at(3)}, []int{1}},
		{"khoảng nằm trong đời cảnh báo", &alertsv1.AlertFilter{From: at(4), To: at(5)}, []int{2}},
		{"khoảng trống", &alertsv1.AlertFilter{From: at(10)}, []int{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, search(t, client, everyGroup(), tt.filter))
		})
	}
}

// TestListAlertsSearch kiểm ô tìm của 06.19 mục 6.2: một phần tên luật hoặc tên
// Máy không phân biệt hoa thường, còn IP, hash, tài khoản và thực thể phải đúng cả.
func TestListAlertsSearch(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	const hash = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	l.apply(t,
		newMessage(t, 1, func(m *alertcontract.Message) {
			m.Observables = []alertcontract.Observable{
				{Name: "file.hash.sha256", Type: alertcontract.ObservableHash, Value: hash},
				{Name: "user.name", Type: alertcontract.ObservableUser, Value: `CTY\ketoan`},
				{Name: "dst_endpoint.ip", Type: alertcontract.ObservableIP, Value: "203.0.113.40"},
			}
		}),
		newMessage(t, 2, func(m *alertcontract.Message) {
			m.Title = "Ổ đĩa đầy 100%"
			m.Agents = []alertcontract.Agent{{ID: agentID(2), GroupID: groupA, Hostname: "PC_01", LastSeen: baseDay}}
		}),
		newMessage(t, 3, func(m *alertcontract.Message) {
			m.Title = `Chạy C:\temp\a.exe từ ổ đĩa 100 GB`
			m.Agents = []alertcontract.Agent{{ID: agentID(3), GroupID: groupA, Hostname: "PCX01", LastSeen: baseDay}}
		}))
	client := l.client(t)

	tests := []struct {
		name  string
		query string
		want  []int
	}{
		{"một phần tên luật", "nhập sai", []int{1}},
		{"tên luật viết hoa", "ĐĂNG NHẬP", []int{1}},
		{"một phần tên Máy", "kt-0", []int{1}},
		{"mã băm viết hoa", strings.ToUpper(hash), []int{1}},
		{"một phần mã băm", hash[:20], []int{}},
		{"IP là đối tượng", "203.0.113.40", []int{1}},
		{"IP là thực thể", "198.51.100.2", []int{2}},
		{"một phần IP", "203.0.113.4", []int{}},
		{"tài khoản", `cty\KETOAN`, []int{1}},
		{"phần trăm khớp đúng ký tự", "0%", []int{2}},
		{"hai phần trăm không khớp mọi thứ", "%%", []int{}},
		{"gạch dưới khớp đúng ký tự", "C_0", []int{2}},
		{"gạch chéo ngược khớp đúng ký tự", `C:\t`, []int{3}},
		{"không có ở đâu", "không-có", []int{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, search(t, client, everyGroup(), &alertsv1.AlertFilter{Query: tt.query}))
		})
	}

	t.Run("đếm theo ký tự, tối đa 200", func(t *testing.T) {
		require.Empty(t, search(t, client, everyGroup(), &alertsv1.AlertFilter{Query: strings.Repeat("ệ", 200)}))
	})
}

// TestListAlertsFiltersStayInsideGroupScope là ranh giới bảo mật của bộ lọc và ô
// tìm: người chỉ có một nhóm không tìm, không lọc ra được và không suy ra được Máy
// hay cảnh báo của nhóm khác, kể cả trong cảnh báo chạm hai nhóm.
func TestListAlertsFiltersStayInsideGroupScope(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	agent := func(n int, group uuid.UUID, hostname string) alertcontract.Agent {
		return alertcontract.Agent{ID: agentID(n), GroupID: group, Hostname: hostname, LastSeen: baseDay}
	}
	// 1: chỉ nhóm A. 2: chỉ nhóm B. 3: một Máy nhóm A và một Máy nhóm B.
	l.apply(t,
		newMessage(t, 1, func(m *alertcontract.Message) { m.Agents = []alertcontract.Agent{agent(1, groupA, "KT-01")} }),
		newMessage(t, 2, func(m *alertcontract.Message) { m.Agents = []alertcontract.Agent{agent(2, groupB, "GD-SEP-TONG")} }),
		newMessage(t, 3, func(m *alertcontract.Message) {
			m.Agents = []alertcontract.Agent{agent(1, groupA, "KT-01"), agent(4, groupB, "GD-PHO-TONG")}
		}))
	client := l.client(t)

	tests := []struct {
		name   string
		filter *alertsv1.AlertFilter
		a, b   []int // Kết quả của người chỉ có nhóm A, và chỉ có nhóm B.
	}{
		{"tên Máy của nhóm B", &alertsv1.AlertFilter{Query: "GD-"}, []int{}, []int{3, 2}},
		{"đúng cả tên Máy trong cảnh báo chạm hai nhóm", &alertsv1.AlertFilter{Query: "GD-PHO-TONG"}, []int{}, []int{3}},
		{"tên Máy của nhóm A", &alertsv1.AlertFilter{Query: "KT-0"}, []int{3, 1}, []int{}},
		{"bản cài nhóm B trong cảnh báo chạm hai nhóm", &alertsv1.AlertFilter{AgentIds: []string{agentID(4).String()}}, []int{}, []int{3}},
		{"bản cài nhóm A", &alertsv1.AlertFilter{AgentIds: []string{agentID(1).String()}}, []int{3, 1}, []int{}},
		{"Máy có bản cài ở cả hai nhóm", &alertsv1.AlertFilter{AgentIds: []string{agentID(1).String(), agentID(4).String()}}, []int{3, 1}, []int{3}},
		{"lọc nhóm A", &alertsv1.AlertFilter{GroupId: groupA.String()}, []int{3, 1}, []int{}},
		{"lọc nhóm B", &alertsv1.AlertFilter{GroupId: groupB.String()}, []int{}, []int{3, 2}},
		{"lọc cả hai nhóm", &alertsv1.AlertFilter{GroupIds: []string{groupA.String(), groupB.String()}}, []int{3, 1}, []int{3, 2}},
		{"lọc danh sách chỉ có nhóm B", &alertsv1.AlertFilter{GroupIds: []string{groupB.String()}}, []int{}, []int{3, 2}},
		{"luật chung", &alertsv1.AlertFilter{RuleId: ruleID.String()}, []int{3, 1}, []int{3, 2}},
		{"mọi mức độ", &alertsv1.AlertFilter{SeverityIds: []uint32{2, 3, 4, 5}}, []int{3, 1}, []int{3, 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.a, search(t, client, inGroups(groupA), tt.filter), "người chỉ có nhóm A")
			require.Equal(t, tt.b, search(t, client, inGroups(groupB), tt.filter), "người chỉ có nhóm B")
			require.Empty(t, search(t, client, inGroups(), tt.filter), "người không có nhóm nào")
		})
	}
}

// TestCountAlertsFollowsGroupFilter kiểm số đếm đầu trang theo đúng bộ lọc nhóm của danh sách, vẫn trong phạm
// vi người xem, và một yêu cầu sai khuôn không thành "không lọc".
func TestCountAlertsFollowsGroupFilter(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.filterAlerts(t)
	client := l.client(t)
	count := func(viewer *am.AdminActor, groups ...string) (total, active uint64) {
		t.Helper()
		out, err := client.CountAlerts(t.Context(), &alertsv1.CountAlertsRequest{Actor: viewer, Filter: &alertsv1.AlertFilter{GroupIds: groups}})
		require.NoError(t, err)
		for _, tally := range out.GetTallies() {
			total += tally.GetCount()
		}
		return total, out.GetStillActive()
	}
	for _, tt := range []struct {
		name          string
		viewer        *am.AdminActor
		groups        []string
		total, active uint64
	}{
		{"không lọc", everyGroup(), nil, 4, 1},
		{"nhóm A", everyGroup(), []string{groupA.String()}, 2, 1},
		{"cả hai nhóm", everyGroup(), []string{groupA.String(), groupB.String()}, 3, 1},
		{"nhóm lạ", everyGroup(), []string{uuid.NewString()}, 0, 0},
		{"người nhóm A đếm cả hai nhóm", inGroups(groupA), []string{groupA.String(), groupB.String()}, 2, 1},
		{"người nhóm A đếm nhóm B", inGroups(groupA), []string{groupB.String()}, 0, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			total, active := count(tt.viewer, tt.groups...)
			require.Equal(t, []uint64{tt.total, tt.active}, []uint64{total, active})
		})
	}
	for name, bad := range map[string]string{"rỗng": "", "không phải UUID": "Kế toán", "toàn số 0": uuid.Nil.String()} {
		_, err := client.CountAlerts(t.Context(), &alertsv1.CountAlertsRequest{Actor: everyGroup(), Filter: &alertsv1.AlertFilter{GroupIds: []string{bad}}})
		require.Equal(t, codes.InvalidArgument, status.Code(err), name)
		_, err = client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: everyGroup(), Filter: &alertsv1.AlertFilter{GroupIds: []string{bad}}})
		require.Equal(t, codes.InvalidArgument, status.Code(err), name)
	}
}

// TestListAlertsAcceptsEveryKnownGroup kiểm danh sách dài nhất mà cây nhóm cho phép (Đ18 của LLD 9.3) vẫn chạy
// trong hạn câu đọc, và lật trang vẫn đúng.
func TestListAlertsAcceptsEveryKnownGroup(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.filterAlerts(t)
	client := l.client(t)
	groups := []string{groupB.String()}
	for len(groups) < agents.MaxKnownGroups {
		groups = append(groups, uuid.NewString())
	}
	filter := &alertsv1.AlertFilter{GroupIds: groups}
	first, err := client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: everyGroup(), Filter: filter, Limit: 1})
	require.NoError(t, err)
	require.Equal(t, []int{4}, alertNumbers(first.GetAlerts()))
	second, err := client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: everyGroup(), Filter: filter, Limit: 1, Cursor: first.GetNextCursor()})
	require.NoError(t, err)
	require.Equal(t, []int{2}, alertNumbers(second.GetAlerts()))
	require.Empty(t, second.GetNextCursor())
}

// TestListAlertsFiltersEveryPage kiểm trang sau giữ bộ lọc của chính yêu cầu đó
// và theo phạm vi mới khi quyền đổi giữa hai lần lật: mốc trang không mang gì theo.
func TestListAlertsFiltersEveryPage(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	for n := range 6 {
		group := groupA
		if n%2 == 1 {
			group = groupB
		}
		l.apply(t, newMessage(t, n, func(m *alertcontract.Message) {
			m.Agents = []alertcontract.Agent{{ID: agentID(n), GroupID: group, Hostname: fmt.Sprintf("KT-%02d", n), LastSeen: baseDay}}
		}))
	}
	client := l.client(t)
	filter := &alertsv1.AlertFilter{Query: "KT-"}
	first, err := client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: inGroups(groupA, groupB), Filter: filter, Limit: 2})
	require.NoError(t, err)
	require.Equal(t, []int{5, 4}, alertNumbers(first.GetAlerts()))
	require.NotEmpty(t, first.GetNextCursor())

	// Cùng mốc trang, quyền chỉ còn nhóm B: trang sau không còn cảnh báo của nhóm A.
	second, err := client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{
		Actor: inGroups(groupB), Filter: filter, Limit: 2, Cursor: first.GetNextCursor(),
	})
	require.NoError(t, err)
	require.Equal(t, []int{3, 1}, alertNumbers(second.GetAlerts()))
}
