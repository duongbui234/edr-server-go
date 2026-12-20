package agentsim_test

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
)

// Lệnh kt05 dừng phần gửi sau 2 phút khi không cấu hình (ticket 04 Phase 2):
// đủ cho các bước đầu của lịch Q34 khi lab vừa khởi động, mà smoke không
// treo khi Gateway hỏng hẳn.
func TestDeliverTimeoutDefaultsToTwoMinutes(t *testing.T) {
	setRequiredSimEnv(t)
	unsetEnv(t, "EDR_AGENT_SIM_DELIVER_TIMEOUT")
	var cfg agentsim.CLIConfig
	if err := config.Load(&cfg); err != nil {
		t.Fatalf("đọc cấu hình mặc định: %v", err)
	}
	if cfg.DeliverTimeout != 2*time.Minute {
		t.Fatalf("hạn gửi mặc định = %s, cần 2m", cfg.DeliverTimeout)
	}
}

// Hạn gửi 0 hay âm là cấu hình sai: Main báo lỗi trước khi mở tệp trạng thái
// hay kết nối, thay vì chạy không giới hạn hoặc hết hạn ngay.
func TestMainRejectsNonPositiveDeliverTimeout(t *testing.T) {
	for _, value := range []string{"0s", "-1s"} {
		t.Run(value, func(t *testing.T) {
			setRequiredSimEnv(t)
			t.Setenv("EDR_AGENT_SIM_DELIVER_TIMEOUT", value)
			err := agentsim.Main(t.Context(), []string{"kt05"}, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), "EDR_AGENT_SIM_DELIVER_TIMEOUT") || !strings.Contains(err.Error(), "phải dương") {
				t.Fatalf("Main với hạn gửi %s trả %v, cần lỗi cấu hình", value, err)
			}
		})
	}
}

// Trần hàng đợi mặc định 64 MiB mỗi Agent (06.1 "Hàng đợi simulator").
func TestQueueLimitDefaultsTo64MiB(t *testing.T) {
	setRequiredSimEnv(t)
	unsetEnv(t, "EDR_AGENT_SIM_QUEUE_LIMIT_BYTES")
	var cfg agentsim.CLIConfig
	if err := config.Load(&cfg); err != nil {
		t.Fatalf("đọc cấu hình mặc định: %v", err)
	}
	if cfg.QueueLimitBytes != 64<<20 {
		t.Fatalf("trần hàng đợi mặc định = %d byte, cần 64 MiB", cfg.QueueLimitBytes)
	}
}

// Trần 0 hay âm là cấu hình sai: Main báo lỗi trước khi mở tệp trạng thái
// hay kết nối, thay vì hiểu là "không giới hạn".
func TestMainRejectsNonPositiveQueueLimit(t *testing.T) {
	for _, value := range []string{"0", "-1"} {
		t.Run(value, func(t *testing.T) {
			setRequiredSimEnv(t)
			t.Setenv("EDR_AGENT_SIM_QUEUE_LIMIT_BYTES", value)
			err := agentsim.Main(t.Context(), []string{"queue-full"}, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), "EDR_AGENT_SIM_QUEUE_LIMIT_BYTES") || !strings.Contains(err.Error(), "phải dương") {
				t.Fatalf("Main với trần %s trả %v, cần lỗi cấu hình", value, err)
			}
		})
	}
}

// setRequiredSimEnv đặt các biến bắt buộc của CLIConfig. Đường dẫn trỏ vào
// thư mục tạm không có tệp: test nào đi quá bước kiểm cấu hình sẽ lỗi ở bước
// đọc CA, không chạm tệp thật.
//
// Tham số:
//   - t: test đang chạy; biến môi trường khôi phục khi test xong.
func setRequiredSimEnv(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("EDR_AGENT_SIM_GATEWAY_ADDR", "agent-gateway:8443")
	t.Setenv("EDR_AGENT_SIM_CA_FILE", dir+"/ca.pem")
	t.Setenv("EDR_AGENT_SIM_STATE_FILE", dir+"/agent.db")
}

// unsetEnv bỏ biến name khỏi môi trường dù máy dev có đặt sẵn, để kiểm giá
// trị mặc định; t.Setenv trước đó ghi nhớ giá trị cũ để khôi phục.
func unsetEnv(t *testing.T, name string) {
	t.Helper()
	t.Setenv(name, "")
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
}

// Lệnh kt05-plan xếp tới số EDR_AGENT_SIM_PLAN_UNTIL; 0 hay âm là cấu hình
// sai: Main báo lỗi trước khi mở tệp trạng thái hay kết nối (ticket 14).
func TestMainRejectsNonPositivePlanUntil(t *testing.T) {
	for _, value := range []string{"0", "-1"} {
		t.Run(value, func(t *testing.T) {
			setRequiredSimEnv(t)
			t.Setenv("EDR_AGENT_SIM_PLAN_UNTIL", value)
			err := agentsim.Main(t.Context(), []string{"kt05-plan"}, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), "EDR_AGENT_SIM_PLAN_UNTIL") || !strings.Contains(err.Error(), "phải dương") {
				t.Fatalf("Main với số cuối %s trả %v, cần lỗi cấu hình", value, err)
			}
		})
	}
}
