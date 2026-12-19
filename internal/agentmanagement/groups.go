package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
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
	scope, _, err := authorizeAdmin(ctx, req.GetActor())
	if err != nil {
		return nil, err
	}
	const filter = "groups"
	n, after, err := adminPage(req.GetLimit(), req.GetCursor(), filter)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT group_id, name, created_at
		FROM agent_group
		WHERE ($1 OR group_id = ANY($2::uuid[]))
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
	return out, nil
}

// CreateAgentGroup thêm nhóm phẳng từ req. Tạo nhóm cần phạm vi toàn bộ vì
// nhóm mới chưa thể nằm trong danh sách đã cấp. Trả nhóm hoặc lỗi được chuẩn hoá.
func (s *administrationService) CreateAgentGroup(ctx context.Context, req *am.CreateAgentGroupRequest) (*am.CreateAgentGroupResponse, error) {
	scope, event, err := authorizeAdmin(ctx, req.GetActor())
	if err != nil {
		return nil, err
	}
	if !scope.all {
		return nil, adminForbidden()
	}
	group, err := s.createGroup(ctx, req.GetName(), event, false)
	if err != nil {
		return nil, err
	}
	return &am.CreateAgentGroupResponse{Group: group}, nil
}

// createGroup bỏ khoảng trắng đầu cuối của name và thêm nhóm cùng kiểm toán.
// event lấy từ người dùng hoặc ngữ cảnh CLI. Với allowExisting, CLI đọc lại
// nhóm đã có để lệnh chuẩn bị lab có thể chạy lại. ctx huỷ thì rollback.
func (s *administrationService) createGroup(ctx context.Context, name string, event audit.Event, allowExisting bool) (*am.AgentGroup, error) {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || strings.ContainsRune(name, 0) || utf8.RuneCountInString(name) > contract.MaxGroupNameLength {
		return nil, adminInvalid()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, adminUnavailable()
	}
	defer func() { _ = tx.Rollback() }()
	group, err := scanGroup(tx.QueryRowContext(ctx, `
		INSERT INTO agent_group (group_id, name) VALUES ($1, $2)
		ON CONFLICT (name) DO NOTHING
		RETURNING group_id, name, created_at`, uuid.New(), name))
	if errors.Is(err, sql.ErrNoRows) {
		if !allowExisting {
			return nil, rpcerr.New(codes.AlreadyExists, contract.Domain, contract.GroupNameConflict, "Tên nhóm đã được dùng.")
		}
		group, err = scanGroup(tx.QueryRowContext(ctx, `
			SELECT group_id, name, created_at FROM agent_group WHERE name = $1`, name))
		if err != nil {
			return nil, adminUnavailable()
		}
		return group, nil
	}
	if err != nil || s.audit.Write(ctx, tx, operationEvent(event, "agent_group.create", "agent_group", group.GetGroupId())) != nil || tx.Commit() != nil {
		return nil, adminUnavailable()
	}
	return group, nil
}

// scanGroup đọc theo thứ tự ba cột trong SELECT hoặc RETURNING. Trả lỗi
// gốc để nơi gọi phân biệt tên đã dùng và lỗi hạ tầng.
func scanGroup(row interface{ Scan(...any) error }) (*am.AgentGroup, error) {
	var id uuid.UUID
	var name string
	var created time.Time
	if err := row.Scan(&id, &name, &created); err != nil {
		return nil, err
	}
	return &am.AgentGroup{GroupId: id.String(), Name: name, CreatedAt: timestamppb.New(created)}, nil
}
