package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// CancelCommand huỷ một lệnh còn ở Chờ gửi (LLD 9.3 mục 5.4). Ai có quyền ra
// lệnh cũng huỷ được, kể cả lệnh của người khác, trong phạm vi nhóm của mình.
// Huỷ lại lệnh người dùng đã huỷ thì trả hồ sơ cũ, không ghi gì.
//
// Lỗi: PERMISSION_DENIED khi sai vai trò; INVALID_ARGUMENT khi mã sai dạng;
// NOT_FOUND khi không có lệnh hoặc lệnh ngoài phạm vi; FAILED_PRECONDITION với
// COMMAND_ALREADY_SENT khi đã giao cho Gateway, COMMAND_ENDED khi đã kết thúc
// theo cách khác; UNAVAILABLE khi kho hoặc kiểm toán không ghi được. Lần bị từ
// chối có dòng kiểm toán thất bại; không ghi được dòng đó thì vẫn từ chối.
func (s *commandService) CancelCommand(ctx context.Context, req *am.CancelCommandRequest) (*am.CancelCommandResponse, error) {
	scope, event, err := authorizeCommand(ctx, req.GetActor(), commandWriters)
	if err != nil {
		return nil, err
	}
	id, ok := parseCommandID(req.GetCommandId())
	if !ok {
		return nil, adminInvalid()
	}
	event = operationEvent(event, contract.AuditCommandCancel, contract.AuditCommandObject, id.String())
	command, refusal, err := s.cancel(ctx, scope, event, req.GetActor().GetUsername(), id)
	if err != nil {
		return nil, s.unavailable(ctx, "huỷ lệnh", err)
	}
	if refusal != nil {
		event.Outcome, event.ReasonCode = "failure", rpcerr.Reason(refusal)
		_ = s.audit.Record(ctx, s.db, event) // Recorder đã ghi log và số đo; quyết định từ chối giữ nguyên.
		return nil, refusal
	}
	return &am.CancelCommandResponse{Command: command}, nil
}

// cancel khoá lệnh, huỷ nó cùng dòng kiểm toán, rồi đọc lại hồ sơ, trong một
// giao dịch. FetchCommands khoá cùng dòng nên hai bên không thể cùng thắng.
//
// Tham số:
//   - scope:    phạm vi nhóm của người huỷ, so với nhóm hiện tại của bản cài.
//   - event:    bản ghi kiểm toán thành công, đã có người và mã lệnh.
//   - username: tên đăng nhập, lưu cùng lệnh để trang hiện được.
//   - id:       lệnh cần huỷ.
//
// Trả hồ sơ sau khi huỷ; refusal khác nil khi không được huỷ; err khi kho hoặc
// kiểm toán lỗi, lúc đó lệnh không đổi.
func (s *commandService) cancel(ctx context.Context, scope adminScope, event audit.Event, username string, id uuid.UUID) (command *am.AgentCommand, refusal, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var (
		state   string
		reason  sql.NullString // cancel_reason hiện có, để nhận ra lần huỷ lặp.
		groupID uuid.UUID
		agentID uuid.UUID
	)
	err = tx.QueryRowContext(ctx, `
		SELECT cmd.state, cmd.cancel_reason, a.group_id, a.agent_id
		FROM agent_command cmd JOIN agent a USING (agent_id)
		WHERE cmd.command_id = $1 FOR UPDATE OF cmd`, id).Scan(&state, &reason, &groupID, &agentID)
	switch {
	case errors.Is(err, sql.ErrNoRows), err == nil && !scope.contains(groupID):
		return nil, adminNotFound(), nil // Không nói rõ trường hợp nào, để không dò được lệnh của nhóm khác.
	case err != nil:
		return nil, nil, fmt.Errorf("khoá lệnh: %w", err)
	}
	switch {
	case state == contract.CommandPending:
		event.OccurredAt = s.now()
		if _, err := tx.ExecContext(ctx, `
			UPDATE agent_command
			SET state = 'cancelled', ended_at = $2, cancel_reason = $3, cancelled_by = $4, cancelled_by_name = $5
			WHERE command_id = $1`, id, event.OccurredAt, contract.CommandCancelledByUser, event.ActorID, username); err != nil {
			return nil, nil, fmt.Errorf("ghi lệnh đã huỷ: %w", err)
		}
		if err := s.writeAudit(ctx, tx, event, commandAuditDetails{AgentID: agentID.String()}); err != nil {
			return nil, nil, err
		}
	case state == contract.CommandCancelled && reason.String == contract.CommandCancelledByUser:
		// Bấm hai lần hoặc trình duyệt gửi lại: việc đã xong đúng như yêu cầu.
	case commandOpen(state):
		return nil, rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.CommandAlreadySent, "Lệnh đã được gửi tới Agent nên không huỷ được nữa."), nil
	default:
		return nil, rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.CommandEnded, "Lệnh đã kết thúc."), nil
	}
	command, err = scanCommand(tx.QueryRowContext(ctx, `
		SELECT `+commandColumns+` FROM agent_command cmd JOIN agent a USING (agent_id) WHERE cmd.command_id = $1`, id))
	if err != nil {
		return nil, nil, fmt.Errorf("đọc lại lệnh: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("commit huỷ lệnh: %w", err)
	}
	if state == contract.CommandPending {
		s.metrics.countEnded(contract.CommandCancelled, 1)
	}
	return command, nil, nil
}
