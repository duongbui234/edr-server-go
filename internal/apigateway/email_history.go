package apigateway

// Ba tuyến lịch sử gửi email (06.22 mục 25.3): tìm lịch sử, mở một dòng và tình trạng gửi theo
// quy tắc. Chúng đi tới Integration Service qua cùng client với phần máy chủ email.

import (
	"context"
	"encoding/hex"
	"net/http"
	"net/url"
	"strconv"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	integrations "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
)

// registerEmailHistory nối các tuyến lịch sử gửi. Cả lượt đọc cũng cần email_rules.write: dữ
// liệu là địa chỉ người nhận. Integration Service còn đòi phạm vi toàn bộ nhóm và ghi kiểm toán
// lời nó từ chối.
func (g *gateway) registerEmailHistory() {
	g.protected(http.MethodPost, integrations.EmailHistorySearchPath, integrations.EmailRulesWrite, g.searchEmailHistory)
	g.protected(http.MethodGet, integrations.EmailHistoryItemPath, integrations.EmailRulesWrite, g.getEmailHistoryItem)
	g.protected(http.MethodGet, integrations.EmailRuleHealthPath, integrations.EmailRulesWrite, g.getEmailRuleHealth)
}

// emailHistorySearchBody là thân POST …/email-history/search; mọi trường bỏ trống được.
type emailHistorySearchBody struct {
	Recipient string `json:"recipient"`  // Địa chỉ đầy đủ; rỗng: mọi người nhận.
	RuleID    string `json:"rule_id"`    // Quy tắc; rỗng: mọi quy tắc.
	Result    string `json:"result"`     // Tên kết quả ở contract; rỗng: mọi kết quả.
	PageSize  uint32 `json:"page_size"`  // Số dòng đã kết thúc của trang, 1–100; 0 lấy 50.
	PageToken string `json:"page_token"` // Mã trang của phản hồi trước; rỗng ở trang đầu.
}

// emailHistoryEntryJSON là một dòng lịch sử ở REST: một thư tới một người.
type emailHistoryEntryJSON struct {
	EntryID     int64   `json:"entry_id"`     // Mã dòng, để mở chi tiết.
	CreatedAt   string  `json:"created_at"`   // Mục cũ nhất của dòng được lưu lúc nào.
	RuleID      string  `json:"rule_id"`      // Quy tắc.
	RuleName    string  `json:"rule_name"`    // Tên lúc tạo.
	Recipient   string  `json:"recipient"`    // Người nhận.
	AlertCount  uint32  `json:"alert_count"`  // Số cảnh báo; 0 ở thư báo.
	Result      string  `json:"result"`       // Tên ở contract.EmailResultName.
	Notice      bool    `json:"notice"`       // Thư báo nhóm không còn.
	ErrorCode   string  `json:"error_code"`   // Lý do, khi có.
	FinishedAt  *string `json:"finished_at"`  // null khi đang chờ.
	TopSeverity uint32  `json:"top_severity"` // Mức cao nhất; 0 ở thư báo.
}

// emailHistoryPageJSON là thân trả về của lời tìm.
type emailHistoryPageJSON struct {
	Entries          []emailHistoryEntryJSON `json:"entries"`           // Mới trước; không bao giờ null.
	NextPageToken    string                  `json:"next_page_token"`   // Rỗng: hết.
	WaitingTruncated bool                    `json:"waiting_truncated"` // Còn dòng đang chờ ngoài số đã trả.
}

// emailHistoryAlertJSON là một cảnh báo trong dòng đang mở.
type emailHistoryAlertJSON struct {
	AlertID         string   `json:"alert_id"`         // Hex, để mở /alerts/{alert_id}; rỗng ở thư báo.
	DetectionName   string   `json:"detection_name"`   // Tên luật.
	SeverityID      uint32   `json:"severity_id"`      // Mức; 0 ở thư báo.
	Hostnames       []string `json:"hostnames"`        // Máy; không bao giờ null.
	Closed          bool     `json:"closed"`           // Đã đóng.
	MatchedAt       string   `json:"matched_at"`       // Lúc khớp.
	UnknownAttempts uint32   `json:"unknown_attempts"` // Số lượt không rõ máy chủ đã nhận chưa.
	ErrorCode       string   `json:"error_code"`       // Lý do không gửi của riêng mục.
	NoticeGroup     string   `json:"notice_group"`     // Tên nhóm không còn, ở thư báo.
}

// emailHistoryItemJSON là thân trả về khi mở một dòng.
type emailHistoryItemJSON struct {
	Entry         emailHistoryEntryJSON   `json:"entry"`           // Tóm tắt cả dòng.
	Alerts        []emailHistoryAlertJSON `json:"alerts"`          // Một trang cảnh báo; không bao giờ null.
	NextPageToken string                  `json:"next_page_token"` // Rỗng: hết.
	SMTPCode      uint32                  `json:"smtp_code"`       // Mã của máy chủ thư; 0 khi không có.
	Attempts      uint32                  `json:"attempts"`        // Dòng đang chờ: số lượt hỏng liền nhau.
}

// emailRuleHealthJSON là tình trạng gửi 24 giờ qua của một quy tắc.
type emailRuleHealthJSON struct {
	RuleID                string  `json:"rule_id"`                 // Quy tắc.
	Waiting               uint32  `json:"waiting"`                 // Thư đang chờ.
	Failed24H             uint32  `json:"failed_24h"`              // Thư không gửi được.
	RejectedRecipients24H uint32  `json:"rejected_recipients_24h"` // Địa chỉ bị từ chối.
	LastSentAt            *string `json:"last_sent_at"`            // null khi chưa gửi được lần nào.
}

// toEmailHistoryEntry đổi một dòng sang REST; ok=false khi kết quả là giá trị Gateway chưa
// biết.
func toEmailHistoryEntry(entry *integrationv1.EmailHistoryEntry) (emailHistoryEntryJSON, bool) {
	result := integrations.EmailResultName(entry.GetResult())
	return emailHistoryEntryJSON{
		EntryID:     entry.GetEntryId(),
		CreatedAt:   eventTime(entry.GetCreatedAt()),
		RuleID:      entry.GetRuleId(),
		RuleName:    entry.GetRuleName(),
		Recipient:   entry.GetRecipient(),
		AlertCount:  entry.GetAlertCount(),
		Result:      result,
		Notice:      entry.GetNotice(),
		ErrorCode:   entry.GetErrorCode(),
		FinishedAt:  optionalEventTime(entry.FinishedAt),
		TopSeverity: entry.GetTopSeverity(),
	}, result != ""
}

// searchEmailHistory trả một trang lịch sử theo bộ lọc trong thân. Ô sai là 422 kèm "fields";
// thân sai khuôn là 400.
//
// Tham số:
//   - session: yêu cầu đã gửi Check, cho ID của yêu cầu.
//   - actor:   danh tính do Check trả.
func (g *gateway) searchEmailHistory(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if !g.emailRequest(w, r, session) {
		return
	}
	id := session.GetRequestId()
	var body emailHistorySearchBody
	if !readJSON(w, r, &body) {
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	request := &integrationv1.SearchEmailHistoryRequest{
		Actor: adminActor(actor), RequestId: id, Recipient: body.Recipient, RuleId: body.RuleID,
		PageSize: body.PageSize, PageToken: body.PageToken,
	}
	if body.Result != "" {
		result, ok := integrations.EmailResultOf(body.Result)
		if !ok {
			writeFieldError(w, id, http.StatusUnprocessableEntity, auth.ValidationFailed, "Dữ liệu không đáp ứng yêu cầu.",
				map[string]string{"result": integrations.FieldInvalid})
			return
		}
		request.Result = result
	}
	ctx, cancel := context.WithTimeout(r.Context(), integrationRPCTimeout)
	defer cancel()
	out, err := g.emailAdmin.SearchEmailHistory(ctx, request)
	if err != nil {
		writeIntegrationError(w, id, err)
		return
	}
	page := emailHistoryPageJSON{
		Entries:          make([]emailHistoryEntryJSON, 0, len(out.GetEntries())), // [] chứ không phải null.
		NextPageToken:    out.GetNextPageToken(),
		WaitingTruncated: out.GetWaitingTruncated(),
	}
	for _, entry := range out.GetEntries() {
		converted, ok := toEmailHistoryEntry(entry)
		if !ok {
			writeAuthError(w, id, auth.Unavailable)
			return
		}
		page.Entries = append(page.Entries, converted)
	}
	w.Header().Set("Cache-Control", "no-store") // Địa chỉ người nhận, gắn với quyền của một phiên.
	writeJSON(w, http.StatusOK, page)
}

// getEmailHistoryItem trả một dòng kèm một trang cảnh báo; tham số truy vấn duy nhất là
// page_token. Mã dòng sai khuôn là 400, dòng không còn là 404.
func (g *gateway) getEmailHistoryItem(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := session.GetRequestId()
	entryID, err := strconv.ParseInt(r.PathValue(integrations.EmailHistoryEntryID), 10, 64)
	query, queryErr := url.ParseQuery(r.URL.RawQuery)
	// Chỉ nhận page_token, và chỉ một lần.
	known := len(query) == 0 || len(query) == 1 && len(query["page_token"]) == 1
	if err != nil || entryID <= 0 || queryErr != nil || !known {
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	if g.emailAdmin == nil {
		writeAuthError(w, id, auth.Unavailable)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), integrationRPCTimeout)
	defer cancel()
	out, err := g.emailAdmin.GetEmailHistoryItem(ctx, &integrationv1.GetEmailHistoryItemRequest{
		Actor: adminActor(actor), RequestId: id, EntryId: entryID, PageToken: query.Get("page_token"),
	})
	if err != nil {
		writeIntegrationError(w, id, err)
		return
	}
	entry, ok := toEmailHistoryEntry(out.GetEntry())
	if !ok {
		writeAuthError(w, id, auth.Unavailable)
		return
	}
	body := emailHistoryItemJSON{
		Entry:         entry,
		Alerts:        make([]emailHistoryAlertJSON, 0, len(out.GetAlerts())),
		NextPageToken: out.GetNextPageToken(),
		SMTPCode:      out.GetSmtpCode(),
		Attempts:      out.GetAttempts(),
	}
	for _, alert := range out.GetAlerts() {
		body.Alerts = append(body.Alerts, emailHistoryAlertJSON{
			AlertID:         hex.EncodeToString(alert.GetAlertId()),
			DetectionName:   alert.GetDetectionName(),
			SeverityID:      alert.GetSeverityId(),
			Hostnames:       append([]string{}, alert.GetHostnames()...),
			Closed:          alert.GetClosed(),
			MatchedAt:       eventTime(alert.GetMatchedAt()),
			UnknownAttempts: alert.GetUnknownAttempts(),
			ErrorCode:       alert.GetErrorCode(),
			NoticeGroup:     alert.GetNoticeGroup(),
		})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, body)
}

// getEmailRuleHealth trả tình trạng gửi 24 giờ qua của mỗi quy tắc có hoạt động, cho trang
// Quy tắc email.
func (g *gateway) getEmailRuleHealth(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if !g.emailRequest(w, r, session) {
		return
	}
	id := session.GetRequestId()
	ctx, cancel := context.WithTimeout(r.Context(), integrationRPCTimeout)
	defer cancel()
	out, err := g.emailAdmin.GetEmailRuleHealth(ctx, &integrationv1.GetEmailRuleHealthRequest{
		Actor: adminActor(actor), RequestId: id,
	})
	if err != nil {
		writeIntegrationError(w, id, err)
		return
	}
	rules := make([]emailRuleHealthJSON, 0, len(out.GetRules()))
	for _, rule := range out.GetRules() {
		rules = append(rules, emailRuleHealthJSON{
			RuleID:                rule.GetRuleId(),
			Waiting:               rule.GetWaiting(),
			Failed24H:             rule.GetFailed_24H(),
			RejectedRecipients24H: rule.GetRejectedRecipients_24H(),
			LastSentAt:            optionalEventTime(rule.LastSentAt),
		})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
}
