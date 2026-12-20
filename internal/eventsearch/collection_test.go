package eventsearch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/common/model"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/sinkcontract"
	"github.com/stretchr/testify/require"
)

// TestCollectionDLQScanCodes kiểm hai đường vào dùng tập mã lỗi đúng nguồn.
func TestCollectionDLQScanCodes(t *testing.T) {
	now := time.Date(2026, 12, 20, 7, 0, 0, 0, time.UTC)
	stamp := model.TimeFromUnixNano(now.UnixNano())
	var matrix model.Matrix
	// Mỗi nguồn xuất một chuỗi cho từng mã trong cấu hình Vector.
	for _, source := range []struct {
		name, job, topic string
		codes            []string
	}{
		{normcontract.DLQRecordsMetric, normalizeJob, rawcontract.Topic, normcontract.RawErrorCodes},
		{normcontract.DLQRecordsMetric, normalizeJob, rawcontract.ScanTopic, normcontract.ScanErrorCodes},
		{sinkcontract.DLQRecordsMetric, storageJob, normcontract.Topic, sinkcontract.ErrorCodes},
	} {
		for _, code := range source.codes {
			matrix = append(matrix, &model.SampleStream{
				Metric: model.Metric{
					model.MetricNameLabel: model.LabelValue(source.name),
					"job":                 model.LabelValue(source.job),
					"source_topic":        model.LabelValue(source.topic),
					"error_code":          model.LabelValue(code),
				},
				Values: []model.SamplePair{{Timestamp: stamp, Value: 1}},
			})
		}
	}
	stage := collectionDLQ(matrix, now, now)
	require.NotNil(t, stage)
	require.Len(t, stage.Errors, len(matrix))
}

// Kiểm ngưỡng 9.1 bằng đồng hồ cố định, gồm điều kiện thiếu số liệu ưu tiên.
func TestCollectionState(t *testing.T) {
	now := time.Date(2026, 12, 20, 7, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name      string
		sampleAge time.Duration
		wait      time.Duration
		failedFor *time.Duration
		want      string
	}{
		{"59 giây", 0, 59 * time.Second, nil, "normal"},
		{"60 giây", 0, time.Minute, nil, "slow"},
		{"299 giây", 0, 299 * time.Second, nil, "slow"},
		{"300 giây", 0, 5 * time.Minute, nil, "degraded"},
		{"lỗi mới", 0, 0, new(time.Duration(0)), "slow"},
		{"lỗi 30 giây", 0, 0, new(30 * time.Second), "slow"},
		{"lỗi 60 giây", 0, 0, new(time.Minute), "degraded"},
		{"mẫu đúng 90 giây", 90 * time.Second, 0, nil, "normal"},
		{"mẫu quá 90 giây", 90*time.Second + time.Millisecond, 5 * time.Minute, nil, "no_data"},
		{"tương lai đúng dung sai", -5 * time.Second, 0, nil, "normal"},
		{"tương lai quá dung sai", -5*time.Second - time.Millisecond, 0, nil, "no_data"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, collectionState(now, now.Add(-tt.sampleAge), 5*time.Second, tt.wait, tt.failedFor))
		})
	}
}

// TestCollectionFromPrometheus đưa chuỗi thô theo đúng định dạng HTTP của
// Prometheus. Lỗi bắt đầu cách 60 giây, lag là ba sự kiện, mẫu quá hạn bị bỏ.
func TestCollectionFromPrometheus(t *testing.T) {
	now := time.Date(2026, 12, 20, 7, 0, 0, 0, time.UTC)
	stamp := model.TimeFromUnixNano(now.UnixNano())
	point := func(seconds int, value model.SampleValue) model.SamplePair {
		return model.SamplePair{Timestamp: stamp.Add(time.Duration(seconds) * time.Second), Value: value}
	}
	high := model.Metric{
		"__name__": "redpanda_kafka_max_offset", "job": "redpanda", "redpanda_namespace": "kafka",
		"redpanda_topic": "events.norm", "redpanda_partition": "0",
	}
	commit := model.Metric{
		"__name__": "redpanda_kafka_consumer_group_committed_offset", "job": "redpanda",
		"redpanda_topic": "events.norm", "redpanda_partition": "0", "redpanda_group": "edr-event-sink",
	}
	// Offset SCAN có group riêng ngay khi cùng chặng Chuẩn hoá với telemetry.
	scanHigh := model.Metric{
		"__name__": "redpanda_kafka_max_offset", "job": "redpanda", "redpanda_namespace": "kafka",
		"redpanda_topic": rawcontract.ScanTopic, "redpanda_partition": "0",
	}
	scanCommit := model.Metric{
		"__name__": "redpanda_kafka_consumer_group_committed_offset", "job": "redpanda",
		"redpanda_topic": rawcontract.ScanTopic, "redpanda_partition": "0", "redpanda_group": normcontract.ScanConsumerGroup,
	}
	rejected := model.Metric{
		"__name__": "edr_kafka_source_delivery_failures_total", "job": "event-sink",
		"error_code": "DELIVERY_REJECTED", "partition": "12", // Không đưa nhãn riêng của exporter ra API.
	}
	http500 := model.Metric{"__name__": "vector_http_client_responses_total", "job": "event-sink", "status": "500"}
	sent := model.Metric{"__name__": "vector_component_sent_events_total", "job": "event-sink", "component_id": "event_store"}
	serve := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data any
		switch r.URL.Query().Get("query") {
		case "time()":
			data = &model.Scalar{Timestamp: stamp}
		case currentCollection:
			data = model.Matrix{
				{Metric: model.Metric{"__name__": "up", "job": "redpanda"}, Values: []model.SamplePair{point(0, 1)}},
				{Metric: model.Metric{"__name__": "up", "job": "event-sink"}, Values: []model.SamplePair{point(0, 1)}},
				{Metric: model.Metric{"__name__": "up", "job": "event-normalize"}, Values: []model.SamplePair{point(0, 1)}},
				{Metric: high, Values: []model.SamplePair{point(0, 10)}},
				{Metric: commit, Values: []model.SamplePair{point(0, 7)}},
				{Metric: scanHigh, Values: []model.SamplePair{point(0, 4)}},
				{Metric: scanCommit, Values: []model.SamplePair{point(0, 4)}},
				{Metric: rejected, Values: []model.SamplePair{point(0, 1)}},
				{Metric: http500, Values: []model.SamplePair{point(0, 2)}},
			}
		case offsetHistory:
			data = model.Matrix{{Metric: high, Values: []model.SamplePair{point(-45, 7), point(-30, 8), point(-15, 10), point(0, 10)}}}
		case destinationHistory:
			data = model.Matrix{
				{Metric: http500, Values: []model.SamplePair{point(-75, 0), point(-60, 1), point(-15, 2)}},
				{Metric: sent, Values: []model.SamplePair{point(-75, 7), point(0, 7)}},
			}
		default:
			t.Errorf("truy vấn ngoài hợp đồng: %s", r.URL)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"result": data}}); err != nil {
			t.Errorf("trả số đo HTTP: %v", err)
		}
	}))
	defer serve.Close()

	s, err := NewServer("http://clickhouse.invalid", "test", func() time.Time { return now }, 5*time.Second, nil, nil)
	require.NoError(t, err)
	s.collection, err = newCollectionReader(serve.URL, serve.Client(), prometheus.NewRegistry())
	require.NoError(t, err)
	req := &es.ReadCollectionRequest{Actor: &am.AdminActor{Role: "read_only"}}
	_, err = s.ReadCollection(context.Background(), req)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	req.Actor.AllGroups = true
	out, err := s.ReadCollection(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, "normal", out.GetNormalize().GetStatus())
	require.EqualValues(t, 0, out.GetNormalize().GetPending())
	require.Equal(t, "degraded", out.GetStorage().GetStatus())
	require.EqualValues(t, 3, out.GetStorage().GetPending())
	require.EqualValues(t, 45_000, out.GetStorage().GetOldestAgeMs())
	require.EqualValues(t, 1, out.GetStorage().GetDeliveryFailures()[0].GetCount())
	require.EqualValues(t, 60_000, out.GetStorage().GetDestinationErrorMs())
	require.Len(t, out.GetStorage().GetDeliveryFailures(), 1)
	require.Equal(t, "DELIVERY_REJECTED", out.GetStorage().GetDeliveryFailures()[0].GetErrorCode())
}
