package agentsim

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Tệp này là lúc một tệp được mở hay chạy trên Máy: chặn ứng dụng (LLD 9.4 mục 7 bước 11–13) và kiểm tệp vừa mở.

const (
	// blockWindow: sau lần bị chặn đầu, các lần thử cùng tệp trong khoảng này chỉ được đếm (Đ5).
	blockWindow = time.Minute
	// requestPoll: nhịp lệnh session đọc yêu cầu của run-program, open-file, và nhịp hai lệnh đó chờ trả lời.
	requestPoll = 100 * time.Millisecond
)

// AccessResult là việc xảy ra khi một tệp được mở hay chạy.
type AccessResult string

const (
	AccessAllowed     AccessResult = "allowed"     // Mở được, hoặc chương trình đã chạy.
	AccessBlocked     AccessResult = "blocked"     // Chặn ứng dụng không cho chạy; tệp ở nguyên chỗ cũ.
	AccessQuarantined AccessResult = "quarantined" // Tệp là mã độc và vừa bị cách ly.
	AccessNotFound    AccessResult = "not_found"   // Đường dẫn không dẫn tới tệp nào.
)

// FileAccess là kết quả một lần mở hay chạy tệp, cũng là JSON lệnh open-file và run-program in ra.
type FileAccess struct {
	Path       string       `json:"path"`                  // Đường dẫn người dùng gõ.
	RealPath   string       `json:"real_path,omitempty"`   // Tên thật, sau khi đi hết liên kết.
	Result     AccessResult `json:"result"`                // Một trong các hằng Access*.
	PID        uint32       `json:"pid,omitempty"`         // PID của lần chạy; 0 khi chỉ mở để đọc.
	SHA256     string       `json:"sha256,omitempty"`      // Mã băm của tệp; rỗng khi tệp bị khoá.
	BlockKind  string       `json:"block_kind,omitempty"`  // file hoặc sha256; chỉ có khi bị chặn.
	BlockValue string       `json:"block_value,omitempty"` // Mục policy đã chặn.
	ItemID     string       `json:"item_id,omitempty"`     // Mục cách ly; chỉ có khi vừa bị cách ly.
}

// access mở path như một người dùng trên Máy. Chạy chương trình thì xét chặn ứng dụng trước, vì chặn thắng cả ngoại lệ
// lẫn loại trừ; rồi kiểm tệp như lúc quét.
//
// Tham số:
//   - run: true khi tạo tiến trình từ tệp, false khi chỉ mở để đọc. Chặn chỉ xét lúc tạo tiến trình.
//
// Trả lỗi khi đọc, ghi tệp trạng thái lỗi.
func (g *fileGuard) access(ctx context.Context, path string, run bool) (FileAccess, error) {
	out := FileAccess{Path: path, Result: AccessNotFound}
	clean, err := cleanDiskPath(path)
	if err != nil {
		return out, nil // Tên Windows không mở được, như không có tệp.
	}
	node, err := resolvePath(ctx, g.st.db, clean)
	if isNotFound(err) || (err == nil && node.kind != diskFile) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.RealPath, out.SHA256 = node.path, node.hash()
	if run {
		out.PID = g.nextPID()
		match, err := blockingEntry(ctx, g.st.db, node)
		if err != nil {
			return out, err
		}
		if match != nil {
			out.Result, out.BlockKind, out.BlockValue = AccessBlocked, match.GetKind(), match.GetValue()
			g.blockedLaunch(ctx, launch{at: g.clock.Now(), pid: out.PID, image: node, match: match})
			return out, nil
		}
	}
	verdict, err := g.check(ctx, node.id)
	if err != nil {
		return out, err
	}
	if verdict.itemID != "" {
		out.Result, out.ItemID = AccessQuarantined, verdict.itemID
		return out, nil
	}
	out.Result = AccessAllowed
	if run {
		g.send(ctx, launch{at: g.clock.Now(), pid: out.PID, image: node}, 0)
	}
	return out, nil
}

// nextPID cấp PID cho một lần chạy thử.
func (g *fileGuard) nextPID() uint32 {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.lastPID += 4
	return g.lastPID
}

// launch là một lần tạo tiến trình.
type launch struct {
	at    time.Time                 // Giờ Máy.
	pid   uint32                    // PID của lần chạy; Windows cấp PID trước khi Agent quyết định chặn.
	image diskNode                  // Tệp được chạy.
	match *uplinkv1.AppBlockMatchV1 // Mục đã chặn, chưa có số lần; nil khi được chạy.
}

// blockedRun là một chương trình vừa bị chặn và đang trong blockWindow.
type blockedRun struct {
	since    time.Time // Lúc gửi sự kiện đầu.
	attempts uint32    // Số lần thử thêm từ lúc đó, chưa gửi.
	last     launch    // Lần thử gần nhất trong số đó.
}

// blockedLaunch ghi nhận một lần bị chặn: lần đầu gửi sự kiện ngay, các lần sau trong blockWindow chỉ được đếm. Số đếm
// chỉ nằm trong bộ nhớ; Agent dừng giữa phút thì mất số đếm của phút đó.
func (g *fileGuard) blockedLaunch(ctx context.Context, l launch) {
	key := diskKey(l.image.path)
	g.mu.Lock()
	run := g.blocked[key]
	if run != nil && l.at.Sub(run.since) < blockWindow {
		run.attempts++
		run.last = l
		g.mu.Unlock()
		return
	}
	g.blocked[key] = &blockedRun{since: l.at}
	g.mu.Unlock()
	if run != nil && run.attempts > 0 { // Phút trước đã hết mà bên hẹn giờ chưa kịp gửi.
		g.send(ctx, run.last, run.attempts)
	}
	g.send(ctx, l, 1)
	if g.changed != nil {
		g.changed()
	}
}

// flushBlocked gửi phần gộp của các chương trình đã hết blockWindow. Trả thời gian tối đa tới lần gọi kế tiếp, không
// quá commandTick.
func (g *fileGuard) flushBlocked(ctx context.Context) time.Duration {
	now, wait := g.clock.Now(), commandTick
	var due []*blockedRun
	g.mu.Lock()
	for key, run := range g.blocked {
		if left := blockWindow - now.Sub(run.since); left > 0 {
			wait = min(wait, left)
			continue
		}
		delete(g.blocked, key)
		if run.attempts > 0 {
			due = append(due, run)
		}
	}
	g.mu.Unlock()
	slices.SortFunc(due, func(a, b *blockedRun) int {
		return cmp.Or(a.last.at.Compare(b.last.at), cmp.Compare(a.last.pid, b.last.pid))
	})
	for _, run := range due {
		g.send(ctx, run.last, run.attempts)
	}
	return wait
}

// send xếp sự kiện tiến trình của một lần chạy. Không xếp được thì chỉ ghi log: đây là telemetry, và việc chặn hay cho
// chạy không phụ thuộc nó.
//
// Tham số:
//   - l:        lần chạy.
//   - attempts: số lần thử mà sự kiện kể; chỉ dùng khi l.match khác nil.
func (g *fileGuard) send(ctx context.Context, l launch, attempts uint32) {
	size := int64(len(l.image.content))
	process := &uplinkv1.ProcessActivityV1{
		Operation:         uplinkv1.ProcessActivityV1_OPERATION_LAUNCH,
		Pid:               l.pid,
		ParentPid:         3120, // explorer.exe của kịch bản certutil: người dùng bấm đúp vào tệp.
		CreatedTimeUnixMs: l.at.UnixMilli(),
		Image:             &uplinkv1.FileObservationV1{Path: wireText(l.image.path), Sha256: l.image.hash(), Size: &size, Owner: wireText(l.image.owner)},
		CmdLine:           wireText(l.image.path),
		Account:           `KT05\ketoan01`, // Người dùng đang đăng nhập.
	}
	if l.match != nil {
		process.Operation = uplinkv1.ProcessActivityV1_OPERATION_LAUNCH_BLOCKED
		process.AppBlock = &uplinkv1.AppBlockMatchV1{Kind: l.match.GetKind(), Value: wireText(l.match.GetValue()), Attempts: attempts}
	}
	item, err := proto.Marshal(&uplinkv1.TelemetryItemV1{
		EventTimeUnixMs: l.at.UnixMilli(), Body: &uplinkv1.TelemetryItemV1_Process{Process: process},
	})
	if err == nil {
		_, _, err = g.st.Enqueue(ctx, uplinkv1.Stream_STREAM_TELEMETRY, [][]byte{item})
	}
	if err != nil {
		g.log.WarnContext(ctx, "không xếp được sự kiện tiến trình", "pid", l.pid, "err", err)
	}
}

// RunProgram chạy một chương trình trên đĩa giả, như người dùng bấm đúp vào nó. Việc do Hold đang chạy trên cùng tệp
// trạng thái làm, có thể ở tiến trình khác, vì số lần thử trong phút nằm ở đó.
//
// Tham số:
//   - ctx:  phải có hạn: không có Hold nào chạy thì hàm chờ tới khi ctx bị huỷ.
//   - path: đường dẫn người dùng gõ, có thể đi qua liên kết.
//
// Trả lỗi của ctx khi không ai trả lời; lỗi khi đọc, ghi tệp trạng thái lỗi.
func (s *State) RunProgram(ctx context.Context, path string) (FileAccess, error) {
	return s.requestAccess(ctx, path, true)
}

// OpenFile như RunProgram nhưng chỉ mở tệp để đọc: chặn ứng dụng không xét, mã độc thì vẫn bị cách ly.
func (s *State) OpenFile(ctx context.Context, path string) (FileAccess, error) {
	return s.requestAccess(ctx, path, false)
}

// requestAccess ghi một yêu cầu vào file_request rồi chờ fileGuard.serveRequests trả lời. Yêu cầu luôn được xoá trước khi
// trả về, để lần chạy sau không làm lại. Tham số và lỗi như RunProgram.
func (s *State) requestAccess(ctx context.Context, path string, run bool) (FileAccess, error) {
	var (
		id     int64
		out    FileAccess
		result *string // NULL khi chưa ai làm.
	)
	if err := s.db.QueryRowContext(ctx, `INSERT INTO file_request (run, path) VALUES (?, ?) RETURNING id`, run, path).Scan(&id); err != nil {
		return out, fmt.Errorf("ghi yêu cầu mở tệp: %w", err)
	}
	defer func() { // Xoá không được thì Agent chỉ mở tệp thêm một lần.
		_, _ = s.db.ExecContext(context.WithoutCancel(ctx), `DELETE FROM file_request WHERE id = ?`, id)
	}()
	for {
		if err := s.db.QueryRowContext(ctx, `SELECT result FROM file_request WHERE id = ?`, id).Scan(&result); err != nil {
			return out, fmt.Errorf("chờ Agent mở tệp: %w", err)
		}
		if result != nil {
			if err := json.Unmarshal([]byte(*result), &out); err != nil {
				return out, fmt.Errorf("đọc kết quả mở tệp: %w", err)
			}
			return out, nil
		}
		select {
		case <-ctx.Done():
			return out, fmt.Errorf("chờ Agent mở tệp: %w", ctx.Err())
		case <-s.clock.After(requestPoll):
		}
	}
}

// serveRequests làm các yêu cầu của RunProgram và OpenFile tới khi ctx bị huỷ. Hold chạy nó trên một goroutine riêng.
// Lỗi tệp trạng thái thì ghi log và nhịp sau làm lại.
func (g *fileGuard) serveRequests(ctx context.Context) {
	for ctx.Err() == nil {
		served, err := g.serveRequest(ctx)
		if err != nil && ctx.Err() == nil {
			g.log.WarnContext(ctx, "chưa làm được yêu cầu mở tệp", "err", err)
		}
		if served {
			continue
		}
		select {
		case <-ctx.Done():
		case <-g.clock.After(requestPoll):
		}
	}
}

// serveRequest làm yêu cầu cũ nhất chưa có kết quả. Trả false khi không có yêu cầu nào hoặc khi lỗi.
func (g *fileGuard) serveRequest(ctx context.Context) (bool, error) {
	var (
		id   int64
		run  bool
		path string
	)
	err := g.st.db.QueryRowContext(ctx, `SELECT id, run, path FROM file_request WHERE result IS NULL ORDER BY id LIMIT 1`).Scan(&id, &run, &path)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("đọc yêu cầu mở tệp: %w", err)
	}
	access, err := g.access(ctx, path, run)
	if err != nil {
		return false, err
	}
	result, err := json.Marshal(access)
	if err != nil {
		return false, fmt.Errorf("mã hoá kết quả mở tệp: %w", err)
	}
	if _, err := g.st.db.ExecContext(ctx, `UPDATE file_request SET result = ? WHERE id = ?`, string(result), id); err != nil {
		return false, fmt.Errorf("ghi kết quả mở tệp: %w", err)
	}
	return true, nil
}
