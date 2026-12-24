package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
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
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/eventsearch"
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

// TestDeliveryFailureCountersSurviveIdleExpiry kiểm bộ đếm giao thất bại của
// hai pipeline còn nguyên khi lâu không đổi. Vector xoá số đo nội bộ không
// được cập nhật trong expire_metrics_secs (mặc định 300 giây): trước khi sửa,
// trang Tình trạng thu thập mất số DELIVERY_REJECTED sau vài phút yên. Test hạ
// mốc đó và chu kỳ xả của prometheus_exporter xuống 3 giây, rồi đòi hai chuỗi
// còn nguyên suốt 12 giây, dài hơn cả hai mốc cộng lại.
func TestDeliveryFailureCountersSurviveIdleExpiry(t *testing.T) {
	t.Parallel()
	for _, pipeline := range []struct {
		// name là tên subtest; file là tệp cấu hình trong deploy/vector.
		name, file string
		// source là component_id của source Kafka có bộ đếm cần giữ; bộ đếm
		// xuất hiện ngay khi source được giao partition, không cần bản ghi.
		source string
		// start chạy Vector với cấu hình config, trả container và URL số đo.
		start func(t *testing.T, ctx context.Context, bus eventBus, config string) (testcontainers.Container, string, error)
	}{
		{name: "event-normalize", file: "event-normalize.yaml", source: "raw_batches",
			start: func(t *testing.T, ctx context.Context, bus eventBus, config string) (testcontainers.Container, string, error) {
				instance, err := startEventNormalizeWithConfig(ctx, bus, config)
				if err != nil {
					return nil, "", err
				}
				return instance.container, instance.metricsURL, nil
			}},
		{name: "event-sink", file: "event-sink.yaml", source: "normalized_events",
			start: func(t *testing.T, ctx context.Context, bus eventBus, config string) (testcontainers.Container, string, error) {
				// Preflight của Event sink kiểm quyền ghi ClickHouse trước khi chạy
				// Vector, nên cần kho thật trên cùng mạng.
				store := startEventStore(t, eventStoreOptions{network: bus.network})
				instance, err := startEventSinkWithConfig(ctx, bus, store, config)
				if instance == nil {
					return nil, "", err
				}
				return instance.container, instance.metricsURL, err
			}},
	} {
		t.Run(pipeline.name, func(t *testing.T) {
			t.Parallel()
			// Hạn đặt trong subtest: subtest song song chạy sau khi test cha trả về.
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
			defer cancel()
			bus, stopBus, err := startEventBrokerWith(ctx, normcontract.DLQMaxMessageBytes)
			require.NoError(t, err)
			t.Cleanup(stopBus)
			shipped, err := os.ReadFile(filepath.Join("..", "..", "deploy", "vector", pipeline.file))
			require.NoError(t, err)
			const exporter = "    type: prometheus_exporter\n"
			require.Contains(t, string(shipped), exporter)
			short := "expire_metrics_secs: 3\n" +
				strings.Replace(string(shipped), exporter, exporter+"    flush_period_secs: 3\n", 1)
			container, metricsURL, err := pipeline.start(t, ctx, bus, short)
			t.Cleanup(func() { _ = testcontainers.TerminateContainer(container) })
			require.NoError(t, err)

			keys := []string{
				"edr_kafka_source_delivery_failures_total/" + pipeline.source + "/DELIVERY_REJECTED",
				"edr_kafka_source_delivery_failures_total/" + pipeline.source + "/DELIVERY_ERRORED",
			}
			require.EventuallyWithT(t, func(c *assert.CollectT) {
				series := vectorSeries(c, metricsURL)
				for _, key := range keys {
					require.Contains(c, series, key)
				}
			}, 30*time.Second, 200*time.Millisecond, "source chưa đăng ký bộ đếm")
			for deadline := time.Now().Add(12 * time.Second); time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
				series := vectorSeries(t, metricsURL)
				for _, key := range keys {
					require.True(t, hasSeries(series, key), "mất chuỗi %s sau khi yên", key)
					require.Zero(t, series[key])
				}
			}
		})
	}
}

// hasSeries cho biết series (kết quả vectorSeries) có khoá key hay không. Dùng
// thay require.Contains ở nơi thông điệp trượt không nên in cả vài trăm chuỗi.
func hasSeries(series map[string]float64, key string) bool {
	_, found := series[key]
	return found
}

// vectorSeries đọc bộ đếm Vector xuất ở endpoint. Trả giá trị theo khoá
// "tên/component_id/error_code" (error_code rỗng khi chuỗi không có nhãn đó);
// dừng phép kiểm t khi không đọc hoặc không tách được số đo.
func vectorSeries(t require.TestingT, endpoint string) map[string]float64 {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	require.NoError(t, err)
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	parser := expfmt.NewTextParser(model.UTF8Validation)
	families, err := parser.TextToMetricFamilies(response.Body)
	require.NoError(t, err)
	out := make(map[string]float64)
	for name, family := range families {
		for _, metric := range family.Metric {
			labels := map[string]string{}
			for _, label := range metric.Label {
				labels[label.GetName()] = label.GetValue()
			}
			out[name+"/"+labels["component_id"]+"/"+labels["error_code"]] = metric.GetCounter().GetValue()
		}
	}
	return out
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
// 100 và 102 có thể có hai dòng vật lý (ghi lại sau khi lùi offset), nên
// test còn đọc qua Event Search, đường đọc loại trùng của 06.4 mục 5, và đòi
// đúng ba sự kiện (ticket 21: "100 và 102 không bị đếm hai lần").
func requireRecoveredEventIDs(t *testing.T, store *eventStore, agentID string) {
	t.Helper()
	want := []string{
		eventIDFor(agentID, goldenEpoch, 1, 100),
		eventIDFor(agentID, goldenEpoch, 1, 101),
		eventIDFor(agentID, goldenEpoch, 1, 102),
	}
	seen := make(map[string]int)
	for _, row := range store.storedRows(t, agentID) {
		seen[row.EventID]++
	}
	require.ElementsMatch(t, want, mapKeys(seen))
	require.Equal(t, 1, seen[eventIDFor(agentID, goldenEpoch, 1, 101)])

	search, err := eventsearch.NewServer(store.httpURL, store.searchPassword, time.Now, 5*time.Second, nil, nil)
	require.NoError(t, err)
	// Hợp đồng đọc chỉ nhận mốc tròn tới mili giây (06.23 mục 3).
	now := time.Now().UTC().Truncate(time.Millisecond)
	out, err := search.ReadEvents(t.Context(), &es.ReadEventsRequest{
		// Phiên toàn bộ nhóm, không có phạm vi chặn: chỉ thử phần loại trùng.
		Actor: &am.AdminActor{UserId: uuid.NewString(), Role: "read_only", Ip: "127.0.0.1", AllGroups: true},
		Holds: &am.GetUplinkHoldsResponse{Complete: true},
		// Lọc theo giờ nhận: giờ phát sinh của dữ liệu tổng hợp nằm ngoài
		// cửa sổ mặc định 24 giờ.
		Query: &es.ReadEventsRequest_Filters{Filters: &es.EventFilters{
			AgentId: agentID, TimeBasis: "received",
			From: timestamppb.New(now.Add(-time.Hour)), To: timestamppb.New(now.Add(time.Second)),
		}},
	})
	require.NoError(t, err)
	logical := make([]string, 0, len(out.GetItems()))
	for _, item := range out.GetItems() {
		logical = append(logical, item.GetEventId())
	}
	require.ElementsMatch(t, want, logical, "Event Search đếm mỗi ID logic đúng một lần")
}
