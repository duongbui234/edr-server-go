package integrationservice

// Phần kho của vòng theo dõi và của alert_outbox (06.22 mục 8). Vòng theo dõi không cần khoá
// gửi nên dùng pool: nó khoá dòng siem_status trong lúc đổi cờ, để không chen vào giữa một
// lần tắt, và để hai bản cùng chạy vẫn chỉ xếp một cảnh báo.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
)

// Health trả phần kho của vòng theo dõi.
func (s *SendStore) Health() siem.HealthStore { return healthStore{db: s.db} }

// Alerts trả alert_outbox.
func (s *SendStore) Alerts() siem.AlertQueue { return alertQueue{db: s.db} }

// healthStore là vòng theo dõi nhìn vào database edr_integration_service.
type healthStore struct {
	db *sql.DB // Pool của role integration_service_runtime.
}

// Backlog đọc công tắc, vị trí, nhịp của luồng gửi và phần chưa xác nhận. Cả ba câu đi trong
// một giao dịch chỉ đọc mức REPEATABLE READ, nên vị trí và dòng chờ là cùng một thời điểm.
// Chưa khai SIEM thì trả giá trị rỗng.
func (s healthStore) Backlog(ctx context.Context) (siem.Backlog, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return siem.Backlog{}, fmt.Errorf("mở giao dịch đọc phần chờ: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Chỉ đọc: bỏ hay commit như nhau.

	var out siem.Backlog
	var enabledAt, beat, sentAt, unconfirmed, downSince sql.NullTime
	err = tx.QueryRowContext(ctx, `SELECT c.enabled, c.enabled_at,
			COALESCE(s.active AND s.applied_enable_seq = c.enable_seq, false), COALESCE(s.connected, false),
			s.updated_at, s.last_sent_at, s.down_since
		FROM siem_config c LEFT JOIN siem_status s ON s.id = 1 WHERE c.id = 1`).
		Scan(&out.Enabled, &enabledAt, &out.Applied, &out.Connected, &beat, &sentAt, &downSince)
	if errors.Is(err, sql.ErrNoRows) {
		return siem.Backlog{}, nil // Chưa khai: không có gì để theo dõi.
	}
	if err != nil {
		return siem.Backlog{}, fmt.Errorf("đọc tình trạng để theo dõi: %w", err)
	}
	out.EnabledAt, out.Beat, out.LastSentAt, out.DownSince = enabledAt.Time, beat.Time, sentAt.Time, downSince.Time

	rows, err := tx.QueryContext(ctx, "SELECT partition, topic_id, next_offset FROM siem_position")
	if err != nil {
		return siem.Backlog{}, fmt.Errorf("đọc vị trí: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out.Positions = map[int32]int64{}
	for rows.Next() {
		var partition int32
		var topic uuid.UUID
		var next int64
		if err := rows.Scan(&partition, &topic, &next); err != nil {
			return siem.Backlog{}, fmt.Errorf("đọc vị trí: %w", err)
		}
		out.TopicID, out.Positions[partition] = topic, next
	}
	if err := rows.Err(); err != nil {
		return siem.Backlog{}, fmt.Errorf("đọc vị trí: %w", err)
	}
	// Chỉ luồng chính: dòng của một lần gửi lại, kể cả đã huỷ hay hỏng, không phải phần chờ.
	if err := tx.QueryRowContext(ctx, "SELECT min(first_at) FROM siem_sent WHERE stream = $1 AND NOT confirmed", mainStream).
		Scan(&unconfirmed); err != nil {
		return siem.Backlog{}, fmt.Errorf("đọc dòng chưa xác nhận: %w", err)
	}
	out.Unconfirmed = unconfirmed.Time
	return out, nil
}

// Judge khoá dòng tình trạng, đưa nó cho judge, ghi kết quả và xếp cảnh báo, tất cả trong một
// giao dịch: hỏng ở bước nào thì cờ và cảnh báo cùng không có.
//
// Tham số:
//   - at:    giờ của lượt, thành giờ lỗi gần nhất và giờ của cảnh báo.
//   - judge: các quy tắc của mục 8.
//
// Trả kết quả đã ghi; giá trị rỗng khi chưa khai SIEM.
func (s healthStore) Judge(ctx context.Context, at time.Time, judge func(siem.Health) siem.Verdict) (siem.Verdict, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return siem.Verdict{}, fmt.Errorf("mở giao dịch theo dõi: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Chưa bản nào giành được khoá gửi thì chưa có dòng tình trạng. Nhịp đặt bằng giờ bật,
	// để luồng chưa từng chạy được tính là kẹt từ lúc đó.
	if _, err := tx.ExecContext(ctx, `INSERT INTO siem_status (id, updated_at)
		SELECT 1, COALESCE(enabled_at, updated_at) FROM siem_config WHERE id = 1 ON CONFLICT (id) DO NOTHING`); err != nil {
		return siem.Verdict{}, fmt.Errorf("tạo dòng tình trạng: %w", err)
	}
	var h siem.Health
	var upSince, downSince, errorAt, closedAt, oldest sql.NullTime
	err = tx.QueryRowContext(ctx, `SELECT connected, up_since, down_since, last_error_at, last_clean_close_at,
			alerted_unreachable, alerted_backlog, pending_messages, oldest_pending_at, COALESCE(fault, '')
		FROM siem_status WHERE id = 1 FOR UPDATE`).
		Scan(&h.Connected, &upSince, &downSince, &errorAt, &closedAt,
			&h.AlertedUnreachable, &h.AlertedBacklog, &h.Pending, &oldest, &h.Fault)
	if errors.Is(err, sql.ErrNoRows) {
		return siem.Verdict{}, nil // Chưa khai SIEM.
	}
	if err != nil {
		return siem.Verdict{}, fmt.Errorf("khoá dòng tình trạng: %w", err)
	}
	h.UpSince, h.DownSince, h.LastErrorAt, h.LastCleanCloseAt, h.Oldest =
		upSince.Time, downSince.Time, errorAt.Time, closedAt.Time, oldest.Time
	// Đọc sau khi đã khoá dòng: một lần tắt vừa commit được thấy ở đây.
	err = tx.QueryRowContext(ctx, "SELECT enabled FROM siem_config WHERE id = 1").Scan(&h.Enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return siem.Verdict{}, nil // Chưa khai SIEM: luồng gửi đã tạo dòng tình trạng từ lúc giành khoá.
	}
	if err != nil {
		return siem.Verdict{}, fmt.Errorf("đọc công tắc SIEM: %w", err)
	}

	v := judge(h)
	if _, err := tx.ExecContext(ctx, `UPDATE siem_status SET down_since = $1, alerted_unreachable = $2, alerted_backlog = $3,
			pending_messages = $4, oldest_pending_at = $5, fault = NULLIF($6, ''),
			last_error_code = COALESCE(NULLIF($6, ''), last_error_code),
			last_error_at = CASE WHEN $6 = '' THEN last_error_at ELSE $7 END
		WHERE id = 1`,
		nullTime(v.DownSince), v.AlertedUnreachable, v.AlertedBacklog, v.Pending, nullTime(v.Oldest), v.Fault, at); err != nil {
		return siem.Verdict{}, fmt.Errorf("ghi tình trạng theo dõi: %w", err)
	}
	for _, kind := range v.Alerts {
		if err := queueAlert(ctx, tx, kind, at); err != nil {
			return siem.Verdict{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return siem.Verdict{}, fmt.Errorf("ghi tình trạng theo dõi: %w", err)
	}
	return v, nil
}

// Prune xoá khoảng đã đóng trước gapsBefore (topic không còn giữ bản nào của nó) và lần gửi
// lại đã kết thúc trước resendsBefore (mục 5). Khoảng đang mở và lần đang chạy không có giờ
// kết thúc nên không bao giờ khớp.
func (s healthStore) Prune(ctx context.Context, gapsBefore, resendsBefore time.Time) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM siem_gap WHERE to_time < $1", gapsBefore); err != nil {
		return fmt.Errorf("xoá khoảng chưa gửi đã cũ: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM siem_resend WHERE finished_at < $1", resendsBefore); err != nil {
		return fmt.Errorf("xoá lần gửi lại đã cũ: %w", err)
	}
	return nil
}

// nullTime đổi giờ zero thành NULL.
func nullTime(t time.Time) sql.NullTime { return sql.NullTime{Time: t, Valid: !t.IsZero()} }

// queueAlert xếp một cảnh báo hệ thống về kết nối SIEM vào alert_outbox, trong giao dịch của
// bên gọi. ID của dòng là OccurrenceID của bản tin.
func queueAlert(ctx context.Context, tx *sql.Tx, kind string, at time.Time) error {
	if _, err := tx.ExecContext(ctx, "INSERT INTO alert_outbox (id, kind, connection, occurred_at) VALUES ($1, $2, $3, $4)",
		uuid.New(), kind, connectionSIEM, at); err != nil {
		return fmt.Errorf("xếp cảnh báo hệ thống: %w", err)
	}
	return nil
}

// alertQueue là bảng alert_outbox.
type alertQueue struct {
	db *sql.DB // Pool của role integration_service_runtime.
}

// Queued đọc tối đa limit dòng, cũ trước. Không khoá dòng: hai bản cùng đọc thì gửi trùng,
// và bản trùng bị loại theo ID.
func (q alertQueue) Queued(ctx context.Context, limit int) ([]siem.QueuedAlert, error) {
	rows, err := q.db.QueryContext(ctx, "SELECT id, kind, connection, occurred_at FROM alert_outbox ORDER BY occurred_at, id LIMIT $1", limit)
	if err != nil {
		return nil, fmt.Errorf("đọc cảnh báo đang chờ: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []siem.QueuedAlert
	for rows.Next() {
		var a siem.QueuedAlert
		if err := rows.Scan(&a.ID, &a.Kind, &a.Connection, &a.At); err != nil {
			return nil, fmt.Errorf("đọc cảnh báo đang chờ: %w", err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc cảnh báo đang chờ: %w", err)
	}
	return out, nil
}

// Remove xoá một dòng.
func (q alertQueue) Remove(ctx context.Context, id uuid.UUID) error {
	if _, err := q.db.ExecContext(ctx, "DELETE FROM alert_outbox WHERE id = $1", id); err != nil {
		return fmt.Errorf("xoá cảnh báo đã gửi: %w", err)
	}
	return nil
}
