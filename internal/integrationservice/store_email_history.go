package integrationservice

// Đọc lịch sử gửi email và tình trạng gửi theo quy tắc (06.22 mục 25.2). Lịch sử không có bảng
// riêng: mỗi dòng là một nhóm mục email_item, tức một thư tới một người. Mục đang chờ gộp theo
// cặp (quy tắc, người nhận, loại thư); mục đã kết thúc gộp theo (giờ kết thúc, lượt, quy tắc,
// người nhận, loại thư). Loại thư nằm trong khoá vì một đợt quét hạn đóng cả thư báo lẫn cảnh
// báo của một người bằng cùng một lượt, mà hai loại không bao giờ chung thư (Đ15). Mã của một
// dòng là item_id nhỏ nhất của nhóm.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
)

const (
	historyWaitingLimit = 500 // Số dòng đang chờ nhiều nhất của trang đầu.
	historyItemPage     = 100 // Số cảnh báo một trang khi mở một dòng.
)

// errHistoryLineGone báo mã dòng không còn mục nào: chưa từng có, hay đã bị dọn.
var errHistoryLineGone = errors.New("không còn dòng lịch sử này")

// historyKey là khoá của dòng cuối trang trước, đi trong mã trang. Trang sau lấy các dòng đứng
// sau nó, nên thư mới tới (đứng trước) không làm lặp hay sót.
type historyKey struct {
	FinishedAt int64     `json:"f"` // Giờ kết thúc, micro giây Unix: đúng độ mịn của cột timestamptz.
	SendID     uuid.UUID `json:"s"` // Lượt đã đóng nhóm.
	RuleID     uuid.UUID `json:"r"` // Quy tắc.
	Address    string    `json:"a"` // Người nhận.
	Notice     bool      `json:"n"` // Thư báo.
}

// historyQuery là một lời tìm đã kiểm khuôn.
type historyQuery struct {
	address string        // Địa chỉ chữ thường; rỗng: mọi người nhận.
	rule    uuid.NullUUID // Quy tắc; không hợp lệ: mọi quy tắc.
	result  string        // Tên kết quả theo contract; rỗng: mọi kết quả.
	after   *historyKey   // Khoá của dòng cuối trang trước; nil ở trang đầu.
	size    int           // Số dòng đã kết thúc của trang.
}

// historyLine là một dòng lịch sử.
type historyLine struct {
	entryID     int64        // item_id nhỏ nhất của nhóm.
	ruleID      uuid.UUID    // Quy tắc.
	ruleName    string       // Tên lúc tạo mục.
	address     string       // Người nhận.
	notice      bool         // Thư báo nhóm không còn.
	createdAt   time.Time    // Mục cũ nhất được lưu lúc nào.
	finishedAt  sql.NullTime // Lúc đóng; không hợp lệ khi đang chờ.
	alertCount  int64        // Số cảnh báo; 0 ở thư báo.
	topSeverity int16        // Mức cao nhất; 0 ở thư báo.
	result      string       // Tên kết quả theo contract.
	errorCode   string       // Lý do; dòng đang chờ mang lỗi của lượt gần nhất.
}

// historyPage là một trang lịch sử.
type historyPage struct {
	lines            []historyLine // Dòng đang chờ (chỉ trang đầu) rồi dòng đã kết thúc; mới trước.
	next             *historyKey   // Khoá để lấy trang sau; nil là hết.
	waitingTruncated bool          // Còn dòng đang chờ ngoài historyWaitingLimit.
}

// historyAlert là một mục trong dòng đang mở.
type historyAlert struct {
	itemID       int64     // Khoá để phân trang.
	subjectID    []byte    // alert_id; rỗng ở thư báo.
	noticeGroup  string    // Tên nhóm không còn; rỗng khi là cảnh báo.
	detection    string    // Tên luật.
	severity     int16     // Mức.
	hostnames    []string  // Tên tối đa 10 Máy.
	closed       bool      // Cảnh báo đã đóng.
	matchedAt    time.Time // Lúc khớp; thư báo dùng lúc lưu.
	unknownCount int16     // Số lượt không rõ máy chủ đã nhận chưa.
	errorCode    string    // Lý do không gửi của riêng mục.
}

// historyDetail là một dòng kèm một trang mục của nó.
type historyDetail struct {
	line     historyLine    // Tóm tắt cả nhóm, không chỉ trang đang xem.
	alerts   []historyAlert // Một trang mục, theo item_id.
	nextItem int64          // item_id cuối trang khi còn nữa; 0 là hết.
	smtpCode int32          // Mã của máy chủ thư; 0 khi không có.
	attempts int32          // Dòng đang chờ: số lượt hỏng liền nhau.
}

// ruleHealth là tình trạng gửi 24 giờ qua của một quy tắc; số đếm là số thư, không phải số
// cảnh báo.
type ruleHealth struct {
	ruleID     uuid.UUID    // Quy tắc.
	waiting    int64        // Thư đang chờ.
	failed     int64        // Thư không gửi được.
	rejected   int64        // Địa chỉ bị máy chủ từ chối hẳn.
	lastSentAt sql.NullTime // Lần gửi được gần nhất còn trong lịch sử.
}

// snapshot chạy read trong một giao dịch chỉ đọc nhìn thấy đúng một thời điểm, để một thư đi
// giữa hai câu không hiện hai lần hay biến mất khỏi một lời đọc.
func (s *Store) snapshot(ctx context.Context, read func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return fmt.Errorf("mở giao dịch đọc lịch sử email: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Giao dịch chỉ đọc: không có gì để commit.
	return read(tx)
}

// searchWaiting là câu của dòng đang chờ. $1: địa chỉ (rỗng: mọi); $2: quy tắc (NULL: mọi);
// $3: giới hạn cộng 1, dòng thừa báo còn nữa.
const searchWaiting = `-- name: search_waiting
SELECT min(i.item_id), i.rule_id, i.address, p.notice, min(i.rule_name), min(i.created_at),
  count(*) FILTER (WHERE NOT p.notice), max(i.severity_id), min(p.error_code)
FROM email_item i
JOIN email_pair p ON p.rule_id = i.rule_id AND p.address = i.address AND p.notice = (i.notice_group IS NOT NULL)
WHERE i.state = 'pending' AND ($1::text = '' OR i.address = $1) AND ($2::uuid IS NULL OR i.rule_id = $2)
GROUP BY i.rule_id, i.address, p.notice
ORDER BY min(i.created_at) DESC, min(i.item_id) DESC
LIMIT $3`

// searchHistory là câu của dòng đã kết thúc. $1–$5: khoá dòng cuối trang trước (NULL ở trang
// đầu); $6: địa chỉ (rỗng: mọi); $7: quy tắc (NULL: mọi); $8: kết quả (rỗng: mọi); $9: cỡ
// trang cộng 1.
const searchHistory = `-- name: search_history
SELECT min(item_id), rule_id, address, notice_group IS NOT NULL, min(rule_name), min(created_at), finished_at, send_id,
  count(*) FILTER (WHERE notice_group IS NULL), max(severity_id), min(state), min(error_code),
  bool_or(possibly_duplicate OR unknown_count > 0)
FROM email_item
WHERE state <> 'pending'
  AND ($1::timestamptz IS NULL
    OR (finished_at, send_id, rule_id, address, notice_group IS NOT NULL) < ($1, $2::uuid, $3::uuid, $4::text, $5::boolean))
  AND ($6::text = '' OR address = $6)
  AND ($7::uuid IS NULL OR rule_id = $7)
GROUP BY finished_at, send_id, rule_id, address, notice_group IS NOT NULL
HAVING CASE $8::text
    WHEN '' THEN true
    WHEN 'sent' THEN bool_and(state = 'sent') AND NOT bool_or(possibly_duplicate OR unknown_count > 0)
    WHEN 'possibly_duplicate' THEN bool_and(state = 'sent') AND bool_or(possibly_duplicate OR unknown_count > 0)
    ELSE bool_or(state = $8) -- failed, too_old, closed, removed: tên kết quả trùng tên trạng thái.
  END
ORDER BY finished_at DESC, send_id DESC, rule_id DESC, address DESC, (notice_group IS NOT NULL) DESC
LIMIT $9`

// resultOf đổi trạng thái của một nhóm sang tên kết quả. duplicate chỉ có nghĩa với thư đã gửi:
// thư không gửi được mà có lượt không rõ vẫn là không gửi được.
func resultOf(state string, duplicate bool) string {
	switch {
	case state == "pending":
		return contract.ResultWaiting
	case state == "sent" && duplicate:
		return contract.ResultPossiblyDuplicate
	default:
		return state // sent, failed, too_old, closed, removed.
	}
}

// EmailHistory trả một trang lịch sử theo query. Dòng đang chờ chỉ có ở trang đầu; lọc theo
// kết quả "đang chờ" thì chỉ đọc chúng, lọc theo kết quả khác thì không đọc chúng.
//
// Lỗi là lỗi của kho.
func (s *Store) EmailHistory(ctx context.Context, query historyQuery) (historyPage, error) {
	var page historyPage
	err := s.snapshot(ctx, func(tx *sql.Tx) error {
		if query.after == nil && (query.result == "" || query.result == contract.ResultWaiting) {
			if err := readWaiting(ctx, tx, query, &page); err != nil {
				return err
			}
		}
		if query.result == contract.ResultWaiting {
			return nil
		}
		return readFinished(ctx, tx, query, &page)
	})
	return page, err
}

// readWaiting thêm vào page các dòng đang chờ.
func readWaiting(ctx context.Context, tx *sql.Tx, query historyQuery, page *historyPage) error {
	rows, err := tx.QueryContext(ctx, searchWaiting, query.address, query.rule, historyWaitingLimit+1)
	if err != nil {
		return fmt.Errorf("đọc email đang chờ: %w", err)
	}
	defer func() { _ = rows.Close() }()
	count := 0
	for rows.Next() {
		if count++; count > historyWaitingLimit {
			page.waitingTruncated = true
			break
		}
		line := historyLine{result: contract.ResultWaiting}
		if err := rows.Scan(&line.entryID, &line.ruleID, &line.address, &line.notice, &line.ruleName, &line.createdAt,
			&line.alertCount, &line.topSeverity, &line.errorCode); err != nil {
			return fmt.Errorf("đọc email đang chờ: %w", err)
		}
		page.lines = append(page.lines, line)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("đọc email đang chờ: %w", err)
	}
	return nil
}

// readFinished thêm vào page tối đa query.size dòng đã kết thúc, và khoá trang sau khi còn nữa.
func readFinished(ctx context.Context, tx *sql.Tx, query historyQuery, page *historyPage) error {
	// Trang đầu chuyển NULL cho cả năm cột của khoá.
	var at sql.NullTime
	var send, rule uuid.NullUUID
	var address sql.NullString
	var notice sql.NullBool
	if after := query.after; after != nil {
		at = sql.NullTime{Time: time.UnixMicro(after.FinishedAt), Valid: true}
		send, rule = uuid.NullUUID{UUID: after.SendID, Valid: true}, uuid.NullUUID{UUID: after.RuleID, Valid: true}
		address, notice = sql.NullString{String: after.Address, Valid: true}, sql.NullBool{Bool: after.Notice, Valid: true}
	}
	rows, err := tx.QueryContext(ctx, searchHistory, at, send, rule, address, notice,
		query.address, query.rule, query.result, query.size+1)
	if err != nil {
		return fmt.Errorf("đọc lịch sử email: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var last historyKey
	count := 0
	for rows.Next() {
		if count++; count > query.size { // Dòng thừa: chỉ để biết còn trang sau.
			key := last
			page.next = &key
			break
		}
		var line historyLine
		var sendID uuid.UUID
		var state string
		var duplicate bool
		if err := rows.Scan(&line.entryID, &line.ruleID, &line.address, &line.notice, &line.ruleName, &line.createdAt,
			&line.finishedAt, &sendID, &line.alertCount, &line.topSeverity, &state, &line.errorCode, &duplicate); err != nil {
			return fmt.Errorf("đọc lịch sử email: %w", err)
		}
		line.result = resultOf(state, duplicate)
		page.lines = append(page.lines, line)
		last = historyKey{FinishedAt: line.finishedAt.Time.UnixMicro(), SendID: sendID, RuleID: line.ruleID,
			Address: line.address, Notice: line.notice}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("đọc lịch sử email: %w", err)
	}
	return nil
}

// Hai điều kiện nhận mục của một nhóm, để mỗi loại dùng đúng chỉ mục của nó. $1: quy tắc; $2:
// người nhận; $3: thư báo; $4: giờ kết thúc; $5: lượt.
const (
	historyPendingGroup  = `state = 'pending' AND rule_id = $1 AND address = $2 AND (notice_group IS NOT NULL) = $3`
	historyFinishedGroup = `state <> 'pending' AND finished_at = $4 AND send_id = $5
  AND rule_id = $1 AND address = $2 AND (notice_group IS NOT NULL) = $3`
)

// EmailHistoryLine trả nhóm hiện tại của mục entryID: tóm tắt cả nhóm và một trang mục có
// item_id lớn hơn afterItem. Mục đã đổi trạng thái từ lúc liệt kê thì mở nhóm bây giờ của nó.
//
// Lỗi: errHistoryLineGone khi không có mục đó; còn lại là lỗi của kho.
func (s *Store) EmailHistoryLine(ctx context.Context, entryID, afterItem int64) (historyDetail, error) {
	var detail historyDetail
	err := s.snapshot(ctx, func(tx *sql.Tx) error {
		line := &detail.line
		var state string
		var finishedAt sql.NullTime
		var sendID uuid.NullUUID
		err := tx.QueryRowContext(ctx, `-- name: history_item_key
SELECT rule_id, address, notice_group IS NOT NULL, state, finished_at, send_id FROM email_item WHERE item_id = $1`, entryID).
			Scan(&line.ruleID, &line.address, &line.notice, &state, &finishedAt, &sendID)
		if errors.Is(err, sql.ErrNoRows) {
			return errHistoryLineGone
		}
		if err != nil {
			return fmt.Errorf("tìm dòng lịch sử email: %w", err)
		}
		group, args := historyPendingGroup, []any{line.ruleID, line.address, line.notice}
		if state != "pending" {
			group, args = historyFinishedGroup, append(args, finishedAt, sendID)
		}
		var duplicate bool
		var smtpCode sql.NullInt32
		// #nosec G202 -- group là một trong hai hằng ở trên; giá trị đi qua tham số.
		if err := tx.QueryRowContext(ctx, `-- name: history_group
SELECT min(item_id), min(rule_name), min(created_at), min(finished_at), count(*) FILTER (WHERE notice_group IS NULL),
  max(severity_id), min(state), min(error_code), bool_or(possibly_duplicate OR unknown_count > 0), max(smtp_code)
FROM email_item WHERE `+group, args...).Scan(&line.entryID, &line.ruleName, &line.createdAt, &line.finishedAt,
			&line.alertCount, &line.topSeverity, &state, &line.errorCode, &duplicate, &smtpCode); err != nil {
			return fmt.Errorf("tóm tắt dòng lịch sử email: %w", err)
		}
		line.result, detail.smtpCode = resultOf(state, duplicate), smtpCode.Int32
		if state == "pending" { // Lỗi và số lượt của dòng đang chờ nằm ở cặp.
			if err := tx.QueryRowContext(ctx, `-- name: history_pair
SELECT error_code, attempts FROM email_pair WHERE rule_id = $1 AND address = $2 AND notice = $3`, args...).
				Scan(&line.errorCode, &detail.attempts); err != nil {
				return fmt.Errorf("đọc cặp của dòng đang chờ: %w", err)
			}
		}
		return readAlerts(ctx, tx, group, append(args, afterItem, historyItemPage+1), &detail)
	})
	return detail, err
}

// readAlerts thêm vào detail một trang mục của nhóm. args là tham số của group, rồi item_id
// cuối của trang trước, rồi cỡ trang cộng 1.
func readAlerts(ctx context.Context, tx *sql.Tx, group string, args []any, detail *historyDetail) error {
	// Hai tham số cuối đứng sau tham số của group, nên số của chúng phụ thuộc loại nhóm.
	after, limit := len(args)-1, len(args)
	// #nosec G202 -- group là hằng; hai số ghép vào chỉ là số thứ tự tham số.
	rows, err := tx.QueryContext(ctx, fmt.Sprintf(`-- name: history_alerts
SELECT item_id, subject_id, coalesce(notice_group, ''), detection_name, severity_id, to_json(hostnames), closed,
  coalesce(matched_at, created_at), unknown_count, error_code
FROM email_item WHERE %s AND item_id > $%d ORDER BY item_id LIMIT $%d`, group, after, limit), args...)
	if err != nil {
		return fmt.Errorf("đọc cảnh báo của dòng lịch sử: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if len(detail.alerts) == historyItemPage { // Dòng thừa: còn trang sau.
			detail.nextItem = detail.alerts[historyItemPage-1].itemID
			break
		}
		var alert historyAlert
		var hostnames []byte
		if err := rows.Scan(&alert.itemID, &alert.subjectID, &alert.noticeGroup, &alert.detection, &alert.severity,
			&hostnames, &alert.closed, &alert.matchedAt, &alert.unknownCount, &alert.errorCode); err != nil {
			return fmt.Errorf("đọc cảnh báo của dòng lịch sử: %w", err)
		}
		if err := json.Unmarshal(hostnames, &alert.hostnames); err != nil {
			return fmt.Errorf("đọc tên Máy của dòng lịch sử: %w", err)
		}
		if alert.noticeGroup != "" {
			alert.subjectID = nil // notice_id không dựng được liên kết cảnh báo nào.
		}
		detail.alerts = append(detail.alerts, alert)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("đọc cảnh báo của dòng lịch sử: %w", err)
	}
	return nil
}

// EmailRuleHealth trả tình trạng gửi của mỗi quy tắc còn dòng trong lịch sử; since là bây giờ
// trừ 24 giờ. Lỗi là lỗi của kho.
func (s *Store) EmailRuleHealth(ctx context.Context, since time.Time) ([]ruleHealth, error) {
	rows, err := s.db.QueryContext(ctx, `-- name: rule_health
SELECT rule_id,
  count(DISTINCT (address, notice_group IS NOT NULL)) FILTER (WHERE state = 'pending'),
  count(DISTINCT (finished_at, send_id, address, notice_group IS NOT NULL))
    FILTER (WHERE state = 'failed' AND finished_at >= $1),
  count(DISTINCT address) FILTER (WHERE error_code = 'RECIPIENT_REJECTED' AND finished_at >= $1),
  max(finished_at) FILTER (WHERE state = 'sent')
FROM email_item GROUP BY rule_id`, since)
	if err != nil {
		return nil, fmt.Errorf("đọc tình trạng gửi theo quy tắc: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []ruleHealth
	for rows.Next() {
		var rule ruleHealth
		if err := rows.Scan(&rule.ruleID, &rule.waiting, &rule.failed, &rule.rejected, &rule.lastSentAt); err != nil {
			return nil, fmt.Errorf("đọc tình trạng gửi theo quy tắc: %w", err)
		}
		out = append(out, rule)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc tình trạng gửi theo quy tắc: %w", err)
	}
	return out, nil
}
