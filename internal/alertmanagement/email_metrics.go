package alertmanagement

import (
	"context"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
)

// Giá trị nhãn result của edr_alert_email_matches_total: điều xảy ra với một dòng khớp.
const (
	matchQueued   = "queued"   // Xếp vào hàng chờ giao.
	matchTooOld   = "too_old"  // Bản tin cũ quá 24 giờ: chỉ để ghi lịch sử, không gửi (Q35).
	matchRejected = "rejected" // Integration Service từ chối hẳn (06.19 mục 21.1).
	matchExpired  = "expired"  // Chờ giao quá 7 ngày.
)

// Giá trị nhãn kind của edr_alert_email_refused_total.
const (
	refusedRule   = "rule"   // Ảnh một quy tắc.
	refusedUpdate = "update" // Một đổi mức hay cờ đóng.
	refusedNotice = "notice" // Một thư báo nhóm không còn.
)

// emailMetrics là các số đo đếm của phần email (06.19 mục 25). Hai số đo mức (số đang chờ) nằm ở emailCollector vì
// chúng đọc từ database. Mọi chuỗi có sẵn giá trị 0 để cảnh báo "tăng trong 5 phút" thấy được lần tăng đầu.
type emailMetrics struct {
	// matches đếm dòng khớp theo result (các hằng match…). Cảnh báo: rejected hay expired khác 0.
	matches *prometheus.CounterVec
	// refused đếm lời giao bên gửi từ chối khi một quy tắc, cập nhật hay thư báo đi một mình (nhãn kind). Cảnh báo
	// bị từ chối đã đếm ở matches. Cảnh báo: khác 0 — phần đó không tới được bên gửi.
	refused *prometheus.CounterVec
	// evalFailures đếm lần xét quy tắc bị lỗi riêng của một bản tin hay một dòng xét lại; cảnh báo vẫn được lưu.
	// Cảnh báo: increase(edr_alert_email_eval_failures_total[5m]) > 0
	evalFailures prometheus.Counter
	// evalDropped đếm lần bỏ hẳn phần email của một cảnh báo vì không ghi được cả dòng xét lại, hoặc dòng xét lại
	// lỗi quá 24 giờ. Cảnh báo: khác 0 — có email không bao giờ đi.
	evalDropped prometheus.Counter
	// recheckExpired đếm dòng xét lại bị xoá sau 24 giờ mà chưa được cây nhóm mới hơn phủ.
	// Cảnh báo: khác 0 khi Agent Management không dừng.
	recheckExpired prometheus.Counter
}

// newEmailMetrics tạo các số đo đếm và đăng ký vào reg. Panic khi trùng tên, vì đó là lỗi lập trình.
func newEmailMetrics(reg prometheus.Registerer) *emailMetrics {
	m := &emailMetrics{
		matches: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_alert_email_matches_total",
			Help: "Number of email rule matches, by what happened to them.",
		}, []string{"result"}),
		refused: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_alert_email_refused_total",
			Help: "Number of times the Integration Service refused a rule, update or notice sent on its own.",
		}, []string{"kind"}),
		evalFailures: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "edr_alert_email_eval_failures_total",
			Help: "Number of failed email rule evaluations; the alert itself was stored.",
		}),
		evalDropped: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "edr_alert_email_eval_dropped_total",
			Help: "Number of alerts whose email evaluation was given up.",
		}),
		recheckExpired: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "edr_alert_email_recheck_expired_total",
			Help: "Number of email recheck rows removed after 24 hours without a newer group tree.",
		}),
	}
	for _, result := range []string{matchQueued, matchTooOld, matchRejected, matchExpired} {
		m.matches.WithLabelValues(result)
	}
	for _, kind := range []string{refusedRule, refusedUpdate, refusedNotice} {
		m.refused.WithLabelValues(kind)
	}
	reg.MustRegister(m.matches, m.refused, m.evalFailures, m.evalDropped, m.recheckExpired)
	return m
}

// emailCollector xuất bốn số đo mức của phần email. Đọc database mỗi lần scrape, nên đúng cả sau khi khởi động
// lại và không cần bản nào đang giữ khoá giao.
type emailCollector struct {
	store   *Store           // Nơi đếm.
	log     *slog.Logger     // Báo lỗi đọc.
	pending *prometheus.Desc // Số dòng khớp chờ giao.
	oldest  *prometheus.Desc // Tuổi (giây) của dòng chờ lâu nhất, tính từ queued_at. Cảnh báo: trên 60.
	recheck *prometheus.Desc // Số cảnh báo chờ xét lại. Cảnh báo: tăng liên tục.
	// groupAge: tuổi (giây) của bản chép cây nhóm. Chưa chép lần nào thì không xuất. Cảnh báo: trên 60.
	groupAge *prometheus.Desc
}

// newEmailCollector dựng collector đọc bằng store và báo lỗi qua log. Run đăng ký nó vào registry của tiến trình.
func newEmailCollector(store *Store, log *slog.Logger) *emailCollector {
	return &emailCollector{
		store: store, log: log,
		pending: prometheus.NewDesc("edr_alert_email_pending", "Number of email matches waiting to be handed over.", nil, nil),
		oldest: prometheus.NewDesc("edr_alert_email_oldest_pending_seconds",
			"Age of the email match that has waited longest to be handed over.", nil, nil),
		recheck: prometheus.NewDesc("edr_alert_email_recheck_waiting", "Number of alerts waiting for email rules to be checked again.", nil, nil),
		groupAge: prometheus.NewDesc("edr_alert_group_sync_age_seconds",
			"Time since the group tree was last copied from Agent Management.", nil, nil),
	}
}

// Describe gửi mô tả số đo cho registry.
func (c *emailCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.pending
	ch <- c.oldest
	ch <- c.recheck
	ch <- c.groupAge
}

// Collect đọc hàng chờ. Không đọc được thì không gửi số nào: gửi 0 sẽ tắt nhầm cảnh báo đang bật.
func (c *emailCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), rejectsScrapeTimeout)
	defer cancel()
	backlog, err := c.store.emailBacklog(ctx)
	if err != nil {
		c.log.WarnContext(ctx, "không đọc được hàng chờ email", "err", err)
		return
	}
	ch <- prometheus.MustNewConstMetric(c.pending, prometheus.GaugeValue, float64(backlog.pending))
	ch <- prometheus.MustNewConstMetric(c.oldest, prometheus.GaugeValue, backlog.oldestSeconds)
	ch <- prometheus.MustNewConstMetric(c.recheck, prometheus.GaugeValue, float64(backlog.recheck))
	if backlog.groupSyncedAt.Valid {
		age := max(c.store.now().Sub(backlog.groupSyncedAt.Time), 0) // Đồng hồ bị chỉnh lùi không ra tuổi âm.
		ch <- prometheus.MustNewConstMetric(c.groupAge, prometheus.GaugeValue, age.Seconds())
	}
}
