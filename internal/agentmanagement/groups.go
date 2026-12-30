package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// ListAgentGroups trả trang nhóm theo quyền của actor trong req. ctx mang
// hạn RPC; lỗi khi actor, phân trang sai hoặc PostgreSQL không đọc được.
func (s *administrationService) ListAgentGroups(ctx context.Context, req *am.ListAgentGroupsRequest) (*am.ListAgentGroupsResponse, error) {
	scope, err := authorizeMachineRead(ctx, req.GetActor()) // Ba vai trò cùng xem nhóm (LLD 9.3 Đ12).
	if err != nil {
		return nil, err
	}
	const filter = "groups"
	n, after, err := adminPage(req.GetLimit(), req.GetCursor(), filter)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+groupColumns+`
		FROM agent_group g
		WHERE g.deleted_at IS NULL AND ($1 OR group_id = ANY($2::uuid[]))
		  AND ($3::timestamptz IS NULL OR created_at < $3 OR (created_at = $3 AND group_id > $4))
		ORDER BY created_at DESC, group_id
		LIMIT $5`, scope.all, scope.groups, after.pageStart(), after.ID, n+1)
	if err != nil {
		return nil, adminUnavailable()
	}
	defer func() { _ = rows.Close() }()
	out := &am.ListAgentGroupsResponse{}
	for rows.Next() {
		group, err := scanGroup(rows)
		if err != nil {
			return nil, adminUnavailable()
		}
		if len(out.Items) == n {
			last := out.Items[n-1]
			out.NextCursor = nextAdminCursor(last.CreatedAt.AsTime(), last.GroupId, filter)
			break
		}
		out.Items = append(out.Items, group)
	}
	// Đóng trước khi đọc cây: còn mở thì lời gọi này giữ một kết nối trong lúc xin thêm một kết nối nữa, và vài
	// lời gọi cùng lúc là khoá chết cả pool.
	if errors.Join(rows.Err(), rows.Close()) != nil {
		return nil, adminUnavailable()
	}
	if hideParents(ctx, s.db, scope, out.Items) != nil {
		return nil, adminUnavailable()
	}
	return out, nil
}

// hideParents thay parent_id của từng nhóm bằng nhóm phía trên gần nhất mà người xem được thấy, rỗng khi
// không có (LLD 9.3 mục 23.2). Thiếu bước này thì người giới hạn nhóm biết ID của nhóm ngoài phạm vi, và
// Console không dựng được cây vì nhóm cha không có trong danh sách.
//
// Tham số:
//   - db:     nơi đọc cây, cùng ảnh chụp với groups khi bên gọi có giao dịch.
//   - groups: nhóm đang dùng, parent_id là nhóm cha thật; sửa tại chỗ.
//
// Người có phạm vi toàn bộ thấy mọi nhóm cha nên không đọc gì. Trả lỗi database.
func hideParents(ctx context.Context, db treeReader, scope adminScope, groups []*am.AgentGroup) error {
	if scope.all || len(groups) == 0 {
		return nil
	}
	tree, err := loadGroupParents(ctx, db)
	if err != nil {
		return err
	}
	for _, group := range groups {
		group.ParentId = ""
		if parent := tree.visibleParent(scope, uuid.MustParse(group.GetGroupId())); parent != uuid.Nil {
			group.ParentId = parent.String()
		}
	}
	return nil
}

// CreateAgentGroup thêm nhóm từ req dưới parent_id, rỗng là nhóm gốc để API Gateway bản cũ vẫn gọi được.
// Tạo nhóm cần phạm vi toàn bộ vì nhóm mới chưa thể nằm trong danh sách đã cấp. Trả nhóm hoặc lỗi được
// chuẩn hoá: như createGroup, thêm FORBIDDEN và INVALID_REQUEST khi parent_id sai dạng. Lần bị từ chối có một
// dòng kiểm toán thất bại, trừ khi yêu cầu sai khuôn; không ghi được dòng đó thì vẫn từ chối.
func (s *administrationService) CreateAgentGroup(ctx context.Context, req *am.CreateAgentGroupRequest) (*am.CreateAgentGroupResponse, error) {
	scope, event, err := authorizeAgentActor(ctx, req.GetActor())
	if err != nil {
		return nil, err // Actor sai khuôn thì không biết ai để ghi kiểm toán.
	}
	if req.GetActor().GetRole() != iam.RoleAdministrator || !scope.all {
		return nil, s.refuseCreate(ctx, event, adminForbidden())
	}
	parent := rootGroupID
	if req.GetParentId() != "" {
		if parent, err = parseMachineID(req.GetParentId()); err != nil { // Cùng dạng UUID với mọi ID nhận từ API.
			return nil, err
		}
	}
	group, err := s.createGroup(ctx, req.GetName(), parent, event, false)
	if err != nil {
		return nil, s.refuseCreate(ctx, event, err)
	}
	return &am.CreateAgentGroupResponse{Group: group}, nil
}

// refuseCreate ghi một dòng kiểm toán thất bại cho lần tạo nhóm bị từ chối, rồi trả nguyên err. Lỗi kho
// không phải là từ chối và yêu cầu sai khuôn chưa phải là một thao tác, nên không ghi. event là người
// thực hiện và ID yêu cầu.
func (s *administrationService) refuseCreate(ctx context.Context, event audit.Event, err error) error {
	if reason := rpcerr.Reason(err); reason != contract.ServiceUnavailable && reason != iam.InvalidRequest {
		event = operationEvent(event, auditGroupCreate, auditGroupObject, "") // Chưa có nhóm nào để ghi ID.
		event.Outcome, event.ReasonCode = "failure", reason
		_ = s.audit.Record(ctx, s.db, event) // Recorder đã ghi log và số đo; quyết định từ chối giữ nguyên.
	}
	return err
}

// validGroupName bỏ khoảng trắng hai đầu và kiểm tên nhóm. Trả false khi rỗng, quá dài hoặc có ký tự
// PostgreSQL không nhận.
func validGroupName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	return name, name != "" && utf8.ValidString(name) && !strings.ContainsRune(name, 0) &&
		utf8.RuneCountInString(name) <= contract.MaxGroupNameLength
}

// createGroup thêm nhóm name dưới parent cùng dòng policy đích và kiểm toán, trong một giao dịch xếp sau
// mọi thay đổi cây khác (LLD 9.3 mục 22.1).
//
// Tham số:
//   - event:         người dùng hoặc ngữ cảnh CLI, cho kiểm toán.
//   - allowExisting: true thì trả nhóm đang dùng có cùng tên, để lệnh chuẩn bị lab chạy lại được.
//
// Trả lỗi quản trị: INVALID_REQUEST khi tên sai; NOT_FOUND khi không có nhóm cha; GROUP_NAME_CONFLICT;
// GROUP_TOO_DEEP; GROUP_LIMIT; POLICY_TOO_MANY_ENTRIES khi nhóm cha đang vượt trần nên nhóm mới cũng vượt (LLD 9.4
// mục 4.4); SERVICE_UNAVAILABLE khi kho lỗi hoặc chờ lượt quá lâu, chi tiết nằm ở log.
func (s *administrationService) createGroup(ctx context.Context, name string, parent uuid.UUID, event audit.Event, allowExisting bool) (*am.AgentGroup, error) {
	name, ok := validGroupName(name)
	if !ok {
		return nil, adminInvalid()
	}
	var out *am.AgentGroup
	err := editGroupTree(ctx, s.db, s.gate, false, func(tx *sql.Tx, tree groupTree) error {
		for _, node := range tree { // Khoá cây đang giữ, nên không ai thêm được tên này sau phép kiểm.
			if node.name == name && allowExisting {
				out = groupProto(node, node.parent)
				return nil
			}
			if node.name == name {
				return groupNameConflict()
			}
		}
		if tree[parent] == nil {
			return adminNotFound()
		}
		if tree.depth(parent) >= contract.MaxGroupDepth {
			return groupRefused(contract.GroupTooDeep, "Cây nhóm đã đủ số tầng.")
		}
		var known int
		if err := tx.QueryRowContext(ctx, `
			SELECT count(*) FROM agent_group WHERE deleted_at IS NULL OR deleted_at > statement_timestamp() - make_interval(secs => $1)`,
			contract.DeletedGroupMemory.Seconds()).Scan(&known); err != nil {
			return fmt.Errorf("đếm nhóm đã biết: %w", err)
		}
		if len(tree) >= contract.MaxLiveGroups || known >= contract.MaxKnownGroups {
			return groupRefused(contract.GroupLimit, "Đã chạm số nhóm tối đa.")
		}
		node := &groupNode{id: uuid.New(), parent: parent, name: name}
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO agent_group (group_id, name, parent_id) VALUES ($1, $2, $3) RETURNING created_at, revision`,
			node.id, name, parent).Scan(&node.created, &node.revision); err != nil {
			return fmt.Errorf("thêm nhóm: %w", err)
		}
		tree[node.id] = node
		plan, err := tree.plan() // Nhóm mới chưa đặt gì nên chỉ thêm đúng các dòng policy đích của nó.
		if err != nil {
			return err
		}
		if err := plan.writeTargets(ctx, tx, s.jitter); err != nil {
			return err
		}
		out = groupProto(node, parent)
		return writeTreeAudit(ctx, tx, s.audit, operationEvent(event, auditGroupCreate, auditGroupObject, node.id.String()),
			treeAuditDetails{Name: name, ParentID: parent.String()})
	})
	if err != nil && rpcerr.Reason(err) == "" {
		s.audit.Logger().ErrorContext(ctx, "tạo nhóm gặp lỗi kho", "err", err)
		return nil, adminUnavailable()
	}
	return out, err
}

// groupNameConflict báo tên đang dùng ở một nhóm chưa xoá.
func groupNameConflict() error {
	return rpcerr.New(codes.AlreadyExists, contract.Domain, contract.GroupNameConflict, "Tên nhóm đã được dùng.")
}

// groupRefused báo một thao tác cây hoặc policy không làm được ở trạng thái hiện tại; reason là hằng của
// agentmanagementcontract, API Gateway chuyển thành mã 409 cùng tên.
func groupRefused(reason, message string) error {
	return rpcerr.New(codes.FailedPrecondition, contract.Domain, reason, message)
}

// groupColumns là các cột scanGroup đọc; câu dùng nó phải đặt tên agent_group là g.
const groupColumns = `g.group_id, g.name, g.created_at, g.parent_id, g.revision`

// groupProto đổi một nhóm đang dùng sang hợp đồng. parent là nhóm phía trên mà người xem được thấy,
// uuid.Nil khi không có.
func groupProto(node *groupNode, parent uuid.UUID) *am.AgentGroup {
	out := &am.AgentGroup{GroupId: node.id.String(), Name: node.name, CreatedAt: timestamppb.New(node.created), Revision: node.revision}
	if parent != uuid.Nil {
		out.ParentId = parent.String()
	}
	return out
}

// scanGroup đọc đúng thứ tự groupColumns. Trả lỗi gốc để nơi gọi phân biệt lỗi. parent_id là nhóm cha
// thật; bên trả cho người giới hạn nhóm phải thay bằng nhóm họ thấy được (LLD 9.3 mục 23.2).
func scanGroup(row interface{ Scan(...any) error }) (*am.AgentGroup, error) {
	node := &groupNode{}
	var parent uuid.NullUUID
	if err := row.Scan(&node.id, &node.name, &node.created, &parent, &node.revision); err != nil {
		return nil, err
	}
	return groupProto(node, parent.UUID), nil
}
