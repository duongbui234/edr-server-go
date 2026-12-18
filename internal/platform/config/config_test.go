package config_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/duongbui234/edr-server-go/internal/platform/config"
)

// serviceConfig là cấu hình mẫu của một service, giống cách service thật
// khai báo: phần chung (Base) nhúng vào, cộng biến riêng của service.
type serviceConfig struct {
	config.Base
	// DatabaseURL bắt buộc: thiếu thì service không được khởi động.
	DatabaseURL string `env:"EDR_TEST_DATABASE_URL,required"`
}

// Thiếu biến bắt buộc thì Load trả lỗi, và lỗi phải nêu đúng tên biến để
// người vận hành biết sửa ở đâu.
func TestLoadReportsMissingRequiredVariable(t *testing.T) {
	var cfg serviceConfig
	err := config.Load(&cfg)
	if err == nil {
		t.Fatal("Load trả nil, mong đợi lỗi thiếu EDR_TEST_DATABASE_URL")
	}
	if !strings.Contains(err.Error(), "EDR_TEST_DATABASE_URL") {
		t.Fatalf("lỗi không nêu tên biến thiếu: %v", err)
	}
}

// Không đặt biến tuỳ chọn thì dùng giá trị mặc định đã ghi trong Base.
func TestLoadAppliesBaseDefaults(t *testing.T) {
	t.Setenv("EDR_TEST_DATABASE_URL", "postgres://x")
	var cfg serviceConfig
	if err := config.Load(&cfg); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v, mong đợi INFO", cfg.LogLevel)
	}
	if cfg.AdminAddr != ":9090" {
		t.Errorf("AdminAddr = %q, mong đợi :9090", cfg.AdminAddr)
	}
	if cfg.ShutdownTimeout != 15*time.Second {
		t.Errorf("ShutdownTimeout = %v, mong đợi 15s", cfg.ShutdownTimeout)
	}
}

// Biến môi trường ghi đè mặc định, kể cả kiểu thời lượng.
func TestLoadReadsEnvironment(t *testing.T) {
	t.Setenv("EDR_TEST_DATABASE_URL", "postgres://db")
	t.Setenv("EDR_LOG_LEVEL", "debug")
	t.Setenv("EDR_ADMIN_ADDR", "127.0.0.1:0")
	t.Setenv("EDR_SHUTDOWN_TIMEOUT", "2s")
	var cfg serviceConfig
	if err := config.Load(&cfg); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.DatabaseURL != "postgres://db" || cfg.LogLevel != slog.LevelDebug ||
		cfg.AdminAddr != "127.0.0.1:0" || cfg.ShutdownTimeout != 2*time.Second {
		t.Fatalf("cấu hình đọc sai: %+v", cfg)
	}
}

// Mức log không hợp lệ bị từ chối ngay lúc khởi động, thay vì lặng lẽ
// dùng mức mặc định.
func TestLoadRejectsUnknownLogLevel(t *testing.T) {
	t.Setenv("EDR_TEST_DATABASE_URL", "postgres://db")
	t.Setenv("EDR_LOG_LEVEL", "verbose")
	var cfg serviceConfig
	if err := config.Load(&cfg); err == nil {
		t.Fatal("Load chấp nhận EDR_LOG_LEVEL=verbose")
	}
}

// Thời gian rút cổng khi dừng luôn ngắn hơn hạn dừng, để service còn thời
// gian đóng database trước khi khung chạy báo "quá hạn": 15s → 10s, và đổi
// theo khi người vận hành đặt EDR_SHUTDOWN_TIMEOUT khác.
func TestDrainTimeoutLeavesTimeToCloseWithinShutdownTimeout(t *testing.T) {
	for shutdown, want := range map[time.Duration]time.Duration{
		15 * time.Second: 10 * time.Second,
		6 * time.Second:  4 * time.Second,
	} {
		if got := (config.Base{ShutdownTimeout: shutdown}).DrainTimeout(); got != want {
			t.Errorf("ShutdownTimeout %v: DrainTimeout = %v, mong đợi %v", shutdown, got, want)
		}
	}
}
