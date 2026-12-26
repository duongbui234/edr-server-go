package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
	"github.com/duongbui234/edr-server-go/internal/platform/storetls"
)

// Biến môi trường của hai lệnh receive-hold (06.1 Q50; 06.4 "Đối soát
// (ticket 13)"). Danh tính Kafka chỉ đọc "restore" đi qua EDR_KAFKA_USER,
// EDR_KAFKA_PASSWORD và EDR_KAFKA_CA_FILE như mọi tiến trình Go dùng
// storetls.KafkaOptionsFromEnv.
const (
	// EnvRestoreKafkaBrokers: danh sách broker cách nhau bởi dấu phẩy.
	EnvRestoreKafkaBrokers = "EDR_AGENT_MANAGEMENT_RESTORE_KAFKA_BROKERS"
	// EnvRestoreClickHouseURL: địa chỉ HTTPS của kho, ví dụ https://clickhouse:8443.
	EnvRestoreClickHouseURL = "EDR_AGENT_MANAGEMENT_RESTORE_CLICKHOUSE_URL"
	// EnvRestoreClickHouseCAFile: CA công khai của kho (/etc/edr/store-tls/ca.crt).
	EnvRestoreClickHouseCAFile = "EDR_AGENT_MANAGEMENT_RESTORE_CLICKHOUSE_CA_FILE"
	// EnvRestoreClickHousePassword: mật khẩu danh tính chỉ đọc edr_restore.
	EnvRestoreClickHousePassword = "EDR_CLICKHOUSE_RESTORE_PASSWORD" // #nosec G101 -- tên biến môi trường, không phải mật khẩu.
)

// receiveHoldUsage là cách dùng in khi lệnh sai.
const receiveHoldUsage = "dùng: edr-agent-management receive-hold restore | receive-hold reconcile [--agent UUID, lặp được]"

// runtimeRole là role PostgreSQL của tiến trình Agent Management đang phục vụ
// (ADR 0009); lệnh lập phạm vi từ chối chạy khi role này còn phiên.
const runtimeRole = "agent_management_runtime"

// receiveHoldCommand chạy "receive-hold restore" hoặc "receive-hold
// reconcile" bằng role agent_management_restore (DSN ở
// EDR_AGENT_MANAGEMENT_DATABASE_URL của job bảo trì).
//
//	restore    lập phạm vi chặn sau khi restore PostgreSQL, khi Agent
//	           Gateway, Agent Management, Event Search và Detection engine còn
//	           dừng (06.1 Q50 bước 1). Từ chối khi Agent Management còn phiên PostgreSQL.
//	reconcile  đối soát và thu hẹp phạm vi (bước 4–5); chạy được khi dịch vụ
//	           đang phục vụ. --agent (lặp được) giới hạn vào các Agent đó.
//
// Tham số:
//   - ctx:    huỷ khi nhận tín hiệu dừng.
//   - args:   phần sau "receive-hold" trên dòng lệnh.
//   - stdout: nơi in một dòng kết quả dạng khoá=giá trị cho người vận hành.
//
// Trả lỗi khi lệnh, cờ hay biến môi trường sai; khi dịch vụ còn chạy
// (restore); khi một kho không đọc được; hoặc khi giao dịch lỗi.
func receiveHoldCommand(ctx context.Context, args []string, stdout io.Writer) error {
	if len(args) < 1 || (args[0] != "restore" && args[0] != "reconcile") {
		return errors.New(receiveHoldUsage)
	}
	fl := flag.NewFlagSet("receive-hold "+args[0], flag.ContinueOnError)
	var agents []uuid.UUID
	if args[0] == "reconcile" {
		fl.Func("agent", "chỉ đối soát Agent này (lặp được)", func(value string) error {
			agent, err := uuid.Parse(value)
			if err != nil || agent == uuid.Nil {
				return errors.New("--agent phải là UUID của Agent")
			}
			agents = append(agents, agent)
			return nil
		})
	}
	if err := fl.Parse(args[1:]); err != nil {
		return err
	}
	if fl.NArg() != 0 {
		return errors.New(receiveHoldUsage)
	}
	db, err := postgres.OpenFromEnv(ctx, "EDR_AGENT_MANAGEMENT_DATABASE_URL")
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if args[0] == "restore" {
		// Kiểm trước khi đọc kho: lập phạm vi khi dịch vụ đang nhận thì lô
		// mới có thể giữ chỗ giữa lúc đọc kho và lúc ghi khoảng.
		if err := refuseWhileServing(ctx, db); err != nil {
			return err
		}
	}
	opts, closeIdle, err := recoveryOptionsFromEnv()
	if err != nil {
		return err
	}
	defer closeIdle()
	opts.Agents = agents
	if args[0] == "restore" {
		result, err := RestoreReceiveHolds(ctx, db, opts)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "receive-hold restore agents=%d holds=%d absent=%d unreadable=%d unattributed=%d undetermined_epochs=%d retired_epochs=%d\n",
			result.Agents, result.Holds, result.Absent, result.Unreadable, result.Unattributed, result.UndeterminedEpochs, result.RetiredEpochs)
		return err
	}
	result, err := ReconcileReceiveHolds(ctx, db, opts)
	// In cả khi có Agent lỗi, để người vận hành thấy phần đã gỡ và phần còn giữ.
	if _, printErr := fmt.Fprintf(stdout, "receive-hold reconcile agents=%d released=%d pending=%d kept=%d failed=%d\n",
		result.Agents, result.Released, result.Pending, result.Kept, result.Failed); printErr != nil && err == nil {
		err = printErr
	}
	return err
}

// refuseWhileServing trả lỗi khi role runtime của Agent Management còn phiên
// trong database này: Agent Management chưa dừng nên chưa được lập phạm vi
// (06.1 Q50 bước 1). pg_stat_activity cho mọi role thấy tên role và database
// của các phiên khác, không cần quyền đọc truy vấn của họ.
//
// Tham số:
//   - ctx: hạn của lệnh CLI.
//   - db:  pool vào database của Agent Management, đăng nhập bằng
//     agent_management_restore, hoặc bằng chính role runtime khi pool chỉ có
//     một kết nối: kết nối đang hỏi không được đếm.
//
// Trả nil khi không còn phiên runtime; lỗi nêu số phiên còn mở khi Agent
// Management (hay dịch vụ khác dùng role runtime) chưa dừng; lỗi khi đọc
// pg_stat_activity lỗi.
func refuseWhileServing(ctx context.Context, db *sql.DB) error {
	var sessions int
	if err := db.QueryRowContext(ctx, `
		SELECT count(*) FROM pg_stat_activity WHERE usename = $1 AND datname = current_database() AND pid <> pg_backend_pid()`,
		runtimeRole).Scan(&sessions); err != nil {
		return fmt.Errorf("kiểm Agent Management đã dừng: %w", err)
	}
	if sessions > 0 {
		return fmt.Errorf("còn %d phiên PostgreSQL của %s: dừng Agent Gateway, Agent Management, Event Search và Detection engine rồi chạy lại", sessions, runtimeRole)
	}
	return nil
}

// recoveryOptionsFromEnv dựng cấu hình kho của job bảo trì từ biến môi
// trường: broker và danh tính Kafka chỉ đọc, ClickHouse qua HTTPS với CA của
// kho và mật khẩu edr_restore, actor là UID hiệu dụng của tiến trình.
//
// Trả cấu hình, hàm đóng kết nối HTTP còn mở và lỗi khi thiếu biến, URL không
// phải https hoặc CA không đọc được. Lỗi không chứa mật khẩu.
func recoveryOptionsFromEnv() (RecoveryOptions, func(), error) {
	var brokers []string
	for broker := range strings.SplitSeq(os.Getenv(EnvRestoreKafkaBrokers), ",") {
		if broker = strings.TrimSpace(broker); broker != "" {
			brokers = append(brokers, broker)
		}
	}
	if len(brokers) == 0 {
		return RecoveryOptions{}, nil, fmt.Errorf("thiếu %s", EnvRestoreKafkaBrokers)
	}
	kafkaOpts, err := storetls.KafkaOptionsFromEnv()
	if err != nil {
		return RecoveryOptions{}, nil, err
	}
	store, err := url.Parse(os.Getenv(EnvRestoreClickHouseURL))
	if err != nil || store.Scheme != "https" || store.Host == "" {
		// Mật khẩu edr_restore chỉ đi qua kênh đã xác minh kho.
		return RecoveryOptions{}, nil, fmt.Errorf("%s phải là địa chỉ https", EnvRestoreClickHouseURL)
	}
	password := os.Getenv(EnvRestoreClickHousePassword)
	if password == "" {
		return RecoveryOptions{}, nil, fmt.Errorf("thiếu %s", EnvRestoreClickHousePassword)
	}
	tlsConfig, err := storetls.ClientConfig(os.Getenv(EnvRestoreClickHouseCAFile))
	if err != nil {
		return RecoveryOptions{}, nil, err
	}
	// Kết nối thẳng tới kho đã xác minh, không qua proxy của môi trường.
	transport := &http.Transport{TLSClientConfig: tlsConfig}
	return RecoveryOptions{
		KafkaBrokers:       brokers,                            // Broker có topic nguồn và DLQ.
		KafkaOptions:       kafkaOpts,                          // TLS và SCRAM của danh tính restore.
		ClickHouseURL:      store.String(),                     // Kho sự kiện qua HTTPS.
		ClickHousePassword: password,                           // Danh tính edr_restore.
		HTTPClient:         &http.Client{Transport: transport}, // Hạn từng truy vấn đặt trong clickhouseRows.
		Actor:              cliActorID(),                       // Người vận hành theo UID của hệ điều hành.
		Log:                slog.Default(),                     // Log ra stderr của job.
	}, transport.CloseIdleConnections, nil
}
