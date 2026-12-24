package pipe

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// problems phân tích text và trả danh sách lỗi, hoặc nil khi câu dùng được.
func problems(t *testing.T, text string) []Problem {
	t.Helper()
	_, err := Parse(text)
	if err == nil {
		return nil
	}
	bad, ok := errors.AsType[*Error](err)
	require.Truef(t, ok, "Parse phải trả *Error, đang trả %T", err)
	require.NotEmpty(t, bad.Problems)
	return bad.Problems
}

// Các câu này lấy từ LLD 06.16 mục 2, 3.3 và 3.4, cùng những cách viết tương đương.
func TestParseAcceptsRuleConditions(t *testing.T) {
	for _, text := range []string{
		`class_uid=1007 activity_id=1 process.cmd_line="*certutil*" process.cmd_line="*urlcache*"`,
		`class_uid=2004 edr.stream="ALERT"`,
		`class_uid = 1007 AND (process.name="cmd.exe" OR NOT process.name=powershell.exe)`,
		`class_uid IN (1007, 1006) dst_endpoint.port>=1024 dst_endpoint.port<65535`,
		`src_endpoint.ip=10.0.0.0/8 src_endpoint.ip!=10.0.0.5 dst_endpoint.ip="2001:db8::/32"`,
		`process.file.path="C:\Users\*\AppData\*"`,
		`process.cmd_line="*""quoted""*"`,
		`user.name IN (admin, "Người dùng*")`,
	} {
		require.Emptyf(t, problems(t, text), "%s", text)
	}
}

// Câu đếm của luật (LLD 06.16 mục 2 và 3.3): điều kiện, rồi đúng cặp "stats count by"
// và "where count". Trường sau by là thứ được đếm, bên lưu luật ghi nó thành trường
// thực thể.
func TestParseReadsTheCountStage(t *testing.T) {
	for _, tt := range []struct {
		name    string
		text    string
		groupBy string
	}{
		{"dò mật khẩu", `class_uid=3002 activity_id=1 status_id=2 | stats count by src_endpoint.ip | where count > 10`, "src_endpoint.ip"},
		{"từ N lần trở lên", `class_uid=3002 | stats count by user.name | where count >= 3`, "user.name"},
		{"viết liền", `class_uid=3002|stats count by device.hostname|where count>500`, "device.hostname"},
		{"chữ lệnh nằm trong điều kiện", `process.name=stats user.name IN (count, by, where)`, ""},
		{"luật lọc", `class_uid=1007`, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			q, err := Parse(tt.text)
			require.NoError(t, err)
			require.Equal(t, tt.groupBy, q.GroupBy())
		})
	}
}

// Trang Sự kiện đếm được cả câu không có "where count" (mọi nhóm) và nhận N tới một tỷ,
// còn luật vẫn đòi ngưỡng từ 1 tới 500 (LLD 9.9 mục 4).
func TestParseSearchReadsTheCountStage(t *testing.T) {
	for _, tt := range []struct {
		text     string
		groupBy  string
		moreThan int
	}{
		{`class_uid=1007`, "", 0},
		{`class_uid=1007 | stats count by process.name`, "process.name", 0},
		{`class_uid=1007 | stats count by process.name | where count > 1000000000`, "process.name", 1_000_000_000},
		{`class_uid=1007 | stats count by user.name | where count >= 3`, "user.name", 2},
	} {
		q, err := ParseSearch(tt.text)
		require.NoError(t, err, tt.text)
		require.Equal(t, tt.groupBy, q.GroupBy(), tt.text)
		require.Equal(t, tt.moreThan, q.MoreThan(), tt.text)
	}
	for _, text := range []string{
		`class_uid=1007 | stats count by process.name | where count > 1000000001`,
		`class_uid=1007 | stats count by process.name |`,
		`class_uid=1007 | stats count by process.name junk`,
		`| stats count by process.name`,
	} {
		_, err := ParseSearch(text)
		require.Error(t, err, text)
	}
	_, err := Parse(`class_uid=1007 | stats count by process.name`)
	require.Error(t, err, "luật đếm vẫn phải có ngưỡng")
}

// Câu sai bị từ chối ngay lúc lưu, kèm vị trí để console gạch chân đúng chỗ. Vị trí
// tính bằng ký tự, từ 0.
func TestParseReportsWhereTheQueryIsWrong(t *testing.T) {
	deep := strings.Repeat("(", maxDepth+1) + "class_uid=1" + strings.Repeat(")", maxDepth+1)
	many := strings.Repeat("class_uid=1 ", maxConditions) + "class_uid=2"
	for _, tt := range []struct {
		name string
		text string
		pos  int
		says string // Một đoạn của thông điệp, đủ để người viết luật biết sửa gì.
	}{
		{"rỗng", "   ", 3, "ít nhất một điều kiện"},
		{"từ khoá trần", "class_uid=1007 certutil", 15, "tên trường"},
		{"từ khoá trần trong nháy", `"certutil"`, 0, "tên trường"},
		{"trường lạ", "class_uid=1 process.nme=a", 12, "process.nme"},
		{"chữ and thường", "class_uid=1 and activity_id=1", 12, "AND"},
		{"thiếu giá trị", "class_uid=", 10, "giá trị"},
		{"giá trị rỗng", `process.name=""`, 13, "rỗng"},
		{"chữ cho trường số", "class_uid=abc", 10, "số nguyên"},
		{"dấu sao cho trường số", "class_uid=10*", 10, "số nguyên"},
		{"số quá lớn", "class_uid=99999999999999999999", 10, "số nguyên"},
		{"so lớn hơn trên chữ", "process.name>a", 12, "="},
		{"so lớn hơn trên IP", "src_endpoint.ip>10.0.0.1", 15, "="},
		{"IP sai", "src_endpoint.ip=10.0.0.256", 16, "IP"},
		{"IP có vùng", "src_endpoint.ip=fe80::1%eth0", 16, "IP"},
		{"nháy chưa đóng", `process.name="cmd`, 13, "nháy"},
		{"ngoặc chưa đóng", "(class_uid=1", 12, ")"},
		{"ngoặc thừa", "class_uid=1)", 11, ")"},
		{"OR thiếu vế", "class_uid=1 OR", 14, "tên trường"},
		{"IN rỗng", "class_uid IN ()", 14, "giá trị"},
		{"IN thiếu ngoặc", "class_uid IN 1", 13, "("},
		{"lệnh sau dấu gạch", "class_uid=1 | sort time", 12, "|"},
		{"vị trí tính bằng ký tự", `user.name="Nguyễn" xyz=1`, 19, "xyz"},
		{"ký tự NUL", "user.name=a\x00b", 11, "ký tự"},
		{"UTF-8 hỏng", "user.name=a\xffb", 11, "ký tự"},
		{"lồng quá sâu", deep, maxDepth, "lồng"},
		{"quá nhiều điều kiện", many, maxConditions * len("class_uid=1 "), "64"},
		// Phần sau điều kiện của câu đếm (LLD 06.16 mục 3.3). Ngưỡng lớn hơn 500 thì cảnh
		// báo nào cũng chạm trần 1.000 kết quả ngay lần đầu.
		{"ngưỡng quá 500", "class_uid=1 | stats count by user.name | where count > 501", 55, "500"},
		{"từ 501 lần", "class_uid=1 | stats count by user.name | where count >= 501", 56, "500"},
		{"ngưỡng 0", "class_uid=1 | stats count by user.name | where count > 0", 55, "500"},
		{"ngưỡng không phải số", "class_uid=1 | stats count by user.name | where count > nhiều", 55, "500"},
		{"thiếu ngưỡng", "class_uid=1 | stats count by user.name | where count >", 54, "500"},
		{"ngưỡng tràn số", "class_uid=1 | stats count by user.name | where count > 99999999999999999999", 55, "500"},
		{"phép nhỏ hơn", "class_uid=1 | stats count by user.name | where count < 5", 53, ">="},
		{"đếm theo trường lạ", "class_uid=1 | stats count by nope | where count > 1", 29, "nope"},
		{"thiếu trường đếm", "class_uid=1 | stats count by", 28, "stats count by"},
		{"hai trường đếm", "class_uid=1 | stats count by user.name, src_endpoint.ip | where count > 1", 38, "stats count by"},
		{"thiếu count", "class_uid=1 | stats by user.name | where count > 1", 20, "stats count by"},
		{"thiếu where", "class_uid=1 | stats count by user.name", 38, "where count"},
		{"where sai tên", "class_uid=1 | stats count by user.name | where total > 1", 47, "where count"},
		{"thừa sau ngưỡng", "class_uid=1 | stats count by user.name | where count > 1 | sort time", 57, "|"},
		{"đếm không điều kiện", "| stats count by user.name | where count > 1", 0, "tên trường"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := problems(t, tt.text)
			require.Len(t, got, 1)
			require.Equal(t, tt.pos, got[0].Pos, got[0].Message)
			require.Contains(t, got[0].Message, tt.says)
		})
	}
}

// Người viết luật thấy mọi trường sai trong một lần, không phải sửa từng lỗi một.
func TestParseReportsEveryUnknownField(t *testing.T) {
	got := problems(t, "a.b=1 class_uid=x c.d=2")
	require.Len(t, got, 3)
	require.Equal(t, []int{0, 16, 18}, []int{got[0].Pos, got[1].Pos, got[2].Pos})
}

func TestCompileRejectsUnknownEntityField(t *testing.T) {
	q, err := Parse("class_uid=1007")
	require.NoError(t, err)
	_, err = Compile(q, []string{"edr.agent_id", "khong.co"}, 0)
	require.ErrorContains(t, err, "khong.co")
	_, err = Compile(Query{}, nil, 0)
	require.Error(t, err, "Query chưa phân tích không được thành luật khớp mọi sự kiện")
}

// Cửa sổ của luật chọn loại: 0 là luật lọc, khác 0 là luật đếm (LLD 06.16 mục 5). Chương
// trình của luật đếm mang cửa sổ và ngưỡng cho eventread, và thực thể của nó là đúng
// trường đứng sau by.
func TestCompileTellsFilterRulesFromCountRules(t *testing.T) {
	counting, err := Parse(`class_uid=3002 | stats count by user.name | where count >= 3`)
	require.NoError(t, err)
	filter, err := Parse(`class_uid=3002`)
	require.NoError(t, err)

	program, err := Compile(counting, []string{"user.name"}, 10*time.Minute)
	require.NoError(t, err)
	window, moreThan := program.Counting()
	require.Equal(t, 10*time.Minute, window)
	require.Equal(t, 2, moreThan, "từ 3 lần là nhiều hơn 2")

	same, err := Compile(filter, []string{"user.name"}, 0)
	require.NoError(t, err)
	require.Equal(t, same.Entity(), program.Entity(), "luật đếm gộp theo cùng cách viết thực thể như luật lọc")
	window, _ = same.Counting()
	require.Zero(t, window)

	for _, tt := range []struct {
		name   string
		query  Query
		fields []string
		window time.Duration
	}{
		{"câu đếm cho luật không có cửa sổ", counting, []string{"user.name"}, 0},
		{"câu lọc cho luật có cửa sổ", filter, []string{"user.name"}, time.Minute},
		// Cảnh báo ghi tên trường thực thể từ entity_fields. Lệch với by thì nó ghi một tên
		// mà giá trị lại là của trường khác.
		{"không khai trường thực thể", counting, nil, time.Minute},
		{"trường thực thể khác trường đếm", counting, []string{"src_endpoint.ip"}, time.Minute},
		{"thừa trường thực thể", counting, []string{"user.name", "edr.agent_id"}, time.Minute},
		{"cửa sổ âm", filter, nil, -time.Minute},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Compile(tt.query, tt.fields, tt.window)
			require.ErrorIs(t, err, ErrInvalid)
		})
	}
}

// FuzzParse kiểm hai điều với chuỗi bất kỳ: không sập, và phần chữ của SQL chỉ gồm
// những gì có sẵn trong mã. Mọi thứ người dùng gõ phải đi qua tham số.
func FuzzParse(f *testing.F) {
	for _, seed := range []string{
		`class_uid=1007 process.cmd_line="*certutil*"`, `NOT (a=1 OR user.name!=x)`, `src_endpoint.ip IN (10.0.0.0/8, ::1)`,
		`user.name="' OR 1=1 --"`, `user.name="{p0:String}"`, `process.name="a""b\"`, `|`, `((`,
		`class_uid=1 | stats count by user.name | where count > 10`, `a | stats count by`,
	} {
		f.Add(seed)
	}
	// Dài trước: biểu thức ngắn có thể nằm trong biểu thức dài.
	known := slices.SortedFunc(maps.Values(exprs()), func(a, b string) int { return len(b) - len(a) })
	known = append(known, "ifNull", "NOT ILIKE", "ILIKE", "NOT BETWEEN", "BETWEEN", "AND", "OR", "NOT", "<=", ">=", "!=", "<", ">", "=", ", 0", "(", ")", "?", " ")
	f.Fuzz(func(t *testing.T, text string) {
		q, err := Parse(text)
		if err != nil {
			// Đoạn gạch chân luôn nằm trong câu, để console cắt chuỗi không vỡ.
			if bad, ok := errors.AsType[*Error](err); ok {
				for _, problem := range bad.Problems {
					offset, length := problem.Span(text)
					require.Truef(t, offset >= 0 && length >= 0 && offset+length <= len(text), "đoạn %d+%d ngoài câu dài %d", offset, length, len(text))
				}
			}
			return
		}
		var program Program
		if by := q.GroupBy(); by != "" {
			program, err = Compile(q, []string{by}, time.Minute)
			require.NoError(t, err)
			_, moreThan := program.Counting()
			require.True(t, moreThan >= 0 && moreThan <= maxThreshold, "ngưỡng %d ngoài khoảng cho phép", moreThan)
		} else {
			program, err = Compile(q, nil, 0)
			require.NoError(t, err)
		}
		rest := program.Where(func(string, string) string { return "?" })
		for _, part := range known {
			rest = strings.ReplaceAll(rest, part, "\x00") // Ký tự ngăn cách, để phần còn lại không ghép thành một từ quen.
		}
		require.Emptyf(t, strings.Trim(rest, "\x00"), "SQL có phần không nằm trong mã")
	})
}

// exprs trả biểu thức SQL của mọi trường trong danh mục.
func exprs() map[string]string {
	out := make(map[string]string, len(fields))
	for name, f := range fields {
		out[name] = f.expr
	}
	return out
}

// Mỗi chỗ sai mang một mã cố định và đúng đoạn cần gạch chân, tính bằng byte UTF-8 của
// câu (06.16 mục 10, message QueryProblem). Chữ có dấu chiếm nhiều byte hơn một ký tự, nên
// mọi ca đặt chữ như vậy trước chỗ sai.
func TestProblemPointsAtTheWrongPartOfTheQuery(t *testing.T) {
	const counted = `user.name=ạ | stats count by user.name | where count > `
	for _, tt := range []struct {
		name  string
		text  string
		code  string
		wrong string // Đoạn bị gạch chân. Rỗng: thiếu thứ gì đó ở cuối câu.
	}{
		{"trường lạ sau chữ có dấu", `user.name="Người dùng" proces.name=a`, "FIELD_UNKNOWN", "proces.name"},
		{"chữ có dấu tách rời", "user.name=\"Ngu\u031bo\u031bi du\u0300ng\" proces.name=a", "FIELD_UNKNOWN", "proces.name"},
		{"ký tự ngoài mặt phẳng cơ bản", `process.cmd_line="*🔒*" proces.name=a`, "FIELD_UNKNOWN", "proces.name"},
		{"giá trị sai kiểu viết có dấu", `user.name=a class_uid="một nghìn"`, "VALUE_INVALID", `"một nghìn"`},
		{"phép không dùng được", `process.name>á`, "OPERATOR_INVALID", ">"},
		{"giá trị rỗng", `user.name="ạ" process.name=""`, "VALUE_MISSING", `""`},
		{"thiếu giá trị", `user.name="ạ" process.name=`, "VALUE_MISSING", ""},
		{"nháy chưa đóng", `user.name="Người dùng`, "QUOTE_UNCLOSED", `"Người dùng`},
		{"từ nối viết thường", `user.name=đặng and class_uid=1`, "KEYWORD_CASE", "and"},
		{"chỉ có dấu cách", "   ", "QUERY_EMPTY", ""},
		{"ký tự NUL", "user.name=ạ\x00", "CHARACTER_INVALID", "\x00"},
		{"ngoặc thừa", `user.name=ạ)`, "SYNTAX_INVALID", ")"},
		{"lệnh khác sau dấu gạch", `user.name=ạ | sort time`, "STATS_INVALID", "|"},
		{"ngưỡng quá lớn", counted + "501", "THRESHOLD_INVALID", "501"},
		{"đếm theo trường lạ", `user.name=ạ | stats count by người | where count > 1`, "FIELD_UNKNOWN", "người"},
		{"lồng quá sâu", strings.Repeat("(", maxDepth+1) + "class_uid=1", "QUERY_TOO_COMPLEX", "("},
		{"quá nhiều điều kiện", strings.Repeat("class_uid=1 ", maxConditions) + "user.uid=ạ", "QUERY_TOO_COMPLEX", "user.uid"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := problems(t, tt.text)
			require.Len(t, got, 1)
			require.Equal(t, tt.code, got[0].Code, got[0].Message)
			offset, length := got[0].Span(tt.text)
			// Chỗ sai của mọi ca đều là lần xuất hiện cuối của đoạn đó; đoạn rỗng nằm ở cuối câu.
			require.Equal(t, strings.LastIndex(tt.text, tt.wrong), offset, got[0].Message)
			require.Equal(t, len(tt.wrong), length, got[0].Message)
		})
	}
}
