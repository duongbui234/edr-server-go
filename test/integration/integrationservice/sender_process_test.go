package integrationservice_test

// Tiến trình gửi riêng cho những ca phải giết Integration Service giữa chừng. Tệp test tự
// chạy lại chính nó với biến senderEnv; bản đó chỉ chạy luồng gửi, không chạy test nào.

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// senderEnv mang cấu hình của tiến trình gửi, dạng JSON của senderProcess.
const senderEnv = "EDR_TEST_SIEM_SENDER"

// senderProcess là những gì tiến trình gửi cần từ test cha.
type senderProcess struct {
	DSN    string // Database của test, bằng role runtime.
	KeyDir string // Thư mục khoá, để mở khoá phía EDR.
	Broker string // Địa chỉ Redpanda của test.
	Topic  string // Topic alert của test.
	Group  string // Group chỉ để xem độ trễ.
	// ClockOffset cộng vào giờ thật của tiến trình gửi, cho các mốc dài như 15 phút.
	ClockOffset time.Duration
}

// runSender chạy luồng gửi cho tới khi bị giết. Trả mã thoát 1 khi không khởi động được.
func runSender(config string) int {
	var c senderProcess
	if err := json.Unmarshal([]byte(config), &c); err != nil {
		fmt.Fprintln(os.Stderr, "đọc cấu hình tiến trình gửi:", err)
		return 1
	}
	db, err := postgres.Open(context.Background(), c.DSN)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mở database của tiến trình gửi:", err)
		return 1
	}
	defer func() { _ = db.Close() }()
	loop, err := siem.NewLoop(integrationservice.NewSendStore(db, c.KeyDir), siem.LoopOptions{
		Brokers:  []kgo.Opt{kgo.SeedBrokers(c.Broker)}, // Redpanda của test, không TLS.
		Topic:    c.Topic,                              // Topic riêng của test.
		Group:    c.Group,                              // Group riêng của test.
		Hostname: "edr-server",                         // Giá trị mặc định khi chạy thật.
		Dialer:   outbound.NewDialer(allowLoopback{}),  // Cho nối tới bộ nhận trên loopback.
		Now:      func() time.Time { return time.Now().Add(c.ClockOffset) },
		Log:      slog.New(slog.NewTextHandler(os.Stderr, nil)), // Vào đầu ra của test cha.
		Metrics:  prometheus.NewRegistry(),                      // Không ai đọc.
		Reload:   100 * time.Millisecond,                        // Test cha không báo được, nên đọc lại nhanh.
		RetryMin: 20 * time.Millisecond,                         // Nối lại nhanh.
		RetryMax: 100 * time.Millisecond,                        // Nối lại nhanh.
		// Vòng theo dõi chạy dày để ca giết tiến trình không chờ.
		MonitorEvery: 50 * time.Millisecond,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "dựng luồng gửi:", err)
		return 1
	}
	loop.Run(context.Background())
	return 0
}
