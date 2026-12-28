package integrationservice

// Bản kéo đang chờ xác nhận (LLD 06.22 mục 39.5 và 40): vòng theo dõi xếp cảnh báo hệ thống, và phần kho của hai quyết
// định của Administrator, Áp bản kéo và Bỏ. Detection engine là nơi quyết giữ hay gỡ (06.17 mục 21.3); các cột held_*
// ở đây chỉ là bản ghi lại câu trả lời của nó để trang hiện và để người bấm trả lời.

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

// iocWatchEvery là nhịp của vòng theo dõi nguồn IoC (mục 40).
const iocWatchEvery = 60 * time.Second

// errPullChanged: bản kéo đang chờ không còn như người bấm đang thấy (đã áp, đã bỏ, hay số đã đổi).
var errPullChanged = errors.New("bản kéo đang chờ đã đổi")

// Watch xếp cảnh báo hệ thống cho các nguồn cần báo (mục 40): đang hỏng, hoặc có bản kéo chờ xác nhận. Gọi mỗi phút từ
// Run; hai bản cùng chạy vẫn chỉ xếp một lần. ctx huỷ khi service dừng. Trả lỗi khi kho không ghi được; lượt sau làm
// lại. Hai loại độc lập: loại này hỏng không chặn loại kia.
func (l *IocLoop) Watch(ctx context.Context) error {
	return errors.Join(l.store.queueFailingSourceAlerts(ctx), l.store.queueHeldPullAlerts(ctx))
}

// queueHeldPullAlerts xếp một cảnh báo "có bản kéo chờ xác nhận" cho mỗi nguồn đang chờ mà chưa được báo, và bật cờ
// alerted_held, trong cùng một câu lệnh: hỏng thì cờ và cảnh báo cùng không có. Cờ được hạ ở chỗ xoá held_*, nên đợt
// chờ sau được báo lại.
//
// Hai bản cùng chạy: bản sau đợi khoá dòng rồi thấy cờ đã bật và bỏ qua.
func (s *Store) queueHeldPullAlerts(ctx context.Context) error {
	// "ioc:<tên nguồn>" là giá trị thực thể của cảnh báo: hai nguồn chờ là hai cảnh báo (mục 40).
	if _, err := s.db.ExecContext(ctx, `WITH due AS (
			UPDATE ioc_source_state AS s SET alerted_held = true
			FROM ioc_source AS c
			WHERE c.source_id = s.source_id AND s.held_since IS NOT NULL AND NOT s.alerted_held
			RETURNING c.name)
		INSERT INTO alert_outbox (id, kind, connection, occurred_at)
		SELECT gen_random_uuid(), $1, 'ioc:' || name, clock_timestamp() FROM due`,
		alertcontract.KindIocPullHeld); err != nil {
		return fmt.Errorf("xếp cảnh báo bản kéo chờ xác nhận: %w", err)
	}
	return nil
}

// claimIocDecision nhận việc của một nguồn cho lượt xác nhận (câu của mục 39.5): chỉ khi nguồn đang bật, bản đang chờ
// đúng là pull, số sẽ mất đúng là wouldRemove người bấm đã thấy, và không lượt nào khác đang giữ nguồn.
//
// Tham số:
//   - id, claim:   nguồn và dấu của lượt này, để nhả đúng việc.
//   - pull:        pull_id người bấm gửi lên, là held_full_id trang đang hiện.
//   - wouldRemove: số sẽ mất người bấm đã thấy.
//
// Trả held_stale: true nghĩa là bản chép đã đổi sau lần tính số đó nên phải tính lại. Lỗi: errSourceNotFound,
// errPullChanged, errSourceBusy.
func (s *Store) claimIocDecision(ctx context.Context, id, claim, pull uuid.UUID, wouldRemove uint32) (bool, error) {
	var stale bool
	// $5::bigint: số người bấm gửi lên có thể lớn hơn cột integer; khi đó chỉ là không khớp.
	err := s.db.QueryRowContext(ctx, `UPDATE ioc_source_state AS s SET claim_id = $1, claimed_until = clock_timestamp() + make_interval(secs => $2)
		FROM ioc_source AS c
		WHERE s.source_id = $3 AND c.source_id = s.source_id AND c.enabled
			AND s.held_full_id = $4 AND s.held_removing = $5::bigint
			AND (s.claimed_until IS NULL
				OR NOT s.claimed_until BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => $2))
		RETURNING s.held_stale`, claim, loopClaim.Seconds(), id, pull, int64(wouldRemove)).Scan(&stale)
	if errors.Is(err, sql.ErrNoRows) {
		return false, s.iocDecisionRefusal(ctx, id, pull, wouldRemove)
	}
	if err != nil {
		return false, fmt.Errorf("nhận việc xác nhận bản kéo: %w", err)
	}
	return stale, nil
}

// iocDecisionRefusal đọc lại dòng trạng thái để biết vì sao không nhận được việc xác nhận: bản hay số đã khác thì
// errPullChanged, còn khớp thì nguồn đang được giữ (errSourceBusy). Không có nguồn: errSourceNotFound.
func (s *Store) iocDecisionRefusal(ctx context.Context, id, pull uuid.UUID, wouldRemove uint32) error {
	var matches bool
	err := s.db.QueryRowContext(ctx, `SELECT c.enabled AND COALESCE(s.held_full_id = $2 AND s.held_removing = $3::bigint, false)
		FROM ioc_source_state AS s JOIN ioc_source AS c USING (source_id) WHERE s.source_id = $1`,
		id, pull, int64(wouldRemove)).Scan(&matches)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return errSourceNotFound
	case err != nil:
		return fmt.Errorf("đọc bản kéo đang chờ: %w", err)
	case matches:
		return errSourceBusy
	}
	return errPullChanged
}

// iocDecision là kết quả của lần giao xác nhận, để ghi lại.
type iocDecision struct {
	held        bool     // Detection engine vẫn giữ: số sẽ mất lớn hơn số đã đồng ý, hay vừa tính lại.
	current     int      // Số đang được đối chiếu; dùng khi held.
	wouldRemove int      // Số sẽ mất nếu xác nhận; dùng khi held.
	accepted    int      // Giá trị còn hạn đã giao.
	inList      int      // Giá trị còn hạn của danh sách sau lần giao.
	listed      []string // Giá trị danh sách có thể đang giữ sau lần giao (listedValues).
	delivered   []string // Mọi giá trị của lần giao; dùng khi held.
}

// finishIocDecision ghi kết quả lần giao xác nhận trong giao dịch giao, nhả việc và commit. Vẫn giữ thì ghi số mới cho
// bản chép hiện có; không giữ nữa thì xoá bản chờ và hạ cờ cảnh báo. Mốc kéo, giờ hẹn và tình trạng kéo không đổi:
// xác nhận không phải một lượt kéo.
//
// Tham số event: bản ghi kiểm toán của việc áp; nil khi không có gì được chấp nhận (số đã đổi).
func (s *Store) finishIocDecision(ctx context.Context, tx *sql.Tx, id, claim uuid.UUID, done iocDecision, event *audit.Event) error {
	var err error
	if done.held {
		// Giữ held_since cũ: vẫn là đợt chờ đó.
		_, err = tx.ExecContext(ctx, `UPDATE ioc_source_state SET held_since = coalesce(held_since, clock_timestamp()),
				held_current = $3, held_removing = $4, held_full_id = full_id, held_stale = false,
				accepted = $5, in_list = $6, claim_id = NULL, claimed_until = NULL
			WHERE source_id = $1 AND claim_id = $2`, id, claim, done.current, done.wouldRemove, done.accepted, done.inList)
		// Vẫn giữ phần gỡ thì phần thêm của lần giao này đã vào danh sách.
		if err == nil {
			err = addListedValues(ctx, tx, id, done.delivered, done.listed)
		}
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE ioc_source_state SET held_since = NULL, held_current = NULL, held_removing = NULL,
				held_full_id = NULL, held_stale = false, alerted_held = false, discarded_full_id = NULL, accepted = $3, in_list = $4,
				listed_values = CASE WHEN listed_values IS DISTINCT FROM $5::text[] THEN $5::text[] ELSE listed_values END,
				claim_id = NULL, claimed_until = NULL
			WHERE source_id = $1 AND claim_id = $2`, id, claim, done.accepted, done.inList, done.listed)
	}
	if err != nil {
		return fmt.Errorf("ghi kết quả xác nhận bản kéo: %w", err)
	}
	if event != nil {
		if err := s.audit.Write(ctx, tx, *event); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("ghi kết quả xác nhận bản kéo: %w", err)
	}
	return nil
}

// discardIocPull bỏ bản kéo đang chờ (mục 39.5), cùng bản ghi kiểm toán: nhớ lần kéo toàn bộ đó để không hỏi lại, rồi
// xoá bản chờ. Danh sách không đổi, và Detection engine vẫn giữ các lần giao sau.
//
// Tham số:
//   - id, pull: nguồn và bản người bấm đang thấy. Không đòi khớp số sẽ mất: bỏ không gỡ gì nên số đã đổi vẫn an toàn.
//   - event:    dựng bản ghi kiểm toán từ số đang được đối chiếu và số sẽ mất của bản bị bỏ.
//
// Lỗi: errSourceNotFound, errPullChanged, errSourceBusy khi một lượt đang giữ nguồn, audit.ErrWrite.
func (s *Store) discardIocPull(ctx context.Context, id, pull uuid.UUID, event func(current, wouldRemove int) audit.Event) error {
	tx, err := s.lockingTx(ctx, saveLockWait)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.
	var (
		held                 uuid.NullUUID // held_full_id; NULL: không có bản chờ.
		current, wouldRemove sql.NullInt64 // Số đã hiện cho người bấm.
		busy                 bool          // Một lượt kéo hay xác nhận đang giữ nguồn.
	)
	// FOR UPDATE: lượt kéo đang ghi kết quả hay việc tắt nguồn xong trước rồi mới đọc.
	err = tx.QueryRowContext(ctx, `SELECT held_full_id, held_current, held_removing,
			claimed_until IS NOT NULL AND claimed_until BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => $2)
		FROM ioc_source_state WHERE source_id = $1 FOR UPDATE`, id, loopClaim.Seconds()).Scan(&held, &current, &wouldRemove, &busy)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return errSourceNotFound
	case err != nil:
		return lockError("đọc bản kéo đang chờ", err)
	case !held.Valid || held.UUID != pull:
		return errPullChanged
	case busy:
		return errSourceBusy
	}
	if _, err := tx.ExecContext(ctx, `UPDATE ioc_source_state SET discarded_full_id = held_full_id, held_since = NULL,
			held_current = NULL, held_removing = NULL, held_full_id = NULL, held_stale = false, alerted_held = false
		WHERE source_id = $1`, id); err != nil {
		return lockError("bỏ bản kéo đang chờ", err)
	}
	if err := s.audit.Write(ctx, tx, event(int(current.Int64), int(wouldRemove.Int64))); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("bỏ bản kéo đang chờ: %w", err)
	}
	return nil
}
