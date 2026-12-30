package apigateway

// Các tuyến của thẻ Gói luật (06.16 mục 24.3): xem các gói Detection engine đang giữ, xem trước, áp dụng và gỡ một gói.
// Identity & Access đã kiểm vai trò, Origin và CSRF trước khi tới đây; Detection engine kiểm lại vai trò
// Administrator và phạm vi toàn bộ nhóm, rồi ghi kiểm toán.

import (
	"mime"
	"net/http"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	rules "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	packages "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// WithRulePackages gắn client mTLS của phần gói luật ở Detection engine, cùng cổng với WithDetectionEngine. Không
// gắn, hoặc gắn nil, thì các tuyến gói luật trả 503.
func WithRulePackages(client dev1.RulePackageAdminServiceClient) Option {
	return func(g *gateway) { g.rulePackages = client }
}

// registerRulePackages nối bốn tuyến gói luật với hành động mà Identity & Access phải trả về cho đúng mẫu tuyến đó.
// Quyền là của kho gói (packages.*), không phải rules.*: SOC Analyst viết được luật nhưng không áp dụng được gói.
func (g *gateway) registerRulePackages() {
	g.protected(http.MethodGet, rules.RulePackagesPath, packages.PackagesRead, g.withRulePackages(g.listRulePackages))
	g.protected(http.MethodGet, rules.RulePackagePreviewPath, packages.PackagesRead, g.withRulePackages(g.previewRulePackage))
	g.protected(http.MethodPost, rules.RulePackageApplyPath, packages.PackagesWrite, g.withRulePackages(g.applyRulePackage))
	g.protected(http.MethodPost, rules.RulePackageRemovePath, packages.PackagesWrite, g.withRulePackages(g.removeRulePackage))
}

// withRulePackages chỉ gọi next khi Gateway đã được gắn client; chưa gắn thì trả 503, sau Check như withRules.
//
// Tham số next là handler của một tuyến gói luật, dùng g.rulePackages mà không kiểm lại.
func (g *gateway) withRulePackages(next protectedHandler) protectedHandler {
	return func(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
		if g.rulePackages == nil {
			writeAuthError(w, session.GetRequestId(), auth.Unavailable)
			return
		}
		next(w, r, session, actor)
	}
}

// rulePackageJSON là một gói Detection engine đang giữ.
type rulePackageJSON struct {
	PackageID      string            `json:"package_id"`       // Lần nhập hiện tại; dùng để xem trước và áp dụng.
	Name           string            `json:"name"`             // Tên gói; mỗi tên có tối đa một bản đang dùng.
	Title          string            `json:"title"`            // Tên cho người đọc.
	Version        string            `json:"version"`          // Ba số.
	ReleasedAt     *string           `json:"released_at"`      // Giờ phát hành ghi trong gói.
	ImportedByName string            `json:"imported_by_name"` // Người nhập; rỗng khi gói được nhận lại từ kho.
	ReceivedAt     *string           `json:"received_at"`      // Lúc Detection engine nhận nội dung.
	State          string            `json:"state"`            // pending, rejected hoặc applied.
	RuleCount      uint32            `json:"rule_count"`       // Số luật trong tệp.
	Blocked        string            `json:"blocked"`          // none, key_removed, not_newer hoặc unknown.
	Problems       []ruleProblemJSON `json:"problems"`         // Các luật sai khi bị từ chối, đã cắt; [] khi không có.
	ProblemCount   uint32            `json:"problem_count"`    // Tổng số luật sai, kể cả phần bị cắt.
	AppliedAt      *string           `json:"applied_at"`       // Lúc áp dụng; null khi không phải bản đang dùng.
	AppliedByName  string            `json:"applied_by_name"`  // Ai áp dụng.
	RunningCount   uint32            `json:"running_count"`    // Số luật của gói đang chạy.
}

// ruleProblemJSON là một luật sai trong gói, dùng chung cho thẻ Gói luật và trang Gói cập nhật.
type ruleProblemJSON struct {
	RuleKey string `json:"rule_key"` // Mã luật trong gói; rỗng là lỗi của cả gói.
	Code    string `json:"code"`     // Mã lỗi ổn định, Console đổi sang câu.
	Detail  string `json:"detail"`   // Phần thay đổi của câu đó, tối đa 200 ký tự.
}

// rulePreviewJSON là việc sẽ làm nếu áp dụng gói ngay bây giờ.
type rulePreviewJSON struct {
	Package         rulePackageJSON  `json:"package"`          // Gói đang xem.
	PreviewToken    string           `json:"preview_token"`    // Gửi lại khi áp dụng, để chỉ áp dụng đúng bản đã xem.
	ReplacesVersion string           `json:"replaces_version"` // Phiên bản đang dùng sẽ bị thay; rỗng khi áp dụng lần đầu.
	Changes         []ruleChangeJSON `json:"changes"`          // Các luật có thay đổi.
	Unchanged       uint32           `json:"unchanged"`        // Số luật còn lại, không đổi gì.
	DropsVersions   []string         `json:"drops_versions"`   // Phiên bản nhỏ hơn đang chờ hay bị từ chối, sẽ rời kho cùng lúc.
}

// ruleChangeJSON là việc xảy ra với một luật.
type ruleChangeJSON struct {
	Kind           string `json:"kind"`                      // added, changed hoặc dropped.
	RuleKey        string `json:"rule_key"`                  // Mã luật trong gói.
	RuleID         string `json:"rule_id"`                   // Luật mới thì là ID nó sẽ có.
	Name           string `json:"name"`                      // Tên trong bản mới; luật bị bỏ thì tên hiện tại.
	Counting       bool   `json:"counting"`                  // true: luật đếm; false: luật lọc.
	ModeBefore     string `json:"mode_before,omitempty"`     // Vắng khi luật chưa có.
	ModeAfter      string `json:"mode_after"`                // Chế độ sau khi áp dụng.
	NoSlot         bool   `json:"no_slot"`                   // Hết chỗ nên không chạy được.
	ModeRemembered string `json:"mode_remembered,omitempty"` // Chế độ trước lúc tạm dừng; vắng khi luật không tạm dừng.
	RestSkipped    bool   `json:"rest_skipped"`              // Luật chạy lại, và đoạn đã nghỉ được ghi là bỏ qua.
}

// listRulePackages trả mọi gói Detection engine đang giữ, cho cả ba vai trò. Tham số truy vấn nào cũng là 400.
//
// Tham số:
//   - session: yêu cầu đã gửi Check, cho ID của yêu cầu trong lỗi.
//   - actor:   danh tính do Check trả, không lấy gì từ trình duyệt.
func (g *gateway) listRulePackages(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	// 100 gói bị từ chối, mỗi gói 32 KiB lỗi, gần chạm trần nhận mặc định 4 MiB của gRPC.
	out, err := g.rulePackages.ListRulePackages(r.Context(), &dev1.ListRulePackagesRequest{Actor: adminActor(actor)}, grpc.MaxCallRecvMsgSize(rules.MaxRulePackageReply))
	if err != nil {
		writeRulePackageError(w, session.GetRequestId(), err)
		return
	}
	list := make([]rulePackageJSON, 0, len(out.GetPackages())) // make thay vì nil để JSON là [] chứ không phải null.
	for _, p := range out.GetPackages() {
		one, ok := publicRulePackage(p)
		if !ok {
			writeAuthError(w, session.GetRequestId(), auth.Unavailable)
			return
		}
		list = append(list, one)
	}
	writeJSON(w, http.StatusOK, map[string]any{"packages": list})
}

// previewRulePackage trả việc sẽ làm nếu áp dụng gói ngay bây giờ. Không ghi gì nên là GET, và cả ba vai trò xem được.
//
// Lỗi: 400 khi ID sai khuôn; 404; 409 RULE_PACKAGE_CHANGED, RULE_PACKAGE_INVALID; 429 RULE_PACKAGE_PREVIEW_BUSY; 503.
// Tham số như listRulePackages.
func (g *gateway) previewRulePackage(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("package_id")
	if uuid.Validate(id) != nil || r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	// Gói 2.000 luật, mỗi luật một dòng có tên tới 200 ký tự, có thể vài MiB.
	out, err := g.rulePackages.PreviewRulePackage(r.Context(), &dev1.PreviewRulePackageRequest{Actor: adminActor(actor), PackageId: id},
		grpc.MaxCallRecvMsgSize(rules.MaxRulePackageReply))
	if err != nil {
		writeRulePackageError(w, session.GetRequestId(), err)
		return
	}
	body, ok := publicPreview(out)
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return
	}
	writeJSON(w, http.StatusOK, body)
}

// applyRulePackage áp dụng đúng bản xem trước mang mã preview_token trong thân, tất cả hoặc không gì cả, và trả gói sau
// khi áp dụng.
//
// Lỗi: 400; 403; 404; 409 RULE_PACKAGE_PREVIEW_STALE, RULE_PACKAGE_CHANGED, RULE_PACKAGE_KEY_REMOVED,
// RULE_PACKAGE_NOT_NEWER, RULE_PACKAGE_INVALID; 503. Riêng 503 không có nghĩa là chưa áp dụng: hạn 45 giây có thể hết
// đúng lúc Detection engine vừa ghi xong, nên Console phải đọc lại tình trạng gói. Tham số như listRulePackages.
func (g *gateway) applyRulePackage(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("package_id")
	var in struct {
		PreviewToken string `json:"preview_token"` // Mã của bản xem trước người dùng vừa đọc; Detection engine kiểm.
	}
	contentType, _, err := mime.ParseMediaType(singleHeader(r, "Content-Type"))
	if err != nil || contentType != "application/json" || r.URL.RawQuery != "" || uuid.Validate(id) != nil || !readJSON(w, r, &in) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.rulePackages.ApplyRulePackage(r.Context(), &dev1.ApplyRulePackageRequest{
		Actor: adminActor(actor), PackageId: id, PreviewToken: in.PreviewToken,
	})
	if err != nil {
		writeRulePackageError(w, session.GetRequestId(), err)
		return
	}
	one, ok := publicRulePackage(out.GetPackage())
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"package": one})
}

// removeRulePackage gỡ một gói ở tình trạng bất kỳ và trả số luật vừa bị Tạm dừng. expected_state trong thân là tình
// trạng người gỡ đang thấy: gói đã đổi tình trạng thì không gỡ.
//
// Lỗi: 400; 403; 404; 409 RULE_PACKAGE_CHANGED; 503. Như áp dụng, 503 không có nghĩa là chưa gỡ. Tham số như
// listRulePackages.
func (g *gateway) removeRulePackage(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("package_id")
	var in struct {
		ExpectedState string `json:"expected_state"` // pending, rejected hoặc applied.
	}
	contentType, _, err := mime.ParseMediaType(singleHeader(r, "Content-Type"))
	if err != nil || contentType != "application/json" || r.URL.RawQuery != "" || uuid.Validate(id) != nil || !readJSON(w, r, &in) ||
		rules.RulePackageState(in.ExpectedState) == dev1.RulePackageState_RULE_PACKAGE_STATE_UNSPECIFIED {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.rulePackages.RemoveRulePackage(r.Context(), &dev1.RemoveRulePackageRequest{
		Actor: adminActor(actor), PackageId: id, ExpectedState: rules.RulePackageState(in.ExpectedState),
	})
	if err != nil {
		writeRulePackageError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"paused": out.GetPaused()})
}

// publicRulePackage đổi một gói sang khuôn REST. Trả false khi gặp tình trạng Gateway chưa biết, tức Detection engine
// là bản mới hơn: báo tạm thời không dùng được thay vì hiện sai.
func publicRulePackage(p *dev1.RulePackage) (rulePackageJSON, bool) {
	state := rules.PackageStateName(p.GetState())
	return rulePackageJSON{
		PackageID:      p.GetPackageId(),
		Name:           p.GetName(),
		Title:          p.GetTitle(),
		Version:        p.GetVersion(),
		ReleasedAt:     optionalEventTime(p.GetReleasedAt()),
		ImportedByName: p.GetImportedByName(),
		ReceivedAt:     optionalEventTime(p.GetReceivedAt()),
		State:          state,
		RuleCount:      p.GetRuleCount(),
		Blocked:        rules.PackageBlockName(p.GetBlocked()),
		Problems:       publicRuleProblems(p.GetProblems()),
		ProblemCount:   p.GetProblemCount(),
		AppliedAt:      optionalEventTime(p.GetAppliedAt()),
		AppliedByName:  p.GetAppliedByName(),
		RunningCount:   p.GetRunningCount(),
	}, state != ""
}

// rpcRuleProblem là message về một luật sai của Detection engine hoặc của Update Service.
type rpcRuleProblem interface {
	GetRuleKey() string
	GetCode() string
	GetDetail() string
}

// publicRuleProblems đổi danh sách luật sai sang khuôn REST; [] khi không có.
func publicRuleProblems[P rpcRuleProblem](in []P) []ruleProblemJSON {
	out := make([]ruleProblemJSON, 0, len(in))
	for _, p := range in {
		out = append(out, ruleProblemJSON{RuleKey: p.GetRuleKey(), Code: p.GetCode(), Detail: p.GetDetail()})
	}
	return out
}

// publicPreview đổi bản xem trước sang khuôn REST. Trả false như publicRulePackage, kể cả khi loại thay đổi hay chế độ
// sau khi áp dụng là giá trị lạ: người dùng quyết định dựa vào đúng các trường này.
func publicPreview(in *dev1.PreviewRulePackageResponse) (rulePreviewJSON, bool) {
	one, ok := publicRulePackage(in.GetPackage())
	if !ok {
		return rulePreviewJSON{}, false
	}
	out := rulePreviewJSON{
		Package:         one,
		PreviewToken:    in.GetPreviewToken(),
		ReplacesVersion: in.GetReplacesVersion(),
		Changes:         make([]ruleChangeJSON, 0, len(in.GetChanges())), // [] khi bản mới giống hệt bản đang dùng.
		Unchanged:       in.GetUnchanged(),
		DropsVersions:   append([]string{}, in.GetDropsVersions()...), // Như trên.
	}
	for _, c := range in.GetChanges() {
		kind, after := rules.ChangeKindName(c.GetKind()), rules.ModeName(c.GetModeAfter())
		if kind == "" || after == "" {
			return rulePreviewJSON{}, false
		}
		out.Changes = append(out.Changes, ruleChangeJSON{
			Kind:           kind,
			RuleKey:        c.GetRuleKey(),
			RuleID:         c.GetRuleId(),
			Name:           c.GetName(),
			Counting:       c.GetCounting(),
			ModeBefore:     rules.ModeName(c.GetModeBefore()),
			ModeAfter:      after,
			NoSlot:         c.GetNoSlot(),
			ModeRemembered: rules.ModeName(c.GetModeRemembered()),
			RestSkipped:    c.GetRestSkipped(),
		})
	}
	return out, true
}

// rulePackageConflicts là câu cho người dùng của các lỗi 409 theo mã; Console rẽ nhánh theo mã chứ không theo câu.
var rulePackageConflicts = map[string]string{
	rules.RulePackageChangedReason:      "Gói luật vừa đổi tình trạng. Tải lại để xem tình trạng mới.",
	rules.RulePackagePreviewStaleReason: "Luật đã đổi từ lúc bạn xem. Hãy xem lại rồi áp dụng.",
	rules.RulePackageKeyRemovedReason:   "Khoá ký gói này đã bị gỡ khỏi server.",
	rules.RulePackageNotNewerReason:     "Đang dùng phiên bản bằng hoặc mới hơn.",
	rules.RulePackageInvalidReason:      "Bản server này không nhận một luật trong gói. Gỡ gói rồi nhập lại để xem luật nào.",
}

// writeRulePackageError đổi lỗi của Detection engine sang mã HTTP của mục 24.3. Mã chưa biết, lỗi kho và hết hạn là
// 503, không lộ chi tiết.
func writeRulePackageError(w http.ResponseWriter, id string, err error) {
	code, reason := status.Code(err), rpcerr.Reason(err)
	message, conflict := rulePackageConflicts[reason]
	switch {
	case conflict && (code == codes.Aborted || code == codes.FailedPrecondition):
		writeError(w, id, http.StatusConflict, reason, message)
	case code == codes.NotFound && reason == rules.RulePackageNotFoundReason:
		writeError(w, id, http.StatusNotFound, reason, "Không tìm thấy gói luật. Gói có thể đã bị gỡ hoặc vừa được nhập lại.")
	case code == codes.ResourceExhausted && reason == rules.RulePackagePreviewBusyReason:
		writeError(w, id, http.StatusTooManyRequests, reason, "Bạn đang có một lượt xem trước khác. Chờ nó xong rồi thử lại.")
	case code == codes.PermissionDenied && reason == auth.Forbidden: // Administrator không có phạm vi toàn bộ nhóm.
		writeAuthError(w, id, auth.Forbidden)
	case code == codes.InvalidArgument:
		writeAuthError(w, id, auth.InvalidRequest)
	default:
		writeAuthError(w, id, auth.Unavailable)
	}
}
