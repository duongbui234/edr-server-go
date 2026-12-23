package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/moby/moby/api/types/container"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/duongbui234/edr-server-go/internal/contract/eventstorecontract"
)

// Migration của kho sự kiện (06.4 mục 4) chạy bằng tài khoản migration trên
// ClickHouse thật. Event sink INSERT vào bảng đầu vào events_raw bằng tài
// khoản chỉ ghi; materialized view chuyển từng dòng sang events, đặt giờ ghi
// kho, mã lần ghi và hạn lưu tính từ received_at: TELEMETRY 7 ngày, ALERT và
// SCAN 90 ngày (Q16, Q27, Q36, Q51). Chạy migration lần hai không đổi gì và
// không mất dòng; tài khoản Event sink không đọc được kho.
func TestEventStoreMigrationSetsRetentionFromFirstReceipt(t *testing.T) {
	t.Parallel()
	store := startEventStore(t, eventStoreOptions{})

	receivedAt := time.Now().UTC().Add(-time.Hour).Truncate(time.Millisecond)
	agentID, groupID := uuid.NewString(), uuid.NewString()
	rows := []eventStoreRow{
		testStoreRow(agentID, groupID, 1, 42, receivedAt),
		testStoreRow(agentID, groupID, 2, 43, receivedAt),
		testStoreRow(agentID, groupID, 3, 44, receivedAt),
	}
	before := time.Now().UTC()
	store.insertAsSink(t, rows...)
	after := time.Now().UTC()

	stored := store.storedRows(t, agentID)
	require.Len(t, stored, 3, "mỗi dòng INSERT vào events_raw thành một dòng events")
	// Thời hạn chép từ Q16/Q27/Q51 (06.4 mục 4), không từ cấu hình đang thử.
	wantRetention := map[string]time.Duration{
		"TELEMETRY": 7 * 24 * time.Hour,
		"ALERT":     90 * 24 * time.Hour,
		"SCAN":      90 * 24 * time.Hour,
	}
	attempts := map[string]bool{}
	for i, got := range stored {
		require.Equal(t, rows[i].EventID, got.EventID)
		require.Equal(t, rows[i].Raw, got.Raw, "raw giữ nguyên JSON sự kiện")
		require.Equal(t, rows[i].Hostname, got.Hostname)
		require.Equal(t, rows[i].RecordSeq, got.RecordSeq)
		require.Equal(t, receivedAt, got.receivedAt(t), "giờ nhận lần đầu giữ nguyên")
		require.Equal(t, receivedAt.Add(wantRetention[got.Stream]), got.expiresAt(t),
			"hạn lưu của %s tính từ received_at", got.Stream)
		ingest := got.ingestTime(t)
		// Đồng hồ ClickHouse và đồng hồ test cùng một máy; 5 giây cho độ trễ.
		require.WithinRange(t, ingest, before.Add(-5*time.Second), after.Add(5*time.Second),
			"ingest_time là giờ ghi kho")
		require.NotEqual(t, uuid.Nil.String(), got.IngestAttemptID)
		attempts[got.IngestAttemptID] = true
	}
	require.Len(t, attempts, 3, "mỗi dòng một mã lần ghi riêng")

	output, err := store.migrate(t.Context(), nil)
	require.NoError(t, err, "chạy lại migration: %s", output)
	require.Equal(t, fmt.Sprint(migrationFileCount(t)),
		strings.TrimSpace(store.queryAsAdmin(t, "SELECT count() FROM edr.schema_migrations")),
		"mỗi migration ghi đúng một lần, chạy lại không ghi thêm")
	require.Len(t, store.storedRows(t, agentID), 3, "chạy lại migration không mất dòng")

	_, err = store.query(t.Context(), eventstorecontract.EventSinkUser, store.sinkPassword,
		"SELECT count() FROM edr.events")
	require.ErrorContains(t, err, "ACCESS_DENIED", "tài khoản Event sink chỉ ghi, không đọc kho")
}

// Thời hạn lưu cấu hình được và rút ngắn được khi thử (ticket 08): biến
// EDR_EVENT_STORE_RETENTION_<LUỒNG>_SECONDS của migrate.sh đổi thời hạn một
// luồng, các luồng khác giữ mặc định; thời hạn mới chỉ áp cho dòng ghi sau
// đó. TTL vật lý làm tròn lên giây: dòng có hạn x.999 chưa bị xoá trong giây
// x (trước khi hết hạn logic), bị xoá sau giây x + 1. Giá trị sai bị từ chối
// trước khi đụng tới kho.
func TestEventStoreRetentionIsConfigurableAndTTLRoundsUp(t *testing.T) {
	t.Parallel()
	store := startEventStore(t, eventStoreOptions{retention: map[string]string{
		"EDR_EVENT_STORE_RETENTION_TELEMETRY_SECONDS": "10",
	}})
	agentID, groupID := uuid.NewString(), uuid.NewString()

	now := time.Now().UTC().Truncate(time.Millisecond)
	store.insertAsSink(t, testStoreRow(agentID, groupID, 1, 1, now), testStoreRow(agentID, groupID, 2, 2, now))
	stored := store.storedRows(t, agentID)
	require.Len(t, stored, 2)
	require.Equal(t, now.Add(10*time.Second), stored[0].expiresAt(t), "TELEMETRY theo thời hạn đã đặt")
	require.Equal(t, now.Add(90*24*time.Hour), stored[1].expiresAt(t), "ALERT giữ mặc định 90 ngày")

	output, err := store.migrate(t.Context(), map[string]string{"EDR_EVENT_STORE_RETENTION_TELEMETRY_SECONDS": "20"})
	require.NoError(t, err, output)
	later := time.Now().UTC().Truncate(time.Millisecond)
	store.insertAsSink(t, testStoreRow(agentID, groupID, 1, 3, later))
	bySeq := map[int64]storedEvent{}
	for _, row := range store.storedRows(t, agentID) {
		bySeq[row.RecordSeq] = row
	}
	require.Equal(t, later.Add(20*time.Second), bySeq[3].expiresAt(t), "dòng ghi sau dùng thời hạn mới")
	require.Equal(t, now.Add(10*time.Second), bySeq[1].expiresAt(t), "hạn của dòng đã ghi giữ nguyên")

	// TTL: hạn lưu ở mili giây 999 của giây whole (thời hạn TELEMETRY đang là
	// 20 giây). OPTIMIZE FINAL buộc ClickHouse áp TTL ngay.
	whole := time.Now().UTC().Truncate(time.Second).Add(3 * time.Second)
	expiring := testStoreRow(agentID, groupID, 1, 4, whole.Add(999*time.Millisecond-20*time.Second))
	store.insertAsSink(t, expiring)
	present := func() bool {
		store.queryAsAdmin(t, "OPTIMIZE TABLE edr.events FINAL")
		for _, row := range store.storedRows(t, agentID) {
			if row.RecordSeq == 4 {
				return true
			}
		}
		return false
	}
	time.Sleep(time.Until(whole.Add(300 * time.Millisecond)))
	require.True(t, present(), "trong giây %s dòng chưa hết hạn logic, TTL chưa được xoá", whole)
	time.Sleep(time.Until(whole.Add(1300 * time.Millisecond)))
	require.False(t, present(), "sau giây %s TTL xoá dòng", whole.Add(time.Second))

	for _, bad := range []string{"0", "-1", "7d", "1.5", "4294967296"} {
		output, err := store.migrate(t.Context(), map[string]string{
			"EDR_EVENT_STORE_RETENTION_ALERT_SECONDS":     "5",
			"EDR_EVENT_STORE_RETENTION_TELEMETRY_SECONDS": bad,
		})
		require.Error(t, err, "thời hạn %q bị từ chối", bad)
		require.Contains(t, output, "EDR_EVENT_STORE_RETENTION_TELEMETRY_SECONDS", "thông báo nêu đúng biến sai")
	}
	require.Equal(t, "7776000", strings.TrimSpace(store.queryAsAdmin(t,
		"SELECT retention_seconds FROM edr.event_retention WHERE stream = 'ALERT'")),
		"cấu hình sai thì không đổi gì, kể cả biến đúng đi cùng")
}

// eventStoreRow là một dòng của bảng đầu vào events_raw (06.4 mục 4), dạng
// JSONEachRow như Event sink gửi.
type eventStoreRow struct {
	EventID     string  `json:"event_id"`
	AgentID     string  `json:"agent_id"`
	GroupID     string  `json:"group_id"`
	Hostname    string  `json:"hostname"`
	QueueEpoch  string  `json:"queue_epoch"`
	RecordSeq   int64   `json:"record_seq"`
	Stream      int     `json:"stream"` // Số luồng của 06.1: TELEMETRY 1, ALERT 2, SCAN 3.
	Time        string  `json:"time"`
	ReceivedAt  string  `json:"received_at"`
	ClassUID    uint32  `json:"class_uid"`
	ActivityID  uint16  `json:"activity_id"`
	StatusID    uint16  `json:"status_id"`
	SeverityID  uint8   `json:"severity_id"`
	OCSFVersion string  `json:"ocsf_version"`
	UserName    *string `json:"user_name"`
	SrcIP       *string `json:"src_ip"`
	Raw         string  `json:"raw"`
}

// storedEvent là một dòng đọc từ bảng events: các cột của events_raw (luồng ở
// dạng tên) cùng ba cột materialized view đặt.
type storedEvent struct {
	EventID         string   `json:"event_id"`
	AgentID         string   `json:"agent_id"`
	GroupID         string   `json:"group_id"`
	Hostname        string   `json:"hostname"`
	QueueEpoch      string   `json:"queue_epoch"`
	RecordSeq       int64    `json:"record_seq"`
	Stream          string   `json:"stream"`
	Time            string   `json:"time"`
	ReceivedAt      string   `json:"received_at"`
	ClassUID        uint32   `json:"class_uid"`
	ActivityID      uint16   `json:"activity_id"`
	StatusID        uint16   `json:"status_id"`
	SeverityID      uint8    `json:"severity_id"`
	OCSFVersion     string   `json:"ocsf_version"`
	UserName        *string  `json:"user_name"`
	SrcIP           *string  `json:"src_ip"`
	Raw             string   `json:"raw"`
	IngestTime      string   `json:"ingest_time"`
	IngestAttemptID string   `json:"ingest_attempt_id"`
	ExpiresAt       string   `json:"expires_at"`
	IOCIDs          []string `json:"ioc_ids"` // Nhãn IoC; rỗng cho tới 06.17.
}

// clickhouseTimeLayout là dạng chuỗi của DateTime64(3, 'UTC') trong đầu vào
// và đầu ra văn bản của ClickHouse.
const clickhouseTimeLayout = "2006-01-02 15:04:05.000"

// formatStoreTime viết giờ t theo clickhouseTimeLayout, múi UTC.
func formatStoreTime(t time.Time) string { return t.UTC().Format(clickhouseTimeLayout) }

// parseStoreTime đọc một giá trị DateTime64(3, 'UTC'); test dừng khi sai dạng.
func parseStoreTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.ParseInLocation(clickhouseTimeLayout, value, time.UTC)
	require.NoError(t, err)
	return parsed
}

// Ba phương thức dưới đọc giờ của một dòng edr.events thành time.Time UTC
// để test so sánh: receivedAt là giờ Gateway nhận lô, expiresAt là hạn lưu
// view ghi kho tính ra, ingestTime là giờ ClickHouse ghi dòng. t dừng test
// khi giá trị sai dạng DateTime64(3, 'UTC').
func (e storedEvent) receivedAt(t *testing.T) time.Time { return parseStoreTime(t, e.ReceivedAt) }
func (e storedEvent) expiresAt(t *testing.T) time.Time  { return parseStoreTime(t, e.ExpiresAt) }
func (e storedEvent) ingestTime(t *testing.T) time.Time { return parseStoreTime(t, e.IngestTime) }

// testStoreRow dựng một dòng events_raw hợp lệ cho test schema.
//
// Tham số:
//   - agentID, groupID: định danh, test sinh riêng để tách dữ liệu.
//   - stream:           số luồng 06.1.
//   - seq:              record_seq.
//   - receivedAt:       giờ nhận lần đầu.
//
// Trả dòng; event_id là chuỗi 64 ký tự riêng theo agent và số (không cần
// khớp công thức: bảng không kiểm, Event sink kiểm trước khi ghi).
func testStoreRow(agentID, groupID string, stream int, seq int64, receivedAt time.Time) eventStoreRow {
	user := "KT05\\administrator"
	ip := "::ffff:192.0.2.10"
	return eventStoreRow{
		EventID:     eventIDFor(agentID, "00112233445566778899aabbccddeeff", stream, seq),
		AgentID:     agentID,
		GroupID:     groupID,
		Hostname:    "KT-05",
		QueueEpoch:  "00112233445566778899aabbccddeeff",
		RecordSeq:   seq,
		Stream:      stream,
		Time:        formatStoreTime(receivedAt.Add(-time.Minute)),
		ReceivedAt:  formatStoreTime(receivedAt),
		ClassUID:    3002,
		ActivityID:  1,
		StatusID:    2,
		SeverityID:  1,
		OCSFVersion: "1.4.0",
		UserName:    &user,
		SrcIP:       &ip,
		Raw:         fmt.Sprintf(`{"edr":{"record_seq":"%d"}}`, seq),
	}
}

// eventStoreImage: cùng image ClickHouse với lab Compose.
const eventStoreImage = "clickhouse/clickhouse-server:26.3.77.6-alpine"

// eventStoreAdminUser là user quản trị dữ liệu mà entrypoint của image tạo
// (CLICKHOUSE_USER, như EDR_CLICKHOUSE_USER của Compose). Test dùng nó để đọc
// kho thay cho Event Search (ticket 09) và để dựng lỗi lược đồ.
const eventStoreAdminUser = "edr_admin"

// eventStore là một ClickHouse đã chạy migration của repo.
type eventStore struct {
	container testcontainers.Container
	// httpURL: giao diện HTTP (8123) đã ánh xạ ra máy chạy test.
	httpURL string
	// alias: tên của container trong mạng Docker riêng; Event sink gọi
	// http://<alias>:8123. Mỗi kho một tên để nhiều kho cùng mạng không lẫn.
	alias string
	// Mật khẩu từng tài khoản, sinh riêng cho mỗi kho.
	adminPassword, migrationPassword, sinkPassword, searchPassword string
	// restorePassword: mật khẩu edr_restore, danh tính chỉ đọc của lệnh phục
	// hồi sau khôi phục PostgreSQL (ticket 13).
	restorePassword string
	// detectionPassword: mật khẩu edr_detection, danh tính chỉ đọc của
	// Detection engine (06.16 mục 4.3).
	detectionPassword string
}

// eventStoreOptions chỉnh một kho dựng riêng.
type eventStoreOptions struct {
	// network: mạng Docker để kho nối vào (thường là mạng của broker, để Event
	// sink cùng mạng gọi được cả hai). Rỗng: mạng của broker dùng chung.
	network string
	// retention: biến EDR_EVENT_STORE_RETENTION_*_SECONDS truyền cho migrate.sh.
	retention map[string]string
	// usersXML: nội dung thay cho deploy/clickhouse/users.d/edr-users.xml;
	// rỗng thì dùng đúng tệp của repo.
	usersXML string
}

// repoPath trả đường dẫn tuyệt đối của parts tính từ gốc repo.
func repoPath(t *testing.T, parts ...string) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	require.NoError(t, err)
	return filepath.Join(append([]string{root}, parts...)...)
}

// migrationFileCount đếm tệp migration ClickHouse của repo.
func migrationFileCount(t *testing.T) int {
	t.Helper()
	files, err := filepath.Glob(repoPath(t, "deploy", "clickhouse", "migrations", "*.sql"))
	require.NoError(t, err)
	return len(files)
}

// startEventStore dựng ClickHouse với tài khoản của repo (users.d) rồi chạy
// migration bằng tài khoản migration, như service clickhouse và
// event-store-migrate của Compose. Container được dọn khi test kết thúc.
//
// Tham số:
//   - t:    test đang chạy; lỗi dựng hay migration làm test dừng.
//   - opts: mạng, thời hạn lưu và tài khoản thay thế.
//
// Trả kho đã migrate.
func startEventStore(t *testing.T, opts eventStoreOptions) *eventStore {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	store, err := startEventStoreContainer(ctx, opts)
	if store != nil {
		t.Cleanup(func() { _ = testcontainers.TerminateContainer(store.container) })
	}
	require.NoError(t, err)
	output, err := store.migrate(ctx, opts.retention)
	require.NoError(t, err, "migration kho sự kiện: %s", output)
	return store
}

// startEventStoreContainer chạy container ClickHouse (chưa migrate).
//
// Tham số:
//   - ctx:  hạn dựng container.
//   - opts: như startEventStore.
//
// Trả kho (container có thể đã tạo dù có lỗi, để bên gọi dọn); lỗi khi
// không đọc được tệp của repo, container không lên hoặc không đọc được cổng.
func startEventStoreContainer(ctx context.Context, opts eventStoreOptions) (*eventStore, error) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(root, "deploy", "clickhouse")
	users := opts.usersXML
	if users == "" {
		content, err := os.ReadFile(filepath.Join(dir, "users.d", "edr-users.xml")) // #nosec G304 -- tệp của repo
		if err != nil {
			return nil, err
		}
		users = string(content)
	}
	files := []testcontainers.ContainerFile{
		{Reader: strings.NewReader(users), ContainerFilePath: "/etc/clickhouse-server/users.d/edr-users.xml", FileMode: 0o644},
		{HostFilePath: filepath.Join(dir, "migrate.sh"), ContainerFilePath: "/opt/edr/clickhouse/migrate.sh", FileMode: 0o755},
	}
	migrations, err := filepath.Glob(filepath.Join(dir, "migrations", "*.sql"))
	if err != nil {
		return nil, err
	}
	for _, file := range migrations {
		files = append(files, testcontainers.ContainerFile{
			HostFilePath: file, ContainerFilePath: "/opt/edr/clickhouse/migrations/" + filepath.Base(file), FileMode: 0o644,
		})
	}
	netName := opts.network
	if netName == "" {
		netName = sharedEventBus.network
	}
	store := &eventStore{
		alias:             "clickhouse-" + uuid.NewString()[:8],
		adminPassword:     uuid.NewString(),
		migrationPassword: uuid.NewString(),
		sinkPassword:      uuid.NewString(),
		searchPassword:    uuid.NewString(), // Danh tính chỉ đọc của kho test.
		restorePassword:   uuid.NewString(), // Danh tính chỉ đọc của lệnh phục hồi.
		detectionPassword: uuid.NewString(), // Danh tính chỉ đọc của Detection engine.
	}
	store.container, err = testcontainers.Run(ctx, eventStoreImage,
		network.WithNetworkName([]string{store.alias}, netName),
		testcontainers.WithEnv(map[string]string{
			// Như service clickhouse của Compose: user quản trị thay user
			// "default", không có quyền quản lý tài khoản bằng SQL.
			"CLICKHOUSE_USER":                      eventStoreAdminUser,
			"CLICKHOUSE_PASSWORD":                  store.adminPassword,
			"CLICKHOUSE_DEFAULT_ACCESS_MANAGEMENT": "0",
			// Mật khẩu tài khoản của users.d (from_env).
			"EDR_CLICKHOUSE_MIGRATION_PASSWORD":    store.migrationPassword,
			"EDR_CLICKHOUSE_EVENT_SINK_PASSWORD":   store.sinkPassword,
			"EDR_CLICKHOUSE_EVENT_SEARCH_PASSWORD": store.searchPassword,
			// Tài khoản của lệnh phục hồi; test khôi phục dùng, test khác bỏ qua.
			"EDR_CLICKHOUSE_RESTORE_PASSWORD": store.restorePassword,
			// Tài khoản của Detection engine; from_env đòi biến có mặt.
			"EDR_CLICKHOUSE_DETECTION_PASSWORD": store.detectionPassword,
		}),
		testcontainers.WithFiles(files...),
		// Cùng user với Compose.
		testcontainers.WithConfigModifier(func(c *container.Config) { c.User = "101:101" }),
		testcontainers.WithExposedPorts("8123/tcp"),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/ping").WithPort("8123/tcp").WithStartupTimeout(2*time.Minute)),
	)
	if err != nil {
		return store, fmt.Errorf("dựng ClickHouse: %w", err)
	}
	endpoint, err := store.container.PortEndpoint(ctx, "8123/tcp", "http")
	if err != nil {
		return store, fmt.Errorf("đọc cổng HTTP của ClickHouse: %w", err)
	}
	store.httpURL = endpoint
	return store, nil
}

// migrate chạy deploy/clickhouse/migrate.sh trong container kho bằng tài
// khoản migration, như service event-store-migrate của Compose.
//
// Tham số:
//   - ctx:       hạn của lần chạy.
//   - retention: biến EDR_EVENT_STORE_RETENTION_*_SECONDS thêm vào; nil: không đặt.
//
// Trả đầu ra của script; lỗi khi không chạy được hoặc mã thoát khác 0.
func (s *eventStore) migrate(ctx context.Context, retention map[string]string) (string, error) {
	env := []string{
		"CLICKHOUSE_HOST=127.0.0.1",
		"CLICKHOUSE_USER=" + eventstorecontract.MigrationUser,
		"CLICKHOUSE_PASSWORD=" + s.migrationPassword,
	}
	for name, value := range retention {
		env = append(env, name+"="+value)
	}
	sort.Strings(env)
	code, reader, err := s.container.Exec(ctx,
		[]string{"/bin/sh", "/opt/edr/clickhouse/migrate.sh", "/opt/edr/clickhouse/migrations"},
		tcexec.WithEnv(env), tcexec.Multiplexed())
	if err != nil {
		return "", fmt.Errorf("chạy migrate.sh: %w", err)
	}
	output, _ := io.ReadAll(reader)
	if code != 0 {
		return string(output), fmt.Errorf("migrate.sh trả mã %d", code)
	}
	return string(output), nil
}

// query gửi một câu SQL tới giao diện HTTP của kho bằng tài khoản user.
//
// Tham số:
//   - ctx:      hạn của lời gọi.
//   - user:     tài khoản ClickHouse.
//   - password: mật khẩu của nó.
//   - sql:      câu SQL; dữ liệu INSERT nằm cuối câu.
//
// Trả thân phản hồi; lỗi kèm mã HTTP và thông báo của ClickHouse khi mã khác 200.
func (s *eventStore) query(ctx context.Context, user, password, sql string) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.httpURL+"/", strings.NewReader(sql))
	if err != nil {
		return "", err
	}
	request.SetBasicAuth(user, password)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return "", err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return "", err
	}
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ClickHouse trả %d: %s", response.StatusCode, body)
	}
	return string(body), nil
}

// queryAsAdmin chạy sql bằng user quản trị; test dừng khi lỗi.
func (s *eventStore) queryAsAdmin(t *testing.T, sql string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	out, err := s.query(ctx, eventStoreAdminUser, s.adminPassword, sql)
	require.NoError(t, err, sql)
	return out
}

// insertAsSink INSERT các dòng vào events_raw bằng tài khoản Event sink, dạng
// JSONEachRow như sink ClickHouse của Vector; test dừng khi ClickHouse từ chối.
func (s *eventStore) insertAsSink(t *testing.T, rows ...eventStoreRow) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	require.NoError(t, s.insertRows(ctx, rows...))
}

// insertRows là insertAsSink trả lỗi thay vì dừng test, cho lời gọi từ goroutine
// khác, nơi require không dừng được test.
func (s *eventStore) insertRows(ctx context.Context, rows ...eventStoreRow) error {
	var body bytes.Buffer
	body.WriteString("INSERT INTO edr.events_raw FORMAT JSONEachRow\n")
	for _, row := range rows {
		line, err := json.Marshal(row)
		if err != nil {
			return err
		}
		body.Write(line)
		body.WriteByte('\n')
	}
	_, err := s.query(ctx, eventstorecontract.EventSinkUser, s.sinkPassword, body.String())
	return err
}

// storedRows đọc mọi dòng vật lý của agentID trong events (kể cả bản sao),
// sắp theo luồng, số và giờ ghi kho.
func (s *eventStore) storedRows(t *testing.T, agentID string) []storedEvent {
	t.Helper()
	out := s.queryAsAdmin(t, fmt.Sprintf(
		"SELECT * FROM edr.events WHERE agent_id = '%s' ORDER BY stream, record_seq, ingest_time "+
			"FORMAT JSONEachRow SETTINGS output_format_json_quote_64bit_integers = 0", agentID))
	var rows []storedEvent
	decoder := json.NewDecoder(strings.NewReader(out))
	decoder.DisallowUnknownFields()
	for decoder.More() {
		var row storedEvent
		require.NoError(t, decoder.Decode(&row), out)
		rows = append(rows, row)
	}
	return rows
}
