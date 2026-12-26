package integration

import (
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Tin gỡ Agent đi qua consumer agent.scan (LLD 9.7 mục 5), với Redpanda và PostgreSQL thật.

// uninstallReportLab là lab mã gỡ có consumer agent.scan đang chạy trên broker riêng.
type uninstallReportLab struct {
	*uninstallLab
	reports *fileReportLab
}

// startUninstallReportLab dựng lab với consumer ghi vào db; nil là pool dùng chung của các bài thử.
func startUninstallReportLab(t *testing.T, db *breakablePool) *uninstallReportLab {
	t.Helper()
	reports := startFileReportLab(t, db)
	return &uninstallReportLab{uninstallLab: uninstallLabOn(t, reports.quarantineLab), reports: reports}
}

// uninstallItem dựng tin gỡ mà Agent xếp lúc at sau khi dùng một mã hết hạn lúc expires. expires zero là Agent không nói giờ.
func uninstallItem(at, expires time.Time) *scanv1.ScanItemV1 {
	event := &scanv1.UninstallEvent{CodeVersion: 1}
	if !expires.IsZero() {
		event.CodeExpiresAtUnixMs = expires.UnixMilli()
	}
	return &scanv1.ScanItemV1{EventTimeUnixMs: at.UnixMilli(), Body: &scanv1.ScanItemV1_UninstallEvent{UninstallEvent: event}}
}

// storedUninstall là hồ sơ một lần gỡ, đọc thẳng từ database.
type storedUninstall struct {
	Lifecycle, Verdict string
	CodeExpires        string   // Giờ RFC 3339 UTC, rỗng khi NULL.
	OpenCertificates   int      // Chứng chỉ chưa thu hồi.
	Alerts             []string // Loại cảnh báo gỡ đã xếp vào outbox.
}

// readUninstall đọc hồ sơ gỡ của bản cài agentID; Verdict rỗng khi chưa có tin nào được áp.
func readUninstall(t *testing.T, db *sql.DB, agentID string) storedUninstall {
	t.Helper()
	var out storedUninstall
	var expires sql.NullTime
	var alerts string
	require.NoError(t, db.QueryRowContext(t.Context(), `
		SELECT a.lifecycle, COALESCE(u.verdict, ''), u.code_expires_at,
		       (SELECT count(*) FROM agent_certificate c WHERE c.agent_id = a.agent_id AND c.revoked_at IS NULL),
		       (SELECT COALESCE(string_agg(kind, ' '), '') FROM agent_alert_outbox o WHERE o.agent_id = a.agent_id AND kind LIKE 'agent.uninstalled%')
		FROM agent a LEFT JOIN agent_uninstall u USING (agent_id) WHERE a.agent_id = $1`, agentID).
		Scan(&out.Lifecycle, &out.Verdict, &expires, &out.OpenCertificates, &alerts))
	if expires.Valid {
		out.CodeExpires = expires.Time.UTC().Format(time.RFC3339)
	}
	out.Alerts = strings.Fields(alerts)
	return out
}

// uninstallCount đọc số tin gỡ đã áp có kết luận verdict.
func uninstallCount(t *testing.T, registry *prometheus.Registry, verdict string) int {
	t.Helper()
	families, err := registry.Gather()
	require.NoError(t, err)
	for _, family := range families {
		if family.GetName() != "edr_agent_uninstall_reports_total" {
			continue
		}
		for _, metric := range family.GetMetric() {
			if metric.GetLabel()[0].GetValue() == verdict {
				return int(metric.GetCounter().GetValue())
			}
		}
	}
	t.Fatalf("thiếu số đo tin gỡ của kết luận %s", verdict)
	return 0
}

const (
	alertUninstalled = "agent.uninstalled"
	alertWithoutCode = "agent.uninstalled_without_code"
	alertUnverified  = "agent.uninstalled_unverified"
)

// TestUninstallReportVerdicts: server đối chiếu đúng mã vừa dùng (Đ7). Mã hết hạn, mã đã bị huỷ và mã server không biết đều là
// mức Cao, kể cả khi bản cài đang có một mã khác còn hạn (LLD 9.7 mục 5.3).
func TestUninstallReportVerdicts(t *testing.T) {
	t.Parallel()
	l := startUninstallReportLab(t, nil)
	other := l.readyAgent(t)
	foreign := l.issueCode(t, other, 5*time.Hour).GetRecord().GetExpiresAt().AsTime()
	now := time.Now().UTC().Truncate(time.Millisecond)
	issue := func(a *uninstallAgent, ttl time.Duration) time.Time {
		return l.issueCode(t, a, ttl).GetRecord().GetExpiresAt().AsTime()
	}
	type report struct{ received, expires time.Time }
	want := map[string]int{}
	for _, tt := range []struct {
		name    string
		prepare func(a *uninstallAgent) report
		verdict string
		alert   string
		noTime  bool // Giờ Agent khai vô lý nên không được lưu.
	}{
		{"mã còn hạn", func(a *uninstallAgent) report { return report{now, issue(a, time.Hour)} }, "valid", alertUninstalled, false},
		{"hết hạn 4 phút", func(a *uninstallAgent) report { e := issue(a, time.Hour); return report{e.Add(4 * time.Minute), e} }, "valid", alertUninstalled, false},
		{"hết hạn đúng 5 phút", func(a *uninstallAgent) report { e := issue(a, time.Hour); return report{e.Add(5 * time.Minute), e} }, "valid", alertUninstalled, false},
		{"hết hạn quá 5 phút một mili giây", func(a *uninstallAgent) report {
			e := issue(a, time.Hour)
			return report{e.Add(5*time.Minute + time.Millisecond), e}
		}, "expired", alertWithoutCode, false},
		{"hết hạn 6 phút", func(a *uninstallAgent) report { e := issue(a, time.Hour); return report{e.Add(6 * time.Minute), e} }, "expired", alertWithoutCode, false},
		{"mã cũ hết hạn khi có mã khác còn hạn", func(a *uninstallAgent) report {
			e := issue(a, time.Hour)
			issue(a, 24*time.Hour)
			return report{e.Add(4 * time.Hour), e}
		}, "expired", alertWithoutCode, false},
		{"mã server chưa từng cấp", func(a *uninstallAgent) report {
			issue(a, 24*time.Hour)
			return report{now, now.Truncate(time.Minute).Add(2 * time.Hour)}
		}, "unknown", alertWithoutCode, false},
		{"mã của bản cài khác", func(*uninstallAgent) report { return report{now, foreign} }, "unknown", alertWithoutCode, false},
		{"mã cấp trước lần Cấp lại", func(a *uninstallAgent) report { e := issue(a, time.Hour); l.mustRotate(t, a); return report{now, e} }, "voided", alertWithoutCode, false},
		{"mã cấp trong lúc chờ bí mật mới", func(a *uninstallAgent) report { l.mustRotate(t, a); return report{now, issue(a, time.Hour)} }, "valid", alertUninstalled, false},
		{"mã cấp trong lúc chờ rồi Cấp lại lần nữa", func(a *uninstallAgent) report {
			l.mustRotate(t, a)
			e := issue(a, time.Hour)
			l.mustRotate(t, a)
			return report{now, e}
		}, "voided", alertWithoutCode, false},
		{"không nói giờ", func(a *uninstallAgent) report { issue(a, time.Hour); return report{now, time.Time{}} }, "unknown", alertWithoutCode, true},
		{"giờ âm", func(*uninstallAgent) report { return report{now, time.Unix(-60, 0)} }, "unknown", alertWithoutCode, true},
		{"giờ lẻ phút", func(a *uninstallAgent) report { return report{now, issue(a, time.Hour).Add(time.Second)} }, "unknown", alertWithoutCode, true},
		{"giờ quá xa", func(*uninstallAgent) report {
			return report{now, now.Truncate(time.Minute).Add(7*24*time.Hour + 7*time.Minute)}
		}, "unknown", alertWithoutCode, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := l.readyAgent(t)
			r := tt.prepare(a)
			l.reports.events(t, a.id.AgentID, r.received, 1, uninstallItem(r.received, r.expires))
			l.reports.drain(t)
			expires := r.expires.UTC().Format(time.RFC3339)
			if tt.noTime {
				expires = ""
			}
			require.Equal(t, storedUninstall{Lifecycle: "uninstalled", Verdict: tt.verdict, CodeExpires: expires, Alerts: []string{tt.alert}},
				readUninstall(t, managementOwnerDB, a.id.AgentID))
			details := fmt.Sprintf(`{"verdict": "%s", "code_expires_at": "%s"}`, tt.verdict, expires)
			if tt.noTime {
				details = fmt.Sprintf(`{"verdict": "%s"}`, tt.verdict)
			}
			require.Contains(t, lifecycleAudits(t, managementOwnerDB, a.id.AgentID, a.id.AgentID),
				lifecycleAudit{Action: "agent.uninstall", Outcome: "success", Details: details})
			want[tt.verdict]++
			require.Equal(t, want[tt.verdict], uninstallCount(t, l.reports.registry, tt.verdict))
		})
	}
	require.Zero(t, commandMetric(t, l.reports.registry, "edr_agent_uninstall_unaudited_total", ""))
	require.Equal(t, "active", readUninstall(t, managementOwnerDB, other.id.AgentID).Lifecycle)
}

// TestUninstallReportEndsInstallation: tin gỡ kết thúc mọi việc còn dở của bản cài trong một giao dịch: lệnh quét và lệnh khôi
// phục đang chờ, yêu cầu cài lại chờ duyệt, bí mật chờ giao. Sau đó cài lại vào thẳng, không cần duyệt (LLD 9.7 mục 3.1, 5.2).
func TestUninstallReportEndsInstallation(t *testing.T) {
	t.Parallel()
	l := startUninstallReportLab(t, nil)
	a, now := l.readyAgent(t), time.Now()
	execOwner(t, `UPDATE agent SET supported_commands = '{1,2}' WHERE agent_id = $1`, a.id.AgentID)
	declareRestore(t, a.id.AgentID)
	hold(t, a.id.AgentID, "q-1", contentHash("q-1"))
	scan, restored := l.createScan(t, a.id.AgentID), l.restore(t, a.id.AgentID, "q-1")
	running := l.readyAgent(t)
	execOwner(t, `UPDATE agent SET supported_commands = '{1}' WHERE agent_id = $1`, running.id.AgentID)
	sent := l.openCommand(t, running.id.AgentID, "running")
	expires := l.issueCode(t, a, time.Hour).GetRecord().GetExpiresAt().AsTime()
	l.mustRotate(t, a)
	waiting := pendingEnrollInput(t, l.createToken(t, 1), a.record.machineGUID)
	_, err := l.enrollRaw(t, waiting)
	require.Equal(t, "APPROVAL_PENDING", rpcerr.Reason(err))

	l.reports.events(t, a.id.AgentID, now, 1, uninstallItem(now, expires))
	l.reports.events(t, running.id.AgentID, now, 1, uninstallItem(now, time.Time{}))
	l.reports.drain(t) // Consumer đi tiếp được sau tin của Máy có lệnh chờ.
	for _, commandID := range []string{scan, restored} {
		l.requireEnded(t, commandID, "pending", "agent_uninstalled")
	}
	l.requireEnded(t, sent, "running", "agent_uninstalled")
	require.Zero(t, countRows(t, managementOwnerDB, `SELECT count(*) FROM agent_secret_rotation WHERE agent_id = $1`, a.id.AgentID))

	// Mỗi lệnh Chờ gửi bị huỷ có một dòng, người thực hiện là chính Agent; bảng kiểm toán bắt buộc agent_id.
	audits := commandAudits(t, &am.AdminActor{UserId: a.id.AgentID})
	require.Len(t, audits, 2)
	for _, audit := range audits {
		require.Equal(t, "agent_command.cancel", audit.Action)
		require.JSONEq(t, fmt.Sprintf(`{"agent_id": "%s", "reason": "agent_uninstalled"}`, a.id.AgentID), audit.Details)
		require.Contains(t, []string{scan, restored}, audit.ObjectID)
	}
	require.Equal(t, 3, countRows(t, managementOwnerDB, `
		SELECT count(*) FROM audit_events WHERE actor_type = 'agent' AND agent_id = $1 AND action IN ('agent.uninstall', 'agent_command.cancel')
		AND request_id = (SELECT request_id FROM audit_events WHERE action = 'agent.uninstall' AND agent_id = $1)`, a.id.AgentID))

	_, err = l.enrollRaw(t, waiting)
	require.Equal(t, "APPROVAL_STALE", rpcerr.Reason(err))
	again, err := l.enrollRaw(t, pendingEnrollInput(t, l.createToken(t, 1), a.record.machineGUID))
	require.NoError(t, err, "Máy không còn Agent hiện hành nên cài lại vào thẳng")
	require.NotEqual(t, a.id.AgentID, again.GetAgentId())
}

// TestUninstallReportAppliedOnce: tin lặp hay phát lại không đổi gì; tin tới sau khi đã huỷ đăng ký vẫn đưa Máy sang Đã gỡ; tin
// của bản cài đã bị thay chỉ ghi giờ gỡ (LLD 9.7 mục 3.1, 11).
func TestUninstallReportAppliedOnce(t *testing.T) {
	t.Parallel()
	l := startUninstallReportLab(t, nil)
	now := time.Now().UTC().Truncate(time.Millisecond)

	repeated := l.readyAgent(t)
	expires := l.issueCode(t, repeated, time.Hour).GetRecord().GetExpiresAt().AsTime()
	first := storedUninstall{Lifecycle: "uninstalled", Verdict: "valid", CodeExpires: expires.Format(time.RFC3339), Alerts: []string{alertUninstalled}}
	l.reports.events(t, repeated.id.AgentID, now, 1, uninstallItem(now, expires), uninstallItem(now, time.Time{})) // Hai tin trong một lô: tin đầu được tính.
	l.reports.events(t, repeated.id.AgentID, now, 1, uninstallItem(now, expires))
	l.reports.events(t, repeated.id.AgentID, now.Add(3*time.Hour), 9, uninstallItem(now, expires)) // Lúc này mã đã hết hạn.
	l.reports.drain(t)
	require.Equal(t, first, readUninstall(t, managementOwnerDB, repeated.id.AgentID))
	require.Equal(t, 1, uninstallCount(t, l.reports.registry, "valid"))
	require.Zero(t, uninstallCount(t, l.reports.registry, "expired"))
	require.Equal(t, 1, countRows(t, managementOwnerDB, `SELECT count(*) FROM audit_events WHERE action = 'agent.uninstall' AND agent_id = $1`, repeated.id.AgentID))

	for ended, lifecycle := range map[string]string{"unenrolled": "uninstalled", "replaced": "replaced"} {
		a := l.readyAgent(t)
		expires := l.issueCode(t, a, time.Hour).GetRecord().GetExpiresAt().AsTime()
		endInstallation(t, a.id.AgentID, ended)
		l.reports.events(t, a.id.AgentID, now, 1, uninstallItem(now, expires))
		l.reports.drain(t)
		require.Equal(t, storedUninstall{Lifecycle: lifecycle, Verdict: "valid", CodeExpires: expires.Format(time.RFC3339), Alerts: []string{alertUninstalled}},
			readUninstall(t, managementOwnerDB, a.id.AgentID), ended)
	}
}

// TestUninstallReportSurvivesBadNeighbours: sự kiện cách ly hỏng cùng lô không kéo tin gỡ theo, và tin gỡ của bản cài database
// không biết được đếm rồi bỏ, không giữ partition (LLD 9.7 mục 5.2).
func TestUninstallReportSurvivesBadNeighbours(t *testing.T) {
	t.Parallel()
	l := startUninstallReportLab(t, nil)
	a, now := l.readyAgent(t), time.Now()
	expires := l.issueCode(t, a, time.Hour).GetRecord().GetExpiresAt().AsTime()
	name := "test_uninstall_" + a.id.AgentID[:8]
	execOwner(t, fmt.Sprintf(`ALTER TABLE agent_quarantine_item ADD CONSTRAINT %s CHECK (agent_id <> '%s' OR item_id <> 'hong') NOT VALID`, name, uuid.MustParse(a.id.AgentID)))
	t.Cleanup(func() {
		_, err := managementOwnerDB.Exec(`ALTER TABLE agent_quarantine_item DROP CONSTRAINT IF EXISTS ` + name)
		require.NoError(t, err)
	})
	l.reports.events(t, a.id.AgentID, now, 1, fileEvent(now, "hong", isolate), uninstallItem(now, expires))
	l.reports.events(t, uuid.NewString(), now, 1, uninstallItem(now, expires))
	l.reports.events(t, uuid.NewString(), now, 1, fileEvent(now, "a", isolate), uninstallItem(now, expires)) // Cả hai phần đều hỏng: lô chỉ bị đếm một lần.
	l.reports.drain(t)
	got := readUninstall(t, managementOwnerDB, a.id.AgentID)
	require.Equal(t, []string{"uninstalled", "valid"}, []string{got.Lifecycle, got.Verdict})
	require.Equal(t, []string{alertUninstalled}, got.Alerts)
	require.Equal(t, 3, commandMetric(t, l.reports.registry, skippedMetric, "invalid"))
	require.Equal(t, 2, l.reports.skippedBy(t, "rejected"))
	require.Zero(t, commandMetric(t, l.reports.registry, "edr_agent_command_consumer_retries_total", ""))
}

// TestUninstallReportWithoutAudit: kiểm toán hỏng thì tin gỡ của Máy có lệnh chờ vẫn được áp và vẫn có cảnh báo; Máy khác cùng
// partition không phải chờ (Đ12).
func TestUninstallReportWithoutAudit(t *testing.T) {
	t.Parallel()
	l := startUninstallReportLab(t, nil)
	for n, action := range []string{"agent.uninstall", "agent_command.cancel"} { // Hỏng ở dòng đầu, và ở dòng của lệnh.
		a, now := l.readyAgent(t), time.Now()
		execOwner(t, `UPDATE agent SET supported_commands = '{1}' WHERE agent_id = $1`, a.id.AgentID)
		commandID := l.createScan(t, a.id.AgentID)
		expires := l.issueCode(t, a, time.Hour).GetRecord().GetExpiresAt().AsTime()
		blockAgentAudit(t, managementOwnerDB, a.id.AgentID, action)
		l.reports.events(t, a.id.AgentID, now, 1, uninstallItem(now, expires))
		l.reports.drain(t)
		require.Equal(t, storedUninstall{Lifecycle: "uninstalled", Verdict: "valid", CodeExpires: expires.Format(time.RFC3339), Alerts: []string{alertUninstalled}},
			readUninstall(t, managementOwnerDB, a.id.AgentID))
		l.requireEnded(t, commandID, "pending", "agent_uninstalled")
		require.Zero(t, countRows(t, managementOwnerDB, `
			SELECT count(*) FROM audit_events WHERE agent_id = $1 AND action IN ('agent.uninstall', 'agent_command.cancel')`, a.id.AgentID), "bỏ trọn phần kiểm toán")
		require.Equal(t, n+1, commandMetric(t, l.reports.registry, "edr_agent_uninstall_unaudited_total", ""))
	}
	require.Equal(t, 2, uninstallCount(t, l.reports.registry, "valid"))
	require.Zero(t, commandMetric(t, l.reports.registry, "edr_agent_command_consumer_retries_total", ""))
}

// TestUninstallReportWaitsForDatabase: PostgreSQL dừng khi tin gỡ tới thì tin chờ, và khi chạy lại chỉ được áp một lần.
func TestUninstallReportWaitsForDatabase(t *testing.T) {
	t.Parallel()
	pool := openBreakablePool(t)
	l := startUninstallReportLab(t, pool)
	a, now := l.readyAgent(t), time.Now()
	expires := l.issueCode(t, a, time.Hour).GetRecord().GetExpiresAt().AsTime()
	l.reports.drain(t)
	pool.down.Store(true)
	l.reports.events(t, a.id.AgentID, now, 1, uninstallItem(now, expires))
	require.Eventually(t, func() bool {
		return commandMetric(t, l.reports.registry, "edr_agent_command_consumer_retries_total", "") >= 2
	}, 20*time.Second, 50*time.Millisecond)
	require.Equal(t, "active", readUninstall(t, managementOwnerDB, a.id.AgentID).Lifecycle)
	pool.down.Store(false)
	l.reports.drain(t)
	require.Equal(t, []string{alertUninstalled}, readUninstall(t, managementOwnerDB, a.id.AgentID).Alerts)
	require.Equal(t, 1, uninstallCount(t, l.reports.registry, "valid"))
}

// TestUninstallReportAfterRestore: database vừa khôi phục nên thiếu hồ sơ cấp mã thì là mức Trung bình, nhưng mã hết hạn và giờ
// vô lý vẫn là mức Cao; đọc lại đúng tin gỡ cũ thì ra cùng ID cảnh báo (LLD 9.7 mục 5.2, 5.3, Đ8). Database riêng, vì dấu
// khôi phục có hiệu lực với mọi bản cài.
func TestUninstallReportAfterRestore(t *testing.T) {
	t.Parallel()
	bus := startResultBus(t)
	createTopic(t, bus.broker, rawcontract.ScanTopic)
	now := time.Now().UTC().Truncate(time.Millisecond)
	l := startSweepLab(t, now)
	agents := make([]string, 5)
	for i := range agents {
		command := l.insert(now, sweptCommand{state: "succeeded", created: -time.Hour, expires: time.Hour, activity: -time.Hour, received: -time.Hour})
		require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT agent_id FROM agent_command WHERE command_id = $1`, command).Scan(&agents[i]))
	}
	expires := now.Truncate(time.Minute).Add(2 * time.Hour)
	mark := func(at time.Time) {
		t.Helper()
		_, err := l.super.ExecContext(t.Context(), `INSERT INTO agent_restore_mark (restored_at) VALUES ($1)`, at)
		require.NoError(t, err)
	}
	runScanConsumer(t, l.runtime, bus.broker, prometheus.NewRegistry(), slog.New(slog.DiscardHandler))
	report := func(agentID string, received, expires time.Time, verdict, alert string) {
		t.Helper()
		bus.sendScans(t, agentID, received, 1, uninstallItem(received, expires))
		require.Eventually(t, func() bool { return readUninstall(t, l.super, agentID).Verdict != "" }, 20*time.Second, 20*time.Millisecond)
		got := readUninstall(t, l.super, agentID)
		require.Equal(t, []string{verdict, alert}, []string{got.Verdict, strings.Join(got.Alerts, " ")})
	}

	mark(expires.Add(-7*24*time.Hour - time.Minute - time.Millisecond)) // Mã nào cấp trước lần khôi phục này cũng đã hết hạn.
	report(agents[0], now, expires, "unknown", alertWithoutCode)
	mark(expires.Add(-7*24*time.Hour - time.Minute))
	report(agents[1], now, expires, "unverified", alertUnverified)
	report(agents[2], expires.Add(6*time.Minute), expires, "expired", alertWithoutCode)
	report(agents[3], now, now.Truncate(time.Minute).Add(7*24*time.Hour+7*time.Minute), "unknown", alertWithoutCode)
	_, err := l.super.ExecContext(t.Context(), `
		INSERT INTO agent_uninstall_code (code_id, agent_id, issued_at, expires_at, secret_version, reason, issued_by, issued_by_name)
		VALUES (gen_random_uuid(), $1, $2, $3, 1, 'x', gen_random_uuid(), 'lan')`, agents[4], now, expires)
	require.NoError(t, err)
	report(agents[4], now, expires, "valid", alertUninstalled)

	occurrence := func(agentID string) (id string) {
		t.Helper()
		require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT occurrence_id || ' ' || occurred_at FROM agent_alert_outbox WHERE agent_id = $1`, agentID).Scan(&id))
		return id
	}
	before := occurrence(agents[1])
	require.NotEqual(t, before, occurrence(agents[4]), "mỗi bản cài một ID")
	for _, query := range []string{ // Bản sao lưu từ trước lúc gỡ.
		`DELETE FROM agent_uninstall WHERE agent_id = $1`, `DELETE FROM agent_alert_outbox WHERE agent_id = $1`, `UPDATE agent SET lifecycle = 'active' WHERE agent_id = $1`,
	} {
		_, err := l.super.ExecContext(t.Context(), query, agents[1])
		require.NoError(t, err)
	}
	report(agents[1], now, expires, "unverified", alertUnverified)
	require.Equal(t, before, occurrence(agents[1]), "Alert Management loại trùng theo ID này")
}

// TestSecretRotationsWaitingMetric: chỉ Agent đang online mà chưa nhận xong bí mật mới sau 5 phút mới được đếm. Database riêng,
// vì số đo đếm cả database.
func TestSecretRotationsWaitingMetric(t *testing.T) {
	t.Parallel()
	now := time.Now()
	l := startSweepLab(t, now)
	registry := prometheus.NewRegistry()
	metrics, err := agentmanagement.NewUninstallMetrics(registry)
	require.NoError(t, err)
	counter := agentmanagement.NewSecretRotationCounter(l.runtime, time.Now, slog.New(slog.DiscardHandler), metrics)
	waiting := func() float64 {
		t.Helper()
		require.NoError(t, counter.Count(t.Context()))
		families, err := registry.Gather()
		require.NoError(t, err)
		for _, family := range families {
			if family.GetName() == "edr_agent_secret_rotations_waiting" {
				return family.GetMetric()[0].GetGauge().GetValue()
			}
		}
		t.Fatal("thiếu số đo")
		return 0
	}
	// agent dựng một bản cài có bí mật chờ từ requested trước, mở phiên từ opened trước và được thấy lần cuối seen trước.
	agent := func(requested, opened, seen time.Duration) {
		t.Helper()
		command := l.insert(now, sweptCommand{state: "succeeded", created: -time.Hour, expires: time.Hour, activity: -time.Hour, received: -time.Hour})
		for _, step := range []struct {
			query string
			args  []any
		}{
			{`WITH cert AS (
				INSERT INTO agent_certificate (serial_hex, agent_id, not_before, not_after)
				SELECT 'a' || replace(command_id::text, '-', ''), agent_id, now() - interval '1 day', now() + interval '1 day' FROM agent_command WHERE command_id = $1 RETURNING *)
			  INSERT INTO agent_session (session_id, agent_id, certificate_serial_hex, gateway_service, gateway_instance_id, opened_at, last_seen_at)
			  SELECT gen_random_uuid(), agent_id, serial_hex, 'agent-gateway', 'g', now() - make_interval(secs => $2), now() - make_interval(secs => $3) FROM cert`,
				[]any{command, opened.Seconds(), seen.Seconds()}},
			{`INSERT INTO agent_secret_rotation (agent_id, secret_version, secret_enc, key_version, reason, requested_at, requested_by, requested_by_name)
			  SELECT agent_id, 2, '', 'v', 'x', now() - make_interval(secs => $2), gen_random_uuid(), 'lan' FROM agent_command WHERE command_id = $1`,
				[]any{command, requested.Seconds()}},
		} {
			_, err := l.super.ExecContext(t.Context(), step.query, step.args...)
			require.NoError(t, err)
		}
	}
	require.Zero(t, waiting())
	agent(4*time.Minute, time.Hour, 0)               // Vừa bấm.
	agent(72*time.Hour, 4*time.Minute, 0)            // Máy tắt ba ngày, vừa bật.
	agent(72*time.Hour, 80*time.Hour, 5*time.Minute) // Đang offline.
	require.Zero(t, waiting())
	agent(6*time.Minute, time.Hour, 0)
	require.InDelta(t, 1, waiting(), 0)
}
