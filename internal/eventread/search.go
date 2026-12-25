package eventread

import (
	"context"
	"errors"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/pipe"
)

const (
	// searchBatch là số khoá nhiều nhất mà một lô của Search lấy về (LLD 9.9 mục 5.1).
	searchBatch = 1_000
	// firstSlice là độ dài lát đầu tiên tính từ cận trên của lượt tìm.
	firstSlice = time.Hour
	// minSlice là lát ngắn nhất khi kho chậm.
	minSlice = 10 * time.Minute
	// sliceFast, sliceSlow: lát xong nhanh hơn sliceFast thì lát sau dài gấp
	// sliceGrowth lần, chậm hơn sliceSlow thì ngắn một nửa.
	sliceFast   = time.Second
	sliceSlow   = 5 * time.Second
	sliceGrowth = 4
	// maxQuerySeconds là trần max_execution_time của hồ sơ edr_event_search
	// (deploy/clickhouse/users.d/edr-users.xml). Gửi lớn hơn thì kho từ chối câu.
	maxQuerySeconds = 30
)

// SearchParams là một lượt tìm bằng câu truy vấn (LLD 9.9 mục 5).
type SearchParams struct {
	Filter               // Bản cài, loại, loại giờ và khoảng [From, To).
	Where  *pipe.Program // Phần điều kiện của câu, đã dịch. nil là mọi sự kiện trong khoảng.
	// Bucket chỉ giữ sự kiện của một nhóm của bảng đếm (LLD 9.9 mục 6); nil là không lọc nhóm.
	Bucket *BucketFilter
	// After là Next của lượt trước: khoá cuối đã xử lý xong. Time rỗng là tìm từ đầu;
	// EventID rỗng là đã xong mọi sự kiện từ After.Time trở lên.
	After Cursor
	Limit int // Số sự kiện nhiều nhất của trang, từ 1 trở lên.
	Batch int // Số khoá mỗi lô; 0 là searchBatch. Test dùng lô nhỏ.
	// WithRaw trả thêm JSON OCSF đầy đủ trong Event.Raw, cho tệp xuất. Khi đó một lô có
	// thể làm phản hồi quá maxStoreResponse; Search giảm nửa lô rồi đọc lại, tới một sự
	// kiện một lô. Raw còn trường nội bộ: bên gọi phải chiếu lại trước khi đưa ra ngoài.
	WithRaw bool
	// IngestBefore chỉ lấy dòng ghi kho trước giờ này (theo đồng hồ kho), để tệp xuất
	// không đổi theo việc xuất nhanh hay chậm (LLD 9.9 mục 8.1). Rỗng là không lọc.
	IngestBefore time.Time

	Clock func() time.Time // Đồng hồ cho hai mốc dưới và cho độ dài lát; nil là time.Now.
	// NoNewSlice: sau giờ này không chạy thêm lô nào nữa, trừ lô đầu tiên. Rỗng là không giới hạn.
	NoNewSlice time.Time
	// Cancel: giờ kho phải dừng câu đang chạy. Rỗng là giữ hạn của tài khoản.
	Cancel time.Time
}

// SearchPage là kết quả một lượt tìm.
type SearchPage struct {
	Events []Event // Mới nhất trước theo (giờ của Basis, ID) giảm dần.
	// Next đưa vào After của lượt sau. Time rỗng là đã tìm hết khoảng, không còn trang.
	Next Cursor
	// SearchedTo là giờ cũ nhất đã tìm tới: mọi sự kiện khớp mới hơn nó đã được trả
	// ở lượt này hoặc các lượt trước.
	SearchedTo time.Time
	// Complete false nghĩa là hết giờ trước khi đủ trang hay hết khoảng (Đ1). Danh
	// sách rỗng khi đó không có nghĩa là không có sự kiện.
	Complete bool
}

// Search trả một trang sự kiện khớp câu truy vấn, đọc theo lát từ mới tới cũ (LLD 9.9
// mục 5.1). Mỗi lô của một lát gồm hai câu: câu 1 lấy khoá của các dòng khớp mới nhất,
// câu 2 chọn lần ghi đầu của chúng trên mọi nhóm rồi áp lại điều kiện. Lần ghi đầu
// cũng là một dòng trong kho, nên nếu nó khớp thì câu 1 đã thấy nó.
//
// Hết giờ sau khi đã xong ít nhất một lô thì trả phần đã tìm với Complete false, không
// phải lỗi. Chưa xong lô nào thì trả ErrQueryTimeout. Lỗi khác là lỗi của kho hoặc của
// ctx; khi lỗi không trả sự kiện nào.
func (v *View) Search(ctx context.Context, p SearchParams) (SearchPage, error) {
	if p.Limit < 1 {
		return SearchPage{}, errors.New("cỡ trang phải từ 1")
	}
	if p.Batch <= 0 {
		p.Batch = searchBatch
	}
	if p.Clock == nil {
		p.Clock = time.Now
	}
	s := newSearch(v, p)

	// upper là cận trên chưa tìm: mọi khoá từ upper trở lên đã xong.
	upper := p.After
	if upper.Time.IsZero() {
		upper = Cursor{Time: p.To}
	}
	var (
		events     []Event
		slice      = firstSlice
		sliceFrom  time.Time // Cận dưới của lát đang chạy; rỗng khi phải mở lát mới.
		sliceStart time.Time // Lúc mở lát đang chạy.
		progressed bool      // Đã xong ít nhất một lô, nên hết giờ thì có phần để trả.
	)
	partial := func() SearchPage {
		return SearchPage{Events: events, Next: upper, SearchedTo: upper.Time}
	}
	// left là số giây câu sắp gửi được chạy, tính lại mỗi lần vì một lô là hai câu.
	left := func() (int, bool) { return secondsLeft(p.Cancel, p.Clock()) }
	// Còn chỗ chưa tìm khi cận trên còn trên From, hoặc đúng ở From nhưng dừng giữa các
	// sự kiện cùng giờ đó (EventID còn ID nhỏ hơn).
	for upper.Time.After(p.From) || (upper.EventID != "" && upper.Time.Equal(p.From)) {
		now := p.Clock()
		if progressed && !p.NoNewSlice.IsZero() && now.After(p.NoNewSlice) {
			return partial(), nil
		}
		if _, ok := secondsLeft(p.Cancel, now); !ok { // Hết giờ thì không mở lát mới.
			if progressed {
				return partial(), nil
			}
			return SearchPage{}, ErrQueryTimeout
		}
		if sliceFrom.IsZero() {
			sliceFrom, sliceStart = upper.Time.Add(-slice), now
			if sliceFrom.Before(p.From) {
				sliceFrom = p.From
			}
		}

		found, full, last, err := s.batch(ctx, sliceFrom, upper, left)
		// Lỗi do cỡ dữ liệu của lô: đọc lại cùng lô không bao giờ qua, chia nhỏ thì qua.
		if err != nil && p.WithRaw && s.size > 1 && tooBig(err) {
			s.size /= 2
			continue
		}
		if errors.Is(err, ErrQueryTimeout) && progressed {
			return partial(), nil
		}
		if err != nil {
			return SearchPage{}, err
		}
		progressed = true
		events = append(events, found...)
		if len(events) > p.Limit { // Có một sự kiện dư: còn trang sau.
			events = events[:p.Limit]
			end := events[p.Limit-1]
			next := Cursor{Time: end.Time, EventID: end.ID}
			if p.Basis == Received {
				next.Time = end.ReceivedAt
			}
			return SearchPage{Events: events, Next: next, SearchedTo: next.Time, Complete: true}, nil
		}
		if full { // Lát còn dòng chưa đọc: lô sau đọc tiếp dưới khoá cuối.
			upper = last
			continue
		}
		upper = Cursor{Time: sliceFrom}
		switch took := p.Clock().Sub(sliceStart); {
		case took < sliceFast && slice < p.To.Sub(p.From): // Trần này chặn tràn số khi nhân.
			slice *= sliceGrowth
		case took > sliceSlow:
			slice = max(slice/2, minSlice)
		}
		sliceFrom = time.Time{}
	}
	return SearchPage{Events: events, SearchedTo: p.From, Complete: true}, nil
}

// search giữ phần không đổi giữa các lô của một lượt tìm.
type search struct {
	view    *View
	params  map[string]string // Tham số chung: phạm vi, bộ lọc và giá trị của câu.
	basis   string            // Cột giờ đang lọc và sắp, tên cố định trong mã.
	filters string            // Nhóm, bản cài, loại.
	cond    string            // Điều kiện của câu, cho 1 khi dòng khớp.
	size    int               // Số khoá mỗi lô; giảm khi phản hồi quá to.
	raw     bool              // Câu chọn lần ghi đầu trả thêm cột raw.
}

// newSearch dựng phần không đổi của lượt tìm p trên lượt đọc v.
func newSearch(v *View, p SearchParams) *search {
	params := maps.Clone(v.base)
	filters := scopeFilters(params, p.Filter)
	// Lọc ở mức dòng là đủ cho cả hai câu: lần ghi đầu có giờ ghi kho nhỏ nhất, nên sự
	// kiện có một dòng trước mốc thì lần ghi đầu của nó cũng trước mốc.
	if !p.IngestBefore.IsZero() {
		filters = append(filters, "ingest_time < {ingest_before:DateTime64(3, 'UTC')}")
		params["ingest_before"] = p.IngestBefore.UTC().Format(storeTime)
	}
	cond := condition(p.Where, params)
	if p.Bucket != nil {
		cond += " AND " + p.Bucket.By.Equals(binder(params), p.Bucket.Value)
	}
	return &search{view: v, params: params, basis: p.Basis.column(), filters: strings.Join(filters, " AND "), cond: cond, size: p.Batch, raw: p.WithRaw}
}

// scopeFilters trả điều kiện nhóm, bản cài và loại của f, và ghi giá trị vào params.
// Khoảng giờ do bên gọi tự thêm vì mỗi lát một khác.
func scopeFilters(params map[string]string, f Filter) []string {
	filters := []string{inScope}
	if f.Agent != uuid.Nil {
		filters = append(filters, "agent_id = {agent:UUID}")
		params["agent"] = f.Agent.String()
	}
	if f.ClassUID != 0 {
		filters = append(filters, "class_uid = {class:UInt32}")
		params["class"] = strconv.FormatUint(uint64(f.ClassUID), 10)
	}
	return filters
}

// condition trả điều kiện của câu đã dịch, "1" khi where nil. Giá trị người dùng gõ chỉ
// đi qua params.
func condition(where *pipe.Program, params map[string]string) string {
	if where == nil {
		return "1"
	}
	return where.Where(binder(params))
}

// secondsLeft đổi giờ kho phải dừng cancel thành max_execution_time của một câu, tính
// từ now. cancel rỗng trả 0 (hạn của tài khoản). ok false khi còn chưa tới một giây:
// max_execution_time tính bằng giây tròn, 0 là không giới hạn.
func secondsLeft(cancel, now time.Time) (seconds int, ok bool) {
	if cancel.IsZero() {
		return 0, true
	}
	left := cancel.Sub(now)
	if left < time.Second {
		return 0, false
	}
	return min(int(left/time.Second), maxQuerySeconds), true
}

// batch chạy một lô: các dòng khớp có giờ từ sliceFrom và khoá dưới upper. left trả
// hạn kho cho câu sắp gửi (0 là hạn của tài khoản) và false khi lượt đã hết giờ; lô gọi
// nó trước mỗi câu trong hai câu của mình.
//
// Trả sự kiện của lô theo thứ tự danh sách; full true khi lát còn dòng chưa đọc dưới
// khoá last. Lỗi ErrQueryTimeout khi hết giờ trước một câu hoặc kho dừng câu đó.
func (s *search) batch(ctx context.Context, sliceFrom time.Time, upper Cursor, left func() (int, bool)) (events []Event, full bool, last Cursor, err error) {
	params := maps.Clone(s.params)
	params["slice_from"] = sliceFrom.UTC().Format(storeTime)
	params["limit"] = strconv.Itoa(s.size)
	window := s.basis + " >= {slice_from:DateTime64(3, 'UTC')}"
	if upper.EventID == "" {
		params["upper_time"] = upper.Time.UTC().Format(storeTime)
		window += " AND " + s.basis + " < {upper_time:DateTime64(3, 'UTC')}"
	} else {
		window += keyBound(params, s.basis, "<", "upper", upper)
	}
	order := " ORDER BY " + s.basis + " DESC, event_id DESC"

	seconds, ok := left()
	if !ok {
		return nil, false, Cursor{}, ErrQueryTimeout
	}
	keys, err := readRowsWithin[storeRow](ctx, s.view.store, eligibleSQL+`
SELECT event_id, toUnixTimestamp64Milli(time) AS time_ms, toUnixTimestamp64Milli(received_at) AS received_at_ms
FROM eligible WHERE `+s.filters+" AND "+window+" AND "+s.cond+order+`
LIMIT {limit:UInt32} FORMAT JSONEachRow`, params, s.size, seconds, maxStoreResponse)
	if err != nil || len(keys) == 0 {
		return nil, false, Cursor{}, err
	}

	ids, times := make([]string, 0, len(keys)), make([]string, 0, len(keys))
	seen := make(map[string]bool, len(keys))
	for _, key := range keys {
		if seen[key.EventID] {
			continue // Bản sao: cùng ID thì cùng giờ phát sinh.
		}
		seen[key.EventID] = true
		ids = append(ids, "'"+key.EventID+"'") // ID do view của kho tính, là hex.
		times = append(times, "'"+utcMilli(key.TimeMS).Format(storeTime)+"'")
	}
	params["ids"] = "[" + strings.Join(ids, ",") + "]"
	params["times"] = "[" + strings.Join(times, ",") + "]"

	// Lô đầy thì chỉ nhận bản thắng từ khoá cuối trở lên: bản thắng có khoá thấp hơn
	// (chỉ xảy ra khi lọc theo giờ nhận) để lô sau trả, nếu không con trỏ nhảy qua các
	// sự kiện chưa đọc.
	if full = len(keys) == s.size; full {
		end := keys[len(keys)-1]
		last = Cursor{Time: utcMilli(end.TimeMS), EventID: end.EventID}
		if s.basis == Received.column() {
			last.Time = utcMilli(end.ReceivedMS)
		}
		window += keyBound(params, s.basis, ">=", "lower", last)
	}
	// Câu lấy khoá đã ăn một phần hạn: gửi lại số cũ thì kho được chạy quá hạn của lượt,
	// ctx hết trước và những gì đã tìm được bị bỏ thay vì trả dở.
	if seconds, ok = left(); !ok {
		return nil, false, Cursor{}, ErrQueryTimeout
	}
	rows, err := readRowsWithin[storeRow](ctx, s.view.store,
		eligibleSQL+firstWriteSQL(pickedSource, "matched AND "+s.filters+" AND "+window,
			rawColumn(s.raw), extraColumn{name: "matched", expr: s.cond})+ // Cột sau chỉ để lọc, không ra kết quả.
			order+" FORMAT JSONEachRow", params, len(ids), seconds, maxStoreResponse)
	if err != nil {
		return nil, false, Cursor{}, err
	}
	for _, row := range rows {
		event, err := row.event()
		if err != nil {
			return nil, false, Cursor{}, err
		}
		events = append(events, event)
	}
	return events, full, last, nil
}
