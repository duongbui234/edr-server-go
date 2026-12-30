package agentmanagement

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// treeRepairWait là hạn của bước tự sửa lúc khởi động: đủ cho một lượt chờ khoá treeWait và ghi lại cây
// 1.000 nhóm, mà PostgreSQL chậm cũng không giữ dịch vụ khỏi mở cổng lâu hơn thế.
const treeRepairWait = 2 * treeWait

// RepairGroupTree sửa hai thứ mà Agent Management bản cũ có thể để lại khi lùi bản rồi nâng lại (LLD 9.3
// mục 20.2), trong một giao dịch giữ khoá cây:
//
//  1. Nhóm đã xoá mà lại có Máy hiện hành hoặc token còn hiệu lực thì được khôi phục.
//  2. Policy đích của cả cây ở mọi mục được tính lại: thêm dòng thiếu, sửa dòng lệch, xoá dòng của nhóm đã xoá.
//     Nhóm vượt trần số mục vì bị dời thì giữ policy đích cũ, được đánh dấu và ghi log; các nhóm khác vẫn được sửa
//     (LLD 9.4 mục 4.4).
//
// Run gọi trước khi mở cổng. Cây đang đúng thì không ghi gì. Trả lỗi khi kho hoặc kiểm toán lỗi, lúc đó
// không gì đổi; bên gọi ghi log rồi vẫn khởi động, vì phiên, sự kiện và lệnh không phụ thuộc bước này.
//
// Tham số:
//   - db:       pool role runtime.
//   - recorder: ghi agent_group.restore với người thực hiện là hệ thống.
//   - jitter:   khoảng chờ ngẫu nhiên đang cấu hình; khác giá trị đã ghi thì nội dung phiên bản đích được ghi lại, còn
//     lúc quyết định giữ nguyên.
func RepairGroupTree(ctx context.Context, db *sql.DB, recorder *audit.Recorder, jitter time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, treeRepairWait)
	defer cancel()
	// Chưa có lời gọi nào khác trong tiến trình nên hàng chờ riêng là đủ; tiến trình khác vẫn xếp sau
	// khoá PostgreSQL.
	return editGroupTree(ctx, db, newTreeGate(), false, func(tx *sql.Tx, tree groupTree) error {
		lost, err := deletedGroupsInUse(ctx, tx)
		if err != nil {
			return err
		}
		event := audit.Event{ActorType: "system", ActorID: mtls.AgentManagement, RequestID: uuid.New()}
		for _, node := range lost {
			if err := restoreGroup(ctx, tx, recorder, event, tree, node); err != nil {
				return err
			}
		}
		plan, err := tree.plan()
		if err != nil {
			return err
		}
		if len(plan.over) > 0 {
			recorder.Logger().WarnContext(ctx, "có nhóm vượt trần số mục loại trừ và chặn, giữ policy đích cũ", "groups", len(plan.over))
		}
		// Bản cũ xoá nhóm mà không biết bảng này.
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM agent_group_list_target t USING agent_group g WHERE g.group_id = t.group_id AND g.deleted_at IS NOT NULL`); err != nil {
			return fmt.Errorf("xoá policy đích của nhóm đã xoá: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM agent_group_version_target t USING agent_group g WHERE g.group_id = t.group_id AND g.deleted_at IS NOT NULL`); err != nil {
			return fmt.Errorf("xoá phiên bản đích của nhóm đã xoá: %w", err)
		}
		return plan.writeTargets(ctx, tx, jitter)
	})
}

// deletedGroupsInUse trả các nhóm đã xoá mà lại có Máy hiện hành hoặc token còn hiệu lực, theo thứ tự ID
// để nhóm nào được giữ tên không phụ thuộc thứ tự đọc.
func deletedGroupsInUse(ctx context.Context, tx *sql.Tx) ([]*groupNode, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT `+groupColumns+`, g.policy_version FROM agent_group g
		WHERE g.deleted_at IS NOT NULL
		  AND (EXISTS (SELECT 1 FROM agent a WHERE a.group_id = g.group_id AND a.lifecycle IN ('active', 'lost'))
		       OR EXISTS (SELECT 1 FROM enrollment_token t WHERE t.group_id = g.group_id AND `+usableToken+`))
		ORDER BY g.group_id`)
	if err != nil {
		return nil, fmt.Errorf("tìm nhóm đã xoá còn được dùng: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []*groupNode
	for rows.Next() {
		node := &groupNode{}
		if err := rows.Scan(&node.id, &node.name, &node.created, &node.parent, &node.revision, &node.version); err != nil {
			return nil, fmt.Errorf("đọc nhóm đã xoá còn được dùng: %w", err)
		}
		out = append(out, node)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt nhóm đã xoá còn được dùng: %w", err)
	}
	return out, nil
}

// restoreGroup đưa node trở lại cây, thẳng dưới nhóm gốc chứ không về chỗ cũ: nhóm cha cũ có thể cũng đã
// xoá, hoặc nhánh đó nay đã đủ 5 tầng. Nhóm không mang theo gì: lúc xoá, lịch riêng đã nhường chỗ cho một phiên bản
// trống; còn hai danh sách và thiết đặt phiên bản đích thì bản cũ xoá nhóm mà không động tới, nên phải bỏ ở đây. Danh
// sách và đích cũ vẫn ở lịch sử. Thêm node vào tree để lần tính policy đích ngay sau đó thấy nó.
//
// Tham số:
//   - event: người thực hiện là hệ thống, chung ID cho cả lượt khởi động.
//   - tree:  các nhóm đang dùng, để biết tên cũ có bị nhóm khác dùng mất chưa.
//   - node:  nhóm đã xoá, tên và nhóm cha là giá trị cũ.
func restoreGroup(ctx context.Context, tx *sql.Tx, recorder *audit.Recorder, event audit.Event, tree groupTree, node *groupNode) error {
	details := treeAuditDetails{NameBefore: node.name, ParentBefore: node.parent.String(), ParentAfter: rootGroupID.String()}
	name := node.name
	for _, other := range tree {
		if other.name == name {
			// Cùng kiểu đuôi với migration 00025; cắt bớt để không quá MaxGroupNameLength.
			name = string([]rune(name)[:min(len([]rune(name)), 180)]) + " (" + node.id.String()[:8] + ")"
			break
		}
	}
	// Đổi tên trước rồi mới bỏ dấu đã xoá: chỉ mục tên chỉ tính nhóm đang dùng, nên làm ngược lại thì
	// trùng tên.
	if err := node.update(ctx, tx, name, rootGroupID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_group SET deleted_at = NULL, list_version = 0, agent_version_rev = 0 WHERE group_id = $1`, node.id); err != nil {
		return fmt.Errorf("khôi phục nhóm: %w", err)
	}
	// Dòng đích cũ có thể còn: đọc để lúc quyết định mới không lùi so với quyết định trước (06.21 mục 4.1).
	var stored versionTargetRow
	if err := tx.QueryRowContext(ctx, `
		SELECT `+versionTargetColumns+` FROM agent_group g
		LEFT JOIN agent_group_version_target vt ON vt.group_id = g.group_id WHERE g.group_id = $1`, node.id).Scan(stored.fields()...); err != nil {
		return fmt.Errorf("đọc phiên bản đích của nhóm khôi phục: %w", err)
	}
	node.versionStored = stored.stored()
	tree[node.id] = node
	details.NameAfter = name
	return writeTreeAudit(ctx, tx, recorder, operationEvent(event, auditGroupRestore, auditGroupObject, node.id.String()), details)
}
