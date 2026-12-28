package integrationservice

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestReadinessToleratesShortStoreOutage: PostgreSQL chớp nhoáng không làm dịch vụ
// bị coi là chưa sẵn sàng; không đọc được quá 1 phút thì có; đọc lại được thì tính lại từ đầu.
func TestReadinessToleratesShortStoreOutage(t *testing.T) {
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC) // Đồng hồ giả, test tự vặn.
	down := errors.New("PostgreSQL không tới được")
	var pingErr error // Kết quả lần ping kế tiếp.
	check := newStoreReadiness(func(context.Context) error { return pingErr }, func() time.Time { return now }).Check

	steps := []struct {
		name  string        // Tên bước, in ra khi hỏng.
		after time.Duration // Vặn đồng hồ thêm bao lâu trước khi kiểm.
		ping  error         // PostgreSQL trả gì.
		ready bool          // /readyz phải coi là sẵn sàng hay không.
	}{
		{name: "đọc được", ready: true},
		{name: "vừa hỏng", after: time.Second, ping: down, ready: true},
		{name: "hỏng đúng 1 phút", after: 59 * time.Second, ping: down, ready: true},
		{name: "hỏng quá 1 phút", after: time.Second, ping: down},
		{name: "đọc lại được", after: time.Hour, ready: true},
		{name: "hỏng lần nữa, tính từ lần đọc được gần nhất", after: 30 * time.Second, ping: down, ready: true},
	}
	for _, step := range steps {
		now = now.Add(step.after)
		pingErr = step.ping
		err := check(t.Context())
		if step.ready {
			require.NoError(t, err, step.name)
		} else {
			require.ErrorIs(t, err, down, step.name)
		}
	}
}
