package dlq

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/sinkcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// ServiceName là tên thành phần ghi vào cột service của kiểm toán và là
// client ID Kafka của công cụ, để broker và bằng chứng cùng chỉ ra edr-dlq.
const ServiceName = "edr-dlq"

// Tên biến môi trường lệnh main đọc (OptionsFromEnv). Compose đặt chúng cho
// service dlq (profile tools) và job dlq-migrate.
const (
	// EnvBrokers: danh sách broker Kafka "host:port", cách nhau bằng dấu phẩy.
	EnvBrokers = "EDR_DLQ_KAFKA_BROKERS"
	// EnvDatabaseURL: chuỗi kết nối database kiểm toán edr_dlq. Lệnh phát lại
	// dùng role dlq_runtime (chỉ thêm kiểm toán); lệnh migrate dùng role
	// dlq_migration (ADR 0009).
	EnvDatabaseURL = "EDR_DLQ_DATABASE_URL"
)

// Options là cấu hình một lần chạy lệnh của công cụ DLQ. Lệnh main dựng từ
// môi trường bằng OptionsFromEnv; test tích hợp dựng trực tiếp.
type Options struct {
	// Brokers: broker Kafka để đọc DLQ và ghi bản ghi phát lại. Thiếu thì
	// mọi lệnh trừ migrate báo lỗi.
	Brokers []string
	// KafkaOptions mang TLS và danh tính của thao tác do lệnh main nạp.
	KafkaOptions []kgo.Opt
	// DatabaseURL: database kiểm toán. Chỉ lệnh phát lại thật và migrate
	// cần; chạy thử, thống kê và xem không mở database.
	DatabaseURL string
	// Actor: người thực hiện ghi vào kiểm toán (actor_id), ví dụ "cli:1000".
	Actor string
	// Log: log vận hành ra stderr. Chỉ chứa toạ độ, mã lỗi và request_id,
	// không bao giờ chứa nội dung bản ghi.
	Log *slog.Logger
}

// OptionsFromEnv đọc cấu hình từ biến môi trường EnvBrokers, EnvDatabaseURL.
// Người thực hiện là "cli:<UID hiệu dụng>" do hệ điều hành xác định, cùng
// quy ước với lệnh quản trị của Agent Management. Lệnh main nạp danh tính Kafka.
//
// Trả Options; không lỗi: biến thiếu được báo ở lệnh cần nó, với đúng tên biến.
func OptionsFromEnv() Options {
	var brokers []string
	for broker := range strings.SplitSeq(os.Getenv(EnvBrokers), ",") {
		if broker = strings.TrimSpace(broker); broker != "" {
			brokers = append(brokers, broker)
		}
	}
	return Options{
		Brokers:     brokers,
		DatabaseURL: os.Getenv(EnvDatabaseURL),
		Actor:       "cli:" + strconv.Itoa(os.Geteuid()),
		Log:         slog.Default(),
	}
}

// usage là cách dùng in khi lệnh sai.
const usage = `dùng:
  edr-dlq migrate
  edr-dlq stats   [--topic events.raw.dlq]
  edr-dlq show    [--topic events.raw.dlq] --partition P --offset O
  edr-dlq show    [--topic events.raw.dlq] --source <topic>:<partition>:<offset>
  edr-dlq replay  [--topic events.raw.dlq] --partition P --from O1 --to O2 [--error-code MÃ] [--dry-run]
  edr-dlq rewind  --group GROUP --source <topic>:<partition>:<offset> [--dry-run]
  edr-dlq audit-flush
--topic: events.raw.dlq (mặc định), agent.scan.dlq; events.norm.dlq chỉ stats và show`

// Command chạy một lệnh con của công cụ DLQ (ticket 07):
//
//	migrate  nâng schema database kiểm toán (role migration).
//	stats    thống kê bản ghi DLQ theo topic nguồn và mã lỗi.
//	show     xem một bản ghi theo toạ độ DLQ, hoặc mọi bản ghi của một toạ độ nguồn.
//	replay   phát lại phạm vi offset đã chọn của một partition; --dry-run chỉ
//	         in kế hoạch, không ghi bus và không ghi kiểm toán.
//	rewind   lùi mốc của một partition thuộc group xử lý sự kiện đã dừng.
//	audit-flush  gửi hàng chờ bản sao kiểm toán lên topic audit (06.23 mục 8.4).
//
// Tham số:
//   - ctx:    huỷ khi nhận tín hiệu dừng.
//   - opts:   broker, database kiểm toán, người thực hiện, log.
//   - args:   os.Args[1:], ví dụ ["replay", "--partition", "0", "--from", "5", "--to", "9"].
//   - stdout: nơi in kết quả cho người vận hành; định dạng "khoá=giá trị" để
//     script đọc được. Log và lỗi không đi vào đây.
//
// Trả lỗi khi lệnh hay cờ sai, thiếu cấu hình, broker hay database lỗi,
// hoặc phát lại không trọn (xem replayCommand).
func Command(ctx context.Context, opts Options, args []string, stdout io.Writer) error {
	if opts.Log == nil {
		opts.Log = slog.Default()
	}
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "migrate":
		if len(args) != 1 {
			return errors.New(usage)
		}
		if opts.DatabaseURL == "" {
			return fmt.Errorf("thiếu biến môi trường %s", EnvDatabaseURL)
		}
		db, err := postgres.Open(ctx, opts.DatabaseURL)
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		return Migrate(ctx, db)
	case "stats":
		return statsCommand(ctx, opts, args[1:], stdout)
	case "show":
		return showCommand(ctx, opts, args[1:], stdout)
	case "replay":
		return replayCommand(ctx, opts, args[1:], stdout)
	case "rewind":
		return rewindCommand(ctx, opts, args[1:], stdout)
	case "audit-flush":
		return auditFlushCommand(ctx, opts, args[1:], stdout)
	default:
		return fmt.Errorf("không có lệnh con %q\n%s", args[0], usage)
	}
}

// newFlags tạo bộ cờ cho một lệnh con, có sẵn cờ --topic chọn topic DLQ.
//
// Tham số:
//   - name: tên lệnh con, in trong lỗi cờ.
//
// Trả bộ cờ (lỗi cờ trả về thay vì thoát tiến trình) và con trỏ giá trị --topic.
func newFlags(name string) (*flag.FlagSet, *string) {
	fl := flag.NewFlagSet(name, flag.ContinueOnError)
	// Không in cách dùng ra stderr của tiến trình test; lỗi cờ đi theo giá trị trả về.
	fl.SetOutput(io.Discard)
	topic := fl.String("topic", normcontract.DLQTopic, "topic DLQ cần đọc")
	return fl, topic
}

// readOnlyTopics là topic DLQ công cụ thống kê và xem được nhưng chưa có đích
// phát lại đã chốt. events.norm.dlq giữ bản ghi Event sink tách ra vì sai so
// với lược đồ kho (06.4 mục 1, ticket 08); đích phát lại của nó là việc mở 12
// của 06.4 (quyết định điều phối 20/12/2026: làm stats và show, replay từ
// chối rõ ràng).
var readOnlyTopics = []string{sinkcontract.DLQTopic}

// checkTopic đòi topic là một topic DLQ công cụ đọc được (có đích phát lại
// được cấp hoặc thuộc readOnlyTopics) và broker đã cấu hình. Dùng cho stats
// và show; replay dùng checkReplayTopic.
//
// Tham số:
//   - opts:  cấu hình của lần chạy.
//   - topic: giá trị cờ --topic.
//
// Trả lỗi khi thiếu broker hoặc topic không phải DLQ đã biết.
func checkTopic(opts Options, topic string) error {
	if len(opts.Brokers) == 0 {
		return fmt.Errorf("thiếu biến môi trường %s", EnvBrokers)
	}
	_, replayable := replayDestinations[topic]
	if !replayable && !slices.Contains(readOnlyTopics, topic) {
		known := slices.Clone(readOnlyTopics)
		for name := range replayDestinations {
			known = append(known, name)
		}
		slices.Sort(known)
		return fmt.Errorf("--topic %q không phải topic DLQ công cụ đọc được (%s)", topic, strings.Join(known, ", "))
	}
	return nil
}

// checkReplayTopic như checkTopic, thêm điều kiện topic có đích phát lại được
// cấp. Topic chỉ đọc bị từ chối trước khi mở client hay database, với lý do
// rõ ràng thay vì lỗi từng bản ghi.
//
// Tham số:
//   - opts:  cấu hình của lần chạy.
//   - topic: giá trị cờ --topic.
//
// Trả lỗi của checkTopic, hoặc lỗi nêu topic chưa có đích phát lại.
func checkReplayTopic(opts Options, topic string) error {
	if err := checkTopic(opts, topic); err != nil {
		return err
	}
	if _, ok := replayDestinations[topic]; !ok {
		return fmt.Errorf("--topic %q chưa có đích phát lại đã chốt (06.4 việc mở 12); chỉ dùng stats và show", topic)
	}
	return nil
}
