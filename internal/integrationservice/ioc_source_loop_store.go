package integrationservice

// Phần kho của vòng kéo nguồn IoC (LLD 06.22 mục 38.2, 39.1, 39.4): nhận việc, ghi bản chép, mở giao dịch giao và ghi
// kết quả. Mọi giờ hẹn tính bằng clock_timestamp() của PostgreSQL, để đồng hồ hai máy lệch nhau không làm nguồn bị
// gọi dồn hay bỏ quên.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
)

const (
	// mirrorBatch là số đối tượng của một câu ghi bản chép.
	mirrorBatch = 5000
	// maxMirrorObjects là số đối tượng nhiều nhất bản chép giữ cho một nguồn, mới nhất theo modified.
	maxMirrorObjects = 100_000
	// iocTxIdle đóng phiên của một giao dịch nguồn IoC bị bỏ quên, để máy mất điện không giữ khoá mãi.
	iocTxIdle = "30s"
	// iocDeliveryIdle là hạn đó cho giao dịch giao: nó đứng yên suốt lời gọi Detection engine (tối đa 60 giây).
	iocDeliveryIdle = "90s"
)

// errIocRunDropped: nguồn vừa bị tắt, đổi URL, xoá, hay việc đã thuộc bản khác; lượt đang chạy phải bỏ.
var errIocRunDropped = errors.New("nguồn đã đổi trong lúc kéo")

// iocJob là một nguồn vừa được nhận để kéo.
type iocJob struct {
	id       uuid.UUID // Nguồn.
	claim    uuid.UUID // Dấu của bản đang giữ việc; mọi lần ghi phải khớp.
	mark     string    // added_mark lúc nhận.
	full     bool      // true: kéo toàn bộ.
	failures int       // Số lần hỏng liền trước lượt này.
}

// claimIocSource nhận một nguồn đang bật và đến hạn (mục 39.1). ok=false khi không có nguồn nào.
func (s *Store) claimIocSource(ctx context.Context) (iocJob, bool, error) {
	job := iocJob{claim: uuid.New()}
	err := s.db.QueryRowContext(ctx, `UPDATE ioc_source_state AS s SET claim_id = $1,
			claimed_until = clock_timestamp() + make_interval(secs => $2), last_attempt_at = clock_timestamp()
		WHERE s.source_id = (
			SELECT t.source_id FROM ioc_source_state AS t JOIN ioc_source AS c USING (source_id)
			WHERE c.enabled
				-- Không ai giữ. Hạn giữ xa hơn $2 giây nghĩa là đồng hồ PostgreSQL vừa bị chỉnh lùi.
				AND (t.claimed_until IS NULL OR NOT t.claimed_until BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => $2))
				-- Đến hạn kéo giờ hay kéo đêm. Giờ hẹn xa hơn mọi giờ service này đặt được là đồng hồ lùi.
				AND (NOT t.next_pull_at BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => greatest(c.interval_seconds, 3600) + 300)
					OR NOT t.next_full_at BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(hours => 26))
			ORDER BY least(t.next_pull_at, t.next_full_at), t.source_id LIMIT 1 FOR UPDATE OF t SKIP LOCKED)
		RETURNING s.source_id, s.added_mark, s.failures,
			s.added_mark = '' OR NOT s.next_full_at BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(hours => 26)`,
		job.claim, loopClaim.Seconds()).Scan(&job.id, &job.mark, &job.failures, &job.full)
	if errors.Is(err, sql.ErrNoRows) {
		return iocJob{}, false, nil
	}
	if err != nil {
		return iocJob{}, false, fmt.Errorf("nhận việc kéo nguồn IoC: %w", err)
	}
	return job, true, nil
}

// releaseIocSource nhả việc đã giữ mà không ghi gì khác; việc đã thuộc bản khác thì không đụng.
func (s *Store) releaseIocSource(ctx context.Context, id, claim uuid.UUID) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE ioc_source_state SET claim_id = NULL, claimed_until = NULL
		WHERE source_id = $1 AND claim_id = $2`, id, claim); err != nil {
		return fmt.Errorf("nhả việc của nguồn IoC: %w", err)
	}
	return nil
}

// mirrorRow là một đối tượng ghi vào bản chép; tên trường là tên cột của jsonb_to_recordset.
type mirrorRow struct {
	ObjectID    string     `json:"object_id"`   // id STIX.
	Modified    time.Time  `json:"modified"`    // Phiên bản, đã cắt tới micro giây.
	Revoked     bool       `json:"revoked"`     // Nguồn đã thu hồi.
	ValidUntil  *time.Time `json:"valid_until"` // nil: nguồn không đặt hạn.
	Vals        []string   `json:"vals"`        // Giá trị đã chuẩn hoá; không được là null.
	Skipped     []string   `json:"skipped"`     // Mã lý do bỏ; không được là null.
	Description string     `json:"description"` // Tối đa 500 ký tự.
}

// mirrorPull là kết quả của một lượt kéo đã đọc, sẵn để ghi vào bản chép.
type mirrorPull struct {
	rows []mirrorRow // Đối tượng đọc được, id không trùng.
	seen []string    // Mọi id đọc được của lượt, gồm cả đối tượng hỏng.
	bad  int         // Số đối tượng hỏng.
	over int         // Số giá trị không ghi vì trần của bản chép.
	shed int         // Số đối tượng client TAXII đã bỏ vì trần bộ nhớ.
}

// applyIocMirror ghi một lượt kéo vào bản chép trong một giao dịch (mục 39.4).
//
// Tham số:
//   - job:            nguồn và claim; full thì đối tượng không còn thấy bị xoá và full_id đổi.
//   - contentVersion: content_version lúc đọc cấu hình; khác nghĩa là URL đã đổi.
//   - pull:           những gì đọc được.
//   - maxValues:      số giá trị nhiều nhất bản chép giữ cho nguồn, từ đối tượng mới nhất.
//
// Trả số bị bỏ vì trần bản chép: mỗi giá trị, và mỗi đối tượng không có giá trị nào, tính một. errIocRunDropped khi
// nguồn đã đổi: không ghi gì.
func (s *Store) applyIocMirror(ctx context.Context, job iocJob, contentVersion int, pull mirrorPull, maxValues int) (int, error) {
	tx, err := s.lockingTx(ctx, toggleLockWait)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.
	// FOR SHARE: tắt, đổi cấu hình và xoá phải đợi giao dịch này; kéo nguồn khác thì không.
	if _, err := lockForIocRun(ctx, tx, job.id, job.claim, contentVersion, true); err != nil {
		return 0, err
	}
	// Bản chép đang giữ thuộc URL cũ thì lượt toàn bộ đầu tiên của URL mới ghi đè mà không so phiên bản: hai
	// collection dùng chung id STIX được, và bản có modified cũ hơn của collection mới vẫn là bản đúng.
	var replace bool
	if job.full {
		if err := tx.QueryRowContext(ctx, `SELECT mirror_version IS DISTINCT FROM $2 FROM ioc_source_state WHERE source_id = $1`,
			job.id, contentVersion).Scan(&replace); err != nil {
			return 0, fmt.Errorf("xem bản chép thuộc URL nào: %w", err)
		}
	}
	for batch := range slices.Chunk(pull.rows, mirrorBatch) {
		data, err := json.Marshal(batch)
		if err != nil {
			return 0, fmt.Errorf("dựng lô bản chép: %w", err)
		}
		// Phiên bản cũ hơn bản đang giữ thì không đè. first_seen_at chỉ đổi khi phiên bản đổi.
		if _, err := tx.ExecContext(ctx, `INSERT INTO ioc_source_object AS o
				(source_id, object_id, modified, revoked, valid_until, vals, skipped, description)
			SELECT $1, i.object_id, i.modified, i.revoked, i.valid_until, i.vals, i.skipped, i.description
			FROM jsonb_to_recordset($2::jsonb)
				AS i(object_id text, modified timestamptz, revoked boolean, valid_until timestamptz,
					vals text[], skipped text[], description text)
			ON CONFLICT (source_id, object_id) DO UPDATE SET
				modified = EXCLUDED.modified, revoked = EXCLUDED.revoked, valid_until = EXCLUDED.valid_until,
				vals = EXCLUDED.vals, skipped = EXCLUDED.skipped, description = EXCLUDED.description,
				first_seen_at = CASE WHEN o.modified = EXCLUDED.modified THEN o.first_seen_at ELSE now() END
			WHERE $3::boolean OR EXCLUDED.modified >= o.modified`, job.id, string(data), replace); err != nil {
			return 0, fmt.Errorf("ghi bản chép nguồn IoC: %w", err)
		}
	}
	if job.full {
		if _, err := tx.ExecContext(ctx, `DELETE FROM ioc_source_object AS o WHERE o.source_id = $1
			AND NOT EXISTS (SELECT 1 FROM unnest($2::text[]) AS seen(id) WHERE seen.id = o.object_id)`,
			job.id, pull.seen); err != nil {
			return 0, fmt.Errorf("bỏ đối tượng nguồn đã gỡ: %w", err)
		}
	}
	// Giữ từ đối tượng mới nhất, tới trần số đối tượng và trần số giá trị. Đối tượng không có giá trị (đã thu hồi,
	// mẫu không nhận) không bị trần giá trị cắt: nó ghi nhớ rằng giá trị cũ đã hết hiệu lực.
	var cut int
	if err := tx.QueryRowContext(ctx, `WITH ranked AS (
			SELECT object_id, cardinality(vals) AS n, row_number() OVER w AS place, sum(cardinality(vals)) OVER w AS total
			FROM ioc_source_object WHERE source_id = $1 WINDOW w AS (ORDER BY modified DESC, object_id)
		), gone AS (
			DELETE FROM ioc_source_object AS o USING ranked AS r
			WHERE o.source_id = $1 AND o.object_id = r.object_id AND (r.place > $2 OR (r.total > $3 AND r.n > 0))
			RETURNING r.n
		) SELECT coalesce(sum(greatest(n, 1)), 0) FROM gone`, job.id, maxMirrorObjects, maxValues).Scan(&cut); err != nil {
		return 0, fmt.Errorf("cắt bản chép theo trần: %w", err)
	}
	// held_stale: đang chờ xác nhận thì số đã hiện cho Administrator có thể không còn đúng với bản chép.
	// mirror_cut: một trần vừa cắt thì bản chép thiếu thứ nguồn có. Lượt toàn bộ dựng lại từ đầu nên đặt lại cờ, lượt
	// phần mới chỉ bật: phần đã cắt trước đó không quay lại (iocTruncated).
	if _, err := tx.ExecContext(ctx, `UPDATE ioc_source_state SET
			indicators = (SELECT count(*) FROM ioc_source_object WHERE source_id = $1),
			bad_objects = CASE WHEN $2 THEN $3 ELSE greatest(bad_objects, $3) END,
			full_id = CASE WHEN $2 THEN $4::uuid ELSE full_id END,
			mirror_version = CASE WHEN $2 THEN $5 ELSE mirror_version END,
			mirror_cut = CASE WHEN $2 THEN $6 ELSE mirror_cut OR $6 END,
			held_stale = held_stale OR held_since IS NOT NULL
		WHERE source_id = $1`, job.id, job.full, pull.bad, uuid.New(), contentVersion, cut > 0 || pull.over > 0 || pull.shed > 0); err != nil {
		return 0, fmt.Errorf("ghi số liệu bản chép: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("ghi bản chép nguồn IoC: %w", err)
	}
	return cut + pull.over, nil
}

// iocLoopTx mở giao dịch của vòng kéo: chờ khoá tối đa 30 giây, và bị đóng khi đứng yên quá idle.
func (s *Store) iocLoopTx(ctx context.Context, idle string) (*sql.Tx, error) {
	tx, err := s.lockingTx(ctx, toggleLockWait)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `SELECT set_config('idle_in_transaction_session_timeout', $1, true)`, idle); err != nil {
		_ = tx.Rollback() // Đã có lỗi đặt hạn để trả.
		return nil, fmt.Errorf("đặt hạn giao dịch: %w", err)
	}
	return tx, nil
}

// lockForIocRun khoá FOR SHARE dòng nguồn rồi kiểm lượt đang chạy còn hợp lệ: đúng content_version, claim còn là của
// lượt này, và (khi enabled) nguồn còn bật. Trả cấu hình đang lưu, hoặc errIocRunDropped.
func lockForIocRun(ctx context.Context, tx *sql.Tx, id, claim uuid.UUID, contentVersion int, enabled bool) (iocSource, error) {
	source, err := scanIocSource(tx.QueryRowContext(ctx, selectIocSource+" WHERE s.source_id = $1 FOR SHARE", id))
	if errors.Is(err, sql.ErrNoRows) {
		return iocSource{}, errIocRunDropped
	}
	if err != nil {
		return iocSource{}, fmt.Errorf("khoá nguồn IoC: %w", err)
	}
	if source.ContentVersion != contentVersion || enabled && !source.Enabled {
		return iocSource{}, errIocRunDropped
	}
	var held int
	err = tx.QueryRowContext(ctx, `SELECT 1 FROM ioc_source_state WHERE source_id = $1 AND claim_id = $2`, id, claim).Scan(&held)
	if errors.Is(err, sql.ErrNoRows) {
		return iocSource{}, errIocRunDropped
	}
	if err != nil {
		return iocSource{}, fmt.Errorf("kiểm việc đã giữ: %w", err)
	}
	return source, nil
}

// iocValue là một giá trị của bản giao, đọc từ bản chép.
type iocValue struct {
	value       string       // Đã chuẩn hoá.
	expiresAt   time.Time    // Hạn muộn nhất trong các đối tượng mang giá trị.
	version     time.Time    // modified lớn nhất.
	liveVersion sql.NullTime // modified lớn nhất của đối tượng còn hạn; NULL: giá trị đã hết hạn.
	description string       // Mô tả của phiên bản lớn nhất.
}

// iocContent đọc nội dung của một lần giao từ bản chép (mục 39.4): mỗi giá trị một dòng, giá trị còn hạn và mới nhất
// trước, nhiều nhất limit dòng.
//
// Trả các dòng và số giá trị trước khi cắt. Đọc từ bản chép chứ không từ lượt kéo, nên một lần giao luôn trọn.
func iocContent(ctx context.Context, tx *sql.Tx, source iocSource, limit int) ([]iocValue, int, error) {
	// least(...) chặn modified ở tương lai làm hạn dài thêm.
	rows, err := tx.QueryContext(ctx, `SELECT v.value,
			max(coalesce(o.valid_until, least(o.modified, o.first_seen_at) + make_interval(days => $2))) AS expires_at,
			max(o.modified) AS version,
			max(o.modified) FILTER (WHERE coalesce(o.valid_until, least(o.modified, o.first_seen_at) + make_interval(days => $2)) > now()) AS live_version,
			(array_agg(o.description ORDER BY o.modified DESC, o.object_id))[1] AS description,
			count(*) OVER () AS total
		FROM ioc_source_object AS o CROSS JOIN LATERAL unnest(o.vals) AS v(value)
		WHERE o.source_id = $1 AND NOT o.revoked
		GROUP BY v.value
		ORDER BY max(coalesce(o.valid_until, least(o.modified, o.first_seen_at) + make_interval(days => $2))) > now() DESC,
			max(o.modified) DESC, v.value
		LIMIT $3`, source.ID, source.ValidityDays, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("đọc bản chép để giao: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var (
		out   []iocValue
		total int
	)
	for rows.Next() {
		var v iocValue
		if err := rows.Scan(&v.value, &v.expiresAt, &v.version, &v.liveVersion, &v.description, &total); err != nil {
			return nil, 0, fmt.Errorf("đọc bản chép để giao: %w", err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("đọc bản chép để giao: %w", err)
	}
	return out, total, nil
}

// iocTruncated cho biết bản giao có thể thiếu giá trị mà nguồn vẫn đang phát hành (mục 39.4): một lần giao không mang
// hết bản chép (delivered nhỏ hơn total), hay chính bản chép đã bị một trần cắt (mirror_cut), ở lượt này hay lượt trước.
// Detection engine dựa vào đó để không coi giá trị cũ bị trần cắt là nguồn đã gỡ.
func iocTruncated(ctx context.Context, tx *sql.Tx, id uuid.UUID, delivered, total int) (bool, error) {
	var mirrorCut bool
	if err := tx.QueryRowContext(ctx, `SELECT mirror_cut FROM ioc_source_state WHERE source_id = $1`,
		id).Scan(&mirrorCut); err != nil {
		return false, fmt.Errorf("xem bản chép có bị cắt không: %w", err)
	}
	return total > delivered || mirrorCut, nil
}

// iocSkippedCounts đếm lý do bỏ của bản chép theo mã, cộng số đối tượng hỏng.
func iocSkippedCounts(ctx context.Context, tx *sql.Tx, id uuid.UUID, badCode string) (map[string]int, error) {
	rows, err := tx.QueryContext(ctx, `SELECT code, count(*) FROM ioc_source_object, unnest(skipped) AS code
			WHERE source_id = $1 GROUP BY code
		UNION ALL SELECT $2, bad_objects FROM ioc_source_state WHERE source_id = $1 AND bad_objects > 0`, id, badCode)
	if err != nil {
		return nil, fmt.Errorf("đếm lý do bỏ: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]int{}
	for rows.Next() {
		var (
			code string
			n    int
		)
		if err := rows.Scan(&code, &n); err != nil {
			return nil, fmt.Errorf("đếm lý do bỏ: %w", err)
		}
		out[code] += n
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đếm lý do bỏ: %w", err)
	}
	return out, nil
}

// iocSuccess là số liệu của một lượt đã giao được, cho bước 5 (mục 38.2).
type iocSuccess struct {
	mark     string         // added_mark mới.
	full     bool           // Lượt kéo toàn bộ.
	nextFull time.Duration  // Từ giờ tới lượt toàn bộ kế; chỉ dùng khi full.
	accepted int            // Giá trị còn hạn đã giao.
	inList   int            // Giá trị còn hạn của danh sách sau lần giao.
	dropped  int            // Bị bỏ vì trần.
	skipped  map[string]int // Mã lý do → số.
	held     bool           // Detection engine đang giữ phần gỡ.
	current  int            // Số đang được đối chiếu lúc bị giữ.
	removing int            // Số sẽ mất nếu xác nhận.
	// stale: cấu hình được lưu lại sau lúc lượt này đọc. Giữ giờ hẹn mà lời lưu (hay lần bật) đã đặt, để cấu hình
	// mới có tác dụng ngay thay vì sau một chu kỳ.
	stale bool
}

// finishIocPull ghi bước 5 của một lượt thành công trong giao dịch giao rồi commit: dời mốc, hẹn lượt kế, ghi bản chờ
// hay xoá nó, và nhả việc.
func finishIocPull(ctx context.Context, tx *sql.Tx, job iocJob, source iocSource, done iocSuccess) error {
	skipped, err := json.Marshal(done.skipped)
	if err != nil {
		return fmt.Errorf("dựng số bỏ qua: %w", err)
	}
	if done.held {
		// Giữ held_since cũ khi đang chờ sẵn. Bản đã bị Administrator bỏ thì không hỏi lại.
		_, err = tx.ExecContext(ctx, `UPDATE ioc_source_state SET held_since = coalesce(held_since, clock_timestamp()),
				held_current = $2, held_removing = $3, held_full_id = full_id, held_stale = false
			WHERE source_id = $1 AND (discarded_full_id IS NULL OR discarded_full_id IS DISTINCT FROM full_id)`,
			job.id, done.current, done.removing)
	} else {
		// alerted_held hạ cùng bản chờ, để đợt chờ sau được báo lại (mục 40). discarded_full_id cũng xoá: "Bỏ" nói về đợt
		// giữ đã hết, còn đợt giữ mới trong cùng lần kéo toàn bộ phải hiện ra.
		_, err = tx.ExecContext(ctx, `UPDATE ioc_source_state SET held_since = NULL, held_current = NULL,
			held_removing = NULL, held_full_id = NULL, held_stale = false, alerted_held = false, discarded_full_id = NULL
			WHERE source_id = $1`, job.id)
	}
	if err != nil {
		return fmt.Errorf("ghi bản chờ: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE ioc_source_state SET added_mark = $3, last_ok_at = clock_timestamp(),
			last_full_ok_at = CASE WHEN $4 THEN clock_timestamp() ELSE last_full_ok_at END,
			failing_since = NULL, failures = 0, last_error_code = '', last_error_at = NULL,
			accepted = $5, in_list = $6, dropped = $7, skipped = $8::jsonb,
			next_pull_at = CASE WHEN $11 THEN next_pull_at ELSE clock_timestamp() + make_interval(secs => $9) END,
			next_full_at = CASE WHEN $4 AND NOT $11 THEN clock_timestamp() + make_interval(secs => $10) ELSE next_full_at END,
			claim_id = NULL, claimed_until = NULL
		WHERE source_id = $1 AND claim_id = $2`,
		job.id, job.claim, done.mark, done.full, done.accepted, done.inList, done.dropped, string(skipped),
		source.IntervalSeconds, done.nextFull.Seconds(), done.stale); err != nil {
		return fmt.Errorf("ghi kết quả lượt kéo: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("ghi kết quả lượt kéo: %w", err)
	}
	return nil
}

// failIocPull ghi một lượt hỏng và nhả việc (mục 38.2). Việc đã thuộc bản khác thì không ghi gì. Cấu hình được lưu
// lại sau lúc lượt này đọc thì lỗi thuộc cấu hình cũ: chỉ nhả việc, giữ giờ hẹn của lời lưu.
//
// Tham số:
//   - job:    nguồn, claim và loại lượt.
//   - version: version của cấu hình lượt này đã đọc; 0 khi hỏng trước khi đọc được.
//   - code:   mã ở mục 37.5.
//   - delay:  chờ bao lâu rồi thử lại.
//   - asked:  server bảo chờ (429 có Retry-After): lượt toàn bộ cũng không được sớm hơn.
func (s *Store) failIocPull(ctx context.Context, job iocJob, version uint64, code string, delay time.Duration, asked bool) error {
	tx, err := s.lockingTx(ctx, saveLockWait)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.
	// FOR SHARE: lời lưu đang chạy thì đợi nó xong rồi đọc version mới.
	var current int64
	err = tx.QueryRowContext(ctx, `SELECT version FROM ioc_source WHERE source_id = $1 FOR SHARE`, job.id).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // Nguồn đã xoá, dòng tình trạng đi theo.
	}
	if err != nil {
		return fmt.Errorf("ghi lượt kéo hỏng: %w", err)
	}
	if version != 0 && uint64(current) != version { // #nosec G115 -- đếm lần lưu, không âm.
		if _, err := tx.ExecContext(ctx, `UPDATE ioc_source_state SET claim_id = NULL, claimed_until = NULL
			WHERE source_id = $1 AND claim_id = $2`, job.id, job.claim); err != nil {
			return fmt.Errorf("nhả việc của nguồn IoC: %w", err)
		}
	} else if _, err := tx.ExecContext(ctx, // Lượt toàn bộ hỏng thì một giờ sau mới thử lại, để trong giờ đó kéo phần mới vẫn chạy.
		`UPDATE ioc_source_state SET last_error_code = $3, last_error_at = clock_timestamp(),
			failing_since = coalesce(failing_since, clock_timestamp()), failures = failures + 1,
			next_pull_at = clock_timestamp() + make_interval(secs => $4::float8),
			next_full_at = CASE
				WHEN $5::boolean THEN clock_timestamp() + make_interval(secs => greatest($4::float8, 3600))
				WHEN $6::boolean THEN greatest(next_full_at, clock_timestamp() + make_interval(secs => $4::float8))
				ELSE next_full_at END,
			claim_id = NULL, claimed_until = NULL
		WHERE source_id = $1 AND claim_id = $2`, job.id, job.claim, code, delay.Seconds(), job.full, asked); err != nil {
		return fmt.Errorf("ghi lượt kéo hỏng: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("ghi lượt kéo hỏng: %w", err)
	}
	return nil
}

// iocRedeliverable trả các nguồn đã từng giao được, kể cả đang tắt hay đang hỏng.
func (s *Store) iocRedeliverable(ctx context.Context) ([]uuid.UUID, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT source_id FROM ioc_source_state WHERE last_ok_at IS NOT NULL ORDER BY source_id`)
	if err != nil {
		return nil, fmt.Errorf("đọc các nguồn cần giao lại: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("đọc các nguồn cần giao lại: %w", err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc các nguồn cần giao lại: %w", err)
	}
	return out, nil
}

// claimIocRedelivery nhận một nguồn cho lượt giao lại (mục 39.4). Không đòi nguồn đang bật. ok=false khi nguồn đang có
// lượt khác giữ, chưa lượt toàn bộ nào áp vào bản chép, hay vừa khôi phục database (full_id NULL, mục 44.3).
func (s *Store) claimIocRedelivery(ctx context.Context, id uuid.UUID) (uuid.UUID, bool, error) {
	claim := uuid.New()
	result, err := s.db.ExecContext(ctx, `UPDATE ioc_source_state SET claim_id = $1, claimed_until = clock_timestamp() + make_interval(secs => $2)
		WHERE source_id = $3 AND full_id IS NOT NULL AND (claimed_until IS NULL
			OR NOT claimed_until BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => $2))`,
		claim, loopClaim.Seconds(), id)
	if err != nil {
		return uuid.Nil, false, fmt.Errorf("nhận việc giao lại: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return uuid.Nil, false, fmt.Errorf("nhận việc giao lại: %w", err)
	}
	return claim, rows == 1, nil
}

// iocGauge là số liệu hiện tại của một nguồn, cho các gauge.
type iocGauge struct {
	id       uuid.UUID       // source_id.
	age      sql.NullFloat64 // Số giây từ lần giao được gần nhất; NULL: chưa lần nào.
	accepted int             // Giá trị còn hạn đã giao.
	inList   int             // Trong danh sách.
	dropped  int             // Bị bỏ vì trần.
	held     bool            // Đang chờ xác nhận.
}

// iocGauges đọc số liệu của mọi nguồn.
func (s *Store) iocGauges(ctx context.Context) ([]iocGauge, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT source_id, extract(epoch FROM clock_timestamp() - last_ok_at)::float8,
		accepted, in_list, dropped, held_since IS NOT NULL FROM ioc_source_state`)
	if err != nil {
		return nil, fmt.Errorf("đọc số liệu nguồn IoC: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []iocGauge
	for rows.Next() {
		var g iocGauge
		if err := rows.Scan(&g.id, &g.age, &g.accepted, &g.inList, &g.dropped, &g.held); err != nil {
			return nil, fmt.Errorf("đọc số liệu nguồn IoC: %w", err)
		}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc số liệu nguồn IoC: %w", err)
	}
	return out, nil
}
