package apigateway

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	rules "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// ruleRPCTimeout là hạn của mỗi RPC tới Detection engine: lượt đọc PostgreSQL
// cộng tối đa 2 giây Detection engine chờ đồng hồ kho.
const ruleRPCTimeout = 5 * time.Second

// WithDetectionEngine gắn client mTLS của Detection engine. Không gắn, hoặc gắn
// nil, thì các tuyến luật trả 503.
func WithDetectionEngine(client dev1.DetectionEngineServiceClient) Option {
	return func(g *gateway) { g.rules = client }
}

// registerRules nối hai tuyến đọc luật (06.16 mục 10) với hành động mà Identity
// & Access phải trả về cho đúng mẫu tuyến đó.
func (g *gateway) registerRules() {
	g.protected(http.MethodGet, rules.RulesPath, rules.RulesRead, g.withRules(g.listRules))
	g.protected(http.MethodGet, rules.RulePath, rules.RulesRead, g.withRules(g.getRule))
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

// listRules trả mọi luật kèm tình trạng chạy. Tuyến này không nhận tham số nào;
// Detection engine không trả lời được thì trả 503.
//
// Tham số:
//   - session: yêu cầu đã gửi Check, cho ID của yêu cầu trong lỗi.
//   - actor:   danh tính do Check trả, không lấy gì từ trình duyệt.
func (g *gateway) listRules(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.rules.ListRules(r.Context(), &dev1.ListRulesRequest{Actor: adminActor(actor)})
	if err != nil {
		writeRuleError(w, session.GetRequestId(), err)
		return
	}
	list := ruleListJSON{Items: make([]ruleJSON, 0, len(out.GetRules()))} // make thay vì nil để JSON là [] chứ không phải null.
	for _, r := range out.GetRules() {
		list.Items = append(list.Items, publicRule(r))
	}
	writeJSON(w, http.StatusOK, list)
}

// getRule trả một luật và mọi phiên bản của nó. ID sai khuôn trả 400; không có
// hoặc đã xoá trả 404. Tham số như listRules.
func (g *gateway) getRule(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("rule_id")
	if uuid.Validate(id) != nil || r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.rules.GetRule(r.Context(), &dev1.GetRuleRequest{Actor: adminActor(actor), RuleId: id})
	if err != nil {
		writeRuleError(w, session.GetRequestId(), err)
		return
	}
	detail := ruleDetailJSON{ruleJSON: publicRule(out.GetRule()), Versions: make([]ruleVersionJSON, 0, len(out.GetVersions()))}
	for _, v := range out.GetVersions() {
		detail.Versions = append(detail.Versions, ruleVersionJSON{
			Version: v.GetVersion(), CreatedBy: v.GetCreatedBy(), CreatedAt: eventTime(v.GetCreatedAt()),
			ruleContentJSON: publicRuleContent(v.GetContent()),
		})
	}
	writeJSON(w, http.StatusOK, detail)
}

// writeRuleError đổi lỗi của Detection engine sang lỗi HTTPS với mã cố định;
// thông điệp nội bộ không ra ngoài. PERMISSION_DENIED rơi vào nhánh 503: Check
// đã cho phép, nên bị từ chối ở đây là lỗi triển khai chứ không phải lỗi của
// người dùng.
func writeRuleError(w http.ResponseWriter, id string, err error) {
	code, reason := status.Code(err), rpcerr.Reason(err)
	switch {
	case code == codes.NotFound && reason == rules.NotFoundReason:
		writeError(w, id, http.StatusNotFound, reason, "Không tìm thấy luật.")
	case code == codes.InvalidArgument:
		writeAuthError(w, id, auth.InvalidRequest)
	default:
		writeAuthError(w, id, auth.Unavailable)
	}
}

// ruleListJSON là danh sách luật. Số luật nhỏ nên không phân trang.
type ruleListJSON struct {
	Items []ruleJSON `json:"items"` // Sắp theo tên.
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
	RuleID       string          `json:"rule_id"`       // UUID ổn định.
	Source       string          `json:"source"`        // system, vendor hoặc soc.
	Mode         string          `json:"mode"`          // draft, trial, alert hoặc paused.
	Version      uint32          `json:"version"`       // Phiên bản đang chạy.
	ChangeSeq    int64           `json:"change_seq"`    // Gửi lại khi sửa, để phát hiện hai người cùng sửa.
	MatchesToday uint64          `json:"matches_today"` // Số khớp trong ngày phát hiện.
	Health       *ruleHealthJSON `json:"health"`        // null: luật Nháp hoặc không quét kho.
	ruleContentJSON
}

// ruleHealthJSON là tình trạng chạy của một luật.
type ruleHealthJSON struct {
	LastOKAt  *string `json:"last_ok_at"` // Lần chạy xong gần nhất; null là chưa lần nào.
	ScannedTo string  `json:"scanned_to"` // Đã xét hết sự kiện ghi kho trước giờ này.
	Failures  uint32  `json:"failures"`   // Số lần lỗi liên tiếp.
	LastError string  `json:"last_error"` // Mã lỗi, không có nội dung sự kiện.
	OpenGaps  uint32  `json:"open_gaps"`  // Khoảng trống chưa quét xong.
	Behind    bool    `json:"behind"`     // Chậm lịch.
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
	ruleContentJSON
}

// publicRule chuyển một luật từ RPC sang JSON, dùng chung cho hai tuyến.
func publicRule(r *dev1.Rule) ruleJSON {
	out := ruleJSON{
		RuleID: r.GetRuleId(), Source: r.GetSource(), Mode: rules.ModeName(r.GetMode()),
		Version: r.GetVersion(), ChangeSeq: r.GetChangeSeq(), MatchesToday: r.GetMatchesToday(),
		ruleContentJSON: publicRuleContent(r.GetContent()),
	}
	if h := r.GetHealth(); h != nil {
		out.Health = &ruleHealthJSON{
			ScannedTo: eventTime(h.GetScannedTo()), Failures: h.GetFailures(), LastError: h.GetLastError(),
			OpenGaps: h.GetOpenGaps(), Behind: h.GetBehind(),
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
		Name: c.GetName(), Description: c.GetDescription(), Query: c.GetQuery(),
		EverySeconds: c.GetEverySeconds(), WindowSeconds: c.GetWindowSeconds(), AlertPerEvent: c.GetAlertPerEvent(),
		EntityFields: append([]string{}, c.GetEntityFields()...), // Bắt đầu từ mảng rỗng để JSON là [] khi luật gộp theo Máy.
		GroupSeconds: c.GetGroupSeconds(), CooldownSeconds: c.GetCooldownSeconds(),
		SeverityID: c.GetSeverityId(), RiskScore: c.GetRiskScore(),
		Attack: append([]string{}, c.GetAttack()...), // Như trên, khi luật không ghi mã nào.
	}
}
