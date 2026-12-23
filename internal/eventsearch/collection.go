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
	"github.com/duongbui234/edr-server-go/internal/platform/storetls"
)

const (
	// scrapePeriod là chu kỳ Prometheus thu số đo nội bộ (LLD 9.1 mục 5.2:
	// "mỗi 15 giây"; deploy/prometheus/prometheus.yml). oldestWaiting dùng nó
	// để kẹp tuổi ước lượng giữa hai lượt scrape.
	scrapePeriod = 15 * time.Second
	// maxSampleAge là tuổi lớn nhất của một mẫu còn được dùng (LLD 9.1 mục
	// 5.2: số đo quá 90 giây là thiếu số liệu). Bằng sáu chu kỳ scrape, nên
	// một hai lượt scrape lỡ không làm chặng nhảy sang "Chưa có số liệu".
	maxSampleAge = 90 * time.Second
	// historyLimit là thời gian Prometheus giữ số đo (LLD 9.1 mục 5.2: "giữ 7
	// ngày"); oldestWaiting trả đúng giá trị này khi bản ghi chờ cũ hơn cả
	// lịch sử.
	historyLimit = 7 * 24 * time.Hour
	// highOffset là số đo Redpanda của offset cao nhất từng partition (high
	// watermark): bản ghi kế tiếp sẽ nhận offset này.
	highOffset = "redpanda_kafka_max_offset"
	// commitOffset là số đo Redpanda của offset một consumer group đã commit
	// trên từng partition; hiệu với highOffset là số bản ghi còn chờ.
	commitOffset = "redpanda_kafka_consumer_group_committed_offset"
	// normalizeJob là job Prometheus scrape Vector của Event normalize (chặng
	// Chuẩn hoá).
	normalizeJob = "event-normalize"
	// storageJob là job Prometheus scrape Vector của Event sink (chặng Ghi
	// kho).
	storageJob = "event-sink"
	// agentStageJob là job Prometheus scrape cổng quản trị của Agent
	// Management, nơi xuất bốn gauge chặng Agent theo nhóm (ticket 16).
	agentStageJob    = "agent-management"
	deliveryFailures = "edr_kafka_source_delivery_failures_total" // Tuỳ chọn từ Vector của ticket 21.
	// Chỉ lấy nhãn và tên cố định từ cấu hình scrape nội bộ. Dùng range
	// vector để lấy timestamp của mẫu thực, kể cả đúng biên 90 giây.
	// Cùng một câu đọc cả gauge chặng Agent (edr_agent_status_*) của job
	// agent-management, để mọi chặng cùng một giờ đánh giá.
	currentCollection  = `{job=~"redpanda|event-normalize|event-sink|agent-management",__name__=~"up|redpanda_kafka_(max_offset|consumer_group_committed_offset)|vector_(component_sent_events_total|http_client_(errors|responses)_total)|edr_event_(normalize|sink)_dlq_records_total|edr_kafka_source_delivery_failures_total|edr_agent_status_(pending_records|pending_payload_bytes|oldest_pending_age_seconds|received_timestamp_seconds|stale_installations)"}[91s]`
	offsetHistory      = `redpanda_kafka_max_offset{job="redpanda"}[7d]`
	destinationHistory = `{job="event-sink",__name__=~"vector_(http_client_(errors|responses)_total|component_sent_events_total|uptime_seconds)"}[7d]`
)

const (
	// collectionSlots là số lượt đọc số liệu chạy cùng lúc trên một instance
	// Event Search (LLD 9.1 mục 5.2). Ngân sách này riêng với truy vấn kho, nên
	// Prometheus chậm không chiếm được chỗ đọc ClickHouse. Đề xuất của người
	// viết, chưa chốt.
	collectionSlots = 2
	// collectionSlotWait là thời gian một lượt chờ chỗ trống khi các chỗ đang
	// bận. Bằng hạn một lượt đọc, nên lượt chờ có chỗ ngay khi một lượt đang
	// chạy xong hoặc hết hạn. Hết thời gian chờ mới trả thiếu số liệu: trả ngay
	// làm Console hiện "Chưa có số liệu" dù Prometheus vẫn chạy (Spec phần 3 c4).
	collectionSlotWait = 5 * time.Second
	// collectionQueryTimeout là hạn của mọi truy vấn Prometheus trong một lượt
	// đọc, tính sau khi đã có chỗ.
	collectionQueryTimeout = 5 * time.Second
)

// collectionReader có ngân sách độc lập với truy vấn kho; Prometheus lỗi
// không thể chiếm chỗ đọc ClickHouse. skewRejected đếm lần bỏ mẫu tương lai.
type collectionReader struct {
	// endpoint là URL API truy vấn tức thời của Prometheus (/api/v1/query),
	// dựng một lần từ EDR_EVENT_SEARCH_PROMETHEUS_URL.
	endpoint url.URL
	// http là client dùng chung với đường đọc kho (cùng CA, không theo
	// chuyển hướng).
	http *http.Client
	// slots là ngân sách lượt đọc số liệu chạy cùng lúc, dung lượng
	// collectionSlots; mỗi lượt giữ một chỗ trong lúc chạy.
	slots chan struct{}
	// skewRejected đếm mẫu bị bỏ vì ở tương lai quá dung sai lệch giờ.
	skewRejected prometheus.Counter
}

// maxPrometheusResponse là trần byte đọc từ một phản hồi Prometheus. Lịch
// sử 7 ngày của nhiều partition có thể lớn; trần này giữ bộ nhớ có giới hạn
// kể cả khi Prometheus cấu hình sai và trả nhiều chuỗi hơn lab dự kiến.
const maxPrometheusResponse = 32 << 20

// newCollectionReader dùng endpoint nội bộ cấu hình khi khởi động, không
// thăm dò Prometheus; endpoint sai trả lỗi, rỗng nghĩa là chưa có nguồn số đo.
func newCollectionReader(endpoint string, client *http.Client, reg prometheus.Registerer) (*collectionReader, error) {
	if endpoint == "" {
		return nil, nil
	}
	u, err := storetls.ParseEndpoint(endpoint)
	if err != nil {
		return nil, fmt.Errorf("endpoint Prometheus không hợp lệ")
	}
	u.Path = "/api/v1/query" // Chỉ dùng API truy vấn tức thời; câu truy vấn là hằng định sẵn.
	rejected := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "edr_collection_future_samples_total", // Chỉ đếm sự kiện bỏ mẫu, không nhãn Agent hay nhóm.
		Help: "Số mẫu Tình trạng thu thập bị bỏ vì vượt dung sai lệch giờ.",
	})
	reg.MustRegister(rejected)
	return &collectionReader{endpoint: u, http: client, slots: make(chan struct{}, collectionSlots), skewRejected: rejected}, nil
}

// ReadCollection nhận actor từ Gateway qua mTLS. Chỉ phiên có phạm vi toàn
// bộ nhóm mới đọc số tổng của bus và kho. Phiên giới hạn nhóm chỉ nhận chặng
// Agent của nhóm mình (LLD 9.1 mục 5.2, Q28); không có nhóm nào thì không
// nhận gì. Khi mọi chỗ đọc đang bận, chờ tối đa collectionSlotWait. Khi
// Prometheus thiếu, lỗi hay vẫn bận sau thời gian chờ, trả chặng thiếu số
// liệu để đường đọc và ghi sự kiện vẫn độc lập.
//
// Trả PermissionDenied khi vai trò không được xem số liệu, hoặc actor vừa
// có toàn bộ nhóm vừa liệt kê nhóm (Gateway dựng actor sai).
func (s *Server) ReadCollection(ctx context.Context, req *es.ReadCollectionRequest) (*es.ReadCollectionResponse, error) {
	actor := req.GetActor()
	switch actor.GetRole() {
	case auth.RoleAdministrator, auth.RoleSOCAnalyst, auth.RoleReadOnly:
	default:
		return nil, status.Error(codes.PermissionDenied, "vai trò không có quyền xem số liệu")
	}
	if actor.GetAllGroups() && len(actor.GetGroupIds()) != 0 {
		return nil, status.Error(codes.PermissionDenied, "phạm vi nhóm mâu thuẫn")
	}
	// inScope cho biết số đo của một nhóm có thuộc phạm vi người xem không.
	inScope := func(string) bool { return true }
	if !actor.GetAllGroups() {
		if len(actor.GetGroupIds()) == 0 {
			return &es.ReadCollectionResponse{}, nil // Không có nhóm: không có số nào để xem.
		}
		inScope = func(group string) bool { return slices.Contains(actor.GetGroupIds(), group) }
	}
	c := s.collection
	if c == nil {
		return &es.ReadCollectionResponse{}, nil
	}
	wait := time.NewTimer(collectionSlotWait)
	defer wait.Stop()
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-wait.C:
		return &es.ReadCollectionResponse{}, nil // Vẫn bận sau thời gian chờ.
	case <-ctx.Done():
		return nil, status.FromContextError(ctx.Err()).Err() // Gateway đã huỷ hoặc hết hạn.
	}
	ctx, cancel := context.WithTimeout(ctx, collectionQueryTimeout)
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
	agent := collectionAgent(current, at, now, s.skew, c.skewRejected, inScope)
	if !actor.GetAllGroups() {
		// Số tổng của bus và kho gộp mọi nhóm: phiên giới hạn nhóm không nhận.
		return &es.ReadCollectionResponse{Agent: agent}, nil
	}
	bus := healthyAt(current, "redpanda", at, now, s.skew, c.skewRejected)
	normalize := healthyAt(current, normalizeJob, at, now, s.skew, c.skewRejected)
	storage := healthyAt(current, storageJob, at, now, s.skew, c.skewRejected)
	out := &es.ReadCollectionResponse{Dlq: collectionDLQ(current, normalize, storage), Agent: agent}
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
//
// Tham số:
//   - ctx:  hạn collectionQueryTimeout của lượt đọc, kèm huỷ từ Gateway.
//   - c:    reader giữ endpoint và client HTTP.
//   - expr: một trong các câu PromQL định sẵn ở đầu tệp (hoặc "time()").
//   - at:   giờ đánh giá; rỗng ở câu đầu tiên của lượt đọc.
//
// Trả kết quả đúng kiểu T. Trả lỗi khi không gửi được request, Prometheus
// trả HTTP khác 200, phản hồi vượt maxPrometheusResponse hoặc không phải
// JSON đúng kiểu, hay Prometheus báo không thành công hoặc kèm cảnh báo.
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
	// Phản hồi dài quá trần thì JSON bị cắt và Decode trả lỗi.
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxPrometheusResponse)).Decode(&body); err != nil {
		return out, err
	}
	if body.Status != "success" || len(body.Warnings) > 0 {
		return out, fmt.Errorf("thiếu số đo trong phản hồi Prometheus")
	}
	return body.Data.Result, nil
}

// collectionState áp thứ tự xét 9.1. failedFor nil là đích không lỗi; con
// trỏ tới 0 là lỗi vừa bắt đầu. sample là mẫu thực cũ nhất cần dùng.
//
// Tham số:
//   - now:       mốc so tuổi mẫu; các nơi gọi truyền giờ đánh giá của
//     Prometheus, cùng đồng hồ với sample.
//   - sample:    giờ scrape cũ nhất trong các mẫu đã dùng; rỗng là chưa có.
//   - skew:      dung sai cho mẫu ở tương lai; 0 khi cùng một đồng hồ.
//   - wait:      tuổi bản ghi chờ lâu nhất của chặng.
//   - failedFor: thời gian đích lỗi liên tục (chỉ chặng Ghi kho).
//
// Trả một trong bốn trạng thái của eventsearchcontract: thiếu số liệu trước,
// rồi Suy giảm (chờ từ 300 giây hoặc đích lỗi từ 60 giây), Chậm (chờ từ 60
// giây hoặc đích vừa lỗi), còn lại Bình thường.
func collectionState(now, sample time.Time, skew, wait time.Duration, failedFor *time.Duration) string {
	switch {
	case sample.IsZero() || sample.After(now.Add(skew)) || now.Sub(sample) > maxSampleAge:
		return contract.CollectionNoData
	case wait >= 300*time.Second || failedFor != nil && *failedFor >= 60*time.Second:
		return contract.CollectionDegraded
	case wait >= 60*time.Second || failedFor != nil:
		return contract.CollectionSlow
	default:
		return contract.CollectionNormal
	}
}

// agentGauges ánh xạ tên bốn gauge số đo chặng Agent sang vị trí của chúng
// trong groupValues của collectionAgent; nhóm phải có đủ bốn gauge trong
// cùng lượt scrape mới được cộng vào tổng.
var agentGauges = map[model.LabelValue]int{
	"edr_agent_status_pending_records":            0,
	"edr_agent_status_pending_payload_bytes":      1,
	"edr_agent_status_oldest_pending_age_seconds": 2,
	"edr_agent_status_received_timestamp_seconds": 3,
}

// agentStaleGauge là gauge Agent Management xuất theo nhóm: số bản cài có
// Status quá 90 giây, đã ra khỏi tổng của nhóm (quyết định người dùng
// 20/12/2026). Nhóm chỉ còn bản cài như vậy thì chỉ có gauge này.
const agentStaleGauge = "edr_agent_status_stale_installations"

// collectionAgent dựng chặng Agent (LLD 9.1 mục 5.2) từ các gauge Agent
// Management xuất theo nhóm, trong cùng lượt scrape thành công gần nhất của
// job agent-management. Nhóm thiếu gauge nào trong bốn gauge số đo bị bỏ
// khỏi tổng; các nhóm trong phạm vi được cộng bản ghi, byte và số bản cài
// bị bỏ, lấy tuổi chờ lớn nhất và giờ nhận Status cũ nhất.
//
// Agent Management đã bỏ Status quá 90 giây (cộng dung sai) lúc scrape, nên
// ở đây tuổi số đo là tuổi lượt scrape, so với giờ đánh giá at của cùng
// Prometheus như chặng bus và kho; không xét lại giờ nhận Status lần thứ hai
// (hai tầng tính tuổi cùng một cách, chặng không nhảy sang thiếu số liệu
// theo thời điểm đọc). Giờ nhận Status chỉ còn dùng để chặn mốc tương lai:
// quá dung sai skew so với đồng hồ Event Search thì thiếu số liệu và đếm
// rejected. Trạng thái theo tuổi chờ lâu nhất Agent đo: từ 60 giây
// CollectionSlow, từ 300 giây CollectionDegraded.
//
// Tham số:
//   - matrix:   kết quả currentCollection.
//   - at:       giờ đánh giá của Prometheus (đồng hồ Prometheus).
//   - now:      đồng hồ của Event Search.
//   - skew:     dung sai lệch đồng hồ giữa Event Search và Agent Management
//     hay Prometheus.
//   - rejected: đếm mẫu bị bỏ vì ở tương lai quá dung sai.
//   - inScope:  true với nhóm người xem được đọc.
//
// Trả nil khi Agent Management không scrape được hoặc không nhóm nào trong
// phạm vi có gauge; chặng no_data kèm số bản cài bị bỏ (không kèm số đo)
// khi không nhóm nào còn đủ số đo hoặc giờ nhận ở tương lai quá dung sai;
// còn lại là chặng đủ số.
func collectionAgent(matrix model.Matrix, at, now time.Time, skew time.Duration, rejected prometheus.Counter, inScope func(string) bool) *es.CollectionStage {
	scraped := healthyAt(matrix, agentStageJob, at, now, skew, rejected)
	if scraped.IsZero() {
		return nil
	}
	// groupValues giữ bốn gauge số đo của một nhóm theo vị trí trong
	// agentGauges.
	type groupValues struct {
		values [4]float64 // Giá trị gauge ở lượt scrape scraped.
		seen   [4]bool    // Gauge ở vị trí đó có mẫu trong lượt scrape này không.
	}
	groups := map[string]*groupValues{}
	var (
		stale     float64 // Số bản cài bị bỏ, cộng mọi nhóm trong phạm vi.
		staleSeen bool    // Có nhóm nào trong phạm vi xuất gauge đếm không.
	)
	for _, series := range matrix {
		name := series.Metric[model.MetricNameLabel]
		group := string(series.Metric["group_id"])
		if series.Metric["job"] != agentStageJob || group == "" || !inScope(group) {
			continue
		}
		v, ok := sampleAt(series, scraped)
		if !ok {
			continue // Mẫu của lượt scrape cũ: nhóm đã không còn Status nào.
		}
		if name == agentStaleGauge {
			stale += v
			staleSeen = true
			continue
		}
		index, known := agentGauges[name]
		if !known {
			continue
		}
		g := groups[group]
		if g == nil {
			g = &groupValues{}
			groups[group] = g
		}
		g.values[index], g.seen[index] = v, true
	}
	var (
		pending, bytes, oldest float64
		received               = math.Inf(1) // Giờ nhận cũ nhất, giây Unix.
	)
	for _, g := range groups {
		if g.seen != [4]bool{true, true, true, true} {
			continue
		}
		pending += g.values[0]
		bytes += g.values[1]
		oldest = max(oldest, g.values[2])
		received = min(received, g.values[3])
	}
	// staleCount là số bản cài bị bỏ để Console hiện; vắng khi Agent
	// Management chưa xuất gauge này (bản cũ).
	var staleCount *uint64
	if staleSeen {
		staleCount = new(uint64(stale))
	}
	noData := &es.CollectionStage{Status: contract.CollectionNoData, StaleInstallations: staleCount}
	if math.IsInf(received, 1) {
		if staleSeen {
			return noData // Chỉ còn bản cài ngừng gửi Status: báo số bị bỏ.
		}
		return nil
	}
	if time.UnixMilli(int64(math.Round(received * 1000))).After(now.Add(skew)) {
		rejected.Inc()
		return noData
	}
	wait := time.Duration(oldest * float64(time.Second))
	// Cùng đồng hồ Prometheus (at và giờ scrape), nên không cần dung sai.
	state := collectionState(at, scraped, 0, wait, nil)
	if state == contract.CollectionNoData {
		return noData
	}
	return &es.CollectionStage{
		Status:              state,
		Pending:             new(uint64(pending)),
		PendingPayloadBytes: new(uint64(bytes)),
		OldestAgeMs:         new(wait.Milliseconds()),
		StaleInstallations:  staleCount,
		// Kẹp mốc hiển thị về now khi giờ scrape ở tương lai trong dung
		// sai; kẹp tại đây vì phiên giới hạn nhóm không qua bước kẹp chung.
		SampledAt: timestamppb.New(minTime(scraped, now)),
	}
}

// healthyAt trả giờ scrape gần nhất của job khi scrape thành công, còn mới
// và nằm trong dung sai giữa hai máy. Dùng up để bỏ ngay mẫu của đích đã mất.
//
// Tham số:
//   - matrix:   kết quả currentCollection.
//   - job:      job Prometheus cần xét (redpanda, normalizeJob, storageJob,
//     agentStageJob).
//   - at:       giờ đánh giá của Prometheus; mẫu cũ hơn maxSampleAge so với
//     mốc này là hết hạn.
//   - now:      đồng hồ của Event Search, để chặn mẫu ở tương lai.
//   - skew:     dung sai lệch giờ giữa Prometheus và Event Search.
//   - rejected: đếm mẫu ở tương lai quá dung sai.
//
// Trả mốc rỗng khi job không có chuỗi up, lượt scrape cuối thất bại (up
// khác 1), mẫu quá cũ, hoặc mẫu ở tương lai quá dung sai (khi đó đếm
// rejected).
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
//
// Tham số:
//   - matrix:    kết quả currentCollection.
//   - bus:       giờ scrape Redpanda còn khoẻ (healthyAt của job redpanda);
//     offset đọc ở đúng lượt này.
//   - target:    giờ scrape còn khoẻ của Vector ở chặng đang xét (Event
//     normalize hoặc Event sink); rỗng là chặng thiếu số liệu.
//   - at:        giờ đánh giá của Prometheus.
//   - group:     consumer group của chặng, normcontract.ConsumerGroup hoặc
//     sinkcontract.ConsumerGroup; quyết định topic nào được đếm.
//   - failedFor: thời gian đích lỗi liên tục, chỉ chặng Ghi kho có.
//   - history:   hàm đọc offsetHistory, chỉ gọi khi có partition còn chờ;
//     nơi gọi dùng chung kết quả giữa hai chặng.
//
// Trả nil khi target rỗng, không có partition nào, một partition thiếu mẫu
// ở lượt bus, chưa biết group đã commit tới đâu, hoặc không đọc được lịch
// sử khi cần; còn lại là chặng có số bản ghi chờ và tuổi chờ lâu nhất.
func collectionQueue(matrix model.Matrix, bus, target, at time.Time, group string, failedFor *time.Duration, history func() model.Matrix) *es.CollectionStage {
	if target.IsZero() {
		return nil
	}
	// partition là khoá (topic, số partition) để ghép commit với high watermark.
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
	sample := minTime(bus, target) // Chặng chỉ mới bằng mẫu cũ hơn trong hai nguồn.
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

// oldestWaiting ước lượng tuổi bản ghi chờ lâu nhất của một partition (LLD
// 9.1 mục 5.2, "Tuổi chờ trên bus") cho chặng Chuẩn hoá hoặc Ghi kho.
//
// Tham số:
//   - matrix: lịch sử offset cao nhất 7 ngày (offsetHistory) của Prometheus.
//   - labels: nhãn đúng chuỗi của partition đang xét, lấy từ currentCollection.
//   - commit: offset group đã commit ở lượt scrape mới nhất.
//   - at:     giờ đánh giá của Prometheus, cùng đồng hồ với timestamp mẫu.
//
// Tìm mẫu cuối cùng có offset cao nhất chưa vượt commit: bản ghi chưa xử lý
// cũ nhất vào bus sau mẫu đó, trước hoặc đúng mẫu kế tiếp. Trả (tuổi, true);
// không còn mẫu nào chưa vượt commit trong 7 ngày thì trả 7 ngày; không thấy
// chuỗi của partition thì trả (0, false) để chặng báo thiếu số liệu.
func oldestWaiting(matrix model.Matrix, labels model.Metric, commit float64, at time.Time) (time.Duration, bool) {
	for _, series := range matrix {
		if !series.Metric.Equal(labels) {
			continue
		}
		for i := len(series.Values) - 2; i >= 0; i-- {
			point := series.Values[i]
			if float64(point.Value) <= commit {
				next := series.Values[i+1].Timestamp.Time()
				earliest := point.Timestamp.Time()
				// Lịch scrape đều (lệch dưới một giây): kẹp để tuổi ước lượng cao hơn
				// tuổi thật tối đa một chu kỳ 15 giây mà vẫn không thấp hơn quá 1 giây.
				// Mất hẳn lượt scrape quanh mốc (máy tải nặng, scrape Redpanda quá hạn
				// 5 giây) thì giữ mẫu trước khoảng hở: tuổi cao hơn thật tối đa bằng
				// khoảng hở, không bao giờ thấp hơn. Trước đây nhánh này bỏ cả chặng,
				// làm Ghi kho thiếu số liệu suốt sự cố dù đích đã lỗi đủ 60 giây
				// (ticket 14 Phase 2, kiểm smoke "ClickHouse dừng" chập chờn).
				if gap := next.Sub(earliest); gap <= scrapePeriod+time.Second {
					if bound := next.Add(-scrapePeriod); bound.After(earliest) {
						earliest = bound
					}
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
//
// Tham số:
//   - matrix:    kết quả currentCollection (cửa sổ 91 giây).
//   - at:        giờ scrape còn khoẻ của Event normalize; chuỗi phải có mẫu
//     ở đúng lượt này.
//   - component: component_id của Vector cần đo, "raw_batches" (lô nhận)
//     hoặc "normalized_events" (sự kiện đã chuẩn hoá).
//
// Trả số mỗi giây giữa mẫu đầu và mẫu cuối của cửa sổ. Bộ đếm giảm (Vector
// khởi động lại) cũng trả nil để không báo tốc độ âm.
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
//
// Tham số:
//   - matrix:  kết quả destinationHistory (7 ngày số đo của Event sink).
//   - current: giờ scrape mới nhất còn khoẻ của Event sink, dạng thời gian
//     Prometheus; mẫu sau mốc này chưa thuộc lượt đọc nên bị bỏ.
//   - at:      giờ đánh giá của Prometheus, mốc tính thời gian lỗi.
//
// current giới hạn mẫu được xét; at là mốc trừ để ra thời gian lỗi. Trả nil
// khi lần ghi gần nhất đã thành công hoặc Vector vừa khởi động lại mà chưa
// lỗi; còn lại là thời gian từ lần lỗi đầu của chuỗi lỗi hiện tại tới at.
func destinationFailure(matrix model.Matrix, current model.Time, at time.Time) *time.Duration {
	// changes ghi điều xảy ra ở một mốc scrape: có lỗi INSERT, có sự kiện
	// ghi thành công, Vector khởi động lại (uptime giảm).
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
//
// Tham số:
//   - matrix: kết quả currentCollection.
//   - job:    normalizeJob hoặc storageJob, chặng đang xét.
//   - at:     giờ scrape còn khoẻ của job đó; chỉ cộng mẫu ở đúng lượt này.
//
// Trả một mục cho mỗi mã DELIVERY_REJECTED, DELIVERY_ERRORED có số đo (Vector
// của ticket 21 xuất); nil khi Vector chưa xuất bộ đếm này.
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
//
// Tham số:
//   - matrix:    kết quả currentCollection.
//   - normalize: giờ scrape còn khoẻ của Event normalize (bộ đếm DLQ của
//     events.raw và events.scan).
//   - storage:   giờ scrape còn khoẻ của Event sink (bộ đếm DLQ của
//     events.norm).
//
// Trả nil khi một trong hai mốc rỗng hoặc thiếu bộ đếm của một mã lỗi đã
// biết; còn lại là chặng DLQ Bình thường kèm số bản ghi theo nguồn và mã.
func collectionDLQ(matrix model.Matrix, normalize, storage time.Time) *es.CollectionStage {
	if normalize.IsZero() || storage.IsZero() {
		return nil
	}
	sample := minTime(normalize, storage) // Mẫu cũ hơn trong hai nguồn.
	out := &es.CollectionStage{Status: contract.CollectionNormal, SampledAt: timestamppb.New(sample)}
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

// minTime trả mốc sớm hơn trong hai mốc a, b.
func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
