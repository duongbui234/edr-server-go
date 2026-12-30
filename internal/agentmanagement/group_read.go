package agentmanagement

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
)

// GetGroupTree trả mọi nhóm đang dùng trong phạm vi người xem, số Máy theo trạng thái áp dụng của từng
// nhóm, và tên các nhóm xoá trong 460 ngày (LLD 9.3 mục 23.2). Cả ba phần đọc từ một ảnh chụp, nên số Máy
// khớp với cây đang hiện.
//
// Lỗi: PERMISSION_DENIED khi sai vai trò; UNAVAILABLE khi không đọc được kho.
func (s *policyService) GetGroupTree(ctx context.Context, req *am.GetGroupTreeRequest) (*am.GetGroupTreeResponse, error) {
	scope, err := authorizeMachineRead(ctx, req.GetActor()) // Ba vai trò cùng xem nhóm (Đ12).
	if err != nil {
		return nil, err
	}
	out := &am.GetGroupTreeResponse{}
	err = readSnapshot(ctx, s.db, func(tx *sql.Tx) error {
		tree, err := loadGroupTree(ctx, tx)
		if err != nil {
			return err
		}
		nodes := make(map[uuid.UUID]*am.GroupNode, len(tree))
		for _, id := range tree.sortedIDs() {
			if !scope.contains(id) {
				continue
			}
			nodes[id] = &am.GroupNode{Group: groupProto(tree[id], tree.visibleParent(scope, id)), HasOwnPolicy: tree[id].own.isSet()}
			out.Groups = append(out.Groups, nodes[id])
		}
		if err := s.countMachines(ctx, tx, scope, nodes); err != nil {
			return err
		}
		if err := countUpgrades(ctx, tx, scope, nodes); err != nil { // Chỉ nhóm có đích mới có số (06.21 mục 5.2).
			return err
		}
		out.Deleted, err = deletedGroups(ctx, tx, scope)
		return err
	})
	if err != nil {
		return nil, s.unavailable(ctx, "đọc cây nhóm", err)
	}
	return out, nil
}

// countMachines điền số Máy hiện hành theo trạng thái áp dụng vào từng nhóm của nodes. Phép tính online
// và trạng thái là hai đoạn SQL dùng chung với trang Máy, nên hai trang không đếm khác nhau.
//
// Tham số:
//   - tx:    ảnh chụp đã đọc cây.
//   - scope: phạm vi người xem, lọc ngay trong câu đọc.
//   - nodes: các nhóm sẽ trả; nhóm không có Máy giữ nguyên các số 0.
func (s *policyService) countMachines(ctx context.Context, tx *sql.Tx, scope adminScope, nodes map[uuid.UUID]*am.GroupNode) error {
	rows, err := tx.QueryContext(ctx, machinePresenceClock+`
		SELECT a.group_id, count(*),
		       count(*) FILTER (WHERE ps.policy_state = $6),
		       count(*) FILTER (WHERE ps.policy_state = $7),
		       count(*) FILTER (WHERE pl.policy_slow),
		       count(*) FILTER (WHERE ps.policy_state = $8),
		       count(*) FILTER (WHERE ps.policy_state = $9)
		FROM agent a`+machineConnectionJoin+machinePolicyJoin+`
		WHERE a.lifecycle IN ('active', 'lost') AND ($4 OR a.group_id = ANY($5::uuid[]))
		GROUP BY a.group_id`,
		s.now(), agentpresencecontract.SilenceTimeout.Seconds(), s.lostAfter.Seconds(), scope.all, scope.groups,
		contract.PolicyApplied, contract.PolicyPending, contract.PolicyFailed, contract.PolicyUnsupported)
	if err != nil {
		return fmt.Errorf("đếm Máy theo nhóm: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id uuid.UUID
		var count am.GroupNode
		if err := rows.Scan(&id, &count.Machines, &count.Applied, &count.Pending, &count.Slow, &count.Failed, &count.Unsupported); err != nil {
			return fmt.Errorf("đọc số Máy của một nhóm: %w", err)
		}
		// Máy nằm trong nhóm đã xoá chỉ có khi vừa lùi bản; lần khởi động sau khôi phục nhóm đó (mục 20.2).
		if node := nodes[id]; node != nil {
			node.Machines, node.Applied, node.Pending = count.Machines, count.Applied, count.Pending
			node.Slow, node.Failed, node.Unsupported = count.Slow, count.Failed, count.Unsupported
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("duyệt số Máy theo nhóm: %w", err)
	}
	return nil
}

// deletedGroups trả các nhóm xoá trong contract.DeletedGroupMemory gần nhất mà scope được thấy, mới xoá
// trước. Trang có dữ liệu cũ dùng nó để hiện tên. Nhóm cha để trống: nhóm đã xoá không còn chỗ trên cây.
func deletedGroups(ctx context.Context, tx *sql.Tx, scope adminScope) ([]*am.AgentGroup, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT `+groupColumns+`, g.deleted_at FROM agent_group g
		WHERE g.deleted_at > statement_timestamp() - make_interval(secs => $1) AND ($2 OR g.group_id = ANY($3::uuid[]))
		ORDER BY g.deleted_at DESC, g.group_id`, contract.DeletedGroupMemory.Seconds(), scope.all, scope.groups)
	if err != nil {
		return nil, fmt.Errorf("đọc nhóm đã xoá: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []*am.AgentGroup
	for rows.Next() {
		node := &groupNode{}
		var parent uuid.NullUUID // Không dùng; có mặt vì groupColumns đọc nó.
		var deleted sql.NullTime
		if err := rows.Scan(&node.id, &node.name, &node.created, &parent, &node.revision, &deleted); err != nil {
			return nil, fmt.Errorf("đọc một nhóm đã xoá: %w", err)
		}
		group := groupProto(node, uuid.Nil)
		group.DeletedAt = timestamppb.New(deleted.Time)
		out = append(out, group)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt nhóm đã xoá: %w", err)
	}
	return out, nil
}
