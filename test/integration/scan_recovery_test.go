package integration

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"

	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/dlq"
)

// TestVectorPreflightRejectsAnUndersizedScanDLQ kiểm startup Event normalize
// từ chối riêng DLQ SCAN quá nhỏ, trong khi topic và DLQ telemetry hợp lệ.
func TestVectorPreflightRejectsAnUndersizedScanDLQ(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	bus, stop, err := startEventBroker(ctx)
	require.NoError(t, err)
	t.Cleanup(stop)
	env := "EDR_EVENT_NORMALIZE_KAFKA_BROKERS=" + bus.addr
	require.NoError(t, execBroker(ctx, bus.broker, "rpk", "topic", "alter-config", "-X",
		"brokers="+bus.internalAddr, normcontract.ScanDLQTopic, "--set", "max.message.bytes=64"))
	out, err := runVectorPreflight(ctx, "event-normalize", env)
	require.Error(t, err)
	require.Contains(t, out, "agent.scan.dlq quá nhỏ so với agent.scan")
	require.NoError(t, execBroker(ctx, bus.broker, "rpk", "topic", "alter-config", "-X",
		"brokers="+bus.internalAddr, normcontract.ScanDLQTopic, "--set", "max.message.bytes=2097152"))
	out, err = runVectorPreflight(ctx, "event-normalize", env)
	require.NoError(t, err, "%s", out)
}

// TestScanHistoryRewindOnlyAllowsSourceGroupPair lùi mốc SCAN trên broker
// riêng khi group rỗng, đồng thời từ chối cả hai cặp group/topic chéo.
func TestScanHistoryRewindOnlyAllowsSourceGroupPair(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	bus, stop, err := startEventBroker(ctx)
	require.NoError(t, err)
	t.Cleanup(stop)
	brokers := []string{bus.addr}
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	require.NoError(t, err)
	defer client.Close()
	opts := dlqOptions(brokers, dlqRuntimeURL, "cli:test-"+uuid.NewString())

	for group, wrongSource := range map[string]string{
		normcontract.ScanConsumerGroup: "agent.events.raw:0:0",
		normcontract.ConsumerGroup:     "agent.scan:0:0",
	} {
		err := dlq.Command(ctx, opts, []string{"rewind", "--group", group, "--source", wrongSource}, io.Discard)
		require.ErrorContains(t, err, "group và topic nguồn không thuộc phạm vi lùi offset")
	}

	// Broker giữ một bản ghi tổng hợp và mốc group tại ngay sau bản ghi đó.
	require.Equal(t, []int64{0}, produceTo(t, brokers, &kgo.Record{Topic: rawcontract.ScanTopic, Value: []byte("synthetic")}))
	commit := kmsg.NewPtrOffsetCommitRequest()
	commit.Group = normcontract.ScanConsumerGroup
	commit.Topics = []kmsg.OffsetCommitRequestTopic{{Topic: rawcontract.ScanTopic, Partitions: []kmsg.OffsetCommitRequestTopicPartition{{
		// LeaderEpoch -1 là "không biết epoch" theo giao thức Kafka: broker không
		// đối chiếu epoch của leader, nên commit thủ công này không bị từ chối
		// vì epoch cũ.
		Partition: 0, Offset: 1, LeaderEpoch: -1,
	}}}}
	committed, err := commit.RequestWith(ctx, client)
	require.NoError(t, err)
	require.Len(t, committed.Topics, 1)
	require.Len(t, committed.Topics[0].Partitions, 1)
	require.Zero(t, committed.Topics[0].Partitions[0].ErrorCode)

	out := runDLQ(t, ctx, opts, "rewind", "--group", normcontract.ScanConsumerGroup, "--source", "agent.scan:0:0")
	require.Contains(t, out, "group=edr-event-normalize-scan source=agent.scan:0:0 from=1 to=0")
	fetch := kmsg.NewPtrOffsetFetchRequest()
	fetch.Group = normcontract.ScanConsumerGroup
	fetch.Topics = []kmsg.OffsetFetchRequestTopic{{Topic: rawcontract.ScanTopic, Partitions: []int32{0}}}
	offsets, err := fetch.RequestWith(ctx, client)
	require.NoError(t, err)
	require.Len(t, offsets.Topics, 1)
	require.Len(t, offsets.Topics[0].Partitions, 1)
	require.Zero(t, offsets.Topics[0].Partitions[0].ErrorCode)
	require.Zero(t, offsets.Topics[0].Partitions[0].Offset)
}
