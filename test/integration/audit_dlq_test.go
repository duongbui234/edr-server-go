// Ca thử đường gửi bản sao kiểm toán của edr-dlq (06.23 mục 8.4) trên
// PostgreSQL và Redpanda thật. Công cụ không chạy nền nên chỉ gửi ở cuối
// replay, rewind và trong lệnh audit-flush. Ca này dùng database và broker
// riêng để số dòng còn chờ xác định được; database dùng chung của lab còn có
// các ca khác ghi.
package integration

import (
	"bytes"
	"context"
	"database/sql"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"

	"github.com/duongbui234/edr-server-go/internal/contract/auditcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/dlq"
)

// startDLQAuditDB dựng PostgreSQL riêng với database kiểm toán của edr-dlq đã
// migrate. Trả pool chủ bảng và chuỗi kết nối của role dlq_runtime.
func startDLQAuditDB(t *testing.T) (owner *sql.DB, runtimeURL string) {
	t.Helper()
	pg, err := tcpostgres.Run(t.Context(), "postgres:16.16-alpine", tcpostgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, pg)
	require.NoError(t, err)
	dsn, err := pg.ConnectionString(t.Context(), "sslmode=disable")
	require.NoError(t, err)
	owner = openTestDB(t, dsn)
	_, err = owner.ExecContext(t.Context(), `CREATE ROLE dlq_runtime LOGIN PASSWORD 'role-test'`)
	require.NoError(t, err)
	require.NoError(t, dlq.Migrate(t.Context(), owner))
	target, err := url.Parse(dsn)
	require.NoError(t, err)
	target.User = url.UserPassword("dlq_runtime", "role-test")
	return owner, target.String()
}

// createTopic tạo topic một partition trên broker riêng của ca thử.
func createTopic(t *testing.T, broker, topic string) {
	t.Helper()
	admin, err := kgo.NewClient(kgo.SeedBrokers(broker))
	require.NoError(t, err)
	defer admin.Close()
	request := kmsg.NewPtrCreateTopicsRequest()
	request.Topics = append(request.Topics, kmsg.CreateTopicsRequestTopic{
		Topic: topic, NumPartitions: 1, ReplicationFactor: 1,
	})
	result, err := request.RequestWith(t.Context(), admin)
	require.NoError(t, err)
	require.Zero(t, result.Topics[0].ErrorCode)
}

// queuedRows đếm dòng còn trong hàng chờ bằng role chủ bảng.
func queuedRows(t *testing.T, owner *sql.DB) (n int) {
	t.Helper()
	require.NoError(t, owner.QueryRowContext(t.Context(), `SELECT count(*) FROM audit_outbox`).Scan(&n))
	return n
}

// TestDLQToolSendsItsAuditCopies: chưa gửi được thì lệnh vẫn thành công, in số
// dòng còn chờ và giữ dòng; gửi được thì cuối replay và audit-flush gửi hết,
// kể cả nhiều hơn một lô.
func TestDLQToolSendsItsAuditCopies(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	owner, runtimeURL := startDLQAuditDB(t)
	broker := enrollmentAlertBroker(t) // Chưa có topic audit: mọi lần gửi đều lỗi.
	createTopic(t, broker, normcontract.DLQTopic)
	// Bản ghi hỏng: replay bỏ qua nó nên chỉ ghi kiểm toán, không ghi gì lên bus.
	produceTo(t, []string{broker}, &kgo.Record{Topic: normcontract.DLQTopic, Value: []byte("không phải envelope")})
	tool := dlqOptions([]string{broker}, runtimeURL, "cli:test-"+uuid.NewString())
	replay := []string{"replay", "--partition", "0", "--from", "0", "--to", "0"}

	output := runDLQ(t, ctx, tool, replay...)
	require.Contains(t, output, "replayed=0 skipped=1 failed=0")
	require.Contains(t, output, "\naudit_pending=3\n", "start, record và finish còn chờ")
	require.Equal(t, 3, queuedRows(t, owner))

	// Rewind bị từ chối (group chưa có mốc) vẫn gửi ở cuối, sau dòng finish.
	var refused bytes.Buffer
	require.Error(t, dlq.Command(ctx, tool, []string{"rewind", "--group", normcontract.ConsumerGroup,
		"--source", rawcontract.Topic + ":0:0"}, &refused))
	require.Equal(t, "audit_pending=5\n", refused.String())

	createAuditTopic(t, broker)
	output = runDLQ(t, ctx, tool, replay...)
	require.NotContains(t, output, "audit_pending", "gửi hết thì không in dòng còn chờ")
	require.Zero(t, queuedRows(t, owner))
	require.Len(t, auditIDsOnTopic(t, broker, 8), 8, "cả dòng của các lần chạy trước")

	// Hơn một lô 100 dòng, do một lần chạy trước để lại.
	const rows = 250
	_, err := owner.ExecContext(ctx, `
		INSERT INTO audit_events (id, occurred_at, service, event_type, actor_type, actor_id, action, object_type,
			outcome, request_id)
		SELECT gen_random_uuid(), now(), 'edr-dlq', 'dlq_replay', 'operator', 'cli:0', 'dlq.replay.record',
			'dlq_record', 'success', gen_random_uuid()
		FROM generate_series(1, $1::int)`, rows)
	require.NoError(t, err)

	// Broker không tới được: lệnh không thất bại và không treo.
	unreachable := tool
	unreachable.Brokers = []string{"127.0.0.1:1"}
	bounded, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	started := time.Now()
	require.Equal(t, "audit-flush pending=250\n", runDLQ(t, bounded, unreachable, "audit-flush"))
	require.Less(t, time.Since(started), 20*time.Second, "dừng ở lô lỗi đầu tiên")
	require.Equal(t, rows, queuedRows(t, owner))

	require.Equal(t, "audit-flush pending=0\n", runDLQ(t, ctx, tool, "audit-flush"))
	require.Zero(t, queuedRows(t, owner))
	require.Len(t, auditIDsOnTopic(t, broker, 8+rows), 8+rows)
}

// auditIDsOnTopic đọc topic audit từ đầu tới khi đủ want ID khác nhau và kiểm
// từng bản tin theo hợp đồng. Trả tập ID đã thấy.
func auditIDsOnTopic(t *testing.T, broker string, want int) map[uuid.UUID]auditcontract.Record {
	t.Helper()
	read := readAuditTopic(t, broker)
	seen := make(map[uuid.UUID]auditcontract.Record, want)
	deadline := time.Now().Add(time.Minute)
	for len(seen) < want {
		message := read(time.Until(deadline))
		require.NotNil(t, message, "mới thấy %d trên %d bản ghi", len(seen), want)
		record, err := auditcontract.Decode(message)
		require.NoError(t, err)
		seen[record.ID] = record
	}
	return seen
}
