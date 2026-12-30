package agentgateway

import (
	"errors"
	"math/rand/v2"
	"net/http"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

const (
	// downloadTurnLimit là thời gian dài nhất một Agent giữ chỗ liền cho một loại gói (06.21
	// mục 11). Không có nó thì vài chục Máy có đường truyền rất chậm giữ hết chỗ hàng giờ, và
	// mọi Máy khác không cập nhật được.
	downloadTurnLimit = 5 * time.Minute
	// downloadTurnMemory là khoảng nghỉ mà Gateway còn nhớ đồng hồ giữ chỗ của Agent sau khi
	// lượt tải kết thúc. Quên ngay thì Máy cứ đứt rồi nối lại mỗi 4 phút giữ chỗ mãi mà không
	// bao giờ chạm downloadTurnLimit.
	downloadTurnMemory = time.Minute
	// downloadWriteTimeout là hạn của mỗi lần ghi tới Agent. Agent mất mạng thì TCP không báo
	// gì, lần ghi chỉ đứng yên; hết hạn này Gateway coi như Agent đã đi và trả chỗ.
	// NewServer dùng cùng số cho cả kết nối HTTP/2 (WriteByteTimeout).
	downloadWriteTimeout = 30 * time.Second
	// downloadRetryAfterMin và downloadRetryAfterMax là khoảng của Retry-After, tính bằng giây.
	// Mỗi lần từ chối bốc một số trong khoảng, để các Agent bị từ chối cùng lúc không quay lại
	// cùng lúc.
	downloadRetryAfterMin = 10
	downloadRetryAfterMax = 30
)

// Lý do Gateway lấy lại chỗ khi lượt tải chưa xong. Handler ghi vào log; Agent chỉ thấy kết nối
// đứt giữa chừng rồi tải tiếp bằng Range.
var (
	errDownloadReplaced = errors.New("bị yêu cầu mới của cùng Agent thay chỗ")
	errDownloadTurnOver = errors.New("giữ chỗ liền quá 5 phút")
	errDownloadStalled  = errors.New("một lần ghi quá 30 giây chưa xong")
)

// downloadKey chỉ một chỗ: mỗi Agent có nhiều nhất một chỗ cho mỗi loại gói. Nhờ có kind, Agent
// tải bộ nhận diện không cắt lượt tải gói Agent của chính nó, và ngược lại.
type downloadKey struct {
	agentID string               // agent_id trong chứng chỉ, không do Agent tự khai.
	kind    packagecontract.Kind // Loại gói của tuyến.
}

// downloadTurn là đồng hồ giữ chỗ của một downloadKey. Đồng hồ thuộc về Agent, không thuộc từng
// yêu cầu: yêu cầu thay chỗ, hay tới trong downloadTurnMemory sau yêu cầu trước, dùng tiếp nó.
type downloadTurn struct {
	started time.Time // Lúc nhận chỗ lần đầu; chỗ hết hạn ở started + downloadTurnLimit.
	ended   time.Time // Lúc lượt tải gần nhất kết thúc; chỉ có nghĩa khi current là nil.
	current *download // Lượt đang chạy; nil khi Agent không giữ chỗ nào.
}

// downloadLimiter đếm các lượt tải gói đang chạy trên bản Gateway này, chung cho mọi loại gói
// (06.21 mục 11). Nhiều Gateway thì mỗi bản đếm riêng.
type downloadLimiter struct {
	max int              // EDR_AGENT_GATEWAY_MAX_DOWNLOADS, luôn dương.
	now func() time.Time // Đồng hồ; NewServer truyền time.Now.

	mu        sync.Mutex
	running   int // Số chỗ đang giữ. Bằng số downloadTurn có current khác nil.
	turns     map[downloadKey]*downloadTurn
	lastSweep time.Time // Lần dọn turns gần nhất.

	// runningGauge là running ở dạng số đo. Bằng trần liên tục nghĩa là Agent phải chờ nhau.
	runningGauge prometheus.Gauge
	// rejectedFull đếm 503 vì hết chỗ. Tăng trong khi runningGauge thấp hơn trần nghĩa là có
	// chỗ bị rò.
	rejectedFull prometheus.Counter
	// rejectedTurnOver đếm 503 vì Agent vừa giữ chỗ đủ 5 phút. Tách khỏi rejectedFull vì nó
	// tăng cả khi còn chỗ, và nói một chuyện khác: có Máy đường truyền rất chậm.
	rejectedTurnOver prometheus.Counter
}

// newDownloadLimiter tạo bộ đếm rỗng.
//
// Tham số:
//   - limit: số lượt tải cùng lúc, phải dương (NewServer đã kiểm).
//   - now:   đồng hồ; time.Now khi chạy thật. Bài thử chạy trong testing/synctest.
//   - reg:   registry của service; nil thì số đo vẫn chạy nhưng không được xuất.
func newDownloadLimiter(limit int, now func() time.Time, reg prometheus.Registerer) *downloadLimiter {
	const rejectedName = "edr_agent_gateway_downloads_rejected_total"
	rejected := registerMetric(reg, rejectedName, prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: rejectedName,
		Help: "Số yêu cầu tải gói bị trả 503 kèm Retry-After. reason=full: hết chỗ (EDR_AGENT_GATEWAY_MAX_DOWNLOADS); reason=turn_over: Agent vừa giữ chỗ đủ 5 phút nên phải xếp hàng lại.",
	}, []string{"reason"})) // Chỉ hai giá trị dưới đây; không bao giờ là ID Agent hay phiên bản.
	const runningName = "edr_agent_gateway_downloads_running"
	return &downloadLimiter{
		max: limit, now: now, turns: make(map[downloadKey]*downloadTurn),
		runningGauge: registerMetric(reg, runningName, prometheus.NewGauge(prometheus.GaugeOpts{
			Name: runningName, Help: "Số lượt tải gói đang giữ chỗ trên bản Gateway này.",
		})),
		// Tạo sẵn cả hai chuỗi để /metrics có số 0 ngay từ đầu, không phải đợi lần từ chối đầu.
		rejectedFull:     rejected.WithLabelValues("full"),
		rejectedTurnOver: rejected.WithLabelValues("turn_over"),
	}
}

// download là một lượt tải đang giữ chỗ. Handler gọi extend trước mỗi lần ghi và release khi xong.
type download struct {
	limiter *downloadLimiter
	turn    *downloadTurn
	// abort cắt phản hồi đang gửi. Bộ đếm gọi nó đúng một lần, ngoài limiter.mu, khi lấy lại
	// chỗ; lượt tự kết thúc thì không gọi.
	abort func()
	// timer nổ khi hết deadline và gọi expire.
	timer *time.Timer
	// deadline: hạn của lần ghi đang chạy, hoặc hạn giữ chỗ nếu tới trước. limiter.mu bảo vệ.
	deadline time.Time
	// lost: vì sao mất chỗ; nil khi chưa mất. limiter.mu bảo vệ.
	lost error
}

// acquire xin một chỗ để gửi một tệp gói. Gọi sau khi đã kiểm chứng chỉ và mở được tệp.
//
// Tham số:
//   - agentID: agent_id từ chứng chỉ.
//   - kind:    loại gói của tuyến.
//   - abort:   cách cắt phản hồi của yêu cầu này. Có thể được gọi từ goroutine khác, cả trước
//     khi acquire trả về.
//
// Trả lượt tải, phía gọi phải release nó. Trả nil khi phải từ chối bằng 503: đã hết chỗ, hoặc
// Agent vừa giữ chỗ đủ downloadTurnLimit. Trường hợp sau đồng hồ về 0 luôn, nên lần xin kế tiếp
// được xét như một Agent mới.
func (l *downloadLimiter) acquire(agentID string, kind packagecontract.Kind, abort func()) *download {
	d, replaced := l.admit(downloadKey{agentID: agentID, kind: kind}, abort)
	// Cắt ngoài mu: abort chờ goroutine ghi của kết nối nhận khung RST_STREAM, và mọi lượt tải
	// khác không nên đứng đợi việc đó.
	if replaced != nil {
		replaced.abort()
	}
	return d
}

// admit là phần của acquire chạy khi giữ mu.
//
// Trả lượt mới (nil khi từ chối), và lượt cũ của cùng khoá vừa mất chỗ mà phía gọi phải cắt (nil
// khi không có).
func (l *downloadLimiter) admit(key downloadKey, abort func()) (admitted, replaced *download) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)
	turn := l.turns[key]
	if turn != nil && turn.forgotten(now) {
		turn = nil // sweep chạy thưa hơn nên mục cũ có thể còn đó.
	}
	// Lượt cũ còn chạy thường là một kết nối đã chết mà Gateway chưa biết. Trả chỗ của nó
	// trước khi đếm, nên Agent này không bao giờ bị từ chối vì chính nó.
	if turn != nil && turn.current != nil {
		replaced = turn.current
		l.take(replaced, now, errDownloadReplaced)
	}
	if turn != nil && now.Sub(turn.started) >= downloadTurnLimit {
		// Không có lần từ chối này thì Agent vừa bị cắt nối lại ngay và lấy lại chỗ trước các
		// Agent đang chờ 10–30 giây.
		delete(l.turns, key)
		l.rejectedTurnOver.Inc()
		return nil, replaced
	}
	if l.running >= l.max {
		l.rejectedFull.Inc()
		return nil, replaced
	}
	if turn == nil {
		turn = &downloadTurn{started: now}
		l.turns[key] = turn
	}
	d := &download{limiter: l, turn: turn, abort: abort}
	d.arm(now)
	turn.current = d
	l.setRunning(l.running + 1)
	return d, replaced
}

// extend gia hạn cho lần ghi sắp chạy: downloadWriteTimeout kể từ bây giờ, nhưng không quá lúc
// hết downloadTurnLimit của Agent.
//
// Trả nil khi được ghi; lý do mất chỗ khi Gateway đã lấy lại chỗ, phía gọi không ghi nữa.
func (d *download) extend() error {
	d.limiter.mu.Lock()
	defer d.limiter.mu.Unlock()
	if d.lost != nil {
		return d.lost
	}
	d.arm(d.limiter.now())
	return nil
}

// release trả chỗ khi lượt tải kết thúc, dù xong hay hỏng. Gọi nhiều lần cũng chỉ trả một lần, và
// không đụng tới chỗ của lượt khác đã thay nó.
//
// Trả lý do mất chỗ khi Gateway đã cắt lượt này trước đó; nil khi nó tự kết thúc.
func (d *download) release() error {
	d.limiter.mu.Lock()
	defer d.limiter.mu.Unlock()
	if d.turn.current == d {
		d.limiter.take(d, d.limiter.now(), nil)
	}
	return d.lost
}

// expire chạy khi timer nổ: Agent không nhận được gì trong downloadWriteTimeout, hoặc đã giữ chỗ
// đủ downloadTurnLimit. Trả chỗ ngay rồi mới cắt, vì goroutine đang ghi có thể còn đứng trong
// lần ghi hỏng thêm một lúc.
func (d *download) expire() {
	if d.limiter.reclaim(d) {
		d.abort()
	}
}

// reclaim lấy lại chỗ của d nếu nó đã hết hạn thật. Trả true khi phía gọi phải cắt d.
func (l *downloadLimiter) reclaim(d *download) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	// Timer có thể nổ đúng lúc lượt vừa kết thúc, vừa bị thay, hoặc vừa được extend gia hạn
	// (khi đó nó đã được đặt lại và sẽ nổ lần nữa).
	if d.turn.current != d || now.Before(d.deadline) {
		return false
	}
	reason := errDownloadStalled
	if now.Sub(d.turn.started) >= downloadTurnLimit {
		reason = errDownloadTurnOver
	}
	l.take(d, now, reason)
	return true
}

// arm đặt deadline và timer cho một lần ghi bắt đầu ở now. Phía gọi giữ mu.
func (d *download) arm(now time.Time) {
	d.deadline = now.Add(downloadWriteTimeout)
	if end := d.turn.started.Add(downloadTurnLimit); end.Before(d.deadline) {
		d.deadline = end
	}
	if d.timer == nil {
		d.timer = time.AfterFunc(d.deadline.Sub(now), d.expire)
		return
	}
	d.timer.Reset(d.deadline.Sub(now))
}

// take lấy chỗ khỏi lượt d đang chạy. Phía gọi giữ mu và đã biết d.turn.current == d.
//
// Tham số:
//   - now:    lúc lượt kết thúc; downloadTurnMemory tính từ đây.
//   - reason: vì sao lấy lại; nil khi lượt tự kết thúc.
func (l *downloadLimiter) take(d *download, now time.Time, reason error) {
	d.timer.Stop() // Nổ rồi thì thôi: reclaim thấy d không còn là lượt hiện tại và bỏ qua.
	d.lost = reason
	d.turn.current, d.turn.ended = nil, now
	l.setRunning(l.running - 1)
}

// setRunning đổi số chỗ đang giữ cùng số đo của nó. Phía gọi giữ mu.
func (l *downloadLimiter) setRunning(n int) {
	l.running = n
	l.runningGauge.Set(float64(n))
}

// forgotten báo Agent đã nghỉ đủ lâu để đồng hồ giữ chỗ cũ không còn tính.
func (t *downloadTurn) forgotten(now time.Time) bool {
	return t.current == nil && now.Sub(t.ended) > downloadTurnMemory
}

// sweep xoá các đồng hồ không còn tính, mỗi downloadTurnMemory một lần, để turns không giữ mọi
// Agent từng tải gói. Phía gọi giữ mu.
func (l *downloadLimiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < downloadTurnMemory {
		return
	}
	for key, turn := range l.turns {
		if turn.forgotten(now) {
			delete(l.turns, key)
		}
	}
	l.lastSweep = now
}

// downloadRetryAfter bốc số giây cho header Retry-After của một lần từ chối. Bốc ở server để
// Agent bản nào cũng được rải ra, không phải nhớ tự làm (06.21 mục 11).
func downloadRetryAfter() int {
	return downloadRetryAfterMin + rand.IntN(downloadRetryAfterMax-downloadRetryAfterMin+1) // #nosec G404 -- chỉ rải thời điểm thử lại, không phải bí mật.
}

// downloadWriter gửi thân phản hồi của một lượt tải, mỗi lần ghi xin gia hạn trước. Nó chỉ lộ ba
// phương thức của http.ResponseWriter, nên http.ServeContent không tìm thấy ReadFrom và luôn đi
// qua Write, từng đoạn 32 KiB.
type downloadWriter struct {
	http.ResponseWriter
	turn *download
}

// Write gửi p. Trả lý do mất chỗ, không gửi gì, khi Gateway đã lấy lại chỗ; ngoài ra là kết quả
// của kết nối.
func (w downloadWriter) Write(p []byte) (int, error) {
	if err := w.turn.extend(); err != nil {
		return 0, err
	}
	return w.ResponseWriter.Write(p)
}

// responseCutter cắt phản hồi của một yêu cầu từ goroutine khác. Lần ghi đang treo chỉ thoát ra
// theo cách này: huỷ context của yêu cầu không đánh thức nó.
type responseCutter struct {
	controller *http.ResponseController

	mu   sync.Mutex
	done bool // Handler đã xong.
}

// cut làm hỏng lần ghi đang chạy và mọi lần ghi sau, không đợi handler thoát.
func (c *responseCutter) cut() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.done {
		return
	}
	// Một hạn đã qua: HTTP/2 gửi RST_STREAM cho riêng luồng này, phiên gRPC trên cùng kết nối
	// không sao; HTTP/1.1 làm hỏng lần ghi rồi đóng kết nối. Lỗi duy nhất là
	// http.ErrNotSupported, với ResponseWriter giả của bài thử: khi đó Write kế tiếp vẫn dừng
	// vì extend đã trả lỗi.
	_ = c.controller.SetWriteDeadline(time.Unix(1, 0))
}

// finish chặn mọi lần cut sau này. Handler gọi trước khi trả về: net/http dùng lại vùng nhớ của
// ResponseWriter sau đó, và đặt hạn lên nó sẽ panic hoặc cắt nhầm yêu cầu kế tiếp của kết nối.
func (c *responseCutter) finish() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.done = true
}
