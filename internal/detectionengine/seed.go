package detectionengine

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// sampleRules là các luật mẫu đi kèm lab (LLD 06.16 mục 3.4). Hai kịch bản còn lại
// của mục đó vào cùng bước 9.
var sampleRules = []ledger.SampleRule{{
	ID:   uuid.MustParse("6f1c2b7e-0d5a-4e39-9b64-2c8d71a5e301"), // Cố định, để seed chạy lại không tạo luật thứ hai.
	Name: "Tải tệp bằng certutil -urlcache",                      // SOC thấy tên này ở danh sách luật và tiêu đề cảnh báo.
	// Người xử lý đọc để biết vì sao đáng ngờ và xem gì tiếp.
	Description: "certutil là công cụ quản lý chứng chỉ có sẵn của Windows. Kẻ tấn công hay dùng certutil -urlcache để tải mã độc từ mạng, " +
		"vì tệp này được Windows ký nên ít bị chặn. Xem dòng lệnh để biết địa chỉ tải và tệp được lưu ở đâu.",
	// Chỉ xét sự kiện khởi chạy tiến trình (class 1007, activity 1). Không so dấu "-":
	// certutil /urlcache chạy như nhau.
	Query:     `class_uid=1007 activity_id=1 process.cmd_line="*certutil*" process.cmd_line="*urlcache*"`,
	Severity:  4,                 // Mức Cao theo OCSF; quyết định thứ tự SOC nhìn tới.
	RiskScore: 70,                // Điểm rủi ro trên thang 0 tới 100, hiện cạnh cảnh báo.
	Attacks:   []string{"T1105"}, // Ingress Tool Transfer: đưa công cụ từ ngoài vào máy nạn nhân.
	Group:     24 * time.Hour,    // Cùng một bản cài trong một ngày là một cảnh báo; ngắn hơn thì danh sách đầy cảnh báo lặp.
	Cooldown:  5 * time.Minute,   // Khớp dồn dập thì nhiều nhất 5 phút một bản tin, để topic alert không ngập.
}}

// Seed là lệnh "seed": tạo các luật mẫu còn thiếu rồi thoát. Compose chạy nó sau
// migration. Chạy lại bao nhiêu lần cũng được; luật đã có thì giữ nguyên.
//
// Lệnh này tách khỏi migration vì mốc của luật theo đồng hồ của kho sự kiện, thứ mà
// một tệp SQL không hỏi được, và vì triển khai thật có thể không muốn luật mẫu.
//
// Trả lỗi khi thiếu cấu hình, không hỏi được mốc an toàn của kho hoặc không ghi được
// PostgreSQL.
func Seed(ctx context.Context) error {
	var cfg StoreConfig
	if err := config.Load(&cfg); err != nil {
		return err
	}
	store, closeStore, err := cfg.openStore()
	if err != nil {
		return err
	}
	defer closeStore()
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }() // Lệnh sắp thoát, mọi giao dịch đã xong.

	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	horizonCtx, cancel := context.WithTimeout(ctx, horizonTimeout)
	defer cancel()
	horizon, err := store.Horizon(horizonCtx)
	if err != nil {
		return err
	}
	book := ledger.New(db, ledger.Options{}) // Seed không ghi kết quả khớp nên không dùng tới các trần.
	rec := audit.New(Name, log, prometheus.NewRegistry())
	for _, rule := range sampleRules {
		created, err := book.Seed(ctx, rule, horizon.Safe, rec)
		if err != nil {
			return fmt.Errorf("luật mẫu %s: %w", rule.ID, err)
		}
		log.InfoContext(ctx, "luật mẫu", "rule_id", rule.ID, "created", created)
	}
	return nil
}
