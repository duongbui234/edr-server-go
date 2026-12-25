package eventread

import (
	"context"
	"errors"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
)

// ErrNotFound báo không có sự kiện nào đọc được với ID đã cho. Không nói rõ vì
// thiếu, bị chặn, hết hạn hay ngoài nhóm: phân biệt là để lộ sự tồn tại của sự
// kiện mà người hỏi không được xem.
var ErrNotFound = errors.New("không tìm thấy sự kiện")

// Scope là phạm vi nhóm được đọc. Giá trị rỗng không đọc được nhóm nào.
type Scope struct {
	All    bool        // Đọc mọi nhóm, dùng cho quản trị viên và Detection engine.
	Groups []uuid.UUID // Các nhóm được xem khi All là false.
}

// View là một lượt đọc: giờ, phạm vi chặn và phạm vi nhóm cố định cho mọi truy
// vấn của lượt, nên các truy vấn của cùng một lượt không lệch nhau.
type View struct {
	store *Store
	base  map[string]string // Tham số chung của mọi truy vấn; mỗi lần đọc chép ra bản riêng.
	now   time.Time         // Giờ của lượt đọc, cận trên khi tìm tiến trình con.
}

// Open mở một lượt đọc.
//
//   - store: kho đã nối ở NewStore.
//   - holds: phạm vi chặn lấy riêng cho lượt này bằng NewHolds.
//   - scope: nhóm được xem, lấy từ danh tính đã kiểm, không lấy từ nội dung yêu cầu.
//   - now: giờ của lượt đọc theo đồng hồ tiến trình, dùng để bỏ dòng hết hạn.
//
// Trả lỗi khi holds chưa dựng hoặc cũ quá MaxHoldsAge. Không chạm kho.
func Open(store *Store, holds Holds, scope Scope, now time.Time) (*View, error) {
	if err := holds.check(now); err != nil {
		return nil, err
	}
	groups := make([]string, 0, len(scope.Groups))
	for _, id := range scope.Groups {
		groups = append(groups, "'"+id.String()+"'")
	}
	return &View{store: store, now: now, base: map[string]string{
		"holds":      holds.param(),
		"now":        now.UTC().Format(storeTime),
		"skew_ms":    strconv.FormatInt(store.skew.Milliseconds(), 10),
		"all_groups": strconv.FormatBool(scope.All),
		"groups":     "[" + strings.Join(groups, ",") + "]",
	}}, nil
}

// inScope giữ dòng thuộc nhóm được xem. Lọc nhóm được áp cả ở bước tìm ứng viên
// lẫn trên lần ghi đầu: bản được trả về phải khớp ở cả hai, nên lọc sớm không
// bỏ sót nó.
const inScope = "({all_groups:Bool} OR group_id IN {groups:Array(UUID)})"

// TimeBasis chọn loại giờ dùng để lọc và sắp danh sách.
type TimeBasis uint8

const (
	// Occurred là giờ sự kiện phát sinh, theo đồng hồ của máy cài Agent.
	Occurred TimeBasis = iota
	// Received là giờ Agent Gateway nhận, theo đồng hồ server.
	Received
)

// column trả tên cột kho của loại giờ. Tên nằm cố định ở đây, nên không chuỗi
// nào từ người dùng đi vào phần chữ của câu SQL.
func (b TimeBasis) column() string {
	if b == Received {
		return "received_at"
	}
	return "time"
}

// Filter là bộ lọc danh sách. Khoảng giờ gồm From và không gồm To.
type Filter struct {
	Agent    uuid.UUID // Chỉ một bản cài; uuid.Nil là mọi bản cài.
	ClassUID uint32    // Chỉ một loại OCSF; 0 là mọi loại.
	Basis    TimeBasis // Loại giờ của From, To và thứ tự sắp.
	From, To time.Time // Bắt buộc có cả hai: danh sách không giới hạn giờ sẽ quét cả kho.
}

// Cursor là vị trí của sự kiện cuối trang trước: giờ theo Filter.Basis và ID để
// phá hoà khi cùng giờ. Giá trị rỗng nghĩa là đọc từ đầu, hoặc đã hết trang.
type Cursor struct {
	Time    time.Time
	EventID string
}

// Event là lần ghi đầu của một sự kiện, sau khi đã áp hợp đồng đọc.
type Event struct {
	ID          string    // ID logic (06.4 mục 2), 64 ký tự hex.
	AgentID     string    // UUID bản cài gửi sự kiện.
	Hostname    string    // Tên máy lúc sự kiện phát sinh, do Agent ghi.
	ClassUID    uint32    // Loại OCSF.
	StatusID    uint32    // Kết quả OCSF (thành công, thất bại...).
	OCSFVersion string    // Phiên bản OCSF của bản ghi.
	Time        time.Time // Giờ phát sinh, theo đồng hồ máy cài Agent.
	ReceivedAt  time.Time // Giờ Agent Gateway nhận.
	IngestedAt  time.Time // Giờ ghi kho của lần ghi đầu.
	Raw         string    // JSON OCSF đầy đủ, chỉ ByID, ByRefs và Search khi được yêu cầu trả. Còn trường nội bộ: bên gọi phải chiếu lại trước khi đưa ra ngoài.

	// QuarantineItem là mã mục cách ly mà sự kiện nói tới (edr.item_id), do Agent gửi. Chỉ ByID và ByRefs trả; rỗng khi
	// sự kiện không nói tới mục nào. Page và Search không trả, vì lấy nó phải đọc JSON của mọi dòng ứng viên.
	QuarantineItem string
}

// event đổi một dòng kho thành Event. Trả lỗi khi dòng thiếu ID hoặc giờ ghi
// kho: dòng như vậy không thể do view của kho sinh ra, nên cả lượt đọc bị coi
// là hỏng thay vì trả dữ liệu sai.
func (r storeRow) event() (Event, error) {
	if !eventsearchcontract.ValidEventID(r.EventID) || r.IngestMS == 0 {
		return Event{}, errBadRow
	}
	return Event{
		ID: r.EventID, AgentID: r.AgentID, Hostname: r.Hostname,
		ClassUID: r.ClassUID, StatusID: r.StatusID, OCSFVersion: r.OCSFVersion,
		Time: utcMilli(r.TimeMS), ReceivedAt: utcMilli(r.ReceivedMS), IngestedAt: utcMilli(r.IngestMS),
		Raw: r.Raw, QuarantineItem: r.QuarantineItem,
	}, nil
}

// errBadRow là dòng kho không thành sự kiện được. Đọc lại vẫn nguyên như vậy (Broken).
var errBadRow = errors.New("dòng ClickHouse thiếu ID hoặc giờ ghi")

// utcMilli đổi số mili giây Unix của kho thành giờ UTC.
func utcMilli(ms int64) time.Time { return time.UnixMilli(ms).UTC() }

// Page trả một trang sự kiện khớp f, mới nhất trước.
//
//   - after: Cursor mà lần gọi trước trả, hoặc rỗng cho trang đầu.
//   - limit: số sự kiện tối đa của trang, từ 1 trở lên.
//
// Cursor trả về rỗng khi đã hết. Trang ngắn hơn limit luôn là trang cuối. Lỗi là
// lỗi của kho hoặc của ctx; khi lỗi không trả sự kiện nào.
func (v *View) Page(ctx context.Context, f Filter, after Cursor, limit int) ([]Event, Cursor, error) {
	if limit < 1 {
		return nil, Cursor{}, errors.New("cỡ trang phải từ 1")
	}
	params := maps.Clone(v.base)
	where := []string{inScope}
	if f.Agent != uuid.Nil {
		where = append(where, "agent_id = {agent:UUID}")
		params["agent"] = f.Agent.String()
	}
	if f.ClassUID != 0 {
		where = append(where, "class_uid = {class:UInt32}")
		params["class"] = strconv.FormatUint(uint64(f.ClassUID), 10)
	}
	basis := f.Basis.column()
	where = append(where, basis+" >= {from:DateTime64(3, 'UTC')} AND "+basis+" < {to:DateTime64(3, 'UTC')}")
	params["from"], params["to"] = f.From.UTC().Format(storeTime), f.To.UTC().Format(storeTime)

	// Đọc dư một dòng để biết còn trang sau hay không.
	rows, err := v.readNewest(ctx, params, strings.Join(where, " AND "), basis, limit+1, after)
	if err != nil {
		return nil, Cursor{}, err
	}
	events := make([]Event, 0, len(rows))
	for _, row := range rows {
		e, err := row.event()
		if err != nil {
			return nil, Cursor{}, err
		}
		events = append(events, e)
	}
	if len(events) <= limit {
		return events, Cursor{}, nil
	}
	events = events[:limit]
	last := events[limit-1] // Mốc là dòng cuối đã trả, không phải dòng đọc dư.
	next := Cursor{Time: last.Time, EventID: last.ID}
	if f.Basis == Received {
		next.Time = last.ReceivedAt
	}
	return events, next, nil
}

// ByID trả một sự kiện kèm JSON OCSF đầy đủ. id là ID logic 64 ký tự hex. Trả
// ErrNotFound khi không có dòng nào đọc được, hoặc lỗi của kho.
func (v *View) ByID(ctx context.Context, id string) (Event, error) {
	params := maps.Clone(v.base)
	params["event"] = id
	// Một ID chỉ có vài dòng vật lý, nên không cần đọc theo cửa sổ.
	rows, err := v.store.query(ctx, chosenSQL(inScope+" AND event_id = {event:FixedString(64)}", rawColumn(true), quarantineColumn)+" FORMAT JSONEachRow", params, 1)
	if err != nil {
		return Event{}, err
	}
	if len(rows) == 0 {
		return Event{}, ErrNotFound
	}
	return rows[0].event()
}

// Ref chỉ một sự kiện đã biết trước ID và giờ phát sinh, ví dụ sự kiện mẫu của
// một cảnh báo.
type Ref struct {
	EventID string    // ID logic 64 ký tự hex. Bên gọi phải đã kiểm khuôn.
	Time    time.Time // Giờ phát sinh. Kho chỉ tìm ở đúng giờ này nên không phải quét cả bảng; sai giờ thì không thấy.
}

// ByRefs trả lần ghi đầu của các sự kiện trong refs mà lượt đọc được xem, không
// theo thứ tự nào. Sự kiện thiếu, đang chặn, hết hạn hay ngoài nhóm thì không có
// trong kết quả. Giờ chỉ thu hẹp chỗ tìm: các bản sao của một sự kiện có cùng
// giờ phát sinh, nên lần ghi đầu không bị sót (06.19 mục 6.4).
//
//   - refs: các sự kiện cần đọc; rỗng thì trả rỗng mà không chạm kho.
//   - withRaw: thêm JSON OCSF đầy đủ, chỉ cho chi tiết một sự kiện.
//
// Trả lỗi của kho hoặc của ctx; khi lỗi không trả sự kiện nào.
func (v *View) ByRefs(ctx context.Context, refs []Ref, withRaw bool) ([]Event, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	ids, times := make([]string, len(refs)), make([]string, len(refs))
	for i, ref := range refs {
		ids[i] = "'" + ref.EventID + "'" // ID đã kiểm là hex, không thoát được khỏi dấu nháy.
		times[i] = "'" + ref.Time.UTC().Format(storeTime) + "'"
	}
	params := maps.Clone(v.base)
	params["ids"] = "[" + strings.Join(ids, ",") + "]"
	params["times"] = "[" + strings.Join(times, ",") + "]"
	rows, err := v.store.query(ctx, pickedSQL(withRaw)+" FORMAT JSONEachRow", params, len(refs))
	if err != nil {
		return nil, err
	}
	events := make([]Event, 0, len(rows))
	for _, row := range rows {
		e, err := row.event()
		if err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, nil
}

// LastIngest trả giờ ghi kho của sự kiện mới nhất của một bản cài, để Console
// cho biết máy còn gửi dữ liệu hay không. Trả giờ rỗng của Go khi bản cài chưa
// có sự kiện nào đọc được, hoặc lỗi của kho.
func (v *View) LastIngest(ctx context.Context, agent uuid.UUID) (time.Time, error) {
	params := maps.Clone(v.base)
	params["agent"] = agent.String()
	rows, err := v.readNewest(ctx, params, inScope+" AND agent_id = {agent:UUID}", "ingest_time", 1, Cursor{})
	if err != nil || len(rows) == 0 {
		return time.Time{}, err
	}
	return utcMilli(rows[0].IngestMS), nil
}

// keyBound trả điều kiện SQL so khoá (basis, event_id) của dòng với mốc c bằng phép
// op ("<" hoặc ">="), và ghi giá trị của mốc vào params dưới tên bắt đầu bằng name.
// Vế thứ nhất lặp lại phép so theo giờ để kho bỏ qua được phần ngoài khoảng, vì so
// theo cặp không dùng được khoá sắp xếp của bảng.
func keyBound(params map[string]string, basis, op, name string, c Cursor) string {
	params[name+"_time"] = c.Time.UTC().Format(storeTime)
	params[name+"_id"] = c.EventID
	at := "{" + name + "_time:DateTime64(3, 'UTC')}"
	return " AND " + basis + " " + op[:1] + "= " + at +
		" AND (" + basis + ", event_id) " + op + " (" + at + ", {" + name + "_id:FixedString(64)})"
}

// chosenSQL trả câu chọn lần ghi đầu của mọi sự kiện khớp where, chưa có thứ
// tự, giới hạn và FORMAT. where là điều kiện SQL cố định đã dựng từ bộ lọc,
// được áp hai lần: để tìm ứng viên, rồi áp lại trên bản thắng, vì bản sao có thể
// khớp trong khi lần ghi đầu thì không. extras là các cột tính từ JSON OCSF, chỉ cho
// chi tiết: danh sách không trả chúng và đọc JSON của mọi ứng viên tốn bộ nhớ.
func chosenSQL(where string, extras ...extraColumn) string {
	return eligibleSQL + `, candidates AS (
    SELECT DISTINCT event_id FROM eligible WHERE ` + where + `
)` + firstWriteSQL("eligible WHERE event_id IN candidates", where, extras...)
}

// pickedSQL trả câu chọn lần ghi đầu của các sự kiện trong tham số ids, chỉ tìm
// ở các giờ phát sinh trong tham số times. Điều kiện giờ phải nằm ngay ở bước
// chọn lần ghi đầu: lọc theo event_id một mình không dùng được khoá sắp xếp của
// bảng, nên kho sẽ quét hết. withRaw thêm cả JSON OCSF.
func pickedSQL(withRaw bool) string {
	return eligibleSQL + firstWriteSQL(pickedSource, inScope, rawColumn(withRaw), quarantineColumn)
}

// pickedSource là nguồn của bước chọn lần ghi đầu khi đã biết ID và giờ phát sinh.
const pickedSource = `eligible WHERE time IN {times:Array(DateTime64(3, 'UTC'))} AND event_id IN {ids:Array(FixedString(64))}`

// extraColumn là một cột tính thêm trên lần ghi đầu của firstWriteSQL.
type extraColumn struct {
	name string // Bí danh của cột trong kết quả; rỗng là không thêm cột nào.
	expr string // Biểu thức trên các cột của eligible, tính trên đúng dòng thắng.
	out  bool   // Cột ra kết quả; false là chỉ để điều kiện cuối dùng.
}

// quarantineColumn là mã mục cách ly của sự kiện (LLD 9.4 mục 8.3); chuỗi rỗng khi JSON không có hoặc sai kiểu.
var quarantineColumn = extraColumn{name: "quarantine_item", expr: "JSONExtractString(raw, 'edr', 'item_id')", out: true}

// rawColumn là cột JSON OCSF, chỉ thêm khi withRaw.
func rawColumn(withRaw bool) extraColumn {
	if !withRaw {
		return extraColumn{}
	}
	return extraColumn{name: "raw", expr: "raw", out: true}
}

// firstWriteSQL trả phần đuôi chung của chosenSQL và pickedSQL: chọn lần ghi đầu
// của mỗi event_id trên nguồn source (tên bảng tạm kèm điều kiện), rồi áp where
// lên bản thắng. extras là các cột tính thêm trên bản thắng; where được dùng tên của
// chúng, và cột nào có out thì đi tiếp ra kết quả.
func firstWriteSQL(source, where string, extras ...extraColumn) string {
	more, firstMore, output := "", "", ""
	position := 9 // Số cột cố định đứng đầu tuple; cột thêm đánh số tiếp từ đó.
	for _, extra := range extras {
		if extra.name == "" {
			continue // Bên gọi không cần cột này.
		}
		position++
		more += ", " + extra.expr
		firstMore += ", first." + strconv.Itoa(position) + " AS " + extra.name
		if extra.out {
			output += ", " + extra.name
		}
	}
	return `, first_write AS (
    SELECT event_id, argMin(
        tuple(agent_id, group_id, hostname, class_uid, status_id, ocsf_version, time, received_at, ingest_time` + more + `),
        tuple(received_at, ingest_time, ingest_attempt_id)) AS first
    FROM ` + source + ` GROUP BY event_id
), chosen AS (
    SELECT event_id, first.1 AS agent_id, first.2 AS group_id, first.3 AS hostname, first.4 AS class_uid,
           first.5 AS status_id, first.6 AS ocsf_version, first.7 AS time, first.8 AS received_at, first.9 AS ingest_time` + firstMore + `
    FROM first_write
)
SELECT event_id, agent_id, hostname, class_uid, status_id, ocsf_version,
    toUnixTimestamp64Milli(time) AS time_ms, toUnixTimestamp64Milli(received_at) AS received_at_ms,
    toUnixTimestamp64Milli(ingest_time) AS ingest_time_ms` + output + `
FROM chosen WHERE ` + where
}

const (
	// firstWindow là số dòng vật lý của cửa sổ đọc đầu tiên trong readNewest.
	// Trang lớn nhất của Event Search cần 201 sự kiện, nên 1.000 dòng đủ cho một
	// trang kể cả khi mỗi sự kiện có vài bản sao.
	firstWindow = 1_000
	// windowGrowth là số lần cửa sổ sau lớn hơn cửa sổ trước, để vượt nhanh
	// qua một đoạn toàn bản sao do phát lại.
	windowGrowth = 8
	// maxWindow là cửa sổ lớn nhất, giữ bộ nhớ dưới trần 256 MiB của tài khoản
	// edr_event_search. Đo trên 118 triệu dòng: câu chọn lần ghi đầu cần 145 MiB,
	// câu tìm mép 60 MiB nhờ max_bytes_before_remerge_sort trong edr-users.xml.
	maxWindow = 64_000
)

// readNewest trả tối đa want sự kiện mới nhất khớp where, theo thứ tự (basis,
// event_id) giảm dần và đứng sau mốc after. basis là tên cột giờ cố định trong
// mã; after rỗng nghĩa là đọc từ đầu; params là bản riêng của lượt gọi, được
// thêm khoá của cửa sổ.
//
// Chọn lần ghi đầu cho mọi sự kiện trong khoảng rồi mới lấy trang thì bộ nhớ
// tăng theo số sự kiện, và kho từ chối từ khoảng 180.000. Vì vậy hàm đọc theo
// cửa sổ: tìm khoá của dòng vật lý thứ N, rồi chỉ xét phần có khoá không nhỏ
// hơn khoá đó. Kết quả vẫn đúng như đọc cả khoảng: lần ghi đầu của một sự kiện
// cũng là một dòng vật lý, nên sự kiện có khoá trong cửa sổ chắc chắn nằm trong
// tập ứng viên. Cửa sổ toàn bản sao có thể cho ít sự kiện hơn want; khi đó hàm
// đọc tiếp từ cuối cửa sổ thay vì trả thiếu.
//
// Lỗi là lỗi của query, gồm cả quá hạn của ctx; khi lỗi không trả dòng nào.
func (v *View) readNewest(ctx context.Context, params map[string]string, where, basis string, want int, after Cursor) ([]storeRow, error) {
	order := " ORDER BY " + basis + " DESC, event_id DESC"
	// bound so khoá của dòng với mốc tên name bằng phép op (keyBound).
	bound := func(op, name string, c Cursor) string { return keyBound(params, basis, op, name, c) }

	var rows []storeRow
	for size := firstWindow; ; size = min(size*windowGrowth, maxWindow) {
		rest := where
		if after.EventID != "" {
			rest += bound("<", "after", after)
		}
		params["offset"] = strconv.Itoa(size - 1)
		edge, err := v.store.query(ctx, eligibleSQL+`
SELECT event_id, toUnixTimestamp64Milli(`+basis+`) AS time_ms FROM eligible WHERE `+rest+order+`
LIMIT 1 OFFSET {offset:UInt32} FORMAT JSONEachRow`, params, 1)
		if err != nil {
			return nil, err
		}
		window := rest
		if len(edge) == 1 {
			after = Cursor{Time: utcMilli(edge[0].TimeMS), EventID: edge[0].EventID} // Cửa sổ sau đọc tiếp từ mép này.
			window += bound(">=", "edge", after)
		}
		left := want - len(rows)
		params["limit"] = strconv.Itoa(left)
		part, err := v.store.query(ctx, chosenSQL(window)+order+" LIMIT {limit:UInt32} FORMAT JSONEachRow", params, left)
		if err != nil {
			return nil, err
		}
		rows = append(rows, part...)
		// Không có dòng thứ N nghĩa là cửa sổ đã phủ hết phần còn lại.
		if len(edge) == 0 || len(rows) >= want {
			return rows, nil
		}
	}
}
