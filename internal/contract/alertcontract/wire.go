package alertcontract

import (
	"bytes"
	"cmp"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/recordcontract"
)

// messageType là giá trị hai header của khuôn hiện tại. Khi nào phải tăng
// phiên bản, và bên nào nâng cấp trước, xem 06.19 mục 3.1 "Đổi khuôn về sau".
var messageType = recordcontract.Type{Name: "ocsf-2004", Version: "1"}

// Các số cố định của lớp Detection Finding trong OCSF 1.4.0.
const (
	ocsfVersion    = "1.4.0"
	classFinding   = 2004               // Lớp Detection Finding: một phát hiện đã qua phân tích.
	categoryUID    = 2                  // Nhóm Findings.
	typeBase       = classFinding * 100 // type_uid = class_uid × 100 + activity_id.
	activityCreate = 1                  // Bản tin đầu của cảnh báo.
	activityUpdate = 2                  // Các bản tin sau.
	analyticRule   = 1                  // Loại phân tích: luật.
	filePathName   = "file.path"        // Đường dẫn tệp không có loại riêng trong OCSF 1.4.0, nên dùng loại 99 kèm chữ.
	filePathType   = "File Path"        // Chữ đi kèm loại 99 của đường dẫn tệp.
)

// payload là khuôn JSON trên topic (06.16 mục 8.2). Encode và Decode dùng
// chung struct này nên tên trường hai phía không thể lệch.
//
// Trường kiểu con trỏ là trường mà số 0, false hay chuỗi rỗng đều có nghĩa.
// Con trỏ nil cho biết bản tin thiếu trường đó, thay vì đọc nhầm thành 0.
type payload struct {
	ClassUID    int          `json:"class_uid"`
	CategoryUID int          `json:"category_uid"`
	TypeUID     int          `json:"type_uid"`
	ActivityID  int          `json:"activity_id"`
	IsAlert     bool         `json:"is_alert"` // Luôn true. SIEM dùng để tách cảnh báo khỏi phát hiện thường.
	SeverityID  int          `json:"severity_id"`
	RiskScore   *int         `json:"risk_score"`
	Time        milli        `json:"time"`       // Giờ tạo bản tin.
	StartTime   milli        `json:"start_time"` // Giờ phát sinh sớm nhất của phần mới.
	EndTime     milli        `json:"end_time"`   // Giờ phát sinh muộn nhất của phần mới.
	Count       *int64       `json:"count"`
	FindingInfo findingInfo  `json:"finding_info"`
	Observables []observable `json:"observables,omitempty"`
	Metadata    metadata     `json:"metadata"`
	EDR         extension    `json:"edr"`
}

// findingInfo mô tả cảnh báo theo OCSF.
type findingInfo struct {
	UID           AlertID        `json:"uid"`
	Title         string         `json:"title"`
	Desc          string         `json:"desc,omitempty"`
	Analytic      analytic       `json:"analytic"`
	Attacks       []attack       `json:"attacks,omitempty"`
	RelatedEvents []relatedEvent `json:"related_events,omitempty"` // Lặp lại ID của edr.evidence, cho SIEM chỉ hiểu OCSF.
}

// analytic là luật đã sinh ra cảnh báo.
type analytic struct {
	UID     uuid.UUID `json:"uid"`
	Name    string    `json:"name"` // OCSF yêu cầu: tên luật. Bằng title, trừ cảnh báo IoC.
	TypeID  int       `json:"type_id"`
	Version string    `json:"version"` // OCSF quy định là chuỗi.
}

// attack bọc một mã kỹ thuật MITRE ATT&CK theo cấu trúc của OCSF.
type attack struct {
	Technique struct {
		UID string `json:"uid"`
	} `json:"technique"`
}

// relatedEvent trỏ tới một sự kiện trong kho.
type relatedEvent struct {
	UID EventID `json:"uid"`
}

// observable là một đối tượng tìm được. Type chỉ có khi TypeID là 99, vì OCSF
// yêu cầu loại "khác" phải kèm chữ giải thích.
type observable struct {
	Name   string         `json:"name"`
	TypeID ObservableType `json:"type_id"`
	Type   string         `json:"type,omitempty"`
	Value  string         `json:"value"`
}

// metadata nhận diện bản tin và sản phẩm đã gửi.
type metadata struct {
	UID     uuid.UUID `json:"uid"`     // ID bản tin, không phải ID cảnh báo.
	Version string    `json:"version"` // Phiên bản OCSF.
	Product product   `json:"product"`
}

// product cho SIEM biết cảnh báo từ sản phẩm nào.
type product struct {
	Name       string `json:"name"`
	VendorName string `json:"vendor_name"`
}

// extension là phần riêng của EDR Server, OCSF không có chỗ tương ứng.
type extension struct {
	Source   Source     `json:"source"`
	Entity   entity     `json:"entity"`
	Partial  *bool      `json:"partial"`
	Agents   []agent    `json:"agents,omitempty"`
	Evidence []evidence `json:"evidence,omitempty"`
	IoC      *indicator `json:"ioc,omitempty"` // Chỉ cảnh báo nguồn ioc có.
}

// indicator là chỉ dấu IoC đã khớp.
type indicator struct {
	Kind  string   `json:"kind"`
	Value string   `json:"value"`
	Lists []string `json:"lists,omitempty"`
}

// entity là thứ các sự kiện trong cảnh báo có chung.
type entity struct {
	Fields []string `json:"fields"`
	Value  *string  `json:"value"`
}

// agent là một bản cài có mặt trong cảnh báo.
type agent struct {
	AgentID  uuid.UUID `json:"agent_id"`
	GroupID  uuid.UUID `json:"group_id"`
	Hostname string    `json:"hostname"`
	LastSeen milli     `json:"last_seen"`
}

// evidence là một sự kiện mẫu.
type evidence struct {
	EventID       EventID   `json:"event_id"`
	AgentID       uuid.UUID `json:"agent_id"`
	GroupID       uuid.UUID `json:"group_id"`
	Time          milli     `json:"time"`
	ExpiresAt     milli     `json:"expires_at"`
	DispositionID int       `json:"disposition_id,omitempty"`
}

// milli là giờ ghi bằng số mili giây từ 1970, kiểu timestamp của OCSF. Trường
// bị thiếu trong JSON để lại giờ chưa gán, và check sẽ từ chối.
type milli time.Time

// MarshalJSON ghi số mili giây.
func (t milli) MarshalJSON() ([]byte, error) {
	return strconv.AppendInt(nil, time.Time(t).UnixMilli(), 10), nil
}

// UnmarshalJSON đọc số mili giây. Trả lỗi khi value không phải số nguyên.
func (t *milli) UnmarshalJSON(value []byte) error {
	ms, err := strconv.ParseInt(string(value), 10, 64)
	if err != nil {
		return errors.New("giờ không phải số mili giây") // Không bọc err vì nó chép lại value.
	}
	*t = milli(time.UnixMilli(ms).UTC())
	return nil
}

// MarshalText ghi ID thành 64 ký tự hex, để encoding/json xuất chuỗi thay vì
// mảng 32 số.
func (id AlertID) MarshalText() ([]byte, error) { return []byte(id.String()), nil }

// UnmarshalText đọc lại chuỗi do MarshalText ghi. Trả lỗi khi text không phải
// 64 ký tự hex.
func (id *AlertID) UnmarshalText(text []byte) error { return parseHash((*[32]byte)(id), text) }

// MarshalText ghi ID thành 64 ký tự hex.
func (id EventID) MarshalText() ([]byte, error) { return []byte(id.String()), nil }

// UnmarshalText đọc 64 ký tự hex. Trả lỗi khi text sai khuôn.
func (id *EventID) UnmarshalText(text []byte) error { return parseHash((*[32]byte)(id), text) }

// parseHash đọc text vào dst. Kiểm độ dài trước, vì hex.Decode ghi tràn dst
// thì panic.
func parseHash(dst *[32]byte, text []byte) error {
	if len(text) != hex.EncodedLen(len(dst)) {
		return errors.New("ID không đủ 64 ký tự hex")
	}
	if _, err := hex.Decode(dst[:], text); err != nil {
		return errors.New("ID có ký tự không phải hex")
	}
	return nil
}

// Encode tạo value của bản ghi Kafka. Dữ liệu quá dài bị cắt theo bảng giới
// hạn ở 06.19 mục 3.1, nên chuỗi do kẻ tấn công đặt không làm hàm này lỗi.
//
// Tham số m là bản tin. AlertID phải tính từ thực thể đầy đủ trước khi gọi.
//
// Trả lỗi khi m thiếu trường bắt buộc, tức là bên gọi viết sai. Bên gọi nên
// Encode ngay trong giao dịch ghi outbox, để lỗi đó lộ ra lúc ghi thay vì làm
// kẹt hàng chờ gửi.
func Encode(m Message) ([]byte, error) {
	m = normalize(m)
	if err := check(m, false); err != nil {
		return nil, fmt.Errorf("mã hoá bản tin cảnh báo: %w", err)
	}
	body, err := marshal(m)
	if err != nil || len(body) <= MaxPayloadBytes {
		return body, err
	}
	// Chỉ danh sách bản cài mới đủ lớn để vượt giới hạn, và chỉ khi tên Máy
	// dài bất thường. Rút ngắn tên thay vì bỏ bớt bản cài: bỏ bản cài là làm
	// một nhóm không thấy cảnh báo của mình.
	for i := range m.Agents { // m.Agents là slice riêng do normalize tạo.
		m.Agents[i].Hostname = cut(m.Agents[i].Hostname, shortHostname)
	}
	return marshal(m)
}

// marshal ghi bản tin đã kiểm thành JSON.
func marshal(m Message) ([]byte, error) {
	activity := activityCreate
	if m.Update {
		activity = activityUpdate
	}
	p := payload{
		ClassUID: classFinding, CategoryUID: categoryUID, TypeUID: typeBase + activity, ActivityID: activity,
		IsAlert: true, SeverityID: m.Severity, RiskScore: &m.RiskScore, Count: &m.Count,
		Time: milli(m.CreatedAt), StartTime: milli(m.FirstSeen), EndTime: milli(m.LastSeen),
		FindingInfo: findingInfo{
			UID: m.AlertID, Title: m.Title, Desc: m.Description,
			Analytic: analytic{UID: m.RuleID, Name: cmp.Or(m.AnalyticName, m.Title), TypeID: analyticRule, Version: strconv.Itoa(m.RuleVersion)},
		},
		Metadata: metadata{
			UID: m.OccurrenceID, Version: ocsfVersion,
			Product: product{Name: "EDR Server", VendorName: "EDR Server"},
		},
		EDR: extension{
			Source:  m.Source,
			Entity:  entity{Fields: m.EntityFields, Value: &m.EntityValue},
			Partial: &m.Partial,
		},
	}
	if m.IoC != nil {
		p.EDR.IoC = &indicator{Kind: m.IoC.Kind, Value: m.IoC.Value, Lists: m.IoC.Lists}
	}
	for _, code := range m.Attacks {
		var a attack
		a.Technique.UID = code
		p.FindingInfo.Attacks = append(p.FindingInfo.Attacks, a)
	}
	for _, o := range m.Observables {
		w := observable{Name: o.Name, TypeID: o.Type, Value: o.Value}
		switch {
		case o.Type != ObservableOther: // Loại có tên trong OCSF thì type_id là đủ.
		case o.Name == filePathName:
			w.Type = filePathType
		default:
			w.Type = o.Name
		}
		p.Observables = append(p.Observables, w)
	}
	for _, a := range m.Agents {
		p.EDR.Agents = append(p.EDR.Agents, agent{
			AgentID: a.ID, GroupID: a.GroupID, Hostname: a.Hostname, LastSeen: milli(a.LastSeen),
		})
	}
	for _, e := range m.Evidence {
		p.FindingInfo.RelatedEvents = append(p.FindingInfo.RelatedEvents, relatedEvent{UID: e.EventID})
		p.EDR.Evidence = append(p.EDR.Evidence, evidence{
			EventID: e.EventID, AgentID: e.AgentID, GroupID: e.GroupID,
			Time: milli(e.Time), ExpiresAt: milli(e.ExpiresAt), DispositionID: e.Disposition,
		})
	}

	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	// Mặc định Go ghi <, >, & thành 6 byte mỗi ký tự để nhúng JSON vào HTML.
	// Bản tin này không nhúng vào HTML.
	enc.SetEscapeHTML(false)
	if err := enc.Encode(p); err != nil {
		return nil, fmt.Errorf("ghi JSON bản tin cảnh báo: %w", err)
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil // Encoder luôn thêm một ký tự xuống dòng.
}

// NewRecord dựng bản ghi Kafka để gửi. Tách khỏi Encode vì outbox lưu value
// đã mã hoá rồi mới gửi, và lần gửi lại phải mang đúng value của lần đầu.
//
// Header lấy theo phiên bản của mã đang chạy, không theo lúc Encode. Ngày có
// phiên bản 2, outbox phải lưu thêm phiên bản của từng dòng; nếu không, value
// khuôn 1 còn chờ gửi sẽ đi ra với header ghi phiên bản 2.
//
// Tham số:
//   - id: cảnh báo của bản tin. Làm key, nên mọi bản tin của một cảnh báo vào
//     cùng partition và giữ thứ tự.
//   - value: kết quả của Encode, lấy từ outbox.
func NewRecord(id AlertID, value []byte) *kgo.Record {
	return &kgo.Record{
		Topic:   Topic,
		Key:     []byte(id.String()),
		Value:   value,
		Headers: messageType.Headers(),
	}
}
