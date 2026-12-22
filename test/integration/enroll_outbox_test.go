package integration

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"

	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/health"
)

// TestEnrollOutboxResumesAfterBrokerAck kiểm cả hai điểm dừng trong ADR 0005
// qua Enroll, Agent Management Run và topic alert trên Redpanda thật.
func TestEnrollOutboxResumesAfterBrokerAck(t *testing.T) {
	ctx := t.Context()
	l := startLab(t)
	id, _ := enrolledAgent(t, l, l.createToken(t, 1))
	// Lab gRPC ghi được outbox nhưng chưa chạy worker. Dừng sau commit,
	// rồi khởi động service đầy đủ với cùng database và khoá.
	l.stopAgentManagement()

	var occurrenceID, machineID string
	var occurredAt time.Time
	var publishedAt sql.NullTime
	require.NoError(t, managementOwnerDB.QueryRowContext(ctx, `
		SELECT occurrence_id, machine_id, occurred_at, published_at FROM agent_alert_outbox
		WHERE agent_id = $1 AND kind = 'agent.enrolled'`, id.AgentID).Scan(&occurrenceID, &machineID, &occurredAt, &publishedAt))
	require.False(t, publishedAt.Valid)

	broker := enrollmentAlertBroker(t)
	consumer, err := kgo.NewClient(kgo.SeedBrokers(broker), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		"alert": {0: kgo.NewOffset().AtStart()}, // Đọc từng bản gửi của cùng lần phát sinh.
	}))
	require.NoError(t, err)
	t.Cleanup(consumer.Close)
	readAlert := func() *kgo.Record {
		t.Helper()
		readCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		for {
			batch := consumer.PollRecords(readCtx, 1)
			require.NoError(t, batch.Err())
			require.Len(t, batch.Records(), 1)
			record := batch.Records()[0]
			if string(record.Key) == occurrenceID {
				return record
			}
		}
	}

	// Khoá chỉ chặn thao tác UPDATE của lần phát sinh đang thử. Worker
	// vẫn gửi được cảnh báo của ca khác dùng cùng database.
	block, err := managementOwnerDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = block.Rollback() }()
	_, err = block.ExecContext(ctx, `SELECT pg_advisory_xact_lock(140005)`)
	require.NoError(t, err)
	_, err = managementOwnerDB.ExecContext(ctx, fmt.Sprintf(`
		CREATE FUNCTION integration_hold_alert_ack() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN PERFORM pg_advisory_xact_lock(140005); RETURN NEW; END $$;
		CREATE TRIGGER integration_hold_alert_ack BEFORE UPDATE OF published_at ON agent_alert_outbox
		FOR EACH ROW WHEN (OLD.occurrence_id = '%s'::uuid) EXECUTE FUNCTION integration_hold_alert_ack()`, occurrenceID))
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := managementOwnerDB.ExecContext(cleanup, `DROP FUNCTION integration_hold_alert_ack() CASCADE`)
		require.NoError(t, err)
	})

	cfg := l.managementConfig
	cfg.KafkaBrokers = []string{broker}
	stop := startEnrollmentAlertService(t, cfg)
	first := readAlert()
	// Worker đợi khoá sau khi broker ACK, trước khi UPDATE kịp ghi mốc.
	require.Eventually(t, func() bool {
		var waiting bool
		return managementOwnerDB.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT FROM pg_locks WHERE locktype = 'advisory' AND objid = 140005 AND NOT granted)`).
			Scan(&waiting) == nil && waiting
	}, 4*time.Second, 20*time.Millisecond)
	stop()
	require.NoError(t, managementOwnerDB.QueryRowContext(ctx, `
		SELECT published_at FROM agent_alert_outbox WHERE occurrence_id = $1`, occurrenceID).Scan(&publishedAt))
	require.False(t, publishedAt.Valid)
	require.NoError(t, block.Rollback())

	startEnrollmentAlertService(t, cfg)
	retry := readAlert()
	require.Greater(t, retry.Offset, first.Offset)
	require.Equal(t, first.Key, retry.Key)
	require.True(t, bytes.Equal(first.Value, retry.Value), "hai lần gửi có payload khác nhau")
	var alert struct {
		OccurrenceID string    `json:"occurrence_id"`
		AgentID      string    `json:"agent_id"`
		MachineID    string    `json:"machine_id"`
		OccurredAt   time.Time `json:"occurred_at"`
		Kind         string    `json:"kind"`
	}
	decoder := json.NewDecoder(bytes.NewReader(first.Value))
	decoder.DisallowUnknownFields() // Nhận đúng các trường cảnh báo cho phép.
	require.NoError(t, decoder.Decode(&alert))
	require.Equal(t, occurrenceID, alert.OccurrenceID)
	require.Equal(t, id.AgentID, alert.AgentID)
	require.Equal(t, machineID, alert.MachineID)
	require.True(t, occurredAt.Equal(alert.OccurredAt))
	require.Equal(t, "agent.enrolled", alert.Kind)
	// Bản ghi thật của Agent Management phải đọc được qua hợp đồng chung, vì
	// Alert Management nâng cấp trước và sẽ gặp khuôn này (06.19 mục 3.2).
	message, err := alertcontract.Decode(first)
	require.NoError(t, err)
	require.Equal(t, occurrenceID, message.OccurrenceID.String())
	require.Equal(t, "Agent mới đăng ký", message.Title)
	require.Equal(t, id.AgentID, message.Agents[0].ID.String())
	require.Equal(t, machineID, message.EntityValue, "khuôn cũ không ghi nhóm nên gộp theo Máy")
	require.Eventually(t, func() bool {
		return managementOwnerDB.QueryRowContext(ctx, `
			SELECT published_at FROM agent_alert_outbox WHERE occurrence_id = $1`, occurrenceID).
			Scan(&publishedAt) == nil && publishedAt.Valid
	}, 5*time.Second, 20*time.Millisecond)
}

// startEnrollmentAlertService chạy Run với cfg của lab, gồm worker gửi.
// Hàm trả về dừng service và đợi các kết nối PostgreSQL, Kafka đóng xong.
func startEnrollmentAlertService(t *testing.T, cfg agentmanagement.Config) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	rt := &app.Runtime{
		Log:     slog.New(slog.DiscardHandler), // Giữ thông tin lab trong tiến trình thử.
		Health:  health.New(),                  // Run đăng ký kiểm tra PostgreSQL.
		Metrics: prometheus.NewRegistry(),      // Mỗi lần khởi động có metric riêng.
	}
	go func() {
		defer close(done)
		if err := agentmanagement.Run(ctx, rt, cfg); err != nil {
			t.Errorf("Agent Management chạy worker: %v", err)
		}
	}()
	stop := func() {
		t.Helper()
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("Agent Management chưa dừng")
		}
	}
	t.Cleanup(stop)
	return stop
}

// enrollmentAlertBroker dựng Redpanda tạm và tạo topic như runtime cần.
// Trả địa chỉ Kafka đã ánh xạ để client trên host nhận được metadata đúng.
func enrollmentAlertBroker(t *testing.T) string {
	t.Helper()
	ctx := t.Context()
	broker, err := testcontainers.Run(ctx, "redpandadata/redpanda:v26.3.1",
		testcontainers.WithExposedPorts("9092/tcp"),
		testcontainers.WithWaitStrategy(wait.ForMappedPort("9092/tcp")),
		testcontainers.WithEntrypoint("/bin/sh", "-ec"),
		// redpandaReactorFlag: broker này chạy cùng lúc với broker của các test
		// song song khác; backend mặc định làm cạn slot AIO của kernel.
		testcontainers.WithCmd(`
			while [ ! -f /tmp/kafka-address ]; do sleep 0.1; done
			exec rpk redpanda start --mode=dev-container --smp=1 --memory=512M --check=false `+redpandaReactorFlag+` \
			  --kafka-addr 0.0.0.0:9092 --advertise-kafka-addr "$(cat /tmp/kafka-address)"
		`),
	)
	testcontainers.CleanupContainer(t, broker)
	require.NoError(t, err)
	addr, err := broker.PortEndpoint(ctx, "9092/tcp", "")
	require.NoError(t, err)
	// Ghi bằng user của broker rồi đổi tên để shell chỉ thấy dữ liệu đầy đủ.
	exit, _, err := broker.Exec(ctx, []string{
		"/bin/sh", "-ec", `echo "$1" > /tmp/kafka-address.tmp && mv /tmp/kafka-address.tmp /tmp/kafka-address`, "kafka", addr,
	})
	require.NoError(t, err)
	require.Zero(t, exit)
	admin, err := kgo.NewClient(kgo.SeedBrokers(addr))
	require.NoError(t, err)
	defer admin.Close()
	require.Eventually(t, func() bool {
		pingCtx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		return admin.Ping(pingCtx) == nil
	}, 25*time.Second, 200*time.Millisecond)
	// Áp cấu hình lab để ACK đợi ghi bền và không tự tạo topic khi gõ sai tên.
	exit, _, err = broker.Exec(ctx, []string{
		"rpk", "cluster", "config", "set", "-X", "admin.hosts=127.0.0.1:9644",
		"write_caching_default=false", "auto_create_topics_enabled=false",
	})
	require.NoError(t, err)
	require.Zero(t, exit)
	request := kmsg.NewPtrCreateTopicsRequest()
	for _, topic := range []string{"alert", agentpresencecontract.Topic, agentpresencecontract.DownlinkTopic} {
		request.Topics = append(request.Topics, kmsg.CreateTopicsRequestTopic{
			Topic:             topic, // Tạo topic trước khi Agent Management chạy.
			NumPartitions:     1,     // So offset trên cùng partition khi gửi lại.
			ReplicationFactor: 1,     // Lab tích hợp chỉ có một broker.
		})
	}
	result, err := request.RequestWith(ctx, admin)
	require.NoError(t, err)
	require.Len(t, result.Topics, len(request.Topics))
	for _, topic := range result.Topics {
		require.Zero(t, topic.ErrorCode, topic.Topic)
	}
	return addr
}
