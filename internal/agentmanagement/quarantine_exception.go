package agentmanagement

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// Tệp này giữ ngoại lệ tệp của một bản cài (LLD 9.4 mục 6). Mỗi lệnh khôi phục có một dòng ngoại lệ; một SHA-256 được phép
// khi còn ít nhất một dòng chưa gỡ. Danh sách gửi xuống Agent nằm ở agent_exception_target và được tính lại trong cùng
// giao dịch với mọi thay đổi, nên hai nơi không lệch nhau.
//
// Mọi hàm nhận tx ở đây đòi tx đang giữ khoá bản cài (lockAgent).

// removeAuditDetails là audit_events.details của file_exception.remove (LLD 9.4 mục 9).
type removeAuditDetails struct {
	AgentID           string `json:"agent_id"`                     // Bản cài.
	FileName          string `json:"file_name,omitempty"`          // Tên tệp của lần khôi phục gần nhất; vắng khi bị từ chối.
	CancelledCommands *int   `json:"cancelled_commands,omitempty"` // Số lệnh Chờ gửi bị huỷ theo, kể cả 0; vắng khi bị từ chối.
}

// RemoveFileException gỡ một SHA-256 khỏi các ngoại lệ của một bản cài. Có hiệu lực ngay, kể cả khi còn lệnh khôi phục của mã
// đó: lệnh Chờ gửi bị huỷ theo, lệnh Agent đã nhận thì tự nó báo Lỗi hoặc tệp bị cách ly lại ở lần quét sau (LLD 9.4 mục
// 6.3). Kết quả tới muộn không bao giờ bật lại một mã người dùng đã gỡ.
//
// Lỗi: PERMISSION_DENIED khi sai vai trò; INVALID_ARGUMENT khi ID sai dạng hoặc mã băm không dài 32 byte; NOT_FOUND khi bản
// cài không có, ngoài phạm vi, hoặc mã không có ngoại lệ nào đang hiệu lực; UNAVAILABLE khi kho hoặc kiểm toán không ghi
// được. Mọi trường hợp lỗi đều không đổi gì.
func (s *quarantineService) RemoveFileException(ctx context.Context, req *am.RemoveFileExceptionRequest) (*am.RemoveFileExceptionResponse, error) {
	scope, event, err := authorizeCommand(ctx, req.GetActor(), commandWriters)
	if err != nil {
		return nil, err
	}
	agentID, err := parseMachineID(req.GetAgentId())
	if err != nil {
		return nil, err
	}
	if len(req.GetSha256()) != sha256.Size {
		return nil, adminInvalid()
	}
	event = operationEvent(event, contract.AuditFileExceptionRemove, contract.AuditFileExceptionObject, hex.EncodeToString(req.GetSha256()))
	refusal, err := s.remove(ctx, scope, event, req.GetActor().GetUsername(), agentID, req.GetSha256())
	if err != nil {
		return nil, s.unavailable(ctx, "gỡ ngoại lệ tệp", err)
	}
	if refusal != nil {
		return nil, s.refuseWrite(ctx, event, removeAuditDetails{AgentID: agentID.String()}, refusal)
	}
	return &am.RemoveFileExceptionResponse{}, nil
}

// remove chạy giao dịch gỡ ngoại lệ, khoá theo cùng thứ tự với khôi phục.
//
// Tham số:
//   - scope:    phạm vi nhóm của người gọi.
//   - event:    bản ghi kiểm toán thành công, đã có người và mã băm.
//   - username: tên đăng nhập, lưu cùng ngoại lệ và lệnh bị huỷ.
//   - sum:      SHA-256 thôi được phép, 32 byte.
//
// Trả refusal khi không có gì để gỡ, err khi kho hoặc kiểm toán lỗi; cả hai không đổi gì.
func (s *quarantineService) remove(ctx context.Context, scope adminScope, event audit.Event, username string, agentID uuid.UUID, sum []byte) (refusal, err error) {
	now := s.now()
	event.OccurredAt = now
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockAgent(ctx, tx, agentID); err != nil {
		return nil, err
	}
	if _, err := readQuarantineAgent(ctx, tx, scope, agentID); errors.Is(err, errAgentNotVisible) {
		return adminNotFound(), nil
	} else if err != nil {
		return nil, err
	}
	var fileName string
	err = tx.QueryRowContext(ctx, `
		SELECT file_name FROM agent_file_exception
		WHERE agent_id = $1 AND sha256 = $2 AND removed_at IS NULL
		ORDER BY created_at DESC, command_id DESC LIMIT 1`, agentID, sum).Scan(&fileName)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return adminNotFound(), nil
	case err != nil:
		return nil, fmt.Errorf("tìm ngoại lệ đang hiệu lực: %w", err)
	}
	cancelled, err := cancelRestores(ctx, tx, agentID, sum, event.ActorID, username, now)
	if err != nil {
		return nil, err
	}
	// Gồm cả dòng vòng quét đã gỡ, để kết quả tới muộn không bật lại một mã mà người dùng vừa cấm.
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_file_exception
		SET removed_at = COALESCE(removed_at, statement_timestamp()), removed_reason = 'user', removed_by_name = $3
		WHERE agent_id = $1 AND sha256 = $2 AND (removed_at IS NULL OR removed_reason = 'restore_not_done')`,
		agentID, sum, username); err != nil {
		return nil, fmt.Errorf("gỡ ngoại lệ tệp: %w", err)
	}
	if _, err := rebuildExceptions(ctx, tx, agentID); err != nil {
		return nil, err
	}
	count := len(cancelled)
	if err := writeAuditDetails(ctx, tx, s.audit, event, removeAuditDetails{AgentID: agentID.String(), FileName: fileName, CancelledCommands: &count}); err != nil {
		return nil, err
	}
	for _, id := range cancelled {
		cancel := operationEvent(event, contract.AuditCommandCancel, contract.AuditCommandObject, id)
		if err := writeAuditDetails(ctx, tx, s.audit, cancel, commandAuditDetails{AgentID: agentID.String()}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit gỡ ngoại lệ: %w", err)
	}
	s.metrics.countEnded(contract.CommandCancelled, len(cancelled))
	publishAgentDownlink(ctx, s.downlink, s.log, agentID, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_POLICY_CHANGED)
	return nil, nil
}

// cancelRestores huỷ các lệnh khôi phục Chờ gửi của mã sum: đi tiếp cũng chỉ để Agent báo Lỗi. Lệnh ghi như người dùng
// actorID tự huỷ. Trả mã các lệnh đã huỷ, hoặc lỗi database.
func cancelRestores(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, sum []byte, actorID, username string, now time.Time) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
		UPDATE agent_command SET state = 'cancelled', ended_at = $3, cancel_reason = 'user', cancelled_by = $4, cancelled_by_name = $5
		WHERE state = 'pending' AND command_id IN (
			SELECT command_id FROM agent_file_exception WHERE agent_id = $1 AND sha256 = $2 AND removed_at IS NULL)
		RETURNING command_id`, agentID, sum, now, actorID, username)
	if err != nil {
		return nil, fmt.Errorf("huỷ lệnh khôi phục của ngoại lệ: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("đọc lệnh khôi phục vừa huỷ: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt lệnh khôi phục vừa huỷ: %w", err)
	}
	return ids, nil
}

// reviveException bật lại ngoại lệ đã bị gỡ của một lệnh khôi phục đang mở, vì có người vừa muốn có tệp đó. Trả mã băm vừa
// được phép lại; nil khi ngoại lệ vẫn còn hiệu lực nên không có gì đổi. Lỗi là lỗi database.
func reviveException(ctx context.Context, tx *sql.Tx, commandID string) ([]byte, error) {
	var sum []byte
	err := tx.QueryRowContext(ctx, `
		UPDATE agent_file_exception SET removed_at = NULL, removed_reason = NULL, removed_by_name = NULL
		WHERE command_id = $1 AND removed_at IS NOT NULL RETURNING sha256`, commandID).Scan(&sum)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("bật lại ngoại lệ tệp: %w", err)
	}
	return sum, nil
}

// exceptionLimit kiểm số SHA-256 được phép của bản cài sau khi vừa thêm một mã (Đ9). Đếm sau khi thêm, nên khôi phục một tệp
// có cùng nội dung với tệp đã được phép vẫn đi được khi bản cài đang ở đúng trần. Trả refusal FILE_EXCEPTION_LIMIT khi quá,
// để bên gọi huỷ giao dịch; err là lỗi database.
func exceptionLimit(ctx context.Context, tx *sql.Tx, agentID uuid.UUID) (refusal, err error) {
	var allowed int
	if err := tx.QueryRowContext(ctx, `
		SELECT count(DISTINCT sha256) FROM agent_file_exception WHERE agent_id = $1 AND removed_at IS NULL`, agentID).Scan(&allowed); err != nil {
		return nil, fmt.Errorf("đếm ngoại lệ tệp: %w", err)
	}
	if allowed > contract.MaxFileExceptions {
		return quarantineRefused(contract.FileExceptionLimit, "Máy đã có số ngoại lệ tệp tối đa. Gỡ bớt rồi thử lại."), nil
	}
	return nil, nil
}

// rebuildExceptions tính lại danh sách ngoại lệ gửi xuống bản cài từ bảng ngoại lệ. Thứ tự cố định và tuần tự hoá cố định, nên
// cùng danh sách luôn ra cùng chuỗi băm mà Agent báo lại.
//
// Trả changed = false khi danh sách không đổi, ví dụ còn tệp khác cùng nội dung: Agent không phải nhận lại. Lỗi là lỗi
// database.
func rebuildExceptions(ctx context.Context, tx *sql.Tx, agentID uuid.UUID) (changed bool, err error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT DISTINCT sha256 FROM agent_file_exception WHERE agent_id = $1 AND removed_at IS NULL ORDER BY sha256`, agentID)
	if err != nil {
		return false, fmt.Errorf("đọc ngoại lệ còn hiệu lực: %w", err)
	}
	defer func() { _ = rows.Close() }()
	list := &uplink.FileExceptionsV1{}
	for rows.Next() {
		var sum []byte
		if err := rows.Scan(&sum); err != nil {
			return false, fmt.Errorf("đọc ngoại lệ còn hiệu lực: %w", err)
		}
		list.Sha256 = append(list.Sha256, sum)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil { // Đóng trước khi ghi tiếp trên cùng giao dịch.
		return false, fmt.Errorf("duyệt ngoại lệ còn hiệu lực: %w", err)
	}
	content, err := proto.MarshalOptions{Deterministic: true}.Marshal(list)
	if err != nil {
		return false, fmt.Errorf("tuần tự hoá danh sách ngoại lệ: %w", err)
	}
	if content == nil {
		content = []byte{} // Cột không nhận NULL; rỗng nghĩa là không còn ngoại lệ nào.
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO agent_exception_target AS t (agent_id, content) VALUES ($1, $2)
		ON CONFLICT (agent_id) DO UPDATE SET content = EXCLUDED.content, changed_at = statement_timestamp()
		WHERE t.content <> EXCLUDED.content`, agentID, content)
	if err != nil {
		return false, fmt.Errorf("ghi danh sách ngoại lệ gửi xuống: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("ghi danh sách ngoại lệ gửi xuống: %w", err)
	}
	return n == 1, nil
}
