package email

// Bộ lọc chữ do Máy và người quản trị đặt trước khi đi vào thư (06.22 mục 23): tên luật,
// tên nhóm, tên quy tắc và tên Máy. Thư rời khỏi EDR Server tới hộp thư mà EDR không kiểm
// soát, nên địa chỉ IP, tài khoản, đường dẫn và mã băm không được đi theo (Q9).

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	hidden     = "[đã ẩn]"         // Thay cho một đoạn nhạy cảm trong tên luật, nhóm hay quy tắc.
	hiddenHost = "(tên Máy đã ẩn)" // Thay cho cả tên Máy: tên đã bị sửa một phần thì không còn nghĩa.
)

// Các mẫu của mục 23, theo thứ tự áp. Sau bước bỏ ký tự điều khiển, khoảng trắng chỉ còn
// các ký tự nhóm Z, nên "đoạn không trắng" là [^\p{Z}]*.
var (
	// urlPattern: lược đồ, "://" rồi phần liền sau.
	urlPattern = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\p{Z}]*`)
	// backslashPattern: cả đoạn có "\": đường dẫn Windows, UNC, "MIỀN\tài khoản".
	backslashPattern = regexp.MustCompile(`[^\p{Z}]*\\[^\p{Z}]*`)
	// unixPathPattern: "/" đứng đầu đoạn (hay sau " ' ( = :) và còn ít nhất một "/" nữa.
	// Nhóm 1 là ký tự đứng trước, được giữ lại.
	unixPathPattern = regexp.MustCompile(`(^|[\p{Z}"'(=:])/[^\p{Z}/]*/[^\p{Z}]*`)
	// mailPattern: cả đoạn có "@" với ký tự ở hai bên.
	mailPattern = regexp.MustCompile(`[^\p{Z}]+@[^\p{Z}]+`)
	// ipv6Pattern: ứng viên địa chỉ IPv6, kèm tên giao diện sau "%". Có nhận hay không còn
	// xét ở hideIPv6.
	ipv6Pattern = regexp.MustCompile(`[0-9A-Fa-f:.]+(%[0-9A-Za-z._-]+)?`)
	// ipv4Pattern: bốn nhóm chữ số, ở bất kỳ đâu. Nhóm không giới hạn 3 chữ số nên số phiên
	// bản bốn phần như 10.0.19045.3803 cũng bị ẩn.
	ipv4Pattern = regexp.MustCompile(`[0-9]+(\.[0-9]+){3}`)
	// hashPattern: từ 32 ký tự hex liền (MD5 trở lên).
	hashPattern = regexp.MustCompile(`[0-9A-Fa-f]{32,}`)
)

// Redact trả name đã bỏ ký tự điều khiển, đảo chiều, vô hình và ngắt dòng, với mọi đoạn
// nhạy cảm thay bằng "[đã ẩn]". name là chữ do người ngoài dịch vụ này đặt; kết quả là
// UTF-8 hợp lệ trên một dòng.
func Redact(name string) string {
	out := strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) {
			return -1 // Bỏ hẳn: xuống dòng thêm được dòng giả vào thân thư, đảo chiều làm chữ đọc sai.
		}
		return r
	}, strings.ToValidUTF8(name, ""))
	out = urlPattern.ReplaceAllString(out, hidden)
	out = backslashPattern.ReplaceAllString(out, hidden)
	out = unixPathPattern.ReplaceAllString(out, "${1}"+hidden)
	out = mailPattern.ReplaceAllString(out, hidden)
	out = hideIPv6(out) // Trước IPv4: "::ffff:10.0.0.1" là một địa chỉ, không phải hai.
	out = ipv4Pattern.ReplaceAllString(out, hidden)
	return hashPattern.ReplaceAllString(out, hidden)
}

// hideIPv6 ẩn các ứng viên đứng tách khỏi chữ và số, có "::" hoặc ít nhất 4 dấu ":" và ít
// nhất một chữ số hex. Nhờ vậy "std::string" và "22:40:00" còn nguyên.
func hideIPv6(text string) string {
	var out strings.Builder
	copied := 0 // Chỗ đã chép tới trong text.
	for _, match := range ipv6Pattern.FindAllStringIndex(text, -1) {
		start, end := match[0], match[1]
		// Một dấu ":" đơn ở đầu hay cuối là của chữ xung quanh ("server:2001:db8::1",
		// "fe80::1:lạ"), không thuộc địa chỉ. Để nguyên thì ký tự cạnh nó là chữ và cả địa
		// chỉ lọt qua. "::" ở đầu hay cuối là của địa chỉ nên được giữ.
		if text[start] == ':' && !strings.HasPrefix(text[start:end], "::") {
			start++
		}
		if start < end && text[end-1] == ':' && !strings.HasSuffix(text[start:end], "::") {
			end--
		}
		address, _, _ := strings.Cut(text[start:end], "%")
		if !strings.Contains(address, "::") && strings.Count(address, ":") < 4 {
			continue
		}
		if !strings.ContainsFunc(address, func(r rune) bool { return r != ':' && r != '.' }) {
			continue // Chỉ có dấu, ví dụ "::" đứng một mình.
		}
		before, _ := utf8.DecodeLastRuneInString(text[:start]) // RuneError khi đứng đầu chuỗi.
		after, _ := utf8.DecodeRuneInString(text[end:])
		if isWord(before) || isWord(after) {
			continue // Là một phần của một từ, ví dụ "d::" trong "std::string".
		}
		out.WriteString(text[copied:start])
		out.WriteString(hidden)
		copied = end
	}
	out.WriteString(text[copied:])
	return out.String()
}

// isWord cho biết r là chữ hay số.
func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// RedactHostname trả tên Máy để ghi vào thư. Tên Máy do Agent tự khai: bộ lọc đã đổi nó,
// hay nó có ký tự ngoài chữ, số, "-", "_", ".", thì thay cả tên.
func RedactHostname(name string) string {
	odd := func(r rune) bool { return !isWord(r) && r != '-' && r != '_' && r != '.' }
	if name == "" || strings.ContainsFunc(name, odd) || Redact(name) != name {
		return hiddenHost
	}
	return name
}
