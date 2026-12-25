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

// FetchCommands trả một lượt lệnh gửi được, tối đa contract.MaxFetchedCommands, cho đúng
// phiên Gateway đang giữ (LLD 9.3 mục 5.4, LLD 9.4 mục 6.1). Lệnh chuyển sang Đã gửi và commit trước khi trả: tiến trình chết
// giữa chừng thì lệnh vẫn là Đã gửi và được gửi lại, chứ không có lệnh đã ra
// ngoài mà hồ sơ còn ghi Chờ gửi và cho huỷ.
//
// Phản hồi có more khi còn lệnh Chờ gửi mà gửi được ngay; Gateway gửi xong lượt này rồi
// hỏi tiếp. Gọi lại thì nhận lại các lệnh chưa có xác nhận; chỉ last_activity_at đổi.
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
	now := s.now()
	commands, err := takeCommands(ctx, tx, session.agentID, now)
	if err != nil {
		return nil, s.unavailable(ctx, "lấy lệnh", err)
	}
	// Chỉ tính lệnh chưa gửi lần nào: lệnh Đã gửi luôn còn "gửi được" tới khi Agent xác nhận, nên tính cả chúng thì Gateway
	// hỏi mãi. Lệnh khôi phục còn chờ Agent nhận ngoại lệ cũng không tính, vì báo cáo mà nó chờ chỉ được đọc khi Gateway
	// thôi hỏi.
	var more bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM agent_command cmd JOIN agent a USING (agent_id)
		               WHERE a.agent_id = $2 AND cmd.state = 'pending' AND `+sendableCommand+`)`, now, session.agentID).Scan(&more); err != nil {
		return nil, s.unavailable(ctx, "tìm lệnh còn lại", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, s.unavailable(ctx, "commit lệnh đã gửi", err)
	}
	return &am.FetchCommandsResponse{Commands: commands, More: more}, nil
}

// takeCommands chuyển một lượt lệnh gửi được của Agent sang Đã gửi và trả frame cho
// Gateway đẩy nguyên, lệnh chưa gửi trước, rồi tới lệnh lâu chưa được gửi lại nhất. Lệnh
// quá hạn không được trả dù lượt quét hạn chưa kịp chạy.
//
// Tham số:
//   - tx:      giao dịch đã khoá Agent bằng lockCurrentSession.
//   - agentID: bản cài của phiên.
//   - now:     giờ Agent Management, để xét hạn và ghi giờ gửi.
//
// Trả tối đa contract.MaxFetchedCommands lệnh, hoặc lỗi database.
func takeCommands(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, now time.Time) ([]*uplink.Command, error) {
	// Mã băm lấy từ dòng ngoại lệ của chính lệnh, kể cả khi dòng đó đã bị gỡ: Agent so nó với tệp đang giữ, rồi mới xét
	// danh sách ngoại lệ.
	rows, err := tx.QueryContext(ctx, `
		WITH pick AS (
			SELECT cmd.command_id, cmd.state = 'pending' AS fresh, cmd.last_activity_at AS waited_since
			FROM agent_command cmd JOIN agent a USING (agent_id)
			WHERE cmd.agent_id = $2 AND `+sendableCommand+`
			ORDER BY fresh DESC, waited_since, cmd.command_id LIMIT $3 FOR UPDATE OF cmd
		), taken AS (
			UPDATE agent_command c SET state = 'sent', sent_at = COALESCE(c.sent_at, $1), last_activity_at = $1
			FROM pick WHERE c.command_id = pick.command_id
			RETURNING c.command_id, c.kind, c.scan_mode, c.item_id, c.expires_at, pick.fresh, pick.waited_since
		)
		SELECT t.command_id, t.kind, t.scan_mode, COALESCE(t.item_id, ''), x.sha256, t.expires_at
		FROM taken t LEFT JOIN agent_file_exception x ON x.command_id = t.command_id
		ORDER BY t.fresh DESC, t.waited_since, t.command_id`, now, agentID, contract.MaxFetchedCommands)
	if err != nil {
		return nil, fmt.Errorf("chuyển lệnh sang đã gửi: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var commands []*uplink.Command
	for rows.Next() {
		var id uuid.UUID
		var kind, mode, itemID string
		var sum []byte
		var expires time.Time
		if err := rows.Scan(&id, &kind, &mode, &itemID, &sum, &expires); err != nil {
			return nil, fmt.Errorf("đọc lệnh đã gửi: %w", err)
		}
		command := &uplink.Command{
			CommandId:       id.String(),         // Khoá bỏ trùng trên Agent.
			ExpiresAtUnixMs: expires.UnixMilli(), // Agent không bắt đầu làm sau giờ này.
		}
		if kind == contract.CommandKindRestore {
			command.Body = &uplink.Command_Restore{Restore: &uplink.RestoreCommand{
				ItemId: itemID, // Mục trong khu cách ly của Agent.
				Sha256: sum,    // Agent không khôi phục khi tệp đang giữ có nội dung khác.
			}}
		} else {
			command.Body = &uplink.Command_Scan{Scan: &uplink.ScanCommand{
				Mode: scanModeProto(mode), // Kiểu quét người dùng chọn.
			}}
		}
		commands = append(commands, command)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt lệnh đã gửi: %w", err)
	}
	return commands, nil
}

// commandsWaiting báo Agent có lệnh gửi được không, để Gateway biết có cần gọi
// FetchCommands sau khi mở phiên hoặc sau một báo cáo policy.
//
// Tham số:
//   - tx:      giao dịch của bên gọi, sau khi đã lưu khả năng và tình trạng policy mới
//     của Agent: lệnh khôi phục chỉ gửi được khi Agent báo đang dùng đúng ngoại lệ.
//   - agentID: bản cài của phiên.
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
