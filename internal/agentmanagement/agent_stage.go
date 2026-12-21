package agentmanagement

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// agentStageMaxAge là tuổi tối đa của một Status còn được tính vào chặng
// Agent (LLD 9.1 mục 5.2): quá 90 giây kể từ giờ Agent Management nhận thì
// bản cài ra khỏi tổng của nhóm và được đếm ở
// edr_agent_status_stale_installations (Đã chốt, người dùng, 20/12/2026).
// Event Search không áp ngưỡng này lần nữa trên giờ nhận: nó chỉ xét tuổi
// của lượt scrape, nên hai tầng không lệch nhau theo thời điểm đọc.
const agentStageMaxAge = 90 * time.Second

// agentStageQueryTimeout giới hạn câu đọc của một lần scrape, ngắn hơn
// scrape_timeout 5 giây của Prometheus để /metrics vẫn trả các số đo khác.
const agentStageQueryTimeout = 3 * time.Second

// Mô tả bốn gauge chặng Agent, nhãn group_id là nhóm hiện tại của Agent.
var (
	agentStagePendingDesc = prometheus.NewDesc("edr_agent_status_pending_records",
		"Records waiting at agents of the group, summed over the latest fresh Status of each current installation.",
		[]string{"group_id"}, nil)
	agentStageBytesDesc = prometheus.NewDesc("edr_agent_status_pending_payload_bytes",
		"Batch payload bytes of those waiting records, summed over the group.",
		[]string{"group_id"}, nil)
	agentStageOldestDesc = prometheus.NewDesc("edr_agent_status_oldest_pending_age_seconds",
		"Age of the oldest waiting record in the group, as measured by the agent when it built the Status.",
		[]string{"group_id"}, nil)
	agentStageReceivedDesc = prometheus.NewDesc("edr_agent_status_received_timestamp_seconds",
		"Unix time Agent Management received the oldest Status counted for the group; the age of the group's figures starts here.",
		[]string{"group_id"}, nil)
	agentStageStaleDesc = prometheus.NewDesc("edr_agent_status_stale_installations",
		"Current installations of the group whose latest queue-measuring Status is older than 90 seconds, left out of the group's totals.",
		[]string{"group_id"}, nil)
	agentStageFutureDesc = prometheus.NewDesc("edr_agent_status_future_receipts",
		"Statuses left out of the last scrape because their receipt time is beyond the clock skew allowance.",
		nil, nil)
)

// AgentStageCollector xuất số đo chặng Agent của tình trạng thu thập (LLD
// 9.1 mục 5.2) từ Status mới nhất mỗi bản cài (bảng agent_status_report).
// Mỗi lần Prometheus scrape, nó đọc PostgreSQL một lần và gộp theo nhóm.
// Event Search đọc các gauge này qua Prometheus và lọc theo nhóm của người
// xem; Agent Management không biết ai xem.
type AgentStageCollector struct {
	// db: PostgreSQL của Agent Management (vai trò runtime, quyền SELECT).
	db *sql.DB
	// now: đồng hồ của Agent Management (time.Now khi chạy thật); tuổi của
	// Status tính từ received_at tới now, không từ giờ scrape của Prometheus.
	now func() time.Time
	// log: ghi lỗi đọc database; lần scrape lỗi không xuất gauge nhóm nào.
	log *slog.Logger
}

// NewAgentStageCollector tạo bộ thu thập chặng Agent. Run đăng ký nó vào
// registry của tiến trình (cổng quản trị /metrics).
//
// Tham số:
//   - db:  PostgreSQL của Agent Management.
//   - now: đồng hồ tiêm vào (CODING_STANDARDS); test đặt giờ quanh mốc 90 giây.
//   - log: logger của tiến trình.
//
// Trả bộ thu thập; không lỗi.
func NewAgentStageCollector(db *sql.DB, now func() time.Time, log *slog.Logger) *AgentStageCollector {
	return &AgentStageCollector{db: db, now: now, log: log}
}

// Describe hiện thực prometheus.Collector: khai đủ sáu mô tả để registry
// kiểm trùng tên với metric khác lúc đăng ký.
func (c *AgentStageCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- agentStagePendingDesc
	ch <- agentStageBytesDesc
	ch <- agentStageOldestDesc
	ch <- agentStageReceivedDesc
	ch <- agentStageStaleDesc
	ch <- agentStageFutureDesc
}

// Collect hiện thực prometheus.Collector: gộp theo nhóm hiện tại các Status
// có đo hàng đợi, của bản cài còn active hay lost, nhận trong agentStageMaxAge
// tính tới now. received_at do PostgreSQL ghi (clock_timestamp()), now là
// đồng hồ tiến trình, nên cả hai phía có dung sai maxObservationSkew
// (CODING_STANDARDS "Thời gian giữa nhiều máy"): Status cũ tới 90 + 5 giây
// vẫn tính; giờ nhận ở tương lai trong 5 giây được kẹp về now, quá dung sai
// thì bị bỏ và đếm vào edr_agent_status_future_receipts. Status cũ hơn cận
// dưới ra khỏi tổng và được đếm theo nhóm ở
// edr_agent_status_stale_installations. Nhóm chỉ còn bản cài bị bỏ thì chỉ
// có gauge đếm đó, Event Search hiện "Chưa có số liệu" kèm số bản cài bị bỏ.
//
// Lỗi đọc database chỉ ghi log: không xuất gauge nhóm nào, các số đo khác
// của /metrics vẫn trả, Event Search thấy chặng Agent thiếu số liệu.
//
// Tham số:
//   - ch: kênh registry nhận số đo.
func (c *AgentStageCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), agentStageQueryTimeout)
	defer cancel()
	now := c.now()
	// $1: Status nhận trước mốc này đã quá 90 giây cộng dung sai, ra khỏi
	// tổng và được đếm là bản cài bị bỏ. $2: giờ nhận sau mốc này vượt dung
	// sai lệch đồng hồ. $3: now, giá trị kẹp giờ nhận tương lai.
	// Cộng bằng numeric trong SQL rồi đọc ra float64: tổng nhiều Agent không
	// tràn bigint, và gauge vốn là float64.
	rows, err := c.db.QueryContext(ctx, `
		SELECT a.group_id::text,
		       count(*) FILTER (WHERE r.received_at > $2),
		       count(*) FILTER (WHERE r.received_at < $1),
		       sum(r.pending_records) FILTER (WHERE r.received_at BETWEEN $1 AND $2),
		       sum(r.pending_payload_bytes) FILTER (WHERE r.received_at BETWEEN $1 AND $2),
		       max(r.oldest_pending_age_ms) FILTER (WHERE r.received_at BETWEEN $1 AND $2),
		       min(LEAST(r.received_at, $3)) FILTER (WHERE r.received_at BETWEEN $1 AND $2)
		  FROM agent_status_report r JOIN agent a USING (agent_id)
		 WHERE a.lifecycle IN ('active', 'lost')
		   AND r.pending_records IS NOT NULL
		 GROUP BY a.group_id`,
		now.Add(-agentStageMaxAge-maxObservationSkew), now.Add(maxObservationSkew), now)
	if err != nil {
		c.log.Warn("đọc Status cho chặng Agent", "err", err)
		return
	}
	defer func() { _ = rows.Close() }()
	var (
		future  float64             // Status bỏ vì giờ nhận vượt dung sai, mọi nhóm.
		metrics []prometheus.Metric // Gom hết rồi mới gửi: lỗi giữa chừng không để lại nửa số nhóm.
	)
	for rows.Next() {
		var (
			group                 string
			skipped               int64           // Status có giờ nhận ở tương lai quá dung sai.
			stale                 int64           // Bản cài có Status quá cận dưới, bị bỏ khỏi tổng.
			pending, bytes, ageMs sql.NullFloat64 // NULL khi nhóm không còn Status nào trong cửa sổ.
			received              sql.NullTime
		)
		if err := rows.Scan(&group, &skipped, &stale, &pending, &bytes, &ageMs, &received); err != nil {
			c.log.Warn("đọc Status cho chặng Agent", "err", err)
			return
		}
		future += float64(skipped)
		// Mỗi nhóm có bản cài đã đo hàng đợi đều có gauge này, kể cả 0, để
		// Console phân biệt "không bản cài nào bị bỏ" với "chưa có số".
		metrics = append(metrics,
			prometheus.MustNewConstMetric(agentStageStaleDesc, prometheus.GaugeValue, float64(stale), group))
		if !received.Valid {
			continue // Không còn Status nào trong cửa sổ: chỉ có số bản cài bị bỏ.
		}
		metrics = append(metrics,
			prometheus.MustNewConstMetric(agentStagePendingDesc, prometheus.GaugeValue, pending.Float64, group),
			prometheus.MustNewConstMetric(agentStageBytesDesc, prometheus.GaugeValue, bytes.Float64, group),
			prometheus.MustNewConstMetric(agentStageOldestDesc, prometheus.GaugeValue, ageMs.Float64/1000, group),
			prometheus.MustNewConstMetric(agentStageReceivedDesc, prometheus.GaugeValue,
				float64(received.Time.UnixMilli())/1000, group))
	}
	if err := rows.Err(); err != nil {
		c.log.Warn("đọc Status cho chặng Agent", "err", err)
		return
	}
	for _, metric := range metrics {
		ch <- metric
	}
	ch <- prometheus.MustNewConstMetric(agentStageFutureDesc, prometheus.GaugeValue, future)
}
