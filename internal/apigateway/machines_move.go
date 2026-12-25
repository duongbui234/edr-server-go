package apigateway

import (
	"mime"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// maxMoveBody là trần thân của POST /machines/move. 100 Máy mất khoảng 12 KiB, quá mức chung 8 KiB.
const maxMoveBody = 64 << 10

// moveMachinesBody là thân của POST /machines/move (LLD 9.3 mục 23.3). Người thực hiện không nằm ở đây: lấy từ phiên đã
// kiểm.
type moveMachinesBody struct {
	TargetGroupID string `json:"target_group_id"` // Nhóm đích.
	Machines      []struct {
		AgentID     string `json:"agent_id"`      // Bản cài hiện hành của Máy.
		FromGroupID string `json:"from_group_id"` // Nhóm người dùng đang thấy; khác nhóm thật thì Máy đó không chuyển.
	} `json:"machines"` // 1–100 bản cài khác nhau.
}

// movedMachineJSON là kết quả của một Máy.
type movedMachineJSON struct {
	AgentID  string  `json:"agent_id"` // Bản cài đã yêu cầu.
	Hostname *string `json:"hostname"` // Tên Máy; null khi ngoài phạm vi.
	Result   string  `json:"result"`   // moved, unchanged, conflict, ended hoặc out_of_scope.
	GroupID  *string `json:"group_id"` // Nhóm của Máy sau thao tác; null khi ngoài phạm vi.
}

// message kiểm khuôn của thân và đổi sang yêu cầu gRPC, chưa có danh tính. Trả false khi UUID sai, không có Máy, quá
// contract.MaxMovedMachines, hoặc một bản cài xuất hiện hai lần.
func (b moveMachinesBody) message() (*am.MoveMachinesRequest, bool) {
	target, ok := canonicalUUID(b.TargetGroupID)
	if !ok || len(b.Machines) == 0 || len(b.Machines) > contract.MaxMovedMachines {
		return nil, false
	}
	in := &am.MoveMachinesRequest{TargetGroupId: target}
	seen := make(map[string]struct{}, len(b.Machines))
	for _, machine := range b.Machines {
		agentID, agentOK := canonicalUUID(machine.AgentID)
		from, fromOK := canonicalUUID(machine.FromGroupID)
		if _, duplicated := seen[agentID]; !agentOK || !fromOK || duplicated {
			return nil, false
		}
		seen[agentID] = struct{}{}
		in.Items = append(in.Items, &am.MachineToMove{AgentId: agentID, FromGroupId: from})
	}
	return in, true
}

// moveMachines chuyển nhiều Máy sang một nhóm. Check đã kiểm vai trò, Origin và CSRF trước khi tới đây. Yêu cầu được
// nhận thì luôn trả 200: Máy không chuyển được nằm trong items, không phải lỗi của cả yêu cầu.
//
// Tham số:
//   - session: yêu cầu đã gửi Check, cho ID của yêu cầu trong lỗi.
//   - actor:   danh tính và phạm vi nhóm do Check trả, không lấy gì từ trình duyệt.
func (g *gateway) moveMachines(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body moveMachinesBody
	contentType, _, err := mime.ParseMediaType(singleHeader(r, "Content-Type"))
	if err != nil || contentType != "application/json" || r.URL.RawQuery != "" || !readJSONWithin(w, r, &body, maxMoveBody) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	in, ok := body.message()
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	in.Actor = adminActor(actor)
	out, err := g.policies.MoveMachines(r.Context(), in)
	if err != nil {
		writeMoveMachinesError(w, session.GetRequestId(), err)
		return
	}
	items := make([]movedMachineJSON, 0, len(out.GetItems()))
	for _, item := range out.GetItems() {
		items = append(items, movedMachineJSON{
			AgentID: item.GetAgentId(), Hostname: optionalMachineText(item.GetHostname()),
			Result: item.GetResult(), GroupID: optionalMachineText(item.GetGroupId()),
		})
	}
	writeJSON(w, http.StatusOK, struct {
		Items []movedMachineJSON `json:"items"` // Mỗi Máy một phần tử, theo thứ tự yêu cầu.
	}{items})
}

// writeMoveMachinesError đổi lỗi của Agent Management sang lỗi HTTPS theo bảng ở LLD 9.3 mục 23.3. Thông điệp nội bộ
// không ra ngoài. Lỗi không có trong bảng trả 503, kể cả PERMISSION_DENIED không có lý do: đó là mTLS từ chối API
// Gateway, không phải lỗi của người dùng.
func writeMoveMachinesError(w http.ResponseWriter, id string, err error) {
	code, reason := status.Code(err), rpcerr.Reason(err)
	switch {
	case code == codes.InvalidArgument && reason == auth.InvalidRequest, code == codes.PermissionDenied && reason == auth.Forbidden:
		writeAuthError(w, id, reason)
	case code == codes.NotFound && reason == auth.NotFound:
		writeError(w, id, http.StatusNotFound, reason, "Nhóm đích không tồn tại hoặc đã bị xoá.")
	default:
		writeAuthError(w, id, auth.Unavailable)
	}
}
