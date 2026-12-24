package identityaccess

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/auditcontract"
)

const (
	auditPollRecords    = 100              // Số bản ghi tối đa mỗi lần lấy.
	auditFirstRetry     = time.Second      // Lần chờ đầu khi PostgreSQL lỗi, sau đó nhân đôi.
	auditMaxRetry       = 30 * time.Second // Trần của mỗi lần chờ.
	auditAttemptTimeout = 30 * time.Second // Hạn một lần ghi; kết nối treo cũng được tính là lỗi và thử lại.

	// codeDatabaseRejected: bản tin đúng khuôn nhưng PostgreSQL không nhận dữ
	// liệu (SQLSTATE lớp 22 hay 23).
	codeDatabaseRejected = "DATABASE_REJECTED"
)

// AuditIntakeOptions là cấu hình bên đọc topic audit.
type AuditIntakeOptions struct {
	Brokers      []string              // Địa chỉ Redpanda, dạng "host:port".
	Topic        string                // Thường là auditcontract.Topic.
	Group        string                // Thường là auditcontract.ArchiveGroup; tên cố định để khởi động lại đọc tiếp.
	Kafka        []kgo.Opt             // TLS và danh tính SCRAM của service.
	LeaveTimeout time.Duration         // Hạn báo offset và rời group lúc dừng, suy từ EDR_SHUTDOWN_TIMEOUT.
	Log          *slog.Logger          // Log vận hành. Không bao giờ nhận nội dung bản tin.
	Metrics      prometheus.Registerer // Nơi đăng ký số đo của việc nhận bản tin.
	Now          func() time.Time      // Đồng hồ ghi giờ nhận mốc; cùng đồng hồ với trang, để xét nơi đang trễ.
}

// AuditIntake đọc topic audit, thêm từng bản sao vào kho gom (06.23 mục 8.6) và
// giữ mốc đầy đủ mới nhất của từng nơi gửi (mục 8.5).
// Offset chỉ được báo sau khi PostgreSQL đã commit, nên không bản ghi nào mất;
// đọc lại thì khoá chính của kho gom bỏ bản trùng.
type AuditIntake struct {
	db       *sql.DB          // Role runtime: thêm vào audit_archive, audit_archive_reject; thay mốc ở audit_source.
	now      func() time.Time // Ghi giờ nhận mốc.
	opts     []kgo.Opt        // Cấu hình Kafka đã kiểm, dùng lại mỗi lần vào group.
	leave    time.Duration    // Hạn rời group lúc dừng.
	log      *slog.Logger
	stored   prometheus.Counter // Bản tin đã nằm trong kho gom.
	rejected prometheus.Counter // Bản tin vào audit_archive_reject.
	retries  prometheus.Counter // Lần ghi lỗi phải thử lại.
}

// NewAuditIntake dựng bên đọc, chưa kết nối.
//
// Tham số:
//   - db:   pool role runtime của Identity & Access.
//   - opts: địa chỉ, danh tính, hạn dừng, log và metric.
//
// Trả lỗi khi thiếu broker, topic, group, hạn dừng hay đồng hồ, tuỳ chọn Kafka mâu
// thuẫn, hoặc một số đo đã đăng ký, để cấu hình sai lộ ra lúc khởi động.
func NewAuditIntake(db *sql.DB, opts AuditIntakeOptions) (*AuditIntake, error) {
	if len(opts.Brokers) == 0 || opts.Topic == "" || opts.Group == "" || opts.LeaveTimeout <= 0 || opts.Now == nil {
		return nil, errors.New("cấu hình đọc kiểm toán thiếu broker, topic, group, hạn dừng hoặc đồng hồ")
	}
	a := &AuditIntake{
		db: db, now: opts.Now, leave: opts.LeaveTimeout, log: opts.Log,
		stored: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "edr_audit_archive_records_total",
			Help: "Số bản tin topic audit đã nằm trong kho gom, kể cả bản gửi lại.",
		}),
		rejected: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "edr_audit_archive_rejected_total",
			Help: "Số bản tin topic audit kho gom không ghi được.",
		}),
		retries: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "edr_audit_archive_retries_total",
			Help: "Số lần ghi kho gom lỗi phải thử lại.",
		}),
	}
	a.opts = append([]kgo.Opt{
		kgo.SeedBrokers(opts.Brokers...),
		kgo.ConsumeTopics(opts.Topic),
		kgo.ConsumerGroup(opts.Group), // Mỗi partition chỉ một bản của service xử lý.
		kgo.AutoCommitMarks(),         // Chỉ báo offset của bản ghi đã commit xuống PostgreSQL.
		kgo.BlockRebalanceOnPoll(),    // Không giao lại partition khi đang ghi dở một lượt.
		// Group chưa có offset, hoặc offset đã hết hạn giữ: đọc từ bản ghi cũ
		// nhất còn lại. Đọc thừa vô hại, đọc thiếu là mất bản ghi.
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	}, opts.Kafka...)
	if err := kgo.ValidateOpts(a.opts...); err != nil {
		return nil, fmt.Errorf("cấu hình đọc kiểm toán: %w", err)
	}
	for _, counter := range []prometheus.Counter{a.stored, a.rejected, a.retries} {
		if err := opts.Metrics.Register(counter); err != nil {
			return nil, fmt.Errorf("đăng ký số đo kho gom kiểm toán: %w", err)
		}
	}
	return a, nil
}

// Run đọc topic tới khi ctx bị huỷ. Bản ghi đang ghi dở lúc đó không được báo
// offset, nên lần chạy sau đọc lại. Không đưa vào /readyz: đăng nhập và kiểm
// phiên vẫn phải phục vụ khi việc gom kiểm toán bị kẹt.
func (a *AuditIntake) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := a.consume(ctx); err != nil && ctx.Err() == nil {
			a.log.WarnContext(ctx, "vào lại group đọc kiểm toán", "err", err)
		}
		_ = pauseFor(ctx, auditFirstRetry) // Lỗi duy nhất là ctx bị huỷ, điều kiện vòng lặp đã kiểm.
	}
}

// consume vào group một lần rồi đọc tới khi ctx bị huỷ hoặc phải vào lại group.
//
// Trả UNKNOWN_TOPIC_ID khi topic đã bị xoá rồi tạo lại, lỗi của franz-go khi
// không dựng được client, hoặc nil/ctx.Err() khi service dừng.
func (a *AuditIntake) consume(ctx context.Context) error {
	// Đời của client tách khỏi ctx: service dừng thì client còn phải báo nốt
	// offset và rời group, trong hạn a.leave.
	life, cut := context.WithCancel(context.Background())
	defer cut()
	client, err := kgo.NewClient(append(slices.Clone(a.opts), kgo.WithContext(life))...)
	if err != nil {
		return fmt.Errorf("dựng client Kafka: %w", err)
	}
	defer func() {
		client.AllowRebalance() // Rời group cũng là một lần chia lại; không cho phép thì Close chờ mãi.
		// Close không có hạn: broker treo thì chỉ huỷ context của client mới làm
		// các yêu cầu đang chờ trả lỗi.
		timer := time.AfterFunc(a.leave, cut)
		defer timer.Stop()
		client.Close() // Báo offset đã đánh dấu rồi rời group.
	}()
	for {
		fetches := client.PollRecords(ctx, auditPollRecords)
		if ctx.Err() != nil {
			return nil
		}
		var recreated error // Khác nil khi phải vào lại group bằng client mới.
		for _, fetchErr := range fetches.Errors() {
			if errors.Is(fetchErr.Err, kerr.UnknownTopicID) {
				// franz-go giữ ID cũ của topic suốt đời client.
				recreated = fmt.Errorf("topic %s bị tạo lại: %w", fetchErr.Topic, fetchErr.Err)
				continue
			}
			a.log.WarnContext(ctx, "đọc topic kiểm toán", "topic", fetchErr.Topic, "partition", fetchErr.Partition, "err", fetchErr.Err)
		}
		for message := range fetches.RecordsAll() {
			if err := a.handle(ctx, message); err != nil {
				return err
			}
			client.MarkCommitRecords(message)
		}
		if recreated != nil {
			return recreated
		}
		client.AllowRebalance() // Xong cả lượt: cho phép chia lại partition.
		if len(fetches.Errors()) != 0 && fetches.NumRecords() == 0 {
			// Lỗi như thiếu quyền trả về ngay; nghỉ để không ghi log liên tục.
			_ = pauseFor(ctx, auditFirstRetry) // ctx bị huỷ thì vòng sau trả về ngay.
		}
	}
}

// handle đưa một bản tin vào kho gom hoặc thay mốc đầy đủ; bản tin không bao giờ
// vào được thì đưa vào audit_archive_reject. Lỗi tạm thời của PostgreSQL thử lại không giới hạn:
// bỏ qua là mất bản sao (ngoại lệ đã chốt ở CODING_STANDARDS.md, "Thử lại có
// giới hạn"). Chỉ trả lỗi khi ctx bị huỷ.
func (a *AuditIntake) handle(ctx context.Context, message *kgo.Record) error {
	var (
		write func(context.Context) error // Việc ghi của bản tin đúng khuôn.
		err   error
	)
	counted := false // Chỉ bản sao kiểm toán được đếm là đã vào kho gom.
	if auditcontract.Kind(message) == auditcontract.KindWatermark {
		var mark auditcontract.Watermark
		mark, err = auditcontract.DecodeWatermark(message)
		write = func(ctx context.Context) error { return a.mark(ctx, mark) }
	} else {
		var record auditcontract.Record
		record, err = auditcontract.Decode(message) // Loại lạ hay thiếu header cũng bị từ chối ở đây.
		write, counted = func(ctx context.Context) error { return a.archive(ctx, record) }, true
	}
	code := "" // Khác rỗng nghĩa là bản tin phải vào audit_archive_reject.
	if err != nil {
		code = auditcontract.CodeJSON
		if bad, ok := errors.AsType[*auditcontract.RecordError](err); ok {
			code = bad.Code
		}
	}
	for delay := auditFirstRetry; ; delay = min(2*delay, auditMaxRetry) {
		attempt, cancel := context.WithTimeout(ctx, auditAttemptTimeout)
		if code == "" {
			err = write(attempt)
			if pg, ok := errors.AsType[*pgconn.PgError](err); ok &&
				(strings.HasPrefix(pg.Code, "22") || strings.HasPrefix(pg.Code, "23")) {
				// Lớp 22 và 23 là lỗi dữ liệu: thử lại không giúp gì. Chỉ ghi mã,
				// thông điệp của PostgreSQL có thể kèm giá trị trong bản tin.
				a.log.ErrorContext(ctx, "PostgreSQL từ chối bản ghi kiểm toán", "sqlstate", pg.Code, "offset", message.Offset)
				code = codeDatabaseRejected
			}
		}
		if code != "" {
			err = a.reject(attempt, message, code)
		}
		cancel()
		switch {
		case err == nil && code == "":
			if counted {
				a.stored.Inc()
			}
			return nil
		case err == nil:
			a.rejected.Inc()
			a.log.ErrorContext(ctx, "bản tin kiểm toán vào audit_archive_reject", "error_code", code,
				"partition", message.Partition, "offset", message.Offset)
			return nil
		case ctx.Err() != nil:
			return ctx.Err()
		}
		a.retries.Inc()
		a.log.WarnContext(ctx, "chưa ghi được kho gom kiểm toán, sẽ thử lại", "retry_in", delay.String(), "err", err)
		if err := pauseFor(ctx, delay); err != nil {
			return err
		}
	}
}

// archive thêm một bản ghi vào kho gom. ID đã có thì bỏ qua: đó là bản gửi lại.
func (a *AuditIntake) archive(ctx context.Context, r auditcontract.Record) error {
	var details any // NULL khi bản ghi không có bằng chứng riêng.
	if len(r.Details) != 0 {
		details = string(r.Details)
	}
	if _, err := a.db.ExecContext(ctx, `
		INSERT INTO audit_archive (id, occurred_at, service, event_type, actor_type, actor_id, actor_ip, agent_id,
			action, object_type, object_id, outcome, reason_code, operation_reason, request_id, details)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		ON CONFLICT (id) DO NOTHING`,
		r.ID, r.OccurredAt, r.Service, r.EventType, r.ActorType, r.ActorID, r.ActorIP, r.AgentID,
		r.Action, r.ObjectType, r.ObjectID, r.Outcome, r.ReasonCode, r.OperationReason, r.RequestID, details); err != nil {
		return fmt.Errorf("ghi kho gom kiểm toán: %w", err)
	}
	return nil
}

// mark thay mốc đầy đủ của một nơi gửi bằng mốc vừa nhận. Bản tin mốc trong một
// partition tới theo thứ tự, nên đọc lại cả topic kết thúc ở mốc mới nhất.
func (a *AuditIntake) mark(ctx context.Context, m auditcontract.Watermark) error {
	if _, err := a.db.ExecContext(ctx, `
		INSERT INTO audit_source (service, complete_until, as_of, received_at) VALUES ($1, $2, $3, $4)
		ON CONFLICT (service) DO UPDATE
		SET complete_until = EXCLUDED.complete_until, as_of = EXCLUDED.as_of, received_at = EXCLUDED.received_at`,
		m.Service, m.CompleteUntil, m.AsOf, a.now()); err != nil {
		return fmt.Errorf("ghi mốc đầy đủ: %w", err)
	}
	return nil
}

// reject lưu nguyên byte của bản tin cùng mã lý do. Cùng vị trí và cùng thân đã
// có thì không thêm, để đọc lại topic không làm số bản bị từ chối tăng ảo.
func (a *AuditIntake) reject(ctx context.Context, message *kgo.Record, code string) error {
	payload := message.Value
	if payload == nil {
		payload = []byte{} // Cột NOT NULL; bản tin không thân vẫn phải giữ được.
	}
	if _, err := a.db.ExecContext(ctx, `
		INSERT INTO audit_archive_reject (topic, partition, record_offset, error_code, payload)
		SELECT $1, $2, $3, $4, $5 WHERE NOT EXISTS (SELECT FROM audit_archive_reject
			WHERE topic = $1 AND partition = $2 AND record_offset = $3 AND payload = $5)`,
		message.Topic, message.Partition, message.Offset, code, payload); err != nil {
		return fmt.Errorf("ghi bản tin kiểm toán bị từ chối: %w", err)
	}
	return nil
}

// pauseFor chờ d. Trả ctx.Err() khi ctx bị huỷ trước.
func pauseFor(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
