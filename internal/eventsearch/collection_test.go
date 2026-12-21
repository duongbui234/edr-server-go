package eventsearch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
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
	// offsets là chuỗi offset cao nhất của events.norm mà Prometheus giữ; ca cuối
	// đổi sang chuỗi có một lượt scrape bị mất. atomic vì handler chạy ở
	// goroutine của httptest, khác goroutine của test.
	var offsets atomic.Pointer[model.Matrix]
	offsets.Store(&model.Matrix{{Metric: high, Values: []model.SamplePair{point(-45, 7), point(-30, 8), point(-15, 10), point(0, 10)}}})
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
			data = *offsets.Load()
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
	// Phiên giới hạn nhóm không có nhóm nào: không nhận số tổng nào.
	req := &es.ReadCollectionRequest{Actor: &am.AdminActor{Role: "read_only"}}
	scoped, err := s.ReadCollection(context.Background(), req)
	require.NoError(t, err)
	require.Nil(t, scoped.GetNormalize())
	require.Nil(t, scoped.GetStorage())
	require.Nil(t, scoped.GetDlq())
	require.Nil(t, scoped.GetAgent())
	_, err = s.ReadCollection(t.Context(), &es.ReadCollectionRequest{Actor: &am.AdminActor{Role: "auditor", AllGroups: true}})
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

	// Máy tải nặng làm mất lượt scrape Redpanda ở -45 giây, đúng quanh lúc bản
	// ghi đầu chưa xử lý vào bus (giữa -60 và -30). Chặng Ghi kho vẫn hiện suốt
	// sự cố, không biến thành thiếu số liệu: tuổi chờ lấy cận trên an toàn từ
	// mẫu trước khoảng hở (60 giây, thật ra từ 30 tới 60), và đích lỗi 60 giây
	// vẫn là Suy giảm.
	offsets.Store(&model.Matrix{{Metric: high, Values: []model.SamplePair{point(-60, 7), point(-30, 10), point(-15, 10), point(0, 10)}}})
	out, err = s.ReadCollection(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, "degraded", out.GetStorage().GetStatus())
	require.EqualValues(t, 3, out.GetStorage().GetPending())
	require.EqualValues(t, 60_000, out.GetStorage().GetOldestAgeMs())
	require.EqualValues(t, 60_000, out.GetStorage().GetDestinationErrorMs())
}

// TestCollectionAgentStage kiểm chặng Agent (LLD 9.1 mục 5.2) từ các gauge
// Agent Management xuất theo nhóm: cộng bản ghi, byte chờ gửi và số bản cài
// bị bỏ, lấy tuổi chờ lâu nhất trong phạm vi nhóm của người xem. Phiên giới
// hạn nhóm chỉ nhận chặng Agent của nhóm mình (Q28). Quyết định người dùng
// 20/12/2026: Agent Management đã bỏ Status quá 90 giây lúc scrape, nên Event
// Search chỉ xét tuổi của lượt scrape (cùng đồng hồ Prometheus như các chặng
// khác), không xét lại giờ nhận Status; giờ nhận tương lai quá dung sai vẫn
// là thiếu số liệu.
func TestCollectionAgentStage(t *testing.T) {
	now := time.Date(2026, 12, 20, 7, 0, 0, 0, time.UTC)
	stamp := model.TimeFromUnixNano(now.UnixNano())
	const group1, group2 = "8b0f5c1e-4f3a-4d2b-9c1e-0a1b2c3d4e5f", "1c2d3e4f-5a6b-4c7d-8e9f-0a1b2c3d4e5f"
	const group3 = "2d3e4f5a-6b7c-4d8e-9f0a-1b2c3d4e5f6a"
	gauge := func(name, group string, value float64) *model.SampleStream {
		return &model.SampleStream{
			Metric: model.Metric{"__name__": model.LabelValue(name), "job": "agent-management", "group_id": model.LabelValue(group)},
			Values: []model.SamplePair{{Timestamp: stamp, Value: model.SampleValue(value)}},
		}
	}
	seconds := func(at time.Time) float64 { return float64(at.UnixMilli()) / 1000 }
	// received1 là giờ nhận Status cũ nhất của nhóm 1, theo đồng hồ Agent Management.
	received1, received2 := now.Add(-30*time.Second), now.Add(-10*time.Second)
	series := func() model.Matrix {
		return model.Matrix{
			{Metric: model.Metric{"__name__": "up", "job": "agent-management"}, Values: []model.SamplePair{{Timestamp: stamp, Value: 1}}},
			gauge("edr_agent_status_pending_records", group1, 8),
			gauge("edr_agent_status_pending_payload_bytes", group1, 1000),
			gauge("edr_agent_status_oldest_pending_age_seconds", group1, 61),
			gauge("edr_agent_status_received_timestamp_seconds", group1, seconds(received1)),
			gauge("edr_agent_status_stale_installations", group1, 2),
			gauge("edr_agent_status_pending_records", group2, 1),
			gauge("edr_agent_status_pending_payload_bytes", group2, 50),
			gauge("edr_agent_status_oldest_pending_age_seconds", group2, 0.1),
			gauge("edr_agent_status_received_timestamp_seconds", group2, seconds(received2)),
			gauge("edr_agent_status_stale_installations", group2, 0),
			// Nhóm 3 chỉ còn bản cài ngừng gửi Status: chỉ có gauge đếm.
			gauge("edr_agent_status_stale_installations", group3, 4),
		}
	}
	matrix := series()
	serve := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data any
		switch r.URL.Query().Get("query") {
		case "time()":
			data = &model.Scalar{Timestamp: stamp}
		case currentCollection:
			data = matrix // Không có Redpanda: các chặng bus thiếu số liệu, chặng Agent vẫn đọc được.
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
	clock := now
	s, err := NewServer("http://clickhouse.invalid", "test", func() time.Time { return clock }, 5*time.Second, nil, nil)
	require.NoError(t, err)
	s.collection, err = newCollectionReader(serve.URL, serve.Client(), prometheus.NewRegistry())
	require.NoError(t, err)
	read := func(actor *am.AdminActor) *es.ReadCollectionResponse {
		t.Helper()
		out, err := s.ReadCollection(t.Context(), &es.ReadCollectionRequest{Actor: actor})
		require.NoError(t, err)
		return out
	}

	// Toàn bộ nhóm: cộng ba nhóm, tuổi chờ lâu nhất 61 giây là "slow"; mốc
	// số đo là lượt scrape.
	all := read(&am.AdminActor{Role: "administrator", AllGroups: true}).GetAgent()
	require.Equal(t, "slow", all.GetStatus())
	require.EqualValues(t, 9, all.GetPending())
	require.EqualValues(t, 1050, all.GetPendingPayloadBytes())
	require.EqualValues(t, 61_000, all.GetOldestAgeMs())
	require.EqualValues(t, 6, all.GetStaleInstallations())
	require.True(t, all.GetSampledAt().AsTime().Equal(now))

	// Giới hạn nhóm 2: chỉ số của nhóm 2, không có chặng bus nào.
	scoped := read(&am.AdminActor{Role: "read_only", GroupIds: []string{group2}})
	require.Nil(t, scoped.GetNormalize())
	require.Nil(t, scoped.GetStorage())
	require.Nil(t, scoped.GetDlq())
	agent := scoped.GetAgent()
	require.Equal(t, "normal", agent.GetStatus())
	require.EqualValues(t, 1, agent.GetPending())
	require.EqualValues(t, 50, agent.GetPendingPayloadBytes())
	require.EqualValues(t, 100, agent.GetOldestAgeMs())
	require.EqualValues(t, 0, agent.GetStaleInstallations())
	require.True(t, agent.GetSampledAt().AsTime().Equal(now))
	// Nhóm không có Status nào: thiếu số liệu.
	require.Nil(t, read(&am.AdminActor{Role: "read_only", GroupIds: []string{"00000000-0000-4000-8000-000000000001"}}).GetAgent())
	// Nhóm chỉ còn bản cài bị bỏ: thiếu số liệu, kèm số bản cài bị bỏ.
	stale := read(&am.AdminActor{Role: "read_only", GroupIds: []string{group3}}).GetAgent()
	require.Equal(t, "no_data", stale.GetStatus())
	require.EqualValues(t, 4, stale.GetStaleInstallations())
	require.Nil(t, stale.Pending)

	// Ca biên: Status của nhóm 1 đã 85 giây tuổi lúc scrape (vẫn trong tổng
	// của Agent Management), Event Search đọc ở scrape + 10 giây. Chặng vẫn
	// có số, không nhảy sang thiếu số liệu.
	received1 = now.Add(-85 * time.Second)
	matrix = series()
	clock = now.Add(10 * time.Second)
	edge := read(&am.AdminActor{Role: "read_only", GroupIds: []string{group1}}).GetAgent()
	require.Equal(t, "slow", edge.GetStatus())
	require.EqualValues(t, 8, edge.GetPending())
	require.EqualValues(t, 2, edge.GetStaleInstallations())
	// Giờ nhận (đồng hồ Agent Management) ở tương lai trong dung sai 5 giây:
	// kẹp về now; quá dung sai: thiếu số liệu.
	clock = now
	received2 = now.Add(5 * time.Second)
	matrix = series()
	near := read(&am.AdminActor{Role: "read_only", GroupIds: []string{group2}}).GetAgent()
	require.Equal(t, "normal", near.GetStatus())
	require.True(t, near.GetSampledAt().AsTime().Equal(now))
	received2 = now.Add(5*time.Second + time.Millisecond)
	matrix = series()
	require.Equal(t, "no_data", read(&am.AdminActor{Role: "read_only", GroupIds: []string{group2}}).GetAgent().GetStatus())

	// Agent Management không scrape được: chặng Agent thiếu số liệu.
	matrix = series()
	matrix[0].Values[0].Value = 0
	require.Nil(t, read(&am.AdminActor{Role: "administrator", AllGroups: true}).GetAgent())
}

// TestCollectionWaitsForBusySlot kiểm Spec phần 3 c4: khi hai lượt đọc số
// liệu đang chiếm hết chỗ của instance, lượt thứ ba chờ có chỗ thay vì trả
// phản hồi rỗng. Phản hồi rỗng làm API Gateway hiện mọi chặng là "Chưa có số
// liệu" dù Prometheus và pipeline vẫn bình thường.
func TestCollectionWaitsForBusySlot(t *testing.T) {
	now := time.Date(2026, 12, 20, 7, 0, 0, 0, time.UTC)
	stamp := model.TimeFromUnixNano(now.UnixNano())
	const group = "8b0f5c1e-4f3a-4d2b-9c1e-0a1b2c3d4e5f"
	gauge := func(name string, value float64) *model.SampleStream {
		return &model.SampleStream{
			Metric: model.Metric{"__name__": model.LabelValue(name), "job": "agent-management", "group_id": group},
			Values: []model.SamplePair{{Timestamp: stamp, Value: model.SampleValue(value)}},
		}
	}
	// gate giữ hai lượt đầu ở truy vấn time() cho tới khi test mở; arrived
	// báo cho test biết một lượt đã vào tới Prometheus, tức đã giữ một chỗ.
	gate, arrived := make(chan struct{}), make(chan struct{}, 3)
	var calls atomic.Int32
	serve := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data any
		switch r.URL.Query().Get("query") {
		case "time()":
			arrived <- struct{}{}
			if calls.Add(1) <= 2 {
				<-gate
			}
			data = &model.Scalar{Timestamp: stamp}
		case currentCollection:
			data = model.Matrix{
				// Lượt scrape thành công của job agent-management: mốc của chặng.
				{Metric: model.Metric{"__name__": "up", "job": "agent-management"}, Values: []model.SamplePair{{Timestamp: stamp, Value: 1}}},
				gauge("edr_agent_status_pending_records", 3),
				gauge("edr_agent_status_pending_payload_bytes", 30),
				gauge("edr_agent_status_oldest_pending_age_seconds", 1),
				gauge("edr_agent_status_received_timestamp_seconds", float64(now.Unix())),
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
	// Mở gate ở mọi nhánh thoát, kể cả khi test hỏng giữa chừng; defer chạy
	// trước serve.Close, nên Close không chờ mãi hai handler đang bị giữ.
	release := sync.OnceFunc(func() { close(gate) })
	defer release()
	s, err := NewServer("http://clickhouse.invalid", "test", func() time.Time { return now }, 5*time.Second, nil, nil)
	require.NoError(t, err)
	s.collection, err = newCollectionReader(serve.URL, serve.Client(), prometheus.NewRegistry())
	require.NoError(t, err)
	req := &es.ReadCollectionRequest{Actor: &am.AdminActor{Role: "read_only", AllGroups: true}}
	results := make(chan *es.ReadCollectionResponse, 3)
	read := func() {
		out, err := s.ReadCollection(t.Context(), req)
		if err != nil {
			t.Errorf("ReadCollection: %v", err)
		}
		results <- out
	}
	go read()
	go read()
	<-arrived
	<-arrived
	// Hai chỗ đã bị giữ. Lượt thứ ba phải chờ, không trả ngay.
	go read()
	select {
	case out := <-results:
		t.Fatalf("lượt thứ ba trả ngay khi hết chỗ: %v", out)
	case <-time.After(300 * time.Millisecond):
	}
	release()
	for range 3 {
		out := <-results
		require.Equal(t, "normal", out.GetAgent().GetStatus(), "mọi lượt đọc đều có chặng Agent")
		require.EqualValues(t, 3, out.GetAgent().GetPending())
	}
}
