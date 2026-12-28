package integrationservice

// Kho của luồng gửi email (LLD 06.22 mục 22.2 tới 22.5): khoá "chỉ một bản gửi", nhả lượt bỏ
// dở, giành một cặp, đếm lượt trước dấu chấm, ghi kết quả và đóng mục quá hạn. Mọi mốc giờ
// đem so đều do đồng hồ của dịch vụ cấp qua tham số.
//
// Ba luật giữ cho các việc chạy song song không làm hỏng nhau: chỉ việc nhận tạo mục; mục chỉ
// đổi từ pending sang một trạng thái kết thúc; một cặp đang gửi thì chỉ lượt đó đóng mục của
// nó. Việc giành và việc quét hạn đều khoá dòng cặp trước.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
)

// emailSenderLock là số của khoá tư vấn "chỉ một bản gửi email", khác khoá của luồng SIEM.
const emailSenderLock int64 = 0x4544524d41494c01 // "EDRMAIL" + 1.

// sweepBatch là số mục nhiều nhất một lần quét hạn đóng.
const sweepBatch = 1000

// purgeBatch là số dòng lịch sử nhiều nhất một giao dịch dọn xoá.
const purgeBatch = 1000

// pairKey nhận diện một cặp: quy tắc, người nhận, và loại thư.
type pairKey struct {
	rule    uuid.UUID // Quy tắc.
	address string    // Người nhận, chữ thường.
	notice  bool      // true: thư báo nhóm không còn.
}

// text là khoá dạng chữ mà pick_pair so trong danh sách cặp đang nghỉ.
func (k pairKey) text() string {
	return k.rule.String() + " " + k.address + " " + strconv.FormatBool(k.notice)
}

// claimedItem là một mục nằm trong thư của một lượt gửi, đúng như claim_items đọc.
type claimedItem struct {
	id           int64          // item_id.
	subjectID    []byte         // alert_id (32 byte) hay notice_id (16 byte).
	noticeGroup  sql.NullString // Tên nhóm không còn, ở thư báo.
	severity     int            // 0 ở thư báo.
	detection    string         // Tên luật.
	machineCount int            // Tổng số Máy.
	hostnames    []string       // Tên Máy.
	groupNames   []string       // Tên nhóm.
	eventCount   int64          // "Số lần".
	firstSeen    sql.NullTime   // NULL ở thư báo.
	lastSeen     sql.NullTime   // NULL ở thư báo.
	matchedAt    sql.NullTime   // NULL ở thư báo.
	topicAt      sql.NullTime   // Giờ broker nhận bản tin, để đo độ trễ.
}

// emailClaim là một lượt gửi vừa giành được.
type emailClaim struct {
	key      pairKey       // Cặp.
	ruleName string        // Tên quy tắc hiện tại.
	attempts int           // Số lượt hỏng liền nhau trước lượt này.
	items    []claimedItem // Nội dung thư; rỗng khi cả loạt vừa bị đóng vì cảnh báo đã đóng.
	closed   int           // Số mục bị đóng ALERT_CLOSED trong lúc giành.
}

// emailOutcome là kết quả của một lượt gửi, theo bảng ở mục 22.3.
type emailOutcome string

const (
	outcomeSent      emailOutcome = "sent"      // Máy chủ trả 2xx sau dấu chấm.
	outcomeRejected  emailOutcome = "rejected"  // Từ chối hẳn người nhận hay nội dung.
	outcomeTemporary emailOutcome = "temporary" // Chưa nhận, thử lại được.
	outcomeUnknown   emailOutcome = "unknown"   // Dấu chấm đã ghi, không có trả lời rõ.
)

// attemptResult là những gì cần ghi về một lượt gửi.
type attemptResult struct {
	outcome emailOutcome // Kết quả.
	code    string       // Mã ở mục 21.2; rỗng khi được nhận.
	reply   int          // Mã ba chữ số của máy chủ; 0 khi không có.
	link    bool         // Lỗi đường: mọi thư đều hỏng theo.
}

// finishedAttempt là những gì một lần ghi kết quả đã đổi.
type finishedAttempt struct {
	fenced  bool // true: lượt đã bị phiên khác dọn, không ghi gì.
	settled int  // Số mục vừa kết thúc (sent hay failed).
}

// emailQueue là kho của luồng gửi email trên database edr_integration_service.
type emailQueue struct {
	db *sql.DB // Pool của role integration_service_runtime.
}

// acquire giành khoá gửi trên một kết nối riêng. held=false khi bản khác đang giữ. Bên gọi
// trả kết nối đã giữ khoá bằng discard: trả về pool thì khoá còn nguyên.
func (q *emailQueue) acquire(ctx context.Context) (conn *sql.Conn, held bool, err error) {
	conn, err = q.db.Conn(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("lấy kết nối cho khoá gửi email: %w", err)
	}
	if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", emailSenderLock).Scan(&held); err != nil {
		discard(conn)
		return nil, false, fmt.Errorf("giành khoá gửi email: %w", err)
	}
	if !held {
		_ = conn.Close() // Trả về pool; không có khoá nào để nhả.
		return nil, false, nil
	}
	return conn, true, nil
}

// smtpConfig đọc cấu hình máy chủ email; found=false khi chưa khai.
func (q *emailQueue) smtpConfig(ctx context.Context) (smtpConfig, bool, error) {
	return scanSmtpConfig(q.db.QueryRowContext(ctx, selectSmtpConfig))
}

// stuckPair là một cặp còn mang lượt mà không worker nào đang giữ.
type stuckPair struct {
	key    pairKey   // Cặp.
	sendID uuid.UUID // Lượt bỏ dở.
}

// stuckPairs trả các lượt bỏ dở, đọc trên kết nối giữ khoá: chỉ bản còn giữ khoá mới nhả.
//
// Tham số:
//   - held: send_id các worker đang giữ, đọc trước câu này.
//   - all:  true khi vừa giành khoá, mọi lượt đều của phiên trước.
//   - now:  bây giờ; lượt mới giành dưới 30 giây được để yên.
func (q *emailQueue) stuckPairs(ctx context.Context, conn *sql.Conn, held []uuid.UUID, all bool, now time.Time) ([]stuckPair, error) {
	rows, err := conn.QueryContext(ctx, `-- name: stuck_pairs
SELECT rule_id, address, notice, send_id FROM email_pair
WHERE send_id IS NOT NULL AND send_id <> ALL (coalesce($1::uuid[], '{}'))
  AND ($2::boolean OR started_at <= $3::timestamptz - interval '30 seconds'
    OR started_at > $3::timestamptz + interval '1 minute')`, held, all, now)
	if err != nil {
		return nil, fmt.Errorf("tìm lượt gửi bỏ dở: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []stuckPair
	for rows.Next() {
		var p stuckPair
		if err := rows.Scan(&p.key.rule, &p.key.address, &p.key.notice, &p.sendID); err != nil {
			return nil, fmt.Errorf("tìm lượt gửi bỏ dở: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("tìm lượt gửi bỏ dở: %w", err)
	}
	return out, nil
}

// recoverPair trả một cặp về rảnh. Lượt đã tới mark_committing tính là một lượt hỏng.
func (q *emailQueue) recoverPair(ctx context.Context, conn *sql.Conn, p stuckPair) error {
	_, err := conn.ExecContext(ctx, `-- name: recover_pair
UPDATE email_pair SET attempts = attempts + committed::integer, next_try_at = NULL, send_id = NULL, claimed = NULL,
  committed = false, started_at = NULL
WHERE rule_id = $1 AND address = $2 AND notice = $3 AND send_id = $4`, p.key.rule, p.key.address, p.key.notice, p.sendID)
	if err != nil {
		return fmt.Errorf("nhả lượt gửi bỏ dở: %w", err)
	}
	return nil
}

// pickPair chọn và khoá một cặp có việc (mục 22.2). $1: bây giờ; $2: bây giờ cộng 10 phút;
// $3: true ở worker ưu tiên cặp đang thử lại; $4: khoá các cặp đang cho nghỉ.
const pickPair = `-- name: pick_pair
SELECT p.rule_id, p.address, p.notice, p.attempts, q.free, r.name
FROM email_pair p
JOIN email_rule r ON r.rule_id = p.rule_id AND p.address = ANY (r.recipients) -- Người đã gỡ thì không gửi.
CROSS JOIN LATERAL ( -- Trần Q7 của cặp.
  SELECT p.attempts = 0 AND (SELECT count(*) FROM unnest(p.immediate_at) AS t
    WHERE t > $1::timestamptz - interval '10 minutes' AND t <= $1::timestamptz + interval '5 minutes') < 10 AS free
) q
CROSS JOIN LATERAL (
  SELECT min(i.due_at) AS due_at, max(i.severity_id) AS severity_id, bool_or(i.immediate AND q.free) AS immediate
  FROM email_item i
  WHERE i.rule_id = p.rule_id AND i.address = p.address AND i.state = 'pending'
    AND (i.notice_group IS NOT NULL) = p.notice AND i.expires_at > $1 AND i.unknown_count < 3
    AND (i.due_at <= $1 OR i.due_at > $2 OR p.attempts > 0 OR (i.immediate AND q.free))
) d
WHERE p.send_id IS NULL AND d.due_at IS NOT NULL
  AND (p.next_try_at IS NULL OR p.next_try_at <= $1 OR p.next_try_at > $2)
  AND (p.rule_id::text || ' ' || p.address || ' ' || p.notice::text) <> ALL (coalesce($4::text[], '{}'))
ORDER BY ((p.attempts > 0) <> $3), -- Loại cặp worker này ưu tiên.
  p.next_try_at NULLS FIRST, -- Giữa các cặp đang thử lại: cặp chờ lâu nhất trước, để không cặp nào bị bỏ đói.
  p.notice, NOT d.immediate, d.severity_id DESC, d.due_at -- Cảnh báo trước thư báo; đi sớm, mức cao, chờ lâu trước.
LIMIT 1
FOR UPDATE OF p SKIP LOCKED -- Worker khác bỏ qua cặp này thay vì đứng chờ.`

// claim giành một cặp có việc trong một giao dịch: chọn và khoá cặp, đóng phần đã đóng, lấy
// mục, ghi lượt.
//
// Tham số:
//   - sendID:     ID của lượt, đã nằm trong tập "đang giữ" của tiến trình.
//   - now:        giờ của lượt này.
//   - retryFirst: worker ưu tiên cặp đang thử lại.
//   - resting:    khoá các cặp kho vừa từ chối ghi.
//
// Trả claim=nil khi không có việc. picked khác nil khi lỗi xảy ra sau khi đã chọn được cặp,
// để bên gọi cho riêng cặp đó nghỉ.
func (q *emailQueue) claim(ctx context.Context, sendID uuid.UUID, now time.Time, retryFirst bool, resting []string) (claim *emailClaim, picked *emailClaim, err error) {
	tx, err := q.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("mở giao dịch giành lượt gửi: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.

	found := &emailClaim{}
	var free bool // Cặp còn được lấy mục trước hạn.
	clockAhead := now.Add(10 * time.Minute)
	err = tx.QueryRowContext(ctx, pickPair, now, clockAhead, retryFirst, resting).
		Scan(&found.key.rule, &found.key.address, &found.key.notice, &found.attempts, &free, &found.ruleName)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("chọn cặp cần gửi: %w", err)
	}
	k := found.key

	closed, err := tx.ExecContext(ctx, `-- name: close_closed
UPDATE email_item SET state = 'closed', error_code = 'ALERT_CLOSED', send_id = $6, finished_at = $3
WHERE rule_id = $1 AND address = $2 AND state = 'pending' AND notice_group IS NULL AND closed
  AND (due_at <= $3 OR due_at > $4 OR $5) AND NOT $7`, // $7: thư báo không đụng mục cảnh báo.
		k.rule, k.address, now, clockAhead, found.attempts > 0, uuid.New(), k.notice)
	if err != nil {
		return nil, found, fmt.Errorf("đóng cảnh báo đã đóng: %w", err)
	}
	n, err := closed.RowsAffected()
	if err != nil {
		return nil, found, fmt.Errorf("đóng cảnh báo đã đóng: %w", err)
	}
	found.closed = int(n)

	early, err := claimItems(ctx, tx, found, now, clockAhead, free)
	if err != nil {
		return nil, found, err
	}
	if len(found.items) > 0 {
		ids := make([]int64, len(found.items))
		for i, item := range found.items {
			ids[i] = item.id
		}
		if _, err := tx.ExecContext(ctx, `-- name: claim_pair
UPDATE email_pair SET send_id = $4, claimed = $5, committed = false, started_at = $6,
  immediate_at = CASE WHEN $7::boolean -- Bỏ giờ đã quá 10 phút rồi thêm giờ của lượt này.
    THEN ARRAY(SELECT t FROM unnest(immediate_at) AS t WHERE t > $6::timestamptz - interval '10 minutes') || $6::timestamptz
    ELSE immediate_at END
WHERE rule_id = $1 AND address = $2 AND notice = $3`, k.rule, k.address, k.notice, sendID, ids, now, early); err != nil {
			return nil, found, fmt.Errorf("ghi lượt gửi: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, found, fmt.Errorf("giành lượt gửi: %w", err)
	}
	return found, nil, nil
}

// claimItems đọc các mục của lượt vào claim. early=true khi có mục đi trước hạn nhờ trần còn
// chỗ.
func claimItems(ctx context.Context, tx *sql.Tx, claim *emailClaim, now, clockAhead time.Time, free bool) (early bool, err error) {
	rows, err := tx.QueryContext(ctx, `-- name: claim_items
SELECT item_id, subject_id, notice_group, severity_id, detection_name, machine_count, to_json(hostnames),
  to_json(group_names), event_count, first_seen_at, last_seen_at, matched_at, topic_at,
  $7::boolean AND immediate AND due_at > $4 AS early
FROM email_item
WHERE rule_id = $1 AND address = $2 AND state = 'pending' AND (notice_group IS NOT NULL) = $3 AND expires_at > $4
  AND unknown_count < 3 -- Mục đủ 3 lượt không rõ để quét hạn đóng.
  AND (due_at <= $4 OR due_at > $5 OR $6 OR (immediate AND $7))
ORDER BY severity_id DESC, matched_at DESC, item_id`,
		claim.key.rule, claim.key.address, claim.key.notice, now, clockAhead, claim.attempts > 0, free)
	if err != nil {
		return false, fmt.Errorf("đọc mục của lượt gửi: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var item claimedItem
		var hostnames, groups []byte
		var isEarly bool
		if err := rows.Scan(&item.id, &item.subjectID, &item.noticeGroup, &item.severity, &item.detection, &item.machineCount,
			&hostnames, &groups, &item.eventCount, &item.firstSeen, &item.lastSeen, &item.matchedAt, &item.topicAt, &isEarly); err != nil {
			return false, fmt.Errorf("đọc mục của lượt gửi: %w", err)
		}
		if err := errors.Join(json.Unmarshal(hostnames, &item.hostnames), json.Unmarshal(groups, &item.groupNames)); err != nil {
			return false, fmt.Errorf("đọc mục của lượt gửi: %w", err)
		}
		early = early || isEarly
		claim.items = append(claim.items, item)
	}
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("đọc mục của lượt gửi: %w", err)
	}
	return early, nil
}

// markCommitting đếm một lượt chưa rõ cho các mục của lượt, TRƯỚC khi dấu chấm được ghi, nên
// chết hay không ghi được kết quả thì vẫn đã đếm. Trả false khi lượt đã bị phiên khác dọn.
func (q *emailQueue) markCommitting(ctx context.Context, k pairKey, sendID uuid.UUID) (bool, error) {
	var n int
	err := q.db.QueryRowContext(ctx, `-- name: mark_committing
WITH p AS (
  UPDATE email_pair SET committed = true WHERE rule_id = $1 AND address = $2 AND notice = $3 AND send_id = $4
  RETURNING claimed
), c AS (
  UPDATE email_item i SET unknown_count = i.unknown_count + 1 FROM p
  WHERE i.item_id = ANY (p.claimed) AND i.state = 'pending'
)
SELECT count(*) FROM p`, k.rule, k.address, k.notice, sendID).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("đếm lượt trước dấu chấm: %w", err)
	}
	return n == 1, nil
}

// releasePair trả cặp về rảnh. $1–$3: cặp; $4: attempts mới; $5: next_try_at; $6: mã lỗi;
// $7: bây giờ khi kho từ chối ghi cặp này, không thì NULL; $8: send_id của lượt.
const releasePair = `-- name: release_pair
UPDATE email_pair SET attempts = $4, next_try_at = $5, error_code = $6,
  store_broken_since = CASE WHEN $7::timestamptz IS NOT NULL THEN coalesce(store_broken_since, $7) END,
  send_id = NULL, claimed = NULL, committed = false, started_at = NULL
WHERE rule_id = $1 AND address = $2 AND notice = $3 AND (send_id IS NULL OR send_id = $8)`

// finish ghi kết quả một lượt trong một giao dịch: rào, đóng hay trừ lại mục, trả cặp, ghi
// tình trạng.
//
// Tham số:
//   - claim, sendID: lượt.
//   - result:        kết quả.
//   - now:           giờ ghi vào finished_at và tình trạng.
//   - retryAt:       sớm nhất được thử lại khi kết quả là temporary hay unknown.
func (q *emailQueue) finish(ctx context.Context, claim *emailClaim, sendID uuid.UUID, result attemptResult, now, retryAt time.Time) (finishedAttempt, error) {
	var out finishedAttempt
	tx, err := q.db.BeginTx(ctx, nil)
	if err != nil {
		return out, fmt.Errorf("mở giao dịch ghi kết quả gửi: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.

	k := claim.key
	var document []byte // claimed dạng JSON.
	var committed bool
	err = tx.QueryRowContext(ctx, `-- name: fence_result
SELECT to_json(claimed), committed FROM email_pair
WHERE rule_id = $1 AND address = $2 AND notice = $3 AND send_id = $4 FOR UPDATE`, k.rule, k.address, k.notice, sendID).
		Scan(&document, &committed)
	if errors.Is(err, sql.ErrNoRows) {
		out.fenced = true // Phiên khác đã dọn lượt này: bỏ cả kết quả.
		return out, nil
	}
	if err != nil {
		return out, fmt.Errorf("rào kết quả gửi: %w", err)
	}
	var ids []int64
	if err := json.Unmarshal(document, &ids); err != nil {
		return out, fmt.Errorf("rào kết quả gửi: %w", err)
	}

	attempts, next, code := 0, sql.NullTime{}, ""
	switch result.outcome {
	case outcomeSent, outcomeRejected:
		state := "sent"
		if result.outcome == outcomeRejected {
			state, code = "failed", result.code
		}
		counted := 0 // Lượt đã đếm ở mark_committing thì trừ lại: đã có câu trả lời rõ.
		if committed {
			counted = 1
		}
		settled, err := tx.ExecContext(ctx, `-- name: settle_items
UPDATE email_item SET state = $2, send_id = $3, finished_at = $4, error_code = $5, smtp_code = $6,
  unknown_count = unknown_count - $7
WHERE item_id = ANY ($1::bigint[]) AND state = 'pending'`,
			ids, state, sendID, now, code, sql.NullInt32{Int32: int32(result.reply), Valid: result.reply != 0}, counted) // #nosec G115 -- mã ba chữ số.
		if err != nil {
			return out, fmt.Errorf("đóng mục của lượt gửi: %w", err)
		}
		n, err := settled.RowsAffected()
		if err != nil {
			return out, fmt.Errorf("đóng mục của lượt gửi: %w", err)
		}
		out.settled = int(n)
	case outcomeTemporary, outcomeUnknown:
		if result.outcome == outcomeTemporary && committed { // Máy chủ nói chưa nhận.
			if _, err := tx.ExecContext(ctx, `-- name: uncount_attempt
UPDATE email_item SET unknown_count = unknown_count - 1 WHERE item_id = ANY ($1::bigint[]) AND state = 'pending'`, ids); err != nil {
				return out, fmt.Errorf("trừ lại lượt đã đếm: %w", err)
			}
		}
		attempts, next, code = claim.attempts+1, sql.NullTime{Time: retryAt, Valid: true}, result.code
	}
	if _, err := tx.ExecContext(ctx, releasePair, k.rule, k.address, k.notice, attempts, next, code, sql.NullTime{}, sendID); err != nil {
		return out, fmt.Errorf("trả cặp sau lượt gửi: %w", err)
	}
	if result.outcome == outcomeSent {
		_, err = tx.ExecContext(ctx, `-- name: smtp_success
UPDATE smtp_status SET last_success_at = $1, link_failing_since = NULL, delivery_failing_since = NULL WHERE id = 1`, now)
	} else {
		// CASE không có ELSE: lỗi không phải lỗi đường thì xoá mốc, vì tới được RCPT là đường thông.
		_, err = tx.ExecContext(ctx, `-- name: smtp_failure
UPDATE smtp_status SET
  link_failing_since = CASE WHEN $1::boolean THEN coalesce(link_failing_since, $3::timestamptz) END,
  delivery_failing_since = coalesce(delivery_failing_since, $3),
  last_error_code = $2, last_error_at = $3
WHERE id = 1`, result.link, result.code, now)
	}
	if err != nil {
		return out, fmt.Errorf("ghi tình trạng gửi email: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return out, fmt.Errorf("ghi kết quả gửi: %w", err)
	}
	return out, nil
}

// rest cho một cặp nghỉ vì kho từ chối ghi nó (Đ36): câu chạy ở giao dịch riêng, sau giao
// dịch đã bị huỷ.
//
// Tham số:
//   - attempts: số lượt hỏng mới.
//   - until:    sớm nhất được thử lại.
//   - now:      mốc "kho từ chối từ lúc này"; mốc đầu được giữ.
func (q *emailQueue) rest(ctx context.Context, k pairKey, sendID uuid.UUID, attempts int, until, now time.Time) error {
	if _, err := q.db.ExecContext(ctx, releasePair, k.rule, k.address, k.notice, attempts, until,
		contract.CodeStoreRejected, now, sendID); err != nil {
		return fmt.Errorf("cho cặp gửi email nghỉ: %w", err)
	}
	return nil
}

// purge xoá tối đa purgeBatch mục đã kết thúc trước cutoff, cũ nhất trước, trong một giao dịch
// (mục 22.5). Mục đang chờ chưa có finished_at nên không bao giờ bị xoá. Xoá mục là quên cả
// khoá loại trùng của nó: cảnh báo cũ hơn 30 ngày khớp lại thì có email mới.
//
// Tham số:
//   - cutoff: bây giờ trừ hạn lưu, theo đồng hồ của dịch vụ.
//
// Trả số dòng đã xoá. Lỗi là lỗi của kho.
func (q *emailQueue) purge(ctx context.Context, cutoff time.Time) (int64, error) {
	result, err := q.db.ExecContext(ctx, `-- name: purge_history
DELETE FROM email_item WHERE item_id IN (
  SELECT item_id FROM email_item WHERE state <> 'pending' AND finished_at < $1 ORDER BY finished_at LIMIT $2)`,
		cutoff, purgeBatch)
	if err != nil {
		return 0, fmt.Errorf("dọn lịch sử email: %w", err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("dọn lịch sử email: %w", err)
	}
	return deleted, nil
}

// sweep đóng tối đa sweepBatch mục quá hạn, đã đủ ba lượt không rõ, hay của người đã gỡ; cặp
// đang gửi để lại cho lần sau (mục 22.5).
//
// Tham số:
//   - now:   giờ của lần quét.
//   - batch: send_id của đợt bỏ.
//   - only:  chỉ quét một cặp quy tắc và địa chỉ; nil là mọi cặp.
//
// Trả số mục đóng theo trạng thái và tổng số.
func (q *emailQueue) sweep(ctx context.Context, now time.Time, batch uuid.UUID, only *pairKey) (map[string]int, int, error) {
	var rule uuid.NullUUID
	var address sql.NullString
	if only != nil {
		rule, address = uuid.NullUUID{UUID: only.rule, Valid: true}, sql.NullString{String: only.address, Valid: true}
	}
	rows, err := q.db.QueryContext(ctx, `-- name: sweep_items
WITH x AS (
  SELECT i.item_id,
    CASE WHEN i.address = ANY (r.recipients) THEN 'failed' ELSE 'removed' END AS state,
    CASE WHEN NOT i.address = ANY (r.recipients) THEN 'RECIPIENT_REMOVED'
         WHEN i.unknown_count >= 3 THEN 'DELIVERY_UNKNOWN' ELSE 'EXPIRED' END AS error_code
  FROM email_item i
  JOIN email_rule r ON r.rule_id = i.rule_id
  JOIN email_pair p ON p.rule_id = i.rule_id AND p.address = i.address AND p.notice = (i.notice_group IS NOT NULL)
  WHERE i.state = 'pending' AND p.send_id IS NULL
    AND (i.expires_at <= $1 OR i.unknown_count >= 3 OR NOT i.address = ANY (r.recipients))
    AND ($3::uuid IS NULL OR (i.rule_id = $3 AND i.address = $4))
  LIMIT $5
  FOR UPDATE OF i, p SKIP LOCKED -- Không chen vào việc giành đang khoá cặp.
), u AS (
  UPDATE email_item i SET state = x.state, error_code = x.error_code, send_id = $2, finished_at = $1
  FROM x WHERE i.item_id = x.item_id
  RETURNING i.state
)
SELECT state, count(*) FROM u GROUP BY state`, now, batch, rule, address, sweepBatch)
	if err != nil {
		return nil, 0, fmt.Errorf("đóng mục quá hạn: %w", err)
	}
	defer func() { _ = rows.Close() }()
	closed, total := map[string]int{}, 0
	for rows.Next() {
		var state string
		var n int
		if err := rows.Scan(&state, &n); err != nil {
			return nil, 0, fmt.Errorf("đóng mục quá hạn: %w", err)
		}
		closed[state], total = n, total+n
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("đóng mục quá hạn: %w", err)
	}
	return closed, total, nil
}

// sweepPairs trả các cặp đang có mục cần đóng; chỉ dùng khi sweep gặp lỗi vĩnh viễn.
func (q *emailQueue) sweepPairs(ctx context.Context, now time.Time) ([]pairKey, error) {
	rows, err := q.db.QueryContext(ctx, `-- name: sweep_pairs
SELECT DISTINCT i.rule_id, i.address FROM email_item i JOIN email_rule r ON r.rule_id = i.rule_id
WHERE i.state = 'pending' AND (i.expires_at <= $1 OR i.unknown_count >= 3 OR NOT i.address = ANY (r.recipients))`, now)
	if err != nil {
		return nil, fmt.Errorf("tìm cặp cần đóng mục: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []pairKey
	for rows.Next() {
		var k pairKey
		if err := rows.Scan(&k.rule, &k.address); err != nil {
			return nil, fmt.Errorf("tìm cặp cần đóng mục: %w", err)
		}
		out = append(out, k)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("tìm cặp cần đóng mục: %w", err)
	}
	return out, nil
}
