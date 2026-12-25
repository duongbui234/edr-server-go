package eventsearch

import (
	"slices"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	agents "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// groupFilter là bộ lọc nhóm Máy chung của lượt tìm (SearchEventsRequest) và việc xuất (CreateExportRequest).
type groupFilter interface {
	GetGroupId() string    // Nhóm người dùng đã chọn; rỗng là không lọc.
	GetGroupIds() []string // Nhóm đó cùng các nhóm bên dưới, do Agent Management bung.
}

// narrowScope thu hẹp phạm vi đọc theo nhóm Máy người dùng chọn (LLD 9.9 mục 5.4, LLD 9.3 mục 23.4). Kết quả
// dùng thẳng làm phạm vi đọc kho, nên các câu ClickHouse không đổi khi có bộ lọc này.
//
// Tham số:
//   - scope: phạm vi đã cấp cho người gọi, từ readScope.
//   - f:     nhóm đã chọn và danh sách đã bung, trong yêu cầu của API Gateway.
//
// Trả phạm vi là phần chung của scope và danh sách, không bao giờ rộng hơn scope; phần chung rỗng thì phạm vi
// rỗng, tức không đọc được sự kiện nào. Trả kèm ID nhóm đã chọn ở dạng chuẩn, rỗng khi không lọc, để gắn vào
// cursor, kiểm toán và việc xuất. Chọn nhóm gốc là không lọc: scope giữ nguyên.
//
// Trả INVALID_ARGUMENT khi một ID sai khuôn, hoặc nhóm đã chọn và danh sách không đi cùng nhau. API Gateway
// luôn gửi đủ cả hai; nhận một nửa mà cứ đọc thì người dùng thấy dữ liệu của mọi nhóm và tưởng đã lọc.
func narrowScope(scope eventread.Scope, f groupFilter) (eventread.Scope, string, error) {
	invalid := status.Error(codes.InvalidArgument, "bộ lọc nhóm không hợp lệ")
	if f.GetGroupId() == "" {
		if len(f.GetGroupIds()) > 0 {
			return eventread.Scope{}, "", invalid
		}
		return scope, "", nil
	}
	selected, err := uuid.Parse(f.GetGroupId())
	if err != nil || selected == uuid.Nil {
		return eventread.Scope{}, "", invalid
	}
	group := selected.String()
	if len(f.GetGroupIds()) == 0 {
		if group != agents.RootGroupID {
			return eventread.Scope{}, "", invalid
		}
		return scope, group, nil
	}
	narrowed := eventread.Scope{} // All là false: chỉ còn các nhóm được thêm bên dưới.
	for _, value := range f.GetGroupIds() {
		id, err := uuid.Parse(value)
		if err != nil || id == uuid.Nil {
			return eventread.Scope{}, "", invalid
		}
		if scope.All || slices.Contains(scope.Groups, id) {
			narrowed.Groups = append(narrowed.Groups, id)
		}
	}
	return narrowed, group, nil
}
