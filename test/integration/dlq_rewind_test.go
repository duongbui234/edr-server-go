package integration

import (
	"bytes"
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

// TestDLQToolRewindsAnInactiveGroup kiểm lệnh vận hành thật trên broker riêng.
// Thử không đổi mốc, group đang chạy và mốc thiếu bị từ chối, lần chạy thật
// chỉ đổi partition đã chọn và để lại bằng chứng trong PostgreSQL.
func TestDLQToolRewindsAnInactiveGroup(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	bus, stopBus, err := startEventBroker(ctx)
	require.NoError(t, err)
	t.Cleanup(stopBus)
	brokers := []string{bus.addr}
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	require.NoError(t, err)
	defer client.Close()
	group := normcontract.ConsumerGroup
	actor := "cli:test-" + uuid.NewString()
	opts := dlqOptions(brokers, dlqRuntimeURL, actor)
	args := []string{"rewind", "--group", group, "--source", "agent.events.raw:0:1"}

	require.Error(t, dlq.Command(ctx, opts, append(args, "--dry-run"), io.Discard), "không có lịch sử offset")
	produceTo(t, brokers,
		&kgo.Record{Topic: rawcontract.Topic, Value: []byte("synthetic-100")},
		&kgo.Record{Topic: rawcontract.Topic, Value: []byte("synthetic-101")},
		&kgo.Record{Topic: rawcontract.Topic, Value: []byte("synthetic-102")},
		&kgo.Record{Topic: normcontract.Topic, Value: []byte("synthetic-unrelated")},
	)
	commit := kmsg.NewPtrOffsetCommitRequest()
	commit.Group = group
	commit.Topics = []kmsg.OffsetCommitRequestTopic{
		{Topic: rawcontract.Topic, Partitions: []kmsg.OffsetCommitRequestTopicPartition{{Partition: 0, Offset: 3, LeaderEpoch: -1}}},
		{Topic: normcontract.Topic, Partitions: []kmsg.OffsetCommitRequestTopicPartition{{Partition: 0, Offset: 1, LeaderEpoch: -1}}},
	}
	results, err := commit.RequestWith(ctx, client)
	require.NoError(t, err)
	require.Len(t, results.Topics, 2)
	for _, topic := range results.Topics {
		require.Len(t, topic.Partitions, 1)
		require.Zero(t, topic.Partitions[0].ErrorCode)
	}

	active, err := kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(rawcontract.Topic), kgo.DisableAutoCommit())
	require.NoError(t, err)
	defer active.Close()
	pollCtx, stopPoll := context.WithTimeout(ctx, 5*time.Second)
	active.PollFetches(pollCtx)
	stopPoll()
	var output bytes.Buffer
	err = dlq.Command(ctx, opts, args, &output)
	require.ErrorContains(t, err, "group chưa rỗng")
	require.NotContains(t, output.String(), "rewound")
	require.Equal(t, int64(3), normalizeCommitted(t, ctx, client))
	active.Close()

	require.Error(t, dlq.Command(ctx, opts,
		[]string{"rewind", "--group", group, "--source", "events.norm:0:0", "--dry-run"}, io.Discard))
	plan := runDLQ(t, ctx, opts, append(args, "--dry-run")...)
	require.Contains(t, plan, "from=3 to=1")
	require.Equal(t, int64(3), normalizeCommitted(t, ctx, client))
	noAudit := opts
	noAudit.DatabaseURL = ""
	require.Error(t, dlq.Command(ctx, noAudit, args, io.Discard))
	require.Equal(t, int64(3), normalizeCommitted(t, ctx, client), "thiếu kiểm toán thì không lùi")
	result := runDLQ(t, ctx, opts, args...)
	require.Contains(t, result, "rewound")
	require.Equal(t, int64(1), normalizeCommitted(t, ctx, client))
	fetch := kmsg.NewPtrOffsetFetchRequest()
	fetch.Group = group
	fetch.Topics = []kmsg.OffsetFetchRequestTopic{{Topic: normcontract.Topic, Partitions: []int32{0}}}
	queried, err := fetch.RequestWith(ctx, client)
	require.NoError(t, err)
	require.Len(t, queried.Topics, 1)
	require.Len(t, queried.Topics[0].Partitions, 1)
	require.Equal(t, int64(1), queried.Topics[0].Partitions[0].Offset)

	var audited, succeeded, refused int
	require.NoError(t, dlqOwnerDB.QueryRowContext(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE action = 'dlq.rewind.finish' AND outcome = 'success'),
		       count(*) FILTER (WHERE action = 'dlq.rewind.finish' AND reason_code = 'REWIND_REFUSED')
		FROM audit_events
		WHERE actor_id = $1 AND event_type = 'dlq_rewind'
		  AND object_id = 'edr-event-normalize/agent.events.raw:0:1'
	`, actor).Scan(&audited, &succeeded, &refused))
	require.Equal(t, 4, audited, "hai lần chạy thật, mỗi lần có dòng bắt đầu và kết thúc")
	require.Equal(t, 1, succeeded)
	require.Equal(t, 1, refused)

	// Broker xoá phần đầu log như khi hết hạn. Toạ độ 0 còn nhỏ hơn mốc
	// commit 1 nhưng không được lùi tới phần không còn đọc được.
	deleted := kmsg.NewPtrDeleteRecordsRequest()
	deleted.Topics = []kmsg.DeleteRecordsRequestTopic{{
		Topic: rawcontract.Topic, Partitions: []kmsg.DeleteRecordsRequestTopicPartition{{Partition: 0, Offset: 1}},
	}}
	trimmed, err := deleted.RequestWith(ctx, client)
	require.NoError(t, err)
	require.Len(t, trimmed.Topics, 1)
	require.Len(t, trimmed.Topics[0].Partitions, 1)
	require.Zero(t, trimmed.Topics[0].Partitions[0].ErrorCode)
	require.ErrorContains(t, dlq.Command(ctx, opts,
		[]string{"rewind", "--group", group, "--source", "agent.events.raw:0:0", "--dry-run"}, io.Discard), "ngoài log còn giữ")
	require.Equal(t, int64(1), normalizeCommitted(t, ctx, client))
}
