package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentcommandcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/recordcontract"
)

// NewCommandResultConsumer dựng consumer đọc agent.cmdresult và cập nhật lệnh
// (LLD 9.3 mục 5.2, 6.4), chưa kết nối.
//
// Tham số:
//   - db:   pool role runtime của Agent Management.
//   - opts: xem CommandConsumerOptions.
//
// Trả lỗi như newCommandConsumer.
func NewCommandResultConsumer(db *sql.DB, opts CommandConsumerOptions) (*CommandConsumer, error) {
	results := &commandResults{db: db, now: opts.Now, log: opts.Log, metrics: opts.Metrics, skips: newSkipLog(opts.Log, opts.Now)}
	return newCommandConsumer(opts, results.apply, results.skips.flush)
}

// commandResults áp từng bản tin AgentCommandResult vào bảng agent_command.
type commandResults struct {
	db      *sql.DB
	now     func() time.Time // Đồng hồ Agent Management.
	log     *slog.Logger
	metrics *CommandMetrics
	skips   *skipLog // Gộp log của bản ghi hỏng do Agent gửi.
}

// apply áp một bản tin. Bản tin không bao giờ áp được thì đếm, ghi log và coi
// như xong, để nó không giữ các bản tin sau.
//
// Trả nil khi đã áp hoặc đã bỏ; trả lỗi khi PostgreSQL tạm thời không ghi được
// và nên thử lại.
func (r *commandResults) apply(ctx context.Context, record *kgo.Record) error {
	result := &am.AgentCommandResult{}
	code := agentcommandcontract.Classify(record.Headers)
	var err error // Lý do chi tiết cho log khi code khác rỗng.
	if code == "" {
		if err = proto.Unmarshal(record.Value, result); err == nil {
			err = agentcommandcontract.Validate(result)
		}
		if err != nil {
			code = recordcontract.ErrorInvalidPayload
		}
	}
	agentID := result.GetSession().GetAgentId() // Từ chứng chỉ của phiên, do Gateway điền; không phải Agent tự khai.
	if code == "" && string(record.Key) != agentID {
		code, err = recordcontract.ErrorInvalidKey, errors.New("key khác agent_id")
	}
	if code != "" {
		// Gateway luôn phát đúng khuôn, nên đây là bên phát sai: ghi từng toạ độ.
		r.count(record, code)
		r.log.WarnContext(ctx, "bỏ bản tin kết quả lệnh sai khuôn", "error_code", code,
			"topic", record.Topic, "partition", record.Partition, "offset", record.Offset, "err", err)
		return nil
	}

	snapshot, ok := readCommandSnapshot(result)
	if !ok {
		logged := "" // Mã lệnh chỉ vào log khi là UUID.
		if id, isID := parseCommandID(result.GetResult().GetCommandId()); isID {
			logged = id.String()
		}
		r.skip(ctx, record, agentID, skipInvalid, logged)
		return nil
	}
	skipped, err := r.store(ctx, agentID, snapshot)
	switch {
	case err != nil && permanentError(err):
		// Dữ liệu đã làm sạch nên không chờ đợi lỗi này. Chỉ ghi SQLSTATE vì thông
		// điệp của PostgreSQL có thể kèm giá trị Agent gửi.
		var pgErr *pgconn.PgError
		_ = errors.As(err, &pgErr) // permanentError đã xác nhận đây là PgError.
		r.count(record, skipInvalid)
		r.log.ErrorContext(ctx, "PostgreSQL từ chối kết quả lệnh", "sqlstate", pgErr.Code, "agent_id", agentID,
			"command_id", snapshot.commandID, "topic", record.Topic, "partition", record.Partition, "offset", record.Offset)
		return nil
	case err != nil:
		return err
	case skipped != "":
		r.skip(ctx, record, agentID, skipped, snapshot.commandID.String())
	}
	return nil
}

// skip đếm và ghi log gộp một bản ghi hỏng do nội dung Agent gửi.
func (r *commandResults) skip(ctx context.Context, record *kgo.Record, agentID, reason, commandID string) {
	r.count(record, reason)
	r.skips.add(ctx, agentID, reason, commandID, record)
}

// count tăng số đo bản tin bị bỏ theo topic và lý do.
func (r *commandResults) count(record *kgo.Record, reason string) {
	r.metrics.skipped.WithLabelValues(record.Topic, reason).Inc()
}

// store khoá dòng lệnh, tính trạng thái mới bằng commandRecord.apply rồi ghi,
// trong một giao dịch chỉ khoá agent_command (mục 4.3).
//
// Tham số:
//   - agentID:  bản cài đã gửi, từ chứng chỉ.
//   - snapshot: ảnh chụp đã làm sạch.
//
// Trả lý do bỏ (skipUnknownCommand, skipWrongAgent) khi không có gì để áp, rỗng
// khi đã áp hoặc không cần đổi. Lỗi là lỗi giao dịch, bên gọi phân loại.
func (r *commandResults) store(ctx context.Context, agentID string, snapshot commandSnapshot) (skipped string, err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("mở giao dịch áp kết quả lệnh: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var (
		owner  uuid.UUID     // Bản cài nhận lệnh.
		online bool          // Agent có đang online lúc tạo lệnh không.
		before commandRecord // Lệnh trước khi áp.
	)
	err = tx.QueryRowContext(ctx, `
		SELECT agent_id, agent_online, state, created_at, last_activity_at, received_at, started_at, finished_at,
		       ended_at, scan_id, num_files, num_detections, reason, detail
		FROM agent_command WHERE command_id = $1 FOR UPDATE`, snapshot.commandID).
		Scan(&owner, &online, &before.state, &before.createdAt, &before.lastActivityAt, &before.receivedAt, &before.startedAt, &before.finishedAt,
			&before.endedAt, &before.scanID, &before.numFiles, &before.numDetections, &before.reason, &before.detail)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return skipUnknownCommand, nil
	case err != nil:
		return "", fmt.Errorf("khoá lệnh: %w", err)
	case owner.String() != agentID:
		return skipWrongAgent, nil
	}
	now := r.now() // Sau khi có khoá, để chờ khoá lâu không ghi giờ cũ.
	after, changed := before.apply(snapshot, now)
	if !changed {
		return "", nil
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_command
		SET state = $2, last_activity_at = $3, received_at = $4, started_at = $5, finished_at = $6, ended_at = $7,
		    scan_id = $8, num_files = $9, num_detections = $10, reason = $11, detail = $12
		WHERE command_id = $1`,
		snapshot.commandID, after.state, after.lastActivityAt, after.receivedAt, after.startedAt, after.finishedAt, after.endedAt,
		after.scanID, after.numFiles, after.numDetections, after.reason, after.detail); err != nil {
		return "", fmt.Errorf("ghi kết quả lệnh: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit kết quả lệnh: %w", err)
	}
	if after.state != before.state && !commandOpen(after.state) {
		r.metrics.countEnded(after.state, 1)
	}
	if online && !before.receivedAt.Valid { // Bản ghi đầu tiên của lệnh.
		r.metrics.observeReceive(before.createdAt, now)
	}
	return "", nil
}
