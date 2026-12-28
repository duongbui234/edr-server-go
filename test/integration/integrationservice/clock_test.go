package integrationservice_test

// Đồng hồ test chỉnh được cho các mốc dài của luồng gửi (nhịp đóng sạch 45 giây, cửa sổ gửi
// lại 5 phút), để test không chờ thật.

import (
	"context"
	"database/sql"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
)

// testClock là giờ thật cộng một độ lệch test đẩy được. Vẫn mang đồng hồ đơn điệu của
// time.Now nên các phép trừ không bị ảnh hưởng khi giờ máy đổi.
type testClock struct{ offset atomic.Int64 }

// newTestClock dựng đồng hồ chưa lệch.
func newTestClock() *testClock { return &testClock{} }

// now là giờ theo đồng hồ này.
func (c *testClock) now() time.Time { return time.Now().Add(time.Duration(c.offset.Load())) }

// advance đẩy đồng hồ tới trước d.
func (c *testClock) advance(d time.Duration) { c.offset.Add(int64(d)) }

// use cắm đồng hồ vào tuỳ chọn của luồng gửi.
func (c *testClock) use(o *siem.LoopOptions) { o.Now = c.now }

// cleanClose đọc giờ đóng sạch gần nhất đã ghi vào kho; zero khi chưa lần nào.
func (s *sendLab) cleanClose(t *testing.T) time.Time {
	t.Helper()
	var at sql.NullTime
	require.NoError(t, s.admin.QueryRowContext(context.Background(), "SELECT last_clean_close_at FROM siem_status").Scan(&at))
	return at.Time
}

// waitForCleanClose chờ một lần đóng sạch mới hơn after, rồi trả giờ của nó.
func (s *sendLab) waitForCleanClose(t *testing.T, after time.Time) time.Time {
	t.Helper()
	var at time.Time
	eventually(t, func() bool { at = s.cleanClose(t); return at.After(after) }, "một lần đóng sạch")
	return at
}
