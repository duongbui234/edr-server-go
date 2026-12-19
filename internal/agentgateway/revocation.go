package agentgateway

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"google.golang.org/grpc"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// errRevocationsUnknown: Gateway không biết danh sách thu hồi hiện tại: chưa
// nạp xong lần đầu, hoặc lần làm mới thành công gần nhất đã cũ hơn
// MaxStaleness (Agent Management không trả lời). /readyz trả 503 với lỗi này.
var errRevocationsUnknown = errors.New("danh sách thu hồi chưa nạp hoặc đã quá hạn làm mới")

// certStanding là kết quả tra một chứng chỉ trong danh sách thu hồi.
type certStanding int

const (
	// certValid: chứng chỉ không có trong danh sách còn hạn.
	certValid certStanding = iota
	// certRevoked: chứng chỉ đã bị thu hồi.
	certRevoked
	// certUnknown: danh sách chưa nạp hoặc đã quá hạn làm mới. Đường nào tự
	// kiểm được ở Agent Management (mở phiên) thì đi tiếp; đường không kiểm
	// lại được (tải gói, Enroll mang chứng chỉ) thì trả "thử lại sau" thay vì
	// cho qua một chứng chỉ có thể đã bị thu hồi.
	certUnknown
)

// RevocationOptions cấu hình cách Gateway làm mới danh sách thu hồi (06.11,
// "Danh sách thu hồi ở Gateway").
type RevocationOptions struct {
	// PollInterval: chu kỳ hỏi phần mới (after_seq = mốc đã có). Đây là độ
	// trễ tối đa từ lúc Admin thu hồi tới lúc Gateway từ chối chứng chỉ và
	// đóng phiên đang mở của nó. Phase 0 hỏi định kỳ thay cho thông báo
	// trên agent.downlink (06.11 việc mở 12).
	PollInterval time.Duration
	// ReloadInterval: chu kỳ nạp lại toàn bộ (after_seq = 0), bù dòng lấy
	// thứ tự nhỏ nhưng commit muộn mà lần hỏi phần mới đã đi qua (06.11
	// việc mở 3).
	ReloadInterval time.Duration
	// PageSize: số dòng mỗi trang xin Agent Management; 0 = mặc định của
	// Agent Management. Nhỏ hơn thì mỗi lần làm mới gọi nhiều trang hơn.
	PageSize int32
	// MaxStaleness: tuổi tối đa của danh sách tính từ lần làm mới thành công
	// gần nhất. Quá tuổi (Agent Management không trả lời) thì Gateway coi như
	// không biết danh sách: /readyz trả 503, tải gói và Enroll mang chứng chỉ
	// trả "thử lại sau". Thiếu giới hạn này thì một chứng chỉ thu hồi lúc
	// Agent Management mất kết nối vẫn tải được gói mãi.
	MaxStaleness time.Duration
	// CallTimeout: hạn chờ mỗi lần gọi ListRevokedCertificates. Thiếu thì
	// một lần Agent Management treo làm vòng làm mới dừng mãi.
	CallTimeout time.Duration
	// Log: logger của service.
	Log *slog.Logger
}

// RevocationList là bản sao trong bộ nhớ của danh sách chứng chỉ đã thu hồi;
// nguồn sự thật là Agent Management (04.3 mục 9.7 bước 8, 11.2). Phiên, tải
// gói và Enroll cùng tra ở đây, nên một chứng chỉ bị từ chối như nhau trên cả
// ba đường.
type RevocationList struct {
	// refreshRequests gom các tín hiệu Kafka cho vòng làm mới duy nhất.
	refreshRequests chan struct{}
	// am: client gRPC nội bộ của Agent Management.
	am amv1.AgentManagementServiceClient
	// opts: chu kỳ làm mới và hạn chờ.
	opts RevocationOptions

	// mu giữ các trường dưới: Run ghi, handler của các kết nối đọc.
	mu sync.Mutex
	// serials: số sê-ri (hex thường, như Agent Management lưu) đã thu hồi.
	serials map[string]struct{}
	// lastSeq: revocation_seq lớn nhất đã nạp; lần hỏi sau bắt đầu từ đây.
	lastSeq int64
	// loaded: đã nạp toàn bộ ít nhất một lần. Trước đó /readyz trả 503 và
	// mọi tra cứu trả certUnknown.
	loaded bool
	// refreshedAt: lúc làm mới thành công gần nhất; cũ hơn MaxStaleness thì
	// tra cứu trả certUnknown.
	refreshedAt time.Time
	// watchers: kênh của các phiên đang mở, theo số sê-ri. Kênh bị đóng khi
	// số sê-ri đó vào danh sách, để phiên gửi SessionClosed CERT_REVOKED.
	watchers map[string]map[chan struct{}]struct{}
}

// NewRevocationList tạo danh sách thu hồi rỗng, chưa nạp. Phía gọi chạy Run
// để nạp và làm mới.
//
// Tham số:
//   - conn: kết nối gRPC nội bộ tới Agent Management.
//   - opts: chu kỳ làm mới, hạn chờ, logger.
//
// Trả danh sách; không lỗi.
func NewRevocationList(conn grpc.ClientConnInterface, opts RevocationOptions) *RevocationList {
	return &RevocationList{
		am:              amv1.NewAgentManagementServiceClient(conn),
		opts:            opts,
		refreshRequests: make(chan struct{}, 1),
		serials:         map[string]struct{}{},
		watchers:        map[string]map[chan struct{}]struct{}{},
	}
}

// Run nạp toàn bộ danh sách ngay, rồi cứ mỗi PollInterval hỏi phần mới, và
// mỗi ReloadInterval nạp lại toàn bộ. Lỗi một lần làm mới chỉ ghi log; lần
// sau thử lại (chưa nạp được lần đầu thì lần sau vẫn nạp toàn bộ).
//
// Tham số:
//   - ctx: huỷ khi service dừng.
//
// Trả khi ctx bị huỷ.
func (l *RevocationList) Run(ctx context.Context) {
	ticker := time.NewTicker(l.opts.PollInterval)
	defer ticker.Stop()
	var lastFull time.Time
	for {
		l.mu.Lock()
		full := !l.loaded || time.Since(lastFull) >= l.opts.ReloadInterval
		l.mu.Unlock()
		if err := l.refresh(ctx, full); err != nil {
			if ctx.Err() != nil {
				return
			}
			l.opts.Log.WarnContext(ctx, "không làm mới được danh sách thu hồi", "full", full, "err", err)
		} else if full {
			lastFull = time.Now()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-l.refreshRequests:
		}
	}
}

// requestRefresh báo vòng Run hỏi Agent Management ngay khi có tin thu hồi.
func (l *RevocationList) requestRefresh() {
	if l == nil {
		return
	}
	select {
	case l.refreshRequests <- struct{}{}:
	default: // Vòng Run đã có một yêu cầu chờ.
	}
}

// Ready là kiểm tra sẵn sàng cho /readyz: Gateway không biết danh sách thu
// hồi hiện tại thì không nhận agent (06.11, "Danh sách thu hồi ở Gateway").
//
// Tham số:
//   - ctx: context của request /readyz (không dùng: chỉ đọc bộ nhớ).
//
// Trả errRevocationsUnknown khi chưa nạp hoặc quá MaxStaleness; nil khi
// danh sách còn hạn.
func (l *RevocationList) Ready(context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.knownLocked() {
		return errRevocationsUnknown
	}
	return nil
}

// knownLocked báo danh sách đã nạp và còn hạn (MaxStaleness). Phía gọi giữ mu.
func (l *RevocationList) knownLocked() bool {
	return l.loaded && time.Since(l.refreshedAt) <= l.opts.MaxStaleness
}

// refresh gọi ListRevokedCertificates theo trang và cập nhật danh sách.
//
// Tham số:
//   - ctx:  huỷ khi service dừng.
//   - full: true thì nạp từ đầu (after_seq = 0) và thay cả tập; false thì chỉ
//     lấy phần sau lastSeq và thêm vào.
//
// Trả lỗi khi một lần gọi lỗi; khi đó danh sách giữ nguyên như trước.
func (l *RevocationList) refresh(ctx context.Context, full bool) error {
	l.mu.Lock()
	after := l.lastSeq
	l.mu.Unlock()
	if full {
		after = 0
	}
	fetched := map[string]struct{}{}
	for {
		callCtx, cancel := context.WithTimeout(ctx, l.opts.CallTimeout)
		page, err := l.am.ListRevokedCertificates(callCtx, &amv1.ListRevokedCertificatesRequest{AfterSeq: after, PageSize: l.opts.PageSize})
		cancel()
		if err != nil {
			return fmt.Errorf("ListRevokedCertificates(after_seq=%d): %w", after, err)
		}
		for _, c := range page.GetCertificates() {
			fetched[c.GetSerialHex()] = struct{}{}
		}
		after = page.GetLastSeq()
		if !page.GetHasMore() {
			break
		}
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if full {
		// Thay cả tập: danh sách thu hồi chỉ thêm, không bớt, nên tập mới
		// chứa tập cũ trừ khi Agent Management mất dữ liệu.
		for serial := range l.serials {
			if _, ok := fetched[serial]; !ok {
				l.opts.Log.WarnContext(ctx, "chứng chỉ đã thu hồi không còn trong danh sách của Agent Management", "serial", serial)
			}
		}
		l.serials = fetched
	} else {
		for serial := range fetched {
			l.serials[serial] = struct{}{}
		}
	}
	l.lastSeq = max(l.lastSeq, after)
	l.refreshedAt = time.Now()
	if !l.loaded {
		l.loaded = true
		l.opts.Log.InfoContext(ctx, "đã nạp danh sách thu hồi", "count", len(l.serials), "last_seq", l.lastSeq)
	}
	// Báo cho các phiên đang mở của chứng chỉ vừa vào danh sách.
	for serial := range fetched {
		for ch := range l.watchers[serial] {
			close(ch)
		}
		delete(l.watchers, serial)
	}
	return nil
}

// standing tra một chứng chỉ trong danh sách. Phiên, tải gói và Enroll cùng
// tra ở đây; mỗi đường tự quyết làm gì với certUnknown (xem certStanding).
//
// Tham số:
//   - leaf: chứng chỉ đã xác minh của kết nối.
//
// Trả certRevoked khi số sê-ri có trong danh sách (kể cả khi danh sách đã
// quá hạn: thu hồi không bao giờ bị gỡ); certUnknown khi chưa nạp hoặc quá
// MaxStaleness; certValid khi không có trong danh sách còn hạn.
func (l *RevocationList) standing(leaf *x509.Certificate) certStanding {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, revoked := l.serials[certSerialHex(leaf)]; revoked {
		return certRevoked
	}
	if !l.knownLocked() {
		return certUnknown
	}
	return certValid
}

// watch đăng ký một phiên đang mở để được báo khi chứng chỉ của nó bị thu hồi.
//
// Tham số:
//   - leaf: chứng chỉ của phiên.
//
// Trả kênh bị đóng khi chứng chỉ vào danh sách thu hồi (đóng ngay nếu đã
// có), và hàm huỷ đăng ký phiên gọi khi kết thúc.
func (l *RevocationList) watch(leaf *x509.Certificate) (<-chan struct{}, func()) {
	serial := certSerialHex(leaf)
	ch := make(chan struct{})
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, revoked := l.serials[serial]; revoked {
		close(ch)
		return ch, func() {}
	}
	if l.watchers[serial] == nil {
		l.watchers[serial] = map[chan struct{}]struct{}{}
	}
	l.watchers[serial][ch] = struct{}{}
	return ch, func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		// Kênh đã bị refresh đóng và xoá thì không còn trong map: delete
		// trên khoá không có là không làm gì.
		delete(l.watchers[serial], ch)
		if len(l.watchers[serial]) == 0 {
			delete(l.watchers, serial)
		}
	}
}

// certSerialHex viết số sê-ri chứng chỉ của kết nối theo dạng của hợp đồng
// (agentmanagementcontract.SerialHex), để so với danh sách thu hồi và gửi
// trong OpenSessionRequest.
//
// Tham số:
//   - leaf: chứng chỉ đã xác minh của kết nối.
func certSerialHex(leaf *x509.Certificate) string {
	return agentmanagementcontract.SerialHex(leaf.SerialNumber)
}
