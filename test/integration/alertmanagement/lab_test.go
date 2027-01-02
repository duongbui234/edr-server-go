// Package alertmanagement_test kiểm Alert Management trên PostgreSQL và Redpanda
// thật (LLD 06.19 mục 13): cộng đúng một lần, không phụ thuộc thứ tự, không mất
// cảnh báo khi dừng, khôi phục hay gặp bản ghi hỏng.
//
// Cả gói dùng chung hai container. Mỗi test có database, topic và consumer group
// riêng nên chạy song song được.
package alertmanagement_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"

	"github.com/duongbui234/edr-server-go/internal/alertmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

const (
	password       = "test-only-password"   // Mật khẩu chung của mọi role trong container thử.
	templateDB     = "edr_alert_management" // Database do provision.sh tạo và migration dựng bảng. Mỗi test chép ra một bản.
	internalBroker = "127.0.0.1:29092"      // Cổng Kafka cho rpk chạy ngay trong container Redpanda.
	waitLimit      = 30 * time.Second       // Trần chờ một điều kiện. Chỉ chạm tới khi test sắp hỏng.
	pollEvery      = 20 * time.Millisecond  // Khoảng giữa hai lần xem lại điều kiện.
	brokerScript   = `while [ ! -f /tmp/kafka-address ]; do sleep 0.1; done
		exec rpk redpanda start --mode=dev-container --smp=1 --memory=512M --check=false --reactor-backend=epoll \
		  --kafka-addr "internal://0.0.0.0:29092,external://0.0.0.0:9092" \
		  --advertise-kafka-addr "internal://127.0.0.1:29092,external://$(cat /tmp/kafka-address)"` // Broker chỉ biết cổng trên host sau khi container chạy, nên chờ tệp địa chỉ rồi mới khởi động.
)

var (
	pgContainer     *tcpostgres.PostgresContainer // Để chạy pg_dump và pg_restore như scripts/lab-restore.sh.
	pgAddress       url.URL                       // Địa chỉ PostgreSQL với tài khoản superuser, database postgres.
	serverDB        *sql.DB                       // Superuser trên database postgres: tạo, chặn kết nối database của test.
	brokerContainer testcontainers.Container      // Để chạy rpk.
	brokers         []string                      // Địa chỉ Redpanda nhìn từ host.
	kafka           *kgo.Client                   // Client gửi bản ghi và lệnh quản trị, dùng chung cho mọi test.
)

func TestMain(m *testing.M) {
	if config := os.Getenv(processEnv); config != "" {
		os.Exit(runProcess(config)) // Tiến trình dịch vụ của một test: không dựng container, không chạy test.
	}
	os.Exit(run(m))
}

// run dựng PostgreSQL và Redpanda song song rồi chạy test. Tách khỏi TestMain để
// defer dọn container chạy trước os.Exit. Trả 1 khi không dựng được.
func run(m *testing.M) int {
	ctx := context.Background()
	var pgErr, brokerErr error
	var starting sync.WaitGroup
	starting.Go(func() { pgErr = startPostgres(ctx) })
	starting.Go(func() { brokerErr = startBroker(ctx) })
	starting.Wait()
	defer func() {
		_ = testcontainers.TerminateContainer(pgContainer)
		_ = testcontainers.TerminateContainer(brokerContainer)
	}()
	if err := errors.Join(pgErr, brokerErr); err != nil {
		fmt.Fprintln(os.Stderr, "dựng môi trường test Alert Management (cần Docker):", err)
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
		// Mỗi test mở vài pool riêng và nhiều test chạy cùng lúc, nên mức 100 kết
		// nối mặc định không đủ. fsync=off: dữ liệu test không cần sống qua mất điện.
		testcontainers.WithCmd("postgres", "-c", "max_connections=400", "-c", "fsync=off"),
		tcpostgres.BasicWaitStrategies())
	if err != nil {
		return fmt.Errorf("dựng PostgreSQL: %w", err)
	}
	if err := execIn(ctx, pgContainer, "sh", "/etc/edr/postgres/provision.sh"); err != nil {
		return err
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
	owner, err := postgres.Open(ctx, dsnFor(templateDB, "alert_management_migration"))
	if err != nil {
		return err
	}
	if err := alertmanagement.Migrate(ctx, owner); err != nil {
		return err
	}
	return owner.Close() // CREATE DATABASE … TEMPLATE từ chối khi còn ai nối vào bản mẫu.
}

// startBroker dựng Redpanda một node và chờ tới khi nó nhận kết nối.
func startBroker(ctx context.Context) error {
	var err error
	brokerContainer, err = testcontainers.Run(ctx, "redpandadata/redpanda:v26.3.1",
		testcontainers.WithExposedPorts("9092/tcp"),
		testcontainers.WithWaitStrategy(wait.ForMappedPort("9092/tcp")),
		testcontainers.WithEntrypoint("/bin/sh", "-ec"), testcontainers.WithCmd(brokerScript))
	if err != nil {
		return fmt.Errorf("dựng Redpanda: %w", err)
	}
	address, err := brokerContainer.PortEndpoint(ctx, "9092/tcp", "")
	if err != nil {
		return fmt.Errorf("địa chỉ Redpanda: %w", err)
	}
	// Ghi tệp tạm rồi đổi tên, để broker không đọc phải địa chỉ ghi dở.
	if err := execIn(ctx, brokerContainer, "/bin/sh", "-ec",
		`echo "$1" >/tmp/kafka-address.tmp && mv /tmp/kafka-address.tmp /tmp/kafka-address`, "sh", address); err != nil {
		return err
	}
	brokers = []string{address}
	// ManualPartitioner: test tự chọn partition của từng bản ghi.
	if kafka, err = kgo.NewClient(kgo.SeedBrokers(address), kgo.RecordPartitioner(kgo.ManualPartitioner())); err != nil {
		return fmt.Errorf("dựng client Kafka: %w", err)
	}
	for deadline := time.Now().Add(waitLimit); ; time.Sleep(100 * time.Millisecond) {
		ping, cancel := context.WithTimeout(ctx, time.Second)
		err := kafka.Ping(ping)
		cancel()
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("chờ Redpanda lên: %w", err)
		}
	}
}

// execIn chạy cmd trong container và trả lỗi kèm đầu ra khi mã thoát khác 0.
func execIn(ctx context.Context, container testcontainers.Container, cmd ...string) error {
	code, output, err := container.Exec(ctx, cmd, tcexec.Multiplexed())
	if err != nil {
		return fmt.Errorf("chạy %v: %w", cmd, err)
	}
	if code != 0 {
		out, _ := io.ReadAll(output)
		return fmt.Errorf("%v trả mã %d: %s", cmd, code, out)
	}
	return nil
}

// dsnFor trả chuỗi kết nối tới database bằng role của container thử.
func dsnFor(database, role string) string {
	address := pgAddress
	address.Path, address.User = "/"+database, url.UserPassword(role, password)
	return address.String()
}

// lab là môi trường riêng của một test: database chép từ bản mẫu, topic một
// partition và tên group.
type lab struct {
	database string                 // Tên database riêng.
	topic    string                 // Topic riêng, một partition trừ khi test tự tạo thêm.
	group    string                 // Consumer group riêng.
	store    *alertmanagement.Store // Store trên role runtime, đúng như dịch vụ.
	runtime  *sql.DB                // Role runtime: test quyền.
	admin    *sql.DB                // Superuser trên database này: đọc kết quả và gây lỗi.
	metrics  *prometheus.Registry   // Registry của store.
}

// newLab tạo database cho test hiện tại. Topic chỉ được đặt tên; test nào cần
// Redpanda thì gọi createTopic. Kết nối tự đóng khi test xong.
func newLab(t *testing.T) *lab {
	t.Helper()
	id := strings.ReplaceAll(uuid.NewString(), "-", "")
	l := &lab{database: "test_" + id, topic: "alert-" + id, group: "group-" + id, metrics: prometheus.NewRegistry()}
	// Chủ database phải là role migration như provision.sh đặt: PostgreSQL kiểm
	// khoá ngoại bằng quyền của chủ bảng, và chủ database mới dùng được schema public.
	_, err := serverDB.ExecContext(t.Context(), "CREATE DATABASE "+l.database+" TEMPLATE "+templateDB+" OWNER alert_management_migration")
	require.NoError(t, err)
	l.runtime = l.open(t, "alert_management_runtime")
	l.admin = l.open(t, "postgres")
	l.store = alertmanagement.NewStore(l.runtime, audit.New(alertmanagement.Name, logger(t), l.metrics))
	return l
}

// open mở pool tới database của test bằng role đã cho và tự đóng khi test xong.
func (l *lab) open(t *testing.T, role string) *sql.DB {
	t.Helper()
	db, err := postgres.Open(t.Context(), dsnFor(l.database, role))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// logger ghi log của dịch vụ vào đầu ra của test: go test chỉ in khi test hỏng.
func logger(t *testing.T) *slog.Logger { return slog.New(slog.NewTextHandler(t.Output(), nil)) }

// exec chạy một câu SQL bằng superuser trên database của test.
func (l *lab) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	_, err := l.admin.ExecContext(t.Context(), query, args...)
	require.NoError(t, err)
}

// number trả kết quả một câu SQL trả đúng một số.
func (l *lab) number(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	var n int64
	require.NoError(t, l.admin.QueryRowContext(t.Context(), query, args...).Scan(&n))
	return n
}

// position trả vị trí đọc đã lưu của partition 0.
func (l *lab) position(t *testing.T) int64 {
	t.Helper()
	return l.number(t, "SELECT coalesce(max(next_offset), -1) FROM alert_position WHERE topic = $1 AND partition = 0", l.topic)
}

// requireLedgerMatches kiểm bất biến của kho: số lần và số bản tin của mỗi cảnh
// báo phải bằng đúng tổng trong sổ bản tin.
func (l *lab) requireLedgerMatches(t *testing.T) {
	t.Helper()
	require.Zero(t, l.number(t, `
		SELECT count(*) FROM alert a
		JOIN (SELECT alert_id, sum(event_count) AS events, count(*) AS messages FROM alert_occurrence GROUP BY alert_id) o USING (alert_id)
		WHERE a.event_count <> o.events OR a.message_count <> o.messages`), "số lần khác tổng trong sổ bản tin")
}

// snapshot trả toàn bộ hồ sơ và danh sách Máy dưới dạng chữ, trừ hai giờ nhận vì
// chúng phụ thuộc lúc chạy. Hai kho có snapshot giống nhau là giống hệt nhau.
func (l *lab) snapshot(t *testing.T) string {
	t.Helper()
	var alerts, agents string
	require.NoError(t, l.admin.QueryRowContext(t.Context(), `
		SELECT coalesce((SELECT jsonb_agg(to_jsonb(a) - 'created_at' - 'last_received_at' ORDER BY a.alert_id) FROM alert a), '[]')::text,
		       coalesce((SELECT jsonb_agg(to_jsonb(m) ORDER BY m.alert_id, m.agent_id, m.group_id) FROM alert_agent m), '[]')::text`).
		Scan(&alerts, &agents))
	return alerts + "\n" + agents
}

// createTopic tạo topic của test với số partition cho trước.
func (l *lab) createTopic(t *testing.T, partitions int32) {
	t.Helper()
	request := kmsg.NewPtrCreateTopicsRequest()
	topic := kmsg.NewCreateTopicsRequestTopic()
	topic.Topic, topic.NumPartitions, topic.ReplicationFactor = l.topic, partitions, 1
	request.Topics = append(request.Topics, topic)
	response, err := request.RequestWith(t.Context(), kafka)
	require.NoError(t, err)
	require.Zero(t, response.Topics[0].ErrorCode, "tạo topic")
}

// blockWrites khoá sổ bản tin để mọi lần ghi bản tin đứng lại. Trả hàm mở khoá;
// test kết thúc thì khoá cũng tự mở.
func (l *lab) blockWrites(t *testing.T) (release func()) {
	t.Helper()
	lock, err := l.admin.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	_, err = lock.ExecContext(t.Context(), "LOCK TABLE alert_occurrence")
	require.NoError(t, err)
	return func() { require.NoError(t, lock.Rollback()) }
}

// waitForBlockedWriter chờ tới khi có một lần ghi đang đứng ở khoá của blockWrites.
func (l *lab) waitForBlockedWriter(t *testing.T) {
	t.Helper()
	eventually(t, func() bool {
		return l.number(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'") == 1
	}, "một lần ghi đứng ở khoá")
}

// recreateTopic xoá topic của test rồi tạo lại topic trống cùng tên.
func (l *lab) recreateTopic(t *testing.T) {
	t.Helper()
	rpk(t, "topic", "delete", l.topic)
	kafka.PurgeTopicsFromClient(l.topic) // Client gửi bản ghi cũng nhớ ID của topic cũ.
	l.createTopic(t, 1)
}

// groupMembers trả số thành viên của group khi việc chia partition đã xong, 0 khi
// còn đang chia.
func (l *lab) groupMembers(t *testing.T) int {
	t.Helper()
	request := kmsg.NewPtrDescribeGroupsRequest()
	request.Groups = []string{l.group}
	response, err := request.RequestWith(t.Context(), kafka)
	require.NoError(t, err)
	require.Zero(t, response.Groups[0].ErrorCode)
	if response.Groups[0].State != "Stable" {
		return 0
	}
	return len(response.Groups[0].Members)
}

// rpk chạy lệnh quản trị Redpanda trong container.
func rpk(t *testing.T, args ...string) {
	t.Helper()
	require.NoError(t, execIn(t.Context(), brokerContainer, append([]string{"rpk", "-X", "brokers=" + internalBroker}, args...)...))
}

// send ghi các bản ghi vào topic của test và chờ broker xác nhận. Partition và
// giờ của bản ghi do test đặt sẵn.
func (l *lab) send(t *testing.T, records ...*kgo.Record) {
	t.Helper()
	for _, r := range records {
		r.Topic = l.topic
	}
	require.NoError(t, kafka.ProduceSync(t.Context(), records...).FirstErr())
}

// commitGroup đặt offset mà Redpanda nhớ cho group, khi group không có thành viên.
func (l *lab) commitGroup(t *testing.T, offset int64) {
	t.Helper()
	request := kmsg.NewPtrOffsetCommitRequest()
	request.Group, request.Generation = l.group, -1 // -1: sửa từ bên ngoài, không phải một thành viên của group.
	topic := kmsg.NewOffsetCommitRequestTopic()
	topic.Topic = l.topic
	partition := kmsg.NewOffsetCommitRequestTopicPartition()
	partition.Offset = offset
	topic.Partitions = append(topic.Partitions, partition)
	request.Topics = append(request.Topics, topic)
	response, err := request.RequestWith(t.Context(), kafka)
	require.NoError(t, err)
	require.Zero(t, response.Topics[0].Partitions[0].ErrorCode, "đặt offset của group")
}

// groupOffset trả offset mà Redpanda nhớ cho partition 0 của group, -1 khi không có.
func (l *lab) groupOffset(t *testing.T) int64 {
	t.Helper()
	request := kmsg.NewPtrOffsetFetchRequest()
	request.Group = l.group
	topic := kmsg.NewOffsetFetchRequestTopic()
	topic.Topic, topic.Partitions = l.topic, []int32{0}
	request.Topics = append(request.Topics, topic)
	group := kmsg.NewOffsetFetchRequestGroup() // Broker mới đọc danh sách group thay cho hai trường trên.
	group.Group = l.group
	groupTopic := kmsg.NewOffsetFetchRequestGroupTopic()
	groupTopic.Topic, groupTopic.Partitions = l.topic, []int32{0}
	group.Topics = append(group.Topics, groupTopic)
	request.Groups = append(request.Groups, group)
	response, err := request.RequestWith(t.Context(), kafka)
	require.NoError(t, err)
	if len(response.Groups) > 0 {
		require.Zero(t, response.Groups[0].ErrorCode)
		return response.Groups[0].Topics[0].Partitions[0].Offset
	}
	return response.Topics[0].Partitions[0].Offset
}

// consumer là một vòng đọc đang chạy trong test.
type consumer struct {
	*alertmanagement.Consumer
	metrics *prometheus.Registry // Số đo riêng của vòng đọc này.
	stop    func()               // Dừng như lúc dịch vụ tắt và chờ dừng xong. Gọi nhiều lần được.
}

// startConsumer chạy một vòng đọc trên kho, topic và group của test. Tự dừng khi
// test xong.
//
// Tham số:
//   - edit: sửa cấu hình mặc định, ví dụ đổi group hoặc đồng hồ. nil: giữ nguyên.
func (l *lab) startConsumer(t *testing.T, edit func(*alertmanagement.ConsumerOptions)) *consumer {
	t.Helper()
	c := &consumer{metrics: prometheus.NewRegistry()}
	opts := alertmanagement.ConsumerOptions{
		Brokers: brokers, Topic: l.topic, Group: l.group,
		Now: time.Now, Log: logger(t), Metrics: c.metrics,
	}
	if edit != nil {
		edit(&opts)
	}
	var err error
	c.Consumer, err = alertmanagement.NewConsumer(l.store, opts)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background()) // Không dùng t.Context(): nó bị huỷ trước Cleanup, còn test cần tự chọn lúc dừng.
	done := make(chan struct{})
	go func() { defer close(done); c.Run(ctx) }()
	c.stop = sync.OnceFunc(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(waitLimit):
			t.Error("vòng đọc không dừng")
		}
	})
	t.Cleanup(c.stop)
	return c
}

// count trả giá trị một bộ đếm của vòng đọc, cộng mọi chuỗi có đủ các nhãn cho
// trước ("tên=giá trị").
func (c *consumer) count(t *testing.T, name string, labels ...string) int {
	t.Helper()
	families, err := c.metrics.Gather()
	require.NoError(t, err)
	total := 0.0
	for _, family := range families {
		if family.GetName() != name {
			continue
		}
		for _, m := range family.GetMetric() {
			var have []string
			for _, l := range m.GetLabel() {
				have = append(have, l.GetName()+"="+l.GetValue())
			}
			if !slices.ContainsFunc(labels, func(l string) bool { return !slices.Contains(have, l) }) {
				total += m.GetCounter().GetValue()
			}
		}
	}
	return int(total)
}

// moved trả số lần vòng đọc phải vào lại group vì vị trí trong kho bị đổi.
func (c *consumer) moved(t *testing.T) int { return c.count(t, "edr_alert_position_moved_total") }

// processed trả số bản ghi vòng đọc đã xử lý xong, mọi kết quả.
func (c *consumer) processed(t *testing.T) int { return c.count(t, "edr_alert_messages_total") }

// eventually chờ tới khi condition đúng, trần waitLimit. Không dùng
// require.Eventually vì nó gọi condition ở goroutine khác, mà condition của gói
// này có require: hỏng ở goroutine khác thì test treo tới hết hạn thay vì dừng.
func eventually(t *testing.T, condition func() bool, what string) {
	t.Helper()
	for deadline := time.Now().Add(waitLimit); !condition(); time.Sleep(pollEvery) {
		if time.Now().After(deadline) {
			require.FailNow(t, "quá hạn chờ: "+what)
		}
	}
}

// Định danh cố định của các bản tin thử.
var (
	ruleID  = uuid.MustParse("0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e5f")
	groupA  = uuid.MustParse("3b0e5a7c-1d2f-4c3b-9a8e-7f6d5c4b3a21")
	groupB  = uuid.MustParse("9c1d2e3f-4a5b-4c6d-8e7f-0a1b2c3d4e5f")
	baseDay = time.Date(2026, 12, 21, 2, 0, 0, 0, time.UTC) // Giờ phát sinh mặc định.
)

// agentID trả ID cố định của bản cài thứ n.
func agentID(n int) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceOID, fmt.Appendf(nil, "agent-%d", n))
}

// alertID trả ID cố định của cảnh báo thứ n.
func alertID(n int) alertcontract.AlertID {
	return alertcontract.NewAlertID(ruleID, baseDay, fmt.Sprintf(`["198.51.100.%d"]`, n))
}

// newMessage trả một bản tin hợp lệ của cảnh báo thứ n: một sự kiện trên bản cài 1.
// Mỗi lần gọi có OccurrenceID mới. edit sửa các trường cần thử, nil thì giữ nguyên.
//
// Bản tin đi qua Encode và Decode, nên đúng là thứ vòng đọc nhận được từ topic.
func newMessage(t *testing.T, n int, edit func(*alertcontract.Message)) alertcontract.Message {
	t.Helper()
	m, err := alertcontract.Decode(newRecord(t, n, edit))
	require.NoError(t, err)
	return m
}

// newRecord là newMessage ở dạng bản ghi Kafka, sẵn sàng gửi lên topic.
func newRecord(t *testing.T, n int, edit func(*alertcontract.Message)) *kgo.Record {
	t.Helper()
	m := alertcontract.Message{
		OccurrenceID: uuid.New(), AlertID: alertID(n), Source: alertcontract.SourceRule,
		RuleID: ruleID, RuleVersion: 1, Title: "Đăng nhập sai nhiều lần", Description: "Mô tả bản 1", Attacks: []string{"T1110"},
		Severity: alertcontract.SeverityMedium, RiskScore: 40,
		EntityFields: []string{"src_endpoint.ip"}, EntityValue: fmt.Sprintf("198.51.100.%d", n),
		Count: 1, FirstSeen: baseDay, LastSeen: baseDay, CreatedAt: baseDay,
		Agents: []alertcontract.Agent{{ID: agentID(1), GroupID: groupA, Hostname: "KT-01", LastSeen: baseDay}},
	}
	if edit != nil {
		edit(&m)
	}
	value, err := alertcontract.Encode(m)
	require.NoError(t, err)
	return alertcontract.NewRecord(m.AlertID, value)
}
