package apigateway

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// groupTreeJSON là phản hồi của GET /agent-groups/tree (LLD 9.3 mục 23.3).
type groupTreeJSON struct {
	Groups  []groupNodeJSON    `json:"groups"`  // Nhóm đang dùng trong phạm vi người xem.
	Deleted []deletedGroupJSON `json:"deleted"` // Nhóm xoá trong 460 ngày, để dữ liệu cũ còn tên.
}

// groupNodeJSON là một nhóm trên cây. Các số chỉ đếm Máy nằm thẳng trong nhóm; Console tự cộng nhóm con.
type groupNodeJSON struct {
	groupJSON
	Machines     uint32           `json:"machines"`       // Máy có Agent hiện hành.
	Policy       policyCountsJSON `json:"policy"`         // Số Máy đó chia theo trạng thái áp dụng.
	HasOwnPolicy bool             `json:"has_own_policy"` // Nhóm có giá trị riêng hoặc đang khoá.

	Upgrade *upgradeCountsJSON `json:"upgrade"` // Số Máy theo trạng thái nâng cấp; null khi nhóm không có đích hoặc không có Máy.
}

// policyCountsJSON là số Máy theo bốn trạng thái áp dụng (LLD 9.3 mục 21).
type policyCountsJSON struct {
	Applied     uint32 `json:"applied"`
	Pending     uint32 `json:"pending"` // Gồm cả Máy chậm.
	Slow        uint32 `json:"slow"`    // Đã nằm trong pending.
	Failed      uint32 `json:"failed"`
	Unsupported uint32 `json:"unsupported"`
}

// deletedGroupJSON là một nhóm đã xoá.
type deletedGroupJSON struct {
	GroupID   string     `json:"group_id"`
	Name      string     `json:"name"`
	DeletedAt *time.Time `json:"deleted_at"`
}

// getGroupTree trả cả cây nhóm trong phạm vi người xem trong một phản hồi. Không nhận tham số nào.
func (g *gateway) getGroupTree(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.policies.GetGroupTree(r.Context(), &am.GetGroupTreeRequest{Actor: adminActor(actor)})
	if err != nil {
		writePolicyError(w, session.GetRequestId(), err)
		return
	}
	tree := groupTreeJSON{Groups: make([]groupNodeJSON, 0, len(out.GetGroups())), Deleted: make([]deletedGroupJSON, 0, len(out.GetDeleted()))}
	for _, node := range out.GetGroups() {
		tree.Groups = append(tree.Groups, groupNodeJSON{
			groupJSON: toGroupJSON(node.GetGroup()), Machines: node.GetMachines(), HasOwnPolicy: node.GetHasOwnPolicy(),
			Upgrade: toUpgradeCountsJSON(node.GetUpgrade()),
			Policy: policyCountsJSON{
				Applied: node.GetApplied(), Pending: node.GetPending(), Slow: node.GetSlow(),
				Failed: node.GetFailed(), Unsupported: node.GetUnsupported(),
			},
		})
	}
	for _, group := range out.GetDeleted() {
		tree.Deleted = append(tree.Deleted, deletedGroupJSON{GroupID: group.GetGroupId(), Name: group.GetName(), DeletedAt: optionalTime(group.GetDeletedAt())})
	}
	writeJSON(w, http.StatusOK, tree)
}

// renameAgentGroup đổi tên nhóm trên đường dẫn và trả nhóm sau khi đổi. expected_revision là revision
// người dùng đang xem; thiếu thì 400, vì đoán hộ sẽ ghi đè thay đổi của người khác.
func (g *gateway) renameAgentGroup(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body struct {
		Name             string `json:"name"`
		ExpectedRevision int32  `json:"expected_revision"`
	}
	id, ok := groupRequest(w, r, &body)
	if !ok || !validText(strings.TrimSpace(body.Name), contract.MaxGroupNameLength) || body.ExpectedRevision < 1 {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.policies.RenameAgentGroup(r.Context(), &am.RenameAgentGroupRequest{
		Actor: adminActor(actor), GroupId: id, Name: body.Name, ExpectedRevision: body.ExpectedRevision,
	})
	if err != nil {
		writePolicyError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Group groupJSON `json:"group"`
	}{toGroupJSON(out.GetGroup())})
}

// moveAgentGroup dời cả nhánh sang new_parent_id, hoặc chỉ tính ảnh hưởng khi dry_run; lúc đó group là null.
// confirmed_losses là impact.losses_digest của lần xem trước, null khi không nhóm nào mất giá trị.
func (g *gateway) moveAgentGroup(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body struct {
		NewParentID      string  `json:"new_parent_id"`
		ExpectedRevision int32   `json:"expected_revision"`
		DryRun           bool    `json:"dry_run"`
		ConfirmedLosses  *string `json:"confirmed_losses"`
	}
	id, ok := groupRequest(w, r, &body)
	if !ok || !queryUUID(body.NewParentID) || body.ExpectedRevision < 1 {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.policies.MoveAgentGroup(r.Context(), &am.MoveAgentGroupRequest{
		Actor: adminActor(actor), GroupId: id, NewParentId: body.NewParentID, ExpectedRevision: body.ExpectedRevision,
		DryRun: body.DryRun, ConfirmedLosses: textOrEmpty(body.ConfirmedLosses),
	})
	if err != nil {
		writePolicyError(w, session.GetRequestId(), err)
		return
	}
	moved := struct {
		Group  *groupJSON `json:"group"`
		Impact impactJSON `json:"impact"`
	}{Impact: toImpactJSON(out.GetImpact())}
	if out.GetGroup() != nil {
		group := toGroupJSON(out.GetGroup())
		moved.Group = &group
	}
	writeJSON(w, http.StatusOK, moved)
}

// deleteAgentGroup xoá nhóm trống và trả 204. Nhóm còn Máy, nhóm con hay token thì 409 GROUP_NOT_EMPTY
// kèm ba con số.
func (g *gateway) deleteAgentGroup(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body struct {
		ExpectedRevision int32 `json:"expected_revision"`
	}
	id, ok := groupRequest(w, r, &body)
	if !ok || body.ExpectedRevision < 1 {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	if _, err := g.policies.DeleteAgentGroup(r.Context(), &am.DeleteAgentGroupRequest{
		Actor: adminActor(actor), GroupId: id, ExpectedRevision: body.ExpectedRevision,
	}); err != nil {
		writePolicyError(w, session.GetRequestId(), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// groupRequest đọc phần chung của các tuyến ghi trên một nhóm: ID ở đường dẫn, không có query, thân JSON
// tối đa 8 KiB vào body. Trả false khi một phần sai khuôn.
func groupRequest(w http.ResponseWriter, r *http.Request, body any) (id string, ok bool) {
	return groupRequestWithin(w, r, body, maxBody)
}

// groupRequestWithin như groupRequest, với thân tối đa limit byte.
func groupRequestWithin(w http.ResponseWriter, r *http.Request, body any, limit int64) (id string, ok bool) {
	id = r.PathValue("group_id")
	return id, queryUUID(id) && r.URL.RawQuery == "" && readBodyWithin(w, r, body, limit)
}

// textOrEmpty đổi giá trị JSON null thành chuỗi rỗng, cách hợp đồng nội bộ ghi giá trị vắng.
func textOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// writePolicyError đổi lỗi của Agent Management sang lỗi HTTPS theo bảng ở LLD 9.3 mục 23.3 và 9.4 mục 8.4, cho mọi
// tuyến cây nhóm và policy. Mã cố định; thông điệp nội bộ không ra ngoài. Lỗi không có trong bảng trả
// 503, kể cả PERMISSION_DENIED không có lý do: đó là mTLS từ chối API Gateway, không phải lỗi của người
// dùng.
func writePolicyError(w http.ResponseWriter, id string, err error) {
	code, reason := status.Code(err), rpcerr.Reason(err)
	switch {
	case code == codes.InvalidArgument && reason == auth.InvalidRequest, code == codes.PermissionDenied && reason == auth.Forbidden:
		writeAuthError(w, id, reason)
	case code == codes.NotFound && reason == auth.NotFound:
		writeError(w, id, http.StatusNotFound, reason, "Không tìm thấy nhóm hoặc phiên bản.")
	case code == codes.AlreadyExists && reason == contract.GroupNameConflict:
		writeError(w, id, http.StatusConflict, reason, "Tên nhóm đã được dùng.")
	case code == codes.FailedPrecondition && reason == contract.GroupNotEmpty:
		writeGroupNotEmpty(w, id, rpcerr.Metadata(err))
	case code == codes.InvalidArgument && reason == contract.ConfirmDowngradeNotAllowed:
		writeError(w, id, http.StatusBadRequest, reason, "Lần lưu này không xác nhận hạ được: phải chọn một số phiên bản.")
	case code == codes.InvalidArgument && reason == contract.PolicyEntryInvalid:
		writeRefusalList[contract.PolicyEntryError](w, id, http.StatusBadRequest, reason, "Có mục sai trong danh sách.",
			contract.PolicyErrorEntries, rpcerr.Metadata(err)[contract.PolicyErrorEntries])
	case code == codes.FailedPrecondition && reason == contract.PolicyTooManyEntries:
		writeRefusalList[contract.PolicyOverGroup](w, id, http.StatusConflict, reason, groupRefusals[reason],
			contract.PolicyErrorGroups, rpcerr.Metadata(err)[contract.PolicyErrorGroups])
	case code == codes.FailedPrecondition && groupRefusals[reason] != "":
		writeError(w, id, http.StatusConflict, reason, groupRefusals[reason])
	default:
		writeAuthError(w, id, auth.Unavailable)
	}
}

// writeGroupNotEmpty trả GROUP_NOT_EMPTY kèm ba con số machines, children, tokens ở ngay thân lỗi, để
// Console nói rõ còn gì trong nhóm. counts là metadata của ErrorInfo; con số vắng hay sai dạng thì bỏ,
// không thay bằng 0 vì đó là một câu trả lời khác.
func writeGroupNotEmpty(w http.ResponseWriter, id string, counts map[string]string) {
	body := map[string]any{"code": contract.GroupNotEmpty, "message": groupRefusals[contract.GroupNotEmpty], "request_id": id}
	for _, name := range []string{"machines", "children", "tokens"} {
		if n, err := strconv.ParseUint(counts[name], 10, 32); err == nil {
			body[name] = n
		}
	}
	w.Header().Set("Cache-Control", "no-store") // Như writeError: phản hồi lỗi gắn với một phiên.
	writeJSON(w, http.StatusConflict, body)
}
