package integrationservice

// Câu SQL của cấu hình máy chủ email, tình trạng gửi, thăm dò và theo dõi (LLD 06.22 mục
// 20, 24 và 26). Mọi mốc giờ đem so với nhau đều do đồng hồ của dịch vụ cấp qua tham số,
// không lấy clock_timestamp() của PostgreSQL.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// selectSmtpConfig là các cột đọc của cấu hình máy chủ email, theo thứ tự scanSmtpConfig đọc.
const selectSmtpConfig = `SELECT version, host, port, tls_mode, COALESCE(ca_pem, ''), COALESCE(username, ''),
	password_sealed, COALESCE(key_version, ''), from_address, enabled, updated_at FROM smtp_config WHERE id = 1`

// scanSmtpConfig đọc dòng cấu hình; found=false khi chưa khai.
func scanSmtpConfig(row *sql.Row) (smtpConfig, bool, error) {
	var c smtpConfig
	var version, port int64
	err := row.Scan(&version, &c.Host, &port, &c.TLSMode, &c.CAPEM, &c.Username,
		&c.PasswordSealed, &c.KeyVersion, &c.FromAddress, &c.Enabled, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return smtpConfig{}, false, nil
	}
	if err != nil {
		return smtpConfig{}, false, fmt.Errorf("đọc cấu hình máy chủ email: %w", err)
	}
	c.Version, c.Port = uint64(version), uint16(port) // #nosec G115 -- CHECK của bảng giữ version ≥ 1 và port trong 1–65535.
	return c, true, nil
}

// SmtpConfig đọc cấu hình máy chủ email. found=false khi chưa ai khai.
func (s *Store) SmtpConfig(ctx context.Context) (config smtpConfig, found bool, err error) {
	return scanSmtpConfig(s.db.QueryRowContext(ctx, selectSmtpConfig))
}

// SaveSmtpConfig lưu cấu hình và bản ghi kiểm toán của nó trong một giao dịch, khi người
// lưu dựa trên đúng bản đang có, và xoá các mốc hỏng của cấu hình cũ (mục 24).
//
// Tham số:
//   - expected: version người dùng đang sửa; 0 khi khai lần đầu.
//   - actor:    ID tài khoản đã xác thực, ghi vào updated_by.
//   - at:       giờ của dịch vụ, ghi vào updated_at; vòng theo dõi tính "kẹt từ lúc nào" từ nó.
//   - apply:    dựng cấu hình mới và bản ghi kiểm toán từ cấu hình đang có (nil khi chưa
//     khai), chạy khi dòng đang bị khoá.
//
// Trả version mới; errVersionConflict khi người khác đã lưu; lỗi của apply nguyên vẹn;
// audit.ErrWrite khi không ghi được kiểm toán. Mọi lỗi đều để cấu hình không đổi.
func (s *Store) SaveSmtpConfig(ctx context.Context, expected uint64, actor uuid.UUID, at time.Time,
	apply func(current *smtpConfig) (smtpConfig, audit.Event, error),
) (uint64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("mở giao dịch lưu máy chủ email: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.

	// FOR UPDATE: người lưu thứ hai chờ ở đây rồi đọc được version mới và bị từ chối.
	current, found, err := scanSmtpConfig(tx.QueryRowContext(ctx, selectSmtpConfig+" FOR UPDATE"))
	if err != nil {
		return 0, err
	}
	if found && current.Version != expected || !found && expected != 0 {
		return 0, errVersionConflict
	}
	var existing *smtpConfig
	if found {
		existing = &current
	}
	next, event, err := apply(existing)
	if err != nil {
		return 0, err
	}
	version := expected + 1
	statement := `UPDATE smtp_config SET version = $1, host = $2, port = $3, tls_mode = $4, ca_pem = NULLIF($5, ''),
		username = NULLIF($6, ''), password_sealed = $7, key_version = NULLIF($8, ''), from_address = $9,
		enabled = $10, updated_at = $11, updated_by = $12 WHERE id = 1`
	if !found {
		// Lần khai đầu chưa có dòng để khoá: hai người cùng khai thì ON CONFLICT làm người
		// sau không chèn được gì.
		statement = `INSERT INTO smtp_config (version, host, port, tls_mode, ca_pem, username, password_sealed,
			key_version, from_address, enabled, updated_at, updated_by)
			VALUES ($1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''), $7, NULLIF($8, ''), $9, $10, $11, $12)
			ON CONFLICT (id) DO NOTHING`
	}
	result, err := tx.ExecContext(ctx, statement, int64(version), next.Host, int(next.Port), next.TLSMode, // #nosec G115 -- tăng một từ giá trị bigint đang có.
		next.CAPEM, next.Username, next.PasswordSealed, next.KeyVersion, next.FromAddress, next.Enabled, at, actor)
	if err != nil {
		return 0, fmt.Errorf("ghi cấu hình máy chủ email: %w", err)
	}
	if changed, err := result.RowsAffected(); err != nil {
		return 0, fmt.Errorf("ghi cấu hình máy chủ email: %w", err)
	} else if changed == 0 {
		return 0, errVersionConflict
	}
	// smtp_reconfigured: mốc hỏng thuộc cấu hình cũ, giữ lại thì tắt rồi bật lại là báo "hỏng"
	// oan. last_probe_at NULL: thăm dò ngay.
	if _, err := tx.ExecContext(ctx, `UPDATE smtp_status
		SET link_failing_since = NULL, delivery_failing_since = NULL, last_probe_at = NULL WHERE id = 1`); err != nil {
		return 0, fmt.Errorf("xoá mốc hỏng của cấu hình cũ: %w", err)
	}
	if err := s.audit.Write(ctx, tx, event); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("lưu cấu hình máy chủ email: %w", err)
	}
	return version, nil
}

// smtpStatus là phần tình trạng gửi email mà trang Tích hợp đọc.
type smtpStatus struct {
	LastSuccessAt sql.NullTime // Lần gần nhất máy chủ nhận một thư.
	FailingSince  sql.NullTime // Gửi đang hỏng từ lúc nào; NULL khi khoẻ.
	LastErrorCode string       // Mã ở mục 21.2; rỗng khi chưa lỗi lần nào.
	LastErrorAt   sql.NullTime // Giờ của mã trên.
	UpdatedAt     time.Time    // Nhịp của vòng theo dõi.
}

// SmtpStatus đọc dòng tình trạng; dòng luôn có từ migration.
func (s *Store) SmtpStatus(ctx context.Context) (smtpStatus, error) {
	var out smtpStatus
	err := s.db.QueryRowContext(ctx, `SELECT last_success_at, failing_since, last_error_code, last_error_at, updated_at
		FROM smtp_status WHERE id = 1`).
		Scan(&out.LastSuccessAt, &out.FailingSince, &out.LastErrorCode, &out.LastErrorAt, &out.UpdatedAt)
	if err != nil {
		return smtpStatus{}, fmt.Errorf("đọc tình trạng gửi email: %w", err)
	}
	return out, nil
}

// emailCounts là số liệu hàng chờ và lịch sử gần của trang Tích hợp.
type emailCounts struct {
	Waiting int64        // Số thư đang chờ: số cặp còn mục pending.
	Oldest  sql.NullTime // Mục pending cũ nhất; NULL khi không còn mục nào.
	Failed  int64        // Thư "không gửi được" đóng từ mốc đã cho.
}

// EmailCounts đếm thư đang chờ và thư hỏng đóng từ since. Một thư là các mục cùng lượt
// đóng của một cặp và cùng loại (thư cảnh báo hay thư báo), nên đếm theo nhóm chứ không theo
// mục, khớp số dòng của lịch sử.
func (s *Store) EmailCounts(ctx context.Context, since time.Time) (emailCounts, error) {
	var out emailCounts
	err := s.db.QueryRowContext(ctx, `SELECT count(DISTINCT (rule_id, address, notice_group IS NOT NULL)), min(created_at)
		FROM email_item WHERE state = 'pending'`).Scan(&out.Waiting, &out.Oldest)
	if err != nil {
		return emailCounts{}, fmt.Errorf("đếm thư đang chờ: %w", err)
	}
	err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT FROM email_item
		WHERE state = 'failed' AND finished_at >= $1
		GROUP BY finished_at, send_id, rule_id, address, notice_group IS NOT NULL) AS f`, since).
		Scan(&out.Failed)
	if err != nil {
		return emailCounts{}, fmt.Errorf("đếm thư không gửi được: %w", err)
	}
	return out, nil
}

// ClaimSmtpProbe giành lượt thăm dò khi đã 5 phút từ lượt trước hoặc vừa lưu cấu hình.
// Một dòng đổi nghĩa là lượt này của bản gọi. Mốc ở tương lai do đồng hồ lùi không chặn
// thăm dò.
func (s *Store) ClaimSmtpProbe(ctx context.Context, now time.Time) (bool, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE smtp_status SET last_probe_at = $1
		WHERE id = 1 AND (last_probe_at IS NULL OR last_probe_at <= $1::timestamptz - interval '5 minutes'
			OR last_probe_at > $1::timestamptz + interval '5 minutes')`, now)
	if err != nil {
		return false, fmt.Errorf("giành lượt thăm dò máy chủ email: %w", err)
	}
	claimed, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("giành lượt thăm dò máy chủ email: %w", err)
	}
	return claimed == 1, nil
}

// MarkSmtpProbe ghi kết quả một lượt thăm dò cấu hình bản version. Cấu hình đã được lưu
// lại trong lúc thăm dò thì không ghi gì: kết quả đó nói về đích cũ.
//
// Tham số:
//   - version: bản cấu hình đã thăm dò.
//   - code:    mã ở mục 21.2; rỗng là thăm dò được.
//   - at:      giờ ghi vào last_error_at.
func (s *Store) MarkSmtpProbe(ctx context.Context, version uint64, code string, at time.Time) error {
	var err error
	if code == "" {
		// Đã báo mà không còn gì chờ thì lượt tốt cũng xoá dấu "không tới ai", để đợt sau báo
		// lại được.
		_, err = s.db.ExecContext(ctx, `UPDATE smtp_status SET link_failing_since = NULL,
			delivery_failing_since = CASE WHEN alerted AND NOT EXISTS (SELECT FROM email_item WHERE state = 'pending')
				THEN NULL ELSE delivery_failing_since END
			WHERE id = 1 AND EXISTS (SELECT FROM smtp_config WHERE id = 1 AND version = $1)`,
			int64(version)) // #nosec G115 -- đọc ra từ cột bigint.
	} else {
		// Thăm dò hỏng chỉ đặt link_failing_since: chưa thư nào hỏng.
		_, err = s.db.ExecContext(ctx, `UPDATE smtp_status
			SET link_failing_since = coalesce(link_failing_since, $3), last_error_code = $2, last_error_at = $3
			WHERE id = 1 AND EXISTS (SELECT FROM smtp_config WHERE id = 1 AND version = $1)`,
			int64(version), code, at) // #nosec G115 -- như trên.
	}
	if err != nil {
		return fmt.Errorf("ghi kết quả thăm dò máy chủ email: %w", err)
	}
	return nil
}

// SmtpFailingSince tính "gửi đang hỏng từ lúc nào" (mục 24, câu failing_since).
//
// Tham số:
//   - stuckBefore:   bây giờ trừ 1 phút; mục đến lượt trước mốc này mà không ai thử là kẹt.
//   - attemptBefore: bây giờ trừ 15 phút; lượt giành trước mốc này là kẹt.
//
// NULL nghĩa là đang khoẻ.
func (s *Store) SmtpFailingSince(ctx context.Context, stuckBefore, attemptBefore time.Time) (sql.NullTime, error) {
	var since sql.NullTime
	err := s.db.QueryRowContext(ctx, `SELECT CASE
		WHEN NOT coalesce((SELECT enabled FROM smtp_config WHERE id = 1), false)
			-- Tắt chỉ đáng báo khi có mục kẹt, và tính từ lúc tắt. greatest bỏ qua NULL: chưa khai thì lấy created_at.
			THEN (SELECT min(greatest(i.created_at, (SELECT updated_at FROM smtp_config WHERE id = 1)))
				FROM email_item i WHERE i.state = 'pending')
		ELSE (SELECT least( -- least bỏ qua NULL.
				s.link_failing_since,
				s.delivery_failing_since,
				-- Mục đến lượt mà không ai thử: luồng gửi kẹt hay chết. "Đến lượt" là muộn nhất của hạn mục,
				-- lần lưu cấu hình gần nhất (để bật lại không báo oan) và, với cặp đang thử lại, giờ thử lại.
				(SELECT min(greatest(i.due_at, c.updated_at, p.next_try_at)) FROM email_item i
					JOIN email_pair p ON p.rule_id = i.rule_id AND p.address = i.address AND p.notice = (i.notice_group IS NOT NULL)
					CROSS JOIN smtp_config c
					WHERE i.state = 'pending' AND greatest(i.due_at, c.updated_at, p.next_try_at) < $1 AND p.send_id IS NULL),
				(SELECT min(started_at) FROM email_pair WHERE started_at < $2), -- Phiên dài nhất 12 phút.
				-- Kho từ chối ghi (Đ36): xét theo lần nghỉ gần đây, không theo mục còn chờ.
				(SELECT min(store_broken_since) FROM email_pair WHERE next_try_at > $2))
			FROM smtp_status s WHERE s.id = 1)
		END`, stuckBefore, attemptBefore).Scan(&since)
	if err != nil {
		return sql.NullTime{}, fmt.Errorf("tính tình trạng gửi email: %w", err)
	}
	return since, nil
}

// MarkSmtpHealth ghi nhịp của vòng theo dõi (mục 24, câu mark_health): khoẻ liền 5 phút
// mới cho báo lại, và mốc ở tương lai do đồng hồ lùi được kéo về bây giờ. Trả true khi đợt
// hỏng hiện tại đã có cảnh báo.
//
// Tham số:
//   - failing:       kết quả SmtpFailingSince.
//   - now:           giờ của lượt này.
//   - healthyBefore: bây giờ trừ 5 phút.
func (s *Store) MarkSmtpHealth(ctx context.Context, failing sql.NullTime, now, healthyBefore time.Time) (alerted bool, err error) {
	err = s.db.QueryRowContext(ctx, `UPDATE smtp_status SET
		failing_since = $1,
		healthy_since = CASE WHEN $1::timestamptz IS NULL THEN least(healthy_since, $2) END, -- least bỏ NULL; mốc tương lai về $2.
		alerted = alerted AND NOT ($1::timestamptz IS NULL AND coalesce(healthy_since < $3, false)),
		link_failing_since = CASE WHEN link_failing_since > $2 THEN $2 ELSE link_failing_since END,
		delivery_failing_since = CASE WHEN delivery_failing_since > $2 THEN $2 ELSE delivery_failing_since END,
		updated_at = $2
		WHERE id = 1 RETURNING alerted`, failing, now, healthyBefore).Scan(&alerted)
	if err != nil {
		return false, fmt.Errorf("ghi tình trạng gửi email: %w", err)
	}
	return alerted, nil
}

// RaiseSmtpAlert xếp cảnh báo "không gửi được email" đúng một lần cho một đợt hỏng: đánh
// dấu đã báo và xếp bản tin trong cùng giao dịch. Vòng gửi cảnh báo của luồng SIEM phát
// bản tin lên topic alert.
//
// Trả false khi đợt này đã có cảnh báo, do bản này hay bản khác.
func (s *Store) RaiseSmtpAlert(ctx context.Context, now time.Time) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("mở giao dịch xếp cảnh báo email: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.
	result, err := tx.ExecContext(ctx, "UPDATE smtp_status SET alerted = true WHERE id = 1 AND NOT alerted")
	if err != nil {
		return false, fmt.Errorf("đánh dấu đã báo: %w", err)
	}
	if claimed, err := result.RowsAffected(); err != nil {
		return false, fmt.Errorf("đánh dấu đã báo: %w", err)
	} else if claimed == 0 {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO alert_outbox (id, kind, connection, occurred_at)
		VALUES ($1, $2, 'smtp', $3)`, uuid.New(), alertcontract.KindSMTPUnreachable, now); err != nil {
		return false, fmt.Errorf("xếp cảnh báo email: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("xếp cảnh báo email: %w", err)
	}
	return true, nil
}
