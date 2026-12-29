// Package detectionengine_test kiểm Detection engine trên kho thật (LLD 06.16
// mục 13). Phần đầu là sổ khớp trên PostgreSQL: không bỏ sót, không báo lặp, kể
// cả khi nhiều bản chạy cùng lúc và dừng giữa chừng.
//
// Cả gói dùng chung một container. Mỗi test có database riêng nên chạy song song
// được. Giờ hẹn được sửa thẳng trong kho thay vì chờ đồng hồ thật.
package detectionengine_test

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

const (
	password   = "test-only-password"   // Mật khẩu chung của mọi role trong container thử.
	templateDB = "edr_detection_engine" // Database do provision.sh tạo và migration dựng bảng. Mỗi test chép ra một bản.
)

var (
	pgContainer *tcpostgres.PostgresContainer
	pgAddress   url.URL // Địa chỉ PostgreSQL với tài khoản superuser, database postgres.
	serverDB    *sql.DB // Superuser trên database postgres: tạo database của test.
)

func TestMain(m *testing.M) { os.Exit(run(m)) }

// run dựng PostgreSQL rồi chạy test. Tách khỏi TestMain để defer dọn container
// chạy trước os.Exit. Trả 1 khi không dựng được.
func run(m *testing.M) int {
	err := startPostgres(context.Background())
	defer func() { _ = testcontainers.TerminateContainer(pgContainer) }()
	if err != nil {
		fmt.Fprintln(os.Stderr, "dựng môi trường test Detection engine (cần Docker):", err)
		return 1
	}
	return m.Run()
}

// startPostgres dựng PostgreSQL, cấp role bằng đúng provision.sh của Compose và
// chạy migration thật bằng role migration, để test quyền đúng như lab.
func startPostgres(ctx context.Context) error {
	const scripts = "../../../deploy/compose/postgres/"
	env := map[string]string{"PGPASSWORD": password}
	for _, service := range []string{"AGENT_MANAGEMENT", "AGENT_GATEWAY", "IDENTITY_ACCESS", "DLQ", "EVENT_SEARCH", "ALERT_MANAGEMENT", "DETECTION_ENGINE", "INTEGRATION_SERVICE", "UPDATE_SERVICE"} {
		env["EDR_"+service+"_DB_MIGRATION_PASSWORD"] = password
		env["EDR_"+service+"_DB_RUNTIME_PASSWORD"] = password
	}
	env["EDR_AGENT_MANAGEMENT_DB_RESTORE_PASSWORD"] = password
	var files []testcontainers.ContainerFile
	for _, name := range []string{"provision.sh", "service.sql", "restore-role.sql"} {
		files = append(files, testcontainers.ContainerFile{HostFilePath: scripts + name, ContainerFilePath: "/etc/edr/postgres/" + name, FileMode: 0o644})
	}
	var err error
	pgContainer, err = tcpostgres.Run(ctx, "postgres:16.16-alpine",
		tcpostgres.WithDatabase("postgres"), tcpostgres.WithUsername("postgres"), tcpostgres.WithPassword(password),
		testcontainers.WithEnv(env), testcontainers.WithFiles(files...),
		testcontainers.WithCmd("postgres", "-c", "max_connections=400", "-c", "fsync=off"), // fsync=off: dữ liệu test không cần sống qua mất điện.
		tcpostgres.BasicWaitStrategies())
	if err != nil {
		return fmt.Errorf("dựng PostgreSQL: %w", err)
	}
	code, output, err := pgContainer.Exec(ctx, []string{"sh", "/etc/edr/postgres/provision.sh"}, tcexec.Multiplexed())
	if err != nil {
		return fmt.Errorf("cấp role: %w", err)
	}
	if code != 0 {
		out, _ := io.ReadAll(output)
		return fmt.Errorf("cấp role trả mã %d: %s", code, out)
	}
	dsn, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return fmt.Errorf("địa chỉ PostgreSQL: %w", err)
	}
	address, err := url.Parse(dsn)
	if err != nil {
		return fmt.Errorf("đọc địa chỉ PostgreSQL: %w", err)
	}
	pgAddress = *address
	if serverDB, err = postgres.Open(ctx, dsn); err != nil {
		return err
	}
	owner, err := postgres.Open(ctx, dsnFor(templateDB, "detection_engine_migration"))
	if err != nil {
		return err
	}
	if err := detectionengine.Migrate(ctx, owner); err != nil {
		return err
	}
	return owner.Close() // CREATE DATABASE … TEMPLATE từ chối khi còn ai nối vào bản mẫu.
}

// dsnFor trả chuỗi kết nối tới database bằng role của container thử.
func dsnFor(database, role string) string {
	address := pgAddress
	address.Path, address.User = "/"+database, url.UserPassword(role, password)
	return address.String()
}

// Mốc và định danh cố định của dữ liệu thử.
var (
	mark   = time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC) // Mốc ban đầu của mọi luật.
	groupA = uuid.MustParse("3b0e5a7c-1d2f-4c3b-9a8e-7f6d5c4b3a21")
	groupB = uuid.MustParse("9c1d2e3f-4a5b-4c6d-8e7f-0a1b2c3d4e5f")
)

// limits là các trần mặc định của mục 12, trừ khi test đặt nhỏ hơn.
var limits = ledger.Options{MaxSlice: 5 * time.Minute, AlertMatches: 1000, DailyMatches: 50000, GroupStart: alertcontract.DefaultGroupStart}

// lab là môi trường riêng của một test.
type lab struct {
	*ledger.Ledger         // Trên role runtime, đúng như dịch vụ.
	runtime        *sql.DB // Role runtime: test quyền.
	admin          *sql.DB // Superuser trên database này: dựng dữ liệu, đọc kết quả và gây lỗi.
	horizon        eventread.Horizon
}

// newLab tạo database cho test hiện tại với các trần opts. Mốc an toàn đặt xa về
// sau, nên lát nào cũng dài hết mức; test cần lát ngắn thì đặt lại lab.horizon.
func newLab(t *testing.T, opts ledger.Options) *lab {
	t.Helper()
	database := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err := serverDB.ExecContext(t.Context(), "CREATE DATABASE "+database+" TEMPLATE "+templateDB+" OWNER detection_engine_migration")
	require.NoError(t, err)
	open := func(role string) *sql.DB {
		db, err := postgres.Open(t.Context(), dsnFor(database, role))
		require.NoError(t, err)
		t.Cleanup(func() { _ = db.Close() })
		return db
	}
	l := &lab{runtime: open("detection_engine_runtime"), admin: open("postgres")}
	l.Ledger = ledger.New(l.runtime, opts)
	l.safeAt(mark.Add(240 * time.Hour))
	return l
}

// safeAt đặt mốc an toàn mà kho giả trả về.
//
// Thời hạn ngắn nhất đặt 30 ngày, dài hơn hạn thật của telemetry, vì kho giả đứng ở
// mark+10 ngày: với 7 ngày thì lát nào từ mark cũng là "đã quá hạn" và sinh khoảng trống
// 'lost' trong mọi test. Test về hết hạn tự đặt ShortestRetention.
func (l *lab) safeAt(at time.Time) {
	l.horizon = eventread.Horizon{Safe: at, StoreNow: at, ShortestRetention: 30 * 24 * time.Hour, LongestRetention: 90 * 24 * time.Hour}
}

// exec chạy một câu SQL bằng superuser trên database của test.
func (l *lab) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	_, err := l.admin.ExecContext(t.Context(), query, args...)
	require.NoError(t, err)
}

// number trả kết quả một câu SQL trả đúng một số.
func (l *lab) number(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, l.admin.QueryRowContext(t.Context(), query, args...).Scan(&n))
	return n
}

// lock mở một giao dịch superuser, chạy query trong đó và để ngỏ, nên các phiên
// khác phải đứng chờ. Trả hàm chờ tới khi có đúng waiting phiên đang đứng rồi
// commit giao dịch này.
func (l *lab) lock(t *testing.T, query string, args ...any) (release func(waiting int)) {
	t.Helper()
	tx, err := l.admin.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	_, err = tx.ExecContext(t.Context(), query, args...)
	require.NoError(t, err)
	return func(waiting int) {
		t.Helper()
		l.waiting(t, waiting)
		require.NoError(t, tx.Commit())
	}
}

// waiting chờ tới khi có đúng n phiên của test đang đứng ở một khoá. Hết 10 giây
// mà chưa đủ thì test hỏng: có phiên không chịu chờ.
func (l *lab) waiting(t *testing.T, n int) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		now := l.number(t, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`)
		if now == n {
			return
		}
		require.True(t, time.Now().Before(deadline), "có %d phiên đứng ở khoá, cần %d", now, n)
	}
}

// spec là các phần của luật mà test muốn khác mặc định.
type spec struct {
	id       uuid.UUID // Mặc định ID ngẫu nhiên; đặt khi test cần đúng một luật đi kèm server.
	mode     string    // Mặc định "alert".
	source   string    // Mặc định "soc".
	every    int       // Giây, mặc định 1.
	window   int       // Giây. Khác 0 là luật đếm.
	perEvent bool
	fields   []string
	severity any // Mặc định 3. nil không được hiểu là mặc định: đặt fromEvent.
	cooldown int // Giây, mặc định 300.
	groupLen int // Giây, mặc định 86400.
}

// fromEvent làm luật lấy mức độ từ sự kiện.
var fromEvent = sql.NullInt64{}

// rule tạo một luật đang chạy có mốc là mark và trả ID của nó.
func (l *lab) rule(t *testing.T, s spec) uuid.UUID {
	t.Helper()
	id, every := cmp.Or(s.id, uuid.New()), cmp.Or(s.every, 1)
	if s.window > 0 {
		every = max(every, 5)
	}
	if s.severity == nil {
		s.severity = 3
	}
	groupBy := "entity"
	if s.perEvent {
		groupBy = "event"
	}
	fields, err := json.Marshal(append([]string{}, s.fields...))
	require.NoError(t, err)
	l.exec(t, `INSERT INTO rule (rule_id, source, name, mode, version) VALUES ($1, $2, 'Dò mật khẩu', $3, 1)`,
		id, cmp.Or(s.source, "soc"), cmp.Or(s.mode, "alert"))
	l.exec(t, `INSERT INTO rule_version (rule_id, version, language, query, every_seconds, window_seconds, group_by, entity_fields, group_seconds,
		cooldown_seconds, severity_id, risk_score, attack, description, created_by)
		VALUES ($1, 1, 'pipe', 'class_uid=3002', $2, $3, $4, ARRAY(SELECT jsonb_array_elements_text($5::jsonb)), $6, $7, $8, 60, '{T1110}', 'Xem IP nguồn.', 'test')`,
		id, every, s.window, groupBy, string(fields), cmp.Or(s.groupLen, 86400), cmp.Or(s.cooldown, 300), s.severity)
	l.exec(t, `INSERT INTO scan_task (task_id, rule_id, kind, state, scan_from, live_since, version_since) VALUES ($1, $2, 'live', 'active', $3, $3, $3)`,
		uuid.New(), id, mark)
	return id
}

// due làm mọi việc đang chờ giờ hẹn thành đến hạn.
func (l *lab) due(t *testing.T) {
	t.Helper()
	l.exec(t, `UPDATE scan_task SET next_run_at = clock_timestamp() - interval '1 second'`)
}

// claim làm mọi việc đến hạn rồi nhận một lô, và đòi lô phải có.
func (l *lab) claim(t *testing.T, lane ledger.Lane) *ledger.Lot {
	t.Helper()
	l.due(t)
	lot, err := l.Claim(t.Context(), lane)
	require.NoError(t, err)
	require.NotNil(t, lot, "phải có việc")
	return lot
}

// slice trả lát kế tiếp của lô theo mốc an toàn của lab.
func (l *lab) slice(t *testing.T, lot *ledger.Lot) eventread.Slice {
	t.Helper()
	s, err := lot.Slice(l.horizon)
	require.NoError(t, err)
	return s
}

// seq trả số thứ tự phạm vi chặn hiện tại.
func (l *lab) seq(t *testing.T) ledger.HoldSeq {
	t.Helper()
	return ledger.HoldSeq(l.number(t, `SELECT seq FROM hold_snapshot`))
}

// step nhận một lô của làn, ghi matches cho lát kế tiếp của nó và trả lát đó.
func (l *lab) step(t *testing.T, lane ledger.Lane, matches ...eventread.Match) eventread.Slice {
	t.Helper()
	lot := l.claim(t, lane)
	s := l.slice(t, lot)
	require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), s, eventread.Result{Matches: matches}))
	return s
}

// hits trả các sự kiện số first tới last (không gồm last) khớp luật thứ 0 của lô.
// Sự kiện số n phát sinh n giây sau mark, trên bản cài 1 của nhóm A.
func hits(entity string, first, last int) []eventread.Match {
	var out []eventread.Match
	for n := first; n < last; n++ {
		out = append(out, hit(entity, n))
	}
	return out
}

// hit trả một sự kiện như hits.
func hit(entity string, n int) eventread.Match {
	at := mark.Add(time.Duration(n) * time.Second)
	return eventread.Match{
		EventID: eventID(n), AgentID: agentID(1), GroupID: groupA, Hostname: "KT-01",
		Time: at, ExpiresAt: at.Add(7 * 24 * time.Hour), Entity: entity, Severity: 4, Disposition: 15,
		Observables: []alertcontract.Observable{{Name: "src_endpoint.ip", Type: alertcontract.ObservableIP, Value: "192.0.2.10"}},
	}
}

// eventID trả ID cố định của sự kiện số n.
func eventID(n int) alertcontract.EventID { return sha256.Sum256(fmt.Appendf(nil, "event-%d", n)) }

// agentID trả ID cố định của bản cài thứ n.
func agentID(n int) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceOID, fmt.Appendf(nil, "agent-%d", n))
}

// messages trả các bản tin trong outbox của một luật, theo thứ tự tạo. Bản tin
// được đọc qua Decode, nên cũng là thứ Alert Management nhận được.
func (l *lab) messages(t *testing.T, rule uuid.UUID) []alertcontract.Message {
	t.Helper()
	rows, err := l.admin.QueryContext(t.Context(), `SELECT o.alert_id, o.occurrence_id, o.payload FROM alert_outbox o JOIN alert_group g USING (alert_id)
		WHERE g.rule_id = $1 ORDER BY o.created_at, o.alert_id`, rule)
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	var out []alertcontract.Message
	for rows.Next() {
		var (
			id, payload []byte
			occurrence  uuid.UUID
		)
		require.NoError(t, rows.Scan(&id, &occurrence, &payload))
		m, err := alertcontract.Decode(alertcontract.NewRecord(alertcontract.AlertID(id), payload))
		require.NoError(t, err)
		require.Equal(t, occurrence, m.OccurrenceID, "khoá của outbox phải là ID trong bản tin")
		out = append(out, m)
	}
	require.NoError(t, rows.Err())
	return out
}

// sent trả tổng số lần đã gửi của một luật.
func (l *lab) sent(t *testing.T, rule uuid.UUID) int {
	t.Helper()
	total := 0
	for _, m := range l.messages(t, rule) {
		total += int(m.Count)
	}
	return total
}

// matched trả số dòng sổ khớp của một luật.
func (l *lab) matched(t *testing.T, rule uuid.UUID) int {
	t.Helper()
	return l.number(t, `SELECT count(*) FROM rule_match WHERE rule_id = $1`, rule)
}

// passCooldown lùi các giờ của cảnh báo lại 1 ngày, như thể cooldown đã trôi qua,
// rồi chuyển phần chờ sang outbox. Trả số bản tin đã chuyển.
func (l *lab) passCooldown(t *testing.T) int {
	t.Helper()
	l.exec(t, `UPDATE alert_group SET last_sent_at = last_sent_at - interval '1 day', send_after = send_after - interval '1 day'`)
	n, err := l.FlushDue(t.Context())
	require.NoError(t, err)
	return n
}

// task là phần của một dòng scan_task mà test xem.
type task struct {
	State, Reason string
	From, To      time.Time
	Slice         int // slice_seconds
	Failures      int
	LastError     string
	Matches       int
	Held          bool          // Có bản đang giữ.
	Wait          time.Duration // Còn bao lâu tới giờ hẹn. Âm: đã đến hạn.
}

// tasks trả các việc loại kind của một luật, theo đầu đoạn.
func (l *lab) tasks(t *testing.T, rule uuid.UUID, kind string) []task {
	t.Helper()
	rows, err := l.admin.QueryContext(t.Context(), `SELECT state, coalesce(reason, ''), scan_from, coalesce(scan_to, scan_from), slice_seconds, failures,
		coalesce(last_error, ''), matches, claim_id IS NOT NULL, extract(epoch FROM next_run_at - clock_timestamp())
		FROM scan_task WHERE rule_id = $1 AND kind = $2 ORDER BY scan_from, scan_to`, rule, kind)
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	var out []task
	for rows.Next() {
		var (
			one  task
			wait float64
		)
		require.NoError(t, rows.Scan(&one.State, &one.Reason, &one.From, &one.To, &one.Slice, &one.Failures, &one.LastError, &one.Matches, &one.Held, &wait))
		one.From, one.To, one.Wait = one.From.UTC(), one.To.UTC(), time.Duration(wait*float64(time.Second))
		out = append(out, one)
	}
	require.NoError(t, rows.Err())
	return out
}

// live trả việc đang chạy của một luật.
func (l *lab) live(t *testing.T, rule uuid.UUID) task {
	t.Helper()
	all := l.tasks(t, rule, "live")
	require.Len(t, all, 1)
	return all[0]
}

// blocked dựng phạm vi chặn gồm các khoảng thứ tự gửi [first, last] của bản cài 1.
func blocked(t *testing.T, ranges ...[2]int64) eventread.Holds {
	t.Helper()
	resp := &am.GetUplinkHoldsResponse{Complete: true}
	for _, r := range ranges {
		resp.Holds = append(resp.Holds, &am.UplinkHold{
			AgentId: agentID(1).String(), Stream: uplinkv1.Stream_STREAM_TELEMETRY, QueueEpoch: slices.Repeat([]byte{0xE1}, 16), FirstSeq: r[0], LastSeq: r[1],
		})
	}
	holds, err := eventread.NewHolds(resp, time.Now())
	require.NoError(t, err)
	return holds
}

// sync đặt phạm vi chặn hiện tại là holds và trả số thứ tự mới.
func (l *lab) sync(t *testing.T, holds eventread.Holds) ledger.HoldSeq {
	t.Helper()
	got, seq, err := l.SyncHolds(t.Context(), func(context.Context) (eventread.Holds, error) { return holds, nil })
	require.NoError(t, err)
	require.True(t, got.Equal(holds))
	return seq
}
