package integrationservice_test

// Môi trường của các bài gửi email cảnh báo (06.22 mục 29): PostgreSQL thật, máy chủ SMTP do
// test điều khiển, lời giao gọi qua gRPC bằng chứng chỉ của Alert Management và luồng gửi
// thật với đồng hồ test đẩy được.

import (
	"context"
	"encoding/base64"
	"io"
	"log/slog"
	"mime"
	"net/mail"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/email/smtptest"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// emailLab là smtpLab đã bật máy chủ thư, kèm lời giao của Alert Management và luồng gửi.
type emailLab struct {
	*smtpLab
	delivery integrationv1.EmailDeliveryServiceClient // Gọi bằng chứng chỉ của alert-management.
	clock    *testClock                               // Đồng hồ của cả cổng gRPC lẫn luồng gửi.
	registry *prometheus.Registry                     // Số đo của luồng gửi.
	// sender là luồng gửi đang chạy của bài; cổng gRPC đọc nó ở goroutine khác để đánh thức.
	sender atomic.Pointer[integrationservice.EmailSender]
	stop   func() // Dừng luồng gửi và chờ nó thoát; gọi nhiều lần được.
}

// emailSetup chỉnh emailLab lúc dựng.
type emailSetup struct {
	smtp    func(*smtptest.Config)                       // Cách máy chủ thư cư xử; nil là ngoan.
	options func(*integrationservice.EmailSenderOptions) // Sửa tuỳ chọn của luồng gửi.
	// stopped: không chạy luồng gửi; bài tự gọi start hay chạy luồng ở tiến trình khác.
	stopped bool
	// disabled: khai máy chủ thư nhưng không bật.
	disabled bool
}

// newEmailLab dựng kho, máy chủ thư giả, cổng gRPC, lưu và bật cấu hình rồi chạy luồng gửi.
func newEmailLab(t *testing.T, setup emailSetup) *emailLab {
	t.Helper()
	return newEmailLabOn(t, newLab(t), setup)
}

// newEmailLabOn như newEmailLab, trên database của l.
func newEmailLabOn(t *testing.T, l *lab, setup emailSetup) *emailLab {
	t.Helper()
	e := &emailLab{clock: newTestClock(), registry: prometheus.NewRegistry(), stop: func() {}}
	e.smtpLab = newSMTPLabOn(t, l, setup.smtp, e.wire)
	conn := e.conn(t, mtls.AlertManagement, e.wire)
	e.delivery = integrationv1.NewEmailDeliveryServiceClient(conn)
	if !setup.stopped {
		e.start(t, setup.options)
	}
	request := e.config(0)
	request.Enabled = !setup.disabled
	e.save(request)
	return e
}

// wire nối cổng gRPC của bài vào đồng hồ test và luồng gửi đang chạy.
func (e *emailLab) wire(o *integrationservice.ServerOptions) {
	o.Now = e.clock.now
	o.EmailQueued = func(closed map[string]int) {
		if sender := e.sender.Load(); sender != nil {
			sender.Queued(closed)
		}
	}
}

// start chạy luồng gửi trong tiến trình test tới khi e.stop được gọi hay bài kết thúc.
func (e *emailLab) start(t *testing.T, edit func(*integrationservice.EmailSenderOptions)) {
	t.Helper()
	options := integrationservice.EmailSenderOptions{
		Log:           slog.New(slog.NewTextHandler(io.MultiWriter(t.Output(), &e.logs), nil)), // Thu log để tìm bí mật.
		Now:           e.clock.now,                                                             // Đồng hồ test đẩy được.
		Policy:        allowLoopback{},                                                         // Máy chủ thư giả đứng trên loopback.
		SecretKeyDir:  e.keyDir,                                                                // Khoá mở mật khẩu SMTP.
		ConsoleOrigin: consoleOrigin,                                                           // Gốc liên kết trong thư.
		Metrics:       e.registry,                                                              // Bài đọc số đo ở đây.
		Poll:          50 * time.Millisecond,                                                   // Hỏi việc dày để bài không chờ.
		Sweep:         100 * time.Millisecond,                                                  // Quét hạn dày.
		Recover:       100 * time.Millisecond,                                                  // Nhả lượt bỏ dở dày.
		StopTimeout:   4 * time.Second,                                                         // Chờ lượt đang gửi khi dừng.
	}
	if edit != nil {
		edit(&options)
	}
	sender := integrationservice.NewEmailSender(e.runtime, options)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		sender.Run(ctx)
	}()
	e.sender.Store(sender)
	e.stop = sync.OnceFunc(func() {
		cancel()
		<-done
	})
	t.Cleanup(e.stop)
}

// testRule là một quy tắc như Alert Management gửi kèm lời giao.
func testRule(name string, recipients ...string) *integrationv1.EmailRuleSnapshot {
	return &integrationv1.EmailRuleSnapshot{
		RuleId: uuid.NewString(), Name: name, Recipients: recipients, DigestMinutes: 5,
	}
}

// testMatch là một cảnh báo đã khớp rule ở lúc e.clock đang chỉ, mức severity.
func (e *emailLab) testMatch(rule *integrationv1.EmailRuleSnapshot, severity uint32, detection string) *integrationv1.EmailMatch {
	now := e.clock.now()
	id := uuid.New()
	alert := append(id[:], id[:]...) // 32 byte, khác nhau giữa các cảnh báo.
	return &integrationv1.EmailMatch{
		RuleId: rule.GetRuleId(), AlertId: alert, MatchedAt: timestamppb.New(now), DetectionName: detection,
		SeverityId: severity, MachineCount: 2, Hostnames: []string{"KT-05", "KT-11"},
		GroupNames: []string{"Kho", "Kế toán 2"}, EventCount: 6,
		FirstSeenAt: timestamppb.New(now.Add(-4 * time.Minute)), LastSeenAt: timestamppb.New(now),
		Age: durationpb.New(0), TopicAt: timestamppb.New(now),
	}
}

// deliver gọi DeliverEmailMatches và đòi thành công.
func (e *emailLab) deliver(t *testing.T, req *integrationv1.DeliverEmailMatchesRequest) {
	t.Helper()
	_, err := e.delivery.DeliverEmailMatches(t.Context(), req)
	require.NoError(t, err)
}

// send giao một lô gồm một quy tắc và các cảnh báo của nó.
func (e *emailLab) send(t *testing.T, rule *integrationv1.EmailRuleSnapshot, matches ...*integrationv1.EmailMatch) {
	t.Helper()
	e.deliver(t, &integrationv1.DeliverEmailMatchesRequest{
		Rules: []*integrationv1.EmailRuleSnapshot{rule}, Matches: matches,
	})
}

// receivedMail là một thư máy chủ thư giả đã nhận, đã giải mã tiêu đề và thân.
type receivedMail struct {
	From    string      // Địa chỉ của MAIL FROM.
	To      string      // Người nhận duy nhất.
	Header  mail.Header // Mọi tiêu đề.
	Subject string      // Chủ đề đã giải mã RFC 2047.
	Body    string      // Thân đã giải mã base64, xuống dòng bằng "\n".
}

// mails trả các thư đã tới, theo thứ tự máy chủ nhận.
func (e *emailLab) mails(t *testing.T) []receivedMail {
	t.Helper()
	var out []receivedMail
	for _, message := range e.server.Messages() {
		require.Len(t, message.To, 1, "mỗi thư một người nhận")
		require.True(t, message.TLS, "thư phải đi qua TLS")
		parsed, err := mail.ReadMessage(strings.NewReader(string(message.Data)))
		require.NoError(t, err)
		subject, err := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
		require.NoError(t, err)
		body, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, parsed.Body))
		require.NoError(t, err)
		out = append(out, receivedMail{
			From: message.From, To: message.To[0], Header: parsed.Header, Subject: subject,
			Body: strings.ReplaceAll(string(body), "\r\n", "\n"),
		})
	}
	return out
}

// waitMails chờ tới khi máy chủ có ít nhất n thư rồi trả tất cả.
func (e *emailLab) waitMails(t *testing.T, n int) []receivedMail {
	t.Helper()
	eventually(t, func() bool { return len(e.server.Messages()) >= n }, "máy chủ thư nhận đủ thư")
	return e.mails(t)
}

// quiet chờ tới khi không còn mục nào đang chờ lẫn lượt đang gửi, rồi trả các thư. Dùng khi
// bài muốn chắc "không còn thư nào nữa".
func (e *emailLab) quiet(t *testing.T) []receivedMail {
	t.Helper()
	eventually(t, func() bool { return e.pending(t) == 0 && e.inFlight(t) == 0 }, "hàng chờ đã cạn")
	return e.mails(t)
}

// pending đếm mục đang chờ.
func (e *emailLab) pending(t *testing.T) int {
	t.Helper()
	return e.count(t, "SELECT count(*) FROM email_item WHERE state = 'pending'")
}

// inFlight đếm cặp đang có lượt gửi.
func (e *emailLab) inFlight(t *testing.T) int {
	t.Helper()
	return e.count(t, "SELECT count(*) FROM email_pair WHERE send_id IS NOT NULL")
}

// count chạy một câu đếm bằng superuser.
func (e *emailLab) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, e.admin.QueryRowContext(t.Context(), query, args...).Scan(&n))
	return n
}

// items trả số mục theo "trạng thái/mã lỗi".
func (e *emailLab) items(t *testing.T) map[string]int {
	t.Helper()
	rows, err := e.admin.QueryContext(t.Context(), "SELECT state, error_code, count(*) FROM email_item GROUP BY 1, 2")
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	out := map[string]int{}
	for rows.Next() {
		var state, code string
		var n int
		require.NoError(t, rows.Scan(&state, &code, &n))
		if code != "" {
			state += "/" + code
		}
		out[state] = n
	}
	require.NoError(t, rows.Err())
	return out
}

// advance đẩy đồng hồ của bài và đánh thức luồng gửi để nó xét lại ngay.
func (e *emailLab) advance(d time.Duration) {
	e.clock.advance(d)
	if sender := e.sender.Load(); sender != nil {
		sender.Wake()
	}
}

// advanceUntil đẩy đồng hồ từng bước step cho tới khi condition đúng: cho các quãng giãn thử
// lại, mà lúc nào lượt trước được ghi xong thì bài không biết.
func (e *emailLab) advanceUntil(t *testing.T, step time.Duration, condition func() bool, what string) {
	t.Helper()
	eventually(t, func() bool {
		if condition() {
			return true
		}
		e.advance(step)
		time.Sleep(200 * time.Millisecond) // Cho lượt vừa tới hạn chạy xong trước khi đẩy tiếp.
		return condition()
	}, what)
}

// dots đếm số lần máy chủ thư nhận trọn một nội dung tới dấu chấm, kể cả khi nó không trả
// lời hay từ chối.
func (e *emailLab) dots() int {
	n := 0
	for _, line := range e.server.Lines() {
		if line.Text == "." {
			n++
		}
	}
	return n
}

// metric đọc giá trị một bộ đếm hay gauge của luồng gửi; labels là cặp tên, giá trị.
func (e *emailLab) metric(t *testing.T, name string, labels ...string) float64 {
	t.Helper()
	families, err := e.registry.Gather()
	require.NoError(t, err)
	for _, family := range families {
		if family.GetName() != name {
			continue
		}
	next:
		for _, metric := range family.GetMetric() {
			for i := 0; i+1 < len(labels); i += 2 {
				found := false
				for _, pair := range metric.GetLabel() {
					found = found || pair.GetName() == labels[i] && pair.GetValue() == labels[i+1]
				}
				if !found {
					continue next
				}
			}
			switch {
			case metric.Counter != nil:
				return metric.GetCounter().GetValue()
			case metric.Histogram != nil:
				return float64(metric.GetHistogram().GetSampleCount())
			default:
				return metric.GetGauge().GetValue()
			}
		}
	}
	require.FailNow(t, "không có số đo "+name)
	return 0
}

// mailsTo lọc các thư tới address.
func mailsTo(mails []receivedMail, address string) []receivedMail {
	var out []receivedMail
	for _, mail := range mails {
		if mail.To == address {
			out = append(out, mail)
		}
	}
	return out
}

// replyTimeout rút hạn chờ trả lời sau dấu chấm của luồng gửi.
func replyTimeout(d time.Duration) func(*integrationservice.EmailSenderOptions) {
	return func(o *integrationservice.EmailSenderOptions) { o.ReplyTimeout = d }
}
