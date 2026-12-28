package integrationservice

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// Những lời từ chối của kho nguồn IoC; RPC đổi từng cái sang mã gRPC.
var (
	errSourceNotFound  = errors.New("không có nguồn mang ID đó")
	errSourceNameTaken = errors.New("tên đã dùng cho nguồn khác")
	errSourceLimit     = errors.New("đã đủ số nguồn tối đa")
	errSourceBusy      = errors.New("nguồn đang có một lượt chạy giữ")
	errSourceNotTested = errors.New("nguồn chưa kéo thử được")
)

const (
	// saveLockWait là hạn chờ khoá dòng nguồn lúc lưu cấu hình: API Gateway chỉ cho 5 giây (mục 38.1).
	saveLockWait = "3s"
	// toggleLockWait là hạn chờ lúc bật, tắt: có thể phải đợi một lượt giao đang chạy (mục 39.6).
	toggleLockWait = "30s"
	// loopClaim là thời gian giữ việc của vòng kéo (mục 39.1). Claim hết hạn xa hơn khoảng này
	// nghĩa là đồng hồ PostgreSQL vừa bị chỉnh lùi, và được coi là không ai giữ.
	loopClaim = 900 * time.Second
)

// selectIocSource là các cột đọc của một nguồn, theo thứ tự scanIocSource đọc.
const selectIocSource = `SELECT s.source_id, s.name, s.url, s.auth_kind, s.username, s.secret_sealed,
	COALESCE(s.secret_key_version, ''), s.ca_pem, s.interval_seconds, s.validity_days, s.severity_sha256,
	s.severity_sha1, s.severity_md5, s.severity_ip, s.max_iocs, s.enabled, s.content_version, s.tested_version,
	s.version FROM ioc_source AS s`

// scanner là phần chung của *sql.Row và *sql.Rows.
type scanner interface{ Scan(dest ...any) error }

// scanIocSource đọc một dòng của selectIocSource, cộng thêm các cột trong extra.
func scanIocSource(row scanner, extra ...any) (iocSource, error) {
	var s iocSource
	var version int64
	targets := append([]any{
		&s.ID, &s.Name, &s.URL, &s.AuthKind, &s.Username, &s.Sealed, &s.KeyVersion, &s.CAPEM, &s.IntervalSeconds,
		&s.ValidityDays, &s.SeveritySHA256, &s.SeveritySHA1, &s.SeverityMD5, &s.SeverityIP, &s.MaxIocs, &s.Enabled,
		&s.ContentVersion, &s.TestedVersion, &version,
	}, extra...)
	if err := row.Scan(targets...); err != nil {
		return iocSource{}, err
	}
	s.Version = uint64(version) // #nosec G115 -- chỉ cộng thêm từ 1.
	return s, nil
}

// IocSource đọc cấu hình một nguồn. Trả errSourceNotFound khi không có.
func (s *Store) IocSource(ctx context.Context, id uuid.UUID) (iocSource, error) {
	source, err := scanIocSource(s.db.QueryRowContext(ctx, selectIocSource+" WHERE s.source_id = $1", id))
	if errors.Is(err, sql.ErrNoRows) {
		return iocSource{}, errSourceNotFound
	}
	if err != nil {
		return iocSource{}, fmt.Errorf("đọc nguồn IoC: %w", err)
	}
	return source, nil
}

// iocView là một nguồn kèm tình trạng, cho danh sách cấu hình và trang Tích hợp.
type iocView struct {
	source        iocSource      // Cấu hình.
	enabledAt     sql.NullTime   // Lần bật gần nhất; NULL: chưa bật lần nào.
	lastOKAt      sql.NullTime   // Lần gần nhất Detection engine đã nhận.
	lastAttemptAt sql.NullTime   // Lượt kéo gần nhất.
	lastErrorCode string         // Mã ở mục 37.5; rỗng khi ổn.
	lastErrorAt   sql.NullTime   // Giờ của mã đó.
	failingSince  sql.NullTime   // Hỏng từ lúc nào; NULL: đang khoẻ.
	indicators    int64          // Số chỉ dấu trong bản chép.
	accepted      int64          // Số giá trị chưa hết hạn đã giao.
	inList        int64          // Số dòng chưa hết hạn của danh sách.
	dropped       int64          // Bị bỏ vì trần.
	skipped       map[string]int // Mã lý do → số.
	heldSince     sql.NullTime   // Bản kéo chờ xác nhận bắt đầu chờ lúc nào; NULL: không có bản chờ.
	heldCurrent   sql.NullInt64  // Số đang được đối chiếu lúc bị giữ.
	heldRemoving  sql.NullInt64  // Số sẽ mất nếu xác nhận.
	heldFullID    uuid.NullUUID  // Lần kéo toàn bộ của bản đang chờ, là pull_id người bấm gửi lại.
}

// IocSources đọc mọi nguồn kèm tình trạng, theo tên (nhiều nhất contract.MaxIocSources dòng).
func (s *Store) IocSources(ctx context.Context) ([]iocView, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT s.source_id, s.name, s.url, s.auth_kind, s.username, s.secret_sealed,
			COALESCE(s.secret_key_version, ''), s.ca_pem, s.interval_seconds, s.validity_days, s.severity_sha256,
			s.severity_sha1, s.severity_md5, s.severity_ip, s.max_iocs, s.enabled, s.content_version, s.tested_version,
			s.version, t.enabled_at, t.last_ok_at, t.last_attempt_at, t.last_error_code, t.last_error_at,
			t.failing_since, t.indicators, t.accepted, t.in_list, t.dropped, t.skipped, t.held_since, t.held_current,
			t.held_removing, t.held_full_id
		FROM ioc_source AS s JOIN ioc_source_state AS t USING (source_id) ORDER BY lower(s.name), s.source_id`)
	if err != nil {
		return nil, fmt.Errorf("đọc các nguồn IoC: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []iocView
	for rows.Next() {
		var v iocView
		var skipped []byte
		v.source, err = scanIocSource(rows, &v.enabledAt, &v.lastOKAt, &v.lastAttemptAt, &v.lastErrorCode, &v.lastErrorAt,
			&v.failingSince, &v.indicators, &v.accepted, &v.inList, &v.dropped, &skipped, &v.heldSince, &v.heldCurrent,
			&v.heldRemoving, &v.heldFullID)
		if err != nil {
			return nil, fmt.Errorf("đọc các nguồn IoC: %w", err)
		}
		if err := json.Unmarshal(skipped, &v.skipped); err != nil {
			return nil, fmt.Errorf("đọc số bỏ qua của nguồn IoC: %w", err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc các nguồn IoC: %w", err)
	}
	return out, nil
}

// iocSave là một lời lưu nguồn đang chạy trong kho.
type iocSave struct {
	id       uuid.UUID // Nguồn bị lưu; ID mới khi khai.
	create   bool      // true: khai mới.
	expected uint64    // Version người dùng đang sửa; 0 khi khai mới.
}

// SaveIocSource lưu cấu hình một nguồn cùng bản ghi kiểm toán trong một giao dịch.
//
// Tham số:
//   - save:  nguồn nào, khai mới hay sửa, và version đang sửa.
//   - apply: dựng cấu hình mới và bản ghi kiểm toán từ cấu hình đang có (nil khi khai mới),
//     chạy khi dòng đang bị khoá.
//
// Trả cấu hình đã lưu và cờ "vừa bị tắt vì đổi URL". Lỗi: errSourceNotFound,
// errVersionConflict, errSourceBusy khi chờ khoá quá 3 giây, errSourceNameTaken,
// errSourceLimit, lỗi của apply nguyên vẹn, audit.ErrWrite. Mọi lỗi đều để kho không đổi.
func (s *Store) SaveIocSource(ctx context.Context, save iocSave, apply func(current *iocSource) (iocSource, audit.Event, error)) (iocSource, bool, error) {
	tx, err := s.lockingTx(ctx, saveLockWait)
	if err != nil {
		return iocSource{}, false, err
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.

	var current *iocSource
	if save.create {
		// Khoá tư vấn: hai người cùng khai khi đang có 19 nguồn thì người sau đếm thấy 20.
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('ioc_source.create'))`); err != nil {
			return iocSource{}, false, lockError("khoá việc khai nguồn", err)
		}
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM ioc_source`).Scan(&count); err != nil {
			return iocSource{}, false, fmt.Errorf("đếm nguồn IoC: %w", err)
		}
		if count >= contract.MaxIocSources {
			return iocSource{}, false, errSourceLimit
		}
	} else {
		locked, err := lockIocSource(ctx, tx, save.id, save.expected)
		if err != nil {
			return iocSource{}, false, err
		}
		current = &locked
	}
	next, event, err := apply(current)
	if err != nil {
		return iocSource{}, false, err
	}
	urlChanged := current != nil && next.URL != current.URL
	// Số ngày hiệu lực là cửa sổ của lượt kéo toàn bộ: đổi nó thì kéo toàn bộ ngay, không đợi tới đêm.
	windowChanged := current != nil && next.ValidityDays != current.ValidityDays
	next.Version = save.expected + 1
	args := []any{
		next.ID, next.Name, next.URL, next.AuthKind, next.Username, next.Sealed, next.KeyVersion, next.CAPEM,
		next.IntervalSeconds, next.ValidityDays, next.SeveritySHA256, next.SeveritySHA1, next.SeverityMD5,
		next.SeverityIP, next.MaxIocs, next.Enabled, next.ContentVersion, int64(next.Version), // #nosec G115 -- đếm lần lưu.
	}
	// NULLIF: auth_kind 'none' đòi secret_key_version NULL, không phải chuỗi rỗng.
	statement := `UPDATE ioc_source SET name = $2, url = $3, auth_kind = $4, username = $5, secret_sealed = $6,
		secret_key_version = NULLIF($7, ''), ca_pem = $8, interval_seconds = $9, validity_days = $10,
		severity_sha256 = $11, severity_sha1 = $12, severity_md5 = $13, severity_ip = $14, max_iocs = $15,
		enabled = $16, content_version = $17, version = $18, updated_at = clock_timestamp() WHERE source_id = $1`
	if save.create {
		statement = `INSERT INTO ioc_source (source_id, name, url, auth_kind, username, secret_sealed, secret_key_version,
			ca_pem, interval_seconds, validity_days, severity_sha256, severity_sha1, severity_md5, severity_ip, max_iocs,
			enabled, content_version, version, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, clock_timestamp())`
	}
	if _, err := tx.ExecContext(ctx, statement, args...); err != nil {
		if pg, ok := errors.AsType[*pgconn.PgError](err); ok && pg.Code == "23505" && pg.ConstraintName == "ioc_source_name" {
			return iocSource{}, false, errSourceNameTaken
		}
		return iocSource{}, false, lockError("ghi nguồn IoC", err)
	}
	// Cấu hình mới có tác dụng ở lượt kế, nên hẹn lượt đó ngay. Đổi URL thì mốc kéo thuộc
	// nguồn cũ, và nguồn bị tắt nên bản chờ cùng cờ cảnh báo cũng bỏ như khi tắt tay.
	state := `INSERT INTO ioc_source_state (source_id) VALUES ($1)`
	stateArgs := []any{next.ID}
	if !save.create {
		state = `UPDATE ioc_source_state SET next_pull_at = clock_timestamp(), failures = 0,
			next_full_at = CASE WHEN $3 THEN clock_timestamp() ELSE next_full_at END,
			added_mark = CASE WHEN $2 THEN '' ELSE added_mark END,
			held_since = CASE WHEN $2 THEN NULL ELSE held_since END,
			held_current = CASE WHEN $2 THEN NULL ELSE held_current END,
			held_removing = CASE WHEN $2 THEN NULL ELSE held_removing END,
			held_full_id = CASE WHEN $2 THEN NULL ELSE held_full_id END,
			held_stale = held_stale AND NOT $2,
			alerted_failing = alerted_failing AND NOT $2,
			alerted_held = alerted_held AND NOT $2
			WHERE source_id = $1`
		stateArgs = append(stateArgs, urlChanged, windowChanged)
	}
	if _, err := tx.ExecContext(ctx, state, stateArgs...); err != nil {
		return iocSource{}, false, lockError("ghi tình trạng nguồn IoC", err)
	}
	if err := s.audit.Write(ctx, tx, event); err != nil {
		return iocSource{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return iocSource{}, false, fmt.Errorf("lưu nguồn IoC: %w", err)
	}
	return next, current != nil && current.Enabled && !next.Enabled, nil
}

// SetIocSourceEnabled bật hoặc tắt một nguồn cùng bản ghi kiểm toán (mục 38.1).
//
// Tham số:
//   - id, expected: nguồn và version người bấm đang thấy.
//   - enabled:      true là bật.
//   - readable:     kiểm bí mật đã lưu còn mở được, gọi trước khi bật.
//   - event:        bản ghi kiểm toán của việc đổi.
//
// Trả version sau khi đổi; đã ở đúng trạng thái thì trả version đang có, không ghi gì. Lỗi:
// errSourceNotFound, errVersionConflict, errSourceBusy khi chờ lượt giao quá 30 giây,
// errSourceNotTested và errSecretRequired khi bật, audit.ErrWrite.
func (s *Store) SetIocSourceEnabled(ctx context.Context, id uuid.UUID, expected uint64, enabled bool,
	readable func(iocSource) bool, event func(iocSource) audit.Event) (uint64, error) {
	tx, err := s.lockingTx(ctx, toggleLockWait)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	source, err := lockIocSource(ctx, tx, id, expected)
	if err != nil {
		return 0, err
	}
	if source.Enabled == enabled {
		return source.Version, nil
	}
	if enabled {
		if !source.tested() {
			return 0, errSourceNotTested
		}
		if !readable(source) {
			return 0, errSecretRequired
		}
	}
	version := source.Version + 1
	if _, err := tx.ExecContext(ctx, `UPDATE ioc_source SET enabled = $2, version = $3, updated_at = clock_timestamp()
		WHERE source_id = $1`, id, enabled, int64(version)); err != nil { // #nosec G115 -- đếm lần lưu.
		return 0, lockError("bật tắt nguồn IoC", err)
	}
	// Bật: kéo toàn bộ ngay và quên chuỗi hỏng cũ (Đ55). Tắt: bỏ bản chờ xác nhận và cờ cảnh báo;
	// bản chép và IoC đang có giữ nguyên.
	statement := `UPDATE ioc_source_state SET held_since = NULL, held_current = NULL, held_removing = NULL,
		held_full_id = NULL, held_stale = false, alerted_failing = false, alerted_held = false WHERE source_id = $1`
	if enabled {
		statement = `UPDATE ioc_source_state SET enabled_at = clock_timestamp(), next_pull_at = clock_timestamp(),
			next_full_at = clock_timestamp(), failures = 0, failing_since = NULL, last_error_code = '',
			last_error_at = NULL WHERE source_id = $1`
	}
	if _, err := tx.ExecContext(ctx, statement, id); err != nil {
		return 0, lockError("ghi tình trạng nguồn IoC", err)
	}
	if err := s.audit.Write(ctx, tx, event(source)); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("bật tắt nguồn IoC: %w", err)
	}
	return version, nil
}

// ClaimIocSource giữ việc của một nguồn trong hold, để mỗi nguồn chỉ có một kết nối đang
// chạy (mục 39.7). Cùng cột với vòng kéo (mục 39.1).
//
// Trả errSourceBusy khi người khác đang giữ, errSourceNotFound khi không có nguồn.
func (s *Store) ClaimIocSource(ctx context.Context, id, claim uuid.UUID, hold time.Duration) error {
	result, err := s.db.ExecContext(ctx, `UPDATE ioc_source_state
		SET claim_id = $2, claimed_until = clock_timestamp() + make_interval(secs => $3)
		WHERE source_id = $1 AND (claimed_until IS NULL
			OR NOT claimed_until BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => $4))`,
		id, claim, hold.Seconds(), loopClaim.Seconds())
	if err != nil {
		return fmt.Errorf("nhận việc của nguồn IoC: %w", err)
	}
	if rows, err := result.RowsAffected(); err != nil {
		return fmt.Errorf("nhận việc của nguồn IoC: %w", err)
	} else if rows == 0 {
		if _, err := s.IocSource(ctx, id); err != nil {
			return err
		}
		return errSourceBusy
	}
	return nil
}

// FinishIocTest ghi kết quả một lần kéo thử trong một giao dịch: nhả việc đã giữ, ghi
// tested_version khi thành công và URL chưa đổi từ lúc thử, và kiểm toán.
//
// Tham số:
//   - source: cấu hình đã dùng để thử; ContentVersion của nó được ghi vào tested_version.
//   - claim:  claim đã nhận, để không nhả việc của người khác.
//   - passed: lần thử đọc được trang đầu.
//   - event:  bản ghi kiểm toán.
//
// Trả lỗi khi không ghi được kho hay kiểm toán; khi đó không gì được ghi.
func (s *Store) FinishIocTest(ctx context.Context, source iocSource, claim uuid.UUID, passed bool, event audit.Event) error {
	tx, err := s.lockingTx(ctx, saveLockWait)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if passed {
		// WHERE content_version: người khác đổi URL giữa chừng thì kết quả không nói gì về URL mới.
		if _, err := tx.ExecContext(ctx, `UPDATE ioc_source SET tested_version = $2
			WHERE source_id = $1 AND content_version = $2`, source.ID, source.ContentVersion); err != nil {
			return lockError("ghi kết quả kéo thử", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE ioc_source_state SET claim_id = NULL, claimed_until = NULL
		WHERE source_id = $1 AND claim_id = $2`, source.ID, claim); err != nil {
		return lockError("nhả việc của nguồn IoC", err)
	}
	if err := s.audit.Write(ctx, tx, event); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("ghi kết quả kéo thử: %w", err)
	}
	return nil
}

// lockingTx mở giao dịch chờ khoá tối đa wait ("3s", "30s"): quá hạn thì câu đang chờ lỗi
// SQLSTATE 55P03. Giao dịch đứng yên quá iocTxIdle bị đóng, để máy mất điện không giữ khoá mãi.
func (s *Store) lockingTx(ctx context.Context, wait string) (*sql.Tx, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("mở giao dịch nguồn IoC: %w", err)
	}
	// set_config(…, true) như SET LOCAL nhưng nhận tham số.
	if _, err := tx.ExecContext(ctx, `SELECT set_config('lock_timeout', $1, true),
		set_config('idle_in_transaction_session_timeout', $2, true)`, wait, iocTxIdle); err != nil {
		_ = tx.Rollback() // Đã có lỗi đặt hạn để trả.
		return nil, fmt.Errorf("đặt hạn chờ khoá: %w", err)
	}
	return tx, nil
}

// lockIocSource khoá dòng nguồn và đòi version đúng bản người gọi đang thấy.
//
// Trả errSourceNotFound, errVersionConflict hoặc errSourceBusy.
func lockIocSource(ctx context.Context, tx *sql.Tx, id uuid.UUID, expected uint64) (iocSource, error) {
	source, err := scanIocSource(tx.QueryRowContext(ctx, selectIocSource+" WHERE s.source_id = $1 FOR UPDATE", id))
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return iocSource{}, errSourceNotFound
	case err != nil:
		return iocSource{}, lockError("khoá nguồn IoC", err)
	case source.Version != expected:
		return iocSource{}, errVersionConflict
	}
	return source, nil
}

// lockError đổi lỗi chờ khoá quá hạn thành errSourceBusy; lỗi khác được bọc kèm what.
func lockError(what string, err error) error {
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok && pg.Code == "55P03" {
		return errSourceBusy
	}
	return fmt.Errorf("%s: %w", what, err)
}
