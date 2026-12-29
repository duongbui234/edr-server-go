package integrationservice_test

// Thăm dò máy chủ email, tình trạng gửi và cảnh báo hệ thống (06.22 mục 24): PostgreSQL
// thật, máy chủ SMTP do test điều khiển, đồng hồ tiêm.

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/email/smtptest"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// smtpRule là Rule ID của cảnh báo "Không gửi được email" (mục 24).
const smtpRule = "96b9bfe6-3519-4daf-b932-67735ae9d157"

// healthLab là smtpLab có thêm vòng thăm dò và theo dõi đang chạy theo đồng hồ test.
type healthLab struct {
	*smtpLab
	clock  *testClock
	health *integrationservice.EmailHealth
}

// newHealthLab chạy vòng thăm dò và theo dõi với nhịp every trên kho của lab, và nối nó vào
// cổng gRPC như dịch vụ thật: lưu cấu hình thì thăm dò ngay.
func newHealthLab(t *testing.T, every time.Duration, edit func(*smtptest.Config)) *healthLab {
	t.Helper()
	clock := newTestClock()
	h := &healthLab{clock: clock}
	h.smtpLab = newSMTPLab(t, edit, func(o *integrationservice.ServerOptions) {
		o.Now = clock.now
		o.SmtpChanged = func() { h.health.Notify() } // h.health có trước lời lưu đầu tiên.
	})
	log := slog.New(slog.NewTextHandler(io.MultiWriter(t.Output(), &h.logs), nil))
	store := integrationservice.NewStore(h.runtime, audit.New(integrationservice.Name, log, prometheus.NewRegistry()))
	h.health = integrationservice.NewEmailHealth(store, integrationservice.EmailHealthOptions{
		Log:           log,
		Now:           clock.now,
		Every:         every,
		Policy:        allowLoopback{},
		SecretKeyDir:  h.keyDir,
		ConsoleOrigin: consoleOrigin,
	})
	ctx, cancel := context.WithCancel(context.Background())
	var done sync.WaitGroup
	done.Go(func() { h.health.Run(ctx) })
	// Đăng ký sau khi lab mở kho, nên chạy trước: vòng dừng rồi kho mới đóng.
	t.Cleanup(func() { cancel(); done.Wait() })
	return h
}

// enable lưu cấu hình hợp lệ đang bật, dựa trên bản version.
func (h *healthLab) enable(t *testing.T, version uint64) uint64 {
	t.Helper()
	request := h.config(version)
	request.Enabled = true
	return h.save(request)
}

// advance đẩy đồng hồ tới trước d rồi chờ vòng theo dõi chạy trọn hai lượt theo giờ mới: lượt
// đầu đã ghi nhịp thì lượt sau bắt đầu nghĩa là lượt đầu đã xong cả việc xếp cảnh báo.
func (h *healthLab) advance(t *testing.T, d time.Duration) {
	t.Helper()
	h.clock.advance(d)
	for range 2 {
		at := h.clock.now()
		eventually(t, func() bool { return h.column(t, "updated_at").Time.After(at) }, "vòng theo dõi chạy theo giờ mới")
	}
}

// column đọc một cột giờ của smtp_status.
func (h *healthLab) column(t *testing.T, name string) sql.NullTime {
	t.Helper()
	var at sql.NullTime
	require.NoError(t, h.admin.QueryRowContext(context.Background(), "SELECT "+name+" FROM smtp_status").Scan(&at))
	return at
}

// waitColumn chờ cột giờ của smtp_status có (set true) hay không có giá trị.
func (h *healthLab) waitColumn(t *testing.T, name string, set bool) {
	t.Helper()
	eventually(t, func() bool { return h.column(t, name).Valid == set }, "cột "+name)
}

// alerts đếm cảnh báo "không gửi được email" đã xếp vào hàng phát.
func (h *healthLab) alerts(t *testing.T) int {
	t.Helper()
	var n int
	require.NoError(t, h.admin.QueryRowContext(context.Background(),
		"SELECT count(*) FROM alert_outbox WHERE kind = 'integration.smtp_unreachable' AND connection = 'smtp'").Scan(&n))
	return n
}

// waitAlerts chờ đúng want cảnh báo đã xếp.
func (h *healthLab) waitAlerts(t *testing.T, want int) {
	t.Helper()
	eventually(t, func() bool { return h.alerts(t) >= want }, "cảnh báo hệ thống được xếp")
	require.Equal(t, want, h.alerts(t))
}

// queue ghi một thư đang chờ của một quy tắc, như DeliverEmailMatches sẽ ghi (mục 22.1), đến
// hạn ngay. Cặp (quy tắc, người nhận) rảnh, chưa lần nào hỏng.
func (l *lab) queue(t *testing.T, at time.Time) {
	t.Helper()
	rule := uuid.New()
	_, err := l.admin.ExecContext(t.Context(),
		"INSERT INTO email_rule (rule_id, name, recipients, digest_minutes) VALUES ($1, 'Kho', ARRAY['truc@corp.test'], 5)", rule)
	require.NoError(t, err)
	_, err = l.admin.ExecContext(t.Context(),
		"INSERT INTO email_pair (rule_id, address, notice) VALUES ($1, 'truc@corp.test', false)", rule)
	require.NoError(t, err)
	_, err = l.admin.ExecContext(t.Context(), `INSERT INTO email_item (rule_id, rule_name, subject_id, address, severity_id,
			detection_name, state, created_at, due_at, expires_at)
		VALUES ($1, 'Kho', decode(repeat('ab', 32), 'hex'), 'truc@corp.test', 5, 'luat', 'pending', $2, $2,
			$2::timestamptz + interval '24 hours')`, rule, at)
	require.NoError(t, err)
}

// Máy chủ thư ngừng 14 phút thì chưa báo, 16 phút thì đúng một cảnh báo, dù không có thư nào
// chờ: nhờ thăm dò (Q19).
func TestSmtpDownPastFifteenMinutesRaisesOneAlert(t *testing.T) {
	t.Parallel()
	h := newHealthLab(t, 20*time.Millisecond, nil)
	h.server.Stop()
	h.enable(t, 0)
	h.waitColumn(t, "link_failing_since", true)
	eventually(t, func() bool {
		return h.smtpStatus().GetState() == integrationv1.ConnectionState_CONNECTION_STATE_RECONNECTING
	}, "trang ghi không gửi được")
	status := h.smtpStatus()
	require.Equal(t, contract.CodeConnectFailed, status.GetLastErrorCode())
	require.NotNil(t, status.GetFailingSince())

	h.advance(t, 14*time.Minute)
	require.Zero(t, h.alerts(t), "chưa đủ 15 phút")
	h.advance(t, 2*time.Minute)
	h.waitAlerts(t, 1)
	h.advance(t, time.Hour)
	require.Equal(t, 1, h.alerts(t), "một đợt hỏng, một cảnh báo")
}

// Lượt thăm dò nối, đăng nhập, gửi MAIL FROM rồi huỷ: không người nhận, không thư, và trang
// ghi đang gửi được.
func TestSmtpProbeLogsInWithoutSendingMail(t *testing.T) {
	t.Parallel()
	h := newHealthLab(t, 20*time.Millisecond, nil)
	h.enable(t, 0)
	eventually(t, func() bool { return h.server.Received("RSET") }, "một lượt thăm dò")
	require.True(t, h.server.Received("AUTH PLAIN "))
	require.True(t, h.server.Received("MAIL FROM:<edr-server@corp.test>"))
	require.False(t, h.server.Received("RCPT"))
	require.Empty(t, h.server.Messages())
	h.advance(t, time.Second)
	require.Equal(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED, h.smtpStatus().GetState())
	require.Nil(t, h.smtpStatus().GetFailingSince())
	require.False(t, h.smtpStatus().GetStale())
	sessions := h.server.Sessions()

	h.advance(t, 4*time.Minute)
	require.Equal(t, sessions, h.server.Sessions(), "chưa tới nhịp thăm dò kế")
	h.advance(t, 2*time.Minute)
	eventually(t, func() bool { return h.server.Sessions() > sessions }, "thăm dò lại sau 5 phút")
}

// Lưu cấu hình thì thăm dò ngay, không chờ nhịp.
func TestSavingSmtpProbesAtOnce(t *testing.T) {
	t.Parallel()
	h := newHealthLab(t, time.Hour, nil)
	require.Zero(t, h.server.Sessions())
	h.enable(t, 0)
	eventually(t, func() bool { return h.server.Received("RSET") }, "thăm dò ngay sau khi lưu")
}

// Khoẻ lại phải liền 5 phút thì đợt hỏng sau mới được báo.
func TestSmtpAlertsAgainOnlyAfterFiveHealthyMinutes(t *testing.T) {
	t.Parallel()
	h := newHealthLab(t, 20*time.Millisecond, func(c *smtptest.Config) { c.Drop = smtptest.Greeting })
	h.enable(t, 0)
	h.waitColumn(t, "link_failing_since", true)
	h.advance(t, 16*time.Minute)
	h.waitAlerts(t, 1)

	h.server.Change(func(c *smtptest.Config) { c.Drop = "" })
	h.advance(t, 6*time.Minute) // Tới nhịp thăm dò: lượt này được.
	h.waitColumn(t, "link_failing_since", false)
	// Thăm dò và theo dõi là hai vòng riêng: chờ vòng theo dõi ghi mốc khoẻ rồi mới đẩy đồng hồ,
	// không thì 5 phút khoẻ tính từ sau lượt đẩy và đợt hỏng sau không được báo.
	h.waitColumn(t, "healthy_since", true)
	h.advance(t, 6*time.Minute) // Khoẻ liền hơn 5 phút.

	h.server.Change(func(c *smtptest.Config) { c.Drop = smtptest.Greeting })
	h.advance(t, 6*time.Minute)
	h.waitColumn(t, "link_failing_since", true)
	h.advance(t, 16*time.Minute)
	h.waitAlerts(t, 2)
}

// Lưu cấu hình xoá mốc hỏng của cấu hình cũ: sửa đúng ở phút thứ 10 thì không có cảnh báo,
// và tắt rồi bật không bị báo hỏng oan.
func TestSavingSmtpRestartsTheFailureClock(t *testing.T) {
	t.Parallel()
	h := newHealthLab(t, 20*time.Millisecond, func(c *smtptest.Config) { c.Drop = smtptest.Greeting })
	version := h.enable(t, 0)
	h.waitColumn(t, "link_failing_since", true)
	h.advance(t, 10*time.Minute)

	h.server.Change(func(c *smtptest.Config) { c.Drop = "" })
	h.enable(t, version)
	h.waitColumn(t, "failing_since", false)
	h.advance(t, 10*time.Minute)
	require.Zero(t, h.alerts(t))
}

// SMTP đang tắt mà có thư chờ quá 15 phút thì cũng báo (Đ21); tắt không có thư chờ thì không.
func TestDisabledSmtpAlertsOnlyWhenMailWaits(t *testing.T) {
	t.Parallel()
	h := newHealthLab(t, 20*time.Millisecond, nil)
	h.save(h.config(0))
	h.advance(t, time.Hour)
	require.Zero(t, h.alerts(t))

	h.queue(t, h.clock.now())
	h.advance(t, 14*time.Minute)
	require.Zero(t, h.alerts(t))
	require.EqualValues(t, 1, h.smtpStatus().GetWaitingEmails())
	require.NotNil(t, h.smtpStatus().GetOldestWaitingAt())
	require.Equal(t, integrationv1.ConnectionState_CONNECTION_STATE_DISABLED, h.smtpStatus().GetState())
	h.advance(t, 2*time.Minute)
	h.waitAlerts(t, 1)
	require.Zero(t, h.server.Sessions(), "đang tắt thì không thăm dò")
}

// Thư đến lượt mà không ai thử là luồng gửi kẹt, dù thăm dò vẫn tốt.
func TestStuckQueueAlertsEvenWhenTheProbeSucceeds(t *testing.T) {
	t.Parallel()
	h := newHealthLab(t, 20*time.Millisecond, nil)
	h.enable(t, 0)
	eventually(t, func() bool { return h.server.Received("RSET") }, "thăm dò tốt")
	h.queue(t, h.clock.now())
	h.advance(t, 14*time.Minute)
	require.Zero(t, h.alerts(t))
	h.advance(t, 3*time.Minute)
	h.waitAlerts(t, 1)
	require.False(t, h.column(t, "link_failing_since").Valid)
}

// Đồng hồ chỉnh lùi: mốc hỏng ở tương lai kéo về bây giờ, cảnh báo vẫn tới sau 15 phút.
func TestSmtpClockGoingBackwardsStillAlerts(t *testing.T) {
	t.Parallel()
	h := newHealthLab(t, 20*time.Millisecond, func(c *smtptest.Config) { c.Drop = smtptest.Greeting })
	h.enable(t, 0)
	h.waitColumn(t, "link_failing_since", true)
	h.clock.advance(-time.Hour)
	eventually(t, func() bool { return !h.column(t, "link_failing_since").Time.After(h.clock.now()) }, "mốc kéo về bây giờ")
	h.advance(t, 14*time.Minute)
	require.Zero(t, h.alerts(t))
	h.advance(t, 2*time.Minute)
	h.waitAlerts(t, 1)
}

// Mất tệp khoá thì thăm dò ghi SECRET_UNREADABLE và đợt hỏng được báo như mọi đợt.
func TestUnreadableSmtpPasswordIsAFailure(t *testing.T) {
	t.Parallel()
	h := newHealthLab(t, 20*time.Millisecond, nil)
	h.save(h.config(0))
	key := filepath.Join(h.keyDir, "v1")
	require.NoError(t, os.Rename(key, key+".bak"))
	request := h.config(1)
	request.Password, request.Enabled = nil, true
	h.save(request)

	h.waitColumn(t, "link_failing_since", true)
	require.Equal(t, contract.CodeSecretUnreadable, h.smtpStatus().GetLastErrorCode())
	require.Zero(t, h.server.Sessions())
	h.advance(t, 16*time.Minute)
	h.waitAlerts(t, 1)
}

// Trang đếm thư đang chờ theo cặp và thư không gửi được trong 24 giờ.
func TestSmtpOverviewCountsMail(t *testing.T) {
	t.Parallel()
	s := newSMTPLab(t, nil)
	s.queue(t, time.Now().Add(-time.Hour))
	s.queue(t, time.Now())
	rule := uuid.New()
	_, err := s.admin.ExecContext(t.Context(),
		"INSERT INTO email_rule (rule_id, name, recipients, digest_minutes) VALUES ($1, 'Kho', ARRAY['truc@corp.test'], 5)", rule)
	require.NoError(t, err)
	// Hai cảnh báo trong cùng một thư hỏng 1 giờ trước tính là một thư; thư hỏng 25 giờ trước không tính.
	recent, old := time.Now().Add(-time.Hour), time.Now().Add(-25*time.Hour)
	for i, finished := range []time.Time{recent, recent, old} {
		sent := uuid.NewSHA1(rule, []byte(finished.String())) // Cùng lượt đóng thì cùng send_id.
		_, err = s.admin.ExecContext(t.Context(), `INSERT INTO email_item (rule_id, rule_name, subject_id, address, severity_id,
				detection_name, state, created_at, due_at, expires_at, send_id, finished_at, error_code)
			VALUES ($1, 'Kho', decode(repeat($2, 32), 'hex'), 'truc@corp.test', 5, 'luat', 'failed', $3, $3, $3, $4,
				date_trunc('hour', $3::timestamptz), 'EXPIRED')`, rule, []string{"01", "02", "03"}[i], finished, sent)
		require.NoError(t, err)
	}
	status := s.smtpStatus()
	require.Equal(t, integrationv1.ConnectionState_CONNECTION_STATE_NOT_CONFIGURED, status.GetState())
	require.EqualValues(t, 2, status.GetWaitingEmails())
	require.WithinDuration(t, time.Now().Add(-time.Hour), status.GetOldestWaitingAt().AsTime(), time.Minute)
	require.EqualValues(t, 1, status.GetFailed_24H())
}

// Cảnh báo đã xếp đi lên topic như cảnh báo hệ thống của SIEM: đúng tên, mức và không nêu địa
// chỉ máy chủ.
func TestSmtpAlertReachesTheTopic(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	_, err := s.admin.ExecContext(t.Context(), `INSERT INTO alert_outbox (id, kind, connection, occurred_at)
		VALUES ($1, 'integration.smtp_unreachable', 'smtp', now())`, uuid.New())
	require.NoError(t, err)
	alert := s.waitForSystemAlerts(t, smtpRule, 1)[0]
	require.Equal(t, "Không gửi được email", alert.Title)
	require.Equal(t, alertcontract.SeverityMedium, alert.Severity)
	require.Equal(t, 50, alert.RiskScore)
	require.Equal(t, []string{"edr.integration"}, alert.EntityFields)
	require.Equal(t, "smtp", alert.EntityValue)
}

// Vòng theo dõi ngừng ghi nhịp thì tình trạng cũ, và phản hồi mang giờ của số liệu để trang nói "tính tới lúc
// nào". Chưa khai thì không có số liệu nên không có giờ.
func TestSmtpStatusGoesStaleWithTheTimeOfItsNumbers(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSMTPLab(t, nil, func(o *integrationservice.ServerOptions) { o.Now = clock.now }) // Không chạy vòng theo dõi.
	require.Nil(t, s.smtpStatus().GetUpdatedAt())
	s.save(s.config(0))
	clock.advance(2 * time.Minute) // Quá staleAfter (1 phút) kể từ nhịp cuối.
	status := s.smtpStatus()
	require.True(t, status.GetStale())
	require.NotNil(t, status.GetUpdatedAt())
}

// Lượt thăm dò máy chủ cũ xong sau khi Administrator đã lưu máy chủ mới thì không được ghi: kết quả đó nói về
// đích cũ, ghi vào là máy chủ mới bị coi là hỏng.
func TestProbeOfAReplacedSmtpServerIsIgnored(t *testing.T) {
	t.Parallel()
	s := newSMTPLab(t, nil) // Không chạy vòng thăm dò: test tự ghi kết quả.
	old := s.save(s.config(0))
	current := s.save(s.config(old))
	store := integrationservice.NewStore(s.runtime, audit.New(integrationservice.Name, slog.New(slog.DiscardHandler), prometheus.NewRegistry()))
	failing := func() bool {
		var at sql.NullTime
		require.NoError(t, s.admin.QueryRowContext(t.Context(), "SELECT link_failing_since FROM smtp_status").Scan(&at))
		return at.Valid
	}
	require.NoError(t, store.MarkSmtpProbe(t.Context(), old, contract.CodeConnectFailed, time.Now()))
	require.False(t, failing(), "kết quả của bản cũ")
	require.NoError(t, store.MarkSmtpProbe(t.Context(), current, contract.CodeConnectFailed, time.Now()))
	require.True(t, failing(), "kết quả của bản đang lưu")
	require.NoError(t, store.MarkSmtpProbe(t.Context(), old, "", time.Now()))
	require.True(t, failing(), "lượt tốt của bản cũ không xoá mốc hỏng của bản mới")
}

// Máy chủ thư được thăm dò 5 phút một lần (06.22 mục 24): lượt kế chỉ giành được khi đã đủ
// 5 phút, và đồng hồ bị chỉnh lùi quá 5 phút không làm việc thăm dò dừng.
func TestSmtpProbeTurnComesEveryFiveMinutes(t *testing.T) {
	t.Parallel()
	s := newSMTPLab(t, nil) // Không chạy vòng thăm dò: test tự giành lượt.
	s.save(s.config(0))     // Lưu tạo dòng smtp_status chưa thăm dò lần nào.
	store := integrationservice.NewStore(s.runtime, audit.New(integrationservice.Name, slog.New(slog.DiscardHandler), prometheus.NewRegistry()))
	start := time.Now().Truncate(time.Microsecond) // PostgreSQL giữ tới micro giây.
	claim := func(after time.Duration) bool {
		claimed, err := store.ClaimSmtpProbe(t.Context(), start.Add(after))
		require.NoError(t, err)
		return claimed
	}
	require.True(t, claim(0), "chưa thăm dò lần nào")
	require.False(t, claim(5*time.Minute-time.Second), "chưa đủ 5 phút")
	require.True(t, claim(5*time.Minute), "đủ 5 phút")
	require.False(t, claim(time.Minute), "lùi chưa quá 5 phút")
	require.True(t, claim(-time.Hour), "đồng hồ bị chỉnh lùi")
}
