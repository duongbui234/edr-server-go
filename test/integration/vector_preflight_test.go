package integration

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
)

// TestVectorPreflightRejectsAnUndersizedDLQ chạy đúng lệnh startup với broker
// thật. Sau khi sửa trần, kiểm tra phải thành công trên cùng các topic.
func TestVectorPreflightRejectsAnUndersizedDLQ(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	bus, stop, err := startEventBrokerWith(ctx, 64)
	require.NoError(t, err)
	t.Cleanup(stop)
	env := []string{"EDR_EVENT_NORMALIZE_KAFKA_BROKERS=" + bus.addr}
	out, err := runVectorPreflight(ctx, "event-normalize", env...)
	require.Error(t, err)
	require.Contains(t, out, "events.raw.dlq quá nhỏ")
	require.NoError(t, execBroker(ctx, bus.broker, "rpk", "topic", "alter-config", "-X",
		"brokers="+bus.internalAddr, normcontract.DLQTopic, "--set", "max.message.bytes=2097152"))
	out, err = runVectorPreflight(ctx, "event-normalize", env...)
	require.NoError(t, err, "%s", out)
	out, err = runVectorPreflight(ctx, "event-normalize", append(env, "EDR_VECTOR_KAFKA_MAX_MESSAGE_BYTES=512")...)
	require.Error(t, err)
	require.Contains(t, out, "EDR_VECTOR_KAFKA_MAX_MESSAGE_BYTES quá nhỏ")
}

// TestVectorPreflightChecksClickHouseUsingSinkCredentials kiểm schema đã migrate,
// quyền của chính tài khoản ghi, và lỗi khi bảng đầu vào sai lược đồ.
func TestVectorPreflightChecksClickHouseUsingSinkCredentials(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	bus, stop, err := startEventBroker(ctx)
	require.NoError(t, err)
	t.Cleanup(stop)
	store := startEventStore(t, eventStoreOptions{network: bus.network})
	env := []string{
		"EDR_EVENT_SINK_KAFKA_BROKERS=" + bus.addr,
		"EDR_EVENT_SINK_CLICKHOUSE_ENDPOINT=" + store.httpURL,
		"EDR_EVENT_SINK_CLICKHOUSE_PASSWORD=" + store.sinkPassword,
	}
	out, err := runVectorPreflight(ctx, "event-sink", env...)
	require.NoError(t, err, "%s", out)
	out, err = runVectorPreflight(ctx, "event-sink", append(env, "EDR_EVENT_SINK_CLICKHOUSE_PASSWORD=synthetic-wrong-password")...)
	require.Error(t, err)
	require.Contains(t, out, "ClickHouse")
	require.NotContains(t, out, "synthetic-wrong-password")
	store.queryAsAdmin(t, "ALTER TABLE edr.events_raw ADD COLUMN unapproved UInt8")
	out, err = runVectorPreflight(ctx, "event-sink", env...)
	require.Error(t, err)
	require.Contains(t, out, "lược đồ ClickHouse")
}

// runVectorPreflight gọi binary startup từ mã nguồn của worktree. ctx chặn
// thời gian chạy, stage chọn pipeline và env truyền cấu hình lab tổng hợp.
// Trả đầu ra an toàn của lệnh và mã lỗi của tiến trình nếu có.
func runVectorPreflight(ctx context.Context, stage string, env ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "go", "run", "../../cmd/edr-vector-preflight", stage) // #nosec G204 -- stage là tên pipeline cố định của test.
	// Các broker/kho fixture khởi động không TLS; Compose giữ TLS bắt buộc.
	cmd.Env = append(os.Environ(), "EDR_VECTOR_KAFKA_SECURE=false")
	cmd.Env = append(cmd.Env, env...)
	output, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(output)), err
}
