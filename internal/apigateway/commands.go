package apigateway

import (
	"fmt"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// WithAgentCommands gắn client mTLS của đường lệnh, chạy cùng cổng với phần quản trị của
// Agent Management. Không gắn, hoặc gắn nil, thì các tuyến lệnh trả 503.
func WithAgentCommands(client am.AgentCommandServiceClient) Option {
	return func(g *gateway) { g.commands = client }
}

// registerCommands nối các tuyến lệnh (LLD 9.3 mục 6.5) với hành động mà Identity & Access
// phải trả về cho đúng mẫu tuyến đó.
func (g *gateway) registerCommands() {
	g.protected(http.MethodPost, contract.CommandsPath, contract.CommandsWriteAction, g.withCommands(g.createCommands))
	g.protected(http.MethodGet, contract.CommandsPath, contract.CommandsReadAction, g.withCommands(g.listCommands))
	g.protected(http.MethodGet, contract.CommandPath, contract.CommandsReadAction, g.withCommands(g.getCommand))
	g.protected(http.MethodPost, contract.CancelCommandPath, contract.CommandsWriteAction, g.withCommands(g.cancelCommand))
}

// withCommands chỉ gọi next khi API Gateway đã được gắn client đường lệnh; chưa gắn thì trả
// 503. Kiểm lúc có yêu cầu, sau Check, nên người không có quyền vẫn nhận 401 hay 403.
//
// Tham số next là handler của một tuyến lệnh, dùng g.commands mà không kiểm lại.
func (g *gateway) withCommands(next protectedHandler) protectedHandler {
	return func(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
		if g.commands == nil {
			writeAuthError(w, session.GetRequestId(), auth.Unavailable)
			return
		}
		next(w, r, session, actor)
	}
}

// cancelCommand huỷ một lệnh còn ở Chờ gửi và trả hồ sơ sau khi huỷ. Đã giao cho Agent
// Gateway, hoặc đã kết thúc theo cách khác, trả 409; không có hoặc ngoài phạm vi trả 404.
// Tuyến này không nhận thân. Tham số như createCommands.
func (g *gateway) cancelCommand(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("command_id")
	if !queryUUID(id) || r.URL.RawQuery != "" || r.ContentLength != 0 {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.commands.CancelCommand(r.Context(), &am.CancelCommandRequest{Actor: adminActor(actor), CommandId: id})
	writeCommand(w, session.GetRequestId(), out.GetCommand(), err)
}

// writeCommandError đổi lỗi của Agent Management sang lỗi HTTPS theo bảng ở LLD 9.3 mục 6.5.
// Mã cố định; thông điệp nội bộ không ra ngoài. Lỗi không có trong bảng trả 503, kể cả
// PERMISSION_DENIED không có lý do: đó là mTLS từ chối API Gateway, không phải lỗi của
// người dùng.
func writeCommandError(w http.ResponseWriter, id string, err error) {
	code, reason := status.Code(err), rpcerr.Reason(err)
	switch {
	case code == codes.InvalidArgument && reason == contract.CommandTooManyTargets:
		writeTooManyTargets(w, id)
	case code == codes.InvalidArgument:
		writeAuthError(w, id, auth.InvalidRequest)
	case code == codes.PermissionDenied && reason == auth.Forbidden:
		writeAuthError(w, id, auth.Forbidden)
	case code == codes.NotFound && reason == auth.NotFound:
		// Không có, đã xoá theo hạn và ngoài phạm vi cho cùng một câu, để không lộ lệnh của nhóm khác.
		writeError(w, id, http.StatusNotFound, reason, "Không tìm thấy lệnh.")
	case code == codes.AlreadyExists && reason == contract.CommandBatchConflict:
		writeError(w, id, http.StatusConflict, reason, "Mã đợt lệnh đã dùng cho một yêu cầu khác.")
	case code == codes.FailedPrecondition && reason == contract.CommandAlreadySent:
		writeError(w, id, http.StatusConflict, reason, "Lệnh đã được gửi tới Agent nên không huỷ được nữa.")
	case code == codes.FailedPrecondition && reason == contract.CommandEnded:
		writeError(w, id, http.StatusConflict, reason, "Lệnh đã kết thúc nên không huỷ được.")
	default:
		writeAuthError(w, id, auth.Unavailable)
	}
}

// writeTooManyTargets trả lỗi quá trần bản cài của một yêu cầu, dùng chung cho phép kiểm ở
// Gateway và ở Agent Management.
func writeTooManyTargets(w http.ResponseWriter, id string) {
	writeError(w, id, http.StatusBadRequest, contract.CommandTooManyTargets,
		fmt.Sprintf("Mỗi lần ra lệnh tối đa %d Máy.", contract.MaxCommandTargets))
}
