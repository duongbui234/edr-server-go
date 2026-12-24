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
	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

const alertTopic = alertcontract.Topic // Topic được tạo trước ở Redpanda theo ADR 0005.

// accountLockAlert là khuôn JSON cũ (Phase 1) của topic alert. Chỉ còn dùng cho
// dòng outbox do bản cũ ghi và chưa gửi lúc nâng cấp (06.19 mục 3.2).
type accountLockAlert struct {
	OccurrenceID uuid.UUID `json:"occurrence_id"` // ID giữ nguyên qua mọi lần gửi lại.
	UserID       uuid.UUID `json:"user_id"`       // ID tài khoản bị khoá lấy từ DB.
	Username     string    `json:"username"`      // Tên đăng nhập của user_id, để người đọc cảnh báo không phải tra ID. Bên đọc bản cũ bỏ qua.
	Kind         string    `json:"kind"`          // Loại cảnh báo cố định trong schema IAM.
	OccurredAt   time.Time `json:"occurred_at"`   // Giờ server áp dụng lần khoá.
	LockedUntil  time.Time `json:"locked_until"`  // Hạn của chính lần khoá đó.
}

// enqueueAccountLock lưu một lần khoá của userID trong tx đang cập nhật tài
// khoản. now và until là giờ quyết định và hạn khoá từ Login. Tên đăng nhập
// được chép vào dòng outbox ngay lúc này, để cảnh báo khuôn chung mang tên mà
// không phải tra lại lúc gửi.
//
// Trả lỗi khi ghi hỏng hoặc userID không có trong bảng tài khoản. Bên gọi phải
// huỷ giao dịch để quyết định và cảnh báo luôn đi cùng nhau.
func enqueueAccountLock(ctx context.Context, tx *sql.Tx, userID uuid.UUID, now, until time.Time) error {
	// Ép kiểu từng tham số: trong danh sách SELECT, PostgreSQL không suy kiểu
	// tham số từ cột đích của INSERT.
	res, err := tx.ExecContext(ctx, `
		INSERT INTO iam_alert_outbox (occurrence_id, user_id, kind, occurred_at, locked_until, username)
		SELECT $1::uuid, u.id, $3::text, $4::timestamptz, $5::timestamptz, u.username
		FROM iam_users AS u WHERE u.id = $2::uuid
	`, uuid.New(), userID, alertcontract.KindAccountLocked, now, until)
	if err != nil {
		return err
	}
	// Khoá tài khoản mà không có dòng cảnh báo nào là mất cảnh báo trong im lặng.
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return errors.New("không thấy tài khoản để ghi cảnh báo khoá")
	}
	return nil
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
// skipped là ID các dòng không dựng được bản tin mà vòng gửi đã bỏ qua; phải khác
// nil, vì nil thành NULL trong SQL và "<> ALL(NULL)" không chọn dòng nào.
// Trả true sau khi đánh dấu đã gửi và commit, false nếu hết việc hoặc lỗi; dòng
// không dựng được bản tin thì lỗi là *alertcontract.UnsendableError.
func publishNextAlert(ctx context.Context, db *sql.DB, producer *kgo.Client, skipped []string) (bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("mở giao dịch gửi cảnh báo: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var (
		event    accountLockAlert
		username sql.NullString // NULL: dòng do bản cũ ghi, gửi theo khuôn cũ.
	)
	// Giữ khoá tới khi đánh dấu. Worker khác có thể lấy dòng tiếp theo trong lúc chờ broker.
	// Dòng khuôn cũ không lưu tên nên đọc lúc gửi: tên đăng nhập không đổi được và
	// không cấp lại cho tài khoản khác. Câu con không bị FOR UPDATE khoá, nên việc
	// gửi không chặn đăng nhập của tài khoản đó.
	err = tx.QueryRowContext(ctx, `
		SELECT o.occurrence_id, o.user_id, o.kind, o.occurred_at, o.locked_until, o.username,
			coalesce((SELECT u.username FROM iam_users AS u WHERE u.id = o.user_id), '')
		FROM iam_alert_outbox AS o WHERE o.published_at IS NULL AND o.occurrence_id <> ALL($1::uuid[])
		ORDER BY o.occurred_at, o.occurrence_id LIMIT 1 FOR UPDATE SKIP LOCKED
	`, skipped).Scan(&event.OccurrenceID, &event.UserID, &event.Kind, &event.OccurredAt, &event.LockedUntil, &username, &event.Username)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("lấy cảnh báo chờ gửi: %w", err)
	}
	event.OccurredAt, event.LockedUntil = event.OccurredAt.UTC(), event.LockedUntil.UTC()
	var record *kgo.Record
	if username.Valid {
		record, err = alertcontract.SystemAlert{
			Kind:         event.Kind,         // Chọn tên, mức độ và cách gộp của luật hệ thống.
			OccurrenceID: event.OccurrenceID, // Alert Management loại trùng theo ID này.
			OccurredAt:   event.OccurredAt,   // Giờ quyết định, giống nhau ở mọi lần gửi lại.
			UserID:       event.UserID,       // Thực thể gộp: các lần khoá của một tài khoản.
			Username:     username.String,    // Để SOC không phải tra UUID.
		}.Record()
	} else {
		record, err = legacyAccountLockRecord(event)
	}
	if err != nil {
		return false, err
	}
	if err := producer.ProduceSync(ctx, record).FirstErr(); err != nil {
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

// legacyAccountLockRecord dựng bản ghi khuôn Phase 1 cho dòng do bản cũ ghi:
// không header, key là ID lần phát sinh. Alert Management vẫn đọc khuôn này.
//
// Trả lỗi khi không mã hoá được JSON.
func legacyAccountLockRecord(event accountLockAlert) (*kgo.Record, error) {
	payload, err := json.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("mã hoá cảnh báo: %w", err)
	}
	return &kgo.Record{
		Topic: alertTopic,                          // Topic cảnh báo do vận hành tạo.
		Key:   []byte(event.OccurrenceID.String()), // Bản gửi lại mang cùng khoá Kafka và cùng ID trong JSON.
		Value: payload,                             // Chỉ các trường trong accountLockAlert.
	}, nil
}

// runAlertPublisher lấy cảnh báo đã commit từ db và gửi bằng producer. Sau
// lỗi ghi log bằng log của service rồi thử lại. Dòng không dựng được bản tin thì
// bỏ qua tới khi khởi động lại, giữ nguyên trong bảng, và cộng unsendable một
// lần. Khi ctx bị huỷ thì trả về.
func runAlertPublisher(ctx context.Context, db *sql.DB, producer *kgo.Client, log *slog.Logger, unsendable prometheus.Counter) {
	skipped := []string{} // ID các dòng đã bỏ qua; chỉ goroutine này dùng.
	for ctx.Err() == nil {
		// Giới hạn thời gian giữ khoá khi broker hoặc DB chậm.
		attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
		sent, err := publishNextAlert(attempt, db, producer, skipped)
		cancel()
		if sent {
			continue
		}
		var bad *alertcontract.UnsendableError
		if errors.As(err, &bad) {
			skipped = append(skipped, bad.OccurrenceID.String())
			unsendable.Inc()
			log.ErrorContext(ctx, "bỏ qua cảnh báo không dựng được bản tin tới khi khởi động lại", "err", err)
			continue // Dòng này không còn được chọn, nên đi tiếp ngay không quay tại chỗ.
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
