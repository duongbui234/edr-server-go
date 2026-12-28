package ledger

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// Lane là một loại việc, mỗi loại có goroutine riêng để việc nặng của loại này
// không làm trễ loại kia (LLD 06.16 mục 6.1).
type Lane uint8

// Các làn việc.
const (
	Filters  Lane = iota // Luật lọc đang chạy. Các luật cùng mốc đi chung một lô.
	Counts               // Luật đếm đang chạy, mỗi lần một luật.
	Backfill             // Quét bù một khoảng trống phát hiện, mỗi lần một khoảng.
	Previews             // Chạy thử trên dữ liệu cũ, mỗi lần một lượt thử.
	// Indicators là luật "Đối chiếu IoC" đang chạy (LLD 06.17 mục 5.1). Làn riêng để
	// 50.000 IoC không làm chậm luật của SOC, và ngược lại.
	Indicators
)

// Rule là một luật trong lô, với nội dung của phiên bản lúc nhận việc. Phần không
// xuất ra là những gì Commit cần để ghi kết quả.
type Rule struct {
	ID           uuid.UUID     // Luật. Giữ nguyên qua mọi phiên bản.
	Version      int           // Phiên bản đã nhận, ghi vào sổ khớp.
	Language     string        // Ngôn ngữ của Query: pipe hoặc sql.
	Query        string        // Văn bản người dùng gõ. Bên gọi dịch lại mỗi lần chạy.
	Window       time.Duration // Cửa sổ đếm. 0: luật lọc.
	EntityFields []string      // Trường tạo nên thực thể. Rỗng: bản cài gửi sự kiện.

	task      uuid.UUID     // Dòng scan_task của việc này.
	changeSeq int64         // rule.change_seq lúc nhận. Khác lúc ghi nghĩa là luật vừa bị sửa hoặc đổi chế độ.
	mode      string        // Chế độ của luật lúc nhận.
	scope     string        // Sổ khớp mà lượt này ghi vào: chế độ của luật, hoặc preview:<task_id> khi chạy thử.
	perEvent  bool          // Mỗi sự kiện một cảnh báo (group_by = 'event').
	severity  int           // Mức độ của luật. 0: lấy từ sự kiện.
	groupLen  time.Duration // Độ dài cửa sổ gộp.
}

// alerting cho biết lượt này sinh cảnh báo: luật đang Bật và đây không phải lượt chạy
// thử trên dữ liệu cũ. Chế độ Chạy thử và lượt chạy thử chỉ ghi sổ khớp.
func (r Rule) alerting() bool { return r.scope == "alert" }

// Lot là một lô việc đang được giữ. Mọi luật trong lô có cùng mốc nên đọc chung
// một lát. Lô hết giá trị sau Commit, Fail hoặc Rewind.
type Lot struct {
	Rules []Rule // Theo rule_id. Thứ tự này là số thứ tự chương trình trong eventread.Result.

	claim     uuid.UUID       // Thẻ của lần nhận việc. Bản khác nhận lại thì thẻ đổi, và lô này không ghi được nữa.
	from      time.Time       // Mốc: mọi dòng ghi kho trước giờ này đã được xét.
	top       time.Time       // Mốc cao nhất của mọi luật lúc nhận việc, để thấy đồng hồ kho lùi (mục 4.1).
	length    time.Duration   // Độ dài lát nhiều nhất.
	since     time.Time       // Mốc lúc phiên bản hiện tại bắt đầu chạy, hoặc đầu khoảng chạy thử, cho luật đếm.
	gap       bool            // true: quét bù một khoảng trống.
	preview   bool            // true: chạy thử trên dữ liệu cũ.
	reason    string          // Lý do của khoảng trống.
	to        time.Time       // Cuối khoảng trống.
	only      eventread.Holds // Khác rỗng: khoảng trống chỉ gồm phần vừa gỡ chặn.
	contextTo time.Time       // Cận ngữ cảnh của khoảng trống đó.
	narrowed  bool            // Read đặt: lát 1 giây vẫn quá nặng nên phải đọc gọn. Commit ghi lát của việc về 1 giây, để luật đi một mình.
	// expiredBefore do Slice đặt: sự kiện ghi kho trước giờ này có thể đã bị kho xoá vì
	// quá hạn lưu của luồng giữ ngắn nhất, nên Commit ghi phần đó là đã mất (mục 7).
	// Zero: chưa gọi Slice, hoặc kho không cho biết thời hạn.
	expiredBefore time.Time
	// iocs do Indicators đặt: danh sách đã dùng để đọc lát của luật "Đối chiếu IoC", để
	// Commit lấy mức độ và tên danh sách. nil với luật khác.
	iocs *iocSet
}

// claimedColumns là các cột Claim cần, giống nhau ở mọi câu nhận việc. t là việc, r là
// luật, v là phiên bản sẽ chạy: phiên bản đang chạy của luật, riêng lượt chạy thử là
// phiên bản được thử.
const claimedColumns = `
RETURNING t.task_id, r.rule_id, r.change_seq, r.mode, v.version, v.language, v.query, v.window_seconds,
  v.group_by, to_json(v.entity_fields), coalesce(v.severity_id, 0), v.group_seconds,
  t.scan_from, t.slice_seconds, coalesce(t.version_since, t.range_from, t.scan_from), coalesce(t.reason, ''), coalesce(t.scan_to, t.scan_from), t.only_ranges, coalesce(t.context_to, t.scan_from),
  -- Mốc cao nhất của mọi luật, kể cả luật tạm dừng hay đang bị giữ: không lượt nào đọc chúng, nên lượt
  -- này so mốc an toàn thay. Câu con không phụ thuộc dòng ngoài nên PostgreSQL chỉ chạy một lần.
  coalesce((SELECT max(m.scan_from) FROM scan_task m WHERE m.kind = 'live'), t.scan_from)`

// claimLiveSQL nhận một lô luật đang chạy. $1: số luật nhiều nhất, $2: thẻ mới,
// $3: số giây giữ việc, $4: true cho luật đếm, $5: số giây chờ lâu nhất sau một lần lỗi
// (maxRuleBackoff), $6: true cho luật đối chiếu IoC.
const claimLiveSQL = `
-- lead: việc đến hạn sớm nhất của làn mà chưa bản nào giữ. SKIP LOCKED bỏ qua dòng bản khác đang nhận.
-- "Chưa đến hạn" chỉ đúng khi next_run_at nằm trong khoảng chờ hợp lệ. Xa hơn thế nghĩa là đồng hồ
-- PostgreSQL vừa bị chỉnh lùi; coi như đến hạn, nếu không mọi luật đứng yên. Hạn giữ việc cũng vậy.
WITH lead AS (
  SELECT t.task_id, t.scan_from, t.failures, t.slice_seconds, v.window_seconds
  FROM scan_task t JOIN rule r USING (rule_id) JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version
  WHERE t.kind = 'live' AND t.state = 'active' AND r.deleted_at IS NULL AND (v.window_seconds > 0) = $4
    AND (v.language = 'ioc') = $6 -- Luật IoC có làn riêng, không đi chung lô với luật của SOC.
    AND NOT t.next_run_at BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => greatest(v.every_seconds, $5))
    AND (t.claimed_until IS NULL OR NOT t.claimed_until BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => $3))
  ORDER BY t.next_run_at, t.task_id LIMIT 1 FOR UPDATE OF t SKIP LOCKED
),
-- lot: chính việc đó, cộng mọi luật lọc khác đến hạn và có cùng mốc. Luật đếm, luật đang lỗi và luật đang ở lát
-- 1 giây (quá nặng tới mức phải chia nhỏ hết cỡ) luôn đi một mình: chung lô thì nó kéo cả lô quá nặng theo.
lot AS (
  SELECT t.task_id
  FROM scan_task t JOIN rule r USING (rule_id) JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version JOIN lead ON true
  WHERE t.task_id = lead.task_id OR (lead.window_seconds = 0 AND v.window_seconds = 0 AND lead.failures = 0 AND t.failures = 0
    AND t.scan_from = lead.scan_from AND t.kind = 'live' AND t.state = 'active' AND r.deleted_at IS NULL
    AND lead.slice_seconds > 1 AND t.slice_seconds > 1 AND (v.language = 'ioc') = $6
    AND NOT t.next_run_at BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => greatest(v.every_seconds, $5))
    AND (t.claimed_until IS NULL OR NOT t.claimed_until BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => $3)))
  ORDER BY t.task_id LIMIT $1 FOR UPDATE OF t SKIP LOCKED
)
-- Đóng thẻ mới lên cả lô. change_seq và mode trả về để lúc ghi biết luật có bị sửa giữa chừng không.
UPDATE scan_task t SET claim_id = $2, claimed_until = clock_timestamp() + make_interval(secs => $3)
FROM lot, rule r, rule_version v
WHERE t.task_id = lot.task_id AND r.rule_id = t.rule_id AND v.rule_id = r.rule_id AND v.version = r.version` + claimedColumns

// claimGapSQL nhận một khoảng trống. Khoảng trống của luật đang tạm dừng nằm chờ
// tới khi luật chạy lại; khoảng sinh ra lúc luật đang Bật (alert_only) thì chờ tới khi
// luật đang Bật (06.16 mục 7). $1: thẻ mới, $2: số giây giữ việc, $3: số giây chờ lâu nhất sau
// một lần lỗi (maxGapBackoff); giờ hẹn xa hơn thế là đồng hồ PostgreSQL vừa lùi.
//
// Việc đối chiếu lùi của IoC chạy lần lượt: chỉ việc cũ nhất còn chạy được (không lỗi) của luật IoC được nhận (06.17
// mục 22). Nhờ vậy các việc lùi không chiếm hết goroutine quét bù, khoảng trống của luật khác vẫn chạy. Việc đang lỗi bị
// bỏ qua để nó không chặn mọi việc sau.
const claimGapSQL = `
UPDATE scan_task t SET claim_id = $1, claimed_until = clock_timestamp() + make_interval(secs => $2)
FROM rule r, rule_version v
WHERE r.rule_id = t.rule_id AND v.rule_id = r.rule_id AND v.version = r.version AND t.task_id = (
  SELECT g.task_id FROM scan_task g JOIN rule q USING (rule_id)
  WHERE g.kind = 'gap' AND g.state = 'active' AND q.deleted_at IS NULL AND q.mode IN ('trial', 'alert')
    AND (NOT g.alert_only OR q.mode = 'alert')
    AND (g.reason IS DISTINCT FROM 'ioc' OR NOT EXISTS (
      SELECT 1 FROM scan_task AS o
      WHERE o.rule_id = g.rule_id AND o.kind = 'gap' AND o.reason = 'ioc' AND o.state = 'active' AND o.failures = 0
        AND (NOT o.alert_only OR q.mode = 'alert')
        AND (o.created_at, o.task_id) < (g.created_at, g.task_id)))
    AND NOT g.next_run_at BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => $3)
    AND (g.claimed_until IS NULL OR NOT g.claimed_until BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => $2))
  ORDER BY g.next_run_at, g.task_id LIMIT 1 FOR UPDATE OF g SKIP LOCKED)` + claimedColumns

// claimPreviewSQL nhận một lượt chạy thử, ở luật chế độ nào cũng được: người dùng
// thường thử đúng lúc luật còn Nháp. Nội dung lấy theo phiên bản được thử, không theo
// phiên bản đang chạy. $1: thẻ mới, $2: số giây giữ việc, $3: số giây chờ lâu nhất sau một
// lần lỗi (maxRuleBackoff); giờ hẹn xa hơn thế là đồng hồ PostgreSQL vừa lùi.
const claimPreviewSQL = `
UPDATE scan_task t SET claim_id = $1, claimed_until = clock_timestamp() + make_interval(secs => $2)
FROM rule r, rule_version v
WHERE r.rule_id = t.rule_id AND v.rule_id = r.rule_id AND v.version = t.rule_version AND t.task_id = (
  SELECT p.task_id FROM scan_task p JOIN rule q USING (rule_id)
  WHERE p.kind = 'preview' AND p.state = 'active' AND q.deleted_at IS NULL
    AND NOT p.next_run_at BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => $3)
    AND (p.claimed_until IS NULL OR NOT p.claimed_until BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => $2))
  ORDER BY p.next_run_at, p.task_id LIMIT 1 FOR UPDATE OF p SKIP LOCKED)` + claimedColumns

// Claim nhận một lô việc đến hạn của làn và giữ nó 2 phút (LLD 06.16 mục 6.1).
// Mọi giờ dùng để so hạn lấy từ PostgreSQL, nên nhiều bản Detection engine lệch
// đồng hồ vẫn thấy cùng một lịch.
//
// Tham số:
//   - ctx:  huỷ thì không nhận việc nào.
//   - lane: làn của goroutine đang gọi.
//
// Trả nil, nil khi không có việc. Lỗi chỉ là lỗi hạ tầng, hoặc phạm vi chặn đã
// lưu của một khoảng trống bị hỏng.
func (l *Ledger) Claim(ctx context.Context, lane Lane) (*Lot, error) {
	lot := &Lot{
		claim:   uuid.New(),       // Mã của bản giữ: Commit và Fail chỉ ghi khi việc còn mang đúng mã này.
		gap:     lane == Backfill, // Lô của khoảng trống: chỉ đọc đoạn của nó, không dời mốc của luật.
		preview: lane == Previews, // Lô chạy thử: ghi vào phạm vi riêng, không tạo cảnh báo.
		length:  l.opts.MaxSlice,  // Trần độ dài lát của luật đang chạy; đổi bên dưới khi đọc dữ liệu cũ.
	}
	query, args := claimLiveSQL, []any{lotSize, lot.claim, holdFor.Seconds(), lane == Counts, int(maxRuleBackoff / time.Second), lane == Indicators}
	switch lane {
	case Backfill:
		query, args = claimGapSQL, []any{lot.claim, holdFor.Seconds(), maxGapBackoff.Seconds()}
	case Previews:
		query, args = claimPreviewSQL, []any{lot.claim, holdFor.Seconds(), maxRuleBackoff.Seconds()}
	}
	if lot.bounded() {
		lot.length = maxBackfillSlice // Đọc dữ liệu cũ: lát dài hơn lát của luật đang chạy.
	}
	if err := each(ctx, l.db, lot.scan, query, args...); err != nil {
		return nil, fmt.Errorf("nhận việc: %w", err)
	}
	if len(lot.Rules) == 0 {
		return nil, nil
	}
	// PostgreSQL không hứa thứ tự của RETURNING. Sắp lại để cùng một lô luôn cho
	// cùng câu truy vấn kho, dễ đối chiếu khi đọc nhật ký.
	slices.SortFunc(lot.Rules, func(a, b Rule) int { return bytes.Compare(a.ID[:], b.ID[:]) })
	return lot, nil
}

// scan đọc một dòng của claimedColumns, thêm luật vào lô và cập nhật phần chung.
// Các luật trong lô có cùng mốc, nên phần chung lấy từ dòng nào cũng như nhau;
// riêng độ dài lát lấy số nhỏ nhất, để luật dễ quá nặng không kéo cả lô lỗi.
func (l *Lot) scan(rows *sql.Rows) error {
	var (
		r                       Rule
		window, groupLen, slice int64 // Giây.
		groupBy                 string
		fields, only            []byte // JSON. only là nil khi cột NULL.
	)
	if err := rows.Scan(&r.task, &r.ID, &r.changeSeq, &r.mode, &r.Version, &r.Language, &r.Query, &window,
		&groupBy, &fields, &r.severity, &groupLen,
		&l.from, &slice, &l.since, &l.reason, &l.to, &only, &l.contextTo, &l.top); err != nil {
		return err
	}
	if err := json.Unmarshal(fields, &r.EntityFields); err != nil {
		return fmt.Errorf("đọc trường thực thể của luật %s: %w", r.ID, err)
	}
	if only != nil {
		if err := json.Unmarshal(only, &l.only); err != nil {
			return fmt.Errorf("khoảng trống %s: %w", r.task, err)
		}
	}
	r.scope = r.mode
	if l.preview {
		r.scope = previewScope(r.task) // Sổ riêng, không lẫn với kết quả của luật đang chạy.
	}
	r.Window, r.groupLen = time.Duration(window)*time.Second, time.Duration(groupLen)*time.Second
	r.perEvent = groupBy == "event"
	l.length = min(l.length, time.Duration(slice)*time.Second)
	l.Rules = append(l.Rules, r)
	return nil
}

// Slice trả lát kế tiếp của lô (LLD 06.16 mục 4.2). Lát rỗng nghĩa là chưa có gì
// để đọc; bên gọi bỏ qua việc đọc kho nhưng vẫn gọi Commit để trả việc.
//
// Tham số h là mốc an toàn, phải hỏi kho sau khi Claim trả lô này. Dùng mốc hỏi từ
// trước thì bản khác có thể đã dời mốc của luật qua nó, trông giống đồng hồ kho
// vừa lùi: mọi luật bị đưa về trước ít nhất một giờ và đọc lại vô ích.
//
// Trả ErrStoreClockBack khi đồng hồ kho đã lùi quá 1 giây so với mốc cao nhất của
// mọi luật lúc Claim, không chỉ mốc của lô: luật tạm dừng hoặc còn bị một tiến trình
// đã chết giữ không được ai đọc để tự thấy.
func (l *Lot) Slice(h eventread.Horizon) (eventread.Slice, error) {
	return l.cut(h, l.length)
}

// Read đọc lát s của lô bằng hàm read, và khi lát quá nặng tới mức không chia nhỏ
// được nữa thì đọc gọn ngay trong lần giữ việc này (LLD 06.16 mục 4.2 và 6.1): tối
// đa hai câu, một câu thường và một câu đọc gọn. Đây là bước đọc kho của một lượt,
// giữa Slice và Commit.
//
// Tham số:
//   - h:    mốc an toàn đã dùng cho Slice; lát đọc gọn cắt theo đúng mốc đó.
//   - s:    lát từ Slice. Lát rỗng thì không gọi read.
//   - read: đọc kho một lát bằng mọi luật của lô. Lát đọc gọn có Compact = true.
//
// Trả lát đã đọc lần cuối, để đưa vào Commit hoặc Fail cùng kết quả và lỗi của lần
// đọc đó. Lỗi là lỗi của read, hoặc của việc cắt lát đọc gọn.
func (l *Lot) Read(h eventread.Horizon, s eventread.Slice, read func(eventread.Slice) (eventread.Result, error)) (eventread.Slice, eventread.Result, error) {
	if s.Empty() {
		return s, eventread.Result{}, nil // Chưa có gì để đọc: không hỏi kho.
	}
	res, err := read(s)
	// Chỉ đọc gọn khi không còn cách nào khác, vì nó bỏ bớt kết quả. Lát còn dài hơn 1
	// giây thì chia đôi (Commit, Fail). Lô nhiều luật thì chưa biết kho nghẹn vì luật
	// nào: từng luật chạy riêng trước (mục 6.3). Luật đếm, quét bù và chạy thử vốn
	// luôn đi một mình.
	if !heavy(res, err) || len(l.Rules) > 1 || s.To.Sub(s.From) > minSlice {
		return s, res, err
	}
	compact, cutErr := l.cut(h, compactSlice)
	if cutErr != nil {
		return s, eventread.Result{}, cutErr
	}
	compact.Compact = true // Kho chỉ lấy một phần mỗi thực thể, nên không hết bộ nhớ.
	l.narrowed = true      // Lát tự nhiên có thể đã ngắn hơn 1 giây mà slice_seconds còn lớn; ghi lại để luật đi một mình.
	res, err = read(compact)
	return compact, res, err
}

// heavy cho biết lần đọc vừa rồi quá nặng theo mục 4.2: kho không đọc nổi (quá thời
// gian, bộ nhớ hay cỡ phản hồi), hoặc có luật khớp quá trần của một lát.
func heavy(res eventread.Result, err error) bool {
	if err != nil {
		return errors.Is(err, eventread.ErrTooHeavy) // Lỗi khác: đọc gọn cũng không chữa được.
	}
	return len(res.TooMany) > 0
}

// cut cắt lát dài nhiều nhất length từ mốc của lô. Kết quả và lỗi như Slice.
func (l *Lot) cut(h eventread.Horizon, length time.Duration) (eventread.Slice, error) {
	if h.ShortestRetention > 0 {
		// Cắt xuống giây chẵn: ranh giới lệch dưới một giây không đáng một dòng "đã mất".
		l.expiredBefore = h.StoreNow.Add(-h.ShortestRetention).Truncate(time.Second)
	}
	if l.bounded() {
		from := l.from
		// Khoảng "vừa gỡ chặn" tính từ lúc bật luật, có thể đã nhiều tháng. Phần cũ
		// hơn hạn lưu dài nhất không còn dòng nào, nên nhảy qua thay vì quét rỗng.
		if oldest := h.StoreNow.Add(-h.LongestRetention).Truncate(time.Second); l.reason == "released" && from.Before(oldest) {
			from = earlier(oldest, l.to)
		}
		// From, To: đoạn đọc; Since: mốc dưới của đoạn khớp; Only: phạm vi được đọc lại của khoảng trống.
		s := eventread.Slice{From: from, To: earlier(from.Add(length), l.to), Since: from, Only: l.only}
		if l.preview {
			s.Since = l.since // Đầu khoảng: câu đếm không trả lại cửa sổ đã trả ở lát trước của lượt thử.
		}
		s.Until = s.To
		if !l.only.Empty() {
			s.Until = l.contextTo // Cửa sổ của phần vừa gỡ có thể gồm dòng ghi kho sau cuối lát (mục 4.6).
		}
		return s, nil
	}
	// Mốc cao nhất được đọc trước khi hỏi h, nên mọi mốc trong đó lấy từ một mốc an toàn
	// cũ hơn h: đồng hồ chạy đúng thì không mốc nào vượt h.
	highest := l.from
	if l.top.After(highest) {
		highest = l.top
	}
	if h.Safe.Before(highest.Add(-clockBackMargin)) {
		return eventread.Slice{}, ErrStoreClockBack
	}
	// Cắt xuống giây chẵn để các luật bật lệch nhau có cùng mốc sau một lượt, nhờ
	// đó đi chung một câu truy vấn.
	to := earlier(l.from.Add(length), h.Safe).Truncate(time.Second)
	if to.Before(l.from) {
		to = l.from
	}
	return eventread.Slice{From: l.from, To: to, Until: to, Since: l.since}, nil
}

// bounded cho biết lô đọc một đoạn dữ liệu cũ có điểm cuối (quét bù, chạy thử), thay
// vì đi theo mốc an toàn như luật đang chạy.
func (l *Lot) bounded() bool { return l.gap || l.preview }

// earlier trả giờ sớm hơn trong hai giờ.
func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// full cho biết lát dài hết mức cho phép, nên phía sau có thể còn phần chưa đọc
// và việc phải chạy tiếp ngay thay vì chờ chu kỳ. So với cuối lát đã cắt xuống
// giây chẵn: mốc lẻ sau khi lùi đồng hồ làm lát đầu ngắn hơn mức cho phép vài
// phần giây, và luật chạy mỗi ngày một lần sẽ phải chờ thêm một ngày.
//
// Lát đọc gọn đo theo độ dài của đọc gọn, không theo lát 1 giây của lô. Đo theo 1
// giây thì luật đang bị dò đã đọc tới mốc an toàn vẫn chạy lại ngay, không ngừng, và
// chiếm goroutine của làn.
func (l *Lot) full(s eventread.Slice) bool {
	length := l.length
	if s.Compact {
		length = compactSlice
	}
	return !s.To.Before(l.from.Add(length).Truncate(time.Second))
}
