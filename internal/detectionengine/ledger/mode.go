package ledger

// Đổi chế độ luật: Nháp, Chạy thử, Bật cảnh báo, Tạm dừng và chạy lại (06.16 mục
// 3.2, 6.4). Giống phần ghi ở write.go, mỗi thay đổi nằm cùng giao dịch với bằng
// chứng kiểm toán của nó, và tăng change_seq để lượt quét đang chạy bằng chế độ cũ
// không ghi được gì.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

var (
	// ErrModeNotAllowed báo bước đổi chế độ không được làm, ví dụ đưa luật về Nháp,
	// tạm dừng luật chưa chạy, hay đổi chế độ luật không quét kho.
	ErrModeNotAllowed = errors.New("không đổi được sang chế độ này")
	// ErrRuleNotTrialled báo luật Nháp chưa từng chạy thử bị bật thẳng mà yêu cầu chưa
	// xác nhận. Server hỏi, không phải console, để lời gọi API trực tiếp cũng phải xác nhận.
	ErrRuleNotTrialled = errors.New("luật chưa từng chạy thử")
	// ErrRuleNotRunnable báo truy vấn của phiên bản đang chạy không dịch được, nên bật
	// lên chỉ để lỗi. Lỗi của phép kiểm nằm trong chuỗi bọc.
	ErrRuleNotRunnable = errors.New("truy vấn của luật không chạy được")
	// ErrHorizonUnknown báo không đọc được mốc an toàn của kho, nên không biết luật
	// bắt đầu xét từ đâu. Lỗi gốc của kho nằm trong chuỗi bọc.
	ErrHorizonUnknown = errors.New("không đọc được mốc an toàn của kho")
)

// Hành động kiểm toán của việc đổi chế độ, đặt theo chế độ được yêu cầu, nên dòng
// bị từ chối cũng cho biết người ta định làm gì. Chạy lại sau tạm dừng là ActionTrial
// hoặc ActionEnable với mode_before là paused.
const (
	ActionTrial   = "rule.trial"    // Đưa sang Chạy thử.
	ActionEnable  = "rule.enable"   // Bật cảnh báo.
	ActionPause   = "rule.pause"    // Tạm dừng.
	ActionSetMode = "rule.set_mode" // Yêu cầu một chế độ không đặt được.
)

// ModeAction trả hành động kiểm toán của việc đưa luật sang chế độ mode.
func ModeAction(mode string) string {
	switch mode {
	case "trial":
		return ActionTrial
	case "alert":
		return ActionEnable
	case "paused":
		return ActionPause
	}
	return ActionSetMode
}

// nextModes là các bước đổi chế độ được làm, theo chế độ hiện tại (06.16 mục 3.2).
var nextModes = map[string][]string{
	"draft":  {"trial", "alert"},  // Luật Nháp chưa chạy nên không có gì để tạm dừng.
	"trial":  {"alert", "paused"}, // Đã thử xong thì bật, hoặc dừng.
	"alert":  {"trial", "paused"}, // Quay về thử lại khi luật ồn, hoặc dừng.
	"paused": {"trial", "alert"},  // Chạy lại vào một trong hai chế độ đang chạy.
}

// ModeChange là một yêu cầu đổi chế độ.
type ModeChange struct {
	Rule              uuid.UUID // Luật cần đổi.
	Expected          int64     // change_seq người đổi đang thấy; khác thì người khác vừa đổi luật.
	Mode              string    // Chế độ muốn có: trial, alert hoặc paused.
	ConfirmUntrialled bool      // Người đổi đã xác nhận bật luật chưa từng chạy thử. Bị bỏ qua ở mọi trường hợp khác.
}

// SetMode đổi chế độ luật (06.16 mục 3.2). Dùng được cho luật mọi nguồn có quét kho.
// Luật bắt đầu chạy từ Nháp lấy mốc là mốc an toàn hiện tại, nên chỉ xét sự kiện ghi
// kho từ lúc đó.
//
// Tham số:
//   - ctx:      huỷ thì giao dịch bị huỷ, không có gì được lưu.
//   - rec:      nơi ghi kiểm toán, trong cùng giao dịch.
//   - by:       người đổi.
//   - change:   luật, change_seq đang thấy và chế độ muốn có.
//   - runnable: trả lỗi khi truy vấn của phiên bản đang chạy không dịch được. Chỉ được
//     gọi khi chế độ mới là Chạy thử hoặc Bật.
//   - horizon:  đọc mốc an toàn của kho (Store.Horizon), phải tự có hạn ngắn hơn 30
//     giây vì nó được gọi trong giao dịch. Chỉ được gọi khi luật đang không chạy.
//
// Trả luật sau khi đổi, và true khi việc đổi phát hiện đồng hồ kho đã lùi và đã đưa
// mốc của mọi luật về trước, để bên gọi báo cảnh báo hệ thống. Lỗi là ErrRuleNotFound,
// ErrRuleChanged, ErrModeNotAllowed, lỗi của runnable bọc trong ErrRuleNotRunnable,
// một trong ba lỗi trần của caps.go, ErrRuleNotTrialled, ErrHorizonUnknown,
// audit.ErrWrite hay lỗi PostgreSQL. Lỗi nào thì chế độ cũng giữ nguyên và không có
// gì được lưu.
func (l *Ledger) SetMode(ctx context.Context, rec *audit.Recorder, by Author, change ModeChange,
	runnable func(Rule) error, horizon func(context.Context) (eventread.Horizon, error)) (RuleStatus, bool, error) {
	var (
		out     RuleStatus
		rewound bool // Việc đổi này đã đưa mốc về trước vì đồng hồ kho lùi.
	)
	err := l.inTx(ctx, func(tx *sql.Tx) error {
		if err := lockCaps(ctx, tx); err != nil {
			return err
		}
		r, err := lockRule(ctx, tx, change.Rule)
		if err != nil {
			return err
		}
		if r.changeSeq != change.Expected {
			return ErrRuleChanged
		}
		// Luật language 'none' (Tình trạng phát hiện) do server tự sinh, không quét kho,
		// nên không có chế độ nào để đổi.
		// Luật "Đối chiếu IoC" chỉ Bật hoặc Tạm dừng: chạy thử một danh sách không nói được
		// điều gì (06.17 mục 5.1).
		indicators := r.rule.Language == "ioc"
		if !slices.Contains(nextModes[r.mode], change.Mode) || r.rule.Language == "none" || (indicators && change.Mode == "trial") {
			return ErrModeNotAllowed
		}
		if change.Mode != "paused" && !indicators { // Luật IoC không có câu truy vấn để dịch.
			if err := runnable(r.rule); err != nil {
				return fmt.Errorf("%w: %w", ErrRuleNotRunnable, err)
			}
		}
		// Chỉ luật đang không chạy mới xin thêm chỗ: đổi giữa Chạy thử và Bật không
		// đổi số luật đang chạy.
		if change.Mode != "paused" && (r.mode == "draft" || r.mode == "paused") && !indicators {
			if err := checkCaps(ctx, tx, change.Rule, r.shape, nil); err != nil {
				return err
			}
		}
		// Chỉ bước Nháp sang Bật mới hỏi: chạy lại sau tạm dừng thì không. Phép này đứng
		// sau mọi phép kiểm khác, để người dùng không xác nhận xong rồi mới bị từ chối.
		untrialled := r.mode == "draft" && change.Mode == "alert" && !r.trialled
		if untrialled && !change.ConfirmUntrialled {
			return ErrRuleNotTrialled
		}
		switch {
		case change.Mode == "paused":
			err = pauseRule(ctx, tx, change.Rule)
		case r.mode == "draft":
			rewound, err = startRule(ctx, tx, change, horizon)
		case r.mode == "paused":
			rewound, err = resumeRule(ctx, tx, change, horizon)
		default: // trial và alert đổi qua lại.
			err = switchRule(ctx, tx, change)
		}
		if err != nil {
			return err
		}
		if err := l.reportClockBack(ctx, tx, rewound); err != nil {
			return err
		}
		if out, err = l.ruleIn(ctx, tx, change.Rule, by.View); err != nil {
			return err
		}
		return by.succeeded(ctx, tx, rec, ModeAction(change.Mode), change.Rule, auditDetails{
			VersionBefore: uint32(r.rule.Version), VersionAfter: out.Version, ModeBefore: r.mode, ModeAfter: out.Mode, //nolint:gosec // Phiên bản luôn dương (CHECK trong database).
			ConfirmedUntrialled: untrialled, // Người xem kiểm toán thấy ai bật mà bỏ qua chạy thử.
		})
	})
	if err != nil {
		return RuleStatus{}, false, err // Giao dịch đã huỷ, nên mốc cũng không lùi.
	}
	return out, rewound, nil
}

// lockedRule là luật đã khoá để đổi chế độ, với phiên bản đang chạy của nó.
type lockedRule struct {
	rule      Rule      // Phần của phiên bản đang chạy mà phép kiểm truy vấn cần.
	shape     ruleShape // Loại và chu kỳ, cho trần số luật đang chạy.
	mode      string    // Chế độ hiện tại.
	changeSeq int64     // Số lần đổi hiện tại.
	trialled  bool      // Đã từng vào Chạy thử, hoặc đã xong một lượt chạy thử trên dữ liệu cũ.
}

// lockRule khoá dòng luật id và đọc nó cùng phiên bản đang chạy. Người sửa hay đổi chế
// độ khác phải chờ rồi thấy change_seq mới, và lần ghi kết quả (FOR SHARE) không chen
// vào giữa.
//
// Trả ErrRuleNotFound khi không có hoặc đã xoá, hoặc lỗi PostgreSQL.
func lockRule(ctx context.Context, tx *sql.Tx, id uuid.UUID) (lockedRule, error) {
	out := lockedRule{rule: Rule{ID: id}}
	var fields []byte // entity_fields dạng JSON.
	// NO KEY để khoá ngoại rule_id vẫn thêm được dòng ở bảng khác.
	err := tx.QueryRowContext(ctx, `SELECT r.mode, r.change_seq, r.trialled_at IS NOT NULL, v.version, v.language, v.query, v.window_seconds, v.every_seconds, to_json(v.entity_fields)
		FROM rule r JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version
		WHERE r.rule_id = $1 AND r.deleted_at IS NULL FOR NO KEY UPDATE OF r`, id).
		Scan(&out.mode, &out.changeSeq, &out.trialled, &out.rule.Version, &out.rule.Language, &out.rule.Query, &out.shape.window, &out.shape.every, &fields)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return lockedRule{}, ErrRuleNotFound
	case err != nil:
		return lockedRule{}, fmt.Errorf("khoá luật: %w", err)
	}
	if err := json.Unmarshal(fields, &out.rule.EntityFields); err != nil {
		return lockedRule{}, fmt.Errorf("đọc trường thực thể của luật %s: %w", id, err)
	}
	out.rule.Window = time.Duration(out.shape.window) * time.Second
	return out, nil
}

// safeMark đọc mốc an toàn cho một luật sắp chạy. Đồng hồ kho đã lùi dưới mốc cao
// nhất của mọi luật thì đưa mốc về trước ngay trong tx (mục 6.4), để mốc và khoảng
// trống tính sau đó không dựa trên mốc của đồng hồ cũ.
//
// Trả mốc an toàn và việc có đưa mốc về trước hay không, hoặc ErrHorizonUnknown hay
// lỗi PostgreSQL.
func safeMark(ctx context.Context, tx *sql.Tx, horizon func(context.Context) (eventread.Horizon, error)) (time.Time, bool, error) {
	var top sql.NullTime // Đọc trước khi hỏi kho, như RewindIfBehind.
	if err := tx.QueryRowContext(ctx, topMarkSQL).Scan(&top); err != nil {
		return time.Time{}, false, fmt.Errorf("đọc mốc cao nhất: %w", err)
	}
	h, err := horizon(ctx)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("%w: %w", ErrHorizonUnknown, err)
	}
	if !top.Valid || !h.Safe.Before(top.Time.Add(-clockBackMargin)) {
		return h.Safe, false, nil
	}
	rewound, err := rewind(ctx, tx, uuid.NullUUID{}, h.Safe)
	return h.Safe, rewound, err
}

// startRule đưa luật Nháp vào chạy (06.16 mục 3.2): đổi chế độ và tạo việc quét.
//
// Tham số:
//   - change:  yêu cầu đã qua các phép kiểm của SetMode.
//   - horizon: đọc mốc an toàn của kho, làm mốc đầu của luật.
//
// Trả việc có đưa mốc của các luật khác về trước hay không, hoặc ErrHorizonUnknown
// hay lỗi PostgreSQL.
func startRule(ctx context.Context, tx *sql.Tx, change ModeChange, horizon func(context.Context) (eventread.Horizon, error)) (bool, error) {
	safe, rewound, err := safeMark(ctx, tx, horizon)
	if err != nil {
		return false, err
	}
	if err := writeMode(ctx, tx, change.Rule, change.Mode); err != nil {
		return false, err
	}
	// Một mốc cho cả ba cột: chưa xét gì trước mốc (scan_from), luật bắt đầu chạy từ
	// đó (live_since) và phiên bản này cũng vậy (version_since). next_run_at mặc định
	// là bây giờ nên luật được nhận ngay.
	if _, err := tx.ExecContext(ctx, `INSERT INTO scan_task (task_id, rule_id, kind, state, scan_from, live_since, version_since)
		VALUES ($1, $2, 'live', 'active', $3, $3, $3)`, uuid.New(), change.Rule, safe); err != nil {
		return false, fmt.Errorf("tạo việc quét của luật: %w", err)
	}
	return rewound, nil
}

// switchRule đổi giữa Chạy thử và Bật (06.16 mục 3.2). Mốc giữ nguyên nên không
// đoạn nào bị bỏ. version_since bằng mốc để luật đếm coi mọi cửa sổ là chưa trả: hai
// chế độ có hai sổ khớp riêng. Lượt quét đang chạy bằng chế độ cũ không ghi được gì
// vì change_seq đã đổi, và lát đó được đọc lại bằng chế độ mới. Số lần lỗi giữ
// nguyên, vì truy vấn không đổi.
//
// Trả lỗi PostgreSQL.
func switchRule(ctx context.Context, tx *sql.Tx, change ModeChange) error {
	if err := writeMode(ctx, tx, change.Rule, change.Mode); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE scan_task SET version_since = scan_from, next_run_at = clock_timestamp()
		WHERE rule_id = $1 AND kind = 'live'`, change.Rule); err != nil {
		return fmt.Errorf("đặt lại việc quét của luật: %w", err)
	}
	return nil
}

// pauseRule tạm dừng luật id (06.16 mục 3.2): nhớ chế độ hiện tại, và dừng việc quét
// với mốc đứng yên. Câu nhận việc bỏ qua việc 'stopped', và khoảng trống của luật
// tạm dừng cũng nằm chờ. Lượt đang chạy không ghi được gì vì change_seq đã đổi; phần
// cảnh báo đang chờ cooldown vẫn được gửi nốt.
//
// Trả lỗi PostgreSQL.
func pauseRule(ctx context.Context, tx *sql.Tx, id uuid.UUID) error {
	// Vế phải của SET đọc giá trị cũ, nên resume_mode nhận chế độ trước khi dừng.
	if _, err := tx.ExecContext(ctx, `UPDATE rule SET mode = 'paused', resume_mode = mode, change_seq = change_seq + 1
		WHERE rule_id = $1`, id); err != nil {
		return fmt.Errorf("tạm dừng luật: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE scan_task SET state = 'stopped', next_run_at = clock_timestamp()
		WHERE rule_id = $1 AND kind = 'live'`, id); err != nil {
		return fmt.Errorf("dừng việc quét của luật: %w", err)
	}
	return nil
}

// resumeRule cho luật tạm dừng chạy lại (06.16 mục 3.2): mốc mới là mốc an toàn hiện
// tại, và đoạn đã bỏ qua thành khoảng trống 'paused' chờ người quyết có quét bù không
// (mục 7). Số lần lỗi về 0, vì chúng thuộc về lần chạy trước. live_since giữ nguyên.
//
// Tham số:
//   - change:  yêu cầu đã qua các phép kiểm của SetMode.
//   - horizon: đọc mốc an toàn của kho, làm mốc mới của luật.
//
// Trả việc có đưa mốc của mọi luật về trước hay không, hoặc ErrHorizonUnknown hay
// lỗi PostgreSQL.
func resumeRule(ctx context.Context, tx *sql.Tx, change ModeChange, horizon func(context.Context) (eventread.Horizon, error)) (bool, error) {
	safe, rewound, err := safeMark(ctx, tx, horizon) // Trước khi đọc mốc cũ: nó có thể vừa lùi.
	if err != nil {
		return false, err
	}
	var (
		task   uuid.UUID // Việc quét đang dừng của luật.
		from   time.Time // Mốc lúc dừng: chưa xét gì từ đó.
		before string    // Chế độ trước khi dừng: đoạn bị bỏ lại thuộc về chế độ đó.
	)
	if err := tx.QueryRowContext(ctx, `SELECT t.task_id, t.scan_from, coalesce(r.resume_mode, r.mode)
		FROM scan_task t JOIN rule r USING (rule_id) WHERE t.rule_id = $1 AND t.kind = 'live' FOR UPDATE OF t`,
		change.Rule).Scan(&task, &from, &before); err != nil {
		return false, fmt.Errorf("khoá việc quét của luật: %w", err)
	}
	to := from // Mốc an toàn chưa qua mốc cũ thì không đoạn nào bị bỏ, và mốc không lùi.
	if safe.After(from) {
		to = safe
		// ID, task: luật và mốc của nó; From, To: đoạn bị bỏ lại khi tạm dừng.
		if err := extendGap(ctx, tx, Rule{ID: change.Rule, task: task, mode: before}, "paused", "waiting", eventread.Slice{From: from, To: to}); err != nil {
			return false, err
		}
	}
	if err := writeMode(ctx, tx, change.Rule, change.Mode); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE scan_task SET state = 'active', scan_from = $2, version_since = $2,
		failures = 0, last_error = NULL, next_run_at = clock_timestamp() WHERE task_id = $1`, task, to); err != nil {
		return false, fmt.Errorf("chạy lại việc quét của luật: %w", err)
	}
	return rewound, nil
}

// writeMode đổi cột mode của luật id sang một chế độ đang chạy và tăng change_seq.
// Lần đầu vào Chạy thử thì ghi trialled_at, để lần bật sau không phải xác nhận.
func writeMode(ctx context.Context, tx *sql.Tx, id uuid.UUID, mode string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE rule SET mode = $2, resume_mode = NULL, change_seq = change_seq + 1,
		trialled_at = CASE WHEN $2 = 'trial' THEN coalesce(trialled_at, now()) ELSE trialled_at END
		WHERE rule_id = $1`, id, mode); err != nil {
		return fmt.Errorf("đổi chế độ luật: %w", err)
	}
	return nil
}
