package integrationservice_test

// Kho lỗi giữa lúc gửi email (06.22 mục 22.3, Đ36): lỗi vĩnh viễn chỉ giữ chân đúng cặp đó,
// lỗi tạm không sinh bản trùng hay cặp kẹt. Cũng kiểm đồng hồ bị lùi (mục 27).

import (
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/email/smtptest"
)

// failItemWrites cài trigger trên email_item: khi condition đúng thì câu ghi lỗi với SQLSTATE
// code; times khác 0 thì chỉ times lần đầu lỗi. Số thứ tự không lùi theo rollback nên đếm
// được cả lần đã huỷ.
func (e *emailLab) failItemWrites(t *testing.T, condition, code string, times int) {
	t.Helper()
	guard := "true"
	if times > 0 {
		guard = "nextval('email_test_failures') <= " + strconv.Itoa(times)
	}
	for _, statement := range []string{
		"CREATE SEQUENCE email_test_failures",
		"GRANT USAGE ON SEQUENCE email_test_failures TO integration_service_runtime",
		`CREATE FUNCTION email_test_fail() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF ` + guard + ` THEN RAISE EXCEPTION 'lỗi do bài test' USING ERRCODE = '` + code + `'; END IF;
			RETURN NEW;
		END $$`,
		"CREATE TRIGGER email_test_fail BEFORE UPDATE ON email_item FOR EACH ROW WHEN (" + condition +
			") EXECUTE FUNCTION email_test_fail()",
	} {
		_, err := e.admin.ExecContext(t.Context(), statement)
		require.NoError(t, err)
	}
}

// Kho từ chối việc đếm lượt trước dấu chấm: không thư nào của cặp đó đi, cặp nghỉ 5 phút,
// cặp khác vẫn gửi.
func TestStoreRejectionBeforeTheFinalDotSendsNothing(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.failItemWrites(t, "NEW.address = 'hong@example.test' AND NEW.unknown_count > OLD.unknown_count", "23514", 0)
	rule := testRule("Kho", "hong@example.test", "tot@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	mails := e.waitMails(t, 1)
	require.Equal(t, "tot@example.test", mails[0].To)
	eventually(t, func() bool { return e.pairError(t, "hong@example.test") == "STORE_REJECTED" }, "cặp được cho nghỉ")
	require.Equal(t, 1, e.pairAttempts(t, "hong@example.test"))
	sessions := e.server.Sessions()
	e.advance(4 * time.Minute)
	e.still(t)
	require.Equal(t, sessions, e.server.Sessions(), "cặp đang nghỉ không được thử lại liên tục")
	require.Len(t, e.server.Messages(), 1, "máy chủ không nhận thư thiếu dấu chấm")
	require.Equal(t, float64(1), e.metric(t, "edr_integration_email_store_rejected_total"))
}

// Kho từ chối việc đóng mục: đúng ba bản rồi thôi (Đ36).
func TestStoreRejectionWhenClosingStopsAtThreeCopies(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.failItemWrites(t, "NEW.address = 'hong@example.test' AND NEW.state <> 'pending'", "23514", 0)
	rule := testRule("Kho", "hong@example.test", "tot@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	e.advanceUntil(t, 5*time.Minute+time.Second, func() bool { return len(mailsTo(e.mails(t), "hong@example.test")) == 3 },
		"ba bản")
	for range 3 {
		e.advance(6 * time.Minute)
		e.still(t)
	}
	require.Len(t, mailsTo(e.mails(t), "hong@example.test"), 3)
	require.Len(t, mailsTo(e.mails(t), "tot@example.test"), 1)
}

// Kho từ chối đóng mục quá hạn của một cặp: mục quá hạn của cặp khác vẫn được đóng (22.5).
func TestStoreRejectionDuringSweepLeavesOtherPairs(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{disabled: true})
	e.failItemWrites(t, "NEW.address = 'hong@example.test' AND NEW.state <> 'pending'", "23514", 0)
	rule := testRule("Kho", "hong@example.test", "tot@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	e.advance(25 * time.Hour)
	eventually(t, func() bool { return e.items(t)["failed/EXPIRED"] == 1 }, "cặp kia vẫn hết hạn")
	require.Equal(t, 1, e.pending(t))
	eventually(t, func() bool { return e.metric(t, "edr_integration_email_store_rejected_total") > 0 }, "đếm cặp hỏng")
}

// Kho lỗi tạm ở bước đếm trước dấu chấm: cặp được nhả sau 30 giây rồi thư đi (22.2).
func TestTransientStoreErrorBeforeTheFinalDotIsRetried(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.failItemWrites(t, "NEW.unknown_count > OLD.unknown_count", "40001", 1)
	rule := testRule("Kho", "truc@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	eventually(t, func() bool { return e.server.Sessions() == 1 }, "lượt đầu")
	require.Zero(t, e.still(t))
	require.Equal(t, 1, e.inFlight(t), "cặp còn mang lượt bỏ dở")
	e.advance(31 * time.Second)
	require.Len(t, e.waitMails(t, 1), 1)
	require.Len(t, e.quiet(t), 1)
}

// Kho lỗi tạm ngay sau khi máy chủ đã nhận: kết quả được giữ và ghi lại, không có bản thứ
// hai, không cặp nào kẹt (Đ36).
func TestTransientStoreErrorAfterAcceptanceSendsOneCopy(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.failItemWrites(t, "NEW.state = 'sent'", "40001", 2)
	rule := testRule("Kho", "truc@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	e.waitMails(t, 1)
	eventually(t, func() bool { e.advance(31 * time.Second); return e.pending(t) == 0 && e.inFlight(t) == 0 }, "ghi được kết quả")
	require.Len(t, e.quiet(t), 1)
	require.Equal(t, map[string]int{"sent": 1}, e.items(t))
}

// Kho lỗi tạm hết lượt này tới lượt khác ở việc ghi kết quả: sau 15 lần worker bỏ kết quả và để bước nhả lượt trả cặp
// về rảnh. Thư có thể trùng, cặp không kẹt, worker không quay mãi.
func TestWritingAResultGivesUpAfterFifteenTries(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{options: func(o *integrationservice.EmailSenderOptions) { o.WriteRetry = time.Millisecond }})
	e.failItemWrites(t, "NEW.state = 'sent'", "40001", 15)
	rule := testRule("Kho", "truc@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	e.waitMails(t, 1)
	eventually(t, func() bool { return e.metric(t, "edr_integration_email_unrecorded_total") == 1 }, "bỏ kết quả")
	require.Equal(t, 1, e.inFlight(t), "cặp chờ bước nhả lượt")
	e.advance(31 * time.Second)
	mails := e.waitMails(t, 2)
	require.Equal(t, mails[0].Header.Get("Message-ID"), mails[1].Header.Get("Message-ID"), "bản gửi lại mang cùng ID")
	eventually(t, func() bool { return e.pending(t) == 0 && e.inFlight(t) == 0 }, "lượt sau ghi được")
	require.Equal(t, map[string]int{"sent": 1}, e.items(t))
}

// Đồng hồ lùi 1 giờ khi đã hết trần, có mục đang chờ gom và cặp đang chờ thử lại: thư vẫn đi,
// trần không kẹt (mục 27).
func TestClockMovedBackDoesNotStallMail(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	rule := testRule("Kho", "truc@example.test")
	for i := range 10 {
		e.send(t, rule, e.testMatch(rule, 5, "gấp"))
		e.waitMails(t, i+1)
	}
	other := testRule("Kế toán", "ktv@example.test")
	e.server.Change(func(c *smtptest.Config) { c.Replies = map[smtptest.Step]string{smtptest.Rcpt: "450 4.2.0 later"} })
	e.send(t, other, e.testMatch(other, 5, "đang thử lại"))
	eventually(t, func() bool { return e.pairAttempts(t, "ktv@example.test") == 1 }, "lượt hỏng")
	e.send(t, rule, e.testMatch(rule, 4, "đang chờ gom"))
	require.Equal(t, 10, e.still(t))

	e.server.Change(func(c *smtptest.Config) { c.Replies = nil })
	e.advance(-time.Hour)
	e.waitMails(t, 12)
	e.send(t, rule, e.testMatch(rule, 5, "sau khi lùi giờ"))
	e.waitMails(t, 13)
}

// Lượt bỏ dở giành trước khi đồng hồ lùi 5 phút vẫn được nhả ngay, không chờ hết 5 phút.
func TestClockMovedBackReleasesAbandonedAttempts(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.failItemWrites(t, "NEW.unknown_count > OLD.unknown_count", "40001", 1)
	rule := testRule("Kho", "truc@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	eventually(t, func() bool { return e.server.Sessions() == 1 }, "lượt đầu")
	require.Zero(t, e.still(t))
	e.advance(-5 * time.Minute)
	require.Len(t, e.waitMails(t, 1), 1)
}
