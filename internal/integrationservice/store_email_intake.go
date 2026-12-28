package integrationservice

// Kho của việc nhận lô giao từ Alert Management và việc đối soát (LLD 06.22 mục 22.1 và 25).
// Một lô là một giao dịch chỉ gồm câu theo tập hợp, nên số câu không tăng theo số cảnh báo.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// intakeRule là phần của một quy tắc mà việc gửi cần; thẻ JSON là tên cột của upsert_rules.
type intakeRule struct {
	RuleID        uuid.UUID  `json:"rule_id"`        // ID quy tắc.
	Name          string     `json:"name"`           // Tên, đã bỏ ký tự điều khiển và cắt 100 ký tự.
	Recipients    []string   `json:"recipients"`     // 1–20 địa chỉ chữ thường, không trùng.
	DigestMinutes uint32     `json:"digest_minutes"` // Độ dài cửa sổ gom, 1–5.
	GroupID       *uuid.UUID `json:"group_id"`       // Nhóm của quy tắc; null: "Mọi nhóm".
}

// intakeMatch là một cảnh báo đã khớp một quy tắc; thẻ JSON là tên cột của insert_matches.
type intakeMatch struct {
	Ord           int        `json:"ord"`            // Số thứ tự trong yêu cầu: mục được chèn theo đúng thứ tự đó.
	RuleID        uuid.UUID  `json:"rule_id"`        // Quy tắc, có trong rules của cùng lô.
	AlertID       string     `json:"alert_id"`       // 64 ký tự hex.
	SeverityID    uint32     `json:"severity_id"`    // 2–5.
	DetectionName string     `json:"detection_name"` // Tên luật.
	MachineCount  int32      `json:"machine_count"`  // Tổng số Máy.
	Hostnames     []string   `json:"hostnames"`      // Tối đa 10; không được null, cột là NOT NULL.
	GroupNames    []string   `json:"group_names"`    // Như trên.
	EventCount    int64      `json:"event_count"`    // "Số lần".
	FirstSeenAt   *time.Time `json:"first_seen_at"`  // Giờ phát sinh đầu; null khi bên gọi không gửi.
	LastSeenAt    *time.Time `json:"last_seen_at"`   // Giờ phát sinh cuối.
	MatchedAt     time.Time  `json:"matched_at"`     // Lúc khớp, đồng hồ Alert Management; khoá loại giao lại.
	TopicAt       *time.Time `json:"topic_at"`       // Giờ broker nhận bản tin, để đo độ trễ.
	Closed        bool       `json:"closed"`         // Cảnh báo đang đóng.
	TooOld        bool       `json:"too_old"`        // Chỉ ghi "bỏ vì quá cũ".
	AgeSeconds    float64    `json:"age_seconds"`    // Tuổi của lần khớp lúc gửi; hạn 24 giờ tính từ đó.
	Redelivery    bool       `json:"redelivery"`     // Giao lại sau đối soát: thư có thể trùng.
}

// intakeUpdate đổi mức hay cờ đóng của mục đang chờ.
type intakeUpdate struct {
	RuleID     uuid.UUID `json:"rule_id"`     // Quy tắc.
	AlertID    string    `json:"alert_id"`    // 64 ký tự hex.
	Closed     bool      `json:"closed"`      // Đang đóng.
	SeverityID uint32    `json:"severity_id"` // Mức hiện tại, 2–5.
}

// intakeNotice là một thư báo "nhóm không còn".
type intakeNotice struct {
	NoticeID  uuid.UUID `json:"notice_id"`  // Khoá loại trùng.
	RuleID    uuid.UUID `json:"rule_id"`    // Quy tắc, có trong rules của cùng lô.
	GroupName string    `json:"group_name"` // Tên nhóm không còn.
}

// emailIntake là một lô giao đã qua kiểm khuôn.
type emailIntake struct {
	rules   []intakeRule   // Ảnh mới nhất của các quy tắc.
	matches []intakeMatch  // Cảnh báo mới khớp.
	updates []intakeUpdate // Cảnh báo đã giao vừa đổi.
	notices []intakeNotice // Thư báo.
}

// ruleIDs trả ID các quy tắc của lô.
func (in emailIntake) ruleIDs() []uuid.UUID {
	ids := make([]uuid.UUID, len(in.rules))
	for i, rule := range in.rules {
		ids[i] = rule.RuleID
	}
	return ids
}

// lockIntake xếp hàng mọi lần nhận, kể cả lần trước đã quá hạn mà còn đang chạy. Khoá tự nhả
// khi giao dịch kết thúc.
const lockIntake = `-- name: lock_intake
SELECT pg_advisory_xact_lock(hashtextextended('edr:integration:email:intake', 0))`

// upsertRules ghi đè quy tắc theo ảnh mới nhất (Đ32), rồi chép phần đang chờ cho người mới
// thêm (Đ25). Chỉ chép mục tạo khi quy tắc còn cùng nhóm, hay mọi mục khi quy tắc thành
// "Mọi nhóm". $1: mảng JSON của intakeRule; $2: bây giờ.
const upsertRules = `-- name: upsert_rules
WITH x AS (
  SELECT * FROM jsonb_to_recordset($1::jsonb)
    AS x (rule_id uuid, name text, recipients text[], digest_minutes smallint, group_id uuid)
), up AS (
  INSERT INTO email_rule (rule_id, name, recipients, digest_minutes, group_id)
  SELECT rule_id, name, recipients, digest_minutes, group_id FROM x
  ON CONFLICT (rule_id) DO UPDATE SET name = EXCLUDED.name, recipients = EXCLUDED.recipients,
    digest_minutes = EXCLUDED.digest_minutes, group_id = EXCLUDED.group_id
)
INSERT INTO email_item (rule_id, rule_name, rule_group_id, subject_id, address, notice_group, severity_id, detection_name,
  machine_count, hostnames, group_names, event_count, first_seen_at, last_seen_at, matched_at, closed, immediate, state,
  created_at, due_at, expires_at) -- topic_at để NULL: độ trễ của người thêm sau không phải độ trễ của hệ thống.
SELECT DISTINCT ON (i.rule_id, i.subject_id, a.address)
  i.rule_id, i.rule_name, i.rule_group_id, i.subject_id, a.address, i.notice_group, i.severity_id, i.detection_name,
  i.machine_count, i.hostnames, i.group_names, i.event_count, i.first_seen_at, i.last_seen_at, i.matched_at, i.closed,
  i.immediate, 'pending', $2, i.due_at, i.expires_at
FROM x
JOIN email_rule r ON r.rule_id = x.rule_id -- Đọc danh sách CŨ: phần này của câu thấy bảng như trước khi câu chạy.
CROSS JOIN LATERAL unnest(x.recipients) AS a (address)
JOIN email_item i ON i.rule_id = x.rule_id AND i.state = 'pending'
WHERE NOT a.address = ANY (r.recipients) -- Chỉ địa chỉ mới thêm.
  -- "Mọi nhóm" (NULL) phủ mọi mục; không thì mục của nhóm cũ không đi sang người mới.
  AND (x.group_id IS NULL OR i.rule_group_id IS NOT DISTINCT FROM x.group_id)
ORDER BY i.rule_id, i.subject_id, a.address, i.item_id -- Một bản cho mỗi cảnh báo, lấy mục cũ nhất.
ON CONFLICT DO NOTHING -- Người này đã có email của cảnh báo đó.`

// insertMatches biến mỗi cảnh báo mới thành một mục cho mỗi người nhận hiện tại của quy
// tắc, và trả số mục theo trạng thái. Cặp quy tắc và cảnh báo bị bỏ qua khi còn mục holds
// hay đã có mục của đúng lần khớp đó (cùng matched_at). $1: mảng JSON của intakeMatch; $2:
// bây giờ; $3: bây giờ cộng 5 phút; $4, $5: send_id của đợt bỏ vì quá cũ và vì hết hạn.
const insertMatches = `-- name: insert_matches
WITH m AS (
  SELECT x.*, decode(x.alert_id, 'hex') AS subject_id, r.name AS rule_name, r.group_id AS rule_group_id, r.recipients,
    r.digest_minutes
  FROM jsonb_to_recordset($1::jsonb) AS x (ord integer, rule_id uuid, alert_id text, severity_id smallint,
    detection_name text, machine_count integer, hostnames text[], group_names text[], event_count bigint,
    first_seen_at timestamptz, last_seen_at timestamptz, matched_at timestamptz, topic_at timestamptz,
    closed boolean, too_old boolean, age_seconds double precision, redelivery boolean)
  JOIN email_rule r ON r.rule_id = x.rule_id
  WHERE NOT EXISTS (SELECT FROM email_item i -- Đã có email (Q6), hay lần khớp này đã tới đây: bỏ qua cả cặp.
    WHERE i.rule_id = x.rule_id AND i.subject_id = decode(x.alert_id, 'hex')
      AND (i.holds OR i.matched_at = x.matched_at))
), ins AS (
  INSERT INTO email_item (rule_id, rule_name, rule_group_id, subject_id, address, severity_id, detection_name, machine_count,
    hostnames, group_names, event_count, first_seen_at, last_seen_at, matched_at, topic_at, closed, immediate,
    possibly_duplicate, state, created_at, due_at, expires_at, send_id, error_code, finished_at)
  SELECT m.rule_id, m.rule_name, m.rule_group_id, m.subject_id, a.address, m.severity_id, m.detection_name, m.machine_count,
    m.hostnames, m.group_names, m.event_count, m.first_seen_at, m.last_seen_at, m.matched_at, m.topic_at, m.closed,
    m.severity_id = 5, m.redelivery,
    CASE WHEN m.too_old THEN 'too_old' WHEN m.age_seconds >= 86400 THEN 'failed' ELSE 'pending' END,
    $2,
    -- Đến hạn gửi không sau hạn 24 giờ trừ một phút: lần khớp giao muộn còn sống ngắn hơn cửa sổ gom thì đi sớm,
    -- không hết hạn khi chưa được thử lần nào.
    greatest($2::timestamptz, least(
      coalesce((SELECT min(i.due_at) FROM email_item i -- Cửa sổ gom đang mở của cặp.
          WHERE i.rule_id = m.rule_id AND i.address = a.address AND i.state = 'pending' AND i.notice_group IS NULL
            AND i.due_at > $2 AND i.due_at <= $3),
        $2::timestamptz + make_interval(mins => m.digest_minutes)),
      $2::timestamptz + interval '24 hours' - make_interval(secs => m.age_seconds) - interval '1 minute')),
    $2::timestamptz + interval '24 hours' - make_interval(secs => m.age_seconds),
    CASE WHEN m.too_old THEN $4::uuid WHEN m.age_seconds >= 86400 THEN $5::uuid END,
    CASE WHEN NOT m.too_old AND m.age_seconds >= 86400 THEN 'EXPIRED' ELSE '' END,
    CASE WHEN m.too_old OR m.age_seconds >= 86400 THEN $2::timestamptz END
  FROM m CROSS JOIN LATERAL unnest(m.recipients) AS a (address)
  ORDER BY m.ord
  ON CONFLICT DO NOTHING
  RETURNING state
)
SELECT state, count(*) FROM ins WHERE state <> 'pending' GROUP BY state`

// applyUpdates đổi cờ đóng và mức của mục đang chờ; mức chỉ tăng, lên Nghiêm trọng thì mục
// được đi trước hạn (Đ19). $1: mảng JSON của intakeUpdate.
const applyUpdates = `-- name: apply_updates
UPDATE email_item i SET closed = u.closed, severity_id = greatest(i.severity_id, u.severity_id),
  immediate = i.immediate OR u.severity_id = 5
FROM (SELECT x.rule_id, decode(x.alert_id, 'hex') AS subject_id, x.closed, x.severity_id
      FROM jsonb_to_recordset($1::jsonb) AS x (rule_id uuid, alert_id text, closed boolean, severity_id smallint)) u
WHERE i.rule_id = u.rule_id AND i.subject_id = u.subject_id AND i.state = 'pending'`

// insertNotices tạo mục của thư báo, đến hạn ngay. $1: mảng JSON của intakeNotice; $2: bây
// giờ.
const insertNotices = `-- name: insert_notices
INSERT INTO email_item (rule_id, rule_name, rule_group_id, subject_id, address, notice_group, state, created_at, due_at,
  expires_at)
SELECT n.rule_id, r.name, r.group_id, uuid_send(n.notice_id), a.address, n.group_name, 'pending', $2, $2,
  $2::timestamptz + interval '24 hours'
FROM jsonb_to_recordset($1::jsonb) AS n (notice_id uuid, rule_id uuid, group_name text)
JOIN email_rule r ON r.rule_id = n.rule_id
CROSS JOIN LATERAL unnest(r.recipients) AS a (address)
WHERE NOT EXISTS (SELECT FROM email_item i -- Giao lại cùng một thư báo không sinh thư thứ hai.
  WHERE i.rule_id = n.rule_id AND i.subject_id = uuid_send(n.notice_id))
ON CONFLICT DO NOTHING`

// insertPairs tạo dòng cặp cho mọi mục đang chờ, và quên các lượt hỏng của cặp không còn
// mục cũ nào đang chờ. $1: ID các quy tắc trong lô; $2: bây giờ, đúng giá trị đã ghi vào
// created_at của mục mới.
const insertPairs = `-- name: insert_pairs
INSERT INTO email_pair (rule_id, address, notice)
SELECT DISTINCT i.rule_id, i.address, i.notice_group IS NOT NULL FROM email_item i
WHERE i.rule_id = ANY ($1::uuid[]) AND i.state = 'pending'
ON CONFLICT (rule_id, address, notice) DO UPDATE SET attempts = 0, next_try_at = NULL, error_code = ''
WHERE email_pair.attempts > 0 AND email_pair.send_id IS NULL AND email_pair.store_broken_since IS NULL
  AND NOT EXISTS (SELECT FROM email_item o WHERE o.rule_id = email_pair.rule_id AND o.address = email_pair.address
    AND (o.notice_group IS NOT NULL) = email_pair.notice AND o.state = 'pending' AND o.created_at <> $2)`

// IntakeEmail ghi cả lô in trong một giao dịch; trả nil nghĩa là đã lưu bền. Giao lại cùng
// lô không thêm gì.
//
// Tham số:
//   - in:  lô đã kiểm khuôn.
//   - now: giờ của dịch vụ, cho hạn gửi và hạn 24 giờ.
//
// Trả số mục đã đóng ngay theo trạng thái (too_old, failed), cho số đo. Lỗi là lỗi của kho,
// bên gọi phân loại tạm hay vĩnh viễn; khi đó không gì được ghi.
func (s *Store) IntakeEmail(ctx context.Context, in emailIntake, now time.Time) (map[string]int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("mở giao dịch nhận cảnh báo cần gửi: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.
	if _, err := tx.ExecContext(ctx, lockIntake); err != nil {
		return nil, fmt.Errorf("xếp hàng lần nhận: %w", err)
	}
	// run chạy một câu nhận mảng JSON của rows; lô không có phần đó thì không chạy.
	run := func(what, statement string, rows any, n int, args ...any) error {
		if n == 0 {
			return nil
		}
		document, err := json.Marshal(rows)
		if err != nil {
			return fmt.Errorf("mã hoá %s: %w", what, err)
		}
		if _, err := tx.ExecContext(ctx, statement, append([]any{string(document)}, args...)...); err != nil {
			return fmt.Errorf("ghi %s: %w", what, err)
		}
		return nil
	}
	if err := run("quy tắc", upsertRules, in.rules, len(in.rules), now); err != nil {
		return nil, err
	}
	closed, err := insertEmailMatches(ctx, tx, in.matches, now)
	if err != nil {
		return nil, err
	}
	if err := run("cập nhật", applyUpdates, in.updates, len(in.updates)); err != nil {
		return nil, err
	}
	if err := run("thư báo", insertNotices, in.notices, len(in.notices), now); err != nil {
		return nil, err
	}
	if len(in.rules) > 0 {
		if _, err := tx.ExecContext(ctx, insertPairs, in.ruleIDs(), now); err != nil {
			return nil, fmt.Errorf("ghi cặp chờ gửi: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("lưu lô cảnh báo cần gửi: %w", err)
	}
	return closed, nil
}

// insertEmailMatches chạy insert_matches và trả số mục đóng ngay theo trạng thái.
func insertEmailMatches(ctx context.Context, tx *sql.Tx, matches []intakeMatch, now time.Time) (map[string]int, error) {
	if len(matches) == 0 {
		return nil, nil
	}
	document, err := json.Marshal(matches)
	if err != nil {
		return nil, fmt.Errorf("mã hoá cảnh báo: %w", err)
	}
	rows, err := tx.QueryContext(ctx, insertMatches, string(document), now, now.Add(5*time.Minute), uuid.New(), uuid.New())
	if err != nil {
		return nil, fmt.Errorf("ghi cảnh báo cần gửi: %w", err)
	}
	defer func() { _ = rows.Close() }()
	closed := map[string]int{}
	for rows.Next() {
		var state string
		var n int
		if err := rows.Scan(&state, &n); err != nil {
			return nil, fmt.Errorf("ghi cảnh báo cần gửi: %w", err)
		}
		closed[state] = n
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ghi cảnh báo cần gửi: %w", err)
	}
	return closed, nil
}

// MissingEmailMatches trả chỉ số (từ 0) của các khoá mà kho chưa có: không có mục holds lẫn
// mục của đúng lần khớp đó (mục 25). Ba slice song song, mỗi chỉ số là một khoá.
//
// Trả lỗi khi không đọc được kho.
func (s *Store) MissingEmailMatches(ctx context.Context, rules []uuid.UUID, alerts [][]byte, matched []time.Time) ([]int, error) {
	rows, err := s.db.QueryContext(ctx, `-- name: missing_keys
SELECT k.ord FROM unnest($1::uuid[], $2::bytea[], $3::timestamptz[]) WITH ORDINALITY AS k(rule_id, alert_id, matched_at, ord)
WHERE NOT EXISTS (SELECT FROM email_item i
  WHERE i.rule_id = k.rule_id AND i.subject_id = k.alert_id AND (i.holds OR i.matched_at = k.matched_at))
ORDER BY k.ord`, rules, alerts, matched)
	if err != nil {
		return nil, fmt.Errorf("đối soát cảnh báo đã nhận: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var missing []int
	for rows.Next() {
		var ord int
		if err := rows.Scan(&ord); err != nil {
			return nil, fmt.Errorf("đối soát cảnh báo đã nhận: %w", err)
		}
		missing = append(missing, ord-1) // ORDINALITY đếm từ 1.
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đối soát cảnh báo đã nhận: %w", err)
	}
	return missing, nil
}
