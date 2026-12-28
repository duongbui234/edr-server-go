package apigateway

// Các tuyến quy tắc email (06.19 mục 22.3). Identity & Access đã kiểm vai trò, và Origin cùng CSRF cho tuyến ghi; Alert
// Management kiểm lại vai trò, phạm vi toàn bộ nhóm, giá trị từng ô và số bản.

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	integrations "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// WithEmailRules gắn client quản trị quy tắc email của Alert Management. nil thì các tuyến trả 503.
func WithEmailRules(client alertsv1.EmailRuleServiceClient) Option {
	return func(g *gateway) { g.emailRules = client }
}

// registerEmailRules nối bốn tuyến quy tắc email. Cả đọc cũng đòi quyền ghi: danh sách mang địa chỉ người nhận.
func (g *gateway) registerEmailRules() {
	g.protected(http.MethodGet, contract.EmailRulesPath, integrations.EmailRulesWrite, g.listEmailRules)
	g.protected(http.MethodPost, contract.EmailRulesPath, integrations.EmailRulesWrite, g.createEmailRule)
	g.protected(http.MethodPut, contract.EmailRulePath, integrations.EmailRulesWrite, g.updateEmailRule)
	g.protected(http.MethodDelete, contract.EmailRulePath, integrations.EmailRulesWrite, g.deleteEmailRule)
}

// emailRuleBody là phần người dùng nhập, chung cho tạo và sửa.
type emailRuleBody struct {
	Name          string   `json:"name"`           // Tên quy tắc.
	MinSeverity   uint32   `json:"min_severity"`   // Mức thấp nhất được gửi.
	GroupID       string   `json:"group_id"`       // Rỗng: mọi nhóm.
	Sources       []string `json:"sources"`        // Nguồn cảnh báo được gửi.
	Recipients    []string `json:"recipients"`     // Địa chỉ nhận, giữ nguyên thứ tự để lỗi chỉ đúng dòng.
	DigestMinutes uint32   `json:"digest_minutes"` // Số phút gom thư.
	Enabled       bool     `json:"enabled"`        // false: không xét cảnh báo mới.
}

// spec đổi thân sang message của RPC.
func (b emailRuleBody) spec() *alertsv1.EmailRuleSpec {
	return &alertsv1.EmailRuleSpec{
		Name: b.Name, MinSeverity: b.MinSeverity, GroupId: b.GroupID, Sources: b.Sources,
		Recipients: b.Recipients, DigestMinutes: b.DigestMinutes, Enabled: b.Enabled,
	}
}

// emailRuleJSON là một quy tắc trả cho Console.
type emailRuleJSON struct {
	RuleID string `json:"rule_id"` // UUID của quy tắc.
	emailRuleBody
	Revision     uint64 `json:"revision"`      // Gửi lại khi sửa hay xoá.
	UpdatedAt    string `json:"updated_at"`    // UTC.
	GroupName    string `json:"group_name"`    // Rỗng với mọi nhóm.
	GroupDeleted bool   `json:"group_deleted"` // Nhóm đã xoá: quy tắc không còn khớp.
}

// publicEmailRule đổi một quy tắc của RPC sang JSON. Danh sách rỗng ra [] chứ không phải null.
func publicEmailRule(r *alertsv1.EmailRule) emailRuleJSON {
	spec := r.GetSpec()
	return emailRuleJSON{
		RuleID: r.GetRuleId(),
		emailRuleBody: emailRuleBody{
			Name: spec.GetName(), MinSeverity: spec.GetMinSeverity(), GroupID: spec.GetGroupId(),
			Sources: append([]string{}, spec.GetSources()...), Recipients: append([]string{}, spec.GetRecipients()...),
			DigestMinutes: spec.GetDigestMinutes(), Enabled: spec.GetEnabled(),
		},
		Revision: r.GetRevision(), UpdatedAt: eventTime(r.GetUpdatedAt()),
		GroupName: r.GetGroupName(), GroupDeleted: r.GetGroupDeleted(),
	}
}

// emailRuleListJSON là thân GET /api/v1/email-rules: quy tắc và tình trạng phần chờ giao.
type emailRuleListJSON struct {
	Rules              []emailRuleJSON `json:"rules"`
	MaxRules           uint32          `json:"max_rules"`           // Trần số quy tắc.
	PendingMatches     uint64          `json:"pending_matches"`     // Cảnh báo đã khớp chưa chuyển đi.
	OldestPendingAt    *string         `json:"oldest_pending_at"`   // null khi không chờ.
	GroupSyncedAt      *string         `json:"group_synced_at"`     // null khi chưa lần nào.
	ChangesPending     bool            `json:"changes_pending"`     // Bên gửi chưa nhận thay đổi quy tắc.
	UndeliveredMatches uint64          `json:"undelivered_matches"` // Không chuyển đi được trong 30 ngày.
	UnevaluatedAlerts  uint64          `json:"unevaluated_alerts"`  // Đang xét lỗi.
	ServerTime         *string         `json:"server_time"`         // Giờ Alert Management lúc đọc; null khi bản cũ.
}

// listEmailRules trả mọi quy tắc. Không nhận tham số.
func (g *gateway) listEmailRules(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := session.GetRequestId()
	if !g.emailRuleRequest(w, r, id) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), alertRPCTimeout)
	defer cancel()
	out, err := g.emailRules.ListEmailRules(ctx, &alertsv1.ListEmailRulesRequest{Actor: adminActor(actor), RequestId: id})
	if err != nil {
		writeEmailRuleError(w, id, err)
		return
	}
	body := emailRuleListJSON{
		Rules: make([]emailRuleJSON, 0, len(out.GetRules())), MaxRules: out.GetMaxRules(),
		PendingMatches: out.GetPendingMatches(), OldestPendingAt: optionalEventTime(out.GetOldestPendingAt()),
		GroupSyncedAt: optionalEventTime(out.GetGroupSyncedAt()), ChangesPending: out.GetChangesPending(),
		UndeliveredMatches: out.GetUndeliveredMatches(), UnevaluatedAlerts: out.GetUnevaluatedAlerts(),
		ServerTime: optionalEventTime(out.GetServerTime()),
	}
	for _, rule := range out.GetRules() {
		body.Rules = append(body.Rules, publicEmailRule(rule))
	}
	writeJSON(w, http.StatusOK, body)
}

// createEmailRule tạo quy tắc và trả nó với mã 201.
func (g *gateway) createEmailRule(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := session.GetRequestId()
	if !g.emailRuleRequest(w, r, id) {
		return
	}
	var body emailRuleBody
	if !readJSON(w, r, &body) {
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), alertRPCTimeout)
	defer cancel()
	out, err := g.emailRules.CreateEmailRule(ctx, &alertsv1.CreateEmailRuleRequest{
		Actor: adminActor(actor), RequestId: id, Spec: body.spec(), // Người làm lấy từ Check, không từ thân.
	})
	if err != nil {
		writeEmailRuleError(w, id, err)
		return
	}
	writeJSON(w, http.StatusCreated, publicEmailRule(out.GetRule()))
}

// updateEmailRule thay toàn bộ nội dung quy tắc trong đường dẫn, kèm số bản người sửa đang thấy.
func (g *gateway) updateEmailRule(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := session.GetRequestId()
	ruleID := r.PathValue(contract.EmailRuleID)
	if !g.emailRuleRequest(w, r, id) {
		return
	}
	var body struct {
		Revision uint64 `json:"revision"`
		emailRuleBody
	}
	if uuid.Validate(ruleID) != nil || !readJSON(w, r, &body) || body.Revision == 0 {
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), alertRPCTimeout)
	defer cancel()
	out, err := g.emailRules.UpdateEmailRule(ctx, &alertsv1.UpdateEmailRuleRequest{
		Actor: adminActor(actor), RequestId: id, RuleId: ruleID, Revision: body.Revision, Spec: body.spec(),
	})
	if err != nil {
		writeEmailRuleError(w, id, err)
		return
	}
	writeJSON(w, http.StatusOK, publicEmailRule(out.GetRule()))
}

// deleteEmailRule xoá quy tắc trong đường dẫn ở đúng số bản trong ?revision=.
func (g *gateway) deleteEmailRule(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := session.GetRequestId()
	ruleID := r.PathValue(contract.EmailRuleID)
	query, err := url.ParseQuery(r.URL.RawQuery)
	revision, revisionErr := strconv.ParseUint(query.Get("revision"), 10, 64)
	if uuid.Validate(ruleID) != nil || err != nil || len(query) != 1 || len(query["revision"]) != 1 || revisionErr != nil || revision == 0 {
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	if g.emailRules == nil {
		writeAuthError(w, id, auth.Unavailable)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), alertRPCTimeout)
	defer cancel()
	if _, err := g.emailRules.DeleteEmailRule(ctx, &alertsv1.DeleteEmailRuleRequest{
		Actor: adminActor(actor), RequestId: id, RuleId: ruleID, Revision: revision,
	}); err != nil {
		writeEmailRuleError(w, id, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// emailRuleRequest kiểm hai điều chung của các tuyến không nhận tham số truy vấn: không có tham số nào, và Gateway đã
// được gắn client. Sai thì tự trả lỗi và trả false.
func (g *gateway) emailRuleRequest(w http.ResponseWriter, r *http.Request, id string) bool {
	if r.URL.RawQuery != "" {
		writeAuthError(w, id, auth.InvalidRequest)
		return false
	}
	if g.emailRules == nil {
		writeAuthError(w, id, auth.Unavailable)
		return false
	}
	return true
}

// emailRuleRefusals là câu trả 409 cho mỗi lý do Alert Management từ chối lưu; mã ra HTTP trùng tên lý do.
var emailRuleRefusals = map[string]struct {
	code    codes.Code // Mã gRPC đi cùng lý do.
	message string     // Câu cho người dùng.
}{
	contract.VersionConflictReason: {codes.Aborted, "Quy tắc đã được người khác lưu. Hãy tải lại rồi sửa tiếp."},
	contract.EmailRuleNameReason:   {codes.AlreadyExists, "Đã có quy tắc cùng tên."},
	contract.EmailRuleLimitReason: {codes.FailedPrecondition,
		fmt.Sprintf("Đã đủ %d quy tắc. Hãy xoá bớt.", contract.MaxEmailRules)},
	contract.GroupUnknownReason: {codes.FailedPrecondition, "Chưa chọn được nhóm này. Hãy chọn \"Mọi nhóm\"."},
}

// writeEmailRuleError đổi lỗi của Alert Management sang REST. Chỉ các quyết định đã biết đi ra; lỗi khác là 503 và
// thông báo gRPC không đi ra. Trường sai là 400 kèm mã từng ô (06.19 mục 22.3).
func writeEmailRuleError(w http.ResponseWriter, id string, err error) {
	code, reason := status.Code(err), rpcerr.Reason(err)
	if refusal, ok := emailRuleRefusals[reason]; ok && refusal.code == code {
		writeError(w, id, http.StatusConflict, reason, refusal.message)
		return
	}
	switch {
	case code == codes.InvalidArgument && reason == contract.ValidationFailedReason:
		fields := map[string]string{}
		for _, detail := range status.Convert(err).Details() {
			if bad, ok := detail.(*errdetails.BadRequest); ok {
				for _, violation := range bad.GetFieldViolations() {
					fields[violation.GetField()] = violation.GetReason() // Tên ô → mã; không có giá trị người dùng gõ.
				}
			}
		}
		writeFieldError(w, id, http.StatusBadRequest, auth.ValidationFailed, "Dữ liệu không đáp ứng yêu cầu.", fields)
	case code == codes.InvalidArgument:
		writeAuthError(w, id, auth.InvalidRequest)
	case code == codes.NotFound && reason == contract.EmailRuleNotFoundReason:
		writeError(w, id, http.StatusNotFound, auth.NotFound, "Không tìm thấy quy tắc.")
	case code == codes.PermissionDenied:
		// Alert Management đòi phạm vi toàn bộ nhóm, điều Identity & Access không kiểm.
		writeAuthError(w, id, auth.Forbidden)
	default:
		writeAuthError(w, id, auth.Unavailable)
	}
}
