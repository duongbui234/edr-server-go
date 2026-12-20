package agentsim

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// eventLookup là phần Event Search chế độ tải cần, qua API Gateway như
// người dùng Console (seam 1 của spec Phase 2): tra một ID và đọc một trang.
type eventLookup interface {
	// visible trả true khi chi tiết sự kiện eventID đã tra được, false khi
	// API trả 404; lỗi khi API lỗi (kho dừng, mạng đứt, phiên không hợp lệ).
	visible(ctx context.Context, eventID string) (bool, error)
	// page đọc trang đầu danh sách sự kiện trong [from, to) với tối đa limit
	// dòng; trả số dòng nhận được hoặc lỗi.
	page(ctx context.Context, from, to time.Time, limit int) (int, error)
}

// Trạng thái cuối của một mẫu.
const (
	// sampleVisible: đã tra được qua chi tiết theo ID.
	sampleVisible = "visible"
	// sampleTimeout: chưa tra được khi hết hạn hỏi của mẫu hoặc hết bài thử.
	sampleTimeout = "timeout"
	// sampleSkipped: không hỏi vì đã đủ số mẫu đang chờ (bảo vệ vòng hỏi khi
	// kho dừng lâu); không tính vào phân vị độ trễ.
	sampleSkipped = "skipped"
)

// probeSample là một bản ghi được lấy mẫu để đo từ lúc phát sinh tới lúc tra
// được (kế hoạch Q33, "Cách đo").
type probeSample struct {
	// Agent: chỉ số Agent trong bài thử (tên LOAD-%03d).
	Agent int
	// Seq: record_seq của bản ghi trong luồng TELEMETRY.
	Seq int64
	// EventID: ID theo 06.4 mục 2 (rawcontract.EventID).
	EventID string
	// EventAt: giờ phát sinh (giờ ghi vào bản ghi), mang số đọc đơn điệu.
	EventAt time.Time
	// AckedAt: giờ Agent nhận Ack của lô chứa bản ghi; vòng hỏi bắt đầu từ đây.
	AckedAt time.Time
	// VisibleAt: giờ nhận phản hồi 200 đầu tiên; zero khi chưa thấy.
	VisibleAt time.Time
	// Polls, Errors: số lần hỏi và số lần hỏi lỗi.
	Polls, Errors int
	// Status: sampleVisible, sampleTimeout hoặc sampleSkipped; rỗng khi đang hỏi.
	Status string
	// next: giờ hỏi lần kế tiếp.
	next time.Time
}

// sampleProber hỏi Event Search mỗi chu kỳ cho từng mẫu tới khi thấy ID
// (kế hoạch Q33). Một goroutine chạy run; các Agent gọi submit khi nhận Ack.
// Hỏi tuần tự từng mẫu: cùng tài khoản với vòng đọc trang thì tổng số truy
// vấn đồng thời của tài khoản là 2, đúng trần mỗi người của API (Q25–Q26).
type sampleProber struct {
	// lookup: client API Gateway (apiProbe), test thay bằng bản giả.
	lookup eventLookup
	// clock: đồng hồ đo độ trễ và chờ giữa hai lượt hỏi.
	clock Clock
	// interval: chu kỳ hỏi một mẫu; mặc định một giây như kế hoạch.
	interval time.Duration
	// maxPending: số mẫu đang hỏi tối đa. Khi kho dừng, mẫu dồn lại; quá
	// trần thì mẫu mới bị bỏ qua thay vì làm mỗi mẫu được hỏi thưa đi.
	maxPending int
	// timeout: hạn hỏi một mẫu, tính từ giờ phát sinh.
	timeout time.Duration
	// mu giữ incoming, pending (đếm) và done giữa run và submit.
	mu       sync.Mutex
	incoming []probeSample
	pending  int
	done     []probeSample
}

// newSampleProber tạo vòng hỏi mẫu chưa chạy.
//
// Tham số:
//   - lookup:     client tra cứu.
//   - clock:      đồng hồ (Config.Clock).
//   - maxPending: số mẫu đang hỏi tối đa, dương.
//   - timeout:    hạn hỏi một mẫu tính từ giờ phát sinh.
func newSampleProber(lookup eventLookup, clock Clock, maxPending int, timeout time.Duration) *sampleProber {
	return &sampleProber{lookup: lookup, clock: clock, interval: time.Second, maxPending: maxPending, timeout: timeout}
}

// submit đưa một mẫu vào vòng hỏi; đã đủ maxPending mẫu đang hỏi thì ghi
// mẫu là bỏ qua. An toàn cho nhiều goroutine.
//
// Tham số:
//   - s: mẫu đã nhận Ack (EventID, EventAt, AckedAt đã điền).
func (p *sampleProber) submit(s probeSample) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.pending >= p.maxPending {
		s.Status = sampleSkipped
		p.done = append(p.done, s)
		return
	}
	p.pending++
	s.next = s.AckedAt // Hỏi lần đầu ngay khi có Ack.
	p.incoming = append(p.incoming, s)
}

// results trả mọi mẫu đã có trạng thái cuối. Gọi sau khi run trả.
func (p *sampleProber) results() []probeSample {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]probeSample(nil), p.done...)
}

// finish ghi trạng thái cuối của một mẫu đang hỏi.
//
// Tham số:
//   - s:      mẫu vừa có kết quả (giờ phát sinh, giờ tra được nếu có).
//   - status: trạng thái cuối ghi vào cột status của samples.csv,
//     sampleVisible (tra được) hoặc sampleTimeout (quá hạn).
func (p *sampleProber) finish(s probeSample, status string) {
	s.Status = status
	p.mu.Lock()
	defer p.mu.Unlock()
	p.pending--
	p.done = append(p.done, s)
}

// run hỏi các mẫu tới khi stop đóng và không còn mẫu, hoặc stop đã đóng
// được grace mà vẫn còn mẫu (các mẫu đó thành quá hạn), hoặc ctx huỷ.
//
// Tham số:
//   - ctx:   huỷ thì dừng ngay; mẫu còn lại thành quá hạn.
//   - stop:  đóng khi Agent đã ngừng gửi, không còn mẫu mới.
//   - grace: thời gian chờ thêm sau stop cho các mẫu còn hỏi dở.
func (p *sampleProber) run(ctx context.Context, stop <-chan struct{}, grace time.Duration) {
	var (
		active   []probeSample
		deadline time.Time // Hạn cuối sau khi stop đóng; zero khi chưa đóng.
	)
	for {
		p.mu.Lock()
		active = append(active, p.incoming...)
		p.incoming = nil
		p.mu.Unlock()
		if deadline.IsZero() {
			select {
			case <-stop:
				deadline = p.clock.Now().Add(grace)
			default:
			}
		}
		now := p.clock.Now()
		ended := ctx.Err() != nil || (!deadline.IsZero() && !now.Before(deadline))
		if ended || (!deadline.IsZero() && len(active) == 0 && p.idle()) {
			for _, s := range active {
				p.finish(s, sampleTimeout)
			}
			return
		}
		next := now.Add(p.interval)
		kept := active[:0]
		for _, s := range active {
			if s.next.After(now) {
				kept = append(kept, s)
				next = minTime(next, s.next)
				continue
			}
			s.Polls++
			ok, err := p.lookup.visible(ctx, s.EventID)
			answered := p.clock.Now()
			switch {
			case err != nil:
				s.Errors++
			case ok:
				s.VisibleAt = answered
				p.finish(s, sampleVisible)
				continue
			}
			if answered.Sub(s.EventAt) >= p.timeout {
				p.finish(s, sampleTimeout)
				continue
			}
			// Chu kỳ tính từ lúc bắt đầu lần hỏi này, như "hỏi mỗi giây".
			s.next = now.Add(p.interval)
			next = minTime(next, s.next)
			kept = append(kept, s)
		}
		active = kept
		// Chờ tới mẫu sớm nhất, nhưng thức dậy sau tối đa 100 ms để nhận mẫu
		// mới và thấy stop đóng.
		wait := min(max(next.Sub(p.clock.Now()), 0), 100*time.Millisecond)
		select {
		case <-ctx.Done():
		case <-p.clock.After(wait):
		}
	}
}

// idle cho biết không còn mẫu nào đang chờ trong incoming.
func (p *sampleProber) idle() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.incoming) == 0
}

// pageSample là một lần đọc trang 50 dòng trong 24 giờ (kế hoạch Q31).
type pageSample struct {
	// StartedAt: giờ bắt đầu gửi yêu cầu.
	StartedAt time.Time
	// Elapsed: thời gian tới khi đọc xong phản hồi, đo bằng đồng hồ đơn điệu.
	Elapsed time.Duration
	// Items: số dòng nhận được.
	Items int
	// Err: lỗi của lần đọc; rỗng khi thành công.
	Err string
}

// apiProbe là client HTTPS của API Gateway cho chế độ tải: đăng nhập như
// người dùng Console rồi gọi GET /api/v1/events và GET
// /api/v1/events/{event_id} (06.23). An toàn cho nhiều goroutine.
type apiProbe struct {
	// base: gốc URL của API Gateway, ví dụ "https://api-gateway:8443".
	base string
	// origin: EDR_API_GATEWAY_ORIGIN của lab; API Gateway chỉ nhận đăng nhập
	// mang đúng Origin này.
	origin string
	// user, password: tài khoản chỉ đọc lab-load tạo cho bài thử. Mật khẩu
	// đọc từ biến môi trường, không ghi vào log.
	user, password string
	// client: HTTP client tin chứng chỉ Console của lab.
	client *http.Client
	// mu giữ cookie phiên khi hai vòng hỏi cùng đăng nhập lại.
	mu sync.Mutex
	// cookie: cookie phiên nhận khi đăng nhập; nil khi chưa đăng nhập.
	cookie *http.Cookie
}

// errSessionInvalid: API trả 401 (phiên hết hiệu lực); do phía gọi đăng nhập lại.
var errSessionInvalid = errors.New("phiên Console không còn hiệu lực")

// login đăng nhập và lưu cookie phiên.
//
// Tham số:
//   - ctx: huỷ thì bỏ yêu cầu.
//
// Trả lỗi khi API không trả 200 hoặc không đặt cookie phiên.
func (p *apiProbe) login(ctx context.Context) error {
	body, err := json.Marshal(map[string]string{"username": p.user, "password": p.password})
	if err != nil {
		return err
	}
	// body chứa mật khẩu dạng rõ: xoá ở mọi nhánh thoát (CODING_STANDARDS, Bí
	// mật trong bộ nhớ). Chạy khi hàm trả về, sau khi client đã gửi xong thân.
	defer clear(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.base+"/api/v1/auth/login", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Origin", p.origin) // API Gateway từ chối đăng nhập khác origin.
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("đăng nhập Console: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body) // Đọc hết để dùng lại kết nối.
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("đăng nhập Console: HTTP %d", resp.StatusCode)
	}
	for _, c := range resp.Cookies() {
		if c.Value != "" {
			p.mu.Lock()
			// Chép cookie để tự gắn vào các yêu cầu sau (AddCookie chỉ gửi tên và
			// giá trị). Các cờ ghi lại đúng như cookie phiên Console (__Host-…) để
			// bản chép không trông như một cookie kém an toàn hơn bản gốc.
			p.cookie = &http.Cookie{
				Name:     c.Name,                  // Tên cookie phiên API Gateway đặt.
				Value:    c.Value,                 // Mã phiên; ai có nó là có phiên đăng nhập.
				Secure:   true,                    // Chỉ gửi qua HTTPS.
				HttpOnly: true,                    // Không cho mã trang đọc (giữ như bản gốc).
				SameSite: http.SameSiteStrictMode, // Không gửi kèm yêu cầu từ trang khác.
			}
			p.mu.Unlock()
			return nil
		}
	}
	return errors.New("đăng nhập Console: không có cookie phiên")
}

// get gửi GET path với cookie phiên; chưa đăng nhập hoặc nhận 401 thì đăng
// nhập lại một lần rồi gửi lại.
//
// Tham số:
//   - ctx:  huỷ thì bỏ yêu cầu.
//   - path: đường dẫn kèm query, bắt đầu bằng "/api/v1/".
//
// Trả mã HTTP và thân phản hồi; lỗi mạng, lỗi đăng nhập hoặc 401 lặp lại.
func (p *apiProbe) get(ctx context.Context, path string) (int, []byte, error) {
	for attempt := 0; ; attempt++ {
		p.mu.Lock()
		cookie := p.cookie
		p.mu.Unlock()
		if cookie == nil {
			if err := p.login(ctx); err != nil {
				return 0, nil, err
			}
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.base+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Origin", p.origin)
		req.AddCookie(cookie)
		resp, err := p.client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return 0, nil, err
		}
		if resp.StatusCode == http.StatusUnauthorized {
			if attempt > 0 {
				return resp.StatusCode, nil, errSessionInvalid
			}
			// Phiên hết hạn hoặc bị IAM kết thúc (IP đổi sau khi gắn lại
			// mạng): bỏ cookie để vòng sau đăng nhập lại.
			p.mu.Lock()
			if p.cookie == cookie {
				p.cookie = nil
			}
			p.mu.Unlock()
			continue
		}
		return resp.StatusCode, body, nil
	}
}

// visible hiện thực eventLookup: GET /api/v1/events/{event_id}.
//
// Tham số:
//   - ctx:     huỷ thì bỏ yêu cầu.
//   - eventID: ID logic của sự kiện mẫu, do simulator tính như Gateway.
//
// Trả true khi API trả 200, false khi 404 (chưa vào kho hoặc chưa tra
// được); lỗi khi không gửi được yêu cầu hay API trả mã khác.
func (p *apiProbe) visible(ctx context.Context, eventID string) (bool, error) {
	code, _, err := p.get(ctx, "/api/v1/events/"+url.PathEscape(eventID))
	if err != nil {
		return false, err
	}
	switch code {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	}
	return false, fmt.Errorf("tra sự kiện: HTTP %d", code)
}

// page hiện thực eventLookup: GET /api/v1/events?from&to&limit, theo giờ
// phát sinh (mặc định của API), không lọc Agent, để truy vấn phải loại bản
// sao trên mọi nhóm như trang Sự kiện (R7).
//
// Tham số:
//   - ctx:      huỷ thì bỏ yêu cầu.
//   - from, to: khoảng giờ phát sinh của trang (bài đo dùng 24 giờ qua).
//   - limit:    cỡ trang (50 theo kế hoạch).
//
// Trả số dòng của trang; lỗi khi không gửi được yêu cầu, API trả khác 200
// hay thân không phải JSON có items.
func (p *apiProbe) page(ctx context.Context, from, to time.Time, limit int) (int, error) {
	q := url.Values{}
	q.Set("from", from.UTC().Format(apiTimeLayout))
	q.Set("to", to.UTC().Format(apiTimeLayout))
	q.Set("limit", fmt.Sprint(limit))
	code, body, err := p.get(ctx, "/api/v1/events?"+q.Encode())
	if err != nil {
		return 0, err
	}
	if code != http.StatusOK {
		return 0, fmt.Errorf("đọc trang sự kiện: HTTP %d", code)
	}
	var out struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return 0, fmt.Errorf("đọc trang sự kiện: %w", err)
	}
	return len(out.Items), nil
}

// apiTimeLayout: RFC 3339 với đúng ba chữ số mili giây, khuôn API nhận cho
// from và to (06.23: mili giây, không nano giây).
const apiTimeLayout = "2006-01-02T15:04:05.000Z07:00"
