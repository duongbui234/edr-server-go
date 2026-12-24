// Package alertcontract là hợp đồng của topic alert (06.16 mục 8.2, 06.19 mục
// 3.1 và 3.2). Detection engine, Agent Management và Identity & Access gửi bản
// tin cảnh báo qua gói này; Alert Management đọc cũng qua gói này. Nhờ dùng
// chung, bên gửi không gửi được bản tin mà bên đọc sẽ từ chối.
//
// Hai từ dễ nhầm:
//   - Cảnh báo (alert): hồ sơ SOC xử lý, nhận diện bằng AlertID.
//   - Bản tin (message): một lần cập nhật hồ sơ đó, nhận diện bằng
//     OccurrenceID. Một cảnh báo có thể nhận nhiều bản tin.
package alertcontract

import (
	"encoding/hex"
	"time"

	"github.com/google/uuid"
)

// Topic là tên topic Redpanda. Topic do deploy/compose/redpanda/provision.sh
// tạo trước, không service nào tự tạo.
const Topic = "alert"

// Giới hạn của từng trường (06.19 mục 3.1). Độ dài tính bằng ký tự Unicode,
// giống hàm length() của PostgreSQL ở Alert Management. Encode cắt phần vượt;
// Decode từ chối bản tin vượt.
const (
	MaxTitle           = 200       // Tên luật, trên một dòng.
	MaxDescription     = 2000      // Mô tả luật.
	MaxAttacks         = 20        // Số mã MITRE ATT&CK.
	MaxAttackID        = 32        // Độ dài một mã; mã dài nhất hiện nay là "T1110.001". Mã dài hơn bị bỏ, không cắt.
	MaxEntityFields    = 8         // Số trường tạo nên thực thể.
	MaxEntityField     = 128       // Độ dài tên một trường.
	MaxEntityValue     = 1024      // Giá trị thực thể để hiển thị.
	MaxAgents          = 1000      // Số bản cài trong một bản tin.
	MaxHostname        = 255       // Tên Máy.
	MaxEvidence        = 20        // Số sự kiện mẫu.
	MaxObservables     = 50        // Số đối tượng tìm được.
	MaxObservableName  = 64        // Tên trường OCSF của đối tượng.
	MaxObservableValue = 512       // Giá trị đối tượng.
	MaxIndicatorKind   = 16        // Loại chỉ dấu IoC, ví dụ "sha256".
	MaxIndicatorValue  = 64        // Giá trị chỉ dấu: SHA-256 dài 64, địa chỉ IPv6 dài nhất 45.
	MaxIndicatorLists  = 5         // Số tên danh sách IoC (06.17 mục 6).
	MaxIndicatorList   = 100       // Độ dài tên một danh sách, bằng CHECK của bảng ioc_list.
	MaxPayloadBytes    = 900 << 10 // 900 KiB. Redpanda từ chối bản ghi trên 1 MiB, và outbox sẽ kẹt ở bản ghi đó mãi.
	shortHostname      = 63        // Độ dài tên Máy khi bản tin vượt MaxPayloadBytes. Đủ cho mọi tên Windows hợp lệ.
	maxSmallint        = 32767     // Trần của kiểu smallint, cột lưu loại đối tượng và kết quả xử lý ở Alert Management.
)

// AlertID nhận diện cảnh báo: SHA-256 của luật, đầu cửa sổ gộp và thực thể
// (NewAlertID). Mọi bên tính ra cùng giá trị nên không cần hỏi nhau.
type AlertID [32]byte

// String trả 64 ký tự hex thường. Đây là dạng dùng trong JSON, làm key Kafka
// và trên đường dẫn REST.
func (id AlertID) String() string { return hex.EncodeToString(id[:]) }

// EventID nhận diện một sự kiện trong kho (06.4 mục 2), cũng là SHA-256.
type EventID [32]byte

// String trả 64 ký tự hex thường, giống cột event_id của ClickHouse.
func (id EventID) String() string { return hex.EncodeToString(id[:]) }

// Source cho SOC biết nơi phát hiện. Trang Cảnh báo có bộ lọc theo giá trị này.
type Source string

const (
	SourceRule     Source = "rule"     // Luật do SOC tạo hoặc nằm trong gói luật có ký.
	SourceIoC      Source = "ioc"      // Sự kiện khớp một chỉ dấu trong danh sách IoC (06.17).
	SourceEndpoint Source = "endpoint" // Lớp bảo vệ trên máy đã phát hiện, server chỉ chuyển tiếp.
	SourceSystem   Source = "system"   // EDR Server báo về chính nó: Agent, tài khoản quản trị, tình trạng phát hiện.
)

// Mức độ theo OCSF. Bản tin chỉ dùng bốn mức này. OCSF còn có 1 (thông tin),
// 6 và 99; bên gửi lấy mức độ từ sự kiện phải tự quy về 2–5.
const (
	SeverityLow      = 2
	SeverityMedium   = 3
	SeverityHigh     = 4
	SeverityCritical = 5
)

// Message là một bản tin cảnh báo, đã tách khỏi khuôn JSON trên topic.
type Message struct {
	OccurrenceID uuid.UUID // ID của bản tin. Gửi lại phải giữ nguyên: Alert Management dựa vào đây để không cộng hai lần.
	AlertID      AlertID   // Cảnh báo được cập nhật. Phải tính từ thực thể đầy đủ, trước khi Encode cắt EntityValue.
	Update       bool      // false: bản tin đầu của cảnh báo (OCSF "Create"). true: các bản tin sau ("Update"). Chỉ để SIEM đọc; Alert Management tự biết cảnh báo mới hay cũ.
	Source       Source    // Nơi phát hiện.

	RuleID      uuid.UUID // Luật sinh ra cảnh báo.
	RuleVersion int       // Phiên bản luật, từ 1.
	Title       string    // Tiêu đề, hiện ở danh sách cảnh báo. Thường là tên luật.
	// AnalyticName là tên luật khi khác tiêu đề, ví dụ cảnh báo IoC có tiêu đề nêu giá trị
	// khớp. Rỗng: tên luật bằng Title.
	AnalyticName string
	Description  string   // Giải thích cho người xử lý. Có thể rỗng.
	Attacks      []string // Mã kỹ thuật MITRE ATT&CK, ví dụ "T1110" (dò mật khẩu). Decode luôn trả slice khác nil.
	Severity     int      // SeverityLow tới SeverityCritical.
	RiskScore    int      // 0–100, để xếp ưu tiên giữa các cảnh báo cùng mức độ.

	EntityFields []string // Các trường tạo nên thực thể, ví dụ "src_endpoint.ip". Không được rỗng: luật không khai trường nào thì ghi "edr.agent_id" (bảng ở 06.16 mục 8.1).
	EntityValue  string   // Thứ mà các sự kiện trong cảnh báo có chung, ví dụ "192.0.2.10".

	Count     int64     // Số sự kiện MỚI trong bản tin này, không phải tổng. 0: tấn công còn tiếp diễn nhưng cảnh báo đã chạm trần.
	Partial   bool      // true: số lần thật có thể lớn hơn. Console hiện "từ N lần trở lên".
	FirstSeen time.Time // Giờ phát sinh sớm nhất của phần mới, theo đồng hồ của Máy.
	LastSeen  time.Time // Giờ phát sinh muộn nhất của phần mới.
	CreatedAt time.Time // Giờ tạo bản tin, theo đồng hồ server.

	Agents      []Agent      // Mọi bản cài có sự kiện mới. Quyết định ai được xem cảnh báo, nên thiếu một bản cài là một nhóm không thấy cảnh báo của mình.
	Evidence    []Evidence   // Vài sự kiện mẫu để SOC mở ngay. Nên lấy mỗi bản cài một sự kiện trước.
	Observables []Observable // IP, tài khoản, tệp, hash để tìm kiếm và gửi SIEM.

	// IoC là chỉ dấu đã khớp, chỉ có ở cảnh báo nguồn ioc. nil với mọi cảnh báo khác.
	// Trường tuỳ chọn trên topic: bên đọc bản cũ bỏ qua nó.
	IoC *Indicator
}

// Indicator là một chỉ dấu IoC đã khớp (06.17 mục 6).
type Indicator struct {
	Kind  string   // sha256, sha1, md5 hoặc ip. Bên đọc nhận cả loại mới thêm sau.
	Value string   // Giá trị đúng như trong danh sách.
	Lists []string // Tên các danh sách có nó lúc khớp, mức độ cao nhất đứng trước, tối đa MaxIndicatorLists.
}

// Agent là một bản cài có mặt trong cảnh báo.
type Agent struct {
	ID       uuid.UUID // Bản cài gửi sự kiện.
	GroupID  uuid.UUID // Nhóm của Máy lúc server nhận sự kiện, dùng để phân quyền. Chỉ bản tin khuôn Phase 1 mới để trống (uuid.Nil).
	Hostname string    // Tên Máy lúc nhận, rỗng nếu chưa biết.
	LastSeen time.Time // Giờ phát sinh muộn nhất của sự kiện mới trên bản cài này.
}

// Evidence là một sự kiện mẫu. Chỉ có ID và vài thông tin để mở được nó;
// nội dung nằm ở kho sự kiện, vì bản tin còn đi tới SIEM bên ngoài.
type Evidence struct {
	EventID     EventID   // Mở nội dung ở Event Search.
	AgentID     uuid.UUID // Bản cài gửi sự kiện.
	GroupID     uuid.UUID // Nhóm lúc nhận. Người xem thiếu nhóm này thì không thấy sự kiện.
	Time        time.Time // Giờ phát sinh. Event Search cần nó để không phải tìm ID trong cả kho.
	ExpiresAt   time.Time // Hạn lưu của sự kiện. Qua giờ này console ghi "đã quá hạn lưu".
	Disposition int       // Lớp bảo vệ trên máy đã làm gì, theo OCSF: 2 đã chặn, 3 đã cách ly, 5 đã xoá, 15 chỉ phát hiện. 0: không có thông tin.
}

// ObservableType là loại đối tượng theo OCSF (observable.type_id).
type ObservableType int

const (
	ObservableIP       ObservableType = 2  // Địa chỉ IP.
	ObservableUser     ObservableType = 4  // Tên tài khoản.
	ObservableFileName ObservableType = 7  // Tên tệp.
	ObservableHash     ObservableType = 8  // Hash của tệp.
	ObservableOther    ObservableType = 99 // Loại khác, ví dụ đường dẫn tệp. Name cho biết là gì.
)

// Observable là một giá trị cụ thể có trong sự kiện mà SOC sẽ đem đi tìm.
type Observable struct {
	Name  string         // Tên trường OCSF chứa giá trị, ví dụ "file.hash.sha256".
	Type  ObservableType // Loại đối tượng.
	Value string         // Giá trị, ví dụ một hash.
}
