// Package taxii là client HTTPS của server TAXII 2.1 (06.22 mục 37): nối qua outbound.Dialer,
// kiểm collection, đọc từng trang đối tượng trong các trần của mục 37.4 và đổi mọi lỗi sang
// mã ở mục 37.5. Không chạm database, và ngoài type với modified không hiểu gì về STIX: phần
// đó là của internal/iocread.
//
// TAXII 2.1 là giao thức HTTP để lấy tin tình báo: server chia dữ liệu thành các collection,
// mỗi collection trả đối tượng STIX (JSON) theo trang.
package taxii

import (
	"cmp"
	"context"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"hash/maphash"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
)

const (
	// mediaType và version là khuôn phản hồi mà TAXII 2.1 bắt buộc.
	mediaType = "application/taxii+json"
	version   = "2.1"
	// pageSize là số đối tượng xin mỗi trang; server có thể trả ít hơn.
	pageSize = 1000
	// maxMark là độ dài dài nhất của X-TAXII-Date-Added-Last được giữ (cột added_mark).
	maxMark = 64
	// maxNext là độ dài dài nhất của con trỏ trang "next" được gửi lại.
	maxNext = 8 << 10
	// maxRetryAfter chặn một Retry-After vô lý làm tràn time.Duration; bên gọi còn giới hạn chặt hơn.
	maxRetryAfter = 24 * time.Hour
)

// Limits là các trần với một server xấu (06.22 mục 37.4). Trường để 0 nhận giá trị mặc
// định; test đặt giá trị nhỏ để chạm trần nhanh.
type Limits struct {
	PageBytes      int64         // Một phản hồi sau khi giải nén gzip; mặc định 10 MiB.
	TotalBytes     int64         // Cả lượt kéo; mặc định 512 MiB.
	HeaderBytes    int64         // Header của một phản hồi; mặc định 64 KiB.
	RequestTimeout time.Duration // Một yêu cầu, gồm đọc hết thân; mặc định 60 giây.
	PullTimeout    time.Duration // Cả lượt kéo; mặc định 10 phút.
	Pages          int           // Số trang một lượt; mặc định 2.000.
	IdlePages      int           // Số trang liền không có gì mới mà vẫn còn trang; mặc định 3.
	Objects        int           // Số đối tượng giữ trong bộ nhớ; mặc định 100.000.
	PageItems      int           // Số phần tử của một trang; mặc định 100.000.
}

// withDefaults trả bản sao đã điền giá trị mặc định vào mọi trường để 0.
func (l Limits) withDefaults() Limits {
	return Limits{
		PageBytes:      cmp.Or(l.PageBytes, 10<<20),
		TotalBytes:     cmp.Or(l.TotalBytes, 512<<20),
		HeaderBytes:    cmp.Or(l.HeaderBytes, 64<<10),
		RequestTimeout: cmp.Or(l.RequestTimeout, 60*time.Second),
		PullTimeout:    cmp.Or(l.PullTimeout, 10*time.Minute),
		Pages:          cmp.Or(l.Pages, 2000),
		IdlePages:      cmp.Or(l.IdlePages, 3),
		Objects:        cmp.Or(l.Objects, 100_000),
		PageItems:      cmp.Or(l.PageItems, 100_000),
	}
}

// Endpoint là một collection cần đọc.
type Endpoint struct {
	// URL là URL của collection: https, không truy vấn, kết thúc bằng "/". Đã kiểm lúc lưu.
	URL string
	// Authorization là nguyên giá trị header Authorization, dựng bằng BasicAuthorization hay
	// BearerAuthorization; rỗng là không đăng nhập. Chứa bí mật nên không bao giờ vào log.
	Authorization string
	// RootCAs là CA tin cậy: nạp CA riêng thì chỉ tin CA đó; nil là CA của hệ điều hành.
	RootCAs *x509.CertPool
}

// BasicAuthorization dựng giá trị header cho đăng nhập Basic. Bên gọi clear password ngay
// sau đó; chuỗi trả về thì không xoá được.
//
// Tham số: user là tên đăng nhập (không chứa ':'), password là mật khẩu dạng rõ.
func BasicAuthorization(user string, password []byte) string {
	pair := make([]byte, 0, len(user)+1+len(password)) // Đủ chỗ ngay để append không để lại bản sao.
	pair = append(append(append(pair, user...), ':'), password...)
	defer clear(pair)
	return "Basic " + base64.StdEncoding.EncodeToString(pair)
}

// BearerAuthorization dựng giá trị header cho token Bearer. Bên gọi clear token ngay sau đó.
func BearerAuthorization(token []byte) string { return "Bearer " + string(token) }

// Query là phạm vi của một lượt đọc.
type Query struct {
	AddedAfter time.Time // Chỉ xin đối tượng server nhận sau giờ này.
	MaxPages   int       // Dừng sau từng này trang, đánh dấu Partial; 0 là đọc hết.
	// Keep cho biết đối tượng nào ngoài trần Limits.Objects vẫn phải trả về, theo id và JSON của nó; nil: không có. Trần
	// tính trên mọi chỉ dấu, nên bên gọi dùng nó cho đối tượng mà việc bỏ sẽ làm sai kết quả. Phần giữ thêm không quá
	// spareFactor lần trần.
	Keep func(id string, object json.RawMessage) bool
}

// Result là những gì một lượt đọc thu được, kể cả khi lượt đó hỏng ở một trang sau.
type Result struct {
	Objects []json.RawMessage // Đối tượng indicator, hoặc đối tượng không đọc được loại; phần Query.Keep giữ thêm ở cuối.
	Bad     int               // Phần tử không phải đối tượng hay lồng quá sâu.
	Dropped int               // Đối tượng cũ hơn bị bỏ vì trần Limits.Objects.
	DeepIDs []string          // id của đối tượng bị bỏ vì lồng quá sâu (đã tính trong Bad); tối đa Limits.Objects.
	Pages   int               // Số trang đã đọc trọn vẹn.
	Mark    string            // X-TAXII-Date-Added-Last lớn nhất đọc được, nguyên văn; rỗng khi không có.
	Partial bool              // Dừng vì Query.MaxPages trong khi server còn trang.
}

// Client đọc collection TAXII. Dùng lại được cho nhiều lượt cùng lúc.
type Client struct {
	dialer *outbound.Dialer // Đường nối ra ngoài duy nhất: chính sách địa chỉ và TLS.
	limits Limits           // Đã điền mặc định.
}

// NewClient dựng Client nối qua dialer với các trần limits.
func NewClient(dialer *outbound.Dialer, limits Limits) *Client {
	return &Client{dialer: dialer, limits: limits.withDefaults()}
}

// Read kiểm collection còn đó và đọc được, rồi đọc các trang đối tượng của nó.
//
// Tham số:
//   - ctx:      huỷ hay hết hạn thì lượt đọc dừng với TAXII_TIMEOUT.
//   - endpoint: collection và cách đăng nhập.
//   - query:    cửa sổ thời gian và số trang tối đa.
//
// Result luôn chứa phần đã đọc từ các trang trọn vẹn: Pages bằng 0 nghĩa là chưa đọc được
// trang nào. Lỗi là *outbound.Error mang mã ở mục 4.3 hoặc 37.5, không chứa URL đầy đủ,
// header hay thân phản hồi.
func (c *Client) Read(ctx context.Context, endpoint Endpoint, query Query) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, c.limits.PullTimeout)
	defer cancel()
	transport := &http.Transport{
		Proxy:                  nil,                         // Không qua proxy, kể cả khi có HTTP_PROXY (Q38).
		DialTLSContext:         c.dialTLS(endpoint.RootCAs), // Kiểm địa chỉ thật, chuỗi và tên chứng chỉ.
		MaxResponseHeaderBytes: c.limits.HeaderBytes,        // Header quá lớn bị cắt, không đọc hết vào bộ nhớ.
		// Mỗi yêu cầu một kết nối. Kết nối rỗi mà server còn gửi byte thì net/http tự ghi chúng vào log
		// chuẩn, và server chép được header Authorization vào đó (mục 44.1).
		DisableKeepAlives: true,
	}
	defer transport.CloseIdleConnections()
	session := &session{
		client: &http.Client{
			Transport: transport,
			// Không theo chuyển hướng nào (Đ41): phản hồi 3xx trở thành lỗi, nên mật khẩu không
			// đi theo sang máy khác và địa chỉ mới không bao giờ được nối.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		endpoint: endpoint,
		limits:   c.limits,
	}
	if err := session.checkCollection(ctx); err != nil {
		return Result{}, err
	}
	kept := keeper{limit: c.limits.Objects, keep: query.Keep, spared: map[string]int{}}
	var result Result
	err := session.readPages(ctx, query, &kept, &result)
	kept.trim()
	for _, item := range slices.Concat(kept.items, kept.spare) {
		result.Objects = append(result.Objects, item.raw)
	}
	result.Dropped = kept.dropped
	return result, err
}

// dialTLS trả hàm nối mà http.Transport gọi, tin các CA trong roots.
func (c *Client) dialTLS(roots *x509.CertPool) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, _, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, &outbound.Error{Code: contract.CodeConnectFailed, Err: err}
		}
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil {
			return nil, &outbound.Error{Code: contract.CodeConnectFailed, Err: err}
		}
		conn, err := c.dialer.DialTLS(ctx, outbound.Target{Host: host, Port: uint16(number), RootCAs: roots})
		if err != nil {
			return nil, err // Không trả conn: một con trỏ nil trong interface không phải nil.
		}
		return conn, nil
	}
}

// session là trạng thái của một lượt đọc trên một collection.
type session struct {
	client   *http.Client // Không theo chuyển hướng; nối qua outbound.
	endpoint Endpoint     // Collection đang đọc.
	limits   Limits       // Trần của lượt này.
	total    int64        // Số byte thân đã đọc trong lượt.
}

// checkCollection gọi GET lên URL collection và đòi nó là một collection đọc được.
//
// Lỗi là *outbound.Error: các mã của get, TAXII_NOT_SUPPORTED khi JSON không phải một
// collection, TAXII_FORBIDDEN khi can_read là false.
func (s *session) checkCollection(ctx context.Context) error {
	body, _, err := s.get(ctx, s.endpoint.URL, true)
	if err != nil {
		return err
	}
	var collection struct {
		ID      string `json:"id"`       // Bắt buộc theo TAXII 2.1; thiếu thì URL này không phải collection.
		CanRead *bool  `json:"can_read"` // Con trỏ để phân biệt "false" với không có trường.
	}
	if err := json.Unmarshal(body, &collection); err != nil || collection.ID == "" || collection.CanRead == nil {
		return &outbound.Error{Code: contract.CodeTAXIINotSupported, Err: errors.New("phản hồi không phải một collection TAXII")}
	}
	if !*collection.CanRead {
		return &outbound.Error{Code: contract.CodeTAXIIForbidden, Err: errors.New("collection có can_read = false")}
	}
	return nil
}

// readPages đọc các trang đối tượng cho tới khi server hết hay chạm trần, ghi đối tượng
// vào kept và số liệu vào result.
//
// Trả lỗi *outbound.Error. Trang đã đọc trọn trước lỗi vẫn nằm trong kept và result.
func (s *session) readPages(ctx context.Context, query Query, kept *keeper, result *Result) error {
	added := query.AddedAfter.UTC()
	values := url.Values{
		"match[type]":         {"indicator"},                    // Chỉ xin chỉ dấu.
		"match[version]":      {"last"},                         // Mỗi đối tượng một phiên bản, mới nhất.
		"match[spec_version]": {version},                        // STIX 2.1; bản 2.0 không đọc được.
		"limit":               {strconv.Itoa(pageSize)},         // Cỡ trang đề nghị.
		"added_after":         {added.Format(time.RFC3339Nano)}, // Cửa sổ của lượt đọc.
	}
	seed := maphash.MakeSeed()
	seen := map[uint64]bool{}  // Dấu của các đối tượng đã gặp, để biết một trang có gì mới.
	nexts := map[uint64]bool{} // Dấu của các con trỏ "next" đã gửi; không quá Limits.Pages phần tử.
	idle := 0                  // Số trang liền không có gì mới.
	var latest time.Time       // Giờ của result.Mark.
	stuck := func(format string, args ...any) error {
		return &outbound.Error{Code: contract.CodeTAXIIPagination, Err: fmt.Errorf(format, args...)}
	}
	for {
		body, header, err := s.get(ctx, s.endpoint.URL+"objects/?"+values.Encode(), false)
		if err != nil {
			return err
		}
		page, err := parseEnvelope(body, maxDepth, s.limits.PageItems)
		if err != nil {
			code := contract.CodeTAXIINotSupported
			if errors.Is(err, errTooManyItems) {
				code = contract.CodeTAXIITooLarge
			}
			return &outbound.Error{Code: code, Err: err}
		}
		result.Pages++
		result.Bad += page.bad
		result.DeepIDs = append(result.DeepIDs, page.deepIDs[:min(len(page.deepIDs), s.limits.Objects-len(result.DeepIDs))]...)
		// Bộ dấu không được lớn mãi theo một server trả vô số đối tượng nhỏ.
		if len(seen) > 2*s.limits.Objects {
			clear(seen)
		}
		fresh := false
		for _, raw := range page.objects {
			if mark := maphash.Bytes(seed, raw); !seen[mark] {
				seen[mark], fresh = true, true
			}
			kept.add(raw)
		}
		mark, markAt, marked := readMark(header)
		// Giữ mốc lớn nhất: server không buộc trả trang theo thứ tự nhận, mốc nhỏ hơn làm lượt sau đọc lại thừa.
		if marked && (result.Mark == "" || markAt.After(latest)) {
			result.Mark, latest = mark, markAt
		}
		if !page.more {
			return nil
		}
		if fresh {
			idle = 0
		} else if idle++; idle >= s.limits.IdlePages {
			return stuck("%d trang liền không có đối tượng mới mà server vẫn báo còn", idle)
		}
		switch {
		case result.Pages == query.MaxPages:
			result.Partial = true
			return nil
		case result.Pages >= s.limits.Pages:
			return stuck("quá %d trang", s.limits.Pages)
		case page.next != "":
			if len(page.next) > maxNext {
				return stuck("con trỏ next dài %d byte", len(page.next))
			}
			sum := maphash.String(seed, page.next)
			if nexts[sum] {
				return stuck("server lặp lại con trỏ next")
			}
			nexts[sum] = true
			values.Set("next", page.next) // Cùng bộ lọc, thêm con trỏ của server.
		case !marked || !markAt.After(added):
			return stuck("server báo còn trang mà không cho next, và mốc không tiến")
		default:
			// Không có next: xin phần server nhận sau đối tượng cuối của trang này.
			added = markAt
			values.Set("added_after", mark)
			values.Del("next")
		}
	}
}

// readMark đọc X-TAXII-Date-Added-Last, giờ server nhận đối tượng cuối của trang. ok=false
// khi không có, dài quá maxMark hay không phải giờ RFC 3339.
func readMark(header http.Header) (mark string, at time.Time, ok bool) {
	mark = header.Get("X-TAXII-Date-Added-Last")
	if len(mark) > maxMark {
		return "", time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339Nano, mark)
	if err != nil {
		return "", time.Time{}, false
	}
	return mark, at, true
}

// get gọi một GET và trả thân đã giải nén cùng header, trong hạn và trần của một yêu cầu.
//
// Tham số:
//   - target:     URL đầy đủ.
//   - collection: true khi gọi URL collection, để 404 nói "không có collection".
//
// Lỗi là *outbound.Error: mã kết nối, mã theo mã HTTP, TAXII_NOT_SUPPORTED khi sai
// Content-Type, TAXII_TOO_LARGE khi vượt trần byte, TAXII_TIMEOUT khi quá hạn.
func (s *session) get(ctx context.Context, target string, collection bool) ([]byte, http.Header, error) {
	ctx, cancel := context.WithTimeout(ctx, s.limits.RequestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil { // Lỗi của NewRequest in cả URL nên không bọc lại.
		return nil, nil, &outbound.Error{Code: contract.CodeTAXIINotSupported, Err: errors.New("URL của nguồn không dựng được yêu cầu")}
	}
	request.Header.Set("Accept", mediaType+";version="+version) // Server phải trả đúng phiên bản này hoặc 406.
	request.Header.Set("User-Agent", "edr-integration-service")
	if s.endpoint.Authorization != "" {
		request.Header.Set("Authorization", s.endpoint.Authorization)
	}
	response, err := s.client.Do(request)
	if err != nil {
		return nil, nil, transportError(ctx, err)
	}
	defer func() { _ = response.Body.Close() }()
	// Thân của phản hồi lỗi do bên ngoài viết: không đọc, không ghi lại.
	if err := statusError(response, collection); err != nil {
		return nil, nil, err
	}
	media, params, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || media != mediaType || params["version"] != "" && params["version"] != version {
		return nil, nil, &outbound.Error{Code: contract.CodeTAXIINotSupported, Err: errors.New("Content-Type không phải TAXII 2.1")}
	}
	// Body đã được http.Transport giải nén gzip, nên trần này chặn cả "bom" nén.
	body, err := io.ReadAll(io.LimitReader(response.Body, s.limits.PageBytes+1))
	if err == nil {
		// Hạn hết trong lúc đọc thì thân có thể bị cắt mà ReadAll không báo lỗi: đóng kết nối TLS gửi close_notify
		// trước khi đóng TCP, server đáp kịp đoạn kết thúc thân. Không xét ở đây thì thân cụt bị báo là "không phải
		// TAXII" thay vì quá hạn.
		err = ctx.Err()
	}
	if err != nil {
		return nil, nil, transportError(ctx, err)
	}
	s.total += int64(len(body))
	if int64(len(body)) > s.limits.PageBytes || s.total > s.limits.TotalBytes {
		return nil, nil, &outbound.Error{Code: contract.CodeTAXIITooLarge, Err: errors.New("server trả quá trần byte")}
	}
	return body, response.Header, nil
}

// transportError đổi lỗi của lúc gửi yêu cầu hay đọc thân sang mã. Lỗi trả về được ghi vào log, nên
// không mang chữ nào server viết: net/http chép dòng header hay dòng trạng thái hỏng vào câu lỗi, và
// server (hay thiết bị đứng giữa) đặt được header Authorization vào đó (mục 37.5, 44.1).
func transportError(ctx context.Context, err error) error {
	var wrapped *url.Error
	if errors.As(err, &wrapped) {
		err = wrapped.Err // url.Error in cả URL đầy đủ, không được vào log (mục 44.1).
	}
	var coded *outbound.Error
	var network *net.OpError
	switch {
	case errors.As(err, &coded): // Lỗi nối, phân giải, TLS của outbound.
		return coded
	case ctx.Err() != nil: // Hết hạn một yêu cầu hay cả lượt, hoặc người gọi huỷ.
		return &outbound.Error{Code: contract.CodeTAXIITimeout, Err: ctx.Err()}
	case outbound.IsTLSAlert(err): // TLS 1.3 có thể từ chối phía này sau khi bắt tay đã xong.
		return &outbound.Error{Code: contract.CodeTLSHandshakeFailed, Err: err}
	case errors.As(err, &network):
		return &outbound.Error{Code: contract.CodeConnectionLost, Err: network} // Chỉ lỗi mạng, bỏ lớp bọc.
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return &outbound.Error{Code: contract.CodeConnectionLost, Err: io.ErrUnexpectedEOF}
	default: // Còn lại là lỗi giao thức: trả lời không phải HTTP, header quá lớn, gzip hỏng.
		// Chỉ ghi kiểu lỗi, không ghi câu lỗi.
		return &outbound.Error{Code: contract.CodeTAXIINotSupported, Err: fmt.Errorf("phản hồi không đúng giao thức HTTP (%T)", err)}
	}
}

// statusError đổi mã HTTP của response sang mã lỗi của mục 37.5; 200 trả nil. Với 429 lỗi còn mang thời gian server
// bảo chờ, đọc bằng RetryAfter.
func statusError(response *http.Response, collection bool) error {
	status := response.StatusCode
	var code string
	switch {
	case status == http.StatusOK:
		return nil
	case status == http.StatusUnauthorized:
		code = contract.CodeTAXIIAuthFailed
	case status == http.StatusForbidden:
		code = contract.CodeTAXIIForbidden
	case status == http.StatusNotFound && collection:
		code = contract.CodeTAXIICollectionNotFound
	case status == http.StatusNotAcceptable:
		code = contract.CodeTAXIINotSupported
	case status == http.StatusTooManyRequests:
		code = contract.CodeTAXIIRateLimited
	case status >= 300 && status < 400:
		code = contract.CodeTAXIIRedirect
	case status >= 400:
		code = contract.CodeTAXIIServerError
	default: // 2xx khác 200: TAXII 2.1 không dùng.
		code = contract.CodeTAXIINotSupported
	}
	cause := fmt.Errorf("máy chủ trả mã HTTP %d", status)
	if status == http.StatusTooManyRequests {
		// Bọc thêm thời gian server bảo chờ, để vòng kéo đọc bằng RetryAfter.
		return &outbound.Error{Code: code, Err: &rateLimit{wait: parseRetryAfter(response.Header), err: cause}}
	}
	return &outbound.Error{Code: code, Err: cause}
}

// rateLimit là nguyên nhân của một phản hồi 429 cùng thời gian server bảo chờ.
type rateLimit struct {
	wait time.Duration // 0 khi server không nói, nói một giờ đã qua hay nói sai.
	err  error         // Chi tiết cho log.
}

// Error trả chi tiết của phản hồi.
func (r *rateLimit) Error() string { return r.err.Error() }

// Unwrap trả lỗi gốc.
func (r *rateLimit) Unwrap() error { return r.err }

// RetryAfter trả thời gian server TAXII bảo chờ khi err là lỗi của một phản hồi 429; lỗi khác trả 0.
func RetryAfter(err error) time.Duration {
	if limited, ok := errors.AsType[*rateLimit](err); ok {
		return limited.wait
	}
	return 0
}

// parseRetryAfter đọc header Retry-After: số giây, hoặc một giờ HTTP. Giờ được so với header Date của chính server, để
// đồng hồ hai máy lệch nhau không làm sai; server không gửi Date thì so với giờ máy này. Trả 0 khi không đọc được, và
// không quá maxRetryAfter.
func parseRetryAfter(header http.Header) time.Duration {
	value := header.Get("Retry-After")
	if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
		return time.Duration(min(max(seconds, 0), int64(maxRetryAfter/time.Second))) * time.Second
	}
	at, err := http.ParseTime(value)
	if err != nil {
		return 0
	}
	now, err := http.ParseTime(header.Get("Date"))
	if err != nil {
		now = time.Now()
	}
	return min(max(at.Sub(now), 0), maxRetryAfter)
}

// spareFactor: số đối tượng Query.Keep được giữ ngoài trần, tính theo số lần trần. Đủ cho mọi đối tượng một bản chép đang
// có; server trả vô số đối tượng cùng mang một giá trị đang giữ không làm bộ nhớ lớn mãi.
const spareFactor = 2

// keeper giữ tối đa limit đối tượng, mới nhất theo modified (06.22 mục 37.4).
type keeper struct {
	limit   int                                          // Trần số đối tượng.
	keep    func(id string, object json.RawMessage) bool // Query.Keep; nil: không giữ thêm.
	items   []keptItem                                   // Có thể tới gần 2×limit giữa hai lần cắt.
	spare   []keptItem                                   // Ngoài trần mà bên gọi vẫn cần, mỗi id một phiên bản.
	spared  map[string]int                               // id → vị trí trong spare.
	dropped int                                          // Số đã bỏ.
}

// keptItem là một đối tượng đang giữ.
type keptItem struct {
	modified time.Time       // Phiên bản theo server; giờ không đọc được là giá trị rỗng, bị bỏ trước.
	id       string          // id STIX; rỗng khi không đọc được.
	raw      json.RawMessage // Bản sao JSON, không trỏ vào trang.
}

// add giữ lại raw nếu nó là indicator hoặc không đọc được loại. Server có thể bỏ qua bộ lọc
// nó không hiểu, nên client vẫn tự lọc (mục 37.3).
func (k *keeper) add(raw []byte) {
	var head struct {
		Type     string `json:"type"`     // Loại đối tượng STIX.
		Modified string `json:"modified"` // Phiên bản, để giữ bản mới khi chạm trần.
		ID       string `json:"id"`       // Để Query.Keep nhận ra đối tượng khi nó nằm ngoài trần.
	}
	// Trường sai kiểu thì để rỗng; đối tượng được giữ cho iocread đếm là hỏng.
	_ = json.Unmarshal(raw, &head)
	if head.Type != "" && head.Type != "indicator" {
		return
	}
	modified, _ := time.Parse(time.RFC3339Nano, head.Modified) // Sai thì là giờ rỗng.
	k.items = append(k.items, keptItem{modified: modified, id: head.ID, raw: slices.Clone(raw)})
	if len(k.items) >= 2*k.limit { // Cắt theo đợt để không phải sắp lại ở mỗi đối tượng.
		k.trim()
	}
}

// trim cắt items còn limit đối tượng mới nhất.
func (k *keeper) trim() {
	if len(k.items) <= k.limit {
		return
	}
	slices.SortStableFunc(k.items, func(a, b keptItem) int { return b.modified.Compare(a.modified) })
	for _, item := range k.items[k.limit:] {
		if !k.save(item) {
			k.dropped++
		}
	}
	clear(k.items[k.limit:]) // Bỏ tham chiếu để bộ nhớ được thu hồi.
	k.items = k.items[:k.limit]
}

// save giữ item ngoài trần khi Query.Keep cần nó; một id chỉ giữ phiên bản mới nhất. Trả false khi item bị bỏ.
func (k *keeper) save(item keptItem) bool {
	// Đối tượng không có id thì iocread không đọc ra mục nào, giữ lại cũng không dùng được.
	if k.keep == nil || item.id == "" || !k.keep(item.id, item.raw) {
		return false
	}
	if at, ok := k.spared[item.id]; ok {
		if item.modified.After(k.spare[at].modified) {
			k.spare[at] = item
		}
		return true
	}
	if len(k.spare) >= spareFactor*k.limit {
		return false
	}
	k.spared[item.id] = len(k.spare)
	k.spare = append(k.spare, item)
	return true
}
