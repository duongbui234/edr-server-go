package agentmanagement

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Đổi tên, dời và xoá nhóm (LLD 9.3 mục 22). Cả ba đi qua editGroupTree và dùng chung mã lỗi:
// PERMISSION_DENIED khi không phải Administrator có phạm vi toàn bộ; INVALID_ARGUMENT khi ID hay tên sai
// khuôn; NOT_FOUND khi nhóm không có hoặc đã xoá; FAILED_PRECONDITION với GROUP_ROOT_FIXED ở nhóm gốc và
// GROUP_CHANGED khi revision cũ; UNAVAILABLE khi kho hoặc kiểm toán không ghi được, lúc đó không gì đổi.

// RenameAgentGroup đổi tên nhóm. Sự kiện, cảnh báo, token và lệnh chỉ lưu ID nhóm nên hiện tên mới ngay.
// Tên không đổi thì thành công mà không ghi gì. Thêm lỗi ALREADY_EXISTS GROUP_NAME_CONFLICT khi tên đang
// dùng ở nhóm khác.
func (s *policyService) RenameAgentGroup(ctx context.Context, req *am.RenameAgentGroupRequest) (*am.RenameAgentGroupResponse, error) {
	editor, err := s.authorizeEdit(ctx, req.GetActor(), auditGroupRename, req.GetGroupId(), false)
	if err != nil {
		return nil, err
	}
	name, ok := validGroupName(req.GetName())
	if !ok {
		return nil, adminInvalid()
	}
	out := &am.RenameAgentGroupResponse{}
	err = editGroupTree(ctx, s.db, s.gate, false, func(tx *sql.Tx, tree groupTree) error {
		node, err := editedNode(tree, editor.group, req.GetExpectedRevision())
		if err != nil {
			return err
		}
		if node.name == name {
			out.Group = groupProto(node, node.parent)
			return nil
		}
		for _, other := range tree { // Khoá cây đang giữ, nên không ai thêm được tên này sau phép kiểm.
			if other.name == name {
				return groupNameConflict()
			}
		}
		before := node.name
		if err := node.update(ctx, tx, name, node.parent); err != nil {
			return err
		}
		out.Group = groupProto(node, node.parent)
		return writeTreeAudit(ctx, tx, s.audit, editor.event, treeAuditDetails{NameBefore: before, NameAfter: name})
	})
	if err != nil {
		return nil, s.editFailed(ctx, editor, err)
	}
	return out, nil
}

// MoveAgentGroup dời cả nhánh sang nhóm cha mới, tính lại policy đích của nhánh như lúc lưu policy (LLD
// 9.3 mục 22.2). dry_run thì chỉ trả ảnh hưởng, gồm số Máy sẽ nâng cấp khi chỗ mới có đích khác (06.21 mục 6.2). Đã nằm
// đúng chỗ thì thành công mà không ghi gì. Dời không đổi ai được xem gì (Đ13).
//
// Thêm lỗi FAILED_PRECONDITION: GROUP_CYCLE khi nhóm cha mới nằm trong chính nhánh; GROUP_TOO_DEEP khi
// nhánh sau khi dời quá 5 tầng; POLICY_TOO_MANY_ENTRIES, POLICY_TOO_LARGE khi chỗ mới làm vượt trần, như overLimit;
// POLICY_IMPACT_CHANGED khi có nhóm mất giá trị mà danh sách chưa được xác nhận.
func (s *policyService) MoveAgentGroup(ctx context.Context, req *am.MoveAgentGroupRequest) (*am.MoveAgentGroupResponse, error) {
	editor, err := s.authorizeEdit(ctx, req.GetActor(), auditGroupMove, req.GetGroupId(), req.GetDryRun())
	if err != nil {
		return nil, err
	}
	parent, err := parseMachineID(req.GetNewParentId())
	if err != nil {
		return nil, err
	}
	out := &am.MoveAgentGroupResponse{Impact: &am.PolicyImpact{}}
	var changed []uuid.UUID // Các nhóm có policy đích đổi, để báo Agent sau commit.
	err = editGroupTree(ctx, s.db, s.gate, editor.dryRun, func(tx *sql.Tx, tree groupTree) error {
		node, err := editedNode(tree, editor.group, req.GetExpectedRevision())
		if err != nil {
			return err
		}
		switch {
		case tree[parent] == nil:
			return adminNotFound()
		case tree.contains(node.id, parent):
			return groupRefused(contract.GroupCycle, "Nhóm cha mới nằm trong chính nhánh đang dời.")
		case tree.depth(parent)+tree.height(node.id) > contract.MaxGroupDepth:
			return groupRefused(contract.GroupTooDeep, "Nhánh sau khi dời quá số tầng cho phép.")
		}
		before := node.parent
		if before != parent {
			node.parent = parent
			plan, err := tree.plan()
			if err != nil {
				return err
			}
			if out.Impact, err = plan.impact(ctx, tx); err != nil {
				return err
			}
			// Nhánh vừa rơi vào dưới một đích khác thì Máy trong đó tự nâng cấp, nên người dời phải thấy số Máy trước.
			if out.Impact.Upgrade, err = plan.movedUpgradeImpact(ctx, tx); err != nil || editor.dryRun {
				return err
			}
			if err := plan.confirmed(req.GetConfirmedLosses()); err != nil {
				return err
			}
			if err := node.update(ctx, tx, node.name, parent); err != nil {
				return err
			}
			if err := plan.write(ctx, tx, nil, contract.PolicyOriginGroupMove, editor.by, s.jitter); err != nil {
				return err
			}
			details := treeAuditDetails{
				ParentBefore: before.String(), ParentAfter: parent.String(), Groups: &out.Impact.Groups, Machines: &out.Impact.Machines,
			}
			if up := out.Impact.Upgrade; up != nil {
				details.UpgradeMachines, details.DowngradeMachines = &up.Upgrade, &up.Downgrade
			}
			if err := writeTreeAudit(ctx, tx, s.audit, editor.event, details); err != nil {
				return err
			}
			if err := s.auditLosses(ctx, tx, editor.event, plan.losses); err != nil {
				return err
			}
			changed = plan.changed
		}
		if !editor.dryRun {
			out.Group = groupProto(node, parent)
		}
		return nil
	})
	if err != nil {
		return nil, s.editFailed(ctx, editor, err)
	}
	s.notices.groupsChanged(changed)
	return out, nil
}

// DeleteAgentGroup xoá một nhóm không còn Máy hiện hành, nhóm con hay token còn hiệu lực (LLD 9.3 mục
// 22.3). Dòng nhóm được giữ để dữ liệu cũ còn tên; các dòng policy đích bị xoá, còn lịch và danh sách riêng nhường
// chỗ cho một phiên bản trống để nhóm có được khôi phục về sau cũng không mang theo.
//
// Thêm lỗi FAILED_PRECONDITION GROUP_NOT_EMPTY, kèm ba con số machines, children, tokens trong metadata
// của ErrorInfo.
func (s *policyService) DeleteAgentGroup(ctx context.Context, req *am.DeleteAgentGroupRequest) (*am.DeleteAgentGroupResponse, error) {
	editor, err := s.authorizeEdit(ctx, req.GetActor(), auditGroupDelete, req.GetGroupId(), false)
	if err != nil {
		return nil, err
	}
	err = editGroupTree(ctx, s.db, s.gate, false, func(tx *sql.Tx, tree groupTree) error {
		node, err := editedNode(tree, editor.group, req.GetExpectedRevision())
		if err != nil {
			return err
		}
		if err := refuseInUse(ctx, tx, node.id); err != nil {
			return err
		}
		if node.own.isSet() {
			if err := tree.saveVersions(ctx, tx, []policyEdit{{group: node.id, origin: contract.PolicyOriginGroupDelete}}, editor.by); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM agent_group_policy_target WHERE group_id = $1`, node.id); err != nil {
			return fmt.Errorf("xoá policy đích của nhóm: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM agent_group_list_target WHERE group_id = $1`, node.id); err != nil {
			return fmt.Errorf("xoá policy đích của hai danh sách: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM agent_group_version_target WHERE group_id = $1`, node.id); err != nil {
			return fmt.Errorf("xoá phiên bản đích của nhóm: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE agent_group SET deleted_at = statement_timestamp() WHERE group_id = $1`, node.id); err != nil {
			return fmt.Errorf("đánh dấu nhóm đã xoá: %w", err)
		}
		return writeTreeAudit(ctx, tx, s.audit, editor.event, treeAuditDetails{Name: node.name, ParentID: node.parent.String()})
	})
	if err != nil {
		return nil, s.editFailed(ctx, editor, err)
	}
	return &am.DeleteAgentGroupResponse{}, nil
}

// editedNode trả nhóm sẽ sửa sau các phép kiểm chung của đổi tên, dời và xoá.
//
// Tham số:
//   - id:       nhóm trong yêu cầu.
//   - revision: revision người dùng đang xem.
//
// Trả GROUP_ROOT_FIXED ở nhóm gốc, NOT_FOUND khi không có hoặc đã xoá, GROUP_CHANGED khi có người vừa đổi
// tên hoặc dời.
func editedNode(tree groupTree, id uuid.UUID, revision int32) (*groupNode, error) {
	node := tree[id]
	switch {
	case id == rootGroupID:
		return nil, rootFixed()
	case node == nil:
		return nil, adminNotFound()
	case node.revision != revision:
		return nil, groupRefused(contract.GroupChanged, "Nhóm vừa được đổi tên hoặc dời.")
	}
	return node, nil
}

// update ghi tên và nhóm cha mới của nhóm n rồi tăng revision, để người đang xem dữ liệu cũ không sửa đè.
// Cập nhật cả n trong bộ nhớ. Trả lỗi database.
func (n *groupNode) update(ctx context.Context, tx *sql.Tx, name string, parent uuid.UUID) error {
	if err := tx.QueryRowContext(ctx, `
		UPDATE agent_group SET name = $2, parent_id = $3, revision = revision + 1 WHERE group_id = $1
		RETURNING revision`, n.id, name, parent).Scan(&n.revision); err != nil {
		return fmt.Errorf("ghi tên và nhóm cha: %w", err)
	}
	n.name, n.parent = name, parent
	return nil
}

// refuseInUse trả TRIAL_GROUP_IN_USE khi nhóm đang là nhóm thử bộ nhận diện, và GROUP_NOT_EMPTY khi nhóm còn Máy hiện hành, nhóm con hoặc token còn hiệu lực; nil khi
// xoá được.
//
// Khoá dòng nhóm bằng FOR UPDATE trước rồi mới đếm bằng câu riêng: các lượt đăng ký đang chạy vào nhóm
// giữ FOR KEY SHARE, nên phép đếm chờ chúng xong và thấy Máy vừa thêm. Lượt đăng ký tới sau thì chờ ở đây
// rồi đọc thấy nhóm đã xoá.
func refuseInUse(ctx context.Context, tx *sql.Tx, id uuid.UUID) error {
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM agent_group WHERE group_id = $1 FOR UPDATE`, id); err != nil {
		return fmt.Errorf("khoá nhóm sẽ xoá: %w", err)
	}
	// Nhóm chọn cho lần phát hành kế tiếp, hay đang thử một bản (06.20 mục 27.1). Bản đã ra mọi Máy thì nhóm đó xoá được. Đọc
	// sau khi có khoá: lần chọn nhóm thử đang chạy giữ FOR KEY SHARE, nên phép đọc này thấy nó.
	var trial bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM content_rollout WHERE trial_group_id = $1)
		    OR EXISTS (SELECT 1 FROM content_release WHERE stage = 'trial' AND trial_group_id = $1)`, id).Scan(&trial); err != nil {
		return fmt.Errorf("xem nhóm có đang dùng để thử: %w", err)
	}
	if trial {
		return groupRefused(contract.TrialGroupInUse, "Nhóm này đang dùng để thử bộ nhận diện. Chọn nhóm thử khác trước.")
	}
	var machines, children, tokens int
	if err := tx.QueryRowContext(ctx, `
		SELECT (SELECT count(*) FROM agent WHERE group_id = $1 AND lifecycle IN ('active', 'lost')),
		       (SELECT count(*) FROM agent_group WHERE parent_id = $1 AND deleted_at IS NULL),
		       (SELECT count(*) FROM enrollment_token t WHERE t.group_id = $1 AND `+usableToken+`)`, id).Scan(&machines, &children, &tokens); err != nil {
		return fmt.Errorf("đếm những gì còn trong nhóm: %w", err)
	}
	if machines+children+tokens == 0 {
		return nil
	}
	return rpcerr.NewMetadata(codes.FailedPrecondition, contract.Domain, contract.GroupNotEmpty, "Nhóm còn Máy, nhóm con hoặc token còn hiệu lực.",
		map[string]string{"machines": strconv.Itoa(machines), "children": strconv.Itoa(children), "tokens": strconv.Itoa(tokens)})
}

// usableToken chọn token còn đăng ký được. Câu dùng nó phải đặt tên enrollment_token là t.
const usableToken = `t.revoked_at IS NULL AND t.used_count < t.max_uses AND t.expires_at > statement_timestamp()` // #nosec G101 -- Điều kiện SQL, không phải bí mật.
