package siem

import (
	"context"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// memoryQueue là alert_outbox trong bộ nhớ.
type memoryQueue struct{ rows []QueuedAlert }

// Queued trả tối đa limit dòng đầu. Bản chép, để việc xoá sau đó không sửa lô đang duyệt.
func (q *memoryQueue) Queued(_ context.Context, limit int) ([]QueuedAlert, error) {
	return slices.Clone(q.rows[:min(limit, len(q.rows))]), nil
}

// Remove xoá dòng có ID đã cho.
func (q *memoryQueue) Remove(_ context.Context, id uuid.UUID) error {
	q.rows = slices.DeleteFunc(q.rows, func(a QueuedAlert) bool { return a.ID == id })
	return nil
}

// alertsOnly là kho chỉ có bảng cảnh báo. Người đưa cảnh báo không gọi phần khác của Store;
// lỡ gọi thì test panic ở giao diện rỗng được nhúng.
type alertsOnly struct {
	Store              // nil: chỉ để thoả giao diện.
	queue *memoryQueue // Bảng cảnh báo giả.
}

// Alerts trả bảng cảnh báo giả.
func (s alertsOnly) Alerts() AlertQueue { return s.queue }

// TestPublisherDropsRowsItCanNeverSend: dòng quá 7 ngày và dòng không dựng được bản tin (bản
// mã cũ đọc loại mà bản mới ghi) bị bỏ và đếm, nên chúng không chặn các dòng sau mãi (06.22
// mục 8; CODING_STANDARDS.md, "Thử lại và consumer"). Cả hai nhánh không chạm broker.
func TestPublisherDropsRowsItCanNeverSend(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	queue := &memoryQueue{rows: []QueuedAlert{
		{ID: uuid.New(), Kind: alertcontract.KindSIEMUnreachable, Connection: "siem", At: now.Add(-7*24*time.Hour - time.Second)},
		{ID: uuid.New(), Kind: "integration.loai_cua_ban_moi", Connection: "siem", At: now},
	}}
	registry := prometheus.NewRegistry() // Số đo riêng của bài.
	loop, err := NewLoop(alertsOnly{queue: queue}, LoopOptions{
		Log:     slog.New(slog.DiscardHandler),             // Lỗi ghi log là điều đang mong đợi.
		Brokers: []kgo.Opt{kgo.SeedBrokers("127.0.0.1:1")}, // Không ai nghe: lỡ ghi lên topic thì test hỏng.
		Metrics: registry,                                  // Nơi đọc lại số đo ở cuối bài.
		Now:     func() time.Time { return now },           // Mốc để tính tuổi của dòng.
	})
	require.NoError(t, err)

	var producer *kgo.Client
	require.NoError(t, loop.publishAlerts(t.Context(), &producer))

	require.Empty(t, queue.rows)
	require.Nil(t, producer, "không dòng nào cần ghi lên topic")
	require.Equal(t, map[string]float64{"expired": 1, "unsendable": 1}, droppedByReason(t, registry))
}

// droppedByReason đọc bộ đếm cảnh báo bị bỏ theo nhãn reason.
func droppedByReason(t *testing.T, registry *prometheus.Registry) map[string]float64 {
	t.Helper()
	families, err := registry.Gather()
	require.NoError(t, err)
	out := map[string]float64{}
	for _, family := range families {
		if family.GetName() != "edr_integration_siem_alerts_dropped_total" {
			continue
		}
		for _, metric := range family.GetMetric() {
			out[metric.GetLabel()[0].GetValue()] = metric.GetCounter().GetValue() // Số đo này chỉ có một nhãn.
		}
	}
	return out
}
