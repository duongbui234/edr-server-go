package siem

// Đưa cảnh báo hệ thống từ alert_outbox lên topic alert (06.22 mục 8). Dòng được ghi cùng
// giao dịch với lần đổi tình trạng và chỉ xoá sau khi broker nhận, nên dịch vụ bị giết ở giữa
// thì không mất cảnh báo. Gửi lại giữ nguyên ID bản tin, nên Alert Management không đếm đôi.
//
// Vòng này chạy ở mọi bản, không cần khoá gửi: khoá đang kẹt thì cảnh báo về việc đó vẫn phải
// đi. Hai bản cùng lấy một dòng thì topic có hai bản tin giống hệt nhau, và Alert Management
// loại bản trùng theo ID.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// Hạn của vòng đưa cảnh báo.
const (
	alertBatch       = 100                // Số dòng mỗi lần đọc.
	alertTimeout     = 5 * time.Second    // Hạn một lần ghi lên topic.
	alertExpiry      = 7 * 24 * time.Hour // Dòng già hơn thì bỏ, để vòng có giới hạn thời gian.
	reasonExpired    = "expired"          // Nhãn của số đo: chờ quá alertExpiry.
	reasonUnsendable = "unsendable"       // Nhãn của số đo: không dựng được bản tin.
)

// QueuedAlert là một dòng của alert_outbox.
type QueuedAlert struct {
	ID         uuid.UUID // OccurrenceID của bản tin; gửi lại giữ nguyên.
	Kind       string    // Loại cảnh báo hệ thống.
	Connection string    // Kết nối hỏng, "siem".
	At         time.Time // Giờ của lần đổi tình trạng.
}

// AlertQueue là alert_outbox.
type AlertQueue interface {
	// Queued đọc tối đa limit dòng, cũ trước.
	Queued(ctx context.Context, limit int) ([]QueuedAlert, error)
	// Remove xoá một dòng đã lên topic, hoặc bị bỏ.
	Remove(ctx context.Context, id uuid.UUID) error
}

// runAlerts đưa cảnh báo đang chờ lên topic tới khi ctx bị huỷ: mỗi nhịp theo dõi, và ngay
// khi vòng theo dõi vừa xếp cảnh báo. Lỗi tạm thời thì thử lại, giãn tới RetryMax.
func (l *Loop) runAlerts(ctx context.Context) {
	var producer *kgo.Client // Chỉ dựng khi có việc.
	defer func() {
		if producer != nil {
			producer.Close()
		}
	}()
	failed := 0 // Số lượt hỏng liên tiếp.
	for ctx.Err() == nil {
		wait, wake := l.options.MonitorEvery, l.alertWake
		if err := l.publishAlerts(ctx, &producer); err != nil && ctx.Err() == nil {
			l.options.Log.WarnContext(ctx, "chưa đưa được cảnh báo hệ thống lên topic", "err", err)
			// Đang hỏng thì lời báo mới không được cắt ngắn thời gian chờ.
			wait, wake = backoffDelay(failed, l.options.RetryMin, l.options.RetryMax), nil
			failed++
		} else {
			failed = 0
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
		case <-wake:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// publishAlerts đưa mọi dòng đang chờ lên topic, cũ trước. Dòng hỏng vĩnh viễn hay quá hạn
// thì bỏ, ghi log và đếm, nên nó không chặn các dòng sau. producer được dựng ở lần cần đầu
// tiên. Trả lỗi tạm thời của kho hay broker.
func (l *Loop) publishAlerts(ctx context.Context, producer **kgo.Client) error {
	for {
		call, cancel := context.WithTimeout(ctx, watchCallTimeout)
		queued, err := l.store.Alerts().Queued(call, alertBatch)
		cancel()
		if err != nil {
			return err
		}
		for _, alert := range queued {
			if err := l.publishAlert(ctx, producer, alert); err != nil {
				return err
			}
		}
		if len(queued) < alertBatch {
			return nil
		}
	}
}

// publishAlert đưa một dòng lên topic rồi xoá nó. Trả lỗi khi phải thử lại.
func (l *Loop) publishAlert(ctx context.Context, producer **kgo.Client, alert QueuedAlert) error {
	drop := func(reason string, cause error) error {
		l.options.Log.ErrorContext(ctx, "bỏ một cảnh báo hệ thống", "id", alert.ID, "kind", alert.Kind, "reason", reason, "err", cause)
		l.metrics.dropped.WithLabelValues(reason).Inc()
		return l.removeAlert(ctx, alert.ID)
	}
	if l.options.Now().Sub(alert.At) > alertExpiry {
		return drop(reasonExpired, nil)
	}
	record, err := alertcontract.SystemAlert{
		Kind:         alert.Kind,       // Loại cảnh báo, quyết định tên và mức độ.
		OccurrenceID: alert.ID,         // Giữ nguyên qua các lần gửi lại để Alert Management loại trùng.
		OccurredAt:   alert.At,         // Giờ tình trạng đổi, không phải giờ gửi.
		Connection:   alert.Connection, // Kết nối hỏng: đối tượng mà cảnh báo gộp theo.
	}.Record()
	if _, unsendable := errors.AsType[*alertcontract.UnsendableError](err); unsendable {
		return drop(reasonUnsendable, err)
	}
	if err != nil {
		return err
	}
	record.Topic = l.options.Topic
	if *producer == nil {
		client, err := kgo.NewClient(append(slices.Clone(l.options.Brokers),
			kgo.RequiredAcks(kgo.AllISRAcks()),       // Mất một broker không mất cảnh báo đã nhận.
			kgo.AllowIdempotentProduceCancellation(), // Hết hạn thì bỏ lần ghi; gửi lại trùng được Alert Management loại.
		)...)
		if err != nil {
			return fmt.Errorf("dựng client ghi cảnh báo: %w", err)
		}
		*producer = client
	}
	call, cancel := context.WithTimeout(ctx, alertTimeout)
	defer cancel()
	if err := (*producer).ProduceSync(call, record).FirstErr(); err != nil {
		// Client nhớ ID của topic: topic bị tạo lại trong lúc chạy thì mọi lần ghi sau đều hỏng
		// (UNKNOWN_TOPIC_ID) tới khi khởi động lại. Bỏ client để lần thử sau hỏi lại từ đầu.
		(*producer).Close()
		*producer = nil
		return fmt.Errorf("ghi cảnh báo %s lên topic: %w", alert.ID, err)
	}
	return l.removeAlert(ctx, alert.ID)
}

// removeAlert xoá một dòng của alert_outbox. Bản tin đã lên topic thì dừng dịch vụ cũng không
// được bỏ việc xoá, nếu không lần chạy sau gửi trùng.
func (l *Loop) removeAlert(ctx context.Context, id uuid.UUID) error {
	// Hạn thêm sau khi dịch vụ dừng suy từ ngân sách tắt máy, như mọi bước dừng khác của luồng gửi.
	record, cancel := detach(ctx, l.options.StopTimeout/4)
	defer cancel()
	return l.store.Alerts().Remove(record, id)
}
