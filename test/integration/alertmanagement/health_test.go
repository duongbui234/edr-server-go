package alertmanagement_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/alertmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// TestHealthAlertsAreShownToGroupLimitedViewers: cảnh báo tình trạng phát hiện không
// mang dữ liệu của Máy nào, nên người bị giới hạn nhóm cũng xem được để biết luật đang lỗi
// hay chậm (06.19 mục 6.1). Họ không đổi được trạng thái của nó, và cảnh báo hệ thống khác
// không gắn Máy thì vẫn ẩn.
func TestHealthAlertsAreShownToGroupLimitedViewers(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.apply(t,
		newMessage(t, 1, func(m *alertcontract.Message) {
			m.Source, m.RuleID, m.Agents = alertcontract.SourceSystem, uuid.MustParse(alertcontract.HealthRuleID), nil
		}),
		newMessage(t, 2, func(m *alertcontract.Message) { m.Source, m.Agents = alertcontract.SourceSystem, nil }),
	)
	client := l.client(t)
	limited := inGroups(groupA)
	limited.Username = "soc-nhom-a" // Đổi trạng thái đòi tên đăng nhập.

	page, err := client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: limited})
	require.NoError(t, err)
	require.Equal(t, []int{1}, alertNumbers(page.GetAlerts()))
	_, err = client.GetAlert(t.Context(), &alertsv1.GetAlertRequest{Actor: limited, AlertId: alertID(1).String()})
	require.NoError(t, err)

	refused, err := client.SetAlertStatus(t.Context(), &alertsv1.SetAlertStatusRequest{
		Actor: limited, Alerts: []*alertsv1.AlertRef{ref(1, 1)}, Status: statusInProgress,
	})
	require.NoError(t, err)
	require.Equal(t, map[string]string{alertID(1).String(): "ALERT_VIEW_ONLY"}, problems(refused))

	changed, err := client.SetAlertStatus(t.Context(), &alertsv1.SetAlertStatusRequest{
		Actor: operator("soc-an"), Alerts: []*alertsv1.AlertRef{ref(1, 1)}, Status: statusInProgress,
	})
	require.NoError(t, err)
	require.Empty(t, changed.GetProblems())
}

// siemAlert trả bản tin cảnh báo hệ thống về kết nối SIEM đúng như vòng đọc nhận được từ
// topic: Integration Service dựng bản ghi bằng SystemAlert.Record (06.22 mục 8). kind là
// một trong hai loại integration.*. Gọi một lần rồi ghi hai lần là giả lần gửi lại của cùng
// một dòng outbox.
func siemAlert(t *testing.T, kind string) alertcontract.Message {
	t.Helper()
	record, err := alertcontract.SystemAlert{
		Kind:         kind,
		OccurrenceID: uuid.New(), // ID của dòng alert_outbox.
		OccurredAt:   baseDay,    // Cùng ngày với các cảnh báo khác trong bài, nên chung cửa sổ gộp.
		Connection:   "siem",     // Đối tượng của cảnh báo; thiếu nó Record trả lỗi.
	}.Record()
	require.NoError(t, err)
	message, err := alertcontract.Decode(record)
	require.NoError(t, err)
	return message
}

// TestSIEMAlertsAreShownToGroupLimitedViewers: hai cảnh báo về kết nối SIEM không mang dữ
// liệu của Máy nào, và người trực bị giới hạn nhóm cũng phải biết cảnh báo không tới SIEM
// (spec Phase 5 nhu cầu 21). Họ không đổi được trạng thái. Bản tin Integration Service gửi
// lại sau khi bị giết giữa chừng chỉ được tính một lần.
func TestSIEMAlertsAreShownToGroupLimitedViewers(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	unreachable := siemAlert(t, alertcontract.KindSIEMUnreachable)
	backlog := siemAlert(t, alertcontract.KindSIEMBacklog)
	require.Equal(t,
		[]alertmanagement.Result{alertmanagement.Created, alertmanagement.Created, alertmanagement.Duplicate, alertmanagement.Duplicate},
		l.apply(t, unreachable, backlog, unreachable, backlog))
	require.NotEqual(t, unreachable.AlertID, backlog.AlertID, "hai loại là hai cảnh báo")
	client := l.client(t)
	limited := inGroups(groupA)
	limited.Username = "soc-nhom-a" // Đổi trạng thái đòi tên đăng nhập.

	page, err := client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: limited})
	require.NoError(t, err)
	listed := []string{}
	for _, a := range page.GetAlerts() {
		listed = append(listed, a.GetAlertId())
		require.EqualValues(t, 1, a.GetEventCount(), "bản giao lại không được cộng")
	}
	require.ElementsMatch(t, []string{unreachable.AlertID.String(), backlog.AlertID.String()}, listed)

	for _, message := range []alertcontract.Message{unreachable, backlog} {
		id := message.AlertID.String()
		_, err = client.GetAlert(t.Context(), &alertsv1.GetAlertRequest{Actor: limited, AlertId: id})
		require.NoError(t, err)

		refused, err := client.SetAlertStatus(t.Context(), &alertsv1.SetAlertStatusRequest{
			Actor: limited, Alerts: []*alertsv1.AlertRef{{AlertId: id, StatusSeq: 1}}, Status: statusInProgress,
		})
		require.NoError(t, err)
		require.Equal(t, map[string]string{id: "ALERT_VIEW_ONLY"}, problems(refused))

		changed, err := client.SetAlertStatus(t.Context(), &alertsv1.SetAlertStatusRequest{
			Actor: operator("soc-an"), Alerts: []*alertsv1.AlertRef{{AlertId: id, StatusSeq: 1}}, Status: statusInProgress,
		})
		require.NoError(t, err)
		require.Empty(t, changed.GetProblems())
	}
}
