package detectionengine

import (
	"context"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
)

const (
	// publishInterval là chu kỳ tự kiểm outbox, phòng khi lỡ tín hiệu: bản tin do bản
	// Detection engine khác ghi, hoặc còn lại từ lần chạy trước (LLD 06.16 mục 9).
	publishInterval = time.Second
	// publishTimeout là hạn của một lô. Trong lúc đó giao dịch giữ khoá các dòng đang
	// gửi, và phải xong trước khi PostgreSQL huỷ giao dịch im lặng quá 30 giây.
	publishTimeout = 10 * time.Second
)

// newProducer tạo client gửi topic alert. Chưa nối tới broker, nên Redpanda dừng
// thì dịch vụ vẫn khởi động và luật vẫn chạy.
//
// Tham số:
//   - brokers: địa chỉ host:port từ EDR_DETECTION_ENGINE_KAFKA_BROKERS.
//   - opts:    TLS và danh tính SCRAM của dịch vụ.
func newProducer(brokers []string, opts ...kgo.Opt) (*kgo.Client, error) {
	return kgo.NewClient(append([]kgo.Opt{
		kgo.SeedBrokers(brokers...),
		kgo.RequiredAcks(kgo.AllISRAcks()),       // Chỉ coi là đã gửi khi mọi bản sao đồng bộ đã ghi.
		kgo.AllowIdempotentProduceCancellation(), // Cho bỏ dở lần gửi khi hết hạn. Outbox còn giữ bản tin nên gửi lại cùng ID.
	}, opts...)...)
}

// runPublisher gửi các bản tin trong outbox tới khi ctx bị huỷ. Bản tin chưa gửi
// được nằm lại trong PostgreSQL, nên lỗi chỉ được ghi log rồi thử lại.
//
// Tham số:
//   - publish: gửi một lô, trả số bản tin đã được Redpanda xác nhận, có thể kèm lỗi.
//   - wake:    có tín hiệu nghĩa là outbox có thể vừa có bản tin mới.
//   - log:     logger của tiến trình.
func runPublisher(ctx context.Context, publish func(context.Context) (int, error), wake <-chan struct{}, log *slog.Logger) {
	timer := time.NewTimer(0) // Lượt đầu chạy ngay, để bản tin còn lại từ lần chạy trước không phải chờ thêm.
	defer timer.Stop()
	failures := 0 // Số lượt lỗi liên tiếp.
	for {
		signal := wake
		if failures > 0 {
			// Redpanda đang lỗi thì không nhận tín hiệu: luật vẫn khớp mỗi giây, và mỗi
			// lần thử là một lần giữ khoá chờ broker. Kênh nil không bao giờ sẵn sàng.
			signal = nil
		}
		select {
		case <-ctx.Done():
		case <-timer.C:
		case <-signal:
		}
		if ctx.Err() != nil { // Kiểm sau select, cùng lý do như runLane.
			return
		}
		wait := publishInterval
		sent, err := publishOnce(ctx, publish)
		switch {
		case err != nil:
			if ctx.Err() == nil { // Dịch vụ đang dừng thì lần gửi bị huỷ là bình thường.
				log.ErrorContext(ctx, "gửi cảnh báo lên Redpanda, sẽ thử lại", "err", err)
			}
			failures++
			wait = ledger.Backoff(failures, maxRetryWait)
		case sent > 0:
			failures, wait = 0, 0 // Có thể còn hàng chờ phía sau.
		default:
			failures = 0
		}
		timer.Reset(wait)
	}
}

// reportRejected trả hàm mà Ledger.Publish gọi cho mỗi bản tin Redpanda không bao
// giờ nhận được (LLD 06.16 mục 9): đếm và ghi một dòng lỗi.
//
// Tham số:
//   - ctx:     context của vòng gửi, để dòng log mang trace_id.
//   - counter: bộ đếm của newRejectedCounter.
//   - log:     logger của tiến trình.
func reportRejected(ctx context.Context, counter *prometheus.CounterVec, log *slog.Logger) func(ledger.Rejected) {
	return func(r ledger.Rejected) {
		counter.WithLabelValues(r.Code).Inc()
		log.ErrorContext(ctx, "Redpanda không nhận được bản tin cảnh báo này, bỏ qua tới khi khởi động lại",
			"occurrence_id", r.OccurrenceID, "alert_id", r.AlertID.String(), "err", r.Err)
	}
}

// publishOnce gửi một lô với hạn publishTimeout. Trả kết quả của publish.
func publishOnce(ctx context.Context, publish func(context.Context) (int, error)) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, publishTimeout)
	defer cancel()
	return publish(ctx)
}
