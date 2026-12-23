package detectionengine_test

import (
	"context"
	"crypto/rand"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
)

// brokerScript khởi động Redpanda một node. Broker chỉ biết cổng trên host sau khi
// container chạy, nên chờ tệp địa chỉ rồi mới khởi động. Listener internal cho rpk
// chạy trong container, listener external cho tiến trình test.
const brokerScript = `while [ ! -f /tmp/kafka-address ]; do sleep 0.1; done
exec rpk redpanda start --mode=dev-container --smp=1 --memory=512M --check=false --reactor-backend=epoll \
  --kafka-addr "internal://0.0.0.0:29092,external://0.0.0.0:9092" \
  --advertise-kafka-addr "internal://127.0.0.1:29092,external://$(cat /tmp/kafka-address)"`

// startSmallBroker dựng Redpanda riêng cho một test, với topic alert chỉ nhận lô tối
// đa maxBytes byte. Container bị xoá khi test xong.
//
// Tham số:
//   - maxBytes: giá trị max.message.bytes của topic, dạng chữ cho rpk.
//
// Trả địa chỉ Kafka nhìn từ host.
func startSmallBroker(t *testing.T, maxBytes string) string {
	t.Helper()
	ctx := t.Context()
	container, err := testcontainers.Run(ctx, "redpandadata/redpanda:v26.3.1",
		testcontainers.WithExposedPorts("9092/tcp"),
		testcontainers.WithWaitStrategy(wait.ForMappedPort("9092/tcp")),
		testcontainers.WithEntrypoint("/bin/sh", "-ec"), testcontainers.WithCmd(brokerScript))
	testcontainers.CleanupContainer(t, container)
	require.NoError(t, err)
	address, err := container.PortEndpoint(ctx, "9092/tcp", "")
	require.NoError(t, err)
	run := func(cmd ...string) (int, string) {
		code, output, err := container.Exec(ctx, cmd, tcexec.Multiplexed())
		require.NoError(t, err)
		out, err := io.ReadAll(output)
		require.NoError(t, err)
		return code, string(out)
	}
	// Ghi tệp tạm rồi đổi tên, để broker không đọc phải địa chỉ ghi dở.
	code, out := run("/bin/sh", "-ec", `echo "$1" >/tmp/kafka-address.tmp && mv /tmp/kafka-address.tmp /tmp/kafka-address`, "sh", address)
	require.Zero(t, code, out)
	require.Eventually(t, func() bool {
		code, _ := run("rpk", "topic", "create", alertcontract.Topic, "-c", "max.message.bytes="+maxBytes, "-X", "brokers=127.0.0.1:29092")
		return code == 0
	}, time.Minute, 500*time.Millisecond, "broker chưa nhận lệnh tạo topic")
	return address
}

// TestPublishOnARealBrokerSkipsOnlyTheOversizedRecord kiểm điều mà các test dùng
// broker giả dựa vào, trên Redpanda và franz-go thật: lỗi quá lớn của lô gộp không
// làm mất các bản cùng lô, và client vẫn gửi tiếp được sau đó.
func TestPublishOnARealBrokerSkipsOnlyTheOversizedRecord(t *testing.T) {
	address := startSmallBroker(t, "8192")
	l := newLab(t, limits)
	l.queue(t, 3)
	poison := l.oldestKeys(t, 1)[0]
	noise := make([]byte, 20_000) // Byte ngẫu nhiên, để nén không kéo bản ghi xuống dưới trần của topic.
	_, _ = rand.Read(noise)       // crypto/rand.Read không trả lỗi.
	l.exec(t, `UPDATE alert_outbox SET payload = $2 WHERE encode(alert_id, 'hex') = $1`, poison, noise)

	// Cùng các lựa chọn với producer của Detection engine (outbox.go).
	producer, err := kgo.NewClient(kgo.SeedBrokers(address), kgo.RequiredAcks(kgo.AllISRAcks()), kgo.AllowIdempotentProduceCancellation())
	require.NoError(t, err)
	t.Cleanup(producer.Close)
	ctx, stop := context.WithTimeout(t.Context(), 30*time.Second)
	defer stop()
	var rejected []ledger.Rejected
	reject := func(r ledger.Rejected) { rejected = append(rejected, r) }

	n, err := l.Publish(ctx, producer.ProduceSync, reject)
	require.NoError(t, err)
	require.Equal(t, 2, n)
	require.Len(t, rejected, 1)
	require.Equal(t, poison, rejected[0].AlertID.String())
	require.Equal(t, "MESSAGE_TOO_LARGE", rejected[0].Code)

	// Một bản tin tới sau vẫn đi qua cùng client.
	l.exec(t, `UPDATE alert_outbox SET published_at = NULL WHERE encode(alert_id, 'hex') <> $1`, poison)
	n, err = l.Publish(ctx, producer.ProduceSync, reject)
	require.NoError(t, err)
	require.Equal(t, 2, n)
	require.Len(t, rejected, 1)
}
