// Kiểm tên đăng nhập của cảnh báo về tài khoản.
package alertmanagement_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// TestAccountAlertShowsLoginName kiểm cảnh báo khoá tài khoản trả tên đăng nhập
// khi bản tin có mang, và để trống khi bản tin của bản Identity & Access cũ không
// có. Cảnh báo luật có đối tượng user.name thì không: thực thể của nó không phải
// tài khoản đó.
func TestAccountAlertShowsLoginName(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	user := uuid.New()
	// lock là bản tin khoá tài khoản như Identity & Access gửi; username rỗng là bản cũ.
	lock := func(username string) alertcontract.Message {
		id := uuid.New()
		m, err := alertcontract.Decode(&kgo.Record{Topic: alertcontract.Topic, Key: []byte(id.String()), Value: fmt.Appendf(nil,
			`{"occurrence_id":%q,"user_id":%q,"username":%q,"kind":"account_temporarily_locked","occurred_at":%q}`,
			id, user, username, baseDay.Format(time.RFC3339Nano))})
		require.NoError(t, err)
		return m
	}
	client := l.client(t)
	names := func() map[alertsv1.AlertSource]string {
		t.Helper()
		page, err := client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: everyGroup()})
		require.NoError(t, err)
		out := map[alertsv1.AlertSource]string{}
		for _, a := range page.GetAlerts() {
			detail, err := client.GetAlert(t.Context(), &alertsv1.GetAlertRequest{Actor: everyGroup(), AlertId: a.GetAlertId()})
			require.NoError(t, err)
			require.Equal(t, a.GetAccountName(), detail.GetAlert().GetAccountName())
			out[a.GetSource()] = a.GetAccountName()
		}
		return out
	}

	l.apply(t, lock(""), newMessage(t, 1, func(m *alertcontract.Message) {
		m.Observables = []alertcontract.Observable{{Name: "user.name", Type: alertcontract.ObservableUser, Value: "nan.nhan"}}
	}))
	require.Equal(t, map[alertsv1.AlertSource]string{
		alertsv1.AlertSource_ALERT_SOURCE_SYSTEM: "", alertsv1.AlertSource_ALERT_SOURCE_RULE: "",
	}, names())

	l.apply(t, lock("an.ke-toan")) // Lần khoá sau, sau khi Identity & Access được nâng cấp: cùng cảnh báo.
	require.Equal(t, "an.ke-toan", names()[alertsv1.AlertSource_ALERT_SOURCE_SYSTEM])
}
