package eventread_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// searchParams là lượt tìm một ngày, đồng hồ đứng yên ở testNow.
func searchParams(edit func(*eventread.SearchParams)) eventread.SearchParams {
	p := eventread.SearchParams{
		Filter: eventread.Filter{From: testNow.Add(-24 * time.Hour), To: testNow},
		Limit:  50,
		Clock:  func() time.Time { return testNow },
	}
	if edit != nil {
		edit(&p)
	}
	return p
}

// Kho dừng câu quá hạn (mã 159) sau khi đã xong ít nhất một lô thì lượt tìm trả phần
// đã tìm; chưa xong lô nào thì là lỗi quá hạn (LLD 9.9 mục 5.2).
func TestSearchStoppedByTheStore(t *testing.T) {
	slow := reply{status: 500, exception: "159"}
	t.Run("ngay lô đầu", func(t *testing.T) {
		_, err := newFakeStore(t, slow).open(t).Search(t.Context(), searchParams(nil))
		require.ErrorIs(t, err, eventread.ErrQueryTimeout)
	})
	t.Run("sau một lát trống", func(t *testing.T) {
		page, err := newFakeStore(t, reply{}, slow).open(t).Search(t.Context(), searchParams(nil))
		require.NoError(t, err)
		require.False(t, page.Complete)
		require.Empty(t, page.Events)
		at := testNow.Add(-time.Hour) // Đầu lát đầu tiên.
		require.Equal(t, at, page.SearchedTo)
		require.Equal(t, eventread.Cursor{Time: at}, page.Next)
	})
	t.Run("ở bước chọn lần ghi đầu của lô sau", func(t *testing.T) {
		first := eventRow(1) // Lô cỡ 1 đầy, nên con trỏ là khoá của sự kiện 1.
		page, err := newFakeStore(t, reply{body: first}, reply{body: first}, reply{body: eventRow(2)}, slow).
			open(t).Search(t.Context(), searchParams(func(p *eventread.SearchParams) { p.Batch = 1 }))
		require.NoError(t, err)
		require.False(t, page.Complete)
		require.Len(t, page.Events, 1)
		require.Equal(t, eventread.Cursor{Time: testNow.Add(-time.Second), EventID: eventID(1)}, page.Next)
	})
}

// Mỗi câu gửi kèm số giây còn lại của lượt, không quá trần của tài khoản; còn dưới
// một giây thì không gửi câu nào, vì 0 với ClickHouse là không giới hạn.
func TestSearchSendsTheTimeLeft(t *testing.T) {
	tests := []struct {
		name string
		left time.Duration // Cancel so với đồng hồ; 0 là không đặt Cancel.
		want string        // max_execution_time trên URL; rỗng là không gửi.
		err  error
	}{
		{name: "còn 7,9 giây thì gửi 7", left: 7900 * time.Millisecond, want: "7"},
		{name: "còn nhiều hơn trần tài khoản", left: time.Hour, want: "30"},
		{name: "không đặt mốc huỷ", want: ""},
		{name: "còn dưới một giây", left: 500 * time.Millisecond, err: eventread.ErrQueryTimeout},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeStore(t, reply{}, reply{}, reply{}, reply{}, reply{})
			_, err := f.open(t).Search(t.Context(), searchParams(func(p *eventread.SearchParams) {
				if tt.left != 0 {
					p.Cancel = testNow.Add(tt.left)
				}
			}))
			require.ErrorIs(t, err, tt.err)
			if tt.err != nil {
				require.Empty(t, f.queries)
				return
			}
			require.NotEmpty(t, f.urls)
			for _, u := range f.urls {
				require.Equal(t, tt.want, u.Get("max_execution_time"))
			}
		})
	}
}

// Một lô là hai câu. Câu thứ hai chỉ được chạy phần giờ câu thứ nhất chừa lại: gửi lại
// nguyên số cũ thì kho được chạy quá hạn của lượt, ctx hết trước và phần đã tìm mất theo.
func TestSearchGivesTheSecondStatementOnlyTheTimeThatRemains(t *testing.T) {
	// run tìm với hạn 7 giây, mỗi câu kho nhận coi như mất perQuery.
	run := func(t *testing.T, perQuery time.Duration) (*fakeStore, error) {
		row := reply{body: eventRow(1)}
		f := newFakeStore(t, row, row)
		_, err := f.open(t).Search(t.Context(), searchParams(func(p *eventread.SearchParams) {
			p.From, p.Cancel = testNow.Add(-time.Hour), testNow.Add(7*time.Second)
			p.Clock = func() time.Time { return testNow.Add(time.Duration(len(f.queries)) * perQuery) }
		}))
		return f, err
	}
	t.Run("câu trước mất 5 giây thì câu sau còn 2", func(t *testing.T) {
		f, err := run(t, 5*time.Second)
		require.NoError(t, err)
		require.Len(t, f.urls, 2)
		require.Equal(t, "7", f.urls[0].Get("max_execution_time"))
		require.Equal(t, "2", f.urls[1].Get("max_execution_time"))
	})
	t.Run("câu trước ăn hết hạn thì không gửi câu sau", func(t *testing.T) {
		f, err := run(t, 10*time.Second)
		require.ErrorIs(t, err, eventread.ErrQueryTimeout)
		require.Len(t, f.queries, 1)
	})
}

// Lượt tìm của tệp xuất đọc kèm JSON OCSF, nên một lô có thể làm phản hồi quá 4 MiB.
// Lỗi đó do cỡ dữ liệu: đọc lại cùng lô không bao giờ qua, nên lô giảm một nửa (LLD 9.9
// mục 8.3).
func TestSearchHalvesTheBatchWhenTheReplyIsTooLong(t *testing.T) {
	huge := reply{body: eventRow(1) + strings.Repeat(" ", 4<<20)}
	both, one, two := reply{body: eventRow(1) + eventRow(2)}, reply{body: eventRow(1)}, reply{body: eventRow(2)}
	params := func(edit func(*eventread.SearchParams)) eventread.SearchParams {
		return searchParams(func(p *eventread.SearchParams) {
			p.From, p.WithRaw, p.Batch = testNow.Add(-time.Hour), true, 4 // Đúng một lát.
			if edit != nil {
				edit(p)
			}
		})
	}
	f := newFakeStore(t, both, huge, both, huge, one, one, two, two, reply{})
	page, err := f.open(t).Search(t.Context(), params(nil))
	require.NoError(t, err)
	require.True(t, page.Complete)
	require.Len(t, page.Events, 2)
	require.True(t, page.Next.Time.IsZero())
	var limits []string
	for i := range f.queries {
		if strings.Contains(f.queries[i].Get("query"), "LIMIT {limit:UInt32}") { // Câu lấy khoá của lô.
			limits = append(limits, f.queries[i].Get("param_limit"))
		}
	}
	require.Equal(t, []string{"4", "2", "1", "1", "1"}, limits)

	// Một sự kiện một lô vẫn quá trần thì không còn cách chia: lỗi, và thử lại vô ích.
	_, err = newFakeStore(t, one, huge).open(t).Search(t.Context(), params(func(p *eventread.SearchParams) { p.Batch = 1 }))
	require.Error(t, err)
	require.True(t, eventread.Broken(err), err)
}

// Kho từ chối câu đã dịch thì đọc lại vẫn lỗi; quá hạn hay lỗi khác của kho thì không.
func TestBrokenTellsQueryFaultsFromStoreFaults(t *testing.T) {
	for code, broken := range map[string]bool{"47": true, "386": true, "159": false, "202": false, "999": false} {
		_, err := newFakeStore(t, reply{status: 500, exception: code}).open(t).Search(t.Context(), searchParams(nil))
		require.Error(t, err)
		require.Equal(t, broken, eventread.Broken(err), "mã %s", code)
	}
}

// Dòng thiếu giờ ghi là dữ liệu hỏng: đọc lại vẫn nguyên như vậy, nên việc chạy nền phải
// bỏ thay vì thử lại (LLD 9.9 mục 8.4).
func TestBrokenTellsABadStoreRow(t *testing.T) {
	key := reply{body: eventRow(1)}
	bad := reply{body: `{"event_id":"` + eventID(1) + `","time_ms":1}` + "\n"}
	_, err := newFakeStore(t, key, bad).open(t).Search(t.Context(), searchParams(nil))
	require.Error(t, err)
	require.True(t, eventread.Broken(err), err)
}

// Tệp xuất chỉ lấy dòng ghi kho trước mốc chốt lúc tạo việc (LLD 9.9 mục 8.1), ở cả
// câu lấy khoá lẫn câu chọn lần ghi đầu.
func TestSearchStopsAtTheIngestMark(t *testing.T) {
	row := reply{body: eventRow(1)}
	f := newFakeStore(t, row, row)
	mark := testNow.Add(-time.Minute)
	_, err := f.open(t).Search(t.Context(), searchParams(func(p *eventread.SearchParams) {
		p.From, p.IngestBefore = testNow.Add(-time.Hour), mark
	}))
	require.NoError(t, err)
	require.Len(t, f.queries, 2)
	for _, q := range f.queries {
		require.Contains(t, q.Get("query"), "ingest_time < {ingest_before:DateTime64(3, 'UTC')}")
		require.Equal(t, "2026-12-22 09:59:00.123", q.Get("param_ingest_before"))
	}
}
