package alertmanagement

import (
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
)

// gather trả giá trị mọi chuỗi số đo trong reg, khoá là tên kèm nhãn result nếu
// có. Histogram cho hai khoá, thêm đuôi _count và _sum.
func gather(t *testing.T, reg *prometheus.Registry) map[string]float64 {
	t.Helper()
	families, err := reg.Gather()
	require.NoError(t, err)
	out := map[string]float64{}
	for _, f := range families {
		for _, m := range f.GetMetric() {
			key := f.GetName()
			for _, l := range m.GetLabel() {
				key += "/" + l.GetValue()
			}
			if h := m.GetHistogram(); h != nil {
				out[key+"_count"], out[key+"_sum"] = float64(h.GetSampleCount()), h.GetSampleSum()
			} else {
				out[key] = m.GetCounter().GetValue()
			}
		}
	}
	return out
}

// TestIntakeMetricsStartAtZero kiểm mọi chuỗi có sẵn từ lúc khởi động. Thiếu
// chuỗi thì quy tắc "tăng trong 5 phút" bỏ lỡ lần từ chối đầu tiên.
func TestIntakeMetricsStartAtZero(t *testing.T) {
	reg := prometheus.NewRegistry()
	newIntakeMetrics(reg)
	require.Equal(t, map[string]float64{
		"edr_alert_messages_total/created": 0, "edr_alert_messages_total/updated": 0,
		"edr_alert_messages_total/duplicate": 0, "edr_alert_messages_total/rejected": 0,
		"edr_alert_intake_delay_seconds_count": 0, "edr_alert_intake_delay_seconds_sum": 0,
		"edr_alert_intake_retries_total": 0, "edr_alert_position_gap_total": 0, "edr_alert_position_moved_total": 0,
	}, gather(t, reg))
}

// TestObserveMeasuresDelayOfCountedMessages kiểm chỉ bản tin được cộng mới tính
// độ trễ, và đồng hồ bên gửi chạy nhanh hơn không tạo ra số âm.
func TestObserveMeasuresDelayOfCountedMessages(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := newIntakeMetrics(reg)
	now := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	m.observe(Created, now.Add(-2*time.Second), now)
	m.observe(Updated, now.Add(3*time.Second), now) // Đồng hồ bên gửi nhanh hơn 3 giây: tính là 0.
	m.observe(Duplicate, now.Add(-72*time.Hour), now)
	m.observe(Rejected, now.Add(-72*time.Hour), now)
	got := gather(t, reg)
	require.EqualValues(t, 2, got["edr_alert_intake_delay_seconds_count"])
	require.EqualValues(t, 2, got["edr_alert_intake_delay_seconds_sum"])
	for _, r := range []Result{Created, Updated, Duplicate, Rejected} {
		require.EqualValues(t, 1, got["edr_alert_messages_total/"+string(r)], r)
	}
}
