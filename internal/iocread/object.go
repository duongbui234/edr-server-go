package iocread

// Đọc đối tượng STIX 2.1 loại indicator (LLD 06.17 mục 18.2, 18.4). Dữ liệu đến từ tệp người
// dùng tải lên hay từ server TAXII, nên mọi trường đều có thể thiếu, sai kiểu hay cố ý phá:
// một đối tượng hỏng chỉ bị đếm, không làm hỏng cả lượt đọc.

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"
	"unicode"
)

// Mã lý do riêng của STIX (06.17 mục 18.2). Cùng các mã IPInternal, IPUnmatchable và
// HashEmptyFile ở value.go, đây là mọi mã mà Read đếm.
const (
	BadObject            = "BAD_OBJECT"             // Sai kiểu JSON, thiếu hay sai trường bắt buộc.
	Revoked              = "REVOKED"                // Nguồn đã thu hồi chỉ dấu.
	NotSTIX21            = "NOT_STIX_21"            // spec_version khác 2.1.
	PatternType          = "PATTERN_TYPE"           // Mẫu không phải ngôn ngữ STIX (Snort, YARA…).
	PatternTooLong       = "PATTERN_TOO_LONG"       // Mẫu vượt trần độ dài, số giá trị hay tầng ngoặc.
	PatternSyntax        = "PATTERN_SYNTAX"         // Mẫu sai cú pháp.
	PatternCondition     = "PATTERN_CONDITION"      // Mẫu có điều kiện đi kèm: một mình giá trị chưa đủ.
	ValueTypeUnsupported = "VALUE_TYPE_UNSUPPORTED" // Tên miền, URL, SHA-512… chưa nhận.
	ValueInvalid         = "VALUE_INVALID"          // Mã băm sai độ dài, IP sai, dải CIDR, sai họ IP.
)

// codeOrder là thứ tự của bảng ở mục 18.2: chỉ dấu trước, giá trị sau. Report.Skipped theo
// thứ tự này để hai lần đọc cùng một tệp cho cùng một kết quả.
var codeOrder = []string{
	BadObject, Revoked, NotSTIX21, PatternType, PatternTooLong, PatternSyntax, PatternCondition,
	ValueTypeUnsupported, ValueInvalid, IPInternal, IPUnmatchable, HashEmptyFile,
}

// Trần của một lượt đọc.
const (
	MaxExamples       = 100 // Số ví dụ bị bỏ nhiều nhất của Report.
	maxExamplePattern = 64  // Số ký tự của mẫu giữ lại trong một ví dụ.
	maxDescription    = 500 // Số ký tự nhiều nhất của mô tả, bằng CHECK của bảng ioc_entry.
	maxID             = 100 // Độ dài nhiều nhất của id đối tượng.
)

// Value là một giá trị đã chuẩn hoá đọc từ một mẫu.
type Value struct {
	Value string // Mã băm chữ thường hoặc IP dạng chuẩn.
	Kind  string // sha256, sha1, md5 hoặc ip.
}

// Indicator là một chỉ dấu được nhận.
type Indicator struct {
	Position    int       // Thứ tự của đối tượng trong danh sách đưa vào Read, từ 1.
	Modified    time.Time // Phiên bản của đối tượng (UTC); bên gọi suy hạn và so phiên bản từ nó.
	ValidUntil  time.Time // Hạn nguồn đặt (UTC); zero khi không có, bên gọi tự suy.
	Description string    // name, thiếu thì description; đã bỏ ký tự điều khiển, cắt 500 ký tự.
	Values      []Value   // Giá trị được nhận, theo thứ tự trong mẫu; rỗng khi mọi giá trị bị bỏ.
}

// Skip là một ví dụ bị bỏ, để người nhập biết đối tượng nào và vì sao.
type Skip struct {
	Position int    // Thứ tự của đối tượng, từ 1.
	Code     string // Mã lý do.
	Pattern  string // Mẫu của đối tượng, cắt 64 ký tự; rỗng khi không đọc được đối tượng.
}

// Count là số bị bỏ vì một lý do.
type Count struct {
	Code string // Mã lý do.
	N    int    // Số chỉ dấu (lý do của cả đối tượng) hay số giá trị (lý do của một giá trị).
}

// Report là tổng kết một lượt đọc.
type Report struct {
	Indicators int     // Số chỉ dấu được xét sau khi gom phiên bản, gồm cả chỉ dấu bị bỏ.
	Others     int     // Số đối tượng loại khác (identity, relationship…): không phải IoC.
	Skipped    []Count // Số bị bỏ theo từng lý do, theo thứ tự bảng 18.2; nil khi không bỏ gì.
	Examples   []Skip  // Tối đa MaxExamples ví dụ đầu, mỗi đối tượng mỗi lý do một ví dụ.
}

// rawObject là các trường Read cần của một đối tượng, chưa đọc kiểu. Giữ RawMessage để một
// trường sai kiểu chỉ làm hỏng đối tượng đó, và trường lạ bị bỏ qua mà không cấp bộ nhớ.
type rawObject struct {
	Type        json.RawMessage `json:"type"`
	ID          json.RawMessage `json:"id"`
	Modified    json.RawMessage `json:"modified"`
	Revoked     json.RawMessage `json:"revoked"`
	SpecVersion json.RawMessage `json:"spec_version"`
	PatternType json.RawMessage `json:"pattern_type"`
	Pattern     json.RawMessage `json:"pattern"`
	ValidUntil  json.RawMessage `json:"valid_until"`
	Name        json.RawMessage `json:"name"`
	Description json.RawMessage `json:"description"`
}

// objectClass là loại của một đối tượng sau lượt đọc đầu.
type objectClass uint8

const (
	classBad       objectClass = iota // Không đọc được: tính là một chỉ dấu hỏng.
	classOther                        // Đối tượng loại khác.
	classIndicator                    // Chỉ dấu có id, modified, revoked đọc được.
)

// head là phần của một đối tượng cần để gom phiên bản, trước khi xét mẫu.
type head struct {
	class    objectClass
	fields   rawObject // Các trường chưa đọc kiểu, cho lượt xét sau.
	id       string    // Khoá gom phiên bản.
	modified time.Time // Phiên bản.
	revoked  bool      // Cờ thu hồi của nguồn.
}

// Read đọc các đối tượng STIX: gom các phiên bản cùng id, xét từng chỉ dấu theo thứ tự ở mục
// 18.2 và gọi accept cho mỗi chỉ dấu được nhận, theo thứ tự trong objects.
//
// Tham số:
//   - objects: các đối tượng JSON, mỗi phần tử một đối tượng, đã đúng cú pháp JSON. Bên gọi
//     đã áp trần số đối tượng và độ lồng.
//   - accept:  nhận một chỉ dấu; trả false để dừng đọc (ví dụ đã quá trần giá trị), khi đó
//     Report chỉ tính tới đối tượng đang xét.
//
// Trả tổng kết. Read không trả lỗi: đối tượng hỏng được đếm trong Skipped.
func Read(objects []json.RawMessage, accept func(Indicator) bool) Report {
	heads := make([]head, len(objects))
	latest := map[string]int{} // id → vị trí của phiên bản được xét.
	for i, data := range objects {
		heads[i] = readHead(data)
		h := &heads[i]
		if h.class != classIndicator {
			continue
		}
		// Chỉ bản có modified lớn nhất được xét; cùng modified thì bản thu hồi thắng. Nếu không,
		// tệp mang cả bản mới đã thu hồi lẫn bản cũ sẽ nạp lại chính IoC đã thu hồi.
		j, seen := latest[h.id]
		if !seen || h.modified.After(heads[j].modified) || (h.modified.Equal(heads[j].modified) && h.revoked && !heads[j].revoked) {
			latest[h.id] = i
		}
	}

	var (
		report Report
		tally  = skipTally{counts: map[string]int{}}
	)
	for i := range heads {
		h := &heads[i]
		switch h.class {
		case classOther:
			report.Others++
			continue
		case classBad:
			report.Indicators++
			tally.skip(i+1, BadObject, "")
			continue
		}
		// Bản cũ hơn, bản thua vì bên kia đã thu hồi, và bản chép giống hệt: bỏ, không đếm. Cùng
		// phiên bản mà khác mẫu thì không biết bản nào đúng, nên xét cả hai: tệp viết tay chép khối
		// mà quên đổi id không được lặng lẽ mất chỉ dấu.
		if w := &heads[latest[h.id]]; w != h &&
			(!h.modified.Equal(w.modified) || h.revoked != w.revoked || bytes.Equal(h.fields.Pattern, w.fields.Pattern)) {
			continue
		}
		report.Indicators++
		if !readIndicator(i+1, h, &tally, accept) {
			break
		}
	}
	report.Skipped, report.Examples = tally.ordered(), tally.examples
	return report
}

// readHead đọc phần gom phiên bản của một đối tượng. data là JSON đúng cú pháp.
func readHead(data json.RawMessage) head {
	var h head
	// Phần tử không phải đối tượng JSON (số, chuỗi, mảng) làm Unmarshal lỗi: đối tượng hỏng.
	if err := json.Unmarshal(data, &h.fields); err != nil {
		return head{class: classBad}
	}
	kind, ok := stringField(h.fields.Type)
	if !ok || kind == "" {
		return head{class: classBad} // Kể cả phần tử null: không biết nó là gì.
	}
	if kind != "indicator" {
		return head{class: classOther}
	}
	id, ok := stringField(h.fields.ID)
	if !ok || !ValidID(id) {
		return head{class: classBad}
	}
	text, ok := stringField(h.fields.Modified)
	modified, parsed := parseTime(text)
	if !ok || !parsed {
		return head{class: classBad}
	}
	var revoked bool
	if len(h.fields.Revoked) > 0 && json.Unmarshal(h.fields.Revoked, &revoked) != nil {
		return head{class: classBad} // "revoked": "true" không được âm thầm thành chưa thu hồi.
	}
	h.class, h.id, h.modified, h.revoked = classIndicator, id, modified, revoked
	return h
}

// readIndicator xét phiên bản được chọn của một chỉ dấu theo thứ tự bước 2 đến 12 ở mục
// 18.2, gặp lý do đầu tiên thì dừng với đối tượng đó.
//
// Tham số:
//   - position: thứ tự của đối tượng, cho ví dụ bị bỏ.
//   - h:        phần đã đọc của đối tượng.
//   - tally:    nơi đếm lý do bỏ.
//   - accept:   nhận chỉ dấu được nhận.
//
// Trả false khi accept bảo dừng.
func readIndicator(position int, h *head, tally *skipTally, accept func(Indicator) bool) bool {
	pattern, patternOK := stringField(h.fields.Pattern)
	skip := func(code string) bool {
		tally.skip(position, code, pattern)
		return true // Bỏ một đối tượng không dừng lượt đọc.
	}
	// Thu hồi đứng trước mọi kiểm về mẫu: bản thu hồi thiếu pattern vẫn là thu hồi.
	if h.revoked {
		return skip(Revoked)
	}
	if version, ok := stringField(h.fields.SpecVersion); !ok || version != "2.1" {
		return skip(NotSTIX21)
	}
	if kind, ok := stringField(h.fields.PatternType); !ok || kind != "stix" {
		return skip(PatternType)
	}
	until, untilOK := stringField(h.fields.ValidUntil)
	name, nameOK := stringField(h.fields.Name)
	description, descriptionOK := stringField(h.fields.Description)
	if !patternOK || pattern == "" || !untilOK || !nameOK || !descriptionOK {
		return skip(BadObject)
	}
	indicator := Indicator{Position: position, Modified: h.modified}
	if until != "" {
		at, ok := parseTime(until)
		if !ok {
			return skip(BadObject)
		}
		indicator.ValidUntil = at
	}
	comparisons, code := parsePattern(pattern)
	if code != "" {
		return skip(code)
	}
	if strings.TrimSpace(name) == "" {
		name = description
	}
	indicator.Description = cleanText(name, maxDescription)
	for _, c := range comparisons {
		value, code := c.value()
		if code != "" {
			tally.skip(position, code, pattern) // Nhánh này bỏ, nhánh khác của mẫu vẫn nhận (Đ50).
			continue
		}
		indicator.Values = append(indicator.Values, value)
	}
	return accept(indicator)
}

// stringField đọc một trường chuỗi tuỳ chọn. Trả ("", true) khi trường vắng hay null, và
// false khi trường có kiểu khác chuỗi.
func stringField(raw json.RawMessage) (string, bool) {
	var s string
	if len(raw) == 0 {
		return "", true
	}
	err := json.Unmarshal(raw, &s) // null để nguyên chuỗi rỗng.
	return s, err == nil
}

// ValidID cho biết id dùng làm khoá gom được và lưu được: 1 đến 100 ký tự ASCII in được. Bản chép của nguồn TAXII dùng
// cùng luật cho id đọc ở ngoài gói này, vì PostgreSQL từ chối cả lượt ghi khi một id mang NUL.
func ValidID(id string) bool {
	if id == "" || len(id) > maxID {
		return false
	}
	return !strings.ContainsFunc(id, func(r rune) bool { return r < 0x20 || r > 0x7e })
}

// parseTime đọc một giờ RFC 3339. Trả false khi sai khuôn hoặc năm theo UTC ngoài 1970 tới
// 9999: PostgreSQL không lưu được năm 0, protobuf không mang được năm quá 9999.
func parseTime(text string) (time.Time, bool) {
	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return time.Time{}, false
	}
	at = at.UTC()
	return at, at.Year() >= 1970 && at.Year() <= 9999
}

// cleanText đổi ký tự điều khiển (gồm NUL mà PostgreSQL không lưu được, và xuống dòng) thành
// dấu cách, bỏ khoảng trắng hai đầu rồi cắt còn limit ký tự.
func cleanText(s string, limit int) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s))
	for i := range s { // i là byte đầu của từng ký tự, nên cắt không chẻ đôi ký tự.
		if limit == 0 {
			return s[:i]
		}
		limit--
	}
	return s
}

// skipTally đếm lý do bỏ và giữ vài ví dụ đầu.
type skipTally struct {
	counts   map[string]int // Mã lý do → số lần.
	examples []Skip         // Tối đa MaxExamples.
}

// skip đếm một lần bỏ vì code ở đối tượng position. pattern là mẫu của đối tượng, rỗng khi
// không đọc được.
func (t *skipTally) skip(position int, code, pattern string) {
	t.counts[code]++
	if len(t.examples) >= MaxExamples {
		return
	}
	// Một mẫu nối nhiều giá trị cùng bị bỏ một lý do chỉ cần một ví dụ.
	for i := len(t.examples) - 1; i >= 0 && t.examples[i].Position == position; i-- {
		if t.examples[i].Code == code {
			return
		}
	}
	t.examples = append(t.examples, Skip{Position: position, Code: code, Pattern: cleanText(pattern, maxExamplePattern)})
}

// ordered trả số đếm theo thứ tự bảng 18.2; nil khi không bỏ gì.
func (t *skipTally) ordered() []Count {
	var out []Count
	for _, code := range codeOrder {
		if n := t.counts[code]; n > 0 {
			out = append(out, Count{Code: code, N: n})
		}
	}
	return out
}
