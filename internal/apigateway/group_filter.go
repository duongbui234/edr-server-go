package apigateway

import (
	"context"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// resolveGroupFilter hỏi Agent Management các nhóm cần lọc khi người dùng chọn một nhóm ở trang Cảnh báo hoặc
// Sự kiện: nhóm đó và mọi nhóm bên dưới trong phạm vi của họ (LLD 9.3 mục 23.4). Trang Máy và Lệnh không cần
// bước này vì Agent Management tự bung trong câu đọc. Hỏi lại ở mọi trang kết quả: cây và quyền có thể vừa đổi.
//
// Tham số:
//   - ctx:   hạn và tín hiệu huỷ của yêu cầu HTTP.
//   - actor: danh tính và phạm vi nhóm do Check trả.
//   - group: nhóm đã chọn, đã kiểm khuôn; rỗng là không lọc và không gọi gì.
//
// Trả danh sách ID, hoặc nil khi không lọc theo nhóm (không chọn, hoặc chọn nhóm gốc). Trả lỗi khi không bung
// được; bên gọi phải dừng và trả writeGroupFilterError, không được đọc tiếp với danh sách rỗng, vì dịch vụ
// đích hiểu rỗng là không lọc.
func (g *gateway) resolveGroupFilter(ctx context.Context, actor *am.AdminActor, group string) ([]string, error) {
	if group == "" {
		return nil, nil
	}
	if g.policies == nil {
		return nil, status.Error(codes.Unavailable, "chưa cấu hình đường cây nhóm")
	}
	out, err := g.policies.ResolveGroupFilter(ctx, &am.ResolveGroupFilterRequest{Actor: actor, GroupId: group})
	if err != nil {
		return nil, err
	}
	if out.GetEverything() {
		return nil, nil
	}
	if len(out.GetGroupIds()) == 0 { // Trái hợp đồng: luôn phải có ít nhất nhóm đã chọn.
		return nil, status.Error(codes.Unavailable, "danh sách nhóm rỗng")
	}
	return out.GetGroupIds(), nil
}

// writeGroupFilterError đổi lỗi của resolveGroupFilter sang lỗi HTTPS: 403 khi nhóm ngoài phạm vi, còn lại là
// 503 kèm lý do để người dùng biết bỏ lọc theo nhóm thì trang có thể vẫn đọc được.
//
// PERMISSION_DENIED mà không có lý do của Agent Management là lỗi triển khai (danh tính nội bộ chưa được gọi
// RPC này), không phải lỗi của người dùng, nên cũng là 503.
func writeGroupFilterError(w http.ResponseWriter, id string, err error) {
	if status.Code(err) == codes.PermissionDenied && rpcerr.Reason(err) == auth.Forbidden {
		writeAuthError(w, id, auth.Forbidden)
		return
	}
	writeError(w, id, http.StatusServiceUnavailable, auth.Unavailable, "Chưa đọc được cây nhóm.")
}
