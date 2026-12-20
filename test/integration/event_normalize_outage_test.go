package integration

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
)

// destinationOutage là thời gian test tắt ghi một đích của Event normalize.
// Phải dài hơn message.timeout.ms mặc định của librdkafka (300000 ms = 5
// phút): với mặc định đó, bản ghi chờ ghi hết hạn, Vector đánh dấu lỗi giao
// và Kafka source commit vượt qua chúng khi bản ghi sau ghi được (Vector
// #24543), tức là mất dữ liệu. 20 giây dư để chắc lần quét hết hạn của
// librdkafka (mỗi giây một lần) đã chạy qua mốc 5 phút.
const destinationOutage = 5*time.Minute + 20*time.Second

// outageFixture là một Event normalize với broker riêng, để test tắt được
// partition của một đích mà không ảnh hưởng test khác của gói.
type outageFixture struct {
	bus     eventBus    // Broker riêng; test tắt và bật partition trên đó.
	brokers []string    // Địa chỉ broker cho producer và reader của test.
	client  *kgo.Client // Client đọc offset đã commit của edr-event-normalize.
	agentID string      // Agent giả lập, cũng là key của bản ghi nguồn.
	items   [][]byte    // Byte bốn bản ghi telemetry hợp lệ, seq 1..4.
}

// startOutageFixture dựng broker riêng và Event normalize với cấu hình đóng
// gói trong image, không sửa dòng nào, để test kiểm đúng librdkafka_options
// của các sink. Trả fixture; lỗi dựng broker hay container làm test dừng.
//
// Tham số:
//   - t:   test đang chạy; Cleanup dọn broker, container và client.
//   - ctx: hạn của cả test, dùng khi dựng container.
func startOutageFixture(t *testing.T, ctx context.Context) *outageFixture {
	t.Helper()
	// Trần 2 MiB như lab để preflight nhận cấu hình đóng gói.
	bus, stopBus, err := startEventBrokerWith(ctx, normcontract.DLQMaxMessageBytes)
	require.NoError(t, err)
	t.Cleanup(stopBus)
	normalize, err := startEventNormalize(ctx, bus)
	require.NoError(t, err)
	t.Cleanup(func() { _ = testcontainers.TerminateContainer(normalize.container) })
	brokers := []string{bus.addr}
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	require.NoError(t, err)
	t.Cleanup(client.Close)
	return &outageFixture{bus: bus, brokers: brokers, client: client, agentID: uuid.NewString(), items: telemetryItems(t, 1, 4)}
}

// record dựng bản ghi agent.events.raw chứa một envelope một phần tử cho seq
// (1..4) của Agent, key agent_id như Gateway ghi. item là byte của phần tử:
// f.items[seq-1] cho bản hợp lệ, hoặc byte đã sửa để đi DLQ.
func (f *outageFixture) record(t *testing.T, seq int64, item []byte) *kgo.Record {
	t.Helper()
	epoch := make([]byte, 16)
	copy(epoch, f.agentID)
	// Nhóm ngẫu nhiên và giờ nhận hiện tại: test không so hai trường này.
	value, err := proto.Marshal(rawEnvelope(f.agentID, uuid.NewString(), "KT-05", epoch, time.Now().UnixMilli(), seq, [][]byte{item}))
	require.NoError(t, err)
	return &kgo.Record{Topic: rawcontract.Topic, Key: []byte(f.agentID), Value: value}
}

// partitions bật ("enable") hoặc tắt ("disable") mọi partition của topic qua
// Admin API của Redpanda. Partition tắt không nhận ghi; producer nhận lỗi tạm
// thời và tự gửi lại, giống lúc leader chưa sẵn sàng.
func (f *outageFixture) partitions(t *testing.T, ctx context.Context, action, topic string) {
	t.Helper()
	require.NoError(t, execBroker(ctx, f.bus.broker, "rpk", "cluster", "partitions", action, topic, "--all"))
}

// holdThroughOutage giữ đích tắt trong destinationOutage và mỗi 2 giây đọc
// offset đã commit từ broker. Offset commit tới đúng stuck là đã xác nhận bản
// ghi trước, chưa xác nhận bản ghi ở stuck; lớn hơn là đã bỏ qua bản ghi chưa
// tới đích, nên test hỏng ngay.
func (f *outageFixture) holdThroughOutage(t *testing.T, ctx context.Context, stuck int64, destination string) {
	t.Helper()
	for deadline := time.Now().Add(destinationOutage); time.Now().Before(deadline); time.Sleep(2 * time.Second) {
		committed := normalizeCommitted(t, ctx, f.client)
		require.LessOrEqual(t, committed, stuck,
			"offset commit %d vượt bản ghi chưa ghi %s ở offset %d", committed, destination, stuck)
	}
}

// Quyết định người dùng 20/12/2026 (spec Further Notes, "Thử lại khi Vector
// ghi Kafka"): sink events.norm thử lại không giới hạn để giữ offset nguồn.
// Test tắt mọi partition của events.norm lâu hơn hạn mặc định cũ của
// librdkafka trong khi agent.events.raw vẫn đọc được. Trong lúc tắt, offset
// Event normalize đã commit không lần nào vượt bản ghi đầu tiên chưa ghi.
// Bật lại thì hai bản ghi đang chờ lên events.norm, không mất bản nào, và
// offset đi tiếp qua bản ghi mới.
func TestEventNormalizeHoldsOffsetWhileEventsNormUnwritable(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
	defer cancel()
	f := startOutageFixture(t, ctx)

	first := produceTo(t, f.brokers, f.record(t, 1, f.items[0]))
	waitNormalizeCommitted(t, ctx, f.client, first[0]+1)
	f.partitions(t, ctx, "disable", normcontract.Topic)
	stuck := produceTo(t, f.brokers, f.record(t, 2, f.items[1]), f.record(t, 3, f.items[2]))
	f.holdThroughOutage(t, ctx, stuck[0], normcontract.Topic)
	f.partitions(t, ctx, "enable", normcontract.Topic)
	// Bản ghi mới sau khi bật lại: với hạn mặc định cũ, chính bản này đẩy
	// offset vượt hai bản ghi đã hết hạn.
	last := produceTo(t, f.brokers, f.record(t, 4, f.items[3]))
	waitNormalizeCommitted(t, ctx, f.client, last[0]+1)
	require.Eventually(t, func() bool {
		return len(readTopic(t, f.brokers, normcontract.Topic, f.agentID, 0)) == 4
	}, 60*time.Second, 500*time.Millisecond, "cả bốn sự kiện lên events.norm, kể cả hai bản chờ lúc tắt ghi")
	require.Len(t, readTopic(t, f.brokers, normcontract.Topic, f.agentID, 0), 4, "không ghi trùng sự kiện")
}

// Ticket 06 (DLQ tạm thời không ghi được thì giữ offset) và quyết định người
// dùng 20/12/2026 cho sink events.raw.dlq. Bản ghi 2 có Authentication thiếu
// kết quả nên đi DLQ; bản 3 hợp lệ vẫn lên events.norm trong lúc DLQ tắt.
// Kafka source xác nhận theo thứ tự offset, nên offset không vượt bản 2 dù bản
// 3 đã tới đích. Bật lại thì DLQ có đúng một bản ghi: lỗi của cả đích không
// thành vòng thử lại tạo bản sao.
func TestEventNormalizeHoldsOffsetWhileDLQUnwritable(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
	defer cancel()
	f := startOutageFixture(t, ctx)
	var broken uplink.TelemetryItemV1
	require.NoError(t, proto.Unmarshal(f.items[1], &broken))
	// OUTCOME_UNSPECIFIED không ánh xạ được sang status_id OCSF (status_id 0):
	// phần tử vào DLQ với mã AUTH_STATUS_UNSUPPORTED.
	broken.GetAuthentication().Outcome = uplink.AuthenticationV1_OUTCOME_UNSPECIFIED
	brokenItem, err := proto.MarshalOptions{Deterministic: true}.Marshal(&broken)
	require.NoError(t, err)

	first := produceTo(t, f.brokers, f.record(t, 1, f.items[0]))
	waitNormalizeCommitted(t, ctx, f.client, first[0]+1)
	f.partitions(t, ctx, "disable", normcontract.DLQTopic)
	stuck := produceTo(t, f.brokers, f.record(t, 2, brokenItem), f.record(t, 3, f.items[2]))
	f.holdThroughOutage(t, ctx, stuck[0], normcontract.DLQTopic)
	f.partitions(t, ctx, "enable", normcontract.DLQTopic)
	last := produceTo(t, f.brokers, f.record(t, 4, f.items[3]))
	waitNormalizeCommitted(t, ctx, f.client, last[0]+1)
	require.Eventually(t, func() bool {
		return len(readTopic(t, f.brokers, normcontract.DLQTopic, f.agentID, 0)) == 1
	}, 60*time.Second, 500*time.Millisecond, "bản ghi lỗi chờ lúc DLQ tắt vào DLQ sau khi bật lại")
	require.Len(t, readTopic(t, f.brokers, normcontract.DLQTopic, f.agentID, 0), 1, "đúng một bản ghi DLQ, không bản sao")
	require.Len(t, readTopic(t, f.brokers, normcontract.Topic, f.agentID, 0), 3, "ba bản hợp lệ lên events.norm")
}
