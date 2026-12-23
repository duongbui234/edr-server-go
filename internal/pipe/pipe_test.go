package pipe

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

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
	_, err = Compile(q, []string{"edr.agent_id", "khong.co"})
	require.ErrorContains(t, err, "khong.co")
	_, err = Compile(Query{}, nil)
	require.Error(t, err, "Query chưa phân tích không được thành luật khớp mọi sự kiện")
}

// FuzzParse kiểm hai điều với chuỗi bất kỳ: không sập, và phần chữ của SQL chỉ gồm
// những gì có sẵn trong mã. Mọi thứ người dùng gõ phải đi qua tham số.
func FuzzParse(f *testing.F) {
	for _, seed := range []string{
		`class_uid=1007 process.cmd_line="*certutil*"`, `NOT (a=1 OR user.name!=x)`, `src_endpoint.ip IN (10.0.0.0/8, ::1)`,
		`user.name="' OR 1=1 --"`, `user.name="{p0:String}"`, `process.name="a""b\"`, `|`, `((`,
	} {
		f.Add(seed)
	}
	// Dài trước: biểu thức ngắn có thể nằm trong biểu thức dài.
	known := slices.SortedFunc(maps.Values(exprs()), func(a, b string) int { return len(b) - len(a) })
	known = append(known, "ifNull", "NOT ILIKE", "ILIKE", "NOT BETWEEN", "BETWEEN", "AND", "OR", "NOT", "<=", ">=", "!=", "<", ">", "=", ", 0", "(", ")", "?", " ")
	f.Fuzz(func(t *testing.T, text string) {
		q, err := Parse(text)
		if err != nil {
			return
		}
		program, err := Compile(q, nil)
		require.NoError(t, err)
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
