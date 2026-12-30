package agentgateway

import (
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// errNotServed: đường dẫn có thật trong kho nhưng không phải tệp Agent được tải (thư
// mục, liên kết mềm, tệp đặc biệt). Kho do Update Service ghi không có thứ nào như
// vậy, nên gặp thì ghi log chứ không chỉ lặng lẽ trả 404.
var errNotServed = errors.New("không phải tệp thường của kho gói")

// packageHandler phục vụ tải gói trên cùng cổng và cùng chứng chỉ với phiên.
// Gói nằm trong kho package-store mà Gateway gắn chỉ đọc (Config.PackageDir); Update
// Service ghi kho và chỉ đưa vào các thư mục phục vụ được sau khi đã kiểm xong gói
// (06.20 mục 3 và 6.2). Gateway không hỏi Update Service, nên tải gói vẫn chạy khi
// dịch vụ đó dừng.
type packageHandler struct {
	// root: thư mục gói mở bằng os.Root. Mọi lần mở tệp đi qua root nên
	// đường dẫn không thoát ra ngoài thư mục được, kể cả qua ".." hay
	// symlink trỏ ra ngoài; thiếu nó thì một tên tệp "../../etc/passwd"
	// đọc được tệp bất kỳ của container.
	root *os.Root
	// revocations: danh sách thu hồi; chứng chỉ đã thu hồi nhận 403.
	revocations *RevocationList
	// downloads: bộ đếm lượt tải đang chạy, chung cho mọi loại gói (06.21 mục 11).
	// Thiếu nó thì cả nhóm Agent cùng tải chiếm hết đường ra của Gateway.
	downloads *downloadLimiter
	// log: logger của service; ghi agent nào tải gói nào (debug) và lỗi đọc
	// thư mục gói (warn). Thiếu nó thì 404 vì lỗi đĩa không để lại dấu vết.
	log *slog.Logger
}

// serve trả handler cho packagecontract.ServePattern(kind)
// (GET /pkg/<kind>/{version}/{file}; 04.3 mục 9.5 bước 7, 06.20 mục 9.6). ServeMux
// cho cả HEAD, để agent hỏi kích thước tệp mà không tải.
//
// kind: loại gói của tuyến. Nó là hằng trong mã, không đọc từ request, nên không
// request nào chọn được thư mục cấp một khác của kho (rules/, .staging, .locked,
// .trash).
//
// Phản hồi:
//   - 401: kết nối không có chứng chỉ agent đã xác minh (chỉ được Enroll);
//   - 403: chứng chỉ đã bị thu hồi (spec Phase 0, "Cổng agent");
//   - 503 kèm Retry-After: Gateway chưa nạp, hoặc không làm mới được danh
//     sách thu hồi quá MaxStaleness; hoặc hết chỗ tải (send);
//   - 404: phiên bản hay tên tệp không hợp lệ, tệp không có, hoặc không phải tệp
//     thường;
//   - 200 cả tệp, hoặc 206 một đoạn khi có Range (http.ServeContent);
//     416 khi Range nằm ngoài tệp. Gateway có thể cắt giữa chừng; Agent tải tiếp
//     bằng Range.
func (h *packageHandler) serve(kind packagecontract.Kind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		agentID, ok := h.admit(w, r)
		if !ok {
			return
		}
		name, f, info, err := h.open(kind, r.PathValue("version"), r.PathValue("file"))
		if err != nil {
			// Không có tệp là chuyện thường: Agent hỏi gói đã xoá, hoặc gói vừa bị khoá.
			if !errors.Is(err, fs.ErrNotExist) {
				h.log.WarnContext(r.Context(), "mở gói lỗi", "path", name, "err", err)
			}
			http.NotFound(w, r)
			return
		}
		// f giữ tệp mở tới hết phản hồi. Update Service đổi chỗ hay xoá thư mục giữa
		// chừng thì Linux vẫn cho đọc tiếp tệp đang mở, nên Agent nhận đủ byte của
		// đúng bản này; request sau mới thấy 404.
		defer func() { _ = f.Close() }() // Chỉ đọc: lỗi lúc đóng không làm sai byte đã gửi.

		// Đặt sẵn Content-Type để ServeContent không đoán theo đuôi tệp hay nội
		// dung: gói là byte nhị phân, agent không hiển thị nó.
		w.Header().Set("Content-Type", "application/octet-stream")
		// HEAD không gửi byte nào của tệp nên không cần chỗ.
		if r.Method == http.MethodHead {
			http.ServeContent(w, r, path.Base(name), info.ModTime(), f)
			return
		}
		h.send(w, r, downloadKey{agentID: agentID, kind: kind}, name, info.ModTime(), f)
	}
}

// send gửi một tệp gói trong giới hạn lượt tải (06.21 mục 11). Hết chỗ thì trả 503 kèm
// Retry-After 10–30 giây và không gửi gì.
//
// Tham số:
//   - w, r:       yêu cầu đã qua admit và open, chưa ghi gì.
//   - key:        Agent nào tải loại gói nào; mỗi cặp có nhiều nhất một lượt.
//   - name:       đường dẫn trong kho, để ghi log và đặt tên tệp.
//   - modifiedAt: giờ sửa của tệp, thành Last-Modified.
//   - content:    tệp đang mở; phía gọi đóng.
//
// Gateway lấy lại chỗ giữa chừng thì hàm panic với http.ErrAbortHandler, để net/http đóng luồng
// như một lần đứt chứ không như một phản hồi trọn vẹn.
func (h *packageHandler) send(w http.ResponseWriter, r *http.Request, key downloadKey, name string, modifiedAt time.Time, content io.ReadSeeker) {
	ctx := r.Context()
	cutter := &responseCutter{controller: http.NewResponseController(w)}
	defer cutter.finish()
	turn := h.downloads.acquire(key.agentID, key.kind, cutter.cut)
	if turn == nil {
		retryAfter := downloadRetryAfter()
		h.log.DebugContext(ctx, "hết chỗ tải gói", "agent_id", key.agentID, "path", name, "retry_after_seconds", retryAfter)
		w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
		http.Error(w, "quá nhiều máy đang tải, thử lại sau", packagecontract.StatusBusy)
		return
	}
	// Chạy cả khi ServeContent panic. Thiếu nó thì mỗi lần hỏng mất hẳn một chỗ.
	defer func() { _ = turn.release() }() // Lý do mất chỗ đã đọc ở dưới.

	h.log.DebugContext(ctx, "tải gói", "agent_id", key.agentID, "path", name, "range", r.Header.Get("Range"))
	// ServeContent xử lý Range (206 và Content-Range), If-Range và Last-Modified;
	// agent tải tiếp bằng "Range: bytes=<đã có>-". Last-Modified là giờ sửa của tệp,
	// mà Update Service đặt bằng giờ phát hành (06.20 mục 4.3).
	http.ServeContent(downloadWriter{ResponseWriter: w, turn: turn}, r, path.Base(name), modifiedAt, content)
	if err := turn.release(); err != nil {
		h.log.InfoContext(ctx, "cắt lượt tải gói", "agent_id", key.agentID, "path", name, "err", err)
		panic(http.ErrAbortHandler)
	}
}

// admit kiểm kết nối được tải gói không, và tự trả 401, 403 hoặc 503 khi không.
//
// Tham số:
//   - w: nơi ghi phản hồi từ chối.
//   - r: request; r.TLS mang chứng chỉ của kết nối.
//
// Trả agent_id trong chứng chỉ (để ghi log) và true khi được tải; false khi đã trả
// lời xong, phía gọi không ghi gì thêm.
func (h *packageHandler) admit(w http.ResponseWriter, r *http.Request) (string, bool) {
	// Cùng điều kiện với AgentSession/Connect: có chứng chỉ do CA nội bộ ký
	// và chứng chỉ đó là của một agent (mang URI urn:edr:agent:<id>).
	// r.TLS luôn có trên cổng agent (chỉ nghe TLS); kiểm nil cho an toàn.
	if r.TLS == nil {
		http.Error(w, "cần chứng chỉ agent", packagecontract.StatusNoAgentCertificate)
		return "", false
	}
	agentID, err := agentIDFromChains(r.TLS.VerifiedChains)
	if err != nil {
		http.Error(w, "cần chứng chỉ agent", packagecontract.StatusNoAgentCertificate)
		return "", false
	}
	switch h.revocations.standing(r.TLS.VerifiedChains[0][0]) {
	case certRevoked:
		http.Error(w, "chứng chỉ đã bị thu hồi", packagecontract.StatusCertRevoked)
		return "", false
	case certUnknown:
		// Không biết chứng chỉ còn hiệu lực, và tải gói không có bước nào
		// hỏi lại Agent Management: báo bận thay vì cho tải.
		w.Header().Set("Retry-After", strconv.Itoa(int(unavailableRetryAfter/time.Second)))
		http.Error(w, "máy chủ tạm thời không xử lý được, thử lại sau", packagecontract.StatusBusy)
		return "", false
	case certValid:
	}
	return agentID.String(), true
}

// open mở một tệp của kho để phục vụ.
//
// Tham số:
//   - kind:    loại gói của tuyến.
//   - version: đoạn phiên bản trong URL, PathValue đã giải mã (%2F thành "/").
//   - file:    đoạn tên tệp trong URL, cũng đã giải mã.
//
// Trả đường dẫn trong kho (để ghi log; rỗng khi tên sai), tệp đang mở mà phía gọi
// phải đóng, và thông tin của tệp. Lỗi là fs.ErrNotExist khi tên không hợp lệ hoặc
// không có tệp, errNotServed khi có nhưng không phải tệp thường, lỗi khác khi đĩa lỗi.
func (h *packageHandler) open(kind packagecontract.Kind, version, file string) (string, *os.File, fs.FileInfo, error) {
	// ParseVersion chỉ nhận đúng một cách viết của ba số, nên "..", ".staging" hay
	// "01.0.0" dừng ở đây và mỗi gói có đúng một URL.
	parsed, err := packagecontract.ParseVersion(version)
	if err != nil || !validSegment(file) {
		return "", nil, nil, fs.ErrNotExist
	}
	// Dựng từ bản đã đọc thành số, không từ chữ trong URL.
	dir := packagecontract.StoreDir(kind, "", parsed.String())
	name := path.Join(dir, file)
	// os.Root chặn đường ra ngoài kho nhưng vẫn đi theo liên kết mềm trỏ vào chỗ khác
	// trong kho, ví dụ agent/9.9.9 → .locked/<id>. Lstat xem chính cái tên chứ không đi
	// theo liên kết, nên từng tầng phải là thư mục thật và tệp phải là tệp thường. Kiểm
	// trước khi mở còn tránh treo ở một ống dẫn có tên (FIFO).
	for _, level := range []string{string(kind), dir} {
		info, err := h.root.Lstat(level)
		if err != nil {
			return name, nil, nil, err
		}
		if !info.IsDir() {
			return name, nil, nil, errNotServed
		}
	}
	info, err := h.root.Lstat(name)
	if err != nil {
		return name, nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return name, nil, nil, errNotServed
	}
	f, err := h.root.Open(name)
	if err != nil {
		return name, nil, nil, err
	}
	// Lấy lại thông tin từ tệp đang mở: package.manifest có thể vừa được thay bằng bản
	// thêm chữ ký số (06.20 mục 6.3), và cỡ gửi đi phải là của đúng tệp đang đọc.
	if info, err = f.Stat(); err != nil {
		_ = f.Close() // Đã có lỗi Stat để trả.
		return name, nil, nil, err
	}
	return name, f, info, nil
}

// validSegment báo tên một tệp trong URL có dùng được không: không rỗng, là một tên
// cục bộ đơn (không "..", không "/" hay "\"), và không bắt đầu bằng dấu chấm: tệp ẩn
// và mọi thư mục làm việc của kho đều bắt đầu như vậy (06.20 mục 3).
//
// Tham số:
//   - s: giá trị PathValue đã giải mã.
func validSegment(s string) bool {
	// "\" chặn riêng: trên Linux nó là ký tự tên tệp hợp lệ nên IsLocal cho
	// qua, nhưng một tên như vậy không phải tên gói thật.
	return s != "" && s[0] != '.' && !strings.ContainsAny(s, `/\`) && filepath.IsLocal(s)
}
