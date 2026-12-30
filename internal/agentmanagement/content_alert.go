package agentmanagement

// Gửi cảnh báo của phần bộ nhận diện từ content_alert lên Redpanda (06.20 mục 30). Cách làm như cảnh báo ngừng phiên bản Agent
// (publishNextHaltAlert): dòng ghi cùng giao dịch với quyết định, occurrence_id là khoá của dòng nên gửi lại không sinh cảnh báo
// mới.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

const (
	contentAlertEvery   = 5 * time.Second  // Nhịp tìm cảnh báo chờ gửi.
	contentAlertTimeout = 10 * time.Second // Hạn của một lần gửi: thiếu nó thì Redpanda treo giữ khoá dòng mãi.
)

// ContentAlertPublisher gửi các cảnh báo đã commit của phần bộ nhận diện. Nhiều tiến trình Agent Management chạy song song được:
// mỗi dòng bị khoá lúc gửi.
type ContentAlertPublisher struct {
	db         *sql.DB     // Pool role runtime.
	producer   *kgo.Client // Ghi topic alert.raw.
	log        *slog.Logger
	unsendable prometheus.Counter // Đếm dòng không dựng được bản tin.
	skipped    []string           // occurrence_id không dựng được bản tin, bỏ qua tới khi khởi động lại. Chỉ một goroutine dùng.
}

// NewContentAlertPublisher dựng bộ gửi.
func NewContentAlertPublisher(db *sql.DB, producer *kgo.Client, log *slog.Logger, unsendable prometheus.Counter) *ContentAlertPublisher {
	return &ContentAlertPublisher{db: db, producer: producer, log: log, unsendable: unsendable}
}

// Run gửi cảnh báo chờ tới khi ctx bị huỷ. Lỗi chỉ ghi log: vòng sau gửi lại.
func (p *ContentAlertPublisher) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := p.Publish(ctx); err != nil && ctx.Err() == nil {
			p.log.WarnContext(ctx, "chưa gửi được cảnh báo bộ nhận diện", "err", err)
		}
		_ = sleepContext(ctx, contentAlertEvery) // Lỗi duy nhất là ctx bị huỷ, điều kiện vòng lặp đã kiểm.
	}
}

// Publish gửi mọi cảnh báo đang chờ. Trả lỗi database hoặc Redpanda của dòng đầu tiên không gửi được; dòng đó được gửi lại ở
// lần gọi sau.
func (p *ContentAlertPublisher) Publish(ctx context.Context) error {
	for {
		attempt, cancel := context.WithTimeout(ctx, contentAlertTimeout)
		sent, err := publishNextContentAlert(attempt, p.db, p.producer, p.skipped)
		cancel()
		var bad *alertcontract.UnsendableError
		if errors.As(err, &bad) { // Đọc lại bao nhiêu lần cũng vậy: bỏ qua để dòng sau vẫn đi được.
			p.skipped = append(p.skipped, bad.OccurrenceID.String())
			p.unsendable.Inc()
			p.log.ErrorContext(ctx, "bỏ qua cảnh báo bộ nhận diện không dựng được bản tin tới khi khởi động lại", "err", err)
			continue
		}
		if err != nil || !sent {
			return err
		}
	}
}

// publishNextContentAlert gửi dòng content_alert chưa gửi cũ nhất, trừ các dòng trong skipped. Dừng giữa lúc broker đã nhận và
// lúc commit thì gửi lại cùng occurrence_id, Alert Management bỏ trùng.
//
// Trả true khi vừa gửi và commit xong một dòng, false khi hết dòng hoặc lỗi. Dòng không dựng được bản tin thì lỗi là
// *alertcontract.UnsendableError; lỗi khác là của database hay Redpanda.
func publishNextContentAlert(ctx context.Context, db *sql.DB, producer *kgo.Client, skipped []string) (bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("mở giao dịch gửi cảnh báo bộ nhận diện: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.
	var (
		id            uuid.UUID
		kind, version string
		occurred      time.Time
	)
	// SKIP LOCKED: bản Agent Management khác đang gửi dòng này thì không gửi trùng và không chờ.
	err = tx.QueryRowContext(ctx, `
		SELECT occurrence_id, kind, version, occurred_at FROM content_alert
		WHERE published_at IS NULL AND occurrence_id <> ALL(COALESCE($1::uuid[], '{}'))
		ORDER BY occurred_at, occurrence_id LIMIT 1 FOR UPDATE SKIP LOCKED`, skipped).Scan(&id, &kind, &version, &occurred)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("đọc cảnh báo bộ nhận diện chờ gửi: %w", err)
	}
	system := alertcontract.KindContentImportOverdue
	if kind == contentAlertHeld {
		system = alertcontract.KindContentTrialHeld
	}
	record, err := alertcontract.SystemAlert{
		Kind:           system,         // Chọn tên, mức độ và cách gộp của luật hệ thống.
		OccurrenceID:   id,             // Gửi lại giữ nguyên, để Alert Management bỏ trùng.
		OccurredAt:     occurred.UTC(), // Lúc giữ lại hay lúc nhắc; cũng là một phần của thực thể cảnh báo.
		ContentVersion: version,        // Bản bị giữ, hoặc bản mới nhất trong kho.
	}.Record()
	if err != nil {
		return false, err
	}
	if err := producer.ProduceSync(ctx, record).FirstErr(); err != nil {
		return false, fmt.Errorf("gửi cảnh báo bộ nhận diện lên Redpanda: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE content_alert SET published_at = clock_timestamp() WHERE occurrence_id = $1`, id); err != nil {
		return false, fmt.Errorf("đánh dấu đã gửi cảnh báo bộ nhận diện: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit mốc đã gửi cảnh báo bộ nhận diện: %w", err)
	}
	return true, nil
}
