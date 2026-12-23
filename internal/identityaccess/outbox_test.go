package identityaccess

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/netip"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// openIAMTestDB dựng PostgreSQL tạm với migration thật. Trả pool chủ bảng và
// hàm mở pool mới bằng role runtime để kiểm cả quyền lẫn dữ liệu qua restart.
func openIAMTestDB(t *testing.T) (*sql.DB, func() *sql.DB) {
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
	_, err = owner.ExecContext(ctx, `CREATE ROLE identity_access_runtime LOGIN PASSWORD 'iam-outbox-test'`)
	require.NoError(t, err)
	require.NoError(t, Migrate(ctx, owner, []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}))
	runtimeURL, err := url.Parse(dsn)
	require.NoError(t, err)
	runtimeURL.User = url.UserPassword("identity_access_runtime", "iam-outbox-test")
	return owner, func() *sql.DB {
		t.Helper()
		db, err := postgres.Open(ctx, runtimeURL.String())
		require.NoError(t, err)
		t.Cleanup(func() { _ = db.Close() })
		return db
	}
}

// alertTestBroker dựng một broker tạm và trả địa chỉ Kafka ngẫu nhiên qua Docker.
// Listener thứ hai cho rpk trong container nhận metadata dùng được từ bên trong.
func alertTestBroker(t *testing.T) (string, func(...string)) {
	t.Helper()
	ctx := t.Context()
	broker, err := testcontainers.Run(ctx, "redpandadata/redpanda:v26.3.1",
		testcontainers.WithExposedPorts("9092/tcp"),                     // Docker cấp cổng host ngẫu nhiên.
		testcontainers.WithWaitStrategy(wait.ForMappedPort("9092/tcp")), // Cần cổng thật trước khi broker chạy.
		testcontainers.WithEntrypoint("/bin/sh", "-ec"),
		// --reactor-backend=epoll: backend mặc định linux-aio giữ khoảng 11
		// nghìn slot AIO của kernel cho mỗi broker, mà fs.aio-max-nr mặc định
		// là 65536. make test chạy gói này cùng lúc với test/integration, nơi
		// nhiều test song song cũng dựng broker; khi cạn slot, Redpanda thoát
		// ngay với "Could not setup Async I/O". Epoll chỉ giữ 1024 slot cho đĩa.
		// Xem redpandaReactorFlag trong test/integration/event_bus_test.go.
		testcontainers.WithCmd(`
			while [ ! -f /tmp/kafka-advertised ]; do sleep 0.1; done
			exec rpk redpanda start --mode=dev-container --smp=1 --memory=512M --check=false --reactor-backend=epoll \
			  --kafka-addr internal://0.0.0.0:9093,external://0.0.0.0:9092 \
			  --advertise-kafka-addr "internal://127.0.0.1:9093,external://$(cat /tmp/kafka-advertised)"
		`),
	)
	testcontainers.CleanupContainer(t, broker)
	require.NoError(t, err)
	// Image khai báo nhiều cổng; lấy đúng cổng Kafka đã ánh xạ.
	addr, err := broker.PortEndpoint(ctx, "9092/tcp", "")
	require.NoError(t, err)
	run := func(args ...string) {
		t.Helper()
		code, stdout, err := broker.Exec(ctx, args)
		require.NoError(t, err)
		if code != 0 {
			output, _ := io.ReadAll(stdout)
			t.Fatalf("lệnh Redpanda thất bại (%d): %s", code, output)
		}
	}
	run("/bin/sh", "-ec", `echo "$1" > /tmp/kafka-port && mv /tmp/kafka-port /tmp/kafka-advertised`, "kafka", addr)
	probe, err := newAlertProducer([]string{addr})
	require.NoError(t, err)
	defer probe.Close()
	require.Eventually(t, func() bool {
		ping, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		return probe.Ping(ping) == nil
	}, 30*time.Second, 200*time.Millisecond)
	run("rpk", "cluster", "config", "set", "-X", "admin.hosts=127.0.0.1:9644",
		"write_caching_default=false", "auto_create_topics_enabled=false")
	return addr, run
}

// TestAccountLockOutbox kiểm gửi bù với PostgreSQL và Redpanda thật. Đổi quyền
// đánh dấu tạo đúng điểm lỗi sau ACK, dòng phải chờ tiến trình sau thử lại.
func TestAccountLockOutbox(t *testing.T) {
	ctx := t.Context()
	owner, openRuntime := openIAMTestDB(t)
	addr, brokerExec := alertTestBroker(t)
	userID := uuid.New()
	now := time.Now().UTC().Truncate(time.Second)
	_, err := owner.ExecContext(ctx, `
		INSERT INTO iam_users (id, username, role, password_hash, password_changed_at, must_change_password, created_at)
		VALUES ($1, 'admin-outbox', 'administrator', 'test-fixture', $2, false, $2)
	`, userID, now)
	require.NoError(t, err)

	// Bước tạo dòng dùng chính hàm ghi outbox trong giao dịch Login.
	writer := openRuntime()
	for _, commit := range []bool{false, true} {
		tx, err := writer.BeginTx(ctx, nil)
		require.NoError(t, err)
		require.NoError(t, enqueueAccountLock(ctx, tx, userID, now, now.Add(15*time.Minute)))
		if commit {
			require.NoError(t, tx.Commit())
		} else {
			require.NoError(t, tx.Rollback())
		}
	}
	require.NoError(t, writer.Close()) // Dừng nơi ghi trước khi worker từng gửi lần nào.
	workerDB := openRuntime()
	var id string
	var published sql.NullTime
	checkPublished := func(want bool) {
		t.Helper()
		require.NoError(t, owner.QueryRowContext(ctx, `SELECT published_at FROM iam_alert_outbox WHERE occurrence_id = $1`, id).Scan(&published))
		require.Equal(t, want, published.Valid)
	}
	require.NoError(t, owner.QueryRowContext(ctx, `SELECT occurrence_id FROM iam_alert_outbox`).Scan(&id))
	producer, err := newAlertProducer([]string{addr})
	require.NoError(t, err)
	// Broker chưa có topic và không tự tạo. Lần gửi thất bại phải giữ dòng chờ.
	attempt, cancel := context.WithTimeout(ctx, 2*time.Second)
	sent, err := publishNextAlert(attempt, workerDB, producer, []string{})
	cancel()
	producer.Close()
	require.Error(t, err)
	require.False(t, sent)
	checkPublished(false)
	brokerExec("rpk", "topic", "create", "-X", "brokers=127.0.0.1:9093", "--partitions", "1", "--replicas", "1", alertTopic)

	consumer, err := kgo.NewClient(kgo.SeedBrokers(addr), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		alertTopic: {0: kgo.NewOffset().AtStart()}, // Một partition, đọc từ đầu để đối chiếu ID cùng các offset.
	}))
	require.NoError(t, err)
	t.Cleanup(consumer.Close)
	// readRecord đọc bản ghi kế tiếp như Alert Management đọc, qua hợp đồng
	// chung (06.19 mục 3.2).
	readRecord := func() (*kgo.Record, alertcontract.Message) {
		t.Helper()
		fetch, stop := context.WithTimeout(ctx, 10*time.Second)
		defer stop()
		batch := consumer.PollRecords(fetch, 1)
		require.NoError(t, batch.Err())
		require.Len(t, batch.Records(), 1)
		record := batch.Records()[0]
		message, err := alertcontract.Decode(record)
		require.NoError(t, err)
		require.Equal(t, "Tài khoản quản trị bị khoá tạm", message.Title)
		return record, message
	}
	// checkCommon kiểm bản tin khuôn chung của lần khoá tài khoản admin-outbox.
	checkCommon := func(record *kgo.Record, message alertcontract.Message) {
		t.Helper()
		require.NotEmpty(t, record.Headers, "phải là khuôn chung")
		require.Equal(t, message.AlertID.String(), string(record.Key))
		require.Equal(t, alertcontract.SourceSystem, message.Source)
		require.Empty(t, message.Agents, "cảnh báo tài khoản không gắn Máy nào")
		require.Equal(t, []string{"user.uid"}, message.EntityFields)
		require.Equal(t, userID.String(), message.EntityValue)
		require.Equal(t, []alertcontract.Observable{{Name: "user.name", Type: alertcontract.ObservableUser, Value: "admin-outbox"}},
			message.Observables, "cảnh báo mang tên đăng nhập để người đọc không phải tra ID")
	}

	// Giữ quyền khoá hàng bằng một cột khác, chỉ chặn UPDATE published_at.
	_, err = owner.ExecContext(ctx, `
		REVOKE UPDATE (published_at) ON iam_alert_outbox FROM identity_access_runtime;
		GRANT UPDATE (occurred_at) ON iam_alert_outbox TO identity_access_runtime;
	`)
	require.NoError(t, err)
	producer, err = newAlertProducer([]string{addr})
	require.NoError(t, err)
	attempt, cancel = context.WithTimeout(ctx, 10*time.Second)
	sent, err = publishNextAlert(attempt, workerDB, producer, []string{})
	cancel()
	producer.Close()
	require.False(t, sent)
	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, "42501", pgErr.Code)
	checkPublished(false)
	first, event := readRecord() // Broker đã nhận dù mốc DB vẫn trống.
	checkCommon(first, event)
	require.Equal(t, id, event.OccurrenceID.String())
	require.Equal(t, now, event.FirstSeen)

	_, err = owner.ExecContext(ctx, `GRANT UPDATE (published_at) ON iam_alert_outbox TO identity_access_runtime`)
	require.NoError(t, err)
	require.NoError(t, workerDB.Close())
	workerDB = openRuntime()
	producer, err = newAlertProducer([]string{addr})
	require.NoError(t, err)
	t.Cleanup(producer.Close)
	workerCtx, stopWorker := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runAlertPublisher(workerCtx, workerDB, producer, slog.New(slog.DiscardHandler),
			prometheus.NewCounter(prometheus.CounterOpts{Name: "unsendable_test_total", Help: "Test."}))
	}()
	t.Cleanup(stopWorker)
	retry, _ := readRecord()
	require.Greater(t, retry.Offset, first.Offset)
	require.Equal(t, first.Value, retry.Value)
	require.Eventually(t, func() bool {
		var marked bool
		return owner.QueryRowContext(ctx, `SELECT published_at IS NOT NULL FROM iam_alert_outbox WHERE occurrence_id = $1`, id).Scan(&marked) == nil && marked
	}, 5*time.Second, 100*time.Millisecond)

	tx, err := workerDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	require.NoError(t, enqueueAccountLock(ctx, tx, userID, now.Add(16*time.Minute), now.Add(31*time.Minute)))
	require.NoError(t, tx.Commit())
	record, next := readRecord()
	checkCommon(record, next)
	require.NotEqual(t, event.OccurrenceID, next.OccurrenceID)

	// Dòng do bản Identity & Access cũ ghi không có username. Còn chờ gửi lúc
	// nâng cấp thì đi theo khuôn cũ, tên đọc từ bảng tài khoản lúc gửi.
	legacyID := uuid.New()
	_, err = owner.ExecContext(ctx, `
		INSERT INTO iam_alert_outbox (occurrence_id, user_id, kind, occurred_at, locked_until)
		VALUES ($1, $2, 'account_temporarily_locked', $3, $4)
	`, legacyID, userID, now.Add(32*time.Minute), now.Add(47*time.Minute))
	require.NoError(t, err)
	record, old := readRecord()
	require.Empty(t, record.Headers, "dòng cũ phải đi theo khuôn cũ")
	require.Equal(t, legacyID.String(), string(record.Key))
	require.Equal(t, legacyID, old.OccurrenceID)
	require.Equal(t, event.Observables, old.Observables)
	var wire accountLockAlert
	require.NoError(t, json.Unmarshal(record.Value, &wire))
	require.Equal(t, now.Add(47*time.Minute), wire.LockedUntil)
	stopWorker()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("worker chưa dừng khi huỷ context")
	}
}
