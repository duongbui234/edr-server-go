package agentmanagement

// Danh sách nhóm cho dịch vụ khác chép lại (06.19 mục 20, 22.2). Alert Management hỏi mỗi 10 giây để quy tắc email
// theo nhóm xét được cả khi Agent Management đang dừng (Đ13).

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// directoryService phục vụ GroupDirectoryService. Quyền gọi (chỉ Alert Management) nằm ở RPCPolicy trong
// NewGRPCServer, nên không có actor và không ghi kiểm toán: đây là dịch vụ đọc cho dịch vụ, không phải người dùng.
type directoryService struct {
	am.UnimplementedGroupDirectoryServiceServer
	db  *sql.DB      // Pool role runtime của Agent Management.
	log *slog.Logger // Chi tiết lỗi kho chỉ nằm ở đây.
}

// GetGroupDirectory trả nhóm đang dùng rồi nhóm đã xoá trong DeletedGroupMemory (nhiều nhất
// MaxDirectoryDeletedGroups, mới xoá trước), kèm dấu của cả danh sách.
//
// Tham số:
//   - ctx: hạn và huỷ của bên gọi.
//   - req: known_fingerprint là dấu của bản bên gọi đang giữ; rỗng khi chưa có.
//
// Trả unchanged=true và không kèm nhóm nào khi dấu khớp. Lỗi: UNAVAILABLE khi không đọc được kho; không bao giờ trả
// danh sách một phần, vì bên nhận coi nhóm không có mặt là đã mất.
func (s *directoryService) GetGroupDirectory(ctx context.Context, req *am.GetGroupDirectoryRequest) (*am.GetGroupDirectoryResponse, error) {
	groups, err := readDirectory(ctx, s.db)
	if err != nil {
		s.log.ErrorContext(ctx, "đọc danh sách nhóm cho Alert Management", "err", err)
		return nil, adminUnavailable()
	}
	fingerprint, err := directoryFingerprint(groups)
	if err != nil {
		s.log.ErrorContext(ctx, "tính dấu của danh sách nhóm", "err", err)
		return nil, adminUnavailable()
	}
	if fingerprint == req.GetKnownFingerprint() {
		return &am.GetGroupDirectoryResponse{Unchanged: true, Fingerprint: fingerprint}, nil
	}
	return &am.GetGroupDirectoryResponse{Fingerprint: fingerprint, Groups: groups}, nil
}

// readDirectory đọc danh sách theo đúng thứ tự trả ra. Một câu lệnh nên mọi dòng cùng một thời điểm: nhóm đang bị
// xoá không thể vừa vắng ở phần đang dùng vừa vắng ở phần đã xoá.
//
// Cha của mỗi nhóm là cha thật trên dòng, kể cả với nhóm đã xoá (xoá không đổi parent_id); rỗng ở nhóm gốc.
// Trả lỗi database.
func readDirectory(ctx context.Context, db *sql.DB) ([]*am.DirectoryGroup, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT group_id::text, name, coalesce(parent_id::text, ''), deleted_at IS NOT NULL
		FROM (
			(SELECT group_id, name, parent_id, deleted_at FROM agent_group WHERE deleted_at IS NULL)
			UNION ALL
			(SELECT group_id, name, parent_id, deleted_at FROM agent_group
			 WHERE deleted_at > statement_timestamp() - make_interval(secs => $1)
			 ORDER BY deleted_at DESC, group_id LIMIT $2)
		) g
		ORDER BY deleted_at DESC NULLS FIRST, group_id`, // Nhóm đang dùng (deleted_at NULL) đứng trước.
		contract.DeletedGroupMemory.Seconds(), contract.MaxDirectoryDeletedGroups)
	if err != nil {
		return nil, fmt.Errorf("đọc danh sách nhóm: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []*am.DirectoryGroup
	for rows.Next() {
		g := &am.DirectoryGroup{}
		if err := rows.Scan(&g.GroupId, &g.Name, &g.ParentId, &g.Deleted); err != nil {
			return nil, fmt.Errorf("đọc một nhóm: %w", err)
		}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc hết danh sách nhóm: %w", err)
	}
	return out, nil
}

// directoryFingerprint trả SHA-256 dạng hex của danh sách đã sắp theo group_id, nên thứ tự trả ra (theo giờ xoá)
// không làm dấu đổi. Không sửa slice của bên gọi. Trả lỗi khi protobuf không tuần tự hoá được.
func directoryFingerprint(groups []*am.DirectoryGroup) (string, error) {
	sorted := slices.SortedFunc(slices.Values(groups), func(a, b *am.DirectoryGroup) int {
		return strings.Compare(a.GetGroupId(), b.GetGroupId())
	})
	// Tất định để cùng một cây luôn ra cùng chuỗi byte trong một bản chương trình. Bản khác có thể tuần tự hoá khác;
	// khi đó bên nhận chỉ chép lại đúng cây đang có một lần.
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(&am.GetGroupDirectoryResponse{Groups: sorted})
	if err != nil {
		return "", fmt.Errorf("tuần tự hoá danh sách nhóm: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}
