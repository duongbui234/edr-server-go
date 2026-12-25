package agentmanagement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// endedCommands là các lệnh vừa kết thúc vì bản cài không nhận lệnh được nữa.
type endedCommands struct {
	agentID   uuid.UUID   // Bản cài.
	reason    string      // contract.CommandReasonAgentReplaced hoặc CommandReasonCertificateRevoked.
	cancelled []uuid.UUID // Lệnh Chờ gửi, nay Đã huỷ; mỗi lệnh cần một dòng kiểm toán.
	unknown   int         // Số lệnh Agent có thể đã nhận, nay Không rõ kết quả.
}

// endAgentCommands kết thúc mọi lệnh chưa xong của bản cài agentID (LLD 9.3 mục
// 5.4). Gọi ngay sau khi thu hồi chứng chỉ, trong cùng giao dịch và khi đã khoá
// dòng agent: từ lúc đó Agent không lấy lệnh và không báo kết quả được, còn
// người tạo lệnh mới thì chờ khoá rồi thấy chứng chỉ đã thu hồi.
//
// Tham số:
//   - agentID: bản cài đã được bên gọi khoá trong tx.
//   - reason:  lưu vào cancel_reason của lệnh bị huỷ và reason của lệnh Không rõ
//     kết quả, để trang nói được vì sao.
//   - now:     giờ kết thúc.
//
// Trả các lệnh đã kết thúc; lỗi khi PostgreSQL lỗi, bên gọi phải rollback.
func endAgentCommands(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, reason string, now time.Time) (endedCommands, error) {
	ended := endedCommands{agentID: agentID, reason: reason}
	rows, err := tx.QueryContext(ctx, `
		UPDATE agent_command
		SET state = CASE state WHEN 'pending' THEN 'cancelled' ELSE 'unknown' END, ended_at = $2,
		    cancel_reason = CASE state WHEN 'pending' THEN $3::text END,
		    reason = CASE state WHEN 'pending' THEN NULL ELSE $3::text END
		WHERE agent_id = $1 AND state IN ('pending', 'sent', 'received', 'running')
		RETURNING command_id, state`, agentID, now, reason)
	if err != nil {
		return ended, fmt.Errorf("kết thúc lệnh của bản cài: %w", err)
	}
	for rows.Next() {
		var (
			id    uuid.UUID
			state string
		)
		if err = rows.Scan(&id, &state); err != nil {
			break
		}
		if state == contract.CommandCancelled {
			ended.cancelled = append(ended.cancelled, id)
		} else {
			ended.unknown++
		}
	}
	if err := errors.Join(err, rows.Err(), rows.Close()); err != nil {
		return ended, fmt.Errorf("đọc lệnh vừa kết thúc: %w", err)
	}
	return ended, nil
}

// audit ghi một dòng cho mỗi lệnh Chờ gửi bị huỷ, với người thực hiện, IP, giờ và
// ID yêu cầu của by: đó là thao tác thu hồi hoặc duyệt đã gây ra việc huỷ.
func (e endedCommands) audit(ctx context.Context, tx *sql.Tx, recorder *audit.Recorder, by audit.Event) error {
	for _, id := range e.cancelled {
		event := audit.Event{ActorType: by.ActorType, ActorID: by.ActorID, ActorIP: by.ActorIP, RequestID: by.RequestID, OccurredAt: by.OccurredAt}
		event = operationEvent(event, contract.AuditCommandCancel, contract.AuditCommandObject, id.String())
		raw, err := json.Marshal(commandAuditDetails{AgentID: e.agentID.String(), Reason: e.reason})
		if err != nil {
			return fmt.Errorf("đóng gói bằng chứng kiểm toán: %w", err)
		}
		event.Details = raw
		if err := recorder.Write(ctx, tx, event); err != nil {
			return err
		}
	}
	return nil
}

// count cộng các lệnh vào số đo. Gọi sau khi giao dịch đã commit.
func (e endedCommands) count(metrics *CommandMetrics) {
	metrics.countEnded(contract.CommandCancelled, len(e.cancelled))
	metrics.countEnded(contract.CommandUnknown, e.unknown)
}
