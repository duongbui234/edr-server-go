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

// Lệnh tải (ticket 19 Phase 2) không dùng tệp trạng thái đơn của các lệnh
// khác: mỗi Agent một tệp trong EDR_AGENT_SIM_LOAD_DIR. Thiếu
// EDR_AGENT_SIM_STATE_FILE vẫn tới bước kiểm cấu hình tải, và số Agent không
// dương bị từ chối trước khi đọc CA hay kết nối.
func TestMainLoadChecksConfigWithoutStateFile(t *testing.T) {
	for _, cmd := range []string{"load-enroll", "load"} {
		t.Run(cmd, func(t *testing.T) {
			setRequiredSimEnv(t)
			unsetEnv(t, "EDR_AGENT_SIM_STATE_FILE")
			t.Setenv("EDR_AGENT_SIM_LOAD_DIR", t.TempDir())
			t.Setenv("EDR_AGENT_SIM_LOAD_AGENTS", "0")
			err := agentsim.Main(t.Context(), []string{cmd}, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), "EDR_AGENT_SIM_LOAD_AGENTS") {
				t.Fatalf("Main %s với 0 Agent trả %v, cần lỗi cấu hình", cmd, err)
			}
		})
	}
}

// Lệnh tải mặc định theo kế hoạch "Thử tải Phase 2B": 100 Agent, 2 sự
// kiện/giây mỗi Agent, gom tối đa một giây, 15 phút; hạn chờ trả lời 30 giây
// để nhận ra mạng đứt mà TCP không báo.
func TestLoadDefaultsFollowThePlan(t *testing.T) {
	setRequiredSimEnv(t)
	for _, name := range []string{"EDR_AGENT_SIM_LOAD_AGENTS", "EDR_AGENT_SIM_LOAD_RATE", "EDR_AGENT_SIM_LOAD_WINDOW",
		"EDR_AGENT_SIM_LOAD_DURATION", "EDR_AGENT_SIM_REPLY_TIMEOUT"} {
		unsetEnv(t, name)
	}
	t.Setenv("EDR_AGENT_SIM_LOAD_DIR", t.TempDir())
	var cfg agentsim.LoadCLIConfig
	if err := config.Load(&cfg); err != nil {
		t.Fatalf("đọc cấu hình mặc định: %v", err)
	}
	if cfg.Agents != 100 || cfg.Rate != 2 || cfg.Window != time.Second || cfg.Duration != 15*time.Minute || cfg.ReplyTimeout != 30*time.Second {
		t.Fatalf("mặc định = %d Agent, %d/giây, gom %s, %s, hạn chờ %s", cfg.Agents, cfg.Rate, cfg.Window, cfg.Duration, cfg.ReplyTimeout)
	}
}

// Ba biến tải mà LoadConfig coi 0 là "mặc định" đã có mặc định ở envDefault;
// ở CLI, 0 là cấu hình sai và bị từ chối trước khi đọc CA hay kết nối, thay
// vì âm thầm thay bằng mặc định (CODING_STANDARDS, Cấu hình).
func TestMainLoadRejectsZeroDefaults(t *testing.T) {
	for name, value := range map[string]string{
		"EDR_AGENT_SIM_LOAD_ENROLL_CONCURRENCY": "0",
		"EDR_AGENT_SIM_LOAD_SAMPLE_TIMEOUT":     "0s",
		"EDR_AGENT_SIM_LOAD_PROBE_GRACE":        "0s",
	} {
		t.Run(name, func(t *testing.T) {
			setRequiredSimEnv(t)
			t.Setenv("EDR_AGENT_SIM_LOAD_DIR", t.TempDir())
			t.Setenv(name, value)
			err := agentsim.Main(t.Context(), []string{"load"}, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), name) || !strings.Contains(err.Error(), "phải dương") {
				t.Fatalf("Main load với %s=%s trả %v, cần lỗi cấu hình", name, value, err)
			}
		})
	}
}

// Giá trị âm của chu kỳ lấy mẫu hay chu kỳ đọc trang bị từ chối, và thông
// báo nêu đúng tên biến môi trường bị sai, không nêu biến kia (review trục D
// C1: thông báo cũ nêu EDR_AGENT_SIM_LOAD_PAGE_EVERY, biến không tồn tại).
func TestMainLoadNamesTheNegativeVariable(t *testing.T) {
	for _, tc := range []struct {
		name, value, other string // Biến đặt âm, giá trị, và biến không được nêu.
	}{
		{"EDR_AGENT_SIM_LOAD_SAMPLE_EVERY", "-1", "EDR_AGENT_SIM_LOAD_PAGE_INTERVAL"},
		{"EDR_AGENT_SIM_LOAD_PAGE_INTERVAL", "-1s", "EDR_AGENT_SIM_LOAD_SAMPLE_EVERY"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setRequiredSimEnv(t)
			t.Setenv("EDR_AGENT_SIM_LOAD_DIR", t.TempDir())
			t.Setenv(tc.name, tc.value)
			err := agentsim.Main(t.Context(), []string{"load"}, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), tc.name) || strings.Contains(err.Error(), tc.other) {
				t.Fatalf("Main load với %s=%s trả %v, cần lỗi chỉ nêu %s", tc.name, tc.value, err, tc.name)
			}
		})
	}
}

// Vai nhận policy gõ sai, múi giờ gõ sai, và vai lỗi policy trên Agent bản cũ là cấu hình sai: báo trước
// khi mở tệp trạng thái hay kết nối, thay vì âm thầm chạy như Agent bình thường.
func TestMainRejectsWrongPolicyConfig(t *testing.T) {
	for _, tt := range []struct {
		name string
		env  map[string]string
		want string // Phần phải có trong lỗi.
	}{
		{"vai lạ", map[string]string{"EDR_AGENT_SIM_POLICY": "fail"}, "fail-storage"},
		{"múi giờ lạ", map[string]string{"EDR_AGENT_SIM_TIMEZONE": "Asia/Hanoi"}, "Asia/Hanoi"},
		{"vai lỗi trên Agent bản cũ", map[string]string{"EDR_AGENT_SIM_POLICY": "fail-engine", "EDR_AGENT_SIM_COMMANDS": "off"}, "EDR_AGENT_SIM_COMMANDS"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setRequiredSimEnv(t)
			for name, value := range tt.env {
				t.Setenv(name, value)
			}
			err := agentsim.Main(t.Context(), []string{"session"}, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Main với %v trả %v, cần lỗi nêu %s", tt.env, err, tt.want)
			}
		})
	}
}
