package agentgateway

import (
	"os"
	"testing"
	"time"

	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
)

// TestPresenceIntervalsDefaultToSixtySeconds kiểm ticket 20 mục 2: khi
// không cấu hình, heartbeat báo trong HelloResult là 60 giây, và nhịp chụp
// bản gộp lên agent.status mà Run truyền cho StatusPublisher.Run cũng là 60
// giây (hằng agentpresencecontract.Interval, không có biến môi trường).
func TestPresenceIntervalsDefaultToSixtySeconds(t *testing.T) {
	if agentpresencecontract.Interval != 60*time.Second {
		t.Fatalf("nhịp bản gộp agent.status = %s, cần 60s", agentpresencecontract.Interval)
	}
	cfg := loadDefaultConfig(t, "EDR_AGENT_GATEWAY_HEARTBEAT_INTERVAL")
	// Nhịp bản gộp đã được kiểm bằng 60 giây ở đầu bài, nên so một lần đủ
	// cho cả hai điều kiện: heartbeat 60 giây và bằng nhịp bản gộp.
	if cfg.HeartbeatInterval != agentpresencecontract.Interval {
		t.Fatalf("heartbeat mặc định = %s, cần 60s và bằng nhịp bản gộp", cfg.HeartbeatInterval)
	}
	// HelloResult ghi chu kỳ theo giây đúng như Connect tính từ cấu hình.
	if seconds := cfg.HeartbeatInterval / time.Second; seconds != 60 {
		t.Fatalf("HelloResult.heartbeat_interval_seconds = %d, cần 60", seconds)
	}
}

// Mỗi Gateway xử lý đồng thời tối đa 64 lô khi không cấu hình (kế hoạch
// Q22; 06.1 "Hàng đợi simulator").
func TestMaxConcurrentBatchesDefaultsToSixtyFour(t *testing.T) {
	cfg := loadDefaultConfig(t, "EDR_AGENT_GATEWAY_MAX_CONCURRENT_BATCHES")
	if cfg.MaxConcurrentBatches != 64 {
		t.Fatalf("số lô đồng thời mặc định = %d, cần 64", cfg.MaxConcurrentBatches)
	}
	if defaultMaxConcurrentBatches != cfg.MaxConcurrentBatches {
		t.Fatalf("mặc định khi dựng server trực tiếp = %d, khác cấu hình %d", defaultMaxConcurrentBatches, cfg.MaxConcurrentBatches)
	}
}

// loadDefaultConfig đọc Config chỉ với các biến bắt buộc, để kiểm giá trị
// mặc định của các biến còn lại.
//
// Tham số:
//   - t:     test đang chạy; biến môi trường khôi phục khi test xong.
//   - unset: các biến đang kiểm mặc định, bỏ khỏi môi trường dù máy dev có
//     đặt sẵn.
//
// Trả cấu hình đã đọc; test dừng khi đọc lỗi.
func loadDefaultConfig(t *testing.T, unset ...string) Config {
	t.Helper()
	// Các biến bắt buộc chỉ cần có giá trị để config.Load đọc được phần
	// mặc định; bài thử không mở tệp hay kết nối nào.
	for _, name := range []string{
		"EDR_AGENT_GATEWAY_TLS_CERT_FILE",
		"EDR_AGENT_GATEWAY_TLS_KEY_FILE",
		"EDR_AGENT_GATEWAY_CLIENT_CA_FILE",
		"EDR_AGENT_GATEWAY_INTERNAL_TLS_CA_FILE",
		"EDR_AGENT_GATEWAY_INTERNAL_TLS_CERT_FILE",
		"EDR_AGENT_GATEWAY_INTERNAL_TLS_KEY_FILE",
		"EDR_AGENT_GATEWAY_AGENT_MANAGEMENT_ADDR",
		"EDR_AGENT_GATEWAY_KAFKA_BROKERS",
		"EDR_AGENT_GATEWAY_PACKAGE_DIR",
	} {
		t.Setenv(name, "test")
	}
	for _, name := range unset {
		// t.Setenv ghi nhớ giá trị cũ để khôi phục; Unsetenv bảo đảm máy dev
		// có đặt sẵn biến này cũng không che giá trị mặc định đang kiểm.
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	var cfg Config
	if err := config.Load(&cfg); err != nil {
		t.Fatalf("đọc cấu hình mặc định: %v", err)
	}
	return cfg
}
