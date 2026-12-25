package agentmanagement

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// FetchCommands trả mọi lệnh gửi được cho đúng phiên Gateway đang giữ (LLD 9.3
// mục 5.4). Lệnh chuyển sang Đã gửi và commit trước khi trả: tiến trình chết
// giữa chừng thì lệnh vẫn là Đã gửi và được gửi lại, chứ không có lệnh đã ra
// ngoài mà hồ sơ còn ghi Chờ gửi và cho huỷ.
//
// Gọi lại thì nhận lại các lệnh chưa có xác nhận; chỉ last_activity_at đổi.
//
// Lỗi: các mã của lockCurrentSession khi phiên không dùng được, UNAVAILABLE khi
// kho lỗi. Cả hai trường hợp không lệnh nào đổi trạng thái.
func (s *commandService) FetchCommands(ctx context.Context, req *am.FetchCommandsRequest) (*am.FetchCommandsResponse, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, s.unavailable(ctx, "mở giao dịch lấy lệnh", err)
	}
	defer func() { _ = tx.Rollback() }()
	session, err := lockCurrentSession(ctx, tx, req.GetSession(), req.GetGatewayInstanceId())
	if _, denied := status.FromError(err); err != nil && denied {
		return nil, err
	}
	if err != nil {
		return nil, s.unavailable(ctx, "kiểm phiên lấy lệnh", err)
	}
	commands, err := takeCommands(ctx, tx, session.agentID, s.now())
	if err != nil {
		return nil, s.unavailable(ctx, "lấy lệnh", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, s.unavailable(ctx, "commit lệnh đã gửi", err)
	}
	return &am.FetchCommandsResponse{Commands: commands}, nil
}

// takeCommands chuyển mọi lệnh gửi được của Agent sang Đã gửi và trả frame cho
// Gateway đẩy nguyên. Lệnh quá hạn không được trả dù lượt quét hạn chưa kịp chạy.
//
// Tham số:
//   - tx:      giao dịch đã khoá Agent bằng lockCurrentSession.
//   - agentID: bản cài của phiên.
//   - now:     giờ Agent Management, để xét hạn và ghi giờ gửi.
func takeCommands(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, now time.Time) ([]*uplink.Command, error) {
	rows, err := tx.QueryContext(ctx, `
		UPDATE agent_command cmd
		SET state = 'sent', sent_at = COALESCE(cmd.sent_at, $1), last_activity_at = $1
		FROM agent a
		WHERE a.agent_id = cmd.agent_id AND cmd.agent_id = $2 AND `+sendableCommand+`
		RETURNING cmd.command_id, cmd.scan_mode, cmd.expires_at`, now, agentID)
	if err != nil {
		return nil, fmt.Errorf("chuyển lệnh sang đã gửi: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var commands []*uplink.Command
	for rows.Next() {
		var id uuid.UUID
		var mode string
		var expires time.Time
		if err := rows.Scan(&id, &mode, &expires); err != nil {
			return nil, fmt.Errorf("đọc lệnh đã gửi: %w", err)
		}
		commands = append(commands, &uplink.Command{
			CommandId:       id.String(),         // Khoá bỏ trùng trên Agent.
			ExpiresAtUnixMs: expires.UnixMilli(), // Agent không bắt đầu quét sau giờ này.
			Body: &uplink.Command_Scan{Scan: &uplink.ScanCommand{
				Mode: scanModeProto(mode), // Kiểu quét người dùng chọn.
			}},
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt lệnh đã gửi: %w", err)
	}
	return commands, nil
}

// commandsWaiting báo Agent có lệnh gửi được không, để Gateway biết có cần gọi
// FetchCommands sau khi mở phiên.
//
// Tham số:
//   - tx:      giao dịch mở phiên, sau khi đã lưu khả năng mới của Agent.
//   - agentID: bản cài vừa mở phiên.
//   - now:     giờ Agent Management.
func commandsWaiting(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, now time.Time) (bool, error) {
	var waiting bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM agent_command cmd JOIN agent a USING (agent_id)
		               WHERE a.agent_id = $2 AND `+sendableCommand+`)`, now, agentID).Scan(&waiting); err != nil {
		return false, fmt.Errorf("tìm lệnh gửi được: %w", err)
	}
	return waiting, nil
}

// storedCommandKinds đổi khả năng Agent khai thành cột supported_commands: bỏ số
// 0 (mặc định của proto3, không phải một loại lệnh), bỏ trùng rồi cắt theo trần
// của bảng. Số server chưa biết vẫn được giữ, để nâng cấp server xong không phải
// chờ Agent khai lại. Trả slice khác nil vì cột không nhận NULL.
func storedCommandKinds(kinds []uplink.CommandKind) []int32 {
	out := make([]int32, 0, min(len(kinds), contract.MaxSupportedCommands))
	for _, kind := range kinds {
		if len(out) == contract.MaxSupportedCommands {
			break
		}
		if number := int32(kind.Number()); number != 0 && !slices.Contains(out, number) {
			out = append(out, number)
		}
	}
	return out
}

// scanModeProto đổi kiểu quét trong bảng sang enum của frame. CHECK của bảng chỉ
// cho hai giá trị nên không có nhánh thứ ba.
func scanModeProto(mode string) uplink.ScanMode {
	if mode == contract.ScanModeFull {
		return uplink.ScanMode_SCAN_MODE_FULL
	}
	return uplink.ScanMode_SCAN_MODE_QUICK
}
