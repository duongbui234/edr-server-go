package apigateway

// Các tuyến ghi của trang Luật (06.16 mục 10): tạo luật, thêm phiên bản, kiểm một luật
// đang soạn và đổi chế độ. Identity & Access đã kiểm vai trò (rules.write), Origin và CSRF trước khi
// tới đây; Detection engine kiểm lại vai trò và kiểm nội dung.

import (
	"fmt"
	"mime"
	"net/http"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	rules "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// ruleEditBody là thân của POST /rules/{rule_id}/versions: nội dung mới, cùng khuôn với
// phần nội dung của GET, và số lần đổi mà người sửa đang thấy.
type ruleEditBody struct {
	ChangeSeq int64 `json:"change_seq"` // change_seq của luật lúc mở để sửa.
	ruleContentJSON
}

// ruleModeBody là thân của POST /rules/{rule_id}/mode.
type ruleModeBody struct {
	ChangeSeq         int64  `json:"change_seq"`         // change_seq của luật mà người đổi đang thấy.
	Mode              string `json:"mode"`               // trial, alert hoặc paused.
	ConfirmUntrialled bool   `json:"confirm_untrialled"` // Người dùng đã xác nhận bật luật chưa từng chạy thử.
}

// queryProblemJSON là một chỗ sai của truy vấn. Vị trí tính bằng byte UTF-8 của đúng
// chuỗi query đã gửi.
type queryProblemJSON struct {
	Reason  string `json:"reason"`  // Mã ổn định, ví dụ FIELD_UNKNOWN.
	Offset  uint32 `json:"offset"`  // Byte đầu của đoạn sai.
	Length  uint32 `json:"length"`  // Số byte của đoạn sai; 0 khi thiếu thứ gì đó ở cuối câu.
	Message string `json:"message"` // Câu giải thích tiếng Việt.
}

// ruleErrorJSON là lỗi của một nội dung luật: cấu trúc lỗi chung, thêm chỗ sai trong câu
// truy vấn để console gạch chân ngay mà không gọi thêm lần nữa.
type ruleErrorJSON struct {
	Code      string             `json:"code"`               // QUERY_INVALID, CONTENT_INVALID hoặc EVENT_QUERY_INVALID.
	Message   string             `json:"message"`            // Thông báo tiếng Việt cho người dùng.
	RequestID string             `json:"request_id"`         // Để tra log.
	Fields    map[string]string  `json:"fields,omitempty"`   // Tên trường sang mã lỗi của trường.
	Problems  []queryProblemJSON `json:"problems,omitempty"` // Chỗ sai của truy vấn.
}

// readRuleBody đọc thân JSON của một tuyến ghi luật vào out. Trả false khi không phải
// JSON, quá trần, có trường lạ hoặc URL có tham số.
func readRuleBody(w http.ResponseWriter, r *http.Request, out any) bool {
	contentType, _, err := mime.ParseMediaType(singleHeader(r, "Content-Type"))
	return err == nil && contentType == "application/json" && r.URL.RawQuery == "" &&
		readJSONWithin(w, r, out, rules.MaxRuleBody)
}

// message đổi nội dung nhận từ trình duyệt sang message gửi Detection engine. Mọi phép
// kiểm nằm ở Detection engine, nơi giữ luật.
func (c ruleContentJSON) message() *dev1.RuleContent {
	return &dev1.RuleContent{ // Thiếu trường nào thì Detection engine nhận giá trị rỗng và từ chối hoặc lưu sai.
		Name:            c.Name,            // Tên luật.
		Description:     c.Description,     // Giải thích cho người xử lý cảnh báo.
		Query:           c.Query,           // Truy vấn pipe người dùng gõ.
		EverySeconds:    c.EverySeconds,    // Chu kỳ chạy.
		WindowSeconds:   c.WindowSeconds,   // Cửa sổ đếm; 0 là luật lọc.
		AlertPerEvent:   c.AlertPerEvent,   // Mỗi sự kiện một cảnh báo.
		EntityFields:    c.EntityFields,    // Trường dùng để gộp.
		GroupSeconds:    c.GroupSeconds,    // Độ dài cửa sổ gộp.
		CooldownSeconds: c.CooldownSeconds, // Khoảng cách tối thiểu giữa hai bản tin.
		SeverityId:      c.SeverityID,      // Mức độ; 0 là theo sự kiện.
		RiskScore:       c.RiskScore,       // Điểm rủi ro.
		Attack:          c.Attack,          // Mã MITRE ATT&CK.
	}
}

// createRule tạo luật SOC ở chế độ Nháp và trả nó với mã 201. Tham số như listRules.
func (g *gateway) createRule(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body ruleContentJSON
	if !readRuleBody(w, r, &body) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	// Actor cho kiểm quyền và kiểm toán; Content là luật người dùng soạn.
	out, err := g.rules.CreateRule(r.Context(), &dev1.CreateRuleRequest{Actor: adminActor(actor), Content: body.message()})
	if err != nil {
		writeRuleError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusCreated, publicRule(out.GetRule()))
}

// addRuleVersion sửa một luật SOC: thêm phiên bản và dùng ngay. Người khác vừa sửa thì
// trả 409 và không ghi đè. Tham số như listRules.
func (g *gateway) addRuleVersion(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("rule_id")
	var body ruleEditBody
	if uuid.Validate(id) != nil || !readRuleBody(w, r, &body) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.rules.AddRuleVersion(r.Context(), &dev1.AddRuleVersionRequest{
		Actor: adminActor(actor), RuleId: id, ExpectedChangeSeq: body.ChangeSeq, Content: body.message(),
	})
	if err != nil {
		writeRuleError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, publicRule(out.GetRule()))
}

// setRuleMode đổi chế độ một luật và trả luật sau khi đổi. Chế độ lạ vẫn được gửi đi:
// Detection engine từ chối và ghi kiểm toán. Tham số như listRules.
func (g *gateway) setRuleMode(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("rule_id")
	var body ruleModeBody
	if uuid.Validate(id) != nil || !readRuleBody(w, r, &body) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.rules.SetRuleMode(r.Context(), &dev1.SetRuleModeRequest{
		Actor:             adminActor(actor),      // Người đổi, cho kiểm quyền và kiểm toán.
		RuleId:            id,                     // Luật cần đổi.
		ExpectedChangeSeq: body.ChangeSeq,         // Bản người đổi đang thấy.
		Mode:              rules.Mode(body.Mode),  // Tên lạ thành UNSPECIFIED và bị từ chối ở Detection engine.
		ConfirmUntrialled: body.ConfirmUntrialled, // Đã xác nhận bật luật chưa từng chạy thử.
	})
	if err != nil {
		writeRuleError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, publicRule(out.GetRule()))
}

// checkRule kiểm truy vấn của một luật đang soạn mà không lưu. Tuyến là POST vì nội
// dung dài và không đi vào URL hay log truy cập. Tham số như listRules.
func (g *gateway) checkRule(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body ruleContentJSON
	if !readRuleBody(w, r, &body) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	// Actor cho kiểm quyền; Content là bản đang soạn, không được lưu.
	out, err := g.rules.CheckQuery(r.Context(), &dev1.CheckQueryRequest{Actor: adminActor(actor), Content: body.message()})
	if err != nil {
		writeRuleError(w, session.GetRequestId(), err)
		return
	}
	problems := make([]queryProblemJSON, 0, len(out.GetProblems())) // [] chứ không phải null khi câu dùng được.
	for _, p := range out.GetProblems() {
		problems = append(problems, publicProblem(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{"problems": problems})
}

// rpcQueryProblem là message QueryProblem của Detection engine hoặc Event Search.
type rpcQueryProblem interface {
	GetReason() string
	GetOffset() uint32
	GetLength() uint32
	GetMessage() string
}

// publicProblem chuyển một chỗ sai từ RPC sang JSON.
func publicProblem(p rpcQueryProblem) queryProblemJSON {
	// Reason là mã ổn định; Offset, Length để console gạch chân đúng đoạn; Message là lời cho người viết.
	return queryProblemJSON{Reason: p.GetReason(), Offset: p.GetOffset(), Length: p.GetLength(), Message: p.GetMessage()}
}

// modeRefusals là câu cho người dùng của từng lý do Detection engine từ chối bật, đổi
// chế độ hay sửa một luật đang chạy. Console rẽ nhánh theo code, còn câu này nói vì sao.
var modeRefusals = map[string]string{
	rules.NotTrialledReason:    "Luật này chưa từng chạy thử. Xác nhận nếu vẫn muốn bật cảnh báo.",
	rules.ModeNotAllowedReason: "Không đổi được luật sang chế độ này.",
	rules.NotRunnableReason:    "Truy vấn của luật không chạy được. Hãy sửa luật trước khi bật.",
	rules.FilterLimitReason:    fmt.Sprintf("Đã đủ %d luật lọc đang chạy. Tạm dừng một luật lọc khác trước.", rules.MaxRunningFilters),
	rules.CountingLimitReason:  fmt.Sprintf("Đã đủ %d luật đếm đang chạy. Tạm dừng một luật đếm khác trước.", rules.MaxRunningCounts),
	rules.FrequentCountingLimitReason: fmt.Sprintf("Đã đủ %d luật đếm chạy dưới %d giây một lần. Đặt chu kỳ từ %d giây, hoặc tạm dừng một luật đếm chạy dày khác.",
		rules.MaxFrequentCounts, rules.FrequentBelowSeconds, rules.FrequentBelowSeconds),
}

// writeRuleError đổi lỗi của Detection engine sang lỗi HTTPS với mã cố định; thông điệp
// nội bộ không ra ngoài. PERMISSION_DENIED không kèm lý do biết trước rơi vào nhánh 503:
// Check đã cho phép, nên bị từ chối ở đây là lỗi triển khai chứ không phải lỗi của người
// dùng.
func writeRuleError(w http.ResponseWriter, id string, err error) {
	code, reason := status.Code(err), rpcerr.Reason(err)
	switch {
	case code == codes.NotFound && reason == rules.NotFoundReason:
		writeError(w, id, http.StatusNotFound, reason, "Không tìm thấy luật.")
	case code == codes.InvalidArgument && (reason == rules.QueryInvalidReason || reason == rules.ContentInvalidReason):
		writeRuleContentError(w, id, reason, err)
	case code == codes.PermissionDenied && reason == rules.NotEditableReason:
		writeError(w, id, http.StatusForbidden, reason, "Luật đi kèm server không sửa được. Hãy nhân bản luật để sửa.")
	case code == codes.Aborted && reason == rules.ChangedReason:
		writeError(w, id, http.StatusConflict, reason, "Người khác vừa sửa luật này. Thay đổi của bạn chưa được lưu.")
	case code == codes.FailedPrecondition && modeRefusals[reason] != "":
		writeError(w, id, http.StatusConflict, reason, modeRefusals[reason])
	case code == codes.ResourceExhausted && reason == rules.PreviewRunningReason:
		writeError(w, id, http.StatusConflict, reason, "Luật này đang có một lượt chạy thử. Chờ nó xong hoặc huỷ trước.")
	case code == codes.NotFound && reason == rules.ScanNotFoundReason:
		writeError(w, id, http.StatusNotFound, reason, "Không tìm thấy lượt chạy thử.")
	case code == codes.FailedPrecondition && reason == rules.PreviewNotRunningReason:
		writeError(w, id, http.StatusConflict, reason, "Lượt chạy thử đã xong hoặc đã huỷ.")
	case code == codes.NotFound && reason == rules.GapNotFoundReason:
		writeError(w, id, http.StatusNotFound, reason, "Không tìm thấy khoảng trống.")
	case code == codes.FailedPrecondition && reason == rules.GapNotWaitingReason:
		writeError(w, id, http.StatusConflict, reason, "Khoảng trống này không còn chờ quyết. Tải lại để xem trạng thái mới.")
	case code == codes.FailedPrecondition && reason == rules.GapChangedReason:
		writeError(w, id, http.StatusConflict, reason, "Đoạn này đã đổi từ lúc bạn xem. Xem lại đoạn mới rồi quyết.")
	case code == codes.InvalidArgument && reason == rules.GapNoteRequiredReason:
		writeError(w, id, http.StatusBadRequest, reason, "Bỏ qua khoảng trống phải ghi lý do.")
	case code == codes.InvalidArgument && reason == rules.RescanRangeInvalidReason:
		writeError(w, id, http.StatusBadRequest, reason,
			"Đoạn quét lại không dùng được. Đầu đoạn phải trước cuối đoạn, cuối đoạn không mới hơn phần luật đã quét, và đầu đoạn không cũ hơn thời hạn lưu.")
	case code == codes.FailedPrecondition && reason == rules.RuleNotRunningReason:
		writeError(w, id, http.StatusConflict, reason, "Luật đang không chạy nên không quét lại được. Hãy chạy luật trước.")
	case code == codes.InvalidArgument:
		writeAuthError(w, id, auth.InvalidRequest)
	default:
		writeAuthError(w, id, auth.Unavailable)
	}
}

// writeRuleContentError trả 400 với các trường sai và chỗ sai của truy vấn lấy từ
// detail của lỗi. reason là QUERY_INVALID hoặc CONTENT_INVALID.
func writeRuleContentError(w http.ResponseWriter, id, reason string, err error) {
	// Code để console rẽ nhánh; Message cho người dùng; RequestID để tra log.
	out := ruleErrorJSON{Code: reason, Message: "Nội dung luật chưa dùng được.", RequestID: id}
	for _, detail := range status.Convert(err).Details() {
		switch d := detail.(type) {
		case *errdetails.BadRequest:
			out.Fields = map[string]string{}
			for _, v := range d.GetFieldViolations() {
				out.Fields[v.GetField()] = v.GetReason()
			}
		case *dev1.QueryProblem:
			out.Problems = append(out.Problems, publicProblem(d))
		}
	}
	w.Header().Set("Cache-Control", "no-store") // Như writeFieldError: phản hồi lỗi gắn với một phiên.
	writeJSON(w, http.StatusBadRequest, out)
}
