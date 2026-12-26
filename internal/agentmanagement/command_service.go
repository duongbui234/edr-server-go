package agentmanagement

import (
	"context"
	"database/sql"
	"log/slog"
	"slices"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// commandService hiện thực AgentCommandService (LLD 9.3 mục 6.3): API Gateway
// tạo và xem lệnh, Agent Gateway lấy lệnh để đẩy xuống Agent. Bảng RPCPolicy
// quyết định dịch vụ nào gọi được RPC nào; ở đây kiểm lại người dùng.
type commandService struct {
	am.UnimplementedAgentCommandServiceServer
	db        *sql.DB          // Pool role runtime.
	audit     *audit.Recorder  // Ghi kiểm toán cùng giao dịch với lệnh.
	downlink  *kgo.Client      // Phát gợi ý "có lệnh mới"; nil thì chỉ còn lần đối chiếu 60 giây.
	log       *slog.Logger     // Chi tiết lỗi kho, vì phản hồi gRPC chỉ mang câu chung.
	metrics   *CommandMetrics  // Đếm lệnh kết thúc; nil thì không đếm.
	now       func() time.Time // Đồng hồ Agent Management, đồng hồ duy nhất để xét hạn của lệnh (mục 5.3).
	lostAfter time.Duration    // Tham số của phép tính online dùng chung với trang Máy.
}

// supportsScan đúng khi phiên gần nhất của Agent a có khai nhận lệnh quét. 1 là
// COMMAND_KIND_SCAN trong uplink.proto.
const supportsScan = `1 = ANY(a.supported_commands)`

// openState chọn lệnh chưa kết thúc; cùng tập với commandOpen và chỉ mục một lệnh quét
// mỗi bản cài của migration 00024.
const openState = `state IN ('pending', 'sent', 'received', 'running')`

// endUnfinished là phần SET kết thúc một lệnh mà Agent không báo được nữa: Chờ gửi thành
// Đã huỷ, còn lại Không rõ kết quả vì có thể Agent đã quét. $1 là giờ, $2 là lý do.
const endUnfinished = `state = CASE state WHEN 'pending' THEN 'cancelled' ELSE 'unknown' END, ended_at = $1,
	cancel_reason = CASE state WHEN 'pending' THEN $2::text END,
	reason = CASE state WHEN 'pending' THEN NULL ELSE $2::text END`

// sendableCommand là định nghĩa duy nhất của "lệnh gửi được" (LLD 9.3 mục 3):
// Chờ gửi hoặc Đã gửi, còn hạn, và Agent có khai loại đó. OpenSession,
// CheckSessions và FetchCommands cùng dùng nó; lệch nhau thì Gateway hoặc bỏ
// sót lệnh, hoặc hỏi mãi mà không nhận được gì. Gồm cả Đã gửi để frame bị mất
// được đẩy lại.
//
// Câu dùng nó phải đặt tên agent_command là cmd, agent là a, và truyền giờ Agent
// Management ở $1.
const sendableCommand = `cmd.state IN ('pending', 'sent') AND cmd.expires_at > $1
	AND cmd.kind = 'scan' AND ` + supportsScan

// commandReaders và commandWriters là vai trò của commands.read và
// commands.write (LLD 9.3 mục 8, Đ1).
var (
	commandReaders = []string{iam.RoleAdministrator, iam.RoleSOCAnalyst, iam.RoleReadOnly}
	commandWriters = []string{iam.RoleAdministrator, iam.RoleSOCAnalyst}
)

// authorizeCommand kiểm lại người gọi mà API Gateway chuyển sang, để một lỗi ở
// Gateway không thành quyền ra lệnh.
//
// Tham số:
//   - actor: người dùng, vai trò và phạm vi nhóm do Identity & Access cấp.
//   - roles: các vai trò được phép, commandReaders hoặc commandWriters.
//
// Trả phạm vi nhóm và phần chung của bản ghi kiểm toán. Trả PERMISSION_DENIED
// FORBIDDEN khi sai vai trò hoặc actor sai khuôn.
func authorizeCommand(ctx context.Context, actor *am.AdminActor, roles []string) (adminScope, audit.Event, error) {
	if !slices.Contains(roles, actor.GetRole()) {
		return adminScope{}, audit.Event{}, adminForbidden()
	}
	return authorizeAgentActor(ctx, actor)
}

// unavailable ghi lỗi kho vào log rồi trả UNAVAILABLE không kèm chi tiết. doing
// nói việc đang làm dở, để người đọc log biết câu nào hỏng.
func (s *commandService) unavailable(ctx context.Context, doing string, err error) error {
	s.log.ErrorContext(ctx, "đường lệnh gặp lỗi kho", "doing", doing, "err", err)
	return adminUnavailable()
}

// commandBatchConflict báo batch_id đã dùng cho yêu cầu khác nội dung hoặc khác
// người; API Gateway trả 409.
func commandBatchConflict() error {
	return rpcerr.New(codes.AlreadyExists, contract.Domain, contract.CommandBatchConflict, "Mã đợt lệnh đã dùng cho yêu cầu khác.")
}

// commandTooManyTargets báo yêu cầu quá trần số bản cài. Mã riêng để Console nêu
// được trần, thay vì chỉ nói yêu cầu sai.
func commandTooManyTargets() error {
	return rpcerr.New(codes.InvalidArgument, contract.Domain, contract.CommandTooManyTargets, "Quá số Máy cho một yêu cầu.")
}
