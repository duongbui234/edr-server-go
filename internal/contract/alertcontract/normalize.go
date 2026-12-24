package alertcontract

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Khoảng giờ mà cả kho sự kiện (DateTime64(3) của ClickHouse) lẫn PostgreSQL
// đều giữ được. time.Time chưa gán là năm 1, nên giờ bị thiếu cũng nằm ngoài
// khoảng này và bị check từ chối.
var (
	minTime = time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	maxTime = time.Date(2299, 12, 31, 23, 59, 59, int(999*time.Millisecond), time.UTC)
)

// normalize đưa bản tin về dạng duy nhất trước khi gửi: cắt phần vượt giới
// hạn, bỏ phần tử rỗng, gộp phần tử trùng, đưa giờ về mili giây UTC (06.19
// mục 3.1).
//
// Hàm này cắt chứ không báo lỗi, vì độ dài của dòng lệnh, tên Máy hay đường
// dẫn là do kẻ tấn công quyết định. Báo lỗi thì chỉ cần một tên tệp dài là
// chặn được cảnh báo về chính mình.
//
// Trả bản tin mới. Các slice của m không bị sửa, nên bên gọi dùng tiếp được.
// Gọi lần hai trên kết quả thì không đổi gì thêm.
func normalize(m Message) Message {
	m.Title = oneLine(Clean(m.Title, MaxTitle))
	if m.Title == "" {
		// Tên chỉ có dấu cách hoặc ký tự điều khiển. Người tạo luật đặt được
		// tên như vậy, và mất cảnh báo vì một cái tên thì tệ hơn tên khó đọc.
		m.Title = "Luật " + m.RuleID.String()
	}
	m.Description = Clean(m.Description, MaxDescription)
	if m.AnalyticName = oneLine(Clean(m.AnalyticName, MaxTitle)); m.AnalyticName == m.Title {
		m.AnalyticName = "" // Cùng một bản tin chỉ có một dạng: tên trùng tiêu đề thì để trống.
	}
	m.IoC = normalizeIndicator(m.IoC)
	m.EntityValue = Clean(m.EntityValue, MaxEntityValue)
	m.FirstSeen, m.LastSeen, m.CreatedAt = toMilli(m.FirstSeen), toMilli(m.LastSeen), toMilli(m.CreatedAt)

	m.Attacks = normalizeAttacks(m.Attacks)
	m.EntityFields = normalizeEntityFields(m.EntityFields)
	var dropped bool
	m.Agents, dropped = MergeAgents(m.Agents)
	m.Partial = m.Partial || dropped // Thiếu bản cài thì hồ sơ phải nói rõ là chưa đủ.
	m.Evidence = normalizeEvidence(m.Evidence)
	m.Observables = MergeObservables(m.Observables)
	return m
}

// normalizeIndicator cắt chỉ dấu theo giới hạn và bỏ tên danh sách rỗng. Trả bản mới,
// không sửa in; trả nil khi in là nil hoặc thiếu loại hay giá trị, để một phần phụ hỏng
// không làm mất cả cảnh báo.
func normalizeIndicator(in *Indicator) *Indicator {
	if in == nil {
		return nil
	}
	out := &Indicator{Kind: Clean(in.Kind, MaxIndicatorKind), Value: Clean(in.Value, MaxIndicatorValue)}
	if out.Kind == "" || out.Value == "" {
		return nil
	}
	for _, name := range in.Lists {
		if name = oneLine(Clean(name, MaxIndicatorList)); name == "" {
			continue
		}
		if len(out.Lists) == MaxIndicatorLists {
			break
		}
		out.Lists = append(out.Lists, name)
	}
	return out
}

// normalizeAttacks giữ tối đa MaxAttacks mã MITRE khác nhau. Mã quá dài bị bỏ
// thay vì cắt: nửa đầu của một mã là một mã khác, và SOC sẽ tra nhầm kỹ thuật.
//
// Luôn trả slice khác nil. Alert Management ghi thẳng slice này vào cột mảng
// NOT NULL, mà slice nil vào PostgreSQL là NULL và cảnh báo sẽ bị từ chối.
func normalizeAttacks(in []string) []string {
	out := []string{}
	for _, code := range in {
		if code == "" || badText(code, MaxAttackID) || !utf8.ValidString(code) || slices.Contains(out, code) {
			continue
		}
		if len(out) == MaxAttacks {
			break
		}
		out = append(out, code)
	}
	return out
}

// normalizeEntityFields giữ tối đa MaxEntityFields tên trường không rỗng.
// Phần này chỉ để hiển thị: AlertID đã được tính từ trước.
func normalizeEntityFields(in []string) []string {
	var out []string
	for _, name := range in {
		if name = Clean(name, MaxEntityField); name == "" {
			continue
		}
		if len(out) == MaxEntityFields {
			break
		}
		out = append(out, name)
	}
	return out
}

// MergeAgents gộp các dòng cùng bản cài và cùng nhóm. Vượt MaxAgents thì
// giữ bản cài mới nhất của từng nhóm trước, còn chỗ mới lấy tiếp các bản cài
// thấy gần nhất. Chỉ lấy theo giờ thì một nhóm có thể mất hết bản cài, và
// người phụ trách nhóm đó không thấy cảnh báo.
//
// Cùng bản cài nhưng khác nhóm là hai dòng: Máy vừa được chuyển nhóm thì
// người xem của cả hai nhóm đều phải thấy cảnh báo.
//
// Detection engine cũng gọi hàm này khi cộng dồn phần chưa gửi, để phần giữ lại
// trong kho và phần giữ lại lúc gửi theo cùng một quy tắc.
//
// Trả danh sách mới và true khi có bản cài bị bỏ vì vượt giới hạn.
func MergeAgents(in []Agent) ([]Agent, bool) {
	type key struct{ agent, group uuid.UUID }
	latest := make(map[key]Agent, len(in))
	for _, a := range in {
		a.Hostname = Clean(a.Hostname, MaxHostname)
		a.LastSeen = toMilli(a.LastSeen)
		k := key{agent: a.ID, group: a.GroupID}
		old, seen := latest[k]
		// Lấy tên Máy ở lần thấy muộn nhất. Hai lần cùng giờ thì lấy tên lớn
		// hơn, giống câu SQL của Alert Management, để thứ tự đầu vào không
		// làm đổi kết quả.
		if !seen || cmp.Or(a.LastSeen.Compare(old.LastSeen), cmp.Compare(a.Hostname, old.Hostname)) > 0 {
			latest[k] = a
		}
	}
	newestFirst := func(a, b Agent) int {
		return cmp.Or(
			b.LastSeen.Compare(a.LastSeen), // Mới nhất đứng trước, để phần bị cắt là phần cũ nhất.
			bytes.Compare(a.ID[:], b.ID[:]),
			bytes.Compare(a.GroupID[:], b.GroupID[:]),
		)
	}
	all := slices.SortedFunc(maps.Values(latest), newestFirst)
	if len(all) <= MaxAgents {
		return all, false
	}

	var first, rest []Agent // first: bản cài mới nhất của mỗi nhóm. rest: phần còn lại.
	seen := make(map[uuid.UUID]bool)
	for _, a := range all {
		if seen[a.GroupID] {
			rest = append(rest, a)
			continue
		}
		seen[a.GroupID] = true
		first = append(first, a)
	}
	kept := slices.Concat(first, rest)[:MaxAgents]
	slices.SortFunc(kept, newestFirst) // Trả về đúng một thứ tự, dù có phải cắt hay không.
	return kept, true
}

// normalizeEvidence giữ MaxEvidence sự kiện đầu tiên, mỗi sự kiện một lần.
// Thứ tự do bên gửi chọn được giữ nguyên.
func normalizeEvidence(in []Evidence) []Evidence {
	var out []Evidence
	seen := make(map[EventID]bool, MaxEvidence)
	for _, e := range in {
		if seen[e.EventID] {
			continue
		}
		if len(out) == MaxEvidence {
			break
		}
		seen[e.EventID] = true
		e.Time, e.ExpiresAt = toMilli(e.Time), toMilli(e.ExpiresAt)
		if badDisposition(e.Disposition) {
			e.Disposition = 0 // Coi như không có thông tin. Vẫn mở được sự kiện để xem giá trị gốc.
		}
		out = append(out, e)
	}
	return out
}

// MergeObservables giữ MaxObservables đối tượng khác nhau đầu tiên. So
// trùng sau khi cắt, vì Alert Management lưu và so giá trị đã cắt. Detection
// engine cũng gọi hàm này khi cộng dồn phần chưa gửi.
func MergeObservables(in []Observable) []Observable {
	type key struct{ name, value string }
	var out []Observable
	seen := make(map[key]bool, MaxObservables)
	for _, o := range in {
		o.Name, o.Value = Clean(o.Name, MaxObservableName), Clean(o.Value, MaxObservableValue)
		k := key{name: o.Name, value: o.Value}
		if o.Name == "" || o.Value == "" || seen[k] {
			continue
		}
		if len(out) == MaxObservables {
			break
		}
		seen[k] = true
		if badObservableType(o.Type) {
			o.Type = ObservableOther
		}
		out = append(out, o)
	}
	return out
}

// check báo lỗi khi bản tin thiếu trường bắt buộc hoặc vượt giới hạn. Encode
// gọi sau normalize, Decode gọi trên dữ liệu vừa đọc. Dùng chung một hàm nên
// bản tin gửi được thì chắc chắn đọc được.
//
// Tham số phase1 cho phép bản cài không có nhóm. Chỉ khuôn Phase 1 mới thiếu
// nhóm; ở khuôn mới, thiếu nhóm nghĩa là người phụ trách nhóm đó không thấy
// cảnh báo, nên phải báo lỗi.
//
// Lỗi trả về nêu tên trường, không kèm giá trị: nó sẽ vào log, còn giá trị
// là dữ liệu kẻ tấn công có thể kiểm soát.
func check(m Message, phase1 bool) error {
	switch {
	case m.OccurrenceID == uuid.Nil:
		return errors.New("thiếu ID bản tin")
	case m.AlertID == AlertID{}:
		return errors.New("thiếu ID cảnh báo")
	case m.Source != SourceRule && m.Source != SourceIoC && m.Source != SourceEndpoint && m.Source != SourceSystem:
		return errors.New("nguồn phát hiện không nằm trong rule, ioc, endpoint, system")
	case m.RuleID == uuid.Nil:
		return errors.New("thiếu ID luật")
	case m.RuleVersion < 1 || m.RuleVersion > math.MaxInt32: // Cột integer của PostgreSQL.
		return errors.New("phiên bản luật ngoài khoảng 1 tới 2.147.483.647")
	case m.Title == "" || badText(m.Title, MaxTitle) || oneLine(m.Title) != m.Title:
		return errors.New("tên luật rỗng, quá dài hoặc có nhiều dòng")
	case badText(m.Description, MaxDescription):
		return errors.New("mô tả luật quá dài hoặc có ký tự NUL")
	case badText(m.AnalyticName, MaxTitle):
		return errors.New("tên luật quá dài hoặc có ký tự NUL")
	case badIndicator(m.IoC):
		return errors.New("chỉ dấu IoC thiếu loại hay giá trị, quá dài, hoặc có quá nhiều danh sách")
	case m.Severity < SeverityLow || m.Severity > SeverityCritical:
		return errors.New("mức độ ngoài khoảng 2 tới 5")
	case m.RiskScore < 0 || m.RiskScore > 100:
		return errors.New("điểm rủi ro ngoài khoảng 0 tới 100")
	case badText(m.EntityValue, MaxEntityValue): // Rỗng vẫn hợp lệ: sự kiện có thể có trường gộp là chuỗi rỗng.
		return errors.New("giá trị thực thể quá dài hoặc có ký tự NUL")
	case m.Count < 0:
		return errors.New("số sự kiện âm")
	case badTime(m.FirstSeen) || badTime(m.LastSeen) || badTime(m.CreatedAt):
		return errors.New("thiếu giờ, hoặc giờ ngoài khoảng năm 1900 tới 2299")
	case m.FirstSeen.After(m.LastSeen):
		return errors.New("giờ đầu đứng sau giờ cuối")
	case len(m.EntityFields) == 0 || len(m.EntityFields) > MaxEntityFields:
		return errors.New("thiếu trường thực thể, hoặc có quá nhiều")
	case len(m.Attacks) > MaxAttacks || len(m.Agents) > MaxAgents ||
		len(m.Evidence) > MaxEvidence || len(m.Observables) > MaxObservables:
		return errors.New("một danh sách có quá nhiều phần tử")
	case len(m.Agents) == 0 && m.Source != SourceSystem:
		// Không có bản cài thì chỉ người xem được mọi nhóm mới thấy cảnh báo.
		// Luật, IoC và lớp bảo vệ trên máy đều bắt đầu từ sự kiện của một bản
		// cài, nên danh sách rỗng chắc chắn là lỗi của bên gửi.
		return errors.New("thiếu danh sách bản cài")
	}
	for i, name := range m.EntityFields {
		if name == "" || badText(name, MaxEntityField) {
			return fmt.Errorf("trường thực thể thứ %d rỗng hoặc quá dài", i)
		}
	}
	for i, code := range m.Attacks {
		if code == "" || badText(code, MaxAttackID) {
			return fmt.Errorf("mã MITRE thứ %d rỗng hoặc quá dài", i)
		}
	}
	for i, a := range m.Agents {
		if a.ID == uuid.Nil || (a.GroupID == uuid.Nil && !phase1) || badText(a.Hostname, MaxHostname) || badTime(a.LastSeen) {
			return fmt.Errorf("bản cài thứ %d thiếu ID, nhóm, giờ, hoặc tên Máy quá dài", i)
		}
	}
	for i, e := range m.Evidence {
		if e.EventID == (EventID{}) || e.AgentID == uuid.Nil || e.GroupID == uuid.Nil ||
			badTime(e.Time) || badTime(e.ExpiresAt) || badDisposition(e.Disposition) {
			return fmt.Errorf("sự kiện mẫu thứ %d thiếu ID, bản cài, nhóm, giờ, hoặc sai kết quả xử lý", i)
		}
	}
	for i, o := range m.Observables {
		if o.Name == "" || badText(o.Name, MaxObservableName) ||
			o.Value == "" || badText(o.Value, MaxObservableValue) || badObservableType(o.Type) {
			return fmt.Errorf("đối tượng thứ %d thiếu tên, giá trị, loại, hoặc quá dài", i)
		}
	}
	return nil
}

// Clean trả s đã cắt còn tối đa limit ký tự và lưu được vào PostgreSQL. Byte
// không phải UTF-8 và ký tự NUL thành U+FFFD (hiện là dấu hỏi trong hình
// thoi), vì PostgreSQL từ chối cả hai. Bên lưu chuỗi lấy từ sự kiện phải gọi
// hàm này trước: kẻ tấn công đặt được NUL vào tên tài khoản, và một lần ghi bị
// từ chối là cả lát của luật bị bỏ.
func Clean(s string, limit int) string {
	// Cắt trước để không phải quét hết một chuỗi dài hàng MB.
	s = strings.ToValidUTF8(cut(s, limit), "\uFFFD")
	return strings.ReplaceAll(s, "\x00", "\uFFFD")
}

// cut trả limit ký tự Unicode đầu tiên của s. Không cắt giữa một ký tự nhiều
// byte, ví dụ chữ có dấu tiếng Việt.
func cut(s string, limit int) string {
	if len(s) <= limit { // Số byte không bao giờ nhỏ hơn số ký tự.
		return s
	}
	n := 0
	for i := range s { // i là vị trí byte đầu của mỗi ký tự.
		if n == limit {
			return s[:i]
		}
		n++
	}
	return s
}

// oneLine thay xuống dòng, ký tự điều khiển và hai ký tự ngắt dòng của
// Unicode bằng dấu cách, rồi bỏ khoảng trắng hai đầu. Tên luật đi vào danh
// sách, tiêu đề email và dòng CEF; ký tự xuống dòng ở đó sẽ tạo dòng giả.
func oneLine(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, s))
}

// toMilli đưa giờ về UTC và bỏ phần nhỏ hơn mili giây, đúng những gì JSON giữ
// được. Nhờ vậy bản tin trước khi gửi và sau khi đọc bằng nhau.
func toMilli(t time.Time) time.Time { return time.UnixMilli(t.UnixMilli()).UTC() }

// badText cho biết s dài quá limit ký tự hoặc có ký tự NUL.
func badText(s string, limit int) bool {
	return utf8.RuneCountInString(s) > limit || strings.ContainsRune(s, 0)
}

// badIndicator cho biết phần edr.ioc không lưu được. nil là hợp lệ: cảnh báo không
// phải của IoC.
func badIndicator(in *Indicator) bool {
	if in == nil {
		return false
	}
	if in.Kind == "" || badText(in.Kind, MaxIndicatorKind) || in.Value == "" || badText(in.Value, MaxIndicatorValue) ||
		len(in.Lists) > MaxIndicatorLists {
		return true
	}
	return slices.ContainsFunc(in.Lists, func(name string) bool { return name == "" || badText(name, MaxIndicatorList) })
}

// badTime cho biết t chưa được gán hoặc nằm ngoài khoảng lưu được.
func badTime(t time.Time) bool { return t.Before(minTime) || t.After(maxTime) }

// badDisposition cho biết kết quả xử lý không vừa cột smallint. 0 hợp lệ và
// nghĩa là không có thông tin.
func badDisposition(id int) bool { return id < 0 || id > maxSmallint }

// badObservableType cho biết loại đối tượng bị thiếu hoặc không vừa cột
// smallint. Loại chưa có hằng vẫn được nhận, để bên gửi bản mới thêm loại mà
// Alert Management bản cũ không bỏ mất cả cảnh báo.
func badObservableType(t ObservableType) bool { return t < 1 || t > maxSmallint }
