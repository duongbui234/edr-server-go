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

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
)

// senderLock là số của khoá tư vấn (advisory lock) "chỉ một bản gửi SIEM". Khoá tư vấn
// thuộc riêng database, nên chỉ cần khác các khoá tư vấn khác của dịch vụ này.
const senderLock = 0x45445253494d01 // "EDRSIM" + 1.

// mainStream là stream của luồng chính trong siem_sent; lần gửi lại dùng ID của nó.
var mainStream = uuid.Nil

// connectionSIEM là tên kết nối trong alert_outbox, thành giá trị thực thể của cảnh báo.
const connectionSIEM = "siem"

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
	conn   *sql.Conn // Kết nối đang giữ advisory lock.
	keyDir string    // Thư mục khoá mã hoá bí mật, để mở khoá riêng phía EDR lúc nối.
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
		Enabled: config.Enabled,
		Active:  active,
		// Lần bật chưa áp cũng còn chờ khi cấu hình đã tắt lại: phải áp nó trước rồi mới tắt,
		// nếu không bản tin từ chỗ bắt đầu của nó không vào khoảng nào.
		Pending:     enableSeq > applied || !config.Enabled && active,
		MinSeverity: config.MinSeverity,
		Destination: destinationOf(config),
		Positions:   map[int32]int64{},
		Target:      targetOf(s.keyDir, config),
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

// destinationOf là dấu của đích và chứng chỉ trong cấu hình: đổi thì kết nối đang mở không
// còn đúng. Khoá đã mã hoá đổi mỗi lần nạp lại, nên nạp chứng chỉ mới cũng là đích mới.
func destinationOf(config siemConfig) string {
	return digest(config.Host + "\x00" + strconv.Itoa(int(config.Port)) + "\x00" + config.CAPEM + "\x00" +
		config.CertPEM + "\x00" + string(config.KeySealed))
}

// Apply làm việc tắt còn nợ rồi áp lần bật mới, trong một giao dịch (mục 6.1).
func (s *sendSession) Apply(ctx context.Context, at time.Time, stop siem.Stop) error {
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch áp bật, tắt: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var enabled, active bool
	var enableSeq, applied int64
	var topic uuid.NullUUID // NULL khi chưa bật lần nào.
	var offsets []byte      // start_offsets của lần bật gần nhất.
	err = tx.QueryRowContext(ctx, `SELECT c.enabled, c.enable_seq, c.start_topic_id, c.start_offsets,
			COALESCE(s.applied_enable_seq, 0), COALESCE(s.active, false)
		FROM siem_config c LEFT JOIN siem_status s ON s.id = 1 WHERE c.id = 1`).
		Scan(&enabled, &enableSeq, &topic, &offsets, &applied, &active)
	if err != nil {
		return fmt.Errorf("đọc lần bật cần áp: %w", err)
	}
	unapplied := enableSeq > applied
	// Tắt rồi bật lại nhanh hơn luồng kịp thấy vẫn làm việc tắt trước.
	if active && (!enabled || unapplied) {
		if err := stopStream(ctx, tx, at, stop); err != nil {
			return err
		}
	}
	if unapplied {
		if err := startStream(ctx, tx, at, enableSeq, topic.UUID, offsets, stop.Starts); err != nil {
			return err
		}
		if !enabled {
			// Bật rồi tắt lại mà luồng chưa kịp chạy: mọi bản từ chỗ bắt đầu chưa được gửi.
			// Chưa ghi dòng nào sau lần bật nên không có gì để hỏi thêm (siem.Stop rỗng).
			if err := stopStream(ctx, tx, at, siem.Stop{}); err != nil {
				return err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("áp bật, tắt: %w", err)
	}
	return nil
}

// stopStream là việc tắt: ghi khoảng chưa gửi (đang mở) rồi mới bỏ các dòng còn chờ xác
// nhận, và đánh dấu luồng đã dừng.
//
// Điểm đầu của khoảng ở mỗi partition là offset nhỏ nhất SIEM có thể thiếu: dòng chưa được
// xác nhận; khi lần đóng không sạch thì mọi dòng còn giữ (gồm 5 phút trước lúc đứt); không
// còn dòng nào thì vị trí đang đọc. Lấy rộng hơn chỉ làm lần gửi lại trùng ID.
func stopStream(ctx context.Context, tx *sql.Tx, at time.Time, stop siem.Stop) error {
	rows, err := tx.QueryContext(ctx, `SELECT p.partition, p.topic_id,
			LEAST(p.next_offset, min(s.from_offset) FILTER (WHERE NOT s.confirmed OR NOT $2)),
			min(s.first_at) FILTER (WHERE NOT s.confirmed OR NOT $2)
		FROM siem_position p LEFT JOIN siem_sent s ON s.stream = $1 AND s.partition = p.partition
		GROUP BY p.partition, p.topic_id, p.next_offset`, mainStream, stop.Clean)
	if err != nil {
		return fmt.Errorf("đọc chỗ bắt đầu khoảng chưa gửi: %w", err)
	}
	defer func() { _ = rows.Close() }()
	from := map[int32]int64{}
	var topic uuid.UUID
	first := stop.Since // Giờ bản đầu tiên chưa gửi; zero khi chưa biết.
	for rows.Next() {
		var partition int32
		var offset int64
		var since sql.NullTime // NULL khi partition không còn dòng nào phải tính.
		if err := rows.Scan(&partition, &topic, &offset, &since); err != nil {
			return fmt.Errorf("đọc chỗ bắt đầu khoảng chưa gửi: %w", err)
		}
		from[partition] = offset
		if since.Valid && (first.IsZero() || since.Time.Before(first)) {
			first = since.Time
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("đọc chỗ bắt đầu khoảng chưa gửi: %w", err)
	}
	if len(from) > 0 {
		encoded, err := json.Marshal(from) // {"0": 100}, cùng khuôn với start_offsets.
		if err != nil {
			return fmt.Errorf("mã hoá khoảng chưa gửi: %w", err)
		}
		// Không biết bản đầu thì lấy giờ người dùng tắt. ON CONFLICT: khoảng đang mở từ trước
		// bắt đầu sớm hơn nên giữ nó.
		var known any // NULL thì câu lấy disabled_at.
		if !first.IsZero() {
			known = first
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO siem_gap (id, topic_id, from_offsets, from_time)
			SELECT $1, $2, $3, COALESCE($4::timestamptz, disabled_at, $5) FROM siem_config WHERE id = 1
			ON CONFLICT DO NOTHING`, uuid.New(), topic, string(encoded), known, at); err != nil {
			return fmt.Errorf("ghi khoảng chưa gửi: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM siem_sent WHERE stream = $1", mainStream); err != nil {
		return fmt.Errorf("bỏ dòng chờ xác nhận: %w", err)
	}
	// Tắt là kết thúc đợt hỏng đang có: down_since và hai cờ đã báo về không.
	if _, err := tx.ExecContext(ctx, `UPDATE siem_status SET active = false, connected = false, up_since = NULL, down_since = NULL,
		alerted_unreachable = false, alerted_backlog = false, fault = NULL, updated_at = $1 WHERE id = 1`, at); err != nil {
		return fmt.Errorf("ghi luồng đã dừng: %w", err)
	}
	return nil
}

// startStream đóng khoảng chưa gửi đang mở ở chỗ bắt đầu của lần bật, rồi đặt vị trí:
// "chỉ gửi từ lúc bật".
//
// Tham số:
//   - seq:     enable_seq của lần bật.
//   - topic:   ID topic lúc bật.
//   - offsets: start_offsets, JSON {"partition": offset}.
//   - oldest:  offset của bản cũ nhất còn trên topic (siem.Stop.Starts); nil khi không biết.
func startStream(ctx context.Context, tx *sql.Tx, at time.Time, seq int64, topic uuid.UUID, offsets []byte,
	oldest map[int32]int64,
) error {
	var start map[int32]int64
	if err := json.Unmarshal(offsets, &start); err != nil {
		return fmt.Errorf("đọc start_offsets: %w", err)
	}
	if err := closeGap(ctx, tx, topic, start, oldest); err != nil {
		return err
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

// closeGap đóng khoảng đang mở ở start, chỗ lần bật bắt đầu gửi, và đánh dấu lost mọi
// khoảng của một topic không còn nữa. Khoảng không có bản nào thì xoá.
func closeGap(ctx context.Context, tx *sql.Tx, topic uuid.UUID, start, oldest map[int32]int64) error {
	var id, gapTopic uuid.UUID
	var encoded []byte
	err := tx.QueryRowContext(ctx, "SELECT id, topic_id, from_offsets FROM siem_gap WHERE to_offsets IS NULL").
		Scan(&id, &gapTopic, &encoded)
	switch {
	case errors.Is(err, sql.ErrNoRows): // Lần bật đầu tiên: chưa có gì để đóng.
	case err != nil:
		return fmt.Errorf("đọc khoảng đang mở: %w", err)
	default:
		var from map[int32]int64
		if err := json.Unmarshal(encoded, &from); err != nil {
			return fmt.Errorf("đọc from_offsets: %w", err)
		}
		// Cuối topic lúc bật thấp hơn chỗ khoảng bắt đầu: topic cùng ID đã mất phần đuôi trong
		// lúc tắt. Offset từ đó không còn chỉ đúng bản tin, nên xử lý như topic tạo lại; nếu
		// không, khoảng trông như rỗng, bị xoá và các bản ghi vào chỗ đó không ai biết.
		intact := gapTopic == topic
		for partition, offset := range from {
			if end, ok := start[partition]; ok && end < offset {
				intact = false
			}
		}
		if err := settleGap(ctx, tx, id, intact, from, topic, start, oldest); err != nil {
			return err
		}
	}
	// Khoảng đã đóng của topic cũ không gửi lại được nữa.
	if _, err := tx.ExecContext(ctx, "UPDATE siem_gap SET lost = true WHERE topic_id <> $1 AND NOT lost AND NOT resent", topic); err != nil {
		return fmt.Errorf("đánh dấu khoảng của topic cũ: %w", err)
	}
	return nil
}

// settleGap đóng một khoảng đang mở. intact=false: trong lúc tắt topic bị tạo lại hay mất
// phần đuôi, nên phần cũ của khoảng đã mất, còn những gì đang có trên topic (từ oldest tới
// start) là một khoảng gửi lại được.
func settleGap(ctx context.Context, tx *sql.Tx, id uuid.UUID, intact bool, from map[int32]int64, topic uuid.UUID,
	start, oldest map[int32]int64,
) error {
	// Giờ đóng là enabled_at, giờ người dùng bật lại; chỉ để hiện.
	const enabledAt = "(SELECT enabled_at FROM siem_config WHERE id = 1)"
	if intact {
		to := map[int32]int64{}
		empty := true // Không partition nào có bản giữa hai lần.
		for partition, offset := range from {
			to[partition] = offset
			if next, ok := start[partition]; ok && next > offset {
				to[partition], empty = next, false
			}
		}
		if empty {
			if _, err := tx.ExecContext(ctx, "DELETE FROM siem_gap WHERE id = $1", id); err != nil {
				return fmt.Errorf("bỏ khoảng rỗng: %w", err)
			}
			return nil
		}
		encoded, err := json.Marshal(to)
		if err != nil {
			return fmt.Errorf("mã hoá điểm cuối khoảng: %w", err)
		}
		if _, err := tx.ExecContext(ctx, "UPDATE siem_gap SET to_offsets = $2, to_time = "+enabledAt+" WHERE id = $1", id, string(encoded)); err != nil {
			return fmt.Errorf("đóng khoảng chưa gửi: %w", err)
		}
		return nil
	}
	if _, err := tx.ExecContext(ctx, "UPDATE siem_gap SET lost = true, to_offsets = from_offsets, to_time = "+enabledAt+" WHERE id = $1", id); err != nil {
		return fmt.Errorf("đóng khoảng của topic cũ: %w", err)
	}
	first := map[int32]int64{} // Bản cũ nhất đang có; partition không biết thì 0.
	recorded := false
	for partition, next := range start {
		first[partition] = min(oldest[partition], next)
		recorded = recorded || next > first[partition]
	}
	if !recorded {
		return nil // Topic không có bản nào trước lúc bật.
	}
	begin, err := json.Marshal(first)
	if err != nil {
		return fmt.Errorf("mã hoá khoảng của topic mới: %w", err)
	}
	end, err := json.Marshal(start)
	if err != nil {
		return fmt.Errorf("mã hoá khoảng của topic mới: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO siem_gap (id, topic_id, from_offsets, to_offsets, from_time, to_time)
		SELECT $1, $2, $3, $4, COALESCE(disabled_at, enabled_at), enabled_at FROM siem_config WHERE id = 1`,
		uuid.New(), topic, string(begin), string(end)); err != nil {
		return fmt.Errorf("ghi khoảng của topic mới: %w", err)
	}
	return nil
}

// Window tóm tắt siem_sent của luồng chính theo partition (mục 6.2, chỗ bắt đầu phiên).
func (s *sendSession) Window(ctx context.Context) (siem.Window, error) {
	var window siem.Window
	var lastSent sql.NullTime
	err := s.conn.QueryRowContext(ctx, "SELECT last_sent_at FROM siem_status WHERE id = 1").Scan(&lastSent)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return siem.Window{}, fmt.Errorf("đọc giờ gửi gần nhất: %w", err)
	}
	window.LastSentAt = lastSent.Time // Zero khi chưa gửi lần nào.
	if window.Partitions, err = sentByPartition(ctx, s.conn, mainStream); err != nil {
		return siem.Window{}, err
	}
	return window, nil
}

// querier là phần đọc chung của *sql.DB và *sql.Conn.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// sentByPartition tóm tắt dòng còn giữ của một luồng (luồng chính hay một lần gửi lại).
func sentByPartition(ctx context.Context, db querier, stream uuid.UUID) (map[int32]siem.Sent, error) {
	// Mọi dòng còn trong bảng đều phải gửi lại khi mở phiên mới: chưa xác nhận, hoặc đã xác
	// nhận nhưng còn trong cửa sổ Q15 ở lần đóng sạch gần nhất (Confirm đã bỏ dòng cũ hơn).
	rows, err := db.QueryContext(ctx, `SELECT partition, min(from_offset),
			COALESCE(min(from_offset) FILTER (WHERE NOT confirmed), -1), min(first_at) FILTER (WHERE NOT confirmed)
		FROM siem_sent WHERE stream = $1 GROUP BY partition`, stream)
	if err != nil {
		return nil, fmt.Errorf("đọc dòng đã gửi: %w", err)
	}
	defer func() { _ = rows.Close() }()
	partitions := map[int32]siem.Sent{}
	for rows.Next() {
		var partition int32
		var sent siem.Sent
		var since sql.NullTime // NULL khi mọi dòng của partition đã xác nhận.
		if err := rows.Scan(&partition, &sent.Oldest, &sent.Unconfirmed, &since); err != nil {
			return nil, fmt.Errorf("đọc dòng đã gửi: %w", err)
		}
		sent.UnconfirmedAt = since.Time
		partitions[partition] = sent
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc dòng đã gửi: %w", err)
	}
	return partitions, nil
}

// Confirm ghi một lần đóng sạch bằng hai câu của mục 6.3 cho từng partition.
func (s *sendSession) Confirm(ctx context.Context, at time.Time, next map[int32]int64, keep time.Duration) error {
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch xác nhận dòng: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := confirmSent(ctx, tx, mainStream, at, next, keep); err != nil {
		return err
	}
	// Đồng hồ bị chỉnh lùi sau một lần lỗi thì last_error_at nằm ở tương lai, và lần đóng sạch nào cũng
	// bị coi là xảy ra trước lỗi đó (mục 8). Kéo về giờ này. Cột NULL thì giữ NULL: điều kiện sai.
	if _, err := tx.ExecContext(ctx, `UPDATE siem_status SET last_clean_close_at = $1,
		last_error_at = CASE WHEN last_error_at > $1 THEN $1 ELSE last_error_at END, updated_at = $1 WHERE id = 1`, at); err != nil {
		return fmt.Errorf("ghi giờ đóng sạch: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("xác nhận dòng đã gửi: %w", err)
	}
	return nil
}

// confirmSent đánh dấu xác nhận mọi dòng của stream nằm hẳn trước next rồi bỏ những dòng trong
// số đó đã cũ hơn keep, cho một lần đóng sạch lúc at. next là chỗ đã ghi tới trên các kết nối vừa
// đóng sạch, nhỏ hơn vị trí trong kho khi đang gửi lại dở.
func confirmSent(ctx context.Context, tx *sql.Tx, stream uuid.UUID, at time.Time, next map[int32]int64, keep time.Duration) error {
	for partition, offset := range next {
		// Chỉ dòng nằm hẳn trước chỗ đã ghi tới: dòng của kết nối trước mà chưa gửi lại hết
		// (to_offset lớn hơn) phải ở lại.
		if _, err := tx.ExecContext(ctx, "UPDATE siem_sent SET confirmed = true WHERE stream = $1 AND partition = $2 AND to_offset <= $3",
			stream, partition, offset); err != nil {
			return fmt.Errorf("xác nhận dòng đã gửi: %w", err)
		}
		// Chỉ bỏ dòng vừa đã xác nhận, vừa cũ hơn cửa sổ gửi lại, vừa nằm hẳn trước chỗ đã ghi tới.
		// Dòng đã xác nhận mà lượt gửi lại dở chưa tới (to_offset lớn hơn) còn phải gửi lại: bỏ nó thì
		// tắt lúc này không đưa nó vào khoảng chưa gửi, và đứt lần nữa cũng không gửi lại nó.
		if _, err := tx.ExecContext(ctx, `DELETE FROM siem_sent WHERE stream = $1 AND partition = $2 AND confirmed
			AND written_at < $3 AND to_offset <= $4`, stream, partition, at.Add(-keep), offset); err != nil {
			return fmt.Errorf("dọn dòng đã xác nhận: %w", err)
		}
	}
	return nil
}

// Reset ghi mọi việc của một lần đặt lại trong một giao dịch: chết giữa chừng thì hoặc
// chưa có gì đổi (lần kiểm sau làm lại), hoặc khoảng mất và cảnh báo đã nằm trong kho
// cùng vị trí mới.
func (s *sendSession) Reset(ctx context.Context, at time.Time, reset siem.Reset) error {
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch đặt lại vị trí: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	topic := uuid.UUID(reset.TopicID)
	for partition, next := range reset.Positions {
		// Đặt thẳng, không qua GREATEST: topic ngắn lại thì vị trí phải lùi được.
		if _, err := tx.ExecContext(ctx, `INSERT INTO siem_position (partition, topic_id, next_offset) VALUES ($1, $2, $3)
			ON CONFLICT (partition) DO UPDATE SET topic_id = EXCLUDED.topic_id, next_offset = EXCLUDED.next_offset`,
			partition, topic, next); err != nil {
			return fmt.Errorf("đặt lại vị trí: %w", err)
		}
	}
	// Mọi dòng vị trí phải thuộc một topic, kể cả partition không đổi offset.
	if _, err := tx.ExecContext(ctx, "UPDATE siem_position SET topic_id = $1", topic); err != nil {
		return fmt.Errorf("ghi ID topic mới: %w", err)
	}
	for _, partition := range reset.Drop {
		if _, err := tx.ExecContext(ctx, "DELETE FROM siem_sent WHERE stream = $1 AND partition = $2", mainStream, partition); err != nil {
			return fmt.Errorf("bỏ dòng chờ xác nhận: %w", err)
		}
	}
	for partition, below := range reset.TrimBelow {
		if _, err := tx.ExecContext(ctx, "DELETE FROM siem_sent WHERE stream = $1 AND partition = $2 AND to_offset <= $3",
			mainStream, partition, below); err != nil {
			return fmt.Errorf("bỏ dòng mà topic đã xoá: %w", err)
		}
		// Dòng vắt ngang chỗ cắt: phần còn trên topic vẫn phải gửi lại được.
		if _, err := tx.ExecContext(ctx, "UPDATE siem_sent SET from_offset = $3 WHERE stream = $1 AND partition = $2 AND from_offset < $3",
			mainStream, partition, below); err != nil {
			return fmt.Errorf("kẹp dòng theo đầu topic: %w", err)
		}
	}
	// Khoảng chưa gửi của topic cũ không gửi lại được nữa (mục 5).
	if _, err := tx.ExecContext(ctx, "UPDATE siem_gap SET lost = true WHERE topic_id <> $1 AND to_offsets IS NOT NULL AND NOT lost AND NOT resent",
		topic); err != nil {
		return fmt.Errorf("đánh dấu khoảng của topic cũ: %w", err)
	}
	if gap := reset.Gap; gap != nil {
		from, err := json.Marshal(gap.From) // {"0": 100}, cùng khuôn với start_offsets.
		if err != nil {
			return fmt.Errorf("mã hoá khoảng đã mất: %w", err)
		}
		to, err := json.Marshal(gap.To)
		if err != nil {
			return fmt.Errorf("mã hoá khoảng đã mất: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO siem_gap (id, topic_id, from_offsets, to_offsets, from_time, to_time, lost)
			VALUES ($1, $2, $3, $4, $5, $6, true)`, uuid.New(), uuid.UUID(gap.TopicID), from, to, gap.Since, at); err != nil {
			return fmt.Errorf("ghi khoảng đã mất: %w", err)
		}
	}
	if reset.Alert {
		if err := queueAlert(ctx, tx, alertcontract.KindSIEMBacklog, at); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE siem_status SET updated_at = $1 WHERE id = 1", at); err != nil {
		return fmt.Errorf("ghi nhịp của luồng gửi: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("đặt lại vị trí: %w", err)
	}
	return nil
}

// insertSent ghi đoạn [from, next) vừa ghi lên kết nối vào siem_sent, cho luồng chính lẫn
// lần gửi lại. Câu của mục 6.2: mỗi luồng tối đa một dòng một giây.
//
// Tham số:
//   - stream:    mainStream, hay ID của lần gửi lại.
//   - partition: partition của đoạn.
//   - at:        giờ ghi.
//   - from:      offset bản đầu của đoạn.
//   - next:      offset ngay sau bản cuối của đoạn.
//   - firstAt:   giờ trên topic của bản ở from.
//
// Phần của đoạn mà một lần đóng sạch đã xác nhận (nằm trước to_offset lớn nhất của các dòng
// confirmed) không được ghi lại: nó đang được gửi lại theo cửa sổ 5 phút, ghi lại thì cửa sổ
// bắt đầu lại từ đầu. Khi kết nối đứt dày hơn 5 phút một lần, điểm gửi lại sẽ đứng yên, cảnh
// báo mới không còn tới và lần gửi lại không bao giờ xong (mục 6.3). Phần chưa từng được xác
// nhận vẫn được ghi, với giờ của lần gửi này.
//
// Hàm gộp không có GROUP BY luôn cho một dòng, kể cả khi bảng trống (max là NULL, COALESCE
// thành 0); HAVING bỏ dòng đó khi cả đoạn đã được xác nhận. first_at giữ của bản ở from: cũ
// hơn thật một chút, tức nói tuổi phần chờ dài hơn, không ngắn hơn.
func insertSent(ctx context.Context, tx *sql.Tx, stream uuid.UUID, partition int32, at time.Time, from, next int64, firstAt time.Time) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO siem_sent (stream, partition, written_at, from_offset, to_offset, first_at)
		SELECT $1::uuid, $2::integer, date_trunc('second', $3::timestamptz),
		  GREATEST($4::bigint, COALESCE(max(to_offset), 0)), $5::bigint, $6::timestamptz
		FROM siem_sent WHERE stream = $1::uuid AND partition = $2::integer AND confirmed
		HAVING GREATEST($4::bigint, COALESCE(max(to_offset), 0)) < $5::bigint
		ON CONFLICT (stream, partition, written_at) DO UPDATE SET
		  from_offset = LEAST(siem_sent.from_offset, EXCLUDED.from_offset),
		  to_offset = GREATEST(siem_sent.to_offset, EXCLUDED.to_offset),
		  first_at = LEAST(siem_sent.first_at, EXCLUDED.first_at),
		  confirmed = false`,
		stream, partition, at, from, next, firstAt); err != nil {
		return fmt.Errorf("ghi dòng đã gửi: %w", err)
	}
	return nil
}

// Commit ghi dòng đã ghi lên kết nối, dời vị trí và cập nhật tình trạng trong một giao
// dịch (mục 6.2 bước 4). siem_sent là chỗ luồng dựa vào để gửi lại sau khi đứt.
func (s *sendSession) Commit(ctx context.Context, batch siem.Batch) (bool, error) {
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("mở giao dịch ghi nhận lô đã gửi: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if batch.Written > 0 {
		if err := insertSent(ctx, tx, mainStream, batch.Partition, batch.At, batch.From, batch.Next, batch.FirstAt); err != nil {
			return false, err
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
