package ledger

// Hai luật đi kèm server chuyển điều EDR Agent báo lên thành cảnh báo (LLD 06.16 mục
// 3.4). Chúng là luật lọc bình thường, quét kho như mọi luật khác, nên có sẵn bỏ trùng,
// gộp, cooldown, trần và quét bù: một máy nhiễm mã độc báo 1.000 tệp cùng loại thành
// một cảnh báo số lần 1.000. Vì mang nguồn 'system', người dùng tạm dừng và nhân bản
// được nhưng không sửa được.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// ID cố định của hai luật, để mọi tiến trình và mọi lần khởi động dùng chung một luật.
var (
	DeviceAlertRuleID = uuid.MustParse("896b78b8-55da-4fc1-8227-80b163c876aa") // "Cảnh báo tại máy".
	TamperRuleID      = uuid.MustParse("2936248d-3caf-4a03-a53f-209002431695") // "Can thiệp Agent".
)

// forwardRules là nội dung của hai luật. Điểm rủi ro là đề xuất của người viết: cao hơn
// cảnh báo tình trạng (40), và can thiệp vào Agent đứng trước phát hiện thường.
var forwardRules = []PresetRule{{
	ID:   DeviceAlertRuleID,  // Khoá của luật; thiếu ID cố định thì mỗi lần khởi động tạo thêm một luật.
	Name: "Cảnh báo tại máy", // Tên hiện ở trang Luật và làm tiêu đề cảnh báo.
	// Mô tả cho người trực biết cảnh báo từ đâu tới và xem gì tiếp.
	Description: "Luật đi kèm server. Chuyển mọi phát hiện mà lớp bảo vệ trên máy của EDR Agent báo lên thành cảnh báo, " +
		"gộp theo Máy và loại phát hiện. Xem sự kiện mẫu để biết Agent đã chặn, cách ly, xoá hay chỉ ghi nhận.",
	Query:        `class_uid=2004 edr.stream="ALERT"`,            // 2004: Detection Finding; ALERT: luồng phát hiện của Agent.
	EntityFields: []string{"edr.agent_id", "finding_info.types"}, // Gộp theo Máy và loại: 1.000 tệp cùng loại là một cảnh báo.
	Severity:     0,                                              // Mức độ Agent đã chấm cho từng phát hiện.
	RiskScore:    60,                                             // Điểm sắp ưu tiên; thiếu thì xếp dưới cả cảnh báo tình trạng.
	Group:        24 * time.Hour,                                 // Cửa sổ gộp: cùng thực thể trong một ngày là một cảnh báo.
	Cooldown:     5 * time.Minute,                                // Không phát lại bản tin dày hơn mức này khi phát hiện tới liên tục.
}, {
	ID:   TamperRuleID,      // Khoá của luật, như trên.
	Name: "Can thiệp Agent", // Tên hiện ở trang Luật và làm tiêu đề cảnh báo.
	// Mô tả nói việc người trực cần kiểm trước.
	Description: "Luật đi kèm server. Có thao tác nhằm vào chính EDR Agent, gộp theo Máy và loại can thiệp. " +
		"Kiểm tra Máy đó còn được bảo vệ không và tiến trình nào đã tác động.",
	Query:        `class_uid=2004 edr.stream="SCAN"`,          // Trong luồng lịch sử bảo vệ, chỉ can thiệp mang lớp 2004.
	EntityFields: []string{"edr.agent_id", "edr.tamper_type"}, // Gộp theo Máy và loại can thiệp: tắt bảo vệ khác xoá tệp.
	Severity:     alertcontract.SeverityHigh,                  // Vector ghi can thiệp ở mức "thông tin", nên luật đặt mức.
	RiskScore:    70,                                          // Trên phát hiện thường: kẻ tấn công thường tắt bảo vệ trước.
	Group:        24 * time.Hour,                              // Cửa sổ gộp một ngày.
	Cooldown:     5 * time.Minute,                             // Giãn bản tin khi can thiệp lặp lại liên tục.
}}

// EnsureForwardRules tạo hai luật chuyển thẳng nếu chưa có. Dịch vụ gọi nó sau khi kho
// sự kiện trả lời; chạy lại bao nhiêu lần cũng được. Luật đã có thì giữ nguyên, kể cả
// khi đang tạm dừng.
//
// Tham số:
//   - from: mốc đầu của luật mới, là mốc an toàn vừa hỏi kho.
//   - rec:  ghi bằng chứng tạo luật trong cùng giao dịch với luật.
//
// Mỗi luật một giao dịch và luật này lỗi không chặn luật kia. Trả số luật vừa tạo,
// kèm lỗi gộp của các luật chưa tạo được (PostgreSQL hoặc kiểm toán); gọi lại sẽ tạo
// phần còn thiếu.
func (l *Ledger) EnsureForwardRules(ctx context.Context, from time.Time, rec *audit.Recorder) (int, error) {
	created := 0
	var failed []error // Lỗi của từng luật, gộp lại để log thấy đủ.
	for _, r := range forwardRules {
		ok, err := l.create(ctx, "system", r, from, rec)
		if err != nil {
			failed = append(failed, fmt.Errorf("tạo luật %q: %w", r.Name, err))
			continue
		}
		if ok {
			created++
		}
	}
	return created, errors.Join(failed...)
}
