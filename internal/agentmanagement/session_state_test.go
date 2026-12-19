package agentmanagement

import (
	"database/sql"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

// TestObservationTimeToleratesClockSkew kiểm giờ quan sát do Gateway, một máy
// khác, tạo ra. Lệch về tương lai trong maxObservationSkew được kẹp về giờ của
// Agent Management; lệch xa hơn hoặc thiếu giờ thì bỏ và đếm vào rejected.
func TestObservationTimeToleratesClockSkew(t *testing.T) {
	now := time.Date(2026, 12, 19, 8, 0, 0, 0, time.UTC)
	accepted := func(at time.Time) sql.NullTime { return sql.NullTime{Time: at, Valid: true} }
	for _, tc := range []struct {
		name     string       // Mô tả ca thử.
		unixMS   int64        // Giờ Gateway gửi, mili giây Unix.
		want     sql.NullTime // Giờ được lưu; Valid=false nghĩa là bỏ.
		rejected float64      // Số lần bộ đếm từ chối phải tăng.
	}{
		{"giờ đã qua giữ nguyên", now.Add(-time.Second).UnixMilli(), accepted(now.Add(-time.Second)), 0},
		{"Gateway nhanh 50 ms được kẹp về now", now.Add(50 * time.Millisecond).UnixMilli(), accepted(now), 0},
		{"lệch đúng bằng ngưỡng vẫn nhận", now.Add(maxObservationSkew).UnixMilli(), accepted(now), 0},
		{"lệch quá ngưỡng bị bỏ", now.Add(maxObservationSkew + time.Millisecond).UnixMilli(), sql.NullTime{}, 1},
		{"thiếu giờ bị bỏ", 0, sql.NullTime{}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rejected := prometheus.NewCounter(prometheus.CounterOpts{Name: "test_rejected_total"})
			got := observationTime(tc.unixMS, now, rejected)
			if got.Valid != tc.want.Valid || !got.Time.Equal(tc.want.Time) {
				t.Fatalf("observationTime = %v, muốn %v", got, tc.want)
			}
			var metric dto.Metric // Ảnh chụp giá trị hiện tại của bộ đếm.
			if err := rejected.Write(&metric); err != nil {
				t.Fatal(err)
			}
			if n := metric.GetCounter().GetValue(); n != tc.rejected {
				t.Fatalf("bộ đếm từ chối = %v, muốn %v", n, tc.rejected)
			}
		})
	}
}
