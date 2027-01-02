package integrationservice_test

// Integration Service chết hay mất khoá giữa một lượt gửi email: từng chỗ của bảng 06.22 mục
// 22.4, và hai bản cùng chạy (mục 22.2). Luồng gửi ở tiến trình riêng để giết được như
// kill -9.

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/email/smtptest"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// emailSenderEnv mang cấu hình của tiến trình gửi email, dạng JSON của emailProcess.
const emailSenderEnv = "EDR_TEST_EMAIL_SENDER"

// emailProcess là những gì tiến trình gửi email cần từ test cha.
type emailProcess struct {
	DSN    string // Database của test, bằng role runtime.
	KeyDir string // Thư mục khoá, để mở mật khẩu SMTP.
	// ClockOffset cộng vào giờ thật của tiến trình gửi, cho các mốc dài như cửa sổ gom.
	ClockOffset time.Duration
}

// runEmailSender chạy luồng gửi email cho tới khi bị giết. Trả mã thoát 1 khi không khởi động
// được.
func runEmailSender(config string) int {
	var c emailProcess
	if err := json.Unmarshal([]byte(config), &c); err != nil {
		fmt.Fprintln(os.Stderr, "đọc cấu hình tiến trình gửi email:", err)
		return 1
	}
	db, err := postgres.Open(context.Background(), c.DSN)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mở database của tiến trình gửi email:", err)
		return 1
	}
	defer func() { _ = db.Close() }()
	integrationservice.NewEmailSender(db, integrationservice.EmailSenderOptions{
		Log:           slog.New(slog.NewTextHandler(os.Stderr, nil)), // Vào đầu ra của test cha.
		Now:           func() time.Time { return time.Now().Add(c.ClockOffset) },
		Policy:        allowLoopback{},          // Máy chủ thư giả đứng trên loopback.
		SecretKeyDir:  c.KeyDir,                 // Khoá mở mật khẩu SMTP.
		ConsoleOrigin: consoleOrigin,            // Gốc liên kết trong thư.
		Metrics:       prometheus.NewRegistry(), // Không ai đọc.
		Poll:          50 * time.Millisecond,    // Hỏi việc dày.
		Sweep:         100 * time.Millisecond,   // Quét hạn dày.
		Recover:       100 * time.Millisecond,   // Thử giành khoá và nhả lượt dày.
	}).Run(context.Background())
	return 0
}

// startEmailProcess chạy luồng gửi email ở tiến trình riêng và trả hàm giết nó.
func (e *emailLab) startEmailProcess(t *testing.T, ahead ...time.Duration) (kill func()) {
	t.Helper()
	process := emailProcess{DSN: dsnFor(e.database, "integration_service_runtime"), KeyDir: e.keyDir}
	for _, d := range ahead {
		process.ClockOffset += d
	}
	config, err := json.Marshal(process)
	require.NoError(t, err)
	command := exec.Command(os.Args[0])                                   // #nosec G204 -- chính tệp test đang chạy.
	command.Env = append(os.Environ(), emailSenderEnv+"="+string(config)) // Biến này làm TestMain chạy luồng gửi email.
	command.Stdout, command.Stderr = t.Output(), t.Output()               // Chỉ in khi test hỏng.
	require.NoError(t, command.Start())
	kill = sync.OnceFunc(func() {
		_ = command.Process.Kill() // SIGKILL: không defer nào chạy, không đóng sạch.
		_ = command.Wait()
	})
	t.Cleanup(kill)
	return kill
}

// sleepOnItemUpdate cài trigger làm câu ghi mục đầu tiên thoả condition đứng seconds giây, để
// test giết tiến trình đúng lúc câu đó đang chạy.
func (e *emailLab) sleepOnItemUpdate(t *testing.T, condition string, seconds int) {
	t.Helper()
	for _, statement := range []string{
		"CREATE SEQUENCE email_test_sleeps",
		"GRANT USAGE ON SEQUENCE email_test_sleeps TO integration_service_runtime",
		`CREATE FUNCTION email_test_sleep() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF nextval('email_test_sleeps') = 1 THEN PERFORM pg_sleep(` + strconv.Itoa(seconds) + `); END IF;
			RETURN NEW;
		END $$`,
		"CREATE TRIGGER email_test_sleep BEFORE UPDATE ON email_item FOR EACH ROW WHEN (" + condition +
			") EXECUTE FUNCTION email_test_sleep()",
	} {
		_, err := e.admin.ExecContext(t.Context(), statement)
		require.NoError(t, err)
	}
}

// sleeping cho biết có câu lệnh nào của database này đang đứng trong pg_sleep.
func (e *emailLab) sleeping(t *testing.T) bool {
	t.Helper()
	return e.count(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event = 'PgSleep'") > 0
}

// messageIDs trả Message-ID của các thư đã nhận.
func messageIDs(mails []receivedMail) []string {
	ids := make([]string, len(mails))
	for i, mail := range mails {
		ids[i] = mail.Header.Get("Message-ID")
	}
	return ids
}

// Giết Integration Service ở từng chỗ của một lượt gửi rồi chạy lại: không mất thư, và chỉ
// trùng ở cửa sổ sau khi nội dung đã đi trọn (06.22 mục 22.4, dòng 5 tới 9).
func TestKilledSenderLosesNothing(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		hang    smtptest.Step                    // Máy chủ treo ở bước này với tiến trình đầu.
		prepare func(*testing.T, *emailLab)      // Cài trigger trước khi giao.
		reached func(*testing.T, *emailLab) bool // Đúng khi tiến trình đầu đã tới chỗ cần giết.
		dots    int                              // Số lần nội dung đi trọn tới máy chủ, sau cả hai tiến trình.
		mails   int                              // Số thư máy chủ đã nhận.
		unknown int                              // unknown_count còn lại: khác 0 thì lịch sử ghi "có thể trùng".
	}{
		"5: đã giành, trước mark_committing": {
			hang:    smtptest.Greeting,
			reached: func(t *testing.T, e *emailLab) bool { return e.inFlight(t) == 1 && e.server.Sessions() == 1 },
			dots:    1, mails: 1,
		},
		"6: đã đếm, chưa ghi dấu chấm": {
			prepare: func(t *testing.T, e *emailLab) {
				e.sleepOnItemUpdate(t, "NEW.unknown_count > OLD.unknown_count", 2)
			},
			reached: func(t *testing.T, e *emailLab) bool { return e.sleeping(t) },
			dots:    1, mails: 1, unknown: 1,
		},
		"7: đã ghi dấu chấm, chưa nhận trả lời": {
			hang:    smtptest.Dot,
			reached: func(_ *testing.T, e *emailLab) bool { return e.dots() == 1 },
			dots:    2, mails: 1, unknown: 1,
		},
		"8: máy chủ đã nhận, chưa ghi kết quả": {
			prepare: func(t *testing.T, e *emailLab) { e.sleepOnItemUpdate(t, "NEW.state = 'sent'", 2) },
			reached: func(t *testing.T, e *emailLab) bool { return len(e.server.Messages()) == 1 && e.sleeping(t) },
			dots:    2, mails: 2, unknown: 1,
		},
		"9: đã ghi kết quả": {
			reached: func(t *testing.T, e *emailLab) bool {
				return e.pending(t) == 0 && e.inFlight(t) == 0 && len(e.server.Messages()) == 1
			},
			dots: 1, mails: 1,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEmailLab(t, emailSetup{stopped: true})
			e.server.Change(func(c *smtptest.Config) { c.Hang = tt.hang })
			if tt.prepare != nil {
				tt.prepare(t, e)
			}
			kill := e.startEmailProcess(t)
			rule := testRule("Kho", "truc@example.test")
			e.send(t, rule, e.testMatch(rule, 5, "gấp"))
			eventually(t, func() bool { return tt.reached(t, e) }, "tới chỗ giết")
			kill()
			e.server.Change(func(c *smtptest.Config) { c.Hang = "" })
			e.startEmailProcess(t)

			eventually(t, func() bool {
				return e.pending(t) == 0 && e.inFlight(t) == 0 && len(e.server.Messages()) >= tt.mails
			}, "tiến trình sau gửi xong")
			mails := e.quiet(t)
			require.Len(t, mails, tt.mails)
			require.Equal(t, tt.dots, e.dots())
			require.Equal(t, map[string]int{"sent": 1}, e.items(t))
			require.Equal(t, tt.unknown, e.count(t, "SELECT sum(unknown_count) FROM email_item"))
			if tt.mails == 2 {
				ids := messageIDs(mails)
				require.Equal(t, ids[0], ids[1], "bản trùng mang cùng Message-ID")
			}
		})
	}
}

// Bản giữ khoá mất kết nối giữa lúc gửi: bản kia gửi thay, và kết quả tới muộn của lượt cũ
// không ghi đè được (06.22 mục 22.2).
func TestLosingTheSendLockHandsOverToTheOtherInstance(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{stopped: true})
	e.server.Change(func(c *smtptest.Config) { c.Hang = smtptest.Dot })
	lockHolders := func() int {
		return e.count(t, `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND granted
			AND database = (SELECT oid FROM pg_database WHERE datname = current_database())
			AND classid = x'4544524d'::int::oid AND objid = x'41494c01'::int::oid`)
	}
	// Bản đầu giãn việc giành lại rất dài, để bản kia chắc chắn được khoá. Nó cũng không tự thăm
	// dò mà chỉ gửi khi được đánh thức: trong quãng đã mất khoá mà chưa biết, nó có thể giành lại
	// đúng thư vừa được nhả rồi bỏ dở, và lượt như vậy 30 giây sau mới được trả về, quá waitLimit.
	e.start(t, func(o *integrationservice.EmailSenderOptions) {
		o.Ping, o.Recover, o.Poll = 100*time.Millisecond, time.Minute, time.Minute
	})
	first := e.sender.Load()
	eventually(t, func() bool { return lockHolders() == 1 }, "bản đầu giữ khoá")
	rule := testRule("Kho", "truc@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	eventually(t, func() bool { return e.dots() == 1 }, "bản đầu đang chờ trả lời")

	e.start(t, func(o *integrationservice.EmailSenderOptions) { o.Metrics = nil }) // Mỗi registry chỉ đăng ký được một lần.
	require.NotSame(t, first, e.sender.Load())
	require.Zero(t, e.still(t), "bản thứ hai không gửi khi không giữ khoá")
	require.Equal(t, 1, e.dots())
	e.server.Change(func(c *smtptest.Config) { c.Hang = "" })
	_, err := e.admin.ExecContext(t.Context(), `SELECT pg_terminate_backend(pid) FROM pg_locks WHERE locktype = 'advisory'
		AND granted AND database = (SELECT oid FROM pg_database WHERE datname = current_database())
		AND classid = x'4544524d'::int::oid AND objid = x'41494c01'::int::oid`)
	require.NoError(t, err)

	require.Len(t, e.waitMails(t, 1), 1)
	require.Len(t, e.quiet(t), 1)
	require.Equal(t, 2, e.dots())
	require.Equal(t, map[string]int{"sent": 1}, e.items(t))
	require.Equal(t, 1, e.count(t, "SELECT sum(unknown_count) FROM email_item"), "lượt cũ vẫn tính là không rõ")
}

// Máy chủ thư treo không làm chậm SIEM (ticket 16).
func TestHungMailServerDoesNotSlowSiem(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	e := newEmailLabOn(t, s.lab, emailSetup{smtp: func(c *smtptest.Config) { c.Hang = smtptest.Greeting }})
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.enable(0, receiver.Port, 2)

	rules := []*integrationv1.EmailRuleSnapshot{
		testRule("một", "a@example.test", "b@example.test"), testRule("hai", "c@example.test", "d@example.test"),
	}
	for _, rule := range rules {
		e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	}
	eventually(t, func() bool { return e.inFlight(t) == 4 }, "cả bốn worker đang treo")

	started := time.Now()
	sent := s.publishFindings(t, 200)
	delivered(t, sent, receiver)
	require.Less(t, time.Since(started), 5*time.Second, "SIEM không chờ máy chủ thư")
	require.Equal(t, 4, e.inFlight(t), "máy chủ thư vẫn đang treo")
}

// Giết Integration Service giữa cửa sổ gom: tiến trình chạy lại vẫn gửi đủ (ticket 15).
func TestKilledInsideTheDigestWindowLosesNothing(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{stopped: true})
	kill := e.startEmailProcess(t)
	rule := testRule("Kho", "truc@example.test")
	e.send(t, rule, e.testMatch(rule, 4, "một"), e.testMatch(rule, 4, "hai"))
	require.Zero(t, e.still(t))
	kill()
	e.startEmailProcess(t, 6*time.Minute)
	mails := e.waitMails(t, 1)
	require.Equal(t, "[EDR] 2 cảnh báo, cao nhất Cao (Kho)", mails[0].Subject)
	require.Len(t, e.quiet(t), 1)
}

// Dừng dịch vụ lúc đang chờ máy chủ thư: việc dừng xong trong ngân sách, mục còn chờ, và
// lần chạy sau gửi lại.
func TestStoppingDoesNotWaitForAHungMailServer(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.server.Change(func(c *smtptest.Config) { c.Hang = smtptest.Dot })
	rule := testRule("Kho", "truc@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	eventually(t, func() bool { return e.dots() == 1 }, "đang chờ trả lời")
	started := time.Now()
	e.stop()
	require.Less(t, time.Since(started), 4*time.Second, "trong ngân sách dừng 4 giây của bài")
	require.Equal(t, 1, e.pending(t))
	e.server.Change(func(c *smtptest.Config) { c.Hang = "" })
	e.start(t, func(o *integrationservice.EmailSenderOptions) { o.Metrics = nil })
	require.Len(t, e.waitMails(t, 1), 1)
	require.Len(t, e.quiet(t), 1)
	require.Equal(t, map[string]int{"sent": 1}, e.items(t))
}

// Dừng dịch vụ đúng lúc máy chủ đã nhận thư mà kho chưa ghi xong: kết quả vẫn được ghi.
func TestStoppingStillRecordsAnAcceptedMail(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.sleepOnItemUpdate(t, "NEW.state = 'sent'", 1)
	rule := testRule("Kho", "truc@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	eventually(t, func() bool { return e.sleeping(t) }, "đang ghi kết quả")
	e.stop()
	require.Equal(t, map[string]int{"sent": 1}, e.items(t))
	require.Zero(t, e.inFlight(t))
}

// Ngân sách dừng ngắn thì lần ghi kết quả đang treo bị cắt theo ngân sách đó, không theo hạn 5 giây thường ngày.
func TestStoppingKeepsItsBudgetWhileTheStoreHangs(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{options: func(o *integrationservice.EmailSenderOptions) { o.StopTimeout = 200 * time.Millisecond }})
	e.sleepOnItemUpdate(t, "NEW.state = 'sent'", 10)
	rule := testRule("Kho", "truc@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	eventually(t, func() bool { return e.sleeping(t) }, "đang ghi kết quả")
	started := time.Now()
	e.stop()
	require.Less(t, time.Since(started), 700*time.Millisecond, "ngân sách 200 ms")
}
