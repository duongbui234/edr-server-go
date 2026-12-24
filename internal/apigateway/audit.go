package apigateway

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// auditRecordJSON là một dòng kiểm toán trong phản hồi HTTPS. Trường con trỏ
// là null khi bản ghi không có giá trị đó.
type auditRecordJSON struct {
	ID              string          `json:"id"`               // UUID của bản ghi.
	OccurredAt      time.Time       `json:"occurred_at"`      // Giờ thao tác theo nơi ghi.
	Service         string          `json:"service"`          // Nơi ghi.
	EventType       string          `json:"event_type"`       // Nhóm sự kiện.
	ActorType       string          `json:"actor_type"`       // user, operator, system, agent hoặc anonymous.
	ActorID         *string         `json:"actor_id"`         // null khi anonymous.
	ActorUsername   *string         `json:"actor_username"`   // Chỉ có với tài khoản.
	ActorIP         *string         `json:"actor_ip"`         // null khi không có kết nối.
	AgentID         *string         `json:"agent_id"`         // Chỉ khi Agent là bên gọi.
	Action          string          `json:"action"`           // Việc đã làm hoặc đã thử.
	ObjectType      string          `json:"object_type"`      // Loại đối tượng.
	ObjectID        *string         `json:"object_id"`        // null nếu không xác định.
	Outcome         string          `json:"outcome"`          // success hoặc failure.
	ReasonCode      *string         `json:"reason_code"`      // Mã lý do khi thất bại.
	OperationReason *string         `json:"operation_reason"` // Lý do quản trị.
	RequestID       string          `json:"request_id"`       // Nối các dòng của một lần gọi.
	Details         json.RawMessage `json:"details"`          // Bằng chứng của từng việc, null khi không có.
	ReceivedAt      time.Time       `json:"received_at"`      // Giờ vào kho gom.
}

// auditSourceJSON là tình trạng một nơi gửi mốc đầy đủ trong phản hồi HTTPS.
type auditSourceJSON struct {
	Service       string     `json:"service"`        // Tên nơi gửi.
	CompleteUntil *time.Time `json:"complete_until"` // null khi chưa nhận mốc nào.
	Stale         bool       `json:"stale"`          // Đang trễ; dữ liệu của nơi này có thể còn thiếu.
}

// registerAudit nối các tuyến của trang Kiểm toán (06.23 mục 8.7) với hành động
// mà Identity & Access phải trả cho đúng mẫu tuyến đó.
func (g *gateway) registerAudit() {
	g.protected(http.MethodGet, contract.AuditPath, contract.AuditReadAction, g.listAuditRecords)
	g.protected(http.MethodPost, contract.AuditExportPath, contract.AuditExportAction, g.exportAuditRecords)
}

// listAuditRecords đọc bộ lọc từ query rồi hỏi kho gom ở Identity & Access.
// Query sai trả 400; IAM không trả lời được, kể cả vì không ghi được kiểm toán
// của lượt xem, trả 503.
//
// Tham số:
//   - session: yêu cầu đã gửi Check; IAM kiểm lại nó trong giao dịch đọc.
func (g *gateway) listAuditRecords(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, _ *iam.CheckedIdentity) {
	in, ok := auditListQuery(r.URL.RawQuery)
	if !ok {
		writeAuthError(w, session.GetRequestId(), contract.InvalidRequest)
		return
	}
	in.Session = session
	out, err := g.auth.ListAuditRecords(r.Context(), in)
	if err != nil {
		writeRPCError(w, session.GetRequestId(), err)
		return
	}
	items := make([]auditRecordJSON, 0, len(out.GetItems()))
	for _, record := range out.GetItems() {
		item, ok := toAuditRecordJSON(record)
		if !ok {
			writeAuthError(w, session.GetRequestId(), contract.Unavailable)
			return
		}
		items = append(items, item)
	}
	sources := make([]auditSourceJSON, 0, len(out.GetSources()))
	for _, source := range out.GetSources() {
		sources = append(sources, auditSourceJSON{
			Service:       source.GetService(),
			CompleteUntil: optionalTime(source.GetCompleteUntil()),
			Stale:         source.GetStale(),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":          items,
		"next_cursor":    optional(out.GetNextCursor()),        // null khi hết.
		"rejected_count": out.GetRejectedCount(),               // Khác 0 là trang đang thiếu bản ghi.
		"sources":        sources,                              // Để trang nêu nơi đang trễ.
		"complete_until": optionalTime(out.GetCompleteUntil()), // null khi còn nơi chưa gửi mốc.
	})
}

// auditListQuery đọc query của GET /api/v1/audit. Tham số lạ, lặp, rỗng hoặc sai
// khuôn trả false. Khuôn của từng trường lọc do Identity & Access kiểm.
func auditListQuery(raw string) (*iam.ListAuditRecordsRequest, bool) {
	query, err := url.ParseQuery(raw)
	if err != nil {
		return nil, false
	}
	filter := &iam.AuditFilter{}
	in := &iam.ListAuditRecordsRequest{Filter: filter}
	for key, values := range query {
		// Byte sai UTF-8 làm việc mã hoá message gRPC hỏng và thành lỗi 503.
		if len(values) != 1 || values[0] == "" || !utf8.ValidString(values[0]) {
			return nil, false
		}
		value, ok := values[0], true
		switch key {
		case "actor":
			filter.Actor = value
		case "action":
			filter.Action = value
		case "object_type":
			filter.ObjectType = value
		case "object_id":
			filter.ObjectId = value
		case "service":
			filter.Service = value
		case "outcome":
			filter.Outcome, ok = value, value == "success" || value == "failure"
		case "from":
			filter.From, ok = queryTime(value)
		case "to":
			filter.To, ok = queryTime(value)
		case "limit":
			n, err := strconv.ParseInt(value, 10, 32)
			in.Limit, ok = int32(n), err == nil && n >= 1 && n <= contract.MaxAuditLimit
		case "cursor":
			in.Cursor = value
		default:
			ok = false
		}
		if !ok {
			return nil, false
		}
	}
	return in, true
}

// toAuditRecordJSON chiếu một dòng từ IAM sang JSON công khai. Trả false khi
// dòng thiếu trường bắt buộc hoặc details không phải JSON, để không gửi phản
// hồi dở cho trình duyệt.
func toAuditRecordJSON(r *iam.AuditRecord) (auditRecordJSON, bool) {
	details := json.RawMessage(r.GetDetailsJson())
	if uuid.Validate(r.GetId()) != nil || !r.GetOccurredAt().IsValid() || !r.GetReceivedAt().IsValid() ||
		(len(details) != 0 && !json.Valid(details)) {
		return auditRecordJSON{}, false
	}
	if len(details) == 0 {
		details = nil // RawMessage nil được viết thành null.
	}
	return auditRecordJSON{
		ID: r.GetId(), OccurredAt: r.GetOccurredAt().AsTime(), Service: r.GetService(), EventType: r.GetEventType(),
		ActorType: r.GetActorType(), ActorID: optional(r.GetActorId()), ActorUsername: optional(r.GetActorUsername()),
		ActorIP: optional(r.GetActorIp()), AgentID: optional(r.GetAgentId()), Action: r.GetAction(),
		ObjectType: r.GetObjectType(), ObjectID: optional(r.GetObjectId()), Outcome: r.GetOutcome(),
		ReasonCode: optional(r.GetReasonCode()), OperationReason: optional(r.GetOperationReason()),
		RequestID: r.GetRequestId(), Details: details, ReceivedAt: r.GetReceivedAt().AsTime(),
	}, true
}

// optional đổi chuỗi rỗng trên dây thành null trong JSON.
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
