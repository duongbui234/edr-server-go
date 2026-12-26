package apigateway

import (
	"net/http"
	"slices"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uninstallcodecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// maxLifecycleBody là trần thân của ba tuyến vòng đời Agent (LLD 9.7 mục 8.4): đủ cho lý do 500 ký tự tiếng Việt.
const maxLifecycleBody = 4 << 10

// WithAgentLifecycle gắn client mTLS của đường huỷ đăng ký, mã gỡ và cấp lại bí mật (LLD 9.7 mục 8.3), chạy cùng cổng với
// phần quản trị của Agent Management. Không gắn, hoặc gắn nil, thì ba tuyến đó trả 503.
func WithAgentLifecycle(client am.AgentLifecycleServiceClient) Option {
	return func(g *gateway) { g.lifecycle = client }
}

// registerLifecycle nối ba tuyến vòng đời Agent (LLD 9.7 mục 8.4) với hành động mà Identity & Access phải trả về cho đúng mẫu
// tuyến đó.
func (g *gateway) registerLifecycle() {
	g.protected(http.MethodPost, contract.UnenrollAgentPath, contract.UnenrollAction, g.withLifecycle(g.unenrollAgent))
	g.protected(http.MethodPost, contract.UninstallCodesPath, contract.UninstallCodesAction, g.withLifecycle(g.issueUninstallCode))
	g.protected(http.MethodPost, contract.RotateUninstallSecretPath, contract.UninstallCodesAction, g.withLifecycle(g.rotateUninstallSecret))
}

// withLifecycle chỉ gọi next khi đã gắn client; chưa gắn thì trả 503 thay vì gọi qua con trỏ nil. Kiểm sau Check, nên người
// không có quyền vẫn nhận 401 hay 403.
func (g *gateway) withLifecycle(next protectedHandler) protectedHandler {
	return func(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
		if g.lifecycle == nil {
			writeAuthError(w, session.GetRequestId(), auth.Unavailable)
			return
		}
		next(w, r, session, actor)
	}
}

// installationPath đọc Máy và bản cài từ đường dẫn, viết lại bằng chữ thường. Agent Management kiểm hai ID có thuộc nhau
// không. Trả false khi một trong hai sai dạng, hoặc địa chỉ có tham số mà các tuyến này không nhận.
func installationPath(r *http.Request) (machineID, agentID string, ok bool) {
	machineID, machineOK := canonicalUUID(r.PathValue("machine_id"))
	agentID, agentOK := canonicalUUID(r.PathValue("agent_id"))
	return machineID, agentID, machineOK && agentOK && r.URL.RawQuery == ""
}

// reasonBody là thân của hai tuyến chỉ cần lý do. Người thực hiện không nằm ở đây: lấy từ phiên đã kiểm.
type reasonBody struct {
	Reason string `json:"reason"` // Một dòng 1–500 ký tự (Đ2); khoảng trắng hai đầu bị cắt.
}

// unenrollAgent huỷ đăng ký một bản cài và trả lần huỷ có hiệu lực (LLD 9.7 mục 3.2). Đã huỷ từ trước thì vẫn trả 200 với lần
// huỷ cũ và existing là true. Thân sai khuôn trả 400 mà không gọi Agent Management.
//
// Tham số:
//   - session: yêu cầu đã gửi Check, cho ID của yêu cầu trong lỗi.
//   - actor:   danh tính và phạm vi nhóm do Check trả, không lấy gì từ trình duyệt.
func (g *gateway) unenrollAgent(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body reasonBody
	machineID, agentID, ok := installationPath(r)
	if !ok || !readBodyWithin(w, r, &body, maxLifecycleBody) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	reason, ok := contract.CleanLifecycleReason(body.Reason)
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.lifecycle.UnenrollAgent(r.Context(), &am.UnenrollAgentRequest{
		Actor: adminActor(actor), MachineId: machineID, AgentId: agentID, Reason: reason,
	})
	if err != nil {
		writeLifecycleError(w, session.GetRequestId(), err)
		return
	}
	done := out.GetUnenrollment()
	if done.GetUnenrolledAt() == nil { // Sai hợp đồng: không được báo đã huỷ khi server không nói vậy.
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		UnenrolledAt   time.Time `json:"unenrolled_at"`   // Giờ server huỷ.
		UnenrolledBy   string    `json:"unenrolled_by"`   // Tên đăng nhập của người huỷ, có thể là người khác khi existing.
		Reason         string    `json:"reason"`          // Lý do đã lưu; Console hiện như văn bản thường.
		Existing       bool      `json:"existing"`        // true khi đã huỷ từ trước và lần gọi này không đổi gì.
		ClosedRequests int32     `json:"closed_requests"` // Số yêu cầu cài lại lần huỷ đã đóng.
	}{done.GetUnenrolledAt().AsTime(), done.GetUnenrolledByName(), done.GetReason(), out.GetExisting(), out.GetClosedRequests()})
}

// issueUninstallCode lấy một mã gỡ (LLD 9.7 mục 4.4) và trả 201. Đây là phản hồi duy nhất có mã: nó mang Cache-Control:
// no-store do ServeHTTP đặt cho mọi phản hồi API, và mã không vào log, header hay thông điệp lỗi. Mất phản hồi thì người dùng
// lấy mã mới; Gateway không tự gọi lại. Mã tới đây là chuỗi trong message protobuf nên không xoá được khỏi bộ nhớ; nó chỉ sống
// tới khi yêu cầu xong, không được chép vào chỗ nào sống lâu hơn. Tham số như unenrollAgent.
func (g *gateway) issueUninstallCode(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body struct {
		reasonBody
		ExpiresInSeconds int64 `json:"expires_in_seconds"` // Hạn của mã, 1 giờ tới 7 ngày.
	}
	machineID, agentID, ok := installationPath(r)
	if !ok || !readBodyWithin(w, r, &body, maxLifecycleBody) || !validCodeTTL(body.ExpiresInSeconds) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	reason, ok := contract.CleanLifecycleReason(body.Reason)
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.lifecycle.IssueUninstallCode(r.Context(), &am.IssueUninstallCodeRequest{
		Actor: adminActor(actor), MachineId: machineID, AgentId: agentID, Reason: reason, ExpiresInSeconds: body.ExpiresInSeconds,
	})
	if err != nil {
		writeLifecycleError(w, session.GetRequestId(), err)
		return
	}
	record := out.GetRecord()
	// Sai hợp đồng: thiếu mã hay thiếu hạn thì người ở tại Máy không dùng được.
	if out.GetCode() == "" || record.GetIssuedAt() == nil || record.GetExpiresAt() == nil {
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		Code      string    `json:"code"`       // 16 ký tự chia bốn nhóm, chỉ trả lần này.
		IssuedAt  time.Time `json:"issued_at"`  // Giờ cấp.
		ExpiresAt time.Time `json:"expires_at"` // Giờ hết hạn ghi trong mã, đã làm tròn lên phút.
	}{out.GetCode(), record.GetIssuedAt().AsTime(), record.GetExpiresAt().AsTime()})
}

// rotateUninstallSecret yêu cầu cấp lại bí mật mã gỡ (LLD 9.7 mục 6.2). Trả 202 chứ không phải 200: bí mật mới chỉ có hiệu
// lực sau khi Agent xác nhận đã lưu. existing là true khi giữ lại bí mật đang chờ; các mã đã cấp vẫn vừa bị huỷ. Tham số như
// unenrollAgent.
func (g *gateway) rotateUninstallSecret(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body reasonBody
	machineID, agentID, ok := installationPath(r)
	if !ok || !readBodyWithin(w, r, &body, maxLifecycleBody) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	reason, ok := contract.CleanLifecycleReason(body.Reason)
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.lifecycle.RotateUninstallSecret(r.Context(), &am.RotateUninstallSecretRequest{
		Actor: adminActor(actor), MachineId: machineID, AgentId: agentID, Reason: reason,
	})
	if err != nil {
		writeLifecycleError(w, session.GetRequestId(), err)
		return
	}
	waiting := out.GetRotation()
	if waiting.GetRequestedAt() == nil { // Sai hợp đồng, như unenrollAgent.
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return
	}
	writeJSON(w, http.StatusAccepted, struct {
		RequestedAt time.Time `json:"requested_at"` // Giờ yêu cầu.
		RequestedBy string    `json:"requested_by"` // Tên đăng nhập của người yêu cầu.
		Existing    bool      `json:"existing"`     // true khi giữ lại bí mật đang chờ.
	}{waiting.GetRequestedAt().AsTime(), waiting.GetRequestedByName(), out.GetExisting()})
}

// validCodeTTL kiểm hạn của mã gỡ, tính bằng giây: từ 1 giờ tới 7 ngày (Q25). So theo giây như validCommandTTL: số quá lớn đổi
// sang time.Duration sẽ tràn và lọt vào khoảng.
func validCodeTTL(seconds int64) bool {
	return seconds >= int64(uninstallcodecontract.MinTTL/time.Second) && seconds <= int64(uninstallcodecontract.MaxTTL/time.Second)
}

// lifecycleRefusals là câu trả cho mỗi lý do Agent Management từ chối (LLD 9.7 mục 8.4). Mọi lý do trong bảng ra HTTP 409 với
// mã cùng tên.
var lifecycleRefusals = map[string]string{
	contract.AgentUnsupported:         "Agent trên Máy này chưa biết kiểm mã gỡ. Hãy nâng cấp Agent.",
	contract.UninstallSecretNotStored: "Agent chưa từng xác nhận đã lưu bí mật mã gỡ.",
	contract.UninstallSecretLost:      "Agent đã báo mất bí mật mã gỡ.",
}

// endedReasons là các giá trị ended_reason được trả ra ngoài, cùng tập với kết quả tạo lệnh (contract.TargetAgentEnded).
var endedReasons = []string{"replaced", "unenrolled", "uninstalled", "certificate_revoked", "certificate_expired"}

// writeLifecycleError đổi lỗi của Agent Management sang lỗi HTTPS cho ba tuyến vòng đời Agent. Mã cố định; thông điệp nội bộ
// không ra ngoài, kể cả khi nó lỡ chứa mã. Lỗi không có trong bảng trả 503, kể cả PERMISSION_DENIED không có lý do: đó là
// mTLS từ chối API Gateway, không phải lỗi của người dùng.
func writeLifecycleError(w http.ResponseWriter, id string, err error) {
	code, reason := status.Code(err), rpcerr.Reason(err)
	switch {
	case code == codes.InvalidArgument:
		writeAuthError(w, id, auth.InvalidRequest)
	case code == codes.PermissionDenied && reason == auth.Forbidden:
		writeAuthError(w, id, auth.Forbidden)
	case code == codes.NotFound && reason == auth.NotFound:
		writeError(w, id, http.StatusNotFound, reason, "Không tìm thấy bản cài này của Máy.")
	case code == codes.FailedPrecondition && reason == contract.AgentEnded:
		writeAgentEnded(w, id, rpcerr.Metadata(err)[contract.EndedReasonKey])
	case code == codes.FailedPrecondition && lifecycleRefusals[reason] != "":
		writeError(w, id, http.StatusConflict, reason, lifecycleRefusals[reason])
	default:
		writeAuthError(w, id, auth.Unavailable)
	}
}

// writeAgentEnded trả AGENT_ENDED kèm ended_reason ở ngay thân lỗi, để Console nói đúng vì sao. endedReason lấy từ metadata
// của lỗi; vắng hay lạ thì ra null thay vì chuyển nguyên một chuỗi chưa biết ra ngoài.
func writeAgentEnded(w http.ResponseWriter, id, endedReason string) {
	if !slices.Contains(endedReasons, endedReason) {
		endedReason = ""
	}
	w.Header().Set("Cache-Control", "no-store") // Như writeError: phản hồi lỗi gắn với một phiên.
	writeJSON(w, http.StatusConflict, map[string]any{
		"code": contract.AgentEnded, "message": "Bản cài này đã kết thúc hoặc không nối về EDR Server được nữa.", "request_id": id,
		contract.EndedReasonKey: optionalMachineText(endedReason),
	})
}

// unenrollmentJSON là lần huỷ đăng ký của một bản cài trong chi tiết Máy (LLD 9.7 mục 8.3).
type unenrollmentJSON struct {
	UnenrolledAt     *time.Time `json:"unenrolled_at"`      // Giờ server huỷ.
	UnenrolledByName string     `json:"unenrolled_by_name"` // Tên đăng nhập của người huỷ.
	Reason           string     `json:"reason"`             // Lý do người đó nhập; Console hiện như văn bản thường.
}

// secretRotationJSON là lần cấp lại bí mật đang chờ Agent nhận.
type secretRotationJSON struct {
	RequestedAt     *time.Time `json:"requested_at"`      // Giờ yêu cầu.
	RequestedByName string     `json:"requested_by_name"` // Tên đăng nhập của người yêu cầu.
	Reason          string     `json:"reason"`            // Lý do người đó nhập.
}

// uninstallCodeJSON là hồ sơ một lần cấp mã gỡ. Không có trường nào chứa mã: cả ba vai trò đọc được hồ sơ này.
type uninstallCodeJSON struct {
	IssuedAt     *time.Time `json:"issued_at"`      // Giờ cấp.
	ExpiresAt    *time.Time `json:"expires_at"`     // Giờ hết hạn ghi trong mã.
	IssuedByName string     `json:"issued_by_name"` // Tên đăng nhập của người lấy mã.
	Reason       string     `json:"reason"`         // Lý do người đó nhập.
	Status       string     `json:"status"`         // superseded, voided, expired hoặc usable, xét theo thứ tự đó.
	VoidedAt     *time.Time `json:"voided_at"`      // Lần Cấp lại đã huỷ mã; null khi mã chưa bị huỷ.
}

// installationUninstallJSON là mọi điều về việc gỡ một bản cài.
type installationUninstallJSON struct {
	CodeAvailability     string              `json:"code_availability"`      // available, unsupported, not_stored hoặc lost.
	Rotation             *secretRotationJSON `json:"rotation"`               // null khi không có lần cấp lại nào đang chờ.
	LastCode             *uninstallCodeJSON  `json:"last_code"`              // Lần cấp mã gần nhất; null khi chưa cấp.
	UsableCodes          int32               `json:"usable_codes"`           // Số mã sẽ bị huỷ nếu bấm Cấp lại bí mật.
	UninstalledAt        *time.Time          `json:"uninstalled_at"`         // Giờ nhận tin gỡ; null khi chưa có xác nhận.
	Verdict              *string             `json:"verdict"`                // valid, expired, voided, unknown hoặc unverified; null khi chưa có tin gỡ.
	SecretDoubtfulSince  *time.Time          `json:"secret_doubtful_since"`  // Giờ khôi phục database mà Máy chưa nối lại đủ lâu từ đó; mã có thể sai.
	QuarantinedFiles     int32               `json:"quarantined_files"`      // Số tệp cách ly sẽ mất khi gỡ.
	QuarantineIncomplete bool                `json:"quarantine_incomplete"`  // Số trên có thể thiếu.
	UsedCodeExpiresAt    *time.Time          `json:"used_code_expires_at"`   // Giờ hết hạn của mã đã dùng để gỡ; null khi chưa gỡ hoặc tin gỡ không nói.
	UnverifiedRestoredAt *time.Time          `json:"unverified_restored_at"` // Lần khôi phục database làm verdict thành unverified; null với kết luận khác.
}

// toUnenrollmentJSON chuyển lần huỷ đăng ký; nil khi bản cài chưa bị huỷ hoặc Agent Management bản cũ chưa gửi.
func toUnenrollmentJSON(in *am.AgentUnenrollment) *unenrollmentJSON {
	if in == nil {
		return nil
	}
	return &unenrollmentJSON{UnenrolledAt: optionalTime(in.GetUnenrolledAt()), UnenrolledByName: in.GetUnenrolledByName(), Reason: in.GetReason()}
}

// toUninstallJSON chuyển phần gỡ của một bản cài; nil khi Agent Management bản cũ chưa gửi, để Console nói là chưa biết thay
// vì đoán.
func toUninstallJSON(in *am.InstallationUninstall) *installationUninstallJSON {
	if in == nil {
		return nil
	}
	out := &installationUninstallJSON{
		CodeAvailability: in.GetCodeAvailability(), UsableCodes: in.GetUsableCodes(), UninstalledAt: optionalTime(in.GetUninstalledAt()),
		Verdict: optionalMachineText(in.GetVerdict()), SecretDoubtfulSince: optionalTime(in.GetSecretDoubtfulSince()),
		QuarantinedFiles: in.GetQuarantinedFiles(), QuarantineIncomplete: in.GetQuarantineIncomplete(),
		UsedCodeExpiresAt: optionalTime(in.GetUsedCodeExpiresAt()), UnverifiedRestoredAt: optionalTime(in.GetUnverifiedRestoredAt()),
	}
	if rotation := in.GetRotation(); rotation != nil {
		out.Rotation = &secretRotationJSON{
			RequestedAt: optionalTime(rotation.GetRequestedAt()), RequestedByName: rotation.GetRequestedByName(), Reason: rotation.GetReason(),
		}
	}
	if code := in.GetLastCode(); code != nil {
		out.LastCode = &uninstallCodeJSON{
			IssuedAt: optionalTime(code.GetIssuedAt()), ExpiresAt: optionalTime(code.GetExpiresAt()), IssuedByName: code.GetIssuedByName(),
			Reason: code.GetReason(), Status: code.GetStatus(), VoidedAt: optionalTime(code.GetVoidedAt()),
		}
	}
	return out
}
