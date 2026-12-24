package detectionengine

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// sampleRules là các luật mẫu đi kèm lab, ba kịch bản tức thời của LLD 06.16 mục 3.4.
// Cả ba lấy mỗi bản cài một cảnh báo (không khai trường thực thể).
var sampleRules = []ledger.PresetRule{{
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
}, {
	ID:   uuid.MustParse("7a2b9d14-3c58-4e06-a1f7-58b0c4d9e2a6"), // Cố định, như luật trên.
	Name: "Tạo tác vụ định kỳ bằng schtasks /create",             // Tên ở danh sách luật và tiêu đề cảnh báo.
	// Người xử lý đọc để biết xem gì tiếp.
	Description: "Kẻ tấn công hay tạo tác vụ định kỳ để mã độc tự chạy lại sau khi khởi động máy. " +
		"Xem dòng lệnh để biết tác vụ chạy tệp nào, dưới tài khoản nào và có đúng là việc quản trị đã định không.",
	// Sự kiện khởi chạy tiến trình có cả tên công cụ lẫn tham số tạo; liệt kê hay xoá tác vụ thì không khớp.
	Query:     `class_uid=1007 activity_id=1 process.cmd_line="*schtasks*" process.cmd_line="*/create*"`,
	Severity:  3,                     // Trung bình: quản trị viên cũng tạo tác vụ định kỳ.
	RiskScore: 50,                    // Đứng sau tải tệp bằng certutil.
	Attacks:   []string{"T1053.005"}, // Scheduled Task.
	Group:     24 * time.Hour,        // Một bản cài một cảnh báo trong một ngày.
	Cooldown:  5 * time.Minute,       // Giãn bản tin khi lệnh chạy dồn dập.
}, {
	ID:   uuid.MustParse("c4e81f72-96ab-4d3e-8b25-0f6a7d13c9b8"), // Cố định, như hai luật trên.
	Name: "Ghi khoá mscfile\\shell\\open\\command",               // Tên nói đúng khoá registry bị ghi.
	// Giới hạn đã chấp nhận (người dùng, 22/12/2026) phải nằm trong mô tả, để người trực không tưởng im
	// lặng nghĩa là an toàn.
	Description: "Ghi khoá này khiến lệnh do kẻ tấn công chọn chạy với quyền cao khi mở một tệp .msc, ví dụ qua eventvwr.exe (vượt UAC). " +
		"Chỉ bắt được một phần: EDR Agent chưa thu thay đổi registry, nên luật chỉ thấy khi khoá được ghi bằng dòng lệnh như reg add; " +
		"mã độc gọi thẳng API registry thì không thấy.",
	// Chỉ thấy khi khoá được ghi qua dòng lệnh, đúng giới hạn nói ở mô tả.
	Query:     `class_uid=1007 activity_id=1 process.cmd_line="*mscfile*shell*open*command*"`,
	Severity:  4,                     // Cao: không có việc quản trị bình thường nào ghi khoá này.
	RiskScore: 75,                    // Trên certutil: dấu hiệu rõ hơn.
	Attacks:   []string{"T1548.002"}, // Bypass User Account Control.
	Group:     24 * time.Hour,        // Một bản cài một cảnh báo trong một ngày.
	Cooldown:  5 * time.Minute,       // Giãn bản tin khi lệnh chạy dồn dập.
}}

// SampleRules trả bản sao danh sách luật mẫu mà lệnh seed tạo, để test kiểm chúng trên
// kho thật.
func SampleRules() []ledger.PresetRule { return slices.Clone(sampleRules) }

// Seed là lệnh "seed": tạo các luật mẫu và luật "Đối chiếu IoC" còn thiếu rồi thoát. Compose chạy nó sau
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
	// Luật "Đối chiếu IoC" (06.17 mục 5.1): thiếu nó thì nhập danh sách IoC trả IOC_NOT_READY.
	created, err := book.EnsureIocRule(ctx, horizon.Safe, rec)
	if err != nil {
		return fmt.Errorf("luật Đối chiếu IoC: %w", err)
	}
	log.InfoContext(ctx, "luật đối chiếu IoC", "rule_id", ledger.IocRuleID, "created", created)
	return nil
}
