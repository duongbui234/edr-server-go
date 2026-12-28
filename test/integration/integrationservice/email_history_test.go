package integrationservice_test

// Lịch sử gửi, tình trạng gửi theo quy tắc và việc dọn 30 ngày qua gRPC (06.22 mục 22.5 và 25),
// trên PostgreSQL thật, máy chủ SMTP do test điều khiển và luồng gửi thật.

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/email/smtptest"
)

// history gọi SearchEmailHistory bằng Administrator toàn bộ nhóm và đòi thành công. edit sửa
// lời hỏi; nil là trang đầu, không lọc.
func (e *emailLab) history(t *testing.T, edit func(*integrationv1.SearchEmailHistoryRequest)) *integrationv1.SearchEmailHistoryResponse {
	t.Helper()
	req := &integrationv1.SearchEmailHistoryRequest{Actor: actor(auth.RoleAdministrator), RequestId: uuid.NewString()}
	if edit != nil {
		edit(req)
	}
	out, err := e.email.SearchEmailHistory(t.Context(), req)
	require.NoError(t, err)
	return out
}

// historyItem gọi GetEmailHistoryItem cho một dòng và đòi thành công.
func (e *emailLab) historyItem(t *testing.T, entryID int64, pageToken string) *integrationv1.GetEmailHistoryItemResponse {
	t.Helper()
	out, err := e.email.GetEmailHistoryItem(t.Context(), &integrationv1.GetEmailHistoryItemRequest{
		Actor: actor(auth.RoleAdministrator), EntryId: entryID, PageToken: pageToken,
	})
	require.NoError(t, err)
	return out
}

// health gọi GetEmailRuleHealth và trả tình trạng theo ID quy tắc.
func (e *emailLab) health(t *testing.T) map[string]*integrationv1.EmailRuleHealth {
	t.Helper()
	out, err := e.email.GetEmailRuleHealth(t.Context(), &integrationv1.GetEmailRuleHealthRequest{Actor: actor(auth.RoleAdministrator)})
	require.NoError(t, err)
	byRule := map[string]*integrationv1.EmailRuleHealth{}
	for _, rule := range out.GetRules() {
		byRule[rule.GetRuleId()] = rule
	}
	return byRule
}

// mailLine tóm một dòng lịch sử thành chuỗi để so cả trang một lượt:
// "người nhận quy-tắc kết-quả số-cảnh-báo mức lý-do".
func mailLine(entry *integrationv1.EmailHistoryEntry) string {
	return strings.TrimSpace(fmt.Sprintf("%s %s %s %d %d %s", entry.GetRecipient(), entry.GetRuleName(),
		strings.TrimPrefix(entry.GetResult().String(), "EMAIL_RESULT_"), entry.GetAlertCount(), entry.GetTopSeverity(), entry.GetErrorCode()))
}

// mailLines là mailLine của mọi dòng, giữ thứ tự.
func mailLines(entries []*integrationv1.EmailHistoryEntry) []string {
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		out = append(out, mailLine(entry))
	}
	return out
}

// Một dòng là một thư tới một người, và mỗi kết quả của Đ27 đọc được: đã gửi, không gửi được
// kèm lý do, có thể trùng, bỏ vì quá cũ, bỏ vì cảnh báo đã đóng, đã gỡ người nhận. Lọc được
// theo người nhận, quy tắc và kết quả.
func TestEmailHistoryShowsEveryResultAndFilters(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.server.Change(func(c *smtptest.Config) {
		c.Recipient = func(address string) string {
			switch address {
			case "sai@example.test":
				return "550 5.1.1 no such user"
			case "cu@example.test":
				return "450 4.2.0 try later"
			}
			return ""
		}
	})
	rule := testRule("Kho", "ok@example.test", "sai@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	e.waitMails(t, 1)
	eventually(t, func() bool { return e.pending(t) == 0 && e.inFlight(t) == 0 }, "lượt đầu xong")

	stale := e.testMatch(rule, 5, "quá cũ")
	stale.TooOld = true
	e.send(t, rule, stale)
	expired := e.testMatch(rule, 5, "chờ quá lâu")
	expired.Age = durationpb.New(25 * time.Hour)
	e.send(t, rule, expired)
	again := e.testMatch(rule, 5, "giao lại")
	again.Redelivery = true
	e.send(t, rule, again)
	e.waitMails(t, 2)
	eventually(t, func() bool { return e.pending(t) == 0 && e.inFlight(t) == 0 }, "bản giao lại đã gửi")

	closing := testRule("Đóng", "dong@example.test")
	closed := e.testMatch(closing, 4, "đã đóng")
	e.send(t, closing, closed)
	e.deliver(t, &integrationv1.DeliverEmailMatchesRequest{Updates: []*integrationv1.EmailMatchUpdate{
		{RuleId: closing.GetRuleId(), AlertId: closed.GetAlertId(), Closed: true, SeverityId: 4},
	}})
	e.advance(5*time.Minute + time.Second)
	eventually(t, func() bool { return e.pending(t) == 0 && e.inFlight(t) == 0 }, "mục đã đóng được bỏ")

	removing := testRule("Gỡ", "cu@example.test")
	e.send(t, removing, e.testMatch(removing, 5, "gỡ người"))
	eventually(t, func() bool { return e.pairAttempts(t, "cu@example.test") == 1 }, "lượt đầu hỏng")
	removing.Recipients = []string{"moi@example.test"}
	e.deliver(t, &integrationv1.DeliverEmailMatchesRequest{Rules: []*integrationv1.EmailRuleSnapshot{removing}})
	e.waitMails(t, 3)
	e.advance(time.Minute)
	eventually(t, func() bool { return e.pending(t) == 0 && e.inFlight(t) == 0 }, "mục của người bị gỡ được đóng")

	all := e.history(t, nil)
	require.ElementsMatch(t, []string{
		"ok@example.test Kho SENT 1 5",
		"sai@example.test Kho FAILED 1 5 RECIPIENT_REJECTED",
		"ok@example.test Kho TOO_OLD 1 5",
		"sai@example.test Kho TOO_OLD 1 5",
		"ok@example.test Kho FAILED 1 5 EXPIRED",
		"sai@example.test Kho FAILED 1 5 EXPIRED",
		"ok@example.test Kho POSSIBLY_DUPLICATE 1 5",
		"sai@example.test Kho FAILED 1 5 RECIPIENT_REJECTED",
		"dong@example.test Đóng CLOSED 1 4 ALERT_CLOSED",
		"cu@example.test Gỡ REMOVED 1 5 RECIPIENT_REMOVED",
		"moi@example.test Gỡ SENT 1 5",
	}, mailLines(all.GetEntries()))
	require.Empty(t, all.GetNextPageToken())
	require.False(t, all.GetWaitingTruncated())
	seen := map[int64]bool{}
	for i, entry := range all.GetEntries() {
		require.False(t, seen[entry.GetEntryId()], "mã dòng phải khác nhau")
		seen[entry.GetEntryId()] = true
		require.NotNil(t, entry.GetFinishedAt())
		require.NotNil(t, entry.GetCreatedAt())
		require.NotEmpty(t, entry.GetRuleId())
		if i > 0 { // Mới trước.
			require.False(t, entry.GetFinishedAt().AsTime().After(all.GetEntries()[i-1].GetFinishedAt().AsTime()))
		}
	}

	byResult := func(result integrationv1.EmailResult) []string {
		return mailLines(e.history(t, func(r *integrationv1.SearchEmailHistoryRequest) { r.Result = result }).GetEntries())
	}
	require.ElementsMatch(t, []string{"ok@example.test Kho SENT 1 5", "moi@example.test Gỡ SENT 1 5"},
		byResult(integrationv1.EmailResult_EMAIL_RESULT_SENT))
	require.Equal(t, []string{"ok@example.test Kho POSSIBLY_DUPLICATE 1 5"},
		byResult(integrationv1.EmailResult_EMAIL_RESULT_POSSIBLY_DUPLICATE))
	require.Len(t, byResult(integrationv1.EmailResult_EMAIL_RESULT_FAILED), 4)
	require.Len(t, byResult(integrationv1.EmailResult_EMAIL_RESULT_TOO_OLD), 2)
	require.Equal(t, []string{"dong@example.test Đóng CLOSED 1 4 ALERT_CLOSED"}, byResult(integrationv1.EmailResult_EMAIL_RESULT_CLOSED))
	require.Equal(t, []string{"cu@example.test Gỡ REMOVED 1 5 RECIPIENT_REMOVED"}, byResult(integrationv1.EmailResult_EMAIL_RESULT_REMOVED))
	require.Empty(t, byResult(integrationv1.EmailResult_EMAIL_RESULT_WAITING))

	// Địa chỉ gõ chữ hoa vẫn tìm ra: kho chỉ giữ chữ thường.
	rejected := e.history(t, func(r *integrationv1.SearchEmailHistoryRequest) { r.Recipient = "SAI@Example.test" }).GetEntries()
	require.Len(t, rejected, 4)
	for _, entry := range rejected {
		require.Equal(t, "sai@example.test", entry.GetRecipient())
	}
	require.Empty(t, e.history(t, func(r *integrationv1.SearchEmailHistoryRequest) { r.Recipient = "khac@example.test" }).GetEntries())
	require.ElementsMatch(t, []string{"cu@example.test Gỡ REMOVED 1 5 RECIPIENT_REMOVED", "moi@example.test Gỡ SENT 1 5"},
		mailLines(e.history(t, func(r *integrationv1.SearchEmailHistoryRequest) { r.RuleId = removing.GetRuleId() }).GetEntries()))
	// Ba bộ lọc cùng lúc.
	require.ElementsMatch(t, []string{
		"sai@example.test Kho FAILED 1 5 RECIPIENT_REJECTED",
		"sai@example.test Kho FAILED 1 5 RECIPIENT_REJECTED",
		"sai@example.test Kho FAILED 1 5 EXPIRED",
	}, mailLines(e.history(t, func(r *integrationv1.SearchEmailHistoryRequest) {
		r.RuleId, r.Recipient, r.Result = rule.GetRuleId(), "sai@example.test", integrationv1.EmailResult_EMAIL_RESULT_FAILED
	}).GetEntries()))

	// Mở một dòng không gửi được: lý do và mã của máy chủ.
	var recipientRejected *integrationv1.EmailHistoryEntry
	for _, entry := range rejected {
		if entry.GetErrorCode() == "RECIPIENT_REJECTED" {
			recipientRejected = entry
		}
	}
	item := e.historyItem(t, recipientRejected.GetEntryId(), "")
	require.Equal(t, mailLine(recipientRejected), mailLine(item.GetEntry()))
	require.Equal(t, uint32(550), item.GetSmtpCode())
	require.Len(t, item.GetAlerts(), 1)
	require.Equal(t, "RECIPIENT_REJECTED", item.GetAlerts()[0].GetErrorCode())
}

// Dòng đang chờ nằm đầu trang đầu, mang lỗi và số lượt của cặp; thư báo nhóm bị xoá cũng là
// một dòng; dòng đã gửi đi trong lúc người xem còn giữ mã của nó vẫn mở được.
func TestEmailHistoryWaitingAndNoticeLines(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.server.Change(func(c *smtptest.Config) { c.Replies = map[smtptest.Step]string{smtptest.Rcpt: "450 4.2.0 later"} })
	rule := testRule("Kho", "truc@example.test")
	e.deliver(t, &integrationv1.DeliverEmailMatchesRequest{
		Rules:   []*integrationv1.EmailRuleSnapshot{rule},
		Notices: []*integrationv1.EmailRuleNotice{{NoticeId: uuid.NewString(), RuleId: rule.GetRuleId(), GroupName: "Kế toán"}},
	})
	eventually(t, func() bool { return e.rcpts() == 1 && e.inFlight(t) == 0 }, "thư báo hỏng một lượt")
	first, second := e.testMatch(rule, 4, "đăng nhập lạ"), e.testMatch(rule, 5, "gấp")
	e.send(t, rule, first, second)
	eventually(t, func() bool { return e.rcpts() == 2 && e.inFlight(t) == 0 }, "thư cảnh báo hỏng một lượt")

	page := e.history(t, nil)
	require.ElementsMatch(t, []string{
		"truc@example.test Kho WAITING 2 5 SMTP_TEMPORARY",
		"truc@example.test Kho WAITING 0 0 SMTP_TEMPORARY",
	}, mailLines(page.GetEntries()))
	var waiting, notice *integrationv1.EmailHistoryEntry
	for _, entry := range page.GetEntries() {
		require.Nil(t, entry.GetFinishedAt())
		if entry.GetNotice() {
			notice = entry
		} else {
			waiting = entry
		}
	}
	require.NotNil(t, waiting)
	require.NotNil(t, notice)
	item := e.historyItem(t, waiting.GetEntryId(), "")
	require.Equal(t, uint32(1), item.GetAttempts())
	require.Len(t, item.GetAlerts(), 2)
	require.Equal(t, second.GetAlertId(), item.GetAlerts()[1].GetAlertId(), "xếp theo thứ tự tạo mục")
	require.Equal(t, "đăng nhập lạ", item.GetAlerts()[0].GetDetectionName())
	require.Equal(t, []string{"KT-05", "KT-11"}, item.GetAlerts()[0].GetHostnames())
	noticeItem := e.historyItem(t, notice.GetEntryId(), "")
	require.Len(t, noticeItem.GetAlerts(), 1)
	require.Empty(t, noticeItem.GetAlerts()[0].GetAlertId())
	require.Equal(t, "Kế toán", noticeItem.GetAlerts()[0].GetNoticeGroup())

	// Chỉ hỏi dòng đang chờ, hay chỉ dòng đã kết thúc.
	require.Len(t, e.history(t, func(r *integrationv1.SearchEmailHistoryRequest) {
		r.Result = integrationv1.EmailResult_EMAIL_RESULT_WAITING
	}).GetEntries(), 2)
	require.Empty(t, e.history(t, func(r *integrationv1.SearchEmailHistoryRequest) {
		r.Result = integrationv1.EmailResult_EMAIL_RESULT_SENT
	}).GetEntries())

	e.server.Change(func(c *smtptest.Config) { c.Replies = nil })
	e.advance(time.Minute)
	e.waitMails(t, 2)
	eventually(t, func() bool { return e.pending(t) == 0 && e.inFlight(t) == 0 }, "hai thư đã đi")
	sent := e.historyItem(t, waiting.GetEntryId(), "")
	require.Equal(t, "truc@example.test Kho SENT 2 5", mailLine(sent.GetEntry()))
	require.Len(t, sent.GetAlerts(), 2)
}

// Một đợt quét hạn đóng cả thư báo lẫn cảnh báo của một người bằng cùng một lượt, mà lịch sử
// vẫn là hai dòng: hai loại không bao giờ chung thư.
func TestEmailHistoryKeepsNoticeAndAlertsOfOneSweepApart(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{disabled: true}) // Tắt gửi: cả hai chờ tới khi quá hạn.
	rule := testRule("Kho", "truc@example.test")
	e.deliver(t, &integrationv1.DeliverEmailMatchesRequest{
		Rules:   []*integrationv1.EmailRuleSnapshot{rule},
		Matches: []*integrationv1.EmailMatch{e.testMatch(rule, 5, "gấp")},
		Notices: []*integrationv1.EmailRuleNotice{{NoticeId: uuid.NewString(), RuleId: rule.GetRuleId(), GroupName: "Kế toán"}},
	})
	e.advance(25 * time.Hour)
	eventually(t, func() bool { return e.pending(t) == 0 }, "cả hai quá hạn")
	require.Equal(t, 1, e.count(t, "SELECT count(DISTINCT send_id) FROM email_item"), "bài cần một đợt quét đóng cả hai")

	entries := e.history(t, nil).GetEntries()
	require.ElementsMatch(t, []string{
		"truc@example.test Kho FAILED 1 5 EXPIRED",
		"truc@example.test Kho FAILED 0 0 EXPIRED",
	}, mailLines(entries))
	for _, entry := range entries {
		item := e.historyItem(t, entry.GetEntryId(), "")
		require.Len(t, item.GetAlerts(), 1)
		require.Equal(t, entry.GetNotice(), item.GetAlerts()[0].GetNoticeGroup() != "")
	}
	require.Equal(t, uint32(2), e.health(t)[rule.GetRuleId()].GetFailed_24H())
	require.EqualValues(t, 2, e.smtpStatus().GetFailed_24H(), "thẻ Email đếm thư như lịch sử")

	// Trang một dòng: dòng kia vẫn tới ở trang sau dù cùng giờ, cùng lượt, cùng người.
	first := e.history(t, func(r *integrationv1.SearchEmailHistoryRequest) { r.PageSize = 1 })
	second := e.history(t, func(r *integrationv1.SearchEmailHistoryRequest) {
		r.PageSize, r.PageToken = 1, first.GetNextPageToken()
	})
	require.NotEqual(t, first.GetEntries()[0].GetEntryId(), second.GetEntries()[0].GetEntryId())
	require.Empty(t, second.GetNextPageToken())
}

// Thư gom nhiều cảnh báo: một dòng, mở ra thấy đủ, 100 một trang.
func TestEmailHistoryItemPagesItsAlerts(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	rule := testRule("Kho", "truc@example.test")
	sent := map[string]bool{}
	var matches []*integrationv1.EmailMatch
	for i := range 150 {
		match := e.testMatch(rule, 5, fmt.Sprintf("luật %d", i))
		sent[string(match.GetAlertId())] = true
		matches = append(matches, match)
	}
	e.send(t, rule, matches...)
	e.waitMails(t, 1)
	eventually(t, func() bool { return e.pending(t) == 0 && e.inFlight(t) == 0 }, "thư đã đi")

	entries := e.history(t, nil).GetEntries()
	require.Equal(t, []string{"truc@example.test Kho SENT 150 5"}, mailLines(entries))
	first := e.historyItem(t, entries[0].GetEntryId(), "")
	require.Len(t, first.GetAlerts(), 100)
	require.NotEmpty(t, first.GetNextPageToken())
	second := e.historyItem(t, entries[0].GetEntryId(), first.GetNextPageToken())
	require.Len(t, second.GetAlerts(), 50)
	require.Empty(t, second.GetNextPageToken())
	for _, alert := range append(first.GetAlerts(), second.GetAlerts()...) {
		require.True(t, sent[string(alert.GetAlertId())], "mỗi cảnh báo một lần")
		delete(sent, string(alert.GetAlertId()))
		require.NotNil(t, alert.GetMatchedAt())
		require.Equal(t, uint32(5), alert.GetSeverityId())
	}
	require.Empty(t, sent)

	_, err := e.email.GetEmailHistoryItem(t.Context(), &integrationv1.GetEmailHistoryItemRequest{
		Actor: actor(auth.RoleAdministrator), EntryId: entries[0].GetEntryId() + 10_000,
	})
	require.Equal(t, codes.NotFound, status.Code(err), "%v", err)
}

// Thư mới tới giữa hai lần "Tải thêm" không làm trang sau lặp hay sót dòng cũ, kể cả khi
// nhiều dòng cùng một giờ kết thúc.
func TestEmailHistoryPagingStaysStableWhileNewMailArrives(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	rule := testRule("Kho", "a@example.test", "b@example.test", "c@example.test", "d@example.test", "e@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	e.waitMails(t, 5)
	eventually(t, func() bool { return e.pending(t) == 0 && e.inFlight(t) == 0 }, "năm thư đã đi")
	// Ép cả năm dòng về cùng một giờ kết thúc: khoá trang phải phân xử được khi giờ bằng nhau.
	e.seed(t, "UPDATE email_item SET finished_at = (SELECT min(finished_at) FROM email_item)")

	pageOf := func(token string) *integrationv1.SearchEmailHistoryResponse {
		return e.history(t, func(r *integrationv1.SearchEmailHistoryRequest) { r.PageSize, r.PageToken = 2, token })
	}
	first := pageOf("")
	require.Len(t, first.GetEntries(), 2)
	require.NotEmpty(t, first.GetNextPageToken())

	e.advance(time.Second)
	e.send(t, rule, e.testMatch(rule, 5, "mới tới"))
	e.waitMails(t, 10)
	eventually(t, func() bool { return e.pending(t) == 0 && e.inFlight(t) == 0 }, "năm thư mới đã đi")

	seen := map[int64]string{}
	for page := first; ; page = pageOf(page.GetNextPageToken()) {
		for _, entry := range page.GetEntries() {
			require.NotContains(t, seen, entry.GetEntryId(), "lặp dòng")
			seen[entry.GetEntryId()] = entry.GetRecipient()
		}
		if page.GetNextPageToken() == "" {
			break
		}
	}
	require.Len(t, seen, 5, "đủ năm dòng cũ, không lẫn dòng mới")
	recipients := []string{}
	for _, recipient := range seen {
		recipients = append(recipients, recipient)
	}
	require.ElementsMatch(t, []string{"a@example.test", "b@example.test", "c@example.test", "d@example.test", "e@example.test"}, recipients)
}

// Đổi tên quy tắc thì dòng cũ giữ tên cũ; xoá quy tắc ở Alert Management không đụng gì tới
// kho này, nên đổi tên là thay đổi duy nhất có thể lan sang lịch sử.
func TestEmailHistoryKeepsTheRuleNameOfItsTime(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	rule := testRule("Tên cũ", "truc@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "trước"))
	e.waitMails(t, 1)
	eventually(t, func() bool { return e.pending(t) == 0 && e.inFlight(t) == 0 }, "thư đầu đã đi")
	rule.Name = "Tên mới"
	e.advance(time.Second)
	e.send(t, rule, e.testMatch(rule, 5, "sau"))
	e.waitMails(t, 2)
	eventually(t, func() bool { return e.pending(t) == 0 && e.inFlight(t) == 0 }, "thư sau đã đi")
	require.Equal(t, []string{"truc@example.test Tên mới SENT 1 5", "truc@example.test Tên cũ SENT 1 5"},
		mailLines(e.history(t, nil).GetEntries()))
}

// Trang đầu trả tối đa 500 dòng đang chờ và nói còn nữa.
func TestEmailHistoryCapsTheWaitingLines(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{stopped: true})
	rule := uuid.NewString()
	e.seed(t, `INSERT INTO email_rule (rule_id, name, recipients, digest_minutes) VALUES ($1, 'Kho', '{a@example.test}', 5)`, rule)
	e.seed(t, `INSERT INTO email_pair (rule_id, address, notice)
		SELECT $1, 'n' || g || '@example.test', false FROM generate_series(1, 501) g`, rule)
	e.seed(t, `INSERT INTO email_item (rule_id, rule_name, subject_id, address, severity_id, state, created_at, due_at, expires_at)
		SELECT $1, 'Kho', decode(repeat('ab', 32), 'hex'), 'n' || g || '@example.test', 4, 'pending',
			$2::timestamptz + make_interval(secs => g), $2::timestamptz, $2::timestamptz + interval '1 day'
		FROM generate_series(1, 501) g`, rule, e.clock.now())
	page := e.history(t, nil)
	require.Len(t, page.GetEntries(), 500)
	require.True(t, page.GetWaitingTruncated())
	require.Equal(t, "n501@example.test", page.GetEntries()[0].GetRecipient(), "mới trước")
}

// Tình trạng gửi 24 giờ qua của từng quy tắc: số thư đang chờ, số thư không gửi được, số địa
// chỉ bị từ chối và lần gửi được gần nhất. Quy tắc chưa có thư nào thì không có trong kết quả.
func TestEmailRuleHealth(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.server.Change(func(c *smtptest.Config) {
		c.Recipient = func(address string) string {
			if address == "sai@example.test" {
				return "550 5.1.1 no such user"
			}
			return ""
		}
	})
	require.Empty(t, e.health(t))
	rule, quiet := testRule("Kho", "ok@example.test", "sai@example.test"), testRule("Chờ", "cho@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"), e.testMatch(rule, 5, "gấp nữa"))
	e.waitMails(t, 1)
	eventually(t, func() bool { return e.pending(t) == 0 && e.inFlight(t) == 0 }, "lượt đầu xong")
	sentAt := e.clock.now()
	e.send(t, quiet, e.testMatch(quiet, 4, "chờ gom"), e.testMatch(quiet, 4, "chờ gom nữa"))

	health := e.health(t)
	require.Len(t, health, 2)
	first := health[rule.GetRuleId()]
	require.Zero(t, first.GetWaiting())
	require.Equal(t, uint32(1), first.GetFailed_24H(), "đếm thư, không đếm cảnh báo")
	require.Equal(t, uint32(1), first.GetRejectedRecipients_24H())
	require.WithinDuration(t, sentAt, first.GetLastSentAt().AsTime(), 10*time.Second)
	second := health[quiet.GetRuleId()]
	require.Equal(t, uint32(1), second.GetWaiting(), "một thư cho hai cảnh báo")
	require.Zero(t, second.GetFailed_24H())
	require.Nil(t, second.LastSentAt)

	e.stop() // Không để đồng hồ đẩy xa làm mục chờ hết hạn thêm một dòng hỏng.
	e.advance(25 * time.Hour)
	first = e.health(t)[rule.GetRuleId()]
	require.Zero(t, first.GetFailed_24H(), "quá 24 giờ")
	require.Zero(t, first.GetRejectedRecipients_24H())
	require.WithinDuration(t, sentAt, first.GetLastSentAt().AsTime(), 10*time.Second, "lần gửi được gần nhất vẫn còn")
}

// Lịch sử và tình trạng theo quy tắc chứa địa chỉ người nhận của mọi nhóm: chỉ Administrator
// toàn bộ nhóm (Đ30). Lời bị từ chối ghi kiểm toán failure; đọc thành công không ghi.
func TestEmailHistoryIsForAdministratorsOfAllGroups(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{stopped: true})
	calls := map[string]func(*am.AdminActor) error{
		"integration.email_history.search": func(who *am.AdminActor) error {
			_, err := e.email.SearchEmailHistory(t.Context(), &integrationv1.SearchEmailHistoryRequest{Actor: who})
			return err
		},
		"integration.email_history.get": func(who *am.AdminActor) error {
			_, err := e.email.GetEmailHistoryItem(t.Context(), &integrationv1.GetEmailHistoryItemRequest{Actor: who, EntryId: 1})
			return err
		},
		"integration.email_history.rule_health": func(who *am.AdminActor) error {
			_, err := e.email.GetEmailRuleHealth(t.Context(), &integrationv1.GetEmailRuleHealthRequest{Actor: who})
			return err
		},
	}
	limited := actor(auth.RoleAdministrator)
	limited.AllGroups, limited.GroupIds = false, []string{uuid.NewString()}
	before := len(e.audits(t)) // Lưu và bật cấu hình lúc dựng đã ghi.
	for name, who := range map[string]*am.AdminActor{
		"SOC Analyst": actor(auth.RoleSOCAnalyst), "Read-only": actor(auth.RoleReadOnly), "giới hạn nhóm": limited,
	} {
		for action, call := range calls {
			err := call(who)
			require.Equal(t, codes.PermissionDenied, status.Code(err), "%s %s: %v", name, action, err)
		}
	}
	written := e.audits(t)[before:]
	require.Len(t, written, 9)
	byAction := map[string]int{}
	for _, row := range written {
		require.Equal(t, "failure", row.Outcome)
		require.Equal(t, "forbidden", row.Reason)
		byAction[row.Action]++
	}
	for action := range calls {
		require.Equal(t, 3, byAction[action], action)
	}

	// Người gọi không có danh tính hợp lệ: từ chối, không có ai để ghi.
	for _, call := range calls {
		require.Equal(t, codes.PermissionDenied, status.Code(call(nil)))
	}
	// Đọc thành công không ghi gì (06.22 mục 26).
	admin := actor(auth.RoleAdministrator)
	require.NoError(t, calls["integration.email_history.search"](admin))
	require.NoError(t, calls["integration.email_history.rule_health"](admin))
	require.Equal(t, codes.NotFound, status.Code(calls["integration.email_history.get"](admin)))
	require.Len(t, e.audits(t), before+9)
}

// Lời hỏi sai khuôn là INVALID_ARGUMENT, không phải trang rỗng.
func TestEmailHistoryRejectsBadInput(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{stopped: true})
	for name, edit := range map[string]func(*integrationv1.SearchEmailHistoryRequest){
		"mã trang rác":          func(r *integrationv1.SearchEmailHistoryRequest) { r.PageToken = "rác" },
		"mã trang đúng base64":  func(r *integrationv1.SearchEmailHistoryRequest) { r.PageToken = "e30" },
		"cỡ trang quá lớn":      func(r *integrationv1.SearchEmailHistoryRequest) { r.PageSize = 101 },
		"quy tắc không phải ID": func(r *integrationv1.SearchEmailHistoryRequest) { r.RuleId = "kho" },
		"địa chỉ thiếu @":       func(r *integrationv1.SearchEmailHistoryRequest) { r.Recipient = "truc" },
		"kết quả ngoài enum":    func(r *integrationv1.SearchEmailHistoryRequest) { r.Result = 99 },
	} {
		t.Run(name, func(t *testing.T) {
			req := &integrationv1.SearchEmailHistoryRequest{Actor: actor(auth.RoleAdministrator)}
			edit(req)
			_, err := e.email.SearchEmailHistory(t.Context(), req)
			require.Equal(t, codes.InvalidArgument, status.Code(err), "%v", err)
		})
	}
	_, err := e.email.GetEmailHistoryItem(t.Context(), &integrationv1.GetEmailHistoryItemRequest{
		Actor: actor(auth.RoleAdministrator), EntryId: 1, PageToken: "rác",
	})
	require.Equal(t, codes.InvalidArgument, status.Code(err), "%v", err)
}

// purgeEvery đặt nhịp dọn lịch sử của luồng gửi; chạy thật là một giờ.
func purgeEvery(d time.Duration) func(*integrationservice.EmailSenderOptions) {
	return func(o *integrationservice.EmailSenderOptions) { o.Purge = d }
}

// seed chạy một câu ghi bằng superuser.
func (e *emailLab) seed(t *testing.T, statement string, args ...any) {
	t.Helper()
	_, err := e.admin.ExecContext(t.Context(), statement, args...)
	require.NoError(t, err)
}

// oldRule tạo một quy tắc để chèn thẳng dòng lịch sử của các bài dọn, trả ID.
func (e *emailLab) oldRule(t *testing.T) string {
	t.Helper()
	rule := uuid.NewString()
	e.seed(t, `INSERT INTO email_rule (rule_id, name, recipients, digest_minutes) VALUES ($1, 'Cũ', '{cu@example.test}', 5)`, rule)
	return rule
}

// finished chèn n dòng đã gửi kết thúc ở lúc at cho rule.
func (e *emailLab) finished(t *testing.T, rule string, n int, at time.Time) {
	t.Helper()
	e.seed(t, `INSERT INTO email_item (rule_id, rule_name, subject_id, address, severity_id, state, created_at, due_at, expires_at,
			send_id, finished_at)
		SELECT $1, 'Cũ', decode(md5(gen_random_uuid()::text), 'hex'), 'cu@example.test', 4, 'sent', $3, $3, $3, gen_random_uuid(), $3
		FROM generate_series(1, $2::int)`, rule, n, at)
}

// Dòng kết thúc quá 30 ngày bị dọn, dòng 29 ngày ở lại, mục đang chờ không bao giờ bị dọn.
// Việc dọn chạy cả khi gửi email đang tắt.
func TestEmailHistoryPurgeKeepsThirtyDays(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{disabled: true, options: purgeEvery(100 * time.Millisecond)})
	rule := e.oldRule(t)
	now := e.clock.now()
	e.finished(t, rule, 1, now.Add(-30*24*time.Hour-time.Minute))
	e.finished(t, rule, 1, now.Add(-30*24*time.Hour+time.Minute))
	eventually(t, func() bool { return e.count(t, "SELECT count(*) FROM email_item") == 1 }, "dòng quá 30 ngày đã dọn")
	entries := e.history(t, nil).GetEntries()
	require.Len(t, entries, 1)
	require.WithinDuration(t, now.Add(-30*24*time.Hour+time.Minute), entries[0].GetFinishedAt().AsTime(), time.Millisecond)

	// Mục chờ, dù tạo từ lâu, là việc còn nợ chứ không phải lịch sử.
	e.seed(t, `INSERT INTO email_pair (rule_id, address, notice) VALUES ($1, 'cu@example.test', false)`, rule)
	e.seed(t, `INSERT INTO email_item (rule_id, rule_name, subject_id, address, severity_id, state, created_at, due_at, expires_at)
		VALUES ($1, 'Cũ', decode(repeat('cd', 32), 'hex'), 'cu@example.test', 4, 'pending', $2, $2, $3)`,
		rule, now.Add(-90*24*time.Hour), now.Add(90*24*time.Hour))
	e.advance(2 * time.Minute) // Dòng còn lại cũng qua mốc 30 ngày.
	eventually(t, func() bool { return e.count(t, "SELECT count(*) FROM email_item WHERE state = 'sent'") == 0 }, "dòng kia cũng đã dọn")
	require.Equal(t, 1, e.pending(t))
}

// Một đống lịch sử tồn (sau khi dịch vụ ngừng lâu) được dọn hết trong một lượt, theo từng lô.
func TestEmailHistoryPurgeClearsABacklog(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{stopped: true})
	rule := e.oldRule(t)
	e.finished(t, rule, 2500, e.clock.now().Add(-31*24*time.Hour))
	e.start(t, purgeEvery(time.Hour)) // Chỉ lượt lúc khởi động chạy trong thời gian bài.
	eventually(t, func() bool { return e.count(t, "SELECT count(*) FROM email_item") == 0 }, "đã dọn hết")
}

// Việc dọn đang kẹt ở một dòng bị khoá không giữ việc gửi lại.
func TestEmailHistoryPurgeDoesNotHoldUpSending(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{stopped: true})
	old := e.oldRule(t)
	e.finished(t, old, 1, e.clock.now().Add(-31*24*time.Hour))
	tx, err := e.admin.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback() })
	_, err = tx.ExecContext(t.Context(), "SELECT 1 FROM email_item FOR UPDATE")
	require.NoError(t, err)

	e.start(t, purgeEvery(100*time.Millisecond))
	eventually(t, func() bool {
		return e.count(t, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%purge_history%'`) == 1
	}, "việc dọn đang chờ khoá")
	rule := testRule("Kho", "truc@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	require.Len(t, e.waitMails(t, 1), 1)

	require.NoError(t, tx.Commit())
	eventually(t, func() bool { return e.count(t, "SELECT count(*) FROM email_item WHERE rule_id = $1", old) == 0 }, "nhả khoá thì dọn được")
}
