package integrationservice_test

// Lời giao của Alert Management thành thư ở máy chủ thư (06.22 mục 22 và 23).

import (
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
)

// Một cảnh báo Nghiêm trọng đi ngay, mỗi người nhận một thư chữ thuần đủ tên luật, mức, Máy,
// nhóm, số lần, giờ và liên kết mở cảnh báo.
func TestCriticalAlertIsMailedToEveryRecipient(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	rule := testRule("Kho", "truc@example.test", "ktv@example.test")
	match := e.testMatch(rule, 5, "certutil tải tệp từ Internet")
	e.send(t, rule, match)

	mails := e.waitMails(t, 2)
	require.ElementsMatch(t, []string{"truc@example.test", "ktv@example.test"}, []string{mails[0].To, mails[1].To})
	for _, mail := range mails {
		require.Equal(t, "edr-server@corp.test", mail.From)
		require.Equal(t, "EDR Server <edr-server@corp.test>", mail.Header.Get("From"))
		require.Equal(t, mail.To, mail.Header.Get("To"))
		require.Equal(t, "auto-generated", mail.Header.Get("Auto-Submitted"))
		require.Regexp(t, `^<[0-9a-f]{32}@console\.test>$`, mail.Header.Get("Message-ID"))
		require.Equal(t, "[EDR] Nghiêm trọng: certutil tải tệp từ Internet", mail.Subject)
		for _, line := range []string{
			"Quy tắc: Kho",
			"Giờ theo múi Asia/Ho_Chi_Minh.",
			"1. [Nghiêm trọng] certutil tải tệp từ Internet",
			"Máy: KT-05, KT-11 (tổng 2 máy)",
			"Nhóm: Kho, Kế toán 2",
			"Số lần: 6",
			"Xem: " + consoleOrigin + "/alerts/" + hex.EncodeToString(match.GetAlertId()),
		} {
			require.Contains(t, mail.Body, line)
		}
	}
	require.NotEqual(t, mails[0].Header.Get("Message-ID"), mails[1].Header.Get("Message-ID"))
	require.Len(t, e.quiet(t), 2)
	require.Equal(t, map[string]int{"sent": 2}, e.items(t))
}

// still cho luồng gửi vài nhịp rồi trả số thư: dùng khi bài đòi "chưa có thư".
func (e *emailLab) still(t *testing.T) int {
	t.Helper()
	time.Sleep(500 * time.Millisecond) // Mười nhịp hỏi việc của bài.
	return len(e.server.Messages())
}

// Cảnh báo Cao chờ cửa sổ gom 5 phút rồi đi chung một thư; cửa sổ tính từ mục đầu tiên.
func TestHighAlertsWaitForTheDigestWindow(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	rule := testRule("Kho", "truc@example.test")
	e.send(t, rule, e.testMatch(rule, 4, "đăng nhập lạ"))
	e.advance(3 * time.Minute)
	e.send(t, rule, e.testMatch(rule, 4, "tác vụ định kỳ mới"))
	require.Zero(t, e.still(t), "chưa hết cửa sổ")
	e.advance(2*time.Minute + time.Second)
	mails := e.waitMails(t, 1)
	require.Equal(t, "[EDR] 2 cảnh báo, cao nhất Cao (Kho)", mails[0].Subject)
	require.Contains(t, mails[0].Body, "đăng nhập lạ")
	require.Contains(t, mails[0].Body, "tác vụ định kỳ mới")
	require.Len(t, e.quiet(t), 1)
}

// Cửa sổ gom theo cấu hình của quy tắc.
func TestDigestWindowFollowsTheRule(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	rule := testRule("Kho", "truc@example.test")
	rule.DigestMinutes = 1
	e.send(t, rule, e.testMatch(rule, 4, "một"))
	require.Zero(t, e.still(t))
	e.advance(time.Minute + time.Second)
	require.Len(t, e.waitMails(t, 1), 1)
}

// Lần khớp còn sống ít hơn cửa sổ gom (giao muộn gần 24 giờ) đi trước hạn của nó, không hết
// hạn khi chưa được thử lần nào.
func TestMatchesAboutToExpireDoNotWaitForTheWindow(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	rule := testRule("Kho", "truc@example.test")
	late := e.testMatch(rule, 4, "giao muộn")
	late.Age = durationpb.New(24*time.Hour - 3*time.Minute) // Còn 3 phút, cửa sổ 5 phút.
	e.send(t, rule, late)
	require.Zero(t, e.still(t), "còn hơn một phút trước hạn thì chưa đi")
	e.advance(2*time.Minute + time.Second)
	require.Len(t, e.waitMails(t, 1), 1)
	last := e.testMatch(rule, 4, "sát hạn")
	last.Age = durationpb.New(24*time.Hour - 20*time.Second) // Còn 20 giây: đi ngay.
	e.send(t, rule, last)
	require.Len(t, e.waitMails(t, 2), 2)
}

// Nhiều cảnh báo Nghiêm trọng tới trong cùng một lần nhận đi chung một thư và chỉ tốn một
// lượt của trần.
func TestCriticalAlertsOfOneBatchShareOneMail(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	rule := testRule("Kho", "truc@example.test")
	var matches []*integrationv1.EmailMatch
	for i := range 12 {
		matches = append(matches, e.testMatch(rule, 5, fmt.Sprintf("luật %d", i)))
	}
	e.send(t, rule, matches...)
	mails := e.waitMails(t, 1)
	require.Equal(t, "[EDR] 12 cảnh báo, cao nhất Nghiêm trọng (Kho)", mails[0].Subject)
	require.Len(t, e.quiet(t), 1)
	require.Equal(t, 1, e.count(t, "SELECT cardinality(immediate_at) FROM email_pair"))
}

// 200 cảnh báo Nghiêm trọng trong một phút, hai quy tắc: mỗi người nhận đúng 10 thư gửi ngay
// của mỗi quy tắc, rồi một thư gom đủ phần còn lại, liệt kê 100 và đếm số còn lại (Q7).
func TestTwoHundredCriticalAlertsInAMinute(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	rules := []*integrationv1.EmailRuleSnapshot{
		testRule("Kho", "truc@example.test", "ktv@example.test"),
		testRule("Kế toán", "truc@example.test", "ktv@example.test"),
	}
	// Mười đợt đầu giao từng cái, chờ thư đi: mỗi cái một lượt gửi ngay.
	for i := range 10 {
		for _, rule := range rules {
			e.send(t, rule, e.testMatch(rule, 5, fmt.Sprintf("đầu %d", i)))
		}
		e.waitMails(t, (i+1)*4)
	}
	for i := 0; i < 190; i += 10 {
		for _, rule := range rules {
			var matches []*integrationv1.EmailMatch
			for j := range 10 {
				matches = append(matches, e.testMatch(rule, 5, fmt.Sprintf("sau %d", i+j)))
			}
			e.send(t, rule, matches...)
		}
		e.advance(2 * time.Second)
	}
	require.Equal(t, 40, e.still(t), "hết trần thì chờ cửa sổ")
	e.advance(5 * time.Minute)
	mails := e.waitMails(t, 44)
	require.Len(t, e.quiet(t), 44)
	for _, address := range []string{"truc@example.test", "ktv@example.test"} {
		digests := 0
		for _, mail := range mailsTo(mails, address) {
			if strings.HasPrefix(mail.Subject, "[EDR] 190 cảnh báo, cao nhất Nghiêm trọng") {
				digests++
				require.Contains(t, mail.Body, "100. [Nghiêm trọng]")
				require.NotContains(t, mail.Body, "101. ")
				require.Contains(t, mail.Body, "Còn 90 cảnh báo không liệt kê: Nghiêm trọng 90.")
				require.Contains(t, mail.Body, "Xem tất cả: "+consoleOrigin+"/alerts\n")
			}
		}
		require.Equal(t, 2, digests, "một thư gom cho mỗi quy tắc")
		require.Len(t, mailsTo(mails, address), 22)
	}
	require.Equal(t, map[string]int{"sent": 800}, e.items(t))
}

// Hết 10 phút thì cảnh báo Nghiêm trọng lại được đi ngay.
func TestImmediateCapResetsAfterTenMinutes(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	rule := testRule("Kho", "truc@example.test")
	for i := range 10 {
		e.send(t, rule, e.testMatch(rule, 5, "gấp"))
		e.waitMails(t, i+1)
	}
	e.send(t, rule, e.testMatch(rule, 5, "thứ mười một"))
	require.Equal(t, 10, e.still(t))
	e.advance(5*time.Minute + time.Second) // Cửa sổ gom của mục thứ 11.
	e.waitMails(t, 11)
	e.advance(5 * time.Minute) // Quá 10 phút từ các thư gửi ngay đầu.
	e.send(t, rule, e.testMatch(rule, 5, "lại đi ngay"))
	e.waitMails(t, 12)
}

// Cảnh báo đóng giữa cửa sổ bị bỏ khỏi thư gom, có dòng lịch sử; đóng hết thì không gửi thư
// rỗng (Q36).
func TestClosedAlertsLeaveTheDigest(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	rule := testRule("Kho", "truc@example.test")
	kept, closed := e.testMatch(rule, 4, "còn mở"), e.testMatch(rule, 4, "đã đóng")
	e.send(t, rule, kept, closed)
	e.deliver(t, &integrationv1.DeliverEmailMatchesRequest{Updates: []*integrationv1.EmailMatchUpdate{
		{RuleId: rule.GetRuleId(), AlertId: closed.GetAlertId(), Closed: true, SeverityId: 4},
	}})
	e.advance(5*time.Minute + time.Second)
	mails := e.waitMails(t, 1)
	require.Contains(t, mails[0].Body, "còn mở")
	require.NotContains(t, mails[0].Body, "đã đóng")
	require.Len(t, e.quiet(t), 1)
	require.Equal(t, map[string]int{"sent": 1, "closed/ALERT_CLOSED": 1}, e.items(t))

	other := e.testMatch(rule, 4, "đóng nốt")
	e.send(t, rule, other)
	e.deliver(t, &integrationv1.DeliverEmailMatchesRequest{Updates: []*integrationv1.EmailMatchUpdate{
		{RuleId: rule.GetRuleId(), AlertId: other.GetAlertId(), Closed: true, SeverityId: 4},
	}})
	e.advance(5*time.Minute + time.Second)
	require.Len(t, e.quiet(t), 1, "không gửi thư rỗng")
	require.Equal(t, map[string]int{"sent": 1, "closed/ALERT_CLOSED": 2}, e.items(t))
	require.Equal(t, float64(2), e.metric(t, "edr_integration_email_items_total", "state", "closed"))
}

// Cảnh báo Nghiêm trọng đã đóng mà chưa thử lần nào vẫn đi ngay: nó không chờ cửa sổ.
func TestClosedCriticalAlertIsStillSentAtOnce(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	rule := testRule("Kho", "truc@example.test")
	match := e.testMatch(rule, 5, "gấp đã đóng")
	match.Closed = true
	e.send(t, rule, match)
	require.Len(t, e.waitMails(t, 1), 1)
}

// Cảnh báo đang chờ gom được nâng lên Nghiêm trọng thì đi ngay đúng một thư (Đ19); cập nhật
// lại cùng mức không sinh thư nữa; mức không lùi.
func TestEscalationToCriticalSendsAtOnce(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	rule := testRule("Kho", "truc@example.test")
	match := e.testMatch(rule, 4, "leo quyền")
	e.send(t, rule, match)
	require.Zero(t, e.still(t))
	update := &integrationv1.DeliverEmailMatchesRequest{Updates: []*integrationv1.EmailMatchUpdate{
		{RuleId: rule.GetRuleId(), AlertId: match.GetAlertId(), SeverityId: 5},
	}}
	e.deliver(t, update)
	e.advance(0)
	mails := e.waitMails(t, 1)
	require.Equal(t, "[EDR] Nghiêm trọng: leo quyền", mails[0].Subject)
	e.deliver(t, update)
	require.Len(t, e.quiet(t), 1)
}

// Mỗi quy tắc một thư cho mỗi cảnh báo, giao lại không thêm mục; cảnh báo đã có email không
// sinh thư nữa dù khớp lại ở mức cao hơn (Q6).
func TestRedeliveryAddsNothing(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	rule := testRule("Kho", "truc@example.test")
	match := e.testMatch(rule, 5, "gấp")
	e.send(t, rule, match)
	e.send(t, rule, match)
	e.waitMails(t, 1)
	e.send(t, rule, match)
	again := e.testMatch(rule, 5, "gấp lần nữa") // Cùng cảnh báo, lần khớp mới.
	again.AlertId = match.GetAlertId()
	again.MatchedAt = timestamppb.New(match.GetMatchedAt().AsTime().Add(time.Minute))
	e.send(t, rule, again)
	require.Len(t, e.quiet(t), 1)
	require.Equal(t, map[string]int{"sent": 1}, e.items(t))
}

// Người bị gỡ khỏi quy tắc không nhận mục đang chờ, lịch sử ghi đã gỡ; người mới thêm nhận
// phần đang chờ (Đ25).
func TestRecipientListIsTheCurrentOne(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	rule := testRule("Kho", "cu@example.test", "giu@example.test")
	e.send(t, rule, e.testMatch(rule, 4, "chờ gom"))
	rule.Recipients = []string{"giu@example.test", "moi@example.test"}
	e.deliver(t, &integrationv1.DeliverEmailMatchesRequest{Rules: []*integrationv1.EmailRuleSnapshot{rule}})
	e.advance(5*time.Minute + time.Second)
	mails := e.waitMails(t, 2)
	require.ElementsMatch(t, []string{"giu@example.test", "moi@example.test"}, []string{mails[0].To, mails[1].To})
	eventually(t, func() bool { return e.pending(t) == 0 }, "mục của người bị gỡ được đóng")
	require.Equal(t, map[string]int{"sent": 2, "removed/RECIPIENT_REMOVED": 1}, e.items(t))
}

// Quy tắc đổi sang nhóm khác cùng lúc thêm người: người mới không nhận mục của nhóm cũ. Đổi
// sang "Mọi nhóm" thì nhận (Đ25).
func TestNewRecipientsDoNotGetTheOldGroupsAlerts(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		group string // Nhóm mới của quy tắc.
		mails int    // Số thư cho người mới thêm.
	}{
		"sang nhóm khác": {group: "6f9619ff-8b86-4011-b42d-00c04fc964ff", mails: 0},
		"sang Mọi nhóm":  {group: "", mails: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEmailLab(t, emailSetup{})
			rule := testRule("Kho", "cu@example.test")
			rule.GroupId = "2b1c7a10-4d2e-4a55-9e0b-6a2f3c1d9e11"
			e.send(t, rule, e.testMatch(rule, 4, "của nhóm cũ"))
			rule.GroupId, rule.Recipients = tt.group, []string{"cu@example.test", "moi@example.test"}
			e.deliver(t, &integrationv1.DeliverEmailMatchesRequest{Rules: []*integrationv1.EmailRuleSnapshot{rule}})
			e.advance(5*time.Minute + time.Second)
			e.waitMails(t, 1+tt.mails)
			require.Len(t, mailsTo(e.quiet(t), "moi@example.test"), tt.mails)
		})
	}
}

// Thư báo "nhóm không còn" đi ngay, riêng khỏi thư cảnh báo, và không sinh lại khi giao lại.
func TestGroupGoneNotice(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	rule := testRule("Kho", "truc@example.test")
	notice := &integrationv1.DeliverEmailMatchesRequest{
		Rules:   []*integrationv1.EmailRuleSnapshot{rule},
		Matches: []*integrationv1.EmailMatch{e.testMatch(rule, 5, "gấp")},
		Notices: []*integrationv1.EmailRuleNotice{{NoticeId: "0b8a1c2d-3e4f-5a6b-8c7d-9e0f1a2b3c4d", RuleId: rule.GetRuleId(), GroupName: "Kế toán"}},
	}
	e.deliver(t, notice)
	mails := e.waitMails(t, 2)
	subjects := []string{mails[0].Subject, mails[1].Subject}
	require.ElementsMatch(t, []string{"[EDR] Nghiêm trọng: gấp", `[EDR] Quy tắc "Kho": nhóm không còn`}, subjects)
	for _, mail := range mails {
		if strings.Contains(mail.Subject, "nhóm không còn") {
			require.Contains(t, mail.Body, "Nhóm không còn: Kế toán.")
			require.Contains(t, mail.Body, consoleOrigin+"/email-rules")
			require.NotContains(t, mail.Body, "gấp")
		}
	}
	e.deliver(t, notice)
	require.Len(t, e.quiet(t), 2)
}

// Thư không mang IP, tài khoản, đường dẫn hay mã băm nằm trong tên do người đặt, và xuống
// dòng trong tên không thêm được tiêu đề.
func TestMailHidesSensitiveNames(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	sha := strings.Repeat("ab12", 16)
	rule := testRule("Kho 203.0.113.9", "truc@example.test")
	match := e.testMatch(rule, 5, "tải http://203.0.113.9/a.ps1\r\nBcc: ke@example.test "+sha)
	match.Hostnames = []string{"10.1.2.3", "KT-05"}
	match.GroupNames = []string{`CORP\an`, "/home/an/x/y"}
	e.send(t, rule, match)
	mail := e.waitMails(t, 1)[0]
	require.Empty(t, mail.Header.Get("Bcc"))
	for _, secret := range []string{"203.0.113.9", "10.1.2.3", "ke@example.test", `CORP\an`, "/home/an", sha, "a.ps1"} {
		require.NotContains(t, mail.Body, secret)
		require.NotContains(t, mail.Subject, secret)
	}
	require.Contains(t, mail.Body, "Máy: (tên Máy đã ẩn), KT-05")
	require.Contains(t, mail.Body, "Quy tắc: Kho [đã ẩn]")
}

// Đường liên kết là đường mở cảnh báo, và thư không mang tiêu đề hay mô tả cảnh báo.
func TestLinkOpensTheAlert(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	rule := testRule("Kho", "truc@example.test")
	match := e.testMatch(rule, 4, "một")
	rule.DigestMinutes = 1
	e.send(t, rule, match)
	e.advance(time.Minute + time.Second)
	require.Contains(t, e.waitMails(t, 1)[0].Body, "Xem: "+consoleOrigin+"/alerts/"+hex.EncodeToString(match.GetAlertId())+"\n")
}

// Chưa bật máy chủ thư thì mục xếp hàng chờ; bật lên thì mỗi người một thư mỗi quy tắc. Quá
// 24 giờ thì ghi không gửi được (Đ21, Q21).
func TestMailWaitsUntilSmtpIsEnabled(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{disabled: true})
	rule := testRule("Kho", "truc@example.test", "ktv@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "một"), e.testMatch(rule, 4, "hai"))
	require.Zero(t, e.still(t))
	e.advance(20 * time.Minute)
	require.Zero(t, e.still(t))
	enabled := e.config(1)
	enabled.Enabled = true
	e.save(enabled)
	mails := e.waitMails(t, 2)
	for _, mail := range mails {
		require.Equal(t, "[EDR] 2 cảnh báo, cao nhất Nghiêm trọng (Kho)", mail.Subject)
	}
	require.Len(t, e.quiet(t), 2)

	disabled := e.config(2)
	e.save(disabled)
	e.send(t, rule, e.testMatch(rule, 5, "ba"))
	e.advance(25 * time.Hour)
	eventually(t, func() bool { return e.pending(t) == 0 }, "mục quá hạn được đóng")
	require.Equal(t, map[string]int{"sent": 4, "failed/EXPIRED": 2}, e.items(t))
	require.Len(t, e.mails(t), 2)
}
