package ledger

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// Lane là một loại việc, mỗi loại có goroutine riêng để việc nặng của loại này
// không làm trễ loại kia (LLD 06.16 mục 6.1).
type Lane uint8

// Ba làn việc.
const (
	Filters  Lane = iota // Luật lọc đang chạy. Các luật cùng mốc đi chung một lô.
	Counts               // Luật đếm đang chạy, mỗi lần một luật.
	Backfill             // Quét bù một khoảng trống phát hiện, mỗi lần một khoảng.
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
	mode      string        // trial hoặc alert, cũng là scope của sổ khớp.
	perEvent  bool          // Mỗi sự kiện một cảnh báo (group_by = 'event').
	severity  int           // Mức độ của luật. 0: lấy từ sự kiện.
	groupLen  time.Duration // Độ dài cửa sổ gộp.
}

// alerting cho biết luật đang Bật cảnh báo. Chạy thử chỉ ghi sổ khớp.
func (r Rule) alerting() bool { return r.mode == "alert" }

// Lot là một lô việc đang được giữ. Mọi luật trong lô có cùng mốc nên đọc chung
// một lát. Lô hết giá trị sau Commit, Fail hoặc Rewind.
type Lot struct {
	Rules []Rule // Theo rule_id. Thứ tự này là số thứ tự chương trình trong eventread.Result.

	claim     uuid.UUID       // Thẻ của lần nhận việc. Bản khác nhận lại thì thẻ đổi, và lô này không ghi được nữa.
	from      time.Time       // Mốc: mọi dòng ghi kho trước giờ này đã được xét.
	top       time.Time       // Mốc cao nhất của mọi luật lúc nhận việc, để thấy đồng hồ kho lùi (mục 4.1).
	length    time.Duration   // Độ dài lát nhiều nhất.
	since     time.Time       // Mốc lúc phiên bản hiện tại bắt đầu chạy, cho luật đếm.
	gap       bool            // true: quét bù một khoảng trống.
	reason    string          // Lý do của khoảng trống.
	to        time.Time       // Cuối khoảng trống.
	only      eventread.Holds // Khác rỗng: khoảng trống chỉ gồm phần vừa gỡ chặn.
	contextTo time.Time       // Cận ngữ cảnh của khoảng trống đó.
}

// claimedColumns là các cột Claim cần, giống nhau ở cả hai câu nhận việc. t là
// việc, r là luật, v là phiên bản đang chạy của luật.
const claimedColumns = `
RETURNING t.task_id, r.rule_id, r.change_seq, r.mode, v.version, v.language, v.query, v.window_seconds,
  v.group_by, to_json(v.entity_fields), coalesce(v.severity_id, 0), v.group_seconds,
  t.scan_from, t.slice_seconds, coalesce(t.version_since, t.scan_from), coalesce(t.reason, ''), coalesce(t.scan_to, t.scan_from), t.only_ranges, coalesce(t.context_to, t.scan_from),
  -- Mốc cao nhất của mọi luật, kể cả luật tạm dừng hay đang bị giữ: không lượt nào đọc chúng, nên lượt
  -- này so mốc an toàn thay. Câu con không phụ thuộc dòng ngoài nên PostgreSQL chỉ chạy một lần.
  coalesce((SELECT max(m.scan_from) FROM scan_task m WHERE m.kind = 'live'), t.scan_from)`

// claimLiveSQL nhận một lô luật đang chạy. $1: số luật nhiều nhất, $2: thẻ mới,
// $3: số giây giữ việc, $4: true cho luật đếm.
const claimLiveSQL = `
-- lead: việc đến hạn sớm nhất của làn mà chưa bản nào giữ. SKIP LOCKED bỏ qua dòng bản khác đang nhận.
-- "Chưa đến hạn" chỉ đúng khi next_run_at nằm trong khoảng chờ hợp lệ. Xa hơn thế nghĩa là đồng hồ
-- PostgreSQL vừa bị chỉnh lùi; coi như đến hạn, nếu không mọi luật đứng yên. Hạn giữ việc cũng vậy.
WITH lead AS (
  SELECT t.task_id, t.scan_from, t.failures, v.window_seconds
  FROM scan_task t JOIN rule r USING (rule_id) JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version
  WHERE t.kind = 'live' AND t.state = 'active' AND r.deleted_at IS NULL AND (v.window_seconds > 0) = $4
    AND NOT t.next_run_at BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => greatest(v.every_seconds, 300))
    AND (t.claimed_until IS NULL OR NOT t.claimed_until BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => $3))
  ORDER BY t.next_run_at, t.task_id LIMIT 1 FOR UPDATE OF t SKIP LOCKED
),
-- lot: chính việc đó, cộng mọi luật lọc khác đến hạn và có cùng mốc. Luật đếm và luật đang lỗi luôn đi một mình.
lot AS (
  SELECT t.task_id
  FROM scan_task t JOIN rule r USING (rule_id) JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version JOIN lead ON true
  WHERE t.task_id = lead.task_id OR (lead.window_seconds = 0 AND v.window_seconds = 0 AND lead.failures = 0 AND t.failures = 0
    AND t.scan_from = lead.scan_from AND t.kind = 'live' AND t.state = 'active' AND r.deleted_at IS NULL
    AND NOT t.next_run_at BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => greatest(v.every_seconds, 300))
    AND (t.claimed_until IS NULL OR NOT t.claimed_until BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => $3)))
  ORDER BY t.task_id LIMIT $1 FOR UPDATE OF t SKIP LOCKED
)
-- Đóng thẻ mới lên cả lô. change_seq và mode trả về để lúc ghi biết luật có bị sửa giữa chừng không.
UPDATE scan_task t SET claim_id = $2, claimed_until = clock_timestamp() + make_interval(secs => $3)
FROM lot, rule r, rule_version v
WHERE t.task_id = lot.task_id AND r.rule_id = t.rule_id AND v.rule_id = r.rule_id AND v.version = r.version` + claimedColumns

// claimGapSQL nhận một khoảng trống. Khoảng trống của luật đang tạm dừng nằm chờ
// tới khi luật chạy lại. $1: thẻ mới, $2: số giây giữ việc.
const claimGapSQL = `
UPDATE scan_task t SET claim_id = $1, claimed_until = clock_timestamp() + make_interval(secs => $2)
FROM rule r, rule_version v
WHERE r.rule_id = t.rule_id AND v.rule_id = r.rule_id AND v.version = r.version AND t.task_id = (
  SELECT g.task_id FROM scan_task g JOIN rule q USING (rule_id)
  WHERE g.kind = 'gap' AND g.state = 'active' AND q.deleted_at IS NULL AND q.mode IN ('trial', 'alert')
    AND NOT g.next_run_at BETWEEN clock_timestamp() AND clock_timestamp() + interval '1 hour'
    AND (g.claimed_until IS NULL OR NOT g.claimed_until BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => $2))
  ORDER BY g.next_run_at, g.task_id LIMIT 1 FOR UPDATE OF g SKIP LOCKED)` + claimedColumns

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
	lot := &Lot{claim: uuid.New(), gap: lane == Backfill, length: l.opts.MaxSlice}
	query, args := claimLiveSQL, []any{lotSize, lot.claim, holdFor.Seconds(), lane == Counts}
	if lane == Backfill {
		query, args = claimGapSQL, []any{lot.claim, holdFor.Seconds()}
		lot.length = maxBackfillSlice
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
	if l.gap {
		from := l.from
		// Khoảng "vừa gỡ chặn" tính từ lúc bật luật, có thể đã nhiều tháng. Phần cũ
		// hơn hạn lưu dài nhất không còn dòng nào, nên nhảy qua thay vì quét rỗng.
		if oldest := h.StoreNow.Add(-h.LongestRetention).Truncate(time.Second); l.reason == "released" && from.Before(oldest) {
			from = earlier(oldest, l.to)
		}
		s := eventread.Slice{From: from, To: earlier(from.Add(l.length), l.to), Since: from, Only: l.only}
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
	to := earlier(l.from.Add(l.length), h.Safe).Truncate(time.Second)
	if to.Before(l.from) {
		to = l.from
	}
	return eventread.Slice{From: l.from, To: to, Until: to, Since: l.since}, nil
}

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
func (l *Lot) full(s eventread.Slice) bool {
	return !s.To.Before(l.from.Add(l.length).Truncate(time.Second))
}
