// Package pipe phân tích và dịch ngôn ngữ truy vấn dạng pipe mà người dùng gõ khi
// viết luật phát hiện (LLD 06.16 mục 3.3), và sau này khi tra cứu sự kiện (LLD
// 9.9). Ví dụ luật bắt certutil tải tệp từ mạng:
//
//	class_uid=1007 activity_id=1 process.cmd_line="*certutil*" process.cmd_line="*urlcache*"
//
// Một câu có phần điều kiện. Luật đếm thêm đúng một cặp lệnh sau dấu |, ví dụ luật
// bắt dò mật khẩu:
//
//	class_uid=3002 activity_id=1 status_id=2 | stats count by src_endpoint.ip | where count > 10
//
// Đây là thư viện, không phải container (ADR 0001): không nối kho, không giữ dữ
// liệu. Gói eventread chạy kết quả dịch trên kho.
//
// Văn phạm:
//
//	câu       = điều kiện [ "|" stats count by trường "|" where count ( ">" | ">=" ) N ]
//	điều kiện = vế { OR vế }
//	vế        = đơn { [AND] đơn }           hai điều kiện đứng cạnh nhau là AND
//	đơn       = NOT đơn | ( điều kiện ) | trường phép giá-trị | trường IN ( giá-trị {, giá-trị} )
//	phép      = "=" | "!=" | ">" | "<" | ">=" | "<="
//	giá-trị   = từ không có dấu cách, hoặc chuỗi trong "…"
//
// N là số nguyên từ 1 tới 500. NOT chặt hơn AND, AND chặt hơn OR. Trong nháy kép, dấu \ là ký tự thường vì
// đường dẫn Windows đầy dấu này; muốn có dấu nháy thì gõ hai lần "".
package pipe

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxRunes là số ký tự nhiều nhất của một câu, cho cả luật lẫn trang Sự kiện (LLD
// 06.16 mục 3.3, 9.9 mục 4). Bằng CHECK của rule_version.query.
const MaxRunes = 8192

const (
	// maxConditions là số phép so sánh nhiều nhất của một câu (LLD 06.16 mục 3.3).
	// Mỗi giá trị trong IN tính là một: kho phải so từng giá trị.
	maxConditions = 64
	// maxDepth là số tầng ngoặc và NOT lồng nhau. ClickHouse có trần độ sâu riêng;
	// chặn ở đây để người viết luật biết ngay lúc lưu, không phải lúc luật chạy.
	maxDepth = 32
	// maxThreshold là N lớn nhất của "where count": nửa trần 1.000 kết quả của một cảnh
	// báo (LLD 06.16 mục 3.3). Câu đếm trả mọi sự kiện của cửa sổ, nên ngưỡng lớn hơn
	// thì cảnh báo nào cũng chạm trần ngay lần đầu.
	maxThreshold = 500
	// maxSearchThreshold là N lớn nhất trên trang Sự kiện: đếm ở đó không sinh cảnh
	// báo nên không cần trần của luật (LLD 9.9 mục 4).
	maxSearchThreshold = 1_000_000_000
)

// ErrInvalid nằm trong mọi lỗi của Parse và Compile (so bằng errors.Is): câu truy
// vấn hoặc trường thực thể của luật không dịch được. Làm lại vẫn lỗi như cũ cho tới
// khi có người sửa luật, nên bên chạy luật tính là lỗi của luật, không phải của kho.
var ErrInvalid = errors.New("truy vấn không dùng được")

// Mã của một chỗ sai. Cố định qua các bản để bên gọi rẽ nhánh và test khoá lại; câu chữ
// cho người đọc nằm ở Problem.Message và được đổi tự do (06.16 mục 10, QueryProblem).
const (
	CodeCharacterInvalid = "CHARACTER_INVALID" // Có ký tự NUL hoặc byte không phải UTF-8.
	CodeQuoteUnclosed    = "QUOTE_UNCLOSED"    // Thiếu dấu nháy đóng.
	CodeQueryEmpty       = "QUERY_EMPTY"       // Không có điều kiện nào.
	CodeSyntaxInvalid    = "SYNTAX_INVALID"    // Phần điều kiện sai văn phạm.
	CodeKeywordCase      = "KEYWORD_CASE"      // and, or, not viết thường.
	CodeFieldUnknown     = "FIELD_UNKNOWN"     // Tên trường không có trong danh mục.
	CodeOperatorInvalid  = "OPERATOR_INVALID"  // Phép so không dùng được cho trường.
	CodeValueMissing     = "VALUE_MISSING"     // Thiếu giá trị, hoặc giá trị rỗng.
	CodeValueInvalid     = "VALUE_INVALID"     // Giá trị sai kiểu của trường.
	CodeStatsInvalid     = "STATS_INVALID"     // Phần sau dấu | sai văn phạm.
	CodeThresholdInvalid = "THRESHOLD_INVALID" // N của where count ngoài trần của loại câu.
	CodeTooComplex       = "QUERY_TOO_COMPLEX" // Quá nhiều điều kiện, hoặc lồng quá sâu.
	CodeTooLong          = "QUERY_TOO_LONG"    // Dài quá MaxRunes ký tự.
)

// Problem là một chỗ sai trong câu truy vấn, để console gạch chân.
type Problem struct {
	Pos     int    // Vị trí bắt đầu, tính bằng ký tự Unicode từ 0.
	Len     int    // Số ký tự của đoạn sai. 0 khi thiếu thứ gì đó ở cuối câu.
	Code    string // Một trong các hằng Code… ở trên.
	Message string // Giải thích cho người viết luật, bằng tiếng Việt.
}

// Span đổi vị trí và độ dài của chỗ sai từ ký tự sang byte UTF-8, đúng đơn vị của
// message QueryProblem (06.16 mục 10). Chữ có dấu chiếm nhiều byte hơn một ký tự, nên
// đưa thẳng Pos cho bên đếm byte thì gạch lệch.
//
// Tham số query phải là chính câu đã đưa cho Parse; câu khác cho kết quả vô nghĩa.
//
// Trả vị trí byte đầu đoạn sai và số byte của đoạn. Chỗ sai nằm sau ký tự cuối thì
// offset bằng độ dài câu và length bằng 0.
func (p Problem) Span(query string) (offset, length int) {
	offset, end := len(query), len(query) // Giữ nguyên khi chỗ sai nằm ở cuối câu.
	index := 0                            // Số thứ tự của ký tự đang xét.
	for at := range query {               // at là vị trí byte của từng ký tự; byte hỏng tính là một ký tự, như Parse đếm.
		if index == p.Pos {
			offset = at
		}
		if index == p.Pos+p.Len {
			end = at
		}
		index++
	}
	return offset, end - offset
}

// Error là lỗi của Parse: câu truy vấn không dùng được. Thông điệp có thể chép
// phần người dùng gõ, nên trả được cho chính người đó nhưng không ghi log.
type Error struct {
	Problems []Problem // Mọi chỗ sai tìm thấy, theo thứ tự trong câu. Luôn có ít nhất một.
}

// Error trả lỗi đầu tiên kèm vị trí, đếm từ 1 cho người đọc.
func (e *Error) Error() string {
	return fmt.Sprintf("truy vấn sai ở ký tự %d: %s", e.Problems[0].Pos+1, e.Problems[0].Message)
}

// Unwrap cho errors.Is nhận ra ErrInvalid ở mọi lỗi của Parse.
func (e *Error) Unwrap() error { return ErrInvalid }

// Query là câu truy vấn đã phân tích và kiểm. Chỉ Parse tạo được giá trị dùng được.
type Query struct {
	where node        // Phần điều kiện. nil: chưa phân tích, Compile từ chối.
	count *countStage // Phần sau dấu |. nil: câu không đếm.
}

// countStage là phần "stats count by … [| where count …]" sau dấu |.
type countStage struct {
	by       string // Tên trường sau by, đã có trong danh mục.
	moreThan int    // Nhóm khớp khi số sự kiện lớn hơn số này: "> 10" là 10, ">= 10" là 9. 0 khi không có where.
	at       int    // Vị trí của dấu | đứng trước stats, tính bằng ký tự từ 0.
}

// GroupBy trả tên trường sau "stats count by", hoặc chuỗi rỗng khi câu là của luật
// lọc. Bên lưu luật (LLD 06.16 mục 8.1) dùng nó để biết câu cần cửa sổ đếm, và ghi
// đúng một trường này vào rule_version.entity_fields.
func (q Query) GroupBy() string {
	if q.count == nil {
		return ""
	}
	return q.count.by
}

// MoreThan trả số mà số sự kiện của một nhóm phải vượt qua; 0 khi câu không có "where
// count", tức mọi nhóm.
func (q Query) MoreThan() int {
	if q.count == nil {
		return 0
	}
	return q.count.moreThan
}

// StatsProblem chỉ vào đoạn từ dấu | trước "stats" tới hết câu, để bên gọi báo vì sao
// phần đếm chưa chạy được. Chỉ dùng khi GroupBy khác rỗng.
//
//   - query: chính câu đã đưa cho ParseSearch.
//   - message: lý do bằng tiếng Việt.
func (q Query) StatsProblem(query, message string) Problem {
	return Problem{Pos: q.count.at, Len: utf8.RuneCountInString(query) - q.count.at, Code: CodeStatsInvalid, Message: message}
}

// Bind đưa một giá trị vào danh sách tham số của câu SQL và trả chỗ giữ của nó, ví
// dụ "{p3:String}". Gói này không bao giờ ghép giá trị vào SQL.
//
//   - typ:   kiểu ClickHouse của giá trị, luôn là hằng trong mã.
//   - value: giá trị ở dạng chữ, có thể do người dùng gõ.
type Bind func(typ, value string) string

// Program là truy vấn đã dịch, chạy được trên các dòng có cột như bảng events.
type Program struct {
	where    node
	entity   []field       // Trường tạo nên thực thể, theo thứ tự khai báo.
	window   time.Duration // Cửa sổ đếm theo giờ phát sinh. 0: chương trình của luật lọc.
	moreThan int           // Luật đếm khớp khi một cửa sổ có nhiều hơn số này sự kiện.
}

// Compile dịch câu truy vấn của một luật.
//
//   - q:            kết quả của Parse.
//   - entityFields: trường tạo nên thực thể, tức thứ mà các kết quả của một cảnh
//     báo có chung (LLD 06.16 mục 8.1). Luật lọc để rỗng là bản cài gửi sự kiện.
//     Luật đếm phải khai đúng một trường, là trường sau "stats count by": bản tin
//     cảnh báo ghi tên trường từ danh sách này.
//   - window:       cửa sổ đếm của luật (rule_version.window_seconds). 0 chọn luật
//     lọc, lớn hơn 0 chọn luật đếm.
//
// Trả lỗi bọc ErrInvalid khi q rỗng, khi câu không đúng loại luật, hoặc khi trường
// thực thể không dùng được. Luật được kiểm lúc lưu, nên lỗi ở đây nghĩa là danh
// mục đã đổi sau đó, hoặc dòng luật được ghi sai.
func Compile(q Query, entityFields []string, window time.Duration) (Program, error) {
	switch {
	case q.where == nil:
		return Program{}, fmt.Errorf("%w: truy vấn chưa được phân tích", ErrInvalid)
	case window < 0:
		return Program{}, fmt.Errorf("%w: cửa sổ đếm âm", ErrInvalid)
	case window == 0 && q.count != nil:
		return Program{}, fmt.Errorf("%w: câu có stats count by cần cửa sổ đếm", ErrInvalid)
	case window > 0 && q.count == nil:
		return Program{}, fmt.Errorf("%w: luật đếm cần câu có stats count by", ErrInvalid)
	case window > 0 && !slices.Equal(entityFields, []string{q.count.by}):
		return Program{}, fmt.Errorf("%w: trường thực thể của luật đếm phải là đúng %q", ErrInvalid, q.count.by)
	}
	if len(entityFields) == 0 {
		entityFields = []string{"edr.agent_id"}
	}
	p := Program{where: q.where, window: window}
	if q.count != nil {
		p.moreThan = q.count.moreThan
	}
	for _, name := range entityFields {
		f, ok := fields[name]
		if !ok {
			return Program{}, fmt.Errorf("%w: trường thực thể %q không có trong danh mục", ErrInvalid, name)
		}
		p.entity = append(p.entity, f)
	}
	return p, nil
}

// CompileSearch dịch phần điều kiện của câu trang Sự kiện (ParseSearch), bỏ qua phần
// đếm: bên tìm đếm bằng GroupingBy. Trả lỗi bọc ErrInvalid khi q chưa phân tích.
func CompileSearch(q Query) (Program, error) {
	if q.where == nil {
		return Program{}, fmt.Errorf("%w: truy vấn chưa được phân tích", ErrInvalid)
	}
	return Program{where: q.where}, nil
}

// Counting trả cửa sổ đếm của chương trình và ngưỡng: một cửa sổ khớp khi có nhiều
// hơn moreThan sự kiện cùng thực thể. window bằng 0 nghĩa là chương trình của luật
// lọc, khi đó moreThan không dùng.
func (p Program) Counting() (window time.Duration, moreThan int) { return p.window, p.moreThan }

// Where trả biểu thức SQL cho 1 khi dòng khớp và 0 khi không, không bao giờ NULL.
// Các giá trị đi qua bind.
func (p Program) Where(bind Bind) string { return p.where.sql(bind) }

// Entity trả biểu thức SQL của từng phần tạo nên thực thể, kiểu String, không bao
// giờ NULL. Chữ đã về chữ thường và IPv4 ở dạng thường, để cùng một thứ không thành
// hai thực thể. Sự kiện thiếu trường cho chuỗi rỗng, nên vẫn có cảnh báo.
func (p Program) Entity() []string {
	parts := make([]string, len(p.entity))
	for i, f := range p.entity {
		parts[i] = f.entity()
	}
	return parts
}

// node là một phần của điều kiện.
type node interface {
	sql(bind Bind) string // Biểu thức 0 hoặc 1.
}

// junction là nhiều phần nối bằng cùng một phép.
type junction struct {
	word  string // " AND " hoặc " OR ".
	parts []node // Ít nhất hai phần.
}

func (j junction) sql(bind Bind) string {
	parts := make([]string, len(j.parts))
	for i, part := range j.parts {
		parts[i] = part.sql(bind)
	}
	return "(" + strings.Join(parts, j.word) + ")"
}

// negation đảo một phần. Phép so trên trường vắng mặt cho 0, nên NOT của nó cho 1:
// NOT process.name=a khớp cả sự kiện không có tiến trình, còn process.name!=a thì
// không.
type negation struct{ part node }

func (n negation) sql(bind Bind) string { return "(NOT " + n.part.sql(bind) + ")" }

// comparison so một trường với một giá trị đã kiểm.
type comparison struct {
	field  field
	op     string   // Phép so của SQL: "=", "ILIKE", "NOT BETWEEN"…
	typ    string   // Kiểu ClickHouse của các giá trị.
	values []string // Một giá trị, hoặc hai đầu của BETWEEN.
}

// sql bọc phép so trong ifNull: trường vắng mặt là NULL, và NULL phải thành "không
// khớp" ở mọi phép, kể cả !=.
func (c comparison) sql(bind Bind) string {
	bound := make([]string, len(c.values))
	for i, v := range c.values {
		bound[i] = bind(c.typ, v)
	}
	return "ifNull(" + c.field.expr + " " + c.op + " " + strings.Join(bound, " AND ") + ", 0)"
}
