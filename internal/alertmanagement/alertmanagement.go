// Package alertmanagement là container Alert Management (04.3 mục 8.1, LLD
// 06.19): đọc topic alert, gộp các bản tin của cùng một cảnh báo vào một hồ sơ
// trong PostgreSQL, và giữ lại bản ghi hỏng để xử lý sau.
//
// Phần đọc danh sách, đổi trạng thái và xuất cảnh báo qua gRPC là bước 4 tới 7
// của LLD, chưa có ở đây.
package alertmanagement

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

const (
	// Name là tên dịch vụ trong log, metric và kiểm toán.
	Name = "alert-management"
	// DatabaseEnv là biến môi trường giữ chuỗi kết nối, dùng cho cả dịch vụ
	// (role runtime), lệnh migrate (role migration) và lệnh rejects (role runtime).
	DatabaseEnv = "EDR_ALERT_MANAGEMENT_DATABASE_URL"

	// minRetention là hạn lưu ngắn nhất được nhận. Bản ghi sống trên topic tối đa
	// khoảng 8 ngày. Hạn lưu ngắn hơn thì đọc lại topic sẽ dựng lại cảnh báo đã
	// xoá thành cảnh báo mới (06.19 mục 12).
	minRetention = 240 * time.Hour
	// purgeInterval là khoảng cách giữa hai lần xoá theo hạn.
	purgeInterval = time.Hour
)

// Config là cấu hình của Alert Management: phần chung cộng biến riêng. app.Run
// đọc struct này trước khi mở cổng nào.
type Config struct {
	config.Base
	// DatabaseURL: chuỗi kết nối tới edr_alert_management bằng role
	// alert_management_runtime. Bắt buộc.
	DatabaseURL string `env:"EDR_ALERT_MANAGEMENT_DATABASE_URL,required"`
	// KafkaBrokers: địa chỉ Redpanda, cách nhau bằng dấu phẩy. TLS và danh tính
	// đọc từ các biến EDR_KAFKA_* chung.
	KafkaBrokers []string `env:"EDR_ALERT_MANAGEMENT_KAFKA_BROKERS,required" envSeparator:","`
	// Retention: hạn lưu cảnh báo tính từ lần nhận bản tin gần nhất. Mặc định 365
	// ngày (04.3 mục 12.2), không được ngắn hơn minRetention.
	Retention time.Duration `env:"EDR_ALERT_MANAGEMENT_RETENTION" envDefault:"8760h"`
}

// Run là phần việc của dịch vụ, chạy trong khung app.Run: kiểm cấu hình → mở
// PostgreSQL → dựng vòng đọc topic → đăng ký số đo và kiểm tra sẵn sàng → chạy
// vòng đọc và việc xoá theo hạn tới khi có tín hiệu dừng.
//
// Tham số:
//   - ctx:       huỷ khi dịch vụ phải dừng.
//   - rt:        logger, health, registry metric do khung chạy cấp.
//   - cfg:       cấu hình đã đọc.
//   - kafkaOpts: TLS và danh tính SCRAM của tài khoản bus alert-management.
//
// Trả lỗi khi hạn lưu quá ngắn, không mở được PostgreSQL, hoặc cấu hình Kafka
// sai. Lỗi sau khi đã khởi động không làm dịch vụ thoát: vòng đọc tự thử lại.
func Run(ctx context.Context, rt *app.Runtime, cfg Config, kafkaOpts ...kgo.Opt) error {
	if cfg.Retention < minRetention {
		return fmt.Errorf("EDR_ALERT_MANAGEMENT_RETENTION phải từ %v trở lên, đang là %v", minRetention, cfg.Retention)
	}
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			rt.Log.Warn("đóng PostgreSQL", "err", err)
		}
	}()
	store := NewStore(db, audit.New(Name, rt.Log, rt.Metrics))
	consumer, err := NewConsumer(store, ConsumerOptions{
		Brokers: cfg.KafkaBrokers,    // Địa chỉ Redpanda.
		Topic:   alertcontract.Topic, // Topic chung của mọi bên gửi cảnh báo.
		Group:   Group,               // Tên cố định, khớp ACL.
		Kafka:   kafkaOpts,           // TLS và SCRAM.
		Now:     time.Now,            // Đồng hồ thật.
		Log:     rt.Log,              // Logger đã gắn tên dịch vụ.
		Metrics: rt.Metrics,          // Registry mà cổng /metrics xuất ra.
	})
	if err != nil {
		return err
	}
	if err := rt.Metrics.Register(newRejectsCollector(store, rt.Log)); err != nil {
		return fmt.Errorf("đăng ký số đo bản ghi hỏng: %w", err)
	}
	rt.Health.Add("postgres", db.PingContext)
	rt.Health.Add("alert-intake", consumer.Check) // Bắt cả lỗi mà ping không thấy, ví dụ thiếu quyền.
	rt.Health.MarkReady()
	rt.Log.Info("Alert Management sẵn sàng", "retention", cfg.Retention.String())

	// Hai việc nền cùng dừng khi ctx bị huỷ. Chờ cả hai xong rồi mới đóng pool ở
	// defer phía trên.
	var workers sync.WaitGroup
	workers.Go(func() { consumer.Run(ctx) })
	workers.Go(func() { runRetention(ctx, store, cfg.Retention, rt.Log) })
	workers.Wait()
	return nil
}

// runRetention xoá cảnh báo và bản ghi hỏng quá hạn: một lần lúc khởi động, sau
// đó mỗi purgeInterval, tới khi ctx bị huỷ. Lỗi chỉ được ghi log, vì lần sau xoá
// bù được.
//
// Tham số:
//   - store:     nơi xoá và ghi kiểm toán.
//   - retention: hạn lưu cảnh báo từ cấu hình.
//   - log:       logger của tiến trình.
func runRetention(ctx context.Context, store *Store, retention time.Duration, log *slog.Logger) {
	for {
		var total Purged
		for {
			purged, err := store.Purge(ctx, retention)
			if err != nil {
				if ctx.Err() == nil {
					log.ErrorContext(ctx, "xoá cảnh báo quá hạn", "err", err)
				}
				break
			}
			total.Alerts += purged.Alerts
			total.Rejects += purged.Rejects
			if !purged.more() {
				break
			}
		}
		if total.Alerts > 0 {
			log.InfoContext(ctx, "đã xoá cảnh báo quá hạn lưu", "alerts", total.Alerts)
		}
		if total.Rejects > 0 {
			// Không ai xử lý lại trong 30 ngày: các cảnh báo này đã mất hẳn.
			log.WarnContext(ctx, "đã xoá bản ghi hỏng quá 30 ngày chưa được xử lý lại", "rejects", total.Rejects)
		}
		if wait(ctx, purgeInterval) != nil {
			return
		}
	}
}
