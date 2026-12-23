package ledger

// Chạy thử luật trên dữ liệu cũ (06.16 mục 3.2): tạo lượt thử, huỷ nó, đọc tiến độ và
// kết quả, và kết thúc nó. Lượt thử là một việc quét loại preview, được nhận bằng làn
// Previews và ghi bằng Commit như mọi việc khác, nên dịch vụ dừng giữa chừng thì lần
// chạy sau làm tiếp từ scan_from.
//
// Lượt thử chỉ đụng dòng việc quét của nó, sổ khớp preview:<task_id> và cột
// rule.trialled_at. Nó không đụng mốc, số đếm theo ngày, khoảng trống, cảnh báo đang
// gộp hay outbox của luật.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

var (
	// ErrPreviewRunning báo luật đang có một lượt chạy thử chưa xong.
	ErrPreviewRunning = errors.New("luật đang có lượt chạy thử")
	// ErrScanNotFound báo không có lượt chạy thử với ID đã hỏi.
	ErrScanNotFound = errors.New("không có lượt chạy thử")
	// ErrPreviewNotRunning báo lượt chạy thử đã xong hoặc đã huỷ, nên không huỷ được nữa.
	ErrPreviewNotRunning = errors.New("lượt chạy thử không còn chạy")
	// ErrVersionNotFound báo luật không có phiên bản đã hỏi.
	ErrVersionNotFound = errors.New("luật không có phiên bản đó")
)

// Hành động kiểm toán của việc chạy thử trên dữ liệu cũ. Khác ActionTrial, là đưa luật
// sang chế độ Chạy thử trên sự kiện mới.
const (
	ActionPreview       = "rule.preview"        // Tạo lượt chạy thử.
	ActionPreviewCancel = "rule.preview_cancel" // Huỷ lượt đang chạy.
)

// previewScope là tên sổ khớp riêng của lượt chạy thử task.
func previewScope(task uuid.UUID) string { return "preview:" + task.String() }

// PreviewRequest là một yêu cầu chạy thử trên dữ liệu cũ.
type PreviewRequest struct {
	Rule    uuid.UUID     // Luật cần thử, ở chế độ nào cũng được.
	Version uint32        // Phiên bản cần thử. 0: phiên bản đang chạy.
	Range   time.Duration // Thử trên sự kiện ghi kho trong khoảng này, tính lùi từ mốc an toàn.
}

// previewDetails là bằng chứng kiểm toán của một lượt chạy thử.
type previewDetails struct {
	ScanID  string `json:"scan_id"`        // Lượt thử, cũng là tên sổ khớp preview:<scan_id>.
	Version uint32 `json:"version"`        // Phiên bản được thử.
	Days    int    `json:"days,omitempty"` // Độ dài khoảng. Vắng mặt khi huỷ.
}

// StartPreview tạo một lượt chạy thử của luật trên khoảng dữ liệu cũ req.Range tính
// tới mốc an toàn hiện tại. Lượt thử chạy sau, ở làn Previews.
//
// Tham số:
//   - ctx:      huỷ thì giao dịch bị huỷ, không có gì được lưu.
//   - rec:      nơi ghi kiểm toán, trong cùng giao dịch.
//   - by:       người chạy.
//   - req:      luật, phiên bản và khoảng. Bên gọi đã kiểm khoảng.
//   - runnable: trả lỗi khi truy vấn của phiên bản đó không dịch được.
//   - horizon:  đọc mốc an toàn của kho, phải tự có hạn ngắn.
//
// Trả ID lượt thử. Lỗi là ErrRuleNotFound, ErrVersionNotFound, ErrRuleNotRunnable,
// ErrPreviewRunning, ErrHorizonUnknown, audit.ErrWrite hay lỗi PostgreSQL; lỗi nào thì
// không có lượt thử nào được tạo.
func (l *Ledger) StartPreview(ctx context.Context, rec *audit.Recorder, by Author, req PreviewRequest,
	runnable func(Rule) error, horizon func(context.Context) (eventread.Horizon, error)) (uuid.UUID, error) {
	// Hỏi kho trước khi khoá luật: kho chậm không được giữ khoá làm lượt ghi của luật
	// đang chạy phải chờ. Khoảng thử không cần khớp chính xác với mốc của luật.
	h, horizonErr := horizon(ctx)
	id := uuid.New()
	err := l.inTx(ctx, func(tx *sql.Tx) error {
		// Khoá luật làm hai yêu cầu cùng lúc xếp hàng, nên phép kiểm "đang có lượt thử"
		// bên dưới không bị qua mặt.
		r, err := lockRule(ctx, tx, req.Rule)
		if err != nil {
			return err
		}
		rule := r.rule
		if req.Version != 0 && int(req.Version) != rule.Version {
			if rule, err = readVersion(ctx, tx, req.Rule, req.Version); err != nil {
				return err
			}
		}
		if rule.Language == "none" {
			return fmt.Errorf("%w: luật này không quét kho", ErrRuleNotRunnable)
		}
		if err := runnable(rule); err != nil {
			return fmt.Errorf("%w: %w", ErrRuleNotRunnable, err)
		}
		var running bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM scan_task WHERE rule_id = $1 AND kind = 'preview' AND state = 'active')`,
			req.Rule).Scan(&running); err != nil {
			return fmt.Errorf("tìm lượt chạy thử đang chạy: %w", err)
		}
		if running {
			return ErrPreviewRunning
		}
		if horizonErr != nil {
			return fmt.Errorf("%w: %w", ErrHorizonUnknown, horizonErr)
		}
		to := h.Safe.Truncate(time.Second) // Tròn giây như mốc của luật đang chạy.
		from := to.Add(-req.Range)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO scan_task (task_id, rule_id, kind, state, scan_from, scan_to, range_from, rule_version)
			VALUES ($1, $2, 'preview', 'active', $3, $4, $3, $5)`, id, req.Rule, from, to, rule.Version); err != nil {
			return fmt.Errorf("tạo lượt chạy thử: %w", err)
		}
		return by.succeeded(ctx, tx, rec, ActionPreview, req.Rule, previewDetails{
			ScanID: id.String(), Version: uint32(rule.Version), Days: int(req.Range / (24 * time.Hour)), //nolint:gosec // Phiên bản luôn dương (CHECK trong database).
		})
	})
	if err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// readVersion đọc phần một lượt quét cần của một phiên bản cũ hay chưa chạy của luật.
// Trả ErrVersionNotFound khi không có, hoặc lỗi PostgreSQL.
func readVersion(ctx context.Context, tx *sql.Tx, id uuid.UUID, version uint32) (Rule, error) {
	var (
		// ID, Version: luật và phiên bản được thử.
		out    = Rule{ID: id, Version: int(version)}
		window int64  // Giây.
		fields []byte // entity_fields dạng JSON.
	)
	err := tx.QueryRowContext(ctx, `SELECT language, query, window_seconds, to_json(entity_fields) FROM rule_version WHERE rule_id = $1 AND version = $2`,
		id, version).Scan(&out.Language, &out.Query, &window, &fields)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Rule{}, ErrVersionNotFound
	case err != nil:
		return Rule{}, fmt.Errorf("đọc phiên bản %d của luật %s: %w", version, id, err)
	}
	if err := json.Unmarshal(fields, &out.EntityFields); err != nil {
		return Rule{}, fmt.Errorf("đọc trường thực thể của luật %s: %w", id, err)
	}
	out.Window = time.Duration(window) * time.Second
	return out, nil
}

// CancelPreview huỷ một lượt chạy thử đang chạy. Lượt đang đọc dở mất thẻ giữ việc nên
// không ghi được gì thêm. Kết quả đã ghi giữ tới hạn dọn.
//
// Trả ID luật của lượt thử (uuid.Nil khi không có lượt đó), để bên gọi ghi kiểm toán
// lần bị từ chối. Lỗi là ErrScanNotFound, ErrPreviewNotRunning, audit.ErrWrite hay lỗi
// PostgreSQL.
func (l *Ledger) CancelPreview(ctx context.Context, rec *audit.Recorder, by Author, scan uuid.UUID) (uuid.UUID, error) {
	var rule uuid.UUID
	err := l.inTx(ctx, func(tx *sql.Tx) error {
		var (
			state   string
			version uint32
		)
		err := tx.QueryRowContext(ctx, `SELECT rule_id, state, rule_version FROM scan_task WHERE task_id = $1 AND kind = 'preview' FOR UPDATE`, scan).
			Scan(&rule, &state, &version)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return ErrScanNotFound
		case err != nil:
			return fmt.Errorf("khoá lượt chạy thử: %w", err)
		case state != "active":
			return ErrPreviewNotRunning
		}
		// Trạng thái skipped là "người dùng chọn bỏ". last_error rỗng phân biệt với lượt
		// bị bỏ vì lỗi.
		if _, err := tx.ExecContext(ctx, `UPDATE scan_task SET state = 'skipped', finished_at = clock_timestamp(), last_error = NULL,
			claim_id = NULL, claimed_until = NULL WHERE task_id = $1`, scan); err != nil {
			return fmt.Errorf("huỷ lượt chạy thử: %w", err)
		}
		// ScanID, Version vào kiểm toán: đã huỷ lượt nào, của phiên bản nào.
		return by.succeeded(ctx, tx, rec, ActionPreviewCancel, rule, previewDetails{ScanID: scan.String(), Version: version})
	})
	return rule, err
}

// countPredicted tính lại số cảnh báo dự kiến của lượt thử mà r đang chạy: số ID cảnh
// báo khác nhau trong sổ khớp của nó. Đếm lại cả sổ thay vì cộng dồn, vì một cảnh báo
// trải qua nhiều lát; sổ có nhiều nhất previewLimit dòng nên rẻ.
func countPredicted(ctx context.Context, tx *sql.Tx, r Rule) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE scan_task SET alerts = (SELECT count(DISTINCT alert_id) FROM rule_match WHERE rule_id = $2 AND scope = $3)
		WHERE task_id = $1`, r.task, r.ID, r.scope); err != nil {
		return fmt.Errorf("đếm cảnh báo dự kiến: %w", err)
	}
	return nil
}

// settleSQL chốt trạng thái lượt thử sau một lát. $1: việc, $2: lát này bị bỏ bớt,
// $3: trần kết quả. Chạm trần khi còn đoạn chưa đọc thì dừng và ghi là chưa đủ.
const settleSQL = `
UPDATE scan_task SET
  partial = partial OR $2 OR (matches >= $3 AND scan_from < scan_to),
  state = CASE WHEN matches >= $3 THEN 'done' ELSE state END,
  finished_at = CASE WHEN matches >= $3 THEN coalesce(finished_at, clock_timestamp()) ELSE finished_at END
WHERE task_id = $1
RETURNING state`

// settlePreview chốt lượt thử mà r vừa ghi một lát: đánh dấu chưa đủ khi có phần bị bỏ
// (cut), dừng khi chạm trần, và khi lượt thử đã xong thì ghi luật là đã thử.
func settlePreview(ctx context.Context, tx *sql.Tx, r Rule, cut bool) error {
	var state string
	if err := tx.QueryRowContext(ctx, settleSQL, r.task, cut, previewLimit).Scan(&state); err != nil {
		return fmt.Errorf("chốt lượt chạy thử: %w", err)
	}
	if state != "done" {
		return nil
	}
	return markTrialled(ctx, tx, r.ID)
}

// cutPreview kết thúc lượt thử không đọc tiếp được vì quá nhiều kết quả: xong, ghi là
// chưa đủ, và luật tính là đã thử.
func cutPreview(ctx context.Context, tx *sql.Tx, r Rule) error {
	if _, err := tx.ExecContext(ctx, `UPDATE scan_task SET state = 'done', partial = true, finished_at = clock_timestamp(),
		claim_id = NULL, claimed_until = NULL WHERE task_id = $1`, r.task); err != nil {
		return fmt.Errorf("cắt lượt chạy thử: %w", err)
	}
	return markTrialled(ctx, tx, r.ID)
}

// abandonPreview bỏ lượt thử đã lỗi quá số lần cho phép, giữ mã lỗi để người dùng thấy.
// Luật không tính là đã thử.
func abandonPreview(ctx context.Context, tx *sql.Tx, r Rule, code string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE scan_task SET state = 'skipped', partial = true, finished_at = clock_timestamp(),
		failures = failures + 1, last_error = $2, claim_id = NULL, claimed_until = NULL WHERE task_id = $1`, r.task, code); err != nil {
		return fmt.Errorf("bỏ lượt chạy thử lỗi: %w", err)
	}
	return nil
}

// markTrialled ghi lần đầu luật được chạy thử (06.16 mục 3.2), để bật sau đó không hỏi
// xác nhận. Không đổi change_seq: luật vẫn như cũ.
func markTrialled(ctx context.Context, tx *sql.Tx, rule uuid.UUID) error {
	if _, err := tx.ExecContext(ctx, `UPDATE rule SET trialled_at = clock_timestamp() WHERE rule_id = $1 AND trialled_at IS NULL`, rule); err != nil {
		return fmt.Errorf("ghi luật đã chạy thử: %w", err)
	}
	return nil
}

// Scan là một khoảng trống phát hiện hoặc một lượt chạy thử.
type Scan struct {
	ID        uuid.UUID // task_id.
	Rule      uuid.UUID // Luật sở hữu.
	Kind      string    // gap hoặc preview.
	Reason    string    // Lý do của khoảng trống; rỗng với lượt thử.
	State     string    // active, waiting, done, skipped hoặc lost.
	From      time.Time // Đầu phần chưa quét, theo giờ ghi kho.
	To        time.Time // Cuối khoảng.
	RangeFrom time.Time // Đầu khoảng đã chọn của lượt thử. Zero với khoảng trống.
	Matches   uint64    // Số kết quả mới đã ghi.
	Alerts    uint64    // Số cảnh báo dự kiến của lượt thử.
	Partial   bool      // Lượt thử chưa đủ: bị cắt, hoặc bỏ vì lỗi.
	LastError string    // Mã lỗi gần nhất, rỗng khi không lỗi.
	Version   uint32    // Phiên bản được thử. 0 với khoảng trống.
}

// scanColumns là các cột của một Scan (bảng scan_task tên t), theo đúng thứ tự mà
// scanTargets quét.
const scanColumns = `t.task_id, t.rule_id, t.kind, coalesce(t.reason, ''), t.state, t.scan_from, t.scan_to, t.range_from,
  t.matches, t.alerts, t.partial, coalesce(t.last_error, ''), coalesce(t.rule_version, 0)`

// scanTargets trả chỗ quét của scanColumns vào s. range_from là NULL với khoảng trống,
// nên quét vào rangeFrom rồi bên gọi chép sang s.
func scanTargets(s *Scan, rangeFrom *sql.NullTime) []any {
	return []any{&s.ID, &s.Rule, &s.Kind, &s.Reason, &s.State, &s.From, &s.To, rangeFrom,
		&s.Matches, &s.Alerts, &s.Partial, &s.LastError, &s.Version}
}

// readScan đọc việc quét id trong tx, để phản hồi mang đúng trạng thái mà giao dịch vừa
// ghi. Trả lỗi của PostgreSQL, gồm sql.ErrNoRows khi không có dòng đó.
func readScan(ctx context.Context, tx *sql.Tx, id uuid.UUID) (Scan, error) {
	var (
		s         Scan
		rangeFrom sql.NullTime
	)
	if err := tx.QueryRowContext(ctx, `SELECT `+scanColumns+` FROM scan_task t WHERE t.task_id = $1`, id).
		Scan(scanTargets(&s, &rangeFrom)...); err != nil {
		return Scan{}, fmt.Errorf("đọc việc quét: %w", err)
	}
	s.RangeFrom = rangeFrom.Time
	return s, nil
}

// scansSQL đọc việc quét không phải của luật đang chạy: chưa xong trước, rồi mới nhất
// trước. $1: ID một luật, NULL là mọi luật. $2: số dòng nhiều nhất.
const scansSQL = `
SELECT ` + scanColumns + `
FROM scan_task t JOIN rule r USING (rule_id)
WHERE t.kind <> 'live' AND r.deleted_at IS NULL AND ($1::uuid IS NULL OR t.rule_id = $1)
ORDER BY (t.state IN ('active', 'waiting')) DESC, t.created_at DESC, t.task_id
LIMIT $2`

// Scans trả khoảng trống và lượt chạy thử của luật rule, hoặc của mọi luật khi rule
// không hợp lệ (NULL), nhiều nhất maxScans dòng.
//
// Trả thêm true khi còn việc không nằm trong danh sách, để người xem không tưởng đã thấy
// hết. Lỗi là lỗi của PostgreSQL.
func (l *Ledger) Scans(ctx context.Context, rule uuid.NullUUID) ([]Scan, bool, error) {
	var out []Scan
	if err := each(ctx, l.db, func(rows *sql.Rows) error {
		var (
			s         Scan
			rangeFrom sql.NullTime // NULL với khoảng trống.
		)
		if err := rows.Scan(scanTargets(&s, &rangeFrom)...); err != nil {
			return err
		}
		s.RangeFrom = rangeFrom.Time
		out = append(out, s)
		return nil
	}, scansSQL, rule, maxScans+1); err != nil { // Dòng dư chỉ để biết còn việc nữa.
		return nil, false, fmt.Errorf("đọc việc quét: %w", err)
	}
	if len(out) > maxScans {
		return out[:maxScans], true, nil
	}
	return out, false, nil
}

// Match là một dòng sổ khớp để xem. Chỉ có ID và giờ: nội dung sự kiện lấy ở Event
// Search, nơi kiểm phạm vi thêm lần nữa.
type Match struct {
	Rule      uuid.UUID             // Luật đã khớp.
	Version   uint32                // Phiên bản lúc khớp.
	Event     alertcontract.EventID // Sự kiện đã khớp.
	Agent     uuid.UUID             // Bản cài gửi sự kiện.
	Entity    string                // Thực thể dùng để gộp.
	EventTime time.Time             // Giờ phát sinh trên Máy.
	MatchedAt time.Time             // Giờ luật khớp (đồng hồ PostgreSQL).
}

// previewMatchesSQL đọc kết quả của một sổ khớp, mới khớp trước; cùng một lát thì sự
// kiện mới hơn trước. $1: luật, $2: sổ, $3: được xem mọi nhóm, $4: các nhóm được xem,
// $5: số dòng nhiều nhất. $4 NULL (không nhóm nào) thì phép so cho NULL, tức không
// dòng nào.
const previewMatchesSQL = `
SELECT rule_id, rule_version, event_id, agent_id, entity, event_time, matched_at
FROM rule_match
WHERE rule_id = $1 AND scope = $2 AND ($3 OR group_id = ANY($4::uuid[]))
ORDER BY matched_at DESC, event_time DESC, event_id
LIMIT $5`

// PreviewMatches trả nhiều nhất limit kết quả của lượt chạy thử scan, chỉ gồm sự kiện
// thuộc phạm vi nhóm viewer. Lượt thử đã quá hạn dọn thì danh sách rỗng.
//
// Trả ErrScanNotFound khi không có lượt chạy thử đó, hoặc lỗi của PostgreSQL.
func (l *Ledger) PreviewMatches(ctx context.Context, scan uuid.UUID, viewer eventread.Scope, limit int) ([]Match, error) {
	var rule uuid.UUID
	err := l.db.QueryRowContext(ctx, `SELECT rule_id FROM scan_task WHERE task_id = $1 AND kind = 'preview'`, scan).Scan(&rule)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, ErrScanNotFound
	case err != nil:
		return nil, fmt.Errorf("đọc lượt chạy thử: %w", err)
	}
	var groups []string // nil: không nhóm nào.
	for _, g := range viewer.Groups {
		groups = append(groups, g.String())
	}
	var out []Match
	if err := each(ctx, l.db, func(rows *sql.Rows) error {
		var (
			m     Match
			event []byte
		)
		if err := rows.Scan(&m.Rule, &m.Version, &event, &m.Agent, &m.Entity, &m.EventTime, &m.MatchedAt); err != nil {
			return err
		}
		copy(m.Event[:], event) // Ràng buộc của bảng bảo đảm đúng 32 byte.
		out = append(out, m)
		return nil
	}, previewMatchesSQL, rule, previewScope(scan), viewer.All, groups, limit); err != nil {
		return nil, fmt.Errorf("đọc kết quả của lượt chạy thử: %w", err)
	}
	return out, nil
}
