package identityaccess

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
)

const alertTopic = "alert" // Topic được tạo trước ở Redpanda theo ADR 0005.

// accountLockAlert là dữ liệu được phép gửi từ một dòng outbox đã commit.
type accountLockAlert struct {
	OccurrenceID string    `json:"occurrence_id"` // ID giữ nguyên qua mọi lần gửi lại.
	UserID       string    `json:"user_id"`       // ID tài khoản bị khoá lấy từ DB.
	Username     string    `json:"username"`      // Tên đăng nhập của user_id, để người đọc cảnh báo không phải tra ID. Bên đọc bản cũ bỏ qua.
	Kind         string    `json:"kind"`          // Loại cảnh báo cố định trong schema IAM.
	OccurredAt   time.Time `json:"occurred_at"`   // Giờ server áp dụng lần khoá.
	LockedUntil  time.Time `json:"locked_until"`  // Hạn của chính lần khoá đó.
}

// enqueueAccountLock lưu một lần khoá của userID trong tx đang cập nhật tài
// khoản. now và until là giờ quyết định và hạn khoá từ Login. Nếu INSERT lỗi,
// bên gọi phải huỷ giao dịch để quyết định và cảnh báo luôn đi cùng nhau.
func enqueueAccountLock(ctx context.Context, tx *sql.Tx, userID uuid.UUID, now, until time.Time) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO iam_alert_outbox (occurrence_id, user_id, kind, occurred_at, locked_until)
		VALUES ($1, $2, 'account_temporarily_locked', $3, $4)
	`, uuid.New(), userID, now, until)
	return err
}

// newAlertProducer dùng các địa chỉ broker từ cấu hình IAM. Trả client hoặc
// lỗi cấu hình. Kết nối được mở khi worker gửi nên Login vẫn chạy khi broker gián đoạn.
// kafkaOpts truyền cấu hình TLS và danh tính của service gọi.
func newAlertProducer(brokers []string, kafkaOpts ...kgo.Opt) (*kgo.Client, error) {
	return kgo.NewClient(append([]kgo.Opt{
		kgo.SeedBrokers(brokers...),              // Địa chỉ đầu tiên để tìm leader của topic đã tạo.
		kgo.RequiredAcks(kgo.AllISRAcks()),       // Chờ mọi bản sao đồng bộ xác nhận ghi.
		kgo.AllowIdempotentProduceCancellation(), // Cho phép huỷ lần gửi khi dừng worker. Outbox giữ ID để gửi bù.
	}, kafkaOpts...)...)
}

// publishNextAlert dùng db runtime và producer của worker để gửi một dòng.
// Trả true sau khi đánh dấu đã gửi và commit, false nếu hết việc hoặc DB/broker lỗi.
func publishNextAlert(ctx context.Context, db *sql.DB, producer *kgo.Client) (bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("mở giao dịch gửi cảnh báo: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var event accountLockAlert
	// Giữ khoá tới khi đánh dấu. Worker khác có thể lấy dòng tiếp theo trong lúc chờ broker.
	// Tên đọc lúc gửi chứ không lúc khoá: tên đăng nhập không đổi được và không cấp
	// lại cho tài khoản khác. Câu con không bị FOR UPDATE khoá, nên việc gửi không
	// chặn đăng nhập của tài khoản đó.
	err = tx.QueryRowContext(ctx, `
		SELECT o.occurrence_id, o.user_id, o.kind, o.occurred_at, o.locked_until,
			coalesce((SELECT u.username FROM iam_users AS u WHERE u.id = o.user_id), '')
		FROM iam_alert_outbox AS o WHERE o.published_at IS NULL
		ORDER BY o.occurred_at, o.occurrence_id LIMIT 1 FOR UPDATE SKIP LOCKED
	`).Scan(&event.OccurrenceID, &event.UserID, &event.Kind, &event.OccurredAt, &event.LockedUntil, &event.Username)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("lấy cảnh báo chờ gửi: %w", err)
	}
	event.OccurredAt, event.LockedUntil = event.OccurredAt.UTC(), event.LockedUntil.UTC()
	payload, err := json.Marshal(event)
	if err != nil {
		return false, fmt.Errorf("mã hoá cảnh báo: %w", err)
	}
	if err := producer.ProduceSync(ctx, &kgo.Record{
		Topic: alertTopic,                 // Topic cảnh báo do vận hành tạo.
		Key:   []byte(event.OccurrenceID), // Bản gửi lại mang cùng khoá Kafka và cùng ID trong JSON.
		Value: payload,                    // Chỉ các trường trong accountLockAlert.
	}).FirstErr(); err != nil {
		return false, fmt.Errorf("gửi cảnh báo lên Redpanda: %w", err)
	}
	// Nếu đánh dấu thất bại sau ACK, rollback giữ dòng chờ để lần sau gửi cùng ID.
	if _, err := tx.ExecContext(ctx, `
		UPDATE iam_alert_outbox SET published_at = clock_timestamp() WHERE occurrence_id = $1
	`, event.OccurrenceID); err != nil {
		return false, fmt.Errorf("đánh dấu đã gửi cảnh báo: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit mốc đã gửi cảnh báo: %w", err)
	}
	return true, nil
}

// runAlertPublisher lấy cảnh báo đã commit từ db và gửi bằng producer. Sau
// lỗi ghi log bằng log của service rồi thử lại. Khi ctx bị huỷ thì trả về.
func runAlertPublisher(ctx context.Context, db *sql.DB, producer *kgo.Client, log *slog.Logger) {
	for ctx.Err() == nil {
		// Giới hạn thời gian giữ khoá khi broker hoặc DB chậm.
		attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
		sent, err := publishNextAlert(attempt, db, producer)
		cancel()
		if sent {
			continue
		}
		if err != nil && ctx.Err() == nil {
			log.ErrorContext(ctx, "chưa gửi xong cảnh báo", "err", err)
		}
		// Chờ khi hết việc hoặc có lỗi để tránh hỏi DB hay broker liên tục.
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
