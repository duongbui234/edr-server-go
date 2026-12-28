package integrationservice

// Kho của việc gửi lại bằng tay (06.22 mục 5 và 6.4). API tạo và huỷ lần gửi lại, mỗi việc
// cùng giao dịch với bản ghi kiểm toán của nó; goroutine gửi lại ghi tiến độ và kết thúc nó,
// và mọi câu ghi của nó kèm "state = 'running'" nên không đè được lệnh huỷ đã commit.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// Lý do API từ chối tạo hay huỷ một lần gửi lại.
var (
	errSIEMDisabled     = errors.New("SIEM đang tắt")
	errResendRunning    = errors.New("đang có một lần gửi lại")
	errGapUnusable      = errors.New("khoảng chưa gửi không gửi lại được")
	errResendNotFound   = errors.New("không có lần gửi lại đó")
	errResendNotRunning = errors.New("lần gửi lại đã kết thúc")
)

// newResend là một lần gửi lại sắp tạo.
type newResend struct {
	ID        uuid.UUID       // Cũng là stream của siem_sent.
	Actor     uuid.UUID       // Administrator tạo nó.
	TopicID   [16]byte        // ID topic hiện tại.
	Gap       uuid.UUID       // Khác Nil: gửi lại đúng khoảng này; các trường dưới lấy từ khoảng.
	From, To  time.Time       // Theo giờ: khoảng [From, To) trên topic.
	Start     map[int32]int64 // Offset bắt đầu đọc, mỗi partition một.
	End       map[int32]int64 // Offset dừng (không gồm nó), mỗi partition một.
	Truncated bool            // Xem siem.Range.Truncated.
}

// StartResend tạo lần gửi lại và bản ghi kiểm toán của nó trong một giao dịch.
//
// Tham số:
//   - job:   việc cần tạo; với job.Gap khác Nil, khoảng giờ và offset đọc từ khoảng đó.
//   - event: dựng bản ghi kiểm toán từ khoảng giờ thật của lần này.
//
// Trả errSIEMDisabled, errResendRunning, errGapUnusable (khoảng không có, còn mở, đã mất hay
// của topic khác), audit.ErrWrite, hoặc lỗi kho. Mọi lỗi đều không tạo gì.
func (s *Store) StartResend(ctx context.Context, job newResend, event func(from, to time.Time) audit.Event) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch tạo lần gửi lại: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// FOR UPDATE: lời lưu tắt hay đổi đích chạy cùng lúc phải xếp trước hẳn (lần này bị từ
	// chối) hoặc sau hẳn (nó thấy và huỷ lần này).
	var enabled bool
	err = tx.QueryRowContext(ctx, "SELECT enabled FROM siem_config WHERE id = 1 FOR UPDATE").Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !enabled {
		return errSIEMDisabled
	}
	if err != nil {
		return fmt.Errorf("đọc cấu hình để gửi lại: %w", err)
	}

	var gap uuid.NullUUID // NULL: theo khoảng giờ.
	from, to := job.From, job.To
	var start, end []byte
	if job.Gap != uuid.Nil {
		var topic uuid.UUID
		var closed, lost bool
		var toTime sql.NullTime
		err = tx.QueryRowContext(ctx, `SELECT topic_id, to_offsets IS NOT NULL, lost, from_offsets, COALESCE(to_offsets, '{}'), from_time, to_time
			FROM siem_gap WHERE id = $1`, job.Gap).Scan(&topic, &closed, &lost, &start, &end, &from, &toTime)
		if errors.Is(err, sql.ErrNoRows) || err == nil && (!closed || lost || topic != uuid.UUID(job.TopicID)) {
			return errGapUnusable
		}
		if err != nil {
			return fmt.Errorf("đọc khoảng cần gửi lại: %w", err)
		}
		gap, to = uuid.NullUUID{UUID: job.Gap, Valid: true}, toTime.Time
	} else {
		if start, err = json.Marshal(job.Start); err != nil {
			return fmt.Errorf("mã hoá chỗ bắt đầu gửi lại: %w", err)
		}
		if end, err = json.Marshal(job.End); err != nil {
			return fmt.Errorf("mã hoá điểm dừng gửi lại: %w", err)
		}
	}

	// ON CONFLICT: index siem_resend_one_running chỉ cho một lần running (Đ7).
	result, err := tx.ExecContext(ctx, `INSERT INTO siem_resend (id, gap_id, topic_id, from_time, to_time, state,
			start_offsets, end_offsets, next_offsets, truncated, requested_by, requested_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $7, $9, $10, clock_timestamp())
		ON CONFLICT DO NOTHING`,
		job.ID, gap, uuid.UUID(job.TopicID), from, to, contract.ResendRunning, string(start), string(end), job.Truncated, job.Actor)
	if err != nil {
		return fmt.Errorf("tạo lần gửi lại: %w", err)
	}
	if created, err := result.RowsAffected(); err != nil {
		return fmt.Errorf("tạo lần gửi lại: %w", err)
	} else if created == 0 {
		return errResendRunning
	}
	if err := s.audit.Write(ctx, tx, event(from, to)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("tạo lần gửi lại: %w", err)
	}
	return nil
}

// CancelResend huỷ lần gửi lại đang chạy và ghi kiểm toán trong một giao dịch. Trả
// errResendNotFound, errResendNotRunning, audit.ErrWrite hoặc lỗi kho.
func (s *Store) CancelResend(ctx context.Context, id uuid.UUID, event audit.Event) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch huỷ gửi lại: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE siem_resend SET state = $2, error_code = NULL, finished_at = clock_timestamp()
		WHERE id = $1 AND state = $3`, id, contract.ResendCancelled, contract.ResendRunning)
	if err != nil {
		return fmt.Errorf("huỷ lần gửi lại: %w", err)
	}
	if changed, err := result.RowsAffected(); err != nil {
		return fmt.Errorf("huỷ lần gửi lại: %w", err)
	} else if changed == 0 {
		var found bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM siem_resend WHERE id = $1)", id).Scan(&found); err != nil {
			return fmt.Errorf("tìm lần gửi lại: %w", err)
		}
		if found {
			return errResendNotRunning
		}
		return errResendNotFound
	}
	if err := s.audit.Write(ctx, tx, event); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("huỷ lần gửi lại: %w", err)
	}
	return nil
}

// stopResend huỷ lần gửi lại đang chạy vì lời lưu cấu hình (tắt, đổi đích), trong giao dịch
// của lời lưu. Không có lần nào thì không làm gì. Bản ghi kiểm toán là của lời lưu.
func stopResend(ctx context.Context, tx *sql.Tx, code string) error {
	_, err := tx.ExecContext(ctx, `UPDATE siem_resend SET state = $1, error_code = $2, finished_at = clock_timestamp()
		WHERE state = $3`, contract.ResendCancelled, code, contract.ResendRunning)
	if err != nil {
		return fmt.Errorf("dừng lần gửi lại đang chạy: %w", err)
	}
	return nil
}

// siemResend là lần gửi lại gần nhất như trang Tích hợp thấy.
type siemResend struct {
	ID        uuid.UUID    // ID của lần gửi lại.
	State     string       // Một hằng contract.Resend….
	From, To  time.Time    // Khoảng giờ được gửi lại.
	SentCount int64        // Số dòng đã ghi, không đếm bản gửi lại sau khi đứt.
	SentUntil sql.NullTime // Giờ trên topic của dòng cuối đã ghi; NULL khi chưa ghi dòng nào.
	ErrorCode string       // Vì sao huỷ hay hỏng, hoặc mã kết nối gần nhất khi đang thử lại; rỗng khi không có.
}

// LatestResend đọc lần gửi lại tạo gần nhất. found=false khi chưa có lần nào.
func (s *Store) LatestResend(ctx context.Context) (resend siemResend, found bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT id, state, from_time, to_time, sent_count, sent_until, COALESCE(error_code, '')
		FROM siem_resend ORDER BY requested_at DESC, id LIMIT 1`).
		Scan(&resend.ID, &resend.State, &resend.From, &resend.To, &resend.SentCount, &resend.SentUntil, &resend.ErrorCode)
	if errors.Is(err, sql.ErrNoRows) {
		return siemResend{}, false, nil
	}
	if err != nil {
		return siemResend{}, false, fmt.Errorf("đọc lần gửi lại gần nhất: %w", err)
	}
	return resend, true, nil
}

// Resends trả phần kho của goroutine gửi lại, đi trên pool chứ không trên kết nối giữ khoá.
func (s *SendStore) Resends() siem.ResendStore { return &resendStore{db: s.db, keyDir: s.keyDir} }

// resendStore cài đặt siem.ResendStore.
type resendStore struct {
	db     *sql.DB // Pool của role integration_service_runtime.
	keyDir string  // Thư mục tệp khoá, để mở khoá phía EDR ngay trước khi nối.
}

// Running đọc lần gửi lại đang chạy cùng cấu hình hiện tại, trong một câu nên cùng một thời
// điểm: đã commit lệnh huỷ hay đổi đích thì lần đọc sau thấy.
func (s *resendStore) Running(ctx context.Context) (siem.Resend, bool, error) {
	var job siem.Resend
	var config siemConfig
	var port int64
	var topic uuid.UUID
	var gap uuid.NullUUID
	var start, end, next []byte
	err := s.db.QueryRowContext(ctx, `SELECT r.id, r.gap_id, r.topic_id, r.from_time, r.to_time, r.truncated,
			r.start_offsets, r.end_offsets, r.next_offsets,
			c.host, c.port, c.min_severity, COALESCE(c.ca_pem, ''), COALESCE(c.client_cert_pem, ''),
			c.client_key_sealed, COALESCE(c.key_version, ''), c.enabled
		FROM siem_resend r JOIN siem_config c ON c.id = 1 WHERE r.state = $1`, contract.ResendRunning).
		Scan(&job.ID, &gap, &topic, &job.From, &job.To, &job.Truncated, &start, &end, &next,
			&config.Host, &port, &config.MinSeverity, &config.CAPEM, &config.CertPEM,
			&config.KeySealed, &config.KeyVersion, &config.Enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return siem.Resend{}, false, nil
	}
	if err != nil {
		return siem.Resend{}, false, fmt.Errorf("đọc lần gửi lại đang chạy: %w", err)
	}
	config.Port = uint16(port) // #nosec G115 -- CHECK của bảng giữ trong 1–65535.
	for _, offsets := range []struct {
		encoded []byte
		into    *map[int32]int64
	}{{start, &job.Start}, {end, &job.End}, {next, &job.Next}} {
		if err := json.Unmarshal(offsets.encoded, offsets.into); err != nil {
			return siem.Resend{}, false, fmt.Errorf("đọc offset của lần gửi lại: %w", err)
		}
	}
	job.TopicID = topic
	job.ByTime = !gap.Valid // Theo khoảng chưa gửi thì offset đã đúng, không lọc giờ.
	job.Enabled = config.Enabled
	job.MinSeverity = config.MinSeverity
	job.Destination = destinationOf(config)
	job.Target = targetOf(s.keyDir, config)
	return job, true, nil
}

// Discard bỏ dòng của mọi lần gửi lại không còn chạy.
func (s *resendStore) Discard(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM siem_sent s WHERE s.stream <> $1
		AND NOT EXISTS (SELECT 1 FROM siem_resend r WHERE r.id = s.stream AND r.state = $2)`, mainStream, contract.ResendRunning)
	if err != nil {
		return fmt.Errorf("bỏ dòng của lần gửi lại đã kết thúc: %w", err)
	}
	return nil
}

// Window tóm tắt dòng còn giữ của lần id.
func (s *resendStore) Window(ctx context.Context, id uuid.UUID) (map[int32]siem.Sent, error) {
	return sentByPartition(ctx, s.db, id)
}

// Save ghi một lô: chỗ đã tới và tiến độ, rồi dòng đã ghi. Chỉ ghi khi lần này còn chạy và
// kho còn đúng chỗ đang giữ.
func (s *resendStore) Save(ctx context.Context, batch siem.ResendBatch) (bool, error) {
	held, err := json.Marshal(batch.Held)
	if err != nil {
		return false, fmt.Errorf("mã hoá chỗ đang giữ: %w", err)
	}
	moved, err := json.Marshal(batch.Moved)
	if err != nil {
		return false, fmt.Errorf("mã hoá chỗ đã tới: %w", err)
	}
	var until any // NULL: lô không có dòng nào ghi lần đầu, giữ giá trị cũ.
	if !batch.Until.IsZero() {
		until = batch.Until
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("mở giao dịch ghi tiến độ gửi lại: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE siem_resend SET next_offsets = $2, sent_count = sent_count + $3,
			sent_until = COALESCE($4::timestamptz, sent_until)
		WHERE id = $1 AND state = $5 AND next_offsets = $6::jsonb`,
		batch.ID, string(moved), batch.Fresh, until, contract.ResendRunning, string(held))
	if err != nil {
		return false, fmt.Errorf("ghi tiến độ gửi lại: %w", err)
	}
	if changed, err := result.RowsAffected(); err != nil {
		return false, fmt.Errorf("ghi tiến độ gửi lại: %w", err)
	} else if changed == 0 {
		return false, nil
	}
	if batch.Written > 0 {
		if err := insertSent(ctx, tx, batch.ID, batch.Partition, batch.At, batch.From, batch.Next, batch.FirstAt); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("ghi tiến độ gửi lại: %w", err)
	}
	return true, nil
}

// Confirm ghi một lần đóng sạch của lần id và xoá mã lỗi đang hiện.
func (s *resendStore) Confirm(ctx context.Context, id uuid.UUID, at time.Time, next map[int32]int64, keep time.Duration) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch xác nhận dòng gửi lại: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := confirmSent(ctx, tx, id, at, next, keep); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE siem_resend SET error_code = NULL WHERE id = $1 AND state = $2",
		id, contract.ResendRunning); err != nil {
		return fmt.Errorf("xoá mã lỗi của lần gửi lại: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("xác nhận dòng gửi lại: %w", err)
	}
	return nil
}

// Retrying ghi mã lỗi kết nối gần nhất của lần đang chạy.
func (s *resendStore) Retrying(ctx context.Context, id uuid.UUID, code string) error {
	if _, err := s.db.ExecContext(ctx, "UPDATE siem_resend SET error_code = $2 WHERE id = $1 AND state = $3",
		id, code, contract.ResendRunning); err != nil {
		return fmt.Errorf("ghi mã lỗi của lần gửi lại: %w", err)
	}
	return nil
}

// Finish kết thúc lần id: code rỗng là done, khác rỗng là failed. done đòi không còn dòng
// nào chưa được xác nhận, và đánh dấu khoảng đã gửi lại. gone đánh dấu khoảng đó đã mất.
func (s *resendStore) Finish(ctx context.Context, id uuid.UUID, at time.Time, code string, gone bool) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("mở giao dịch kết thúc gửi lại: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	state := contract.ResendDone
	if code != "" {
		state = contract.ResendFailed
	}
	var gap uuid.NullUUID
	err = tx.QueryRowContext(ctx, `UPDATE siem_resend SET state = $2, error_code = NULLIF($3, ''), finished_at = $4
		WHERE id = $1 AND state = $5
		AND ($2 <> $6 OR NOT EXISTS (SELECT 1 FROM siem_sent WHERE stream = $1 AND NOT confirmed))
		RETURNING gap_id`, id, state, code, at, contract.ResendRunning, contract.ResendDone).Scan(&gap)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("kết thúc lần gửi lại: %w", err)
	}
	if gap.Valid && state == contract.ResendDone {
		if _, err := tx.ExecContext(ctx, "UPDATE siem_gap SET resent = true WHERE id = $1", gap.UUID); err != nil {
			return false, fmt.Errorf("đánh dấu khoảng đã gửi lại: %w", err)
		}
	}
	// Topic không còn bản nào của khoảng: nút "Gửi lại" của nó chỉ có thể hỏng, hiện là đã mất.
	if gap.Valid && gone {
		if _, err := tx.ExecContext(ctx, "UPDATE siem_gap SET lost = true WHERE id = $1 AND NOT resent", gap.UUID); err != nil {
			return false, fmt.Errorf("đánh dấu khoảng đã mất: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM siem_sent WHERE stream = $1", id); err != nil {
		return false, fmt.Errorf("bỏ dòng của lần gửi lại: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("kết thúc lần gửi lại: %w", err)
	}
	return true, nil
}
