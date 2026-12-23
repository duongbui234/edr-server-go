package ledger

// Luật "Tình trạng phát hiện" (06.16 mục 3.4, 8.3): Detection engine tự tạo cảnh báo khi
// hệ thống đang không canh đủ. Luật này không quét kho, không có việc quét nào, và cảnh
// báo của nó không đi qua sổ khớp. Vì vậy nó không chạm trần nào và không tự sinh cảnh
// báo về chính nó.
//
// Cảnh báo vẫn đi qua alert_group và outbox như mọi cảnh báo khác. Khác ở cooldown: lần
// thấy sự cố trong vòng 1 giờ sau bản tin trước bị bỏ, không nằm chờ để gửi sau, nên sự
// cố hết thì không còn bản tin nào tới muộn.

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// HealthRuleID là ID cố định của luật "Tình trạng phát hiện". Cố định để mọi tiến trình
// và mọi lần khởi động dùng chung một luật.
var HealthRuleID = uuid.MustParse("d6582ac4-34d3-48de-a001-b429bc0fdf1b")

const (
	healthName        = "Tình trạng phát hiện" // Tên ở trang Luật.
	healthDescription = "Luật đi kèm server. Detection engine tự tạo cảnh báo khi việc phát hiện gặp sự cố: " +
		"luật bỏ qua dữ liệu, chưa phủ hết, chậm so với kho sự kiện, đồng hồ kho lùi, không lấy được phạm vi bị chặn, " +
		"hoặc dữ liệu hết hạn trước khi được quét."
	healthCooldown = time.Hour      // Khoảng cách tối thiểu giữa hai bản tin của một cảnh báo tình trạng (mục 8.3).
	healthGroup    = 24 * time.Hour // Cửa sổ gộp, bằng mặc định của luật.
	healthVersion  = 1              // Phiên bản duy nhất: nội dung nằm trong mã, người dùng không sửa được.
	healthRisk     = 40             // Điểm rủi ro: đáng xem, nhưng đứng sau cảnh báo về tấn công.
)

// situation là một trong sáu tình huống của bảng ở mục 8.3.
type situation string

// Ba tình huống của một luật, rồi ba tình huống của cả hệ thống. Giá trị của ba tình
// huống hệ thống là thực thể của cảnh báo (trường edr.check).
const (
	ruleSkipped      situation = "skipped"   // Luật lỗi tới mức phải bỏ lát.
	ruleUncovered    situation = "uncovered" // Luật phải đọc gọn, hoặc chạm trần kết quả trong ngày.
	ruleExpired      situation = "expired"   // Có dữ liệu hết hạn trước khi được quét.
	marksLagging     situation = "horizon"   // Mốc của luật chậm hơn giờ kho.
	storeClockBack   situation = "clock"     // Đồng hồ kho bị chỉnh lùi.
	holdsUnavailable situation = "holds"     // Không lấy được phạm vi bị chặn.
)

// situationText là tiêu đề và mô tả của một tình huống. Cảnh báo về một luật thêm tên
// luật vào sau tiêu đề. perRule cho biết đối tượng gặp lỗi là luật hay cả hệ thống.
var situationText = map[situation]struct {
	title, description string
	perRule            bool
}{
	ruleSkipped: {"Luật lỗi, đã bỏ qua dữ liệu",
		"Luật lỗi 10 lần liên tiếp nên đoạn dữ liệu gây lỗi bị bỏ qua và ghi thành khoảng trống. " +
			"Mở luật để xem mã lỗi, sửa truy vấn nếu cần; khoảng trống tự được quét lại khi luật chạy được.", true},
	ruleUncovered: {"Luật chưa phủ hết",
		"Luật khớp quá nhiều: phải đọc gọn, hoặc đã chạm trần kết quả trong ngày, nên số đếm và bằng chứng không đủ. " +
			"Mở luật để thu hẹp truy vấn, rồi quyết có quét bù khoảng trống không.", true},
	ruleExpired: {"Dữ liệu hết hạn trước khi được quét",
		"Một đoạn dữ liệu quá hạn lưu khi luật chưa kịp xét, nên không tìm lại được. " +
			"Mở luật để xem đoạn đã mất và vì sao luật chậm hoặc đoạn đó chưa được quét bù.", true},
	marksLagging: {"Phát hiện đang chậm so với kho sự kiện",
		"Ít nhất một luật đang chạy chậm hơn giờ kho quá một chu kỳ cộng 60 giây, nên cảnh báo tới muộn. " +
			"Xem trang Luật để biết luật nào chậm hoặc đang lỗi, rồi kiểm tra kho sự kiện và Detection engine.", false},
	storeClockBack: {"Đồng hồ kho sự kiện bị chỉnh lùi",
		"Mốc của mọi luật đã được đưa về trước để đọc lại, không bỏ sót dữ liệu. " +
			"Kiểm tra việc đồng bộ giờ của máy chạy kho sự kiện.", false},
	holdsUnavailable: {"Phát hiện đang dừng: không lấy được phạm vi dữ liệu bị chặn",
		"Quá 5 phút Detection engine không hỏi được Agent Management, nên không luật nào đọc kho. " +
			"Kiểm tra Agent Management và kết nối mTLS tới nó.", false},
}

// problem là một lần thấy sự cố.
type problem struct {
	what situation
	rule uuid.UUID // Luật gặp sự cố. Zero với tình huống của cả hệ thống.
}

// lagSlack là phần chậm được phép ngoài một chu kỳ của luật trước khi coi là chậm (mục 8.3).
const lagSlack = time.Minute

// lagSQL hỏi có luật đang chạy nào chậm quá một chu kỳ cộng lagSlack. $1: giờ hiện tại
// của kho; $2: lagSlack tính bằng giây. Cả scan_from lẫn $1 đều theo đồng hồ của kho nên
// không cần dung sai giữa hai máy. Luật tạm dừng có việc 'stopped' nên không tính.
const lagSQL = `
SELECT EXISTS (
  SELECT 1 FROM scan_task t
  JOIN rule r ON r.rule_id = t.rule_id
  JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version
  WHERE t.kind = 'live' AND t.state = 'active' AND r.deleted_at IS NULL
    AND t.scan_from < $1::timestamptz - make_interval(secs => v.every_seconds + $2))`

// MayLag cho biết mốc của lô đã cũ hơn giờ kho storeNow quá lagSlack, tức đáng hỏi
// ReportLag trước khi lượt này đọc bù và dời mốc. Lô quét bù và chạy thử đọc dữ liệu cũ
// theo yêu cầu, nên không tính.
func (lot *Lot) MayLag(storeNow time.Time) bool {
	return !lot.bounded() && storeNow.Sub(lot.from) > lagSlack
}

// ReportLag báo cảnh báo tình trạng khi có luật đang chạy chậm hơn giờ kho quá một chu
// kỳ cộng 60 giây (mục 8.3). h là câu trả lời của Store.Horizon vừa hỏi.
//
// Trả lỗi của PostgreSQL.
func (l *Ledger) ReportLag(ctx context.Context, h eventread.Horizon) error {
	var behind bool
	if err := l.db.QueryRowContext(ctx, lagSQL, h.StoreNow, int64(lagSlack/time.Second)).Scan(&behind); err != nil {
		return fmt.Errorf("đọc độ chậm của các mốc: %w", err)
	}
	if !behind {
		return nil
	}
	return l.report(ctx, problem{what: marksLagging})
}

// WatchMarks là một nhịp của vòng canh mốc, chạy cả khi không có lượt quét nào: đưa mốc
// về trước nếu đồng hồ kho đã lùi (RewindIfBehind), rồi báo nếu có luật đang chậm.
//
// Trả như RewindIfBehind; lỗi còn có thể của ReportLag.
func (l *Ledger) WatchMarks(ctx context.Context, horizon func(context.Context) (eventread.Horizon, error)) (time.Time, bool, error) {
	var read eventread.Horizon // Câu trả lời của kho, dùng lại cho phép xét độ chậm.
	safe, rewound, err := l.RewindIfBehind(ctx, func(ctx context.Context) (eventread.Horizon, error) {
		h, err := horizon(ctx)
		read = h
		return h, err
	})
	// Vừa đưa mốc về trước thì mốc nào cũng "chậm" do chính việc đó; nhịp sau mới xét.
	// Chưa có luật nào thì kho chưa được hỏi.
	if err != nil || rewound || read.StoreNow.IsZero() {
		return safe, rewound, err
	}
	return safe, rewound, l.ReportLag(ctx, read)
}

// ReportHoldsDown báo cảnh báo tình trạng khi đã quá 5 phút không lấy được phạm vi bị
// chặn. Bên gọi đo 5 phút; gọi lại trong vòng 1 giờ không thêm bản tin.
//
// Trả lỗi của PostgreSQL.
func (l *Ledger) ReportHoldsDown(ctx context.Context) error {
	return l.report(ctx, problem{what: holdsUnavailable})
}

// report ghi cảnh báo cho một sự cố trong giao dịch riêng. Trả lỗi của PostgreSQL hoặc
// lỗi mã hoá bản tin.
func (l *Ledger) report(ctx context.Context, p problem) error {
	if err := l.inTx(ctx, func(tx *sql.Tx) error { return l.reportHealth(ctx, tx, []problem{p}) }); err != nil {
		return fmt.Errorf("báo tình trạng phát hiện %s: %w", p.what, err)
	}
	return nil
}

// EnsureHealthRule tạo luật "Tình trạng phát hiện" nếu chưa có. Dịch vụ gọi nó lúc khởi
// động; chạy lại bao nhiêu lần cũng được. Luật luôn ở chế độ Bật cảnh báo, không có
// truy vấn (language = 'none') nên không có việc quét, và không đổi được chế độ.
//
// Tham số rec ghi bằng chứng tạo luật trong cùng giao dịch.
//
// Trả true khi vừa tạo. Lỗi của PostgreSQL hoặc của kiểm toán thì không có gì được ghi;
// khi đó dịch vụ không nên chạy tiếp, vì mọi cảnh báo tình trạng sẽ bị bỏ.
func (l *Ledger) EnsureHealthRule(ctx context.Context, rec *audit.Recorder) (bool, error) {
	created := false
	err := l.inTx(ctx, func(tx *sql.Tx) error {
		// Nguồn 'system' làm server từ chối sửa; language 'none' làm server từ chối đổi chế độ.
		result, err := tx.ExecContext(ctx, `INSERT INTO rule (rule_id, source, name, mode, version)
			VALUES ($1, 'system', $2, 'alert', $3) ON CONFLICT (rule_id) DO NOTHING`, HealthRuleID, healthName, healthVersion)
		if err != nil {
			return fmt.Errorf("tạo luật: %w", err)
		}
		n, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("đếm luật vừa tạo: %w", err)
		}
		if n == 0 {
			return nil // Đã có từ lần khởi động trước.
		}
		// every_seconds, window_seconds và group_by không dùng tới vì không có việc quét; chúng
		// chỉ để thoả ràng buộc của bảng.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO rule_version (rule_id, version, language, query, every_seconds, window_seconds, group_by, group_seconds,
			  cooldown_seconds, severity_id, risk_score, description, created_by)
			VALUES ($1, $2, 'none', '', 1, 0, 'entity', $3, $4, $5, $6, $7, 'system')`,
			HealthRuleID, healthVersion, int64(healthGroup/time.Second), int64(healthCooldown/time.Second),
			alertcontract.SeverityMedium, healthRisk, healthDescription); err != nil {
			return fmt.Errorf("tạo phiên bản luật: %w", err)
		}
		created = true
		return rec.Write(ctx, tx, audit.Event{
			EventType:  "rule_change",         // Loại bằng chứng, để lọc mọi thay đổi luật.
			ActorType:  "system",              // Không người dùng nào tạo luật này.
			ActorID:    "detection-engine",    // Dịch vụ đã tạo luật.
			Action:     "rule.seed",           // Luật do server tự tạo, như luật mẫu.
			ObjectType: "rule",                // Đối tượng bị tác động là một luật.
			ObjectID:   HealthRuleID.String(), // Luật nào; thiếu thì bằng chứng không nối được với luật.
			Outcome:    "success",             // Lỗi thì cả giao dịch huỷ, nên chỉ ghi được lần thành công.
			RequestID:  uuid.New(),            // Lúc khởi động không có yêu cầu từ ngoài, nên tự sinh một ID cho lần ghi.
		})
	})
	if err != nil {
		return false, fmt.Errorf("tạo luật Tình trạng phát hiện: %w", err)
	}
	return created, nil
}

// reportHealth ghi cảnh báo cho các sự cố found vào alert_group và outbox, trong tx. Gọi
// sau mọi phép ghi khác của giao dịch: các dòng cảnh báo tình trạng luôn được khoá sau
// cùng và theo alert_id tăng dần, nên hai giao dịch không khoá chéo nhau.
//
// Sự cố đã báo trong vòng healthCooldown thì bỏ. Chưa có luật "Tình trạng phát hiện" (chỉ
// xảy ra trong test dựng sổ khớp mà không dựng dịch vụ) thì không báo gì.
//
// Trả lỗi của PostgreSQL, hoặc lỗi mã hoá bản tin (lỗi lập trình). Giao dịch phải huỷ.
func (l *Ledger) reportHealth(ctx context.Context, tx *sql.Tx, found []problem) error {
	if len(found) == 0 {
		return nil
	}
	var now time.Time // Giờ PostgreSQL, cho cửa sổ gộp và giờ của bản tin.
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return fmt.Errorf("đọc giờ cho cảnh báo tình trạng: %w", err)
	}
	window := alertcontract.WindowStart(now, l.opts.GroupStart, healthGroup)

	type report struct {
		problem
		id     alertcontract.AlertID
		entity string // Đối tượng gặp lỗi: ID luật, hoặc tên phép kiểm.
		field  string // Trường thực thể ghi trong bản tin (mục 8.1).
	}
	reports := make([]report, len(found))
	for i, p := range found {
		r := report{problem: p, entity: string(p.what), field: "edr.check"}
		key := r.entity
		if situationText[p.what].perRule {
			r.entity, r.field = p.rule.String(), "edr.rule_id"
			// Mỗi tình huống của một luật là một cảnh báo riêng, để tiêu đề nói đúng việc gì.
			key = string(p.what) + "\n" + r.entity
		}
		r.id = alertcontract.NewAlertID(HealthRuleID, window, key)
		reports[i] = r
	}
	byID := func(a, b report) int { return bytes.Compare(a.id[:], b.id[:]) }
	slices.SortFunc(reports, byID)
	reports = slices.CompactFunc(reports, func(a, b report) bool { return a.id == b.id })

	for _, r := range reports {
		text := situationText[r.what]
		title := text.title
		if text.perRule {
			var name string
			err := tx.QueryRowContext(ctx, `SELECT name FROM rule WHERE rule_id = $1 AND deleted_at IS NULL`, r.rule).Scan(&name)
			if errors.Is(err, sql.ErrNoRows) {
				continue // Luật đã xoá không còn canh gì, nên không có gì để báo.
			}
			if err != nil {
				return fmt.Errorf("đọc tên luật %s: %w", r.rule, err)
			}
			title += ": " + name
		}
		due, update, err := claimHealthReport(ctx, tx, r.id, r.entity, window)
		if err != nil {
			return err
		}
		if !due {
			continue
		}
		occurrence := uuid.New()
		payload, err := alertcontract.Encode(alertcontract.Message{
			OccurrenceID: occurrence,                   // ID của bản tin; Alert Management bỏ bản tin đã thấy.
			AlertID:      r.id,                         // Cảnh báo được cập nhật.
			Update:       update,                       // false: bản tin đầu của cảnh báo.
			Source:       alertcontract.SourceSystem,   // EDR Server báo về chính nó.
			RuleID:       HealthRuleID,                 // Luật "Tình trạng phát hiện".
			RuleVersion:  healthVersion,                // Phiên bản duy nhất.
			Title:        title,                        // Nói việc gì, và luật nào nếu có.
			Description:  text.description,             // Người xử lý xem gì tiếp.
			Severity:     alertcontract.SeverityMedium, // Mức Trung bình (mục 3.4).
			RiskScore:    healthRisk,                   // Thứ tự ưu tiên giữa các cảnh báo.
			EntityFields: []string{r.field},            // Bắt buộc: không có thì bản tin bị từ chối.
			EntityValue:  r.entity,                     // Đối tượng gặp lỗi; console dùng nó để mở luật.
			Count:        1,                            // Một lần thấy sự cố.
			FirstSeen:    now,                          // Giờ thấy sự cố.
			LastSeen:     now,                          // Một lần thấy nên bằng giờ đầu.
			CreatedAt:    now,                          // Giờ tạo bản tin.
		})
		if err != nil {
			return fmt.Errorf("cảnh báo tình trạng %s: %w", r.what, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO alert_outbox (occurrence_id, alert_id, payload) VALUES ($1, $2, $3)`,
			occurrence, r.id[:], payload); err != nil {
			return fmt.Errorf("ghi outbox cảnh báo tình trạng: %w", err)
		}
	}
	return nil
}

// claimHealthReport giành quyền gửi một bản tin cho cảnh báo tình trạng id: mở dòng
// alert_group nếu chưa có, hoặc dời last_sent_at khi bản tin trước đã cách đủ
// healthCooldown. last_sent_at xa hơn hiện tại là đồng hồ PostgreSQL vừa lùi, cũng gửi.
// Hai giao dịch cùng giành thì giao dịch sau chờ rồi thấy giờ gửi mới.
//
// Tham số:
//   - entity: đối tượng gặp lỗi, lưu ở cột entity.
//   - window: đầu cửa sổ gộp đã dùng để tính id.
//
// Trả due = true khi bên gọi phải ghi bản tin, update = true khi cảnh báo đã từng gửi.
// Lỗi chỉ là lỗi của PostgreSQL.
func claimHealthReport(ctx context.Context, tx *sql.Tx, id alertcontract.AlertID, entity string, window time.Time) (due, update bool, err error) {
	var sent time.Time
	// SELECT từ rule: chưa có luật thì không chèn gì, thay vì lỗi khoá ngoại.
	err = tx.QueryRowContext(ctx, `
		INSERT INTO alert_group (alert_id, rule_id, rule_version, entity, window_start, last_sent_at)
		SELECT $1, rule_id, version, $3, $4, clock_timestamp() FROM rule WHERE rule_id = $2 AND deleted_at IS NULL
		ON CONFLICT (alert_id) DO NOTHING RETURNING last_sent_at`, id[:], HealthRuleID, entity, window).Scan(&sent)
	if err == nil {
		return true, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, false, fmt.Errorf("mở cảnh báo tình trạng: %w", err)
	}
	err = tx.QueryRowContext(ctx, `
		UPDATE alert_group SET last_sent_at = clock_timestamp()
		WHERE alert_id = $1 AND NOT last_sent_at BETWEEN clock_timestamp() - make_interval(secs => $2) AND clock_timestamp()
		RETURNING last_sent_at`, id[:], healthCooldown.Seconds()).Scan(&sent)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil // Còn trong cooldown, hoặc chưa có luật.
	}
	if err != nil {
		return false, false, fmt.Errorf("tính cooldown cảnh báo tình trạng: %w", err)
	}
	return true, true, nil
}
