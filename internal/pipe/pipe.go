// Package pipe phân tích và dịch ngôn ngữ truy vấn dạng pipe mà người dùng gõ khi
// viết luật phát hiện (LLD 06.16 mục 3.3), và sau này khi tra cứu sự kiện (LLD
// 9.9). Ví dụ luật bắt certutil tải tệp từ mạng:
//
//	class_uid=1007 activity_id=1 process.cmd_line="*certutil*" process.cmd_line="*urlcache*"
//
// Hiện có phần điều kiện, đủ cho luật lọc. Phần sau dấu | (stats, where) vào cùng
// luật đếm ở bước 6 của LLD.
//
// Đây là thư viện, không phải container (ADR 0001): không nối kho, không giữ dữ
// liệu. Gói eventread chạy kết quả dịch trên kho.
//
// Văn phạm:
//
//	điều kiện = vế { OR vế }
//	vế        = đơn { [AND] đơn }           hai điều kiện đứng cạnh nhau là AND
//	đơn       = NOT đơn | ( điều kiện ) | trường phép giá-trị | trường IN ( giá-trị {, giá-trị} )
//	phép      = "=" | "!=" | ">" | "<" | ">=" | "<="
//	giá-trị   = từ không có dấu cách, hoặc chuỗi trong "…"
//
// NOT chặt hơn AND, AND chặt hơn OR. Trong nháy kép, dấu \ là ký tự thường vì
// đường dẫn Windows đầy dấu này; muốn có dấu nháy thì gõ hai lần "".
package pipe

import (
	"errors"
	"fmt"
	"strings"
)

const (
	// maxConditions là số phép so sánh nhiều nhất của một câu (LLD 06.16 mục 3.3).
	// Mỗi giá trị trong IN tính là một: kho phải so từng giá trị.
	maxConditions = 64
	// maxDepth là số tầng ngoặc và NOT lồng nhau. ClickHouse có trần độ sâu riêng;
	// chặn ở đây để người viết luật biết ngay lúc lưu, không phải lúc luật chạy.
	maxDepth = 32
)

// ErrInvalid nằm trong mọi lỗi của Parse và Compile (so bằng errors.Is): câu truy
// vấn hoặc trường thực thể của luật không dịch được. Làm lại vẫn lỗi như cũ cho tới
// khi có người sửa luật, nên bên chạy luật tính là lỗi của luật, không phải của kho.
var ErrInvalid = errors.New("truy vấn không dùng được")

// Problem là một chỗ sai trong câu truy vấn, để console gạch chân.
type Problem struct {
	Pos     int    // Vị trí bắt đầu, tính bằng ký tự Unicode từ 0.
	Message string // Giải thích cho người viết luật, bằng tiếng Việt.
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
	where node // Phần điều kiện. nil: chưa phân tích, Compile từ chối.
}

// Bind đưa một giá trị vào danh sách tham số của câu SQL và trả chỗ giữ của nó, ví
// dụ "{p3:String}". Gói này không bao giờ ghép giá trị vào SQL.
//
//   - typ:   kiểu ClickHouse của giá trị, luôn là hằng trong mã.
//   - value: giá trị ở dạng chữ, có thể do người dùng gõ.
type Bind func(typ, value string) string

// Program là truy vấn đã dịch, chạy được trên các dòng có cột như bảng events.
type Program struct {
	where  node
	entity []field // Trường tạo nên thực thể, theo thứ tự khai báo.
}

// Compile dịch câu truy vấn của một luật lọc.
//
//   - q:            kết quả của Parse.
//   - entityFields: trường tạo nên thực thể, tức thứ mà các kết quả của một cảnh
//     báo có chung (LLD 06.16 mục 8.1). Rỗng: bản cài gửi sự kiện.
//
// Trả lỗi bọc ErrInvalid khi q rỗng hoặc có trường thực thể không nằm trong danh
// mục. Luật được kiểm lúc lưu, nên lỗi ở đây nghĩa là danh mục đã đổi sau đó.
func Compile(q Query, entityFields []string) (Program, error) {
	if q.where == nil {
		return Program{}, fmt.Errorf("%w: truy vấn chưa được phân tích", ErrInvalid)
	}
	if len(entityFields) == 0 {
		entityFields = []string{"edr.agent_id"}
	}
	p := Program{where: q.where}
	for _, name := range entityFields {
		f, ok := fields[name]
		if !ok {
			return Program{}, fmt.Errorf("%w: trường thực thể %q không có trong danh mục", ErrInvalid, name)
		}
		p.entity = append(p.entity, f)
	}
	return p, nil
}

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
