package integrationservice

// Kho của luồng gửi SIEM (06.22 mục 5, 6.1 và 6.2): khoá "chỉ một bản gửi", áp lần bật
// hay tắt, vị trí đọc topic, dòng đã ghi và tình trạng. API chỉ ghi siem_config; mọi
// bảng ở đây chỉ luồng gửi ghi.

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
)

// senderLock là số của khoá tư vấn (advisory lock) "chỉ một bản gửi SIEM". Khoá tư vấn
// thuộc riêng database, nên chỉ cần khác các khoá tư vấn khác của dịch vụ này.
const senderLock = 0x45445253494d01 // "EDRSIM" + 1.

// mainStream là stream của luồng chính trong siem_sent; lần gửi lại dùng ID của nó.
var mainStream = uuid.Nil

// SendStore là kho của luồng gửi trên database edr_integration_service.
type SendStore struct {
	db     *sql.DB // Pool của role integration_service_runtime.
	keyDir string  // Thư mục tệp khoá, để mở khoá phía EDR ngay trước khi nối.
}

// NewSendStore dựng kho của luồng gửi. db là pool của role runtime, keyDir là thư mục
// tệp khoá bí mật.
func NewSendStore(db *sql.DB, keyDir string) *SendStore {
	return &SendStore{db: db, keyDir: keyDir}
}

// Acquire giành khoá gửi trên một kết nối PostgreSQL riêng. held=false khi bản khác đang
// giữ. PostgreSQL tự nhả khoá khi kết nối đó đóng, nên bản chết không giữ khoá mãi.
func (s *SendStore) Acquire(ctx context.Context) (siem.Session, bool, error) {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("lấy kết nối cho khoá gửi: %w", err)
	}
	var held bool
	if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", int64(senderLock)).Scan(&held); err != nil {
		discard(conn)
		return nil, false, fmt.Errorf("giành khoá gửi: %w", err)
	}
	if !held {
		_ = conn.Close() // Trả về pool; không có khoá nào để nhả.
		return nil, false, nil
	}
	return &sendSession{conn: conn, keyDir: s.keyDir}, true, nil
}

// discard đóng hẳn kết nối thay vì trả về pool: khoá tư vấn gắn với kết nối, trả về
// pool là khoá còn nguyên và không ai giành được nữa.
func discard(conn *sql.Conn) {
	_ = conn.Raw(func(any) error { return driver.ErrBadConn }) // database/sql bỏ kết nối bị báo hỏng.
	_ = conn.Close()
}

// sendSession là quyền làm việc khi đang giữ khoá. Mọi câu đi trên đúng conn đó: mất
// kết nối thì mọi câu hỏng, nên bản đã mất khoá không ghi được gì nữa.
type sendSession struct {
	conn   *sql.Conn
	keyDir string
}

// Close nhả khoá bằng cách đóng kết nối.
func (s *sendSession) Close() { discard(s.conn) }

// Unlinked ghi chưa nối được gì. down_since giữ nguyên, để đợt hỏng đang kéo dài không
// bị tính lại từ đầu.
func (s *sendSession) Unlinked(ctx context.Context, at time.Time) error {
	_, err := s.conn.ExecContext(ctx, `INSERT INTO siem_status (id, updated_at) VALUES (1, $1)
		ON CONFLICT (id) DO UPDATE SET connected = false, up_since = NULL, updated_at = EXCLUDED.updated_at`, at)
	if err != nil {
		return fmt.Errorf("ghi tình trạng chưa nối: %w", err)
	}
	return nil
}

// Load đọc cấu hình, so với lần bật đã áp, và đọc vị trí.
func (s *sendSession) Load(ctx context.Context) (siem.State, error) {
	var config siemConfig
	var port, enableSeq, applied int64
	var active bool
	// Một câu nên cấu hình và phần đã áp là cùng một thời điểm.
	err := s.conn.QueryRowContext(ctx, `SELECT c.host, c.port, c.min_severity, COALESCE(c.ca_pem, ''), COALESCE(c.client_cert_pem, ''),
			c.client_key_sealed, COALESCE(c.key_version, ''), c.enabled, c.enable_seq,
			COALESCE(s.applied_enable_seq, 0), COALESCE(s.active, false)
		FROM siem_config c LEFT JOIN siem_status s ON s.id = 1 WHERE c.id = 1`).
		Scan(&config.Host, &port, &config.MinSeverity, &config.CAPEM, &config.CertPEM,
			&config.KeySealed, &config.KeyVersion, &config.Enabled, &enableSeq, &applied, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return siem.State{}, nil // Chưa khai: không có gì để gửi.
	}
	if err != nil {
		return siem.State{}, fmt.Errorf("đọc cấu hình của luồng gửi: %w", err)
	}
	config.Port = uint16(port) // #nosec G115 -- CHECK của bảng giữ trong 1–65535.

	state := siem.State{
		Enabled:     config.Enabled,
		Pending:     config.Enabled && enableSeq > applied || !config.Enabled && active,
		MinSeverity: config.MinSeverity,
		// Khoá đã mã hoá đổi mỗi lần nạp lại, nên nạp chứng chỉ mới cũng là đích mới.
		Destination: digest(config.Host + "\x00" + strconv.FormatInt(port, 10) + "\x00" + config.CAPEM + "\x00" +
			config.CertPEM + "\x00" + string(config.KeySealed)),
		Positions: map[int32]int64{},
		Target:    targetOf(s.keyDir, config),
	}
	rows, err := s.conn.QueryContext(ctx, "SELECT partition, topic_id, next_offset FROM siem_position")
	if err != nil {
		return siem.State{}, fmt.Errorf("đọc vị trí của luồng gửi: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var partition int32
		var topic uuid.UUID
		var next int64
		if err := rows.Scan(&partition, &topic, &next); err != nil {
			return siem.State{}, fmt.Errorf("đọc vị trí của luồng gửi: %w", err)
		}
		state.TopicID, state.Positions[partition] = topic, next
	}
	if err := rows.Err(); err != nil {
		return siem.State{}, fmt.Errorf("đọc vị trí của luồng gửi: %w", err)
	}
	return state, nil
}

// Apply làm việc tắt còn nợ rồi áp lần bật mới, trong một giao dịch.
func (s *sendSession) Apply(ctx context.Context, at time.Time) error {
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch áp bật, tắt: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var enabled, active bool
	var enableSeq, applied int64
	var topic uuid.NullUUID
	var offsets []byte
	err = tx.QueryRowContext(ctx, `SELECT c.enabled, c.enable_seq, c.start_topic_id, c.start_offsets,
			COALESCE(s.applied_enable_seq, 0), COALESCE(s.active, false)
		FROM siem_config c LEFT JOIN siem_status s ON s.id = 1 WHERE c.id = 1`).
		Scan(&enabled, &enableSeq, &topic, &offsets, &applied, &active)
	if err != nil {
		return fmt.Errorf("đọc lần bật cần áp: %w", err)
	}
	newEnabling := enabled && enableSeq > applied
	// Tắt rồi bật lại nhanh hơn luồng kịp thấy vẫn làm việc tắt trước (mục 6.1).
	if active && (!enabled || newEnabling) {
		if err := stopStream(ctx, tx, at); err != nil {
			return err
		}
	}
	if newEnabling {
		if err := startStream(ctx, tx, at, enableSeq, topic.UUID, offsets); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("áp bật, tắt: %w", err)
	}
	return nil
}

// stopStream là việc tắt: bỏ các dòng còn chờ xác nhận và đánh dấu luồng đã dừng.
// Ticket 08 thêm việc ghi khoảng chưa gửi vào đây, trước khi xoá siem_sent.
func stopStream(ctx context.Context, tx *sql.Tx, at time.Time) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM siem_sent WHERE stream = $1", mainStream); err != nil {
		return fmt.Errorf("bỏ dòng chờ xác nhận: %w", err)
	}
	// Tắt là kết thúc đợt hỏng đang có: down_since và hai cờ đã báo về không.
	if _, err := tx.ExecContext(ctx, `UPDATE siem_status SET active = false, connected = false, up_since = NULL, down_since = NULL,
		alerted_unreachable = false, alerted_backlog = false, updated_at = $1 WHERE id = 1`, at); err != nil {
		return fmt.Errorf("ghi luồng đã dừng: %w", err)
	}
	return nil
}

// startStream đặt vị trí của lần bật: "chỉ gửi từ lúc bật". Ticket 08 đóng khoảng chưa
// gửi đang mở ở đây.
//
// Tham số:
//   - seq:     enable_seq của lần bật.
//   - topic:   ID topic lúc bật.
//   - offsets: start_offsets, JSON {"partition": offset}.
func startStream(ctx context.Context, tx *sql.Tx, at time.Time, seq int64, topic uuid.UUID, offsets []byte) error {
	var start map[int32]int64
	if err := json.Unmarshal(offsets, &start); err != nil {
		return fmt.Errorf("đọc start_offsets: %w", err)
	}
	for partition, next := range start {
		if _, err := tx.ExecContext(ctx, `INSERT INTO siem_position (partition, topic_id, next_offset) VALUES ($1, $2, $3)
			ON CONFLICT (partition) DO UPDATE SET topic_id = EXCLUDED.topic_id, next_offset = EXCLUDED.next_offset`,
			partition, topic, next); err != nil {
			return fmt.Errorf("đặt vị trí của lần bật: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM siem_sent WHERE stream = $1", mainStream); err != nil {
		return fmt.Errorf("bỏ dòng chờ xác nhận: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO siem_status (id, applied_enable_seq, active, updated_at) VALUES (1, $1, true, $2)
		ON CONFLICT (id) DO UPDATE SET applied_enable_seq = EXCLUDED.applied_enable_seq, active = true, updated_at = EXCLUDED.updated_at`,
		seq, at); err != nil {
		return fmt.Errorf("ghi lần bật đã áp: %w", err)
	}
	return nil
}

// Commit ghi dòng đã ghi lên kết nối, dời vị trí và cập nhật tình trạng trong một giao
// dịch (mục 6.2 bước 4). siem_sent là chỗ ticket 07 dựa vào để gửi lại.
func (s *sendSession) Commit(ctx context.Context, batch siem.Batch) (bool, error) {
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("mở giao dịch ghi nhận lô đã gửi: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if batch.Written > 0 {
		// Câu của mục 6.2: mỗi luồng tối đa một dòng một giây.
		if _, err := tx.ExecContext(ctx, `INSERT INTO siem_sent (stream, partition, written_at, from_offset, to_offset, first_at)
			VALUES ($1, $2, date_trunc('second', $3::timestamptz), $4, $5, $6)
			ON CONFLICT (stream, partition, written_at) DO UPDATE SET
			  from_offset = LEAST(siem_sent.from_offset, EXCLUDED.from_offset),
			  to_offset = GREATEST(siem_sent.to_offset, EXCLUDED.to_offset),
			  first_at = LEAST(siem_sent.first_at, EXCLUDED.first_at),
			  confirmed = false`,
			mainStream, batch.Partition, batch.At, batch.From, batch.Next, batch.FirstAt); err != nil {
			return false, fmt.Errorf("ghi dòng đã gửi: %w", err)
		}
	}
	// Chỉ dời khi kho còn đúng giá trị luồng đang giữ (mục 6.2).
	result, err := tx.ExecContext(ctx, "UPDATE siem_position SET next_offset = GREATEST(next_offset, $2) WHERE partition = $1 AND next_offset = $3",
		batch.Partition, batch.Next, batch.Held)
	if err != nil {
		return false, fmt.Errorf("dời vị trí của luồng gửi: %w", err)
	}
	if moved, err := result.RowsAffected(); err != nil {
		return false, fmt.Errorf("dời vị trí của luồng gửi: %w", err)
	} else if moved == 0 {
		return false, nil // Rollback ở defer: không ghi gì.
	}
	if _, err := tx.ExecContext(ctx, `UPDATE siem_status SET updated_at = $1,
		last_sent_at = CASE WHEN $2 THEN $1 ELSE last_sent_at END WHERE id = 1`, batch.At, batch.Written > 0); err != nil {
		return false, fmt.Errorf("ghi giờ gửi: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("ghi nhận lô đã gửi: %w", err)
	}
	return true, nil
}

// Connected ghi đang nối được. up_since chỉ đặt khi trước đó đang đứt.
func (s *sendSession) Connected(ctx context.Context, at time.Time) error {
	if _, err := s.conn.ExecContext(ctx, `UPDATE siem_status SET connected = true, up_since = COALESCE(up_since, $1),
		updated_at = $1 WHERE id = 1`, at); err != nil {
		return fmt.Errorf("ghi tình trạng đã nối: %w", err)
	}
	return nil
}

// Disconnected ghi mất kết nối. down_since giữ mốc đầu của đợt hỏng; code rỗng thì giữ
// lỗi cũ.
func (s *sendSession) Disconnected(ctx context.Context, at time.Time, code string) error {
	if _, err := s.conn.ExecContext(ctx, `UPDATE siem_status SET connected = false, up_since = NULL,
		down_since = COALESCE(down_since, $1),
		last_error_code = COALESCE(NULLIF($2, ''), last_error_code),
		last_error_at = CASE WHEN $2 = '' THEN last_error_at ELSE $1 END,
		updated_at = $1 WHERE id = 1`, at, code); err != nil {
		return fmt.Errorf("ghi tình trạng mất kết nối: %w", err)
	}
	return nil
}

// Heartbeat ghi luồng còn chạy.
func (s *sendSession) Heartbeat(ctx context.Context, at time.Time) error {
	if _, err := s.conn.ExecContext(ctx, "UPDATE siem_status SET updated_at = $1 WHERE id = 1", at); err != nil {
		return fmt.Errorf("ghi nhịp của luồng gửi: %w", err)
	}
	return nil
}
