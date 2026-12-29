// Package auditcontract là khuôn bản tin trên topic audit (06.23 mục 8.2): bản
// sao của một dòng audit_events do nơi ghi gửi để Identity & Access đưa vào kho
// gom (ADR 0014), hoặc mốc đầy đủ của nơi đó (mục 8.5).
package auditcontract

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

const (
	// Topic là topic chung của mọi bản sao kiểm toán: một partition, giữ 7 ngày.
	Topic = "audit"
	// Retention là thời gian broker giữ topic (06.23 mục 8.2); provision.sh đặt
	// cùng giá trị. Identity & Access ngừng lâu hơn mức này thì mất bản sao.
	Retention = 7 * 24 * time.Hour
	// HeaderKind nói thân bản tin là loại gì; thiếu thì bên đọc từ chối.
	HeaderKind = "edr-audit-kind"
	// KindRecord là bản sao của một bản ghi kiểm toán, key là ID bản ghi.
	KindRecord = "record"
	// KindWatermark là mốc đầy đủ của một nơi gửi, key là tên nơi đó.
	KindWatermark = "watermark"
	// ArchiveGroup là consumer group của Identity & Access. ACL của Redpanda chỉ
	// cho danh tính identity-access dùng đúng tên này.
	ArchiveGroup = "edr-identity-access-audit-v1"
	// DLQService là cột service của bản ghi do công cụ edr-dlq ghi.
	DLQService = "edr-dlq"
)

// Mã lý do khi bản tin sai khuôn, ghi vào audit_archive_reject.error_code.
const (
	CodeKind    = "AUDIT_KIND"    // Thiếu header hoặc loại lạ.
	CodeJSON    = "AUDIT_JSON"    // Thân không đọc được thành bản ghi.
	CodeField   = "AUDIT_FIELD"   // Thiếu một trường bắt buộc.
	CodeService = "AUDIT_SERVICE" // service không phải một nơi được gửi.
)

// senders là các giá trị service được gửi qua topic. identity-access không có
// trong danh sách: bản ghi của nó vào thẳng kho gom bằng trigger.
var senders = []string{mtls.AgentManagement, mtls.DetectionEngine, mtls.AlertManagement, mtls.EventSearch, mtls.IntegrationService, mtls.UpdateService, DLQService}

// watermarkServices là các nơi gửi mốc đầy đủ: những nơi có vòng gửi chạy nền,
// theo thứ tự hiện trên trang. edr-dlq chỉ gửi khi chạy lệnh nên không có mốc;
// bản ghi của identity-access vào thẳng kho gom nên luôn đầy đủ.
var watermarkServices = []string{mtls.AgentManagement, mtls.AlertManagement, mtls.DetectionEngine, mtls.EventSearch, mtls.IntegrationService, mtls.UpdateService}

// WatermarkServices trả bản sao danh sách các nơi gửi mốc đầy đủ.
func WatermarkServices() []string { return slices.Clone(watermarkServices) }

// Watermark là thân bản tin watermark. Cả hai mốc là đồng hồ của database nơi gửi.
type Watermark struct {
	Service       string    `json:"service"`        // Nơi gửi.
	AsOf          time.Time `json:"as_of"`          // Lúc tính mốc.
	CompleteUntil time.Time `json:"complete_until"` // Mọi bản ghi xếp hàng trước mốc này đã lên topic.
}

// Record là thân bản tin record: đúng các cột của audit_events, do PostgreSQL
// dựng bằng to_jsonb. Trường con trỏ là cột có thể NULL. Khoá JSON lạ được bỏ
// qua, nên thêm cột ở bảng gốc thì nâng cấp kho gom trước.
type Record struct {
	ID              uuid.UUID       `json:"id"`               // ID do nơi ghi cấp; kho gom loại trùng theo nó.
	OccurredAt      time.Time       `json:"occurred_at"`      // Giờ thao tác theo nơi ghi, kèm độ lệch múi giờ.
	Service         string          `json:"service"`          // Nơi ghi.
	EventType       string          `json:"event_type"`       // Nhóm sự kiện của nơi ghi.
	ActorType       string          `json:"actor_type"`       // user, operator, system, agent hoặc anonymous.
	ActorID         *string         `json:"actor_id"`         // NULL khi anonymous.
	ActorIP         *string         `json:"actor_ip"`         // IP quan sát, nếu có kết nối.
	AgentID         *string         `json:"agent_id"`         // Chỉ khi Agent là bên gọi.
	Action          string          `json:"action"`           // Việc đã làm hoặc đã thử.
	ObjectType      string          `json:"object_type"`      // Loại đối tượng.
	ObjectID        *string         `json:"object_id"`        // ID đối tượng, nếu xác định được.
	Outcome         string          `json:"outcome"`          // success hoặc failure.
	ReasonCode      *string         `json:"reason_code"`      // Mã lý do khi thất bại.
	OperationReason *string         `json:"operation_reason"` // Lý do quản trị, có thể là chữ người dùng gõ.
	RequestID       uuid.UUID       `json:"request_id"`       // Nối các dòng của cùng một lần gọi.
	Details         json.RawMessage `json:"details"`          // Bằng chứng riêng của từng việc; nil khi không có.
}

// RecordError nói một bản tin không bao giờ đọc được: bên đọc đưa nó vào
// audit_archive_reject và đi tiếp.
type RecordError struct {
	Code string // Một trong các hằng Code….
	Err  error  // Chi tiết cho log.
}

// Error trả mã kèm chi tiết.
func (e *RecordError) Error() string { return fmt.Sprintf("%s: %v", e.Code, e.Err) }

// Unwrap trả lỗi gốc.
func (e *RecordError) Unwrap() error { return e.Err }

// NewRecord dựng bản tin record.
//
// Tham số:
//   - id:   audit_outbox.audit_id, làm key để các bản gửi lại đi cùng key.
//   - body: audit_outbox.record, gửi nguyên byte.
func NewRecord(id uuid.UUID, body []byte) *kgo.Record {
	return &kgo.Record{
		Topic:   Topic,
		Key:     []byte(id.String()),
		Value:   body,
		Headers: []kgo.RecordHeader{{Key: HeaderKind, Value: []byte(KindRecord)}}, // Bên đọc phân loại trước khi giải mã thân.
	}
}

// NewWatermark trả hàm dựng bản tin watermark của service, cho vòng gửi ở
// platform, vốn không được import contract. Hàm đó nhận giờ tính mốc asOf và
// mốc completeUntil, đều theo đồng hồ database; trả lỗi khi một giờ không viết
// được thành JSON.
func NewWatermark(service string) func(asOf, completeUntil time.Time) (*kgo.Record, error) {
	return func(asOf, completeUntil time.Time) (*kgo.Record, error) {
		body, err := json.Marshal(Watermark{Service: service, AsOf: asOf, CompleteUntil: completeUntil})
		if err != nil {
			return nil, fmt.Errorf("dựng mốc đầy đủ: %w", err)
		}
		return &kgo.Record{
			Topic:   Topic,
			Key:     []byte(service),
			Value:   body,
			Headers: []kgo.RecordHeader{{Key: HeaderKind, Value: []byte(KindWatermark)}},
		}, nil
	}
}

// Kind trả giá trị header loại của bản tin, rỗng khi thiếu header.
func Kind(message *kgo.Record) string {
	kind := ""
	for _, header := range message.Headers {
		if header.Key == HeaderKind {
			kind = string(header.Value)
		}
	}
	return kind
}

// DecodeWatermark đọc một bản tin watermark và kiểm các trường bắt buộc. Mọi
// lỗi trả về là *RecordError.
func DecodeWatermark(message *kgo.Record) (Watermark, error) {
	if kind := Kind(message); kind != KindWatermark {
		return Watermark{}, &RecordError{Code: CodeKind, Err: fmt.Errorf("header %s là %q", HeaderKind, kind)}
	}
	var out Watermark
	if err := json.Unmarshal(message.Value, &out); err != nil {
		return Watermark{}, &RecordError{Code: CodeJSON, Err: err}
	}
	if out.Service == "" || out.AsOf.IsZero() || out.CompleteUntil.IsZero() {
		return Watermark{}, &RecordError{Code: CodeField, Err: errors.New("thiếu trường bắt buộc")}
	}
	if !slices.Contains(watermarkServices, out.Service) {
		return Watermark{}, &RecordError{Code: CodeService, Err: errors.New("service không được gửi mốc")}
	}
	return out, nil
}

// Decode đọc một bản tin record và kiểm các trường bắt buộc. Mọi lỗi trả về là
// *RecordError.
func Decode(message *kgo.Record) (Record, error) {
	if kind := Kind(message); kind != KindRecord {
		return Record{}, &RecordError{Code: CodeKind, Err: fmt.Errorf("header %s là %q", HeaderKind, kind)}
	}
	var out Record
	if err := json.Unmarshal(message.Value, &out); err != nil {
		return Record{}, &RecordError{Code: CodeJSON, Err: err}
	}
	if out.ID == uuid.Nil || out.OccurredAt.IsZero() || out.RequestID == uuid.Nil || out.Service == "" ||
		out.EventType == "" || out.ActorType == "" || out.Action == "" || out.ObjectType == "" || out.Outcome == "" {
		return Record{}, &RecordError{Code: CodeField, Err: errors.New("thiếu trường bắt buộc")}
	}
	if !slices.Contains(senders, out.Service) {
		return Record{}, &RecordError{Code: CodeService, Err: errors.New("service không được gửi qua topic")}
	}
	// encoding/json đưa nguyên chữ "null" vào RawMessage; kho gom phải nhận NULL.
	if string(out.Details) == "null" {
		out.Details = nil
	}
	return out, nil
}
