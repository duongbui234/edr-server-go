package agentmanagement

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// restoreRequest là yêu cầu khôi phục một tệp đã kiểm khuôn dạng.
type restoreRequest struct {
	batchID uuid.UUID     // Console sinh khi mở hộp thoại, giữ nguyên khi gửi lại.
	agentID uuid.UUID     // Bản cài đang giữ tệp.
	itemID  string        // Mục cần khôi phục.
	ttl     time.Duration // Hạn của lệnh, tính từ lúc tạo.
	alertID []byte        // nil khi tạo từ trang Máy.
}

// restoredItem là kết quả của một yêu cầu khôi phục.
type restoredItem struct {
	commandID string // Lệnh vừa tạo, hoặc lệnh đang mở của mục.
	existing  bool   // true khi trả lại lệnh đang mở.
}

// restoreAuditDetails là audit_events.details của quarantine.restore (LLD 9.4 mục 9). Khi bị từ chối thì chỉ có phần biết
// được từ yêu cầu.
type restoreAuditDetails struct {
	AgentID   string `json:"agent_id"`             // Bản cài giữ tệp.
	ItemID    string `json:"item_id"`              // Mục cách ly.
	SHA256    string `json:"sha256,omitempty"`     // Nội dung được phép từ nay.
	FileName  string `json:"file_name,omitempty"`  // Tên tệp, do Agent gửi.
	Path      string `json:"path,omitempty"`       // Chỗ cũ, do Agent gửi.
	ExpiresAt string `json:"expires_at,omitempty"` // Hạn của lệnh, RFC 3339 UTC.
	AlertID   string `json:"alert_id,omitempty"`   // Hex của cảnh báo dẫn tới lệnh.
	Existing  bool   `json:"existing,omitempty"`   // Bật lại ngoại lệ của một lệnh đang mở, không tạo lệnh mới.
}

// RestoreQuarantineItem tạo lệnh khôi phục một tệp cách ly cùng ngoại lệ cho đúng nội dung đó trên đúng bản cài đó, trong
// một giao dịch (LLD 9.4 mục 6.2). Lệnh chỉ được gửi sau khi Agent báo đã nhận danh sách ngoại lệ mới.
//
// Mục đang có lệnh khôi phục chưa kết thúc thì trả lệnh đó với existing = true; ngoại lệ của nó đã bị gỡ thì được bật lại.
// Gửi lại cùng batch_id và cùng nội dung thì nhận lại kết quả cũ.
//
// Lỗi:
//   - PERMISSION_DENIED FORBIDDEN: không phải Administrator hay SOC Analyst;
//   - INVALID_ARGUMENT INVALID_REQUEST: sai khuôn;
//   - ALREADY_EXISTS COMMAND_BATCH_CONFLICT: batch_id thuộc yêu cầu khác;
//   - NOT_FOUND: bản cài không có hoặc ngoài phạm vi, hoặc tệp không còn trong khu cách ly;
//   - FAILED_PRECONDITION: AGENT_ENDED, AGENT_UNSUPPORTED, RESTORE_NO_HASH, FILE_EXCEPTION_LIMIT;
//   - UNAVAILABLE: kho hoặc kiểm toán không ghi được.
//
// Mọi trường hợp lỗi đều không đổi gì. Lần bị từ chối có dòng kiểm toán thất bại.
func (s *quarantineService) RestoreQuarantineItem(ctx context.Context, req *am.RestoreQuarantineItemRequest) (*am.RestoreQuarantineItemResponse, error) {
	scope, event, err := authorizeCommand(ctx, req.GetActor(), commandWriters)
	if err != nil {
		return nil, err
	}
	in, err := checkRestoreRequest(req)
	if err != nil {
		return nil, err
	}
	event = operationEvent(event, contract.AuditQuarantineRestore, contract.AuditQuarantineObject, "") // Mã lệnh chỉ có sau khi tạo.
	restored, refusal, err := s.restore(ctx, scope, event, req.GetActor().GetUsername(), in)
	if err != nil {
		return nil, s.unavailable(ctx, "tạo lệnh khôi phục", err)
	}
	if refusal != nil {
		return nil, s.refuseWrite(ctx, event, restoreAuditDetails{
			AgentID: in.agentID.String(), ItemID: in.itemID, AlertID: hex.EncodeToString(in.alertID),
		}, refusal)
	}
	return &am.RestoreQuarantineItemResponse{CommandId: restored.commandID, Existing: restored.existing}, nil
}

// checkRestoreRequest kiểm khuôn dạng yêu cầu trước khi mở giao dịch. Trả INVALID_REQUEST khi sai.
func checkRestoreRequest(req *am.RestoreQuarantineItemRequest) (in restoreRequest, err error) {
	if in.batchID, err = parseMachineID(req.GetBatchId()); err != nil {
		return restoreRequest{}, err
	}
	if in.agentID, err = parseMachineID(req.GetAgentId()); err != nil {
		return restoreRequest{}, err
	}
	if in.itemID = req.GetItemId(); !printableID(in.itemID, contract.MaxQuarantineItemID) {
		return restoreRequest{}, adminInvalid()
	}
	if in.ttl, in.alertID, err = checkCommandTerms(req.GetExpiresInSeconds(), req.GetAlertId()); err != nil {
		return restoreRequest{}, err
	}
	return in, nil
}

// digest băm nội dung yêu cầu như scanRequest.digest. Trường kind khác nên batch_id của một đợt quét không dùng lại được.
func (r restoreRequest) digest() ([]byte, error) {
	raw, err := json.Marshal(struct {
		Kind    string `json:"kind"`
		AgentID string `json:"agent_id"`
		ItemID  string `json:"item_id"`
		Seconds int64  `json:"expires_in_seconds"`
		AlertID string `json:"alert_id"`
	}{contract.CommandKindRestore, r.agentID.String(), r.itemID, int64(r.ttl / time.Second), hex.EncodeToString(r.alertID)})
	if err != nil {
		return nil, fmt.Errorf("băm yêu cầu khôi phục: %w", err)
	}
	sum := sha256.Sum256(raw)
	return sum[:], nil
}

// restore chạy giao dịch khôi phục, khoá theo thứ tự đợt lệnh, bản cài, lệnh, ngoại lệ, danh sách ngoại lệ. Sau commit mới
// phát thông báo; phát hỏng thì Gateway vẫn thấy ở lần đối chiếu 60 giây.
//
// Tham số:
//   - scope:  phạm vi nhóm của người gọi, so với nhóm hiện tại của bản cài.
//   - event:  bản ghi kiểm toán thành công, còn thiếu mã lệnh.
//   - author: tên đăng nhập, lưu cùng lệnh và ngoại lệ.
//   - in:     yêu cầu đã kiểm.
//
// Trả kết quả; refusal khác nil khi không khôi phục được; err khi kho hoặc kiểm toán lỗi. Hai trường hợp sau không có gì
// được ghi.
func (s *quarantineService) restore(ctx context.Context, scope adminScope, event audit.Event, author string, in restoreRequest) (out restoredItem, refusal, err error) {
	now := s.now()
	event.OccurredAt = now
	digest, err := in.digest()
	if err != nil {
		return out, nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, nil, fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Kết quả lưu cùng khuôn với một đợt quét có một bản cài, nên dùng chung claimBatch.
	stored, err := claimBatch(ctx, tx, in.batchID, event.ActorID, digest, now)
	switch {
	case errors.Is(err, errBatchConflict):
		return out, commandBatchConflict(), nil
	case err != nil:
		return out, nil, err
	case len(stored) == 1:
		return restoredItem{commandID: stored[0].CommandID, existing: stored[0].Result == contract.TargetExisting}, nil, nil
	}
	if err := lockAgent(ctx, tx, in.agentID); err != nil {
		return out, nil, err
	}
	item, refusal, err := readRestorable(ctx, tx, scope, in.agentID, in.itemID)
	if err != nil || refusal != nil {
		return out, refusal, err
	}
	details := restoreAuditDetails{
		AgentID: in.agentID.String(), ItemID: in.itemID, SHA256: hex.EncodeToString(item.sha256), FileName: item.fileName,
		Path: item.path.String, AlertID: hex.EncodeToString(in.alertID),
	}

	open, expired, err := openRestore(ctx, tx, in.agentID, in.itemID, now)
	if err != nil {
		return out, nil, err
	}
	allowed := item.sha256 // Nội dung được phép thêm; nil khi không có gì đổi.
	result := contract.TargetExisting
	if open != "" {
		out = restoredItem{commandID: open, existing: true}
		details.Existing = true
		if allowed, err = reviveException(ctx, tx, open); err != nil {
			return out, nil, err
		}
	} else {
		if err := dropUnknownRestores(ctx, tx, in.agentID, in.itemID); err != nil {
			return out, nil, err
		}
		created, err := insertCommands(ctx, tx, s.lostAfter, newCommand{
			batchID: in.batchID, kind: contract.CommandKindRestore, mode: contract.ScanModeQuick,
			itemID: sql.NullString{String: in.itemID, Valid: true}, alertID: in.alertID,
			ttl: in.ttl, actorID: event.ActorID, author: author,
		}, []string{in.agentID.String()}, now)
		if err != nil {
			return out, nil, err
		}
		out.commandID, result = created[in.agentID.String()].String(), contract.TargetCreated
		details.ExpiresAt = now.Add(in.ttl).UTC().Format(time.RFC3339)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO agent_file_exception (command_id, agent_id, item_id, sha256, file_name, path, created_at, created_by, created_by_name)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			out.commandID, in.agentID, in.itemID, item.sha256, item.fileName, item.path, now, event.ActorID, author); err != nil {
			return out, nil, fmt.Errorf("thêm ngoại lệ tệp: %w", err)
		}
	}
	if allowed != nil {
		if refusal, err := exceptionLimit(ctx, tx, in.agentID); err != nil || refusal != nil {
			return out, refusal, err
		}
		if _, err := rebuildExceptions(ctx, tx, in.agentID); err != nil {
			return out, nil, err
		}
		// Trả lại một lệnh đang mở mà không đổi gì thì không có thao tác nào để ghi, như lệnh quét.
		event.ObjectID = out.commandID
		if err := writeAuditDetails(ctx, tx, s.audit, event, details); err != nil {
			return out, nil, err
		}
	}
	results, err := json.Marshal([]scanTarget{{AgentID: in.agentID.String(), Result: result, CommandID: out.commandID}})
	if err != nil {
		return out, nil, fmt.Errorf("đóng gói kết quả khôi phục: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE agent_command_batch SET results = $2::jsonb WHERE batch_id = $1`, in.batchID, string(results)); err != nil {
		return out, nil, fmt.Errorf("lưu kết quả khôi phục: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return out, nil, fmt.Errorf("commit khôi phục: %w", err)
	}
	if expired != "" {
		s.metrics.countEnded(expired, 1)
	}
	if allowed != nil {
		// Agent phải nhận ngoại lệ trước, nên báo policy trước. Lệnh gửi được ngay khi danh sách không đổi, ví dụ tệp khác có
		// cùng nội dung đã được phép.
		publishAgentDownlink(ctx, s.downlink, s.log, in.agentID, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_POLICY_CHANGED)
		publishAgentDownlink(ctx, s.downlink, s.log, in.agentID, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_COMMAND_PENDING)
	}
	return out, nil, nil
}

// readRestorable kiểm bản cài nhận được lệnh khôi phục và mục còn trong khu cách ly, theo thứ tự ở LLD 9.4 mục 6.2 bước
// 2–3. tx phải đang giữ khoá bản cài.
//
// Trả tệp cần khôi phục, với mã băm khác nil. refusal khác nil là câu trả lời cho người gọi; err là lỗi database.
func readRestorable(ctx context.Context, tx *sql.Tx, scope adminScope, agentID uuid.UUID, itemID string) (item quarantineItem, refusal, err error) {
	agent, err := readQuarantineAgent(ctx, tx, scope, agentID)
	switch {
	case errors.Is(err, errAgentNotVisible):
		return item, adminNotFound(), nil
	case err != nil:
		return item, nil, err
	case agent.endedReason != "":
		return item, quarantineRefused(contract.AgentEnded, "Agent đã kết thúc nên không nhận lệnh được nữa."), nil
	case !agent.restorable:
		return item, quarantineRefused(contract.AgentUnsupported, "Agent chưa hỗ trợ khôi phục tệp."), nil
	}
	err = tx.QueryRowContext(ctx, `
		SELECT file_name, path, sha256 FROM agent_quarantine_item
		WHERE agent_id = $1 AND item_id = $2 AND present`, agentID, itemID).Scan(&item.fileName, &item.path, &item.sha256)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return item, adminNotFound(), nil
	case err != nil:
		return item, nil, fmt.Errorf("đọc tệp cách ly: %w", err)
	case item.sha256 == nil:
		return item, quarantineRefused(contract.RestoreNoHash, "Tệp không có mã băm nên không khôi phục được."), nil
	}
	return item, nil, nil
}

// openRestore dọn lệnh khôi phục đã quá hạn của một mục rồi trả lệnh còn mở. Phải dọn ở đây vì lượt quét hạn 30 giây có thể
// chưa tới, và vì lệnh Đã gửi quá hạn thành Không rõ kết quả ngay khi có người muốn khôi phục lại, như lệnh quét.
//
// Trả open là mã lệnh đang mở, rỗng khi không có; expired là trạng thái kết thúc của lệnh vừa dọn, để đếm sau commit, rỗng
// khi không có. Mỗi mục có nhiều nhất một lệnh mở nhờ chỉ mục agent_command_one_open_restore.
func openRestore(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, itemID string, now time.Time) (open, expired string, err error) {
	err = tx.QueryRowContext(ctx, `
		UPDATE agent_command SET state = CASE state WHEN 'pending' THEN 'expired' ELSE 'unknown' END, ended_at = $3
		WHERE agent_id = $1 AND kind = 'restore' AND item_id = $2 AND state IN ('pending', 'sent') AND expires_at <= $3
		RETURNING state`, agentID, itemID, now).Scan(&expired)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", "", fmt.Errorf("kết thúc lệnh khôi phục quá hạn: %w", err)
	}
	err = tx.QueryRowContext(ctx, `
		SELECT command_id FROM agent_command
		WHERE agent_id = $1 AND kind = 'restore' AND item_id = $2 AND `+openState, agentID, itemID).Scan(&open)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", "", fmt.Errorf("tìm lệnh khôi phục đang mở: %w", err)
	}
	return open, expired, nil
}

// dropUnknownRestores gỡ ngoại lệ của các lệnh cũ ở Không rõ kết quả của cùng mục. Tệp còn trong khu cách ly nghĩa là các
// lần đó không thành; không gỡ thì lần khôi phục mới báo Lỗi mà tệp vẫn được phép. Trả lỗi database.
func dropUnknownRestores(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, itemID string) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_file_exception x SET removed_at = statement_timestamp(), removed_reason = 'restore_not_done'
		FROM agent_command c
		WHERE c.command_id = x.command_id AND x.agent_id = $1 AND x.item_id = $2 AND x.removed_at IS NULL AND c.state = 'unknown'`,
		agentID, itemID); err != nil {
		return fmt.Errorf("gỡ ngoại lệ của lần khôi phục trước: %w", err)
	}
	return nil
}
