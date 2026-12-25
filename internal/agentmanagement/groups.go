package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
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
	if err := rows.Err(); err != nil {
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
	tree, err := loadGroupTree(ctx, db)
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
// chuẩn hoá: như createGroup, thêm FORBIDDEN và INVALID_REQUEST khi parent_id sai dạng.
func (s *administrationService) CreateAgentGroup(ctx context.Context, req *am.CreateAgentGroupRequest) (*am.CreateAgentGroupResponse, error) {
	scope, event, err := authorizeAdmin(ctx, req.GetActor())
	if err != nil {
		return nil, err
	}
	if !scope.all {
		return nil, adminForbidden()
	}
	parent := rootGroupID
	if req.GetParentId() != "" {
		if parent, err = parseMachineID(req.GetParentId()); err != nil { // Cùng dạng UUID với mọi ID nhận từ API.
			return nil, err
		}
	}
	group, err := s.createGroup(ctx, req.GetName(), parent, event, false)
	if err != nil {
		return nil, err
	}
	return &am.CreateAgentGroupResponse{Group: group}, nil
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
// GROUP_TOO_DEEP; GROUP_LIMIT; SERVICE_UNAVAILABLE khi kho lỗi hoặc chờ lượt quá lâu.
func (s *administrationService) createGroup(ctx context.Context, name string, parent uuid.UUID, event audit.Event, allowExisting bool) (*am.AgentGroup, error) {
	name, ok := validGroupName(name)
	if !ok {
		return nil, adminInvalid()
	}
	leave, err := s.gate.enter(ctx)
	if err != nil {
		return nil, adminUnavailable()
	}
	defer leave()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, adminUnavailable()
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockGroupTree(ctx, tx); err != nil {
		return nil, adminUnavailable()
	}
	tree, err := loadGroupTree(ctx, tx)
	if err != nil {
		return nil, adminUnavailable()
	}
	if allowExisting {
		for _, node := range tree {
			if node.name == name {
				return groupProto(node, node.parent), nil
			}
		}
	}
	if tree[parent] == nil {
		return nil, adminNotFound()
	}
	if tree.depth(parent) >= contract.MaxGroupDepth {
		return nil, groupRefused(contract.GroupTooDeep, "Cây nhóm đã đủ số tầng.")
	}
	var known int
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*) FROM agent_group WHERE deleted_at IS NULL OR deleted_at > statement_timestamp() - make_interval(secs => $1)`,
		contract.DeletedGroupMemory.Seconds()).Scan(&known); err != nil {
		return nil, adminUnavailable()
	}
	if len(tree) >= contract.MaxLiveGroups || known >= contract.MaxKnownGroups {
		return nil, groupRefused(contract.GroupLimit, "Đã chạm số nhóm tối đa.")
	}
	node := &groupNode{id: uuid.New(), parent: parent, name: name}
	err = tx.QueryRowContext(ctx, `
		INSERT INTO agent_group (group_id, name, parent_id) VALUES ($1, $2, $3)
		ON CONFLICT (name) WHERE deleted_at IS NULL DO NOTHING
		RETURNING created_at, revision`, node.id, name, parent).Scan(&node.created, &node.revision)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, groupNameConflict()
	}
	if err != nil {
		return nil, adminUnavailable()
	}
	tree[node.id] = node
	plan, err := tree.plan() // Nhóm mới chưa đặt gì nên chỉ thêm đúng dòng policy đích của nó.
	if err != nil || plan.writeTargets(ctx, tx) != nil ||
		s.audit.Write(ctx, tx, operationEvent(event, "agent_group.create", "agent_group", node.id.String())) != nil || tx.Commit() != nil {
		return nil, adminUnavailable()
	}
	return groupProto(node, parent), nil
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
