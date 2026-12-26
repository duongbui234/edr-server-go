package agentsim

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Tệp này giữ phần thuần về đường dẫn Windows (LLD 9.4 mục 3.1). Máy giả lập chạy trên Linux nên không dùng
// path/filepath: gói đó so phân biệt hoa thường và không biết ổ đĩa.

// foldCase đổi s sang chữ hoa theo từng ký tự, như CompareStringOrdinal của Windows khi không phân biệt hoa
// thường. Byte không phải UTF-8 giữ nguyên, nếu không hai tên hỏng khác nhau thành một. Ký tự ngoài ASCII mà
// chữ hoa rơi vào ASCII cũng giữ nguyên: Windows không coi "ı" của Thổ Nhĩ Kỳ là "i".
func foldCase(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if upper := unicode.ToUpper(r); r != utf8.RuneError && (r < utf8.RuneSelf || upper >= utf8.RuneSelf) {
			b.WriteRune(upper)
		} else {
			b.WriteString(s[i : i+size])
		}
		i += size
	}
	return b.String()
}

// policyKey đưa một đường dẫn về dạng để so với policy: NFC rồi mới bỏ hoa thường. Thiếu bước NFC thì "Kế
// toán" gõ bằng dấu tổ hợp không bao giờ khớp thư mục trên đĩa, dù nhìn giống hệt.
func policyKey(path string) string { return foldCase(norm.NFC.String(path)) }

// diskKey là khoá của một đường dẫn trên đĩa giả. Khác policyKey ở chỗ không có NFC: NTFS cho hai tên chỉ
// khác cách tổ hợp dấu cùng tồn tại trong một thư mục.
func diskKey(path string) string { return foldCase(path) }

// sameFile cho biết mục policy entry (loại tệp) có chỉ đúng tệp có tên thật real không.
func sameFile(entry, real string) bool { return policyKey(entry) == policyKey(real) }

// inFolder cho biết tệp có tên thật real có nằm dưới thư mục entry không, ở bất kỳ tầng nào.
func inFolder(entry, real string) bool {
	return strings.HasPrefix(policyKey(real), policyKey(entry)+`\`)
}

// parentPath trả thư mục chứa path; với `C:\a` là `C:`, dạng đĩa giả dùng cho gốc ổ đĩa.
func parentPath(path string) string { return path[:strings.LastIndexByte(path, '\\')] }

// baseName trả tên cuối của path, không có thư mục.
func baseName(path string) string { return path[strings.LastIndexByte(path, '\\')+1:] }

// cleanDiskPath đưa đường dẫn người dùng gõ về dạng đĩa giả lưu: dấu `\`, chữ ổ đĩa hoa, không có `\` cuối.
//
// Trả lỗi khi không phải đường dẫn tuyệt đối dưới một ổ đĩa, hoặc có thành phần rỗng, "." hay "..".
func cleanDiskPath(path string) (string, error) {
	clean := strings.TrimSuffix(strings.ReplaceAll(path, "/", `\`), `\`)
	parts := strings.Split(clean, `\`)
	drive := parts[0]
	if len(drive) != 2 || drive[1] != ':' || !unicode.IsLetter(rune(drive[0])) || len(parts) < 2 ||
		slices.ContainsFunc(parts[1:], func(name string) bool { return name == "" || name == "." || name == ".." }) {
		return "", fmt.Errorf(`đường dẫn %q không có dạng C:\thư mục\tệp`, path)
	}
	parts[0] = strings.ToUpper(drive)
	return strings.Join(parts, `\`), nil
}
