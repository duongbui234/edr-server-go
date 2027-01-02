package detectionengine

import (
	"context"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// scrapeTimeout là hạn của mỗi lần hỏi kho và PostgreSQL trong một lần scrape. Hai
// lần nối tiếp vẫn ngắn hơn scrape_timeout 5 giây của Prometheus, để một bên treo
// không làm mất số đo của bên kia.
const scrapeTimeout = 2 * time.Second

// newScanDuration tạo edr_detection_scan_duration_seconds: thời gian kho chạy một
// lát, theo loại luật (LLD 06.16 mục 12). Khoang cuối là 30 giây vì kho tự dừng câu
// truy vấn ở mức đó.
//
// Nhãn type="preview" là lượt chạy thử trên dữ liệu cũ và type="backfill" là quét bù
// khoảng trống: lát của chúng dài tới 6 giờ và không ai chờ cảnh báo tức thời từ chúng,
// nên cảnh báo vận hành bỏ cả hai ra.
//
// Cảnh báo: histogram_quantile(0.95, sum by (le, type) (rate(edr_detection_scan_duration_seconds_bucket{type!~"preview|backfill"}[5m]))) > 1.
func newScanDuration() *prometheus.HistogramVec {
	return prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "edr_detection_scan_duration_seconds",                               // Tên mà cảnh báo ở trên tra.
		Help:    "Time the event store took to run one scan slice, by rule type.",    // Lời giải thích hiện ở /metrics.
		Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 20, 30}, // Ngưỡng các khoang (giây); thiếu khoang quanh 1 giây thì p95 của cảnh báo sai nhiều.
	}, []string{"type"}) // Nhãn filter, count, backfill hoặc preview: bốn loại lượt đọc nặng nhẹ khác nhau.
}

// newCompactCounter tạo edr_detection_compact_reads_total: số lần đọc gọn (LLD 06.16
// mục 4.2 và 12), theo loại lượt đọc như số đo thời gian đọc: filter, count, backfill
// hoặc preview. Khác 0 nghĩa là đang có tấn công lớn hoặc luật quá rộng, và cảnh báo
// của đoạn đó chưa đủ.
//
// Cảnh báo: sum by (type) (increase(edr_detection_compact_reads_total{type!~"preview|backfill"}[15m])) > 0.
func newCompactCounter() *prometheus.CounterVec {
	return prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "edr_detection_compact_reads_total",                                     // Tên mà cảnh báo ở trên tra.
		Help: "Compact reads of slices too heavy to read in full, by scan lane type.", // Lời giải thích hiện ở /metrics.
	}, []string{"type"}) // Nhãn như của thời gian đọc; chạy thử và quét bù đọc dữ liệu cũ nên cảnh báo trên bỏ ra.
}

// newRejectedCounter tạo edr_detection_outbox_rejected_total: bản tin bị bỏ qua vì
// Redpanda không bao giờ nhận được byte của nó, theo tên lỗi Kafka (LLD 06.16 mục 12).
//
// Cảnh báo: sum(increase(edr_detection_outbox_rejected_total[15m])) > 0, có cảnh báo chưa tới được SOC.
func newRejectedCounter() *prometheus.CounterVec {
	counter := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "edr_detection_outbox_rejected_total",                              // Tên mà cảnh báo ở trên tra.
		Help: "Alert messages skipped because the broker can never accept them.", // Lời giải thích hiện ở /metrics.
	}, []string{"code"}) // Nhãn tên lỗi Kafka, chỉ các giá trị của ledger.RejectCodes.
	for _, code := range ledger.RejectCodes() {
		counter.WithLabelValues(code) // Có mặt với giá trị 0 từ đầu, để lần đầu tăng cũng hiện trong increase().
	}
	return counter
}

// newSourceApplyDuration tạo edr_ioc_source_apply_seconds: thời gian từ lúc mở tới lúc commit giao dịch nhận danh sách
// của một nguồn IoC (06.17 mục 28). Giao dịch giữ khoá dòng luật "Đối chiếu IoC" nên lượt ghi kết quả đối chiếu chờ
// đúng ngần ấy; khoang cuối 30 giây, quá đó thì Integration Service đã gần hết hạn 60 giây của lời gọi.
//
// Truy vấn: histogram_quantile(0.95, sum by (le) (rate(edr_ioc_source_apply_seconds_bucket[1h]))).
func newSourceApplyDuration() prometheus.Histogram {
	return prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "edr_ioc_source_apply_seconds",
		Help:    "Time to apply one delivery of an indicator source list.",
		Buckets: []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30},
	})
}

// newPackageApplyDuration tạo edr_detection_rule_package_apply_seconds: thời gian một lần áp dụng gói luật, kể cả lần
// không xong (06.16 mục 27). Gói 2.000 luật mất khoảng một giây; API Gateway bỏ ở giây 45, nên hai khoang cuối là 30 và 45.
//
// Cảnh báo: sum(increase(edr_detection_rule_package_apply_seconds_count[1h])) - sum(increase(edr_detection_rule_package_apply_seconds_bucket{le="30"}[1h])) > 0.
func newPackageApplyDuration() prometheus.Histogram {
	return prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "edr_detection_rule_package_apply_seconds",
		Help:    "Time to apply one rule package, including attempts that did not finish.",
		Buckets: []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 45},
	})
}

// stateCollector xuất các số đo tính lúc scrape (LLD 06.16 mục 12): độ chậm của mốc
// an toàn và của luật, khoảng trống phát hiện, outbox. Hỏi kho và sổ khớp mỗi lần
// scrape thay vì lấy số của vòng quét, vì các số này phải có cả khi vòng quét đứng.
//
// Cảnh báo vận hành:
//
//	max(edr_detection_horizon_lag_seconds) > 30     một INSERT đang treo giữ mốc đứng yên, mọi luật dừng theo
//	max(edr_detection_scan_lag_seconds) > 60        có luật chậm lịch
//	max(edr_detection_outbox_oldest_seconds) > 60   Redpanda không nhận bản tin
//	max(edr_detection_gaps{reason="failed"}) > 0 or max(edr_detection_gaps{state="lost"}) > 0
//	max(edr_detection_rule_packages{state="rejected"}) > 0   có gói luật bị từ chối
//	max(edr_detection_rule_packages_untrusted) > 0           đang dùng gói luật mà khoá ký đã bị gỡ
type stateCollector struct {
	horizon func(context.Context) (eventread.Horizon, error) // Store.Horizon.
	backlog func(context.Context) (ledger.Backlog, error)    // Ledger.Backlog.
	log     *slog.Logger                                     // Báo lỗi đọc.

	horizonLag, scanLag, gaps, waiting, oldest, iocs, retro, retroTasks, packages, untrusted *prometheus.Desc // Mô tả từng số đo.
}

// newStateCollector tạo collector hỏi kho bằng horizon, hỏi sổ khớp bằng backlog và
// báo lỗi qua log. Run đăng ký nó vào registry của tiến trình.
func newStateCollector(horizon func(context.Context) (eventread.Horizon, error), backlog func(context.Context) (ledger.Backlog, error), log *slog.Logger) *stateCollector {
	desc := func(name, help string, labels ...string) *prometheus.Desc {
		return prometheus.NewDesc("edr_detection_"+name, help, labels, nil)
	}
	return &stateCollector{
		horizon: horizon, backlog: backlog, log: log,
		horizonLag: desc("horizon_lag_seconds", "Event store clock minus the safe read horizon."),
		scanLag:    desc("scan_lag_seconds", "Event store clock minus the slowest live rule's position and period."),
		gaps:       desc("gaps", "Unfinished or lost detection gaps, by reason and state.", "reason", "state"),
		waiting:    desc("outbox_waiting", "Alert messages not yet acknowledged by the broker."),
		oldest:     desc("outbox_oldest_seconds", "Age of the oldest alert message not yet acknowledged."),
		// Tiền tố riêng theo 06.17 mục 10; deploy/prometheus phải giữ cả tiền tố này.
		iocs: prometheus.NewDesc("edr_ioc_active", "Indicator values currently in effect, by kind.", []string{"kind"}, nil),
		retro: prometheus.NewDesc("edr_ioc_retro_remaining_seconds",
			"Stored time span still to be searched for newly imported indicators.", nil, nil),
		retroTasks: prometheus.NewDesc("edr_ioc_retro_tasks",
			"Indicator retro matching tasks waiting or running.", nil, nil),
		packages:  desc("rule_packages", "Rule packages held, by state.", "state"),
		untrusted: desc("rule_packages_untrusted", "Applied rule packages with no trusted signing key left."),
	}
}

// Describe gửi mô tả các số đo cho registry.
func (c *stateCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{c.horizonLag, c.scanLag, c.gaps, c.waiting, c.oldest, c.iocs, c.retro, c.retroTasks, c.packages, c.untrusted} {
		ch <- d
	}
}

// Collect hỏi kho và sổ khớp rồi gửi số đo. Bên nào không trả lời thì không gửi số
// của bên đó: gửi 0 sẽ tắt nhầm cảnh báo đang bật.
func (c *stateCollector) Collect(ch chan<- prometheus.Metric) {
	gauge := func(d *prometheus.Desc, value float64, labels ...string) {
		ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, value, labels...)
	}
	// Collector của Prometheus không nhận context, nên mỗi lần scrape bắt đầu từ một context rỗng.
	ctx := context.Background()
	h, storeErr := ask(ctx, c.horizon)
	if storeErr != nil {
		c.log.WarnContext(ctx, "không đọc được mốc đọc an toàn", "err", storeErr)
	} else {
		// Hai giờ cùng lấy từ đồng hồ kho nên hiệu số không bao giờ âm.
		gauge(c.horizonLag, h.StoreNow.Sub(h.Safe).Seconds())
	}
	b, bookErr := ask(ctx, c.backlog)
	if bookErr != nil {
		c.log.WarnContext(ctx, "không đọc được tồn đọng của sổ khớp", "err", bookErr)
		return
	}
	for kind, n := range b.Gaps {
		gauge(c.gaps, float64(n), kind.Reason, kind.State)
	}
	for _, kind := range ledger.IocKinds() {
		gauge(c.iocs, float64(b.Iocs[kind]), kind)
	}
	gauge(c.retro, b.Retro.Seconds())
	gauge(c.retroTasks, float64(b.RetroTasks))
	for _, state := range ledger.PackageStates() {
		gauge(c.packages, float64(b.Packages[state]), state)
	}
	gauge(c.untrusted, float64(b.Untrusted))
	gauge(c.waiting, float64(b.Waiting))
	gauge(c.oldest, b.Oldest.Seconds())
	if storeErr == nil && !b.Due.IsZero() {
		// Mốc của luật cũng theo đồng hồ kho. Âm nghĩa là chưa tới lượt kế tiếp.
		gauge(c.scanLag, max(h.StoreNow.Sub(b.Due).Seconds(), 0))
	}
}

// ask gọi query với hạn scrapeTimeout tính trên ctx. Lần scrape không có hạn riêng,
// nên hạn này là thứ duy nhất dừng được một lần hỏi bị treo.
func ask[T any](ctx context.Context, query func(context.Context) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(ctx, scrapeTimeout)
	defer cancel()
	return query(ctx)
}
