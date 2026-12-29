package iocread

// Phân tích chuỗi pattern của một chỉ dấu (LLD 06.17 mục 18.3, Đ50). Chỉ nhận mẫu mà mỗi giá
// trị tự nó đã là dấu hiệu:
//
//	mẫu      = quan-sát { "OR" quan-sát }
//	quan-sát = "[" so-sánh "]" | "(" mẫu ")"
//	so-sánh  = mục { "OR" mục }
//	mục      = đường-dẫn "=" giá-trị
//	         | đường-dẫn "IN" "(" giá-trị { "," giá-trị } ")"
//	         | "(" so-sánh ")"
//	         | khuôn-MISP (xem foldMISPAddresses)
//
// "Và" nghĩa là một mình một nhánh chưa đủ, nên nhập nó sẽ báo nhầm (nhu cầu 51); ngoại lệ duy
// nhất là khuôn hai vế mà MISP dùng để ghi một IP. Đây là dữ
// liệu từ ngoài: mọi trần kiểm trong lúc tách ký hiệu, trước khi phân tích đệ quy, nên độ sâu
// đệ quy và bộ nhớ có trần bất kể mẫu dựng thế nào.

import (
	"net/netip"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Trần của một mẫu (bước 6 ở mục 18.2).
const (
	maxPatternBytes  = 65536 // Độ dài của chuỗi pattern, theo byte.
	maxPatternValues = 1000  // Số giá trị chuỗi của một mẫu.
	maxPatternDepth  = 16    // Số tầng ngoặc lồng nhau, tính cả [ và (.
)

// tokenKind là loại của một ký hiệu.
type tokenKind uint8

const (
	tokenWord   tokenKind = iota // Tên, từ khoá, số.
	tokenString                  // Chuỗi trong nháy đơn, đã bỏ nháy và dấu thoát.
	tokenPunct                   // Dấu: ngoặc, chấm, phẩy, hai chấm, phép so.
)

// token là một ký hiệu của mẫu.
type token struct {
	kind tokenKind
	text string
}

// comparison là một phép so "đường-dẫn = giá-trị"; mỗi phần tử của IN là một phép so.
type comparison struct {
	objectType string   // Phần trước dấu hai chấm, ví dụ file.
	keys       []string // Các bậc của đường dẫn, ví dụ hashes rồi SHA-256.
	indexed    bool     // Đường dẫn có chỉ số mảng ([0], [*]): không thuộc loại được nhận.
	literal    string   // Nội dung chuỗi; rỗng khi giá trị không phải chuỗi.
	isString   bool     // false: số, true/false, h'…', b'…', t'…'.
}

// parsePattern tách mẫu thành các phép so.
//
// Trả code khác rỗng (PatternTooLong, PatternSyntax hoặc PatternCondition) khi phải bỏ cả
// mẫu, theo đúng thứ tự bước 6 đến 9 ở mục 18.2: mẫu đúng cú pháp nhưng có điều kiện không bị
// báo là "sai cú pháp".
func parsePattern(pattern string) ([]comparison, string) {
	if len(pattern) > maxPatternBytes {
		return nil, PatternTooLong
	}
	tokens, code := lexPattern(pattern)
	if code != "" {
		return nil, code
	}
	tokens = foldMISPAddresses(tokens) // Trước hasCondition, vì khuôn MISP có chữ AND.
	if hasCondition(tokens) {
		return nil, PatternCondition
	}
	p := patternParser{tokens: tokens}
	if !p.pattern() || p.at != len(p.tokens) { // Còn ký hiệu thừa sau mẫu cũng là sai cú pháp.
		return nil, PatternSyntax
	}
	return p.found, ""
}

// lexPattern tách pattern thành ký hiệu, kiểm luôn trần tầng ngoặc và số giá trị.
func lexPattern(pattern string) ([]token, string) {
	var (
		out    []token
		depth  int // Tầng ngoặc đang mở.
		values int // Số chuỗi là giá trị (không tính tên khoá như hashes.'SHA-256').
	)
	for i := 0; i < len(pattern); {
		r, size := utf8.DecodeRuneInString(pattern[i:])
		switch {
		case unicode.IsSpace(r):
			i += size
		case strings.HasPrefix(pattern[i:], "//"): // Chú thích tới hết dòng, ngữ pháp mẫu STIX cho phép.
			if end := strings.IndexAny(pattern[i:], "\r\n"); end >= 0 {
				i += end
			} else {
				i = len(pattern)
			}
		case strings.HasPrefix(pattern[i:], "/*"): // Chú thích khối; không đóng là sai cú pháp.
			end := strings.Index(pattern[i+2:], "*/")
			if end < 0 {
				return nil, PatternSyntax
			}
			i += 2 + end + 2 // Qua cả hai dấu mở và đóng.
		case r == '\'':
			text, next, ok := lexString(pattern, i+1)
			if !ok {
				return nil, PatternSyntax
			}
			if len(out) == 0 || out[len(out)-1] != (token{tokenPunct, "."}) {
				if values++; values > maxPatternValues {
					return nil, PatternTooLong
				}
			}
			out = append(out, token{tokenString, text})
			i = next
		case isWordByte(pattern[i]):
			end := i + 1
			for end < len(pattern) && isWordByte(pattern[end]) {
				end++
			}
			out = append(out, token{tokenWord, pattern[i:end]})
			i = end
		default:
			op := punctAt(pattern[i:])
			if op == "" {
				return nil, PatternSyntax // Ký hiệu không đọc được.
			}
			switch op {
			case "[", "(":
				if depth++; depth > maxPatternDepth {
					return nil, PatternTooLong
				}
			case "]", ")":
				depth--
			}
			out = append(out, token{tokenPunct, op})
			i += len(op)
		}
	}
	return out, ""
}

// lexString đọc phần còn lại của một chuỗi từ byte start (ngay sau nháy mở). STIX chỉ có hai
// dấu thoát là \' và \\. Trả nội dung, vị trí ngay sau nháy đóng, và false khi chuỗi không đóng
// hay có dấu thoát lạ.
func lexString(pattern string, start int) (string, int, bool) {
	var text strings.Builder
	for i := start; i < len(pattern); i++ {
		switch c := pattern[i]; c {
		case '\'':
			return text.String(), i + 1, true
		case '\\':
			i++
			if i == len(pattern) || (pattern[i] != '\'' && pattern[i] != '\\') {
				return "", 0, false
			}
			text.WriteByte(pattern[i])
		default:
			text.WriteByte(c) // Byte của ký tự nhiều byte cũng chép nguyên.
		}
	}
	return "", 0, false
}

// isWordByte cho biết c thuộc một tên hay một số. Dấu - có trong ipv4-addr, + trong số.
func isWordByte(c byte) bool {
	return c == '_' || c == '-' || c == '+' || ('0' <= c && c <= '9') || ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z')
}

// punctAt trả dấu đứng đầu s, rỗng khi s không bắt đầu bằng dấu nào. Dấu hai ký tự xét trước,
// để != không thành ! rồi =.
func punctAt(s string) string {
	if len(s) >= 2 {
		switch s[:2] {
		case "!=", "<=", ">=":
			return s[:2]
		}
	}
	switch s[0] {
	case '[', ']', '(', ')', '.', ',', ':', '=', '*', '<', '>':
		return s[:1]
	}
	return ""
}

// mispTokens là số ký hiệu của khuôn hai vế: bảy của vế type, chữ AND, bảy của vế value.
const mispTokens = 15

// foldMISPAddresses đổi khuôn mà misp-stix xuất cho một thuộc tính ip-dst (hay ip-src, với
// src_ref) thành một phép so IP thường (06.17 mục 18.3):
//
//	network-traffic:dst_ref.type = 'ipv4-addr' AND network-traffic:dst_ref.value = '203.0.113.9'
//	ipv4-addr:value = '203.0.113.9'
//
// Vế type chỉ nói địa chỉ thuộc họ nào, không thu hẹp dấu hiệu như một cổng, nên chữ AND này
// không phải điều kiện đi kèm. Chỉ cặp này bị đổi; mọi chữ AND khác vẫn còn nguyên, nên khuôn
// MISP kèm cổng, kèm đầu kia của kết nối hay kèm điều kiện nào khác vẫn bị hasCondition bỏ cả
// mẫu. AND buộc chặt hơn OR, nên gộp cặp không làm đổi nghĩa của phần còn lại.
//
// tokens là ký hiệu của lexPattern. Trả dãy ký hiệu mới, không dài hơn dãy cũ.
func foldMISPAddresses(tokens []token) []token {
	out := make([]token, 0, len(tokens))
	for i := 0; i < len(tokens); {
		family, ok := mispAddressAt(tokens[i:])
		if !ok {
			out = append(out, tokens[i])
			i++
			continue
		}
		out = append(out,
			token{tokenWord, family}, token{tokenPunct, ":"}, token{tokenWord, "value"}, // Đường dẫn được nhận.
			token{tokenPunct, "="}, tokens[i+mispTokens-1]) // Ký hiệu cuối của khuôn là địa chỉ.
		i += mispTokens
	}
	return out
}

// mispAddressAt cho biết t có bắt đầu bằng đúng khuôn hai vế của MISP không: cùng một đầu kết
// nối ở cả hai vế, type đứng trước value như misp-stix viết. Trả họ địa chỉ (ipv4-addr hay
// ipv6-addr); value() sau đó kiểm địa chỉ có đúng họ đó không.
func mispAddressAt(t []token) (string, bool) {
	if len(t) < mispTokens {
		return "", false
	}
	// Ba ký hiệu thay đổi giữa các mẫu; mười hai ký hiệu còn lại phải đúng từng chữ.
	end, family, address := t[2], t[6], t[14]
	if end != (token{tokenWord, "src_ref"}) && end != (token{tokenWord, "dst_ref"}) {
		return "", false
	}
	if family != (token{tokenString, "ipv4-addr"}) && family != (token{tokenString, "ipv6-addr"}) {
		return "", false
	}
	if address.kind != tokenString {
		return "", false
	}
	var (
		object = token{tokenWord, "network-traffic"}
		colon  = token{tokenPunct, ":"}
		dot    = token{tokenPunct, "."}
		equals = token{tokenPunct, "="}
	)
	want := []token{
		object, colon, end, dot, {tokenWord, "type"}, equals, family,
		{tokenWord, "AND"},
		object, colon, end, dot, {tokenWord, "value"}, equals, address,
	}
	return family.text, slices.Equal(t[:mispTokens], want)
}

// conditionWords là các từ khoá biến mẫu thành "giá trị kèm điều kiện" (bước 8 ở mục 18.2),
// gồm cả bộ định ngữ thời gian và số lần.
var conditionWords = map[string]bool{
	"AND": true, "FOLLOWEDBY": true, "NOT": true, "EXISTS": true, "LIKE": true, "MATCHES": true,
	"ISSUBSET": true, "ISSUPERSET": true, "WITHIN": true, "REPEATS": true, "START": true, "STOP": true,
}

// hasCondition cho biết mẫu có phép so hay từ khoá điều kiện. Một từ đứng sau dấu chấm hay hai
// chấm là tên trường, không phải từ khoá.
func hasCondition(tokens []token) bool {
	for i, t := range tokens {
		switch {
		case t.kind == tokenPunct:
			switch t.text {
			case "!=", "<", ">", "<=", ">=":
				return true
			}
		case t.kind == tokenWord && conditionWords[t.text]:
			if i == 0 || (tokens[i-1] != (token{tokenPunct, "."}) && tokens[i-1] != (token{tokenPunct, ":"})) {
				return true
			}
		}
	}
	return false
}

// patternParser phân tích đệ quy các ký hiệu. Độ sâu đệ quy không quá maxPatternDepth vì mỗi
// tầng phải mở một ngoặc mà lexPattern đã đếm.
type patternParser struct {
	tokens []token
	at     int          // Ký hiệu kế tiếp.
	found  []comparison // Các phép so đã gặp.
}

// eat bước qua ký hiệu kế tiếp nếu nó đúng là (kind, text).
func (p *patternParser) eat(kind tokenKind, text string) bool {
	if p.at < len(p.tokens) && p.tokens[p.at] == (token{kind, text}) {
		p.at++
		return true
	}
	return false
}

// next lấy ký hiệu kế tiếp nếu nó thuộc loại kind.
func (p *patternParser) next(kind tokenKind) (string, bool) {
	if p.at < len(p.tokens) && p.tokens[p.at].kind == kind {
		p.at++
		return p.tokens[p.at-1].text, true
	}
	return "", false
}

// pattern đọc "quan-sát { OR quan-sát }".
func (p *patternParser) pattern() bool {
	for {
		switch {
		case p.eat(tokenPunct, "["):
			if !p.comparisons() || !p.eat(tokenPunct, "]") {
				return false
			}
		case p.eat(tokenPunct, "("):
			if !p.pattern() || !p.eat(tokenPunct, ")") {
				return false
			}
		default:
			return false
		}
		if !p.eat(tokenWord, "OR") {
			return true
		}
	}
}

// comparisons đọc "mục { OR mục }" bên trong ngoặc vuông.
func (p *patternParser) comparisons() bool {
	for {
		if p.eat(tokenPunct, "(") {
			if !p.comparisons() || !p.eat(tokenPunct, ")") {
				return false
			}
		} else if !p.term() {
			return false
		}
		if !p.eat(tokenWord, "OR") {
			return true
		}
	}
}

// term đọc một phép = hoặc IN, thêm mỗi giá trị thành một phép so.
func (p *patternParser) term() bool {
	path, ok := p.path()
	if !ok {
		return false
	}
	if p.eat(tokenPunct, "=") {
		return p.literal(path)
	}
	if !p.eat(tokenWord, "IN") || !p.eat(tokenPunct, "(") {
		return false
	}
	for {
		if !p.literal(path) {
			return false
		}
		if !p.eat(tokenPunct, ",") {
			return p.eat(tokenPunct, ")")
		}
	}
}

// path đọc đường dẫn "loại:khoá.khoá[n]".
func (p *patternParser) path() (comparison, bool) {
	objectType, ok := p.next(tokenWord)
	if !ok || !p.eat(tokenPunct, ":") {
		return comparison{}, false
	}
	out := comparison{objectType: objectType}
	for {
		key, ok := p.next(tokenWord)
		if !ok {
			key, ok = p.next(tokenString) // Khoá có dấu gạch thường viết trong nháy: hashes.'SHA-256'.
		}
		if !ok {
			return comparison{}, false
		}
		out.keys = append(out.keys, key)
		for p.eat(tokenPunct, "[") { // Chỉ số mảng: đường dẫn hợp lệ nhưng không được nhận.
			if _, ok := p.next(tokenWord); !ok && !p.eat(tokenPunct, "*") {
				return comparison{}, false
			}
			if !p.eat(tokenPunct, "]") {
				return comparison{}, false
			}
			out.indexed = true
		}
		if !p.eat(tokenPunct, ".") {
			return out, true
		}
	}
}

// literal đọc giá trị bên phải của một phép so trên đường dẫn path rồi ghi phép so. Giá trị
// không phải chuỗi (số, true, h'…') vẫn đúng cú pháp STIX, nên được đọc để lý do bỏ nói đúng
// là loại hay dạng giá trị, không phải cú pháp.
func (p *patternParser) literal(path comparison) bool {
	if text, ok := p.next(tokenString); ok {
		path.literal, path.isString = text, true
	} else {
		if _, ok := p.next(tokenWord); !ok {
			return false
		}
		if p.eat(tokenPunct, ".") { // Số thập phân.
			if _, ok := p.next(tokenWord); !ok {
				return false
			}
		}
		p.next(tokenString) // Phần chuỗi của h'…', b'…', t'…'; không có thì thôi.
	}
	p.found = append(p.found, path)
	return true
}

// hashLengths là số ký tự hex của từng thuật toán được nhận, theo tên đã bỏ dấu gạch và viết
// thường.
var hashLengths = map[string]int{"sha256": 64, "sha1": 40, "md5": 32}

// value đổi một phép so thành giá trị IoC (bước 10 đến 12 ở mục 18.2). Trả code khác rỗng khi
// đường dẫn không được nhận hay giá trị không dùng được.
func (c comparison) value() (Value, string) {
	text := strings.TrimSpace(c.literal)
	switch {
	case c.objectType == "file" && len(c.keys) == 2 && c.keys[0] == "hashes" && !c.indexed:
		// Đ50: tên thuật toán không phân biệt hoa thường và dấu gạch.
		length, ok := hashLengths[strings.ReplaceAll(strings.ToLower(c.keys[1]), "-", "")]
		if !ok {
			return Value{}, ValueTypeUnsupported
		}
		// Giá trị phải đúng độ dài của khoá: một MD5 ghi dưới SHA-256 không được thành MD5.
		if !c.isString || len(text) != length || strings.ContainsFunc(text, func(r rune) bool {
			return !strings.ContainsRune("0123456789abcdefABCDEF", r)
		}) {
			return Value{}, ValueInvalid
		}
	case (c.objectType == "ipv4-addr" || c.objectType == "ipv6-addr") && len(c.keys) == 1 && c.keys[0] == "value" && !c.indexed:
		ipv4 := c.objectType == "ipv4-addr"
		suffix := "/128"
		if ipv4 {
			suffix = "/32"
		}
		text = strings.TrimSuffix(text, suffix) // Đ50: dải chỉ có một địa chỉ là chính địa chỉ đó.
		addr, err := netip.ParseAddr(text)
		if !c.isString || err != nil || addr.Is4() != ipv4 { // Dải CIDR khác cũng rơi vào đây.
			return Value{}, ValueInvalid
		}
	default:
		return Value{}, ValueTypeUnsupported
	}
	value, kind, code := Normalize(text)
	return Value{Value: value, Kind: kind}, code
}
