package agentgateway

import (
	"errors"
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

// packageHandler phục vụ tải gói trên cùng cổng và cùng chứng chỉ với phiên.
// Gói nằm trong thư mục Gateway mount (Config.PackageDir), xếp theo
// agent/<version>/<file>. Phase 0: tệp lab, chưa ký, chưa có phiên bản thật.
type packageHandler struct {
	// root: thư mục gói mở bằng os.Root. Mọi lần mở tệp đi qua root nên
	// đường dẫn không thoát ra ngoài thư mục được, kể cả qua ".." hay
	// symlink trỏ ra ngoài; thiếu nó thì một tên tệp "../../etc/passwd"
	// đọc được tệp bất kỳ của container.
	root *os.Root
	// revocations: danh sách thu hồi; chứng chỉ đã thu hồi nhận 403.
	revocations *RevocationList
	// log: logger của service; ghi agent nào tải gói nào (debug) và lỗi đọc
	// thư mục gói (warn). Thiếu nó thì 404 vì lỗi đĩa không để lại dấu vết.
	log *slog.Logger
}

// ServeHTTP xử lý packagecontract.AgentServePattern
// (GET /pkg/agent/{version}/{file}; 04.3 mục 9.5 bước 7). ServeMux cho cả
// HEAD, để agent hỏi kích thước gói mà không tải.
//
// Tham số:
//   - w: nơi ghi phản hồi.
//   - r: request; r.TLS mang chứng chỉ của kết nối; có thể kèm header
//     Range để tải tiếp từ chỗ đứt.
//
// Phản hồi:
//   - 401: kết nối không có chứng chỉ agent đã xác minh (chỉ được Enroll);
//   - 403: chứng chỉ đã bị thu hồi (spec Phase 0, "Cổng agent");
//   - 503 kèm Retry-After: Gateway chưa nạp, hoặc không làm mới được danh
//     sách thu hồi quá MaxStaleness;
//   - 404: tên phiên bản hay tệp không hợp lệ (có "..", "/", bắt đầu bằng
//     dấu chấm), tệp không có, hoặc là thư mục;
//   - 200 cả tệp, hoặc 206 một đoạn khi có Range (http.ServeContent);
//     416 khi Range nằm ngoài tệp.
func (h *packageHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Cùng điều kiện với AgentSession/Connect: có chứng chỉ do CA nội bộ ký
	// và chứng chỉ đó là của một agent (mang URI urn:edr:agent:<id>).
	// r.TLS luôn có trên cổng agent (chỉ nghe TLS); kiểm nil cho an toàn.
	if r.TLS == nil {
		http.Error(w, "cần chứng chỉ agent", packagecontract.StatusNoAgentCertificate)
		return
	}
	agentID, err := agentIDFromChains(r.TLS.VerifiedChains)
	if err != nil {
		http.Error(w, "cần chứng chỉ agent", packagecontract.StatusNoAgentCertificate)
		return
	}
	switch h.revocations.standing(r.TLS.VerifiedChains[0][0]) {
	case certRevoked:
		http.Error(w, "chứng chỉ đã bị thu hồi", packagecontract.StatusCertRevoked)
		return
	case certUnknown:
		// Không biết chứng chỉ còn hiệu lực, và tải gói không có bước nào
		// hỏi lại Agent Management: báo bận thay vì cho tải.
		w.Header().Set("Retry-After", strconv.Itoa(int(unavailableRetryAfter/time.Second)))
		http.Error(w, "máy chủ tạm thời không xử lý được, thử lại sau", packagecontract.StatusBusy)
		return
	case certValid:
	}

	version, file := r.PathValue("version"), r.PathValue("file")
	// PathValue đã giải mã %2F, %2e…, nên "..%2F..%2Fx" thành "../../x".
	// os.Root đã chặn thoát ra ngoài; kiểm thêm ở đây để trả 404 rõ ràng và
	// không cho đọc tệp ẩn (".env"…) trong thư mục gói.
	if !validSegment(version) || !validSegment(file) {
		http.NotFound(w, r)
		return
	}
	// Cách xếp tệp trong thư mục mount (agent/<version>/<file>) là việc riêng
	// của Gateway, không phải hợp đồng: agent chỉ thấy URL.
	name := path.Join("agent", version, file)
	f, err := h.root.Open(name)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			h.log.WarnContext(r.Context(), "mở gói lỗi", "path", name, "err", err)
		}
		http.NotFound(w, r)
		return
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}

	h.log.DebugContext(r.Context(), "tải gói", "agent_id", agentID.String(), "path", name, "range", r.Header.Get("Range"))
	// Đặt sẵn Content-Type để ServeContent không đoán theo đuôi tệp hay nội
	// dung: gói là byte nhị phân, agent không hiển thị nó.
	w.Header().Set("Content-Type", "application/octet-stream")
	// ServeContent xử lý Range (206 và Content-Range), If-Range, HEAD và
	// Last-Modified; agent tải tiếp bằng "Range: bytes=<đã có>-".
	http.ServeContent(w, r, file, info.ModTime(), f)
}

// validSegment báo tên một đoạn đường dẫn (phiên bản hoặc tệp) có dùng được
// không: không rỗng, là một tên cục bộ đơn (không "..", không "/" hay "\"),
// và không bắt đầu bằng dấu chấm (tệp ẩn, ".", "..").
//
// Tham số:
//   - s: giá trị PathValue đã giải mã.
func validSegment(s string) bool {
	// "\" chặn riêng: trên Linux nó là ký tự tên tệp hợp lệ nên IsLocal cho
	// qua, nhưng một tên như vậy không phải tên gói thật.
	return s != "" && s[0] != '.' && !strings.ContainsAny(s, `/\`) && filepath.IsLocal(s)
}
