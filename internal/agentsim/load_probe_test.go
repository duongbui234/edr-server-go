package agentsim

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeLookup trả kết quả tra cứu theo kịch bản: ID thấy được từ lần hỏi thứ
// visibleOn (0 là không bao giờ), errorsFirst lần đầu trả lỗi tạm thời.
type fakeLookup struct {
	mu          sync.Mutex
	visibleOn   map[string]int
	errorsFirst map[string]int
	asked       map[string]int
}

// visible hiện thực eventLookup.visible theo kịch bản.
func (f *fakeLookup) visible(_ context.Context, eventID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked[eventID]++
	if f.asked[eventID] <= f.errorsFirst[eventID] {
		return false, errors.New("503")
	}
	n := f.visibleOn[eventID]
	return n > 0 && f.asked[eventID] >= n, nil
}

// page hiện thực eventLookup.page: luôn một trang đủ 50 dòng.
func (f *fakeLookup) page(context.Context, time.Time, time.Time, int) (int, error) {
	return 50, nil
}

// Hỏi Event Search mỗi chu kỳ cho tới khi thấy ID (kế hoạch Q33): mẫu thấy ở
// lần hỏi thứ ba có độ trễ tính từ giờ phát sinh tới lúc thấy; lần hỏi lỗi
// được đếm riêng và hỏi tiếp; mẫu không bao giờ thấy thành quá hạn; khi đã
// đủ số mẫu đang chờ thì mẫu mới bị bỏ qua và đếm riêng, không làm chậm vòng hỏi.
func TestSampleProberPollsUntilVisible(t *testing.T) {
	lookup := &fakeLookup{
		visibleOn:   map[string]int{"a": 3, "b": 2},
		errorsFirst: map[string]int{"b": 1},
		asked:       map[string]int{},
	}
	p := newSampleProber(lookup, realClock{}, 3, 300*time.Millisecond)
	p.interval = 20 * time.Millisecond
	now := time.Now()
	for _, id := range []string{"a", "b", "never", "extra"} {
		p.submit(probeSample{EventID: id, EventAt: now, AckedAt: now})
	}
	stop := make(chan struct{})
	close(stop) // Không còn mẫu mới; vòng hỏi chạy tới khi hết mẫu hoặc quá hạn.
	p.run(context.Background(), stop, time.Second)

	got := map[string]probeSample{}
	for _, s := range p.results() {
		got[s.EventID] = s
	}
	require.Equal(t, sampleVisible, got["a"].Status)
	require.Equal(t, 3, got["a"].Polls)
	require.GreaterOrEqual(t, got["a"].VisibleAt.Sub(now), 2*p.interval, "hai lần hỏi trượt cách nhau một chu kỳ")
	require.Equal(t, sampleVisible, got["b"].Status)
	require.Equal(t, 1, got["b"].Errors, "lần hỏi lỗi đếm riêng rồi hỏi tiếp")
	require.Equal(t, sampleTimeout, got["never"].Status)
	require.Equal(t, sampleSkipped, got["extra"].Status, "quá số mẫu đang chờ thì bỏ qua")
}

// Client API Gateway của chế độ tải: đăng nhập bằng JSON kèm Origin, giữ
// cookie phiên, tra chi tiết theo ID (200 thấy, 404 chưa thấy), đăng nhập
// lại một lần khi phiên hết hiệu lực (401, ví dụ IP đổi sau khi gắn lại mạng)
// và đọc số dòng của một trang danh sách.
func TestAPIProbeLogsInAndReadsEvents(t *testing.T) {
	const origin = "https://127.0.0.1:17443"
	var (
		mu       sync.Mutex
		logins   int
		session  = "s1"
		detailOK bool
	)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		assert.Equal(t, origin, r.Header.Get("Origin"), "mọi yêu cầu mang Origin như trình duyệt cùng origin")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/auth/login":
			var in map[string]string
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&in))
			assert.Equal(t, map[string]string{"username": "load", "password": "mat-khau"}, in)
			assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
			logins++
			session = "s" + string(rune('0'+logins))
			http.SetCookie(w, &http.Cookie{Name: "__Host-edr_session", Value: session, Path: "/", Secure: true, HttpOnly: true})
			_, _ = w.Write([]byte(`{"csrf_token":"x"}`))
		case r.Header.Get("Cookie") != "__Host-edr_session="+session:
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Path == "/api/v1/events/"+strings.Repeat("a", 64):
			if !detailOK {
				detailOK = true
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write([]byte(`{"event_id":"` + strings.Repeat("a", 64) + `"}`))
		case r.URL.Path == "/api/v1/events":
			assert.Equal(t, "50", r.URL.Query().Get("limit"))
			assert.Equal(t, "2026-12-19T09:00:00.000Z", r.URL.Query().Get("from"))
			assert.Equal(t, "2026-12-20T09:00:00.000Z", r.URL.Query().Get("to"))
			_, _ = w.Write([]byte(`{"items":[{},{},{}],"next_cursor":"c"}`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	}))
	defer srv.Close()

	probe := &apiProbe{base: srv.URL, origin: origin, user: "load", password: "mat-khau", client: srv.Client()}
	ctx := context.Background()
	id := strings.Repeat("a", 64)
	visible, err := probe.visible(ctx, id)
	require.NoError(t, err)
	require.False(t, visible, "404: chưa tra được")
	visible, err = probe.visible(ctx, id)
	require.NoError(t, err)
	require.True(t, visible)

	mu.Lock()
	session = "het-han" // Phiên bị IAM kết thúc: lần sau nhận 401.
	mu.Unlock()
	to := time.Date(2026, time.December, 20, 9, 0, 0, 0, time.UTC)
	items, err := probe.page(ctx, to.Add(-24*time.Hour), to, 50)
	require.NoError(t, err)
	require.Equal(t, 3, items)
	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, 2, logins, "401 thì đăng nhập lại đúng một lần rồi hỏi lại")
}

// Mã HTTP lạ (ví dụ 503 khi kho dừng) là lỗi của lần hỏi, không phải "chưa thấy".
func TestAPIProbeReportsUnexpectedStatus(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/auth/login" {
			http.SetCookie(w, &http.Cookie{Name: "__Host-edr_session", Value: "s", Path: "/"})
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	probe := &apiProbe{base: srv.URL, origin: "https://x", user: "u", password: "p", client: srv.Client()}
	_, err := probe.visible(context.Background(), strings.Repeat("b", 64))
	require.ErrorContains(t, err, "503")
}
