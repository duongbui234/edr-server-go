// Package audit ghi bằng chứng kiểm toán (06.23 mục 4) vào PostgreSQL của service sở hữu nghiệp vụ.
package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/prometheus/client_golang/prometheus"
)

// ErrWrite báo chưa ghi được bằng chứng. Lỗi SQL gốc có thể chứa giá trị hàng.
var ErrWrite = errors.New("không ghi được kiểm toán")

// Event chỉ chứa các cột của bảng kiểm toán. Hành động, loại và lý do lấy từ hằng
// phía server; các ID đến từ dữ liệu đã xác thực hoặc do server cấp.
type Event struct {
	ID              uuid.UUID       // Đặt trước nếu cần dùng lại cùng ID khi phục hồi.
	OccurredAt      time.Time       // Giờ quyết định do server cung cấp, mặc định là giờ ghi.
	EventType       string          // Loại sự kiện đã đăng ký trong service.
	ActorType       string          // user, operator, system, agent hoặc anonymous.
	ActorID         string          // ID đã xác thực, rỗng nếu là anonymous.
	ActorIP         netip.Addr      // IP bên gọi quan sát ở kết nối tin cậy, zero nếu không có.
	AgentID         uuid.UUID       // ID Agent đã xác thực, zero nếu bên gọi không phải Agent.
	Action          string          // Hành động đã đăng ký trong service.
	ObjectType      string          // Loại đối tượng chịu tác động.
	ObjectID        string          // ID nghiệp vụ khi đã xác định được.
	Outcome         string          // success hoặc failure.
	ReasonCode      string          // Mã lỗi cố định, rỗng khi thành công.
	OperationReason string          // Lý do quản trị từ danh sách được phép, rỗng nếu không có.
	Details         json.RawMessage // Bằng chứng theo nghiệp vụ, chỉ khi service có cột details.
	RequestID       uuid.UUID       // Tạo ở biên yêu cầu để nối bằng chứng với cùng một lần gọi.
}

// Recorder gắn tên và kênh báo lỗi của service vào mọi thao tác ghi.
type Recorder struct {
	service string
	log     *slog.Logger
	failed  prometheus.Counter
}

// New tạo một Recorder cho service đã định danh, dùng log và registry metrics của tiến trình.
func New(service string, log *slog.Logger, metrics prometheus.Registerer) *Recorder {
	failed := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "edr_audit_write_failures_total",      // Tên chung để cảnh báo lỗi ghi ở mọi service.
		Help: "Số thao tác ghi kiểm toán thất bại.", // Đếm cả lỗi giao dịch ghi độc lập.
	})
	metrics.MustRegister(failed)
	return &Recorder{service: service, log: log, failed: failed}
}

// Logger trả log vận hành của service đã gắn vào Recorder, để thành phần
// cùng tiến trình báo lỗi theo cùng định dạng mà không cần tham số riêng.
func (r *Recorder) Logger() *slog.Logger {
	return r.log
}

// Write thêm event bằng tx do bên gọi sở hữu. Bên gọi quyết định commit hoặc
// rollback. Trả ErrWrite khi PostgreSQL từ chối hoặc ctx bị huỷ.
func (r *Recorder) Write(ctx context.Context, tx *sql.Tx, event Event) error {
	if event.ID == uuid.Nil {
		event.ID = uuid.New()
	}
	if event.OccurredAt.IsZero() {
		event.OccurredAt = time.Now()
	}
	var ip, agent any
	if event.ActorIP.IsValid() {
		ip = event.ActorIP.Unmap().String()
	}
	if event.AgentID != uuid.Nil {
		agent = event.AgentID
	}
	// INSERT chỉ dùng cột cho phép và không RETURNING vì role runtime không được đọc audit.
	columns := `id, occurred_at, service, event_type, actor_type, actor_id, actor_ip, agent_id,
		action, object_type, object_id, outcome, reason_code, operation_reason, request_id`
	values := `$1, $2, $3, $4, $5, NULLIF($6, ''), $7, $8,
		$9, $10, NULLIF($11, ''), $12, NULLIF($13, ''), NULLIF($14, ''), $15`
	args := []any{
		event.ID, event.OccurredAt.UTC().Truncate(time.Second), r.service, event.EventType,
		event.ActorType, event.ActorID, ip, agent, event.Action, event.ObjectType, event.ObjectID,
		event.Outcome, event.ReasonCode, event.OperationReason, event.RequestID,
	}
	if len(event.Details) != 0 {
		// Service dùng bằng chứng mở rộng phải có cột JSON trong migration của nó.
		columns += ", details"
		values += ", $16"
		args = append(args, event.Details)
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO audit_events ("+columns+") VALUES ("+values+")", args...)
	if err != nil {
		return r.reportFailure(ctx, event.RequestID, err)
	}
	return nil
}

// Record ghi event bằng giao dịch riêng từ pool db. Dùng sau khi đã rollback
// nghiệp vụ, hoặc cho mốc vòng đời không có giao dịch nghiệp vụ. Mọi lỗi trả ErrWrite.
func (r *Recorder) Record(ctx context.Context, db *sql.DB, event Event) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return r.reportFailure(ctx, event.RequestID, err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.Write(ctx, tx, event); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return r.reportFailure(ctx, event.RequestID, err)
	}
	return nil
}

// reportFailure báo lỗi err bằng counter và log có requestID do server cấp.
// Chỉ lấy mã lỗi có cấu trúc vì PostgreSQL có thể kèm nội dung bản ghi.
func (r *Recorder) reportFailure(ctx context.Context, requestID uuid.UUID, err error) error {
	r.failed.Inc()
	code := ""
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		code = pgErr.SQLState()
	}
	r.log.ErrorContext(ctx, "không ghi được kiểm toán", "request_id", requestID,
		"sqlstate", code, "metric", "edr_audit_write_failures_total", "increment", 1)
	return ErrWrite
}
