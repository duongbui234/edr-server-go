package alertmanagement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// Xét lại quy tắc email (06.19 mục 19.2). Một dòng email_recheck sinh khi lần xét trong giao dịch nhận bị lỗi (Đ17),
// hoặc khi còn quy tắc theo nhóm chưa khớp và bản chép cây nhóm có thể cũ (Đ13). Ticket 13 chưa chép cây nhóm nên
// chỉ xét lại dòng lỗi và dòng đã quá 24 giờ; ticket 14 truyền mốc đọc trước lần đồng bộ.

// recheckPage là số dòng một giao dịch xét lại. Nhỏ vì giao dịch khoá cảnh báo của cả trang: trang lớn chặn đường
// nhận và việc đổi trạng thái lâu.
const recheckPage = 20

// RecheckMark trả mốc thứ tự của các dòng xét lại đã commit. Bên chép cây nhóm đọc nó TRƯỚC khi hỏi cây, rồi đưa cho
// RecheckEmail: dòng có first_seq không quá mốc chắc chắn được cây mới hơn phủ.
func (s *Store) RecheckMark(ctx context.Context) (int64, error) {
	var mark int64
	// -- name: recheck_mark
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(last_seq), 0) FROM email_recheck`).Scan(&mark); err != nil {
		return 0, fmt.Errorf("đọc mốc xét lại: %w", err)
	}
	return mark, nil
}

// RecheckEmail xét lại mọi dòng đã tới lượt.
//
// Tham số:
//   - ctx:  huỷ thì dừng giữa hai dòng; trang đang dở bị huỷ cả.
//   - mark: mốc từ RecheckMark đọc trước lần đồng bộ cây thành công; không hợp lệ khi lần này không đồng bộ được, khi đó
//     chỉ xét dòng lỗi (quy tắc "Mọi nhóm" không cần cây) và dòng đã quá 24 giờ.
//
// Trả lỗi khi kho hỏng; lỗi của riêng một dòng được ghi log và dòng đó giãn rồi thử lại.
func (s *Store) RecheckEmail(ctx context.Context, mark sql.NullInt64) error {
	after := []byte{} // alert_id cuối trang trước. Slice rỗng khác nil: nil là NULL và không dòng nào lớn hơn NULL.
	for {
		now := s.now()
		var (
			ids     [][]byte
			out     emailOutcome
			expired int
			dropped int
			failed  int
		)
		err := s.inTx(ctx, func(tx *sql.Tx) error {
			ids, out, expired, dropped, failed = nil, emailOutcome{}, 0, 0, 0
			// Câu nào chạy quá 2 giây thì tính là lỗi của dòng đó, để một dòng chậm không giữ khoá của cả trang.
			if _, err := tx.ExecContext(ctx, evalStatementTimeout); err != nil {
				return fmt.Errorf("đặt hạn xét lại: %w", err)
			}
			// -- name: recheck_due
			if err := eachRow(ctx, tx, `
				SELECT alert_id FROM email_recheck
				WHERE (first_seq <= $1::bigint OR from_error OR received_at < $3::timestamptz - interval '24 hours')
				  AND (next_try_at IS NULL OR next_try_at <= $3) -- Dòng vừa lỗi chờ hết lúc giãn.
				  AND alert_id > $2 -- Đi theo khoá, nên một dòng lỗi không chặn dòng sau.
				ORDER BY alert_id LIMIT $4`, []any{mark, after, now, recheckPage}, func(rows *sql.Rows) error {
				var id []byte
				if err := rows.Scan(&id); err != nil {
					return err
				}
				ids = append(ids, id)
				return nil
			}); err != nil {
				return fmt.Errorf("đọc trang xét lại: %w", err)
			}
			for _, raw := range ids {
				var id alertcontract.AlertID
				copy(id[:], raw) // Khoá ngoại tới alert bảo đảm đúng 32 byte.
				if _, err := tx.ExecContext(ctx, `SAVEPOINT email_row`); err != nil {
					return fmt.Errorf("đặt mốc dòng xét lại: %w", err)
				}
				row, gone, err := s.recheckRow(ctx, tx, id, mark, now)
				if err == nil {
					out.queued += row.queued
					out.tooOld += row.tooOld
					out.changed = out.changed || row.changed
					if gone {
						expired++
					}
					if _, err := tx.ExecContext(ctx, `RELEASE SAVEPOINT email_row`); err != nil {
						return fmt.Errorf("đóng mốc dòng xét lại: %w", err)
					}
					continue
				}
				if _, rollback := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT email_row`); rollback != nil {
					return fmt.Errorf("quay lại trước dòng xét lại: %w", rollback)
				}
				if retryWholeIntake(ctx, err) {
					return fmt.Errorf("xét lại quy tắc email: %w", err)
				}
				s.logEvalFailure(ctx, "xét lại quy tắc email lỗi", id, err)
				failed++
				drop, err := failRecheck(ctx, tx, id, now)
				if err != nil {
					return err
				}
				if drop {
					s.log.ErrorContext(ctx, "bỏ phần email của cảnh báo: xét lại lỗi suốt 24 giờ", "alert_id", id.String())
					dropped++
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		// Đếm sau commit, để giao dịch bị huỷ không được đếm.
		s.mail.evalFailures.Add(float64(failed))
		s.mail.evalDropped.Add(float64(dropped))
		s.mail.recheckExpired.Add(float64(expired))
		s.afterEmail(out)
		if len(ids) < recheckPage {
			return nil
		}
		after = ids[len(ids)-1]
	}
}

// recheckRow xét một dòng trong SAVEPOINT của nó. expired cho biết dòng bị xoá vì quá 24 giờ khi chưa được cây mới hơn
// phủ.
func (s *Store) recheckRow(ctx context.Context, tx *sql.Tx, id alertcontract.AlertID, mark sql.NullInt64, now time.Time) (out emailOutcome, expired bool, err error) {
	var severity int16
	var source string
	// -- name: recheck_lock_alert. Khoá cảnh báo trước rồi mới khoá dòng xét lại, cùng thứ tự với đường nhận nên không
	// khoá chéo. FOR SHARE: việc đổi trạng thái không chen vào giữa lúc đọc số liệu và ghi dòng khớp.
	err = tx.QueryRowContext(ctx, `SELECT severity_id, source FROM alert WHERE alert_id = $1 FOR SHARE`, id[:]).Scan(&severity, &source)
	if errors.Is(err, sql.ErrNoRows) {
		return out, false, nil // Cảnh báo vừa hết hạn lưu; dòng xét lại đi theo nó.
	}
	if err != nil {
		return out, false, fmt.Errorf("khoá cảnh báo để xét lại: %w", err)
	}

	var (
		agents, groups      []byte
		detection           string
		tooOld, fromError   bool
		topicAt             sql.NullTime
		rulesVersion        sql.NullInt64
		firstSeq, lastSeq   int64
		expiring            bool
		agentIDs, groupList []uuid.UUID
	)
	// -- name: recheck_lock. Không dòng nào: bản khác đang xét, hoặc dòng đã xong.
	err = tx.QueryRowContext(ctx, `
		SELECT to_json(agent_ids), to_json(group_ids), detection_name, too_old, topic_at, rules_version, from_error,
		  first_seq, last_seq, received_at < $2::timestamptz - interval '24 hours'
		FROM email_recheck WHERE alert_id = $1 FOR UPDATE SKIP LOCKED`, id[:], now).Scan(
		&agents, &groups, &detection, &tooOld, &topicAt, &rulesVersion, &fromError, &firstSeq, &lastSeq, &expiring)
	if errors.Is(err, sql.ErrNoRows) {
		return out, false, nil
	}
	if err != nil {
		return out, false, fmt.Errorf("khoá dòng xét lại: %w", err)
	}
	if err := json.Unmarshal(agents, &agentIDs); err != nil {
		return out, false, fmt.Errorf("đọc Máy của dòng xét lại: %w", err)
	}
	if err := json.Unmarshal(groups, &groupList); err != nil {
		return out, false, fmt.Errorf("đọc nhóm của dòng xét lại: %w", err)
	}

	// Lần xét đầu có thể đã bị huỷ cả phần tăng mức, nên tăng lại theo mức hiện tại.
	if out.changed, err = raiseSeverity(ctx, tx, id, severity); err != nil {
		return out, false, err
	}
	fresh := mark.Valid && firstSeq <= mark.Int64 // Cây đồng bộ sau bản tin đầu của dòng.
	matched, _, err := candidates(ctx, tx, candidateQuery{
		groups: groupList, severity: severity, source: source, alertID: id, rulesVersion: rulesVersion,
		onlyAll: !fresh && !expiring, // Lượt cuối xét cả quy tắc theo nhóm bằng bản chép đang có.
		now:     now,
	})
	if err != nil {
		return out, false, err
	}
	if len(matched) > 0 {
		written, err := insertMatches(ctx, tx, matched, matchInput{
			alertID: id, agentIDs: agentIDs, detection: detection, tooOld: tooOld, topicAt: topicAt, now: now,
		})
		if err != nil {
			return out, false, err
		}
		if tooOld {
			out.tooOld = written
		} else {
			out.queued = written
		}
	}

	covered := mark.Valid && lastSeq <= mark.Int64 // Cây đồng bộ sau cả bản tin mới nhất.
	// Chỉ quy tắc theo nhóm mới cần chờ cây. Không còn quy tắc theo nhóm nào áp được cho dòng này thì quy tắc "Mọi
	// nhóm" vừa xét xong là hết việc: giữ lại thì 24 giờ sau dòng bị đếm nhầm là "bỏ vì cây nhóm không đồng bộ được".
	waits := false
	if !covered && !expiring {
		// -- name: recheck_waits
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT FROM email_rule
			  WHERE enabled AND deleted_at IS NULL AND group_id IS NOT NULL AND effective_version <= $1)`,
			rulesVersion).Scan(&waits); err != nil {
			return out, false, fmt.Errorf("tìm quy tắc theo nhóm còn chờ: %w", err)
		}
	}
	if !waits {
		// -- name: recheck_delete
		if _, err := tx.ExecContext(ctx, `DELETE FROM email_recheck WHERE alert_id = $1`, id[:]); err != nil {
			return out, false, fmt.Errorf("xoá dòng xét lại: %w", err)
		}
		return out, expiring && !covered, nil
	}
	// -- name: recheck_keep. Phần còn lại chờ cây.
	if _, err := tx.ExecContext(ctx,
		`UPDATE email_recheck SET from_error = false, attempts = 0, next_try_at = NULL WHERE alert_id = $1`, id[:]); err != nil {
		return out, false, fmt.Errorf("giữ dòng xét lại: %w", err)
	}
	return out, false, nil
}

// failRecheck xử lý một dòng vừa lỗi: quá 24 giờ thì xoá (trả true), còn lại giãn 10, 20, 40 giây… tới 1 giờ. Thử lại
// có giới hạn, không mãi.
func failRecheck(ctx context.Context, tx *sql.Tx, id alertcontract.AlertID, now time.Time) (bool, error) {
	// -- name: recheck_drop
	result, err := tx.ExecContext(ctx,
		`DELETE FROM email_recheck WHERE alert_id = $1 AND received_at < $2::timestamptz - interval '24 hours'`, id[:], now)
	if err != nil {
		return false, fmt.Errorf("bỏ dòng xét lại quá hạn: %w", err)
	}
	if n, err := result.RowsAffected(); err != nil {
		return false, fmt.Errorf("bỏ dòng xét lại quá hạn: %w", err)
	} else if n > 0 {
		return true, nil
	}
	// -- name: recheck_failed
	if _, err := tx.ExecContext(ctx, `
		UPDATE email_recheck SET attempts = attempts + 1,
		  next_try_at = $2::timestamptz + least(interval '10 seconds' * power(2, least(attempts, 9)), interval '1 hour')
		WHERE alert_id = $1`, id[:], now); err != nil {
		return false, fmt.Errorf("giãn dòng xét lại: %w", err)
	}
	return false, nil
}
