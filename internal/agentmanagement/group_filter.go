package agentmanagement

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// Lọc theo nhóm cha (LLD 9.3 mục 23.4): chọn một nhóm là chọn nhóm đó và mọi nhóm bên dưới, trong phạm vi
// của người xem. Trang Máy và trang Lệnh ghép groupsUnder vào câu đọc của mình; trang Cảnh báo và Sự kiện nằm ở dịch vụ
// khác nên API Gateway hỏi ResolveGroupFilter rồi gửi danh sách ID.

// auditGroupRead là hành động kiểm toán của một lần xem nhóm bị từ chối. Xem được thì không ghi.
const auditGroupRead = "agent_group.read"

// groupsUnder trả câu SELECT ra ID của một nhóm cùng mọi nhóm bên dưới nó ở mọi tầng, để đặt trong
// IN (…) hoặc nối thêm WHERE.
//
// param là số thứ tự của tham số giữ ID nhóm đã chọn, ví dụ 4 cho $4. Tham số NULL hoặc nhóm không có trong
// database cho tập rỗng; bên gọi phải tự phân biệt với "không lọc".
//
// Câu này chưa lọc theo phạm vi: bên gọi luôn kèm điều kiện phạm vi của người xem, nếu không nhóm con ngoài
// phạm vi sẽ lộ qua nhóm cha.
func groupsUnder(param int) string {
	return `
		WITH RECURSIVE under AS (
		  SELECT group_id FROM agent_group WHERE group_id = $` + strconv.Itoa(param) + `::uuid
		  UNION -- Không phải UNION ALL: dữ liệu hỏng có vòng thì vẫn dừng.
		  SELECT g.group_id FROM agent_group g JOIN under u ON g.parent_id = u.group_id
		  WHERE g.deleted_at IS NULL OR g.deleted_at > statement_timestamp() - ` + deletedGroupMemory + `) -- Nhóm xoá lâu hơn thì gần như không còn dữ liệu (LLD 9.3 việc mở 7).
		SELECT group_id FROM under`
}

// deletedGroupMemory là contract.DeletedGroupMemory viết thành interval của PostgreSQL. Dựng từ hằng của hợp
// đồng, vì Alert Management kiểm hạn lưu của nó theo đúng hằng đó: lệch nhau thì cảnh báo của nhóm con đã
// xoá thiếu mà không ai biết.
var deletedGroupMemory = fmt.Sprintf(`interval '%d hours'`, int(contract.DeletedGroupMemory.Hours()))

// ResolveGroupFilter bung nhóm mà người xem chọn ở trang Cảnh báo hoặc Sự kiện thành danh sách ID để Alert
// Management và Event Search lọc.
//
// Trả everything khi đó là nhóm gốc: bên gọi bỏ hẳn bộ lọc nhóm, nên câu đọc không chậm thêm và không sót dữ
// liệu của nhóm đã mất sau khi khôi phục database. Còn lại trả danh sách theo thứ tự ID, luôn có ít nhất
// nhóm đã chọn.
//
// Lỗi: PERMISSION_DENIED khi sai vai trò, hoặc nhóm ngoài phạm vi (có ghi kiểm toán); INVALID_ARGUMENT khi
// ID sai dạng; UNAVAILABLE khi không đọc được kho hoặc không ghi được kiểm toán.
func (s *policyService) ResolveGroupFilter(ctx context.Context, req *am.ResolveGroupFilterRequest) (*am.ResolveGroupFilterResponse, error) {
	scope, event, err := authorizeCommand(ctx, req.GetActor(), commandReaders) // Ba vai trò cùng xem nhóm (Đ12), như trang Lệnh.
	if err != nil {
		return nil, err
	}
	group, err := parseMachineID(req.GetGroupId()) // Cùng dạng UUID với mọi ID nhận từ API.
	if err != nil {
		return nil, err
	}
	if !scope.contains(group) {
		return nil, refuseGroupRead(ctx, s.audit, s.db, event, group)
	}
	if group == rootGroupID {
		return &am.ResolveGroupFilterResponse{Everything: true}, nil
	}
	// #nosec G202 -- chỉ ghép hằng và số thứ tự tham số, không ghép giá trị nào.
	rows, err := s.db.QueryContext(ctx, groupsUnder(1)+` WHERE $2 OR group_id = ANY($3::uuid[]) ORDER BY group_id`,
		group, scope.all, scope.groups)
	if err != nil {
		return nil, s.unavailable(ctx, "bung nhóm để lọc", err)
	}
	defer func() { _ = rows.Close() }()
	out := &am.ResolveGroupFilterResponse{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, s.unavailable(ctx, "bung nhóm để lọc", err)
		}
		out.GroupIds = append(out.GroupIds, id)
	}
	if err := rows.Err(); err != nil {
		return nil, s.unavailable(ctx, "bung nhóm để lọc", err)
	}
	if len(out.GroupIds) == 0 {
		// Nhóm không còn trong database, ví dụ tạo sau bản sao vừa nạp lại. Sự kiện cũ vẫn mang ID này nên
		// lọc theo đúng nó; danh sách rỗng sẽ bị hiểu là không lọc.
		out.GroupIds = []string{group.String()}
	}
	return out, nil
}

// refuseGroupRead ghi kiểm toán một lần lọc theo nhóm ngoài phạm vi, để người dò nhóm của người khác để lại dấu
// như khi lọc lệnh (LLD 9.3 mục 25). Dùng cho trang Máy và cho ResolveGroupFilter.
//
// Tham số:
//   - recorder, db: nơi ghi, bằng giao dịch riêng.
//   - event:        người thực hiện, IP và ID yêu cầu.
//   - group:        nhóm đã hỏi, kể cả khi không có thật.
//
// Trả PERMISSION_DENIED FORBIDDEN, hoặc UNAVAILABLE khi không ghi được kiểm toán.
func refuseGroupRead(ctx context.Context, recorder *audit.Recorder, db *sql.DB, event audit.Event, group uuid.UUID) error {
	event = operationEvent(event, auditGroupRead, "agent_group", group.String())
	event.Outcome, event.ReasonCode = "failure", iam.Forbidden
	if err := recorder.Record(ctx, db, event); err != nil {
		return adminUnavailable() // Recorder đã ghi log và số đo.
	}
	return adminForbidden()
}
