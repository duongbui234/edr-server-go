package alertmanagement_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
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
