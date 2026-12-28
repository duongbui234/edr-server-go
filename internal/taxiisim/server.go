// Package taxiisim là server TAXII 2.1 giả lập, cho test tích hợp và lab Compose: nó đóng vai
// server tin tình báo của tổ chức mà Integration Service kéo IoC về. Nội dung, cách phân trang
// và các kiểu lỗi đổi được lúc đang chạy. Không phải mã sản phẩm.
package taxiisim

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// CollectionPath là đường dẫn của collection duy nhất; URL khai ở trang Tích hợp là
	// https://<server> cộng đường này.
	CollectionPath = "/api/collections/91a7b528-80eb-42ed-a74d-c6fbd5a26116/"
	mediaType      = "application/taxii+json;version=2.1" // Content-Type của TAXII 2.1.
	keptRequests   = 1000                                 // Số yêu cầu nhiều nhất được nhớ cho test đọc lại.
)

// Scenario là nội dung và cách cư xử của server. Giá trị rỗng là server ngoan, không đăng nhập,
// trả mọi đối tượng trong một trang.
type Scenario struct {
	Objects  []json.RawMessage `json:"objects"`   // Đối tượng STIX của collection, theo thứ tự server nhận.
	PageSize int               `json:"page_size"` // Số đối tượng mỗi trang; 0 là một trang.

	Username string `json:"username"` // Khác rỗng: đòi HTTP Basic với Password.
	Password string `json:"password"`
	Token    string `json:"token"` // Khác rỗng: đòi "Bearer <token>", bỏ qua Username.

	Status      int    `json:"status"`       // Khác 0: mọi yêu cầu đã đăng nhập nhận mã này.
	Location    string `json:"location"`     // Header Location kèm Status, để thử chuyển hướng.
	ContentType string `json:"content_type"` // Khác rỗng: trả sai Content-Type này.
	DelayMillis int    `json:"delay_millis"` // Chờ trước khi trả lời, để thử quá hạn.
	Endless     bool   `json:"endless"`      // Luôn báo còn trang với next mới mà đối tượng không đổi.
	Unreadable  bool   `json:"unreadable"`   // Collection có can_read = false.
}

// Request là một yêu cầu server đã nhận, để test biết client đã hỏi gì.
type Request struct {
	Path          string     // Đường dẫn.
	Query         url.Values // Bộ lọc và con trỏ trang.
	Authorization string     // Header Authorization nguyên văn.
}

// Server là server TAXII giả lập. Dùng được từ nhiều goroutine.
type Server struct {
	mu       sync.Mutex
	scenario Scenario  // Kịch bản đang áp.
	added    time.Time // Giờ nhận của đối tượng đầu, cho header X-TAXII-Date-Added-Last.
	requests []Request // Yêu cầu từ lần Set gần nhất.
}

// New dựng server với kịch bản ban đầu.
func New(scenario Scenario) *Server {
	s := &Server{}
	s.Set(scenario)
	return s
}

// Set thay kịch bản và quên các yêu cầu đã nhận.
func (s *Server) Set(scenario Scenario) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scenario, s.added, s.requests = scenario, time.Now().UTC(), nil
}

// Requests trả bản sao các yêu cầu đã nhận từ lần Set gần nhất.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

// ServeHTTP trả lời theo kịch bản đang áp.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	scenario, added := s.scenario, s.added
	if len(s.requests) < keptRequests {
		s.requests = append(s.requests, Request{Path: r.URL.Path, Query: r.URL.Query(), Authorization: r.Header.Get("Authorization")})
	}
	s.mu.Unlock()

	if scenario.DelayMillis > 0 {
		select {
		case <-time.After(time.Duration(scenario.DelayMillis) * time.Millisecond):
		case <-r.Context().Done(): // Client bỏ cuộc thì thôi.
			return
		}
	}
	switch {
	case !authorized(scenario, r):
		w.Header().Set("WWW-Authenticate", `Basic realm="taxii"`)
		w.WriteHeader(http.StatusUnauthorized)
	case scenario.Status != 0:
		if scenario.Location != "" {
			w.Header().Set("Location", scenario.Location)
		}
		w.WriteHeader(scenario.Status)
	case !strings.Contains(r.Header.Get("Accept"), mediaType): // Client phải xin đúng phiên bản.
		w.WriteHeader(http.StatusNotAcceptable)
	case r.URL.Path == CollectionPath:
		reply(w, scenario, map[string]any{
			"id":        "91a7b528-80eb-42ed-a74d-c6fbd5a26116",
			"title":     "EDR Lab",
			"can_read":  !scenario.Unreadable,
			"can_write": false,
		})
	case r.URL.Path == CollectionPath+"objects/":
		page(w, r, scenario, added)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// authorized cho biết yêu cầu mang đúng thông tin đăng nhập mà kịch bản đòi.
func authorized(scenario Scenario, r *http.Request) bool {
	switch {
	case scenario.Token != "":
		return equal(r.Header.Get("Authorization"), "Bearer "+scenario.Token)
	case scenario.Username != "":
		user, password, ok := r.BasicAuth()
		return ok && equal(user, scenario.Username) && equal(password, scenario.Password)
	default:
		return true
	}
}

// equal so hai chuỗi bí mật trong thời gian không phụ thuộc chỗ khác nhau.
func equal(got, want string) bool { return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1 }

// page trả một trang đối tượng. Con trỏ "next" là vị trí của đối tượng đầu trang sau; ở chế độ
// Endless nó là số thứ tự trang, và trang nào cũng là trang đầu.
func page(w http.ResponseWriter, r *http.Request, scenario Scenario, added time.Time) {
	next := 0
	if text := r.URL.Query().Get("next"); text != "" {
		number, err := strconv.Atoi(text)
		if err != nil || number < 0 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		next = number
	}
	total := len(scenario.Objects)
	size := scenario.PageSize
	if size <= 0 {
		size = total
	}
	start := min(next, total)
	if scenario.Endless {
		start = 0
	}
	end := min(start+size, total)

	envelope := struct {
		More    bool              `json:"more"`              // Còn trang sau.
		Next    string            `json:"next,omitempty"`    // Con trỏ của trang sau.
		Objects []json.RawMessage `json:"objects,omitempty"` // TAXII bỏ trường này khi rỗng.
	}{Objects: scenario.Objects[start:end]}
	switch {
	case scenario.Endless:
		envelope.More, envelope.Next = true, strconv.Itoa(next+1)
	case end < total:
		envelope.More, envelope.Next = true, strconv.Itoa(end)
	}
	if end > start {
		// Mỗi đối tượng được nhận sau đối tượng trước một micro giây.
		w.Header().Set("X-TAXII-Date-Added-First", stamp(added.Add(time.Duration(start)*time.Microsecond)))
		w.Header().Set("X-TAXII-Date-Added-Last", stamp(added.Add(time.Duration(end-1)*time.Microsecond)))
	}
	reply(w, scenario, envelope)
}

// reply ghi body dạng JSON với Content-Type của TAXII, hay Content-Type sai của kịch bản.
func reply(w http.ResponseWriter, scenario Scenario, body any) {
	contentType := mediaType
	if scenario.ContentType != "" {
		contentType = scenario.ContentType
	}
	data, err := json.Marshal(body)
	if err != nil { // Kịch bản mang đối tượng không phải JSON.
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentType)
	_, _ = w.Write(data) // Client đã bỏ kết nối thì không còn gì để làm.
}

// stamp viết giờ theo dạng TAXII: RFC 3339 UTC với micro giây.
func stamp(at time.Time) string { return at.UTC().Format("2006-01-02T15:04:05.000000Z") }

// Indicator dựng một đối tượng indicator STIX 2.1 tối thiểu.
//
// Tham số:
//   - number:   số thứ tự, thành phần cuối của id; cùng số là cùng một chỉ dấu.
//   - pattern:  mẫu STIX, ví dụ "[ipv4-addr:value = '203.0.113.7']".
//   - modified: phiên bản của chỉ dấu.
func Indicator(number int, pattern string, modified time.Time) json.RawMessage {
	data, _ := json.Marshal(map[string]any{ // Chỉ gồm chuỗi nên Marshal không lỗi.
		"type":         "indicator",
		"spec_version": "2.1",
		"id":           fmt.Sprintf("indicator--00000000-0000-4000-8000-%012d", number),
		"created":      stamp(modified),
		"modified":     stamp(modified),
		"valid_from":   stamp(modified),
		"pattern_type": "stix",
		"pattern":      pattern,
		"name":         fmt.Sprintf("Chỉ dấu mẫu %d", number),
	})
	return data
}

// Sample là kịch bản mặc định của lab: vài chỉ dấu nhận được và vài chỉ dấu bị bỏ, để trang Tích
// hợp có số đếm cho cả hai.
func Sample(now time.Time) Scenario {
	patterns := []string{
		"[file:hashes.'SHA-256' = '9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08']",
		"[file:hashes.'SHA-1' = 'a94a8fe5ccb19ba61c4c0873d391e987982fbbd3']",
		"[file:hashes.MD5 = '098f6bcd4621d373cade4e832627b4f6']",
		"[ipv4-addr:value = '203.0.113.7']",
		"[ipv4-addr:value = '198.51.100.23']",
		"[ipv4-addr:value = '10.0.0.1']",           // IP nội bộ: bị bỏ.
		"[domain-name:value = 'xau.example.test']", // Tên miền: chưa hỗ trợ.
	}
	scenario := Scenario{PageSize: 3}
	for i, pattern := range patterns {
		scenario.Objects = append(scenario.Objects, Indicator(i+1, pattern, now))
	}
	return scenario
}
