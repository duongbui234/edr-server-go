package apigateway

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

type groupJSON struct {
	GroupID   string    `json:"group_id"`
	Name      string    `json:"name"`
	ParentID  *string   `json:"parent_id"` // Nhóm phía trên gần nhất người xem thấy được; null ở nhóm trên cùng.
	Revision  int32     `json:"revision"`  // Gửi lại khi đổi tên, dời, xoá để phát hiện dữ liệu cũ.
	CreatedAt time.Time `json:"created_at"`
}

type enrollmentTokenJSON struct {
	TokenID   string     `json:"token_id"`
	GroupID   string     `json:"group_id"`
	CreatedAt time.Time  `json:"created_at"`
	CreatedBy string     `json:"created_by"`
	ExpiresAt time.Time  `json:"expires_at"`
	MaxUses   int32      `json:"max_uses"`
	UsedCount int32      `json:"used_count"`
	RevokedAt *time.Time `json:"revoked_at"`
	Status    string     `json:"status"`
}

type adminPageJSON[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor"` // OpenAPI dùng null khi hết danh sách.
}

// registerAgentAdministration nối các tuyến đã Check IAM với Agent
// Management. Từ chối tạm thời nếu client chưa được cấu hình.
func (g *gateway) registerAgentAdministration() {
	g.adminProtected("POST", contract.RevokeCertificatePath, contract.EmergencyRevokeAction, g.emergencyRevokeCertificate)
	g.adminProtected("GET", contract.EnrollmentRequestsPath, contract.EnrollmentReadAction, g.listEnrollmentRequests)
	g.adminProtected("GET", contract.EnrollmentRequestPath, contract.EnrollmentReadAction, g.getEnrollmentRequest)
	g.adminProtected("POST", contract.ApproveEnrollmentRequestPath, contract.EnrollmentDecideAction, g.approveEnrollmentRequest)
	g.adminProtected("POST", contract.RejectEnrollmentRequestPath, contract.EnrollmentDecideAction, g.rejectEnrollmentRequest)
	g.adminProtected("GET", contract.MachinesPath, contract.MachinesReadAction, g.listMachines)
	g.adminProtected("GET", contract.MachinePath, contract.MachinesReadAction, g.getMachine)
	g.protected("POST", contract.MoveMachinesPath, contract.MachinesMoveAction, g.withPolicies(g.moveMachines)) // RPC này ở AgentPolicyService.
	g.adminProtected("GET", contract.AgentGroupsPath, contract.GroupsReadAction, g.listAgentGroups)
	g.adminProtected("POST", contract.AgentGroupsPath, contract.GroupsWriteAction, g.createAgentGroup)
	g.adminProtected("GET", contract.EnrollmentTokensPath, contract.TokensReadAction, g.listEnrollmentTokens)
	g.adminProtected("POST", contract.EnrollmentTokensPath, contract.TokensWriteAction, g.createEnrollmentToken)
	g.adminProtected("POST", contract.RevokeEnrollmentTokenPath, contract.TokensWriteAction, g.revokeEnrollmentToken)
}

// adminProtected kiểm phiên theo method/template/action trước khi gọi
// handler nghiệp vụ qua client Agent Management.
func (g *gateway) adminProtected(method, template, action string, handler protectedHandler) {
	g.protected(method, template, action, func(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
		if g.admin == nil {
			writeAgentAdministrationError(w, session.GetRequestId(), nil)
			return
		}
		handler(w, r, session, actor)
	})
}

// adminActor chỉ lấy danh tính từ phản hồi Check đã xác minh của IAM.
func adminActor(identity *iam.CheckedIdentity) *am.AdminActor {
	return &am.AdminActor{
		UserId: identity.GetUserId(), Role: identity.GetRole(), Ip: identity.GetIp(),
		AllGroups: identity.GetAllGroups(), GroupIds: identity.GetGroupIds(),
		Username: identity.GetUsername(), // Alert Management ghi vào lịch sử trạng thái.
	}
}

// adminListQuery lấy một giá trị cho từng tham số query được phép. Giá trị
// limit rỗng/0 do người dùng gửi là lỗi, thiếu limit dùng mặc định bên RPC.
func adminListQuery(r *http.Request, extra ...string) (url.Values, int32, bool) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, 0, false
	}
	for key, values := range query {
		if len(values) != 1 || (key != "limit" && key != "cursor" && !containsQueryKey(extra, key)) {
			return nil, 0, false
		}
	}
	if !query.Has("limit") {
		return query, 0, true
	}
	limit, err := strconv.ParseInt(query.Get("limit"), 10, 32)
	return query, int32(limit), err == nil && limit >= 1 && limit <= contract.MaxAdminLimit
}

// containsQueryKey tra key trong các tham số riêng của một danh sách.
func containsQueryKey(keys []string, key string) bool {
	for _, allowed := range keys {
		if key == allowed {
			return true
		}
	}
	return false
}

// cursorJSON giữ cursor của trang tiếp theo; thiếu thì trả nil cho JSON null.
func cursorJSON(cursor string) *string {
	if cursor == "" {
		return nil
	}
	return &cursor
}

// listAgentGroups gửi bộ phân trang và identity đã kiểm, trả nhóm cho phép.
func (g *gateway) listAgentGroups(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, identity *iam.CheckedIdentity) {
	query, limit, ok := adminListQuery(r)
	if !ok {
		writeAuthError(w, session.RequestId, auth.InvalidRequest)
		return
	}
	out, err := g.admin.ListAgentGroups(r.Context(), &am.ListAgentGroupsRequest{
		Actor: adminActor(identity), Limit: limit, Cursor: query.Get("cursor"),
	})
	if err != nil {
		writeAgentAdministrationError(w, session.RequestId, err)
		return
	}
	page := adminPageJSON[groupJSON]{Items: make([]groupJSON, 0, len(out.GetItems())), NextCursor: cursorJSON(out.GetNextCursor())}
	for _, group := range out.GetItems() {
		page.Items = append(page.Items, toGroupJSON(group))
	}
	writeJSON(w, http.StatusOK, page)
}

// createAgentGroup nhận tên và nhóm cha từ JSON sau khi IAM kiểm CSRF, trả nhóm mới. Thiếu parent_id hoặc
// null là đặt thẳng dưới nhóm gốc.
func (g *gateway) createAgentGroup(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, identity *iam.CheckedIdentity) {
	var body struct {
		Name     string  `json:"name"`
		ParentID *string `json:"parent_id"`
	}
	if !readBody(w, r, &body) || !validText(strings.TrimSpace(body.Name), contract.MaxGroupNameLength) ||
		body.ParentID != nil && uuid.Validate(*body.ParentID) != nil {
		writeAuthError(w, session.RequestId, auth.InvalidRequest)
		return
	}
	req := &am.CreateAgentGroupRequest{Actor: adminActor(identity), Name: body.Name}
	if body.ParentID != nil {
		req.ParentId = *body.ParentID
	}
	out, err := g.admin.CreateAgentGroup(r.Context(), req)
	if err != nil {
		writeAgentAdministrationError(w, session.RequestId, err)
		return
	}
	writeJSON(w, http.StatusCreated, toGroupJSON(out.GetGroup()))
}

// listEnrollmentTokens gửi bộ lọc theo nhóm và trạng thái cùng phân trang;
// kết quả JSON chỉ mang metadata.
func (g *gateway) listEnrollmentTokens(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, identity *iam.CheckedIdentity) {
	query, limit, ok := adminListQuery(r, "group_id", "status")
	if !ok {
		writeAuthError(w, session.RequestId, auth.InvalidRequest)
		return
	}
	out, err := g.admin.ListEnrollmentTokens(r.Context(), &am.ListEnrollmentTokensRequest{
		Actor: adminActor(identity), Limit: limit, Cursor: query.Get("cursor"),
		GroupId: query.Get("group_id"), Status: query.Get("status"),
	})
	if err != nil {
		writeAgentAdministrationError(w, session.RequestId, err)
		return
	}
	page := adminPageJSON[enrollmentTokenJSON]{
		Items: make([]enrollmentTokenJSON, 0, len(out.GetItems())), NextCursor: cursorJSON(out.GetNextCursor()),
	}
	for _, token := range out.GetItems() {
		page.Items = append(page.Items, toEnrollmentTokenJSON(token))
	}
	writeJSON(w, http.StatusOK, page)
}

// createEnrollmentToken nhận nhóm, hạn và lượt từ JSON, trả bí mật duy nhất
// trên 201; ServeHTTP đã đặt Cache-Control: no-store cho đường API.
func (g *gateway) createEnrollmentToken(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, identity *iam.CheckedIdentity) {
	var body struct {
		GroupID   string    `json:"group_id"`
		ExpiresAt time.Time `json:"expires_at"`
		MaxUses   int32     `json:"max_uses"`
	}
	if !readBody(w, r, &body) || uuid.Validate(body.GroupID) != nil || body.ExpiresAt.IsZero() || body.MaxUses < 1 {
		writeAuthError(w, session.RequestId, auth.InvalidRequest)
		return
	}
	out, err := g.admin.CreateEnrollmentToken(r.Context(), &am.CreateEnrollmentTokenRequest{
		Actor: adminActor(identity), GroupId: body.GroupID, ExpiresAt: timestamppb.New(body.ExpiresAt), MaxUses: body.MaxUses,
	})
	if err != nil {
		writeAgentAdministrationError(w, session.RequestId, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		Token           enrollmentTokenJSON `json:"token"`
		EnrollmentToken string              `json:"enrollment_token"`
	}{Token: toEnrollmentTokenJSON(out.GetToken()), EnrollmentToken: out.GetEnrollmentToken()})
}

// revokeEnrollmentToken lấy token_id từ đường dẫn và trả metadata sau thu hồi.
func (g *gateway) revokeEnrollmentToken(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, identity *iam.CheckedIdentity) {
	id := r.PathValue("token_id")
	if uuid.Validate(id) != nil || r.ContentLength != 0 {
		writeAuthError(w, session.RequestId, auth.InvalidRequest)
		return
	}
	out, err := g.admin.RevokeEnrollmentToken(r.Context(), &am.RevokeEnrollmentTokenRequest{Actor: adminActor(identity), TokenId: id})
	if err != nil {
		writeAgentAdministrationError(w, session.RequestId, err)
		return
	}
	writeJSON(w, http.StatusOK, toEnrollmentTokenJSON(out.GetToken()))
}

// toGroupJSON chuyển nhóm từ protobuf sang UUID, tên và giờ UTC theo OpenAPI.
func toGroupJSON(group *am.AgentGroup) groupJSON {
	return groupJSON{
		GroupID: group.GetGroupId(), Name: group.GetName(), CreatedAt: group.GetCreatedAt().AsTime(),
		ParentID: optionalMachineText(group.GetParentId()), Revision: group.GetRevision(),
	}
}

// toEnrollmentTokenJSON chỉ chiếu các trường OpenAPI, kể cả revoked_at null.
func toEnrollmentTokenJSON(token *am.EnrollmentToken) enrollmentTokenJSON {
	return enrollmentTokenJSON{
		TokenID: token.GetTokenId(), GroupID: token.GetGroupId(), CreatedAt: token.GetCreatedAt().AsTime(),
		CreatedBy: token.GetCreatedBy(), ExpiresAt: token.GetExpiresAt().AsTime(), MaxUses: token.GetMaxUses(),
		UsedCount: token.GetUsedCount(), RevokedAt: optionalTime(token.GetRevokedAt()), Status: token.GetStatus(),
	}
}

// writeAgentAdministrationError chỉ chuyển reason hợp lệ của đúng domain
// Agent Management. Lỗi mTLS hoặc lỗi lạ trả 503 với nội dung ổn định.
func writeAgentAdministrationError(w http.ResponseWriter, id string, err error) {
	st := status.Convert(err)
	if st != nil {
		for _, detail := range st.Details() {
			info, ok := detail.(*errdetails.ErrorInfo)
			if !ok || info.GetDomain() != contract.Domain {
				continue
			}
			switch {
			case st.Code() == codes.InvalidArgument && info.Reason == auth.InvalidRequest,
				st.Code() == codes.PermissionDenied && info.Reason == auth.Forbidden:
				writeAuthError(w, id, info.Reason)
				return
			case st.Code() == codes.NotFound && info.Reason == auth.NotFound:
				writeError(w, id, http.StatusNotFound, auth.NotFound, "Không tìm thấy đối tượng.")
				return
			case st.Code() == codes.AlreadyExists && info.Reason == contract.GroupNameConflict:
				writeError(w, id, http.StatusConflict, info.Reason, "Tên nhóm đã được dùng.")
				return
			case st.Code() == codes.FailedPrecondition && groupRefusals[info.Reason] != "":
				writeError(w, id, http.StatusConflict, info.Reason, groupRefusals[info.Reason])
				return
			case st.Code() == codes.FailedPrecondition && (info.Reason == contract.ApprovalStale ||
				info.Reason == contract.ApprovalExpired || info.Reason == contract.ApprovalRejected || info.Reason == contract.ApprovalAlreadyDecided):
				writeError(w, id, http.StatusConflict, info.Reason, "Hồ sơ đăng ký không còn khớp quyết định.")
				return
			case st.Code() == codes.FailedPrecondition && info.Reason == contract.ApprovalGroupChanged:
				writeError(w, id, http.StatusConflict, info.Reason, "Máy vừa được chuyển sang nhóm khác. Kiểm lại rồi duyệt.")
				return
			case st.Code() == codes.FailedPrecondition && enrollcontract.IsTokenFailure(info.GetReason()):
				writeError(w, id, http.StatusConflict, info.Reason, "Hãy đăng ký lại bằng token mới.")
				return
			}
		}
	}
	writeError(w, id, http.StatusServiceUnavailable, contract.ServiceUnavailable, "Tạm thời không thể thực hiện thao tác.")
}
