package ledger

// Việc người dùng làm với khoảng trống phát hiện (06.16 mục 7 và 10): quyết quét bù hay
// bỏ qua khoảng đang chờ, và yêu cầu quét lại một đoạn tự chọn. Việc đọc kho do làn
// Backfill làm (claim.go); ở đây chỉ đổi dòng việc quét. Mỗi thay đổi nằm cùng giao dịch
// với bằng chứng kiểm toán của nó, như write.go.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

var (
	// ErrGapNotFound báo không có khoảng trống với ID đã hỏi, hoặc luật của nó đã xoá.
	ErrGapNotFound = errors.New("không có khoảng trống")
	// ErrGapNotWaiting báo khoảng trống không chờ người quyết: đang quét, đã xong, đã bỏ
	// qua hoặc đã mất.
	ErrGapNotWaiting = errors.New("khoảng trống không chờ quyết")
	// ErrGapChanged báo đoạn của khoảng trống không còn như người quyết đang thấy.
	ErrGapChanged = errors.New("khoảng trống đã đổi")
	// ErrRuleNotRunning báo luật không ở chế độ Chạy thử hay Bật, nên không ai quét lại
	// cho nó.
	ErrRuleNotRunning = errors.New("luật không chạy")
	// ErrRescanRange báo đoạn xin quét lại rỗng, chưa được luật xét tới, hoặc cũ hơn mọi
	// thời hạn lưu.
	ErrRescanRange = errors.New("đoạn quét lại không dùng được")
)

// Hành động kiểm toán của việc xử lý khoảng trống.
const (
	ActionGapScan = "rule.gap_scan" // Quyết quét bù một khoảng đang chờ.
	ActionGapSkip = "rule.gap_skip" // Quyết bỏ qua một khoảng đang chờ.
	ActionRescan  = "rule.rescan"   // Yêu cầu quét lại một đoạn tự chọn.
)

// scanDetails là bằng chứng kiểm toán của một thay đổi trên khoảng trống: đoạn nào đã
// được quét, bị bỏ hay được quét lại.
type scanDetails struct {
	ScanID string    `json:"scan_id"` // task_id của khoảng trống.
	From   time.Time `json:"from"`    // Đầu đoạn, theo giờ ghi kho.
	To     time.Time `json:"to"`      // Cuối đoạn.
}

// GapDecision là quyết định của người dùng về một khoảng trống đang chờ.
type GapDecision struct {
	Gap  uuid.UUID // Khoảng trống.
	Scan bool      // true: quét bù. false: bỏ qua.
	Note string    // Lý do, đã cắt khoảng trắng và kiểm độ dài. Bỏ qua thì không được rỗng.
	// From, To là đoạn người quyết đang thấy. Khác đoạn đang lưu thì từ chối.
	From, To time.Time
}

// Action trả hành động kiểm toán của quyết định, cho cả lần làm được lẫn lần bị từ chối.
func (d GapDecision) Action() string {
	if d.Scan {
		return ActionGapScan
	}
	return ActionGapSkip
}

// ResolveGap quyết một khoảng trống đang chờ (06.16 mục 7). Quét bù thì khoảng trống
// thành 'active' và đến hạn ngay; bỏ qua thì thành 'skipped' và không ai quét nữa.
//
// Tham số:
//   - ctx: huỷ thì giao dịch bị huỷ, không có gì được lưu.
//   - rec: nơi ghi kiểm toán, trong cùng giao dịch.
//   - by:  người quyết.
//   - d:   khoảng trống, quyết định và lý do.
//
// Trả ID luật của khoảng trống (uuid.Nil khi không tìm được, để bên gọi ghi lần bị từ
// chối) và khoảng trống sau khi đổi. Lỗi là ErrGapNotFound, ErrGapNotWaiting,
// ErrGapChanged, audit.ErrWrite hay lỗi PostgreSQL; lỗi nào thì cũng không có gì được lưu.
func (l *Ledger) ResolveGap(ctx context.Context, rec *audit.Recorder, by Author, d GapDecision) (uuid.UUID, Scan, error) {
	var (
		rule uuid.UUID
		out  Scan
	)
	err := l.inTx(ctx, func(tx *sql.Tx) error {
		var (
			state    string
			from, to time.Time
		)
		// Khoá dòng khoảng trống: hai người cùng quyết thì người sau thấy trạng thái mới.
		err := tx.QueryRowContext(ctx, `SELECT g.rule_id, g.state, g.scan_from, g.scan_to FROM scan_task g JOIN rule r USING (rule_id)
			WHERE g.task_id = $1 AND g.kind = 'gap' AND r.deleted_at IS NULL FOR UPDATE OF g`, d.Gap).Scan(&rule, &state, &from, &to)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return ErrGapNotFound
		case err != nil:
			return fmt.Errorf("khoá khoảng trống: %w", err)
		case state != "waiting":
			return ErrGapNotWaiting
		case !sameShown(from, d.From) || !sameShown(to, d.To):
			// Lượt dò chưa dứt thì đoạn còn dài thêm; quyết tiếp là quyết cả phần chưa ai thấy.
			return ErrGapChanged
		}
		// Quét bù: đến hạn ngay, số lỗi về 0. Bỏ qua: đóng việc, finished_at để việc dọn
		// tính tuổi của dòng.
		change := `UPDATE scan_task SET state = 'active', next_run_at = clock_timestamp(), failures = 0, last_error = NULL WHERE task_id = $1`
		if !d.Scan {
			change = `UPDATE scan_task SET state = 'skipped', finished_at = clock_timestamp() WHERE task_id = $1`
		}
		if _, err := tx.ExecContext(ctx, change, d.Gap); err != nil {
			return fmt.Errorf("đổi trạng thái khoảng trống: %w", err)
		}
		if out, err = readScan(ctx, tx, d.Gap); err != nil {
			return err
		}
		if err := scopeCounts(ctx, tx, by.View, &out); err != nil {
			return err
		}
		event := by.event(d.Action(), rule)
		event.OperationReason = d.Note
		// ScanID, From, To vào kiểm toán: đã quyết đoạn nào.
		return recordSuccess(ctx, tx, rec, event, scanDetails{ScanID: d.Gap.String(), From: from.UTC(), To: to.UTC()})
	})
	if err != nil {
		return rule, Scan{}, err
	}
	return rule, out, nil
}

// sameShown cho biết giờ đang lưu (stored) và giờ người quyết gửi lên (seen) là một. So tới
// mili giây, vì trang chỉ nhận giờ tới đó còn PostgreSQL giữ tới micro giây.
func sameShown(stored, seen time.Time) bool {
	return stored.Truncate(time.Millisecond).Equal(seen.Truncate(time.Millisecond))
}

// RescanRequest là một yêu cầu quét lại một đoạn đã qua của một luật.
type RescanRequest struct {
	Rule     uuid.UUID // Luật cần quét lại.
	From, To time.Time // Đoạn giờ ghi kho (đồng hồ ClickHouse): từ From tới trước To.
}

// StartRescan tạo một khoảng trống 'manual' để làn Backfill quét lại đoạn req (06.16 mục
// 7). Sổ khớp giữ nguyên, nên sự kiện đã báo không báo lại.
//
// Tham số:
//   - ctx:     huỷ thì giao dịch bị huỷ, không có gì được lưu.
//   - rec:     nơi ghi kiểm toán, trong cùng giao dịch.
//   - by:      người yêu cầu.
//   - req:     luật và đoạn.
//   - horizon: đọc mốc an toàn và thời hạn lưu của kho, phải tự có hạn ngắn.
//
// Trả việc quét vừa tạo. Lỗi là ErrRuleNotFound, ErrRuleNotRunning, ErrRescanRange,
// ErrHorizonUnknown, audit.ErrWrite hay lỗi PostgreSQL; lỗi nào thì không tạo gì.
func (l *Ledger) StartRescan(ctx context.Context, rec *audit.Recorder, by Author, req RescanRequest,
	horizon func(context.Context) (eventread.Horizon, error)) (Scan, error) {
	// Hỏi kho trước khi khoá luật, như StartPreview: kho chậm không được giữ khoá.
	h, horizonErr := horizon(ctx)
	id := uuid.New()
	var out Scan
	err := l.inTx(ctx, func(tx *sql.Tx) error {
		// Khoá luật để chế độ và mốc không đổi trong lúc kiểm.
		r, err := lockRule(ctx, tx, req.Rule)
		if err != nil {
			return err
		}
		if (r.mode != "trial" && r.mode != "alert") || r.rule.Language == "none" {
			return ErrRuleNotRunning
		}
		if horizonErr != nil {
			return fmt.Errorf("%w: %w", ErrHorizonUnknown, horizonErr)
		}
		var mark time.Time // Luật đã xét tới đâu.
		if err := tx.QueryRowContext(ctx, `SELECT scan_from FROM scan_task WHERE rule_id = $1 AND kind = 'live'`, req.Rule).Scan(&mark); err != nil {
			return fmt.Errorf("đọc mốc của luật: %w", err)
		}
		// Phần sau mốc thì lượt quét thường sẽ đọc; phần cũ hơn mọi thời hạn lưu thì không
		// còn gì để đọc.
		if !req.From.Before(req.To) || req.To.After(mark) || req.From.Before(h.StoreNow.Add(-h.LongestRetention)) {
			return ErrRescanRange
		}
		// alert_only: yêu cầu lúc đang Bật là muốn có cảnh báo, nên đoạn chờ nếu luật bị chuyển
		// sang Chạy thử trước khi quét xong.
		if _, err := tx.ExecContext(ctx, `INSERT INTO scan_task (task_id, rule_id, kind, reason, state, scan_from, scan_to, alert_only)
			VALUES ($1, $2, 'gap', 'manual', 'active', $3, $4, $5)`, id, req.Rule, req.From, req.To, r.mode == "alert"); err != nil {
			return fmt.Errorf("tạo việc quét lại: %w", err)
		}
		if out, err = readScan(ctx, tx, id); err != nil {
			return err
		}
		if err := scopeCounts(ctx, tx, by.View, &out); err != nil {
			return err
		}
		// ScanID, From, To vào kiểm toán: đã yêu cầu quét lại đoạn nào.
		return by.succeeded(ctx, tx, rec, ActionRescan, req.Rule, scanDetails{ScanID: id.String(), From: req.From.UTC(), To: req.To.UTC()})
	})
	if err != nil {
		return Scan{}, err
	}
	return out, nil
}
