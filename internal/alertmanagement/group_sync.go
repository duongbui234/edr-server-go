package alertmanagement

// Bản chép cây nhóm của Agent Management (06.19 mục 20, Đ13). Quy tắc theo nhóm xét trên bản chép này, nên Agent
// Management dừng không làm cảnh báo bị mất hay đường nhận bị chậm.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	agents "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

const (
	// peerAgentManagement là tên đường gọi trong email_link và là thực thể edr.integration của cảnh báo.
	peerAgentManagement = "agent-management"
	// groupSyncTimeout là hạn của một lời gọi GetGroupDirectory.
	groupSyncTimeout = 5 * time.Second
)

// WithGroupDirectory gắn client hỏi cây nhóm của Agent Management. Không gắn (chưa khai địa chỉ) thì không đồng bộ:
// quy tắc theo nhóm chờ và sau 15 phút có cảnh báo hệ thống.
func WithGroupDirectory(client am.GroupDirectoryServiceClient) StoreOption {
	return func(o *storeOptions) { o.directory = client }
}

// SyncGroups hỏi Agent Management một lần rồi chép câu trả lời, đánh dấu quy tắc có nhóm vừa mất và ghi tình trạng
// đường gọi.
//
// Trả true khi câu trả lời của chính lần hỏi này đã vào kho: chỉ khi đó bản chép chắc chắn mới hơn lúc bắt đầu hỏi.
// Trả false, nil khi chưa khai địa chỉ, hoặc một lần đồng bộ khác vừa chen vào. Trả lỗi khi không hỏi được, câu trả
// lời sai hay không ghi được; khi đó bản chép giữ nguyên.
func (s *Store) SyncGroups(ctx context.Context) (bool, error) {
	if s.directory == nil {
		// Chưa khai cũng là đường hỏng: nếu không, quy tắc theo nhóm chờ mãi mà không ai biết.
		return false, linkResult(ctx, s.db, peerAgentManagement, false, s.now())
	}
	applied, err := s.fetchGroups(ctx)
	// ctx bị huỷ là tiến trình đang dừng hay người gọi đã bỏ đi, không phải đường gọi hỏng.
	if err != nil && ctx.Err() == nil {
		return false, errors.Join(err, linkResult(ctx, s.db, peerAgentManagement, false, s.now()))
	}
	return applied, err
}

// directory là một câu trả lời đã kiểm, tách thành bốn mảng song song của câu upsert_groups.
type directory struct {
	ids     []uuid.UUID // group_id.
	names   []string    // Tên.
	parents []string    // Nhóm cha; rỗng ở nhóm gốc.
	deleted []bool      // Đã xoá.
}

// parseDirectory kiểm câu trả lời out của lần hỏi gửi dấu known. Trả lỗi khi câu trả lời không dùng được: nói "không
// đổi" trong khi chưa có bản nào, ID sai, hay danh sách đầy đủ thiếu nhóm gốc (kho trống hay sai), để không đánh dấu
// mọi nhóm là mất.
func parseDirectory(out *am.GetGroupDirectoryResponse, known string) (directory, error) {
	var d directory
	if out.GetUnchanged() {
		if known == "" {
			return d, errors.New("câu trả lời \"không đổi\" khi chưa có bản chép nào")
		}
		return d, nil
	}
	root := false
	for _, g := range out.GetGroups() {
		id, err := uuid.Parse(g.GetGroupId())
		if err != nil {
			return d, fmt.Errorf("group_id không phải UUID: %w", err)
		}
		if parent := g.GetParentId(); parent != "" && uuid.Validate(parent) != nil {
			return d, fmt.Errorf("nhóm %s có nhóm cha không phải UUID", id)
		}
		root = root || id.String() == agents.RootGroupID && !g.GetDeleted()
		d.ids = append(d.ids, id)
		d.names = append(d.names, g.GetName())
		d.parents = append(d.parents, g.GetParentId())
		d.deleted = append(d.deleted, g.GetDeleted())
	}
	if !root {
		return d, errors.New("danh sách nhóm thiếu nhóm gốc")
	}
	return d, nil
}

// fetchGroups là một lần hỏi và chép, cùng giá trị trả về với SyncGroups.
func (s *Store) fetchGroups(ctx context.Context) (bool, error) {
	var (
		known    string       // Dấu của bản đang giữ, để Agent Management khỏi trả khi không đổi.
		syncedAt sql.NullTime // Lần chép trước; đổi trong lúc hỏi nghĩa là lần khác đã chen vào.
	)
	if err := s.db.QueryRowContext(ctx, `SELECT fingerprint, synced_at FROM group_sync WHERE id = 1`).Scan(&known, &syncedAt); err != nil {
		return false, fmt.Errorf("đọc lần đồng bộ cây nhóm trước: %w", err)
	}
	callCtx, cancel := context.WithTimeout(ctx, groupSyncTimeout)
	defer cancel()
	out, err := s.directory.GetGroupDirectory(callCtx, &am.GetGroupDirectoryRequest{KnownFingerprint: known},
		grpc.MaxCallRecvMsgSize(agents.MaxGroupDirectoryBytes)) // Cây đầy vượt trần 4 MiB mặc định.
	if err != nil {
		return false, fmt.Errorf("hỏi cây nhóm của Agent Management: %w", err)
	}
	tree, err := parseDirectory(out, known)
	if err != nil {
		return false, err
	}
	var (
		applied bool  // Câu trả lời này đã được chép.
		gone    int64 // Số quy tắc vừa thấy mất nhóm.
	)
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		// Khoá dòng duy nhất xếp hàng các lần chép, kể cả của bản Alert Management khác. Lần khác đã chép trong lúc hỏi
		// thì bỏ câu trả lời này: nó có thể cũ hơn, và chép đè sẽ đánh dấu nhầm một nhóm vừa tạo là mất.
		if err := tx.QueryRowContext(ctx,
			`SELECT synced_at IS NOT DISTINCT FROM $1::timestamptz FROM group_sync WHERE id = 1 FOR UPDATE`, syncedAt).Scan(&applied); err != nil {
			return fmt.Errorf("khoá lần đồng bộ cây nhóm: %w", err)
		}
		if applied {
			if !out.GetUnchanged() {
				if err := copyGroups(ctx, tx, tree); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE group_sync SET fingerprint = $1, synced_at = $2 WHERE id = 1`,
				out.GetFingerprint(), s.now()); err != nil {
				return fmt.Errorf("ghi lần đồng bộ cây nhóm: %w", err)
			}
		}
		// -- name: mark_gone_rules. Ở mọi lượt, kể cả khi cây không đổi: bắt quy tắc vừa lưu đúng lúc nhóm bị xoá (Đ15).
		result, err := tx.ExecContext(ctx, `
			UPDATE email_rule r SET group_gone_at = $1, notice_pending = true
			FROM group_node n
			WHERE n.group_id = r.group_id AND (n.deleted OR n.missing) AND r.deleted_at IS NULL AND r.group_gone_at IS NULL`, s.now())
		if err != nil {
			return fmt.Errorf("đánh dấu quy tắc mất nhóm: %w", err)
		}
		if gone, err = result.RowsAffected(); err != nil {
			return fmt.Errorf("đánh dấu quy tắc mất nhóm: %w", err)
		}
		// -- name: restore_rules. Nhóm quay lại: quy tắc khớp như trước, bỏ thư báo chưa đi.
		if _, err := tx.ExecContext(ctx, `
			UPDATE email_rule r SET group_gone_at = NULL, notice_pending = false
			FROM group_node n
			WHERE n.group_id = r.group_id AND NOT n.deleted AND NOT n.missing AND r.group_gone_at IS NOT NULL`); err != nil {
			return fmt.Errorf("khôi phục quy tắc có nhóm quay lại: %w", err)
		}
		return linkResult(ctx, tx, peerAgentManagement, true, s.now())
	})
	if err != nil {
		return false, err
	}
	if gone > 0 {
		s.log.WarnContext(ctx, "nhóm của quy tắc email không còn, người nhận sẽ được báo", slog.Int64("rules", gone))
		s.wakeDelivery()
	}
	return applied, nil
}

// copyGroups ghi một danh sách đầy đủ vào group_node trong giao dịch tx. Không xoá dòng nào: sự kiện cũ còn mang nhóm
// đã xoá, và thư báo cần tên của nó.
func copyGroups(ctx context.Context, tx *sql.Tx, d directory) error {
	// -- name: upsert_groups. Nhóm đã xoá mất cha ở bên kia thì giữ cha cuối; có trong danh sách là còn.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO group_node (group_id, name, parent_id, deleted)
		SELECT u.id, u.name, nullif(u.parent, '')::uuid, u.deleted
		FROM unnest($1::uuid[], $2::text[], $3::text[], $4::boolean[]) AS u (id, name, parent, deleted)
		ON CONFLICT (group_id) DO UPDATE SET name = EXCLUDED.name,
		  parent_id = coalesce(EXCLUDED.parent_id, group_node.parent_id),
		  deleted = EXCLUDED.deleted, missing = false`, d.ids, d.names, d.parents, d.deleted); err != nil {
		return fmt.Errorf("chép cây nhóm: %w", err)
	}
	// -- name: mark_missing_groups
	if _, err := tx.ExecContext(ctx,
		`UPDATE group_node SET missing = true WHERE NOT (group_id = ANY ($1::uuid[])) AND NOT missing`, d.ids); err != nil {
		return fmt.Errorf("đánh dấu nhóm không còn trong cây: %w", err)
	}
	return nil
}
