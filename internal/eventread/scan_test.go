package eventread_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/eventread"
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

// TestSliceEmpty kiểm lát rỗng: hai đầu bằng nhau, hoặc mốc an toàn còn ở sau.
func TestSliceEmpty(t *testing.T) {
	require.True(t, eventread.Slice{From: testNow, To: testNow}.Empty())
	require.True(t, eventread.Slice{From: testNow, To: testNow.Add(-time.Second)}.Empty())
	require.False(t, eventread.Slice{From: testNow, To: testNow.Add(time.Millisecond)}.Empty())
}
