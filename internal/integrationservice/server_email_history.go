package integrationservice

// Ba RPC lịch sử gửi email của EmailAdminService (06.22 mục 25): tìm lịch sử, mở một dòng và
// tình trạng gửi theo quy tắc. Chúng đọc địa chỉ người nhận của mọi nhóm, nên chỉ dành cho
// Administrator có toàn bộ nhóm (Đ30).

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/email"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// historyReader kiểm người gọi của ba RPC lịch sử. Lời bị từ chối của một tài khoản đã biết là
// ai được ghi kiểm toán failure: Identity & Access chỉ ghi lần từ chối theo vai trò, còn phạm vi
// nhóm thì chỉ dịch vụ này biết. Đọc thành công không ghi.
//
// Tham số:
//   - actor:         do API Gateway chuyển sau khi Identity & Access xác nhận phiên.
//   - requestIDText: ID yêu cầu HTTP trong thân RPC.
//   - action:        hành động ghi kiểm toán khi từ chối.
//
// Trả PERMISSION_DENIED khi không đủ quyền.
func (s emailAdmin) historyReader(ctx context.Context, actor *am.AdminActor, requestIDText, action string) error {
	who, err := requireAdmin(actor)
	if err == nil || who.id == uuid.Nil { // Thiếu danh tính thì không có ai để ghi.
		return err
	}
	// Người gọi ngắt giữa chừng cũng không bỏ được bản ghi.
	auditCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), auditTimeout)
	defer cancel()
	// Không ghi được thì vẫn từ chối; audit đã ghi log và đếm.
	_ = s.store.RecordAudit(auditCtx, audit.Event{
		EventType:  "integration",            // Nhóm việc của dịch vụ này.
		ActorType:  "user",                   // Người dùng Web Console.
		ActorID:    who.id.String(),          // Tài khoản đã xác thực.
		ActorIP:    who.ip,                   // IP người dùng.
		Action:     action,                   // Việc đã thử.
		ObjectType: "email_history",          // Loại đối tượng.
		Outcome:    "failure",                // Không dữ liệu nào đi ra.
		ReasonCode: "forbidden",              // CHECK của bảng đòi có khi thất bại.
		RequestID:  requestID(requestIDText), // Nối với log của lượt HTTP.
	})
	return err
}

// SearchEmailHistory trả một trang lịch sử, mới trước: trang đầu gồm mọi dòng đang chờ (tối đa
// 500) rồi dòng đã kết thúc; trang sau chỉ có dòng đã kết thúc.
//
// Lỗi: PERMISSION_DENIED; INVALID_ARGUMENT kèm từng ô sai (gồm page_token); UNAVAILABLE khi
// không đọc được kho.
func (s emailAdmin) SearchEmailHistory(ctx context.Context, req *integrationv1.SearchEmailHistoryRequest) (*integrationv1.SearchEmailHistoryResponse, error) {
	if err := s.historyReader(ctx, req.GetActor(), req.GetRequestId(), contract.ActionEmailHistorySearch); err != nil {
		return nil, err
	}
	query, violations := parseHistoryQuery(req)
	if len(violations) > 0 {
		return nil, validationError(violations)
	}
	page, err := s.store.EmailHistory(ctx, query)
	if err != nil {
		s.log.ErrorContext(ctx, "đọc lịch sử email", storeErrorAttrs(err)...)
		return nil, unavailable("chưa đọc được lịch sử email")
	}
	out := &integrationv1.SearchEmailHistoryResponse{WaitingTruncated: page.waitingTruncated}
	for _, line := range page.lines {
		out.Entries = append(out.Entries, historyEntry(line))
	}
	if page.next != nil {
		out.NextPageToken = encodeHistoryKey(*page.next)
	}
	return out, nil
}

// GetEmailHistoryItem trả một dòng kèm một trang cảnh báo của nó.
//
// Lỗi: PERMISSION_DENIED; NOT_FOUND khi mã dòng không còn mục nào; INVALID_ARGUMENT khi
// page_token sai; UNAVAILABLE khi không đọc được kho.
func (s emailAdmin) GetEmailHistoryItem(ctx context.Context, req *integrationv1.GetEmailHistoryItemRequest) (*integrationv1.GetEmailHistoryItemResponse, error) {
	if err := s.historyReader(ctx, req.GetActor(), req.GetRequestId(), contract.ActionEmailHistoryGet); err != nil {
		return nil, err
	}
	var afterItem int64
	if token := req.GetPageToken(); token != "" {
		var err error
		if afterItem, err = strconv.ParseInt(token, 10, 64); err != nil || afterItem <= 0 {
			return nil, validationError(map[string]string{"page_token": contract.FieldInvalid})
		}
	}
	detail, err := s.store.EmailHistoryLine(ctx, req.GetEntryId(), afterItem)
	switch {
	case errors.Is(err, errHistoryLineGone):
		return nil, rpcerr.New(codes.NotFound, contract.Domain, contract.ReasonEmailNotFound, "không còn email này trong lịch sử")
	case err != nil:
		s.log.ErrorContext(ctx, "đọc một dòng lịch sử email", storeErrorAttrs(err)...)
		return nil, unavailable("chưa đọc được lịch sử email")
	}
	out := &integrationv1.GetEmailHistoryItemResponse{
		Entry:    historyEntry(detail.line),
		SmtpCode: uint32(max(detail.smtpCode, 0)), // #nosec G115 -- đã kẹp không âm.
		Attempts: uint32(max(detail.attempts, 0)), // #nosec G115 -- đã kẹp không âm.
	}
	if detail.nextItem > 0 {
		out.NextPageToken = strconv.FormatInt(detail.nextItem, 10)
	}
	for _, alert := range detail.alerts {
		out.Alerts = append(out.Alerts, &integrationv1.EmailHistoryAlert{
			AlertId:         alert.subjectID,                    // Để dựng liên kết; rỗng ở thư báo.
			DetectionName:   alert.detection,                    // Tên luật.
			SeverityId:      uint32(max(alert.severity, 0)),     // #nosec G115 -- CHECK giữ 0 hoặc 2–5.
			Hostnames:       alert.hostnames,                    // Máy.
			Closed:          alert.closed,                       // Đã đóng.
			MatchedAt:       timestamppb.New(alert.matchedAt),   // Lúc khớp.
			UnknownAttempts: uint32(max(alert.unknownCount, 0)), // #nosec G115 -- CHECK giữ không âm.
			ErrorCode:       alert.errorCode,                    // Lý do không gửi của mục.
			NoticeGroup:     alert.noticeGroup,                  // Tên nhóm không còn.
		})
	}
	return out, nil
}

// GetEmailRuleHealth trả tình trạng gửi 24 giờ qua của mỗi quy tắc còn dòng trong lịch sử.
//
// Lỗi: PERMISSION_DENIED; UNAVAILABLE khi không đọc được kho.
func (s emailAdmin) GetEmailRuleHealth(ctx context.Context, req *integrationv1.GetEmailRuleHealthRequest) (*integrationv1.GetEmailRuleHealthResponse, error) {
	if err := s.historyReader(ctx, req.GetActor(), req.GetRequestId(), contract.ActionEmailRuleHealth); err != nil {
		return nil, err
	}
	rules, err := s.store.EmailRuleHealth(ctx, s.now().Add(-24*time.Hour))
	if err != nil {
		s.log.ErrorContext(ctx, "đọc tình trạng gửi theo quy tắc", storeErrorAttrs(err)...)
		return nil, unavailable("chưa đọc được tình trạng gửi email")
	}
	out := &integrationv1.GetEmailRuleHealthResponse{}
	for _, rule := range rules {
		out.Rules = append(out.Rules, &integrationv1.EmailRuleHealth{
			RuleId:                 rule.ruleID.String(),
			Waiting:                count32(rule.waiting),      // Thư đang chờ.
			Failed_24H:             count32(rule.failed),       // Thư không gửi được.
			RejectedRecipients_24H: count32(rule.rejected),     // Địa chỉ bị từ chối.
			LastSentAt:             timestamp(rule.lastSentAt), // Vắng khi chưa gửi được lần nào.
		})
	}
	return out, nil
}

// count32 đổi một số đếm của PostgreSQL sang uint32, kẹp vào miền của nó.
func count32(n int64) uint32 {
	return uint32(min(max(n, 0), math.MaxUint32)) // #nosec G115 -- đã kẹp trong miền uint32.
}

// historyEntry đổi một dòng sang message của RPC.
func historyEntry(line historyLine) *integrationv1.EmailHistoryEntry {
	result, _ := contract.EmailResultOf(line.result) // Tên do kho dựng nên luôn có trong bảng.
	return &integrationv1.EmailHistoryEntry{
		EntryId:     line.entryID,                     // Mã để mở dòng.
		CreatedAt:   timestamppb.New(line.createdAt),  // Mục cũ nhất được lưu lúc nào.
		RuleId:      line.ruleID.String(),             // Quy tắc.
		RuleName:    line.ruleName,                    // Tên lúc tạo.
		Recipient:   line.address,                     // Người nhận.
		AlertCount:  count32(line.alertCount),         // Số cảnh báo.
		Result:      result,                           // Kết quả.
		Notice:      line.notice,                      // Thư báo nhóm không còn.
		ErrorCode:   line.errorCode,                   // Lý do, khi có.
		TopSeverity: uint32(max(line.topSeverity, 0)), // #nosec G115 -- CHECK giữ 0 hoặc 2–5.
		FinishedAt:  timestamp(line.finishedAt),       // Vắng khi đang chờ.
	}
}

// parseHistoryQuery kiểm khuôn một lời tìm và trả lỗi của từng ô sai.
func parseHistoryQuery(req *integrationv1.SearchEmailHistoryRequest) (historyQuery, map[string]string) {
	query := historyQuery{size: contract.DefaultEmailHistoryPage}
	violations := map[string]string{}
	if value := strings.TrimSpace(req.GetRecipient()); value != "" {
		address, ok := email.ParseAddress(value) // Đổi về chữ thường, là dạng kho giữ.
		if !ok {
			violations["recipient"] = contract.FieldInvalid
		}
		query.address = address
	}
	if value := req.GetRuleId(); value != "" {
		rule, err := uuid.Parse(value)
		if err != nil {
			violations["rule_id"] = contract.FieldInvalid
		}
		query.rule = uuid.NullUUID{UUID: rule, Valid: err == nil}
	}
	if result := req.GetResult(); result != integrationv1.EmailResult_EMAIL_RESULT_UNSPECIFIED {
		if query.result = contract.EmailResultName(result); query.result == "" {
			violations["result"] = contract.FieldInvalid
		}
	}
	if size := req.GetPageSize(); size > contract.MaxEmailHistoryPage {
		violations["page_size"] = contract.FieldOutOfRange
	} else if size > 0 {
		query.size = int(size)
	}
	if token := req.GetPageToken(); token != "" {
		key, ok := decodeHistoryKey(token)
		if !ok {
			violations["page_token"] = contract.FieldInvalid
		}
		query.after = &key
	}
	return query, violations
}

// encodeHistoryKey dựng mã trang từ khoá của dòng cuối trang.
func encodeHistoryKey(key historyKey) string {
	// Chỉ gồm số, chuỗi, bool và UUID nên Marshal không lỗi.
	raw, _ := json.Marshal(key)
	return base64.RawURLEncoding.EncodeToString(raw)
}

// decodeHistoryKey đọc mã trang do encodeHistoryKey dựng; false khi mã sai khuôn hay thiếu cột.
// Mã không ký: sửa nó chỉ đổi chỗ bắt đầu của trang, người gọi vốn được đọc cả lịch sử.
func decodeHistoryKey(token string) (historyKey, bool) {
	var key historyKey
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || json.Unmarshal(raw, &key) != nil {
		return historyKey{}, false
	}
	if key.FinishedAt <= 0 || key.SendID == uuid.Nil || key.RuleID == uuid.Nil || key.Address == "" {
		return historyKey{}, false
	}
	return key, true
}
