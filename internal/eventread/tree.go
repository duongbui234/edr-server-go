package eventread

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Cây tiến trình (LLD 9.9 mục 9): một tiến trình "sinh ra" tiến trình khác, và chuỗi đó
// cho người trực biết vì sao một lệnh đáng ngờ được chạy, ví dụ Word mở cmd.exe rồi cmd.exe
// chạy certutil. Windows dùng lại PID (số hiệu tiến trình) ngay khi tiến trình cũ kết thúc,
// nên nối cha con bằng PID một mình là nối nhầm; ở đây mỗi liên kết còn phải khớp về giờ.

// ErrNoProcess báo sự kiện không gắn tiến trình nào (đăng nhập, tạo dịch vụ...), nên không
// có cây để dựng.
var ErrNoProcess = errors.New("sự kiện không gắn tiến trình nào")

const (
	treeUpLevels   = 10    // Số tầng cha nhiều nhất phải tìm.
	treeDownLevels = 3     // Số tầng con nhiều nhất được hiện.
	treeMaxNodes   = 200   // Số nút nhiều nhất của một cây, kể cả nút cha chỉ biết PID.
	treeCandidates = 1_000 // Số sự kiện ứng viên nhiều nhất của một câu (LIMIT).
	treeCmdLine    = 2_048 // Số ký tự dòng lệnh nhiều nhất của một nút.
	// maxTreeResponse là trần byte của một câu. Cao hơn maxStoreResponse vì 1.000 dòng lệnh
	// dài 2.048 ký tự, sau khi JSON thoát ký tự, có thể vượt 4 MiB.
	maxTreeResponse = 16 << 20
	// exactWindow là khoảng quanh giờ tạo của cha (do con ghi) để tìm lần khởi chạy của nó:
	// giờ phát sinh của sự kiện khởi chạy có thể lệch giờ tạo một ít.
	exactWindow = 5 * time.Minute

	processClass      = 1007 // OCSF Process Activity.
	activityLaunch    = 1    // Khởi chạy tiến trình.
	activityTerminate = 2    // Tiến trình kết thúc.
	statusFailure     = 2    // status_id của lần khởi chạy bị chặn ứng dụng từ chối; lần chạy thường là 0.
)

// treeWindows là các cửa sổ lùi từ giờ con ra đời để tìm lần khởi chạy của cha: phần lớn
// cha ra đời trong một giờ, nên chỉ khi không thấy mới đọc rộng hơn.
var treeWindows = [...]time.Duration{time.Hour, 24 * time.Hour, 7 * 24 * time.Hour}

// ParentLink là cách một nút được nối với nút cha.
type ParentLink uint8

const (
	// NoParent là nút trên cùng: không có nút cha trong cây.
	NoParent ParentLink = iota
	// LinkExact khớp cả PID lẫn giờ tạo của cha.
	LinkExact
	// LinkInferred suy đoán: lần khởi chạy gần nhất có PID đó trước khi con ra đời.
	LinkInferred
	// LinkMissing: biết PID của cha nhưng không có sự kiện khởi chạy của nó.
	LinkMissing
	// LinkNotSearched: biết PID của cha nhưng chưa tìm, vì quá số tầng hoặc hết giờ.
	LinkNotSearched
)

// ProcessNode là một tiến trình trong cây. Nút chỉ biết PID (không có sự kiện khởi chạy)
// có EventID rỗng.
type ProcessNode struct {
	ID        string     // Chỉ có nghĩa trong cây này.
	ParentID  string     // ID nút cha; rỗng ở nút trên cùng.
	Link      ParentLink // Cách nối với nút cha.
	PID       int64      // Số hiệu tiến trình của Windows.
	StartedAt time.Time  // Giờ tạo tiến trình; rỗng khi không có sự kiện khởi chạy.
	EndedAt   time.Time  // Giờ kết thúc; rỗng khi chưa thấy sự kiện kết thúc.
	Name      string     // Tên tệp chạy.
	Path      string     // Đường dẫn tệp chạy.
	CmdLine   string     // Dòng lệnh, cắt ở treeCmdLine ký tự.
	User      string     // Tài khoản chạy.
	EventID   string     // Sự kiện khởi chạy, để mở chi tiết.
	EventTime time.Time  // Giờ phát sinh của sự kiện khởi chạy.
	Blocked   bool       // Chặn ứng dụng không cho chạy: chưa bao giờ chạy, nên không có con và không có giờ kết thúc.
}

// ProcessTree là cây quanh một sự kiện.
type ProcessTree struct {
	Nodes     []ProcessNode // Cha đứng trước con.
	Focus     string        // ID nút của tiến trình gắn với sự kiện đang xem.
	Truncated bool          // Còn tiến trình con chưa hiện.
	Complete  bool          // false: hết giờ, còn tầng chưa tìm.
}

// TreeParams là một lượt dựng cây.
type TreeParams struct {
	Focus  Ref              // Sự kiện đang xem, kèm giờ phát sinh.
	Cancel time.Time        // Giờ kho phải dừng câu đang chạy; hết giờ thì trả phần đã dựng.
	Clock  func() time.Time // Đồng hồ cho hạn trên, gọi một lần trước mỗi câu; nil là time.Now.
}

// processRow là một lần khởi chạy hoặc kết thúc tiến trình đọc từ kho.
type processRow struct {
	EventID    string `json:"event_id"`    // ID logic của sự kiện.
	TimeMS     int64  `json:"time_ms"`     // Giờ phát sinh, mili giây Unix.
	ActivityID uint16 `json:"activity_id"` // 1 khởi chạy, 2 kết thúc.
	StatusID   uint32 `json:"status_id"`   // Kết quả OCSF; 2 ở lần khởi chạy là bị chặn (LLD 9.4 mục 8.2).
	PID        int64  `json:"pid"`         // PID của tiến trình.
	CreatedMS  int64  `json:"created_ms"`  // Giờ tạo tiến trình; 0 khi nguồn không ghi.
	ParentPID  int64  `json:"parent_pid"`  // PID tiến trình cha; 0 khi không có.
	// ParentCreatedMS là giờ tạo của cha do chính sự kiện này ghi; 0 khi Agent không gửi.
	ParentCreatedMS int64  `json:"parent_created_ms"`
	Name            string `json:"name"`      // Tên tệp chạy.
	Path            string `json:"path"`      // Đường dẫn tệp chạy.
	CmdLine         string `json:"cmd_line"`  // Dòng lệnh đã cắt.
	User            string `json:"user_name"` // Tài khoản chạy.
}

// born là giờ tiến trình ra đời: giờ tạo Agent ghi, không có thì giờ của sự kiện khởi chạy.
func (r processRow) born() int64 {
	if r.CreatedMS > 0 {
		return r.CreatedMS
	}
	return r.TimeMS
}

// blocked báo r là một lần chạy bị chặn. Windows đã cấp PID cho nó rồi thu lại ngay, nên nó không phải cha của
// tiến trình nào, và tiến trình giữ PID đó từ trước chắc chắn đã kết thúc.
func (r processRow) blocked() bool {
	return r.ActivityID == activityLaunch && r.StatusID == statusFailure
}

// node dựng nút của một lần khởi chạy. ID gồm PID và giờ ra đời, nên hai sự kiện khởi chạy
// gửi lại của cùng một tiến trình thành một nút. Lần bị chặn có tiền tố riêng, để không che
// mất một tiến trình thật trùng cả PID lẫn giờ.
func (r processRow) node() ProcessNode {
	prefix := "p"
	if r.blocked() {
		prefix = "b"
	}
	return ProcessNode{
		ID:  prefix + strconv.FormatInt(r.PID, 10) + "-" + strconv.FormatInt(r.born(), 10),
		PID: r.PID, StartedAt: utcMilli(r.born()), Blocked: r.blocked(),
		Name: r.Name, Path: r.Path, CmdLine: r.CmdLine, User: r.User,
		EventID: r.EventID, EventTime: utcMilli(r.TimeMS),
	}
}

// treeSQL là câu của một tầng (LLD 9.9 mục 9.2). cand lấy khoá các sự kiện tiến trình trong
// phạm vi của người xem: của chính các PID (khởi chạy, kết thúc) và, khi children, của con
// chúng. Lên cha thì gần con nhất trước, xuống con thì sớm nhất trước, để LIMIT giữ đúng
// phần cần. first_write chọn lần ghi đầu trên mọi nhóm như mọi đường đọc; câu cuối lọc nhóm
// lại trên bản thắng.
var treeSQL = eligibleSQL + `, cand AS (
    SELECT event_id, time FROM eligible
    WHERE ` + inScope + ` AND agent_id = {agent:UUID} AND class_uid = ` + strconv.Itoa(processClass) + `
        AND time >= {from:DateTime64(3, 'UTC')} AND time < {to:DateTime64(3, 'UTC')}
        AND (process_pid IN {pids:Array(Int64)} OR ({children:Bool} AND parent_pid IN {pids:Array(Int64)}))
    -- Bản gửi lại cũng là một dòng: không gộp thì chúng chiếm chỗ trong LIMIT, sự kiện
    -- thật bị cắt mà số sự kiện đọc được vẫn dưới trần nên cây không báo là bị cắt.
    GROUP BY event_id, time
    ORDER BY if({children:Bool}, 1, -1) * toUnixTimestamp64Milli(time)
    LIMIT ` + strconv.Itoa(treeCandidates) + `
), first_write AS (
    SELECT event_id, argMin(tuple(group_id, time, activity_id, raw, status_id), tuple(received_at, ingest_time, ingest_attempt_id)) AS w
    FROM eligible
    WHERE time IN (SELECT time FROM cand) AND event_id IN (SELECT event_id FROM cand)
    GROUP BY event_id
)
SELECT event_id, toUnixTimestamp64Milli(w.2) AS time_ms, w.3 AS activity_id, w.5 AS status_id,
    JSONExtractInt(w.4, 'process', 'pid') AS pid,
    JSONExtractInt(w.4, 'process', 'created_time') AS created_ms,
    JSONExtractInt(w.4, 'process', 'parent_process', 'pid') AS parent_pid,
    JSONExtractInt(w.4, 'process', 'parent_process', 'created_time') AS parent_created_ms,
    JSONExtractString(w.4, 'process', 'name') AS name,
    JSONExtractString(w.4, 'process', 'file', 'path') AS path,
    substringUTF8(JSONExtractString(w.4, 'process', 'cmd_line'), 1, ` + strconv.Itoa(treeCmdLine) + `) AS cmd_line,
    JSONExtractString(w.4, 'process', 'user', 'name') AS user_name
FROM first_write
WHERE {all_groups:Bool} OR w.1 IN {groups:Array(UUID)}
ORDER BY time_ms, event_id
FORMAT JSONEachRow`

// treeWalk giữ phần không đổi giữa các câu của một lượt dựng cây.
type treeWalk struct {
	view   *View
	agent  string           // Bản cài của sự kiện đang xem; cây không đi qua ranh giới đó.
	cancel time.Time        // Hạn của cả lượt.
	clock  func() time.Time // Đồng hồ của hạn.
}

// rows đọc một câu: sự kiện của pids phát sinh trong [from, to), thêm con của chúng khi
// children. Trả theo (giờ, khởi chạy trước kết thúc). Hết giờ thì trả ErrQueryTimeout.
func (w *treeWalk) rows(ctx context.Context, pids []int64, children bool, from, to time.Time) ([]processRow, error) {
	seconds, ok := secondsLeft(w.cancel, w.clock())
	if !ok {
		return nil, ErrQueryTimeout
	}
	list := make([]string, len(pids))
	for i, pid := range pids {
		list[i] = strconv.FormatInt(pid, 10)
	}
	params := maps.Clone(w.view.base)
	params["agent"] = w.agent
	params["from"], params["to"] = from.UTC().Format(storeTime), to.UTC().Format(storeTime)
	params["pids"] = "[" + strings.Join(list, ",") + "]"
	params["children"] = strconv.FormatBool(children)
	rows, err := readRowsWithin[processRow](ctx, w.view.store, treeSQL, params, treeCandidates, seconds, maxTreeResponse)
	if err != nil {
		return nil, err
	}
	// Cùng mili giây thì coi kết thúc đến sau khởi chạy.
	slices.SortStableFunc(rows, func(a, b processRow) int {
		return cmp.Or(cmp.Compare(a.TimeMS, b.TimeMS), cmp.Compare(a.ActivityID, b.ActivityID))
	})
	return rows, nil
}

// launchOf tìm lần khởi chạy của tiến trình giữ PID pid lúc before, đọc cửa sổ gần trước.
// found false khi không có sự kiện khởi chạy, hoặc tiến trình gần nhất mang PID đó đã kết
// thúc trước before (nó là tiến trình khác, lần khởi chạy cũ hơn càng không phải), hoặc
// lần gần nhất PID đó được cấp là một lần chạy bị chặn.
func (w *treeWalk) launchOf(ctx context.Context, pid int64, before time.Time) (row processRow, found bool, err error) {
	to := before.Add(time.Millisecond) // Cận trên mở: lấy cả sự kiện đúng lúc before.
	for _, window := range treeWindows {
		from := before.Add(-window)
		rows, err := w.rows(ctx, []int64{pid}, false, from, to)
		if err != nil {
			return processRow{}, false, err
		}
		for i := len(rows) - 1; i >= 0; i-- { // Mới nhất trước.
			r := rows[i]
			if r.PID != pid || r.born() > before.UnixMilli() {
				continue
			}
			switch {
			case r.ActivityID == activityTerminate && r.TimeMS < before.UnixMilli():
				return processRow{}, false, nil
			case r.blocked():
				return processRow{}, false, nil
			case r.ActivityID == activityLaunch:
				return r, true, nil
			}
		}
		to = from
	}
	return processRow{}, false, nil
}

// parentOf tìm lần khởi chạy của cha: tiến trình mang PID pid, sinh ra con lúc born. createdMS
// là giờ tạo của cha do con ghi; 0 là Agent không gửi, khi đó đoán theo PID và giờ (launchOf).
// Trả LinkExact khi khớp cả giờ tạo, LinkInferred khi đoán, LinkMissing (row rỗng) khi không
// có; lỗi như rows.
//
// Đã biết giờ tạo mà không thấy đúng nó thì không đoán rộng hơn: mọi lần khởi chạy khác của
// PID đó là tiến trình khác. Riêng lần khởi chạy không ghi giờ tạo thì không loại được.
func (w *treeWalk) parentOf(ctx context.Context, pid int64, born time.Time, createdMS int64) (processRow, ParentLink, error) {
	if createdMS <= 0 {
		row, found, err := w.launchOf(ctx, pid, born)
		if err != nil || !found {
			return processRow{}, LinkMissing, err
		}
		return row, LinkInferred, nil
	}
	created := utcMilli(createdMS)
	rows, err := w.rows(ctx, []int64{pid}, false, created.Add(-exactWindow), created.Add(exactWindow+time.Millisecond))
	if err != nil {
		return processRow{}, LinkMissing, err
	}
	var guess processRow
	link := LinkMissing
	for _, r := range rows { // Theo giờ tăng dần, nên lần đoán cuối cùng là bản gần con nhất.
		switch {
		case r.PID != pid:
		case r.ActivityID == activityTerminate && r.TimeMS < born.UnixMilli():
			guess, link = processRow{}, LinkMissing // Tiến trình đoán được đã kết thúc trước khi con ra đời.
		case r.blocked():
			if r.born() <= born.UnixMilli() {
				guess, link = processRow{}, LinkMissing // Như trên: PID đã được cấp lại cho lần chạy bị chặn.
			}
		case r.ActivityID != activityLaunch:
		case r.CreatedMS == createdMS:
			return r, LinkExact, nil
		case r.CreatedMS == 0 && r.born() <= born.UnixMilli():
			guess, link = r, LinkInferred
		}
	}
	return guess, link, nil
}

// focusOf đọc tiến trình của sự kiện đang xem từ JSON OCSF: class 1007 thì là process,
// loại khác là tiến trình đã gây ra sự kiện (actor.process). launch true khi chính sự kiện
// là lần khởi chạy, kể cả lần bị chặn, khi đó row đủ để dựng nút. pid 0 là sự kiện không
// gắn tiến trình.
func focusOf(e Event) (row processRow, pid int64, launch bool, err error) {
	var doc struct {
		ActivityID uint16 `json:"activity_id"`
		Process    struct {
			PID         int64  `json:"pid"`
			CreatedTime int64  `json:"created_time"`
			Name        string `json:"name"`
			CmdLine     string `json:"cmd_line"`
			File        struct {
				Path string `json:"path"`
			} `json:"file"`
			User struct {
				Name string `json:"name"`
			} `json:"user"`
			Parent struct {
				PID         int64 `json:"pid"`
				CreatedTime int64 `json:"created_time"`
			} `json:"parent_process"`
		} `json:"process"`
		Actor struct {
			Process struct {
				PID int64 `json:"pid"`
			} `json:"process"`
		} `json:"actor"`
	}
	if err := json.Unmarshal([]byte(e.Raw), &doc); err != nil {
		return processRow{}, 0, false, fmt.Errorf("đọc tiến trình của sự kiện: %w", err)
	}
	if e.ClassUID != processClass {
		return processRow{}, max(doc.Actor.Process.PID, 0), false, nil
	}
	p := doc.Process
	cmdLine := []rune(p.CmdLine)
	row = processRow{
		EventID: e.ID, TimeMS: e.Time.UnixMilli(), ActivityID: doc.ActivityID, StatusID: e.StatusID,
		PID: p.PID, CreatedMS: p.CreatedTime, ParentPID: p.Parent.PID, ParentCreatedMS: p.Parent.CreatedTime,
		Name: p.Name, Path: p.File.Path, User: p.User.Name,
		CmdLine: string(cmdLine[:min(len(cmdLine), treeCmdLine)]),
	}
	return row, max(p.PID, 0), doc.ActivityID == activityLaunch, nil
}

// treeParent là một nút đang chờ tìm con ở tầng dưới.
type treeParent struct {
	index   int    // Vị trí của nút trong ProcessTree.Nodes.
	pid     int64  // PID mà con ghi là cha.
	born    int64  // Con phải ra đời từ giờ này, mili giây.
	eventID string // Sự kiện khởi chạy của nút, để không coi nó là lần dùng lại PID.
	created int64  // Giờ tạo Agent ghi cho nút, để so với giờ tạo của cha ở con; 0 khi không có.
	// launched true khi born lấy từ sự kiện khởi chạy; false khi chỉ biết tiến trình đã chạy
	// lúc born (giờ của sự kiện đang xem).
	launched bool
}

// childOf báo r có phải lần khởi chạy con của tiến trình p không, và liên kết chắc tới đâu.
// end, reused là kết quả của endOf cho p.
func childOf(r processRow, p treeParent, end int64, reused bool) (ParentLink, bool) {
	if r.ActivityID != activityLaunch || r.ParentPID != p.pid || r.PID <= 0 {
		return NoParent, false
	}
	if r.ParentCreatedMS > 0 {
		// Hai bên đều ghi giờ tạo: chỉ giờ đó quyết định, trùng PID không đủ.
		if p.created > 0 {
			return LinkExact, r.ParentCreatedMS == p.created
		}
		// Không so được từng mili giây. Cha của r ra đời sau lúc p chắc chắn đã chạy, hoặc
		// cách xa lần khởi chạy của p, thì là tiến trình khác dùng lại PID.
		window := exactWindow.Milliseconds()
		if (!p.launched && r.ParentCreatedMS > p.born) ||
			(p.launched && (r.ParentCreatedMS > p.born+window || r.ParentCreatedMS < p.born-window)) {
			return NoParent, false
		}
	}
	// Suy đoán: con ra đời khi cha còn giữ PID.
	if r.born() < p.born || (end != 0 && (r.born() > end || (reused && r.born() == end))) {
		return NoParent, false
	}
	return LinkInferred, true
}

// endOf tìm lúc tiến trình p thôi giữ PID: nó kết thúc (reused false), hoặc PID đã được cấp
// cho tiến trình khác (reused true). end 0 là chưa thấy gì. rows theo thứ tự giờ.
func endOf(rows []processRow, p treeParent) (end int64, reused bool) {
	for _, r := range rows {
		if r.PID != p.pid || r.TimeMS < p.born || r.EventID == p.eventID {
			continue
		}
		if r.ActivityID == activityTerminate {
			return r.TimeMS, false
		}
		if r.born() > p.born {
			return r.born(), true
		}
	}
	return 0, false
}

// ProcessTree dựng cây quanh sự kiện p.Focus: lên tối đa 10 tầng cha, xuống 3 tầng con,
// 200 nút. Mọi câu đọc đi qua cùng phạm vi chặn, hạn lưu và phạm vi nhóm của lượt đọc.
//
// Trả ErrNotFound khi sự kiện không đọc được, ErrNoProcess khi nó không gắn tiến trình,
// ErrQueryTimeout khi hết giờ trước khi dựng được nút nào; lỗi khác là lỗi của kho hay ctx.
// Hết giờ sau đó không phải lỗi: cây trả về có Complete false.
func (v *View) ProcessTree(ctx context.Context, p TreeParams) (ProcessTree, error) {
	if p.Clock == nil {
		p.Clock = time.Now
	}
	events, err := v.ByRefs(ctx, []Ref{p.Focus}, true)
	if err != nil {
		return ProcessTree{}, err
	}
	if len(events) == 0 {
		return ProcessTree{}, ErrNotFound
	}
	row, pid, launch, err := focusOf(events[0])
	if err != nil {
		return ProcessTree{}, err
	}
	if pid == 0 {
		return ProcessTree{}, ErrNoProcess
	}
	w := &treeWalk{view: v, agent: events[0].AgentID, cancel: p.Cancel, clock: p.Clock}

	// Nút của sự kiện đang xem. born là giờ mà con của nó phải ra đời sau đó.
	born := events[0].Time
	if !launch {
		found := false
		if row, found, err = w.launchOf(ctx, pid, born); err != nil {
			return ProcessTree{}, err
		}
		launch = found
	}
	focus := ProcessNode{ID: "p" + strconv.FormatInt(pid, 10), PID: pid}
	// root là nút đang xem khi tìm con; parentPID, parentCreated là cha mà nó ghi.
	root := treeParent{pid: pid}
	var parentPID, parentCreated int64
	if launch {
		focus, born, parentPID, parentCreated = row.node(), utcMilli(row.born()), row.ParentPID, row.ParentCreatedMS
		root.eventID, root.created, root.launched = row.EventID, row.CreatedMS, true
	}
	root.born = born.UnixMilli()
	tree := ProcessTree{Focus: focus.ID, Complete: true}

	chain, err := w.ancestors(ctx, &tree, focus, born, parentPID, parentCreated)
	if err != nil {
		return ProcessTree{}, err
	}
	tree.Nodes = chain
	root.index = len(chain) - 1
	// Cận trên khi tìm con: tiến trình sống lâu sinh con bất cứ lúc nào tới giờ; thêm một
	// ngày cho đồng hồ Máy chạy nhanh.
	until := p.Focus.Time.Add(24 * time.Hour)
	if latest := v.now.Add(24 * time.Hour); latest.After(until) {
		until = latest
	}
	// Lần chạy bị chặn không có con: tiến trình ghi PID đó là cha đều là con của tiến trình dùng lại PID.
	if !focus.Blocked {
		if err := w.descendants(ctx, &tree, root, until); err != nil {
			return ProcessTree{}, err
		}
	}
	// Sau cùng: hình cây quan trọng hơn giờ kết thúc của cha khi giờ sắp hết.
	if err := w.endAncestors(ctx, &tree, root.index, until); err != nil {
		return ProcessTree{}, err
	}
	return tree, nil
}

// endAncestors ghi giờ kết thúc cho các nút cha đã tìm được, tức các nút đứng trước
// focus (chỉ số below) có sự kiện khởi chạy. Một câu đọc mọi sự kiện của các PID đó từ
// khi nút già nhất ra đời tới until. Hết giờ thì để trống và đặt tree.Complete false;
// trả lỗi của kho hay ctx.
func (w *treeWalk) endAncestors(ctx context.Context, tree *ProcessTree, below int, until time.Time) error {
	var (
		pids  []int64
		found []treeParent
		from  time.Time // Giờ ra đời sớm nhất trong các nút cha.
	)
	for index, node := range tree.Nodes[:below] {
		if node.EventID == "" { // Nút chỉ biết PID: không có tiến trình nào để nói đã kết thúc.
			continue
		}
		found = append(found, treeParent{index: index, pid: node.PID, born: node.StartedAt.UnixMilli(), eventID: node.EventID})
		if !slices.Contains(pids, node.PID) {
			pids = append(pids, node.PID)
		}
		if from.IsZero() || node.StartedAt.Before(from) {
			from = node.StartedAt
		}
	}
	if len(found) == 0 {
		return nil
	}
	rows, err := w.rows(ctx, pids, false, from, until)
	if errors.Is(err, ErrQueryTimeout) {
		tree.Complete = false
		return nil
	}
	if err != nil {
		return err
	}
	// Chạm trần thì câu đã bỏ các sự kiện cũ nhất: lần kết thúc còn thấy có thể thuộc một
	// tiến trình khác dùng lại PID, nên không ghi gì.
	if len(rows) == treeCandidates {
		return nil
	}
	for _, parent := range found {
		if end, reused := endOf(rows, parent); end != 0 && !reused {
			tree.Nodes[parent.index].EndedAt = utcMilli(end)
		}
	}
	return nil
}

// ancestors đi từ focus lên cha và trả chuỗi theo thứ tự cha trước con, focus đứng cuối.
// born là giờ focus ra đời; parentPID và parentCreated là PID (0 là không có) và giờ tạo (0 là
// Agent không gửi) của cha mà nó ghi. Chỗ dừng vì thiếu
// sự kiện, quá tầng hay hết giờ có một nút chỉ biết PID; hết giờ còn đặt tree.Complete false.
func (w *treeWalk) ancestors(ctx context.Context, tree *ProcessTree, focus ProcessNode, born time.Time, parentPID, parentCreated int64) ([]ProcessNode, error) {
	chain := []ProcessNode{focus} // Từ focus ngược lên; đảo lại trước khi trả.
	seen := map[string]bool{focus.ID: true}
	stop := NoParent // Lý do phải thêm nút chỉ biết PID; NoParent là chuỗi đã đi hết (PID cha bằng 0).
	for level := 0; parentPID > 0; level++ {
		if level == treeUpLevels {
			stop = LinkNotSearched
			break
		}
		row, link, err := w.parentOf(ctx, parentPID, born, parentCreated)
		if errors.Is(err, ErrQueryTimeout) {
			stop, tree.Complete = LinkNotSearched, false
			break
		}
		if err != nil {
			return nil, err
		}
		parent := row.node()
		if link == LinkMissing || seen[parent.ID] { // seen chặn dữ liệu sai tạo vòng tròn cha con.
			stop = LinkMissing
			break
		}
		seen[parent.ID] = true
		chain[len(chain)-1].ParentID, chain[len(chain)-1].Link = parent.ID, link
		chain = append(chain, parent)
		born, parentPID, parentCreated = utcMilli(row.born()), row.ParentPID, row.ParentCreatedMS
	}
	if stop != NoParent {
		top := &chain[len(chain)-1]
		placeholder := ProcessNode{ID: "above-" + top.ID, PID: parentPID}
		top.ParentID, top.Link = placeholder.ID, stop
		chain = append(chain, placeholder)
	}
	slices.Reverse(chain)
	return chain, nil
}

// descendants thêm tối đa ba tầng con của root vào tree. until là cận trên giờ phát sinh.
// Đọc dư một tầng để biết còn con chưa hiện và biết giờ kết thúc của tầng cuối.
func (w *treeWalk) descendants(ctx context.Context, tree *ProcessTree, root treeParent, until time.Time) error {
	seen := make(map[string]bool, len(tree.Nodes))
	for _, node := range tree.Nodes {
		seen[node.ID] = true
	}
	level := []treeParent{root}
	for depth := 1; depth <= treeDownLevels+1 && len(level) > 0; depth++ {
		var pids []int64
		from := level[0].born
		for _, parent := range level {
			from = min(from, parent.born)
			if !slices.Contains(pids, parent.pid) {
				pids = append(pids, parent.pid)
			}
		}
		rows, err := w.rows(ctx, pids, true, utcMilli(from), until)
		if errors.Is(err, ErrQueryTimeout) {
			tree.Complete = false
			return nil
		}
		if err != nil {
			return err
		}
		if len(rows) == treeCandidates {
			tree.Truncated = true
		}
		var next []treeParent
		for _, parent := range level {
			end, reused := endOf(rows, parent)
			if end != 0 && !reused {
				tree.Nodes[parent.index].EndedAt = utcMilli(end)
			}
			for _, r := range rows {
				link, ok := childOf(r, parent, end, reused)
				if !ok {
					continue
				}
				child := r.node()
				if seen[child.ID] {
					continue
				}
				if depth > treeDownLevels || len(tree.Nodes) >= treeMaxNodes {
					tree.Truncated = true
					break
				}
				seen[child.ID] = true
				child.ParentID, child.Link = tree.Nodes[parent.index].ID, link
				tree.Nodes = append(tree.Nodes, child)
				if child.Blocked {
					continue // Hiện để người trực thấy có người thử chạy, không tìm con của nó.
				}
				next = append(next, treeParent{index: len(tree.Nodes) - 1, pid: r.PID, born: r.born(), eventID: r.EventID,
					created: r.CreatedMS, launched: true})
			}
		}
		level = next
	}
	return nil
}
