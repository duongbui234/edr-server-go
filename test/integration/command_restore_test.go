package integration

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
)

// restoredAudit là một dòng kiểm toán của người vận hành sau khôi phục.
type restoredAudit struct {
	Action, ObjectID, State, Reason string
}

// TestCommandRestored: người vận hành chọn giữ hay huỷ lệnh đang chờ sau khi khôi
// phục database (LLD 9.3 mục 10.3 bước 4). Mỗi lệnh có liên quan được in ra và có
// một dòng kiểm toán. Không song song vì đặt biến môi trường của tiến trình test.
func TestCommandRestored(t *testing.T) {
	commands := map[string]sweptCommand{
		"chờ gửi":          {state: "pending", created: -time.Hour, expires: 23 * time.Hour, activity: -time.Hour},
		"chờ gửi quá hạn":  {state: "pending", created: -3 * time.Hour, expires: -time.Hour, activity: -3 * time.Hour},
		"đã gửi":           {state: "sent", created: -time.Hour, expires: 23 * time.Hour, activity: -time.Hour},
		"đã gửi quá hạn":   {state: "sent", created: -3 * time.Hour, expires: -time.Hour, activity: -2 * time.Hour},
		"đang chạy":        {state: "running", created: -time.Hour, expires: 23 * time.Hour, activity: -time.Hour, received: -time.Hour},
		"đã xong từ trước": {state: "succeeded", created: -time.Hour, expires: 23 * time.Hour, activity: -time.Hour, received: -time.Hour},
	}
	for _, tc := range []struct {
		choice, action, reason string
		states                 map[string]string // Trạng thái sau lệnh CLI của các lệnh bị đổi hoặc được giữ.
	}{
		{"cancel", "agent_command.cancel", "database_restored", map[string]string{
			"chờ gửi": "cancelled", "chờ gửi quá hạn": "cancelled", "đã gửi": "unknown", "đã gửi quá hạn": "unknown"}},
		// Lệnh quá hạn không được gửi nữa nên không có gì để giữ; bộ dọn kết thúc nó như thường.
		{"keep", "agent_command.restore_keep", "", map[string]string{"chờ gửi": "pending", "đã gửi": "sent"}},
	} {
		t.Run(tc.choice, func(t *testing.T) {
			at := time.Now().UTC().Truncate(time.Second)
			l := startSweepLab(t, at)
			ids := map[string]string{}
			for name, c := range commands {
				ids[name] = l.insert(at, c)
			}
			t.Setenv("EDR_AGENT_MANAGEMENT_DATABASE_URL", engineDSN(t, l.name, "agent_management_runtime"))
			run := func(args ...string) (string, error) {
				var out strings.Builder
				err := agentmanagement.Command(t.Context(), append([]string{"command", "restored"}, args...), &out)
				return out.String(), err
			}

			// Dịch vụ còn chạy thì nó có thể đang gửi đúng các lệnh này.
			require.NoError(t, l.runtime.PingContext(t.Context()))
			_, err := run(tc.choice)
			require.ErrorContains(t, err, "agent_management_runtime")
			require.NoError(t, l.runtime.Close())
			require.Eventually(t, func() bool { // PostgreSQL đóng phiên sau khi kết nối ngắt một nhịp.
				var sessions int
				require.NoError(t, l.super.QueryRowContext(t.Context(),
					`SELECT count(*) FROM pg_stat_activity WHERE usename = 'agent_management_runtime' AND datname = current_database()`).Scan(&sessions))
				return sessions == 0
			}, 10*time.Second, 20*time.Millisecond)

			for _, args := range [][]string{{}, {"giu"}, {tc.choice, "them"}} {
				_, err := run(args...)
				require.ErrorContains(t, err, "keep|cancel", args)
			}
			out, err := run(tc.choice)
			require.NoError(t, err)
			lines := strings.Split(strings.TrimSpace(out), "\n")
			require.Len(t, lines, len(tc.states)+2, out) // Thêm dòng nhắc về khoá nâng cấp và dòng tổng.
			var want []restoredAudit
			for name, c := range commands {
				state, touched := tc.states[name]
				if !touched {
					require.Equal(t, c.state, l.state(ids[name]), name)
					require.NotContains(t, out, ids[name], name)
					continue
				}
				require.Equal(t, state, l.state(ids[name]), name)
				line := lineOf(lines, ids[name])
				require.Contains(t, line, `hostname="KT"`)
				require.Contains(t, line, `created_by="lan"`)
				require.Contains(t, line, "created_at="+at.Add(c.created).Format(time.RFC3339))
				require.Contains(t, line, "state="+state)
				want = append(want, restoredAudit{Action: tc.action, ObjectID: ids[name], State: state, Reason: tc.reason})
			}
			require.ElementsMatch(t, want, restoredAudits(t, l.super))
			require.Equal(t, 1, countRows(t, l.super, `SELECT count(*) FROM agent_restore_mark WHERE restored_at BETWEEN now() - interval '1 minute' AND now()`),
				"giữ hay huỷ lệnh đều phải để lại dấu khôi phục (LLD 9.7 mục 11)")

			if tc.choice == "cancel" {
				var reasons string
				require.NoError(t, l.super.QueryRowContext(t.Context(), `
					SELECT string_agg(DISTINCT state || ':' || COALESCE(cancel_reason, '-') || ':' || COALESCE(reason, '-'), ' ' ORDER BY state || ':' || COALESCE(cancel_reason, '-') || ':' || COALESCE(reason, '-'))
					FROM agent_command WHERE state IN ('cancelled', 'unknown') AND ended_at IS NOT NULL`).Scan(&reasons))
				require.Equal(t, "cancelled:database_restored:- unknown:-:database_restored", reasons)
				again, err := run("cancel") // Chạy lại sau lỗi giữa chừng của script: không còn gì để huỷ.
				require.NoError(t, err)
				require.Equal(t, restoredLockNotice+"command restored cancel commands=0\n", again)
			}
		})
	}
}

// restoredLockNotice là dòng "command restored" in trước dòng tổng, nhắc rằng việc nâng cấp Agent đang khoá.
const restoredLockNotice = "Việc nâng cấp Agent đang khoá: báo Administrator mở trang Gói cập nhật để xem lại và mở khoá.\n"

// TestCommandRestoredNeedsAudit: không ghi được kiểm toán thì không lệnh nào đổi và
// lệnh CLI báo lỗi, để script khôi phục dừng lại.
func TestCommandRestoredNeedsAudit(t *testing.T) {
	at := time.Now()
	l := startSweepLab(t, at)
	id := l.insert(at, sweptCommand{state: "pending", created: -time.Hour, expires: time.Hour, activity: -time.Hour})
	require.NoError(t, l.runtime.Close())
	_, err := l.super.ExecContext(t.Context(), `ALTER TABLE audit_events ADD CONSTRAINT test_audit CHECK (object_type <> 'agent_command') NOT VALID`)
	require.NoError(t, err)
	t.Setenv("EDR_AGENT_MANAGEMENT_DATABASE_URL", engineDSN(t, l.name, "agent_management_runtime"))
	var out strings.Builder
	require.Error(t, agentmanagement.Command(t.Context(), []string{"command", "restored", "cancel"}, &out))
	require.Empty(t, out.String(), "chưa đổi gì thì không được in như đã đổi")
	require.Equal(t, "pending", l.state(id))
	require.Zero(t, countRows(t, l.super, `SELECT count(*) FROM agent_restore_mark`))
}

// lineOf trả dòng nói về lệnh id, rỗng khi không có.
func lineOf(lines []string, id string) string {
	for _, line := range lines {
		if strings.Contains(line, "command_id="+id) {
			return line
		}
	}
	return ""
}

// restoredAudits đọc các dòng kiểm toán lệnh của người vận hành trong database db.
func restoredAudits(t *testing.T, db *sql.DB) []restoredAudit {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), `
		SELECT action, object_id, COALESCE(details->>'state', ''), COALESCE(details->>'reason', '') FROM audit_events
		WHERE object_type = 'agent_command' AND outcome = 'success' AND actor_type = 'operator' AND actor_id LIKE 'cli:%'`)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var out []restoredAudit
	for rows.Next() {
		var a restoredAudit
		require.NoError(t, rows.Scan(&a.Action, &a.ObjectID, &a.State, &a.Reason))
		out = append(out, a)
	}
	require.NoError(t, rows.Err())
	return out
}
