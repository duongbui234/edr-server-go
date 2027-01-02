package agentmanagement

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// policyService hiện thực AgentPolicyService (LLD 9.3 mục 23.2): API Gateway sửa cây nhóm và policy, Agent
// Gateway lấy policy để đẩy xuống Agent. Bảng RPCPolicy quyết định dịch vụ nào gọi được RPC nào; ở đây
// kiểm lại người dùng.
type policyService struct {
	am.UnimplementedAgentPolicyServiceServer
	db        *sql.DB          // Pool role runtime.
	audit     *audit.Recorder  // Ghi kiểm toán cùng giao dịch với thay đổi.
	log       *slog.Logger     // Chi tiết lỗi kho, vì phản hồi gRPC chỉ mang câu chung.
	gate      treeGate         // Hàng chờ sửa cây trong tiến trình, chung với CreateAgentGroup.
	notices   *PolicyNotices   // Báo Gateway sau commit; nil thì chỉ còn lần đối chiếu 60 giây.
	metrics   *PolicyMetrics   // Đếm báo cáo và đo thời gian áp; nil thì không đo.
	now       func() time.Time // Đồng hồ Agent Management, cho phép tính online và hạn của lệnh.
	lostAfter time.Duration    // Tham số của phép tính online dùng chung với trang Máy.
	jitter    time.Duration    // Khoảng chờ ngẫu nhiên ghi vào phiên bản đích của các nhóm.
}

// unavailable ghi lỗi kho vào log rồi trả UNAVAILABLE không kèm chi tiết. doing nói việc đang làm dở, để
// người đọc log biết câu nào hỏng.
func (s *policyService) unavailable(ctx context.Context, doing string, err error) error {
	s.log.ErrorContext(ctx, "đường nhóm và policy gặp lỗi kho", "doing", doing, "err", err)
	return adminUnavailable()
}
