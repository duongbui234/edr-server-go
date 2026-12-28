package integrationservice

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// errVersionConflict báo người khác đã lưu sau bản mà lời lưu này dựa trên.
var errVersionConflict = errors.New("cấu hình đã được người khác lưu")

// Store đọc và ghi database edr_integration_service bằng role runtime cho cổng gRPC.
// Câu SQL của luồng gửi nằm ở store_send.go.
type Store struct {
	db    *sql.DB         // Pool kết nối của role integration_service_runtime.
	audit *audit.Recorder // Ghi kiểm toán, cùng giao dịch với thay đổi khi có thay đổi.
}

// NewStore dựng Store trên db, pool đã mở bằng role runtime, và recorder kiểm toán của
// dịch vụ.
func NewStore(db *sql.DB, recorder *audit.Recorder) *Store {
	return &Store{db: db, audit: recorder}
}

// RecordAudit ghi một bản ghi kiểm toán trong giao dịch riêng, cho việc không đổi dữ
// liệu nào (bản thử, lần bị từ chối). Trả audit.ErrWrite khi không ghi được.
func (s *Store) RecordAudit(ctx context.Context, event audit.Event) error {
	return s.audit.Record(ctx, s.db, event)
}

// selectSiemConfig là các cột đọc của cấu hình SIEM, theo thứ tự scanSiemConfig đọc.
const selectSiemConfig = `SELECT version, host, port, min_severity, COALESCE(ca_pem, ''),
	COALESCE(client_cert_pem, ''), client_key_sealed, COALESCE(key_version, ''), enabled
	FROM siem_config WHERE id = 1`

// scanSiemConfig đọc dòng cấu hình; found=false khi chưa khai.
func scanSiemConfig(row *sql.Row) (siemConfig, bool, error) {
	var c siemConfig
	var version, port int64
	err := row.Scan(&version, &c.Host, &port, &c.MinSeverity, &c.CAPEM, &c.CertPEM, &c.KeySealed, &c.KeyVersion, &c.Enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return siemConfig{}, false, nil
	}
	if err != nil {
		return siemConfig{}, false, fmt.Errorf("đọc cấu hình SIEM: %w", err)
	}
	// CHECK của bảng giữ version ≥ 1 và port trong 1–65535 nên hai phép đổi kiểu an toàn.
	c.Version, c.Port = uint64(version), uint16(port) // #nosec G115 -- đã bị CHECK của bảng chặn miền.
	return c, true, nil
}

// siemStatus là phần tình trạng do luồng gửi ghi mà trang Tích hợp đọc.
type siemStatus struct {
	AppliedCurrent bool         // Luồng đã áp đúng lần bật hiện tại của cấu hình.
	Connected      bool         // Đang có kết nối tới SIEM.
	LastSentAt     sql.NullTime // Lần gần nhất ghi được một dòng.
	LastErrorCode  string       // Mã ở mục 4.3; rỗng khi chưa lỗi lần nào.
	LastErrorAt    sql.NullTime // Giờ của lỗi đó.
	UpdatedAt      sql.NullTime // Luồng gửi ghi lần cuối.
	EnabledAt      sql.NullTime // Giờ bật gần nhất: luồng chưa kịp ghi nhịp thì số liệu chưa cũ.
	DownSince      sql.NullTime // Cảnh báo không tới SIEM đều đặn từ lúc nào; NULL khi khoẻ.
	Pending        int64        // Số bản tin chờ, do vòng theo dõi đếm.
	OldestPending  sql.NullTime // Giờ trên topic của phần chờ cũ nhất.
	Fault          string       // Kẹt mà vòng theo dõi thấy dù kết nối còn mở; rỗng khi không.
}

// SiemStatus đọc tình trạng do luồng gửi và vòng theo dõi ghi. Chưa ai ghi lần nào thì trả giá
// trị rỗng.
func (s *Store) SiemStatus(ctx context.Context) (siemStatus, error) {
	var out siemStatus
	err := s.db.QueryRowContext(ctx, `SELECT s.applied_enable_seq = c.enable_seq, s.connected, s.last_sent_at,
			COALESCE(s.last_error_code, ''), s.last_error_at, s.updated_at, c.enabled_at, s.down_since,
			s.pending_messages, s.oldest_pending_at, COALESCE(s.fault, '')
		FROM siem_status s JOIN siem_config c ON c.id = 1 WHERE s.id = 1`).
		Scan(&out.AppliedCurrent, &out.Connected, &out.LastSentAt, &out.LastErrorCode, &out.LastErrorAt, &out.UpdatedAt,
			&out.EnabledAt, &out.DownSince, &out.Pending, &out.OldestPending, &out.Fault)
	if errors.Is(err, sql.ErrNoRows) {
		return siemStatus{}, nil
	}
	if err != nil {
		return siemStatus{}, fmt.Errorf("đọc tình trạng SIEM: %w", err)
	}
	return out, nil
}

// maxGaps là số khoảng chưa gửi tối đa trả cho trang Tích hợp (mục 9.1).
const maxGaps = 20

// siemGap là một khoảng chưa gửi như trang Tích hợp thấy; offset của nó ở lại trong kho.
type siemGap struct {
	ID     uuid.UUID    // Để gửi lại đúng khoảng này.
	From   time.Time    // Giờ trên topic của bản đầu, hoặc giờ tắt.
	To     sql.NullTime // Giờ bật lại; NULL: SIEM còn đang tắt.
	Lost   bool         // Topic đã xoá bản ghi.
	Resent bool         // Một lần gửi lại đúng khoảng này đã xong.
}

// SiemGaps đọc các khoảng chưa gửi, mới trước, tối đa maxGaps.
func (s *Store) SiemGaps(ctx context.Context) ([]siemGap, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, from_time, to_time, lost, resent FROM siem_gap
		ORDER BY from_time DESC, id LIMIT $1`, maxGaps)
	if err != nil {
		return nil, fmt.Errorf("đọc khoảng chưa gửi: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var gaps []siemGap
	for rows.Next() {
		var gap siemGap
		if err := rows.Scan(&gap.ID, &gap.From, &gap.To, &gap.Lost, &gap.Resent); err != nil {
			return nil, fmt.Errorf("đọc khoảng chưa gửi: %w", err)
		}
		gaps = append(gaps, gap)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc khoảng chưa gửi: %w", err)
	}
	return gaps, nil
}

// SiemConfig đọc cấu hình đích SIEM. found=false khi chưa ai khai.
func (s *Store) SiemConfig(ctx context.Context) (config siemConfig, found bool, err error) {
	return scanSiemConfig(s.db.QueryRowContext(ctx, selectSiemConfig))
}

// SaveSiemConfig lưu cấu hình và bản ghi kiểm toán của nó trong một giao dịch, khi
// người lưu dựa trên đúng bản đang có (mục 9.1).
//
// Tham số:
//   - expected: version người dùng đang sửa; 0 khi khai lần đầu.
//   - actor:    ID tài khoản đã xác thực, ghi vào updated_by.
//   - apply:    dựng cấu hình mới và bản ghi kiểm toán từ cấu hình đang có (nil khi
//     chưa khai), chạy khi dòng đang bị khoá.
//
// Trả version mới; errVersionConflict khi người khác đã lưu; lỗi của apply nguyên vẹn;
// audit.ErrWrite khi không ghi được kiểm toán. Mọi lỗi đều để cấu hình không đổi.
func (s *Store) SaveSiemConfig(ctx context.Context, expected uint64, actor uuid.UUID, apply func(current *siemConfig) (siemConfig, audit.Event, error)) (uint64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("mở giao dịch lưu cấu hình: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.

	// FOR UPDATE: người lưu thứ hai chờ ở đây tới khi người thứ nhất commit, rồi đọc
	// được version mới và bị từ chối, thay vì ghi đè.
	current, found, err := scanSiemConfig(tx.QueryRowContext(ctx, selectSiemConfig+" FOR UPDATE"))
	if err != nil {
		return 0, err
	}
	if found && current.Version != expected || !found && expected != 0 {
		return 0, errVersionConflict
	}
	var existing *siemConfig
	if found {
		existing = &current
	}
	next, event, err := apply(existing)
	if err != nil {
		return 0, err
	}
	version := expected + 1
	// Lần bật mới: lời lưu chuyển từ tắt sang bật. Khi đó ghi chỗ bắt đầu và tăng
	// enable_seq để luồng gửi biết.
	enabling := next.Enabled && !current.Enabled
	var startTopic, startOffsets any // NULL khi không bật mới: câu UPDATE giữ giá trị cũ.
	if enabling {
		if next.start == nil {
			// Kho đang tắt mà lúc hỏi broker lại thấy đang bật: người khác vừa lưu.
			return 0, errVersionConflict
		}
		offsets, err := json.Marshal(next.start.Ends) // {"0": 512}.
		if err != nil {
			return 0, fmt.Errorf("ghi start_offsets: %w", err)
		}
		startTopic, startOffsets = uuid.UUID(next.start.TopicID), string(offsets)
	}
	// NULLIF: cột NULL nghĩa là "không có"; khoá nil cũng thành NULL. Trong SET, tên cột
	// ở vế phải là giá trị cũ của dòng.
	statement := `UPDATE siem_config SET version = $1, host = $2, port = $3, min_severity = $4,
		ca_pem = NULLIF($5, ''), client_cert_pem = NULLIF($6, ''), client_key_sealed = $7, key_version = NULLIF($8, ''),
		updated_at = clock_timestamp(), updated_by = $9, enabled = $10,
		enable_seq = CASE WHEN $11 THEN enable_seq + 1 ELSE enable_seq END,
		-- Chỗ bắt đầu chỉ đổi ở lần bật đầu tiên, hay khi luồng gửi đã áp ít nhất một lần bật. Đã bật mà
		-- luồng chưa áp lần nào (đang kẹt hay chưa chạy) thì không có khoảng chưa gửi nào ghi đoạn từ lần
		-- bật đầu: giữ chỗ bắt đầu cũ để không bản nào bị bỏ (mục 6.1).
		start_topic_id = CASE WHEN $11 AND (enable_seq = 0 OR EXISTS (SELECT 1 FROM siem_status WHERE applied_enable_seq > 0))
			THEN $12::uuid ELSE start_topic_id END,
		start_offsets = CASE WHEN $11 AND (enable_seq = 0 OR EXISTS (SELECT 1 FROM siem_status WHERE applied_enable_seq > 0))
			THEN $13::jsonb ELSE start_offsets END,
		enabled_at = CASE WHEN $11 THEN clock_timestamp() ELSE enabled_at END,
		disabled_at = CASE WHEN enabled AND NOT $10 THEN clock_timestamp() ELSE disabled_at END
		WHERE id = 1`
	if !found {
		// Lần khai đầu chưa có dòng để khoá: hai người cùng khai thì ON CONFLICT làm
		// người sau không chèn được gì.
		statement = `INSERT INTO siem_config (version, host, port, min_severity, ca_pem, client_cert_pem,
			client_key_sealed, key_version, updated_at, updated_by, enabled, enable_seq, start_topic_id, start_offsets, enabled_at)
			VALUES ($1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''), $7, NULLIF($8, ''), clock_timestamp(), $9, $10,
			CASE WHEN $11 THEN 1 ELSE 0 END, $12::uuid, $13::jsonb, CASE WHEN $11 THEN clock_timestamp() END)
			ON CONFLICT (id) DO NOTHING`
	}
	// version < 2^63: mỗi lần lưu tăng một từ giá trị bigint đang có.
	result, err := tx.ExecContext(ctx, statement, int64(version), next.Host, int(next.Port), next.MinSeverity, // #nosec G115 -- như trên.
		next.CAPEM, next.CertPEM, next.KeySealed, next.KeyVersion, actor, next.Enabled, enabling, startTopic, startOffsets)
	if err != nil {
		return 0, fmt.Errorf("ghi cấu hình SIEM: %w", err)
	}
	if changed, err := result.RowsAffected(); err != nil {
		return 0, fmt.Errorf("ghi cấu hình SIEM: %w", err)
	} else if changed == 0 {
		return 0, errVersionConflict
	}
	// Tắt hay đổi đích thì lần gửi lại đang chạy dừng ngay trong giao dịch này (mục 6.1), để
	// sau khi người dùng được trả lời không dòng nào của nó được ghi thêm.
	stopped := ""
	switch {
	case current.Enabled && !next.Enabled:
		stopped = contract.CodeSIEMDisabled
	case found && destinationOf(current) != destinationOf(next):
		stopped = contract.CodeDestinationChanged
	}
	if stopped != "" {
		if err := stopResend(ctx, tx, stopped); err != nil {
			return 0, err
		}
	}
	if err := s.audit.Write(ctx, tx, event); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("lưu cấu hình SIEM: %w", err)
	}
	return version, nil
}
