package eventread_test

import (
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
