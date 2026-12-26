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

// supportsRestore đúng khi phiên gần nhất của Agent a có khai nhận lệnh khôi phục tệp và
// danh sách ngoại lệ. Thiếu một trong hai thì lệnh không bao giờ chạy được: tệp về chỗ cũ
// mà Agent không biết nó được phép thì bị cách ly lại (LLD 9.4 mục 6.1). 2 là
// COMMAND_KIND_RESTORE trong uplink.proto.
const supportsRestore = `(2 = ANY(a.supported_commands) AND EXISTS (
	SELECT 1 FROM agent_policy fe WHERE fe.agent_id = a.agent_id AND fe.section = 'file_exceptions' AND fe.supported))`

// agentEndedReason là lý do bản cài a không nhận lệnh được nữa, rỗng khi còn nhận được.
// Câu dùng nó phải nối agentValidCertificate.
const agentEndedReason = `COALESCE(CASE WHEN a.lifecycle NOT IN ('active', 'lost') THEN a.lifecycle::text -- replaced, unenrolled, uninstalled.
	WHEN c.serial_hex IS NULL THEN 'certificate_revoked'
	WHEN c.not_after <= statement_timestamp() THEN 'certificate_expired' -- Đồng hồ PostgreSQL đặt hạn này, và cũng là đồng hồ kiểm phiên.
	END, '')`

// agentValidCertificate nối chứng chỉ chưa thu hồi của bản cài a. Nhiều nhất một dòng, nhờ
// chỉ mục agent_certificate_one_valid.
const agentValidCertificate = `
	LEFT JOIN agent_certificate c ON c.agent_id = a.agent_id AND c.revoked_at IS NULL`

// openState chọn lệnh chưa kết thúc; cùng tập với commandOpen và chỉ mục một lệnh quét
// mỗi bản cài của migration 00024.
const openState = `state IN ('pending', 'sent', 'received', 'running')`

// endUnfinished là phần SET kết thúc một lệnh mà Agent không báo được nữa: Chờ gửi thành
// Đã huỷ, còn lại Không rõ kết quả vì có thể Agent đã quét. $1 là giờ, $2 là lý do.
const endUnfinished = `state = CASE state WHEN 'pending' THEN 'cancelled' ELSE 'unknown' END, ended_at = $1,
	cancel_reason = CASE state WHEN 'pending' THEN $2::text END,
	reason = CASE state WHEN 'pending' THEN NULL ELSE $2::text END`

// sendableCommand là định nghĩa duy nhất của "lệnh gửi được" (LLD 9.3 mục 3, LLD 9.4
// mục 6.1): Chờ gửi hoặc Đã gửi, còn hạn, và Agent có khai loại đó. OpenSession,
// ReportPolicy, CheckSessions và FetchCommands cùng dùng nó; lệch nhau thì Gateway hoặc
// bỏ sót lệnh, hoặc hỏi mãi mà không nhận được gì. Gồm cả Đã gửi để frame bị mất được
// đẩy lại.
//
// Lệnh khôi phục còn phải chờ Agent báo đang dùng đúng danh sách ngoại lệ mới nhất. Gửi
// sớm hơn thì tệp về chỗ cũ khi bộ quét chưa biết nó được phép, và bị cách ly lại ngay.
//
// Câu dùng nó phải đặt tên agent_command là cmd, agent là a, và truyền giờ Agent
// Management ở $1.
const sendableCommand = `cmd.state IN ('pending', 'sent') AND cmd.expires_at > $1 AND (
	(cmd.kind = 'scan' AND ` + supportsScan + `)
	OR (cmd.kind = 'restore' AND 2 = ANY(a.supported_commands) AND EXISTS (
		SELECT 1 FROM agent_policy fe JOIN agent_exception_target ft ON ft.agent_id = fe.agent_id
		WHERE fe.agent_id = a.agent_id AND fe.section = 'file_exceptions' AND fe.supported AND fe.applied_digest = ft.digest)))`

// commandReaders và commandWriters là vai trò của commands.read và
// commands.write (LLD 9.3 mục 8, Đ1). quarantine.read và quarantine.write cùng hai
// danh sách này (LLD 9.4 mục 9).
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
