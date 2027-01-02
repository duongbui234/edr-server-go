package detectionengine

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"maps"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// gauges trả giá trị mọi số đo của registry, theo tên kèm nhãn reason và state.
func gauges(t *testing.T, reg *prometheus.Registry) map[string]float64 {
	t.Helper()
	families, err := reg.Gather()
	require.NoError(t, err)
	out := make(map[string]float64)
	for _, family := range families {
		for _, m := range family.GetMetric() {
			name := family.GetName()
			for _, label := range m.GetLabel() {
				name += " " + label.GetValue() // Prometheus sắp nhãn theo tên: reason rồi state.
			}
			out[name] = m.GetGauge().GetValue()
		}
	}
	return out
}

// TestStateMetrics kiểm các số đo tính lúc scrape (LLD 06.16 mục 12). Bên nào không
// trả lời thì số của bên đó biến mất thay vì về 0: số 0 tắt nhầm cảnh báo vận hành.
func TestStateMetrics(t *testing.T) {
	now := time.Date(2026, 12, 23, 8, 0, 0, 0, time.UTC)
	var storeDown, bookDown error
	backlog := ledger.Backlog{
		Due:     now.Add(-90 * time.Second),
		Gaps:    map[ledger.GapKind]int{{Reason: "failed", State: "active"}: 2, {Reason: "released", State: "waiting"}: 1},
		Waiting: 3, Oldest: 12 * time.Second,
		Iocs: map[string]int{"ip": 5, "sha256": 2}, Retro: 90 * time.Minute, RetroTasks: 2,
		Packages: map[string]int{"rejected": 1, "applied": 2}, Untrusted: 1,
	}
	bounded := func(ctx context.Context) {
		deadline, ok := ctx.Deadline()
		require.True(t, ok, "kho treo thì scrape không được treo theo")
		require.Less(t, time.Until(deadline), 5*time.Second)
	}
	reg := prometheus.NewRegistry()
	reg.MustRegister(newStateCollector(func(ctx context.Context) (eventread.Horizon, error) {
		bounded(ctx)
		return eventread.Horizon{StoreNow: now, Safe: now.Add(-42500 * time.Millisecond)}, storeDown
	}, func(ctx context.Context) (ledger.Backlog, error) {
		bounded(ctx)
		return backlog, bookDown
	}, slog.New(slog.NewTextHandler(io.Discard, nil))))

	fromStore := map[string]float64{"edr_detection_horizon_lag_seconds": 42.5}
	fromBook := map[string]float64{
		"edr_detection_gaps failed active": 2, "edr_detection_gaps released waiting": 1,
		"edr_detection_outbox_waiting": 3, "edr_detection_outbox_oldest_seconds": 12,
		// Loại chưa có IoC nào vẫn là số 0, để đường số đo không mất khi danh sách bị xoá hết.
		"edr_ioc_active ip": 5, "edr_ioc_active sha256": 2, "edr_ioc_active sha1": 0, "edr_ioc_active md5": 0,
		"edr_ioc_retro_remaining_seconds": 5400,
		"edr_ioc_retro_tasks":             2,
		// Đủ ba tình trạng, kể cả tình trạng chưa có gói nào.
		"edr_detection_rule_packages pending": 0, "edr_detection_rule_packages rejected": 1, "edr_detection_rule_packages applied": 2,
		"edr_detection_rule_packages_untrusted": 1,
	}
	merge := func(sets ...map[string]float64) map[string]float64 {
		out := make(map[string]float64)
		for _, m := range sets {
			maps.Copy(out, m)
		}
		return out
	}
	lag := func(seconds float64) map[string]float64 {
		return map[string]float64{"edr_detection_scan_lag_seconds": seconds}
	}
	require.Equal(t, merge(fromStore, fromBook, lag(90)), gauges(t, reg))

	backlog.Due = now.Add(time.Hour) // Luật chạy mỗi ngày vừa đọc xong.
	require.Equal(t, merge(fromStore, fromBook, lag(0)), gauges(t, reg), "chưa tới hạn thì không chậm")
	backlog.Due = time.Time{}
	require.Equal(t, merge(fromStore, fromBook), gauges(t, reg), "không có luật nào đang chạy")

	backlog.Due = now
	storeDown = errors.New("kho không trả lời")
	require.Equal(t, fromBook, gauges(t, reg))
	storeDown, bookDown = nil, errors.New("PostgreSQL không trả lời")
	require.Equal(t, fromStore, gauges(t, reg))
}
