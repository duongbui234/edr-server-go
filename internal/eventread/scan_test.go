package eventread_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/pipe"
)

// TestHorizonReadsStoreAnswer kiểm việc đổi dòng của view thành giờ Go, và mọi
// câu trả lời không dùng được đều là lỗi. Đoán một mốc thì luật nhảy qua các dòng
// chưa hiện ra, và không có dấu hiệu nào cho biết đã bỏ sót.
func TestHorizonReadsStoreAnswer(t *testing.T) {
	const good = `{"safe_ms":1797757200123,"now_ms":1797757204000,"shortest":604800,"longest":7776000}`
	got, err := newFakeStore(t, reply{body: good}).store.Horizon(t.Context())
	require.NoError(t, err)
	require.Equal(t, eventread.Horizon{
		Safe: time.UnixMilli(1797757200123).UTC(), StoreNow: time.UnixMilli(1797757204000).UTC(),
		ShortestRetention: 7 * 24 * time.Hour, LongestRetention: 90 * 24 * time.Hour,
	}, got)

	for name, answer := range map[string]reply{
		"không có dòng nào":  {},
		"hai dòng":           {body: good + "\n" + good},
		"chưa có hạn lưu":    {body: `{"safe_ms":1797757200123,"now_ms":1797757204000,"shortest":0,"longest":0}`},
		"thiếu mốc":          {body: `{"now_ms":1797757204000,"shortest":604800,"longest":7776000}`},
		"kho từ chối quyền":  {status: 403},
		"kho dừng truy vấn":  {status: 500, exception: "159"},
		"thân bị cắt":        {body: good[:20]},
		"hạn dài nhất ngược": {body: `{"safe_ms":1797757200123,"now_ms":1,"shortest":10,"longest":9}`},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := newFakeStore(t, answer).store.Horizon(t.Context())
			require.Error(t, err)
			require.Zero(t, got)
		})
	}
}

// stuckStore là kho giả đứng giữa chừng một câu hỏi: đếm số câu đang chạy và giữ mỗi
// câu tới khi test nhả một lần, hoặc bên gọi bỏ đi.
type stuckStore struct {
	running atomic.Int32  // Số câu kho đang chạy.
	release chan struct{} // Mỗi giá trị gửi vào cho một câu trả lời.
}

// RoundTrip đóng vai HTTP tới ClickHouse, không mở kết nối thật nên chạy được trong synctest.
func (s *stuckStore) RoundTrip(req *http.Request) (*http.Response, error) {
	s.running.Add(1)
	defer s.running.Add(-1)
	select {
	case <-s.release:
	case <-req.Context().Done():
		return nil, req.Context().Err()
	}
	return &http.Response{
		StatusCode: http.StatusOK, // Kho trả lời được.
		Header:     http.Header{}, // Không có mã lỗi ClickHouse.
		Body:       io.NopCloser(strings.NewReader(`{"safe_ms":1797757200123,"now_ms":1797757204000,"shortest":604800,"longest":7776000}`)),
	}, nil
}

// TestHorizonAsksStoreOneAtATime: mốc an toàn được hỏi từ vòng quét, vòng canh, health
// check, số đo và mỗi lời gọi của Console. Để chúng chạy song song thì một bản Detection
// engine đã dùng hết số truy vấn đồng thời của tài khoản, và lượt quét bị kho từ chối.
func TestHorizonAsksStoreOneAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		kho := &stuckStore{release: make(chan struct{})}
		store := eventread.NewStore(url.URL{Scheme: "http", Host: "kho.invalid"}, "nguoi-doc", "mat-khau",
			&http.Client{Transport: kho}, time.Second)
		results := make(chan error, 3)
		for range cap(results) {
			go func() {
				_, err := store.Horizon(t.Context())
				results <- err
			}()
		}
		synctest.Wait()
		require.Equal(t, int32(1), kho.running.Load(), "các câu còn lại chờ tới lượt")

		// Đang chờ tới lượt thì vẫn theo hạn của chính mình.
		impatient, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		_, err := store.Horizon(impatient)
		require.ErrorIs(t, err, context.DeadlineExceeded)

		for range cap(results) { // Câu này xong thì câu sau mới tới kho.
			kho.release <- struct{}{}
			require.NoError(t, <-results)
		}
	})
}

// TestHorizonDoesNotHoldItsTurnForever: việc dọn hỏi mốc với hạn 10 phút. Câu hỏi mốc
// giữ lượt có hạn riêng, để một kết nối treo không làm mọi bên khác chờ theo hạn đó.
func TestHorizonDoesNotHoldItsTurnForever(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		kho := &stuckStore{release: make(chan struct{})}
		store := eventread.NewStore(url.URL{Scheme: "http", Host: "kho.invalid"}, "nguoi-doc", "mat-khau",
			&http.Client{Transport: kho}, time.Second)
		start := time.Now()
		_, err := store.Horizon(t.Context()) // Không hạn, kho không bao giờ trả lời.
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Equal(t, 5*time.Second, time.Since(start))
		require.Zero(t, kho.running.Load(), "câu bị cắt thì lượt được trả")
	})
}

// TestSliceEmpty kiểm lát rỗng: hai đầu bằng nhau, hoặc mốc an toàn còn ở sau.
func TestSliceEmpty(t *testing.T) {
	require.True(t, eventread.Slice{From: testNow, To: testNow}.Empty())
	require.True(t, eventread.Slice{From: testNow, To: testNow.Add(-time.Second)}.Empty())
	require.False(t, eventread.Slice{From: testNow, To: testNow.Add(time.Millisecond)}.Empty())
}

// TestScanSortsStoreErrors kiểm ba loại lỗi mà vòng chạy xử lý khác nhau (LLD 06.16
// mục 6.3): lát quá nặng thì chia nhỏ, luật hỏng thì dừng luật, còn lại thì đọc lại
// đúng lát đó. Nhầm lỗi của kho thành lỗi của luật sẽ tắt luật khi kho chỉ đang nghẽn.
func TestScanSortsStoreErrors(t *testing.T) {
	query, err := pipe.Parse("class_uid=1007")
	require.NoError(t, err)
	program, err := pipe.Compile(query, nil, 0)
	require.NoError(t, err)
	const (
		heavy = "quá nặng"
		fault = "luật hỏng"
		store = "kho hỏng"
	)
	for name, tt := range map[string]struct {
		reply reply
		want  string
	}{
		"quá thời gian":             {reply{status: 500, exception: "159"}, heavy},
		"quá bộ nhớ của truy vấn":   {reply{status: 500, exception: "241", body: "Code: 241. DB::Exception: Query memory limit exceeded: would use 513.00 MiB"}, heavy},
		"phản hồi quá 4 MiB":        {reply{body: strings.Repeat(" ", 5<<20)}, heavy},
		"cả kho hết bộ nhớ":         {reply{status: 500, exception: "241", body: "Code: 241. DB::Exception: (total) memory limit exceeded: would use 3.00 GiB"}, store},
		"sai kiểu dữ liệu":          {reply{status: 400, exception: "43"}, fault},
		"sai cú pháp":               {reply{status: 400, exception: "62"}, fault},
		"lỗi luật báo khi đã 200":   {reply{exception: "386"}, fault},
		"quá nhiều truy vấn":        {reply{status: 500, exception: "202"}, store},
		"sai mật khẩu":              {reply{status: 403, exception: "516"}, store},
		"mã lạ":                     {reply{status: 500, exception: "999"}, store},
		"proxy trả lỗi không có mã": {reply{status: 502}, store},
		"thân bị cắt":               {reply{body: `{"rule_no":1,`}, store},
		"dòng sai khuôn":            {reply{body: `{"rule_no":2}`}, store},
	} {
		t.Run(name, func(t *testing.T) {
			slice := eventread.Slice{From: testNow.Add(-time.Second), To: testNow}
			result, err := newFakeStore(t, tt.reply).open(t).Scan(t.Context(), []pipe.Program{program}, slice, 10)
			require.Error(t, err)
			require.Zero(t, result, "lát lỗi không được trả kết quả dở")
			require.NotContains(t, err.Error(), "DB::Exception", "thân của kho có thể chứa giá trị trong sự kiện")
			got := store
			if errors.Is(err, eventread.ErrTooHeavy) {
				got = heavy
			}
			if bad, ok := errors.AsType[*eventread.ProgramError](err); ok {
				got = fault
				require.Equal(t, tt.reply.exception, bad.Code)
			}
			require.Equal(t, tt.want, got)
		})
	}
}
