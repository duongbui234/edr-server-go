package alertmanagement_test

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/alertmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// Vòng giao sang Integration Service (06.19 mục 21) với bên nhận giả qua mTLS: giao đủ, cô lập mục hỏng, hết hạn, đối
// soát, và cảnh báo khi đường giao hỏng.

// onlyRules là quy tắc chỉ nhận cảnh báo từ luật, để cảnh báo hệ thống do test sinh ra không chen vào số đếm.
func onlyRules(s *alertsv1.EmailRuleSpec) { s.Sources = []string{"rule"} }

// applyAlerts gộp một bản tin cho mỗi cảnh báo từ first tới last.
func (l *mailLab) applyAlerts(t *testing.T, first, last int) {
	t.Helper()
	for n := first; n <= last; n++ {
		l.apply(t, l.message(t, n, nil))
	}
}

// checkLink chạy một lượt kiểm đường gọi.
func (l *mailLab) checkLink(t *testing.T) {
	t.Helper()
	require.NoError(t, l.store.CheckEmailLink(t.Context()))
}

// waitMatches chờ tới khi số dòng khớp thoả where đúng bằng want.
func (l *mailLab) waitMatches(t *testing.T, where string, want int64) {
	t.Helper()
	eventually(t, func() bool { return l.matches(t, where) == want }, "số dòng khớp "+where)
}

// TestDeliveryHandsOverMatchesRulesAndChanges: cảnh báo khớp đi sang bên gửi kèm quy tắc của nó; sau đó đổi trạng thái,
// tăng mức, sửa người nhận và xoá quy tắc đều tới nơi.
func TestDeliveryHandsOverMatchesRulesAndChanges(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	rule := l.rule(t, onlyRules)
	require.True(t, l.list(t).GetChangesPending(), "bên gửi chưa biết quy tắc")

	_, err := l.store.StoredPosition(t.Context(), l.topic, 0)
	require.NoError(t, err)
	broker := l.clock.Now().Truncate(time.Microsecond).UTC()
	_, err = l.store.Apply(t.Context(), alertmanagement.Position{Topic: l.topic, BrokerTime: broker}, l.message(t, 1, nil))
	require.NoError(t, err)
	l.startDelivery(t)
	l.waitMatches(t, "delivery = 'delivered'", 1)

	got := l.sender.match(rule, 1)
	require.NotNil(t, got)
	require.Equal(t, "Đăng nhập sai nhiều lần", got.GetDetectionName())
	require.EqualValues(t, 3, got.GetSeverityId())
	require.Equal(t, []string{"KT-01"}, got.GetHostnames())
	require.EqualValues(t, 1, got.GetMachineCount())
	require.EqualValues(t, 1, got.GetEventCount())
	require.Equal(t, baseDay, got.GetFirstSeenAt().AsTime())
	require.False(t, got.GetTooOld())
	require.False(t, got.GetRedelivery())
	require.False(t, got.GetClosed())
	require.WithinDuration(t, l.clock.Now(), got.GetMatchedAt().AsTime(), time.Minute)
	require.Less(t, got.GetAge().AsDuration(), time.Minute)
	require.True(t, broker.Equal(got.GetTopicAt().AsTime()))
	snapshot := l.sender.ruleSnapshot(rule)
	require.Equal(t, []string{"soc@example.com"}, snapshot.GetRecipients())
	require.Equal(t, rule.GetSpec().GetName(), snapshot.GetName())
	require.EqualValues(t, 1, snapshot.GetDigestMinutes())
	eventually(t, func() bool { return !l.list(t).GetChangesPending() }, "thay đổi quy tắc tới bên gửi")
	require.Zero(t, l.list(t).GetPendingMatches())

	l.apply(t, l.message(t, 1, func(m *alertcontract.Message) { m.Severity = alertcontract.SeverityCritical }))
	eventually(t, func() bool { return l.sender.lastUpdate(1).GetSeverityId() == 5 }, "bên gửi thấy mức mới")
	client := statusClient{l.client(t)}
	_, err = client.set(t, statusResolved, "", ref(1, 1))
	require.NoError(t, err)
	eventually(t, func() bool { return l.sender.lastUpdate(1).GetClosed() }, "bên gửi biết cảnh báo đã đóng")
	l.waitMatches(t, "dirty", 0)

	saved := l.update(t, rule, func(s *alertsv1.EmailRuleSpec) { s.Recipients = []string{"moi@example.com"} })
	_, err = l.rules.DeleteEmailRule(t.Context(), &alertsv1.DeleteEmailRuleRequest{
		Actor: adminActor(), RuleId: saved.GetRuleId(), Revision: saved.GetRevision(),
	})
	require.NoError(t, err)
	eventually(t, func() bool {
		return slices.Equal(l.sender.ruleSnapshot(rule).GetRecipients(), []string{"moi@example.com"})
	}, "bên gửi thấy danh sách đã sửa của quy tắc đã xoá")
	eventually(t, func() bool { return !l.list(t).GetChangesPending() }, "thay đổi được xác nhận")
}

// refuse làm bên giả trả code cho mọi lời gọi có cảnh báo thứ n.
func refuse(n int, code codes.Code) func(*integrationv1.DeliverEmailMatchesRequest) error {
	id := alertID(n)
	return func(req *integrationv1.DeliverEmailMatchesRequest) error {
		for _, m := range req.GetMatches() {
			if bytes.Equal(m.GetAlertId(), id[:]) {
				return status.Error(code, "mục hỏng")
			}
		}
		return nil
	}
}

// TestDeliveryIsolatesTheRefusedAlert: một mục làm hỏng cả lô được tách ra và đánh dấu bị từ chối, các mục khác đi, và
// đúng một cảnh báo hệ thống báo cho người thấy.
func TestDeliveryIsolatesTheRefusedAlert(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	l.rule(t, onlyRules)
	l.sender.answer(refuse(3, codes.Internal))
	l.applyAlerts(t, 1, 8)
	l.startDelivery(t)

	l.waitMatches(t, "delivery = 'delivered'", 7)
	l.waitMatches(t, "delivery = 'rejected'", 1)
	require.Equal(t, 7, l.sender.received())
	require.EqualValues(t, 1, l.systemAlerts(t, rejectedTitle))
	require.EqualValues(t, 1, l.list(t).GetUndeliveredMatches())
	require.Equal(t, 1, l.metric(t, "edr_alert_email_matches_total", "result=rejected"))
}

// TestDeliveryCountsRefusedRulesAndUpdates: quy tắc hay cập nhật bị từ chối khi đi một mình được đếm theo loại, vì
// chúng không có dòng nào trên trang quy tắc.
func TestDeliveryCountsRefusedRulesAndUpdates(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	l.rule(t, onlyRules)
	l.sender.answer(func(req *integrationv1.DeliverEmailMatchesRequest) error {
		if len(req.GetUpdates()) > 0 || len(req.GetRules()) > 0 && len(req.GetMatches()) == 0 {
			return status.Error(codes.InvalidArgument, "mục hỏng")
		}
		return nil
	})
	l.applyAlerts(t, 1, 1)
	l.startDelivery(t)
	l.waitMatches(t, "delivery = 'delivered'", 1)
	l.apply(t, l.message(t, 1, func(m *alertcontract.Message) { m.Severity = alertcontract.SeverityCritical }))
	eventually(t, func() bool {
		return l.metric(t, "edr_alert_email_refused_total", "kind=rule") >= 1 &&
			l.metric(t, "edr_alert_email_refused_total", "kind=update") >= 1
	}, "đếm quy tắc và cập nhật bị từ chối")
}

// TestDeliveryRejectsNothingWhenEveryCallFails: mọi lời đều lỗi thì lỗi nằm ở bên nhận, không mục nào bị từ chối. Sau
// 15 phút có đúng một cảnh báo; đường thông lại thì giao đủ, và đợt hỏng sau báo lại.
func TestDeliveryRejectsNothingWhenEveryCallFails(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	l.rule(t, onlyRules)
	l.sender.down(codes.Internal)
	l.applyAlerts(t, 1, 3)
	l.startDelivery(t)
	eventually(t, func() bool { return len(l.sender.requests()) >= 3 }, "vòng giao đã thử")

	l.checkLink(t)
	require.Zero(t, l.systemAlerts(t, unreachableTitle), "chưa đủ 15 phút")
	l.clock.Advance(16 * time.Minute)
	l.checkLink(t)
	l.checkLink(t)
	require.EqualValues(t, 1, l.systemAlerts(t, unreachableTitle), "mỗi đợt đúng một cảnh báo")
	require.EqualValues(t, 3, l.matches(t, "delivery = 'pending'"))
	require.Zero(t, l.systemAlerts(t, rejectedTitle))

	l.sender.answer(nil)
	l.clock.Advance(time.Minute) // Bỏ qua lúc giãn.
	l.waitMatches(t, "delivery = 'delivered'", 3)
	require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM email_link WHERE peer = 'integration-service' AND alerted"))
	// Khoẻ liền 5 phút thì được báo lại. Lượt đối soát và ảnh quy tắc mỗi phút giữ đường gọi "khoẻ".
	eventually(t, func() bool {
		return l.number(t, "SELECT count(*) FROM email_link WHERE peer = 'integration-service' AND healthy_since IS NOT NULL") == 1
	}, "đường gọi khoẻ lại")
	l.clock.Advance(6 * time.Minute)
	l.checkLink(t)
	require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM email_link WHERE peer = 'integration-service' AND NOT alerted"))

	l.sender.down(codes.Unavailable)
	l.applyAlerts(t, 4, 4)
	l.clock.Advance(16 * time.Minute)
	l.checkLink(t)
	require.EqualValues(t, 2, l.systemAlerts(t, unreachableTitle))
}

// Bên nhận hỏng hay hồi lại giữa một vòng thì trong cùng vòng có cảnh báo lỗi khi đi một mình và cảnh báo khác đi
// được, dù không cảnh báo nào hỏng. Không được từ chối hẳn: từ chối hẳn là cảnh báo đó mất email (06.19 mục 21.1).
func TestDeliveryDoesNotRejectWhenReceiverFlapsMidCycle(t *testing.T) {
	t.Parallel()
	for name, fails := range map[string]func(call int) bool{
		// Lời cả lô và lời của cảnh báo đầu lỗi, rồi bên nhận hồi lại: hai cảnh báo sau đi được trong cùng vòng.
		"hồi lại giữa vòng": func(call int) bool { return call <= 2 },
		// Lời cả lô lỗi, cảnh báo đầu đi được, rồi bên nhận hỏng: hai cảnh báo sau lỗi trong cùng vòng.
		"hỏng giữa vòng": func(call int) bool { return call != 2 },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newMailLab(t)
			l.rule(t, onlyRules)
			calls := 0 // Chỉ đếm lời mang cảnh báo; hàm trả lời chạy dưới khoá của bên nhận giả.
			l.sender.answer(func(req *integrationv1.DeliverEmailMatchesRequest) error {
				if len(req.GetMatches()) == 0 {
					return nil
				}
				calls++
				if fails(calls) {
					return status.Error(codes.Internal, "bên nhận giả đang hỏng")
				}
				return nil
			})
			l.applyAlerts(t, 1, 3)
			l.startDelivery(t)
			eventually(t, func() bool { return l.matches(t, "failed_at IS NOT NULL OR delivery <> 'pending'") == 3 },
				"vòng giao đã đụng cả ba cảnh báo")
			l.sender.answer(nil)
			l.clock.Advance(time.Minute) // Bỏ qua lúc giãn.
			eventually(t, func() bool { return l.matches(t, "delivery <> 'pending'") == 3 }, "cả ba đã ra khỏi hàng chờ")
			require.Zero(t, l.matches(t, "delivery = 'rejected'"), "không cảnh báo nào hỏng")
			require.EqualValues(t, 3, l.matches(t, "delivery = 'delivered'"))
			require.Zero(t, l.systemAlerts(t, rejectedTitle))
		})
	}
}

// TestStaleBacklogDoesNotAlertAgain: đường gọi khoẻ nhưng còn một dòng chờ quá 15 phút (nó luôn quá hạn) thì báo một
// lần, không báo lại mỗi vòng kiểm.
func TestStaleBacklogDoesNotAlertAgain(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	l.rule(t, onlyRules)
	l.sender.answer(refuse(1, codes.Unavailable))
	l.applyAlerts(t, 1, 1)
	l.startDelivery(t)
	eventually(t, func() bool { return len(l.sender.requests()) >= 2 }, "vòng giao đã thử")

	l.clock.Advance(16 * time.Minute)
	l.checkLink(t)
	require.EqualValues(t, 1, l.systemAlerts(t, unreachableTitle))
	l.exec(t, "UPDATE email_link SET healthy_since = $1", l.clock.Now().Add(-10*time.Minute))
	l.checkLink(t)
	l.checkLink(t)
	require.EqualValues(t, 1, l.systemAlerts(t, unreachableTitle))
}

// TestDeliveryWithoutAnAddressStillRaisesTheAlert: chưa khai địa chỉ Integration Service thì dòng khớp nằm chờ, sau 15
// phút có cảnh báo, sau 7 ngày dòng bị bỏ và đếm.
func TestDeliveryWithoutAnAddressStillRaisesTheAlert(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	l.rule(t, onlyRules)
	l.applyAlerts(t, 1, 1)
	l.runDelivery(t, alertmanagement.DeliveryOptions{})

	l.clock.Advance(16 * time.Minute)
	l.checkLink(t)
	require.EqualValues(t, 1, l.systemAlerts(t, unreachableTitle))
	require.EqualValues(t, 1, l.matches(t, "delivery = 'pending'"))

	l.clock.Advance(7 * 24 * time.Hour)
	l.waitMatches(t, "delivery = 'expired'", 1)
	require.EqualValues(t, 1, l.list(t).GetUndeliveredMatches())
	require.Equal(t, 1, l.metric(t, "edr_alert_email_matches_total", "result=expired"))
}

// TestDeliveryShrinksBatchesThatAreTooLarge: bên nhận không nuốt nổi lô trên 50 thì lô giảm một nửa tới khi đi được, và
// không mục nào bị coi là hỏng.
func TestDeliveryShrinksBatchesThatAreTooLarge(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	l.rule(t, onlyRules)
	l.sender.answer(func(req *integrationv1.DeliverEmailMatchesRequest) error {
		if len(req.GetMatches()) > 50 {
			return status.Error(codes.ResourceExhausted, "lô quá lớn")
		}
		return nil
	})
	l.applyAlerts(t, 1, 120)
	l.startDelivery(t)
	l.waitMatches(t, "delivery = 'delivered'", 120)
	require.Equal(t, 120, l.sender.received())
	require.Zero(t, l.matches(t, "delivery = 'rejected'"))
}

// TestCriticalAlertGoesAheadOfTheBacklog: hàng chờ dài mức Trung bình không chặn một cảnh báo Nghiêm trọng.
func TestCriticalAlertGoesAheadOfTheBacklog(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	rule := l.rule(t, onlyRules)
	l.applyAlerts(t, 1, 1)
	// 500 dòng chờ cũ hơn, chép từ dòng thật.
	l.exec(t, `INSERT INTO alert (alert_id, source, rule_id, rule_version, title, description, attack, severity_id, risk_score,
		  entity_fields, entity_value, event_count, message_count, partial, first_seen_at, last_seen_at, created_at, last_received_at)
		SELECT sha256(convert_to('cu-' || i, 'UTF8')), source, rule_id, rule_version, title, description, attack, severity_id,
		  risk_score, entity_fields, entity_value, event_count, message_count, partial, first_seen_at, last_seen_at, created_at, last_received_at
		FROM alert, generate_series(1, 500) i`)
	l.exec(t, `INSERT INTO email_match (rule_id, alert_id, detection_name, severity_id, event_count, first_seen_at, last_seen_at,
		  closed, machine_count, hostnames, group_ids, too_old, matched_at, queued_at)
		SELECT m.rule_id, a.alert_id, m.detection_name, m.severity_id, m.event_count, m.first_seen_at, m.last_seen_at,
		  m.closed, m.machine_count, m.hostnames, m.group_ids, m.too_old, m.matched_at - interval '1 hour', m.queued_at
		FROM email_match m, alert a WHERE a.alert_id <> m.alert_id`)
	l.apply(t, l.message(t, 2, func(m *alertcontract.Message) { m.Severity = alertcontract.SeverityCritical }))
	l.startDelivery(t)
	l.waitMatches(t, "delivery = 'delivered'", 502)

	first := l.sender.requests()
	i := slices.IndexFunc(first, func(req *integrationv1.DeliverEmailMatchesRequest) bool { return len(req.GetMatches()) > 0 })
	id := alertID(2)
	require.Equal(t, id[:], first[i].GetMatches()[0].GetAlertId(), "mức cao đi ở lô đầu")
	require.NotNil(t, l.sender.match(rule, 2))
}

// TestReconcileRedeliversWhatTheSenderLost: bên gửi mất một dòng thì đối soát giao lại đúng dòng đó, đánh dấu có thể
// trùng; dòng vừa về hàng chờ không bị tính là chờ lâu.
func TestReconcileRedeliversWhatTheSenderLost(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	rule := l.rule(t, onlyRules)
	l.applyAlerts(t, 1, 2)
	l.startDelivery(t)
	l.waitMatches(t, "delivery = 'delivered'", 2)

	l.clock.Advance(20 * time.Hour)
	l.sender.forget(rule.GetRuleId(), alertID(1))
	eventually(t, func() bool { return l.sender.match(rule, 1).GetRedelivery() }, "dòng bị mất được giao lại")
	require.False(t, l.sender.match(rule, 2).GetRedelivery())
	l.waitMatches(t, "delivery = 'delivered'", 2)
	require.Less(t, 19*time.Hour, l.sender.match(rule, 1).GetAge().AsDuration(), "tuổi tính từ lúc khớp")
	l.checkLink(t)
	require.Zero(t, l.systemAlerts(t, unreachableTitle))
}

// TestOnlyOneInstanceDelivers: hai bản Alert Management thì một bản giữ khoá giao; bản đó dừng thì bản kia tiếp.
func TestOnlyOneInstanceDelivers(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	rule := l.rule(t, onlyRules)
	locks := func() int64 {
		return l.number(t, `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND granted
			AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`)
	}
	stopFirst := l.startDelivery(t)
	eventually(t, func() bool { return locks() == 1 }, "bản thứ nhất giữ khoá")
	second := newFakeSender()
	l.runDelivery(t, alertmanagement.DeliveryOptions{Client: second.serve(t)})

	l.applyAlerts(t, 1, 1)
	l.waitMatches(t, "delivery = 'delivered'", 1)
	require.Equal(t, 1, l.sender.received())
	require.Zero(t, second.received())
	require.EqualValues(t, 1, locks())

	stopFirst()
	l.applyAlerts(t, 2, 2)
	// Không đếm số lần khớp của bản kia: vừa giành khoá thì nó đối soát, và giao lại cả lần khớp 1 mà bên nhận của nó chưa
	// có. Số đếm có thể nhảy từ 0 lên 2, nên chỉ hỏi lần khớp 2 đã tới chưa.
	eventually(t, func() bool { return second.match(rule, 2) != nil }, "bản kia tiếp quản")
	require.Equal(t, 1, l.sender.received())
}

// TestDeliveryCarriesRuleOfADeletedRule: quy tắc xoá ngay sau khi khớp vẫn đi kèm cảnh báo, kể cả khi đã quá 25 giờ.
func TestDeliveryCarriesRuleOfADeletedRule(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	rule := l.rule(t, onlyRules)
	l.applyAlerts(t, 1, 1)
	_, err := l.rules.DeleteEmailRule(t.Context(), &alertsv1.DeleteEmailRuleRequest{
		Actor: adminActor(), RequestId: uuid.NewString(), RuleId: rule.GetRuleId(), Revision: rule.GetRevision(),
	})
	require.NoError(t, err)
	l.clock.Advance(30 * time.Hour)
	l.startDelivery(t)
	l.waitMatches(t, "delivery = 'delivered'", 1)
	require.Equal(t, []string{"soc@example.com"}, l.sender.ruleSnapshot(rule).GetRecipients())
}
