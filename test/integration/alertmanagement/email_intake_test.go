package alertmanagement_test

import (
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/alertmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// Xét quy tắc email trong giao dịch nhận (06.19 mục 19): mức, nguồn, bật tắt, khớp lại, đổi trạng thái, và lỗi của phần
// email không được chạm tới việc nhận cảnh báo (Đ17).

// TestIntakeMatchesRulesByLevelAndSource: chỉ quy tắc đang bật, đúng mức và đúng nguồn khớp; cảnh báo tăng mức thì quy
// tắc ngưỡng cao hơn mới khớp và dòng đã khớp được nâng mức.
func TestIntakeMatchesRulesByLevelAndSource(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	high := l.rule(t, func(s *alertsv1.EmailRuleSpec) { s.MinSeverity = alertcontract.SeverityHigh })
	l.rule(t, func(s *alertsv1.EmailRuleSpec) { s.Sources = []string{"ioc"} })
	l.rule(t, func(s *alertsv1.EmailRuleSpec) { s.Enabled = false })
	medium := l.rule(t, nil)

	l.apply(t, l.message(t, 1, nil))
	require.EqualValues(t, 1, l.matches(t, "true"))
	require.EqualValues(t, 1, l.number(t, `SELECT count(*) FROM email_match
		WHERE rule_id = $1 AND delivery = 'pending' AND NOT too_old AND NOT closed AND NOT dirty
		  AND severity_id = 3 AND event_count = 1 AND machine_count = 1 AND hostnames = '{KT-01}'
		  AND group_ids = $2::uuid[] AND detection_name = 'Đăng nhập sai nhiều lần' AND topic_at IS NULL`,
		medium.GetRuleId(), []uuid.UUID{groupA}))
	require.Equal(t, 1, l.metric(t, "edr_alert_email_matches_total", "result=queued"))

	l.apply(t, l.message(t, 1, func(m *alertcontract.Message) { m.Severity = alertcontract.SeverityHigh }))
	require.EqualValues(t, 1, l.matches(t, "rule_id = '"+high.GetRuleId()+"' AND severity_id = 4 AND event_count = 2"))
	require.EqualValues(t, 1, l.matches(t, "rule_id = '"+medium.GetRuleId()+"' AND severity_id = 4 AND event_count = 1 AND dirty"),
		"dòng đã khớp giữ số liệu lúc khớp, chỉ đổi mức")
	require.EqualValues(t, 2, l.matches(t, "true"), "mỗi quy tắc một dòng cho một cảnh báo")
}

// TestIntakeSkipsRulesSavedAfterTheMessageAndOldMessages: bản tin tạo quá 24 giờ chỉ ghi "quá cũ" (Q35); bản tin mới
// của cùng cảnh báo khớp lại và được gửi (Đ33).
func TestIntakeRecordsOldMessagesAndRematchesThem(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	l.rule(t, nil)
	l.apply(t, l.message(t, 1, func(m *alertcontract.Message) { m.CreatedAt = l.clock.Now().Add(-25 * time.Hour) }))
	require.EqualValues(t, 1, l.matches(t, "too_old AND delivery = 'pending'"), "vẫn đi sang bên gửi để ghi lịch sử")
	require.Equal(t, 1, l.metric(t, "edr_alert_email_matches_total", "result=too_old"))

	l.apply(t, l.message(t, 1, nil))
	require.EqualValues(t, 1, l.matches(t, "NOT too_old AND delivery = 'pending' AND event_count = 2"))
}

// TestIntakeRematchesAfter25Hours: cảnh báo đã gửi không được hỏi lại trong 25 giờ; sau đó một bản tin mới khớp lại.
func TestIntakeRematchesAfter25Hours(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	l.rule(t, nil)
	l.apply(t, l.message(t, 1, nil))
	l.exec(t, "UPDATE email_match SET delivery = 'delivered'")

	l.clock.Advance(time.Hour)
	l.apply(t, l.message(t, 1, nil))
	require.EqualValues(t, 1, l.matches(t, "delivery = 'delivered' AND event_count = 1"), "không hỏi lại")

	l.clock.Advance(25 * time.Hour)
	l.apply(t, l.message(t, 1, nil))
	require.EqualValues(t, 1, l.matches(t, "delivery = 'pending' AND event_count = 3"))
}

// TestStatusChangeMarksMatches: đóng cảnh báo thì dòng khớp mang cờ đóng để bên gửi bỏ mục chưa gửi; mở lại thì lần
// khớp sau được tính là mới.
func TestStatusChangeMarksMatches(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	l.rule(t, nil)
	l.apply(t, l.message(t, 1, nil))
	l.exec(t, "UPDATE email_match SET delivery = 'delivered'")
	client := statusClient{l.client(t)}

	_, err := client.set(t, statusResolved, "", ref(1, 1))
	require.NoError(t, err)
	require.EqualValues(t, 1, l.matches(t, "closed AND dirty AND NOT reopened"))

	_, err = client.set(t, statusInProgress, "điều tra lại", ref(1, 2))
	require.NoError(t, err)
	require.EqualValues(t, 1, l.matches(t, "NOT closed AND dirty AND reopened"))

	l.apply(t, l.message(t, 1, nil))
	require.EqualValues(t, 1, l.matches(t, "delivery = 'pending' AND NOT reopened AND event_count = 2"))
}

// TestIntakeSurvivesEmailFailures: mọi kiểu lỗi của phần xét để lại cảnh báo đã lưu, offset đã đi và một dòng xét lại;
// sửa xong thì lượt xét lại khớp (Đ17).
func TestIntakeSurvivesEmailFailures(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		setup func(t *testing.T, l *mailLab)        // Chạy trước bản tin đầu.
		spoil func(t *testing.T, l *mailLab) func() // Làm hỏng rồi trả hàm sửa.
	}{
		{"ghi dòng khớp vi phạm ràng buộc", nil, func(t *testing.T, l *mailLab) func() {
			l.exec(t, "ALTER TABLE email_match ADD CONSTRAINT boom CHECK (false) NOT VALID")
			return func() { l.exec(t, "ALTER TABLE email_match DROP CONSTRAINT boom") }
		}},
		{"quét kết quả lỗi ở phía Go", func(t *testing.T, l *mailLab) {
			l.apply(t, l.message(t, 1, func(m *alertcontract.Message) { m.Severity = alertcontract.SeverityLow }))
		}, func(t *testing.T, l *mailLab) func() {
			// pgx không đổi được "infinity" sang time.Time, nên câu facts lỗi ở bước quét.
			l.exec(t, "UPDATE alert SET last_seen_at = 'infinity'")
			return func() { l.exec(t, "UPDATE alert SET last_seen_at = $1", baseDay) }
		}},
		{"câu tìm quy tắc quá 2 giây", nil, func(t *testing.T, l *mailLab) func() {
			lock, err := l.admin.BeginTx(t.Context(), nil)
			require.NoError(t, err)
			t.Cleanup(func() { _ = lock.Rollback() })
			_, err = lock.ExecContext(t.Context(), "LOCK TABLE email_rule")
			require.NoError(t, err)
			return func() { require.NoError(t, lock.Rollback()) }
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newMailLab(t)
			l.rule(t, nil)
			if tt.setup != nil {
				tt.setup(t, l)
			}
			repair := tt.spoil(t, l)
			before := l.position(t)

			l.apply(t, l.message(t, 1, nil))
			require.Greater(t, l.position(t), before, "offset đi tiếp")
			require.Zero(t, l.number(t, "SELECT count(*) FROM alert_reject"))
			require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM email_recheck WHERE from_error"))
			require.Equal(t, 1, l.metric(t, "edr_alert_email_eval_failures_total"))

			repair()
			require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM alert"), "cảnh báo vẫn được lưu")
			require.EqualValues(t, 1, l.list(t).GetUnevaluatedAlerts())
			require.Zero(t, l.matches(t, "true"))
			require.NoError(t, l.store.RecheckEmail(t.Context(), sql.NullInt64{}))
			require.EqualValues(t, 1, l.matches(t, "delivery = 'pending'"))
			require.Zero(t, l.number(t, "SELECT count(*) FROM email_recheck"), "không có quy tắc theo nhóm thì không còn gì để chờ")
			require.Zero(t, l.metric(t, "edr_alert_email_recheck_expired_total"))
		})
	}
}

// TestRecheckGivesUpAfter24Hours: dòng luôn lỗi được thử lại giãn dần tới 1 giờ, không chặn dòng khác, và sau 24 giờ bị
// bỏ, có đếm.
func TestRecheckGivesUpAfter24Hours(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	l.rule(t, nil)
	l.exec(t, "ALTER TABLE email_match ADD CONSTRAINT boom CHECK (false) NOT VALID")
	l.apply(t, l.message(t, 1, nil), l.message(t, 2, nil))

	recheck := func() {
		t.Helper()
		require.NoError(t, l.store.RecheckEmail(t.Context(), sql.NullInt64{}))
	}
	attempts := func(n int) int64 {
		t.Helper()
		id := alertID(n)
		return l.number(t, "SELECT attempts FROM email_recheck WHERE alert_id = $1", id[:])
	}
	recheck()
	require.EqualValues(t, 1, attempts(1))
	recheck()
	require.EqualValues(t, 1, attempts(1), "chưa hết lúc giãn thì không thử")
	for range 12 {
		l.clock.Advance(time.Hour) // Lần giãn dài nhất là 1 giờ nên mỗi bước đều tới lượt.
		recheck()
	}
	require.EqualValues(t, 13, attempts(1))

	// Chỉ cảnh báo 1 còn hỏng: cảnh báo 2 được xét, không bị dòng hỏng chặn.
	l.exec(t, "ALTER TABLE email_match DROP CONSTRAINT boom")
	l.exec(t, "ALTER TABLE email_match ADD CONSTRAINT boom CHECK (alert_id <> '\\x"+alertID(1).String()+"'::bytea) NOT VALID")
	l.clock.Advance(time.Hour)
	recheck()
	require.EqualValues(t, 1, l.matches(t, "true"))
	require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM email_recheck"))

	l.clock.Advance(12 * time.Hour) // Quá 24 giờ từ lần nhận đầu.
	recheck()
	require.Zero(t, l.number(t, "SELECT count(*) FROM email_recheck"))
	require.Equal(t, 1, l.metric(t, "edr_alert_email_eval_dropped_total"))
}

// TestRecheckFailureAfterTheTreeWaitShowsAsUnevaluated: dòng không sinh từ lỗi (đang chờ cây) mà lượt xét lại hỏng vẫn
// được đếm ở trang Quy tắc.
func TestRecheckFailureAfterTheTreeWaitShowsAsUnevaluated(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	l.rule(t, nil)
	l.exec(t, "ALTER TABLE email_match ADD CONSTRAINT boom CHECK (false) NOT VALID")
	l.apply(t, l.message(t, 1, nil))
	l.exec(t, "UPDATE email_recheck SET from_error = false") // Như dòng đã qua một lượt xét và đang chờ cây.
	require.Zero(t, l.list(t).GetUnevaluatedAlerts(), "dòng chỉ đang chờ cây thì không phải lỗi")
	require.NoError(t, l.store.RecheckEmail(t.Context(), sql.NullInt64{Int64: 1 << 62, Valid: true}))
	require.EqualValues(t, 1, l.list(t).GetUnevaluatedAlerts())
}

// TestIntakeKeepsRulesVersionForRecheck: quy tắc đặt sau lúc nhận bản tin không áp cho dòng xét lại của bản tin đó (Q34).
func TestIntakeKeepsRulesVersionForRecheck(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	before := l.rule(t, nil)
	l.exec(t, "ALTER TABLE email_match ADD CONSTRAINT boom CHECK (false) NOT VALID")
	l.apply(t, l.message(t, 1, nil))
	l.exec(t, "ALTER TABLE email_match DROP CONSTRAINT boom")
	l.rule(t, nil) // Đặt sau lúc nhận.
	l.update(t, before, func(s *alertsv1.EmailRuleSpec) { s.Recipients = []string{"moi@example.com"} })

	require.NoError(t, l.store.RecheckEmail(t.Context(), sql.NullInt64{}))
	require.EqualValues(t, 1, l.matches(t, "true"))
	require.EqualValues(t, 1, l.matches(t, "rule_id = '"+before.GetRuleId()+"'"), "sửa người nhận không làm mất dòng xét lại")
}

// TestSavingARuleDoesNotRescanOldAlerts: lưu một quy tắc, mới hay sửa, không tự xét lại cảnh báo đã lưu; chỉ bản tin
// tới sau lúc lưu mới khớp (Q34). Không có điều này thì hạ mức của một quy tắc là gửi thư về mọi cảnh báo cũ.
func TestSavingARuleDoesNotRescanOldAlerts(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	// Quy tắc chỉ nhận mức Nghiêm trọng, nên cảnh báo mức Trung bình của bản tin đầu không khớp.
	rule := l.rule(t, func(s *alertsv1.EmailRuleSpec) { s.MinSeverity = alertcontract.SeverityCritical })
	l.apply(t, l.message(t, 1, nil))
	require.Zero(t, l.matches(t, "true"))

	// Hạ mức của quy tắc cũ và thêm một quy tắc khớp được, rồi chạy cả lượt xét lại.
	l.update(t, rule, func(s *alertsv1.EmailRuleSpec) { s.MinSeverity = alertcontract.SeverityMedium })
	l.rule(t, nil)
	require.NoError(t, l.store.RecheckEmail(t.Context(), sql.NullInt64{}))
	require.Zero(t, l.matches(t, "true"), "lưu quy tắc không xét lại cảnh báo cũ")

	l.apply(t, l.message(t, 1, nil))
	require.EqualValues(t, 2, l.matches(t, "delivery = 'pending'"), "bản tin mới thì cả hai quy tắc khớp")
}

// TestAppliedPositionKeepsTopicTime: giờ broker của bản ghi đi theo dòng khớp, để đo độ trễ từ topic tới hộp thư.
func TestAppliedPositionKeepsTopicTime(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	l.rule(t, nil)
	_, err := l.store.StoredPosition(t.Context(), l.topic, 0)
	require.NoError(t, err)
	broker := time.Date(2026, 12, 28, 3, 4, 5, 0, time.UTC)
	_, err = l.store.Apply(t.Context(), alertmanagement.Position{Topic: l.topic, BrokerTime: broker}, l.message(t, 1, nil))
	require.NoError(t, err)
	var at time.Time
	require.NoError(t, l.admin.QueryRowContext(t.Context(), "SELECT topic_at FROM email_match").Scan(&at))
	require.True(t, broker.Equal(at))
}
