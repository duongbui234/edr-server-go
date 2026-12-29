// Ca thử đường gửi bản sao kiểm toán (06.23 mục 8.1–8.4) trên PostgreSQL và
// Redpanda thật. Mỗi ca có database Agent Management riêng: database dùng chung
// của lab còn được các ca khác ghi, mà vòng gửi lấy mọi dòng đang chờ.
package integration

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"

	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/auditcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// auditSourceDB là một database Agent Management mới, chưa có dữ liệu.
type auditSourceDB struct {
	owner   *sql.DB // Superuser của container, sở hữu bảng; gây lỗi và đọc bằng chứng.
	runtime *sql.DB // Role agent_management_runtime, như service.
}

// startAuditSourceDB dựng PostgreSQL riêng, tạo hai role mà migration cấp quyền
// và chạy migration tới phiên bản upTo; 0 là mới nhất.
func startAuditSourceDB(t *testing.T, upTo int64) auditSourceDB {
	t.Helper()
	ctx := t.Context()
	pg, err := tcpostgres.Run(ctx, "postgres:16.16-alpine", tcpostgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, pg)
	require.NoError(t, err)
	dsn, err := pg.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	owner, err := postgres.Open(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = owner.Close() })
	for _, role := range []string{"agent_management_runtime", "agent_management_restore"} {
		_, err = owner.ExecContext(ctx, `CREATE ROLE `+role+` LOGIN PASSWORD 'role-test'`)
		require.NoError(t, err)
	}
	if upTo == 0 {
		require.NoError(t, agentmanagement.Migrate(ctx, owner))
	} else {
		_, err = auditMigrations(t, owner).UpTo(ctx, upTo)
		require.NoError(t, err)
	}
	runtimeURL, err := url.Parse(dsn)
	require.NoError(t, err)
	runtimeURL.User = url.UserPassword("agent_management_runtime", "role-test")
	runtime, err := postgres.Open(ctx, runtimeURL.String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = runtime.Close() })
	return auditSourceDB{owner: owner, runtime: runtime}
}

// auditMigrations mở migration Agent Management từ đĩa để dừng ở phiên bản cũ.
func auditMigrations(t *testing.T, owner *sql.DB) *goose.Provider {
	t.Helper()
	provider, err := goose.NewProvider(goose.DialectPostgres, owner, os.DirFS("../../internal/agentmanagement/migrations"))
	require.NoError(t, err)
	return provider
}

// createToken tạo nhóm rồi một token bằng lệnh CLI thật; thao tác ghi một bản
// ghi kiểm toán enrollment_token.create.
func (d auditSourceDB) createToken(t *testing.T) error {
	t.Helper()
	group := "audit-" + uuid.NewString()
	_, err := d.owner.ExecContext(t.Context(), `INSERT INTO agent_group (group_id, name) VALUES ($1, $2)`, uuid.New(), group)
	require.NoError(t, err)
	_, err = agentmanagement.CreateToken(t.Context(), d.runtime, agentmanagement.TokenSpec{
		Group: group, MaxUses: 1, TTL: time.Hour, CreatedBy: "1000",
	})
	return err
}

// count đọc một số bằng role sở hữu.
func (d auditSourceDB) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, d.owner.QueryRowContext(context.Background(), query, args...).Scan(&n))
	return n
}

// createAuditTopic tạo topic audit một partition như provision.sh.
func createAuditTopic(t *testing.T, broker string) {
	t.Helper()
	admin, err := kgo.NewClient(kgo.SeedBrokers(broker))
	require.NoError(t, err)
	defer admin.Close()
	request := kmsg.NewPtrCreateTopicsRequest()
	request.Topics = append(request.Topics, kmsg.CreateTopicsRequestTopic{
		Topic: auditcontract.Topic, NumPartitions: 1, ReplicationFactor: 1,
	})
	result, err := request.RequestWith(t.Context(), admin)
	require.NoError(t, err)
	require.Zero(t, result.Topics[0].ErrorCode)
}

// readAuditTopic mở consumer từ đầu topic audit. Hàm trả về đọc bản tin record
// kế tiếp trong wait, bỏ qua bản tin mốc; trả nil khi không có gì tới.
func readAuditTopic(t *testing.T, broker string) func(wait time.Duration) *kgo.Record {
	t.Helper()
	return readAuditKind(t, broker, auditcontract.KindRecord)
}

// readAuditMarks như readAuditTopic nhưng đọc mốc đầy đủ của service. Hàm trả
// về đòi có mốc trong wait.
func readAuditMarks(t *testing.T, broker, service string) func(wait time.Duration) auditcontract.Watermark {
	t.Helper()
	read := readAuditKind(t, broker, auditcontract.KindWatermark)
	return func(wait time.Duration) auditcontract.Watermark {
		t.Helper()
		deadline := time.Now().Add(wait)
		for {
			message := read(time.Until(deadline))
			require.NotNil(t, message, "không thấy mốc đầy đủ của %s", service)
			if string(message.Key) != service {
				continue // Topic dùng chung: mốc của nơi khác.
			}
			mark, err := auditcontract.DecodeWatermark(message)
			require.NoError(t, err)
			return mark
		}
	}
}

// readAuditKind đọc topic audit từ đầu, chỉ giữ bản tin loại kind.
func readAuditKind(t *testing.T, broker, kind string) func(wait time.Duration) *kgo.Record {
	t.Helper()
	consumer, err := kgo.NewClient(kgo.SeedBrokers(broker), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		auditcontract.Topic: {0: kgo.NewOffset().AtStart()},
	}))
	require.NoError(t, err)
	t.Cleanup(consumer.Close)
	var buffered []*kgo.Record
	return func(wait time.Duration) *kgo.Record {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), wait)
		defer cancel()
		for len(buffered) == 0 {
			batch := consumer.PollFetches(ctx)
			if ctx.Err() != nil {
				return nil
			}
			require.NoError(t, batch.Err())
			for _, record := range batch.Records() {
				if auditcontract.Kind(record) == kind {
					buffered = append(buffered, record)
				}
			}
		}
		next := buffered[0]
		buffered = buffered[1:]
		return next
	}
}

// startAuditSender chạy vòng gửi như Agent Management: cùng tuỳ chọn producer.
// Trả registry của vòng gửi để đọc số đo.
func startAuditSender(t *testing.T, db *sql.DB, broker string) *prometheus.Registry {
	t.Helper()
	producer, err := kgo.NewClient(kgo.SeedBrokers(broker), kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.AllowIdempotentProduceCancellation())
	require.NoError(t, err)
	registry := prometheus.NewRegistry()
	sender, err := audit.NewSender(db, producer, auditcontract.NewRecord, auditcontract.NewWatermark("agent-management"),
		slog.New(slog.NewTextHandler(io.Discard, nil)), registry)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		sender.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
		producer.Close()
	})
	return registry
}

// metricValue đọc counter hay gauge không nhãn name trong registry.
func metricValue(t *testing.T, registry *prometheus.Registry, name string) float64 {
	t.Helper()
	families, err := registry.Gather()
	require.NoError(t, err)
	for _, family := range families {
		if family.GetName() != name {
			continue
		}
		metric := family.GetMetric()[0]
		if family.GetType() == dto.MetricType_COUNTER {
			return metric.GetCounter().GetValue()
		}
		return metric.GetGauge().GetValue()
	}
	t.Fatalf("không có số đo %s", name)
	return 0
}

// TestAuditCopyWaitsForTheBusAndArrivesOnce: topic chưa gửi được thì thao tác
// vẫn thành công và bản sao nằm trong hàng chờ; gửi được thì tới đúng một lần.
func TestAuditCopyWaitsForTheBusAndArrivesOnce(t *testing.T) {
	d := startAuditSourceDB(t, 0)
	broker := enrollmentAlertBroker(t) // Chưa có topic audit: mọi lần gửi đều lỗi.
	registry := startAuditSender(t, d.runtime, broker)

	require.NoError(t, d.createToken(t))
	require.Equal(t, 1, d.count(t, `SELECT count(*) FROM audit_outbox`))
	require.Eventually(t, func() bool {
		return metricValue(t, registry, "edr_audit_outbox_oldest_seconds") > 1
	}, 10*time.Second, 200*time.Millisecond, "số đo tuổi dòng chờ cũ nhất phải tăng khi chưa gửi được")

	createAuditTopic(t, broker)
	read := readAuditTopic(t, broker)
	message := read(time.Minute) // Vòng gửi thưa dần tới 30 giây một lần.
	require.NotNil(t, message, "bản sao không tới sau khi topic dùng được")
	record, err := auditcontract.Decode(message)
	require.NoError(t, err)
	require.Equal(t, "enrollment_token.create", record.Action)
	require.Equal(t, "agent-management", record.Service)
	require.Equal(t, "operator", record.ActorType)
	require.Equal(t, record.ID.String(), string(message.Key))
	require.Equal(t, 1, d.count(t, `SELECT count(*) FROM audit_events WHERE id = $1`, record.ID))
	require.Eventually(t, func() bool { return d.count(t, `SELECT count(*) FROM audit_outbox`) == 0 },
		10*time.Second, 100*time.Millisecond)
	require.Nil(t, read(3*time.Second), "bản sao không được gửi lần hai")
	require.Zero(t, metricValue(t, registry, "edr_audit_outbox_oldest_seconds"))
}

// TestAuditSenderKeepsOversizedRow: dòng quá cỡ ở lại hàng chờ và được đếm,
// không chặn dòng sau nó.
func TestAuditSenderKeepsOversizedRow(t *testing.T) {
	d := startAuditSourceDB(t, 0)
	broker := enrollmentAlertBroker(t)
	createAuditTopic(t, broker)
	big := uuid.New()
	_, err := d.owner.ExecContext(t.Context(), `
		INSERT INTO audit_events (id, occurred_at, service, event_type, actor_type, actor_id, action, object_type,
			outcome, request_id, details)
		VALUES ($1, now(), 'agent-management', 'test', 'system', 'test', 'oversized', 'audit', 'success', $2,
			jsonb_build_object('filler', repeat('x', 1200000)))`, big, uuid.New())
	require.NoError(t, err)
	require.NoError(t, d.createToken(t)) // Xếp sau dòng quá cỡ.

	registry := startAuditSender(t, d.runtime, broker)
	read := readAuditTopic(t, broker)
	message := read(30 * time.Second)
	require.NotNil(t, message)
	record, err := auditcontract.Decode(message)
	require.NoError(t, err)
	require.Equal(t, "enrollment_token.create", record.Action)
	require.Eventually(t, func() bool {
		return metricValue(t, registry, "edr_audit_outbox_unsendable_total") == 1
	}, 10*time.Second, 100*time.Millisecond)
	require.Equal(t, 1, d.count(t, `SELECT count(*) FROM audit_outbox WHERE audit_id = $1`, big))
	require.Nil(t, read(3*time.Second))
	require.Equal(t, float64(1), metricValue(t, registry, "edr_audit_outbox_unsendable_total"), "chỉ đếm một lần")

	// Dòng kẹt giữ mốc đầy đủ lại ở giờ nó được xếp hàng, nên trang hiện đang trễ.
	var queued time.Time
	require.NoError(t, d.owner.QueryRowContext(t.Context(),
		`SELECT queued_at FROM audit_outbox WHERE audit_id = $1`, big).Scan(&queued))
	mark := readAuditMarks(t, broker, "agent-management")(30 * time.Second)
	require.False(t, mark.CompleteUntil.After(queued), "mốc %s vượt dòng còn kẹt %s", mark.CompleteUntil, queued)
}

// TestAuditSenderWatermarkStopsAtOpenTransaction: một giao dịch ghi còn mở giữ
// complete_until không vượt giờ nó bắt đầu, vì dòng kiểm toán của nó chưa thấy
// được; commit rồi thì mốc kế tiếp, khoảng 10 giây sau, đi qua (06.23 mục 8.5).
func TestAuditSenderWatermarkStopsAtOpenTransaction(t *testing.T) {
	d := startAuditSourceDB(t, 0)
	broker := enrollmentAlertBroker(t)
	createAuditTopic(t, broker)
	ctx := t.Context()
	tx, err := d.runtime.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO audit_events (id, occurred_at, service, event_type, actor_type, actor_id, action, object_type,
			outcome, request_id)
		VALUES ($1, now(), 'agent-management', 'test', 'system', 'test', 'held.open', 'audit', 'success', $2)`,
		uuid.New(), uuid.New())
	require.NoError(t, err)
	var started time.Time
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT transaction_timestamp()`).Scan(&started))

	startAuditSender(t, d.runtime, broker)
	marks := readAuditMarks(t, broker, "agent-management")
	first := marks(30 * time.Second)
	require.True(t, first.AsOf.After(started))
	require.False(t, first.CompleteUntil.After(started), "mốc %s vượt giao dịch còn mở từ %s", first.CompleteUntil, started)
	require.NoError(t, tx.Commit())

	next := marks(30 * time.Second)
	require.True(t, next.CompleteUntil.After(started), "mốc %s chưa qua giao dịch đã commit", next.CompleteUntil)
	// Cả hai mốc là đồng hồ database: khoảng cách giữa chúng là nhịp gửi.
	require.GreaterOrEqual(t, next.AsOf.Sub(first.AsOf), 9*time.Second, "mốc phải cách nhau khoảng 10 giây")
}

// stallConn giả broker nhận yêu cầu rồi không trả lời: khi stalled bật, byte trả
// về bị bỏ. Hạn đọc và Close của kết nối vẫn chạy như thường.
type stallConn struct {
	net.Conn
	stalled *atomic.Bool
}

// Read đọc từ kết nối thật và nuốt dữ liệu khi stalled bật.
func (c stallConn) Read(p []byte) (int, error) {
	for {
		n, err := c.Conn.Read(p)
		if err != nil || !c.stalled.Load() {
			return n, err
		}
	}
}

// TestAuditSenderStopsWhileBrokerIsSilent: broker im lặng giữa chừng thì vòng
// gửi vẫn dừng ngay khi bị huỷ, không chờ hạn của yêu cầu produce; dòng chưa
// được xác nhận ở lại hàng chờ. Tắt máy phải xong trong EDR_SHUTDOWN_TIMEOUT.
func TestAuditSenderStopsWhileBrokerIsSilent(t *testing.T) {
	d := startAuditSourceDB(t, 0)
	broker := enrollmentAlertBroker(t)
	createAuditTopic(t, broker)
	var stalled atomic.Bool
	producer, err := kgo.NewClient(kgo.SeedBrokers(broker), kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.AllowIdempotentProduceCancellation(),
		kgo.Dialer(func(ctx context.Context, network, address string) (net.Conn, error) {
			conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
			if err != nil {
				return nil, err
			}
			return stallConn{Conn: conn, stalled: &stalled}, nil
		}))
	require.NoError(t, err)
	defer producer.Close()
	sender, err := audit.NewSender(d.runtime, producer, auditcontract.NewRecord, auditcontract.NewWatermark("agent-management"),
		slog.New(slog.NewTextHandler(io.Discard, nil)), prometheus.NewRegistry())
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	require.NoError(t, d.createToken(t))
	go func() {
		defer close(done)
		sender.Run(ctx)
	}()
	read := readAuditTopic(t, broker)
	require.NotNil(t, read(30*time.Second))
	require.Eventually(t, func() bool { return d.count(t, `SELECT count(*) FROM audit_outbox`) == 0 },
		10*time.Second, 100*time.Millisecond)
	// Mốc đầy đủ đầu tiên đi ngay sau khi lô đầu commit, tức là sau lúc hàng chờ vừa rỗng. Chờ nó lên topic rồi chờ
	// producer nhận xong xác nhận: làm broker im sớm hơn thì câu trả lời bị nuốt là của mốc, vòng gửi kẹt ở đó và dòng
	// thứ hai không bao giờ được gửi. Mốc kế cách 10 giây nên không chen vào phần dưới.
	readAuditMarks(t, broker, "agent-management")(30 * time.Second)
	require.NoError(t, producer.Flush(t.Context()))

	stalled.Store(true)
	require.NoError(t, d.createToken(t))
	require.NotNil(t, read(30*time.Second), "broker đã nhận bản thứ hai, chỉ câu trả lời bị mất")
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("vòng gửi còn chờ broker sau khi bị huỷ")
	}
	require.Equal(t, 1, d.count(t, `SELECT count(*) FROM audit_outbox`), "chưa có xác nhận thì không được xoá")
}

// TestAgentManagementRunSendsAuditCopies: service thật tự chạy vòng gửi.
// Database của lab dùng chung nên chỉ chờ đúng bản ghi mà ca này thêm vào.
func TestAgentManagementRunSendsAuditCopies(t *testing.T) {
	l := startLab(t)
	l.stopAgentManagement()
	broker := enrollmentAlertBroker(t)
	createAuditTopic(t, broker)
	marker := uuid.New()
	_, err := managementOwnerDB.ExecContext(t.Context(), `
		INSERT INTO audit_events (id, occurred_at, service, event_type, actor_type, actor_id, action, object_type,
			outcome, request_id)
		VALUES ($1, now(), 'agent-management', 'test', 'system', 'test', 'run.wiring', 'audit', 'success', $2)`,
		marker, uuid.New())
	require.NoError(t, err)

	cfg := l.managementConfig
	cfg.KafkaBrokers = []string{broker}
	startEnrollmentAlertService(t, cfg)
	read := readAuditTopic(t, broker)
	deadline := time.Now().Add(time.Minute)
	for {
		message := read(time.Until(deadline))
		require.NotNil(t, message, "Run không gửi bản sao kiểm toán")
		if string(message.Key) == marker.String() {
			break
		}
	}
	readAuditMarks(t, broker, mtls.AgentManagement)(30 * time.Second)
}

// TestAuditOutboxFollowsAuditWrites: mọi role được ghi kiểm toán đều xếp hàng;
// ghi hay xếp hàng lỗi thì thao tác bị huỷ; role chạy không tự chèn hay sửa
// được bản tin.
func TestAuditOutboxFollowsAuditWrites(t *testing.T) {
	d := startAuditSourceDB(t, 0)
	ctx := t.Context()

	t.Run("lệnh phục hồi sau khôi phục cũng xếp hàng", func(t *testing.T) {
		conn, err := d.owner.Conn(ctx)
		require.NoError(t, err)
		defer func() { _ = conn.Close() }()
		_, err = conn.ExecContext(ctx, `SET ROLE agent_management_restore`)
		require.NoError(t, err)
		id := uuid.New()
		_, err = conn.ExecContext(ctx, `
			INSERT INTO audit_events (id, occurred_at, service, event_type, actor_type, actor_id, action, object_type,
				outcome, request_id)
			VALUES ($1, now(), 'agent-management', 'receive_hold', 'operator', '1000', 'receive_hold.restore', 'agent',
				'success', $2)`, id, uuid.New())
		require.NoError(t, err)
		_, err = conn.ExecContext(ctx, `RESET ROLE`)
		require.NoError(t, err)
		require.Equal(t, 1, d.count(t, `SELECT count(*) FROM audit_outbox WHERE audit_id = $1 AND record->>'id' = $1::text`, id))
	})

	t.Run("role chạy không tự chèn hay sửa bản tin", func(t *testing.T) {
		for _, statement := range []string{
			`INSERT INTO audit_outbox (audit_id, record) VALUES (gen_random_uuid(), '{}')`,
			`UPDATE audit_outbox SET record = '{}'`,
			`TRUNCATE audit_outbox`,
		} {
			_, err := d.runtime.ExecContext(ctx, statement)
			var denied *pgconn.PgError
			require.ErrorAs(t, err, &denied, statement)
			require.Equal(t, "42501", denied.Code, statement)
		}
	})

	for _, table := range []string{"audit_events", "audit_outbox"} {
		t.Run("chèn vào "+table+" lỗi thì thao tác bị huỷ", func(t *testing.T) {
			queued := d.count(t, `SELECT count(*) FROM audit_outbox`)
			tokens := d.count(t, `SELECT count(*) FROM enrollment_token`)
			// NOT VALID: chỉ chặn dòng mới, dữ liệu có sẵn giữ nguyên.
			_, err := d.owner.ExecContext(ctx, `ALTER TABLE `+table+` ADD CONSTRAINT refuse CHECK (false) NOT VALID`)
			require.NoError(t, err)
			defer func() {
				_, err := d.owner.ExecContext(context.Background(), `ALTER TABLE `+table+` DROP CONSTRAINT refuse`)
				require.NoError(t, err)
			}()
			require.Error(t, d.createToken(t))
			require.Equal(t, queued, d.count(t, `SELECT count(*) FROM audit_outbox`))
			require.Equal(t, tokens, d.count(t, `SELECT count(*) FROM enrollment_token`))
		})
	}
}

// TestAuditBackfillQueuesOldRecords: bản ghi có trước nâng cấp được xếp hàng
// đúng một lần (người dùng, 24/12/2026).
func TestAuditBackfillQueuesOldRecords(t *testing.T) {
	d := startAuditSourceDB(t, 21) // Lược đồ của Đợt 3.
	ctx := t.Context()
	old := uuid.New()
	_, err := d.owner.ExecContext(ctx, `
		INSERT INTO audit_events (id, occurred_at, service, event_type, actor_type, actor_id, action, object_type,
			outcome, request_id)
		VALUES ($1, now() - interval '30 days', 'agent-management', 'test', 'system', 'test', 'before.upgrade', 'audit',
			'success', $2)`, old, uuid.New())
	require.NoError(t, err)

	require.NoError(t, agentmanagement.Migrate(ctx, d.owner))

	var action string
	require.NoError(t, d.owner.QueryRowContext(ctx, `SELECT record->>'action' FROM audit_outbox WHERE audit_id = $1`, old).Scan(&action))
	require.Equal(t, "before.upgrade", action)
	require.Equal(t, 1, d.count(t, `SELECT count(*) FROM audit_outbox`))
	// Giờ xếp hàng là giờ của bản ghi: mốc đầy đủ lấy dòng chờ cũ nhất, nên khi
	// đang gửi bù, trang không báo đầy đủ tới lúc nâng cấp (06.23 mục 8.5).
	require.Equal(t, 1, d.count(t, `SELECT count(*) FROM audit_outbox o JOIN audit_events e ON e.id = o.audit_id
		WHERE o.queued_at = e.occurred_at`))
}
