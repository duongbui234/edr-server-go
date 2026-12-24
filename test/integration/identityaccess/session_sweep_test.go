package identityaccess_test

import (
	"context"
	"encoding/base64"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	events "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	"github.com/duongbui234/edr-server-go/internal/identityaccess"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// newSweeper dựng một AuthServer thứ hai trên cùng database, đóng vai lượt dọn
// phiên chạy trong tiến trình Identity & Access (06.23 mục 8.8). Nó dùng role
// runtime như service thật; now là đồng hồ giả của ca thử.
func (c adminTestConsole) newSweeper(now func() time.Time) *identityaccess.AuthServer {
	recorder := audit.New(identityaccess.Name, slog.New(slog.DiscardHandler), prometheus.NewRegistry())
	return identityaccess.NewAuthServerWithClock(identityaccess.NewStore(c.runtime, recorder), adminTestOrigin, now)
}

// seedSessions chèn thẳng n phiên còn mở của tài khoản primary bằng quyền
// owner, để dựng nhiều phiên hơn giới hạn của Login. label phân biệt mã phiên
// giữa các lần gọi; idle và absolute là hai mốc hạn của mọi phiên trong lần đó.
func (c adminTestConsole) seedSessions(t *testing.T, label string, n int, idle, absolute time.Time) {
	t.Helper()
	_, err := c.owner.ExecContext(t.Context(), `
		INSERT INTO iam_sessions (token_digest, user_id, credential_version, csrf_token, ip, restricted,
			created_at, last_active_at, idle_deadline, absolute_deadline)
		SELECT sha256(convert_to($1 || g, 'UTF8')), u.id, u.credential_version,
			sha256(convert_to('csrf' || g, 'UTF8')), '127.0.0.1', false,
			$3::timestamptz - interval '1 hour', $3::timestamptz - interval '1 hour', $3, $4
		FROM iam_users AS u, generate_series(1, $2::int) AS g
		WHERE u.username = 'primary'
	`, label, n, idle, absolute)
	require.NoError(t, err)
}

// sessionEnds đếm phiên theo mã lý do kết thúc; phiên còn mở nằm ở khoá "".
func (c adminTestConsole) sessionEnds(t *testing.T) map[string]int {
	t.Helper()
	rows, err := c.owner.QueryContext(t.Context(),
		`SELECT coalesce(end_reason, ''), count(*) FROM iam_sessions GROUP BY 1`)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	out := map[string]int{}
	for rows.Next() {
		var reason string
		var n int
		require.NoError(t, rows.Scan(&reason, &n))
		out[reason] = n
	}
	require.NoError(t, rows.Err())
	return out
}

// expireRecords đếm bản ghi session.expire của lượt dọn hay của Check.
func (c adminTestConsole) expireRecords(t *testing.T) int {
	t.Helper()
	var n int
	require.NoError(t, c.owner.QueryRowContext(t.Context(),
		`SELECT count(*) FROM audit_events WHERE action = 'session.expire'`).Scan(&n))
	return n
}

// checkEvents gọi Check cho một tuyến GET bằng cookie của phiên, như Gateway
// làm với mọi yêu cầu đọc. Trả kết luận hoặc lỗi hệ thống của IAM.
func (c adminTestConsole) checkEvents(ctx context.Context, session adminTestSession) (*iam.CheckResponse, error) {
	token, err := base64.RawURLEncoding.DecodeString(session.cookie.Value)
	if err != nil {
		return nil, err
	}
	return c.rpc.Check(ctx, &iam.CheckRequest{Session: &iam.SessionRequest{
		SessionToken: token, Ip: "127.0.0.1", Method: "GET", RouteTemplate: events.EventsPath, RequestId: uuid.NewString(),
	}})
}

// TestSessionSweepClosesExpiredSessions: lượt dọn đóng mọi phiên quá hạn mà
// không cần ai dùng lại, mỗi giao dịch tối đa 100 phiên, lý do chọn như Check
// (hạn tuyệt đối trước), mỗi phiên đúng một session.expire của hệ thống.
func TestSessionSweepClosesExpiredSessions(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	c := startAdminTestConsole(t)
	past, future := now.Add(-time.Minute), now.Add(time.Hour)
	c.seedSessions(t, "idle-", 150, past, future)  // Quá hạn không hoạt động.
	c.seedSessions(t, "absolute-", 1, past, past)  // Cả hai hạn đã qua: tính là hạn tuyệt đối.
	c.seedSessions(t, "boundary-", 1, now, future) // Đúng mốc hạn cũng là hết hạn, như Check.
	c.seedSessions(t, "live-", 1, future, future)  // Còn hạn, không được đụng.
	c.seedSessions(t, "ended-", 1, past, future)
	_, err := c.owner.ExecContext(t.Context(), `
		UPDATE iam_sessions SET ended_at = $1, end_reason = 'logout' WHERE token_digest = sha256(convert_to('ended-1', 'UTF8'))`, past)
	require.NoError(t, err)

	sweeper := c.newSweeper(func() time.Time { return now })
	require.NoError(t, sweeper.SweepSessions(t.Context()))
	require.Equal(t, map[string]int{"": 1, "idle_timeout": 151, "absolute_timeout": 1, "logout": 1}, c.sessionEnds(t))

	// Bản ghi: actor là hệ thống, đối tượng là tài khoản, lý do khớp hàng phiên.
	var idle, absolute, wrong int
	require.NoError(t, c.owner.QueryRowContext(t.Context(), `
		SELECT count(*) FILTER (WHERE a.operation_reason = 'idle_timeout'),
		       count(*) FILTER (WHERE a.operation_reason = 'absolute_timeout'),
		       count(*) FILTER (WHERE a.actor_type <> 'system' OR a.actor_id <> 'identity-access'
		           OR a.event_type <> 'session' OR a.object_type <> 'user' OR a.object_id <> u.id::text
		           OR a.outcome <> 'success' OR a.occurred_at <> $1)
		FROM audit_events AS a CROSS JOIN iam_users AS u
		WHERE a.action = 'session.expire' AND u.username = 'primary'
	`, now).Scan(&idle, &absolute, &wrong))
	require.Equal(t, []int{151, 1, 0}, []int{idle, absolute, wrong})

	// 152 phiên đi qua hai giao dịch; bản ghi cùng giao dịch mang cùng xmin.
	var largest, batches int
	require.NoError(t, c.owner.QueryRowContext(t.Context(), `
		SELECT max(n), count(*) FROM (
			SELECT count(*) AS n FROM audit_events WHERE action = 'session.expire' GROUP BY xmin::text
		) AS per_batch`).Scan(&largest, &batches))
	require.Equal(t, []int{100, 2}, []int{largest, batches})

	// Lượt sau không còn gì để đóng và không ghi thêm.
	require.NoError(t, sweeper.SweepSessions(t.Context()))
	require.Equal(t, 152, c.expireRecords(t))
}

// TestSessionSweepAndCheckRecordOnce: Check và lượt dọn gặp cùng một phiên hết
// hạn thì phiên chỉ được kết thúc và ghi một lần, và lượt dọn không chờ phiên
// đang bị giữ.
func TestSessionSweepAndCheckRecordOnce(t *testing.T) {
	start := time.Now().UTC().Truncate(time.Second)
	c := startAdminTestConsoleWithClock(t, func() time.Time { return start })
	// Ba phiên thật của cùng tài khoản; giới hạn mặc định là ba.
	sessions := []adminTestSession{
		c.login(t, "primary", "primary-password"),
		c.login(t, "primary", "primary-password"),
		c.login(t, "primary", "primary-password"),
	}
	// Lượt dọn chạy 31 phút sau: cả ba đã quá hạn idle mặc định 30 phút.
	sweeper := c.newSweeper(func() time.Time { return start.Add(31 * time.Minute) })

	// Ca 1: giao dịch khác đang giữ khoá đọc các hàng phiên, như Check GET đang
	// chạy. Lượt dọn bỏ qua chúng thay vì chờ, và không ghi gì.
	held, err := c.owner.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = held.Rollback() }()
	_, err = held.ExecContext(t.Context(), `SELECT 1 FROM iam_sessions FOR SHARE`)
	require.NoError(t, err)
	callCtx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	require.NoError(t, sweeper.SweepSessions(callCtx))
	require.Zero(t, c.expireRecords(t))
	require.NoError(t, held.Rollback())

	// Ca 2: đồng hồ của Check cũng phải quá hạn. Dời hạn trong database về quá
	// khứ rồi cho Check và lượt dọn chạy cùng lúc.
	_, err = c.owner.ExecContext(t.Context(),
		`UPDATE iam_sessions SET idle_deadline = last_active_at`)
	require.NoError(t, err)
	var wg sync.WaitGroup
	sweepErrs := make(chan error, 4)
	checks := make(chan error, 12)
	decisions := make(chan iam.CheckDecision, 12)
	for range 4 {
		wg.Go(func() { sweepErrs <- sweeper.SweepSessions(t.Context()) })
		for _, session := range sessions {
			wg.Go(func() {
				reply, err := c.checkEvents(t.Context(), session)
				checks <- err
				decisions <- reply.GetDecision()
			})
		}
	}
	wg.Wait()
	for range 4 {
		require.NoError(t, <-sweepErrs)
	}
	for range 12 {
		require.NoError(t, <-checks)
		require.Equal(t, iam.CheckDecision_CHECK_DECISION_SESSION_INVALID, <-decisions)
	}
	require.Equal(t, map[string]int{"idle_timeout": 3}, c.sessionEnds(t))
	require.Equal(t, 3, c.expireRecords(t))
}

// TestSessionSweepRollsBackWhenAuditFails: ghi kiểm toán lỗi thì lô rollback,
// phiên vẫn bị từ chối, và lượt sau làm lại.
func TestSessionSweepRollsBackWhenAuditFails(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	c := startAdminTestConsole(t)
	c.seedSessions(t, "idle-", 3, now.Add(-time.Minute), now.Add(time.Hour))
	sweeper := c.newSweeper(func() time.Time { return now })

	restore := c.breakAudit(t)
	require.Error(t, sweeper.SweepSessions(t.Context()))
	require.Equal(t, map[string]int{"": 3}, c.sessionEnds(t), "lô phải rollback cả ba")
	restore()

	require.NoError(t, sweeper.SweepSessions(t.Context()))
	require.Equal(t, map[string]int{"idle_timeout": 3}, c.sessionEnds(t))
	require.Equal(t, 3, c.expireRecords(t))
}

// TestRunSessionSweep: vòng nền dọn ngay khi khởi động, dọn lại ở mỗi nhịp, và
// dừng khi ctx bị huỷ, kể cả lúc một lô đang chờ database.
func TestRunSessionSweep(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	c := startAdminTestConsole(t)
	past, future := now.Add(-time.Minute), now.Add(time.Hour)
	c.seedSessions(t, "first-", 1, past, future)
	sweeper := c.newSweeper(func() time.Time { return now })

	// Kênh không đệm: một lần gửi xong nghĩa là vòng đã quay lại chờ nhịp, tức
	// lượt dọn trước đó đã xong. Nhờ vậy ca thử không cần chờ theo giờ thật.
	tick := make(chan time.Time)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		sweeper.RunSessionSweep(ctx, tick, slog.New(slog.DiscardHandler))
	}()
	tick <- now
	require.Equal(t, 1, c.expireRecords(t), "lượt đầu chạy ngay khi khởi động")
	tick <- now // Chờ lượt dọn của nhịp trước xong để phiên mới không lọt vào đó.

	c.seedSessions(t, "second-", 1, past, future)
	tick <- now
	tick <- now
	require.Equal(t, 2, c.expireRecords(t))

	// Khoá bảng audit để lô đang chạy bị chặn ở lần ghi, rồi huỷ ctx.
	held, err := c.owner.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = held.Rollback() }()
	_, err = held.ExecContext(t.Context(), `LOCK TABLE audit_events IN EXCLUSIVE MODE`)
	require.NoError(t, err)
	// Phiên được thêm sau khi khoá bảng audit, nên lô nào thấy nó cũng bị chặn.
	c.seedSessions(t, "third-", 1, past, future)
	tick <- now
	require.Eventually(t, func() bool {
		var waiting bool
		err := c.owner.QueryRowContext(t.Context(), `
			SELECT EXISTS (SELECT 1 FROM pg_stat_activity
				WHERE usename = 'identity_access_runtime' AND wait_event_type = 'Lock')`).Scan(&waiting)
		return err == nil && waiting
	}, 5*time.Second, 10*time.Millisecond, "lô phải đang chờ khoá bảng audit")
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("vòng dọn không dừng sau khi ctx bị huỷ")
	}
	require.NoError(t, held.Rollback())
	require.Equal(t, 1, c.sessionEnds(t)[""], "lô bị huỷ phải rollback")
}
