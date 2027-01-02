package agentsim

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// FileSupport bật phần làm việc với tệp của máy giả lập (Config.Files, LLD 9.4): bộ quét đọc đĩa giả, loại trừ, chặn
// ứng dụng, khu cách ly, bản kê và lệnh khôi phục. Mọi trường có thể để nil.
type FileSupport struct {
	// Step được gọi ở từng mốc cách ly và khôi phục, để bài thử làm Agent chết hay đổi đĩa đúng lúc đó. Mọi ghi đĩa
	// trước mốc đã xong hẳn.
	Step func(FileStep)
	// DiskFull trả true thì lần ghi tệp về chỗ cũ báo hết chỗ, lệnh khôi phục thành Lỗi, lý do STORAGE.
	DiskFull func() bool
}

// FileStep là một mốc trong lúc cách ly hoặc khôi phục một tệp.
type FileStep string

const (
	IsolateRecorded FileStep = "isolate-recorded" // Đã ghi sổ, chưa đụng tệp.
	IsolateCopying  FileStep = "isolate-copying"  // Mới chép một phần vào khu cách ly.
	IsolateCopied   FileStep = "isolate-copied"   // Khu cách ly đã đủ, chỗ cũ vẫn còn tệp.
	IsolateMoved    FileStep = "isolate-moved"    // Tệp đã rời chỗ cũ, sổ vẫn là Đang chuyển vào.
	IsolateHeld     FileStep = "isolate-held"     // Sổ là Đang giữ và sự kiện đã xếp hoặc đã ghi nợ.

	RestoreStarted FileStep = "restore-started" // Lệnh đã là Đang chạy, chưa đụng đĩa.
	RestoreFolder  FileStep = "restore-folder"  // Vừa tạo lại một thư mục còn thiếu, chưa mở nó.
	RestoreOpened  FileStep = "restore-opened"  // Đã mở và kiểm mọi thư mục, chưa ghi tệp nào.
	RestoreCopying FileStep = "restore-copying" // Bản tạm mới có một phần.
	RestoreCopied  FileStep = "restore-copied"  // Bản tạm đã đủ, có chủ sở hữu và quyền cũ, chưa mang tên cũ.
	RestoreRenamed FileStep = "restore-renamed" // Tệp đã về đúng chỗ, sổ chưa biết.
	RestoreSaved   FileStep = "restore-saved"   // Sổ là Đã trả, lệnh là Xong; khu cách ly còn bản chưa xoá.
)

// fileSteps là mọi mốc, theo thứ tự xảy ra; để kiểm giá trị gõ ở EDR_AGENT_SIM_FILES_CRASH_AT.
var fileSteps = []FileStep{IsolateRecorded, IsolateCopying, IsolateCopied, IsolateMoved, IsolateHeld,
	RestoreStarted, RestoreFolder, RestoreOpened, RestoreCopying, RestoreCopied, RestoreRenamed, RestoreSaved}

// fileGuard là phần của Agent quyết định về từng tệp: có cách ly không, có cho chạy không, trả tệp về chỗ cũ. Sống
// qua nhiều phiên. Bộ quét, bên làm lệnh và bên phục vụ file_request gọi nó từ các goroutine khác nhau.
type fileGuard struct {
	support *FileSupport
	st      *State       // Đĩa giả, sổ cách ly, policy và hàng đợi.
	clock   Clock        // Giờ Máy, tiêm vào.
	log     *slog.Logger // Nơi ghi việc chưa làm được và sẽ thử lại.
	changed func()       // Đánh thức bên chạy lệnh khi có việc hẹn giờ mới; nil khi không có ai chạy.
	// held: gọi sau mỗi tệp vừa vào khu cách ly, với số tệp; nil khi không ai đếm. Đặt trước khi dùng.
	held func(context.Context, uint32)

	// moves: mỗi lúc chỉ một tệp được chuyển vào hoặc ra khu cách ly. Lần quét và người dùng mở cùng một tệp thì bên
	// sau thấy tệp đã đi, thay vì có hai mục cho một tệp. Chỉ giữ trong lúc chuyển một tệp, nên lệnh khôi phục không
	// phải chờ hết lần quét.
	moves sync.Mutex

	// session: Gateway của phiên gần nhất nói gì về bản kê; một trong các hằng inventory* bên dưới.
	session atomic.Int32
	// nextInventory: lúc phải gửi bản kê kế tiếp; giờ 0 là gửi ngay. Chỉ goroutine của commandRunner đọc, ghi.
	nextInventory time.Time

	mu      sync.Mutex             // Giữ hai trường dưới.
	blocked map[string]*blockedRun // Các chương trình vừa bị chặn trong một phút qua, theo diskKey của đường dẫn thật.
	lastPID uint32                 // PID cấp gần nhất cho chương trình chạy thử.
}

// Các giá trị của fileGuard.session.
const (
	inventoryNoSession int32 = iota // Từ lúc khởi động chưa mở được phiên nào.
	inventoryRefused                // Gateway của phiên gần nhất không nhận bản kê.
	inventoryAccepted               // Gateway của phiên gần nhất nhận bản kê.
)

// firstPID: PID của chương trình chạy thử đầu tiên sau mỗi lần Agent khởi động; các lần sau cộng 4 như Windows.
const firstPID = 6000

// newFileGuard dựng phần làm việc với tệp. cfg.Files phải khác nil.
//
// Tham số:
//   - cfg:     Files, Clock và Log.
//   - st:      tệp trạng thái của máy.
//   - changed: gọi khi có chương trình vừa bị chặn, để bên chạy lệnh hẹn giờ gửi phần gộp; nil được.
func newFileGuard(cfg Config, st *State, changed func()) *fileGuard {
	return &fileGuard{
		support: cfg.Files, st: st, clock: cfg.clock(), log: cfg.logger(), changed: changed,
		blocked: map[string]*blockedRun{}, lastPID: firstPID - 4,
	}
}

// step gọi FileSupport.Step nếu có.
func (g *fileGuard) step(at FileStep) {
	if g.support.Step != nil {
		g.support.Step(at)
	}
}

// opened ghi nhận HelloResult của phiên vừa mở: Gateway có nhận bản kê không.
func (g *fileGuard) opened(hello *uplinkv1.HelloResult) {
	if hello.GetAcceptsQuarantineInventory() {
		g.session.Store(inventoryAccepted)
	} else {
		g.session.Store(inventoryRefused)
	}
}

// DiskScan là kết quả quét đĩa giả một lần (ScanRequest.Disk).
type DiskScan struct {
	// Used: đĩa giả đang có tệp hoặc thư mục nào không. false thì bộ quét giả giữ số liệu cố định của nó.
	Used       bool
	Files      uint32 // Số tệp đã đọc; tệp loại trừ theo đường dẫn không được đọc nên không tính.
	Detections uint32 // Số phát hiện; tệp có ngoại lệ hay loại trừ theo mã băm không tính.
}

// scan kiểm mọi tệp trên đĩa giả theo thứ tự đường dẫn, cách ly tệp xấu. Không đi theo liên kết: tệp ở đích được gặp
// ở chỗ thật của nó.
//
// Tham số:
//   - ctx:      huỷ thì dừng sau tệp đang làm.
//   - progress: gọi trước mỗi tệp, để bộ quét không bị coi là treo.
//
// Trả lỗi khi đọc, ghi tệp trạng thái lỗi hoặc ctx bị huỷ.
func (g *fileGuard) scan(ctx context.Context, progress func()) (DiskScan, error) {
	nodes, err := diskNodes(ctx, g.st.db, `ORDER BY path_key`)
	if err != nil {
		return DiskScan{}, err
	}
	out := DiskScan{Used: len(nodes) > 0}
	for _, n := range nodes {
		if n.kind != diskFile {
			continue
		}
		if err := ctx.Err(); err != nil {
			return out, err
		}
		progress()
		verdict, err := g.check(ctx, n.id)
		if err != nil {
			return out, err
		}
		if verdict.read {
			out.Files++
		}
		if verdict.detected {
			out.Detections++
		}
	}
	return out, nil
}

// fileVerdict là kết quả kiểm một tệp.
type fileVerdict struct {
	read     bool   // Tệp đã được đọc; false khi loại trừ theo đường dẫn hoặc tệp vừa biến mất.
	detected bool   // Bộ quét coi tệp là xấu, và không có gì cho phép nó.
	itemID   string // Mục cách ly; rỗng khi tệp còn ở chỗ cũ.
}

// check kiểm một tệp theo thứ tự ở LLD 9.4 mục 3.2 và cách ly nó khi cần. Dùng chung cho lần quét và lúc tệp được mở,
// nên loại trừ có tác dụng như nhau ở mọi đường (Đ3).
//
// Tham số:
//   - id: mã tệp trên đĩa giả, như handle vừa mở.
//
// Trả lỗi khi đọc, ghi tệp trạng thái lỗi.
func (g *fileGuard) check(ctx context.Context, id int64) (fileVerdict, error) {
	node, err := nodeByID(ctx, g.st.db, id)
	if isNotFound(err) {
		return fileVerdict{}, nil // Vừa bị xoá hoặc cách ly ở chỗ khác.
	}
	if err != nil {
		return fileVerdict{}, err
	}
	if excluded, err := excludedPath(ctx, g.st.db, node.path); err != nil || excluded {
		return fileVerdict{}, err
	}
	detection := detectionOf(node.content)
	if detection == "" {
		return fileVerdict{read: true}, nil
	}
	itemID, detected, err := g.isolate(ctx, node.id, detection)
	return fileVerdict{read: true, detected: detected, itemID: itemID}, err
}
