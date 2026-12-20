package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// NewStatusConsumer nghe topic trạng thái trên brokers, dùng chung group
// cho các bản Agent Management. Trả lỗi nếu không dựng được Kafka client.
// kafkaOpts truyền cấu hình TLS và danh tính của service gọi.
func NewStatusConsumer(brokers []string, topic string, kafkaOpts ...kgo.Opt) (*kgo.Client, error) {
	if len(brokers) == 0 || topic == "" {
		return nil, errors.New("cấu hình đọc trạng thái Agent thiếu Kafka hoặc topic")
	}
	return kgo.NewClient(append([]kgo.Opt{
		kgo.SeedBrokers(brokers...),
		kgo.ConsumeTopics(topic),
		kgo.ConsumerGroup("edr-agent-management-presence-v1"), // Một bản xử lý mỗi partition.
		kgo.AutoCommitMarks(),                                 // Chỉ ghi offset đã áp dụng thành công xuống PostgreSQL.
	}, kafkaOpts...)...)
}

// RunStatusConsumer áp dụng agent.status xuống db bằng giờ now của Agent
// Management. Bộ đếm rejected ghi nhận giờ quan sát sai từ Gateway; skipped
// ghi nhận quan sát bị bỏ sau lỗi dữ liệu hoặc khi hết hạn thử lại (bộ đếm
// nil thì không đếm, dùng trong test). Hàm chạy
// đến khi ctx huỷ; phía gọi đóng client sau khi chờ worker.
func RunStatusConsumer(ctx context.Context, db *sql.DB, client *kgo.Client, now func() time.Time, rejected, skipped prometheus.Counter, log *slog.Logger) {
	for ctx.Err() == nil {
		fetches := client.PollRecords(ctx, 64)
		for _, fetchErr := range fetches.Errors() {
			if ctx.Err() == nil {
				log.WarnContext(ctx, "đọc trạng thái Agent từ Kafka", "err", fetchErr.Err)
			}
		}
		for record := range fetches.RecordsAll() {
			event := &amv1.AgentPresence{}
			err := proto.Unmarshal(record.Value, event)
			if err == nil {
				err = agentpresencecontract.Validate(event)
			}
			switch {
			case err != nil:
				log.WarnContext(ctx, "bỏ bản tin trạng thái Agent sai dạng", "offset", record.Offset, "err", err)
			case string(record.Key) != event.GetGatewayInstanceId():
				log.WarnContext(ctx, "bỏ bản tin trạng thái Agent sai khoá Gateway", "offset", record.Offset)
			default:
				for _, observation := range event.GetObservations() {
					err := applyWithRetry(ctx, func() error {
						err := applyObservation(ctx, db, now, rejected, event, observation)
						if err != nil && ctx.Err() == nil {
							log.WarnContext(ctx, "lưu trạng thái Agent", "offset", record.Offset, "err", err)
						}
						return err
					}, sleepContext)
					if ctx.Err() != nil {
						// Dừng mà không đánh dấu offset: lần chạy sau đọc lại bản tin
						// này. Áp dụng lại các mục đã commit vẫn giữ nguyên kết quả
						// nhờ điều kiện phiên và giờ quan sát.
						return
					}
					if err != nil {
						// Lỗi dữ liệu hoặc đã thử quá SilenceTimeout: bỏ quan sát
						// này để một bản ghi hỏng không chặn cả partition.
						log.ErrorContext(ctx, "bỏ quan sát trạng thái Agent", "offset", record.Offset,
							"agent_id", observation.GetSession().GetAgentId(), "err", err)
						if skipped != nil {
							skipped.Inc()
						}
					}
				}
			}
			client.MarkCommitRecords(record)
		}
	}
}

const (
	// firstRetryBackoff là lần chờ đầu trước khi ghi lại một quan sát lỗi.
	firstRetryBackoff = time.Second
	// maxRetryBackoff là trần của mỗi lần chờ; thời gian chờ nhân đôi tới đây
	// để database đang hồi phục không bị dồn lượt ghi lại.
	maxRetryBackoff = 30 * time.Second
)

// applyWithRetry gọi apply để ghi một quan sát của agent.status, thử lại lỗi
// tạm với thời gian chờ nhân đôi từ firstRetryBackoff tới maxRetryBackoff.
// sleep chờ một khoảng và trả ctx.Err() khi ctx bị huỷ (sleepContext khi
// chạy thật, bản giả trong test).
//
// Trả nil khi apply thành công. Trả lỗi của apply khi lỗi là vĩnh viễn
// (permanentError), hoặc khi tổng thời gian đã chờ đạt SilenceTimeout: quan
// sát cũ hơn mốc đó không còn đổi được trạng thái hiện diện, và bản gộp kế
// tiếp của Gateway mang giờ mới hơn. Trả ctx.Err() khi ctx bị huỷ lúc chờ.
func applyWithRetry(ctx context.Context, apply func() error, sleep func(context.Context, time.Duration) error) error {
	backoff := firstRetryBackoff
	var waited time.Duration // Tổng thời gian đã chờ giữa các lần thử.
	for {
		err := apply()
		if err == nil || permanentError(err) || waited >= agentpresencecontract.SilenceTimeout {
			return err
		}
		if err := sleep(ctx, backoff); err != nil {
			return err
		}
		waited += backoff
		backoff = min(2*backoff, maxRetryBackoff)
	}
}

// permanentError báo err là lỗi dữ liệu mà PostgreSQL sẽ trả lại ở mọi lần
// thử: SQLSTATE lớp 22 (dữ liệu sai, ví dụ UUID sai dạng) hoặc 23 (vi phạm
// ràng buộc). Thử lại chỉ chặn partition, nên bên gọi bỏ bản ghi đó.
func permanentError(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (strings.HasPrefix(pgErr.Code, "22") || strings.HasPrefix(pgErr.Code, "23"))
}

// sleepContext chờ d hoặc tới khi ctx bị huỷ. Trả nil khi chờ đủ, ctx.Err()
// khi ctx bị huỷ trước.
func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// applyObservation khoá Agent trước khi kiểm quyền của cặp phiên và ghi,
// cùng thứ tự với OpenSession và thu hồi. Trả lỗi giao dịch để thử lại
// đúng offset; tin cũ, cặp đã kết thúc hoặc sai nguồn được bỏ qua.
func applyObservation(ctx context.Context, db *sql.DB, now func() time.Time, rejected prometheus.Counter, event *amv1.AgentPresence, observation *amv1.AgentPresenceObservation) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	session := observation.GetSession()
	var agentID string
	err = tx.QueryRowContext(ctx, `
		SELECT agent_id FROM agent
		WHERE agent_id = $1 AND lifecycle IN ('active', 'lost')
		FOR NO KEY UPDATE`, session.GetAgentId()).Scan(&agentID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	at := now()
	observed := observationTime(observation.GetObservedAtUnixMs(), at, rejected)
	disconnected := event.GetKind() == amv1.AgentPresenceKind_AGENT_PRESENCE_KIND_DISCONNECTED
	// Chỉ bản gộp còn mới được phục hồi phiên đã quá hạn im lặng.
	batch := event.GetKind() == amv1.AgentPresenceKind_AGENT_PRESENCE_KIND_OBSERVATIONS
	freshAfter := at.Add(-agentpresencecontract.SilenceTimeout)
	if !observed.Time.After(freshAfter) {
		observed = sql.NullTime{} // Tin ngắt vẫn kết thúc phiên dù giờ quan sát đã cũ.
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_session s
		SET last_seen_at = GREATEST(s.last_seen_at, $5::timestamptz),
		    ended_at = CASE WHEN $6 THEN $7::timestamptz END,
		    ended_reason = CASE WHEN $6 THEN 'disconnected' END,
		    offline_since = CASE WHEN $6 THEN LEAST($7, COALESCE(s.last_seen_at, s.opened_at) + make_interval(secs => $10)) END
		FROM agent_certificate c
		WHERE s.agent_id = $1 AND s.session_id = $2
		  AND s.gateway_service = $3 AND s.gateway_instance_id = $4
		  AND s.is_current AND s.ended_at IS NULL
		  AND c.serial_hex = s.certificate_serial_hex AND c.agent_id = s.agent_id
		  AND c.revoked_at IS NULL AND c.not_before <= $7 AND $7 < c.not_after
		  AND ($6 OR ($5::timestamptz > COALESCE(s.last_seen_at, '-infinity'::timestamptz)
		       AND ($8 OR COALESCE(s.last_seen_at, s.opened_at) > $9)))`,
		agentID, session.GetSessionId(), mtls.AgentGateway, event.GetGatewayInstanceId(), observed, disconnected, at, batch, freshAfter,
		agentpresencecontract.SilenceTimeout.Seconds()); err != nil {
		return fmt.Errorf("áp dụng quan sát của phiên: %w", err)
	}
	return tx.Commit()
}
