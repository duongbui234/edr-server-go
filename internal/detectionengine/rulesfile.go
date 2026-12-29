package detectionengine

// Đọc và kiểm tệp rules.json của một gói luật (06.16 mục 18). Chữ ký số của gói đã được Update Service kiểm, nhưng tệp
// vẫn có thể sai: bên phát hành ghi nhầm, hoặc viết cho một bản server mới hơn. Một luật sai thì từ chối cả gói, và mọi
// luật vẫn được kiểm hết để bên phát hành sửa một lần: mỗi lần sửa là một số phiên bản mới.
//
// Không dùng json.Unmarshal vào struct cho mỗi luật, vì ba chỗ nó bỏ qua lặng lẽ: "Query" được coi là "query", trường
// viết hai lần lấy giá trị sau cùng, và null thành giá trị rỗng, ví dụ "severity_id": null thành "lấy mức độ từ sự kiện".

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/pipe"
)

// rulesFormat là khuôn rules.json mà bản server này đọc được. Khuôn đổi thì bên phát hành tăng số, và server cũ từ chối
// cả gói thay vì đoán.
const rulesFormat = "1"

// ruleNamespace là namespace của UUIDv5 sinh rule_id. Không bao giờ đổi: đổi là mọi luật của gói thành luật khác, và
// cảnh báo cũ không mở được luật của nó nữa.
var ruleNamespace = uuid.MustParse("5b0f7c1e-6d0a-4c0e-9f57-3d6f1a2b8c44")

// packageRuleID trả rule_id của luật mang mã key trong gói name. Cùng cặp luôn cho cùng ID, kể cả sau khi khôi phục
// database hay gỡ rồi nhập lại gói. Tên gói không chứa "/" nên hai cặp khác nhau không ra cùng một chuỗi.
func packageRuleID(name, key string) uuid.UUID {
	return uuid.NewSHA1(ruleNamespace, []byte(name+"/"+key))
}

// Mã lỗi của tệp và của khuôn một luật. Bốn mã đầu là lỗi của cả tệp: chỉ trả đúng một dòng. Các mã khác đi cùng mã của
// checkContent (content.go) và của gói pipe.
const (
	problemFile       = "RULES_FILE_INVALID"       // Không phải UTF-8 hay JSON, hoặc sai trường ở ngoài cùng.
	problemFormat     = "RULES_FORMAT_UNSUPPORTED" // format khác rulesFormat: gói viết cho bản server khác.
	problemEmpty      = "RULES_EMPTY"              // Không có luật nào.
	problemTooMany    = "RULES_TOO_MANY"           // Quá MaxPackageRules luật.
	problemKey        = "KEY_INVALID"              // Thiếu key hoặc sai khuôn, nên chỉ gọi luật được bằng số thứ tự.
	problemKeyTwice   = "KEY_DUPLICATE"            // key đã có ở một luật đứng trước.
	problemUnknown    = "FIELD_UNKNOWN"            // Trường mà bản server này không biết.
	problemFieldTwice = "FIELD_DUPLICATE"          // Một trường viết hai lần: không biết bên phát hành muốn giá trị nào.
	problemFieldType  = "FIELD_TYPE"               // Sai kiểu, null, số âm, số lẻ, số quá 32 bit.
)

// maxFieldName là số ký tự của một tên trường lạ được chép vào detail. Tên trong tệp có thể dài hàng triệu ký tự.
const maxFieldName = 40

// rulesFile là kết quả đọc một tệp rules.json.
type rulesFile struct {
	rules    []ledger.PackageRule    // Mọi luật, theo thứ tự trong tệp. Chỉ dùng được khi bad là 0.
	count    int                     // Số luật trong tệp; 0 khi tệp không đọc được.
	problems []ledger.PackageProblem // Các chỗ sai, đã cắt theo trần của hợp đồng.
	bad      int                     // Số luật sai, kể cả luật không còn chỗ trong problems.
	bytes    int                     // Cỡ của problems dạng JSON, để cắt ở MaxPackageProblemBytes.
	full     bool                    // problems đã chạm trần nên không thêm nữa.
}

// readRulesFile đọc và kiểm trọn một tệp.
//
// Tham số:
//   - name: tên gói, để tính rule_id. Đã kiểm khuôn.
//   - data: nguyên tệp, bên gọi đã giới hạn ở MaxRulesFile. Hàm không giữ lại data.
//
// Không trả lỗi: mọi chỗ sai nằm trong problems, và gói dùng được khi bad là 0.
func readRulesFile(name string, data []byte) rulesFile {
	body, problem := readEnvelope(data)
	if problem != nil {
		return rulesFile{problems: []ledger.PackageProblem{*problem}, bad: 1}
	}
	var out rulesFile
	seen := map[string]bool{} // Mã luật đã gặp.
	// body là một mảng JSON đã qua phép kiểm cú pháp, nên các lời gọi dưới đây không lỗi được; vẫn kiểm để một sai sót
	// ở readEnvelope thành gói bị từ chối thay vì gói thiếu luật.
	dec := json.NewDecoder(bytes.NewReader(body))
	if _, err := dec.Token(); err != nil {
		return wholeFile(problemFile, "rules")
	}
	for dec.More() {
		// Dừng ngay ở luật thứ 2.001: đọc cả mảng thì tệp 20 MiB toàn {} thành hàng triệu luật trong bộ nhớ.
		if out.count == contract.MaxPackageRules {
			return wholeFile(problemTooMany, fmt.Sprintf("tối đa %d luật", contract.MaxPackageRules))
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return wholeFile(problemFile, "rules")
		}
		out.count++
		rule := readRule(raw, out.count)
		if rule.key != "" && seen[rule.key] {
			rule.add(problemKeyTwice, rule.label) // Hai luật cùng mã, nên phải nói đây là luật thứ mấy.
		}
		seen[rule.key] = true
		if len(rule.problems) > 0 {
			out.bad++
			out.report(rule.problems)
			continue
		}
		// ID: tính từ tên gói và mã luật, không lấy từ tệp, để hai gói không giành nhau một luật.
		out.rules = append(out.rules, ledger.PackageRule{ID: packageRuleID(name, rule.key), Key: rule.key, Name: rule.name, Content: rule.content})
	}
	if out.count == 0 {
		return wholeFile(problemEmpty, "")
	}
	return out
}

// wholeFile là kết quả khi lỗi thuộc về cả tệp: đúng một dòng, và không đếm luật nào.
func wholeFile(code, detail string) rulesFile {
	return rulesFile{problems: []ledger.PackageProblem{{Code: code, Detail: detail}}, bad: 1}
}

// report thêm các chỗ sai của một luật vào danh sách tới khi chạm một trong hai trần: số dòng và số byte.
func (f *rulesFile) report(problems []ledger.PackageProblem) {
	for _, p := range problems {
		if f.full {
			return
		}
		p.Detail = cleanDetail(p.Detail)
		// Struct chỉ có chuỗi nên Marshal không lỗi. Đếm dạng JSON vì cột problems và phản hồi REST đều là JSON.
		line, _ := json.Marshal(p)
		if len(f.problems) == contract.MaxPackageProblems || f.bytes+len(line) > contract.MaxPackageProblemBytes {
			f.full = true
			return
		}
		f.problems, f.bytes = append(f.problems, p), f.bytes+len(line)
	}
}

// cleanDetail thay ký tự điều khiển bằng "?" rồi cắt ở MaxProblemDetail ký tự. detail có thể nhắc tên trường lạ trong
// tệp, và PostgreSQL không lưu được ký tự NUL.
func cleanDetail(detail string) string {
	detail = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}
		return r
	}, detail)
	if runes := []rune(detail); len(runes) > contract.MaxProblemDetail {
		return string(runes[:contract.MaxProblemDetail])
	}
	return detail
}

// span nhận nguyên văn một giá trị JSON mà không chép nó: Decoder đưa vào đây một đoạn của bộ đệm của chính nó. Chỉ
// giữ độ dài, vì đoạn đó bị ghi đè ở lần đọc sau.
type span int

// UnmarshalJSON ghi lại độ dài của giá trị vừa đọc. Decoder đã kiểm cú pháp trước khi gọi. Không bao giờ trả lỗi.
func (s *span) UnmarshalJSON(raw []byte) error {
	*s = span(len(raw))
	return nil
}

// readEnvelope kiểm cú pháp của cả tệp và phần ngoài cùng: đúng một đối tượng có format và rules, không gì khác.
//
// Trả đoạn của data chứa mảng rules, hoặc chỗ sai của cả tệp. format được xét trước các trường lạ: khuôn mới có thể
// thêm trường, và câu "gói cần bản server khác" có ích hơn câu "tệp hỏng".
func readEnvelope(data []byte) ([]byte, *ledger.PackageProblem) {
	invalid := func(detail string) ([]byte, *ledger.PackageProblem) {
		return nil, &ledger.PackageProblem{Code: problemFile, Detail: cleanDetail(detail)}
	}
	if !utf8.Valid(data) { // Bộ đọc JSON của Go lặng lẽ thay byte hỏng bằng ký tự khác.
		return invalid("tệp không phải UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return invalid("tệp không phải một đối tượng JSON")
	}
	fields := map[string][]byte{} // Đoạn của data chứa giá trị của format và rules, không giữ trường lạ.
	wrong := ""                   // Trường lạ hoặc trùng đầu tiên, trong nháy.
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return invalid(syntaxDetail(err))
		}
		name, _ := token.(string) // Vị trí tên trường luôn là chuỗi, không thì Token đã trả lỗi.
		var length span
		if err := dec.Decode(&length); err != nil {
			return invalid(syntaxDetail(err))
		}
		_, twice := fields[name]
		if twice || name != "format" && name != "rules" {
			if wrong == "" {
				wrong = quoteName(name)
			}
			continue
		}
		end := dec.InputOffset() // Ngay sau byte cuối của giá trị vừa đọc.
		fields[name] = data[end-int64(length) : end]
	}
	if _, err := dec.Token(); err != nil { // Dấu } đóng.
		return invalid(syntaxDetail(err))
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return invalid("có chữ thừa sau dấu } cuối cùng")
	}
	format, ok := fields["format"]
	switch {
	case !ok || !isDigits(format): // Thiếu, hoặc không phải số nguyên không âm.
		return invalid("format")
	case string(format) != rulesFormat:
		return nil, &ledger.PackageProblem{Code: problemFormat, Detail: cleanDetail("format " + string(format))}
	case wrong != "":
		return invalid(wrong)
	}
	rules, ok := fields["rules"]
	if !ok || rules[0] != '[' {
		return invalid("rules")
	}
	return rules, nil
}

// syntaxDetail đổi lỗi của bộ đọc JSON thành chi tiết cho người phát hành: sai ở byte thứ mấy, khi biết.
func syntaxDetail(err error) string {
	if syntax, ok := errors.AsType[*json.SyntaxError](err); ok {
		return fmt.Sprintf("JSON sai ở byte %d", syntax.Offset)
	}
	return "JSON bị cắt cụt"
}

// isDigits cho biết raw là một số nguyên không âm viết bằng chữ số thường: không dấu, không phần lẻ, không số mũ.
func isDigits(raw []byte) bool {
	return len(raw) > 0 && !slices.ContainsFunc(raw, func(b byte) bool { return b < '0' || b > '9' })
}

// ruleReader gom kết quả đọc một luật.
type ruleReader struct {
	key      string                  // Mã luật; rỗng khi thiếu hoặc sai khuôn.
	label    string                  // "luật thứ N", để gọi luật chưa có mã.
	name     string                  // Tên đã chuẩn hoá.
	content  ledger.RuleContent      // Nội dung đã chuẩn hoá.
	problems []ledger.PackageProblem // Mọi chỗ sai của luật này.
}

// add ghi một chỗ sai của luật. Luật chưa có mã thì detail nói nó là luật thứ mấy.
//
// Danh sách trả ra chỉ có MaxPackageProblems dòng cho cả gói, nên một luật có hàng triệu trường lạ cũng dừng ở đó.
func (r *ruleReader) add(code, detail string) {
	if len(r.problems) == contract.MaxPackageProblems {
		return
	}
	if r.key == "" {
		detail = r.label + ", " + detail
	}
	r.problems = append(r.problems, ledger.PackageProblem{RuleKey: r.key, Code: code, Detail: detail})
}

// ruleField là một trường nội dung của luật.
type ruleField struct {
	name string                                      // Tên trong tệp, so đúng hoa thường.
	read func(in *dev1.RuleContent, raw []byte) bool // Đọc giá trị raw vào message mà checkContent kiểm; false: sai kiểu.
}

// ruleFields là mười hai trường nội dung của một luật, cùng tên và cùng ý nghĩa với thân REST tạo luật. Thứ tự này cũng
// là thứ tự báo trường thiếu.
var ruleFields = []ruleField{
	{"name", func(in *dev1.RuleContent, raw []byte) bool { return readString(raw, &in.Name) }},
	{"description", func(in *dev1.RuleContent, raw []byte) bool { return readString(raw, &in.Description) }},
	{"query", func(in *dev1.RuleContent, raw []byte) bool { return readString(raw, &in.Query) }},
	{"every_seconds", func(in *dev1.RuleContent, raw []byte) bool { return readUint(raw, &in.EverySeconds) }},
	{"window_seconds", func(in *dev1.RuleContent, raw []byte) bool { return readUint(raw, &in.WindowSeconds) }},
	{"alert_per_event", func(in *dev1.RuleContent, raw []byte) bool { return readBool(raw, &in.AlertPerEvent) }},
	{"entity_fields", func(in *dev1.RuleContent, raw []byte) bool { return readStrings(raw, &in.EntityFields) }},
	{"group_seconds", func(in *dev1.RuleContent, raw []byte) bool { return readUint(raw, &in.GroupSeconds) }},
	{"cooldown_seconds", func(in *dev1.RuleContent, raw []byte) bool { return readUint(raw, &in.CooldownSeconds) }},
	{"severity_id", func(in *dev1.RuleContent, raw []byte) bool { return readUint(raw, &in.SeverityId) }},
	{"risk_score", func(in *dev1.RuleContent, raw []byte) bool { return readUint(raw, &in.RiskScore) }},
	{"attack", func(in *dev1.RuleContent, raw []byte) bool { return readStrings(raw, &in.Attack) }},
}

// readRule đọc và kiểm một phần tử của mảng rules.
//
// Tham số:
//   - raw:   nguyên văn phần tử, đã đúng cú pháp JSON.
//   - index: số thứ tự từ 1, để gọi luật chưa có mã.
//
// Trả mã, nội dung đã chuẩn hoá và mọi chỗ sai. Trường đã sai khuôn thì không báo thêm lỗi nội dung của chính nó.
func readRule(raw []byte, index int) ruleReader {
	out := ruleReader{label: fmt.Sprintf("luật thứ %d", index)}
	values, names := readFields(raw)
	var key string
	if value, ok := values["key"]; ok && readString(value, &key) && packagecontract.ValidPackageName(key) {
		out.key = key // Mã luật cùng khuôn với tên gói.
	} else {
		out.problems = append(out.problems, ledger.PackageProblem{Code: problemKey, Detail: out.label})
	}
	if values == nil { // Phần tử không phải đối tượng: không có trường nào để nói tiếp.
		return out
	}
	broken := map[string]bool{} // Trường đã báo sai khuôn.
	times := map[string]int{}   // Số lần mỗi tên đã gặp.
	for _, name := range names {
		times[name]++
		known := name == "key" || slices.ContainsFunc(ruleFields, func(f ruleField) bool { return f.name == name })
		switch {
		case times[name] == 1 && !known:
			out.add(problemUnknown, quoteName(name))
		case times[name] == 2: // Viết ba lần thì cũng chỉ báo một lần.
			out.add(problemFieldTwice, quoteName(name))
			broken[name] = true
		}
	}
	in := &dev1.RuleContent{}
	for _, field := range ruleFields {
		value, ok := values[field.name]
		switch {
		case !ok:
			// Không điền thay: luật sẽ chạy khác ý bên phát hành mà không ai biết.
			out.add(fieldRequired, field.name)
			broken[field.name] = true
		case !field.read(in, value) && !broken[field.name]:
			out.add(problemFieldType, field.name)
			broken[field.name] = true
		}
	}
	checked := checkContent(in)
	for _, v := range checked.violations {
		if !broken[v.GetField()] {
			out.add(v.GetReason(), v.GetField())
		}
	}
	if !broken["query"] {
		for _, detail := range queryDetails(in.GetQuery()) {
			out.add(detail.Code, fmt.Sprintf("query, ký tự %d: %s", detail.Pos+1, detail.Message))
		}
	}
	out.name, out.content = checked.name, checked.content
	return out
}

// queryDetails trả các chỗ sai của câu truy vấn theo vị trí ký tự. checkContent chỉ giữ vị trí tính bằng byte, còn
// người đọc danh sách đếm bằng ký tự.
func queryDetails(query string) []pipe.Problem {
	_, err := pipe.Parse(query)
	if bad, ok := errors.AsType[*pipe.Error](err); ok {
		return bad.Problems
	}
	return nil
}

// quoteName viết tên trường đọc từ tệp để đưa vào detail: cắt ngắn, và trong nháy để thấy được khoảng trắng.
func quoteName(name string) string {
	if runes := []rune(name); len(runes) > maxFieldName {
		name = string(runes[:maxFieldName]) + "…"
	}
	return `"` + name + `"`
}

// readFields tách một đối tượng JSON thành từng cặp tên và giá trị.
//
// Trả giá trị nguyên văn của lần viết đầu theo tên, và mọi tên theo thứ tự gặp, tên viết hai lần thì có mặt hai lần.
// values là nil khi raw không phải một đối tượng.
func readFields(raw []byte) (values map[string]json.RawMessage, names []string) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return nil, nil
	}
	values = map[string]json.RawMessage{}
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return nil, nil // Không xảy ra: cú pháp đã được kiểm khi đọc cả phần tử.
		}
		name, _ := token.(string)
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, nil // Như trên.
		}
		if _, seen := values[name]; !seen {
			values[name] = value
		}
		names = append(names, name)
	}
	return values, names
}

// readString đọc một chuỗi JSON vào out. Trả false khi raw là kiểu khác, kể cả null.
func readString(raw []byte, out *string) bool {
	return raw[0] == '"' && json.Unmarshal(raw, out) == nil
}

// readBool đọc true hoặc false vào out. Trả false khi raw là kiểu khác, kể cả null.
func readBool(raw []byte, out *bool) bool {
	*out = string(raw) == "true"
	return *out || string(raw) == "false"
}

// readUint đọc một số nguyên từ 0 tới trần 32 bit vào out. Trả false với số âm, số lẻ, số viết kiểu 1e3, số quá lớn và
// mọi kiểu khác.
func readUint(raw []byte, out *uint32) bool {
	number, err := strconv.ParseUint(string(raw), 10, 32)
	if !isDigits(raw) || err != nil {
		return false
	}
	*out = uint32(number)
	return true
}

// readStrings đọc một mảng chuỗi vào out. Trả false khi raw không phải mảng, hoặc một phần tử không phải chuỗi, kể cả
// null: json.Unmarshal đổi phần tử null thành chuỗi rỗng.
func readStrings(raw []byte, out *[]string) bool {
	var items []json.RawMessage
	if raw[0] != '[' || json.Unmarshal(raw, &items) != nil {
		return false
	}
	values := make([]string, len(items))
	for i, item := range items {
		if !readString(item, &values[i]) {
			return false
		}
	}
	*out = values
	return true
}
