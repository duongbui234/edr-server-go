package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// Mã lỗi trong scan_task.last_error mà chính server đặt. Mã của kho và của
// PostgreSQL do FaultCode ghép.
const (
	tooHeavyCode     = "TOO_HEAVY"     // Kho không đọc nổi lát.
	tooManyCode      = "TOO_MANY"      // Luật khớp quá nhiều sự kiện trong lát.
	invalidQueryCode = "QUERY_INVALID" // Câu truy vấn hoặc trường thực thể của luật không dịch được.
)

// Fail ghi một lượt chạy lỗi và chọn bước kế tiếp (LLD 06.16 mục 6.3). Gọi cho
// mọi lỗi xảy ra sau Claim, trừ ErrStoreClockBack (gọi Rewind).
//
//	lỗi hạ tầng, phạm vi chặn đổi   giữ mốc, trả việc, không tính là lỗi của luật
//	lát quá nặng, còn chia được     giảm nửa lát
//	lô nhiều luật                   tăng failures của mọi luật, lần sau chạy riêng từng luật
//	một luật                        chờ tăng dần; lỗi lần thứ 10 thì ghi khoảng trống rồi đi tiếp
//	quét bù                         chờ tăng dần tới 1 giờ, không bỏ lát nào
//
// Tham số:
//   - ctx:   hạn của lần ghi. Không dùng lại ctx đã hết hạn của lần đọc.
//   - lot:   lô từ Claim. Không dùng lại sau lời gọi này.
//   - slice: lát đang đọc. Lỗi trước khi có lát thì để giá trị rỗng.
//   - cause: lỗi gặp phải. Bên gọi tự ghi log nó.
//
// Trả lỗi khi chính lần ghi này lỗi. Khi đó thẻ tự hết hạn sau 2 phút.
func (l *Ledger) Fail(ctx context.Context, lot *Lot, slice eventread.Slice, cause error) error {
	blamed := 0
	if err := l.inTx(ctx, func(tx *sql.Tx) error {
		held, err := lockLot(ctx, tx, lot, nil)
		if err != nil {
			return err
		}
		if err := release(ctx, tx, tasksIn(lot, held, changed)); err != nil {
			return err
		}
		switch {
		case errors.Is(cause, ErrHoldsChanged) || Transient(cause):
			return release(ctx, tx, tasksIn(lot, held, current))
		case errors.Is(cause, eventread.ErrTooHeavy):
			blamed, err = tooHeavy(ctx, tx, lot, held, current, slice, tooHeavyCode)
		default:
			blamed, err = blame(ctx, tx, lot, held, current, slice, FaultCode(cause))
		}
		return err
	}); err != nil {
		return err
	}
	l.countFailures(FaultCode(cause), blamed)
	return nil
}

// tooHeavy xử lý các luật ở tình trạng which mà lát của chúng quá nặng: đặt lát
// kế tiếp bằng nửa lát vừa đọc, ngắn nhất 1 giây, rồi trả việc (mục 4.2). Độ dài
// nằm trong PostgreSQL nên lần nhận sau không dò lại từ đầu.
//
// Lát đã ngắn nhất, hoặc đọc gọn mà vẫn quá nặng, thì chia nữa không giúp gì nên
// tính là lỗi của luật với mã code. Trả số luật bị tính lỗi, như blame.
func tooHeavy(ctx context.Context, tx *sql.Tx, lot *Lot, held []holding, which standing, slice eventread.Slice, code string) (int, error) {
	length := slice.To.Sub(slice.From)
	if slice.Compact || length <= minSlice {
		return blame(ctx, tx, lot, held, which, slice, code)
	}
	tasks := tasksIn(lot, held, which)
	if len(tasks) == 0 {
		return 0, nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE scan_task SET slice_seconds = $2, claim_id = NULL, claimed_until = NULL, next_run_at = clock_timestamp()
		WHERE task_id = ANY($1::uuid[])`, tasks, int64(max(length/2, minSlice)/time.Second)); err != nil {
		return 0, fmt.Errorf("giảm độ dài lát: %w", err)
	}
	return 0, nil
}

// blame tính một lần lỗi cho mỗi luật ở tình trạng which và trả việc của chúng.
//
// Tham số:
//   - slice: lát bị lỗi, thành khoảng trống khi luật đã lỗi đủ số lần.
//   - code:  mã lỗi cho cột last_error.
//
// Trả số luật bị tính lỗi, để cộng vào số đo sau khi giao dịch commit.
func blame(ctx context.Context, tx *sql.Tx, lot *Lot, held []holding, which standing, slice eventread.Slice, code string) (int, error) {
	blamed := 0
	for i, r := range lot.Rules {
		if held[i].state != which {
			continue
		}
		blamed++
		failures := held[i].failures + 1
		var wait time.Duration // 0: chạy lại ngay.
		switch {
		case lot.gap:
			wait = Backoff(failures, maxGapBackoff)
		case len(lot.Rules) > 1:
			// Chưa biết luật nào hỏng. failures khác 0 làm Claim cho từng luật chạy
			// riêng: luật tốt đọc xong thì về 0 và nhập lại lô, luật hỏng lộ ra.
		case failures >= maxFailures && !slice.Empty():
			if err := skip(ctx, tx, lot, r, slice, code); err != nil {
				return 0, err
			}
			continue
		default:
			wait = Backoff(failures, maxRuleBackoff)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE scan_task SET failures = failures + 1, last_error = $2, claim_id = NULL, claimed_until = NULL,
			  next_run_at = clock_timestamp() + make_interval(secs => $3)
			WHERE task_id = $1`, r.task, code, wait.Seconds()); err != nil {
			return 0, fmt.Errorf("ghi lần lỗi của luật: %w", err)
		}
	}
	return blamed, nil
}

// skip ghi khoảng trống cho lát mà luật r đã lỗi nhiều lần, rồi dời mốc qua lát
// đó. Không bỏ qua thì một đoạn dữ liệu làm luật lỗi sẽ giữ luật đứng yên mãi.
//
// failures không về 0, nên lát sau vẫn lỗi thì vào khoảng trống ngay lần đầu.
func skip(ctx context.Context, tx *sql.Tx, lot *Lot, r Rule, slice eventread.Slice, code string) error {
	if err := extendGap(ctx, tx, r, "failed", "active", slice); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE scan_task t SET scan_from = $2, failures = t.failures + 1, last_error = $3, claim_id = NULL, claimed_until = NULL, next_run_at = `+nextRunSQL+`
		FROM rule r JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version
		WHERE t.task_id = $1 AND r.rule_id = t.rule_id`, r.task, slice.To, code, lot.full(slice)); err != nil {
		return fmt.Errorf("bỏ qua lát lỗi: %w", err)
	}
	return nil
}

// Backoff trả thời gian chờ trước lần thử kế tiếp: 1, 2, 4… giây, không quá limit.
// Phần ngẫu nhiên rút ngắn tối đa một nửa, để nhiều luật cùng lỗi không cùng gọi
// kho lại một lúc. Chỉ rút ngắn: Claim coi giờ hẹn xa hơn limit là đồng hồ lùi.
//
// Tham số failures là số lần lỗi liên tiếp, từ 1. Vòng quét và vòng gửi outbox cũng
// dùng hàm này để chờ khi hạ tầng lỗi.
func Backoff(failures int, limit time.Duration) time.Duration {
	wait := min(time.Second<<min(failures-1, 12), limit) // Chặn số lần dịch bit: luật lỗi cả tháng có failures rất lớn, dịch quá thì tràn số.
	return wait/2 + rand.N(wait/2)                       // #nosec G404 -- chỉ để rải đều giờ thử lại, không phải giá trị bí mật.
}

// rewindSQL là câu ở LLD 06.16 mục 6.4. $1: thẻ của lô vừa thấy dấu hiệu, $2: mốc
// an toàn vừa đọc.
const rewindSQL = `
-- live khoá mọi dòng live theo thứ tự cố định. back tính chung cho mọi luật: không biết đồng hồ lùi lúc nào
-- kể từ lượt chạy tốt gần nhất, nên lùi thêm đúng khoảng đó, ít nhất một giờ.
WITH live AS (
  SELECT task_id, last_ok_at, claim_id FROM scan_task WHERE kind = 'live' ORDER BY task_id FOR UPDATE
),
target AS (
  SELECT $2::timestamptz - greatest(interval '1 hour', clock_timestamp() - max(last_ok_at)) AS back
  FROM live HAVING bool_or(claim_id = $1) -- Thẻ không còn thì bản khác đã xử lý, không lùi lần nữa.
)
-- Trả mọi thẻ, để lượt đang đọc bằng mốc cũ không ghi được và không kéo mốc lên lại.
UPDATE scan_task t SET scan_from = target.back, live_since = least(t.live_since, target.back),
  claim_id = NULL, claimed_until = NULL, next_run_at = clock_timestamp()
FROM target, live
WHERE t.task_id = live.task_id AND t.scan_from > target.back`

// Rewind đưa mốc của mọi luật về trước sau khi đồng hồ kho bị chỉnh lùi (LLD
// 06.16 mục 6.4), kể cả luật đang tạm dừng. Không làm vậy thì mọi dòng ghi kho
// cho tới khi đồng hồ đuổi kịp mốc cũ đều nằm dưới mốc và không ai xét. Sự kiện
// đọc lại không báo lặp nhờ sổ khớp.
//
// Tham số:
//   - lot:     lô mà Slice vừa trả ErrStoreClockBack. Không dùng lại sau lời gọi này.
//   - horizon: mốc an toàn vừa đọc (Horizon.Safe).
//
// Bản khác đã lùi mốc trước thì không làm gì. Lỗi chỉ là lỗi của PostgreSQL.
func (l *Ledger) Rewind(ctx context.Context, lot *Lot, horizon time.Time) error {
	if _, err := l.db.ExecContext(ctx, rewindSQL, lot.claim, horizon); err != nil {
		return fmt.Errorf("lùi mốc sau khi đồng hồ kho lùi: %w", err)
	}
	return nil
}
