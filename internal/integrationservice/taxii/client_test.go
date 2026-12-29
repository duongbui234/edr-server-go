package taxii_test

import (
	"compress/gzip"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/taxii"
)

// anyAddress cho nối tới mọi địa chỉ: server giả chạy trên loopback.
type anyAddress struct{}

func (anyAddress) Check(netip.Addr) error { return nil }

// blockAll chặn mọi địa chỉ, như đích nằm trong dải bị chặn.
type blockAll struct{}

func (blockAll) Check(netip.Addr) error { return fmt.Errorf("địa chỉ bị chặn") }

// request là một yêu cầu server giả đã nhận.
type request struct {
	path          string
	query         url.Values
	accept        string
	authorization string
}

// fake là server TAXII giả: trả collection ở /c/ và gọi page cho từng trang của
// /c/objects/.
type fake struct {
	collection func(w http.ResponseWriter, r *http.Request)        // nil: collection đọc được.
	page       func(w http.ResponseWriter, r *http.Request, n int) // n đếm từ 1.

	mu       sync.Mutex
	requests []request
	pages    int
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests = append(f.requests, request{r.URL.Path, r.URL.Query(), r.Header.Get("Accept"), r.Header.Get("Authorization")})
	isPage := r.URL.Path == "/c/objects/"
	if isPage {
		f.pages++
	}
	n := f.pages
	f.mu.Unlock()
	switch {
	case isPage:
		f.page(w, r, n)
	case f.collection != nil:
		f.collection(w, r)
	default:
		answer(w, `{"id":"91a7b528-80eb-42ed-a74d-c6fbd5a26116","title":"CERT","can_read":true,"can_write":false}`)
	}
}

func (f *fake) seen() []request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]request(nil), f.requests...)
}

// answer trả body với đúng Content-Type của TAXII 2.1.
func answer(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/taxii+json;version=2.1")
	_, _ = io.WriteString(w, body)
}

// indicator trả một đối tượng indicator tối thiểu.
func indicator(id int, modified string) string {
	return fmt.Sprintf(`{"type":"indicator","id":"indicator--%d","modified":%q}`, id, modified)
}

const day = "2026-12-01T00:00:00.000Z"

// envelope dựng thân một trang.
func envelope(more bool, next string, objects ...string) string {
	body := `{"more":` + strconv.FormatBool(more)
	if next != "" {
		body += `,"next":` + strconv.Quote(next)
	}
	return body + `,"objects":[` + strings.Join(objects, ",") + `]}`
}

// start mở server HTTPS giả với chứng chỉ leaf.
func start(t *testing.T, leaf tlstest.Leaf, handler http.Handler) *httptest.Server {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{leaf.TLS}, MinVersion: tls.VersionTLS12}
	server.Config.ErrorLog = log.New(io.Discard, "", 0) // Bắt tay hỏng là việc test cố ý gây ra.
	server.StartTLS()
	t.Cleanup(server.Close)
	return server
}

// harness là một server giả đang chạy cùng endpoint trỏ tới nó.
type harness struct {
	fake     *fake
	ca       *tlstest.CA
	endpoint taxii.Endpoint
}

// newHarness dựng server giả có chứng chỉ khớp 127.0.0.1.
func newHarness(t *testing.T, f *fake) harness {
	t.Helper()
	ca := tlstest.NewCA(t, "TAXII test CA")
	server := start(t, ca.Issue(t, "taxii", []string{"127.0.0.1"}), f)
	roots := x509.NewCertPool()
	require.True(t, roots.AppendCertsFromPEM([]byte(ca.PEM)))
	return harness{fake: f, ca: ca, endpoint: taxii.Endpoint{URL: server.URL + "/c/", RootCAs: roots}}
}

// read kéo endpoint bằng client có trần limits, cửa sổ bắt đầu từ since.
func (h harness) read(t *testing.T, limits taxii.Limits, query taxii.Query) (taxii.Result, error) {
	t.Helper()
	if query.AddedAfter.IsZero() {
		query.AddedAfter = time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	}
	return h.client(limits).Read(t.Context(), h.endpoint, query)
}

// client dựng một client nối tới server giả bằng chính sách cho mọi địa chỉ.
func (h harness) client(limits taxii.Limits) *taxii.Client {
	return taxii.NewClient(outbound.NewDialer(anyAddress{}), limits)
}

func ids(t *testing.T, objects []json.RawMessage) []string {
	t.Helper()
	out := []string{}
	for _, object := range objects {
		var head struct{ ID string }
		require.NoError(t, json.Unmarshal(object, &head))
		out = append(out, head.ID)
	}
	return out
}

func code(err error) string {
	if err == nil {
		return ""
	}
	return outbound.Code(err)
}

func TestReadFollowsNextWithSameFilters(t *testing.T) {
	h := newHarness(t, &fake{page: func(w http.ResponseWriter, r *http.Request, n int) {
		switch n {
		case 1:
			w.Header().Set("X-TAXII-Date-Added-Last", "2026-12-01T10:00:00.000001Z")
			answer(w, envelope(true, "trang/2?", indicator(1, day), `{"type":"identity","id":"identity--1"}`))
		default:
			w.Header().Set("X-TAXII-Date-Added-Last", "2026-12-02T10:00:00.000001Z")
			answer(w, envelope(false, "", indicator(2, day)))
		}
	}})
	h.endpoint.Authorization = taxii.BearerAuthorization([]byte("token-1"))

	result, err := h.read(t, taxii.Limits{}, taxii.Query{AddedAfter: time.Date(2026, 9, 1, 2, 3, 4, 0, time.FixedZone("x", 7*3600))})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"indicator--1", "indicator--2"}, ids(t, result.Objects)) // identity bị tự lọc.
	require.Equal(t, "2026-12-02T10:00:00.000001Z", result.Mark)
	require.Equal(t, 2, result.Pages)
	require.False(t, result.Partial)

	requests := h.fake.seen()
	require.Len(t, requests, 3)
	require.Equal(t, "/c/", requests[0].path)
	for _, request := range requests {
		require.Equal(t, "application/taxii+json;version=2.1", request.accept)
		require.Equal(t, "Bearer token-1", request.authorization)
	}
	first := url.Values{
		"match[type]": {"indicator"}, "match[version]": {"last"}, "match[spec_version]": {"2.1"},
		"limit": {"1000"}, "added_after": {"2026-08-31T19:03:04Z"}, // Giờ gửi đi là UTC.
	}
	require.Equal(t, first, requests[1].query)
	first.Set("next", "trang/2?")
	require.Equal(t, first, requests[2].query)
}

func TestReadSendsBasicAuthorization(t *testing.T) {
	h := newHarness(t, &fake{page: func(w http.ResponseWriter, _ *http.Request, _ int) { answer(w, `{}`) }})
	h.endpoint.Authorization = taxii.BasicAuthorization("quantri", []byte("mật khẩu:1"))
	_, err := h.read(t, taxii.Limits{}, taxii.Query{})
	require.NoError(t, err)
	got := h.fake.seen()[0].authorization
	parsed := &http.Request{Header: http.Header{"Authorization": {got}}}
	user, password, ok := parsed.BasicAuth()
	require.True(t, ok)
	require.Equal(t, "quantri", user)
	require.Equal(t, "mật khẩu:1", password)
}

func TestReadWithoutNextAsksForWhatCameAfterTheMark(t *testing.T) {
	h := newHarness(t, &fake{page: func(w http.ResponseWriter, _ *http.Request, n int) {
		w.Header().Set("X-TAXII-Date-Added-Last", fmt.Sprintf("2026-12-0%dT10:00:00.5Z", n))
		answer(w, envelope(n < 3, "", indicator(n, day)))
	}})
	result, err := h.read(t, taxii.Limits{}, taxii.Query{})
	require.NoError(t, err)
	require.Len(t, result.Objects, 3)
	requests := h.fake.seen()
	require.Equal(t, "2026-12-01T10:00:00.5Z", requests[2].query.Get("added_after"))
	require.Equal(t, "2026-12-02T10:00:00.5Z", requests[3].query.Get("added_after"))
	require.Empty(t, requests[3].query.Get("next"))
}

func TestReadStopsAtMaxPages(t *testing.T) {
	h := newHarness(t, &fake{page: func(w http.ResponseWriter, _ *http.Request, n int) {
		answer(w, envelope(true, strconv.Itoa(n), indicator(n, day)))
	}})
	result, err := h.read(t, taxii.Limits{}, taxii.Query{MaxPages: 10})
	require.NoError(t, err)
	require.True(t, result.Partial)
	require.Equal(t, 10, result.Pages)
	require.Len(t, result.Objects, 10)
}

func TestReadNamesEachRefusal(t *testing.T) {
	status := func(code int) func(http.ResponseWriter, *http.Request) {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
			_, _ = io.WriteString(w, "bí mật của server: đừng ghi lại")
		}
	}
	text := func(contentType, body string) func(http.ResponseWriter, *http.Request) {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", contentType)
			_, _ = io.WriteString(w, body)
		}
	}
	const ok = `{"id":"c","title":"t","can_read":true,"can_write":false}`
	cases := []struct {
		name       string
		collection func(http.ResponseWriter, *http.Request)
		page       func(http.ResponseWriter, *http.Request)
		want       string
	}{
		{name: "sai mật khẩu", collection: status(401), want: contract.CodeTAXIIAuthFailed},
		{name: "không có quyền", collection: status(403), want: contract.CodeTAXIIForbidden},
		{name: "không có collection", collection: status(404), want: contract.CodeTAXIICollectionNotFound},
		{name: "không nhận phiên bản", collection: status(406), want: contract.CodeTAXIINotSupported},
		{name: "bắt giãn", collection: status(429), want: contract.CodeTAXIIRateLimited},
		{name: "server lỗi", collection: status(503), want: contract.CodeTAXIIServerError},
		{name: "4xx khác", collection: status(400), want: contract.CodeTAXIIServerError},
		{name: "2xx khác 200", collection: status(204), want: contract.CodeTAXIINotSupported},
		{name: "404 ở objects", page: status(404), want: contract.CodeTAXIIServerError},
		{name: "401 ở objects", page: status(401), want: contract.CodeTAXIIAuthFailed},
		{name: "trang HTML", collection: text("text/html", "<html/>"), want: contract.CodeTAXIINotSupported},
		{name: "JSON thường", collection: text("application/json", ok), want: contract.CodeTAXIINotSupported},
		{name: "TAXII 2.0", collection: text("application/taxii+json;version=2.0", ok), want: contract.CodeTAXIINotSupported},
		{name: "không phải collection", collection: text("application/taxii+json;version=2.1", `{"title":"API root"}`), want: contract.CodeTAXIINotSupported},
		{name: "cấm đọc", collection: text("application/taxii+json;version=2.1", `{"id":"c","title":"t","can_read":false,"can_write":true}`), want: contract.CodeTAXIIForbidden},
		{name: "envelope hỏng", page: text("application/taxii+json;version=2.1", `{"objects":`), want: contract.CodeTAXIINotSupported},
		{name: "trang sai Content-Type", page: text("application/json", `{}`), want: contract.CodeTAXIINotSupported},
		{name: "Content-Type không tham số", page: text("application/taxii+json", `{}`), want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			page := tc.page
			if page == nil {
				page = func(w http.ResponseWriter, _ *http.Request) { answer(w, `{}`) }
			}
			h := newHarness(t, &fake{collection: tc.collection, page: func(w http.ResponseWriter, r *http.Request, _ int) { page(w, r) }})
			_, err := h.read(t, taxii.Limits{}, taxii.Query{})
			require.Equal(t, tc.want, code(err), "%v", err)
			if err != nil {
				// Lỗi đi vào log: không mang thân phản hồi hay URL đầy đủ.
				require.NotContains(t, err.Error(), "bí mật của server")
				require.NotContains(t, err.Error(), "/c/")
			}
		})
	}
}

func TestReadNeverFollowsARedirect(t *testing.T) {
	var reached atomic.Int32
	ca := tlstest.NewCA(t, "đích chuyển hướng")
	target := start(t, ca.Issue(t, "other", []string{"127.0.0.1"}), http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Add(1) }))
	for _, location := range []string{target.URL + "/c/", "http://169.254.169.254/latest/", "/elsewhere/"} {
		h := newHarness(t, &fake{collection: func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", location)
			w.WriteHeader(http.StatusFound)
		}, page: func(w http.ResponseWriter, _ *http.Request, _ int) { answer(w, `{}`) }})
		h.endpoint.Authorization = taxii.BearerAuthorization([]byte("token-1"))
		_, err := h.read(t, taxii.Limits{}, taxii.Query{})
		require.Equal(t, contract.CodeTAXIIRedirect, code(err), location)
		require.Len(t, h.fake.seen(), 1, location)
	}
	require.Zero(t, reached.Load())
}

func TestReadChecksTheServerCertificate(t *testing.T) {
	ca := tlstest.NewCA(t, "CA đúng")
	other := tlstest.NewCA(t, "CA khác")
	handler := &fake{page: func(w http.ResponseWriter, _ *http.Request, _ int) { answer(w, `{}`) }}
	for _, tc := range []struct {
		name string
		leaf tlstest.Leaf
		want string
	}{
		{"CA lạ", other.Issue(t, "taxii", []string{"127.0.0.1"}), contract.CodeTLSUnknownCA},
		{"sai tên máy", ca.Issue(t, "taxii", []string{"khac.example"}), contract.CodeTLSHostnameMismatch},
		{"hết hạn", ca.Issue(t, "taxii", []string{"127.0.0.1"}, tlstest.Expired()), contract.CodeTLSCertExpired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := start(t, tc.leaf, handler)
			roots := x509.NewCertPool()
			require.True(t, roots.AppendCertsFromPEM([]byte(ca.PEM)))
			client := taxii.NewClient(outbound.NewDialer(anyAddress{}), taxii.Limits{})
			_, err := client.Read(t.Context(), taxii.Endpoint{URL: server.URL + "/c/", RootCAs: roots}, taxii.Query{AddedAfter: time.Now()})
			require.Equal(t, tc.want, code(err), "%v", err)
		})
	}
}

func TestReadObeysTheAddressPolicy(t *testing.T) {
	h := newHarness(t, &fake{page: func(w http.ResponseWriter, _ *http.Request, _ int) { answer(w, `{}`) }})
	client := taxii.NewClient(outbound.NewDialer(blockAll{}), taxii.Limits{})
	_, err := client.Read(t.Context(), h.endpoint, taxii.Query{AddedAfter: time.Now()})
	require.Equal(t, contract.CodeAddressBlocked, code(err), "%v", err)
	require.Empty(t, h.fake.seen())
}

func TestReadStopsAtEveryLimit(t *testing.T) {
	cases := []struct {
		name   string
		limits taxii.Limits
		page   func(w http.ResponseWriter, r *http.Request, n int)
		want   string
	}{
		{
			name:   "một trang quá lớn",
			limits: taxii.Limits{PageBytes: 4 << 10},
			page: func(w http.ResponseWriter, _ *http.Request, _ int) {
				answer(w, `{"objects":[{"type":"indicator","x":"`+strings.Repeat("a", 8<<10)+`"}]}`)
			},
			want: contract.CodeTAXIITooLarge,
		},
		{
			name:   "một trang quá nhiều phần tử",
			limits: taxii.Limits{PageItems: 3},
			page: func(w http.ResponseWriter, _ *http.Request, _ int) {
				answer(w, `{"objects":[{},{},1,{}]}`)
			},
			want: contract.CodeTAXIITooLarge,
		},
		{
			name:   "bom gzip",
			limits: taxii.Limits{PageBytes: 64 << 10},
			page: func(w http.ResponseWriter, _ *http.Request, _ int) {
				w.Header().Set("Content-Type", "application/taxii+json;version=2.1")
				w.Header().Set("Content-Encoding", "gzip")
				zipped := gzip.NewWriter(w)
				block := []byte(strings.Repeat(" ", 1<<16))
				for range 512 { // 32 MiB sau khi giải nén, vài chục KiB trên đường truyền.
					if _, err := zipped.Write(block); err != nil {
						return // Client đã cắt.
					}
				}
				_ = zipped.Close()
			},
			want: contract.CodeTAXIITooLarge,
		},
		{
			name:   "tổng byte",
			limits: taxii.Limits{TotalBytes: 10 << 10},
			page: func(w http.ResponseWriter, _ *http.Request, n int) {
				answer(w, envelope(true, strconv.Itoa(n), `{"type":"indicator","x":"`+strings.Repeat("a", 3<<10)+strconv.Itoa(n)+`"}`))
			},
			want: contract.CodeTAXIITooLarge,
		},
		{
			name:   "header quá lớn",
			limits: taxii.Limits{HeaderBytes: 8 << 10},
			page: func(w http.ResponseWriter, _ *http.Request, _ int) {
				w.Header().Set("X-Rac", strings.Repeat("a", 64<<10))
				answer(w, `{}`)
			},
			want: contract.CodeTAXIINotSupported,
		},
		{
			name:   "quá nhiều trang",
			limits: taxii.Limits{Pages: 5},
			page: func(w http.ResponseWriter, _ *http.Request, n int) {
				answer(w, envelope(true, strconv.Itoa(n), indicator(n, day)))
			},
			want: contract.CodeTAXIIPagination,
		},
		{
			name: "next lặp lại",
			page: func(w http.ResponseWriter, _ *http.Request, n int) {
				answer(w, envelope(true, strconv.Itoa(n%2), indicator(n, day)))
			},
			want: contract.CodeTAXIIPagination,
		},
		{
			name: "không next, không mốc",
			page: func(w http.ResponseWriter, _ *http.Request, _ int) { answer(w, envelope(true, "", indicator(1, day))) },
			want: contract.CodeTAXIIPagination,
		},
		{
			name: "mốc không tiến",
			page: func(w http.ResponseWriter, _ *http.Request, n int) {
				w.Header().Set("X-TAXII-Date-Added-Last", "2026-12-01T10:00:00Z")
				answer(w, envelope(true, "", indicator(n, day)))
			},
			want: contract.CodeTAXIIPagination,
		},
		{
			name: "ba trang liền không có gì mới",
			page: func(w http.ResponseWriter, _ *http.Request, n int) {
				answer(w, envelope(true, strconv.Itoa(n), indicator(1, day)))
			},
			want: contract.CodeTAXIIPagination,
		},
		{
			name: "more mãi mà trang rỗng",
			page: func(w http.ResponseWriter, _ *http.Request, n int) { answer(w, envelope(true, strconv.Itoa(n))) },
			want: contract.CodeTAXIIPagination,
		},
		{
			name:   "server treo",
			limits: taxii.Limits{RequestTimeout: 200 * time.Millisecond},
			page:   func(_ http.ResponseWriter, r *http.Request, _ int) { <-r.Context().Done() },
			want:   contract.CodeTAXIITimeout,
		},
		{
			name:   "treo giữa thân",
			limits: taxii.Limits{RequestTimeout: 200 * time.Millisecond},
			page: func(w http.ResponseWriter, r *http.Request, _ int) {
				answer(w, `{"objects":[`)
				_ = http.NewResponseController(w).Flush()
				<-r.Context().Done()
			},
			want: contract.CodeTAXIITimeout,
		},
		{
			name:   "cả lượt quá lâu",
			limits: taxii.Limits{PullTimeout: 300 * time.Millisecond},
			page: func(w http.ResponseWriter, _ *http.Request, n int) {
				time.Sleep(50 * time.Millisecond)
				answer(w, envelope(true, strconv.Itoa(n), indicator(n, day)))
			},
			want: contract.CodeTAXIITimeout,
		},
		{
			name: "đóng kết nối, không trả lời",
			page: func(http.ResponseWriter, *http.Request, int) { panic(http.ErrAbortHandler) },
			want: contract.CodeConnectionLost,
		},
		{
			name: "đứt giữa thân",
			page: func(w http.ResponseWriter, _ *http.Request, _ int) {
				w.Header().Set("Content-Length", "1000")
				answer(w, `{"objects":[`)
				_ = http.NewResponseController(w).Flush()
				panic(http.ErrAbortHandler)
			},
			want: contract.CodeConnectionLost,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, &fake{page: tc.page})
			_, err := h.read(t, tc.limits, taxii.Query{})
			require.Equal(t, tc.want, code(err), "%v", err)
		})
	}
}

// Server (hay thiết bị đứng giữa) chép header Authorization vào phản hồi hỏng: lỗi trả về được
// ghi vào log, nên không được mang chữ nào server viết (06.22 mục 37.5, 44.1).
func TestReadNeverPutsTheServerReplyIntoItsError(t *testing.T) {
	credential := base64.StdEncoding.EncodeToString([]byte("quantri:mat-khau-bi-mat"))
	for name, reply := range map[string]string{
		"dòng header thiếu dấu hai chấm": "HTTP/1.1 200 OK\r\nX %s\r\n\r\n",
		"dòng trạng thái hỏng":           "HTTP/1.1 %s\r\n\r\n",
		"Content-Length hỏng":            "HTTP/1.1 200 OK\r\nContent-Length: %s\r\n\r\n",
		"Transfer-Encoding lạ":           "HTTP/1.1 200 OK\r\nTransfer-Encoding: %s\r\n\r\n",
		"Location hỏng":                  "HTTP/1.1 302 Found\r\nLocation: http://[%s\r\nContent-Length: 0\r\n\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, &fake{page: func(w http.ResponseWriter, r *http.Request, _ int) {
				conn, _, err := http.NewResponseController(w).Hijack()
				if err != nil {
					return
				}
				defer func() { _ = conn.Close() }()
				sent := strings.TrimPrefix(r.Header.Get("Authorization"), "Basic ")
				_, _ = fmt.Fprintf(conn, reply, sent)
			}})
			h.endpoint.Authorization = taxii.BasicAuthorization("quantri", []byte("mat-khau-bi-mat"))

			_, err := h.read(t, taxii.Limits{}, taxii.Query{})

			require.Error(t, err)
			require.Equal(t, "Basic "+credential, h.fake.seen()[0].authorization) // Server đã nhận đúng bí mật.
			require.NotContains(t, err.Error(), credential)
		})
	}
}

// Byte thừa server gửi sau phản hồi không được vào log chuẩn của net/http. Transport không giữ kết
// nối rỗi nên không có ai đọc chúng. Không chạy song song: thay đầu ra của log chuẩn.
func TestReadLeavesNoIdleConnectionForTheServerToWriteOn(t *testing.T) {
	var mu sync.Mutex
	var logged strings.Builder
	previous := log.Writer()
	log.SetOutput(writerFunc(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return logged.Write(p)
	}))
	defer log.SetOutput(previous)
	closed := make(chan error, 1) // Kết quả của việc server đợi client đóng kết nối.
	reply := func(w http.ResponseWriter, r *http.Request, body string) {
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			closed <- err
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = fmt.Fprintf(conn, "HTTP/1.1 200 OK\r\nContent-Type: application/taxii+json;version=2.1\r\nContent-Length: %d\r\n\r\n%sEXTRA %s",
			len(body), body, r.Header.Get("Authorization"))
		// Đợi client đóng kết nối thay cho ngủ một lúc: net/http ghi log (nếu có) trước khi đóng, nên tới đây là chắc.
		// Client giữ kết nối rỗi thì phép đọc hết hạn và test đỏ.
		if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
			closed <- err
			return
		}
		_, err = io.Copy(io.Discard, conn)
		closed <- err
	}
	h := newHarness(t, &fake{page: func(w http.ResponseWriter, r *http.Request, _ int) {
		reply(w, r, envelope(false, "", indicator(1, day)))
	}})
	h.endpoint.Authorization = taxii.BasicAuthorization("quantri", []byte("mat-khau-bi-mat"))

	result, err := h.read(t, taxii.Limits{}, taxii.Query{})

	require.NoError(t, err)
	require.Len(t, result.Objects, 1)
	// Đóng bằng EOF hay RST đều được; chỉ hết hạn đọc mới là client còn giữ kết nối.
	require.NotErrorIs(t, <-closed, os.ErrDeadlineExceeded)
	mu.Lock()
	defer mu.Unlock()
	require.NotContains(t, logged.String(), "EXTRA")
}

// writerFunc biến một hàm thành io.Writer.
type writerFunc func([]byte) (int, error)

// Write hiện thực io.Writer.
func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestReadKeepsWholePagesWhenALaterOneFails(t *testing.T) {
	h := newHarness(t, &fake{page: func(w http.ResponseWriter, _ *http.Request, n int) {
		if n == 2 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		answer(w, envelope(true, "2", indicator(1, day)))
	}})
	result, err := h.read(t, taxii.Limits{}, taxii.Query{})
	require.Equal(t, contract.CodeTAXIIServerError, code(err))
	require.Equal(t, 1, result.Pages)
	require.Equal(t, []string{"indicator--1"}, ids(t, result.Objects))
}

// Quá trần số chỉ dấu thì cả lượt hỏng, không trả phần đã cắt: bên gọi coi đối tượng vắng mặt là nguồn đã gỡ.
func TestReadRefusesMoreIndicatorsThanTheLimit(t *testing.T) {
	deep := `{"type":"indicator","id":"indicator--sau","x":` + strings.Repeat("[", 100) + strings.Repeat("]", 100) + `}`
	for name, objects := range map[string][]string{
		"chỉ dấu đọc được":     {indicator(1, day), indicator(2, day), indicator(3, day)},
		"chỉ dấu lồng quá sâu": {deep, deep, deep},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, &fake{page: func(w http.ResponseWriter, _ *http.Request, _ int) {
				answer(w, envelope(false, "", objects...))
			}})
			_, err := h.read(t, taxii.Limits{Objects: 2}, taxii.Query{})
			require.Equal(t, contract.CodeTAXIITooLarge, code(err))

			// Đúng trần thì đọc đủ.
			_, err = h.read(t, taxii.Limits{Objects: 3}, taxii.Query{})
			require.NoError(t, err)
		})
	}
}

// Đối tượng loại khác không tính vào trần: server bỏ qua bộ lọc loại không làm nguồn hỏng oan.
func TestReadDoesNotCountOtherTypesTowardsTheLimit(t *testing.T) {
	h := newHarness(t, &fake{page: func(w http.ResponseWriter, _ *http.Request, _ int) {
		answer(w, envelope(false, "", `{"type":"identity","id":"identity--1"}`, `{"type":"malware","id":"malware--1"}`, indicator(1, day)))
	}})
	result, err := h.read(t, taxii.Limits{Objects: 1}, taxii.Query{})
	require.NoError(t, err)
	require.Equal(t, []string{"indicator--1"}, ids(t, result.Objects))
}

func TestReadCountsDeepObjectsAsBad(t *testing.T) {
	h := newHarness(t, &fake{page: func(w http.ResponseWriter, _ *http.Request, _ int) {
		deep := strings.Repeat("[", 20000) + strings.Repeat("]", 20000)
		answer(w, envelope(false, "", `{"type":"indicator","id":"indicator--sau","x":`+deep+`}`, indicator(1, day), `42`))
	}})
	result, err := h.read(t, taxii.Limits{}, taxii.Query{})
	require.NoError(t, err)
	require.Equal(t, 2, result.Bad)
	require.Equal(t, []string{"indicator--sau"}, result.DeepIDs)
	require.Equal(t, []string{"indicator--1"}, ids(t, result.Objects))
}

func TestReadIgnoresAMarkItCannotStore(t *testing.T) {
	for _, mark := range []string{"hôm qua", "2026-12-01T10:00:00." + strings.Repeat("0", 60) + "Z"} {
		h := newHarness(t, &fake{page: func(w http.ResponseWriter, _ *http.Request, _ int) {
			w.Header().Set("X-TAXII-Date-Added-Last", mark)
			answer(w, envelope(false, "", indicator(1, day)))
		}})
		result, err := h.read(t, taxii.Limits{}, taxii.Query{})
		require.NoError(t, err)
		require.Empty(t, result.Mark)
	}
}

// Mốc là X-TAXII-Date-Added-Last lớn nhất đã thấy, không phải của trang cuối (06.22 mục 39.2).
func TestReadReportsTheLargestMark(t *testing.T) {
	marks := []string{"2026-12-02T10:00:00Z", "2026-12-05T10:00:00.25Z", "2026-12-03T10:00:00Z"}
	h := newHarness(t, &fake{page: func(w http.ResponseWriter, _ *http.Request, n int) {
		w.Header().Set("X-TAXII-Date-Added-Last", marks[n-1])
		answer(w, envelope(n < len(marks), strconv.Itoa(n), indicator(n, day)))
	}})
	result, err := h.read(t, taxii.Limits{}, taxii.Query{})
	require.NoError(t, err)
	require.Equal(t, marks[1], result.Mark)
}

// 429 mang Retry-After tính bằng giây hay bằng một giờ cụ thể, so với header Date của chính server để đồng hồ hai máy
// lệch không làm sai. 0, giờ đã qua hay giá trị sai là không nói gì.
func TestReadReportsRetryAfter(t *testing.T) {
	const date = "Mon, 28 Dec 2026 10:00:00 GMT"
	for header, want := range map[string]time.Duration{
		"3600":                          time.Hour,
		"Mon, 28 Dec 2026 10:02:00 GMT": 2 * time.Minute,
		"Mon, 28 Dec 2026 09:00:00 GMT": 0,
		"0":                             0,
		"-5":                            0,
		"một lúc":                       0,
		"99999999999999999999":          0,
		"999999999999":                  24 * time.Hour,
		"":                              0,
	} {
		h := newHarness(t, &fake{collection: func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Date", date)
			if header != "" {
				w.Header().Set("Retry-After", header)
			}
			w.WriteHeader(http.StatusTooManyRequests)
		}})
		_, err := h.read(t, taxii.Limits{}, taxii.Query{})
		require.Equal(t, contract.CodeTAXIIRateLimited, code(err), header)
		require.Equal(t, want, taxii.RetryAfter(err), header)
	}
	require.Zero(t, taxii.RetryAfter(nil))
}

// Server không gửi header Date thì giờ hẹn được so với đồng hồ của client, là đồng hồ test đặt được.
func TestReadRetryAfterWithoutDateUsesTheClientClock(t *testing.T) {
	h := newHarness(t, &fake{collection: func(w http.ResponseWriter, _ *http.Request) {
		w.Header()["Date"] = nil // Tắt header Date mà net/http tự thêm.
		w.Header().Set("Retry-After", "Mon, 28 Dec 2026 10:02:00 GMT")
		w.WriteHeader(http.StatusTooManyRequests)
	}})
	client := h.client(taxii.Limits{})
	client.Now = func() time.Time { return time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC) }

	_, err := client.Read(t.Context(), h.endpoint, taxii.Query{})

	require.Equal(t, contract.CodeTAXIIRateLimited, code(err))
	require.Equal(t, 2*time.Minute, taxii.RetryAfter(err))
}
