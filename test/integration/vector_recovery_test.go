package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
)

const deliveryAlertMessage = "EDR Kafka source record was not delivered"
const recoveryPayloadMarker = "synthetic-t21-private-payload"

// prepareRejectionOffsets đặt 100 bản ghi tổng hợp trước phạm vi test và
// mốc 100 vào group khi consumer chưa chạy. Trong test, offset trên Kafka
// thực sự là 100/101/102, bất kể số thứ tự trong payload.
func prepareRejectionOffsets(t *testing.T, ctx context.Context, brokers []string, group, topic string) {
	t.Helper()
	padding := make([]*kgo.Record, 100)
	for i := range padding {
		padding[i] = &kgo.Record{Topic: topic, Value: []byte("synthetic-padding")}
	}
	offsets := produceTo(t, brokers, padding...)
	require.Equal(t, int64(99), offsets[len(offsets)-1])
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	require.NoError(t, err)
	defer client.Close()
	commit := kmsg.NewPtrOffsetCommitRequest()
	commit.Group = group
	commit.Topics = []kmsg.OffsetCommitRequestTopic{{Topic: topic, Partitions: []kmsg.OffsetCommitRequestTopicPartition{{
		Partition: 0, Offset: 100, LeaderEpoch: -1,
	}}}}
	response, err := commit.RequestWith(ctx, client)
	require.NoError(t, err)
	require.Len(t, response.Topics, 1)
	require.Len(t, response.Topics[0].Partitions, 1)
	require.Zero(t, response.Topics[0].Partitions[0].ErrorCode)
}

// rejectionCoordinate lấy toạ độ từ log JSON của binary đã vá, kiểm nhãn
// lỗi và kiểm nội dung tổng hợp không xuất hiện trong log. Trả toạ độ cho CLI.
func rejectionCoordinate(t *testing.T, container testcontainers.Container, topic string) string {
	t.Helper()
	waitContainerLog(t, container, deliveryAlertMessage, 60*time.Second)
	logs := containerLogs(t, container)
	require.NotContains(t, logs, recoveryPayloadMarker)
	var coordinates []string
	for line := range strings.SplitSeq(logs, "\n") {
		if !strings.Contains(line, deliveryAlertMessage) {
			continue
		}
		var log struct {
			Message   string `json:"message"`
			Code      string `json:"error_code"`
			Topic     string `json:"topic"`
			Partition *int32 `json:"partition"`
			Offset    *int64 `json:"offset"`
		}
		require.NoError(t, json.Unmarshal([]byte(line), &log))
		require.Equal(t, deliveryAlertMessage, log.Message)
		require.Equal(t, "DELIVERY_REJECTED", log.Code)
		require.NotNil(t, log.Partition)
		require.NotNil(t, log.Offset)
		coordinates = append(coordinates, fmt.Sprintf("%s:%d:%d", log.Topic, *log.Partition, *log.Offset))
	}
	require.Equal(t, []string{topic + ":0:101"}, coordinates)
	return coordinates[0]
}

// requireDeliveryRejectionMetric kiểm bộ đếm export tăng một lần cho source
// component đã chọn. Nhãn chỉ được chứa mã trạng thái và định danh thành phần.
func requireDeliveryRejectionMetric(t *testing.T, endpoint, component string) {
	t.Helper()
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		require.NoError(c, err)
		response, err := http.DefaultClient.Do(request)
		require.NoError(c, err)
		defer func() { _ = response.Body.Close() }()
		parser := expfmt.NewTextParser(model.UTF8Validation)
		families, err := parser.TextToMetricFamilies(response.Body)
		require.NoError(c, err)
		family := families["edr_kafka_source_delivery_failures_total"]
		require.NotNil(c, family)
		for _, metric := range family.Metric {
			labels := map[string]string{}
			for _, label := range metric.Label {
				labels[label.GetName()] = label.GetValue()
			}
			// Mỗi source có chuỗi riêng; bỏ qua chuỗi 0 của source khác.
			if labels["error_code"] == "DELIVERY_REJECTED" && labels["component_id"] == component {
				require.Subset(c, []string{"component_id", "component_kind", "component_type", "error_code"}, mapKeys(labels))
				require.Equal(c, float64(1), metric.GetCounter().GetValue())
				return
			}
		}
		c.Errorf("thiếu bộ đếm DELIVERY_REJECTED của %s", component)
	}, 10*time.Second, 200*time.Millisecond)
}

// rewindFromAlert chạy lệnh vận hành bằng toạ độ đã đọc từ log. Thử trước,
// sau đó ghi thật, cả hai đều phải quan sát đúng mốc trước khi khởi động lại.
func rewindFromAlert(t *testing.T, ctx context.Context, brokers []string, group, coordinate string) {
	t.Helper()
	tool := dlqOptions(brokers, dlqRuntimeURL, "cli:test-"+uuid.NewString())
	args := []string{"rewind", "--group", group, "--source", coordinate}
	require.Contains(t, runDLQ(t, ctx, tool, append(args, "--dry-run")...), "from=103 to=101")
	require.Contains(t, runDLQ(t, ctx, tool, args...), "from=103 to=101")
}

// requireRecoveredEventIDs dùng kho thật để kiểm định danh logic của ba bản
// ghi sau khi tua lại. Bản 101 chỉ có một lần ghi vì trước đó bị từ chối.
func requireRecoveredEventIDs(t *testing.T, store *eventStore, agentID string) {
	t.Helper()
	seen := make(map[string]int)
	for _, row := range store.storedRows(t, agentID) {
		seen[row.EventID]++
	}
	require.ElementsMatch(t, []string{
		eventIDFor(agentID, goldenEpoch, 1, 100),
		eventIDFor(agentID, goldenEpoch, 1, 101),
		eventIDFor(agentID, goldenEpoch, 1, 102),
	}, mapKeys(seen))
	require.Equal(t, 1, seen[eventIDFor(agentID, goldenEpoch, 1, 101)])
}
