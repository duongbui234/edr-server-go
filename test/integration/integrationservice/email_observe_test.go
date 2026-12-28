package integrationservice_test

// Số đo, log và cảnh báo hệ thống của việc gửi email (06.22 mục 24 và 28).

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/email/smtptest"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// latencySum đọc tổng số giây của histogram độ trễ.
func (e *emailLab) latencySum(t *testing.T) float64 {
	t.Helper()
	families, err := e.registry.Gather()
	require.NoError(t, err)
	for _, family := range families {
		if family.GetName() == "edr_integration_email_latency_seconds" {
			return family.GetMetric()[0].GetHistogram().GetSampleSum()
		}
	}
	require.FailNow(t, "không có histogram độ trễ")
	return 0
}

// Độ trễ tính từ lúc bản tin lên topic tới lúc máy chủ thư nhận; đồng hồ lệch âm thì tính 0;
// mục không qua topic không tính (ticket 13).
func TestLatencyFromTopicToAcceptance(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		topicAge time.Duration // Bản tin lên topic trước lúc giao bao lâu; âm là ở tương lai.
		noTopic  bool          // Mục không qua topic.
		samples  float64       // Số mẫu histogram.
		low      float64       // Tổng số giây ít nhất.
		high     float64       // Tổng số giây nhiều nhất.
	}{
		"5 giây":          {topicAge: 5 * time.Second, samples: 1, low: 5, high: 9},
		"đồng hồ lệch âm": {topicAge: -time.Minute, samples: 1, low: 0, high: 0},
		"không qua topic": {noTopic: true, samples: 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEmailLab(t, emailSetup{})
			rule := testRule("Kho", "truc@example.test")
			match := e.testMatch(rule, 5, "gấp")
			match.TopicAt = timestamppb.New(e.clock.now().Add(-tt.topicAge))
			if tt.noTopic {
				match.TopicAt = nil
			}
			e.send(t, rule, match)
			e.waitMails(t, 1)
			e.quiet(t)
			eventually(t, func() bool { return e.metric(t, "edr_integration_email_total", "result", "sent") == 1 }, "đếm lượt")
			require.Equal(t, tt.samples, e.metric(t, "edr_integration_email_latency_seconds"))
			sum := e.latencySum(t)
			require.GreaterOrEqual(t, sum, tt.low)
			require.LessOrEqual(t, sum, tt.high)
			require.Equal(t, float64(1), e.metric(t, "edr_integration_email_items_total", "state", "sent"))
		})
	}
}

// Số thư chờ và tuổi của thư chờ lâu nhất hiện trên số đo; log của một lượt hỏng không mang
// địa chỉ người nhận, nội dung thư hay câu trả lời của máy chủ.
func TestWaitingGaugesAndQuietLogs(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	e.server.Change(func(c *smtptest.Config) {
		c.Replies = map[smtptest.Step]string{smtptest.Rcpt: "450 4.2.0 truc@example.test mailbox busy at 203.0.113.9"}
	})
	rule := testRule("Kho bí mật", "truc@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "luật riêng"))
	eventually(t, func() bool { return e.pairAttempts(t, "truc@example.test") == 1 }, "lượt hỏng")
	e.advance(10 * time.Minute)
	eventually(t, func() bool {
		return e.metric(t, "edr_integration_email_waiting") >= 1 &&
			e.metric(t, "edr_integration_email_oldest_waiting_seconds") >= 600
	}, "số đo hàng chờ")
	require.GreaterOrEqual(t, e.metric(t, "edr_integration_email_total", "result", "temporary"), float64(1))
	logs := e.logs.String()
	require.Contains(t, logs, "gửi email hỏng")
	require.Contains(t, logs, "SMTP_TEMPORARY")
	for _, secret := range []string{"truc@example.test", "mailbox busy", "203.0.113.9", "luật riêng", "Kho bí mật", smtpPassword} {
		require.NotContains(t, logs, secret)
	}
}

// startHealth chạy vòng thăm dò và theo dõi trên kho và đồng hồ của bài.
func (e *emailLab) startHealth(t *testing.T) *healthLab {
	t.Helper()
	h := &healthLab{smtpLab: e.smtpLab, clock: e.clock}
	log := slog.New(slog.NewTextHandler(io.MultiWriter(t.Output(), &e.logs), nil))
	h.health = integrationservice.NewEmailHealth(
		integrationservice.NewStore(e.runtime, audit.New(integrationservice.Name, log, prometheus.NewRegistry())),
		integrationservice.EmailHealthOptions{
			Log: log, Now: e.clock.now, Every: 20 * time.Millisecond, Policy: allowLoopback{},
			SecretKeyDir: e.keyDir, ConsoleOrigin: consoleOrigin,
		})
	ctx, cancel := context.WithCancel(context.Background())
	var done sync.WaitGroup
	done.Go(func() { h.health.Run(ctx) })
	t.Cleanup(func() { cancel(); done.Wait() })
	return h
}

// Mọi người nhận bị từ chối và không còn thư nào chờ: sau 15 phút vẫn có một cảnh báo hệ
// thống, và lượt thăm dò được xoá dấu để đợt sau báo lại (Đ26).
func TestEveryRecipientRejectedRaisesOneAlert(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	h := e.startHealth(t)
	e.server.Change(func(c *smtptest.Config) {
		c.Replies = map[smtptest.Step]string{smtptest.Rcpt: "550 5.1.1 no such user"}
	})
	rule := testRule("Kho", "a@example.test", "b@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	eventually(t, func() bool { return e.pending(t) == 0 }, "mọi mục bị bỏ")
	h.advance(t, 14*time.Minute)
	require.Zero(t, h.alerts(t))
	h.advance(t, 2*time.Minute)
	h.waitAlerts(t, 1)
	h.advance(t, 6*time.Minute) // Tới nhịp thăm dò: đường thông, xoá dấu.
	h.waitColumn(t, "delivery_failing_since", false)
	require.Equal(t, 1, h.alerts(t))
}

// Gửi không rõ ba lượt cũng báo sau 15 phút, và thư đang thử lại giữ tình trạng hỏng dù thăm
// dò vẫn được.
func TestRetryingMailKeepsTheHealthAlert(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	h := e.startHealth(t)
	e.server.Change(func(c *smtptest.Config) { c.Replies = map[smtptest.Step]string{smtptest.Rcpt: "450 4.2.0 later"} })
	rule := testRule("Kho", "truc@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	eventually(t, func() bool { return e.pairAttempts(t, "truc@example.test") == 1 }, "lượt hỏng")
	h.advance(t, 16*time.Minute)
	h.waitAlerts(t, 1)
}

// Thư chờ quá 15 phút lúc SMTP tắt có một cảnh báo (Đ21); bật lại thì thư đi và không có
// cảnh báo mới.
func TestEnablingAfterAnHourRaisesNoNewAlert(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{disabled: true})
	h := e.startHealth(t)
	rule := testRule("Kho", "truc@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	h.advance(t, time.Hour)
	h.waitAlerts(t, 1)
	enabled := e.config(1)
	enabled.Enabled = true
	e.save(enabled)
	e.waitMails(t, 1)
	h.advance(t, time.Second)
	h.advance(t, time.Minute)
	require.Equal(t, 1, h.alerts(t))
}

// Cặp đang thử lại, cấu hình được lưu lại rồi luồng gửi ngừng trong khi thăm dò vẫn tốt: sau
// 15 phút vẫn có cảnh báo, vì thư đến lượt mà không ai thử.
func TestAStoppedSenderIsNoticedDespiteGoodProbes(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{})
	h := e.startHealth(t)
	e.server.Change(func(c *smtptest.Config) { c.Replies = map[smtptest.Step]string{smtptest.Rcpt: "450 4.2.0 later"} })
	rule := testRule("Kho", "truc@example.test")
	e.send(t, rule, e.testMatch(rule, 4, "chờ gom"))
	e.advance(5*time.Minute + time.Second) // Mục đã tới hạn khi lượt đầu chạy.
	eventually(t, func() bool { return e.pairAttempts(t, "truc@example.test") == 1 }, "lượt hỏng")
	e.stop()
	saved := e.config(1)
	saved.Enabled = true
	e.save(saved) // Lưu xoá hai mốc hỏng.
	h.advance(t, time.Second)
	require.Zero(t, h.alerts(t))
	h.advance(t, 16*time.Minute)
	h.waitAlerts(t, 1)
}
