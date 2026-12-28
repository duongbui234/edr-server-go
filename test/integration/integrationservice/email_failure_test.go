package integrationservice_test

// Máy chủ thư từ chối, im lặng hay đứng: thử lại, bỏ hẳn và hạn của một thư (06.22 mục 21.2,
// 22.3 và 27).

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/email/smtptest"
)

// rcpts đếm số lệnh RCPT máy chủ thư đã nhận, tức số lượt đã tới bước người nhận.
func (e *emailLab) rcpts() int {
	n := 0
	for _, line := range e.server.Lines() {
		if strings.HasPrefix(line.Text, "RCPT ") {
			n++
		}
	}
	return n
}

// pairAttempts trả số lượt hỏng liền nhau của cặp thư cảnh báo của address.
func (e *emailLab) pairAttempts(t *testing.T, address string) int {
	t.Helper()
	return e.count(t, "SELECT coalesce(sum(attempts), 0) FROM email_pair WHERE address = $1 AND NOT notice", address)
}

// pairError trả mã lỗi của lượt gần nhất của cặp.
func (e *emailLab) pairError(t *testing.T, address string) string {
	t.Helper()
	var code string
	require.NoError(t, e.admin.QueryRowContext(t.Context(),
		"SELECT error_code FROM email_pair WHERE address = $1 AND NOT notice", address).Scan(&code))
	return code
}

// RCPT 550 bỏ hẳn; 450 và 5.7.x thử tiếp, và đi được khi máy chủ nhận lại (Đ31).
func TestRecipientRepliesDecidePermanentOrRetry(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.server.Change(func(c *smtptest.Config) {
		c.Recipient = func(address string) string {
			switch address {
			case "sai@example.test":
				return "550 5.1.1 no such user"
			case "cho@example.test":
				return "450 4.2.0 try later"
			case "relay@example.test":
				return "550 5.7.1 relaying denied"
			}
			return ""
		}
	})
	rule := testRule("Kho", "sai@example.test", "cho@example.test", "relay@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	eventually(t, func() bool { return e.rcpts() == 3 && e.pending(t) == 2 && e.inFlight(t) == 0 }, "ba lượt xong")
	require.Equal(t, map[string]int{"failed/RECIPIENT_REJECTED": 1, "pending": 2}, e.items(t))
	require.Equal(t, "SMTP_TEMPORARY", e.pairError(t, "cho@example.test"))
	require.Equal(t, "RELAY_DENIED", e.pairError(t, "relay@example.test"))
	require.Zero(t, e.count(t, "SELECT count(*) FROM smtp_status WHERE link_failing_since IS NOT NULL"),
		"tới được RCPT là đường đang thông")
	require.Equal(t, 1, e.count(t, "SELECT count(*) FROM smtp_status WHERE delivery_failing_since IS NOT NULL"))

	e.server.Change(func(c *smtptest.Config) { c.Recipient = nil })
	e.advance(11 * time.Second)
	mails := e.waitMails(t, 2)
	require.ElementsMatch(t, []string{"cho@example.test", "relay@example.test"}, []string{mails[0].To, mails[1].To})
	require.Len(t, e.quiet(t), 2)
	require.Equal(t, map[string]int{"failed/RECIPIENT_REJECTED": 1, "sent": 2}, e.items(t))
	require.Zero(t, e.count(t, "SELECT count(*) FROM smtp_status WHERE delivery_failing_since IS NOT NULL"))
}

// Trả lời ở DATA và sau dấu chấm: chỉ 5xx khác 5.7.x sau dấu chấm mới bỏ hẳn. Máy chủ đã
// nói chưa nhận thì lượt không tính là "không rõ".
func TestContentRepliesDecidePermanentOrRetry(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		replies   map[smtptest.Step]string // Câu trả lời thay thế của máy chủ.
		permanent bool                     // Mục bị bỏ hẳn.
		code      string                   // Mã ghi ở cặp khi còn thử tiếp, hay ở mục khi bỏ.
	}{
		"DATA 554":           {replies: map[smtptest.Step]string{smtptest.Data: "554 5.0.0 no"}, code: "SMTP_TEMPORARY"},
		"sau dấu chấm 451":   {replies: map[smtptest.Step]string{smtptest.Dot: "451 4.3.0 later"}, code: "SMTP_TEMPORARY"},
		"sau dấu chấm 5.7.1": {replies: map[smtptest.Step]string{smtptest.Dot: "550 5.7.1 denied"}, code: "RELAY_DENIED"},
		"sau dấu chấm 554": {replies: map[smtptest.Step]string{smtptest.Dot: "554 5.6.0 bad content"}, permanent: true,
			code: "MESSAGE_REJECTED"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEmailLab(t, emailSetup{})
			e.server.Change(func(c *smtptest.Config) { c.Replies = tt.replies })
			rule := testRule("Kho", "truc@example.test")
			e.send(t, rule, e.testMatch(rule, 5, "gấp"))
			if tt.permanent {
				eventually(t, func() bool { return e.pending(t) == 0 }, "mục bị bỏ")
				require.Equal(t, map[string]int{"failed/" + tt.code: 1}, e.items(t))
				require.Zero(t, e.count(t, "SELECT coalesce(sum(unknown_count), 0) FROM email_item"))
				e.advance(2 * time.Minute)
				require.Zero(t, e.still(t))
				require.Equal(t, 1, e.dots(), "không thử nữa")
				return
			}
			eventually(t, func() bool { return e.pairAttempts(t, "truc@example.test") == 1 }, "lượt đầu hỏng")
			require.Equal(t, tt.code, e.pairError(t, "truc@example.test"))
			require.Zero(t, e.count(t, "SELECT coalesce(sum(unknown_count), 0) FROM email_item"), "máy chủ nói chưa nhận")
			e.server.Change(func(c *smtptest.Config) { c.Replies = nil })
			e.advance(11 * time.Second)
			require.Len(t, e.quiet(t), 1) // Chờ cả lúc kết quả đã ghi: thư tới máy chủ trước khi mục thành "sent".
			require.Equal(t, map[string]int{"sent": 1}, e.items(t))
		})
	}
}

// Lỗi tạm thử lại sau 10, 20, 40 rồi 60 giây, và giữ 60 giây (Q21).
func TestTemporaryFailureBacksOff(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.server.Change(func(c *smtptest.Config) { c.Replies = map[smtptest.Step]string{smtptest.Rcpt: "450 4.2.0 later"} })
	rule := testRule("Kho", "truc@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	for i, wait := range []time.Duration{10, 20, 40, 60, 60} {
		eventually(t, func() bool { return e.pairAttempts(t, "truc@example.test") == i+1 }, "lượt hỏng được ghi")
		e.advance(wait*time.Second - 3*time.Second)
		e.still(t)
		require.Equal(t, i+1, e.rcpts(), "chưa tới hạn thử lại thứ %d", i+1)
		e.advance(3 * time.Second)
		eventually(t, func() bool { return e.rcpts() == i+2 }, "thử lại đúng hạn")
	}
}

// Một người nhận đang lỗi không làm người kia chậm, chỉ tốn một lượt của trần, và khi nhận
// được thì một thư mang mọi cảnh báo đang chờ (Đ22, Đ24).
func TestFailingRecipientGetsOneMailWithEverything(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.server.Change(func(c *smtptest.Config) {
		c.Recipient = func(address string) string {
			if address == "loi@example.test" {
				return "450 4.2.0 later"
			}
			return ""
		}
	})
	rule := testRule("Kho", "tot@example.test", "loi@example.test")
	for i := range 10 {
		e.send(t, rule, e.testMatch(rule, 5, fmt.Sprintf("đầu %d", i)))
		e.waitMails(t, i+1)
	}
	for i := range 30 {
		e.send(t, rule, e.testMatch(rule, 5, fmt.Sprintf("sau %d", i)))
	}
	require.Equal(t, 10, e.still(t))
	e.advance(5 * time.Minute)
	mails := e.waitMails(t, 11)
	require.Equal(t, "[EDR] 30 cảnh báo, cao nhất Nghiêm trọng (Kho)", mails[10].Subject)
	require.Equal(t, 1, e.count(t, "SELECT cardinality(immediate_at) FROM email_pair WHERE address = 'loi@example.test'"))

	e.server.Change(func(c *smtptest.Config) { c.Recipient = nil })
	e.advance(time.Minute + time.Second)
	mails = e.waitMails(t, 12)
	require.Equal(t, "loi@example.test", mails[11].To)
	require.Equal(t, "[EDR] 40 cảnh báo, cao nhất Nghiêm trọng (Kho)", mails[11].Subject)
	require.Len(t, e.quiet(t), 12)
	require.Equal(t, map[string]int{"sent": 80}, e.items(t))
}

// Máy chủ thư ngừng rồi trở lại: một thư gộp mỗi người mỗi quy tắc, phần chờ quá 24 giờ ghi
// EXPIRED (Đ24, Q21).
func TestOutageThenOneMailAndExpiry(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.server.Change(func(c *smtptest.Config) { c.Replies = map[smtptest.Step]string{smtptest.Greeting: "421 4.3.0 closing"} })
	rule := testRule("Kho", "truc@example.test", "ktv@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "quá hạn"))
	e.advance(2 * time.Hour)
	e.send(t, rule, e.testMatch(rule, 5, "còn hạn một"), e.testMatch(rule, 4, "còn hạn hai"))
	e.advance(23 * time.Hour)
	eventually(t, func() bool { return e.items(t)["failed/EXPIRED"] == 2 }, "mục quá 24 giờ được đóng")
	require.Equal(t, 1, e.count(t, "SELECT count(*) FROM smtp_status WHERE link_failing_since IS NOT NULL"))

	e.server.Change(func(c *smtptest.Config) { c.Replies = nil })
	e.advance(time.Minute + time.Second)
	mails := e.waitMails(t, 2)
	for _, mail := range mails {
		require.Equal(t, "[EDR] 2 cảnh báo, cao nhất Nghiêm trọng (Kho)", mail.Subject)
		require.NotContains(t, mail.Body, "quá hạn")
	}
	require.Len(t, e.quiet(t), 2)
	require.Equal(t, map[string]int{"sent": 4, "failed/EXPIRED": 2}, e.items(t))
}

// Đã ghi dấu chấm mà không có trả lời rõ: thử lại, đủ ba bản thì thôi và ghi
// DELIVERY_UNKNOWN (Đ34, Q22).
func TestDeliveryUnknownStopsAfterThreeCopies(t *testing.T) {
	t.Parallel()
	for name, edit := range map[string]func(*smtptest.Config){
		"đứt sau dấu chấm":  func(c *smtptest.Config) { c.Drop = smtptest.Dot },
		"không bao giờ trả": func(c *smtptest.Config) { c.Hang = smtptest.Dot },
		"trả lời không đọc được": func(c *smtptest.Config) {
			c.Replies = map[smtptest.Step]string{smtptest.Dot: "xyz"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEmailLab(t, emailSetup{options: replyTimeout(300 * time.Millisecond)})
			e.server.Change(edit)
			rule := testRule("Kho", "truc@example.test")
			e.send(t, rule, e.testMatch(rule, 5, "gấp"))
			e.advanceUntil(t, 61*time.Second, func() bool { return e.items(t)["failed/DELIVERY_UNKNOWN"] == 1 }, "bỏ sau ba lượt")
			require.Equal(t, 3, e.dots())
			e.advance(2 * time.Minute)
			e.still(t)
			require.Equal(t, 3, e.dots(), "không gửi bản thứ tư")
			require.Equal(t, float64(3), e.metric(t, "edr_integration_email_total", "result", "unknown"))
			// Mục có thể đã tới nên vẫn chặn: cảnh báo khớp lại không sinh thư (Đ33).
			again := e.testMatch(rule, 5, "gấp")
			again.AlertId = firstAlert(t, e)
			again.MatchedAt = timestamppb.New(e.clock.now())
			e.send(t, rule, again)
			require.Zero(t, e.pending(t))
		})
	}
}

// firstAlert trả alert_id của mục đầu tiên trong kho.
func firstAlert(t *testing.T, e *emailLab) []byte {
	t.Helper()
	var id []byte
	require.NoError(t, e.admin.QueryRowContext(t.Context(), "SELECT subject_id FROM email_item ORDER BY item_id LIMIT 1").Scan(&id))
	return id
}

// Cảnh báo đã bỏ mà chắc chắn chưa tới ai thì không chặn lần khớp sau; đã gửi thì chặn (Đ33).
func TestOnlyUndeliveredItemsAllowANewEmail(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	rule := testRule("Kho", "truc@example.test")
	stale := e.testMatch(rule, 5, "quá cũ")
	stale.TooOld = true
	e.send(t, rule, stale)
	require.Equal(t, map[string]int{"too_old": 1}, e.items(t))
	require.Equal(t, float64(1), e.metric(t, "edr_integration_email_items_total", "state", "too_old"))
	e.send(t, rule, stale) // Cùng lần khớp giao lại: không thêm dòng lịch sử.
	require.Equal(t, map[string]int{"too_old": 1}, e.items(t))

	again := func(old *integrationv1.EmailMatch) *integrationv1.EmailMatch {
		match := e.testMatch(rule, 5, old.GetDetectionName())
		match.AlertId = old.GetAlertId()
		e.advance(time.Millisecond) // Lần khớp mới có giờ khớp khác.
		match.MatchedAt = timestamppb.New(e.clock.now())
		return match
	}
	e.send(t, rule, again(stale))
	e.waitMails(t, 1)
	e.send(t, rule, again(stale))
	require.Len(t, e.quiet(t), 1)
	require.Equal(t, map[string]int{"too_old": 1, "sent": 1}, e.items(t))
}

// Thư báo đang thử lại và cảnh báo mới của cùng quy tắc, cùng người đi hai thư riêng (Đ15).
func TestNoticeAndAlertNeverShareAMail(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.server.Change(func(c *smtptest.Config) { c.Replies = map[smtptest.Step]string{smtptest.Rcpt: "450 4.2.0 later"} })
	rule := testRule("Kho", "truc@example.test")
	e.deliver(t, &integrationv1.DeliverEmailMatchesRequest{
		Rules:   []*integrationv1.EmailRuleSnapshot{rule},
		Notices: []*integrationv1.EmailRuleNotice{{NoticeId: "0b8a1c2d-3e4f-5a6b-8c7d-9e0f1a2b3c4d", RuleId: rule.GetRuleId(), GroupName: "Kế toán"}},
	})
	eventually(t, func() bool { return e.rcpts() == 1 && e.inFlight(t) == 0 }, "thư báo hỏng một lượt")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	eventually(t, func() bool { return e.rcpts() == 2 && e.inFlight(t) == 0 }, "cảnh báo hỏng một lượt")
	require.Equal(t, map[string]int{"pending": 2}, e.items(t))
	e.server.Change(func(c *smtptest.Config) { c.Replies = nil })
	e.advance(time.Minute)
	mails := e.waitMails(t, 2)
	require.ElementsMatch(t, []string{"[EDR] Nghiêm trọng: gấp", `[EDR] Quy tắc "Kho": nhóm không còn`},
		[]string{mails[0].Subject, mails[1].Subject})
	require.Len(t, e.quiet(t), 2)
}

// Gỡ người nhận khi thư đang thử lại: không thử nữa, lịch sử ghi đã gỡ (Đ25).
func TestRemovedRecipientStopsRetrying(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.server.Change(func(c *smtptest.Config) { c.Replies = map[smtptest.Step]string{smtptest.Rcpt: "450 4.2.0 later"} })
	rule := testRule("Kho", "cu@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	eventually(t, func() bool { return e.pairAttempts(t, "cu@example.test") == 1 }, "lượt đầu hỏng")
	rule.Recipients = []string{"moi@example.test"}
	e.server.Change(func(c *smtptest.Config) { c.Replies = nil })
	e.deliver(t, &integrationv1.DeliverEmailMatchesRequest{Rules: []*integrationv1.EmailRuleSnapshot{rule}})
	mails := e.waitMails(t, 1)
	require.Equal(t, "moi@example.test", mails[0].To)
	e.advance(time.Minute)
	eventually(t, func() bool { return e.pending(t) == 0 }, "mục của người bị gỡ được đóng")
	require.Len(t, e.quiet(t), 1)
	require.Equal(t, map[string]int{"sent": 1, "removed/RECIPIENT_REMOVED": 1}, e.items(t))
}

// Cặp đã hỏng mà mọi mục đã đóng thì cảnh báo mới theo cửa sổ gom như cặp chưa hỏng (22.1).
func TestAPairWithNothingOwedStartsOver(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.server.Change(func(c *smtptest.Config) { c.Replies = map[smtptest.Step]string{smtptest.Rcpt: "450 4.2.0 later"} })
	rule := testRule("Kho", "truc@example.test")
	first := e.testMatch(rule, 5, "đã đóng")
	e.send(t, rule, first)
	eventually(t, func() bool { return e.pairAttempts(t, "truc@example.test") == 1 }, "lượt đầu hỏng")
	e.deliver(t, &integrationv1.DeliverEmailMatchesRequest{Updates: []*integrationv1.EmailMatchUpdate{
		{RuleId: rule.GetRuleId(), AlertId: first.GetAlertId(), Closed: true, SeverityId: 5},
	}})
	e.advance(11 * time.Second)
	eventually(t, func() bool { return e.pending(t) == 0 && e.inFlight(t) == 0 }, "mục đã đóng được bỏ")
	e.server.Change(func(c *smtptest.Config) { c.Replies = nil })

	e.send(t, rule, e.testMatch(rule, 4, "mới"))
	require.Zero(t, e.pairAttempts(t, "truc@example.test"))
	require.Zero(t, e.still(t), "chờ cửa sổ gom như cặp chưa hỏng")
	e.advance(5*time.Minute + time.Second)
	require.Len(t, e.waitMails(t, 1), 1)
}

// Mục cũ mang giờ lưu muộn hơn lần nhận kế (đồng hồ lùi) không làm cặp mất số lượt hỏng và
// giờ thử lại (22.1).
func TestClockSkewKeepsTheRetryState(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.server.Change(func(c *smtptest.Config) { c.Replies = map[smtptest.Step]string{smtptest.Rcpt: "450 4.2.0 later"} })
	rule := testRule("Kho", "truc@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "trước"))
	eventually(t, func() bool { return e.pairAttempts(t, "truc@example.test") == 1 }, "lượt đầu hỏng")
	e.stop() // Không để luồng gửi thử lại trong lúc đọc cặp.
	e.advance(-5 * time.Minute)
	e.send(t, rule, e.testMatch(rule, 5, "sau khi lùi giờ"))
	require.Equal(t, 1, e.pairAttempts(t, "truc@example.test"))
	require.Equal(t, 1, e.count(t, "SELECT count(*) FROM email_pair WHERE next_try_at IS NOT NULL"))
}

// Giờ trong thư theo múi của EDR_TIMEZONE (Đ29).
func TestMailTimesUseTheConfiguredZone(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{options: func(o *integrationservice.EmailSenderOptions) { o.Location = time.UTC }})
	rule := testRule("Kho", "truc@example.test")
	match := e.testMatch(rule, 5, "gấp")
	match.LastSeenAt = timestamppb.New(time.Date(2026, 12, 28, 15, 4, 5, 0, time.UTC))
	e.send(t, rule, match)
	body := e.waitMails(t, 1)[0].Body
	require.Contains(t, body, "Giờ theo múi UTC")
	require.Contains(t, body, "Lần cuối: 28/12/2026 15:04:05")
}

// Lượt của thư báo không đụng mục cảnh báo của cùng quy tắc và người nhận, kể cả mục đã đóng
// đang nằm trong một thư gửi dở: không thì lịch sử ghi "bỏ vì đã đóng" cho thư đã đi (22.2).
func TestNoticeClaimLeavesAlertItemsAlone(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.server.Change(func(c *smtptest.Config) { c.Hang = smtptest.Dot })
	rule := testRule("Kho", "truc@example.test")
	match := e.testMatch(rule, 5, "gấp")
	e.send(t, rule, match)
	eventually(t, func() bool { return e.dots() == 1 }, "thư cảnh báo đang gửi dở")
	e.server.Change(func(c *smtptest.Config) { c.Hang = "" })
	e.advance(6 * time.Minute) // Qua cửa sổ gom: mục đã đóng từ đây là mục được bỏ lúc giành.
	e.deliver(t, &integrationv1.DeliverEmailMatchesRequest{
		Rules: []*integrationv1.EmailRuleSnapshot{rule},
		Updates: []*integrationv1.EmailMatchUpdate{
			{RuleId: rule.GetRuleId(), AlertId: match.GetAlertId(), Closed: true, SeverityId: 5},
		},
		Notices: []*integrationv1.EmailRuleNotice{{NoticeId: "0b8a1c2d-3e4f-5a6b-8c7d-9e0f1a2b3c4d", RuleId: rule.GetRuleId(), GroupName: "Kế toán"}},
	})
	require.Contains(t, e.waitMails(t, 1)[0].Subject, "nhóm không còn")
	// Thư tới máy chủ trước khi kết quả được ghi; thư cảnh báo còn treo nên không chờ được bằng quiet.
	eventually(t, func() bool { return e.count(t, "SELECT count(*) FROM email_item WHERE state = 'sent'") == 1 }, "thư báo đã ghi là gửi")
	require.Equal(t, map[string]int{"pending": 1, "sent": 1}, e.items(t))
}
