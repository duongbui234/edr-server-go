package mtls

import (
	"context"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// ObserveExpiry xuất hạn của chứng chỉ đang nạp vào registry của tiến
// trình, cảnh báo qua log ngay và mỗi giờ khi còn dưới 30 ngày. ctx dừng
// quan sát lúc service tắt. Tiến trình nạp cặp mới qua lần khởi động sau.
//
// others là các danh tính khác của cùng tiến trình (Detection engine có thêm
// cặp nhận lời gọi). Số đo và log lấy chứng chỉ hết hạn sớm nhất, vì đường
// dùng cặp đó đứt trước.
func (id *Identity) ObserveExpiry(ctx context.Context, log *slog.Logger, registry *prometheus.Registry, others ...*Identity) {
	leaf := id.pair.Leaf
	for _, other := range others {
		if other.pair.Leaf.NotAfter.Before(leaf.NotAfter) {
			leaf = other.pair.Leaf
		}
	}
	registry.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "edr_internal_certificate_not_after_timestamp_seconds", // So với time() để lấy thời gian còn hạn.
		Help: "Thời điểm hết hạn UNIX của chứng chỉ mTLS nội bộ đang nạp.",
	}, func() float64 { return float64(leaf.NotAfter.Unix()) }))
	check := func() {
		if time.Until(leaf.NotAfter) < RenewBefore {
			log.Warn("chứng chỉ mTLS nội bộ còn dưới 30 ngày", "san", leaf.DNSNames[0], "not_after", leaf.NotAfter)
		}
	}
	check()
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				check()
			}
		}
	}()
}
