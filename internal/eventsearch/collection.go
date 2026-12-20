package eventsearch

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/common/model"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/sinkcontract"
)

const (
	scrapePeriod     = 15 * time.Second
	maxSampleAge     = 90 * time.Second
	historyLimit     = 7 * 24 * time.Hour
	highOffset       = "redpanda_kafka_max_offset"
	commitOffset     = "redpanda_kafka_consumer_group_committed_offset"
	normalizeJob     = "event-normalize"
	storageJob       = "event-sink"
	deliveryFailures = "edr_kafka_source_delivery_failures_total" // Tuỳ chọn từ Vector của ticket 21.
	// Chỉ lấy nhãn và tên cố định từ cấu hình scrape nội bộ. Dùng range
	// vector để lấy timestamp của mẫu thực, kể cả đúng biên 90 giây.
	currentCollection  = `{job=~"redpanda|event-normalize|event-sink",__name__=~"up|redpanda_kafka_(max_offset|consumer_group_committed_offset)|vector_(component_sent_events_total|http_client_(errors|responses)_total)|edr_event_(normalize|sink)_dlq_records_total|edr_kafka_source_delivery_failures_total"}[91s]`
	offsetHistory      = `redpanda_kafka_max_offset{job="redpanda"}[7d]`
	destinationHistory = `{job="event-sink",__name__=~"vector_(http_client_(errors|responses)_total|component_sent_events_total|uptime_seconds)"}[7d]`
)

// collectionReader có ngân sách độc lập với truy vấn kho; Prometheus lỗi
// không thể chiếm chỗ đọc ClickHouse. skewRejected đếm lần bỏ mẫu tương lai.
type collectionReader struct {
	endpoint     url.URL
	http         *http.Client
	slots        chan struct{}
	skewRejected prometheus.Counter
}

// newCollectionReader dùng endpoint nội bộ cấu hình khi khởi động, không
// thăm dò Prometheus; endpoint sai trả lỗi, rỗng nghĩa là chưa có nguồn số đo.
func newCollectionReader(endpoint string, client *http.Client, reg prometheus.Registerer) (*collectionReader, error) {
	if endpoint == "" {
		return nil, nil
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" {
		return nil, fmt.Errorf("endpoint Prometheus không hợp lệ")
	}
	u.Path = "/api/v1/query"
	rejected := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "edr_collection_future_samples_total", // Chỉ đếm sự kiện bỏ mẫu, không nhãn Agent hay nhóm.
		Help: "Số mẫu Tình trạng thu thập bị bỏ vì vượt dung sai lệch giờ.",
	})
	reg.MustRegister(rejected)
	return &collectionReader{endpoint: *u, http: client, slots: make(chan struct{}, 2), skewRejected: rejected}, nil
}

// ReadCollection nhận actor từ Gateway qua mTLS. Chỉ phiên có phạm vi toàn
// bộ nhóm mới đọc số tổng. Khi Prometheus bận, thiếu hoặc lỗi, trả chặng
// thiếu số liệu để đường đọc và ghi sự kiện vẫn độc lập.
func (s *Server) ReadCollection(ctx context.Context, req *es.ReadCollectionRequest) (*es.ReadCollectionResponse, error) {
	actor := req.GetActor()
	switch actor.GetRole() {
	case auth.RoleAdministrator, auth.RoleSOCAnalyst, auth.RoleReadOnly:
	default:
		return nil, status.Error(codes.PermissionDenied, "vai trò không có quyền xem số liệu")
	}
	if !actor.GetAllGroups() || len(actor.GetGroupIds()) != 0 {
		return nil, status.Error(codes.PermissionDenied, "số tổng cần quyền xem toàn bộ nhóm")
	}
	c := s.collection
	if c == nil {
		return &es.ReadCollectionResponse{}, nil
	}
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	default:
		return &es.ReadCollectionResponse{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	eval, err := queryCollection[model.Scalar](ctx, c, "time()", time.Time{})
	if err != nil {
		return &es.ReadCollectionResponse{}, nil
	}
	now := s.now()              // Đồng hồ tiêm vào của Event Search để kiểm lệch giờ.
	at := eval.Timestamp.Time() // Cùng đồng hồ với giờ Redpanda/Vector được scrape.
	if at.After(now.Add(s.skew)) {
		c.skewRejected.Inc()
		return &es.ReadCollectionResponse{}, nil
	}
	current := c.query(ctx, currentCollection, at)
	bus := healthyAt(current, "redpanda", at, now, s.skew, c.skewRejected)
	normalize := healthyAt(current, normalizeJob, at, now, s.skew, c.skewRejected)
	storage := healthyAt(current, storageJob, at, now, s.skew, c.skewRejected)
	out := &es.ReadCollectionResponse{Dlq: collectionDLQ(current, normalize, storage)}
	if bus.IsZero() {
		return out, nil
	}
	var offsets model.Matrix
	out.Normalize = collectionQueue(current, bus, normalize, at, normcontract.ConsumerGroup, nil, func() model.Matrix {
		offsets = c.query(ctx, offsetHistory, at)
		return offsets
	})
	var failedFor *time.Duration
	if hasDestinationFailure(current, storage) {
		history := c.query(ctx, destinationHistory, at)
		if history == nil {
			storage = time.Time{}
		} else {
			failedFor = destinationFailure(history, model.TimeFromUnixNano(storage.UnixNano()), at)
		}
	}
	out.Storage = collectionQueue(current, bus, storage, at, sinkcontract.ConsumerGroup, failedFor, func() model.Matrix {
		if offsets == nil {
			offsets = c.query(ctx, offsetHistory, at)
		}
		return offsets
	})
	if out.Normalize != nil {
		out.Normalize.ReceivedPerSecond = collectionRate(current, normalize, "raw_batches")
		out.Normalize.NormalizedPerSecond = collectionRate(current, normalize, "normalized_events")
		out.Normalize.DeliveryFailures = deliveryCounts(current, normalizeJob, normalize)
	}
	if out.Storage != nil {
		out.Storage.DeliveryFailures = deliveryCounts(current, storageJob, storage)
	}
	for _, stage := range []*es.CollectionStage{out.Normalize, out.Storage, out.Dlq} {
		if stage.GetSampledAt() != nil && stage.GetSampledAt().AsTime().After(now) {
			stage.SampledAt = timestamppb.New(now) // Kẹp mốc hiển thị khi hai máy lệch trong dung sai.
		}
	}
	return out, nil
}

// query chạy đúng câu định sẵn ở thời điểm at. Matrix rỗng là chưa có mẫu;
// nil báo Prometheus lỗi hoặc trả sai loại.
func (c *collectionReader) query(ctx context.Context, expr string, at time.Time) model.Matrix {
	matrix, err := queryCollection[model.Matrix](ctx, c, expr, at)
	if err != nil {
		return nil
	}
	return matrix
}

// queryCollection đọc scalar hoặc matrix từ endpoint cố định. at rỗng để
// Prometheus chọn giờ đánh giá; các câu sau dùng lại chính giờ đó.
func queryCollection[T model.Scalar | model.Matrix](ctx context.Context, c *collectionReader, expr string, at time.Time) (T, error) {
	var out T
	u := c.endpoint
	params := url.Values{"query": {expr}}
	if !at.IsZero() {
		params.Set("time", strconv.FormatFloat(float64(at.UnixMilli())/1000, 'f', 3, 64))
	}
	u.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return out, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return out, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return out, fmt.Errorf("điểm đọc Prometheus trả HTTP %d", resp.StatusCode)
	}
	var body struct {
		Status   string   `json:"status"`
		Warnings []string `json:"warnings"`
		Data     struct {
			Result T `json:"result"`
		} `json:"data"`
	}
	// Một lịch sử 7 ngày của nhiều partition có thể lớn; giữ trần đọc kể
	// cả khi Prometheus cấu hình sai và trả nhiều chuỗi hơn lab dự kiến.
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&body); err != nil {
		return out, err
	}
	if body.Status != "success" || len(body.Warnings) > 0 {
		return out, fmt.Errorf("thiếu số đo trong phản hồi Prometheus")
	}
	return body.Data.Result, nil
}

// collectionState áp thứ tự xét 9.1. failedFor nil là đích không lỗi; con
// trỏ tới 0 là lỗi vừa bắt đầu. sample là mẫu thực cũ nhất cần dùng.
func collectionState(now, sample time.Time, skew, wait time.Duration, failedFor *time.Duration) string {
	switch {
	case sample.IsZero() || sample.After(now.Add(skew)) || now.Sub(sample) > maxSampleAge:
		return contract.CollectionNoData
	case wait >= 300*time.Second || failedFor != nil && *failedFor >= 60*time.Second:
		return "degraded"
	case wait >= 60*time.Second || failedFor != nil:
		return "slow"
	default:
		return "normal"
	}
}

// healthyAt trả giờ scrape gần nhất của job khi scrape thành công, còn mới
// và nằm trong dung sai giữa hai máy. Dùng up để bỏ ngay mẫu của đích đã mất.
func healthyAt(matrix model.Matrix, job string, at, now time.Time, skew time.Duration, rejected prometheus.Counter) time.Time {
	for _, series := range matrix {
		if series.Metric[model.MetricNameLabel] != "up" || series.Metric["job"] != model.LabelValue(job) || len(series.Values) == 0 {
			continue
		}
		p := series.Values[len(series.Values)-1]
		ts := p.Timestamp.Time()
		if ts.After(now.Add(skew)) {
			rejected.Inc()
			return time.Time{}
		}
		if p.Value == 1 && at.Sub(ts) <= maxSampleAge {
			return ts
		}
	}
	return time.Time{}
}

// sampleAt chỉ dùng mẫu từ cùng một lượt scrape thành công. Không đọc lại
// mẫu cũ khi đích vừa khởi động lại hoặc nhãn đã biến mất.
func sampleAt(series *model.SampleStream, at time.Time) (float64, bool) {
	if len(series.Values) == 0 || at.IsZero() {
		return 0, false
	}
	p := series.Values[len(series.Values)-1]
	v := float64(p.Value)
	return v, p.Timestamp.Time().Equal(at) && v >= 0 && v < math.Exp2(64)
}

// collectionQueue ghép high watermark và commit theo từng partition, với
// nhóm đã định sẵn cho từng topic. Chỉ ước lượng tuổi từ lịch sử khi có lag.
func collectionQueue(matrix model.Matrix, bus, target, at time.Time, group string, failedFor *time.Duration, history func() model.Matrix) *es.CollectionStage {
	if target.IsZero() {
		return nil
	}
	type partition struct{ topic, id model.LabelValue }
	committed := make(map[partition]float64)
	for _, series := range matrix {
		topic := series.Metric["redpanda_topic"]
		wantGroup := group
		if group == normcontract.ConsumerGroup && topic == rawcontract.ScanTopic {
			wantGroup = normcontract.ScanConsumerGroup // SCAN tự lưu tiến độ trong group riêng.
		}
		if series.Metric[model.MetricNameLabel] == commitOffset && series.Metric["redpanda_group"] == model.LabelValue(wantGroup) {
			v, ok := sampleAt(series, bus)
			if ok {
				committed[partition{topic, series.Metric["redpanda_partition"]}] = v
			}
		}
	}

	var pending uint64
	var oldest time.Duration
	var offsets model.Matrix
	partitions := 0
	for _, series := range matrix {
		topic := series.Metric["redpanda_topic"]
		wantTopic := group == sinkcontract.ConsumerGroup && topic == normcontract.Topic ||
			group == normcontract.ConsumerGroup && (topic == rawcontract.Topic || topic == rawcontract.ScanTopic)
		if !wantTopic || series.Metric[model.MetricNameLabel] != highOffset || series.Metric["redpanda_namespace"] != "kafka" {
			continue
		}
		high, ok := sampleAt(series, bus)
		if !ok {
			return nil
		}
		partitions++
		key := partition{topic, series.Metric["redpanda_partition"]}
		commit, found := committed[key]
		if !found && high > 0 {
			return nil // Chưa biết group đã đọc tới đâu; không đoán từ số lô đầu tiên.
		}
		if high <= commit {
			continue
		}
		pending += uint64(high - commit)
		if offsets == nil {
			offsets = history()
			if offsets == nil {
				return nil
			}
		}
		age, ok := oldestWaiting(offsets, series.Metric, commit, at)
		if !ok {
			return nil
		}
		oldest = max(oldest, age)
	}
	if partitions == 0 {
		return nil
	}
	sample := bus
	if target.Before(sample) {
		sample = target
	}
	out := &es.CollectionStage{
		Status:  collectionState(at, sample, 0, oldest, failedFor),
		Pending: &pending, OldestAgeMs: new(oldest.Milliseconds()),
		SampledAt: timestamppb.New(sample),
	}
	if failedFor != nil {
		out.DestinationErrorMs = new(failedFor.Milliseconds())
	}
	return out
}

// oldestWaiting tìm mẫu high watermark cuối cùng chưa vượt commit. Nếu
// mất lượt scrape ngay quanh mốc, không trả một tuổi có sai số quá 15 giây.
func oldestWaiting(matrix model.Matrix, labels model.Metric, commit float64, at time.Time) (time.Duration, bool) {
	for _, series := range matrix {
		if !series.Metric.Equal(labels) {
			continue
		}
		for i := len(series.Values) - 2; i >= 0; i-- {
			point := series.Values[i]
			if float64(point.Value) <= commit {
				next := series.Values[i+1].Timestamp.Time()
				if next.Sub(point.Timestamp.Time()) > scrapePeriod+time.Second {
					// Jitter lịch scrape nhỏ hơn một giây; mất hẳn lượt thì bỏ mẫu.
					return 0, false
				}
				// Kẹp jitter để mức ước lượng cao hơn tuổi thật tối đa một lượt scrape.
				earliest := point.Timestamp.Time()
				if bound := next.Add(-scrapePeriod); bound.After(earliest) {
					earliest = bound
				}
				return max(0, at.Sub(earliest)), true
			}
		}
		return historyLimit, true
	}
	return 0, false
}

// collectionRate đo tốc độ bằng mẫu Vector trong cửa sổ 90 giây. Trả nil
// khi chưa có hai mẫu để đo tốc độ, kể cả khi exporter vừa khởi động.
func collectionRate(matrix model.Matrix, at time.Time, component string) *float64 {
	for _, series := range matrix {
		if series.Metric[model.MetricNameLabel] != "vector_component_sent_events_total" || series.Metric["job"] != normalizeJob ||
			series.Metric["component_id"] != model.LabelValue(component) {
			continue
		}
		if _, ok := sampleAt(series, at); !ok {
			continue
		}
		first, last := series.Values[0], series.Values[len(series.Values)-1]
		if first.Timestamp < last.Timestamp && last.Value >= first.Value {
			return new(float64(last.Value-first.Value) / last.Timestamp.Sub(first.Timestamp).Seconds())
		}
	}
	return nil
}

// isDestinationError chọn lỗi thử INSERT từ client HTTP của Event sink.
func isDestinationError(metric model.Metric) bool {
	name := metric[model.MetricNameLabel]
	return name == "vector_http_client_errors_total" ||
		name == "vector_http_client_responses_total" && (strings.HasPrefix(string(metric["status"]), "4") ||
			strings.HasPrefix(string(metric["status"]), "5"))
}

// hasDestinationFailure tránh đọc bảy ngày lịch sử khi tiến trình hiện tại
// chưa ghi nhận lần thử nào lỗi. at là lượt scrape mới nhất của Event sink.
func hasDestinationFailure(matrix model.Matrix, at time.Time) bool {
	for _, series := range matrix {
		if series.Metric["job"] == storageJob && isDestinationError(series.Metric) {
			if v, ok := sampleAt(series, at); ok && v > 0 {
				return true
			}
		}
	}
	return false
}

// destinationFailure so mức tăng từ các mẫu ClickHouse theo đúng thứ tự.
// Thành công chấm dứt chuỗi, kể cả khi cùng mẫu có thêm một lỗi.
func destinationFailure(matrix model.Matrix, current model.Time, at time.Time) *time.Duration {
	type changes struct{ failed, sent, restart bool }
	byTime := make(map[model.Time]changes)
	for _, series := range matrix {
		name := series.Metric[model.MetricNameLabel]
		sent := name == "vector_component_sent_events_total" && series.Metric["component_id"] == "event_store"
		failed := isDestinationError(series.Metric)
		if !sent && !failed && name != "vector_uptime_seconds" {
			continue
		}
		var prev model.SampleValue
		for i, point := range series.Values {
			if point.Timestamp > current {
				break
			}
			ch := byTime[point.Timestamp]
			ch.restart = ch.restart || name == "vector_uptime_seconds" && i > 0 && point.Value < prev
			ch.sent = ch.sent || sent && (point.Value > prev || point.Value < prev && point.Value > 0)
			ch.failed = ch.failed || failed && (point.Value > prev || point.Value < prev && point.Value > 0)
			byTime[point.Timestamp] = ch
			prev = point.Value
		}
	}
	times := make([]model.Time, 0, len(byTime))
	for ts := range byTime {
		times = append(times, ts)
	}
	slices.Sort(times)
	var start time.Time
	for _, ts := range times {
		ch := byTime[ts]
		switch {
		case ch.sent:
			start = time.Time{}
		case ch.failed && (start.IsZero() || ch.restart):
			start = ts.Time()
		case ch.restart:
			start = time.Time{}
		}
	}
	if start.IsZero() {
		return nil
	}
	return new(max(0, at.Sub(start)))
}

// deliveryCounts cộng bộ đếm của cùng mã lỗi thuộc một chặng. Nhãn source,
// partition, offset và mọi khoá lạ đều không đi qua API.
func deliveryCounts(matrix model.Matrix, job string, at time.Time) []*es.CollectionDeliveryFailure {
	var out []*es.CollectionDeliveryFailure
	for _, code := range []string{"DELIVERY_REJECTED", "DELIVERY_ERRORED"} {
		var total uint64
		found := false
		for _, series := range matrix {
			if series.Metric[model.MetricNameLabel] == deliveryFailures && series.Metric["job"] == model.LabelValue(job) &&
				series.Metric["error_code"] == model.LabelValue(code) {
				if v, ok := sampleAt(series, at); ok {
					found = true
					total += uint64(v)
				}
			}
		}
		if found {
			out = append(out, &es.CollectionDeliveryFailure{ErrorCode: code, Count: total})
		}
	}
	return out
}

// collectionDLQ chỉ trả bộ đếm có nguồn và mã đã biết của 06/08/18. Nếu một
// trong hai đích mất số liệu, bỏ cả chặng để số chưa đầy đủ không thành 0.
func collectionDLQ(matrix model.Matrix, normalize, storage time.Time) *es.CollectionStage {
	if normalize.IsZero() || storage.IsZero() {
		return nil
	}
	sample := normalize
	if storage.Before(sample) {
		sample = storage
	}
	out := &es.CollectionStage{Status: "normal", SampledAt: timestamppb.New(sample)}
	seen := make(map[model.LabelValue]map[string]bool)
	for _, series := range matrix {
		name, topic, code := series.Metric[model.MetricNameLabel], series.Metric["source_topic"], series.Metric["error_code"]
		var at time.Time
		var expected []string
		switch {
		case name == normcontract.DLQRecordsMetric && series.Metric["job"] == normalizeJob && topic == rawcontract.Topic:
			at, expected = normalize, normcontract.RawErrorCodes
		case name == normcontract.DLQRecordsMetric && series.Metric["job"] == normalizeJob && topic == rawcontract.ScanTopic:
			at, expected = normalize, normcontract.ScanErrorCodes
		case name == sinkcontract.DLQRecordsMetric && series.Metric["job"] == storageJob && topic == normcontract.Topic:
			at, expected = storage, sinkcontract.ErrorCodes
		default:
			continue
		}
		if v, ok := sampleAt(series, at); ok && slices.Contains(expected, string(code)) {
			if seen[topic] == nil {
				seen[topic] = make(map[string]bool)
			}
			seen[topic][string(code)] = true
			out.Errors = append(out.Errors, &es.CollectionError{SourceTopic: string(topic), ErrorCode: string(code), Count: uint64(v)})
		}
	}
	if len(seen[rawcontract.Topic]) != len(normcontract.RawErrorCodes) || len(seen[normcontract.Topic]) != len(sinkcontract.ErrorCodes) {
		return nil
	}
	return out
}
