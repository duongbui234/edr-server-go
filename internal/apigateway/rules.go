package apigateway

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	rules "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// ruleRPCTimeout là hạn của mỗi RPC tới Detection engine: lượt đọc PostgreSQL
// cộng tối đa 2 giây Detection engine chờ đồng hồ kho.
const ruleRPCTimeout = 5 * time.Second

// iocImportRPCTimeout là hạn riêng của ImportIocList (06.17 mục 19): Detection engine đọc
// tệp STIX tới 16 MiB rồi ghi 10.000 dòng, lâu hơn mọi lời gọi khác.
const iocImportRPCTimeout = 20 * time.Second

// longRPCs là các RPC được hạn khác với hạn chung của kết nối nội bộ, theo tên đầy đủ của
// method. Context con không nới được hạn của context cha, nên phải chọn ngay ở interceptor.
var longRPCs = map[string]time.Duration{
	dev1.DetectionEngineService_ImportIocList_FullMethodName:       iocImportRPCTimeout,
	dev1.RulePackageAdminService_PreviewRulePackage_FullMethodName: rules.PreviewRulePackageTimeout,
	dev1.RulePackageAdminService_ApplyRulePackage_FullMethodName:   rules.ApplyRulePackageTimeout,
	dev1.RulePackageAdminService_RemoveRulePackage_FullMethodName:  rules.RemoveRulePackageTimeout,
	updatev1.PackageAdminService_AppendUpload_FullMethodName:       packagePartRPCTimeout,
	updatev1.PackageAdminService_RemovePackage_FullMethodName:      packageRemoveRPCTimeout,
}

// rpcTimeout trả hạn của một lời gọi nội bộ. method là tên đầy đủ do gRPC đưa vào
// interceptor; base là hạn chung của kết nối đó.
func rpcTimeout(method string, base time.Duration) time.Duration {
	if longer, ok := longRPCs[method]; ok {
		return longer
	}
	return base
}

// WithDetectionEngine gắn client mTLS của Detection engine. Không gắn, hoặc gắn
// nil, thì các tuyến luật trả 503.
func WithDetectionEngine(client dev1.DetectionEngineServiceClient) Option {
	return func(g *gateway) { g.rules = client }
}

// registerRules nối các tuyến luật (06.16 mục 10) với hành động mà Identity &
// Access phải trả về cho đúng mẫu tuyến đó.
func (g *gateway) registerRules() {
	g.protected(http.MethodGet, rules.RulesPath, rules.RulesRead, g.withRules(g.listRules))
	g.protected(http.MethodGet, rules.RulePath, rules.RulesRead, g.withRules(g.getRule))
	g.protected(http.MethodPost, rules.RulesPath, rules.RulesWrite, g.withRules(g.createRule))
	g.protected(http.MethodPost, rules.RulesCheckPath, rules.RulesWrite, g.withRules(g.checkRule))
	g.protected(http.MethodPost, rules.RuleVersionsPath, rules.RulesWrite, g.withRules(g.addRuleVersion))
	g.protected(http.MethodPost, rules.RuleModePath, rules.RulesWrite, g.withRules(g.setRuleMode))
	g.protected(http.MethodPost, rules.RulePreviewsPath, rules.RulesWrite, g.withRules(g.startPreview))
	g.protected(http.MethodGet, rules.RuleScansPath, rules.RulesRead, g.withRules(g.listScans))
	g.protected(http.MethodGet, rules.ScanMatchesPath, rules.RulesRead, g.withRules(g.scanMatches))
	g.protected(http.MethodPost, rules.ScanCancelPath, rules.RulesWrite, g.withRules(g.cancelPreview))
	g.protected(http.MethodPost, rules.ScanResolvePath, rules.RulesWrite, g.withRules(g.resolveGap))
	g.protected(http.MethodPost, rules.RuleRescansPath, rules.RulesWrite, g.withRules(g.startRescan))
}

// withRules chỉ gọi next khi API Gateway đã được gắn client Detection engine;
// chưa gắn thì trả 503. Kiểm lúc có yêu cầu, sau Check, nên người không có quyền
// vẫn nhận 401 hay 403 như thường.
//
// Tham số next là handler của một tuyến luật, dùng g.rules mà không kiểm lại.
func (g *gateway) withRules(next protectedHandler) protectedHandler {
	return func(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
		if g.rules == nil {
			writeAuthError(w, session.GetRequestId(), auth.Unavailable)
			return
		}
		next(w, r, session, actor)
	}
}

// getRule trả một luật và mọi phiên bản của nó. ID sai khuôn trả 400; không có
// hoặc đã xoá trả 404. Tham số như listRules.
func (g *gateway) getRule(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("rule_id")
	if uuid.Validate(id) != nil || r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	// Actor cho kiểm quyền ở Detection engine; RuleId là luật cần xem.
	out, err := g.rules.GetRule(r.Context(), &dev1.GetRuleRequest{Actor: adminActor(actor), RuleId: id})
	if err != nil {
		writeRuleError(w, session.GetRequestId(), err)
		return
	}
	detail := ruleDetailJSON{ruleJSON: publicRule(out.GetRule()), Versions: make([]ruleVersionJSON, 0, len(out.GetVersions()))}
	for _, v := range out.GetVersions() {
		detail.Versions = append(detail.Versions, ruleVersionJSON{
			Version:         v.GetVersion(),                    // Số phiên bản; cảnh báo cũ ghi số này.
			CreatedBy:       v.GetCreatedBy(),                  // Ai tạo, để lịch sử trả lời được ai đã đổi luật.
			CreatedAt:       eventTime(v.GetCreatedAt()),       // Cùng khuôn giờ với mọi tuyến khác.
			PackageVersion:  v.GetPackageVersion(),             // Bản gói đem phiên bản này tới, nếu có.
			ruleContentJSON: publicRuleContent(v.GetContent()), // Truy vấn và cách gộp đúng của phiên bản đó.
		})
	}
	writeJSON(w, http.StatusOK, detail)
}

// ruleContentJSON là nội dung một phiên bản luật.
type ruleContentJSON struct {
	Name            string   `json:"name"`             // Tên luật.
	Description     string   `json:"description"`      // Giải thích cho người xử lý cảnh báo.
	Query           string   `json:"query"`            // Truy vấn pipe; rỗng với luật không quét kho.
	EverySeconds    uint32   `json:"every_seconds"`    // Chu kỳ chạy; 1 là tức thời.
	WindowSeconds   uint32   `json:"window_seconds"`   // Cửa sổ đếm; 0 là luật lọc.
	AlertPerEvent   bool     `json:"alert_per_event"`  // Mỗi sự kiện một cảnh báo.
	EntityFields    []string `json:"entity_fields"`    // Trường dùng để gộp; rỗng là gộp theo Máy.
	GroupSeconds    uint32   `json:"group_seconds"`    // Độ dài cửa sổ gộp.
	CooldownSeconds uint32   `json:"cooldown_seconds"` // Khoảng cách tối thiểu giữa hai bản tin.
	SeverityID      uint32   `json:"severity_id"`      // Mức độ OCSF 2 tới 5; 0 là theo sự kiện.
	RiskScore       uint32   `json:"risk_score"`       // 0 tới 100.
	Attack          []string `json:"attack"`           // Mã MITRE ATT&CK.
}

// ruleJSON là một luật trong danh sách, cũng là phần đầu của chi tiết. Nội dung
// của phiên bản đang chạy nằm cùng cấp.
type ruleJSON struct {
	RuleID       string               `json:"rule_id"`               // UUID ổn định.
	Source       string               `json:"source"`                // system, vendor hoặc soc.
	Mode         string               `json:"mode"`                  // draft, trial, alert hoặc paused.
	ResumeMode   string               `json:"resume_mode,omitempty"` // Chế độ trước khi tạm dừng, cho nút "Chạy lại"; vắng mặt khi không tạm dừng.
	Version      uint32               `json:"version"`               // Phiên bản đang chạy.
	ChangeSeq    int64                `json:"change_seq"`            // Gửi lại khi sửa, để phát hiện hai người cùng sửa.
	MatchesToday uint64               `json:"matches_today"`         // Số khớp trong ngày phát hiện.
	Health       *ruleHealthJSON      `json:"health"`                // null: luật Nháp hoặc không quét kho.
	Package      *rulePackageLinkJSON `json:"package,omitempty"`     // Gói chứa luật; vắng mặt khi luật không thuộc gói nào.
	ruleContentJSON
}

// rulePackageLinkJSON là gói mà một luật thuộc về.
type rulePackageLinkJSON struct {
	Name            string `json:"name"`              // Tên gói.
	RuleKey         string `json:"rule_key"`          // Mã của luật trong gói.
	Version         string `json:"version"`           // Số của bản gói cuối cùng chứa luật.
	Present         bool   `json:"present"`           // Bản đang dùng còn chứa luật.
	KeyRemoved      bool   `json:"key_removed"`       // Gói đang dùng nhưng khoá ký đã bị gỡ.
	PausedByPackage bool   `json:"paused_by_package"` // Gói tạm dừng luật và chưa ai đổi từ đó.
}

// ruleHealthJSON là tình trạng chạy của một luật.
type ruleHealthJSON struct {
	LastOKAt  *string `json:"last_ok_at"` // Lần chạy xong gần nhất; null là chưa lần nào.
	ScannedTo string  `json:"scanned_to"` // Đã xét hết sự kiện ghi kho trước giờ này.
	Failures  uint32  `json:"failures"`   // Số lần lỗi liên tiếp.
	LastError string  `json:"last_error"` // Mã lỗi, không có nội dung sự kiện.
	OpenGaps  uint32  `json:"open_gaps"`  // Khoảng trống chưa quét xong.
	// Số giây ghi kho chưa ai xét, không gồm đoạn đang được quét lại theo yêu cầu.
	UnscannedSeconds uint64 `json:"unscanned_seconds"`
	Behind           bool   `json:"behind"` // Chậm lịch.
}

// ruleDetailJSON là một luật kèm mọi phiên bản.
type ruleDetailJSON struct {
	ruleJSON
	Versions []ruleVersionJSON `json:"versions"` // Mới nhất trước.
}

// ruleVersionJSON là một phiên bản trong lịch sử.
type ruleVersionJSON struct {
	Version   uint32 `json:"version"`    // Tăng từ 1.
	CreatedBy string `json:"created_by"` // user_id, hoặc system.
	CreatedAt string `json:"created_at"` // Giờ tạo, UTC ba chữ số mili giây.
	// PackageVersion là bản gói đã mang nội dung này tới; vắng mặt với phiên bản không đến từ gói.
	PackageVersion string `json:"package_version,omitempty"`
	ruleContentJSON
}

// publicRule chuyển một luật từ RPC sang JSON, dùng chung cho hai tuyến.
func publicRule(r *dev1.Rule) ruleJSON {
	out := ruleJSON{
		RuleID:          r.GetRuleId(),                     // Console dùng để mở, sửa và đổi chế độ.
		Source:          r.GetSource(),                     // Chỉ luật soc sửa được.
		Mode:            rules.ModeName(r.GetMode()),       // Tên chế độ của REST, không phải số của gRPC.
		ResumeMode:      rules.ModeName(r.GetResumeMode()), // Rỗng khi luật không tạm dừng, nên bị bỏ khỏi JSON.
		Version:         r.GetVersion(),                    // Phiên bản đang chạy.
		ChangeSeq:       r.GetChangeSeq(),                  // Thiếu nó thì hai người sửa sẽ ghi đè nhau.
		MatchesToday:    r.GetMatchesToday(),               // Để thấy luật có đang khớp gì không.
		ruleContentJSON: publicRuleContent(r.GetContent()), // Nội dung của phiên bản đang chạy.
	}
	if p := r.GetPackage(); p != nil {
		// Từng trường như chú thích ở rulePackageLinkJSON.
		out.Package = &rulePackageLinkJSON{Name: p.GetName(), RuleKey: p.GetRuleKey(), Version: p.GetVersion(), Present: p.GetPresent(),
			KeyRemoved: p.GetKeyRemoved(), PausedByPackage: p.GetPausedByPackage()}
	}
	if h := r.GetHealth(); h != nil {
		out.Health = &ruleHealthJSON{ // LastOKAt điền bên dưới, vì luật chưa chạy lần nào phải ra null.
			ScannedTo:        eventTime(h.GetScannedTo()), // Mốc đã xét, để thấy luật chậm bao nhiêu.
			Failures:         h.GetFailures(),             // Khác 0 là luật đang lỗi.
			LastError:        h.GetLastError(),            // Mã lỗi để biết vì sao.
			OpenGaps:         h.GetOpenGaps(),             // Còn đoạn chưa quét thì phát hiện chưa đủ.
			UnscannedSeconds: h.GetUnscannedSeconds(),     // Tổng độ dài phần chưa ai xét.
			Behind:           h.GetBehind(),               // Detection engine đã tính bằng đồng hồ kho.
		}
		if h.GetLastOkAt() != nil {
			at := eventTime(h.GetLastOkAt())
			out.Health.LastOKAt = &at
		}
	}
	return out
}

// publicRuleContent chuyển nội dung một phiên bản từ RPC sang JSON.
func publicRuleContent(c *dev1.RuleContent) ruleContentJSON {
	return ruleContentJSON{
		Name:            c.GetName(),                                // Tên luật.
		Description:     c.GetDescription(),                         // Giải thích cho người xử lý cảnh báo.
		Query:           c.GetQuery(),                               // Truy vấn pipe, nguyên văn.
		EverySeconds:    c.GetEverySeconds(),                        // Chu kỳ chạy.
		WindowSeconds:   c.GetWindowSeconds(),                       // Cửa sổ đếm; 0 là luật lọc.
		AlertPerEvent:   c.GetAlertPerEvent(),                       // Cách gộp.
		EntityFields:    append([]string{}, c.GetEntityFields()...), // Bắt đầu từ mảng rỗng để JSON là [] khi luật gộp theo Máy.
		GroupSeconds:    c.GetGroupSeconds(),                        // Độ dài cửa sổ gộp.
		CooldownSeconds: c.GetCooldownSeconds(),                     // Khoảng cách tối thiểu giữa hai bản tin.
		SeverityID:      c.GetSeverityId(),                          // Mức độ; 0 là theo sự kiện.
		RiskScore:       c.GetRiskScore(),                           // Điểm rủi ro.
		Attack:          append([]string{}, c.GetAttack()...),       // Như EntityFields, khi luật không ghi mã nào.
	}
}
