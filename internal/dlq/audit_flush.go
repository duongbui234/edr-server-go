package dlq

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/auditcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// auditFlushTimeout là thời gian tối đa replay và rewind dành cho việc gửi hàng
// chờ kiểm toán sau khi đã làm xong việc của mình (06.23 mục 8.4).
const auditFlushTimeout = 10 * time.Second

// newAuditSender dựng vòng gửi bản sao kiểm toán của công cụ trên database db.
//
// Tham số:
//   - opts: broker, danh tính Kafka và log của lần chạy.
//   - db:   database kiểm toán bằng role dlq_runtime.
//
// Trả vòng gửi và hàm đóng producer của nó; lỗi khi cấu hình Kafka không hợp
// lệ (chưa nối broker ở bước này).
func newAuditSender(opts Options, db *sql.DB) (*audit.Sender, func(), error) {
	producer, err := newClient(opts.Brokers, append([]kgo.Opt{
		// Chỉ xoá dòng khỏi hàng chờ khi mọi bản sao đồng bộ đã ghi.
		kgo.RequiredAcks(kgo.AllISRAcks()),
		// Huỷ được yêu cầu đang chờ broker, để hạn gửi có tác dụng.
		kgo.AllowIdempotentProduceCancellation(),
	}, opts.KafkaOptions...)...)
	if err != nil {
		return nil, nil, err
	}
	// Registry riêng: công cụ dòng lệnh không mở cổng số đo.
	sender, err := audit.NewSender(db, producer, auditcontract.NewRecord, nil, opts.Log, prometheus.NewRegistry()) // Không chạy nền nên không báo mốc.
	if err != nil {
		producer.Close()
		return nil, nil, err
	}
	return sender, producer.Close, nil
}

// flushAfterCommand gửi hàng chờ ở cuối replay và rewind trong tối đa
// auditFlushTimeout, rồi in "audit_pending=N" khi còn dòng chưa gửi. Gửi lỗi
// chỉ ghi cảnh báo: việc vận hành đã xong và bằng chứng vẫn nằm trong
// database, nên lệnh không thất bại vì nó.
//
// Tham số:
//   - ctx:  context của lệnh; người vận hành đã huỷ thì không gửi nữa.
//   - opts: broker, danh tính Kafka và log.
//   - db:   database kiểm toán đang mở của lệnh.
//   - out:  stdout của lệnh.
//
// Trả lỗi chỉ khi không in được.
func flushAfterCommand(ctx context.Context, opts Options, db *sql.DB, out io.Writer) error {
	sender, closeProducer, err := newAuditSender(opts, db)
	if err != nil {
		opts.Log.WarnContext(ctx, "chưa gửi được bản sao kiểm toán; chạy audit-flush sau", "err", err)
		return nil
	}
	defer closeProducer()
	sendCtx, cancel := context.WithTimeout(ctx, auditFlushTimeout)
	defer cancel()
	pending, err := sender.Flush(sendCtx)
	if err != nil {
		opts.Log.WarnContext(ctx, "chưa gửi hết bản sao kiểm toán; chạy audit-flush sau", "err", err)
	}
	if pending <= 0 { // Hết hàng chờ, hoặc không đếm được và đã cảnh báo ở trên.
		return nil
	}
	_, err = fmt.Fprintf(out, "audit_pending=%d\n", pending)
	return err
}

// auditFlushCommand: "audit-flush" chỉ gửi hàng chờ kiểm toán, không đụng DLQ.
// Dùng sau nâng cấp để gửi bản ghi cũ mà migration vừa chép vào hàng, và sau
// một lần replay hay rewind còn in audit_pending. Gửi tới khi hết hàng hoặc
// gặp lô lỗi đầu tiên; in "audit-flush pending=N".
//
// Tham số:
//   - ctx:    huỷ khi nhận tín hiệu dừng.
//   - opts:   broker, danh tính Kafka, database kiểm toán (bắt buộc), log.
//   - args:   cờ sau "audit-flush"; lệnh không nhận cờ nào.
//   - stdout: nơi in kết quả.
//
// Trả lỗi khi thiếu cấu hình, không mở hay không đọc được database. Gửi lỗi
// chỉ cảnh báo và trả nil, để make lab-up không dừng khi Redpanda chậm.
func auditFlushCommand(ctx context.Context, opts Options, args []string, stdout io.Writer) error {
	if len(args) != 0 {
		return errors.New(usage)
	}
	if len(opts.Brokers) == 0 {
		return fmt.Errorf("thiếu biến môi trường %s", EnvBrokers)
	}
	if opts.DatabaseURL == "" {
		return fmt.Errorf("thiếu biến môi trường %s", EnvDatabaseURL)
	}
	db, err := postgres.Open(ctx, opts.DatabaseURL)
	if err != nil {
		return fmt.Errorf("mở database kiểm toán: %w", err)
	}
	defer func() { _ = db.Close() }()
	sender, closeProducer, err := newAuditSender(opts, db)
	if err != nil {
		return err
	}
	defer closeProducer()
	pending, err := sender.Flush(ctx)
	if pending < 0 {
		return err // Không đọc được hàng chờ: database sai lược đồ hay thiếu quyền.
	}
	if err != nil {
		opts.Log.WarnContext(ctx, "chưa gửi hết bản sao kiểm toán", "err", err)
	}
	_, err = fmt.Fprintf(stdout, "audit-flush pending=%d\n", pending)
	return err
}
