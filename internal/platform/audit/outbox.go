package audit

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
)

const (
	outboxBatch          = 100              // Số dòng tối đa một giao dịch lấy và gửi.
	outboxIdle           = time.Second      // Chờ bao lâu khi hàng chờ đã hết.
	outboxMaxRetry       = 30 * time.Second // Trần của khoảng chờ giữa hai lần thử khi lỗi, bắt đầu từ 1 giây.
	outboxProduceTimeout = 10 * time.Second // Hạn chờ broker xác nhận một lô.
	outboxAttemptTimeout = 30 * time.Second // Hạn của cả giao dịch; dài hơn hạn gửi để còn xoá dòng đã xác nhận.
	outboxScrapeTimeout  = 2 * time.Second  // Hạn đọc số đo, ngắn hơn scrape_timeout của Prometheus lab.
	outboxMarkEvery      = 10 * time.Second // Khoảng cách giữa hai mốc đầy đủ (06.23 mục 8.5).
)

// Sender chuyển hàng chờ audit_outbox của một service lên topic audit (06.23
// mục 8.4): gửi theo thứ tự xếp hàng, xoá dòng broker đã xác nhận. Gửi rồi mà
// chưa xoá được thì lần sau gửi lại cùng ID, kho gom bỏ bản trùng. Vòng chạy nền
// còn báo mốc đầy đủ của service (mục 8.5).
type Sender struct {
	db         *sql.DB                                     // Role runtime: đọc, khoá và xoá audit_outbox.
	producer   *kgo.Client                                 // Producer của service, chờ mọi bản sao xác nhận.
	build      func(id uuid.UUID, body []byte) *kgo.Record // Dựng bản tin theo hợp đồng; platform không import contract.
	mark       MarkBuilder                                 // Dựng bản tin mốc đầy đủ; nil là không báo mốc.
	log        *slog.Logger                                // Log vận hành. Không bao giờ nhận thân bản tin.
	unsendable prometheus.Counter                          // Dòng broker không bao giờ nhận.
	skipped    []string                                    // ID các dòng đó, bỏ khỏi câu lấy lô tới khi khởi động lại.
}

// MarkBuilder dựng bản tin mốc đầy đủ từ giờ tính mốc asOf và mốc completeUntil,
// đều theo đồng hồ database.
type MarkBuilder = func(asOf, completeUntil time.Time) (*kgo.Record, error)

// NewSender dựng vòng gửi và đăng ký hai số đo edr_audit_outbox_oldest_seconds
// và edr_audit_outbox_unsendable_total.
//
// Tham số:
//   - db:       pool role runtime của service.
//   - producer: client Kafka đặt RequiredAcks(AllISRAcks) và
//     AllowIdempotentProduceCancellation, để dừng được khi broker treo.
//   - build:    auditcontract.NewRecord.
//   - mark:     auditcontract.NewWatermark(tên service); nil cho tiến trình không
//     chạy nền (edr-dlq).
//   - log:      log vận hành của service.
//   - metrics:  registry của tiến trình.
//
// Trả lỗi khi một số đo đã đăng ký.
func NewSender(db *sql.DB, producer *kgo.Client, build func(uuid.UUID, []byte) *kgo.Record, mark MarkBuilder,
	log *slog.Logger, metrics prometheus.Registerer) (*Sender, error) {
	s := &Sender{
		db: db, producer: producer, build: build, mark: mark, log: log,
		unsendable: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "edr_audit_outbox_unsendable_total",
			Help: "Số dòng kiểm toán chờ gửi mà broker không nhận được.",
		}),
		skipped: []string{}, // Khác nil: nil thành NULL trong SQL và "<> ALL(NULL)" không chọn dòng nào.
	}
	age := &outboxAge{db: db, log: log, desc: prometheus.NewDesc("edr_audit_outbox_oldest_seconds",
		"Tuổi của dòng kiểm toán chờ gửi cũ nhất theo đồng hồ PostgreSQL; 0 khi hàng chờ trống.", nil, nil)}
	for _, collector := range []prometheus.Collector{s.unsendable, age} {
		if err := metrics.Register(collector); err != nil {
			return nil, fmt.Errorf("đăng ký số đo hàng chờ kiểm toán: %w", err)
		}
	}
	return s, nil
}

// Run gửi tới khi ctx bị huỷ, và cứ 10 giây báo một mốc đầy đủ. Lỗi tạm thời
// của broker hay database thử lại không giới hạn, thưa dần từ 1 tới 30 giây: bỏ
// một dòng là mất bản sao (ngoại lệ đã chốt ở CODING_STANDARDS.md, "Thử lại có
// giới hạn"). Dừng ngay khi ctx bị huỷ, kể cả đang chờ broker; dòng chưa xoá ở
// lại cho lần chạy sau.
func (s *Sender) Run(ctx context.Context) {
	var retry time.Duration // 0 khi lần trước không lỗi.
	var marked time.Time    // Lúc gửi mốc gần nhất; zero để gửi ngay lần đầu.
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, outboxAttemptTimeout)
		taken, err := s.send(attempt)
		// Mốc tính sau khi lô đã commit, trên cùng goroutine: mọi dòng đã rời hàng
		// chờ đứng trước bản tin mốc trên partition duy nhất của topic. Lô lỗi thì
		// không gửi mốc; im quá lâu làm trang hiện đang trễ, đúng với thực tế.
		if err == nil && s.mark != nil && time.Since(marked) >= outboxMarkEvery {
			if err = s.sendMark(attempt); err == nil {
				marked = time.Now()
			}
		}
		cancel()
		pause := outboxIdle
		switch {
		case err != nil:
			retry = min(max(2*retry, time.Second), outboxMaxRetry)
			pause = retry
			if ctx.Err() == nil {
				s.log.WarnContext(ctx, "chưa gửi xong bản sao kiểm toán hoặc mốc đầy đủ, sẽ thử lại", "retry_in", pause.String(), "err", err)
			}
		case taken == outboxBatch: // Còn dòng chờ: đi tiếp ngay.
			retry = 0
			continue
		default:
			retry = 0
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
	}
}

// sendMark tính mốc đầy đủ và gửi nó (06.23 mục 8.5): mọi dòng xếp hàng trước
// mốc đã rời hàng chờ. Mốc là giờ sớm nhất trong ba: bây giờ, lúc bắt đầu của
// giao dịch ghi còn mở lâu nhất, và lúc xếp hàng của dòng chờ cũ nhất. Cả ba là
// đồng hồ database.
//
// Ba câu chạy riêng theo đúng thứ tự này, mỗi câu một snapshot. Gộp làm một thì
// giao dịch commit giữa lúc chụp snapshot và lúc đọc pg_stat_activity không nằm
// trong kết quả nào, và mốc vượt qua dòng chưa gửi của nó. Đọc giao dịch mở
// trước thì giao dịch đã đóng ở câu đó đã commit, nên câu đọc hàng chờ thấy dòng.
//
// Trả lỗi khi đọc database, dựng bản tin hoặc broker không xác nhận.
func (s *Sender) sendMark(ctx context.Context) error {
	var asOf time.Time
	if err := s.db.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&asOf); err != nil {
		return fmt.Errorf("đọc giờ tính mốc đầy đủ: %w", err)
	}
	var open, queued sql.NullTime // NULL khi không có giao dịch mở, hàng chờ trống.
	// Role runtime chỉ thấy xact_start của kết nối cùng role; không tính chính
	// kết nối đang hỏi.
	if err := s.db.QueryRowContext(ctx, `
		SELECT min(xact_start) FROM pg_stat_activity
		WHERE datname = current_database() AND backend_xid IS NOT NULL AND pid <> pg_backend_pid()`).Scan(&open); err != nil {
		return fmt.Errorf("đọc giao dịch ghi còn mở: %w", err)
	}
	if err := s.db.QueryRowContext(ctx, `SELECT min(queued_at) FROM audit_outbox`).Scan(&queued); err != nil {
		return fmt.Errorf("đọc dòng kiểm toán chờ cũ nhất: %w", err)
	}
	complete := asOf
	for _, bound := range []sql.NullTime{open, queued} {
		if bound.Valid && bound.Time.Before(complete) {
			complete = bound.Time
		}
	}
	record, err := s.mark(asOf, complete)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, outboxProduceTimeout)
	defer cancel()
	if err := s.producer.ProduceSync(ctx, record).FirstErr(); err != nil {
		return fmt.Errorf("gửi mốc đầy đủ: %w", err)
	}
	return nil
}

// Flush gửi hàng chờ một lượt rồi trả, cho tiến trình không chạy nền (edr-dlq,
// 06.23 mục 8.4): gửi từng lô tới khi hết dòng, gặp lô lỗi hoặc ctx hết hạn.
//
// Tham số:
//   - ctx: hạn của cả lượt gửi; mỗi lô còn có hạn riêng như Run.
//
// Trả số dòng còn trong hàng chờ, gồm cả dòng quá cỡ, và lỗi của lô đã dừng
// lượt gửi. Số là -1 khi không đếm được, kèm lỗi của câu đếm.
func (s *Sender) Flush(ctx context.Context) (int, error) {
	var sendErr error
	for {
		attempt, cancel := context.WithTimeout(ctx, outboxAttemptTimeout)
		taken, err := s.send(attempt)
		cancel()
		if err != nil || taken < outboxBatch { // Lô thiếu nghĩa là hàng chờ đã hết.
			sendErr = err
			break
		}
	}
	// Đếm cả khi ctx đã hết hạn: số dòng còn lại là điều người vận hành cần biết.
	countCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), outboxScrapeTimeout)
	defer cancel()
	var pending int
	if err := s.db.QueryRowContext(countCtx, `SELECT count(*) FROM audit_outbox`).Scan(&pending); err != nil {
		return -1, errors.Join(sendErr, fmt.Errorf("đếm hàng chờ kiểm toán: %w", err))
	}
	return pending, sendErr
}

// pendingCopy là một dòng audit_outbox đang được khoá.
type pendingCopy struct {
	id   uuid.UUID // Key bản tin và khoá xoá.
	body []byte    // Thân bản tin, gửi nguyên byte.
}

// send lấy một lô dòng cũ nhất, gửi và xoá những dòng broker đã xác nhận trong
// một giao dịch. SKIP LOCKED để hai bản của service không gửi cùng một dòng.
//
// Trả số dòng đã lấy, và lỗi khi có dòng chưa gửi được vì lý do tạm thời.
func (s *Sender) send(ctx context.Context) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("mở giao dịch gửi kiểm toán: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	batch, err := s.lockBatch(ctx, tx)
	if err != nil || len(batch) == 0 {
		return 0, err
	}
	sent, sendErr := s.publish(ctx, batch)
	if len(sent) > 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM audit_outbox WHERE audit_id = ANY($1::uuid[])`, sent); err != nil {
			return len(batch), fmt.Errorf("xoá dòng kiểm toán đã gửi: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return len(batch), fmt.Errorf("commit dòng kiểm toán đã gửi: %w", err)
		}
	}
	return len(batch), sendErr
}

// lockBatch đọc và khoá tối đa outboxBatch dòng cũ nhất, trừ dòng đã biết là
// không gửi được.
func (s *Sender) lockBatch(ctx context.Context, tx *sql.Tx) ([]pendingCopy, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT audit_id, record FROM audit_outbox WHERE audit_id <> ALL($1::uuid[])
		ORDER BY queued_at, audit_id LIMIT $2 FOR UPDATE SKIP LOCKED`, s.skipped, outboxBatch)
	if err != nil {
		return nil, fmt.Errorf("lấy dòng kiểm toán chờ gửi: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var batch []pendingCopy
	for rows.Next() {
		var next pendingCopy
		if err := rows.Scan(&next.id, &next.body); err != nil {
			return nil, fmt.Errorf("đọc dòng kiểm toán chờ gửi: %w", err)
		}
		batch = append(batch, next)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt hàng chờ kiểm toán: %w", err)
	}
	return batch, nil
}

// publish gửi batch và chờ broker. Trả ID các dòng đã được xác nhận, và lỗi
// tạm thời cuối cùng nếu có. Dòng quá cỡ được ghi vào skipped và đếm.
func (s *Sender) publish(ctx context.Context, batch []pendingCopy) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, outboxProduceTimeout)
	defer cancel()
	records := make([]*kgo.Record, len(batch))
	rowOf := make(map[*kgo.Record]pendingCopy, len(batch)) // Kết quả về theo thứ tự hoàn thành, không theo thứ tự gửi.
	for i, row := range batch {
		records[i] = s.build(row.id, row.body)
		rowOf[records[i]] = row
	}
	var (
		sent   []string
		failed error
	)
	for _, result := range s.producer.ProduceSync(ctx, records...) {
		row, err := rowOf[result.Record], result.Err
		if errors.Is(err, kerr.MessageTooLarge) {
			// Broker từ chối cả lô có chứa phần quá cỡ, nên gửi lại một mình để
			// biết đúng dòng nào quá cỡ.
			err = s.producer.ProduceSync(ctx, s.build(row.id, row.body)).FirstErr()
		}
		switch {
		case err == nil:
			sent = append(sent, row.id.String())
		case errors.Is(err, kerr.MessageTooLarge):
			s.skipped = append(s.skipped, row.id.String())
			s.unsendable.Inc()
			s.log.ErrorContext(ctx, "bản ghi kiểm toán quá cỡ, giữ trong hàng chờ", "audit_id", row.id, "bytes", len(row.body))
		default:
			failed = fmt.Errorf("gửi bản sao kiểm toán: %w", err)
		}
	}
	return sent, failed
}

// outboxAge đọc tuổi dòng chờ cũ nhất mỗi lần Prometheus scrape. Cả hai mốc là
// đồng hồ của database, không trừ chéo với đồng hồ tiến trình.
type outboxAge struct {
	db   *sql.DB
	log  *slog.Logger
	desc *prometheus.Desc // edr_audit_outbox_oldest_seconds.
}

// Describe gửi mô tả số đo cho registry.
func (c *outboxAge) Describe(ch chan<- *prometheus.Desc) { ch <- c.desc }

// Collect không gửi số đo nào khi đọc lỗi, để cảnh báo dựa trên absent() thấy
// mất số đo thay vì đọc nhầm số 0.
func (c *outboxAge) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), outboxScrapeTimeout)
	defer cancel()
	var seconds float64
	if err := c.db.QueryRowContext(ctx, `
		SELECT coalesce(extract(epoch FROM clock_timestamp() - min(queued_at)), 0)::float8 FROM audit_outbox`).
		Scan(&seconds); err != nil {
		c.log.WarnContext(ctx, "không đọc được tuổi hàng chờ kiểm toán", "err", err)
		return
	}
	ch <- prometheus.MustNewConstMetric(c.desc, prometheus.GaugeValue, seconds)
}
