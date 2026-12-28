package alertmanagement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// Xét quy tắc email ngay trong giao dịch nhận bản tin (06.19 mục 19). Nhờ cùng giao dịch, mỗi bản tin được nhận thì
// phần email của nó hoặc đã ghi, hoặc để lại dòng xét lại; không có khe hở nào làm mất email khi tiến trình chết.

const (
	// emailTooOldAfter: bản tin tạo quá mốc này chỉ ghi lịch sử, không gửi (Q35). 24 giờ cộng 5 phút dung sai lệch
	// đồng hồ giữa máy tạo bản tin và Alert Management.
	emailTooOldAfter = 24*time.Hour + 5*time.Minute
	// iocDetectionName thay tên luật của cảnh báo IoC thiếu tên: tiêu đề của nó chứa giá trị IoC, mà thư không được
	// mang IP hay mã băm (Q9).
	iocDetectionName = "Đối chiếu IoC"
	// unknownDetectionName dùng khi cả tên luật lẫn tiêu đề đều rỗng; cột detection_name đòi ít nhất 1 ký tự.
	unknownDetectionName = "Cảnh báo không tên"
	// maxDetectionName là trần của cột detection_name.
	maxDetectionName = 200
	// evalStatementTimeout là hạn của mỗi câu xét quy tắc (Đ17), để một câu chạy lâu không giữ giao dịch nhận.
	evalStatementTimeout = `SET LOCAL statement_timeout = '2s'`
)

// emailInput là phần của một bản tin mà việc xét quy tắc cần, sau khi bản tin đã gộp vào hồ sơ.
type emailInput struct {
	alertID   alertcontract.AlertID // Cảnh báo vừa gộp.
	severity  int16                 // Mức của cảnh báo sau khi gộp, không phải mức của riêng bản tin.
	source    string                // Nguồn của cảnh báo sau khi gộp.
	agentIDs  []uuid.UUID           // Máy của bản tin, để tên của chúng đứng đầu trong thư.
	groupIDs  []uuid.UUID           // Nhóm của các Máy đó, không trùng, không rỗng.
	detection string                // Tên luật sẽ ghi vào thư.
	tooOld    bool                  // Bản tin tạo quá 24 giờ trước lúc nhận.
	topicAt   sql.NullTime          // Giờ broker nhận bản tin; NULL khi bản tin không qua topic.
}

// emailOutcome là việc phần email đã làm trong một giao dịch. Số đo chỉ tăng sau khi giao dịch commit, để lần thử
// lại không đếm hai lần.
type emailOutcome struct {
	queued  int  // Số dòng khớp xếp vào hàng chờ.
	tooOld  int  // Số dòng khớp ghi "quá cũ".
	changed bool // Có dòng khớp đổi mức: vòng giao cần mang cập nhật đi.
	failed  bool // Lần xét lỗi và đã để lại dòng xét lại.
	dropped bool // Lần xét lỗi mà dòng xét lại cũng không ghi được: phần email bị bỏ.
}

// detectionName chọn "tên luật" ghi vào thư (06.19 mục 19.1): finding_info.analytic.name, thiếu thì tiêu đề; cảnh báo
// IoC thiếu tên thì ghi cố định. Kết quả dài 1 tới maxDetectionName ký tự, đúng CHECK của cột.
func detectionName(m alertcontract.Message) string {
	name := m.AnalyticName
	if name == "" {
		if m.Source == alertcontract.SourceIoC {
			return iocDetectionName
		}
		name = m.Title
	}
	if strings.TrimSpace(name) == "" {
		return unknownDetectionName
	}
	if utf8.RuneCountInString(name) > maxDetectionName {
		name = string([]rune(name)[:maxDetectionName])
	}
	return name
}

// newEmailInput dựng đầu vào xét quy tắc từ bản tin m đã gộp.
//
// Tham số:
//   - m:        bản tin đã qua Decode.
//   - severity: mức của cảnh báo sau khi gộp, từ câu gộp hồ sơ.
//   - source:   nguồn của cảnh báo sau khi gộp.
//   - topicAt:  giờ broker của bản ghi; giá trị zero khi bản tin không qua topic.
//   - now:      giờ nhận theo đồng hồ của service.
func newEmailInput(m alertcontract.Message, severity int16, source string, topicAt, now time.Time) emailInput {
	in := emailInput{
		alertID:   m.AlertID,
		severity:  severity,
		source:    source,
		agentIDs:  []uuid.UUID{}, // Slice khác nil: nil vào PostgreSQL là NULL, mà cột mảng không nhận NULL.
		groupIDs:  []uuid.UUID{},
		detection: detectionName(m),
		tooOld:    now.Sub(m.CreatedAt) > emailTooOldAfter,
		topicAt:   sql.NullTime{Time: topicAt, Valid: !topicAt.IsZero()},
	}
	for _, a := range m.Agents {
		if !slices.Contains(in.agentIDs, a.ID) {
			in.agentIDs = append(in.agentIDs, a.ID)
		}
		if a.GroupID != uuid.Nil && !slices.Contains(in.groupIDs, a.GroupID) {
			in.groupIDs = append(in.groupIDs, a.GroupID)
		}
	}
	return in
}

// emailStep là bước xét quy tắc của giao dịch nhận, nằm trong SAVEPOINT email_eval (Đ17): một lỗi của phần email
// không được đẩy bản tin vào alert_reject và không được giữ partition.
//
// Trả lỗi chỉ khi cả giao dịch nhận phải thử lại: mất kết nối, ngữ cảnh bị huỷ, hay lỗi tạm thời của PostgreSQL.
// Lỗi riêng của bản tin này được ghi log, để lại dòng xét lại và báo trong emailOutcome.
func (s *Store) emailStep(ctx context.Context, tx *sql.Tx, in emailInput) (emailOutcome, error) {
	if _, err := tx.ExecContext(ctx, `SAVEPOINT email_eval`); err != nil {
		return emailOutcome{}, fmt.Errorf("đặt mốc trước bước email: %w", err)
	}
	out, evalErr := s.tryEvaluate(ctx, tx, in)
	if evalErr == nil {
		return out, nil
	}
	// Quay lại mốc cho mọi loại lỗi, kể cả lỗi phía Go: giao dịch có thể đang ở trạng thái hỏng. Lỗi của chính câu
	// này được trả thay lỗi gốc, để một lỗi ràng buộc gốc không làm bản tin bị coi là hỏng vĩnh viễn.
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT email_eval`); err != nil {
		return emailOutcome{}, fmt.Errorf("quay lại trước bước email: %w", err)
	}
	if retryWholeIntake(ctx, evalErr) {
		return emailOutcome{}, fmt.Errorf("xét quy tắc email: %w", evalErr)
	}
	s.logEvalFailure(ctx, "xét quy tắc email lỗi, sẽ xét lại", in.alertID, evalErr)

	if _, err := tx.ExecContext(ctx, `SAVEPOINT email_recheck_save`); err != nil {
		return emailOutcome{}, fmt.Errorf("đặt mốc trước dòng xét lại: %w", err)
	}
	if err := s.upsertRecheck(ctx, tx, in, true); err != nil {
		if _, rollback := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT email_recheck_save`); rollback != nil {
			return emailOutcome{}, fmt.Errorf("quay lại trước dòng xét lại: %w", rollback)
		}
		if retryWholeIntake(ctx, err) {
			return emailOutcome{}, fmt.Errorf("ghi dòng xét lại: %w", err)
		}
		s.logEvalFailure(ctx, "bỏ phần email của cảnh báo vì không ghi được dòng xét lại", in.alertID, err)
		return emailOutcome{failed: true, dropped: true}, nil
	}
	return emailOutcome{failed: true}, nil
}

// tryEvaluate chạy các câu xét quy tắc dưới hạn 2 giây rồi đóng mốc. Lỗi trả ra được emailStep quay lại.
func (s *Store) tryEvaluate(ctx context.Context, tx *sql.Tx, in emailInput) (emailOutcome, error) {
	if _, err := tx.ExecContext(ctx, evalStatementTimeout); err != nil {
		return emailOutcome{}, fmt.Errorf("đặt hạn xét quy tắc: %w", err)
	}
	out, err := s.evaluate(ctx, tx, in)
	if err != nil {
		return emailOutcome{}, err
	}
	if _, err := tx.ExecContext(ctx, `RELEASE SAVEPOINT email_eval`); err != nil {
		return emailOutcome{}, fmt.Errorf("đóng mốc bước email: %w", err)
	}
	// Các bước sau của giao dịch (dời vị trí đọc) không chịu hạn 2 giây.
	if _, err := tx.ExecContext(ctx, `SET LOCAL statement_timeout TO DEFAULT`); err != nil {
		return emailOutcome{}, fmt.Errorf("bỏ hạn xét quy tắc: %w", err)
	}
	return out, nil
}

// evaluate chạy bước 2 tới 5 của 06.19 mục 19.1 trong giao dịch nhận.
func (s *Store) evaluate(ctx context.Context, tx *sql.Tx, in emailInput) (emailOutcome, error) {
	var out emailOutcome
	raised, err := raiseSeverity(ctx, tx, in.alertID, in.severity)
	if err != nil {
		return out, err
	}
	out.changed = raised
	now := s.now()
	matched, waiting, err := candidates(ctx, tx, candidateQuery{
		groups: in.groupIDs, severity: in.severity, source: in.source, alertID: in.alertID, now: now,
	})
	if err != nil {
		return out, err
	}
	if len(matched) > 0 {
		written, err := insertMatches(ctx, tx, matched, matchInput{
			alertID: in.alertID, agentIDs: in.agentIDs, detection: in.detection,
			tooOld: in.tooOld, topicAt: in.topicAt, now: now,
		})
		if err != nil {
			return out, err
		}
		if in.tooOld {
			out.tooOld = written
		} else {
			out.queued = written
		}
	}
	// Quy tắc theo nhóm chưa khớp: bản chép cây có thể cũ, xét lại sau lần đồng bộ kế (Đ13). Bản tin không có nhóm
	// nào thì quy tắc theo nhóm không bao giờ khớp được, nên không cần dòng chờ.
	if waiting && len(in.groupIDs) > 0 {
		if err := s.upsertRecheck(ctx, tx, in, false); err != nil {
			return out, err
		}
	}
	return out, nil
}

// raiseSeverity nâng mức của các dòng khớp đã có khi cảnh báo tăng mức, và đánh dấu để vòng giao mang sang bên gửi.
// Trả true khi có dòng đổi.
func raiseSeverity(ctx context.Context, tx *sql.Tx, id alertcontract.AlertID, severity int16) (bool, error) {
	// -- name: raise_severity
	result, err := tx.ExecContext(ctx, `
		UPDATE email_match SET severity_id = $2, change_seq = change_seq + 1, dirty = true
		WHERE alert_id = $1 AND severity_id < $2`, id[:], severity)
	if err != nil {
		return false, fmt.Errorf("tăng mức dòng khớp: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("tăng mức dòng khớp: %w", err)
	}
	return n > 0, nil
}

// candidateQuery là tham số của câu candidates.
type candidateQuery struct {
	groups       []uuid.UUID           // Nhóm của các Máy.
	severity     int16                 // Mức của cảnh báo.
	source       string                // Nguồn của cảnh báo.
	alertID      alertcontract.AlertID // Cảnh báo, để bỏ quy tắc đã có dòng khớp còn hiệu lực.
	rulesVersion sql.NullInt64         // NULL trong giao dịch nhận; rules_version của dòng khi xét lại (Q34).
	onlyAll      bool                  // true: chỉ xét quy tắc "Mọi nhóm", vì cây nhóm chưa đủ mới.
	now          time.Time             // Giờ của service.
}

// candidates tìm quy tắc còn phải xét cho một cảnh báo. matched là các quy tắc khớp; waiting cho biết còn quy tắc
// (theo nhóm) đúng mức và nguồn nhưng chưa khớp nhóm.
func candidates(ctx context.Context, tx *sql.Tx, q candidateQuery) (matched []uuid.UUID, waiting bool, err error) {
	// -- name: candidates
	err = eachRow(ctx, tx, `
		WITH RECURSIVE up (group_id) AS (
		  SELECT unnest($1::uuid[])
		  UNION -- UNION bỏ trùng, nên dừng được cả khi bản chép cây lỡ có vòng.
		  SELECT n.parent_id FROM up JOIN group_node n ON n.group_id = up.group_id
		  WHERE n.parent_id IS NOT NULL
		)
		SELECT r.rule_id,
		       coalesce(r.group_id IS NULL OR r.group_id IN (SELECT group_id FROM up), false) AS group_matches
		FROM email_rule r
		WHERE r.enabled AND r.deleted_at IS NULL
		  AND r.min_severity <= $2
		  AND $3::text = ANY (r.sources)
		  AND ($5::bigint IS NULL OR r.effective_version <= $5) -- Q34: xét lại không áp quy tắc đặt sau lúc nhận.
		  AND (NOT $6::boolean OR r.group_id IS NULL)
		  AND NOT EXISTS (SELECT FROM email_match m WHERE m.rule_id = r.rule_id AND m.alert_id = $4
		    AND NOT (m.too_old OR m.reopened -- Lần trước chắc hoặc có thể không sinh thư (Đ33).
		      OR m.matched_at < $7::timestamptz - interval '25 hours'
		      OR m.matched_at > $7::timestamptz + interval '5 minutes'))
		ORDER BY r.rule_id`, // Thứ tự cố định để hai giao dịch không khoá chéo khi ghi email_match.
		[]any{q.groups, q.severity, q.source, q.alertID[:], q.rulesVersion, q.onlyAll, q.now},
		func(rows *sql.Rows) error {
			var id uuid.UUID
			var groupMatches bool
			if err := rows.Scan(&id, &groupMatches); err != nil {
				return err
			}
			if groupMatches {
				matched = append(matched, id)
			} else {
				waiting = true
			}
			return nil
		})
	if err != nil {
		return nil, false, fmt.Errorf("tìm quy tắc email: %w", err)
	}
	return matched, waiting, nil
}

// matchInput là phần của insert_match không đọc từ hồ sơ cảnh báo.
type matchInput struct {
	alertID   alertcontract.AlertID // Cảnh báo.
	agentIDs  []uuid.UUID           // Máy đứng đầu danh sách tên.
	detection string                // Tên luật.
	tooOld    bool                  // Bản tin quá cũ.
	topicAt   sql.NullTime          // Giờ lên topic.
	now       time.Time             // matched_at và queued_at.
}

// insertMatches đọc số liệu của cảnh báo rồi ghi một dòng khớp cho mỗi quy tắc trong rules. Dòng đã có chỉ được
// khớp lại khi lần trước có thể không sinh thư, cùng điều kiện với candidates. Trả số dòng đã ghi.
func insertMatches(ctx context.Context, tx *sql.Tx, rules []uuid.UUID, in matchInput) (int, error) {
	// -- name: facts
	var (
		severity, machines   int64
		events               int64
		firstSeen, lastSeen  time.Time
		closed               bool
		hostnames, groupText []byte
	)
	err := tx.QueryRowContext(ctx, `
		SELECT a.severity_id, a.event_count, a.first_seen_at, a.last_seen_at,
		       a.status IN ('resolved', 'false_positive') AS closed,
		       (SELECT count(DISTINCT agent_id) FROM alert_agent WHERE alert_id = $1) AS machine_count,
		       to_json(coalesce(array_agg(p.hostname ORDER BY p.in_message DESC, p.last_seen_at DESC, p.agent_id)
		                FILTER (WHERE p.hostname <> ''), '{}')) AS hostnames,
		       to_json(coalesce(array_agg(DISTINCT p.group_id) FILTER (WHERE p.group_id IS NOT NULL), '{}')) AS group_ids
		FROM alert a
		LEFT JOIN LATERAL ( -- Tối đa 10 Máy, Máy của bản tin trước.
		  SELECT l.agent_id, l.group_id, l.hostname, l.last_seen_at, l.agent_id = ANY ($2::uuid[]) AS in_message
		  FROM (SELECT DISTINCT ON (agent_id) agent_id, group_id, hostname, last_seen_at
		        FROM alert_agent WHERE alert_id = $1 ORDER BY agent_id, last_seen_at DESC) l
		  ORDER BY in_message DESC, l.last_seen_at DESC, l.agent_id
		  LIMIT 10
		) p ON true
		WHERE a.alert_id = $1
		GROUP BY a.alert_id`, in.alertID[:], in.agentIDs).Scan(&severity, &events, &firstSeen, &lastSeen, &closed,
		&machines, &hostnames, &groupText)
	if err != nil {
		return 0, fmt.Errorf("đọc số liệu cảnh báo cho email: %w", err)
	}
	names, groups := []string{}, []uuid.UUID{}
	if err := json.Unmarshal(hostnames, &names); err != nil {
		return 0, fmt.Errorf("đọc tên Máy cho email: %w", err)
	}
	if err := json.Unmarshal(groupText, &groups); err != nil {
		return 0, fmt.Errorf("đọc nhóm cho email: %w", err)
	}

	// -- name: insert_match
	result, err := tx.ExecContext(ctx, `
		INSERT INTO email_match AS m (rule_id, alert_id, detection_name, severity_id, event_count, first_seen_at,
		  last_seen_at, closed, machine_count, hostnames, group_ids, too_old, topic_at, matched_at, queued_at)
		SELECT r, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14::timestamptz, $14::timestamptz
		FROM unnest($1::uuid[]) AS r
		ON CONFLICT (rule_id, alert_id) DO UPDATE SET -- Khớp lại: số liệu mới, chờ giao lại; dirty giữ nguyên.
		  matched_at = EXCLUDED.matched_at, detection_name = EXCLUDED.detection_name, severity_id = EXCLUDED.severity_id,
		  event_count = EXCLUDED.event_count, first_seen_at = EXCLUDED.first_seen_at, last_seen_at = EXCLUDED.last_seen_at,
		  closed = EXCLUDED.closed, machine_count = EXCLUDED.machine_count, hostnames = EXCLUDED.hostnames,
		  group_ids = EXCLUDED.group_ids, too_old = EXCLUDED.too_old, topic_at = EXCLUDED.topic_at,
		  delivery = 'pending', reopened = false, redelivery = false, queued_at = EXCLUDED.queued_at, failed_at = NULL
		WHERE (m.too_old AND NOT EXCLUDED.too_old) OR m.reopened
		  OR m.matched_at < $14::timestamptz - interval '25 hours' OR m.matched_at > $14::timestamptz + interval '5 minutes'`,
		rules, in.alertID[:], in.detection, severity, events, firstSeen, lastSeen, closed, machines, names, groups,
		in.tooOld, in.topicAt, in.now)
	if err != nil {
		return 0, fmt.Errorf("ghi dòng khớp quy tắc email: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("ghi dòng khớp quy tắc email: %w", err)
	}
	return int(n), nil
}

// upsertRecheck ghi hay dồn dòng xét lại của cảnh báo (Đ13, Đ17). fromError đánh dấu dòng sinh vì lần xét lỗi, để
// quy tắc "Mọi nhóm" được xét lại mà không chờ cây nhóm.
func (s *Store) upsertRecheck(ctx context.Context, tx *sql.Tx, in emailInput, fromError bool) error {
	// -- name: upsert_recheck
	_, err := tx.ExecContext(ctx, `
		INSERT INTO email_recheck AS c (alert_id, agent_ids, group_ids, detection_name, too_old, topic_at,
		  rules_version, from_error, received_at)
		VALUES ($1, $2, $3, $4, $5, $6, (SELECT version FROM email_rules_state WHERE id = 1), $7, $8)
		ON CONFLICT (alert_id) DO UPDATE SET -- Cảnh báo đã có dòng: hợp hai tập Máy và nhóm, lấy bản tin mới nhất.
		  agent_ids = ARRAY(SELECT DISTINCT u.x FROM unnest(c.agent_ids || EXCLUDED.agent_ids) AS u (x) LIMIT 1000),
		  group_ids = ARRAY(SELECT DISTINCT u.x FROM unnest(c.group_ids || EXCLUDED.group_ids) AS u (x) LIMIT 1000),
		  detection_name = EXCLUDED.detection_name,
		  too_old = c.too_old AND EXCLUDED.too_old, -- Một bản tin còn mới là đủ để gửi.
		  topic_at = EXCLUDED.topic_at,
		  rules_version = greatest(c.rules_version, EXCLUDED.rules_version),
		  from_error = c.from_error OR EXCLUDED.from_error,
		  last_seq = EXCLUDED.last_seq -- first_seq và received_at giữ của bản tin đầu, để dòng không bị đẩy lùi mãi.
		`, in.alertID[:], limitIDs(in.agentIDs), limitIDs(in.groupIDs), in.detection, in.tooOld, in.topicAt, fromError, s.now())
	if err != nil {
		return fmt.Errorf("ghi dòng xét lại quy tắc email: %w", err)
	}
	return nil
}

// limitIDs cắt danh sách về trần 1000 của cột email_recheck; bản tin mang tối đa 1000 bản cài nên thường không cắt gì.
func limitIDs(ids []uuid.UUID) []uuid.UUID { return ids[:min(len(ids), 1000)] }

// retryWholeIntake cho biết lỗi của phần email có phải lỗi của kho hay đường truyền, khiến cả giao dịch nhận phải
// thử lại (06.19 mục 19.1). Lỗi còn lại, gồm 57014 do hạn 2 giây, là của riêng bản tin này.
func retryWholeIntake(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return true
	}
	pg, ok := errors.AsType[*pgconn.PgError](err)
	if !ok {
		return false // Lỗi phía Go, ví dụ quét kết quả. Mất kết nối thì ROLLBACK TO đã lỗi trước khi tới đây.
	}
	for _, class := range []string{"08", "40", "53", "57P", "58", "55P03"} {
		if strings.HasPrefix(pg.Code, class) {
			return true
		}
	}
	return false
}

// logEvalFailure ghi một lần xét quy tắc lỗi: mã lỗi và ID cảnh báo. Không ghi thông điệp của PostgreSQL, vì nó có
// thể kèm giá trị trong bản tin là dữ liệu kẻ tấn công kiểm soát được.
func (s *Store) logEvalFailure(ctx context.Context, message string, id alertcontract.AlertID, err error) {
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok {
		s.log.ErrorContext(ctx, message, "alert_id", id.String(), "sqlstate", pg.Code, "table", pg.TableName, "constraint", pg.ConstraintName)
		return
	}
	s.log.ErrorContext(ctx, message, "alert_id", id.String(), "err", err)
}

// afterEmail tăng số đo và đánh thức vòng giao sau khi giao dịch đã commit.
func (s *Store) afterEmail(out emailOutcome) {
	s.mail.matches.WithLabelValues(matchQueued).Add(float64(out.queued))
	s.mail.matches.WithLabelValues(matchTooOld).Add(float64(out.tooOld))
	if out.failed {
		s.mail.evalFailures.Inc()
	}
	if out.dropped {
		s.mail.evalDropped.Inc()
	}
	if out.queued > 0 || out.tooOld > 0 || out.changed {
		s.wakeDelivery()
	}
}

// wakeDelivery đánh thức vòng giao mà không bao giờ chờ: kênh đã có tín hiệu thì vòng kế tiếp sẽ thấy việc này.
func (s *Store) wakeDelivery() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
