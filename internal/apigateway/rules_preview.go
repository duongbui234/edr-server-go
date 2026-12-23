package apigateway

// Các tuyến chạy thử một luật trên dữ liệu cũ (06.16 mục 3.2 và 10): tạo lượt, xem tiến
// độ, xem vài kết quả mẫu và huỷ. API Gateway chỉ chuyển tiếp; phạm vi nhóm của kết quả
// mẫu do Detection engine áp theo danh tính mà Identity & Access đã trả.

import (
	"net/http"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	rules "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// sampleMatches là số kết quả mẫu nhiều nhất của một lượt chạy thử mà console nhận. Người
// xem chỉ cần thấy luật khớp loại sự kiện nào, không cần cả sổ khớp.
const sampleMatches = 20

// previewBody là thân của POST /rules/{rule_id}/previews.
type previewBody struct {
	Days    uint32 `json:"days"`    // Số ngày dữ liệu cũ, 1 đến 7; Detection engine kiểm.
	Version uint32 `json:"version"` // Phiên bản cần thử; 0 hoặc vắng mặt là phiên bản đang chạy.
}

// scanListJSON là lượt chạy thử và khoảng trống của một luật.
type scanListJSON struct {
	Items []scanJSON `json:"items"` // Chưa xong trước, rồi mới nhất trước.
	// Truncated true: còn việc quét không nằm trong Items. Vắng mặt là false.
	Truncated bool `json:"truncated,omitempty"`
}

// scanJSON là một việc quét có điểm cuối.
type scanJSON struct {
	ScanID      string  `json:"scan_id"`      // Dùng để xem kết quả mẫu và huỷ.
	RuleID      string  `json:"rule_id"`      // Luật sở hữu.
	Kind        string  `json:"kind"`         // preview hoặc gap.
	Reason      string  `json:"reason"`       // Lý do của khoảng trống; rỗng với preview.
	State       string  `json:"state"`        // active, waiting, done, skipped hoặc lost.
	RuleVersion uint32  `json:"rule_version"` // Phiên bản được thử.
	RangeFrom   *string `json:"range_from"`   // Đầu khoảng đã chọn; null với khoảng trống.
	From        string  `json:"from"`         // Đầu phần chưa quét; cùng range_from và to cho biết tiến độ.
	To          string  `json:"to"`           // Cuối khoảng.
	Matches     uint64  `json:"matches"`      // Số kết quả khớp đã ghi.
	Alerts      uint64  `json:"alerts"`       // Số cảnh báo dự kiến trong phần đã quét.
	Partial     bool    `json:"partial"`      // Kết quả chưa đủ.
	LastError   string  `json:"last_error"`   // Mã lỗi gần nhất, không có nội dung sự kiện.
	AlertOnly   bool    `json:"alert_only"`   // Khoảng trống chỉ được quét khi luật đang Bật cảnh báo.
	Scoped      bool    `json:"scoped"`       // Số đếm chỉ tính các nhóm Máy người xem được thấy.

	CountsHidden bool `json:"counts_hidden"` // Không tính được số theo nhóm: console không hiện số.
}

// matchListJSON là vài kết quả mẫu.
type matchListJSON struct {
	Items []matchJSON `json:"items"` // Mới khớp trước.
}

// matchJSON là một kết quả khớp của lượt chạy thử. Nội dung sự kiện không nằm ở đây:
// console mở nó ở trang Sự kiện, nơi Event Search kiểm quyền lần nữa.
type matchJSON struct {
	RuleID      string `json:"rule_id"`      // Luật đã khớp.
	RuleVersion uint32 `json:"rule_version"` // Phiên bản lúc khớp.
	EventID     string `json:"event_id"`     // Mở chi tiết ở trang Sự kiện.
	AgentID     string `json:"agent_id"`     // Bản cài gửi sự kiện.
	Entity      string `json:"entity"`       // Thực thể dùng để gộp.
	EventTime   string `json:"event_time"`   // Giờ phát sinh trên Máy.
	MatchedAt   string `json:"matched_at"`   // Giờ luật khớp.
}

// startPreview tạo một lượt chạy thử và trả ID của nó với mã 201. Lượt chạy sau đó ở
// Detection engine; console hỏi tiến độ bằng listScans. Tham số như listRules.
func (g *gateway) startPreview(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("rule_id")
	var body previewBody
	if uuid.Validate(id) != nil || !readRuleBody(w, r, &body) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	// Actor cho kiểm quyền và kiểm toán; RuleId, Version chọn câu truy vấn được thử; Days là khoảng dữ liệu cũ.
	out, err := g.rules.StartPreview(r.Context(), &dev1.StartPreviewRequest{Actor: adminActor(actor), RuleId: id, Days: body.Days, Version: body.Version})
	// Cùng lý do với lúc bật luật, nhưng câu của modeRefusals nói về việc bật.
	if status.Code(err) == codes.FailedPrecondition && rpcerr.Reason(err) == rules.NotRunnableReason {
		writeError(w, session.GetRequestId(), http.StatusConflict, rules.NotRunnableReason,
			"Truy vấn của luật không chạy được nên không chạy thử được. Hãy sửa luật trước.")
		return
	}
	if err != nil {
		writeRuleError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"scan_id": out.GetScanId()})
}

// listScans trả lượt chạy thử và khoảng trống của một luật. Tham số như listRules.
func (g *gateway) listScans(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("rule_id")
	if uuid.Validate(id) != nil || r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	// Actor cho kiểm quyền; RuleId là luật đang xem.
	out, err := g.rules.ListScans(r.Context(), &dev1.ListScansRequest{Actor: adminActor(actor), RuleId: id})
	if err != nil {
		writeRuleError(w, session.GetRequestId(), err)
		return
	}
	list := scanListJSON{
		Items:     make([]scanJSON, 0, len(out.GetScans())), // make thay vì nil để JSON là [] chứ không phải null.
		Truncated: out.GetTruncated(),                       // Console nói rõ danh sách chưa đủ.
	}
	for _, s := range out.GetScans() {
		list.Items = append(list.Items, publicScan(s))
	}
	writeJSON(w, http.StatusOK, list)
}

// publicScan chuyển một việc quét từ RPC sang JSON.
func publicScan(s *dev1.Scan) scanJSON {
	out := scanJSON{ // RangeFrom điền bên dưới, vì khoảng trống không có và phải ra null.
		ScanID:      s.GetScanId(),          // Console gửi lại khi quyết, huỷ hay xem kết quả mẫu.
		RuleID:      s.GetRuleId(),          // Luật sở hữu.
		Kind:        s.GetKind(),            // preview hay gap, hai bảng khác nhau trên trang.
		Reason:      s.GetReason(),          // Vì sao có khoảng trống.
		State:       s.GetState(),           // Quyết định nút nào hiện.
		RuleVersion: s.GetRuleVersion(),     // Phiên bản được thử.
		From:        eventTime(s.GetFrom()), // Đầu phần chưa quét; gửi lại nguyên văn khi quyết.
		To:          eventTime(s.GetTo()),   // Cuối đoạn; gửi lại nguyên văn khi quyết.
		Matches:     s.GetMatches(),         // Số kết quả khớp.
		Alerts:      s.GetAlerts(),          // Số cảnh báo dự kiến.
		Partial:     s.GetPartial(),         // true thì con số trên chỉ là chặn dưới.
		LastError:   s.GetLastError(),       // Mã lỗi gần nhất.
		AlertOnly:   s.GetAlertOnly(),       // Đoạn chờ luật Bật.
		Scoped:      s.GetScoped(),          // Console nói rõ số chỉ tính nhóm được xem.

		CountsHidden: s.GetCountsHidden(), // Console hiện dấu gạch thay cho số 0.
	}
	if s.GetRangeFrom() != nil {
		from := eventTime(s.GetRangeFrom())
		out.RangeFrom = &from
	}
	return out
}

// scanMatches trả tối đa sampleMatches kết quả mẫu của một lượt chạy thử, chỉ gồm dòng
// thuộc phạm vi nhóm của người gọi. Tham số như listRules.
func (g *gateway) scanMatches(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("scan_id")
	if uuid.Validate(id) != nil || r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.rules.ListMatches(r.Context(), &dev1.ListMatchesRequest{
		Actor: adminActor(actor),                           // Detection engine lọc nhóm máy theo người này.
		By:    &dev1.ListMatchesRequest_ScanId{ScanId: id}, // Kết quả của đúng lượt chạy thử.
		Limit: sampleMatches,                               // Chỉ xin vài kết quả mẫu.
	})
	if err != nil {
		writeRuleError(w, session.GetRequestId(), err)
		return
	}
	list := matchListJSON{Items: make([]matchJSON, 0, len(out.GetMatches()))} // Như listScans.
	for _, m := range out.GetMatches() {
		list.Items = append(list.Items, matchJSON{
			RuleID:      m.GetRuleId(),               // Luật đã khớp.
			RuleVersion: m.GetRuleVersion(),          // Phiên bản lúc khớp.
			EventID:     m.GetEventId(),              // Mở chi tiết ở trang Sự kiện.
			AgentID:     m.GetAgentId(),              // Máy nào.
			Entity:      m.GetEntity(),               // Thực thể dùng để gộp.
			EventTime:   eventTime(m.GetEventTime()), // Giờ phát sinh trên Máy.
			MatchedAt:   eventTime(m.GetMatchedAt()), // Giờ luật khớp.
		})
	}
	writeJSON(w, http.StatusOK, list)
}

// cancelPreview huỷ một lượt chạy thử đang chạy và trả 204. Yêu cầu không có thân.
// Tham số như listRules.
func (g *gateway) cancelPreview(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("scan_id")
	if uuid.Validate(id) != nil || r.URL.RawQuery != "" || r.ContentLength != 0 {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	// Actor cho kiểm quyền và kiểm toán; ScanId là lượt cần dừng.
	if _, err := g.rules.CancelPreview(r.Context(), &dev1.CancelPreviewRequest{Actor: adminActor(actor), ScanId: id}); err != nil {
		writeRuleError(w, session.GetRequestId(), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
