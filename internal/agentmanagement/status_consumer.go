package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/netip"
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

// NewStatusRecordErrors tạo bộ đếm tin agent.status bị bỏ vì lỗi phân loại
// (06.1 "Phân loại trên bus", Q19): thiếu hay lặp header, loại hoặc phiên
// bản lạ, protobuf hỏng, key sai. Nhãn error_code lấy từ
// agentpresencecontract.ErrorCodes; mọi nhãn có sẵn giá trị 0 để cảnh báo
// "tăng trong 5 phút" thấy chuỗi ngay từ lúc khởi động. Run đăng ký nó vào
// registry của tiến trình; test tạo riêng để đọc giá trị.
func NewStatusRecordErrors() *prometheus.CounterVec {
	vec := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "edr_agent_management_invalid_status_records_total",
		Help: "Number of agent.status records skipped because of a missing, duplicate or unknown header, an undecodable payload or a wrong key, by error code.",
	}, []string{"error_code"})
	for _, code := range agentpresencecontract.ErrorCodes {
		vec.WithLabelValues(code)
	}
	return vec
}

// RunStatusConsumer đọc agent.status và áp từng tin xuống db bằng giờ now
// của Agent Management. Hai header edr-type, edr-version (06.1 Q19) chọn
// kiểu tin: presence/1 và tin thiếu cả hai header (Phase 1) là bản tin kết
// nối; status/1 là Status của một bản cài. Tin lỗi phân loại, protobuf hỏng
// hay key sai bị ghi log kèm mã lỗi và toạ độ (topic, partition, offset),
// tăng invalid theo mã, rồi bỏ qua để không chặn partition.
//
// Tham số:
//   - ctx:      huỷ thì dừng; tin đang áp dở không được đánh dấu offset.
//   - db:       PostgreSQL của Agent Management (vai trò runtime).
//   - client:   consumer từ NewStatusConsumer.
//   - now:      đồng hồ của Agent Management (time.Now khi chạy thật).
//   - rejected: đếm giờ quan sát sai từ Gateway; nil thì không đếm.
//   - skipped:  đếm quan sát hay Status bị bỏ sau lỗi dữ liệu hoặc khi hết
//     hạn thử lại; nil thì không đếm.
//   - invalid:  đếm tin bị bỏ theo mã lỗi (NewStatusRecordErrors); nil thì
//     không đếm.
//   - content:  đếm phần bộ nhận diện bất thường trong Status; nil thì không
//     đếm.
//   - protection: số đo tình trạng lớp bảo vệ (NewProtectionMetrics); nil
//     thì không đo.
//   - log:      logger của tiến trình.
//
// Hàm chạy đến khi ctx huỷ; phía gọi đóng client sau khi chờ worker.
func RunStatusConsumer(ctx context.Context, db *sql.DB, client *kgo.Client, now func() time.Time, rejected, skipped prometheus.Counter, invalid *prometheus.CounterVec, content *ContentMetrics, protection *ProtectionMetrics, log *slog.Logger) {
	for ctx.Err() == nil {
		fetches := client.PollRecords(ctx, 64)
		for _, fetchErr := range fetches.Errors() {
			if ctx.Err() == nil {
				log.WarnContext(ctx, "đọc trạng thái Agent từ Kafka", "err", fetchErr.Err)
			}
		}
		for record := range fetches.RecordsAll() {
			kind, code := agentpresencecontract.Classify(record.Headers)
			var detail error // Lý do chi tiết cho log khi code khác rỗng.
			switch kind {
			case agentpresencecontract.KindPhase1Presence, agentpresencecontract.KindPresence:
				code, detail = applyPresenceRecord(ctx, db, now, rejected, skipped, record, log)
			case agentpresencecontract.KindStatus:
				code, detail = applyStatusRecord(ctx, db, skipped, content, protection, record, log)
			}
			if ctx.Err() != nil {
				// Dừng mà không đánh dấu offset: lần chạy sau đọc lại tin
				// này. Áp lại phần đã commit vẫn giữ nguyên kết quả nhờ điều
				// kiện phiên, giờ quan sát và số Status.
				return
			}
			if code != "" {
				log.WarnContext(ctx, "bỏ tin agent.status sai dạng", "error_code", code,
					"topic", record.Topic, "partition", record.Partition, "offset", record.Offset, "err", detail)
				if invalid != nil {
					invalid.WithLabelValues(code).Inc()
				}
			}
			client.MarkCommitRecords(record)
		}
	}
}

// applyPresenceRecord áp một bản tin kết nối (presence/1 hoặc Phase 1):
// giải mã AgentPresence, kiểm khuôn dạng và key Gateway, rồi áp từng quan
// sát với thử lại như trước Phase 2.
//
// Tham số: như RunStatusConsumer; record là bản ghi Kafka đang xử lý.
//
// Trả ("", nil) khi đã áp xong hoặc đã bỏ từng quan sát hỏng (đếm skipped),
// kể cả khi ctx bị huỷ giữa chừng (phía gọi kiểm ctx). Trả mã
// INVALID_PAYLOAD hoặc INVALID_KEY kèm lý do khi cả tin bị bỏ.
func applyPresenceRecord(ctx context.Context, db *sql.DB, now func() time.Time, rejected, skipped prometheus.Counter, record *kgo.Record, log *slog.Logger) (string, error) {
	event := &amv1.AgentPresence{}
	err := proto.Unmarshal(record.Value, event)
	if err == nil {
		err = agentpresencecontract.Validate(event)
	}
	if err != nil {
		return agentpresencecontract.ErrorInvalidPayload, err
	}
	if string(record.Key) != event.GetGatewayInstanceId() {
		return agentpresencecontract.ErrorInvalidKey, errors.New("key khác gateway_instance_id")
	}
	for _, observation := range event.GetObservations() {
		err := applyWithRetry(ctx, func() error {
			err := applyObservation(ctx, db, now, rejected, event, observation)
			if err != nil && ctx.Err() == nil {
				log.WarnContext(ctx, "lưu trạng thái Agent", "offset", record.Offset, "err", err)
			}
			return err
		}, sleepContext)
		if ctx.Err() != nil {
			return "", nil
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
	return "", nil
}

// applyStatusRecord áp một Status (status/1): giải mã AgentStatus, kiểm
// khuôn dạng và key agent_id, rồi ghi với thử lại như quan sát kết nối.
//
// Tham số: như RunStatusConsumer; record là bản ghi Kafka đang xử lý.
//
// Trả ("", nil) khi đã áp, đã bỏ theo quy tắc (bản cài không còn hiện hành,
// hàng đợi đã nghỉ, số đã áp) hoặc đã bỏ sau lỗi dữ liệu (đếm skipped), kể
// cả khi ctx bị huỷ giữa chừng. Trả INVALID_PAYLOAD hoặc INVALID_KEY kèm lý
// do khi tin sai dạng.
func applyStatusRecord(ctx context.Context, db *sql.DB, skipped prometheus.Counter, content *ContentMetrics, protection *ProtectionMetrics, record *kgo.Record, log *slog.Logger) (string, error) {
	status := &amv1.AgentStatus{}
	err := proto.Unmarshal(record.Value, status)
	if err == nil {
		err = agentpresencecontract.ValidateStatus(status)
	}
	if err != nil {
		return agentpresencecontract.ErrorInvalidPayload, err
	}
	// Gateway ghi key agent_id để mọi Status của một Agent vào cùng
	// partition theo thứ tự; key khác là bên phát sai.
	if string(record.Key) != status.GetSession().GetAgentId() {
		return agentpresencecontract.ErrorInvalidKey, errors.New("key khác agent_id")
	}
	err = applyWithRetry(ctx, func() error {
		err := applyStatus(ctx, db, status, content, protection)
		if err != nil && ctx.Err() == nil {
			log.WarnContext(ctx, "lưu Status của Agent", "offset", record.Offset, "err", err)
		}
		return err
	}, sleepContext)
	if err != nil && ctx.Err() == nil {
		log.ErrorContext(ctx, "bỏ Status của Agent", "offset", record.Offset,
			"agent_id", status.GetSession().GetAgentId(), "record_seq", status.GetRecordSeq(), "err", err)
		if skipped != nil {
			skipped.Inc()
		}
	}
	return "", nil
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
	if err := applyConnectionIP(ctx, tx, event.GetGatewayInstanceId(), agentID, observation); err != nil {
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

// applyConnectionIP lưu IP kết nối mới nhất của bản cài (06.1 "IP kết nối của
// Máy"). Không xét giờ quan sát: bản tin nối mang giờ Gateway nhận Hello,
// thường sớm hơn giờ Agent Management ghi phiên.
//
// Tham số:
//   - tx: giao dịch của quan sát, đang khoá hàng agent.
//   - gatewayID: Gateway phát bản tin; phải là Gateway đang giữ phiên.
//   - agentID: bản cài đã khoá.
//   - observation: quan sát chứa phiên và IP.
//
// IP vắng (Gateway bản cũ), sai dạng hoặc thuộc phiên không còn hiện hành thì
// giữ giá trị đã lưu. Trả lỗi khi ghi PostgreSQL hỏng.
func applyConnectionIP(ctx context.Context, tx *sql.Tx, gatewayID, agentID string, observation *amv1.AgentPresenceObservation) error {
	// Parse ở đây thay vì để PostgreSQL ép kiểu inet: chuỗi hỏng sẽ làm cả
	// quan sát bị bỏ, kéo theo trạng thái online.
	ip, err := netip.ParseAddr(observation.GetConnectionIp())
	if err != nil || ip.Zone() != "" {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent AS a SET connection_ip = $5::inet
		WHERE a.agent_id = $1 AND a.connection_ip IS DISTINCT FROM $5::inet
		  AND EXISTS (SELECT 1 FROM agent_session AS s
		              WHERE s.agent_id = a.agent_id AND s.session_id = $2 AND s.is_current
		                AND s.gateway_service = $3 AND s.gateway_instance_id = $4)`,
		agentID, observation.GetSession().GetSessionId(), mtls.AgentGateway, gatewayID, ip.String()); err != nil {
		return fmt.Errorf("lưu IP kết nối: %w", err)
	}
	return nil
}

// applyStatus ghi một Status đã kiểm khuôn dạng (06.1 "Phân loại trên bus",
// Q41): Status mới nhất của bản cài cùng giờ nhận, tên Máy khi Status có
// tên, và cộng dồn tình trạng lớp bảo vệ (LLD 9.4 mục 20). Khoá Agent trước,
// cùng thứ tự với OpenSession và thu hồi.
//
// Bỏ qua (trả nil, không ghi gì) khi: Agent không còn active hay lost, hoặc
// install_id không phải bản cài của Agent (bản cài đã bị thay); hàng đợi của
// Status đã nghỉ hoặc server chưa từng thấy; Status cùng hàng đợi mà số không
// lớn hơn số đã áp (trùng hay cũ). Không đụng agent_session: Status không
// làm phiên online, không dời giờ thấy, kể cả khi phiên đã đóng. Không đụng
// agent_receive_pending: sự kiện đã giữ chỗ giữ tên lúc nhận.
//
// Tham số:
//   - ctx:    huỷ thì rollback.
//   - db:     PostgreSQL của Agent Management.
//   - status: Status đã qua ValidateStatus.
//   - content: đếm phần bất thường của bộ nhận diện trong Status; nil thì không đếm.
//   - protection: số đo lớp bảo vệ; nil thì không đo.
//
// Trả lỗi giao dịch để thử lại đúng offset; lỗi dữ liệu PostgreSQL (lớp 22,
// 23) là vĩnh viễn và phía gọi bỏ tin.
func applyStatus(ctx context.Context, db *sql.DB, status *amv1.AgentStatus, content *ContentMetrics, protection *ProtectionMetrics) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	agentID := status.GetSession().GetAgentId()
	var locked string
	err = tx.QueryRowContext(ctx, `
		SELECT agent_id FROM agent
		WHERE agent_id = $1 AND install_id = $2 AND lifecycle IN ('active', 'lost')
		FOR NO KEY UPDATE`, agentID, status.GetInstallId()).Scan(&locked)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // Bản cài không còn hiện hành.
	}
	if err != nil {
		return err
	}
	var state epochState
	err = tx.QueryRowContext(ctx, `
		SELECT state FROM agent_queue_epoch WHERE agent_id = $1 AND queue_epoch = $2`,
		agentID, status.GetQueueEpoch()).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) || state == epochRetired {
		return nil // Hàng đợi đã nghỉ, hoặc chưa từng giữ chỗ trên server này.
	}
	if err != nil {
		return err
	}

	queue := status.GetStatus().GetQueue()
	var pending, payloadBytes, oldestAge sql.NullInt64 // NULL cả ba khi Agent chưa đo được.
	if queue != nil {
		pending = sql.NullInt64{Int64: clampInt64(queue.GetPendingRecords()), Valid: true}
		payloadBytes = sql.NullInt64{Int64: clampInt64(queue.GetPendingPayloadBytes()), Valid: true}
		oldestAge = sql.NullInt64{Int64: clampInt64(queue.GetOldestPendingAgeMs()), Valid: true}
	}
	// Chỉ thay khi Status thuộc hàng đợi khác (hàng đợi cũ đã nghỉ khi hàng
	// mới mở phiên) hoặc số lớn hơn số đã áp; không thì tin trùng hay cũ.
	result, err := tx.ExecContext(ctx, `
		INSERT INTO agent_status_report AS r (agent_id, queue_epoch, record_seq, received_at,
		       pending_records, pending_payload_bytes, oldest_pending_age_ms)
		VALUES ($1, $2, $3, to_timestamp($4::double precision / 1000), $5, $6, $7)
		ON CONFLICT (agent_id) DO UPDATE
		SET queue_epoch = excluded.queue_epoch, record_seq = excluded.record_seq, received_at = excluded.received_at,
		    pending_records = excluded.pending_records, pending_payload_bytes = excluded.pending_payload_bytes,
		    oldest_pending_age_ms = excluded.oldest_pending_age_ms
		WHERE r.queue_epoch <> excluded.queue_epoch OR r.record_seq < excluded.record_seq`,
		agentID, status.GetQueueEpoch(), status.GetRecordSeq(), status.GetReceivedAtUnixMs(),
		pending, payloadBytes, oldestAge)
	if err != nil {
		return fmt.Errorf("lưu Status: %w", err)
	}
	if applied, err := result.RowsAffected(); err != nil || applied == 0 {
		return err // Tin trùng hay cũ: không đổi tên Máy theo tin cũ.
	}
	// Tên vắng hẳn giữ tên đã lưu; chuỗi rỗng hay toàn khoảng trắng lưu rỗng
	// và hiển thị "Chưa biết" (Q41).
	if hostname := status.GetStatus().Hostname; hostname != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE agent SET hostname = $2 WHERE agent_id = $1`,
			agentID, strings.TrimSpace(*hostname)); err != nil {
			return fmt.Errorf("đổi tên Máy: %w", err)
		}
	}
	ignored, err := applyContentStatus(ctx, tx, agentID, status.GetStatus().GetContent(), time.UnixMilli(status.GetReceivedAtUnixMs()))
	if err != nil {
		return err
	}
	// Sau khi đổi tên: cảnh báo, nếu có, chép tên mới nhất của Máy. Đứng sau phần bộ nhận diện vì nó có thể lấy khoá tư vấn
	// chung của cả tổ chức (LLD 9.4 mục 22.1), giữ tới lúc commit.
	if err := applyProtection(ctx, tx, status, protection); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	content.ignore(ignored...) // Sau commit: Status phải áp lại thì chưa đếm.
	return nil
}

// clampInt64 đổi số đếm uint64 của Agent sang bigint của PostgreSQL; số vượt
// MaxInt64 (Agent hỏng) giữ ở MaxInt64 thay vì tràn thành số âm.
func clampInt64(v uint64) int64 {
	return int64(min(v, math.MaxInt64)) // #nosec G115 -- đã chặn ≤ MaxInt64
}
