package integration

import (
	"database/sql"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/agentcommandcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// sweepLab chạy bộ dọn lệnh trên một database riêng. Bộ dọn xét mọi lệnh trong
// database, nên chạy nó với đồng hồ chỉnh tới tương lai trên database dùng chung
// sẽ kết thúc lệnh của các bài thử khác.
type sweepLab struct {
	t       *testing.T
	name    string  // Tên database riêng.
	super   *sql.DB // Quyền superuser, chỉ để dựng dữ liệu và đọc lại.
	runtime *sql.DB // Kết nối của "dịch vụ" Agent Management.
	sweeper *agentmanagement.CommandSweeper
	metrics *prometheus.Registry
	at      time.Time // Giờ của đồng hồ Agent Management.
}

// startSweepLab dựng database đã migration và bộ dọn vừa khởi động lúc at.
func startSweepLab(t *testing.T, at time.Time) *sweepLab {
	t.Helper()
	server, err := postgres.Open(t.Context(), engineDSN(t, "postgres", "postgres"))
	require.NoError(t, err)
	defer func() { _ = server.Close() }()
	name := "sweep_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = server.ExecContext(t.Context(), "CREATE DATABASE "+name+" OWNER agent_management_migration")
	require.NoError(t, err)
	open := func(role string) *sql.DB {
		db, err := postgres.Open(t.Context(), engineDSN(t, name, role))
		require.NoError(t, err)
		t.Cleanup(func() { _ = db.Close() })
		return db
	}
	super := open("postgres")
	_, err = super.ExecContext(t.Context(), "GRANT USAGE ON SCHEMA public TO agent_management_runtime, agent_management_restore")
	require.NoError(t, err)
	require.NoError(t, agentmanagement.Migrate(t.Context(), open("agent_management_migration")))

	l := &sweepLab{t: t, name: name, super: super, runtime: open("agent_management_runtime"), metrics: prometheus.NewRegistry(), at: at}
	metrics, err := agentmanagement.NewCommandMetrics(l.metrics)
	require.NoError(t, err)
	now := func() time.Time { return l.at }
	results, err := agentmanagement.NewCommandResultConsumer(l.runtime, agentmanagement.CommandConsumerOptions{
		Brokers: []string{"127.0.0.1:1"}, Topic: agentcommandcontract.ResultTopic, Group: agentcommandcontract.ResultGroup, // Không chạy, nên không nối tới đâu.
		LeaveTimeout: time.Second, Now: now, Log: slog.New(slog.DiscardHandler), Metrics: metrics,
	})
	require.NoError(t, err)
	l.sweeper = agentmanagement.NewCommandSweeper(l.runtime, now, slog.New(slog.DiscardHandler), metrics, results)
	return l
}

// sweptCommand là một lệnh dựng sẵn; các mốc là khoảng cách tới giờ quét, số âm
// là quá khứ.
type sweptCommand struct {
	state            string
	created, expires time.Duration
	activity         time.Duration // Lần gửi hoặc tin gần nhất.
	received         time.Duration // 0 là chưa có xác nhận.
	want             string        // Trạng thái sau lượt quét.
}

// insert ghi lệnh c cho một bản cài mới, tính các mốc từ at. Trả mã lệnh.
func (l *sweepLab) insert(at time.Time, c sweptCommand) string {
	l.t.Helper()
	id, agentID, machineID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	var receivedAt, endedAt any
	if c.received != 0 {
		receivedAt = at.Add(c.received)
	}
	if c.state == "succeeded" {
		endedAt = at.Add(c.activity)
	}
	tx, err := l.super.BeginTx(l.t.Context(), nil)
	require.NoError(l.t, err)
	defer func() { _ = tx.Rollback() }()
	for _, step := range []struct {
		query string
		args  []any
	}{
		{`SET LOCAL session_replication_role = replica`, nil}, // Bỏ khoá ngoại tới token: bài này không cần đăng ký.
		{`INSERT INTO machine VALUES ($1, $1::uuid::text, 'verified')`, []any{machineID}},
		{`INSERT INTO agent (agent_id, install_id, public_key_sha256, group_id, enrolled_with_token_id, machine_guid, hostname,
		                     os_version, agent_version, enroll_response, machine_id)
		  VALUES ($1, gen_random_uuid(), decode(repeat('00', 32), 'hex'), gen_random_uuid(), gen_random_uuid(), $2::uuid::text, 'KT', 'w', '1', '', $2)`,
			[]any{agentID, machineID}},
		{`INSERT INTO agent_command_batch (batch_id, created_by, created_at, request_sha256)
		  VALUES ($1, gen_random_uuid(), $2, decode(repeat('00', 32), 'hex'))`, []any{id, at.Add(c.created)}},
		{`INSERT INTO agent_command (command_id, batch_id, agent_id, kind, scan_mode, state, created_at, created_by, created_by_name,
		                             agent_online, expires_at, last_activity_at, received_at, ended_at)
		  VALUES ($1, $1, $2, 'scan', 'quick', $3, $4, gen_random_uuid(), 'lan', true, $5, $6, $7, $8)`,
			[]any{id, agentID, c.state, at.Add(c.created), at.Add(c.expires), at.Add(c.activity), receivedAt, endedAt}},
	} {
		_, err := tx.ExecContext(l.t.Context(), step.query, step.args...)
		require.NoError(l.t, err, step.query)
	}
	require.NoError(l.t, tx.Commit())
	return id
}

// state đọc trạng thái của lệnh; "đã xoá" khi không còn dòng.
func (l *sweepLab) state(id string) string {
	l.t.Helper()
	var state string
	err := l.super.QueryRowContext(l.t.Context(), `SELECT state FROM agent_command WHERE command_id = $1`, id).Scan(&state)
	if err == sql.ErrNoRows {
		return "đã xoá"
	}
	require.NoError(l.t, err)
	return state
}

// TestSweepEndsCommandsNobodyAnswers: từng quy tắc hạn, im lặng và trần 7 ngày của
// LLD 9.3 mục 5.3. Mở lại chưa đủ một giờ thì chỉ xét hạn, vì lúc service ngừng
// không phải lỗi của Agent.
func TestSweepEndsCommandsNobodyAnswers(t *testing.T) {
	t.Parallel()
	const h = time.Hour
	started := time.Now().UTC().Truncate(time.Microsecond)
	l := startSweepLab(t, started)
	cases := map[string]sweptCommand{
		"chờ gửi, còn hạn":                     {"pending", -2 * h, h, -2 * h, 0, "pending"},
		"chờ gửi, quá hạn":                     {"pending", -2 * h, -time.Second, -2 * h, 0, "expired"},
		"đã gửi, im 30 giờ, còn hạn":           {"sent", -31 * h, 100 * h, -30 * h, 0, "sent"},
		"đã gửi, im 30 giờ, quá hạn":           {"sent", -31 * h, -7 * h, -30 * h, 0, "unknown"},
		"đã gửi, im 2 giờ, quá hạn":            {"sent", -3 * h, -h, -2 * h, 0, "sent"},
		"đã nhận, im 25 giờ":                   {"received", -40 * h, -16 * h, -25 * h, -39 * h, "unknown"},
		"đang chạy, im 23 giờ":                 {"running", -40 * h, -16 * h, -23 * h, -39 * h, "running"},
		"quét 30 giờ, Agent vẫn báo đều":       {"running", -30 * h, -6 * h, -5 * h, -30 * h, "running"},
		"nhận 7 ngày trước, Agent vẫn báo đều": {"running", -170 * h, -146 * h, -h, -169 * h, "unknown"},
		"đã xong từ lâu":                       {"succeeded", -300 * h, -276 * h, -299 * h, -299 * h, "succeeded"},
	}
	sweepAt := started.Add(2 * h)
	ids := map[string]string{}
	for name, c := range cases {
		ids[name] = l.insert(sweepAt, c)
	}

	// Lệnh này đang chờ lần quét theo lịch thì Agent im: thành Không rõ kết quả thì trang không được còn ghi là
	// đang chờ.
	_, err := l.super.ExecContext(t.Context(), `UPDATE agent_command SET reason = 'waiting_scan' WHERE command_id = $1`, ids["đã nhận, im 25 giờ"])
	require.NoError(t, err)

	// Vừa mở lại 30 phút: giờ quét sớm hơn sweepAt nên chưa lệnh nào quá hạn, và
	// lệnh im lặng chưa bị kết luận.
	l.at = started.Add(h / 2)
	require.NoError(t, l.sweeper.Sweep(t.Context()))
	require.Equal(t, "received", l.state(ids["đã nhận, im 25 giờ"]))

	l.at = sweepAt
	require.NoError(t, l.sweeper.Sweep(t.Context()))
	for name, c := range cases {
		require.Equal(t, c.want, l.state(ids[name]), name)
	}
	require.Zero(t, countRows(t, l.super, `SELECT count(*) FROM agent_command WHERE reason IS NOT NULL`), "lý do chờ bị xoá khi lệnh kết thúc")
	require.Equal(t, 1, commandStateMetric(t, l.metrics, "edr_agent_command_ended_total", "expired"))
	require.Equal(t, 3, commandStateMetric(t, l.metrics, "edr_agent_command_ended_total", "unknown"))
	require.Equal(t, 2, commandStateMetric(t, l.metrics, "edr_agent_command_open", "sent"))
	require.Equal(t, 2, commandStateMetric(t, l.metrics, "edr_agent_command_open", "running"))
}

// TestPurgeRemovesOnlyFinishedOldCommands: lệnh và đợt lệnh quá 365 ngày bị xoá;
// lệnh chưa kết thúc được giữ dù cũ hơn (Đ7).
func TestPurgeRemovesOnlyFinishedOldCommands(t *testing.T) {
	t.Parallel()
	const day = 24 * time.Hour
	now := time.Now().UTC().Truncate(time.Microsecond)
	l := startSweepLab(t, now)
	old := l.insert(now, sweptCommand{"succeeded", -366 * day, -365 * day, -365 * day, -365 * day, ""})
	recent := l.insert(now, sweptCommand{"succeeded", -364 * day, -363 * day, -363 * day, -363 * day, ""})
	open := l.insert(now, sweptCommand{"running", -400 * day, -399 * day, -h24(1), -399 * day, ""})
	require.NoError(t, l.sweeper.Purge(t.Context()))
	require.Equal(t, []string{"đã xoá", "succeeded", "running"}, []string{l.state(old), l.state(recent), l.state(open)})
	var batches int
	require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT count(*) FROM agent_command_batch`).Scan(&batches))
	require.Equal(t, 1, batches)
}

// h24 trả n ngày.
func h24(n int) time.Duration { return time.Duration(n) * 24 * time.Hour }

// commandStateMetric đọc giá trị số đo name của trạng thái state.
func commandStateMetric(t *testing.T, registry *prometheus.Registry, name, state string) int {
	t.Helper()
	families, err := registry.Gather()
	require.NoError(t, err)
	for _, family := range families {
		if family.GetName() != name {
			continue
		}
		for _, metric := range family.GetMetric() {
			if metric.GetLabel()[0].GetValue() == state {
				return int(metric.GetCounter().GetValue() + metric.GetGauge().GetValue())
			}
		}
	}
	t.Fatalf("không có số đo %s của trạng thái %s", name, state)
	return 0
}
