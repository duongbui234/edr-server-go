package eventsearch

// Số đo của xuất tệp (LLD 9.9 mục 12): số việc theo trạng thái và dung lượng tệp đang
// giữ. Đọc thẳng PostgreSQL mỗi lần Prometheus hỏi, nên đúng dù có nhiều bản Event
// Search và không mất khi khởi động lại.

import (
	"context"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	contract "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
)

// exportScrapeTimeout là hạn của câu hỏi PostgreSQL trong một lần scrape.
const exportScrapeTimeout = 2 * time.Second

// exportStates là mọi trạng thái của một việc xuất, để trạng thái đang không có việc nào
// vẫn có số 0 thay vì biến mất.
var exportStates = []string{contract.ExportQueued, contract.ExportRunning, contract.ExportDone, contract.ExportFailed, contract.ExportCancelled}

// exportCollector hỏi PostgreSQL khi Prometheus scrape.
type exportCollector struct {
	server      *Server
	log         *slog.Logger // Báo lỗi đọc.
	jobs, bytes *prometheus.Desc
}

// ExportCollector trả bộ số đo của xuất tệp để đăng ký vào registry của tiến trình. s
// phải có PostgreSQL; log nhận lỗi đọc.
func (s *Server) ExportCollector(log *slog.Logger) prometheus.Collector {
	return &exportCollector{
		server: s, log: log,
		jobs:  prometheus.NewDesc("edr_event_export_jobs", "Export jobs kept, by state.", []string{"state"}, nil),
		bytes: prometheus.NewDesc("edr_event_export_stored_bytes", "Compressed bytes of export files kept.", nil, nil),
	}
}

// Describe gửi mô tả các số đo cho registry.
func (c *exportCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.jobs
	ch <- c.bytes
}

// Collect đếm việc theo trạng thái và cộng dung lượng. Không đọc được thì không gửi số
// nào: gửi 0 sẽ trông như kho trống.
func (c *exportCollector) Collect(ch chan<- prometheus.Metric) {
	// Collector của Prometheus không nhận context, nên mỗi lần scrape bắt đầu từ context rỗng.
	ctx, cancel := context.WithTimeout(context.Background(), exportScrapeTimeout)
	defer cancel()
	counts, used, err := c.server.exportUsage(ctx)
	if err != nil {
		c.log.WarnContext(ctx, "không đọc được tình trạng xuất tệp", "err", err)
		return
	}
	for _, state := range exportStates {
		ch <- prometheus.MustNewConstMetric(c.jobs, prometheus.GaugeValue, float64(counts[state]), state)
	}
	ch <- prometheus.MustNewConstMetric(c.bytes, prometheus.GaugeValue, float64(used))
}

// exportUsage trả số việc theo trạng thái và tổng byte của mọi tệp đang giữ.
func (s *Server) exportUsage(ctx context.Context) (map[string]int64, int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT state, count(*), coalesce(sum(byte_count), 0)::bigint FROM export_job GROUP BY state`)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	counts, used := map[string]int64{}, int64(0)
	for rows.Next() {
		var state string
		var count, size int64
		if err := rows.Scan(&state, &count, &size); err != nil {
			return nil, 0, err
		}
		counts[state] = count
		used += size
	}
	return counts, used, rows.Err()
}
