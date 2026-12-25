package pipe

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// token là một đơn vị của câu truy vấn.
type token struct {
	kind tokenKind
	text string // Chữ của từ, chuỗi đã bỏ nháy, hoặc chính ký hiệu.
	pos  int    // Vị trí bắt đầu, tính bằng ký tự.
	size int    // Số ký tự token chiếm trong câu, gồm cả nháy. 0 ở token end.
}

// tokenKind là loại token.
type tokenKind uint8

const (
	end    tokenKind = iota // Hết câu.
	word                    // Từ không có nháy: tên trường, giá trị, AND, OR, NOT, IN.
	quoted                  // Chuỗi trong nháy kép.
	symbol                  // Phép so, ngoặc, dấu phẩy, dấu |.
)

// is cho biết token là đúng ký hiệu s.
func (t token) is(s string) bool { return t.kind == symbol && t.text == s }

// keyword cho biết token là từ khoá s. Chuỗi trong nháy không bao giờ là từ khoá.
func (t token) keyword(s string) bool { return t.kind == word && t.text == s }

// problem tạo một chỗ sai nằm đúng trên token t.
//
//   - code:    một trong các hằng Code…, cố định để bên gọi rẽ nhánh.
//   - message: câu giải thích tiếng Việt cho người viết luật.
func (t token) problem(code, message string) *Problem {
	return &Problem{Pos: t.pos, Len: t.size, Code: code, Message: message}
}

// symbols là các ký hiệu, dài trước để ">=" không bị đọc thành ">".
var symbols = []string{"!=", ">=", "<=", "=", ">", "<", "(", ")", ",", "|"}

// scan cắt câu thành token, luôn kết thúc bằng một token end. Trả nil và chỗ sai
// khi gặp ký tự không dùng được hoặc nháy chưa đóng.
func scan(input string) ([]token, *Problem) {
	for pos, i := 0, 0; i < len(input); pos++ {
		r, size := utf8.DecodeRuneInString(input[i:])
		// Kho chỉ có UTF-8 hợp lệ, và PostgreSQL không lưu được NUL.
		if r == 0 || (r == utf8.RuneError && size == 1) {
			return nil, &Problem{Pos: pos, Len: 1, Code: CodeCharacterInvalid, Message: "có ký tự không hợp lệ"}
		}
		i += size
	}
	var tokens []token
	runes := []rune(input)
	for i := 0; i < len(runes); {
		start := i
		switch r := runes[i]; {
		case unicode.IsSpace(r):
			i++
		case r == '"':
			var value strings.Builder
			for i++; ; i++ {
				if i == len(runes) {
					// Gạch từ dấu nháy mở tới hết câu: cả đoạn đó đang bị đọc là chuỗi.
					return nil, &Problem{Pos: start, Len: len(runes) - start, Code: CodeQuoteUnclosed, Message: `thiếu dấu nháy đóng`}
				}
				if runes[i] == '"' {
					if i+1 == len(runes) || runes[i+1] != '"' {
						break
					}
					i++ // Hai dấu nháy liền nhau là một dấu nháy trong chuỗi.
				}
				value.WriteRune(runes[i])
			}
			i++
			tokens = append(tokens, token{quoted, value.String(), start, i - start})
		case !inWord(r):
			text := "!" // Dấu ! đứng một mình không phải ký hiệu nào; phần đọc điều kiện sẽ báo.
			for _, s := range symbols {
				if strings.HasPrefix(string(runes[i:min(i+2, len(runes))]), s) {
					text = s
					break
				}
			}
			i += len(text) // Mọi ký hiệu là ASCII, một byte một ký tự.
			tokens = append(tokens, token{symbol, text, start, len(text)})
		default:
			for i < len(runes) && inWord(runes[i]) {
				i++
			}
			tokens = append(tokens, token{word, string(runes[start:i]), start, i - start})
		}
	}
	return append(tokens, token{end, "", len(runes), 0}), nil
}

// inWord cho biết ký tự nằm được trong một từ không có nháy.
func inWord(r rune) bool { return !unicode.IsSpace(r) && !strings.ContainsRune(`"()|,=<>!`, r) }

// parser đọc token từ trái sang phải.
type parser struct {
	tokens     []token
	next       int       // Token kế tiếp.
	depth      int       // Số tầng ngoặc và NOT đang mở.
	conditions int       // Số phép so đã đọc.
	problems   []Problem // Chỗ sai không cản việc đọc tiếp, như trường lạ.
	search     bool      // Câu của trang Sự kiện: "where count" tuỳ chọn, N lớn hơn (LLD 9.9 mục 4).
}

// Parse phân tích một câu truy vấn và kiểm mọi trường, phép và giá trị trong đó.
//
// Trả *Error khi câu sai. Đọc tới chỗ sai văn phạm thì dừng, vì phần sau không còn
// đoán được nghĩa; trường lạ và giá trị sai kiểu thì đọc tiếp để báo hết một lượt.
// Câu dài quá MaxRunes không được phân tích, để công phân tích có hạn.
func Parse(input string) (Query, error) { return parse(input, false) }

// ParseSearch phân tích câu của trang Sự kiện (LLD 9.9 mục 4): như Parse, nhưng
// "stats count by <trường>" được đứng một mình để đếm mọi nhóm, và N của "where count"
// tới 1.000.000.000. Lỗi như Parse.
func ParseSearch(input string) (Query, error) { return parse(input, true) }

// parse là thân chung của Parse và ParseSearch; search chọn ngữ pháp của trang Sự kiện.
func parse(input string, search bool) (Query, error) {
	if utf8.RuneCountInString(input) > MaxRunes {
		return Query{}, &Error{[]Problem{{Code: CodeTooLong, Message: "truy vấn dài quá 8.192 ký tự"}}}
	}
	tokens, bad := scan(input)
	if bad != nil {
		return Query{}, &Error{[]Problem{*bad}}
	}
	p := &parser{tokens: tokens, search: search}
	if t := p.peek(); t.kind == end {
		return Query{}, &Error{[]Problem{*t.problem(CodeQueryEmpty, "cần ít nhất một điều kiện")}}
	}
	where, bad := p.either()
	var count *countStage
	if bad == nil && p.peek().is("|") {
		count, bad = p.countStage(p.take())
	}
	if t := p.peek(); bad == nil && t.kind != end { // Ví dụ dấu ) không có dấu mở, hay lệnh thứ ba.
		bad = t.problem(CodeSyntaxInvalid, `không hiểu "`+t.text+`" ở đây`)
	}
	if bad != nil {
		p.problems = append(p.problems, *bad)
	}
	if len(p.problems) > 0 {
		return Query{}, &Error{p.problems}
	}
	return Query{where: where, count: count}, nil
}

// countStage đọc phần "stats count by <trường> | where count > N" của luật đếm, sau
// dấu | đầu tiên. Đây là phần duy nhất được đứng sau điều kiện (LLD 06.16 mục 3.3).
//
// Tham số bar là token của dấu | vừa đi qua, để báo đúng chỗ khi sau nó là lệnh
// khác.
//
// Trả chỗ sai khi văn phạm hỏng hoặc N nằm ngoài 1 tới trần (500 với luật, một tỷ với
// trang Sự kiện). Trường đếm lạ thì chỉ ghi vào p.problems rồi đọc tiếp, như trường lạ
// ở phần điều kiện.
func (p *parser) countStage(bar token) (*countStage, *Problem) {
	if t := p.take(); !t.keyword("stats") {
		return nil, bar.problem(CodeStatsInvalid, `sau dấu | chỉ nhận "stats count by <trường> | where count > N"`)
	}
	for _, want := range []string{"count", "by"} {
		if t := p.take(); !t.keyword(want) {
			return nil, t.problem(CodeStatsInvalid, `cần viết đúng "stats count by <trường>"`)
		}
	}
	name := p.take()
	if name.kind != word {
		return nil, name.problem(CodeStatsInvalid, `sau by cần tên một trường: "stats count by <trường>"`)
	}
	if _, ok := fields[name.text]; !ok {
		p.problems = append(p.problems, *name.problem(CodeFieldUnknown, `không có trường "`+name.text+`"`))
	}
	if p.search && p.peek().kind == end { // Trang Sự kiện đếm mọi nhóm.
		return &countStage{by: name.text, at: bar.pos}, nil
	}
	// Dấu phẩy rơi vào đây: chỉ đếm theo một trường.
	const after = `cần "| where count > N" ngay sau "stats count by <một trường>"`
	if t := p.take(); !t.is("|") {
		return nil, t.problem(CodeStatsInvalid, after)
	}
	for _, want := range []string{"where", "count"} {
		if t := p.take(); !t.keyword(want) {
			return nil, t.problem(CodeStatsInvalid, after)
		}
	}
	op := p.take()
	if !op.is(">") && !op.is(">=") {
		return nil, op.problem(CodeStatsInvalid, `chỉ nhận "where count > N" hoặc "where count >= N"`)
	}
	value := p.take()
	n, err := strconv.Atoi(value.text)
	highest := maxThreshold
	if p.search {
		highest = maxSearchThreshold
	}
	if value.kind != word || err != nil || n < 1 || n > highest {
		return nil, value.problem(CodeThresholdInvalid, "N trong where count phải là số nguyên từ 1 tới "+strconv.Itoa(highest))
	}
	if op.is(">=") {
		n-- // Phần còn lại chỉ biết một phép: số sự kiện lớn hơn moreThan.
	}
	return &countStage{by: name.text, moreThan: n, at: bar.pos}, nil
}

// peek trả token kế tiếp mà không đi qua nó. Token end không bao giờ bị đi qua.
func (p *parser) peek() token { return p.tokens[p.next] }

// take trả token kế tiếp và đi qua nó.
func (p *parser) take() token {
	t := p.peek()
	if t.kind != end {
		p.next++
	}
	return t
}

// either đọc các vế nối bằng OR. Như mọi hàm đọc bên dưới, trả chỗ sai khi văn phạm
// hỏng; khi đó node không dùng được.
func (p *parser) either() (node, *Problem) {
	part, bad := p.both()
	if bad != nil {
		return nil, bad
	}
	parts := []node{part}
	for p.peek().keyword("OR") {
		p.take()
		if part, bad = p.both(); bad != nil {
			return nil, bad
		}
		parts = append(parts, part)
	}
	return join(" OR ", parts), nil
}

// both đọc các điều kiện nối bằng AND, hoặc đứng cạnh nhau.
func (p *parser) both() (node, *Problem) {
	part, bad := p.single()
	if bad != nil {
		return nil, bad
	}
	parts := []node{part}
	for {
		switch t := p.peek(); {
		case t.keyword("AND"):
			p.take()
		case t.kind == end, t.keyword("OR"), t.kind == symbol && !t.is("("):
			return join(" AND ", parts), nil
		}
		if part, bad = p.single(); bad != nil {
			return nil, bad
		}
		parts = append(parts, part)
	}
}

// join nối các phần bằng một phép. Chỉ một phần thì trả chính nó.
func join(word string, parts []node) node {
	if len(parts) == 1 {
		return parts[0]
	}
	return junction{word, parts}
}

// single đọc một điều kiện, có thể có NOT đứng trước hoặc nằm trong ngoặc.
func (p *parser) single() (node, *Problem) {
	t := p.peek()
	if !t.keyword("NOT") && !t.is("(") {
		return p.condition()
	}
	if p.depth++; p.depth > maxDepth {
		return nil, t.problem(CodeTooComplex, "ngoặc và NOT lồng nhau quá nhiều tầng")
	}
	defer func() { p.depth-- }()
	p.take()
	if t.keyword("NOT") {
		part, bad := p.single()
		return negation{part}, bad
	}
	inside, bad := p.either()
	if bad != nil {
		return nil, bad
	}
	if closing := p.take(); !closing.is(")") {
		return nil, closing.problem(CodeSyntaxInvalid, "thiếu dấu ) đóng ngoặc")
	}
	return inside, nil
}

// condition đọc "trường phép giá-trị" hoặc "trường IN (…)".
func (p *parser) condition() (node, *Problem) {
	name := p.take()
	if name.kind != word {
		return nil, name.problem(CodeSyntaxInvalid, "cần một tên trường, ví dụ process.name")
	}
	op := p.take()
	switch {
	case op.keyword("IN"):
		return p.list(name)
	case op.kind == symbol && strings.ContainsAny(op.text, "=<>"):
		return p.compare(name, op, p.take())
	}
	if upper := strings.ToUpper(name.text); upper == "AND" || upper == "OR" || upper == "NOT" {
		return nil, name.problem(CodeKeywordCase, "từ nối phải viết hoa: "+upper)
	}
	return nil, name.problem(CodeSyntaxInvalid, `"`+name.text+`" cần đi với tên trường và phép so, ví dụ process.cmd_line="*`+strings.Trim(name.text, "*")+`*"`)
}

// list đọc phần "(giá-trị, …)" của phép IN. name là tên trường đứng trước IN.
func (p *parser) list(name token) (node, *Problem) {
	if t := p.take(); !t.is("(") {
		return nil, t.problem(CodeSyntaxInvalid, "sau IN cần dấu ( và danh sách giá trị")
	}
	equal := token{symbol, "=", name.pos, name.size} // Phép "=" ngầm của IN; lỗi của phép này chỉ vào tên trường.
	var parts []node
	for {
		part, bad := p.compare(name, equal, p.take())
		if bad != nil {
			return nil, bad
		}
		parts = append(parts, part)
		switch t := p.take(); {
		case t.is(")"):
			return join(" OR ", parts), nil
		case !t.is(","):
			return nil, t.problem(CodeSyntaxInvalid, "giữa các giá trị cần dấu phẩy, cuối danh sách cần dấu )")
		}
	}
}

// compare kiểm một phép so. Trường lạ hoặc giá trị sai kiểu được ghi vào problems
// và việc đọc đi tiếp; câu có problems thì không bao giờ được chạy.
func (p *parser) compare(name, op, value token) (node, *Problem) {
	if value.kind != word && value.kind != quoted {
		return nil, value.problem(CodeValueMissing, "thiếu giá trị để so")
	}
	if p.conditions++; p.conditions > maxConditions {
		return nil, name.problem(CodeTooComplex, "một truy vấn có tối đa 64 điều kiện, mỗi giá trị trong IN tính là một")
	}
	f, ok := fields[name.text]
	if !ok {
		if n := len(p.problems); n == 0 || p.problems[n-1].Pos != name.pos { // IN có nhiều giá trị nhưng tên trường chỉ sai một chỗ.
			p.problems = append(p.problems, *name.problem(CodeFieldUnknown, `không có trường "`+name.text+`"`))
		}
		return comparison{}, nil
	}
	if value.text == "" {
		p.problems = append(p.problems, *value.problem(CodeValueMissing, `giá trị rỗng không khớp sự kiện nào; muốn tìm sự kiện không có trường này thì viết NOT `+name.text+`="*"`))
		return comparison{}, nil
	}
	c, badOp, err := f.compare(op.text, value.text)
	if err != nil {
		wrong, code := value, CodeValueInvalid // Chỗ gạch chân và mã lỗi: giá trị sai kiểu…
		if badOp {
			wrong, code = op, CodeOperatorInvalid // …hoặc phép so không dùng được cho trường này.
		}
		p.problems = append(p.problems, *wrong.problem(code, err.Error()))
	}
	return c, nil
}
