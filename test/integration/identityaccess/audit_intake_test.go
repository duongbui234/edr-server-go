// Ca thử bên đọc topic audit của Identity & Access (06.23 mục 8.6, 8.10) trên
// PostgreSQL và Redpanda thật: kho gom loại bản gửi lại, giữ bản tin hỏng, và
// không báo offset khi chưa ghi được.
package identityaccess_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"

	"github.com/duongbui234/edr-server-go/internal/contract/auditcontract"
	"github.com/duongbui234/edr-server-go/internal/identityaccess"
)

// startAuditBroker dựng Redpanda tạm có topic audit một partition như
// provision.sh, và trả địa chỉ Kafka mà test dùng được.
func startAuditBroker(t *testing.T) string {
	t.Helper()
	ctx := t.Context()
	container, err := testcontainers.Run(ctx, "redpandadata/redpanda:v26.3.1",
		testcontainers.WithExposedPorts("9092/tcp"),
		testcontainers.WithWaitStrategy(wait.ForMappedPort("9092/tcp")),
		testcontainers.WithEntrypoint("/bin/sh", "-ec"),
		// epoll: nhiều broker test chạy song song thì backend mặc định làm cạn
		// slot AIO của kernel.
		testcontainers.WithCmd(`
			while [ ! -f /tmp/kafka-address ]; do sleep 0.1; done
			exec rpk redpanda start --mode=dev-container --smp=1 --memory=512M --check=false --reactor-backend=epoll \
			  --kafka-addr 0.0.0.0:9092 --advertise-kafka-addr "$(cat /tmp/kafka-address)"
		`),
	)
	testcontainers.CleanupContainer(t, container)
	require.NoError(t, err)
	address, err := container.PortEndpoint(ctx, "9092/tcp", "")
	require.NoError(t, err)
	// Ghi rồi đổi tên để shell chỉ thấy địa chỉ đầy đủ.
	exit, _, err := container.Exec(ctx, []string{
		"/bin/sh", "-ec", `echo "$1" > /tmp/kafka-address.tmp && mv /tmp/kafka-address.tmp /tmp/kafka-address`, "kafka", address,
	})
	require.NoError(t, err)
	require.Zero(t, exit)
	admin, err := kgo.NewClient(kgo.SeedBrokers(address))
	require.NoError(t, err)
	defer admin.Close()
	require.Eventually(t, func() bool {
		ping, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		return admin.Ping(ping) == nil
	}, 25*time.Second, 200*time.Millisecond)
	request := kmsg.NewPtrCreateTopicsRequest()
	request.Topics = append(request.Topics, kmsg.CreateTopicsRequestTopic{
		Topic: auditcontract.Topic, NumPartitions: 1, ReplicationFactor: 1,
	})
	result, err := request.RequestWith(ctx, admin)
	require.NoError(t, err)
	require.Zero(t, result.Topics[0].ErrorCode)
	return address
}

// intake là một bên đọc đang chạy trong test.
type intake struct {
	registry *prometheus.Registry // Số đo của riêng lần chạy này.
	stop     func()               // Huỷ và chờ Run trả về; gọi lại không sao.
}

// value đọc counter không nhãn name của lần chạy này.
func (i intake) value(t *testing.T, name string) float64 {
	t.Helper()
	families, err := i.registry.Gather()
	require.NoError(t, err)
	for _, family := range families {
		if family.GetName() == name {
			return family.GetMetric()[0].GetCounter().GetValue()
		}
	}
	t.Fatalf("không có số đo %s", name)
	return 0
}

// startIntake chạy bên đọc bằng role runtime, như identityaccess.Run.
func (c adminTestConsole) startIntake(t *testing.T, broker, group string) intake {
	t.Helper()
	return c.startIntakeWithClock(t, broker, group, time.Now)
}

// startIntakeWithClock như startIntake, với đồng hồ now ghi giờ nhận mốc.
func (c adminTestConsole) startIntakeWithClock(t *testing.T, broker, group string, now func() time.Time) intake {
	t.Helper()
	registry := prometheus.NewRegistry()
	reader, err := identityaccess.NewAuditIntake(c.runtime, identityaccess.AuditIntakeOptions{
		Brokers:      []string{broker},
		Topic:        auditcontract.Topic,
		Group:        group,
		LeaveTimeout: 3 * time.Second,
		Now:          now,
		Log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		Metrics:      registry,
	})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		reader.Run(ctx)
	}()
	stop := func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("bên đọc kiểm toán chưa dừng")
		}
	}
	t.Cleanup(stop)
	return intake{registry: registry, stop: stop}
}

// produceAudit gửi các bản ghi lên topic audit theo đúng thứ tự.
func produceAudit(t *testing.T, broker string, records ...*kgo.Record) {
	t.Helper()
	producer, err := kgo.NewClient(kgo.SeedBrokers(broker), kgo.RequiredAcks(kgo.AllISRAcks()))
	require.NoError(t, err)
	defer producer.Close()
	require.NoError(t, producer.ProduceSync(t.Context(), records...).FirstErr())
}

// auditCopy dựng bản tin record như vòng gửi của service: đủ mọi cột của dòng
// audit_events, cột rỗng là null.
func auditCopy(t *testing.T, id uuid.UUID, service, action string) *kgo.Record {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"id": id, "occurred_at": time.Now().UTC().Format(time.RFC3339), "service": service,
		"event_type": "token", "actor_type": "operator", "actor_id": "1000", "actor_ip": nil, "agent_id": nil,
		"action": action, "object_type": "enrollment_token", "object_id": "token-1", "outcome": "success",
		"reason_code": nil, "operation_reason": nil, "request_id": uuid.New(), "details": map[string]any{"max_uses": 1},
	})
	require.NoError(t, err)
	return auditcontract.NewRecord(id, body)
}

// auditMark dựng bản tin mốc đầy đủ như vòng gửi của service.
func auditMark(t *testing.T, service string, asOf, completeUntil time.Time) *kgo.Record {
	t.Helper()
	record, err := auditcontract.NewWatermark(service)(asOf, completeUntil)
	require.NoError(t, err)
	return record
}

// archived đếm dòng của id trong kho gom.
func (c adminTestConsole) archived(t *testing.T, id uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, c.owner.QueryRowContext(context.Background(),
		`SELECT count(*) FROM audit_archive WHERE id = $1`, id).Scan(&n))
	return n
}

// waitArchived chờ bản ghi id vào kho gom.
func (c adminTestConsole) waitArchived(t *testing.T, id uuid.UUID) {
	t.Helper()
	require.Eventually(t, func() bool { return c.archived(t, id) == 1 }, 30*time.Second, 100*time.Millisecond,
		"bản ghi %s không vào kho gom", id)
}

// rejectCodes trả mã lý do của mọi bản tin bị từ chối, theo vị trí trên topic.
func (c adminTestConsole) rejectCodes(t *testing.T) []string {
	t.Helper()
	rows, err := c.owner.QueryContext(t.Context(), `SELECT error_code FROM audit_archive_reject ORDER BY record_offset, rejected_at`)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	codes := []string{}
	for rows.Next() {
		var code string
		require.NoError(t, rows.Scan(&code))
		codes = append(codes, code)
	}
	require.NoError(t, rows.Err())
	return codes
}

// TestAuditIntakeStoresEachRecordOnce: gửi cùng một bản tin hai lần thì kho gom
// có một dòng, và Administrator thấy nó trên trang cùng bản ghi của Identity &
// Access.
func TestAuditIntakeStoresEachRecordOnce(t *testing.T) {
	c := startAdminTestConsole(t)
	broker := startAuditBroker(t)
	c.startIntake(t, broker, auditcontract.ArchiveGroup)

	first, last := uuid.New(), uuid.New()
	copyOfFirst := auditCopy(t, first, "agent-management", "enrollment_token.create")
	again := auditcontract.NewRecord(first, copyOfFirst.Value)
	produceAudit(t, broker, copyOfFirst, again, auditCopy(t, last, "agent-management", "enrollment_token.revoke"))
	c.waitArchived(t, last)
	require.Equal(t, 1, c.archived(t, first))

	admin := c.login(t, "primary", "primary-password")
	page := c.searchAudit(t, admin, url.Values{"service": {"agent-management"}})
	require.Len(t, page.Items, 2)
	require.Equal(t, "enrollment_token", page.Items[0].ObjectType)
	require.Equal(t, "operator", page.Items[0].ActorType)
	require.JSONEq(t, `{"max_uses":1}`, string(page.Items[0].Details))
	require.Zero(t, page.RejectedCount)
}

// TestAuditIntakeKeepsRejectedMessages: bản tin sai khuôn, bản mạo tên
// identity-access và bản PostgreSQL không nhận vào audit_archive_reject, không
// chặn bản đúng phía sau, và trang nêu số bản bị từ chối. Đọc lại cả topic
// không nhân đôi dòng nào.
func TestAuditIntakeKeepsRejectedMessages(t *testing.T) {
	c := startAdminTestConsole(t)
	broker := startAuditBroker(t)
	reader := c.startIntake(t, broker, auditcontract.ArchiveGroup)

	forged, nul, good := uuid.New(), uuid.New(), uuid.New()
	broken := auditCopy(t, uuid.New(), "agent-management", "enrollment_token.create")
	broken.Value = []byte(`{"id":`)
	produceAudit(t, broker, broken,
		auditCopy(t, forged, "identity-access", "users.create"),
		auditCopy(t, nul, "agent-management", "bad\x00action"), // PostgreSQL không nhận NUL.
		auditCopy(t, good, "agent-management", "enrollment_token.create"))
	c.waitArchived(t, good)
	require.Zero(t, c.archived(t, forged))
	require.Zero(t, c.archived(t, nul))
	require.Equal(t, []string{auditcontract.CodeJSON, auditcontract.CodeService, "DATABASE_REJECTED"}, c.rejectCodes(t))
	require.Equal(t, float64(3), reader.value(t, "edr_audit_archive_rejected_total"))

	admin := c.login(t, "primary", "primary-password")
	require.Equal(t, int64(3), c.searchAudit(t, admin, nil).RejectedCount)

	// Group mới đọc lại topic từ đầu, như khi người vận hành lùi group sau khôi phục.
	reader.stop()
	c.startIntake(t, broker, auditcontract.ArchiveGroup+"-replay")
	after := uuid.New()
	produceAudit(t, broker, auditCopy(t, after, "agent-management", "enrollment_token.revoke"))
	c.waitArchived(t, after)
	require.Len(t, c.rejectCodes(t), 3)
	require.Equal(t, 1, c.archived(t, good))
}

// TestAuditIntakeDoesNotCommitUnstoredRecords: kho gom không ghi được thì bản
// tin không bị từ chối và offset không được báo; lần chạy sau đọc lại nó.
func TestAuditIntakeDoesNotCommitUnstoredRecords(t *testing.T) {
	c := startAdminTestConsole(t)
	broker := startAuditBroker(t)
	_, err := c.owner.ExecContext(t.Context(), `REVOKE INSERT ON audit_archive FROM identity_access_runtime`)
	require.NoError(t, err)
	reader := c.startIntake(t, broker, auditcontract.ArchiveGroup)

	id := uuid.New()
	produceAudit(t, broker, auditCopy(t, id, "agent-management", "enrollment_token.create"))
	require.Eventually(t, func() bool {
		return reader.value(t, "edr_audit_archive_retries_total") >= 2
	}, 30*time.Second, 100*time.Millisecond)
	reader.stop()
	require.Zero(t, c.archived(t, id))
	require.Empty(t, c.rejectCodes(t))

	_, err = c.owner.ExecContext(t.Context(), `GRANT INSERT ON audit_archive TO identity_access_runtime`)
	require.NoError(t, err)
	c.startIntake(t, broker, auditcontract.ArchiveGroup)
	c.waitArchived(t, id)
}

// TestAuditSourcesShowLagAndMissing: trang nêu mốc của sáu nơi gửi. Nơi chưa gửi
// mốc nào là "chưa nhận"; nơi có mốc tụt quá 60 giây (đồng hồ database nguồn)
// hoặc im quá 60 giây (đồng hồ của Identity & Access) là đang trễ (06.23 mục 8.5).
func TestAuditSourcesShowLagAndMissing(t *testing.T) {
	var ahead atomic.Int64 // Đồng hồ thử của Identity & Access chạy nhanh hơn giờ thật chừng này.
	now := func() time.Time { return time.Now().Add(time.Duration(ahead.Load())) }
	c := startAdminTestConsoleWithClock(t, now)
	broker := startAuditBroker(t)
	c.startIntakeWithClock(t, broker, auditcontract.ArchiveGroup, now)
	admin := c.login(t, "primary", "primary-password")

	page := c.searchAudit(t, admin, nil)
	require.Equal(t, []auditSource{
		{Service: "agent-management"}, {Service: "alert-management"}, {Service: "detection-engine"}, {Service: "event-search"},
		{Service: "integration-service"}, {Service: "update-service"},
	}, page.Sources)
	require.Nil(t, page.CompleteUntil)

	// Giờ database nguồn lệch hẳn một ngày: mỗi phép so chỉ được dùng một đồng hồ.
	source := time.Now().Add(-24 * time.Hour).UTC().Truncate(time.Second)
	lagging := source.Add(-61 * time.Second)
	produceAudit(t, broker,
		auditMark(t, "agent-management", source, source),
		auditMark(t, "alert-management", source, source.Add(-60*time.Second)), // Đúng 60 giây chưa trễ.
		auditMark(t, "detection-engine", source, lagging),
		auditMark(t, auditcontract.DLQService, source, source), // edr-dlq không gửi mốc: bản giả.
		auditMark(t, "event-search", source, source.Add(-time.Second)),
		auditMark(t, "integration-service", source, source),
		auditMark(t, "update-service", source, source))
	require.Eventually(t, func() bool {
		page = c.searchAudit(t, admin, nil)
		return page.CompleteUntil != nil
	}, 30*time.Second, 200*time.Millisecond, "trang chưa có đủ mốc của sáu nơi")
	require.True(t, page.CompleteUntil.Equal(lagging), "mốc chung %s phải là mốc nhỏ nhất %s", page.CompleteUntil, lagging)
	require.Equal(t, []bool{false, false, true, false, false, false}, staleFlags(page))
	require.True(t, page.Sources[0].CompleteUntil.Equal(source))
	require.Equal(t, []string{auditcontract.CodeService}, c.rejectCodes(t))

	ahead.Store(int64(61 * time.Second))
	page = c.searchAudit(t, admin, nil)
	require.Equal(t, []bool{true, true, true, true, true, true}, staleFlags(page), "im quá 60 giây thì đang trễ")
	require.True(t, page.CompleteUntil.Equal(lagging), "mốc đã nhận vẫn còn")

	// Mốc mới thay mốc cũ.
	produceAudit(t, broker, auditMark(t, "agent-management", source.Add(time.Minute), source.Add(time.Minute)))
	require.Eventually(t, func() bool {
		page = c.searchAudit(t, admin, nil)
		return !page.Sources[0].Stale
	}, 30*time.Second, 200*time.Millisecond, "mốc mới không thay mốc cũ")
	require.True(t, page.Sources[0].CompleteUntil.Equal(source.Add(time.Minute)))
}

// staleFlags trả cờ đang trễ của các nơi gửi theo thứ tự trên trang.
func staleFlags(page auditPage) []bool {
	flags := make([]bool, len(page.Sources))
	for i, source := range page.Sources {
		flags[i] = source.Stale
	}
	return flags
}
