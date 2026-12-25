package eventread_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// testNow là giờ của lượt đọc trong mọi test ở gói này. Lẻ mili giây để thấy
// tham số giữ đúng độ phân giải của cột.
var testNow = time.Date(2026, 12, 22, 10, 0, 0, 123_000_000, time.UTC)

// reply là một phản hồi soạn sẵn của kho giả.
type reply struct {
	status    int    // Mã HTTP; 0 là 200.
	exception string // Header X-ClickHouse-Exception-Code, rỗng thì không gửi.
	body      string // Thân JSONEachRow.
}

// fakeStore là ClickHouse giả trả lần lượt các phản hồi soạn sẵn và giữ lại
// tham số của từng truy vấn. Hợp đồng đọc thật được kiểm với ClickHouse thật ở
// test/integration/event_search_test.go; kho giả chỉ dùng cho các phản hồi mà
// kho thật khó tạo ra (thân cụt, quá trần).
type fakeStore struct {
	store   *eventread.Store
	queries []url.Values // Trường form của từng truy vấn, theo thứ tự nhận.
	urls    []url.Values // Tham số trên URL của từng truy vấn, cùng thứ tự.
}

// newFakeStore dựng kho giả trả replies theo thứ tự; hết phản hồi thì trả 500.
func newFakeStore(t *testing.T, replies ...reply) *fakeStore {
	t.Helper()
	f := &fakeStore{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.queries = append(f.queries, r.MultipartForm.Value)
		f.urls = append(f.urls, r.URL.Query())
		if len(f.queries) > len(replies) {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		out := replies[len(f.queries)-1]
		if out.exception != "" {
			w.Header().Set("X-ClickHouse-Exception-Code", out.exception)
		}
		if out.status != 0 {
			w.WriteHeader(out.status)
		}
		_, _ = w.Write([]byte(out.body))
	}))
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	require.NoError(t, err)
	f.store = eventread.NewStore(*u, "nguoi-doc", "mat-khau", srv.Client(), 5*time.Second)
	return f
}

// open mở lượt đọc mọi nhóm, không có phạm vi chặn, trên kho giả.
func (f *fakeStore) open(t *testing.T) *eventread.View {
	t.Helper()
	holds, err := eventread.NewHolds(&am.GetUplinkHoldsResponse{Complete: true}, testNow)
	require.NoError(t, err)
	view, err := eventread.Open(f.store, holds, eventread.Scope{All: true}, testNow)
	require.NoError(t, err)
	return view
}

// eventID tạo ID logic 64 ký tự hex từ số n.
func eventID(n int) string { return fmt.Sprintf("%064x", n) }

// eventRow tạo dòng JSONEachRow của sự kiện n: phát sinh n giây, nhận 2n giây và
// ghi kho 3n giây trước testNow, nên ba loại giờ luôn khác nhau.
func eventRow(n int) string {
	ago := func(seconds int) int64 { return testNow.Add(-time.Duration(seconds) * time.Second).UnixMilli() }
	return fmt.Sprintf(`{"event_id":%q,"agent_id":%q,"hostname":"KT-05","class_uid":3002,"time_ms":%d,"received_at_ms":%d,"ingest_time_ms":%d}`+"\n",
		eventID(n), uuid.Nil, ago(n), ago(2*n), ago(3*n))
}

// TestStoreRejectsBadReplies kiểm mọi phản hồi không trọn vẹn của kho đều thành
// lỗi: trang thiếu mà không báo thì người điều tra tưởng đã thấy hết.
func TestStoreRejectsBadReplies(t *testing.T) {
	// ByID chỉ gửi một truy vấn, nên lỗi thấy được là của đúng phản hồi đang thử.
	// Loại đọc hai truy vấn sẽ hỏng ở truy vấn sau và che mất phản hồi đầu lọt qua.
	read := func(ctx context.Context, f *fakeStore) error {
		_, err := f.open(t).ByID(ctx, eventID(1))
		return err
	}
	require.NoError(t, read(t.Context(), newFakeStore(t, reply{body: eventRow(1)})), "phản hồi trọn vẹn thì đọc được")
	tests := []struct {
		name    string
		reply   reply
		timeout bool // Muốn đúng ErrQueryTimeout, không phải lỗi kho chung chung.
	}{
		{name: "quá hạn báo bằng mã 500", reply: reply{status: 500, exception: "159"}, timeout: true},
		{name: "quá hạn báo khi mã đã là 200", reply: reply{exception: "159", body: eventRow(1)}, timeout: true},
		{name: "hết bộ nhớ", reply: reply{status: 500, exception: "241"}},
		{name: "từ chối quyền", reply: reply{status: 403}},
		{name: "chữ lỗi nối sau dòng hợp lệ", reply: reply{body: eventRow(1) + "Code: 241. DB::Exception"}},
		{name: "thân bị cắt giữa dòng", reply: reply{body: eventRow(1)[:40]}},
		{name: "nhiều dòng hơn LIMIT", reply: reply{body: eventRow(1) + eventRow(2)}},
		{name: "thân quá 4 MiB", reply: reply{body: eventRow(1) + strings.Repeat(" ", 4<<20)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := read(t.Context(), newFakeStore(t, tt.reply))
			require.Error(t, err)
			require.NotErrorIs(t, err, eventread.ErrNotFound, "kho hỏng không được hiểu là không có sự kiện")
			if tt.timeout {
				require.ErrorIs(t, err, eventread.ErrQueryTimeout)
			} else {
				require.NotErrorIs(t, err, eventread.ErrQueryTimeout)
			}
			require.NotContains(t, err.Error(), "mat-khau")
			require.NotContains(t, err.Error(), "DB::Exception", "thân của kho có thể chứa giá trị bộ lọc")
		})
	}
	t.Run("bên gọi đã huỷ", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		require.ErrorIs(t, read(ctx, newFakeStore(t)), context.Canceled)
	})
}
