package eventread_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/pipe"
)

// tallyParams là lượt đếm theo process.name trong khoảng window trước testNow, đồng hồ
// đứng yên nên lát nào cũng tính là nhanh.
func tallyParams(t *testing.T, window time.Duration) eventread.TallyParams {
	t.Helper()
	group, err := pipe.GroupingBy("process.name")
	require.NoError(t, err)
	return eventread.TallyParams{
		Filter: eventread.Filter{From: testNow.Add(-window), To: testNow},
		Group:  group,
		Clock:  func() time.Time { return testNow },
	}
}

// memoryError là phản hồi của kho khi một câu vượt trần bộ nhớ của chính nó.
var memoryError = reply{status: 500, exception: "241", body: "Code: 241. DB::Exception: Query memory limit exceeded"}

// sliceLengths là độ dài từng lát mà kho giả đã nhận.
func sliceLengths(t *testing.T, f *fakeStore) []time.Duration {
	t.Helper()
	const layout = "2006-01-02 15:04:05.000"
	var out []time.Duration
	for _, q := range f.queries {
		from, err := time.Parse(layout, q.Get("param_slice_from"))
		require.NoError(t, err)
		to, err := time.Parse(layout, q.Get("param_slice_to"))
		require.NoError(t, err)
		out = append(out, to.Sub(from))
	}
	return out
}

// minutes đổi số phút thành danh sách độ dài.
func minutes(values ...float64) []time.Duration {
	out := make([]time.Duration, len(values))
	for i, v := range values {
		out[i] = time.Duration(v * float64(time.Minute))
	}
	return out
}

// Lát đầu 10 phút, nhanh thì gấp đôi tới trần 6 giờ; số của các lát được cộng lại.
func TestTallyAddsUpGrowingSlices(t *testing.T) {
	first := reply{body: `{"value":"a","n":2}` + "\n" + `{"value":null,"n":1}`}
	second := reply{body: `{"value":"b","n":5}` + "\n" + `{"value":"a","n":1}`}
	f := newFakeStore(t, append([]reply{first, second}, slices.Repeat([]reply{{}}, 20)...)...)

	got, err := f.open(t).Tally(t.Context(), tallyParams(t, 24*time.Hour))
	require.NoError(t, err)
	require.Equal(t, eventread.Tally{
		Buckets: []eventread.Bucket{{Value: "b", Count: 5}, {Value: "a", Count: 3}},
		Total:   9, Missing: 1,
	}, got)
	require.Equal(t, minutes(10, 20, 40, 80, 160, 320, 360, 360, 90), sliceLengths(t, f))
}

// Kho hết bộ nhớ thì đọc lại đoạn đó với lát ngắn một nửa; lát một phút vẫn quá thì
// là lỗi.
func TestTallyShortensSlicesThatRunOutOfMemory(t *testing.T) {
	t.Run("rồi đi tiếp", func(t *testing.T) {
		f := newFakeStore(t, memoryError, reply{}, reply{}, reply{})
		_, err := f.open(t).Tally(t.Context(), tallyParams(t, 15*time.Minute))
		require.NoError(t, err)
		require.Equal(t, minutes(10, 5, 5, 5), sliceLengths(t, f))
	})
	// Lát vừa đạt mà giãn lại ngay đúng độ dài vừa hỏng thì cứ một câu đạt là một câu
	// hỏng, mất nửa hạn của lượt đếm. Chỉ thử dài hơn sau tám lát đạt liền nhau.
	t.Run("không thử lại ngay độ dài vừa hỏng", func(t *testing.T) {
		f := newFakeStore(t, append([]reply{{}, memoryError}, slices.Repeat([]reply{{}}, 9)...)...)
		_, err := f.open(t).Tally(t.Context(), tallyParams(t, 110*time.Minute))
		require.NoError(t, err)
		require.Equal(t, minutes(10, 20, 10, 10, 10, 10, 10, 10, 10, 10, 20), sliceLengths(t, f))
	})
	t.Run("tới lát ngắn nhất", func(t *testing.T) {
		f := newFakeStore(t, slices.Repeat([]reply{memoryError}, 10)...)
		_, err := f.open(t).Tally(t.Context(), tallyParams(t, time.Hour))
		require.ErrorIs(t, err, eventread.ErrTooHeavy)
		require.Equal(t, minutes(10, 5, 2.5, 1.25, 1), sliceLengths(t, f))
	})
}

// Hết giờ giữa chừng thì không trả số dở.
func TestTallyReturnsNoPartialCounts(t *testing.T) {
	f := newFakeStore(t, reply{body: `{"value":"a","n":2}`}, reply{status: 500, exception: "159"})
	got, err := f.open(t).Tally(t.Context(), tallyParams(t, time.Hour))
	require.ErrorIs(t, err, eventread.ErrQueryTimeout)
	require.Zero(t, got)
}

// buckets là n dòng kết quả với n giá trị khác nhau, đánh số từ first.
func buckets(first, n int) reply {
	var body strings.Builder
	for i := range n {
		fmt.Fprintf(&body, "{\"value\":\"v%d\",\"n\":1}\n", first+i)
	}
	return reply{body: body.String()}
}

// Đúng 20.000 giá trị thì được; thêm một giá trị, trong một lát hay cộng dồn, thì từ
// chối. Dòng không có trường không tính là một nhóm.
func TestTallyLimitsDistinctValues(t *testing.T) {
	t.Run("đúng trần và có dòng không có trường", func(t *testing.T) {
		full := buckets(0, eventread.MaxBuckets)
		full.body += `{"value":null,"n":4}`
		got, err := newFakeStore(t, full).open(t).Tally(t.Context(), tallyParams(t, time.Minute))
		require.NoError(t, err)
		require.Len(t, got.Buckets, eventread.MaxBuckets)
	})
	t.Run("một lát quá trần", func(t *testing.T) {
		_, err := newFakeStore(t, buckets(0, eventread.MaxBuckets+1)).open(t).Tally(t.Context(), tallyParams(t, time.Minute))
		require.ErrorIs(t, err, eventread.ErrTooManyBuckets)
	})
	t.Run("cộng dồn quá trần", func(t *testing.T) {
		f := newFakeStore(t, buckets(0, eventread.MaxBuckets), buckets(eventread.MaxBuckets, 1))
		_, err := f.open(t).Tally(t.Context(), tallyParams(t, 20*time.Minute))
		require.ErrorIs(t, err, eventread.ErrTooManyBuckets)
	})
}
