package ledger

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// Commit ghi kết quả đọc một lát và dời mốc tới slice.To, trong một giao dịch
// (LLD 06.16 mục 6.2). Gọi lại với cùng kết quả không làm đổi số lần, vì sổ khớp
// bỏ các sự kiện đã có.
//
// Tham số:
//   - ctx:   huỷ thì giao dịch bị huỷ, mốc giữ nguyên.
//   - lot:   lô từ Claim. Không dùng lại sau lời gọi này.
//   - seq:   số thứ tự phạm vi chặn đã dùng để đọc kho, từ SyncHolds.
//   - slice: lát đã đọc, từ lot.Slice. Lát rỗng thì chỉ trả việc và hẹn giờ.
//   - res:   kết quả đọc. Program là số thứ tự trong lot.Rules.
//
// Phần của luật vừa bị sửa, đã mất thẻ hoặc khớp quá nhiều (res.TooMany) thì bỏ
// và giữ mốc; các luật khác trong lô vẫn được ghi. Luật khớp quá nhiều được giảm
// nửa lát; lát không giảm được nữa thì tính là một lần lỗi của luật (mục 6.3).
//
// Trả ErrHoldsChanged khi phạm vi chặn đã đổi, hoặc lỗi của PostgreSQL. Cả hai
// trường hợp không có gì được ghi; bên gọi đưa lỗi vào Fail.
func (l *Ledger) Commit(ctx context.Context, lot *Lot, seq HoldSeq, slice eventread.Slice, res eventread.Result) error {
	var w *write
	if err := l.inTx(ctx, func(tx *sql.Tx) error {
		held, err := lockLot(ctx, tx, lot, &seq)
		if err != nil {
			return err
		}
		w = &write{
			tx:     tx,                           // Mọi phần ghi của lát nằm trong một giao dịch.
			opts:   l.opts,                       // Trần và gốc cửa sổ gộp của sổ.
			lot:    lot,                          // Lô đang ghi.
			slice:  slice,                        // Đoạn giờ ghi kho vừa đọc; mốc dời tới cuối đoạn này.
			held:   held,                         // Luật nào còn giữ được việc sau khi khoá lại.
			over:   make([]bool, len(lot.Rules)), // Luật chạm trần ở lát này.
			noisy:  make([]bool, len(lot.Rules)), // Luật khớp quá nhiều, đã có khoảng trống.
			stored: make([]int, len(lot.Rules)),  // Số dòng sổ mới của từng luật, cho số đo.
			kinds:  make(map[string]int),         // Số dòng sổ mới của luật IoC theo loại, cho số đo.
		}
		for _, i := range res.TooMany {
			if held[i].state == current {
				held[i].state = tooMany
			}
		}
		if !slice.Empty() {
			if err := w.matches(ctx, res.Matches); err != nil {
				return err
			}
		}
		if err := w.advance(ctx, res.Took); err != nil {
			return err
		}
		return l.reportHealth(ctx, tx, w.found)
	}); err != nil {
		return err
	}
	// Chỉ đếm sau khi đã commit: giao dịch bị huỷ thì lát được đọc lại và đếm lần nữa.
	// Lượt chạy thử không vào số đo này: đó không phải kết quả khớp của luật đang chạy.
	if !lot.preview {
		for i, r := range lot.Rules {
			l.matches.WithLabelValues(r.mode).Add(float64(w.stored[i]))
		}
		for kind, n := range w.kinds {
			l.iocMatches.WithLabelValues(kind).Add(float64(n))
		}
	}
	l.countFailures(tooManyCode, w.blamed)
	return nil
}

// standing là tình trạng của một luật trong lô tại lúc ghi.
type standing uint8

const (
	lost    standing = iota // Thẻ không còn: quá hạn giữ và bản khác đã nhận, hoặc mốc vừa bị Rewind đưa lùi. Không được đụng tới dòng này.
	changed                 // Thẻ còn, nhưng luật vừa bị sửa hoặc đổi chế độ. Bỏ kết quả, trả việc để chạy bằng nội dung mới.
	current                 // Ghi được.
	tooMany                 // Khớp quá nhiều sự kiện trong lát. Kết quả thiếu nên bỏ, giảm nửa lát.
)

// holding là một luật của lô sau khi đã khoá. Cùng thứ tự với Lot.Rules.
type holding struct {
	state    standing
	matches  int64 // scan_task.matches: số kết quả đã ghi của khoảng trống hoặc lượt chạy thử.
	failures int   // scan_task.failures: số lần lỗi liên tiếp.
}

// lockLot chạy ba bước đầu của mục 6.2: khoá luật, phạm vi chặn rồi việc quét.
// Mọi giao dịch của gói này khoá theo đúng thứ tự đó, và trong mỗi bảng theo ID
// tăng dần, nên hai bản chạy song song không khoá chéo nhau.
//
// Tham số:
//   - ctx, tx: giao dịch đang mở.
//   - lot:     lô từ Claim.
//   - seq:     số thứ tự phạm vi chặn phải còn đúng; nil thì không kiểm.
//
// Trả tình trạng từng luật, ErrHoldsChanged, hoặc lỗi của PostgreSQL.
func lockLot(ctx context.Context, tx *sql.Tx, lot *Lot, seq *HoldSeq) ([]holding, error) {
	n := len(lot.Rules)
	rules, tasks, changeSeqs, index := make([]string, n), make([]string, n), make([]int64, n), make(map[uuid.UUID]int, n)
	for i, r := range lot.Rules {
		rules[i], tasks[i], changeSeqs[i] = r.ID.String(), r.task.String(), r.changeSeq
		index[r.ID], index[r.task] = i, i // Hai loại ID không bao giờ trùng nhau.
	}
	// FOR SHARE: người sửa luật phải chờ lần ghi này xong, còn các lần ghi khác
	// thì không. Luật bị sửa trong lúc chờ khoá thì change_seq hết khớp và dòng
	// không được trả về.
	same := make(map[int]bool, n)
	mark := func(into map[int]bool) func(*sql.Rows) error {
		return func(rows *sql.Rows) error {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				return err
			}
			into[index[id]] = true
			return nil
		}
	}
	if err := each(ctx, tx, mark(same), `
		SELECT r.rule_id FROM rule r JOIN unnest($1::uuid[], $2::bigint[]) AS u(rule_id, change_seq) USING (rule_id, change_seq)
		ORDER BY r.rule_id FOR SHARE OF r`, rules, changeSeqs); err != nil {
		return nil, fmt.Errorf("khoá luật: %w", err)
	}
	if seq != nil {
		var now HoldSeq
		if err := tx.QueryRowContext(ctx, `SELECT seq FROM hold_snapshot FOR SHARE`).Scan(&now); err != nil {
			return nil, fmt.Errorf("khoá phạm vi bị chặn: %w", err)
		}
		if now != *seq {
			return nil, ErrHoldsChanged
		}
	}
	held := make([]holding, n)
	if err := each(ctx, tx, func(rows *sql.Rows) error {
		var (
			id uuid.UUID
			h  = holding{state: changed}
		)
		if err := rows.Scan(&id, &h.matches, &h.failures); err != nil {
			return err
		}
		if same[index[id]] {
			h.state = current
		}
		held[index[id]] = h
		return nil
	}, `SELECT task_id, matches, failures FROM scan_task WHERE task_id = ANY($1::uuid[]) AND claim_id = $2 ORDER BY task_id FOR UPDATE`,
		tasks, lot.claim); err != nil {
		return nil, fmt.Errorf("khoá việc quét: %w", err)
	}
	return held, nil
}

// write là trạng thái của một lần ghi, dùng chung giữa các bước trong giao dịch.
type write struct {
	tx    *sql.Tx
	opts  Options
	lot   *Lot
	slice eventread.Slice
	held  []holding // Tình trạng từng luật, theo thứ tự Lot.Rules.
	over  []bool    // Luật có phần chưa được ghi đủ: lát đọc gọn, hoặc hết trần. Lát này thành khoảng trống overflow, riêng lượt chạy thử thì bị đánh dấu chưa đủ.
	noisy []bool    // Luật đang Bật có kết quả mới lúc đã chạm trần thứ nhất của ngày: mỗi cảnh báo chỉ còn giữ ít bằng chứng.
	found []problem // Sự cố thấy trong lần ghi này, báo cảnh báo tình trạng ở cuối giao dịch.

	// Hai số cho số đo, chỉ được dùng sau khi giao dịch commit.
	stored []int          // Số kết quả mới đã vào sổ khớp của từng luật.
	kinds  map[string]int // Số kết quả mới của luật IoC, theo loại IoC.
	blamed int            // Số luật bị tính lỗi vì khớp quá nhiều ở lát ngắn nhất.
}

// hit là một kết quả khớp sẽ được xét ghi.
type hit struct {
	eventread.Match
	alert alertcontract.AlertID // Cảnh báo chứa kết quả này. Rỗng khi luật đang Chạy thử.
	// predicted chỉ có ở lượt chạy thử: ID của cảnh báo dự kiến, để đếm xem luật sẽ
	// báo bao nhiêu cảnh báo. Nó tách khỏi alert để không đường ghi nào biến lượt thử
	// thành cảnh báo thật.
	predicted alertcontract.AlertID
	entity    string    // Thực thể đã cắt để lưu được. alert đã tính từ thực thể đầy đủ.
	window    time.Time // Đầu cửa sổ gộp của cảnh báo.
	capped    bool      // Cảnh báo đã đầy: không vào sổ khớp, chỉ báo rằng tấn công còn tiếp diễn.
	scope     string    // Sổ khớp của dòng này: scope của luật, riêng luật IoC thêm ":<giá trị>".
	ioc       *alertIoc // IoC đã khớp. nil với luật khác.
}

// ids chép khoá sổ khớp của các hit thành mảng cho unnest: luật, sổ, sự kiện.
func (w *write) ids(hits []hit) (rules, scopes []string, events [][]byte) {
	for _, h := range hits {
		r := w.lot.Rules[h.Program]
		rules, scopes, events = append(rules, r.ID.String()), append(scopes, h.scope), append(events, h.EventID[:])
	}
	return rules, scopes, events
}

// key nhận diện một dòng sổ khớp. scope nằm trong khoá vì luật IoC ghi một sổ cho mỗi
// giá trị: một sự kiện đã báo vì IoC này vẫn phải báo được IoC khác (06.17 mục 5.3).
type key struct {
	rule  uuid.UUID
	scope string
	event alertcontract.EventID
}

// matches chạy bước 4 tới 8 của mục 6.2: bỏ kết quả đã có, áp các trần, ghi sổ
// khớp, đếm, rồi cộng vào cảnh báo.
func (w *write) matches(ctx context.Context, found []eventread.Match) error {
	used, err := w.usage(ctx)
	if err != nil {
		return err
	}
	stop := int64(2 * w.opts.DailyMatches) // Trần cuối của một ngày (mục 4.2).
	if w.lot.preview {
		stop = previewLimit // Trần riêng của một lượt chạy thử (mục 3.2).
	}
	for i := range w.lot.Rules {
		// Luật đã chạm trần từ trước thì cả lát này chưa phủ, kể cả khi không có kết
		// quả nào. Chỉ đánh dấu lát có kết quả thì mỗi lát lẻ tẻ sinh một khoảng
		// trống riêng, hàng chục nghìn dòng tới hết ngày.
		w.over[i] = w.slice.Compact || used[i] >= stop
	}
	hits := w.hits(found)
	if hits, err = w.dropKnown(ctx, hits); err != nil {
		return err
	}
	perIoc, err := w.indicatorUsage(ctx, hits)
	if err != nil {
		return err
	}
	if hits, err = w.applyLimits(ctx, hits, used, perIoc, stop); err != nil {
		return err
	}
	// Chỉ tính khi lát này có kết quả mới: hết tấn công thì không còn gì bị hạn chế.
	for _, h := range hits {
		if w.lot.Rules[h.Program].alerting() && used[h.Program] >= int64(w.opts.DailyMatches) {
			w.noisy[h.Program] = true
		}
	}
	fresh, err := w.insert(ctx, hits)
	if err != nil {
		return err
	}
	return w.alerts(ctx, fresh)
}

// dayStartSQL là ngày phát hiện của giao dịch đang chạy (LLD 06.16 mục 4.2), ghi bằng
// ngày UTC mà nó bắt đầu. $3 là giờ bắt đầu ngày, tính bằng giây từ 00:00 UTC: lùi giờ
// hiện tại đi chừng ấy thì 03:00 giờ Việt Nam thành 00:00, và phép lấy ngày cắt đúng
// chỗ. Giờ lấy từ now() của PostgreSQL, cố định trong một giao dịch, nên usage và
// count của cùng một lần ghi luôn thấy cùng một ngày.
const dayStartSQL = `((now() AT TIME ZONE 'UTC') - make_interval(secs => $3))::date`

// usage trả số kết quả đã tính vào trần ngày của từng luật. Quét bù có số đếm
// riêng trên khoảng trống: đếm chung thì quét lại một đoạn nhiều kết quả làm luật
// im lặng tới hết ngày.
func (w *write) usage(ctx context.Context) ([]int64, error) {
	used := make([]int64, len(w.lot.Rules))
	if w.lot.bounded() {
		used[0] = w.held[0].matches // Quét bù và chạy thử mỗi lần một luật.
		return used, nil
	}
	rules, scopes, index := make([]string, 0, len(used)), make([]string, 0, len(used)), make(map[uuid.UUID]int, len(used))
	for i, r := range w.lot.Rules {
		rules, scopes, index[r.ID] = append(rules, r.ID.String()), append(scopes, r.scope), i
	}
	err := each(ctx, w.tx, func(rows *sql.Rows) error {
		var (
			id uuid.UUID
			n  int64
		)
		if err := rows.Scan(&id, &n); err != nil {
			return err
		}
		used[index[id]] = n
		return nil
	}, `SELECT d.rule_id, d.matches FROM rule_day d JOIN unnest($1::uuid[], $2::text[]) AS u(rule_id, scope) USING (rule_id, scope)
		WHERE d.day = `+dayStartSQL, rules, scopes, w.opts.GroupStart.Seconds())
	if err != nil {
		return nil, fmt.Errorf("đọc số kết quả trong ngày: %w", err)
	}
	return used, nil
}

// indicatorUsage trả số kết quả trong ngày của từng IoC có mặt trong hits, khoá là sổ riêng
// của nó ("alert:<giá trị>"), tính cả phần quét bù đã cộng (06.17 mục 5.4). IoC chưa có dòng
// nào thì vắng trong map, tức 0. Trả map rỗng khi hits không phải của luật IoC, hoặc lỗi của
// PostgreSQL.
func (w *write) indicatorUsage(ctx context.Context, hits []hit) (map[string]int64, error) {
	used := make(map[string]int64)
	var scopes []string
	for _, h := range hits {
		if h.ioc != nil {
			scopes = append(scopes, h.scope)
		}
	}
	if len(scopes) == 0 {
		return used, nil
	}
	slices.Sort(scopes)
	scopes = slices.Compact(scopes)
	// Luật IoC luôn đi một mình trong lô, nên mọi sổ riêng ở đây là của luật đó.
	if err := each(ctx, w.tx, func(rows *sql.Rows) error {
		var (
			scope string
			n     int64
		)
		if err := rows.Scan(&scope, &n); err != nil {
			return err
		}
		used[scope] = n
		return nil
	}, `SELECT scope, matches FROM rule_day WHERE rule_id = $1 AND scope = ANY($2::text[]) AND day = `+dayStartSQL,
		w.lot.Rules[0].ID.String(), scopes, w.opts.GroupStart.Seconds()); err != nil {
		return nil, fmt.Errorf("đọc số kết quả trong ngày của từng IoC: %w", err)
	}
	return used, nil
}

// hits giữ kết quả của các luật ghi được, tính cảnh báo cho từng kết quả và sắp
// theo khoá chính của sổ khớp để hai giao dịch chèn theo cùng thứ tự. found là kết
// quả đọc được của lát đang ghi; trả các kết quả còn phải ghi, không có lỗi.
//
// Cửa sổ gộp lấy theo giờ phát sinh của chính sự kiện, nên mỗi luật, thực thể và cửa
// sổ có đúng một cảnh báo (mục 8.1), dù một lần ghi ôm bao nhiêu cửa sổ: lát quét bù
// dài tới 6 giờ, dồn mọi kết quả vào cửa sổ của sự kiện mới nhất thì người xử lý chỉ
// thấy một cảnh báo cho nhiều đợt cách nhau hàng giờ.
func (w *write) hits(found []eventread.Match) []hit {
	var hits []hit
	entity := func(m eventread.Match) string {
		if w.lot.Rules[m.Program].perEvent {
			return m.EventID.String() // Mỗi sự kiện một cảnh báo.
		}
		return m.Entity
	}
	for _, m := range found {
		// Luật đã đổi giữa lúc đọc và lúc ghi: kết quả đọc bằng phiên bản cũ thì bỏ.
		if w.held[m.Program].state != current {
			continue
		}
		r := w.lot.Rules[m.Program]
		h := hit{Match: m, scope: r.scope}
		if r.Language == "ioc" {
			ioc, ok := w.lot.iocs.indicator(m.Indicator, w.slice.From)
			if !ok {
				continue // Không dòng nào của giá trị còn hạn ở đầu lát.
			}
			// Mức độ lấy theo IoC, không theo sự kiện.
			h.ioc, h.Severity, h.scope = &ioc, ioc.severity, r.scope+":"+m.Indicator
		}
		hits = append(hits, h)
	}
	for i := range hits {
		h := &hits[i]
		full := entity(h.Match)
		// Tính ID từ thực thể đầy đủ: hai đường dẫn dài chỉ khác nhau ở đuôi là hai
		// cảnh báo. Chỉ phần để hiển thị mới bị cắt.
		h.entity = alertcontract.Clean(full, alertcontract.MaxEntityValue)
		switch r := w.lot.Rules[h.Program]; {
		case r.alerting():
			h.window = alertcontract.WindowStart(h.Time, w.opts.GroupStart, r.groupLen)
			h.alert = alertcontract.NewAlertID(r.ID, h.window, full)
		case w.lot.preview:
			// ID tính bằng mã lượt thử thay cho mã luật, nên không trùng cảnh báo thật nào.
			// Cửa sổ tính như luật đang Bật, để số cảnh báo dự đoán đúng với số sẽ sinh.
			h.predicted = alertcontract.NewAlertID(r.task, alertcontract.WindowStart(h.Time, w.opts.GroupStart, r.groupLen), full)
		}
	}
	slices.SortFunc(hits, func(a, b hit) int {
		return cmp.Or(cmp.Compare(a.Program, b.Program), cmp.Compare(a.scope, b.scope), bytes.Compare(a.EventID[:], b.EventID[:]))
	})
	return hits
}

// dropKnown bỏ các kết quả đã có trong sổ khớp, để dòng cũ không chiếm chỗ của
// dòng mới khi áp trần.
func (w *write) dropKnown(ctx context.Context, hits []hit) ([]hit, error) {
	if len(hits) == 0 {
		return nil, nil
	}
	known := make(map[key]bool)
	rules, scopes, events := w.ids(hits)
	if err := each(ctx, w.tx, func(rows *sql.Rows) error {
		k, err := scanKey(rows)
		known[k] = true
		return err
	}, `SELECT m.rule_id, m.scope, m.event_id FROM rule_match m
		JOIN unnest($1::uuid[], $2::text[], $3::bytea[]) AS u(rule_id, scope, event_id) USING (rule_id, scope, event_id)`,
		rules, scopes, events); err != nil {
		return nil, fmt.Errorf("đọc sổ khớp: %w", err)
	}
	return slices.DeleteFunc(hits, func(h hit) bool { return known[w.key(h)] }), nil
}

// key trả khoá sổ khớp của h.
func (w *write) key(h hit) key { return key{w.lot.Rules[h.Program].ID, h.scope, h.EventID} }

// scanKey đọc ba cột rule_id, scope, event_id.
func scanKey(rows *sql.Rows) (key, error) {
	var (
		k     key
		event []byte
	)
	if err := rows.Scan(&k.rule, &k.scope, &event); err != nil {
		return key{}, err
	}
	copy(k.event[:], event) // Ràng buộc của bảng bảo đảm đúng 32 byte.
	return k, nil
}

// applyLimits áp ba trần của mục 4.2, và với luật IoC thêm hai mức của 06.17 mục 5.4: mức
// riêng của từng IoC, và kết quả đầu của mỗi cảnh báo không bị trần ngày nào bỏ. Số đã lưu
// đọc không khoá, nên hai bản cùng ghi có thể vượt trần một chút; trần chỉ để một luật quá
// rộng không làm đầy kho.
//
// Tham số used là kết quả của usage, perIoc của indicatorUsage (được cộng thêm ở đây), stop
// là trần cuối của ngày. Trả các kết quả còn lại; kết quả vượt trần của một cảnh báo được giữ
// với capped = true.
func (w *write) applyLimits(ctx context.Context, hits []hit, used []int64, perIoc map[string]int64, stop int64) ([]hit, error) {
	stored := make(map[alertcontract.AlertID]int64)
	if ids := alertIDs(hits); len(ids) > 0 {
		if err := each(ctx, w.tx, func(rows *sql.Rows) error {
			var (
				id []byte
				n  int64
			)
			if err := rows.Scan(&id, &n); err != nil {
				return err
			}
			stored[alertcontract.AlertID(id)] = n
			return nil
		}, `SELECT alert_id, stored_count FROM alert_group WHERE alert_id = ANY($1::bytea[])`, ids); err != nil {
			return nil, fmt.Errorf("đọc số kết quả của cảnh báo: %w", err)
		}
	}
	kept := hits[:0]
	for _, h := range hits {
		// Cảnh báo IoC chưa có kết quả nào thì được giữ kết quả đầu dù luật đã hết trần ngày:
		// không thì một IoC rất ồn ăn hết trần chung và mọi IoC khác im tới hết ngày.
		first := h.ioc != nil && stored[h.alert] == 0
		if used[h.Program] >= stop && !first {
			w.over[h.Program] = true
			continue
		}
		if h.alert != (alertcontract.AlertID{}) {
			limit := int64(w.opts.AlertMatches)
			if used[h.Program] >= int64(w.opts.DailyMatches) || h.ioc != nil && perIoc[h.scope] >= iocDailyMatches {
				// Hết ngân sách ngày của luật, hoặc của riêng IoC này: mỗi cảnh báo giữ ít thôi,
				// để thực thể mới vẫn có cảnh báo. Ngừng hẳn thì gây ồn ở một máy là làm luật mù
				// ở mọi máy.
				limit = min(limit, noisyAlertMatches)
			}
			if stored[h.alert] >= limit {
				h.capped = true
				kept = append(kept, h)
				continue
			}
			stored[h.alert]++
		}
		used[h.Program]++
		if h.ioc != nil {
			perIoc[h.scope]++
		}
		kept = append(kept, h)
	}
	return kept, nil
}

// alertIDs trả ID các cảnh báo khác nhau trong hits, tăng dần.
func alertIDs(hits []hit) [][]byte {
	var ids [][]byte
	for _, h := range hits {
		if h.alert != (alertcontract.AlertID{}) {
			ids = append(ids, h.alert[:])
		}
	}
	slices.SortFunc(ids, bytes.Compare)
	return slices.CompactFunc(ids, bytes.Equal)
}

// insert ghi sổ khớp và cộng số kết quả mới vào số đếm của ngày, hoặc của khoảng
// trống khi quét bù.
//
// Trả các kết quả thật sự mới, kèm các kết quả capped. Kết quả mà bản khác vừa
// ghi trong lúc này không được trả về, nên không bị cộng vào cảnh báo lần hai.
func (w *write) insert(ctx context.Context, hits []hit) ([]hit, error) {
	storing := slices.DeleteFunc(slices.Clone(hits), func(h hit) bool { return h.capped })
	if len(storing) == 0 {
		return hits, nil
	}
	n := len(storing)
	rules, scopes, events := w.ids(storing)
	versions, entities, agents, groups := make([]int64, n), make([]string, n), make([]string, n), make([]string, n)
	times, expires, alerts := make([]time.Time, n), make([]time.Time, n), make([][]byte, n)
	for i := range storing {
		h := &storing[i]
		versions[i], entities[i] = int64(w.lot.Rules[h.Program].Version), h.entity
		agents[i], groups[i] = h.AgentID.String(), h.GroupID.String()
		times[i], expires[i] = h.Time, h.ExpiresAt
		switch { // Để nil thì cột là NULL: kết quả Chạy thử không thuộc cảnh báo nào.
		case h.alert != (alertcontract.AlertID{}):
			alerts[i] = h.alert[:]
		case h.predicted != (alertcontract.AlertID{}):
			alerts[i] = h.predicted[:] // Lượt chạy thử: để đếm số cảnh báo dự kiến.
		}
	}
	added := make(map[key]bool, n)
	if err := each(ctx, w.tx, func(rows *sql.Rows) error {
		k, err := scanKey(rows)
		added[k] = true
		return err
	}, `INSERT INTO rule_match (rule_id, scope, event_id, rule_version, entity, agent_id, group_id, event_time, event_expires_at, alert_id)
		SELECT * FROM unnest($1::uuid[], $2::text[], $3::bytea[], $4::integer[], $5::text[], $6::uuid[], $7::uuid[], $8::timestamptz[], $9::timestamptz[], $10::bytea[])
			AS u(rule_id, scope, event_id, rule_version, entity, agent_id, group_id, event_time, event_expires_at, alert_id)
		ORDER BY rule_id, scope, event_id
		ON CONFLICT DO NOTHING RETURNING rule_id, scope, event_id`,
		rules, scopes, events, versions, entities, agents, groups, times, expires, alerts); err != nil {
		return nil, fmt.Errorf("ghi sổ khớp: %w", err)
	}
	fresh := slices.DeleteFunc(hits, func(h hit) bool { return !h.capped && !added[w.key(h)] })
	for _, h := range fresh {
		if !h.capped {
			w.stored[h.Program]++
			if h.ioc != nil {
				w.kinds[h.ioc.Kind]++
			}
		}
	}
	if len(added) == 0 {
		return fresh, nil
	}
	return fresh, w.count(ctx, fresh)
}

// count cộng số kết quả mới. Trang Luật hiện số của luật và usage đọc lại nó; luật IoC còn
// có một số riêng cho mỗi giá trị, để hạ trần đúng IoC đang ồn (06.17 mục 5.4).
func (w *write) count(ctx context.Context, fresh []hit) error {
	stored := slices.DeleteFunc(slices.Clone(fresh), func(h hit) bool { return h.capped })
	// Các dòng rule_day phải cộng, mỗi kết quả một phần tử. Số của cả luật (r.scope) không tính
	// phần quét bù, vì quét bù có số đếm riêng trên khoảng trống. Số của từng IoC (h.scope) thì
	// tính cả: mức riêng đó chỉ giảm chi tiết chứ không làm luật im lặng.
	var rules, scopes []string
	for _, h := range stored {
		r := w.lot.Rules[h.Program]
		if !w.lot.bounded() {
			rules, scopes = append(rules, r.ID.String()), append(scopes, r.scope)
		}
		if h.ioc != nil {
			rules, scopes = append(rules, r.ID.String()), append(scopes, h.scope)
		}
	}
	if len(rules) > 0 {
		if _, err := w.tx.ExecContext(ctx, `
			INSERT INTO rule_day AS d (rule_id, scope, day, matches)
			SELECT rule_id, scope, `+dayStartSQL+`, count(*) FROM unnest($1::uuid[], $2::text[]) AS u(rule_id, scope)
			GROUP BY rule_id, scope ORDER BY rule_id, scope
			ON CONFLICT (rule_id, scope, day) DO UPDATE SET matches = d.matches + EXCLUDED.matches`, rules, scopes, w.opts.GroupStart.Seconds()); err != nil {
			return fmt.Errorf("cộng số kết quả trong ngày: %w", err)
		}
	}
	if w.lot.bounded() {
		if _, err := w.tx.ExecContext(ctx, `UPDATE scan_task SET matches = matches + $2 WHERE task_id = $1`, w.lot.Rules[0].task, len(stored)); err != nil {
			return fmt.Errorf("cộng số kết quả của việc quét: %w", err)
		}
		if w.lot.preview {
			return countPredicted(ctx, w.tx, w.lot.Rules[0])
		}
		return nil
	}
	// Số theo nhóm chỉ có dòng của cả luật, không có dòng riêng của IoC.
	rules, scopes = make([]string, len(stored)), make([]string, len(stored))
	for i, h := range stored {
		r := w.lot.Rules[h.Program]
		rules[i], scopes[i] = r.ID.String(), r.scope
	}
	// Cùng số đó chia theo nhóm Máy, cho người chỉ được xem một số nhóm (mục 11).
	groups := make([]string, len(stored))
	for i, h := range stored {
		groups[i] = h.GroupID.String()
	}
	if _, err := w.tx.ExecContext(ctx, `
		INSERT INTO rule_day_group AS d (rule_id, scope, day, group_id, matches)
		SELECT rule_id, scope, `+dayStartSQL+`, group_id, count(*)
		FROM unnest($1::uuid[], $2::text[], $4::uuid[]) AS u(rule_id, scope, group_id)
		GROUP BY rule_id, scope, group_id ORDER BY rule_id, scope, group_id
		ON CONFLICT (rule_id, scope, day, group_id) DO UPDATE SET matches = d.matches + EXCLUDED.matches`,
		rules, scopes, w.opts.GroupStart.Seconds(), groups); err != nil {
		return fmt.Errorf("cộng số kết quả trong ngày theo nhóm: %w", err)
	}
	return nil
}

// nextRunSQL là giờ chạy kế tiếp sau khi dời mốc: ngay bây giờ khi $4 đúng, không
// thì giờ tròn chu kỳ kế tiếp của luật. Nhờ giờ tròn, các luật cùng chu kỳ đến hạn
// cùng lúc nên vào chung lô. Câu dùng nó phải có bảng rule_version với tên v.
const nextRunSQL = `CASE WHEN $4 THEN clock_timestamp()
    ELSE to_timestamp((floor(extract(epoch FROM clock_timestamp()) / v.every_seconds) + 1) * v.every_seconds) END`

// advanceSQL dời mốc, trả việc và hẹn giờ chạy kế tiếp. $1: các việc, $2: mốc mới,
// $3: có đọc kho hay không, $4: chạy tiếp ngay, $5: tăng đôi lát hay không, $6: trần
// độ dài lát (giây), $7: lát 1 giây vừa quá nặng nên đưa lát của việc về 1 giây.
const advanceSQL = `
UPDATE scan_task t SET scan_from = $2,
  state = CASE WHEN t.scan_to <= $2 THEN 'done' ELSE t.state END, -- scan_to là NULL với luật đang chạy, nên luôn giữ nguyên.
  finished_at = CASE WHEN t.scan_to <= $2 THEN clock_timestamp() END,
  -- Lát rỗng chưa chứng minh luật đọc được, nên không xoá số lần lỗi.
  failures = CASE WHEN $3 THEN 0 ELSE t.failures END,
  last_error = CASE WHEN $3 THEN NULL ELSE t.last_error END,
  slice_seconds = CASE WHEN $7 THEN 1 WHEN $5 THEN greatest(t.slice_seconds, least(t.slice_seconds * 2, $6::integer)) ELSE t.slice_seconds END,
  claim_id = NULL, claimed_until = NULL, last_ok_at = clock_timestamp(), next_run_at = ` + nextRunSQL + `
FROM rule r JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version
WHERE t.task_id = ANY($1::uuid[]) AND r.rule_id = t.rule_id`

// advance chạy bước 9: dời mốc các luật đã ghi, giảm nửa lát của luật khớp quá
// nhiều, trả việc của luật vừa bị sửa, và ghi khoảng trống cho phần chưa đủ.
//
// Tham số took là thời gian kho chạy truy vấn, để chọn độ dài lát kế tiếp.
func (w *write) advance(ctx context.Context, took time.Duration) error {
	read := !w.slice.Empty()
	longest := w.opts.MaxSlice
	if w.lot.bounded() {
		longest = maxBackfillSlice
	}
	if tasks := w.tasks(current); len(tasks) > 0 {
		// Trần ít nhất 2 giây: EDR_DETECTION_ENGINE_MAX_SLICE = 1s thì lát vẫn phải lớn lại
		// được khỏi 1 giây, không thì luật từng quá nặng đi một mình mãi. Lát đọc thật vẫn
		// bị MaxSlice chặn ở Claim.
		if _, err := w.tx.ExecContext(ctx, advanceSQL, tasks, w.slice.To, read, w.lot.bounded() || w.lot.full(w.slice),
			read && !w.slice.Compact && took < quickRead, int64(max(longest, 2*minSlice)/time.Second), w.lot.narrowed); err != nil {
			return fmt.Errorf("dời mốc: %w", err)
		}
	}
	var err error
	if w.blamed, err = tooHeavy(ctx, w.tx, w.lot, w.held, tooMany, w.slice, tooManyCode, &w.found); err != nil {
		return err
	}
	if err := release(ctx, w.tx, w.tasks(changed)); err != nil {
		return err
	}
	for i, r := range w.lot.Rules {
		switch {
		case w.held[i].state != current:
		case w.lot.preview: // Lượt thử không sinh khoảng trống: chỉ tự ghi là chưa đủ, và có thể đã xong.
			if err := settlePreview(ctx, w.tx, r, w.over[i]); err != nil {
				return err
			}
		case read:
			if w.over[i] {
				if err := extendGap(ctx, w.tx, r, "overflow", "waiting", w.slice); err != nil {
					return err
				}
			}
			if w.over[i] || w.noisy[i] {
				w.found = append(w.found, problem{what: ruleUncovered, rule: r.ID})
			}
			if err := w.lose(ctx, r); err != nil {
				return err
			}
		}
	}
	return nil
}

// lose ghi phần của lát đã quá hạn lưu trước khi được đọc thành khoảng trống 'lost' của
// luật r (06.16 mục 7). Lát vẫn được đọc và dời mốc như thường, vì luồng giữ lâu hơn
// còn đọc được; dòng này để người dùng không tưởng đoạn đó đã được quét đủ.
//
// Khoảng 'released' không ghi: nó tính từ lúc bật luật, nên phần đầu thường quá hạn mà
// không chứa dòng nào vừa gỡ. Luật "Đối chiếu IoC" cũng không ghi: 7 ngày đối chiếu lùi
// là mức tối đa chứ không phải cam kết đủ 7 ngày (06.17 mục 5.1). Trả lỗi PostgreSQL.
func (w *write) lose(ctx context.Context, r Rule) error {
	if w.lot.reason == "released" || r.Language == "ioc" || !w.slice.From.Before(w.lot.expiredBefore) {
		return nil
	}
	// Đoạn người dùng xin quét lại đã được xét một lần, nên quá hạn không làm sót gì.
	if w.lot.reason != "manual" {
		w.found = append(w.found, problem{what: ruleExpired, rule: r.ID})
	}
	_, err := recordExpired(ctx, w.tx, r, w.slice.From, earlier(w.slice.To, w.lot.expiredBefore))
	return err
}

// unrecordedSQL trả các phần của đoạn [$2, $3) chưa có dòng 'expired' nào của cùng luật
// phủ tới. $1: việc đang ghi, để lấy luật, only_ranges và context_to của nó. Các phần trả
// về là phép trừ tập đoạn (multirange) của PostgreSQL, nên rỗng khi cả đoạn đã ghi.
const unrecordedSQL = `
SELECT lower(part), upper(part) FROM scan_task s CROSS JOIN LATERAL unnest(
  tstzmultirange(tstzrange($2, $3)) - coalesce((
    SELECT range_agg(tstzrange(e.scan_from, e.scan_to)) FROM scan_task e
    WHERE e.rule_id = s.rule_id AND e.kind = 'gap' AND e.reason = 'expired' AND e.scan_to > $2 AND e.scan_from < $3
      AND e.only_ranges IS NOT DISTINCT FROM s.only_ranges AND e.context_to IS NOT DISTINCT FROM s.context_to
  ), '{}'::tstzmultirange)) AS part
WHERE s.task_id = $1
ORDER BY 1`

// recordExpired ghi đoạn [from, to) của luật r là đã mất vì quá hạn lưu, bỏ những phần đã
// ghi. Lượt dọn ghi phần quá hạn của đoạn chưa ai quét, rồi lượt quét bù đọc lại đúng đoạn
// đó: không bỏ phần đã ghi thì trang Luật hiện hai dòng "đã mất" chồng nhau.
//
// Tham số:
//   - r:        luật và việc mang phạm vi của đoạn (only_ranges, context_to).
//   - from, to: đoạn giờ ghi kho đã quá hạn; from trước to.
//
// Trả số đoạn vừa ghi (0: đã ghi từ trước) và lỗi PostgreSQL.
func recordExpired(ctx context.Context, tx *sql.Tx, r Rule, from, to time.Time) (int, error) {
	var parts []eventread.Slice
	// Đọc hết rồi mới ghi: một kết nối PostgreSQL không chạy được câu ghi khi câu đọc còn mở.
	if err := each(ctx, tx, func(rows *sql.Rows) error {
		var part eventread.Slice
		if err := rows.Scan(&part.From, &part.To); err != nil {
			return err
		}
		parts = append(parts, part)
		return nil
	}, unrecordedSQL, r.task, from, to); err != nil {
		return 0, fmt.Errorf("đọc phần đã ghi là mất: %w", err)
	}
	for _, part := range parts {
		if err := extendGap(ctx, tx, r, "expired", "lost", part); err != nil {
			return 0, err
		}
	}
	return len(parts), nil
}

// tasks trả ID các việc đang ở tình trạng s.
func (w *write) tasks(s standing) []string { return tasksIn(w.lot, w.held, s) }

// tasksIn trả ID các việc của lô đang ở tình trạng want.
func tasksIn(lot *Lot, held []holding, want standing) []string {
	var ids []string
	for i, h := range held {
		if h.state == want {
			ids = append(ids, lot.Rules[i].task.String())
		}
	}
	return ids
}

// release trả việc để bản nào cũng nhận lại được ngay, giữ nguyên mốc và số lần lỗi.
func release(ctx context.Context, tx *sql.Tx, tasks []string) error {
	if len(tasks) == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE scan_task SET claim_id = NULL, claimed_until = NULL, next_run_at = clock_timestamp()
		WHERE task_id = ANY($1::uuid[])`, tasks); err != nil {
		return fmt.Errorf("trả việc: %w", err)
	}
	return nil
}

// extendGap ghi đoạn của slice thành khoảng trống phát hiện của luật r. Đoạn nối
// tiếp một khoảng cùng loại thì kéo dài khoảng đó thay vì tạo dòng mới (mục 6.2).
//
// Chỉ nối vào khoảng không có bản nào đang giữ. Kéo dài một khoảng đang được quét
// thì bản quét nó có thể báo xong cả phần vừa thêm mà chưa đọc.
//
// Lát đọc gọn còn nối vào khoảng kết thúc trước nó không quá compactJoin. Trong một
// đợt dò, giữa hai lần đọc gọn thường có vài giây chưa có lô nào của Agent nên đọc
// thường được; đòi liền nhau thì gần như chu kỳ nào cũng thêm một dòng. Khoảng nối
// phủ luôn mấy giây đã đọc đủ đó: quét bù đọc lại chúng và sổ khớp bỏ phần đã báo.
//
// Tham số:
//   - r:             luật và việc đang ghi. Khoảng mới mang theo only_ranges và
//     context_to của việc đó, để phần còn lại của một lượt quét bù sau gỡ chặn
//     vẫn chỉ xét phần vừa gỡ.
//   - reason, state: lý do và trạng thái đầu (mục 7). Khoảng 'lost' và 'skipped' không
//     còn gì để làm, nên mang luôn finished_at để việc dọn tính tuổi từ lần ghi cuối.
//     Khoảng 'skipped' (mục 21.2 dòng 7) luôn là một dòng riêng, không nối vào khoảng
//     có sẵn: khoảng có sẵn là quyết định của một người về đúng đoạn họ đã thấy.
//   - slice:         đoạn chưa được quét đủ.
//
// Đoạn sinh ra khi luật đang Bật cảnh báo (r.mode) được đánh dấu alert_only: chỉ quét khi
// luật đang Bật (mục 7). Chỉ nối vào khoảng cùng dấu, để phần của lúc Chạy thử không kéo
// theo phần của lúc Bật.
func extendGap(ctx context.Context, tx *sql.Tx, r Rule, reason, state string, slice eventread.Slice) error {
	// Khoảng 'lost' không ai quét nữa nên không giữ dấu, để các phần đã mất vẫn nối được
	// với nhau dù bên ghi có biết chế độ hay không (lượt dọn thì không).
	alertOnly := state != "lost" && r.mode == "alert"
	nearest := slice.From // Khoảng được nối phải kết thúc trong đoạn [nearest, slice.From].
	if slice.Compact {
		nearest = slice.From.Add(-compactJoin)
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE scan_task SET scan_to = $5, finished_at = CASE WHEN state = 'lost' THEN clock_timestamp() END WHERE task_id = (
		  SELECT g.task_id FROM scan_task g JOIN scan_task s ON s.task_id = $1
		  WHERE g.rule_id = s.rule_id AND g.kind = 'gap' AND g.reason = $2 AND g.state = $3 AND g.scan_to BETWEEN $6 AND $4 AND g.claim_id IS NULL
		    AND g.only_ranges IS NOT DISTINCT FROM s.only_ranges AND g.context_to IS NOT DISTINCT FROM s.context_to
		    AND g.alert_only = $7 AND g.state <> 'skipped'
		    -- Khoảng của đối chiếu lùi mang tập giá trị phải tìm (ioc_retro): chỉ nối vào khoảng
		    -- cùng tập, không thì quét bù bỏ sót giá trị. Việc của luật thường không có dòng nào.
		    AND NOT EXISTS (SELECT value FROM ioc_retro WHERE task_id = g.task_id EXCEPT SELECT value FROM ioc_retro WHERE task_id = s.task_id)
		    AND NOT EXISTS (SELECT value FROM ioc_retro WHERE task_id = s.task_id EXCEPT SELECT value FROM ioc_retro WHERE task_id = g.task_id)
		  ORDER BY g.scan_to DESC, g.task_id LIMIT 1 FOR UPDATE OF g)`, r.task, reason, state, slice.From, slice.To, nearest, alertOnly)
	if err != nil {
		return fmt.Errorf("nối khoảng trống %s: %w", reason, err)
	}
	if n, err := result.RowsAffected(); err != nil || n > 0 {
		return err
	}
	// Khoảng mới chép tập giá trị của việc mẹ: phần quá nhiều kết quả của đối chiếu lùi chỉ
	// được quét bù với đúng các giá trị đó (06.17 mục 5.1).
	if _, err := tx.ExecContext(ctx, `
		WITH gap AS (
		  INSERT INTO scan_task (task_id, rule_id, kind, reason, state, scan_from, scan_to, only_ranges, context_to, finished_at, alert_only)
		  SELECT $2, rule_id, 'gap', $3, $4::text, $5, $6, only_ranges, context_to, CASE WHEN $4::text IN ('lost', 'skipped') THEN clock_timestamp() END, $7
		  FROM scan_task WHERE task_id = $1
		  RETURNING task_id)
		INSERT INTO ioc_retro (task_id, value) SELECT gap.task_id, r.value FROM gap, ioc_retro AS r WHERE r.task_id = $1`,
		r.task, uuid.New(), reason, state, slice.From, slice.To, alertOnly); err != nil {
		return fmt.Errorf("ghi khoảng trống %s: %w", reason, err)
	}
	return nil
}
