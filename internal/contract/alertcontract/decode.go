package alertcontract

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/recordcontract"
)

// RecordError là lỗi vĩnh viễn của một bản ghi: đọc lại bao nhiêu lần cũng
// vẫn lỗi. Alert Management lưu bản ghi đó vào alert_reject rồi đọc tiếp.
type RecordError struct {
	Code string // Một mã trong recordcontract.ErrorCodes. Dùng làm nhãn metric và cột error_code.
	Err  error  // Lý do cụ thể cho người vận hành. Không chứa nội dung bản ghi.
}

// Error ghép mã và lý do thành một dòng log.
func (e *RecordError) Error() string {
	return "bản ghi cảnh báo hỏng (" + e.Code + "): " + e.Err.Error()
}

// Unwrap cho errors.Is và errors.As nhìn vào lý do bên trong.
func (e *RecordError) Unwrap() error { return e.Err }

// Decode đọc một bản ghi của topic alert, cả khuôn OCSF 2004 lẫn khuôn Phase 1
// (06.19 mục 3.1, 3.2). Bên gọi không cần biết bản ghi thuộc khuôn nào.
//
// Tham số r là bản ghi lấy từ Redpanda: header chọn khuôn, key được so với ID
// trong value, value là JSON.
//
// Trả bản tin đã kiểm đủ mọi giới hạn, hoặc *RecordError. Mọi lỗi của hàm này
// là vĩnh viễn, bên gọi không cần thử lại.
func Decode(r *kgo.Record) (Message, error) {
	header, found, code := recordcontract.ReadType(r.Headers)
	var (
		m   Message
		err error
		key string // Key mà khuôn này phải có.
	)
	switch {
	case code != "":
		return Message{}, &RecordError{Code: code, Err: errors.New("thiếu hoặc lặp header edr-type, edr-version")}
	case !found:
		m, err = decodePhase1(r.Value)
		key = m.OccurrenceID.String() // Phase 1 chưa có ID cảnh báo nên lấy ID bản tin làm key.
	case header.Name != messageType.Name:
		return Message{}, &RecordError{Code: recordcontract.ErrorUnknownType, Err: errors.New("topic alert không có loại bản tin này")}
	case header.Version != messageType.Version:
		return Message{}, &RecordError{Code: recordcontract.ErrorUnsupportedVersion, Err: errors.New("cần nâng cấp Alert Management để đọc phiên bản này")}
	default:
		m, err = decodeFinding(r.Value)
		key = m.AlertID.String()
	}
	if err == nil {
		err = check(m, !found)
	}
	if err != nil {
		return Message{}, &RecordError{Code: recordcontract.ErrorInvalidPayload, Err: err}
	}
	if string(r.Key) != key {
		return Message{}, &RecordError{Code: recordcontract.ErrorInvalidKey, Err: errors.New("key không khớp ID trong value")}
	}
	// check đã qua nên không còn gì để cắt. Bước này chỉ gộp phần tử trùng,
	// sắp thứ tự và đưa giờ của khuôn Phase 1 về mili giây.
	return normalize(m), nil
}

// decodeFinding đọc value của khuôn hiện tại. Trường lạ được bỏ qua để bên
// gửi bản mới thêm trường mà không phải nâng cấp bên đọc trước. Lỗi nghĩa là
// JSON hỏng, thiếu trường, hoặc không phải lớp Detection Finding.
func decodeFinding(value []byte) (Message, error) {
	var p payload
	if err := json.Unmarshal(value, &p); err != nil {
		return Message{}, jsonError(err)
	}
	if p.ClassUID != classFinding || p.TypeUID != typeBase+p.ActivityID ||
		(p.ActivityID != activityCreate && p.ActivityID != activityUpdate) {
		return Message{}, errors.New("class_uid, type_uid hoặc activity_id không phải của một bản tin cảnh báo")
	}
	if p.RiskScore == nil || p.Count == nil || p.EDR.Partial == nil || p.EDR.Entity.Value == nil {
		return Message{}, errors.New("thiếu risk_score, count, edr.partial hoặc edr.entity.value")
	}
	version, err := strconv.Atoi(p.FindingInfo.Analytic.Version)
	if err != nil {
		return Message{}, errors.New("phiên bản luật không phải số nguyên") // Không bọc err vì nó chép lại giá trị.
	}
	m := Message{
		OccurrenceID: p.Metadata.UID,
		AlertID:      p.FindingInfo.UID,
		Update:       p.ActivityID == activityUpdate,
		Source:       p.EDR.Source,
		RuleID:       p.FindingInfo.Analytic.UID,
		RuleVersion:  version,
		Title:        p.FindingInfo.Title,
		Description:  p.FindingInfo.Desc,
		Severity:     p.SeverityID,
		RiskScore:    *p.RiskScore,
		EntityFields: p.EDR.Entity.Fields,
		EntityValue:  *p.EDR.Entity.Value,
		Count:        *p.Count,
		Partial:      *p.EDR.Partial,
		FirstSeen:    time.Time(p.StartTime),
		LastSeen:     time.Time(p.EndTime),
		CreatedAt:    time.Time(p.Time),
	}
	if name := p.FindingInfo.Analytic.Name; name != m.Title {
		m.AnalyticName = name
	}
	if p.EDR.IoC != nil {
		m.IoC = &Indicator{Kind: p.EDR.IoC.Kind, Value: p.EDR.IoC.Value, Lists: p.EDR.IoC.Lists}
	}
	for _, a := range p.FindingInfo.Attacks {
		m.Attacks = append(m.Attacks, a.Technique.UID)
	}
	for _, a := range p.EDR.Agents {
		m.Agents = append(m.Agents, Agent{ID: a.AgentID, GroupID: a.GroupID, Hostname: a.Hostname, LastSeen: time.Time(a.LastSeen)})
	}
	for _, e := range p.EDR.Evidence {
		m.Evidence = append(m.Evidence, Evidence{
			EventID: e.EventID, AgentID: e.AgentID, GroupID: e.GroupID,
			Time: time.Time(e.Time), ExpiresAt: time.Time(e.ExpiresAt), Disposition: e.DispositionID,
		})
	}
	for _, o := range p.Observables {
		m.Observables = append(m.Observables, Observable{Name: o.Name, Type: o.TypeID, Value: o.Value})
	}
	return m, nil
}

// phase1Alert gộp hai khuôn JSON của Phase 1. Agent Management ghi machine_id
// và agent_id; Identity & Access ghi user_id và locked_until. Không đọc
// locked_until vì hồ sơ cảnh báo không cần tới.
type phase1Alert struct {
	OccurrenceID uuid.UUID `json:"occurrence_id"`
	Kind         string    `json:"kind"`
	OccurredAt   time.Time `json:"occurred_at"`
	MachineID    uuid.UUID `json:"machine_id"`
	AgentID      uuid.UUID `json:"agent_id"`
	UserID       uuid.UUID `json:"user_id"`
	Username     string    `json:"username"` // Tên đăng nhập của user_id; rỗng ở bản tin của Identity & Access bản cũ.
}

// decodePhase1 đọc value của khuôn Phase 1 rồi điền tên, mức độ và cách gộp
// theo luật hệ thống. Bản cài không có nhóm và tên Máy vì khuôn cũ không ghi.
//
// Trả lỗi khi JSON hỏng, kind lạ hoặc thiếu ID của loại đó.
func decodePhase1(value []byte) (Message, error) {
	var a phase1Alert
	if err := json.Unmarshal(value, &a); err != nil {
		return Message{}, jsonError(err)
	}
	return SystemAlert{
		Kind: a.Kind, OccurrenceID: a.OccurrenceID, OccurredAt: a.OccurredAt,
		MachineID: a.MachineID, Agent: Agent{ID: a.AgentID}, UserID: a.UserID,
		Username: a.Username, // Thành đối tượng user.name của cảnh báo khoá tài khoản.
	}.Message()
}

// jsonError đổi lỗi của encoding/json thành lời không chứa giá trị trong bản
// ghi. Lỗi gốc có thể chép nguyên một chuỗi dài hàng trăm KB vào log. Người
// vận hành cần xem giá trị thì đọc bản ghi gốc ở alert_reject.
func jsonError(err error) error {
	if syntax, ok := errors.AsType[*json.SyntaxError](err); ok {
		return fmt.Errorf("JSON hỏng ở byte %d", syntax.Offset)
	}
	if mismatch, ok := errors.AsType[*json.UnmarshalTypeError](err); ok {
		return fmt.Errorf("trường %s sai kiểu", mismatch.Field) // Tên trường lấy từ struct ở trên, không lấy từ bản ghi.
	}
	return errors.New("một ID hoặc một giờ sai khuôn")
}
